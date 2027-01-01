// Package scroll is what everything has in common that may hold more than there is room for:
// which of its rows are on screen, where the movement keys lead, and the marks that say
// there is more: a bar in the right-hand border and "rows 7-14 of 20" in the bottom one.
//
// A list with a cursor is drawn and moved in with
//
//	pos := scroll.Around(cursor, len(rows), room)
//	cursor = pos.Cursor(key, cursor)
//
// and a text without one, which is scrolled by so many rows, with
//
//	pos := scroll.From(scrolled, len(rows), room)
//	scrolled = pos.Scroll(key)
//
// Either way rows[pos.At:pos.At+pos.Shown] is on screen, and a [Box] with that Pos draws the
// marks.
package scroll

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Pos is which rows are on screen: Shown of Total, after the first At.
type Pos struct{ At, Shown, Total int }

// Around is the part of a list that is shown where there is room for so many rows of it. The
// cursor is in the middle, except near the ends, so that a row that comes in above does not
// move what the user looks at.
func Around(cursor, total, room int) Pos { return From(cursor-room/2, total, room) }

// From is the part of a text that is shown when it is scrolled down by at rows, or by as many
// as there are to scroll.
func From(at, total, room int) Pos {
	shown := min(max(room, 0), total)
	return Pos{At: min(max(at, 0), total-shown), Shown: shown, Total: total}
}

// More reports whether there are rows beside those on screen.
func (p Pos) More() bool { return 0 < p.Shown && p.Shown < p.Total }

// Key is a movement key, whatever it is bound to.
type Key int

// The movement keys. None is any other key, and moves nothing.
const (
	None Key = iota
	Up
	Down
	PageUp
	PageDown
	Home
	End
)

// Cursor is where k takes the cursor of a list that is shown so. It stops at the ends.
func (p Pos) Cursor(k Key, cursor int) int { return p.move(k, cursor, p.Total-1) }

// Scroll is by how many rows a text that is shown so is scrolled down after k.
func (p Pos) Scroll(k Key) int { return p.move(k, p.At, p.Total-p.Shown) }

// move is where k leads from at. A page leaves one row of the last one on screen, so that the
// user sees that none is missed.
func (p Pos) move(k Key, at, last int) int {
	page := max(p.Shown-1, 1)
	switch k {
	case Up:
		at--
	case Down:
		at++
	case PageUp:
		at -= page
	case PageDown:
		at += page
	case Home:
		at = 0
	case End:
		at = last
	}
	return max(min(at, last), 0)
}

// Shown is how a pop-up of the library's that the dashboard scrolls, a
// [dashygotui.ScrollableModal], says how many of its rows are on screen, and so how far a page
// is. It is the [dashygotui.Local] of this type with an empty key, set by its ScrollMax.
type Shown struct{ Rows int }

// Box is a panel with something in it that may be longer than there is room for.
type Box struct {
	Title, Badge string
	Body         []string // the rows between the borders: of what is longer only those on screen
	Pos          Pos      // which those are
	Unit         string   // what Pos counts. The default is "rows"
	Top, Rows    int      // where the bar is: beside Rows rows of Body, after the first Top. The default is all after Top

	// What the bottom border says before the position: a Note, which is cut short when there is
	// no room for both, or Notes, the same in ever fewer words, such as the keys that work. The
	// first of these that fits beside the position is taken. When none does it is the first that
	// fits alone: what can be pressed comes first, and the bar still says that there is more.
	Note  string
	Notes []string
}

// Keys are the Notes that name what can be pressed in a box: hints, with moves, the keys that scroll,
// before the last of them, which leads out. The next does without moves, which is "" when there is
// nothing to scroll. Where the others do not all fit in budget cells, the last has them without some of
// their words, from the end on, and of the key called keep only when nothing else helps: a key nobody
// can see might as well not be there.
func Keys(th *theme.Theme, hints []panel.Hint, moves, keep string, budget int) (notes []string) {
	whole := func(hints []panel.Hint) string { return panel.FitHints(th, hints, math.MaxInt) }
	if moves != "" {
		at := max(len(hints)-1, 1)
		notes = append(notes, whole(slices.Insert(slices.Clone(hints), at, panel.Hint{Key: moves, Label: "Scroll", Style: th.Key})))
	}
	notes = append(notes, whole(hints))
	hints = slices.Clone(hints)
	for _, kept := range []bool{false, true} {
		for i := len(hints) - 1; i >= 0 && text.Width(whole(hints)) > budget; i-- {
			if (hints[i].Key == keep) == kept {
				hints[i].Label = ""
			}
		}
	}
	return append(notes, panel.FitHints(th, hints, budget))
}

// Draw draws the box, w cells wide and h rows high. When all rows are on screen it is
// [panel.Panel], without a mark.
func (b Box) Draw(th *theme.Theme, w, h int) []string {
	note, tag := b.under(th, w)
	box := panel.Panel(th, b.Title, b.Badge, note, w, h, b.Body)
	if !b.Pos.More() || h < 3 || w < 4 {
		return box
	}
	if tag != "" {
		box[h-1] = text.Slice(box[h-1], 0, w-text.Width(tag)-6) +
			th.Border.Render("┘ ") + th.Muted.Render(tag) + th.Border.Render(" └─"+th.G.CornerBR)
	}
	from := min(1+b.Top, h-1)
	to := h - 1
	if b.Rows > 0 {
		to = min(from+b.Rows, to)
	}
	Bar(th, box[from:to], b.Pos)
	return box
}

// under is what the bottom border says in w cells, and the position after it.
func (b Box) under(th *theme.Theme, w int) (note, tag string) {
	const (
		alone  = 10 // what the border itself needs beside a note, as in package panel
		beside = 13 // the same for a note and a tag
		bare   = 8  // and for a tag without a note
		worth  = 6  // a note in fewer cells says nothing
	)
	var tags []string
	if b.Pos.More() {
		short := fmt.Sprintf("%d-%d of %d", b.Pos.At+1, b.Pos.At+b.Pos.Shown, b.Pos.Total)
		unit := b.Unit
		if unit == "" {
			unit = "rows"
		}
		tags = []string{unit + " " + short, short}
	}
	notes := b.Notes
	if len(notes) == 0 {
		notes = []string{b.Note}
	}
	for _, note := range notes {
		for _, tag := range tags {
			need := bare
			if note != "" {
				need = beside + text.Width(note)
			}
			if need+text.Width(tag) <= w {
				return note, tag
			}
		}
	}
	if len(b.Notes) > 0 || len(tags) == 0 {
		for _, note := range notes {
			if text.Width(note)+alone <= w {
				return note, ""
			}
		}
		return notes[len(notes)-1], ""
	}
	tag = tags[len(tags)-1]
	switch room := w - beside - text.Width(tag); {
	case room >= worth:
		return th.Trunc(b.Note, room), tag
	case text.Width(tag)+bare <= w:
		return "", tag
	}
	return b.Note, ""
}

// Bar draws a scroll bar for p over the last cell of lines, which is a border: a block where
// the rows on screen are among all of them.
func Bar(th *theme.Theme, lines []string, p Pos) {
	if len(lines) == 0 || !p.More() {
		return
	}
	edge, block := th.Border.Render("│"), th.Key.Render(th.G.MeterFill)
	top, size := p.thumb(len(lines))
	for i := top; i < top+size; i++ {
		line, ok := strings.CutSuffix(lines[i], edge)
		if !ok { // a rule across the panel
			line = text.Slice(lines[i], 0, text.Width(lines[i])-1)
		}
		lines[i] = line + block
	}
}

// thumb is where the block of a bar of so many rows begins, and how long it is. It touches an
// end of the bar only when there is nothing more there, if the bar is long enough to say so.
func (p Pos) thumb(rows int) (top, size int) {
	over := p.Total - p.Shown
	size = min(max(rows*p.Shown/p.Total, 1), rows)
	top = p.At * (rows - size) / over
	if last := rows - size; last > 1 {
		if p.At > 0 {
			top = max(top, 1)
		}
		if p.At < over {
			top = min(top, last-1)
		}
	}
	return top, size
}
