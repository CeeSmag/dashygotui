package modal

import (
	"cmp"
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/chart"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/text"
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
// j and k), Home and End move, a digit jumps to that entry, Enter selects, Esc
// or q cancels. The dashboard's own bindings for these ([dashygotui.KeyMap]: Up,
// Down, Home, End, Select, Back) work too. Cancelling while Save runs is as in an
// [Edit].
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
	// press, so badges can show live state. Optional.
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
	// go straight on. Cancelling it comes back to the list. The entry stays the one that
	// was asked about, by its index: where Rows may change meanwhile, remember here which
	// one that is. Optional.
	Ask func(ctx *dashygotui.Context[S], index int) dashygotui.Modal[S]
	// Save stores the entry at index in the background and returns a message for the
	// footer, or an error to show in the list, as [Edit]'s does. The modal stays open
	// meanwhile. It must return when ctx is cancelled. Set at most one of Save and
	// OnSelect.
	Save func(ctx context.Context, index int) (message string, err error)
	// Pending is the footer message while Save runs.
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
}

// items is the current list of entries.
func (c *Choice[S]) items(ctx *dashygotui.Context[S]) []Item {
	if c.Rows != nil {
		return c.Rows(ctx)
	}
	return c.Items
}

func (c *Choice[S]) move(ctx *dashygotui.Context[S], to int) {
	n := len(c.items(ctx))
	if n == 0 {
		return
	}
	c.Cursor = (to%n + n) % n
	if c.OnMove != nil {
		c.OnMove(ctx, c.Cursor)
	}
}

// HandleKey implements dashygotui.Modal.
func (c *Choice[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	name := msg.String()
	n := len(c.items(ctx))
	does := choiceRules(ctx.Keys()).action(name)
	if c.saving && does != actCancel {
		return nil
	}
	c.errText = ""
	switch does {
	case actUp:
		c.move(ctx, c.Cursor-1)
	case actDown:
		c.move(ctx, c.Cursor+1)
	case actFirst:
		c.move(ctx, 0)
	case actLast:
		c.move(ctx, n-1)
	case actAccept:
		if c.Cursor < 0 || c.Cursor >= n { // there is nothing to choose
			ctx.PopModal()
			return nil
		}
		idx := c.Cursor
		if c.Ask == nil {
			return c.choose(ctx, idx)
		}
		return ctx.Ask(c.Ask(ctx, idx), func(ctx *dashygotui.Context[S]) tea.Cmd { return c.choose(ctx, idx) })
	case actCancel:
		if escSave(ctx, &c.saver) {
			return nil
		}
		ctx.PopModal()
		if c.OnCancel != nil {
			return c.OnCancel(ctx)
		}
	case actType:
		if i := int(name[0]) - '1'; i >= 0 && i < n { // name is one digit
			c.move(ctx, i)
		}
	}
	return nil
}

// choose saves or selects the entry at idx.
func (c *Choice[S]) choose(ctx *dashygotui.Context[S], idx int) tea.Cmd {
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

// Render implements dashygotui.Modal.
func (c *Choice[S]) Render(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
	th := ctx.Theme()
	w := width(size.Cols, 72)
	inner := w - 4

	items := c.items(ctx)
	var head []string
	if c.Help != "" {
		head = append(head, text.Wrap(c.Help, inner)...)
		head = append(head, "")
	}
	if c.Intro != nil {
		if lines := c.Intro(ctx, inner); len(lines) > 0 {
			head = append(head, lines...)
			head = append(head, "")
		}
	}
	k := ctx.Keys()
	rs := choiceRules(k)
	foot := append(c.rows(th, inner), "", keys(th,
		keylabel.Pair(th.G, rs.first(k.Up, actUp, "up"), rs.first(k.Down, actDown, "down")), "Move",
		keylabel.Name(rs.first(k.Select, actAccept, "enter")), cmp.Or(c.FooterSelect, "Select"),
		rs.back(k), cmp.Or(c.FooterCancel, cancelWord(ctx))))

	// Each entry takes two rows; show a window of them around the cursor when
	// the terminal cannot hold the whole list.
	room := size.Rows - 2 - len(head) - len(foot)
	visible := max(room/2, 1)
	start := 0
	if len(items) > visible {
		start = min(max(c.Cursor-visible/2, 0), len(items)-visible)
	}
	end := min(start+visible, len(items))

	body := head
	if len(items) == 0 {
		body = append(body, th.Muted.Render(th.Trunc("There is nothing to choose from.", inner)))
	}
	for i := start; i < end; i++ {
		it := items[i]
		body = append(body, chart.ChoiceRows(th, i+1, it.Label, it.Badge, it.Detail, inner, i == c.Cursor)...)
	}
	body = append(body, foot...)

	badge := ""
	switch {
	case c.Badge != nil:
		badge = c.Badge(ctx)
	case len(items) > visible:
		badge = ctx.Count(len(items), "choices")
	}
	return popup(th, c.Title, badge, w, size.Rows, body)
}
