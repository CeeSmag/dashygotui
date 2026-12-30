// Package toosmall is what a dashboard shows on a terminal below its minimum size.
package toosmall

import (
	"fmt"
	"strings"

	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Notice says the size the terminal has, the size it needs, and the key that quits, unless
// quit is empty. It is exactly rows lines of cols cells.
func Notice(th *theme.Theme, cols, rows, minCols, minRows int, quit string) []string {
	lines := []string{
		th.Amber.Render("Terminal too small"),
		th.Muted.Render(fmt.Sprintf("%dx%d, need %dx%d", cols, rows, minCols, minRows)),
	}
	if quit != "" {
		lines = append(lines, th.Muted.Render(quit+" quits"))
	}
	out := make([]string, 0, max(rows, 0))
	topRow := (rows - len(lines)) / 2
	for i := range rows {
		if j := i - topRow; j >= 0 && j < len(lines) {
			out = append(out, text.Center(lines[j], cols))
			continue
		}
		out = append(out, strings.Repeat(" ", max(cols, 0)))
	}
	return out
}
