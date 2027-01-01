package dashygotui_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// room is the state of a dashboard with guests in it, who come and go.
type room struct{ Guests []guest }

type guest struct {
	ID, Name, From string
	Bags           int
	Status         dashygotui.Status
}

type (
	roomCtx    = dashygotui.Context[room]
	roomWidget = dashygotui.Widget[room]
	roomView   = dashygotui.View[room]
	roomPanel  = dashygotui.Panel[room]
	roomKey    = dashygotui.Shortcut[room]
	guests     = dashygotui.Table[room, guest]
	column     = dashygotui.Column[guest]
)

// guestTable is a table of the guests of a room.
func guestTable() guests {
	return guests{
		Rows: func(r room) []guest { return r.Guests },
		Key:  func(g guest) string { return g.ID },
		Columns: []column{
			{Title: "Name", Text: func(g guest) string { return g.Name }},
			{Title: "State", Status: func(g guest) dashygotui.Status { return g.Status }},
			{Title: "Bags", Right: true, Text: func(g guest) string { return strconv.Itoa(g.Bags) }},
			{Title: "From", Text: func(g guest) string { return g.From }},
		},
		Empty: "Nobody is here.",
	}
}

// named are guests with these names, which are their keys as well.
func named(names ...string) []guest {
	out := make([]guest, len(names))
	for i, n := range names {
		out[i] = guest{ID: n, Name: n, From: "from " + n, Bags: i, Status: dashygotui.Status{Tone: dashygotui.ToneGood, Text: "In"}}
	}
	return out
}

// many are n guests, "guest 1" and so on.
func many(n int) []guest {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("guest %d", i+1)
	}
	return named(names...)
}

// inn is a dashboard under test, and the guests that its next poll finds.
type inn struct {
	*dashtest.Driver
	now  []guest
	used bool // the last key has moved the cursor
}

// come polls a room with these guests in it.
func (i *inn) come(gs ...guest) {
	i.now = slices.Clone(gs) // as a poll does
	i.Notify()
}

// newInn is a dashboard with the page p, or with the view v at its start.
func newInn(t testing.TB, c dashygotui.Config[room], cols, rows int, gs ...guest) *inn {
	t.Helper()
	i := &inn{now: gs}
	c.Poll = func(context.Context) (room, error) { return room{Guests: i.now}, nil }
	i.Driver = dashtest.New(t, c, cols, rows)
	return i
}

// inPanels is a dashboard of one page with these panels.
func inPanels(ps ...roomPanel) dashygotui.Config[room] {
	return dashygotui.Config[room]{Map: dashygotui.Map[room]{Pages: []dashygotui.Page[room]{{ID: "main", Title: "Main", Panels: ps}}}}
}

// inView is a dashboard that starts in v.
func inView(v roomView) dashygotui.Config[room] {
	c := inPanels()
	v.ID = "guests"
	if v.Title == "" {
		v.Title = "Guests"
	}
	c.Map.Views, c.StartView = []roomView{v}, []string{"guests"}
	return c
}

// guestPanel is the table as a panel.
func guestPanel(t guests) roomPanel { return roomPanel{Widget: roomWidget{Title: "Guests", Table: t}} }

var pointed = regexp.MustCompile(`│ ❯([ ✗])(.*?)(?:  |│)`)

// on is what the cursor is on: the first column of its row, after a cross when it has gone. It is
// "" when no row is highlighted.
func on(d *dashtest.Driver) string {
	if m := pointed.FindStringSubmatch(d.Screen()); m != nil {
		return strings.TrimSpace(m[1] + strings.TrimSpace(m[2]))
	}
	return ""
}

func TestATableAsAPanelAndAsAView(t *testing.T) {
	t.Parallel()
	gs := named("anna", "ben")
	gs[1].Status = dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Lost"}
	gs[1].Bags = 120
	for name, c := range map[string]dashygotui.Config[room]{"panel": inPanels(guestPanel(guestTable())), "view": inView(roomView{Table: guestTable()})} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := newInn(t, c, 60, 12, gs...)
			d.RequireContains("┐ Guests ┌───┐ [2] ┌", "[↑↓] Move", "[↵] Open",
				"│   Name  State   Bags  From ",
				"│ ❯ anna  ✓ In       0  from anna ",
				"│   ben   ✗ Lost   120  from ben ")
		})
	}
}

// What the author gets wrong is an error at the start that names its place.
func TestATableIsCheckedAtTheStart(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		spoil func(*guests)
		want  string
	}{
		"no rows":              {func(g *guests) { g.Rows = nil }, "the table has no Rows"},
		"no key":               {func(g *guests) { g.Key = nil }, "the table has no Key"},
		"no columns":           {func(g *guests) { g.Columns = nil }, "the table has no Columns"},
		"a column of nothing":  {func(g *guests) { g.Columns[3].Text = nil }, `column 4 ("From") needs either a Text or a Status`},
		"a column of too much": {func(g *guests) { g.Columns[1].Text = g.Columns[0].Text }, `column 2 ("State") needs either a Text or a Status`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := guestTable()
			tt.spoil(&g)
			for place, c := range map[string]dashygotui.Config[room]{"Main > Guests": inPanels(guestPanel(g)), "Map.Views[0]": inView(roomView{Table: g})} {
				if _, err := dashygotui.New(c); err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), place) {
					t.Errorf("%s: error %v, want %q", place, err, tt.want)
				}
			}
		})
	}
	draw := func(*roomCtx, dashygotui.Size) []string { return nil }
	for want, c := range map[string]dashygotui.Config[room]{
		`widget "Guests" sets both Render and Table`: inPanels(roomPanel{Widget: roomWidget{Title: "Guests", Table: guestTable(), Render: draw}}),
		`view "guests" sets both Body and Table`:     inView(roomView{Table: guestTable(), Body: draw}),
		`view "guests" sets Scroll but has no Body`:  inView(roomView{Table: guestTable(), Scroll: true}),
		`widget "Guests": the table is nil`:          inPanels(roomPanel{Widget: roomWidget{Title: "Guests", Table: (*guests)(nil)}}),
		`view "guests": the table is nil`:            inView(roomView{Table: (*guests)(nil)}),
	} {
		if _, err := dashygotui.New(c); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v, want %q", err, want)
		}
	}
}

func TestTheCursorStaysOnItsThing(t *testing.T) {
	t.Parallel()
	was := named("a", "b", "c", "d", "e")
	for _, tt := range []struct {
		name string
		keys []string // from "a"
		then []string // who is there afterwards
		want string
		next string // where Down leads
	}{
		{"one comes above", []string{"down", "down"}, []string{"z", "a", "b", "c", "d", "e"}, "c", "d"},
		{"one goes above", []string{"down", "down"}, []string{"b", "c", "d", "e"}, "c", "d"},
		{"one comes below", []string{"down", "down"}, []string{"a", "b", "c", "x", "d", "e"}, "c", "x"},
		{"one goes below", []string{"down", "down"}, []string{"a", "b", "c", "e"}, "c", "e"},
		{"the order is another", []string{"down"}, []string{"e", "d", "c", "b", "a"}, "b", "a"},
		{"it goes itself", []string{"down", "down"}, []string{"a", "b", "d", "e"}, "✗c", "d"},
		{"it goes, and one comes above", []string{"down", "down"}, []string{"z", "a", "b", "d", "e"}, "✗c", "d"},
		{"it goes with the next one", []string{"down", "down"}, []string{"a", "b", "e"}, "✗c", "e"},
		{"it goes with both beside it", []string{"down", "down"}, []string{"a", "e"}, "✗c", "e"},
		{"it goes with the one above, and two come", []string{"down", "down"}, []string{"y", "z", "a", "d", "e"}, "✗c", "d"},
		{"it goes with the one below, and two come", []string{"down", "down"}, []string{"y", "z", "a", "b", "e"}, "✗c", "e"},
		{"the first goes", []string{"down", "up"}, []string{"b", "c", "d", "e"}, "✗a", "b"},
		{"the last goes", []string{"end"}, []string{"a", "b", "c", "d"}, "✗e", "d"},
		{"the last goes, and two come", []string{"end"}, []string{"y", "z", "a", "b", "c", "d"}, "✗e", "d"},
		{"all go", []string{"down"}, nil, "✗b", "Nobody is here."},
		{"all go but others come", []string{"down"}, []string{"x", "y", "z"}, "✗b", "y"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := newInn(t, inPanels(guestPanel(guestTable())), 60, 16, was...)
			d.Press(tt.keys...)
			d.come(named(tt.then...)...)
			if got := on(d.Driver); got != tt.want {
				t.Fatalf("the cursor is on %q, want %q\n%s", got, tt.want, d.Screen())
			}
			d.Tick() // and it stays there
			if got := on(d.Driver); got != tt.want {
				t.Errorf("a moment later it is on %q", got)
			}
			if d.Press("down"); on(d.Driver) != tt.next {
				t.Errorf("Down leads to %q, want %q\n%s", on(d.Driver), tt.next, d.Screen())
			}
			d.RequireAbsent("✗")
		})
	}
}

// Until the user has moved the first row has the cursor: a list with the newest on top shows that.
func TestAListThatNobodyHasMovedInShowsItsBeginning(t *testing.T) {
	t.Parallel()
	d := newInn(t, inPanels(guestPanel(guestTable())), 60, 12, many(30)...)
	d.come(append(named("new"), many(30)...)...)
	if on(d.Driver) != "new" {
		t.Errorf("the cursor is on %q, want the new one\n%s", on(d.Driver), d.Screen())
	}
	d.Press("enter", "esc") // from now on it is on a thing
	d.come(append(named("newer", "new"), many(30)...)...)
	if on(d.Driver) != "new" {
		t.Errorf("the cursor is on %q, want it still on the one that was opened", on(d.Driver))
	}
}

// Nothing can be done with a thing that has gone, and it is not left behind where nobody is.
func TestTheRowOfAThingThatHasGone(t *testing.T) {
	t.Parallel()
	done := 0
	g := guestTable()
	g.Keys = func(*roomCtx, guest) []roomKey {
		return []roomKey{{Key: "x", Label: "Remove", Do: func(*roomCtx) { done++ }}}
	}
	c := inPanels(guestPanel(g), roomPanel{Title: "Do", Items: []dashygotui.Addon[room]{dashygotui.Option[room]{Label: "It", Do: func(*roomCtx) { done++ }}}})
	c.Map.Pages = append(c.Map.Pages, dashygotui.Page[room]{ID: "other", Title: "Other"})
	gone := func(t *testing.T) *inn {
		t.Helper()
		d := newInn(t, c, 60, 20, named("a", "b", "c")...)
		d.Press("down")
		d.come(named("a", "c")...)
		if on(d.Driver) != "✗b" {
			t.Fatalf("the cursor is on %q", on(d.Driver))
		}
		return d
	}
	d := gone(t)
	d.RequireContains("[2]", "Move")
	d.RequireAbsent("Open")
	d.Press("enter", "enter")
	d.RequireContains("b is not there any more.", "✗b")
	d.Press("x")
	d.RequireAbsent("Remove", "Esc")
	for name, away := range map[string][]string{"another panel": {"right", "left"}, "Up": {"up"}, "Home": {"home"}} {
		d := gone(t)
		d.Press(away...)
		d.RequireAbsent("✗")
		if want := map[bool]string{true: "c", false: "a"}[name == "another panel"]; on(d.Driver) != want {
			t.Errorf("%s: the cursor is on %q, want %q", name, on(d.Driver), want)
		}
	}
	d = gone(t)
	d.come(named("b", "a", "c")...) // it is there again
	if on(d.Driver) != "b" {
		t.Errorf("the cursor is on %q, want b, which is back", on(d.Driver))
	}
	// One that has gone while the user was on another page is no news.
	d.Press("tab")
	d.come(named("a", "c")...)
	d.Press("shift+tab")
	d.RequireAbsent("✗")
	if on(d.Driver) != "a" || done != 0 {
		t.Errorf("the cursor is on %q, and %d things were done", on(d.Driver), done)
	}
}

func TestTwoThingsWithOneKey(t *testing.T) {
	t.Parallel()
	g, done := guestTable(), 0
	g.Keys = func(*roomCtx, guest) []roomKey {
		return []roomKey{{Key: "x", Label: "Remove", Do: func(*roomCtx) { done++ }}}
	}
	gs := named("a", "ben", "c", "ben", "e")
	gs[3].From = "the other town"
	d := newInn(t, inPanels(guestPanel(g)), 70, 16, gs...)
	var way []string
	for range 4 {
		d.Press("down")
		way = append(way, on(d.Driver))
	}
	if got := strings.Join(way, " "); got != "ben c ben e" {
		t.Errorf("Down goes to %s, want every row", got)
	}
	d.Press("up")
	d.come(append(gs, named("z")...)...)
	d.Press("enter", "x")
	d.RequireContains("! Two with this key", "From     the other town", "[Esc] Back") // the one with the cursor
	d.RequireAbsent("Remove")
	if done != 0 {
		t.Error("something was done with one of two that nobody can tell apart")
	}
	d.come(gs[2:]...) // one: nothing is unclear any more
	d.RequireContains("[x] Remove")
}

func TestAnEmptyList(t *testing.T) {
	t.Parallel()
	c := inPanels(guestPanel(guestTable()))
	d := newInn(t, c, 60, 12)
	d.RequireContains("❯ Nobody is here.", "[0]")
	d.RequireAbsent("Name", "Move", "Open")
	before := d.Screen()
	if d.Press("down", "up", "pgdown", "end", "enter"); d.Screen() != before {
		t.Errorf("a key does something in an empty list:\n%s", d.Screen())
	}
	d.come(named("a", "b")...)
	d.Press("down")
	d.come() // the last ones go, and with them that with the cursor
	d.RequireContains("❯✗b", "[0]")
	d.Press("down")
	d.RequireContains("❯ Nobody is here.")
	d.come(named("x", "y")...) // nobody has moved among these
	d.come(named("w", "x", "y")...)
	if on(d.Driver) != "w" {
		t.Errorf("the cursor is on %q, want the first row", on(d.Driver))
	}
	c.Map.Pages[0].Panels[0].Widget.Table = guests{Rows: guestTable().Rows, Key: guestTable().Key, Columns: guestTable().Columns}
	newInn(t, c, 60, 12).RequireContains("There is nothing here.")

	// Before the first poll nobody knows, so nothing is said to be empty.
	c.Poll = func(context.Context) (room, error) { return room{}, errors.New("no answer") }
	dashtest.New(t, c, 60, 12).RequireContains("Not known yet.")
}

// headed is the row with the names of the columns.
func headed(d *dashtest.Driver) string {
	for _, l := range d.Lines() {
		if strings.HasPrefix(l, "│   Name") {
			return strings.Trim(l, "│■ ")
		}
	}
	return ""
}

func TestTheColumnsThatHaveRoom(t *testing.T) {
	t.Parallel()
	gs := many(3)
	gs[0].Name = "a guest whose name is longer than most"
	gs[1].Bags = 1234567
	gs[2].Status.Text = "Asleep since ten"
	gs[2].From = "a town with a long name far from here"
	d := newInn(t, inView(roomView{Table: guestTable()}), 200, 12, gs...)
	for _, tt := range []struct {
		cols  int
		names string
		says  []string
	}{
		{200, "Name State Bags From", []string{gs[0].Name + "  ✓ In", gs[2].From}},
		{100, "Name State Bags From", []string{"a guest whose name is longer than mo…  ✓ In", "✓ Asleep since ten  ", "a town with a long name f… "}},
		{72, "Name State Bags From", []string{"a guest whose name is …  ✓ In", "✓ Asleep since ten  ", "1234567  from guest 2"}},
		{66, "Name State Bags +1", []string{"a guest whose name is longe…  ✓ In", "1234567"}},
		{57, "Name State +2", []string{"a guest whose name is longe…  ✓ In", "✓ Asleep since ten"}},
		{40, "Name +3", []string{"a guest whose name is longer t…"}},
	} {
		d.Resize(tt.cols, 12)
		if got := strings.Join(strings.Fields(headed(d.Driver)), " "); got != tt.names {
			t.Errorf("at %d the columns are %q, want %q\n%s", tt.cols, got, tt.names, d.Screen())
		}
		d.RequireContains(tt.says...)
	}
}

// A column for the opened thing takes no room in the table, and nobody is told that it is missing.
func TestAColumnForTheOpenedThing(t *testing.T) {
	t.Parallel()
	table := guestTable()
	table.Columns[3].Opened = true // From
	gs := many(3)
	gs[0].Name = "a guest whose name is longer than most"
	gs[1].From = "Utrecht"
	d := newInn(t, inView(roomView{Table: table}), 66, 20, gs...)
	if got := strings.Join(strings.Fields(headed(d.Driver)), " "); got != "Name State Bags" {
		t.Errorf("the columns are %q\n%s", got, d.Screen())
	}
	d.RequireContains(gs[0].Name) // with that column there is no room for all of it
	d.Press("/")
	d.Type("utrecht")
	d.RequireContains("guest 2")
	d.RequireAbsent("guest 3")
	d.Press("enter")
	d.RequireContains("From", "Utrecht")

	table.Columns[0].Opened = true
	if _, err := dashygotui.New(inView(roomView{Table: table})); err == nil || !strings.Contains(err.Error(), "the first column names the thing") {
		t.Errorf("New = %v, want a complaint about the first column", err)
	}
}

// A column does not become narrower when what was wide has gone, but when the user has been away:
// a dashboard runs for weeks, and a long word that was there once is no reason to leave others out.
func TestTheColumnsDoNotJump(t *testing.T) {
	t.Parallel()
	c := inPanels(guestPanel(guestTable()))
	c.Map.Pages = append(c.Map.Pages, dashygotui.Page[room]{Title: "Other"})
	c.Map.Views = []roomView{{ID: "over", Title: "Over", Body: func(*roomCtx, dashygotui.Size) []string { return nil }}}
	c.Map.Shortcuts = []roomKey{{Key: "o", Opens: "over"}, {Key: "p", Modal: func(*roomCtx) dashygotui.Modal[room] { return &modal.Notice[room]{Title: "Over"} }}}
	gs := many(300)
	d := newInn(t, c, 100, 14, gs...)
	narrow := headed(d.Driver)
	gs = many(300)
	gs[150].Name = "a guest with a long name" // far from what is on screen
	d.come(gs...)
	wide := headed(d.Driver)
	d.come(many(300)...)
	d.Press("p", "esc") // a pop-up covers it only
	if got := headed(d.Driver); got != wide || wide == narrow {
		t.Errorf("the columns were\n%s\nthen\n%s\nand are\n%s", narrow, wide, got)
	}
	for _, away := range [][]string{{"tab", "shift+tab"}, {"o", "esc"}} {
		d.come(gs...)
		d.come(many(300)...)
		d.Press(away...)
		if got := headed(d.Driver); got != narrow {
			t.Errorf("%v: the columns are\n%s\nwant\n%s", away, got, narrow)
		}
	}
	d.come(gs...) // who comes back finds them as wide as they have to be now
	d.Press("tab", "shift+tab")
	if got := headed(d.Driver); got != wide {
		t.Errorf("the columns are\n%s\nwant\n%s", got, wide)
	}
}

// A long state leaves room for the others: it is cut short, with its mark and 20 cells at least. A
// number is whole or not there.
func TestALongStateIsCutShort(t *testing.T) {
	t.Parallel()
	gs := named("a", "b")
	gs[1].Status = dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Stopped with code 137 after it had used all of the memory there is"}
	gs[1].Bags = 123456789012
	d := newInn(t, inView(roomView{Table: guestTable()}), 200, 12, gs...)
	for _, tt := range []struct {
		cols  int
		names string
		says  string
	}{
		{200, "Name State Bags From", gs[1].Status.Text + "  123456789012  from b"},
		{80, "Name State Bags From", "✗ Stopped with code 137 after it had used all…  123456789012  from b"},
		{54, "Name State Bags From", "✗ Stopped with code…  123456789012  from b"},
		{53, "Name State Bags +1", "…  123456789012"},
		{40, "Name State +2", "✗ Stopped with code"},
	} {
		d.Resize(tt.cols, 12)
		if got := strings.Join(strings.Fields(headed(d.Driver)), " "); got != tt.names {
			t.Errorf("at %d the columns are %q, want %q\n%s", tt.cols, got, tt.names, d.Screen())
		}
		d.RequireContains(tt.says)
	}
	d.Press("down", "enter") // all of it is in the pop-up
	d.Resize(200, 12)
	d.RequireContains("State    ✗ Stopped with code 137 after it had used all of the memory ", "         there is ")
}

// A thing may have a name that would do something to the terminal, or one of several lines.
func TestValuesThatAreNotPlain(t *testing.T) {
	t.Parallel()
	gs := named("a", "b", "c")
	gs[0].Name = "\x1b[31mred\x1b[0m\x1b]0;title\x07 one\ttwo\rthree\u009b1m"
	gs[1].Name, gs[1].From = "漢字の名前", "line one\r\nline two\n\ncaf\xe9 four"
	gs[1].Status.Text = "up\x1b[2J\nand away"
	gs[2].Name = "photo\u202egpj.exe"
	d := newInn(t, inView(roomView{Table: guestTable()}), 80, 16, gs...)
	d.RequireContains("❯ red one two three 1m  ✓ In", "  漢字の名前            ✓ up and away", "line one line two caf? four", "  photogpj.exe  ")
	if raw := d.Raw(); strings.Contains(raw, "\x1b[2J") || strings.Contains(raw, "\x1b]0") || strings.Contains(raw, "\u009b") {
		t.Errorf("an escape sequence of a value is on the screen: %q", raw)
	}
	d.Press("down", "enter")
	d.RequireContains("┐ 漢字の名前 ┌", "State    ✓ up ", "         and away ", "From     line one  ", "         line two  ", "         caf? four")
}

// The pop-up has all of a thing, also what had no column, as it is now.
func TestThePopUpOfAThing(t *testing.T) {
	t.Parallel()
	gs := many(5)
	gs[1].Name = "a guest whose name does not fit in one line of a terminal of forty columns"
	d := newInn(t, inPanels(guestPanel(guestTable())), 40, 16, gs...)
	d.RequireAbsent("Bags")
	d.Press("down", "enter")
	d.RequireContains("Name     a guest whose name does │", "         not fit in one line of ", "State    ✓ In", "Bags     1", "From     from guest 2", "[Esc] Back")
	gs[1].Bags, gs[1].Status = 77, dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "Leaving"}
	d.come(gs...)
	d.RequireContains("State    ! Leaving", "Bags     77")

	// Without keys of its own it is only to be read, so Enter closes it: not the one that
	// opened it, held down.
	d.Advance(100 * time.Millisecond)
	d.Press("enter")
	d.RequireContains("Bags     77", "One moment")
	d.Advance(time.Second)
	d.Press("enter")
	d.RequireAbsent("Bags")
	if !strings.HasPrefix(on(d.Driver), "a guest whose") {
		t.Errorf("the cursor is on %q", on(d.Driver))
	}

	// What is longer than the terminal is high scrolls.
	gs[1].From = strings.Repeat("far away ", 60) + "and beyond"
	d.come(gs...)
	d.Press("enter")
	d.RequireContains("[↑↓] Scroll [Esc] Back", "■")
	d.RequireAbsent("beyond")
	d.Press("end")
	d.RequireContains("and beyond")
}

// keyed is a table whose guests can be sent away, after a question, and woken up or put to bed.
func keyed(did *[]string) guests {
	g := guestTable()
	do := func(what string, g guest) func(*roomCtx) {
		return func(*roomCtx) { *did = append(*did, what+" "+g.ID+" "+g.From) }
	}
	g.Keys = func(_ *roomCtx, g guest) []roomKey {
		sleep := roomKey{Key: "s", Label: "Put to Bed", Do: do("bed", g)}
		if g.Status.Text == "Asleep" {
			sleep = roomKey{Key: "s", Label: "Wake Up", Do: do("wake", g)}
		}
		ask := func(c *roomCtx) dashygotui.Modal[room] { return &modal.Confirm[room]{Title: "Really?"} }
		return []roomKey{
			{Key: "x", Label: "Send Away", Tone: dashygotui.ToneDanger, Ask: ask, Do: do("away", g)},
			{Key: "B", Label: "Bed?", Ask: ask, Run: func(c *roomCtx) tea.Cmd { sleep.Do(c); return nil }}, sleep,
			{Key: "x", Label: "Twice", Do: do("twice", g)}, {Key: "down", Label: "Down", Do: do("down", g)}, {Key: "esc", Label: "Esc", Do: do("esc", g)},
		}
	}
	return g
}

func TestWhatCanBeDoneWithAThing(t *testing.T) {
	t.Parallel()
	var did []string
	c := inPanels(guestPanel(keyed(&did)))
	c.Map.Shortcuts = []roomKey{{Key: "x", Label: "Stop", Do: func(*roomCtx) { did = append(did, "THE PAGE") }}}
	asleep := func(gs []guest) []guest {
		gs[1].Status.Text = "Asleep"
		return gs
	}
	for _, tt := range []struct {
		name string
		keys []string // in the pop-up of b
		then []guest  // who is there after that
		more []string
		want string
		says string
	}{
		{"a key", []string{"s"}, nil, nil, "bed b from b", "[s] Put to Bed"},
		{"a capital means the same", []string{"S"}, nil, nil, "bed b from b", ""},
		{"a question", []string{"x"}, nil, []string{"enter"}, "away b from b", "Send Away"},
		{"no", []string{"x"}, nil, []string{"n"}, "", "[x] Send Away"},
		{"it goes meanwhile", []string{"x"}, named("a", "c"), []string{"enter"}, "", "b is not there any more."},
		{"it goes, and the key comes then", nil, named("a", "c"), []string{"x", "s", "enter"}, "", "❯✗b"},
		{"it is another one meanwhile", []string{"x"}, []guest{{ID: "b", Name: "b", From: "elsewhere"}}, []string{"enter"}, "away b elsewhere", ""},
		{"the key means something else now", nil, asleep(named("a", "b")), []string{"s"}, "wake b from b", "[s] Wake Up"},
		{"keys that every pop-up has", []string{"down"}, nil, nil, "", "[x] Send Away [b] Bed? [s] Put to Bed [Esc] Back"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			did = nil
			d := newInn(t, c, 80, 20, named("a", "b", "c")...)
			d.Press("down", "enter")
			d.Press(tt.keys...)
			if tt.then != nil {
				d.come(tt.then...)
			}
			d.Press(tt.more...)
			if got := strings.Join(did, ", "); got != tt.want {
				t.Errorf("did %q, want %q", got, tt.want)
			}
			d.RequireContains(tt.says)
			d.RequireAbsent("Twice", "] Down", "] Esc")
		})
	}
}

// What can be done with a thing may depend on the state as well.
func TestWhatCanBeDoneNow(t *testing.T) {
	t.Parallel()
	g := guestTable()
	g.Keys = func(c *roomCtx, g guest) []roomKey {
		if len(c.State().Guests) == 1 {
			return nil // somebody has to stay
		}
		return []roomKey{{Key: "x", Label: "Send " + g.Name + " Away", Do: func(*roomCtx) {}}}
	}
	d := newInn(t, inPanels(guestPanel(g)), 80, 20, named("a", "b")...)
	d.Press("enter")
	d.RequireContains("[x] Send a Away")
	d.come(named("a")...)
	d.RequireAbsent("[x]")
	d.RequireContains("Name     a")
}

// When a question about one thing is answered, and its key has come to mean another, nothing is done.
func TestAQuestionAnsweredTooLate(t *testing.T) {
	t.Parallel()
	did := 0
	g := guestTable()
	g.Keys = func(_ *roomCtx, g guest) []roomKey {
		return []roomKey{{Key: "s", Label: map[bool]string{true: "Wake Up", false: "Put to Bed"}[g.Status.Text == "Asleep"], Do: func(*roomCtx) { did++ },
			Ask: func(*roomCtx) dashygotui.Modal[room] { return &modal.Confirm[room]{Title: "Really?"} }}}
	}
	gs := named("a")
	d := newInn(t, inPanels(guestPanel(g)), 80, 20, gs...)
	d.Press("enter", "s")
	gs[0].Status.Text = "Asleep"
	d.come(gs...)
	d.Press("enter")
	d.RequireContains("Nothing was done: a has changed meanwhile.", "[s] Wake Up")
	if did != 0 {
		t.Error("the guest was woken up by somebody who wanted to put them to bed")
	}
}

// A task goes on while its key is pressed again or held down, and is not started twice. When it has
// taken the thing away, the pop-up closes once the user has left the keys alone.
func TestATaskForAThing(t *testing.T) {
	t.Parallel()
	var d *inn
	started, meanwhile := 0, []string(nil)
	g := guestTable()
	g.Keys = func(_ *roomCtx, g guest) []roomKey {
		return []roomKey{{Key: "x", Label: "Send Away", Run: func(c *roomCtx) tea.Cmd {
			return c.RunTask("away", "Sending "+g.Name+" away...", func(context.Context) (string, error) {
				if started++; started == 1 {
					d.Press("x", "x")
					d.Press(meanwhile...)
					d.RequireContains("Send Away is still running.")
				}
				d.now = named("a")
				return g.Name + " has left.", nil
			})
		}}}
	}
	d = newInn(t, inPanels(guestPanel(g)), 80, 20, named("a", "b")...)
	d.Press("down", "enter", "x")
	if started != 1 {
		t.Errorf("it was started %d times, want once", started)
	}
	d.RequireContains("✓ b has left.", "✗ Gone", "[Esc] Back") // not from under their hands
	d.Advance(500 * time.Millisecond)
	d.RequireContains("✗ Gone")
	d.Advance(time.Second)
	d.RequireAbsent("Gone")
	d.RequireContains("❯✗b")

	started, meanwhile = 0, []string{"esc", "enter", "x"} // in a pop-up opened anew as well
	d = newInn(t, inPanels(guestPanel(g)), 80, 20, named("a", "b")...)
	d.Press("down", "enter", "x")
	if started != 1 {
		t.Errorf("opened anew, it was started %d times, want once", started)
	}

	d = newInn(t, inPanels(guestPanel(g)), 80, 20, named("a", "b")...)
	d.Press("down", "enter")
	d.come(named("a")...) // it goes by itself: the pop-up stays, to say so
	d.Advance(time.Minute)
	d.RequireContains("✗ Gone")
	d.Press("x")
	d.RequireContains("b is not there any more.")
	d.Press("enter")
	d.RequireAbsent("Gone")
}

// What is under way for a thing is so in one table: it does not hold a thing of another one that has
// the same key. In its own it is not begun again, whatever else comes on screen meanwhile and
// whatever the thing is called by then.
func TestATaskIsForAThingOfOneTable(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		keys []string
		want string
	}{
		"another table":       {[]string{"esc", "right", "enter", "x"}, "Users Groups"},
		"on another tab":      {[]string{"esc", "tab", "enter", "x"}, "Users Others"},
		"in a view":           {[]string{"esc", "ctrl+o", "enter", "x"}, "Users Guests"},
		"a view comes under":  {[]string{"ctrl+o", "x"}, "Users"},
		"another tab does":    {[]string{"ctrl+t", "x"}, "Users"},
		"opened again":        {[]string{"esc", "tab", "shift+tab", "enter", "x"}, "Users"},
		"it has another name": {[]string{"news", "x"}, "Users"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var d *inn
			var began []string
			table := func(what string) guests {
				g := guestTable()
				g.Keys = func(*roomCtx, guest) []roomKey {
					return []roomKey{{Key: "x", Label: "Remove", Run: func(c *roomCtx) tea.Cmd {
						return c.RunTask("remove "+what, "Removing...", func(context.Context) (string, error) {
							if began = append(began, what); len(began) > 1 {
								return "", nil
							}
							for _, key := range tt.keys {
								if key == "news" {
									d.come(guest{ID: "admin", Name: "Renamed"})
								} else {
									d.Press(key)
								}
							}
							return "", nil
						})
					}}}
				}
				return g
			}
			panelOf := func(what string) roomPanel { return roomPanel{Widget: roomWidget{Title: what, Table: table(what)}} }
			c := inPanels(panelOf("Users"), panelOf("Groups"))
			c.Map.Pages = append(c.Map.Pages, dashygotui.Page[room]{ID: "others", Title: "Others", Panels: []roomPanel{panelOf("Others")}})
			c.Map.Views = []roomView{{ID: "guests", Title: "Guests", Table: table("Guests")}}
			c.Map.Shortcuts = []roomKey{{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Opens: "guests"},
				{Key: "ctrl+t", Scope: dashygotui.ScopeEverywhere, Do: func(c *roomCtx) { c.GotoPage("others") }}}
			d = newInn(t, c, 80, 30, guest{ID: "admin", Name: "admin"})
			d.Press("enter", "x")
			if got := strings.Join(began, " "); got != tt.want {
				t.Errorf("began for %q, want %q", got, tt.want)
			}
		})
	}
}

// The user knows of what they have started for a thing, with a message or without one: who leaves is
// asked, and the title of the terminal names it.
func TestLeavingDuringATaskForAThing(t *testing.T) {
	t.Parallel()
	for _, pending := range []string{"", "Removing..."} {
		var d *inn
		g := guestTable()
		g.Keys = func(*roomCtx, guest) []roomKey {
			ask := func(*roomCtx) dashygotui.Modal[room] { return &modal.Confirm[room]{Title: "Really?"} }
			return []roomKey{{Key: "x", Label: "Remove", Ask: ask, Run: func(c *roomCtx) tea.Cmd {
				return c.RunTask("remove", pending, func(context.Context) (string, error) {
					d.Advance(5 * time.Second)
					if title := d.Model().View().WindowTitle; title != "Working: Remove ben - Dashboard" {
						t.Errorf("the title is %q", title)
					}
					d.Press("esc", "q")
					d.RequireContains("Still Running", "│ Remove ben  ", "Leaving now cancels it.")
					d.Press("enter")
					if d.Quit() {
						t.Error("it was stopped halfway")
					}
					return "", nil
				})
			}}}
		}
		d = newInn(t, inPanels(guestPanel(g)), 80, 24, named("anna", "ben")...)
		d.Press("down", "enter", "x", "enter")
		if !d.Quit() {
			t.Errorf("%q: it has not left when that was done:\n%s", pending, d.Screen())
		}
	}
}

// The pop-up of a thing that was removed closes by itself. A key that comes right after that was
// meant for it, and does nothing on the page.
func TestAKeyForAPopUpThatHasJustClosed(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		after time.Duration
		key   string
		ran   int
		quit  bool
	}{
		"the same key":    {100 * time.Millisecond, "x", 0, false},
		"a way out":       {600 * time.Millisecond, "q", 0, false},
		"later":           {700 * time.Millisecond, "x", 1, false},
		"q, later":        {time.Second, "q", 0, true},
		"from everywhere": {100 * time.Millisecond, "ctrl+c", 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ran := 0
			g := guestTable()
			g.Keys = func(*roomCtx, guest) []roomKey {
				return []roomKey{{Key: "x", Label: "Remove", Run: func(c *roomCtx) tea.Cmd {
					return c.RunTask("remove", "", func(context.Context) (string, error) { return "", nil })
				}}}
			}
			c := inPanels(guestPanel(g))
			c.Map.Shortcuts = []roomKey{{Key: "x", Label: "Stop the Server", Do: func(*roomCtx) { ran++ }}}
			d := newInn(t, c, 80, 24, named("a", "b")...)
			d.Press("enter", "x")
			d.Advance(3 * time.Second)
			d.come(named("b")...)
			d.Tick()
			d.RequireAbsent("Gone")
			d.Advance(tt.after)
			d.Press(tt.key)
			if ran != tt.ran || d.Quit() != tt.quit {
				t.Errorf("the page has run %d times and quit = %v, want %d and %v", ran, d.Quit(), tt.ran, tt.quit)
			}
			if tt.ran == 0 && !tt.quit {
				d.RequireContains("One moment: a pop-up has just closed.")
			}
		})
	}
}

// A key that opens a view closes the pop-up, and one that opens another pop-up stays beneath it.
func TestAKeyThatOpensSomething(t *testing.T) {
	t.Parallel()
	g := guestTable()
	g.Keys = func(_ *roomCtx, g guest) []roomKey {
		return []roomKey{{Key: "l", Label: "Letters", Opens: "letters"}, {Key: "m", Label: "More", Modal: func(*roomCtx) dashygotui.Modal[room] {
			return &modal.Notice[room]{Title: "More of " + g.Name}
		}}}
	}
	c := inPanels(guestPanel(g))
	c.Map.Views = []roomView{{ID: "letters", Title: "Letters", Body: func(*roomCtx, dashygotui.Size) []string { return []string{"Dear"} }}}
	d := newInn(t, c, 80, 20, named("a")...)
	d.Press("enter", "m")
	d.RequireContains("More of a")
	d.Press("esc")
	d.RequireContains("[l] Letters")
	d.Press("l")
	d.RequireContains("Dear")
	d.Press("esc")
	d.RequireAbsent("[l]")
}

func TestFindingInAViewThatIsATable(t *testing.T) {
	t.Parallel()
	gs := named("anna", "ben", "reuben", "carla", "Zoé")
	gs[3].From = "ben's town"
	d := newInn(t, inView(roomView{Table: guestTable()}), 80, 14, gs...)
	shows := func(what, cursor string, names ...string) {
		t.Helper()
		var got []string
		for _, g := range gs {
			if regexp.MustCompile(`│ [ ❯][ ✗]` + g.Name + ` `).MatchString(d.Screen()) {
				got = append(got, g.Name)
			}
		}
		if !slices.Equal(got, names) || on(d.Driver) != cursor {
			t.Fatalf("%s shows %v with the cursor on %q, want %v and %q\n%s", what, got, on(d.Driver), names, cursor, d.Screen())
		}
	}
	d.RequireContains("[/] Find here", "[Esc/b/q] Back")
	d.Press("/")
	d.Type("BEN")
	shows("ben", "ben", "ben", "reuben", "carla") // that which fits best has the cursor, and the order is theirs
	d.RequireContains("/BEN_", "3 of 5", "[Esc] Show all")
	d.RequireAbsent("Back", "Find here")
	d.Type(" town")
	shows("words in any column", "carla", "carla")
	d.Press("ctrl+w", "tab") // are no text, and no reason to stop
	d.Type("qb")             // are text
	d.RequireContains(`Nothing here has "BEN townqb" in it.`)
	d.Press("backspace", "backspace", "enter") // Enter opens at once
	d.RequireContains("Name     carla")
	d.Press("esc", "down", "up")
	d.RequireContains("/BEN town  1 of 5")

	// A thing that has the words no more is not taken from under the cursor, and one that has
	// gone is crossed out here as well.
	gs[3].From = "nowhere"
	d.come(gs...)
	shows("a change", "carla", "carla")
	d.come(gs[:3]...)
	if on(d.Driver) != "✗carla" {
		t.Errorf("the cursor is on %q", on(d.Driver))
	}
	d.come(gs...)
	d.Press("esc") // shows all, and only then leads back
	shows("Esc", "carla", "anna", "ben", "reuben", "carla", "Zoé")
	d.Press("/")
	d.Type("zoe")
	shows("without the accent", "Zoé", "Zoé")
	d.Press("down", "b") // b is a key again
	shows("Back", "Zoé", "anna", "ben", "reuben", "carla", "Zoé")
	d.Press("esc")
	d.RequireAbsent("Name")

	// Opened again it starts afresh.
	c := inView(roomView{Table: guestTable()})
	c.Map.Shortcuts = []roomKey{{Key: "g", Opens: "guests"}}
	d = newInn(t, c, 80, 14, gs...)
	d.Press("/")
	d.Type("ben")
	d.Press("down", "q", "g")
	shows("the view opened again", "anna", "anna", "ben", "reuben", "carla", "Zoé")
}

// What is pasted meanwhile is typed, in one line. Otherwise a paste does nothing.
func TestPastingWhileATableIsSearched(t *testing.T) {
	t.Parallel()
	d := newInn(t, inView(roomView{Table: guestTable()}), 80, 14, named("anna", "ben", "reuben")...)
	paste := func(text string) { d.Send(tea.PasteMsg{Content: text}) }
	before := d.Screen()
	paste("ben\n")
	d.Press("/")
	paste("reu\nben\r\n")
	d.RequireContains("/reu ben_  1 of 3")
	if on(d.Driver) != "reuben" {
		t.Errorf("the cursor is on %q", on(d.Driver))
	}
	d.Press("enter")
	d.RequireContains("Name     reuben")
	paste("x") // the pop-up is over it
	d.Press("esc")
	paste("x") // Enter has ended the typing
	d.RequireContains("/reu ben  1 of 3")
	d.Press("esc", "home")
	if d.Screen() != before {
		t.Errorf("before the search a paste changed\n%s\nto\n%s", before, d.Screen())
	}
}

// The application keeps the key that finds, and the footer then does not promise it.
func TestTheKeyThatFindsGivesWay(t *testing.T) {
	t.Parallel()
	took := 0
	own := func(_ *roomCtx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
		if msg.String() == "/" {
			took++
		}
		return nil, msg.String() == "/"
	}
	everywhere := inView(roomView{Table: guestTable()})
	everywhere.Map.Shortcuts = []roomKey{{Key: "/", Label: "Mine", Scope: dashygotui.ScopeEverywhere, Do: func(*roomCtx) { took++ }}}
	for name, c := range map[string]dashygotui.Config[room]{
		"a shortcut": everywhere,
		"the view":   inView(roomView{Table: guestTable(), Keys: own, Hints: func(*roomCtx) []dashygotui.Hint { return []dashygotui.Hint{{Key: "/", Label: "Mine"}} }}),
		"a panel":    inPanels(guestPanel(guestTable())), // where it is not the table's
	} {
		took = 0
		d := newInn(t, c, 80, 14, many(5)...)
		d.Press("/")
		d.RequireAbsent("Find here", "/_", "Show all")
		if want := map[bool]int{true: 0, false: 1}[name == "a panel"]; took != want {
			t.Errorf("%s has got the key %d times, want %d", name, took, want)
		}
	}
	// What is typed is not for the view's own keys.
	c := inView(roomView{Table: guestTable(), Keys: func(_ *roomCtx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
		took++
		return nil, msg.String() == "g"
	}})
	d := newInn(t, c, 80, 14, many(5)...)
	d.Press("/")
	took = 0
	d.Type("g")
	d.RequireContains("/g_")
	if took != 0 {
		t.Error("the view has got a letter that was typed")
	}
}

// A view that is a table is searched itself, and everything that names the key says so, however few
// things there are. In a panel the key is for the whole dashboard.
func TestWhatTheKeyThatFindsIsForWhereATableIs(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 1, 5} {
		d := newInn(t, inView(roomView{Table: guestTable()}), 80, 24, many(n)...)
		d.RequireContains("[/] Find here")
		d.Press("?")
		d.RequireContains("find in the list")
		d.RequireAbsent("find by name")
		d.Press("/") // the help makes way for what it has just named
		d.RequireAbsent("Help: ", "┐ Find ┌")
		d.RequireContains("/_  ", "[Esc] Show all")
		d.Press("esc")
		d.RequireContains("[/] Find here")
	}
	d := newInn(t, inPanels(guestPanel(guestTable())), 80, 24, many(5)...)
	d.RequireContains("[/] Find ")
	d.Press("down", "/")
	d.RequireContains("┐ Find ┌", "❯  Guests") // from where the user is
	d.Press("enter")
	if on(d.Driver) != many(5)[1].Name {
		t.Errorf("going to the table has moved its cursor to %q", on(d.Driver))
	}
}

// The help says what the thing with the cursor is and what Enter does with it, and which keys work.
func TestTheHelpOfATable(t *testing.T) {
	t.Parallel()
	still := roomPanel{Widget: roomWidget{Title: "Garden", Render: func(*roomCtx, dashygotui.Size) []string { return []string{"grass"} }}}
	var did []string
	panels := inPanels(guestPanel(guestTable()), still)
	able := inPanels(guestPanel(keyed(&did)), still)
	view := inView(roomView{Table: guestTable()})
	placed := inPanels(roomPanel{Title: "Lists", Items: []dashygotui.Addon[room]{
		roomView{ID: "guests", Title: "Guests", Table: guestTable(), Row: dashygotui.Option[room]{Help: "Who is in the house tonight."}}}})
	placed.StartView = []string{"guests"}
	gone := named("a")
	for _, tt := range []struct {
		name   string
		cfg    dashygotui.Config[room]
		keys   []string
		then   []guest
		want   []string
		absent []string
	}{
		{"a panel", panels, []string{"down"}, nil, []string{"b ", "Enter shows every detail.", "open the row", "top, bottom"}, []string{"find in the list"}},
		{"with keys", able, nil, nil, []string{"Enter shows every detail, and what you can do."}, nil},
		{"it has gone", panels, []string{"down"}, gone, []string{"b is not there any more."}, []string{"open the row", "Enter shows"}},
		{"nobody", panels, nil, []guest{}, []string{"Nobody is here."}, []string{"open the row", " move "}},
		{"a view", view, nil, nil, []string{"Help: Guests", "find in the list", "Enter shows every detail."}, []string{"next panel"}},
		{"its row says what it is for", placed, nil, nil, []string{"Who is in the house tonight."}, nil},
		{"found", view, []string{"/", "b", "down"}, nil, []string{"show all"}, []string{"find in the list"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := newInn(t, tt.cfg, 80, 30, named("a", "b", "c")...)
			d.Press(tt.keys...)
			if tt.then != nil {
				d.come(tt.then...)
			}
			d.Press("?")
			d.RequireContains(append(tt.want, "┐ Help: ")...)
			d.RequireAbsent(append(tt.absent, "only to read", "Nothing can be opened")...)
		})
	}
}

// While something is typed "?" is text, so the footer offers the other key for the help.
func TestTheHelpWhileATableIsSearched(t *testing.T) {
	t.Parallel()
	d := newInn(t, inView(roomView{Table: guestTable()}), 80, 24, named("a", "b")...)
	d.RequireContains("[?] Help", "[/] Find here")
	d.Press("/", "?")
	d.RequireContains("/?_", "[F1] Help", "[Esc] Show all")
	d.RequireAbsent("[?]")
	d.Send(tea.KeyPressMsg{Code: tea.KeyF1})
	d.RequireContains("┐ Help: Guests")
	d.Press("esc")
	d.Type("a")
	d.RequireContains("/?a_")

	c := inView(roomView{Table: guestTable()})
	c.Keys = dashygotui.KeyMap{Find: key.NewBinding(key.WithKeys("f"))}
	d = newInn(t, c, 80, 24, named("a", "b")...)
	d.RequireContains("[f] Find here")
	d.Press("/")
	d.RequireAbsent("Show all")
	d.Press("f", "f")
	d.RequireContains("/f_")
}

func TestATableAmongPanels(t *testing.T) {
	t.Parallel()
	fields := func(*roomCtx) []panel.Field {
		return []panel.Field{{Label: "Rooms", Value: "12"}, {Label: "Beds", Value: "30"}, {Label: "Keys", Value: "9"}}
	}
	still := roomPanel{Widget: roomWidget{Title: "Garden", MinHeight: 12, Render: func(*roomCtx, dashygotui.Size) []string { return []string{"grass"} }}}
	opened := 0
	do := roomPanel{Title: "Do", Items: []dashygotui.Addon[room]{dashygotui.Option[room]{Label: "It", Do: func(*roomCtx) { opened++ }}}}
	c := inPanels(roomPanel{Widget: roomWidget{Title: "Guests", Subtitle: "tonight", Fields: fields, Table: guestTable(),
		Badge: func(c *roomCtx) string { return c.Badge("full") }}}, still, do, still)
	d := newInn(t, c, 60, 20, many(30)...)
	d.RequireContains("┐ Guests ┌───┐ [full] ┌", "│ Rooms    12", "│ Keys     9", "❯ guest 1 ", "┘ tonight └", "rows 1-10 of 30", "■", "3 more: Garden, Do, Garden")
	step := func(key, cursor, says string) {
		t.Helper()
		d.Press(key)
		if on(d.Driver) != cursor || !d.Contains(says) {
			t.Fatalf("%s leads to %q, want %q and %q\n%s", key, on(d.Driver), cursor, says, d.Screen())
		}
	}
	step("up", "guest 1", "rows 1-10 of 30") // a table has ends
	step("pgdown", "guest 10", "rows 5-14 of 30")
	step("pgdown", "guest 19", "rows 14-23 of 30")
	step("pgdown", "guest 28", "rows 21-30 of 30")
	step("pgdown", "[1] It", "Garden") // every row was on screen, so it goes on
	step("pgup", "guest 28", "rows 21-30 of 30")
	step("end", "guest 30", "rows 21-30 of 30")
	step("down", "guest 30", "rows 21-30 of 30")
	step("home", "guest 1", "rows 1-10 of 30")
	step("right", "[1] It", "Do")
	step("enter", "[1] It", "Do")
	step("left", "guest 1", "rows 1-10 of 30")
	if opened != 1 {
		t.Errorf("the row beside the table was run %d times", opened)
	}
	// Where the fields have no room they say so, and the table keeps two rows.
	d.Resize(40, 10)
	d.RequireContains("Rooms    12", "+2 │", "❯ guest 1", "  guest 2", "of 30")
	d.RequireAbsent("Beds", "Keys")
	// A table is not beside another panel where it would have less than 60 columns.
	for cols, want := range map[int]string{120: "", 121: "┐ Garden ┌"} {
		d = newInn(t, inPanels(guestPanel(guestTable()), still), cols, 30, many(3)...)
		if first := d.Lines()[2]; strings.Contains(first, "Garden") != (want != "") {
			t.Errorf("at %d columns the first panels are %s", cols, first)
		}
	}
}

// Whatever happens, at any size and with any symbols: the frame is whole, at most one row is
// highlighted, no number is cut, and only a key moves the cursor to another thing.
func TestATableWhateverHappens(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(7, 21))
	sizes := [][2]int{{40, 10}, {41, 11}, {60, 15}, {80, 24}, {120, 40}, {200, 60}}
	odd := []string{"", "漢字漢字漢字漢字漢字", "\x1b[31mred\x1b[0m", "two\nlines", strings.Repeat("long ", 40), "tab\there", "é\u0301 \U0001F468\u200d\U0001F469"}
	for n := range 12 {
		g := guestTable()
		g.Keys = func(*roomCtx, guest) []roomKey { return []roomKey{{Key: "x", Label: "Remove", Do: func(*roomCtx) {}}} }
		fresh := g.Rows
		if n%3 == 0 { // a new list on every call
			g.Rows = func(r room) []guest { return slices.Clone(fresh(r)) }
		}
		c := inView(roomView{Table: g})
		if n%2 == 0 {
			c = inPanels(guestPanel(g), roomPanel{Widget: roomWidget{Title: "Second", Table: g}}, roomPanel{Widget: roomWidget{Title: "Third", Table: g}})
		}
		if n%4 > 1 {
			c.Glyphs = dashygotui.GlyphsTTY
		}
		gs := many(r.IntN(40))
		d := newInn(t, c, 80, 24, gs...)
		check := func(what string) {
			t.Helper()
			cols, rows := d.Size()
			ls := d.Lines()
			if len(ls) != rows || slices.ContainsFunc(ls, func(l string) bool { return text.Width(l) != cols }) {
				t.Fatalf("case %d: the frame is not %dx%d after %s\n%s", n, cols, rows, what, strings.Join(ls, "\n"))
			}
			most := 1
			if d.Contains("─┐ Find ┌") { // the box of the search has a row of its own
				most = 2
			}
			if marked := len(regexp.MustCompile(`│ [❯>][ ✗x]`).FindAllString(strings.Join(ls, "\n"), -1)); marked > most {
				t.Fatalf("case %d: %d rows are highlighted after %s\n%s", n, marked, what, strings.Join(ls, "\n"))
			}
		}
		for range 50 {
			switch r.IntN(5) {
			case 0:
				s := sizes[r.IntN(len(sizes))]
				d.Resize(s[0], s[1])
				check("a resize")
			case 1, 2:
				was := on(d.Driver)
				for range r.IntN(4) {
					if len(gs) > 0 && r.IntN(2) == 0 {
						i := r.IntN(len(gs))
						gs = slices.Delete(slices.Clone(gs), i, i+1)
					} else {
						id := fmt.Sprintf("n%d", r.IntN(1e6))
						gs = slices.Insert(slices.Clone(gs), r.IntN(len(gs)+1), guest{ID: id, Name: id + odd[r.IntN(len(odd))], From: odd[r.IntN(len(odd))], Bags: r.IntN(1e6)})
					}
				}
				moved := strings.HasPrefix(was, "✗") || was != "" && slices.ContainsFunc(gs, func(g guest) bool { return g.Name == was })
				d.come(gs...)
				check("news")
				if now := on(d.Driver); moved && d.used && now != was {
					t.Fatalf("case %d: news have moved the cursor from %q to %q", n, was, now)
				}
			default:
				key := []string{"up", "down", "pgup", "pgdown", "home", "end", "enter", "esc", "/", "1", "n", "right", "x", "space"}[r.IntN(14)]
				if n%2 == 1 && key == "esc" && !d.Contains("Show all") && d.Contains("Find here") {
					continue // it would leave
				}
				d.Press(key)
				d.used = key == "down"
				check(key)
			}
		}
	}
}

// What a table costs, with few things and with many: a frame, a key press with its frame, a poll
// that brings a new list, and one that is made anew on every call.
func BenchmarkTable(b *testing.B) {
	for _, n := range []int{20, 5000} {
		gs, other := many(n), many(n)
		run := func(name string, t guests, keys []string, step func(d *inn, i int)) {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				d := newInn(b, inView(roomView{Table: t}), 100, 30, gs...)
				d.Press(keys...)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					step(d, i)
					d.Raw()
				}
			})
		}
		key := func(d *inn, i int) { d.Press([]string{"down", "up"}[i%2]) }
		news := func(d *inn, i int) { d.come([][]guest{gs, other}[i%2]...) }
		anew := guestTable()
		anew.Rows = func(r room) []guest { return slices.Clone(r.Guests) }
		run("frame", guestTable(), nil, func(*inn, int) {})
		run("key", guestTable(), []string{"down"}, key)
		run("news", guestTable(), []string{"down"}, news)
		run("anew", anew, []string{"down"}, key)
		run("find", guestTable(), []string{"/"}, func(d *inn, i int) { d.Press([]string{"1", "backspace"}[i%2]) })
	}
}
