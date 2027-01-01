package modal

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/internal/said"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Input limits: a password or a path can be long, a confirmation word cannot.
const (
	defaultEditLimit = 200
	typedLimit       = 40
)

// newInput builds a focused one-line input styled from the theme.
func newInput(th *theme.Theme, value string, limit int, secret bool) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = limit
	if secret {
		in.EchoMode = textinput.EchoPassword
		in.EchoCharacter = []rune(th.G.EchoChar)[0]
	}
	in.SetStyles(inputStyles(th))
	in.SetValue(value)
	in.Focus()
	return in
}

// drawInput is the row with the field in: the prompt, the text and a cell for the cursor
// at its end.
func drawInput(th *theme.Theme, in *textinput.Model, inner int) string {
	in.SetWidth(max(inner-3, 1))
	return th.Key.Render(th.G.Prompt+" ") + in.View()
}

func inputStyles(th *theme.Theme) textinput.Styles {
	styles := textinput.DefaultDarkStyles()
	styles.Cursor.Blink = false
	styles.Cursor.Color = lipgloss.Color(th.Palette.Cyan)
	styles.Focused.Text = lipgloss.NewStyle().Foreground(lipgloss.Color(th.Palette.White))
	styles.Focused.Placeholder = th.Muted
	return styles
}

// Edit is a one-line text editor, optionally masked for passwords.
//
// On Enter the trimmed text is checked with Validate, then handed to Submit
// (which runs on the update loop and closes the modal first) or to Save (which
// runs in the background while the modal stays open, showing any error inline
// and closing on success). Set at most one of Submit and Save; with neither,
// Enter just closes the modal. Esc, Ctrl+B and the dashboard's Back key cancel,
// except a Back key that types or edits, such as the default b: the field gets it.
//
// Text that is pasted goes into the field at the cursor and is never taken as keys: a line
// break at its end is dropped, one inside is a space. When it is too long, or a Secret
// had characters in it that nobody can see, the modal says so.
//
// The field, the reason why a value was refused and the keys are always on screen. A Help
// that does not fit above them scrolls with the up, down and page keys, and the border says
// which of its lines are on screen; Home and End move in the field.
//
// Cancelling while Save runs tells it to stop, by its ctx, and waits for its end. A
// Save that stopped leaves the editor open, with the text; one that finished after
// all has saved, so the modal closes and OnSaved runs. Cancelling once more leaves
// at once, and the footer then says how Save ended. OnSaved runs whenever Save has
// succeeded, also when the modal was left or replaced before that.
type Edit[S any] struct {
	// Title is shown in the pop-up's top border.
	Title string
	// Help is explanatory text shown above the input.
	Help string
	// Current is the present value, shown for reference unless Secret.
	Current string
	// Initial prefills the input.
	Initial string
	// Secret masks the input and hides Current. The value is not shown anywhere: where
	// Validate or Save names it in a message or an error, that reads "***" instead, and so
	// does all that the footer says from then on. Of a value of less than four characters the
	// whole word reads so that it is in: it may be a part of any word.
	Secret bool
	// Repeat asks for the value a second time and accepts it only when both are
	// the same: for a new password, which nobody can see while typing it. Cancelling the
	// second time goes back to the first, with its text. A value that was typed twice is
	// not asked for again after a "no" to Ask or an error from Save, until it is changed.
	Repeat bool
	// Limit caps the input length. Default 200.
	Limit int
	// AllowEmpty lets an empty value through to Submit or Save. By default an
	// empty value closes the modal with "Nothing was changed."
	AllowEmpty bool
	// Pending is the footer message while Save runs. It defaults to "Saving...".
	Pending string
	// Validate rejects a value with an error shown inline. Optional.
	Validate func(value string) error
	// Ask returns a question to put before a value that passed Validate is saved or
	// submitted: a [Confirm] with no OnAccept or a [Typed] with no OnConfirm, or nil
	// to go straight on. Cancelling it comes back to the editor, with what was typed,
	// and so does an error from Save. Optional.
	Ask func(ctx *dashygotui.Context[S], value string) dashygotui.Modal[S]
	// Submit receives the accepted value. The modal is already closed.
	Submit func(ctx *dashygotui.Context[S], value string) tea.Cmd
	// Save stores the accepted value in the background and returns a message
	// for the footer, or an error to show in the editor. It must return when ctx is
	// cancelled. When it takes longer than half a second the modal shows a bar, and the
	// step that Save has named with the Step of its logs.TaskOutput, if it has.
	Save func(ctx context.Context, value string) (message string, err error)
	// OnSaved is called, with the modal already closed, once Save has succeeded,
	// with the message Save returned. Return the command to run next, for
	// example one that restarts a server with the new setting; the dashboard
	// refreshes and shows the message as well. Optional.
	OnSaved func(ctx *dashygotui.Context[S], message string) tea.Cmd

	input textinput.Model
	ready bool
	saver

	// With Repeat.
	first  string // the value typed the first time
	second bool   // it is being typed the second time
	agreed bool   // both were first
}

// HandleKey implements dashygotui.Modal.
func (e *Edit[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	e.ensure(ctx)
	switch does := editRules(ctx.Keys()).action(msg.String()); does {
	case actCancel:
		switch {
		case escSave(ctx, &e.saver):
		case e.second:
			e.second, e.errText = false, ""
			e.input.SetValue(e.first)
			e.input.CursorEnd()
		default:
			ctx.PopModal()
		}
		return nil
	case actAccept:
		return e.accept(ctx)
	case actUp, actDown, actPageUp, actPageDown, actFirst, actLast:
		scrollText(ctx, e.box(ctx, ctx.Size()), does)
		return nil
	}
	if e.saving {
		return nil
	}
	e.errText = ""
	return typeInto(ctx, e, &e.input, msg)
}

// HandlePaste implements dashygotui.PasteModal: the text goes into the field at the
// cursor, as one line. While Save runs it does nothing.
func (e *Edit[S]) HandlePaste(ctx *dashygotui.Context[S], text string) tea.Cmd {
	e.ensure(ctx)
	if !e.saving {
		e.errText = pasteInto(&e.input, text)
	}
	return nil
}

func (e *Edit[S]) accept(ctx *dashygotui.Context[S]) tea.Cmd {
	if e.saving {
		return nil
	}
	value := e.value()
	switch {
	case e.second:
		e.second, e.agreed = false, value == e.first
		if !e.agreed {
			e.errText = "The two are not the same. Type it again."
			e.input.SetValue("")
			return nil
		}
	case value == "" && !e.AllowEmpty:
		ctx.PopModal()
		dashygotui.Local[said.Footer](ctx, "").Hint("Nothing was changed.")
		return nil
	}
	if e.Validate != nil {
		if err := e.Validate(value); err != nil {
			why := err.Error()
			if e.Secret {
				why = said.Without(why, value)
			}
			e.errText = harmless.Line(why)
			return nil
		}
	}
	if e.asksAgain(value) {
		e.first, e.second, e.agreed, e.errText = value, true, false, ""
		e.input.SetValue("")
		return nil
	}
	if e.Secret {
		e.secret = value
		dashygotui.Local[said.Footer](ctx, "").Hide(value)
	}
	if e.Ask == nil {
		return e.store(ctx, value)
	}
	return ctx.Ask(e.Ask(ctx, value), func(ctx *dashygotui.Context[S]) tea.Cmd { return e.store(ctx, value) })
}

// value is what the field has, as Validate, Save and Submit get it.
func (e *Edit[S]) value() string { return strings.TrimSpace(e.input.Value()) }

// asksAgain reports whether value, typed now, has to be typed a second time.
func (e *Edit[S]) asksAgain(value string) bool {
	return e.Repeat && (!e.agreed || value != e.first)
}

// store hands an accepted value on.
func (e *Edit[S]) store(ctx *dashygotui.Context[S], value string) tea.Cmd {
	switch {
	case e.Save != nil:
		save := e.Save
		return startSave(ctx, &e.saver, e.Pending, func(c context.Context) (string, error) { return save(c, value) })
	case e.Submit != nil:
		ctx.CloseModal()
		return e.Submit(ctx, value)
	}
	return accept(ctx)
}

// OnResult implements dashygotui.ResultModal: it takes the result of Save.
func (e *Edit[S]) OnResult(ctx *dashygotui.Context[S], res dashygotui.TaskResult) (bool, tea.Cmd) {
	return endSave(ctx, &e.saver, res, e.OnSaved)
}

func (e *Edit[S]) ensure(ctx *dashygotui.Context[S]) {
	if e.ready {
		return
	}
	e.ready = true
	limit := e.Limit
	if limit <= 0 {
		limit = defaultEditLimit
	}
	e.input = newInput(ctx.Theme(), e.Initial, limit, e.Secret)
	if e.Secret { // a new one may take their place
		dashygotui.Local[said.Footer](ctx, "").Hide(e.Initial, e.Current)
	}
}

// Render implements dashygotui.Modal.
func (e *Edit[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	e.ensure(ctx)
	return e.box(ctx, size).draw(ctx.Theme(), size.Rows, ctx.ModalScroll())
}

func (e *Edit[S]) box(ctx *dashygotui.Context[S], size dashygotui.Size) tall {
	th := ctx.Theme()
	w := width(size.Cols, 66)
	inner := w - 4
	var help, body []string
	if e.Help != "" {
		help = link.Wrap(th, e.Help, inner)
	}
	if e.Current != "" && !e.Secret {
		body = append(body, "", th.Muted.Render("Current: ")+th.Trunc(text.OneLine(e.Current), max(inner-9, 1)))
	}
	enter, cancel := "Save", cancelWord(ctx)
	switch {
	case e.second:
		body = append(body, "", th.Amber.Render(th.Trunc("Type it once more:", inner)))
		cancel = "Back"
	case e.asksAgain(e.value()):
		enter = "Next"
	}
	body = append(body, "", drawInput(th, &e.input, inner))
	body = append(body, rows(ctx, &e.saver, inner)...)
	k := ctx.Keys()
	rs := editRules(k)
	back := rs.back(k)
	if back == "Ctrl+B" { // named already
		back = "Esc"
	}
	body = append(body, "", keys(th, "Enter", enter, "Ctrl+B/"+back, cancel))
	return tall{title: e.Title, w: w, text: help, rest: body, by: rs.upDown(th, k)}
}

// Typed asks the user to type a word out before an irreversible action, so it
// cannot be confirmed by a stray Enter. Esc and the dashboard's Back key cancel,
// except a Back key that types or edits, such as the default b: the field gets it.
// Lines that do not all fit scroll above the field, as the Help of an [Edit] does. Until the last
// one has been on screen Enter goes on a page, and what was typed stays, as in a [Confirm].
type Typed[S any] struct {
	// Title is shown in the pop-up's top border.
	Title string
	// Lines describe what is about to happen.
	Lines []string
	// Word is what must be typed, exactly.
	Word string
	// Prompt asks for it, e.g. "Type RESET to continue".
	Prompt string
	// OnConfirm runs, with the modal already closed, when Word was typed. A question
	// needs none: the right word carries on with whatever asked it (see
	// [dashygotui.Context.Ask]). What it opens once the work has begun, it opens as
	// [Confirm.OnAccept] says.
	OnConfirm func(ctx *dashygotui.Context[S]) tea.Cmd
	// OnEmpty runs, with the modal already closed, when Enter is pressed on an
	// empty input. That accepts nothing: a pop-up this one was opened over comes
	// back, and a question does not go on. Optional; by default an empty input is an
	// error like any other wrong word.
	OnEmpty func(ctx *dashygotui.Context[S]) tea.Cmd

	input   textinput.Model
	ready   bool
	errText string
	question
}

// HandleKey implements dashygotui.Modal.
func (t *Typed[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	t.ensure(ctx)
	k := ctx.Keys()
	rs := typedRules(k)
	switch does := rs.action(msg.String()); does {
	case actCancel:
		ctx.PopModal()
		return nil
	case actUp, actDown, actPageUp, actPageDown, actFirst, actLast:
		scrollText(ctx, t.box(ctx, ctx.Size()), does)
		return nil
	case actAccept:
		if box := t.box(ctx, ctx.Size()); !t.read { // what was typed stays
			more(ctx, box)
			return nil
		}
		value := strings.TrimSpace(t.input.Value())
		t.input.SetValue("") // coming back to it, the word must be typed again
		switch {
		case value == "" && t.OnEmpty != nil:
			ctx.PopModal()
			return t.OnEmpty(ctx)
		case value == t.Word && t.OnConfirm != nil:
			asked := accept(ctx)
			return tea.Batch(t.OnConfirm(ctx), asked)
		case value == t.Word:
			if cmd, asked := ctx.Accept(); asked {
				return cmd
			}
		}
		t.errText = "Type the word " + t.Word + " exactly, or press " + rs.back(k) + " to cancel."
		return nil
	}
	t.errText = ""
	return typeInto(ctx, t, &t.input, msg)
}

// HandlePaste implements dashygotui.PasteModal: the text goes into the field at the
// cursor, as one line. The word must still be accepted with Enter.
func (t *Typed[S]) HandlePaste(ctx *dashygotui.Context[S], text string) tea.Cmd {
	t.ensure(ctx)
	t.errText = pasteInto(&t.input, text)
	return nil
}

func (t *Typed[S]) ensure(ctx *dashygotui.Context[S]) {
	if !t.ready {
		t.ready = true
		t.input = newInput(ctx.Theme(), "", typedLimit, false)
	}
}

// Render implements dashygotui.Modal.
func (t *Typed[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	t.ensure(ctx)
	return t.box(ctx, size).draw(ctx.Theme(), size.Rows, ctx.ModalScroll())
}

func (t *Typed[S]) box(ctx *dashygotui.Context[S], size dashygotui.Size) tall {
	th := ctx.Theme()
	w := width(size.Cols, 72)
	inner := w - 4
	var why []string
	if t.errText != "" {
		why = append(why, reason(th, t.errText, inner)...)
	}
	body := []string{""}
	// It says which word: that may be at its end. There is room for a line of the text all the same.
	for _, line := range cut(th, text.Wrap(t.Prompt, inner), min(max(size.Rows-5-len(why), 1), 3), inner) {
		body = append(body, th.Amber.Render(line))
	}
	if body = append(body, drawInput(th, &t.input, inner)); len(why) > 0 {
		body = append(append(body, ""), why...)
	}
	k := ctx.Keys()
	rs := typedRules(k)
	back, cancel := rs.back(k), cancelWord(ctx)
	hints := []string{keys(th, back, cancel)}
	body = append(append(body, ""), hints...)
	box := tall{title: t.Title, w: w, text: wrapAll(th, t.Lines, inner), rest: body, by: rs.upDown(th, k)}
	return t.ask(th, box, size.Rows, ctx.ModalScroll(), hints, back, cancel)
}
