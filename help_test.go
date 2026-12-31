package dashygotui_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
)

type (
	helpAddon = dashygotui.Addon[state]
	hint      = dashygotui.Hint
)

// atHome is a dashboard as a beginner may meet it: a page with two panels of rows, one that can
// only be read, a window, a view with keys of its own and one that scrolls.
func atHome(ran *[]string) cfg {
	do := func(name string) func(*ctx) {
		return func(*ctx) {
			if ran != nil {
				*ran = append(*ran, name)
			}
		}
	}
	network := pageT{ID: "network", Row: option{Label: "Local Network Access",
		Help: "Lets phones and computers in your home open your cloud. Nobody from outside gets in with this.",
		Status: func(state) dashygotui.Status {
			return dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Port 8080 open"}
		}},
		Panels: []panelT{{Title: "Who", Items: []helpAddon{
			option{Label: "Who Can Connect", Do: do("who")},
			dashygotui.Hotkey[state]{Key: "w", Item: option{Label: "Firewall", Do: do("firewall")}},
		}}}}
	report := dashygotui.View[state]{ID: "report", Title: "Doctor's Report", Scroll: true,
		Row: option{Help: "Everything the doctor has found."},
		Hints: func(*ctx) []hint {
			return []hint{{Key: "f", Label: "Only faults"}, {Key: "e", Label: "Send it away", Prio: -1}}
		},
		Keys: func(_ *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
			return nil, slices.Contains([]string{"f", "e"}, msg.String())
		},
		Body: func(*ctx, dashygotui.Size) []string { return strings.Split(strings.Repeat("a line\n", 80), "\n") }}
	return cfg{Title: "Photo Box", Map: dashygotui.Map[state]{
		Pages: []pageT{
			{Title: "First-Time Setup", Help: "Do steps 1 to 5 and your own cloud works at home.", Panels: []panelT{
				{Title: "Steps", Items: []helpAddon{
					dashygotui.Hotkey[state]{Key: "s", Hint: "Start", Tone: dashygotui.ToneGood, Item: option{Label: "Start the Server", Do: do("start")}},
					network,
					option{Label: "Password", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Notice[state]{Title: "Password"} }},
					report,
				}},
				{Title: "More", Items: []helpAddon{option{Label: "Back Up Now", Do: do("backup"),
					Ask: func(*ctx) dashygotui.Modal[state] { return &modal.Confirm[state]{Title: "Sure?"} }}}},
			}},
			{Title: "Monitor", Panels: []panelT{
				{Widget: widget{Title: "This Computer", Render: func(*ctx, dashygotui.Size) []string { return nil }}},
				{Widget: widget{Title: "Disk", Render: func(*ctx, dashygotui.Size) []string { return nil }}},
			}},
		},
		Shortcuts: []dashygotui.Shortcut[state]{
			{Key: "l", Label: "Logs", Do: do("logs")},
			{Key: "ctrl+k", Display: "Ctrl+K", Label: "Lock", Scope: dashygotui.ScopeEverywhere, Prio: -1, Do: do("lock")},
		},
	}}
}

func off(keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithDisabled())
}

func lastLine(d *dashtest.Driver) string {
	lines := d.Lines()
	return strings.TrimSpace(lines[len(lines)-1])
}

// words is the screen with every run of spaces and borders as one space, so that a sentence can
// be looked for that goes over several lines.
func words(d *dashtest.Driver) string {
	return strings.Join(strings.FieldsFunc(d.Screen(), func(r rune) bool { return strings.ContainsRune(" \n│╭╮╰╯─┌┐└┘├┤■", r) }), " ")
}

func requireWords(t *testing.T, d *dashtest.Driver, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(words(d), s) {
			t.Fatalf("the screen does not say %q:\n%s", s, d.Screen())
		}
	}
}

func TestTheHelpOfAPage(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 100, 40)
	d.Press("down", "?")
	d.RequireContains("Help: First-Time Setup", "[2] Local Network Access [✓ Port 8080 open]", "Esc closes",
		"GETTING AROUND", "↑↓", "PgUp/PgDn", "Home/End", "next panel", "go to that row", "Tab", "Shift+Tab", "look more or less often", "Ctrl+Q",
		"SHORTCUTS", "s          Start the Server", "l          Logs", "Ctrl+K     Lock")
	requireWords(t, d, "Do steps 1 to 5 and your own cloud works at home.",
		"Lets phones and computers in your home open your cloud. Nobody from outside gets in with this.",
		"Enter opens a window with: Who Can Connect, Firewall.")
	s := d.Screen()
	page, row, keys := strings.Index(s, "Do steps"), strings.LastIndex(s, "[2] Local Network Access"), strings.Index(s, "GETTING")
	if page > row || row > keys {
		t.Errorf("the page comes first, then the row, then the keys:\n%s", s)
	}
}

func TestTheHelpSaysWhatEnterDoes(t *testing.T) {
	for number, want := range []string{
		"Enter runs it. [s] does the same, on every page.",
		"Enter opens a window with: Who Can Connect, Firewall.",
		"Enter opens a pop-up.",
		"Enter opens it on a screen of its own.",
		"Enter runs it. It may ask you first.",
	} {
		d := dashtest.New(t, atHome(nil), 100, 40)
		d.Type(fmt.Sprint(number + 1))
		d.Press("?")
		requireWords(t, d, want)
	}
	c := atHome(nil)
	c.Keys = dashygotui.KeyMap{Select: off("enter")}
	d := dashtest.New(t, c, 100, 40)
	d.Press("?")
	requireWords(t, d, "[s] runs it.")
	d.Press("esc", "down", "?")
	d.RequireAbsent("opens a window", "open the row")
}

func TestTheHelpOfAWindowAndAView(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 100, 40)
	d.Press("down", "enter", "down", "?")
	d.RequireContains("Help: Local Network Access", "KEYS HERE", "w          Firewall", "Esc/b/q", "[2] Firewall")
	requireWords(t, d, "Lets phones and computers", "Enter runs it. [w] does the same.") // the window's Help is its row's
	d.RequireAbsent("Start the Server", "Logs", "look more or less often", "next page")  // of the page
	d.Press("esc", "esc")
	d.Type("4")
	d.Press("enter", "?")
	d.RequireContains("Help: Doctor's Report", "Everything the doctor has found.", "KEYS HERE", "Only faults", "Send it away",
		"scroll", "a page", "top, bottom", "Ctrl+K")
	if s := d.Screen(); strings.Index(s, "KEYS HERE") > strings.Index(s, "GETTING AROUND") {
		t.Errorf("the keys that only a view has come first:\n%s", s)
	}
	d.RequireAbsent("go to that row", "open the row")

	c := atHome(nil)
	c.Map.Pages[0].Panels[0].Items[1] = pageT{Help: "Of its own.", Row: option{Label: "Network", Help: "The row's."}, Panels: []panelT{
		{Widget: widget{Title: "Traffic", Render: func(*ctx, dashygotui.Size) []string { return nil }}}}}
	d = dashtest.New(t, c, 100, 40)
	d.Press("down", "?")
	requireWords(t, d, "The row's. Enter opens a window with: Traffic.")
	d.Press("esc", "enter", "?")
	d.RequireContains("Of its own.")
	d.RequireAbsent("The row's.")
}

// The help says only what is so: it once said that a large terminal is small.
func TestTheHelpWhereNothingCanBeOpened(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 100, 40)
	d.Press("tab", "?")
	requireWords(t, d, "There is nothing to open here, only to read: This Computer, Disk.")
	d.RequireAbsent("open the row", "go to that row", "move", "small", "next panel")

	c := atHome(nil)
	c.Map.Pages[0].Fallback = func(*ctx, dashygotui.Size) []string { return []string{"in short"} }
	c.Map.Pages[0].FallbackBelow = dashygotui.Size{Cols: 90}
	c.Map.Pages[1].Fallback, c.Map.Pages[1].FallbackBelow = c.Map.Pages[0].Fallback, c.Map.Pages[0].FallbackBelow
	d = dashtest.New(t, c, 80, 40)
	d.Press("?")
	requireWords(t, d, "There is no room here for all of this page. In a larger terminal it has rows to open.")
	d.RequireAbsent("open the row", "go to that row")
	d.Press("esc", "tab", "?")
	requireWords(t, d, "There is no room here for all of this page, so it is shown in short.")
	d.Press("esc", "shift+tab")
	d.Resize(100, 40)
	d.Press("?")
	d.RequireAbsent("no room")

	c = atHome(nil)
	c.Map.Views = []viewT{{ID: "own", Title: "Own", Scroll: true, Body: func(*ctx, dashygotui.Size) []string { return nil },
		Keys: func(*ctx, tea.KeyPressMsg) (tea.Cmd, bool) { return nil, false }}}
	c.StartView = []string{"own"}
	d = dashtest.New(t, c, 100, 40)
	d.Press("?")
	requireWords(t, d, "This screen may have more keys than are listed here.")
	d.RequireAbsent("scroll", "a page") // all of it is on screen
}

// On a page with more below, the help names the keys for that, and says where the rows are.
func TestTheHelpOfAPageThatScrolls(t *testing.T) {
	c := atHome(nil)
	read := func(title string) panelT {
		return panelT{Widget: widget{Title: title, MinHeight: 12, Render: func(*ctx, dashygotui.Size) []string { return nil }}}
	}
	c.Map.Pages[0].Panels = append([]panelT{read("Top"), read("Next")}, c.Map.Pages[0].Panels...)
	d := dashtest.New(t, c, 60, 16)
	d.Press("?")
	requireWords(t, d, "Nothing can be opened in this part of the page. ←→ goes to a part where something can.")
	d.Press("pgdown")
	d.RequireContains("more panels", "next panel", "go to that row")
	d.RequireAbsent("terminal", "no room", "open the row")
	d.Press("esc", "right", "?")
	d.RequireContains("Start the Server")
	d.RequireAbsent("Nothing can be opened")
}

// While it is open the help follows what is behind it.
func TestTheHelpIsTrueWhileThingsChange(t *testing.T) {
	var d *dashtest.Driver
	c, n := atHome(nil), 0
	c.Poll = func(context.Context) (state, error) { n++; return state{Count: n}, nil }
	c.Map.Pages[0].Panels[0].Items[1] = option{Label: "Copies", Status: func(s state) dashygotui.Status {
		return dashygotui.Status{Tone: dashygotui.ToneWarn, Text: fmt.Sprintf("%d \x1b[8mmade\u202e, %s", s.Count, strings.Repeat("and that is a long story ", 5))}
	}, Run: func(c *ctx) tea.Cmd {
		return c.RunTask("copies", "", func(context.Context) (string, error) {
			d.Press("?")
			requireWords(t, d, "It is running now.")
			return "", nil
		})
	}}
	d = dashtest.New(t, c, 100, 40)
	d.Press("down", "enter")
	requireWords(t, d, "Enter runs it.", "[! 2 made, "+strings.Repeat("and that is a long story ", 4)+"and that is a long story]")
	d.Tick()
	requireWords(t, d, "[! 3 made,")
	if raw := d.Raw(); strings.Contains(raw, "\x1b[8m") || strings.Contains(raw, "\u202e") {
		t.Error("what was in the status does something to the text")
	}
}

func TestNoKeyInTheHelpActsOnWhatIsBehindIt(t *testing.T) {
	var ran []string
	d := dashtest.New(t, atHome(&ran), 100, 24)
	d.Press("?")
	for _, k := range []string{"s", "l", "tab", "right", "+", "5", "down", "end", "pgup", "z", "x", "backspace"} {
		d.Press(k)
		d.RequireContains("Help: First-Time Setup")
	}
	if len(ran) > 0 {
		t.Fatalf("a key in the help ran %v", ran)
	}
	d.Press("s")
	d.RequireContains("Esc closes the help. Then [s] works.")
	d.Press("z") // of which that would not be so
	d.RequireContains("Esc closes the help. ")
	d.RequireAbsent("] works")
	for _, k := range []string{"esc", "enter", "space", "b", "q", "?", "f1"} {
		d.Press("esc", "esc", "?")
		d.Advance(time.Second)
		d.RequireContains("Help:")
		d.Press(k)
		d.RequireAbsent("Help:")
		if d.Quit() || len(ran) > 0 {
			t.Fatalf("%s in the help: ran %v, quit %v", k, ran, d.Quit())
		}
	}
	d.RequireContains("❯ [1]")
	d.Press("?", "ctrl+k") // but what works everywhere does
	if !slices.Equal(ran, []string{"lock"}) {
		t.Errorf("ran %v", ran)
	}
}

func TestNoHelpOverAPopup(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 100, 40)
	d.Type("5")
	d.Press("enter", "?", "f1")
	d.RequireContains("Sure?")
	d.RequireAbsent("Help:", "[?]")
}

func TestTheHelpScrolls(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 50, 13)
	d.Press("?")
	d.RequireContains("↑↓ scroll, Esc closes", " 1-10 of 23 ", "Do steps", "[Ctrl+Q] Quit")
	d.Press("pgdown")
	d.RequireContains(" 10-19 of 23 ") // a page, less a line to go on from
	d.Press("end")
	d.RequireContains("Lock")
	d.RequireAbsent("Do steps")
	d.Press("home")
	d.RequireContains("Do steps")
	d.Press("end")
	d.Resize(100, 50) // all of it fits
	d.RequireContains("Do steps", "Lock")
	d.RequireAbsent("scroll", " of ")
}

// Everything of the application's keeps the key, and the footer then does not promise the
// library's.
func TestTheHelpKeyGivesWay(t *testing.T) {
	mine := func(ran *[]string) func(*ctx) { return func(*ctx) { *ran = append(*ran, "own") } }
	tests := []struct {
		name  string
		setup func(c *cfg, ran *[]string)
		press []string // to where the key is pressed
		foot  string   // what the footer offers there, "" for nothing
		own   bool     // "?" is the application's there
	}{
		{"nothing", func(*cfg, *[]string) {}, nil, "[?] Help", false},
		{"shortcut", func(c *cfg, ran *[]string) {
			c.Map.Shortcuts = append(c.Map.Shortcuts, dashygotui.Shortcut[state]{Key: "?", Do: mine(ran)})
		}, nil, "", true},
		{"shortcut of the pages, in a view", func(c *cfg, ran *[]string) {
			c.Map.Shortcuts = append(c.Map.Shortcuts, dashygotui.Shortcut[state]{Key: "?", Do: mine(ran)})
		}, []string{"4", "enter"}, "[?] Help", false},
		{"shortcut that works everywhere, in a view", func(c *cfg, ran *[]string) {
			c.Map.Shortcuts = append(c.Map.Shortcuts, dashygotui.Shortcut[state]{Key: "?", Scope: dashygotui.ScopeEverywhere, Do: mine(ran)})
		}, []string{"4", "enter"}, "", true},
		{"hotkey", func(c *cfg, ran *[]string) {
			c.Map.Pages[1].Panels = append(c.Map.Pages[1].Panels, panelT{Title: "Rows", Items: []helpAddon{
				dashygotui.Hotkey[state]{Key: "?", Item: option{Label: "Own", Do: mine(ran)}}}})
		}, nil, "", true},
		{"hotkey of a window", func(c *cfg, ran *[]string) {
			c.Map.Pages[0].Panels[0].Items[1] = pageT{Row: option{Label: "Window"}, Panels: []panelT{{Title: "Rows", Items: []helpAddon{
				dashygotui.Hotkey[state]{Key: "?", Item: option{Label: "Own", Do: mine(ran)}}}}}}
		}, []string{"2", "enter"}, "", true},
		{"view", func(c *cfg, ran *[]string) {
			c.Map.Pages[0].Panels[0].Items[3] = viewT{Title: "Own", Body: func(*ctx, dashygotui.Size) []string { return nil },
				Hints: func(*ctx) []hint { return []hint{{Key: "?", Label: "Own"}} },
				Keys: func(c *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
					if msg.String() != "?" {
						return nil, false
					}
					mine(ran)(c)
					return nil, true
				}}
		}, []string{"4", "enter"}, "", true},
		{"view that types it", func(c *cfg, ran *[]string) {
			c.Map.Pages[0].Panels[0].Items[3] = viewT{Title: "Own", Body: func(*ctx, dashygotui.Size) []string { return nil },
				Hints: func(*ctx) []hint { return []hint{{Key: "?", Prio: -1}} },
				Keys: func(c *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
					if msg.String() == "f1" {
						return nil, false
					}
					mine(ran)(c)
					return nil, true
				}}
		}, []string{"4", "enter"}, "[F1] Help", true},
		{"another key", func(c *cfg, _ *[]string) { c.Keys.Help = bind("ctrl+t", "h") }, nil, "[Ctrl+T] Help", false},
		{"the first one is taken by the dashboard itself", func(c *cfg, _ *[]string) { c.Keys.Help = bind("tab", "h") }, nil, "[h] Help", false},
		{"switched off", func(c *cfg, _ *[]string) { c.Keys.Help = off("?") }, nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran []string
			c := atHome(nil)
			tt.setup(&c, &ran)
			d := dashtest.New(t, c, 120, 40)
			for _, k := range tt.press {
				d.Press(k)
			}
			d.Advance(time.Second)
			foot := lastLine(d)
			if tt.foot == "" && strings.Contains(foot, "Help") || !strings.Contains(foot, tt.foot) {
				t.Errorf("the footer is %q, want %q in it", foot, tt.foot)
			}
			d.Press("?")
			if tt.own != (len(ran) == 1) {
				t.Errorf("? ran %v", ran)
			}
			if help := d.Contains("Help: "); help != (tt.foot == "[?] Help") {
				t.Errorf("? opened the help: %v\n%s", help, d.Screen())
			}
			if tt.own { // the other key opens it, whether or not the footer says so
				d.Press("f1")
				d.RequireContains("Help: ")
			}
		})
	}
}

func TestWhatTheFooterHasRoomFor(t *testing.T) {
	foot := func(c cfg, cols int, press ...string) string {
		d := dashtest.New(t, c, cols, 24)
		d.Press(press...)
		return lastLine(d)
	}
	for _, tt := range []struct {
		cols int
		page string
		view string
	}{
		{40, "[↑↓] Move [?] Help [q] Quit", "⠋ DOCTOR'S REPORT │ [?] [Esc/b/q] Back"},
		{60, "[↑↓] Move [↵] Open [/] Find [?] Help [q] Quit", "⠋ DOCTOR'S REPORT │ [↑↓] Scroll [?] Help [Esc/b/q] Back"},
		{80, "[↑↓] Move [↵] Open [←→] Panel [s] Start [/] Find [?] Help [q] Quit", "[↑↓] Scroll [/] Find [?] Help [Esc/b/q] Back"},
		{100, "[↑↓] Move [↵] Open [←→] Panel [s] Start [l] Logs [+/-] Rate [/] Find [?] Help [q] Quit", "[↑↓] Scroll [f] Only faults [/] Find [?] Help [Esc/b/q] Back"},
	} {
		if got := foot(atHome(nil), tt.cols); !strings.HasSuffix(got, "│ "+tt.page) {
			t.Errorf("a page, %d wide:\n got %s\nwant %s", tt.cols, got, tt.page)
		}
		if got := foot(atHome(nil), tt.cols, "4", "enter"); !strings.HasSuffix(got, tt.view) {
			t.Errorf("a view, %d wide:\n got %s\nwant %s", tt.cols, got, tt.view)
		}
	}
	// The help and the way out are there at any width, whatever the application has to say and
	// however long the name of the screen is.
	for cols := 40; cols <= 200; cols++ {
		for _, key := range []string{"[Ctrl+Backspace] Do Something That Is Important", "x"} {
			c := atHome(nil)
			c.Map.Pages[0].Panels[0].Items[3] = viewT{Title: "A Screen With a Name as Long as This", Body: func(*ctx, dashygotui.Size) []string { return nil },
				Hints: func(*ctx) []hint {
					return []hint{{Key: key, Label: "Important", Prio: 90}, {Key: "e", Label: "Never Here", Prio: -1}}
				}}
			for _, got := range []string{foot(c, cols), foot(c, cols, "4", "enter")} {
				if !strings.Contains(got, "[?]") || !strings.Contains(got, "[q] Quit") && !strings.Contains(got, "[Esc/b/q] Back") && !strings.Contains(got, "[Esc] Back") || strings.Contains(got, "Never Here") {
					t.Fatalf("%d wide: %s", cols, got)
				}
			}
		}
	}
	d := dashtest.New(t, atHome(nil), 120, 24) // nor over a pop-up is there what only the help names
	d.Type("3")
	d.Press("enter")
	if got := lastLine(d); strings.Contains(got, "Lock") || !strings.Contains(got, "[Ctrl+Q] Quit") {
		t.Errorf("over a pop-up: %s", got)
	}
}

func TestTheAnswerToAnUnknownKey(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 100, 24)
	d.Press("z")
	d.RequireContains("[z] does nothing here. ? for help, / to find.")
	d.Press("Z")
	d.RequireContains("[Z] does nothing here. ? for help, / to find.")
	d.Press("ctrl+z")
	d.RequireContains("[Ctrl+Z] does nothing here.")
	d.Press("é")
	d.RequireContains("That key does nothing here. ? for help, / to find.")
	d.Press("4", "enter", "z") // a view
	d.RequireContains("[z] does nothing here. ? for help, / to find.")

	c := atHome(nil)
	c.Keys.Help = off("?")
	d = dashtest.New(t, c, 100, 24)
	d.Press("?")
	d.RequireContains("[?] does nothing here.")
	d.RequireAbsent("for help")

	c = atHome(nil)
	c.OnUnboundKey = func(_ *ctx, key string) string { return map[string]string{"z": "Not z."}[key] }
	d = dashtest.New(t, c, 100, 24)
	d.Press("z")
	d.RequireContains("Not z.")
	d.Advance(3 * time.Second)
	d.Press("x") // it says nothing, and so does the library
	d.RequireAbsent("does nothing")
}

func TestAnUnknownKeyLeavesAnErrorInTheFooter(t *testing.T) {
	c := atHome(nil)
	c.Map.Shortcuts = append(c.Map.Shortcuts, dashygotui.Shortcut[state]{Key: "x", Do: func(c *ctx) { c.FlashError("the disk is full") }})
	d := dashtest.New(t, c, 100, 24)
	d.Press("x", "z")
	d.RequireContains("the disk is full")
	d.Press("?", "z", "s") // in the help as well
	d.RequireContains("Help: ", "the disk is full")
}

// What is typed is never unknown.
func TestTypingIsNoUnknownKey(t *testing.T) {
	c := atHome(nil)
	c.Map.Pages[0].Panels[0].Items[2] = option{Label: "Name", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Edit[state]{Title: "Name"} }}
	d := dashtest.New(t, c, 100, 24)
	d.Type("3")
	d.Press("enter")
	d.Type("z?!/")
	d.RequireContains("z?!/")
	d.RequireAbsent("does nothing", "Help:")
}

// helpRows is a page with a panel of n rows, each with that Help.
func helpRows(n int, help string) cfg {
	var rows []helpAddon
	for i := range n {
		rows = append(rows, option{Label: fmt.Sprintf("Row %d", i+1), Help: help, Do: func(*ctx) {}})
	}
	return cfg{Title: "App", Map: dashygotui.Map[state]{Pages: []pageT{{Title: "Rows", Panels: []panelT{{Title: "Rows", Items: rows}}}}}}
}

func TestTheHelpOfARowUnderItsPanel(t *testing.T) {
	const first, second = "Lets phones and computers in your home, e.g. Android ones, open your cloud.", "Nobody from outside gets in with this."
	for _, tt := range []struct {
		rows int // of the terminal
		want string
		not  string
	}{
		{15, first + " " + second, ""}, // header, tabs, border, five rows, a blank one, four lines, border, footer
		{14, first, second},            // no room for all of it
		{13, "", first[:10]},           // nor for the first sentence with a line between
	} {
		d := dashtest.New(t, helpRows(5, first+" "+second), 44, tt.rows)
		if !strings.Contains(words(d), tt.want) || tt.not != "" && strings.Contains(words(d), tt.not) {
			t.Errorf("%d rows: want %q\n%s", tt.rows, tt.want, d.Screen())
		}
		d.RequireContains("Row 1", "Row 5")
	}
	d := dashtest.New(t, helpRows(3, "One line."), 60, 20)
	d.RequireContains("│   [3] Row 3 ", "│   One line. ")
	c := helpRows(3, "Of the first panel.")
	c.Map.Pages[0].Panels = append(c.Map.Pages[0].Panels, panelT{Title: "Other", Items: []helpAddon{option{Label: "Bare", Do: func(*ctx) {}}}})
	d = dashtest.New(t, c, 100, 30)
	d.RequireContains("Of the first panel.")
	d.Press("right") // only the row with the cursor says what it is for
	d.RequireAbsent("Of the first panel.")
}

func TestTheFirstSentence(t *testing.T) {
	for s, want := range map[string]string{
		"One. Two.":                      "One.",
		"Is it on? Yes!":                 "Is it on?",
		`He says "no." Then he goes.`:    `He says "no."`,
		"E.g. Android phones. Then more": "E.g. Android phones.",
		"Needs approx. 5 GB. Do it now.": "Needs approx. 5 GB.",
		"See example.com. Éclair.":       "See example.com. Éclair.", // rather nothing than half of one
		"Only one, without a stop":       "Only one, without a stop",
		"":                               "",
	} {
		if got := dashygotui.FirstSentence(s); got != want {
			t.Errorf("%q: %q, want %q", s, got, want)
		}
	}
}

// The rows, the panels and their borders are where they are without a Help.
func TestTheHelpOfARowMovesNothing(t *testing.T) {
	const help = "A sentence about the row. And another one, to say it better."
	for _, n := range []int{1, 5, 70} {
		for _, cols := range []int{40, 60, 80, 120, 200} {
			for rows := 10; rows <= 60; rows += 5 {
				lines := func(help string) []string {
					c := helpRows(n, help)
					c.Map.Pages[0].Panels = append(c.Map.Pages[0].Panels, helpRows(3, help).Map.Pages[0].Panels[0],
						panelT{Widget: widget{Title: "Below", Render: func(*ctx, dashygotui.Size) []string { return nil }}})
					c.Map.Pages[0].Panels[1].Number = 100
					d := dashtest.New(t, c, cols, rows)
					d.Press("down", "pgdown")
					return d.Lines()
				}
				with, without := lines(help), lines("")
				for i := range with {
					a, b := strings.FieldsFunc(with[i], func(r rune) bool { return r == '│' }), strings.FieldsFunc(without[i], func(r rune) bool { return r == '│' })
					for j := range a {
						if j >= len(b) || a[j] != b[j] && (strings.TrimSpace(b[j]) != "" || !strings.Contains(help, strings.TrimSpace(a[j]))) {
							t.Fatalf("%d rows at %dx%d, line %d: %q instead of %q", n, cols, rows, i+1, with[i], without[i])
						}
					}
				}
			}
		}
	}
}

func TestTheHelpAtEverySize(t *testing.T) {
	for _, mode := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		for _, press := range [][]string{{"?"}, {"2", "enter", "?"}, {"4", "enter", "?"}, {"tab", "?"}, {"?", "end"}} {
			c := atHome(nil)
			c.Glyphs = mode
			c.Map.Pages[0].Panels[1].Items = append(c.Map.Pages[0].Panels[1].Items, helpRows(70, "What it is for.").Map.Pages[0].Panels[0].Items...)
			d := dashtest.New(t, c, 120, 40)
			d.Press(press...)
			for cols := 1; cols <= 200; cols += 13 {
				for rows := 1; rows <= 60; rows += 5 {
					d.Resize(cols, rows)
					lines := d.Lines()
					if len(lines) != rows {
						t.Fatalf("%v at %dx%d: %d rows", press, cols, rows, len(lines))
					}
					for _, l := range lines {
						if text.Width(l) != cols {
							t.Fatalf("%v at %dx%d: %q", press, cols, rows, l)
						}
						if mode == dashygotui.GlyphsTTY && cols >= 40 && rows >= 10 && strings.ContainsFunc(l, func(r rune) bool { return r > '~' && !strings.ContainsRune("─│┌┐└┘├┤░▒▓█", r) }) {
							t.Fatalf("%v at %dx%d, not for a console: %q", press, cols, rows, l)
						}
					}
				}
			}
		}
	}
}
