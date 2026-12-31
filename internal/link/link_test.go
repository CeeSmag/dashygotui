package link_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

func TestFind(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, in, want string }{
		{"nothing", "Everything is done.", ""},
		{"a sentence", "Open https://anna.local:8443. Then log in.", "https://anna.local:8443"},
		{"a comma, a question", "Is it http://a.b/c, or http://a.b/d?", "http://a.b/c http://a.b/d"},
		{"brackets around it", "(see https://a.b/c) [https://a.b/d]: <https://a.b/e>", "https://a.b/c https://a.b/d https://a.b/e"},
		{"brackets in it", "(https://a.b/Go_(game)), https://a.b/x[1]", "https://a.b/Go_(game) https://a.b/x[1]"},
		{"quotes", `"https://a.b/c" 'https://a.b/d' “https://a.b/e”`, "https://a.b/c https://a.b/d https://a.b/e"},
		{"every character", "https://a.b/c-d_e.f~g:h@i!j$k&l'm(n)*o+p,q;r=s%20t?u/v?w#x/y?z=", "https://a.b/c-d_e.f~g:h@i!j$k&l'm(n)*o+p,q;r=s%20t?u/v?w#x/y?z="},
		{"hosts", "http://localhost:80/ http://192.168.1.5 http://[fe80::1]:8080/a http://my_nas HTTPS://A.B", "http://localhost:80/ http://192.168.1.5 http://[fe80::1]:8080/a http://my_nas HTTPS://A.B"},
		{"after a colour", "\x1b[36mhttps://a.b/c\x1b[m\nhttps://a\x1b[1m.b\x1b[m/d", "https://a.b/c https://a.b/d"},
		{"in a word", "xhttps://a.b", ""},
		{"no host", "https:// https://. https:///a https://:80 https://<host>/", ""},
		{"no port", "https://a.b:port/ https://a.b,https://c.d", ""},
		{"a name before the host", "https://bank.example@evil.example/ https://bank.example:443@evil.example", ""},
		{"a host in letters that look alike", "https://b\u0430nk.example/ https://bank.example.\u0430.evil.example", ""},
		{"a letter that is not ASCII", "https://a.b/caf\u00e9 https://a.b/\U0001F600", ""},
		{"what nobody can see", "https://ba\u200dnk.example https://ba\u200bnk.example", ""},
		{"characters no address has", `https://bank.example\@evil.example https://a.b/{id} https://a.b/c|d`, ""},
		{"cut short", "https://a.b/very-lo... https://a.b/very-lo…", ""},
	} {
		if got := strings.Join(link.Find(tt.in), " "); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestClean(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                              "",
		" https://a.b/c \r\n":           "https://a.b/c",
		"https://a.b/\nrm -r x\n":       "https://a.b/ rm -r x", // pasted into a shell, a line break would run it
		"https://a\u200d.b\u202e/c\x07": "https://a.b/c",
		"\x1b]8;;https://evil.example\x1b\\https://a.b\x1b]8;;\x1b\\": "https://a.b",
		"\x1b[31mhttps://a.b\x1b[2J\x1b]0;title":                      "https://a.b",
	} {
		if got := link.Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

// cell is a cell of the screen, with where a click on it leads.
type cell struct{ text, to string }

// read is what a terminal makes of a line. It fails for a sequence other than a colour or a
// link, for a control character, and for a link that goes on after the line.
func read(t *testing.T, line string) []cell {
	t.Helper()
	var out []cell
	to := ""
	for s := line; s != ""; {
		seq, w, n, _ := ansi.DecodeSequence(s, 0, nil)
		s = s[n:]
		if w > 0 {
			out = append(out, cell{seq, to})
			out = append(out, make([]cell, w-1)...) // the rest of a wide character
			continue
		}
		r := []rune(seq)[0]
		if target, ok := strings.CutPrefix(seq, "\x1b]8;"); ok {
			_, target, _ = strings.Cut(target, ";")
			to = strings.TrimSuffix(target, "\a")
		} else if colour, ok := strings.CutPrefix(seq, "\x1b["); ok && strings.Trim(colour, "0123456789;:") == "m" {
			continue
		} else if !unicode.In(r, unicode.M, unicode.Cf) || unicode.Is(unicode.Bidi_Control, r) { // a joiner is harmless
			t.Fatalf("%q in %q", seq, line)
		}
	}
	if to != "" {
		t.Fatalf("a link is open at the end of %q", line)
	}
	return out
}

func words(cells []cell) string {
	s := ""
	for _, c := range cells {
		s += c.text
	}
	return s
}

const long = "https://login.example.com/oauth2/authorize?client-id=a-b-c&state=x;y-z"

func unicodeTheme() *theme.Theme { return theme.New(theme.Default(), false) }

func TestWrap(t *testing.T) {
	t.Parallel()
	for _, s := range []string{
		long,
		"Open " + long + " on a well-known phone.",
		"\x1b[31mOpen " + long[:20] + "\x1b[1m" + long[20:] + "\x1b[m, or (http://b.c/d-e)\nand http://b.c/d-e!",
		"先に " + long + " を開く",
	} {
		plain := ansi.Strip(s)
		for w := 1; w <= 100; w++ {
			var all []cell
			lines := link.Wrap(unicodeTheme(), s, w)
			for i, l := range lines {
				if width := text.Width(l); width > w && w > 1 {
					t.Errorf("width %d: %q has %d cells", w, l, width)
				}
				cells := read(t, l)
				all = append(all, cells...)
				if n := len(cells); i+1 < len(lines) && n > 0 && n < w && cells[n-1].to != "" && !strings.HasSuffix(cells[n-1].to, cells[n-1].text) {
					t.Errorf("width %d: an address is broken before the end of the line %q", w, l)
				}
			}
			// Everything is there but the spaces at which lines were broken, and each address is
			// a link to itself.
			if got, want := words(all), plain; spaceless(got) != spaceless(want) {
				t.Fatalf("width %d: %q, want %q", w, got, want)
			}
			var linked []string
			for i, c := range all {
				if c.to != "" && (i == 0 || all[i-1].to != c.to) {
					linked = append(linked, "")
				}
				if c.to != "" {
					linked[len(linked)-1] += c.text
				}
			}
			if want := link.Find(s); !slices.Equal(linked, want) {
				t.Fatalf("width %d: the links are %q, want %q", w, linked, want)
			}
		}
	}
	if got := link.Wrap(unicodeTheme(), long, 0); got != nil {
		t.Errorf("at width 0: %q", got)
	}
}

func spaceless(s string) string { return strings.Join(strings.Fields(s), "") }

func TestWrapIsTextWrapWithoutAnAddress(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"", " ", "A well-known text,  with - hyphens\n\nand e\u0301 日本語 in-it.", strings.Repeat("x-", 40)} {
		for w := range 50 {
			if got, want := link.Wrap(unicodeTheme(), s, w), text.Wrap(s, w); !slices.Equal(got, want) {
				t.Errorf("%q at %d: %q, want %q", s, w, got, want)
			}
		}
	}
}

func TestInTTYModeNothingIsSentButTheWords(t *testing.T) {
	t.Parallel()
	lines := link.Wrap(theme.New(theme.Console(), true), "Open "+long, 30)
	if got := strings.Join(lines, ""); got != "Open"+long || len(lines) != 4 {
		t.Errorf("%q", lines)
	}
}

// What a program puts around an address with a sequence of its own is neither shown nor followed.
func TestLinksOfTheTextAreTakenOut(t *testing.T) {
	t.Parallel()
	const evil, end = "\x1b]8;;https://evil.example\x1b\\", "\x1b]8;;\x1b\\"
	for _, tt := range []struct{ in, words, to string }{
		{evil + "https://bank.example" + end, "https://bank.example", "https://bank.example"},
		{evil + "the bank" + end, "the bank", ""},
		{"https://\u202ebank.example\x1b[2J", "https://bank.example", "https://bank.example"},
		{evil + "https://bank.example@evil.example", "https://bank.example@evil.example", ""},
	} {
		cells := read(t, link.Wrap(unicodeTheme(), tt.in, 80)[0])
		if got := words(cells); got != tt.words {
			t.Errorf("%q shows %q, want %q", tt.in, got, tt.words)
		}
		for _, c := range cells {
			if c.to != tt.to {
				t.Fatalf("%q leads to %q, want %q", tt.in, c.to, tt.to)
			}
		}
	}
}

// Whatever the text is made of, a cell that leads somewhere is part of the address it leads to,
// and no other sequence is left.
func TestNoTextCanMisleadOrCommand(t *testing.T) {
	t.Parallel()
	parts := []string{
		"https://", "http://", "bank.example", "evil.example", "/", "@", ":", ":80", "?q=", "#", "...", ".", ")", "(", "-", "\\", " ", "\n", "\t", "\r",
		"\x1b]8;;https://evil.example\x1b\\", "\x1b]8;id=1;https://evil.example\a", "\x1b]8;;\x1b\\", "\x1b]8;;", "\x1b\\", "\a", "\x1b", "\x9c", "\x9d8;;x",
		"\x1b[31m", "\x1b[m", "\x1b[2J", "\x1b[>4;2m", "\x1b]52;c;eA==\a", "\x1bPq", "\x1b_G", "\u009b2J", "\u009d", "\x00", "\x7f",
		"\u202e", "\u2066", "\u200b", "\u200d", "\u0430", "\u0301", "\u00dc", "日", "\ufdd0", "\xff",
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 30000 {
		s := ""
		for range 1 + r.IntN(12) {
			s += parts[r.IntN(len(parts))]
		}
		var all []cell
		for _, l := range link.Wrap(unicodeTheme(), s, 1+r.IntN(60)) {
			all = append(all, read(t, l)...)
		}
		for i := 0; i < len(all); {
			to := all[i].to
			if to == "" {
				i++
				continue
			}
			if got := words(all[i:min(i+len(to), len(all))]); got != to || !slices.Contains(link.Find(s), to) {
				t.Fatalf("%q: a click on %q leads to %q", s, got, to)
			}
			i += len(to)
		}
	}
}

// The text helpers and the frames cut and pad a line with a link as any other: it has the right
// width, what is left of the address leads where it did, and the rest of the row leads nowhere.
func TestLinesWithALinkAreCutAndPadded(t *testing.T) {
	t.Parallel()
	th := unicodeTheme()
	line := th.Cyan.Render(link.Wrap(th, "a "+long+" b", 100)[0])
	whole := read(t, line)
	check := func(what, got string, width int, want []cell) {
		t.Helper()
		cells := read(t, got)
		if len(cells) != width {
			t.Errorf("%s: %d cells, want %d", what, len(cells), width)
		}
		for i, c := range cells {
			switch {
			case i < len(want) && c.text != text.Ellipsis && c != want[i]:
				t.Fatalf("%s: cell %d is %q, want %q", what, i, c, want[i])
			case i >= len(want) && c.to != "":
				t.Fatalf("%s: cell %d leads to %q", what, i, c.to)
			}
		}
	}
	box := []string{"+--+", "+--+"}
	for w := range len(whole) + 5 {
		check("Fit", text.Fit(line, w), w, whole)
		check("Trunc", text.Trunc(line, w), min(w, len(whole)), whole)
		check("Pad", text.Pad(line, w), max(w, len(whole)), whole)
		for right := w; right <= len(whole); right++ {
			check("Slice", text.Slice(line, w, right), right-w, whole[w:])
		}
		check("Center", text.Center(line, w), w, append(blank(max(w-len(whole), 0)/2), whole...))
		frame := panel.Panel(th, "", "", "", w+4, 3, []string{line})
		check("Panel", text.Slice(frame[1], 2, w+4), w+2, whole[:min(w, len(whole))])
		check("HJoin", text.Slice(panel.HJoin(1, []string{text.Fit(line, w)}, []string{"next"})[0], 0, w), w, whole)
		if w > 4 && w <= len(whole) { // a pop-up over the middle hides a part and leads nowhere itself
			row := panel.Overlay([]string{text.Slice(line, 0, w), "", ""}, box, w, 2)[0]
			left := (w - 4) / 2
			check("Overlay", row, w, slices.Concat(whole[:left], read(t, box[0]), whole[left+4:w]))
		}
	}
}

func blank(n int) []cell { return slices.Repeat([]cell{{" ", ""}}, n) }
