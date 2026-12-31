package stdaddons_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"reflect"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/store"
)

// app is an application that keeps settings of its own. Its state holds a pointer to
// it, as a state holds the services.
type app struct {
	on   bool
	n    int
	name string

	says    string                          // the message its Save returns
	saving  func(ctx context.Context) error // runs while it saves, before it has; nil for nothing
	saves   []string                        // what Save was given
	savedIn int                             // the number of the poll whose state Save was given

	polls   int
	polling func() // runs while the dashboard polls, once the answer is known; nil for nothing
}

// kept is the state of its dashboard.
type kept struct {
	On    bool
	N     int
	Name  string
	Polls int
	app   *app
}

type (
	keptCtx   = dashygotui.Context[kept]
	keptModal = dashygotui.Modal[kept]
	keptAddon = dashygotui.Addon[kept]
)

func keptConfig(a *app, st dashygotui.Store, addons ...keptAddon) dashygotui.Config[kept] {
	return dashygotui.Config[kept]{
		Title: "T", Store: st, Initial: kept{app: a}, PollTimeout: -1, // polls on the test's goroutine
		Map: dashygotui.Map[kept]{Pages: []dashygotui.Page[kept]{{ID: "p", Title: "Page",
			Panels: []dashygotui.Panel[kept]{{Title: "Settings", Items: addons}}}}},
		Poll: func(context.Context) (kept, error) {
			a.polls++
			s := kept{On: a.on, N: a.n, Name: a.name, Polls: a.polls, app: a}
			if f := a.polling; f != nil {
				a.polling = nil
				f()
			}
			return s, nil
		},
	}
}

func keptDash(t *testing.T, a *app, addons ...keptAddon) *dashtest.Driver {
	t.Helper()
	return dashtest.New(t, keptConfig(a, store.NewMemory(), addons...), 140, 40)
}

// spec is what a test wants of a setting, whichever of the four it is. The functions
// get the value as text.
type spec struct {
	key       string // saved in the Store, not by the application
	id, help  string
	status    func(kept) dashygotui.Status
	warn      func(kept) string
	ask       func(c *keptCtx, v string) keptModal
	onChange  func(c *keptCtx, v string)
	noGet     bool
	noSave    bool
	secret    bool // of a Text
	repeat    bool
	allowNone bool
}

// kind is one of the ready-made settings. As a test makes it, it is labelled "Thing"
// and has an old value, and choose, on its row, gives it a new one.
type kind struct {
	name     string
	make     func(spec) keptAddon
	was, now string   // the badge with the old value, and with the new one
	value    string   // the new one, as Save gets it
	said     string   // the message for it
	choose   []string // the keys
	stays    []string // what is on screen when it cannot be saved: the pop-up and what was chosen in it
}

func kinds() []kind {
	return []kind{
		{
			name: "Toggle", was: "[OFF ✗]", now: "[ON ✓]", value: "true", said: "Thing: on.", choose: []string{"enter"},
			make: func(o spec) keptAddon {
				return stdaddons.Toggle[kept]{Key: o.key, Label: "Thing", ID: o.id, Help: o.help, Status: o.status, Warn: o.warn,
					Get:  get(o, func(s kept) bool { return s.On }),
					Save: save(o, func(a *app, v bool) { a.on = v }), Ask: ask[bool](o), OnChange: changed[bool](o)}
			},
		},
		{
			name: "Number", was: "[4 GB]", now: "[7 GB]", value: "7", said: "Thing: 7 GB.",
			choose: []string{"enter", "7", "enter"}, stays: []string{"Current: 4 GB", "› 7"},
			make: func(o spec) keptAddon {
				n := stdaddons.Number[kept]{Key: o.key, Label: "Thing", ID: o.id, Help: o.help, Status: o.status, Warn: o.warn, Unit: "GB", Min: 1, Max: 9,
					Get:  get(o, func(s kept) int { return s.N }),
					Save: save(o, func(a *app, v int) { a.n = v }), Ask: ask[int](o), OnChange: changed[int](o)}
				if o.key != "" {
					n.Default = 4
				}
				return n
			},
		},
		{
			name: "Pick", was: "[Low]", now: "[High]", value: "high", said: "Thing: High.",
			choose: []string{"enter", "2", "enter"}, stays: []string{"[now Low]", "Low [current]", "❯ [2] High"},
			make: func(o spec) keptAddon { return pick(o) },
		},
		{
			name: "Pick, a value of the user's own", was: "[Low]", now: "[me]", value: "me", said: "Thing: me.",
			choose: []string{"enter", "3", "enter", "m", "e", "enter"}, stays: []string{"Current: Low", "Type it", "› me"},
			make: func(o spec) keptAddon {
				p := pick(o)
				p.Own = modal.Item{Label: "Another...", Detail: "Type it"}
				return p
			},
		},
		{
			name: "Text", was: "[low]", now: "[low1]", value: "low1", said: "Thing: saved.",
			choose: []string{"enter", "1", "enter"}, stays: []string{"Current: low", "› low1"},
			make: func(o spec) keptAddon {
				x := stdaddons.Text[kept]{Key: o.key, Label: "Thing", ID: o.id, Help: o.help, Status: o.status, Warn: o.warn,
					Secret: o.secret, Repeat: o.repeat, AllowEmpty: o.allowNone,
					Get:  get(o, func(s kept) string { return s.Name }),
					Save: save(o, func(a *app, v string) { a.name = v }), Ask: ask[string](o), OnChange: changed[string](o)}
				if o.key != "" {
					x.Default = "low"
				}
				return x
			},
		},
	}
}

func pick(o spec) stdaddons.Pick[kept] {
	return stdaddons.Pick[kept]{Key: o.key, Label: "Thing", ID: o.id, Help: o.help, Status: o.status, Warn: o.warn,
		Items: []modal.Item{{Label: "Low", Value: "low"}, {Label: "High", Value: "high"}},
		Get:   get(o, func(s kept) string { return s.Name }),
		Save:  save(o, func(a *app, v string) { a.name = v }), Ask: ask[string](o), OnChange: changed[string](o)}
}

func get[T any](o spec, f func(kept) T) func(kept) T {
	if o.key != "" || o.noGet {
		return nil
	}
	return f
}

func save[T any](o spec, set func(*app, T)) func(context.Context, kept, T) (string, error) {
	if o.key != "" || o.noSave {
		return nil
	}
	return func(ctx context.Context, s kept, v T) (string, error) {
		a := s.app
		a.saves, a.savedIn = append(a.saves, fmt.Sprint(v)), s.Polls
		if a.saving != nil {
			if err := a.saving(ctx); err != nil {
				return "", err
			}
		}
		set(a, v)
		return a.says, nil
	}
}

func ask[T any](o spec) func(*keptCtx, T) keptModal {
	if o.ask == nil {
		return nil
	}
	return func(c *keptCtx, v T) keptModal { return o.ask(c, fmt.Sprint(v)) }
}

func changed[T any](o spec) func(*keptCtx, T) tea.Cmd {
	if o.onChange == nil {
		return nil
	}
	return func(c *keptCtx, v T) tea.Cmd { o.onChange(c, fmt.Sprint(v)); return nil }
}

// eachKind runs a test for every kind of setting, with an application that has the old
// value of each.
func eachKind(t *testing.T, test func(t *testing.T, k kind, a *app)) {
	t.Helper()
	for _, k := range kinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			test(t, k, &app{n: 4, name: "low"})
		})
	}
}

// Kept by the application or in the Store, a setting does the same.
func TestASettingIsSavedOnceAndShown(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, _ *app) {
		for _, key := range []string{"", "thing"} {
			a := &app{n: 4, name: "low"}
			var d *dashtest.Driver
			var got []string
			d = keptDash(t, a, k.make(spec{key: key, onChange: func(_ *keptCtx, v string) { got = append(got, v) }}))
			d.RequireContains(k.was)
			inTime := false
			a.polling = func() { // it is saved, and the state is still the old one
				d.RequireContains(k.said, k.now)
				d.RequireAbsent(k.was)
				inTime = len(got) == 1
			}
			d.Press(k.choose...)
			d.RequireContains(k.said, k.now)
			if len(got) != 1 || got[0] != k.value {
				t.Errorf("OnChange got %q, want %q once", got, k.value)
			}
			if key == "" && (!inTime || len(a.saves) != 1 || a.saves[0] != k.value) {
				t.Errorf("saved %q, want %q once, and OnChange before the next poll (%v)", a.saves, k.value, inTime)
			}
		}
	})
}

// A poll that was under way while the setting was saved has read the old value.
func TestAnAnswerFromBeforeTheSaveChangesNothing(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		d := keptDash(t, a, k.make(spec{}))
		again := false
		a.polling = func() {
			d.Press(k.choose...)
			d.RequireContains(k.now)
			a.polling = func() { again = true; d.RequireContains(k.now) } // the old answer is in
		}
		d.Notify()
		d.RequireContains(k.now)
		if !again {
			t.Error("the state was not polled again after the save")
		}
	})
}

// A setting shows its value, and beside it a word of warning while there is one.
func TestASettingWithAWarning(t *testing.T) {
	t.Parallel()
	const warning = " [! restart to use it: [2] Restart]"
	eachKind(t, func(t *testing.T, k kind, a *app) {
		o := spec{warn: func(s kept) string {
			switch {
			case s.app == nil:
				return "asked before the first poll"
			case s.app.n == 4:
				return ""
			}
			return "restart to use it: {row:restart}"
		}}
		restart := dashygotui.Option[kept]{ID: "restart", Label: "Restart", Do: func(*keptCtx) {}}
		cfg := keptConfig(a, store.NewMemory(), k.make(o), restart)
		cfg.Initial = kept{}
		poll, first := cfg.Poll, true
		cfg.Poll = func(ctx context.Context) (kept, error) {
			if first {
				first = false
				return kept{}, errors.New("not yet")
			}
			return poll(ctx)
		}
		d := dashtest.New(t, cfg, 140, 40)
		d.RequireContains("Thing")
		d.RequireAbsent("[!")
		d.Notify()
		d.RequireContains(k.was)
		d.RequireAbsent("[!")
		if k.name == "Number" {
			k.was = "[5 GB]"
		}
		a.n = 5
		d.Notify()
		d.RequireContains(k.was + warning)
		d.Resize(46, 20)
		d.RequireContains(k.was + " [!")
		d.Resize(140, 40)
		a.n = 4
		d.Notify()
		d.RequireAbsent("[!")

		o.status = func(kept) dashygotui.Status { return dashygotui.Status{Text: "x"} }
		if _, err := dashygotui.New(keptConfig(a, store.NewMemory(), k.make(o))); err == nil || !strings.Contains(err.Error(), "both a Status and a Warn") {
			t.Errorf("New = %v, want a complaint about a Status and a Warn", err)
		}
	})
}

// What the application makes of a value is what counts, from the next poll on.
func TestAValueTheApplicationKeepsAnotherWay(t *testing.T) {
	t.Parallel()
	a := &app{name: "low"}
	d := keptDash(t, a, stdaddons.Text[kept]{Label: "Thing", Get: func(s kept) string { return s.Name },
		Save: func(_ context.Context, s kept, v string) (string, error) { s.app.name = "host-" + v; return "", nil }})
	a.polling = func() { d.RequireContains("[low1]") }
	d.Press("enter", "1", "enter")
	d.RequireContains("[host-low1]")
	a.name = "elsewhere" // and changed without the setting
	d.Notify()
	d.RequireContains("[elsewhere]")
}

// The value may change elsewhere while its editor is open. The editor says so, and Enter alone does
// not put the old one back: until there was a key, its field has what the value is now.
func TestAValueThatChangesWhileItsEditorIsOpen(t *testing.T) {
	t.Parallel()
	text := func(secret bool) dashygotui.Addon[kept] {
		return stdaddons.Text[kept]{Label: "Thing", Secret: secret, Get: func(s kept) string { return s.Name },
			Save: func(_ context.Context, s kept, v string) (string, error) { s.app.name = v; return "", nil }}
	}
	number := stdaddons.Number[kept]{Label: "Thing", Unit: "GB", Min: 1, Max: 9, Get: func(s kept) int { return s.N },
		Save: func(_ context.Context, s kept, n int) (string, error) { s.app.n = n; return "", nil }}
	pick := stdaddons.Pick[kept]{Label: "Thing", Items: []modal.Item{{Label: "Low", Value: "low"}, {Label: "High", Value: "high"}},
		Own: modal.Item{Label: "Your own"}, Get: func(s kept) string { return s.Name },
		Save: func(_ context.Context, s kept, v string) (string, error) { s.app.name = v; return "", nil }}
	for name, tt := range map[string]struct {
		of    dashygotui.Addon[kept]
		open  string // after Enter on the row
		press string // before it changes
		says  string // then
		after string
		name  string // in the end
		n     int
	}{
		"a text, Enter alone":      {of: text(false), says: "Current: high", after: "enter", name: "high", n: 7},
		"a text, and more":         {of: text(false), says: "Current: high", after: "! enter", name: "high!", n: 7},
		"a text, typed before":     {of: text(false), press: "!", says: "Current: high", after: "enter", name: "low!", n: 7},
		"a secret fills no field":  {of: text(true), says: "Thing", after: "enter", name: "high", n: 7},
		"a number, Enter alone":    {of: number, says: "Current: 7 GB", after: "enter", name: "high", n: 7},
		"a number, typed before":   {of: number, press: "5", says: "Current: 7 GB", after: "enter", name: "high", n: 5},
		"a pick's own value":       {of: pick, open: "end enter", says: "Current: High", after: "enter", name: "high", n: 7},
		"a pick's own, and typed":  {of: pick, open: "end enter", press: "z", says: "Current: High", after: "enter", name: "z", n: 7},
		"a text, pasted before it": {of: text(false), press: "paste", says: "Current: high", after: "enter", name: "lowz", n: 7},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := &app{n: 4, name: "low"}
			d := keptDash(t, a, tt.of)
			d.Press(append([]string{"enter"}, strings.Fields(tt.open)...)...)
			if tt.press == "paste" {
				d.Send(tea.PasteMsg{Content: "z"})
			} else {
				d.Press(strings.Fields(tt.press)...)
			}
			a.name, a.n = "high", 7
			d.Notify()
			d.RequireContains(tt.says)
			if strings.Contains(name, "secret") {
				d.RequireContains("›  ")
				d.RequireAbsent("high", "••")
			}
			d.Press(strings.Fields(tt.after)...)
			if a.name != tt.name || a.n != tt.n {
				t.Errorf("it is %q and %d now, want %q and %d", a.name, a.n, tt.name, tt.n)
			}
		})
	}
}

// Something that calls Notify all the time does not keep the application's answer away.
func TestAnAnswerWithAnotherPollWaiting(t *testing.T) {
	t.Parallel()
	a := &app{name: "low"}
	d := keptDash(t, a, stdaddons.Text[kept]{Label: "Thing", Get: func(s kept) string { return s.Name },
		Save: func(_ context.Context, s kept, v string) (string, error) { s.app.name = "host-" + v; return "", nil }})
	polls := 0
	var again func()
	again = func() {
		if polls++; polls > 1 { // the first that began after the save is in
			d.RequireContains("[host-low1]")
		}
		if polls < 5 {
			a.polling = again
			d.Notify()
		}
	}
	a.polling = again
	d.Press("enter", "1", "enter")
	if polls != 5 {
		t.Errorf("polled %d times, want 5", polls)
	}
}

// Without a Poll nothing else will ever say what the value is.
func TestASettingWithoutAPoll(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		cfg := keptConfig(a, nil, k.make(spec{}))
		cfg.Poll, cfg.Initial = nil, kept{N: a.n, Name: a.name, app: a}
		d := dashtest.New(t, cfg, 140, 40)
		d.Press(k.choose...)
		d.Tick()
		d.RequireContains(k.now)
	})
}

// A state that is a pointer to the application is never old, Poll or not: the row shows
// what the value is now, whoever has changed it.
func TestASettingWithoutAPollInALiveState(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"1", ""} { // a new value, and the old one once more
		a := &app{name: "low"}
		cfg := keptConfig(a, nil, stdaddons.Text[kept]{Label: "Thing", Get: func(s kept) string { return s.app.name },
			Save: func(_ context.Context, s kept, v string) (string, error) { s.app.name = v; return "", nil }})
		cfg.Poll = nil
		d := dashtest.New(t, cfg, 140, 40)
		d.Press("enter")
		d.Type(typed)
		d.Press("enter")
		d.RequireContains("[low" + typed + "]")
		a.name = "elsewhere"
		d.Tick()
		d.RequireContains("[elsewhere]")
	}
}

func TestTheMessageOfASave(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		a.says = "Stored on all three."
		d := keptDash(t, a, k.make(spec{}))
		d.Press(k.choose...)
		d.RequireContains("Stored on all three.")
		d.RequireAbsent(k.said)
	})
}

func TestASaveThatFails(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		changes := 0
		d := keptDash(t, a, k.make(spec{onChange: func(*keptCtx, string) { changes++ }}))
		a.saving = func(context.Context) error { return errors.New("the server is down") }
		d.Press(k.choose...)
		d.RequireContains(append([]string{"✗ the server is down", k.was}, k.stays...)...)
		d.RequireAbsent(k.said, k.now)
		if changes != 0 {
			t.Error("OnChange ran, though nothing was saved")
		}
		a.saving = nil
		d.Press("enter") // once more, as it is
		d.RequireContains(k.said, k.now)
		if changes != 1 {
			t.Errorf("OnChange ran %d times, want once", changes)
		}
	})
}

func TestAskBeforeASettingIsSaved(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		var asked []string
		sure := true
		d := keptDash(t, a, k.make(spec{ask: func(_ *keptCtx, v string) keptModal {
			asked = append(asked, v)
			if !sure {
				return nil
			}
			return &modal.Confirm[kept]{Title: "Really?"}
		}}))
		d.Press(k.choose...)
		d.RequireContains("Really?")
		d.Press("esc")
		d.RequireAbsent("Really?")
		d.RequireContains(append([]string{k.was}, k.stays...)...)
		if len(a.saves) != 0 {
			t.Fatal("saved, though the user said no")
		}

		a.saving = func(context.Context) error { return errors.New("the server is down") }
		d.Press("enter", "enter") // choose it again, and yes
		d.RequireContains(append([]string{"the server is down", k.was}, k.stays...)...)
		a.saving = nil

		sure = false // not for every value
		d.Press("enter")
		d.RequireContains(k.said, k.now)
		if len(asked) != 3 || asked[0] != k.value || len(a.saves) != 2 {
			t.Errorf("asked about %q and saved %q, want 3 and 2 times", asked, a.saves)
		}
	})
}

func TestAskBeforeASettingInTheStoreIsSaved(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		var asked []string
		d := keptDash(t, a, k.make(spec{key: "thing", ask: func(_ *keptCtx, v string) keptModal {
			asked = append(asked, v)
			return &modal.Confirm[kept]{Title: "Really?"}
		}}))
		d.Press(k.choose...)
		d.RequireContains("Really?")
		d.Press("esc")
		d.RequireContains(k.was)
		d.Press("enter", "enter")
		d.RequireContains(k.said, k.now)
		if len(asked) != 2 || asked[1] != k.value {
			t.Errorf("asked about %q", asked)
		}
	})
}

// The question and the Save go by the same state: what is saved is what was asked about.
func TestTheStateASaveIsGiven(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		seen := 0
		d := keptDash(t, a, k.make(spec{ask: func(c *keptCtx, _ string) keptModal {
			seen = c.State().Polls
			return &modal.Confirm[kept]{Title: "Really?"}
		}}))
		d.Press(k.choose...)
		a.on = true // somebody else turns it on while the question is up
		d.Notify()
		d.Press("enter")
		if len(a.saves) != 1 || a.saves[0] != k.value || a.savedIn != seen || a.polls == seen {
			t.Errorf("saved %q with the state of poll %d, want %q with that of poll %d (the newest is %d)", a.saves, a.savedIn, k.value, seen, a.polls)
		}
	})
}

func TestEscWhileASettingIsSaved(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		if k.name == "Toggle" {
			t.Skip("it has no pop-up")
		}
		changes := 0
		d := keptDash(t, a, k.make(spec{onChange: func(*keptCtx, string) { changes++ }}))
		a.saving = func(ctx context.Context) error {
			d.RequireContains("Saving...", "Saving Thing...")
			d.Press("esc")
			d.RequireContains("Stopping...")
			return ctx.Err()
		}
		d.Press(k.choose...)
		d.RequireContains(append([]string{"stopped before it was done", k.was}, k.stays...)...)
		a.saving = func(context.Context) error { d.Press("esc"); return nil } // it finishes all the same
		d.Press("enter")
		d.RequireContains(k.said, k.now)
		if changes != 1 {
			t.Errorf("OnChange ran %d times, want once", changes)
		}
	})
}

// Who does not wait for the end of a save finds it in the footer and in the row, and what
// has to follow a new value follows.
func TestLeavingASettingThatIsSaved(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		if k.name == "Toggle" {
			t.Skip("it has no pop-up")
		}
		var changes []string
		d := keptDash(t, a, k.make(spec{onChange: func(_ *keptCtx, v string) { changes = append(changes, v) }}))
		a.saving = func(context.Context) error {
			d.Press("esc", "esc")
			d.RequireAbsent("Stopping...") // it is out of the pop-up, or back in the list
			return nil
		}
		d.Press(k.choose...)
		d.RequireContains(k.said, k.now)
		if len(changes) != 1 || changes[0] != k.value {
			t.Errorf("OnChange got %q, want %q once", changes, k.value)
		}
	})
}

// A key that works everywhere can ask for a setting while its question is up already.
func TestASettingAsksOnce(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		cfg := keptConfig(a, nil, k.make(spec{id: "thing", ask: func(*keptCtx, string) keptModal { return &modal.Confirm[kept]{Title: "Sure?"} }}))
		cfg.Map.Shortcuts = []dashygotui.Shortcut[kept]{{Key: "ctrl+t", Scope: dashygotui.ScopeEverywhere, Run: func(c *keptCtx) tea.Cmd { return c.RunRow("thing") }}}
		d := dashtest.New(t, cfg, 140, 40)
		d.Press(k.choose...)
		d.Press("ctrl+t", "ctrl+t")
		d.RequireContains("Sure?")
		d.Press("enter")
		d.RequireAbsent("Sure?")
		d.RequireContains(k.said)
		if len(a.saves) != 1 {
			t.Errorf("saved %q, want it once", a.saves)
		}
	})
}

func TestAToggleIsNotPressedTwice(t *testing.T) {
	t.Parallel()
	a := &app{}
	d := keptDash(t, a, kinds()[0].make(spec{}))
	a.saving = func(context.Context) error {
		d.RequireContains("Saving Thing...", "[OFF ✗]")
		d.Press("enter")
		d.RequireContains("Thing is still running.")
		return nil
	}
	d.Press("enter")
	d.RequireContains("[ON ✓]")
	a.saving = nil
	a.polling = func() { d.Press("enter") } // it shows ON before the poll is in: this turns it off
	a.on = false
	d.Press("enter")
	if got := strings.Join(a.saves, " "); got != "true false true" {
		t.Errorf("saved %q", got)
	}
}

// Other features find a setting's row, and a list of steps reads its Status.
func TestTheRowOfASetting(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		o := spec{id: "thing", help: "What it is for.", status: func(kept) dashygotui.Status {
			return dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "not applied"}
		}}
		rows := k.make(o).Addons()
		if len(rows) != 1 {
			t.Fatalf("a setting is one row, got %d addons", len(rows))
		}
		row, ok := rows[0].(dashygotui.Option[kept])
		if !ok || row.Label != "Thing" || row.ID != "thing" || row.Help != "What it is for." || row.Status == nil || row.Status(kept{}).Text != "not applied" {
			t.Errorf("the row does not have what the setting has: %#v", rows[0])
		}
		d := keptDash(t, a, k.make(o))
		d.RequireContains("[! not applied]")
		d.RequireAbsent(k.was)
	})
}

// Opened by another feature, a setting comes over what the user is doing.
func TestASettingRunByAnotherRow(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, a *app) {
		key := dashygotui.Shortcut[kept]{Key: "ctrl+t", Scope: dashygotui.ScopeEverywhere, Run: func(c *keptCtx) tea.Cmd { return c.RunRow("thing") }}
		cfg := keptConfig(a, nil, dashygotui.Option[kept]{Label: "Write", Modal: func(*keptCtx) keptModal { return &modal.Edit[kept]{Title: "Letter"} }}, k.make(spec{id: "thing"}))
		cfg.Map.Shortcuts = []dashygotui.Shortcut[kept]{key}
		d := dashtest.New(t, cfg, 140, 40)
		d.Press("enter")
		d.Type("dear")
		d.Press("ctrl+t")
		if k.name == "Toggle" { // no pop-up, and none closed
			d.RequireContains(k.said, k.now, "Letter", "› dear")
			return
		}
		d.RequireContains("┐ Thing ┌")
		d.Press("esc")
		d.RequireContains("Letter", "› dear")
	})
}

func TestASettingWithNoValue(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, _ *app) {
		none := map[string]string{"Toggle": "[OFF ✗]", "Number": "[0 GB]"} // neither can be empty
		want, ok := none[k.name]
		if !ok {
			want = "[not set]"
		}
		a := &app{}
		d := keptDash(t, a, k.make(spec{}))
		d.RequireContains(want)
		if k.name != "Toggle" {
			d.Press("enter")
			d.RequireAbsent("[]", "[now ]", "[current")
		}
	})
}

// What a setting's badge shows comes from the application, so it may be anything.
func TestAValueThatIsNotOneShortLine(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"two\nlines\tand a tab", strings.Repeat("long ", 60)} {
		for _, k := range kinds()[2:] {
			dashtest.Audit(t, keptConfig(&app{name: name}, nil, k.make(spec{})), dashtest.WalkOptions())
		}
	}
}

func TestWhereASettingIsKept(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, k kind, _ *app) {
		get := func(o spec) string { return startErr(k.make(o)) }
		both := reflect.ValueOf(k.make(spec{})) // a Key put beside its Get and Save
		withKey := reflect.New(both.Type()).Elem()
		withKey.Set(both)
		withKey.FieldByName("Key").SetString("thing")
		withDefault := reflect.New(both.Type()).Elem()
		withDefault.Set(both)
		if f := withDefault.FieldByName("Default"); f.Kind() == reflect.String {
			f.SetString("low")
		} else if f.Kind() == reflect.Int {
			f.SetInt(4)
		} else {
			f.SetBool(true)
		}
		name := strings.Fields(strings.ReplaceAll(k.name, ",", ""))[0]
		for want, err := range map[string]string{
			"": get(spec{}) + get(spec{key: "thing"}),
			"has a Key, for the Store, and a Get or a Save, for the application: set one or the other": startErr(withKey.Interface().(keptAddon)),
			"has a Get but no Save": get(spec{noSave: true}),
			"has a Save but no Get": get(spec{noGet: true}),
			"has no Key":            get(spec{noSave: true, noGet: true}),
			"has a Default":         startErr(withDefault.Interface().(keptAddon)),
		} {
			if want == "" && err != "" {
				t.Errorf("err = %q, want none", err)
			}
			if want != "" && !strings.Contains(err, `Page > Settings > row 1: stdaddons.`+name+` "Thing": it `+want) {
				t.Errorf("err = %q, want its place, its name and %q", err, want)
			}
		}
	})
}

// startErr is the error that a dashboard with this row does not start for, or "".
func startErr(a keptAddon) string {
	if _, err := dashygotui.New(keptConfig(&app{}, nil, a)); err != nil {
		return err.Error()
	}
	return ""
}

func TestASecretIsNotShown(t *testing.T) {
	t.Parallel()
	const secret = `hunter2"x`
	text := kinds()[4]
	fresh := func(o spec, a *app) *dashtest.Driver {
		o.secret = true
		return keptDash(t, a, text.make(o))
	}

	d := fresh(spec{}, &app{name: secret})
	d.RequireContains("[set]")
	d.Press("enter")
	d.RequireAbsent("hunter", "Current", "•") // nor how long it is
	fresh(spec{}, &app{}).RequireContains("[not set]")

	a := &app{}
	d = fresh(spec{noGet: true}, a) // nothing says whether it is set
	d.RequireAbsent("[set]", "[not set]", "[]")

	// Nor by what the application says about it.
	d.Press("enter")
	d.Type(secret)
	for _, err := range []error{
		fmt.Errorf("login --key=%s failed", secret),
		fmt.Errorf("%q was refused", secret),
		&dashygotui.RunFirst{Cmd: exec.CommandContext(t.Context(), "login", secret)},
		&dashygotui.RunFirst{Cmd: exec.CommandContext(t.Context(), "login"), Then: func(context.Context) (string, error) { return "", errors.New("not " + secret) }},
	} {
		a.saving = func(context.Context) error { return err }
		d.Press("enter")
		for range d.Execs() {
			var refused error
			if err.(*dashygotui.RunFirst).Then == nil { //nolint:errorlint // it is that very error
				refused = errors.New("exit status 1")
			}
			d.FinishExec(refused)
		}
		d.RequireContains("Thing", "***", "•••")
		d.RequireAbsent("hunter")
	}
	a.says = "Logged in with " + secret + "."
	for _, keys := range [][]string{{"esc", "esc"}, nil} { // left while it is saved, and not
		a.saving = func(context.Context) error { d.Press(keys...); return nil }
		d.Press("enter")
		d.RequireContains("Logged in with ***.")
		d.RequireAbsent("hunter", "•••")
		d.Press("enter")
		d.Type(secret)
	}
}

func TestATextThatIsAskedForTwice(t *testing.T) {
	t.Parallel()
	a := &app{}
	asked := 0
	d := keptDash(t, a, kinds()[4].make(spec{secret: true, repeat: true, ask: func(*keptCtx, string) keptModal { asked++; return &modal.Confirm[kept]{Title: "Really?"} }}))
	d.Press("enter")
	d.Type("pass")
	d.Press("enter")
	d.Type("pas")
	d.Press("enter")
	d.RequireContains("not the same")
	d.Type("pass")
	d.Press("enter")
	d.Type("pass")
	d.Press("enter")
	d.RequireContains("Really?")
	d.Press("enter")
	d.RequireContains("Thing: saved.", "[set]")
	if asked != 1 || len(a.saves) != 1 || a.name != "pass" {
		t.Errorf("asked %d times, saved %q", asked, a.saves)
	}
}

// An application clears a text as it wants to: it gets the empty value.
func TestAnEmptyTextIsSavedAsItIs(t *testing.T) {
	t.Parallel()
	a := &app{name: "low"}
	d := keptDash(t, a, kinds()[4].make(spec{allowNone: true}))
	d.Press("enter", "ctrl+u", "enter")
	d.RequireContains("Thing: saved.", "[not set]")
	if len(a.saves) != 1 || a.saves[0] != "" {
		t.Errorf("saved %q, want the empty value once", a.saves)
	}
}

// rowsPick has its choices from rows.
func rowsPick(rows func() []modal.Item) stdaddons.Pick[kept] {
	p := pick(spec{})
	p.Items, p.Rows = nil, func(*keptCtx) []modal.Item { return rows() }
	return p
}

func TestAPickWhoseChoicesAreFoundOut(t *testing.T) {
	t.Parallel()
	t.Run("none", func(t *testing.T) {
		t.Parallel()
		a := &app{name: "eu"}
		p := rowsPick(func() []modal.Item { return nil })
		d := keptDash(t, a, p)
		d.RequireContains("[eu]") // the row asks for no choices, so it has the value itself
		d.Press("enter")
		d.RequireContains("Thing", "There is nothing to choose from.")
		d.Press("enter")
		d.RequireAbsent("There is nothing")
		p.Own = modal.Item{Label: "Another..."}
		d = keptDash(t, a, p)
		d.Press("enter")
		d.RequireContains("[1] Another... [current: eu]")
		if len(a.saves) != 0 {
			t.Errorf("saved %q", a.saves)
		}
	})
	t.Run("hundreds", func(t *testing.T) {
		t.Parallel()
		a := &app{name: "v250"}
		p := rowsPick(func() []modal.Item {
			var items []modal.Item
			for i := range 300 {
				items = append(items, modal.Item{Label: fmt.Sprintf("Choice %d", i+1), Value: fmt.Sprintf("v%d", i+1)})
			}
			return items
		})
		dashtest.Audit(t, keptConfig(a, nil, p), dashtest.WalkOptions())
		d := keptDash(t, a, p)
		d.Press("enter")
		d.RequireContains("❯ [250] Choice 250 [current]", "[now Choice 250]")
		d.Press("end", "enter")
		d.RequireContains("Thing: Choice 300.", "[v300]")
	})
	t.Run("they change meanwhile", func(t *testing.T) {
		t.Parallel()
		a := &app{name: "a"}
		live, calls := []modal.Item{{Label: "a"}, {Label: "b"}}, 0
		d := keptDash(t, a, rowsPick(func() []modal.Item { calls++; return live }))
		d.Press("enter", "down")
		live[1] = modal.Item{Label: "c"} // also in the list that it returned
		a.name = "b"
		d.Notify()
		d.RequireContains("❯ [2] b [current]", "[now b]") // the choices stay, how it stands does not
		d.Press("enter")
		d.RequireContains("Thing: b.")
		d.Press("enter")
		d.RequireContains("[2] c")
		if calls != 2 || a.saves[0] != "b" {
			t.Errorf("asked for the choices %d times, saved %q", calls, a.saves)
		}
	})
	t.Run("one Value twice, and none", func(t *testing.T) {
		t.Parallel()
		a := &app{name: "x"}
		d := keptDash(t, a, rowsPick(func() []modal.Item {
			return []modal.Item{{}, {Label: "One", Value: "x"}, {Label: "Two", Value: "x"}, {Value: "y"}, {Label: "Three"}}
		}))
		d.Press("enter")
		d.RequireContains("❯ [1] One [current]", "[2] Two", "[3] Three") // an item with no Label is left out
		if n := strings.Count(d.Screen(), "[current]"); n != 1 {
			t.Errorf("%d are marked, want the first", n)
		}
	})
}

func TestAValueThatIsNoneOfTheChoices(t *testing.T) {
	t.Parallel()
	a := &app{name: "mars"}
	d := keptDash(t, a, pick(spec{}))
	d.RequireContains("[mars]")
	d.Press("enter")
	d.RequireContains("[now mars]", "❯ [1] Low")
	d.RequireAbsent("[current")

	p := pick(spec{})
	p.Own = modal.Item{Label: "Another..."}
	d = keptDash(t, a, p)
	d.Press("enter")
	d.RequireContains("❯ [3] Another... [current: mars]") // then it is the user's own
	d.Press("enter", "esc")
	d.RequireContains("[now mars]") // back in the list
	d.Press("enter")
	d.Type("low")
	d.Press("enter")
	d.RequireContains("[Low]") // typed, it is still the choice
}

// What the user types for Own is checked where it is typed, whoever keeps the value. The items
// of the list are not.
func TestAPicksOwnValueIsChecked(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"", "thing"} {
		a := &app{name: "low"}
		p := pick(spec{key: key})
		p.Own = modal.Item{Label: "Another...", Detail: "A name without spaces"}
		p.Validate = func(v string) error {
			if strings.Contains(v, " ") || v == "high" {
				return errors.New("no spaces, please")
			}
			return nil
		}
		d := keptDash(t, a, p)
		d.Press("enter", "3", "enter")
		d.Type("my own")
		d.Press("enter")
		d.RequireContains("✗ no spaces, please", "› my own", "A name without spaces")
		if len(a.saves) != 0 {
			t.Errorf("saved %q", a.saves)
		}
		d.Press("backspace", "backspace", "backspace", "backspace", "enter")
		d.RequireContains("Thing: my.", "[my]")
		d.Press("enter", "2", "enter")
		d.RequireContains("Thing: High.", "[High]")
	}
}

func TestAnItemsOwnBadgeStays(t *testing.T) {
	t.Parallel()
	d := keptDash(t, &app{name: "a"}, rowsPick(func() []modal.Item { return []modal.Item{{Label: "a", Badge: "[fast]"}} }))
	d.Press("enter")
	d.RequireContains("a [fast] [current]")
}

// A Pick in the Store: what is shown for a value that is on no list depends on whether
// the list is known.
func TestAPickInTheStoreWithoutAValue(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	p := rowsPick(func() []modal.Item { return []modal.Item{{Label: "a"}, {Label: "b"}} })
	p.Get, p.Save, p.Key = nil, nil, "thing"
	d := dashtest.New(t, keptConfig(&app{}, st, p), 140, 40)
	d.RequireContains("[not set]")
	d.Press("enter")
	d.RequireContains("[now not set]", "❯ [1] a")
	d.RequireAbsent("[current]")
	d.Press("down", "enter")
	d.RequireContains("[b]")
	var v string
	if ok, err := st.Get("thing", &v); !ok || err != nil || v != "b" {
		t.Errorf("stored %q, %v", v, err)
	}
}

func TestPicksThatMakeNoSense(t *testing.T) {
	t.Parallel()
	for want, change := range map[string]func(*stdaddons.Pick[kept]){
		"has both Items and Rows":                                        func(p *stdaddons.Pick[kept]) { p.Rows = func(*keptCtx) []modal.Item { return nil } },
		`has two items with the Value "low"`:                             func(p *stdaddons.Pick[kept]) { p.Items[1].Value = "low" },
		`has two items labelled "Low"`:                                   func(p *stdaddons.Pick[kept]) { p.Items[1].Label = "Low" },
		"has an item with no Label":                                      func(p *stdaddons.Pick[kept]) { p.Items[1].Label = "" },
		"has a Validate, which checks what is typed for Own, but no Own": func(p *stdaddons.Pick[kept]) { p.Validate = func(string) error { return nil } },
		"has no Items":                                                   func(p *stdaddons.Pick[kept]) { p.Items = nil },
		`Default "medium" is not one of its item`:                        func(p *stdaddons.Pick[kept]) { p.Key, p.Get, p.Save, p.Default = "k", nil, nil, "medium" },
	} {
		p := pick(spec{})
		change(&p)
		if err := startErr(p); !regexp.MustCompile(`row 1: stdaddons\.Pick "Thing": .*` + regexp.QuoteMeta(want)).MatchString(err) {
			t.Errorf("err = %q, want %q", err, want)
		}
	}
}
