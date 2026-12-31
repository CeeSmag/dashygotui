package qr

import "strings"

// border is how many light modules are drawn around the code, so that it stands out from a
// dark terminal. It is half of what the standard asks for, which thinks of all kinds of print.
// The whole of it would cost two lines more, and a screen of 24 has none to spare.
const border = 2

// The light modules are drawn in white, on black. A cell that is all light is white behind the
// block as well: a font whose blocks do not fill the cell then leaves no lines in it.
const (
	white   = "\x1b[38;2;255;255;255m"
	onBlack = "\x1b[48;2;0;0;0m"
	onWhite = "\x1b[48;2;255;255;255m"
	reset   = "\x1b[m"
)

// Size returns how many cells the code for text takes, without drawing it. It is 0, 0 when
// there is no code: text is empty or longer than 858 bytes.
//
// A cell is twice as high as wide, so it holds two modules, one above the other. In TTY mode,
// where a font may have no half blocks, a module is two cells wide and one high: four times
// the room.
func Size(text string, tty bool) (cols, rows int) {
	f, ok := pick(len(text))
	if !ok {
		return 0, 0
	}
	n := f.size() + 2*border
	if tty {
		return 2 * n, n
	}
	return n, (n + 1) / 2
}

// Lines draws the code for text in as many cells as [Size] says, or returns nil when there
// is no code. Leave it out where it does not fit: a part of a code is of no use. It takes
// about half a millisecond for an address of 100 characters, so it need not be remembered.
//
// The code is black on white in every theme, because that is what a camera looks for. Without
// colour the light modules are those that are drawn. That is right on a dark terminal; on a
// light one light and dark change places, which the standard allows but not every reader takes.
func Lines(text string, tty bool) []string {
	dark := modules(text)
	if dark == nil {
		return nil
	}
	n := len(dark) + 2*border
	isLight := func(y, x int) bool {
		y, x = y-border, x-border
		return y < 0 || x < 0 || y >= len(dark) || x >= len(dark) || !dark[y][x]
	}
	high, blocks := 2, [4]string{" ", "▀", "▄", "█"} // by which half is light: none, upper, lower, both
	if tty {
		high, blocks = 1, [4]string{"  ", "", "", "██"}
	}
	var out []string
	for y := 0; y < n; y += high {
		var row strings.Builder
		row.WriteString(white)
		last := ""
		for x := range n {
			block, behind := 0, onBlack
			if isLight(y, x) {
				block |= 1
			}
			if isLight(y+high-1, x) {
				block |= 2
			}
			if block == 3 {
				behind = onWhite
			}
			if behind != last {
				row.WriteString(behind)
				last = behind
			}
			row.WriteString(blocks[block])
		}
		out = append(out, row.String()+reset)
	}
	return out
}
