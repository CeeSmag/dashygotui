package dashygotui_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/text"
)

// entries are what the box of the search lists on screen, the highlighted one with a ">", each as
// its name and, after a bar, its place.
func entries(d *dashtest.Driver) (out []string) {
	left, w := -1, 0
	for _, l := range d.Lines() {
		if before, _, ok := strings.Cut(l, "╭─┐ Find ┌"); ok {
			left = text.Width(before)
			w = strings.IndexRune(text.Slice(l, left, 200), '╮')
			w = text.Width(text.Slice(l, left, 200)[:w])
			continue
		}
		if left < 0 {
			continue
		}
		in := text.Slice(l, left+2, left+w-1)
		if strings.Contains(in, "Esc closes") {
			break
		}
		mark, name, place := text.Slice(in, 0, 2), strings.TrimSpace(text.Slice(in, 2, w)), ""
		if i := strings.LastIndex(name, "  "); i >= 0 {
			name, place = name[:i], name[i+2:]
		}
		if name = strings.Join(strings.Fields(name), " "); place != "" {
			out = append(out, strings.TrimSpace(strings.Replace(mark, "❯", ">", 1))+name+"|"+place)
		}
	}
	return out
}

func requireEntries(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("listed are\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestFindListsAllThereIs(t *testing.T) {
	c := atHome(nil)
	c.Map.Views = []viewT{textView("notes", "Notes"), textView("detail", "Only for the Code")}
	c.Map.Shortcuts = append(c.Map.Shortcuts, shortcutT{Key: "n", Opens: "notes"})
	d := dashtest.New(t, c, 100, 40)
	d.Press("down", "/")
	d.RequireContains("┐ Find ┌", " 12 of 12 ", "› _", "↑↓ move, Enter goes there, Esc closes")
	requireEntries(t, entries(d), // from here on, and the user is where they are
		"First-Time Setup|page",
		"[1] Start the Server (s)|First-Time Setup > Steps",
		">[2] Local Network Access|First-Time Setup > Steps",
		"[3] Password|First-Time Setup > Steps",
		"[4] Doctor's Report|First-Time Setup > Steps",
		"[5] Back Up Now|First-Time Setup > More",
		"Monitor|page",
		"This Computer|Monitor",
		"Disk|Monitor",
		"[1] Who Can Connect|[2] Local Network Access",
		"[2] Firewall (w)|[2] Local Network Access",
		"Notes (n)|screen") // not a view that only the code opens: what it needs first, nobody knows
	requireWords(t, d, "Nobody from outside gets in with this.") // what the highlighted row is for
}

func TestWhatIsFoundAndInWhichOrder(t *testing.T) {
	c := atHome(nil)
	do := func(*ctx) {}
	c.Map.Pages = append(c.Map.Pages, pageT{Title: "Log", Panels: []panelT{{Title: "Things", Number: 20, Items: []helpAddon{
		option{Label: "Catalogue", Do: do}, option{Label: "See the Log", Do: do}, option{Label: "Login", Do: do},
		option{Label: "Café Menu", Do: do}, option{Label: "Same Report", Opens: "report"}, option{Label: "Reset", Help: "Empties the log.", Do: do},
		option{Label: "Log", Do: do},
	}}}})
	for _, tt := range []struct {
		press []string // to where the search is opened
		typed string
		want  []string // names; after "..." there are more
	}{
		// All of a name, its beginning, a word in it, inside a word, and then the other texts.
		{nil, "log", []string{"Log", "[26] Log", "[22] Login", "[21] See the Log", "[20] Catalogue", "[23] Café Menu", "[24] Same Report", "[25] Reset"}},
		{nil, "phones", []string{"[2] Local Network Access"}},                                          // its Help
		{nil, "setup", []string{"First-Time Setup", "[1] Start the Server (s)", "..."}},                // the page before what is on it
		{nil, "more", []string{"[5] Back Up Now"}},                                                     // the panel
		{nil, "backup", []string{"[5] Back Up Now"}},                                                   //
		{nil, "now up back", []string{"[5] Back Up Now"}},                                              //
		{nil, "CAFE", []string{"[23] Café Menu"}},                                                      //
		{nil, "disk", []string{"Disk"}},                                                                // a panel that is only read
		{nil, "w", []string{"[2] Firewall (w)", "[1] Who Can Connect", "..."}},                         // a hotkey, and then the names
		{nil, "2", []string{"[2] Local Network Access", "[2] Firewall (w)", "[20] Catalogue", "..."}},  // a number
		{[]string{"2", "enter"}, "2", []string{"[2] Firewall (w)", "[2] Local Network Access", "..."}}, // which is that of a row here first
		{nil, "report", []string{"[4] Doctor's Report"}},                                               // once, though two rows open it
		{[]string{"tab", "tab"}, "report", []string{"[24] Same Report"}},                               // the one that is here
		{nil, "same", []string{"[24] Same Report"}},                                                    // or that is called so
		{nil, "connect firewall", nil},                                                                 // not in one place
		{nil, "logs", nil},                                                                             // a key that only runs something
	} {
		d := dashtest.New(t, c, 100, 40)
		d.Press(append(tt.press, "/")...)
		d.Type(tt.typed)
		var got []string
		for _, e := range entries(d) {
			name, _, _ := strings.Cut(strings.TrimPrefix(e, ">"), "|")
			got = append(got, name)
		}
		if n := len(tt.want) - 1; n > 0 && tt.want[n] == "..." && len(got) > n {
			got = append(got[:n:n], "...")
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%v %q finds\n  %q, want\n  %q", tt.press, tt.typed, got, tt.want)
		}
	}
}

func TestTheHighlightOfTheSearch(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 100, 40)
	at := func(want string) {
		t.Helper()
		es := entries(d)
		if i := slices.IndexFunc(es, func(e string) bool { return strings.HasPrefix(e, ">") }); i < 0 || !strings.HasPrefix(es[i], ">"+want+"|") {
			t.Fatalf("%q is not highlighted: %q", want, es)
		}
	}
	d.Press("/")
	at("[1] Start the Server (s)")
	d.Type("c") // until the user has moved it is on the best
	at("This Computer")
	d.Type("o")
	at("This Computer")
	d.Press("down")
	at("[1] Who Can Connect")
	d.Press("backspace") // and then on that entry, for as long as it is there
	at("[1] Who Can Connect")
	d.Type("omp")
	at("This Computer")
	d.Press("ctrl+u")
	at("[1] Start the Server (s)")
	d.Press("end")
	at("[2] Firewall (w)")
	d.Press("down")
	at("First-Time Setup")
	d.Press("up", "up", "home", "pgdown", "pgup")
	at("First-Time Setup")
}

// Enter goes to a row and never runs it; Esc then leads out one step at a time, to where the user was.
func TestFindGoesThereAndRunsNothing(t *testing.T) {
	var ran []string
	m := rowsMap()
	m.Pages[1].Panels = append(m.Pages[1].Panels, panelT{Title: "Far", Number: 20, Items: []addonT{option{Label: "First", Run: noop},
		option{Label: "Erase All", Do: func(*ctx) { ran = append(ran, "erase") }}}})
	d := dashtest.New(t, cfg{Map: m}, 100, 30)
	find := func(typed string) {
		t.Helper()
		d.Press("/")
		d.Type(typed)
		d.Press("enter")
		d.RequireAbsent("┐ Find ┌")
	}
	find("erase")
	d.RequireContains("[● More]", "❯ [21] Erase All", "[21] Erase All. Enter opens it.")
	if len(ran) > 0 {
		t.Fatal("the search ran it")
	}
	d.Press("enter")
	d.RequireAbsent("opens it") // it has done so
	if len(ran) != 1 {
		t.Fatal("the row itself does not run")
	}

	find("port") // in a window in a window of another page
	d.RequireContains(" │ Proxy │ ", "❯ [1] Port")
	d.Press("esc")
	d.RequireContains("❯ [2] Proxy", "[1] Address")
	d.Press("esc")
	d.RequireContains("[● More]", "❯ [21] Erase All")

	d.Press("shift+tab", "3", "enter", "3", "enter") // Network, and DNS in it
	find("address")                                  // which is in the window behind this one
	d.RequireContains("❯ [1] Address")
	d.Press("esc")
	d.RequireContains("❯ [3] Network")
	d.Press("enter", "3", "enter")
	find("port") // beside this window
	d.Press("esc")
	d.RequireContains("❯ [1] Server")
	d.Press("esc")
	d.RequireContains("❯ [3] DNS")

	find("hidden") // a view that no row opens
	d.RequireContains("the body of Hidden Notes")
	d.Press("esc")
	d.RequireContains("❯ [3] DNS")
	find("main") // a page
	d.RequireContains("[● Main]", "❯ [3] Network")
	d.RequireAbsent("opens it")
	find("restart") // where the user is already
	d.RequireContains("❯ [2] Restart")
	if len(d.Execs()) > 0 {
		t.Fatal("it was run")
	}
}

func TestTheEnterThatWentThereOpensNothing(t *testing.T) {
	for name, after := range map[string]struct {
		press []time.Duration // Enter once more, each so long after the last one
		runs  int
	}{
		"twice":     {[]time.Duration{200 * time.Millisecond}, 0},
		"held down": {[]time.Duration{600 * time.Millisecond, 50 * time.Millisecond, 50 * time.Millisecond, 50 * time.Millisecond}, 0},
		"meant":     {[]time.Duration{800 * time.Millisecond}, 1},
	} {
		var ran []string
		d := dashtest.New(t, atHome(&ran), 100, 30)
		d.Press("/")
		d.Type("firewall")
		d.Advance(time.Second)
		d.Press("enter")
		for _, wait := range after.press {
			d.Advance(wait)
			d.Press("enter")
		}
		if len(ran) != after.runs {
			t.Errorf("Enter %s: ran %v", name, ran)
		}
		d.RequireContains("❯ [2] Firewall")
	}
}

// A window that sends the user away, because something has to be done before, is not gone to. The
// highlight is not put on a row that only has the same place as the one that was looked for, and
// the footer says what the window has said.
func TestFindIntoAWindowThatSendsTheUserAway(t *testing.T) {
	const locked = "The vault is locked: log in first."
	for _, tt := range []struct {
		name  string
		send  func(*ctx) // what the window does, or nil when it lets the user in
		find  string
		lands string
	}{
		{"back", func(c *ctx) { c.Back() }, "wipe", "❯ [1] Look"},
		{"to a page", func(c *ctx) { c.GotoPage("other") }, "wipe", "❯ [10] There"},
		{"to a view", func(c *ctx) { _ = c.OpenView("log") }, "wipe", "the body of Log"},
		{"back, on the way to one inside it", func(c *ctx) { c.Back() }, "refresh", "❯ [1] Look"},
		{"from a page to another", nil, "second", "❯ [10] There"},
		{"nowhere", nil, "refresh", "❯ [2] Refresh"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var ran []string
			do := func(label string) helpAddon {
				return option{Label: label, Do: func(*ctx) { ran = append(ran, label) }}
			}
			panel := func(number int, items ...helpAddon) []panelT {
				return []panelT{{Title: "Rows", Number: number, Items: items}}
			}
			inside := pageT{ID: "inside", Row: option{Label: "Inside"}, Panels: panel(1, do("Look In"), do("Refresh"))}
			vault := pageT{ID: "vault", Row: option{Label: "Vault"}, Panels: panel(1, do("List"), do("Wipe"), inside),
				Session: func(c *ctx) func() {
					if tt.send != nil {
						tt.send(c)
						c.Flash(locked)
					}
					return nil
				}}
			d := dashtest.New(t, cfg{Map: dashygotui.Map[state]{
				Pages: []pageT{
					{Title: "Main", Panels: panel(1, do("Look"), do("Stop the Server"), vault)},
					{ID: "other", Title: "Other", Panels: panel(10, do("There"), do("Erase"))},
					{Title: "Closed", Panels: panel(20, do("First"), do("Second")),
						Session: func(c *ctx) func() { c.GotoPage("other"); c.Flash(locked); return nil }}},
				Views:     []viewT{textView("log", "Log")},
				Shortcuts: []shortcutT{{Key: "l", Opens: "log"}}}}, 80, 24)
			d.Press("/")
			d.Type(tt.find)
			d.Press("enter")
			d.RequireContains(tt.lands)
			if tt.name == "nowhere" {
				d.RequireContains("[2] Refresh. Enter opens it.")
				return
			}
			d.RequireContains(locked)
			d.RequireAbsent("opens it", "┐ Find ┌")
			d.Advance(200 * time.Millisecond)
			d.Press("enter")
			if len(ran) > 0 {
				t.Errorf("ran %q", ran)
			}
		})
	}
}

// What a view says as the user leaves it by the search is not covered by where they are now.
func TestFindDoesNotCoverWhatAViewSays(t *testing.T) {
	c := atHome(nil)
	says := "The upload goes on."
	v := textView("notes", "Notes")
	v.OnLeave = func(c *ctx) tea.Cmd { c.Flash(says); return nil }
	c.Map.Views = []viewT{v}
	c.Map.Shortcuts = append(c.Map.Shortcuts, shortcutT{Key: "n", Opens: "notes"})
	d := dashtest.New(t, c, 100, 40)
	d.Press("n", "/")
	d.Type("firewall")
	d.Press("enter")
	d.RequireContains("❯ [2] Firewall", says)
	d.RequireAbsent("opens it")
	says = ""
	d.Press("esc", "esc", "n", "/")
	d.Type("firewall")
	d.Press("enter")
	d.RequireContains("[2] Firewall. Enter opens it.")
}

func TestTheBoxOfTheSearch(t *testing.T) {
	var ran []string
	d := dashtest.New(t, atHome(&ran), 100, 30)
	d.Press("/")
	d.Type("s/2 ?!q") // all of it is text
	d.RequireContains("› s/2 ?!q_", " 0 of 11 ", `Nothing here has "s/2 ?!q" in it.`, "Fewer letters find more")
	d.Press("enter", "down", "tab", "ctrl+t") // there is nothing to go to
	d.RequireContains("› s/2 ?!q_")
	for range 20 {
		d.Press("backspace") // held down for longer than there is text
	}
	d.RequireContains("› _", " 11 of 11 ")
	d.Send(tea.PasteMsg{Content: "back\tup\r\n"})
	d.RequireContains("› back up_", "[5] Back Up Now")
	d.Send(tea.PasteMsg{Content: "ctrl+u"}) // is not that key
	d.RequireContains("› back upctrl+u_")
	d.Press("esc")
	d.RequireAbsent("┐ Find ┌")
	d.Press("tab", "/") // what was typed is gone, and it begins at the page that is on screen
	d.RequireContains("❯     Monitor")
	d.Press("esc", "shift+tab", "4", "enter", "/")
	d.RequireContains("❯ [4] Doctor's Report") // the row that has opened this
	d.Press("esc", "esc", "/")
	d.RequireContains("› _")
	d.Press("esc", "?", "/")
	d.RequireContains("┐ Find ┌")
	d.Press("esc")
	d.RequireContains("Help: First-Time Setup")
	d.Press("/")
	d.Type("disk")
	d.Press("enter")
	d.RequireAbsent("Help:", "┐ Find ┌")
	d.RequireContains("[● Monitor]", "Disk is on this page.")
	if len(ran) > 0 || d.Quit() {
		t.Errorf("ran %v, quit %v", ran, d.Quit())
	}
}

// What there is no room for cannot be gone to, so it is not listed, and the list is true when the
// terminal changes while it is open.
func TestFindOnATerminalThatIsTooSmallForAPage(t *testing.T) {
	c := atHome(nil)
	c.Map.Pages[0].Fallback = func(*ctx, dashygotui.Size) []string { return []string{"in short"} }
	c.Map.Pages[0].FallbackBelow = dashygotui.Size{Cols: 90}
	d := dashtest.New(t, c, 100, 40)
	d.Press("/")
	d.Type("e")
	d.Press("down")
	d.RequireContains("❯ [1] Start the Server", "[5] Back Up Now")
	d.Resize(80, 40)
	d.RequireAbsent("[1] Start the Server", "[5] Back Up Now")
	d.RequireContains("❯ ", "First-Time Setup", "[1] Who Can Connect")
	d.Press("ctrl+u")
	d.Type("start")
	d.RequireContains("Start the Server is there in a larger terminal.")
	d.Press("enter")
	d.Resize(100, 40)
	d.RequireContains("❯ [1] Start the Server")
	d.Resize(80, 40)
	d.Press("ctrl+u")
	d.Type("firewall")
	d.Press("enter") // the page that is behind it is shown in short
	d.RequireContains("❯ [2] Firewall")
	d.Press("esc")
	d.RequireContains("in short")
}

// What a view opens as the user comes to it does not lie over the search, which is closed.
func TestFindIsNotUnderWhatAViewOpens(t *testing.T) {
	c := atHome(nil)
	v := textView("notes", "Notes")
	v.OnEnter = func(c *ctx) tea.Cmd { c.PushModal(confirmPop("Sure?", nil)); return nil }
	c.Map.Views, c.StartView = []viewT{v}, nil
	c.Map.Shortcuts = append(c.Map.Shortcuts, shortcutT{Key: "n", Opens: "notes"})
	d := dashtest.New(t, c, 100, 40)
	d.Press("/")
	d.Type("notes")
	d.Press("enter")
	d.RequireContains("Sure?")
	d.Press("esc")
	d.RequireAbsent("┐ Find ┌")
	d.RequireContains("the body of Notes")
}

func TestTheFindKeyGivesWay(t *testing.T) {
	d := dashtest.New(t, atHome(nil), 100, 24)
	if got := lastLine(d); !strings.HasSuffix(got, "[l] Logs [+/-] Rate [/] Find [?] Help [q] Quit") {
		t.Errorf("the footer is %q", got)
	}
	d.Press("z")
	d.RequireContains("[z] does nothing here. ? for help, / to find.")
	d.Press("?")
	d.RequireContains("find by name")
	d.Press("esc", "5", "enter", "/") // a pop-up has the key for itself
	d.RequireContains("Sure?")
	d.RequireAbsent("┐ Find ┌")

	var ran []string
	c := atHome(&ran)
	c.Map.Shortcuts = append(c.Map.Shortcuts, shortcutT{Key: "/", Label: "Own", Do: func(*ctx) { ran = append(ran, "own") }})
	d = dashtest.New(t, c, 120, 24)
	d.Press("/", "z")
	d.RequireContains("[z] does nothing here. ? for help.")
	d.RequireAbsent("┐ Find ┌", "to find")
	d.Advance(3 * time.Second)
	d.RequireContains("[/] Own")
	d.RequireAbsent("[/] Find")
	if !slices.Equal(ran, []string{"own"}) {
		t.Errorf("ran %v", ran)
	}
	d.Press("4", "enter") // of the pages only, so in a view it is the library's
	d.RequireContains("[/] Find")

	c = atHome(nil)
	c.Keys.Find, c.Keys.Select = bind("ctrl+f"), bind("ctrl+o")
	d = dashtest.New(t, c, 120, 24)
	d.RequireContains("[Ctrl+F] Find")
	d.Press("ctrl+f")
	d.Type("disk")
	d.Press("ctrl+o")
	d.RequireContains("Disk is on this page.")
}

// crowded is a page with n rows, the names of some of which are wide.
func crowded(n int) cfg {
	c := helpRows(n, "Keeps the 東京 copy in the café. And nobody else has it.")
	for i, it := range c.Map.Pages[0].Panels[0].Items {
		o := it.(option)
		o.Label = fmt.Sprintf("%s %d", []string{"Back Up", "東京の写真を保存する", "Café Menu", strings.Repeat("Long ", 30)}[i%4], i)
		c.Map.Pages[0].Panels[0].Items[i] = o
	}
	c.Map.Pages[0].Panels = append([]panelT{lines("Read", 3)}, c.Map.Pages[0].Panels...)
	return c
}

func TestTheSearchAtEverySize(t *testing.T) {
	for _, mode := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		for _, typed := range []string{"", "o", "東", strings.Repeat("nothing 東", 10)} {
			c := crowded(70)
			c.Glyphs = mode
			d := dashtest.New(t, c, 120, 40)
			d.Press("/")
			d.Type(typed)
			for _, cols := range []int{1, 39, 40, 41, 60, 80, 113, 200} {
				for _, rows := range []int{1, 9, 10, 11, 16, 17, 24, 60} {
					d.Resize(cols, rows)
					lines := d.Lines()
					if len(lines) != rows {
						t.Fatalf("%q at %dx%d: %d rows", typed, cols, rows, len(lines))
					}
					for _, l := range lines {
						if text.Width(l) != cols {
							t.Fatalf("%q at %dx%d: %q", typed, cols, rows, l)
						}
						if bad := offenders(strings.Map(func(r rune) rune {
							if strings.ContainsRune("東京の写真を保存するé", r) {
								return ' '
							}
							return r
						}, l)); mode == dashygotui.GlyphsTTY && cols >= 40 && rows >= 10 && len(bad) > 0 {
							t.Fatalf("%q at %dx%d draws %v", typed, cols, rows, bad)
						}
					}
					if cols >= 40 && rows >= 10 {
						d.RequireContains("Find", "Esc closes", "of 72")
						if typed == "" && !strings.Contains(d.Screen(), " Back Up 0 ") {
							t.Fatalf("at %dx%d the highlighted entry is not there:\n%s", cols, rows, d.Screen())
						}
					}
				}
			}
		}
	}
}

// BenchmarkFind is what a letter costs in the search among 5,000 rows, with the frame after it.
func BenchmarkFind(b *testing.B) {
	d := dashtest.New(b, crowded(5000), 120, 40)
	d.Press("/")
	for _, letter := range []string{"e", "x", "東"} {
		b.Run(letter, func(b *testing.B) {
			for b.Loop() {
				d.Press(letter)
				_ = d.Raw()
				d.Press("backspace")
				_ = d.Raw()
			}
		})
	}
}
