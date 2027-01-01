// Package keylabel writes key bindings the way footers and pop-ups show them:
// "Esc", "Ctrl+X", "↑↓". The names come from the bound keys, never from a
// binding's help text, which may hold symbols a terminal cannot draw.
package keylabel

import (
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"

	"github.com/CeeSmag/dashygotui/theme"
)

// Keys returns the names of the keys that trigger b: none when it is disabled.
func Keys(b key.Binding) []string {
	if !b.Enabled() {
		return nil
	}
	return slices.Clone(b.Keys())
}

// First returns the first of names, or def when there is none.
func First(names []string, def string) string {
	if len(names) == 0 {
		return def
	}
	return names[0]
}

// Name writes the key called name for people: "esc" is "Esc", "ctrl+x" is
// "Ctrl+X", and a character on its own is itself. It adds only ASCII.
func Name(name string) string {
	var sb strings.Builder
	base := name
	for {
		i := strings.Index(base, "+")
		if i <= 0 || i == len(base)-1 { // no modifier left, or the plus key itself
			break
		}
		sb.WriteString(capital(base[:i]) + "+")
		base = base[i+1:]
	}
	switch {
	case base == "pgup":
		base = "PgUp"
	case base == "pgdown":
		base = "PgDn"
	case utf8.RuneCountInString(base) > 1:
		base = capital(base)
	case sb.Len() > 0:
		base = strings.ToUpper(base)
	}
	return sb.String() + base
}

// Glyph is [Name] with the theme's symbol for Enter.
func Glyph(g theme.Glyphs, name string) string {
	if name == "enter" {
		return g.Enter
	}
	return Name(name)
}

// Pair labels two keys that do opposite things: "+/-", or the theme's symbol
// for the up and down or the left and right arrows. An empty name is left out.
func Pair(g theme.Glyphs, a, b string) string {
	switch {
	case a == "up" && b == "down":
		return g.UpDown
	case a == "left" && b == "right":
		return g.LeftRight
	case a == "" || b == "":
		return Name(a + b)
	}
	return Name(a) + "/" + Name(b)
}

// PairOf is [Pair] for the first keys of two bindings.
func PairOf(g theme.Glyphs, a, b key.Binding) string {
	return Pair(g, First(Keys(a), ""), First(Keys(b), ""))
}

// capital returns s with its first letter in upper case.
func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
