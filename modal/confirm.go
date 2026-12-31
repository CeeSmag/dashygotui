package modal

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
)

// Confirm is a yes/no confirmation. Enter or y accepts; Esc, n, q or the
// dashboard's Back key cancels. Lines that do not all fit scroll with the arrow, page,
// Home and End keys, and the border says which of them are on screen. Until the last one has been,
// Enter, y and the Select keys go on a page, as the last row says, and nothing is accepted.
type Confirm[S any] struct {
	// Title is shown in the pop-up's top border.
	Title string
	// Lines describe what will happen; they are wrapped to fit.
	Lines []string
	// Accept labels the accepting key, e.g. "Delete". Default "Confirm". The
	// special label "Back" makes the modal an acknowledgement: Enter and Esc
	// both just leave it.
	Accept string
	// OnAccept runs, with the modal already closed, when the user accepts. A question
	// needs none: accepting it carries on with whatever asked it, such as the Run of
	// the option whose Ask this is (see [dashygotui.Context.Ask]). To show how the work
	// goes, use OpenModal: Esc in a pop-up opened with PushModal comes back to this
	// question, where Enter would do it all again.
	OnAccept func(ctx *dashygotui.Context[S]) tea.Cmd
	// OnCancel runs, with the modal already closed, when the user cancels.
	// Optional.
	OnCancel func(ctx *dashygotui.Context[S]) tea.Cmd

	question
}

// HandleKey implements dashygotui.Modal.
func (c *Confirm[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	switch does := confirmRules(ctx.Keys()).action(msg.String()); does {
	case actAccept, actMore:
		if t := c.box(ctx, ctx.Size()); !c.read {
			more(ctx, t)
			return nil
		}
		if does == actMore {
			return nil
		}
		var asked tea.Cmd
		if c.Accept == "Back" { // it acknowledges; it accepts nothing
			ctx.PopModal()
		} else {
			asked = accept(ctx)
		}
		if c.OnAccept != nil {
			return tea.Batch(c.OnAccept(ctx), asked)
		}
		return asked
	case actCancel:
		ctx.PopModal()
		if c.OnCancel != nil {
			return c.OnCancel(ctx)
		}
	case actUp, actDown, actPageUp, actPageDown, actFirst, actLast:
		scrollText(ctx, c.box(ctx, ctx.Size()), does)
	}
	return nil
}

// Render implements dashygotui.Modal.
func (c *Confirm[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	return c.box(ctx, size).draw(ctx.Theme(), size.Rows, ctx.ModalScroll())
}

func (c *Confirm[S]) box(ctx *dashygotui.Context[S], size dashygotui.Size) tall {
	th := ctx.Theme()
	w := width(size.Cols, 66)
	accept := c.Accept
	if accept == "" {
		accept = "Confirm"
	}
	cancel := cancelWord(ctx)
	if c.OnCancel != nil {
		cancel = "Back"
	}
	k := ctx.Keys()
	rs := confirmRules(k)
	back := rs.back(k)
	hints := []string{th.Muted.Render("Enter") + "/" + th.Muted.Render(back) + " Back"}
	if accept != "Back" {
		hints = keyRows(th, w-4, "Enter", accept, back, cancel)
	}
	t := tall{title: c.Title, w: w, text: wrapAll(th, c.Lines, w-4), rest: append([]string{""}, hints...), by: rs.upDown(th, k)}
	if c.read = c.read || accept == "Back"; c.read { // which accepts nothing
		return t
	}
	return c.ask(th, t, size.Rows, ctx.ModalScroll(), hints, back, cancel)
}
