package modal

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
)

// Confirm is a yes/no confirmation. Enter or y accepts; Esc, n, q or the
// dashboard's Back key cancels.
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
}

// HandleKey implements dashygotui.Modal.
func (c *Confirm[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	switch confirmRules(ctx.Keys()).action(msg.String()) {
	case actAccept:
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
	}
	return nil
}

// Render implements dashygotui.Modal.
func (c *Confirm[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	th := ctx.Theme()
	w := width(size.Cols, 66)
	body := wrapAll(c.Lines, w-4)
	accept := c.Accept
	if accept == "" {
		accept = "Confirm"
	}
	cancel := cancelWord(ctx)
	if c.OnCancel != nil {
		cancel = "Back"
	}
	k := ctx.Keys()
	back := confirmRules(k).back(k)
	if accept == "Back" {
		body = append(body, "", th.Muted.Render("Enter")+"/"+th.Muted.Render(back)+" Back")
	} else {
		body = append(body, "", keys(th, "Enter", accept, back, cancel))
	}
	return popup(th, c.Title, "", w, size.Rows, body)
}
