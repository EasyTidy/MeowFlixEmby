// Package ui serves the local settings page: a small embedded web app that
// edits the config file, shows daemon status and drives updates.
//
// The page can read credentials and point the daemon at arbitrary player
// executables, so the server binds to loopback only and rejects requests that
// could come from another site: the Host header must name the loopback
// listener (blocks DNS rebinding), and state-changing requests must be
// same-origin JSON (blocks CSRF from other local web pages).
package ui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/EasyTidy/MeowFlixEmby/internal/config"
	"github.com/EasyTidy/MeowFlixEmby/internal/i18n"
	"github.com/EasyTidy/MeowFlixEmby/internal/install"
	"github.com/EasyTidy/MeowFlixEmby/internal/update"
	"github.com/EasyTidy/MeowFlixEmby/pkg/mediaserver"
	"github.com/EasyTidy/MeowFlixEmby/pkg/playback"
)

//go:embed web
var webFS embed.FS

// Status is the daemon state shown on the page.
type Status struct {
	Version        string               `json:"version"`
	Commit         string               `json:"commit"`
	BuildDate      string               `json:"build_date"`
	ConfigPath     string               `json:"config_path"`
	State          string               `json:"state"` // starting | running | retrying | config_error | stopped
	Error          string               `json:"error,omitempty"`
	Playing        bool                 `json:"playing"`
	PendingReload  bool                 `json:"pending_reload"`
	PendingRestart bool                 `json:"pending_restart"`
	Notes          []string             `json:"notes,omitempty"`
	EnvOverrides   []string             `json:"env_overrides,omitempty"`
	Icon           string               `json:"icon"`      // logo style in use
	Theme          string               `json:"theme"`     // ui.theme: auto | light | dark
	Language       string               `json:"language"`  // ui.language: auto | zh | en
	Connected      bool                 `json:"connected"` // authenticated with the media server
	NowPlaying     *playback.NowPlaying `json:"now_playing,omitempty"`
	Update         *update.Result       `json:"update,omitempty"`
	UpdateError    string               `json:"update_error,omitempty"`
	Updating       bool                 `json:"updating"`
}

// Backend is what the page controls; the daemon implements it.
type Backend interface {
	// Status reports the daemon state with messages in lang (zh | en).
	Status(lang string) Status
	ConfigPath() string
	// Reload re-reads the config file and applies it.
	Reload()
	// CheckUpdate queries for a newer release.
	CheckUpdate(ctx context.Context) (*update.Result, error)
	// InstallUpdate installs the last checked release and schedules a restart.
	InstallUpdate(ctx context.Context) error
	// Library is the media server's library, or nil while not connected.
	Library() mediaserver.Browser
	// Player drives local playback.
	Player() Player
	// InstallStatus reports the start methods (autostart, service, shortcut).
	InstallStatus() install.Status
	// IsService reports whether this process is the Windows service.
	IsService() bool
	// InstallAction changes a start method and returns a message for the user.
	InstallAction(ctx context.Context, action, lang string) (string, error)
}

// Server is a running settings page.
type Server struct {
	srv  *http.Server
	url  string
	auth *Auth
}

// LoginURL mints a one-time link that opens the page (tray, double-click).
func (s *Server) LoginURL() string {
	return s.url + "login?t=" + s.auth.newTicket()
}

// URL is the page address, e.g. http://127.0.0.1:18096/.
func (s *Server) URL() string { return s.url }

// Close stops the server.
func (s *Server) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
}

// Start listens on listen (a loopback host:port) and serves the page. Access
// requires a session obtained through auth (see Auth).
func Start(listen string, b Backend, auth *Auth, log *slog.Logger) (*Server, error) {
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, fmt.Errorf("ui: listen %s: %w", listen, err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	if !addr.IP.IsLoopback() {
		ln.Close()
		return nil, fmt.Errorf("ui: refusing non-loopback address %s", addr)
	}
	h := &handler{b: b, log: log, auth: auth, hosts: allowedHosts(listen, addr.Port),
		cookie: fmt.Sprintf("%s_%d", sessionCookie, addr.Port)}
	s := &Server{
		srv: &http.Server{
			Handler:           h.routes(),
			ReadHeaderTimeout: 10 * time.Second,
		},
		url:  "http://" + displayHost(listen, addr.Port) + "/",
		auth: auth,
	}
	h.server = s
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("settings page stopped", slog.String("err", err.Error()))
		}
	}()
	return s, nil
}

func displayHost(listen string, port int) string {
	host, _, _ := net.SplitHostPort(listen)
	if host == "" || host == "::1" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, fmt.Sprint(port))
}

func allowedHosts(listen string, port int) map[string]bool {
	p := fmt.Sprint(port)
	hosts := map[string]bool{
		net.JoinHostPort("127.0.0.1", p): true,
		net.JoinHostPort("localhost", p): true,
		net.JoinHostPort("::1", p):       true,
	}
	if host, _, err := net.SplitHostPort(listen); err == nil && host != "" {
		hosts[net.JoinHostPort(host, p)] = true
	}
	return hosts
}

type handler struct {
	b      Backend
	log    *slog.Logger
	auth   *Auth
	hosts  map[string]bool
	cookie string // per-port name: cookies are shared across ports of a host
	server *Server
}

func (h *handler) routes() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /api/status", h.status)
	mux.HandleFunc("GET /api/config", h.getConfig)
	mux.HandleFunc("PUT /api/config", h.putConfig)
	mux.HandleFunc("GET /api/config/raw", h.getRaw)
	mux.HandleFunc("PUT /api/config/raw", h.putRaw)
	mux.HandleFunc("POST /api/reload", h.reload)
	mux.HandleFunc("POST /api/update/check", h.checkUpdate)
	mux.HandleFunc("POST /api/update/install", h.installUpdate)
	h.libraryRoutes(mux)
	mux.HandleFunc("GET /login", h.login)
	mux.HandleFunc("POST /api/launch", h.launch)
	return h.guard(h.requireSession(mux))
}

// public paths work without a session: the login exchange and what the
// "locked" page needs to render.
func public(path string) bool {
	return path == "/login" || path == "/api/launch" || path == "/style.css" || path == "/theme.js" || path == "/i18n.js" || path == "/manifest.webmanifest" || strings.HasPrefix(path, "/icons/")
}

// requireSession lets requests through only with a session cookie.
func (h *handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if public(r.URL.Path) || h.validSession(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, r, http.StatusUnauthorized, errors.New("session required: open settings by double-clicking meowflix.exe or from the tray menu"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, lockedPage)
	})
}

func (h *handler) validSession(r *http.Request) bool {
	c, err := r.Cookie(h.cookie)
	return err == nil && h.auth.validSession(c.Value)
}

const lockedPage = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>MeowFlixEmby 设置</title>
<link rel="icon" type="image/png" href="icons/classic.png"><script src="i18n.js"></script><script src="theme.js"></script><link rel="stylesheet" href="style.css"></head>
<body data-locked><main class="locked"><img src="icons/classic.png" alt="" width="72" height="72">
<h2>请从程序打开设置页</h2>
<p>双击 meowflix.exe，或在托盘图标菜单中选择「打开设置」。</p>
<p class="muted small">为了安全，设置页不能通过直接输入地址访问。打开的链接只能使用一次。</p>
</main></body></html>`

// login redeems a one-time ticket for a session cookie, then drops the
// ticket from the address bar.
func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	session, ok := h.auth.redeem(r.URL.Query().Get("t"))
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, lockedPage)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     h.cookie,
		Value:    session,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	http.Redirect(w, r, "/"+safeFragment(r.URL.Query().Get("next")), http.StatusSeeOther)
}

// safeFragment returns next as a "#/route" fragment when it is one, so a
// login link can land on a page (e.g. the tray's "open settings"); anything
// else (other paths, schemes, hosts) is dropped.
func safeFragment(next string) string {
	if !strings.HasPrefix(next, "#/") || strings.ContainsAny(next, "\r\n") {
		return ""
	}
	return next
}

// launch hands a login link to another local process that proves it can read
// the launch key (the double-clicked meowflix.exe).
func (h *handler) launch(w http.ResponseWriter, r *http.Request) {
	if !h.auth.checkKey(r.Header.Get(LaunchKeyHeader)) {
		writeErr(w, r, http.StatusForbidden, errors.New("invalid launch key"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": h.server.LoginURL()})
}

// LaunchKeyHeader carries Auth.Key in /api/launch requests.
const LaunchKeyHeader = "X-MeowFlix-Launch-Key"

// guard enforces the loopback/same-origin rules described in the package doc.
func (h *handler) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
		if !strings.HasPrefix(r.URL.Path, "/api/library/image/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		if !h.hosts[strings.ToLower(r.Host)] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
				http.Error(w, "cross-origin request rejected", http.StatusForbidden)
				return
			}
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				http.Error(w, "cross-site request rejected", http.StatusForbidden)
				return
			}
			// Requiring JSON forces a CORS preflight for any cross-origin
			// fetch, which this server never answers.
			if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
				http.Error(w, "content type must be application/json", http.StatusUnsupportedMediaType)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		next.ServeHTTP(w, r)
	})
}

// LangHeader carries the page language on API requests.
const LangHeader = "X-MeowFlix-Lang"

// reqLang is the language a request wants its messages in.
func reqLang(r *http.Request) string {
	if l := r.Header.Get(LangHeader); l != "" {
		return i18n.Normalize(l)
	}
	return i18n.Default()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, r *http.Request, code int, err error) {
	writeJSON(w, code, map[string]string{"error": i18n.ErrorIn(err, reqLang(r))})
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

type configDoc struct {
	Config     *config.Config `json:"config"`
	Exists     bool           `json:"exists"`
	ParseError string         `json:"parse_error,omitempty"`
}

// getConfig returns the file's own values (no environment overrides, so
// saving never copies secrets from the environment into the file).
func (h *handler) getConfig(w http.ResponseWriter, r *http.Request) {
	doc := configDoc{Config: config.Default()}
	cfg, err := config.Parse(h.b.ConfigPath(), false)
	switch {
	case err == nil:
		doc.Config, doc.Exists = cfg, true
	case errors.Is(err, os.ErrNotExist):
	default:
		doc.Exists = true
		doc.ParseError = err.Error()
	}
	writeJSON(w, http.StatusOK, doc)
}

func (h *handler) putConfig(w http.ResponseWriter, r *http.Request) {
	cfg := &config.Config{}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		writeErr(w, r, http.StatusBadRequest, fmt.Errorf("invalid request: %w", err))
		return
	}
	if err := cfg.WithEnv().Validate(); err != nil {
		writeErr(w, r, http.StatusUnprocessableEntity, err)
		return
	}
	if err := config.Save(h.b.ConfigPath(), cfg); err != nil {
		writeErr(w, r, http.StatusInternalServerError, err)
		return
	}
	h.log.Info("config saved from settings page")
	h.b.Reload()
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

type rawDoc struct {
	YAML string `json:"yaml"`
}

func (h *handler) getRaw(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(h.b.ConfigPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		writeErr(w, r, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rawDoc{YAML: string(raw)})
}

func (h *handler) putRaw(w http.ResponseWriter, r *http.Request) {
	var doc rawDoc
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
		writeErr(w, r, http.StatusBadRequest, fmt.Errorf("invalid request: %w", err))
		return
	}
	cfg, err := config.ParseBytes([]byte(doc.YAML), "meowflix.yaml", true)
	if err == nil {
		err = cfg.Validate()
	}
	if err != nil {
		writeErr(w, r, http.StatusUnprocessableEntity, err)
		return
	}
	if err := config.WriteRaw(h.b.ConfigPath(), []byte(doc.YAML)); err != nil {
		writeErr(w, r, http.StatusInternalServerError, err)
		return
	}
	h.log.Info("config saved from settings page (YAML editor)")
	h.b.Reload()
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

func (h *handler) reload(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	h.b.Reload()
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

func (h *handler) checkUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	if _, err := h.b.CheckUpdate(ctx); err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

func (h *handler) installUpdate(w http.ResponseWriter, r *http.Request) {
	// The download outlives a closed browser tab, so it is not tied to r.Context().
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := h.b.InstallUpdate(ctx); err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

func init() {
	// Not in Go's built-in table; the Windows registry may not know it either.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}
