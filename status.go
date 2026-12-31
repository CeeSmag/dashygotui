package dashygotui

import (
	"math"

	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Status is how what a row is about stands: a tone, and a few words such as
// "Running" or "Not set". ToneGood needs nothing more, ToneDanger is still to be
// done or has failed, ToneWarn is done but something is off, and ToneMuted is
// deliberately not used, which is fine. ToneDefault and ToneInfo with a text are just a
// value, such as the name of a branch.
//
// The zero value is not known yet, and draws nothing.
//
// Unlike a badge it can be read as well as drawn: a list of steps goes by it. The text can name
// another row, as {row:restart}: see [Context.RowRef].
type Status struct {
	Tone Tone
	Text string
}

// StatusBadge draws st as a badge, marked and coloured by its tone: "[✓ text]" for
// ToneGood, "[! text]" for ToneWarn, "[✗ text]" for ToneDanger and "[- text]" for
// ToneMuted, or the mark alone without a text. The other tones have no mark, and the
// zero Status draws nothing. An [Option] with a Status is drawn like this already; this
// is for the badge of a page, a panel or a widget.
func (c *Context[S]) StatusBadge(st Status) string {
	return c.m.standing(st).badge(c.m.th, math.MaxInt)
}

// standing is st with the rows it names.
func (m *model[S]) standing(st Status) Status {
	st.Text = m.named(st.Text)
	return st
}

// badge draws st in at most room cells: its text is cut short to fit, then left out. It
// is "" when there is nothing to draw, or no room for it.
func (st Status) badge(th *theme.Theme, room int) string {
	mark, style := st.Tone.mark(th)
	sep, words := "", harmless.Line(st.Text)
	if mark != "" && words != "" {
		sep = " "
	}
	left := room - 2 - text.Width(mark+sep)
	if left < min(text.Width(words), 2) { // an ellipsis alone says nothing
		sep, words = "", ""
	}
	s := "[" + mark + sep + th.Trunc(words, left) + "]"
	if s == "[]" || text.Width(s) > room {
		return ""
	}
	return style.Render(s)
}

// mark is the symbol a status of tone t begins with, if it has one, and its colour.
func (t Tone) mark(th *theme.Theme) (string, lipgloss.Style) {
	switch t {
	case ToneGood:
		return th.G.Check, th.Green
	case ToneWarn:
		return "!", th.Amber
	case ToneDanger:
		return th.G.Cross, th.Red
	case ToneMuted:
		return "-", th.Muted
	case ToneInfo:
		return "", th.Cyan
	}
	return "", th.White
}
