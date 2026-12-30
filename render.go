package dashygotui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/layout"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// menuColumnGap is the space between the two columns of a wide menu.
const menuColumnGap = 3

// dashScreen draws the active page with header, tab bar, body and footer,
// inset on every side by the terminal-to-page gap.
func (m *model[S]) dashScreen(cols, rows int) []string {
	return layout.Inset(cols, rows, m.spacing.TerminalPage, layout.MinCols, layout.MinRows,
		func(w, h int) []string {
			body := max(h-3, 1) // header, tab bar and footer take one row each
			out := []string{m.header(w), m.tabBar(w)}
			out = append(out, m.renderPage(m.d.pages[m.page], w, body)...)
			return append(out, m.footer(w, "LIVE "+formatInterval(m.interval), m.autoHints()))
		})
}

// header is the strip along the top of every screen.
func (m *model[S]) header(cols int) string {
	var segs []panel.Segment
	if m.d.cfg.Header != nil {
		segs = m.d.cfg.Header(m.ctx)
	} else {
		segs = []panel.Segment{
			{Text: m.th.White.Render(m.title()), Prio: 100},
			{Text: m.th.Green.Render(m.clock()), Prio: 80},
		}
	}
	return panel.Header(m.th, segs, cols)
}

func (m *model[S]) clock() string { return m.now().Format("15:04:05") }

// tabBar renders the page navigation across the top of the dashboard. Tabs
// carry no numbers: a typed digit jumps to a row, not to a tab.
func (m *model[S]) tabBar(cols int) string {
	th := m.th
	parts := make([]string, 0, len(m.d.pages))
	for i, p := range m.d.pages {
		label := m.tabLabel(p.page, cols, i == m.page)
		if i == m.page {
			parts = append(parts, th.Border.Render("[")+th.Green.Render(th.G.Bullet)+" "+th.Title.Render(label)+th.Border.Render("]"))
		} else {
			parts = append(parts, th.Muted.Render(label))
		}
	}
	tabs := " " + strings.Join(parts, th.Border.Render(" │ "))
	next := m.keyLabel(m.d.keys.NextPage)
	if next == "" || len(parts) < 2 {
		return text.Fit(tabs, cols)
	}
	hint := th.Key.Render("["+next+"]") + " " + th.Muted.Render("Next Page") + " "
	if text.Width(tabs)+text.Width(hint)+2 <= cols {
		return text.Pad(tabs, cols-text.Width(hint)) + hint
	}
	hint = th.Key.Render("["+next+"]") + " "
	if text.Width(tabs)+text.Width(hint)+1 <= cols {
		return text.Pad(tabs, cols-text.Width(hint)) + hint
	}
	return text.Fit(tabs, cols)
}

// tabLabel is the tab's text at this width: shorter titles on narrower
// terminals, and the badge on the active tab.
func (m *model[S]) tabLabel(p Page[S], cols int, active bool) string {
	base := p.Title
	switch {
	case cols < 75 && p.TinyTitle != "":
		base = p.TinyTitle
	case cols < 100 && p.ShortTitle != "":
		base = p.ShortTitle
	}
	if active && p.Badge != nil {
		if b := p.Badge(m.ctx); b != "" {
			return base + " " + b
		}
	}
	return base
}

// footer is the bottom row: a live spinner, the key hints (or the latest
// message, which takes their place), and the number being typed.
func (m *model[S]) footer(cols int, mode string, hints []panel.Hint) string {
	th := m.th
	left := " " + th.Green.Render(th.Spinner(m.ticks)) + " " + th.White.Render(mode)
	if m.stateErr != nil { // the data on screen is from before the failing poll
		left = " " + th.Red.Render(th.G.Cross+" STALE")
	}
	right := ""
	if m.digits != "" {
		right = th.Key.Render("#"+m.digits) + " "
	}
	budget := cols - text.Width(left) - text.Width(right) - 3
	body := panel.FitHints(th, hints, budget)
	if m.flash != "" {
		style := th.Mint
		if m.flashBad {
			style = th.Amber
		}
		body = style.Render(th.Trunc(m.flash, max(budget, 0)))
	}
	row := left + th.Border.Render(" │ ") + body
	return text.Fit(text.Pad(row, cols-text.Width(right))+right, cols)
}

func (m *model[S]) hint(key, label string, st lipgloss.Style, prio int) panel.Hint {
	return panel.Hint{Key: key, Label: label, Style: st, Prio: prio}
}

// keyLabel is how the first key of b is written in a hint, or "" when nothing
// triggers b.
func (m *model[S]) keyLabel(b key.Binding) string {
	return keylabel.Glyph(m.th.G, keylabel.First(keylabel.Keys(b), ""))
}

// pairLabel is keyLabel for two bindings that do opposite things.
func (m *model[S]) pairLabel(a, b key.Binding) string {
	return keylabel.Pair(m.th.G, keylabel.First(keylabel.Keys(a), ""), keylabel.First(keylabel.Keys(b), ""))
}

// backLabel names the keys that leave a view: the first two bound to Back and
// the first bound to Quit. More would crowd the hint out of a narrow footer.
func (m *model[S]) backLabel() string {
	names := keylabel.Keys(m.d.keys.Back)
	names = names[:min(len(names), 2)]
	if quit := keylabel.First(keylabel.Keys(m.d.keys.Quit), ""); quit != "" && !slices.Contains(names, quit) {
		names = append(names, quit)
	}
	for i, name := range names {
		names[i] = keylabel.Glyph(m.th.G, name)
	}
	return strings.Join(names, "/")
}

// addKeyHint appends the hint for one of the dashboard's own keys, or nothing
// when key is "" because nothing is bound to it.
func (m *model[S]) addKeyHint(hints []panel.Hint, key, label string, st lipgloss.Style, prio int) []panel.Hint {
	if key == "" {
		return hints
	}
	return append(hints, m.hint(key, label, st, prio))
}

// toneHint turns a public [Hint] into a footer hint in the theme's colours.
func (m *model[S]) toneHint(h Hint) panel.Hint {
	prio := h.Prio
	if prio == 0 {
		prio = 30
	}
	hint := m.hint(h.Key, h.Label, h.Tone.style(m.th), prio)
	hint.Tinted = h.Tone != ToneDefault
	return hint
}

// shortcutHint is the footer hint of a shortcut.
func (m *model[S]) shortcutHint(s Shortcut[S]) panel.Hint {
	k := s.Display
	if k == "" {
		k = s.Key
	}
	return m.toneHint(Hint{Key: k, Label: s.Label, Tone: s.Tone, Prio: s.Prio})
}

// autoHints builds the footer hint strip from what the current page offers.
func (m *model[S]) autoHints() []panel.Hint {
	th, k := m.th, m.d.keys
	hints := m.navHints(m.menus())
	if n := len(m.d.pages); n > 1 {
		hints = m.addKeyHint(hints, m.keyLabel(k.NextPage), fmt.Sprintf("Page %d/%d", (m.page+1)%n+1, n), th.Key, 70)
	}
	for _, o := range m.d.reg.options {
		if o.hot.Key != "" && o.hot.Hint != "" {
			hints = append(hints, m.toneHint(Hint{Key: cmp.Or(o.hot.Display, o.hot.Key), Label: o.hot.Hint, Tone: o.hot.Tone, Prio: 40}))
		}
	}
	for _, s := range m.d.reg.shortcuts {
		if s.Label != "" { // pages-scope and everywhere-scope shortcuts both work here
			hints = append(hints, m.shortcutHint(s))
		}
	}
	hints = m.addKeyHint(hints, m.pairLabel(k.Faster, k.Slower), "Rate", th.Key, 35)
	return m.addKeyHint(hints, m.keyLabel(k.Quit), "Quit", th.Red, 1000)
}

// navHints are the footer hints for moving through menus.
func (m *model[S]) navHints(menus [][]Option[S]) []panel.Hint {
	th, k := m.th, m.d.keys
	var hints []panel.Hint
	if len(menus) >= 1 {
		hints = m.addKeyHint(hints, m.pairLabel(k.Up, k.Down), "Move", th.Key, 60)
		hints = m.addKeyHint(hints, m.keyLabel(k.Select), "Open", th.Key, 55)
	}
	if len(menus) >= 2 {
		hints = m.addKeyHint(hints, m.pairLabel(k.Left, k.Right), "Panel", th.Key, 50)
	}
	return hints
}

// menuHints are a sub-page's footer hints: moving through its menus, and the
// hotkeys its rows advertise.
func (m *model[S]) menuHints(menus [][]Option[S]) []panel.Hint {
	hints := m.navHints(menus)
	for _, menu := range menus {
		for _, o := range menu {
			if o.hot.Key != "" && o.hot.Hint != "" {
				hints = append(hints, m.toneHint(Hint{Key: cmp.Or(o.hot.Display, o.hot.Key), Label: o.hot.Hint, Tone: o.hot.Tone, Prio: 40}))
			}
		}
	}
	return hints
}

// renderPage draws a page's panels into body rows, inset by the page-to-section
// gap and separated by the section gap.
func (m *model[S]) renderPage(p pageDef[S], cols, body int) []string {
	if m.useFallback(p.page, cols, body) {
		return m.fallbackPanel(p.page, cols, body)
	}
	if len(p.panels) == 0 {
		return panel.Blank(cols, body)
	}
	sp := m.spacing
	return layout.Inset(cols, body, sp.PageSection, layout.MinCols, 5, func(w, h int) []string {
		return layout.Arrange(m.layoutPanels(p), p.page.Layout, sp.Section, w, h)
	})
}

// layoutPanels adapts a page's panels for the layout engine.
func (m *model[S]) layoutPanels(p pageDef[S]) []layout.Panel {
	sp := m.spacing
	out := make([]layout.Panel, len(p.panels))
	inter := 0
	for i := range p.panels {
		def := p.panels[i]
		if wd := def.widget; wd != nil {
			var fields []panel.Field
			if wd.Fields != nil { // once a frame: the panel is as tall as what it draws
				fields = wd.Fields(m.ctx)
			}
			out[i] = layout.Panel{
				Want: func(int) int { return widgetRows(*wd, len(fields)) },
				Draw: func(w, h int) []string { return m.widgetPanel(*wd, fields, w, h) },
			}
			continue
		}
		idx := -1
		if len(def.opts) > 0 {
			idx = inter
			inter++
		}
		out[i] = layout.Panel{
			Want: func(int) int { return len(def.opts) + 2 + 2*sp.SectionOption },
			Draw: func(w, h int) []string { return m.sectionPanel(def, idx, w, h) },
		}
	}
	return out
}

// widgetRows is the height a widget with that many fields asks for, borders included.
func widgetRows[S any](wd Widget[S], fields int) int {
	switch {
	case wd.MinHeight > 0:
		return wd.MinHeight
	case wd.Render == nil:
		return fields + 2
	}
	return max(layoutMinHeight, fields+2)
}

// widgetPanel draws a widget and its fields into a w x h panel.
func (m *model[S]) widgetPanel(wd Widget[S], fields []panel.Field, w, h int) []string {
	badge := ""
	if wd.Badge != nil {
		badge = wd.Badge(m.ctx)
	}
	inner := Size{Cols: max(w-4, 0), Rows: max(h-2, 0)}
	rows := panel.Fields(m.th, inner.Cols, fields...)
	inner.Rows = max(inner.Rows-len(rows), 0)
	if wd.Render != nil && (inner.Rows > 0 || len(rows) == 0) {
		rows = append(rows, wd.Render(m.ctx, inner)...)
	}
	return panel.Panel(m.th, wd.Title, badge, wd.Subtitle, w, h, rows)
}

// sectionPanel draws a section with its options into a w x h panel. inter is
// the section's index among the page's menus, or -1 when it has no options.
func (m *model[S]) sectionPanel(def panelDef[S], inter, w, h int) []string {
	spec := def.sec
	var badge string
	switch {
	case spec.badge != nil:
		badge = spec.badge(m.ctx)
	default:
		noun := spec.noun
		if noun == "" {
			noun = "option"
		}
		n := len(def.opts)
		if n != 1 {
			noun += "s"
		}
		badge = m.th.Muted.Render(fmt.Sprintf("[%d %s]", n, noun))
	}
	body := m.menuBody(def.opts, inter, w-4, h-2, true)
	return panel.Panel(m.th, spec.title, badge, spec.subtitle, w, h, body)
}

// menuBody lays options out as body rows: one per row where they fit, two
// columns where that is the only way to show them all (unless oneCol), and a
// window around the cursor when even that is not enough. It insets the rows by
// the section-to-option gap on every side.
func (m *model[S]) menuBody(opts []Option[S], inter, w, h int, oneCol bool) []string {
	if len(opts) == 0 || w <= 0 || h <= 0 {
		return nil
	}
	gap := m.spacing.SectionOption
	return layout.Inset(w, h, gap, 16, 1, func(iw, ih int) []string {
		numW, labelW := numTagWidth(opts), labelWidth(opts)
		selected := func(i int) bool { return inter == m.sect && i == m.cursorAt() }

		if !oneCol && iw >= layout.MenuTwoColCols-4 && len(opts) > ih && (len(opts)+1)/2 <= ih {
			half := (len(opts) + 1) / 2
			colW := (iw - menuColumnGap) / 2
			rightW := iw - menuColumnGap - colW
			lines := make([]string, 0, half)
			for r := range half {
				left := m.menuRow(opts[r], colW, numW, labelW, selected(r))
				right := strings.Repeat(" ", max(rightW, 0))
				if j := r + half; j < len(opts) {
					right = m.menuRow(opts[j], rightW, numW, labelW, selected(j))
				}
				lines = append(lines, left+m.th.Border.Render(" │ ")+right)
			}
			return lines
		}

		start := 0
		shown := opts
		if len(opts) > ih {
			if inter == m.sect {
				start = min(max(m.cursorAt()-ih/2, 0), len(opts)-ih)
			}
			shown = opts[start : start+ih]
		}
		lines := make([]string, 0, len(shown))
		for i, o := range shown {
			lines = append(lines, m.menuRow(o, iw, numW, labelW, selected(start+i)))
		}
		return lines
	})
}

// numTagWidth is the width of the widest "[n]" among the options, so every
// label starts in the same column.
func numTagWidth[S any](opts []Option[S]) int {
	w := 3
	for _, o := range opts {
		w = max(w, len(strconv.Itoa(o.number))+2)
	}
	return w
}

// labelWidth is the width of the longest label, which is the column every
// badge starts at.
func labelWidth[S any](opts []Option[S]) int {
	w := 0
	for _, o := range opts {
		w = max(w, text.Width(optionText(o)))
	}
	return w
}

// optionText is the label as drawn, with the hotkey after it: "Open Logs (l)".
func optionText[S any](o Option[S]) string {
	if o.hot.Key == "" {
		return o.Label
	}
	return o.Label + " (" + hotkeyText(o) + ")"
}

// hotkeyText is how the option's hotkey is written.
func hotkeyText[S any](o Option[S]) string {
	if o.hot.Display != "" {
		return o.hot.Display
	}
	return o.hot.Key
}

// statusCells is how much of a status is kept at the cost of the label, but never more than
// half the row: enough for "[✗ Not set]". A longer text is cut short before the label is.
const statusCells = 12

// rowBadge is what stands after the label of o in a row with room cells after its
// number: how far the row's own task is, or else its Badge, its Status or its Note.
func (m *model[S]) rowBadge(o Option[S], room int) string {
	if pct, known := m.progress(m.rowOf(o)); known {
		return m.th.Cyan.Render(fmt.Sprintf("[%.0f%%]", pct))
	}
	switch {
	case o.Badge != nil:
		badge := o.Badge(m.ctx)
		if o.Status == nil || badge != m.ctx.StatusBadge(o.Status(m.state)) {
			return badge
		}
		fallthrough // it is the Status, which can be cut short
	case o.Status != nil:
		if !m.ready && m.d.cfg.Poll != nil {
			return "" // nobody has looked yet
		}
		beside := room - text.Width(optionText(o)) - 1
		return o.Status(m.state).badge(m.th, max(beside, min(statusCells, room/2)))
	case o.Note != "":
		return m.th.Muted.Render("[" + o.Note + "]")
	}
	return ""
}

// menuRow draws one option w cells wide: the cursor, the number, the label, and
// the option's badge one space after the longest label. While a task the row
// started is running, a spinner takes the blank between the cursor and the
// number, so nothing else in the row moves.
func (m *model[S]) menuRow(o Option[S], w, numW, labelW int, selected bool) string {
	if w <= 0 {
		return ""
	}
	th := m.th
	mark, gap := " ", " "
	if selected {
		mark = th.Key.Render(th.Pointer())
	}
	if m.busy(m.rowOf(o)) {
		gap = th.Green.Render(text.Fit(th.Spinner(m.ticks), 1))
	}
	head := mark + gap + th.Key.Render(text.Pad(fmt.Sprintf("[%d]", o.number), numW)) + " "
	avail := w - text.Width(head)
	if avail <= 0 {
		return text.Fit(head, w)
	}
	label := func(width int) string {
		txt := optionText(o)
		if o.hot.Key != "" && o.hot.Tone != ToneDefault && !selected && text.Width(txt) <= width {
			// Colour the "(key)" part; a label that must be truncated stays plain.
			txt = o.Label + " " + o.hot.Tone.style(th).Render("("+hotkeyText(o)+")")
		}
		s := text.Pad(th.Trunc(txt, width), width)
		if selected {
			return th.White.Render(s)
		}
		return s
	}
	badge := m.rowBadge(o, avail)
	bw := text.Width(badge)
	if badge == "" || bw+2 > avail {
		return text.Fit(head+label(avail), w)
	}
	col := min(max(labelW, 1), avail-bw-1)
	return text.Fit(head+label(col)+" "+badge, w)
}

// useFallback reports whether page p, drawn into a cols x body area, is shown
// as its compact fallback.
func (m *model[S]) useFallback(p Page[S], cols, body int) bool {
	if p.Fallback == nil {
		return false
	}
	if p.FallbackWhen != nil {
		return p.FallbackWhen(Size{Cols: cols, Rows: body})
	}
	return (p.FallbackBelow.Cols > 0 && cols < p.FallbackBelow.Cols) ||
		(p.FallbackBelow.Rows > 0 && body < p.FallbackBelow.Rows)
}

// pageFallback reports whether page idx is shown as its fallback at the
// current terminal size, by the same arithmetic dashScreen uses.
func (m *model[S]) pageFallback(idx int) bool {
	w, h := layout.InsetSize(m.cols, m.rows, m.spacing.TerminalPage, layout.MinCols, layout.MinRows)
	return m.useFallback(m.d.pages[idx].page, w, max(h-3, 1))
}

// subFallback reports whether the sub-page that view v draws is shown as its
// fallback at the current terminal size, by the same arithmetic viewScreen
// uses.
func (m *model[S]) subFallback(v View[S]) bool {
	return m.useFallback(v.sub.page, m.cols, max(m.rows-2, 1))
}

// fallbackPanel draws a page's Fallback rows in a panel titled with the page.
func (m *model[S]) fallbackPanel(p Page[S], cols, body int) []string {
	badge := ""
	if p.Badge != nil {
		badge = p.Badge(m.ctx)
	}
	inner := Size{Cols: max(cols-4, 0), Rows: max(body-2, 0)}
	return panel.Panel(m.th, p.Title, badge, "", cols, body, p.Fallback(m.ctx, inner))
}
