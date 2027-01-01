package stdaddons_test

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/CeeSmag/dashygotui/text"
)

const (
	half  = 500 * time.Millisecond
	tenth = 100 * time.Millisecond
)

// slowJob is a dashboard with one job, whose ID is "job" and whose work is during.
func slowJob(t *testing.T, j shopJob, during func(a *jobApp, ctx context.Context, out *logs.Output) error) *jobApp {
	t.Helper()
	var a *jobApp
	j.ID, j.Label = "job", "Update"
	j.Work = func(ctx context.Context, _ shop) (string, error) {
		return "All is new.", during(a, ctx, logs.TaskOutput(ctx))
	}
	a = newJobApp(t, j)
	return a
}

// --- When it opens ---

// A job that takes half a second shows itself, unless the user is somewhere else or at the keys by
// then. That is settled once: nothing opens later under their hands.
func TestWhenAJobShowsItself(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   func(shopJob) dashygotui.Addon[shop]
		keys []string        // start it
		then func(a *jobApp) // in the half second after that
		open bool
	}{
		{name: "nothing happens", keys: []string{"enter"}, open: true},
		{name: "RunRow on the same page", keys: []string{"ctrl+b"}, open: true},
		{name: "a hotkey", in: func(j shopJob) dashygotui.Addon[shop] { return dashygotui.Hotkey[shop]{Key: "h", Item: j} }, keys: []string{"h"}, open: true},
		{name: "in a window", in: inWindow, keys: []string{"enter", "enter"}, open: true},
		{name: "in a window that is not open", in: inWindow, keys: []string{"ctrl+b"}, open: true}, // the user waits here
		{name: "over what the user types", keys: []string{"e", "ctrl+b"}},
		{name: "a pop-up has opened", keys: []string{"enter"}, then: func(a *jobApp) { a.Press("e"); a.Advance(time.Minute) }},
		{name: "the user moves", keys: []string{"enter"}, then: func(a *jobApp) { a.Press("down") }},
		{name: "the user has hidden it", keys: []string{"enter"}, then: func(a *jobApp) { a.Press("enter"); a.requirePopUp("Update", true); a.Press("esc") }},
		{name: "the user wants to leave", keys: []string{"enter"}, then: func(a *jobApp) { a.Press("q"); a.Advance(time.Minute) }},
		{name: "the user has moved long ago", keys: []string{"enter"}, then: func(a *jobApp) { a.Press("down"); a.Advance(time.Second) }, open: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var a *jobApp
			j := once(t, shopJob{ID: "job", Label: "Update", Work: func(context.Context, shop) (string, error) {
				if tt.then != nil {
					tt.then(a)
				} else {
					a.Advance(half - 1)
					a.requirePopUp("Update", false) // it may be over in a moment
				}
				a.Advance(half)
				a.requirePopUp("Update", tt.open)
				for a.Press("esc"); a.Contains("╭─┐ The Editor"); {
					a.Press("esc")
				}
				a.Advance(time.Minute)
				a.requirePopUp("Update", false) // hidden, or never there
				return "", nil
			}})
			var item dashygotui.Addon[shop] = j
			if tt.in != nil {
				item = tt.in(j)
			}
			a = newJobApp(t, item)
			a.Press(tt.keys...)
			a.requirePopUp("Update", false) // that it went well is in the footer
			a.requireFooter("✓ Update: done.")
		})
	}
}

// It opens where the work was started, wherever its row is: for somebody who waits there, and not for
// one who has gone on. Esc then leads back to where they were.
func TestAJobShowsItselfWhereItWasStarted(t *testing.T) {
	t.Parallel()
	for name, keys := range map[string][]string{ // on the first page; the row is on the second
		"RunRow":                       {"ctrl+b"},
		"a hotkey":                     {"h"},
		"a row that runs it":           {"1", "enter"},
		"a key of a thing in a table":  {"right", "enter", "u"},
		"and after its question":       {"right", "enter", "a", "enter"},
		"after another job from there": {"right", "enter", "o"},
		"a key of a notice":            {"n", "u"},
		"a key of a view":              {"v", "u"},
	} {
		for _, waits := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, the user waits %v", name, waits), func(t *testing.T) {
				t.Parallel()
				runs := 0
				a := startedElsewhere(t, func(a *jobApp) {
					runs++
					before := a.Lines()[2:28] // without the clock and the footer
					if !waits {
						a.Press("ctrl+g")
					}
					a.Advance(half)
					a.Advance(time.Minute)
					if a.requirePopUp("Update", waits); !waits {
						return
					}
					if a.Press("esc"); !slices.Equal(a.Lines()[2:28], before) {
						t.Errorf("Esc leads to\n%s\nwant\n%s", a.Screen(), strings.Join(before, "\n"))
					}
				})
				a.Press(keys...)
				if runs != 1 {
					t.Fatalf("it ran %d times, want 1:\n%s", runs, a.Screen())
				}
			})
		}
	}
}

// startedElsewhere is a dashboard with a job on its second page, whose work is during, and every way to
// start it from the first. ctrl+g leads to the second.
func startedElsewhere(t *testing.T, during func(a *jobApp)) *jobApp {
	t.Helper()
	a := &jobApp{t: t, polled: func() {}, during: func() {}}
	run := func(c *shopCtx) tea.Cmd { return c.RunRow("job") }
	update := dashygotui.Shortcut[shop]{Key: "u", Label: "Update", Run: run}
	cfg := a.config()
	cfg.Map.Views = []dashygotui.View[shop]{{ID: "view", Title: "A View",
		Body: func(*shopCtx, dashygotui.Size) []string { return []string{"some text"} },
		Keys: func(c *shopCtx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
			if msg.String() != "u" {
				return nil, false
			}
			return run(c), true
		}}}
	cfg.Map.Shortcuts = append(cfg.Map.Shortcuts, dashygotui.Shortcut[shop]{Key: "v", Opens: "view"},
		dashygotui.Shortcut[shop]{Key: "ctrl+g", Scope: dashygotui.ScopeEverywhere, Do: func(c *shopCtx) { c.CloseModal(); c.GotoPage("updates") }},
		dashygotui.Shortcut[shop]{Key: "n", Modal: func(*shopCtx) dashygotui.Modal[shop] {
			return &modal.Notice[shop]{Title: "News", Keys: func(*shopCtx) []dashygotui.Shortcut[shop] { return []dashygotui.Shortcut[shop]{update} }}
		}})
	ask, other := update, update
	ask.Key, ask.Ask = "a", func(*shopCtx) dashygotui.Modal[shop] { return &modal.Confirm[shop]{Title: "Sure?"} }
	other.Key, other.Run = "o", func(c *shopCtx) tea.Cmd { return c.RunRow("other") }
	things := dashygotui.Table[shop, string]{
		Columns: []dashygotui.Column[string]{{Title: "Name", Text: func(s string) string { return s }}},
		Rows:    func(shop) []string { return []string{"a thing"} },
		Key:     func(s string) string { return s },
		Keys: func(*shopCtx, string) []dashygotui.Shortcut[shop] {
			return []dashygotui.Shortcut[shop]{update, ask, other}
		},
	}
	cfg.Map.Pages = []dashygotui.Page[shop]{
		{Title: "Main", Panels: []dashygotui.Panel[shop]{
			{Title: "Rows", Items: []dashygotui.Addon[shop]{dashygotui.Option[shop]{Label: "Do It", Run: run}}},
			{Widget: dashygotui.Widget[shop]{Title: "Things", Table: things}},
		}},
		{ID: "updates", Title: "Updates", Panels: []dashygotui.Panel[shop]{{Title: "Jobs", Items: []dashygotui.Addon[shop]{
			dashygotui.Hotkey[shop]{Key: "h", Item: once(t, shopJob{ID: "job", Label: "Update", Work: func(context.Context, shop) (string, error) { during(a); return "", nil }})},
			shopJob{ID: "other", Label: "Other", Work: func(context.Context, shop) (string, error) { a.during(); return "", nil },
				OnSuccess: func(c *shopCtx, _ string) tea.Cmd { return run(c) }},
		}}}},
	}
	a.Driver = dashtest.New(t, cfg, 100, 30)
	return a
}

// Who goes on while the first of two jobs is done is not followed by the second.
func TestTheSecondJobOfAChainShowsItselfWhereTheFirstWasStarted(t *testing.T) {
	t.Parallel()
	runs := 0
	a := startedElsewhere(t, func(a *jobApp) {
		runs++
		a.Advance(time.Minute)
		a.requirePopUp("Update", false)
	})
	a.during = func() { a.Press("ctrl+g"); a.Advance(time.Minute) }
	a.Press("right", "enter", "o")
	if runs != 1 {
		t.Fatalf("it ran %d times, want 1:\n%s", runs, a.Screen())
	}
}

// The compact view of a page has no rows, but it is the page of the job.
func TestAJobShowsItselfOverTheCompactView(t *testing.T) {
	t.Parallel()
	a := &jobApp{t: t, polled: func() {}}
	cfg := a.config(dashygotui.Hotkey[shop]{Key: "h", Item: shopJob{Label: "Update", Work: func(context.Context, shop) (string, error) {
		a.RequireContains("so little room")
		a.Advance(half)
		a.requirePopUp("Update", true)
		return "", nil
	}}})
	cfg.Map.Pages[0].FallbackWhen = func(dashygotui.Size) bool { return true }
	cfg.Map.Pages[0].Fallback = func(*shopCtx, dashygotui.Size) []string { return []string{"so little room"} }
	a.Driver = dashtest.New(t, cfg, 60, 20)
	a.Press("h")
}

// While a command has the terminal nothing opens, and the time it took does not count.
func TestAJobShowsItselfAfterThePassword(t *testing.T) {
	t.Parallel()
	a := slowJob(t, shopJob{Rights: func(context.Context, shop) error { return &dashygotui.RunFirst{Cmd: password()} }},
		func(a *jobApp, _ context.Context, _ *logs.Output) error {
			a.Advance(half - tenth)
			a.requirePopUp("Update", false)
			a.Advance(tenth)
			a.requirePopUp("Update", true)
			a.RequireContains("┐ 0:00 ┌")
			return nil
		})
	a.Press("enter")
	a.Advance(time.Minute)
	a.requirePopUp("Update", false)
	a.FinishExec(nil)
	a.RequireContains("✓ All is new.", "[Enter] OK")
}

// One pop-up at a time: a second job says in its row how it goes.
func TestASecondSlowJob(t *testing.T) {
	t.Parallel()
	var a *jobApp
	a = newJobApp(t, shopJob{Label: "One", Work: func(context.Context, shop) (string, error) {
		a.Press("2", "enter")
		return "", nil
	}}, shopJob{Label: "Two", Work: func(context.Context, shop) (string, error) {
		a.Advance(time.Second)
		a.requirePopUp("One", true)
		a.requirePopUp("Two", false)
		a.requireRow("Two", "[0:01]")
		return "", nil
	}})
	a.Press("enter")
}

// No key is an answer to a pop-up that has only just opened by itself, but Esc.
func TestAKeyForThePageDoesNotStopAJob(t *testing.T) {
	t.Parallel()
	a := slowJob(t, shopJob{}, func(a *jobApp, ctx context.Context, _ *logs.Output) error {
		a.Advance(half)
		a.Press("x")
		a.requireFooter("One moment: this has only just appeared.")
		if ctx.Err() != nil {
			t.Error("x has canceled it")
		}
		a.Advance(time.Second)
		a.Press("x")
		a.RequireContains("Canceling... This can take a moment.")
		a.RequireAbsent("[x]")
		return ctx.Err()
	})
	a.Press("enter")
	a.RequireContains("Canceled.")
}

// --- What it says ---

// requireBox fails unless the rows of the pop-up are want: the top border, the text and the keys.
func (a *jobApp) requireBox(want ...string) {
	a.t.Helper()
	var got []string
	edge := regexp.MustCompile(`^│ +([╭│╰].*[╮│╯■]) +[│■]$`)
	for _, l := range a.Lines() {
		if m := edge.FindStringSubmatch(l); m != nil {
			got = append(got, strings.TrimRight(strings.Trim(m[1], "│╭╮╰╯─┐┘┌└ "), " "))
		}
	}
	if !slices.Equal(got, want) {
		a.t.Errorf("the pop-up says\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheStepsOfAJob(t *testing.T) {
	t.Parallel()
	bar := func(from, to int) string {
		return "[" + strings.Repeat("□", from) + strings.Repeat("■", to-from) + strings.Repeat("□", 41-to) + "]"
	}
	const goesOn, keys = "Running in the background. You can close this window.", "[Esc] Close [o] Details [x] Cancel"
	work := func(end func(a *jobApp, ctx context.Context) error) *jobApp {
		a := slowJob(t, shopJob{}, func(a *jobApp, ctx context.Context, out *logs.Output) error {
			out.Step("Download it", "Check it", "Start it", "Look at it")
			fmt.Fprintln(out, "from the shop")
			out.Progress(1, 4)
			a.Advance(time.Second)
			a.requireRow("Update", "[25% 0:01]")
			a.requireBox("Update ┌───┐ step 1 of 4  0:01",
				"⠋ Download it", "· Check it", "· Start it", "· Look at it", "from the shop", "", "", "", bar(0, 10)+" 25%", "", goesOn, keys)
			out.Step("Start it") // there was nothing to check
			a.Advance(200 * time.Millisecond)
			a.requireRow("Update", "[Start it 0:01]")
			a.requireBox("Update ┌───┐ step 2 of 3  0:01",
				"✓ Download it", "⠹ Start it", "· Look at it", "", "", "", "", "", bar(12, 22), "", goesOn, keys)
			for i := range 4 {
				fmt.Fprintf(out, "part %d\n\n", i+1)
			}
			a.Tick()
			a.requireBox("Update ┌───┐ step 2 of 3  0:01",
				"✓ Download it", "⠹ Start it", "· Look at it", "part 2", "part 3", "part 4", "", "", bar(12, 22), "", goesOn, keys)
			return end(a, ctx)
		})
		a.Press("enter")
		return a
	}
	work(func(*jobApp, context.Context) error { return nil }).
		requireBox("Update ┌───┐ 0:01", "✓ Download it", "✓ Start it", "", "✓ All is new.", "[Enter] OK [o] Details")
	work(func(*jobApp, context.Context) error { return errFull }).
		requireBox("Update ┌───┐ ✗ failed 0:01", "✓ Download it", "✗ Start it", "· Look at it", "part 2", "part 3", "part 4", "",
			"✗ Failed: the disk is full", "[r] Try again [o] Details [y] Copy [Esc] Close")
	work(func(a *jobApp, ctx context.Context) error { a.Press("x"); return ctx.Err() }).
		requireBox("Update ┌───┐ 0:01", "✓ Download it", "- Start it", "· Look at it", "part 2", "part 3", "part 4", "",
			"Canceled.", "[r] Again [o] Details [y] Copy [Esc] Close")
}

// The box grows only when it must, and then not for each step.
func TestTheHeightOfAJobsPopUp(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		named func(out *logs.Output, i int) // names step i of 9
		tops  int                           // how many places its top border may have
	}{
		"no steps": {func(*logs.Output, int) {}, 1},
		"announced": {func(out *logs.Output, i int) {
			out.Step(nth(i), map[bool][]string{true: {nth(1), nth(2), nth(3), nth(4), nth(5), nth(6), nth(7), nth(8)}}[i == 0]...)
		}, 1},
		"not announced": {func(out *logs.Output, i int) { out.Step(nth(i)) }, 4},
	} {
		var tops []int
		a := slowJob(t, shopJob{}, func(a *jobApp, _ context.Context, out *logs.Output) error {
			for i := range 9 {
				tt.named(out, i)
				for line := range 5 {
					a.Advance(time.Second)
					top := slices.IndexFunc(a.Lines(), func(l string) bool { return strings.Contains(l, "╭─┐ Update ") })
					if len(tops) == 0 || tops[len(tops)-1] != top {
						tops = append(tops, top)
					}
					fmt.Fprintln(out, "line", line)
				}
			}
			return nil
		})
		a.Resize(100, 40)
		a.Press("enter")
		if len(tops) > tt.tops || tops[0] < 0 {
			t.Errorf("%s: the box began in the rows %v, want %d of them at most", name, tops, tt.tops)
		}
	}
}

// While it is being canceled it has less to say, but not a row less: in a narrow window as well.
func TestCancelingKeepsTheHeight(t *testing.T) {
	t.Parallel()
	for _, cols := range []int{40, 50, 57, 100} {
		a := slowJob(t, shopJob{}, func(a *jobApp, ctx context.Context, out *logs.Output) error {
			fmt.Fprintln(out, "one line")
			a.Advance(time.Second)
			border := func(corner string) int {
				return slices.IndexFunc(a.Lines(), func(l string) bool { return strings.Contains(l, corner) })
			}
			top, bottom := border("╭─┐ Update ┌"), border("╰─┘ [Esc]")
			a.Press("x")
			a.RequireContains("Canceling... This can take a moment.", "[Esc] Close")
			a.RequireAbsent("background", "Cancel ")
			if border("╭─┐ Update ┌") != top || border("╰─┘ [Esc]") != bottom || top < 0 || bottom < 0 {
				t.Errorf("%d columns: it has moved:\n%s", cols, a.Screen())
			}
			return ctx.Err()
		})
		a.Resize(cols, 30)
		a.Press("enter")
		a.RequireContains("Canceled.")
		if a.Press("y"); a.copied != "one line\ncanceled" {
			t.Errorf("copied %q", a.copied)
		}
	}
}

func nth(i int) string { return fmt.Sprint("Step ", i+1) }

// In a small window the step under way stays, and the bar, and the keys.
func TestTheStepsOfAJobInASmallWindow(t *testing.T) {
	t.Parallel()
	a := slowJob(t, shopJob{}, func(a *jobApp, _ context.Context, out *logs.Output) error {
		out.Step("Step 0", "Step 1", "Step 2", "Step 3", "Step 4", "Step 5", "Step 6", "Step 7", "Step 8")
		for i := 1; i < 9; i++ {
			out.Step(fmt.Sprint("Step ", i))
			a.Advance(time.Second)
			a.RequireContains(fmt.Sprint(" Step ", i, " "), fmt.Sprint("step ", i+1, " of 9"), "□]", "close this window.", "[Esc] Close [o] [x] Cancel")
		}
		return errors.New("it did not start, and nobody knows why: look at what it has written, and ask somebody who can help")
	})
	a.Resize(40, 10)
	a.Press("enter")
	a.RequireContains("✗ failed", "✗ Failed: it did not", "can help") // where the user reads on
	a.Press("home")
	a.RequireContains("✓ Step 0")
	a.Press("end")
	a.RequireContains("can help", "[r] Try again")
}

// --- Its keys ---

// The result stays until the user has seen it: an Enter from before it came up does not count.
func TestTheResultOfAJobStays(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		end    error
		after  time.Duration
		key    string
		closes bool
	}{
		"Enter at once":              {nil, tenth, "enter", false},
		"Enter a moment later":       {nil, 699 * time.Millisecond, "enter", false},
		"Enter":                      {nil, 700 * time.Millisecond, "enter", true},
		"Space at once":              {nil, tenth, "space", false},
		"Esc at once":                {nil, tenth, "esc", true},
		"Enter at once on a failure": {errFull, tenth, "enter", false},
		"Enter on a failure":         {errFull, time.Hour, "enter", true},
		"any other key":              {nil, time.Hour, "x", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := slowJob(t, shopJob{}, func(a *jobApp, _ context.Context, _ *logs.Output) error { a.Advance(time.Minute); return tt.end })
			a.Press("enter")
			a.requirePopUp("Update", true)
			a.Advance(tt.after)
			a.Press(tt.key)
			a.requirePopUp("Update", !tt.closes)
		})
	}
}

// The details have all that the work wrote, with the names of the steps. o and Esc lead back.
func TestTheDetailsOfAJob(t *testing.T) {
	t.Parallel()
	runs := 0
	a := slowJob(t, shopJob{Pending: "Working on {row:job}..."}, func(a *jobApp, _ context.Context, out *logs.Output) error {
		runs++
		a.Advance(time.Second)
		if runs == 3 { // started in the details, which show it already
			a.RequireContains("Running in the background.", "[x] Cancel", "[Esc] Back")
			return errFull
		}
		a.RequireContains("⠋ Working on [1] Update...")
		out.Step("Load", "Start")
		for i := range 9 {
			fmt.Fprintln(out, "part", i+1)
		}
		for _, back := range []string{"o", "esc"} {
			a.Press("o")
			a.RequireContains("┐ step 1 of 2  0:01 ┌", "Load", "part 1 ", "part 9 ", "[x] Cancel", "[Esc] Back")
			a.Press(back)
			a.RequireContains("⠋ Load", "part 9 ", "[Esc] Close")
			a.RequireAbsent("part 1 ")
		}
		a.Press("o")
		return errFull
	})
	a.Press("enter")
	a.RequireContains("part 1 ", "Failed: the disk is full", "[r] Try again", "[y] Copy")
	a.Press("enter") // is nothing to accept
	a.RequireContains("part 1 ")
	a.Press("esc")
	a.RequireContains("✗ Load", "[Esc] Close")
	a.Press("esc")
	a.Press("enter") // it has been read, in the details
	if runs != 2 {
		t.Errorf("run %d times, want 2", runs)
	}
	a.Press("r")
	a.Press("esc", "esc")
	a.requirePopUp("Update", false) // there were two: the details and what they are opened from
}

// One that is tried again in the pop-up that says why it failed, or in its details, is shown there.
func TestAJobIsNotShownTwice(t *testing.T) {
	t.Parallel()
	for name, keys := range map[string][]string{"the pop-up": {"r"}, "the details": {"o", "r"}} {
		runs := 0
		a := slowJob(t, shopJob{}, func(a *jobApp, _ context.Context, _ *logs.Output) error {
			if runs++; runs == 2 {
				a.Advance(time.Second)
				for range keys { // as many pop-ups as there were
					a.requirePopUp("Update", true)
					a.Press("esc")
				}
				if a.popUp("Update") {
					t.Errorf("%s: there is another one:\n%s", name, a.Screen())
				}
			}
			return errFull
		})
		a.Press("enter")
		a.Press(keys...)
		if runs != 2 {
			t.Fatalf("%s: run %d times, want 2", name, runs)
		}
	}
}

// --- The row ---

func TestTheRowNamesTheStep(t *testing.T) {
	t.Parallel()
	a := slowJob(t, shopJob{Status: opened}, func(a *jobApp, _ context.Context, out *logs.Output) error {
		a.Advance(42 * time.Second)
		a.Press("esc")
		a.requireRow("Update", "[0:42]")
		out.Step("Restart your cloud")
		a.requireRow("Update", "[Restart your cloud 0:42]")
		out.Progress(63, 100)
		a.requireRow("Update", "[63% 0:42]")
		out.Progress(0, 0)
		a.Resize(40, 20)
		if row := a.row("Update"); !strings.HasPrefix(row, "[Restart") || !strings.HasSuffix(row, "…]") {
			t.Errorf("with little room the row says %q, want it cut short", row)
		}
		return nil
	})
	a.Press("enter")
}

// --- Every size ---

func TestTheStepsOfAJobAtEverySize(t *testing.T) {
	t.Parallel()
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		a := &jobApp{t: t, polled: func() {}}
		check := func(state string) {
			t.Helper()
			for _, cols := range []int{0, 1, 5, 30, 40, 41, 47, 60, 80, 300} {
				for _, rows := range []int{0, 1, 4, 9, 10, 11, 12, 16, 24, 80} {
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
		for name, end := range map[string]error{"well": nil, "failed": errors.New(strings.Repeat("the disk is full, ", 30)), "stopped": dashygotui.ErrStopped} {
			cfg := a.config(shopJob{Label: "Copy the photos of last summer to the other disk", Work: func(ctx context.Context, _ shop) (string, error) {
				out := logs.TaskOutput(ctx)
				a.Advance(time.Hour)
				check("without steps")
				for i := range 40 {
					if out.Step(strings.Repeat("a long name ", 9), "Another", nth(i)); i%8 == 0 {
						check("running")
					}
				}
				fmt.Fprintln(out, strings.Repeat("a long line ", 30))
				if glyphs == dashygotui.GlyphsUnicode {
					fmt.Fprintln(out, strings.Repeat("長い行", 30))
				}
				out.Progress(1, 3)
				check("written")
				return strings.Repeat("All is well. ", 30), end
			}})
			cfg.Glyphs = glyphs
			a.Driver = dashtest.New(t, cfg, 60, 14)
			a.Press("enter")
			a.RequireContains("[o] Details")
			check(name)
		}
	}
}

// --- What lies behind it ---

// The Enter that closes a result does nothing behind it, pressed twice or held down: the row there
// would do the work again, or undo it.
func TestNoEnterLandsBehindAResult(t *testing.T) {
	t.Parallel()
	twice := func(a *jobApp) {
		a.Advance(5 * time.Second)
		a.Press("enter")
		a.requirePopUp("Update", false)
		a.Advance(120 * time.Millisecond)
		a.Press("enter")
	}
	hold := func(a *jobApp) { // for three seconds
		for range 90 {
			a.Advance(33 * time.Millisecond)
			a.Press("enter")
		}
	}
	for name, tt := range map[string]struct {
		keys         []string
		err          error
		during, then func(a *jobApp)
		undo, open   bool // whether the row would undo it, and whether the pop-up is open still
	}{
		"twice":                             {keys: []string{"1", "enter"}, then: twice},
		"twice after a failure":             {keys: []string{"1", "enter"}, err: errFull, then: twice},
		"twice, and the row would undo it":  {keys: []string{"1", "enter"}, then: twice, undo: true},
		"twice after a hotkey":              {keys: []string{"h"}, then: twice},
		"space twice":                       {keys: []string{"1", "enter"}, then: func(a *jobApp) { a.Advance(time.Hour); a.Press("space"); a.Advance(tenth); a.Press("space") }},
		"held from before the end":          {keys: []string{"1", "enter"}, during: hold, then: hold, open: true},
		"held from before the end, failure": {keys: []string{"1", "enter"}, err: errFull, during: hold, then: hold, open: true},
		"held from a moment after the end":  {keys: []string{"1", "enter"}, then: hold, open: true},
		"held, and another key came before": {keys: []string{"h"}, then: hold, open: true},
		"held when it can be read":          {keys: []string{"1", "enter"}, then: func(a *jobApp) { a.Advance(time.Minute); hold(a) }},
		"back from its details":             {keys: []string{"1", "enter"}, then: func(a *jobApp) { a.Advance(time.Minute); a.Press("o", "esc"); twice(a) }},
		"why it failed, opened by hand":     {keys: []string{"e", "ctrl+b", "esc", "1", "enter"}, err: errFull, then: twice},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs, undone := 0, 0
			var a *jobApp
			j := shopJob{ID: "job", Label: "Update", Work: func(context.Context, shop) (string, error) {
				if runs++; runs > 1 {
					return "", nil
				}
				if a.Advance(time.Minute); tt.during != nil {
					tt.during(a)
				}
				a.open = tt.undo
				return "", tt.err
			}}
			if tt.undo {
				j.Status, j.WhenDone = opened, func(*shopCtx) tea.Cmd { undone++; return nil }
			}
			a = newJobApp(t, dashygotui.Hotkey[shop]{Key: "h", Item: j})
			a.Press(tt.keys...)
			tt.then(a)
			if runs != 1 || undone != 0 {
				t.Fatalf("the work was done %d times and undone %d times, want 1 and 0", runs, undone)
			}
			a.requirePopUp("Update", tt.open)
			a.Advance(time.Second)
			if tt.open {
				a.Press("enter") // once more, after they have let go of it
				a.requirePopUp("Update", false)
				a.Advance(time.Second)
			}
			a.Press("1", "enter") // and now they mean it
			if runs+undone != 2 {
				t.Errorf("a new Enter on the row does nothing:\n%s", a.Screen())
			}
		})
	}
}

// The result has been read in the details: who comes back from there can close it at once.
func TestTheResultIsReadInTheDetails(t *testing.T) {
	t.Parallel()
	a := slowJob(t, shopJob{}, func(a *jobApp, _ context.Context, _ *logs.Output) error {
		a.Advance(time.Second)
		a.Press("o")
		return nil
	})
	a.Press("enter")
	a.Advance(time.Minute)
	a.Press("esc")
	a.RequireContains("✓ All is new.", "[Enter] OK")
	a.Advance(tenth)
	a.Press("enter")
	a.requirePopUp("Update", false)
}

// However quickly somebody presses Enter again and again, it closes the result in the end.
func TestARestlessEnterClosesAResult(t *testing.T) {
	t.Parallel()
	restless := func(a *jobApp) {
		for range 5 {
			a.Advance(4 * tenth)
			a.Press("enter")
		}
	}
	a := slowJob(t, shopJob{}, func(a *jobApp, _ context.Context, _ *logs.Output) error { a.Advance(half); restless(a); return nil })
	a.Press("enter")
	a.requirePopUp("Update", true)
	a.Advance(4 * tenth)
	a.Press("enter")
	a.requirePopUp("Update", true) // it is not to be read yet
	a.Advance(4 * tenth)
	a.Press("enter")
	a.requirePopUp("Update", false)
}

// Where an OnSuccess leads is beneath the result.
func TestTheResultIsOverWhereOnSuccessLeads(t *testing.T) {
	t.Parallel()
	var a *jobApp
	a = newJobApp(t, dashygotui.Page[shop]{ID: "window", Title: "The Window", Panels: []dashygotui.Panel[shop]{{Title: "Inside", Items: []dashygotui.Addon[shop]{
		dashygotui.Option[shop]{Label: "A Row", Do: func(*shopCtx) { t.Error("the Enter for the result has run it") }}}}}},
		shopJob{Label: "Update", Work: func(context.Context, shop) (string, error) { a.Advance(time.Minute); return "All is new.", nil },
			OnSuccess: func(c *shopCtx, _ string) tea.Cmd { _ = c.OpenView("window"); return nil }})
	a.Press("2", "enter")
	a.RequireContains("✓ All is new.", "[Enter] OK", "The Window")
	a.Advance(time.Minute)
	a.Press("enter")
	a.Advance(tenth)
	a.Press("enter")
	a.requirePopUp("Update", false)
	a.RequireContains("The Window", "A Row")
}

// A user who hides the pop-up while the job finds out whether it needs a password does not get it
// back after that.
func TestAPasswordDoesNotBringThePopUpBack(t *testing.T) {
	t.Parallel()
	worked := false
	var a *jobApp
	a = slowJob(t, shopJob{Rights: func(context.Context, shop) error {
		a.Advance(time.Second)
		a.requirePopUp("Update", true)
		a.Press("esc")
		return &dashygotui.RunFirst{Cmd: password()}
	}}, func(a *jobApp, _ context.Context, _ *logs.Output) error {
		worked = true
		a.Advance(time.Minute)
		a.requirePopUp("Update", false)
		return nil
	})
	a.Press("enter")
	a.Advance(10 * time.Second)
	if a.FinishExec(nil); !worked {
		t.Error("there was no work")
	}
}

// What the work has left behind, a goroutine say, does not move the mark to another step. After a
// password the steps go on.
func TestAStepNamedAfterTheEndChangesNothing(t *testing.T) {
	t.Parallel()
	var left *logs.Output
	a := slowJob(t, shopJob{Rights: func(ctx context.Context, _ shop) error {
		logs.TaskOutput(ctx).Step("Ask", "Load", "Start")
		return &dashygotui.RunFirst{Cmd: password()}
	}}, func(_ *jobApp, _ context.Context, out *logs.Output) error {
		left = out
		out.Step("Load")
		return errFull
	})
	a.Press("enter")
	a.FinishExec(nil)
	a.RequireContains("✓ Ask", "✗ Load", "· Start")
	left.Step("Start", "More")
	a.Tick()
	a.RequireContains("✓ Ask", "✗ Load", "· Start")
	if lines := left.Lines(); slices.Contains(lines, "Start") {
		t.Errorf("it is in the details: %q", lines)
	}
}

// A secret that the dashboard knows is nowhere to be read, whatever the work calls its steps and
// writes, and neither is a mark that turns the direction of what comes after it.
func TestWhatNobodyMayReadOfAJob(t *testing.T) {
	t.Parallel()
	const secret, turn = "hunter22", "\u202e"
	var a *jobApp
	look := func(want ...string) {
		t.Helper()
		a.RequireContains(want...)
		a.RequireAbsent(secret, turn, "4rf7ujm8", "5tgb6yhn") // the last two are lines of a key
	}
	a = slowJob(t, shopJob{Pending: "Telling " + secret + turn + " to {row:job}..."}, func(a *jobApp, _ context.Context, out *logs.Output) error {
		a.Advance(time.Second)
		look("⠋ Telling *** to [1] Update...")
		out.Step("Greet "+secret+turn, "Wait for "+secret+turn)
		look("⠋ Greet ***", "· Wait for ***", "[Greet *** 0:01]")
		out.Step("Wait for " + secret + turn)
		fmt.Fprintln(out, "password="+secret+" "+turn+"accepted")
		look("✓ Greet ***", "⠋ Wait for ***", "password=*** accepted")
		a.Press("o")
		look("Greet ***", "password=***")
		a.Press("esc")
		fmt.Fprint(out, "the key:\nBEGIN KEY\n  4rf7ujm8\n}\n5tgb6yhn\nEND KEY\nwas read {\n") // all of it
		a.Tick()
		look("was read {")
		a.Press("o")
		look("the key:", "was read {")
		a.Press("esc")
		fmt.Fprintln(out, "key=5tgb6yhn") // and one line by itself
		a.Tick()
		look("key=***")
		return errFull
	})
	a.Press("ctrl+p", "esc") // an editor that hides it
	a.Press("enter")
	look("✗ Wait for ***", "key=***")
	a.Press("y")
	if strings.Contains(a.copied, secret) || strings.Contains(a.copied, "5tgb6yhn") || !strings.Contains(a.copied, "password=***") {
		t.Errorf("copied %q", a.copied)
	}
}
