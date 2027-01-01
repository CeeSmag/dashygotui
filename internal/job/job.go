// Package job is what a row that does a job (stdaddons.Job) and a list of such rows
// (steps.List) have in common: how the work is started, what is said when it ends, and
// the pop-up that shows it.
package job

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/internal/polls"
	"github.com/CeeSmag/dashygotui/internal/said"
	"github.com/CeeSmag/dashygotui/internal/views"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Spec is a job, whoever starts it.
type Spec[S any] struct {
	Tag, Label, Pending string
	Row                 string                                           // the ID of its row, when that is to show it after a moment
	Changes             func(S) []string                                 // see Question; the pop-up asks it before it does the work again
	Ask                 func(*dashygotui.Context[S]) dashygotui.Modal[S] // the question in place of that
	Rights              func(context.Context, S) error
	Work                func(context.Context, S) (string, error)
	MustFinish          bool
	OnSuccess           func(*dashygotui.Context[S], string) tea.Cmd
}

// then is a function that comes after a task.
type then[S any] = func(*dashygotui.Context[S], dashygotui.TaskResult) tea.Cmd

// memory is what a dashboard knows of the last run of a job, beside its task.
type memory struct {
	said   string // the message of a success
	unread bool   // it failed, and nobody has seen why: another pop-up was open
	poll   int    // the first poll to begin after it was done, see Outdated
}

func (j Spec[S]) memory(c *dashygotui.Context[S]) *memory {
	return dashygotui.Local[memory](c, j.Tag)
}

// Question is the application's own, or lists what the work will change, to be accepted before
// Start. It is nil when there is nothing to ask.
func (j Spec[S]) Question(c *dashygotui.Context[S]) dashygotui.Modal[S] {
	if j.Ask != nil {
		return j.Ask(c)
	}
	if j.Changes == nil {
		return nil
	}
	lines := []string{"This will happen:", ""}
	for _, change := range j.Changes(c.State()) {
		lines = append(lines, "- "+change)
	}
	if len(lines) == 2 {
		return nil
	}
	return &modal.Confirm[S]{Title: j.Label, Lines: lines, Accept: "Do it"}
}

// Start does the work in the background, with its rights first, unless it is under way.
// It asks nothing: see Question. Failed is the then function that says how it ended; one
// of the caller's own may call it. OnSuccess comes after them.
func (j Spec[S]) Start(c *dashygotui.Context[S], next ...then[S]) tea.Cmd {
	if c.Task(j.Tag).Running() {
		return nil
	}
	dashygotui.Local[work.Known](c, "").AddJob(j.Tag, work.Job{Label: j.Label, MustFinish: j.MustFinish, Row: j.Row})
	s, mem := c.State(), j.memory(c)
	*mem = memory{}
	do := func(ctx context.Context) (string, error) { return j.Work(ctx, s) }
	keep := func(c *dashygotui.Context[S], r dashygotui.TaskResult) tea.Cmd {
		if r.Err == nil {
			*mem = memory{said: r.Text, poll: dashygotui.Local[polls.Count](c, "").Next} // a success is followed by a poll
		}
		return nil
	}
	done := func(c *dashygotui.Context[S], r dashygotui.TaskResult) tea.Cmd {
		if r.Err != nil || j.OnSuccess == nil {
			return nil
		}
		return j.OnSuccess(c, r.Text)
	}
	return c.RunTask(j.Tag, j.Pending, func(ctx context.Context) (string, error) {
		if j.Rights == nil {
			return do(ctx)
		}
		err := j.Rights(ctx, s)
		if first, ok := errors.AsType[*dashygotui.RunFirst](err); ok && first.Cmd != nil {
			return "", &dashygotui.RunFirst{Cmd: first.Cmd, Then: do, // not Rights again
				Refused: cmp.Or(first.Refused, "no administrator rights were given; nothing was changed")}
		}
		if err != nil {
			return "", err
		}
		return do(ctx)
	}, slices.Concat([]then[S]{keep}, next, []then[S]{done})...)
}

// Failed is a then function for Start. It says in the footer how the work ended, and when
// it failed it opens the pop-up that shows why. A user who is busy in another pop-up is
// left alone: Unread then says that nobody has seen why.
//
// A message that comes with an error is not shown: "Installed." beside the reason why not
// is only the short way to write it, return "Installed.", cmd.Run().
func (j Spec[S]) Failed(c *dashygotui.Context[S], r dashygotui.TaskResult) tea.Cmd {
	switch {
	case r.Err == nil && r.Text == "":
		c.FlashResult(j.Label+": done.", nil)
	case r.Err == nil || Refused(r.Err): // the footer says it in the application's words
	case errors.Is(r.Err, dashygotui.ErrStopped):
		c.Flash(j.Label + ": " + work.Canceled)
	default:
		c.FlashError(j.Label + " failed: " + text.OneLine(r.Err.Error()))
		if dashygotui.Local[views.Where](c, "").PopUps() == 0 {
			c.PushModal(j.Popup())
		} else {
			j.SetUnread(c, true)
		}
	}
	return nil
}

// Refused reports whether a task ended with err because the user did not let its first
// command run: nothing has happened then, so nothing has failed.
func Refused(err error) bool {
	first, ok := errors.AsType[*dashygotui.RunFirst](err)
	return ok && first.Cmd != nil
}

// Unread reports whether the last run failed and nobody has seen why.
func (j Spec[S]) Unread(c *dashygotui.Context[S]) bool { return j.memory(c).unread }

// SetUnread notes whether somebody has still to see why the last run failed, for one who
// shows it elsewhere than in the pop-up.
func (j Spec[S]) SetUnread(c *dashygotui.Context[S], unread bool) { j.memory(c).unread = unread }

// Outdated reports whether the work has been done so lately that the state is from before
// that: a Status read from it still says what it said then.
func (j Spec[S]) Outdated(c *dashygotui.Context[S]) bool {
	n := dashygotui.Local[polls.Count](c, "")
	return n.Last > 0 && n.Seen < j.memory(c).poll // without a Poll, the state is never old
}

// Follow opens the details over what is open: all that the work writes, and how it ended. Its keys
// stop the work, do it again and copy what it has written.
func (j Spec[S]) Follow(c *dashygotui.Context[S]) {
	var output wrapped
	var ended outcome
	c.PushModal(details[S]{tag: j.Tag, Notice: &modal.Notice[S]{
		Width: 90, Tail: true,
		Content: func(c *dashygotui.Context[S], inner int) (title, badge string, lines []string) {
			t, th := c.Task(j.Tag), c.Theme()
			if lines = output.at(th, Shown(c, t.Output.Lines()...), inner); len(lines) > 0 {
				lines = append(lines, "")
			}
			style, words := j.stands(c, t)
			return j.Label, j.badge(c, t, Gauge(c, t), inner), append(lines, ended.in(th, style, words, inner)...)
		},
		Keys: func(c *dashygotui.Context[S]) []dashygotui.Shortcut[S] {
			return append(j.keys(c), dashygotui.Shortcut[S]{Key: "o", Do: j.close}) // as it was opened
		},
		OnClose: func(c *dashygotui.Context[S]) tea.Cmd { j.SetUnread(c, false); return nil },
	}})
}

// close closes the pop-up on screen, whose user has seen how the work stands.
func (j Spec[S]) close(c *dashygotui.Context[S]) {
	c.PopModal()
	j.SetUnread(c, false)
}

// details is a notice that keeps rows for what is still to come only while the work goes on. When
// it is over, the notice is as high as its text.
type details[S any] struct {
	*modal.Notice[S]
	tag string
}

// ScrollMax implements [dashygotui.ScrollableModal].
func (d details[S]) ScrollMax(c *dashygotui.Context[S], size dashygotui.Size) int {
	dashygotui.Local[views.Where](c, "").Shows(d.tag, false)
	return d.Notice.ScrollMax(c, size)
}

// Render implements [dashygotui.Modal].
func (d details[S]) Render(c *dashygotui.Context[S], size dashygotui.Size) []string {
	n := *d.Notice
	n.Tail = c.Task(d.tag).Running() // the place it is scrolled to has been seen to already
	return n.Render(c, size)
}

// goesOn is what a pop-up says while the work is under way.
const goesOn = "Running in the background. You can close this window."

// stands is how the work stands or has ended, in words.
func (j Spec[S]) stands(c *dashygotui.Context[S], t dashygotui.Task) (lipgloss.Style, string) {
	switch th := c.Theme(); {
	case t.Stopping:
		return th.Amber, "Canceling... This can take a moment."
	case t.Running() && j.MustFinish:
		return th.Muted, "This task cannot be canceled. " + goesOn
	case t.Running():
		return th.Muted, goesOn
	case t.Err == nil:
		return th.Green, th.G.Check + " " + cmp.Or(j.memory(c).said, "Done.")
	case errors.Is(t.Err, dashygotui.ErrStopped):
		return th.Amber, "Canceled."
	case Refused(t.Err):
		return th.Amber, t.Err.Error()
	default:
		return th.Red, th.G.Cross + " Failed: " + t.Err.Error()
	}
}

// badge is what the top border of a pop-up with inner cells says of t: which step is under way, or
// that it failed, for the reason may be longer than the screen. gauge comes after it.
func (j Spec[S]) badge(c *dashygotui.Context[S], t dashygotui.Task, gauge string, inner int) string {
	th := c.Theme()
	names, at := t.Output.Steps()
	switch {
	case t.Running() && at >= 0:
		badge := fmt.Sprintf("step %d of %d  %s", at+1, len(names), gauge)
		if text.Width(j.Label+badge) > inner-11 { // what the border leaves for both
			badge = fmt.Sprintf("%d/%d  %s", at+1, len(names), gauge)
		}
		return badge
	case !t.Running() && t.Err != nil && !errors.Is(t.Err, dashygotui.ErrStopped) && !Refused(t.Err):
		return th.Red.Render(th.G.Cross+" failed") + " " + gauge
	}
	return gauge
}

// Shown is lines, which the work has written or the application says of it, without the secrets that the
// dashboard knows. There are as many as before.
func Shown[S any](c *dashygotui.Context[S], lines ...string) []string {
	mask := dashygotui.Local[views.Where](c, "").Masked
	all := strings.Join(lines, "\n")
	masked := mask(all)
	if masked == all {
		return lines
	}
	if out := strings.Split(masked, "\n"); len(out) == len(lines) {
		return out
	}
	out := make([]string, len(lines)) // a secret of several lines was in several of these
	for i, l := range lines {
		out[i] = mask(l)
	}
	return out
}

// outcome is how the work stands or has ended, as it was last drawn: an error may be as long as an
// output, and is asked for a few times for each key.
type outcome struct {
	words string
	th    *theme.Theme
	inner int
	lines []string
}

// in is words in lines of inner cells.
func (o *outcome) in(th *theme.Theme, style lipgloss.Style, words string, inner int) []string {
	if o.words != words || o.th != th || o.inner != inner {
		*o = outcome{words: words, th: th, inner: inner}
		for _, l := range plain(words) {
			for _, part := range link.Wrap(th, l, inner) {
				o.lines = append(o.lines, style.Render(part))
			}
		}
	}
	return o.lines
}

// plain is s as lines that can be drawn: an error may quote what a command wrote.
func plain(s string) []string {
	var o logs.Output
	_, _ = io.WriteString(&o, s) // it never fails
	return o.Lines()
}

func (j Spec[S]) keys(c *dashygotui.Context[S]) []dashygotui.Shortcut[S] {
	t := c.Task(j.Tag)
	switch {
	case t.Stopping, t.Running() && j.MustFinish:
		return nil
	case t.Running():
		return []dashygotui.Shortcut[S]{{Key: "x", Label: "Cancel", Tone: dashygotui.ToneDanger, Do: func(c *dashygotui.Context[S]) { c.StopTask(j.Tag) }}}
	}
	again := "Again"
	if t.Err != nil && !errors.Is(t.Err, dashygotui.ErrStopped) {
		again = "Try again"
	}
	return []dashygotui.Shortcut[S]{
		{Key: "r", Label: again, Run: func(c *dashygotui.Context[S]) tea.Cmd {
			return c.Ask(j.Question(c), func(c *dashygotui.Context[S]) tea.Cmd { return j.Start(c, j.Failed) })
		}},
		{Key: "y", Label: "Copy", Run: func(c *dashygotui.Context[S]) tea.Cmd { return Copy(c, t) }},
	}
}

// Copy puts what a run wrote, and why it failed, on the clipboard.
func Copy[S any](c *dashygotui.Context[S], t dashygotui.Task) tea.Cmd {
	lines := Shown(c, t.Output.Lines()...)
	switch {
	case errors.Is(t.Err, dashygotui.ErrStopped):
		lines = append(lines, work.Canceled)
	case t.Err != nil:
		lines = append(lines, t.Err.Error())
	}
	if len(lines) == 0 {
		dashygotui.Local[said.Footer](c, "").Hint("There is nothing to copy.")
		return nil
	}
	dashygotui.Local[said.Footer](c, "").Hint("Copied, if your terminal allows it.")
	return tea.SetClipboard(strings.Join(lines, "\n"))
}

// took is how long t has taken by now, or took.
func took[S any](c *dashygotui.Context[S], t dashygotui.Task) time.Duration {
	if t.Running() {
		return c.Now().Sub(t.Began)
	}
	return t.Ended.Sub(t.Began)
}

// Gauge is how far t is and the time it has taken, in a few characters: "63% 0:42",
// "0:42" or "1:07:30".
func Gauge[S any](c *dashygotui.Context[S], t dashygotui.Task) string {
	gauge := work.Took(took(c, t))
	if pct, known := t.Output.Percent(); known && t.Running() {
		return fmt.Sprintf("%.0f%% ", pct) + gauge
	}
	return gauge
}

// Tag is the task tag of the job with that ID or, when it has none, that label: wherever
// it is started from, it is the same job.
func Tag(id, label string) string {
	if id != "" {
		return "job." + id
	}
	return "job:" + label // not "job.", or a label could be another job's ID
}
