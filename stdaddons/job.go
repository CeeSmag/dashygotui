package stdaddons

import (
	"cmp"
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/job"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/modal"
)

// Job is a row that does something that takes a while: take a backup, install a
// package, start a service. Opening the row starts the work, which runs in the
// background. When it takes longer than half a second a pop-up opens by itself and shows
// its steps, how far it is and the end of what it writes: o shows all of that, and x cancels
// the work. The user can close the pop-up and the work goes on. The row then shows how far the work is, and
// opening it again brings the pop-up back, which stays until the user has seen how it ended.
//
//	var backupOpt = stdaddons.Job[dashboard.State]{
//		Label: "Back Up Now",
//		Work:  func(ctx context.Context, s dashboard.State) (string, error) { return s.Disk.BackUp(ctx) },
//	}
//
// The pop-up opens where the work was started, for whoever waits there, wherever the row is:
// on a page, in a window or a view, or over a pop-up with a key that runs the row, such as
// that of a thing in a [dashygotui.Table]. It does not open for a user who has gone somewhere
// else by then, is at the keys or in a text field, or has another pop-up open: the row and the
// footer say how the work goes, and how it ended. Of work that is over sooner only the footer speaks, but when it fails the
// pop-up always opens and says why, unless another one is open. The row then says that it
// failed, and opening it says why before it is tried again. A work that the user has
// canceled, or not given the rights for, has not failed.
//
// What the work writes to [logs.TaskOutput], the steps it names there with
// [logs.Output.Step] and how far it says it is, is what the user sees. For work of a
// second or two that says nothing, an option's Run with
// [dashygotui.Context.RunTask] is enough. How the work ended is not offered to the
// Result hooks.
//
// Several jobs to be done in order are a steps.List.
type Job[S any] struct {
	// Label is the row text. Required.
	Label string
	// ID names the row for other features, as [dashygotui.Option.ID] does. Two jobs with
	// one Label need it, or it is a startup error: they would be taken for the same job.
	ID string
	// Help says in a sentence or two what the job is for. Optional.
	Help string
	// Status says how what the job is about stands, read from the state. The job is
	// done when it says ToneGood, not when Work returned. Without one it is never
	// done: the row does the work each time. Optional.
	Status func(s S) dashygotui.Status
	// Changes lists what Work will change, a line each. The user reads it before the
	// work starts, each time and wherever it is started from, and says yes or no.
	// Nothing listed, nothing asked. Optional.
	Changes func(s S) []string
	// Ask returns a question of your own in place of the one that Changes makes, asked wherever
	// that would be: a [modal.Typed] with a word to type out, or a [modal.Confirm] with words of
	// its own, neither with a callback; nil when there is nothing to ask this time. In a list of
	// steps such a job is one that needs the user. Set Changes or Ask. Optional.
	Ask func(ctx *dashygotui.Context[S]) dashygotui.Modal[S]
	// Rights is called before Work, in the background: nil when the application may do
	// it, a [dashygotui.RunFirst] with the command that asks the user for administrator
	// rights, or another reason why not. After that command comes Work, so a Then is not
	// used, and Work cannot ask for a command of its own. Optional.
	Rights func(ctx context.Context, s S) error
	// Pending is the footer message meanwhile, and what the pop-up says of work that names no
	// steps. It defaults to "Working: " and the Label.
	Pending string
	// Work does the job, as the function of a [dashygotui.Context.RunTask] does. It
	// must return when ctx is cancelled, because the user can cancel it. It returns the
	// message to show, or why it failed: with an error the message is not shown. Required.
	Work func(ctx context.Context, s S) (message string, err error)
	// WhenDone is what opening the row does once the job is done, such as undoing it. It
	// is called as the Run of an option is. By default the row only says that there is
	// nothing to do. It needs a Status. Optional.
	WhenDone func(ctx *dashygotui.Context[S]) tea.Cmd
	// OnSuccess runs once each time Work has succeeded, with its message, wherever it was
	// started from: to leave the dashboard after an update, say. It comes after everything
	// else that the end of the work does. Work that ends when the dashboard is gone has
	// none. Optional.
	OnSuccess func(ctx *dashygotui.Context[S], message string) tea.Cmd
	// MustFinish says that Work leaves something broken when it is stopped halfway, such as
	// an update of the system. The user is not offered to cancel it, its ctx is never
	// cancelled, and who wants to leave can only wait for its end; so does
	// [dashygotui.Dashboard.Run], also when the terminal is closed (see there for the line
	// that this needs in main). Give what may hang a time limit of your own. Optional.
	MustFinish bool
}

// spec is the job for package job. A steps.List makes the same of it, but for the Row: the list has
// a window of its own. Without an ID that is the tag, so that two jobs with one tag are a startup
// error.
func (j Job[S]) spec() job.Spec[S] {
	tag := job.Tag(j.ID, j.Label)
	return job.Spec[S]{Tag: tag, Row: cmp.Or(j.ID, tag), Label: j.Label, Pending: cmp.Or(j.Pending, "Working: "+j.Label+"..."),
		Changes: j.Changes, Ask: j.Ask, Rights: j.Rights, Work: j.Work, MustFinish: j.MustFinish, OnSuccess: j.OnSuccess}
}

// Addons implements [dashygotui.Addon].
func (j Job[S]) Addons() []dashygotui.Addon[S] {
	switch {
	case strings.TrimSpace(j.Label) == "" || j.Work == nil:
		return invalid[S]("stdaddons.Job %q needs a Label and a Work", strings.TrimSpace(j.Label))
	case j.Changes != nil && j.Ask != nil:
		return invalid[S]("stdaddons.Job %q has both Changes and an Ask, and there is one question: use one", j.Label)
	case j.WhenDone != nil && j.Status == nil:
		return invalid[S]("stdaddons.Job %q has a WhenDone but no Status that says when it is", j.Label)
	}
	r := jobRow[S]{Job: j, spec: j.spec()}
	return []dashygotui.Addon[S]{dashygotui.Option[S]{
		ID:    r.spec.Row,
		Label: j.Label, Help: j.Help, Status: j.Status,
		Badge: r.badge, Ask: r.first, Run: r.run,
	}}
}

// jobRow is what the row of a job does.
type jobRow[S any] struct {
	Job[S]
	spec job.Spec[S]
}

// underWay reports whether the work is, or was until a moment ago: the row does not go
// back to what Status said before it.
func (j jobRow[S]) underWay(c *dashygotui.Context[S]) bool {
	return c.Task(j.spec.Tag).Running() || j.Status != nil && j.spec.Outdated(c)
}

// status is the job's Status, the zero one when it has none.
func (j jobRow[S]) status(c *dashygotui.Context[S]) dashygotui.Status {
	if j.Status == nil {
		return dashygotui.Status{}
	}
	return j.Status(c.State())
}

// does is what opening the row does now, for the help screen: "" when run starts the work.
func (j jobRow[S]) does(c *dashygotui.Context[S]) string {
	switch done := j.status(c).Tone == dashygotui.ToneGood; {
	case j.underWay(c):
		return "shows how far it is, and what it writes"
	case !done && j.spec.Unread(c):
		return "shows why it failed"
	case done:
		return "does not do it again: it is done"
	}
	return ""
}

// badge is how the job stands.
func (j jobRow[S]) badge(c *dashygotui.Context[S]) string {
	if row := dashygotui.Local[work.Row](c, j.spec.Row); row.Does == nil {
		row.Does = func() string { return j.does(c) }
	}
	t, st := c.Task(j.spec.Tag), j.status(c)
	stopped := errors.Is(t.Err, dashygotui.ErrStopped)
	switch {
	case t.Stopping:
		st = dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "canceling"}
	case t.Running(), j.underWay(c) && c.Err() == nil: // while the polls fail there is nothing to wait for
		st = dashygotui.Status{Tone: dashygotui.ToneInfo, Text: job.Gauge(c, t)}
		if _, known := t.Output.Percent(); !known && t.Running() {
			st.Text = strings.TrimSpace(job.Shown(c, work.Step(t.Output))[0] + " " + st.Text)
		}
	case t.Err != nil && !stopped && !job.Refused(t.Err) && st.Tone != dashygotui.ToneGood:
		st = dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "failed"}
	case j.Status != nil || t.Ended.IsZero() || job.Refused(t.Err): // what Status says, or nothing
	case stopped:
		st = dashygotui.Status{Tone: dashygotui.ToneMuted, Text: work.Canceled}
	default:
		st = dashygotui.Status{Tone: dashygotui.ToneGood, Text: "done"}
	}
	return c.StatusBadge(st)
}

// first is the Ask of the row, what the user sees before run is called: the work itself
// when there is something to see of it, otherwise what it will change. As an Ask it
// comes over what the user is typing in, and is not opened a second time.
func (j jobRow[S]) first(c *dashygotui.Context[S]) dashygotui.Modal[S] {
	done := j.status(c).Tone == dashygotui.ToneGood
	switch {
	case j.underWay(c), !done && j.spec.Unread(c):
		return j.spec.Popup() // which accepts nothing, so run is not called
	case done:
		return nil
	}
	return j.spec.Question(c)
}

func (j jobRow[S]) run(c *dashygotui.Context[S]) tea.Cmd {
	if st := j.status(c); st.Tone == dashygotui.ToneGood {
		if j.WhenDone != nil {
			return j.WhenDone(c)
		}
		c.FlashResult(j.Label+": "+cmp.Or(st.Text, "done")+". There is nothing to do.", nil)
		return nil
	}
	// A row that opens a pop-up is not held by its tasks, so this one can be opened again
	// to show its work. OpenModal would also take away what the user is typing in.
	c.PushModal(&modal.Notice[S]{})
	c.PopModal()
	return j.spec.Start(c, j.spec.Failed)
}
