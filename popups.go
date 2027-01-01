package dashygotui

import (
	"slices"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// OpenModal shows modal over the current page, replacing any open one, and
// those it was opened over. To come back to the open one, use
// [Context.PushModal].
func (c *Context[S]) OpenModal(mod Modal[S]) { c.m.openPopup(mod) }

// PushModal shows modal over the open one, which stays as it is underneath: its
// text, its highlighted entry and its scroll offset. [Context.PopModal], which is
// what Esc does in the ready-made pop-ups, comes back to it; accepting closes them
// all. With none open it is [Context.OpenModal].
//
// A ready-made pop-up closes itself before it calls back. In the callback for
// Enter, such as an editor's Submit, it still counts as the open one, so the steps
// of a flow go back one by one. That includes a question: when its OnAccept has
// started the work, open what comes next with [Context.OpenModal], or Esc leads back
// to the question and Enter does it all again. After a save it does not count: what is
// saved is done.
//
// No pop-up is answered by a key that was not meant for it. The key that opened it does
// nothing in it for the first 0.7 seconds, or for as long as it is held down, unless another
// key has been pressed in it, or it is a letter and the pop-up has a text field (see
// [PasteModal]). One that opens by itself, and not at a key press, takes no Enter that soon,
// whatever was pressed before. And one that the
// end of a task opens while the user is at the keys, from a then, a [Hook]'s Result or
// another pop-up, takes no key but Esc until they have paused for a second.
func (c *Context[S]) PushModal(mod Modal[S]) { c.m.pushPopup(mod) }

// CloseModal dismisses the open modal, if any, and those it was opened over.
func (c *Context[S]) CloseModal() { c.m.popups = nil }

// PopModal dismisses the open modal and shows the one it was opened over with
// [Context.PushModal], if any. In a callback of a pop-up that has closed itself,
// such as an editor's OnSaved, it returns to the one that pop-up was opened over.
func (c *Context[S]) PopModal() { c.m.popPopup() }

// ModalDepth is the number of open modals: 0 for none, and more than 1 when
// [Context.PopModal] comes back to one. A pop-up of your own can word its Esc
// hint with it, and a [Hook] can tell whether the user is busy in one. The question whether
// to leave while something is under way counts as well.
func (c *Context[S]) ModalDepth() int {
	if c.m.leaving != nil {
		return len(c.m.popups) + 1
	}
	return len(c.m.popups)
}

// Ask shows question and runs yes once the user accepts it; closing it any other
// way does nothing more. A question is a pop-up that calls [Context.Accept]: a
// modal.Confirm with no OnAccept, a modal.Typed with no OnConfirm, or one of your
// own. A pop-up that is already open waits beneath the question and comes back
// when it closes, as it was; one that has closed itself to call back comes back
// only when the question is not accepted. A nil question runs yes at once.
//
// A row that asks is busy with the tasks that yes starts, as if it had started
// them itself.
func (c *Context[S]) Ask(question Modal[S], yes func(*Context[S]) tea.Cmd) tea.Cmd {
	return c.m.ask(question, yes)
}

// Accept closes the open pop-up and carries on with what it was asked for: the yes
// of [Context.Ask], or the Run or Do of the row or shortcut whose Ask it is. When
// it was not opened to ask anything, asked is false and it stays open. Accept is for
// pop-ups of your own; the ready-made ones call it.
func (c *Context[S]) Accept() (cmd tea.Cmd, asked bool) { return c.m.accept() }

// ModalScroll is the scroll offset of the open modal.
func (c *Context[S]) ModalScroll() int {
	if top := c.m.topPopup(); top != nil {
		return top.scroll
	}
	return 0
}

// SetModalScroll sets the scroll offset of the open modal.
func (c *Context[S]) SetModalScroll(v int) {
	if top := c.m.topPopup(); top != nil {
		top.scroll = max(v, 0)
	}
}

// popup is an open pop-up. What it holds, such as the text typed into it, is in the
// [Modal] value itself, so a pop-up shown again is as it was left.
type popup[S any] struct {
	modal  Modal[S]
	scroll int
	by     opener
	sudden bool   // it came while the user was at the keys, who have not paused since
	self   bool   // it came by itself, and not at a key press: see hasty
	moves  string // the tag of the task that it shows with something that moves, see [model.follow]
	update uint64 // the Update that opened it, or that it turned to something else in

	// The key pressed last before it opened, until that is pressed again and means it, see
	// early. When it opened, and when that key last came.
	key           string
	opened, keyAt time.Time

	// For a question: what to do once it is accepted, the row whose tasks those
	// are, the pop-up whose callback asks, and whether what it was asked over had closed
	// itself by then.
	yes    func(*Context[S]) tea.Cmd
	row    rowID
	asker  *popup[S]
	closed bool
}

// callback is the pop-up callback that is running.
type callback[S any] struct {
	of     *popup[S]   // whose it is, open or not; nil for a question that no pop-up asked
	stack  []*popup[S] // the pop-ups that were open when it began, less those it has left
	result bool        // it was given a result: a pop-up that it closes is done, and not gone back to
}

// pause is how long the user must leave the keys alone to have seen what came up
// meanwhile.
const pause = time.Second

// opener is what has declared a pop-up as its Modal or Ask: a row, or the
// [ScopeEverywhere] shortcut on key. It is zero for any other pop-up.
type opener struct {
	row rowID
	key string
}

// topPopup is the pop-up on screen, or nil when none is open.
func (m *model[S]) topPopup() *popup[S] {
	if len(m.popups) == 0 {
		return nil
	}
	return m.popups[len(m.popups)-1]
}

// newPopup makes a pop-up that is about to open.
func (m *model[S]) newPopup(mod Modal[S]) *popup[S] {
	now := m.now()
	p := &popup[S]{modal: mod, self: !m.pressing, key: m.key, opened: now, keyAt: now, update: m.frame.Load()}
	if p.sudden = m.after != nil && m.after.typing; p.self && p.key == "esc" {
		p.key = "" // it closes whatever came by itself
	}
	return p
}

// How long after a pop-up has opened the key that opened it may come once more because it
// was pressed twice, or is held down: a held key is repeated after 660 ms at most, and
// then many times a second.
const (
	twice = 700 * time.Millisecond
	held  = 150 * time.Millisecond
)

// early reports whether the key called name, pressed now, comes too early to be an answer:
// it is the one that opened p, pressed twice or still held down. On a clock that stands
// still, as in a test, nothing is early. Nor is a letter in a pop-up with a text field: there
// it answers nothing, and the user would not see that it is missing. Once the user has pressed
// another key in answer to p, and not just in passing, they have seen it.
func (p *popup[S]) early(name string, now time.Time) bool {
	if name != p.key && now.Sub(p.opened) >= held {
		p.key = ""
	}
	if name == "" || name != p.key {
		return false
	}
	if _, typing := p.modal.(PasteModal[S]); typing && utf8.RuneCountInString(name) == 1 {
		return false
	}
	last := p.keyAt
	p.keyAt = now
	if !now.Equal(p.opened) && (now.Sub(p.opened) < twice || now.Sub(last) < held) {
		return true
	}
	p.key = ""
	return false
}

// accepts reports whether msg is an Enter, or another key that says yes. In a text field only Enter does.
func (m *model[S]) accepts(p *popup[S], msg tea.KeyPressMsg) bool {
	_, typing := p.modal.(PasteModal[S])
	return msg.String() == "enter" || !typing && key.Matches(msg, m.d.keys.Select)
}

// hasty reports whether msg accepts a pop-up that came by itself so lately that the user cannot have
// read it. That key is early then for as long as it is held down. On a clock that stands still, as in a
// test, none is.
func (m *model[S]) hasty(p *popup[S], msg tea.KeyPressMsg) bool {
	now := m.now()
	ago := now.Sub(p.opened)
	if !p.self || !m.accepts(p, msg) || ago <= 0 || ago >= twice {
		return false
	}
	p.key, p.keyAt = msg.String(), now
	return true
}

// again implements [views.Where].Again.
func (m *model[S]) again() {
	if top := m.topPopup(); top != nil {
		top.key, top.opened, top.keyAt = m.key, m.now(), m.now()
		return
	}
	m.arrive("")
}

// anew implements [views.Where].Anew.
func (m *model[S]) anew() {
	top, now := m.topPopup(), m.newPopup(nil)
	if top == nil {
		return
	}
	if !m.pressing && top.update != now.update { // one that has opened in this Update knows all that
		top.key, top.opened, top.keyAt, top.sudden = now.key, now.opened, now.keyAt, false
	}
	top.self, top.update = true, now.update
}

// openPopup shows mod in place of every open pop-up.
func (m *model[S]) openPopup(mod Modal[S]) {
	m.release()
	m.popups = nil
	if mod != nil {
		m.popups = []*popup[S]{m.newPopup(mod)}
	}
}

// pushPopup shows mod over the open pop-ups.
func (m *model[S]) pushPopup(mod Modal[S]) {
	if mod == nil {
		return
	}
	m.release()
	m.push(m.newPopup(mod))
}

// push puts p over the open pop-ups, or, when they have closed themselves to call
// back on a key, over those.
func (m *model[S]) push(p *popup[S]) {
	under := m.popups
	if cb := m.callback; len(under) == 0 && cb != nil && !cb.result {
		under = cb.stack
	}
	m.popups = append(slices.Clone(under), p)
}

// popPopup leaves the pop-up on screen, or the one a callback running now belongs
// to when it has closed itself, for the one it was opened over.
func (m *model[S]) popPopup() {
	rest := m.popups
	if len(rest) == 0 && m.callback != nil {
		rest = m.callback.stack
	}
	m.popups = rest[:max(len(rest)-1, 0)]
	if m.callback != nil {
		m.callback.stack = m.popups // what is left for good is not gone back to
	}
}

// startCallback begins a callback of p, which ends when the returned function is called.
// result says that it is given a result, not a key.
func (m *model[S]) startCallback(p *popup[S], result bool) (done func()) {
	m.callback = &callback[S]{of: p, stack: m.popups, result: result}
	return func() { m.callback = nil }
}

// paste gives pasted text to the pop-up on screen, if that takes any.
func (m *model[S]) paste(text string) (cmd tea.Cmd, taken bool) {
	m.keyPressed("")
	top := m.topPopup()
	if m.asks() {
		return nil, true // the question is over what the user was typing in
	}
	if m.tooSmall() {
		return nil, false
	}
	if top == nil {
		at := m.viewSpot()
		if at == nil || !at.find.Typing() {
			return nil, false
		}
		at.find.Paste(text)
		return nil, true
	}
	if top.sudden {
		return nil, true // it was meant for what the user was typing in
	}
	defer m.startCallback(top, false)()
	switch mod := top.modal.(type) {
	case PasteModal[S]:
		return mod.HandlePaste(m.ctx, text), true
	case findModal[S]:
		return nil, mod.TakePaste(m.ctx, text)
	}
	return nil, false
}

// findModal is a list, the modal.Choice, that takes a paste only while the user looks for
// something in it, and says whether it did. It is no [PasteModal]: a letter may do something in it.
type findModal[S any] interface {
	TakePaste(ctx *Context[S], text string) (taken bool)
}

// keyPressed notes that the user is at the keys: name is the key, or "" for a paste. When
// they had paused before this one, they have seen the pop-ups that are open.
func (m *model[S]) keyPressed(name string) {
	m.sawErrors()
	now := m.now()
	if now.Sub(m.keyAt) >= pause {
		for _, p := range m.popups {
			p.sudden = false
		}
		if m.leaving != nil {
			m.leaving.opened.sudden = false
		}
	}
	m.away.news, m.away.done = "", ""
	m.keys++
	m.key, m.keyAt = name, now
}

// popupResult offers a task's result to the open pop-ups: first the one that started the
// task, if any did, then from the top down.
func (m *model[S]) popupResult(res TaskResult, starter *popup[S]) (handled bool, cmd tea.Cmd) {
	order := slices.Clone(m.popups)
	slices.Reverse(order)
	if i := slices.Index(order, starter); i > 0 {
		order = slices.Insert(slices.Delete(order, i, i+1), 0, starter)
	}
	for _, p := range order {
		if !slices.Contains(m.popups, p) {
			continue // one before it has closed it
		}
		if handled, cmd = m.giveResult(p, res); handled {
			return true, cmd
		}
	}
	return false, nil
}

// giveResult gives a task's result to p. Covered or closed, it acts as if it were on screen,
// and those above it, or all when it is closed, are put back over whatever it leaves: an
// editor whose save ends under a "Quit?" does not take the question away.
func (m *model[S]) giveResult(p *popup[S], res TaskResult) (handled bool, cmd tea.Cmd) {
	rm, ok := p.modal.(ResultModal[S])
	if !ok {
		return false, nil
	}
	n := slices.Index(m.popups, p) + 1 // 0 when it is closed
	above := m.popups[n:]
	m.popups = m.popups[:n]
	done := m.startCallback(p, true)
	handled, cmd = rm.OnResult(m.ctx, res)
	done()
	m.popups = append(slices.Clone(m.popups), above...)
	return handled, cmd
}

// holdPopup lets a pop-up that scrolls see to its scroll offset: its text may have
// become longer or shorter. It runs after every message.
func (m *model[S]) holdPopup() {
	if top := m.topPopup(); top != nil && !m.tooSmall() {
		if sm, ok := top.modal.(ScrollableModal[S]); ok {
			sm.ScrollMax(m.ctx, Size{Cols: m.cols, Rows: m.rows})
		}
	}
}

// openOnce runs what a row or a [ScopeEverywhere] shortcut does, unless the pop-up it
// declares in modal or ask is up already: both can be reached over a pop-up, and two
// "Quit?" on top of each other help nobody. Without either it is run every time, so
// an application can quit on the second press.
func (m *model[S]) openOnce(by opener, modal, ask func(*Context[S]) Modal[S], run func() tea.Cmd) tea.Cmd {
	if modal == nil && ask == nil {
		return run()
	}
	if slices.ContainsFunc(m.popups, func(p *popup[S]) bool { return p.by == by }) {
		return nil
	}
	before := len(m.popups)
	cmd := run()
	// With nothing to ask, what is open now is the work of a Run, not the question.
	if top := m.topPopup(); len(m.popups) > before && (ask != nil) == (top.yes != nil) {
		top.by = by
	}
	return cmd
}

// forceQuit is opener.key for what [Config.OnForceQuit] opens. No key is called that.
const forceQuit = "force quit"

// askForceQuit calls f, which is [Config.OnForceQuit]. A pop-up that it pushes takes the
// place of the one it pushed when the key was last pressed.
func (m *model[S]) askForceQuit(f func(*Context[S]) tea.Cmd) tea.Cmd {
	before := slices.Clone(m.popups)
	cmd := f(m.ctx)
	if top := m.topPopup(); top != nil && !slices.Contains(before, top) {
		m.popups = slices.DeleteFunc(slices.Clone(m.popups), func(p *popup[S]) bool { return p.by.key == forceQuit })
		top.by.key = forceQuit
	}
	return cmd
}

// ask implements [Context.Ask]: it pushes a question, and keeps the row that asks.
func (m *model[S]) ask(question Modal[S], yes func(*Context[S]) tea.Cmd) tea.Cmd {
	if question == nil {
		return yes(m.ctx)
	}
	p := m.newPopup(question)
	p.yes, p.row, p.closed = yes, m.actor, len(m.popups) == 0
	if m.callback != nil {
		p.asker = m.callback.of
	}
	m.push(p)
	return nil
}

// accept implements [Context.Accept]. The question alone goes, and yes carries on
// where it was asked: over what was open then, or had closed itself.
func (m *model[S]) accept() (cmd tea.Cmd, asked bool) {
	q := m.topPopup()
	if q == nil || q.yes == nil {
		return nil, false
	}
	if m.callback == nil { // not called by the question itself
		defer func() { m.callback = nil }()
	}
	m.popups = m.popups[:len(m.popups)-1]
	m.callback = &callback[S]{of: q.asker, stack: m.popups}
	if q.closed {
		m.popups = nil
	}
	defer m.actFor(q.row)()
	return q.yes(m.ctx), true
}
