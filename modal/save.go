package modal

import (
	"cmp"
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/internal/said"
	"github.com/CeeSmag/dashygotui/internal/views"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/theme"
)

// saver is the part of a pop-up that saves in the background while it stays open.
type saver struct {
	saving   bool
	stopping bool   // Esc was pressed meanwhile
	tag      string // of the save's task
	errText  string // why the last save, or the value, was refused
	secret   string // the value, when nobody may see it
}

// rows are the lines that say how saving goes, if there is anything to say. When it takes longer they
// show what the pop-up of a job does, in short: the step under way, if the save has named one, and
// the bar, whose row is kept free from the start.
func rows[S any](ctx *dashygotui.Context[S], s *saver, inner int) []string {
	th := ctx.Theme()
	switch {
	case s.errText != "":
		return append([]string{""}, reason(th, s.errText, inner)...)
	case !s.saving:
		return nil
	}
	t, words, bar := ctx.Task(s.tag), th.Muted.Render("Saving..."), ""
	if took := ctx.Now().Sub(t.Began); took >= work.Slow {
		bar = work.Bar(th, t.Output, took, inner)
		if step := work.Step(t.Output); step != "" {
			words = work.Doing(th, dashygotui.Local[views.Where](ctx, "").Masked(step), took, inner)
		}
	}
	if s.stopping {
		words = th.Muted.Render("Stopping...")
	}
	return []string{"", words, bar}
}

// reason draws why something was refused. It is wrapped, up to a few lines: the end of
// an error is often the part that helps.
func reason(th *theme.Theme, why string, inner int) []string {
	const most = 4
	lines := cut(th, link.Wrap(th, th.G.Cross+" "+why, inner), most, inner)
	for i, line := range lines {
		lines[i] = th.Red.Render(line)
	}
	return lines
}

// startSave runs save in the background for the pop-up s belongs to.
func startSave[S any](ctx *dashygotui.Context[S], s *saver, pending string, save func(context.Context) (string, error)) tea.Cmd {
	// The tag is free: a save that the user did not wait for may be under way still. Tags
	// are used again, because the dashboard remembers the last task of only so many.
	for n := 1; s.tag == "" || ctx.Task(s.tag).Running(); n++ {
		s.tag = fmt.Sprintf("modal.save.%d", n)
	}
	s.saving, s.stopping, s.errText = true, false, ""
	dashygotui.Local[views.Where](ctx, "").Shows(s.tag, true)
	// Without a message the user could leave, and lose it, without a word.
	return ctx.RunTask(s.tag, cmp.Or(pending, "Saving..."), save)
}

// escSave handles Esc while a save is under way, and reports whether the pop-up stays:
// the save is told to stop, and its result, which may still be a success, decides.
// A second Esc leaves a save that does not listen.
func escSave[S any](ctx *dashygotui.Context[S], s *saver) (stays bool) {
	if !s.saving || s.stopping {
		return false
	}
	s.stopping = ctx.StopTask(s.tag)
	return s.stopping
}

// endSave takes the result of that save: an error stays in the pop-up, a success
// closes it. The pop-up may have been left by then; see [dashygotui.ResultModal].
func endSave[S any](ctx *dashygotui.Context[S], s *saver, res dashygotui.TaskResult, onSaved func(*dashygotui.Context[S], string) tea.Cmd) (bool, tea.Cmd) {
	if !s.saving || res.Tag != s.tag {
		return false, nil
	}
	s.saving, s.stopping = false, false
	if res.Err != nil {
		dashygotui.Local[said.Footer](ctx, "").Refused(s.secret)
		s.errText = harmless.Line(res.Err.Error())
		return true, nil
	}
	ctx.CloseModal()
	ctx.FlashResult(res.Text, nil)
	if onSaved == nil {
		return true, ctx.Refresh()
	}
	return true, tea.Batch(ctx.Refresh(), onSaved(ctx, res.Text))
}
