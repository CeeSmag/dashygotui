package modal_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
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
			{press: "up", last: 48}, {press: "pgup", last: 43}, {lines: 90, last: 43}, {press: "down", last: 44},
			{press: "end", last: 89}, {lines: 95, last: 94}}},
		{"scrolling down to the end follows too", []step{{press: "up", last: 48}, {press: "down", last: 49}, {lines: 70, last: 69}}},
		{"home holds the start", []step{{press: "home", last: 9}, {lines: 90, last: 9}}},
		{"follows a text that becomes shorter", []step{{press: "end", last: 49}, {lines: 30, last: 29}, {lines: 35, last: 34}, {press: "up", last: 33}}},
		{"holds while a shorter text still has the place", []step{{press: "pgup", last: 44}, {lines: 47, last: 44}, {lines: 90, last: 44}}},
		{"follows a text that starts again", []step{
			{press: "pgup", last: 44}, {reset: true, lines: 3, last: 2}, {lines: 30, last: 29}, {lines: 100, last: 99}}},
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
	d.RequireContains("14 more")
	d.Press("end")
	d.RequireContains("0 more")
	n = 60
	d.Tick()
	d.RequireContains("10 more")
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
