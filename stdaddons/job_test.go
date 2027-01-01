package stdaddons_test

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/CeeSmag/dashygotui/text"
)

// shop is a state with one thing in it that a job can do.
type shop struct{ open bool }

type (
	shopCtx = dashygotui.Context[shop]
	shopJob = stdaddons.Job[shop]
)

// jobApp is a dashboard with jobs in a panel, one more in a window, and four keys: e opens
// an editor, ctrl+p one with a secret in it, and ctrl+b, which works everywhere, runs the row "job".
type jobApp struct {
	*dashtest.Driver
	t      *testing.T
	open   bool   // what the poll finds
	polled func() // called by each poll, before the new state is in
	during func() // of a test with a second job: called by its work
	copied string
}

func newJobApp(t *testing.T, jobs ...dashygotui.Addon[shop]) *jobApp {
	t.Helper()
	for i, item := range jobs {
		if j, ok := item.(shopJob); ok {
			jobs[i] = once(t, j)
		}
	}
	a := &jobApp{t: t, polled: func() {}}
	a.Driver = dashtest.New(t, a.config(jobs...), 100, 30)
	return a
}

// once fails the test when j is started while it is under way. The works of these tests
// press keys, so a job that lets itself be started again would never end.
func once(t *testing.T, j shopJob) shopJob {
	work, busy := j.Work, false
	j.Work = func(ctx context.Context, s shop) (string, error) {
		if busy {
			t.Fatalf("%q is started while it is under way", j.Label)
		}
		busy = true
		defer func() { busy = false }()
		return work(ctx, s)
	}
	return j
}

func (a *jobApp) config(jobs ...dashygotui.Addon[shop]) dashygotui.Config[shop] {
	return dashygotui.Config[shop]{
		Title: "Shop",
		Poll:  func(context.Context) (shop, error) { a.polled(); return shop{open: a.open}, nil },
		Map: dashygotui.Map[shop]{
			Pages: []dashygotui.Page[shop]{{Title: "Main", Panels: []dashygotui.Panel[shop]{{Title: "Jobs", Items: jobs}}}},
			Shortcuts: []dashygotui.Shortcut[shop]{
				{Key: "ctrl+b", Scope: dashygotui.ScopeEverywhere, Run: func(c *shopCtx) tea.Cmd { return c.RunRow("job") }},
				{Key: "e", Modal: func(*shopCtx) dashygotui.Modal[shop] { return &modal.Edit[shop]{Title: "The Editor"} }},
				{Key: "ctrl+p", Modal: func(*shopCtx) dashygotui.Modal[shop] {
					return &modal.Edit[shop]{Title: "The Secret", Secret: true, Initial: "hunter22", Current: "BEGIN KEY\n  4rf7ujm8\n}\n5tgb6yhn\nEND KEY"}
				}},
			},
			Hooks: []dashygotui.Hook[shop]{{
				Msg: func(_ *shopCtx, msg tea.Msg) tea.Cmd { a.copied = fmt.Sprint(msg); return nil }, // the clipboard is the terminal's
				Result: func(_ *shopCtx, res dashygotui.TaskResult) (bool, tea.Cmd) {
					a.t.Errorf("a hook was offered the result of %q", res.Tag)
					return true, nil
				},
			}},
		},
	}
}

// row is what stands after label in its row.
func (a *jobApp) row(label string) string {
	a.t.Helper()
	for _, l := range a.Lines() {
		if m := regexp.MustCompile(`\[\d+\] +` + regexp.QuoteMeta(label) + `(?: \(\w\))? *(\[[^│]*?\])? *│`).FindStringSubmatch(l); m != nil {
			return m[1]
		}
	}
	a.t.Fatalf("no row %q on screen:\n%s", label, a.Screen())
	return ""
}

func (a *jobApp) requireRow(label, want string) {
	a.t.Helper()
	if got := a.row(label); got != want {
		a.t.Errorf("the row says %q, want %q:\n%s", got, want, a.Screen())
	}
}

// footer is the last line of the screen.
func (a *jobApp) footer() string { l := a.Lines(); return l[len(l)-1] }

func (a *jobApp) requireFooter(want string) {
	a.t.Helper()
	if got := a.footer(); !strings.Contains(got, want) {
		a.t.Errorf("the footer says %q, want %q", got, want)
	}
}

// popUp reports whether the pop-up of the job called label is open.
func (a *jobApp) popUp(label string) bool { return a.Contains("┐ " + label + " ┌") }

func (a *jobApp) requirePopUp(label string, open bool) {
	a.t.Helper()
	if a.popUp(label) != open {
		a.t.Fatalf("the pop-up of %q is open = %v, want %v:\n%s", label, !open, open, a.Screen())
	}
}

// opened is the status of a job that opens the shop.
func opened(s shop) dashygotui.Status {
	if s.open {
		return dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Open"}
	}
	return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Closed"}
}

func password() *exec.Cmd { return &exec.Cmd{Path: "password", Args: []string{"password"}} }

var errFull = errors.New("the disk is full")

// --- The row ---

func TestAJobFromStartToEnd(t *testing.T) {
	t.Parallel()
	var a *jobApp
	runs := 0
	a = newJobApp(t, shopJob{Label: "Count", Work: func(ctx context.Context, _ shop) (string, error) {
		if runs++; runs > 1 {
			return "", nil
		}
		a.requirePopUp("Count", false) // opening the row starts it and no more
		a.requireFooter("Working: Count...")
		a.Advance(75 * time.Second)
		a.requirePopUp("Count", true) // it takes longer, so its pop-up opens by itself
		a.RequireContains("⠋ Working: Count...", "1:15", "Running in the background. You can close this window.", "[Esc] Close", "[o] Details", "[x] Cancel")
		a.Press("esc")
		a.requirePopUp("Count", false)
		a.requireRow("Count", "[1:15]")
		fmt.Fprintln(logs.TaskOutput(ctx), "one apple")
		logs.TaskOutput(ctx).Progress(1, 4)
		a.requireRow("Count", "[25% 1:15]")
		a.Press("enter") // opened again it shows the work
		a.requirePopUp("Count", true)
		a.RequireContains("one apple", "] 25%", "┐ 1:15 ┌", "[x] Cancel", "[Esc] Close")
		a.Press("esc")
		a.requirePopUp("Count", false)
		a.requireRow("Count", "[25% 1:15]") // it goes on
		if ctx.Err() != nil {
			t.Errorf("%v: closing the pop-up must leave the work alone", ctx.Err())
		}
		return "Four apples.", nil
	}})
	a.requireRow("Count", "")
	a.Press("enter")
	a.requireRow("Count", "[✓ done]")
	a.requireFooter("✓ Four apples.")
	a.requirePopUp("Count", false)
	a.Press("enter")
	if runs != 2 {
		t.Errorf("run %d times, want 2: without a Status it is never done", runs)
	}
}

func TestAJobIsDoneWhenItsStatusSaysSo(t *testing.T) {
	t.Parallel()
	var a *jobApp
	runs, undone := 0, 0
	works := true
	j := shopJob{Label: "Open the Shop", Status: opened, Work: func(context.Context, shop) (string, error) {
		runs++
		a.open = works
		return "It is open.", nil
	}}
	t.Run("nothing to do", func(t *testing.T) {
		a = newJobApp(t, j)
		a.requireRow("Open the Shop", "[✗ Closed]")
		a.Press("enter")
		a.requireRow("Open the Shop", "[✓ Open]")
		a.Press("enter")
		a.requireFooter("Open the Shop: Open. There is nothing to do.")
		if runs != 1 {
			t.Errorf("run %d times, want 1", runs)
		}
	})
	t.Run("the work returned, but it is not done", func(t *testing.T) {
		runs, works = 0, false
		a = newJobApp(t, j)
		a.Press("enter")
		a.requireRow("Open the Shop", "[✗ Closed]")
		a.Press("enter")
		if runs != 2 {
			t.Errorf("run %d times, want 2", runs)
		}
	})
	t.Run("a status with no words", func(t *testing.T) {
		quiet := j
		quiet.Status = func(shop) dashygotui.Status { return dashygotui.Status{Tone: dashygotui.ToneGood} }
		a = newJobApp(t, quiet)
		a.Press("enter")
		a.requireFooter("Open the Shop: done. There is nothing to do.")
	})
	t.Run("WhenDone", func(t *testing.T) {
		undo := j
		undo.WhenDone = func(c *shopCtx) tea.Cmd {
			return c.RunTask("close", "Closing...", func(context.Context) (string, error) {
				undone++
				a.Press("enter") // it holds the row, like the Run of an option
				a.requireFooter("still running")
				a.open = false
				return "Closed again.", nil
			}, func(*shopCtx, dashygotui.TaskResult) tea.Cmd { return nil })
		}
		runs, works = 0, true
		a = newJobApp(t, undo)
		a.Press("enter")
		if undone != 0 || runs != 1 {
			t.Fatalf("undone %d times and run %d times, want 0 and 1", undone, runs)
		}
		a.Press("enter")
		if undone != 1 || runs != 1 {
			t.Errorf("undone %d times and run %d times, want 1 and 1", undone, runs)
		}
		a.requireRow("Open the Shop", "[✗ Closed]")
	})
}

// Between the end of the work and the next poll the state still says what it said before.
// The row must not say so, nor do the work a second time.
func TestAJobWaitsForTheStateToFollow(t *testing.T) {
	t.Parallel()
	const label = "Open the Shop"
	// A job that takes three seconds, and a look at its row before the next poll is in.
	setup := func(t *testing.T) (a *jobApp, looks, runs *int, j shopJob) {
		looks, runs, a = new(int), new(int), &jobApp{t: t, polled: func() {}}
		look := func() {
			a.polled = func() {}
			*looks++
			a.requireRow(label, "[0:03]") // as it was a moment ago
			a.Press("enter")
			a.requirePopUp(label, true)
			a.RequireContains("✓ It is open.")
			a.Press("esc")
		}
		return a, looks, runs, once(t, shopJob{Label: label, Status: opened, Work: func(context.Context, shop) (string, error) {
			if *runs++; *runs > 1 {
				t.Fatal("the row does the work again") // and would do so for ever
			}
			a.open = true
			a.Advance(3 * time.Second)
			a.Press("esc") // its pop-up has opened by itself
			a.polled = look
			return "It is open.", nil
		}})
	}
	t.Run("a poll after it", func(t *testing.T) {
		t.Parallel()
		a, looks, runs, j := setup(t)
		a.Driver = dashtest.New(t, a.config(j), 100, 30)
		a.Press("enter")
		a.requireRow(label, "[✓ Open]")
		if *looks != 1 || *runs != 1 {
			t.Errorf("looked %d times and run %d times, want 1 and 1", *looks, *runs)
		}
	})
	t.Run("a poll that began before it ended", func(t *testing.T) {
		t.Parallel()
		a, looks, runs, j := setup(t)
		cfg := a.config(j)
		first := true
		cfg.Poll = func(context.Context) (shop, error) {
			now := shop{open: a.open}
			if a.polled(); a.Driver != nil && first {
				first = false
				a.Press("enter") // it is done, and now is old
			}
			return now, nil
		}
		a.Driver = dashtest.New(t, cfg, 100, 30)
		a.Tick()
		a.requireRow(label, "[✓ Open]")
		if *looks != 1 || *runs != 1 {
			t.Errorf("looked %d times and run %d times, want 1 and 1", *looks, *runs)
		}
	})
	t.Run("the poll fails", func(t *testing.T) {
		t.Parallel()
		a, _, _, j := setup(t)
		cfg, down := a.config(j), false
		cfg.Poll = func(context.Context) (shop, error) {
			if down {
				return shop{}, errors.New("no answer")
			}
			return shop{open: a.open}, nil
		}
		a.Driver = dashtest.New(t, cfg, 100, 30)
		down = true
		a.Press("enter")
		a.requireRow(label, "[✗ Closed]") // the last that is known, as every other row
		down = false
		a.Tick()
		a.requireRow(label, "[✓ Open]")
	})
	t.Run("nothing is polled", func(t *testing.T) {
		t.Parallel()
		a, _, _, j := setup(t)
		j.Status = func(shop) dashygotui.Status { return opened(shop{open: a.open}) } // it looks for itself
		cfg := a.config(j)
		cfg.Poll = nil
		a.Driver = dashtest.New(t, cfg, 100, 30)
		a.Press("enter")
		a.requireRow(label, "[✓ Open]")
	})
}

// A long status on a narrow terminal is cut short as that of any other row is.
func TestAJobsLongStatusOnANarrowPanel(t *testing.T) {
	t.Parallel()
	long := func(shop) dashygotui.Status {
		return dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "192.0.2.17 port 8080, not applied"}
	}
	a := newJobApp(t, shopJob{Label: "Address", Status: long, Work: func(context.Context, shop) (string, error) { return "", nil }},
		dashygotui.Option[shop]{Label: "Address", Status: long, Do: func(*shopCtx) {}})
	for cols := 40; cols < 80; cols++ {
		a.Resize(cols, 20)
		_, job, _ := strings.Cut(a.Lines()[3], "[1]")
		_, option, _ := strings.Cut(a.Lines()[4], "[2]")
		if job != option {
			t.Fatalf("%d columns: a job is drawn as %q and an option as %q", cols, job, option)
		}
	}
}

func TestJobsThatShareALabel(t *testing.T) {
	t.Parallel()
	work := func(context.Context, shop) (string, error) { return "", nil }
	problem := func(jobs ...dashygotui.Addon[shop]) string {
		_, err := dashygotui.New((&jobApp{t: t, polled: func() {}}).config(jobs...))
		return fmt.Sprint(err)
	}
	if got := problem(shopJob{Label: "Check", Work: work}, shopJob{Label: "Check", Work: work}); !strings.Contains(got, `Main > Jobs > row 2: option "Check" reuses ID`) {
		t.Errorf("two jobs that nobody can tell apart: %s", got)
	}
	var a *jobApp
	a = newJobApp(t,
		shopJob{ID: "Second", Label: "Check", Work: func(context.Context, shop) (string, error) {
			a.requireRow("Check", "[0:00]")
			a.requireRow("Second", "") // whose label is the other's ID
			return "", nil
		}},
		shopJob{Label: "Second", Work: work},
		shopJob{ID: "third", Label: "Check", Work: work})
	a.Press("enter")
	if n := strings.Count(a.Screen(), "[✓ done]"); n != 1 {
		t.Errorf("%d rows are done, want 1:\n%s", n, a.Screen())
	}
}

func TestAJobNeedsItsFields(t *testing.T) {
	t.Parallel()
	work := func(context.Context, shop) (string, error) { return "", nil }
	for want, j := range map[string]shopJob{
		`stdaddons.Job "" needs a Label and a Work`:                               {Label: " ", Work: work},
		`stdaddons.Job "Check" needs a Label and a Work`:                          {Label: "Check"},
		`stdaddons.Job "Check" has a WhenDone but no Status that says when it is`: {Label: "Check", Work: work, WhenDone: func(*shopCtx) tea.Cmd { return nil }},
	} {
		_, err := dashygotui.New((&jobApp{t: t, polled: func() {}}).config(j))
		if !strings.Contains(fmt.Sprint(err), want) {
			t.Errorf("%v, want %s", err, want)
		}
	}
}

// --- Stopping ---

func TestStoppingAJob(t *testing.T) {
	t.Parallel()
	for _, status := range []func(shop) dashygotui.Status{nil, opened} {
		var a *jobApp
		a = newJobApp(t, shopJob{Label: "Copy", Status: status, Work: func(ctx context.Context, _ shop) (string, error) {
			a.Press("enter", "x")
			if ctx.Err() == nil {
				t.Error("x did not stop it")
			}
			a.RequireContains("Canceling...")
			a.RequireAbsent("[x] Cancel") // it has been told
			a.Press("esc")
			a.requireRow("Copy", "[! canceling]")
			return "All copied.", ctx.Err()
		}})
		a.Press("enter")
		a.requirePopUp("Copy", false) // that is no failure
		a.requireFooter("Copy: canceled")
		if strings.Contains(a.footer(), "✗") {
			t.Errorf("the footer calls it a failure: %q", a.footer())
		}
		want := "[- canceled]"
		if status != nil {
			want = "[✗ Closed]"
		}
		a.requireRow("Copy", want)
	}
}

func TestAStoppedJobIsDoneAgain(t *testing.T) {
	t.Parallel()
	var a *jobApp
	runs := 0
	a = newJobApp(t, shopJob{Label: "Copy", Work: func(ctx context.Context, _ shop) (string, error) {
		if runs++; runs == 1 {
			a.Press("enter", "x")
		}
		return "Copied.", ctx.Err()
	}})
	a.Press("enter")
	a.RequireContains("Canceled.", "[r] Again")
	a.Press("r")
	a.RequireContains("✓ Copied.")
	if runs != 2 {
		t.Errorf("run %d times, want 2", runs)
	}
}

func TestAJobThatDoesNotListen(t *testing.T) {
	t.Parallel()
	var a *jobApp
	a = newJobApp(t, shopJob{Label: "Copy", Work: func(context.Context, shop) (string, error) {
		a.Press("enter", "x")
		return "All copied.", nil
	}})
	a.Press("enter")
	a.RequireContains("✓ All copied.")
	a.Press("esc")
	a.requireRow("Copy", "[✓ done]")
}

// --- Asking first ---

// Nothing changes the machine without its question, whichever way the job is reached.
func TestAJobsChangesAreReadFirst(t *testing.T) {
	t.Parallel()
	const question = "This will happen:"
	tests := []struct {
		name string
		in   func(j shopJob) dashygotui.Addon[shop]
		keys []string // up to the question
	}{
		{name: "Enter", keys: []string{"enter"}},
		{name: "a hotkey", in: func(j shopJob) dashygotui.Addon[shop] { return dashygotui.Hotkey[shop]{Key: "h", Item: j} }, keys: []string{"h"}},
		{name: "RunRow", keys: []string{"ctrl+b"}},
		{name: "RunRow over what the user types", keys: []string{"e", "ctrl+b"}},
		{name: "in a window", in: inWindow, keys: []string{"enter", "enter"}},
		{name: "RunRow into a window", in: inWindow, keys: []string{"ctrl+b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runs := 0
			j := shopJob{ID: "job", Label: "Open the Shop", Status: opened,
				Changes: func(shop) []string { return []string{"Turns the lights on.", "Unlocks the door."} },
				Work:    func(context.Context, shop) (string, error) { runs++; return "", errFull }}
			var item dashygotui.Addon[shop] = j
			if tt.in != nil {
				item = tt.in(once(t, j))
			}
			a := newJobApp(t, item)
			a.Press(tt.keys...)
			a.RequireContains("Open the Shop", question, "Turns the lights on.", "Unlocks the door.", "Enter Do it")
			a.Press("esc")
			a.RequireAbsent(question)
			if runs != 0 {
				t.Fatal("it ran, but the answer was no")
			}
			a.Press(tt.keys[len(tt.keys)-1], "enter")
			a.RequireAbsent(question)
			if runs != 1 {
				t.Fatalf("run %d times, want 1", runs)
			}
			if !a.popUp("Open the Shop") { // it failed under the editor
				a.Press("esc", "enter")
			}
			a.RequireContains("the disk is full")
			a.Press("r")
			a.RequireContains(question, "Esc Back")
			a.Press("esc")
			a.RequireContains("the disk is full")
			if runs != 1 {
				t.Error("r did the work without asking")
			}
			a.Press("r", "enter")
			a.RequireAbsent(question)
			if runs != 2 {
				t.Errorf("run %d times, want 2", runs)
			}
		})
	}
	t.Run("nothing to change this time", func(t *testing.T) {
		t.Parallel()
		runs := 0
		a := newJobApp(t, shopJob{Label: "Check", Changes: func(shop) []string { return nil },
			Work: func(context.Context, shop) (string, error) { runs++; return "", nil }})
		a.Press("enter")
		a.RequireAbsent(question)
		if runs != 1 {
			t.Errorf("run %d times, want 1", runs)
		}
	})
}

// A question of the application's own is asked wherever the changes would be, and before every try.
func TestAJobWithAQuestionOfItsOwn(t *testing.T) {
	t.Parallel()
	done, fail := 0, errors.New("the lock is broken")
	job := shopJob{ID: "job", Label: "Close for Good", MustFinish: true,
		Ask: func(c *shopCtx) dashygotui.Modal[shop] {
			if !c.State().open {
				return nil // nothing to lose
			}
			return &modal.Typed[shop]{Title: "Really?", Word: "close", Prompt: "Type close:"}
		},
		Work: func(context.Context, shop) (string, error) { done++; return "Closed.", fail }}
	a := newJobApp(t, job)
	a.Press("enter")
	if done != 1 {
		t.Fatalf("with nothing to ask it was done %d times, want 1", done)
	}
	a.Press("esc")
	a.open = true
	a.Notify()
	for i, keys := range [][]string{{"enter"}, {"e", "ctrl+b"}, {"enter", "r"}} { // its row, RunRow over an editor, and to try again
		a.Press(keys...)
		a.RequireContains("Really?", "Type close:")
		a.RequireAbsent("This will happen:")
		a.Type("no")
		a.Press("enter", "esc")
		if done != 1+i {
			t.Fatalf("%v: it was done without an answer", keys)
		}
		if i == 1 {
			a.Press("ctrl+b")
		} else {
			a.Press(keys[len(keys)-1])
		}
		a.Type("close")
		a.Press("enter")
		if done != 2+i {
			t.Fatalf("%v: it was done %d times, want %d:\n%s", keys, done, 2+i, a.Screen())
		}
		a.Press("esc", "esc", "esc")
	}

	job.Changes = func(shop) []string { return []string{"The shop closes."} }
	if _, err := dashygotui.New(a.config(job)); err == nil || !strings.Contains(err.Error(), "has both Changes and an Ask") {
		t.Errorf("New = %v, want a complaint about two questions", err)
	}
}

func inWindow(j shopJob) dashygotui.Addon[shop] {
	return dashygotui.Page[shop]{ID: "window", Title: "Window", Panels: []dashygotui.Panel[shop]{{Title: "Inside", Items: []dashygotui.Addon[shop]{j}}}}
}

func TestAJobAsksForRightsOnce(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T, refused string) (a *jobApp, did *[]string) {
		did = new([]string)
		a = newJobApp(t, shopJob{Label: "Install",
			Changes: func(shop) []string { return []string{"Installs a package."} },
			Rights: func(context.Context, shop) error {
				*did = append(*did, "rights")
				return fmt.Errorf("installing: %w", &dashygotui.RunFirst{Cmd: password(), Refused: refused})
			},
			Work: func(context.Context, shop) (string, error) { *did = append(*did, "work"); return "Installed.", nil }})
		a.Press("enter")
		if len(*did) != 0 {
			t.Fatal("it looked for rights before the question was answered")
		}
		a.Press("enter")
		if got := a.Execs(); len(got) != 1 || got[0] != "password" || len(*did) != 1 {
			t.Fatalf("the terminal runs %q after %q, want the password and no work yet", got, *did)
		}
		return a, did
	}
	t.Run("given", func(t *testing.T) {
		t.Parallel()
		a, did := setup(t, "")
		a.FinishExec(nil)
		if got := fmt.Sprint(*did); got != "[rights work]" || len(a.Execs()) != 0 {
			t.Errorf("did %s, want the rights once and then the work", got)
		}
		a.requireRow("Install", "[✓ done]")
	})
	for refused, want := range map[string]string{
		"":                            "no administrator rights were given; nothing was changed",
		"not allowed; nothing is new": "not allowed; nothing is new",
	} {
		t.Run("refused "+refused, func(t *testing.T) {
			t.Parallel()
			a, did := setup(t, refused)
			a.FinishExec(errors.New("exit status 1"))
			if got := fmt.Sprint(*did); got != "[rights]" {
				t.Errorf("did %s, want no work", got)
			}
			a.requireFooter(want)
			a.requireRow("Install", "") // nothing has happened, so nothing has failed
			a.requirePopUp("Install", false)
		})
	}
	t.Run("not to be had", func(t *testing.T) {
		t.Parallel()
		a := newJobApp(t, shopJob{Label: "Install",
			Rights: func(context.Context, shop) error { return errors.New("this machine has no administrator") },
			Work:   func(context.Context, shop) (string, error) { t.Error("it worked without"); return "", nil }})
		a.Press("enter")
		a.requirePopUp("Install", true)
		a.RequireContains("this machine has no administrator")
		a.Press("esc")
		a.requireRow("Install", "[✗ failed]")
	})
	t.Run("there are rights", func(t *testing.T) {
		t.Parallel()
		runs := 0
		a := newJobApp(t, shopJob{Label: "Install", Rights: func(context.Context, shop) error { return nil },
			Work: func(context.Context, shop) (string, error) { runs++; return "", nil }})
		a.Press("enter")
		if runs != 1 || len(a.Execs()) != 0 {
			t.Errorf("run %d times with %d commands in the terminal, want 1 and 0", runs, len(a.Execs()))
		}
	})
}

// --- Failing ---

func TestAJobThatFails(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T, status func(shop) dashygotui.Status) (a *jobApp, runs *int) {
		runs = new(int)
		a = newJobApp(t, shopJob{ID: "job", Label: "Copy", Status: status, Work: func(ctx context.Context, _ shop) (string, error) {
			*runs++
			fmt.Fprintln(logs.TaskOutput(ctx), "copying the photos")
			if *runs > 2 {
				a.open = true
				return "Copied.", nil
			}
			return "", errFull
		}})
		return a, runs
	}
	for name, status := range map[string]func(shop) dashygotui.Status{"without a status": nil, "with one": opened} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, runs := setup(t, status)
			a.Press("enter")
			a.requirePopUp("Copy", true) // by itself
			a.RequireContains("copying the photos", "✗ Failed: the disk is full", "[r] Try again", "[y] Copy", "[Esc] Close")
			a.requireFooter("✗ Copy failed: the disk is full")
			a.Press("esc")
			a.Tick()
			a.requireRow("Copy", "[✗ failed]")
			a.Press("enter") // the user has read why
			if *runs != 2 {
				t.Fatalf("run %d times, want 2: opening the row tries again", *runs)
			}
			a.requirePopUp("Copy", true)
			a.Press("r")
			a.RequireContains("✓ Copied.", "[Enter] OK")
			a.RequireAbsent("Failed")
			a.Press("o")
			a.RequireContains("✓ Copied.", "[r] Again")
			a.Press("esc", "esc")
			if want := map[bool]string{true: "[✓ done]", false: "[✓ Open]"}[status == nil]; a.row("Copy") != want {
				t.Errorf("the row says %q, want %q", a.row("Copy"), want)
			}
		})
	}
	t.Run("while the user is at the keys", func(t *testing.T) {
		t.Parallel()
		var a *jobApp
		runs := 0
		a = newJobApp(t, shopJob{Label: "Copy", Work: func(context.Context, shop) (string, error) {
			if runs++; runs == 1 {
				a.Press("down")
			}
			return "", errFull
		}})
		a.Press("enter")
		a.requirePopUp("Copy", true)
		a.Press("r", "q") // on their way to the page
		a.requirePopUp("Copy", true)
		if runs != 1 {
			t.Fatalf("run %d times, want 1", runs)
		}
		a.Advance(time.Second)
		a.Press("r")
		if runs != 2 {
			t.Errorf("run %d times, want 2: the user has read it", runs)
		}
	})
	t.Run("while the user types", func(t *testing.T) {
		t.Parallel()
		a, runs := setup(t, opened)
		a.Press("e")
		a.Type("half a word")
		a.Press("ctrl+b")
		if *runs != 1 {
			t.Fatalf("run %d times, want 1", *runs)
		}
		a.requirePopUp("Copy", false)
		a.RequireContains("The Editor", "half a word")
		a.requireFooter("✗ Copy failed: the disk is full")
		a.requireRow("Copy", "[✗ failed]")
		a.Advance(time.Minute) // the footer is silent again
		a.Press("esc")
		a.requireRow("Copy", "[✗ failed]")
		a.Press("enter")
		a.RequireContains("Failed: the disk is full") // nobody has read it yet
		if *runs != 1 {
			t.Fatal("the row tried again before it said why it had failed")
		}
		a.Press("esc", "enter")
		if *runs != 2 {
			t.Errorf("run %d times, want 2: now the user knows", *runs)
		}
	})
	t.Run("again from its pop-up, which is closed meanwhile", func(t *testing.T) {
		t.Parallel()
		var a *jobApp
		runs := 0
		a = newJobApp(t, shopJob{Label: "Copy", Work: func(context.Context, shop) (string, error) {
			if runs++; runs == 2 {
				a.Press("esc")
				a.requirePopUp("Copy", false)
			}
			return "", errFull
		}})
		a.Press("enter", "r")
		a.requirePopUp("Copy", true) // it opens by itself this time too
		a.RequireContains("Failed")
		if runs != 2 {
			t.Errorf("run %d times, want 2", runs)
		}
	})
	t.Run("mended by other means", func(t *testing.T) {
		t.Parallel()
		a, _ := setup(t, opened)
		a.Press("enter", "esc")
		a.requireRow("Copy", "[✗ failed]")
		a.open = true
		a.Notify()
		a.requireRow("Copy", "[✓ Open]")
	})
	t.Run("mended before anybody has read why", func(t *testing.T) {
		t.Parallel()
		a, _ := setup(t, opened)
		a.Press("e", "ctrl+b", "esc")
		a.open = true
		a.Notify()
		a.Press("enter")
		a.requirePopUp("Copy", false)
		a.requireFooter("Copy: Open. There is nothing to do.")
	})
}

// The work is over, whatever becomes of the polls: a job may restart the very thing that
// they ask.
func TestAJobAfterWhichNoPollAnswers(t *testing.T) {
	t.Parallel()
	var down error
	a := &jobApp{t: t, polled: func() {}}
	cfg := a.config(shopJob{Label: "Restart", Status: opened,
		Work: func(context.Context, shop) (string, error) { down = errors.New("no answer"); return "", nil }})
	poll := cfg.Poll
	cfg.Poll = func(ctx context.Context) (shop, error) { s, _ := poll(ctx); return s, down }
	a.Driver = dashtest.New(t, cfg, 100, 30)
	a.Press("enter")
	a.requireRow("Restart", "[✗ Closed]")
	for range 10 {
		a.Advance(time.Minute)
	}
	a.requireRow("Restart", "[✗ Closed]")
	a.Press("enter") // it was done, so it is not done again unasked
	a.RequireContains("✓ Done.", "[Enter] OK")
	a.Press("enter")
	down, a.open = nil, true
	a.Notify()
	a.requireRow("Restart", "[✓ Open]")
}

// Before the first poll nobody knows how anything stands, a job's row no more than others.
func TestAJobBeforeTheFirstPoll(t *testing.T) {
	t.Parallel()
	a := &jobApp{t: t}
	down := errors.New("no answer")
	cfg := a.config(shopJob{Label: "Restart", Status: opened, Work: func(context.Context, shop) (string, error) { return "", nil }})
	cfg.Poll = func(context.Context) (shop, error) { return shop{}, down }
	a.Driver = dashtest.New(t, cfg, 100, 30)
	a.requireRow("Restart", "")
	down = nil
	a.Notify()
	a.requireRow("Restart", "[✗ Closed]")
}

// --- A key that works everywhere ---

func TestAJobOverWhatTheUserTypes(t *testing.T) {
	t.Parallel()
	var a *jobApp
	runs := 0
	a = newJobApp(t, shopJob{ID: "job", Label: "Copy", Changes: func(shop) []string { return []string{"Copies the photos."} },
		Work: func(ctx context.Context, _ shop) (string, error) {
			runs++
			a.RequireContains("The Editor", "half a word")
			fmt.Fprintln(logs.TaskOutput(ctx), "one photo")
			a.Press("ctrl+b")
			a.RequireContains("one photo", "Running in the background.", "[Esc] Close")
			a.Press("ctrl+b", "ctrl+b") // it is up already
			a.Press("esc")
			a.RequireAbsent("one photo")
			a.RequireContains("The Editor", "half a word")
			return "Copied.", nil
		}})
	a.Press("e")
	a.Type("half a word")
	a.Press("ctrl+b", "ctrl+b") // asked once
	a.RequireContains("This will happen:")
	a.Press("esc")
	a.RequireContains("The Editor", "half a word")
	a.Press("ctrl+b", "enter")
	a.RequireContains("The Editor", "half a word")
	a.requireFooter("✓ Copied.")
	if runs != 1 {
		t.Errorf("run %d times, want 1", runs)
	}
}

// The question of r is up while the row is run with a key that works everywhere. Answered
// once the work is under way, it does not start it a second time.
func TestAJobIsNotStartedTwice(t *testing.T) {
	t.Parallel()
	var a *jobApp
	runs := 0
	a = newJobApp(t, shopJob{ID: "job", Label: "Copy", Changes: func(shop) []string { return []string{"Copies the photos."} },
		Work: func(context.Context, shop) (string, error) {
			if runs++; runs == 2 {
				a.RequireContains("This will happen:") // that of r
				a.Press("enter")
				a.RequireContains("[x] Cancel")
			}
			return "", errFull
		}})
	a.Press("enter", "enter", "r", "ctrl+b", "enter")
	if runs != 2 {
		t.Errorf("run %d times, want 2", runs)
	}
}

// --- The pop-up ---

func TestAJobsPopUpSaysEverything(t *testing.T) {
	t.Parallel()
	long := "the package server could not be reached: check the internet connection of this machine, wait a little, and then try it once more"
	tests := []struct {
		name string
		text string
		err  error
		want []string
	}{
		{"a message", "Copied 12 GB in 3 minutes.", nil, []string{"✓ Copied 12 GB in 3 minutes."}},
		{"none", "", nil, []string{"✓ Done."}},
		{"a long reason", "", errors.New(long), nil},
		{"several reasons", "", errors.Join(errors.New("no photos"), errors.New("no films")), []string{"✗ Failed: no photos", "no films"}},
		{"a message that is not true", "All copied.", errFull, []string{"✗ Failed: the disk is full", "✗ Copy failed: the disk is full"}},
		{"colours and tabs", "", errors.New("\x1b[31mred\x1b[0m\ttape\x07"), []string{"✗ Failed: red    tape"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var a *jobApp
			a = newJobApp(t, shopJob{Label: "Copy", Work: func(context.Context, shop) (string, error) { a.Press("enter"); return tt.text, tt.err }})
			a.Press("enter")
			a.RequireContains(tt.want...)
			if tt.want == nil {
				words := text.OneLine(regexp.MustCompile(`[│╭╮╰╯─]`).ReplaceAllString(a.Screen(), " "))
				if !strings.Contains(words, long) {
					t.Errorf("the reason is cut short:\n%s", a.Screen())
				}
			}
		})
	}
}

func TestWhatAJobWritesIsReadWhole(t *testing.T) {
	t.Parallel()
	t.Run("nothing", func(t *testing.T) {
		t.Parallel()
		var a *jobApp
		a = newJobApp(t, shopJob{Label: "Copy", Work: func(context.Context, shop) (string, error) {
			a.Press("enter", "o")
			a.RequireContains("Running in the background. You can close this window.")
			return "", nil
		}})
		a.Press("enter")
		a.RequireAbsent("Running in the background")
	})
	t.Run("a line wider than the pop-up", func(t *testing.T) {
		t.Parallel()
		line := strings.Repeat("0123456789", 20) + "end"
		a := newJobApp(t, shopJob{Label: "Copy", Work: func(ctx context.Context, _ shop) (string, error) {
			fmt.Fprintln(logs.TaskOutput(ctx), line)
			return "", errFull
		}})
		a.Press("enter", "o")
		if got := regexp.MustCompile(`[^0-9a-z]`).ReplaceAllString(a.Screen(), ""); !strings.Contains(got, line) {
			t.Errorf("it is cut short:\n%s", a.Screen())
		}
	})
	t.Run("thousands of lines", func(t *testing.T) {
		t.Parallel()
		var a *jobApp
		a = newJobApp(t, shopJob{Label: "Copy", Work: func(ctx context.Context, _ shop) (string, error) {
			a.Press("enter", "o")
			for i := range 20000 {
				fmt.Fprintf(logs.TaskOutput(ctx), "photo %d\n", i)
			}
			a.RequireContains("photo 19999") // follows the end
			a.Press("up", "up", "up", "up")
			a.RequireAbsent("photo 19999")
			fmt.Fprintln(logs.TaskOutput(ctx), "one more")
			a.RequireAbsent("one more") // holds its place
			a.Press("end")
			a.RequireContains("one more")
			return "Copied.", nil
		}})
		a.Press("enter")
		a.RequireContains("one more", "✓ Copied.")
		a.Press("home")
		a.RequireContains("photo 15001") // the newest 5000 lines
	})
}

// boxRows is how many rows the pop-up on screen has between its borders, or -1.
// An error may be all that a command has written. It is broken into lines once, and not for every key.
func TestALongErrorIsNotDrawnAnew(t *testing.T) {
	var why strings.Builder
	for i := range 4000 {
		fmt.Fprintf(&why, "E: line %d of many, see https://packages.example.com/%d for more about this one\n", i+1, i+1)
	}
	a := newJobApp(t, shopJob{Label: "Job", Work: func(context.Context, shop) (string, error) { return "", errors.New(why.String()) }})
	a.Press("enter")
	a.requirePopUp("Job", true)
	if n := testing.AllocsPerRun(5, func() { a.Press("pgup", "pgdown"); a.Raw() }); n > 100_000 { // a few for each line
		t.Errorf("two keys and a frame cost %.0f allocations", n)
	}
	a.Press("end")
	a.RequireContains("E: line 4000 of many")
	a.Resize(60, 30) // where the lines are broken elsewhere
	a.Press("end")
	a.RequireContains("E: line 4000 of many", "this one")
}

func boxRows(d *dashtest.Driver) int {
	top, last := regexp.MustCompile(`^│ +╭─┐ `), regexp.MustCompile(`^│ +╰─┘ `)
	from := slices.IndexFunc(d.Lines(), top.MatchString)
	return slices.IndexFunc(d.Lines(), last.MatchString) - max(from, 0) - 1
}

// While it runs, the details keep rows for what is still to come. When it is over there is none.
func TestAJobsPopUpIsAsHighAsWhatItSays(t *testing.T) {
	t.Parallel()
	var a *jobApp
	runs := 0
	a = newJobApp(t, shopJob{Label: "Copy", Work: func(ctx context.Context, _ shop) (string, error) {
		if runs++; runs == 1 {
			return "", errFull
		}
		if got := boxRows(a.Driver); got != 8 {
			t.Errorf("it begins with %d rows, want 8", got)
		}
		for i := range 9 {
			fmt.Fprintf(logs.TaskOutput(ctx), "photo %d\n", i+1)
		}
		a.Tick()
		if got := boxRows(a.Driver); got != 16 {
			t.Errorf("with 11 lines it has %d rows, want 16", got)
		}
		return "Copied.", nil
	}})
	a.Press("enter")
	if got := boxRows(a.Driver); got != 1 {
		t.Errorf("a reason of one line has %d rows:\n%s", got, a.Screen())
	}
	a.Press("o", "r")
	a.RequireContains("photo 1 ", "photo 9 ", "✓ Copied.")
	if got := boxRows(a.Driver); got != 11 {
		t.Errorf("9 lines, an empty one and the message have %d rows:\n%s", got, a.Screen())
	}
}

// However long the reason is, and wherever the user has scrolled to, the border says that it
// failed: that of the pop-up, and after o that of the details.
func TestTheBorderSaysThatAJobFailed(t *testing.T) {
	t.Parallel()
	for name, err := range map[string]error{"failed": errors.New(strings.Repeat("the disk is full, ", 20) + "END"), "well": nil} {
		var a *jobApp
		a = newJobApp(t, shopJob{Label: "Copy the Photos", Work: func(ctx context.Context, _ shop) (string, error) {
			a.Press("enter")
			a.RequireAbsent("failed")
			return strings.Repeat("a photo, ", 40) + "END", err
		}})
		a.Resize(40, 10)
		a.Press("enter")
		for _, key := range []string{"end", "home", "o", "home", "end"} {
			a.Press(key)
			if key == "end" || key == "o" {
				a.RequireContains("END")
			}
			if top := a.Lines()[1]; strings.Contains(top, "✗ failed 0:00") != (err != nil) || !strings.Contains(top, "0:00") {
				t.Errorf("%s, after %s the border says %q", name, key, top)
			}
		}
	}
}

// An address that the work writes, or that is in the reason why it failed, can be clicked.
func TestAnAddressInAJobsPopUp(t *testing.T) {
	t.Parallel()
	const one, other = "https://a.example/log", "https://b.example/a-long-way/to-the-page/that-says-more"
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		a := &jobApp{t: t, polled: func() {}}
		cfg := a.config(shopJob{Label: "Copy", Work: func(ctx context.Context, _ shop) (string, error) {
			fmt.Fprintln(logs.TaskOutput(ctx), "see "+one)
			fmt.Fprintln(logs.TaskOutput(ctx), strings.Repeat("a long line ", 9)+one)
			return "", errors.New("read " + strings.Repeat("the page ", 7) + other)
		}})
		cfg.Glyphs = glyphs
		a.Driver = dashtest.New(t, cfg, 100, 30)
		a.Press("enter", "o")
		a.RequireContains("see " + one)
		raw, n := a.Raw(), map[dashygotui.GlyphMode]int{dashygotui.GlyphsUnicode: 1}[glyphs]
		if got := strings.Count(raw, ";"+one+"\a"); got != 2*n {
			t.Errorf("glyphs %v: %d links in what it wrote, want %d", glyphs, got, 2*n)
		}
		if got := strings.Count(raw, ";"+other+"\a"); got < n || n == 0 && got > 0 {
			t.Errorf("glyphs %v: %d links in the reason", glyphs, got)
		}
	}
}

// The help says what Enter does with a job now: only one that is to be done is run.
func TestTheHelpOfAJob(t *testing.T) {
	t.Parallel()
	var a *jobApp
	help := func(want string) {
		t.Helper()
		a.Press("?")
		if got := text.OneLine(strings.NewReplacer("│", " ", "■", " ").Replace(a.Screen())); !strings.Contains(got, want) {
			t.Errorf("the help does not say %q:\n%s", want, a.Screen())
		}
		a.Press("esc")
	}
	var err error
	a = newJobApp(t, shopJob{ID: "job", Label: "Copy", Status: opened, Work: func(context.Context, shop) (string, error) {
		help("Enter shows how far it is, and what it writes.")
		a.Press("e") // so that the pop-up does not open by itself
		if err == nil {
			a.open = true
		}
		return "", err
	}})
	help("Enter runs it.")
	err = errFull
	a.Press("enter", "esc")
	help("Enter shows why it failed.")
	a.Press("enter")
	a.requirePopUp("Copy", true)
	a.Press("esc")
	help("Enter runs it.")
	err = nil
	a.Press("enter", "esc")
	help("Enter does not do it again: it is done.")
}

func TestCopyingWhatAJobWrote(t *testing.T) {
	t.Parallel()
	var a *jobApp
	a = newJobApp(t, shopJob{Label: "Copy", Work: func(ctx context.Context, _ shop) (string, error) {
		fmt.Fprint(logs.TaskOutput(ctx), "one photo\ntwo photos\n")
		return "", errFull
	}}, shopJob{Label: "Look", Work: func(context.Context, shop) (string, error) { a.Press("2", "enter"); return "", nil }})
	a.Press("enter", "y")
	if a.copied != "one photo\ntwo photos\nthe disk is full" {
		t.Errorf("copied %q", a.copied)
	}
	a.requireFooter("Copied, if your terminal allows it.")
	a.Press("esc", "2", "enter")
	a.copied = "before"
	a.Press("o", "y")
	if a.requireFooter("There is nothing to copy."); a.copied != "before" {
		t.Errorf("copied %q, but there was nothing", a.copied)
	}
}

// The pop-up and the row, in every state, on every terminal: exact rows, and in TTY mode
// nothing the console cannot show.
func TestAJobAtEverySize(t *testing.T) {
	t.Parallel()
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		a := &jobApp{t: t, polled: func() {}}
		check := func(state string) {
			t.Helper()
			for _, cols := range []int{0, 1, 5, 30, 40, 41, 60, 80, 100, 300} {
				for _, rows := range []int{0, 1, 4, 9, 10, 12, 24, 80} {
					a.Resize(cols, rows)
					lines := a.Lines()
					if want := min(cols, 1) * rows; len(lines) != want {
						t.Fatalf("%s at %dx%d: %d lines, want %d", state, cols, rows, len(lines), want)
					}
					for _, l := range lines {
						if text.Width(l) != cols {
							t.Fatalf("%s at %dx%d: a line of %d cells: %q", state, cols, rows, text.Width(l), l)
						}
						for _, r := range l {
							if glyphs == dashygotui.GlyphsTTY && cols >= 40 && r > '~' && !strings.ContainsRune("─│┌┐└┘├┤┬┴┼░▒▓█", r) {
								t.Fatalf("%s at %dx%d: %q is not for the console: %q", state, cols, rows, r, l)
							}
						}
					}
				}
			}
			a.Resize(60, 14)
		}
		ending := error(nil)
		cfg := a.config(once(t, shopJob{ID: "job", Label: "Copy", Status: opened, Changes: func(shop) []string { return []string{"Copies the photos."} },
			Work: func(ctx context.Context, _ shop) (string, error) {
				check("started")
				a.Press("ctrl+b")
				check("nothing written")
				fmt.Fprintln(logs.TaskOutput(ctx), strings.Repeat("a long line ", 30))
				logs.TaskOutput(ctx).Progress(1, 3)
				check("written")
				if ending == nil {
					a.Press("x")
					check("stopping")
					return "", ctx.Err()
				}
				return "", ending
			}}))
		cfg.Glyphs = glyphs
		a.Driver = dashtest.New(t, cfg, 60, 14)
		a.Press("enter")
		check("the question")
		a.Press("enter")
		a.RequireContains("Canceled.")
		check("stopped")
		ending = errFull
		a.Press("r", "enter")
		a.RequireContains("Failed: the disk is full")
		check("failed")
	}
}

// Its pop-up says why a job has failed, to whoever comes back. Who was in another one, or has it
// covered, is told by the footer.
func TestAJobThatFailsWhileNobodyLooks(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	var a *jobApp
	during := func() {}
	a = newJobApp(t, shopJob{ID: "job", Label: "Back Up", Work: func(ctx context.Context, _ shop) (string, error) {
		during()
		return "", errors.Join(ctx.Err(), errFull)
	}})
	during = func() { a.Advance(8 * time.Hour) }
	a.Press("enter")
	a.Advance(3 * day)
	a.requirePopUp("Back Up", true)
	a.requireFooter("1 error")
	a.Press("esc")
	a.requireFooter("[q] Quit")
	a.RequireAbsent("1 error") // they have read it

	during = func() { a.Press("e"); a.Advance(8 * time.Hour) }
	a.Press("enter")
	a.Advance(3 * day)
	a.requirePopUp("Back Up", false)
	a.Press("esc")
	a.requireFooter("[!] 1 error")
	a.Press("!")
	a.RequireContains("1 went wrong", "❯ Jan 05 04:00 ✗ Back Up failed: the disk is full (2 times since Jan 01 20:00)")
	a.Press("esc")
	a.RequireAbsent("1 error")

	during = func() { a.Press("x") } // stopping it is no error
	a.Press("enter", "r", "esc")
	a.Advance(day)
	a.RequireAbsent("1 error")
	a.Press("!")
	a.RequireContains("1 went wrong", "  Back Up: canceled")
	a.RequireAbsent("stopped") // it is one message, in one word
}
