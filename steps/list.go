// Package steps leads a user through things to be done in order, such as setting a
// machine up: what will happen, what is being done now, what failed and why, and what
// to do next.
//
//	steps.List[dashboard.State]{ID: "setup", Title: "Set Up", Items: []dashboard.Addon{
//		folderPick, toolsJob, accessPage(),
//	}}
//
// It knows order, state, questions, output and trying again. What a step does is a
// function of the application, and this package never looks inside.
//
// It is a package of its own because most dashboards need no such thing.
package steps

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/job"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// List is things to be done in order. Placed in a panel of the map it is their rows,
// each with how it stands, and a window that leads the user through them. There the
// user does one, or everything that is left, and can stop, try again and leave one out.
//
// An item is a [stdaddons.Job], or any row that has a Status: an option with a pop-up, a
// setting, a [stdaddons.DirBrowser], a page or a view. A row that is not a job needs
// the user. When its turn comes it is opened, if that shows something. One that does
// something at once, such as a switch or an option with a Do and no question, waits for the
// user to press Enter on it.
//
// The list goes on once the item's status is ToneGood; a job without a Status is done when
// it has run. An item whose status is ToneMuted is optional: it is left out unless the user
// includes it. One whose status is only a value, a text with ToneInfo or no tone, leaves
// nothing to do.
//
// What doing everything will do is read first: where it does not all fit, Enter goes on a page
// until its end has been on screen, and only then starts it.
//
// The rights that jobs need are asked for when the first of them is next, after the questions
// that come before it, and again only by a job that finds they have run out.
//
// A step that was done and is not as it should be any more says so with ToneWarn. Then, beside
// one that is done, the first line is a check-up: it says how each step stands, and not only
// what will be done.
//
// Nothing is remembered between runs of the program. Each item says how it stands, so
// after a restart the list goes on with what is left.
type List[S any] struct {
	// ID names the window. Open it with an option's or a shortcut's Opens, or at the
	// start with [dashygotui.Config.StartView]. Required.
	ID string
	// Title is the window's title. Required.
	Title string
	// Items are the steps, in the order they are done. Required.
	Items []dashygotui.Addon[S]
	// Next is what to do once every step is done, but for optional ones, a line each. y
	// copies it. A web address in it is one to click on where the terminal can do that, and
	// where there is room for it a QR code leads a phone there, right after that line. Then y
	// copies the address and nothing else; of several, code and y have the first. Optional.
	Next func(s S) []string
}

// Addons implements [dashygotui.Addon].
func (l List[S]) Addons() []dashygotui.Addon[S] {
	steps, err := l.compile()
	if err != nil {
		return []dashygotui.Addon[S]{dashygotui.Invalid[S]{Reason: fmt.Sprintf("steps.List %q: %v", cmp.Or(l.ID, l.Title), err)}}
	}
	out := []dashygotui.Addon[S]{
		dashygotui.View[S]{
			ID: l.ID, Title: l.Title, Mode: "STEPS",
			Header: func(c *dashygotui.Context[S]) []panel.Segment {
				return []panel.Segment{{Text: l.Badge(c), Prio: 70}}
			},
			Hints:   func(c *dashygotui.Context[S]) []dashygotui.Hint { return l.on(c).hints(c) },
			Body:    func(c *dashygotui.Context[S], size dashygotui.Size) []string { return l.on(c).body(c, size) },
			Keys:    func(c *dashygotui.Context[S], msg tea.KeyPressMsg) (tea.Cmd, bool) { return l.on(c).keys(c, msg) },
			OnEnter: func(c *dashygotui.Context[S]) tea.Cmd { l.on(c).opened(c); return nil },
			OnLeave: func(c *dashygotui.Context[S]) tea.Cmd { l.on(c).left(c); return nil },
		},
		dashygotui.Hook[S]{Tick: func(c *dashygotui.Context[S], _ time.Time) tea.Cmd { return l.on(c).advance(c) }},
	}
	for _, s := range steps {
		out = append(out, s.place)
	}
	return out
}

// Badge is how many steps need nothing any more, such as "4/6 ready", and whether one is
// under way, needs the user or has failed: for the page or the panel the steps are on,
// and the row that opens the window. It is empty until the first poll has ended.
func (l List[S]) Badge(c *dashygotui.Context[S]) string { return l.on(c).badge(c) }

// step is one item of a [List], whatever kind of row it is.
type step[S any] struct {
	label, help string
	status      func(S) dashygotui.Status // nil for a job without one
	place       dashygotui.Addon[S]       // the item, as the panel gets it
	job         *job.Spec[S]              // nil when the step needs the user

	// Of a step that needs the user.
	row  string                                           // the ID of the row to open
	view string                                           // that of the view or window it opens, if it does
	acts bool                                             // opening it does something and shows nothing
	ask  func(*dashygotui.Context[S]) dashygotui.Modal[S] // which it does also when this asks nothing this time
}

// compile checks the list and works out what each item is.
func (l List[S]) compile() ([]step[S], error) {
	switch {
	case strings.TrimSpace(l.ID) == "" || strings.TrimSpace(l.Title) == "":
		return nil, errors.New("it needs an ID and a Title")
	case len(l.Items) == 0:
		return nil, errors.New("it has no Items")
	}
	steps := make([]step[S], len(l.Items))
	seen := map[string]bool{}
	for i, it := range l.Items {
		s, err := stepOf(it, fmt.Sprintf("%s.%d", l.ID, i+1), 0)
		if err == nil && seen[s.label] {
			err = fmt.Errorf("%q is the label of another step", s.label)
		}
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i+1, err)
		}
		seen[s.label], steps[i] = true, s
	}
	return steps, nil
}

// errNoRow is what is wrong with an addon that no row stands for.
var errNoRow = errors.New("it makes no row")

// maxDepth stops an addon that returns itself from being looked into for ever.
const maxDepth = 8

// stepOf works out what kind of step an item is. id is what its row is called when it has
// no name of its own.
func stepOf[S any](it dashygotui.Addon[S], id string, depth int) (step[S], error) {
	if depth > maxDepth {
		return step[S]{}, fmt.Errorf("%T returns addons without end", it)
	}
	user := func(o dashygotui.Option[S], label string) (step[S], error) {
		if o.Status == nil {
			return step[S]{}, fmt.Errorf("%q has no Status, so nobody can tell when it is done", label)
		}
		return step[S]{label: label, help: o.Help, status: o.Status}, nil
	}
	switch v := it.(type) {
	case nil:
		return step[S]{}, errors.New("it is nil")
	case dashygotui.Invalid[S]:
		return step[S]{}, errors.New(v.Reason)
	case dashygotui.Hook[S], dashygotui.Shortcut[S], dashygotui.Widget[S]:
		return step[S]{}, errNoRow
	case dashygotui.Hotkey[S]:
		s, err := stepOf(v.Item, id, depth+1)
		v.Item = s.place
		s.place = v
		return s, err
	case stdaddons.Job[S]:
		if v.Ask != nil { // a run cannot answer it
			s, err := user(dashygotui.Option[S]{Status: v.Status, Help: v.Help}, v.Label)
			s.row, s.ask, s.place = cmp.Or(v.ID, job.Tag(v.ID, v.Label)), v.Ask, v
			return s, err
		}
		return step[S]{label: v.Label, help: v.Help, status: v.Status, place: v, job: &job.Spec[S]{Tag: job.Tag(v.ID, v.Label),
			Label: v.Label, Pending: cmp.Or(v.Pending, "Working: "+v.Label+"..."), Changes: v.Changes, Rights: v.Rights, Work: v.Work,
			MustFinish: v.MustFinish, OnSuccess: v.OnSuccess}}, nil
	case dashygotui.Option[S]:
		s, err := user(v, v.Label)
		v.ID = cmp.Or(v.ID, id)
		s.row, s.view, s.place = v.ID, v.Opens, v
		s.acts, s.ask = v.Modal == nil && v.Opens == "" && v.Ask == nil, v.Ask
		return s, err
	case dashygotui.View[S]:
		if v.Row.Label == "" && v.Row.Status == nil && depth > 0 {
			return step[S]{}, errNoRow // it comes along with the row that opens it
		}
		s, err := user(v.Row, cmp.Or(v.Row.Label, v.Title))
		v.ID = cmp.Or(v.ID, id)
		s.row, s.view, s.place = v.ID, v.ID, v
		return s, err
	case dashygotui.Page[S]:
		s, err := user(v.Row, cmp.Or(v.Row.Label, v.Title))
		v.ID = cmp.Or(v.ID, id)
		s.row, s.view, s.place = v.ID, v.ID, v
		return s, err
	}
	// A setting, a DirBrowser, or a type of the application's own: one of the addons it
	// is made of is the row.
	var row step[S]
	all := slices.Clone(it.Addons())
	for i, sub := range all {
		s, err := stepOf(sub, id, depth+1)
		switch {
		case errors.Is(err, errNoRow):
			continue
		case err != nil:
			return s, err
		case row.place != nil:
			return s, fmt.Errorf("%T makes more than one row, and a step is one", it)
		}
		row, all[i] = s, s.place
	}
	if row.place == nil {
		return row, fmt.Errorf("%T: %w", it, errNoRow)
	}
	row.place = group[S](all)
	return row, nil
}

// group is the addons one item is made of.
type group[S any] []dashygotui.Addon[S]

// Addons implements [dashygotui.Addon].
func (g group[S]) Addons() []dashygotui.Addon[S] { return g }
