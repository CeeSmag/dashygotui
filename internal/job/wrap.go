package job

import (
	"slices"
	"strings"

	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// wrapped is the output of a job as lines of one width. It remembers how each line was
// wrapped, because the output is drawn ten times a second while it grows, is asked for
// twice each time, and may be thousands of lines long.
type wrapped struct {
	inner int
	tty   bool                // there was nothing to click on
	seen  []string            // the output when last asked
	rows  []string            // and what that was wrapped to
	known map[string][]string // the lines of it that are longer or have an address, and what each was wrapped to
}

// at is lines wrapped to inner cells, with web addresses to click on. The caller may append to it.
func (w *wrapped) at(th *theme.Theme, lines []string, inner int) []string {
	if inner != w.inner || th.ASCII != w.tty {
		*w = wrapped{inner: inner, tty: th.ASCII}
	}
	if slices.Equal(lines, w.seen) { // cheap: they are the same strings, not only equal ones
		return slices.Clip(w.rows)
	}
	was := w.known
	if was == nil || len(was) > 2*len(lines) { // what has gone from the output goes from here too
		w.known = map[string][]string{}
	}
	w.seen, w.rows = lines, make([]string, 0, len(w.rows)+16)
	for _, l := range lines {
		address := strings.Contains(l, "://")
		if len(l) <= inner && !address { // no text is wider than its bytes
			w.rows = append(w.rows, l)
			continue
		}
		rows, ok := was[l]
		switch {
		case ok:
		case address:
			rows = link.Wrap(th, l, inner)
		default: // the same, in fewer steps
			rows = text.Wrap(l, inner)
		}
		w.known[l] = rows
		w.rows = append(w.rows, rows...)
	}
	return slices.Clip(w.rows)
}
