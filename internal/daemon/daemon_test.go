package daemon

import (
	"testing"

	"github.com/EasyTidy/MeowFlixEmby/internal/config"
)

func TestCoreEqualIgnoresShellSections(t *testing.T) {
	a := config.Default()
	a.Server.Address = "http://emby:8096"
	b := a.Clone()
	b.UI.Listen = "127.0.0.1:1"
	b.Tray.Enabled = !a.Tray.Enabled
	b.Update.Mirror = "https://mirror.example/"
	b.Log.Level = "debug"
	if !coreEqual(a, b) {
		t.Fatal("log/ui/tray/update changes must not restart the cast session")
	}
	b.Players.Exe["mpv"] = `C:\mpv.exe`
	if coreEqual(a, b) {
		t.Fatal("player change must restart the cast session")
	}
}

func TestSanitizeShellKeepsPageReachable(t *testing.T) {
	c := config.Default()
	c.UI.Listen = "0.0.0.0:80"
	c.Update.IntervalHours = 0
	c.Tray.Enabled = true
	got := sanitizeShell(c)
	if got.UI != config.Default().UI || got.Update != config.Default().Update {
		t.Fatalf("invalid ui/update should fall back to defaults: %+v %+v", got.UI, got.Update)
	}
	if !got.Tray.Enabled {
		t.Fatal("valid sections must be kept")
	}
}
