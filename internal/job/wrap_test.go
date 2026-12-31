package job

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/theme"
)

// What is remembered is what wrapping everything again would give, however the output
// changes: lines come at the end and go at the start, the last one grows or starts over,
// the terminal is resized, and the work is done again.
func TestWrappedIsAsWrappedAgain(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2))
	line := func() string {
		return strings.Repeat("some words é ", r.IntN(4)) + []string{"1", "2", "http://a.b/c"}[r.IntN(3)]
	}
	var w wrapped
	th := theme.New(theme.Default(), false)
	var lines []string
	inner := 20
	for range 5000 {
		switch r.IntN(8) {
		case 0:
			lines = lines[r.IntN(len(lines)+1):]
		case 1:
			inner = 1 + r.IntN(40)
		case 2:
			if len(lines) > 0 {
				lines = append(slices.Clone(lines[:len(lines)-1]), line())
			}
		case 3: // nothing new
			th = theme.New(theme.Default(), r.IntN(2) == 0) // but maybe another terminal
		default:
			lines = append(slices.Clone(lines), line())
		}
		var want []string
		for _, l := range lines {
			want = append(want, link.Wrap(th, l, inner)...)
		}
		got := w.at(th, lines, inner)
		if !slices.Equal(got, want) {
			t.Fatalf("%d lines at %d:\n%q\nwant\n%q", len(lines), inner, got, want)
		}
		_ = append(got, "added by who asked") // is not in what the next one gets
	}
}

// A redraw costs what is new, not what is there.
func TestWrappedCostsWhatIsNew(t *testing.T) {
	var w wrapped
	th := theme.New(theme.Default(), false)
	lines := make([]string, 0, 10_000)
	for i := range 5000 {
		lines = append(lines, fmt.Sprint(i, strings.Repeat(" compile", 20)))
	}
	w.at(th, lines, 80)
	if n := testing.AllocsPerRun(10, func() { w.at(th, lines, 80) }); n > 0 {
		t.Errorf("%v allocations with nothing new, want none", n)
	}
	n := testing.AllocsPerRun(100, func() {
		lines = append(lines, fmt.Sprint(len(lines), strings.Repeat(" compile", 20)))
		w.at(th, lines, 80)
	})
	if n > 100 {
		t.Errorf("%v allocations for one new line, want a few", n)
	}
}

func BenchmarkOneNewLine(b *testing.B) {
	var w wrapped
	th := theme.New(theme.Default(), false)
	var lines []string
	for i := range 5000 {
		lines = append(lines, fmt.Sprint(i, strings.Repeat(" compile", 20)))
	}
	for i := 0; b.Loop(); i++ {
		lines = append(lines[1:], fmt.Sprint(i, strings.Repeat(" compile", 20)))
		w.at(th, lines, 80) // for the scroll offset
		w.at(th, lines, 80) // and to draw it
	}
}
