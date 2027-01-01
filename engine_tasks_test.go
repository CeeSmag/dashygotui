package dashygotui_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"weak"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

type result = dashygotui.TaskResult

// ok is a task that ends well and says nothing.
func ok(context.Context) (string, error) { return "", nil }

// noTimer is a Config.Timer whose timers never fire.
func noTimer(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }

// shortcut returns a dashboard with one key, x, that runs run.
func shortcut(run func(*ctx) tea.Cmd) *collect.List[state] {
	r := collect.New[state]()
	r.Add(dashygotui.Shortcut[state]{Key: "x", Run: run})
	return r
}

// --- then ---

func TestThenIsCalledOncePerTask(t *testing.T) {
	t.Parallel()
	var got []string
	then := func(name string) func(*ctx, result) tea.Cmd {
		return func(_ *ctx, res result) tea.Cmd {
			got = append(got, fmt.Sprintf("%s: %s %q %v", name, res.Tag, res.Text, res.Err))
			return nil
		}
	}
	r := shortcut(func(c *ctx) tea.Cmd {
		one := c.RunTask("one", "", func(context.Context) (string, error) { return "Done.", nil }, then("a"), nil, then("b"))
		return tea.Batch(one, one, // a command that runs twice is still one task
			c.RunTask("two", "", func(context.Context) (string, error) { return "", errors.New("broken") }, then("c")),
			c.Exec(login(), "three", then("d")))
	})
	r.OnResult(func(_ *ctx, res result) (bool, tea.Cmd) {
		t.Errorf("a hook was offered %+v", res)
		return true, nil
	})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("x")
	d.FinishExec(nil)
	want := []string{`a: one "Done." <nil>`, `b: one "Done." <nil>`, `c: two "" broken`, `d: three "" <nil>`}
	if !slices.Equal(got, want) {
		t.Errorf("then was called %q, want %q", got, want)
	}
}

func TestANilThenIsNone(t *testing.T) {
	t.Parallel()
	hooked := 0
	r := shortcut(func(c *ctx) tea.Cmd { return c.RunTask("", "", ok, nil) })
	r.OnResult(func(*ctx, result) (bool, tea.Cmd) { hooked++; return true, nil })
	dashtest.New(t, baseConfig(r), 120, 30).Press("x")
	if hooked != 1 {
		t.Errorf("the hook was offered %d results, want 1", hooked)
	}
}

func TestThenComesBeforeThePollItsTaskCauses(t *testing.T) {
	t.Parallel()
	seen, polls := -1, 0
	r := shortcut(func(c *ctx) tea.Cmd {
		return c.RunTask("", "", ok, func(c *ctx, _ result) tea.Cmd { seen = c.State().Count; return nil })
	})
	cfg := baseConfig(r)
	cfg.Poll = func(context.Context) (state, error) { polls++; return state{Count: polls}, nil }
	d := dashtest.New(t, cfg, 120, 30)
	d.Press("x")
	if seen != 1 || polls != 2 {
		t.Errorf("then saw poll %d of %d, want the one from before the task, and another after it", seen, polls)
	}
}

// What a then may do besides talking.
func TestThenActs(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T, then func(*ctx, result) tea.Cmd) *dashtest.Driver {
		r := collect.New[state]()
		r.Add(plainView(r, "report"),
			dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Work", Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "first", then) }}})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x")
		d.FinishExec(nil)
		return d
	}
	again := func(d *dashtest.Driver) int { d.Press("x"); return len(d.Execs()) }
	t.Run("opens a pop-up", func(t *testing.T) {
		t.Parallel()
		d := setup(t, func(c *ctx, _ result) tea.Cmd { c.OpenModal(&stubModal{}); return c.Exec(login(), "shown") })
		d.RequireContains("Really do it?")
		d.Press("esc")
		if n := again(d); n != 2 {
			t.Errorf("%d tasks, want 2: the pop-up shows the second one, so the row is free", n)
		}
	})
	t.Run("leaves the page", func(t *testing.T) {
		t.Parallel()
		d := setup(t, func(c *ctx, _ result) tea.Cmd { cmd := c.Exec(login(), "shown"); _ = c.OpenView("report"); return cmd })
		d.Press("esc")
		if n := again(d); n != 2 {
			t.Errorf("%d tasks, want 2: the view shows the second one, so the row is free", n)
		}
	})
	t.Run("quits", func(t *testing.T) {
		t.Parallel()
		d := setup(t, func(c *ctx, _ result) tea.Cmd { return c.Quit("done", "bye") })
		if !d.Quit() || d.Exit().Reason != "done" {
			t.Errorf("Quit = %v, Exit = %+v", d.Quit(), d.Exit())
		}
	})
	t.Run("starts two tasks", func(t *testing.T) {
		t.Parallel()
		d := setup(t, func(c *ctx, _ result) tea.Cmd { return tea.Batch(c.Exec(login(), "a"), c.Exec(login(), "b")) })
		for left := 2; left > 0; left-- {
			if n := again(d); n != left {
				t.Fatalf("%d tasks, want %d: the row is busy until both have ended", n, left)
			}
			d.RequireContains("Work is still running.")
			d.FinishExec(nil)
		}
		if n := again(d); n != 1 {
			t.Errorf("%d tasks, want 1: the row is free", n)
		}
	})
}

// The next task's "working..." message must not hide why the one before it failed.
func TestAFailureSaysOnlyWhy(t *testing.T) {
	t.Parallel()
	const said, why = "The server is running.", "it is not installed yet"
	for name, run := range map[string]func(c *ctx) tea.Cmd{
		"a task": func(c *ctx) tea.Cmd {
			return c.RunTask("t", "", func(context.Context) (string, error) { return said, errors.New(why) })
		},
		"a task with more to come": func(c *ctx) tea.Cmd {
			return c.RunTask("t", "", func(context.Context) (string, error) { return said, errors.New(why) }, func(c *ctx, r result) tea.Cmd {
				if r.Text != said || r.Err == nil || r.Err.Error() != why {
					t.Errorf("what comes next is told %+v", r) // which may want to know both
				}
				return c.RunTask("next", "The next...", ok)
			})
		},
		"FlashResult": func(c *ctx) tea.Cmd { c.FlashResult(said, errors.New(why)); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := collect.New[state]()
			r.Row("actions", option{Label: "Start", Run: run})
			d := dashtest.New(t, baseConfig(r), 100, 30)
			d.Press("1", "enter")
			if got := lastLine(d); !strings.Contains(got, "✗ "+why) || strings.Contains(got, said) {
				t.Errorf("the footer says %q", got)
			}
			d.Advance(time.Second)
			d.Press("!")
			d.RequireContains("✗ Start: " + why)
			d.RequireAbsent(said)
		})
	}
	stopped := dashtest.New(t, baseConfig(shortcut(func(c *ctx) tea.Cmd { c.FlashResult(said, dashygotui.ErrStopped); return nil })), 100, 30)
	stopped.Press("x")
	if got := lastLine(stopped); !strings.Contains(got, "✗ "+dashygotui.ErrStopped.Error()) {
		t.Errorf("after a stop the footer says %q", got)
	}
}

// A command that the user has ended with Ctrl+C, as one ends a log that is followed, was stopped:
// nothing went wrong, and nobody is told so. What comes next still sees that it has not run to its end.
func TestACommandEndedWithCtrlC(t *testing.T) {
	t.Parallel()
	for how, want := range map[string]struct {
		stopped bool
		foot    string
	}{
		"signal: interrupt": {true, dashygotui.ErrStopped.Error()},
		"exit status 130":   {true, dashygotui.ErrStopped.Error()}, // a shell says it so
		"exit status 1":     {false, "exit status 1"},
		"signal: killed":    {false, "signal: killed"},
	} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			var got error
			d := dashtest.New(t, baseConfig(shortcut(func(c *ctx) tea.Cmd {
				return c.Exec(login(), "log", func(_ *ctx, r result) tea.Cmd { got = r.Err; return nil })
			})), 100, 30)
			d.Press("x")
			d.FinishExec(errors.New(how))
			if got == nil || errors.Is(got, dashygotui.ErrStopped) != want.stopped {
				t.Errorf("then got %v, want ErrStopped: %v", got, want.stopped)
			}
			if foot := lastLine(d); !strings.Contains(foot, want.foot) {
				t.Errorf("the footer says %q, want %q", foot, want.foot)
			}
			d.Press("!")
			if d.Contains("went wrong") == want.stopped {
				t.Errorf("it is an error: %v, want %v:\n%s", !want.stopped, want.stopped, d.Screen())
			}
		})
	}
}

func TestAnErrorStaysOverTheNextTask(t *testing.T) {
	t.Parallel()
	var d *dashtest.Driver
	looked := false
	next := func(context.Context) (string, error) {
		looked = true
		d.RequireContains("the disk is full")
		d.RequireAbsent("Tidying up...")
		d.Advance(dashygotui.FlashResult + time.Second)
		d.RequireContains("Tidying up...")
		return "Tidy.", nil
	}
	d = dashtest.New(t, baseConfig(shortcut(func(c *ctx) tea.Cmd {
		return c.RunTask("", "Working...", func(context.Context) (string, error) { return "", errors.New("the disk is full") },
			func(c *ctx, _ result) tea.Cmd { return c.RunTask("", "Tidying up...", next) })
	})), 120, 30)
	d.Press("x")
	d.RequireContains("Tidy.")
	if !looked {
		t.Error("the second task did not run")
	}
}

// --- RunFirst ---

func TestRunFirstErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		first *dashygotui.RunFirst
		want  string
	}{
		{name: "words of its own", first: &dashygotui.RunFirst{Cmd: password(), Refused: "not logged in"}, want: "not logged in"},
		{name: "none", first: &dashygotui.RunFirst{Cmd: password()}, want: "password has to run first"},
		{name: "no command", first: &dashygotui.RunFirst{}, want: "a command has to run first"},
		{name: "words but no command", first: &dashygotui.RunFirst{Refused: "not logged in"}, want: "not logged in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.first.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("without a command it is an ordinary error", func(t *testing.T) {
		t.Parallel()
		d := dashtest.New(t, baseConfig(shortcut(func(c *ctx) tea.Cmd {
			return c.RunTask("", "", func(context.Context) (string, error) { return "", &dashygotui.RunFirst{} })
		})), 120, 30)
		d.Press("x")
		d.RequireContains("a command has to run first")
	})
}

func TestRunFirstInDetail(t *testing.T) {
	t.Parallel()
	// setup presses x, which runs work, whose first call asks for the password.
	setup := func(t *testing.T, first dashygotui.RunFirst, work func(context.Context) (string, error)) (d *dashtest.Driver, res *result, c func(func(*ctx))) {
		res = new(result)
		var act func(*ctx)
		runs := 0
		r := shortcut(func(c *ctx) tea.Cmd {
			return c.RunTask("work", "Working...", func(run context.Context) (string, error) {
				if runs++; runs == 1 {
					return "", fmt.Errorf("installing: %w", &first) // wrapped, as errors are
				}
				return work(run)
			}, func(_ *ctx, r result) tea.Cmd { *res = r; return nil })
		})
		r.Add(dashygotui.Shortcut[state]{Key: "z", Do: func(c *ctx) { act(c) }})
		d = dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("x")
		if got := d.Execs(); !slices.Equal(got, []string{"password"}) {
			t.Fatalf("in the terminal: %q, want the password", got)
		}
		return d, res, func(f func(*ctx)) { act = f; d.Press("z") }
	}
	t.Run("the refusal keeps the command's own error", func(t *testing.T) {
		t.Parallel()
		d, res, _ := setup(t, dashygotui.RunFirst{Cmd: password()}, ok)
		refused := errors.New("exit status 1")
		d.FinishExec(refused)
		if first, is := errors.AsType[*dashygotui.RunFirst](res.Err); !is || !errors.Is(res.Err, refused) || first.Cmd == nil {
			t.Errorf("the error is %v, want the RunFirst and why it was refused", res.Err)
		}
	})
	t.Run("a Then that asks again", func(t *testing.T) {
		t.Parallel()
		again := func(context.Context) (string, error) {
			return "", &dashygotui.RunFirst{Cmd: password(), Refused: "no rights; nothing was changed"}
		}
		d, res, _ := setup(t, dashygotui.RunFirst{Cmd: password(), Then: again}, ok)
		d.FinishExec(nil)
		if n := len(d.Execs()); n != 0 {
			t.Fatalf("%d commands waiting, want none: it has had its one", n)
		}
		d.RequireContains("no rights; nothing was changed")
		if res.Err == nil {
			t.Error("then was told of a success")
		}
	})
	t.Run("stopped meanwhile", func(t *testing.T) {
		t.Parallel()
		for _, end := range []error{nil, errors.New("exit status 1")} {
			d, res, do := setup(t, dashygotui.RunFirst{Cmd: password()}, func(context.Context) (string, error) {
				t.Error("the work was done after it was stopped")
				return "", nil
			})
			do(func(c *ctx) {
				if !c.StopTask("work") || !c.Task("work").Stopping {
					t.Error("it could not be stopped")
				}
			})
			d.FinishExec(end)
			if !errors.Is(res.Err, dashygotui.ErrStopped) {
				t.Errorf("the command ended with %v and the task with %v, want ErrStopped", end, res.Err)
			}
		}
	})
	t.Run("its time begins after the command", func(t *testing.T) {
		t.Parallel()
		d, _, do := setup(t, dashygotui.RunFirst{Cmd: password()}, ok)
		d.Advance(time.Minute)
		d.FinishExec(nil)
		do(func(c *ctx) {
			if task := c.Task("work"); !task.Began.Equal(d.Now()) || !task.Ended.Equal(d.Now()) {
				t.Errorf("it ran from %v to %v, want %v", task.Began, task.Ended, d.Now())
			}
		})
	})
}

// The dashboard may end while the command it handed the terminal to is running: the
// work must not begin then.
func TestQuittingDuringARunFirst(t *testing.T) {
	t.Parallel()
	runs := 0
	var done tea.ExecCallback
	c := baseConfig(shortcut(func(c *ctx) tea.Cmd {
		return c.RunTask("", "", func(context.Context) (string, error) {
			runs++
			return "", &dashygotui.RunFirst{Cmd: password()}
		})
	}))
	c.Exec = func(_ tea.ExecCommand, cb tea.ExecCallback) tea.Cmd { done = cb; return nil }
	c.Clock, c.Timer = dashtest.Epoch, noTimer
	dash, err := dashygotui.New(c)
	if err != nil {
		t.Fatal(err)
	}
	run, quit := context.WithCancel(context.Background())
	m := &rawModel{t: t, m: dash.Model(run)}
	for _, msg := range messages(m.send(dashtest.KeyPress("x"))) {
		m.send(msg)
	}
	quit()
	for _, msg := range messages(m.send(done(nil))) {
		m.send(msg)
	}
	if runs != 1 {
		t.Errorf("the function ran %d times, want 1: the program was over", runs)
	}
}

// Finding out whether the password is needed can take seconds.
func TestAskingForRunFirstDoesNotBlockTheDashboard(t *testing.T) {
	t.Parallel()
	checked := false
	m, start := newRaw(t, baseConfig(shortcut(func(c *ctx) tea.Cmd {
		return c.RunTask("", "Installing...", func(context.Context) (string, error) {
			checked = true
			return "", &dashygotui.RunFirst{Cmd: password()}
		})
	})))
	m.exec(start)
	cmd := m.send(dashtest.KeyPress("x"))
	if checked {
		t.Fatal("the task's function ran on the update loop")
	}
	if !strings.Contains(m.screen(), "Installing...") {
		t.Errorf("no message meanwhile:\n%s", m.screen())
	}
	if messages(cmd); !checked {
		t.Error("the command did not run it")
	}
}

// --- Task and StopTask ---

// probe is a dashboard whose key z runs what a test puts in act.
type probe struct {
	*dashtest.Driver
	act func(*ctx) tea.Cmd
}

func newProbe(t *testing.T) *probe {
	t.Helper()
	p := &probe{}
	r := collect.New[state]()
	r.Add(dashygotui.Shortcut[state]{Key: "z", Run: func(c *ctx) tea.Cmd { return p.act(c) }})
	p.Driver = dashtest.New(t, baseConfig(r), 120, 30)
	return p
}

func (p *probe) do(f func(*ctx) tea.Cmd) { p.act = f; p.Press("z") }

func (p *probe) task(tag string) (task dashygotui.Task) {
	p.do(func(c *ctx) tea.Cmd { task = c.Task(tag); return nil })
	return task
}

func (p *probe) stop(tag string) (found bool) {
	p.do(func(c *ctx) tea.Cmd { found = c.StopTask(tag); return nil })
	return found
}

func TestTaskIsFollowedToItsEnd(t *testing.T) {
	t.Parallel()
	p := newProbe(t)
	if task := p.task("work"); task.Running() || !task.Began.IsZero() || task.Output == nil || p.stop("work") {
		t.Errorf("before it was ever run: %+v", task)
	}
	began := p.Now()
	p.do(func(c *ctx) tea.Cmd {
		return c.RunTask("work", "", func(run context.Context) (string, error) {
			fmt.Fprint(logs.TaskOutput(run), "half")
			p.Advance(time.Minute)
			task := p.task("work")
			if !task.Running() || !task.Began.Equal(began) || !slices.Equal(task.Output.Lines(), []string{"half"}) {
				t.Errorf("while it runs: %+v with %q", task, task.Output.Lines())
			}
			fmt.Fprintln(logs.TaskOutput(run), " and whole")
			return "", errors.New("broken")
		})
	})
	task := p.task("work")
	if task.Running() || !task.Ended.Equal(began.Add(time.Minute)) || task.Err == nil || !slices.Equal(task.Output.Lines(), []string{"half and whole"}) {
		t.Errorf("after it: %+v with %q", task, task.Output.Lines())
	}
}

func TestTaskReturnsTheNewestRun(t *testing.T) {
	t.Parallel()
	p := newProbe(t)
	start := func(tag string) {
		p.Advance(time.Second)
		p.do(func(c *ctx) tea.Cmd { return c.Exec(login(), tag) })
	}
	first := p.Now().Add(time.Second)
	start("work")
	start("work")
	if got := p.task("work"); !got.Running() || !got.Began.Equal(first.Add(time.Second)) {
		t.Errorf("of two under way: %+v, want the second", got)
	}
	start("other")
	p.FinishExec(errors.New("first"))
	if got := p.task("work"); !got.Running() {
		t.Errorf("one ended: %+v, want the one under way", got)
	}
	p.FinishExec(errors.New("second"))
	if got := p.task("work"); got.Running() || got.Err == nil || got.Err.Error() != "second" {
		t.Errorf("both ended: %+v, want the one that ended last", got)
	}
	if got := p.task("other"); !got.Running() {
		t.Errorf("another tag: %+v", got)
	}
}

// What has run since does not make the dashboard forget how a task ended: every save in a
// pop-up has a tag of its own, and nobody asks for it again.
func TestARunIsRememberedWhateverRunsAfterIt(t *testing.T) {
	t.Parallel()
	p := newProbe(t)
	p.do(func(c *ctx) tea.Cmd {
		return c.RunTask("backup", "", func(run context.Context) (string, error) {
			fmt.Fprintln(logs.TaskOutput(run), "copying photos")
			return "", errors.New("the disk is full")
		})
	})
	for i := range 100 {
		p.do(func(c *ctx) tea.Cmd { return c.RunTask(fmt.Sprint("save", i), "", ok) })
	}
	task := p.task("backup")
	if task.Err == nil || !slices.Equal(task.Output.Lines(), []string{"copying photos"}) {
		t.Errorf("after 100 tasks that wrote nothing: %+v with %q, want how it ended and what it wrote", task, task.Output.Lines())
	}
}

// What tasks write takes memory, so only the newest of it is kept, and no list grows for
// ever.
func TestWhatIsRememberedHasALimit(t *testing.T) {
	t.Parallel()
	p := newProbe(t)
	run := func(tag string) {
		p.do(func(c *ctx) tea.Cmd {
			return c.RunTask(tag, "", func(run context.Context) (string, error) {
				fmt.Fprintln(logs.TaskOutput(run), "by", tag)
				return "", errors.New("broken")
			})
		})
	}
	wrote := func(tag string) bool { return len(p.task(tag).Output.Lines()) > 0 }
	for i := range 16 {
		run(fmt.Sprint("tag", i))
	}
	run("tag0") // is now the newest, and still one of sixteen
	if !wrote("tag1") {
		t.Error("what tag1 wrote is gone, but only sixteen tags have written anything")
	}
	run("tag16")
	if wrote("tag1") || !wrote("tag0") || !wrote("tag2") || !wrote("tag16") {
		t.Error("what tag16 wrote must take the place of what the one that ended first wrote, tag1, and of no other")
	}
	if p.task("tag1").Err == nil {
		t.Error("how tag1 ended is forgotten with what it wrote")
	}
	for i := range 1000 {
		p.do(func(c *ctx) tea.Cmd { return c.RunTask(fmt.Sprint("save", i), "", ok) })
	}
	if !p.task("tag2").Ended.IsZero() || p.task("save0").Ended.IsZero() {
		t.Error("want the last runs of 1000 tags and no more")
	}
}

// Nothing is left of a task whose command was dropped, not even in the context that all
// tasks come from.
func TestADroppedTaskIsLetGoOf(t *testing.T) {
	t.Parallel()
	p := newProbe(t)
	var out weak.Pointer[logs.Output]
	p.do(func(c *ctx) tea.Cmd {
		_ = c.RunTask("dropped", "", ok)
		out = weak.Make(c.Task("dropped").Output)
		return nil
	})
	for range 100 { // its context goes in a cleanup, which runs when the collector has found the task
		if runtime.GC(); out.Value() == nil {
			return
		}
		p.Tick() // a look at what the task has written, arranged while it was still there, gives up
	}
	t.Error("the dashboard still holds what the task would have written to")
}

func TestStopTask(t *testing.T) {
	t.Parallel()
	broken := errors.New("signal: terminated")
	tests := []struct {
		name string
		fn   func(run context.Context) (string, error) // what it returns once it has been told to stop
		text string
		err  error
	}{
		{name: "it listens", fn: func(run context.Context) (string, error) { return "", run.Err() }, err: dashygotui.ErrStopped},
		{name: "its command was ended", fn: func(context.Context) (string, error) { return "", broken }, err: dashygotui.ErrStopped},
		{name: "it says how far it came", fn: func(run context.Context) (string, error) { return "3 of 9 files copied;", run.Err() },
			text: "3 of 9 files copied;", err: dashygotui.ErrStopped},
		{name: "it does not listen, and finishes", fn: func(context.Context) (string, error) { return "Saved.", nil }, text: "Saved."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := newProbe(t)
			var got result
			p.do(func(c *ctx) tea.Cmd {
				return c.RunTask("work", "Working...", func(run context.Context) (string, error) {
					if run.Err() != nil {
						t.Error("cancelled from the start")
					}
					for range 2 { // the second time it is still under way
						if !p.stop("work") {
							t.Error("StopTask did not find it")
						}
					}
					if run.Err() == nil || !errors.Is(context.Cause(run), dashygotui.ErrStopped) {
						t.Errorf("the context says %v because of %v", run.Err(), context.Cause(run))
					}
					if task := p.task("work"); !task.Stopping || !task.Running() {
						t.Errorf("%+v, want it Stopping until it has returned", task)
					}
					p.RequireContains("Working...")
					return tt.fn(run)
				}, func(_ *ctx, res result) tea.Cmd { got = res; return nil })
			})
			if got.Text != tt.text || !errors.Is(got.Err, tt.err) || (tt.err == nil) != (got.Err == nil) {
				t.Errorf("the result is %q and %v, want %q and %v", got.Text, got.Err, tt.text, tt.err)
			}
			if task := p.task("work"); task.Stopping || task.Running() || !errors.Is(task.Err, tt.err) {
				t.Errorf("afterwards %+v", task)
			}
			if p.stop("work") {
				t.Error("StopTask found a task that has ended")
			}
		})
	}
}

func TestStopTaskStopsTheTagAndNothingElse(t *testing.T) {
	t.Parallel()
	p := newProbe(t)
	var ended []string
	then := func(_ *ctx, res result) tea.Cmd {
		ended = append(ended, fmt.Sprintf("%d %v", res.Token, res.Err))
		return nil
	}
	wait := func(run context.Context) (string, error) { return "", run.Err() }
	// Each starts the next one from inside, so all four are under way when the last one stops them.
	p.do(func(c *ctx) tea.Cmd {
		return c.RunTask("copy", "", func(run context.Context) (string, error) {
			p.do(func(c *ctx) tea.Cmd {
				return c.RunTask("other", "", func(run context.Context) (string, error) {
					p.do(func(c *ctx) tea.Cmd {
						return tea.Batch(c.Exec(login(), "copy", then), c.RunTask("copy", "", func(run context.Context) (string, error) {
							p.stop("copy")
							return wait(run)
						}, then))
					})
					return wait(run)
				}, then)
			})
			return wait(run)
		}, then)
	})
	stopped := dashygotui.ErrStopped.Error()
	if want := []string{"4 " + stopped, "2 <nil>", "1 " + stopped}; !slices.Equal(ended, want) {
		t.Errorf("ended: %q, want %q", ended, want)
	}
	if n := len(p.Execs()); n != 1 {
		t.Errorf("%d commands have the terminal, want 1: an Exec is not stopped", n)
	}
	if p.stop("copy") {
		t.Error("StopTask says it stopped an Exec")
	}
	p.FinishExec(nil)
	if task := p.task("copy"); task.Err != nil {
		t.Errorf("the Exec ended with %v, want no error", task.Err)
	}
}

// Between the end of a task's function and its result there is a moment in which it
// can still be told to stop.
func TestStoppingAtTheMomentItEnds(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T, err error) (*rawModel, *result) {
		res := new(result)
		r := shortcut(func(c *ctx) tea.Cmd {
			return c.RunTask("work", "", func(context.Context) (string, error) { return "", err },
				func(_ *ctx, r result) tea.Cmd { *res = r; return nil })
		})
		r.Add(dashygotui.Shortcut[state]{Key: "s", Do: func(c *ctx) {
			if !c.StopTask("work") {
				t.Error("it could not be stopped")
			}
		}})
		cfg := baseConfig(r)
		cfg.Exec = func(tea.ExecCommand, tea.ExecCallback) tea.Cmd {
			t.Error("the user was asked for a password after stopping the task")
			return nil
		}
		m, start := newRaw(t, cfg)
		m.exec(start)
		ended := messages(m.send(dashtest.KeyPress("x")))
		m.send(dashtest.KeyPress("s"))
		for _, msg := range ended {
			m.exec(m.send(msg))
		}
		return m, res
	}
	t.Run("a failure from before the stop is told as it was", func(t *testing.T) {
		t.Parallel()
		full := errors.New("the disk is full")
		if _, res := setup(t, full); !errors.Is(res.Err, full) {
			t.Errorf("the error is %v, want %v", res.Err, full)
		}
	})
	t.Run("a success stays one", func(t *testing.T) {
		t.Parallel()
		if _, res := setup(t, nil); res.Token == 0 || res.Err != nil {
			t.Errorf("the result is %+v, want a success", res)
		}
	})
	t.Run("nobody is asked for a password", func(t *testing.T) {
		t.Parallel()
		if _, res := setup(t, &dashygotui.RunFirst{Cmd: password()}); !errors.Is(res.Err, dashygotui.ErrStopped) {
			t.Errorf("the error is %v, want ErrStopped", res.Err)
		}
	})
}

// A task may wait its turn in a tea.Sequence.
func TestATaskStoppedBeforeItBeginsNeverRuns(t *testing.T) {
	t.Parallel()
	var res result
	r := shortcut(func(c *ctx) tea.Cmd {
		return c.RunTask("work", "", func(context.Context) (string, error) {
			t.Error("it ran")
			return "", nil
		}, func(_ *ctx, r result) tea.Cmd { res = r; return nil })
	})
	r.Add(dashygotui.Shortcut[state]{Key: "s", Do: func(c *ctx) { c.StopTask("work") }})
	m, start := newRaw(t, baseConfig(r))
	m.exec(start)
	waiting := m.send(dashtest.KeyPress("x"))
	m.send(dashtest.KeyPress("s"))
	m.exec(waiting)
	if !errors.Is(res.Err, dashygotui.ErrStopped) {
		t.Errorf("the error is %v, want ErrStopped", res.Err)
	}
}

func TestQuittingCancelsTheTasks(t *testing.T) {
	t.Parallel()
	c := baseConfig(shortcut(func(c *ctx) tea.Cmd {
		return c.RunTask("work", "", func(run context.Context) (string, error) {
			<-run.Done()
			return "", context.Cause(run)
		}, func(_ *ctx, res result) tea.Cmd {
			if !errors.Is(res.Err, context.Canceled) || errors.Is(res.Err, dashygotui.ErrStopped) {
				t.Errorf("the task ended with %v, want context.Canceled: nobody stopped it", res.Err)
			}
			return nil
		})
	}))
	c.Clock, c.Timer = dashtest.Epoch, noTimer
	dash, err := dashygotui.New(c)
	if err != nil {
		t.Fatal(err)
	}
	run, quit := context.WithCancel(context.Background())
	m := &rawModel{t: t, m: dash.Model(run)}
	cmd := m.send(dashtest.KeyPress("x"))
	quit() // as Run does when the program is over
	for _, msg := range messages(cmd) {
		m.send(msg)
	}
}

func TestAStoppedTaskHoldsItsRowUntilItReturns(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	var d *dashtest.Driver
	r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Copy", Run: func(c *ctx) tea.Cmd {
		return c.RunTask("copy", "", func(run context.Context) (string, error) {
			d.Press("s", "x")
			d.RequireContains("Copy is still running.")
			return "", run.Err()
		})
	}}}, dashygotui.Shortcut[state]{Key: "s", Do: func(c *ctx) { c.StopTask("copy") }})
	d = dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("x")
	d.RequireContains("stopped before it was done")
	d.RequireAbsent("still running")
}

// --- Progress and frames ---

func TestARowShowsHowFarItsTaskIs(t *testing.T) {
	t.Parallel()
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		var d *dashtest.Driver
		r := collect.New[state]()
		r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Copy", Note: "photos", Run: func(c *ctx) tea.Cmd {
			return c.RunTask("copy", "", func(run context.Context) (string, error) {
				row := func() string { return rowWith(t, d, "Copy") }
				if !strings.Contains(row(), "[photos]") {
					t.Errorf("nothing is known yet, but the row is %q", row())
				}
				logs.TaskOutput(run).Progress(63, 100)
				if !strings.Contains(row(), "[63%]") || strings.Contains(row(), "photos") {
					t.Errorf("the row is %q, want [63%%] in place of its badge", row())
				}
				return "", nil
			})
		}}})
		c := baseConfig(r)
		c.Glyphs = glyphs
		d = dashtest.New(t, c, 120, 30)
		d.Press("tab", "x")
		if row := rowWith(t, d, "Copy"); !strings.Contains(row, "[photos]") {
			t.Errorf("after it the row is %q, want its badge back", row)
		}
	}
}

// looks drives the timers that look at a running task, one by one.
type looks struct {
	*rawModel
	out    *logs.Output
	timers []func(time.Time) tea.Msg // those of a tenth of a second
	end    func()                    // ends the task
	frames int
	later  time.Duration // how far the clock has come, if the test moves it
}

// newLooks starts a dashboard with one task under way, which has written nothing.
func newLooks(t *testing.T) *looks {
	t.Helper()
	l := &looks{}
	return l.start(t, option{Label: "Copy", Run: func(c *ctx) tea.Cmd {
		return c.RunTask("copy", "", l.work)
	}}, "x")
}

// work is the function of the task.
func (l *looks) work(run context.Context) (string, error) {
	l.out = logs.TaskOutput(run)
	return "", nil
}

// start starts a dashboard in which the last of keys begins the task of row, whose hotkey is x.
func (l *looks) start(t *testing.T, row dashygotui.Addon[state], keys ...string) *looks {
	t.Helper()
	r := collect.New[state]()
	r.Add(dashygotui.Hotkey[state]{Key: "x", Item: row})
	c := baseConfig(r)
	c.Clock = func() time.Time { return dashtest.Epoch().Add(l.later) } // the header shows the time
	c.Timer = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		if d == 100*time.Millisecond {
			l.timers = append(l.timers, fn)
		}
		return func() tea.Msg { return nil }
	}
	dash, err := dashygotui.New(c)
	if err != nil {
		t.Fatal(err)
	}
	run, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	l.rawModel = &rawModel{t: t, m: dash.Model(run)}
	l.exec(l.m.Init())
	l.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	for _, key := range append([]string{"tab"}, keys[:len(keys)-1]...) { // to the page with the row
		l.send(dashtest.KeyPress(key))
	}
	if len(l.timers) != 0 {
		t.Fatal("it looks before there is a task")
	}
	ended := messages(l.send(dashtest.KeyPress(keys[len(keys)-1]))) // the function has returned, but nobody knows yet
	l.end = func() {
		for _, msg := range ended {
			l.send(msg)
		}
	}
	return l
}

// look lets a tenth of a second pass and reports whether that drew a frame.
func (l *looks) look() bool {
	l.t.Helper()
	due := l.timers
	l.timers = nil
	drawn := false
	for _, fn := range due {
		switch msg := fn(time.Time{}).(type) {
		case nil:
		case tea.BatchMsg: // Bubble Tea runs these without an Update
			for _, cmd := range msg {
				if next := cmd(); next != nil {
					l.t.Fatalf("a look that found nothing goes on with %T", next)
				}
			}
		default:
			if drawn {
				l.t.Fatal("two frames in a tenth of a second")
			}
			drawn = true
			l.frames++
			l.send(msg)
		}
	}
	return drawn
}

func TestAFrameIsDrawnOnlyForSomethingNew(t *testing.T) {
	t.Parallel()
	t.Run("silent", func(t *testing.T) {
		t.Parallel()
		l := newLooks(t)
		for i := 1; i <= 200; i++ {
			if drawn := l.look(); drawn != (i%10 == 0) {
				t.Fatalf("after %d tenths of a second drawn = %v: want a frame a second, for the time", i, drawn)
			}
		}
	})
	t.Run("a line a second", func(t *testing.T) {
		t.Parallel()
		l := newLooks(t)
		for i := range 200 {
			if i%10 == 3 {
				_, _ = io.WriteString(l.out, "line\n")
			}
			if drawn := l.look(); drawn != (i%10 == 3) {
				t.Fatalf("after %d tenths of a second drawn = %v: want a frame a line", i, drawn)
			}
		}
	})
	t.Run("lines without end", func(t *testing.T) {
		t.Parallel()
		l := newLooks(t)
		for range 100 {
			for range 1000 {
				_, _ = io.WriteString(l.out, "line\n")
			}
			l.look()
		}
		if l.frames != 100 {
			t.Errorf("%d frames in 100 looks, want one each", l.frames)
		}
	})
	t.Run("progress", func(t *testing.T) {
		t.Parallel()
		l := newLooks(t)
		for _, step := range []struct {
			done  int64
			drawn bool
		}{{0, true}, {0, false}, {1, false}, {5, false}, {6, true}, {9, false}, {14, false}, {16, true}, {1000, true}} {
			l.out.Progress(step.done, 1000)
			if drawn := l.look(); drawn != step.drawn {
				t.Errorf("at %d of 1000 drawn = %v, want %v: a frame a percent", step.done, drawn, step.drawn)
			}
		}
	})
	t.Run("another frame has shown it", func(t *testing.T) {
		t.Parallel()
		l := newLooks(t)
		_, _ = io.WriteString(l.out, "line\n")
		l.send(dashtest.KeyPress("down"))
		if l.look() {
			t.Error("drawn again for a line that is on screen")
		}
	})
	t.Run("it ends", func(t *testing.T) {
		t.Parallel()
		l := newLooks(t)
		_, _ = io.WriteString(l.out, "line\n")
		l.end()
		for range 20 {
			if l.look() || len(l.timers) > 0 {
				t.Fatal("drawn after the task had ended")
			}
		}
	})
}

// What moves in a pop-up needs ten frames a second, while it is on screen and for nothing else.
func TestFramesForAPopUpThatMoves(t *testing.T) {
	t.Parallel()
	// drawn is in which of the next twenty tenths of a second there was a frame.
	drawn := func(l *looks) (at []int) {
		for i := range 20 {
			if l.later += 100 * time.Millisecond; l.look() {
				at = append(at, i+1)
			}
		}
		return at
	}
	every := func(from int) (all []int) {
		for i := from; i <= 20; i++ {
			all = append(all, i)
		}
		return all
	}
	seconds := []int{10, 20} // as for a task that no pop-up shows
	check := func(t *testing.T, l *looks, when string, want []int) {
		t.Helper()
		if got := drawn(l); !slices.Equal(got, want) {
			t.Errorf("%s: a frame in the tenths of a second %v, want %v", when, got, want)
		}
	}
	job := func(t *testing.T) *looks {
		l := &looks{}
		return l.start(t, stdaddons.Job[state]{Label: "Copy", Work: func(run context.Context, _ state) (string, error) { return l.work(run) }}, "x")
	}
	t.Run("a job", func(t *testing.T) {
		t.Parallel()
		l := job(t)
		check(t, l, "it opens by itself after five, and then moves", every(5))
		first := l.screen()
		l.later += 100 * time.Millisecond
		if l.look(); l.screen() == first {
			t.Errorf("nothing has moved:\n%s", first)
		}
		l.send(dashtest.KeyPress("o"))
		check(t, l, "the details", seconds)
		l.send(dashtest.KeyPress("esc"))
		check(t, l, "back from there", every(1))
		l.send(dashtest.KeyPress("ctrl+c"))
		if !strings.Contains(l.screen(), "Still Running") {
			t.Fatalf("nobody is asked:\n%s", l.screen())
		}
		check(t, l, "the question whether to leave", seconds)
		l.send(dashtest.KeyPress("esc"))
		l.send(tea.WindowSizeMsg{Width: 30, Height: 9})
		check(t, l, "too small to show it", seconds)
		l.send(tea.WindowSizeMsg{Width: 120, Height: 30})
		l.out.Progress(1, 2)
		check(t, l, "the spinner moves as well", every(1))
		l.send(dashtest.KeyPress("esc"))
		check(t, l, "hidden", seconds)
		l.send(dashtest.KeyPress("x"))
		check(t, l, "brought back", every(1))
		l.end()
		check(t, l, "it is over", nil)
	})
	t.Run("a job that the user has turned away from", func(t *testing.T) {
		t.Parallel()
		l := job(t)
		l.send(dashtest.KeyPress("down"))
		if got := drawn(l); !slices.Equal(got, []int{5, 15}) { // the one that settles it, and then the time
			t.Errorf("a frame in the tenths of a second %v, want one at the half second and then each second", got)
		}
		check(t, l, "from then on", []int{5, 15})
	})
	t.Run("a pop-up that saves", func(t *testing.T) {
		t.Parallel()
		l := &looks{}
		l.start(t, option{Label: "Name", Modal: func(*ctx) dashygotui.Modal[state] {
			return &modal.Edit[state]{Title: "Name", Initial: "Ann", Save: func(run context.Context, _ string) (string, error) { return l.work(run) }}
		}}, "x", "enter")
		check(t, l, "the bar comes after five", every(5))
		l.end()
		check(t, l, "saved", nil)
	})
}

// The spinner turns with the refresh, not with what a task writes.
func TestDrawingATaskDoesNotTurnTheSpinner(t *testing.T) {
	t.Parallel()
	l := newLooks(t)
	before := l.screen()
	if !strings.Contains(before, "Copy") {
		t.Fatalf("the row is not on screen:\n%s", before)
	}
	for range 5 {
		_, _ = io.WriteString(l.out, "line\n")
		if !l.look() {
			t.Fatal("not drawn")
		}
	}
	if l.screen() != before {
		t.Errorf("the screen moved without a tick:\n%s\nbefore:\n%s", l.screen(), before)
	}
}

func TestAnExecIsNotLookedAt(t *testing.T) {
	t.Parallel()
	looked := 0
	c := baseConfig(shortcut(func(c *ctx) tea.Cmd { return c.Exec(&exec.Cmd{Path: "less"}, "") }))
	c.Timer = func(d time.Duration, _ func(time.Time) tea.Msg) tea.Cmd {
		if d < time.Second {
			looked++
		}
		return nil
	}
	dash, err := dashygotui.New(c)
	if err != nil {
		t.Fatal(err)
	}
	m := &rawModel{t: t, m: dash.Model(t.Context())}
	m.send(dashtest.KeyPress("x"))
	if looked != 0 {
		t.Error("it looks for something to draw while a command has the terminal")
	}
}

// BenchmarkTaskFrame is what each frame costs that shows a long task in a pop-up on a
// large terminal: at most ten of them a second are drawn for it.
func BenchmarkTaskFrame(b *testing.B) {
	r := collect.New[state]()
	r.Add(dashygotui.Shortcut[state]{Key: "x", Run: func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Notice[state]{Tail: true, Content: func(c *ctx, _ int) (string, string, []string) {
			return "Copy", "", c.Task("copy").Output.Lines()
		}})
		return c.RunTask("copy", "", func(run context.Context) (string, error) {
			for i := range 6000 {
				fmt.Fprintf(logs.TaskOutput(run), "copied file number %d of 6000 to the other disk\n", i)
			}
			return "", nil
		})
	}})
	d := dashtest.New(b, baseConfig(r), 200, 60)
	d.Press("x")
	d.RequireContains("number 5999")
	b.ReportAllocs()
	for b.Loop() {
		_ = d.Model().View()
	}
}
