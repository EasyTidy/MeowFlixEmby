// Command meowflix is the standalone entry point for the MeowFlixEmby daemon.
//
// It runs in the foreground by default, supervised by internal/daemon (config
// hot reload, local settings page, tray icon, update checks). Started with no
// arguments at all (double-clicked), it opens the settings page of the daemon
// already running for meowflix.yaml next to the exe, or starts one and opens
// the page. On Windows it can also install and run
// as a Windows service via the -service flag (install|uninstall|start|stop|
// status|run); when launched by the Service Control Manager it detects that and
// runs under the SCM automatically.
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

	"github.com/EasyTidy/MeowFlixEmby/internal/daemon"
	"github.com/EasyTidy/MeowFlixEmby/internal/instance"
)

// Build metadata, injected via -ldflags "-X main.version=... -X main.commit=... -X main.buildDate=...".
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func main() {
	cfgPath := flag.String("config", "meowflix.yaml", "path to config file")
	svcAction := flag.String("service", "", "Windows service control: install|uninstall|start|stop|status|run")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	// No arguments at all means meowflix.exe was double-clicked (every
	// scripted start passes -config): open the settings page.
	doubleClick := len(os.Args) == 1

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
	if doubleClick {
		// A shortcut's "Start in" may differ from the exe directory, where
		// the double-click user keeps meowflix.yaml.
		if exe, err := os.Executable(); err == nil {
			absCfg = filepath.Join(filepath.Dir(exe), "meowflix.yaml")
		}
	}

	// On Windows, handle service control / SCM-managed execution. On other
	// platforms this returns handled=false unless a -service action was given.
	if handled, err := runService(absCfg, *svcAction); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, "service:", err)
			os.Exit(1)
		}
		return
	}

	if doubleClick {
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

	if err := runConsole(absCfg, doubleClick); err != nil {
		slog.Error("fatal", slog.String("err", err.Error()))
		if doubleClick {
			notify(err.Error())
		}
		os.Exit(1)
	}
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
