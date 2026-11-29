package daemon

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/EasyTidy/MeowFlixEmby/internal/config"
	"github.com/EasyTidy/MeowFlixEmby/internal/i18n"
	"github.com/EasyTidy/MeowFlixEmby/internal/instance"
	"github.com/EasyTidy/MeowFlixEmby/internal/tray"
	"github.com/EasyTidy/MeowFlixEmby/internal/ui"
	"github.com/EasyTidy/MeowFlixEmby/internal/update"
)

// ---- settings page ------------------------------------------------------------

func (d *Daemon) configureUI(c config.UIConfig) {
	if d.uiSrv != nil && (!c.Enabled || c.Listen != d.uiListen) {
		d.uiSrv.Close()
		d.setUIServer(nil)
	}
	d.setNote("ui", i18n.Msg{})
	switch {
	case !c.Enabled:
		d.publish(i18n.M("设置页已关闭（配置 ui.enabled: false）"))
		return
	case d.uiSrv != nil:
		return
	}
	srv, err := ui.Start(c.Listen, d, d.auth, d.log)
	if err != nil {
		d.log.Error("settings page unavailable", slog.String("err", err.Error()))
		d.setNote("ui", i18n.M("设置页启动失败：%s", err))
		d.publish(i18n.M("设置页启动失败：%s", err))
		return
	}
	d.uiListen = c.Listen
	d.setUIServer(srv)
	d.log.Info("settings page ready; open it by double-clicking meowflix.exe or from the tray menu",
		slog.String("listen", c.Listen))
	d.publish(i18n.Msg{})
}

// publish records this daemon for a double-clicked meowflix.exe to find
// (internal/instance). uiErr explains a missing settings page. A record of
// another live daemon on the same config is left alone.
func (d *Daemon) publish(uiErr i18n.Msg) {
	rec := instance.Record{
		PID:     os.Getpid(),
		UIError: uiErr.In(i18n.Default()),
		Config:  d.opts.ConfigPath,
		Started: d.started,
	}
	if d.uiSrv != nil {
		rec.URL, rec.Key = d.uiSrv.URL(), d.auth.Key()
	}
	if old, err := instance.Read(d.opts.ConfigPath); err == nil && old.PID != rec.PID && instance.Alive(old.PID) {
		d.log.Warn("another MeowFlix daemon is already running with this config", slog.Int("pid", old.PID))
		return
	}
	if err := instance.Write(d.opts.ConfigPath, rec); err != nil {
		d.log.Warn("cannot write instance record; double-click will not find this daemon",
			slog.String("err", err.Error()))
	}
}

// ---- tray ---------------------------------------------------------------------

func (d *Daemon) configureTray(c config.TrayConfig) {
	if d.opts.Mode != ModeConsole {
		return // a service has no desktop to show an icon on
	}
	if !c.Enabled {
		d.closeTray()
		d.setNote("tray", i18n.Msg{})
		return
	}
	d.mu.Lock()
	running := d.trayT
	d.mu.Unlock()
	if running != nil {
		running.SetIcon(c.IconStyle()) // the only setting left that can differ
		return
	}
	t, err := tray.Start(tray.Options{
		Tooltip:         "MeowFlixEmby",
		Icon:            c.IconStyle(),
		OnOpenSettings:  d.openSettings,
		OnCheckUpdate:   func() { _, _ = d.CheckUpdate(d.ctx) },
		OnInstallUpdate: func() { _ = d.InstallUpdate(d.ctx) },
		OnReload:        d.Reload,
		OnOpenLog:       d.openLog,
		OnQuit:          d.Quit,
	})
	switch {
	case errors.Is(err, tray.ErrUnsupported):
		d.log.Debug("tray icon not supported on this platform")
		return
	case errors.Is(err, tray.ErrRestartRequired):
		d.setNote("tray", i18n.M("托盘图标将在程序重启后显示。"))
		return
	case err != nil:
		d.log.Warn("tray icon unavailable", slog.String("err", err.Error()))
		return
	}
	d.setStatus(func() { d.trayT = t })
	d.setNote("tray", i18n.Msg{})
	d.refreshTray()
}

var trayStateText = map[string]string{
	"starting":     "启动中",
	"running":      "运行中",
	"retrying":     "连接失败，稍后重试",
	"config_error": "配置有误，请打开设置",
	"stopped":      "已停止",
}

// relabelTray re-translates the tray menu after ui.language changed.
func (d *Daemon) relabelTray() {
	d.mu.Lock()
	t := d.trayT
	d.mu.Unlock()
	if t != nil {
		t.Relabel(i18n.Default())
	}
	d.refreshTray()
}

// closeTray removes the icon, if shown.
func (d *Daemon) closeTray() {
	d.mu.Lock()
	t := d.trayT
	d.trayT = nil
	d.mu.Unlock()
	if t != nil {
		t.Close()
	}
}

// refreshTray mirrors the status into the tray menu. Safe from any goroutine.
func (d *Daemon) refreshTray() {
	d.mu.Lock()
	t := d.trayT
	lang := i18n.Default()
	text := i18n.T(lang, trayStateText[d.st.state])
	upd := d.st.update
	switch {
	case d.st.updating:
		text += i18n.T(lang, " · 正在更新")
	case d.st.pendingRestart:
		text += i18n.T(lang, " · 更新已安装，空闲时重启")
	case upd != nil && upd.Available:
		text += i18n.T(lang, " · 发现新版本 %s", upd.Latest)
	case upd != nil:
		text += i18n.T(lang, " · 已是最新版本")
	}
	installable := ""
	if upd != nil && upd.Installable && !d.st.pendingRestart && !d.st.updating {
		installable = upd.Latest
	}
	d.mu.Unlock()
	if t == nil {
		return
	}
	t.SetStatus(text)
	t.SetUpdate(installable)
}

// openSettings opens the settings page with a fresh login link. Called from
// tray callbacks and from Run (double-click start).
func (d *Daemon) openSettings() {
	d.mu.Lock()
	srv := d.st.ui
	d.mu.Unlock()
	if srv == nil {
		d.log.Warn("settings page is not available (disabled by ui.enabled, or failed to start)")
		return
	}
	// Our own window process (WebView2); it asks us for a login link.
	if exe, err := os.Executable(); err == nil && d.opts.Mode == ModeConsole &&
		instance.SpawnWindow(exe, d.opts.ConfigPath) == nil {
		return
	}
	if err := ui.OpenApp(srv.LoginURL()); err != nil {
		d.log.Error("open settings page", slog.String("err", err.Error()))
	}
}

func (d *Daemon) openLog() {
	d.mu.Lock()
	file := d.st.logFile
	d.mu.Unlock()
	if file == "" {
		d.log.Warn("no log file configured (log.file); logs go to the console")
		return
	}
	if err := ui.Open(file); err != nil {
		d.log.Error("open log file", slog.String("err", err.Error()))
	}
}

// ---- updates ------------------------------------------------------------------

// configureUpdate (re)schedules the periodic check.
func (d *Daemon) configureUpdate(c config.UpdateConfig) {
	d.setStatus(func() { d.st.updateCfg = c })
	if d.updTimer != nil {
		d.updTimer.Stop()
		d.updTimer = nil
	}
	if !c.Enabled {
		return
	}
	wait := firstUpdateDelay
	if !d.lastCheck.IsZero() {
		wait = max(time.Until(d.lastCheck.Add(time.Duration(c.IntervalHours)*time.Hour)), firstUpdateDelay)
	}
	d.updTimer = time.NewTimer(wait)
}

func (d *Daemon) scheduledUpdateCheck() {
	d.lastCheck = time.Now()
	d.mu.Lock()
	c := d.st.updateCfg
	d.mu.Unlock()
	d.configureUpdate(c) // schedule the next one
	go func() {
		ctx, cancel := context.WithTimeout(d.ctx, time.Minute)
		defer cancel()
		res, err := d.CheckUpdate(ctx)
		if err != nil || !res.Installable || !c.AutoInstall {
			return
		}
		d.log.Info("auto-installing update", slog.String("version", res.Latest))
		ictx, icancel := context.WithTimeout(d.ctx, 15*time.Minute)
		defer icancel()
		_ = d.InstallUpdate(ictx)
	}()
}

func (d *Daemon) updateOptions() update.Options {
	d.mu.Lock()
	c := d.st.updateCfg
	d.mu.Unlock()
	return update.Options{
		Repo:           c.Repo,
		APIBase:        c.APIBase,
		Mirror:         c.Mirror,
		Prerelease:     c.Prerelease,
		CurrentVersion: d.opts.Build.Version,
	}
}

// CheckUpdate implements ui.Backend.
func (d *Daemon) CheckUpdate(ctx context.Context) (*update.Result, error) {
	res, err := update.Check(ctx, d.updateOptions())
	d.setStatus(func() {
		if err != nil {
			d.st.updateErr = err.Error()
			return
		}
		d.st.update, d.st.updateErr = res, ""
	})
	d.refreshTray()
	if err != nil {
		d.log.Warn("update check failed", slog.String("err", err.Error()))
		return nil, err
	}
	if res.Available {
		d.log.Info("update available", slog.String("current", res.Current), slog.String("latest", res.Latest),
			slog.Bool("installable", res.Installable), slog.String("note", res.Reason))
	} else {
		d.log.Info("no update available", slog.String("current", res.Current), slog.String("latest", res.Latest))
	}
	return res, nil
}

// InstallUpdate implements ui.Backend. On success the restart happens on the
// next idle poll (immediately unless something is playing).
func (d *Daemon) InstallUpdate(ctx context.Context) error {
	if !d.installMu.TryLock() {
		return errors.New("an update is already being installed")
	}
	defer d.installMu.Unlock()

	d.mu.Lock()
	res := d.st.update
	already := d.st.pendingRestart
	if !already {
		d.st.updating = true
	}
	d.mu.Unlock()
	if already {
		return nil
	}
	d.refreshTray()

	d.log.Info("installing update", slog.String("version", latest(res)))
	err := update.Install(ctx, d.updateOptions(), res)
	d.setStatus(func() {
		d.st.updating = false
		if err != nil {
			d.st.updateErr = err.Error()
		} else {
			d.st.updateErr = ""
			d.st.pendingRestart = true
		}
	})
	d.refreshTray()
	if err != nil {
		d.log.Error("update failed", slog.String("err", err.Error()))
		return err
	}
	d.log.Info("update installed; restarting when idle", slog.String("version", res.Latest))
	return nil
}

func latest(res *update.Result) string {
	if res == nil {
		return ""
	}
	return res.Latest
}
