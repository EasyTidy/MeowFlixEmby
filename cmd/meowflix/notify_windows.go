//go:build windows

package main

import (
	"golang.org/x/sys/windows"
)

// notify shows msg in a message box: a double-clicked console window closes
// as soon as the process exits, so stderr would never be read.
func notify(msg string) {
	text, err1 := windows.UTF16PtrFromString(msg)
	title, err2 := windows.UTF16PtrFromString("MeowFlixEmby")
	if err1 != nil || err2 != nil {
		return
	}
	const mbOK, mbIconWarning = 0x0, 0x30
	_, _ = windows.MessageBox(0, text, title, mbOK|mbIconWarning)
}
