package steps_test

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
)

func requireQuit(t *testing.T, d *dashtest.Driver, want bool) {
	t.Helper()
	if d.Quit() != want {
		t.Fatalf("it has left = %v, want %v:\n%s", d.Quit(), want, d.Screen())
	}
}

func title(d *dashtest.Driver) string { return d.Model().View().WindowTitle }

// Who leaves during a run is asked about the list and about the step it is at. Waiting is
// for the end of the list, not of the step.
func TestLeavingDuringARun(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.job("Server"), m.job("Boot"))
	m.during["Tools"] = func() {
		d.Advance(5 * time.Second)
		if title(d) != "step 1 of 3, Set Up - App" {
			t.Errorf("the title is %q", title(d))
		}
		d.Press("ctrl+c")
		d.RequireContains("Still Running", "Set Up", "step 1 of 3", "Tools", "0:05", "Leaving now stops them.")
		d.Press("enter")
	}
	m.during["Boot"] = func() { d.RequireContains("Leaving Soon", "step 3 of 3") }
	d.Press("enter")
	ticks(d, 1)
	requireQuit(t, d, false)
	ticks(d, 4)
	m.requireDid(t, "Tools", "Server", "Boot")
	requireQuit(t, d, true)
}

// A list that stops for the user is not done, whatever they wanted to wait for.
func TestAStepThatNeedsTheUserKeepsThemHere(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.question("Name"), m.job("Boot"))
	m.during["Tools"] = func() { d.Advance(5 * time.Second); d.Press("ctrl+c", "enter") }
	d.Press("enter")
	ticks(d, 60)
	requireQuit(t, d, false)
	d.RequireContains("Not Finished", "Set Up: Name needs you. What is done stays done.", "Enter Leave", "Esc Stay")
	d.RequireAbsent("The Name") // nothing opens over the question
	if title(d) != "Set Up: Name needs you - App" {
		t.Errorf("the title is %q", title(d))
	}
	d.Press("esc")
	if title(d) != "App" {
		t.Errorf("after a key the title is %q", title(d))
	}
	d.Press("enter", "enter") // open it and take what is there
	ticks(d, 4)
	m.requireDid(t, "Tools", "Boot")

	// Nothing is under way while it waits: leaving then loses nothing.
	m = newMachine()
	d = m.start(t, m.question("Name"), m.job("Boot"))
	d.Press("enter", "esc", "ctrl+c")
	requireQuit(t, d, true)
}

// The question is no pop-up of the step before it: a list whose question was answered goes on
// beneath it.
func TestTheListGoesOnUnderTheQuestion(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.question("Name"), m.job("Boot"))
	d.Press("enter", "enter", "ctrl+c")
	d.RequireContains("Still Running", "step 1 of 2")
	d.Press("enter")
	ticks(d, 4)
	m.requireDid(t, "Boot")
	requireQuit(t, d, true)
}

// Work that ran without an error and changed nothing has failed, and is not left behind.
func TestAStepThatDidNotWorkKeepsTheUserHere(t *testing.T) {
	m := newMachine()
	m.lame["Tools"] = true
	d := m.start(t, m.job("Tools"), m.job("Boot"))
	m.during["Tools"] = func() { d.Advance(5 * time.Second); d.Press("ctrl+c", "enter") }
	d.Press("enter")
	d.RequireContains("Leaving Soon", "step 1 of 2")
	ticks(d, 60)
	requireQuit(t, d, false)
	d.RequireContains("Not Finished", "Tools failed: it ran without an error, but it still says: Not")
	if title(d) != "Failed: Tools - App" {
		t.Errorf("the title is %q", title(d))
	}
}

// Rights that are refused while the user waits: nothing was done.
func TestRightsRefusedToWhoWaits(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.admin("Tools"))
	d.Press("enter")
	d.Press("ctrl+c")
	d.RequireContains("Still Running", "Set Up", "step 1 of 1", "Tools")
	d.FinishExec(dashygotui.ErrStopped)
	requireQuit(t, d, false)
	d.RequireContains("Tools failed: the password was wrong.")
}

// An application that leaves at the end of the last step of a list leaves at once, with its
// reason and its message: there is nothing left to do, and nothing to ask.
func TestLeavingFromTheLastStep(t *testing.T) {
	for name, status := range map[string]bool{"with a status": true, "without one": false} {
		t.Run(name, func(t *testing.T) {
			m, calls := newMachine(), 0
			update := m.job("Update")
			update.OnSuccess = func(c *ctx, message string) tea.Cmd { calls++; return c.Quit("updated", message) }
			if !status {
				update.Status = nil
			}
			d := m.start(t, m.job("Tools"), update)
			m.during["Update"] = func() { d.Advance(time.Minute) }
			d.Press("enter")
			ticks(d, 1) // the first step is seen to have worked, and the second is done
			requireQuit(t, d, true)
			if want := (dashygotui.ExitInfo{Reason: "updated", Message: "Update was done."}); d.Exit() != want || calls != 1 {
				t.Errorf("Exit = %+v after %d calls, want %+v", d.Exit(), calls, want)
			}
		})
	}
}

// In the middle of a list the application waits for the rest, which would be lost.
func TestLeavingFromAStepInTheMiddle(t *testing.T) {
	m := newMachine()
	update := m.job("Update")
	update.OnSuccess = func(c *ctx, _ string) tea.Cmd { return c.Quit("updated", "") }
	d := m.start(t, update, m.job("Boot"))
	d.Press("enter")
	requireQuit(t, d, false)
	d.RequireContains("Leaving Soon", "step 1 of 2")
	ticks(d, 3)
	m.requireDid(t, "Update", "Boot")
	if requireQuit(t, d, true); d.Exit().Reason != "updated" {
		t.Errorf("Exit = %+v", d.Exit())
	}
}

// x is offered for a list, but never for a step that must not be stopped halfway.
func TestAStepThatMustFinish(t *testing.T) {
	m := newMachine()
	update := m.job("Update")
	update.MustFinish = true
	d := m.start(t, update, m.job("Boot"))
	d.RequireContains("x stops the work, but not a step that must not be stopped halfway.")
	m.during["Update"] = func() {
		d.RequireContains("It must not be stopped halfway.", "[x] Stop after it")
		d.RequireAbsent("x stops it")
		d.Press("space")
		requireFooter(t, d, "Update is under way. It must not be stopped halfway.")
		d.Press("home")
		d.RequireContains("Update is being done. It must not be stopped halfway.")
		d.Press("ctrl+c")
		d.RequireContains("Update must not be stopped halfway.", "Leave when all is done")
		d.RequireAbsent("x Stop")
		d.Press("esc", "x")
		requireFooter(t, d, "Update must not be stopped halfway. The list stops after it.")
		ticks(d, 5)
		d.RequireAbsent("Stop after it", "Stopping")
		d.Press("x")
	}
	d.Press("enter")
	ticks(d, 3)
	m.requireDid(t, "Update")
	d.RequireContains("1/2 ready", "Do everything that is left (1)")
}
