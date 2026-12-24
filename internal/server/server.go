package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"pocketmark/internal/aitagging"
	"pocketmark/internal/backup"
	"pocketmark/internal/fault"
	"pocketmark/internal/observability"
	"pocketmark/internal/store"
	"pocketmark/internal/version"
	"pocketmark/internal/webui"
)

type Server struct {
	tagging           *aitagging.Tagging
	backupEnv         backup.Environment
	telegramTransport http.RoundTripper
	Store             *store.Store
	observer          *observability.Observer
	token             string
	secure            bool
	origin            string
	mux               *http.ServeMux
	requests          chan struct{}
	iconRequests      chan struct{}
	imports           chan struct{}
	loginMu           sync.Mutex
	loginAttempts     map[netip.Addr]loginWindow
	trustedProxies    []netip.Prefix
	authRequests      chan struct{}
	healthRequests    chan struct{}
	metricsRequests   chan struct{}
	passwordMu        sync.Mutex
	totpNow           func() time.Time
	rateLimit         *requestLimiter
}

func New(s *store.Store, token, origin string, secure bool, observers ...*observability.Observer) *Server {
	a := &Server{Store: s, token: token, origin: strings.TrimSuffix(origin, "/"), secure: secure, mux: http.NewServeMux(), requests: make(chan struct{}, 8), iconRequests: make(chan struct{}, 2), imports: make(chan struct{}, 1), authRequests: make(chan struct{}, 2), healthRequests: make(chan struct{}, 2), metricsRequests: make(chan struct{}, 2), loginAttempts: make(map[netip.Addr]loginWindow), totpNow: time.Now}
	a.rateLimit = newRequestLimiter(10, 100)
	if len(observers) > 0 && observers[0] != nil {
		a.observer = observers[0]
	} else {
		a.observer = observability.New(nil, nil)
	}
	a.mux.HandleFunc("GET /metrics", a.metrics)
	a.registerAccount(a.mux)
	a.registerMFA(a.mux)
	a.registerSessionSecurity(a.mux)
	a.registerLibrary(a.mux)
	a.registerDAV(a.mux)
	a.registerAssets(a.mux)
	a.registerBackups(a.mux)
	a.registerAITagging(a.mux)
	a.registerFiles(a.mux)
	a.mux.HandleFunc("POST /api/login", a.login)
	a.mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("pocketmark"); err == nil {
			if err = a.Store.RevokeSession(r.Context(), a.sessionHash(cookie.Value)); err != nil {
				observability.Error(r.Context(), "session_revoke_failed", fault.Wrap("session.revoke", err))
				fail(w, 503, "session could not be revoked; retry signing out")
				return
			}
		}
		http.SetCookie(w, &http.Cookie{Name: "pocketmark", Value: "", Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		respond(w, 200, map[string]bool{"ok": true})
	})
	a.mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]any{"authenticated": true, "version": version.Version})
	})
	a.mux.HandleFunc("GET /api/stats", a.stats)
	a.mux.HandleFunc("GET /api/tags", a.tags)
	a.mux.HandleFunc("GET /api/tags/browse", a.browseTags)
	a.mux.HandleFunc("GET /api/collections", a.collections)
	a.mux.HandleFunc("POST /api/collections", a.createCollection)
	a.mux.HandleFunc("DELETE /api/collections/{id}", a.deleteCollection)
	a.mux.HandleFunc("GET /api/links", a.links)
	a.mux.HandleFunc("POST /api/links", a.createLink)
	a.mux.HandleFunc("GET /api/links/{id}", a.getLink)
	a.mux.HandleFunc("PUT /api/links/{id}", a.updateLink)
	a.mux.HandleFunc("DELETE /api/links/{id}", a.deleteLink)
	a.mux.HandleFunc("POST /api/links/{id}/capture", a.captureLink)
	a.mux.HandleFunc("GET /api/links/{id}/archive", a.archive)
	a.mux.HandleFunc("POST /api/import", a.importData)
	a.mux.HandleFunc("GET /api/export", a.exportData)
	a.mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "endpoint not found") })
	a.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if e := s.Ping(ctx); e != nil {
			observability.Error(r.Context(), "health_check_failed", fault.Wrap("database.ping", e))
			fail(w, 503, "database unavailable")
			return
		}
		respond(w, 200, map[string]string{"status": "ok"})
	})
	a.mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]string{"status": "ok"})
	})
	assets, _ := fs.Sub(webui.Files, "static")
	a.mux.Handle("GET /", http.FileServer(http.FS(assets)))
	return a
}
func (a *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, pattern := a.mux.Handler(r)
	a.observer.HTTP(w, r, observability.Route(pattern), a.serveHTTP)
}
func (a *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-src 'self'; worker-src 'self'; manifest-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if r.URL.Path == "/asset-preview.html" {
		// Only the trusted preview shell needs inline saved styles and blob frames.
		// The library policy stays unchanged; untrusted HTML gets a nested sandbox.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline' data:; img-src data:; font-src data:; frame-src blob:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	}
	extension := extensionOrigin(r.Header.Get("Origin"))
	isDAV := strings.HasPrefix(r.URL.Path, "/dav/")
	if extension && (strings.HasPrefix(r.URL.Path, "/api/") || isDAV) {
		w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Expose-Headers", "Retry-After, X-Request-ID")
		if isDAV {
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Depth, Destination, Overwrite, If-Match, If-None-Match")
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, PUT, DELETE, OPTIONS, PROPFIND, MOVE, MKCOL")
			w.Header().Set("Access-Control-Expose-Headers", "ETag, Last-Modified, Content-Length, Retry-After, X-Request-ID")
		}
	}
	if !a.admitRequest(w, r) {
		return
	}
	if extension && (strings.HasPrefix(r.URL.Path, "/api/") || isDAV) && r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/dav/") || r.URL.Path == "/metrics" {
		w.Header().Set("Cache-Control", "no-store")
	}
	// The embedded fonts change only with a release; a day of caching avoids refetching them on every page load.
	if strings.HasPrefix(r.URL.Path, "/fonts/") {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	// Public authentication bodies cannot occupy the library's work slots.
	slots := a.requests
	if publicAuthPath(r.URL.Path) || r.URL.Path == "/api/reauth" || strings.HasPrefix(r.URL.Path, "/api/mfa/") {
		slots = a.authRequests
		if r.Method == "POST" {
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(5 * time.Second))
		}
	} else if r.URL.Path == "/healthz" {
		slots = a.healthRequests
	} else if r.URL.Path == "/metrics" {
		// Scrapes must stay observable while library requests hold every general slot.
		slots = a.metricsRequests
	} else if r.URL.Path == "/livez" {
		slots = nil
	}
	if slots != nil {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			fail(w, 503, "server busy; try again shortly")
			return
		}
	}
	if r.Method != "GET" && r.Method != "HEAD" && !(!publicAuthPath(r.URL.Path) && extension && (strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || (isDAV && strings.HasPrefix(r.Header.Get("Authorization"), "Basic ")))) {
		// An exact Origin check protects both login and cookie-authenticated mutations.
		if o := r.Header.Get("Origin"); o != "" {
			expected := a.origin
			if expected == "" {
				scheme := "http"
				if r.TLS != nil {
					scheme = "https"
				}
				expected = scheme + "://" + r.Host
			}
			if o != expected {
				fail(w, 403, "origin rejected")
				return
			}
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			fail(w, 403, "cross-site request rejected")
			return
		}
	}
	if r.URL.Path == "/metrics" {
		// A hung PostgreSQL must not hold a scrape, or its slot, past the budget:
		// authentication and the backup read both run under this deadline.
		ctx, cancel := context.WithTimeout(r.Context(), metricsRequestTimeout)
		defer cancel()
		*r = *r.WithContext(ctx)
	}
	if !a.authorize(w, r) {
		return
	}
	a.mux.ServeHTTP(w, r)
}

func secretEqual(x, y string) bool {
	// Password verifiers are fixed-length PBKDF2 outputs. Usernames are not secrets;
	// returning early for unequal lengths does not expose password contents.
	return subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1
}
func (a *Server) sessionHash(value string) string {
	h := hmac.New(sha256.New, []byte(a.token))
	h.Write([]byte(value))
	return hex.EncodeToString(h.Sum(nil))
}
func (a *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body, 4096) {
		return
	}
	if body.Username == "" || len(body.Username) > 120 || body.Password == "" || len(body.Password) > 1024 {
		fail(w, 400, "username and password required")
		return
	}
	if !a.allowLogin(r) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "too many login attempts; retry in a minute")
		return
	}
	// Do not build a CPU-bound password queue behind unauthenticated requests.
	if !a.passwordMu.TryLock() {
		w.Header().Set("Retry-After", "1")
		fail(w, 429, "authentication busy; retry shortly")
		return
	}
	defer a.passwordMu.Unlock()
	account, err := a.Store.Account(r.Context())
	if authFailure(w, "login_account_failed", err) {
		return
	}
	if err != nil || account.Hash == "" {
		fail(w, 401, "invalid credentials")
		return
	}
	got := passwordHash(body.Password, account.Salt)
	if !secretEqual(body.Username, account.Username) || !secretEqual(got, account.Hash) {
		fail(w, 401, "invalid credentials")
		return
	}
	state, err := a.Store.MFA(r.Context())
	if err != nil {
		authFailure(w, "login_mfa_failed", err)
		return
	}
	kind := "verify"
	if len(state.Secret) == 0 {
		kind = "enroll"
	}
	if !a.newMFAChallenge(r.Context(), w, store.MFAChallenge{Kind: kind, Salt: account.Salt, Username: account.Username, Generation: state.Generation}) {
		return
	}
	respond(w, 200, map[string]bool{"mfaRequired": true, "enrollmentRequired": kind == "enroll"})
}
func decode(w http.ResponseWriter, r *http.Request, target any, max int64) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		fail(w, 415, "Content-Type must be application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, max)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(target); e != nil {
		fail(w, 400, "invalid JSON or request too large")
		return false
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		fail(w, 400, "expected a single JSON document")
		return false
	}
	return true
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if e := json.NewEncoder(w).Encode(v); e != nil {
		observability.Error(observability.ResponseContext(w), "response_write_failed", e)
	}
}
func fail(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}
func handleError(w http.ResponseWriter, e error) {
	status := observability.HTTPStatus(e)
	// Native import/upload size errors historically use 400.
	if status == 413 {
		status = 400
	}
	if status == 404 {
		fail(w, status, "not found or currently processing")
		return
	}
	observability.Error(observability.ResponseContext(w), "request_failed", e)
	message := "request could not be saved; check field limits, collection, or duplicate URL"
	var input *fault.Error
	if errors.As(e, &input) && (input.Kind == "validation" || input.Kind == "capture") {
		message = input.Error()
	}
	if status >= 500 {
		message = "server could not complete the request; try again later"
	}
	fail(w, status, message)
}

// Authentication keeps expected credential/proof failures private, while
// distinguishing unavailable storage from invalid credentials.
func authFailure(w http.ResponseWriter, event string, err error) bool {
	if err == nil || errors.Is(err, sql.ErrNoRows) || errors.Is(err, store.ErrMFAChanged) {
		return false
	}
	observability.Error(observability.ResponseContext(w), event, err)
	fail(w, 503, "authentication unavailable; try again")
	return true
}

func id(r *http.Request) int64 { v, _ := strconv.ParseInt(r.PathValue("id"), 10, 64); return v }
func (a *Server) collections(w http.ResponseWriter, r *http.Request) {
	v, e := a.Store.Collections(r.Context())
	if e != nil {
		handleError(w, e)
		return
	}
	respond(w, 200, v)
}
func (a *Server) createCollection(w http.ResponseWriter, r *http.Request) {
	var c store.Collection
	if !decode(w, r, &c, 64*1024) {
		return
	}
	v, e := a.Store.AddCollection(r.Context(), c)
	if e != nil {
		handleError(w, e)
		return
	}
	c.ID = v
	respond(w, 201, c)
}
func (a *Server) deleteCollection(w http.ResponseWriter, r *http.Request) {
	if e := a.Store.DeleteCollection(r.Context(), id(r)); e != nil {
		handleError(w, e)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}
func (a *Server) links(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if raw := q.Get("url"); raw != "" {
		if len(raw) > 4096 {
			fail(w, 400, "URL too long")
			return
		}
		link, err := a.Store.FindURL(r.Context(), raw)
		p := store.Page{Links: []store.Link{}, Page: 1, PageSize: store.DefaultPageSize}
		if err == nil {
			p.Links = append(p.Links, link)
			p.Total = 1
		} else if !errors.Is(err, sql.ErrNoRows) {
			handleError(w, err)
			return
		}
		respond(w, 200, p)
		return
	}
	if len(q.Get("q")) > 512 {
		fail(w, 400, "search query too long")
		return
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page > 1000000 {
		fail(w, 400, "page out of range")
		return
	}
	pageSize := store.DefaultPageSize
	if q.Has("pageSize") {
		n, err := strconv.Atoi(q.Get("pageSize"))
		if err != nil || n < 1 || n > store.MaxPageSize {
			fail(w, 400, "pageSize must be between 1 and 200")
			return
		}
		pageSize = n
	}
	v, e := a.Store.List(r.Context(), store.Filter{Query: q.Get("q"), Collection: q.Get("collection"), Tags: q["tag"], Favorite: q.Get("favorite") == "1", Unread: q.Get("unread") == "1", Status: q.Get("status"), Page: page, PageSize: pageSize, Sort: q.Get("sort"), Fuzzy: q.Get("fuzzy") == "1"})
	if e != nil {
		handleError(w, e)
		return
	}
	respond(w, 200, v)
}
func (a *Server) createLink(w http.ResponseWriter, r *http.Request) {
	var l store.Link
	if !decode(w, r, &l, 100*1024) {
		return
	}
	v, e := a.Store.Create(r.Context(), l)
	if e != nil {
		handleError(w, e)
		return
	}
	link, e := a.Store.Get(r.Context(), v)
	if e != nil {
		handleError(w, e)
		return
	}
	if link.Status == "pending" {
		observability.Log(r.Context(), slog.LevelInfo, "capture_queued", "Bookmark created; capture queued", "link_id", v, "operation", "link.create")
	}
	if len(link.Tags) == 0 {
		a.tagging.Notify()
	}
	respond(w, 201, link)
}
func (a *Server) getLink(w http.ResponseWriter, r *http.Request) {
	l, e := a.Store.Get(r.Context(), id(r))
	if e != nil {
		handleError(w, e)
		return
	}
	respond(w, 200, l)
}
func (a *Server) updateLink(w http.ResponseWriter, r *http.Request) {
	var l store.Link
	if !decode(w, r, &l, 100*1024) {
		return
	}
	if e := a.Store.Update(r.Context(), id(r), l); e != nil {
		handleError(w, e)
		return
	}
	observability.Log(r.Context(), slog.LevelInfo, "link_updated", "Bookmark updated", "link_id", id(r))
	a.getLink(w, r)
}
func (a *Server) deleteLink(w http.ResponseWriter, r *http.Request) {
	if e := a.Store.Delete(r.Context(), id(r)); e != nil {
		handleError(w, e)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}
func (a *Server) captureLink(w http.ResponseWriter, r *http.Request) {
	if e := a.Store.Queue(r.Context(), id(r)); e != nil {
		handleError(w, e)
		return
	}
	observability.Log(r.Context(), slog.LevelInfo, "capture_queued", "Capture retry queued", "link_id", id(r), "operation", "capture.queue")
	respond(w, 202, map[string]bool{"ok": true})
}
func (a *Server) stats(w http.ResponseWriter, r *http.Request) {
	stats, err := a.Store.Stats(r.Context())
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, 200, stats)
}
func (a *Server) tags(w http.ResponseWriter, r *http.Request) {
	tags, err := a.Store.Tags(r.Context())
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, 200, tags)
}
func (a *Server) archive(w http.ResponseWriter, r *http.Request) {
	archive := a.Store.Archive
	if r.URL.Query().Get("view") == "article" {
		archive = a.Store.ArticleArchive
	}
	raw, e := archive(r.Context(), id(r))
	if e != nil {
		handleError(w, e)
		return
	}
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="page.html"`)
	if _, e := w.Write(raw); e != nil {
		observability.Error(r.Context(), "archive_write_failed", e)
	}
}
func (a *Server) importData(w http.ResponseWriter, r *http.Request) {
	select {
	case a.imports <- struct{}{}:
		defer func() { <-a.imports }()
	default:
		fail(w, 409, "another import is in progress")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024*1024)
	v, e := a.Store.Import(r.Context(), inputReader{r.Body})
	if e != nil {
		handleError(w, e)
		return
	}
	respond(w, 200, v)
}
func (a *Server) exportData(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="pocketmark-export.json"`)
	if e := a.Store.Export(r.Context(), w); e != nil {
		observability.Error(r.Context(), "export_failed", e)
	}
}

func ValidateOrigin(raw string) error {
	if raw == "" {
		return nil
	}
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return fault.New("configuration", "invalid_origin", "POCKETMARK_ORIGIN must be an http(s) origin without a path")
	}
	return nil
}
