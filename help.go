package dashygotui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// This file is how the user finds their way: the keys for it, which give way to everything of
// the application's, the help screen, and the answer to a key that does nothing.

// wayKey is a key that helps the user find their way, and all that is said of it.
type wayKey struct {
	keys  key.Binding
	label string // what the footer calls it, or "" when it does not name it
	prio  int    // of that hint
	does  string // what it does, in the list of the help screen, or "" to leave it out
	what  string // what it is for, after a key that does nothing: "for help"; "" leaves it out
	open  func()
}

// wayKeys are those with something behind them, the help first. One that is not here is a key
// like any other that nothing uses: pressing it says so, and nothing offers it.
func (m *model[S]) wayKeys() []wayKey {
	look := wayKey{keys: m.d.keys.Find, label: "Find", prio: 52, does: "find by name", what: "to find", open: m.openFind}
	if at := m.viewSpot(); at != nil { // a screen that is one list is searched itself
		look.label, look.does = "Find here", "find in the list"
		look.open = func() { m.popups = nil; at.find.Open() } // from the help as well
		if at.find.Active() {
			look.label, look.does = "", "" // it is being done, and what counts is how to end it
		}
	}
	return []wayKey{
		{keys: m.d.keys.Help, label: helpLabel, prio: helpPrio, what: "for help", open: func() { m.pushPopup(helpScreen[S]{}) }},
		look,
		{keys: m.d.keys.Messages, does: "past messages", open: m.openSaid},
	}
}

// openWay does what msg is bound to among [model.wayKeys], and reports whether that is anything.
// It is for a key that nothing else on the page or view has taken.
func (m *model[S]) openWay(msg tea.KeyPressMsg) bool {
	for _, w := range m.wayKeys() {
		if key.Matches(msg, w.keys) {
			m.digits = ""
			w.open()
			return true
		}
	}
	return false
}

// offered is how the key is written with which b can be done where the user is, or "" when
// there is none to offer. hints are those of the page or view on screen: all that the library
// knows of the keys that a [View] takes by itself.
//
// A key that is typed into something there makes way for the next one of b. One that the
// application has for itself is its own help, or its own search: no second one is offered.
func (m *model[S]) offered(b key.Binding, hints []panel.Hint) string {
	for _, name := range keylabel.Keys(b) {
		switch {
		case m.d.keys.reserved(name, true) != "", m.hinted(name, hints, true):
		case m.appHas(name, hints):
			return ""
		default:
			return keylabel.Glyph(m.th.G, name)
		}
	}
	return ""
}

// appHas reports whether something of the application's is on the key called name where the
// user is: a shortcut, a hotkey, or what the view says of its keys in its hints.
func (m *model[S]) appHas(name string, hints []panel.Hint) bool {
	return slices.ContainsFunc(m.shortcutsHere(), func(s Shortcut[S]) bool { return s.Key == name }) ||
		slices.ContainsFunc(m.hotkeysHere(), func(o Option[S]) bool { return o.hot.Key == name && name != "" }) ||
		m.hinted(name, hints, false)
}

// shortcutsHere are the shortcuts that work where the user is.
func (m *model[S]) shortcutsHere() []Shortcut[S] {
	if m.view == "" {
		return m.d.reg.shortcuts
	}
	return slices.DeleteFunc(slices.Clone(m.d.reg.shortcuts), func(s Shortcut[S]) bool { return s.Scope != ScopeEverywhere })
}

// hotkeysHere are the rows whose hotkeys work where the user is: those of a tab on all of them,
// those of a window only there.
func (m *model[S]) hotkeysHere() []Option[S] {
	if m.view == "" {
		return m.d.reg.options
	}
	return slices.Concat(m.menus()...)
}

// hinted reports whether one of hints is for the key called name: one that says what the key
// does, or with typed one without a label, for a key that is only typed.
func (m *model[S]) hinted(name string, hints []panel.Hint, typed bool) bool {
	return slices.ContainsFunc(hints, func(h panel.Hint) bool {
		return (h.Label == "") == typed && (strings.EqualFold(h.Key, keylabel.Name(name)) || h.Key == keylabel.Glyph(m.th.G, name))
	})
}

// viewHints are the hints of the view on screen, without the library's.
func (m *model[S]) viewHints() []panel.Hint {
	v, out := m.d.views[m.view], m.typedHints()
	if v.Hints == nil {
		return out
	}
	for _, h := range v.Hints(m.ctx) {
		out = append(out, m.toneHint(h))
	}
	return out
}

// nothingOn is the answer to a key that does nothing on the page or view on screen.
func (m *model[S]) nothingOn(msg tea.KeyPressMsg) string {
	say, hints := pressed(msg)+" does nothing here.", m.viewHints()
	var ways []string
	for _, w := range m.wayKeys() {
		if k := m.offered(w.keys, hints); k != "" && w.what != "" {
			ways = append(ways, k+" "+w.what)
		}
	}
	if len(ways) > 0 {
		say += " " + strings.Join(ways, ", ") + "."
	}
	return say
}

// pressed names a key that was pressed, in a text: "[z]". One whose name is not plain ASCII, as
// that of a letter with an accent, may be nothing that this terminal can draw.
func pressed(msg tea.KeyPressMsg) string {
	name := msg.String()
	if name == "" || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r > '~' }) {
		return "That key"
	}
	return "[" + keylabel.Name(name) + "]"
}

// helpScreen is what [KeyMap].Help opens: where the user is, what the highlighted row is for,
// and what can be pressed. It holds nothing. It asks the page or view behind it each time it is
// drawn, so what it says is true while that changes.
type helpScreen[S any] struct{}

// HandleKey implements [Modal]. No key does here what it does on the page behind.
func (helpScreen[S]) HandleKey(c *Context[S], msg tea.KeyPressMsg) tea.Cmd {
	m, k, name := c.m, c.m.d.keys, msg.String()
	switch {
	case slices.Contains([]string{"esc", "enter", "space", "b", "q"}, name), key.Matches(msg, k.Back, k.Quit, k.Select, k.Help):
		c.PopModal()
	case m.appHas(strings.ToLower(name), m.viewHints()):
		m.nudge("Esc closes the help. Then " + pressed(msg) + " works.")
	case !m.openWay(msg): // which opens over the help: that has just named the key
		m.nudge("Esc closes the help.")
	}
	return nil
}

// helpCols is how wide the help screen is where the terminal is wide enough.
const helpCols = 76

// lay lays the help out for a terminal of the given size. It leaves the footer in sight.
func (helpScreen[S]) lay(c *Context[S], size Size) (title string, lines []string, w int, pos scroll.Pos) {
	w = size.Cols
	if some := min(helpCols, w-4); some >= 30 { // as wide as the pop-ups of package modal
		w = some
	}
	title, lines = c.m.helpLines(max(w-4, 1))
	return title, lines, w, scroll.From(c.ModalScroll(), len(lines), max(size.Rows-3, 1))
}

// ScrollMax implements [ScrollableModal].
func (h helpScreen[S]) ScrollMax(c *Context[S], size Size) int {
	_, _, _, pos := h.lay(c, size)
	Local[scroll.Shown](c, "").Rows = pos.Shown
	return pos.Total - pos.Shown
}

// Render implements [Modal].
func (h helpScreen[S]) Render(c *Context[S], size Size) []string {
	title, lines, w, pos := h.lay(c, size)
	box := scroll.Box{Title: "Help: " + title, Body: lines[pos.At : pos.At+pos.Shown], Pos: pos, Unit: "lines", Notes: []string{"Esc closes"}}
	if move := c.m.pairLabel(c.m.d.keys.Up, c.m.d.keys.Down); move != "" && pos.More() {
		if both := move + " scroll, Esc closes"; text.Width(both)+10 <= w { // the border around it
			box.Notes = []string{both} // where it is narrow rather this than the position, which the bar shows
		}
	}
	return box.Draw(c.m.th, w, pos.Shown+2)
}

// helpLines is all that the help screen says, in lines of w cells.
func (m *model[S]) helpLines(w int) (title string, lines []string) {
	th := m.th
	say := func(style lipgloss.Style, words string) {
		for _, l := range text.Wrap(words, w) {
			lines = append(lines, style.Render(l))
		}
	}
	title, about := m.whereAmI()
	if about != "" {
		say(lipgloss.Style{}, about)
	}
	items := m.currentItems()
	if l := m.list(m.sect); l != nil {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		name, does := l.about()
		if name != "" {
			say(th.White, name)
		}
		if does != "" {
			say(lipgloss.Style{}, does)
		}
	} else if plain := m.noRow(); len(items) > 0 || plain != "" {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		if plain != "" {
			say(lipgloss.Style{}, plain)
		} else {
			o := items[min(m.cursorAt(), len(items)-1)]
			lines = append(lines, m.rowHead(o, w)...)
			if o.Help != "" {
				say(lipgloss.Style{}, o.Help)
			}
			if does := m.enterDoes(o); does != "" {
				say(th.Muted, does)
			}
		}
	}
	groups, keyW := m.keyGroups(), 0
	for _, g := range groups { // one column of keys, whatever group they are in
		for _, k := range g.keys {
			keyW = max(keyW, text.Width(k.key))
		}
	}
	for _, g := range groups {
		if len(g.keys) > 0 {
			lines = append(append(lines, panel.Divider(g.title)), keyRows(th, g.keys, keyW, w)...)
		}
	}
	return title, lines
}

// whereAmI is the title of the page or view on screen, and what it is for.
func (m *model[S]) whereAmI() (title, about string) {
	if m.view == "" {
		p := m.d.pages[m.page].page
		return p.Title, p.Help
	}
	v := m.d.views[m.view]
	if v.sub != nil && v.Table == nil {
		p := v.sub.page
		return v.Title, cmp.Or(p.Help, p.Row.Help)
	}
	if i := m.d.findRow(v.ID, ""); i >= 0 { // a row that opens it says what it is for
		about = m.d.rows[i].opt.Help
	}
	return v.Title, about
}

// noRow is what the help says in place of the highlighted row when there is none, or "".
func (m *model[S]) noRow() string {
	if len(m.currentItems()) > 0 {
		return ""
	}
	p := m.d.pages[m.page]
	short := m.view == "" && m.pageFallback(m.page)
	if v := m.d.views[m.view]; v.sub != nil {
		p, short = *v.sub, m.subFallback(v)
	} else if m.view != "" {
		if v.Keys != nil && v.Hints == nil {
			return "This screen may have more keys than are listed here."
		}
		return ""
	}
	var shows []string
	for _, d := range p.panels {
		if d.widget != nil {
			shows = append(shows, d.widget.Title)
		}
	}
	rows, arrows := slices.ContainsFunc(p.panels, panelDef[S].stops), m.pairLabel(m.d.keys.Left, m.d.keys.Right)
	switch {
	case short && rows:
		return "There is no room here for all of this page. In a larger terminal it has rows to open."
	case short:
		return "There is no room here for all of this page, so it is shown in short."
	case rows && arrows != "":
		return "Nothing can be opened in this part of the page. " + arrows + " goes to a part where something can."
	case len(shows) > 0 && !rows:
		return "There is nothing to open here, only to read: " + strings.Join(shows, ", ") + "."
	}
	return ""
}

// rowHead is a row in lines of w cells: its number, all of its name, and how it stands.
func (m *model[S]) rowHead(o Option[S], w int) []string {
	th, tag := m.th, fmt.Sprintf("[%d]", o.number)
	lines := text.Wrap(tag+" "+o.Label, w)
	lines[0] = strings.TrimPrefix(lines[0], tag)
	for i, l := range lines {
		lines[i] = th.White.Render(l)
	}
	lines[0] = th.Key.Render(tag) + lines[0]
	badge, last := m.rowBadge(o, math.MaxInt), len(lines)-1
	switch {
	case badge == "":
	case text.Width(lines[last])+1+text.Width(badge) <= w:
		lines[last] += " " + badge
	case text.Width(badge) > w && o.Status != nil && badge == m.ctx.StatusBadge(o.Status(m.state)):
		st := m.standing(o.Status(m.state)) // such as a reason, which is worth reading to its end
		mark, style := st.Tone.mark(th)
		for _, l := range text.Wrap("["+strings.TrimSpace(mark+" "+harmless.Line(st.Text))+"]", w) {
			lines = append(lines, style.Render(l))
		}
	default:
		lines = append(lines, th.Trunc(badge, w))
	}
	return lines
}

// enterDoes says what opening o does, as far as the library knows, or "" when no key opens it.
func (m *model[S]) enterDoes(o Option[S]) string {
	name, hot, too := keylabel.Name(keylabel.First(keylabel.Keys(m.d.keys.Select), "")), hotkeyText(o), ""
	switch {
	case name == "" && hot == "":
		return ""
	case name == "":
		name = "[" + hot + "]"
	case hot != "" && m.view == "" && len(m.d.pages) > 1:
		too = " [" + hot + "] does the same, on every page."
	case hot != "":
		too = " [" + hot + "] does the same."
	}
	if row := Local[work.Row](m.ctx, o.ID); row.Does != nil {
		if does := row.Does(); does != "" {
			return name + " " + does + "." + too
		}
	}
	v, view := m.d.views[o.Opens]
	switch {
	case m.busy(m.rowOf(o)):
		return "It is running now."
	case v.sub != nil:
		return name + " opens a window" + inside(*v.sub) + "." + too
	case view:
		return name + " opens it on a screen of its own." + too
	case o.Modal != nil:
		return name + " opens a pop-up." + too
	case o.Ask != nil:
		return name + " runs it. It may ask you first." + too
	}
	return name + " runs it." + too
}

// inside says what is in a window: its rows, or its panels when it has none.
func inside[S any](p pageDef[S]) string {
	const most = 6
	var rows, shows []string
	for _, d := range p.panels {
		if d.widget != nil {
			shows = append(shows, d.widget.Title)
		}
		for _, o := range d.opts {
			rows = append(rows, o.Label)
		}
	}
	names := rows
	if len(rows) == 0 {
		names = shows
	}
	if len(names) == 0 {
		return ""
	}
	if more := len(names) - most; more > 1 {
		names = append(names[:most:most], fmt.Sprintf("%d more", more))
	}
	return " with: " + strings.Join(names, ", ")
}

// keyLine is a key, or a few that belong together, and what it does.
type keyLine struct {
	key, does string
	style     lipgloss.Style
}

// keyGroup is a part of the list of keys.
type keyGroup struct {
	title string
	keys  []keyLine
}

// keyGroups are the keys that work on the page or view on screen: on a page first those that
// lead around, which help with every page, and in a view first those that only it has.
func (m *model[S]) keyGroups() []keyGroup {
	hints := m.viewHints()
	own := keyGroup{"SHORTCUTS", m.ownKeys(hints)}
	around := keyGroup{"GETTING AROUND", slices.DeleteFunc(m.aroundKeys(hints), func(l keyLine) bool {
		return l.key == "" || slices.ContainsFunc(own.keys, func(o keyLine) bool { return o.key == l.key })
	})}
	if m.view == "" {
		return []keyGroup{around, own}
	}
	own.title = "KEYS HERE"
	return []keyGroup{own, around}
}

// ownKeys are the application's: hotkeys, with all of the row's name, what the view on screen
// says of its keys, and shortcuts.
func (m *model[S]) ownKeys(hints []panel.Hint) []keyLine {
	var out []keyLine
	for _, o := range m.hotkeysHere() {
		if o.hot.Key != "" {
			out = append(out, keyLine{hotkeyText(o), o.Label, o.hot.Tone.style(m.th)})
		}
	}
	for _, h := range hints {
		if h.Label != "" {
			out = append(out, keyLine{h.Key, h.Label, h.Style})
		}
	}
	for _, s := range m.shortcutsHere() {
		if does := cmp.Or(s.Label, m.d.views[s.Opens].Title); does != "" {
			out = append(out, keyLine{m.shortcutHint(s).Key, does, s.Tone.style(m.th)})
		}
	}
	return out
}

// aroundKeys are the library's own. One without a key is to be left out.
func (m *model[S]) aroundKeys(hints []panel.Hint) []keyLine {
	var out []keyLine
	k := m.d.keys
	add := func(key, does string) { out = append(out, keyLine{key, does, m.th.Key}) }
	updown, pages, ends := m.pairLabel(k.Up, k.Down), m.pairLabel(k.PageUp, k.PageDown), m.pairLabel(k.Home, k.End)
	menus := slices.DeleteFunc(m.menus(), func(rows []Option[S]) bool { return len(rows) == 0 })
	items, l := m.count(), m.list(m.sect)
	if items > 1 {
		add(updown, "move")
	}
	if items > 0 && (l == nil || l.where().opens()) {
		add(m.keyLabel(k.Select), "open the row")
	}
	if s, ok := m.look(); ok && s.Scrolls {
		if items < 2 {
			add(updown, "more panels")
		}
		add(pages, "more panels")
	} else if items > 1 {
		add(pages, "move further")
	}
	if items > 1 {
		add(ends, "top, bottom")
	}
	if p, _ := m.current(); p.nextStop(m.sect, 1) != m.sect {
		add(m.pairLabel(k.Left, k.Right), "next panel")
	}
	if at := m.viewSpot(); at != nil && at.find.Active() {
		add("Esc", "show all")
	}
	if len(menus) > 0 {
		add("1 2 3", "go to that row")
	}
	if v := m.d.views[m.view]; v.Scroll {
		size := m.bodySize(v, m.cols, m.rows)
		if _, more := m.scrollContent(v, size.Cols, size.Rows); more {
			add(updown, "scroll")
			add(pages, "a page")
			add(ends, "top, bottom")
		}
	}
	if m.view == "" && len(m.d.pages) > 1 {
		add(m.keyLabel(k.NextPage), "next page")
		add(m.keyLabel(k.PrevPage), "previous page")
	}
	for _, w := range m.wayKeys() {
		if w.does != "" {
			add(m.offered(w.keys, hints), w.does)
		}
	}
	names := slices.DeleteFunc(keylabel.Keys(k.Force), func(name string) bool { return m.appHas(name, hints) })
	force := keylabel.Glyph(m.th.G, keylabel.First(names, ""))
	if m.view != "" {
		add(m.backLabel(hints), "back")
		add(force, "quit")
		return out
	}
	add(m.pairLabel(k.Faster, k.Slower), "look more or less often")
	add(strings.Trim(m.keyLabel(k.Quit)+", "+force, ", "), "quit")
	return out
}

// keyRows lists keys in w cells, of which the names of the keys have keyW, in as many columns as
// there is room for, to be read from left to right. In a single one, what a key does goes on in
// the next row.
func keyRows(th *theme.Theme, keys []keyLine, keyW, w int) []string {
	const gap = 2
	doesW := 0
	for _, k := range keys {
		doesW = max(doesW, text.Width(k.does))
	}
	keyW = min(keyW, max(w-gap-10, 1))
	columns := max((w+gap)/(keyW+gap+doesW+gap), 1)
	wide := (w - gap*(columns-1)) / columns
	var out []string
	for some := range slices.Chunk(keys, columns) {
		row, rest := "", []string(nil)
		for _, k := range some {
			does := text.Wrap(k.does, max(wide-keyW-gap, 1))
			row += text.Pad(k.style.Render(th.Fit(k.key, keyW))+strings.Repeat(" ", gap)+does[0], wide+gap)
			rest = does[1:]
		}
		out = append(out, strings.TrimRight(row, " "))
		for _, l := range rest {
			out = append(out, strings.Repeat(" ", keyW+gap)+l)
		}
	}
	return out
}
