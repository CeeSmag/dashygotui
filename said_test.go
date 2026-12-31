package dashygotui_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
)

// speaker is a dashboard that says something when its row "Speak" is run, with s, or by itself.
type speaker struct {
	*dashtest.Driver
	cfg    cfg
	do     func(*ctx) tea.Cmd // what the row and the hook do
	alone  bool               // the hook is to do it, at the next tick
	down   error              // why the poll fails
	copied string
}

func newSpeaker(t *testing.T, change ...func(*cfg, *reg)) *speaker {
	s, r := &speaker{}, collect.New[state]()
	r.Row("actions", dashygotui.Hotkey[state]{Key: "s", Item: option{Label: "Speak", Run: func(c *ctx) tea.Cmd { return s.do(c) }}})
	r.OnTick(func(c *ctx, _ time.Time) tea.Cmd {
		if !s.alone {
			return nil
		}
		s.alone = false
		return s.do(c)
	})
	r.OnMsg(func(_ *ctx, msg tea.Msg) tea.Cmd {
		if strings.Contains(fmt.Sprintf("%T", msg), "lipboard") {
			s.copied = fmt.Sprint(msg)
		}
		return nil
	})
	s.cfg = baseConfig(r)
	s.cfg.Poll = func(context.Context) (state, error) { return state{}, s.down }
	for _, f := range change {
		f(&s.cfg, r)
	}
	s.Driver = dashtest.New(t, s.cfg, 100, 30)
	return s
}

// says has the user press the key that says it, and comes has it said while nobody is there.
func (s *speaker) says(f func(*ctx)) { s.does(func(c *ctx) tea.Cmd { f(c); return nil }) }
func (s *speaker) does(f func(*ctx) tea.Cmd) {
	s.do = f
	s.Press("s")
}
func (s *speaker) comes(f func(*ctx)) {
	s.do, s.alone = func(c *ctx) tea.Cmd { f(c); return nil }, true
	s.Advance(time.Hour)
}

func failing(msg string) func(*ctx) { return func(c *ctx) { c.FlashError(msg) } }

// task is a task that ends so.
func task(pending, msg string, err error) func(*ctx) tea.Cmd {
	return func(c *ctx) tea.Cmd {
		return c.RunTask("task", pending, func(context.Context) (string, error) { return msg, err })
	}
}

// deafStore saves nothing.
type deafStore struct{}

func (deafStore) Get(string, any) (bool, error) { return false, nil }
func (deafStore) Set(string, any) error         { return errors.New("disk full") }

func TestWhatTheFooterHasSaid(t *testing.T) {
	tests := map[string]struct {
		do   func(*speaker)
		want string // a line of the list, or "" when nothing is kept
	}{
		"an error":              {func(s *speaker) { s.says(failing("no such page")) }, "12:00:00 ✗ Speak: no such page"},
		"a result":              {func(s *speaker) { s.says(func(c *ctx) { c.FlashResult("Archived.", nil) }) }, "12:00:00 ✓ Speak: Archived."},
		"a warning":             {func(s *speaker) { s.says(func(c *ctx) { c.Flash("No firewall on this PC") }) }, "12:00:00   No firewall on this PC"},
		"the end of a task":     {func(s *speaker) { s.does(task("Working...", "All done.", nil)) }, "✓ Speak: All done."},
		"that failed":           {func(s *speaker) { s.does(task("Working...", "", errors.New("exit status 1"))) }, "✗ Speak: exit status 1"},
		"with the row's name":   {func(s *speaker) { s.does(task("", "", errors.New("Speak did not work"))) }, "✗ Speak did not work"},
		"a task that was ended": {func(s *speaker) { s.does(task("", "", dashygotui.ErrStopped)) }, "12:00:00   Speak: stopped before it was done"},
		"on several lines":      {func(s *speaker) { s.says(failing("first\n\tthen\x1b[2J\x07 more")) }, "✗ Speak: first then more"},
		"a failed poll":         {func(s *speaker) { s.down = errors.New("backend down"); s.Tick() }, "✗ poll failed: backend down"},
		"a failed poll while something else is in the footer": {func(s *speaker) {
			s.says(func(c *ctx) { c.Flash("Hello") })
			s.down = errors.New("backend down")
			s.Tick()
		}, "✗ poll failed: backend down"},
		"a setting that is not saved": {func(s *speaker) { s.Press("+") }, "✗ setting not saved: disk full"},

		"a number nobody has":     {func(s *speaker) { s.Type("9") }, ""},
		"a key that does nothing": {func(s *speaker) { s.Press("z") }, ""},
		"a key that comes early":  {func(s *speaker) { s.Press("?"); s.Advance(time.Millisecond); s.Press("?", "esc") }, ""},
		"nothing at all":          {func(s *speaker) { s.says(func(c *ctx) { c.Flash("") }) }, ""},
		"what is still going on": {func(s *speaker) {
			s.does(func(c *ctx) tea.Cmd {
				return c.RunTask("task", "Working...", func(context.Context) (string, error) {
					s.RequireContains("Working...")
					s.Press("s")
					s.RequireContains("still running")
					return "", nil
				})
			})
		}, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := newSpeaker(t, func(c *cfg, _ *reg) { c.Store = deafStore{} })
			tt.do(s)
			s.Press("!")
			if tt.want == "" {
				s.RequireContains("Messages", "There have been no messages since the dashboard was started.")
				return
			}
			s.RequireContains("Messages", tt.want)
			if box, _, _ := strings.Cut(s.Screen(), "└─────"); strings.Contains(box, "Working") || strings.Contains(box, "Refresh rate") {
				t.Errorf("a hint is in the list:\n%s", box)
			}
		})
	}
}

// A job that fails says why, and then so with its name before it.
func TestMoreWordsReplaceFewer(t *testing.T) {
	s := newSpeaker(t)
	then := func(say func(*ctx)) {
		s.does(func(c *ctx) tea.Cmd {
			return c.RunTask("task", "", func(context.Context) (string, error) { return "", errors.New("disk full") },
				func(c *ctx, _ result) tea.Cmd { say(c); return nil })
		})
	}
	then(failing("Back Up failed: disk full"))
	then(failing("Back Up failed: disk full"))
	s.Press("!")
	s.RequireContains("1 went wrong", "Back Up failed: disk full (2 times")
	s.Press("esc")
	then(func(c *ctx) { c.Flash("Never mind: disk full") }) // which is no error, and does not take one away
	then(failing("Call Bob"))
	s.Press("!")
	s.RequireContains("3 went wrong", "✗ Speak: Call Bob", "✗ Speak: disk full (2 times since 12:00:00)", "Never mind")
	s.Press("esc")
	then(func(c *ctx) { // what is said again, for the next task has covered it, is not new
		c.FlashError("Speak: no, disk full, disk full")
		c.FlashResult("", errors.New("disk full"))
	})
	s.Press("!")
	s.RequireContains("3 went wrong", "Speak: no, disk full, disk full (3 times", "✗ Speak: Call Bob", "Never mind")
}

// A slider says a hundred things on its way, of which the last one counts.
func TestWhatASliderSays(t *testing.T) {
	s := newSpeaker(t)
	s.says(failing("disk full"))
	s.says(func(c *ctx) {
		c.OpenModal(&modal.Slider[state]{Title: "Volume", Max: 100,
			OnChange: func(c *ctx, v int) { c.Flash(fmt.Sprintf("Volume %d%%", v)) }})
	})
	for range 60 {
		s.Press("right")
	}
	s.Press("enter", "!")
	s.RequireContains("Volume 60%", "disk full")
	s.RequireAbsent("Volume 3", " of ") // rows that are not on screen
}

func TestTheSameAgainIsCounted(t *testing.T) {
	s := newSpeaker(t)
	s.says(failing("the first"))
	for range 5000 {
		s.Advance(time.Second)
		s.says(failing("disk full"))
	}
	s.Press("!")
	s.RequireContains("2 went wrong", "13:23:20 ✗ Speak: disk full (5000 times since 12:00:01)", "12:00:00 ✗ Speak: the first")
}

// The dashboard runs for weeks. Many messages of one kind do not push out the errors, and one
// message is not a megabyte.
func TestWhatIsKeptIsBounded(t *testing.T) {
	s := newSpeaker(t)
	long := "begin " + strings.Repeat("é", 1<<19) + " the end"
	s.says(failing(long))
	for i := range 5000 {
		s.says(failing(fmt.Sprint(i, strings.Repeat(" of many", 300))))
	}
	s.says(failing(long))
	for i := range 5000 {
		s.says(func(c *ctx) { c.Flash(fmt.Sprint("note ", i, strings.Repeat(" of many", 300))) })
	}
	if n, bytes := dashygotui.Kept[state](s.Model()); n != 100 || bytes > 400_000 {
		t.Errorf("%d messages of %d bytes are kept, want 100 of 4000 at most", n, bytes)
	}
	s.Press("!")
	s.RequireContains("50 went wrong")
	s.Press("end", "y")
	if !strings.Contains(s.copied, "Speak: 4951 of many") {
		t.Errorf("the oldest is %.60q, want the 49th error before the last", s.copied)
	}
	for !strings.Contains(s.copied, "begin") {
		s.Press("up", "y")
	}
	if n := len(s.copied); n > 2100 || !strings.Contains(s.copied, "begin éé") || !strings.HasSuffix(s.copied, "éé the end") || strings.ContainsRune(s.copied, '\uFFFD') {
		t.Errorf("%d bytes of the long one are kept, from %.40q", n, s.copied)
	}
}

// tall is a pop-up of twenty rows.
type tall struct{}

func (tall) HandleKey(c *ctx, _ tea.KeyPressMsg) tea.Cmd { c.PopModal(); return nil }
func (tall) Render(*ctx, dashygotui.Size) []string       { return make([]string, 20) }

// An error is seen when it was there to be read, and somebody was as well.
func TestAnErrorThatNobodyHasSeen(t *testing.T) {
	bad := failing("disk full")
	popup := func(c *cfg, r *reg) {
		r.Shortcut(dashygotui.Shortcut[state]{Key: "n", Run: func(c *ctx) tea.Cmd {
			c.OpenModal(tall{})
			return nil
		}})
	}
	tests := map[string]struct {
		do   func(*speaker)
		want bool // the footer still says so when the user is back
	}{
		"it came while nobody was there": {func(s *speaker) {
			s.comes(bad)
			s.Advance(time.Hour)
			s.RequireContains("[!] 1 error")
			s.Press("down", "up")
		}, true},
		"three days ago": {func(s *speaker) {
			s.comes(bad)
			for range 3 * 24 {
				s.Advance(time.Hour)
			}
			s.Press("down")
		}, true},
		"many keys later": {func(s *speaker) {
			s.comes(bad)
			s.Advance(time.Hour)
			s.Type("jkjkjk")
			s.Advance(time.Hour)
			s.Press("down")
		}, true},
		"a key while it is there": {func(s *speaker) {
			s.comes(bad)
			s.Advance(2 * time.Second)
			s.RequireContains("disk full")
			s.Press("down")
		}, false},
		"a key at once, and no other":     {func(s *speaker) { s.comes(bad); s.Press("down"); s.Advance(time.Hour); s.Press("down") }, true},
		"a key at once, and one after it": {func(s *speaker) { s.comes(bad); s.Press("down"); s.Advance(8 * time.Second); s.Press("down") }, false},
		"the answer to a key": {func(s *speaker) {
			s.says(bad)
			s.RequireAbsent("1 error") // it is there itself
			s.Advance(8 * time.Second)
			s.RequireContains("[!] 1 error")
			s.Press("down")
		}, false},
		"the user went away after the key": {func(s *speaker) { s.says(bad); s.Advance(8 * time.Second); s.Advance(5 * time.Minute); s.Press("down") }, true},
		"another message took its place": {func(s *speaker) {
			s.says(func(c *ctx) { bad(c); c.Flash("Hello") })
			s.Advance(3 * time.Second)
			s.Press("down")
		}, true},
		"said again until somebody comes": {func(s *speaker) {
			for range 100 {
				s.alone, s.do = true, func(c *ctx) tea.Cmd { bad(c); return nil }
				s.Advance(time.Second)
			}
			s.Press("down")
		}, false},
		"seen, and then it comes again": {func(s *speaker) {
			s.says(bad)
			s.Advance(2 * time.Second)
			s.Press("down")
			s.comes(bad)
			s.Advance(time.Hour)
			s.Press("down")
		}, true},
		"a pop-up is over the footer": {func(s *speaker) {
			s.Resize(40, 10)
			s.Press("n")
			s.comes(bad)
			s.Advance(2 * time.Second)
			s.Press("esc")
			s.Advance(8 * time.Second)
		}, true},
		"a pop-up leaves it free": {func(s *speaker) {
			s.Resize(100, 60)
			s.Press("n")
			s.comes(bad)
			s.Advance(2 * time.Second)
			s.Press("esc")
			s.Advance(8 * time.Second)
		}, false},
		"the terminal is too small": {func(s *speaker) {
			s.Resize(30, 5)
			s.comes(bad)
			s.Advance(2 * time.Second)
			s.Press("down")
			s.Resize(100, 30)
			s.Advance(8 * time.Second)
		}, true},
		"what the user has stopped": {func(s *speaker) { s.does(task("", "", dashygotui.ErrStopped)); s.Advance(time.Hour) }, false},
		"it came while the list is open": {func(s *speaker) {
			s.Press("!")
			s.comes(bad)
			s.RequireContains("✗ disk full")
			s.Advance(time.Hour)
			s.Press("esc")
		}, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := newSpeaker(t, popup)
			tt.do(s)
			if got := s.Contains("[!] 1 error"); got != tt.want {
				t.Fatalf("the footer says that there is an error: %v, want %v\n%s", got, tt.want, s.Screen())
			}
			s.Press("!")
			if tt.want {
				s.RequireContains("❯", "disk full")
			}
			s.Press("esc")
			s.RequireAbsent("1 error") // somebody has looked
		})
	}
}

// Nobody is told twice of the same trouble, and nobody misses the next one.
func TestAPollThatFailsAllNight(t *testing.T) {
	s := newSpeaker(t)
	s.Advance(time.Hour)
	for i := range 5000 {
		s.down = fmt.Errorf("dial tcp 10.0.0.9:5432 from port %d: refused", 40000+i)
		s.Advance(time.Second)
	}
	s.RequireContains("STALE", "[!] 1 error")
	s.Press("!")
	s.RequireContains("1 went wrong")
	requireWords(t, s.Driver, "from port 44999: refused (5000 times since 13:00:01)")
	s.Press("esc")
	for i := range 200 { // now and then it works
		if s.down = nil; i%3 > 0 {
			s.down = errors.New("dial tcp 10.0.0.9:5432 from port 1: refused")
		}
		s.Advance(time.Second)
		if s.Contains("1 error") {
			t.Fatalf("the user has seen that it fails, and is told again:\n%s", s.Screen())
		}
	}
	s.down = nil
	s.Advance(time.Hour)
	s.down = errors.New("dial tcp 10.0.0.9:5432 from port 1: refused")
	s.Advance(time.Second)
	s.Advance(time.Hour)
	s.RequireContains("[!] 1 error")
}

func TestTheListOfMessages(t *testing.T) {
	s := newSpeaker(t)
	s.says(failing("seen long ago"))
	s.Advance(2 * time.Second)
	s.Press("down")
	s.comes(failing("the older one"))
	long := "a long one, " + strings.Repeat("with many words ", 12) + "to its end"
	s.comes(failing(long))
	s.comes(func(c *ctx) { c.Flash("Good night") })
	s.Advance(24 * time.Hour)
	s.says(func(c *ctx) { c.FlashResult("Good morning", nil) })
	s.RequireContains("[!] 2 errors", "✓ Good morning")
	s.Press("!")
	requireWords(t, s.Driver, long) // whole, and only that one
	s.RequireContains("3 went wrong", "❯ Jan 01 14:00 ✗ a long one", "15:00:02     ✓ Speak: Good morning", "Jan 01 15:00   Good night", "↑↓ move, y copies it, Esc closes")
	screen, last := s.Screen(), -1
	for _, m := range []string{"Speak: Good morning", "Good night", "a long one", "the older one", "seen long ago"} {
		at := strings.Index(screen, m)
		if at < last {
			t.Errorf("%q is not in its place, the newest first:\n%s", m, screen)
		}
		last = at
	}
	s.Press("y")
	if want := "2026-01-01 14:00:02 ERROR " + long; s.copied != want {
		t.Errorf("copied %q, want %q", s.copied, want)
	}
	s.RequireContains("Copied, if your terminal allows it.")
	s.Press("down", "y")
	if !strings.HasSuffix(s.copied, "the older one") {
		t.Errorf("one further down is %q", s.copied)
	}
	for _, k := range []string{"esc", "q", "b", "enter", "!"} {
		s.Advance(2 * time.Second)
		if s.Press(k); s.Contains("went wrong") {
			t.Fatalf("%s does not close it", k)
		}
		s.Press("!")
	}
	s.RequireAbsent("Copied, if your terminal allows it. (")
	s.Press("home", "y")
	if !strings.Contains(s.copied, "Good morning") {
		t.Errorf("what is said about a key is in the list: %q", s.copied)
	}
}

// One that is longer than the terminal is high can be read to its end, at every size and with
// the letters of a console.
func TestALongMessageOnASmallTerminal(t *testing.T) {
	for _, glyphs := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		s := newSpeaker(t, func(c *cfg, _ *reg) { c.Glyphs = glyphs })
		s.says(failing("the one before"))
		var all []string
		for i := range 150 {
			all = append(all, fmt.Sprintf("w%d.", i))
		}
		s.comes(failing(strings.Join(all, " ")))
		s.Resize(40, 10)
		s.Press("!")
		read := words(s.Driver)
		for i := 0; !s.Contains("the one before") && i < 200; i++ {
			s.Press("down")
			read += words(s.Driver)
		}
		for _, w := range all {
			if !strings.Contains(read, w) {
				t.Fatalf("%s is never on screen", w)
			}
		}
		s.Press("up", "end", "pgup")
		s.RequireContains("w0.")
		s.Press("pgdown")
		s.RequireAbsent("✗ w0. w1. w2. w3. w4. │") // in the list: the footer still says it
		for _, size := range [][2]int{{40, 10}, {41, 11}, {60, 20}, {80, 24}, {150, 50}, {3, 3}, {40, 60}} {
			s.Resize(size[0], size[1])
			lines := s.Lines()
			for _, l := range lines {
				if text.Width(l) != size[0] || len(lines) != size[1] {
					t.Fatalf("at %v it is %d lines, one of %d cells", size, len(lines), text.Width(l))
				}
			}
		}
	}
}

// A message that is cut off says which key shows all of it, where there is room for that and the
// key does it.
func TestAMessageThatIsCutOffSaysWhereTheRestIs(t *testing.T) {
	const long = "the disk of the storage folder is full, and so nothing that was sent since this morning has been saved"
	const more = "… [!] Read all"
	s := newSpeaker(t)
	s.says(failing(long))
	for cols, want := range map[int]bool{100: true, 60: true, 46: true, 40: false, 150: false} {
		s.Resize(cols, 20)
		foot := lastLine(s.Driver)
		if strings.HasSuffix(foot, more) != want || strings.Contains(foot, "Read all") != want || text.Width(foot) > cols {
			t.Errorf("at %d columns the footer is %q, want %q at its end: %v", cols, foot, more, want)
		}
	}
	s.Resize(100, 20)
	s.Press("!")
	s.RequireContains("has been saved") // the pop-up; and the key does nothing more now
	if foot := lastLine(s.Driver); strings.Contains(foot, "Read all") {
		t.Errorf("over a pop-up the footer is %q", foot)
	}

	s = newSpeaker(t, func(_ *cfg, r *reg) { r.Shortcut(dashygotui.Shortcut[state]{Key: "!", Do: func(*ctx) {}}) })
	s.says(failing(long))
	if foot := lastLine(s.Driver); strings.Contains(foot, "Read all") {
		t.Errorf("the key is the application's, and the footer is %q", foot)
	}

	s = newSpeaker(t)
	s.does(func(c *ctx) tea.Cmd {
		return c.RunTask("task", long, func(context.Context) (string, error) {
			if foot := lastLine(s.Driver); !strings.Contains(foot, "the disk") || strings.Contains(foot, "Read all") {
				t.Errorf("a message for the time of a task is not kept, so there is no more of it to read, and the footer is %q", foot)
			}
			return "", nil
		})
	})
	s.comes(failing("another one"))
	s.Advance(time.Hour)
	s.says(func(c *ctx) { c.Flash(long) })
	if foot := lastLine(s.Driver); strings.Contains(foot, "Read all") || !strings.HasSuffix(foot, "[!] 1 error") {
		t.Errorf("beside an error, which names the key, the footer is %q", foot)
	}
}

func TestTheKeyOfTheMessagesGivesWay(t *testing.T) {
	mine := ""
	do := func(name string) func(*ctx) { return func(*ctx) { mine = name } }
	view := dashygotui.View[state]{ID: "v", Title: "View", Body: func(*ctx, dashygotui.Size) []string { return nil },
		Hints: func(*ctx) []hint { return []hint{{Key: "!", Label: "Shout"}} },
		Keys: func(_ *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
			if msg.String() == "!" {
				mine = "view"
			}
			return nil, msg.String() == "!"
		}}
	tests := map[string]struct {
		change func(*cfg, *reg)
		before func(*speaker)
		want   string // what has the key, or "" for the list
		offers bool
	}{
		"nothing else has it": {offers: true},
		"a shortcut":          {change: func(_ *cfg, r *reg) { r.Shortcut(dashygotui.Shortcut[state]{Key: "!", Do: do("shortcut")}) }, want: "shortcut"},
		"a hotkey": {change: func(_ *cfg, r *reg) {
			r.Row("actions", dashygotui.Hotkey[state]{Key: "!", Item: option{Label: "Mine", Do: do("hotkey")}})
		}, want: "hotkey"},
		"a view":        {change: func(c *cfg, r *reg) { r.View(view); c.StartView = []string{"v"} }, want: "view"},
		"another key":   {change: func(c *cfg, _ *reg) { c.Keys.Messages = off("m") }, want: "nothing"},
		"from the help": {before: func(s *speaker) { s.Press("?"); s.RequireContains("!", "past messages") }},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := newSpeaker(t, func(c *cfg, r *reg) {
				if tt.change != nil {
					tt.change(c, r)
				}
			})
			s.comes(failing("disk full"))
			s.Advance(time.Hour)
			if mine = ""; tt.before != nil {
				tt.before(s)
			}
			if got := s.Contains("[!] 1 error"); got != tt.offers {
				t.Errorf("the footer offers it: %v, want %v\n%s", got, tt.offers, s.Screen())
			}
			s.Press("!")
			if open := s.Contains("1 went wrong"); open != (tt.want == "") || mine != tt.want && tt.want != "nothing" {
				t.Errorf("the list is open: %v, and the key did %q; want %q\n%s", open, mine, tt.want, s.Screen())
			}
		})
	}

	s := newSpeaker(t)
	s.comes(failing("disk full"))
	s.Press("?", "!", "esc")
	s.RequireContains("Help: ") // one step back
	s.Press("esc")
	s.RequireAbsent("Help: ")
}

// While a pop-up is open the key does nothing, so the footer says that there is an error and
// does not name the key.
func TestAnErrorBehindAPopUp(t *testing.T) {
	s := newSpeaker(t, func(_ *cfg, r *reg) {
		r.Shortcut(dashygotui.Shortcut[state]{Key: "e", Do: func(c *ctx) { c.OpenModal(&modal.Edit[state]{Title: "A Name"}) }})
	})
	s.Press("e")
	s.comes(failing("disk full"))
	s.RequireContains("✗ disk full") // in the footer, under it
	s.Advance(time.Hour)
	s.RequireContains("1 error")
	s.RequireAbsent("[!]")
	s.Press("!")
	s.RequireContains("A Name", "› !")
	s.Press("esc")
	s.RequireContains("[!] 1 error")
	s.Resize(40, 10)
	s.RequireContains("[!] 1 error", "[?] [q] Quit")
}

// Where there is no room the mark gets shorter, and gives way only to what a view is about.
func TestTheMarkWhereThereIsLittleRoom(t *testing.T) {
	view := dashygotui.View[state]{ID: "v", Title: "View", Body: func(*ctx, dashygotui.Size) []string { return nil },
		Hints: func(*ctx) []hint {
			return []hint{{Key: "x", Label: "Begin it", Prio: 96}, {Key: "z", Label: "Less so", Prio: 62}}
		}}
	s := newSpeaker(t, func(c *cfg, r *reg) { r.View(view); c.StartView = []string{"v"} })
	s.comes(failing("disk full"))
	s.Advance(time.Hour)
	for cols, want := range map[int][2]string{
		80: {"[x] Begin it [z] Less so [/] Find [?] Help [Esc/b/q] Back", "[!] 1 error"},
		45: {"[x] Begin it [?] [Esc] Back", "[!]"},
		40: {"[x] Begin it [?] [Esc] Back", "Back"},
	} {
		s.Resize(cols, 10)
		if foot := lastLine(s.Driver); !strings.Contains(foot, want[0]) || !strings.HasSuffix(foot, want[1]) {
			t.Errorf("at %d columns the footer is %q, want %q and %q at the end", cols, foot, want[0], want[1])
		}
	}
}

// Who wants to leave reads in the question what has gone wrong.
func TestAnErrorInTheQuestionWhetherToLeave(t *testing.T) {
	s := newSpeaker(t)
	s.does(func(c *ctx) tea.Cmd {
		return c.RunTask("task", "Working...", func(context.Context) (string, error) {
			s.Advance(3 * time.Second)
			s.Press("q", "enter")
			s.Advance(3 * time.Second)
			s.Press("enter")
			return "", errors.New("disk full")
		})
	})
	s.Advance(time.Hour)
	requireWords(t, s.Driver, "Speak failed: disk full.")
	s.Press("esc")
	s.RequireAbsent("1 error", "disk full")
	s.Press("!")
	s.RequireContains("✗ Speak: disk full")
}
