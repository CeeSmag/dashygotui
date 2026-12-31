package dashygotui_test

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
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

// cursorRow matches the number of the highlighted row.
var cursorRow = regexp.MustCompile(`❯\s*\[(\d+)\]`)

// selected returns the number of the highlighted row, or "" when none is.
func selected(d *dashtest.Driver) string {
	if m := cursorRow.FindStringSubmatch(d.Screen()); m != nil {
		return m[1]
	}
	return ""
}

// numbered is a panel of n rows that do nothing, numbered from first.
func numbered(first, n int) panelT {
	p := panelT{Title: fmt.Sprintf("From %d", first), Number: first}
	for i := range n {
		p.Items = append(p.Items, option{Label: fmt.Sprintf("Row %d", first+i), Run: noop})
	}
	return p
}

func TestNumberJumpPrefersAnExactNumber(t *testing.T) {
	t.Parallel()
	c := cfg{Map: dashygotui.Map[state]{Pages: []pageT{
		{ID: "low", Title: "Low", Panels: []panelT{numbered(1, 2)}},
		{ID: "teens", Title: "Teens", Panels: []panelT{numbered(19, 6)}},
		{ID: "thirties", Title: "Thirties", Panels: []panelT{numbered(30, 2)}},
		{ID: "late", Title: "Late", Panels: []panelT{numbered(35, 2)}},
	}}}
	tests := []struct {
		name  string
		page  int // how many times to press Tab first
		typed string
		want  string
	}{
		{name: "exact here", page: 0, typed: "2", want: "2"},
		{name: "exact elsewhere beats a prefix here", page: 1, typed: "1", want: "1"},
		{name: "exact elsewhere beats a prefix here, second row", page: 1, typed: "2", want: "2"},
		{name: "a longer number is reached by typing on", page: 1, typed: "19", want: "19"},
		{name: "a longer number is reached from another page", page: 0, typed: "24", want: "24"},
		{name: "prefix here beats a prefix elsewhere", page: 3, typed: "3", want: "35"},
		{name: "prefix elsewhere", page: 0, typed: "3", want: "30"},
		{name: "a digit that cannot continue starts afresh", page: 1, typed: "192", want: "2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dashtest.New(t, c, 120, 40)
			for range tt.page {
				d.Press("tab")
			}
			d.Type(tt.typed)
			if got := selected(d); got != tt.want {
				t.Errorf("typing %s selected [%s], want [%s]:\n%s", tt.typed, got, tt.want, d.Screen())
			}
			d.Press("esc")
			if strings.Contains(lastLine(d), "Row") {
				t.Errorf("the footer says %q", lastLine(d))
			}
		})
	}
}

func TestNumberJumpInAWindowPrefersAnExactNumber(t *testing.T) {
	t.Parallel()
	c := cfg{Map: dashygotui.Map[state]{Pages: []pageT{{Title: "Main", Panels: []panelT{
		{Title: "Rows", Number: 5, Items: []dashygotui.Addon[state]{
			pageT{Title: "Window", Panels: []panelT{numbered(19, 2), numbered(1, 2)}},
		}},
	}}}}}
	d := dashtest.New(t, c, 120, 40)
	d.Press("enter")
	d.Type("1")
	if got := selected(d); got != "1" {
		t.Errorf("typing 1 selected [%s], want [1]:\n%s", got, d.Screen())
	}
	d.Type("9")
	if got := selected(d); got != "19" {
		t.Errorf("typing 1 then 9 selected [%s], want [19]:\n%s", got, d.Screen())
	}
	d.Press("esc")
	d.Press("enter")
	d.Type("5") // the row that opened the window is not one of its rows
	d.RequireContains("No option [5]")
}

// A panel longer than its place shows the same rows after the focus has moved on.
func TestAPanelStaysWhereItIsWhenTheFocusMovesOn(t *testing.T) {
	t.Parallel()
	d := dashtest.New(t, cfg{Map: mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{numbered(1, 40), numbered(50, 2)}}}}}, 120, 20)
	d.Type("30")
	rows := func() string { return regexp.MustCompile(`Row \d+`).FindString(strings.Join(d.Lines()[3:], "")) }
	first := rows()
	d.Press("right")
	if got := selected(d); got != "50" {
		t.Fatalf("Right goes to [%s], want [50]", got)
	}
	d.RequireContains("Row 30")
	if got := rows(); got != first || got == "Row 1" {
		t.Errorf("the panel begins with %q once the focus has left it, and began with %q", got, first)
	}
	d.Press("left")
	if got := selected(d); got != "30" {
		t.Errorf("back in the panel the cursor is on [%s], want [30]", got)
	}
}

// Whatever is opened from a page or window, the user comes back to the row they were on.
func TestTheCursorIsWhereItWasOnTheWayBack(t *testing.T) {
	t.Parallel()
	inner := pageT{ID: "inner", Title: "Inner", Panels: []panelT{numbered(1, 9)}}
	outer := pageT{ID: "outer", Title: "Outer", Panels: []panelT{numbered(1, 5), {Title: "More", Number: 10, Items: []addonT{
		option{Label: "Plain", Run: noop}, inner,
		option{Label: "Away", Run: func(c *ctx) tea.Cmd { _ = c.GotoPage("second"); return nil }},
		option{Label: "Here", Run: func(c *ctx) tea.Cmd { _ = c.GotoPage("first"); return nil }},
	}}}}
	c := cfg{Map: mapT{
		Pages: []pageT{
			{ID: "first", Title: "First", Panels: []panelT{numbered(20, 3), {Title: "Windows", Number: 30, Items: []addonT{option{Label: "Plain", Run: noop}, outer}}}},
			{ID: "second", Title: "Second", Panels: []panelT{numbered(40, 3)}},
		},
		Views: []viewT{{ID: "text", Title: "Text", Body: func(*ctx, dashygotui.Size) []string { return []string{"words"} }}},
		Shortcuts: []dashygotui.Shortcut[state]{
			{Key: "v", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { _ = c.OpenView("text") }},
			{Key: "h", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { _ = c.GotoPage("first") }},
		},
	}}
	tests := []struct {
		name string
		keys []string // from the first page, with [31] "Outer" highlighted
		want string
	}{
		{"a window from a page", []string{"enter", "down", "esc"}, "31"},
		{"a window starts at its first row", []string{"enter"}, "1"},
		{"opened anew it does so again", []string{"enter", "down", "esc", "enter"}, "1"},
		{"a window from a window", []string{"enter", "1", "1", "enter", "down", "esc"}, "11"},
		{"its other panels too", []string{"enter", "down", "down", "right", "down", "enter", "esc", "left"}, "3"},
		{"a view from a window", []string{"enter", "4", "v", "esc"}, "4"},
		{"a view from a window from a window", []string{"enter", "1", "1", "enter", "7", "v", "esc"}, "7"},
		{"and on from there", []string{"enter", "1", "1", "enter", "7", "v", "esc", "esc", "esc"}, "31"},
		{"another tab from a window", []string{"enter", "1", "2", "enter", "tab"}, "31"},
		{"the tab itself from a window", []string{"enter", "1", "3", "enter"}, "31"},
		{"the tab itself from the tab", []string{"left", "down", "h"}, "21"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dashtest.New(t, c, 120, 40)
			d.Type("31")
			d.Press(tt.keys...)
			if got := selected(d); got != tt.want {
				t.Errorf("the cursor is on [%s], want [%s]:\n%s", got, tt.want, d.Screen())
			}
		})
	}
}

// A page has no rows while the terminal is too small for them. They come back with the
// cursor where it was, whatever the user did meanwhile.
func TestTheCursorOutlastsTheRows(t *testing.T) {
	t.Parallel()
	small := func(p pageT) pageT {
		p.Fallback = func(*ctx, dashygotui.Size) []string { return []string{"summary"} }
		p.FallbackBelow = dashygotui.Size{Rows: 15}
		return p
	}
	window := small(pageT{Title: "Window", Panels: []panelT{numbered(1, 9)}})
	c := cfg{Map: mapT{
		Pages: []pageT{
			small(pageT{ID: "first", Title: "First", Panels: []panelT{numbered(20, 9), {Title: "Windows", Number: 30, Items: []addonT{window}}}}),
			{ID: "second", Title: "Second", Panels: []panelT{numbered(40, 3)}},
		},
		Views:     []viewT{{ID: "text", Title: "Text", Body: func(*ctx, dashygotui.Size) []string { return []string{"words"} }}},
		Shortcuts: []dashygotui.Shortcut[state]{{Key: "v", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { _ = c.OpenView("text") }}},
	}}
	for _, tt := range []struct {
		name          string
		before, small []string // the keys before the terminal is small, and while it is
		want          string
	}{
		{"on a page", []string{"2", "6"}, nil, "26"},
		{"after moving", []string{"2", "6"}, []string{"down", "right", "home"}, "26"},
		{"after another page", []string{"2", "6"}, []string{"tab", "tab"}, "26"},
		{"after a view", []string{"2", "6"}, []string{"v", "esc"}, "26"},
		{"in a window", []string{"3", "0", "enter", "7"}, []string{"v", "esc"}, "7"},
		{"behind a window", []string{"3", "0", "enter", "7"}, []string{"esc"}, "30"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dashtest.New(t, c, 120, 40)
			d.Press(tt.before...)
			d.Resize(120, 14)
			d.Press(tt.small...)
			d.RequireContains("summary")
			d.Resize(120, 40)
			if got := selected(d); got != tt.want {
				t.Errorf("the cursor is on [%s], want [%s]:\n%s", got, tt.want, d.Screen())
			}
		})
	}
}

// smallSizes are known sizes at which only the "too small" notice is drawn.
var smallSizes = [][2]int{{39, 10}, {40, 9}, {30, 8}, {1, 1}}

func TestKeysDoNothingOnATooSmallTerminal(t *testing.T) {
	t.Parallel()
	for _, sz := range smallSizes {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			record := func(name string) func(*ctx) { return func(*ctx) { f.log = append(f.log, name) } }
			f.reg.Add(
				dashygotui.Hotkey[state]{Key: "s", Item: option{Label: "Stop Server", Do: record("hotkey")}},
				dashygotui.Shortcut[state]{Key: "d", Do: record("shortcut")},
				dashygotui.Shortcut[state]{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Do: record("everywhere")},
			)
			f.cfg.OnUnboundKey = func(_ *ctx, key string) string { f.log = append(f.log, key); return "" }
			d := f.driver(120, 40)
			d.Press("tab")
			before := d.Screen()

			d.Resize(sz[0], sz[1])
			d.Press("s", "d", "ctrl+o", "enter", "space", "down", "tab", "2", "x", "+", "esc")
			if len(f.log) != 0 || d.Quit() {
				t.Errorf("ran %v (quit = %v) with nothing on screen", f.log, d.Quit())
			}
			d.Resize(120, 40)
			if got := d.Screen(); got != before {
				t.Errorf("the screen changed while the terminal was too small:\n%s\nbefore:\n%s", got, before)
			}
			d.Press("s") // and the keys work again
			if got := strings.Join(f.log, ","); got != "hotkey" {
				t.Errorf("log = %q, want hotkey", got)
			}
		})
	}
}

func TestQuitKeysQuitATooSmallTerminal(t *testing.T) {
	t.Parallel()
	places := []struct {
		name string
		open func(d *dashtest.Driver)
	}{
		{name: "page", open: func(*dashtest.Driver) {}},
		{name: "view", open: func(d *dashtest.Driver) { d.Press("v") }},
		{name: "pop-up", open: func(d *dashtest.Driver) { d.Press("p") }},
	}
	for _, place := range places {
		for _, quit := range []string{"q", "ctrl+q", "ctrl+c"} {
			t.Run(place.name+" "+quit, func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				f.reg.Add(
					plainView(f.reg, "diag"),
					dashygotui.Shortcut[state]{Key: "v", Opens: "diag"},
					dashygotui.Shortcut[state]{Key: "p", Do: func(c *ctx) { c.OpenModal(&stubModal{}) }},
					// Both of these open a pop-up, which nobody could see.
					dashygotui.Shortcut[state]{Key: "ctrl+q", Scope: dashygotui.ScopeEverywhere,
						Do: func(*ctx) { f.log = append(f.log, "shortcut") }},
				)
				f.cfg.OnForceQuit = func(*ctx) tea.Cmd { f.log = append(f.log, "OnForceQuit"); return nil }
				d := f.driver(120, 40)
				place.open(d)
				d.Resize(30, 8)
				d.Press(quit)
				if !d.Quit() || len(f.log) != 0 {
					t.Errorf("quit = %v, ran %v; want a plain quit", d.Quit(), f.log)
				}
			})
		}
	}
}

func TestGrowingATooSmallTerminalRestoresThePopUp(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.reg.Add(
		plainView(f.reg, "diag"),
		dashygotui.Shortcut[state]{Key: "v", Opens: "diag"},
		dashygotui.Shortcut[state]{Key: "ctrl+e", Scope: dashygotui.ScopeEverywhere,
			Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Edit[state]{Title: "Name"} }},
	)
	d := f.driver(120, 40)
	d.Press("v", "ctrl+e")
	d.Type("typed")
	before := d.Screen()
	d.RequireContains("Name", "typed")

	d.Resize(30, 8)
	d.Type("lost")
	d.Press("esc", "enter")
	d.Resize(120, 40)
	if got := d.Screen(); got != before {
		t.Errorf("the pop-up changed:\n%s\nbefore:\n%s", got, before)
	}
}

func TestKeysWorkBeforeTheSizeIsKnown(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.reg.Add(dashygotui.Hotkey[state]{Key: "s", Item: option{Label: "Start", Do: func(*ctx) { f.log = append(f.log, "start") }}})
	dash, err := dashygotui.New(f.cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	dash.Model(ctx).Update(dashtest.KeyPress("s")) // no WindowSizeMsg yet: 0x0 is unknown, not small
	if got := strings.Join(f.log, ","); got != "start" {
		t.Errorf("log = %q, want start", got)
	}
}

// login is a command for Context.Exec. The driver never runs it: it is in
// flight until FinishExec.
func login() *exec.Cmd { return &exec.Cmd{Path: "login", Args: []string{"login"}} }

func TestARowIsNotRunAgainWhileItsTaskIsRunning(t *testing.T) {
	t.Parallel()
	row := func() dashygotui.Hotkey[state] {
		return dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Restart",
			Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "restart") }}}
	}
	places := []struct {
		name string
		page pageT
		open []string
	}{
		{name: "page", page: pageT{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []dashygotui.Addon[state]{row()}}}}},
		{name: "window", open: []string{"enter"}, page: pageT{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []dashygotui.Addon[state]{
			pageT{Title: "Window", Panels: []panelT{{Title: "Tools", Items: []dashygotui.Addon[state]{row()}}}},
		}}}}},
	}
	for _, place := range places {
		for _, key := range []string{"enter", "space", "r"} {
			t.Run(place.name+" "+key, func(t *testing.T) {
				t.Parallel()
				d := dashtest.New(t, cfg{Map: dashygotui.Map[state]{Pages: []pageT{place.page}}}, 120, 30)
				d.Press(place.open...)
				d.Press(key, key)
				if got := len(d.Execs()); got != 1 {
					t.Fatalf("%d commands in flight after pressing %s twice, want 1", got, key)
				}
				d.RequireContains("Restart is still running.")
				d.Advance(time.Hour) // it is busy for as long as the task runs
				runtime.GC()
				d.Press(key)
				if got := len(d.Execs()); got != 1 {
					t.Fatalf("%d commands in flight after an hour, want 1", got)
				}

				d.FinishExec(nil)
				d.Press(key)
				if got := len(d.Execs()); got != 1 {
					t.Errorf("%d commands in flight, want 1: the row must run again once its task is over", got)
				}
			})
		}
	}
}

func TestARowIsBusyWhileRunTaskRuns(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	var d *dashtest.Driver
	runs := 0
	r.Add(dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Restart", Run: func(c *ctx) tea.Cmd {
		runs++
		return c.RunTask("restart", "Restarting...", func(context.Context) (string, error) {
			if runs < 5 { // the driver runs the task here, so a key pressed now is pressed while it runs
				runtime.GC()
				d.Press("r")
				d.RequireContains("Restart is still running.")
			}
			return "Restarted", nil
		})
	}}})
	d = dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("r")
	if runs != 1 {
		t.Errorf("runs = %d, want 1", runs)
	}
	d.RequireContains("Restarted")
	d.Press("r")
	if runs != 2 {
		t.Errorf("runs = %d, want 2: the task had ended", runs)
	}
}

func TestARowStaysBusyAcrossAChainedTask(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	starts := 0
	r.Add(
		dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Restart", Run: func(c *ctx) tea.Cmd {
			starts++
			return c.Exec(login(), "login")
		}}},
		dashygotui.Hotkey[state]{Key: "o", Item: option{Label: "Other", Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "other") }}},
	)
	r.OnResult(func(c *ctx, res dashygotui.TaskResult) (bool, tea.Cmd) {
		if res.Tag != "login" {
			return false, nil
		}
		return true, c.Exec(login(), "restart")
	})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("r")
	d.FinishExec(nil) // the login: the real task starts from the hook
	if got := len(d.Execs()); got != 1 {
		t.Fatalf("%d commands in flight, want the chained one", got)
	}
	d.Press("r")
	d.RequireContains("Restart is still running.")
	if starts != 1 {
		t.Errorf("the row ran %d times, want 1", starts)
	}
	d.Press("o") // another row is not blocked
	if got := len(d.Execs()); got != 2 {
		t.Errorf("%d commands in flight, want 2", got)
	}
	d.FinishExec(nil)
	d.Press("r")
	if starts != 2 {
		t.Errorf("the row ran %d times, want 2: both its tasks are over", starts)
	}
}

func TestOnlyARowsOwnTasksMakeItBusy(t *testing.T) {
	t.Parallel()
	run := func(c *ctx) tea.Cmd { return c.Exec(login(), "task") }
	confirm := func(*ctx) dashygotui.Modal[state] {
		return &modal.Confirm[state]{Title: "Sure?", Accept: "Yes", OnAccept: run}
	}
	tests := []struct {
		name string
		item dashygotui.Addon[state]
		keys []string // runs the task and returns to the page, once
	}{
		{name: "shortcut", item: dashygotui.Shortcut[state]{Key: "x", Run: run}, keys: []string{"x"}},
		{name: "a pop-up a Run row opened", item: dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Ask",
			Do: func(c *ctx) { c.OpenModal(confirm(c)) }}}, keys: []string{"x", "enter"}},
		{name: "a Modal row", item: dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Ask", Modal: confirm}},
			keys: []string{"x", "enter"}},
		{name: "the view a Run row opened", item: dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Show",
			Do: func(c *ctx) { _ = c.OpenView("busy") }}}, keys: []string{"x", "esc"}},
		{name: "the view an Opens row opened", item: dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Show", Opens: "busy"}},
			keys: []string{"x", "esc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := collect.New[state]()
			v := plainView(r, "busy")
			v.OnEnter = run
			r.Add(tt.item, v)
			d := dashtest.New(t, baseConfig(r), 120, 30)
			d.Press(tt.keys...)
			d.Press(tt.keys...)
			if got := len(d.Execs()); got != 2 {
				t.Errorf("%d commands in flight, want 2:\n%s", got, d.Screen())
			}
			d.RequireAbsent("still running")
		})
	}
}

// The pop-up, view or page a row opens shows what its task is doing, so the row
// must be able to open it again while the task runs, or hangs.
func TestARowThatOpensSomethingIsNotHeldByItsTask(t *testing.T) {
	t.Parallel()
	work := func(c *ctx) tea.Cmd { return c.Exec(login(), "work") }
	popUp := func(c *ctx) { c.OpenModal(&stubModal{}) }
	tests := []struct {
		name string
		run  func(c *ctx) tea.Cmd
		keys []string // runs the row and leaves what it opened
	}{
		{name: "pop-up, then task", keys: []string{"x", "esc"},
			run: func(c *ctx) tea.Cmd { popUp(c); return work(c) }},
		{name: "task, then pop-up", keys: []string{"x", "esc"},
			run: func(c *ctx) tea.Cmd { cmd := work(c); popUp(c); return cmd }},
		{name: "view", keys: []string{"x", "esc"},
			run: func(c *ctx) tea.Cmd { cmd := work(c); _ = c.OpenView("progress"); return cmd }},
		{name: "another page", keys: []string{"x", "tab"},
			run: func(c *ctx) tea.Cmd { cmd := work(c); c.GotoPage("theme"); return cmd }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := collect.New[state]()
			r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Log In", Run: tt.run}}, plainView(r, "progress"))
			d := dashtest.New(t, baseConfig(r), 120, 30)
			d.Press(tt.keys...)
			d.Press(tt.keys...)
			if got := len(d.Execs()); got != 2 {
				t.Errorf("%d tasks in flight, want 2:\n%s", got, d.Screen())
			}
			d.RequireAbsent("still running")
		})
	}
	t.Run("window left with Back", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		r.Add(dashygotui.Hotkey[state]{Key: "w", Item: pageT{Title: "Window", Panels: []panelT{{Title: "Tools", Items: []dashygotui.Addon[state]{
			option{Label: "Apply", Run: func(c *ctx) tea.Cmd { cmd := work(c); c.Back(); return cmd }},
		}}}}})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("w", "enter", "w", "enter")
		if got := len(d.Execs()); got != 2 {
			t.Errorf("%d tasks in flight, want 2:\n%s", got, d.Screen())
		}
	})
	t.Run("pop-up opened by a Result hook", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Log In",
			Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "first") }}})
		r.OnResult(func(c *ctx, res dashygotui.TaskResult) (bool, tea.Cmd) {
			if res.Tag != "first" {
				return false, nil
			}
			popUp(c)
			return true, work(c)
		})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x")
		d.FinishExec(nil)
		d.Press("esc", "x")
		if got := len(d.Execs()); got != 2 {
			t.Errorf("%d tasks in flight, want the one shown in the pop-up and the new one:\n%s", got, d.Screen())
		}
	})
}

func TestTheStillRunningHintEndsWithTheTask(t *testing.T) {
	t.Parallel()
	const hint = "Restart is still running."
	setup := func(t *testing.T, tasks int) *dashtest.Driver {
		r := collect.New[state]()
		r.Add(
			dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Restart", Run: func(c *ctx) tea.Cmd {
				var cmds []tea.Cmd
				for range tasks {
					cmds = append(cmds, c.Exec(login(), "restart"))
				}
				return tea.Batch(cmds...)
			}}},
			dashygotui.Shortcut[state]{Key: "f", Do: func(c *ctx) { c.Flash("something else") }},
		)
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("r", "r")
		d.RequireContains(hint)
		return d
	}
	t.Run("a result with no message", func(t *testing.T) {
		t.Parallel()
		d := setup(t, 1)
		d.FinishExec(nil)
		d.RequireAbsent(hint)
	})
	t.Run("a newer message stays", func(t *testing.T) {
		t.Parallel()
		d := setup(t, 1)
		d.Press("f")
		d.FinishExec(nil)
		d.RequireContains("something else")
	})
	t.Run("not before the row's last task", func(t *testing.T) {
		t.Parallel()
		d := setup(t, 2)
		d.FinishExec(nil)
		d.RequireContains(hint)
		d.FinishExec(nil)
		d.RequireAbsent(hint)
	})
}

// A command may wait its turn, in a tea.Sequence behind a slow one, for any time.
func TestARowIsBusyWhileItsCommandWaits(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	runs := 0
	r.Add(dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Restart", Run: func(c *ctx) tea.Cmd {
		runs++
		slow := func() tea.Msg { return nil }
		return tea.Sequence(slow, c.RunTask("restart", "", func(context.Context) (string, error) { return "", nil }))
	}}})
	m, start := newRaw(t, baseConfig(r))
	m.exec(start)
	waiting := m.send(dashtest.KeyPress("r"))
	m.advance(time.Hour)
	runtime.GC()
	_ = m.send(dashtest.KeyPress("r"))
	if runs != 1 {
		t.Errorf("runs = %d, want 1: the first task has yet to begin", runs)
	}
	runtime.KeepAlive(waiting)
}

// A task's command that never reaches the dashboard never ends, so it must not
// block its row for good.
func TestADroppedCommandDoesNotBlockItsRow(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	runs := 0
	r.Add(dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Forgets", Run: func(c *ctx) tea.Cmd {
		runs++
		_ = c.RunTask("lost", "", func(context.Context) (string, error) { return "", nil })
		return nil
	}}})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("r")
	runtime.GC() // nothing holds the command any more
	d.Press("r")
	if runs != 2 {
		t.Errorf("runs = %d, want 2", runs)
	}
}

// Two presses can arrive before the first one's command has begun to run, and
// one can arrive just ahead of the result.
func TestARowIsBusyFromThePressToTheResult(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	runs := 0
	r.Add(dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Restart", Run: func(c *ctx) tea.Cmd {
		runs++
		return c.RunTask("restart", "", func(context.Context) (string, error) { return "", nil })
	}}})
	m, start := newRaw(t, baseConfig(r))
	m.exec(start)
	first := m.send(dashtest.KeyPress("r"))
	_ = m.send(dashtest.KeyPress("r"))
	if runs != 1 {
		t.Fatalf("runs = %d, want 1: the first command is on its way", runs)
	}
	results := messages(first)
	runtime.GC()
	_ = m.send(dashtest.KeyPress("r"))
	if runs != 1 {
		t.Fatalf("runs = %d, want 1: the result is on its way", runs)
	}
	for _, msg := range results {
		m.exec(m.send(msg))
	}
	_ = m.send(dashtest.KeyPress("r"))
	if runs != 2 {
		t.Errorf("runs = %d, want 2: the first task is over", runs)
	}
}

func TestABusyRowShowsASpinnerInPlace(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		glyphs   dashygotui.GlyphMode
		spinners string
	}{
		{name: "unicode", glyphs: dashygotui.GlyphsUnicode, spinners: "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"},
		{name: "tty", glyphs: dashygotui.GlyphsTTY, spinners: `|/-\`},
	} {
		for _, cols := range []int{40, 60, 120} {
			t.Run(fmt.Sprintf("%s %d", tt.name, cols), func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				f.cfg.Glyphs = tt.glyphs
				f.reg.Row("actions", dashygotui.Hotkey[state]{Key: "r", Item: option{Label: "Reload", Note: "slow",
					Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "reload") }}})
				d := f.driver(cols, 30)
				d.Press("tab")
				idle := d.Lines()
				d.Press("r")
				if got := differences(idle, d.Lines()); len(got) != 1 || !strings.Contains(tt.spinners, got[0]) {
					t.Fatalf("the busy row differs from the idle one by %q, want one spinner glyph:\n%s", got, d.Screen())
				}
				row := rowWith(t, d, "Reload")
				if w := text.Width(row); w != cols {
					t.Errorf("the busy row is %d cells wide, want %d: %q", w, cols, row)
				}
				d.Tick()
				if next := rowWith(t, d, "Reload"); next == row {
					t.Errorf("the spinner does not move: %q", row)
				}
				d.FinishExec(nil)
				if got := differences(idle, d.Lines()); len(got) != 0 {
					t.Errorf("the row still differs by %q after its task ended:\n%s", got, d.Screen())
				}
			})
		}
	}
}

// differences returns the characters of the body rows of b that a does not
// have in the same place. The header and the footer, which move on their own,
// are left out.
func differences(a, b []string) []string {
	var out []string
	for i := 1; i < min(len(a), len(b))-1; i++ {
		ra, rb := []rune(a[i]), []rune(b[i])
		for j := range min(len(ra), len(rb)) {
			if ra[j] != rb[j] {
				out = append(out, string(rb[j]))
			}
		}
	}
	return out
}

// A pop-up opened by the first result must not free a row whose other task is
// still running.
func TestAResultPopUpDoesNotFreeARowThatIsStillWorking(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Apply",
		Run: func(c *ctx) tea.Cmd { return tea.Batch(c.Exec(login(), "one"), c.Exec(login(), "two")) }}})
	r.OnResult(func(c *ctx, _ dashygotui.TaskResult) (bool, tea.Cmd) {
		c.OpenModal(&stubModal{})
		return true, nil
	})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("x")
	d.FinishExec(nil)
	d.Press("esc", "x")
	if got := len(d.Execs()); got != 1 {
		t.Fatalf("%d tasks in flight, want only the second:\n%s", got, d.Screen())
	}
	d.RequireContains("Apply is still running.")
	d.FinishExec(nil)
	d.Press("esc", "x")
	if got := len(d.Execs()); got != 2 {
		t.Errorf("%d tasks in flight, want 2 new ones now that both have ended:\n%s", got, d.Screen())
	}
}
