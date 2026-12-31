package dashygotui_test

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
)

func bind(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }

// wasd rebinds every key the footer and the tab bar name.
func wasd() dashygotui.KeyMap {
	return dashygotui.KeyMap{
		Up: bind("w", "up"), Down: bind("s", "down"), Left: bind("a"), Right: bind("d"),
		End: bind("ctrl+e"), Select: bind("ctrl+o"), NextPage: bind("ctrl+n"), PrevPage: bind("ctrl+p"),
		Back: bind("ctrl+x", "backspace", "f9"), Quit: bind("ctrl+w", "x"),
		Slower: bind("["), Faster: bind("]", "+"),
	}
}

// keyLabelDriver is a dashboard with a menu page, a tailing view behind the
// "v" shortcut and a subpage with two menus behind "u".
func keyLabelDriver(t *testing.T, keys dashygotui.KeyMap, mode dashygotui.GlyphMode) *dashtest.Driver {
	t.Helper()
	f := newFixture(t)
	f.cfg.Keys, f.cfg.Glyphs = keys, mode
	f.reg.View(dashygotui.View[state]{ID: "log", Title: "Log", Scroll: true, Tail: true,
		Body: func(*ctx, dashygotui.Size) []string { return strings.Split(strings.Repeat("line\n", 99), "\n") }})
	f.reg.Add(dashygotui.Page[state]{ID: "tools", Title: "Tools", Panels: []panelT{
		{Title: "One", Items: []dashygotui.Addon[state]{validOption("a")}},
		{Title: "Two", Items: []dashygotui.Addon[state]{validOption("b")}},
	}})
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "v", Do: func(c *ctx) { _ = c.OpenView("log") }})
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "u", Do: func(c *ctx) { _ = c.OpenView("tools") }})
	return f.driver(160, 40)
}

func TestFooterShowsTheBoundKeys(t *testing.T) {
	disabled := bind("f1")
	disabled.SetEnabled(false)
	tests := []struct {
		name string
		keys dashygotui.KeyMap
		mode dashygotui.GlyphMode
		page string // the footer of a page with two menus
		tabs string // the hint at the end of the tab bar
		view string // the footer of a tailing view, scrolled back
		sub  string // the footer of a subpage with two menus
	}{
		{"default", dashygotui.KeyMap{}, dashygotui.GlyphsUnicode,
			"│ [↑↓] Move [↵] Open [←→] Panel [+/-] Rate [/] Find [?] Help [q] Quit", "[Tab] Next Page",
			"│ [↑↓] Scroll [End] Live [/] Find [?] Help [Esc/b/q] Back", "│ [↑↓] Move [↵] Open [←→] Panel [/] Find [?] Help [Esc/b/q] Back"},
		{"default on a TTY", dashygotui.KeyMap{}, dashygotui.GlyphsTTY,
			"│ [Up/Dn] Move [Enter] Open [</>] Panel [+/-] Rate [/] Find [?] Help [q] Quit", "[Tab] Next Page",
			"│ [Up/Dn] Scroll [End] Live [/] Find [?] Help [Esc/b/q] Back", "│ [Up/Dn] Move [Enter] Open [</>] Panel [/] Find [?] Help [Esc/b/q] Back"},
		{"rebound", wasd(), dashygotui.GlyphsUnicode,
			"│ [w/s] Move [Ctrl+O] Open [a/d] Panel []/[] Rate [/] Find [?] Help [Ctrl+W] Quit", "[Ctrl+N] Next Page",
			"│ [w/s] Scroll [Ctrl+E] Live [/] Find [?] Help [Ctrl+X/Backspace/Ctrl+W] Back", "│ [w/s] Move [Ctrl+O] Open [a/d] Panel [/] Find [?] Help [Ctrl+X/Backspace/Ctrl+W] Back"},
		{"one of a pair", dashygotui.KeyMap{Down: bind("s"), Left: bind("shift+tab"), PrevPage: bind("f2"), Back: bind("left", "q")}, dashygotui.GlyphsTTY,
			"│ [Up/s] Move [Enter] Open [Shift+Tab/Right] Panel [+/-] Rate [/] Find [?] Help [q] Quit", "[Tab] Next Page",
			"│ [Up/s] Scroll [End] Live [/] Find [?] Help [Left/q] Back", "[Left/q] Back"},
		{"a disabled key is not offered", dashygotui.KeyMap{Up: disabled, Down: disabled, NextPage: disabled, Slower: disabled}, dashygotui.GlyphsUnicode,
			"│ [↵] Open [←→] Panel [+] Rate [/] Find [?] Help [q] Quit", "",
			"│ [End] Live [/] Find [?] Help [Esc/b/q] Back", "│ [↵] Open [←→] Panel [/] Find [?] Help [Esc/b/q] Back"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := keyLabelDriver(t, tt.keys, tt.mode)
			footer := func() string { l := d.Lines(); return strings.TrimRight(l[len(l)-1], " ") }
			d.Press("1") // the first row is on the Setup page, which has two menus
			if got := footer(); !strings.Contains(got, tt.page) {
				t.Errorf("page footer:\n got %s\nwant %s", got, tt.page)
			}
			if got := strings.TrimRight(d.Lines()[1], " "); !strings.HasSuffix(got, tt.tabs) || (tt.tabs == "" && strings.Contains(got, "Next Page")) {
				t.Errorf("tab bar %q, want it to end in %q", got, tt.tabs)
			}
			d.Press("v", "pgup")
			if got := footer(); !strings.Contains(got, tt.view) {
				t.Errorf("view footer:\n got %s\nwant %s", got, tt.view)
			}
			d = keyLabelDriver(t, tt.keys, tt.mode)
			d.Press("u")
			if got := footer(); !strings.Contains(got, tt.sub) {
				t.Errorf("subpage footer:\n got %s\nwant %s", got, tt.sub)
			}
		})
	}
}

// A pop-up takes every key but those that work everywhere, and names its own. So these are
// all that is left in the footer, and the tab bar offers nothing.
func TestTheFooterOverAPopupNamesOnlyWhatWorks(t *testing.T) {
	t.Parallel()
	question := func(*ctx) dashygotui.Modal[state] { return &stubModal{} }
	everywhere := func(key, label string) dashygotui.Shortcut[state] {
		return dashygotui.Shortcut[state]{Key: key, Label: label, Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { c.Flash("Did it.") }}
	}
	asks := dashygotui.Shortcut[state]{Key: "ctrl+q", Display: "Ctrl+Q", Label: "Stop & Exit", Scope: dashygotui.ScopeEverywhere, Modal: question}
	disabled := bind("f1")
	disabled.SetEnabled(false)
	tests := []struct {
		name      string
		keys      dashygotui.KeyMap
		shortcuts []dashygotui.Shortcut[state]
		open      []string // how to get to the pop-up
		want      string   // the hints in the footer
	}{
		{"the key that quits from anywhere", dashygotui.KeyMap{}, nil, []string{"1", "enter"}, "[Ctrl+Q] Quit"},
		{"as it is bound", dashygotui.KeyMap{Force: bind("ctrl+x", "ctrl+c")}, nil, []string{"1", "enter"}, "[Ctrl+X] Quit"},
		{"or not at all", dashygotui.KeyMap{Force: disabled}, nil, []string{"1", "enter"}, ""},
		{"a shortcut that works everywhere", dashygotui.KeyMap{}, []dashygotui.Shortcut[state]{everywhere("f5", "Again")}, []string{"1", "enter"}, "[f5] Again [Ctrl+Q] Quit"},
		{"none without a label", dashygotui.KeyMap{}, []dashygotui.Shortcut[state]{everywhere("f5", "")}, []string{"1", "enter"}, "[Ctrl+Q] Quit"},
		{"a shortcut in place of that key", dashygotui.KeyMap{}, []dashygotui.Shortcut[state]{asks}, []string{"1", "enter"}, "[Ctrl+Q] Stop & Exit"},
		{"not the one that has opened it", dashygotui.KeyMap{}, []dashygotui.Shortcut[state]{asks, everywhere("f5", "Again")}, []string{"ctrl+q"}, "[f5] Again"},
		{"in a window", dashygotui.KeyMap{}, []dashygotui.Shortcut[state]{everywhere("f5", "Again")}, []string{"2", "enter", "enter"}, "[f5] Again [Ctrl+Q] Quit"},
		{"in a view", dashygotui.KeyMap{}, []dashygotui.Shortcut[state]{everywhere("f5", "Again")}, []string{"3", "enter", "o"}, "[f5] Again [Ctrl+Q] Quit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ask := option{Label: "Ask", Modal: question}
			text := viewT{Title: "Text", Scroll: true, Body: func(*ctx, dashygotui.Size) []string { return make([]string, 99) },
				Hints: func(*ctx) []dashygotui.Hint { return []dashygotui.Hint{{Key: "o", Label: "Ask"}} },
				Keys: func(c *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
					if msg.String() == "o" {
						c.OpenModal(&stubModal{})
					}
					return nil, msg.String() == "o"
				}}
			window := pageT{Title: "Window", Panels: []panelT{{Title: "Rows", Items: []addonT{ask}}}}
			d := dashtest.New(t, cfg{Keys: tt.keys, Map: mapT{
				Pages: []pageT{
					{Title: "One", Panels: []panelT{{Title: "Rows", Items: []addonT{dashygotui.Hotkey[state]{Key: "a", Hint: "Ask", Item: ask}, window, text}}}},
					{Title: "Two"},
				},
				Shortcuts: append(tt.shortcuts, dashygotui.Shortcut[state]{Key: "p", Label: "On a page", Do: func(*ctx) {}}),
			}}, 120, 20)
			footer := func() string {
				_, hints, _ := strings.Cut(d.Lines()[19], "│")
				return strings.TrimSpace(hints)
			}
			before, tabs := footer(), d.Lines()[1]
			d.Press(tt.open...)
			d.RequireContains("Really do it?")
			if got := footer(); got != tt.want {
				t.Errorf("the footer names %q over a pop-up, want %q", got, tt.want)
			}
			d.RequireAbsent("Next Page")
			d.Press("esc", "esc", "esc")
			if footer() != before || d.Lines()[1] != tabs {
				t.Errorf("afterwards the footer names %q and the tab bar is %q, want %q and %q", footer(), d.Lines()[1], before, tabs)
			}
		})
	}
}

func TestContextKeysAreTheActiveBindings(t *testing.T) {
	f := newFixture(t)
	f.cfg.Keys = dashygotui.KeyMap{Back: bind("ctrl+x")}
	var got dashygotui.KeyMap
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "z", Do: func(c *ctx) { got = c.Keys() }})
	f.driver(120, 40).Press("z")
	if s := fmt.Sprint(got.Back.Keys(), got.Quit.Keys()); s != "[ctrl+x] [q]" {
		t.Errorf("Keys() gives back and quit as %s, want the override and the default", s)
	}
}

func TestTabsAreNotNumbered(t *testing.T) {
	tests := []struct {
		name string
		cols int
		mode dashygotui.GlyphMode
		want string // the tab bar with the second page active
	}{
		{"full titles", 120, dashygotui.GlyphsUnicode, " Monitor Everything │ [● First-Time Setup (new)] │ Theme"},
		{"short titles", 90, dashygotui.GlyphsUnicode, " Monitor │ [● Setup (new)] │ Theme"},
		{"tiny titles", 60, dashygotui.GlyphsUnicode, " Mon │ [● Set (new)] │ Theme"},
		{"TTY", 120, dashygotui.GlyphsTTY, " Monitor Everything │ [* First-Time Setup (new)] │ Theme"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.cfg.Glyphs = tt.mode
			pg := f.cfg.Map.Pages
			pg[0].Title, pg[0].ShortTitle, pg[0].TinyTitle = "Monitor Everything", "Monitor", "Mon"
			pg[1].Title, pg[1].ShortTitle, pg[1].TinyTitle = "First-Time Setup", "Setup", "Set"
			pg[1].Badge = func(*ctx) string { return "(new)" }
			d := f.driver(tt.cols, 30)
			d.Press("tab")
			line := d.Lines()[1]
			got := strings.TrimRight(strings.Split(line, "[Tab]")[0], " ")
			if got != tt.want {
				t.Errorf("tab bar %q, want %q", got, tt.want)
			}
		})
	}
}

// The notice is all there is on a terminal too small for the dashboard, so it
// must name a key that works.
// With one page there is no next one, so nothing says how to get there.
func TestOnePageHasNoNext(t *testing.T) {
	t.Parallel()
	one := pageT{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{option{Label: "One", Run: noop}}}}}
	two := pageT{Title: "More", Panels: []panelT{{Title: "Rows", Items: []addonT{option{Label: "Two", Run: noop}}}}}
	dashtest.New(t, cfg{Map: mapT{Pages: []pageT{one}}}, 120, 30).RequireAbsent("[Tab]", "Next Page")
	dashtest.New(t, cfg{Map: mapT{Pages: []pageT{one, two}}}, 120, 30).RequireContains("[Tab] Next Page")
}

func TestTooSmallNoticeNamesTheQuitKey(t *testing.T) {
	off := bind("q")
	off.SetEnabled(false)
	for name, tt := range map[string]struct {
		keys dashygotui.KeyMap
		want string
	}{
		"default":       {dashygotui.KeyMap{}, "q quits"},
		"rebound":       {dashygotui.KeyMap{Quit: bind("ctrl+x")}, "Ctrl+X quits"},
		"quit disabled": {dashygotui.KeyMap{Quit: off, Force: bind("f10")}, "F10 quits"},
	} {
		t.Run(name, func(t *testing.T) {
			d := keyLabelDriver(t, tt.keys, dashygotui.GlyphsUnicode)
			d.Resize(30, 8)
			d.RequireContains(tt.want)
		})
	}
}

// Esc is the way out of every pop-up, so it closes one that scrolls even when it
// is bound to a scroll key.
func TestEscClosesAScrollingPopUpWhateverItIsBoundTo(t *testing.T) {
	for name, keys := range map[string]dashygotui.KeyMap{
		"up":        {Up: bind("esc", "up")},
		"down":      {Down: bind("esc", "down")},
		"page up":   {PageUp: bind("esc")},
		"page down": {PageDown: bind("esc")},
		"home":      {Home: bind("esc")},
		"end":       {End: bind("esc")},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.cfg.Keys = keys
			f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "v", Do: func(c *ctx) {
				c.OpenModal(&modal.Notice[state]{Title: "Report", Lines: strings.Split(strings.Repeat("line\n", 99), "\n")})
			}})
			d := f.driver(100, 30)
			d.Press("v")
			d.RequireContains("Report")
			d.Press("esc")
			if strings.Contains(d.Screen(), "Report") {
				t.Errorf("Esc left the pop-up open:\n%s", d.Screen())
			}
		})
	}
}
