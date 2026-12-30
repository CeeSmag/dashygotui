package dashygotui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/layout"
)

// onKey routes one key press. The force-quit key works everywhere, including
// over a pop-up; a pop-up then takes every other key; otherwise the view or
// the page decides. While the terminal is too small to show any of them, the
// quit keys quit and nothing else works.
func (m *model[S]) onKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "alt+esc" { // two Esc that have arrived together
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	m.keyPressed(msg.String())
	if m.tooSmall() {
		if key.Matches(msg, m.d.keys.Quit, m.d.keys.Force) {
			return m.quit(ExitInfo{})
		}
		return nil
	}
	name := strings.ToLower(msg.String())
	// A shortcut that works everywhere comes first: over pop-ups, in views, and
	// ahead of the force-quit keys, so an application can rebind them.
	for _, s := range m.d.reg.shortcuts {
		if s.Scope == ScopeEverywhere && s.Key == name {
			m.digits = ""
			return m.openOnce(opener{key: s.Key}, s.Modal, s.Ask, func() tea.Cmd { return s.run(m.ctx) })
		}
	}
	if key.Matches(msg, m.d.keys.Force) {
		m.digits = ""
		if f := m.d.cfg.OnForceQuit; f != nil {
			return m.askForceQuit(f)
		}
		return m.quit(ExitInfo{})
	}
	if len(m.popups) > 0 {
		return m.modalKey(msg)
	}
	if m.view != "" {
		return m.viewKey(msg)
	}
	return m.dashKey(msg)
}

// tooSmall reports whether the screen shows only the "terminal too small"
// notice. A size of 0x0 is not small but unknown: no size has arrived yet.
func (m *model[S]) tooSmall() bool {
	known := m.cols > 0 || m.rows > 0
	return known && (m.cols < layout.MinCols || m.rows < layout.MinRows)
}

// modalKey gives a pop-up the key, after scrolling it when it can scroll, unless the key
// cannot have been meant for it; see [Context.PushModal]. Esc never scrolls, whatever it is
// bound to: it is the way out.
func (m *model[S]) modalKey(msg tea.KeyPressMsg) tea.Cmd {
	top, name := m.topPopup(), msg.String()
	if top.early(name, m.now()) || top.sudden && name != "esc" {
		if !m.flashBad { // an error has to stay
			m.setFlash("One moment: this has only just opened.", false, FlashHint)
		}
		return nil
	}
	if sm, ok := top.modal.(ScrollableModal[S]); ok && name != "esc" && m.scrollKey(msg, sm) {
		return nil
	}
	defer m.startCallback(top, false)()
	return top.modal.HandleKey(m.ctx, msg)
}

// scrollKey scrolls a scrollable modal and reports whether it used the key.
func (m *model[S]) scrollKey(msg tea.KeyPressMsg, sm ScrollableModal[S]) bool {
	k := m.d.keys
	if !key.Matches(msg, k.Up, k.Down, k.PageUp, k.PageDown, k.Home, k.End) {
		return false
	}
	limit := max(sm.ScrollMax(m.ctx, Size{Cols: m.cols, Rows: m.rows}), 0)
	at := min(m.topPopup().scroll, limit) // the text may have become shorter since
	switch {
	case key.Matches(msg, k.Up):
		at--
	case key.Matches(msg, k.Down):
		at++
	case key.Matches(msg, k.PageUp):
		at -= 5
	case key.Matches(msg, k.PageDown):
		at += 5
	case key.Matches(msg, k.Home):
		at = 0
	case key.Matches(msg, k.End):
		at = limit
	}
	m.topPopup().scroll = min(max(at, 0), limit)
	return true
}

// dashKey handles a key press on a dashboard page.
func (m *model[S]) dashKey(msg tea.KeyPressMsg) tea.Cmd {
	name := strings.ToLower(msg.String())
	for _, s := range m.d.reg.shortcuts {
		if s.Scope == ScopePages && s.Key == name {
			m.digits = ""
			return s.run(m.ctx)
		}
	}
	if o, ok := m.d.hotkeys[name]; ok {
		m.digits = ""
		return m.runRow(o)
	}
	if cmd, ok := m.navKey(msg); ok {
		return cmd
	}
	k := m.d.keys
	switch {
	case key.Matches(msg, k.NextPage):
		m.cyclePage(1)
	case key.Matches(msg, k.PrevPage):
		m.cyclePage(-1)
	case key.Matches(msg, k.Quit):
		return m.quit(ExitInfo{})
	case key.Matches(msg, k.Faster):
		m.stepRate(1)
	case key.Matches(msg, k.Slower):
		m.stepRate(-1)
	case key.Matches(msg, k.Back):
		m.digits = ""
	default:
		m.unusedKey(name)
	}
	return nil
}

// digitKey feeds a typed digit to the number jump.
func (m *model[S]) digitKey(name string) {
	if len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
		m.typeDigit(rune(name[0]))
	}
}

// unusedKey handles a key that nothing on the page or view claimed: digits go
// to the number jump; anything else may flash [Config.OnUnboundKey]'s hint.
func (m *model[S]) unusedKey(name string) {
	if len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
		m.digitKey(name)
		return
	}
	if f := m.d.cfg.OnUnboundKey; f != nil {
		if msg := f(m.ctx, name); msg != "" {
			m.setFlash(msg, false, FlashHint)
		}
	}
}

// navKey handles the navigation every menu shares and reports whether the key
// was used.
func (m *model[S]) navKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	k := m.d.keys
	switch {
	case key.Matches(msg, k.Up):
		m.moveCursor(-1)
	case key.Matches(msg, k.Down):
		m.moveCursor(1)
	case key.Matches(msg, k.Right):
		m.movePanel(1)
	case key.Matches(msg, k.Left):
		m.movePanel(-1)
	case key.Matches(msg, k.PageDown):
		m.moveCursor(5)
	case key.Matches(msg, k.PageUp):
		m.moveCursor(-5)
	case key.Matches(msg, k.Home):
		m.setCursor(m.sect, 0)
	case key.Matches(msg, k.End):
		m.setCursor(m.sect, len(m.currentItems())-1)
	case key.Matches(msg, k.Select):
		return m.activate(), true
	default:
		return nil, false
	}
	return nil, true
}

// stepRate moves the refresh rate one notch faster (delta > 0) or slower.
func (m *model[S]) stepRate(delta int) {
	steps := RefreshIntervals()
	idx, best := 3, steps[len(steps)-1]*2
	for i, s := range steps {
		if d := absDuration(m.interval - s); d < best {
			idx, best = i, d
		}
	}
	next := idx - delta
	switch {
	case next < 0:
		m.setFlash("Refresh rate: "+formatInterval(steps[0])+" (fastest)", false, FlashHint)
	case next >= len(steps):
		m.setFlash("Refresh rate: "+formatInterval(steps[len(steps)-1])+" (slowest)", false, FlashHint)
	default:
		m.ctx.SetRefreshInterval(steps[next])
		m.setFlash("Refresh rate: "+formatInterval(steps[next]), false, FlashResult)
	}
}

// menus returns the interactive menus of the current view or page, panel by
// panel. Cursor positions index into this list.
func (m *model[S]) menus() [][]Option[S] {
	if m.view != "" {
		v := m.d.views[m.view]
		if v.sub == nil || m.subFallback(v) {
			return nil
		}
		return defMenus(*v.sub)
	}
	return m.pageMenus(m.page)
}

// pageMenus returns the menus of the sections on page idx that have options.
func (m *model[S]) pageMenus(idx int) [][]Option[S] {
	if m.pageFallback(idx) {
		return nil // the compact view shows no options, so none can be selected
	}
	return defMenus(m.d.pages[idx])
}

// defMenus returns the menus of a page's panels that have rows.
func defMenus[S any](p pageDef[S]) [][]Option[S] {
	var out [][]Option[S]
	for _, panel := range p.panels {
		if len(panel.opts) > 0 {
			out = append(out, panel.opts)
		}
	}
	return out
}

// currentItems is the menu the cursor is in.
func (m *model[S]) currentItems() []Option[S] {
	menus := m.menus()
	if m.sect < 0 || m.sect >= len(menus) {
		return nil
	}
	return menus[m.sect]
}

// cursorAt is the cursor row inside the focused menu.
func (m *model[S]) cursorAt() int {
	if m.sect < 0 || m.sect >= len(m.cur) {
		return 0
	}
	return m.cur[m.sect]
}

// resetCursor puts the focus on the first row of the first menu.
func (m *model[S]) resetCursor() {
	m.sect = 0
	m.cur = make([]int, max(len(m.menus()), 1))
	m.digits = ""
}

// setCursor puts the cursor on one row of one menu.
func (m *model[S]) setCursor(sect, idx int) {
	menus := m.menus()
	if sect < 0 || sect >= len(menus) {
		return
	}
	for len(m.cur) < len(menus) {
		m.cur = append(m.cur, 0)
	}
	n := len(menus[sect])
	if n == 0 {
		return
	}
	m.sect = sect
	m.cur[sect] = (idx%n + n) % n
}

// moveCursor steps the cursor within its menu, wrapping at both ends.
func (m *model[S]) moveCursor(delta int) {
	m.digits = ""
	m.setCursor(m.sect, m.cursorAt()+delta)
}

// movePanel moves the focus to the next menu on the page, keeping each menu's
// own row so switching back returns where it was.
func (m *model[S]) movePanel(delta int) {
	menus := m.menus()
	n := len(menus)
	if n < 2 {
		return
	}
	m.digits = ""
	for step := 1; step <= n; step++ {
		cand := ((m.sect+delta*step)%n + n) % n
		if len(menus[cand]) > 0 {
			m.sect = cand
			m.setCursor(cand, m.cursorAt())
			return
		}
	}
}

// activate runs the highlighted option.
func (m *model[S]) activate() tea.Cmd {
	m.digits = ""
	items := m.currentItems()
	idx := m.cursorAt()
	if idx < 0 || idx >= len(items) || items[idx].actions() == 0 {
		return nil
	}
	return m.runRow(items[idx])
}

// runRow runs a row of the page or window on screen, unless a task it started
// is still running: pressing Enter twice on "Restart" must not restart twice.
func (m *model[S]) runRow(o Option[S]) tea.Cmd { return m.runRowAt(o, m.rowOf(o)) }

// runRowAt is [model.runRow] for a row anywhere. A row whose action is running at this
// moment is not run again either: two rows that run each other would never end. Nor is one
// with a question open that its action has asked.
func (m *model[S]) runRowAt(o Option[S], row rowID) tea.Cmd {
	if m.busy(row) || slices.Contains(m.opening, row) {
		m.setFlash(o.Label+" is still running.", false, FlashHint)
		m.flashRow = row
		return nil
	}
	if slices.ContainsFunc(m.popups, func(p *popup[S]) bool { return p.row == row }) {
		return nil
	}
	m.opening = append(m.opening, row)
	defer func() { m.opening = m.opening[:len(m.opening)-1] }()
	return m.openOnce(opener{row: row}, o.Modal, o.Ask, func() tea.Cmd {
		if o.Run != nil || o.Do != nil { // a row that only opens something is never busy
			defer m.actFor(row)()
		}
		return o.run(m.ctx)
	})
}

// typeDigit extends the number being typed and moves the cursor to the option
// it means. Enter then opens it, so "1" and "13" are both reachable with no
// timer and nothing opens by accident.
func (m *model[S]) typeDigit(d rune) {
	want := m.digits + string(d)
	if pg, s, i, ok := m.findNumber(want); ok {
		m.jump(pg, s, i) // jumping clears the typed number, so set it afterwards
		m.digits = want
		return
	}
	// The digits so far cannot be continued; treat this one as a fresh start.
	if pg, s, i, ok := m.findNumber(string(d)); ok {
		m.jump(pg, s, i)
		m.digits = string(d)
		return
	}
	m.digits = ""
	m.setFlash(fmt.Sprintf("No option [%s]", string(d)), true, FlashHint)
}

func (m *model[S]) jump(page, sect, idx int) {
	if m.view == "" && page != m.page {
		m.gotoPage(page, sect, idx)
		return
	}
	m.setCursor(sect, idx)
}

// findNumber finds the option the typed digits mean: the one with exactly that
// number, or else the first whose number begins with it. It looks in the
// current view only, or on the current page first and then on every other page.
func (m *model[S]) findNumber(typed string) (page, sect, idx int, ok bool) {
	if page, sect, idx, ok = m.findRow(func(n string) bool { return n == typed }); ok {
		return page, sect, idx, true
	}
	return m.findRow(func(n string) bool { return strings.HasPrefix(n, typed) })
}

// findRow finds the first option whose number match accepts, in the order
// [model.findNumber] describes.
func (m *model[S]) findRow(match func(number string) bool) (page, sect, idx int, ok bool) {
	search := func(menus [][]Option[S]) (int, int, bool) {
		for si, menu := range menus {
			for ii, o := range menu {
				if match(strconv.Itoa(o.number)) {
					return si, ii, true
				}
			}
		}
		return 0, 0, false
	}
	if m.view != "" {
		s, i, found := search(m.menus())
		return 0, s, i, found
	}
	if s, i, found := search(m.pageMenus(m.page)); found {
		return m.page, s, i, true
	}
	for p := range m.d.pages {
		if s, i, found := search(m.pageMenus(p)); found {
			return p, s, i, true
		}
	}
	return 0, 0, 0, false
}

// saveCursor remembers the cursor of the current page, so leaving it (to
// another page or into a view) and returning puts the user back.
func (m *model[S]) saveCursor() {
	if m.view != "" {
		return
	}
	m.pageSec[m.page] = m.sect
	m.pageCur[m.page] = append([]int(nil), m.cur...)
}

// restoreCursor puts the cursor of the current page back where it was left.
func (m *model[S]) restoreCursor() {
	menus := m.menus()
	m.cur = make([]int, max(len(menus), 1))
	if saved := m.pageCur[m.page]; len(saved) == len(m.cur) {
		copy(m.cur, saved)
	}
	m.sect = 0
	if s := m.pageSec[m.page]; s >= 0 && s < len(menus) {
		m.sect = s
	}
	m.digits = ""
}

// cyclePage moves to the next (delta > 0) or previous page, wrapping.
func (m *model[S]) cyclePage(delta int) {
	n := len(m.d.pages)
	if n == 0 {
		return
	}
	m.saveCursor()
	m.page = ((m.page+delta)%n + n) % n
	m.restoreCursor()
	m.syncPage()
}

// gotoPage switches to page idx and, when sect is not negative, focuses a
// menu and row on it. The other menus keep their remembered rows.
func (m *model[S]) gotoPage(idx, sect, row int) {
	if idx < 0 || idx >= len(m.d.pages) {
		return
	}
	if idx != m.page {
		m.saveCursor()
		m.page = idx
		m.release()
	}
	m.restoreCursor()
	if sect >= 0 {
		m.setCursor(sect, row)
	}
	m.syncPage()
}

// openView shows a registered view, remembering where it came from.
func (m *model[S]) openView(id string) {
	if id == m.view {
		return
	}
	m.saveCursor()
	m.leave(m.view)
	m.stack = append(m.stack, m.view)
	m.view = id
	m.syncPage()
	m.viewScroll, m.viewTotal = 0, 0
	m.resetCursor()
	m.enter(id)
}

// syncPage keeps the pages' Session in step with the screen: it ends the
// session of a page that is no longer on screen (another page was chosen, or a
// view opened over it) and starts the one of the page that now is. It does
// nothing while the same page stays on screen.
func (m *model[S]) syncPage() {
	want := -1
	if m.view == "" {
		want = m.page
	}
	if want == m.pageOn {
		return
	}
	if end := m.pageEnd; end != nil {
		m.pageEnd = nil
		end()
	}
	m.pageOn = want
	if want < 0 {
		return
	}
	if s := m.d.pages[want].page.Session; s != nil {
		m.pageEnd = s(m.ctx)
	}
}

// enter runs the OnEnter hook of view id, if it has one.
func (m *model[S]) enter(id string) {
	v, ok := m.d.views[id]
	if !ok {
		return
	}
	m.release() // what a view starts is its own, whichever row opened it
	if v.Session != nil {
		if end := v.Session(m.ctx); end != nil {
			if m.ends == nil {
				m.ends = map[string]func(){}
			}
			m.ends[id] = end
		}
	}
	if v.OnEnter != nil {
		m.later(v.OnEnter(m.ctx))
	}
}

// leave runs the OnLeave hook of view id, if it has one.
func (m *model[S]) leave(id string) {
	v, ok := m.d.views[id]
	if !ok {
		return
	}
	m.release()
	if v.OnLeave != nil {
		m.later(v.OnLeave(m.ctx))
	}
	if end := m.ends[id]; end != nil {
		delete(m.ends, id)
		end()
	}
}

// leaveViews closes every open view and returns to the dashboard pages. It
// does not start the page's Session: the caller moves to a page next, and
// gotoPage starts the session of the page it lands on.
func (m *model[S]) leaveViews() {
	m.leave(m.view)
	m.view, m.stack, m.viewScroll, m.viewTotal = "", nil, 0, 0
}

// back returns to the view or page the current view was opened from.
func (m *model[S]) back() {
	if m.view == "" {
		return
	}
	prev := ""
	if n := len(m.stack); n > 0 {
		prev = m.stack[n-1]
		m.stack = m.stack[:n-1]
	}
	m.leave(m.view)
	m.view = prev
	m.viewScroll, m.viewTotal = 0, 0
	if prev == "" {
		m.restoreCursor()
		m.syncPage()
		return
	}
	m.resetCursor()
	m.enter(prev)
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
