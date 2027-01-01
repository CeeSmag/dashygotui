package job

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/internal/tones"
	"github.com/CeeSmag/dashygotui/internal/views"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// tailRows is how much of what the work writes is shown below its steps.
const tailRows = 3

// popup shows a job at a glance: its steps, one bar, and how it ended, which stays until the user
// has seen it. All that the work writes is in the details, see [Spec.Follow], which come over it.
type popup[S any] struct {
	Spec[S]
	high  int     // the rows for the steps and what the work writes: never fewer than they were
	over  bool    // the work had ended when last looked at
	ended outcome // how
}

// Popup shows how far the work is and how it ended. Closing it leaves the work alone.
func (j Spec[S]) Popup() dashygotui.Modal[S] { return &popup[S]{Spec: j} }

// Render implements [dashygotui.Modal].
func (p *popup[S]) Render(c *dashygotui.Context[S], size dashygotui.Size) []string {
	b, w, _ := p.box(c, size)
	return b.Draw(c.Theme(), w, len(b.Body)+2)
}

// ScrollMax implements [dashygotui.ScrollableModal]. When the work has ended, what is said of that
// comes into view.
func (p *popup[S]) ScrollMax(c *dashygotui.Context[S], size dashygotui.Size) int {
	where := dashygotui.Local[views.Where](c, "")
	b, _, says := p.box(c, size)
	if over := !c.Task(p.Tag).Running(); over != p.over {
		p.over = over
		c.SetModalScroll(says)
		where.Anew()
	}
	where.Moves(p.Tag)
	dashygotui.Local[scroll.Shown](c, "").Rows = b.Pos.Shown
	return b.Pos.Total - b.Pos.Shown
}

// box is the pop-up, w cells wide, and the row of its text that says how the work has ended.
func (p *popup[S]) box(c *dashygotui.Context[S], size dashygotui.Size) (b scroll.Box, w, says int) {
	if w = min(62, size.Cols-4); w < 42 {
		w = size.Cols // it needs all there is
	}
	t, inner, room := c.Task(p.Tag), max(w-4, 1), max(size.Rows-4, 1)
	var lines []string
	if t.Running() {
		lines = p.underWay(c, t, inner, room)
	} else {
		lines, says = p.result(c, t, inner, room)
	}
	pos := scroll.From(c.ModalScroll(), len(lines), room)
	return scroll.Box{Title: p.Label, Badge: p.badge(c, t, work.Took(took(c, t)), inner), Pos: pos,
		Body: lines[pos.At : pos.At+pos.Shown], Notes: p.notes(c, t, pos.More(), w)}, w, says
}

// underWay is what the pop-up says while the work goes on, in room rows. Where that is not enough
// for all, the steps around the one under way stay, and the bar.
func (p *popup[S]) underWay(c *dashygotui.Context[S], t dashygotui.Task, inner, room int) []string {
	th, d := c.Theme(), took(c, t)
	style, words := p.stands(c, t)
	foot := []string{work.Bar(th, t.Output, d, inner), ""}
	for _, l := range text.Wrap(words, inner) {
		foot = append(foot, style.Render(l))
	}
	steps := marked(th, t, d, inner)
	if len(steps) == 0 {
		steps = []string{work.Doing(th, dashygotui.Local[views.Where](c, "").Named(p.Pending), d, inner)}
	}
	_, at := t.Output.Steps()
	if high := len(steps) + tailRows + 1; high > p.high {
		if p.high > 0 && at > 0 {
			high += 3 // one that was not announced has come, and others may: the box does not grow for each
		}
		p.high = high
	}
	rows := make([]string, max(min(p.high, room-len(foot)), 1))
	pos := scroll.Around(at, len(steps), len(rows))
	n := copy(rows, steps[pos.At:pos.At+pos.Shown])
	copy(rows[n:], tail(th, t, min(tailRows, len(rows)-n-1), inner))
	return append(rows, foot...)
}

// result is what the pop-up says when the work is over, and the row where the words for that begin.
// After a failure it has the last lines of output as well, which often say more than the error, if
// there is room for them: the details have them too.
func (p *popup[S]) result(c *dashygotui.Context[S], t dashygotui.Task, inner, room int) (lines []string, says int) {
	th := c.Theme()
	style, words := p.stands(c, t)
	end := p.ended.in(th, style, words, inner)
	lines = marked(th, t, 0, inner)
	if t.Err != nil {
		lines = append(lines, tail(th, t, min(tailRows, room-len(lines)-1-len(end)), inner)...)
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	return append(lines, end...), len(lines)
}

// marked are the steps of t in w cells, each with its mark. Those that never began are left out when
// all went well. d is how long the work has taken.
func marked(th *theme.Theme, t dashygotui.Task, d time.Duration, w int) []string {
	names, at := t.Output.Steps()
	well := !t.Running() && t.Err == nil
	if well {
		names = names[:at+1]
	}
	rows := make([]string, len(names))
	for i, name := range names {
		mark, style := th.Green.Render(th.G.Check), lipgloss.NewStyle()
		switch {
		case i < at || well:
		case i > at:
			mark, style = th.Muted.Render(th.G.Dot), th.Muted
		case t.Running():
			rows[i] = work.Doing(th, name, d, w)
			continue
		case errors.Is(t.Err, dashygotui.ErrStopped):
			mark, style = th.Amber.Render("-"), th.White
		default:
			mark, style = th.Red.Render(th.G.Cross), th.White
		}
		rows[i] = th.Trunc(mark+" "+style.Render(name), w)
	}
	return rows
}

// tail is the end of what the step under way has written, in up to n rows of w cells.
func tail(th *theme.Theme, t dashygotui.Task, n, w int) (rows []string) {
	step := work.Step(t.Output)
	for _, l := range slices.Backward(t.Output.Lines()) {
		if len(rows) >= n || step != "" && l == step { // its name is where it begins
			break
		}
		if strings.TrimSpace(l) != "" {
			rows = append(rows, th.Muted.Render(th.Trunc("  "+l, w)))
		}
	}
	slices.Reverse(rows)
	return rows
}

// keys are what can be pressed now, in the order in which the bottom border names them.
func (p *popup[S]) keys(c *dashygotui.Context[S], t dashygotui.Task) []dashygotui.Shortcut[S] {
	own := p.Spec.keys(c)
	details := dashygotui.Shortcut[S]{Key: "o", Label: "Details", Do: p.Follow}
	switch {
	case t.Running():
		return append([]dashygotui.Shortcut[S]{{Key: "esc", Label: "Hide", Do: p.close}, details}, own...)
	case t.Err == nil:
		return []dashygotui.Shortcut[S]{{Key: "enter", Label: "OK", Do: p.close}, details}
	}
	return []dashygotui.Shortcut[S]{own[0], details, own[1], {Key: "esc", Label: "Close", Do: p.close}}
}

// HandleKey implements [dashygotui.Modal]. Beside the keys it names, those that close any other
// pop-up close this one.
func (p *popup[S]) HandleKey(c *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	t, k, name := c.Task(p.Tag), c.Keys(), strings.ToLower(msg.String())
	for _, s := range p.keys(c, t) {
		if s.Key == name && s.Run != nil {
			return s.Run(c)
		}
		if s.Key == name {
			s.Do(c)
			return nil
		}
	}
	switch {
	case name == "esc", name == "q", key.Matches(msg, k.Back), !t.Running() && (name == "enter" || key.Matches(msg, k.Select)):
		p.close(c)
	}
	return nil
}

// notes are the keys for the bottom border of a box of w cells, in ever fewer words. Where there is
// no room for all, those go first that are easy to do without.
func (p *popup[S]) notes(c *dashygotui.Context[S], t dashygotui.Task, scrolls bool, w int) (notes []string) {
	th, k := c.Theme(), c.Keys()
	var hints []panel.Hint
	for _, s := range p.keys(c, t) {
		hints = append(hints, panel.Hint{Key: keylabel.Name(s.Key), Label: s.Label, Style: tones.Style(th, int(s.Tone)), Tinted: s.Tone != dashygotui.ToneDefault})
	}
	row := func(hints ...panel.Hint) string { return panel.FitHints(th, hints, math.MaxInt) }
	if scrolls {
		up, down := keylabel.First(keylabel.Keys(k.Up), ""), keylabel.First(keylabel.Keys(k.Down), "")
		notes = append(notes, row(append(slices.Clip(hints), panel.Hint{Key: keylabel.Pair(th.G, up, down), Label: "Scroll", Style: th.Key})...))
	}
	notes = append(notes, row(hints...))
	for _, word := range []string{"Copy", "Details", "Close"} {
		if text.Width(row(hints...)) <= w-10 { // what the border leaves
			break
		}
		for i := range hints {
			if hints[i].Label == word {
				hints[i].Label = ""
			}
		}
	}
	return append(notes, row(hints...))
}
