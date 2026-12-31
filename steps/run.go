package steps

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/job"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/said"
	"github.com/CeeSmag/dashygotui/internal/views"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/text"
)

// This file is what a [List] does: which step is under way, what comes after it and
// what each key means. Everything here runs on the update loop. How it looks is in
// draw.go.

// phase is what the step under way is waiting for.
type phase int

const (
	working phase = iota // its work to end
	proving              // its status to show that the work did it
	asking               // the user
)

// settle is how long a step's status may take to follow its work: a service that was
// started answers a little later.
const settle = 10 * time.Second

// quiet is how long the user must have left the keys alone before the list opens a pop-up,
// or takes Enter for a step that it has just come to and that does something at once: a key
// on its way to somewhere else must not answer what nobody has read.
const quiet = 2 * time.Second

// held is how soon the next press comes of a key that is held down, and not pressed again.
const held = 150 * time.Millisecond

// state is a [List] in one dashboard.
type state[S any] struct {
	List[S]
	steps []step[S]
	born  time.Time // when the list was first looked at

	// The window. Its first line stands for all steps, and line i+1 for step i.
	shown   bool // it is on screen
	cursor  int
	top     int       // the first line shown of the text beside the list
	touched time.Time // when a key was last pressed in it
	early   time.Time // until then, Enter is too early for a step that does something at once
	pressed time.Time // when Select was last pressed in it
	opening bool      // a step's row is being opened, which may cover the window
	read    []string  // what of [state.will] has been on screen since the window was opened

	// What is known of a step beside its status.
	chosen   map[int]bool   // the user has included it, or left it out
	unproven map[int]string // its work went well, but its status does not show it: what to say

	// The run through the list.
	at      int // the step under way, -1 for none
	phase   phase
	hand    bool         // it needs the user and shows nothing: it is they who do it
	since   time.Time    // when its work ended
	looks   int          // how often its status has been looked at since
	all     bool         // go on with the next one
	had     map[int]bool // the steps that this run has begun
	follow  bool         // the cursor goes along with it: the user has not moved it away
	stuck   int          // the step at which the last run failed, which goes on from there; -1 for none
	refused error        // why the last run could not begin
}

// on returns the list's state in this dashboard.
func (l List[S]) on(c *dashygotui.Context[S]) *state[S] {
	return dashygotui.LocalWith(c, l.tag(), func() *state[S] {
		steps, _ := l.compile() // Addons has reported a mistake at the start
		st := &state[S]{List: l, steps: steps, born: c.Now(), at: -1, stuck: -1,
			chosen: map[int]bool{}, unproven: map[int]string{}, had: map[int]bool{}}
		known(c).AddRun(func() work.Run { return st.stands(c) })
		return st
	})
}

// known is what the engine is told of the list, for a user who leaves or looks elsewhere.
func known[S any](c *dashygotui.Context[S]) *work.Known { return dashygotui.Local[work.Known](c, "") }

// stands is how the run through the list stands. The job under way speaks for itself as well.
func (l *state[S]) stands(c *dashygotui.Context[S]) work.Run {
	r := work.Run{Label: l.Title}
	switch {
	case l.starting(c):
		r.Where = "starting"
	case l.at < 0, l.phase == working && !l.all: // nothing, or one job by itself
	case l.phase == asking && (l.takes(c, l.at) || l.inside(c, l.at)):
		r.Needs = l.steps[l.at].label
	default:
		nth, of := l.number(c, l.at)
		r.Where = fmt.Sprintf("step %d of %d", nth, of)
		if l.phase == proving && (nth == of || !l.all) {
			r.Since = l.since // all is done but for the look whether it worked
		}
		if j := l.steps[l.at].job; j != nil {
			r.Task = j.Tag
		}
	}
	return r
}

// firm reports whether step i is work under way that must not be stopped halfway.
func (l *state[S]) firm(c *dashygotui.Context[S], i int) bool {
	return i >= 0 && l.steps[i].job != nil && l.steps[i].job.MustFinish && l.task(c, i).Running()
}

// stopping is how to stop step i, which is under way, as a sentence.
func (l *state[S]) stopping(c *dashygotui.Context[S], i int) string {
	if l.firm(c, i) {
		return "It must not be stopped halfway."
	}
	return "x stops it."
}

// tag is what the list's state is kept under, and the tag of the task that sees to the
// rights before a run.
func (l List[S]) tag() string { return "steps." + l.ID }

// looking reports whether nobody knows yet how things stand: the first poll is under
// way. A dashboard that never polls is not waited for longer than a status is.
func (l *state[S]) looking(c *dashygotui.Context[S]) bool {
	return !c.Ready() && c.Err() == nil && c.Now().Sub(l.born) < settle
}

// starting reports whether the rights for a run are being seen to.
func (l *state[S]) starting(c *dashygotui.Context[S]) bool { return c.Task(l.tag()).Running() }

// task is the newest run of step i's work, whoever started it.
func (l *state[S]) task(c *dashygotui.Context[S], i int) dashygotui.Task {
	if j := l.steps[i].job; j != nil {
		return c.Task(j.Tag)
	}
	return dashygotui.Task{Output: &logs.Output{}}
}

// status is how step i stands.
func (l *state[S]) status(c *dashygotui.Context[S], i int) dashygotui.Status {
	switch s, t := l.steps[i], l.task(c, i); {
	case l.looking(c):
		return dashygotui.Status{}
	case s.status != nil:
		return s.status(c.State())
	case !t.Ended.IsZero() && t.Err == nil:
		return dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Done"}
	}
	return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Not done yet"}
}

// good reports whether step i is done, or is only a value.
func (l *state[S]) good(c *dashygotui.Context[S], i int) bool {
	switch st := l.status(c, i); st.Tone {
	case dashygotui.ToneGood:
		return true
	case dashygotui.ToneDefault, dashygotui.ToneInfo:
		return st.Text != ""
	}
	return false
}

// takes reports whether doing everything includes step i.
func (l *state[S]) takes(c *dashygotui.Context[S], i int) bool {
	in, chosen := l.chosen[i]
	if !chosen {
		in = l.status(c, i).Tone != dashygotui.ToneMuted
	}
	return in && !l.good(c, i)
}

// atOnce reports whether opening step i, which needs the user, does something now without
// showing anything first.
func (l *state[S]) atOnce(c *dashygotui.Context[S], i int) bool {
	s := l.steps[i]
	return s.acts || s.ask != nil && s.ask(c) == nil
}

// trouble is why step i's work did not do it, and a word for that. Both are empty when it
// has not been tried, is under way, or has done it.
func (l *state[S]) trouble(c *dashygotui.Context[S], i int) (why, word string) {
	t := l.task(c, i)
	switch {
	case t.Running() || l.good(c, i):
		return "", ""
	case errors.Is(t.Err, dashygotui.ErrStopped):
		return t.Err.Error(), "stopped"
	case job.Refused(t.Err):
		return text.OneLine(t.Err.Error()), "not allowed"
	case t.Err != nil:
		return text.OneLine(t.Err.Error()), "failed"
	case l.unproven[i] != "":
		return l.unproven[i], "failed"
	}
	return "", ""
}

// count is how many steps is says yes to.
func (l *state[S]) count(is func(i int) bool) int {
	n := 0
	for i := range l.steps {
		if is(i) {
			n++
		}
	}
	return n
}

// remaining is how many steps doing everything would do.
func (l *state[S]) remaining(c *dashygotui.Context[S]) int {
	return l.count(func(i int) bool { return l.takes(c, i) })
}

// skipped is how many steps are not done because the user has left them out. An optional one
// that they have not included is none.
func (l *state[S]) skipped(c *dashygotui.Context[S]) int {
	return l.count(func(i int) bool {
		return !l.good(c, i) && !l.takes(c, i) && l.status(c, i).Tone != dashygotui.ToneMuted
	})
}

// number is the place of step i among those that are done, under way or will be done, and how
// many these are. The others do not count, and the place of such a one is 0.
func (l *state[S]) number(c *dashygotui.Context[S], i int) (nth, of int) {
	at := l.underWay(c)
	for j := range l.steps {
		if j == at || l.good(c, j) || l.takes(c, j) {
			if of++; j == i {
				nth = of
			}
		}
	}
	return nth, of
}

// running is a step whose work is under way, whoever started it, or -1.
func (l *state[S]) running(c *dashygotui.Context[S]) int {
	return slices.IndexFunc(l.steps, func(s step[S]) bool { return s.job != nil && c.Task(s.job.Tag).Running() })
}

// underWay is the step the list is at or, when it is at none, one that was started from
// its own row. It is -1 when nothing is under way.
func (l *state[S]) underWay(c *dashygotui.Context[S]) int {
	if l.at >= 0 {
		return l.at
	}
	return l.running(c)
}

// waits reports whether the list has come to a step that needs the user, and they have not
// done it yet.
func (l *state[S]) waits(c *dashygotui.Context[S]) bool {
	return l.at >= 0 && l.phase == asking && l.takes(c, l.at)
}

// inside reports whether the user is in the middle of step i: on the page or view that it
// opens, or beyond it, or in a pop-up.
func (l *state[S]) inside(c *dashygotui.Context[S], i int) bool {
	id := l.steps[i].view
	where := dashygotui.Local[views.Where](c, "")
	return where.PopUps() > 0 || id != "" && where.In(id)
}

// hint says something in the footer about the key just pressed, which nobody needs to read again.
func hint[S any](c *dashygotui.Context[S], words string) {
	dashygotui.Local[said.Footer](c, "").Hint(words)
}

// start does every step that is left. Rights are asked for now, once, so that the user
// can walk away.
func (l *state[S]) start(c *dashygotui.Context[S]) tea.Cmd {
	if l.remaining(c) == 0 {
		hint(c, l.firstLine(c)+".")
		return nil
	}
	l.had, l.follow, l.stuck, l.refused, l.touched = map[int]bool{}, true, -1, nil, time.Time{}
	var jobs []*job.Spec[S]
	for i, s := range l.steps {
		if s.job != nil && s.job.Rights != nil && l.takes(c, i) {
			jobs = append(jobs, s.job)
		}
	}
	if len(jobs) == 0 {
		return l.goOn(c)
	}
	s := c.State()
	return c.RunTask(l.tag(), "", func(ctx context.Context) (string, error) { return "", rightsFor(ctx, s, jobs) },
		func(c *dashygotui.Context[S], r dashygotui.TaskResult) tea.Cmd {
			switch {
			case errors.Is(r.Err, dashygotui.ErrStopped):
				c.Flash("Stopped. Nothing was started.")
				return nil
			case r.Err != nil:
				known(c).Ended(l.Title, r.Err.Error())
				if l.refused = r.Err; l.sees(0) {
					c.Flash("") // the window says it, until the user has read it
				}
				return nil
			}
			return l.goOn(c)
		})
}

// rightsFor asks for the rights of jobs, off the update loop. The first command that asks
// the user is the only one: a job whose rights it did not bring asks when its turn comes.
func rightsFor[S any](ctx context.Context, s S, jobs []*job.Spec[S]) error {
	for _, j := range jobs {
		err := j.Rights(ctx, s)
		if first, ok := errors.AsType[*dashygotui.RunFirst](err); ok {
			ask := *first
			ask.Then = func(context.Context) (string, error) { return "", nil }
			return &ask
		}
		if err != nil {
			return fmt.Errorf("%s: %w", j.Label, err)
		}
	}
	return nil
}

// goOn begins the next step: one whose work is under way already, or the first that is to
// be done and that this run has not had. Without one the run is over. So a run ends, even
// when a step undoes another.
func (l *state[S]) goOn(c *dashygotui.Context[S]) tea.Cmd {
	l.all = true
	if i := l.running(c); i >= 0 {
		return l.begin(c, i)
	}
	for i := range l.steps {
		if !l.had[i] && l.takes(c, i) {
			return l.begin(c, i)
		}
	}
	l.at, l.all = -1, false
	l.point(c, 0)
	if l.remaining(c) > 0 { // a step has undone another
		known(c).Ended(l.Title, "not everything is done")
		return nil
	}
	known(c).Ended(l.Title, "")
	if !l.sees(0) {
		c.FlashResult(l.Title+": "+strings.ToLower(l.firstLine(c))+".", nil)
	}
	return nil
}

// begin does step i, or asks the user to.
func (l *state[S]) begin(c *dashygotui.Context[S], i int) tea.Cmd {
	l.at, l.refused = i, nil
	if l.all {
		l.had[i] = true
	}
	delete(l.unproven, i)
	l.point(c, i+1)
	s := l.steps[i]
	if s.job == nil {
		return l.ask(c)
	}
	l.phase = working
	if l.task(c, i).Running() { // started from its own row
		return nil
	}
	if !l.shown {
		hint(c, s.job.Pending)
	}
	quietly := *s.job
	quietly.Pending = "" // it would cover the window's keys in the footer
	return quietly.Start(c, func(c *dashygotui.Context[S], r dashygotui.TaskResult) tea.Cmd {
		if l.sees(i+1) && (r.Err != nil || l.all) {
			c.Flash("") // the window has its own place for how it ended
		}
		return l.advance(c)
	})
}

// ask comes to a step that needs the user. If its row shows something it is opened, when the
// user is looking at it with their hands off the keys. In every other case the window and
// the footer only say so: nothing opens over what they are doing, and what is done without
// a question is done by them.
func (l *state[S]) ask(c *dashygotui.Context[S]) tea.Cmd {
	l.phase, l.hand = asking, l.atOnce(c, l.at)
	sees := l.sees(l.at + 1)
	switch {
	case sees && l.hand:
		return nil
	case sees && c.ModalDepth() == 0 && c.Now().Sub(l.touched) >= quiet:
		return l.open(c, l.at)
	}
	c.Flash(l.steps[l.at].label + " needs you." + l.where(c))
	return nil
}

// open opens the row of step i, which needs the user.
func (l *state[S]) open(c *dashygotui.Context[S], i int) tea.Cmd {
	l.opening = true
	defer func() { l.opening = false }()
	return c.RunRow(l.steps[i].row)
}

// where ends a message in the footer: how to get to the window, when it is not on screen.
func (l *state[S]) where(c *dashygotui.Context[S]) string {
	if l.shown {
		return ""
	}
	return " See " + dashygotui.Local[views.Where](c, "").Way(l.ID) + "."
}

// advance moves the run on: on every tick, and as soon as the work of a step has ended.
func (l *state[S]) advance(c *dashygotui.Context[S]) tea.Cmd {
	for i, s := range l.steps {
		if l.good(c, i) {
			delete(l.chosen, i) // from now on it is a step like the others
		}
		if s.job != nil && l.sees(i+1) {
			s.job.SetUnread(c, false)
		}
	}
	i := l.at
	if i < 0 {
		return nil
	}
	if l.phase == working {
		t := l.task(c, i)
		switch {
		case t.Running():
			l.all = l.all && !t.Stopping // it may have been stopped from its own pop-up
			return nil
		case t.Err != nil:
			stopped := errors.Is(t.Err, dashygotui.ErrStopped)
			if !stopped && !job.Refused(t.Err) && !l.sees(i+1) {
				l.steps[i].job.SetUnread(c, true) // its own row says why, before it does it again
			}
			l.fail(c, stopped, t.Err.Error())
			return nil
		}
		l.phase, l.since, l.looks = proving, c.Now(), 0
	}
	switch {
	case l.phase == asking && l.inside(c, i):
		return nil
	case l.takes(c, i): // not done, and not left out meanwhile
		return l.wait(c)
	case l.all:
		return l.goOn(c)
	}
	l.at = -1
	return nil
}

// wait gives the status of the step under way time to follow its work. It is looked at
// twice at least, with a poll in between, however slowly the dashboard refreshes.
func (l *state[S]) wait(c *dashygotui.Context[S]) tea.Cmd {
	if l.phase == asking {
		return nil
	}
	if l.looks < 2 || c.Now().Sub(l.since) < settle {
		if l.looks++; l.looks == 1 {
			return nil // the end of the work has started a poll
		}
		return c.Refresh()
	}
	l.unproven[l.at] = "it ran without an error, but it still says: " + l.statusText(c, l.at)
	if err := c.Err(); err != nil {
		l.unproven[l.at] = "it ran without an error, but the dashboard cannot see whether it worked: " + text.OneLine(err.Error())
	}
	known(c).Ended(l.steps[l.at].label, l.unproven[l.at])
	l.fail(c, false, l.unproven[l.at])
	return nil
}

// fail ends the run at the step under way, which did not work or was stopped, and why.
func (l *state[S]) fail(c *dashygotui.Context[S], stopped bool, why string) {
	i := l.at
	if l.all && !stopped {
		l.stuck = i
	}
	l.at, l.all = -1, false
	l.point(c, i+1)
	if !stopped && !l.sees(i+1) {
		c.FlashError(l.steps[i].label + " did not work: " + strings.TrimRight(why, ". \n") + "." + l.where(c))
	}
}

// halt stops what is under way. What is done stays done.
func (l *state[S]) halt(c *dashygotui.Context[S]) {
	l.all = false // also when the work ends well all the same
	i := l.underWay(c)
	if l.firm(c, i) {
		hint(c, l.steps[i].label+" must not be stopped halfway. The list stops after it.")
		return
	}
	if c.StopTask(l.tag()) || (i >= 0 && l.steps[i].job != nil && c.StopTask(l.steps[i].job.Tag)) {
		return // its end is the end of the run
	}
	l.at = -1
	c.Flash("Stopped. What is done stays done.")
}

// will is what doing everything does, each step with what it changes.
func (l *state[S]) will(c *dashygotui.Context[S]) (out []string) {
	for i, s := range l.steps {
		if l.takes(c, i) && i != l.underWay(c) {
			out = append(out, strings.Join(append([]string{s.label}, l.changes(c, s)...), "\n"))
		}
	}
	return out
}

// unread reports whether some of that has not been on screen yet. As a modal.Confirm is, it is read
// to its end before Enter starts it. What is left of it after a stop has been read.
func (l *state[S]) unread(c *dashygotui.Context[S]) bool {
	if l.cursor > 0 || l.refused != nil {
		return false
	}
	will, size := l.will(c), c.Size()
	_, p := l.layout(c, dashygotui.Size{Cols: size.Cols, Rows: size.Rows - 2}) // as in scroll
	if p.will > 0 && min(l.top, p.over())+p.room() >= p.will {
		l.read = will
	}
	return slices.ContainsFunc(will, func(s string) bool { return !slices.Contains(l.read, s) })
}

// choose is Select in the window.
func (l *state[S]) choose(c *dashygotui.Context[S]) tea.Cmd {
	say := func(words string) tea.Cmd { hint(c, words); return nil }
	i, at := l.cursor-1, l.underWay(c)
	user := i >= 0 && l.steps[i].job == nil
	atOnce := user && l.atOnce(c, i)
	stays := c.Now().Sub(l.pressed) < held // the finger, on the key
	l.pressed = c.Now()
	switch {
	case l.looking(c):
		return say("One moment: still looking at how things stand.")
	case i < 0 && l.waits(c) && l.hand: // to be read there first
		l.follow = true
		l.point(c, at+1)
		return nil
	case i < 0 && l.waits(c):
		return l.open(c, at)
	case i >= 0 && l.steps[i].status != nil && l.good(c, i) && (atOnce || !user):
		return say(l.steps[i].label + ": " + l.statusText(c, i) + ". There is nothing to do.")
	case atOnce && (stays || c.Now().Before(l.early)):
		return say("One moment: read this step first. Then press " + l.selectName(c) + ".")
	case user:
		l.early = c.Now().Add(quiet) // a second press would undo it: its status does not show it yet
		return l.open(c, i)
	case l.starting(c):
		return say("One moment: getting ready.")
	case i < 0 && l.at < 0 && l.unread(c):
		if l.scroll(c, 1); !l.unread(c) { // the key may be held down
			dashygotui.Local[views.Where](c, "").Again()
		}
		return nil
	case i < 0 && l.at < 0:
		return l.start(c)
	case l.waits(c):
		return say(l.steps[at].label + " comes first. It needs you.")
	case at >= 0:
		return say(l.steps[at].label + " is under way. " + l.stopping(c, at))
	}
	l.all, l.follow, l.touched, l.chosen[i] = l.stuck == i, true, time.Time{}, true
	return l.begin(c, i)
}

// toggle leaves the step under the cursor out, or includes it.
func (l *state[S]) toggle(c *dashygotui.Context[S]) {
	i := l.cursor - 1
	switch {
	case i < 0:
		hint(c, "Space leaves one step out. Move to it first.")
	case l.task(c, i).Running():
		hint(c, l.steps[i].label+" is under way. "+l.stopping(c, i))
	case l.good(c, i):
		hint(c, l.steps[i].label+" is done already.")
	default:
		l.chosen[i] = !l.takes(c, i)
	}
}

// wrote reports whether step i has a run whose output can be shown.
func (l *state[S]) wrote(c *dashygotui.Context[S], i int) bool {
	return i >= 0 && !l.task(c, i).Began.IsZero()
}

// next is what to do once everything is done, or nil.
func (l *state[S]) next(c *dashygotui.Context[S]) []string {
	if l.Next == nil || l.looking(c) || l.underWay(c) >= 0 || l.remaining(c)+l.skipped(c) > 0 {
		return nil
	}
	return l.Next(c.State())
}

// opened and left are the window coming on screen and going off it.
func (l *state[S]) opened(c *dashygotui.Context[S]) {
	l.read = nil
	if l.shown = true; l.at >= 0 {
		l.follow = true
		l.point(c, l.at+1)
	}
}

func (l *state[S]) left(c *dashygotui.Context[S]) {
	l.shown = false
	switch {
	case l.at < 0 || l.opening:
	case l.waits(c):
		c.Flash(l.Title + " waits for you: " + l.steps[l.at].label + ".")
	default:
		hint(c, l.Title+" goes on: "+l.steps[l.at].label+".")
	}
}

// sees reports whether the user is looking at a line of the window.
func (l *state[S]) sees(line int) bool { return l.shown && l.cursor == line }

// point moves the cursor to a line, unless the user has the window open and has moved it
// somewhere else.
func (l *state[S]) point(c *dashygotui.Context[S], line int) {
	if !l.shown {
		l.follow = true
	}
	if l.follow {
		l.cursor, l.top = line, 0
		l.early = c.Now().Add(quiet)
	}
}

// selectNames are the keys that do what the line under the cursor is about: those bound
// to Select that the window does not use for something else, or else Enter.
func (l *state[S]) selectNames(c *dashygotui.Context[S]) []string {
	names := slices.DeleteFunc(keylabel.Keys(c.Keys().Select), func(n string) bool { return slices.Contains([]string{"space", "x", "y", "o"}, n) })
	if len(names) == 0 {
		return []string{"enter"}
	}
	return names
}

// selectName is that key as a sentence names it, such as "Enter".
func (l *state[S]) selectName(c *dashygotui.Context[S]) string {
	return keylabel.Name(l.selectNames(c)[0])
}

// keys handles a key press in the window.
func (l *state[S]) keys(c *dashygotui.Context[S], msg tea.KeyPressMsg) (tea.Cmd, bool) {
	l.touched = c.Now()
	k, name, lines := c.Keys(), msg.String(), len(l.steps)+1
	move := func(line int) (tea.Cmd, bool) {
		l.cursor, l.top = (line+lines)%lines, 0
		l.follow = l.cursor == l.at+1
		return nil, true
	}
	switch strings.ToLower(name) {
	case "space":
		l.toggle(c)
		return nil, true
	case "x":
		if at := l.underWay(c); (at >= 0 || l.starting(c)) && (l.all || !l.firm(c, at)) {
			l.halt(c)
			return nil, true
		}
	case "o":
		if i := l.cursor - 1; l.wrote(c, i) {
			l.steps[i].job.Follow(c)
			return nil, true
		}
	case "y":
		if next := l.next(c); l.cursor == 0 && next != nil {
			hint(c, "Copied, if your terminal allows it.")
			return tea.SetClipboard(cmp.Or(l.address(c), strings.Join(next, "\n"))), true
		}
	}
	switch {
	case slices.Contains(l.selectNames(c), name):
		return l.choose(c), true
	case key.Matches(msg, k.Up):
		return move(l.cursor - 1)
	case key.Matches(msg, k.Down):
		return move(l.cursor + 1)
	case key.Matches(msg, k.Home):
		return move(0)
	case key.Matches(msg, k.End):
		return move(lines - 1)
	case key.Matches(msg, k.PageUp):
		l.scroll(c, -1)
	case key.Matches(msg, k.PageDown):
		l.scroll(c, 1)
	default:
		return nil, false
	}
	return nil, true
}
