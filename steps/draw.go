package steps

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/chart"
	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/internal/job"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/internal/qr"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// This file is how the window of a [List] looks and what it says. Beside the list, or
// below it where there is no room for both, is what the line under the cursor is about.
// What must be read there, or happens there, comes first: where there is no room for the
// list as well, it is left out.

const (
	listCols   = 44 // what the first line and the badge of the list need, whatever the steps are called
	paneCols   = 44 // what the pane needs beside the list
	statusCols = 12 // what the list needs for how a step stands, such as "63% 0:42"
	belowRows  = 6  // the lines the pane needs for the list to stay above it
	outputRows = 2  // the lines of output worth showing below the text
)

// pane is what the window says about the line under the cursor: a text, which scrolls when
// it does not fit, and in the room that is left the end of what the step wrote.
type pane struct {
	th           *theme.Theme
	title, badge string
	lines        []string
	output       []string // as the step wrote it
	first        bool     // it comes before the list
	will         int      // the line up to which it says what doing everything does, if it says that
	cols, rows   int
}

// inner and room are the width and the number of the lines there is room for, and over is
// how many lines of the text do not fit.
func (p pane) inner() int { return max(p.cols-4, 1) }
func (p pane) room() int  { return max(p.rows-2, 0) }
func (p pane) over() int  { return max(len(p.lines)-p.room(), 0) }

// tail is the end of the output in n lines.
func (p pane) tail(n int) []string {
	var lines []string
	for _, l := range p.output[max(len(p.output)-n, 0):] {
		lines = append(lines, text.Wrap(l, p.inner())...)
	}
	return lines[max(len(lines)-n, 0):]
}

// scroll moves the text in the pane by a screenful.
func (l *state[S]) scroll(c *dashygotui.Context[S], by int) {
	size := c.Size()
	_, p := l.layout(c, dashygotui.Size{Cols: size.Cols, Rows: size.Rows - 2}) // less the header and the footer
	l.top = min(max(min(l.top, p.over())+by*max(p.room()-1, 1), 0), p.over())
}

// layout is how large the list is, and the pane with its size. A list of no rows is not
// drawn.
func (l *state[S]) layout(c *dashygotui.Context[S], size dashygotui.Size) (list dashygotui.Size, p pane) {
	needs := 4 + 8 + l.labelCols() + 2 // borders, pointer and marks, labels, a gap
	likes := statusCols
	for i := range l.steps {
		likes = max(likes, text.Width(l.statusText(c, i)))
	}
	if room := size.Cols - paneCols - 1; room >= max(needs+statusCols, listCols) {
		list = dashygotui.Size{Cols: min(max(needs+likes, listCols), room), Rows: size.Rows}
		return list, l.about(c, size.Cols-list.Cols-1, size.Rows)
	}
	p = l.about(c, size.Cols, size.Rows)
	above := len(l.steps) + 3
	if below := size.Rows - above; !p.first && below-2 >= belowRows && (l.cursor > 0 || len(p.lines) <= below-2) {
		p.rows = below
		return dashygotui.Size{Cols: size.Cols, Rows: above}, p
	}
	if nth, of := l.number(c, l.cursor-1); nth > 0 {
		p.title = fmt.Sprintf("%d/%d %s", nth, of, p.title)
	}
	return list, p
}

// body draws the window.
func (l *state[S]) body(c *dashygotui.Context[S], size dashygotui.Size) []string {
	l.unread(c) // what is drawn now is read
	list, p := l.layout(c, size)
	switch list.Rows {
	case 0:
		return l.paneBox(c, p)
	case size.Rows:
		return panel.HJoin(1, l.listBox(c, list), l.paneBox(c, p))
	}
	return append(l.listBox(c, list), l.paneBox(c, p)...)
}

// paneBox draws the pane.
func (l *state[S]) paneBox(c *dashygotui.Context[S], p pane) []string {
	from, sub := min(l.top, p.over()), ""
	shown := slices.Clone(p.lines[from:min(from+p.room(), len(p.lines))])
	if n := p.room() - len(p.lines) - 1; n >= outputRows && len(p.output) > 0 {
		shown, sub = append(shown, ""), "o: all of it"
		for _, line := range p.tail(n) {
			shown = append(shown, c.Theme().Muted.Render(line))
		}
	}
	if p.over() > 0 {
		key, does := c.Keys().PageDown, "more"
		if from == p.over() {
			key, does = c.Keys().PageUp, "back"
		}
		sub = fmt.Sprintf("lines %d-%d of %d", from+1, from+p.room(), len(p.lines))
		if name := keylabel.First(keylabel.Keys(key), ""); name != "" {
			sub += ", " + keylabel.Name(name) + ": " + does
		}
	}
	return panel.Panel(c.Theme(), p.title, p.badge, sub, p.cols, p.rows, shown)
}

// labelCols is the width of the longest label.
func (l *state[S]) labelCols() int {
	w := 0
	for _, s := range l.steps {
		w = max(w, text.Width(s.label))
	}
	return w
}

// listBox draws the list: the line for all steps, and the steps around the cursor when
// they do not all fit.
func (l *state[S]) listBox(c *dashygotui.Context[S], size dashygotui.Size) []string {
	th, w := c.Theme(), size.Cols-4
	line := func(at int, before, words, after string) string {
		pointer := "  "
		if l.cursor == at {
			pointer, words = th.Key.Render(th.Pointer())+" ", th.White.Render(words)
		}
		return pointer + before + words + after
	}
	lines := []string{line(0, "", l.firstLine(c), "")}
	from, room, sub := 0, max(size.Rows-3, 0), ""
	if len(l.steps) > room {
		from = min(max(l.cursor-1-room/2, 0), len(l.steps)-room)
		sub = fmt.Sprintf("steps %d-%d of %d", from+1, from+room, len(l.steps))
	}
	labels := min(l.labelCols(), max(w-8, 0))
	for i := from; i < min(from+room, len(l.steps)); i++ {
		box := "    "
		switch {
		case l.looking(c), l.good(c, i):
		case l.takes(c, i):
			box = "[" + ticked(th) + "] "
		default:
			box = "[ ] "
		}
		after := "  " + l.standing(c, i)
		if left := w - 8 - labels; left < min(text.Width(after), 7) {
			after = "" // a letter or two say nothing
		}
		lines = append(lines, line(i+1, th.Muted.Render(box)+l.mark(c, i)+" ", th.Fit(l.steps[i].label, labels), after))
	}
	return panel.Panel(th, "Steps", l.badge(c), sub, size.Cols, size.Rows, lines)
}

// ticked is the mark in the box of a step that is included. Where the theme's cross is an
// "x" as well, two of them side by side would be a riddle.
func ticked(th *theme.Theme) string {
	if th.G.Cross == "x" {
		return "*"
	}
	return "x"
}

// badge implements [List.Badge].
func (l *state[S]) badge(c *dashygotui.Context[S]) string {
	if l.looking(c) {
		return ""
	}
	th, ready := c.Theme(), l.count(func(i int) bool { return l.good(c, i) })
	_, of := l.number(c, -1)
	s := fmt.Sprintf("%d/%d ready", ready, of)
	how := map[string]int{} // how many failed, and so on
	for i := range l.steps {
		if _, word := l.trouble(c, i); l.takes(c, i) {
			how[word]++
		}
	}
	switch {
	case l.waits(c):
		return th.Amber.Render("! " + s + ", needs you")
	case l.underWay(c) >= 0:
		return th.Cyan.Render(text.Fit(th.Spinner(c.Ticks()), 1) + " " + s)
	case how["failed"] > 0:
		return th.Red.Render(fmt.Sprintf("%s %s, %d failed", th.G.Cross, s, how["failed"]))
	case how["not allowed"] > 0:
		return th.Amber.Render(fmt.Sprintf("! %s, %d not allowed", s, how["not allowed"]))
	case of == 0 && l.skipped(c) == 0:
		return "" // all of them are optional
	case l.skipped(c) > 0:
		return th.Amber.Render(fmt.Sprintf("%s %s, %d left out", th.G.Bullet, s, l.skipped(c)))
	case ready == of:
		return th.Green.Render(th.G.Bullet + " " + s)
	}
	return th.Amber.Render(th.G.Bullet + " " + s)
}

// mark is step i's symbol: how it stands, or a spinner while it is under way.
func (l *state[S]) mark(c *dashygotui.Context[S], i int) string {
	th := c.Theme()
	_, word := l.trouble(c, i)
	switch {
	case l.looking(c):
		return " "
	case l.task(c, i).Running() || (l.at == i && l.phase == proving):
		return th.Cyan.Render(text.Fit(th.Spinner(c.Ticks()), 1))
	case l.at == i && l.waits(c):
		return th.Amber.Render("!")
	case word == "failed":
		return th.Red.Render(th.G.Cross)
	}
	symbol, style := l.symbol(c, i)
	return style.Render(symbol)
}

// symbol is how step i stands as in its row's badge, and its colour. What is only still to
// be done has the mark of a failure there, but not its colour here.
func (l *state[S]) symbol(c *dashygotui.Context[S], i int) (string, lipgloss.Style) {
	th := c.Theme()
	if l.good(c, i) {
		return th.G.Check, th.Green
	}
	switch l.status(c, i).Tone {
	case dashygotui.ToneWarn:
		return "!", th.Amber
	case dashygotui.ToneDanger:
		return th.G.Cross, th.White
	case dashygotui.ToneMuted:
		return "-", th.Muted
	}
	return "?", th.Muted
}

// statusText is how step i stands, in words.
func (l *state[S]) statusText(c *dashygotui.Context[S], i int) string {
	return cmp.Or(harmless.Line(l.status(c, i).Text), map[bool]string{true: "done", false: "not known yet"}[l.good(c, i)])
}

// standing is what the list says after step i's label.
func (l *state[S]) standing(c *dashygotui.Context[S], i int) string {
	th := c.Theme()
	_, word := l.trouble(c, i)
	switch t := l.task(c, i); {
	case l.looking(c):
		return ""
	case t.Stopping:
		return th.Amber.Render("stopping")
	case t.Running():
		return th.Cyan.Render(job.Gauge(c, t))
	case l.at == i && l.waits(c):
		return th.Amber.Render("needs you")
	case word == "failed":
		return th.Red.Render(word)
	case word != "":
		return th.Amber.Render(word)
	}
	return th.Muted.Render(l.statusText(c, i))
}

// firstLine is the wording of the line for all steps.
func (l *state[S]) firstLine(c *dashygotui.Context[S]) string {
	left, at := l.remaining(c), l.underWay(c)
	nth, of := l.number(c, at)
	switch {
	case l.looking(c):
		return "Looking at how things stand..."
	case l.waits(c):
		return fmt.Sprintf("Step %d of %d needs you", nth, of)
	case at >= 0:
		return fmt.Sprintf("Step %d of %d is under way", nth, of)
	case left > 0:
		return fmt.Sprintf("Do everything that is left (%d)", left)
	case l.skipped(c) > 0:
		return fmt.Sprintf("The rest is left out (%d)", l.skipped(c))
	}
	return "Nothing is left to do"
}

// say adds a paragraph to the pane, and an empty line before it when apart is set.
func (p *pane) say(style lipgloss.Style, apart bool, words string) {
	if apart && len(p.lines) > 0 {
		p.lines = append(p.lines, "")
	}
	for _, line := range link.Wrap(p.th, words, p.inner()) {
		p.lines = append(p.lines, style.Render(line))
	}
}

// fields adds labels with what they say, which goes on below when it is long.
func (p *pane) fields(pairs ...[2]string) {
	var rows []panel.Field
	for _, f := range pairs {
		for _, line := range link.Wrap(p.th, f[1], max(p.inner()-panel.LabelWidth-1, 8)) {
			rows = append(rows, panel.Field{Label: f[0], Value: line})
		}
	}
	p.lines = append(p.lines, panel.Fields(p.th, p.inner(), rows...)...)
}

// about is what the pane says when it is that large.
func (l *state[S]) about(c *dashygotui.Context[S], cols, rows int) pane {
	p := pane{th: c.Theme(), cols: cols, rows: rows}
	switch {
	case l.looking(c):
		p.title = "One Moment"
		p.say(lipgloss.NewStyle(), false, l.firstLine(c))
	case l.cursor == 0:
		l.aboutAll(c, &p)
	default:
		l.aboutStep(c, &p, l.cursor-1)
		p.output = l.task(c, l.cursor-1).Output.Lines()
	}
	return p
}

// aboutStep is what there is to say about step i, but for its output.
func (l *state[S]) aboutStep(c *dashygotui.Context[S], p *pane, i int) {
	th, s, t := c.Theme(), l.steps[i], l.task(c, i)
	symbol, style := l.symbol(c, i)
	fields := [][2]string{{"Now", style.Render(symbol + " " + l.statusText(c, i))}}
	why, word := l.trouble(c, i)
	p.title = s.label
	switch {
	case t.Running():
		p.first = true
		p.lines = append(p.lines, l.meter(c, t, p.inner()))
		if !t.Stopping && p.rows > 12 { // the footer names the key as well
			p.say(th.Muted, false, l.stopping(c, i)+" You can leave this window: the work goes on.")
		}
		return
	case l.at == i && l.phase == proving:
		p.first = true
		p.say(th.Cyan, false, th.Spinner(c.Ticks())+" Done. Checking that it took effect...")
		p.fields(fields...)
		return
	case why != "":
		p.first = true
		l.aboutTrouble(c, p, i, why, word)
		return
	case l.at == i && l.waits(c):
		p.badge = th.Amber.Render("needs you")
		words := "It is your turn: press " + l.selectName(c) + " to open this step. Once it is done, the list goes on."
		if l.hand {
			words = "This one is yours to do: press " + l.selectName(c) + " to do it. Then the list goes on."
		}
		p.say(th.Amber, false, words)
	}
	l.stale(c, p)
	if s.help != "" {
		p.say(lipgloss.NewStyle(), true, s.help)
	}
	if !l.good(c, i) {
		switch {
		case s.acts:
			fields = append(fields, [2]string{"Needs", "you: the list waits here until you press " + l.selectName(c)})
		case s.job == nil:
			fields = append(fields, [2]string{"Needs", "your answer"})
		case s.job.Rights != nil:
			fields = append(fields, [2]string{"Needs", "maybe the administrator password"})
		}
		for _, line := range l.changes(c, s) {
			fields = append(fields, [2]string{"Changes", line})
		}
	}
	if len(p.lines) > 0 {
		p.lines = append(p.lines, "")
	}
	p.fields(fields...)
	p.say(th.White, true, l.advice(c, i))
}

// meter is how far the work of t is, in w cells.
func (l *state[S]) meter(c *dashygotui.Context[S], t dashygotui.Task, w int) string {
	th, gauge := c.Theme(), job.Gauge(c, t)
	pct, known := t.Output.Percent()
	switch {
	case t.Stopping:
		return th.Amber.Render("Stopping... This can take a moment.")
	case known:
		return chart.Progress(th, pct, true, 0, min(max(w-14, 4), 40)) + " " + th.Cyan.Render(gauge)
	}
	return th.Cyan.Render(th.Spinner(c.Ticks()) + " " + gauge)
}

// aboutTrouble is why step i did not work, and what the user can do about it.
func (l *state[S]) aboutTrouble(c *dashygotui.Context[S], p *pane, i int, why, word string) {
	th, enter := c.Theme(), l.selectName(c)
	mark, style := th.G.Cross, th.Red
	if word != "failed" {
		mark, style = "!", th.Amber
	}
	p.badge = style.Render(word)
	p.say(style, false, mark+" "+why)
	switch {
	case !l.takes(c, i):
		p.say(th.White, false, "Left out now. "+enter+" on the first line does the rest. Space includes it again.")
	case l.stuck == i:
		p.say(th.White, false, enter+" tries again and goes on with the rest. Space leaves it out.")
	default:
		p.say(th.White, false, enter+" tries again. Space leaves it out.")
	}
	p.say(th.Muted, false, "o shows all it wrote. y copies it there, for somebody who can help.")
}

// advice is what the user can do with step i, which is neither under way nor in trouble.
func (l *state[S]) advice(c *dashygotui.Context[S], i int) string {
	enter, does := l.selectName(c), "does"
	if s := l.steps[i]; s.job == nil && !s.acts {
		does = "opens"
	}
	_, chosen := l.chosen[i]
	switch {
	case l.good(c, i) && does == "does" && l.steps[i].status != nil:
		return "Done. There is nothing to do here."
	case l.good(c, i):
		return "Done. " + enter + " " + does + " it again."
	case l.at == i:
		return "Space leaves it out. x stops the list."
	case !l.takes(c, i) && !chosen:
		return "Optional. Space includes it, " + enter + " " + does + " it now."
	case !l.takes(c, i):
		return "Left out. Space includes it again."
	case l.steps[i].job != nil && l.underWay(c) >= 0:
		return "Not begun yet. Space leaves it out."
	}
	return enter + " " + does + " this step alone. Space leaves it out."
}

// address is the first one in what is next, to be opened and copied, or "".
func (l *state[S]) address(c *dashygotui.Context[S]) string {
	if all := link.Find(strings.Join(l.next(c), "\n")); len(all) > 0 {
		return all[0]
	}
	return ""
}

// changes are the lines that say what step s will change.
func (l *state[S]) changes(c *dashygotui.Context[S], s step[S]) []string {
	if s.job == nil || s.job.Changes == nil {
		return nil
	}
	return s.job.Changes(c.State())
}

// stale warns that what the pane says is not the latest.
func (l *state[S]) stale(c *dashygotui.Context[S], p *pane) {
	if err := c.Err(); err != nil {
		p.say(c.Theme().Amber, false, "! The dashboard cannot see how things stand now, so this may be out of date: "+text.OneLine(err.Error()))
	}
}

// aboutAll is what doing everything means, to read before starting, what is under way,
// or what to do next.
func (l *state[S]) aboutAll(c *dashygotui.Context[S], p *pane) {
	th, plain, enter, at := c.Theme(), lipgloss.NewStyle(), l.selectName(c), l.underWay(c)
	left := l.count(func(i int) bool { return i != at && l.takes(c, i) })
	l.stale(c, p)
	p.title = "Before You Start"
	switch {
	case l.waits(c):
		p.title = "Your Turn"
		words := l.steps[at].label + " needs you. Press " + enter + " to open it."
		if l.hand {
			words = l.steps[at].label + " is yours to do. Press " + enter + " to go to it."
		}
		p.say(th.Amber, true, words)
	case at >= 0:
		p.title = "Under Way"
		p.say(th.White, true, l.steps[at].label+" is being done. "+l.stopping(c, at)+" You can leave this window: the work goes on.")
	case left > 0 && l.checkUp(c):
		p.title = "Check-Up"
		p.say(th.White, true, "Not everything is as it should be. Press "+enter+" to put this right, in this order:")
	case left > 0:
		p.say(th.White, true, "Press "+enter+" to start. This will happen, in this order:")
	case l.skipped(c) > 0:
		p.title = "Left Out"
		p.say(plain, true, "Everything else is done.")
	case l.Next != nil:
		p.title = "What Is Next"
		l.aboutNext(c, p)
	default:
		p.title = "All Done"
		p.say(plain, true, "Everything is done. You can come back at any time: this list always shows how things stand.")
	}
	after, rights := "", 0
	switch {
	case at >= 0 && l.all:
		after = "After that:"
	case at >= 0 && l.at < 0:
		after = "It was started by itself. " + enter + " does the rest after it:"
	}
	if left > 0 && (at < 0 || after != "") {
		if after != "" {
			p.say(plain, true, after)
		}
		rights = l.order(c, p, at)
		p.will = len(p.lines)
	}
	var fine, out []string
	for i, s := range l.steps {
		if l.good(c, i) {
			fine = append(fine, s.label)
		} else if i != at && !l.takes(c, i) {
			out = append(out, s.label)
		}
	}
	if at < 0 && l.checkUp(c) {
		p.say(plain, true, "As it should be: "+strings.Join(fine, ", ")+".")
	}
	if len(out) > 0 {
		p.say(plain, true, "Left out: "+strings.Join(out, ", ")+". To include one, move to it and press Space.")
	}
	if rights > 0 && at < 0 {
		p.say(plain, true, fmt.Sprintf("Before step %d you may be asked for the administrator password of this computer, because that step changes the computer. "+
			"It is asked for once. Nothing shows while you type it.", rights))
	}
	if left > 0 && at < 0 {
		words := "x stops the work at any time. What is done stays done."
		if slices.ContainsFunc(l.steps, func(s step[S]) bool { return s.job != nil && s.job.MustFinish }) {
			words = "x stops the work, but not a step that must not be stopped halfway. What is done stays done."
		}
		p.say(plain, true, words)
	}
}

// aboutNext is what to do once all is done. The code for a phone comes right after the line with
// the address, if it fits there whole: what comes after it is less important, and scrolls.
func (l *state[S]) aboutNext(c *dashygotui.Context[S], p *pane) {
	coded := false
	for i, line := range l.next(c) {
		p.say(lipgloss.NewStyle(), i == 0 || coded && p.lines[len(p.lines)-1] != "" && line != "", line)
		if to := link.Find(line); len(to) > 0 && !coded {
			if cols, rows := qr.Size(to[0], p.th.ASCII); rows > 0 && cols <= p.inner() && len(p.lines)+1+rows <= p.room() {
				p.lines = append(append(p.lines, ""), qr.Lines(to[0], p.th.ASCII)...)
				coded = true
			}
		}
	}
}

// order adds the steps that doing everything does, but for the one under way, and in a
// check-up how each stands. It returns the number of the first that may need the administrator,
// or 0.
func (l *state[S]) order(c *dashygotui.Context[S], p *pane, at int) (rights int) {
	th, n := c.Theme(), 0
	digits := len(strconv.Itoa(len(l.steps)))
	indent := strings.Repeat(" ", digits+2)
	add := func(first string, style lipgloss.Style, words string) {
		for _, line := range link.Wrap(th, words, max(p.inner()-len(indent), 8)) {
			p.lines = append(p.lines, first+style.Render(line))
			first = indent
		}
	}
	for i, s := range l.steps {
		if i == at || !l.takes(c, i) {
			continue
		}
		n++
		words := s.label
		if at < 0 && l.checkUp(c) {
			words += ": " + l.statusText(c, i)
		}
		add(fmt.Sprintf("%*d. ", digits, n), lipgloss.NewStyle(), words)
		if s.job == nil {
			words := "asks you"
			if s.acts {
				words = "waits for you"
			}
			last, asks := &p.lines[len(p.lines)-1], th.Amber.Render(words)
			if room := p.inner() - text.Width(asks); text.Width(*last) < room {
				*last = text.Pad(*last, room) + asks
			} else {
				p.lines = append(p.lines, indent+asks)
			}
		} else if s.job.Rights != nil && rights == 0 {
			rights = n
		}
		for _, change := range l.changes(c, s) {
			add(indent, th.Muted, change)
		}
	}
	return rights
}

// hints are the footer hints for what can be done now.
func (l *state[S]) hints(c *dashygotui.Context[S]) []dashygotui.Hint {
	i, at := l.cursor-1, l.underWay(c)
	k, g := c.Keys(), c.Theme().G
	var hs []dashygotui.Hint
	hint := func(key, label string, tone dashygotui.Tone, prio int) {
		if key != "" && label != "" {
			hs = append(hs, dashygotui.Hint{Key: key, Label: label, Tone: tone, Prio: prio})
		}
	}
	pair := func(a, b key.Binding) string {
		return keylabel.Pair(g, keylabel.First(keylabel.Keys(a), ""), keylabel.First(keylabel.Keys(b), ""))
	}
	hint(pair(k.Up, k.Down), "Move", 0, 40)
	if l.looking(c) {
		return hs
	}
	hint(keylabel.Glyph(g, l.selectNames(c)[0]), l.does(c), 0, 96)
	switch {
	case l.firm(c, at) && l.all:
		hint("x", "Stop after it", dashygotui.ToneDanger, 95)
	case !l.firm(c, at) && at >= 0 && !l.task(c, at).Stopping:
		hint("x", "Stop", dashygotui.ToneDanger, 95)
	}
	if i >= 0 && !l.good(c, i) && !l.task(c, i).Running() {
		if l.takes(c, i) {
			hint("Space", "Leave out", 0, 70)
		} else {
			hint("Space", "Include", 0, 70)
		}
	}
	if l.wrote(c, i) {
		hint("o", "Output", 0, 65)
	}
	if i < 0 && l.next(c) != nil {
		hint("y", "Copy", 0, 65)
	}
	hint(pair(k.PageUp, k.PageDown), "Scroll the text", 0, -1)
	hint(pair(k.Home, k.End), "First, last step", 0, -1)
	return hs
}

// does is what Select does now, in a word or two, or "" when it only says something. It
// goes by the same cases as [state.choose].
func (l *state[S]) does(c *dashygotui.Context[S]) string {
	i := l.cursor - 1
	hand := l.waits(c) && l.hand // the step that the list is at is done by the user
	switch {
	case i < 0 && hand:
		return "Go to it"
	case i < 0 && l.waits(c), i >= 0 && l.steps[i].job == nil && !l.steps[i].acts && (!hand || l.at != i):
		return "Open"
	case i >= 0 && l.steps[i].status != nil && l.good(c, i):
		return ""
	case i >= 0 && l.steps[i].job == nil:
		return "Do it"
	case i < 0 && l.at < 0 && l.remaining(c) > 0:
		if l.unread(c) {
			return "More"
		}
		return "Start"
	case i < 0, l.underWay(c) >= 0:
		return ""
	}
	if why, _ := l.trouble(c, i); why != "" {
		return "Again"
	}
	return "Do it"
}
