package dashygotui

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/place"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/layout"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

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
// carry no numbers: a typed digit jumps to a row, not to a tab. Where there is little room the
// key for the next page comes before the badge of this one, and this tab before those left of it.
func (m *model[S]) tabBar(cols int) string {
	th, tabs, hint := m.th, m.tabs(cols, true), ""
	bar := func(tabs []string) string { return " " + strings.Join(tabs, th.Border.Render(" │ ")) }
	if next := m.keyLabel(m.d.keys.NextPage); next != "" && len(tabs) > 1 {
		key := " " + th.Key.Render("["+next+"]") + " "
		if hint = key + th.Muted.Render("Next Page") + " "; text.Width(bar(tabs)+hint) >= cols {
			hint = key
		}
		if text.Width(bar(tabs)+hint) > cols {
			tabs = m.tabs(cols, false)
		}
	}
	room := cols - text.Width(hint)
	for at := m.page; at > 0 && text.Width(bar(tabs[:at+1])) > room; at-- {
		tabs = tabs[1:]
	}
	if len(m.popups) > 0 || m.asks() {
		hint = "" // the key does nothing now
	}
	return text.Pad(th.Fit(bar(tabs), room)+hint, cols)
}

// tabs are the names of the pages as the tab bar has them, the one on screen with its badge if
// that is asked for.
func (m *model[S]) tabs(cols int, badge bool) []string {
	th, out := m.th, make([]string, len(m.d.pages))
	for i, p := range m.d.pages {
		out[i] = th.Muted.Render(m.tabLabel(p.page, cols, false))
		if i == m.page {
			out[i] = th.Border.Render("[") + th.Green.Render(th.G.Bullet) + " " + th.Title.Render(m.tabLabel(p.page, cols, badge)) + th.Border.Render("]")
		}
	}
	return out
}

// tabLabel is the tab's text at this width: shorter titles on narrower
// terminals, and the badge if that is asked for.
func (m *model[S]) tabLabel(p Page[S], cols int, badge bool) string {
	base := p.Title
	switch {
	case cols < 75 && p.TinyTitle != "":
		base = p.TinyTitle
	case cols < 100 && p.ShortTitle != "":
		base = p.ShortTitle
	}
	if badge && p.Badge != nil {
		if b := p.Badge(m.ctx); b != "" {
			return base + " " + b
		}
	}
	return base
}

// footer is the bottom row: a live spinner, the key hints (or the latest
// message, which takes their place), how many errors nobody has seen, and the number being
// typed. hints are those of the page or view, which do nothing while a pop-up is open.
func (m *model[S]) footer(cols int, mode string, hints []panel.Hint) string {
	th, right := m.th, m.unseenMark(hints, cols)
	if len(m.popups) > 0 {
		hints = m.anywhereHints()
	} else {
		hints = m.withWays(hints)
	}
	if m.digits != "" {
		right += th.Key.Render("Row "+m.digits) + " "
	}
	left := " " + th.Green.Render(th.Spinner(m.ticks)) + " " + th.White.Render(th.Trunc(mode, cols-modeRest(hints)-text.Width(right)))
	if m.stateErr != nil { // the data on screen is from before the failing poll
		left = " " + th.Red.Render(th.G.Cross+" STALE")
	}
	if m.asks() {
		hints = nil // the keys do nothing but answer
	}
	budget := cols - text.Width(left) - text.Width(right) - 3
	body := m.fitHints(hints, budget)
	rest := "" // the key that shows all of a message, where it is cut off and there is room to say so
	if key := m.offered(m.d.keys.Messages, hints); m.flashID != 0 && text.Width(m.flash) > budget && right == "" && len(m.popups) == 0 && !m.asks() && key != "" {
		rest = " " + th.Key.Render("["+key+"]") + " Read all"
	}
	if budget-text.Width(rest) < 20 {
		rest = ""
	}
	if m.flash != "" {
		style := th.Mint
		if m.flashBad {
			style = th.Amber
		}
		body = style.Render(th.Trunc(m.flash, max(budget-text.Width(rest), 0))) + rest
	}
	row := left + th.Border.Render(" │ ") + body
	return text.Fit(text.Pad(row, cols-text.Width(right))+right, cols)
}

// The priorities of the library's hints that matter for the order in which they go where there
// is no room. The help stays longer than moving and opening, which people try by themselves,
// and goes before what a view gives more than this to: its own keys for what it is about.
const (
	helpLabel  = "Help"
	helpPrio   = 61
	wayOutPrio = 1000 // Back and Quit
)

// withWays adds the hints of [model.wayKeys] to those of the page or view on screen, before
// the way out.
func (m *model[S]) withWays(hints []panel.Hint) []panel.Hint {
	out := slices.Clone(hints)
	last := slices.IndexFunc(out, func(h panel.Hint) bool { return h.Prio >= wayOutPrio })
	if last < 0 {
		last = len(out)
	}
	for _, w := range m.wayKeys() { // each before the one before it: the help stands next to the way out
		if k := m.offered(w.keys, hints); k != "" && w.label != "" {
			out = slices.Insert(out, last, m.hint(k, w.label, m.th.Key, w.prio))
		}
	}
	return out
}

// fitHints draws those of hints that room cells are enough for, the most important ones. The
// help is always among them, so that whoever misses a key finds it. Where there is no room for
// it beside what is more important, "[?] Help" becomes "[?]", and then "[Esc/b/q] Back" becomes
// "[Esc] Back". Hints with a priority below 0 are for the help screen only.
func (m *model[S]) fitHints(hints []panel.Hint, room int) string {
	hints = slices.DeleteFunc(slices.Clone(hints), func(h panel.Hint) bool { return h.Prio < 0 })
	tight := func() bool { return hintCols(hints, helpPrio) > room }
	for i, h := range hints { // in this order: the help stands before the way out
		first, _, more := strings.Cut(h.Key, "/")
		switch {
		case !tight():
		case h.Label == helpLabel && h.Prio == helpPrio:
			hints[i].Label, hints[i].Prio = "", wayOutPrio-1
		case h.Prio == wayOutPrio && more && first != "":
			hints[i].Key = first
		}
	}
	return panel.FitHints(m.th, hints, room)
}

// modeRest is how much of the footer is not for the name of the screen, which the header says
// as well: the help and the way out need their place.
func modeRest(hints []panel.Hint) int {
	const frame, help = 6, 4 // what stands around the name, and "[?] "
	return frame + help + hintCols(hints, wayOutPrio)
}

// hintCols is how many cells [panel.FitHints] needs for those of hints with at least that
// priority.
func hintCols(hints []panel.Hint, prio int) int {
	n := 0
	for _, h := range hints {
		if h.Prio >= prio {
			n += len("[] ") + text.Width(h.Key)
			if h.Label != "" {
				n += len(" ") + text.Width(h.Label)
			}
		}
	}
	return max(n-1, 0)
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
// the first bound to Quit. More would crowd the hint out of a narrow footer. One that the
// view has for something else, as its hints say, is not among them.
func (m *model[S]) backLabel(hints []panel.Hint) string {
	free := func(b key.Binding) []string {
		return slices.DeleteFunc(keylabel.Keys(b), func(name string) bool {
			return m.hinted(name, hints, true) || m.hinted(name, hints, false)
		})
	}
	names := free(m.d.keys.Back)
	names = names[:min(len(names), 2)]
	if quit := keylabel.First(free(m.d.keys.Quit), ""); quit != "" && !slices.Contains(names, quit) {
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
	hints := m.navHints()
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
	hints = m.addKeyHint(hints, m.pairLabel(k.Faster, k.Slower), "Rate", th.Key, 20) // the first to go: every key of the application says more
	return m.addKeyHint(hints, m.keyLabel(k.Quit), "Quit", th.Red, wayOutPrio)
}

// anywhereHints are the footer hints for the keys that work over a pop-up, which names its
// own: the shortcuts that work everywhere, and the key that quits from anywhere. Not that of
// a question which is open already: it would not open a second time.
func (m *model[S]) anywhereHints() []panel.Hint {
	var hints []panel.Hint
	offer := func(key string, h panel.Hint) {
		if h.Key != "" && !slices.ContainsFunc(m.popups, func(p *popup[S]) bool { return p.by.key == key }) {
			hints = append(hints, h)
		}
	}
	force := keylabel.First(keylabel.Keys(m.d.keys.Force), "")
	for _, s := range m.d.reg.shortcuts {
		if s.Scope != ScopeEverywhere {
			continue
		}
		if s.Label != "" {
			offer(s.Key, m.shortcutHint(s))
		}
		if s.Key == force {
			force = "" // the shortcut has taken it over
		}
	}
	offer(forceQuit, m.hint(keylabel.Glyph(m.th.G, force), "Quit", m.th.Red, wayOutPrio))
	return hints
}

// navHints are the footer hints for moving in the panel with the focus, and to the others in
// which the user can do something.
func (m *model[S]) navHints() []panel.Hint {
	th, k := m.th, m.d.keys
	var hints []panel.Hint
	l := m.list(m.sect)
	if m.count() > 0 {
		hints = m.addKeyHint(hints, m.pairLabel(k.Up, k.Down), "Move", th.Key, 60)
	}
	if m.count() > 0 && (l == nil || l.where().opens()) {
		hints = m.addKeyHint(hints, m.keyLabel(k.Select), "Open", th.Key, 55)
	}
	if p, ok := m.current(); ok && p.nextStop(m.sect, 1) != m.sect {
		hints = m.addKeyHint(hints, m.pairLabel(k.Left, k.Right), "Panel", th.Key, 50)
	}
	return hints
}

// menuHints are a sub-page's footer hints: moving through its menus, and the
// hotkeys its rows advertise.
func (m *model[S]) menuHints(menus [][]Option[S]) []panel.Hint {
	hints := m.navHints()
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
	return layout.Inset(cols, body, m.spacing.PageSection, layout.MinCols, minBody, func(w, h int) []string {
		pg := m.placePage(p, w, h)
		return pg.Draw(m.moreLine(p, pg, w))
	})
}

const (
	minBody   = 5 // the rows the panels of a page have at least, whatever the page gap
	panelNeed = 5 // the rows without which a panel is of no use: the borders and three of its own
)

// placePage says where the panels of p, the page on screen, are in w x h cells.
func (m *model[S]) placePage(p pageDef[S], w, h int) place.Page {
	focus := m.sect
	if m.given {
		focus = -1 // it does not hold the page
	}
	return place.Scroll(m.layoutPanels(p), place.Mode(p.page.Layout), m.spacing.Section, w, h, m.top, focus)
}

// sight is what the user sees of the page or window on screen.
type sight[S any] struct {
	pageDef[S]
	place.Page              // which panels are on screen, and how large
	rows       []scroll.Pos // which rows of each are; none of a panel that is not
}

// look says what is where on the page or window on screen, as it would be drawn now. It is
// false when there are no panels on screen. It asks the widgets for their Fields as a frame
// does, but draws nothing.
func (m *model[S]) look() (s sight[S], ok bool) {
	if m.cols < layout.MinCols || m.rows < layout.MinRows {
		return s, false
	}
	if s.pageDef, ok = m.current(); !ok || len(s.panels) == 0 {
		return s, false
	}
	w, h := m.cols, m.rows-2 // as viewScreen
	if m.view == "" {        // as dashScreen
		w, h = layout.InsetSize(m.cols, m.rows, m.spacing.TerminalPage, layout.MinCols, layout.MinRows)
		h -= 3
	}
	w, h = layout.InsetSize(w, h, m.spacing.PageSection, layout.MinCols, minBody)
	s.Page = m.placePage(s.pageDef, w, h)
	s.rows = make([]scroll.Pos, len(s.panels))
	for i, d := range s.panels {
		if w, h := s.Size(i); h > 0 {
			s.rows[i] = m.menuRows(d, i, w, h)
		}
	}
	return s, true
}

// moreLine is the last row of a page that scrolls: how many panels are above and below what is
// on screen and which, the nearest first, and the keys that show them.
func (m *model[S]) moreLine(p pageDef[S], pg place.Page, w int) string {
	if !pg.Scrolls {
		return ""
	}
	const least = 27 // for "▲ 10 more │ ▼ 10 more"
	th, keys := m.th, ""
	if k := m.pairLabel(m.d.keys.PageUp, m.d.keys.PageDown); k != "" && text.Width(k)+4+least <= w && len(m.popups) == 0 {
		keys = " " + th.Key.Render("["+k+"]")
	}
	names := make([]string, len(p.panels))
	for i, d := range p.panels {
		names[i] = d.title()
	}
	part := func(arrow string, these []string, room int) string {
		if len(these) == 0 {
			return ""
		}
		head := fmt.Sprintf("%s %d more", arrow, len(these))
		s := th.Key.Render(head)
		if room -= text.Width(head) + 2; room > 5 { // less of a name says nothing
			s += th.Muted.Render(": " + th.Trunc(strings.Join(these, ", "), room))
		}
		return s
	}
	first, end := pg.Shown()
	above, below := names[:first], names[end:]
	slices.Reverse(above)
	room, sep := w-1-text.Width(keys), ""
	if len(above) > 0 && len(below) > 0 {
		sep = th.Border.Render(" │ ")
		room -= text.Width(sep)
	}
	// Each has half of the room, and what the other leaves of its own.
	down := part(th.G.Down, below, room)
	up := part(th.G.Up, above, max(room/2, room-text.Width(down)))
	down = part(th.G.Down, below, room-text.Width(up))
	return text.Pad(" "+up+sep+down, w-text.Width(keys)) + keys
}

// layoutPanels adapts a page's panels for the layout engine.
func (m *model[S]) layoutPanels(p pageDef[S]) []place.Panel {
	out := make([]place.Panel, len(p.panels))
	for i, def := range p.panels {
		if wd := def.widget; wd != nil {
			fields := m.fieldsOf(wd) // once a frame: the panel is as tall as what it draws
			if l := m.list(i); l != nil {
				out[i] = place.Panel{
					Need: tableNeed + len(fields),
					Wide: tableCols,
					Want: func(w int) int { return widgetRows(*wd, len(fields)+l.height(w-4)) },
					Draw: func(w, h int) []string { return m.tablePanel(*wd, i, fields, w, h) },
				}
				continue
			}
			out[i] = place.Panel{
				Need: panelNeed,
				Want: func(int) int { return widgetRows(*wd, len(fields)) },
				Draw: func(w, h int) []string { return m.widgetPanel(*wd, fields, w, h) },
			}
			continue
		}
		out[i] = place.Panel{
			Need: panelNeed,
			Want: func(int) int { return len(def.opts) + 2 + 2*m.spacing.SectionOption },
			Draw: func(w, h int) []string { return m.sectionPanel(def, i, w, h) },
		}
	}
	return out
}

// fieldsOf asks a widget for its fields.
func (m *model[S]) fieldsOf(wd *Widget[S]) []panel.Field {
	if wd.Fields == nil {
		return nil
	}
	return wd.Fields(m.ctx)
}

// widgetRows is the height a widget with that many fields, or rows of a table as well, asks
// for, borders included.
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
	return m.textPanel(wd.Title, badge, wd.Subtitle, w, h, rows)
}

// textPanel frames rows that the user can only read. When they do not all fit, the border says
// so; empty ones at the end are not missed.
func (m *model[S]) textPanel(title, badge, subtitle string, w, h int, rows []string) []string {
	room := max(h-2, 0)
	for len(rows) > room && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	pos := scroll.From(0, len(rows), room)
	return scroll.Box{Title: title, Badge: badge, Note: subtitle, Body: rows[:pos.Shown], Pos: pos}.Draw(m.th, w, h)
}

// sectionPanel draws a section with its options, panel i of its page, into a w x h panel.
func (m *model[S]) sectionPanel(def panelDef[S], i, w, h int) []string {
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
	pos := m.menuRows(def, i, w, h)
	body := layout.Inset(w-4, h-2, m.spacing.SectionOption, menuCols, menuLeast(def.opts), func(iw, ih int) []string {
		numW, labelW := numTagWidth(def.opts), labelWidth(def.opts)
		lines := make([]string, 0, pos.Shown)
		for n := pos.At; n < pos.At+pos.Shown; n++ {
			lines = append(lines, m.menuRow(def.opts[n], iw, numW, labelW, i == m.sect && n == m.cursorAt()))
		}
		if i == m.sect && len(def.opts) > 0 {
			lines = append(lines, m.rowHelp(def.opts[m.cursorAt()], iw, ih-len(lines))...)
		}
		return lines
	})
	return scroll.Box{Title: spec.title, Badge: badge, Note: spec.subtitle, Body: body, Pos: pos}.Draw(m.th, w, h)
}

// The rows of a panel keep this width, and so many of them their place, at the cost of the gap
// around them.
const menuCols = 16

func menuLeast[S any](opts []Option[S]) int { return min(len(opts), panelNeed-2) }

// menuRows is which rows of panel i, def, are on screen when it is w x h cells: those around the
// one that is highlighted, or was when the focus left it.
func (m *model[S]) menuRows(def panelDef[S], i, w, h int) (pos scroll.Pos) {
	if def.isTable() {
		_, pos, _ = m.tableRows(i, len(m.fieldsOf(def.widget)), h)
		return pos
	}
	_, room := layout.InsetSize(w-4, h-2, m.spacing.SectionOption, menuCols, menuLeast(def.opts))
	return scroll.Around(m.rowIn(i), len(def.opts), room)
}

// rowHelp says what o, the highlighted row, is for in the rows that its panel has left below
// the others: an empty one, and then all of its Help, or the first sentence where there is no
// room for more. Where there is none for that either it says nothing: a sentence without its end
// can say the opposite of what was meant, and the help screen has it whole.
func (m *model[S]) rowHelp(o Option[S], w, room int) []string {
	const indent, least = 2, 20 // in fewer cells than that, every line is a word or two
	if o.Help == "" || w-indent < least {
		return nil
	}
	all := text.OneLine(o.Help)
	for _, words := range []string{all, firstSentence(all)} {
		lines := text.Wrap(words, w-indent)
		if len(lines) < room {
			for i, l := range lines {
				lines[i] = strings.Repeat(" ", indent) + m.th.Muted.Render(l)
			}
			return append([]string{""}, lines...)
		}
	}
	return nil
}

// sentenceEnd is a full stop, a question mark or an exclamation mark with a space and a capital
// after it. That of a word with another stop in it, such as "e.g.", ends nothing.
var sentenceEnd = regexp.MustCompile(`(?:^| )[^ .]+[.!?]["')]*( )["'(]*\p{Lu}`)

// firstSentence is s to the end of its first sentence.
func firstSentence(s string) string {
	if at := sentenceEnd.FindStringSubmatchIndex(s); at != nil {
		return s[:at[2]]
	}
	return s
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

// badgeCells is how much of a badge is kept at the cost of the label, but never more than
// half the row: enough for "[✗ Not set]". A longer text is cut short before the label is, which
// says what the row is.
const badgeCells = 12

// rowBadge is what stands after the label of o in a row with room cells after its
// number: how far the row's own task is, or else its Badge, its Status or its Note.
func (m *model[S]) rowBadge(o Option[S], room int) string {
	if pct, known := m.progress(m.rowOf(o)); known {
		return m.th.Cyan.Render(fmt.Sprintf("[%.0f%%]", pct))
	}
	room = max(room-text.Width(optionText(o))-1, min(badgeCells, room/2))
	switch {
	case o.Badge != nil:
		badge := o.Badge(m.ctx)
		if o.Status == nil || badge != m.ctx.StatusBadge(o.Status(m.state)) {
			return m.cutBadge(badge, room)
		}
		fallthrough // it is the Status, which can be cut short
	case o.Status != nil:
		if !m.ready && m.d.cfg.Poll != nil {
			return "" // nobody has looked yet
		}
		return m.standing(o.Status(m.state)).badge(m.th, room)
	case o.Note != "":
		return m.cutBadge(m.th.Muted.Render("["+o.Note+"]"), room)
	}
	return ""
}

// cutBadge is a badge as the application has drawn it, in at most room cells: what is in brackets
// stays so. In fewer than five it would say nothing.
func (m *model[S]) cutBadge(badge string, room int) string {
	end := m.th.G.Ellipsis
	if strings.HasSuffix(ansi.Strip(badge), "]") {
		end += "]"
	}
	if text.Width(badge) > room && room < 5 {
		return ""
	}
	return text.TruncWith(badge, room, end)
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
	return m.textPanel(p.Title, badge, "", cols, body, p.Fallback(m.ctx, inner))
}
