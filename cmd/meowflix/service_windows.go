//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"

	"github.com/EasyTidy/MeowFlixEmby/internal/daemon"
	"github.com/EasyTidy/MeowFlixEmby/internal/install"
)

// runService handles Windows service control actions and SCM-managed execution.
// It returns handled=true when it took over the process lifecycle (either a
// -service subcommand or running under the SCM), so main should not continue.
// action may list several steps separated by commas ("install,start"), which
// the settings page uses to need only one UAC prompt.
func runService(cfgPath, action string) (handled bool, err error) {
	// Detect launch by the Service Control Manager (no -service flag needed).
	isService, serr := svc.IsWindowsService()
	if serr != nil {
		return false, fmt.Errorf("detect service session: %w", serr)
	}
	if isService {
		return true, runUnderSCM(cfgPath)
	}
	if action == "" {
		return false, nil // foreground console mode
	}
	if action == "run" {
		// Force running under SCM machinery (used by the service binary itself).
		return true, runUnderSCM(cfgPath)
	}
	for _, step := range strings.Split(action, ",") {
		if err := serviceStep(strings.TrimSpace(step), cfgPath); err != nil {
			return true, err
		}
	}
	return true, nil
}

func serviceStep(step, cfgPath string) error {
	switch step {
	case "install":
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("locate executable: %w", err)
		}
		if err := install.InstallService(exe, cfgPath); err != nil {
			return err
		}
		fmt.Printf("installed service %q (exe=%s config=%s)\n", install.ServiceName, exe, cfgPath)
	case "uninstall", "remove":
		if err := install.UninstallService(); err != nil {
			return err
		}
		fmt.Printf("uninstalled service %q\n", install.ServiceName)
	case "start":
		if err := install.StartService(); err != nil {
			return err
		}
		fmt.Printf("started service %q\n", install.ServiceName)
	case "stop":
		if err := install.StopService(); err != nil {
			return err
		}
		fmt.Printf("stopped service %q\n", install.ServiceName)
	case "status":
		state, _, ok := install.ServiceState()
		if !ok {
			return fmt.Errorf("service %q not installed", install.ServiceName)
		}
		fmt.Printf("service %q state: %s\n", install.ServiceName, state)
	default:
		return fmt.Errorf("unknown -service action %q (install|uninstall|start|stop|status)", step)
	}
	return nil
}

// meowflixService adapts the app to the svc.Handler interface.
type meowflixService struct {
	cfgPath string
}

// Execute is the SCM entry point: it starts the app and translates service
// control requests (stop/shutdown) into context cancellation.
func (m *meowflixService) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	changes <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	d := daemon.New(daemon.Options{ConfigPath: m.cfgPath, Mode: daemon.ModeService, Build: buildInfo()})
	errc := make(chan error, 1)
	go func() { errc <- d.Run(ctx) }()

	changes <- svc.Status{State: svc.Running, Accepts: accepted}
	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-errc:
				case <-time.After(10 * time.Second):
				}
				return false, 0
			}
		case err := <-errc:
			if errors.Is(err, daemon.ErrRestart) {
				// An update replaced the executable. Exiting without reporting
				// "stopped" makes the SCM treat this as a failure and apply
				// the recovery action (restart after 5s) into the new binary.
				os.Exit(1)
			}
			return false, 0
		}
	}
}

// runUnderSCM runs the service handler loop.
func runUnderSCM(cfgPath string) error {
	return svc.Run(install.ServiceName, &meowflixService{cfgPath: cfgPath})
}
