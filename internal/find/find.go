// Package find is what looking for something has in common wherever it can be done: the
// [Field] with the text that the user types, and the [Query] that says which things have it
// and which of those come first.
package find

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/internal/pasted"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// most is how many characters can be typed. Nobody types more: a key is held down.
const most = 100

// Field is the text that is looked for. The zero value looks for nothing.
type Field struct {
	text   string
	typing bool
}

// Open starts the typing, at the end of the text that is there.
func (f *Field) Open() { f.typing = true }

// Close ends the typing. The text stays, and so does what it has found.
func (f *Field) Close() { f.typing = false }

// Clear ends the typing and forgets the text. It reports whether there was either.
func (f *Field) Clear() bool {
	was := f.Active()
	*f = Field{}
	return was
}

// Typing reports whether the keys go into the text.
func (f *Field) Typing() bool { return f.typing }

// Active reports whether something is looked for, or is about to be.
func (f *Field) Active() bool { return f.typing || f.text != "" }

// Text is what was typed.
func (f *Field) Text() string { return f.text }

// Type gives a key press to the text, while [Field.Typing], and reports whether it was used.
// Every key that types a character is. The others are for the list: the arrows, Enter, Esc.
func (f *Field) Type(msg tea.KeyPressMsg) (used bool) {
	switch name := msg.String(); {
	case name == "backspace": // and with nothing left still, so that one that is held leads nowhere
		_, last := utf8.DecodeLastRuneInString(f.text)
		f.text = f.text[:len(f.text)-last]
	case name == "ctrl+u":
		f.text = ""
	case msg.Text == "" || strings.ContainsFunc(msg.Text, unicode.IsControl):
		return false
	case utf8.RuneCountInString(f.text+msg.Text) <= most:
		f.text += msg.Text
	}
	return true
}

// Paste adds text that was pasted, on one line, or as much of it as there is room for.
func (f *Field) Paste(s string) {
	line, _ := pasted.Line(s, false)
	all := []rune(f.text + line)
	f.text = string(all[:min(len(all), most)])
}

// Draw draws the text after mark, in w cells, with the cursor while [Field.Typing]. Of a longer
// one the end is shown, where it is typed.
func (f *Field) Draw(th *theme.Theme, mark string, w int) string {
	cursor := ""
	if f.typing {
		cursor = "_"
	}
	end := f.text
	for end != "" && text.Width(mark)+text.Width(end)+len(cursor) > w {
		_, first := utf8.DecodeRuneInString(end)
		end = end[first:]
	}
	return th.Key.Render(mark) + th.White.Render(end) + th.Key.Render(cursor)
}

// Say is what the border of a list says while something is looked for in it, the longest
// first: "/oslo_  40 of 200" when found of all its things have the text, and "/oslo_". The
// text takes w cells at most.
func (f *Field) Say(th *theme.Theme, w, found, all int) []string {
	short := f.Draw(th, "/", w)
	return []string{short + th.Muted.Render(fmt.Sprintf("  %d of %d", found, all)), short}
}

// Nothing is what a list says in which nothing was found.
func (f *Field) Nothing() string {
	return fmt.Sprintf("Nothing here has %q in it.", strings.TrimSpace(f.text))
}

// Query is a text as words. It finds the things that have all of them, in any order, whatever
// the case and with or without the accents: "cafe" finds "Café", and "café" finds "Cafe".
type Query struct {
	words [][]byte
	name  []byte // the texts of the thing that was looked at last, folded: kept for their room
	rest  []byte
}

// For is the query for a text.
func For(text string) *Query {
	q := &Query{}
	for _, w := range strings.Fields(text) {
		q.words = append(q.words, fold(nil, w))
	}
	return q
}

// How well a word is found. A name in which all words are somewhere comes before one that
// lacks a word, however many of the others that has.
const (
	isName    = iota // the name is the word
	begins           // the name begins with it
	aWord            // a word of the name begins with it
	inside           // it is inside the name, or runs over its spaces
	elsewhere = 1000 // it is only in the other texts
)

// Rank reports whether a thing with this name and these other texts has all words of q, each
// in any of the texts, and how well: the lower, the earlier it belongs in a list that shows
// the best first. Without a word everything is found, and ranks alike.
//
// In the name a word may run over a space or a hyphen from the beginning of a word on:
// "backup" finds "Back Up Now".
func (q *Query) Rank(name string, others ...string) (rank int, ok bool) {
	if len(q.words) == 0 {
		return 0, true
	}
	q.name, q.rest = fold(q.name[:0], name), q.rest[:0]
	for _, w := range q.words {
		if how, ok := inName(q.name, w); ok {
			rank += how
			continue
		}
		if len(q.rest) == 0 {
			for _, s := range others {
				q.rest = append(fold(q.rest, s), '\n') // which no word has in it
			}
		}
		if !bytes.Contains(q.rest, w) {
			return 0, false
		}
		rank += elsewhere
	}
	return rank, true
}

// inName is how well word is found in name, if it is. Both are folded.
func inName(name, word []byte) (how int, ok bool) {
	at := bytes.Index(name, word)
	switch {
	case at == 0 && len(word) == len(name):
		return isName, true
	case at == 0:
		return begins, true
	}
	over := false
	for i := range name {
		if !letter(name[i]) || i > 0 && letter(name[i-1]) {
			continue // no word begins here
		}
		if bytes.HasPrefix(name[i:], word) {
			return aWord, true
		}
		over = over || runsOver(name[i:], word)
	}
	return inside, at > 0 || over
}

// runsOver reports whether name begins with word when what stands between its words, such as a
// space, does not count.
func runsOver(name, word []byte) bool {
	for _, c := range word {
		for len(name) > 0 && name[0] != c && !letter(name[0]) {
			name = name[1:]
		}
		if len(name) == 0 || name[0] != c {
			return false
		}
		name = name[1:]
	}
	return true
}

// letter reports whether b is part of a word: a letter or a digit, or a byte of a character
// that is not ASCII.
func letter(b byte) bool {
	return 'a' <= b && b <= 'z' || '0' <= b && b <= '9' || b >= utf8.RuneSelf
}

// fold appends s to buf as it is compared: in lower case and without accents.
func fold(buf []byte, s string) []byte {
	for _, r := range s {
		switch {
		case 'A' <= r && r <= 'Z':
			buf = append(buf, byte(r)+'a'-'A')
		case r < utf8.RuneSelf:
			buf = append(buf, byte(r))
		case 0x300 <= r && r <= 0x36f: // an accent, as a character after its letter
		default:
			r = unicode.ToLower(r)
			if p := plain(r); p != "" {
				buf = append(buf, p...)
			} else {
				buf = utf8.AppendRune(buf, r)
			}
		}
	}
	return buf
}

// plain is the lower-case letter r without its accent, as people type it who do not have it on
// their keyboard, or "" when there is no other way to write it.
func plain(r rune) string {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą', 'ǎ':
		return "a"
	case 'æ':
		return "ae"
	case 'ç', 'ć', 'ĉ', 'ċ', 'č':
		return "c"
	case 'ď', 'đ', 'ð':
		return "d"
	case 'è', 'é', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě':
		return "e"
	case 'ĝ', 'ğ', 'ġ', 'ģ':
		return "g"
	case 'ĥ', 'ħ':
		return "h"
	case 'ì', 'í', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ı', 'ǐ':
		return "i"
	case 'ĵ':
		return "j"
	case 'ķ':
		return "k"
	case 'ĺ', 'ļ', 'ľ', 'ŀ', 'ł':
		return "l"
	case 'ñ', 'ń', 'ņ', 'ň':
		return "n"
	case 'ò', 'ó', 'ô', 'õ', 'ö', 'ø', 'ō', 'ŏ', 'ő', 'ơ', 'ǒ':
		return "o"
	case 'œ':
		return "oe"
	case 'ŕ', 'ŗ', 'ř':
		return "r"
	case 'ś', 'ŝ', 'ş', 'š', 'ș':
		return "s"
	case 'ß':
		return "ss"
	case 'ţ', 'ť', 'ŧ', 'ț':
		return "t"
	case 'þ':
		return "th"
	case 'ù', 'ú', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ų', 'ư', 'ǔ':
		return "u"
	case 'ŵ':
		return "w"
	case 'ý', 'ÿ', 'ŷ':
		return "y"
	case 'ź', 'ż', 'ž':
		return "z"
	case 'ά':
		return "α"
	case 'έ':
		return "ε"
	case 'ή':
		return "η"
	case 'ί', 'ϊ', 'ΐ':
		return "ι"
	case 'ό':
		return "ο"
	case 'ύ', 'ϋ', 'ΰ':
		return "υ"
	case 'ώ':
		return "ω"
	case 'ς':
		return "σ"
	case 'ё':
		return "е"
	}
	// The Vietnamese letters with two accents, one block of them for each letter.
	switch {
	case 0x1ea0 <= r && r <= 0x1eb7:
		return "a"
	case 0x1eb8 <= r && r <= 0x1ec7:
		return "e"
	case 0x1ec8 <= r && r <= 0x1ecb:
		return "i"
	case 0x1ecc <= r && r <= 0x1ee3:
		return "o"
	case 0x1ee4 <= r && r <= 0x1ef1:
		return "u"
	case 0x1ef2 <= r && r <= 0x1ef9:
		return "y"
	}
	return ""
}
