package scroll

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

func TestTheWindowOfAList(t *testing.T) {
	for _, tt := range []struct {
		cursor, total, room int
		want                Pos
	}{
		{0, 0, 5, Pos{0, 0, 0}},
		{3, 5, 5, Pos{0, 5, 5}},
		{0, 9, 5, Pos{0, 5, 9}},
		{2, 9, 5, Pos{0, 5, 9}},
		{4, 9, 5, Pos{2, 5, 9}}, // in the middle
		{8, 9, 5, Pos{4, 5, 9}},
		{99, 9, 5, Pos{4, 5, 9}}, // the list has become shorter
		{-1, 9, 5, Pos{0, 5, 9}},
		{4, 9, 1, Pos{4, 1, 9}},
		{4, 9, 0, Pos{4, 0, 9}}, // which has nothing to say
		{4, 9, -3, Pos{5, 0, 9}},
	} {
		if got := Around(tt.cursor, tt.total, tt.room); got != tt.want {
			t.Errorf("Around(%d, %d, %d) = %+v, want %+v", tt.cursor, tt.total, tt.room, got, tt.want)
		}
	}
}

// Whatever its size, a list always shows its cursor, and fills its room when it can.
func TestTheCursorIsOnScreen(t *testing.T) {
	for total := range 30 {
		for room := range 12 {
			for cursor := range total {
				p := Around(cursor, total, room)
				if p.Shown != min(room, total) || p.At < 0 || p.At+p.Shown > total {
					t.Fatalf("Around(%d, %d, %d) = %+v", cursor, total, room, p)
				}
				if room > 0 && (cursor < p.At || cursor >= p.At+p.Shown) {
					t.Fatalf("Around(%d, %d, %d) = %+v, without the cursor", cursor, total, room, p)
				}
			}
		}
	}
}

func TestWhereTheKeysLead(t *testing.T) {
	const total, room = 20, 6
	for _, tt := range []struct {
		key          Key
		cursor, want int // in a list
		at, scrolled int // in a text
	}{
		{None, 7, 7, 7, 7},
		{Up, 7, 6, 7, 6},
		{Up, 0, 0, 0, 0},
		{Down, 7, 8, 7, 8},
		{Down, 19, 19, 14, 14},
		{PageUp, 7, 2, 7, 2},
		{PageUp, 3, 0, 3, 0},
		{PageDown, 7, 12, 7, 12},
		{PageDown, 17, 19, 12, 14},
		{Home, 7, 0, 7, 0},
		{End, 7, 19, 7, 14},
	} {
		if got := Around(tt.cursor, total, room).Cursor(tt.key, tt.cursor); got != tt.want {
			t.Errorf("key %d takes the cursor from %d to %d, want %d", tt.key, tt.cursor, got, tt.want)
		}
		if got := From(tt.at, total, room).Scroll(tt.key); got != tt.scrolled {
			t.Errorf("key %d scrolls from %d to %d, want %d", tt.key, tt.at, got, tt.scrolled)
		}
	}
	if From(4, 9, 0).More() || From(4, 9, 9).More() || !From(4, 9, 8).More() {
		t.Error("there is more when some rows are on screen, and others are not")
	}
	if got := Around(0, 0, room).Cursor(End, 0); got != 0 {
		t.Errorf("in an empty list End leads to %d", got)
	}
}

// PageDown from the top to the end shows every row, and one of the last page again.
func TestAPageMissesNoRow(t *testing.T) {
	for total := 1; total < 40; total++ {
		for room := 1; room < 10; room++ {
			seen := 0
			for at, steps := 0, 0; ; steps++ {
				p := From(at, total, room)
				if p.At > seen || p.At == seen && at > 0 && room > 1 {
					t.Fatalf("%d rows, %d at a time: after row %d comes row %d", total, room, seen, p.At+1)
				}
				seen = p.At + p.Shown
				if at = p.Scroll(PageDown); at == p.At {
					break
				}
				if steps > total {
					t.Fatalf("%d rows, %d at a time: PageDown never ends", total, room)
				}
			}
			if seen != total {
				t.Errorf("%d rows, %d at a time: the last seen is %d", total, room, seen)
			}
		}
	}
}

// rows makes n rows that can be told apart.
func rows(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("row %d", i+1)
	}
	return out
}

// draw is b as plain text.
func draw(th *theme.Theme, b Box, w, h int) string {
	return ansi.Strip(strings.Join(b.Draw(th, w, h), "\n"))
}

func TestTheMarks(t *testing.T) {
	th := theme.New(theme.Default(), false)
	list := func(at int) Box {
		return Box{Title: "List", Note: "in order", Body: append([]string{"NAME"}, rows(20)[at:at+4]...), Pos: From(at, 20, 4), Top: 1}
	}
	for _, tt := range []struct {
		name string
		box  Box
		w, h int
		want string
	}{
		{"at the top", list(0), 40, 7, `
╭─┐ List ┌─────────────────────────────╮
│ NAME                                 │
│ row 1                                ■
│ row 2                                │
│ row 3                                │
│ row 4                                │
╰─┘ in order └──────┘ rows 1-4 of 20 └─╯`},
		{"in between", list(1), 40, 7, `
╭─┐ List ┌─────────────────────────────╮
│ NAME                                 │
│ row 2                                │
│ row 3                                ■
│ row 4                                │
│ row 5                                │
╰─┘ in order └──────┘ rows 2-5 of 20 └─╯`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := "\n" + draw(th, tt.box, tt.w, tt.h); got != tt.want {
				t.Errorf("got %s\nwant %s", got, tt.want)
			}
		})
	}
	whole := Box{Title: "List", Badge: "[4]", Note: "in order", Body: rows(4), Pos: From(0, 4, 4)}
	if got, want := whole.Draw(th, 40, 6), panel.Panel(th, "List", "[4]", "in order", 40, 6, rows(4)); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("a list that is all on screen is not a plain panel:\n%s", strings.Join(got, "\n"))
	}
}

// The bar is at an end of its border only when the list is at that end.
func TestTheBarSaysWhereTheEndsAre(t *testing.T) {
	for total := 1; total < 80; total++ {
		for shown := 1; shown < total; shown++ {
			for _, high := range []int{shown, 2 * shown, 7} {
				before := 0
				for at := 0; at+shown <= total; at++ {
					p := Pos{At: at, Shown: shown, Total: total}
					top, size := p.thumb(high)
					if size < 1 || top < 0 || top+size > high || top < before {
						t.Fatalf("%+v in %d rows: %d rows from %d, after %d", p, high, size, top, before)
					}
					before = top
					if high-size < 2 {
						continue // there is no room between the ends
					}
					if (top == 0) != (at == 0) || (top+size == high) != (at+shown == total) {
						t.Fatalf("%+v in %d rows: the bar has %d rows from %d", p, high, size, top)
					}
				}
			}
		}
	}
}

func TestWhatTheBorderSaysWhereItIsNarrow(t *testing.T) {
	th := theme.New(theme.Default(), false)
	pos := From(6, 140, 8)
	for _, tt := range []struct {
		w    int
		box  Box
		want string
	}{
		{60, Box{Note: "a/long/path"}, "╰─┘ a/long/path └────────────────┘ rows 7-14 of 140 └─╯"},
		{38, Box{Note: "a/long/path"}, "╰─┘ a/long/path └─┘ 7-14 of 140 └─╯"},
		{32, Box{Note: "a/long/path"}, "╰─┘ a/long/… └─┘ 7-14 of 140 └─╯"},
		{26, Box{Note: "a/long/path"}, "╰───────┘ 7-14 of 140 └─╯"},
		{16, Box{Note: "path"}, "╰─┘ path └────╯"},
		{60, Box{Notes: []string{"up/down scroll", "up/down"}}, "╰─┘ up/down scroll └─────────────┘ rows 7-14 of 140 └─╯"},
		{42, Box{Notes: []string{"up/down scroll", "up/down"}}, "╰─┘ up/down scroll └──┘ 7-14 of 140 └─╯"},
		{36, Box{Notes: []string{"up/down scroll", "up/down"}}, "╰─┘ up/down └─┘ rows 7-14 of 140 └─╯"},
		{28, Box{Notes: []string{"up/down scroll", "up/down"}}, "╰─┘ up/down scroll └──────╯"}, // keys come before the position
		{28, Box{Notes: []string{"up/down scroll", ""}}, "╰───┘ rows 7-14 of 140 └─╯"},
		{60, Box{}, "╰────────────────────────────────┘ rows 7-14 of 140 └─╯"},
		{60, Box{Unit: "lines"}, "╰───────────────────────────────┘ lines 7-14 of 140 └─╯"},
	} {
		tt.box.Body, tt.box.Pos = rows(8), pos
		lines := tt.box.Draw(th, tt.w, 10)
		if got := ansi.Strip(lines[9]); text.Width(got) != tt.w || strings.ReplaceAll(got, "─", "") != strings.ReplaceAll(tt.want, "─", "") {
			t.Errorf("%d wide: %q, want %q", tt.w, got, tt.want)
		}
	}
}

// Every size, both sets of symbols: the box is exactly as large as was asked for.
func TestABoxFitsEverySize(t *testing.T) {
	for _, g := range []theme.Glyphs{theme.UnicodeGlyphs(), theme.TTYGlyphs()} {
		th := theme.NewWithGlyphs(theme.Default(), g)
		for w := -1; w < 60; w++ {
			for h := -1; h < 9; h++ {
				for name, b := range map[string]Box{
					"note": {Title: "List", Badge: "[9]", Note: "a note", Top: 2, Pos: From(3, 90, 4)},
					"keys": {Title: "List", Notes: []string{"keys that scroll", "keys"}, Rows: 3, Pos: From(3, 90, 3)},
					"bare": {Pos: From(3, 90, 0)},
				} {
					b.Body = append(rows(3), panel.Divider("MORE"), "wide "+strings.Repeat("x", 70))
					box := b.Draw(th, w, h)
					if want := max(h, 0); len(box) != want && w > 0 {
						t.Fatalf("%s, %dx%d: %d rows", name, w, h, len(box))
					}
					for _, line := range box {
						if text.Width(line) != w {
							t.Fatalf("%s, %dx%d: a row is %d wide: %q", name, w, h, text.Width(line), ansi.Strip(line))
						}
						if g.Up == "^" && strings.ContainsFunc(ansi.Strip(line), func(r rune) bool { return r > '~' && !strings.ContainsRune("─│┌┐└┘├┤", r) }) {
							t.Fatalf("%s, %dx%d: not for a console: %q", name, w, h, ansi.Strip(line))
						}
					}
				}
			}
		}
	}
}

// Where the keys do not all fit with their words, those at the end lose theirs first, but for one.
func TestTheKeysInABorder(t *testing.T) {
	th := theme.New(theme.Default(), false)
	hints := []panel.Hint{{Key: "Esc", Label: "Hide"}, {Key: "o", Label: "Details"}, {Key: "x", Label: "Stop"}}
	for _, tt := range []struct {
		hints  []panel.Hint
		moves  string
		budget int
		want   []string
	}{
		{hints, "", 31, []string{"[Esc] Hide [o] Details [x] Stop", "[Esc] Hide [o] Details [x] Stop"}},
		{hints, "", 30, []string{"[Esc] Hide [o] Details [x] Stop", "[Esc] Hide [o] [x] Stop"}},
		{hints, "", 22, []string{"[Esc] Hide [o] Details [x] Stop", "[Esc] [o] [x] Stop"}},
		{hints, "", 13, []string{"[Esc] Hide [o] Details [x] Stop", "[Esc] [o] [x]"}},
		{hints, "w/s", 80, []string{"[Esc] Hide [o] Details [w/s] Scroll [x] Stop", "[Esc] Hide [o] Details [x] Stop", "[Esc] Hide [o] Details [x] Stop"}},
		{hints[:1], "w/s", 80, []string{"[Esc] Hide [w/s] Scroll", "[Esc] Hide", "[Esc] Hide"}},
	} {
		got := Keys(th, tt.hints, tt.moves, "x", tt.budget)
		for i := range got {
			got[i] = ansi.Strip(got[i])
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%d keys, %q, in %d cells: %q, want %q", len(tt.hints), tt.moves, tt.budget, got, tt.want)
		}
	}
	if hints[1].Label == "" {
		t.Error("the caller's keys have lost their words")
	}
}
