package dashygotui_test

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/text"
)

// office is a dashboard with work of every kind. A work calls the next function of during
// while it is under way: that uses the dashboard as the user does.
type office struct {
	*dashtest.Driver
	t      *testing.T
	during []func(run context.Context) error
	opened func(*ctx) tea.Cmd // the OnSuccess of row 5
}

func newOffice(t *testing.T, change func(*dashygotui.Config[state]), during ...func(run context.Context) error) *office {
	t.Helper()
	o := &office{t: t, during: during}
	work := func(run context.Context) (string, error) {
		if len(o.during) == 0 {
			return "All good.", nil
		}
		now := o.during[0]
		o.during = o.during[1:]
		return "All good.", now(run)
	}
	job := func(label string) stdaddons.Job[state] {
		return stdaddons.Job[state]{Label: label, Work: func(run context.Context, _ state) (string, error) { return work(run) }}
	}
	update, remove := job("Update"), job("Remove")
	update.MustFinish = true
	remove.OnSuccess = func(c *ctx, _ string) tea.Cmd { return o.opened(c) }
	cfg := dashygotui.Config[state]{Title: "App", Map: dashygotui.Map[state]{Pages: []dashygotui.Page[state]{{Title: "P", Panels: []dashygotui.Panel[state]{{Title: "Rows", Items: []dashygotui.Addon[state]{
		job("Back Up"), // 1
		update,         // 2
		option{Label: "Switch", Run: func(c *ctx) tea.Cmd { return c.RunTask("", "", work) }}, // 3: a busy row
		option{Label: "Silent", Run: func(c *ctx) tea.Cmd { // 4: a task that nobody is told of
			c.OpenModal(nil)
			return c.RunTask("silent", "", work)
		}},
		remove, // 5
		option{Label: "Name", Modal: func(*ctx) dashygotui.Modal[state] { // 6: a pop-up that saves
			return &modal.Edit[state]{Title: "The Name", Initial: "Ann", Save: func(run context.Context, _ string) (string, error) { return work(run) }}
		}},
		option{Label: "Message", Run: func(c *ctx) tea.Cmd { // 7: a message in the footer, and no row
			c.OpenModal(nil)
			return c.RunTask("m", "Sending it...", work)
		}},
		option{Label: "Quit", Run: func(c *ctx) tea.Cmd { return c.Quit("own", "Bye.") }}, // 8
	}}}}}}}
	if change != nil {
		change(&cfg)
	}
	o.Driver = dashtest.New(t, cfg, 100, 30)
	return o
}

// open opens a row.
func (o *office) open(row string) { o.Press(row, "enter") }

// after lets work go on for that long before the user presses keys. Where the pop-up of a job has
// opened by itself, they hide it first, to do something else.
func (o *office) after(d time.Duration, keys ...string) {
	if o.Advance(d); o.Contains("You can close this window.") {
		o.Press("esc")
	}
	o.Press(keys...)
}

func (o *office) requireQuit(want bool) {
	o.t.Helper()
	if o.Quit() != want {
		o.t.Fatalf("it has left = %v, want %v:\n%s", o.Quit(), want, o.Screen())
	}
}

func (o *office) title() string { return o.Model().View().WindowTitle }

const long = 5 * time.Second

// The pop-up of a job does not keep the user from leaving: q hides it, as it closes any other, and
// Ctrl+C asks over it. It is no reason to stay when the work is done.
func TestLeavingOverThePopUpOfAJob(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error {
		o.Advance(long)
		o.RequireContains("Running in the background.", "[Esc] Close")
		o.Press("q")
		o.RequireAbsent("Running in the background.", "Still Running")
		o.Press("1", "enter")
		o.Advance(time.Second)
		o.RequireContains("Running in the background.")
		o.Press("ctrl+c")
		o.RequireContains("Still Running", "Back Up", "Enter Leave when it is done")
		o.Advance(time.Second)
		o.Press("enter")
		o.requireQuit(false)
		return nil
	})
	o.open("1")
	o.requireQuit(true)
}

func TestWhoLeavesIsAskedAboutWorkTheyKnowOf(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		row, asks string // "" for no question: it leaves
	}{
		"a job":              {"1", "Back Up"},
		"a busy row":         {"3", "Switch"},
		"a pop-up saves":     {"6", "Saving"},
		"a message":          {"7", "Sending it "},
		"nobody was told":    {"4", ""},
		"nothing under way":  {"", ""},
		"what must not stop": {"2", "Update"},
	} {
		for _, leave := range []string{"q", "ctrl+c", "ctrl+q", "8"} {
			if tt.row == "6" && (leave == "q" || leave == "8") {
				continue // the pop-up has these keys
			}
			t.Run(name+", "+leave, func(t *testing.T) {
				t.Parallel()
				var o *office
				check := func(context.Context) error {
					o.after(long, leave)
					if leave == "8" {
						o.Press("enter")
					}
					o.requireQuit(tt.asks == "")
					if tt.asks != "" {
						o.RequireContains("Still Running", tt.asks, "Enter Leave when it is done", "Esc Stay")
					}
					return nil
				}
				o = newOffice(t, nil, check)
				if tt.row == "" {
					_ = check(t.Context())
					return
				}
				o.Press(tt.row, "enter")
				if tt.row == "6" {
					o.Press("enter")
				}
			})
		}
	}
}

// What each answer does, and what the work is told.
func TestTheAnswers(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		row   string
		keys  []string
		says  []string // after these keys
		not   []string
		left  bool // before the work has ended
		quits bool // in the end
	}{
		"Enter waits":               {"1", []string{"q", "enter"}, []string{"Leaving Soon", "closes by itself", "x Cancel it and leave"}, []string{"Enter"}, false, true},
		"x stops and leaves":        {"1", []string{"q", "x"}, nil, nil, true, true},
		"x after Enter":             {"1", []string{"q", "enter", "x"}, nil, nil, true, true},
		"Esc stays":                 {"1", []string{"q", "esc"}, nil, []string{"Still Running"}, false, false},
		"Esc after Enter":           {"1", []string{"q", "enter", "esc"}, nil, []string{"Leaving Soon"}, false, false},
		"q is no, as in a question": {"1", []string{"q", "q"}, nil, []string{"Still Running"}, false, false},
		"Ctrl+C a second time":      {"1", []string{"ctrl+c", "ctrl+c"}, nil, nil, true, true},
		"Ctrl+C after q":            {"1", []string{"q", "ctrl+c"}, nil, nil, true, true},
		"other keys do nothing":     {"1", []string{"q", "y", "space", "down", "1", "tab"}, []string{"Still Running"}, nil, false, false},
		"must finish: x":            {"2", []string{"q", "x"}, []string{"Still Running", "Update cannot be canceled."}, []string{"x Cancel"}, false, false},
		"must finish: Ctrl+C twice": {"2", []string{"ctrl+c", "ctrl+c"}, []string{"Leaving Soon"}, []string{"x Cancel"}, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, nil, func(context.Context) error {
				o.after(long, tt.keys...)
				o.requireQuit(tt.left)
				if !tt.left {
					o.RequireContains(tt.says...)
					o.RequireAbsent(tt.not...)
				}
				if tt.left || tt.quits {
					return nil
				}
				o.Advance(long) // time to read
				return nil
			})
			o.open(tt.row)
			o.requireQuit(tt.quits)
		})
	}
}

// The saving of a setting is over before anybody has read a question.
func TestABriefWorkIsWaitedForWithoutAQuestion(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		during func(o *office) error
		says   string // on screen in the end, "" when it has left
	}{
		"it ends":   {func(*office) error { return nil }, ""},
		"it fails":  {func(*office) error { return errors.New("the disk is full") }, "Switch failed: the disk is full."},
		"they stay": {func(o *office) error { o.Press("esc"); return nil }, "All good."},
		"it is long": {func(o *office) error {
			o.Advance(long)
			o.Advance(long)
			o.RequireContains("Still Running", "Switch")
			return nil
		}, "┐ Leave? ┌"},
		// The question came up a moment before the end, and is still one that they answer.
		"it is a little longer": {func(o *office) error { o.Advance(long); o.Advance(300 * time.Millisecond); return nil }, "┐ Leave? ┌"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, nil, func(context.Context) error {
				o.after(time.Second, "q")
				o.RequireContains("One Moment", "Esc Stay")
				o.RequireAbsent("Enter", "x Cancel")
				o.Press("x", "enter") // not offered, so not taken
				o.requireQuit(false)
				o.RequireContains("One Moment")
				return tt.during(o)
			})
			o.open("3")
			o.requireQuit(tt.says == "")
			if tt.says != "" {
				o.RequireContains(tt.says)
			}
		})
	}
}

// A question that is up is closed by the user and nobody else. When the work ends before they have
// answered it says so, whatever comes then: a tick, the poll after a success, other work.
func TestAQuestionIsAnsweredByTheUser(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		then func(o *office)
		left bool
	}{
		"nothing":       {func(*office) {}, false},
		"ticks":         {func(o *office) { o.Advance(300 * time.Millisecond); o.Advance(time.Hour) }, false},
		"a resize":      {func(o *office) { o.Resize(80, 24) }, false},
		"Enter at once": {func(o *office) { o.after(100*time.Millisecond, "enter") }, true}, // there is nothing left to lose
		"Ctrl+C":        {func(o *office) { o.after(100*time.Millisecond, "ctrl+c") }, true},
		"Enter later":   {func(o *office) { o.after(time.Hour, "enter") }, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, func(c *dashygotui.Config[state]) {
				c.Poll = func(context.Context) (state, error) { return state{}, nil }
			}, func(context.Context) error {
				o.after(long, "q")
				o.RequireContains("Still Running")
				o.Advance(long)
				return nil
			})
			o.open("3")
			o.requireQuit(false)
			o.RequireContains("Leave?", "Everything is done now.", "Enter Leave", "Esc Stay")
			tt.then(o)
			o.requireQuit(tt.left)
			if !tt.left {
				o.RequireContains("Leave?", "Everything is done now.")
				o.Press("esc")
				o.RequireAbsent("Leave?")
			}
		})
	}
	// Work that comes and goes all the time must not hold them: each time the question turns.
	t.Run("other work", func(t *testing.T) {
		t.Parallel()
		var o *office
		o = newOffice(t, func(c *dashygotui.Config[state]) {
			c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "s", Do: func(*ctx) {}}}
			c.Map.Hooks = []dashygotui.Hook[state]{{Tick: func(c *ctx, _ time.Time) tea.Cmd {
				if c.Task("Switch").Running() || o == nil {
					return nil
				}
				return c.RunTask("look", "Looking around...", ok)
			}}}
		}, func(context.Context) error { o.after(long, "q"); return nil })
		o.open("3")
		for range 5 {
			o.Advance(800 * time.Millisecond)
			o.requireQuit(false)
		}
		o.after(100*time.Millisecond, "enter")
		o.requireQuit(true)
	})
}

// While the question can be seen, every key is its own but one that quits from anywhere. Nothing of
// the application's runs, also when it has that key for itself everywhere: ctrl+q means something
// else to the user then, and does not leave either.
func TestNothingOfTheApplicationsRunsOverTheQuestion(t *testing.T) {
	t.Parallel()
	for key, left := range map[string]bool{"x": true, "ctrl+q": false, "ctrl+c": true, "z": false, "ctrl+r": false, "l": false, "h": false} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			var o *office
			var ran []string
			do := func(name string) func(*ctx) { return func(*ctx) { ran = append(ran, name) } }
			everywhere := func(key string) dashygotui.Shortcut[state] {
				return dashygotui.Shortcut[state]{Key: key, Scope: dashygotui.ScopeEverywhere, Do: do(key)}
			}
			notes := everywhere("z")
			notes.Do, notes.Modal = nil, func(*ctx) dashygotui.Modal[state] {
				ran = append(ran, "z")
				return &modal.Notice[state]{Title: "Notes"}
			}
			o = newOffice(t, func(c *dashygotui.Config[state]) {
				c.OnForceQuit = func(*ctx) tea.Cmd { ran = append(ran, "OnForceQuit"); return nil }
				c.Map.Shortcuts = []dashygotui.Shortcut[state]{everywhere("x"), everywhere("ctrl+q"), everywhere("ctrl+r"), notes, {Key: "l", Do: do("l")}}
				rows := &c.Map.Pages[0].Panels[0]
				rows.Items = append(rows.Items, dashygotui.Hotkey[state]{Key: "h", Item: option{Label: "Hot", Do: do("h")}})
			}, func(context.Context) error {
				o.after(long, "q")
				o.after(long, key)
				o.requireQuit(left)
				if !left {
					o.RequireContains("Still Running")
				}
				if key == "ctrl+q" {
					o.RequireContains("[Ctrl+Q] does nothing here. Answer first.")
				}
				return nil
			})
			o.open("1")
			if len(ran) > 0 {
				t.Errorf("ran %q", ran)
			}
		})
	}
}

// A pop-up may come over the question before anybody has read it. A key that quits then stops
// nothing: it brings the question to the front, and is the first to be pressed for it.
func TestAQuestionBehindAPopUpIsAskedAgain(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		own  bool // the application has the key that quits
		keys []string
		left bool
		says string // "" for a pop-up with a success, and not a failure, over the question
	}{
		"the first press":  {false, []string{"ctrl+c"}, false, "Back Up  "},
		"pressed twice":    {false, []string{"ctrl+c", "+0.2s", "ctrl+c"}, false, "Back Up  "},
		"the second":       {false, []string{"ctrl+c", "+5s", "ctrl+c"}, true, "Back Up  "},
		"Esc":              {false, []string{"ctrl+c", "esc"}, false, "Failed: no space"}, // the pop-up is still there
		"a question first": {true, []string{"ctrl+c", "enter"}, false, "Back Up  "},       // answered over the pop-up
		"and then again":   {true, []string{"ctrl+c", "enter", "+5s", "ctrl+c"}, true, "Back Up  "},
		"it waits already": {false, []string{"ctrl+c"}, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			quits := func(c *ctx) tea.Cmd { return c.Quit("own", "") }
			o = newOffice(t, func(c *dashygotui.Config[state]) {
				if tt.own {
					c.OnForceQuit = func(c *ctx) tea.Cmd {
						c.PushModal(&modal.Confirm[state]{Title: "Sure?", OnAccept: quits})
						return nil
					}
				}
				copies := stdaddons.Job[state]{Label: "Copy", Work: func(context.Context, state) (string, error) { // 9
					o.open("5") // which leaves by itself when it is done
					if tt.says == "" {
						return "", nil
					}
					return "", errors.New("no space")
				}, OnSuccess: func(c *ctx, _ string) tea.Cmd {
					c.PushModal(&modal.Notice[state]{Title: "Copied"})
					return nil
				}}
				c.Map.Pages[0].Panels[0].Items = append(c.Map.Pages[0].Panels[0].Items, copies)
			}, func(context.Context) error {
				o.open("9")
				o.RequireContains(map[bool]string{true: "┐ Copied ┌", false: "Failed: no space"}[tt.says == ""])
				o.RequireAbsent("Leaving Soon")
				o.Advance(long)
				for _, key := range tt.keys {
					if wait, err := time.ParseDuration(strings.TrimPrefix(key, "+")); err == nil {
						o.Advance(wait)
					} else {
						o.Press(key)
					}
				}
				o.requireQuit(tt.left)
				if !tt.left {
					o.RequireContains(cmp.Or(tt.says, "Leaving Soon"))
				}
				return nil
			})
			o.opened = quits
			o.open("1")
		})
	}
}

// What has failed and then worked has not failed.
func TestTryingAgainWhileTheUserWaits(t *testing.T) {
	t.Parallel()
	for again, says := range map[error]string{nil: "Everything is done now.", errors.New("the same again"): "Back Up failed: the same again."} {
		var o *office
		o = newOffice(t, nil, func(context.Context) error { o.after(long, "q", "enter"); return errors.New("no space") },
			func(context.Context) error { o.Advance(long); return again })
		o.open("1")
		o.after(long, "r") // in the pop-up that says why
		o.after(long, "esc")
		o.requireQuit(false)
		o.RequireContains(says)
		o.RequireAbsent("no space")
	}
}

// What a command has written is only text in the question, as wide or small as it is.
func TestTheQuestionIsOnlyText(t *testing.T) {
	t.Parallel()
	const bad = "\x1bPq#0\x1b\\\x1b[8mtar:\n\x1b[2J\u202eno\tspace"
	var o *office
	o = newOffice(t, func(c *dashygotui.Config[state]) {
		c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "s", Run: func(c *ctx) tea.Cmd {
			return c.RunTask("s", bad+"...", func(context.Context) (string, error) {
				o.after(long, "q")
				o.requirePlainQuestion("│ tar: no space  ")
				return "", errors.New(bad)
			})
		}}}
	})
	o.Press("s")
	o.Advance(time.Hour) // what the footer said of it has gone
	o.requirePlainQuestion("│ tar: no space failed: tar: no space.")
	o.Resize(39, 20)
	o.requirePlainQuestion("tar: no space failed:")
}

func (o *office) requirePlainQuestion(says string) {
	o.t.Helper()
	o.RequireContains(says)
	for _, line := range strings.Split(o.Raw(), "\n") {
		if strings.Contains(dashtest.Plain(line), says) && (strings.Contains(line, "\x1b[8m") || strings.Contains(line, "\u202e")) {
			o.t.Errorf("a command is on the screen: %q", line)
		}
	}
}

// What goes wrong meanwhile keeps the user here, and is said until they have read it.
func TestAFailureKeepsTheUserHere(t *testing.T) {
	t.Parallel()
	for _, row := range []string{"1", "3", "7"} {
		for _, keys := range [][]string{{"q"}, {"q", "enter"}} {
			var o *office
			o = newOffice(t, nil, func(context.Context) error {
				o.after(long, keys...)
				o.Advance(time.Hour)
				return errors.New("no space\nleft on the disk")
			})
			o.open(row)
			o.requireQuit(false)
			if row == "1" { // a job shows its own pop-up first, with what it wrote
				o.RequireContains("┐ Back Up ┌", "Failed: no space")
				o.Press("esc")
			}
			o.Advance(time.Hour)
			o.RequireContains("Not Finished", "failed: no space left on the disk.", "Enter Leave", "Esc Stay")
			o.requireQuit(false)
			o.Press("enter")
			o.requireQuit(true)
		}
	}
}

// Work without a name that fails is the application's own affair, here too.
func TestSilentWorkDoesNotChangeTheQuestion(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error {
		o.after(long, "q", "esc")
		o.open("4")
		o.RequireContains("Leaving Soon")
		return nil
	}, func(context.Context) error {
		o.Press("q", "enter")
		return errors.New("nobody hears of it")
	})
	o.open("1")
	o.requireQuit(true)
}

func TestSeveralAtOnce(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error { // the first
		o.open("3")
		o.requireQuit(false) // the second has ended, the first has not
		o.RequireContains("Leaving Soon", "Back Up", "Cancel it and leave")
		return nil
	}, func(run context.Context) error { // the second
		logs.TaskOutput(run).Progress(1, 4)
		o.after(long, "q")
		o.RequireContains("Back Up", "0:05", "Switch", "25% 0:05", "Leaving now cancels them.", "Leave when all is done", "Cancel them and leave")
		o.Press("enter")
		return nil
	})
	o.open("1")
	o.requireQuit(true)
}

// One fails while the other goes on: who waited is asked again, and does not leave by itself.
func TestOneFailsAndTheOtherGoesOn(t *testing.T) {
	t.Parallel()
	for _, again := range []bool{false, true} {
		var o *office
		o = newOffice(t, nil, func(context.Context) error {
			o.open("3")
			o.RequireContains("Still Running", "Back Up", "Switch failed: broken. Leaving now cancels it.", "Enter Leave when it is done")
			if again {
				o.Press("enter")
			}
			o.Advance(long)
			return nil
		}, func(context.Context) error { o.after(long, "q", "enter"); return errors.New("broken") })
		o.open("1")
		o.requireQuit(again)
	}
}

// One that must finish holds the others: there is no way to stop only those from here.
func TestSeveralAndOneMustFinish(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error { o.open("2"); return nil }, func(context.Context) error {
		o.after(long, "q")
		o.RequireContains("Update cannot be canceled.", "Leave when all is done")
		o.RequireAbsent("x Cancel")
		return nil
	})
	o.open("1")
}

// What a then, or an OnSuccess, starts is work like any other: who waits, waits for it.
func TestNewWorkWhileTheUserWaits(t *testing.T) {
	t.Parallel()
	var o *office
	begun := 0
	o = newOffice(t, nil, func(context.Context) error { o.after(long, "q", "enter"); return nil })
	o.opened = func(c *ctx) tea.Cmd {
		return c.RunTask("next", "The next…", func(context.Context) (string, error) {
			begun++
			o.requireQuit(false)
			o.RequireContains("Leaving Soon", "The next  ")
			return "", nil
		})
	}
	o.open("5")
	o.requireQuit(true)
	if begun != 1 {
		t.Errorf("the next work ran %d times, want once", begun)
	}
}

// So is a command that is about to get the terminal, to ask for a password say.
func TestACommandWhileTheUserWaits(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error { o.after(long, "ctrl+c", "enter"); return nil })
	o.opened = func(c *ctx) tea.Cmd { return c.Exec(login(), "login") }
	o.open("5")
	o.requireQuit(false)
	o.FinishExec(nil)
	o.requireQuit(true)
}

// A pop-up that the end of the work opens has something to say. It is over the question, and
// nothing that an application closes takes the question away.
func TestAPopUpAtTheEndIsReadFirst(t *testing.T) {
	t.Parallel()
	for name, open := range map[string]func(*ctx){
		"OpenModal": func(c *ctx) { c.OpenModal(&modal.Notice[state]{Title: "Your Password", Lines: []string{"sesame"}}) },
		"PushModal": func(c *ctx) { c.PushModal(&modal.Notice[state]{Title: "Your Password", Lines: []string{"sesame"}}) },
		"nothing":   func(c *ctx) { c.CloseModal(); c.PopModal() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, nil, func(context.Context) error { o.after(long, "ctrl+c", "enter"); return nil })
			o.opened = func(c *ctx) tea.Cmd { open(c); return nil }
			o.open("5")
			if name != "nothing" {
				o.Advance(time.Hour)
				o.requireQuit(false)
				o.RequireContains("Your Password", "sesame")
				o.RequireAbsent("Leaving Soon")
				o.Press("esc")
			}
			o.requireQuit(true)
		})
	}
}

// The reason and the message of a Quit reach the application whatever comes between.
func TestTheReasonOfAQuit(t *testing.T) {
	t.Parallel()
	own := dashygotui.ExitInfo{Reason: "own", Message: "Bye."}
	for name, tt := range map[string]struct {
		row  string
		keys []string // while the work of row 1 is under way
		want dashygotui.ExitInfo
	}{
		"waits":             {"1", []string{"8", "enter", "enter"}, own},
		"stops":             {"1", []string{"8", "enter", "x"}, own},
		"stops with Ctrl+C": {"1", []string{"8", "enter", "ctrl+c"}, own},
		"the user's own":    {"1", []string{"q", "enter"}, dashygotui.ExitInfo{}},
		"stays, then q":     {"1", []string{"8", "enter", "esc", "q", "x"}, dashygotui.ExitInfo{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, nil, func(context.Context) error { o.after(long, tt.keys...); return nil })
			o.open(tt.row)
			o.requireQuit(true)
			if o.Exit() != tt.want {
				t.Errorf("Exit = %+v, want %+v", o.Exit(), tt.want)
			}
		})
	}
}

// In a tea.Sequence a Quit has its turn when the task before it has ended, so it asks nobody.
func TestAQuitLooksWhenItsTurnHasCome(t *testing.T) {
	t.Parallel()
	var task, quit tea.Cmd // the driver runs no sequence: this does it by hand
	o := newOffice(t, func(c *dashygotui.Config[state]) {
		c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "s", Do: func(c *ctx) {
			task, quit = c.RunTask("s", "Saving...", ok), c.Quit("saved", "")
		}}}
	})
	o.Press("s")
	o.Send(task())
	o.requireQuit(false)
	o.Send(quit())
	if o.requireQuit(true); o.Exit().Reason != "saved" {
		t.Errorf("Exit = %+v", o.Exit())
	}
}

// An application that ends itself when its own work is done, with nobody there to answer.
func TestTheApplicationLeavesByItself(t *testing.T) {
	t.Parallel()
	want := dashygotui.ExitInfo{Reason: "removed", Message: "Bye."}
	quit := func(c *ctx) tea.Cmd { return c.Quit(want.Reason, want.Message) }
	t.Run("nothing else is under way", func(t *testing.T) {
		t.Parallel()
		o := newOffice(t, nil)
		o.opened = quit
		o.open("5")
		if !o.Quit() || o.Exit() != want {
			t.Errorf("quit %v with %+v, want %+v", o.Quit(), o.Exit(), want)
		}
	})
	// The work that has ended is not asked about, nor is a question about it left open.
	t.Run("from a then, and the user waits", func(t *testing.T) {
		t.Parallel()
		for _, keys := range [][]string{nil, {"q"}, {"q", "enter"}} {
			var o *office
			o = newOffice(t, func(c *dashygotui.Config[state]) {
				c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "s", Run: func(c *ctx) tea.Cmd {
					return c.RunTask("s", "Removing...", func(context.Context) (string, error) { o.after(long, keys...); o.Advance(long); return "", nil },
						func(c *ctx, _ result) tea.Cmd { return quit(c) })
				}}}
			})
			o.Press("s")
			if !o.Quit() || o.Exit() != want {
				t.Errorf("%q: quit %v with %+v, want %+v", keys, o.Quit(), o.Exit(), want)
			}
		}
	})
	t.Run("something is, and the user has pressed q", func(t *testing.T) {
		t.Parallel()
		var o *office
		o = newOffice(t, nil, func(context.Context) error {
			o.open("5")
			o.RequireContains("Leaving Soon", "Back Up") // both want to leave: nothing is left to answer
			return nil
		}, func(context.Context) error { o.after(long, "q"); return nil })
		o.opened = quit
		o.open("1")
		if !o.Quit() || o.Exit() != want {
			t.Errorf("quit %v with %+v, want %+v", o.Quit(), o.Exit(), want)
		}
	})
	t.Run("something is", func(t *testing.T) {
		t.Parallel()
		var o *office
		o = newOffice(t, nil, func(context.Context) error {
			o.open("5")
			o.requireQuit(false)
			o.RequireContains("Leaving Soon", "Back Up", "x Cancel it and leave", "Esc Stay")
			return nil
		}, func(context.Context) error { o.Advance(long); return nil })
		o.opened = quit
		o.open("1")
		if !o.Quit() || o.Exit() != want {
			t.Errorf("quit %v with %+v, want %+v", o.Quit(), o.Exit(), want)
		}
	})
}

// A key of the application's own quits as the library's does: the user is asked, and a second press
// stops the work.
func TestAForceQuitKeyOfTheApplicationsOwn(t *testing.T) {
	t.Parallel()
	quits := func(c *ctx) tea.Cmd { return c.Quit("force", "") }
	for name, change := range map[string]func(*dashygotui.Config[state]){
		"OnForceQuit": func(c *dashygotui.Config[state]) { c.OnForceQuit = quits },
		"a shortcut": func(c *dashygotui.Config[state]) {
			c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "ctrl+c", Scope: dashygotui.ScopeEverywhere, Run: quits}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, change, func(context.Context) error {
				o.after(long, "ctrl+c")
				o.RequireContains("Still Running")
				o.Press("ctrl+c")
				o.requireQuit(true)
				return nil
			})
			o.open("1")
			if o.Exit().Reason != "force" {
				t.Errorf("Exit = %+v", o.Exit())
			}
		})
	}
}

// No key answers a question that the user has not read.
func TestAKeyOnItsWayIsNoAnswerToTheQuestion(t *testing.T) {
	t.Parallel()
	const soon = 200 * time.Millisecond
	t.Run("nor does it take an error away", func(t *testing.T) {
		t.Parallel()
		var o *office
		o = newOffice(t, func(c *dashygotui.Config[state]) {
			c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "e", Do: func(c *ctx) { c.FlashError("the disk is full") }}}
		}, func(context.Context) error {
			o.after(long, "e", "q")
			o.after(soon, "x")
			o.RequireContains("Still Running", "the disk is full")
			return nil
		})
		o.open("1")
	})
	for name, during := range map[string]func(o *office){
		"pressed twice":           func(o *office) { o.after(long, "ctrl+c"); o.after(soon, "ctrl+c") },
		"another key, as quickly": func(o *office) { o.after(long, "q"); o.after(soon, "ctrl+c"); o.after(soon, "x") },
		"held down": func(o *office) {
			o.after(long, "ctrl+c")
			for range 40 {
				o.after(30*time.Millisecond, "ctrl+c")
			}
		},
		"typing when the application leaves": func(o *office) { o.open("5"); o.after(900*time.Millisecond, "x") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, nil, func(context.Context) error {
				during(o)
				o.requireQuit(false)
				o.RequireContains("Back Up", "Esc Stay")
				o.after(2*time.Second, "x")
				o.requireQuit(true)
				return nil
			}, func(context.Context) error { o.Advance(long); o.Type("abc"); return nil })
			o.opened = func(c *ctx) tea.Cmd { return c.Quit("", "") }
			o.open("1")
		})
	}
	t.Run("Enter when it has just failed", func(t *testing.T) {
		t.Parallel()
		var o *office
		o = newOffice(t, nil, func(context.Context) error {
			o.after(long, "q")
			o.Advance(long)
			return errors.New("broken")
		})
		o.open("3")
		o.after(soon, "enter")
		o.requireQuit(false)
		o.after(time.Second, "enter")
		o.requireQuit(true)
	})
}

// A stopped work that does not listen: it was told, so leaving is the user's choice alone.
func TestLeavingWhileItStops(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error {
		o.after(time.Hour, "enter", "x", "esc", "q") // in its pop-up: stop
		o.RequireContains("Still Running", "canceling", "x Cancel it and leave")
		o.Press("enter")
		return context.Canceled
	})
	o.open("1")
	o.requireQuit(true) // that it was stopped is what the user wanted
}

func TestAPasteDoesNotReachWhatIsUnderTheQuestion(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error {
		o.Press("6", "enter")
		o.after(long, "ctrl+c")
		o.Send(tea.PasteMsg{Content: "pasted"})
		o.Press("esc")
		o.RequireContains("The Name", "Ann")
		o.RequireAbsent("pasted")
		return nil
	})
	o.open("1")
}

// The question is whole, with its answers, at every size and in both symbol sets. Below the
// minimum size the notice there says it, and nothing is stopped by the first key.
func TestTheQuestionAtEverySize(t *testing.T) {
	t.Parallel()
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		var o *office
		sizes := func(answers ...string) {
			for _, cols := range []int{0, 1, 2, 5, 12, 25, 39, 40, 41, 44, 53, 69, 70, 71, 100} {
				for rows := 1; rows <= 24; rows++ {
					o.Resize(cols, rows)
					lines := o.Lines()
					if cols > 0 && len(lines) != rows {
						t.Fatalf("%dx%d: %d rows", cols, rows, len(lines))
					}
					for _, line := range lines {
						if text.Width(line) != cols {
							t.Fatalf("%dx%d: a line is %d wide: %q", cols, rows, text.Width(line), line)
						}
						if glyphs == dashygotui.GlyphsTTY && strings.ContainsAny(line, "…╭╮╰╯●✓✗") {
							t.Fatalf("%dx%d: not for a console: %q", cols, rows, line)
						}
					}
					if cols >= 40 && rows >= 10 {
						o.RequireContains(answers...)
					}
				}
			}
			o.Resize(100, 30)
		}
		wordy := errors.New(strings.Repeat("the server said something that nobody understands, ", 12))
		o = newOffice(t, func(c *dashygotui.Config[state]) { c.Glyphs = glyphs },
			func(context.Context) error {
				o.open("2")
				o.Press("esc") // the pop-up of the job that has failed
				sizes("Still Running", "Back Up", "Update failed: the server", "Enter Leave", "Cancel it and leave", "Esc Stay")
				return nil
			},
			func(context.Context) error { o.open("7"); return wordy },
			func(context.Context) error {
				o.after(long, "q")
				sizes("Still Running", "Enter Leave", "Esc Stay", "Update cannot be")
				return nil
			})
		o.open("1")
		sizes("Not Finished", "Update failed: the server", "Enter Leave", "Esc Stay")
	}
}

func TestLeavingOnATerminalTooSmallToAsk(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		row        string
		cols, rows int
		first      string // what it says after q
		second     string // and after another q, "" when it has left
	}{
		"room for a sentence":  {"1", 38, 9, "q cancels the work and leaves.", ""},
		"room for three words": {"1", 12, 2, "q cancels the work and", ""},
		"must finish":          {"2", 38, 9, "q leaves when Update is done: it cannot be canceled.", "Leaving when Update is done."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			squeezed := func() string { return strings.Join(strings.Fields(o.Screen()), " ") }
			o = newOffice(t, nil, func(context.Context) error {
				o.Resize(tt.cols, tt.rows)
				o.after(long, "q")
				o.requireQuit(false)
				if !strings.Contains(squeezed(), tt.first) {
					t.Errorf("it says %q, want %q", squeezed(), tt.first)
				}
				o.Press("q")
				o.requireQuit(tt.second == "")
				if tt.second != "" && !strings.Contains(squeezed(), tt.second) {
					t.Errorf("then it says %q, want %q", squeezed(), tt.second)
				}
				return nil
			})
			o.open(tt.row)
			o.requireQuit(true)
		})
	}
}

// With keys of its own an application's question has the same answers, and what leaves a view
// there leaves the question.
func TestTheQuestionWithReboundKeys(t *testing.T) {
	t.Parallel()
	keys := dashygotui.KeyMap{Quit: key.NewBinding(key.WithKeys("x")), Back: key.NewBinding(key.WithKeys("enter", "z")), Force: key.NewBinding(key.WithKeys("f10"))}
	for name, tt := range map[string]struct {
		keys []string
		says string // "" when it has left
	}{
		"Enter waits, though it is Back": {[]string{"x", "enter"}, "Leaving Soon"},
		"x stops, as it says":            {[]string{"x", "x"}, ""},
		"Back stays":                     {[]string{"x", "z"}, "Rows"},
		"Esc stays, though it is no key": {[]string{"x", "esc"}, "Rows"},
		"the force key twice":            {[]string{"f10", "f10"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, func(c *dashygotui.Config[state]) {
				c.Keys = keys
				c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "s", Run: func(c *ctx) tea.Cmd {
					return c.RunTask("s", "Working...", func(context.Context) (string, error) {
						o.after(long, tt.keys...)
						o.requireQuit(tt.says == "")
						if tt.says != "" {
							o.RequireContains(tt.says)
						}
						return "", nil
					})
				}}}
			})
			o.Press("s")
		})
	}
}

// --- the title of the terminal ---

func TestTheTitleSaysHowItGoes(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		row    string
		during func(o *office, run context.Context) error
		in     string // in the middle
		end    string
	}{
		"brief":      {"1", func(*office, context.Context) error { return nil }, "App", "App"},
		"no percent": {"1", func(o *office, _ context.Context) error { o.Advance(long); return nil }, "Working: Back Up - App", "Done: Back Up - App"},
		"a percentage": {"1", func(o *office, run context.Context) error {
			logs.TaskOutput(run).Progress(13, 100)
			o.Advance(long)
			return nil
		}, "13% Back Up - App", "Done: Back Up - App"},
		"it fails": {"1", func(o *office, _ context.Context) error { o.Advance(long); return errors.New("no") }, "Working: Back Up - App", "Failed: Back Up - App"},
		"stopped": {"1", func(o *office, run context.Context) error {
			o.after(long, "enter", "x")
			return run.Err()
		}, "Working: Back Up - App", "App"},
		"nobody was told": {"4", func(o *office, _ context.Context) error { o.Advance(long); return nil }, "App", "App"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var o *office
			o = newOffice(t, nil, func(run context.Context) error {
				err := tt.during(o, run)
				if o.title() != tt.in {
					t.Errorf("meanwhile it is %q, want %q", o.title(), tt.in)
				}
				return err
			})
			o.open(tt.row)
			if o.title() != tt.end {
				t.Errorf("then it is %q, want %q", o.title(), tt.end)
			}
			o.Advance(time.Hour)
			if o.title() != tt.end {
				t.Errorf("an hour later it is %q, want %q", o.title(), tt.end)
			}
			o.Press("down")
			if o.title() != "App" {
				t.Errorf("after a key it is %q", o.title())
			}
		})
	}
}

// A failure is what somebody who looks elsewhere has to know first.
func TestTheTitleWhenSeveralRun(t *testing.T) {
	t.Parallel()
	var o *office
	o = newOffice(t, nil, func(context.Context) error {
		o.open("3")
		if o.title() != "Failed: Switch - App" {
			t.Errorf("one has failed: %q", o.title())
		}
		o.Press("esc")
		if o.title() != "Working: Back Up - App" {
			t.Errorf("that has been seen: %q", o.title())
		}
		return nil
	}, func(context.Context) error {
		o.Advance(long)
		if o.title() != "Working: Back Up and 1 more - App" {
			t.Errorf("two: %q", o.title())
		}
		return errors.New("no")
	})
	o.open("1")
	if o.title() != "Done: Back Up - App" {
		t.Errorf("in the end: %q", o.title())
	}
}

// A name may come from anywhere: a file, a server. In the title it would be a command to the
// terminal.
func TestTheTitleIsOnlyText(t *testing.T) {
	t.Parallel()
	bad := "Copy \x1b]0;evil\x07 \x1b[31mred\x9b1m \u009d a\x00b\nc\u0085d\x7f"
	var o *office
	o = newOffice(t, func(c *dashygotui.Config[state]) {
		c.Title = "My\x1b[2J\x07 App"
		c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "s", Run: func(c *ctx) tea.Cmd {
			return c.RunTask("s", bad+"...", func(context.Context) (string, error) {
				o.Advance(long)
				if got := o.title(); !strings.HasPrefix(got, "Working: Copy") || !strings.HasSuffix(got, " - My App") {
					t.Errorf("the title is %q", got)
				}
				o.requirePlainTitle()
				return "", nil
			})
		}}}
	})
	o.requirePlainTitle()
	o.Press("s")
	o.requirePlainTitle()
}

func (o *office) requirePlainTitle() {
	o.t.Helper()
	for _, r := range o.title() {
		if r < ' ' || r >= 0x7f && r < 0xa0 {
			o.t.Errorf("the title %q has %U in it", o.title(), r)
		}
	}
	if strings.Contains(o.title(), "evil") || strings.Contains(o.title(), "[2J") {
		o.t.Errorf("the title %q has a command in it", o.title())
	}
}

// While the question is on screen, nothing else there names a key: none but its own works.
func TestOnlyTheQuestionNamesKeys(t *testing.T) {
	t.Parallel()
	second := dashygotui.Page[state]{Title: "Second", Panels: []dashygotui.Panel[state]{{Title: "More", Items: []dashygotui.Addon[state]{validOption("z")}}}}
	var o *office
	o = newOffice(t, func(cfg *dashygotui.Config[state]) { cfg.Map.Pages = append(cfg.Map.Pages, second) }, func(context.Context) error {
		o.after(3*time.Second, "q")
		o.RequireContains("Still Running", "Esc Stay")
		o.RequireAbsent("Next Page", "Move", "Rate")
		o.Press("esc")
		return nil
	})
	o.RequireContains("Next Page")
	o.open("1")
	o.RequireContains("Next Page")
}
