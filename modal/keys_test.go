package modal_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/theme"
)

func bind(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }

// openWith is open for a dashboard with its own key bindings.
func openWith(t *testing.T, keys dashygotui.KeyMap, mod dashygotui.Modal[state]) *dashtest.Driver {
	t.Helper()
	cfg := harness(mod)
	cfg.Keys = keys
	d := dashtest.New(t, cfg, 120, 40)
	d.Press("o")
	return d
}

// popups builds one of each pop-up, writing what happens to it into log.
func popups(log *[]string) map[string]dashygotui.Modal[state] {
	add := func(s string) { *log = append(*log, s) }
	cancel := func(*ctx) tea.Cmd { add("cancel"); return nil }
	return map[string]dashygotui.Modal[state]{
		"choice": &modal.Choice[state]{Title: "Popup", Items: []modal.Item{{Label: "A"}, {Label: "B"}, {Label: "C"}},
			OnMove:   func(_ *ctx, i int) { add(fmt.Sprintf("at %d", i)) },
			OnSelect: func(_ *ctx, i int) tea.Cmd { add(fmt.Sprintf("select %d", i)); return nil }, OnCancel: cancel},
		"confirm": &modal.Confirm[state]{Title: "Popup", Lines: []string{"x"},
			OnAccept: func(*ctx) tea.Cmd { add("accept"); return nil }, OnCancel: cancel},
		"slider": &modal.Slider[state]{Title: "Popup", Min: 0, Max: 9, Value: 5,
			OnChange: func(_ *ctx, v int) { add(fmt.Sprintf("value %d", v)) },
			OnDone:   func(_ *ctx, v int) tea.Cmd { add(fmt.Sprintf("keep %d", v)); return nil }, OnCancel: cancel},
		"notice": &modal.Notice[state]{Title: "Popup", Lines: []string{"x"}},
		"edit": &modal.Edit[state]{Title: "Popup",
			Submit: func(_ *ctx, v string) tea.Cmd { add("submit " + v); return nil }},
		"typed": &modal.Typed[state]{Title: "Popup", Word: "xb", Prompt: "p",
			OnConfirm: func(*ctx) tea.Cmd { add("confirmed"); return nil }},
	}
}

func TestPopupsObeyTheKeyMap(t *testing.T) {
	backX := dashygotui.KeyMap{Back: bind("x")}
	tests := []struct {
		name  string
		keys  dashygotui.KeyMap
		popup string
		press string // space-separated key names
		want  string // what the pop-up reported, comma-separated
		open  bool   // whether it is still open afterwards
	}{
		// The default Back keys are esc and b, and q closes what it always closed.
		{"default b", dashygotui.KeyMap{}, "choice", "b", "cancel", false},
		{"default b", dashygotui.KeyMap{}, "confirm", "b", "cancel", false},
		{"default b restores", dashygotui.KeyMap{}, "slider", "right b", "value 6,value 5,cancel", false},
		{"default b", dashygotui.KeyMap{}, "notice", "b", "", false},

		{"Back closes", backX, "choice", "x", "cancel", false},
		{"Back closes", backX, "confirm", "x", "cancel", false},
		{"Back closes", backX, "slider", "x", "cancel", false},
		{"Back closes", backX, "notice", "x", "", false},
		{"Esc still closes", backX, "choice", "esc", "cancel", false},
		{"Esc still closes", backX, "confirm", "esc", "cancel", false},
		{"Esc still closes", backX, "slider", "esc", "cancel", false},
		{"Esc still closes", backX, "notice", "esc", "", false},
		{"Esc still closes", backX, "edit", "a esc", "", false},
		{"Esc still closes", backX, "typed", "a esc", "", false},
		{"q still closes", backX, "choice", "q", "cancel", false},
		{"q still closes", backX, "confirm", "q", "cancel", false},
		{"q still closes", backX, "slider", "q", "cancel", false},
		{"q still closes", backX, "notice", "q", "", false},
		{"capitals work as before", backX, "confirm", "shift+y", "accept", false},

		{"moves", dashygotui.KeyMap{Up: bind("w"), Down: bind("s"), Home: bind("g"), End: bind("shift+g", "G")},
			"choice", "s s w G g", "at 1,at 2,at 1,at 2,at 0", true},
		{"the arrows still move", dashygotui.KeyMap{Up: bind("w"), Down: bind("s"), Home: bind("g"), End: bind("t")},
			"choice", "down j up k end home", "at 1,at 2,at 1,at 0,at 2,at 0", true},
		{"a binding beats the spare j and k", dashygotui.KeyMap{Up: bind("j"), Down: bind("k")},
			"choice", "k j", "at 1,at 0", true},
		{"a binding beats the spare q", dashygotui.KeyMap{Down: bind("q")}, "choice", "q", "at 1", true},
		{"Select accepts", dashygotui.KeyMap{Select: bind("ctrl+o")}, "choice", "down ctrl+o", "at 1,select 1", false},
		{"Enter still accepts", dashygotui.KeyMap{Select: bind("ctrl+o")}, "choice", "enter", "select 0", false},
		{"Select closes", dashygotui.KeyMap{Select: bind("ctrl+o")}, "notice", "ctrl+o", "", false},
		{"Select does not confirm", dashygotui.KeyMap{Select: bind("ctrl+o")}, "confirm", "ctrl+o space", "", true},

		{"adjusts", dashygotui.KeyMap{Left: bind("a"), Right: bind("d"), Up: bind("w"), Down: bind("s"), Home: bind("g"), End: bind("t")},
			"slider", "d a w s t g", "value 6,value 5,value 6,value 5,value 9,value 0", true},
		{"the old keys still adjust", dashygotui.KeyMap{Left: bind("a"), Right: bind("d"), Up: bind("w"), Down: bind("s"), Home: bind("g"), End: bind("t")},
			"slider", "right left up down + - = h l end home", "value 6,value 5,value 6,value 5,value 6,value 5,value 6,value 5,value 6,value 9,value 0", true},
		{"a binding beats the spare h and l", dashygotui.KeyMap{Left: bind("l"), Right: bind("h")},
			"slider", "h l", "value 6,value 5", true},

		// A rebound key never takes a pop-up's own key.
		{"y accepts", dashygotui.KeyMap{Back: bind("y")}, "confirm", "y", "accept", false},
		{"n cancels", dashygotui.KeyMap{Select: bind("n")}, "confirm", "n", "cancel", false},
		{"Enter accepts", dashygotui.KeyMap{Back: bind("enter")}, "confirm", "enter", "accept", false},
		{"Enter accepts", dashygotui.KeyMap{Back: bind("enter")}, "choice", "enter", "select 0", false},
		{"a digit jumps", dashygotui.KeyMap{Back: bind("2")}, "choice", "2", "at 1", true},
		{"a digit jumps", dashygotui.KeyMap{Up: bind("3")}, "choice", "3", "at 2", true},
		{"minus adjusts", dashygotui.KeyMap{Back: bind("-")}, "slider", "-", "value 4", true},
		{"left adjusts", dashygotui.KeyMap{Back: bind("left")}, "slider", "left", "value 4", true},
		{"left closes where it has no other use", dashygotui.KeyMap{Back: bind("left")}, "choice", "left", "cancel", false},
	}
	for _, tt := range tests {
		t.Run(tt.popup+"/"+tt.name, func(t *testing.T) {
			var log []string
			d := openWith(t, tt.keys, popups(&log)[tt.popup])
			d.RequireContains("Popup")
			d.Press(strings.Fields(tt.press)...)
			if got := strings.Join(log, ","); got != tt.want {
				t.Errorf("after %q: %q, want %q", tt.press, got, tt.want)
			}
			if got := d.Contains("Popup"); got != tt.open {
				t.Errorf("after %q: open = %v, want %v", tt.press, got, tt.open)
			}
		})
	}
}

func TestChoiceZeroIsNoEntry(t *testing.T) {
	var moved []int
	d := open(t, &modal.Choice[state]{Title: "Popup", Items: make([]modal.Item, 300),
		OnMove: func(_ *ctx, i int) { moved = append(moved, i) }})
	d.Press("0")
	if len(moved) != 0 {
		t.Errorf("0 moved to %v, want no move: entries count from 1", moved)
	}
}

func TestTextFieldsKeepTheirKeys(t *testing.T) {
	t.Run("the default b is typed", func(t *testing.T) {
		var log []string
		d := open(t, popups(&log)["edit"])
		d.Press("b", "q", "enter")
		if got := strings.Join(log, ","); got != "submit bq" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("keys that type or edit never close", func(t *testing.T) {
		keys := dashygotui.KeyMap{Back: bind("x", "é", "backspace", "delete", "left", "right", "up", "down", "home", "end", "space", "ctrl+left", "enter")}
		var log []string
		d := openWith(t, keys, popups(&log)["edit"])
		d.Press("x", "é", "space", "z", "z", "backspace", "left", "right", "up", "down", "home", "delete", "end")
		d.Send(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModCtrl}) // a word to the left
		d.RequireContains("Popup")
		d.Press("enter")
		if got := strings.Join(log, ","); got != "submit é z" {
			t.Errorf("got %q", got)
		}

		log = nil
		d = openWith(t, keys, popups(&log)["typed"])
		d.Press("x", "z", "backspace", "b", "enter")
		if got := strings.Join(log, ","); got != "confirmed" {
			t.Errorf("typed: got %q", got)
		}
	})
	t.Run("any other Back key cancels", func(t *testing.T) {
		for _, popup := range []string{"edit", "typed"} {
			for _, k := range []string{"ctrl+x", "f5", "shift+tab"} {
				var log []string
				d := openWith(t, dashygotui.KeyMap{Back: bind(k)}, popups(&log)[popup])
				d.Press("a", k)
				d.RequireAbsent("Popup")
				if len(log) != 0 {
					t.Errorf("%s: %s reported %q, want a plain cancel", popup, k, log)
				}
			}
		}
	})
}

// TestTheFieldsOwnKeysAreNeverBack binds Back to each key the text field knows,
// read from the field's own key map.
func TestTheFieldsOwnKeysAreNeverBack(t *testing.T) {
	var names []string
	km := reflect.ValueOf(textinput.DefaultKeyMap())
	for i := range km.NumField() {
		names = append(names, km.Field(i).Interface().(key.Binding).Keys()...)
	}
	if !slices.Contains(names, "ctrl+w") || !slices.Contains(names, "alt+d") {
		t.Fatalf("the field's keys are %q, want its word keys among them", names)
	}
	for _, name := range names {
		for popup, line := range map[string]string{"edit": "Enter Save    Ctrl+B/Esc Cancel  ", "typed": "│ Esc Cancel  "} {
			t.Run(popup+"/"+name, func(t *testing.T) {
				var log []string
				d := openWith(t, dashygotui.KeyMap{Back: bind(name)}, popups(&log)[popup])
				d.RequireContains(line)
				if name == "ctrl+v" { // pressing it would read the real clipboard
					return
				}
				d.Press("a", name)
				if open, want := d.Contains("Popup"), popup != "edit" || name != "ctrl+b"; open != want {
					t.Errorf("open = %v after %s, want %v", open, name, want)
				}
				d.Press("esc")
				d.RequireAbsent("Popup")
			})
		}
	}
	t.Run("ctrl+w deletes a word", func(t *testing.T) {
		var log []string
		d := openWith(t, dashygotui.KeyMap{Back: bind("ctrl+w", "f5")}, popups(&log)["edit"])
		d.RequireContains("Ctrl+B/F5 Cancel  ")
		d.Type("one two")
		d.Press("ctrl+w", "enter")
		if got := strings.Join(log, ","); got != "submit one" {
			t.Errorf("got %q, want the last word deleted", got)
		}
	})
}

// TestEscClosesANoticeWhateverItIsBoundTo hands the notice the key itself: the
// dashboard gives a scroll key to the scrolling first.
func TestEscClosesANoticeWhateverItIsBoundTo(t *testing.T) {
	n := &modal.Notice[state]{Title: "Popup", Lines: []string{"x"}}
	cfg := harness(n)
	cfg.Keys = dashygotui.KeyMap{Up: bind("esc")}
	collect.From(cfg).Shortcut(dashygotui.Shortcut[state]{Key: "f2", Scope: dashygotui.ScopeEverywhere,
		Run: func(c *ctx) tea.Cmd { return n.HandleKey(c, dashtest.KeyPress("esc")) }})
	d := dashtest.New(t, cfg, 120, 40)
	d.Press("o")
	d.RequireContains("Popup")
	d.Press("f2")
	d.RequireAbsent("Popup")
}

func TestKeyLines(t *testing.T) {
	vim := dashygotui.KeyMap{
		Up: bind("w"), Down: bind("s"), Left: bind("a"), Right: bind("d"),
		Select: bind("ctrl+o"), Back: bind("ctrl+x"),
	}
	tests := []struct {
		name  string
		keys  dashygotui.KeyMap
		popup string
		want  string
	}{
		{"default", dashygotui.KeyMap{}, "choice", "│ ↑↓ Move    Enter Select    Esc Cancel  "},
		{"default", dashygotui.KeyMap{}, "confirm", "│ Enter Confirm    Esc Back  "},
		{"default", dashygotui.KeyMap{}, "slider", "│ ←→ Adjust    Enter Keep    Esc Restore  "},
		{"default", dashygotui.KeyMap{}, "notice", "╰─┘ press [↵], [b] or [q] to return └─"},
		{"default", dashygotui.KeyMap{}, "edit", "│ Enter Save    Ctrl+B/Esc Cancel  "},
		{"default", dashygotui.KeyMap{}, "typed", "│ Esc Cancel  "},

		{"rebound", vim, "choice", "│ w/s Move    Ctrl+O Select    Ctrl+X Cancel  "},
		{"rebound", vim, "confirm", "│ Enter Confirm    Ctrl+X Back  "},
		{"rebound", vim, "slider", "│ a/d Adjust    Enter Keep    Ctrl+X Restore  "},
		{"rebound", vim, "notice", "╰─┘ press [Ctrl+O], [Ctrl+X] or [q] to return └─"},
		{"rebound", vim, "edit", "│ Enter Save    Ctrl+B/Ctrl+X Cancel  "},
		{"rebound", vim, "typed", "│ Ctrl+X Cancel  "},

		// A line names a key only where that key does what the line says.
		{"y is not Back", dashygotui.KeyMap{Back: bind("y", "x")}, "confirm", "│ Enter Confirm    x Back  "},
		{"a digit is not Back", dashygotui.KeyMap{Back: bind("2")}, "choice", "Esc Cancel  "},
		{"left is not Back", dashygotui.KeyMap{Back: bind("left")}, "slider", "Esc Restore  "},
		{"left is Back", dashygotui.KeyMap{Back: bind("left")}, "choice", "Left Cancel  "},
		{"typed keys are not Back", dashygotui.KeyMap{Back: bind("x", "backspace")}, "edit", "Ctrl+B/Esc Cancel  "},
		{"typed keys are not Back", dashygotui.KeyMap{Back: bind("x", "backspace")}, "typed", "│ Esc Cancel  "},
		{"ctrl+b once", dashygotui.KeyMap{Back: bind("ctrl+b")}, "edit", "Enter Save    Ctrl+B/Esc Cancel  "},
		{"q once", dashygotui.KeyMap{Back: bind("q")}, "notice", "press [↵] or [q] to return"},
		{"Esc only", dashygotui.KeyMap{Back: bind("esc")}, "notice", "press [↵], [Esc] or [q] to return"},
		{"a scroll key does not close", dashygotui.KeyMap{Back: bind("home"), Down: bind("q")}, "notice", "press [↵] or [Esc] to return"},
	}
	for _, tt := range tests {
		t.Run(tt.popup+"/"+tt.name, func(t *testing.T) {
			var log []string
			openWith(t, tt.keys, popups(&log)[tt.popup]).RequireContains(tt.want)
		})
	}

	t.Run("acknowledgement", func(t *testing.T) {
		mod := func() *modal.Confirm[state] {
			return &modal.Confirm[state]{Title: "T", Lines: []string{"x"}, Accept: "Back"}
		}
		open(t, mod()).RequireContains("│ Enter/Esc Back  ")
		openWith(t, vim, mod()).RequireContains("│ Enter/Ctrl+X Back  ")
	})
	t.Run("wrong word", func(t *testing.T) {
		mod := func() *modal.Typed[state] { return &modal.Typed[state]{Title: "T", Word: "X", Prompt: "p"} }
		d := open(t, mod())
		d.Press("enter")
		d.RequireContains("Type the word X exactly, or press Esc to cancel.")
		d = openWith(t, vim, mod())
		d.Press("enter")
		d.RequireContains("Type the word X exactly, or press Ctrl+X to cancel.")
	})
	t.Run("a scrolling notice", func(t *testing.T) {
		mod := func() *modal.Notice[state] {
			return &modal.Notice[state]{Title: "T", Lines: strings.Split(strings.Repeat("line\n", 60), "\n")}
		}
		open(t, mod()).RequireContains("┘ ↑↓ scroll • ", " more • [↵] return └")
		openWith(t, vim, mod()).RequireContains("┘ w/s scroll • ", " more • [Ctrl+O] return └")
	})
	t.Run("TTY mode draws the arrows from its own glyphs", func(t *testing.T) {
		for popup, want := range map[string]string{
			"choice": "Up/Dn Move    Enter Select    Esc Cancel",
			"slider": "</> Adjust    Enter Keep    Esc Restore",
			"notice": "press [Enter], [b] or [q] to return",
		} {
			var log []string
			cfg := harness(popups(&log)[popup])
			cfg.Glyphs = dashygotui.GlyphsTTY
			cfg.Keys = dashygotui.KeyMap{Up: key.NewBinding(key.WithKeys("up"), key.WithHelp("↑", "up"))}
			d := dashtest.New(t, cfg, 120, 40)
			d.Press("o")
			d.RequireContains(want)
			for _, bad := range []string{"↑", "↓", "←", "→", theme.UnicodeGlyphs().Enter} {
				d.RequireAbsent(bad)
			}
		}
	})
}
