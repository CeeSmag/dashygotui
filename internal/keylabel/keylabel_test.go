package keylabel

import (
	"testing"

	"charm.land/bubbles/v2/key"

	"github.com/CeeSmag/dashygotui/theme"
)

func TestName(t *testing.T) {
	for name, want := range map[string]string{
		"":              "",
		"q":             "q",
		"Q":             "Q",
		"é":             "é",
		"+":             "+",
		"esc":           "Esc",
		"f5":            "F5",
		"pgup":          "PgUp",
		"pgdown":        "PgDn",
		"left":          "Left",
		"shift+tab":     "Shift+Tab",
		"ctrl+x":        "Ctrl+X",
		"ctrl+alt+home": "Ctrl+Alt+Home",
		"ctrl++":        "Ctrl++",
		"alt+pgup":      "Alt+PgUp",
	} {
		if got := Name(name); got != want {
			t.Errorf("Name(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestPair(t *testing.T) {
	tests := []struct{ a, b, unicode, tty string }{
		{"up", "down", "↑↓", "Up/Dn"},
		{"left", "right", "←→", "</>"},
		{"down", "up", "Down/Up", "Down/Up"},
		{"+", "-", "+/-", "+/-"},
		{"w", "down", "w/Down", "w/Down"},
		{"", "s", "s", "s"},
		{"up", "", "Up", "Up"},
		{"", "", "", ""},
	}
	for _, tt := range tests {
		if got := Pair(theme.UnicodeGlyphs(), tt.a, tt.b); got != tt.unicode {
			t.Errorf("Pair(%q, %q) = %q, want %q", tt.a, tt.b, got, tt.unicode)
		}
		if got := Pair(theme.TTYGlyphs(), tt.a, tt.b); got != tt.tty {
			t.Errorf("Pair(%q, %q) on a TTY = %q, want %q", tt.a, tt.b, got, tt.tty)
		}
	}
}

func TestKeys(t *testing.T) {
	b := key.NewBinding(key.WithKeys("a", "b"))
	if got := First(Keys(b), "none"); got != "a" {
		t.Errorf("first key = %q", got)
	}
	b.SetEnabled(false)
	if got := First(Keys(b), "none"); got != "none" {
		t.Errorf("first key of a disabled binding = %q, want the default", got)
	}
}
