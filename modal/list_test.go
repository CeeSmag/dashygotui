package modal_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
)

// Long lists: how one moves in a Choice and finds something in it, and what is on screen of it
// when there is little room.

// entries are n of them, each of which can be told from the others.
func entries(n int) []modal.Item {
	out := make([]modal.Item, n)
	for i := range out {
		out[i] = modal.Item{Label: fmt.Sprintf("Entry %d.", i+1), Detail: fmt.Sprintf("what the %dth is for", i+1)}
	}
	return out
}

// at is the number of the highlighted entry of the Choice on screen, or 0.
func at(t *testing.T, d *dashtest.Driver) int {
	t.Helper()
	for _, line := range d.Lines() {
		for _, pointer := range []string{"│ ❯ [", "│ > ["} {
			if _, after, ok := strings.Cut(line, pointer); ok {
				var n int
				if _, err := fmt.Sscanf(after, "%d]", &n); err != nil {
					t.Fatalf("reading %q: %v", line, err)
				}
				return n
			}
		}
	}
	return 0
}

// listed is the numbers of the entries on screen.
func listed(d *dashtest.Driver) []int {
	var out []int
	for _, line := range d.Lines() {
		before, _, ok := strings.Cut(line, "] Entry")
		if !ok {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(before[strings.LastIndex(before, "[")+1:], "%d", &n); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func TestMovingInALongChoice(t *testing.T) {
	const n = 200
	for name, s := range settings() {
		if s.how != "alone" {
			continue // where it was opened from does not matter to it
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var took []int
			mod := &modal.Choice[state]{Title: "Popup", Items: entries(n),
				Ask: func(_ *ctx, i int) dashygotui.Modal[state] {
					took = append(took, i+1)
					return &modal.Confirm[state]{Title: "Sure"}
				}}
			d := s.show(t, mod, func(*ctx) tea.Cmd { return nil })
			up, down, pgup, pgdown, first, last := "up", "down", "pgup", "pgdown", "home", "end"
			if len(s.keys.Up.Keys()) > 0 {
				up, down, pgup, pgdown, first, last = "w", "s", "f3", "f4", "f5", "f6"
			}
			page := len(listed(d))
			if page < 2 {
				t.Fatalf("only %d entries are on screen:\n%s", page, d.Screen())
			}
			press := func(key string, want int) {
				t.Helper()
				d.Press(key)
				if got := at(t, d); got != want {
					t.Fatalf("%s leads to %d, want %d:\n%s", key, got, want, d.Screen())
				}
				on := listed(d)
				if len(on) != page || !slices.Contains(on, want) {
					t.Fatalf("after %s the entries %v are on screen", key, on)
				}
				d.RequireContains(fmt.Sprintf("%d-%d of %d └─", on[0], on[len(on)-1], n))
			}
			step := max(page-1, 1)
			press(pgup, 1) // it stops at the ends
			press(pgdown, 1+step)
			press("pgdown", 1+2*step)
			press("pgup", 1+step)
			press(pgup, 1)
			press(up, n) // and up and down go round
			press(pgdown, n)
			press(pgup, n-step)
			press(last, n)
			press(down, 1)
			press(last, n)
			press(first, 1)
			press("j", 2)
			press("k", 1)
			d.Press("enter")
			if !slices.Equal(took, []int{1}) {
				t.Errorf("took %v", took)
			}
		})
	}
}

func TestDigitsMakeANumber(t *testing.T) {
	for _, tt := range []struct {
		n    int
		keys string
		want []int // after each key
	}{
		{200, "1 3 7", []int{1, 13, 137}},
		{200, "2 0 0", []int{2, 20, 200}},
		{200, "2 0 1", []int{2, 20, 1}}, // there is no 201, so the 1 begins a number
		{200, "1 3 7 4", []int{1, 13, 137, 4}},
		{200, "0 5", []int{1, 5}},
		{200, "1 0 5", []int{1, 10, 105}},
		{200, "1 down 3", []int{1, 2, 3}}, // another key ends it
		{9, "1 2", []int{1, 2}},
		{3, "7 2 9", []int{1, 2, 2}}, // what there is not leaves the highlight where it is
		{5000, "4 9 9 9", []int{4, 49, 499, 4999}},
	} {
		t.Run(fmt.Sprintf("%d/%s", tt.n, tt.keys), func(t *testing.T) {
			d := open(t, &modal.Choice[state]{Title: "Popup", Items: entries(tt.n)})
			for i, key := range strings.Fields(tt.keys) {
				d.Press(key)
				if got := at(t, d); got != tt.want[i] {
					t.Fatalf("after %q it is on %d, want %d", strings.Fields(tt.keys)[:i+1], got, tt.want[i])
				}
			}
		})
	}
}

// places is a list to find something in. "current" is a mark such as stdaddons.Pick has.
func places(moves *[]int) *modal.Choice[state] {
	items := []modal.Item{
		{Label: "Oslo", Detail: "In Norway"},
		{Label: "Bergen", Detail: "Not far from Oslo"},
		{Label: "Tromsø", Detail: "In the north"},
		{Label: "Málaga", Detail: "In the south"},
		{Label: "New Oslo", Detail: "Somewhere"},
		{Label: "\x1b[31mQuito\x1b[m", Detail: "High up"},
		{Label: "A place of yours", Badge: "\x1b[32m[current: Hamburg]\x1b[m"},
	}
	return &modal.Choice[state]{Title: "Where", Items: items, Cursor: 6,
		OnMove: func(_ *ctx, i int) { *moves = append(*moves, i+1) }}
}

func TestFindingInAChoice(t *testing.T) {
	for _, tt := range []struct {
		typed string
		found []string
		on    int // the entry that is highlighted then
	}{
		{"/oslo", []string{"[1] Oslo", "[2] Bergen", "[5] New Oslo"}, 1}, // the one with that name, not the first with that text
		{"/north", []string{"[3] Tromsø"}, 3},
		{"/tromso", []string{"[3] Tromsø"}, 3},
		{"/MALAGA", []string{"[4] Málaga"}, 4},
		{"/oslo far", []string{"[2] Bergen"}, 2},
		{"/newoslo", []string{"[5] New Oslo"}, 5},
		{"/quito", []string{"[6] Quito"}, 6},
		{"/31m", nil, 0},
		{"/hamburg", []string{"[7] A place of yours"}, 7},
		{"/current", []string{"[7] A place of yours"}, 7},
		{"/yours", []string{"[7] A place of yours"}, 7},
		{"/jkq1", nil, 0}, // all of them letters now
	} {
		t.Run(tt.typed, func(t *testing.T) {
			var moves []int
			d := open(t, places(&moves))
			before := len(d.Lines())
			d.Type(tt.typed)
			d.RequireContains(fmt.Sprintf("┘ %s_  %d of 7 └", tt.typed, len(tt.found)), "Esc Show all")
			d.RequireContains(tt.found...)
			if got := at(t, d); got != tt.on {
				t.Errorf("the highlight is on %d, want %d", got, tt.on)
			}
			if n := strings.Count(d.Screen(), "] ") - strings.Count(d.Screen(), "[+/-] "); len(tt.found) > 0 && !strings.Contains(d.Screen(), "[1] Oslo") && strings.Contains(d.Screen(), "[1]") {
				t.Errorf("%d entries are shown:\n%s", n, d.Screen())
			}
			if tt.found == nil {
				d.RequireContains(fmt.Sprintf("Nothing here has %q in it.", tt.typed[1:]))
				d.Press("enter")
				d.RequireContains("Where") // it takes nothing, and does not close
			}
			if tt.on == 7 && len(moves) > 0 {
				t.Errorf("the highlight has moved to %v", moves)
			}
			d.Press("esc")
			d.RequireContains("Where", "[1] Oslo", "[7] A place of yours", "Esc Cancel")
			d.RequireAbsent("Show all", tt.typed)
			if got := at(t, d); tt.on > 0 && got != tt.on {
				t.Errorf("with all of them shown the highlight is on %d, want %d still", got, tt.on)
			}
			if len(d.Lines()) != before {
				t.Error("the frame has changed its height")
			}
			d.Press("esc")
			d.RequireAbsent("Where")
		})
	}
}

func TestTheKeysWhileFinding(t *testing.T) {
	var moves []int
	took := 0
	start := func() *dashtest.Driver {
		c := places(&moves)
		moves, took = nil, 0
		c.OnSelect = func(_ *ctx, i int) tea.Cmd { took = i + 1; return nil }
		return open(t, c)
	}
	d := start()
	d.Press("q")
	d.RequireAbsent("Where") // before it, a letter is what it always was
	d = start()
	d.Type("/oslo")
	d.Press("enter") // Enter takes what is highlighted right away
	if took != 1 {
		t.Errorf("took %d", took)
	}
	d = start()
	d.Type("/oslo")
	d.Press("down")                           // an arrow ends the typing
	d.RequireContains("/oslo  3 of 7", "[2]") // and what was found stays
	d.Press("j")
	if got := at(t, d); got != 5 {
		t.Errorf("down in what was found leads to %d", got)
	}
	d.Press("down")
	if got := at(t, d); got != 1 {
		t.Errorf("round the end of what was found is %d", got)
	}
	d.Press("end")
	if got := at(t, d); got != 5 {
		t.Errorf("the end of what was found is %d", got)
	}
	d.Type("/ new") // goes on where it was
	d.RequireContains("/oslo new_  1 of 7")
	d.Press("backspace", "backspace", "backspace", "backspace")
	d.RequireContains("/oslo_  3 of 7")
	if got := at(t, d); got != 5 {
		t.Errorf("the highlight has moved to %d, though its entry is there", got)
	}
	d.Send(tea.KeyPressMsg{Code: tea.KeyF7}) // neither types nor moves
	d.Press("left")
	d.RequireContains("/oslo_  3 of 7")
	d.Press("up", "b") // b is Back, and leads out one step
	d.RequireContains("Where", "[7] A place of yours")
	d.RequireAbsent("3 of 7")
	d.Type("/oslo")
	d.Press("up", "4") // a number is that of the whole list
	d.RequireContains("[3] Tromsø")
	if got := at(t, d); got != 4 {
		t.Errorf("4 leads to %d", got)
	}
	d.Type("/")
	d.Press("space")
	d.RequireContains("7 of 7", "[7]")
	d.Press("backspace", "backspace", "backspace") // one that is held closes nothing
	d.RequireContains("/_  7 of 7", "Esc Show all")
	d.Press("esc")
	d.RequireContains("Where", "Esc Cancel")
	d.Press("/", "esc") // with nothing typed as well, Esc leads out one step
	d.RequireContains("Where", "Esc Cancel")
	if took != 0 {
		t.Errorf("took %d on the way", took)
	}
}

// Rebound keys work while finding too, but for those that type.
func TestFindingWithReboundKeys(t *testing.T) {
	keys := dashygotui.KeyMap{Up: bind("w"), Down: bind("s", "ctrl+n"), Select: bind("space"), Back: bind("x", "f9")}
	d := openWith(t, keys, &modal.Choice[state]{Title: "Popup", Items: entries(30)})
	d.Type("/wsx 1")
	d.RequireContains("/wsx 1_")
	d.Press("ctrl+u")
	d.Type("entry 1")
	d.Press("ctrl+n")
	if got := at(t, d); got != 10 {
		t.Errorf("Down leads to %d", got)
	}
	d.Press("f9")
	d.RequireContains("[2] Entry 2.")
	d.Press("f9")
	d.RequireAbsent("Popup")

	// Not even where Backspace leads back.
	d = openWith(t, dashygotui.KeyMap{Back: bind("esc", "backspace")}, &modal.Choice[state]{Title: "Popup", Items: entries(30)})
	d.Type("/ab")
	for range 6 {
		d.Press("backspace")
	}
	d.RequireContains("/_  30 of 30")
	d.Press("esc", "backspace")
	d.RequireAbsent("Popup")

	// A key that is bound to something else does that, and the pop-up does not say it finds.
	d = openWith(t, dashygotui.KeyMap{Down: bind("/")}, &modal.Choice[state]{Title: "Popup", Items: entries(200)})
	d.RequireAbsent("/ Find")
	d.Press("/")
	if got := at(t, d); got != 2 {
		t.Errorf("/ leads to %d", got)
	}

	// Find is a key of the dashboard's like the others.
	d = openWith(t, dashygotui.KeyMap{Find: bind("ctrl+f")}, &modal.Choice[state]{Title: "Popup", Items: entries(200)})
	d.RequireContains("Ctrl+F Find")
	d.Type("/2")
	if got := at(t, d); got != 2 {
		t.Errorf("/ was typed: the highlight is at %d", got)
	}
	d.Press("ctrl+f")
	d.Type("entry 150")
	if got := at(t, d); got != 150 {
		t.Errorf("Find leads to %d", got)
	}
	off := key.NewBinding(key.WithKeys("/"), key.WithDisabled())
	d = openWith(t, dashygotui.KeyMap{Find: off}, &modal.Choice[state]{Title: "Popup", Items: entries(200)})
	d.RequireAbsent("/ Find")
	d.Type("/2")
	if got := at(t, d); got != 2 {
		t.Errorf("a key that is switched off finds: the highlight is at %d", got)
	}
}

// While a save runs only Esc does something, and it is not taken for "show all".
func TestSavingWhatWasFound(t *testing.T) {
	var d *dashtest.Driver
	saved := -1
	c := &modal.Choice[state]{Title: "Popup", Items: entries(50), Save: func(_ context.Context, i int) (string, error) {
		saved = i + 1
		d.Type("/x")
		d.RequireContains("Saving...", "/20th  1 of 50")
		d.Press("esc")
		d.RequireContains("Stopping...", "/20th  1 of 50")
		return "", errors.New("denied")
	}}
	d = open(t, c)
	d.Type("/20th")
	d.Press("enter")
	if saved != 20 {
		t.Fatalf("saved %d", saved)
	}
	d.RequireContains("stopped before it was done", "/20th  1 of 50", "[20] Entry 20.")
	d.Press("esc")
	d.RequireContains("[19] Entry 19.")
	d.RequireAbsent("stopped before it was done")

	c.Save = func(context.Context, int) (string, error) {
		d.Press("esc", "esc") // a save that does not listen is left at once
		d.RequireAbsent("Popup")
		return "", nil
	}
	d.Type("/20th")
	d.Press("enter")
}

// An entry that goes while something is looked for takes the highlight along. Enter then takes
// none in its place.
func TestTheEntryThatWasFoundGoes(t *testing.T) {
	items, took := entries(20), 0
	d := open(t, &modal.Choice[state]{Title: "Popup", Rows: func(*ctx) []modal.Item { return items },
		OnSelect: func(_ *ctx, i int) tea.Cmd { took = i + 1; return nil }})
	d.Type("/1")
	d.Press("down")
	if got := at(t, d); got != 10 {
		t.Fatalf("on %d", got)
	}
	items = slices.Clone(items)
	items[9] = modal.Item{Label: "Entry X"}
	d.Tick()
	d.Press("enter")
	d.RequireContains("Popup")
	if at(t, d) != 0 || took != 0 {
		t.Errorf("on %d, took %d", at(t, d), took)
	}
	d.Press("down")
	if got := at(t, d); got != 11 { // the next one of those that were found
		t.Errorf("Down leads to %d", got)
	}
}

// Rows may return another list on every frame. The highlight goes with its entry, and Enter never
// takes another than the one the user has seen highlighted.
func TestTheHighlightStaysOnItsEntry(t *testing.T) {
	labels := func(names ...string) (out []modal.Item) {
		for _, name := range names {
			out = append(out, modal.Item{Label: name})
		}
		return out
	}
	const gone = "carol is not there any more."
	for name, tt := range map[string]struct {
		press string // before the list changes, which has alice, carol and dave: carol is highlighted
		then  []modal.Item
		on    string // what is highlighted then
		after string // more keys
		took  string
	}{
		"one before it goes":            {then: labels("carol", "dave"), on: "[1] carol", took: "carol"},
		"one before it goes, searching": {press: "/ a", then: labels("carol", "dave"), on: "[1] carol", took: "carol"},
		"one comes before it":           {then: labels("aaron", "alice", "carol", "dave"), on: "[3] carol", took: "carol"},
		"one after it goes":             {then: labels("alice", "carol"), on: "[2] carol", took: "carol"},
		"there are two of it":           {then: labels("carol", "bob", "alice", "carol"), on: "[1] carol", took: "carol"},
		"it goes":                       {then: labels("alice", "dave", "erin")},
		"it goes, searching":            {press: "/ a", then: labels("alice", "dave")},
		"it goes, and down":             {then: labels("alice", "dave", "erin"), after: "down", took: "dave"},
		"it goes, and up":               {then: labels("alice", "dave", "erin"), after: "up", took: "alice"},
		"it goes at the end, and down":  {press: "down", then: labels("alice", "carol"), after: "down", took: "alice"},
		"it goes at the end, and up":    {press: "down", then: labels("alice", "carol"), after: "up", took: "carol"},
		"it goes, and a number":         {then: labels("alice", "dave"), after: "2", took: "dave"},
		"it has another name":           {then: labels("alice", "carol (2 files)", "dave"), on: "[2] carol (2 files)", took: "carol (2 files)"},
		"all go":                        {then: labels()},
	} {
		t.Run(name, func(t *testing.T) {
			items, took := labels("alice", "carol", "dave"), ""
			d := open(t, &modal.Choice[state]{Title: "Popup", Cursor: 1, Rows: func(*ctx) []modal.Item { return items },
				OnSelect: func(_ *ctx, i int) tea.Cmd { took = items[i].Label; return nil }})
			d.RequireContains("❯ [2] carol")
			d.Press(strings.Fields(tt.press)...)
			items = tt.then
			d.Tick()
			if tt.on != "" {
				d.RequireContains("❯ " + tt.on)
			} else if at(t, d) != 0 {
				t.Errorf("another entry is highlighted:\n%s", d.Screen())
			}
			d.Press(append(strings.Fields(tt.after), "enter")...)
			if took != tt.took {
				t.Errorf("took %q, want %q", took, tt.took)
			}
			if tt.took == "" && len(items) > 0 && tt.press != "down" {
				d.RequireContains("Popup", gone)
				items = labels("dave", "carol") // and when it is there again, it is the one
				d.Tick()
				d.RequireContains("❯ [2] carol")
			}
		})
	}
}

// What tells an entry from the others is its Value, if it has one: the label may say how it is now.
// The list may be one that is changed in place, and may come later than the pop-up.
func TestWhatTellsAnEntryFromTheOthers(t *testing.T) {
	var items []modal.Item
	took := ""
	c := &modal.Choice[state]{Title: "Popup", Cursor: 1, Rows: func(*ctx) []modal.Item { return items },
		OnSelect: func(_ *ctx, i int) tea.Cmd { took = items[i].Value; return nil }}
	d := open(t, c)
	d.RequireContains("There is nothing to choose from.")
	items = []modal.Item{{Label: "Files: 1", Value: "files"}, {Label: "Mail: 1", Value: "mail"}, {Label: "Photos: 1", Value: "photos"}}
	d.Tick()
	d.RequireContains("❯ [2] Mail: 1") // where it was to be
	items[1].Label = "Mail: 2"
	d.Tick()
	d.RequireContains("❯ [2] Mail: 2")
	items[0], items[1] = modal.Item{Label: "Mail: 3", Value: "mail"}, modal.Item{Label: "Files: 1", Value: "files"}
	d.Tick()
	d.RequireContains("❯ [1] Mail: 3")
	c.Cursor = 2 // by the application
	d.Tick()
	d.RequireContains("❯ [3] Photos: 1")
	d.Press("enter")
	if took != "photos" {
		t.Errorf("took %q", took)
	}
}

// A question is about one entry, also when others come and go before it is answered.
func TestTheEntryThatWasAskedAbout(t *testing.T) {
	for name, tt := range map[string]struct{ then, took, says string }{
		"nothing changes":    {"alice carol dave", "carol", ""},
		"one before it goes": {"carol dave", "carol", ""},
		"it goes":            {"alice dave", "", "carol is not there any more."},
	} {
		t.Run(name, func(t *testing.T) {
			names, asked, took := strings.Fields("alice carol dave"), "", ""
			c := &modal.Choice[state]{Title: "Popup", Cursor: 1, Rows: func(*ctx) (out []modal.Item) {
				for _, name := range names {
					out = append(out, modal.Item{Label: name})
				}
				return out
			}, Ask: func(_ *ctx, i int) dashygotui.Modal[state] {
				asked = names[i]
				return &modal.Confirm[state]{Title: "Remove " + asked}
			}, Save: func(_ context.Context, i int) (string, error) { took = names[i]; return "", nil }}
			d := open(t, c)
			d.Press("enter")
			d.RequireContains("Remove carol")
			names = strings.Fields(tt.then)
			d.Tick()
			d.Press("enter")
			if took != tt.took {
				t.Errorf("asked about %s and took %q", asked, took)
			}
			if tt.says != "" {
				d.RequireContains("Popup", tt.says)
			}
		})
	}
}

// What must be on screen in a Choice, whatever else there is to say: the highlighted entry, and
// the keys that take it and that leave. A long help and a long error leave room for them.
func TestTheListIsAlwaysOnScreen(t *testing.T) {
	help := strings.Repeat("Windows and macOS drop hidden files into folders. ", 9)
	intro := func(*ctx, int) []string { return []string{"12 GB free", "3 GB stored"} }
	refuse := func(context.Context, int) (string, error) {
		return "", errors.New("first" + strings.Repeat(" because", 40))
	}
	for _, s := range small() {
		for _, n := range []int{1, 3, 200} {
			for name, c := range map[string]*modal.Choice[state]{
				"help":       {Help: help},
				"intro":      {Help: help, Intro: intro},
				"error":      {Help: help, Intro: intro, Save: refuse},
				"no help":    {},
				"long words": {Help: help, FooterSelect: "Restore this one", FooterCancel: "Keep it"},
			} {
				t.Run(fmt.Sprintf("%s/%d/%dx%d/%v", name, n, s.cols, s.rows, s.glyphs), func(t *testing.T) {
					c.Title, c.Items, c.Cursor = "Popup", entries(n), n/2
					d := s.show(t, c, nil)
					on := 2
					if c.Save != nil {
						d.Press("enter")
						d.RequireContains(" first because")
						if s.rows < 20 {
							on = 1
						}
					}
					if got := listed(d); len(got) < min(n, on) || at(t, d) != n/2+1 {
						t.Fatalf("the entries %v are on screen, and %d is highlighted:\n%s", got, at(t, d), d.Screen())
					}
					want := []string{"Enter Select", "Esc Cancel"}
					if name == "long words" {
						want = []string{"Enter Restore this one", "Esc K"} // the end of what it does can be guessed
					}
					d.RequireContains(want...)
					if got := listed(d); (len(got) < n) != d.Contains(fmt.Sprintf(" of %d └─", n)) {
						t.Errorf("%d of %d entries are on screen, and the border says otherwise:\n%s", len(got), n, d.Screen())
					}
					if s.cols >= 47 && n > 3 && name != "long words" {
						d.RequireContains("/ Find")
					}
					if c.Help != "" && c.Save == nil {
						d.RequireContains("Windows and macOS")
					}
					if s.cols == 80 && c.Intro != nil { // there is room for all of it
						d.RequireContains("12 GB free", "3 GB stored")
					}
					for i, line := range strings.Split(d.Raw(), "\n") {
						if w := text.Width(line); w != s.cols {
							t.Errorf("row %d is %d cells wide", i, w)
						}
					}
				})
			}
		}
	}
}

// A help that is cut short says so.
func TestALongHelpOfAChoice(t *testing.T) {
	d := setting{how: "alone", cols: 40, rows: 10}.show(t, &modal.Choice[state]{Title: "Popup", Items: entries(9),
		Help: "One two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen."}, nil)
	d.RequireContains("│ One two three four five six      │", "│ seven eight nine ten eleven twe… │", "┘ rows 1-2 of 9 └")
	d.Resize(40, 24)
	d.RequireContains("│ twelve thirteen fourteen         │", "│ fifteen.                         │", "┘ rows 1-7 of 9 └")
}

// The box does not change its height with every letter that is typed.
func TestAChoiceKeepsItsHeightWhileFinding(t *testing.T) {
	d := setting{how: "alone", cols: 80, rows: 24}.show(t, &modal.Choice[state]{Title: "Popup", Items: entries(8)}, nil)
	border := func() int {
		return slices.IndexFunc(d.Lines(), func(l string) bool { return strings.Contains(l, "╭─┐ Popup") })
	}
	top := border()
	for _, key := range []string{"/", "4", "9", "backspace", "x", "esc"} {
		d.Press(key)
		if border() != top {
			t.Fatalf("after %s the box begins in row %d, not %d:\n%s", key, border(), top, d.Screen())
		}
	}
}

// The key that opened a Choice does nothing in it for a moment, also when it is the one that
// finds there.
func TestAHeldKeyDoesNotFind(t *testing.T) {
	cfg := harness(nil)
	collect.From(cfg).Shortcut(shortcut{Key: "/", Modal: func(*ctx) dashygotui.Modal[state] {
		return &modal.Choice[state]{Title: "Popup", Items: entries(200)}
	}})
	d := dashtest.New(t, cfg, 80, 24)
	d.Press("/")
	d.Advance(100 * time.Millisecond)
	d.Press("/")
	d.RequireContains("Popup", "/ Find")
	d.RequireAbsent("┘ /_")
	d.Advance(time.Second)
	d.Press("/")
	d.RequireContains("┘ /_  200 of 200 └")
}

func TestASliderWithALongHelp(t *testing.T) {
	help := strings.Join(many(9), "\n")
	for _, s := range small() {
		t.Run(fmt.Sprintf("%dx%d/%v", s.cols, s.rows, s.glyphs), func(t *testing.T) {
			var value int
			d := s.show(t, &modal.Slider[state]{Title: "Popup", Help: help, Min: 0, Max: 5, Value: 2, Unit: "cells",
				OnChange: func(_ *ctx, v int) { value = v }}, nil)
			d.RequireContains("line 01.", "line 02.", "2 cells", "Enter Keep", "Esc Re")
			first, last := seen(t, d.Screen())
			if s.rows == 24 {
				if last != 9 {
					t.Errorf("only the lines to %d are on screen", last)
				}
				d.RequireAbsent("scroll")
				return
			}
			d.RequireContains(fmt.Sprintf("%d-%d of 9 └─", first, last), "PgUp/PgDn")
			d.Press("right", "up")
			d.RequireContains("4 cells", "line 01.")
			for range 9 {
				d.Press("pgdown")
			}
			d.RequireContains("4 cells", "line 09.", "-9 of 9 └─")
			d.Press("home")
			d.RequireContains("0 cells", "line 09.")
			for range 9 {
				d.Press("pgup")
			}
			d.RequireContains("line 01.")
			if value != 0 {
				t.Errorf("the value is %d", value)
			}
		})
	}
}

// A Notice that follows a text goes up a few times, not with every line.
func TestATailNoticeGrowsInSteps(t *testing.T) {
	lines := 1
	mod := &modal.Notice[state]{Tail: true, Content: func(*ctx, int) (string, string, []string) { return "Popup", "", many(lines) }}
	d := setting{how: "alone", cols: 100, rows: 40}.show(t, mod, nil)
	high := func() int {
		rows := 0
		for _, line := range d.Lines() {
			if rows > 0 || strings.Contains(line, "╭─┐ Popup") {
				rows++
			}
			if strings.Contains(line, " return └") || strings.Contains(line, " to return └") {
				break
			}
		}
		return rows - 2
	}
	var heights []int
	for ; lines < 60; lines += 3 {
		d.Tick()
		if h := high(); len(heights) == 0 || h != heights[len(heights)-1] {
			heights = append(heights, h)
		}
		d.RequireContains(fmt.Sprintf("line %02d.", lines)) // the newest is always there
	}
	if want := []int{8, 16, 32, 36}; !slices.Equal(heights, want) {
		t.Errorf("it was %v rows high, want %v", heights, want)
	}
	lines = 2
	d.Tick()
	if high() != 36 {
		t.Errorf("with a text that begins again it is %d rows high", high())
	}
	d.Resize(100, 12)
	d.RequireContains("line 02.")
	d.Resize(100, 40)
	if high() != 36 {
		t.Errorf("on the larger terminal again it is %d rows high", high())
	}
}
