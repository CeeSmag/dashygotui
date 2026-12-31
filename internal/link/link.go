// Package link finds the web addresses in a text and draws them as something to click on. The
// terminal does the clicking: it is told where a piece of text leads (the sequence OSC 8), and
// one that does not know that shows the text as it is.
//
// The text may come from elsewhere, such as the output of a program, so two things hold for all
// that this package returns. What the user reads is where a click leads: an address is linked to
// its own words and to nothing else, and one that is not what it looks like is not linked. And
// nothing in the text reaches the terminal as a command, but for colours and styles.
package link

import (
	"fmt"
	"hash/crc32"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/internal/pasted"
	"github.com/CeeSmag/dashygotui/theme"
)

var (
	// candidate is what may be an address: up to a space, a quote, an angle bracket or a mark of
	// punctuation that is not ASCII. Letters of other scripts, and what nobody can see, are part
	// of it, so that the address before them is not taken for the whole.
	candidate = regexp.MustCompile(`(?i)\bhttps?://(?:[!#-;=?-_a-~…]|[^\x00-\x7F\p{Z}\p{P}])+`)
	// address is a candidate that leads where it says: a plain host, an optional port, and only
	// the characters of the standard, RFC 3986.
	address = regexp.MustCompile(`(?i)^https?://([a-z0-9][a-z0-9._-]*|\[[0-9a-f:.]+\])(:[0-9]+)?([/?#][!#-;=?-\[\]_a-z~]*)?$`)
	// sgr is a sequence that sets colours and styles.
	sgr = regexp.MustCompile("\x1b\\[[0-9;:]*m")
)

// Find returns the web addresses in s, in order: those that begin with http:// or https://.
//
// What a sentence puts after an address is not part of it: a full stop, a comma, a quote, a
// bracket that was not opened in it. These are no addresses, and [Wrap] shows them as text:
//   - one with a name before the host, https://bank.example@evil.example, which leads to the
//     host after the @
//   - one with letters that are not ASCII, which may look like others. In a path they can be
//     written as %C3%A9, as [net/url.URL.String] does
//   - one that ends in "..." or "…", which has been cut short.
func Find(s string) []string {
	var out []string
	words, _ := split(s)
	for _, a := range find(words) {
		if a.good {
			out = append(out, words[a.from:a.to])
		}
	}
	return out
}

// Clean returns an address that stands on its own, such as the output of a program that prints
// one, as the user reads it: in one line, without escape sequences and without what nobody can
// see. Clean it once, and what is shown, copied and drawn as a code is the same.
func Clean(address string) string {
	line, _ := pasted.Line(ansi.Strip(address), true)
	return strings.TrimSpace(line)
}

// Wrap breaks s into lines of at most w cells as text.Wrap does, and makes the addresses that
// [Find] finds something to click on. An address that is too long is broken where the line ends
// and nowhere else, and each piece of it leads to the whole. In TTY mode there is nothing to
// click on, only the lines.
//
// Colours and styles in s stay, and hold for each line on its own. All other escape sequences
// are taken out, links of the text's own as well, and so are control characters.
func Wrap(th *theme.Theme, s string, w int) []string {
	if w <= 0 {
		return nil
	}
	words, marks := split(s)
	for _, a := range find(words) {
		begin, end := mark{at: a.from, turn: true}, mark{at: a.to, turn: true}
		if to := words[a.from:a.to]; a.good && !th.ASCII {
			// The same id tells the terminal that the pieces are one link.
			begin.seq = ansi.SetHyperlink(to, fmt.Sprintf("id=%08x", crc32.ChecksumIEEE([]byte(to))))
			end.seq = ansi.ResetHyperlink()
		}
		marks = append(marks, begin, end)
	}
	slices.SortStableFunc(marks, func(a, b mark) int { return a.at - b.at })

	// A line may be broken after a hyphen, but not in an address, so another character stands for
	// those meanwhile. Unicode keeps it for such uses: no text has it.
	const hyphen = "\ufdd0"
	var b strings.Builder
	pos, inside := 0, false
	for _, m := range append(marks, mark{at: len(words)}) {
		part := words[pos:m.at]
		if inside {
			part = strings.ReplaceAll(part, "-", hyphen)
		}
		b.WriteString(part + m.seq)
		pos, inside = m.at, inside != m.turn
	}
	return strings.Split(strings.ReplaceAll(lipgloss.Wrap(b.String(), w, " "), hyphen, "-"), "\n")
}

// mark is something between the words of a text.
type mark struct {
	at   int    // before the byte with this number
	seq  string // an escape sequence, or nothing
	turn bool   // an address begins or ends here
}

// split takes s apart into the words, which are all that can be read, and the colours between
// them.
func split(s string) (words string, colours []mark) {
	var b strings.Builder
	pos := 0
	for _, at := range append(sgr.FindAllStringIndex(s, -1), []int{len(s), len(s)}) {
		b.WriteString(strings.Map(readable, ansi.Strip(s[pos:at[0]])))
		colours = append(colours, mark{at: b.Len(), seq: s[at[0]:at[1]]})
		pos = at[1]
	}
	return b.String(), colours
}

// readable drops the control characters that [ansi.Strip] leaves, and those that turn the
// direction of the text around, with which an address can be made to read as another.
func readable(r rune) rune {
	switch {
	case r == '\n':
		return r
	case r == '\t':
		return ' '
	case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r):
		return -1
	}
	return r
}

// found is a piece of a text that looks like an address. It is a good one if it is what it
// looks like.
type found struct {
	from, to int
	good     bool
}

func find(words string) []found {
	var out []found
	for _, at := range candidate.FindAllStringIndex(words, -1) {
		all := words[at[0]:at[1]]
		a := trim(all)
		cut := strings.HasPrefix(all[len(a):], "...")
		out = append(out, found{at[0], at[0] + len(a), !cut && address.MatchString(a)})
	}
	return out
}

// trim takes off the end of s what belongs to the sentence around it.
func trim(s string) string {
	for {
		n := len(s) - 1
		switch s[n] {
		case '.', ',', ';', ':', '!', '?', '\'':
		case ')', ']', '}':
			opening := map[byte]string{')': "(", ']': "[", '}': "{"}[s[n]]
			if strings.Count(s, opening) >= strings.Count(s, s[n:]) {
				return s
			}
		default:
			return s
		}
		s = s[:n]
	}
}
