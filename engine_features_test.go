package dashygotui_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/text"
)

// sink collects the messages a Sender is given.
type sink struct {
	mu   sync.Mutex
	msgs []tea.Msg
}

func (s *sink) Send(m tea.Msg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, m)
}

func (s *sink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.msgs)
}

func TestNotifyPollsAtOnce(t *testing.T) {
	f := newFixture(t)
	d := f.driver(120, 40)
	before := f.polls
	d.Notify() // no tick, no key: the outside world pushed
	if f.polls != before+1 {
		t.Fatalf("polls = %d, want %d", f.polls, before+1)
	}
	d.RequireContains(fmt.Sprintf("count=%d", f.polls))
}

func TestNotifyDuringAPollPollsAgain(t *testing.T) {
	f := newFixture(t)
	var drv *dashtest.Driver
	f.cfg.Poll = func(context.Context) (state, error) {
		f.polls++
		if f.polls == 2 && drv != nil {
			drv.Notify() // the data changed while this poll was reading it
		}
		return state{Count: f.polls}, nil
	}
	drv = f.driver(120, 40)
	drv.Advance(time.Second) // poll 2, which notifies, then one more poll
	if f.polls != 3 {
		t.Fatalf("polls = %d, want 3 (the notification during poll 2 must not be lost)", f.polls)
	}
}

func TestNotifyIsHarmlessWhenNotRunning(t *testing.T) {
	r := collect.New[state]()
	dash, err := dashygotui.New(baseConfig(r))
	if err != nil {
		t.Fatal(err)
	}
	dash.Notify() // not attached: must neither block nor panic
}

func TestAttachAndDetach(t *testing.T) {
	r := collect.New[state]()
	dash, err := dashygotui.New(baseConfig(r))
	if err != nil {
		t.Fatal(err)
	}
	s := &sink{}
	detach := dash.Attach(s)
	dash.Notify()
	dash.Notify()
	if s.count() != 2 {
		t.Fatalf("delivered %d messages, want 2", s.count())
	}
	detach()
	dash.Notify()
	if s.count() != 2 {
		t.Fatalf("a detached dashboard still delivered (%d messages)", s.count())
	}
}

func TestNotifyFromManyGoroutines(t *testing.T) {
	r := collect.New[state]()
	dash, err := dashygotui.New(baseConfig(r))
	if err != nil {
		t.Fatal(err)
	}
	s := &sink{}
	defer dash.Attach(s)()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				dash.Notify()
			}
		}()
	}
	wg.Wait()
	if s.count() != 400 {
		t.Fatalf("delivered %d, want 400", s.count())
	}
}

// longView registers a scrolling view of n numbered lines and a shortcut "v"
// that opens it. It records the sizes Body was asked for.
func longView(f *fixture, n int, sizes *[]dashygotui.Size) {
	f.reg.View(dashygotui.View[state]{
		ID: "long", Title: "Long", Mode: "LONG", Scroll: true,
		Body: func(_ *ctx, size dashygotui.Size) []string {
			if sizes != nil {
				*sizes = append(*sizes, size)
			}
			out := make([]string, n)
			for i := range out {
				out[i] = fmt.Sprintf("row-%03d", i+1)
			}
			return out
		},
	})
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "v", Run: func(c *ctx) tea.Cmd { _ = c.OpenView("long"); return nil }})
}

func TestScrollingViewScrollsAndDrawsABar(t *testing.T) {
	f := newFixture(t)
	longView(f, 100, nil)
	d := f.driver(60, 20) // body = 18 rows
	d.Press("v")
	d.RequireContains("row-001", "row-018", "Scroll")
	d.RequireAbsent("row-019")
	if !strings.Contains(d.Screen(), "■") {
		t.Errorf("a scrollable body should draw a scroll bar:\n%s", d.Screen())
	}

	d.Press("down", "down", "down")
	d.RequireContains("row-004", "row-021")
	d.RequireAbsent("row-001")
	d.Press("pgdown")
	d.RequireAbsent("row-004")
	d.Press("end")
	d.RequireContains("row-100")
	d.RequireAbsent("row-001")
	d.Press("down", "down") // stops at the end
	d.RequireContains("row-100")
	d.Press("home")
	d.RequireContains("row-001")
	d.Press("up") // stops at the top
	d.RequireContains("row-001")
}

func TestScrollBarThumbMovesWithThePosition(t *testing.T) {
	f := newFixture(t)
	longView(f, 100, nil)
	d := f.driver(60, 20)
	d.Press("v")
	thumbRows := func() (first, last int) {
		first, last = -1, -1
		for i, l := range d.Lines() {
			if strings.HasSuffix(strings.TrimRight(l, " "), "■") {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		return first, last
	}
	top, _ := thumbRows()
	d.Press("end")
	_, bottom := thumbRows()
	if top < 0 || bottom < 0 {
		t.Fatalf("no scroll bar thumb found:\n%s", d.Screen())
	}
	if bottom <= top+4 {
		t.Errorf("the thumb should travel: top at %d, bottom at %d", top, bottom)
	}
}

func TestScrollingViewThatFitsHasNoBarAndFullWidth(t *testing.T) {
	f := newFixture(t)
	var sizes []dashygotui.Size
	longView(f, 5, &sizes)
	d := f.driver(60, 20)
	d.Press("v")
	d.RequireContains("row-005")
	if len(sizes) == 0 {
		t.Fatal("Body was never called")
	}
	if strings.Contains(d.Screen(), "■") {
		t.Error("nothing to scroll, so no scroll bar")
	}
	for _, s := range sizes {
		if s.Cols != 60 {
			t.Errorf("Body was given %d columns; with nothing to scroll it should get all 60", s.Cols)
		}
	}
	d.RequireAbsent("Scroll") // and no scroll hint
}

func TestScrollingBodyLosesOneColumnForTheBar(t *testing.T) {
	f := newFixture(t)
	var sizes []dashygotui.Size
	longView(f, 100, &sizes)
	d := f.driver(60, 20)
	d.Press("v")
	d.Screen() // Body runs when the frame is drawn
	if len(sizes) == 0 {
		t.Fatal("Body was never called")
	}
	last := sizes[len(sizes)-1]
	if last.Cols != 59 || last.Rows != 18 {
		t.Errorf("Body size = %+v, want 59x18", last)
	}
}

func TestScrollingViewStartsAtTheTopEachTime(t *testing.T) {
	f := newFixture(t)
	longView(f, 100, nil)
	d := f.driver(60, 20)
	d.Press("v", "end")
	d.Press("esc", "v")
	d.RequireContains("row-001")
}

// twoViews is a view with 100 rows, "l", and one that follows its *n rows, "t". Each can be opened
// over the other.
func twoViews(t *testing.T, n *int) *dashtest.Driver {
	f := newFixture(t)
	for key, rows := range map[string]*int{"l": new(100), "t": n} {
		f.reg.View(dashygotui.View[state]{ID: key, Title: key, Scroll: true, Tail: key == "t",
			Body: func(*ctx, dashygotui.Size) []string { return numberedLines("row", 1, *rows) }})
		f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "ctrl+" + key, Scope: dashygotui.ScopeEverywhere, Opens: key})
	}
	return f.driver(60, 20) // 18 rows
}

// A view that another one was opened over is where it was left, like the cursor of a page.
func TestAScrollingViewIsWhereItWasOnTheWayBack(t *testing.T) {
	n := 100
	d := twoViews(t, &n)
	d.Press("ctrl+l", "down", "down", "ctrl+t")
	d.RequireContains("row-0100") // the other has a place of its own
	d.Press("up", "up", "up", "up", "up", "ctrl+l")
	d.RequireContains("row-0001")
	n = 130 // rows arrive beneath
	d.Advance(time.Second)
	d.Press("esc")
	d.RequireContains("row-0078", "row-0095")
	d.RequireAbsent("row-0096")
	d.Press("esc")
	d.RequireContains("row-0003", "row-0020")
	d.Press("esc", "ctrl+l") // left and opened again it starts afresh
	d.RequireContains("row-0001")
}

// One that follows its end still does, and none is scrolled further than its rows go now.
func TestATailViewFollowsOnTheWayBack(t *testing.T) {
	n := 100
	d := twoViews(t, &n)
	d.Press("ctrl+t", "ctrl+l")
	n = 130
	d.Press("esc")
	d.RequireContains("row-0130", "row-0113")
	d.Press("home", "ctrl+l")
	n = 20
	d.Press("esc")
	d.RequireContains("row-0001", "row-0018")
}

func TestScrollingViewSurvivesEverySize(t *testing.T) {
	f := newFixture(t)
	longView(f, 100, nil)
	d := f.driver(60, 20)
	d.Press("v", "pgdown", "end")
	for _, sz := range [][2]int{{1, 1}, {20, 6}, {39, 9}, {40, 10}, {60, 14}, {200, 80}} {
		d.Resize(sz[0], sz[1])
		d.Press("down", "pgup", "end")
		lines := d.Lines()
		if len(lines) != sz[1] {
			t.Fatalf("%dx%d: %d rows", sz[0], sz[1], len(lines))
		}
		for _, l := range lines {
			if w := text.Width(l); w != sz[0] {
				t.Fatalf("%dx%d: a row is %d wide", sz[0], sz[1], w)
			}
		}
	}
}

func TestScrollNeedsABody(t *testing.T) {
	r := collect.New[state]()
	r.View(dashygotui.View[state]{ID: "v", Title: "V", Scroll: true})
	if msg := errText(t, withRegistry(r)); !strings.Contains(msg, "has no Body") {
		t.Errorf("error = %q, want it to say the view has no Body", msg)
	}
}

func withRegistry(r *reg) cfg { return baseConfig(r) }

func TestViewHooksFireOnOpenAndBack(t *testing.T) {
	f := newFixture(t)
	hook := func(name string) func(*ctx) tea.Cmd {
		return func(*ctx) tea.Cmd { f.log = append(f.log, name); return nil }
	}
	f.reg.View(dashygotui.View[state]{
		ID: "a", Title: "A", Body: func(*ctx, dashygotui.Size) []string { return []string{"view a"} },
		OnEnter: hook("enter a"), OnLeave: hook("leave a"),
	})
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "a", Run: func(c *ctx) tea.Cmd { _ = c.OpenView("a"); return nil }})
	d := f.driver(80, 24)
	d.Press("a")
	d.Press("a") // pressing the shortcut again inside the view does not re-enter it
	d.Press("esc")
	d.Press("a", "esc")
	if got := strings.Join(f.log, ", "); got != "enter a, leave a, enter a, leave a" {
		t.Fatalf("hooks = %q", got)
	}
}

func TestViewHooksNestedAndGotoPage(t *testing.T) {
	f := newFixture(t)
	hook := func(name string) func(*ctx) tea.Cmd {
		return func(*ctx) tea.Cmd { f.log = append(f.log, name); return nil }
	}
	f.reg.View(dashygotui.View[state]{
		ID: "b", Title: "B", Body: func(*ctx, dashygotui.Size) []string { return []string{"view b"} },
		OnEnter: hook("enter b"), OnLeave: hook("leave b"),
	})
	f.reg.View(dashygotui.View[state]{
		ID: "a", Title: "A", Body: func(*ctx, dashygotui.Size) []string { return []string{"view a"} },
		OnEnter: hook("enter a"), OnLeave: hook("leave a"),
		Keys: func(c *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
			switch msg.String() {
			case "x":
				_ = c.OpenView("b")
				return nil, true
			case "g":
				c.GotoPage("theme")
				return nil, true
			}
			return nil, false
		},
	})
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "a", Run: func(c *ctx) tea.Cmd { _ = c.OpenView("a"); return nil }})
	d := f.driver(80, 24)

	step := func(want string, keys ...string) {
		t.Helper()
		f.log = nil
		d.Press(keys...)
		if got := strings.Join(f.log, ", "); got != want {
			t.Fatalf("after %v: hooks = %q, want %q", keys, got, want)
		}
	}
	step("enter a", "a")
	step("leave a, enter b", "x")
	step("leave b, enter a", "esc") // back to a: a is visible again
	step("leave a", "esc")
	step("enter a", "a")
	step("leave a", "g") // jumping to a page leaves the view
	d.RequireAbsent("view a")
}

func TestViewHookCommandsRun(t *testing.T) {
	f := newFixture(t)
	f.reg.View(dashygotui.View[state]{
		ID: "a", Title: "A", Body: func(*ctx, dashygotui.Size) []string { return []string{"view a"} },
		OnEnter: func(c *ctx) tea.Cmd {
			return c.RunTask("enter", "", func(context.Context) (string, error) { return "probe started", nil })
		},
	})
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "a", Run: func(c *ctx) tea.Cmd { _ = c.OpenView("a"); return nil }})
	d := f.driver(80, 24)
	d.Press("a")
	d.RequireContains("probe started") // the command OnEnter returned was executed
}

func fallbackConfig(f *fixture) {
	f.cfg.Map.Pages[0].Fallback = func(c *ctx, size dashygotui.Size) []string {
		return []string{fmt.Sprintf("summary %dx%d count=%d", size.Cols, size.Rows, c.State().Count)}
	}
	f.cfg.Map.Pages[0].FallbackBelow = dashygotui.Size{Cols: 70, Rows: 16}
}

func TestPageFallbackReplacesTheLayoutWhenSmall(t *testing.T) {
	f := newFixture(t)
	fallbackConfig(f)
	d := f.driver(120, 40)
	d.RequireContains("Stats")
	d.RequireAbsent("summary")

	d.Resize(120, 12) // too short
	d.RequireContains("summary 116x", "Monitor")
	d.RequireAbsent("Stats")

	d.Resize(60, 40) // too narrow
	d.RequireContains("summary")

	d.Resize(120, 40)
	d.RequireContains("Stats")
	d.RequireAbsent("summary")
}

func TestPageFallbackIsReadOnly(t *testing.T) {
	f := newFixture(t)
	fallbackConfig(f)
	f.cfg.Map.Pages[1].Fallback = f.cfg.Map.Pages[0].Fallback
	f.cfg.Map.Pages[1].FallbackBelow = dashygotui.Size{Rows: 16}
	d := f.driver(120, 12)
	d.Press("tab") // the setup page, which also falls back at this size
	d.RequireContains("summary")
	d.Press("enter", "down", "enter")
	d.Type("1")
	d.Press("enter")
	if len(f.log) != 0 {
		t.Fatalf("options ran while hidden behind the fallback: %v", f.log)
	}
	d.Resize(120, 40) // room again: the options work
	d.Type("1")
	d.Press("enter")
	if got := strings.Join(f.log, ","); got != "backup" {
		t.Errorf("log = %q, want backup", got)
	}
}

func TestPageFallbackRespectsEachDimension(t *testing.T) {
	f := newFixture(t)
	f.cfg.Map.Pages[0].Fallback = func(*ctx, dashygotui.Size) []string { return []string{"summary"} }
	f.cfg.Map.Pages[0].FallbackBelow = dashygotui.Size{Rows: 20} // only the height matters
	d := f.driver(40, 40)
	d.RequireAbsent("summary")
	d.Resize(40, 15)
	d.RequireContains("summary")
}

func TestPageFallbackNeedsASize(t *testing.T) {
	r := collect.New[state]()
	c := baseConfig(r)
	c.Map.Pages[0].Fallback = func(*ctx, dashygotui.Size) []string { return nil }
	if msg := errText(t, c); !strings.Contains(msg, "FallbackBelow") {
		t.Errorf("error = %q", msg)
	}
	c = baseConfig(collect.New[state]())
	c.Map.Pages[0].FallbackBelow = dashygotui.Size{Cols: 10}
	if msg := errText(t, c); !strings.Contains(msg, "no Fallback") {
		t.Errorf("error = %q", msg)
	}
}

func TestPageFallbackFitsEverySize(t *testing.T) {
	f := newFixture(t)
	fallbackConfig(f)
	f.cfg.Map.Pages[0].FallbackBelow = dashygotui.Size{Cols: 300, Rows: 300} // always
	d := f.driver(80, 24)
	for _, sz := range [][2]int{{1, 1}, {20, 6}, {39, 9}, {40, 10}, {80, 24}, {200, 80}} {
		d.Resize(sz[0], sz[1])
		lines := d.Lines()
		if len(lines) != sz[1] {
			t.Fatalf("%dx%d: %d rows", sz[0], sz[1], len(lines))
		}
		for _, l := range lines {
			if w := text.Width(l); w != sz[0] {
				t.Fatalf("%dx%d: a row is %d wide", sz[0], sz[1], w)
			}
		}
	}
}

// tailView registers a Tail view whose length the test controls.
func tailView(f *fixture, n *int) {
	f.reg.View(dashygotui.View[state]{
		ID: "tail", Title: "Tail", Mode: "TAIL", Scroll: true, Tail: true,
		Body: func(*ctx, dashygotui.Size) []string {
			out := make([]string, *n)
			for i := range out {
				out[i] = fmt.Sprintf("row-%03d", i+1)
			}
			return out
		},
	})
	f.reg.Shortcut(dashygotui.Shortcut[state]{Key: "v", Run: func(c *ctx) tea.Cmd { _ = c.OpenView("tail"); return nil }})
}

func TestTailViewStartsAtTheBottomAndFollows(t *testing.T) {
	f := newFixture(t)
	n := 100
	tailView(f, &n)
	d := f.driver(60, 20) // 18 rows
	d.Press("v")
	d.RequireContains("row-100", "row-083")
	d.RequireAbsent("row-082", "row-001")
	n = 110 // rows arrive while live: the view follows
	d.Advance(time.Second)
	d.RequireContains("row-110", "row-093")
	d.RequireAbsent("row-092")
}

func TestTailViewHoldsItsPlaceWhenScrolledBack(t *testing.T) {
	f := newFixture(t)
	n := 100
	tailView(f, &n)
	d := f.driver(60, 20)
	d.Press("v", "up", "up", "up", "up", "up") // five rows back
	d.RequireContains("row-095", "row-078")
	d.RequireAbsent("row-096")
	d.RequireContains("Live") // the way back is advertised

	n = 130 // thirty rows arrive
	d.Advance(time.Second)
	d.RequireContains("row-095", "row-078") // still reading the same lines
	d.RequireAbsent("row-130")

	d.Press("down") // one row towards the present
	d.RequireContains("row-096")
	d.Press("end") // back to live
	d.RequireContains("row-130", "row-113")
	d.RequireAbsent("Live")
}

func TestTailViewHomeGoesToTheOldestAndStops(t *testing.T) {
	f := newFixture(t)
	n := 100
	tailView(f, &n)
	d := f.driver(60, 20)
	d.Press("v", "home")
	d.RequireContains("row-001", "row-018")
	d.RequireAbsent("row-019")
	d.Press("up", "up") // already at the oldest
	d.RequireContains("row-001")
	d.Press("pgdown")
	d.RequireContains("row-018")
}

func TestTailNeedsScroll(t *testing.T) {
	r := collect.New[state]()
	r.View(dashygotui.View[state]{ID: "v", Title: "V", Tail: true,
		Body: func(*ctx, dashygotui.Size) []string { return nil }})
	if msg := errText(t, withRegistry(r)); !strings.Contains(msg, "Tail") {
		t.Errorf("error = %q", msg)
	}
}
