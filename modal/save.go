package modal

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// saver is the part of a pop-up that saves in the background while it stays open.
type saver struct {
	saving   bool
	stopping bool   // Esc was pressed meanwhile
	tag      string // of the save's task
	errText  string // why the last save, or the value, was refused
}

// rows are the lines that say how saving goes, if there is anything to say.
func (s *saver) rows(th *theme.Theme, inner int) []string {
	switch {
	case s.errText != "":
		return append([]string{""}, reason(th, s.errText, inner)...)
	case s.stopping:
		return []string{"", th.Muted.Render("Stopping...")}
	case s.saving:
		return []string{"", th.Muted.Render("Saving...")}
	}
	return nil
}

// reason draws why something was refused. It is wrapped, up to a few lines: the end of
// an error is often the part that helps.
func reason(th *theme.Theme, why string, inner int) []string {
	const most = 4
	lines := text.Wrap(th.G.Cross+" "+why, inner)
	if len(lines) > most {
		lines = append(lines[:most-1], th.Trunc(strings.Join(lines[most-1:], " "), inner))
	}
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
	return ctx.RunTask(s.tag, pending, save)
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
		s.errText = text.OneLine(res.Err.Error())
		return true, nil
	}
	ctx.CloseModal()
	ctx.FlashResult(res.Text, nil)
	if onSaved == nil {
		return true, ctx.Refresh()
	}
	return true, tea.Batch(ctx.Refresh(), onSaved(ctx, res.Text))
}

// hide takes a secret out of a text that is about to be shown, also where it is written
// as %q writes it. One of less than four characters stays: it is a part of other words.
func hide(secret, s string) string {
	if utf8.RuneCountInString(secret) < 4 {
		return s
	}
	quoted := strconv.Quote(secret)
	return strings.NewReplacer(secret, "***", quoted[1:len(quoted)-1], "***").Replace(s)
}

// hiding is save with the secret taken out of its message and its error. Those are shown
// in the pop-up, and in the footer to a user who has left it.
func hiding(secret string, save func(context.Context) (string, error)) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		msg, err := save(ctx)
		if first, ok := errors.AsType[*dashygotui.RunFirst](err); ok { // it goes on with that one
			hidden := *first
			if why := hide(secret, first.Error()); why != first.Error() {
				hidden.Refused = why
			}
			if first.Then != nil {
				hidden.Then = hiding(secret, first.Then)
			}
			return "", &hidden
		}
		if err != nil {
			err = &hiddenError{err: err, secret: secret}
		}
		return hide(secret, msg), err
	}
}

// hiddenError is an error with a secret taken out of its text.
type hiddenError struct {
	err    error
	secret string
}

func (e *hiddenError) Error() string { return hide(e.secret, e.err.Error()) }
func (e *hiddenError) Unwrap() error { return e.err }
