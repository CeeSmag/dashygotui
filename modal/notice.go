package modal

import (
	"cmp"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/internal/qr"
	"github.com/CeeSmag/dashygotui/internal/said"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/internal/tones"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// Notice is a read-only, scrollable pop-up for a report or a card. It closes on
// Enter, Esc, Space, b or q and on the dashboard's Select and Back keys, and
// scrolls with its movement keys (arrows, page, home and end by default). The border says
// which rows of a text that does not all fit are on screen.
//
// Give it static Title, Badge and Lines, or a Content function when the text
// depends on the width or on live state. With Keys, OnClose or Link it is a live pop-up:
// its bottom border names its keys, and Enter, Space and the Select keys no longer
// close it, so that the Enter that opened it cannot undo what it shows.
type Notice[S any] struct {
	// Title and Badge are shown in the top border.
	Title string
	Badge string
	// Lines are the body text; they are wrapped to fit. A web address in them can be clicked
	// on where the terminal can do that. Colours stay, and no other escape sequence does.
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
	// Link returns an address for the user to open, here or on a phone, or "" while there is
	// none. It is shown below the text, to click on where the terminal can do that, and as a
	// QR code where there is room for one, for which the notice may become wider than Width.
	// y copies it, unless that is one of Keys. Like Keys it is called on every key press and
	// frame. The address stays on screen while the text scrolls.
	//
	// It begins with http:// or https:// and has only ASCII in it, no space, which is written %20,
	// and at its end no mark that ends a sentence or a bracket. Anything else is shown and copied
	// as it is, but leads nowhere. Optional.
	Link func(ctx *dashygotui.Context[S]) string
	// Tail starts the notice at its last line and keeps it there while the text
	// changes, as [dashygotui.View.Tail] does. Scrolling up holds the place while lines
	// are added; the end of the text, reached with End or because the text became
	// shorter, is followed again. So that it does not climb up the screen while it is read,
	// it is eight rows high at first, and twice as high each time the text has outgrown it.
	// Optional.
	Tail bool

	end  int // the furthest it could be scrolled when last looked at: a Tail notice there follows
	high int // the rows a Tail notice had for its text by then, on a terminal as high as you like

	// Of a Tail notice that has been scrolled back: the lines on screen when last looked at,
	// where they were, and how wide the terminal was.
	seen []string
	at   int
	cols int
}

// page is a notice as it is on a terminal of some size.
type page struct {
	title, badge string
	lines        []string // the text, which scrolls when it does not fit
	fixed        []string // the address and its code, below the text
	w, room      int      // the width of the box, and how many rows there are for all this
}

// shown is how many lines of the text are on screen.
func (p page) shown() int { return min(len(p.lines), p.room-len(p.fixed)) }

// fits reports whether so many rows more would leave everything on screen.
func (p page) fits(rows int) bool { return len(p.lines)+len(p.fixed)+rows <= p.room }

// page lays the notice out. Where there is little room the code goes first, then the sentence
// that stands for it, and then the text scrolls above the address.
func (n *Notice[S]) page(ctx *dashygotui.Context[S], size dashygotui.Size) page {
	want := n.Width
	if want <= 0 {
		want = 68
		if n.Content != nil {
			want = 96
		}
	}
	to, th := n.address(ctx), ctx.Theme()
	cols, rows := 0, 0
	if leads(to) {
		cols, rows = qr.Size(to, th.ASCII)
	}
	p := n.write(ctx, size, max(want, cols+4), to)
	if rows > 0 && cols+4 <= p.w && p.fits(rows) {
		if p.fits(1 + rows) {
			p.fixed = append(p.fixed, "")
		}
		for _, l := range qr.Lines(to, th.ASCII) {
			p.fixed = append(p.fixed, text.Center(l, p.w-4))
		}
		return p
	}
	if cols+4 > want { // only a code needs more
		p = n.write(ctx, size, want, to)
	}
	instead := text.Wrap("In a larger window there is a code here, for the camera of a phone.", max(p.w-4, 1))
	if rows > 0 && p.fits(1+len(instead)) {
		p.fixed = append(append(p.fixed, ""), instead...)
	}
	if p.room-len(p.fixed) < min(len(p.lines), 2) { // an address as long as that scrolls as well
		p.lines, p.fixed = slices.Concat(p.lines, p.fixed), nil
	}
	return p
}

// write is the notice in a box of up to want cells, with the address to but without its code.
func (n *Notice[S]) write(ctx *dashygotui.Context[S], size dashygotui.Size, want int, to string) page {
	p := page{title: n.Title, badge: n.Badge, w: width(size.Cols, want), room: max(size.Rows-4, 1)}
	th, inner := ctx.Theme(), max(p.w-4, 1)
	if n.Content != nil {
		p.title, p.badge, p.lines = n.Content(ctx, inner)
	} else {
		for _, l := range n.Lines {
			p.lines = append(p.lines, link.Wrap(th, l, inner)...)
		}
	}
	if to == "" {
		return p
	}
	if len(p.lines) > 0 {
		p.fixed = append(p.fixed, "")
	}
	shown := text.Wrap(to, inner)
	if leads(to) {
		shown = link.Wrap(th, to, inner)
	}
	for _, l := range shown {
		p.fixed = append(p.fixed, th.Cyan.Render(l))
	}
	return p
}

// leads reports whether all of to is an address: a click must not lead to a part of what is shown.
func leads(to string) bool { return slices.Equal(link.Find(to), []string{to}) }

// address is what Link says now, in one line and without what nobody can see: the same is
// shown, copied and drawn as a code.
func (n *Notice[S]) address(ctx *dashygotui.Context[S]) string {
	if n.Link == nil {
		return ""
	}
	return link.Clean(n.Link(ctx))
}

// ScrollMax implements dashygotui.ScrollableModal. The dashboard asks for it after
// every message and before it scrolls, so this is also where a Tail notice moves to
// the end of what it shows now.
func (n *Notice[S]) ScrollMax(ctx *dashygotui.Context[S], size dashygotui.Size) int {
	if size.Cols <= 4 || size.Rows <= 4 {
		return 0
	}
	p := n.page(ctx, size)
	lines, shown := p.lines, p.shown()
	dashygotui.Local[scroll.Shown](ctx, "").Rows = shown
	n.high = n.height(lines)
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

// height is how many rows the notice has for these lines, where the terminal has them. That
// of a Tail notice never becomes less.
func (n *Notice[S]) height(lines []string) int {
	if !n.Tail {
		return len(lines)
	}
	high := max(n.high, 8)
	for high < len(lines) {
		high *= 2
	}
	return high
}

// follows reports whether the notice shows its last lines, whatever is added.
func (n *Notice[S]) follows(ctx *dashygotui.Context[S]) bool {
	return n.Tail && ctx.ModalScroll() >= n.end
}

// live reports whether the notice does more than show text.
func (n *Notice[S]) live() bool { return n.Keys != nil || n.OnClose != nil || n.Link != nil }

// keys returns the notice's own keys, without those it cannot have or has already,
// and the rules they are part of. Their names are in lower case.
func (n *Notice[S]) keys(ctx *dashygotui.Context[S]) ([]dashygotui.Shortcut[S], rules) {
	var all, own []dashygotui.Shortcut[S]
	var names []string
	if n.Keys != nil {
		all = n.Keys(ctx)
	}
	if to := n.address(ctx); to != "" { // the last, so that a y of the application's own stays its own
		all = append(slices.Clip(all), dashygotui.Shortcut[S]{Key: "y", Label: "Copy the link", Run: func(ctx *dashygotui.Context[S]) tea.Cmd {
			dashygotui.Local[said.Footer](ctx, "").Hint("Copied, if your terminal allows it.")
			return tea.SetClipboard(to)
		}})
	}
	taken := takenRules(ctx.Keys())
	for _, s := range all {
		s.Key = strings.ToLower(s.Key)
		if taken.action(s.Key) == actNone && !slices.Contains(names, s.Key) {
			own, names = append(own, s), append(names, s.Key)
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
// scrolling when there is something to scroll, and Esc. The first one has all that, the next
// not scrolling. Where the others do not all fit, the last has them without some of their
// words: a key nobody can see might as well not be there.
func (n *Notice[S]) hints(ctx *dashygotui.Context[S], scrolls bool, budget int) []string {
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
	whole := func(hints []panel.Hint) string { return panel.FitHints(th, hints, math.MaxInt) }
	var out []string
	if scrolls {
		out = append(out, whole(slices.Insert(slices.Clone(hints), len(hints)-1, panel.Hint{Key: moves(ctx), Label: "Scroll", Style: th.Key})))
	}
	out = append(out, whole(hints))
	for i := len(hints) - 1; i >= 0 && text.Width(whole(hints)) > budget; i-- {
		hints[i].Label = ""
	}
	return append(out, panel.FitHints(th, hints, budget))
}

// moves names the keys that scroll.
func moves[S any](ctx *dashygotui.Context[S]) string {
	k := ctx.Keys()
	return keylabel.Pair(ctx.Theme().G, keylabel.First(keylabel.Keys(k.Up), ""), keylabel.First(keylabel.Keys(k.Down), ""))
}

// returns is the bottom border of a notice that only shows text: how to scroll it, when that
// is needed, and how to close it. The first one says more than the last.
func (n *Notice[S]) returns(ctx *dashygotui.Context[S], scrolls bool) []string {
	closers := n.closers(ctx)
	last := len(closers) - 1
	switch {
	case scrolls:
		back := closers[0] + " return"
		return []string{strings.TrimSpace(moves(ctx) + " scroll " + ctx.Theme().G.Sep + " " + back), back}
	case last > 0:
		return []string{"press " + strings.Join(closers[:last], ", ") + " or " + closers[last] + " to return"}
	}
	return []string{"press " + closers[last] + " to return"}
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
	p := n.page(ctx, size)
	pos := scroll.From(n.offset(ctx, p.lines, len(p.lines)-p.shown()), len(p.lines), p.shown())
	body := make([]string, min(n.height(p.lines), p.room-len(p.fixed))) // what the text does not fill stays empty
	copy(body, p.lines[pos.At:pos.At+pos.Shown])
	box := scroll.Box{Title: p.title, Badge: p.badge, Body: append(body, p.fixed...), Pos: pos, Rows: len(body)}
	if n.live() {
		box.Notes = n.hints(ctx, pos.More(), p.w-10)
	} else {
		box.Notes = n.returns(ctx, pos.More())
	}
	return box.Draw(ctx.Theme(), p.w, len(box.Body)+2)
}
