package dashygotui_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/panel"
)

// popupsApp drives a dashboard whose key x runs open.
func popupsApp(t *testing.T, open func(*ctx) tea.Cmd, more ...dashygotui.Addon[state]) *dashtest.Driver {
	t.Helper()
	r := collect.New[state]()
	r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Open", Run: open}})
	r.Add(more...)
	return dashtest.New(t, baseConfig(r), 120, 30)
}

func confirmPop(title string, accept func(*ctx) tea.Cmd) *modal.Confirm[state] {
	return &modal.Confirm[state]{Title: title, Accept: "Go on", OnAccept: accept}
}

// list -> editor -> question, each pushed from the callback of the one before,
// which has closed itself by then.
func chain(saved *[]string) func(*ctx) tea.Cmd {
	save := func(v string) func(*ctx) tea.Cmd {
		return func(*ctx) tea.Cmd { *saved = append(*saved, v); return nil }
	}
	return func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Choice[state]{Title: "The List", Items: []modal.Item{{Label: "one"}, {Label: "two"}},
			OnSelect: func(c *ctx, _ int) tea.Cmd {
				c.PushModal(&modal.Edit[state]{Title: "The Editor", Submit: func(c *ctx, v string) tea.Cmd {
					c.PushModal(confirmPop("The Question", save(v)))
					return nil
				}})
				return nil
			}})
		return nil
	}
}

func TestEscGoesBackOnePopUpAsItWasLeft(t *testing.T) {
	t.Parallel()
	var saved []string
	d := popupsApp(t, chain(&saved))
	d.Press("x")
	d.RequireContains("The List", "Esc Cancel")
	d.Press("down", "enter")
	d.RequireContains("The Editor", "Esc Back")
	d.RequireAbsent("The List")
	d.Type("typed")
	d.Press("enter")
	d.RequireContains("The Question")
	d.Press("esc")
	d.RequireContains("The Editor", "typed") // with what was typed
	d.Press("esc")
	d.RequireContains("The List")
	if !strings.Contains(d.Screen(), "❯ [2] two") {
		t.Errorf("the list lost its place:\n%s", d.Screen())
	}
	d.Press("esc")
	d.RequireAbsent("The List", "The Editor", "The Question")
	if len(saved) != 0 {
		t.Errorf("backing out saved %q", saved)
	}
}

func TestAcceptingTheLastPopUpClosesAll(t *testing.T) {
	t.Parallel()
	var saved []string
	d := popupsApp(t, chain(&saved))
	d.Press("x", "enter")
	d.Type("v")
	d.Press("enter", "enter")
	d.RequireAbsent("The List", "The Editor", "The Question")
	if len(saved) != 1 || saved[0] != "v" {
		t.Errorf("saved %q, want v", saved)
	}
}

// OpenModal starts over, from a callback of a covered pop-up too.
func TestOpenModalStillReplaces(t *testing.T) {
	t.Parallel()
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		c.OpenModal(confirmPop("First", func(c *ctx) tea.Cmd {
			c.PushModal(confirmPop("Second", func(c *ctx) tea.Cmd {
				c.OpenModal(confirmPop("Third", nil))
				return nil
			}))
			return nil
		}))
		return nil
	})
	d.Press("x", "enter", "enter")
	d.RequireContains("Third", "Esc Cancel")
	d.Press("esc")
	d.RequireAbsent("First", "Second", "Third")
}

// A callback that wants the list back after a save says so with PopModal, whether
// the pop-up saved at once or in the background.
func TestPopModalAfterASaveReturnsToTheList(t *testing.T) {
	t.Parallel()
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Choice[state]{Title: "The List", Items: []modal.Item{{Label: "one"}},
			OnSelect: func(c *ctx, _ int) tea.Cmd {
				c.PushModal(&modal.Edit[state]{Title: "The Editor",
					Save:    func(context.Context, string) (string, error) { return "Saved.", nil },
					OnSaved: func(c *ctx, _ string) tea.Cmd { c.PopModal(); return nil }})
				return nil
			}})
		return nil
	})
	d.Press("x", "enter")
	d.Type("v")
	d.Press("enter")
	d.RequireContains("The List", "Saved.")
	d.RequireAbsent("The Editor")
}

func TestAScrolledPopUpComesBackWhereItWas(t *testing.T) {
	t.Parallel()
	var lines []string
	for i := range 90 {
		lines = append(lines, fmt.Sprintf("line-%02d", i))
	}
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Notice[state]{Title: "Long", Lines: lines, Keys: func(*ctx) []dashygotui.Shortcut[state] {
			return []dashygotui.Shortcut[state]{{Key: "a", Label: "Ask", Modal: func(*ctx) dashygotui.Modal[state] { return confirmPop("Sure?", nil) }}}
		}})
		return nil
	})
	d.Press("x", "down", "down", "down", "a")
	d.RequireContains("Sure?")
	d.Press("esc")
	d.RequireContains("line-03")
	d.RequireAbsent("line-02")
}

// waiter is a pop-up that waits for a command, as an editor waits for its save.
type waiter struct{ failed string }

func (w *waiter) HandleKey(c *ctx, _ tea.KeyPressMsg) tea.Cmd { c.PopModal(); return nil }

func (w *waiter) Render(c *ctx, _ dashygotui.Size) []string {
	return panel.Panel(c.Theme(), "Waiting", "", "", 40, 3, []string{w.failed})
}

func (w *waiter) OnResult(c *ctx, res dashygotui.TaskResult) (bool, tea.Cmd) {
	if res.Tag != "wait" {
		return false, nil
	}
	if res.Err != nil {
		w.failed = res.Err.Error()
		return true, nil
	}
	c.CloseModal()
	return true, nil
}

// unpicky is a pop-up that closes everything when any task ends, and leaves the
// result to whoever wants it.
type unpicky struct{ stubModal }

func (*unpicky) OnResult(c *ctx, _ dashygotui.TaskResult) (bool, tea.Cmd) {
	c.CloseModal()
	return false, nil
}

func TestAPopUpMayCloseThoseUnderItAndPassTheResultOn(t *testing.T) {
	t.Parallel()
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		c.OpenModal(&unpicky{})
		c.PushModal(&unpicky{})
		return c.Exec(login(), "work")
	}, dashygotui.Hook[state]{Result: func(c *ctx, r dashygotui.TaskResult) (bool, tea.Cmd) {
		c.Flash("The hook got " + r.Tag)
		return true, nil
	}})
	d.Press("x")
	d.FinishExec(nil)
	d.RequireContains("The hook got work")
	d.RequireAbsent("Really do it?")
}

// A pop-up covered while it waits still gets its result, and what covers it stays.
func TestACoveredPopUpGetsItsResult(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]error{"saved": nil, "failed": errors.New("disk full")} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := popupsApp(t, func(c *ctx) tea.Cmd { c.OpenModal(&waiter{}); return c.Exec(login(), "wait") },
				dashygotui.Shortcut[state]{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere,
					Do: func(c *ctx) { c.PushModal(confirmPop("Quit?", nil)) }})
			d.Press("x", "ctrl+o")
			d.FinishExec(end)
			d.RequireContains("Quit?")
			d.Press("esc")
			if end == nil {
				d.RequireAbsent("Waiting", "Quit?")
			} else {
				d.RequireContains("Waiting", "disk full")
			}
		})
	}
}

// The pop-up that started a task is offered the result before any other, and one that has
// been left is told as well. That takes the result from nobody, and it stays away.
func TestTheResultOfAPopUpGoesToThatPopUp(t *testing.T) {
	t.Parallel()
	type told struct{ err error }
	start := func(t *testing.T, got *[]told, next func(*ctx) tea.Cmd) *dashtest.Driver {
		return popupsApp(t, func(c *ctx) tea.Cmd {
			c.OpenModal(&worker{got: func(c *ctx, res result) tea.Cmd { *got = append(*got, told{res.Err}); return next(c) }})
			return nil
		}, dashygotui.Hook[state]{Result: func(c *ctx, r result) (bool, tea.Cmd) {
			c.Flash("The hook got " + r.Tag)
			return r.Tag == "handled", nil
		}},
			everywhere("ctrl+g", func(c *ctx) tea.Cmd { c.PushModal(&greedyModal{}); return nil }),
			everywhere("ctrl+n", func(c *ctx) tea.Cmd { c.PushModal(confirmPop("By Hand", nil)); return nil }),
			everywhere("ctrl+o", func(c *ctx) tea.Cmd { c.OpenModal(&greedyModal{}); return nil }))
	}
	t.Run("under one that takes every result", func(t *testing.T) {
		t.Parallel()
		var got []told
		d := start(t, &got, noop)
		d.Press("x", "w", "ctrl+g")
		d.FinishExec(nil)
		if len(got) != 1 {
			t.Errorf("told %d times, want once", len(got))
		}
	})
	broken := errors.New("broken")
	for name, tt := range map[string]struct {
		keys []string // after the one that starts the task
		end  error
		says string
	}{
		"left":               {keys: []string{"esc"}, says: "The hook got work"},
		"left, and failed":   {keys: []string{"esc"}, end: broken, says: "✗ broken"},
		"another took over":  {keys: []string{"ctrl+o"}},
		"opened once more":   {keys: []string{"esc", "x"}, says: "The hook got work"},
		"left, and the hook": {keys: []string{"h", "esc"}, says: "The hook got handled"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var got []told
			d := start(t, &got, noop)
			d.Press("x", "w")
			d.Press(tt.keys...)
			if slices.Contains(tt.keys, "h") {
				d.FinishExec(nil) // that of w
				got = nil
			}
			d.FinishExec(tt.end)
			if len(got) != 1 || !errors.Is(got[0].err, tt.end) {
				t.Errorf("told %v, want %v once", got, tt.end)
			}
			d.RequireContains(tt.says)
			if at := slices.Contains(tt.keys, "x"); d.Contains("Worker") != at {
				t.Errorf("on screen: %v, want %v", !at, at)
			}
		})
	}
	t.Run("what it opens then", func(t *testing.T) {
		t.Parallel()
		for _, busy := range []bool{false, true} {
			var got []told
			d := start(t, &got, func(c *ctx) tea.Cmd { c.PopModal(); c.PushModal(confirmPop("News", nil)); return nil })
			d.Press("x", "w", "esc")
			if busy {
				d.Press("ctrl+n") // what the user has open now stays, and on top
			}
			d.FinishExec(nil)
			if busy {
				d.RequireContains("By Hand")
				d.RequireAbsent("News")
				d.Press("esc")
			}
			d.RequireContains("News")
			d.Press("esc")
			d.RequireAbsent("News", "Worker", "By Hand")
		}
	})
	t.Run("one that closed before it started the task", func(t *testing.T) {
		t.Parallel()
		var got []told
		d := start(t, &got, noop)
		d.Press("x", "c")
		d.FinishExec(nil)
		if len(got) != 0 {
			t.Error("told of what it did not wait for")
		}
	})
}

// worker is a pop-up that starts a task on w, or on h one that a hook takes, and closes
// before it does so on c.
type worker struct {
	got   func(*ctx, result) tea.Cmd
	waits int // the tasks it waits for
}

func (w *worker) HandleKey(c *ctx, msg tea.KeyPressMsg) tea.Cmd {
	if k := msg.String(); k == "w" || k == "h" || k == "c" {
		w.waits++
	}
	switch msg.String() {
	case "w":
		return c.Exec(login(), "work")
	case "h":
		return c.Exec(login(), "handled")
	case "c":
		c.CloseModal()
		return c.Exec(login(), "work")
	case "esc":
		c.PopModal()
	}
	return nil
}

func (w *worker) Render(c *ctx, _ dashygotui.Size) []string {
	return panel.Panel(c.Theme(), "Worker", "", "", 40, 3, nil)
}

func (w *worker) OnResult(c *ctx, res result) (bool, tea.Cmd) {
	if w.waits == 0 {
		return false, nil
	}
	w.waits--
	return true, w.got(c, res)
}

// longTask is what an application keeps about work that takes minutes: it belongs
// to the dashboard, not to the pop-up that shows it.
type longTask struct {
	running bool
	failed  bool
	lines   []string
	starts  int
}

// A pop-up that follows a task: it shows the last lines, has keys of its own that
// come and go, and can be left and opened again while the task goes on.
func TestANoticeFollowsALongTask(t *testing.T) {
	t.Parallel()
	task := func(c *ctx) *longTask { return dashygotui.Local[longTask](c, "long") }
	start := func(c *ctx) tea.Cmd {
		j := task(c)
		*j = longTask{running: true, starts: j.starts + 1}
		return c.Exec(login(), "long")
	}
	follow := func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Notice[state]{
			Tail: true,
			Content: func(c *ctx, _ int) (string, string, []string) {
				return "Installing", "", task(c).lines
			},
			Keys: func(c *ctx) []dashygotui.Shortcut[state] {
				if task(c).running {
					return []dashygotui.Shortcut[state]{{Key: "c", Label: "Cancel task", Tone: dashygotui.ToneDanger,
						Do: func(c *ctx) { task(c).lines = append(task(c).lines, "cancelling") }}}
				}
				return []dashygotui.Shortcut[state]{{Key: "r", Label: "Retry", Run: start}}
			},
		})
		if task(c).running {
			return nil
		}
		return start(c)
	}
	var app *ctx
	d := popupsApp(t, follow, dashygotui.Hook[state]{
		Tick: func(c *ctx, _ time.Time) tea.Cmd { app = c; return nil },
		Result: func(c *ctx, r dashygotui.TaskResult) (bool, tea.Cmd) {
			task(c).running, task(c).failed = false, r.Err != nil
			return true, nil
		}})
	d.Tick()
	write := func(n int) {
		for range n {
			j := task(app)
			j.lines = append(j.lines, fmt.Sprintf("out-%03d", len(j.lines)))
		}
	}

	d.Press("x")
	write(100)
	d.RequireContains("out-099", "[c] Cancel task", "[Esc] Close")
	d.RequireAbsent("out-000", "[r] Retry")
	d.Press("enter", "space") // a stray key does not close it
	d.RequireContains("Installing")

	d.Press("up", "up") // held while lines are added
	write(50)
	d.RequireContains("out-097")
	d.RequireAbsent("out-099")
	d.Press("end")
	write(1)
	d.RequireContains("out-150") // and following again

	d.Press("esc")
	d.RequireAbsent("Installing")
	d.Press("x") // the row is not held by the task; its pop-up shows it again
	d.RequireContains("Installing", "out-150")
	if n := len(d.Execs()); n != 1 {
		t.Fatalf("%d tasks in flight, want the one still running", n)
	}
	d.Press("c")
	d.RequireContains("cancelling")
	d.FinishExec(errors.New("stopped"))
	d.RequireContains("[r] Retry")
	d.RequireAbsent("[c] Cancel task")
	d.Press("r")
	if n := len(d.Execs()); n != 1 || task(app).starts != 2 {
		t.Errorf("retry: %d tasks in flight, %d starts", n, task(app).starts)
	}
}

// OnClose runs however the notice is closed, once.
func TestNoticeOnClose(t *testing.T) {
	t.Parallel()
	for _, k := range []string{"esc", "q", "b"} {
		closed := 0
		d := popupsApp(t, func(c *ctx) tea.Cmd {
			c.OpenModal(&modal.Notice[state]{Title: "Live", Lines: []string{"text"},
				OnClose: func(*ctx) tea.Cmd { closed++; return nil }})
			return nil
		})
		d.Press("x", "enter", "space", k)
		d.RequireAbsent("Live")
		if closed != 1 {
			t.Errorf("%s: OnClose ran %d times", k, closed)
		}
	}
}

// oneChoice is a list whose OnSelect is next.
func oneChoice(next func(*ctx) tea.Cmd) *modal.Choice[state] {
	return &modal.Choice[state]{Title: "The List", Items: []modal.Item{{Label: "one"}}, OnSelect: func(c *ctx, _ int) tea.Cmd { return next(c) }}
}

// savedEdit is an editor whose Save succeeds and whose OnSaved is next.
func savedEdit(next func(*ctx) tea.Cmd) *modal.Edit[state] {
	return &modal.Edit[state]{Title: "The Editor", Initial: "typed",
		Save:    func(context.Context, string) (string, error) { return "Saved.", nil },
		OnSaved: func(c *ctx, _ string) tea.Cmd { return next(c) }}
}

// question is a pop-up for Context.Ask.
func question() *modal.Confirm[state] {
	return &modal.Confirm[state]{Title: "The Question", Accept: "Yes"}
}

// What a callback opens goes over the pop-up it belongs to, though that has closed
// itself: the way back in a flow. What is saved, or left with Esc, is done with.
func TestWhereACallbackGoesBackTo(t *testing.T) {
	t.Parallel()
	push := func(c *ctx) tea.Cmd { c.PushModal(confirmPop("The Next", nil)); return nil }
	ask := func(c *ctx) tea.Cmd {
		return c.Ask(question(), func(c *ctx) tea.Cmd { c.Flash("Went on."); return nil })
	}
	overTheList := func(mod func(next func(*ctx) tea.Cmd) dashygotui.Modal[state], next func(*ctx) tea.Cmd) func(*ctx) tea.Cmd {
		return func(c *ctx) tea.Cmd { c.OpenModal(oneChoice(nil)); c.PushModal(mod(next)); return nil }
	}
	editor := func(next func(*ctx) tea.Cmd) dashygotui.Modal[state] { return savedEdit(next) }
	open := func(mod dashygotui.Modal[state]) func(*ctx) tea.Cmd {
		return func(c *ctx) tea.Cmd { c.OpenModal(mod); return nil }
	}
	tests := []struct {
		name string
		run  func(*ctx) tea.Cmd
		keys []string // after the key that opens the first pop-up
		want string   // what is open then, or nothing
		says string   // what the footer says then
	}{
		{name: "a step, left", run: open(oneChoice(push)), keys: []string{"enter", "esc"}, want: "The List"},
		{name: "a step, taken", run: open(oneChoice(push)), keys: []string{"enter", "enter"}},
		{name: "a question, refused", run: open(oneChoice(ask)), keys: []string{"enter", "esc"}, want: "The List"},
		{name: "a question, accepted", run: open(oneChoice(ask)), keys: []string{"enter", "enter"}, says: "Went on."},
		{name: "a question, then a step, left", keys: []string{"enter", "enter", "esc"}, want: "The List",
			run: open(oneChoice(func(c *ctx) tea.Cmd { return c.Ask(question(), push) }))},

		{name: "saved, then a pop-up", run: open(savedEdit(push)), keys: []string{"enter", "esc"}, says: "Saved."},
		{name: "saved, then a question, refused", run: open(savedEdit(ask)), keys: []string{"enter", "esc"}, says: "Saved."},
		{name: "saved, then a question, accepted", run: open(savedEdit(ask)), keys: []string{"enter", "enter"}, says: "Went on."},
		{name: "saved over a list, then a question, refused", run: overTheList(editor, ask), keys: []string{"enter", "esc"}},
		{name: "saved over a list, back to it, then a question, refused", keys: []string{"enter", "esc"}, want: "The List",
			run: overTheList(editor, func(c *ctx) tea.Cmd { c.PopModal(); return ask(c) })},

		{name: "left, then a pop-up, left", keys: []string{"esc", "esc"},
			run: open(&modal.Confirm[state]{Title: "First", OnCancel: push})},
		{name: "back more often than there are pop-ups", keys: []string{"enter"},
			run: overTheList(editor, func(c *ctx) tea.Cmd { c.PopModal(); c.PopModal(); c.PopModal(); return nil })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := popupsApp(t, tt.run)
			d.Press("x")
			d.Press(tt.keys...)
			for _, title := range []string{"First", "The List", "The Editor", "The Next", "The Question"} {
				if got := d.Contains(title); got != (title == tt.want) {
					t.Fatalf("%s open = %v:\n%s", title, got, d.Screen())
				}
			}
			d.RequireContains(tt.says)
		})
	}
}

// Accept and PopModal work in any callback, and leave nothing behind that a later
// PushModal could bring back.
func TestAcceptFromAShortcut(t *testing.T) {
	t.Parallel()
	d := popupsApp(t, func(c *ctx) tea.Cmd { c.PushModal(confirmPop("New", nil)); return nil },
		dashygotui.Shortcut[state]{Key: "a", Run: func(c *ctx) tea.Cmd {
			c.OpenModal(confirmPop("Old", nil))
			return c.Ask(question(), func(c *ctx) tea.Cmd { c.Flash("Went on."); return nil })
		}},
		dashygotui.Shortcut[state]{Key: "ctrl+y", Scope: dashygotui.ScopeEverywhere, Run: func(c *ctx) tea.Cmd {
			cmd, asked := c.Accept()
			if !asked {
				c.Flash("Nothing to accept.")
			}
			return cmd
		}},
		dashygotui.Shortcut[state]{Key: "ctrl+k", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { c.CloseModal() }})
	d.Press("ctrl+y")
	d.RequireContains("Nothing to accept.")
	d.Press("a", "ctrl+y")
	d.RequireContains("Old", "Went on.")
	d.RequireAbsent("The Question")
	d.Press("ctrl+y")
	d.RequireContains("Old", "Nothing to accept.") // not a question: it stays
	d.Press("ctrl+k", "x", "esc")
	d.RequireAbsent("Old", "New")
}

// A task that ends while the user types may open something: PushModal and Ask leave
// the text alone, OpenModal takes its place.
func TestWhatATaskOpensWhileTheUserTypes(t *testing.T) {
	t.Parallel()
	opens := map[string]func(*ctx) tea.Cmd{
		"PushModal": func(c *ctx) tea.Cmd { c.PushModal(confirmPop("News", nil)); return nil },
		"Ask":       func(c *ctx) tea.Cmd { return c.Ask(&modal.Confirm[state]{Title: "News"}, noop) },
		"OpenModal": func(c *ctx) tea.Cmd { c.OpenModal(confirmPop("News", nil)); return nil },
	}
	for name, open := range opens {
		for _, from := range []string{"then", "Result hook"} {
			t.Run(name+" from a "+from, func(t *testing.T) {
				t.Parallel()
				d := popupsApp(t, func(c *ctx) tea.Cmd {
					if from == "then" {
						return c.Exec(login(), "", func(c *ctx, _ dashygotui.TaskResult) tea.Cmd { return open(c) })
					}
					return c.Exec(login(), "news")
				},
					dashygotui.Hook[state]{Result: func(c *ctx, _ dashygotui.TaskResult) (bool, tea.Cmd) { return true, open(c) }},
					dashygotui.Shortcut[state]{Key: "e", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Edit[state]{Title: "The Editor"} }})
				d.Press("x", "e")
				d.Type("half a wo")
				d.FinishExec(nil)
				d.RequireContains("News")
				d.Press("esc")
				d.RequireAbsent("News")
				if name == "OpenModal" {
					d.RequireAbsent("The Editor")
					return
				}
				d.Type("rd")
				d.RequireContains("The Editor", "half a word")
			})
		}
	}
}

// What the end of a task opens while the user is at the keys was not there when they chose
// the next key. It takes none but Esc until they have paused for a second.
func TestAKeyOnItsWayAnswersNothing(t *testing.T) {
	t.Parallel()
	yes := func(c *ctx) tea.Cmd { c.Flash("Said yes."); return nil }
	ask := func(c *ctx) tea.Cmd { return c.Ask(question(), yes) }
	// Each is a row whose task has a command in the terminal, and asks once that has ended.
	ways := map[string]func(*ctx) tea.Cmd{
		"then": func(c *ctx) tea.Cmd {
			return c.Exec(login(), "", func(c *ctx, _ result) tea.Cmd { return ask(c) })
		},
		"a then that opens in place of the rest": func(c *ctx) tea.Cmd {
			return c.Exec(login(), "", func(c *ctx, _ result) tea.Cmd { c.OpenModal(confirmPop("The Question", yes)); return nil })
		},
		"a then that runs a row": func(c *ctx) tea.Cmd {
			return c.Exec(login(), "", func(c *ctx, _ result) tea.Cmd { return c.RunRow("asks") })
		},
		"the second task of a chain": func(c *ctx) tea.Cmd {
			return c.Exec(login(), "", func(c *ctx, _ result) tea.Cmd {
				return c.RunTask("", "", ok, func(c *ctx, _ result) tea.Cmd { return ask(c) })
			})
		},
		"a Result hook": func(c *ctx) tea.Cmd { return c.Exec(login(), "hook") },
		"the pop-up that waited for it": func(c *ctx) tea.Cmd {
			c.OpenModal(&asker{next: ask})
			return c.Exec(login(), "wait")
		},
	}
	start := func(t *testing.T, way func(*ctx) tea.Cmd) *dashtest.Driver {
		return popupsApp(t, way, option{ID: "asks", Label: "Asks", Ask: func(*ctx) dashygotui.Modal[state] { return question() }, Run: yes},
			dashygotui.Hook[state]{Result: func(c *ctx, r result) (bool, tea.Cmd) {
				if r.Tag != "hook" {
					return false, nil
				}
				return true, ask(c)
			}},
			everywhere("ctrl+e", func(c *ctx) tea.Cmd { c.PushModal(&modal.Edit[state]{Title: "The Editor"}); return nil }),
			everywhere("ctrl+n", func(c *ctx) tea.Cmd { c.PushModal(confirmPop("By Hand", yes)); return nil }))
	}
	for name, way := range ways {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			typing := func(t *testing.T) *dashtest.Driver {
				d := start(t, way)
				d.Press("x")
				if !strings.Contains(name, "waited") { // that one is typed into itself
					d.Press("ctrl+e")
				}
				d.Type("half a wa")
				d.FinishExec(nil)
				d.RequireContains("The Question")
				return d
			}
			t.Run("typed on", func(t *testing.T) {
				t.Parallel()
				d := typing(t)
				d.Type("y")
				d.Press("enter")
				d.Send(tea.PasteMsg{Content: "y"})
				d.RequireContains("The Question")
				d.RequireAbsent("Said yes.")
				d.Press("esc")
				d.RequireAbsent("The Question")
			})
			t.Run("after a pause", func(t *testing.T) {
				t.Parallel()
				d := typing(t)
				for range 3 {
					d.Advance(999 * time.Millisecond)
					d.Press("enter") // not a pause yet, and the next one starts with this key
				}
				d.RequireAbsent("Said yes.")
				d.Advance(time.Second)
				d.Press("enter")
				d.RequireContains("Said yes.")
				d.RequireAbsent("The Question")
			})
			t.Run("the way out of the program", func(t *testing.T) {
				t.Parallel()
				d := typing(t)
				d.Press("ctrl+c")
				if !d.Quit() {
					t.Error("the force-quit key does not quit")
				}
			})
			t.Run("one opened by hand over it", func(t *testing.T) {
				t.Parallel()
				d := typing(t)
				d.Press("ctrl+n")
				d.RequireContains("By Hand")
				d.Press("enter")
				d.RequireContains("Said yes.")
			})
			t.Run("nothing typed for a second", func(t *testing.T) {
				t.Parallel()
				d := start(t, way)
				d.Press("x", "a")
				d.Advance(time.Second)
				d.FinishExec(nil)
				d.Press("enter")
				d.RequireContains("Said yes.")
			})
			t.Run("the last key started the task", func(t *testing.T) {
				t.Parallel()
				d := start(t, way)
				d.Press("tab", "tab", "tab", "x")
				d.FinishExec(nil)
				d.Press("enter")
				d.RequireContains("Said yes.")
			})
		})
	}
}

// A key that is pressed twice, or held, does not answer what it has just opened.
func TestTheKeyThatOpenedAPopUp(t *testing.T) {
	t.Parallel()
	type press struct {
		after time.Duration
		key   string
	}
	held := func(first time.Duration, n int) (keys []press) {
		keys = append(keys, press{first, "enter"})
		for range n {
			keys = append(keys, press{33 * time.Millisecond, "enter"})
		}
		return keys
	}
	const ms = time.Millisecond
	tests := []struct {
		name string
		keys []press // after the Enter that opens the question
		yes  bool
	}{
		{"on a clock that stands still", []press{{0, "enter"}}, true},
		{"pressed twice", []press{{80 * ms, "enter"}}, false},
		{"pressed again and again", []press{{200 * ms, "enter"}, {200 * ms, "enter"}, {200 * ms, "enter"}}, false},
		{"pressed once more in time", []press{{80 * ms, "enter"}, {700 * ms, "enter"}}, true},
		{"read quickly", []press{{700 * ms, "enter"}}, true},
		{"held", held(250*ms, 100), false},
		{"held on a slow keyboard", held(660*ms, 100), false},
		{"held, let go and pressed", append(held(660*ms, 100), press{150 * ms, "enter"}), true},
		{"another key", []press{{ms, "y"}}, true},
		{"another key and then this one", []press{{ms, "a"}, {ms, "enter"}}, false},
		{"an answer to it and then this one", []press{{300 * ms, "a"}, {300 * ms, "enter"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			said := 0
			r := collect.New[state]()
			r.Row("actions", option{Label: "Wipe", Do: func(*ctx) { said++ }, Ask: func(*ctx) dashygotui.Modal[state] { return question() }})
			d := dashtest.New(t, baseConfig(r), 120, 30)
			d.Press("1", "enter")
			for _, k := range tt.keys {
				d.Advance(k.after)
				d.Press(k.key)
			}
			if said != map[bool]int{true: 1}[tt.yes] || d.Contains("The Question") == tt.yes {
				t.Errorf("said yes %d times, want %v:\n%s", said, tt.yes, d.Screen())
			}
		})
	}
	t.Run("a task that ends at once", func(t *testing.T) {
		t.Parallel()
		said := 0
		ask := func(c *ctx, _ result) tea.Cmd {
			return c.Ask(question(), func(*ctx) tea.Cmd { said++; return nil })
		}
		r := collect.New[state]()
		r.Row("actions", option{Label: "Wipe", Run: func(c *ctx) tea.Cmd { return c.RunTask("", "", ok, ask) }})
		d := dashtest.New(t, baseConfig(r), 120, 30)
		d.Press("1", "enter")
		d.RequireContains("The Question")
		d.Advance(80 * ms)
		d.Press("enter")
		if said != 0 {
			t.Error("the second of two Enters answered the question")
		}
		d.Press("esc")
		d.RequireAbsent("The Question")
	})
}

// A pop-up that has opened by itself has not been read yet, whatever was pressed before it came. One
// that the user has opened takes their next key, if it is another one.
func TestAPopUpThatCameByItselfTakesNoHastyEnter(t *testing.T) {
	t.Parallel()
	const at, soon, later = 0, 699 * time.Millisecond, 700 * time.Millisecond
	news := func(c *ctx) func() {
		c.PushModal(&modal.Notice[state]{Title: "News", Lines: []string{"Version 2 is installed."}})
		return nil
	}
	field := func(c *ctx) func() { c.PushModal(&modal.Edit[state]{Title: "News"}); return nil }
	for name, tt := range map[string]struct {
		opens  func(*ctx) func()
		task   bool   // the end of a task opens it, and not the Session of the page
		turn   string // the key that brings the user to that page, or none when the dashboard opens with it
		after  time.Duration
		key    string
		closes bool
	}{
		"Enter at the start":             {news, false, "", soon, "enter", false},
		"Enter when it can be read":      {news, false, "", later, "enter", true},
		"Space at the start":             {news, false, "", soon, "space", false},
		"Esc at the start":               {news, false, "", soon, "esc", true},
		"q at the start":                 {news, false, "", soon, "q", true},
		"a clock that stands still":      {news, false, "", at, "enter", true},
		"the user has turned the page":   {news, false, "tab", soon, "enter", true},
		"Enter after a task":             {news, true, "", soon, "enter", false},
		"Enter some time after a task":   {news, true, "", later, "enter", true},
		"Enter in a field":               {field, false, "", soon, "enter", false},
		"Enter in a field, some time on": {field, false, "", later, "enter", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := collect.New[state]()
			r.Add(dashygotui.Hotkey[state]{Key: "x", Item: option{Label: "Work", Run: func(c *ctx) tea.Cmd {
				return c.RunTask("work", "", ok, func(c *ctx, _ result) tea.Cmd { tt.opens(c); return nil })
			}}})
			cfg := baseConfig(r)
			switch {
			case tt.task:
			case tt.turn == "":
				cfg.Map.Pages[0].Session = tt.opens
			default:
				cfg.Map.Pages[1].Session = tt.opens
			}
			d := dashtest.New(t, cfg, 120, 30)
			if tt.task {
				d.Press("x")
			} else if tt.turn != "" {
				d.Press(tt.turn)
			}
			d.RequireContains("┐ News ┌")
			d.Advance(tt.after)
			d.Press(tt.key)
			if d.Contains("┐ News ┌") == tt.closes {
				t.Fatalf("after %v %s has closed it = %v, want %v:\n%s", tt.after, tt.key, !tt.closes, tt.closes, d.Screen())
			}
			if !tt.closes {
				d.RequireContains("One moment: this has only just appeared.")
			}
		})
	}
	t.Run("a space is typed", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(collect.New[state]())
		cfg.Map.Pages[0].Session = field
		d := dashtest.New(t, cfg, 120, 30)
		d.Advance(soon)
		d.Press("a", "space", "b")
		d.RequireContains("a b")
	})
}

// The Enter that closes what came by itself does nothing behind it when it is pressed twice or held
// down. Behind a pop-up that the user has opened it does what it always did.
func TestTheEnterThatClosedWhatCameByItself(t *testing.T) {
	t.Parallel()
	const byItself, byKey = true, false
	twice := func(d *dashtest.Driver) { d.Press("enter"); d.Advance(120 * time.Millisecond); d.Press("enter") }
	held := func(d *dashtest.Driver) {
		for range 60 {
			d.Press("enter")
			d.Advance(33 * time.Millisecond)
		}
	}
	notice := func() dashygotui.Modal[state] { return &modal.Notice[state]{Title: "News", Lines: []string{"text"}} }
	question := func() dashygotui.Modal[state] { return confirmPop("News", nil) }
	for name, tt := range map[string]struct {
		pop   func() dashygotui.Modal[state]
		self  bool
		press func(d *dashtest.Driver)
		runs  int // how often the row behind it was run, the first time included
	}{
		"a notice, twice":           {notice, byItself, twice, 1},
		"a notice, held":            {notice, byItself, held, 1},
		"a question, twice":         {question, byItself, twice, 1},
		"what a row opened, closed": {notice, byKey, twice, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs := 0
			d := popupsApp(t, func(c *ctx) tea.Cmd {
				if runs++; runs > 1 {
					return nil
				}
				if !tt.self {
					c.PushModal(tt.pop())
					return nil
				}
				return c.RunTask("work", "", ok, func(c *ctx, _ result) tea.Cmd { c.PushModal(tt.pop()); return nil })
			})
			d.Press("1", "enter")
			d.RequireContains("┐ News ┌")
			d.Advance(5 * time.Second)
			tt.press(d)
			d.RequireAbsent("┐ News ┌")
			if runs != tt.runs {
				t.Fatalf("the row behind it was run %d times, want %d", runs, tt.runs)
			}
			d.Advance(time.Second)
			d.Press("enter")
			if runs != tt.runs+1 {
				t.Errorf("a new Enter on the row does nothing:\n%s", d.Screen())
			}
		})
	}
}

// A terminal sends two Esc that arrive together, from a held key say, as Alt+Esc.
func TestTwoEscAtOnceAreAnEsc(t *testing.T) {
	t.Parallel()
	d := popupsApp(t, func(c *ctx) tea.Cmd { c.OpenModal(question()); return nil }, textView("log", "Log"), shortcutT{Key: "v", Opens: "log"})
	twice := tea.KeyPressMsg{Code: tea.KeyEscape, Mod: tea.ModAlt}
	d.Press("x")
	d.Send(twice)
	d.RequireAbsent("The Question")
	d.Press("v")
	d.RequireContains("the body of Log")
	d.Send(twice)
	d.RequireAbsent("the body of Log")
}

// The question of OnForceQuit comes over an editor, once however often the key is
// pressed. Whatever else OnForceQuit does, it does every time.
func TestOnForceQuitOverAPopUp(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	r.Add(shortcutT{Key: "e", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Edit[state]{Title: "The Editor"} }})
	cfg, calls := baseConfig(r), 0
	cfg.OnForceQuit = func(c *ctx) tea.Cmd {
		if calls++; calls < 4 {
			c.PushModal(question())
		}
		return nil
	}
	d := dashtest.New(t, cfg, 120, 30)
	d.Press("e")
	d.Type("typed")
	d.Press("ctrl+c", "ctrl+c", "ctrl+c")
	d.RequireContains("The Question")
	d.Press("ctrl+c") // it opens nothing this time, and closes nothing
	d.RequireContains("The Question")
	d.Press("esc")
	d.RequireContains("The Editor", "typed")
	d.RequireAbsent("The Question")
	if calls != 4 {
		t.Errorf("called %d times, want 4", calls)
	}
}

// Two that came together are read one after the other: one pause is enough.
func TestOnePauseIsEnough(t *testing.T) {
	t.Parallel()
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		return c.Exec(login(), "", func(c *ctx, _ result) tea.Cmd {
			c.PushModal(&modal.Notice[state]{Title: "First"})
			c.PushModal(&modal.Notice[state]{Title: "Second"})
			return nil
		})
	})
	d.Press("x", "tab")
	d.FinishExec(nil)
	d.Press("enter")
	d.RequireContains("Second")
	d.Advance(time.Second)
	d.Press("enter")
	d.RequireContains("First")
	d.Press("enter")
	d.RequireAbsent("First", "Second")
}

// asker is a pop-up that goes on with next when its command has ended.
type asker struct {
	stubModal
	next func(*ctx) tea.Cmd
}

func (a *asker) OnResult(c *ctx, res result) (bool, tea.Cmd) {
	if res.Tag != "wait" {
		return false, nil
	}
	return true, a.next(c)
}

// Pop-ups stay open when the page or window under them changes, and a question still
// knows whose tasks it starts.
func TestPopUpsStayWhenThePageChanges(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	r.Row("actions", option{Label: "Erase", Run: func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Edit[state]{Title: "The Editor", Initial: "typed"})
		return nil
	}}, option{ID: "wipe", Label: "Wipe", Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "") },
		Ask: func(*ctx) dashygotui.Modal[state] { return question() }})
	everywhere := func(key string, do func(*ctx)) dashygotui.Shortcut[state] {
		return dashygotui.Shortcut[state]{Key: key, Scope: dashygotui.ScopeEverywhere, Do: do}
	}
	r.Add(plainView(r, "window"),
		everywhere("ctrl+w", func(c *ctx) { _ = c.OpenView("window") }),
		everywhere("ctrl+p", func(c *ctx) { c.GotoPage("setup") }),
		dashygotui.Shortcut[state]{Key: "ctrl+a", Scope: dashygotui.ScopeEverywhere, Run: func(c *ctx) tea.Cmd { return c.RunRow("wipe") }})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Type("1")
	d.Press("enter", "ctrl+a", "ctrl+w")
	d.RequireContains("The Question")
	d.Press("ctrl+p")
	d.RequireContains("The Question", "Quick Actions")
	d.Press("enter")
	d.RequireContains("The Editor", "typed")
	d.Press("esc")
	d.RequireAbsent("The Editor")
	d.Type("2")
	d.Press("enter")
	d.RequireContains("Wipe is still running.")
	if n := len(d.Execs()); n != 1 {
		t.Errorf("%d tasks, want 1", n)
	}
}

// A row is busy with the tasks it starts, also after a question. Opening a pop-up
// frees it, so that running it again can show how far they are.
func TestWhichPopUpsFreeTheirRow(t *testing.T) {
	t.Parallel()
	work := func(c *ctx) tea.Cmd { return c.Exec(login(), "work") }
	push := func(c *ctx) { c.PushModal(&stubModal{}) }
	tests := []struct {
		name string
		opt  option
		keys []string // runs the row and leaves what it opened
		held bool
	}{
		{name: "a pushed pop-up", keys: []string{"x", "esc"},
			opt: option{Run: func(c *ctx) tea.Cmd { cmd := work(c); push(c); return cmd }}},
		{name: "no pop-up", keys: []string{"x"}, held: true,
			opt: option{Run: func(c *ctx) tea.Cmd { cmd := work(c); c.PushModal(nil); return cmd }}},
		{name: "a question", keys: []string{"x", "enter"}, held: true,
			opt: option{Run: work, Ask: func(*ctx) dashygotui.Modal[state] { return question() }}},
		{name: "a question of its Run", keys: []string{"x", "enter"}, held: true,
			opt: option{Run: func(c *ctx) tea.Cmd { return c.Ask(question(), work) }}},
		{name: "a question, then a pop-up", keys: []string{"x", "enter", "esc"},
			opt: option{Run: func(c *ctx) tea.Cmd { cmd := work(c); push(c); return cmd },
				Ask: func(*ctx) dashygotui.Modal[state] { return question() }}},
		{name: "a pop-up, then a question over it", keys: []string{"x", "enter", "esc"},
			opt: option{Run: func(c *ctx) tea.Cmd { push(c); return c.Ask(question(), work) }}},
		{name: "a chain that opens one in the end", keys: []string{"x"},
			opt: option{Run: func(c *ctx) tea.Cmd {
				return tea.Batch(work(c), c.RunTask("", "", func(context.Context) (string, error) { return "", nil },
					func(c *ctx, _ dashygotui.TaskResult) tea.Cmd { return c.Ask(question(), noop) }))
			}}, held: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := collect.New[state]()
			tt.opt.Label = "Wipe"
			r.Add(dashygotui.Hotkey[state]{Key: "x", Item: tt.opt})
			d := dashtest.New(t, baseConfig(r), 120, 30)
			d.Press(tt.keys...)
			if d.Contains("The Question") {
				d.Press("esc")
			}
			if n := len(d.Execs()); n != 1 {
				t.Fatalf("%d tasks, want 1:\n%s", n, d.Screen())
			}
			d.Press("x")
			if got := d.Contains("Wipe is still running."); got != tt.held {
				t.Errorf("held = %v, want %v:\n%s", got, tt.held, d.Screen())
			}
		})
	}
}

// A pop-up written before pop-ups could be stacked gets every key while it is on
// top, and its CloseModal closes them all.
func TestAPopUpThatKnowsNothingOfOthers(t *testing.T) {
	t.Parallel()
	old := &stubModal{}
	d := popupsApp(t, func(c *ctx) tea.Cmd { c.OpenModal(&modal.Edit[state]{Title: "The Editor"}); return nil },
		dashygotui.Shortcut[state]{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Modal: func(*ctx) dashygotui.Modal[state] { return old }})
	d.Press("x")
	d.Type("ab")
	d.Press("ctrl+o")
	d.Type("cd")
	if got := strings.Join(old.keys, ""); got != "cd" {
		t.Errorf("the pop-up on top got %q, want cd", got)
	}
	d.Press("esc")
	d.RequireAbsent("Really do it?", "The Editor")
	d.Press("ctrl+o")
	d.RequireContains("Really do it?")
	d.Press("esc")
	d.RequireAbsent("Really do it?")
}

// A key that works everywhere asks over what the user is typing, once.
func TestAKeyThatWorksEverywhereOverAPopUp(t *testing.T) {
	t.Parallel()
	forms := map[string]dashygotui.Shortcut[state]{
		"Ask": {Ask: func(*ctx) dashygotui.Modal[state] { return question() }, Do: func(c *ctx) { c.Flash("Went on.") }},
		"Modal": {Modal: func(*ctx) dashygotui.Modal[state] {
			return confirmPop("The Question", func(c *ctx) tea.Cmd { c.Flash("Went on."); return nil })
		}},
	}
	for name, s := range forms {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s.Key, s.Scope = "ctrl+q", dashygotui.ScopeEverywhere
			d := popupsApp(t, func(c *ctx) tea.Cmd { c.OpenModal(&modal.Edit[state]{Title: "The Editor"}); return nil }, s,
				dashygotui.Shortcut[state]{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { c.PushModal(confirmPop("Another", nil)) }})
			d.Press("x")
			d.Type("typed")
			d.Press("ctrl+q", "ctrl+q", "ctrl+o", "ctrl+q") // under another pop-up it is up as well
			d.RequireContains("Another")
			d.Press("esc")
			d.RequireContains("The Question", "Esc Back")
			d.Press("esc")
			d.RequireContains("The Editor", "typed")
			d.Press("ctrl+q")
			d.RequireContains("The Question") // left, it can be asked again
			d.Press("enter")
			d.RequireContains("Went on.")
			if open := d.Contains("The Editor"); open != (name == "Ask") { // a question closes alone
				t.Errorf("the editor is open = %v:\n%s", open, d.Screen())
			}
		})
	}
}

func TestAKeyThatOnlyRunsIsCalledEveryTime(t *testing.T) {
	t.Parallel()
	did, asks := 0, 0
	d := popupsApp(t, noop,
		dashygotui.Shortcut[state]{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { did++; c.OpenModal(confirmPop("Up", nil)) }},
		// Nothing to ask this time: what is up then is the work of Do, not the question.
		dashygotui.Shortcut[state]{Key: "ctrl+t", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { did++; c.PushModal(confirmPop("Up", nil)) },
			Ask: func(*ctx) dashygotui.Modal[state] { asks++; return nil }})
	d.Press("ctrl+o", "ctrl+o")
	if did != 2 {
		t.Errorf("Do ran %d times, want 2", did)
	}
	d.Press("ctrl+t", "ctrl+t")
	if did != 4 || asks != 2 {
		t.Errorf("Do ran %d times and Ask %d, want 4 and 2", did, asks)
	}
}

func TestNothingIsAskedOnATooSmallTerminal(t *testing.T) {
	t.Parallel()
	asked := 0
	ask := func(*ctx) dashygotui.Modal[state] { asked++; return question() }
	d := popupsApp(t, func(c *ctx) tea.Cmd { c.OpenModal(&modal.Edit[state]{Title: "The Editor"}); return nil },
		dashygotui.Shortcut[state]{Key: "ctrl+t", Scope: dashygotui.ScopeEverywhere, Ask: ask, Do: func(*ctx) {}},
		dashygotui.Shortcut[state]{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Modal: ask})
	d.Press("x")
	d.Resize(39, 9)
	d.Press("ctrl+t", "ctrl+o")
	d.Resize(120, 30)
	d.RequireContains("The Editor")
	d.RequireAbsent("The Question")
	if asked != 0 {
		t.Errorf("asked %d times, want never: nobody could see it", asked)
	}
}

// Whichever way a row or a key is reached, its question comes first.
func TestNothingRunsWithoutItsQuestion(t *testing.T) {
	t.Parallel()
	ran := func(c *ctx) tea.Cmd { c.Flash("It ran."); return nil }
	ask := func(*ctx) dashygotui.Modal[state] { return question() }
	opt := option{ID: "wipe", Label: "Wipe", Ask: ask, Run: ran}
	window := pageT{ID: "window", Title: "Window", Panels: []panelT{{Title: "Tools", Items: []dashygotui.Addon[state]{dashygotui.Hotkey[state]{Key: "t", Item: opt}}}}}
	runRow := func(c *ctx) tea.Cmd { return c.RunRow("wipe") }
	notice := func(keys ...dashygotui.Shortcut[state]) func(*ctx) dashygotui.Modal[state] {
		return func(*ctx) dashygotui.Modal[state] {
			return &modal.Notice[state]{Title: "Live", Keys: func(*ctx) []dashygotui.Shortcut[state] { return keys }}
		}
	}
	tests := []struct {
		name string
		item dashygotui.Addon[state]
		more dashygotui.Addon[state]
		keys []string
	}{
		{name: "Enter", item: opt, keys: []string{"tab", "enter"}},
		{name: "Space", item: opt, keys: []string{"tab", "space"}},
		{name: "its number", item: opt, keys: []string{"1", "enter"}},
		{name: "its hotkey", item: dashygotui.Hotkey[state]{Key: "h", Item: opt}, keys: []string{"h"}},
		{name: "its hotkey in a window", item: window, keys: []string{"1", "enter", "t"}},
		{name: "RunRow", item: opt, more: dashygotui.Shortcut[state]{Key: "r", Run: runRow}, keys: []string{"r"}},
		{name: "RunRow into a window", item: window, more: dashygotui.Shortcut[state]{Key: "r", Run: runRow}, keys: []string{"r"}},
		{name: "RunRow from a notice", item: opt, keys: []string{"n", "r"},
			more: dashygotui.Shortcut[state]{Key: "n", Modal: notice(dashygotui.Shortcut[state]{Key: "r", Run: runRow})}},
		{name: "a row that does", item: option{Label: "Wipe", Ask: ask, Do: func(c *ctx) { ran(c) }}, keys: []string{"1", "enter"}},
		{name: "a shortcut on the pages", item: opt, more: dashygotui.Shortcut[state]{Key: "s", Ask: ask, Run: ran}, keys: []string{"s"}},
		{name: "a shortcut everywhere", item: opt, keys: []string{"ctrl+s"},
			more: dashygotui.Shortcut[state]{Key: "ctrl+s", Scope: dashygotui.ScopeEverywhere, Ask: ask, Run: ran}},
		{name: "a notice's key", item: opt, keys: []string{"n", "a"},
			more: dashygotui.Shortcut[state]{Key: "n", Modal: notice(dashygotui.Shortcut[state]{Key: "a", Ask: ask, Run: ran})}},
	}
	for _, tt := range tests {
		for _, answer := range []string{"esc", "enter"} {
			t.Run(tt.name+" "+answer, func(t *testing.T) {
				t.Parallel()
				r := collect.New[state]()
				r.Row("actions", tt.item)
				if tt.more != nil {
					r.Add(tt.more)
				}
				d := dashtest.New(t, baseConfig(r), 120, 30)
				d.Press(tt.keys...)
				d.RequireContains("The Question")
				d.RequireAbsent("It ran.")
				d.Press(answer)
				d.RequireAbsent("The Question")
				if got := d.Contains("It ran."); got != (answer == "enter") {
					t.Errorf("ran = %v:\n%s", got, d.Screen())
				}
			})
		}
	}
}

// A row reached with a key that works everywhere is asked about once: two questions
// would start its work twice.
func TestARowIsAskedAboutOnce(t *testing.T) {
	t.Parallel()
	r := collect.New[state]()
	r.Row("actions", option{ID: "wipe", Label: "Wipe", Run: func(c *ctx) tea.Cmd { return c.Exec(login(), "") },
		Ask: func(*ctx) dashygotui.Modal[state] { return question() }})
	r.Add(dashygotui.Shortcut[state]{Key: "ctrl+a", Scope: dashygotui.ScopeEverywhere, Run: func(c *ctx) tea.Cmd { return c.RunRow("wipe") }})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("ctrl+a", "ctrl+a", "enter")
	d.RequireAbsent("The Question")
	d.Press("ctrl+a")
	d.RequireContains("Wipe is still running.")
	if n := len(d.Execs()); n != 1 {
		t.Errorf("%d tasks, want 1", n)
	}
}

// An editor asked about, saved under another question, and failed: the text and the
// reason are where the user typed.
func TestASaveThatFailsUnderAQuestion(t *testing.T) {
	t.Parallel()
	saves := 0
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Edit[state]{Title: "The Editor", Initial: "typed",
			Ask: func(*ctx, string) dashygotui.Modal[state] { return question() },
			Save: func(context.Context, string) (string, error) {
				saves++
				return "", &dashygotui.RunFirst{Cmd: password(), Refused: "no password"}
			}})
		return nil
	}, dashygotui.Shortcut[state]{Key: "ctrl+q", Scope: dashygotui.ScopeEverywhere, Modal: func(*ctx) dashygotui.Modal[state] { return confirmPop("Quit?", nil) }})
	d.Press("x", "enter")
	if saves != 0 {
		t.Fatal("saved before the question was answered")
	}
	d.Press("enter")
	d.RequireContains("The Editor", "Saving...")
	d.Press("ctrl+q")
	d.FinishExec(errors.New("exit status 1"))
	d.RequireContains("Quit?")
	d.Press("esc")
	d.RequireContains("The Editor", "typed", "no password")
}

// A scroll key takes the user somewhere, also when the text has become shorter than
// the place it was scrolled to.
func TestScrollingAfterTheTextBecameShorter(t *testing.T) {
	t.Parallel()
	n := 100
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Notice[state]{Content: func(*ctx, int) (string, string, []string) {
			lines := make([]string, n)
			for i := range lines {
				lines[i] = fmt.Sprintf("line-%02d", i)
			}
			return "Live", "", lines
		}})
		return nil
	})
	d.Press("x", "end")
	n = 50
	d.RequireContains("line-49")
	d.Press("up")
	d.RequireContains("line-48")
	d.RequireAbsent("line-49")
}

// field is a pop-up of an application's own that takes what is pasted.
type field struct {
	modal.Notice[state]
	got []string
}

func (f *field) HandlePaste(c *ctx, text string) tea.Cmd {
	f.got = append(f.got, text)
	if text == "more" {
		c.PushModal(confirmPop("Pasted", nil))
	}
	return func() tea.Msg { return "pasted" }
}

func TestAPopupOfYourOwnTakesAPaste(t *testing.T) {
	f := &field{Notice: modal.Notice[state]{Title: "Mine", Lines: []string{"text"}}}
	var seen []string
	hook := dashygotui.Hook[state]{Msg: func(_ *ctx, msg tea.Msg) tea.Cmd {
		switch msg := msg.(type) {
		case string:
			seen = append(seen, msg)
		case tea.PasteMsg:
			seen = append(seen, "hook "+msg.Content)
		}
		return nil
	}}
	d := popupsApp(t, func(c *ctx) tea.Cmd { c.OpenModal(f); return nil }, hook)
	paste := func(text string) { d.Send(tea.PasteMsg{Content: text}) }
	paste("page")
	d.Press("x")
	paste("a\nb\x00") // as it was copied
	paste("more")
	d.RequireContains("Pasted")
	paste("over") // the one on screen has no field
	d.Press("esc")
	d.RequireContains("Mine")
	if got := strings.Join(f.got, "|"); got != "a\nb\x00|more" {
		t.Errorf("the pop-up got %q", got)
	}
	// Its command is run, and a hook sees only what no pop-up took.
	if got := strings.Join(seen, "|"); got != "hook page|pasted|pasted|hook over" {
		t.Errorf("the hook saw %q", got)
	}
}

// A letter that opens an editor may be the first of what the user types into it. In a
// password nobody would see that it was lost.
func TestTheKeyThatOpenedAnEditorTypes(t *testing.T) {
	var saved string
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Edit[state]{Title: "Password", Secret: true, Submit: func(_ *ctx, v string) tea.Cmd {
			saved = v
			return nil
		}})
		return nil
	})
	d.Press("x")
	d.Advance(300 * time.Millisecond)
	d.Type("xyz")
	d.Advance(300 * time.Millisecond)
	d.Press("enter")
	if saved != "xyz" {
		t.Errorf("saved %q, want what was typed", saved)
	}
}

// A key that is not taken yet is not lost without a word.
func TestAKeyThatComesTooEarlyIsAnswered(t *testing.T) {
	const hint = "One moment: this has only just appeared."
	r := collect.New[state]()
	r.Row("actions", option{Label: "Wipe", Do: func(*ctx) {}, Ask: func(*ctx) dashygotui.Modal[state] { return question() }})
	d := dashtest.New(t, baseConfig(r), 120, 30)
	d.Press("1", "enter")
	d.RequireAbsent(hint)
	d.Advance(300 * time.Millisecond)
	d.Press("enter")
	d.RequireContains("The Question", hint)
	d.Advance(time.Second)
	d.Press("enter")
	d.RequireAbsent("The Question")
}

// What the end of a task has to say is not hidden by that.
func TestAKeyThatComesTooEarlyLeavesAnError(t *testing.T) {
	d := popupsApp(t, func(c *ctx) tea.Cmd {
		return c.RunTask("", "", func(context.Context) (string, error) { return "", errors.New("the disk is full") },
			func(c *ctx, _ result) tea.Cmd { c.OpenModal(question()); return nil })
	})
	d.Press("x")
	d.Advance(80 * time.Millisecond)
	d.Press("x")
	d.RequireContains("The Question", "the disk is full")
}
