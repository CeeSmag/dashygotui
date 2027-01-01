package steps_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/steps"
)

// machine is a computer that is set up. What is done to it shows in the next poll.
type machine struct {
	is      map[string]dashygotui.Status // how each step stands
	fails   map[string]string            // the works that fail, and why
	lame    map[string]bool              // the works that go well and change nothing
	during  map[string]func()            // called in the middle of a work
	deaf    bool                         // works do not listen when they are told to stop
	granted bool                         // the administrator has said yes
	down    error                        // why it cannot be looked at
	did     []string                     // the works that were begun
	copied  string                       // what was put on the clipboard
}

// state is what the poll saw of it.
type state struct {
	is map[string]dashygotui.Status
	m  *machine
}

type (
	ctx   = dashygotui.Context[state]
	addon = dashygotui.Addon[state]
	row   = dashygotui.Option[state]
	jobs  = stdaddons.Job[state]
	list  = steps.List[state]
)

var (
	todo = dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Not set"}
	good = dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Set"}
	off  = dashygotui.Status{Tone: dashygotui.ToneMuted, Text: "Off"}
)

func newMachine() *machine {
	return &machine{is: map[string]dashygotui.Status{}, fails: map[string]string{}, lame: map[string]bool{}, during: map[string]func(){}}
}

func (m *machine) status(name string) func(state) dashygotui.Status {
	if _, ok := m.is[name]; !ok {
		m.is[name] = todo
	}
	return func(s state) dashygotui.Status { return s.is[name] }
}

// job is a step that does something.
func (m *machine) job(name string) jobs {
	return jobs{Label: name, Status: m.status(name), Pending: "Doing " + name + "...", Work: func(run context.Context, _ state) (string, error) {
		m.did = append(m.did, name)
		fmt.Fprintln(logs.TaskOutput(run), "output of "+name)
		if f := m.during[name]; f != nil {
			delete(m.during, name)
			f()
		}
		switch {
		case run.Err() != nil && !m.deaf:
			return "", run.Err()
		case m.fails[name] != "":
			return "", errors.New(m.fails[name])
		case !m.lame[name]:
			m.is[name] = good
		}
		return name + " was done.", nil
	}}
}

// admin is a job that needs the administrator.
func (m *machine) admin(name string) jobs {
	j := m.job(name)
	j.Rights = func(run context.Context, _ state) error {
		if m.granted {
			return nil
		}
		return &dashygotui.RunFirst{Cmd: exec.CommandContext(run, "ask-password"), Refused: "the password was wrong"}
	}
	return j
}

// question is a step that asks the user, in an editor called "The <name>".
func (m *machine) question(name string) row {
	return row{Label: name, Status: m.status(name), Modal: func(*ctx) dashygotui.Modal[state] {
		return &modal.Edit[state]{Title: "The " + name, Initial: "x", Save: func(context.Context, string) (string, error) {
			m.is[name] = good
			return name + " is set.", nil
		}}
	}}
}

// config is a dashboard with the list on its first page, and a pop-up to type into on
// its second. It starts in the list's window.
func (m *machine) config(items ...addon) dashygotui.Config[state] {
	l := list{ID: "setup", Title: "Set Up", Items: items, Next: func(state) []string { return []string{"Open this:", "", "  http://192.0.2.1"} }}
	return dashygotui.Config[state]{Title: "App", StartView: []string{"setup"},
		Poll: func(context.Context) (state, error) { return state{maps.Clone(m.is), m}, m.down },
		Map: dashygotui.Map[state]{
			Hooks: []dashygotui.Hook[state]{{Msg: func(_ *ctx, msg tea.Msg) tea.Cmd {
				if s := fmt.Sprint(msg); strings.Contains(fmt.Sprintf("%T", msg), "lipboard") {
					m.copied = s
				}
				return nil
			}}},
			Pages: []dashygotui.Page[state]{
				{Title: "Home", Badge: l.Badge, Panels: []dashygotui.Panel[state]{{Title: "Steps to Do", Items: []addon{row{Label: "Lead Me", Opens: "setup"}, l}}}},
				{Title: "Other", Panels: []dashygotui.Panel[state]{{Title: "Other", Items: []addon{row{Label: "Write", Modal: func(*ctx) dashygotui.Modal[state] {
					return &modal.Edit[state]{Title: "A Note", Submit: func(*ctx, string) tea.Cmd { return nil }}
				}}}}}},
			}}}
}

// start opens the window for the items, wide enough for its sentences.
func (m *machine) start(t *testing.T, items ...addon) *dashtest.Driver {
	t.Helper()
	return dashtest.New(t, m.config(items...), 180, 40)
}

func (m *machine) requireDid(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(m.did, want) {
		t.Fatalf("the works begun are %q, want %q", m.did, want)
	}
}

// ticks lets n seconds go by.
func ticks(d *dashtest.Driver, n int) {
	for range n {
		d.Advance(time.Second)
	}
}

func footer(d *dashtest.Driver) string { return d.Lines()[len(d.Lines())-1] }

func requireFooter(t *testing.T, d *dashtest.Driver, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(footer(d), w) {
			t.Fatalf("the footer is %q, want %q in it:\n%s", footer(d), w, d.Screen())
		}
	}
}

// The window of a list shows how its jobs go. Their own pop-ups open by themselves only for a job that
// was started from its row, and not for a list, whose window the user has left.
func TestTheJobsOfAListOpenNoPopUp(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.job("Server"))
	m.during["Tools"] = func() {
		ticks(d, 3)
		d.RequireAbsent("You can close this window.")
		d.Press("esc") // to the page with their rows
	}
	m.during["Server"] = func() {
		ticks(d, 3)
		d.RequireContains("Steps to Do", "[0:03]")
		d.RequireAbsent("You can close this window.")
		d.Press("3", "enter")
		d.RequireContains("⠋ Doing Server...", "You can close this window.")
		d.Press("esc")
	}
	d.Press("enter")
	ticks(d, 3)
	m.requireDid(t, "Tools", "Server")

	m.is["Server"] = todo
	ticks(d, 2)
	m.during["Server"] = func() { ticks(d, 1); d.RequireContains("⠋ Doing Server...", "You can close this window.") }
	d.Press("3", "enter")
	m.requireDid(t, "Tools", "Server", "Server")
}

// Nor does one that the user has started in the window, by an answer: the list goes on without them.
func TestAStepWithAQuestionOpensNoPopUp(t *testing.T) {
	m := newMachine()
	wipe := m.job("Wipe")
	wipe.Ask = func(*ctx) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Really?"} }
	d := m.start(t, wipe, m.job("Server"))
	m.during["Wipe"] = func() { ticks(d, 3); d.RequireAbsent("You can close this window.") }
	d.Press("enter")
	d.RequireContains("Really?")
	d.Press("enter")
	ticks(d, 3)
	m.requireDid(t, "Wipe", "Server")
}

// What a step writes is shown without the secrets that the dashboard knows, in the window as well.
func TestTheWindowHidesSecrets(t *testing.T) {
	m := newMachine()
	password := m.question("Password")
	password.Modal = func(*ctx) dashygotui.Modal[state] {
		return &modal.Edit[state]{Title: "The Password", Secret: true, Initial: "hunter22", Save: func(context.Context, string) (string, error) {
			m.is["Password"] = good
			return "", nil
		}}
	}
	tools := m.job("Tools")
	work := tools.Work
	tools.Work = func(run context.Context, s state) (string, error) {
		fmt.Fprintln(logs.TaskOutput(run), "logged in with hunter22")
		return work(run, s)
	}
	d := m.start(t, password, tools)
	m.during["Tools"] = func() {
		d.RequireContains("logged in with ***")
		d.RequireAbsent("hunter22")
	}
	d.Press("enter", "enter")
	ticks(d, 3)
	m.requireDid(t, "Tools")
}

// The bar of a step fills in one colour: work that is nearly done is no reason to worry.
func TestTheBarOfAStep(t *testing.T) {
	m := newMachine()
	m.granted, m.is["Password"] = true, good
	d := m.start(t, m.home()...)
	full, seen := regexp.MustCompile(`\x1b\[[0-9;]*m■`), map[string]int{}
	m.during["Tools"] = func() {
		d.RequireContains("[" + strings.Repeat("■", 26) + strings.Repeat("□", 14) + "] 66%")
		for _, cell := range full.FindAllString(d.Raw(), -1) {
			seen[cell]++
		}
	}
	d.Press("enter")
	if len(seen) != 1 {
		t.Errorf("the cells of the bar have the styles %v, want one", seen)
	}
}

// --- a run ------------------------------------------------------------------

func TestEverythingInOrder(t *testing.T) {
	m := newMachine()
	m.is["Extra"], m.is["Done Before"] = off, good
	d := m.start(t, m.job("Tools"), m.job("Done Before"), m.question("Name"), m.job("Extra"), m.job("Server"))
	d.RequireContains("Do everything that is left (3)", "1/4 ready", "1. Tools", "2. Name", "asks you", "3. Server", "Left out: Extra")
	d.Press("enter")
	d.RequireContains("Checking that it took effect") // the work has ended, the poll is not in yet
	ticks(d, 1)
	d.RequireContains("The Name") // its turn: it opens by itself
	d.Press("enter")
	ticks(d, 1) // the status follows the work of Server too
	d.RequireContains("Step 4 of 4 is under way")
	ticks(d, 1)
	m.requireDid(t, "Tools", "Server")
	d.RequireContains("❯ Nothing is left to do", "What Is Next", "http://192.0.2.1", "Left out: Extra", "4/4 ready")
	d.Press("enter")
	requireFooter(t, d, "Nothing is left to do.")
}

func TestLeftOutAndTakenIn(t *testing.T) {
	m := newMachine()
	m.is["Extra"] = off
	d := m.start(t, m.job("Tools"), m.job("Server"), m.job("Extra"))
	d.Press("down", "space")
	d.RequireContains("❯ [ ] ✗ Tools", "Do everything that is left (1)", "Left out. Space includes it again.")
	d.Press("space", "end", "space")
	d.RequireContains("[x] ✗ Tools", "❯ [x] - Extra", "Do everything that is left (3)")
	m.is["Extra"] = todo // what the user said counts, whatever its status becomes
	ticks(d, 1)
	d.RequireContains("❯ [x] ✗ Extra")
	d.Press("up", "space", "home", "enter")
	ticks(d, 3)
	m.requireDid(t, "Tools", "Extra")
	d.RequireContains("The rest is left out (1)", "Everything else is done.", "Left out: Server", "2/2 ready, 1 left out")
	d.RequireAbsent("What Is Next")

	// Space says why it does nothing, too.
	for keys, says := range map[string]string{"home": "Space leaves one step out. Move to it first.", "end": "Extra is done already."} {
		d.Press(keys, "space")
		requireFooter(t, d, says)
	}
}

func TestAFailureStopsTheRunWhichThenGoesOnFromThere(t *testing.T) {
	m := newMachine()
	m.fails["Tools"] = "no internet"
	d := m.start(t, m.job("Tools"), m.job("Server"), m.job("Boot"))
	d.Press("enter")
	ticks(d, 2)
	m.requireDid(t, "Tools")
	d.RequireContains("✗ no internet", "output of Tools", "Enter tries again and goes on with the rest.", "0/3 ready, 1 failed", "✗ Tools   failed")

	d.Press("down", "enter") // one step by itself does not carry the run on
	ticks(d, 2)
	m.requireDid(t, "Tools", "Server")
	d.Press("up")
	delete(m.fails, "Tools")
	d.Press("enter")
	ticks(d, 3)
	m.requireDid(t, "Tools", "Server", "Tools", "Boot")
	d.RequireContains("Nothing is left to do")
}

func TestAFailedStepLeftOut(t *testing.T) {
	m := newMachine()
	m.fails["Tools"] = "no internet"
	d := m.start(t, m.job("Tools"), m.job("Server"))
	d.Press("enter", "space")
	d.RequireContains("Left out now. Enter on the first line does the rest.", "● 0/1 ready, 1 left out")
	d.Press("home", "enter")
	ticks(d, 2)
	m.requireDid(t, "Tools", "Server")
}

func TestStop(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.job("Server"))
	m.during["Tools"] = func() {
		requireFooter(t, d, "[x] Stop")
		d.Press("x")
		d.RequireContains("Stopping...")
		if strings.Contains(footer(d), "Stop") {
			t.Error("it is offered to stop what is stopping")
		}
	}
	d.Press("enter")
	ticks(d, 2)
	m.requireDid(t, "Tools")
	d.RequireContains("! stopped before it was done", "output of Tools", "Enter tries again. Space leaves it out.", "● 0/2 ready")

	// Work that ends well all the same is done, but x has ended the run.
	m.deaf = true
	m.during["Tools"] = func() { d.Press("x") }
	d.Press("home", "enter")
	ticks(d, 3)
	m.requireDid(t, "Tools", "Tools")
	d.RequireContains("1/2 ready", "Do everything that is left (1)")

	// It also stops the waiting for a status, and for the user.
	m.lame["Server"] = true
	d.Press("home", "enter")
	d.RequireContains("Checking that it took effect")
	d.Press("x")
	requireFooter(t, d, "Stopped. What is done stays done.")
	d.RequireAbsent("Checking")
	ticks(d, 20)
	d.RequireAbsent("failed")
}

func TestStopWhileItWaitsForTheUser(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.question("Name"), m.job("Server"))
	d.Press("enter", "esc", "x")
	requireFooter(t, d, "Stopped.")
	d.Press("enter", "enter") // the step alone
	ticks(d, 3)
	m.requireDid(t)
	d.RequireContains("1/2 ready")
}

// The status may be late, but not for ever, and a dashboard that refreshes slowly has
// looked twice before anything is said.
func TestTheStatusHasTimeToFollow(t *testing.T) {
	m := newMachine()
	m.lame["Server"] = true
	d := m.start(t, m.job("Server"), m.job("Boot"))
	d.Press("enter", "enter")
	requireFooter(t, d, "Server is under way. x stops it.") // and it is not done twice
	ticks(d, 8)
	d.RequireContains("Checking that it took effect")
	m.is["Server"] = good
	ticks(d, 2)
	m.requireDid(t, "Server", "Boot")

	m = newMachine()
	m.lame["Server"] = true
	d = m.start(t, m.job("Server"), m.job("Boot"))
	d.Press("enter")
	ticks(d, 12)
	d.RequireContains("✗ it ran without an error, but it still says: Not set", "1 failed")
	m.requireDid(t, "Server")

	m = newMachine()
	d = m.start(t, m.job("Server"), m.job("Boot"))
	m.during["Server"] = func() { m.down = errors.New("no answer") }
	d.Press("enter")
	ticks(d, 12)
	d.RequireContains("✗ it ran without an error, but the dashboard cannot see whether it worked: no answer")

	m = newMachine()
	m.lame["Server"] = true
	d = m.start(t, m.job("Server"), m.job("Boot"))
	d.Press("enter")
	m.is["Server"] = good // after the poll that the end of the work started
	d.Advance(time.Minute)
	d.RequireContains("Checking that it took effect") // which is all this first look can go by
	d.Advance(time.Minute)
	m.requireDid(t, "Server", "Boot")
}

// Two steps that undo each other do not keep a run going for ever.
func TestARunEnds(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Left"), m.job("Right"))
	m.during["Right"] = func() { m.is["Left"] = todo }
	d.Press("enter")
	ticks(d, 9)
	m.requireDid(t, "Left", "Right")
	d.RequireContains("Do everything that is left (1)", "1/2 ready")
}

func TestTwentyJobsWithoutAStatus(t *testing.T) {
	m := newMachine()
	items, want := make([]addon, 20), make([]string, 20)
	for i := range items {
		want[i] = fmt.Sprintf("Number %d", i+1)
		j := m.job(want[i])
		j.Status = nil
		items[i] = j
	}
	d := m.start(t, items...)
	d.RequireContains("Not done yet", "20. Number 20")
	d.Press("enter")
	ticks(d, 25)
	m.requireDid(t, want...)
	d.RequireContains("20/20 ready", "Nothing is left to do")
	d.Press("down")
	d.RequireContains("Done. Enter does it again.")
	d.Press("enter")
	ticks(d, 2)
	m.requireDid(t, append(want, "Number 1")...)
}

func TestOneStep(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"))
	d.RequireContains("Do everything that is left (1)", "0/1 ready")
	d.Press("down", "enter")
	requireFooter(t, d, "✓ Tools was done.") // by itself, it may say so
	ticks(d, 7)
	d.RequireContains("1/1 ready", "Done. There is nothing to do here.")
	d.Press("enter")
	requireFooter(t, d, "Tools: Set. There is nothing to do.")
	m.requireDid(t, "Tools")
}

// What is done to the machine is all there is to remember.
func TestAfterARestart(t *testing.T) {
	m := newMachine()
	items := []addon{m.job("Tools"), m.job("Server"), m.job("Boot")}
	d := m.start(t, items...)
	m.during["Server"] = func() { d.Press("ctrl+q", "x") }
	d.Press("enter")
	ticks(d, 1)
	if !d.Quit() {
		t.Fatal("it did not quit in the middle")
	}
	m.is["Server"] = todo
	again := m.start(t, items...)
	again.RequireContains("1/3 ready", "Do everything that is left (2)", "1. Server", "2. Boot")
}

// --- rights -----------------------------------------------------------------

// The password of the computer is asked for when the first job that needs it is next: after
// the questions, one of which may be for another password, and once.
func TestRightsAreAskedForWhenTheyAreNeeded(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.question("Password"), m.job("Tools"), m.admin("Server"), m.admin("Boot"))
	d.RequireContains("Before step 3 you may be asked for the administrator password of this computer, because that step changes the computer.",
		"for once. Nothing shows while you type it.")
	d.Press("enter")
	d.RequireContains("The Password")
	ticks(d, 5)
	if len(d.Execs()) > 0 {
		t.Fatal("asked for before the question was answered")
	}
	d.Press("enter")
	ticks(d, 2)
	m.requireDid(t, "Tools")
	if got := d.Execs(); !slices.Equal(got, []string{"ask-password"}) {
		t.Fatalf("Execs = %q, want the question once", got)
	}
	m.granted = true
	m.during["Server"] = func() { // which is under way, so nothing more is said of it
		d.Press("home")
		d.RequireContains("After that:", "1. Boot")
		d.RequireAbsent("administrator password")
		d.Press("end", "up")
		m.granted = false // they run out
	}
	d.FinishExec(nil)
	m.requireDid(t, "Tools", "Server")
	ticks(d, 1)
	if len(d.Execs()) != 1 {
		t.Fatal("rights that ran out are not asked for again")
	}
	d.FinishExec(errors.New("exit status 1"))
	d.RequireContains("! the password was wrong", "Enter tries again and goes on", "! 3/4 ready, 1 not allowed")

	m = newMachine() // rights that are there are not asked for, by the second job either
	d = m.start(t, m.admin("Server"), m.admin("Boot"))
	d.RequireContains("Before step 1 you may")
	d.Press("enter")
	m.granted = true
	d.FinishExec(nil)
	ticks(d, 2)
	m.requireDid(t, "Server", "Boot")
	if len(d.Execs()) > 0 {
		t.Error("asked for twice")
	}
}

func TestRightsRefused(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.question("Name"), m.admin("Server"), m.job("Boot"))
	d.Press("enter", "enter")
	ticks(d, 1)
	d.FinishExec(errors.New("exit status 1"))
	ticks(d, 10)
	m.requireDid(t)
	d.RequireContains("! the password was wrong", "Enter tries again and goes on with the rest. Space leaves it out.", "1/3 ready, 1 not allowed")
	m.granted = true
	d.Press("enter")
	ticks(d, 2)
	m.requireDid(t, "Server", "Boot")
	d.RequireContains("Nothing is left to do")
	if len(d.Execs()) > 0 {
		t.Error("rights that are there were asked for")
	}
}

func TestRightsThatCannotBeHad(t *testing.T) {
	m := newMachine()
	j := m.job("Server")
	j.Rights = func(context.Context, state) error { return errors.New("you are not an administrator") }
	d := m.start(t, m.job("Tools"), j, m.job("Boot"))
	d.Press("enter")
	ticks(d, 1)
	d.RequireContains("❯ [x] ✗ Server", "✗ you are not an administrator")
	d.Press("space", "home")
	d.RequireAbsent("administrator password") // no step that is left needs it
	d.Press("enter")
	ticks(d, 1)
	m.requireDid(t, "Tools", "Boot")
}

// --- a check-up --------------------------------------------------------------

// Once something that was done is off, the first screen says how each step stands, and not
// only what will be done. Nothing is remembered: a warning on a step beside one that is done
// says so.
func TestACheckUp(t *testing.T) {
	m := newMachine()
	m.is["Folder"] = dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "Disk photos is not connected"}
	m.is["Name"], m.is["Boot"], m.is["Extra"] = good, good, off
	m.is["Server"] = dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Stopped"}
	server := m.job("Server")
	server.Changes = func(state) []string { return []string{"Starts it."} }
	d := m.start(t, m.question("Name"), m.question("Folder"), server, m.job("Boot"), m.job("Extra"))
	d.RequireContains("Check-Up ┌", "Not everything is as it should be. Press Enter to put this right, in this order:",
		"1. Folder: Disk photos is not connected", "asks you", "2. Server: Stopped", "   Starts it.",
		"As it should be: Name, Boot.", "Left out: Extra.")
	d.RequireAbsent("Before You Start")
	d.Press("enter")
	m.is["Folder"] = good
	d.Press("esc") // the window of the list
	ticks(d, 3)
	m.requireDid(t, "Server")

	setup := func(is map[string]dashygotui.Status) *dashtest.Driver {
		m := newMachine()
		m.is = is
		return m.start(t, m.question("Name"), m.question("Folder"), m.job("Server"))
	}
	warn := dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "Shut"}
	for name, is := range map[string]map[string]dashygotui.Status{
		"new":                            {},
		"new, with something that warns": {"Server": warn},
		"half done":                      {"Name": good, "Folder": good},
		"done from the start":            {"Server": good},
		"with an optional step":          {"Name": good, "Folder": off},
	} {
		d := setup(is)
		if d.Contains("Check-Up") || !d.Contains("Before You Start") || d.Contains("Not set.") || d.Contains(": Not set") {
			t.Errorf("%s: a first setup looks like a check-up:\n%s", name, d.Screen())
		}
	}
	d = setup(map[string]dashygotui.Status{"Name": good, "Server": warn})
	d.RequireContains("Check-Up", "1. Folder: Not set", "2. Server: Shut")
	d.Press("end", "space", "home") // the user has said that it may stay like that
	d.RequireContains("Before You Start", "1. Folder", "Left out: Server.")
	d.RequireAbsent("Check-Up", "Folder: Not set")
}

// --- steps that need the user -----------------------------------------------

func TestTheUserIsAsked(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.question("Name"), m.question("Folder"), m.job("Server"))
	d.Press("enter")
	d.RequireContains("The Name")
	d.Press("esc") // thought better of it: the list waits, and says so
	ticks(d, 30)
	d.RequireContains("Step 1 of 3 needs you", "It is your turn: press Enter to open", "! 0/3 ready, needs you", "Space leaves it out. x stops the list.")
	d.Press("home")
	d.RequireContains("Your Turn", "Name needs you. Press Enter to open it.", "After that:", "1. Folder")
	d.Press("enter")
	d.RequireContains("The Name")
	d.Press("esc", "end", "enter")
	requireFooter(t, d, "Name comes first. It needs you.")
	d.Press("home", "down", "space") // left out: the list goes on
	ticks(d, 1)
	d.RequireContains("❯ [x] ! Folder")
	d.RequireAbsent("The Folder") // but no pop-up opens under a hand on the keys
	requireFooter(t, d, "Folder needs you.")
	d.Press("enter", "enter")
	ticks(d, 1)
	m.requireDid(t, "Server")
}

// A step may be a window: the list goes on when the user comes back from it, not while
// they are still in it.
// A job with a question of its own cannot be done while nobody is there: it is a step that needs the
// user, and its work begins with their answer.
func TestAJobWithAQuestionOfItsOwnAsAStep(t *testing.T) {
	m := newMachine()
	wipe := m.job("Wipe")
	wipe.Ask = func(*ctx) dashygotui.Modal[state] {
		return &modal.Typed[state]{Title: "Really?", Word: "wipe", Prompt: "Type wipe:"}
	}
	d := m.start(t, m.job("A"), wipe, m.job("B"))
	d.Press("enter") // everything
	ticks(d, 5)
	m.requireDid(t, "A")
	d.RequireContains("Really?")
	d.Type("wipe")
	d.Press("enter")
	ticks(d, 5)
	m.requireDid(t, "A", "Wipe", "B")

	wipe.Status = nil
	if _, err := dashygotui.New(newMachine().config(wipe)); err == nil || !strings.Contains(err.Error(), "has no Status") {
		t.Errorf("New = %v, want a complaint that nobody can tell when it is done", err)
	}
}

func TestAStepsStatusNamesARow(t *testing.T) {
	m := newMachine()
	a := m.job("A")
	a.ID = "a"
	b := m.job("B")
	m.is["B"] = dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "after {row:a}"}
	d := m.start(t, a, b)
	d.Press("down", "down")
	d.RequireAbsent("{row:")
	d.RequireContains("after Home > [2] A")
}

func TestAWindowAsAStep(t *testing.T) {
	m := newMachine()
	page := dashygotui.Page[state]{Title: "Network", Row: row{Label: "Network", Status: m.status("Network")}, Panels: []dashygotui.Panel[state]{{Title: "Doors", Items: []addon{
		row{Label: "Open the Door", Do: func(*ctx) { m.is["Network"] = good }}}}}}
	d := m.start(t, page, m.job("Server"))
	d.Press("enter")
	d.RequireContains("Open the Door")
	d.Press("enter")
	ticks(d, 5)
	m.requireDid(t)
	d.Press("esc")
	ticks(d, 1)
	m.requireDid(t, "Server")
}

// --- nothing moves under the user's hands -------------------------------------

func TestTheCursorStaysWhereTheUserPutIt(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.job("Server"), m.question("Name"), m.job("Boot"))
	m.during["Tools"] = func() { d.Press("end") }
	d.Press("enter")
	ticks(d, 1)
	d.RequireContains("❯ [x] ✗ Boot")
	ticks(d, 1) // the turn of Name, which does not open while the user looks at something else
	d.RequireContains("❯ [x] ✗ Boot", "Step 3 of 4 needs you")
	d.RequireAbsent("The Name")
	requireFooter(t, d, "Name needs you.")

	// Back at the step under way, it goes along again.
	d.Press("up", "enter", "enter")
	m.fails["Boot"] = "no luck"
	ticks(d, 1)
	d.RequireContains("✗ no luck")

	// A failure somewhere else is only said.
	m = newMachine()
	m.fails["Tools"] = "no luck"
	d = m.start(t, m.job("Tools"), m.job("Server"))
	m.during["Tools"] = func() { d.Press("end") }
	d.Press("enter")
	d.RequireContains("❯ [x] ✗ Server", "✗ Tools   failed")
	requireFooter(t, d, "✗ Tools did not work: no luck.")
}

func TestTheUserIsSomewhereElse(t *testing.T) {
	m := newMachine()
	m.fails["Boot"] = "no luck"
	d := m.start(t, m.job("Tools"), m.job("Server"), m.job("Boot"))
	m.during["Tools"] = func() {
		d.Press("esc")
		requireFooter(t, d, "Set Up goes on: Tools.")
		d.RequireContains("⠋ 0/3 ready", "[0:00]")
		d.Press("tab", "enter")
		d.Type("My no")
	}
	d.Press("enter")
	ticks(d, 1)
	m.requireDid(t, "Tools", "Server") // the work goes on
	requireFooter(t, d, "✓ Server was done.")
	ticks(d, 1)
	requireFooter(t, d, "✗ Boot did not work: no luck. See Home > [1] Lead Me.")
	d.RequireContains("A Note", "My no") // and the editor is as it was
	d.Type("te")
	d.RequireContains("My note")
	d.Press("esc", "tab")
	ticks(d, 7)
	d.RequireContains("✗ 2/3 ready, 1 failed") // still there when the message has gone
	d.Type("1")
	d.Press("enter")
	d.RequireContains("✗ no luck", "Enter tries again and goes on")
}

func TestTheUserIsNeededSomewhereElse(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.question("Name"), m.job("Server"))
	m.during["Tools"] = func() { d.Press("esc") }
	d.Press("enter")
	ticks(d, 1)
	requireFooter(t, d, "Name needs you. See Home > [1] Lead Me.")
	d.RequireContains("! 1/3 ready, needs you")
	d.RequireAbsent("The Name")
	d.Type("3") // answered from its own row, and the list goes on
	d.Press("enter", "enter")
	ticks(d, 1)
	m.requireDid(t, "Tools", "Server")
	ticks(d, 1)
	requireFooter(t, d, "✓ Set Up: nothing is left to do.")
}

// A pop-up of a shortcut lies over the window when the turn of a question comes.
func TestNoPopUpOverAnother(t *testing.T) {
	m := newMachine()
	cfg := m.config(m.job("Tools"), m.question("Name"))
	cfg.OnForceQuit = func(c *ctx) tea.Cmd { c.OpenModal(&modal.Confirm[state]{Title: "Really quit?"}); return nil }
	d := dashtest.New(t, cfg, 100, 30)
	m.during["Tools"] = func() { d.Press("ctrl+c") }
	d.Press("enter")
	ticks(d, 5)
	d.RequireContains("Really quit?")
	d.RequireAbsent("The Name")
	d.Press("esc")
	d.RequireContains("It is your turn")
}

// --- a step's own row -------------------------------------------------------

func TestAStepStartedFromItsOwnRow(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.job("Server"), m.job("Boot"))
	d.Press("esc")
	m.during["Server"] = func() {
		d.Type("1")
		d.Press("enter")
		d.RequireContains("Step 2 of 3 is under way", "Server is being done.", "It was started by itself. Enter does the rest after it:", "1. Tools", "2. Boot")
		requireFooter(t, d, "Doing Server...") // its row's message, so the window itself names the keys
		d.Press("enter")                       // the list waits for it rather than doing two things at once
		m.requireDid(t, "Server")
		d.RequireContains("❯ [x] ⠋ Server")
	}
	d.Type("3")
	d.Press("enter")
	ticks(d, 4)
	m.requireDid(t, "Server", "Tools", "Boot")
	d.RequireContains("Nothing is left to do")
}

func TestTheRowOfTheStepUnderWay(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.job("Server"))
	m.during["Tools"] = func() {
		d.Press("esc")
		d.Type("2")
		d.Press("enter") // shows the work; it is not begun again
		d.RequireContains("output of Tools", "Cancel")
		d.Press("x")
	}
	d.Press("enter")
	ticks(d, 3)
	m.requireDid(t, "Tools")
	d.RequireContains("stopped before it was done")
}

// --- what is not known ------------------------------------------------------

func TestBeforeTheFirstPoll(t *testing.T) {
	m := newMachine()
	cfg := m.config(m.job("Tools"))
	m.is["Tools"] = good
	now := time.Unix(0, 0)
	cfg.Clock = func() time.Time { return now }
	board, err := dashygotui.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	model := board.Model(t.Context())
	model.Init() // starts the first poll, which does not come back
	send := func(msg tea.Msg) string {
		model, _ = model.Update(msg)
		return dashtest.Plain(model.View().Content)
	}
	screen := send(tea.WindowSizeMsg{Width: 100, Height: 30})
	if !strings.Contains(screen, "❯ Looking at how things stand...") || strings.Contains(screen, "Not set") || strings.Contains(screen, "ready") {
		t.Errorf("it claims to know:\n%s", screen)
	}
	if screen = send(dashtest.KeyPress("enter")); !strings.Contains(screen, "One moment: still looking") || len(m.did) > 0 {
		t.Errorf("it starts without knowing what is done:\n%s", screen)
	}
	now = now.Add(time.Minute) // a dashboard without a Poll never knows more
	if screen = send(dashtest.KeyPress("down")); !strings.Contains(screen, "Do everything that is left (1)") {
		t.Errorf("it waits for ever:\n%s", screen)
	}
}

func TestARefreshThatFails(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"))
	m.down = errors.New("no answer")
	ticks(d, 1)
	d.RequireContains("! The dashboard cannot see how things stand now, so this may be out of date: no answer", "1. Tools", "Do everything that is left (1)")
	d.Press("down")
	d.RequireContains("! The dashboard cannot see how things")
	m.down = nil
	ticks(d, 1)
	d.RequireAbsent("cannot see")
}

func TestAStatusThatSaysNothing(t *testing.T) {
	m := newMachine()
	j := m.job("Tools")
	m.is["Tools"] = dashygotui.Status{}
	d := m.start(t, j)
	d.RequireContains("[x] ? Tools", "not known yet", "Do everything that is left (1)")
	d.Press("enter")
	ticks(d, 1)
	d.RequireContains("✓ Tools")
}

// --- what may be a step -----------------------------------------------------

// two is an addon of an application's own: rows and whatever they bring along.
type two []addon

func (a two) Addons() []addon { return a }

type endless struct{}

func (e endless) Addons() []addon { return []addon{e} }

func TestEveryKindOfRowCanBeAStep(t *testing.T) {
	m := newMachine()
	st := m.status("x")
	body := func(*ctx, dashygotui.Size) []string { return []string{"the view"} }
	page := []dashygotui.Panel[state]{{Title: "P", Items: []addon{row{Label: "R", Do: func(*ctx) {}}}}}
	items := map[string]addon{
		"a pop-up":          m.question("Name"),
		"a hotkey":          dashygotui.Hotkey[state]{Key: "n", Item: m.question("Name")},
		"a hotkey of a job": dashygotui.Hotkey[state]{Key: "n", Item: m.job("Tools")},
		"a view":            dashygotui.View[state]{Title: "V", Row: row{Status: st}, Body: body},
		"a view with an ID": dashygotui.View[state]{ID: "v", Title: "V", Row: row{Label: "L", Status: st}, Body: body},
		"a page":            dashygotui.Page[state]{Row: row{Label: "W", Status: st}, Panels: page},
		"a setting":         stdaddons.Text[state]{Key: "k", Label: "Name", Status: st},
		"a folder":          stdaddons.DirBrowser[state]{Label: "Folder", Status: st, Start: func(*ctx) string { return t.TempDir() }},
		"one of its own":    two{dashygotui.Hook[state]{Tick: func(*ctx, time.Time) tea.Cmd { return nil }}, two{m.question("Name")}},
	}
	for name, item := range items {
		t.Run(name, func(t *testing.T) {
			d := m.start(t, item)
			d.RequireContains("Do everything that is left (1)")
			before := d.Screen()
			d.Press("enter")
			if strings.Contains(name, "job") {
				m.requireDid(t, "Tools")
			} else if now := d.Screen(); now == before || strings.Contains(now, "no row") {
				t.Errorf("nothing opened:\n%s", now)
			}
		})
	}
}

func TestAListThatMakesNoSense(t *testing.T) {
	m := newMachine()
	ok := m.job("Tools")
	bad := map[string]list{
		"it needs an ID and a Title":                       {Title: "T", Items: []addon{ok}},
		"it has no Items":                                  {ID: "s", Title: "T"},
		"step 2: it is nil":                                {ID: "s", Title: "T", Items: []addon{ok, nil}},
		`"Tools" is the label of another step`:             {ID: "s", Title: "T", Items: []addon{ok, ok}},
		`"Plain" has no Status, so nobody can tell`:        {ID: "s", Title: "T", Items: []addon{row{Label: "Plain", Do: func(*ctx) {}}}},
		"step 1: it makes no row":                          {ID: "s", Title: "T", Items: []addon{dashygotui.Hook[state]{}}},
		"steps_test.two: it makes no row":                  {ID: "s", Title: "T", Items: []addon{two{}}},
		"makes more than one row, and a step is one":       {ID: "s", Title: "T", Items: []addon{two{ok, m.job("B")}}},
		"returns addons without end":                       {ID: "s", Title: "T", Items: []addon{endless{}}},
		`stdaddons.Job "Idle" needs a Label and a Work`:    {ID: "s", Title: "T", Items: []addon{jobs{Label: "Idle"}}},
		"step 1: stdaddons.Text":                           {ID: "s", Title: "T", Items: []addon{stdaddons.Text[state]{}}},
		`Home > Rows > row 1: steps.List "s": step 1: it `: {ID: "s", Title: "T", Items: []addon{nil}},
	}
	for want, l := range bad {
		_, err := dashygotui.New(dashygotui.Config[state]{Map: dashygotui.Map[state]{Pages: []dashygotui.Page[state]{
			{Title: "Home", Panels: []dashygotui.Panel[state]{{Title: "Rows", Items: []addon{l}}}}}}})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q in it", err, want)
		}
	}
}

// The window says at its step why that has failed. Whoever is not there is told by the footer,
// once for a step, and with the reason.
func TestAStepThatFailsWhileNobodyLooks(t *testing.T) {
	const day = 24 * time.Hour
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.job("Server"))
	d.Press("space", "home", "space") // of which nobody needs to read again
	m.fails["Tools"] = "no luck"
	m.during["Tools"] = func() { d.Advance(8 * time.Hour) }
	d.Press("enter")
	d.Advance(3 * day)
	d.RequireContains("✗ no luck")
	d.RequireAbsent("1 error")
	d.Press("!")
	d.RequireContains("1 went wrong", "Jan 01 20:00 ✗ Tools: no luck")
	d.RequireAbsent("Move to it first", "Doing Tools")

	d.Press("esc")
	m.during["Tools"] = func() { d.Press("esc"); d.Advance(8 * time.Hour) }
	d.Press("home", "enter")
	d.Advance(3 * day)
	requireFooter(t, d, "[!] 1 error")
	d.Press("!")
	d.RequireContains("1 went wrong", "❯ Jan 05 04:00 ✗ Tools did not work: no luck. See Home > [1] Lead Me. (2 times since Jan 01")
	d.Press("esc")
	d.RequireAbsent("1 error")

	delete(m.fails, "Tools")
	m.lame["Tools"] = true // it goes well and changes nothing, which is seen later
	d.Press("1", "enter", "home", "enter", "esc")
	ticks(d, 10)
	d.Advance(day)
	requireFooter(t, d, "[!] 1 error")
	d.Press("!")
	d.RequireContains("✗ Tools did not work: it ran without an error, but it still says: Not set.")
}

// What a status brings along is only text in the list.
func TestAStatusIsOnlyText(t *testing.T) {
	m := newMachine()
	m.is["Tools"] = dashygotui.Status{Tone: dashygotui.ToneInfo, Text: "\x1b[8mversion\n\u202e2"}
	d := m.start(t, m.job("Tools"), m.job("Server"))
	d.RequireContains("version 2")
	if raw := d.Raw(); strings.Contains(raw, "\x1b[8m") || strings.Contains(raw, "\u202e") {
		t.Errorf("a command is on the screen:\n%q", raw)
	}
}
