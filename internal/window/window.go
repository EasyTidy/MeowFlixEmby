// Package window shows the settings page in MeowFlixEmby's own window.
//
// On Windows the page runs in a WebView2 control (the Edge engine that ships
// with Windows 10/11) inside a native window whose title bar takes the page's
// colors: the page reports its theme-color and title through a script
// binding, and the title bar is recolored with the DWM caption-color API
// (Windows 11; Windows 10 gets light/dark only). Only one window is kept:
// opening it again hands the new login link to the open window.
//
// Elsewhere, or without the WebView2 runtime, Run returns ErrUnavailable and
// the caller falls back to a browser.
package window

import "errors"

// ErrUnavailable means no native window can be shown here.
var ErrUnavailable = errors.New("window: native window unavailable")

// Options configures the window.
type Options struct {
	URL string
	// Icon returns ICO data for a logo style (the page reports its style).
	Icon func(style string) []byte
	// DataDir holds the WebView2 profile (cookies, cache).
	DataDir string
	// Relogin returns a fresh login link (optional).
	Relogin func() (string, error)
	// OpenExternal opens a URL in the default browser (optional).
	OpenExternal func(url string)
}
