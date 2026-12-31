package steps_test

import (
	"context"
	"errors"
	"fmt"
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
				d.RequireContains(map[bool]string{true: "waits for you", false: "asks you"}[k.atOnce && !k.mayAsk])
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

	// Who presses it all the time gets it done as soon as it could be read. A key that is held down
	// does nothing, for as long as that lasts.
	for name, tt := range map[string]struct {
		every time.Duration
		done  time.Duration // when, 0 for never
	}{
		"twice a second":    {500 * time.Millisecond, 2 * time.Second},
		"once a second":     {time.Second, 2 * time.Second},
		"five times":        {200 * time.Millisecond, 2 * time.Second},
		"every three":       {3 * time.Second, 3 * time.Second},
		"held down":         {33 * time.Millisecond, 0},
		"held down, slowly": {100 * time.Millisecond, 0},
	} {
		m, times = newMachine(), 0
		d = m.start(t, sw)
		m.is["Internet"] = todo
		ticks(d, 1)
		d.Press("enter") // begins the list, and the switch comes on
		at := time.Duration(0)
		for at < 6*time.Second && times == 0 {
			at += tt.every
			d.Advance(tt.every)
			d.Press("enter")
		}
		if times == 0 {
			at = 0
		}
		if at != tt.done {
			t.Errorf("%s: it was thrown after %v, want %v", name, at, tt.done)
		}
		if tt.done == 0 { // and once it is let go of, a press is one again
			d.Advance(time.Second)
			d.Press("enter")
			if times != 1 {
				t.Errorf("%s: then a press throws it %d times, want once", name, times)
			}
		}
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

// Enter on the row that opens the window, pressed twice, does not start all that is left: nobody
// has read yet what that is.
func TestTheEnterThatOpenedTheWindowStartsNothing(t *testing.T) {
	m := newMachine()
	c := m.config(m.job("Tools"), m.job("Server"))
	c.StartView = nil
	d := dashtest.New(t, c, 100, 30)
	d.Advance(3 * time.Second)
	d.Press("enter")
	d.Advance(200 * time.Millisecond)
	d.Press("enter")
	d.RequireContains("Do everything that is left (2)")
	m.requireDid(t)
	d.Advance(time.Second)
	d.Press("enter")
	m.requireDid(t, "Tools")
}

// What doing everything will do is read to its end before Enter starts it, as a question is.
func TestAListIsReadBeforeItStarts(t *testing.T) {
	open := func(cols, rows, n int, change func(m *machine, jobs []jobs)) (*machine, *dashtest.Driver) {
		m := newMachine()
		all, items := make([]jobs, n), make([]addon, n)
		for i := range n {
			name := fmt.Sprintf("Step %d", i+1)
			all[i] = m.job(name)
			all[i].Changes = func(state) []string { return []string{"installs a package for it", "REMOVES the old " + name} }
		}
		if change != nil {
			change(m, all)
		}
		for i, j := range all {
			items[i] = j
		}
		return m, dashtest.New(t, m.config(items...), cols, rows)
	}
	started := func(m *machine) { t.Helper(); m.requireDid(t, "Step 1") }

	// A pane of 20 lines: the line above, six steps of three lines, and what follows does not count.
	m, d := open(80, 24, 6, nil)
	d.RequireContains("REMOVES the old Step 6", "PgDn: more")
	requireFooter(t, d, "[↵] Start")
	d.Press("enter")
	started(m)

	for _, size := range [][2]int{{40, 10}, {80, 24}} {
		m, d = open(size[0], size[1], 9, nil)
		requireFooter(t, d, "[↵] More")
		for i := 0; !d.Contains("REMOVES the old Step 9"); i++ {
			if d.Press("enter"); len(m.did) > 0 || i > 20 {
				t.Fatalf("begun %q, and the end was not on screen:\n%s", m.did, d.Screen())
			}
		}
		requireFooter(t, d, "[↵] Start")
		d.Press("pgup", "pgup")
		d.RequireAbsent("REMOVES the old Step 9")
		requireFooter(t, d, "[↵] Start") // it has been read
		d.Press("enter")
		started(m)
	}

	// Enter that is held down goes to the end, and does not start it.
	m, d = open(80, 24, 30, nil)
	for range 60 {
		d.Press("enter")
		d.Advance(40 * time.Millisecond)
	}
	d.RequireContains("REMOVES the old Step 30")
	m.requireDid(t)
	d.Advance(time.Second)
	d.Press("enter")
	started(m)

	// It holds in a smaller terminal, and until there is more to do or the window is opened again.
	m, d = open(80, 40, 7, func(m *machine, _ []jobs) { m.is["Step 7"] = off })
	requireFooter(t, d, "[↵] Start")
	d.Resize(80, 14)
	requireFooter(t, d, "[↵] Start")
	m.is["Step 2"] = good // less is no more
	ticks(d, 1)
	requireFooter(t, d, "[↵] Start")
	m.is["Step 7"] = todo
	ticks(d, 1)
	requireFooter(t, d, "[↵] More")
	d.Resize(80, 40)
	requireFooter(t, d, "[↵] Start")
	d.Resize(80, 14)
	d.Press("esc", "enter")
	requireFooter(t, d, "[↵] More")
	d.Press("enter")
	m.requireDid(t)

	// Going on after a stop, trying again and a single step are as they always were.
	m, d = open(80, 14, 9, nil)
	d.Press("pgdown", "pgdown", "pgdown")
	d.RequireContains("REMOVES the old Step 9") // which draws it, as a terminal does after every key
	d.Press("home")
	m.during["Step 1"] = func() { d.Press("x") }
	d.Press("enter")
	ticks(d, 1)
	started(m)
	d.Press("home")
	requireFooter(t, d, "[↵] Start")
	d.Press("enter")
	m.requireDid(t, "Step 1", "Step 1")

	_, d = open(80, 14, 9, func(m *machine, all []jobs) { all[0].Rights = m.admin("Step 1").Rights })
	d.Press("pgdown", "pgdown", "pgdown", "enter")
	d.FinishExec(errors.New("exit status 1"))
	d.RequireContains("the password was wrong")
	d.Press("home")
	requireFooter(t, d, "[↵] Start")
	d.Press("enter")
	if len(d.Execs()) != 1 {
		t.Error("Enter does not try again")
	}

	m, d = open(40, 10, 9, nil)
	d.Press("down")
	requireFooter(t, d, "[↵] Do it")
	d.Press("enter")
	started(m)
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

	d = newMachine().waiting(t) // and leaving by the search is like any other way
	d.Press("/")
	d.Type("write")
	d.Press("enter")
	d.RequireContains("❯ [4] Write")
	requireFooter(t, d, "Set Up waits for you: Name.")
}

// waiting is a list that waits for the user to name something, in its window.
func (m *machine) waiting(t *testing.T) *dashtest.Driver {
	d := m.start(t, m.question("Name"), m.job("Tools"))
	d.Press("enter", "esc")
	return d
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

// A step may offer a choice, the last of which opens the folders of the computer. They have no
// row of their own, and the list waits for the step until one is chosen there.
func TestAStepThatOpensTheFolders(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(folder+"/films", 0o755); err != nil {
		t.Fatal(err)
	}
	m := newMachine()
	step := row{Label: "Folder", Status: m.status("Folder"), Modal: func(*ctx) dashygotui.Modal[state] {
		return &modal.Choice[state]{Title: "Where?", Items: []modal.Item{{Label: "Another folder..."}}, OnSelect: func(c *ctx, _ int) tea.Cmd {
			_ = c.OpenView("folders") // it is in the map
			return nil
		}}
	}}
	folders := stdaddons.DirBrowser[state]{ID: "folders", Title: "Another Folder", Start: func(*ctx) string { return folder },
		OnSelect: func(*ctx, string) tea.Cmd { m.is["Folder"] = good; return nil }}
	cfg := m.config(step, m.job("Server"))
	panel := &cfg.Map.Pages[0].Panels[0]
	panel.Items = append(panel.Items, folders)
	d := dashtest.New(t, cfg, 120, 30)
	d.Press("enter")
	d.RequireContains("Where?")
	d.Press("enter")
	d.RequireContains("Another Folder", "films")
	ticks(d, 3)
	m.requireDid(t)
	d.Press("down", "space")
	d.Tick()
	ticks(d, 2)
	m.requireDid(t, "Server")
	d.RequireContains("Nothing is left to do")

	// Without a Label they are no step themselves: with one, and a Status, they are.
	l := list{ID: "s", Title: "S", Items: []addon{folders}}
	if _, err := dashygotui.New(dashygotui.Config[state]{Map: dashygotui.Map[state]{Pages: []dashygotui.Page[state]{
		{Title: "Home", Panels: []dashygotui.Panel[state]{{Title: "Rows", Items: []addon{l}}}}}}}); err == nil || !strings.Contains(err.Error(), "makes no row") {
		t.Errorf("error = %v", err)
	}
}
