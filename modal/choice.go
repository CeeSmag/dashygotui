package modal

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/chart"
	"github.com/CeeSmag/dashygotui/internal/find"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/link"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Item is one entry of a [Choice].
type Item struct {
	// Label is the entry's name.
	Label string
	// Badge is optional state shown after the label, already styled.
	Badge string
	// Detail is a muted line of explanation under the label.
	Detail string
	// Value is what the entry stands for where that is not its Label: what a
	// setting (stdaddons.Pick) saves. Empty is as good as none, so an entry that stands
	// for an empty text needs a word, for Save to translate. Optional; a Choice does not
	// use it.
	Value string
}

// Choice is a numbered list the user picks one entry from. Up and down (or
// j and k), PgUp, PgDn, Home and End move, a number jumps to that entry, Enter selects, Esc
// or q cancels. The dashboard's own bindings for these ([dashygotui.KeyMap]: Up,
// Down, PageUp, PageDown, Home, End, Select, Back) work too. Cancelling while Save runs is as
// in an [Edit].
//
// The dashboard's Find key, "/" by default, looks for something: what is typed then leaves
// only the entries that have all of its words in their Label, Detail or Badge, in any order
// and whatever the case and the accents. They keep their numbers and their order. The highlight stays on its entry as long
// as that is shown, and goes to the one that fits best when it is not. Enter selects right
// away, an arrow key ends the typing, and Esc shows all entries again before it cancels. What is
// pasted meanwhile is typed, as one line.
//
// A Help that leaves the list no room for two entries is cut short.
type Choice[S any] struct {
	// Title is shown in the pop-up's top border.
	Title string
	// Help is explanatory text shown above the list.
	Help string
	// Badge is shown in the pop-up's top border, already styled, such as the
	// current value. Optional.
	Badge func(ctx *dashygotui.Context[S]) string
	// Intro returns explanatory lines shown above the list, after Help, for the
	// given inner width. It is called on every frame, so the lines can show
	// live state. Optional.
	Intro func(ctx *dashygotui.Context[S], inner int) []string
	// Items are the entries. At least one is needed, from here or from Rows.
	Items []Item
	// Rows returns the entries instead of Items, called on every frame and key
	// press, so badges can show live state. An entry is told from the others by its Value, or
	// else its Label: the highlight stays on it while others come and go, and when it goes
	// itself none is highlighted, so that Enter never takes another one. Optional.
	Rows func(ctx *dashygotui.Context[S]) []Item
	// FooterSelect words the Enter hint; the default is "Select". Optional.
	FooterSelect string
	// FooterCancel words the Esc hint; the default is "Cancel", or "Back" over
	// another pop-up. Optional.
	FooterCancel string
	// Cursor is the highlighted entry; set it to the current value.
	Cursor int
	// OnMove is called whenever the highlight moves, for live previews.
	// Optional.
	OnMove func(ctx *dashygotui.Context[S], index int)
	// Ask returns a question to put before the entry at index is saved or
	// selected: a [Confirm] with no OnAccept or a [Typed] with no OnConfirm, or nil to
	// go straight on. Cancelling it comes back to the list. What is saved or selected then is
	// the entry that was asked about, with the index that it has by that time. When Rows does
	// not return it any more, nothing is done. Optional.
	Ask func(ctx *dashygotui.Context[S], index int) dashygotui.Modal[S]
	// Save stores the entry at index in the background and returns a message for the
	// footer, or an error to show in the list, as [Edit]'s does. The modal stays open
	// meanwhile. It must return when ctx is cancelled. Set at most one of Save and
	// OnSelect.
	Save func(ctx context.Context, index int) (message string, err error)
	// Pending is the footer message while Save runs. It defaults to "Saving...".
	Pending string
	// OnSaved is called as it is in an [Edit], with the modal already closed, after
	// Save succeeded. Optional.
	OnSaved func(ctx *dashygotui.Context[S], message string) tea.Cmd
	// OnSelect is called, with the modal already closed, when an entry is
	// chosen.
	OnSelect func(ctx *dashygotui.Context[S], index int) tea.Cmd
	// OnCancel is called, with the modal already closed, on Esc, for example to
	// undo a live preview. Optional.
	OnCancel func(ctx *dashygotui.Context[S]) tea.Cmd

	saver
	find   find.Field
	digits string // the number that is being typed
	now    []Item // the entries, as they were when last asked for
	on     mark
}

// items is the current list of entries.
func (c *Choice[S]) items(ctx *dashygotui.Context[S]) []Item {
	if c.Rows != nil {
		return c.Rows(ctx)
	}
	return c.Items
}

// mark is the entry that the highlight was put on.
type mark struct {
	at   int
	item Item
	gone bool // it is not in the list any more, and no other is highlighted
}

// nameOf is what tells an entry from the others.
func nameOf(it Item) string { return cmp.Or(it.Value, it.Label) }

// find is where in items the entry of m is, or -1.
func (m mark) find(items []Item) int {
	is := func(it Item) bool { return nameOf(it) == nameOf(m.item) }
	if m.at < len(items) && is(items[m.at]) {
		return m.at
	}
	return slices.IndexFunc(items, is)
}

// follow asks for the entries, and keeps the highlight on its own one: Rows may return another list
// each time, in which others have come or gone before it. One with a new name in the same place is
// still that entry. When it has gone, no other takes its place.
func (c *Choice[S]) follow(ctx *dashygotui.Context[S]) {
	was, on := c.now, c.on
	c.now = slices.Clone(c.items(ctx))              // the same list may have other things in it next time
	if on.at != c.Cursor || nameOf(on.item) == "" { // the application has put it there
		c.put(c.Cursor)
		return
	}
	at := on.find(c.now)
	if at < 0 && !on.gone && on.at < len(c.now) && (mark{item: c.now[on.at]}).find(was) < 0 {
		at = on.at
	}
	if c.on.gone = at < 0; at >= 0 {
		c.put(at)
	}
}

// put puts the highlight on the entry at index.
func (c *Choice[S]) put(index int) {
	c.Cursor, c.on = index, mark{at: index}
	if index >= 0 && index < len(c.now) {
		c.on.item = c.now[index]
	}
}

// shown returns the places in items of the entries that are shown: all, or those that have
// what the user looks for. best is the one of them that fits it best, or -1 when there is none.
func (c *Choice[S]) shown(items []Item) (places []int, best int) {
	places, best = make([]int, 0, len(items)), -1
	least, query := math.MaxInt, find.For(c.find.Text())
	for i, it := range items {
		rank, ok := 0, true
		if c.find.Active() {
			rank, ok = query.Rank(plain(it.Label), plain(it.Detail), plain(it.Badge))
		}
		if ok {
			places = append(places, i)
			if rank < least {
				least, best = rank, i
			}
		}
	}
	return places, best
}

// plain is s without its styling. Most texts have none.
func plain(s string) string {
	if strings.Contains(s, "\x1b") {
		return ansi.Strip(s)
	}
	return s
}

// highlight puts the highlight on the entry at index.
func (c *Choice[S]) highlight(ctx *dashygotui.Context[S], index int) {
	c.put(index)
	if c.OnMove != nil {
		c.OnMove(ctx, index)
	}
}

// toBest puts the highlight on the entry that fits best, unless its own is shown.
func (c *Choice[S]) toBest(ctx *dashygotui.Context[S]) {
	if places, best := c.shown(c.now); best >= 0 && (c.on.gone || !slices.Contains(places, c.Cursor)) {
		c.highlight(ctx, best)
	}
}

// TakePaste adds what the user has pasted, as one line, to the text that is looked for, while
// that is being typed. It reports whether it did. The dashboard calls it.
func (c *Choice[S]) TakePaste(ctx *dashygotui.Context[S], text string) (taken bool) {
	if !c.find.Typing() {
		return false
	}
	c.find.Paste(text)
	c.follow(ctx)
	c.toBest(ctx)
	return true
}

// HandleKey implements dashygotui.Modal.
func (c *Choice[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	name := msg.String()
	does := choiceRules(ctx.Keys()).action(name)
	c.follow(ctx)
	if c.saving && does != actCancel {
		return nil
	}
	c.errText = ""
	if c.find.Typing() {
		if c.find.Type(msg) {
			c.toBest(ctx)
			return nil
		}
		if does == actNone {
			return nil
		}
		if does != actCancel { // which shows all entries again
			c.find.Close()
		}
	}
	if does != actType {
		c.digits = ""
	}
	switch does {
	case actFind:
		c.find.Open()
	case actUp, actDown, actPageUp, actPageDown, actFirst, actLast:
		c.move(ctx, does)
	case actAccept:
		return c.accept(ctx)
	case actCancel:
		if escSave(ctx, &c.saver) {
			return nil
		}
		if !c.saving && c.find.Clear() { // out one step at a time
			return nil
		}
		ctx.PopModal()
		if c.OnCancel != nil {
			return c.OnCancel(ctx)
		}
	case actType:
		c.find.Clear() // the numbers are those of all entries
		c.jump(ctx, name)
	}
	return nil
}

// move moves the highlight among the entries that are shown. Up and down go round, a page
// stops at the ends.
func (c *Choice[S]) move(ctx *dashygotui.Context[S], does action) {
	b := c.box(ctx, ctx.Size())
	n := len(b.places)
	if n == 0 {
		return
	}
	at, on := slices.BinarySearch(b.places, c.Cursor)
	if does == actDown && (!on || c.on.gone) {
		at-- // down leads to the one that is in its place now
	}
	to := b.pos.Cursor(does.moves(), at)
	switch {
	case does == actUp && at <= 0:
		to = n - 1
	case does == actDown && at == n-1:
		to = 0
	}
	c.highlight(ctx, b.places[to])
}

// jump goes to an entry by its number, of which digit is the next one. A digit that cannot go
// on with the number that was typed begins another.
func (c *Choice[S]) jump(ctx *dashygotui.Context[S], digit string) {
	n := len(c.now)
	for _, number := range []string{c.digits + digit, digit} {
		if i, err := strconv.Atoi(number); err == nil && i >= 1 && i <= n {
			c.digits = number
			c.highlight(ctx, i-1)
			return
		}
	}
	c.digits = ""
}

// accept takes the highlighted entry, once Ask has been answered.
func (c *Choice[S]) accept(ctx *dashygotui.Context[S]) tea.Cmd {
	places, _ := c.shown(c.now)
	switch {
	case len(c.now) == 0: // there is nothing to choose
		ctx.PopModal()
		return nil
	case c.on.gone:
		return c.choose(ctx)
	case !slices.Contains(places, c.Cursor): // nothing is highlighted: what the user looks for is not there
		return nil
	}
	if c.Ask == nil {
		return c.choose(ctx)
	}
	return ctx.Ask(c.Ask(ctx, c.Cursor), func(ctx *dashygotui.Context[S]) tea.Cmd {
		c.follow(ctx) // there may be others by now
		return c.choose(ctx)
	})
}

// choose saves or selects the highlighted entry, if that is still there.
func (c *Choice[S]) choose(ctx *dashygotui.Context[S]) tea.Cmd {
	idx := c.Cursor
	if c.on.gone {
		ctx.Flash(plain(c.on.item.Label) + " is not there any more.")
		return nil
	}
	if save := c.Save; save != nil {
		return startSave(ctx, &c.saver, c.Pending, func(cc context.Context) (string, error) { return save(cc, idx) })
	}
	if c.OnSelect == nil {
		return accept(ctx)
	}
	ctx.CloseModal()
	return c.OnSelect(ctx, idx)
}

// OnResult implements dashygotui.ResultModal: it takes the result of Save.
func (c *Choice[S]) OnResult(ctx *dashygotui.Context[S], res dashygotui.TaskResult) (bool, tea.Cmd) {
	return endSave(ctx, &c.saver, res, c.OnSaved)
}

// choiceBox is a [Choice] laid out for a terminal of some size.
type choiceBox struct {
	w          int
	items      []Item
	places     []int      // of the entries that are shown, in items
	pos        scroll.Pos // which of those are on screen
	head, foot []string
	list       int // the rows of the list between them
}

// each is how many rows an entry has.
const each = 2

// long reports whether there are more entries than fit.
func (b *choiceBox) long() bool { return b.list < each*len(b.items) }

// box lays the pop-up out.
func (c *Choice[S]) box(ctx *dashygotui.Context[S], size dashygotui.Size) *choiceBox {
	th := ctx.Theme()
	b := &choiceBox{w: width(size.Cols, 72), items: c.now}
	b.places, _ = c.shown(b.items)
	inner := b.w - 4
	var head []string
	if c.Help != "" {
		head = append(link.Wrap(th, c.Help, inner), "")
	}
	if c.Intro != nil {
		if lines := c.Intro(ctx, inner); len(lines) > 0 {
			head = append(append(head, lines...), "")
		}
	}
	foot := append(rows(ctx, &c.saver, inner), "")
	b.arrange(th, size.Rows-2, head, append(foot, c.keys(ctx, inner, false)...))
	if b.long() {
		b.arrange(th, size.Rows-2, head, append(foot, c.keys(ctx, inner, true)...))
	}
	at, _ := slices.BinarySearch(b.places, c.Cursor)
	b.pos = scroll.Around(at, len(b.places), b.list/each)
	return b
}

// arrange divides the rows of the box between the list and what is above and below it. The
// list has room for two entries at least, or for one with an error that needs it: a long head
// is cut short, and blank rows go.
func (b *choiceBox) arrange(th *theme.Theme, rows int, head, foot []string) {
	least := each * min(max(len(b.items), 1), 2)
	b.foot = squeeze(foot, rows-least)
	room := rows - len(b.foot) - least
	if b.head = head; len(head) > room {
		b.head = cut(th, squeeze(head, room), room, b.w-4)
	}
	fit := max((rows-len(b.head)-len(b.foot))/each, 1)
	b.list = each * min(fit, len(b.items)) // as high as ever while the user looks for something
}

// keys are the rows that name the keys. Where they do not all fit, those that move go first,
// and then the one that finds, which is only named for a long list.
func (c *Choice[S]) keys(ctx *dashygotui.Context[S], inner int, long bool) []string {
	th, k := ctx.Theme(), ctx.Keys()
	rs := choiceRules(k)
	back := cmp.Or(c.FooterCancel, cancelWord(ctx))
	if c.find.Active() {
		back = "Show all"
	}
	all := []string{rs.upDown(th, k), "Move",
		keylabel.Name(rs.first(k.Select, actAccept, "enter")), cmp.Or(c.FooterSelect, "Select"), rs.back(k), back}
	must := all[2:]
	if name := rs.first(k.Find, actFind, ""); long && name != "" && !c.find.Typing() {
		all = append(all, keylabel.Name(name), "Find")
	}
	for _, some := range [][]string{all, all[2:]} {
		if row, whole := keyRow(th, inner, some...); whole {
			return []string{row}
		}
	}
	return keyRows(th, inner, must...)
}

// Render implements dashygotui.Modal.
func (c *Choice[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	c.follow(ctx)
	th, b := ctx.Theme(), c.box(ctx, size)
	inner := b.w - 4
	body := slices.Clone(b.head)
	switch {
	case len(b.items) == 0:
		body = append(body, th.Muted.Render(th.Trunc("There is nothing to choose from.", inner)))
	case len(b.places) == 0:
		body = append(body, cut(th, text.Wrap(c.find.Nothing(), inner), b.list, inner)...)
	}
	for _, i := range b.places[b.pos.At : b.pos.At+b.pos.Shown] {
		it := b.items[i]
		body = append(body, chart.ChoiceRows(th, i+1, it.Label, it.Badge, it.Detail, inner, i == c.Cursor && !c.on.gone)...)
	}
	for len(body) < len(b.head)+b.list {
		body = append(body, "")
	}
	body = append(body, b.foot...)

	box := scroll.Box{Title: c.Title, Body: body, Pos: b.pos, Top: len(b.head), Rows: b.list}
	switch {
	case c.Badge != nil:
		box.Badge = c.Badge(ctx)
	case b.long():
		box.Badge = ctx.Count(len(b.items), "choices")
	}
	if c.find.Active() {
		box.Notes = c.find.Say(th, b.w-10, len(b.places), len(b.items))
	}
	return panel.ClipHeight(box.Draw(th, b.w, len(body)+2), size.Rows)
}
