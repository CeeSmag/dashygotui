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
// clipped to any terminal size. The text of a [Confirm], a [Typed], an [Edit], a [Slider] or
// a [Notice] that is longer than the terminal is high scrolls, and so does the list of a
// [Choice]: the right-hand border is a scroll bar then, and the bottom one says "rows 7-14 of
// 20". A web address in these texts can be clicked on where the terminal can do that.
package modal

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/internal/views"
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

// tall is a pop-up whose text may be longer than the terminal is high. The text scrolls;
// the rows below it, such as a field, an error and the keys, are always on screen.
type tall struct {
	title      string
	w          int
	text, rest []string
	by         string // the keys that scroll, for the border
}

// fit is which lines of the text are shown on a terminal of so many rows, scrolled so far, and
// the rows below it. Where that would be less than four lines, blank rows make room.
func (t tall) fit(rows, scrolled int) (pos scroll.Pos, rest []string) {
	rest = squeeze(t.rest, rows-2-min(len(t.text), 4))
	return scroll.From(scrolled, len(t.text), max(rows-2-len(rest), 1)), rest
}

// draw frames the pop-up for a terminal of so many rows, with its text scrolled so far.
func (t tall) draw(th *theme.Theme, rows, scrolled int) []string {
	pos, rest := t.fit(rows, scrolled)
	body := append(slices.Clone(t.text[pos.At:pos.At+pos.Shown]), rest...)
	box := scroll.Box{Title: t.title, Body: body, Pos: pos, Unit: "lines", Rows: pos.Shown}
	if pos.More() {
		box.Notes = []string{t.by + " scroll", t.by, ""}
	}
	return panel.ClipHeight(box.Draw(th, t.w, len(body)+2), rows)
}

// scrollText moves in the text of the open pop-up, which is t. More of it may fit than when it
// was scrolled last.
func scrollText[S any](ctx *dashygotui.Context[S], t tall, does action) {
	pos, _ := t.fit(ctx.Size().Rows, ctx.ModalScroll())
	ctx.SetModalScroll(pos.Scroll(does.moves()))
}

// question is what a [Confirm] and a [Typed] have in common: neither is accepted before the end of
// its text has been on screen.
type question struct{ read bool }

// ask is t for a question on a terminal of so many rows. Until its end has been on screen, once,
// Enter goes on in the text, and hints, the last rows of t, say that.
func (q *question) ask(th *theme.Theme, t tall, rows, scrolled int, hints []string, back, cancel string) tall {
	pos, _ := t.fit(rows, scrolled)
	if q.read = q.read || pos.At+pos.Shown == pos.Total; !q.read { // in as many rows, so that the end stays where it is
		more, _ := keyRow(th, t.w-4, "Enter", "More", back, cancel)
		if len(hints) > 1 {
			more = keys(th, "Enter", "More")
		}
		t.rest = slices.Clone(t.rest)
		t.rest[len(t.rest)-len(hints)] = more
	}
	return t
}

// more goes on a page in the text of the open pop-up, which is t. The key that has led to the end
// accepts nothing for a moment, as if the pop-up had just opened: it may be held down.
func more[S any](ctx *dashygotui.Context[S], t tall) {
	scrollText(ctx, t, actPageDown)
	if pos, _ := t.fit(ctx.Size().Rows, ctx.ModalScroll()); pos.At+pos.Shown == pos.Total {
		dashygotui.Local[views.Where](ctx, "").Again()
	}
}

// squeeze is rows without some of the blank ones, the last first, where there is only room for
// so many.
func squeeze(rows []string, room int) []string {
	rows = slices.Clone(rows)
	for i := len(rows) - 1; i >= 0 && len(rows) > room; i-- {
		if rows[i] == "" {
			rows = slices.Delete(rows, i, i+1)
		}
	}
	return rows
}

// cut is lines in most rows of inner cells: the last of them ends in the theme's ellipsis when
// there are more.
func cut(th *theme.Theme, lines []string, most, inner int) []string {
	if len(lines) <= most {
		return lines
	}
	if most <= 0 {
		return nil
	}
	return append(slices.Clone(lines[:most-1]), th.Trunc(strings.Join(lines[most-1:], " "), inner))
}

// wrapAll wraps every line to inner cells, keeping blank lines. Web addresses can be clicked on.
func wrapAll(th *theme.Theme, lines []string, inner int) []string {
	var out []string
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		out = append(out, link.Wrap(th, line, inner)...)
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

// keyRows names keys in one row or, where the last key would be cut off, in a row for each: one
// that nobody can see might as well not be there.
func keyRows(th *theme.Theme, inner int, pairs ...string) []string {
	row, whole := keyRow(th, inner, pairs...)
	if label := pairs[len(pairs)-1]; whole || text.Width(row)-text.Width(label)-1 < inner {
		return []string{row}
	}
	var rows []string
	for pair := range slices.Chunk(pairs, 2) {
		rows = append(rows, keys(th, pair...))
	}
	return rows
}

// keyRow is [keys] in one row, closer together where they do not fit otherwise. whole reports
// whether they do then.
func keyRow(th *theme.Theme, inner int, pairs ...string) (row string, whole bool) {
	if row = keys(th, pairs...); text.Width(row) > inner {
		row = strings.Join(named(th, pairs), "  ")
	}
	return row, text.Width(row) <= inner
}

// keys renders a footer line such as "Enter Save    Esc Cancel".
func keys(th *theme.Theme, pairs ...string) string { return strings.Join(named(th, pairs), "    ") }

// named is each key of pairs with what it does.
func named(th *theme.Theme, pairs []string) []string {
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, th.Muted.Render(pairs[i])+" "+pairs[i+1])
	}
	return out
}
