// Package place decides where the panels of a page go: which of them stand side by side, how
// high each is and, when there is less room than they need, which of them are on screen.
//
// A panel goes by its place in the list of all panels of its page, from 0, whatever is in it.
// Everything that says where something is counts so: the cursor, the keys that move it, and
// the line that names what is not on screen.
//
// When all panels are given what they need, the page is one screen, as [Fit] makes it. When
// they are not, [Scroll] puts a part of them on screen, whole rows of panels at a time, and
// leaves the last line of the page to say what is above and below.
package place

import (
	"slices"

	"github.com/CeeSmag/dashygotui/panel"
)

// Mode is how a page wants its panels arranged. It is layout.Mode, which says what each
// means, in the same order.
type Mode int

// The modes.
const (
	Auto Mode = iota
	Columns
	Rows
	OneTopTwoBottom
	TwoTopOneBottom
	Grid2x2
)

// The widths of a page from which its panels stand side by side.
const (
	TightCols = 80  // two of them, or three
	WideCols  = 100 // four or more, where the page wants columns
	ThreeCols = 150 // three in each row, of five panels or more
)

const (
	sideRows  = 8  // the height from which up to four stand side by side
	leastCols = 16 // the least width of each of many columns: the borders, a number and a word
	leastRows = 3  // the least height a panel is drawn in: its borders and one line
)

// Panel is one panel to place.
type Panel struct {
	// Want reports how many rows the panel would like at width w, borders included. A nil
	// Want, or 0, means "no preference".
	Want func(w int) int
	// Need is the least height the panel is of use at. A page that has less for it scrolls.
	// It is never more than the panel wants, nor less than 3, the borders and one line.
	Need int
	// Wide is the least width at which the panel stands beside another, unless the page
	// wants columns. In less it has a row of its own.
	Wide int
	// Draw renders the panel into exactly w x h cells.
	Draw func(w, h int) []string
}

// Page is where the panels of a page are.
type Page struct {
	// Top is the first row of panels on screen. It is 0 unless the page scrolls.
	Top int
	// Scrolls reports whether some panels are not on screen.
	Scrolls bool

	panels          []Panel
	rows            []row
	end             int  // the row after the last on screen
	cut             bool // that last one is less high than it should be
	gap, cols, body int
}

// row is some panels side by side.
type row struct {
	first  int // the first panel
	widths []int
	want   int // the height that suits all of them, or 0 when none has a preference
	need   int
	height int // 0 when it is not on screen
}

// Fit places all panels in cols x body cells, with gap cells between neighbours. No panel is
// cut short while one above or below it has rows that it does not want. Where they want more
// than there is, they share it.
func Fit(panels []Panel, mode Mode, gap, cols, body int) Page {
	p := arrange(panels, mode, gap, cols, body)
	p.share()
	return p
}

// Scroll is [Fit] as long as every panel gets what it needs. If not, the rows of panels from
// top on are on screen. That is moved when it would leave out the panel with the focus, or
// leave room at the end that the rows above could use. Without a focus, focus is -1.
func Scroll(panels []Panel, mode Mode, gap, cols, body, top, focus int) Page {
	p := arrange(panels, mode, gap, cols, body)
	need := 0
	for _, r := range p.rows {
		need += r.need
	}
	if need <= body || len(p.rows) < 2 || body <= leastRows {
		p.share()
		return p
	}
	p.Scrolls = true
	p.Top = min(max(top, 0), p.last())
	p.end, p.cut = p.from(p.Top)
	if at := p.rowOf(focus); at >= 0 && (at < p.Top || at >= p.end) {
		p.Top = p.whole(min(at, p.Top), at)
		p.end, p.cut = p.from(p.Top)
	}
	room := body - 1
	for i := p.Top; i < p.end; i++ {
		h := min(p.high(i), room)
		p.rows[i].height = h
		room -= h
	}
	p.rows[p.end-1].height += room
	return p
}

// arrange divides the panels into rows and asks each how high it would be.
func arrange(panels []Panel, mode Mode, gap, cols, body int) Page {
	p := Page{panels: panels, gap: max(gap, 0), cols: cols, body: body}
	first := 0
	for _, n := range p.divide(mode) {
		r := row{first: first, widths: split(cols, p.gap, n), need: leastRows}
		for i, w := range r.widths {
			it, want := panels[first+i], 0
			if it.Want != nil {
				want = it.Want(w)
			}
			need := it.Need
			if want > 0 {
				need = min(need, want)
			}
			r.want, r.need = max(r.want, want), max(r.need, need)
		}
		p.rows = append(p.rows, r)
		first += n
	}
	p.end = len(p.rows)
	return p
}

// divide says how many panels stand side by side in each row, top to bottom.
func (p *Page) divide(mode Mode) []int {
	n := len(p.panels)
	tight, wide := p.cols >= TightCols && p.body >= sideRows, p.cols >= WideCols && p.body >= sideRows
	var out []int
	switch {
	case mode == Rows || n < 2:
	case mode == Columns && n < 4 && tight, mode == Columns && n > 3 && wide && split(p.cols, p.gap, n)[n-1] >= leastCols:
		return []int{n}
	case n > 4 && p.cols >= ThreeCols:
		return p.flow(3)
	case n > 4 && p.cols >= TightCols:
		return p.flow(2)
	case !tight:
	case n == 2:
		out = []int{2}
	case n == 3 && mode == TwoTopOneBottom:
		out = []int{2, 1}
	case n == 3 && mode != Grid2x2:
		out = []int{1, 2}
	case n == 4 && mode != Columns:
		out = []int{2, 2}
	}
	switch {
	case out == nil:
		return slices.Repeat([]int{1}, n)
	case p.crowded(out):
		return p.flow(2)
	}
	return out
}

// crowded reports whether a panel has a neighbour and is not wide enough for one.
func (p *Page) crowded(rows []int) bool {
	i := 0
	for _, n := range rows {
		for _, w := range split(p.cols, p.gap, n) {
			if n > 1 && w < p.panels[i].Wide {
				return true
			}
			i++
		}
	}
	return false
}

// flow fills rows with up to beside panels each. One that is not wide enough there has a row
// of its own.
func (p *Page) flow(beside int) []int {
	w := split(p.cols, p.gap, beside)[beside-1]
	var out []int
	open := false // the last row takes another
	for _, it := range p.panels {
		alone := it.Wide > w
		if !open || alone {
			out = append(out, 0)
		}
		out[len(out)-1]++
		open = !alone && out[len(out)-1] < beside
	}
	return out
}

// share divides the height between the rows, all of them on screen. Each gets what it wants,
// if that is no more than its share, and what it needs at least; what it leaves is for those
// that want more. What nobody wants is the last one's, but of two rows of neighbours each gets
// as near half as suits both.
func (p *Page) share() {
	if len(p.rows) < 2 {
		for i := range p.rows {
			p.rows[i].height = p.body
		}
		return
	}
	level := 0
	for level < p.body && p.sum(level+1) <= p.body {
		level++
	}
	left := p.body - p.sum(level)
	for i := len(p.rows) - 1; i >= 0; i-- {
		r := &p.rows[i]
		r.height = r.at(level)
		if left > 0 && r.at(level+1) > r.height { // less than a line for each of these is left
			r.height++
			left--
		}
	}
	p.rows[len(p.rows)-1].height += max(left, 0)
	if a, b := &p.rows[0], &p.rows[1]; len(p.rows) == 2 && len(a.widths) > 1 && len(b.widths) > 1 {
		top := max(p.body/2, min(a.want, a.height))
		top = min(top, p.body-min(b.want, b.height))
		a.height, b.height = top, p.body-top
	}
}

// at is the height of a row when none gets more than level but what it needs.
func (r row) at(level int) int {
	if r.want > 0 {
		level = min(level, r.want)
	}
	return max(level, r.need)
}

// sum is the height of all rows at level.
func (p *Page) sum(level int) int {
	n := 0
	for _, r := range p.rows {
		n += r.at(level)
	}
	return n
}

// high is how high a row is on a page that scrolls: what it wants, or all there is beside the
// line that says what is not on screen.
func (p *Page) high(i int) int {
	return min(max(p.rows[i].want, p.rows[i].need), p.body-1)
}

// from is what is on screen when it begins with the row top: the rows before end. The last of
// them may be cut short to what is left, if that is what it needs.
func (p *Page) from(top int) (end int, cut bool) {
	room := p.body - 1
	for i := top; i < len(p.rows); i++ {
		if h := p.high(i); h <= room {
			room -= h
			continue
		}
		if p.rows[i].need <= room {
			return i + 1, true
		}
		return i, false
	}
	return len(p.rows), false
}

// whole is the first row, from top on, that has the row at on screen and not cut short when the
// screen begins with it.
func (p *Page) whole(top, at int) int {
	for ; top < at; top++ {
		if end, cut := p.from(top); at < end-1 || at == end-1 && !cut {
			break
		}
	}
	return top
}

// last is where the last part of the page begins: from there on every row is whole.
func (p *Page) last() int {
	at := len(p.rows) - 1
	for room := p.body - 1 - p.high(at); at > 0 && p.high(at-1) <= room; at-- {
		room -= p.high(at - 1)
	}
	return at
}

// rowOf is the row panel i is in, or -1.
func (p *Page) rowOf(i int) int {
	return slices.IndexFunc(p.rows, func(r row) bool { return i >= r.first && i < r.first+len(r.widths) })
}

// Bring is the Top that has panel i on screen and as high as it can be, moving the page as
// little as that takes.
func (p Page) Bring(i int) int {
	at := p.rowOf(i)
	if !p.Scrolls || at < 0 {
		return p.Top
	}
	return p.whole(min(at, p.Top), at)
}

// Next is the Top that goes on after what is on screen, beginning with the row that is cut
// short there, if one is. At the end it is Top itself.
func (p Page) Next() int {
	next := p.end
	if p.cut {
		next--
	}
	return p.till(next)
}

// Prev is the Top that ends with what is above the screen. At the start it is Top itself.
func (p Page) Prev() int {
	if p.Top == 0 {
		return 0
	}
	return p.whole(0, p.Top-1)
}

// Last is the Top of the end of the page.
func (p Page) Last() int { return p.till(len(p.rows)) }

func (p Page) till(top int) int {
	if !p.Scrolls {
		return p.Top
	}
	return min(top, p.last())
}

// Shown is which panels are on screen: those from first on, before end.
func (p Page) Shown() (first, end int) {
	if len(p.rows) == 0 {
		return 0, 0
	}
	last := p.rows[p.end-1]
	return p.rows[p.Top].first, last.first + len(last.widths)
}

// Size is how large panel i is, or 0 and 0 when it is not on screen.
func (p Page) Size(i int) (w, h int) {
	at := p.rowOf(i)
	if at < 0 || p.rows[at].height == 0 {
		return 0, 0
	}
	return p.rows[at].widths[i-p.rows[at].first], p.rows[at].height
}

// Draw draws what is on screen. A page that scrolls ends with line, which says what is not.
func (p Page) Draw(line string) []string {
	var out []string
	for _, r := range p.rows[p.Top:p.end] {
		blocks := make([][]string, len(r.widths))
		for i, w := range r.widths {
			blocks[i] = p.panels[r.first+i].Draw(w, r.height)
		}
		out = append(out, panel.HJoin(p.gap, blocks...)...)
	}
	if p.Scrolls {
		out = append(out, line)
	}
	return panel.Frame(out, p.cols, p.body)
}

// split divides cols into n widths with gap between them. What is left over goes to the
// leftmost panels, one cell each, or of two to the right one.
func split(cols, gap, n int) []int {
	avail := max(cols-gap*(n-1), 0)
	if n == 2 {
		return []int{avail / 2, avail - avail/2}
	}
	base, rem := avail/n, avail%n
	out := make([]int, n)
	for i := range out {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}
	return out
}
