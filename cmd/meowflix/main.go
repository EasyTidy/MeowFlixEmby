// Command meowflix is the standalone entry point for the MeowFlixEmby daemon.
//
// It runs in the foreground by default, supervised by internal/daemon (config
// hot reload, local settings page, tray icon, update checks). With -settings,
// or started with no arguments at all (double-clicked, which uses
// meowflix.yaml next to the exe), it opens the settings page of the instance
// already running for that config, or starts one and opens the page. On
// Windows it can also install and run as a Windows service via the -service
// flag (install|uninstall|start|stop|status|run); when launched by the
// Service Control Manager it detects that and runs under the SCM.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/EasyTidy/MeowFlixEmby/internal/config"
	"github.com/EasyTidy/MeowFlixEmby/internal/daemon"
	"github.com/EasyTidy/MeowFlixEmby/internal/i18n"
	"github.com/EasyTidy/MeowFlixEmby/internal/instance"
	"github.com/EasyTidy/MeowFlixEmby/internal/tray"
	"github.com/EasyTidy/MeowFlixEmby/internal/ui"
	"github.com/EasyTidy/MeowFlixEmby/internal/window"
)

// Build metadata, injected via -ldflags "-X main.version=... -X main.commit=... -X main.buildDate=...".
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func main() {
	cfgPath := flag.String("config", "meowflix.yaml", "path to config file")
	svcAction := flag.String("service", "", "Windows service control: install|uninstall|start|stop|status|run (comma-separated runs several)")
	showVersion := flag.Bool("version", false, "print version and exit")
	settings := flag.Bool("settings", false, "open the settings page (starts MeowFlixEmby first if it is not running)")
	after := flag.Int("after", 0, "with -settings: wait for this process to exit and for the new instance to come up")
	resultFile := flag.String("result-file", "", "write the error text (empty on success) to this file (elevated helper)")
	windowMode := flag.Bool("window", false, "show the settings window of the running instance (internal)")
	flag.Parse()

	if *showVersion {
		fmt.Printf("meowflix %s (commit %s, built %s)\n", version, commit, buildDate)
		return
	}

	// Resolve to an absolute config path so a service (whose working directory
	// is C:\Windows\System32) still finds it.
	absCfg := *cfgPath
	if p, err := filepath.Abs(*cfgPath); err == nil {
		absCfg = p
	}
	// No arguments at all means meowflix.exe was double-clicked (every
	// scripted start passes -config): open the settings page for the
	// meowflix.yaml next to the exe (a shortcut's "Start in" may differ).
	if len(os.Args) == 1 {
		*settings = true
		if exe, err := os.Executable(); err == nil {
			absCfg = filepath.Join(filepath.Dir(exe), "meowflix.yaml")
		}
	}

	// Messages shown by this process (message boxes) follow ui.language.
	if c, err := config.Parse(absCfg, false); err == nil {
		i18n.SetDefault(c.UI.Language)
	}

	// On Windows, handle service control / SCM-managed execution. On other
	// platforms this returns handled=false unless a -service action was given.
	if handled, err := runService(absCfg, *svcAction); handled {
		writeResult(*resultFile, err)
		if err != nil {
			fmt.Fprintln(os.Stderr, "service:", err)
			os.Exit(1)
		}
		return
	}

	if *windowMode {
		if err := runWindow(absCfg); err != nil {
			notify(err.Error())
			os.Exit(1)
		}
		return
	}

	if *settings {
		if *after > 0 {
			if err := openAfterHandover(absCfg, *after); err != nil {
				notify(err.Error())
				os.Exit(1)
			}
			return
		}
		// Already running (console, autostart or service)? Just open its page.
		err := instance.OpenSettings(context.Background(), absCfg)
		if err == nil {
			return
		}
		if !errors.Is(err, instance.ErrNotRunning) {
			notify(err.Error())
			os.Exit(1)
		}
	}

	if err := runConsole(absCfg, *settings); err != nil {
		slog.Error("fatal", slog.String("err", err.Error()))
		if *settings {
			notify(err.Error())
		}
		os.Exit(1)
	}
}

// runWindow shows the settings window of the instance running for cfgPath
// (WebView2 on Windows), falling back to a browser app window.
func runWindow(cfgPath string) error {
	login := func() (string, error) { return instance.LoginLink(context.Background(), cfgPath) }
	link, err := login()
	if err != nil {
		if errors.Is(err, instance.ErrNotRunning) {
			return i18n.Errorf("MeowFlixEmby 没有在运行")
		}
		return err
	}
	err = window.Run(window.Options{
		URL:          link,
		Icon:         tray.Icon,
		Relogin:      login,
		OpenExternal: func(u string) { _ = ui.Open(u) },
	})
	if errors.Is(err, window.ErrUnavailable) {
		return ui.OpenApp(link) // no WebView2 runtime: browser app window
	}
	return err
}

// openAfterHandover waits for process pid (the instance handing over, e.g.
// to the Windows service) to exit, then opens the new instance's settings
// page as soon as it is up. It never starts an instance itself.
func openAfterHandover(cfgPath string, pid int) error {
	deadline := time.Now().Add(30 * time.Second)
	for instance.Alive(pid) && time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
	}
	deadline = time.Now().Add(45 * time.Second)
	for {
		err := instance.OpenSettings(context.Background(), cfgPath)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			if errors.Is(err, instance.ErrNotRunning) {
				return i18n.Errorf("MeowFlixEmby 没有在 45 秒内启动，请检查服务状态或日志")
			}
			return err
		}
		time.Sleep(time.Second)
	}
}

// writeResult reports an elevated helper's outcome to the process that
// started it (install.RunElevated).
func writeResult(path string, err error) {
	if path == "" {
		return
	}
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	_ = os.WriteFile(path, []byte(msg), 0o600)
}

// buildInfo is the injected version metadata.
func buildInfo() daemon.BuildInfo {
	return daemon.BuildInfo{Version: version, Commit: commit, Date: buildDate}
}

// runConsole runs the daemon in the foreground until interrupted. After an
// update was installed it starts the new executable and exits.
// openSettings also opens the settings page once it is up (double-click).
func runConsole(cfgPath string, openSettings bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	d := daemon.New(daemon.Options{
		ConfigPath:   cfgPath,
		Mode:         daemon.ModeConsole,
		Build:        buildInfo(),
		OpenSettings: openSettings,
	})
	err := d.Run(ctx)
	if errors.Is(err, daemon.ErrRestart) {
		return relaunch(cfgPath)
	}
	return err
}

// relaunch starts the (updated) executable with the same arguments and
// console. The current process exits right after. A double-click start is
// relaunched with an explicit -config so the update does not pop up the
// settings page again.
func relaunch(cfgPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("restart after update: %w", err)
	}
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"-config", cfgPath}
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("restart after update: %w", err)
	}
	return cmd.Process.Release()
}
