package app

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"

	"config-editor/internal/config"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed templates/static
var staticFS embed.FS

type App struct {
	cfg       *config.Config
	sessions  *SessionStore
	limits    *LoginLimiter
	audit     *AuditWriter
	resolver  *PathResolver
	tree      *TreeBuilder
	collector *FileCollector
	search    *SearchRunner
	git       *GitTracker
	history   *HistoryStore
	metrics   *Metrics
	tmpl      *template.Template
	users     *UserStore
	prefs     *PrefsStore
	drafts    *DraftStore
}

func New(cfg *config.Config) (*App, error) {
	resolver, err := NewPathResolver(cfg.Roots)
	if err != nil {
		return nil, err
	}
	audit, err := NewAuditWriter(cfg.AuditLog)
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("").Funcs(template.FuncMap{
		"safeHTML": func(s string) template.HTML { return template.HTML(s) },
	}).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}

	var sessions *SessionStore = NewSessionStore()
	var users *UserStore
	var prefs *PrefsStore
	if cfg.DataDir != "" {
		sessions, err = NewPersistentSessionStore(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		users, err = LoadUserStore(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		prefs, err = NewPrefsStore(filepath.Join(cfg.DataDir, "prefs"))
		if err != nil {
			return nil, err
		}
		// Seed env-configured passwords into the hash store on first boot;
		// later they only act as fallback when no hash exists.
		for _, u := range []struct{ name, pass string }{
			{cfg.Username, cfg.Password},
			{"ad", cfg.AdPass},
			{"ts", cfg.TsPass},
		} {
			if err := users.Seed(u.name, u.pass); err != nil {
				return nil, fmt.Errorf("seed user %s: %w", u.name, err)
			}
		}
	} else {
		// Memory-only mode (tests): env passwords, no persistence.
		users = &UserStore{users: make(map[string]string)}
		prefs = &PrefsStore{}
		for _, u := range []struct{ name, pass string }{
			{cfg.Username, cfg.Password},
			{"ad", cfg.AdPass},
			{"ts", cfg.TsPass},
		} {
			if u.pass != "" {
				if hash, err := HashPassword(u.pass); err == nil {
					users.users[u.name] = hash
				}
			}
		}
	}

	a := &App{
		cfg:       cfg,
		sessions:  sessions,
		limits:    NewLoginLimiter(),
		audit:     audit,
		resolver:  resolver,
		tree:      NewTreeBuilder(cfg.Roots, cfg.RootOrder),
		collector: NewFileCollector(cfg.Roots, cfg.RootOrder),
		git:       NewGitTracker(cfg.Roots, cfg.NoGit),
		history:   NewHistoryStore(cfg.Roots),
		metrics:   NewMetrics(),
		tmpl:      tmpl,
		users:     users,
		prefs:     prefs,
		drafts:    NewDraftStore(cfg.Roots),
	}
	a.search = NewSearchRunner(a.collector, a.resolver)
	go a.sessions.Cleanup()
	go a.drafts.CleanupLoop(context.Background())
	return a, nil
}

func (a *App) logf(format string, args ...interface{}) {
	log.Printf(format, args...)
}

// verifyPassword authenticates a user: bcrypt hash store first, env password
// as fallback (constant-time compare). Once a hash exists for the user the
// env password no longer works — deleting users.json is the documented
// operator recovery path. Returns the group restriction (nil = admin).
func (a *App) verifyPassword(username, password string) ([]string, bool) {
	if a.users != nil && a.users.Has(username) {
		if a.users.Verify(username, password) {
			return a.groupsFor(username), true
		}
		return nil, false
	}
	if constantTimeEq(username, a.cfg.Username) && constantTimeEq(password, a.cfg.Password) {
		return nil, true
	}
	if a.cfg.AdPass != "" && constantTimeEq(username, "ad") && constantTimeEq(password, a.cfg.AdPass) {
		return []string{"ad"}, true
	}
	if a.cfg.TsPass != "" && constantTimeEq(username, "ts") && constantTimeEq(password, a.cfg.TsPass) {
		return []string{"ts"}, true
	}
	return nil, false
}

func (a *App) groupsFor(username string) []string {
	switch username {
	case "ad":
		return []string{"ad"}
	case "ts":
		return []string{"ts"}
	default:
		return nil
	}
}

func (a *App) writeAudit(r *http.Request, entry AuditEntry) {
	sess := sessionFromCtx(r)
	if sess != nil {
		entry.User = sess.Username
		entry.SessionID = shortHash(sessionTokenFromCtx(r))
	}
	entry.IP = clientIP(r)
	entry.UserAgent = r.UserAgent()
	entry.RequestID = requestIDFromCtx(r)
	a.audit.Write(entry)
	a.metrics.auditWrites.Add(1)
}

func shortHash(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/login", a.handleLogin)
	mux.HandleFunc("/logout", a.handleLogout)
	mux.HandleFunc("/", a.handleIndex)
	mux.HandleFunc("/api/tree", a.routeMetric("/api/tree", a.handleTree))
	mux.HandleFunc("/api/file", a.routeMetric("/api/file", a.handleFile))
	mux.HandleFunc("/api/validate", a.routeMetric("/api/validate", a.handleValidate))
	mux.HandleFunc("/api/file/new", a.routeMetric("/api/file/new", a.handleFileNew))
	mux.HandleFunc("/api/file/rename", a.routeMetric("/api/file/rename", a.handleFileRename))
	mux.HandleFunc("/api/dir/new", a.routeMetric("/api/dir/new", a.handleDirNew))
	mux.HandleFunc("/api/search", a.routeMetric("/api/search", a.handleSearch))
	mux.HandleFunc("/api/replace", a.routeMetric("/api/replace", a.handleReplace))
	mux.HandleFunc("/api/copy", a.routeMetric("/api/copy", a.handleCopy))
	mux.HandleFunc("/api/download", a.routeMetric("/api/download", a.handleDownload))
	mux.HandleFunc("/api/upload", a.routeMetric("/api/upload", a.handleUpload))
	mux.HandleFunc("/api/user/password", a.routeMetric("/api/user/password", a.handleUserPassword))
	mux.HandleFunc("/api/user/prefs", a.routeMetric("/api/user/prefs", a.handleUserPrefs))
	mux.HandleFunc("/api/draft", a.routeMetric("/api/draft", a.handleDraft))
	mux.HandleFunc("/api/history", a.routeMetric("/api/history", a.handleHistory))
	mux.HandleFunc("/api/history/restore", a.routeMetric("/api/history/restore", a.handleHistoryRestore))
	mux.HandleFunc("/api/audit", a.routeMetric("/api/audit", a.adminOnly(a.handleAuditQuery)))
	mux.HandleFunc("/healthz", a.handleHealth)
	mux.HandleFunc("/version", a.handleVersion)
	mux.HandleFunc("/metrics", a.adminOnly(a.handleMetrics))
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSubFS()))))

	// Middleware execution order (outermost runs first):
	//   recover → requestID → requestLog → securityHeaders → auth → csrf
	//              → maxBody → methodRewrite → mux
	// auth must run before csrf so csrf can read the session from context.
	var h http.Handler = mux
	h = a.methodRewriteMiddleware(h)
	h = a.maxBodyMiddleware(h)
	h = a.csrfMiddleware(h)
	h = a.authMiddleware(h)
	h = a.securityHeadersMiddleware(h)
	h = a.requestLogMiddleware(h)
	h = requestIDMiddleware(h)
	h = a.recoverMiddleware(h)
	return h
}

func staticSubFS() fs.FS {
	sub, err := fs.Sub(staticFS, "templates/static")
	if err != nil {
		log.Fatalf("static sub fs: %v", err)
	}
	return sub
}

func (a *App) routeMetric(route string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.metrics.Request(route)
		h(w, r)
	}
}

func (a *App) adminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionFromCtx(r)
		if sess == nil || sess.Groups != nil {
			http.Error(w, "admin only", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}
