package stdaddons_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/store"
)

// dirTree makes a directory tree under a new temporary directory. A name ending
// in "/" is a directory, any other a file of three bytes.
func dirTree(t *testing.T, paths ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, p := range paths {
		full := filepath.Join(root, p)
		dir := filepath.Dir(full)
		if strings.HasSuffix(p, "/") {
			dir = full
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if dir != full {
			if err := os.WriteFile(full, []byte("abc"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

// picker is a DirBrowser labelled label that starts at root and appends what is
// chosen to picked.
func picker(label, root string, picked *[]string) stdaddons.DirBrowser[state] {
	return stdaddons.DirBrowser[state]{
		Label: label,
		ID:    label,
		Start: func(*dashygotui.Context[state]) string { return root },
		OnSelect: func(_ *dashygotui.Context[state], path string) tea.Cmd {
			*picked = append(*picked, path)
			return nil
		},
	}
}

func pickerConfig(term string, items ...dashygotui.Addon[state]) dashygotui.Config[state] {
	return dashygotui.Config[state]{
		Title:  "T",
		Store:  store.NewMemory(),
		Getenv: func(k string) string { return map[string]string{"TERM": term}[k] },
		Map: dashygotui.Map[state]{Pages: []dashygotui.Page[state]{{ID: "p", Title: "Page",
			Panels: []dashygotui.Panel[state]{{Title: "Folders", Items: items}}}}},
		Poll: func(context.Context) (state, error) { return state{}, nil },
	}
}

// The row says how the choice stands, and goes by the browser's ID.
func TestDirBrowserRow(t *testing.T) {
	b := picker("folder", t.TempDir(), new([]string))
	b.Label = "Choose Folder"
	b.Status = func(state) dashygotui.Status { return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Not set"} }
	c := pickerConfig("xterm", b)
	c.Map.Shortcuts = []dashygotui.Shortcut[state]{
		{Key: "r", Do: func(c *dashygotui.Context[state]) { c.Flash("First " + c.RowRef("folder")) }},
		{Key: "o", Run: func(c *dashygotui.Context[state]) tea.Cmd { return c.RunRow("folder") }},
	}
	d := dashtest.New(t, c, 80, 24)
	d.RequireContains("[✗ Not set]")
	d.Press("r")
	d.RequireContains("First [1] Choose Folder")
	d.Press("o")
	d.RequireContains("Space  select")
}

func TestDirBrowserSearchThenSpaceSelects(t *testing.T) {
	root := dirTree(t, "alpha/", "backup/jan/", "music/", "zoo/")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 80, 24)
	d.Press("enter")
	d.RequireContains("alpha/", "backup/", "music/", "zoo/", "Space  select", "q  close")

	d.Press("ctrl+s")
	d.Type("backup")
	d.RequireContains("Search: backup", "backup/", "Ctrl+S, Space")
	d.RequireAbsent("alpha/", "music/", "zoo/", "Space  select")

	d.Press("ctrl+s") // leaves search, keeps the filter
	d.RequireContains("backup/", "Space  select")
	d.RequireAbsent("Search:", "alpha/")
	if len(picked) != 0 {
		t.Fatalf("selected too early: %q", picked)
	}
	d.Press("space")
	if want := filepath.Join(root, "backup"); len(picked) != 1 || picked[0] != want {
		t.Fatalf("OnSelect got %q, want [%q]", picked, want)
	}
	d.RequireContains("Folders") // the view has closed
	d.RequireAbsent("backup/")
}

func TestDirBrowserCtrlEnterSelects(t *testing.T) {
	root := dirTree(t, "alpha/", "backup/")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 80, 24)
	d.Press("enter", "ctrl+enter")  // from the list
	d.Press("enter", "ctrl+s", "b") // and while searching
	d.Send(tea.KeyPressMsg{Text: "ctrl+enter"})
	want := []string{filepath.Join(root, "alpha"), filepath.Join(root, "backup")}
	if fmt.Sprint(picked) != fmt.Sprint(want) {
		t.Fatalf("OnSelect got %q, want %q", picked, want)
	}
}

func TestDirBrowserQCloses(t *testing.T) {
	root := dirTree(t, "alpha/", "quotes/")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 80, 24)
	d.Press("enter", "ctrl+s", "q") // while searching, q types
	d.RequireContains("Search: q", "quotes/")
	d.RequireAbsent("alpha/")
	d.Press("esc", "q")
	d.RequireContains("Folders")
	d.RequireAbsent("quotes/")
	if d.Quit() || len(picked) != 0 {
		t.Errorf("q must only close the view: quit=%v picked=%q", d.Quit(), picked)
	}
}

// Space opens the row as well, so the Space that opened the picker, tapped twice
// or held down, must not go on to select what happens to be highlighted.
func TestDirBrowserSpaceThatOpenedItDoesNotSelect(t *testing.T) {
	const (
		tap    = 120 * time.Millisecond
		delay  = 660 * time.Millisecond // X11's default before a held key repeats
		repeat = 30 * time.Millisecond
	)
	tests := []struct {
		name  string
		drive func(d *dashtest.Driver)
		want  string // the directory selected, or "" when the picker is still open
	}{
		{"double tap", func(d *dashtest.Driver) {
			d.Press("space")
			d.Advance(tap)
			d.Press("space")
		}, ""},
		{"two events at once", func(d *dashtest.Driver) { d.Press("space", "space") }, ""},
		{"long hold", func(d *dashtest.Driver) {
			d.Press("space")
			d.Advance(delay)
			for range 200 {
				d.Press("space")
				d.Advance(repeat)
			}
		}, ""},
		{"long hold, then a deliberate Space", func(d *dashtest.Driver) {
			d.Press("space")
			d.Advance(delay)
			for range 200 {
				d.Press("space")
				d.Advance(repeat)
			}
			d.Advance(time.Second)
			d.Press("space")
		}, "alpha"},
		{"after a pause", func(d *dashtest.Driver) {
			d.Press("space")
			d.Advance(time.Second)
			d.Press("space")
		}, "alpha"},
		{"right after moving", func(d *dashtest.Driver) { d.Press("space", "down", "space") }, "beta"},
		{"moving after a double tap", func(d *dashtest.Driver) { d.Press("space", "space", "down", "space") }, "beta"},
		{"opened with Enter", func(d *dashtest.Driver) { d.Press("enter", "space") }, ""},
		{"entered again", func(d *dashtest.Driver) {
			d.Press("space", "down", "q")
			d.Advance(time.Minute)
			d.Press("space", "space")
		}, ""},
		{"entered again, after a pause", func(d *dashtest.Driver) {
			d.Press("space", "space", "q", "space")
			d.Advance(time.Second)
			d.Press("space")
		}, "alpha"},
		// Enter opens directories and never selects, however long it is held.
		{"Enter held", func(d *dashtest.Driver) {
			for range 20 {
				d.Press("enter")
				d.Advance(repeat)
			}
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := dirTree(t, "alpha/in/", "beta/")
			var picked []string
			d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 80, 24)
			tt.drive(d)
			if tt.want == "" {
				if len(picked) != 0 {
					t.Fatalf("selected %q", picked)
				}
				d.RequireContains("Keys", "q  close") // the picker is still open
				return
			}
			if want := filepath.Join(root, tt.want); len(picked) != 1 || picked[0] != want {
				t.Fatalf("OnSelect got %q, want [%q]", picked, want)
			}
		})
	}
}

// Whatever the application binds, q closes the picker, as the key panel says,
// and so does a Quit or Back key that the picker has no use for.
func TestDirBrowserClosesWhateverIsBound(t *testing.T) {
	bind := func(quit, back string) dashygotui.KeyMap {
		return dashygotui.KeyMap{Quit: key.NewBinding(key.WithKeys(quit)), Back: key.NewBinding(key.WithKeys(back))}
	}
	tests := []struct {
		name  string
		keys  dashygotui.KeyMap
		press string
		open  bool // the picker keeps the key for itself, and stays open
	}{
		{"q, by default", dashygotui.KeyMap{}, "q", false},
		{"esc, by default", dashygotui.KeyMap{}, "esc", false},
		{"q, bound to nothing", bind("f10", "ctrl+g"), "q", false},
		{"q, with letters and Backspace bound", bind("x", "backspace"), "q", false},
		{"another Quit key", bind("f10", "ctrl+g"), "f10", false},
		{"another Back key", bind("f10", "ctrl+g"), "ctrl+g", false},
		{"a Quit key that jumps", bind("x", "backspace"), "x", true},
		{"a Back key that goes to the parent", bind("x", "backspace"), "backspace", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := dirTree(t, "alpha/", "xylo/")
			var picked []string
			cfg := pickerConfig("xterm", picker("Pick", root, &picked))
			cfg.Keys = tt.keys
			d := dashtest.New(t, cfg, 80, 24)
			d.Press("enter")
			d.RequireContains("alpha/", "q  close")
			d.Press(tt.press)
			if open := d.Contains("q  close"); open != tt.open {
				t.Errorf("%s: picker open = %v, want %v\n%s", tt.press, open, tt.open, d.Screen())
			}
			if d.Quit() || len(picked) != 0 {
				t.Errorf("%s must do no more than close the view: quit=%v picked=%q", tt.press, d.Quit(), picked)
			}
		})
	}
}

// loop drives a dashboard one command at a time, where a dashtest.Driver runs
// every command to its end: it shows the screens in between.
type loop struct {
	d    *dashtest.Driver
	cmds []tea.Cmd
}

func (l *loop) send(msg tea.Msg) {
	_, cmd := l.d.Model().Update(msg)
	if cmd != nil {
		l.cmds = append(l.cmds, cmd)
	}
}

func (l *loop) press(keys ...string) {
	for _, k := range keys {
		l.send(dashtest.KeyPress(k))
	}
}

// next runs the oldest waiting command and returns its message without sending
// it, or nil when no command is waiting.
func (l *loop) next() tea.Msg {
	for len(l.cmds) > 0 {
		cmd := l.cmds[0]
		l.cmds = l.cmds[1:]
		switch msg := cmd().(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range msg {
				if c != nil {
					l.cmds = append(l.cmds, c)
				}
			}
		default:
			return msg
		}
	}
	return nil
}

// step runs the oldest waiting command and sends its message, and reports false
// when there is none.
func (l *loop) step() bool {
	msg := l.next()
	if msg != nil {
		l.send(msg)
	}
	return msg != nil
}

// settle runs every command there is, and those they lead to.
func (l *loop) settle() {
	for l.step() {
	}
}

// counts is a row of the listing as the user reads it: "alpha/ 1 3 B".
func counts(d *dashtest.Driver, name string) string {
	row := regexp.MustCompile(regexp.QuoteMeta(name) + `/\s+(\S+)\s+(\.\.\.|-|\S+ [KMGTP]?B\+?)\s`).FindStringSubmatch(d.Screen())
	if row == nil {
		return "no row " + name
	}
	return row[1] + ", " + row[2]
}

func TestDirBrowserListsBeforeCounting(t *testing.T) {
	root := dirTree(t, "alpha/f", "beta/f", "beta/sub/g", ".hid/f")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 100, 24)
	l := &loop{d: d}
	want := func(when, alpha, beta string) {
		t.Helper()
		if a, b := counts(d, "alpha"), counts(d, "beta"); a != alpha || b != beta {
			t.Fatalf("%s: alpha %q and beta %q, want %q and %q\n%s", when, a, b, alpha, beta, d.Screen())
		}
	}
	l.press("enter")
	want("on opening", "..., ...", "..., ...")
	l.press("down") // a key press must not start a second walk
	if len(l.cmds) != 1 {
		t.Fatalf("%d commands are waiting, want the one walk", len(l.cmds))
	}
	want("before the walk", "..., ...", "..., ...")
	l.settle()
	want("counted", "1, 3 B", "2, 6 B")

	l.press("ctrl+h") // the hidden directory is counted once it shows
	if got := counts(d, ".hid"); got != "..., ..." {
		t.Fatalf("hidden directory shows %q", got)
	}
	l.step()
	if got := counts(d, ".hid"); got != "1, 3 B" {
		t.Fatalf("hidden directory shows %q", got)
	}

	l.press("enter", "left") // going back does not count again
	want("back from a subdirectory", "1, 3 B", "2, 6 B")
}

func TestDirBrowserStopsCounting(t *testing.T) {
	root := dirTree(t, "alpha/in/f", "beta/f")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 100, 24)
	l := &loop{d: d}

	l.press("enter", "enter") // into alpha while alpha itself is being counted
	if len(l.cmds) != 1 {
		t.Fatalf("%d commands are waiting, want only the walk in flight", len(l.cmds))
	}
	l.step() // the stale walk ends, and the walk of the new listing starts
	if got := counts(d, "in"); got != "..., ..." {
		t.Fatalf("a stale result was shown: %q", got)
	}
	l.step()
	if got := counts(d, "in"); got != "1, 3 B" {
		t.Fatalf("in/ shows %q", got)
	}

	l.press("left", "q") // leave the view with a walk in flight
	l.step()
	if l.step() {
		t.Fatal("still counting after the view closed")
	}
	l.press("enter")
	if got := counts(d, "alpha"); got != "..., ..." {
		t.Fatalf("closing the view did not cancel the walk: alpha %q", got)
	}
	l.settle()
	if a, b := counts(d, "alpha"), counts(d, "beta"); a != "1, 3 B" || b != "1, 3 B" {
		t.Fatalf("reopened: alpha %q, beta %q", a, b)
	}
}

func TestDirBrowsersKeepTheirResultsApart(t *testing.T) {
	one := dirTree(t, "same/a", ".hid/")
	two := dirTree(t, "same/a", "same/b")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("One", one, &picked), picker("Two", two, &picked)), 100, 24)
	l := &loop{d: d}
	l.press("enter")
	result := l.next()
	l.press("ctrl+h") // One has more to count by the time its result arrives
	l.send(result)
	l.press("down")
	if len(l.cmds) != 1 {
		t.Fatalf("%d walks are in flight in One, want 1: Two took part in its result", len(l.cmds))
	}
	l.press("q", "down", "enter") // One's walk is still in flight when Two opens
	d.RequireContains("Two", "same/")
	l.step()
	if got := counts(d, "same"); got != "..., ..." {
		t.Fatalf("Two shows One's result: %q", got)
	}
	l.settle()
	if got := counts(d, "same"); got != "2, 6 B" {
		t.Fatalf("Two shows %q", got)
	}
}

func TestDirBrowserCreatesAFolderWhileCounting(t *testing.T) {
	root := dirTree(t, "alpha/f", "beta/f")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 100, 24)
	l := &loop{d: d}
	l.press("enter", "ctrl+d", "n", "e", "w", "enter")
	l.settle()
	for name, want := range map[string]string{"alpha": "1, 3 B", "beta": "1, 3 B", "new": "0, 0 B"} {
		if got := counts(d, name); got != want {
			t.Errorf("%s shows %q, want %q", name, got, want)
		}
	}
	l.press("space")
	if want := filepath.Join(root, "new"); len(picked) != 1 || picked[0] != want {
		t.Errorf("OnSelect got %q, want the new folder %q", picked, want)
	}
}

// Every line of the key panel fits, down to the narrowest panel that is drawn.
func TestDirBrowserKeyPanelFits(t *testing.T) {
	root := dirTree(t, "a/", ".b/")
	for _, term := range []string{"xterm", "linux"} {
		var picked []string
		d := dashtest.New(t, pickerConfig(term, picker("Pick", root, &picked)), 80, 24)
		d.Press("enter", "ctrl+h")
		for _, mode := range []string{"list", "search", "filter kept"} {
			switch mode {
			case "search":
				d.Press("ctrl+s", "a")
			case "filter kept":
				d.Press("ctrl+s")
				d.RequireContains("Esc  clear")
			}
			for _, cols := range []int{40, 72, 76, 80, 96, 100, 120} {
				d.Resize(cols, 24)
				d.RequireContains("Space", "select")
				for _, line := range d.Lines() {
					// A row of the two panels: "", list, " ", keys, "".
					if cells := strings.Split(line, "│"); len(cells) == 5 && strings.ContainsAny(cells[3], "…~") {
						t.Errorf("%s %d columns, %s: cut off: %q", term, cols, mode, line)
					}
				}
			}
		}
	}
}

// A Space that does nothing says why, so tapping it again and again is no riddle.
func TestDirBrowserSaysWhySpaceDoesNothing(t *testing.T) {
	const hint = "Wait a second, then Space selects."
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", dirTree(t, "alpha/"), &picked)), 80, 24)
	d.Press("enter")
	d.RequireAbsent(hint)
	d.Press("space")
	d.RequireContains(hint)
	d.Advance(time.Second)
	d.Press("space")
	if len(picked) != 1 {
		t.Errorf("selected %q, want one directory", picked)
	}
}

func TestDirBrowserSearchTakesAPaste(t *testing.T) {
	root := dirTree(t, "alpha/", "my photos/", "beta/")
	var picked []string
	d := dashtest.New(t, pickerConfig("xterm", picker("Pick", root, &picked)), 120, 30)
	paste := func(text string) { d.Send(tea.PasteMsg{Content: text}) }
	d.Press("enter")
	d.RequireContains("alpha", "my photos")
	before := d.Screen()
	for _, text := range []string{"q", "b", "\n", " ", "enter"} { // no keys while nobody searches
		paste(text)
		if d.Screen() != before {
			t.Fatalf("pasting %q did something:\n%s", text, d.Screen())
		}
	}
	d.Press("ctrl+s")
	d.Type("m")
	paste("y ph\u200boto\n")
	d.RequireContains("Search: my photo", "my photos")
	d.RequireAbsent("alpha")
	paste(strings.Repeat("x", 100_000)) // no name is so long
	d.Press("esc", "ctrl+s", "ctrl+d")
	d.RequireContains("New Directory")
	paste("new\n")
	d.RequireContains("› new")
	d.Press("esc")
	d.RequireContains("alpha", "my photos") // the field took it, not the search
	if len(picked) != 0 {
		t.Errorf("picked %q", picked)
	}
}

// A question can be put before the chosen folder is used. No goes back to the folders, where
// the user was.
func TestDirBrowserAsksFirst(t *testing.T) {
	root := dirTree(t, "films/", "photos/")
	var picked []string
	p := picker("Folder", root, &picked)
	p.Ask = func(_ *dashygotui.Context[state], path string) dashygotui.Modal[state] {
		if filepath.Base(path) == "films" {
			return nil // nothing to ask about this one
		}
		return &modal.Confirm[state]{Title: "Use " + filepath.Base(path) + "?"}
	}
	d := dashtest.New(t, pickerConfig("", p), 100, 30)
	d.Press("enter", "down", "space")
	d.RequireContains("Use photos?", "films")
	d.Press("esc")
	d.RequireContains("films")
	d.RequireAbsent("Use photos?", "[1] Folder")
	if len(picked) > 0 {
		t.Fatalf("picked %q, but the answer was no", picked)
	}
	d.Press("space", "enter")
	d.RequireContains("[1] Folder")
	d.Press("enter", "down", "up", "space")
	d.RequireContains("[1] Folder")
	if want := []string{filepath.Join(root, "photos"), filepath.Join(root, "films")}; !slices.Equal(picked, want) {
		t.Errorf("picked %q, want %q", picked, want)
	}
}

// Without a Label there is no row: another row, a pop-up say, opens it by its ID.
func TestDirBrowserWithoutARow(t *testing.T) {
	root := dirTree(t, "films/")
	var picked []string
	p := picker("", root, &picked)
	p.ID, p.Title = "folder", "Another Folder"
	choose := dashygotui.Option[state]{Label: "Choose", Modal: func(*dashygotui.Context[state]) dashygotui.Modal[state] {
		return &modal.Choice[state]{Title: "Where?", Items: []modal.Item{{Label: "Here"}, {Label: "Another folder..."}},
			OnSelect: func(c *dashygotui.Context[state], i int) tea.Cmd {
				if err := c.OpenView("folder"); i != 1 || err != nil {
					t.Errorf("item %d: %v", i, err)
				}
				return nil
			}}
	}}
	d := dashtest.New(t, pickerConfig("", choose, p, dashygotui.Option[state]{Label: "Next", Do: func(*dashygotui.Context[state]) {}}), 100, 30)
	d.RequireContains("[1] Choose", "[2] Next")
	d.RequireAbsent("Another Folder")
	d.Press("enter", "2", "enter")
	d.RequireContains("Another Folder", "films")
	d.Press("down", "space")
	if len(picked) != 1 {
		t.Errorf("picked %q", picked)
	}

	p.Title = ""
	if _, err := dashygotui.New(pickerConfig("", p)); err == nil || !strings.Contains(err.Error(), "stdaddons.DirBrowser has no Label, and no Title to be opened without a row") {
		t.Errorf("error = %v", err)
	}
}
