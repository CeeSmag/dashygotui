package steps_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/qr"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/text"
)

const (
	changes = "Installs the package video-tools and 11 others that it needs, which takes 94 MB on the disk."
	help    = "Lets films play in the browser on every phone. It needs the internet once."
	reason  = "the package server at packages.example.com could not be reached: check the cable, the wireless network and the clock of this computer"
	keeps   = "x stops the work at any time. What is done stays done."
	leaving = "You can leave this window: the work goes on."
)

// home is a list with everything there is to draw: a question, a long job that needs the
// administrator, a job with a long name, and an optional step.
func (m *machine) home() []addon {
	m.is["Remote"] = off
	tools := m.admin("Tools")
	tools.Help, tools.Changes = help, func(state) []string { return []string{changes} }
	short := tools.Work
	tools.Work = func(run context.Context, s state) (string, error) {
		for i := range 60 {
			fmt.Fprintf(logs.TaskOutput(run), "Get:%d http://packages.example.com stable/main libvideo%d\n", i+1, i+1)
			logs.TaskOutput(run).Progress(int64(i), 90)
		}
		return short(run, s)
	}
	return []addon{m.question("Password"), tools, m.job("Start Automatically with the Computer"), m.job("Remote")}
}

// situation is something to see in the window: how to get there, what the footer names
// then, and what the pane says, to its end.
type situation struct {
	name  string
	play  func(m *machine, d *dashtest.Driver, look func())
	keys  []string
	reads []string
}

func situations() []situation {
	begin := func(m *machine, d *dashtest.Driver) { // up to the job Tools
		m.granted, m.is["Password"] = true, good
		ticks(d, 1)
		d.Press("enter")
	}
	return []situation{
		{"before starting", func(_ *machine, _ *dashtest.Driver, look func()) { look() }, []string{"Start"},
			[]string{"Press Enter to start. This will happen, in this order:", "1. Password", "asks you", "2. Tools", changes, "3. Start Automatically with the Computer",
				"Left out: Remote. To include one, move to it and press Space.", "Before step 2 you may be asked for the administrator password of this computer, because that step changes the computer. It is asked for once.", keeps}},
		{"a step", func(_ *machine, d *dashtest.Driver, look func()) { d.Press("down", "down"); look() }, []string{"Do it"},
			[]string{help, "✗ Not set", "maybe the administrator password", changes, "Enter does this step alone. Space leaves it out."}},
		{"a step that asks", func(_ *machine, d *dashtest.Driver, look func()) { d.Press("down"); look() }, []string{"Open"},
			[]string{"your answer", "Enter opens this step alone."}},
		{"an optional step", func(_ *machine, d *dashtest.Driver, look func()) { d.Press("end"); look() }, []string{"Do it"},
			[]string{"- Off", "Optional. Space includes it, Enter does it now."}},
		{"refused", func(m *machine, d *dashtest.Driver, look func()) {
			m.is["Password"] = good
			ticks(d, 1)
			d.Press("enter")
			d.FinishExec(errors.New("exit status 1"))
			look()
		}, []string{"Again"}, []string{"! the password was wrong", "Enter tries again and goes on with the rest."}},
		{"a check-up", func(m *machine, d *dashtest.Driver, look func()) {
			m.is["Password"], m.is["Tools"] = good, dashygotui.Status{Tone: dashygotui.ToneWarn, Text: "The disk is not connected"}
			ticks(d, 1)
			look()
		}, []string{"Esc"}, []string{"Not everything is as it should be. Press Enter to put this right, in this order:", "1. Tools: The disk is not connected", changes,
			"2. Start Automatically with the Computer: Not set", "As it should be: Password.", "Left out: Remote."}},
		{"the user is needed", func(m *machine, d *dashtest.Driver, look func()) {
			m.granted = true
			d.Press("enter", "esc")
			look()
		}, []string{"Open"}, []string{"It is your turn: press Enter to open this step. Once it is done, the list goes on.", "Space leaves it out. x stops the list."}},
		{"the user is needed, first line", func(m *machine, d *dashtest.Driver, look func()) {
			m.granted = true
			d.Press("enter", "esc", "home")
			look()
		}, []string{"Open"}, []string{"Password needs you. Press Enter to open it.", "After that:", "1. Tools", changes, "Left out: Remote."}},
		{"running", func(m *machine, d *dashtest.Driver, look func()) { m.during["Tools"] = look; begin(m, d) }, []string{"Stop"},
			[]string{"66% 0:00"}},
		{"running, first line", func(m *machine, d *dashtest.Driver, look func()) {
			m.during["Tools"] = func() { d.Press("home"); look() }
			begin(m, d)
		}, []string{"Stop"}, []string{"Tools is being done. x stops it. " + leaving, "After that:", "1. Start Automatically with the Computer"}},
		{"stopping", func(m *machine, d *dashtest.Driver, look func()) {
			m.during["Tools"] = func() { d.Press("x"); look() }
			begin(m, d)
		}, []string{"Back"}, []string{"Stopping... This can take a moment."}},
		{"stopped", func(m *machine, d *dashtest.Driver, look func()) {
			m.during["Tools"] = func() { d.Press("x") }
			begin(m, d)
			look()
		}, []string{"Again"}, []string{"! stopped before it was done", "Enter tries again. Space leaves it out.", "o shows all it wrote. y copies it there, for somebody who can help."}},
		{"checking", func(m *machine, d *dashtest.Driver, look func()) { m.lame["Tools"] = true; begin(m, d); look() }, []string{"Stop"},
			[]string{"Done. Checking that it took effect...", "✗ Not set"}},
		{"failed", func(m *machine, d *dashtest.Driver, look func()) { m.fails["Tools"] = reason; begin(m, d); look() }, []string{"Again"},
			[]string{"✗ " + reason, "Enter tries again and goes on with the rest. Space leaves it out.", "o shows all it wrote."}},
		{"failed and left out", func(m *machine, d *dashtest.Driver, look func()) {
			m.fails["Tools"] = reason
			begin(m, d)
			d.Press("space")
			look()
		}, []string{"Again"}, []string{"✗ " + reason, "Left out now. Enter on the first line does the rest. Space includes it again."}},
		{"not proven", func(m *machine, d *dashtest.Driver, look func()) {
			m.lame["Tools"] = true
			begin(m, d)
			ticks(d, 20)
			look()
		}, []string{"Again"}, []string{"✗ it ran without an error, but it still says: Not set"}},
		{"out of date", func(m *machine, d *dashtest.Driver, look func()) {
			m.down = errors.New("the server does not answer")
			ticks(d, 9)
			look()
		}, []string{"Start"}, []string{"! The dashboard cannot see how things stand now, so this may be out of date: the server does not answer", "1. Password", keeps}},
		{"left out", func(m *machine, d *dashtest.Driver, look func()) {
			m.is["Password"], m.is["Tools"] = good, good
			d.Press("end", "up", "space", "home")
			ticks(d, 4)
			look()
		}, []string{"Back"}, []string{"Everything else is done.", "Left out: Start Automatically with the Computer, Remote."}},
		{"all done", func(m *machine, d *dashtest.Driver, look func()) {
			m.is["Password"], m.is["Tools"], m.is["Start Automatically with the Computer"] = good, good, good
			ticks(d, 1)
			look()
		}, []string{"Copy"}, []string{"Open this:", "http://192.0.2.1", "Left out: Remote."}},
	}
}

// consoleSafe is what the Linux console can show.
func consoleSafe(r rune) bool {
	return (r >= ' ' && r <= '~') || strings.ContainsRune("─│┌┐└┘├┤█\n", r)
}

var linesOf = regexp.MustCompile(`lines (\d+)-(\d+) of (\d+)`)

// pane returns the lines of the window's pane that are on screen, and the numbers in its
// bottom border when it scrolls.
func pane(d *dashtest.Driver) (lines []string, from, to, of int) {
	all := d.Lines()
	all = all[1 : len(all)-1]
	left, top := 0, 0
	for i, l := range all {
		r := []rune(l)
		if strings.HasPrefix(l, "╭─┐") || strings.HasPrefix(l, "┌─┐") {
			top = i
		}
		for j := 40; i == 0 && j < len(r)-2; j++ { // where the pane is beside the list
			if s := string(r[j-2 : j+3]); s == "╮ ╭─┐" || s == "┐ ┌─┐" {
				left = j
			}
		}
	}
	for _, l := range all[top:] {
		lines = append(lines, strings.TrimSpace(strings.Trim(string([]rune(l)[left:]), "│")))
	}
	if m := linesOf.FindStringSubmatch(lines[len(lines)-1]); m != nil {
		from, _ = strconv.Atoi(m[1])
		to, _ = strconv.Atoi(m[2])
		of, _ = strconv.Atoi(m[3])
	}
	return lines[1 : len(lines)-1], from, to, of
}

// read scrolls through the pane as a user does and returns all it says, on one line.
func read(t *testing.T, d *dashtest.Driver) string {
	t.Helper()
	for range 200 {
		if _, from, _, _ := pane(d); from <= 1 {
			break
		}
		d.Press("pgup")
	}
	lines, _, to, of := pane(d)
	for range 200 {
		if to == of {
			return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
		}
		d.Press("pgdown")
		more, _, now, _ := pane(d)
		if now <= to {
			t.Fatalf("PgDn does not go on:\n%s", d.Screen())
		}
		lines, to = append(lines, more[len(more)-(now-to):]...), now
	}
	t.Fatal("there is no end to it")
	return ""
}

// At every size and in both symbol sets the window is exactly as large as the terminal,
// names the key that matters now, and can be read to its end; the last is tried at three sizes.
func TestTheWindowAtEverySize(t *testing.T) {
	for _, s := range situations() {
		for _, tty := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/tty=%v", s.name, tty), func(t *testing.T) {
				t.Parallel()
				m := newMachine()
				cfg := m.config(m.home()...)
				if tty {
					cfg.Glyphs = dashygotui.GlyphsTTY
				}
				d := dashtest.New(t, cfg, 100, 30)
				looked := false
				s.play(m, d, func() {
					looked = true
					for _, cols := range []int{40, 41, 60, 79, 80, 81, 100, 200} {
						for _, rows := range []int{10, 11, 20, 30, 60} {
							d.Resize(cols, rows)
							foot := requireFrame(t, d, cols, rows, tty)
							for _, k := range append([]string{"Esc"}, s.keys...) {
								if _, _, to, of := pane(d); k == "Start" && to < of && strings.Contains(foot, "More") {
									continue // it has not been read yet
								}
								if !strings.Contains(foot, k) {
									t.Fatalf("at %dx%d the footer does not name %q:\n%s", cols, rows, k, d.Screen())
								}
							}
							if !slices.Contains([][2]int{{40, 10}, {60, 20}, {100, 30}}, [2]int{cols, rows}) {
								continue
							}
							said := read(t, d)
							if slices.Contains(s.keys, "Start") {
								requireFooter(t, d, "Start")
							}
							for _, want := range s.reads {
								if tty {
									want = strings.NewReplacer("✗", "x", "✓", "+").Replace(want)
								}
								// A long word may be broken at the end of a line.
								if !strings.Contains(strings.ReplaceAll(said, " ", ""), strings.ReplaceAll(want, " ", "")) {
									t.Fatalf("at %dx%d it does not say %q, but %q\n%s", cols, rows, want, said, d.Screen())
								}
							}
							requireFrame(t, d, cols, rows, tty)
						}
					}
				})
				if !looked {
					t.Fatal("it never came to that")
				}
			})
		}
	}
}

// requireFrame fails unless the frame is exactly that large and safe for the terminal. It
// returns the footer.
func requireFrame(t *testing.T, d *dashtest.Driver, cols, rows int, tty bool) string {
	t.Helper()
	screen := d.Screen()
	lines := strings.Split(screen, "\n")
	for i, l := range lines {
		if text.Width(l) != cols || len(lines) != rows {
			t.Fatalf("at %dx%d there are %d rows, and row %d is %d wide:\n%s", cols, rows, len(lines), i+1, text.Width(l), screen)
		}
	}
	if i := strings.IndexFunc(screen, func(r rune) bool { return !consoleSafe(r) }); tty && i >= 0 {
		t.Fatalf("at %dx%d the console cannot show %q", cols, rows, screen[i:i+3])
	}
	return lines[len(lines)-1]
}

// Twenty steps are drawn around the cursor, below the line for all of them.
func TestALongListAtEverySize(t *testing.T) {
	m := newMachine()
	var items []addon
	for i := range 20 {
		items = append(items, m.job(fmt.Sprintf("Number %d", i+1)))
	}
	d := m.start(t, items...)
	for _, cols := range []int{40, 80, 200} {
		for _, rows := range []int{10, 15, 24, 60} {
			d.Resize(cols, rows)
			d.Press("home")
			for i := range 21 {
				requireFrame(t, d, cols, rows, false)
				want := fmt.Sprintf("Number %d ", i) // the title of the pane
				if i == 0 {
					want = "Press Enter to start."
				} else if cols >= 100 {
					want = fmt.Sprintf("❯ [x] ✗ Number %d ", i)
				}
				d.RequireContains(want)
				d.Press("down")
			}
		}
	}
	d.Resize(100, 15)
	d.Press("home")
	d.RequireContains("steps 1-10 of 20")
	d.Press("end")
	d.RequireContains("steps 11-20 of 20")
}

// The list says how each step stands at every width it is drawn at, and is never cut down
// to an ellipsis. Side by side needs room for both; 80 columns have it for one.
func TestTheListShowsHowEachStepStands(t *testing.T) {
	m := newMachine()
	d := dashtest.New(t, m.config(m.home()...), 80, 24)
	d.Press("down")
	for cols := 60; cols <= 200; cols++ {
		d.Resize(cols, 24)
		d.RequireContains("Start Automatically with the Computer  Not set", "- Remote", "  Off ")
		if side := strings.Contains(d.Lines()[1], "╮ ╭"); side != (cols >= 108) {
			t.Fatalf("at %d columns, side by side is %v", cols, side)
		}
	}
	d.Resize(40, 24)
	d.RequireContains("Start Automatically with th…")
	d.RequireAbsent(" … ", "  …")
}

func TestAudit(t *testing.T) {
	m := newMachine()
	cfg := m.config(m.home()...)
	board, err := dashygotui.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if views := board.Outline().Views; !slices.Contains(views, "setup") {
		t.Fatalf("the audit does not reach the window: %q", views)
	}
	dashtest.Audit(t, cfg, dashtest.WalkOptions())
}

// Below the text stands the end of what a step has written, whole lines of it, and o shows
// the rest: the pop-up of its job, where the output is scrolled and copied.
func TestTheEndOfTheOutput(t *testing.T) {
	m := newMachine()
	m.fails["Tools"] = "no luck"
	items := m.home()
	m.granted, m.is["Password"] = true, good
	d := m.start(t, items...)
	d.Resize(80, 24)
	d.Press("o") // nothing to show yet
	d.RequireAbsent("Tools ┌")
	d.Press("enter")
	d.RequireContains("✗ no luck", "Get:60 http://packages.example.com stable/main libvideo60", "output of Tools", "o: all of it")
	d.Press("o")
	d.RequireContains("It failed: no luck", "Try again", "Copy")
	d.Press("home")
	d.RequireContains("Get:1 http")
	d.Press("y")
	if !strings.HasPrefix(m.copied, "Get:1 ") || !strings.HasSuffix(m.copied, "output of Tools\nno luck") {
		t.Errorf("copied %q", m.copied)
	}
}

func TestCopyingWhatIsNext(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"))
	d.Press("y")
	if m.copied != "" {
		t.Errorf("copied %q before all was done", m.copied)
	}
	d.Press("enter")
	ticks(d, 4)
	d.Press("y")
	if m.copied != "http://192.0.2.1" { // to be opened, so without the words around it
		t.Errorf("copied %q", m.copied)
	}
	requireFooter(t, d, "Copied, if your terminal allows it.")

	cfg := m.config(m.job("Tools"))
	cfg.Map.Pages[0].Panels[0].Items[1] = list{ID: "setup", Title: "Set Up", Items: []addon{m.job("Tools")},
		Next: func(state) []string { return []string{"Turn it on.", "Then wait."} }}
	d = dashtest.New(t, cfg, 180, 40)
	d.RequireContains("What Is Next", "Turn it on.")
	if d.Press("y"); m.copied != "Turn it on.\nThen wait." || strings.Contains(d.Raw(), "\x1b]8;") {
		t.Errorf("copied %q, or there is a link", m.copied)
	}
}

// What is next has a link and, where there is room, a code for it, whole. It comes right after
// the address: the rest is less important, and scrolls.
func TestTheCodeOfWhatIsNext(t *testing.T) {
	const to = "http://192.0.2.1"
	for _, tt := range []struct {
		cols, rows   int
		unicode, tty bool // there is room for the code
	}{
		{40, 10, false, false}, {60, 20, false, false}, {60, 21, true, false}, {60, 29, true, false}, {60, 41, true, true}, {48, 45, true, false},
		{80, 20, false, false}, {80, 21, true, false}, {100, 30, true, false}, {180, 40, true, true},
	} {
		for glyphs, room := range map[dashygotui.GlyphMode]bool{dashygotui.GlyphsUnicode: tt.unicode, dashygotui.GlyphsTTY: tt.tty} {
			m := newMachine()
			m.is["Tools"], m.is["Remote"] = good, off
			cfg := m.config(m.job("Tools"), m.job("Remote"))
			cfg.Glyphs = glyphs
			d := dashtest.New(t, cfg, tt.cols, tt.rows)
			tty, screen := glyphs == dashygotui.GlyphsTTY, d.Screen()
			for _, l := range append(qr.Lines(to, tty), "███") {
				if strings.Contains(screen, dashtest.Plain(l)) != room {
					t.Fatalf("%s at %dx%d: the code is shown: %v, whole or in part:\n%s", glyphs, tt.cols, tt.rows, !room, screen)
				}
			}
			d.RequireContains("Open this:", to)
			said := read(t, d)
			if code, rest := strings.LastIndex(said, "█"), strings.Index(said, "Left out: Remote."); rest < code || !strings.Contains(said, "To include one") {
				t.Errorf("%s at %dx%d: what is less important comes before the code, or not at all: %q", glyphs, tt.cols, tt.rows, said)
			}
			d.Press("pgup", "pgup", "pgup")
			if sent := strings.Contains(d.Raw(), ";"+to+"\a"+to+"\x1b]8;;\a"); sent == tty {
				t.Errorf("%s at %dx%d: a link is sent: %v", glyphs, tt.cols, tt.rows, sent)
			}
			if tt.cols > 40 && (!room || tt.rows >= 29) { // it takes the place of the list only where one of them must go
				d.RequireContains("Nothing is left to do")
			}
		}
	}
}

// An address can be clicked wherever the pane says it: in a help, a change, a status and the
// reason of a failure.
func TestAddressesInThePane(t *testing.T) {
	m := newMachine()
	j := m.job("Tools")
	j.Help = "It is described at https://a.example/help."
	j.Changes = func(state) []string { return []string{"Fetches https://a.example/change"} }
	m.is["Tools"] = dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Not at https://a.example/status"}
	m.fails["Tools"] = "see https://a.example/why"
	d := m.start(t, j)
	requireLink := func(names ...string) {
		t.Helper()
		for _, name := range names {
			if to := "https://a.example/" + name; !strings.Contains(d.Raw(), ";"+to+"\a"+to) {
				t.Errorf("no link to %s:\n%s", to, d.Screen())
			}
		}
	}
	requireLink("change")
	d.Press("down")
	requireLink("help", "change", "status")
	d.Press("enter")
	requireLink("why")
}

// The help screen names every key of the window, those for which the footer has no room as well.
func TestTheHelpOfTheWindow(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.home()...)
	d.Press("?")
	d.RequireContains("Help: ", "KEYS HERE", "PgUp/PgDn", "Scroll the text", "Home/End", "First, last step", "Esc/b/q")
	d.Press("esc")
	if lines := d.Lines(); strings.Contains(lines[len(lines)-1], "PgUp") || !strings.Contains(lines[len(lines)-1], "[?] Help") {
		t.Errorf("the footer: %s", lines[len(lines)-1])
	}
}

// The keys of the window, as DESIGN.md of the second part promises them, with the default
// bindings and with others.
func TestKeys(t *testing.T) {
	bind := func(names ...string) key.Binding { return key.NewBinding(key.WithKeys(names...)) }
	maps := map[string]struct {
		keys                                              dashygotui.KeyMap
		sel, says, up, down, home, end, less, more, more2 string
		leave                                             []string
	}{
		"default": {sel: "enter", says: "Enter", up: "up", down: "down", home: "home", end: "end", less: "pgup", more: "pgdown", more2: "PgDn: more", leave: []string{"esc", "b", "q"}},
		"rebound": {keys: dashygotui.KeyMap{Select: bind("l", "space"), Up: bind("i"), Down: bind("m"), Home: bind("t"), End: bind("e"), PageUp: bind("u"), PageDown: bind("n"), Back: bind("esc", "z"), Quit: bind("v")},
			sel: "l", says: "l", up: "i", down: "m", home: "t", end: "e", less: "u", more: "n", more2: "n: more", leave: []string{"esc", "z", "v"}},
		"select on Space alone": {keys: dashygotui.KeyMap{Select: bind("space")}, sel: "enter", says: "Enter", up: "up", down: "down", home: "home", end: "end", less: "pgup", more: "pgdown", more2: "PgDn: more", leave: []string{"esc"}},
	}
	for name, k := range maps {
		t.Run(name, func(t *testing.T) {
			start := func(cols, rows int) (*machine, *dashtest.Driver) {
				m := newMachine()
				cfg := m.config(m.job("Tools"), m.job("Server"), m.question("Name"))
				cfg.Keys = k.keys
				return m, dashtest.New(t, cfg, cols, rows)
			}

			for _, leave := range k.leave {
				m, d := start(180, 40)
				m.during["Tools"] = func() { d.Press(leave) }
				d.Press(k.sel) // the first line: everything
				d.RequireContains("Steps to Do")
				ticks(d, 3)
				m.requireDid(t, "Tools", "Server") // the work goes on
			}

			m, d := start(180, 40)
			d.RequireContains("Press " + k.says + " to start.")
			d.Press("space")
			requireFooter(t, d, "Space leaves one step out.")
			m.requireDid(t)
			d.Press(k.down)
			d.RequireContains(k.says+" does this step alone.", "❯ [x] ✗ Tools")
			d.Press("space")
			d.RequireContains("❯ [ ] ✗ Tools")
			d.Press("space")
			d.RequireContains("❯ [x] ✗ Tools")
			m.during["Tools"] = func() { d.Press("x") }
			d.Press(k.sel) // a step: that one
			ticks(d, 2)
			m.requireDid(t, "Tools")
			d.RequireContains("stopped before it was done", k.says+" tries again.")
			d.Press("o")
			d.RequireContains("It was stopped before it was done.")
			d.Press("esc")
			d.Press(k.end)
			d.RequireContains("❯ [x] ✗ Name", k.says+" opens this step alone.")
			d.Press(k.sel)
			d.RequireContains("The Name")
			d.Press("esc", k.up)
			d.RequireContains("❯ [x] ✗ Server")
			d.Press(k.home, k.up) // round to the last
			d.RequireContains("❯ [x] ✗ Name")
			d.Press(k.down)
			d.RequireContains("❯ Do everything that is left (3)")

			_, d = start(40, 10)
			d.RequireContains("lines 1-6 of 8", k.more2)
			d.Press(k.more)
			d.RequireContains("lines 3-8 of 8")
			d.Press(k.less)
			d.RequireContains("lines 1-6 of 8")
		})
	}
}

// A key on its way to the window does not answer the question that opens just then.
func TestAPopUpWaitsForQuietHands(t *testing.T) {
	m := newMachine()
	d := m.start(t, m.job("Tools"), m.question("Name"), m.job("Server"))
	d.Press("enter", "enter") // the second is for a window that still checks
	ticks(d, 1)
	d.RequireAbsent("The Name")
	d.RequireContains("It is your turn")
	if m.is["Name"] == good {
		t.Fatal("a question was answered that nobody has read")
	}
}

// BenchmarkFrame draws the window with the longest output there is, while the work runs
// and after it has failed.
func BenchmarkFrame(b *testing.B) {
	for _, name := range []string{"running", "failed"} {
		b.Run(name, func(b *testing.B) {
			m := newMachine()
			j := m.job("Tools")
			var d *dashtest.Driver
			j.Work = func(run context.Context, _ state) (string, error) {
				for i := range 6000 {
					fmt.Fprintf(logs.TaskOutput(run), "Get:%d http://packages.example.com stable/main libvideo%d [%d kB]\n", i, i, i)
				}
				if name == "running" {
					for b.Loop() {
						d.Raw()
					}
				}
				return "", errors.New("no luck")
			}
			d = dashtest.New(b, m.config(j), 100, 30)
			d.Press("enter")
			if name == "failed" {
				for b.Loop() {
					d.Raw()
				}
			}
		})
	}
}
