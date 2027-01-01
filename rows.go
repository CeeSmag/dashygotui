package dashygotui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// placedAt is a row of the map and where it is.
type placedAt[S any] struct {
	opt  Option[S]
	view string // the ID of the window it is in, or "" on a tab
	page string // the Title of that window or tab
}

// placed lists every row of the dashboard: those of the tabs, then window by window.
// The rows of a window come after the first row that opens it, which wayTo relies on.
func (d *Dashboard[S]) placed() []placedAt[S] {
	var out []placedAt[S]
	add := func(view string, p pageDef[S]) {
		for _, pn := range p.panels {
			for _, o := range pn.opts {
				out = append(out, placedAt[S]{opt: o, view: view, page: p.page.Title})
			}
		}
	}
	for _, p := range d.pages {
		add("", p)
	}
	listed := map[string]bool{}
	for i := 0; i < len(out); i++ { // out grows: every window is the row's that opens it
		id := out[i].opt.Opens
		if v := d.views[id]; v.sub != nil && !listed[id] {
			listed[id] = true
			add(id, *v.sub)
		}
	}
	return out
}

// findRow returns the place in d.rows of the row called id: one with that ID, or one that
// opens the view or window with it. Of several that open it, it is the one on screen in
// view, or else the first. It is -1 when there is none.
func (d *Dashboard[S]) findRow(id, view string) int {
	first := -1
	for i, p := range d.rows {
		switch {
		case id == "" || (p.opt.ID != id && p.opt.Opens != id):
		case p.view == view:
			return i
		case first < 0:
			first = i
		}
	}
	return first
}

// wayTo names the row at place i in d.rows for someone looking at view: its number and
// label, after how to get to it when its number does not work from there. It ends: the row
// that opens a window is on screen, or it is before the window's own rows.
func (d *Dashboard[S]) wayTo(i int, view string) string {
	p := d.rows[i]
	name := fmt.Sprintf("[%d] %s", p.opt.number, p.opt.Label)
	switch p.view {
	case view:
		return name
	case "":
		return p.page + " > " + name
	}
	return d.wayTo(d.findRow(p.view, view), view) + " > " + name
}

// RowRef names another row in a text as the user sees it now, such as "[8] Restart": id is
// the row's [Option.ID], or the ID of the [View] or [Page] it opens. Where the number does
// not work, the text says how to get there: "[6] Network > [2] Address" from a tab, "Setup >
// [8] Restart" from a window. Ask again each time the text is shown: the user may have moved.
//
// A tab, and a view that no row opens, is named by its Title. An id that nothing has is
// returned as it is; "dashygotui check" reports it (rule A15).
//
// Where there is no Context, write {row:restart} in the text: in the Status of a row, and in the
// message or the error that a task or a Save returns. The dashboard puts the name there. In a
// message it is the one for where the user was when it was said.
func (c *Context[S]) RowRef(id string) string { return c.m.d.ref(id, c.m.view) }

// ref is [Context.RowRef] for someone looking at view.
func (d *Dashboard[S]) ref(id, view string) string {
	if i := d.findRow(id, view); i >= 0 {
		return d.wayTo(i, view)
	}
	if v, ok := d.views[id]; ok {
		return v.Title
	}
	if i := d.tab(id); i >= 0 {
		return d.pages[i].page.Title
	}
	return id
}

// rowName is how a text names a row where there is no Context: see [Context.RowRef].
var rowName = regexp.MustCompile(`\{row:([^{}]+)\}`)

// named is s with the rows it names as {row:id} written as [Context.RowRef] does, for the user where
// they are now. A name that nothing has stays as it is.
func (m *model[S]) named(s string) string {
	if !strings.Contains(s, "{row:") {
		return s
	}
	return rowName.ReplaceAllStringFunc(s, func(name string) string {
		id := rowName.FindStringSubmatch(name)[1]
		if _, view := m.d.views[id]; !view && m.d.findRow(id, m.view) < 0 && m.d.tab(id) < 0 {
			return name
		}
		return m.d.ref(id, m.view)
	})
}

// tab is the place of the tab page called id, or -1.
func (d *Dashboard[S]) tab(id string) int {
	return slices.IndexFunc(d.pages, func(p pageDef[S]) bool { return id != "" && p.page.ID == id })
}

// RunRow runs another row as if the user had opened it, wherever it is: id is as in
// [Context.RowRef]. The row asks its own Ask first, so do not ask before it. It is the row
// that shows the spinner, and while its task runs it is not run again. A row whose Run calls
// this is busy with it, and shows the same. With the ID of a tab,
// or of a view that no row opens, it goes there. An id that nothing has is an error in the
// footer.
//
// The pop-up of a slow stdaddons.Job opens where RunRow was called. An action that also leads to
// another page or view goes there first, or none opens.
//
// It can be called from anywhere a command can be returned. From a pop-up that is still
// open, a question or pop-up of the row comes over it, and a view, window or tab takes its
// place. In a then function or a [Hook], where the user may be busy with something else, it
// also comes over what is open, and a view, window or tab opens beneath it. A question then
// waits for the user to pause, see [Context.PushModal].
func (c *Context[S]) RunRow(id string) tea.Cmd {
	m := c.m
	i := m.d.findRow(id, m.view)
	if i < 0 {
		c.goTo(id)
		return nil
	}
	p := m.d.rows[i]
	if p.opt.Opens != "" {
		m.makeWay()
	}
	// A pop-up that has closed itself is not what the row's own comes back to, but it is
	// still the one this callback belongs to.
	defer func(cb *callback[S]) { m.callback = cb }(m.callback)
	m.callback = nil
	row := rowID{view: p.view, number: p.opt.number}
	if by := m.actor; by != (rowID{}) && m.after == nil { // a row whose own work has ended is free
		row.by = &by
	}
	return m.runRowAt(p.opt, row)
}

// goTo shows the view or the tab called id, which no row opens.
func (c *Context[S]) goTo(id string) {
	m := c.m
	_, view := m.d.views[id]
	switch {
	case view:
		m.makeWay()
		m.openView(id)
	case m.d.tab(id) >= 0:
		m.makeWay()
		c.GotoPage(id)
	default:
		c.FlashError(fmt.Sprintf("no row %q is in the map", id))
	}
}

// makeWay closes the pop-up whose callback asks for a view, window or tab, and those
// beneath it.
func (m *model[S]) makeWay() {
	if m.callback != nil {
		m.popups = nil
	}
}
