// Package harmless makes a text that comes from elsewhere, such as the name of a file or what a
// command has written, safe to draw: it is only read, and does nothing to the terminal or to the
// text around it.
package harmless

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/text"
)

// Text is s without escape sequences, colours as well, and without the marks that turn the
// direction of writing around, with which a name can be made to read as another. A space takes the
// place of any control character but a line break.
func Text(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' }) {
		return s // most are
	}
	s = strings.ToValidUTF8(ansi.Strip(strings.ReplaceAll(s, "\r\n", "\n")), "?")
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Bidi_Control, r):
			return -1
		case r != '\n' && unicode.IsControl(r):
			return ' '
		}
		return r
	}, s)
}

// Line is [Text] on one line.
func Line(s string) string { return text.OneLine(Text(s)) }
