package modal_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/internal/qr"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
)

type shortcut = dashygotui.Shortcut[state]

// border is the bottom border of the pop-up on screen.
func border(t *testing.T, d *dashtest.Driver) string {
	t.Helper()
	lines := d.Lines()
	slices.Reverse(lines)
	for _, l := range lines[1:] { // the last is the footer
		if strings.Contains(l, "─┘ ") {
			return l
		}
	}
	t.Fatalf("no border with a label:\n%s", d.Screen())
	return ""
}

func TestANoticesKeysComeAndGo(t *testing.T) {
	running := true
	var got []string
	d := open(t, &modal.Notice[state]{Title: "Work", Lines: []string{"text"}, Keys: func(*ctx) []shortcut {
		if running {
			return []shortcut{{Key: "s", Label: "Stop", Do: func(*ctx) { got = append(got, "stop"); running = false }}}
		}
		return []shortcut{
			{Key: "r", Label: "Again", Run: func(*ctx) tea.Cmd { got = append(got, "again"); return nil }},
			{Key: "ctrl+y", Display: "^Y", Label: "Copy", Do: func(*ctx) { got = append(got, "copy") }},
			{Key: "z", Do: func(*ctx) { got = append(got, "unnamed") }},
		}
	}})
	d.RequireContains("[s] Stop [Esc] Close")
	d.Press("r") // not a key of it yet
	d.Press("S") // capitals count, as in every pop-up
	d.RequireContains("Work", "[r] Again [^Y] Copy [Esc] Close")
	d.Press("s", "r", "ctrl+y", "z") // s is a key no more
	if s := strings.Join(got, ","); s != "stop,again,copy,unnamed" {
		t.Errorf("ran %q", s)
	}
	d.RequireContains("Work") // none of them closed it
}

// A key the dashboard needs for the pop-up itself cannot be one of the notice's own,
// and is not named as if it were.
func TestKeysANoticeCannotHave(t *testing.T) {
	for _, tt := range []struct {
		name    string
		keys    dashygotui.KeyMap
		taken   []string
		free    []string
		capital string // which of K and W runs a key
	}{
		{name: "default", taken: []string{"esc", "up", "k", "down", "j", "pgup", "pgdown", "home", "end", "ctrl+q", "ctrl+c"},
			free: []string{"w", "b", "q", "enter", "space", "left", "5"}, capital: "w"},
		{name: "rebound", keys: dashygotui.KeyMap{Up: bind("w"), Force: bind("f1"), Back: bind("x")},
			taken: []string{"esc", "w", "f1"}, free: []string{"up", "k", "ctrl+c", "x", "b"}, capital: "k"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var ran []string
			var keys []shortcut
			for _, name := range slices.Concat(tt.taken, tt.free) {
				keys = append(keys, shortcut{Key: name, Display: name, Label: "own", Do: func(*ctx) { ran = append(ran, name) }})
			}
			d := openWith(t, tt.keys, &modal.Notice[state]{Title: "Popup", Width: 120, Lines: slices.Repeat([]string{"line"}, 99),
				Keys: func(*ctx) []shortcut { return keys }})
			line := border(t, d)
			for _, name := range tt.taken {
				if strings.Contains(line, "["+name+"] own") {
					t.Errorf("the border offers %s: %s", name, line)
				}
			}
			d.Press(tt.free...)
			if !slices.Equal(ran, tt.free) {
				t.Errorf("ran %q, want %q", ran, tt.free)
			}
			d.RequireContains("Popup")
			ran = nil
			for _, name := range tt.taken {
				if name != "f1" && !strings.HasPrefix(name, "ctrl+") && name != "esc" { // those leave
					d.Press(name)
				}
			}
			d.Press("K", "W") // a capital is the same key, so only one of them is free
			if !slices.Equal(ran, []string{tt.capital}) {
				t.Errorf("ran %q, want %q", ran, tt.capital)
			}
			d.Press("esc")
			d.RequireAbsent("Popup")
		})
	}
	t.Run("twice", func(t *testing.T) {
		d := open(t, &modal.Notice[state]{Title: "Popup", Keys: func(*ctx) []shortcut {
			return []shortcut{{Key: "a", Label: "First", Do: func(c *ctx) { c.Flash("It was the first.") }}, {Key: "a", Label: "Second", Do: func(*ctx) {}}}
		}})
		d.RequireAbsent("Second")
		d.Press("a")
		d.RequireContains("It was the first.")
	})
}

// openLive opens a live notice over another pop-up, with a view "log" to go to.
func openLive(t *testing.T, onClose func(*ctx) tea.Cmd, keys ...shortcut) *dashtest.Driver {
	t.Helper()
	cfg := harness(nil)
	collect.From(cfg).Add(
		dashygotui.View[state]{ID: "log", Title: "The Log", Body: func(*ctx, dashygotui.Size) []string { return nil }},
		shortcut{Key: "x", Do: func(c *ctx) {
			c.OpenModal(&modal.Notice[state]{Title: "Beneath"})
			c.PushModal(&modal.Notice[state]{Title: "Live", OnClose: onClose, Keys: func(*ctx) []shortcut { return keys }})
		}})
	d := dashtest.New(t, cfg, 120, 40)
	d.Press("x")
	d.RequireContains("Live", "[Esc] Back")
	return d
}

func TestWhatANoticesKeyDoes(t *testing.T) {
	closed := 0
	d := openLive(t, func(c *ctx) tea.Cmd { closed++; c.Flash("Closed."); return nil },
		shortcut{Key: "m", Label: "More", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Notice[state]{Title: "Larger"} }},
		shortcut{Key: "l", Label: "Log", Opens: "log"},
		shortcut{Key: "n", Label: "Nowhere", Opens: "nowhere"},
		shortcut{Key: "a", Label: "Ask", Ask: func(*ctx) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Sure?"} },
			Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Notice[state]{Title: "Larger"} }})
	d.Press("m")
	d.RequireContains("Larger")
	d.Press("esc")
	d.RequireContains("Live")
	d.Press("a", "esc")
	d.RequireContains("Live")
	d.Press("a", "enter")
	d.RequireContains("Larger")
	d.Press("esc")
	d.RequireContains("Live")
	if closed != 0 {
		t.Fatal("OnClose ran while the notice was open")
	}
	d.Press("l")
	d.RequireContains("The Log", "Closed.")
	d.RequireAbsent("Live", "Beneath")
	if closed != 1 {
		t.Errorf("OnClose ran %d times, want once", closed)
	}
	d.Press("esc", "x", "n")
	d.RequireContains(`no view "nowhere"`)
}

func TestOnCloseComesAfterClosing(t *testing.T) {
	depth := -1
	d := openLive(t, func(c *ctx) tea.Cmd { depth = c.ModalDepth(); return nil })
	d.Press("esc")
	d.RequireContains("Beneath")
	if depth != 1 {
		t.Errorf("%d pop-ups were open in OnClose, want the one beneath", depth)
	}
}

// However narrow the terminal and whatever the symbols, the border names every key.
func TestTheBorderNamesTheKeys(t *testing.T) {
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		for _, lines := range []int{1, 90} {
			cfg := harness(&modal.Notice[state]{Title: "Login", Width: 90, Lines: slices.Repeat([]string{"line"}, lines), Keys: func(*ctx) []shortcut {
				return []shortcut{{Key: "r", Label: "New link"}, {Key: "o", Label: "Open in browser", Tone: dashygotui.ToneInfo}}
			}})
			cfg.Glyphs = glyphs
			d := dashtest.New(t, cfg, 120, 24)
			d.Press("o")
			for cols := 40; cols <= 120; cols += 1 + cols/60 { // every width up to 60
				d.Resize(cols, 24)
				line := border(t, d)
				for _, want := range []string{"[r]", "[o]", "[Esc]"} {
					if !strings.Contains(line, want) {
						t.Fatalf("%s, %d wide: no %s: %s", glyphs, cols, want, line)
					}
				}
				if text.Width(line) != cols {
					t.Fatalf("%s, %d wide: the border's row is %d wide", glyphs, cols, text.Width(line))
				}
				if glyphs == dashygotui.GlyphsTTY && strings.ContainsFunc(line, func(r rune) bool { return r > '~' && !strings.ContainsRune("─│┌┐└┘", r) }) {
					t.Fatalf("%d wide: not for a console: %s", cols, line)
				}
			}
			d.Resize(120, 24)
			want := "[r] New link [o] Open in browser "
			if lines > 1 {
				want += map[dashygotui.GlyphMode]string{dashygotui.GlyphsUnicode: "[↑↓] Scroll ", dashygotui.GlyphsTTY: "[Up/Dn] Scroll "}[glyphs]
			}
			d.RequireContains(want + "[Esc] Close")
			d.Resize(40, 24)
			d.RequireContains("[r] New link [o] [Esc]") // the words go before the keys
		}
	}
}

func TestTail(t *testing.T) {
	const height = 10 // lines the notice shows on this terminal
	type step struct {
		press string
		lines int  // how many there are now, when not 0
		last  int  // the last line shown then
		reset bool // the text starts again before that
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{"starts at the end and stays there", []step{{last: 49}, {lines: 60, last: 59}, {lines: 200, last: 199}}},
		{"scrolled up it holds, and End follows again", []step{
			{press: "up", last: 48}, {press: "pgup", last: 39}, {lines: 90, last: 39}, {press: "down", last: 40},
			{press: "end", last: 89}, {lines: 95, last: 94}}},
		{"scrolling down to the end follows too", []step{{press: "up", last: 48}, {press: "down", last: 49}, {lines: 70, last: 69}}},
		{"home holds the start", []step{{press: "home", last: 9}, {lines: 90, last: 9}}},
		{"follows a text that becomes shorter", []step{{press: "end", last: 49}, {lines: 30, last: 29}, {lines: 35, last: 34}, {press: "up", last: 33}}},
		{"holds while a shorter text still has the place", []step{{press: "pgup", last: 40}, {lines: 47, last: 40}, {lines: 90, last: 40}, {press: "pgdown", last: 49}}},
		{"follows a text that starts again", []step{
			{press: "pgup", last: 40}, {reset: true, lines: 3, last: 2}, {lines: 30, last: 29}, {lines: 100, last: 99}}},
		{"follows a text that starts again, from the start", []step{{press: "home", last: 9}, {reset: true, lines: 3, last: 2}, {lines: 30, last: 29}}},
		{"follows what did not need scrolling", []step{{reset: true, lines: 5, last: 4}, {press: "up", last: 4}, {lines: 40, last: 39}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := 50
			cfg := harness(&modal.Notice[state]{Tail: true, Content: func(*ctx, int) (string, string, []string) {
				lines := make([]string, n)
				for i := range lines {
					lines[i] = fmt.Sprintf("line-%03d", i)
				}
				return "Live", "", lines
			}})
			d := dashtest.New(t, cfg, 120, height+4)
			d.Press("o")
			for i, s := range tt.steps {
				if s.reset {
					n = 0
					d.Tick()
				}
				if s.lines > 0 {
					n = s.lines
					d.Tick()
				}
				if s.press != "" {
					d.Press(s.press)
				}
				if want := fmt.Sprintf("line-%03d", s.last); !d.Contains(want) || d.Contains(fmt.Sprintf("line-%03d", s.last+1)) {
					t.Fatalf("step %d: want %s to be the last line shown:\n%s", i, want, d.Screen())
				}
			}
		})
	}
}

// Output that keeps only its newest lines moves up. Who has scrolled back to read goes on
// reading, until what they read is gone.
func TestTailHoldsItsPlaceWhileLinesGo(t *testing.T) {
	const height, keeps = 10, 50
	for _, heading := range []int{0, 2} { // lines that stay at the top
		for _, below := range []string{"", "Working."} { // and one at the end
			t.Run(fmt.Sprintf("%d above, %q below", heading, below), func(t *testing.T) {
				n := 100 // lines written so far
				d := dashtest.New(t, harness(&modal.Notice[state]{Tail: true, Content: func(*ctx, int) (string, string, []string) {
					lines := []string{"About", ""}[:heading]
					for i := n - keeps; i < n; i++ {
						lines = append(lines, fmt.Sprintf("line-%03d", i))
						if i%3 == 0 {
							lines = append(lines, "", "ok") // as others
						}
					}
					if below != "" {
						lines = append(lines, "", below)
					}
					return "Live", "", lines
				}}), 120, height+4)
				d.Press("o", "pgup", "pgup", "up")
				first := func() string {
					for _, l := range d.Lines() {
						if i := strings.Index(l, "line-"); i >= 0 {
							return l[i : i+8]
						}
					}
					return ""
				}
				at := first()
				for n < 120 {
					n += 1 + n%4
					d.Tick()
					if got := first(); got != at {
						t.Fatalf("after %d lines the first is %q, want %q still:\n%s", n, got, at, d.Screen())
					}
				}
				d.Press("down", "down", "down")
				at = first()
				d.Tick()
				if first() != at {
					t.Errorf("scrolled on, the first is %q, want %q", first(), at)
				}
				n += 40
				d.Tick() // gone
				d.Press("end")
				d.RequireContains(fmt.Sprintf("line-%03d", n-1))
				n += 7
				d.Tick()
				d.RequireContains(fmt.Sprintf("line-%03d", n-1)) // followed again
			})
		}
	}
}

// Without Tail a notice starts at the top, and stays where it is.
func TestANoticeThatDoesNotTail(t *testing.T) {
	n := 50
	d := open(t, &modal.Notice[state]{Content: func(*ctx, int) (string, string, []string) {
		return "Popup", "", slices.Repeat([]string{"line"}, n)
	}})
	d.RequireContains("┘ rows 1-36 of 50 └")
	d.Press("end")
	d.RequireContains("┘ rows 15-50 of 50 └")
	n = 60
	d.Tick()
	d.RequireContains("┘ rows 15-50 of 60 └")
}

// What a live pop-up shows while its save runs, or after it failed, fits every size too.
func TestLivePopUpsAtEverySize(t *testing.T) {
	for name, mod := range map[string]func() dashygotui.Modal[state]{
		"notice": func() dashygotui.Modal[state] {
			return &modal.Notice[state]{Title: "Popup", Tail: true, Lines: slices.Repeat([]string{"line"}, 80), OnClose: func(*ctx) tea.Cmd { return nil },
				Keys: func(*ctx) []shortcut {
					return slices.Repeat([]shortcut{{Key: "a", Label: strings.Repeat("long ", 9)}}, 4)
				}}
		},
		"edit": func() dashygotui.Modal[state] {
			return &modal.Edit[state]{Title: "Popup", Initial: "x", Repeat: true, Save: func(context.Context, string) (string, error) { return "", nil }}
		},
		"choice": func() dashygotui.Modal[state] {
			return &modal.Choice[state]{Title: "Popup", Items: make([]modal.Item, 30),
				Save: func(context.Context, int) (string, error) { return "", fmt.Errorf("%s", strings.Repeat("why ", 60)) }}
		},
	} {
		d := open(t, mod())
		d.Press("enter")
		for _, sz := range [][2]int{{1, 1}, {39, 9}, {40, 10}, {41, 11}, {80, 24}, {200, 60}} {
			d.Resize(sz[0], sz[1])
			lines := d.Lines()
			if len(lines) != sz[1] {
				t.Fatalf("%s: %d rows, want %d", name, len(lines), sz[1])
			}
			for i, l := range lines {
				if text.Width(l) != sz[0] {
					t.Errorf("%s at %dx%d: row %d is %d wide", name, sz[0], sz[1], i, text.Width(l))
				}
			}
		}
	}
}

const (
	address = "https://anna.local:8443"
	instead = "In a larger window there is a code here, for the camera of a phone."
)

// openLink opens a notice, on a terminal with these glyphs. copied is what was last put on the
// clipboard.
func openLink(t *testing.T, glyphs dashygotui.GlyphMode, n *modal.Notice[state]) (d *dashtest.Driver, copied *string) {
	t.Helper()
	cfg := harness(n)
	cfg.Glyphs, copied = glyphs, new(string)
	cfg.Map.Hooks = append(cfg.Map.Hooks, dashygotui.Hook[state]{Msg: func(_ *ctx, msg tea.Msg) tea.Cmd {
		if strings.Contains(fmt.Sprintf("%T", msg), "lipboard") {
			*copied = fmt.Sprint(msg)
		}
		return nil
	}})
	d = dashtest.New(t, cfg, 120, 40)
	d.Press("o")
	return d, copied
}

// links is each address that a raw screen has a link to, with all the words that lead there.
func links(raw string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(raw, "\x1b]8;")[1:] {
		link, words, _ := strings.Cut(part, "\a")
		if _, to, _ := strings.Cut(link, ";"); to != "" {
			out[to] += dashtest.Plain(words)
		}
	}
	return out
}

// coded reports whether the code for to is on a screen. A part of one is a mistake.
func coded(t *testing.T, screen, to string, tty bool) bool {
	t.Helper()
	lines := qr.Lines(to, tty)
	for _, l := range lines {
		if some := strings.Contains(screen, "███"); some != strings.Contains(screen, dashtest.Plain(l)) {
			t.Fatalf("a part of a code, or that of another address:\n%s", screen)
		}
	}
	return len(lines) > 0 && strings.Contains(screen, "███")
}

func TestALinkComesChangesAndGoes(t *testing.T) {
	to := ""
	d, copied := openLink(t, dashygotui.GlyphsUnicode, &modal.Notice[state]{Title: "Log In", Lines: []string{"Open this:"}, Link: func(*ctx) string { return to }})
	d.Press("y", "enter", "space") // nothing to copy, and it is a live pop-up already
	d.RequireContains("Open this:", "┘ [Esc] Close └")
	if *copied != "" || d.Contains("███") {
		t.Errorf("copied %q, or drew a code, of no address", *copied)
	}
	long := "https://login.example.com/a?state=" + strings.Repeat("x-y", 60)
	for _, now := range []string{address, " " + long + "\r\n", "https://a.b/c"} { // as a program prints it
		to = now
		d.Tick()
		d.RequireContains("[y] Copy the link [Esc] Close")
		d.RequireAbsent(instead)
		clean := strings.TrimSpace(now)
		if got := links(d.Raw()); len(got) != 1 || got[clean] != clean || !coded(t, d.Screen(), clean, false) {
			t.Errorf("%q: the links are %q, and there is no code", clean, got)
		}
		if d.Press("y"); *copied != clean {
			t.Errorf("copied %q, want %q", *copied, clean)
		}
		d.RequireContains("Open this:", "Copied, if your terminal allows it.")
	}
	for _, now := range []string{ // nothing to open: words. One that would lead to a part of itself is none, either
		"not known yet", "https://bank.example@evil.example", "https://a.example/my file.pdf", "https://a.example/Acme_Inc.", "https://a.example/?t=abc)",
	} {
		to = now
		d.Tick()
		d.RequireContains(now, "[y] Copy the link")
		d.RequireAbsent(instead)
		if len(links(d.Raw())) > 0 || d.Contains("███") {
			t.Errorf("%q is a link, or has a code", now)
		}
		if d.Press("y"); *copied != now {
			t.Errorf("copied %q, want %q", *copied, now)
		}
	}
	to = ""
	d.Tick()
	d.RequireContains("Open this:", "┘ [Esc] Close └")
	d.RequireAbsent("evil")
}

// An address in the text can be clicked too, and nothing else comes with it. What Content returns
// is drawn as it is.
func TestAnAddressInTheTextOfANotice(t *testing.T) {
	n := &modal.Notice[state]{Lines: []string{"See \x1b[31m" + address + "\x1b[m.\x1b]0;evil\a", "Or not."}}
	d := open(t, n)
	d.RequireContains("See "+address+".", "Or not.", "[Enter] OK") // it is no live pop-up for that
	if got := links(d.Raw()); len(got) != 1 || got[address] != address || strings.Contains(d.Raw(), "evil") {
		t.Errorf("the links are %q:\n%q", got, d.Raw())
	}
	n.Content = func(*ctx, int) (string, string, []string) { return "", "", []string{"See " + address} }
	d.Tick()
	d.RequireContains("See " + address)
	if len(links(d.Raw())) > 0 {
		t.Error("what Content returned was changed")
	}
}

// The same in the text of every other pop-up. On the Linux console there is nothing to click on.
func TestAnAddressInTheTextOfAPopUp(t *testing.T) {
	text := "See \x1b[31m" + address + "\x1b[m.\x1b]0;evil\a"
	for name, mod := range map[string]dashygotui.Modal[state]{
		"Confirm": &modal.Confirm[state]{Lines: []string{"Sure?", text}},
		"Typed":   &modal.Typed[state]{Lines: []string{"Sure?", text}, Word: "YES"},
		"Edit":    &modal.Edit[state]{Help: text},
		"Choice":  &modal.Choice[state]{Help: text, Items: entries(3)},
		"Slider":  &modal.Slider[state]{Help: text, Max: 3},
	} {
		for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
			cfg := harness(mod)
			cfg.Glyphs = glyphs
			d := dashtest.New(t, cfg, 80, 24)
			d.Press("o")
			d.RequireContains("See " + address + ".")
			want := map[string]string{address: address}
			if glyphs == dashygotui.GlyphsTTY {
				want = map[string]string{}
			}
			if got := links(d.Raw()); !maps.Equal(got, want) || strings.Contains(d.Raw(), "evil") {
				t.Errorf("%s, glyphs %v: the links are %q, want %q:\n%q", name, glyphs, got, want, d.Raw())
			}
		}
	}
}

// The application's y stays its own, and the border does not promise another one.
func TestALinkBesideAKeyOfTheApplicationsOwn(t *testing.T) {
	ran := 0
	own := []shortcut{{Key: "y", Label: "Yes", Do: func(*ctx) { ran++ }}, {Key: "n", Label: "No", Do: func(*ctx) {}}}
	d, copied := openLink(t, dashygotui.GlyphsUnicode, &modal.Notice[state]{Keys: func(*ctx) []shortcut { return own[:1] }, Link: func(*ctx) string { return address }})
	d.RequireContains("┘ [y] Yes [Esc] Close └")
	if d.Press("y"); ran != 1 || *copied != "" || own[1].Label != "No" {
		t.Errorf("ran %d times, copied %q, the application's keys are %v", ran, *copied, own)
	}
}

// Whatever the size, the address and all of the text can be read. Where there is little room the
// code goes first, whole, then the sentence in its place, and then the text scrolls above the
// address, which scrolls only when it is itself too long.
func TestALinkAtEverySize(t *testing.T) {
	onlyWords := func(r rune) rune { // without what is beside them on the screen
		if r <= ' ' || r > '~' || r == '#' {
			return -1
		}
		return r
	}
	longer := address + "/a/0123456789abcdef-0123456789abcdef"
	d, _ := openLink(t, dashygotui.GlyphsTTY, &modal.Notice[state]{Link: func(*ctx) string { return longer }})
	d.RequireContains("│ " + text.Pad(longer, 64) + " │") // the box is wider than its Width only for a code
	seen := map[string]int{}
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		tty := glyphs == dashygotui.GlyphsTTY
		for i, to := range []string{address, longer, longer + strings.Repeat("0123456789", 9), longer + strings.Repeat("0123456789", 20)} {
			if tty && i > 1 {
				continue
			}
			for _, lines := range []int{0, 1, 7, 60} {
				n := &modal.Notice[state]{Tail: lines == 7, Link: func(*ctx) string { return to }}
				for l := range lines {
					n.Lines = append(n.Lines, fmt.Sprintf("line-%d.", l))
				}
				d, _ := openLink(t, glyphs, n)
				for _, size := range [][2]int{{40, 10}, {50, 60}, {80, 21}, {80, 24}, {100, 60}} {
					d.Resize(size[0], size[1])
					d.Press("home")
					raw := d.Raw()
					screen := dashtest.Plain(raw)
					what := fmt.Sprintf("%s at %v, %d lines, address %d:\n%s", glyphs, size, lines, i, screen)
					code, sentence := coded(t, screen, to, tty), strings.Contains(screen, "In a larger")
					whole, all := strings.Contains(strings.Map(onlyWords, screen), to), strings.Count(screen, "line-") == lines
					seen[fmt.Sprintf("code %v, sentence %v, all %v", code, sentence, all)]++
					switch {
					case !whole && i < 2:
						t.Fatalf("the address is not whole: %s", what)
					case lines > 0 && !strings.Contains(screen, "line-0."):
						t.Fatalf("the text cannot be read: %s", what)
					case !code && i < 2 && lines < 60 && size[0] == 100:
						t.Fatalf("there is room for a code: %s", what)
					case (code || sentence) && (!whole || !all) || code && sentence:
						t.Fatalf("the code, or the sentence, takes the room of the rest: %s", what)
					case !tty && whole && links(raw)[to] != to, tty && strings.Contains(raw, "\x1b]"):
						t.Fatalf("not the link that it should have: %s", what)
					}
					d.Press("end")
					end := d.Screen()
					if i < 2 && lines > 0 && !strings.Contains(end, fmt.Sprintf("line-%d.", lines-1)) || !strings.Contains(strings.Map(onlyWords, end), to[max(len(to)-60, 0):]) {
						t.Fatalf("the end cannot be read: %s", end)
					}
					for y, l := range strings.Split(end, "\n") {
						if text.Width(l) != size[0] {
							t.Fatalf("row %d is %d wide: %s", y, text.Width(l), what)
						}
					}
				}
			}
		}
	}
	if len(seen) != 4 { // the code; the sentence; neither, with all of the text and with a part of it
		t.Errorf("seen: %v", seen)
	}
}

// The address holds still while the text above it grows: a user is about to click on it.
func TestALinkBelowATextThatGrows(t *testing.T) {
	n := &modal.Notice[state]{Tail: true, Lines: []string{"line-0."}, Link: func(*ctx) string { return address }}
	d, _ := openLink(t, dashygotui.GlyphsUnicode, n)
	d.Resize(80, 24)
	if !coded(t, d.Screen(), address, false) {
		t.Fatalf("no code:\n%s", d.Screen())
	}
	var at []int
	for l := 1; l < 60; l++ {
		n.Lines = append(n.Lines, fmt.Sprintf("line-%d.", l))
		d.Tick()
		d.RequireContains(address, fmt.Sprintf("line-%d.", l))
		at = append(at, slices.IndexFunc(d.Lines(), func(l string) bool { return strings.Contains(l, address) }))
	}
	if at = slices.Compact(at); len(at) > 6 { // it moves when the code goes, and when the box gets higher
		t.Errorf("the address was in the rows %d", at)
	}
	if line := d.Lines()[at[len(at)-1]]; strings.Contains(line, "■") {
		t.Errorf("the scroll bar is beside the address, which does not scroll: %s", line)
	}
	d.Press("pgup")
	d.RequireContains("line-42.", address, "26-43 of 60")
	d.RequireAbsent("line-43.")
}
