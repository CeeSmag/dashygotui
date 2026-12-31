package dashygotui

import (
	"slices"

	"charm.land/bubbles/v2/key"
)

// KeyMap lists the keys the dashboard itself reacts to. Zero-value bindings are
// replaced by their defaults, so a partial KeyMap only overrides what it sets.
//
// The tab bar, the footer and the pop-ups of the modal package name the bound
// keys: the first of a binding, or the first two of Back; help text is not used.
// Those pop-ups obey the bindings as well, but keep a few keys whatever is
// bound: Esc closes, Enter accepts where there is something to accept, and digits,
// y, n and typed text mean what the pop-up says.
type KeyMap struct {
	Up       key.Binding // move the cursor up
	Down     key.Binding // move the cursor down
	Left     key.Binding // previous panel
	Right    key.Binding // next panel
	PageUp   key.Binding // move up by what is on screen: in the panel, then to those before
	PageDown key.Binding // move down by what is on screen: in the panel, then to the next ones
	Home     key.Binding // first row
	End      key.Binding // last row
	Select   key.Binding // open the highlighted option
	NextPage key.Binding // next dashboard page
	PrevPage key.Binding // previous dashboard page
	Back     key.Binding // close a pop-up, leave a view
	Quit     key.Binding // quit from a page; in a view or subpage it backs out instead
	Force    key.Binding // quit from anywhere, including over a pop-up
	Slower   key.Binding // lower the refresh rate
	Faster   key.Binding // raise the refresh rate

	// The three keys that help the user find their way: "?" (or F1), "/" and "!". Unlike the
	// others they give way: a shortcut, a hotkey, a view or a pop-up of the application with
	// the same key keeps it, and so does a text field. The footer then does not offer the
	// library's.
	Help     key.Binding // say where the user is, what the highlighted row is for, and what can be pressed here
	Find     key.Binding // find a row, a window or a page by its name, and go there; in a View with a Table and in a modal.Choice, find in the list
	Messages key.Binding // show again what the footer has said
}

// DefaultKeyMap returns the default key bindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:       key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:     key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Left:     key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "previous panel")),
		Right:    key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "next panel")),
		PageUp:   key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up")),
		PageDown: key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "page down")),
		Home:     key.NewBinding(key.WithKeys("home"), key.WithHelp("home", "first")),
		End:      key.NewBinding(key.WithKeys("end"), key.WithHelp("end", "last")),
		Select:   key.NewBinding(key.WithKeys("enter", "space"), key.WithHelp("↵", "open")),
		NextPage: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next page")),
		PrevPage: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous page")),
		Back:     key.NewBinding(key.WithKeys("esc", "b"), key.WithHelp("esc", "back")),
		Quit:     key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
		Force:    key.NewBinding(key.WithKeys("ctrl+q", "ctrl+c"), key.WithHelp("ctrl+q", "quit")),
		Slower:   key.NewBinding(key.WithKeys("-", "_"), key.WithHelp("-", "slower")),
		Faster:   key.NewBinding(key.WithKeys("+", "="), key.WithHelp("+", "faster")),
		Help:     key.NewBinding(key.WithKeys("?", "f1"), key.WithHelp("?", "help")),
		Find:     key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "find")),
		Messages: key.NewBinding(key.WithKeys("!"), key.WithHelp("!", "messages")),
	}
}

// withDefaults fills every unset binding from [DefaultKeyMap].
func (k KeyMap) withDefaults() KeyMap {
	d := DefaultKeyMap()
	fill := func(dst *key.Binding, def key.Binding) {
		if len(dst.Keys()) == 0 {
			*dst = def
		}
	}
	fill(&k.Up, d.Up)
	fill(&k.Down, d.Down)
	fill(&k.Left, d.Left)
	fill(&k.Right, d.Right)
	fill(&k.PageUp, d.PageUp)
	fill(&k.PageDown, d.PageDown)
	fill(&k.Home, d.Home)
	fill(&k.End, d.End)
	fill(&k.Select, d.Select)
	fill(&k.NextPage, d.NextPage)
	fill(&k.PrevPage, d.PrevPage)
	fill(&k.Back, d.Back)
	fill(&k.Quit, d.Quit)
	fill(&k.Force, d.Force)
	fill(&k.Slower, d.Slower)
	fill(&k.Faster, d.Faster)
	fill(&k.Help, d.Help)
	fill(&k.Find, d.Find)
	fill(&k.Messages, d.Messages)
	return k
}

// reserved says what the key called name does in every dashboard, if it is bound to a navigation or
// control action or is a digit, and so may not be claimed by a shortcut or hotkey, or is "". The
// force-quit keys count only when includeForce is set: a [ScopeEverywhere] shortcut may
// take them over. Help, Find and Messages are not among them: they give way.
func (k KeyMap) reserved(name string, includeForce bool) (does string) {
	if len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
		return "goes to a row, as every digit does"
	}
	for _, own := range []struct {
		key.Binding
		does string
	}{
		{k.Up, "moves up"}, {k.Down, "moves down"}, {k.Left, "goes to the panel before"}, {k.Right, "goes to the next panel"},
		{k.PageUp, "moves a page up"}, {k.PageDown, "moves a page down"}, {k.Home, "goes to the start"}, {k.End, "goes to the end"},
		{k.Select, "opens the row"}, {k.NextPage, "turns to the next page"}, {k.PrevPage, "turns to the page before"},
		{k.Back, "leads back"}, {k.Quit, "quits"}, {k.Slower, "refreshes less often"}, {k.Faster, "refreshes more often"},
		{k.Force, "quits from anywhere"},
	} {
		if slices.Contains(own.Keys(), name) && (includeForce || own.does != "quits from anywhere") {
			return own.does
		}
	}
	return ""
}
