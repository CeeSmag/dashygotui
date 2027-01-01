package dashygotui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/layout"
)

// onKey routes one key press. The question whether to leave takes every key while
// it is on screen. The force-quit key works everywhere else, including
// over a pop-up; a pop-up then takes every other key; otherwise the view or
// the page decides. While the terminal is too small to show any of them, the
// quit keys quit and nothing else works.
func (m *model[S]) onKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "alt+esc" { // two Esc that have arrived together
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	m.keyPressed(msg.String())
	m.pressing = true
	defer func() { m.pressing = false }()
	if m.tooSmall() {
		if key.Matches(msg, m.d.keys.Quit, m.d.keys.Force) {
			if m.leaving != nil { // the notice says so, whatever pop-up is open
				return m.insist()
			}
			return m.quitPressed()
		}
		return nil
	}
	if m.asks() {
		return m.answer(msg)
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
		return m.quitPressed()
	}
	if len(m.popups) > 0 {
		return m.modalKey(msg)
	}
	if m.justShut() || m.arriving(msg) {
		return nil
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
	if top.early(name, m.now()) || top.sudden && name != "esc" || m.hasty(top, msg) {
		m.nudge("One moment: this has only just appeared.")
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
	shown := Local[scroll.Shown](m.ctx, "")
	shown.Rows = 6 // of a pop-up of the application's, whose ScrollMax does not say it
	limit := max(sm.ScrollMax(m.ctx, Size{Cols: m.cols, Rows: m.rows}), 0)
	page := max(shown.Rows-1, 1)
	at := min(m.topPopup().scroll, limit) // the text may have become shorter since
	switch {
	case key.Matches(msg, k.Up):
		at--
	case key.Matches(msg, k.Down):
		at++
	case key.Matches(msg, k.PageUp):
		at -= page
	case key.Matches(msg, k.PageDown):
		at += page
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
		return m.quitPressed()
	case key.Matches(msg, k.Faster):
		m.stepRate(1)
	case key.Matches(msg, k.Slower):
		m.stepRate(-1)
	case key.Matches(msg, k.Back):
		m.digits = ""
	default:
		m.unusedKey(msg)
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
// to the number jump, and then come the keys of [model.wayKeys]. Any other is told that
// it does nothing, or what [Config.OnUnboundKey] says, unless an error would go for that.
func (m *model[S]) unusedKey(msg tea.KeyPressMsg) {
	name := strings.ToLower(msg.String())
	if len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
		m.digitKey(name)
		return
	}
	if m.openWay(msg) {
		return
	}
	var say string
	if f := m.d.cfg.OnUnboundKey; f != nil {
		say = f(m.ctx, name)
	} else {
		say = m.nothingOn(msg)
	}
	m.nudge(say)
}

// nudge says something about a key in the footer, if anything, unless an error would go for that.
func (m *model[S]) nudge(say string) {
	if say != "" && !m.flashBad {
		m.setFlash(say, false, FlashHint)
	}
}

// navKey handles the navigation every page shares and reports whether the key
// was used.
func (m *model[S]) navKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	k := m.d.keys
	switch {
	case key.Matches(msg, k.Up):
		m.step(-1)
	case key.Matches(msg, k.Down):
		m.step(1)
	case key.Matches(msg, k.Right):
		m.movePanel(1)
	case key.Matches(msg, k.Left):
		m.movePanel(-1)
	case key.Matches(msg, k.PageDown):
		m.pageStep(1)
	case key.Matches(msg, k.PageUp):
		m.pageStep(-1)
	case key.Matches(msg, k.Home):
		m.edge(-1)
	case key.Matches(msg, k.End):
		m.edge(1)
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

// title is what the panel's top border says.
func (d panelDef[S]) title() string {
	if d.widget != nil {
		return d.widget.Title
	}
	return d.sec.title
}

// stops reports whether the panel takes the focus: the user can do something in it.
func (d panelDef[S]) stops() bool { return len(d.opts) > 0 || d.isTable() }

// nextStop is the next panel after from that takes the focus, in the direction dir and round at
// the ends. It is from itself when there is no other.
func (p pageDef[S]) nextStop(from, dir int) int {
	n := len(p.panels)
	for step := 1; step <= n; step++ {
		if i := ((from+dir*step)%n + n) % n; p.panels[i].stops() {
			return i
		}
	}
	return from
}

// current is the page or window on screen. It is false in a view, and while the Fallback of
// the page is shown, which has no panels.
func (m *model[S]) current() (p pageDef[S], ok bool) {
	if m.view == "" {
		return m.d.pages[m.page], !m.pageFallback(m.page)
	}
	v := m.d.views[m.view]
	if v.sub == nil || m.subFallback(v) {
		return p, false
	}
	return *v.sub, true
}

// rowHere is the row with that ID, if the page or window the user is on has it, also while the
// Fallback of that is shown.
func (m *model[S]) rowHere(id string) (o Option[S], here bool) {
	p := &m.d.pages[m.page]
	if m.view != "" {
		p = m.d.views[m.view].sub
	}
	if p == nil {
		return o, false
	}
	for _, d := range p.panels {
		if i := slices.IndexFunc(d.opts, func(o Option[S]) bool { return id != "" && o.ID == id }); i >= 0 {
			return d.opts[i], true
		}
	}
	return o, false
}

// menus returns the rows of each panel of the page or window on screen, none for a widget.
func (m *model[S]) menus() [][]Option[S] {
	if p, ok := m.current(); ok {
		return defMenus(p)
	}
	return nil
}

// pageMenus is menus for the tab idx.
func (m *model[S]) pageMenus(idx int) [][]Option[S] {
	if m.pageFallback(idx) {
		return nil // the compact view shows no options, so none can be selected
	}
	return defMenus(m.d.pages[idx])
}

func defMenus[S any](p pageDef[S]) [][]Option[S] {
	out := make([][]Option[S], len(p.panels))
	for i, d := range p.panels {
		out[i] = d.opts
	}
	return out
}

// currentItems is the rows of the panel with the focus, or nil when none has it.
func (m *model[S]) currentItems() []Option[S] {
	if p, ok := m.current(); ok && m.sect >= 0 && m.sect < len(p.panels) {
		return p.panels[m.sect].opts
	}
	return nil
}

// cursorAt is the highlighted row of the panel with the focus.
func (m *model[S]) cursorAt() int { return m.rowIn(m.sect) }

// rowIn is the row of a panel that is highlighted, or was when the focus left it.
func (m *model[S]) rowIn(panel int) int {
	if l := m.list(panel); l != nil {
		return l.where().at
	}
	if panel < 0 || panel >= len(m.cur) {
		return 0
	}
	return m.cur[panel]
}

// setCursor puts the focus on a panel and its cursor on a row, which it counts round at the
// ends, but in a table, where it stops there. A page that scrolls then shows the panel, as high as
// it can be.
func (m *model[S]) setCursor(panel, row int) {
	p, ok := m.current()
	if !ok || panel < 0 || panel >= len(p.panels) || !p.panels[panel].stops() {
		return
	}
	if panel != m.sect {
		if s, ok := m.look(); ok {
			m.top = s.Bring(panel)
		}
	}
	for len(m.cur) < len(p.panels) {
		m.cur = append(m.cur, 0)
	}
	m.sect, m.given = panel, false
	if l := m.list(panel); l != nil {
		l.goTo(row)
		return
	}
	n := len(p.panels[panel].opts)
	m.cur[panel] = (row%n + n) % n
}

// holdFocus gives the focus to the first panel on screen that takes it, until the user has
// chosen one: when a page has just been opened, say, and while there is none where they have
// gone to. Such a focus goes where the page goes. One that is chosen stays on screen, and the
// page goes with it.
func (m *model[S]) holdFocus() {
	p, ok := m.current()
	chosen := !m.given && m.sect >= 0 && m.sect < len(p.panels) && p.panels[m.sect].stops()
	if !ok || chosen || !slices.ContainsFunc(p.panels, panelDef[S].stops) {
		return
	}
	m.given = true
	if s, ok := m.look(); ok {
		m.focusShown(s, 1)
	}
}

// focusShown gives the focus to a panel on screen: the first that takes it, or with dir -1 the
// last. If there is none, no panel has it.
func (m *model[S]) focusShown(s sight[S], dir int) {
	first, end := s.Shown()
	from := first - 1
	if dir < 0 {
		from = end
	}
	m.sect = -1
	if i := s.nextStop(from, dir); i >= first && i < end {
		m.sect = i
	}
}

// step moves up or down in a panel and round at its ends. When there is nothing to move in, it
// shows the next panels of a page that scrolls.
func (m *model[S]) step(dir int) {
	m.digits = ""
	if m.count() > 1 {
		m.setCursor(m.sect, m.cursorAt()+dir)
	} else if s, ok := m.look(); ok {
		m.turn(s, dir)
	}
}

// pageStep moves on by what is on screen. It goes through the rows of the panel with the focus
// and then of those after it, as long as some of them are not on screen, and then to the next
// panels. When there is nothing more it goes to the end of the panel.
func (m *model[S]) pageStep(dir int) {
	m.digits = ""
	s, ok := m.look()
	if !ok {
		return
	}
	key, hidden := scroll.PageDown, func(p scroll.Pos) int { return p.Total - p.At - p.Shown }
	if dir < 0 {
		key, hidden = scroll.PageUp, func(p scroll.Pos) int { return p.At }
	} else if top := s.Bring(m.sect); top != s.Top { // the panel is cut short: first all of it
		m.top, m.given = top, false
		return
	}
	for i := m.sect; i >= 0 && i < len(s.panels); i += dir {
		if pos := s.rows[i]; pos.Shown > 0 && hidden(pos) > 0 {
			m.setCursor(i, pos.Cursor(key, m.rowIn(i)))
			return
		}
	}
	if !m.turn(s, dir) {
		m.edge(dir)
	}
}

// turn shows the next panels of a page that scrolls, or with dir -1 those before, and reports
// whether there are any. The focus goes along.
func (m *model[S]) turn(s sight[S], dir int) bool {
	top := s.Next()
	if dir < 0 {
		top = s.Prev()
	}
	return m.scrollTo(s, top, dir)
}

// scrollTo has the page begin with the row of panels top.
func (m *model[S]) scrollTo(s sight[S], top, dir int) bool {
	if top == s.Top {
		return false
	}
	m.sect, m.given, m.top = -1, false, top
	if s, ok := m.look(); ok {
		m.focusShown(s, dir)
	}
	return true
}

// edge goes to the last row of the panel with the focus, or with dir -1 to the first. When none
// has it, it goes to that end of the page.
func (m *model[S]) edge(dir int) {
	m.digits = ""
	last := m.count() - 1
	if last >= 0 {
		if dir < 0 {
			last = 0
		}
		m.setCursor(m.sect, last)
	} else if s, ok := m.look(); ok {
		top := 0
		if dir > 0 {
			top = s.Last()
		}
		m.scrollTo(s, top, dir)
	}
}

// movePanel moves the focus to the next panel that takes it, on screen or not, keeping each
// panel's own row so switching back returns where it was.
func (m *model[S]) movePanel(dir int) {
	p, ok := m.current()
	if !ok {
		return
	}
	from := m.sect
	if from < 0 { // on from what is on screen, where no panel takes it
		if s, ok := m.look(); ok {
			from, _ = s.Shown()
		}
	}
	if i := p.nextStop(from, dir); i != from {
		m.digits = ""
		m.setCursor(i, m.rowIn(i))
	}
}

// activate runs the highlighted option.
func (m *model[S]) activate() tea.Cmd {
	m.digits = ""
	if l := m.list(m.sect); l != nil {
		l.enter()
		return nil
	}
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
	if m.busy(row) || slices.ContainsFunc(m.opening, row.is) {
		m.setFlash(o.Label+" is still running.", false, FlashHint)
		m.flashRow = row
		return nil
	}
	if slices.ContainsFunc(m.popups, func(p *popup[S]) bool { return p.row.is(row) }) {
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

// cyclePage moves to the next (delta > 0) or previous page, wrapping.
func (m *model[S]) cyclePage(delta int) {
	n := len(m.d.pages)
	if n == 0 {
		return
	}
	m.turnTo(((m.page+delta)%n + n) % n)
	m.syncPage()
}

// turnTo puts page idx in place of the one on screen, each with its cursor.
func (m *model[S]) turnTo(idx int) {
	m.pageCur[m.page] = m.cursor
	m.page, m.cursor = idx, m.pageCur[idx]
	m.digits = ""
}

// gotoPage switches to page idx and, when sect is not negative, focuses a
// menu and row on it. The other menus keep their remembered rows.
func (m *model[S]) gotoPage(idx, sect, row int) {
	if idx < 0 || idx >= len(m.d.pages) {
		return
	}
	if idx != m.page {
		m.release()
	}
	m.turnTo(idx)
	m.syncPage()
	if sect >= 0 && m.view == "" && m.page == idx { // its Session may have led the user elsewhere
		m.setCursor(sect, row)
	}
}

// openView shows a registered view, remembering where it came from.
func (m *model[S]) openView(id string) {
	if id == m.view {
		return
	}
	m.leave(m.view)
	m.stack = append(m.stack, covered{m.view, m.cursor, m.scrolled})
	m.view, m.cursor, m.scrolled, m.digits = id, cursor{}, scrolled{}, ""
	m.arrive("")
	m.syncPage()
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
	if len(m.stack) > 0 {
		m.cursor = m.stack[0].cursor // the page's
	}
	m.view, m.stack, m.scrolled = "", nil, scrolled{}
}

// back returns to the view or page the current view was opened from.
func (m *model[S]) back() {
	if m.view == "" {
		return
	}
	var prev covered
	if n := len(m.stack); n > 0 {
		prev = m.stack[n-1]
		m.stack = m.stack[:n-1]
	}
	m.leave(m.view)
	m.view, m.cursor, m.scrolled, m.digits = prev.view, prev.cursor, prev.scrolled, ""
	if m.view == "" {
		m.syncPage()
		return
	}
	m.enter(m.view)
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
