package steps_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// The list begins the work of jobs, which the user has read about. Whatever any other kind
// of row does, it does because the user has pressed a key on it: the list opens it when
// that shows something, and otherwise stops there and says so.
func TestNothingIsDoneBehindTheUsersBack(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(folder+"/films", 0o755); err != nil {
		t.Fatal(err)
	}
	type kind struct {
		name   string
		make   func(m *machine, did func()) addon
		atOnce bool     // Enter does it, with nothing to see before
		mayAsk bool     // which only its turn tells
		shows  string   // what is on screen when the list has opened it
		accept []string // the keys that do it then
	}
	ask := func(*ctx) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Really Do It?"} }
	toggle := func(m *machine, did func()) stdaddons.Toggle[state] {
		return stdaddons.Toggle[state]{Label: "Row", Status: m.status("Row"), Get: func(s state) bool { return s.is["Row"] == good },
			Save: func(_ context.Context, _ state, on bool) (string, error) {
				did()
				m.is["Row"] = map[bool]dashygotui.Status{true: good, false: todo}[on]
				return "", nil
			}}
	}
	option := func(m *machine, did func()) row {
		return row{Label: "Row", Status: m.status("Row"), Do: func(*ctx) { did(); m.is["Row"] = good }}
	}
	save := func(m *machine, did func()) func(context.Context, state, string) (string, error) {
		return func(context.Context, state, string) (string, error) { did(); m.is["Row"] = good; return "", nil }
	}
	get := func(state) string { return "a" }
	kinds := []kind{
		{name: "a switch", atOnce: true, make: func(m *machine, did func()) addon { return toggle(m, did) }},
		{name: "a switch with a hotkey", atOnce: true, make: func(m *machine, did func()) addon {
			return dashygotui.Hotkey[state]{Key: "z", Item: toggle(m, did)}
		}},
		{name: "a switch that asks", atOnce: true, accept: []string{"enter"}, make: func(m *machine, did func()) addon {
			tog := toggle(m, did)
			tog.Ask = func(c *ctx, _ bool) dashygotui.Modal[state] { return ask(c) }
			return tog
		}},
		{name: "Do", atOnce: true, make: func(m *machine, did func()) addon { return option(m, did) }},
		{name: "Run", atOnce: true, make: func(m *machine, did func()) addon {
			o := option(m, did)
			do := o.Do
			o.Do, o.Run = nil, func(c *ctx) tea.Cmd { do(c); return nil }
			return o
		}},
		{name: "nothing to ask this time", atOnce: true, mayAsk: true, make: func(m *machine, did func()) addon {
			o := option(m, did)
			o.Ask = func(*ctx) dashygotui.Modal[state] { return nil }
			return o
		}},
		{name: "one of its own", atOnce: true, make: func(m *machine, did func()) addon { return two{option(m, did)} }},
		{name: "a question first", shows: "Really Do It?", accept: []string{"enter"}, make: func(m *machine, did func()) addon {
			o := option(m, did)
			o.Ask = ask
			return o
		}},
		{name: "an editor", shows: "Row ┌", accept: []string{"enter"}, make: func(m *machine, did func()) addon {
			return stdaddons.Text[state]{Label: "Row", Status: m.status("Row"), Get: get, Save: save(m, did)}
		}},
		{name: "a choice", shows: "The First", accept: []string{"enter"}, make: func(m *machine, did func()) addon {
			return stdaddons.Pick[state]{Label: "Row", Status: m.status("Row"), Items: []modal.Item{{Label: "The First"}}, Get: get, Save: save(m, did)}
		}},
		{name: "a folder", shows: "films", accept: []string{"down", "up", "space"}, make: func(m *machine, did func()) addon {
			return stdaddons.DirBrowser[state]{Label: "Row", Status: m.status("Row"), Start: func(*ctx) string { return folder },
				OnSelect: func(*ctx, string) tea.Cmd { did(); m.is["Row"] = good; return nil }}
		}},
		{name: "a view", shows: "the view", accept: []string{"z"}, make: func(m *machine, did func()) addon {
			return dashygotui.View[state]{Title: "V", Row: row{Label: "Row", Status: m.status("Row")},
				Body: func(*ctx, dashygotui.Size) []string { return []string{"the view"} },
				Keys: func(_ *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
					if msg.String() != "z" {
						return nil, false
					}
					did()
					m.is["Row"] = good
					return nil, true
				}}
		}},
		{name: "a window", shows: "Inside It", accept: []string{"enter"}, make: func(m *machine, did func()) addon {
			return dashygotui.Page[state]{Row: row{Label: "Row", Status: m.status("Row")}, Panels: []dashygotui.Panel[state]{{Title: "Inside It", Items: []addon{
				row{Label: "The Switch", Do: func(*ctx) { did(); m.is["Row"] = good }}}}}}
		}},
	}
	for _, k := range kinds {
		for _, place := range []string{"the first step", "after a job"} {
			t.Run(k.name+", "+place, func(t *testing.T) {
				m, times := newMachine(), 0
				items := []addon{k.make(m, func() { times++ })}
				if place == "after a job" {
					items = append([]addon{m.job("Tools")}, items...)
				}
				d := m.start(t, append(items, m.job("Server"))...)
				d.RequireContains(map[bool]string{true: "you do this one", false: "asks you"}[k.atOnce && !k.mayAsk])
				d.Press("enter")
				ticks(d, 5)
				if times > 0 {
					t.Fatalf("it was done, and nobody had pressed a key on it:\n%s", d.Screen())
				}
				if k.atOnce {
					d.RequireContains("needs you", "This one is yours to do: press Enter to do it.")
					requireFooter(t, d, "Do it")
					d.Press("enter")
				} else {
					d.RequireContains(k.shows)
				}
				d.Press(k.accept...)
				if times != 1 {
					t.Fatalf("it was done %d times:\n%s", times, d.Screen())
				}
				d.Press("esc") // back from a view or a window; it leaves the list otherwise
				if !strings.Contains(d.Screen(), "Steps ┌") {
					d.Type("1")
					d.Press("enter")
				}
				ticks(d, 3)
				if times != 1 || len(m.did) != len(items) { // the list went on
					t.Fatalf("done %d times, and the jobs %q:\n%s", times, m.did, d.Screen())
				}

				// Done is done: Enter on it undoes nothing.
				d.Press("home", "down")
				if place == "after a job" {
					d.Press("down")
				}
				if k.atOnce {
					if !k.mayAsk {
						d.RequireContains("Done. There is nothing to do here.")
					}
					d.Press("enter")
					requireFooter(t, d, "Row: Set. There is nothing to do.")
					ticks(d, 3)
				}
				if times != 1 || m.is["Row"] != good {
					t.Fatalf("Enter on a done step did it again, %d times", times)
				}
			})
		}
	}
}

// A second Enter, meant for something else or from a finger that stayed on the key, does
// not do a step that has just come on, nor undo one that was just done.
func TestASwitchIsNotDoneByAKeyOnItsWay(t *testing.T) {
	m, times := newMachine(), 0
	sw := stdaddons.Toggle[state]{Label: "Internet", Status: m.status("Internet"), Get: func(s state) bool { return s.is["Internet"] == good },
		Save: func(_ context.Context, _ state, on bool) (string, error) {
			times++
			m.is["Internet"] = map[bool]dashygotui.Status{true: good, false: todo}[on]
			return "", nil
		}}
	d := m.start(t, sw, m.job("Server"))
	d.Press("enter", "enter", "enter")
	requireFooter(t, d, "One moment: read this step first.")
	d.Advance(time.Second)
	d.Press("enter")
	if times != 0 {
		t.Fatal("the key that began the list has thrown the switch as well")
	}
	ticks(d, 3)
	m.down = errors.New("slow") // so its status does not show at once what was done
	d.Press("enter", "enter", "enter")
	if times != 1 {
		t.Fatalf("one press too many, and it was thrown %d times", times)
	}

	// Enter on the first line goes there, and does not throw it from afar.
	m, times = newMachine(), 0
	d = m.start(t, sw)
	m.is["Internet"] = todo
	ticks(d, 1)
	d.Press("enter", "home")
	ticks(d, 5)
	d.RequireContains("Internet is yours to do. Press Enter to go to it.")
	d.Press("enter")
	d.RequireContains("❯ [x] ! Internet")
	ticks(d, 3)
	if times != 0 {
		t.Fatal("it was thrown from the first line")
	}
}

// What the user has said about a step holds until it is done. From then on it is a step
// like the others, so that a check-up does not miss it, and nothing is ready that the list
// would still do.
func TestAChoiceEndsWithItsStep(t *testing.T) {
	m := newMachine()
	m.is["Extra"] = off
	d := m.start(t, m.job("Server"), m.job("Extra"))
	d.Press("end", "space")
	d.RequireContains("0/2 ready", "Do everything that is left (2)")
	d.Press("home", "enter")
	ticks(d, 4)
	d.RequireContains("2/2 ready", "Nothing is left to do")
	m.is["Extra"] = off
	ticks(d, 2)
	d.RequireContains("1/1 ready", "Nothing is left to do", "[ ] - Extra")

	m = newMachine()
	d = m.start(t, m.job("Server"), m.job("Tools"))
	d.Press("end", "space", "home") // left out, done from its own row, and broken later
	m.is["Tools"], m.is["Server"] = good, good
	ticks(d, 2)
	m.is["Tools"] = todo
	ticks(d, 2)
	d.RequireContains("1/2 ready", "Do everything that is left (1)", "[x] ✗ Tools")
}

// A step that failed where the user did not see it says why on its own row, before it is
// tried again. Read in the window, it does not say it twice.
func TestItsOwnRowSaysWhyFirst(t *testing.T) {
	for name, tt := range map[string]struct{ away, reads bool }{
		"seen as it failed": {}, "away": {away: true}, "away, and read in the window later": {away: true, reads: true},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine()
			m.fails["Tools"] = "no internet"
			d := m.start(t, m.job("Tools"))
			if tt.away {
				m.during["Tools"] = func() { d.Press("esc") }
			}
			d.Press("enter")
			ticks(d, 1)
			if tt.reads {
				d.Type("1")
				d.Press("enter")
				d.RequireContains("✗ no internet")
				ticks(d, 1)
			}
			if !tt.away || tt.reads {
				d.Press("esc")
			}
			d.Type("2")
			d.Press("enter")
			if tt.away && !tt.reads {
				d.RequireContains("no internet", "output of Tools", "Try again")
				m.requireDid(t, "Tools")
				d.Press("esc", "enter")
			}
			m.requireDid(t, "Tools", "Tools")
		})
	}
}

func TestLeavingWhileAStepWaits(t *testing.T) {
	m := newMachine()
	page := dashygotui.Page[state]{Row: row{Label: "Network", Status: m.status("Network")}, Panels: []dashygotui.Panel[state]{{Title: "Doors", Items: []addon{row{Label: "Door", Do: func(*ctx) {}}}}}}
	d := m.start(t, m.question("Name"), page)
	d.Press("enter", "esc", "esc")
	requireFooter(t, d, "Set Up waits for you: Name.")
	d.Type("1")
	d.Press("enter", "space")
	ticks(d, 3)
	d.Press("enter")
	d.RequireContains("Doors") // opening the step itself is not leaving
	if strings.Contains(footer(d), "waits") {
		t.Errorf("the footer is %q", footer(d))
	}
}

// A status that is only a value, such as the name of a branch, leaves nothing to do.
func TestAValueIsDone(t *testing.T) {
	m := newMachine()
	m.is["Branch"], m.is["Port"] = dashygotui.Status{Tone: dashygotui.ToneInfo, Text: "main"}, dashygotui.Status{Text: "8080"}
	d := m.start(t, m.question("Branch"), m.question("Port"), m.job("Server"))
	d.RequireContains("2/3 ready", "Do everything that is left (1)", "✓ Branch", "main", "8080")
}

// The step under way can be stopped in its pop-up too, and that ends the run as x does.
func TestAllItsOutput(t *testing.T) {
	m := newMachine()
	m.deaf = true
	d := dashtest.New(t, m.config(m.job("Tools"), m.job("Server")), 100, 30)
	m.during["Tools"] = func() {
		requireFooter(t, d, "[o] Output")
		d.Press("o")
		d.RequireContains("Working. You can close this", "output of Tools")
		d.Press("x")
		ticks(d, 1)
	}
	d.Press("enter")
	d.Press("esc")
	ticks(d, 5)
	m.requireDid(t, "Tools")
	d.Press("o")
	d.RequireContains("output of Tools", "[y] Copy")
}
