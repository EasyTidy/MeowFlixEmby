// Package install manages how MeowFlixEmby is started on Windows: the
// per-user login autostart entry, the Windows service and a desktop
// shortcut. It is the settings-page counterpart of the scripts in
// deploy/windows and writes the same registry value and launcher, so the
// two can be mixed.
package install

import "errors"

// ErrUnsupported is returned on platforms other than Windows.
var ErrUnsupported = errors.New("install: only supported on Windows")

// ErrCancelled means the user declined the UAC prompt.
var ErrCancelled = errors.New("install: administrator permission was declined")

// ServiceName is the Windows service name (matches cmd/meowflix).
const ServiceName = "MeowFlixEmby"

// Status describes every start method.
type Status struct {
	Supported bool   `json:"supported"`
	Exe       string `json:"exe"`
	Config    string `json:"config"`
	Elevated  bool   `json:"elevated"`

	Autostart struct {
		Installed  bool   `json:"installed"`
		Command    string `json:"command,omitempty"`
		PointsHere bool   `json:"points_here"` // starts this exe with this config
	} `json:"autostart"`

	Service struct {
		Installed  bool   `json:"installed"`
		State      string `json:"state,omitempty"` // running | stopped | start-pending | ...
		Command    string `json:"command,omitempty"`
		PointsHere bool   `json:"points_here"`
	} `json:"service"`

	Shortcut struct {
		Exists bool   `json:"exists"`
		Path   string `json:"path"`
	} `json:"shortcut"`
}

// Options identifies the installation being managed.
type Options struct {
	Exe    string // absolute meowflix.exe path
	Config string // absolute config path
	// AsService is true when the calling process is the Windows service: it
	// runs as SYSTEM, so per-user locations (HKCU, the user's desktop) are
	// not the logged-in user's. The shortcut then goes to the public desktop.
	AsService bool
	// Icon is ICO data for the desktop shortcut (optional).
	Icon []byte
}
