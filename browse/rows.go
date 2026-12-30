package browse

import (
	"strconv"
	"strings"

	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

const (
	itemsCol = 7
	sizeCol  = 10 // the widest is a cut-off "1023.9 GB+"
	dateCol  = 16
	dateFmt  = "2006-01-02 15:04"
)

// Rows draws the header and visible entries for a body of cols x bodyRows
// cells. The cursor is kept in view.
func (n *Navigator) Rows(th *theme.Theme, cols, bodyRows int) []string {
	if bodyRows <= 0 || cols <= 0 {
		return nil
	}
	vis := n.visible()
	n.clampCursor()
	showItems, showSize, showDate := columns(cols)
	header := formatHeader(th, cols, showItems, showSize, showDate)
	listRows := bodyRows - 1
	if listRows < 1 {
		return []string{header}
	}
	n.listRows = listRows
	start := n.firstRow(listRows)
	out := make([]string, 0, bodyRows)
	out = append(out, header)
	for i := start; i < min(start+listRows, len(vis)); i++ {
		out = append(out, formatRow(th, n.entries[vis[i]], i == n.cursor, cols, showItems, showSize, showDate))
	}
	for len(out) < bodyRows {
		out = append(out, th.Fit("", cols))
	}
	return out
}

// firstRow is the first visible entry on screen in a list of rows rows, which
// keeps the cursor in the middle where it can.
func (n *Navigator) firstRow(rows int) int {
	return max(min(n.cursor-rows/2, len(n.visible())-rows), 0)
}

func columns(cols int) (items, size, date bool) {
	need := 2 + 8
	date = cols >= need+1+dateCol
	if date {
		need += 1 + dateCol
	}
	items = cols >= need+1+itemsCol
	if items {
		need += 1 + itemsCol
	}
	size = cols >= need+1+sizeCol
	return items, size, date
}

func formatHeader(th *theme.Theme, cols int, showItems, showSize, showDate bool) string {
	nameW := nameWidth(cols, showItems, showSize, showDate)
	line := "  " + padRight("NAME", nameW)
	if showItems {
		line += " " + padLeft("ITEMS", itemsCol)
	}
	if showSize {
		line += " " + padLeft("SIZE", sizeCol)
	}
	if showDate {
		line += " " + padRight("MODIFIED", dateCol)
	}
	return th.Muted.Render(th.Fit(line, cols))
}

func formatRow(th *theme.Theme, e Entry, selected bool, cols int, showItems, showSize, showDate bool) string {
	nameW := nameWidth(cols, showItems, showSize, showDate)
	ptr := "  "
	if selected {
		ptr = th.Key.Render(th.G.Pointer) + " "
	}
	namePart := padRight(th.Trunc(e.Name+"/", nameW), nameW)
	if selected {
		namePart = th.White.Render(namePart)
	}
	line := ptr + namePart
	if showItems {
		line += " " + padLeft(countText(e, strconv.FormatInt(e.Files, 10)), itemsCol)
	}
	if showSize {
		line += " " + padLeft(countText(e, text.Bytes(e.Bytes)), sizeCol)
	}
	if showDate {
		d := "-"
		if !e.ModTime.IsZero() {
			d = e.ModTime.Format(dateFmt)
		}
		line += " " + padRight(d, dateCol)
	}
	return th.Fit(line, cols)
}

func nameWidth(cols int, showItems, showSize, showDate bool) int {
	w := cols - 2
	if showItems {
		w -= 1 + itemsCol
	}
	if showSize {
		w -= 1 + sizeCol
	}
	if showDate {
		w -= 1 + dateCol
	}
	return max(w, 1)
}

// countText is value, one of e's two counts, as its column shows it: "..." until
// it is known, "-" when it cannot be, and "10000+" when counting was cut off.
func countText(e Entry, value string) string {
	switch {
	case e.pending:
		return "..."
	case e.Files < 0:
		return "-"
	case e.more:
		return value + "+"
	}
	return value
}

func padRight(s string, w int) string {
	return text.Pad(text.TruncWith(s, w, ""), w)
}

func padLeft(s string, w int) string {
	s = text.TruncWith(s, w, "")
	if gap := w - text.Width(s); gap > 0 {
		return strings.Repeat(" ", gap) + s
	}
	return s
}
