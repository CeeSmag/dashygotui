package stdaddons_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/text"
)

// pageKeys are bindings that no ready-made view knows by itself.
func pageKeys() dashygotui.KeyMap {
	bind := func(name string) key.Binding { return key.NewBinding(key.WithKeys(name)) }
	return dashygotui.KeyMap{Up: bind("f1"), Down: bind("f2"), PageUp: bind("f3"), PageDown: bind("f4"), Home: bind("f5"), End: bind("f6")}
}

// folders is what a picker is started in: n folders, d001 and so on.
func folders(t *testing.T, n int) string {
	t.Helper()
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("d%03d/", i+1)
	}
	return dirTree(t, paths...)
}

func fits(t *testing.T, d *dashtest.Driver, cols int) {
	t.Helper()
	for i, line := range strings.Split(d.Raw(), "\n") {
		if w := text.Width(line); w != cols {
			t.Fatalf("row %d is %d cells wide, not %d:\n%s", i, w, cols, d.Screen())
		}
	}
}

// The folder picker says which of its folders are on screen, and a page leaves one of them.
func TestDirBrowserLongList(t *testing.T) {
	root := folders(t, 90)
	i := 0
	for _, size := range [][2]int{{40, 10}, {60, 20}, {80, 24}, {200, 60}} {
		for _, term := range []string{"xterm", "linux"} {
			for _, keys := range []dashygotui.KeyMap{{}, pageKeys()} {
				i++
				t.Run(fmt.Sprintf("%dx%d/%s/%d", size[0], size[1], term, i%2), func(t *testing.T) {
					cfg := pickerConfig(term, picker("Pick", root, new([]string)))
					cfg.Keys = keys
					d := dashtest.New(t, cfg, size[0], size[1])
					d.Press("enter")
					rows := size[1] - 5 // the list, without its heading
					pgup, pgdown, end := "pgup", "pgdown", "end"
					if len(keys.Up.Keys()) > 0 {
						pgup, pgdown, end = "f3", "f4", "f6"
					}
					at := func(key string, cursor int) {
						t.Helper()
						d.Press(key)
						fits(t, d, size[0])
						first := min(max(cursor-1-rows/2, 0), 90-rows) + 1
						d.RequireContains(fmt.Sprintf("%d-%d of 90 └─", first, first+rows-1),
							fmt.Sprintf("%s d%03d", map[string]string{"xterm": "❯", "linux": ">"}[term], cursor))
					}
					at("home", 1)
					at(pgdown, rows)
					at("pgdown", min(2*rows-1, 90))
					at(pgup, min(2*rows-1, 90)-rows+1)
					at("pgup", max(min(2*rows-1, 90)-2*rows+2, 1))
					at(end, 90)
					at("pgup", 90-rows+1)

					d.Press("/") // the search bar takes a row of the list
					rows--
					d.Type("0")
					at("home", 1)
					at(pgdown, rows)
					d.Type("9")
					d.RequireAbsent(" of 90 └")
					d.RequireContains("Search: 09", "d009", "d090")
					if strings.Contains(d.Screen(), " of ") != (rows < 2) {
						t.Errorf("all is on screen, or not:\n%s", d.Screen())
					}
				})
			}
		}
	}
}

// Where the path and the position do not both fit, the end of the path stays: it says where one
// is.
func TestDirBrowserLongPath(t *testing.T) {
	paths := make([]string, 60)
	for i := range paths {
		paths[i] = fmt.Sprintf("pictures/family/holidays/d%02d/", i)
	}
	root := filepath.Join(dirTree(t, paths...), "pictures", "family", "holidays")
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, new([]string))), 80, 24)
	d.Press("enter")
	d.RequireContains("┘ .../pictures/family/holidays └", "┘ rows 1-19 of 60 └")
	d.Resize(66, 24)
	d.RequireContains("┘ .../family/holidays └", "┘ rows 1-19 of 60 └")
	d.Resize(56, 24)
	d.RequireContains("┘ .../holidays └", "┘ 1-19 of 60 └")
	d.Resize(40, 24)
	d.RequireAbsent("holidays")
	d.RequireContains("┘ 1-19 of 60 └")
}

// Two folders or none need no marks.
// Anybody may give a folder a name with a line break in it, or with what a terminal takes for a
// command. It is drawn in one row, and chosen by the name that it has.
func TestDirBrowserNamesThatAreNotPlain(t *testing.T) {
	const bad = "new\nline \x1b]0;gone\ax"
	root := dirTree(t, bad+"/inner/", "plain/")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 240, 20)
	whole := func(want ...string) {
		t.Helper()
		d.RequireContains(want...)
		if n := len(d.Lines()); n != 20 || strings.Contains(d.Raw(), "\x1b]0") {
			t.Fatalf("%d rows, or a command for the terminal:\n%q", n, d.Raw())
		}
	}
	d.Press("enter")
	whole("❯ new line ]0;gonex/", "plain/")
	d.Press("enter")
	whole("❯ inner/", "/new line ]0;gonex └")
	if err := os.RemoveAll(filepath.Join(root, bad, "inner")); err != nil {
		t.Fatal(err)
	}
	d.Press("enter")
	whole("gonex/inner  open /")
	d.Press("left", "left")
	d.Advance(2 * time.Second)
	d.Press("space")
	if want := filepath.Join(root, bad); !slices.Equal(picked, []string{want}) {
		t.Errorf("picked %q, want %q", picked, want)
	}
}

// Backspace that is held to empty the search does not go on to the folders above.
func TestDirBrowserHeldBackspace(t *testing.T) {
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", dirTree(t, "inner/", "other/"), new([]string))), 100, 20)
	d.Press("enter", "/", "i", "n")
	for range 9 {
		d.Press("backspace")
	}
	d.RequireContains("inner/", "other/", "Search:")
	d.Press("esc", "backspace")
	d.RequireAbsent("Search:", "inner/")
}

func TestDirBrowserShortList(t *testing.T) {
	for _, n := range []int{0, 1, 2} {
		d := dashtest.New(t, pickerConfig("xterm", picker("Pick", folders(t, n), new([]string))), 80, 24)
		d.Press("enter", "pgdown", "end", "home")
		d.RequireAbsent("rows ", "■")
	}
}

func TestLogViewSaysWhereItIs(t *testing.T) {
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		for _, keys := range []dashygotui.KeyMap{{}, pageKeys()} {
			buf := logs.NewBuffer(500)
			cfg := pickerConfig("xterm", stdaddons.LogView[state]{Buffer: buf, CategoryKey: "c"})
			cfg.Glyphs, cfg.Keys = glyphs, keys
			for i := range 200 {
				buf.Add(logs.Level(i%2), fmt.Sprintf("entry %03d", 200-i))
			}
			pgdown, end, home := "pgdown", "end", "home"
			if len(keys.Up.Keys()) > 0 {
				pgdown, end, home = "f4", "f6", "f5"
			}
			d := dashtest.New(t, cfg, 120, 24)
			d.Press("enter") // 20 rows, one for the tabs
			d.RequireContains("entry 001", "scroll  Home live  End oldest  f filter: debug  c category", "┘ rows 1-19 of 200 └─")
			d.Press(pgdown)
			d.RequireContains("entry 019", "┘ rows 19-37 of 200 └─")
			d.Press(end)
			d.RequireContains("entry 200", "┘ rows 200-200 of 200 └─")
			d.Press(home, "f")
			d.RequireContains("filter: info", "┘ rows 1-19 of 100 └─")
			for _, cols := range []int{40, 50, 60, 80, 100, 200} {
				d.Resize(cols, 24)
				fits(t, d, cols)
				d.RequireContains("filter: info  c category", map[bool]string{true: "■", false: "#"}[glyphs == dashygotui.GlyphsUnicode])
				if cols >= 60 { // the keys come first
					d.RequireContains("1-19 of 100 └─")
				}
			}
			buf.Clear()
			d.Tick()
			d.RequireAbsent("rows ")
		}
	}
}

// A key that the view has for itself keeps its meaning, whatever it is bound to elsewhere.
func TestLogViewKeepsItsKeys(t *testing.T) {
	buf := logs.NewBuffer(500)
	for i := range 200 {
		buf.Add(logs.Info, fmt.Sprintf("entry %03d", 200-i))
	}
	buf.In("web").Add(logs.Info, "a page")
	cfg := pickerConfig("xterm", stdaddons.LogView[state]{Buffer: buf, CategoryKey: "c"})
	cfg.Keys = dashygotui.KeyMap{Down: key.NewBinding(key.WithKeys("f", "k")), Up: key.NewBinding(key.WithKeys("c", "j"))}
	d := dashtest.New(t, cfg, 120, 24)
	d.Press("enter", "f")
	d.RequireContains("filter: info")
	d.Press("k") // Down, though the view calls it up by itself
	d.RequireContains("┘ rows 2-")
	d.Press("j")
	d.RequireContains("┘ rows 1-")
	d.Press("c", "c")
	d.RequireContains("[web]")
}

// The details of a job begin with eight rows and do not climb with every line. When the job
// is over they say how, also on a small terminal, and where the text had filled all rows. How high
// it is then: see TestAJobsPopUpIsAsHighAsWhatItSays.
func TestAJobsPopUpSaysHowItEnded(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {60, 12}, {80, 24}, {100, 40}} {
		for _, written := range []int{0, 60} {
			for name, end := range map[string]struct {
				said string
				err  error
				want []string
			}{
				"done":    {"The backup is there.", nil, []string{"✓ The backup is there."}},
				"failed":  {"", errors.New("the disk is full" + strings.Repeat(", and so is the other", 4)), []string{"✗ It failed: the disk", "other"}},
				"stopped": {"", dashygotui.ErrStopped, []string{"stopped before it was"}},
			} {
				t.Run(fmt.Sprintf("%dx%d/%d/%s", size[0], size[1], written, name), func(t *testing.T) {
					var d *dashtest.Driver
					var tops []int
					top := func() {
						for i, line := range d.Lines() {
							if strings.Contains(line, "╭─┐ Back Up ┌") && (len(tops) == 0 || tops[len(tops)-1] != i) {
								tops = append(tops, i)
							}
						}
					}
					cfg := pickerConfig("xterm", stdaddons.Job[state]{Label: "Back Up", Work: func(ctx context.Context, _ state) (string, error) {
						d.Press("enter", "o") // the row again, which opens the pop-up, and the details
						top()
						d.RequireContains("You can hide this", "[x] Stop")
						for i := range written {
							fmt.Fprintf(logs.TaskOutput(ctx), "copying %d\n", i+1)
							d.Tick()
							top()
						}
						d.RequireContains("the work goes")
						return end.said, end.err
					}})
					d = dashtest.New(t, cfg, size[0], size[1])
					d.Press("enter")
					d.RequireContains(append(end.want, "[r]", "[y]", "[Esc]")...)
					// While it ran, the rows of the box were 8, 16, 32 and what there is.
					most := map[int]int{10: 1, 12: 1, 24: 3, 40: 4}[size[1]]
					if len(tops) > most || written == 0 && len(tops) != 1 {
						t.Errorf("the box began in the rows %v: it moved more often than %d times", tops, most-1)
					}
					fits(t, d, size[0])
					d.Press("esc") // the pop-up beneath says it too
					d.RequireContains(end.want[0], "[o]")
					fits(t, d, size[0])
				})
			}
		}
	}
}

// The ready-made views tell the help screen their keys, and what the dashboard cannot have
// there. The footer has none of them: the panel names them.
func TestTheHelpOfTheReadyMadeViews(t *testing.T) {
	foot := func(d *dashtest.Driver) string { lines := d.Lines(); return lines[len(lines)-1] }
	cfg := pickerConfig("xterm", picker("Pick", folders(t, 3), new([]string)),
		stdaddons.LogView[state]{Buffer: logs.NewBuffer(5), CategoryKey: "c"})
	cfg.Keys = dashygotui.KeyMap{Back: key.NewBinding(key.WithKeys("esc", "b", "backspace"))}
	d := dashtest.New(t, cfg, 100, 40)
	d.Press("enter")
	if got := foot(d); !strings.Contains(got, "│ [?] Help [Esc/q] Back") { // b goes to a name, Backspace to the folder above
		t.Errorf("the footer of the picker: %s", got)
	}
	d.Press("?")
	d.RequireContains("Help: Pick", "choose the folder", "make a new folder here", "Esc/q ", "/        search")
	d.RequireAbsent("find by name")
	d.Press("esc", "ctrl+s")
	if got := foot(d); !strings.Contains(got, "│ [F1] Help ") || strings.Contains(got, "Back") { // Esc ends the search first
		t.Errorf("the footer of the picker while it searches: %s", got)
	}
	d.Type("?b")
	d.RequireContains("Search: ?b")
	d.Press("f1")
	d.RequireContains("Help: Pick", "show all folders again")
	d.RequireAbsent("GETTING AROUND ─ Esc", "back")
	d.Press("esc", "esc", "esc", "down", "enter", "?")
	d.RequireContains("Help: Logs", "the newest", "the oldest", "next category", "category before", "only what is serious")
}

// A ready-made row says what it is for, in one sentence, and in the author's words where there
// are any.
func TestTheReadyMadeRowsSayWhatTheyAreFor(t *testing.T) {
	own := picker("Own", folders(t, 1), new([]string))
	own.Help = "Where the photos are."
	rows := []dashygotui.Addon[state]{
		stdaddons.ThemePicker[state]{}, stdaddons.SpacingMenu[state]{}, stdaddons.RefreshRatePicker[state]{},
		stdaddons.DisplayPicker[state]{}, stdaddons.BackgroundPicker[state]{}, stdaddons.TransparencyToggle[state]{},
		stdaddons.LogView[state]{Buffer: logs.NewBuffer(5)}, picker("Pick", folders(t, 1), new([]string)), own,
	}
	seen := map[string]bool{}
	for i, row := range rows {
		for _, a := range row.Addons() {
			o, ok := a.(dashygotui.Option[state])
			if v, view := a.(dashygotui.View[state]); view && v.Row.Label != "" {
				o, ok = v.Row, true
			}
			if !ok {
				continue
			}
			if !strings.HasSuffix(o.Help, ".") || strings.Count(o.Help, ".") != 1 || seen[o.Help] {
				t.Errorf("%s: the help is %q", o.Label, o.Help)
			}
			seen[o.Help] = true
			if i == len(rows)-1 && o.Help != own.Help {
				t.Errorf("the author's help became %q", o.Help)
			}
		}
	}
	if len(seen) != len(rows) {
		t.Errorf("%d of %d rows have a help", len(seen), len(rows))
	}
	d := dashtest.New(t, pickerConfig("xterm", stdaddons.ThemePicker[state]{}), 100, 40)
	d.Press("?")
	d.RequireContains("[1] Color Theme [Teal]", "Enter runs it.")
	if n := strings.Count(d.Screen(), "the look of the dashboard"); n != 2 { // on the page as well
		t.Errorf("it is there %d times:\n%s", n, d.Screen())
	}
}

// The dashboard's Find key opens the search of the picker, unless the picker has it itself.
func TestDirBrowserFindKey(t *testing.T) {
	for _, tt := range []struct {
		find  string
		opens bool
	}{{"/", true}, {"ctrl+f", true}, {"d", false}} {
		cfg := pickerConfig("xterm", picker("Pick", folders(t, 3), new([]string)))
		cfg.Keys = dashygotui.KeyMap{Find: key.NewBinding(key.WithKeys(tt.find))}
		d := dashtest.New(t, cfg, 100, 24)
		d.Press("enter", tt.find)
		if got := d.Contains("Search:"); got != tt.opens {
			t.Errorf("Find on %s opens the search: %v", tt.find, got)
		}
	}
}
