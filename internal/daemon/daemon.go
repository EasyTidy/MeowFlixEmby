// Package daemon supervises the MeowFlixEmby app in console and service mode.
//
// It owns everything around the cast session itself: watching the config file
// and applying changes without a restart, the local settings page, the tray
// icon, and update checks. Config changes that affect casting restart the app
// instance, deferred while something is playing so a save never kills a movie.
package daemon

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/EasyTidy/MeowFlixEmby/internal/app"
	"github.com/EasyTidy/MeowFlixEmby/internal/config"
	"github.com/EasyTidy/MeowFlixEmby/internal/i18n"
	"github.com/EasyTidy/MeowFlixEmby/internal/instance"
	"github.com/EasyTidy/MeowFlixEmby/internal/tray"
	"github.com/EasyTidy/MeowFlixEmby/internal/ui"
	"github.com/EasyTidy/MeowFlixEmby/internal/update"
	"github.com/EasyTidy/MeowFlixEmby/pkg/mediaserver"
	"github.com/EasyTidy/MeowFlixEmby/pkg/playback"
	"github.com/EasyTidy/MeowFlixEmby/pkg/remote"
)

// Mode is how the process was launched.
type Mode int

const (
	// ModeConsole is a foreground / autostart process in the user's session.
	ModeConsole Mode = iota
	// ModeService runs under the Windows Service Control Manager (session 0:
	// no desktop, so no tray).
	ModeService
)

// BuildInfo is the version metadata injected at build time.
type BuildInfo struct {
	Version, Commit, Date string
}

// Options configures a Daemon.
type Options struct {
	ConfigPath string // absolute path of the config file
	Mode       Mode
	Build      BuildInfo
	// OpenSettings opens the settings page in the browser once it is up
	// (meowflix.exe was double-clicked and no daemon was running yet).
	OpenSettings bool
}

// ErrRestart is returned by Run after an update was installed: the caller
// should start the (new) executable again.
var ErrRestart = errors.New("daemon: restart requested")

const (
	pollInterval      = time.Second
	stopTimeout       = 15 * time.Second
	firstUpdateDelay  = time.Minute
	minRetryDelay     = 10 * time.Second
	maxRetryDelay     = 5 * time.Minute
	healthyRunResetAt = time.Minute
)

// appRun is one running app instance.
type appRun struct {
	app     *app.App
	cancel  context.CancelFunc
	done    chan error
	started time.Time
}

type fileStamp struct {
	mod  time.Time
	size int64
	ok   bool
}

// Daemon is the supervisor. Create with New, then call Run once.
type Daemon struct {
	opts  Options
	log   *slog.Logger
	level *slog.LevelVar
	sink  *logSink
	ctx   context.Context // valid during Run

	auth      *ui.Auth
	started   time.Time
	reloadCh  chan chan struct{}
	quitCh    chan struct{}
	quitOnce  sync.Once
	installMu sync.Mutex
	curApp    atomic.Pointer[app.App]

	// Owned by the Run goroutine.
	cfg        *config.Config // last valid config (env applied)
	shell      *config.Config // last config whose log/ui/tray/update parts were applied
	run        *appRun
	stamp      fileStamp
	seen       fileStamp
	hash       [sha256.Size]byte
	retryDelay time.Duration
	retry      *time.Timer
	updTimer   *time.Timer
	lastCheck  time.Time
	uiSrv      *ui.Server
	uiListen   string

	mu    sync.Mutex // guards trayT and st
	trayT tray.Tray
	st    struct {
		state          string
		err            i18n.Msg
		pendingReload  bool
		pendingRestart bool
		notes          map[string]i18n.Msg
		update         *update.Result
		updateErr      string
		updating       bool
		ui             *ui.Server // mirror of uiSrv for other goroutines
		logFile        string
		icon           string
		theme          string
		lang           string // ui.language as configured
		updateCfg      config.UpdateConfig
	}
}

// New creates a daemon. Logging goes to stderr until the config names a file.
func New(opts Options) *Daemon {
	d := &Daemon{
		opts:     opts,
		level:    new(slog.LevelVar),
		sink:     newLogSink(),
		auth:     ui.NewAuth(),
		started:  time.Now(),
		reloadCh: make(chan chan struct{}),
		quitCh:   make(chan struct{}),
	}
	d.log = slog.New(slog.NewTextHandler(d.sink, &slog.HandlerOptions{Level: d.level}))
	d.st.state = "starting"
	d.st.notes = map[string]i18n.Msg{}
	return d
}

// Logger is the daemon's logger (its output follows log.* in the config).
func (d *Daemon) Logger() *slog.Logger { return d.log }

// Run supervises until ctx is cancelled or Quit is called (returns nil), or
// an installed update needs a restart (returns ErrRestart).
func (d *Daemon) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	d.ctx = ctx
	defer d.sink.close()

	update.CleanupOld()
	d.log.Info("MeowFlixEmby supervisor starting",
		slog.String("version", d.opts.Build.Version), slog.String("config", d.opts.ConfigPath))
	if err := d.awaitSingleInstance(ctx); err != nil {
		return err
	}
	defer instance.Remove(d.opts.ConfigPath, os.Getpid())
	d.reload(true)
	if d.opts.OpenSettings {
		d.openSettings()
	}

	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			d.shutdown()
			return nil
		case <-d.quitCh:
			d.shutdown()
			return nil
		case ack := <-d.reloadCh:
			d.reload(true)
			close(ack)
		case <-poll.C:
			d.pollConfig()
			if d.applyPending() {
				d.shutdown()
				return ErrRestart
			}
		case err := <-d.appDone():
			d.onAppExit(err)
		case <-timerC(d.retry):
			d.retry = nil
			if d.cfg != nil && d.run == nil {
				d.startApp()
			}
		case <-timerC(d.updTimer):
			d.updTimer = nil
			d.scheduledUpdateCheck()
		}
	}
}

// ErrAlreadyRunning means another instance serves the same config.
var ErrAlreadyRunning = errors.New("MeowFlixEmby is already running with this config")

// awaitSingleInstance keeps one daemon per config file: two would both
// answer every cast with the same device id. A console start gives up; the
// service waits, which is how a console instance hands over to it.
func (d *Daemon) awaitSingleInstance(ctx context.Context) error {
	rec := instance.Running(d.opts.ConfigPath)
	if rec == nil {
		return nil
	}
	if d.opts.Mode == ModeConsole {
		d.log.Error("already running; double-click meowflix.exe to open its settings", slog.Int("pid", rec.PID))
		return fmt.Errorf("%w (PID %d)", ErrAlreadyRunning, rec.PID)
	}
	d.log.Info("waiting for the running instance to exit", slog.Int("pid", rec.PID))
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for instance.Running(d.opts.ConfigPath) != nil {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
	return nil
}

func timerC(t *time.Timer) <-chan time.Time {
	if t == nil {
		return nil
	}
	return t.C
}

func (d *Daemon) appDone() <-chan error {
	if d.run == nil {
		return nil
	}
	return d.run.done
}

// ---- config -----------------------------------------------------------------

func statFile(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{mod: fi.ModTime(), size: fi.Size(), ok: true}
}

// pollConfig reloads once the file has changed and then stayed unchanged for
// one poll, so an editor's truncate-then-write is not read half-way.
func (d *Daemon) pollConfig() {
	st := statFile(d.opts.ConfigPath)
	if st == d.stamp {
		d.seen = st
		return
	}
	if st != d.seen {
		d.seen = st
		return
	}
	d.reload(false)
}

// reload reads the config file and applies it. force re-applies even when
// the content is unchanged (explicit reload requests).
func (d *Daemon) reload(force bool) {
	path := d.opts.ConfigPath
	d.stamp = statFile(path)
	d.seen = d.stamp
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			err = i18n.Errorf("配置文件不存在：%s。请在设置页填写，或复制 meowflix.example.yaml", path)
		}
		d.configError(err, nil)
		return
	}
	sum := sha256.Sum256(raw)
	if !force && sum == d.hash {
		return
	}
	d.hash = sum

	cfg, err := config.ParseBytes(raw, path, true)
	if err != nil {
		d.configError(err, nil)
		return
	}
	if err := cfg.Validate(); err != nil {
		d.configError(fmt.Errorf("invalid config: %w", err), cfg)
		return
	}
	d.apply(cfg)
}

// configError records a bad config. The running app keeps its old config;
// if nothing runs yet, the parts of cfg that do validate on their own (ui,
// tray, update, log) are still applied so the settings page can fix it.
func (d *Daemon) configError(err error, cfg *config.Config) {
	if d.cfg != nil {
		d.log.Error("config reload failed; keeping the previous config", slog.String("err", err.Error()))
		d.setStatus(func() { d.st.err = i18n.M("新配置无效，仍在使用之前的配置：%s", err) })
		return
	}
	d.log.Error("config not usable", slog.String("err", err.Error()))
	if cfg == nil {
		cfg = config.Default()
	}
	d.applyShell(sanitizeShell(cfg))
	d.setStatus(func() {
		d.st.state = "config_error"
		d.st.err = i18n.M("%s", err)
	})
	if d.uiSrv != nil {
		d.log.Info("double-click meowflix.exe (or use the tray menu) to open the settings page and fix the config")
	}
}

// sanitizeShell replaces invalid ui/update settings with defaults so a broken
// config cannot also disable the page needed to repair it.
func sanitizeShell(cfg *config.Config) *config.Config {
	cp := cfg.Clone()
	def := config.Default()
	if cp.UI.Validate() != nil {
		cp.UI = def.UI
	}
	if cp.Update.Validate() != nil {
		cp.Update = def.Update
	}
	if cp.Tray.Validate() != nil {
		cp.Tray.Icon = def.Tray.Icon
	}
	return cp
}

func (d *Daemon) apply(cfg *config.Config) {
	old := d.cfg
	d.cfg = cfg
	d.applyShell(cfg)
	d.setStatus(func() { d.st.err = i18n.Msg{} })

	switch {
	case d.run == nil:
		if old == nil || !coreEqual(old, cfg) || d.retry == nil {
			d.stopRetry()
			d.retryDelay = 0
			d.startApp()
		}
	case old != nil && coreEqual(old, cfg):
		d.log.Info("config reloaded (no change to casting settings)")
	case d.run.app.Playing():
		d.log.Info("config changed; restart deferred until playback ends")
		d.setStatus(func() { d.st.pendingReload = true })
	default:
		d.log.Info("config changed; restarting cast session")
		d.restartApp()
	}
}

// coreEqual reports whether a and b agree on everything the app instance
// uses (all sections except log, ui, tray and update).
func coreEqual(a, b *config.Config) bool {
	strip := func(c *config.Config) string {
		cp := c.Clone()
		cp.Log, cp.UI, cp.Tray, cp.Update = config.LogConfig{}, config.UIConfig{}, config.TrayConfig{}, config.UpdateConfig{}
		return fmt.Sprintf("%+v", *cp)
	}
	return strip(a) == strip(b)
}

func (d *Daemon) applyShell(cfg *config.Config) {
	old := d.shell
	d.shell = cfg
	d.configureLog(cfg.Log)
	i18n.SetDefault(cfg.UI.Language)
	d.setStatus(func() { d.st.theme, d.st.lang = cfg.UI.Theme, cfg.UI.Language })
	d.relabelTray()
	if old == nil || old.UI != cfg.UI {
		d.configureUI(cfg.UI)
	}
	if old == nil || old.Tray != cfg.Tray {
		d.setStatus(func() { d.st.icon = cfg.Tray.IconStyle() })
		d.configureTray(cfg.Tray)
	}
	if old == nil || old.Update != cfg.Update {
		d.configureUpdate(cfg.Update)
	}
}

func (d *Daemon) configureLog(c config.LogConfig) {
	d.level.Set(ParseLevel(c.Level))
	file := c.File
	if file != "" {
		// Relative to the config file, not the working directory: the
		// autostart launcher (wscript) starts us from a different folder,
		// which used to send the log somewhere unexpected or nowhere.
		if !filepath.IsAbs(file) {
			file = filepath.Join(filepath.Dir(d.opts.ConfigPath), file)
		}
		if abs, err := filepath.Abs(file); err == nil {
			file = abs
		}
	}
	if err := d.sink.setFile(file); err != nil {
		d.log.Error("cannot open log file; logging to stderr", slog.String("file", file), slog.String("err", err.Error()))
		file = ""
	}
	d.setStatus(func() { d.st.logFile = file })
}

// ---- app lifecycle ------------------------------------------------------------

func (d *Daemon) startApp() {
	a := app.New(d.cfg, d.log, filepath.Dir(d.opts.ConfigPath))
	ctx, cancel := context.WithCancel(d.ctx)
	r := &appRun{app: a, cancel: cancel, done: make(chan error, 1), started: time.Now()}
	go func() { r.done <- a.Run(ctx) }()
	d.run = r
	d.curApp.Store(a)
	d.setStatus(func() {
		d.st.state = "running"
		d.st.pendingReload = false
	})
	d.refreshTray()
}

func (d *Daemon) stopApp() {
	r := d.run
	if r == nil {
		return
	}
	d.run = nil
	d.curApp.Store(nil)
	r.cancel()
	select {
	case <-r.done:
	case <-time.After(stopTimeout):
		d.log.Warn("cast session did not stop in time")
	}
}

func (d *Daemon) restartApp() {
	d.stopApp()
	d.startApp()
}

func (d *Daemon) onAppExit(err error) {
	r := d.run
	d.run = nil
	d.curApp.Store(nil)
	r.cancel()
	if err == nil {
		err = errors.New("cast session ended unexpectedly")
	}
	if time.Since(r.started) > healthyRunResetAt {
		d.retryDelay = 0
	}
	d.retryDelay = min(max(minRetryDelay, d.retryDelay*2), maxRetryDelay)
	d.log.Error("cast session failed; retrying", slog.String("err", err.Error()), slog.Duration("in", d.retryDelay))
	d.stopRetry()
	d.retry = time.NewTimer(d.retryDelay)
	d.setStatus(func() {
		d.st.state = "retrying"
		d.st.err = i18n.M("%s（%s 后重试）", err, d.retryDelay)
	})
	d.refreshTray()
}

func (d *Daemon) stopRetry() {
	if d.retry != nil {
		d.retry.Stop()
		d.retry = nil
	}
}

// applyPending runs deferred work once nothing is playing. It returns true
// when the process should restart into a newly installed version.
func (d *Daemon) applyPending() bool {
	if d.run != nil && d.run.app.Playing() {
		return false
	}
	d.mu.Lock()
	reload, restart := d.st.pendingReload, d.st.pendingRestart
	d.mu.Unlock()
	if restart {
		d.log.Info("restarting into the installed update")
		return true
	}
	if reload && d.run != nil {
		d.log.Info("playback ended; applying the deferred config change")
		d.restartApp()
	}
	return false
}

func (d *Daemon) shutdown() {
	d.stopRetry()
	if d.updTimer != nil {
		d.updTimer.Stop()
		d.updTimer = nil
	}
	d.stopApp()
	if d.uiSrv != nil {
		d.uiSrv.Close()
		d.setUIServer(nil)
	}
	d.closeTray()
	d.setStatus(func() { d.st.state = "stopped" })
	d.log.Info("MeowFlixEmby stopped")
}

// Quit asks Run to stop (used by the tray menu).
func (d *Daemon) Quit() {
	d.quitOnce.Do(func() { close(d.quitCh) })
}

// ---- status (ui.Backend) ------------------------------------------------------

func (d *Daemon) setStatus(fn func()) {
	d.mu.Lock()
	fn()
	d.mu.Unlock()
}

func (d *Daemon) setNote(key string, msg i18n.Msg) {
	d.setStatus(func() {
		if msg.Empty() {
			delete(d.st.notes, key)
		} else {
			d.st.notes[key] = msg
		}
	})
}


// setUIServer sets the settings server (Run goroutine) and its mirror.
func (d *Daemon) setUIServer(srv *ui.Server) {
	d.uiSrv = srv
	d.setStatus(func() { d.st.ui = srv })
}

func nowPlaying(a *app.App) *playback.NowPlaying {
	if a == nil {
		return nil
	}
	return a.NowPlaying()
}

// Library implements ui.Backend.
func (d *Daemon) Library() mediaserver.Browser {
	if a := d.curApp.Load(); a != nil {
		return a.Library()
	}
	return nil
}

// Player implements ui.Backend.
func (d *Daemon) Player() ui.Player { return localPlayer{d} }

// localPlayer forwards to whichever app instance is current.
type localPlayer struct{ d *Daemon }

func (p localPlayer) Play(ids []string, start int, ticks int64) error {
	a := p.d.curApp.Load()
	if a == nil {
		return app.ErrNotConnected
	}
	return a.Play(ids, start, ticks)
}

func (p localPlayer) Playstate(cmd remote.PlaystateCommand) error {
	a := p.d.curApp.Load()
	if a == nil {
		return app.ErrNotConnected
	}
	return a.Playstate(cmd)
}

func (p localPlayer) NowPlaying() *playback.NowPlaying { return nowPlaying(p.d.curApp.Load()) }

// iconStyle is the logo style of the applied config. Caller holds d.mu.
func (d *Daemon) iconStyle() string {
	if s := d.st.icon; s != "" {
		return s
	}
	return config.DefaultIconStyle
}

// ConfigPath implements ui.Backend.
func (d *Daemon) ConfigPath() string { return d.opts.ConfigPath }

// Reload implements ui.Backend: re-read the config file now. It waits briefly
// for the change to be applied so the caller sees the new status.
func (d *Daemon) Reload() {
	ack := make(chan struct{})
	select {
	case d.reloadCh <- ack:
	case <-time.After(5 * time.Second):
		return
	}
	select {
	case <-ack:
	case <-time.After(stopTimeout + 5*time.Second):
	}
}

// Status implements ui.Backend; messages are rendered in lang.
func (d *Daemon) Status(lang string) ui.Status {
	a := d.curApp.Load()
	d.mu.Lock()
	defer d.mu.Unlock()
	notes := make([]string, 0, len(d.st.notes))
	keys := make([]string, 0, len(d.st.notes))
	for k := range d.st.notes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		notes = append(notes, d.st.notes[k].In(lang))
	}
	return ui.Status{
		Version:        d.opts.Build.Version,
		Commit:         d.opts.Build.Commit,
		BuildDate:      d.opts.Build.Date,
		ConfigPath:     d.opts.ConfigPath,
		State:          d.st.state,
		Error:          d.st.err.In(lang),
		Language:       d.st.lang,
		Playing:        a != nil && a.Playing(),
		PendingReload:  d.st.pendingReload,
		PendingRestart: d.st.pendingRestart,
		Notes:          notes,
		EnvOverrides:   config.EnvOverriddenKeys(),
		Icon:           d.iconStyle(),
		Theme:          d.st.theme,
		Connected:      a != nil && a.Library() != nil,
		NowPlaying:     nowPlaying(a),
		Update:         d.st.update,
		UpdateError:    d.st.updateErr,
		Updating:       d.st.updating,
	}
}
