package dashygotui_test

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
)

// password is a command for RunFirst; the driver never runs it.
func password() *exec.Cmd { return &exec.Cmd{Path: "password", Args: []string{"password"}} }

// A chain of steps, each started by the one before: it keeps its row busy from the
// first to the last, asks for the terminal in the middle, stops where a step fails,
// and goes on from there when the row is pressed again.
func TestAChainOfTasks(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	var log []string
	done, allowed, broken := 0, false, true
	step := func(name string) func(context.Context) (string, error) {
		return func(context.Context) (string, error) {
			log = append(log, name)
			switch {
			case name == "configure" && broken:
				return "", errors.New("the disk is full")
			case name == "install" && !allowed:
				return "", &dashygotui.RunFirst{Cmd: password(), Refused: "no password; nothing was installed",
					Then: func(context.Context) (string, error) { allowed = true; return "Installed.", nil }}
			}
			return name + " done", nil
		}
	}
	names := []string{"check", "download", "install", "unpack", "configure", "start"}
	var next func(c *ctx) tea.Cmd
	next = func(c *ctx) tea.Cmd {
		if done == len(names) {
			c.Flash("Everything is set up.")
			return nil
		}
		then := func(c *ctx, res dashygotui.TaskResult) tea.Cmd {
			if res.Err != nil {
				return nil
			}
			done++
			return next(c)
		}
		if names[done] == "unpack" {
			log = append(log, "unpack")
			return c.Exec(login(), "", then)
		}
		return c.RunTask("", names[done]+"...", step(names[done]), then)
	}
	r.Add(dashygotui.Hotkey[state]{Key: "s", Item: option{Label: "Set Up", Run: next}})
	r.Add(dashygotui.Shortcut[state]{Key: "p", Modal: func(*ctx) dashygotui.Modal[state] { return &greedyModal{} }})
	r.OnResult(func(*ctx, dashygotui.TaskResult) (bool, tea.Cmd) {
		t.Error("a hook took a chain's result")
		return true, nil
	})
	d := dashtest.New(t, baseConfig(r), 120, 30)

	d.Press("s")
	if got := d.Execs(); len(got) != 1 || got[0] != "password" {
		t.Fatalf("in the terminal: %q, want the password", got)
	}
	d.Press("s")
	d.RequireContains("Set Up is still running.")
	d.FinishExec(nil)
	if got := d.Execs(); len(got) != 1 || got[0] != "login" {
		t.Fatalf("in the terminal: %q, want the unpacking", got)
	}
	d.Press("p") // a pop-up opened meanwhile cannot take the result
	d.Advance(3 * time.Minute)
	d.FinishExec(nil)
	d.Press("esc")
	d.RequireContains("the disk is full")
	if want := []string{"check", "download", "install", "unpack", "configure"}; !slices.Equal(log, want) {
		t.Fatalf("ran %q, want %q", log, want)
	}

	broken, log = false, nil
	d.Press("s") // the row is free again, and the chain goes on where it stopped
	if want := []string{"configure", "start"}; !slices.Equal(log, want) {
		t.Fatalf("ran %q, want %q", log, want)
	}
	d.RequireContains("Everything is set up.")
}

// greedyModal claims every result it is offered.
type greedyModal struct{ stubModal }

func (*greedyModal) OnResult(*ctx, dashygotui.TaskResult) (bool, tea.Cmd) { return true, nil }

func TestThenKeepsAnErrorOnScreen(t *testing.T) {
	t.Parallel()
	fail := func(context.Context) (string, error) { return "", errors.New("it broke") }
	tests := []struct {
		name string
		then func(*ctx, dashygotui.TaskResult) tea.Cmd
		want string
	}{
		{name: "nothing to say", then: func(*ctx, dashygotui.TaskResult) tea.Cmd { return nil }, want: "it broke"},
		{name: "starts another task", want: "it broke",
			then: func(c *ctx, _ dashygotui.TaskResult) tea.Cmd { return c.Exec(login(), "") }},
		{name: "starts another task with a message", want: "it broke",
			then: func(c *ctx, _ dashygotui.TaskResult) tea.Cmd {
				_ = c.RunTask("", "Tidying up...", func(context.Context) (string, error) { return "", nil })
				return nil
			}},
		{name: "says something else", want: "Never mind.",
			then: func(c *ctx, _ dashygotui.TaskResult) tea.Cmd { c.Flash("Never mind."); return nil }},
		{name: "nil", want: "it broke"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := collect.New[state]()
			r.Add(dashygotui.Shortcut[state]{Key: "x", Run: func(c *ctx) tea.Cmd { return c.RunTask("", "Working...", fail, tt.then) }})
			d := dashtest.New(t, baseConfig(r), 120, 30)
			d.Press("x")
			d.RequireContains(tt.want)
		})
	}
}

func TestRunFirst(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T, first dashygotui.RunFirst) (*dashtest.Driver, *int) {
		r := collect.New[state]()
		runs := 0
		r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Publish", Run: func(c *ctx) tea.Cmd {
			return c.RunTask("publish", "Publishing...", func(context.Context) (string, error) {
				runs++
				if runs == 1 || first.Refused == "always" {
					return "", &first
				}
				return "Published.", nil
			})
		}}})
		return dashtest.New(t, baseConfig(r), 120, 30), &runs
	}
	t.Run("the task runs again", func(t *testing.T) {
		t.Parallel()
		d, runs := setup(t, dashygotui.RunFirst{Cmd: password()})
		d.Press("x", "x")
		d.RequireContains("Publish is still running.")
		d.FinishExec(nil)
		if *runs != 2 {
			t.Errorf("runs = %d, want 2", *runs)
		}
		d.RequireContains("Published.")
	})
	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		d, runs := setup(t, dashygotui.RunFirst{Cmd: password(), Refused: "not logged in"})
		d.Press("x")
		d.FinishExec(errors.New("exit status 1"))
		d.RequireContains("not logged in")
		if *runs != 1 {
			t.Errorf("runs = %d, want 1", *runs)
		}
	})
	t.Run("refused with no words for it", func(t *testing.T) {
		t.Parallel()
		d, _ := setup(t, dashygotui.RunFirst{Cmd: password()})
		d.Press("x")
		d.FinishExec(errors.New("exit status 1"))
		d.RequireContains("password", "exit status 1")
	})
	t.Run("only once", func(t *testing.T) {
		t.Parallel()
		d, _ := setup(t, dashygotui.RunFirst{Cmd: password(), Refused: "always"})
		d.Press("x")
		d.FinishExec(nil)
		if n := len(d.Execs()); n != 0 {
			t.Fatalf("%d commands waiting, want none", n)
		}
		d.RequireContains("always")
	})
	t.Run("an editor waits for it", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		asked := 0
		r.Add(dashygotui.Shortcut[state]{Key: "x", Modal: func(*ctx) dashygotui.Modal[state] {
			return &modal.Edit[state]{Title: "Name", Save: func(_ context.Context, v string) (string, error) {
				asked++
				return "", &dashygotui.RunFirst{Cmd: password(), Refused: "no password", Then: func(context.Context) (string, error) { return "Saved " + v, nil }}
			}}
		}})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x")
		d.Type("abc")
		d.Press("enter")
		d.FinishExec(errors.New("exit status 1"))
		d.RequireContains("Name", "abc", "no password")
		d.Press("enter")
		d.FinishExec(nil)
		d.RequireContains("Saved abc")
		d.RequireAbsent("Name")
		if asked != 2 {
			t.Errorf("asked %d times, want 2", asked)
		}
	})
}

func TestAskFirst(t *testing.T) {
	t.Parallel()
	question := func(*ctx) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Sure?", Accept: "Yes"} }
	run := func(c *ctx) tea.Cmd { return c.Exec(login(), "work") }
	t.Run("a row asks and is busy afterwards", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Erase", Ask: question, Run: run}})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x", "esc")
		d.RequireAbsent("Sure?")
		if n := len(d.Execs()); n != 0 {
			t.Fatalf("%d tasks after Esc, want none", n)
		}
		d.Press("x", "enter", "x")
		d.RequireContains("Erase is still running.")
		if n := len(d.Execs()); n != 1 {
			t.Fatalf("%d tasks, want 1", n)
		}
	})
	t.Run("nothing to ask", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		did := 0
		r.Add(dashygotui.Shortcut[state]{Key: "x", Ask: func(*ctx) dashygotui.Modal[state] { return nil }, Do: func(*ctx) { did++ }})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x")
		if did != 1 {
			t.Errorf("did = %d, want 1", did)
		}
	})
	t.Run("an acknowledgement accepts nothing", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		r.Add(dashygotui.Shortcut[state]{Key: "x", Run: run,
			Ask: func(*ctx) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Cannot", Accept: "Back"} }})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x", "enter")
		if n := len(d.Execs()); n != 0 {
			t.Errorf("%d tasks, want none", n)
		}
	})
	t.Run("an editor waits beneath the question", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		r.Add(
			dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Rename", Modal: func(*ctx) dashygotui.Modal[state] {
				return &modal.Edit[state]{Title: "Name",
					Ask:    func(c *ctx, v string) dashygotui.Modal[state] { return question(c) },
					Submit: func(c *ctx, v string) tea.Cmd { return c.Exec(login(), "") }}
			}}},
		)
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x")
		d.Type("abc")
		d.Press("enter")
		d.RequireContains("Sure?")
		d.Press("esc")
		d.RequireContains("Name", "abc")
		d.RequireAbsent("Sure?")
		d.Press("enter", "enter")
		d.RequireAbsent("Name", "Sure?")
		if n := len(d.Execs()); n != 1 {
			t.Errorf("%d tasks, want 1", n)
		}
	})
	t.Run("an editor that is saving beneath a question ends", func(t *testing.T) {
		t.Parallel()
		r := collect.New[state]()
		r.Add(
			dashygotui.Shortcut[state]{Key: "x", Modal: func(*ctx) dashygotui.Modal[state] {
				return &modal.Edit[state]{Title: "Name", Save: func(context.Context, string) (string, error) {
					return "", &dashygotui.RunFirst{Cmd: password(), Then: func(context.Context) (string, error) { return "Saved.", nil }}
				}}
			}},
			dashygotui.Shortcut[state]{Key: "ctrl+t", Scope: dashygotui.ScopeEverywhere, Ask: question, Run: run},
		)
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x")
		d.Type("abc")
		d.Press("enter", "ctrl+t")
		d.FinishExec(nil)
		d.RequireContains("Sure?", "Saved.")
		d.Press("esc")
		d.RequireAbsent("Sure?", "Saving...", "Current")
		if strings.Contains(d.Screen(), "abc") {
			t.Errorf("the editor is still open:\n%s", d.Screen())
		}
	})
}

// A chain that asks after a failure keeps its row: what the answer starts is the
// row's, and a refusal frees it.
func TestAChainThatAsksToTryAgain(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	var install func(c *ctx) tea.Cmd
	install = func(c *ctx) tea.Cmd {
		return c.Exec(login(), "", func(c *ctx, res dashygotui.TaskResult) tea.Cmd {
			if res.Err == nil {
				return nil
			}
			return c.Ask(&modal.Confirm[state]{Title: "Try again?", Lines: []string{res.Err.Error()}, Accept: "Yes"}, install)
		})
	}
	r.Add(dashygotui.Hotkey[state]{Key: "s", Item: option{Label: "Install", Run: install}})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("s")
	d.FinishExec(errors.New("no network"))
	d.RequireContains("Try again?", "no network")
	d.Press("enter", "s")
	d.RequireContains("Install is still running.")
	if n := len(d.Execs()); n != 1 {
		t.Fatalf("%d tasks, want 1", n)
	}
	d.FinishExec(errors.New("no network"))
	d.Press("esc", "s")
	if n := len(d.Execs()); n != 1 {
		t.Errorf("%d tasks, want 1: the row was free again", n)
	}
}
