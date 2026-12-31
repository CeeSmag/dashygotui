package dashygotui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/internal/said"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// This file is what the footer has said: what is kept of it, which errors nobody has seen, and
// the list that [KeyMap].Messages opens. It is in memory only: what is said can be private.

// saidKind is what a message is. From saidError on it is an error.
type saidKind int

const (
	saidNote    saidKind = iota // something to know
	saidResult                  // something was done
	saidStopped                 // or was stopped: that looks like an error, but somebody wanted it
	saidError
	saidPoll // the state could not be read
)

// How many messages are kept, of errors and of the others each, and how many bytes of one. A
// dashboard runs for weeks: this is all it can come to.
const (
	saidMost = 50
	saidLong = 2000
)

// message is one that the footer has shown, or would have if there had been room.
type message struct {
	id          int // never 0
	kind        saidKind
	text        string
	why         string // the part of it that a later message may repeat
	update      uint64 // the Update that said it
	times       int
	first, last time.Time

	unseen bool      // it is an error, and nobody has seen it
	came   time.Time // into the footer
	missed bool      // it was gone from there before anybody could read it
}

func (e message) bad() bool { return e.kind >= saidError }

// hider is an addon that stands for the value of a Secret setting. ready says that the state is one
// that was polled: before that it may be empty, and only a value from the Store is known.
type hider[S any] interface {
	Hidden(c *Context[S], ready bool) string
}

// masked is s without what a Secret hides, and with the rows it names (see [model.named]). The engine
// asks for it wherever an application's words come in, so that nothing behind that has to think of it.
func (m *model[S]) masked(s string) string {
	secrets := slices.Clone(Local[said.Footer](m.ctx, "").Secrets)
	for _, value := range m.d.reg.hidden {
		secrets = append(secrets, value(m.ctx, m.ready || m.d.cfg.Poll == nil))
	}
	return m.named(said.Without(s, secrets...))
}

// maskedError is an error whose text had a secret in it, or named a row.
type maskedError struct {
	error
	text string
}

func (e maskedError) Error() string { return e.text }
func (e maskedError) Unwrap() error { return e.error }

// maskErr is err itself, unless there is a secret in its text, or it names a row.
func (m *model[S]) maskErr(err error) error {
	if err != nil {
		if s := m.masked(err.Error()); s != err.Error() {
			return maskedError{err, s}
		}
	}
	return err
}

// wording is s as the footer says and keeps it. Of a long one the end stays, which often helps most.
func (m *model[S]) wording(s string) string {
	const half = saidLong/2 - 10
	if s = m.masked(harmless.Line(s)); len(s) > saidLong {
		s = strings.ToValidUTF8(s[:half], "") + " [...] " + strings.ToValidUTF8(s[len(s)-half:], "")
	}
	return s
}

// say shows a message in the footer and keeps it. why is the part of it that a later one may
// repeat with more words, if that is not all: the error, without what was said before it.
func (m *model[S]) say(kind saidKind, msg, why string) {
	mark, d := m.th.G.Cross+" ", FlashResult
	switch kind {
	case saidNote:
		mark, d = "", FlashHint
	case saidResult:
		mark = m.th.G.Check + " "
	}
	msg = m.wording(msg)
	if msg != "" {
		m.keep(kind, msg, cmp.Or(m.wording(why), msg))
	} else if len(m.said) > 0 && m.said[0].update == m.frame.Load() {
		m.said[0].unseen = false // who takes away what has only just been said has a place of its own for it
	}
	m.setFlash(mark+msg, kind >= saidStopped, d)
	if msg != "" {
		m.flashID, m.said[0].missed = m.said[0].id, false
	}
}

// flashResult shows the outcome of an action: a tick for success, a cross and the reason for a
// failure. msg is what a success says, so with an error it would not be true.
func (m *model[S]) flashResult(msg string, err error) {
	switch {
	case errors.Is(err, ErrStopped):
		m.say(saidStopped, err.Error(), "")
	case err != nil:
		m.say(saidError, err.Error(), "")
	case msg != "":
		m.say(saidResult, msg, "")
	}
}

// pollFailed says why once, when the data goes stale, unless a message of the application's is
// up, which says more. The STALE marker in the footer stays either way.
func (m *model[S]) pollFailed(err error) {
	msg := "poll failed: " + err.Error()
	if m.stateErr == nil && (m.flash == "" || m.showingPending()) {
		m.say(saidPoll, msg, "")
	} else {
		m.keep(saidPoll, m.wording(msg), "poll failed")
		m.said[0].missed = true
	}
	m.downAt = m.now()
}

// keep puts a message before the others. One that was there already is counted, and one that at
// once repeats the last one with more words takes its place.
func (m *model[S]) keep(kind saidKind, msg, why string) {
	// A poll that fails all night, or works only now and then, is one trouble and told once.
	news := kind != saidPoll || m.stateErr == nil && m.now().Sub(m.downAt) >= time.Minute
	now := m.now()
	m.lastSaid++
	e := message{id: m.lastSaid, kind: kind, text: msg, why: why, update: m.frame.Load(), times: 1, first: now, last: now,
		came: now, unseen: news && kind >= saidError}
	about := m.labelOf(m.actor)
	if m.after != nil {
		about = cmp.Or(m.after.label, about)
	}
	if kind != saidNote && !strings.Contains(msg, about) {
		e.text = about + ": " + msg // "exit status 1" alone says little the next morning
	}
	if len(m.said) > 0 {
		o := m.said[0]
		atOnce := o.update == e.update
		slides := m.callback != nil && o.id == m.flashID && o.times == 1 && o.kind == saidNote && kind == saidNote // under a slider
		switch {
		case atOnce && o.bad() == e.bad() && strings.Contains(o.text, why):
			return // it says this already
		case atOnce && (e.bad() || !o.bad()) && strings.Contains(e.text, o.why), slides:
			e.times, e.first = o.times, o.first
			m.said = slices.Delete(m.said, 0, 1)
		}
	}
	if i := slices.IndexFunc(m.said, e.repeats); i >= 0 {
		o := m.said[i]
		e.id, e.times = o.id, o.times+e.times
		if o.first.Before(e.first) {
			e.first = o.first
		}
		if !news {
			e.unseen, e.missed = o.unseen, o.missed
		}
		if !news || o.id == m.flashID {
			e.came = o.came // it has been there all the time
		}
		m.said = slices.Delete(m.said, i, i+1)
	}
	alike := 0
	m.said = slices.DeleteFunc(slices.Insert(m.said, 0, e), func(o message) bool {
		if o.bad() == e.bad() {
			alike++
		}
		return o.bad() == e.bad() && alike > saidMost
	})
}

// repeats reports whether o says the same. A poll may fail with another port or time in its
// words on every try, so a number is as good as another there.
func (e message) repeats(o message) bool {
	number := func(w string) bool { return strings.ContainsAny(w, "0123456789") }
	alike := func(a, b string) bool { return a == b || number(a) && number(b) }
	return e.kind == o.kind && (e.text == o.text || e.kind == saidPoll && slices.EqualFunc(strings.Fields(e.text), strings.Fields(o.text), alike))
}

// sawErrors settles which errors the user has seen. It is called for every key press, before that
// does anything, while m.keyAt is still the time of the one before: a key is all that the
// dashboard knows of whoever sits there.
//
// An error is seen when it could be read for a second and
//   - a key comes while it is still in the footer, or
//   - it was the answer to a key, and the next one comes within half a minute: people read what
//     they have waited for with their hands off the keys, or
//   - it stands on screen elsewhere: in the question whether to leave, or in a pop-up that has
//     come with it.
//
// All others have come and gone while nobody was there, and stay unseen until the list is opened.
func (m *model[S]) sawErrors() {
	const reacts, reads = 2 * time.Second, 30 * time.Second
	for i, e := range m.said {
		since, afterKey := m.now().Sub(e.came), e.came.Sub(m.keyAt)
		inFooter := e.id == m.flashID
		answer := !e.missed && -pause < afterKey && afterKey < reacts && since < reads
		inQuestion := m.asks() && strings.Contains(m.leaving.why, strings.TrimRight(e.why, ". "))
		inPopup := len(m.popups) > 0 && m.topPopup().update == e.update
		if e.unseen && since >= pause && (inQuestion || inPopup || (inFooter || answer) && m.footerShown()) {
			m.said[i].unseen = false
		}
	}
}

// footerShown reports whether the footer is on screen: a pop-up may be as high as the terminal.
func (m *model[S]) footerShown() bool {
	size, top := Size{Cols: m.cols, Rows: m.rows}, m.topPopup()
	switch {
	case m.tooSmall():
		return false
	case m.asks():
		return len(m.box(size)) < m.rows
	}
	return top == nil || len(top.modal.Render(m.ctx, size)) < m.rows
}

// unseenMark is how the footer, cols cells wide, says that there are errors nobody has seen,
// beside the one it shows: "[!] 1 error", or "[!]" where that would push out hints that go after
// the help. Only what a view cannot do without goes before it. Over a pop-up, where the key does
// nothing, it is not named. Where the application has it there is no mark: nobody could follow it.
func (m *model[S]) unseenMark(hints []panel.Hint, cols int) string {
	n, name := 0, m.offered(m.d.keys.Messages, hints)
	for _, e := range m.said {
		if e.unseen && e.id != m.flashID {
			n++
		}
	}
	if n == 0 || name == "" {
		return ""
	}
	words, key := "1 error", "["+name+"]"
	if n > 1 {
		words = fmt.Sprintf("%d errors", n)
	}
	room := func(prio int) int { return cols - modeRest(nil) - hintCols(hints, prio) - len("  ") } // beside those hints
	switch {
	case len(m.popups) > 0 || m.asks():
		return " " + m.th.Red.Render(words) + " "
	case text.Width(key+" "+words) <= room(helpPrio+1):
		return " " + m.th.Key.Render(key) + " " + m.th.Red.Render(words) + " "
	case text.Width(key) <= room(90):
		return " " + m.th.Red.Render(key) + " "
	}
	return ""
}

// saidScreen is the list of what the footer has said. It holds only where the user is in it.
type saidScreen[S any] struct {
	id   int // of the highlighted message
	past int // how many lines of it are scrolled off, when there is no room for all of it
}

// openSaid opens the list at the newest error that nobody has seen. Then somebody has.
func (m *model[S]) openSaid() {
	s := &saidScreen[S]{}
	for i, e := range m.said {
		if s.id == 0 && e.unseen {
			s.id = e.id
		}
		m.said[i].unseen = false
	}
	m.pushPopup(s)
}

// at is the place of the highlighted message, or of the newest when that is no longer kept.
func (s *saidScreen[S]) at(m *model[S]) int {
	return max(slices.IndexFunc(m.said, func(e message) bool { return e.id == s.id }), 0)
}

// HandleKey implements [Modal].
func (s *saidScreen[S]) HandleKey(c *Context[S], msg tea.KeyPressMsg) tea.Cmd {
	m, k, name := c.m, c.m.d.keys, msg.String()
	switch {
	case slices.Contains([]string{"esc", "enter", "space", "b", "q"}, name), key.Matches(msg, k.Back, k.Quit, k.Select, k.Messages):
		c.PopModal()
		return nil
	case len(m.said) == 0:
		return nil
	case name == "y":
		m.setFlash("Copied, if your terminal allows it.", false, FlashHint)
		e := m.said[s.at(m)]
		stamp := func(t time.Time) string { return t.Format(time.DateTime) }
		return tea.SetClipboard(stamp(e.last) + " " + map[bool]string{true: "ERROR "}[e.bad()] + e.whole(stamp))
	}
	box, _, high := s.lay(c, c.Size())
	for i, b := range [...]key.Binding{scroll.Up: k.Up, scroll.Down: k.Down, scroll.PageUp: k.PageUp, scroll.PageDown: k.PageDown, scroll.Home: k.Home, scroll.End: k.End} {
		if !key.Matches(msg, b) {
			continue
		}
		// First through one that there is no room for, then on to the next.
		move := scroll.Key(i)
		if to := scroll.From(s.past, high, box.Pos.Shown).Scroll(move); to != s.past && move < scroll.Home {
			s.past = to
			break
		}
		s.id, s.past = m.said[scroll.Pos{Shown: box.Pos.Shown - high + 1, Total: len(m.said)}.Cursor(move, s.at(m))].id, 0
	}
	return nil
}

// lay lays the list out for a terminal of the given size, w cells wide, with the footer left in
// sight: each message on one line, but the highlighted one whole, on high lines.
func (s *saidScreen[S]) lay(c *Context[S], size Size) (box scroll.Box, w, high int) {
	m, th, from, bad, lines := c.m, c.m.th, 0, 0, []string(nil)
	if w = min(96, size.Cols-4); w < 30 { // as in the pop-ups of package modal
		w = size.Cols
	}
	clock := func(t time.Time) string { // with the day if that was another
		if t.Format(time.DateOnly) == c.Now().Format(time.DateOnly) {
			return t.Format(time.TimeOnly)
		}
		return t.Format("Jan 02 15:04")
	}
	move := strings.TrimLeft(m.pairLabel(m.d.keys.Up, m.d.keys.Down)+" move, ", " ")
	box = scroll.Box{Title: "Messages", Notes: []string{move + "y copies it, Esc closes", "y copies it, Esc closes", "y copy, Esc close"}}
	if len(m.said) == 0 {
		lines, box.Notes = text.Wrap("There have been no messages since the dashboard was started.", max(w-4, 1)), []string{"Esc closes"}
	}
	for i, e := range m.said {
		mark, style := " ", lipgloss.NewStyle()
		switch {
		case e.bad():
			bad++
			mark, style, box.Badge = th.Red.Render(th.G.Cross), th.Amber, th.Red.Render(fmt.Sprintf("%d went wrong", bad))
		case e.kind == saidResult:
			mark = th.Green.Render(th.G.Check)
		}
		at := text.Pad(clock(e.last), len(clock(m.said[len(m.said)-1].last))) // the oldest has the widest
		head := " " + th.Muted.Render(at) + " " + mark + " "
		room := max(w-5-text.Width(head), 1)
		if i != s.at(m) {
			lines = append(lines, " "+head+style.Render(th.Trunc(e.whole(clock), room)))
			continue
		}
		from, head = len(lines), th.Key.Render(th.Pointer())+head
		for _, l := range text.Wrap(e.whole(clock), room) {
			lines = append(lines, head+style.Render(l))
			head = strings.Repeat(" ", text.Width(head))
		}
		high = len(lines) - from
	}
	rows := max(size.Rows-3, 1)
	box.Pos = scroll.From(from+s.past-max(rows-high, 0)/2, len(lines), rows)
	box.Body = lines[box.Pos.At : box.Pos.At+box.Pos.Shown]
	return box, w, high
}

// whole is the message, with how often it was said and since when, as clock writes that.
func (e message) whole(clock func(time.Time) string) string {
	if e.times == 1 {
		return e.text
	}
	return fmt.Sprintf("%s (%d times since %s)", e.text, e.times, clock(e.first))
}

// Render implements [Modal].
func (s *saidScreen[S]) Render(c *Context[S], size Size) []string {
	box, w, _ := s.lay(c, size)
	return box.Draw(c.m.th, w, len(box.Body)+2)
}
