package work

import (
	"fmt"
	"time"

	"github.com/CeeSmag/dashygotui/chart"
	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// This file is how work that is under way looks, in the pop-up of a job and in one that saves. What
// moves goes by took, the time the work has taken, so that it is where it belongs in every frame.

// Step is the name of the step that is under way, or "" when the work has named none.
func Step(out *logs.Output) string {
	if names, at := out.Steps(); at >= 0 {
		return names[at]
	}
	return ""
}

// Doing says in w cells what is being done, after a spinner.
func Doing(th *theme.Theme, words string, took time.Duration, w int) string {
	spin := text.Fit(th.Spinner(int(took/(100*time.Millisecond))), 1)
	return th.Trunc(th.Cyan.Render(spin)+" "+th.White.Render(harmless.Line(words)), w)
}

// Bar is how far the work is, in w cells: a bar that fills, with the percentage behind it, or one in
// which a piece moves while nobody knows.
func Bar(th *theme.Theme, out *logs.Output, took time.Duration, w int) string {
	const most, percent = 41, 5 // it is as wide without the percentage, which may come at any time
	pct, known := out.Percent()
	bar := chart.Progress(th, pct, known, took, min(w-2-percent, most))
	if known {
		bar += th.Cyan.Render(fmt.Sprintf(" %.0f%%", pct))
	}
	return th.Trunc(bar, w)
}
