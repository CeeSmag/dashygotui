package dashygotui_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

type (
	viewT     = dashygotui.View[state]
	shortcutT = dashygotui.Shortcut[state]
	hotkeyT   = dashygotui.Hotkey[state]
)

func textView(id, title string) viewT {
	return viewT{ID: id, Title: title, Body: func(*ctx, dashygotui.Size) []string { return []string{"the body of " + title} }}
}

// everywhere is a key that works wherever the user is.
func everywhere(key string, run func(*ctx) tea.Cmd) shortcutT {
	return shortcutT{Key: key, Scope: dashygotui.ScopeEverywhere, Run: run}
}

// runs is a key that runs the row called id, wherever the user is.
func runs(key, id string) shortcutT {
	return everywhere(key, func(c *ctx) tea.Cmd { return c.RunRow(id) })
}

// rowsMap has rows in every kind of place: on two tabs, behind a key, in a window, and in
// two windows inside that one, each with a row that opens the other.
func rowsMap(keys ...shortcutT) mapT {
	window := func(id, title string, items ...addonT) pageT {
		return pageT{ID: id, Title: title, Panels: []panelT{{Title: "Rows", Items: items}}}
	}
	named := func(id, label string) option { return option{ID: id, Label: label, Run: noop} }
	restart := option{ID: "restart", Label: "Restart", Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "restart") }}
	proxy := window("proxy window", "", named("port", "Port"), option{Label: "See DNS", Opens: "dns"})
	proxy.Row = option{ID: "proxy", Label: "Proxy"} // a subpage, which gives its row a name in its own file
	return mapT{
		Pages: []pageT{
			{ID: "main", Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{
				option{Label: "Backup", Run: noop},
				hotkeyT{Key: "r", Item: restart},
				window("network", "Network",
					named("address", "Address"),
					proxy,
					window("dns", "DNS", named("server", "Server"), option{Label: "See Network", Opens: "network"}, option{Label: "See Proxy", Opens: "proxy window"}),
					option{Label: "Its Log", Opens: "log"}),
				textView("log", "Log"),
				stdaddons.DirBrowser[state]{Label: "Folder", ID: "folder"},
			}}}},
			{ID: "more", Title: "More", Panels: []panelT{{Title: "Rows", Number: 10, Items: []addonT{named("update", "Update")}}}},
		},
		Views:     []viewT{textView("hidden", "Hidden Notes")},
		Shortcuts: append(keys, shortcutT{Key: "h", Opens: "hidden"}),
	}
}

// Where there is no Context a text names a row as {row:its ID}: in a status, and in what a task says.
// It reads as RowRef writes it, for the user where they are. A name that nothing has stays as it is.
func TestARowNamedWithoutAContext(t *testing.T) {
	t.Parallel()
	const says, want = "Saved. To use it: {row:restart}. Or {row:address}, {row:Log}, {row:nope}", "Saved. To use it: [2] Restart. Or [3] Network > [1] Address, Log, {row:nope}"
	pages := func(m mapT) mapT { m.Pages[1].ID, m.Pages[1].Title = "Log", "Log"; return m } // called as its ID is
	task := func(msg string, err error) func(*ctx) tea.Cmd {
		return func(c *ctx) tea.Cmd {
			return c.RunTask("t", "", func(context.Context) (string, error) { return msg, err })
		}
	}
	for name, key := range map[string]shortcutT{
		"the message of a task": everywhere("z", task(says, nil)),
		"the error of a task":   everywhere("z", task("", errors.New(says))),
		"a message":             {Key: "z", Do: func(c *ctx) { c.Flash(says) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := dashtest.New(t, dashygotui.Config[state]{Map: pages(rowsMap(key))}, 140, 30)
			d.Press("z")
			d.RequireContains(want)
			d.Press("!")
			if n := strings.Count(d.Screen(), want); n != 2 { // in the list, and still in the footer
				t.Errorf("it is on screen %d times, want 2:\n%s", n, d.Screen())
			}
		})
	}

	t.Run("in a window it says how to get there", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, dashygotui.Config[state]{Map: rowsMap(everywhere("z", task(says, nil)))}, 140, 30)
		d.Press("3", "enter", "z")
		d.RequireContains("To use it: Main > [2] Restart. Or [1] Address")
	})

	t.Run("a then and a hook get the words the user reads", func(t *testing.T) {
		t.Parallel()
		broken := errors.New("broken")
		d := dashtest.New(t, dashygotui.Config[state]{Map: rowsMap(everywhere("z", func(c *ctx) tea.Cmd {
			return c.RunTask("t", "", func(context.Context) (string, error) { return "", fmt.Errorf("%w, see {row:restart}", broken) },
				func(_ *ctx, r dashygotui.TaskResult) tea.Cmd {
					if !errors.Is(r.Err, broken) || r.Err.Error() != "broken, see [2] Restart" {
						t.Errorf("then got %v", r.Err)
					}
					return nil
				})
		}))}, 140, 30)
		d.Press("z")
	})

	t.Run("a status", func(t *testing.T) {
		t.Parallel()
		stale := dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "Old, see {row:restart}"}
		m := rowsMap()
		m.Pages[1].Panels[0].Items = append(m.Pages[1].Panels[0].Items, option{Label: "Password", Run: noop, Status: func(state) dashygotui.Status { return stale }})
		m.Pages[1].Panels[0].Items = append(m.Pages[1].Panels[0].Items, option{Label: "Key", Run: noop, Status: func(state) dashygotui.Status {
			return dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "It was made so long ago that nobody knows, see {row:restart}"}
		}})
		m.Pages[1].Badge = func(c *ctx) string { return c.StatusBadge(stale) }
		d := dashtest.New(t, dashygotui.Config[state]{Map: m}, 140, 30)
		d.Press("tab")
		if n := strings.Count(d.Screen(), "[! Old, see [2] Restart]"); n != 2 { // on the tab and in the row
			t.Errorf("it is on screen %d times, want 2:\n%s", n, d.Screen())
		}
		d.Press("down", "?")
		d.RequireContains("[! Old, see [2] Restart]")
		d.Press("esc", "down", "?")
		d.Resize(40, 20) // over several lines
		d.RequireContains("so long ago", "[2] Restart")
		d.RequireAbsent("{row:")
	})
}

// A reference follows the map, and says how to get to a row whose number does not work
// from where the user is.
func TestRowRef(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		at   []string // the keys that lead to where the user is
		refs map[string]string
	}{
		{"on a tab", nil, map[string]string{
			"restart": "[2] Restart", // behind a hotkey
			"update":  "[10] Update", // on another tab, whose numbers work here too
			"network": "[3] Network", // a row that opens a window, by its ID
			"log":     "[4] Log",     // or a view: this row, not the one in the window
			"folder":  "[5] Folder",  // a ready-made row
			"address": "[3] Network > [1] Address",
			"proxy":   "[3] Network > [2] Proxy", // named by the row, not by the window
			"port":    "[3] Network > [2] Proxy > [1] Port",
			"server":  "[3] Network > [3] DNS > [1] Server",
			"hidden":  "Hidden Notes", // a view that no row opens
			"more":    "More",         // a tab
			"main":    "Main",
			"missing": "missing",
			"":        "",
		}},
		{"on another tab", []string{"tab"}, map[string]string{"restart": "[2] Restart", "update": "[10] Update"}},
		{"in a window", []string{"3", "enter"}, map[string]string{
			"address": "[1] Address",
			"restart": "Main > [2] Restart",
			"update":  "More > [10] Update",
			"network": "Main > [3] Network",
			"port":    "[2] Proxy > [1] Port",
			"log":     "[4] Its Log", // the row that is on screen
		}},
		{"in a window in a window", []string{"3", "enter", "3", "enter"}, map[string]string{
			"server":  "[1] Server",
			"address": "[2] See Network > [1] Address",
			"port":    "[3] See Proxy > [1] Port",
			"proxy":   "[2] See Network > [2] Proxy", // the row that has the ID, not one that opens the same
			"restart": "Main > [2] Restart",
		}},
		{"in a view", []string{"4", "enter"}, map[string]string{
			"restart": "Main > [2] Restart",
			"address": "Main > [3] Network > [1] Address",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			asked := false
			d := dashtest.New(t, cfg{Map: rowsMap(everywhere("f", func(c *ctx) tea.Cmd {
				asked = true
				for id, want := range tt.refs {
					if got := c.RowRef(id); got != want {
						t.Errorf("RowRef(%q) = %q, want %q", id, got, want)
					}
				}
				return nil
			}))}, 120, 30)
			d.Press(append(tt.at, "f")...)
			if !asked {
				t.Fatal("the key did not get there")
			}
		})
	}
}

// Whatever row RunRow names, it does what opening it does.
func TestRunRowDoesWhatOpeningTheRowDoes(t *testing.T) {
	t.Parallel()
	t.Run("work", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, cfg{Map: rowsMap(runs("g", "restart"))}, 120, 30)
		d.Press("tab", "g", "g") // twice, from another tab
		if n := len(d.Execs()); n != 1 {
			t.Fatalf("%d runs, want 1: the row is held while its task runs", n)
		}
		d.RequireContains("Restart is still running.", "Update") // the user stays where they are
		d.Press("tab", "r")
		if n := len(d.Execs()); n != 1 {
			t.Errorf("%d runs, want 1: the row itself refuses too", n)
		}
		d.FinishExec(nil)
		d.Press("3", "enter", "g") // from inside a window
		if n := len(d.Execs()); n != 1 {
			t.Errorf("%d runs, want 1 more once the first is over", n)
		}
		if row := rowWith(t, d, "Proxy"); !strings.Contains(row, "  [2]") {
			t.Errorf("the row with its number in the window is shown as busy: %q", row)
		}
		d.Press("esc")
		if row := rowWith(t, d, "Restart"); strings.Contains(row, "  [2]") {
			t.Errorf("the row is not shown as busy: %q", row)
		}
	})
	t.Run("a view", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, cfg{Map: rowsMap(runs("g", "log"))}, 120, 30)
		d.Press("g")
		d.RequireContains("the body of Log")
		d.Press("esc")
		d.RequireContains("Backup")
	})
	t.Run("a window, by the ID of its row", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, cfg{Map: rowsMap(runs("g", "proxy"))}, 120, 30)
		d.Press("g")
		d.RequireContains("Port", "See DNS")
	})
	t.Run("a view that no row opens", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, cfg{Map: rowsMap(runs("g", "hidden"))}, 120, 30)
		d.Press("3", "enter", "g")
		d.RequireContains("the body of Hidden Notes")
		d.Press("esc")
		d.RequireContains("Address", "Its Log") // back in the window
	})
	t.Run("a tab", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, cfg{Map: rowsMap(runs("g", "more"), runs("e", "main"))}, 120, 30)
		d.Press("3", "enter", "g") // from inside a window, which it leaves
		d.RequireContains("Update")
		d.Press("esc")
		d.RequireContains("Update")
		d.Press("e")
		d.RequireContains("Backup")
	})
	t.Run("a row that is not there", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, cfg{Map: rowsMap(runs("g", "nope"), runs("e", ""))}, 120, 30)
		d.Press("g")
		d.RequireContains(`no row "nope" is in the map`)
		d.Press("e")
		d.RequireContains(`no row "" is in the map`)
	})
	t.Run("a question first", func(t *testing.T) {
		t.Parallel()
		mp := rowsMap(runs("g", "erase"))
		erase := option{ID: "erase", Label: "Erase", Ask: sure, Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "erase") }}
		mp.Pages[1].Panels[0].Items = append(mp.Pages[1].Panels[0].Items, erase)
		d := dashtest.New(t, cfg{Map: mp}, 120, 30)
		d.Press("g", "esc")
		if n := len(d.Execs()); n != 0 {
			t.Fatal("it ran without a yes")
		}
		d.Press("g", "enter", "g") // the row is busy with what the yes started
		if n := len(d.Execs()); n != 1 {
			t.Fatalf("%d runs, want 1", n)
		}
		d.RequireContains("Erase is still running.")
	})
	t.Run("a ready-made setting", func(t *testing.T) {
		t.Parallel()
		mp := rowsMap(runs("g", "colour"), everywhere("f", func(c *ctx) tea.Cmd { c.Flash("See " + c.RowRef("colour")); return nil }))
		mp.Pages[1].Panels[0].Items = append(mp.Pages[1].Panels[0].Items, setting{})
		d := dashtest.New(t, cfg{Map: mp}, 120, 30)
		d.Press("f")
		d.RequireContains("See [11] Colour")
		d.Press("g")
		d.RequireContains("Pick a Colour")
	})
}

// sure is a question.
func sure(*ctx) dashygotui.Modal[state] {
	return &modal.Confirm[state]{Title: "Sure?", Accept: "Yes"}
}

// setting is a ready-made row: an addon that makes an option with an ID, and its pop-up.
type setting struct{}

func (setting) Addons() []addonT {
	return []addonT{option{ID: "colour", Label: "Colour", Modal: func(*ctx) dashygotui.Modal[state] {
		return &modal.Choice[state]{Title: "Pick a Colour", Items: []modal.Item{{Label: "red"}}}
	}}}
}

// What RunRow does over a pop-up, and in one that has closed itself: a question or
// pop-up of the row comes over what is still open, and a view takes its place.
func TestRunRowFromAPopUp(t *testing.T) {
	t.Parallel()
	start := func(t *testing.T, open func(*ctx) dashygotui.Modal[state]) *dashtest.Driver {
		mp := rowsMap()
		mp.Pages[1].Panels[0].Items = []addonT{
			hotkeyT{Key: "x", Item: option{Label: "Open", Modal: open}},
			option{ID: "erase", Label: "Erase", Ask: sure, Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "erase") }},
			setting{},
		}
		return dashtest.New(t, cfg{Map: mp}, 120, 30)
	}
	live := func(id string) func(*ctx) dashygotui.Modal[state] {
		return func(*ctx) dashygotui.Modal[state] {
			return &modal.Notice[state]{Title: "Live", Lines: []string{"text"}, Keys: func(*ctx) []shortcutT {
				return []shortcutT{{Key: "g", Label: "Go", Run: func(c *ctx) tea.Cmd { return c.RunRow(id) }}}
			}}
		}
	}
	t.Run("a question over an open one", func(t *testing.T) {
		t.Parallel()
		d := start(t, live("erase"))
		d.Press("x", "g")
		d.RequireContains("Sure?")
		d.Press("enter")
		d.RequireContains("Live") // still there
		if got := d.Execs(); !slices.Equal(got, []string{"login"}) {
			t.Fatalf("execs %q", got)
		}
		d.Press("g")
		d.RequireContains("Erase is still running.")
	})
	t.Run("a pop-up over an open one", func(t *testing.T) {
		t.Parallel()
		d := start(t, live("colour"))
		d.Press("x", "g")
		d.RequireContains("Pick a Colour")
		d.Press("esc")
		d.RequireContains("Live")
	})
	for id, want := range map[string]string{"log": "the body of Log", "hidden": "the body of Hidden Notes", "main": "Backup"} {
		t.Run("a place in place of an open one: "+id, func(t *testing.T) {
			t.Parallel()
			d := start(t, live(id))
			d.Press("x", "g")
			d.RequireContains(want)
			d.RequireAbsent("Live")
		})
	}
	accept := func(then func(*ctx) tea.Cmd) func(*ctx) dashygotui.Modal[state] {
		return func(*ctx) dashygotui.Modal[state] {
			return &modal.Choice[state]{Title: "The List", Items: []modal.Item{{Label: "one"}}, OnSelect: func(c *ctx, _ int) tea.Cmd {
				c.PushModal(&modal.Confirm[state]{Title: "Second", OnAccept: then})
				return nil
			}}
		}
	}
	t.Run("a question after one that has closed itself", func(t *testing.T) {
		t.Parallel()
		d := start(t, accept(func(c *ctx) tea.Cmd { return c.RunRow("erase") }))
		d.Press("x", "enter", "enter")
		d.RequireContains("Sure?")
		d.Press("esc") // it is the row's own: what was accepted does not come back
		d.RequireAbsent("Second", "The List")
	})
	t.Run("back to the list all the same", func(t *testing.T) {
		t.Parallel()
		d := start(t, accept(func(c *ctx) tea.Cmd {
			cmd := c.RunRow("restart")
			c.PopModal() // as an editor's OnSaved does, to return to what it was opened over
			return cmd
		}))
		d.Press("x", "enter", "enter")
		d.RequireContains("The List")
		if n := len(d.Execs()); n != 1 {
			t.Errorf("%d runs, want 1", n)
		}
	})
}

// A row that a then or a hook runs is busy itself, not the one whose task has ended, and
// nothing the user is typing is lost.
func TestRunRowFromAThenAndAHook(t *testing.T) {
	t.Parallel()
	work := func(tag string, then ...func(*ctx, dashygotui.TaskResult) tea.Cmd) func(*ctx) tea.Cmd {
		return func(c *ctx) tea.Cmd { return c.Exec(login(), tag, then...) }
	}
	next := func(id string) func(*ctx, dashygotui.TaskResult) tea.Cmd {
		return func(c *ctx, r dashygotui.TaskResult) tea.Cmd {
			if r.Err != nil {
				return nil
			}
			return c.RunRow(id)
		}
	}
	var runs atomic.Int32 // the subtests share the map's rows, not a dashboard
	start := func(t *testing.T, hooks ...dashygotui.Hook[state]) *dashtest.Driver {
		return dashtest.New(t, cfg{Map: mapT{Hooks: hooks, Pages: []pageT{{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{
			hotkeyT{Key: "a", Item: option{ID: "first", Label: "First", Run: work("first", next("second"))}},
			hotkeyT{Key: "s", Item: option{ID: "second", Label: "Second", Run: work("second")}},
			hotkeyT{Key: "c", Item: option{Label: "Asks After", Run: work("asks", next("erase"))}},
			option{ID: "erase", Label: "Erase", Ask: sure, Run: work("erase")},
			hotkeyT{Key: "v", Item: option{Label: "Shows After", Run: work("shows", next("log"))}},
			textView("log", "Log"),
			hotkeyT{Key: "e", Item: option{Label: "Edit", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Edit[state]{Title: "The Editor"} }}},
			hotkeyT{Key: "t", Item: option{ID: "try", Label: "Try", Run: work("try", func(c *ctx, r dashygotui.TaskResult) tea.Cmd {
				if runs.Add(1) < 3 && r.Err != nil {
					return c.RunRow("try")
				}
				return nil
			})}},
		}}}}}}}, 120, 30)
	}
	t.Run("then", func(t *testing.T) {
		t.Parallel()
		d := start(t)
		d.Press("a")
		d.FinishExec(nil)
		d.Press("s")
		d.RequireContains("Second is still running.")
		d.Press("a") // the first row is free again
		if n := len(d.Execs()); n != 2 {
			t.Errorf("%d in the terminal, want the second row's and the first's", n)
		}
	})
	t.Run("then runs its own row again", func(t *testing.T) {
		t.Parallel()
		d := start(t)
		d.Press("t")
		d.FinishExec(errors.New("no"))
		d.FinishExec(errors.New("no"))
		d.FinishExec(errors.New("no"))
		if n := len(d.Execs()); n != 0 || runs.Load() != 3 {
			t.Errorf("%d runs, %d in the terminal; want 3 and none", runs.Load(), n)
		}
	})
	t.Run("then, while the user types", func(t *testing.T) {
		t.Parallel()
		d := start(t)
		d.Press("c", "e")
		d.Type("typed")
		d.FinishExec(nil)
		d.RequireContains("Sure?")
		d.Press("esc")
		d.RequireContains("The Editor", "typed")
	})
	t.Run("then opens a view, while the user types", func(t *testing.T) {
		t.Parallel()
		d := start(t)
		d.Press("v", "e")
		d.Type("typed")
		d.FinishExec(nil)
		d.RequireContains("The Editor", "typed")
		d.Press("esc")
		d.RequireContains("the body of Log")
	})
	t.Run("a result hook", func(t *testing.T) {
		t.Parallel()
		d := start(t, dashygotui.Hook[state]{Result: func(c *ctx, r dashygotui.TaskResult) (bool, tea.Cmd) {
			if r.Tag != "second" {
				return false, nil
			}
			return true, c.RunRow("first")
		}})
		d.Press("s")
		d.FinishExec(nil)
		d.Press("a")
		d.RequireContains("First is still running.")
	})
	t.Run("a tick hook, again and again", func(t *testing.T) {
		t.Parallel()
		d := start(t, dashygotui.Hook[state]{Tick: func(c *ctx, _ time.Time) tea.Cmd { return c.RunRow("second") }})
		d.Tick()
		d.Tick()
		if n := len(d.Execs()); n != 1 {
			t.Errorf("%d runs, want 1", n)
		}
	})
}

// A row that runs another one is busy with it: both show the spinner, how far it is, and that it is
// still running when they are pressed again. So does a chain of them, and what the work starts in
// its turn. When the other one is run by itself, or after the end of the row's own work, only that
// is busy.
func TestARowThatRunsAnotherIsBusyWithIt(t *testing.T) {
	t.Parallel()
	sure := func(*ctx) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Sure?"} }
	for name, tt := range map[string]struct {
		start option // row 1
		menu  func(c *ctx) tea.Cmd
		keys  []string // to run it from row 2, or 3, or itself
		busy  string   // the rows that are
		after string   // those that are while what comes next is done
	}{
		"from the other":   {option{}, nil, []string{"2", "enter"}, "12", "12"},
		"over two":         {option{}, nil, []string{"3", "enter"}, "123", "123"},
		"by itself":        {option{}, nil, []string{"1", "enter"}, "1", "1"},
		"after a question": {option{Ask: sure}, nil, []string{"2", "enter", "enter"}, "12", "12"},
		"which opens more": {option{}, func(c *ctx) tea.Cmd {
			cmd := c.RunRow("start")
			c.PushModal(&modal.Notice[state]{Title: "Notes"})
			return cmd
		}, []string{"2", "enter", "esc"}, "1", "1"},
		"at the end of work": {option{}, func(c *ctx) tea.Cmd {
			return c.RunTask("before", "", ok, func(c *ctx, _ result) tea.Cmd { return c.RunRow("start") })
		}, []string{"2", "enter"}, "1", "1"}, // its own is over
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var d *dashtest.Driver
			looks := func(when, want string) {
				t.Helper()
				d.Tick()
				busy := ""
				for _, m := range regexp.MustCompile(`[^ ]\[(\d)\] `).FindAllStringSubmatch(d.Screen(), -1) {
					busy += m[1]
				}
				if percents := strings.Count(d.Screen(), "[50%]"); busy != want || percents != len(want) {
					t.Errorf("%s: rows %q are busy, and %d say how far it is, want %q\n%s", when, busy, percents, want, d.Screen())
				}
			}
			ran := 0
			half := func(when, want string) func(context.Context) (string, error) {
				return func(run context.Context) (string, error) {
					ran++
					logs.TaskOutput(run).Progress(1, 2)
					looks(when, want)
					for _, row := range want {
						d.Press(string(row), "enter")
						d.RequireContains(" is still running.")
					}
					return "", nil
				}
			}
			var pops []string // what a pop-up is in the way of is closed first
			if strings.HasSuffix(name, "more") {
				pops, tt.keys = []string{"esc"}, tt.keys[:2]
			}
			tt.start.ID, tt.start.Label = "start", "Start"
			tt.start.Run = func(c *ctx) tea.Cmd {
				first := half("at first", tt.busy)
				return c.RunTask("first", "", func(run context.Context) (string, error) { d.Press(pops...); return first(run) },
					func(c *ctx, _ result) tea.Cmd { return c.RunTask("then", "", half("then", tt.after)) })
			}
			menu := tt.menu
			if menu == nil {
				menu = runs("", "start").Run
			}
			d = dashtest.New(t, onePage(panelT{Title: "Rows", Items: []addonT{tt.start,
				option{ID: "menu", Label: "Menu", Run: menu}, option{Label: "Menu of Menus", Run: runs("", "menu").Run}}}), 80, 24)
			d.Press(tt.keys...)
			if ran != 2 {
				t.Errorf("%d works were done, want 2, each once", ran)
			}
			if d.Tick(); strings.Contains(d.Screen(), "[50%]") || strings.Contains(d.Screen(), "still running") {
				t.Errorf("when all is over:\n%s", d.Screen())
			}
		})
	}
}

// Two rows in two files that run each other must not run for ever.
func TestRowsThatRunEachOther(t *testing.T) {
	t.Parallel()
	var log []string
	row := func(id, label, other string) option {
		return option{ID: id, Label: label, Run: func(c *ctx) tea.Cmd {
			log = append(log, id)
			return c.RunRow(other)
		}}
	}
	d := dashtest.New(t, cfg{Map: mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{row("a", "Row A", "b"), row("b", "Row B", "a")}}}}}}}, 120, 30)
	d.Press("1", "enter")
	d.RequireContains("Row A is still running.")
	d.Press("1", "enter")
	if got := strings.Join(log, ""); got != "abab" {
		t.Errorf("ran %q, want each once for each press", got)
	}
}

func TestDuplicateRowIDIsAStartupError(t *testing.T) {
	t.Parallel()
	restart := option{Label: "Restart", ID: "same", Run: noop}
	windowWith := func(id string, items ...addonT) pageT {
		return pageT{ID: id, Title: "Window", Panels: []panelT{{Title: "Inside", Items: items}}}
	}
	tests := []struct {
		name  string
		items []addonT
		views []viewT
		want  string // "" for none
	}{
		{"two rows", []addonT{restart, option{Label: "Again", ID: "same", Run: noop}}, nil,
			`Main > Rows > row 2: option "Again" reuses ID "same" (first used at Main > Rows > row 1)`},
		{"three rows", []addonT{restart, option{Label: "Again", ID: "same", Run: noop}, option{Label: "And again", ID: "same", Run: noop}}, nil,
			`Main > Rows > row 3: option "And again" reuses ID "same" (first used at Main > Rows > row 1)`},
		{"a row in a window", []addonT{restart, windowWith("w", option{Label: "Again", ID: "same", Run: noop})}, nil,
			`option "Again" reuses ID "same" (first used at Main > Rows > row 1)`},
		{"a view placed before", []addonT{textView("same", "View"), restart}, nil,
			`Main > Rows > row 2: option "Restart" reuses ID "same" (first used at Main > Rows > row 1)`},
		{"a view placed later", []addonT{restart, textView("same", "View")}, nil,
			`Main > Rows > row 2: view "same" reuses the ID of a row (first used at Main > Rows > row 1)`},
		{"a view without a row", []addonT{restart}, []viewT{textView("same", "View")},
			`option "Restart" reuses ID "same" (first used at Map.Views[0])`},
		{"a window placed later", []addonT{restart, windowWith("same", validOption("x"))}, nil,
			`Main > Rows > row 2: view "same" reuses the ID of a row (first used at Main > Rows > row 1)`},
		{"a row in the window of that name", []addonT{windowWith("same", restart)}, nil,
			`view "same" reuses the ID of a row (first used at Main > Rows > Window > Inside > row 1)`},
		{"a ready-made view placed later", []addonT{restart, stdaddons.DirBrowser[state]{Label: "Folder", ID: "same"}}, nil,
			`view "same" reuses the ID of a row`},
		{"a view and its own row", []addonT{viewT{ID: "same", Title: "View", Body: textView("", "").Body, Row: option{ID: "same"}}}, nil, ""},
		{"a window and its own row", []addonT{pageT{ID: "same", Row: option{ID: "same", Label: "Window"}}}, nil, ""},
		{"a second row that opens the view", []addonT{textView("same", "View"), option{Label: "Again", Opens: "same"}}, nil, ""},
		{"no ID at all", []addonT{validOption("a"), validOption("b")}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := errText(t, cfg{Map: mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{{Title: "Rows", Items: tt.items}}}}, Views: tt.views}})
			if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
				t.Errorf("error %q, want %q", got, tt.want)
			}
		})
	}
}

// A tab has no row, so it has no name to give one either.
func TestARowWithOnlyAnIDIsARow(t *testing.T) {
	t.Parallel()
	got := errText(t, cfg{Map: mapT{Pages: []pageT{{Title: "Main", Row: option{ID: "main"}}}}})
	if !strings.Contains(got, "a tab has no row") {
		t.Errorf("error %q", got)
	}
	c := cfg{Map: mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{viewRow{}}}}}}}}
	dashtest.New(t, c, 80, 24).RequireContains("[1] Notes")
}

// viewRow is an addon whose view is its row, and says no more of it than its name.
type viewRow struct{}

func (viewRow) Addons() []addonT {
	v := textView("notes", "Notes")
	v.Row.ID = "the notes"
	return []addonT{v}
}

// The key that has brought the user to a window, a view or another page does nothing there for a
// moment: pressed twice, or held down, it would open a row that they have not seen. This holds for
// every way there.
func TestTheKeyThatOpenedAScreenOpensNothingInIt(t *testing.T) {
	const ms = time.Millisecond
	window := func(id, label string, items ...addonT) pageT {
		return pageT{ID: id, Row: option{Label: label}, Panels: []panelT{{Title: "In It", Items: items}}}
	}
	for name, way := range map[string]struct {
		keys []string // the last one gets there
		at   string   // the row that is highlighted there
	}{
		"a row":                    {[]string{"enter"}, "[1] Stop"},
		"a row, by Space":          {[]string{"space"}, "[1] Stop"},
		"a hotkey":                 {[]string{"w"}, "[1] Stop"},
		"a shortcut":               {[]string{"g"}, "[1] Stop"},
		"a pop-up that is closed":  {[]string{"2", "enter", "y"}, "[1] Stop"},
		"a row that goes to a tab": {[]string{"3", "enter"}, "[10] Far"},
		"a view that goes back":    {[]string{"4", "enter", "x"}, "[4] Card"},
		"a window in a window":     {[]string{"w", "2", "enter"}, "[1] Deep"},
	} {
		t.Run(name, func(t *testing.T) {
			var ran []string
			last := way.keys[len(way.keys)-1]
			// In each of these screens the key that led there would open the highlighted row.
			does := func(label string) addonT {
				return option{Label: label, Do: func(*ctx) { ran = append(ran, label) }}
			}
			card := textView("card", "Card")
			card.OnEnter = func(*ctx) tea.Cmd { ran = append(ran, "card"); return nil }
			card.Keys = func(c *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
				if msg.String() != "x" {
					return nil, false
				}
				c.Back()
				return nil, true
			}
			c := cfg{Map: mapT{Pages: []pageT{
				{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{
					hotkeyT{Key: "w", Item: window("window", "Window", does("Stop"), window("deep", "Deeper", does("Deep")))},
					option{Label: "Asks", Modal: func(*ctx) dashygotui.Modal[state] {
						return confirmPop("Go there?", func(c *ctx) tea.Cmd { return c.RunRow("window") })
					}},
					option{Label: "Go Far", Do: func(c *ctx) { c.GotoPage("far") }},
					card,
				}}}},
				{ID: "far", Title: "Far", Panels: []panelT{{Title: "Rows", Number: 10, Items: []addonT{does("Far")}}}},
			}, Shortcuts: []shortcutT{{Key: "g", Opens: "window"}}}}
			if last == "x" || last == "y" { // w and g belong to the map
				c.Keys.Select = bind("enter", "space", last)
			}
			start := func(again string, after ...time.Duration) *dashtest.Driver {
				d := dashtest.New(t, c, 100, 30)
				for _, k := range way.keys {
					d.Advance(3 * time.Second)
					d.Press(k)
				}
				d.RequireContains("❯ " + way.at)
				ran = nil
				for _, wait := range after {
					d.Advance(wait)
					d.Press(again)
				}
				return d
			}
			for how, after := range map[string][]time.Duration{
				"twice": {200 * ms}, "a little later": {690 * ms}, "held down": {600 * ms, 50 * ms, 50 * ms, 50 * ms},
			} {
				d := start(last, after...)
				if len(ran) > 0 {
					t.Errorf("%s: ran %q", how, ran)
				}
				d.RequireContains("❯ "+way.at, "One moment: this has only just appeared.")
			}
			if last != "w" && last != "g" {
				if start(last, 710*ms); len(ran) != 1 {
					t.Errorf("after a pause: ran %q", ran)
				}
			}
			other := map[bool]string{true: "space", false: "enter"}[last == "enter"]
			if start(other, 50*ms); len(ran) != 1 {
				t.Errorf("another key: ran %q", ran)
			}
		})
	}
}

// What leads out, or on to the next page, is never held back: the same key twice is two steps.
func TestKeysThatLeadOutAreNotHeldBack(t *testing.T) {
	for _, out := range []string{"esc", "q", "b"} {
		d := dashtest.New(t, cfg{Map: rowsMap()}, 120, 30)
		for _, k := range []string{"3", "enter", "3", "enter"} {
			d.Press(k)
			d.Advance(time.Second)
		}
		d.RequireContains(" │ DNS │ ")
		d.Press(out)
		d.Advance(50 * time.Millisecond)
		d.Press(out)
		d.RequireContains("[● Main]", "❯ [3] Network")
	}
	d := dashtest.New(t, cfg{Map: rowsMap()}, 120, 30)
	d.Advance(time.Second)
	d.Press("tab")
	d.Advance(50 * time.Millisecond)
	d.Press("tab")
	d.RequireContains("[● Main]")
	d.Press("1") // the tab with [10] is shown, and the next digit counts
	d.Advance(50 * time.Millisecond)
	d.Press("0")
	d.RequireContains("❯ [10] Update")

	// Nor when a view takes the key itself.
	m := mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{option{Label: "One", Opens: "one"}}}}}}}
	for id, next := range map[string]string{"one": "two", "two": ""} {
		v := textView(id, strings.ToUpper(id))
		v.Keys = func(c *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
			switch msg.String() {
			case "esc":
				c.Back()
			case "n":
				_ = c.OpenView(next)
			default:
				return nil, false
			}
			return nil, true
		}
		m.Views = append(m.Views, v)
	}
	d = dashtest.New(t, cfg{Map: m}, 120, 30)
	d.Press("enter", "n")
	d.RequireContains("the body of TWO")
	for range 2 {
		d.Advance(50 * time.Millisecond)
		d.Press("esc")
	}
	d.RequireContains("❯ [1] One")
}

// A page that comes on screen by itself, one after the other say, takes the key that was pressed
// last at once: that has not brought it.
func TestAPageThatComesByItselfTakesEveryKey(t *testing.T) {
	ran, turn := 0, false
	page := func(id string, number int) pageT {
		return pageT{ID: id, Title: id, Panels: []panelT{{Title: "Rows", Number: number, Items: []addonT{option{Label: "Count", Do: func(*ctx) { ran++ }}}}}}
	}
	d := dashtest.New(t, cfg{Map: mapT{Pages: []pageT{page("a", 10), page("b", 20)},
		Hooks: []dashygotui.Hook[state]{{Tick: func(c *ctx, _ time.Time) tea.Cmd {
			if turn {
				c.GotoPage("b")
			}
			turn = false
			return nil
		}}}}}, 100, 30)
	d.Press("enter")
	turn = true
	d.Advance(time.Second)
	d.RequireContains("❯ [20] Count")
	d.Advance(100 * time.Millisecond)
	d.Press("enter")
	if ran != 2 {
		t.Errorf("Enter has worked %d times of 2", ran)
	}
}
