package dashygotui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui/internal/find"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/internal/views"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// This file is what [KeyMap].Find opens: a box in which the user types a few letters of a name,
// and Enter goes there.

// target is something that the user can go to: a row, a tab, a panel that is only to be read, or a
// view that no row opens.
type target struct {
	name, label string // the label has the hotkey behind the name, as in a panel
	tag, hot    string // the number of a row, "[5]", and the key that it has, if any
	place       string // where it is, as the user is told
	help        string
	more        []string // what else it can be found by

	view       string // the window it is in, or the view that it is; "" on a tab
	tab        int
	panel, row int    // counted as the cursor counts them; -1 for none
	opens      string // the view or window that a row opens
}

// targets are all there are, in the order of the map: the tabs with what is on them, then window
// by window, and then the views. A window comes after the first row that opens it. twins is how
// many rows open the same as one before.
//
// A view that no row opens is among them only when a shortcut opens it, or [Config.StartView].
// One that only the code of the application opens may need something that has to be done before.
func (d *Dashboard[S]) targets() (out []target, twins int) {
	add := func(p pageDef[S], title string, on target) {
		for i, pn := range p.panels {
			at := on
			at.panel, at.row = i, -1
			if w := pn.widget; w != nil && w.Title != title { // or else it is the page itself
				at.name, at.label = w.Title, w.Title
				out = append(out, at)
			}
			if at.view == "" && pn.title() != title {
				at.place += " > " + pn.title()
			}
			for j, o := range pn.opts {
				at.name, at.label, at.tag, at.hot = o.Label, optionText(o), fmt.Sprintf("[%d]", o.number), hotkeyText(o)
				at.help, at.row, at.opens = o.Help, j, o.Opens
				at.more = []string{at.tag, at.hot, at.place, pn.title(), d.views[o.Opens].Title, o.Help}
				out = append(out, at)
			}
		}
	}
	for i, p := range d.pages {
		title := p.page.Title
		out = append(out, target{name: title, label: title, place: "page", help: p.page.Help, more: []string{p.page.Help}, tab: i, panel: -1})
		add(p, title, target{place: title, more: []string{title}, tab: i})
	}
	listed := map[string]bool{"": true}
	for i := 0; i < len(out); i++ { // out grows
		t := out[i]
		if v := d.views[t.opens]; v.sub != nil && !listed[t.opens] {
			place := t.tag + " " + t.name
			if t.view != "" {
				place = t.place + " > " + place
			}
			add(*v.sub, v.Title, target{view: v.ID, place: place, more: []string{place}})
		}
		if t.opens != "" && listed[t.opens] {
			twins++
		}
		listed[t.opens] = true
	}
	for _, v := range d.reg.views {
		by := slices.IndexFunc(d.reg.shortcuts, func(s Shortcut[S]) bool { return s.Opens == v.ID })
		if listed[v.ID] || by < 0 && !slices.Contains(d.cfg.StartView, v.ID) {
			continue
		}
		at := target{name: v.Title, label: v.Title, place: "screen", view: v.ID, panel: -1}
		if by >= 0 {
			at.hot = cmp.Or(d.reg.shortcuts[by].Display, d.reg.shortcuts[by].Key)
			at.label += " (" + at.hot + ")"
		}
		out = append(out, at)
	}
	return out, twins
}

// finder is the box. It is made each time it is opened, so it knows nothing of the last time.
type finder[S any] struct {
	text  find.Field
	all   []target
	total int    // how many of them can be listed: of those that open the same thing only one is
	view  string // where the user is, and what is near
	tab   int
	home  int // the place in all of the row or the table that they are in, or else of the page or the row that opens the view

	found []int // the places in all of what has the words typed, in the order of the list
	at    int   // that of the highlighted entry
	moved bool  // the user has put the highlight there
}

func (m *model[S]) openFind() {
	all, twins := m.d.targets()
	f := &finder[S]{all: all, total: len(all) - twins, view: m.view, tab: m.page}
	for i, t := range all {
		opener := f.home == 0 && f.view != "" && t.opens == f.view
		if opener || f.near(t) && (t.panel < 0 || t.panel == m.sect && (t.row == m.cursorAt() || t.row < 0 && m.list(m.sect) != nil)) {
			f.home = i
		}
	}
	f.text.Open()
	f.search()
	m.pushPopup(f)
}

// near reports whether t is on the page or in the window from which the search was opened.
func (f *finder[S]) near(t target) bool { return t.view == f.view && (t.view != "" || t.tab == f.tab) }

// search finds what has the words that are typed. What is called just so comes first, also by its
// number or its key, then the rest by how well its name fits, and of what fits alike that which is
// near. Until the user has moved it, the highlight is on the first one. Then it stays on its entry
// for as long as that is found.
func (f *finder[S]) search() {
	typed := strings.TrimSpace(f.text.Text())
	q, ranks := find.For(typed), make([]int, len(f.all))
	f.found = f.found[:0]
	for i, t := range f.all {
		rank, ok := q.Rank(t.name, t.more...)
		if strings.EqualFold(t.name, typed) || strings.EqualFold(t.hot, typed) || t.tag == "["+typed+"]" {
			rank, ok = -1, true
		}
		if ranks[i] = 2 * rank; !f.near(t) {
			ranks[i]++
		}
		if ok {
			f.found = append(f.found, i)
		}
	}
	if typed != "" { // or else they are in the order of the map
		slices.SortStableFunc(f.found, func(a, b int) int { return cmp.Compare(ranks[a], ranks[b]) })
	}
	if f.moved = f.moved && slices.Contains(f.found, f.at); f.moved {
		return
	}
	if f.at = f.home; typed != "" && len(f.found) > 0 {
		f.at = f.found[0]
	}
}

// shown are the places in all of the entries of the list, and at that of the highlighted one among
// them. A page for which the terminal is too small shows no rows, so none of them can be gone to.
func (f *finder[S]) shown(m *model[S]) (list []int, at int) {
	opened := map[string]bool{}
	for _, i := range f.found {
		if i == f.at { // when it goes, the next one is highlighted
			at = len(list)
		}
		t := &f.all[i]
		short := t.panel >= 0 && (t.view == "" && m.pageFallback(t.tab) || t.view != "" && m.subFallback(m.d.views[t.view]))
		if short || opened[t.opens] {
			continue
		}
		list = append(list, i)
		opened[t.opens] = t.opens != ""
	}
	return list, max(min(at, len(list)-1), 0)
}

// HandlePaste implements [PasteModal].
func (f *finder[S]) HandlePaste(_ *Context[S], pasted string) tea.Cmd {
	f.text.Paste(pasted)
	f.search()
	return nil
}

// HandleKey implements [Modal].
func (f *finder[S]) HandleKey(c *Context[S], msg tea.KeyPressMsg) tea.Cmd {
	m, k, name := c.m, c.m.d.keys, msg.String()
	b, move := f.lay(m, c.Size()), k.move(msg)
	switch {
	case f.text.Type(msg):
		f.search()
	case name == "esc", key.Matches(msg, k.Back):
		c.PopModal()
	case (name == "enter" || key.Matches(msg, k.Select)) && len(b.list) > 0:
		c.CloseModal()
		m.callback = nil // what a view opens as the user comes to it does not lie over this
		m.visit(f.all, f.all[b.list[b.at]])
	case move != scroll.None && len(b.list) > 0:
		to := b.pos.Cursor(move, b.at)
		if to == b.at && (move == scroll.Up || move == scroll.Down) { // round at the ends
			to = len(b.list) - 1 - b.at
		}
		f.at, f.moved = b.list[to], true
	}
	return nil
}

// findBox is the box laid out for a terminal of some size.
type findBox struct {
	w, rows, foot int   // how wide it is, and the rows for the list and below it for the highlighted entry
	list          []int // the places in finder.all of the entries
	at            int   // which of them is highlighted
	pos           scroll.Pos
}

// lay lays the box out. It is as high whatever is found, so that it does not move, and leaves the
// footer in sight.
func (f *finder[S]) lay(m *model[S], size Size) findBox {
	b := findBox{w: size.Cols, foot: 1}
	if some := min(helpCols, b.w-4); some >= 30 { // as wide as the pop-ups of package modal
		b.w = some
	}
	room := min(size.Rows-4, 20) // without the borders and the text
	if room >= 13 {
		b.foot = 4
	}
	b.rows = max(min(room-b.foot, max(f.total, 3)), 1)
	b.list, b.at = f.shown(m)
	b.pos = scroll.Around(b.at, len(b.list), b.rows)
	return b
}

// Render implements [Modal].
func (f *finder[S]) Render(c *Context[S], size Size) []string {
	m, th, b := c.m, c.m.th, f.lay(c.m, size)
	inner, tagW := max(b.w-4, 1), 0
	for _, t := range f.all {
		tagW = max(tagW, len(t.tag))
	}
	room := inner - tagW - 3 // for a name and its place, after the pointer and the number
	body := []string{f.text.Draw(th, th.G.Prompt+" ", inner)}
	for i := b.pos.At; i < b.pos.At+b.pos.Shown; i++ {
		t, mark, style := f.all[b.list[i]], "  ", lipgloss.Style{}
		if i == b.at {
			mark, style = th.Key.Render(th.Pointer())+" ", th.White
		}
		body = append(body, mark+th.Key.Render(text.Pad(t.tag, tagW))+" "+t.line(th, room, style))
	}
	switch {
	case len(b.list) > 0:
		body = append(body, make([]string, b.rows+1-len(body))...)
		t := f.all[b.list[b.at]]
		if text.Width(t.label)+2+text.Width(t.place) > room { // the list does not say all of it
			body = append(body, th.Muted.Render(th.Trunc("  in "+t.place, inner)))
		}
		body = append(body, m.rowHelp(Option[S]{Help: t.help}, inner, b.rows+b.foot+1-len(body))...)
	case len(f.found) > 0:
		body = append(body, text.Wrap(f.all[f.found[0]].name+" is there in a larger terminal.", inner)...)
	default:
		body = append(body, text.Wrap(f.text.Nothing()+" Fewer letters find more.", inner)...)
	}
	box := scroll.Box{Title: "Find", Badge: th.Muted.Render(fmt.Sprintf("%d of %d", len(b.list), f.total)), Body: body, Pos: b.pos,
		Top: 1, Rows: b.rows, Notes: []string{"Enter goes there, Esc closes", "Enter goes, Esc closes"}}
	if move := m.pairLabel(m.d.keys.Up, m.d.keys.Down); move != "" {
		box.Notes = slices.Insert(box.Notes, 0, move+" move, "+box.Notes[0])
	}
	return box.Draw(th, b.w, b.rows+b.foot+3)
}

// line is what the list says of t in w cells: its label, and its place where there is room.
func (t target) line(th *theme.Theme, w int, style lipgloss.Style) string {
	label, place := th.Trunc(t.label, max(w, 1)), ""
	if left := w - text.Width(label) - 2; left >= 8 { // less of it says nothing
		place = th.Trunc(t.place, left)
	}
	return style.Render(text.Pad(label, w-text.Width(place))) + th.Muted.Render(place)
}

// visit takes the user to t, which is one of all. For something in a window it opens those that
// lead there and are not open yet, over what is on screen, so that Back leads out of them one by
// one to where the user was. It opens nothing else and runs nothing.
//
// Where the application sends the user somewhere else on the way, because something has to be done
// before, that is where they are: it says why.
func (m *model[S]) visit(all []target, t target) {
	open, said := Local[views.Where](m.ctx, "").In, m.flash
	if t.view == "" {
		m.leaveViews()
		m.gotoPage(t.tab, -1, 0)
	} else {
		way := []target{t} // after the rows that lead to it
		for !open(way[0].view) {
			by := slices.IndexFunc(all, func(o target) bool { return o.opens == way[0].view })
			if by < 0 {
				break // no row does
			}
			way = slices.Insert(way, 0, all[by])
		}
		for _, step := range way {
			if !open(step.view) {
				if m.openView(step.view); m.view != step.view {
					return
				}
				m.highlight(step)
			}
		}
		for n := len(m.stack); n > 0 && m.view != t.view; n-- { // it is open behind another one
			m.back()
		}
	}
	if m.view != t.view || t.view == "" && m.page != t.tab {
		return
	}
	m.highlight(t)
	say, enter := "", keylabel.Name(keylabel.First(keylabel.Keys(m.d.keys.Select), ""))
	switch {
	case t.tag != "" && enter != "":
		say = fmt.Sprintf("%s %s. %s opens it.", t.tag, t.name, enter)
	case t.tag == "" && t.panel >= 0:
		say = t.name + " is on this page."
	}
	if m.flashBad || m.flash != "" && m.flash != said { // what was said on the way has to stay
		say = ""
	}
	if m.arrive(say); say != "" {
		m.setFlash(say, false, FlashHint)
	}
}

// highlight puts the cursor on the row that t is, or brings its panel into view.
func (m *model[S]) highlight(t target) {
	p, ok := m.current()
	if !ok || t.panel < 0 || t.panel >= len(p.panels) {
		return
	}
	if t.row >= 0 {
		m.setCursor(t.panel, t.row)
	} else if p.panels[t.panel].stops() { // the user can do something in it, and goes on where they were
		m.setCursor(t.panel, m.rowIn(t.panel))
	} else if s, ok := m.look(); ok {
		m.scrollTo(s, s.Bring(t.panel), 1)
	}
}

// arrival is how a key has brought the user to another page, window or view: how long ago and which
// key it was, as for a pop-up, and what the footer says of it, if it was the search.
type arrival[S any] struct {
	by  *popup[S]
	say string
}

// arrive notes that the key that is being pressed has brought the user where they are now.
func (m *model[S]) arrive(say string) {
	if m.pressing {
		m.arrived = arrival[S]{m.newPopup(nil), say}
	}
}

// arriving reports whether msg is still the key that brought the user here, pressed twice or held
// down: it would open a row that they have not seen yet. With any other they have seen it, and what
// the footer says of it goes. A key that leads out always does.
func (m *model[S]) arriving(msg tea.KeyPressMsg) bool {
	if m.arrived.by == nil || key.Matches(msg, m.d.keys.Back, m.d.keys.Quit) {
		return false
	}
	early := m.arrived.by.early(msg.String(), m.now())
	switch {
	case early && m.flash == "":
		m.setFlash("One moment: this has only just appeared.", false, FlashHint)
	case !early && m.flash == m.arrived.say:
		m.setFlash("", false, 0)
	}
	return early
}
