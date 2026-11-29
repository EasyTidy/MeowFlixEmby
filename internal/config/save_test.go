package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# top comment
server:
  type: emby
  address: http://emby.local:8096   # line comment
  username: alice
  password: "p@ss: word"
  device_name: "Living Room"

players:
  # which player
  default: mpv
  exe:
    mpv: C:\mpv\mpv.exe

custom_key: keep-me
`

func TestSavePreservesCommentsAndStyle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meowflix.yaml")
	if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(path, false)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Server.Username = "bob"
	cfg.Players.Fullscreen = true
	cfg.Tray.Enabled = true
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	out := string(raw)

	for _, want := range []string{
		"# top comment",
		"# line comment",
		"# which player",
		"username: bob",
		`password: "p@ss: word"`,
		`device_name: "Living Room"`,
		"fullscreen: true",
		"custom_key: keep-me",
		"tray:\n  enabled: true\n",
		"\n\nplayers:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("saved config missing %q:\n%s", want, out)
		}
	}
	// Defaults the user never wrote must not be spelled out.
	for _, unwanted := range []string{"skip_tls_verify", "interval_hours", "path_maps", "api_base", "icon:"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("saved config should not add default %q:\n%s", unwanted, out)
		}
	}

	back, err := Parse(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if back.Server.Username != "bob" || !back.Players.Fullscreen || !back.Tray.Enabled ||
		back.Server.Password != "p@ss: word" || back.Players.Exe["mpv"] != `C:\mpv\mpv.exe` {
		t.Fatalf("round trip mismatch: %+v", back)
	}
}

func TestSaveCreatesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.yaml")
	cfg := Default()
	cfg.Server.Address = "http://x:8096"
	cfg.Server.APIKey = "k"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Server.Address != "http://x:8096" || back.UI.Listen != DefaultUIListen {
		t.Fatalf("unexpected %+v", back)
	}
}

func TestValidateUIListenMustBeLoopback(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:18096": true, "localhost:1": true, "[::1]:80": true,
		"0.0.0.0:18096": false, "192.168.1.2:18096": false, ":18096": false, "127.0.0.1:0": false,
	} {
		err := UIConfig{Enabled: true, Listen: addr}.Validate()
		if (err == nil) != ok {
			t.Errorf("listen %q: err=%v, want ok=%v", addr, err, ok)
		}
	}
}

func TestValidateTrayIcon(t *testing.T) {
	for _, s := range append([]string{""}, IconStyles...) {
		if err := (TrayConfig{Icon: s}).Validate(); err != nil {
			t.Errorf("icon %q: %v", s, err)
		}
	}
	if err := (TrayConfig{Icon: "bogus"}).Validate(); err == nil {
		t.Error("unknown icon style should be rejected")
	}
	if (TrayConfig{}).IconStyle() != DefaultIconStyle {
		t.Error("empty icon should mean the default style")
	}
}

func TestValidateUITheme(t *testing.T) {
	for _, th := range append([]string{""}, Themes...) {
		if err := (UIConfig{Theme: th}).Validate(); err != nil {
			t.Errorf("theme %q: %v", th, err)
		}
	}
	if err := (UIConfig{Theme: "pink"}).Validate(); err == nil {
		t.Error("unknown theme should be rejected")
	}
}
