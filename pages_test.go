package dashygotui_test

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// list is a panel of n rows, numbered from first.
func list(title string, first, n int) panelT {
	p := numbered(first, n)
	p.Title = title
	return p
}

// lines is a widget with n rows, whatever room it is given: "Machine 1", "Machine 2" and so on.
func lines(title string, n int) panelT {
	return panelT{Widget: widget{Title: title, MinHeight: n + 2, Render: func(*ctx, dashygotui.Size) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%s %d", title, i+1)
		}
		return out
	}}}
}

// onePage is a dashboard of one page with these panels.
func onePage(panels ...panelT) cfg {
	return cfg{Map: mapT{Pages: []pageT{{ID: "main", Title: "Main", Panels: panels}}}}
}

// server is a page with more than most terminals can show at once.
func server() cfg {
	return onePage(
		lines("Machine", 5), list("Actions", 1, 6), lines("Watching", 4), lines("Backups", 6), lines("Processor", 8),
		lines("Network", 4), list("Settings", 10, 7), lines("Temperature", 3), list("Danger Zone", 99, 1),
	)
}

var titles = regexp.MustCompile(`[╭┌]─┐ ([^┌]+) ┌`)

// panels are the titles of the panels on screen, row by row. The header is not one.
func panels(d *dashtest.Driver) string {
	var out []string
	for _, l := range d.Lines()[1:] {
		var row []string
		for _, m := range titles.FindAllStringSubmatch(l, -1) {
			row = append(row, m[1])
		}
		if len(row) > 0 {
			out = append(out, strings.Join(row, "+"))
		}
	}
	return strings.Join(out, " ")
}

// more is the row that says which panels are not on screen, or "". The room between the names
// and the keys is two cells of it.
func more(d *dashtest.Driver) string {
	if l := d.Lines()[len(d.Lines())-2]; strings.Contains(l, " more") {
		return strings.TrimRight(regexp.MustCompile(` {3,}`).ReplaceAllString(l, "  "), " ")
	}
	return ""
}

func TestWhereManyPanelsGo(t *testing.T) {
	t.Parallel()
	all := server()
	rows := server()
	rows.Map.Pages[0].Layout = dashygotui.LayoutRows
	for _, tt := range []struct {
		name       string
		cfg        cfg
		cols, rows int
		want, more string
	}{
		{"three beside each other", all, 150, 40, "Machine+Actions+Watching Backups+Processor+Network Settings+Temperature+Danger Zone", ""},
		{"two", all, 149, 60, "Machine+Actions Watching+Backups Processor+Network Settings+Temperature Danger Zone", ""},
		{"two, and it scrolls", all, 80, 24, "Machine+Actions Watching+Backups",
			" ▼ 5 more: Processor, Network, Settings, Temperature, Danger Zone  [PgUp/PgDn]"},
		{"one", all, 79, 24, "Machine Actions Watching",
			" ▼ 6 more: Backups, Processor, Network, Settings, Temperature, Dan… [PgUp/PgDn]"},
		{"LayoutRows is always one", rows, 200, 24, "Machine Actions Watching",
			" ▼ 6 more: Backups, Processor, Network, Settings, Temperature, Danger Zone  [PgUp/PgDn]"},
		{"the least terminal", all, 40, 10, "Machine", " ▼ 8 more: Actions, Watchin… [PgUp/PgDn]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dashtest.New(t, tt.cfg, tt.cols, tt.rows)
			if got := panels(d); got != tt.want {
				t.Errorf("on screen: %s\nwant %s\n%s", got, tt.want, d.Screen())
			}
			if got := more(d); got != tt.more {
				t.Errorf("the last row of the page is %q\nwant %q", got, tt.more)
			}
		})
	}
}

// The last row of a page that scrolls names the nearest panels first, on both sides, and only
// keys that work.
func TestTheRowThatNamesWhatIsNotOnScreen(t *testing.T) {
	t.Parallel()
	c := server()
	c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "n", Scope: dashygotui.ScopeEverywhere, Modal: func(*ctx) dashygotui.Modal[state] {
		return &modal.Notice[state]{Title: "Note", Lines: []string{"text"}}
	}}}
	tty := c
	tty.Glyphs = dashygotui.GlyphsTTY
	unbound := c
	unbound.Keys = dashygotui.KeyMap{PageUp: bind("ctrl+shift+f11"), PageDown: bind("ctrl+shift+f12")}
	for _, tt := range []struct {
		name string
		cfg  cfg
		cols int
		keys []string
		want string
	}{
		{"half of the row for each", c, 60, []string{"pgdown", "pgdown", "pgdown"}, " ▲ 4 more: Backups, Wa… │ ▼ 4 more: Network, Se… [PgUp/PgDn]"},
		{"the side that needs less leaves it to the other", c, 80, []string{"1", "0", "left", "pgdown"},
			" ▲ 2 more: Actions, Machine │ ▼ 3 more: Settings, Temperature, Dang… [PgUp/PgDn]"},
		{"room for few names", c, 40, []string{"1", "0"}, " ▲ 6 more │ ▼ 1 more: Dange… [PgUp/PgDn]"},
		{"only what is above", c, 60, []string{"9", "9"}, " ▲ 7 more: Settings, Network, Processor, Backup… [PgUp/PgDn]"},
		{"on a console", tty, 60, []string{"1", "0"}, " ^ 6 more: Network, Pro~ │ v 1 more: Danger Zone [PgUp/PgDn]"},
		{"under a pop-up", c, 60, []string{"9", "9", "n"}, " ▲ 7 more: Settings, Network, Processor, Backups, Watching,…"},
		{"keys that leave no room", unbound, 40, []string{"1", "0"}, " ▲ 6 more: Network… │ ▼ 1 more: Danger …"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dashtest.New(t, tt.cfg, tt.cols, 18)
			d.Press(tt.keys...)
			if got := more(d); got != tt.want {
				t.Errorf("the last row of the page is\n%q, want\n%q\n%s", got, tt.want, d.Screen())
			}
		})
	}
}

func TestThePagingKeys(t *testing.T) {
	t.Parallel()
	c := onePage(list("Long", 1, 40), lines("Machine", 9), list("Settings", 50, 4), lines("Network", 14), lines("Disk", 14), list("Danger Zone", 99, 1))
	d := dashtest.New(t, c, 60, 24) // 20 rows for panels
	step := func(key, wantPanels, wantRow string) {
		t.Helper()
		d.Press(key)
		if got := panels(d); got != wantPanels {
			t.Fatalf("%s shows %s, want %s\n%s", key, got, wantPanels, d.Screen())
		}
		if got := selected(d); got != wantRow {
			t.Fatalf("%s goes to [%s], want [%s]\n%s", key, got, wantRow, d.Screen())
		}
	}
	d.RequireContains("rows 1-18 of 40", "Row 18")
	step("pgdown", "Long", "18") // through the panel; a row of what was on screen stays
	d.RequireContains("rows 9-26 of 40")
	step("pgdown", "Long", "35")
	d.RequireContains("rows 23-40 of 40")    // every row has been on screen, so it goes
	step("pgdown", "Machine Settings", "50") // on to the next panels, and the focus with them
	step("down", "Machine Settings", "51")   // Down stays in the panel
	step("up", "Machine Settings", "50")
	step("up", "Machine Settings", "53")     // and goes round in it
	step("pgdown", "Network", "")            // nothing to do here, so no row is highlighted
	step("down", "Disk Danger Zone", "99")   // and with nothing to move in, Down goes on as well
	step("pgdown", "Disk Danger Zone", "99") // that was the end
	step("down", "Disk Danger Zone", "99")

	step("pgup", "Network", "")
	step("up", "Machine Settings", "53") // where the cursor was
	step("pgup", "Long", "35")
	step("pgup", "Long", "18")
	step("pgup", "Long", "1")
	step("pgup", "Long", "1")

	step("end", "Long", "40") // the ends of the panel
	step("home", "Long", "1")
	step("right", "Machine Settings", "53") // only panels one can do something in
	step("right", "Disk Danger Zone", "99")
	step("right", "Long", "1") // round
	step("left", "Disk Danger Zone", "99")

	step("pgup", "Network", "")
	step("home", "Long", "1") // without a row to go to, the ends of the page
	d.Press("5", "0", "pgdown")
	step("end", "Disk Danger Zone", "99")
	step("pgup", "Network", "")
	step("left", "Settings Network", "50") // from where nothing has the focus: to what is before
	step("pgdown", "Network", "")
	step("right", "Disk Danger Zone", "99") // and after
	step("pgup", "Network", "")
	if d.Press("enter"); strings.Contains(strings.ReplaceAll(d.Screen(), "[?] Help", ""), "?") || panels(d) != "Network" {
		t.Errorf("Enter with nothing highlighted did something:\n%s", d.Screen())
	}
}

// A panel that is cut short is shown whole before PgDn goes through its rows, and one beside
// the panel with the focus is not passed over.
func TestPageDownMissesNoRow(t *testing.T) {
	t.Parallel()
	d := dashtest.New(t, onePage(lines("Machine", 9), list("Long", 1, 16), lines("Disk", 9), lines("Clock", 9), lines("Sun", 9)), 60, 24)
	d.RequireContains("rows 1-7 of 16")
	d.Press("pgdown")
	if got := panels(d); got != "Long" || selected(d) != "1" {
		t.Errorf("PgDn goes to %s and row [%s], want all of Long and row [1]\n%s", got, selected(d), d.Screen())
	}
	d.Press("pgdown")
	if got := panels(d); got != "Disk Clock" {
		t.Errorf("then to %s, want Disk and Clock", got)
	}

	d = dashtest.New(t, onePage(list("Left", 1, 25), list("Right", 101, 25), lines("Machine", 9), lines("Disk", 9), lines("Network", 9)), 100, 16)
	for _, tt := range []struct{ key, want string }{ // "-" is on no row
		{"pgdown", "10 19 25 110 119 125 - - -"},
		{"pgup", "- 125 116 107 101 16 7 1 1"},
	} {
		var got []string
		for range strings.Fields(tt.want) {
			d.Press(tt.key)
			got = append(got, cmp.Or(selected(d), "-"))
		}
		if got := strings.Join(got, " "); got != tt.want {
			t.Errorf("%s goes to rows %s, want %s", tt.key, got, tt.want)
		}
	}
}

// A panel with a single row has nothing to move in either.
func TestDownFromASingleRowTurnsThePage(t *testing.T) {
	t.Parallel()
	d := dashtest.New(t, onePage(list("One", 1, 1), lines("Machine", 14), lines("Disk", 14), lines("Clock", 14), lines("Sun", 14), lines("Moon", 14)), 60, 24)
	var got []string
	for _, key := range []string{"down", "down", "up", "up"} {
		d.Press(key)
		got = append(got, panels(d)+selected(d))
	}
	if want := "Disk, Clock, Disk, One Machine1"; strings.Join(got, ", ") != want {
		t.Errorf("Down and Up go to %q, want %q", got, want)
	}
}

// On a page that is one screen the paging keys move in the panel, and stop at its ends.
func TestThePagingKeysOnOneScreen(t *testing.T) {
	t.Parallel()
	d := dashtest.New(t, onePage(list("Rows", 1, 6), list("More", 11, 6)), 100, 24)
	for _, tt := range []struct{ key, want string }{
		{"pgdown", "6"}, {"pgdown", "6"}, {"pgup", "1"}, {"pgup", "1"}, {"end", "6"}, {"home", "1"}, {"right", "11"}, {"pgdown", "16"},
	} {
		if d.Press(tt.key); selected(d) != tt.want {
			t.Errorf("%s goes to [%s], want [%s]", tt.key, selected(d), tt.want)
		}
	}
	// Panels in which there is nothing to do have no use for a key.
	d = dashtest.New(t, onePage(lines("Machine", 5), lines("Disk", 5)), 100, 24)
	before := d.Screen()
	d.Press("down", "up", "pgdown", "pgup", "home", "end", "left", "right", "enter")
	if d.Screen() != before {
		t.Errorf("a page of widgets has changed:\n%s", d.Screen())
	}
}

// Whatever way leads to a page, its Session comes first: what its widgets show may need it. And
// the row that was typed is not looked for where the Session has led the user instead.
func TestThePageBeginsWithItsSession(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"tab", "5", "6"} {
		var order []string
		away := false
		c := cfg{Map: mapT{Pages: []pageT{
			{ID: "one", Title: "One", Panels: []panelT{list("First", 1, 2), list("Also", 3, 2)}},
			{Title: "Two", Session: func(c *ctx) func() {
				if order = append(order, "session"); away {
					c.GotoPage("one")
				}
				return nil
			}, Panels: []panelT{
				{Widget: widget{Title: "Watch", Fields: func(*ctx) []panel.Field { order = append(order, "fields"); return nil }}},
				list("Second", 5, 2),
			}},
		}}}
		d := dashtest.New(t, c, 80, 24)
		if d.Press(key); len(order) < 2 || order[0] != "session" || order[1] != "fields" {
			t.Errorf("%s: the order is %v", key, order)
		}
		away = true
		d = dashtest.New(t, c, 80, 24)
		d.Press(key)
		d.RequireContains("❯ [1]")
	}
}

// A page opens at its start, not at the first panel that takes the focus. That has the focus
// as soon as it is on screen.
func TestAPageOpensAtItsStart(t *testing.T) {
	t.Parallel()
	d := dashtest.New(t, onePage(lines("Machine", 9), lines("Network", 9), list("Actions", 1, 5)), 60, 17)
	if got := panels(d); got != "Machine" || selected(d) != "" {
		t.Errorf("the page opens with %s and row [%s], want its start and no row", got, selected(d))
	}
	d.RequireContains("[←→] Panel") // which goes to Actions
	d.RequireAbsent("Move", "Open")
	d.Resize(60, 18)
	if selected(d) != "1" {
		t.Errorf("Actions is on screen, and row [%s] is highlighted, want [1]", selected(d))
	}
	d.RequireContains("Move", "Open")
	d.RequireAbsent("Panel")
}

// A page that needs more room once there is something to show stays where it is. What moves is
// the focus, until the user has used it.
func TestAPageStaysAtItsStartWhenItsWidgetsGrow(t *testing.T) {
	t.Parallel()
	c := onePage(panelT{Widget: widget{Title: "Users", Fields: func(c *ctx) []panel.Field {
		return make([]panel.Field, c.State().Count)
	}}}, list("Actions", 1, 5), list("Tools", 11, 5), list("Settings", 21, 5))
	n := 0
	c.Poll = func(context.Context) (state, error) { return state{Count: n}, nil }
	for _, tt := range []struct {
		name, key, want, row string
	}{
		{"opened", "", "Users", ""},
		{"used", "down", "Actions Tools", "2"},
	} {
		n = 1
		d := dashtest.New(t, c, 60, 22)
		if got := panels(d); got != "Users Actions Tools Settings" || selected(d) != "1" {
			t.Fatalf("%s: row [%s] of %s, want [1] of all", tt.name, selected(d), got)
		}
		if tt.key != "" {
			d.Press(tt.key)
		}
		n = 30
		d.Advance(time.Second)
		if got := panels(d); got != tt.want || selected(d) != tt.row {
			t.Errorf("%s: row [%s] of %s, want [%s] of %s\n%s", tt.name, selected(d), got, tt.row, tt.want, d.Screen())
		}
	}
}

// Whatever takes the user to a row shows it, on this page, on another and in a window.
func TestAJumpBringsTheRowOnScreen(t *testing.T) {
	t.Parallel()
	window := pageT{ID: "window", Title: "Window", Row: option{Label: "Window"}, Panels: []panelT{
		lines("Top", 9), lines("Middle", 9), lines("Lower", 9), list("Bottom", 1, 30)}}
	c := cfg{Map: mapT{
		Pages: []pageT{
			{ID: "first", Title: "First", Panels: []panelT{
				lines("Machine", 9), list("Actions", 101, 60), lines("Disk", 9), {Title: "Windows", Number: 200, Items: []addonT{window}},
			}},
			{ID: "second", Title: "Second", Panels: []panelT{lines("Clock", 9), lines("Sun", 9), lines("Moon", 9), list("Settings", 300, 9)}},
		},
		Shortcuts: []dashygotui.Shortcut[state]{
			{Key: "g", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { c.GotoPage("first") }},
			{Key: "r", Run: func(c *ctx) tea.Cmd { return c.RunRow("second") }},
			{Key: "w", Run: func(c *ctx) tea.Cmd { return c.RunRow("window") }},
		},
	}}
	for _, tt := range []struct {
		name   string
		keys   []string
		row    string
		panels string
	}{
		{"a number on this page", []string{"1", "4", "5"}, "145", "Actions"},
		{"one further down", []string{"2"}, "200", "Disk Windows"},
		{"and back up", []string{"2", "1", "0", "2"}, "102", "Actions"},
		{"one on another page", []string{"3", "0", "3"}, "303", "Settings"},
		{"GotoPage", []string{"1", "4", "5", "tab", "3", "0", "3", "g"}, "145", "Actions"},
		{"RunRow of a tab", []string{"3", "0", "3", "g", "r"}, "303", "Settings"},
		{"back from a tab", []string{"2", "tab", "shift+tab"}, "200", "Disk Windows"},
		{"a window, which opens at its start", []string{"2", "enter"}, "", "Top"},
		{"RunRow of a window", []string{"w"}, "", "Top"},
		{"a number in it", []string{"w", "2", "9"}, "29", "Bottom"},
		{"back from it", []string{"2", "enter", "2", "9", "esc"}, "200", "Disk Windows"},
		{"GotoPage from it", []string{"1", "4", "5", "w", "2", "9", "g"}, "145", "Actions"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dashtest.New(t, c, 60, 18)
			d.Press(tt.keys...)
			if got := panels(d); selected(d) != tt.row || got != tt.panels {
				t.Errorf("row [%s] of %s, want [%s] of %s\n%s", selected(d), got, tt.row, tt.panels, d.Screen())
			}
		})
	}
}

// A panel that is cut short at the end of the screen is shown whole when the user goes to it, and
// not before.
func TestGoingToAPanelShowsAllOfIt(t *testing.T) {
	t.Parallel()
	c := onePage(list("Short", 1, 9), list("Long", 11, 16), lines("Disk", 9), lines("Clock", 9), lines("Sun", 9))
	for _, keys := range [][]string{{"right"}, {"1", "1"}, {"left"}} {
		d := dashtest.New(t, c, 60, 24)
		d.Press("down", "up")
		d.RequireContains("Short", "rows 1-7 of 16")
		d.Press(keys...)
		if got := panels(d); got != "Long" || selected(d) != "11" {
			t.Errorf("%v goes to row [%s] of %s, want [11] of Long\n%s", keys, selected(d), got, d.Screen())
		}
		d.RequireAbsent("rows ")
		d.Press("left")
		d.RequireContains("Short", "rows 1-7 of 16")
	}
}

// A row that another runs in its place does not take the cursor away from the user.
func TestRunRowInPlaceLeavesTheUserWhereTheyAre(t *testing.T) {
	t.Parallel()
	ran := 0
	c := onePage(list("Actions", 1, 5), lines("Machine", 9), lines("Disk", 9),
		panelT{Title: "Tools", Number: 9, Items: []addonT{option{ID: "tool", Label: "Tool", Do: func(*ctx) { ran++ }}}})
	c.Map.Shortcuts = []dashygotui.Shortcut[state]{{Key: "r", Run: func(c *ctx) tea.Cmd { return c.RunRow("tool") }}}
	d := dashtest.New(t, c, 60, 20)
	d.Press("3", "r")
	if ran != 1 || selected(d) != "3" {
		t.Errorf("it ran %d times, and the cursor is on [%s]", ran, selected(d))
	}
}

// A terminal that changes its size keeps the focus on screen, and the place on the page when
// it is as it was.
func TestResizingAPageThatIsScrolled(t *testing.T) {
	t.Parallel()
	d := dashtest.New(t, server(), 80, 18)
	d.Press("1", "2", "esc")
	want := d.Screen()
	for _, size := range [][2]int{{40, 10}, {200, 60}, {80, 10}, {60, 18}, {39, 9}, {0, 0}, {150, 12}} {
		d.Resize(size[0], size[1])
		if size[0] >= 40 && selected(d) != "12" {
			t.Errorf("at %v the cursor is on [%s], want [12]\n%s", size, selected(d), d.Screen())
		}
		d.Resize(80, 18)
		if got := d.Screen(); got != want {
			t.Errorf("after %v the page is another:\n%s\nwant\n%s", size, got, want)
		}
	}
	d.Resize(200, 60) // one screen, on which the user goes elsewhere
	d.Press("left")
	d.Resize(80, 18)
	if got := panels(d); selected(d) != "1" || !strings.HasPrefix(got, "Machine+Actions") {
		t.Errorf("row [%s] of %s, want [1] of Actions", selected(d), got)
	}
}

func TestTheFallbackOfAPageThatScrolls(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(*pageT){
		"below": func(p *pageT) { p.FallbackBelow = dashygotui.Size{Rows: 12} },
		"when":  func(p *pageT) { p.FallbackWhen = func(s dashygotui.Size) bool { return s.Rows < 12 } },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := server()
			p := &c.Map.Pages[0]
			set(p)
			p.Fallback = func(*ctx, dashygotui.Size) []string { return strings.Split("a b c d e f g h", " ") }
			d := dashtest.New(t, c, 80, 18)
			d.Press("1", "2", "esc")
			was := d.Screen()
			d.Resize(80, 14)
			d.RequireContains("│ a ", "│ h ")
			d.RequireAbsent("more", "Machine", "Move", "Panel", " of ")
			d.Press("pgdown", "down", "end", "right", "enter")
			d.Resize(80, 10)
			d.RequireContains("rows 1-5 of 8")
			d.Resize(80, 18)
			if d.Screen() != was {
				t.Errorf("the page is another after its Fallback:\n%s\nwant\n%s", d.Screen(), was)
			}
		})
	}
}

// Rows that do not fit in a panel are not left out without a word, of a list or of a widget.
func TestAPanelSaysThatItHasMore(t *testing.T) {
	t.Parallel()
	padded := panelT{Widget: widget{Title: "Padded", Render: func(*ctx, dashygotui.Size) []string { return append([]string{"one", "two"}, make([]string, 20)...) }}}
	d := dashtest.New(t, onePage(list("Rows", 1, 30), lines("Machine", 30), padded, lines("Short", 3)), 100, 24)
	out := d.Screen()
	for _, want := range []string{"rows 1-8 of 30", "Short"} {
		if !strings.Contains(out, want) {
			t.Errorf("nothing says %q:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "rows 1-8 of 30"); n != 2 {
		t.Errorf("%d panels say that they have more, want the list and the widget:\n%s", n, out)
	}
	d.Press("end")
	d.RequireContains("rows 23-30 of 30", "rows 1-8 of 30") // the widget is not scrolled
}

// The gap around the rows of a panel gives way before rows do.
func TestTheGapAroundRowsGivesWay(t *testing.T) {
	t.Parallel()
	c := onePage(list("One", 1, 3), list("Two", 11, 3), list("Three", 21, 3), list("Four", 31, 3))
	c.Spacing = &dashygotui.Spacing{SectionOption: 6}
	d := dashtest.New(t, c, 100, 13)
	if got := panels(d); got != "One+Two Three+Four" {
		t.Errorf("on screen: %s\n%s", got, d.Screen())
	}
	d.RequireContains("Row 1", "Row 3", "Row 11", "Row 13", "Row 21", "Row 23", "Row 31", "Row 33")
}

var (
	rowNumber = regexp.MustCompile(`\[(\d+)\]\s+R`)
	firstLine = regexp.MustCompile(`(P\d\d) 1 `)
)

// Whatever is on a page, however large the terminal: the frame is whole, the cursor is visible,
// and PgDn alone shows every panel and every row, as PgUp does on the way back. After each key
// the page is resized and back, which changes nothing.
func TestEveryRowOfEveryPageCanBeSeen(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(3, 14))
	for n := range 25 {
		var ps []panelT
		rows, widgets := map[string]bool{}, map[string]bool{}
		next := 1
		for i := range 1 + r.IntN(12) {
			title := fmt.Sprintf("P%02d", i)
			if r.IntN(5) < 2 {
				ps = append(ps, lines(title, 1+r.IntN(25)))
				widgets[title] = true
				continue
			}
			count := r.IntN(9)
			if r.IntN(6) == 0 {
				count = r.IntN(301)
			}
			ps = append(ps, list(title, next, count))
			for range count {
				rows[strconv.Itoa(next)] = true
				next++
			}
		}
		sp := dashygotui.Spacing{TerminalPage: r.IntN(7) * r.IntN(2), PageSection: r.IntN(7) * r.IntN(2), Section: r.IntN(11), SectionOption: r.IntN(7) * r.IntN(2)}
		c := onePage(ps...)
		c.Spacing = &sp
		c.Map.Pages[0].Layout = []dashygotui.Layout{dashygotui.LayoutAuto, dashygotui.LayoutAuto, dashygotui.LayoutRows, dashygotui.LayoutColumns}[r.IntN(4)]
		if r.IntN(2) == 0 { // the same page as a window
			w := c.Map.Pages[0]
			w.ID, w.Row = "window", option{Label: "Window"}
			c = onePage(panelT{Title: "Windows", Items: []addonT{w}})
			c.Spacing, c.StartView = &sp, []string{"window"}
		}
		if r.IntN(3) == 0 {
			c.Glyphs = dashygotui.GlyphsTTY
		}
		cols, high := 40+r.IntN(161), 10+r.IntN(51)
		if r.IntN(3) == 0 {
			cols, high = 40, 10
		}
		what := fmt.Sprintf("case %d: %d panels, %d rows, %dx%d, %+v", n, len(ps), len(rows), cols, high, sp)
		d := dashtest.New(t, c, cols, high)

		sawRows, sawWidgets := map[string]bool{}, map[string]bool{}
		look := func(key string) string {
			ls := d.Lines()
			if len(ls) != high {
				t.Fatalf("%s: %d rows after %s", what, len(ls), key)
			}
			for _, l := range ls {
				if text.Width(l) != cols {
					t.Fatalf("%s: a row is %d wide after %s: %q", what, text.Width(l), key, l)
				}
			}
			s := strings.Join(ls, "\n")
			for _, m := range rowNumber.FindAllStringSubmatch(s, -1) {
				sawRows[m[1]] = true
			}
			for _, m := range firstLine.FindAllStringSubmatch(s, -1) {
				sawWidgets[m[1]] = true
			}
			if marked := strings.Count(s, "❯") + strings.Count(s, "> ["); marked > 1 || strings.Contains(s, "Move") && marked != 1 {
				t.Fatalf("%s: %d rows are highlighted after %s\n%s", what, marked, key, s)
			}
			return s
		}
		for _, key := range []string{"pgdown", "pgup"} {
			clear(sawRows)
			clear(sawWidgets)
			for steps, last := 0, look("the start"); ; steps++ {
				if steps > len(ps)+len(rows) {
					t.Fatalf("%s: %s never ends\n%s", what, key, last)
				}
				d.Press(key)
				now := look(key)
				if now == last {
					break
				}
				last = now
				if steps%9 == 0 {
					d.Resize(200-cols/2, 70-high)
					d.Resize(cols, high)
					if look("a resize") != now {
						t.Fatalf("%s: the page is another after a resize\n%s\nwas\n%s", what, d.Screen(), now)
					}
				}
			}
			if !maps.Equal(sawRows, rows) {
				t.Fatalf("%s: %s shows %d rows of %d\n%s", what, key, len(sawRows), len(rows), d.Screen())
			}
			if !maps.Equal(sawWidgets, widgets) {
				t.Fatalf("%s: %s shows the widgets %v of %v", what, key, sawWidgets, widgets)
			}
		}
	}
}
