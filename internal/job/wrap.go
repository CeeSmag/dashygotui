package job

import (
	"slices"

	"github.com/CeeSmag/dashygotui/text"
)

// wrapped is the output of a job as lines of one width. It remembers how each line was
// wrapped, because the output is drawn ten times a second while it grows, is asked for
// twice each time, and may be thousands of lines long.
type wrapped struct {
	inner int
	seen  []string            // the output when last asked
	rows  []string            // and what that was wrapped to
	known map[string][]string // the longer lines of it, and what each was wrapped to
}

// at is lines wrapped to inner cells. The caller may append to it.
func (w *wrapped) at(lines []string, inner int) []string {
	if inner != w.inner {
		*w = wrapped{inner: inner}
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
		if len(l) <= inner { // no text is wider than its bytes
			w.rows = append(w.rows, l)
			continue
		}
		rows, ok := was[l]
		if !ok {
			rows = text.Wrap(l, inner)
		}
		w.known[l] = rows
		w.rows = append(w.rows, rows...)
	}
	return slices.Clip(w.rows)
}
