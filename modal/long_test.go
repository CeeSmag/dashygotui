package modal_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
)

// The pop-ups with a text that can be longer than the terminal is high: a Confirm, a Typed
// and an Edit.

// many is a text of n lines, each of which can be told from the others.
func many(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("line %02d.", i+1)
	}
	return out
}

// seen is the numbers of the lines of [many] that are on screen: from first to last.
func seen(t *testing.T, screen string) (first, last int) {
	t.Helper()
	for row := range strings.Lines(screen) {
		_, after, ok := strings.Cut(row, "│ line ")
		if !ok {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(after, "%d.", &n); err != nil {
			t.Fatalf("reading %q: %v", row, err)
		}
		if first == 0 {
			first = n
		} else if n != last+1 {
			t.Fatalf("line %d comes after line %d:\n%s", n, last, screen)
		}
		last = n
	}
	if first == 0 {
		t.Fatalf("no line of the text is on screen:\n%s", screen)
	}
	return first, last
}

// long makes a pop-up of each of the three kinds with a text of n lines. yes is what
// accepting it does, or nil when it is to be a question.
func long(n int, yes func(*ctx) tea.Cmd) map[string]func() dashygotui.Modal[state] {
	submit := func(c *ctx, _ string) tea.Cmd { return yes(c) }
	if yes == nil {
		submit = nil
	}
	return map[string]func() dashygotui.Modal[state]{
		"confirm": func() dashygotui.Modal[state] {
			return &modal.Confirm[state]{Title: "Popup", Lines: many(n), Accept: "Do it", OnAccept: yes}
		},
		"typed": func() dashygotui.Modal[state] {
			return &modal.Typed[state]{Title: "Popup", Lines: many(n), Word: "RESET", Prompt: "Type RESET", OnConfirm: yes}
		},
		"edit": func() dashygotui.Modal[state] {
			return &modal.Edit[state]{Title: "Popup", Help: strings.Join(many(n), "\n"), Submit: submit}
		},
	}
}

// setting is where and how a pop-up is shown.
type setting struct {
	keys       dashygotui.KeyMap
	glyphs     dashygotui.GlyphMode
	how        string // "alone", "pushed" over another one, or "asked" over another one
	cols, rows int
}

// show opens a pop-up so. For "asked" mod must be a question, and yes is what it is for.
func (s setting) show(t *testing.T, mod dashygotui.Modal[state], yes func(*ctx) tea.Cmd) *dashtest.Driver {
	t.Helper()
	cfg := harness(nil)
	cfg.Keys, cfg.Glyphs = s.keys, s.glyphs
	collect.From(cfg).Shortcut(dashygotui.Shortcut[state]{Key: "ctrl+t", Run: func(c *ctx) tea.Cmd {
		if s.how != "alone" {
			c.OpenModal(&modal.Notice[state]{Title: "Beneath", Lines: []string{"text"}})
		}
		if s.how == "asked" {
			return c.Ask(mod, yes)
		}
		c.PushModal(mod)
		return nil
	}})
	d := dashtest.New(t, cfg, s.cols, s.rows)
	d.Press("ctrl+t")
	return d
}

func rebound() dashygotui.KeyMap {
	return dashygotui.KeyMap{Up: bind("w", "f1"), Down: bind("s", "f2"), PageUp: bind("f3"), PageDown: bind("f4"),
		Home: bind("f5"), End: bind("f6"), Back: bind("f9"), Select: bind("ctrl+o")}
}

// settings are the ways that the promises about a long text are checked in: every pair of a
// size, a set of symbols, a way to open it and a set of keys is among them.
func settings() map[string]setting {
	out := map[string]setting{}
	for i, size := range [][2]int{{40, 10}, {60, 20}, {80, 24}, {120, 40}} {
		for j, how := range []string{"alone", "pushed", "asked"} {
			for k, keys := range []dashygotui.KeyMap{{}, rebound()} {
				s := setting{keys: keys, glyphs: dashygotui.GlyphsUnicode, how: how, cols: size[0], rows: size[1]}
				if (i+j+k)%2 == 1 {
					s.glyphs = dashygotui.GlyphsTTY
				}
				out[fmt.Sprintf("%dx%d/%v/%s/keys %d", s.cols, s.rows, s.glyphs, how, k)] = s
			}
		}
	}
	return out
}

func TestALongTextCanBeReadToItsEnd(t *testing.T) {
	const n = 45
	stays := map[string][]string{ // the last rows of the box
		"confirm": nil,
		"typed":   {"Type RESET", "abc"},
		"edit":    {"abc", "Enter Save"},
	}
	for name, s := range settings() {
		for kind := range stays {
			t.Run(kind+"/"+name, func(t *testing.T) {
				t.Parallel()
				ran := 0
				yes := func(*ctx) tea.Cmd { ran++; return nil }
				mods := long(n, yes)
				if s.how == "asked" {
					mods = long(n, nil)
				}
				d := s.show(t, mods[kind](), yes)
				up, down, pgup, pgdown, first, last := "up", "down", "pgup", "pgdown", "home", "end"
				want := append([]string{"Esc", "┘ ↑↓ scroll └"}, stays[kind]...)
				if s.glyphs == dashygotui.GlyphsTTY {
					want[1] = "┘ Up/Dn scroll └"
				}
				unit := "lines "
				if s.cols == 40 {
					unit = "" // there is no room for it
				}
				switch bound := len(s.keys.Up.Keys()) > 0; {
				case bound && kind == "confirm":
					up, down, pgup, pgdown, first, last = "w", "s", "f3", "f4", "f5", "f6"
					want[0], want[1] = "F9", "┘ w/s scroll └"
				case bound:
					up, down, pgup, pgdown, first, last = "f1", "f2", "f3", "f4", "f5", "f6"
					want[0], want[1] = "F9", "┘ F1/F2 scroll └"
				case kind != "confirm":
					first, last = "", "" // the field's
				}
				if kind != "confirm" {
					d.Type("abc")
				}
				read := false
				at := func(from, to int) {
					t.Helper()
					screen := d.Screen()
					// Until the end has been on screen Enter goes on, and does not accept.
					read = read || to == n
					if strings.Contains(screen, "Enter More ") != (!read && kind != "edit") || strings.Contains(screen, "Enter Do it") != (read && kind == "confirm") {
						t.Fatalf("the end was shown: %v, and the keys say:\n%s", read, screen)
					}
					if a, b := seen(t, screen); a != from || b != to {
						t.Fatalf("lines %d to %d are on screen, want %d to %d:\n%s", a, b, from, to, screen)
					}
					for _, w := range append(want, fmt.Sprintf("┘ %s%d-%d of %d └─", unit, from, to, n)) {
						if !strings.Contains(screen, w) {
							t.Fatalf("there is no %q:\n%s", w, screen)
						}
					}
				}
				one, tall := seen(t, d.Screen())
				if one != 1 || tall < 2 || tall >= n {
					t.Fatalf("it begins with lines %d to %d:\n%s", one, tall, d.Screen())
				}
				at(1, tall)
				d.Press(up)
				at(1, tall)
				d.Press(down, "down")
				at(3, tall+2)
				d.Press("up", up)
				at(1, tall)
				for to := tall; to < n; { // a page never skips a line
					d.Press(pgdown)
					next := min(to+max(tall-1, 1), n)
					at(next-tall+1, next)
					to = next
				}
				d.Press(pgdown, down)
				at(n-tall+1, n)
				d.Press(pgup)
				from := max(n-tall+1-max(tall-1, 1), 1)
				at(from, from+tall-1)
				if last != "" {
					d.Press(last)
					at(n-tall+1, n)
					d.Press(first)
					at(1, tall)
				}
				if ran != 0 {
					t.Error("reading it has accepted it")
				}
			})
		}
	}
}

// A mouse wheel arrives as arrow keys, many of them. Whatever else the arrows are bound to in
// a pop-up with a field, turning it must not take away what was typed.
func TestTheWheelOnlyScrolls(t *testing.T) {
	for _, keys := range []dashygotui.KeyMap{{}, rebound(), {Back: bind("up", "down"), Up: bind("w"), Down: bind("s")}} {
		for kind, mod := range long(60, func(*ctx) tea.Cmd { t.Error("it was accepted"); return nil }) {
			if kind == "confirm" && len(keys.Back.Keys()) == 2 {
				continue // Back is Back
			}
			d := setting{keys: keys, how: "pushed", cols: 80, rows: 24}.show(t, mod(), nil)
			if kind != "confirm" {
				d.Type("abc")
			}
			for range 100 {
				d.Press("down")
			}
			if _, last := seen(t, d.Screen()); last != 60 {
				t.Errorf("%s: the wheel leads to line %d", kind, last)
			}
			for range 100 {
				d.Press("up")
			}
			if first, _ := seen(t, d.Screen()); first != 1 {
				t.Errorf("%s: the wheel leads back to line %d", kind, first)
			}
			if kind != "confirm" {
				d.RequireContains("abc")
			}
		}
	}
}

func TestAConfirmKeepsItsKeysOverALongText(t *testing.T) {
	keys := dashygotui.KeyMap{Up: bind("y", "w"), Down: bind("n", "s"), PageDown: bind("enter"), PageUp: bind("esc"), Home: bind("b"), End: bind("q")}
	for press, want := range map[string]string{
		"y": "18-", "enter": "18-", "Y": "18-", // whatever they are bound to: a page on, and at the end
		"end y": "accept", "end enter": "accept", "end Y": "accept", "end home y": "accept", "y y y enter": "accept",
		"n": "cancel", "esc": "cancel",
		"s": "2-", "down": "2-", "j": "2-", "pgdown": "18-", "s s w": "2-", "s s up": "2-", "s s k": "2-",
		"end": "41-", "q": "41-", "end home": "1-", "end b": "1-",
	} {
		t.Run(press, func(t *testing.T) {
			var log string
			d := setting{keys: keys, how: "alone", cols: 80, rows: 22}.show(t, &modal.Confirm[state]{Title: "Popup", Lines: many(58),
				OnAccept: func(*ctx) tea.Cmd { log = "accept"; return nil }, OnCancel: func(*ctx) tea.Cmd { log = "cancel"; return nil }}, nil)
			d.RequireContains("┘ w/s scroll └", "┘ lines 1-18 of 58 └", "Enter More    Esc Back")
			d.Press(strings.Fields(press)...)
			if log == "" {
				d.RequireContains("┘ lines " + want)
			} else if log != want || d.Contains("Popup") {
				t.Errorf("%s: %s, want %s", press, log, want)
			}
		})
	}
}

// In a text field a key that types or edits does just that, whatever it scrolls elsewhere.
func TestAFieldKeepsItsKeysUnderALongText(t *testing.T) {
	vim := dashygotui.KeyMap{Up: bind("k"), Down: bind("j"), PageUp: bind("u"), PageDown: bind("space", "ctrl+d"), Home: bind("g"), End: bind("G")}
	for name, keys := range map[string]dashygotui.KeyMap{"default": {}, "rebound": vim} {
		for kind, mod := range long(60, func(*ctx) tea.Cmd { return nil }) {
			if kind == "confirm" {
				continue
			}
			t.Run(name+"/"+kind, func(t *testing.T) {
				d := setting{keys: keys, how: "alone", cols: 80, rows: 24}.show(t, mod(), nil)
				d.Type("jkugG")
				d.Press("space", "j", "home", "a", "end", "z", "left", "backspace", "ctrl+d") // deletes the z
				d.RequireContains("ajkugG  ", "┘ lines 1-", "┘ ↑↓ scroll └")
				d.Press("down", "down")
				d.Send(tea.PasteMsg{Content: "pasted\n"})
				d.RequireContains("ajkugG pasted ", "┘ lines 3-")
				d.Press("pgdown", "pgup")
				d.RequireContains("ajkugG pasted ", "┘ lines 3-")
			})
		}
	}
}

// small is the sizes at which there is little room for a text.
func small() []setting {
	var out []setting
	for _, size := range [][2]int{{40, 10}, {47, 11}, {60, 12}, {80, 24}} {
		for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
			out = append(out, setting{glyphs: glyphs, how: "alone", cols: size[0], rows: size[1]})
		}
	}
	return out
}

// What must be on screen in an Edit and a Typed, whatever else there is to say: the field,
// why the last value was refused, the keys, and a line of the text at least.
func TestTheFieldIsAlwaysOnScreen(t *testing.T) {
	help := strings.Join(many(9), "\n")
	word := strings.Repeat("RESET ", 6) + "NOW"
	refuse := func(context.Context, string) (string, error) {
		return "", errors.New("first" + strings.Repeat(" because", 40))
	}
	edit := func(e modal.Edit[state]) func() dashygotui.Modal[state] {
		return func() dashygotui.Modal[state] { e := e; e.Title = "Popup"; return &e }
	}
	typed := func() dashygotui.Modal[state] {
		return &modal.Typed[state]{Title: "Popup", Lines: many(9), Word: word, Prompt: "Type it"}
	}
	tests := []struct {
		name  string
		mod   func() dashygotui.Modal[state]
		press string // after "abc" was typed
		paste string // after that
		want  []string
	}{
		{"edit", edit(modal.Edit[state]{Help: help}), "", "", []string{"line 02.", "abc", "Enter Save"}},
		{"current", edit(modal.Edit[state]{Help: help, Current: "now"}), "", "",
			[]string{"line 02.", "Current: now", "abc", "Enter Save"}},
		{"long error", edit(modal.Edit[state]{Help: help, Current: "now", Save: refuse}), "enter", "",
			[]string{"line 01.", "Current: now", "abc", " first because", "Enter Save"}},
		{"long error, no help", edit(modal.Edit[state]{Current: "now", Save: refuse}), "enter", "",
			[]string{"Current: now", "abc", " first because", "Enter Save"}},
		{"a second time", edit(modal.Edit[state]{Help: help, Current: "now", Limit: 5, Repeat: true}), "enter", "abcdefghijklmn",
			[]string{"line 02.", "Current: now", "Type it once more:", "abcde", "Only 5 of the 14", "Enter Save", "Back"}},
		{"a second secret", edit(modal.Edit[state]{Help: help, Limit: 5, Repeat: true, Secret: true}), "enter", "abc\ndefghijklmn",
			[]string{"line 01.", "Type it once more:", "Only 5 of the 15", "Enter Save", "Back"}},
		{"typed", typed, "", "", []string{"line 02.", "Type it", "abc", "Esc Cancel"}},
		{"typed, too long", typed, "", strings.Repeat("x", 90), []string{"line 02.", "Type it", "abcxxx", "Only 37 of the 90", "Esc Cancel"}},
		{"typed, wrong word", typed, "pgdown pgdown pgdown pgdown enter", "", []string{"line 0", "Type it", "Type the word RESET", "to cancel.", "Esc Cancel"}},
	}
	for _, tt := range tests {
		for _, s := range small() {
			t.Run(fmt.Sprintf("%s/%dx%d/%v", tt.name, s.cols, s.rows, s.glyphs), func(t *testing.T) {
				d := s.show(t, tt.mod(), nil)
				d.Type("abc")
				d.Press(strings.Fields(tt.press)...)
				if tt.paste != "" {
					d.Send(tea.PasteMsg{Content: tt.paste})
				}
				d.RequireContains(tt.want...)
				for i, line := range strings.Split(d.Raw(), "\n") {
					if w := text.Width(line); w != s.cols {
						t.Errorf("row %d is %d cells wide", i, w)
					}
				}
			})
		}
	}
}

// The word that a Typed asks for may be at the end of its Prompt.
func TestThePromptIsShownWhole(t *testing.T) {
	const prompt = "To erase everything that is on this disk, type the word ERASE"
	for _, s := range small() {
		d := s.show(t, &modal.Typed[state]{Title: "Popup", Lines: many(30), Word: "ERASE", Prompt: prompt}, nil)
		words := strings.Join(strings.FieldsFunc(d.Screen(), func(r rune) bool { return strings.ContainsRune(" \n│─#■", r) }), " ")
		if !strings.Contains(words, "the word ERASE ") || !strings.Contains(words, "To erase everything") {
			t.Errorf("%dx%d: the prompt is cut off:\n%s", s.cols, s.rows, d.Screen())
		}
		if first, last := seen(t, d.Screen()); first != 1 || last < 4 { // blank rows go sooner than the text
			t.Errorf("%dx%d: only %d lines of the text are on screen:\n%s", s.cols, s.rows, last, d.Screen())
		}
	}
	d := setting{how: "alone", cols: 40, rows: 10}.show(t, &modal.Typed[state]{Title: "Popup", Lines: many(3), Word: "ERASE", Prompt: strings.Repeat(prompt, 4)}, nil)
	d.RequireContains("line 01.", "…", "› ", "Esc Cancel")
}

// While it saves, a text can be read and not written.
func TestALongTextScrollsWhileSaving(t *testing.T) {
	for _, s := range small() {
		var d *dashtest.Driver
		mark := "┘ lines "
		if s.cols == 40 {
			mark = "┘ "
		}
		d = s.show(t, &modal.Edit[state]{Title: "Popup", Help: strings.Join(many(40), "\n"), Current: "now",
			Save: func(context.Context, string) (string, error) {
				d.RequireContains("Current: now", "abc", "Saving...", "Enter Save", mark+"1-")
				d.Press("x", "down", "down")
				d.RequireContains("abc ", "Saving...", "Enter Save", mark+"3-")
				d.Press("esc")
				d.RequireContains("abc ", "Stopping...", "Enter Save", mark+"3-")
				return "", errors.New("denied")
			}}, nil)
		d.Type("abc")
		d.Press("enter")
		d.RequireContains("abc ", "stopped before it was done", "Enter Save", mark+"3-")
	}
}

// What scrolls is the text: a reason stays until the value is changed.
func TestScrollingLeavesTheErrorAlone(t *testing.T) {
	d := setting{how: "alone", cols: 60, rows: 14}.show(t, &modal.Typed[state]{Title: "Popup", Lines: many(30), Word: "RESET", Prompt: "p"}, nil)
	for range 6 {
		d.Press("pgdown")
	}
	d.Press("enter", "up", "pgup")
	d.RequireContains("Type the word RESET exactly")
	d.Type("R")
	d.RequireAbsent("Type the word RESET exactly")
}

// A key that is cut off cannot be found; a word of what it does can be guessed.
func TestTheKeysOfAConfirmAreAllOnScreen(t *testing.T) {
	for accept, want := range map[string][]string{
		"Overwrite the old backup": {"│ Enter Overwrite the old backup", "│ Esc Cancel  ", "┘ 26-30 of 30"},
		"Overwrite the old":        {"│ Enter Overwrite the old  Esc Ca… │", "┘ 25-30 of 30"},
	} {
		d := setting{how: "alone", cols: 40, rows: 10}.show(t, &modal.Confirm[state]{Title: "Popup", Lines: many(30), Accept: accept}, nil)
		d.RequireContains("│ Enter More", "Esc Cancel  ")
		d.Press("end")
		d.RequireContains(want...)
		d.Resize(80, 24)
		d.RequireContains("│ Enter " + accept + "    Esc Cancel  ")
	}
}

// A pop-up comes back as it was left, at its place in the text.
func TestALongTextKeepsItsPlace(t *testing.T) {
	d := setting{how: "alone", cols: 60, rows: 14}.show(t, &modal.Edit[state]{Title: "Popup", Help: strings.Join(many(40), "\n"),
		Ask: func(*ctx, string) dashygotui.Modal[state] {
			return &modal.Confirm[state]{Title: "Sure", Lines: many(50)}
		},
		Save: func(context.Context, string) (string, error) { return "", errors.New("denied") }}, nil)
	d.Type("abc")
	d.Press("down", "down", "down")
	d.RequireContains("┘ lines 4-11 of 40")
	d.Press("enter")
	d.RequireContains("Sure", "┘ lines 1-10 of 50") // the question has a place of its own
	d.Press("end")
	d.RequireContains("┘ lines 41-50 of 50")
	d.Press("n")
	d.RequireContains("abc", "┘ lines 4-11 of 40")
	d.Press("enter", "end", "enter")
	d.RequireContains("abc", "denied", "┘ lines 4-9 of 40")

	for range 9 {
		d.Press("pgdown")
	}
	d.RequireContains("┘ lines 35-40 of 40")
	d.Resize(60, 28)
	d.RequireContains("┘ lines 21-40 of 40")
	d.Press("up") // it goes on from what is on screen
	d.RequireContains("┘ lines 20-39 of 40")
	d.Resize(60, 50)
	d.RequireContains("line 01.", "line 40.")
	d.RequireAbsent("┘ lines")
}

// The key that opened a pop-up does nothing in it for a moment, also in one with a long text.
func TestAHeldKeyDoesNotAcceptALongText(t *testing.T) {
	accepted := 0
	cfg := harness(nil)
	collect.From(cfg).Row("rows", dashygotui.Option[state]{Label: "Set It Up", Modal: func(*ctx) dashygotui.Modal[state] {
		return &modal.Confirm[state]{Title: "Popup", Lines: many(60), OnAccept: func(*ctx) tea.Cmd { accepted++; return nil }}
	}})
	d := dashtest.New(t, cfg, 80, 24)
	d.Press("enter")
	d.Advance(100 * time.Millisecond)
	d.Press("enter")
	if accepted != 0 || !d.Contains("┘ lines 1-20 of 60") {
		t.Fatalf("a second Enter has accepted it %d times:\n%s", accepted, d.Screen())
	}
	d.Advance(time.Second)
	d.Press("end")
	d.RequireContains("line 60.")
	d.Press("enter")
	if accepted != 1 {
		t.Errorf("accepted %d times", accepted)
	}
}

// A question is not accepted before its end has been on screen: until then Enter, y and the Select
// keys go on a page. Esc leads out all the time.
func TestAQuestionIsReadFirst(t *testing.T) {
	const cols, rows = 60, 16
	fits := map[string]int{"confirm": rows - 4, "typed": rows - 7} // so many lines are on screen at once
	accept := func(kind, key string) []string {
		if kind == "typed" {
			return []string{"R", "E", "S", "E", "T", key}
		}
		return []string{key}
	}
	show := func(t *testing.T, kind string, n int, keys dashygotui.KeyMap) (d *dashtest.Driver, ran *int) {
		ran = new(int)
		mod := long(n, func(*ctx) tea.Cmd { *ran++; return nil })[kind]()
		return setting{keys: keys, how: "alone", cols: cols, rows: rows}.show(t, mod, nil), ran
	}
	for kind, fit := range fits {
		keys := []string{"enter"}
		if kind == "confirm" {
			keys = append(keys, "y", "Y")
		}
		for _, key := range keys {
			t.Run(kind+" by "+key, func(t *testing.T) {
				d, ran := show(t, kind, fit, dashygotui.KeyMap{}) // all of it is on screen
				d.RequireAbsent("More", "lines")
				d.Press(accept(kind, key)...)
				if *ran != 1 {
					t.Fatalf("a short one is not accepted at once:\n%s", d.Screen())
				}

				d, ran = show(t, kind, fit+1, dashygotui.KeyMap{}) // and here one line is not
				d.RequireContains("Enter More    Esc Cancel", fmt.Sprintf("┘ lines 1-%d of %d", fit, fit+1))
				d.Press(accept(kind, key)...)
				d.RequireContains(fmt.Sprintf("┘ lines 2-%d of %d", fit+1, fit+1))
				d.RequireAbsent("More", "Type the word")
				if *ran != 0 {
					t.Fatal("accepted, and the end was not on screen")
				}
				if d.Press(key); *ran != 1 { // the word that was typed is still there
					t.Fatalf("not accepted, and the end is on screen:\n%s", d.Screen())
				}

				d, ran = show(t, kind, 60, dashygotui.KeyMap{})
				for range 60 { // by scrolling as well, and it holds on the way back
					d.Press("down")
				}
				d.RequireContains("line 60.")
				d.Press("pgup", "pgup")
				d.RequireAbsent("line 60.", "More")
				if d.Press(accept(kind, key)...); *ran != 1 {
					t.Error("it has forgotten that the end was on screen")
				}

				d, ran = show(t, kind, fit, dashygotui.KeyMap{})
				d.RequireAbsent("More")
				d.Resize(cols, rows-3) // it was all on screen
				d.RequireContains("┘ lines 1-")
				d.RequireAbsent("More")
				if d.Press(accept(kind, key)...); *ran != 1 {
					t.Error("a smaller terminal asks again")
				}

				d, ran = show(t, kind, 60, dashygotui.KeyMap{})
				if d.Press("esc"); *ran != 0 || d.Contains("Popup") {
					t.Error("Esc does not lead out")
				}
			})
		}
	}

	// The Select keys go on, too, and never accept.
	for key, keys := range map[string]dashygotui.KeyMap{"space": {}, "ctrl+o": rebound()} {
		d, ran := show(t, "confirm", 20, keys)
		d.Press(key)
		d.RequireContains("┘ lines 9-20 of 20", "Enter Do it")
		if d.Press(key, key); *ran != 0 || !d.Contains("Popup") {
			t.Errorf("%s accepts", key)
		}
	}

	// One that only tells something is left at any time.
	d := setting{how: "alone", cols: cols, rows: rows}.show(t, &modal.Confirm[state]{Title: "Popup", Lines: many(60), Accept: "Back"}, nil)
	d.RequireContains("Enter/Esc Back")
	d.RequireAbsent("More")
	d.Press("enter")
	d.RequireAbsent("Popup")
}

// Enter that is held down, or pressed twice, goes on to the end and stays there.
func TestTheEnterThatLeadsToTheEndAcceptsNothing(t *testing.T) {
	for kind := range map[string]bool{"confirm": true, "typed": true} {
		ran := 0
		d := setting{how: "alone", cols: 80, rows: 24}.show(t, long(200, func(*ctx) tea.Cmd { ran++; return nil })[kind](), nil)
		if kind == "typed" {
			d.Type("RESET")
		}
		d.Advance(time.Second)
		for range 60 {
			d.Press("enter")
			d.Advance(40 * time.Millisecond)
		}
		d.RequireContains("line 200.")
		if ran > 0 {
			t.Fatalf("%s: accepted by an Enter that is held down", kind)
		}
		d.Advance(time.Second)
		if d.Press("enter"); ran != 1 {
			t.Errorf("%s: not accepted:\n%s", kind, d.Screen())
		}
	}
}

func TestALongTextIsDrawnAtEverySize(t *testing.T) {
	cfg := harness(nil)
	collect.From(cfg).Shortcut(dashygotui.Shortcut[state]{Key: "ctrl+t", Run: func(c *ctx) tea.Cmd {
		for kind, mod := range long(30, nil) {
			for cols := range 45 {
				for rows := range 15 {
					box := mod().Render(c, dashygotui.Size{Cols: cols, Rows: rows})
					if rows > 0 && len(box) > rows {
						t.Errorf("%s at %dx%d is %d rows high", kind, cols, rows, len(box))
					}
				}
			}
		}
		return nil
	}})
	dashtest.New(t, cfg, 80, 24).Press("ctrl+t")
}

// One whose text fits looks as it always did, and its border says nothing.
func TestAShortTextIsShownAsItIs(t *testing.T) {
	want := []string{
		"╭─┐ Popup ┌──────────────────────────────────────────────────────╮",
		"│ line 01.                                                       │",
		"│ line 02.                                                       │",
		"│                                                                │",
		"│ › abc                                                          │",
		"│                                                                │",
		"│ Enter Save    Ctrl+B/Esc Cancel                                │",
		"╰────────────────────────────────────────────────────────────────╯",
	}
	for _, rows := range []int{10, 24} {
		d := setting{how: "alone", cols: 80, rows: rows}.show(t, long(2, func(*ctx) tea.Cmd { return nil })["edit"](), nil)
		d.Type("abc")
		d.Press("down", "pgdown", "up")
		d.RequireContains(want...)
	}
}
