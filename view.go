package dashygotui

import (
	"cmp"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/layout"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// viewKey handles a key press in a full-screen view: the view's own keys first,
// then Back (Esc/b and q), the shared menu navigation. Quit only leaves a
// dashboard tab page; here q backs out like Esc.
func (m *model[S]) viewKey(msg tea.KeyPressMsg) tea.Cmd {
	v := m.d.views[m.view]
	if v.Keys != nil {
		if cmd, handled := v.Keys(m.ctx, msg); handled {
			return cmd
		}
	}
	if v.sub != nil {
		name := strings.ToLower(msg.String())
		for _, menu := range m.menus() {
			for _, o := range menu {
				if o.hot.Key != "" && o.hot.Key == name {
					m.digits = ""
					return m.runRow(o)
				}
			}
		}
	}
	k := m.d.keys
	if v.Scroll && m.scrollViewKey(v, msg) {
		return nil
	}
	if key.Matches(msg, k.Back) || key.Matches(msg, k.Quit) {
		m.back()
		return nil
	}
	if cmd, ok := m.navKey(msg); ok {
		return cmd
	}
	m.unusedKey(strings.ToLower(msg.String()))
	return nil
}

// viewScreen draws a full-screen view: header, body, footer. The body is the
// view's own Body, or the panels of a sub-page.
func (m *model[S]) viewScreen(cols, rows int) []string {
	v := m.d.views[m.view]
	th := m.th
	body := max(rows-2, 1) // header and footer

	var lines []string
	scrollable := false
	switch {
	case v.sub != nil:
		lines = m.renderPage(*v.sub, cols, body)
	default:
		inner := m.bodySize(v, cols, rows)
		var rowsOut []string
		pos := ""
		if v.Scroll {
			all, bar := m.scrollContent(v, inner.Cols, inner.Rows)
			scrollable = bar
			rowsOut = m.scrollWindow(v, all, inner.Cols, inner.Rows, bar)
			if bar {
				off := m.topOffset(v, len(all), inner.Rows)
				pos = fmt.Sprintf("rows %d-%d of %d", off+1, off+inner.Rows, len(all))
			}
		} else {
			rowsOut = v.Body(m.ctx, inner)
		}
		lines = rowsOut
		if v.Panel != nil {
			lines = m.viewPanel(v, cols, body, rowsOut, pos)
		}
	}

	segs := []panel.Segment{
		{Text: th.White.Render(m.title()), Prio: 100},
		{Text: th.Title.Render(v.Title), Prio: 90},
	}
	if v.sub != nil && v.Badge != nil { // a sub-page shows its badge beside its title
		if b := v.Badge(m.ctx); b != "" {
			segs = append(segs, panel.Segment{Text: b, Prio: 85})
		}
	}
	if v.Tag != nil {
		if tag := v.Tag(m.ctx); tag != "" {
			segs = append(segs, panel.Segment{Text: th.Muted.Render(tag), Prio: 50})
		}
	}
	if v.Header != nil {
		segs = append(segs, v.Header(m.ctx)...)
	}
	segs = append(segs, panel.Segment{Text: th.Muted.Render(m.clock()), Prio: 40})
	var hints []panel.Hint
	if v.sub != nil {
		hints = append(hints, m.menuHints(m.menus())...)
	}
	if scrollable {
		hints = m.addKeyHint(hints, m.pairLabel(m.d.keys.Up, m.d.keys.Down), "Scroll", th.Key, 60)
		if v.Tail && m.viewScroll > 0 {
			hints = m.addKeyHint(hints, m.keyLabel(m.d.keys.End), "Live", th.Key, 58)
		}
	}
	if v.Hints != nil {
		for _, h := range v.Hints(m.ctx) {
			hints = append(hints, m.toneHint(h))
		}
	}
	for _, s := range m.d.reg.shortcuts {
		if s.Scope == ScopeEverywhere && s.Label != "" {
			hints = append(hints, m.shortcutHint(s))
		}
	}
	hints = m.addKeyHint(hints, m.backLabel(), "Back", th.Key, 1000)

	mode := cmp.Or(v.Mode, strings.ToUpper(v.Title))
	out := append([]string{panel.Header(th, segs, cols)}, panel.Frame(lines, cols, body)...)
	return append(out, m.footer(cols, mode, hints))
}

// bodySize is the size a view's Body is given: the whole body area, or the
// inside of its panel.
func (m *model[S]) bodySize(v View[S], cols, rows int) Size {
	body := max(rows-2, 1) // header and footer
	if v.Panel != nil {
		return Size{Cols: max(cols-4, 1), Rows: max(body-2, 1)}
	}
	return Size{Cols: cols, Rows: body}
}

// viewPanel frames a view's body rows in its panel. pos is the scroll position
// shown after the panel's subtitle, if any.
func (m *model[S]) viewPanel(v View[S], cols, body int, rows []string, pos string) []string {
	p := v.Panel
	badge := ""
	switch {
	case p.Badge != nil:
		badge = p.Badge(m.ctx)
	case v.Badge != nil:
		badge = v.Badge(m.ctx)
	}
	sub := p.Subtitle
	if pos != "" {
		sub = strings.TrimSpace(strings.Join([]string{sub, pos}, " "+m.th.G.Sep+" "))
		sub = strings.TrimPrefix(sub, m.th.G.Sep+" ") // no subtitle: just the position
	}
	return panel.Panel(m.th, cmp.Or(p.Title, v.Title), badge, sub, cols, body, rows)
}

// builtBody is a scrolling view's body as Update last built it.
type builtBody struct {
	view  string
	size  Size
	lines []string
	bar   bool
}

// scrollContent runs a scrolling view's Body. It is given the full width; when
// the result does not fit in body rows it is run again one column narrower,
// leaving room for the scroll bar, and bar is true.
//
// A body that Update has built for this size is used instead, until the next
// message. Drawing only reads it: the model is changed by Update alone.
func (m *model[S]) scrollContent(v View[S], cols, body int) (lines []string, bar bool) {
	size := Size{Cols: cols, Rows: body}
	if b := m.built; b != nil && b.view == v.ID && b.size == size {
		return b.lines, b.bar
	}
	lines = v.Body(m.ctx, size)
	if len(lines) <= body || cols < 2 {
		return lines, false
	}
	return v.Body(m.ctx, Size{Cols: cols - 1, Rows: body}), true
}

// buildBody is scrollContent at the terminal's size, kept for drawing until the
// next message. Call it from Update, and only once the application's own handlers have
// run: they may change what Body returns.
func (m *model[S]) buildBody(v View[S]) (lines []string, bar bool, rows int) {
	size := m.bodySize(v, m.cols, m.rows)
	lines, bar = m.scrollContent(v, size.Cols, size.Rows)
	m.built = &builtBody{view: v.ID, size: size, lines: lines, bar: bar}
	return lines, bar, size.Rows
}

// scrollMax is the furthest a scrolling view can be scrolled at this size.
func (m *model[S]) scrollMax(v View[S]) int {
	lines, bar, rows := m.buildBody(v)
	if !bar {
		return 0
	}
	return max(len(lines)-rows, 0)
}

// scrollWindow cuts the visible rows out of a scrolling body and, when there
// is more than fits, draws the scroll bar down the right-hand edge.
func (m *model[S]) scrollWindow(v View[S], all []string, cols, body int, bar bool) []string {
	if !bar {
		return all
	}
	th := m.th
	total := len(all)
	off := m.topOffset(v, total, body)
	thumb := min(max(body*body/total, 1), body)
	top := 0
	if total > body {
		top = off * (body - thumb) / (total - body)
	}
	out := make([]string, body)
	for i := range body {
		cell := th.Border.Render("│")
		if i >= top && i < top+thumb {
			cell = th.Key.Render(th.G.MeterFill)
		}
		out[i] = text.Pad(text.Fit(all[off+i], cols-1), cols-1) + cell
	}
	return out
}

// scrollViewKey scrolls the open view and reports whether it used the key.
func (m *model[S]) scrollViewKey(v View[S], msg tea.KeyPressMsg) bool {
	k := m.d.keys
	if !key.Matches(msg, k.Up, k.Down, k.PageUp, k.PageDown, k.Home, k.End) {
		return false // before the body is built: the key may go on to change it
	}
	limit := m.scrollMax(v)
	page := max(m.bodySize(v, m.cols, m.rows).Rows-1, 1)
	// toward is the sign of "further along the content"; in a Tail view the
	// offset counts back from the bottom, so down means a smaller offset.
	toward := 1
	if v.Tail {
		toward = -1
	}
	switch {
	case key.Matches(msg, k.Up):
		m.viewScroll -= toward
	case key.Matches(msg, k.Down):
		m.viewScroll += toward
	case key.Matches(msg, k.PageUp):
		m.viewScroll -= toward * page
	case key.Matches(msg, k.PageDown):
		m.viewScroll += toward * page
	case key.Matches(msg, k.Home): // the start of the content
		m.viewScroll = 0
		if v.Tail {
			m.viewScroll = limit
		}
	case key.Matches(msg, k.End): // the end of the content
		m.viewScroll = limit
		if v.Tail {
			m.viewScroll = 0
		}
	}
	m.viewScroll = min(max(m.viewScroll, 0), limit)
	return true
}

// topOffset is how many rows of a total-row body are cut off the top.
func (m *model[S]) topOffset(v View[S], total, body int) int {
	furthest := max(total-body, 0)
	off := min(max(m.viewScroll, 0), furthest)
	if v.Tail {
		return furthest - off
	}
	return off
}

// holdTail keeps a Tail view that has been scrolled back where it is while rows
// are appended, by growing its offset from the bottom by the rows added. It
// runs after every message, and only does anything for such a view.
func (m *model[S]) holdTail() {
	if m.view == "" {
		return
	}
	v := m.d.views[m.view]
	if !v.Tail || !v.Scroll || v.Body == nil || m.cols < layout.MinCols || m.rows < layout.MinRows {
		return
	}
	lines, _, _ := m.buildBody(v)
	added := len(lines) - m.viewTotal
	if v.Appended != nil {
		seq := v.Appended(m.ctx)
		added = seq - m.viewSeq
		m.viewSeq = seq
	}
	if m.viewScroll > 0 && m.viewTotal > 0 && added > 0 {
		m.viewScroll += added
	}
	m.viewTotal = len(lines)
}
