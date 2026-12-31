package layout

import "github.com/CeeSmag/dashygotui/internal/place"

// Mode tells [Arrange] how to place a page's panels when the terminal has
// room. On narrow terminals every mode degrades to vertical stacking.
type Mode int

// The arrangement modes. Auto is the zero value.
const (
	// Auto picks the natural arrangement for the panel count: 1 full, 2 side by
	// side, 3 one on top and two below, 4 a 2x2 grid, and more in rows of two, or
	// of three from 150 columns.
	Auto Mode = iota
	// Columns places all panels side by side. More than there is room for are
	// arranged as Auto does it.
	Columns
	// Rows stacks all panels vertically.
	Rows
	// OneTopTwoBottom is three panels: one full-width above two side by side.
	OneTopTwoBottom
	// TwoTopOneBottom is three panels: two side by side above one full-width.
	TwoTopOneBottom
	// Grid2x2 is four panels in a 2x2 grid.
	Grid2x2
)

// Panel is one panel to place. The panel package does the framing; Arrange only
// decides how many cells each panel gets.
type Panel struct {
	// Want reports how many rows the panel would like at width w, borders
	// included. A nil Want means "no preference".
	Want func(w int) int
	// Draw renders the panel into exactly w x h cells.
	Draw func(w, h int) []string
}

// Arrange places panels in a cols x body area using gap cells between
// neighbours, and returns exactly body lines of exactly cols cells.
//
// No panel is cut short while one above or below it has rows that it does not
// want. Where they want more than there is, they share it.
func Arrange(panels []Panel, mode Mode, gap, cols, body int) []string {
	if len(panels) == 0 || cols <= 0 || body <= 0 {
		return nil
	}
	ps := make([]place.Panel, len(panels))
	for i, p := range panels {
		ps[i] = place.Panel{Want: p.Want, Draw: p.Draw}
	}
	return place.Fit(ps, place.Mode(mode), gap, cols, body).Draw("")
}
