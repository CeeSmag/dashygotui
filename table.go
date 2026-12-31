package dashygotui

import (
	"cmp"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/internal/find"
	"github.com/CeeSmag/dashygotui/internal/harmless"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// Table is a list of things in columns, each thing an R of the state's: the users of a server,
// builds, backups. It is the Table of a [Widget], a panel of a page, or of a [View], a full
// screen. The user opens a row with Enter: a pop-up with all of the thing, what the columns had
// no room for as well, and what can be done with it. In a view "/" leaves only the rows with the
// words that are typed.
//
// Until the user has moved, the cursor is on the first row, so a list with the newest thing on top
// goes on showing that. From then on it stays on its thing, whatever comes and goes around it.
// When the thing itself goes, its row stays, crossed out, until the user moves on, and nothing can
// be done with it: no key ever means another thing than the one it was pressed for.
type Table[S, R any] struct {
	// Rows returns the things, read from the state, in the order they are shown in. It is
	// called after every key press and message, so return a list that is there already, such as
	// a field of the state, and do not make one. It is called before the first poll as well, with
	// [Config.Initial]: without one, a state that is a pointer is nil then. Required.
	Rows func(s S) []R
	// Key is what tells one thing from all others for as long as it exists: an ID, a path, a
	// name that is unique. With two that have the same one, nothing can be done. Required.
	Key func(r R) string
	// Columns are what is shown of a thing, the most important first: the first one names it,
	// and where there is no room for all, the last are left out. Required.
	Columns []Column[R]
	// Empty is shown when there is nothing: "No backups yet." Optional.
	Empty string
	// Keys returns what can be done with a thing as it and the state are now, so leave out what
	// makes no sense. It is called on every key press and frame of its pop-up. The keys work there
	// as those of a modal.Notice do, and the pop-up names those with a Label. An Ask is put first;
	// when the thing has gone by the time it is answered, or is one that this key is not offered
	// for any more, nothing is done. A key whose task is still running does not start it again
	// from this table, and a user who wants to leave meanwhile is asked, as for a row. Scope is
	// not used. Optional.
	Keys func(ctx *Context[S], r R) []Shortcut[S]
}

// Column is one column of a [Table].
type Column[R any] struct {
	// Title is the header, and the name in the pop-up with all of the thing.
	Title string
	// Text is what the column says of a thing, without styling. In the table it is one line,
	// cut short where it has to be; the pop-up has all of it. Set Text or Status.
	Text func(r R) string
	// Status is how the thing stands, drawn with its mark: "✓ Running". Where there is no room
	// for all of a long one it is cut short, but its mark and its first words stay.
	Status func(r R) Status
	// Right puts the column to the right, for numbers. It is never cut short.
	Right bool
	// Opened leaves the column to the pop-up with all of a thing: the table itself has more room
	// for the others then. "/" finds what it says as well. The first column cannot have it.
	Opened bool
}

// words is what the column says of r, over as many lines as that has, and in which style. A text
// has none.
func (c Column[R]) words(th *theme.Theme, r R) (words string, style lipgloss.Style, styled bool) {
	if c.Status == nil {
		return harmless.Text(c.Text(r)), style, false
	}
	st := c.Status(r)
	mark, style := st.Tone.mark(th)
	return strings.TrimSpace(mark + " " + harmless.Text(st.Text)), style, true
}

// cell is words on one line.
func (c Column[R]) cell(th *theme.Theme, r R) (words string, style lipgloss.Style, styled bool) {
	words, style, styled = c.words(th, r)
	if strings.Contains(words, "\n") {
		words = text.OneLine(words)
	}
	return words, style, styled
}

func (c Column[R]) align(s string, w int) string {
	if c.Right {
		return strings.Repeat(" ", max(w-text.Width(s), 0)) + s
	}
	return text.Pad(s, w)
}

// tableOf is a [Table] of the state S, whatever its things are.
type tableOf[S any] interface {
	problem() string       // what is wrong with it, or ""
	open(*Context[S]) list // shows it in one place, from its start
}

// tableProblem is what is wrong with t, or "". A nil *Table cannot say so itself.
func tableProblem[S any](t tableOf[S]) string {
	if v := reflect.ValueOf(t); v.Kind() == reflect.Pointer && v.IsNil() {
		return "the table is nil"
	}
	return t.problem()
}

func (t Table[S, R]) open(c *Context[S]) list {
	drawn := slices.DeleteFunc(slices.Clone(t.Columns), func(col Column[R]) bool { return col.Opened })
	return &listOf[S, R]{t: t, c: c, drawn: drawn}
}

func (t Table[S, R]) problem() string {
	switch {
	case t.Rows == nil:
		return "the table has no Rows"
	case t.Key == nil:
		return "the table has no Key, which tells which row is which when the list changes"
	case len(t.Columns) == 0:
		return "the table has no Columns"
	case t.Columns[0].Opened:
		return "the first column names the thing, so it cannot be for the opened one only"
	}
	for i, col := range t.Columns {
		if (col.Text == nil) == (col.Status == nil) {
			return fmt.Sprintf("column %d (%q) needs either a Text or a Status", i+1, col.Title)
		}
	}
	return ""
}

// name is what a thing is called: what its first column says.
func (t Table[S, R]) name(c *Context[S], r R) string {
	words, _, _ := t.Columns[0].cell(c.m.th, r)
	return cmp.Or(words, harmless.Line(t.Key(r)))
}

// gone is what the user is told who wants something of a thing that is there no more.
func (t Table[S, R]) gone(c *Context[S], r R) {
	c.m.setFlash(c.m.wording(t.name(c, r)+" is not there any more."), false, FlashHint)
}

// list is a table in one place on the screen, whatever its things are. Only Update changes it, and
// drawing goes by what it was then: Rows may return another list the next time.
type list interface {
	sync(watched bool) // brings it in line with the state; watched says that the user is in it
	where() *spot      // how much there is, and where the user is in it
	goTo(row int)      // puts the cursor on a row, or on the nearest one there is
	enter()            // opens the thing with the cursor
	about() (name, does string)
	height(w int) int
	draw(w int, pos scroll.Pos, titles, focus bool) []string
}

// spot is where the user is in a list.
type spot struct {
	find       find.Field // what they look for
	all, shown int        // how many things there are, and how many of them are shown
	at         int        // the row with the cursor
	on         bool       // there is one
	chosen     bool       // the user has moved: the cursor is on a thing, and not just on the first row
	gone       bool       // the thing has gone, and its row is one more than those shown
}

func (s *spot) where() *spot { return s }

// opens reports whether there is a thing to open.
func (s *spot) opens() bool { return s.on && !s.gone }

// rows is how many rows there are.
func (s *spot) rows() int {
	if s.gone {
		return s.shown + 1
	}
	return s.shown
}

// listOf is a [Table] in one place.
type listOf[S, R any] struct {
	spot
	t     Table[S, R]
	c     *Context[S]
	drawn []Column[R] // the columns that are not for the opened thing only

	data   []R
	order  []int  // while something is looked for, the places in data of what is shown
	text   string // for which text that is
	widths []int  // the widest text of each column so far

	thing        R      // the one with the cursor, as it was last seen
	key          string // its Key
	above, below string // and those of its neighbours

	frame uint64 // when it was last brought in line
	tick  int
}

// row is the thing in a row of those shown.
func (l *listOf[S, R]) row(i int) R { return l.data[l.index(i)] }

// index is where that is in data.
func (l *listOf[S, R]) index(i int) int {
	if l.order != nil {
		return l.order[i]
	}
	return i
}

// keyOf is its Key, or "" when there is no such row.
func (l *listOf[S, R]) keyOf(i int) string {
	if i < 0 || i >= l.shown {
		return ""
	}
	return l.t.Key(l.row(i))
}

// place is the row of the thing called key, or -1. It is most often still in row at; of several it
// is the nearest to that.
func (l *listOf[S, R]) place(key string, at int) int {
	if at >= 0 && at < l.shown && l.keyOf(at) == key {
		return at
	}
	return nearest(l.shown, at, func(i int) bool { return l.keyOf(i) == key })
}

// nearest is that of 0 to n-1 which is it and is the nearest to at, or -1.
func nearest(n, at int, is func(i int) bool) int {
	best := -1
	for i := range n {
		if is(i) && (best < 0 || max(i-at, at-i) < max(best-at, at-best)) {
			best = i
		}
	}
	return best
}

func (l *listOf[S, R]) sync(watched bool) {
	m, was, best := l.c.m, l.data, 0
	l.data = l.t.Rows(m.state)
	l.all = len(l.data)
	news := l.all != len(was) || l.all > 0 && &l.data[0] != &was[0]
	frame := m.frame.Load()
	if frame-l.frame > 1 { // it was not on screen, and the user comes back to it
		watched, news, l.widths = false, true, nil
	}
	l.frame = frame
	if words := l.find.Text(); words != l.text { // the cursor goes by these now
		l.text, l.on, l.gone, news = words, false, false, true
	}
	if news || m.ticks != l.tick { // it may also have been changed in place
		l.tick = m.ticks
		best = l.look()
	}
	at := -1
	if l.chosen {
		at = l.place(l.key, l.at)
	}
	switch {
	case at >= 0:
		l.put(at)
	case l.on && l.chosen && watched: // it has gone, and its row stays between its neighbours
		l.gone = true
		if below := l.place(l.below, l.at); below >= 0 {
			l.at = below
		} else if above := l.place(l.above, l.at-1); above >= 0 {
			l.at = above + 1
		}
		l.at = min(l.at, l.shown)
	case l.shown == 0:
		l.at, l.on, l.gone = 0, false, false
		l.chosen = l.chosen && l.all > 0 // what comes after an empty list is new to the user
	case !l.on && l.text != "":
		l.put(best)
		l.chosen = true
	default:
		l.put(min(l.at, l.shown-1))
	}
	below := l.at + 1
	if l.gone {
		below--
	}
	l.above, l.below = l.keyOf(l.at-1), l.keyOf(below)
	l.measure(news)
}

// look finds the things with the words that are looked for, and says in which row the best one is.
// That with the cursor stays among them when it has changed and has them no more.
func (l *listOf[S, R]) look() (best int) {
	l.order, l.shown = nil, l.all
	if l.text == "" {
		return 0
	}
	q, least := find.For(l.text), math.MaxInt
	l.order = []int{}
	says := make([]string, len(l.t.Columns))
	for i, r := range l.data {
		for n, col := range l.t.Columns {
			says[n], _, _ = col.words(l.c.m.th, r)
		}
		rank, ok := q.Rank(says[0], says[1:]...)
		if ok && rank < least {
			least, best = rank, len(l.order)
		}
		if ok || l.on && l.t.Key(r) == l.key {
			l.order = append(l.order, i)
		}
	}
	l.shown = len(l.order)
	return best
}

// put puts the cursor on the thing in row at.
func (l *listOf[S, R]) put(at int) {
	l.at, l.on, l.gone = at, true, false
	l.thing = l.row(at)
	l.key = l.t.Key(l.thing)
}

func (l *listOf[S, R]) goTo(row int) {
	if l.gone && row > l.at {
		row-- // its row goes
	}
	row = max(min(row, l.shown-1), 0)
	switch {
	case l.shown == 0:
		l.on, l.gone = false, false
	case row != l.at || l.gone:
		l.put(row)
		l.chosen = true
	}
}

func (l *listOf[S, R]) enter() {
	switch {
	case l.gone:
		l.t.gone(l.c, l.thing)
	case l.on:
		l.chosen = true
		p, _ := l.c.m.current()
		place := fmt.Sprintf("%p", p.panels[l.c.m.sect].widget) // each panel has its own
		l.c.PushModal(&card[S, R]{t: l.t, place: place, key: l.key, thing: l.thing, at: l.index(l.at)})
	}
}

// about is what the help says of the row with the cursor: the name of its thing, if it is there, and
// what Enter does with it, or why it does nothing.
func (l *listOf[S, R]) about() (name, does string) {
	enter := keylabel.Name(keylabel.First(keylabel.Keys(l.c.m.d.keys.Select), ""))
	switch {
	case l.gone:
		return "", l.t.name(l.c, l.thing) + " is not there any more."
	case !l.on:
		return "", strings.Join(l.nothing(math.MaxInt), " ")
	case enter == "":
		return l.t.name(l.c, l.thing), ""
	case l.t.Keys == nil:
		return l.t.name(l.c, l.thing), enter + " shows every detail."
	}
	return l.t.name(l.c, l.thing), enter + " shows every detail, and what you can do."
}

// measure notes how wide the texts are that are on screen, or will be after the next key, and
// after news some from all over the list. While the list is on screen a column only becomes wider:
// the others do not jump about when it changes.
func (l *listOf[S, R]) measure(news bool) {
	if l.widths == nil {
		for _, col := range l.drawn {
			l.widths = append(l.widths, text.Width(col.Title))
		}
	}
	widen := func(r R) {
		for n, col := range l.drawn {
			words, _, _ := col.cell(l.c.m.th, r)
			l.widths[n] = max(l.widths[n], text.Width(words))
		}
	}
	for i := max(l.at-l.c.m.rows, 0); i < min(l.at+l.c.m.rows, l.shown); i++ {
		widen(l.row(i))
	}
	if some := min(l.all, 100); news {
		for i := range some {
			widen(l.data[i*l.all/some])
		}
	}
}

// How a table is laid out.
const (
	tableNeed = 7  // the rows without which it is of no use: the borders, the titles and four things
	tableCols = 60 // the width under which it has no panel beside it
	tableLead = 2  // the cells before a row, for the cursor
	tableGap  = 2  // and between two columns
	tableName = 20 // the first column and a state are not cut shorter than this
	tableText = 10 // nor any other text: the last columns are left out before that
)

// fit is how wide the columns are that have room in w cells, and what says how many have none.
func (l *listOf[S, R]) fit(w int) (widths []int, missing string) {
	all := len(l.drawn)
	if widths = l.share(w); len(widths) == all {
		return widths, ""
	}
	widths = l.share(w - len(fmt.Sprintf(" +%d", all)))
	return widths, fmt.Sprintf(" +%d", all-len(widths))
}

// share divides w cells among the columns: as many as there is room for, from the first on. A
// number gets all it needs, and what is left goes to the others, cell by cell.
func (l *listOf[S, R]) share(w int) (out []int) {
	left, gap := max(w, 0), 0
	for n, col := range l.drawn {
		need, least := l.widths[n], tableText
		if n == 0 || col.Status != nil {
			least = tableName
		}
		if !col.Right {
			need = min(need, least)
		}
		if n == 0 {
			need = min(need, left)
		}
		if need+gap > left {
			break
		}
		out = append(out, need)
		left -= need + gap
		gap = tableGap
	}
	for more := true; more; {
		more = false
		for n := range out {
			if out[n] < l.widths[n] && left > 0 {
				out[n]++
				left--
				more = true
			}
		}
	}
	return out
}

// nothing is what a list says in which there is nothing to show.
func (l *listOf[S, R]) nothing(w int) []string {
	say := cmp.Or(l.t.Empty, "There is nothing here.")
	switch {
	case !l.c.m.ready && l.c.m.d.cfg.Poll != nil:
		say = "Not known yet."
	case l.all > 0:
		say = l.find.Nothing()
	}
	return text.Wrap(say, max(w-tableLead, 1))
}

func (l *listOf[S, R]) height(w int) int {
	if l.rows() == 0 {
		return len(l.nothing(w))
	}
	return 1 + l.rows()
}

func (l *listOf[S, R]) draw(w int, pos scroll.Pos, titles, focus bool) (out []string) {
	th, lead := l.c.m.th, strings.Repeat(" ", tableLead)
	pointer := lead
	if focus {
		pointer = th.Key.Render(th.Pointer()) + " "
	}
	if l.rows() == 0 {
		for _, words := range l.nothing(w) {
			out = append(out, pointer+th.Muted.Render(words))
			pointer = lead
		}
		return out
	}
	widths, missing := l.fit(w - tableLead)
	columns, gap := l.drawn[:len(widths)], strings.Repeat(" ", tableGap)
	cells := make([]string, len(widths))
	if titles {
		for n, col := range columns {
			cells[n] = col.align(th.Trunc(col.Title, widths[n]), widths[n])
		}
		out = append(out, th.Muted.Render(text.Fit(lead+strings.Join(cells, gap), w-len(missing))+missing))
	}
	for i := pos.At; i < pos.At+pos.Shown; i++ {
		r, before, cursor := l.thing, lead, l.on && i == l.at
		crossed := cursor && l.gone
		switch {
		case crossed:
			before = ansi.Truncate(pointer, 1, "") + th.Red.Render(th.G.Cross)
		case cursor:
			before = pointer
		case l.gone && i > l.at:
			r = l.row(i - 1)
		default:
			r = l.row(i)
		}
		for n, col := range columns {
			words, style, styled := col.cell(th, r)
			if crossed {
				style, styled = th.Muted, true
			} else if cursor && focus && !styled {
				style, styled = th.White, true
			}
			cells[n] = col.align(th.Trunc(words, widths[n]), widths[n])
			if styled {
				cells[n] = style.Render(cells[n])
			}
		}
		out = append(out, before+strings.Join(cells, gap))
	}
	return out
}

// card is the pop-up with all of one thing of a [Table], as it is now, and what can be done with
// it.
type card[S, R any] struct {
	t     Table[S, R]
	place string // which table it was opened from: another may have a thing with the same key
	key   string
	at    int // where it is in what Rows returns
	thing R   // as it was last seen

	gone  bool // it is not there any more
	twin  bool // there are two with its Key: nobody can say which one is meant
	acted bool // the user has done something with it
}

// look sees how the thing is now.
func (k *card[S, R]) look(c *Context[S]) {
	data, same := k.t.Rows(c.m.state), 0
	at := nearest(len(data), k.at, func(i int) bool {
		is := k.t.Key(data[i]) == k.key
		if is {
			same++
		}
		return is
	})
	if k.gone, k.twin = at < 0, same > 1; !k.gone {
		k.at, k.thing = at, data[at]
	}
}

// keys are what can be done with the thing, without the keys that do something else in every
// pop-up.
func (k *card[S, R]) keys(c *Context[S]) (out []Shortcut[S]) {
	if k.t.Keys == nil || k.gone || k.twin {
		return nil
	}
	b := c.m.d.keys
	taken := []string{"esc"}
	for _, b := range []key.Binding{b.Up, b.Down, b.PageUp, b.PageDown, b.Home, b.End, b.Force} {
		taken = append(taken, keylabel.Keys(b)...)
	}
	for _, s := range k.t.Keys(c, k.thing) {
		if s.Key = strings.ToLower(s.Key); !slices.Contains(taken, s.Key) {
			out, taken = append(out, s), append(taken, s.Key)
		}
	}
	return out
}

// HandleKey implements [Modal].
func (k *card[S, R]) HandleKey(c *Context[S], msg tea.KeyPressMsg) tea.Cmd {
	k.look(c)
	name, b, keys := msg.String(), c.m.d.keys, k.keys(c)
	if i := slices.IndexFunc(keys, func(s Shortcut[S]) bool { return s.Key == strings.ToLower(name) }); i >= 0 {
		return k.act(c, keys[i])
	}
	switch {
	case name == "esc", name == "q", key.Matches(msg, b.Back), // and the others when it is only to be read
		len(keys) == 0 && (name == "enter" || name == "space" || key.Matches(msg, b.Select)):
		c.PopModal()
	case k.gone:
		k.t.gone(c, k.thing)
	}
	return nil
}

// act does what a key is for, once its question has been answered. The thing may have gone by
// then, or be one that this makes no sense for. As with a row, a task that it has started and that
// is still running is not started again.
func (k *card[S, R]) act(c *Context[S], s Shortcut[S]) tea.Cmd {
	me := rowID{view: strings.Join([]string{k.place, k.key, s.Key}, "\x00"), number: -1, // like no row of the map
		name: strings.TrimSpace(s.Label + " " + k.t.name(c, k.thing))}
	if c.m.busy(me) {
		c.m.setFlash(cmp.Or(s.Label, "It")+" is still running.", false, FlashHint)
		c.m.flashRow = me // until it is not
		return nil
	}
	if s.Ask == nil {
		defer c.m.actFor(me)()
		k.acted = k.acted || s.Run != nil || s.Do != nil
		if s.Opens != "" {
			c.CloseModal()
		}
		return s.run(c)
	}
	return c.Ask(s.Ask(c), func(c *Context[S]) tea.Cmd {
		k.look(c)
		for _, now := range k.keys(c) {
			if now.Key == s.Key && now.Label == s.Label {
				now.Ask = nil
				return k.act(c, now)
			}
		}
		if k.gone {
			k.t.gone(c, k.thing)
		} else {
			c.Flash("Nothing was done: " + k.t.name(c, k.thing) + " has changed meanwhile.")
		}
		return nil
	})
}

// over reports whether the pop-up has nothing more to say: the user has done something with the
// thing, and now it has gone. One that has gone by itself stays, to say so.
func (k *card[S, R]) over() bool { return k.gone && k.acted }

// lay lays the pop-up out for a terminal of the given size.
func (k *card[S, R]) lay(c *Context[S], size Size) (lines []string, w int, pos scroll.Pos) {
	w = size.Cols
	if some := min(76, w-4); some >= 30 { // as those of package modal
		w = some
	}
	th, inner, names := c.m.th, max(w-4, 1), panel.LabelWidth
	for _, col := range k.t.Columns {
		names = max(names, text.Width(col.Title))
	}
	names = min(names, inner/2)
	for _, col := range k.t.Columns {
		words, style, _ := col.words(th, k.thing)
		if k.gone {
			style = th.Muted
		}
		name := col.Title
		for part := range strings.SplitSeq(cmp.Or(words, "-"), "\n") {
			for _, l := range text.Wrap(part, max(inner-names-1, 1)) {
				lines = append(lines, th.Muted.Render(th.Fit(name, names))+" "+style.Render(l))
				name = ""
			}
		}
	}
	return lines, w, scroll.From(c.ModalScroll(), len(lines), max(size.Rows-4, 1))
}

// ScrollMax implements [ScrollableModal]. The dashboard asks for it after every message, so this
// is also where the pop-up sees how the thing is now.
func (k *card[S, R]) ScrollMax(c *Context[S], size Size) int {
	k.look(c)
	_, _, pos := k.lay(c, size)
	Local[scroll.Shown](c, "").Rows = pos.Shown
	return pos.Total - pos.Shown
}

// Render implements [Modal].
func (k *card[S, R]) Render(c *Context[S], size Size) []string {
	th, m := c.m.th, c.m
	lines, w, pos := k.lay(c, size)
	var hints []panel.Hint
	for _, s := range k.keys(c) {
		if s.Label != "" {
			s.Display = cmp.Or(s.Display, keylabel.Glyph(th.G, s.Key))
			hints = append(hints, m.shortcutHint(s))
		}
	}
	if pos.More() {
		hints = m.addKeyHint(hints, m.pairLabel(m.d.keys.Up, m.d.keys.Down), "Scroll", th.Key, 1)
	}
	hints = append(hints, m.hint("Esc", "Back", th.Key, 1000))
	room := w - 10 // what the border leaves
	for i := len(hints) - 1; i >= 0 && text.Width(panel.FitHints(th, hints, math.MaxInt)) > room; i-- {
		hints[i].Label = "" // a key nobody can see might as well not be there
	}
	box := scroll.Box{Title: k.t.name(c, k.thing), Body: lines[pos.At : pos.At+pos.Shown], Pos: pos, Notes: []string{panel.FitHints(th, hints, room)}}
	switch {
	case k.gone:
		box.Badge = th.Red.Render(th.G.Cross + " Gone")
	case k.twin && k.t.Keys != nil:
		box.Badge = th.Amber.Render("! Two with this key")
	}
	return box.Draw(th, w, pos.Shown+2)
}

// count is how many rows there are to move between in the panel with the focus. That of a thing that
// has gone counts for two: the user can leave it even when there is no other.
func (m *model[S]) count() int {
	l := m.list(m.sect)
	switch {
	case l == nil:
		return len(m.currentItems())
	case l.where().gone:
		return l.where().rows() + 1
	}
	return l.where().rows()
}

// isTable reports whether the panel is a table.
func (d panelDef[S]) isTable() bool { return d.widget != nil && d.widget.Table != nil }

// list is the table in a panel of the page or window on screen, or nil when there is none.
func (m *model[S]) list(panel int) list {
	p, ok := m.current()
	if !ok || panel < 0 || panel >= len(p.panels) || !p.panels[panel].isTable() {
		return nil
	}
	if m.lists == nil {
		m.lists = map[int]list{}
	}
	if m.lists[panel] == nil {
		m.lists[panel] = p.panels[panel].widget.Table.open(m.ctx)
		m.lists[panel].sync(false)
	}
	return m.lists[panel]
}

// holdLists brings the tables on screen in line with the state, after every message.
func (m *model[S]) holdLists() {
	p, _ := m.current()
	for i := range p.panels {
		if l := m.list(i); l != nil {
			l.sync(i == m.sect)
		}
	}
	// The pop-up of a thing that the user has removed closes by itself, but not under their
	// hands: a key for it would go to the page. For one that is on its way see justShut.
	if top := m.topPopup(); top != nil && m.now().Sub(m.keyAt) >= pause {
		if k, ok := top.modal.(interface{ over() bool }); ok && k.over() {
			m.popPopup()
			m.shut = m.now()
		}
	}
}

// justShut reports whether a pop-up has closed by itself so lately that the user cannot have seen
// it: the key they press is still for that. On a clock that stands still, as in a test, it is not.
func (m *model[S]) justShut() bool {
	ago := m.now().Sub(m.shut)
	early := 0 < ago && ago < twice
	if early {
		m.nudge("One moment: a pop-up has just closed.")
	}
	return early
}

// tableRows is how the table in panel i, h rows high, is divided: how many of its fields there is
// room for above the table, which of its rows are on screen, and whether the names of the columns
// are.
func (m *model[S]) tableRows(i, fields, h int) (above int, pos scroll.Pos, titles bool) {
	at, inner := m.list(i).where(), max(h-2, 0)
	above = min(fields, max(inner-3, 0)) // the names and two things come first
	room := inner - above
	if titles = room > 1; titles {
		room--
	}
	return above, scroll.Around(at.at, at.rows(), room), titles
}

// tablePanel draws the table in panel i, wd, and its fields into a w x h panel.
func (m *model[S]) tablePanel(wd Widget[S], i int, fields []panel.Field, w, h int) []string {
	l, th, inner := m.list(i), m.th, max(w-4, 0)
	above, pos, titles := m.tableRows(i, len(fields), h)
	body := panel.Fields(th, inner, fields...)
	if above > 0 && above < len(body) { // as for the columns that have no room
		missing := fmt.Sprintf(" +%d", len(body)-above)
		body[above-1] = text.Fit(body[above-1], inner-len(missing)) + th.Muted.Render(missing)
	}
	body = append(body[:above], l.draw(inner, pos, titles, i == m.sect)...)
	at := l.where()
	box := scroll.Box{Title: wd.Title, Badge: th.Muted.Render(fmt.Sprintf("[%d]", at.all)), Note: wd.Subtitle, Body: body, Pos: pos,
		Top: len(body) - pos.Shown, Rows: pos.Shown}
	if wd.Badge != nil {
		box.Badge = wd.Badge(m.ctx)
	}
	if at.find.Active() {
		box.Notes = at.find.Say(th, w-10, at.shown, at.all)
	}
	return box.Draw(th, w, h)
}

// viewSpot is where the user is in the view on screen, when that is one table, or else nil. Such a
// view finds in it. In a panel the key for that is not the table's.
func (m *model[S]) viewSpot() *spot {
	if m.view == "" || m.d.views[m.view].Table == nil {
		return nil
	}
	return m.list(0).where()
}

// finds does with a key what it is for in finding something in the view on screen, and reports
// whether it was. One that moves or opens ends the typing, and then does what it always does.
func (m *model[S]) finds(at *spot, msg tea.KeyPressMsg) (used bool) {
	typing, k := at.find.Typing(), m.d.keys
	switch {
	case typing && at.find.Type(msg):
	case msg.String() == "esc" || !typing && key.Matches(msg, k.Back):
		return at.find.Clear()
	case !typing, key.Matches(msg, k.Help): // of its keys the one that is no text
		return false
	case k.move(msg) != scroll.None || key.Matches(msg, k.Select):
		at.find.Close()
		return false
	}
	return true
}

// typedHints are the hints without a label for the keys that are only text while the user looks for
// something: another key is offered in their place.
func (m *model[S]) typedHints() (out []panel.Hint) {
	if at := m.viewSpot(); at == nil || !at.find.Typing() {
		return nil
	}
	k := m.d.keys
	for _, name := range slices.Concat(keylabel.Keys(k.Help), keylabel.Keys(k.Find), keylabel.Keys(k.Messages)) {
		if utf8.RuneCountInString(name) == 1 {
			out = append(out, panel.Hint{Key: name, Prio: -1})
		}
	}
	return out
}
