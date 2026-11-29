package tray

import (
	"bytes"
	"testing"

	"github.com/EasyTidy/MeowFlixEmby/internal/config"
)

// Every selectable style must have an embedded icon (run tools/genlogo).
func TestEveryIconStyleIsEmbedded(t *testing.T) {
	classic := Icon("classic")
	for _, s := range config.IconStyles {
		b, err := icons.ReadFile("icons/" + s + ".ico")
		if err != nil {
			t.Errorf("style %q: %v", s, err)
			continue
		}
		if !bytes.HasPrefix(b, []byte{0, 0, 1, 0}) {
			t.Errorf("style %q: not an ICO file", s)
		}
		if s != "classic" && bytes.Equal(b, classic) {
			t.Errorf("style %q is identical to classic", s)
		}
	}
	if !bytes.Equal(Icon("no-such-style"), classic) {
		t.Error("unknown style should fall back to classic")
	}
}
