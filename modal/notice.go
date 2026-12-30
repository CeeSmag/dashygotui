package modal

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/panel"
)

// Notice is a read-only, scrollable pop-up for a report or a card. It closes on
// Enter, Esc, Space, b or q and on the dashboard's Select and Back keys, and
// scrolls with its movement keys (arrows, page, home and end by default).
//
// Give it static Title, Badge and Lines, or a Content function when the text
// depends on the width or on live state.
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

// ScrollMax implements dashygotui.ScrollableModal.
func (n *Notice[S]) ScrollMax(ctx *dashygotui.Context[S], size dashygotui.Size) int {
	if size.Cols <= 4 || size.Rows <= 4 {
		return 0
	}
	_, _, lines, _ := n.content(ctx, size.Cols)
	h := min(len(lines)+2, max(size.Rows-2, 3))
	return max(len(lines)-max(h-2, 1), 0)
}

// HandleKey implements dashygotui.Modal.
func (n *Notice[S]) HandleKey(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	if noticeRules(ctx.Keys()).action(msg.String()) == actCancel {
		ctx.CloseModal()
	}
	return nil
}

// closers are the keys the bottom border says close the notice: the first one
// bound to Select, the first other than Esc bound to Back, and q.
func (n *Notice[S]) closers(ctx *dashygotui.Context[S]) []string {
	k := ctx.Keys()
	rs := noticeRules(k)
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
	h := min(len(lines)+2, max(size.Rows-2, 3))
	visible := max(h-2, 1)
	scroll := min(ctx.ModalScroll(), max(len(lines)-visible, 0))
	window := lines
	if len(window) > visible {
		window = window[scroll : scroll+visible]
	}
	th := ctx.Theme()
	closers := n.closers(ctx)
	last := len(closers) - 1
	sub := "press " + closers[last] + " to return"
	if last > 0 {
		sub = "press " + strings.Join(closers[:last], ", ") + " or " + closers[last] + " to return"
	}
	if len(lines) > visible {
		k := ctx.Keys()
		arrows := keylabel.Pair(th.G, keylabel.First(keylabel.Keys(k.Up), ""), keylabel.First(keylabel.Keys(k.Down), ""))
		sub = strings.TrimSpace(fmt.Sprintf("%s scroll %s %d more %s %s return", arrows, th.G.Sep, len(lines)-scroll-visible, th.G.Sep, closers[0]))
	}
	return panel.Panel(th, title, badge, sub, w, h, window)
}
