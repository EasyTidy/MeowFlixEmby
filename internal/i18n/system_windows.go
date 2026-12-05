//go:build windows

package i18n

import "golang.org/x/sys/windows"

var procGetUserDefaultUILanguage = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// System is the Windows display language (zh for any Chinese variant).
func System() string {
	id, _, _ := procGetUserDefaultUILanguage.Call()
	const langChinese = 0x04 // primary language id
	if id&0x3FF == langChinese {
		return ZH
	}
	return EN
}
