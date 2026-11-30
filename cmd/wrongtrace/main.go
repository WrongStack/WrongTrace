package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/wrongstack/wrongtrace/internal/ast"
	"github.com/wrongstack/wrongtrace/internal/core"
	"github.com/wrongstack/wrongtrace/internal/db"
	"github.com/wrongstack/wrongtrace/internal/ingest"
	"github.com/wrongstack/wrongtrace/internal/ipc"
	"github.com/wrongstack/wrongtrace/internal/lock"
	"github.com/wrongstack/wrongtrace/internal/mcp"
	"github.com/wrongstack/wrongtrace/internal/report"
	"github.com/wrongstack/wrongtrace/internal/server"
	"github.com/wrongstack/wrongtrace/internal/watcher"
)

// version is overridden via -ldflags at release build time.
var version = "dev"

// supervisedShutdownGrace bounds how long shutdown waits for supervised
// components to return after cancellation.
const supervisedShutdownGrace = 10 * time.Second

var rootCmd = &cobra.Command{
	Use:   "wrongtrace",
	Short: "AI-native code churn & agent observability daemon",
	Long: `WrongTrace is a single-binary telemetry daemon that tracks the real-time
lifecycle of code nodes (functions, classes, methods) and correlates them with
agent telemetry to expose churn, thrashing, model survival, and token ROI.`,
	Version: version,
	RunE:    runStart,
	// A runtime failure (duplicate daemon, unreachable DB, a traced command
	// exiting non-zero) is not a usage mistake: dumping the whole usage text
	// buried the one line that mattered. main prints the error exactly once.
	SilenceUsage:  true,
	SilenceErrors: true,
}

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the WrongTrace observer daemon, IPC socket, and embedded dashboard",
	RunE:  runStart,
}

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Run WrongTrace as a Model Context Protocol server over stdio",
	RunE:  runMCP,
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Print a short status summary (DB, recent events)",
	RunE:  runStatus,
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Run comprehensive diagnostics on database, IPC, agent logs, and AST parsers",
	RunE:  runDoctor,
}

var traceCmd = &cobra.Command{
	Use:   "trace -- <command...>",
	Short: "Execute any command/test, measure runtime latency, and record profiler telemetry",
	RunE:  runTrace,
}

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export telemetry and code churn records to JSON",
	RunE:  runExport,
}

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Generate an executive Markdown, HTML, or JSON observability report",
	RunE:  runReport,
}

var hookCmd = &cobra.Command{
	Use:   "hook [install|uninstall]",
	Short: "Install or remove git hooks for telemetry and code churn tracking",
	Args:  cobra.ExactArgs(1),
	RunE:  runHook,
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize WrongTrace observability configs, agent rules (CLAUDE.md, AGENTS.md), and git hooks",
	RunE:  runInit,
}

func init() {
	rootCmd.AddCommand(startCmd, mcpCmd, statusCmd, doctorCmd, traceCmd, exportCmd, reportCmd, hookCmd, initCmd)

	rootCmd.PersistentFlags().StringP("watch", "w", ".", "directory to observe")
	rootCmd.PersistentFlags().IntP("port", "p", 3444, "HTTP port for the embedded dashboard and proxy")
	rootCmd.PersistentFlags().String("bind", "127.0.0.1", "network interface the HTTP dashboard binds to (0.0.0.0 exposes it on all interfaces)")
	rootCmd.PersistentFlags().String("db", filepath.Join(defaultDataDir(), "wrongtrace.db"), "SQLite database file")
	rootCmd.PersistentFlags().String("socket", defaultSocketPath(), "Unix Domain Socket / Named Pipe path")
	rootCmd.PersistentFlags().String("repo", filepath.Base(mustCwd()), "repository name to record events under")
	rootCmd.PersistentFlags().Bool("debug-fs", false, "enable the fsnotify event log (GET /debug/fsnotify SSE endpoint)")

	traceCmd.Flags().String("service", "cli-command", "service name for the trace")
	traceCmd.Flags().String("node", "", "optional AST node or function signature to correlate")
	exportCmd.Flags().String("out", "", "output file path (default stdout)")

	reportCmd.Flags().String("format", "markdown", "report format: markdown, html, or json")
	reportCmd.Flags().String("out", "", "output file path (default stdout)")

	// With usage silenced globally, a genuine flag mistake still points the
	// user at help instead of failing with a bare parse error.
	rootCmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return fmt.Errorf("%w (run '%s --help' for usage)", err, c.CommandPath())
	})
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		code, msg := exitStatus(err)
		if msg != "" {
			fmt.Fprintln(os.Stderr, "Error:", msg)
		}
		os.Exit(code)
	}
}

// exitStatus maps a command error to the process exit code and the message to
// print. A traced child's non-zero exit is propagated verbatim and not
// re-printed (the child already wrote its own diagnostics), so
// `wrongtrace trace -- go test ./...` behaves like the wrapped command in
// scripts and CI. Every other error exits 1 with its message.
func exitStatus(err error) (int, string) {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if code := exitErr.ExitCode(); code > 0 {
			return code, ""
		}
	}
	return 1, err.Error()
}

// resolvePort applies the flag → WRONGTRACE_PORT → PORT precedence shared by
// `start` and `trace` so a trace command talks to the daemon the user
// actually started instead of falling back to a default-port miss and a
// direct-SQLite write to the wrong database.
func resolvePort(cmd *cobra.Command) int {
	port, _ := cmd.Flags().GetInt("port")
	if cmd.Flags().Changed("port") {
		return port
	}
	for _, key := range []string{"WRONGTRACE_PORT", "PORT"} {
		if envPort := os.Getenv(key); envPort != "" {
			if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
				return p
			}
		}
	}
	return port
}

func runStart(cmd *cobra.Command, _ []string) (err error) {
	var logFile *os.File
	defer func() {
		if r := recover(); r != nil {
			log.Printf("FATAL PANIC in runStart: %v\n%s", r, debug.Stack())
			// A recovered panic makes the function return its ZERO value, so
			// this used to report success (exit 0) after a fatal startup panic:
			// main() exits non-zero only on a returned error, so a supervisor or
			// script gating on that code was told a daemon that never came up had
			// started.
			err = fmt.Errorf("fatal panic in runStart: %v", r)
		}
		// The log file is closed HERE, after the panic was logged. Its own
		// deferred Close was registered later than this recovery, and defers run
		// LIFO, so the file used to be closed first and the fatal panic and its
		// stack were written to a closed file -- never reaching daemon.log, the
		// one artifact an operator reads afterwards.
		if logFile != nil {
			_ = logFile.Close()
		}
	}()

	// Ensure userhome .wrongtrace directory exists and write daemon logs there
	dataDir := defaultDataDir()
	_ = os.MkdirAll(dataDir, 0o755)
	logFilePath := filepath.Join(dataDir, "daemon.log")
	if f, openErr := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); openErr == nil {
		logFile = f
		// The file goes first: io.MultiWriter stops at the first failing
		// writer, and a detached daemon's stderr (closed pipe, gone tty) fails
		// on every write, which left daemon.log empty.
		log.SetOutput(io.MultiWriter(logFile, os.Stderr))
	}

	// GC pacing, heap ceiling, and parallelism caps. See runtime_tuning.go for
	// why each default is what it is and which env var overrides it.
	tuneRuntime()

	watchDir, _ := cmd.Flags().GetString("watch")
	port := resolvePort(cmd)
	dbPath, _ := cmd.Flags().GetString("db")
	socketPath, _ := cmd.Flags().GetString("socket")
	repoName, _ := cmd.Flags().GetString("repo")
	bindHost, _ := cmd.Flags().GetString("bind")

	// Hold the instance lock before opening SQLite or binding listeners.
	instanceLock, err := lock.Acquire(dataDir, port)
	if err != nil {
		if errors.Is(err, lock.ErrAlreadyRunning) {
			// Non-zero exit: a supervisor or script that ran `start` must be
			// able to tell "I started the daemon" from "one was already up".
			return fmt.Errorf("refusing duplicate execution: %w", err)
		}
		return fmt.Errorf("acquire daemon instance lock: %w", err)
	}
	defer instanceLock.Release()

	abs, err := filepath.Abs(watchDir)
	if err != nil {
		return fmt.Errorf("resolve watch dir: %w", err)
	}

	// scanDir is the tree the daemon walks, parses and watches. The home
	// directory is never scanned: see isUserHome. Started from home, the
	// --repo default (the cwd's base name, i.e. the user name) names no
	// project, so it is dropped and the engine restores the persisted active
	// project instead; that project is watched in place of the home tree.
	homeStart := isUserHome(abs)
	scanDir := abs
	if homeStart {
		scanDir = ""
		if !cmd.Flags().Changed("repo") {
			repoName = ""
		}
	}

	log.Printf("wrongtrace %s starting (resilient daemon mode)", version)
	log.Printf("  watch  : %s", abs)
	log.Printf("  port   : %d", port)
	log.Printf("  db     : %s", dbPath)
	log.Printf("  socket : %s", socketPath)
	if repoName != "" {
		log.Printf("  repo   : %s", repoName)
	} else {
		log.Printf("  repo   : (active project)")
	}

	// Storage layer.
	store, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer store.Close()

	if err := store.Migrate(); err != nil {
		return fmt.Errorf("migrate db: %w", err)
	}

	// AST engine (Tree-sitter multi-language parser + diff).
	astEngine, err := ast.NewEngine()
	if err != nil {
		return fmt.Errorf("init ast engine: %w", err)
	}
	defer astEngine.Close()

	// Correlation + metrics engine: coordinates filesystem events,
	// agent telemetry, and DB persistence.
	engine := core.NewEngine(core.Config{
		RepoName: repoName,
		Store:    store,
		AST:      astEngine,
		WatchDir: scanDir,
	})
	// Registered after the store/AST defers so it runs BEFORE them: it stops
	// the engine's sampler and background indexing, which still use both.
	// Deferred calls run after the supervised-goroutine wait below.
	defer engine.Close()
	if scanDir != "" {
		engine.PrimeDirectory(scanDir)
	}

	// Filesystem watcher with debouncing + ignore rules. An empty Dir watches
	// nothing until a project is added.
	debugFS, _ := cmd.Flags().GetBool("debug-fs")
	w, err := watcher.New(watcher.Config{
		Dir:           scanDir,
		Engine:        engine,
		DebugFSEvents: debugFS,
	})
	if err != nil {
		return fmt.Errorf("init watcher: %w", err)
	}
	defer w.Close()
	engine.SetWatcher(w)

	// Started from home: watch the restored active project instead. Its
	// AST priming runs in the background so the HTTP server is not held up;
	// shutdown cancels it and waits for it before the store and AST engine
	// close underneath it.
	activeDir := ""
	if homeStart {
		activeDir = homeStartProjectDir(engine.GetActiveProject())
		logHomeStartWarning(abs, engine.GetActiveProject(), activeDir)
	}
	if activeDir != "" {
		if err := w.AddWatchDir(activeDir); err != nil {
			log.Printf("watcher: cannot watch active project %s: %v", activeDir, err)
		}
		primeDone := make(chan struct{})
		go func() {
			defer close(primeDone)
			defer func() {
				if r := recover(); r != nil {
					log.Printf("PANIC priming active project: %v\n%s", r, debug.Stack())
				}
			}()
			engine.PrimeDirectory(activeDir)
		}()
		// Registered after `defer engine.Close()`, so it runs first. Close is
		// idempotent; calling it here cancels the walk before waiting on it.
		defer func() {
			engine.Close()
			select {
			case <-primeDone:
			case <-time.After(supervisedShutdownGrace):
				log.Printf("shutdown: active project indexing still running after %s; closing resources anyway", supervisedShutdownGrace)
			}
		}()
	}

	// IPC listener: Unix Domain Socket on POSIX, Named Pipe on Windows.
	ipcServer := ipc.NewServer(ipc.Config{
		SocketPath: socketPath,
		Engine:     engine,
		Version:    version,
	})
	// reportedSocketPath feeds /api/health, whose socket_path contract is
	// "the IPC endpoint the daemon BOUND, if any": advertising the configured
	// path after a failed bind would point agents at an endpoint that does
	// not exist. Empty means IPC is disabled.
	reportedSocketPath := ""
	if err := ipcServer.Start(); err != nil {
		log.Printf("ipc: disabled (%v) — HTTP API and watching continue", err)
		ipcServer = nil
	} else {
		// Report the endpoint actually BOUND, not the configured one.
		// bindSocketPaths silently falls back to $TMPDIR when the configured
		// path overflows sockaddr_un.sun_path and still returns nil from
		// Start, so the configured value can name a socket that does not
		// exist — which is exactly what the socket_path contract forbids.
		reportedSocketPath = ipcServer.BoundPath()
		defer ipcServer.Stop()
	}

	// Daemon lifetime context: cancelled on the first shutdown signal.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Embedded HTTP server + WebSocket hub. BaseContext ties every request to
	// the daemon lifetime so SSE/WebSocket handlers exit on shutdown.
	httpServer := server.New(server.Config{
		Port:         port,
		Host:         bindHost,
		Engine:       engine,
		SocketPath:   reportedSocketPath,
		BuildVersion: version,
		BaseContext:  ctx,
	})

	// Hand idle heap back to the OS after bursts instead of sitting at peak RSS.
	startScavenger(ctx.Done())

	// Automatic Session Log & Tool Call Ingestor.
	sessionWatcher := ingest.NewSessionWatcher(func(ev ingest.ToolCallEvent) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("sessionWatcher ingest recover: %v", r)
			}
		}()
		projectID := ""
		projectSlug := ""
		if ev.TargetFile != "" {
			if proj, ok := engine.FindProjectForFile(ev.TargetFile); ok {
				projectID = proj.ID
				projectSlug = proj.Name
			}
			engine.RegisterFileOperation(ev.TargetFile, ev.SessionID, ev.OccurredAt)
		}
		_ = engine.ReportRun(ipc.TelemetryReport{
			RunID:            ev.SessionID,
			TaskID:           ev.ToolName,
			ProjectID:        projectID,
			ProjectSlug:      projectSlug,
			AgentName:        ev.AgentName,
			ModelName:        ev.ModelName,
			Provider:         ev.Provider,
			PromptTokens:     ev.PromptTokens,
			CompletionTokens: ev.CompletionTokens,
			CostUSD:          ev.CostUSD,
			Intent:           ev.Intent,
		})
	})
	sessionWatcher.SetOnReadEvent(func(rev ingest.FileReadEvent) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("sessionWatcher read recover: %v", r)
			}
		}()
		_ = engine.RecordReadEvent(db.FileReadRecord{
			ReadID:         rev.ReadID,
			SessionID:      rev.SessionID,
			RunID:          rev.RunID,
			RepoName:       rev.RepoName,
			FilePath:       rev.FilePath,
			AgentName:      rev.AgentName,
			ModelName:      rev.ModelName,
			Provider:       rev.Provider,
			ToolName:       rev.ToolName,
			StartLine:      rev.StartLine,
			EndLine:        rev.EndLine,
			LinesReadCount: rev.LinesReadCount,
			PromptTokens:   rev.PromptTokens,
			CachedTokens:   rev.CachedTokens,
			CostUSD:        rev.CostUSD,
			Intent:         rev.Intent,
			ReadTime:       rev.OccurredAt,
		})
	})
	if err := sessionWatcher.EnablePersistentOffsets(filepath.Join(dataDir, "ingest-offsets.json")); err != nil {
		log.Printf("ingest: offset checkpoint reset: %v", err)
	}
	sessionWatcher.DiscoverAgentDirs(abs)
	if activeDir != "" {
		sessionWatcher.DiscoverAgentDirs(activeDir)
	}
	sessionWatcher.DiscoverGlobalAgentDirs()
	pollerDone := sessionWatcher.StartPolling(ctx, 25*time.Second)

	// Optional pprof listener; no-op unless WRONGTRACE_PPROF=1.
	server.StartDebugServer(ctx)

	// Each supervised component runs under superviseLoop: panics and errors
	// restart the component with backoff instead of taking the daemon down,
	// and every wait is cancellable so shutdown stays prompt.
	// They are tracked so shutdown waits for them to return before the
	// deferred Close calls tear down the store, watcher, and AST engine
	// underneath still-running goroutines. The session poller above runs its
	// own loop (it must not be restarted or duplicated) and is awaited in the
	// shutdown path below for exactly the same reason.
	var supervised sync.WaitGroup
	goSupervised := func(name string, fn func() error) {
		supervised.Add(1)
		go func() {
			defer supervised.Done()
			superviseLoop(ctx, name, fn)
		}()
	}

	goSupervised("http server", func() error {
		// Start returns nil on graceful close; a real bind failure comes back
		// as an error and drives the backoff.
		err := httpServer.Start()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	})

	goSupervised("watcher", func() error {
		w.Run(ctx)
		return nil
	})

	goSupervised("engine", func() error {
		engine.Run(ctx)
		return nil
	})

	// Model catalog background sync
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("PANIC in SyncModelsDev: %v\n%s", r, debug.Stack())
			}
		}()
		if n, err := engine.SyncModelsDev(); err != nil {
			log.Printf("models.dev sync: %v — using catalog already in memory", err)
		} else {
			log.Printf("models.dev sync: %d models loaded", n)
		}
	}()

	// Graceful shutdown ONLY on explicit user interruption (SIGINT, SIGTERM, Ctrl+C)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	// Restore default signal handling so a second Ctrl+C force-exits a
	// shutdown that is taking too long instead of being swallowed.
	signal.Stop(sigCh)
	log.Printf("received signal %s (%T), shutting down daemon (press Ctrl+C again to force exit)", sig, sig)

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown error: %v", err)
	}
	if !waitTimeout(&supervised, supervisedShutdownGrace) {
		log.Printf("shutdown: supervised components still running after %s; closing resources anyway", supervisedShutdownGrace)
	}
	// The poller is cancelled by cancel() above; wait for its loop and its final
	// offset checkpoint to finish before the deferred Closes run.
	if !awaitPollerDone(pollerDone, supervisedShutdownGrace) {
		log.Printf("shutdown: session poller still running after %s; closing resources anyway", supervisedShutdownGrace)
	}
	log.Printf("wrongtrace stopped gracefully")
	return nil
}

func runMCP(cmd *cobra.Command, _ []string) error {
	dbPath, _ := cmd.Flags().GetString("db")
	if dbPath == "" {
		dbPath = filepath.Join(defaultDataDir(), "wrongtrace.db")
	}
	store, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		return fmt.Errorf("migrate db: %w", err)
	}
	engine := core.NewEngine(core.Config{
		RepoName: "mcp",
		Store:    store,
		AST:      nil, // MCP mode never parses files; only reports/queries telemetry.
	})
	defer engine.Close() // runs before the deferred store.Close

	mcp.SetVersion(version)
	return mcp.ServeStdio(engine)
}

func runStatus(cmd *cobra.Command, _ []string) error {
	dbPath, _ := cmd.Flags().GetString("db")
	store, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		return fmt.Errorf("migrate db: %w", err)
	}
	stats, err := store.Overview()
	if err != nil {
		return fmt.Errorf("read overview: %w", err)
	}
	fmt.Printf("WrongTrace %s\n", version)
	fmt.Printf("  database       : %s\n", dbPath)
	fmt.Printf("  total runs     : %d\n", stats.TotalRuns)
	fmt.Printf("  total events   : %d\n", stats.TotalEvents)
	fmt.Printf("  total spend USD: %.4f\n", stats.TotalCost)
	fmt.Printf("  unique models  : %d\n", stats.UniqueModels)
	return nil
}

func runDoctor(cmd *cobra.Command, _ []string) error {
	dbPath, _ := cmd.Flags().GetString("db")
	socketPath, _ := cmd.Flags().GetString("socket")
	watchDir, _ := cmd.Flags().GetString("watch")
	absWatch, _ := filepath.Abs(watchDir)
	// Summary must reflect the checks, not a hard-coded verdict. Round 46 made
	// each section report FAIL honestly but left the closing line unconditional,
	// so a broken database produced "FAIL (…)" immediately followed by
	// "✓ … operational" and exit 0 — a diagnostic contradicting itself.
	unhealthy := false

	fmt.Printf("=== WrongTrace Diagnostics (%s) ===\n", version)
	fmt.Printf("OS / Arch      : %s / %s (CPUs: %d)\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	fmt.Printf("Workspace      : %s\n", absWatch)
	if exe, err := os.Executable(); err == nil {
		fmt.Printf("Executable     : %s\n", exe)
	}
	fmt.Printf("Data directory : %s\n", defaultDataDir())
	fmt.Printf("Database       : %s\n", dbPath)

	// 1. Storage Check
	fmt.Print("\n[1] SQLite Database: ")
	store, err := db.Open(dbPath)
	if err != nil {
		fmt.Printf("FAIL (%v)\n", err)
		unhealthy = true
	} else {
		defer store.Close()
		if err := store.Migrate(); err != nil {
			fmt.Printf("FAIL MIGRATION (%v)\n", err)
			unhealthy = true
		} else {
			overview, overviewErr := store.Overview()
			if overviewErr != nil {
				fmt.Printf("FAIL (overview: %v)\n", overviewErr)
				unhealthy = true
			} else if profOverview, profErr := store.ProfilerOverview(); profErr != nil {
				fmt.Printf("FAIL (profiler overview: %v)\n", profErr)
				unhealthy = true
			} else {
				fmt.Printf("OK (Runs: %d, Events: %d, Traces: %d)\n",
					overview.TotalRuns, overview.TotalEvents, profOverview.TotalTraces)
			}
		}
	}

	// 2. Multi-language AST Engine Check
	fmt.Print("[2] AST Engine (Tree-sitter & Multi-lang): ")
	astEng, err := ast.NewEngine()
	if err != nil {
		fmt.Printf("FAIL (%v)\n", err)
		unhealthy = true
	} else {
		defer astEng.Close()
		testSnap, err := astEng.Parse("doctor_test.go", []byte("package main\nfunc Test() {}"))
		if err != nil || len(testSnap.Nodes) == 0 {
			fmt.Printf("WARN (parsed 0 nodes)\n")
		} else {
			fmt.Printf("OK (Languages supported: Go, TS/JS, Python, Rust, C/C++, Java, C#, PHP, Ruby)\n")
		}
	}

	// 3. IPC / Named Pipe Path
	fmt.Printf("[3] IPC Path: %s\n", socketPath)

	// 4. Discovered Coding Agent Logs
	fmt.Println("\n[4] Coding Agent Logs & Transcripts Discovery:")
	sw := ingest.NewSessionWatcher(nil)
	sw.DiscoverAgentDirs(absWatch)
	sw.DiscoverGlobalAgentDirs()

	home, _ := os.UserHomeDir()
	appData := os.Getenv("APPDATA")
	if appData == "" {
		appData = filepath.Join(home, "AppData", "Roaming")
	}
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		localAppData = filepath.Join(home, "AppData", "Local")
	}

	checkAgents := []struct {
		Name  string
		Paths []string
	}{
		{"WrongStack (Native)", []string{filepath.Join(home, ".wrongstack")}},
		{"Antigravity / Gemini", []string{filepath.Join(home, ".gemini", "antigravity-cli", "brain"), filepath.Join(home, ".gemini")}},
		{"Claude Code", []string{filepath.Join(home, ".claude", "projects"), filepath.Join(home, ".claude", "logs"), filepath.Join(home, ".claude")}},
		{"Cursor", []string{filepath.Join(appData, "Cursor", "User", "workspaceStorage"), filepath.Join(appData, "Cursor"), filepath.Join(home, ".cursor")}},
		{"Windsurf / Codeium", []string{filepath.Join(appData, "Windsurf", "User", "workspaceStorage"), filepath.Join(appData, "Windsurf"), filepath.Join(home, ".codeium", "windsurf")}},
		{"Trae (ByteDance)", []string{filepath.Join(appData, "Trae", "User", "workspaceStorage"), filepath.Join(appData, "Trae"), filepath.Join(home, ".trae")}},
		{"GitHub Copilot", []string{filepath.Join(appData, "Code", "User", "globalStorage", "github.copilot-chat"), filepath.Join(localAppData, "github-copilot"), filepath.Join(home, ".copilot")}},
		{"Cline / Roo Code", []string{
			filepath.Join(appData, "Code", "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"),
			filepath.Join(appData, "Code", "User", "globalStorage", "rooveterinaryinc.roo-cline", "tasks"),
			filepath.Join(appData, "Cursor", "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"),
			filepath.Join(home, ".config", "Code", "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"),
		}},
		{"MiniMax Code", []string{filepath.Join(home, ".minimax", "sessions"), filepath.Join(home, ".minimax")}},
		{"Kimi Code (Moonshot)", []string{filepath.Join(home, ".kimi", "sessions"), filepath.Join(home, ".kimi"), filepath.Join(home, ".moonshot")}},
		{"Continue.dev", []string{filepath.Join(home, ".continue", "sessions"), filepath.Join(home, ".continue")}},
		{"Zed AI", []string{filepath.Join(appData, "Zed", "conversations"), filepath.Join(home, ".config", "zed", "conversations")}},
		{"Replit Agent", []string{filepath.Join(home, ".replit", "agent"), filepath.Join(home, ".replit")}},
		{"ZCode (Z.ai)", []string{filepath.Join(home, ".zcode", "tasks"), filepath.Join(home, ".zcode")}},
		{"Devin (Cognition)", []string{filepath.Join(home, ".devin", "sessions"), filepath.Join(home, ".devin")}},
		{"Goose AI Agent", []string{filepath.Join(home, ".goose", "sessions"), filepath.Join(home, ".goose"), filepath.Join(localAppData, "goose")}},
		{"OpenHands (OpenDevin)", []string{filepath.Join(home, ".openhands", "conversations"), filepath.Join(home, ".openhands")}},
		{"Aider (Workspace)", []string{filepath.Join(absWatch, ".aider.chat.history.md"), filepath.Join(home, ".aider.conf.yml")}},
	}

	for _, a := range checkAgents {
		detectedPath := ""
		for _, p := range a.Paths {
			if _, err := os.Stat(p); err == nil {
				detectedPath = p
				break
			}
		}
		if detectedPath != "" {
			fmt.Printf("  ✓ %-24s: Detected (%s)\n", a.Name, detectedPath)
		} else {
			fmt.Printf("  - %-24s: Not found (or standard path inactive)\n", a.Name)
		}
	}

	// The summary must agree with the sections above it. It used to be an
	// unconditional "✓ … operational" + nil return, so a failing storage or AST
	// check still ended in a green verdict. Keep the exit code at 0 (doctor is
	// a report, matching the per-section FAIL convention and runInit's
	// best-effort nil return), but never claim health that was not observed.
	if unhealthy {
		fmt.Println("\n✗ Diagnostics complete. One or more checks FAILED — see above; WrongTrace is NOT fully operational.")
		return nil
	}
	fmt.Println("\n✓ Diagnostics complete. WrongTrace is operational.")
	return nil
}

func runTrace(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("trace requires a command to execute (e.g. wrongtrace trace -- go test ./...)")
	}

	service, _ := cmd.Flags().GetString("service")
	nodeSig, _ := cmd.Flags().GetString("node")
	dbPath, _ := cmd.Flags().GetString("db")

	startTime := time.Now()
	execCmd := exec.Command(args[0], args[1:]...)
	execCmd.Stdin = os.Stdin
	execCmd.Stdout = os.Stdout
	execCmd.Stderr = os.Stderr

	// Banners go to stderr: stdout belongs to the traced command so
	// `wrongtrace trace -- cmd | jq` pipes only cmd's output.
	banner := cmd.ErrOrStderr()
	fmt.Fprintf(banner, "⏱  [WrongTrace] Profiling command: %s\n", strings.Join(args, " "))
	// Ctrl+C reaches the child through the terminal (console group on
	// Windows), but the runtime's default handler killed this wrapper at once:
	// the child was left finishing unsupervised, no trace was recorded, and
	// the exit code was death-by-signal instead of the child's. Hold the
	// signals while the child runs; SIGTERM, which a terminal does not fan
	// out, is forwarded.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	runErr := execCmd.Start()
	if runErr == nil {
		waited := make(chan struct{})
		go func() {
			for {
				select {
				case s := <-sigCh:
					if s != os.Interrupt {
						_ = execCmd.Process.Signal(s)
					}
				case <-waited:
					return
				}
			}
		}()
		runErr = execCmd.Wait()
		close(waited)
	}
	signal.Stop(sigCh)
	duration := time.Since(startTime)
	durationMs := float64(duration.Microseconds()) / 1000.0

	statusCode := 200
	var errMsg string
	if runErr != nil {
		statusCode = 500
		errMsg = runErr.Error()
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			statusCode = exitErr.ExitCode()
		}
	}

	if nodeSig == "" {
		nodeSig = fmt.Sprintf("exec:%s", args[0])
	}

	// 1. Try sending trace to active daemon via HTTP API
	port := resolvePort(cmd)
	daemonURL := fmt.Sprintf("http://localhost:%d/api/profiler/ingest", port)
	payload := map[string]interface{}{
		"service_name":   service,
		"node_signature": nodeSig,
		"duration_ms":    durationMs,
		"status_code":    statusCode,
		"error_msg":      errMsg,
		"profiler_type":  "test_runner",
		"metadata":       map[string]interface{}{"command": strings.Join(args, " ")},
	}
	payloadBytes, _ := json.Marshal(payload)

	sentToDaemon := false
	httpClient := &http.Client{Timeout: 800 * time.Millisecond}
	if resp, err := httpClient.Post(daemonURL, "application/json", bytes.NewReader(payloadBytes)); err == nil {
		if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
			sentToDaemon = true
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}

	// 2. If daemon is offline, persist directly to local SQLite database
	captured := sentToDaemon
	if !sentToDaemon {
		store, err := db.Open(dbPath)
		if err != nil {
			log.Printf("trace: open %s: %v (trace not persisted)", dbPath, err)
		} else {
			defer store.Close()
			// A failed Migrate means the schema was never created, so an INSERT
			// can only fail too. The old code logged and fell through into
			// InsertTrace anyway, turning one clear diagnosis into a second
			// confusing "no such table" error.
			if err := store.Migrate(); err != nil {
				log.Printf("trace: migrate %s: %v (trace not persisted)", dbPath, err)
			} else if iErr := store.InsertTrace(db.RuntimeTraceRecord{
				TraceID:       fmt.Sprintf("tr-exec-%d", time.Now().UnixNano()),
				ServiceName:   service,
				NodeSignature: nodeSig,
				DurationMs:    durationMs,
				StatusCode:    statusCode,
				ErrorMsg:      errMsg,
				ProfilerType:  "test_runner",
				MetadataJSON:  fmt.Sprintf(`{"command":%q}`, strings.Join(args, " ")),
				Timestamp:     startTime.UTC(),
			}); iErr != nil {
				log.Printf("trace: insert: %v (trace not persisted)", iErr)
			} else {
				captured = true
			}
		}
	}

	// The banner must reflect what actually happened. It was an unconditional
	// "Captured Execution Trace", so with the daemon down AND local persistence
	// failing (both of which the code above already logs as "trace not
	// persisted") the user was still told the trace was captured while it was
	// stored nowhere — the same self-contradiction fixed for runDoctor in the
	// same class. Exit code deliberately stays the child's: telemetry is
	// best-effort and must never fail a passing test run.
	if captured {
		fmt.Fprintf(banner, "\n📊 [WrongTrace] Captured Execution Trace: duration=%.2fms status=%d node=%s\n",
			durationMs, statusCode, nodeSig)
	} else {
		fmt.Fprintf(banner, "\n⚠️  [WrongTrace] Execution trace NOT captured (daemon offline, local store unavailable): duration=%.2fms status=%d node=%s\n",
			durationMs, statusCode, nodeSig)
	}

	return runErr
}

// validateDatabaseOutput prevents an export/report from replacing its own
// source. File identity also catches hard links and symlink aliases.
func validateDatabaseOutput(dbPath, outputPath string) error {
	if outputPath == "" {
		return nil
	}
	dbAbs, err := filepath.Abs(dbPath)
	if err != nil {
		return fmt.Errorf("resolve database path: %w", err)
	}
	outAbs, err := filepath.Abs(outputPath)
	if err != nil {
		return fmt.Errorf("resolve output path: %w", err)
	}
	if dbAbs == outAbs || (runtime.GOOS == "windows" && strings.EqualFold(dbAbs, outAbs)) {
		return fmt.Errorf("output path %q refers to the source database; choose a different --out path", outputPath)
	}
	source, err := os.Stat(dbAbs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect source database: %w", err)
	}
	target, err := os.Stat(outAbs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect output path: %w", err)
	}
	if os.SameFile(source, target) {
		return fmt.Errorf("output path %q refers to the source database; choose a different --out path", outputPath)
	}
	return nil
}

func runExport(cmd *cobra.Command, _ []string) error {
	dbPath, _ := cmd.Flags().GetString("db")
	outFile, _ := cmd.Flags().GetString("out")

	if err := validateDatabaseOutput(dbPath, outFile); err != nil {
		return err
	}
	store, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	overview, err := store.Overview()
	if err != nil {
		return fmt.Errorf("overview: %w", err)
	}

	events, err := store.RecentEvents(1000)
	if err != nil {
		return fmt.Errorf("recent events: %w", err)
	}
	traces, err := store.RecentTraces(1000)
	if err != nil {
		return fmt.Errorf("recent traces: %w", err)
	}
	models, err := store.ModelComparison()
	if err != nil {
		return fmt.Errorf("model comparison: %w", err)
	}

	exportData := map[string]interface{}{
		"generated_at":   time.Now().UTC().Format(time.RFC3339),
		"overview":       overview,
		"models":         models,
		"recent_events":  events,
		"runtime_traces": traces,
	}

	b, err := json.MarshalIndent(exportData, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal export: %w", err)
	}

	if outFile != "" {
		if err := os.WriteFile(outFile, b, 0644); err != nil {
			return fmt.Errorf("write export file: %w", err)
		}
		fmt.Printf("Exported telemetry to %s (%d bytes)\n", outFile, len(b))
	} else {
		fmt.Println(string(b))
	}

	return nil
}

func runReport(cmd *cobra.Command, _ []string) error {
	dbPath, _ := cmd.Flags().GetString("db")
	outFile, _ := cmd.Flags().GetString("out")
	format, _ := cmd.Flags().GetString("format")
	repoName, _ := cmd.Flags().GetString("repo")
	// An unknown format used to fall back to Markdown while the success line
	// echoed the requested one ("Generated pdf report"), exiting 0.
	switch format = strings.ToLower(strings.TrimSpace(format)); format {
	case "markdown", "md":
		format = "markdown"
	case "html", "json":
	default:
		return fmt.Errorf("unsupported --format %q (want markdown, html, or json)", format)
	}

	if err := validateDatabaseOutput(dbPath, outFile); err != nil {
		return err
	}
	store, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	// The database is shared by every project. The report used to be labelled
	// with --repo (by default the current directory's name) while every
	// aggregate covered all repositories. An explicit --repo now scopes the
	// metrics; without one the report says it covers all of them. Profiler
	// traces carry no repository and stay global.
	var repoFilter []string
	if cmd.Flags().Changed("repo") {
		repoFilter = []string{repoName}
	} else {
		repoName = "all repositories"
	}

	overview, err := store.Overview(repoFilter...)
	if err != nil {
		return fmt.Errorf("overview: %w", err)
	}

	events, err := store.RecentEvents(20, repoFilter...)
	if err != nil {
		return fmt.Errorf("recent events: %w", err)
	}
	thrashing, err := store.Thrashing(3, 7, repoFilter...)
	if err != nil {
		return fmt.Errorf("thrashing: %w", err)
	}
	models, err := store.ModelComparison(repoFilter...)
	if err != nil {
		return fmt.Errorf("model comparison: %w", err)
	}
	profOverview, err := store.ProfilerOverview()
	if err != nil {
		return fmt.Errorf("profiler overview: %w", err)
	}
	hotspots, err := store.ProfilerHotspots(10)
	if err != nil {
		return fmt.Errorf("profiler hotspots: %w", err)
	}

	data := report.ReportData{
		Snapshot: core.MetricsSnapshot{
			Repo:         repoName,
			GeneratedAt:  time.Now().UTC(),
			Overview:     overview,
			Thrashing:    thrashing,
			Models:       models,
			RecentEvents: events,
		},
		ProfilerOverview: profOverview,
		Hotspots:         hotspots,
	}

	var outputContent string
	switch format {
	case "html":
		outputContent = report.GenerateHTMLReport(data)
	case "json":
		outputContent, err = report.GenerateJSONReport(data)
		if err != nil {
			return fmt.Errorf("generate json report: %w", err)
		}
	default:
		outputContent = report.GenerateMarkdownReport(data)
	}

	if outFile != "" {
		if err := os.WriteFile(outFile, []byte(outputContent), 0644); err != nil {
			return fmt.Errorf("write report file: %w", err)
		}
		fmt.Printf("Generated %s report at %s (%d bytes)\n", format, outFile, len(outputContent))
	} else {
		fmt.Println(outputContent)
	}

	return nil
}

func runInit(cmd *cobra.Command, _ []string) error {
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}

	// Count config files we were asked to create and could not. The per-file
	// lines already report each failure honestly, but the closing verdict was
	// an unconditional "Setup complete!", so a read-only project directory
	// produced four "✗ Could not create" lines and then a success banner at
	// exit 0 — the same self-contradiction fixed for runDoctor and runTrace.
	writeFailures := 0

	fmt.Printf("🚀 Initializing WrongTrace AI Observability in %s\n\n", dir)

	// 1. Generate .mcp.json
	mcpJSON := `{
  "mcpServers": {
    "wrongtrace": {
      "command": "wrongtrace",
      "args": ["mcp"]
    }
  }
}
`
	mcpPath := filepath.Join(dir, ".mcp.json")
	if !fileExists(mcpPath) {
		if wErr := os.WriteFile(mcpPath, []byte(mcpJSON), 0644); wErr != nil {
			fmt.Printf("  ✗ Could not create %s: %v\n", filepath.Base(mcpPath), wErr)
			writeFailures++
		} else {
			fmt.Printf("  ✓ Created %s (MCP server registration for Claude Code, Cursor, Windsurf)\n", filepath.Base(mcpPath))
		}
	} else {
		// Most projects already have a .mcp.json for other servers. Only
		// noting that it existed left WrongTrace unregistered while the
		// verdict below still said "Setup complete!".
		switch added, mErr := mergeMCPServer(mcpPath); {
		case mErr != nil:
			fmt.Printf("  ✗ Could not register wrongtrace in %s: %v\n", filepath.Base(mcpPath), mErr)
			writeFailures++
		case added:
			fmt.Printf("  ✓ Added wrongtrace to existing %s\n", filepath.Base(mcpPath))
		default:
			fmt.Printf("  - %s already registers wrongtrace\n", filepath.Base(mcpPath))
		}
	}

	// 2. Generate CLAUDE.md
	claudeMD := `# WrongTrace AI Observability Instructions for Claude Code

When working in this repository:
1. **Report Telemetry**: If available, report run intent and tokens using the ` + "`wrongtrace`" + ` MCP tools or IPC.
2. **File Health Guardrail**: Before modifying fragile or unfamiliar files, call ` + "`check_guardrail(file_path)`" + ` or ` + "`get_file_health_score(file_path)`" + `.
3. **Minimize Churn**: Avoid repeated whole-file rewrites. Use targeted semantic edits (` + "`replace_file_content`" + `) to prevent thrashing.
`
	claudePath := filepath.Join(dir, "CLAUDE.md")
	if !fileExists(claudePath) {
		if wErr := os.WriteFile(claudePath, []byte(claudeMD), 0644); wErr != nil {
			fmt.Printf("  ✗ Could not create %s: %v\n", filepath.Base(claudePath), wErr)
			writeFailures++
		} else {
			fmt.Printf("  ✓ Created %s (Claude Code agent instructions)\n", filepath.Base(claudePath))
		}
	} else {
		fmt.Printf("  - %s already exists\n", filepath.Base(claudePath))
	}

	// 3. Generate AGENTS.md
	agentsMD := `# Universal AI Coding Agent Guidelines (WrongTrace)

This repository is monitored by **WrongTrace AI Observability**.

## Standard Protocols for All AI Agents (WrongStack, Cursor, Devin, Windsurf, Antigravity, Cline, Aider, Replit Agent, Zed AI, Kimi, MiniMax, ZCode, Trae, Goose, OpenHands, Copilot):
- **Pre-flight Check**: Check file fragility before heavy refactoring. If a file health score is below 40%, review recent thrash events.
- **Precision Diffs**: Prefer minimal localized AST modifications over wholesale overwrites.
- **Safety First**: Do not modify files locked by guardrails.
- **Telemetry Verification**: WrongTrace tracks token expenditure and code survival rates per model. Write clean, durable code.
`
	agentsPath := filepath.Join(dir, "AGENTS.md")
	if !fileExists(agentsPath) {
		if wErr := os.WriteFile(agentsPath, []byte(agentsMD), 0644); wErr != nil {
			fmt.Printf("  ✗ Could not create %s: %v\n", filepath.Base(agentsPath), wErr)
			writeFailures++
		} else {
			fmt.Printf("  ✓ Created %s (Universal instructions for all coding agents)\n", filepath.Base(agentsPath))
		}
	} else {
		fmt.Printf("  - %s already exists\n", filepath.Base(agentsPath))
	}

	// 4. Generate .cursorrules
	cursorRules := `# WrongTrace Rules for Cursor
- Always check if the target file has high churn before making large refactors.
- Prefer targeted semantic diffs to preserve code longevity and survival score.
- Run ` + "`wrongtrace doctor`" + ` to check local telemetry health.
`
	cursorRulesPath := filepath.Join(dir, ".cursorrules")
	if !fileExists(cursorRulesPath) {
		if wErr := os.WriteFile(cursorRulesPath, []byte(cursorRules), 0644); wErr != nil {
			fmt.Printf("  ✗ Could not create %s: %v\n", filepath.Base(cursorRulesPath), wErr)
			writeFailures++
		} else {
			fmt.Printf("  ✓ Created %s (Cursor IDE rules)\n", filepath.Base(cursorRulesPath))
		}
	} else {
		fmt.Printf("  - %s already exists\n", filepath.Base(cursorRulesPath))
	}

	// 5. Install Git Hooks if repository exists
	if err := runHook(cmd, []string{"install"}); err == nil {
		fmt.Println("  ✓ Configured Git post-commit telemetry hook")
	} else {
		fmt.Printf("  - Git hook not configured: %v\n", err)
	}

	// The closing verdict must agree with the per-file lines above it. It used to
	// be an unconditional "Setup complete!", so a read-only project directory
	// printed several "✗ Could not create" failures and then declared success at
	// exit 0 — the same self-contradiction fixed for runDoctor and runTrace.
	// A pre-existing file ("- already exists") and a non-git directory are not
	// failures, so only actual write failures are counted here.
	if writeFailures > 0 {
		fmt.Printf("\n⚠️  Setup incomplete: %d config file(s) could not be written (see above). "+
			"WrongTrace is NOT fully set up for this project.\n", writeFailures)
		return nil
	}
	fmt.Println("\n✨ Setup complete! WrongTrace is now ready to observe and guide all coding agents.")
	return nil
}

// wrongTraceHookMarker identifies hooks this tool owns: install refuses to
// replace a foreign hook and uninstall refuses to remove one. The marker is
// the full telemetry comment line the installer writes — a foreign hook that
// merely mentions WrongTrace must not be treated as ours.
const wrongTraceHookMarker = "WrongTrace automatic post-commit telemetry ping"

func runHook(cmd *cobra.Command, args []string) error {
	action := strings.ToLower(args[0])

	// Find the git directory starting from cwd and walking up. Handles both
	// a regular repo (.git is a directory) and a linked worktree (.git is a
	// "gitdir: <path>" pointer file; shared hooks live in the common dir).
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	// Git itself knows where it runs hooks from: core.hooksPath (husky),
	// submodules and linked worktrees included. The directory walk below is
	// the fallback for a machine without a git binary.
	gitHooksDir, viaGit := gitHooksPath(dir)
	var gitRoot string
	for !viaGit {
		candidate := filepath.Join(dir, ".git")
		if info, err := os.Stat(candidate); err == nil {
			if info.IsDir() {
				gitRoot = candidate
				break
			}
			if info.Mode().IsRegular() {
				if common, ok := commonDirFromGitdirFile(candidate, dir); ok {
					gitRoot = common
					break
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	if !viaGit {
		if gitRoot == "" {
			return fmt.Errorf("current directory is not a git repository (.git directory or worktree pointer not found)")
		}
		gitHooksDir = filepath.Join(gitRoot, "hooks")
	}
	_ = os.MkdirAll(gitHooksDir, 0755)
	hookFile := filepath.Join(gitHooksDir, "post-commit")

	switch action {
	case "install":
		hookScript := `#!/bin/sh
# WrongTrace automatic post-commit telemetry ping
if command -v wrongtrace >/dev/null 2>&1; then
  wrongtrace status >/dev/null 2>&1 &
fi
`
		// A user's post-commit hook (husky, custom scripts) is configuration
		// we must never destroy: refuse unless the hook is already ours.
		if existing, rErr := os.ReadFile(hookFile); rErr == nil && !strings.Contains(string(existing), wrongTraceHookMarker) {
			return fmt.Errorf("refusing to overwrite %s (existing hook is not a WrongTrace hook); merge the telemetry ping manually or remove the hook first", hookFile)
		}
		if err := os.WriteFile(hookFile, []byte(hookScript), 0755); err != nil {
			return fmt.Errorf("write git hook: %w", err)
		}
		fmt.Printf("✓ Installed WrongTrace post-commit hook at %s\n", hookFile)
	case "uninstall":
		// Same ownership rule in reverse: only remove a hook we installed.
		if existing, rErr := os.ReadFile(hookFile); rErr == nil && !strings.Contains(string(existing), wrongTraceHookMarker) {
			return fmt.Errorf("refusing to remove %s (existing hook is not a WrongTrace hook)", hookFile)
		}
		if err := os.Remove(hookFile); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove git hook: %w", err)
		}
		fmt.Printf("✓ Removed WrongTrace post-commit hook\n")
	default:
		return fmt.Errorf("unknown hook action: %s (supported: install, uninstall)", action)
	}
	return nil
}

// gitHooksPath asks git for the absolute hooks directory of the repository
// containing dir. It reports false when git is unavailable or dir is not in a
// repository.
func gitHooksPath(dir string) (string, bool) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-path", "hooks").Output()
	if err != nil {
		return "", false
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", false
	}
	return filepath.Clean(p), true
}

// commonDirFromGitdirFile resolves a `.git` pointer file ("gitdir: <path>") to
// the directory git looks up hooks in. A linked worktree's gitdir carries a
// `commondir` file naming the shared repository dir; a submodule's gitdir
// (<super>/.git/modules/<name>) has none and is its own repository, so its
// hooks are its own. Returns false when the file is not a gitdir pointer or
// its target is unusable.
func commonDirFromGitdirFile(gitFile, containingDir string) (string, bool) {
	data, err := os.ReadFile(gitFile)
	if err != nil {
		return "", false
	}
	const prefix = "gitdir:"
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	target := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if target == "" {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(containingDir, target)
	}
	// Inferring the common dir from the layout (two levels up) also matched a
	// submodule's gitdir and installed into the superproject's hooks.
	common := filepath.Clean(target)
	if raw, err := os.ReadFile(filepath.Join(common, "commondir")); err == nil {
		if c := strings.TrimSpace(string(raw)); c != "" {
			if !filepath.IsAbs(c) {
				c = filepath.Join(common, c)
			}
			common = filepath.Clean(c)
		}
	} else if parent := filepath.Dir(common); filepath.Base(parent) == "worktrees" && filepath.Base(filepath.Dir(parent)) == ".git" {
		// A worktree gitdir without commondir (older layouts): <main>/.git.
		common = filepath.Dir(parent)
	}
	if info, err := os.Stat(common); err != nil || !info.IsDir() {
		return "", false
	}
	return common, true
}

// mergeMCPServer adds the wrongtrace server to an existing .mcp.json,
// keeping every other key, and reports whether it changed the file. A file
// that is not a JSON object, or whose mcpServers is not one, is left alone.
func mergeMCPServer(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return false, fmt.Errorf("not a JSON object, left unchanged")
	}
	servers := map[string]json.RawMessage{}
	if cur, ok := doc["mcpServers"]; ok {
		if err := json.Unmarshal(cur, &servers); err != nil || servers == nil {
			return false, fmt.Errorf("mcpServers is not an object, left unchanged")
		}
	}
	if _, ok := servers["wrongtrace"]; ok {
		return false, nil
	}
	servers["wrongtrace"] = json.RawMessage(`{"command":"wrongtrace","args":["mcp"]}`)
	if doc["mcpServers"], err = json.Marshal(servers); err != nil {
		return false, err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(path, append(out, '\n'), info.Mode().Perm()); err != nil {
		return false, err
	}
	return true, nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func mustCwd() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}

func defaultDataDir() string {
	return core.UserWrongTraceDir()
}

func defaultSocketPath() string {
	if p := os.Getenv("WRONGTRACE_SOCKET"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		// go-winio requires the \\.\pipe\ prefix; plain file paths are invalid.
		return `\\.\pipe\wrongtrace`
	}
	return filepath.Join(defaultDataDir(), "wrongtrace.sock")
}
