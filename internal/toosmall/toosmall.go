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
	return centred(th, lines, cols, rows)
}

// Say shows words instead, that must be read there: as much of their beginning as fits.
func Say(th *theme.Theme, cols, rows int, words string) []string {
	lines := text.Wrap(words, max(cols, 1))
	lines = lines[:min(len(lines), max(rows, 0))]
	for i, line := range lines {
		lines[i] = th.Amber.Render(line)
	}
	return centred(th, lines, cols, rows)
}

// centred puts lines in the middle of a terminal of that size.
func centred(th *theme.Theme, lines []string, cols, rows int) []string {
	out := make([]string, 0, max(rows, 0))
	topRow := (rows - len(lines)) / 2
	for i := range rows {
		if j := i - topRow; j >= 0 && j < len(lines) {
			out = append(out, text.Center(th.Trunc(lines[j], cols), cols))
			continue
		}
		out = append(out, strings.Repeat(" ", max(cols, 0)))
	}
	return out
}
