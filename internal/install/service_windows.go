//go:build windows

package install

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceDisplay = "MeowFlixEmby Cast Daemon"
	serviceDesc    = "Casts Emby/Jellyfin web playback to a local player and reports progress back."
)

// InstallService registers exe as an auto-start service running with the
// absolute config path (the SCM starts services in C:\Windows\System32).
// Needs administrator rights.
func InstallService(exe, cfg string) error {
	exe, cfg = absPath(exe), absPath(cfg)
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer m.Disconnect()

	if s, oerr := m.OpenService(ServiceName); oerr == nil {
		s.Close()
		return fmt.Errorf("service %q already installed", ServiceName)
	}
	s, err := m.CreateService(ServiceName, exe, mgr.Config{
		DisplayName:  serviceDisplay,
		Description:  serviceDesc,
		StartType:    mgr.StartAutomatic,
		ErrorControl: mgr.ErrorNormal,
	}, "-service", "run", "-config", cfg)
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	defer s.Close()

	// Auto-restart on failure: 5s, 5s, then every 30s; reset window 1 day.
	// The updater relies on this to come back on the new binary.
	if rerr := s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, uint32((24 * time.Hour).Seconds())); rerr != nil {
		fmt.Fprintf(os.Stderr, "warning: set recovery actions: %v\n", rerr)
	}
	return nil
}

// UninstallService stops the service (waiting up to 15s) and deletes it.
// Needs administrator rights.
func UninstallService() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		return fmt.Errorf("service %q not installed: %w", ServiceName, err)
	}
	defer s.Close()
	// Mark for deletion first: it completes as soon as the service stops.
	if err := s.Delete(); err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	if st, qerr := s.Query(); qerr == nil && st.State != svc.Stopped {
		_ = stopAndWait(s, 15*time.Second)
	}
	return nil
}

// StartService starts the installed service.
func StartService() error {
	return withService(func(s *mgr.Service) error {
		if err := s.Start(); err != nil {
			return fmt.Errorf("start service: %w", err)
		}
		return nil
	})
}

// StopService stops the service and waits up to 15s.
func StopService() error {
	return withService(func(s *mgr.Service) error { return stopAndWait(s, 15*time.Second) })
}

// ServiceState returns the service state ("" and false when not installed).
// Needs no administrator rights.
func ServiceState() (state, command string, installed bool) {
	_ = queryService(func(s *mgr.Service) error {
		installed = true
		if st, err := s.Query(); err == nil {
			state = StateString(st.State)
		}
		if c, err := s.Config(); err == nil {
			command = c.BinaryPathName
		}
		return nil
	})
	return state, command, installed
}

func withService(fn func(*mgr.Service) error) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		return fmt.Errorf("service %q not installed: %w", ServiceName, err)
	}
	defer s.Close()
	return fn(s)
}

// queryService opens the service with read-only rights, which (unlike
// mgr.Connect's full access) works without elevation.
func queryService(fn func(*mgr.Service) error) error {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(h)
	name, _ := windows.UTF16PtrFromString(ServiceName)
	sh, err := windows.OpenService(h, name, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return err
	}
	s := &mgr.Service{Name: ServiceName, Handle: sh}
	defer s.Close()
	return fn(s)
}

func stopAndWait(s *mgr.Service, timeout time.Duration) error {
	status, err := s.Control(svc.Stop)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return nil
		}
		return fmt.Errorf("stop service: %w", err)
	}
	deadline := time.Now().Add(timeout)
	for status.State != svc.Stopped {
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for the service to stop")
		}
		time.Sleep(300 * time.Millisecond)
		if status, err = s.Query(); err != nil {
			return fmt.Errorf("query service: %w", err)
		}
	}
	return nil
}

// StateString names a service state.
func StateString(s svc.State) string {
	switch s {
	case svc.Stopped:
		return "stopped"
	case svc.StartPending:
		return "start-pending"
	case svc.StopPending:
		return "stop-pending"
	case svc.Running:
		return "running"
	case svc.ContinuePending:
		return "continue-pending"
	case svc.PausePending:
		return "pause-pending"
	case svc.Paused:
		return "paused"
	default:
		return fmt.Sprintf("unknown(%d)", s)
	}
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
