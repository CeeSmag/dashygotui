package panel

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/CeeSmag/dashygotui/chart"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Field is one labelled row of a read-only panel: a muted label, then what it
// says. [Fields] lays a list of them out. An empty Field is an empty row.
type Field struct {
	// Label names the row. The same label as the row above is not repeated, so
	// several values can stand under one name.
	Label string
	// Value is the text after the label, already styled. With Meter it defaults to
	// the percentage.
	Value string
	// More are more values, each after a separator. On a narrow panel the last
	// are left out first, whole. An empty one is left out too. Optional.
	More []string
	// Meter, when set, is a percentage from 0 to 100, drawn as a meter before Value.
	// Outside that range the meter is empty or full and the percentage says what it
	// is; one that is not a number, such as 0/0, is drawn as "-". Optional.
	Meter *float64
	// Note is muted text at the end of the row, the first thing left out on a narrow
	// panel. Optional.
	Note string
}

// The widths a [Field]'s meter may have inside its brackets, and the cells it takes
// beside that: the brackets and a space.
const (
	minFieldMeter  = 4
	maxFieldMeter  = 60
	fieldMeterEdge = 3
)

// Fields lays fields out as rows of at most w cells, one for each field.
//
// The labels share a column: as wide as the longest, [LabelWidth] at least, and half of
// w at most. The meters are equally wide and take the room that the texts beside them
// leave. On a narrow panel the last text of a row goes first, then the meters. A text is
// never cut in half, but for a Value that is too wide on its own: it ends in the theme's
// ellipsis.
func Fields(th *theme.Theme, w int, fields ...Field) []string {
	labels := LabelWidth
	texts := make([][]string, len(fields))
	var metered [][]string // those beside a meter
	for i, f := range fields {
		labels = max(labels, text.Width(oneRow(f.Label)))
		texts[i] = f.texts(th)
		if f.Meter != nil {
			metered = append(metered, texts[i])
		}
	}
	labels = min(labels, w/2)
	room := w - labels - 1
	meter := meterWidth(metered, room)
	out := make([]string, len(fields))
	for i, f := range fields {
		label := oneRow(f.Label)
		if i > 0 && f.Label == fields[i-1].Label {
			label = ""
		}
		row, left := th.Muted.Render(th.Fit(label, labels))+" ", room
		if f.Meter != nil && meter > 0 {
			row += chart.Meter(th, *f.Meter, meter) + " "
			left -= meter + fieldMeterEdge
		}
		for n, s := range texts[i] {
			if left -= text.Width(s); n > 0 && left < 0 {
				break
			}
			row += s
		}
		out[i] = th.Trunc(row, w)
	}
	return out
}

// meterWidth is how wide meters with these texts beside them are, in rows with room
// cells after the label: 0, for none, when not even the first texts leave space.
func meterWidth(texts [][]string, room int) int {
	most := 0
	for _, t := range texts {
		most = max(most, len(t))
	}
	for ; most > 0; most-- {
		beside := 0
		for _, t := range texts {
			beside = max(beside, text.Width(strings.Join(t[:min(most, len(t))], "")))
		}
		if left := room - fieldMeterEdge - beside; left >= minFieldMeter {
			return min(left, maxFieldMeter)
		}
	}
	return 0
}

// texts are what the field says after its label and meter, each with what separates it
// from the one before. The last is the first to be left out.
func (f Field) texts(th *theme.Theme) []string {
	var out []string
	add := func(sep, s string) {
		if text.Width(s) == 0 {
			return
		}
		if len(out) == 0 {
			sep = ""
		}
		out = append(out, sep+oneRow(s))
	}
	add("", cmp.Or(f.Value, f.reading()))
	for _, s := range f.More {
		add(th.Border.Render(" │ "), s)
	}
	add(" ", th.Muted.Render(oneRow(f.Note)))
	return out
}

// reading is the percentage as it is written, or "" without a Meter. Its width is the
// same for all of them up to 999.9%, so nothing moves while the number changes.
func (f Field) reading() string {
	switch {
	case f.Meter == nil:
		return ""
	case math.IsNaN(*f.Meter):
		return fmt.Sprintf("%6s", "-")
	}
	return fmt.Sprintf("%5.1f%%", *f.Meter)
}

// oneRow puts a space in place of what would break a row: a line break or a tab.
func oneRow(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s)
}
