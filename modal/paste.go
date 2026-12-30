package modal

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/pasted"
)

// pasteInto puts text that was pasted into a field at the cursor. told is what the user
// cannot see for himself: that it did not fit, or was not taken as it is by a masked field.
func pasteInto(in *textinput.Model, text string) (told string) {
	masked := in.EchoMode != textinput.EchoNormal
	line, changed := pasted.Line(text, masked)
	room := max(in.CharLimit-utf8.RuneCountInString(in.Value()), 0)
	*in, _ = in.Update(tea.PasteMsg{Content: line}) // there is no blinking cursor to see to
	var out []string
	if n := utf8.RuneCountInString(line); n > room {
		out = append(out, fmt.Sprintf("Only %d of the %d pasted characters fit.", room, n))
	}
	if changed && masked {
		out = append(out, "The paste had line breaks or invisible characters in it. They are spaces now, or left out.")
	}
	return strings.Join(out, " ")
}

// typeInto gives a field a key. Its own paste key (Ctrl+V) reads the clipboard of the
// computer the program runs on. That takes a moment, so what it finds goes to the pop-up
// that asked and to no other: the user may have opened another field since.
func typeInto[S any](ctx *dashygotui.Context[S], mod dashygotui.PasteModal[S], in *textinput.Model, msg tea.KeyPressMsg) tea.Cmd {
	if !key.Matches(msg, in.KeyMap.Paste) {
		next, cmd := in.Update(msg)
		*in = next
		return cmd
	}
	found := ""
	return ctx.RunTask("modal.clipboard", "", func(context.Context) (string, error) {
		res := textinput.Paste()
		if err, failed := res.(error); failed {
			return "", fmt.Errorf("reading the clipboard: %w", err)
		}
		found = fmt.Sprint(res) // a string of a private type
		return "", nil
	}, func(ctx *dashygotui.Context[S], res dashygotui.TaskResult) tea.Cmd {
		if res.Err != nil {
			return nil // the footer shows it
		}
		return mod.HandlePaste(ctx, found)
	})
}
