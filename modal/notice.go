package modal

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/tones"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// Notice is a read-only, scrollable pop-up for a report or a card. It closes on
// Enter, Esc, Space, b or q and on the dashboard's Select and Back keys, and
// scrolls with its movement keys (arrows, page, home and end by default).
//
// Give it static Title, Badge and Lines, or a Content function when the text
// depends on the width or on live state. With Keys or OnClose it is a live pop-up:
// its bottom border names its keys, and Enter, Space and the Select keys no longer
// close it, so that the Enter that opened it cannot undo what it shows.
type Notice[S any] struct {
	// Title and Badge are shown in the top border.
	Title string
	Badge string
	// Lines are the body text; they are wrapped to fit.
	Lines []string
	// Width is the desired width. Default 68, or 96 with Content.
	Width int
	// Content, when set, produces the title, badge and lines afresh on every
	// frame for an inner width, and replaces Title, Badge and Lines.
	Content func(ctx *dashygotui.Context[S], inner int) (title, badge string, lines []string)
	// Keys returns the notice's own keys, as they are now: it is called on every
	// key press and frame, so a key can come and go with the state. Those with a Label
	// are named in the bottom border. Pressing one leaves the notice open, except that
	// Opens closes it; an Ask is asked first, and Modal opens, over the notice. Esc
	// always closes, a key bound to moving always scrolls and a force-quit key always
	// quits, so none of these can be one of them. Scope is not used. Optional.
	Keys func(ctx *dashygotui.Context[S]) []dashygotui.Shortcut[S]
	// OnClose runs, with the notice already closed, when the user closes it, with Esc
	// say, or with one of Keys that Opens a view. Optional.
	OnClose func(ctx *dashygotui.Context[S]) tea.Cmd
	// Tail starts the notice at its last line and keeps it there while the text
	// changes, as [dashygotui.View.Tail] does. Scrolling up holds the place while lines
	// are added; the end of the text, reached with End or because the text became
	// shorter, is followed again. Optional.
	Tail bool

	end int // the furthest it could be scrolled when last looked at: a Tail notice there follows

	// Of a Tail notice that has been scrolled back: the lines on screen when last looked at,
	// where they were, and how wide the terminal was.
	seen []string
	at   int
	cols int
}

// content resolves the notice to its title, badge, wrapped lines and width.
func (n *Notice[S]) content(ctx *dashygotui.Context[S], cols int) (title, badge string, lines []string, w int) {
	want := n.Width
	if want <= 0 {
		want = 68
		if n.Content != nil {
			want = 96
		}
	}
	w = width(cols, want)
	inner := max(w-4, 1)
	if n.Content != nil {
		title, badge, lines = n.Content(ctx, inner)
		return title, badge, lines, w
	}
	return n.Title, n.Badge, wrapAll(n.Lines, inner), w
}

// ScrollMax implements dashygotui.ScrollableModal. The dashboard asks for it after
// every message and before it scrolls, so this is also where a Tail notice moves to
// the end of what it shows now.
func (n *Notice[S]) ScrollMax(ctx *dashygotui.Context[S], size dashygotui.Size) int {
	if size.Cols <= 4 || size.Rows <= 4 {
		return 0
	}
	_, _, lines, _ := n.content(ctx, size.Cols)
	shown := visible(lines, size)
	limit := len(lines) - shown
	if n.cols != size.Cols {
		n.cols, n.seen = size.Cols, nil // the lines are broken elsewhere now
	}
	if n.Tail {
		n.at = n.offset(ctx, lines, limit)
		n.seen = slices.Clone(lines[n.at : n.at+shown])
		ctx.SetModalScroll(n.at)
	}
	n.end = limit // a text now shorter than where it was scrolled to is at its end, and followed
	return limit
}

// offset is how far the notice, with these lines, is scrolled: limit at most. A Tail notice
// follows the end or, scrolled back, stays at the lines that were on screen: those move up
// when the text loses lines at its beginning.
func (n *Notice[S]) offset(ctx *dashygotui.Context[S], lines []string, limit int) int {
	if n.follows(ctx) {
		return limit
	}
	at := ctx.ModalScroll()
	if n.Tail {
		at = max(at-movedUp(n.seen, n.at, lines), 0)
	}
	return min(at, limit)
}

// movedUp is how many lines higher seen is in lines than at, where it was. Some of it may
// be gone, and what was below the end of the text may have changed. It is 0 when nothing of
// it is there.
func movedUp(seen []string, at int, lines []string) int {
	texts := 0
	for _, l := range seen {
		if l != "" {
			texts++
		}
	}
	best, most := 0, 0
	for up := 0; up < at+len(seen) && 2*most <= texts; up++ { // more than half of it is it
		same := 0
		for i, l := range seen {
			if to := at - up + i; l != "" && to >= 0 && to < len(lines) && lines[to] == l {
				same++
			}
		}
		if same > most {
			best, most = up, same
		}
	}
	return best
}

// visible is how many of the lines fit on a terminal of the given size.
func visible(lines []string, size dashygotui.Size) int {
	return min(len(lines), max(size.Rows-4, 1))
}

// follows reports whether the notice shows its last lines, whatever is added.
func (n *Notice[S]) follows(ctx *dashygotui.Context[S]) bool {
	return n.Tail && ctx.ModalScroll() >= n.end
}

// live reports whether the notice does more than show text.
func (n *Notice[S]) live() bool { return n.Keys != nil || n.OnClose != nil }

// keys returns the notice's own keys, without those it cannot have or has already,
// and the rules they are part of. Their names are in lower case.
func (n *Notice[S]) keys(ctx *dashygotui.Context[S]) ([]dashygotui.Shortcut[S], rules) {
	var own []dashygotui.Shortcut[S]
	var names []string
	if n.Keys != nil {
		taken := takenRules(ctx.Keys())
		for _, s := range n.Keys(ctx) {
			s.Key = strings.ToLower(s.Key)
			if taken.action(s.Key) == actNone && !slices.Contains(names, s.Key) {
				own, names = append(own, s), append(names, s.Key)
			}
		}
	}
	return own, noticeRules(ctx.Keys(), n.live(), names...)
}

// HandleKey implements dashygotui.Modal.
func (n *Notice[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	own, rs := n.keys(ctx)
	switch rs.action(msg.String()) {
	case actCancel:
		ctx.PopModal()
		return n.closed(ctx)
	case actOwn:
		i := slices.IndexFunc(own, func(s dashygotui.Shortcut[S]) bool { return s.Key == strings.ToLower(msg.String()) })
		return n.act(ctx, own[i])
	}
	return nil
}

// closed runs OnClose.
func (n *Notice[S]) closed(ctx *dashygotui.Context[S]) tea.Cmd {
	if n.OnClose == nil {
		return nil
	}
	return n.OnClose(ctx)
}

// act does what a key of the notice's own is for.
func (n *Notice[S]) act(ctx *dashygotui.Context[S], s dashygotui.Shortcut[S]) tea.Cmd {
	switch {
	case s.Ask != nil:
		question := s.Ask(ctx)
		s.Ask = nil
		return ctx.Ask(question, func(ctx *dashygotui.Context[S]) tea.Cmd { return n.act(ctx, s) })
	case s.Run != nil:
		return s.Run(ctx)
	case s.Do != nil:
		s.Do(ctx)
	case s.Modal != nil:
		ctx.PushModal(s.Modal(ctx))
	case s.Opens != "":
		ctx.CloseModal()
		cmd := n.closed(ctx)
		if err := ctx.OpenView(s.Opens); err != nil {
			ctx.FlashError(err.Error())
		}
		return cmd
	}
	return nil
}

// hints is the bottom border of a live notice, for budget cells: its own keys,
// scrolling when there is something to scroll, and Esc. Where they do not all fit, the
// words go before the keys do: a key nobody can see might as well not be there.
func (n *Notice[S]) hints(ctx *dashygotui.Context[S], scrolls bool, budget int) string {
	th, k := ctx.Theme(), ctx.Keys()
	own, rs := n.keys(ctx)
	var hints []panel.Hint
	for _, s := range own {
		if s.Label != "" {
			hints = append(hints, panel.Hint{Key: cmp.Or(s.Display, keylabel.Glyph(th.G, s.Key)), Label: s.Label,
				Style: tones.Style(th, int(s.Tone)), Prio: cmp.Or(s.Prio, 30), Tinted: s.Tone != dashygotui.ToneDefault})
		}
	}
	word := "Close"
	if ctx.ModalDepth() > 1 {
		word = "Back"
	}
	hints = append(hints, panel.Hint{Key: rs.back(k), Label: word, Style: th.Key, Prio: 1000})
	fits := func(hints []panel.Hint) bool { return text.Width(panel.FitHints(th, hints, math.MaxInt)) <= budget }
	if scrolls {
		all := slices.Insert(slices.Clone(hints), len(hints)-1, panel.Hint{Key: moves(ctx), Label: "Scroll", Style: th.Key})
		if fits(all) {
			return panel.FitHints(th, all, budget)
		}
	}
	for i := len(hints) - 1; i >= 0 && !fits(hints); i-- {
		hints[i].Label = ""
	}
	return panel.FitHints(th, hints, budget)
}

// moves names the keys that scroll.
func moves[S any](ctx *dashygotui.Context[S]) string {
	k := ctx.Keys()
	return keylabel.Pair(ctx.Theme().G, keylabel.First(keylabel.Keys(k.Up), ""), keylabel.First(keylabel.Keys(k.Down), ""))
}

// returns is the bottom border of a notice that only shows text: how to scroll it,
// when more lines do not fit, and how to close it. below is how many of those are
// further down.
func (n *Notice[S]) returns(ctx *dashygotui.Context[S], more, below int) string {
	closers := n.closers(ctx)
	last := len(closers) - 1
	switch {
	case more > 0:
		sep := ctx.Theme().G.Sep
		return strings.TrimSpace(fmt.Sprintf("%s scroll %s %d more %s %s return", moves(ctx), sep, below, sep, closers[0]))
	case last > 0:
		return "press " + strings.Join(closers[:last], ", ") + " or " + closers[last] + " to return"
	}
	return "press " + closers[last] + " to return"
}

// closers are the keys the bottom border says close the notice: the first one
// bound to Select, the first other than Esc bound to Back, and q.
func (n *Notice[S]) closers(ctx *dashygotui.Context[S]) []string {
	k := ctx.Keys()
	_, rs := n.keys(ctx)
	back := slices.DeleteFunc(rs.keys(k.Back, actCancel), func(name string) bool { return name == "esc" })
	names := []string{rs.first(k.Select, actCancel, "enter")}
	for _, name := range []string{keylabel.First(back, "esc"), "q"} {
		if rs.action(name) == actCancel && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for i, name := range names {
		names[i] = "[" + keylabel.Glyph(ctx.Theme().G, name) + "]"
	}
	return names
}

// Render implements dashygotui.Modal.
func (n *Notice[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	title, badge, lines, w := n.content(ctx, size.Cols)
	shown := visible(lines, size)
	more := len(lines) - shown
	scroll := n.offset(ctx, lines, more)
	border := ""
	if n.live() {
		border = n.hints(ctx, more > 0, w-10)
	} else {
		border = n.returns(ctx, more, more-scroll)
	}
	return panel.Panel(ctx.Theme(), title, badge, border, w, shown+2, lines[scroll:scroll+shown])
}
