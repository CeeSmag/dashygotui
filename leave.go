package dashygotui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// This file is about a user who goes away while something is under way: one who leaves, who is
// asked first, and one who only looks somewhere else, for whom the title of the terminal says
// how it goes. Both hear of what they have been told of before: work with a name.

// brief is how long something may be under way before a user who leaves is asked about it, and
// before the title names it. The saving of a setting is over before anybody has read a question.
const brief = 2 * time.Second

// going is one thing that is under way and has a name.
type going struct {
	name  string
	how   string    // how far it is, in a few characters
	title string    // both, for the title of the terminal
	since time.Time // when it began; zero for what takes long in any case
	firm  bool      // it must not be stopped halfway
	part  bool      // it is the job that a list is doing, which is there as well
	done  bool      // it is a list that only looks whether its last job has worked
}

// goingOn lists what is under way, lists of jobs first. needs is a step of such a list that
// waits for the user, if there is one.
func (m *model[S]) goingOn() (now []going, needs string) {
	var parts []string
	for _, r := range m.known.Runs() {
		switch {
		case r.Where != "":
			now = append(now, going{name: r.Label, how: r.Where, title: r.Where + ", " + r.Label, since: r.Since, done: !r.Since.IsZero()})
			parts = append(parts, r.Task)
		case r.Needs != "":
			needs = cmp.Or(needs, r.Label+": "+r.Needs)
		}
	}
	for t := range m.underWay() {
		g := going{name: m.nameOf(t), how: work.Took(m.now().Sub(t.Began)), since: t.Began, firm: t.firm, part: slices.Contains(parts, t.tag)}
		g.title = "Working: " + g.name
		if pct := percent(t.Output); pct >= 0 {
			g.title, g.how = fmt.Sprintf("%.0f%% %s", pct, g.name), fmt.Sprintf("%.0f%% %s", pct, g.how)
		}
		if t.Stopping {
			g.how = "stopping"
		}
		if g.name != "" {
			now = append(now, g)
		}
	}
	return now, needs
}

// nameOf is what the user knows t by: the label of its job or its row, or else its message in
// the footer. A task with none of them is the application's own affair, and its name is "".
func (m *model[S]) nameOf(t *task) string {
	name := harmless.Line(cmp.Or(m.known.Job(t.tag).Label, m.labelOf(t.row), strings.TrimRight(t.pending, ".… ")))
	if name == "" && t.start == nil {
		return "A command" // it is about to get the terminal, for the user to see
	}
	return name
}

// labelOf is the label of a row, or "" for none.
func (m *model[S]) labelOf(row rowID) string {
	for _, p := range m.d.rows {
		if row.number != 0 && row.is(rowID{view: p.view, number: p.opt.number}) {
			return p.opt.Label
		}
	}
	return row.name
}

// firm is the name of what must not be stopped halfway, or "".
func firm(now []going) string {
	for _, g := range now {
		if g.firm {
			return g.name
		}
	}
	return ""
}

// leaving is the question that is put to a user who wants to leave while something is under
// way, and what waits for the end of that. It is not one of [model.popups], so nothing that an
// application opens or closes meanwhile takes it away: a pop-up that comes later is over it.
type leaving[S any] struct {
	info   ExitInfo    // what the dashboard ends with
	by     string      // the key that asked for it
	over   []*popup[S] // the pop-ups that were open before
	opened *popup[S]   // what is known of the key that opened it, see popup.early

	wait  bool   // the user leaves when all is done
	asked bool   // it is a question: something takes longer than brief
	why   string // what has gone wrong since, which keeps the user here
	knew  string // the step that needed the user when they chose to leave

	failed string // the name of what why is about

	says   string    // its title and the answers it offers, when last looked at
	turned time.Time // when it last said something new that has to be read first
}

// leaveMsg is what the command of [Context.Quit] sends. That may be the last one of a
// tea.Sequence, so what is under way is looked at when its turn has come.
type leaveMsg struct {
	info    ExitInfo
	pressed bool // it was called for a key press
	typing  bool // or at the end of a task, while the user was at the keys
}

// quitPressed is a key press of the user that ends the dashboard.
func (m *model[S]) quitPressed() tea.Cmd {
	msg := leaveMsg{pressed: true}
	if m.leaving != nil {
		msg.info = m.leaving.info
	}
	return m.goAway(msg)
}

// goAway ends the dashboard, or while something is under way asks the user first. When it is the
// application that wants to end, by itself, it waits instead: nobody may be there to answer. It
// does so at the end of its own work, which it is not asked about, nor made to wait for a look
// at it.
//
// A key press that comes here is no answer to the question: those go to [model.answer]. It was
// pressed over a pop-up that has come since and hides the question, which now comes to the front.
func (m *model[S]) goAway(msg leaveMsg) tea.Cmd {
	now, needs := m.goingOn()
	if !msg.pressed {
		now = slices.DeleteFunc(now, func(g going) bool { return g.done })
	}
	if len(now) == 0 {
		return m.quit(msg.info)
	}
	l := m.leaving
	switch {
	case l == nil:
		l = &leaving[S]{wait: !msg.pressed, knew: needs}
		m.leaving = l
	case !msg.pressed:
		l.info, l.wait = msg.info, l.why == "" // both want to leave
		return nil
	}
	l.info, l.by, l.over, l.opened = msg.info, m.key, slices.Clone(m.popups), m.newPopup(nil)
	l.opened.sudden = msg.typing
	return nil
}

// insist is a key that quits, pressed when the user has been asked already. It stops what is
// under way, but for what must not be stopped: for that it waits.
func (m *model[S]) insist() tea.Cmd {
	l := m.leaving
	switch now, _ := m.goingOn(); {
	case m.early(m.key):
	case firm(now) != "":
		l.wait = true
	default:
		return m.quit(l.info)
	}
	return nil
}

// asks reports whether the question is on screen. A pop-up that has come since is over it.
func (m *model[S]) asks() bool {
	return m.leaving != nil && !slices.ContainsFunc(m.popups, func(p *popup[S]) bool { return !slices.Contains(m.leaving.over, p) })
}

// early reports whether the key called name comes too early to be an answer, and says so: it
// opened the question and is held down, the user is typing something else, or the question has
// only just come up or turned to something else.
func (m *model[S]) early(name string) bool {
	l, now := m.leaving, m.now()
	early := l.opened.early(name, now) || l.opened.sudden || !now.Equal(l.turned) && now.Sub(l.turned) < twice
	if early {
		m.nudge("One moment: this has only just appeared.")
	}
	return early
}

// answer handles a key press while the question is on screen, whatever else has that key. Only what
// it offers is an answer, and a force-quit key. One that a [ScopeEverywhere] shortcut has taken means
// something else to the user, "stop the server" say, and is none unless it asked to leave itself.
func (m *model[S]) answer(msg tea.KeyPressMsg) tea.Cmd {
	l, name := m.leaving, strings.ToLower(msg.String())
	now, needs := m.goingOn()
	f := l.face(now, needs)
	switch {
	case name == "esc":
		m.leaving = nil
	case key.Matches(msg, m.d.keys.Force) && name != l.by && slices.ContainsFunc(m.d.reg.shortcuts, func(s Shortcut[S]) bool { return s.Key == name }): // no other scope may have it
		m.nudge(pressed(msg) + " does nothing here. Answer first.")
	case key.Matches(msg, m.d.keys.Force):
		return m.insist()
	case m.early(name):
	case name == "enter" && f.enter != "" && len(now) > 0:
		l.wait, l.failed, l.why, l.knew = true, "", "", needs
	case name == "enter" && f.enter != "", name == "x" && f.x != "":
		return m.quit(l.info)
	case key.Matches(msg, m.d.keys.Back, m.d.keys.Quit):
		m.leaving = nil
	}
	return nil
}

// face is what the question says, and what its keys do: "" for one that it does not offer.
type face struct{ title, words, enter, x string }

// allDone is its title when the work has ended and the user has not answered.
const allDone = "Leave?"

func (l *leaving[S]) face(now []going, needs string) face {
	news := l.why
	if news == "" && needs != "" && (needs != l.knew || len(now) == 0) {
		news = needs + " needs you. What is done stays done."
	}
	switch {
	case len(now) == 0 && news == "":
		return face{allDone, "Everything is done now.", "Leave", ""}
	case len(now) == 0:
		return face{"Not Finished", news, "Leave", ""}
	}
	it, done, must := "it", "it is done", firm(now)
	if len(now) > 1 {
		it, done = "them", "all is done"
	}
	f := face{"Still Running", "Leaving now stops " + it + ".", "Leave when " + done, "Stop " + it + " and leave"}
	switch {
	case l.wait:
		f.title, f.words, f.enter = "Leaving Soon", "The dashboard closes by itself when this is done.", ""
	case !l.asked:
		return face{title: "One Moment", words: "Leaving as soon as this is done."}
	case must != "":
		f.words = must + " must not be stopped halfway."
	}
	if must != "" {
		f.x = ""
	}
	f.words = strings.TrimSpace(news + " " + f.words)
	return f
}

// box draws the question for a terminal of the given size. Its answers are always on it; what
// it says and what is under way get the lines that are left.
func (m *model[S]) box(size Size) []string {
	th, w := m.th, min(66, size.Cols-4)
	inner := w - 4
	now, needs := m.goingOn()
	f := m.leaving.face(now, needs)

	var keys, body []string
	for _, k := range [][2]string{{"Enter", f.enter}, {"x", f.x}, {"Esc", "Stay"}} {
		if k[1] != "" {
			keys = append(keys, th.Muted.Render(k[0])+" "+k[1])
		}
	}
	if line := strings.Join(keys, "    "); text.Width(line) <= inner {
		keys = []string{line}
	}
	words, room := text.Wrap(f.words, inner), size.Rows-2-len(keys)
	if most := room - min(len(now), 1); len(words) > most { // a long error
		words = append(words[:most-1], th.Trunc(strings.Join(words[most-1:], " "), inner))
	}
	shown := min(len(now), room-len(words))
	for i, g := range now[:shown] {
		if i == shown-1 && shown < len(now) {
			g = going{name: fmt.Sprintf("and %d more", len(now)-i)}
		}
		body = append(body, th.White.Render(th.Fit(g.name, inner-text.Width(g.how)-1))+" "+th.Cyan.Render(g.how))
	}
	blank := room - len(words) - shown
	if shown > 0 && blank > 1 {
		body = append(body, "")
	}
	body = append(body, words...)
	if blank > 0 {
		body = append(body, "")
	}
	body = append(body, keys...)
	return panel.Panel(th, f.title, "", "", w, len(body)+2, body)
}

// smallWords is what a terminal that is too small for the question says instead. quit is the
// key that leaves.
func (m *model[S]) smallWords(quit string) string {
	l := m.leaving
	now, needs := m.goingOn()
	switch must := firm(now); {
	case len(now) == 0:
		return quit + " leaves. " + l.face(now, needs).words
	case must != "" && !l.wait:
		return quit + " leaves when " + must + " is done: it must not be stopped."
	case must != "":
		return "Leaving when " + must + " is done."
	case l.wait || !l.asked:
		return quit + " stops the work. Leaving when it is done."
	}
	return quit + " stops the work and leaves."
}

// away is what a user who looks somewhere else wants to know, for the title of the terminal.
type away struct {
	since time.Time // when what is under way began; zero while nothing is
	last  string    // what has ended well since then, if nothing was stopped after it
	needs string    // the step that needed the user when last looked at

	// What the title says until the user is back at the keys.
	news string // that something failed, or needs them
	done string // that all is done, while nothing else is under way
}

// long reports whether something has been under way for long enough to be in the title at now.
func (a *away) long(now time.Time) bool { return !a.since.IsZero() && now.Sub(a.since) >= brief }

// workEnded notes the end of something that the user knows by name. why is what went wrong, or
// "". The user who waits to leave stays, to see it, unless it was tried again and has worked.
func (m *model[S]) workEnded(name, why string) {
	if why == "" {
		m.away.last = name
		if l := m.leaving; l != nil && l.failed == name {
			l.failed, l.why = "", ""
		}
		return
	}
	if m.away.long(m.now()) {
		m.away.news = "Failed: " + name
	}
	if l := m.leaving; l != nil {
		l.wait, l.asked, l.failed, l.why = false, true, name, name+" failed: "+strings.TrimRight(m.wording(why), ". ")+"."
	}
}

// attend looks at what is under way after every message: for the title of the terminal, and for
// the user who wants to leave. It lets them go when all is done and they have chosen to wait, or
// nobody had to be asked. Once they are asked, only they answer: the question then says that all is
// done. What went wrong keeps them here, and so does a step that needs an answer.
func (m *model[S]) attend() tea.Cmd {
	at, a, l := m.now(), &m.away, m.leaving
	now, needs := m.goingOn()

	long := a.long(at)
	if long && needs != "" && needs != a.needs {
		a.news = needs + " needs you"
	}
	a.needs = needs
	switch {
	case len(now) > 0 && a.since.IsZero():
		a.since, a.last = at, ""
	case len(now) == 0:
		if long && a.last != "" {
			a.done = "Done: " + a.last
		}
		a.since = time.Time{}
	}

	if l == nil {
		return nil
	}
	if needs != "" && needs != l.knew {
		l.wait, l.asked = false, true
	} else if len(now) == 0 && l.why == "" && (l.wait || !l.asked) && m.asks() {
		return m.quit(l.info)
	}
	l.asked = l.asked || at.Sub(l.opened.opened) >= brief || slices.ContainsFunc(now, func(g going) bool { return at.Sub(g.since) >= brief })
	f := l.face(now, needs)
	if says := fmt.Sprint(f.title, f.enter != "", f.x != ""); says != l.says {
		if l.says = says; f.title != allDone { // with nothing left to lose no key comes too early
			l.turned = at
		}
	}
	return nil
}

// windowTitle is the title of the terminal: the application's own, and before that how the work
// goes, or how it has ended until the user is back at the keys.
func (m *model[S]) windowTitle() string {
	says := m.away.news
	if now, _ := m.goingOn(); says == "" && len(now) > 0 && m.away.long(m.now()) {
		says = now[0].title
		others := slices.DeleteFunc(slices.Clone(now[1:]), func(g going) bool { return g.part })
		if len(others) > 0 {
			says += fmt.Sprintf(" and %d more", len(others))
		}
	}
	if says = cmp.Or(says, m.away.done); says != "" {
		says += " - "
	}
	return harmless.Line(says + m.title())
}
