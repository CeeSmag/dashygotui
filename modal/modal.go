// Package modal provides ready-made pop-ups for dashygotui dashboards: a text
// editor, a yes/no confirmation, a type-the-word confirmation, a scrollable
// notice, a choice list and a slider.
//
// Each type is a plain struct literal that implements dashygotui.Modal; open
// one from an option or shortcut with its Modal, or from a callback with
// Context.OpenModal:
//
//	ctx.OpenModal(&modal.Confirm[State]{
//		Title:    "Delete everything?",
//		Lines:    []string{"This cannot be undone."},
//		Accept:   "Delete",
//		OnAccept: func(ctx *dashygotui.Context[State]) tea.Cmd { ... },
//	})
//
// Esc leaves a pop-up for the one it was opened over, if any, and accepting it
// closes them all. One with nothing of its own to do when it is accepted, such as a
// Confirm with no OnAccept, can be a question: the Ask of an option, say.
//
// All state lives in the modal value, so every modal is safe to create anew
// each time it is opened. They draw with the dashboard's active theme and are
// clipped to any terminal size.
package modal

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// width picks a pop-up width of up to want cells that fits inside cols with a
// margin. A terminal too narrow for a sensible box gets the full width.
func width(cols, want int) int {
	w := min(want, cols-4)
	if w < 30 {
		return cols
	}
	return w
}

// popup frames body into a panel just tall enough to hold it, clipped to rows.
func popup(th *theme.Theme, title, badge string, w, rows int, body []string) []string {
	box := panel.Panel(th, title, badge, "", w, len(body)+2, body)
	return panel.ClipHeight(box, rows)
}

// wrapAll wraps every line to inner cells, keeping blank lines.
func wrapAll(lines []string, inner int) []string {
	var out []string
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		out = append(out, text.Wrap(line, inner)...)
	}
	return out
}

// accept ends a pop-up that has nothing of its own to do next. As a question it
// closes alone, and what it was asked for goes on; otherwise everything closes.
func accept[S any](ctx *dashygotui.Context[S]) tea.Cmd {
	cmd, asked := ctx.Accept()
	if !asked {
		ctx.CloseModal()
	}
	return cmd
}

// cancelWord words the Esc hint: "Back" when it returns to the pop-up this one was
// opened over.
func cancelWord[S any](ctx *dashygotui.Context[S]) string {
	if ctx.ModalDepth() > 1 {
		return "Back"
	}
	return "Cancel"
}

// keys renders a footer line such as "Enter Save    Esc Cancel".
func keys(th *theme.Theme, pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, th.Muted.Render(pairs[i])+" "+pairs[i+1])
	}
	return strings.Join(parts, "    ")
}
