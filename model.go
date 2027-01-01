package dashygotui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"weak"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/internal/polls"
	"github.com/CeeSmag/dashygotui/internal/said"
	"github.com/CeeSmag/dashygotui/internal/toosmall"
	"github.com/CeeSmag/dashygotui/internal/views"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/layout"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/theme"
)

// Messages the model sends itself. Their types are unexported so nothing
// outside the package can forge them.
type (
	tickMsg         time.Time
	pollDueMsg      struct{}
	stateMsg[S any] struct {
		state S
		err   error
	}
	// notifyMsg is what [Dashboard.Notify] sends: the world changed, refresh.
	notifyMsg struct{}
)

// RefreshIntervals returns the refresh intervals the +/- keys step through,
// fastest first. It returns a fresh slice on every call.
func RefreshIntervals() []time.Duration {
	return []time.Duration{
		100 * time.Millisecond,
		250 * time.Millisecond,
		500 * time.Millisecond,
		time.Second,
		2 * time.Second,
		5 * time.Second,
	}
}

// model is the Bubble Tea model. It owns every piece of mutable dashboard
// state, and only Update changes it.
type model[S any] struct {
	d   *Dashboard[S]
	ctx *Context[S] // handed to every addon callback

	// run is the program's context, used to cancel background work. Bubble Tea
	// commands cannot be created from Update without it.
	run context.Context

	cols, rows int

	state    S
	stateErr error
	ready    bool // a poll has succeeded at least once
	polling  bool // a poll is in flight
	dueSet   bool // a pollDueMsg timer is pending
	repoll   bool // a refresh was asked for while a poll was in flight
	interval time.Duration
	ticks    int

	th            *theme.Theme
	palette       string
	paletteChosen bool // the user or the config picked a palette; no TTY default
	glyphMode     GlyphMode
	bgMode        BackgroundMode
	tty           bool // the TTY glyph set is in use
	spacing       Spacing
	store         Store
	startErr      error // a setting could not be loaded at start

	// Where the user is.
	view    string    // "" is the dashboard pages
	stack   []covered // what to come back to
	page    int
	pageCur []cursor   // where the user was on each page when it was left
	cursor             // where they are on the page or window on screen
	digits  string     // the number typed so far
	arrived arrival[S] // where the search has taken them, see arriving

	popups   []*popup[S]  // the open pop-ups, each opened over the one before; the last is on screen
	callback *callback[S] // the pop-up callback that is running, if any
	keys     int          // how many keys the user has pressed
	key      string       // the last one, or "" after a paste
	keyAt    time.Time    // when that was

	flash      string
	flashBad   bool
	flashUntil time.Time
	flashRow   rowID     // the row the message says is still running, if it says that
	flashID    int       // the message in said that it is, or 0 when it is not kept
	said       []message // what the footer has said, the newest first; see keep
	lastSaid   int       // the id of the newest
	downAt     time.Time // when a poll failed last

	tasks   []weak.Pointer[task] // those that have not ended, oldest first; see task and underWay
	ended   []endedTask          // the last one of each tag, the one that ended last at the end; see remember
	after   *aftermath           // while the end of a task is seen to, what that is
	token   int                  // that of the newest task
	actor   rowID                // the row whose action is running now, if any
	actorAt int                  // the token when that action began: later tasks are its own
	opening []rowID              // the rows whose actions are running now, each run by the one before
	frame   atomic.Uint64        // counts the Updates, each of which draws one; see follow
	working workers              // the functions of tasks that are running now

	finishing workers     // those that must not be stopped
	known     *work.Known // what the library's own addons say of their work
	leaving   *leaving[S] // the question whether to leave, while it is open
	away      away        // for a user who looks somewhere else
	pressing  bool        // a key press is being handled
	shut      time.Time   // when a pop-up last closed by itself

	// queue holds commands that code running inside Update produced without
	// being able to return them (view hooks, for one). Update sends them on.
	queue []tea.Cmd

	locals map[localKey]any // addons' per-dashboard state, see Local

	ends map[string]func() // Session end functions of the views on screen or covered, by view ID

	pageOn  int    // index of the page whose Session is running, or -1 when no page is on screen
	pageEnd func() // that session's end function, if it returned one

	scrolled // how far the open view is

	built *builtBody // the open view's body, built by this Update for the frame after it; see buildBody

	quitting bool
	exit     ExitInfo
}

// cursor is where the user is on a page or in a window. Panels go by their place on the page,
// widgets as well. The rows may be gone for a while: a page that shows its Fallback has none.
type cursor struct {
	sect  int   // the panel with the focus; none has it when the user can do nothing in this one
	given bool  // the user has not chosen it: see holdFocus
	cur   []int // the highlighted row of each panel; one that is missing is the first
	top   int   // the first row of panels on screen, as in [place.Page]

	lists map[int]list // the tables among the panels, each with a cursor of its own
}

// scrolled is how far the body of a view is scrolled.
type scrolled struct {
	viewScroll int // rows scrolled off its top (off the bottom, for a Tail view)
	viewSeq    int // a Tail view's Appended count when last looked at
	viewTotal  int // rows a Tail view's body had when last looked at
}

// covered is a view, or the pages when its name is "", that another view was opened over.
type covered struct {
	view string
	cursor
	scrolled
}

// newModel builds a fresh model on the dashboard. run cancels background work.
func newModel[S any](run context.Context, d *Dashboard[S]) *model[S] {
	m := &model[S]{
		d:        d,
		run:      run,
		interval: d.cfg.Interval,
		store:    d.cfg.Store,
		spacing:  DefaultSpacing(),
		pageCur:  make([]cursor, len(d.pages)),
		palette:  theme.DefaultID,
		pageOn:   -1,
		state:    d.cfg.Initial,
	}
	m.ctx = &Context[S]{m: m}
	*Local[views.Where](m.ctx, "") = views.Where{
		In: func(id string) bool {
			return id == m.view || slices.ContainsFunc(m.stack, func(c covered) bool { return c.view == id })
		},
		Way:    func(id string) string { return d.ref(id, "?") }, // no view has that ID and a row in it
		Named:  m.named,
		PopUps: func() int { return len(m.popups) },
		Again: func() {
			if top := m.topPopup(); top != nil {
				top.key, top.opened, top.keyAt = m.key, m.now(), m.now()
				return
			}
			m.arrive("")
		},
		Anew: func() {
			if top := m.topPopup(); top != nil {
				top.self, top.opened, top.update = !m.pressing, m.now(), m.frame.Load()
			}
		},
		Moves: func(tag string) {
			if top := m.topPopup(); top != nil {
				top.moves = tag
			}
		},
	}
	m.known = Local[work.Known](m.ctx, "")
	m.known.Ended = m.workEnded
	*Local[said.Footer](m.ctx, "") = said.Footer{Hint: func(words string) { m.setFlash(m.wording(words), false, FlashHint) }}
	if d.cfg.Spacing != nil {
		m.spacing = d.cfg.Spacing.Clamp()
	}
	if id := d.cfg.Palette; id != "" {
		m.palette, m.paletteChosen = id, true
	}
	m.glyphMode = d.cfg.Glyphs
	m.bgMode = d.cfg.Background
	m.loadSettings()
	m.rebuildTheme()
	return m
}

// loadSettings overlays the user's saved choices on the configured defaults. A
// store that fails to load leaves the defaults and is reported in the footer.
func (m *model[S]) loadSettings() {
	var sp Spacing
	if ok, err := m.store.Get(storeKeySpacing, &sp); err != nil {
		m.startErr = err
	} else if ok {
		m.spacing = sp.Clamp()
	}
	var id string
	if ok, err := m.store.Get(storeKeyPalette, &id); err != nil {
		m.startErr = err
	} else if ok && id != "" {
		m.palette, m.paletteChosen = id, true
	}
	var gm string
	if ok, err := m.store.Get(storeKeyGlyphs, &gm); err != nil {
		m.startErr = err
	} else if ok {
		m.glyphMode = parseGlyphMode(gm)
	}
	var bm string
	if ok, err := m.store.Get(storeKeyBG, &bm); err != nil {
		m.startErr = err
	} else if ok {
		m.bgMode = parseBackgroundMode(bm)
	}
	var ms int
	if ok, err := m.store.Get(storeKeyInterval, &ms); err != nil {
		m.startErr = err
	} else if ok && ms > 0 {
		m.interval = time.Duration(ms) * time.Millisecond
	}
}

// resolveTTY decides whether the TTY glyph set is in use.
func (m *model[S]) resolveTTY() bool {
	switch m.glyphMode {
	case GlyphsUnicode:
		return false
	case GlyphsTTY:
		return true
	}
	if f := m.d.cfg.DetectTTY; f != nil {
		return f()
	}
	return theme.DetectTTY(m.d.cfg.Getenv)
}

// rebuildTheme resolves the glyph mode and the palette and builds the theme. On
// a TTY with no palette chosen it uses the 16-colour console palette, which the
// Linux console can actually show.
func (m *model[S]) rebuildTheme() {
	m.tty = m.resolveTTY()
	id := m.palette
	if m.tty && !m.paletteChosen {
		id = "console" // the default for a TTY; m.palette keeps the base choice
	}
	m.buildTheme(id)
}

// buildTheme builds the theme for palette id, falling back to the default
// palette when id is unknown. It reports whether id was found.
func (m *model[S]) buildTheme(id string) bool {
	p, ok := theme.Lookup(m.d.palettes, id)
	if !ok {
		p, _ = theme.Lookup(m.d.palettes, theme.DefaultID)
		if p.ID == "" {
			p = theme.Default()
		}
	}
	m.th = theme.New(p, m.tty)
	return ok
}

// applyPalette makes palette id the chosen one and builds the theme from it.
func (m *model[S]) applyPalette(id string) bool {
	ok := m.buildTheme(id)
	m.palette = m.th.Palette.ID
	return ok
}

func (m *model[S]) title() string {
	if m.d.cfg.Title != "" {
		return m.d.cfg.Title
	}
	return "Dashboard"
}

func (m *model[S]) now() time.Time { return m.d.cfg.Clock() }

// Init implements tea.Model. It starts the clock and the first poll.
func (m *model[S]) Init() tea.Cmd {
	if m.startErr != nil {
		m.say(saidError, "settings not loaded: "+m.startErr.Error(), m.startErr.Error())
	}
	for _, id := range m.d.cfg.StartView {
		m.openView(id)
	}
	m.syncPage()
	cmds := []tea.Cmd{m.tickCmd(), m.pollCmd()}
	cmds = append(cmds, m.queue...)
	m.queue = nil
	return tea.Batch(cmds...)
}

func (m *model[S]) tickCmd() tea.Cmd {
	return m.d.cfg.Timer(m.interval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// pollCmd starts a poll unless one is already running or there is nothing to
// poll.
func (m *model[S]) pollCmd() tea.Cmd {
	poll := m.d.cfg.Poll
	if poll == nil || m.polling {
		return nil
	}
	m.polling = true
	Local[polls.Count](m.ctx, "").Last++
	run, limit := m.run, m.d.cfg.PollTimeout
	return func() tea.Msg {
		if limit < 0 {
			s, err := poll(run)
			return stateMsg[S]{state: s, err: err}
		}
		return pollWithin(run, limit, poll)
	}
}

// pollWithin calls poll with a deadline of limit and gives up on it when the
// deadline passes, even if poll ignores its ctx. An abandoned call keeps running
// until poll returns; its result goes into a buffered channel nobody reads, so
// that goroutine always ends.
func pollWithin[S any](run context.Context, limit time.Duration, poll func(context.Context) (S, error)) stateMsg[S] {
	ctx, cancel := context.WithTimeout(run, limit)
	defer cancel()
	done := make(chan stateMsg[S], 1)
	go func() {
		s, err := poll(ctx)
		done <- stateMsg[S]{state: s, err: err}
	}()
	select {
	case msg := <-done:
		return msg
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return stateMsg[S]{err: fmt.Errorf("poll took longer than %s: %w", limit, context.DeadlineExceeded)}
		}
		return stateMsg[S]{err: ctx.Err()}
	}
}

// refresh polls now. A poll already in flight may have read the data before
// whatever prompted this, so it is repeated once when it ends.
func (m *model[S]) refresh() tea.Cmd {
	n := Local[polls.Count](m.ctx, "")
	n.Next = n.Last + 1
	if m.d.cfg.Poll == nil {
		return nil
	}
	if m.polling {
		m.repoll = true
		return nil
	}
	return m.pollCmd()
}

// scheduleDue arranges the next poll one interval from now, once.
func (m *model[S]) scheduleDue() tea.Cmd {
	if m.d.cfg.Poll == nil || m.dueSet {
		return nil
	}
	m.dueSet = true
	return m.d.cfg.Timer(m.interval, func(time.Time) tea.Msg { return pollDueMsg{} })
}

// Update implements tea.Model. Every state change in the dashboard happens
// here, on the Bubble Tea loop.
func (m *model[S]) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.built = nil // handling msg may change what the view's Body returns
	next, cmd := m.update(msg)
	m.holdLists()
	m.holdFocus()
	if !m.quitting {
		m.later(m.attend())
		m.later(m.showSlow())
	}
	m.holdPopup()
	m.holdTail()
	m.later(m.follow())
	if len(m.queue) > 0 {
		cmd = tea.Batch(append([]tea.Cmd{cmd}, m.queue...)...)
		m.queue = nil
	}
	return next, cmd
}

// later queues cmd to be sent with whatever the current Update returns.
func (m *model[S]) later(cmd tea.Cmd) {
	if cmd != nil {
		m.queue = append(m.queue, cmd)
	}
}

func (m *model[S]) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.cols, m.rows = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		return m, m.onTick(time.Time(msg))
	case pollDueMsg:
		m.dueSet = false
		return m, m.pollCmd()
	case stateMsg[S]:
		m.polling = false
		if msg.err != nil {
			m.pollFailed(msg.err)
			m.stateErr = m.maskErr(msg.err)
		} else {
			m.state, m.stateErr, m.ready = msg.state, nil, true
			n := Local[polls.Count](m.ctx, "")
			n.Seen = n.Last
		}
		if m.repoll { // a refresh was asked for mid-poll: the answer may already be stale
			m.repoll = false
			return m, tea.Batch(m.pollCmd(), m.scheduleDue())
		}
		return m, m.scheduleDue()
	case notifyMsg:
		return m, m.refresh()
	case taskMsg:
		return m, m.onTask(msg)
	case firstDoneMsg:
		return m, m.afterFirst(msg)
	case leaveMsg:
		return m, m.goAway(msg)
	case redrawMsg:
		return m, nil // Bubble Tea draws after every message
	case tea.KeyPressMsg:
		return m, m.onKey(msg)
	case tea.PasteMsg:
		if cmd, taken := m.paste(msg.Content); taken {
			return m, cmd
		}
	}
	// Every hook sees every message: hooks run in registration order, which no
	// addon may rely on, so one hook must not be able to hide a message from another.
	var cmds []tea.Cmd
	for _, hook := range m.d.reg.onMsg {
		if cmd := hook(m.ctx, msg); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return m, tea.Batch(cmds...)
}

// onTick advances everything that moves on its own.
func (m *model[S]) onTick(now time.Time) tea.Cmd {
	m.ticks++
	if m.flash != "" && now.After(m.flashUntil) {
		m.setFlash("", false, 0)
	}
	if m.flash == "" {
		m.showPending() // a task still running keeps saying so
	}
	cmds := []tea.Cmd{m.tickCmd()}
	for _, hook := range m.d.reg.onTick {
		if cmd := hook(m.ctx, now); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

// setFlash shows a message in the footer for d, or none when it is empty. It is not kept: that
// is for [model.say].
func (m *model[S]) setFlash(msg string, bad bool, d time.Duration) {
	for i, e := range m.said {
		if e.id == m.flashID && m.now().Sub(e.came) < pause {
			m.said[i].missed = true
		}
	}
	m.flash, m.flashBad, m.flashRow, m.flashID = msg, bad, rowID{}, 0
	m.flashUntil = m.now().Add(d)
}

// ExitInfo reports why the dashboard asked to quit. It is meant for programs
// that embed the model from [Dashboard.Model] and for the dashtest package:
// assert the model to interface{ ExitInfo() ExitInfo }.
func (m *model[S]) ExitInfo() ExitInfo { return m.exit }

func (m *model[S]) quit(info ExitInfo) tea.Cmd {
	m.exit = info
	m.quitting = true
	return tea.Quit
}

// View implements tea.Model. The mouse is never captured, so the terminal
// keeps selection and copy.
func (m *model[S]) View() tea.View {
	v := tea.NewView(m.render(m.cols, m.rows))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeNone
	v.WindowTitle = m.windowTitle()
	if m.bgMode != BackgroundOff {
		if bg, fg, ok := m.th.Backdrop(); ok {
			v.BackgroundColor, v.ForegroundColor = bg, fg
		}
	}
	return v
}

// render is the frame as one string: rows lines of cols cells joined by
// newlines.
func (m *model[S]) render(cols, rows int) string {
	if cols <= 0 || rows <= 0 {
		return ""
	}
	frame := panel.Frame(m.screen(cols, rows), cols, rows)
	if m.bgMode == BackgroundPaint {
		frame = m.th.Paint(frame)
	}
	return strings.Join(frame, "\n")
}

// screen builds the active page or view and, when one is open, the pop-up over
// it.
func (m *model[S]) screen(cols, rows int) []string {
	if cols < layout.MinCols || rows < layout.MinRows {
		quit := cmp.Or(m.keyLabel(m.d.keys.Quit), m.keyLabel(m.d.keys.Force))
		if m.leaving != nil {
			return toosmall.Say(m.th, cols, rows, m.smallWords(quit))
		}
		return toosmall.Notice(m.th, cols, rows, layout.MinCols, layout.MinRows, quit)
	}
	var s []string
	if m.view != "" {
		s = m.viewScreen(cols, rows)
	} else {
		s = m.dashScreen(cols, rows)
	}
	if m.asks() {
		return panel.Overlay(panel.Frame(s, cols, rows), m.box(Size{Cols: cols, Rows: rows}), cols, rows)
	}
	if top := m.topPopup(); top != nil {
		box := top.modal.Render(m.ctx, Size{Cols: cols, Rows: rows})
		return panel.Overlay(panel.Frame(s, cols, rows), box, cols, rows)
	}
	return s
}

// formatInterval renders a refresh interval for the footer, e.g. "1s", "250ms".
func formatInterval(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%gs", d.Seconds())
}
