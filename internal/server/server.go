// Package server exposes the embedded React dashboard and JSON API. It binds
// chi routes for /api/*, upgrades /api/ws to WebSocket via gorilla, and serves
// web/dist/* with SPA fallback so client-side routes work on refresh.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/wrongstack/wrongtrace/internal/core"
	"github.com/wrongstack/wrongtrace/internal/db"
	"github.com/wrongstack/wrongtrace/internal/ingest"
	"github.com/wrongstack/wrongtrace/internal/ipc"
	"github.com/wrongstack/wrongtrace/internal/models"
	"github.com/wrongstack/wrongtrace/internal/profiler"
	"github.com/wrongstack/wrongtrace/internal/proxy"
)

// EngineAPI is the slice of *core.Engine the HTTP layer needs. Declared as an
// interface so handlers can be exercised with a fake in tests.
type EngineAPI interface {
	Metrics(repoFilter ...string) (core.MetricsSnapshot, error)
	ThrashingRows(repoFilter ...string) ([]db.ThrashingRow, error)
	ModelRows(repoFilter ...string) ([]db.ModelRow, error)
	Atlas(repoFilter ...string) (core.AtlasSnapshot, error)
	FileHealth(path string) (core.IPCHealth, error)
	FileHealthIn(path, repo string) (core.IPCHealth, error)
	CheckGuardrail(path string) (core.GuardrailResult, error)
	CheckGuardrailIn(path, repo string) (core.GuardrailResult, error)
	LockFile(path, reason string) core.LockInfo
	LockFileWithOptions(path, reason, owner, ownerRunID string, ttl time.Duration) core.LockInfo
	TryLockFile(path, reason, owner, ownerRunID string, ttl time.Duration, force bool) (core.LockInfo, error)
	UnlockFile(path, ownerRunID string) error
	IsFileLocked(path string) (bool, core.LockInfo)
	ListLocks() []core.LockInfo
	ReportRun(p ipc.TelemetryReport) error
	ModelCatalog() []models.ModelInfo
	ProviderCatalog() []models.ProviderInfo
	UpsertModel(m models.ModelInfo)
	CalculateCost(model string, promptTokens, completionTokens int64) float64
	SyncModelsDev() (int, error)
	ListProjects() []core.Project
	GetProject(id string) (core.ProjectProfile, error)
	AddProject(name, path string) (core.Project, error)
	PreviewFromWrongStack() (core.PreviewFromWrongStackResult, error)
	ImportFromWrongStack(roots []string) (core.ImportFromWrongStackResult, error)
	UpdateProject(p core.ProjectProfile) (core.ProjectProfile, error)
	SwitchActiveProject(id string) (*core.ProjectProfile, error)
	RescanProject(id string) (*core.ProjectProfile, error)
	RescanAllProjects() []core.ProjectProfile
	RemoveProject(id string) error
	GetSettings() core.AppSettings
	UpdateSettings(s core.AppSettings) (core.AppSettings, error)
	VacuumDB() error
	ClearStale(days int) (int64, error)
	GetRecentEvents(limit int, repoFilter ...string) ([]db.EventRecord, error)
	GetRecentEventsFiltered(limit int, repo string, filePath string, since time.Time) ([]db.EventRecord, error)
	GetSymbolHistory(filePath, signature string, limit int, repoFilter ...string) ([]db.SymbolHistoryRecord, error)
	GetFileModelActivity(filePath string, repoFilter ...string) ([]db.ModelActivitySummary, error)
	GetAllFileModelActivity(limit int) ([]db.ModelActivitySummary, error)
	GetModelFrictionReport(limit int) (*db.InterAgentFrictionReport, error)
	GetFileReadStats(filePath string) (db.FileReadStats, error)
	GetFileReadStatsIn(filePath, repo string) (db.FileReadStats, error)
	GetRecentFileReads(limit int, repoFilter ...string) ([]db.FileReadRecord, error)
	GetRecentFileEvents(filePath string, limit int) ([]db.EventRecord, error)
	GetFileReadHeatmap(filePath string, repoFilter ...string) ([]db.LineReadHeatmap, error)
	GetIPCTraffic() []ipc.IPCTrafficRecord
	GetIPCTrafficSummaries() []ipc.IPCTrafficRecord
	GetIPCTrafficRecord(id string) (ipc.IPCTrafficRecord, bool)
	IndexStatus() core.IndexProgress
	Hub() *core.Hub
	Store() *db.Store
	Repo() string
}

// Config configures a Server.
type Config struct {
	Port int
	// Host is the interface the HTTP listener binds to. Empty defaults to
	// loopback: the dashboard and gateway are single-user surfaces, so binding
	// all interfaces ("0.0.0.0") must stay an explicit opt-in. Binding a
	// non-loopback interface without an AuthToken logs a loud warning — the
	// API can delete projects, rewrite settings, and release guardrail locks.
	Host   string
	Engine *core.Engine
	// SocketPath is the IPC endpoint (UDS / named pipe) the daemon bound, if
	// any. Reported via /api/health so the dashboard can show agents the real
	// connect path instead of guessing platform defaults.
	SocketPath string
	// BuildVersion identifies the running daemon in diagnostics and settings.
	BuildVersion string
	// AuthToken turns on bearer-token authentication on every non-static
	// route (/api, /proxy, /v1, WebSocket). Empty keeps the historical
	// unauthenticated loopback behavior. Falls back to WRONGTRACE_TOKEN when
	// unset so operators never have to plumb it through code.
	AuthToken string
	// BaseContext, when set, is the parent context of every request. The
	// daemon passes its lifetime context so long-lived handlers (SSE streams,
	// WebSockets, streaming proxy relays) observe shutdown instead of pinning
	// goroutines past it.
	BaseContext context.Context
}

// allowedHostsEnv lists extra Host names (comma-separated) the DNS-rebinding
// guard accepts, e.g. "host.docker.internal" for a container reaching a
// daemon bound to 0.0.0.0. IP literals and localhost are always accepted.
const allowedHostsEnv = "WRONGTRACE_ALLOWED_HOSTS"

// authCookieName carries the per-process session nonce minted by GET /auth so
// the browser dashboard can authenticate (browsers cannot attach Authorization
// headers to plain navigation or asset requests).
const authCookieName = "wrongtrace_session"

// Server bundles the HTTP listener and chi router.
type Server struct {
	cfg      Config
	router   chi.Router
	hs       *http.Server
	hsMu     sync.Mutex
	handlers *Handlers // kept for shutdown-time proxy finalize draining

	authToken    string // expected shared secret; empty disables enforcement
	sessionNonce string // random value accepted as the auth cookie
	allowedHosts []string
}

// New constructs a Server with all routes wired.
func New(cfg Config) *Server {
	if cfg.Engine == nil {
		panic("server: engine is required")
	}
	s := &Server{cfg: cfg}
	s.authToken = cfg.AuthToken
	if s.authToken == "" {
		s.authToken = os.Getenv("WRONGTRACE_TOKEN")
	}
	if s.authToken != "" {
		nonce := make([]byte, 24)
		if _, err := rand.Read(nonce); err == nil {
			s.sessionNonce = hex.EncodeToString(nonce)
			log.Printf("http: authentication enabled (token source: %s)",
				map[bool]string{true: "config", false: "WRONGTRACE_TOKEN"}[cfg.AuthToken != ""])
		} else {
			log.Printf("http: session nonce unavailable (%v); header/query token auth still enforced", err)
		}
	}
	for _, h := range strings.Split(os.Getenv(allowedHostsEnv), ",") {
		if h = normalizeHostName(h); h != "" {
			s.allowedHosts = append(s.allowedHosts, h)
		}
	}
	s.router = s.buildRouter()
	return s
}

// Start begins listening. It returns when the listener fails or ctx-style
// shutdown is initiated via Shutdown.
func (s *Server) Start() error {
	host := s.cfg.Host
	if host == "" {
		host = "127.0.0.1"
	}
	addr := net.JoinHostPort(host, strconv.Itoa(s.cfg.Port))
	if !isLoopbackHost(host) && s.authToken == "" {
		log.Printf("http: WARNING: binding %s exposes an UNAUTHENTICATED API that can delete projects, "+
			"rewrite settings, and release guardrail locks to every reachable host. Set WRONGTRACE_TOKEN.",
			host)
	}
	hs := s.newHTTPServer(addr)
	s.setHS(hs)
	log.Printf("http: listening on http://%s", addr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newHTTPServer builds the listener config Start serves with.
func (s *Server) newHTTPServer(addr string) *http.Server {
	hs := &http.Server{
		Addr:              addr,
		Handler:           s.router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	if base := s.cfg.BaseContext; base != nil {
		hs.BaseContext = func(net.Listener) context.Context { return base }
	}
	return hs
}

// Shutdown gracefully drains in-flight requests. Safe to call before Start
// (returns nil) or concurrently with it.
func (s *Server) Shutdown(ctx context.Context) error {
	hs := s.currentHS()
	if hs == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	err := hs.Shutdown(ctx)
	// The listener is down and every handler has returned, so no new proxy
	// finalize jobs can appear; let the queued telemetry finish writing.
	if s.handlers != nil && s.handlers.Proxy != nil {
		s.handlers.Proxy.Close()
	}
	return err
}

// loopbackCORS answers preflights and marks responses readable only for
// loopback origins (any port). Cross-origin reads are never legitimate for
// this daemon: the dashboard is served same-origin and the vite dev server
// proxies API calls server-side.
func loopbackCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			if isLoopbackOrigin(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-WrongTrace-Token")
				w.Header().Set("Access-Control-Max-Age", "300")
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			} else if !isSameOriginRequest(origin, r) {
				http.Error(w, "cross-origin request rejected", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// isSameOriginRequest accepts Origin == Host only when hostGuard vetted the
// Host first. A bare comparison is exactly what DNS rebinding defeats: a page
// on attacker.test:3444 re-resolved to 127.0.0.1 sends Origin and Host that
// match each other while naming the attacker's domain.
func isSameOriginRequest(origin string, r *http.Request) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || r == nil {
		return false
	}
	return hostVerified(r) && strings.EqualFold(u.Host, r.Host)
}

type ctxKey int

const hostVerifiedKey ctxKey = iota

// hostVerified reports whether the request passed hostGuard.
func hostVerified(r *http.Request) bool {
	v, _ := r.Context().Value(hostVerifiedKey).(bool)
	return v
}

// normalizeHostName strips brackets, a trailing root dot, and case.
func normalizeHostName(h string) string {
	h = strings.TrimSpace(h)
	h = strings.TrimSuffix(strings.Trim(h, "[]"), ".")
	return strings.ToLower(h)
}

// hostGuard blocks DNS rebinding. When the daemon is bound to loopback, or no
// token protects it, the Host header must name the daemon: localhost, an IP
// literal (a literal involves no DNS, so it cannot be rebound — and a page
// served from it is the daemon itself), the configured bind host, or an entry
// in WRONGTRACE_ALLOWED_HOSTS. A token-protected non-loopback bind accepts any
// Host, since the token is what stands between the network and the API.
func (s *Server) hostGuard(next http.Handler) http.Handler {
	enforce := isLoopbackHost(s.cfg.Host) || s.authToken == ""
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if enforce && !s.hostAllowed(r.Host) {
			writeError(w, http.StatusForbidden,
				"request Host not allowed (DNS rebinding protection); use localhost or an IP address, or add the name to "+allowedHostsEnv)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), hostVerifiedKey, true)))
	})
}

func (s *Server) hostAllowed(hostport string) bool {
	h := hostport
	if hh, _, err := net.SplitHostPort(hostport); err == nil {
		h = hh
	}
	h = normalizeHostName(h)
	switch {
	case h == "", h == "localhost":
		return true
	case net.ParseIP(h) != nil:
		return true
	}
	if bind := normalizeHostName(s.cfg.Host); bind != "" && h == bind {
		return true
	}
	for _, a := range s.allowedHosts {
		if h == a {
			return true
		}
	}
	return false
}

// healthDetailAllowed gates the diagnostic fields of /api/health (repo name,
// IPC socket path, WebSocket client count). With a token they require the
// same credentials as the rest of the API; without one only loopback peers
// get them. The liveness fields stay public either way.
func (s *Server) healthDetailAllowed(r *http.Request) bool {
	if s.authToken != "" {
		return s.authorized(r)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// isLoopbackHost reports whether a bind host only accepts local traffic.
func isLoopbackHost(host string) bool {
	if host == "" || strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// tokenAuth enforces the shared secret on every non-static route when
// WRONGTRACE_TOKEN (or Config.AuthToken) is set. Static dashboard files stay
// open so a browser can load the SPA; the SPA then authenticates its API
// calls via the session cookie minted by GET /auth.
func (s *Server) tokenAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.authToken == "" || !routeRequiresAuth(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.authorized(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="wrongtrace"`)
			writeError(w, http.StatusUnauthorized,
				"authentication required: send Authorization: Bearer <WRONGTRACE_TOKEN>, "+
					"X-WrongTrace-Token, ?token=, or open /auth?token=<token> once to mint a session cookie")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/proxy") || strings.HasPrefix(r.URL.Path, "/v1") {
			s.stripDaemonCredentials(r)
		}
		next.ServeHTTP(w, r)
	})
}

// stripDaemonCredentials removes WrongTrace's own credentials from a gateway
// request before the proxy forwards it. The proxy copies Authorization,
// Cookie and the raw query upstream, so a client authenticating with
// `Authorization: Bearer <WRONGTRACE_TOKEN>` or `?token=` sent the daemon's
// admin token to the LLM provider. A Bearer value that is NOT the daemon
// token (the provider key) is left alone.
func (s *Server) stripDaemonCredentials(r *http.Request) {
	r.Header.Del("X-WrongTrace-Token")
	if auth := r.Header.Get("Authorization"); len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") &&
		subtle.ConstantTimeCompare([]byte(strings.TrimSpace(auth[7:])), []byte(s.authToken)) == 1 {
		r.Header.Del("Authorization")
	}
	if r.URL.RawQuery != "" {
		parts := strings.Split(r.URL.RawQuery, "&")
		kept := parts[:0]
		for _, part := range parts {
			k, v, _ := strings.Cut(part, "=")
			if key, err := url.QueryUnescape(k); err == nil && key == "token" {
				if val, err := url.QueryUnescape(v); err == nil && subtle.ConstantTimeCompare([]byte(val), []byte(s.authToken)) == 1 {
					continue
				}
			}
			kept = append(kept, part)
		}
		r.URL.RawQuery = strings.Join(kept, "&")
	}
	if _, err := r.Cookie(authCookieName); err == nil {
		cookies := r.Cookies()
		r.Header.Del("Cookie")
		for _, c := range cookies {
			if c.Name != authCookieName {
				r.AddCookie(c)
			}
		}
	}
}

// routeRequiresAuth covers every data-bearing surface: the JSON API
// (including WebSocket), the LLM gateway proxy, and OTLP ingest. /api/health
// stays open — tooling probes it for liveness and it leaks nothing beyond a
// process marker. "/" and asset paths are exempt so the SPA shell loads.
func routeRequiresAuth(path string) bool {
	if path == "/api/health" {
		return false
	}
	return strings.HasPrefix(path, "/api") ||
		strings.HasPrefix(path, "/proxy") ||
		strings.HasPrefix(path, "/v1")
}

// authorized checks, in order of preference: the per-process session cookie,
// X-WrongTrace-Token, an Authorization: Bearer header, or ?token=. All
// comparisons are constant-time. The token itself never travels in a cookie.
func (s *Server) authorized(r *http.Request) bool {
	if c, err := r.Cookie(authCookieName); err == nil && s.sessionNonce != "" &&
		subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.sessionNonce)) == 1 {
		return true
	}
	tok := r.Header.Get("X-WrongTrace-Token")
	if tok == "" {
		if auth := r.Header.Get("Authorization"); len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
			tok = strings.TrimSpace(auth[7:])
		}
	}
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	if tok == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(tok), []byte(s.authToken)) == 1
}

// handleAuthLogin validates ?token= against the configured secret and mints
// the HttpOnly session cookie the browser dashboard uses afterwards.
func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if s.authToken == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	tok := r.URL.Query().Get("token")
	if tok == "" || s.sessionNonce == "" ||
		subtle.ConstantTimeCompare([]byte(tok), []byte(s.authToken)) != 1 {
		http.Error(w, "invalid or missing token", http.StatusForbidden)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    s.sessionNonce,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((7 * 24 * time.Hour).Seconds()),
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// setHS/currentHS guard the *http.Server handoff between Start (writer) and
// Shutdown (reader). The unsynchronized field access was a genuine data race
// surfaced by -race on the CI runner (Start writing s.hs at the same moment
// Shutdown read it).
func (s *Server) setHS(hs *http.Server) {
	s.hsMu.Lock()
	s.hs = hs
	s.hsMu.Unlock()
}

func (s *Server) currentHS() *http.Server {
	s.hsMu.Lock()
	defer s.hsMu.Unlock()
	return s.hs
}

func (s *Server) buildRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	// middleware.RealIP is deliberately NOT used. It rewrites r.RemoteAddr from
	// client-supplied X-Forwarded-For / X-Real-IP / True-Client-IP headers
	// (GHSA-3fxj-6jh8-hvhx), and nothing terminates in front of this daemon to
	// sanitize them. Keeping it would let any caller forge the client IP that
	// requestLogger logs and that the gateway proxy records into telemetry.
	r.Use(requestLogger)
	r.Use(middleware.Recoverer)
	// Host validation runs before CORS: the same-origin shortcut in CORS and
	// the WebSocket origin check trust only a Host this guard accepted.
	r.Use(s.hostGuard)
	// Loopback CORS only. The dashboard is served same-origin and the vite
	// dev server proxies API calls server-side, so no cross-origin reads are
	// ever legitimate; a "*" policy would let any webpage the developer
	// opens read the unauthenticated API (telemetry, traffic records, cost
	// data) and drive destructive endpoints.
	r.Use(loopbackCORS)
	r.Use(s.tokenAuth)

	r.Get("/auth", s.handleAuthLogin)

	var store *db.Store
	if s.cfg.Engine != nil {
		store = s.cfg.Engine.Store()
	}
	var hub *core.Hub
	if s.cfg.Engine != nil {
		hub = s.cfg.Engine.Hub()
	}

	h := &Handlers{
		Engine:       s.cfg.Engine,
		SocketPath:   s.cfg.SocketPath,
		BuildVersion: s.cfg.BuildVersion,
		HealthDetail: s.healthDetailAllowed,
		Profiler: profiler.NewCollector(profiler.Config{
			Store: store,
			GetStore: func() *db.Store {
				if s.cfg.Engine != nil {
					return s.cfg.Engine.Store()
				}
				return store
			},
			OnTrace: func(ev profiler.TraceEvent) {
				if hub != nil {
					hub.Broadcast(core.WSEvent{
						Type:    "profiler_trace",
						Payload: ev,
					})
				}
			},
		}),
		Proxy: proxy.NewGatewayProxy(proxy.Config{
			Reporter: s.cfg.Engine,
			OnTraffic: func(rec proxy.ProxyTrafficRecord) {
				if s.cfg.Engine != nil {
					// Every read row of this turn used to carry the whole
					// assistant reply, duplicating it N times in SQLite.
					readIntent := shortIntent(rec.AssistantReply)
					// The exchange has ONE usage block and read rows are summed
					// downstream: only its first read carries it (copying it
					// onto every parallel read multiplied tokens and cost).
					usageTaken := false
					for i, tc := range rec.ToolCalls {
						if tc.TargetFile != "" && ingest.IsFileModifyingTool(tc.Name) {
							s.cfg.Engine.RegisterFileOperation(tc.TargetFile, rec.RunID, rec.Timestamp)
						}
						if tc.TargetFile != "" && ingest.IsFileReadingTool(tc.Name) {
							var args map[string]interface{}
							_ = json.Unmarshal([]byte(tc.Arguments), &args)
							sLine, eLine, lCount := ingest.ExtractLineRange(args)
							// Gemini tool calls carry no id; keyed by id alone,
							// every read after the first collided and was dropped.
							callID := tc.ID
							if callID == "" {
								callID = fmt.Sprintf("#%d", i)
							}
							read := db.FileReadRecord{
								ReadID:         fmt.Sprintf("gw-read-%s-%s", rec.ID, callID),
								SessionID:      rec.RunID,
								RunID:          rec.RunID,
								RepoName:       rec.ProjectSlug,
								FilePath:       tc.TargetFile,
								AgentName:      rec.AgentName,
								ModelName:      rec.Model,
								Provider:       rec.Provider,
								ToolName:       tc.Name,
								StartLine:      sLine,
								EndLine:        eLine,
								LinesReadCount: lCount,
								Intent:         readIntent,
								ReadTime:       rec.Timestamp,
							}
							if !usageTaken {
								read.PromptTokens, read.CachedTokens, read.CostUSD = rec.PromptTokens, rec.CachedTokens, rec.CostUSD
								usageTaken = true
							}
							_ = s.cfg.Engine.RecordReadEvent(read)
						}
					}
					if s.cfg.Engine.Hub() != nil {
						// The browser only uses this event as an invalidation signal.
						// Broadcasting full prompt/response bodies here duplicated the
						// subsequent HTTP fetch and transiently pinned large LLM payloads.
						s.cfg.Engine.Hub().Broadcast(core.WSEvent{
							Type: "proxy_traffic",
							Payload: map[string]interface{}{
								"id":           rec.ID,
								"timestamp":    rec.Timestamp,
								"project_id":   rec.ProjectID,
								"project_slug": rec.ProjectSlug,
							},
						})
					}
				}
			},
		}),
	}
	s.handlers = h
	r.Route("/api", func(r chi.Router) {
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "route not found: "+r.Method+" "+r.URL.Path)
		})
		r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed: "+r.Method+" "+r.URL.Path)
		})

		r.Get("/health", h.Health)
		r.Post("/telemetry", h.ReportTelemetry)
		r.Post("/telemetry/report", h.ReportTelemetry)
		r.Get("/metrics/overview", h.Overview)
		r.Get("/metrics/thrashing", h.Thrashing)
		r.Get("/metrics/models", h.Models)
		r.Get("/metrics/recent", h.RecentEvents)
		r.Get("/events/recent", h.RecentEvents)
		r.Get("/events", h.RecentEvents)
		r.Get("/metrics/friction", h.ModelFriction)
		r.Get("/metrics/cross-thrash", h.ModelFriction)
		r.Get("/cross-thrash", h.ModelFriction)
		r.Get("/friction", h.ModelFriction)
		r.Get("/atlas", h.Atlas)
		r.Get("/atlas/status", h.AtlasStatus)
		r.Get("/file/health", h.FileHealth)
		r.Get("/guardrail/check", h.CheckGuardrail)
		r.Get("/guardrail/locks", h.ListLocks)
		r.Get("/guardrails/locks", h.ListLocks)
		r.Post("/guardrail/lock", h.LockFile)
		r.Post("/guardrail/unlock", h.UnlockFile)

		// File Read Tracing & Context Hotspots
		r.Get("/reads/recent", h.GetRecentReads)
		r.Get("/files/reads", h.GetFileReadStats)
		r.Get("/file/reads", h.GetFileReadStats)
		r.Get("/files/heatmap", h.GetFileReadHeatmap)
		r.Get("/file/heatmap", h.GetFileReadHeatmap)
		r.Get("/files/activity", h.FileModelActivity)
		r.Get("/file/activity", h.FileModelActivity)
		r.Get("/ipc/traffic", h.GetIPCTraffic)
		r.Get("/ipc/traffic/{id}", h.GetIPCTrafficRecord)

		// AST Symbol History & Evolution Lineage
		r.Get("/symbol/history", h.SymbolHistory)
		r.Get("/symbols/history", h.SymbolHistory)
		r.Get("/node/history", h.SymbolHistory)
		r.Get("/nodes/history", h.SymbolHistory)

		r.Get("/proxy/routes", h.ListProxyRoutes)
		r.Post("/proxy/routes", h.UpsertProxyRoute)
		r.Delete("/proxy/routes/{id}", h.DeleteProxyRoute)
		r.Get("/proxy/traffic", h.ListProxyTraffic)
		r.Get("/proxy/traffic/{id}", h.GetProxyTraffic)
		r.Delete("/proxy/traffic", h.ClearProxyTraffic)

		r.Get("/projects", h.ListProjects)
		r.Post("/projects", h.AddProject)
		r.Get("/projects/import/wrongstack", h.PreviewFromWrongStack)
		r.Post("/projects/import/wrongstack", h.ImportFromWrongStack)
		r.Post("/projects/rescan", h.RescanAllProjects)
		r.Get("/projects/{id}", h.GetProject)
		r.Put("/projects/{id}", h.UpdateProject)
		r.Post("/projects/{id}/activate", h.SwitchActiveProject)
		r.Post("/projects/{id}/rescan", h.RescanProject)
		r.Delete("/projects/{id}", h.RemoveProject)

		r.Get("/settings", h.GetSettings)
		r.Post("/settings", h.UpdateSettings)
		r.Post("/settings/vacuum", h.VacuumDB)
		r.Post("/settings/clear-stale", h.ClearStale)

		r.Get("/models/catalog", h.ModelCatalog)
		r.Get("/models/providers", h.ProviderCatalog)
		r.Post("/models/catalog", h.UpsertModel)
		r.Post("/models/sync", h.SyncModels)
		r.Post("/models/calculate-cost", h.CalculateCost)

		// Universal Runtime & Profiler Telemetry endpoints
		r.Post("/profiler/ingest", h.IngestProfiler)
		r.Post("/profiler/otlp/v1/traces", h.IngestOTLPTraces)
		r.Get("/profiler/traces", h.GetProfilerTraces)
		r.Get("/profiler/hotspots", h.GetProfilerHotspots)
		r.Get("/profiler/overview", h.GetProfilerOverview)

		r.Get("/ws", h.WebSocket)

		// Debug: SSE stream of captured fsnotify events (path, op, timestamp, sem occupancy).
		// Enable via watcher.Config{DebugFSEvents: true}.
		if w := s.cfg.Engine.Watcher(); w != nil {
			if h := w.Handler(); h != nil {
				r.Get("/debug/fsnotify", h.ServeHTTP)
			}
		}
	})

	// Standard OpenTelemetry OTLP endpoint support at root /v1/traces
	r.Post("/v1/traces", h.IngestOTLPTraces)

	// Transparent AI Gateway routes for LLM proxies and OpenAI / Anthropic / Gemini endpoints.
	r.Handle("/proxy/*", h.Proxy)
	r.Handle("/proxy", h.Proxy)
	r.Handle("/v1/*", h.Proxy)
	r.Handle("/v1", h.Proxy)

	// Static React assets with SPA fallback. WebDistFS lives in the root
	// package's embed.go and returns the web/dist sub-filesystem.
	if distFS, err := WebDistFS(); err == nil {
		fileServer := http.FileServer(http.FS(distFS))
		r.Handle("/*", spaHandler(distFS, fileServer))
	} else {
		log.Printf("http: web/dist not embedded: %v (dashboard disabled)", err)
		r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("WrongTrace daemon running; web/dist not embedded.\n"))
		})
	}

	return r
}

// spaHandler serves a file if it exists, otherwise falls back to index.html so
// React Router URLs do not 404 on hard refresh.
func spaHandler(distFS fs.FS, fileServer http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "" || path == "/" {
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}
		probe := path[1:]
		if _, err := fs.Stat(distFS, probe); err != nil {
			ext := strings.ToLower(filepath.Ext(probe))
			if ext != "" && ext != ".html" {
				http.NotFound(w, r)
				return
			}
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	}
}

// requestLogger logs proxy traffic and errors by default, and all HTTP requests if WRONGTRACE_LOG_ALL_HTTP=1.
func requestLogger(next http.Handler) http.Handler {
	logAll := os.Getenv("WRONGTRACE_LOG_ALL_HTTP") == "1" || os.Getenv("WRONGTRACE_VERBOSE") == "true"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		duration := time.Since(start)
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}

		path := r.URL.Path

		category := "HTTP"
		switch {
		case strings.HasPrefix(path, "/proxy") || strings.HasPrefix(path, "/v1/chat") || strings.HasPrefix(path, "/v1/messages") || (strings.HasPrefix(path, "/v1/") && !strings.HasPrefix(path, "/v1/traces")):
			category = "PROXY"
		case strings.HasPrefix(path, "/api/ws") || path == "/ws":
			category = "WS"
		case strings.HasPrefix(path, "/api"):
			category = "API"
		case strings.HasPrefix(path, "/v1/traces") || strings.HasPrefix(path, "/profiler"):
			category = "OTLP"
		}

		// PROXY handles its own detailed lifecycle logging with internal Request IDs.
		if category == "PROXY" {
			if status >= 500 {
				log.Printf("[%s] %d %s %s (%v, %d bytes)", category, status, r.Method, path, duration.Round(time.Millisecond/10), ww.BytesWritten())
			}
			return
		}

		// Only error responses (status >= 400) or explicit WRONGTRACE_LOG_ALL_HTTP=1 are logged for API/OTLP/WS.
		if !logAll && status < 400 {
			return
		}

		if (path == "/api/health" || path == "/api/atlas/status" || path == "/favicon.ico") && status == http.StatusOK {
			return
		}

		log.Printf("[%s] %d %s %s (%v, %d bytes)", category, status, r.Method, path, duration.Round(time.Millisecond/10), ww.BytesWritten())
	})
}

// maxReadIntentLen bounds the reply excerpt stored as a gateway read's intent.
const maxReadIntentLen = 200

// shortIntent returns a rune-safe prefix of reply suitable for an intent label.
func shortIntent(reply string) string {
	if len(reply) <= maxReadIntentLen {
		return reply
	}
	cut := maxReadIntentLen
	for cut > 0 && !utf8.RuneStart(reply[cut]) {
		cut--
	}
	return reply[:cut] + "…"
}
