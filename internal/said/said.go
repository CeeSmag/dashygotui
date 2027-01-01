// Package said is what the library's own addons tell the engine about the messages of the
// footer, which the user can read again later: what is not worth that, and what nobody may read.
package said

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Footer is kept by each dashboard, as its [dashygotui.Local] of this type with an empty key.
type Footer struct {
	Hint func(words string) // says something about the key just pressed, which is not kept
	// Secrets were typed into a field that hides them, or were there before. Any later message
	// may name one, so they stay: people type them, and there are never many.
	Secrets []string
}

// Hide adds secrets.
func (f *Footer) Hide(secrets ...string) {
	for _, s := range secrets {
		if s != "" && !slices.Contains(f.Secrets, s) {
			f.Secrets = append(f.Secrets, s)
		}
	}
}

// Refused says that a secret was not saved. A short one is let go: a slip of the finger is not
// to leave holes in all that is said from then on.
func (f *Footer) Refused(secret string) {
	f.Secrets = slices.DeleteFunc(f.Secrets, func(s string) bool { return s == secret && short(s) })
}

// short reports whether a secret may well be a part of other words.
func short(secret string) bool { return utf8.RuneCountInString(secret) < 4 }

// withLines are secrets and, of one that has several lines, such as a key, each line that is not short:
// what a command writes is read line by line, and not all of it may be on screen.
func withLines(secrets []string) []string {
	all := slices.Clone(secrets)
	for _, s := range secrets {
		if !strings.Contains(s, "\n") {
			continue
		}
		for line := range strings.Lines(s) {
			if line = strings.TrimSpace(line); !short(line) {
				all = append(all, line)
			}
		}
	}
	return all
}

// Without is s with "***" for each secret, also where it is written as %q, JSON or an address
// writes it, and for each line of one that has several. Of a short one the whole word goes that it is in, from space to space: what would be left
// of "B***ckup" says what is missing.
func Without(s string, secrets ...string) string {
	const spaces = " \t\r\n"
	var gone []bool // most texts have none of them
	for _, secret := range withLines(secrets) {
		quoted := strconv.Quote(secret)
		inJSON, _ := json.Marshal(secret) // a string always goes
		for _, form := range []string{secret, strings.Join(strings.Fields(secret), " "), quoted[1 : len(quoted)-1],
			string(inJSON[1 : len(inJSON)-1]), url.QueryEscape(secret), url.PathEscape(secret), url.User(secret).String()} {
			for at, done := 0, 0; form != ""; at++ {
				i := strings.Index(s[at:], form)
				if i < 0 {
					break
				}
				if gone == nil {
					gone = make([]bool, len(s))
				}
				at += i
				from, to := max(at, done), at+len(form)
				if short(secret) {
					from = strings.LastIndexAny(s[:at], spaces) + 1
					to += strings.IndexAny(s[to:]+" ", spaces)
					at = to - 1
				}
				for ; from < to; from++ {
					gone[from] = true
				}
				done = to
			}
		}
	}
	if gone == nil {
		return s
	}
	var b strings.Builder
	for i := range gone {
		if !gone[i] {
			b.WriteByte(s[i])
		} else if i == 0 || !gone[i-1] {
			b.WriteString("***")
		}
	}
	return b.String()
}
