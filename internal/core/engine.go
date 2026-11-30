// Package core wires the AST engine, filesystem watcher, IPC telemetry stream,
// and database together. It owns the active-run correlation window and
// broadcasts events to the WebSocket hub for the dashboard.
package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wrongstack/wrongtrace/internal/ast"
	"github.com/wrongstack/wrongtrace/internal/db"
	"github.com/wrongstack/wrongtrace/internal/ipc"
	"github.com/wrongstack/wrongtrace/internal/models"
	"github.com/wrongstack/wrongtrace/internal/webhook"
)

// IPCHealth is exported as an alias so the server package can reference the
// engine's health type in its EngineAPI interface without importing ipc.
type IPCHealth = ipc.FileHealthReply

func ipcHealthFromDB(h db.FileHealth) IPCHealth {
	return IPCHealth{
		FilePath:             h.FilePath,
		HealthScore:          h.HealthScore,
		IsFragile:            h.IsFragile,
		RecentThrashingCount: h.RecentThrashingCount,
		Warning:              h.Warning,
	}
}

// Config configures an Engine.
type Config struct {
	RepoName string
	Store    *db.Store
	AST      *ast.Engine
	// WatchDir is the root the filesystem watcher observes. Ignore-directory
	// filtering is evaluated relative to it; leaving it empty defers that
	// filtering entirely to the watcher. PrimeDirectory back-fills it.
	WatchDir string
}

// Engine is the heart of WrongTrace. It is safe for concurrent use and exposes
// the surface both the watcher (filesystem events) and the IPC/MCP layers
// (telemetry events) need to drive.
type Engine struct {
	cfg Config
	hub *Hub

	runMu      sync.Mutex
	activeRuns map[string]runMeta
	correlate  time.Duration
	opMu       sync.Mutex
	pendingOps map[string][]pendingFileOperation

	lockMu          sync.RWMutex
	lockedFiles     map[string]LockInfo
	projects        map[string]ProjectProfile
	activeProjectID string
	watcher         WatcherAPI
	webhooks        *webhook.Dispatcher

	indexMu     sync.RWMutex
	indexStatus IndexProgress

	primeMu     sync.Mutex
	primeCancel context.CancelFunc
	primeClosed bool

	ipcMu      sync.RWMutex
	ipcTraffic []ipc.IPCTrafficRecord

	rootMu    sync.RWMutex
	watchRoot string

	// pathLocks serializes read-snapshot -> parse -> store -> persist per file
	// so two change deliveries for one path cannot diff against the same
	// previous snapshot and emit duplicate events.
	pathLocks keyedMutex

	tombMu     sync.Mutex
	tombstones map[string]time.Time

	// samplerMu guards the webhook-occupancy sampler goroutine SetWatcher
	// starts; samplerStop closes it, samplerClosed refuses restarts after Close.
	samplerMu     sync.Mutex
	samplerStop   chan struct{}
	samplerClosed bool

	// projSaveSeq is bumped under lockMu for every registry snapshot; the
	// projects.json write happens outside lockMu under projSaveMu, and a
	// snapshot older than the last one written is dropped (latest wins).
	projSaveSeq  uint64
	projSaveMu   sync.Mutex
	projSavedSeq uint64

	cacheMu  sync.RWMutex
	cacheGen uint64
	// readGen counts file_read_events writes. Overview and ModelComparison
	// both union file_read_events into their repo-scoped run set, so they
	// change on a read event without cacheGen moving. It is tracked
	// separately so the read path can invalidate exactly those two queries
	// instead of the whole snapshot — see BumpReadGen and refreshReadDerived.
	readGen      uint64
	atlasCache   map[string]cachedAtlas
	metricsCache map[string]cachedMetrics
	recentCache  map[string]cachedRecent
	// metricsCalls coalesces concurrent snapshot builds per filter. Guarded
	// by cacheMu.
	metricsCalls map[string]*metricsCall
}

// BumpCacheGen increments the cache generation counter, invalidating in-memory Atlas, Metrics, and RecentEvents caches.
func (e *Engine) BumpCacheGen() {
	e.cacheMu.Lock()
	e.cacheGen++
	// Cached atlas snapshots can retain several megabytes of source-derived
	// symbol data per project. A generation bump makes every entry unusable, so
	// drop the maps immediately instead of retaining stale payloads until each
	// individual key happens to be requested and overwritten again.
	e.atlasCache = nil
	e.metricsCache = nil
	e.recentCache = nil
	e.cacheMu.Unlock()
}

// BumpReadGen invalidates ONLY the read-derived half of the cached metrics
// snapshot. Overview and ModelComparison both union file_read_events into
// their repo-scoped run set, so RecordReadEvent changes both without cacheGen
// moving. Tracking that separately is what lets the read path stay correct
// without a full BumpCacheGen: RecordReadEvent is the highest-frequency write
// in the system, and bumping the main generation on every read would make
// metricsCacheTTL useless during exactly the busy sessions it exists to serve.
// Only the two read-derived queries re-run; Thrashing and RecentEvents keep the
// full metricsCacheTTL.
func (e *Engine) BumpReadGen() {
	e.cacheMu.Lock()
	e.readGen++
	e.cacheMu.Unlock()
}

// runMeta is the metadata kept for an active (or recently-seen) agent run —
// just enough to back-fill run_id on subsequent AST events.
type runMeta struct {
	AgentName   string
	ModelName   string
	ProjectID   string
	ProjectSlug string
	StartedAt   time.Time
	LastSeen    time.Time
	TaskID      string
}

type pendingFileOperation struct {
	RunID      string
	ObservedAt time.Time
}

// NewEngine constructs an Engine. Pass a nil AST to skip file parsing (the MCP
// subcommand uses this since it never touches the filesystem).
func NewEngine(cfg Config) *Engine {
	loadedProjects := LoadProjectsIndex()
	settingsMu.RLock()
	settings := globalSettings
	settingsMu.RUnlock()

	// Deterministic resolution: names are not unique, and picking the first
	// match while ranging a map activated a random same-named project.
	activeProjID := ""
	if cfg.RepoName != "" && cfg.RepoName != "default" {
		if p, ok := resolveProjectRef(loadedProjects, cfg.RepoName, ""); ok {
			activeProjID = p.ID
		}
	} else if p, ok := firstActiveProject(loadedProjects); ok {
		activeProjID = p.ID
	}
	if activeProjID != "" {
		if name := loadedProjects[activeProjID].Name; name != "" {
			cfg.RepoName = name
		}
		changed := false
		for k, p := range loadedProjects {
			expectedActive := (k == activeProjID)
			if p.IsActive != expectedActive {
				p.IsActive = expectedActive
				loadedProjects[k] = p
				changed = true
			}
		}
		if changed {
			SaveProjectsIndex(loadedProjects)
		}
	}
	if cfg.RepoName == "" {
		cfg.RepoName = "default"
	}

	dispatcher := webhook.NewDispatcher(webhook.Config{
		SlackURL:      settings.SlackWebhookURL,
		DiscordURL:    settings.DiscordWebhookURL,
		GenericURL:    settings.CustomWebhookURL,
		SigningSecret: os.Getenv("WRONGTRACE_WEBHOOK_SECRET"),
	})

	e := &Engine{
		cfg:             cfg,
		watchRoot:       absClean(cfg.WatchDir),
		hub:             NewHub(),
		activeRuns:      make(map[string]runMeta),
		correlate:       10 * time.Minute,
		pendingOps:      make(map[string][]pendingFileOperation),
		lockedFiles:     make(map[string]LockInfo),
		projects:        loadedProjects,
		activeProjectID: activeProjID,
		webhooks:        dispatcher,
	}
	e.bindActiveProjectStore()
	return e
}

// bindActiveProjectStore makes a project restored as active at startup use
// its own database, as SwitchActiveProject would. The restore used to adopt
// the identity only: events went to the caller's store while the settings
// named the project's, so the dashboard showed different history after every
// restart. A project whose own database is still empty while the caller's
// store holds history is pointed at that store instead -- that is where its
// events were written -- so no recorded history drops out of view.
//
// The caller's store is not closed here: the caller owns it.
func (e *Engine) bindActiveProjectStore() {
	cur := e.cfg.Store
	p, ok := e.projects[e.activeProjectID]
	if !ok || cur == nil || p.DBPath == "" || cur.Path() == "" || normalizeRoot(p.DBPath) == normalizeRoot(cur.Path()) {
		return
	}
	own, err := db.Open(p.DBPath)
	if err != nil {
		log.Printf("projects: open %s for active project %q: %v (keeping %s)", p.DBPath, p.Name, err, cur.Path())
		return
	}
	if err := own.Migrate(); err != nil {
		_ = own.Close()
		log.Printf("projects: migrate %s for active project %q: %v (keeping %s)", p.DBPath, p.Name, err, cur.Path())
		return
	}
	ownHas, ownErr := own.HasHistory()
	curHas, curErr := cur.HasHistory()
	if ownErr == nil && curErr == nil && !ownHas && curHas {
		_ = own.Close()
		p.DBPath = cur.Path()
		e.projects[p.ID] = p
		e.persistProjects(e.snapshotProjectsLocked())
		return
	}
	e.cfg.Store = own
}

// Hub exposes the WebSocket broadcaster. The server package reads from it.
func (e *Engine) Hub() *Hub { return e.hub }

// Watcher exposes the filesystem watcher for debug endpoints (e.g. SSE fsnotify log).
func (e *Engine) Watcher() WatcherAPI { return e.watcher }

// Store exposes the underlying analytical database store.
func (e *Engine) Store() *db.Store {
	e.lockMu.RLock()
	defer e.lockMu.RUnlock()
	return e.cfg.Store
}

// repoName snapshots cfg.RepoName under lockMu. SwitchActiveProject writes the
// field under the same mutex while watcher goroutines and HTTP handlers read
// it concurrently, so an unlocked read is a data race on the string header.
func (e *Engine) repoName() string {
	e.lockMu.RLock()
	defer e.lockMu.RUnlock()
	return e.cfg.RepoName
}

// Repo returns the active repository or project name.
func (e *Engine) Repo() string {
	name := e.repoName()
	if name != "" && name != "default" {
		return name
	}
	if active := e.GetActiveProject(); active != nil && active.Name != "" {
		return active.Name
	}
	return name
}

// HandleFileChange is invoked by the watcher after the debounce timer fires.
// It re-parses the file, computes the semantic diff against the cached
// snapshot, persists each event, and broadcasts it to the WebSocket hub.
func (e *Engine) HandleFileChange(ctx context.Context, path string) {
	if e.cfg.AST == nil {
		return
	}
	// Serialize per path: the watcher fires debounce callbacks from
	// independent time.AfterFunc goroutines, and read-snapshot -> parse ->
	// store is not atomic. Two overlapping deliveries both diffed against the
	// same previous snapshot and persisted duplicate events.
	// Unsupported languages are never parsed, so they have no snapshot to
	// diff or delete: bail out before any syscall.
	if !e.parseEligible(path) {
		return
	}
	unlock := e.pathLocks.lock(path)
	defer unlock()

	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			e.handleFileGoneLocked(ctx, path)
			return
		}
		log.Printf("engine: stat %s: %v", path, err)
		return
	}
	// Skip directories, files over the shared parse ceiling (the same limit
	// PrimeDirectory applies), and ignored paths.
	if info.IsDir() || info.Size() > maxParseFileBytes || e.shouldSkip(path) {
		return
	}

	repoName := e.repoName()
	if proj, ok := e.FindProjectForFile(path); ok && proj.Name != "" {
		repoName = proj.Name
	}

	src, err := os.ReadFile(path)
	if err != nil {
		log.Printf("engine: read %s: %v", path, err)
		return
	}

	// Fast-path: if file was touched without content changes, skip AST parse and Diff entirely
	srcHash := ast.HashBytes(src)
	prev, _ := e.cfg.AST.Snapshot(path)
	if prev != nil && prev.Hash == srcHash {
		return
	}

	snap, err := e.cfg.AST.ParseHashed(path, src, srcHash)
	if err != nil || snap == nil {
		return
	}
	if prev == nil && !e.firstSightIsCreation(path, info) {
		// No cached snapshot for a file that already existed: it was skipped
		// or not yet reached by indexing, belongs to a non-active project,
		// was dropped by a project-switch Reset, or was evicted from the AST
		// cache. Diffing against nil reported EVERY declaration as ADDED on
		// the first edit. Record a silent baseline so the next edit produces
		// a true semantic diff.
		e.cfg.AST.SetSnapshot(snap)
		return
	}
	res := ast.Diff(repoName, prev, snap)
	e.cfg.AST.SetSnapshot(snap)

	if len(res.Events) == 0 {
		return
	}
	e.persistAndBroadcast(res)
}

// handleFileGoneLocked emits a DELETED event for every cached node in the
// now-gone file, then drops the snapshot. Callers must hold the path lock.
func (e *Engine) handleFileGoneLocked(_ context.Context, path string) {
	if e.cfg.AST == nil {
		return
	}
	repoName := e.repoName()
	if proj, ok := e.FindProjectForFile(path); ok && proj.Name != "" {
		repoName = proj.Name
	}
	prev, ok := e.cfg.AST.Snapshot(path)
	if !ok || prev == nil {
		return
	}
	e.cfg.AST.Forget(path)
	// DELETED is being reported for these symbols; remember it so a
	// re-creation of the same path reports ADDED instead of a silent baseline.
	e.recordTombstone(path, time.Now())
	res := ast.Diff(repoName, prev, nil)
	e.persistAndBroadcast(res)
}

// persistAndBroadcast writes each event to the DB and pushes it to the WS hub.
// run_id is back-filled from the most recent active run when one exists within
// the correlation window.
func (e *Engine) persistAndBroadcast(res ast.DiffResult) {
	if len(res.Events) == 0 {
		return
	}
	var runID, attributionSource string
	var attributionConfidence float64
	if len(res.Events) > 0 {
		runID = e.fileOperationRunID(res.Events[0].FilePath, res.Events[0].OccurredAt)
	}
	if runID != "" {
		attributionSource = "tool_path"
		attributionConfidence = 0.95
	} else {
		runID = e.recentRunID(res.Events[0].FilePath)
		if runID != "" {
			attributionSource = "single_active_run"
			attributionConfidence = 0.60
		} else {
			attributionSource = "unknown"
		}
	}
	// Every event in one diff result originates from the same file, so the
	// store handle and repo attribution are resolved once instead of per event.
	store := e.Store()
	// Diff stamps every event with the repo its caller resolved, so the
	// project lookup (Abs/Clean/ToLower over every registered root) is only
	// needed for events that arrive without one.
	defaultRepo := ""
	for _, ev := range res.Events {
		if ev.RepoName == "" {
			defaultRepo = e.repoName()
			if p, ok := e.FindProjectForFile(res.Events[0].FilePath); ok && p.Name != "" {
				defaultRepo = p.Name
			}
			break
		}
	}
	events := make([]ast.Event, len(res.Events))
	recs := make([]db.EventRecord, len(res.Events))
	for i, ev := range res.Events {
		if runID != "" && ev.RunID == "" {
			ev.RunID = runID
		}
		repo := ev.RepoName
		if repo == "" {
			repo = defaultRepo
		}
		events[i] = ev
		recs[i] = db.EventRecord{
			EventID:               newID(),
			RunID:                 ev.RunID,
			RepoName:              repo,
			FilePath:              ev.FilePath,
			Signature:             ev.Signature,
			NodeType:              string(ev.NodeType),
			Action:                string(ev.Action),
			BodyHash:              ev.BodyHash,
			LOC:                   ev.LOC,
			StartLine:             ev.StartLine,
			EndLine:               ev.EndLine,
			DiffSnippet:           ev.DiffSnippet,
			AddedLines:            ev.AddedLines,
			DeletedLines:          ev.DeletedLines,
			AttributionSource:     attributionSource,
			AttributionConfidence: attributionConfidence,
			OccurredAt:            ev.OccurredAt,
		}
	}
	// One transaction per file transition. If the batch fails, retry row by
	// row so one bad row cannot drop its siblings, and only broadcast what
	// was actually persisted.
	persisted := make([]bool, len(recs))
	if store == nil || store.InsertEvents(recs) == nil {
		for i := range persisted {
			persisted[i] = true
		}
	} else {
		for i, rec := range recs {
			if err := store.InsertEvent(rec); err != nil {
				log.Printf("engine: insert event %s: %v", rec.EventID, err)
				continue
			}
			persisted[i] = true
		}
	}
	for i, ev := range events {
		if persisted[i] {
			e.hub.Broadcast(WSEvent{Type: "code_event", Payload: ev, EventID: recs[i].EventID})
		}
	}
	if len(res.Events) > 0 {
		e.BumpCacheGen()
	}
}

// absClean normalizes a directory into an absolute, cleaned path. An empty or
// unresolvable input yields "", which callers read as "no root known".
func absClean(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	return filepath.Clean(abs)
}

// adoptWatchRoot records the directory the engine observes unless one is
// already known. PrimeDirectory calls it so the daemon and the tests share
// the same ignore scoping without extra wiring.
func (e *Engine) adoptWatchRoot(dir string) {
	root := absClean(dir)
	if root == "" {
		return
	}
	e.rootMu.Lock()
	defer e.rootMu.Unlock()
	if e.watchRoot == "" {
		e.watchRoot = root
	}
}

// setWatchRoot unconditionally replaces the watch root; SwitchActiveProject
// uses it so root-relative hints follow the active project.
func (e *Engine) setWatchRoot(dir string) {
	root := absClean(dir)
	if root == "" {
		return
	}
	e.rootMu.Lock()
	e.watchRoot = root
	e.rootMu.Unlock()
}

// WatchRoot returns the directory ignore rules are scoped to, or "" when the
// engine has not been given one.
func (e *Engine) WatchRoot() string {
	e.rootMu.RLock()
	defer e.rootMu.RUnlock()
	return e.watchRoot
}

// ignoredPathSegment reports whether any segment of the path names an
// ignored directory (case-insensitive, via the shared isIgnoredDir
// predicate). Callers must pass a path already scoped to a project root --
// see shouldSkip.
func ignoredPathSegment(path string) bool {
	norm := filepath.ToSlash(path)
	for len(norm) > 0 {
		idx := strings.IndexByte(norm, '/')
		var seg string
		if idx == -1 {
			seg = norm
			norm = ""
		} else {
			seg = norm[:idx]
			norm = norm[idx+1:]
		}
		if isIgnoredDir(seg) {
			return true
		}
	}
	return false
}

// parseEligible reports whether a file should be parsed into the AST cache by
// language. The size ceiling (maxParseFileBytes) is enforced by each caller
// from the file info it already holds; this used to os.Stat every file a
// second time, once per file on every indexing pass. Directory-ignore
// filtering is deliberately NOT part of this — PrimeDirectory's walk already
// prunes ignored subtrees with filepath.SkipDir, and re-checking segments
// here would false-positive on workspaces whose own root (or an ancestor)
// happens to be named like an ignore entry (e.g. a workspace named "bin").
func (e *Engine) parseEligible(path string) bool {
	return ast.DetectLanguage(path) != ast.LangUnknown
}

// shouldSkip filters files we never want to watch: ignored directories,
// unsupported languages, and pathologies like very large generated bundles.
//
// The ignore check runs against the path RELATIVE to the watch root. Matching
// the absolute path made every ancestor segment count, so a checkout living
// under /tmp, ~/build or C:in matched the ignore list at its own root and
// every file in the project was silently dropped -- exactly the false
// positive parseEligible documents. Without a known root (and for paths
// outside it) the watcher, which prunes ignored subtrees at registration
// time, remains the only filter.
func (e *Engine) shouldSkip(path string) bool {
	if !e.parseEligible(path) {
		return true
	}
	root := e.WatchRoot()
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return ignoredPathSegment(rel)
}

// Run performs lightweight in-memory cleanup and low-frequency retention
// maintenance until ctx is done. Go's runtime owns GC pacing; this loop does
// not force collections or memory scavenges.
func (e *Engine) Run(ctx context.Context) {
	runTicker := time.NewTicker(2 * time.Minute)
	retentionTicker := time.NewTicker(24 * time.Hour)
	// Planner statistics: first refresh once startup has settled, then a few
	// times a day. Not at startup itself, which must stay fast.
	optimizeTimer := time.NewTimer(10 * time.Minute)
	defer runTicker.Stop()
	defer retentionTicker.Stop()
	defer optimizeTimer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-optimizeTimer.C:
			if st := e.Store(); st != nil {
				if err := st.Optimize(); err != nil {
					log.Printf("db: optimize planner statistics: %v", err)
				}
			}
			optimizeTimer.Reset(6 * time.Hour)
		case <-runTicker.C:
			e.pruneActiveRuns()
			// Guardrail locks and pending file-operation hints carry their own
			// expiry; sweeping them here keeps the per-edit hot paths read-only
			// instead of mutating maps under full locks on every check.
			e.sweepExpiredLocks()
			e.prunePendingOps()
		case <-retentionTicker.C:
			days := e.GetSettings().AutoPruneDays
			if days <= 0 {
				continue
			}
			deleted, err := e.ClearStale(days)
			if err != nil {
				log.Printf("retention: prune telemetry older than %d days: %v", days, err)
			} else if deleted > 0 {
				log.Printf("retention: pruned %d telemetry rows older than %d days", deleted, days)
			}
		}
	}
}

func (e *Engine) pruneActiveRuns() {
	e.runMu.Lock()
	defer e.runMu.Unlock()
	cutoff := time.Now().Add(-e.correlate)
	for id, meta := range e.activeRuns {
		if meta.LastSeen.Before(cutoff) {
			delete(e.activeRuns, id)
		}
	}
}

// ----------------------------------------------------
// Telemetry sink (IPC + MCP)
// ----------------------------------------------------

// ReportRun is invoked by the IPC server for "telemetry/report_run". It writes
// the agent_runs row, records the run in the in-memory active set, and
// broadcasts a "run" event for the dashboard badge.
// RunTotals returns the stored totals of a run, so a reporter that tracks
// running totals (the proxy) can resume a run it no longer holds in memory.
// ok is false when the run is unknown or the store cannot answer.
func (e *Engine) RunTotals(runID string) (prompt, completion int64, costUSD float64, ok bool) {
	store := e.Store()
	if store == nil || runID == "" {
		return 0, 0, 0, false
	}
	prompt, completion, costUSD, ok, err := store.RunTotals(runID)
	if err != nil {
		log.Printf("engine: run totals %s: %v", runID, err)
		return 0, 0, 0, false
	}
	return prompt, completion, costUSD, ok
}

func (e *Engine) ReportRun(p ipc.TelemetryReport) error {
	if p.RunID == "" {
		return errors.New("run_id is required")
	}

	if p.AgentName == "" {
		if p.ProjectSlug != "" || p.ProjectID != "" {
			p.AgentName = "WrongStack"
		} else {
			p.AgentName = "Agent"
		}
	}

	if p.ModelName == "" || models.IsJunkModel(p.ModelName) {
		p.ModelName = "unknown-model"
	}

	// Auto-compute cost if not explicitly passed by agent but tokens are provided
	if p.CostUSD <= 0 && (p.PromptTokens > 0 || p.CompletionTokens > 0) {
		p.CostUSD = models.Global.CalculateCost(p.ModelName, p.PromptTokens, p.CompletionTokens)
	}

	rec := db.RunRecord{
		RunID:            p.RunID,
		TaskID:           p.TaskID,
		AgentName:        p.AgentName,
		ModelName:        p.ModelName,
		Provider:         p.Provider,
		PromptTokens:     p.PromptTokens,
		CompletionTokens: p.CompletionTokens,
		CostUSD:          p.CostUSD,
		Intent:           p.Intent,
		CreatedAt:        time.Now().UTC(),
	}
	st := e.Store()
	if st == nil {
		return fmt.Errorf("active store is not initialized")
	}
	if err := st.UpsertRun(rec); err != nil {
		return fmt.Errorf("upsert run: %w", err)
	}
	e.runMu.Lock()
	if _, exists := e.activeRuns[p.RunID]; !exists && len(e.activeRuns) > 250 {
		cutoff := time.Now().Add(-e.correlate)
		for id, m := range e.activeRuns {
			if m.LastSeen.Before(cutoff) {
				delete(e.activeRuns, id)
			}
		}
		// If still exceeding cap, evict oldest entries
		if len(e.activeRuns) > 250 {
			var oldestID string
			var oldestTime time.Time
			for id, m := range e.activeRuns {
				if oldestTime.IsZero() || m.LastSeen.Before(oldestTime) {
					oldestTime = m.LastSeen
					oldestID = id
				}
			}
			if oldestID != "" {
				delete(e.activeRuns, oldestID)
			}
		}
	}
	existing, exists := e.activeRuns[p.RunID]
	startedAt := rec.CreatedAt
	if exists && !existing.StartedAt.IsZero() {
		startedAt = existing.StartedAt
	}
	e.activeRuns[p.RunID] = runMeta{
		AgentName:   p.AgentName,
		ModelName:   p.ModelName,
		ProjectID:   p.ProjectID,
		ProjectSlug: p.ProjectSlug,
		StartedAt:   startedAt,
		LastSeen:    rec.CreatedAt,
		TaskID:      p.TaskID,
	}
	e.runMu.Unlock()
	e.BumpCacheGen()
	e.hub.Broadcast(WSEvent{Type: "run_reported", Payload: rec})
	return nil
}

// ModelCatalog returns all available AI models and their token pricing specs.
func (e *Engine) ModelCatalog() []models.ModelInfo {
	return models.Global.AllModels()
}

// ProviderCatalog returns all AI providers, their API endpoints, SDK adapters, and hosted models.
func (e *Engine) ProviderCatalog() []models.ProviderInfo {
	return models.Global.AllProviders()
}

// UpsertModel updates or adds a custom model into the catalog.
func (e *Engine) UpsertModel(m models.ModelInfo) {
	models.Global.Upsert(m)
}

// CalculateCost computes total dollar spend from tokens for a specific model.
func (e *Engine) CalculateCost(model string, promptTokens, completionTokens int64) float64 {
	return models.Global.CalculateCost(model, promptTokens, completionTokens)
}

// SyncModelsDev fetches live model pricing from models.dev/api.json and merges it into the registry.
func (e *Engine) SyncModelsDev() (int, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get("https://models.dev/api.json")
	if err != nil {
		return 0, fmt.Errorf("fetch models.dev: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("models.dev returned status %d", resp.StatusCode)
	}

	data, err := readModelsDevResponse(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("read response body: %w", err)
	}

	return models.Global.ImportModelsDevJSON(data)
}

const maxModelsDevResponseBytes = 64 * 1024 * 1024

func readModelsDevResponse(r io.Reader) ([]byte, error) {
	return readBoundedResponse(r, maxModelsDevResponseBytes)
}

func readBoundedResponse(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("models.dev response exceeds %d bytes", limit)
	}
	return data, nil
}

// ReportRunMCP adapts the MCP tool's flat arguments into a full run record,
// generating a run_id when the agent did not supply one. It returns the run_id
// so the MCP tool response can surface it.
func (e *Engine) ReportRunMCP(model, provider, taskID, intent string, promptTokens, completionTokens int64, cost float64) (string, error) {
	runID := newID()
	err := e.ReportRun(ipc.TelemetryReport{
		RunID:            runID,
		TaskID:           taskID,
		AgentName:        "MCP",
		ModelName:        model,
		Provider:         provider,
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		CostUSD:          cost,
		Intent:           intent,
	})
	if err != nil {
		return "", err
	}
	return runID, nil
}

// FileHealth is invoked by IPC and MCP clients for the fragility guardrail.
func (e *Engine) FileHealth(path string) (IPCHealth, error) {
	return e.FileHealthIn(path, "")
}

// FileHealthIn is FileHealth limited to repo ("" picks fileScope's default).
func (e *Engine) FileHealthIn(path, repo string) (IPCHealth, error) {
	store := e.Store()
	if store == nil {
		return IPCHealth{FilePath: path, HealthScore: 100}, nil
	}
	h, err := store.FileHealth(path, e.fileScope(path, repo))
	if err != nil {
		return IPCHealth{}, err
	}
	res := ipcHealthFromDB(h)
	if locked, lockInfo := e.IsFileLocked(path); locked {
		res.IsLocked = true
		res.LockReason = lockInfo.Reason
		res.LockOwner = lockInfo.Owner
		// res.LockOwnerRunID is deliberately NOT stamped. It is the
		// credential Engine.UnlockFile verifies, so a health reply — which any
		// agent may request about any file — must not carry another agent's
		// authorization material. The IPC and MCP file_health surfaces each
		// blanked this field on their own copy while the HTTP /api/file/health
		// handler serialized the engine reply verbatim, leaving the credential
		// reachable there; withholding it at the single producer closes every
		// surface at once instead of per egress. The holder's name, reason and
		// expiry remain for diagnostics.
		if !lockInfo.ExpiresAt.IsZero() {
			exp := lockInfo.ExpiresAt
			res.LockExpiresAt = &exp
		}
	}
	return res, nil
}

// Ping verifies the daemon is alive.
func (e *Engine) Ping() error { return nil }

// RecordReadEvent writes a file read/inspection event into analytical storage and broadcasts it.
func (e *Engine) RecordReadEvent(rec db.FileReadRecord) error {
	if rec.FilePath == "" {
		return nil
	}
	if rec.ReadID == "" {
		rec.ReadID = newID()
	}
	if rec.RepoName == "" {
		rec.RepoName = e.repoName()
		if proj, ok := e.FindProjectForFile(rec.FilePath); ok {
			rec.RepoName = proj.Name
		}
	}
	if rec.ModelName == "" || models.IsJunkModel(rec.ModelName) {
		rec.ModelName = "unknown-model"
	}
	if rec.CostUSD <= 0 && rec.PromptTokens > 0 {
		rec.CostUSD, _ = models.Global.CalculateCostDetailed(rec.Provider, rec.ModelName, rec.PromptTokens, 0, rec.CachedTokens)
	}
	if rec.ReadTime.IsZero() {
		rec.ReadTime = time.Now().UTC()
	}
	if rec.RunID == "" {
		rec.RunID = e.recentRunID(rec.FilePath)
	}

	store := e.Store()
	if store != nil {
		if err := store.InsertReadEvent(rec); err != nil {
			return fmt.Errorf("insert read event: %w", err)
		}
	}
	// Only the read-derived half of the metrics snapshot is invalidated. It is
	// NOT true that the snapshot is "derived from code events and runs" alone:
	// Overview and ModelComparison both union file_read_events into their
	// repo-scoped run set (internal/db/db.go:243, internal/db/queries.go:654),
	// so a read event changes both. Bumping the main generation here instead
	// would make metricsCacheTTL useless — reads arrive dozens of times per
	// agent turn. Thrashing and RecentEvents come from code_node_events only and
	// deliberately keep the full TTL.
	e.BumpReadGen()
	e.hub.Broadcast(WSEvent{Type: "file_read_event", Payload: rec, EventID: rec.ReadID})
	return nil
}

// GetFileReadStats returns aggregated read metrics for a given file.
func (e *Engine) GetFileReadStats(filePath string) (db.FileReadStats, error) {
	return e.GetFileReadStatsIn(filePath, "")
}

// GetFileReadStatsIn is GetFileReadStats limited to repo ("" picks
// fileScope's default).
func (e *Engine) GetFileReadStatsIn(filePath, repo string) (db.FileReadStats, error) {
	store := e.Store()
	if store == nil {
		return db.FileReadStats{FilePath: filePath}, nil
	}
	return store.GetFileReadStats(filePath, e.fileScope(filePath, repo))
}

// fileScope is the repository label a per-file query is limited to. Every
// project's events share the active store, and a project-relative path
// ("main.go") suffix-matches the same file in all of them, so answers mixed
// projects and a calm file could be blocked for another project's churn.
// An explicit filter wins; an absolute path belongs to the project that holds
// it; a relative one to the active project, as relative tool paths already
// resolve against its root. With no project to go by, nothing is filtered.
func (e *Engine) fileScope(path string, repoFilter ...string) string {
	if len(repoFilter) > 0 && repoFilter[0] != "" {
		return repoFilter[0]
	}
	if filepath.IsAbs(path) {
		if p, ok := e.FindProjectForFile(path); ok {
			return p.Name
		}
		return ""
	}
	if active := e.GetActiveProject(); active != nil {
		return active.Name
	}
	return ""
}

// GetRecentEvents returns the most recent code mutation and diff events.
func (e *Engine) GetRecentEvents(limit int, repoFilter ...string) ([]db.EventRecord, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	var filter string
	if len(repoFilter) > 0 && repoFilter[0] != "" {
		filter = repoFilter[0]
	} else if active := e.GetActiveProject(); active != nil && active.Name != "" {
		filter = active.Name
	}
	return store.RecentEvents(limit, filter)
}

// cachedRecent memoizes one since-less, file-less RecentEventsFiltered result
// per (limit, repo) key, mirroring the Metrics/Atlas gen+TTL pattern: the
// dashboard's every-10s recent-events polls stop re-running the 500-row SQL
// while nothing changed. Cursored (since) or file-scoped queries always hit
// the store directly so incremental fetches stay exact.
type cachedRecent struct {
	gen      uint64
	cachedAt time.Time
	events   []db.EventRecord
}

const recentCacheTTL = 2 * time.Second

// GetRecentEventsFiltered queries recent events with flexible repository, file, and timestamp constraints.
func (e *Engine) GetRecentEventsFiltered(limit int, repo string, filePath string, since time.Time) ([]db.EventRecord, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	cacheable := filePath == "" && since.IsZero()
	key := fmt.Sprintf("%d\x00%s", limit, repo)
	// gen is captured before the query: a write landing while it runs bumps
	// cacheGen, and stamping the pre-write rows with the post-write
	// generation served them as current until the TTL expired.
	var gen uint64
	if cacheable {
		e.cacheMu.RLock()
		gen = e.cacheGen
		if cached, ok := e.recentCache[key]; ok && cached.gen == gen && time.Since(cached.cachedAt) < recentCacheTTL {
			e.cacheMu.RUnlock()
			return cached.events, nil
		}
		e.cacheMu.RUnlock()
	}
	events, err := store.RecentEventsFiltered(limit, repo, filePath, since)
	if err != nil {
		return nil, err
	}
	if cacheable {
		e.cacheMu.Lock()
		// The key embeds a client-controlled limit; wholesale-clear past the
		// cap so arbitrary ?limit= values cannot grow the map without bound.
		if len(e.recentCache) >= 64 {
			e.recentCache = make(map[string]cachedRecent)
		}
		if e.recentCache == nil {
			e.recentCache = make(map[string]cachedRecent)
		}
		e.recentCache[key] = cachedRecent{gen: gen, cachedAt: time.Now(), events: events}
		e.cacheMu.Unlock()
	}
	return events, nil
}

// GetRecentFileEvents returns recent diff and AST events specifically matching a file.
func (e *Engine) GetRecentFileEvents(filePath string, limit int) ([]db.EventRecord, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	return store.RecentFileEvents(filePath, limit)
}

// GetRecentFileReads returns the most recent read records across the system, optionally filtered by repo_name.
func (e *Engine) GetRecentFileReads(limit int, repoFilter ...string) ([]db.FileReadRecord, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	var filter string
	if len(repoFilter) > 0 && repoFilter[0] != "" {
		filter = repoFilter[0]
	} else if active := e.GetActiveProject(); active != nil && active.Name != "" {
		filter = active.Name
	}
	return store.GetRecentFileReads(limit, filter)
}

// GetFileReadHeatmap returns line range frequencies for a file.
func (e *Engine) GetFileReadHeatmap(filePath string, repoFilter ...string) ([]db.LineReadHeatmap, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	return store.GetFileReadHeatmap(filePath, e.fileScope(filePath, repoFilter...))
}

// GetSymbolHistory returns the chronological evolution and revision history of an AST symbol.
func (e *Engine) GetSymbolHistory(filePath, signature string, limit int, repoFilter ...string) ([]db.SymbolHistoryRecord, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	return store.SymbolHistory(filePath, signature, limit, e.fileScope(filePath, repoFilter...))
}

// GetFileModelActivity returns per-model read vs write activity breakdown for a file.
func (e *Engine) GetFileModelActivity(filePath string, repoFilter ...string) ([]db.ModelActivitySummary, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	return store.FileModelActivity(filePath, e.fileScope(filePath, repoFilter...))
}

// GetAllFileModelActivity returns aggregated model activity across all files.
func (e *Engine) GetAllFileModelActivity(limit int) ([]db.ModelActivitySummary, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	return store.AllFileModelActivity(limit)
}

// GetModelFrictionReport returns inter-agent cross-thrashing and collision analytics.
func (e *Engine) GetModelFrictionReport(limit int) (*db.InterAgentFrictionReport, error) {
	store := e.Store()
	if store == nil {
		return nil, nil
	}
	return store.ModelFrictionMatrix(limit)
}

// IndexStatus returns the current codebase indexing progress and stats.
func (e *Engine) IndexStatus() IndexProgress {
	e.indexMu.RLock()
	defer e.indexMu.RUnlock()
	return e.indexStatus
}

// RecordIPCTraffic stores and broadcasts a live JSON-RPC interaction from an IPC client (e.g. WrongStack).
func (e *Engine) RecordIPCTraffic(rec ipc.IPCTrafficRecord) {
	rec = compactIPCTraffic(rec)
	e.ipcMu.Lock()
	if e.ipcTraffic == nil {
		e.ipcTraffic = make([]ipc.IPCTrafficRecord, 0, 100)
	}
	if len(e.ipcTraffic) >= 100 {
		copy(e.ipcTraffic, e.ipcTraffic[1:])
		e.ipcTraffic[len(e.ipcTraffic)-1] = rec
	} else {
		e.ipcTraffic = append(e.ipcTraffic, rec)
	}
	e.ipcMu.Unlock()

	if e.hub != nil {
		e.hub.Broadcast(WSEvent{
			Type:    "ipc_traffic",
			Payload: ipcTrafficSummary(rec),
		})
	}
}

// GetIPCTraffic returns recent recorded IPC interactions in reverse chronological order.
func (e *Engine) GetIPCTraffic() []ipc.IPCTrafficRecord {
	e.ipcMu.RLock()
	defer e.ipcMu.RUnlock()
	if len(e.ipcTraffic) == 0 {
		return []ipc.IPCTrafficRecord{}
	}
	out := make([]ipc.IPCTrafficRecord, len(e.ipcTraffic))
	copy(out, e.ipcTraffic)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// recentRunID returns a run only when exactly one run is active in the
// correlation window. With concurrent agents, "last seen wins" silently
// assigns another model's edit to the newest telemetry report; ambiguous
// events must remain unattributed unless a path-scoped tool hint exists.
func (e *Engine) recentRunID(filePath string) string {
	// Only runs that may belong to the edited file's project count: a single
	// agent active in another workspace was credited with every unattributed
	// edit here (ActiveRuns, which applies the same rule, showed no agent).
	proj, scoped := e.FindProjectForFile(filePath)
	e.runMu.Lock()
	defer e.runMu.Unlock()
	cutoff := time.Now().Add(-e.correlate)
	var onlyID string
	active := 0
	for id, meta := range e.activeRuns {
		if meta.LastSeen.Before(cutoff) {
			delete(e.activeRuns, id)
			continue
		}
		if scoped && !runInProject(meta, proj) {
			continue
		}
		active++
		onlyID = id
	}
	if active == 1 {
		return onlyID
	}
	return ""
}

// idRand buffers CSPRNG output so event IDs do not pay a syscall per event.
// A single refill serves 256 IDs; ids are still drawn from crypto/rand. off
// starts past the buffer so the first call triggers a refill instead of
// handing out zero bytes.
var idRand = struct {
	sync.Mutex
	buf [4096]byte
	off int
}{off: 4096}

// newID returns a random 16-byte hex identifier for DB primary keys.
func newID() string {
	idRand.Mutex.Lock()
	if idRand.off+16 > len(idRand.buf) {
		if _, err := rand.Read(idRand.buf[:]); err != nil {
			idRand.Mutex.Unlock()
			return "00000000000000000000000000000000"
		}
		idRand.off = 0
	}
	b := idRand.buf[idRand.off : idRand.off+16]
	idRand.off += 16
	idRand.Mutex.Unlock()

	var out [32]byte
	hex.Encode(out[:], b)
	return string(out[:])
}
