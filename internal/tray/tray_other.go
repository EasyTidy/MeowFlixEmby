//go:build !windows

package tray

// Start reports ErrUnsupported: the tray is Windows-only for now.
func Start(Options) (Tray, error) { return nil, ErrUnsupported }
