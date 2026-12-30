// Package pasted makes text that the user has pasted fit into one line.
package pasted

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Line is s as one line. Line breaks at its end are dropped: copying often adds one.
// Others, tabs and no-break spaces become spaces, and what nobody can see is left out.
// changed says that there was something of that kind.
//
// With secret the line is for a field that is masked. There every space is a plain one,
// and characters that only shape their neighbours, such as a joiner in a Persian word, are
// left out too: in a password they are there by accident.
func Line(s string, secret bool) (line string, changed bool) {
	s = strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\r\n")
	line = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) && (secret || r == '\u00a0' || !unicode.Is(unicode.Zs, r)):
			return ' '
		case r == utf8.RuneError || unicode.IsControl(r):
			return -1
		case !secret && (r == '\u200c' || r == '\u200d' || unicode.Is(unicode.Variation_Selector, r)):
			return r
		case unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point):
			return -1
		}
		return r
	}, s)
	return line, line != s
}
