package dashygotui_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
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
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/text"
)

// whirl is a dashboard with something of everything, and somebody who presses any key at any time,
// also while work is under way. A run is the same each time it is made from the same seed.
type whirl struct {
	*dashtest.Driver
	t    *testing.T
	r    *rand.Rand
	seed uint64
	c    *roomCtx // of the last tick: the test asks it how many pop-ups are open
	gs   []guest
	wild bool // the functions of the application return something else each time

	did     []string // the steps so far
	deep    int      // how many works are under way, each begun during the one before
	mustEnd int      // and how many of them must not be stopped
	ran     []int    // the numbers of the rows that were run
}

func (w *whirl) failf(format string, a ...any) {
	w.t.Helper()
	w.t.Fatalf("seed %d, after %s:\n%s\n%s", w.seed, strings.Join(w.did[max(len(w.did)-20, 0):], ", "), fmt.Sprintf(format, a...), w.Screen())
}

func pick[T any](w *whirl, from ...T) T { return from[w.r.IntN(len(from))] }

// work is one during which the user goes on.
func (w *whirl) work(mustFinish bool) func(context.Context) (string, error) {
	return func(run context.Context) (string, error) {
		w.deep++
		defer func() { w.deep-- }()
		if mustFinish {
			w.mustEnd++
			defer func() { w.mustEnd-- }()
		}
		for range w.r.IntN(10) {
			if w.deep < 4 {
				logs.TaskOutput(run).Progress(w.r.Int64N(4), 4)
				w.step()
			}
		}
		if mustFinish && run.Err() != nil {
			w.failf("work that must finish was stopped: %v", run.Err())
		}
		if w.r.IntN(4) == 0 {
			return "", errors.New("it broke\nbadly \x1b[31m漢字")
		}
		return "Done.", run.Err()
	}
}

var (
	pointedRow = regexp.MustCompile(`❯ +\[(\d+)\] `)
	asked      = regexp.MustCompile(`Still Running|Leaving Soon|One Moment|cancels the work|cannot be canceled|Leaving when`)
)

// step does one thing at random, and looks whether what always holds still does.
func (w *whirl) step() {
	if w.Quit() {
		return
	}
	before, popups, ran, deep, steps := w.Screen(), w.c.ModalDepth(), len(w.ran), w.deep, len(w.did)+1
	what := pick(w, "key", "key", "key", "key", "key", "key", "wait", "wait", "size", "news", "paste")
	switch what {
	case "key":
		what = pick(w, "up", "down", "left", "right", "pgup", "pgdown", "home", "end", "tab", "shift+tab", "enter", "enter", "enter", "enter",
			"space", "esc", "esc", "q", "b", "/", "?", "x", "y", "n", "r", "1", "2", "3", "9", "+", "z", "backspace", "ctrl+c", "ctrl+o", "ctrl+n")
		w.did = append(w.did, what)
		w.Press(what)
	case "wait":
		wait := pick(w, 50*time.Millisecond, 300*time.Millisecond, time.Second, 3*time.Second)
		w.did = append(w.did, wait.String())
		w.Advance(wait)
	case "size":
		size := pick(w, [2]int{1, 1}, [2]int{39, 9}, [2]int{40, 10}, [2]int{41, 12}, [2]int{60, 15}, [2]int{80, 24}, [2]int{100, 30}, [2]int{200, 60}, [2]int{40, 60}, [2]int{200, 10})
		w.did = append(w.did, fmt.Sprint(size))
		w.Resize(size[0], size[1])
	case "news":
		w.did = append(w.did, what)
		if w.gs = slices.Clone(w.gs); len(w.gs) > 0 && w.r.IntN(2) == 0 {
			i := w.r.IntN(len(w.gs))
			w.gs = slices.Delete(w.gs, i, i+1)
		} else {
			w.gs = slices.Insert(w.gs, w.r.IntN(len(w.gs)+1), named(fmt.Sprint("new ", len(w.did)))...)
		}
		w.Notify()
	case "paste":
		w.did = append(w.did, what)
		w.Send(tea.PasteMsg{Content: "two\nlines"})
	}

	if len(w.did) == steps { // or else work was begun, during which there were more
		if m := pointedRow.FindStringSubmatch(before); len(w.ran) > ran {
			highlighted := m != nil && m[1] == fmt.Sprint(w.ran[ran])
			if m == nil && w.wild { // the page was asked again, and is another one than was drawn
				highlighted = true
			}
			if popups > 0 || what != "enter" && what != "space" || !highlighted {
				w.failf("%s with %d pop-ups ran row %d in\n%s", what, popups, w.ran[ran], before)
			}
		}
		if w.Quit() && deep > 0 && !asked.MatchString(before) {
			w.failf("it has left during work, and nobody was asked in\n%s", before)
		}
	}
	if w.Quit() && w.mustEnd > 0 {
		w.failf("it has left during work that must finish")
	}
	cols, rows := w.Size()
	lines := w.Lines()
	if len(lines) != rows || slices.ContainsFunc(lines, func(l string) bool { return text.Width(l) != cols }) {
		w.failf("the frame is not %dx%d", cols, rows)
	}
	if n := len(pointedRow.FindAllString(strings.Join(lines, "\n"), -1)); n > 1 && w.c.ModalDepth() == 0 { // the search has one of its own
		w.failf("%d rows are highlighted", n)
	}
}

func newWhirl(t *testing.T, seed uint64) *whirl {
	w := &whirl{t: t, r: rand.New(rand.NewPCG(seed, 5)), seed: seed, wild: seed%2 == 0}
	w.gs = many(w.r.IntN(15))
	number := 0
	row := func(o dashygotui.Option[room]) dashygotui.Option[room] { // the next one of the map
		number++
		n := number
		if o.Run == nil {
			o.Do = func(*roomCtx) { w.ran = append(w.ran, n) }
		}
		return o
	}
	job := func(label string, mustFinish bool) stdaddons.Job[room] {
		number++
		return stdaddons.Job[room]{Label: label, MustFinish: mustFinish, Work: func(run context.Context, _ room) (string, error) { return w.work(mustFinish)(run) }}
	}
	table := guestTable()
	if w.wild {
		table.Rows = func(r room) []guest {
			return pick(w, nil, r.Guests, slices.Clone(r.Guests), r.Guests[:w.r.IntN(len(r.Guests)+1)])
		}
	}
	table.Keys = func(_ *roomCtx, g guest) []roomKey {
		return []roomKey{
			{Key: "x", Label: "Remove", Ask: func(*roomCtx) dashygotui.Modal[room] { return &modal.Confirm[room]{Title: "Remove " + g.Name + "?"} },
				Run: func(c *roomCtx) tea.Cmd { return c.RunTask("remove", "", w.work(false)) }},
			{Key: "n", Label: "Name", Modal: func(*roomCtx) dashygotui.Modal[room] {
				return &modal.Edit[room]{Title: "Name", Initial: g.Name, Save: func(run context.Context, _ string) (string, error) { return w.work(false)(run) }}
			}},
		}
	}
	fields := func(*roomCtx) []panel.Field {
		n := 3
		if w.wild {
			n = w.r.IntN(7)
		}
		return slices.Repeat([]panel.Field{{Label: "Rooms", Value: "12"}}, n)
	}
	type rows = []dashygotui.Addon[room]
	help := "It does something. And there is more to be said of it."
	first := []roomPanel{
		{Widget: roomWidget{Title: "Watch", Fields: fields}},
		{Title: "Rows", Items: rows{row(dashygotui.Option[room]{Label: "One", Help: help}), job("Back Up", false), job("Update", true)}},
		{Widget: roomWidget{Title: "Guests", Table: table, Fields: fields}},
	}
	number += 2
	more := rows{
		dashygotui.Page[room]{Row: dashygotui.Option[room]{Label: "Window", Help: help}, Panels: []roomPanel{
			{Widget: roomWidget{Title: "Inside", Table: table}}, {Title: "Rows", Items: rows{dashygotui.Option[room]{Label: "In It", Do: func(*roomCtx) { w.ran = append(w.ran, 1) }}}}}},
		roomView{ID: "guests", Title: "All Guests", Table: table},
		row(dashygotui.Option[room]{Label: "Busy", Run: func(c *roomCtx) tea.Cmd { return c.RunTask("busy", "", w.work(false)) }}),
	}
	first = append(first, roomPanel{Title: "More", Items: more})
	second := []roomPanel{}
	for i := range 4 { // more than fits
		second = append(second, roomPanel{Title: fmt.Sprint("Part ", i), Items: rows{row(dashygotui.Option[room]{Label: "A"}), row(dashygotui.Option[room]{Label: "B"})}},
			roomPanel{Widget: roomWidget{Title: fmt.Sprint("Watch ", i), Fields: fields}})
	}
	c := dashygotui.Config[room]{Map: dashygotui.Map[room]{
		Pages: []dashygotui.Page[room]{{Title: "First", Panels: first}, {Title: "Second", Panels: second}},
		Shortcuts: []roomKey{{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Opens: "guests"},
			{Key: "ctrl+n", Scope: dashygotui.ScopeEverywhere, Modal: func(*roomCtx) dashygotui.Modal[room] {
				return &modal.Notice[room]{Title: "Notes", Lines: slices.Repeat([]string{"note"}, 40)}
			}}},
		Hooks: []dashygotui.Hook[room]{{Tick: func(c *roomCtx, _ time.Time) tea.Cmd { w.c = c; return nil }}},
	}}
	c.Poll = func(context.Context) (room, error) {
		if w.r.IntN(12) == 0 {
			return room{}, errors.New("nobody\nanswers")
		}
		return room{Guests: w.gs}, nil
	}
	w.Driver = dashtest.New(t, c, 100, 30)
	w.Advance(time.Second)
	return w
}

// Whatever comes together, in whatever order: nothing panics, the frame is whole, one row at most
// is highlighted and Enter runs that one, no key reaches the page behind a pop-up, nobody leaves
// work behind without having been asked, what must finish is never stopped, and Ctrl+C leads out.
func TestWhateverComesTogether(t *testing.T) {
	t.Parallel()
	for seed := range uint64(16) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			w := newWhirl(t, seed)
			for range 80 {
				w.step()
			}
			for try := 0; !w.Quit(); try++ { // nothing is under way any more
				if try > 2 {
					w.failf("Ctrl+C does not lead out")
				}
				w.Advance(3 * time.Second)
				w.Press("ctrl+c")
			}
		})
	}
}
