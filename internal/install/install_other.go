//go:build !windows

package install

// Get reports Supported=false outside Windows.
func Get(o Options) Status { return Status{Exe: o.Exe, Config: o.Config} }

func InstallAutostart(Options) error       { return ErrUnsupported }
func UninstallAutostart(Options) error     { return ErrUnsupported }
func CreateShortcut(Options) error         { return ErrUnsupported }
func RemoveShortcut(Options) error         { return ErrUnsupported }
func InstallService(string, string) error  { return ErrUnsupported }
func UninstallService() error              { return ErrUnsupported }
func StartService() error                  { return ErrUnsupported }
func StopService() error                   { return ErrUnsupported }
func RunElevated(string, []string) error   { return ErrUnsupported }
func ServiceState() (string, string, bool) { return "", "", false }

// SpawnDetached is unsupported outside Windows.
func SpawnDetached(string, ...string) error { return ErrUnsupported }
