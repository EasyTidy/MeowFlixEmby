//go:build !windows

package window

// Run is unavailable outside Windows.
func Run(Options) error { return ErrUnavailable }
