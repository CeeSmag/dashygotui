package modal_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
)

// paste is what a terminal sends for text that the user has pasted.
func paste(d *dashtest.Driver, text string) { d.Send(tea.PasteMsg{Content: text}) }

func TestPasteGoesInAtTheCursor(t *testing.T) {
	var got string
	d := open(t, &modal.Edit[state]{Title: "Popup", Initial: "ab", Submit: func(_ *ctx, v string) tea.Cmd { got = v; return nil }})
	paste(d, "ef")
	d.Press("left", "left")
	paste(d, "cd")
	d.RequireContains("› abcdef")
	d.Type("-") // the cursor is after what was pasted
	d.Press("enter")
	if got != "abcd-ef" {
		t.Errorf("got %q", got)
	}
}

// Text that was copied may have in it what does not belong in one line, or what nobody can
// see. In a field that is masked the user is told.
func TestWhatIsPasted(t *testing.T) {
	tests := []struct {
		name, text, want, secret string // secret is what a Secret makes of it, if not the same
		told                     bool   // in a Secret
	}{
		{name: "a token", text: "tskey-Example_123", want: "tskey-Example_123"},
		{name: "a line break at the end", text: "token\n", want: "token"},
		{name: "Windows line breaks at the end", text: "token\r\n\r\n", want: "token"},
		{name: "a line break inside", text: "one\r\ntwo\rthree", want: "one two three", told: true},
		{name: "a tab", text: "one\ttwo", want: "one two", told: true},
		{name: "a no-break space", text: "one\u00a0two", want: "one two", told: true},
		{name: "control characters", text: "to\x00\x07\x1bken\x7f", want: "token", told: true},
		{name: "characters without a width", text: "\ufeffto\u200bk\u00aden\u2060", want: "token", told: true},
		{name: "letters of every kind", text: "naïve e\u0301 山田 🙂", want: "naïve e\u0301 山田 🙂"},
		{name: "a space of another width", text: "山田\u3000太郎", want: "山田\u3000太郎", secret: "山田 太郎", told: true},
		{name: "what shapes its neighbours", text: "می\u200cخواهم ❤\ufe0f", want: "می\u200cخواهم ❤\ufe0f", secret: "میخواهم ❤", told: true},
		{name: "bytes that are no text", text: "to\xffken", want: "token", told: true},
	}
	for _, tt := range tests {
		for _, secret := range []bool{false, true} {
			var got string
			d := open(t, &modal.Edit[state]{Title: "Popup", Secret: secret, Submit: func(_ *ctx, v string) tea.Cmd { got = v; return nil }})
			paste(d, tt.text)
			want, told := tt.want, false
			if secret {
				told = tt.told
				d.RequireContains("•")
				d.RequireAbsent("token", "one")
				if tt.secret != "" {
					want = tt.secret
				}
			}
			if d.Contains("invisible characters") != told {
				t.Errorf("%s, secret %v: the user is told = %v, want %v\n%s", tt.name, secret, !told, told, d.Screen())
			}
			d.Press("enter")
			if got != want {
				t.Errorf("%s, secret %v: got %q, want %q", tt.name, secret, got, want)
			}
		}
	}
}

func TestAPasteThatDoesNotFit(t *testing.T) {
	var got string
	d := open(t, &modal.Edit[state]{Title: "Popup", Secret: true, Limit: 6, Submit: func(_ *ctx, v string) tea.Cmd { got = v; return nil }})
	d.Type("ab")
	paste(d, "cdefgh\n")
	d.RequireContains("Only 4 of the 6 pasted characters fit.")
	d.Press("backspace")
	d.RequireAbsent("fit") // a key takes it away
	paste(d, "f")
	d.RequireAbsent("fit")
	d.Press("enter")
	if got != "abcdef" {
		t.Errorf("got %q", got)
	}
}

func TestPasteTwiceForRepeat(t *testing.T) {
	saves := 0
	d := open(t, repeated(true, func(v string) error {
		saves++
		if v != "hunter2" {
			t.Errorf("saved %q", v)
		}
		return nil
	}))
	paste(d, "hunter2\n")
	d.RequireContains("Enter Next")
	d.Press("enter")
	paste(d, "hunter2\r\n")
	d.RequireContains("once more", "•••")
	d.Press("enter")
	if saves != 1 {
		t.Errorf("saved %d times", saves)
	}
}

func TestPasteIntoTyped(t *testing.T) {
	yes := 0
	d := open(t, &modal.Typed[state]{Title: "Popup", Word: "delete", OnConfirm: func(*ctx) tea.Cmd { yes++; return nil }})
	d.Type("de")
	paste(d, "lete\n")
	d.RequireContains("Popup", "› delete")
	if yes != 0 {
		t.Fatal("the line break accepted it")
	}
	d.Press("enter")
	if yes != 1 {
		t.Errorf("confirmed %d times", yes)
	}
}

// Pasted text is never keys, whatever is open.
func TestAPasteDoesNothingWithoutAField(t *testing.T) {
	for name, popup := range kinds(func(*ctx) tea.Cmd { t.Error("a paste accepted something"); return nil }) {
		d := open(t, popup())
		before := d.Screen()
		for _, text := range []string{"\n", "\r", "\x1b", "y\n", "q", "1\n", " ", "ctrl+b", "\x11"} {
			if name == "Edit" || name == "Typed" {
				text = "\n" // the rest goes into the field
			}
			paste(d, text)
			if after := d.Screen(); after != before || d.Quit() {
				t.Fatalf("%s: pasting %q changed\n%s\nto\n%s", name, text, before, after)
			}
		}
	}
}

// While something is looked for in a list, a paste is typed there: in one line, and never as keys.
func TestAPasteIsLookedFor(t *testing.T) {
	var moves []int
	var hooked []string
	took := 0
	cfg := harness(nil)
	cfg.Keys = dashygotui.KeyMap{Select: bind("enter", "s")}
	collect.From(cfg).Row("rows", dashygotui.Option[state]{Label: "Where To", Modal: func(*ctx) dashygotui.Modal[state] {
		c := places(&moves)
		c.OnSelect = func(*ctx, int) tea.Cmd { took++; return nil }
		return c
	}})
	collect.From(cfg).Add(
		dashygotui.Hook[state]{Msg: func(_ *ctx, msg tea.Msg) tea.Cmd {
			if p, ok := msg.(tea.PasteMsg); ok {
				hooked = append(hooked, p.Content)
			}
			return nil
		}})
	d := dashtest.New(t, cfg, 80, 24)
	d.Press("s")
	before := d.Screen()
	paste(d, "oslo") // nothing is looked for: it goes where it always went
	if d.Screen() != before || !slices.Equal(hooked, []string{"oslo"}) {
		t.Errorf("a hook has seen %q:\n%s", hooked, d.Screen())
	}
	d.Advance(100 * time.Millisecond)
	d.Press("s") // is still held down, and takes nothing: this is no text field
	d.RequireContains("Where")
	d.Advance(time.Second)
	d.Press("/")
	paste(d, "new\r\noslo\n")
	d.RequireContains("┘ /new oslo_  1 of 7 └", "[5] New Oslo")
	paste(d, "\x1b\r")
	d.RequireContains("┘ /new oslo_  1 of 7 └")
	if took > 0 || len(hooked) > 1 || !slices.Equal(moves, []int{5}) {
		t.Errorf("took %d, the hook has seen %q, and the highlight went to %v", took, hooked, moves)
	}
	d.Press("backspace", "backspace", "backspace", "backspace", "backspace")
	paste(d, "backspace") // the word, not the key
	d.RequireContains("┘ /newbackspace_  0 of 7 └")
	d.Press("down")
	before = d.Screen()
	if paste(d, "x"); d.Screen() != before { // the typing is over
		t.Errorf("a paste changed\n%s\nto\n%s", before, d.Screen())
	}
}

func TestAPasteStaysOutOfWhatIsBeneath(t *testing.T) {
	d := openBy(t, dashygotui.KeyMap{}, func(c *ctx) tea.Cmd {
		c.OpenModal(&modal.Edit[state]{Title: "Popup", Initial: "ab"})
		c.PushModal(&modal.Confirm[state]{Title: "Sure?"})
		return nil
	})
	paste(d, "cd")
	d.RequireContains("Sure?")
	d.Press("esc")
	d.RequireContains("› ab ")
}

func TestAPasteDuringASave(t *testing.T) {
	var d *dashtest.Driver
	d = open(t, &modal.Edit[state]{Title: "Popup", Save: func(context.Context, string) (string, error) {
		paste(d, "cd")
		return "", errors.New("no")
	}})
	d.Type("ab")
	d.Press("enter")
	d.RequireContains("› ab ", "✗ no")
}

func TestAPasteWhileTheTerminalIsTooSmall(t *testing.T) {
	d := open(t, &modal.Edit[state]{Title: "Popup", Initial: "ab"})
	d.Resize(10, 5)
	paste(d, "cd")
	d.Resize(80, 24)
	d.RequireContains("› ab ")
}

// The field's own key reads the clipboard, with a program of the system.
func TestThePasteKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("it needs no program there")
	}
	fake := func(script string) {
		dir := t.TempDir()
		for _, name := range []string{"wl-paste", "xclip", "xsel", "termux-clipboard-get", "pbpaste"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", dir)
	}
	fake(`printf 'hunter2\n'`)
	var got string
	d := open(t, &modal.Edit[state]{Title: "Popup", Secret: true, Submit: func(_ *ctx, v string) tea.Cmd { got = v; return nil }})
	d.Type("a")
	d.Press("ctrl+v")
	if d.Contains("No clipboard utilities") {
		t.Skip("this machine had no such program when the test began")
	}
	d.RequireContains("••••••••")
	d.RequireAbsent("hunter2", "✗")
	fake("exit 1")
	d.Press("ctrl+v")
	d.RequireContains("✗ reading the clipboard:", "••••••••")
	d.Press("enter")
	if got != "ahunter2" {
		t.Errorf("got %q", got)
	}

	// It is for the field that asked, however long it takes.
	fake(`printf 'hunter2'`)
	first := &modal.Edit[state]{Title: "First"}
	d = openBy(t, dashygotui.KeyMap{}, func(c *ctx) tea.Cmd {
		c.OpenModal(first)
		cmd := first.HandleKey(c, dashtest.KeyPress("ctrl+v"))
		c.OpenModal(&modal.Edit[state]{Title: "Second"})
		return cmd
	})
	d.RequireContains("Second")
	d.RequireAbsent("hunter2")

	d = open(t, &modal.Typed[state]{Title: "Popup", Word: "go"})
	d.Press("ctrl+v")
	d.RequireContains("› hunter2")
}

func TestPastedTextIsNotPutInTheFooter(t *testing.T) {
	d := open(t, &modal.Edit[state]{Title: "Popup", Secret: true})
	paste(d, strings.Repeat("hunter2", 40))
	d.RequireAbsent("hunter")
}
