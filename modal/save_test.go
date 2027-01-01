package modal_test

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
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
)

// saver is what the two pop-ups that save have in common.
type saver struct {
	ask     func(*ctx) dashygotui.Modal[state]
	save    func(context.Context) (string, error)
	onSaved func(*ctx, string) tea.Cmd
}

// savers makes them, titled "Popup" and with "typed" in it.
func savers(s saver) map[string]dashygotui.Modal[state] {
	edit := &modal.Edit[state]{Title: "Popup", Initial: "typed", OnSaved: s.onSaved,
		Save: func(c context.Context, _ string) (string, error) { return s.save(c) }}
	choice := &modal.Choice[state]{Title: "Popup", Items: []modal.Item{{Label: "typed"}}, OnSaved: s.onSaved,
		Save: func(c context.Context, _ int) (string, error) { return s.save(c) }}
	if s.ask != nil {
		edit.Ask = func(c *ctx, _ string) dashygotui.Modal[state] { return s.ask(c) }
		choice.Ask = func(c *ctx, _ int) dashygotui.Modal[state] { return s.ask(c) }
	}
	return map[string]dashygotui.Modal[state]{"edit": edit, "choice": choice}
}

func TestChoiceSave(t *testing.T) {
	var got []int
	var saved string
	fail := errors.New("the server\nis down")
	d := open(t, &modal.Choice[state]{Title: "Popup", Items: []modal.Item{{Label: "A"}, {Label: "B"}},
		Save: func(_ context.Context, i int) (string, error) {
			got = append(got, i)
			return "Chose B.", fail
		},
		OnSaved: func(_ *ctx, msg string) tea.Cmd { saved = msg; return nil }})
	d.Press("down", "enter")
	d.RequireContains("Popup", "✗ the server is down")
	if saved != "" {
		t.Error("OnSaved ran after a failed Save")
	}
	d.Press("up")
	d.RequireAbsent("the server is down") // moving on clears it
	fail = nil
	d.Press("down", "enter")
	d.RequireAbsent("Popup")
	d.RequireContains("✓ Chose B.")
	if len(got) != 2 || got[0] != 1 || got[1] != 1 || saved != "Chose B." {
		t.Errorf("saved %v, OnSaved got %q", got, saved)
	}
}

// Keys do nothing to a pop-up that is saving, but Esc and the other ways out: they
// tell the save to stop, and its end decides.
func TestCancellingASave(t *testing.T) {
	ways := map[string][]string{"edit": {"esc", "ctrl+b"}, "choice": {"esc", "b", "q"}}
	ends := []struct {
		name  string
		end   func(ctx context.Context) (string, error)
		saved bool
	}{
		{name: "it stops", end: func(ctx context.Context) (string, error) { return "", ctx.Err() }},
		{name: "it fails", end: func(context.Context) (string, error) { return "", errors.New("half of it is done") }},
		{name: "it finishes after all", end: func(context.Context) (string, error) { return "Saved.", nil }, saved: true},
	}
	for kind, keys := range ways {
		for _, key := range keys {
			for _, tt := range ends {
				t.Run(kind+"/"+key+"/"+tt.name, func(t *testing.T) {
					var d *dashtest.Driver
					after := 0
					d = openBy(t, dashygotui.KeyMap{}, func(c *ctx) tea.Cmd {
						c.OpenModal(&modal.Notice[state]{Title: "Beneath"})
						c.PushModal(savers(saver{
							save: func(ctx context.Context) (string, error) { // the driver runs it here: the keys are pressed meanwhile
								d.RequireContains("Saving...")
								d.Press("x", "enter", "down")
								if ctx.Err() != nil {
									t.Error("another key stopped the save")
								}
								d.Press(key)
								d.RequireContains("Popup", "typed", "Stopping...")
								return tt.end(ctx)
							},
							onSaved: func(*ctx, string) tea.Cmd { after++; return nil },
						})[kind])
						return nil
					})
					d.Press("enter")
					if tt.saved {
						d.RequireAbsent("Popup", "Beneath")
						d.RequireContains("Saved.")
						if after != 1 {
							t.Errorf("OnSaved ran %d times, want once", after)
						}
						return
					}
					d.RequireContains("Popup", "typed", "stopped before it was done")
					if after != 0 {
						t.Error("OnSaved ran, but nothing was saved")
					}
					d.Press("esc") // nothing is under way any more: it leaves
					d.RequireAbsent("Popup")
					d.RequireContains("Beneath")
				})
			}
		}
	}
}

// The step that a save names may have the secret in it.
func TestTheStepOfASaveHidesTheSecret(t *testing.T) {
	var d *dashtest.Driver
	d = open(t, &modal.Edit[state]{Title: "Popup", Secret: true, Initial: "hunter22", Save: func(ctx context.Context, value string) (string, error) {
		logs.TaskOutput(ctx).Step("Log in with " + value)
		d.Advance(time.Second)
		d.RequireContains("Log in with ***")
		d.RequireAbsent(value)
		return "", nil
	}})
	d.Press("enter")
	d.RequireAbsent("Popup")
}

// A save that takes longer shows what it does and how far it is, as the pop-up of a job does. The box
// has grown for that once, when the save began.
func TestASaveThatTakesLonger(t *testing.T) {
	bottom := regexp.MustCompile(`^│ +[╰└]─+[╯┘] +│$`)
	for kind, end := range map[string]string{"edit": "Enter Save", "choice": "Enter Select"} {
		t.Run(kind, func(t *testing.T) {
			var d *dashtest.Driver
			box := func() int {
				from := slices.IndexFunc(d.Lines(), func(l string) bool { return strings.Contains(l, "─┐ Popup ┌") })
				return slices.IndexFunc(d.Lines(), bottom.MatchString) - from + 1
			}
			before := 0
			d = open(t, savers(saver{save: func(ctx context.Context) (string, error) {
				out, high := logs.TaskOutput(ctx), box()
				if high <= before {
					t.Errorf("the box has %d rows, and had %d before the save", high, before)
				}
				look := func(want ...string) {
					t.Helper()
					d.RequireContains(append(want, end)...)
					if got := box(); got != high {
						t.Errorf("the box has %d rows, and had %d when the save began:\n%s", got, high, d.Screen())
					}
				}
				d.Advance(499 * time.Millisecond)
				look("Saving...")
				d.RequireAbsent("□") // it may be over in a moment
				d.Advance(time.Millisecond)
				look("Saving...", "[□□□□□■■■■■■■■■■□")
				out.Step("Load it", "Start it")
				d.Advance(700 * time.Millisecond)
				look("⠹ Load it", "[□□□□□□□□□□□□■■■■■■■■■■□")
				d.RequireAbsent("Start it")
				if n := strings.Count(d.Screen(), "Saving..."); n != 1 {
					t.Errorf("%d times Saving..., want it in the footer only", n)
				}
				out.Progress(45, 100)
				d.Tick()
				look("⠹ Load it", "["+strings.Repeat("■", 18)+"□", "] 45%")
				for _, size := range [][2]int{{0, 0}, {1, 1}, {39, 9}, {40, 10}, {44, 11}, {60, 12}, {80, 24}} {
					d.Resize(size[0], size[1])
					for _, l := range d.Lines() {
						if text.Width(l) != size[0] {
							t.Errorf("%v: a line of %d cells: %q", size, text.Width(l), l)
						}
					}
					if size[0] >= 40 {
						d.RequireContains("⠹ Load it", "] 45%", end)
					}
				}
				d.Resize(120, 40)
				d.Press("esc")
				look("Stopping...", "] 45%")
				return "", ctx.Err()
			}})[kind])
			before = box()
			d.Press("enter")
			d.RequireContains("✗ stopped before it was done")
			d.RequireAbsent("□", "Load it")
		})
	}
}

// The pop-up may be gone when its save ends, because the user has not waited for that or
// has gone on to something else. What was stored is stored, so OnSaved runs all the same,
// and the pop-up stays away.
func TestASaveThatOutlivesItsPopUp(t *testing.T) {
	ways := map[string]struct {
		keys  []string
		still string // what the user has open then
	}{
		"a second Esc":                       {keys: []string{"esc", "esc"}},
		"another one accepted over it":       {keys: []string{"ctrl+g", "enter"}},
		"another one opened in its place":    {keys: []string{"ctrl+o"}, still: "In Its Place"},
		"a second Esc, and another one open": {keys: []string{"esc", "esc", "ctrl+g"}, still: "Over It"},
	}
	for kind := range savers(saver{}) {
		for name, way := range ways {
			for _, end := range []error{nil, errors.New("disk full")} {
				t.Run(fmt.Sprintf("%s, %s, %v", kind, name, end), func(t *testing.T) {
					var d *dashtest.Driver
					var after []string
					cfg := harness(nil)
					everywhere := func(key string, do func(*ctx)) dashygotui.Shortcut[state] {
						return dashygotui.Shortcut[state]{Key: key, Scope: dashygotui.ScopeEverywhere, Do: do}
					}
					collect.From(cfg).Shortcut(everywhere("ctrl+t", func(c *ctx) {
						c.OpenModal(savers(saver{
							save: func(context.Context) (string, error) {
								d.Press(way.keys...)
								d.RequireAbsent("Popup")
								return "Saved.", end
							},
							onSaved: func(c *ctx, msg string) tea.Cmd {
								after = append(after, msg)
								c.PopModal() // to the list it was opened from, had there been one
								return nil
							},
						})[kind])
					}))
					collect.From(cfg).Shortcut(everywhere("ctrl+g", func(c *ctx) { c.PushModal(&modal.Confirm[state]{Title: "Over It"}) }))
					collect.From(cfg).Shortcut(everywhere("ctrl+o", func(c *ctx) { c.OpenModal(&modal.Notice[state]{Title: "In Its Place"}) }))
					d = dashtest.New(t, cfg, 100, 30)
					d.Press("ctrl+t", "enter")
					d.RequireAbsent("Popup")
					d.RequireContains(way.still)
					if end != nil {
						why := "disk full" // in the footer: nobody sees the pop-up
						if way.keys[0] == "esc" {
							why = "stopped before it was done"
						}
						d.RequireContains(why)
						if len(after) != 0 {
							t.Error("OnSaved ran after a failed Save")
						}
						return
					}
					d.RequireContains("Saved.")
					if len(after) != 1 || after[0] != "Saved." {
						t.Errorf("OnSaved got %q, want the message once", after)
					}
				})
			}
		}
	}
}

func TestAskBeforeSaving(t *testing.T) {
	for kind := range savers(saver{}) {
		t.Run(kind, func(t *testing.T) {
			saves, asked := 0, 0
			fail, ask := errors.New("disk full"), true
			d := openBy(t, dashygotui.KeyMap{}, func(c *ctx) tea.Cmd {
				c.OpenModal(savers(saver{
					ask: func(*ctx) dashygotui.Modal[state] {
						if !ask {
							return nil
						}
						asked++
						return &modal.Confirm[state]{Title: "Sure?"}
					},
					save: func(context.Context) (string, error) { saves++; return "Saved.", fail },
				})[kind])
				return nil
			})
			d.Press("enter")
			d.RequireContains("Sure?", "Esc Back")
			d.Press("esc")
			d.RequireContains("Popup", "typed")
			if saves != 0 {
				t.Fatal("saved, though the question was refused")
			}
			d.Press("enter", "enter")
			d.RequireContains("Popup", "typed", "disk full")
			d.Press("enter")
			d.RequireContains("Sure?") // every try is asked about
			d.Press("enter")
			fail, ask = nil, false
			d.Press("enter")
			d.RequireAbsent("Popup", "Sure?")
			d.RequireContains("Saved.")
			if saves != 3 || asked != 3 {
				t.Errorf("saved %d times and asked %d, want 3 and 3", saves, asked)
			}
		})
	}
}

func TestAskGetsWhatWasChosen(t *testing.T) {
	var got []string
	sure := func(s string) dashygotui.Modal[state] {
		got = append(got, "ask "+s)
		return &modal.Confirm[state]{Title: "Sure?"}
	}
	d := open(t, &modal.Edit[state]{Title: "Popup",
		Validate: func(v string) error {
			if v == "bad" {
				return errors.New("not that one")
			}
			return nil
		},
		Ask:    func(_ *ctx, v string) dashygotui.Modal[state] { return sure(v) },
		Submit: func(_ *ctx, v string) tea.Cmd { got = append(got, "submit "+v); return nil }})
	d.Type("bad")
	d.Press("enter")
	d.RequireContains("not that one") // a value that is refused is not asked about
	d.Press("backspace", "backspace", "backspace")
	d.Type(" good ")
	d.Press("enter", "enter")
	d.RequireAbsent("Popup", "Sure?")

	d = open(t, &modal.Choice[state]{Title: "Popup", Items: []modal.Item{{Label: "A"}, {Label: "B"}},
		Ask:      func(_ *ctx, i int) dashygotui.Modal[state] { return sure([]string{"A", "B"}[i]) },
		OnSelect: func(_ *ctx, i int) tea.Cmd { got = append(got, "select "+[]string{"A", "B"}[i]); return nil }})
	d.Press("2", "enter", "enter")
	d.RequireAbsent("Popup", "Sure?")
	if s := strings.Join(got, ","); s != "ask good,submit good,ask B,select B" {
		t.Errorf("got %q", s)
	}
}

// repeated is an editor that asks twice, and hands the value to Submit, or to Save.
func repeated(saves bool, did func(v string) error) *modal.Edit[state] {
	e := &modal.Edit[state]{Title: "Password", Secret: true, Repeat: true,
		Validate: func(v string) error {
			if len(v) < 3 {
				return errors.New("too short")
			}
			return nil
		}}
	if saves {
		e.Save = func(_ context.Context, v string) (string, error) { return "Saved.", did(v) }
	} else {
		e.Submit = func(c *ctx, v string) tea.Cmd { c.FlashResult("Saved.", did(v)); return nil }
	}
	return e
}

func TestRepeat(t *testing.T) {
	for _, saves := range []bool{false, true} {
		var got []string
		d := open(t, repeated(saves, func(v string) error { got = append(got, v); return nil }))
		d.RequireContains("Enter Next", "Esc Cancel")
		d.Type("ab")
		d.Press("enter")
		d.RequireContains("too short", "Enter Next") // before it is asked for again
		d.Type("c")
		d.Press("enter")
		d.RequireContains("Type it once more:", "Enter Save", "Esc Back")
		d.RequireAbsent("•")
		d.Type("ab")
		d.Press("enter")
		d.RequireContains("The two are not the same", "Enter Next") // which is what is wrong, not its length
		d.RequireAbsent("too short", "•")
		d.Type("abc")
		d.Press("enter")
		d.Press("enter") // nothing the second time is not the same either
		d.RequireContains("The two are not the same")
		d.Type("abc")
		d.Press("enter")
		d.Type("abc")
		d.Press("enter")
		d.RequireAbsent("Password")
		d.RequireContains("✓ Saved.")
		if len(got) != 1 || got[0] != "abc" {
			t.Errorf("got %q, want abc once", got)
		}
	}
}

func TestEscFromTheSecondTime(t *testing.T) {
	var got []string
	d := open(t, repeated(true, func(v string) error { got = append(got, v); return nil }))
	d.Type("abcd")
	d.Press("enter")
	d.Type("abx") // a slip
	d.Press("esc")
	d.RequireContains("Password", "› ••••", "Enter Next", "Esc Cancel") // the first is still there
	d.RequireAbsent("once more", "•••••")
	d.Type("e") // at its end
	d.Press("enter")
	d.Type("abcde")
	d.Press("enter")
	d.RequireAbsent("Password")
	if len(got) != 1 || got[0] != "abcde" {
		t.Errorf("got %q", got)
	}

	d = open(t, repeated(true, func(string) error { t.Error("saved"); return nil }))
	d.Type("abc")
	d.Press("enter", "esc", "esc")
	d.RequireAbsent("Password")
}

// Asking twice is for slips. Once both were the same it is settled, until the text changes.
func TestRepeatIsSettledOnce(t *testing.T) {
	fail := errors.New("the server is down")
	saves := 0
	e := repeated(true, func(string) error { saves++; return fail })
	e.Ask = func(*ctx, string) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Sure?"} }
	d := open(t, e)
	d.Type("abc")
	d.Press("enter")
	d.Type("abc")
	d.Press("enter")
	d.RequireContains("Sure?")
	d.Press("esc")
	d.RequireContains("Password", "•••", "Enter Save")
	d.Press("enter")
	d.RequireContains("Sure?")
	d.Press("enter")
	d.RequireContains("the server is down", "•••", "Enter Save")
	d.Type("d")
	d.RequireContains("Enter Next")
	d.Press("backspace") // the same as before
	d.RequireContains("Enter Save")
	fail = nil
	d.Press("enter", "enter")
	d.RequireAbsent("Password")
	if saves != 2 {
		t.Errorf("saved %d times, want 2", saves)
	}
}

// An application may name the value in what it says. A secret does not get on the screen
// that way.
func TestASecretInAMessage(t *testing.T) {
	refuse := errors.New("no")
	e := &modal.Edit[state]{Title: "Popup", Secret: true,
		Validate: func(v string) error {
			if strings.HasPrefix(v, "x") {
				return fmt.Errorf("%q starts with x", v)
			}
			return nil
		},
		Save: func(_ context.Context, v string) (string, error) { return "Now it is " + v + ".", refuse }}
	d := open(t, e)
	d.Type("x\\secret")
	d.Press("enter")
	d.RequireContains(`✗ "***" starts with x`)
	d.Press("ctrl+u")
	d.Type("x12") // so short that the whole word goes, with its quotes
	d.Press("enter")
	d.RequireContains("✗ *** starts with x")
	d.Press("ctrl+u")
	d.Type("hunter2")
	refuse = fmt.Errorf("login -phunter2: %w", errors.New("exit status 1"))
	d.Press("enter")
	d.RequireContains("✗ login -p***: exit status 1")
	refuse = nil
	d.Press("enter")
	d.RequireContains("✓ Now it is ***.")

	d = open(t, &modal.Edit[state]{Title: "Popup", Validate: func(v string) error { return errors.New(v + " is taken") }})
	d.Type("hunter2")
	d.Press("enter")
	d.RequireContains("✗ hunter2 is taken") // it is no secret here
}

// The reason why is what helps: it is not cut off at the border.
func TestAnErrorIsOnlyText(t *testing.T) {
	bad := errors.New("\x1bPq#0\x1b\\\x1b[8mtar:\n\u202eno space")
	pops := savers(saver{save: func(context.Context) (string, error) { return "", bad }})
	pops["validated"] = &modal.Edit[state]{Title: "Popup", Initial: "typed", Validate: func(string) error { return bad }}
	for name, pop := range pops {
		d := open(t, pop)
		d.Press("enter")
		for line := range strings.SplitSeq(d.Raw(), "\n") {
			if strings.Contains(line, "│") && strings.Contains(line, "space") && (!strings.Contains(line, "tar: no space") || strings.Contains(line, "\x1b[8m")) {
				t.Errorf("%s: %q is on the screen", name, line)
			}
		}
		d.RequireContains("│ ✗ tar: no space ")
	}
}

func TestALongErrorIsWrapped(t *testing.T) {
	why := "the server at db.example.com:5432 refused the new name, because another machine with the same name has been there since yesterday"
	refuse := saver{save: func(context.Context) (string, error) { return "", errors.New(why) }}
	for kind, mod := range savers(refuse) {
		d := open(t, mod)
		d.Press("enter")
		d.RequireContains("✗ the server at", "since yesterday", "Enter")
		for _, size := range [][2]int{{40, 10}, {41, 12}, {60, 15}} {
			d.Resize(size[0], size[1])
			if kind == "edit" || size[1] > 12 {
				d.RequireContains("✗ the server at", "Enter") // the keys are still there
			}
			for _, line := range d.Lines() {
				if text.Width(line) != size[0] {
					t.Fatalf("%s at %v: a line of %d cells: %q", kind, size, text.Width(line), line)
				}
			}
		}
	}
}

func TestTheFieldFitsItsPopup(t *testing.T) {
	d := open(t, &modal.Edit[state]{Title: "Popup", Initial: "short"})
	d.RequireAbsent("…")
	d.Press("esc")
	d = open(t, &modal.Typed[state]{Title: "Popup", Word: "go"})
	d.RequireAbsent("…")
}

func TestAChoiceOfNothing(t *testing.T) {
	d := open(t, &modal.Choice[state]{Title: "Popup", Help: "Plug one in.", Rows: func(*ctx) []modal.Item { return nil },
		OnSelect: func(*ctx, int) tea.Cmd { t.Error("selected"); return nil }})
	d.RequireContains("Plug one in.", "There is nothing to choose from.")
	d.Press("down", "end", "1", "enter")
	d.RequireAbsent("Popup")
}

// The dashboard remembers how the last task of so many tags ended. Saving is not to push
// the others out, however often it is done.
func TestSavingLeavesTheOtherTasksAlone(t *testing.T) {
	var c *ctx
	n := 0
	d := openBy(t, dashygotui.KeyMap{}, func(cc *ctx) tea.Cmd {
		c = cc
		if n++; n == 1 {
			return c.RunTask("backup", "", func(context.Context) (string, error) { return "", nil })
		}
		c.OpenModal(savers(saver{save: func(context.Context) (string, error) { return "", nil }})["edit"])
		return nil
	})
	for range 40 {
		d.Press("ctrl+t", "enter")
	}
	if c.Task("backup").Ended.IsZero() {
		t.Error("the backup is forgotten")
	}
}

// A pop-up asked as a question that also has a callback for being accepted does both.
func TestAQuestionWithACallbackOfItsOwn(t *testing.T) {
	var got []string
	note := func(s string) func(*ctx) tea.Cmd {
		return func(*ctx) tea.Cmd { got = append(got, s); return nil }
	}
	for _, q := range []dashygotui.Modal[state]{
		&modal.Confirm[state]{Title: "Popup", OnAccept: note("own")},
		&modal.Typed[state]{Title: "Popup", Word: "y", OnConfirm: note("own")},
	} {
		got = nil
		d := openBy(t, dashygotui.KeyMap{}, func(c *ctx) tea.Cmd {
			c.OpenModal(&modal.Notice[state]{Title: "Beneath"})
			return c.Ask(q, note("yes"))
		})
		d.Type("y") // accepts the one, and is the other's word
		d.Press("enter")
		if s := strings.Join(got, ","); s != "yes,own" {
			t.Errorf("%T: ran %q, want both", q, s)
		}
	}
}

// Enter on an empty field accepts nothing, so it goes back like Esc.
func TestNothingChosenGoesBack(t *testing.T) {
	empty, went := 0, 0
	for name, mod := range map[string]dashygotui.Modal[state]{
		"edit":   &modal.Edit[state]{Title: "Popup", Submit: func(*ctx, string) tea.Cmd { t.Error("submitted"); return nil }},
		"choice": &modal.Choice[state]{Title: "Popup"},
		"typed":  &modal.Typed[state]{Title: "Popup", Word: "go", OnEmpty: func(*ctx) tea.Cmd { empty++; return nil }},
	} {
		d := openBy(t, dashygotui.KeyMap{}, func(c *ctx) tea.Cmd {
			c.OpenModal(&modal.Notice[state]{Title: "Beneath"})
			return c.Ask(mod, func(*ctx) tea.Cmd { went++; return nil })
		})
		d.Press("enter")
		if d.Contains("Popup") || !d.Contains("Beneath") {
			t.Errorf("%s: want what was under it:\n%s", name, d.Screen())
		}
	}
	if empty != 1 || went != 0 {
		t.Errorf("OnEmpty ran %d times and the question went on %d, want 1 and 0", empty, went)
	}
}

// The word is asked for every time, also by a Typed that is asked twice.
func TestTheWordMustBeTypedAgain(t *testing.T) {
	q := &modal.Typed[state]{Title: "Popup", Word: "go"}
	went := 0
	d := openBy(t, dashygotui.KeyMap{}, func(c *ctx) tea.Cmd {
		return c.Ask(q, func(*ctx) tea.Cmd { went++; return nil })
	})
	d.Type("go")
	d.Press("enter", "ctrl+t")
	d.RequireContains("Popup")
	d.Press("enter")
	d.RequireContains("Type the word go exactly")
	if went != 1 {
		t.Errorf("went on %d times, want once", went)
	}
}

// An address in the reason why leads somewhere, also where the reason is cut off.
func TestAnAddressInTheReason(t *testing.T) {
	const to = "https://example.com/errors/42"
	for _, more := range []string{"", strings.Repeat(" and "+to, 20)} {
		d := open(t, &modal.Edit[state]{Title: "Popup", Validate: func(string) error { return errors.New("see " + to + more) }})
		d.Type("x")
		d.Press("enter")
		d.RequireContains("✗ see " + to)
		if raw := d.Raw(); !strings.Contains(raw, ";"+to+"\a") || strings.Count(raw, "\x1b]8;") != 2*strings.Count(raw, "\x1b]8;;\a") {
			t.Errorf("the address is no link, or one is left open:\n%q", raw)
		}
		for _, line := range d.Lines() {
			if text.Width(line) != 120 {
				t.Fatalf("a line of %d cells: %q", text.Width(line), line)
			}
		}
	}
}
