package dashygotui

import (
	"cmp"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/layout"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// viewKey handles a key press in a full-screen view: the view's own keys first,
// then Back (Esc/b and q), the shared menu navigation. Quit only leaves a
// dashboard tab page; here q backs out like Esc.
func (m *model[S]) viewKey(msg tea.KeyPressMsg) tea.Cmd {
	v := m.d.views[m.view]
	at := m.viewSpot()
	if v.Keys != nil && (at == nil || !at.find.Typing()) {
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
	if at != nil && m.finds(at, msg) {
		return nil
	}
	if key.Matches(msg, k.Back) || key.Matches(msg, k.Quit) {
		m.back()
		return nil
	}
	if cmd, ok := m.navKey(msg); ok {
		return cmd
	}
	m.unusedKey(msg)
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
		var pos scroll.Pos
		if v.Scroll {
			lines, scrollable = m.scrollContent(v, inner.Cols, inner.Rows)
			pos = m.viewPos(v, len(lines), inner.Rows)
			lines = lines[pos.At : pos.At+pos.Shown]
		} else {
			lines = v.Body(m.ctx, inner)
		}
		switch {
		case v.Panel != nil:
			lines = m.viewPanel(v, cols, body, lines, pos)
		case scrollable:
			lines = m.withBar(lines, cols, pos)
		}
	}

	segs := []panel.Segment{
		{Text: th.White.Render(m.title()), Prio: 100},
		{Text: th.Title.Render(v.Title), Prio: 90},
	}
	if v.sub != nil && v.Table == nil && v.Badge != nil { // a sub-page shows its badge beside its title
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
	hints = append(hints, m.viewHints()...)
	for _, s := range m.d.reg.shortcuts {
		if s.Scope == ScopeEverywhere && s.Label != "" {
			hints = append(hints, m.shortcutHint(s))
		}
	}
	if at := m.viewSpot(); at != nil && at.find.Active() { // then Esc leads back
		hints = append(hints, m.hint("Esc", "Show all", th.Key, wayOutPrio))
	} else {
		hints = m.addKeyHint(hints, m.backLabel(hints), "Back", th.Key, wayOutPrio)
	}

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

// viewPanel frames a view's body rows in its panel. pos is which rows of the body
// they are.
func (m *model[S]) viewPanel(v View[S], cols, body int, rows []string, pos scroll.Pos) []string {
	p := v.Panel
	badge := ""
	switch {
	case p.Badge != nil:
		badge = p.Badge(m.ctx)
	case v.Badge != nil:
		badge = v.Badge(m.ctx)
	}
	return scroll.Box{Title: cmp.Or(p.Title, v.Title), Badge: badge, Note: p.Subtitle, Body: rows, Pos: pos}.Draw(m.th, cols, body)
}

// withBar draws the scroll bar of a view without a panel, in a column of its own.
func (m *model[S]) withBar(rows []string, cols int, pos scroll.Pos) []string {
	edge := m.th.Border.Render("│")
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = text.Fit(row, cols-1) + edge
	}
	scroll.Bar(m.th, out, pos)
	return out
}

// builtBody is a scrolling view's body as Update last built it.
type builtBody struct {
	view  string
	size  Size
	lines []string
	bar   bool
}

// scrollContent runs a scrolling view's Body. It is given the full width. bar is
// true when the result does not fit in body rows. The scroll bar is in the border of
// the view's panel; without one Body is run again one column narrower, to leave it room.
//
// A body that Update has built for this size is used instead, until the next
// message. Drawing only reads it: the model is changed by Update alone.
func (m *model[S]) scrollContent(v View[S], cols, body int) (lines []string, bar bool) {
	size := Size{Cols: cols, Rows: body}
	if b := m.built; b != nil && b.view == v.ID && b.size == size {
		return b.lines, b.bar
	}
	lines = v.Body(m.ctx, size)
	switch {
	case len(lines) <= body || cols < 2:
		return lines, false
	case v.Panel != nil:
		return lines, true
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

// viewPos is which rows are on screen of a scrolling body that has so many in all, where
// there is room for body of them. The offset of a Tail view counts back from the end.
func (m *model[S]) viewPos(v View[S], total, body int) scroll.Pos {
	if v.Tail {
		return scroll.From(total-body-m.viewScroll, total, body)
	}
	return scroll.From(m.viewScroll, total, body)
}

// scrollViewKey scrolls the open view and reports whether it used the key.
func (m *model[S]) scrollViewKey(v View[S], msg tea.KeyPressMsg) bool {
	move := m.d.keys.move(msg)
	if move == scroll.None {
		return false // before the body is built: the key may go on to change it
	}
	lines, _, rows := m.buildBody(v)
	pos := m.viewPos(v, len(lines), rows)
	m.viewScroll = pos.Scroll(move)
	if v.Tail {
		m.viewScroll = pos.Total - pos.Shown - m.viewScroll
	}
	return true
}

// move is the movement that a key press stands for, or scroll.None.
func (k KeyMap) move(msg tea.KeyPressMsg) scroll.Key {
	for i, b := range []key.Binding{k.Up, k.Down, k.PageUp, k.PageDown, k.Home, k.End} {
		if key.Matches(msg, b) {
			return scroll.Up + scroll.Key(i)
		}
	}
	return scroll.None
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
