package dashygotui_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
)

// scrollFixture is a dashboard with two scrolling views whose Body calls are
// counted by the size they were asked for. rows is what the bodies show, so a
// test changes it to change the content.
type scrollFixture struct {
	*fixture
	rows   []string
	builds map[dashygotui.Size]int
}

func numberedLines(prefix string, from, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s-%04d", prefix, from+i)
	}
	return out
}

func newScrollFixture(t *testing.T) *scrollFixture {
	t.Helper()
	f := &scrollFixture{fixture: newFixture(t), rows: numberedLines("row", 0, 100), builds: map[dashygotui.Size]int{}}
	body := func(_ *ctx, size dashygotui.Size) []string {
		f.builds[size]++
		return append([]string(nil), f.rows...)
	}
	f.reg.Add(
		dashygotui.View[state]{ID: "log", Title: "Log", Follow: true, Body: body},
		dashygotui.View[state]{ID: "text", Title: "Text", Scroll: true, Body: body,
			// "down" reaches the handler first and is left for the dashboard to scroll.
			Keys: func(_ *ctx, msg tea.KeyPressMsg) (tea.Cmd, bool) {
				if msg.String() == "w" {
					f.rows = numberedLines("typed", 0, 100)
					return nil, true
				}
				return nil, false
			}},
		dashygotui.Shortcut[state]{Key: "x", Opens: "log"},
		dashygotui.Shortcut[state]{Key: "y", Opens: "text"},
		dashygotui.Shortcut[state]{Key: "ctrl+o", Scope: dashygotui.ScopeEverywhere, Do: func(c *ctx) { c.OpenModal(cacheModal{}) }},
		dashygotui.Shortcut[state]{Key: "ctrl+t", Scope: dashygotui.ScopeEverywhere, Opens: "text"},
		dashygotui.Shortcut[state]{Key: "ctrl+l", Scope: dashygotui.ScopeEverywhere, Opens: "log"},
	)
	return f
}

// cacheModal is a pop-up that any key closes.
type cacheModal struct{}

func (cacheModal) Render(*ctx, dashygotui.Size) []string { return []string{"+pop-up+"} }
func (cacheModal) HandleKey(c *ctx, _ tea.KeyPressMsg) tea.Cmd {
	c.CloseModal()
	return nil
}

// noteMsg is a message no part of the dashboard handles.
type noteMsg struct{}

// A scrolling body can be thousands of wrapped rows, so one message and the
// frame after it must not build it again and again.
func TestScrollingBodyIsBuiltOncePerUpdate(t *testing.T) {
	for _, open := range []string{"x", "y"} { // the log, and the plain text
		f := newScrollFixture(t)
		d := f.driver(80, 24)
		d.Press(open)
		d.Screen()
		for _, step := range []struct {
			name string
			do   func()
		}{
			{"a message", func() { d.Send(noteMsg{}) }},
			{"up", func() { d.Press("up") }},
			{"pgup", func() { d.Press("pgup") }},
			{"home", func() { d.Press("home") }},
			{"down", func() { d.Press("down") }},
			{"a message, scrolled", func() { d.Send(noteMsg{}) }},
			{"an unused key", func() { d.Press("z") }},
			{"resize", func() { d.Resize(90, 30) }},
			{"end", func() { d.Press("end") }},
			{"opening a pop-up", func() { d.Press("ctrl+o") }},
			{"a message under a pop-up", func() { d.Send(noteMsg{}) }},
			{"closing the pop-up", func() { d.Press("k") }},
			{"opening the other view", func() { d.Press(map[string]string{"x": "ctrl+t", "y": "ctrl+l"}[open]) }},
			{"going back", func() { d.Press("esc") }},
		} {
			clear(f.builds)
			step.do()
			d.Screen()
			if len(f.builds) == 0 {
				t.Errorf("view %s, %s: the frame was drawn without building the body", open, step.name)
			}
			for size, n := range f.builds {
				if n != 1 {
					t.Errorf("view %s, %s: the body was built %d times for %v, want once", open, step.name, n, size)
				}
			}
		}
	}
}

// Every path that changes what a body shows must be on the very next frame, even
// when the number of rows stays the same.
func TestScrollingBodyIsNeverStale(t *testing.T) {
	type step struct {
		name string
		do   func(*scrollFixture, *dashtest.Driver)
		want string
	}
	for _, tc := range []struct {
		name  string
		open  string
		steps []step
	}{
		{"a hook changes it", "x", []step{
			{"tick", func(f *scrollFixture, d *dashtest.Driver) { d.Tick() }, "tick-0099"},
			{"message", func(f *scrollFixture, d *dashtest.Driver) { d.Send(noteMsg{}) }, "msg-0099"},
			{"tick while scrolled back", func(f *scrollFixture, d *dashtest.Driver) { d.Press("up"); d.Tick() }, "tick-0098"},
		}},
		{"the view's own key changes it", "y", []step{
			{"handled key", func(f *scrollFixture, d *dashtest.Driver) { d.Press("w") }, "typed-0000"},
			{"after a scroll key", func(f *scrollFixture, d *dashtest.Driver) { d.Press("down"); d.Tick() }, "tick-0001"},
		}},
		{"it changes with no message", "y", []step{
			{"first", func(f *scrollFixture, d *dashtest.Driver) { d.Screen(); f.rows = numberedLines("quiet", 0, 100) }, "quiet-0000"},
			{"second", func(f *scrollFixture, d *dashtest.Driver) { f.rows = numberedLines("calm", 0, 100) }, "calm-0000"},
		}},
		{"another view of the same size", "x", []step{
			{"open", func(f *scrollFixture, d *dashtest.Driver) { d.Press("ctrl+t") }, "row-0000"},
			{"back", func(f *scrollFixture, d *dashtest.Driver) { d.Press("esc") }, "row-0099"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newScrollFixture(t)
			f.reg.Add(dashygotui.Hook[state]{
				Tick: func(*ctx, time.Time) tea.Cmd { f.rows = numberedLines("tick", 0, 100); return nil },
				Msg: func(_ *ctx, msg tea.Msg) tea.Cmd {
					if _, ok := msg.(noteMsg); ok {
						f.rows = numberedLines("msg", 0, 100)
					}
					return nil
				},
			})
			d := f.driver(80, 24)
			d.Press(tc.open)
			for _, s := range tc.steps {
				s.do(f, d)
				if !d.Contains(s.want) {
					t.Fatalf("%s: the frame lacks %q:\n%s", s.name, s.want, d.Screen())
				}
			}
		})
	}
}

// A message that changes nothing makes the body be built afresh, so the frame after
// it is what the frame before it must look like, whatever led there.
func TestFrameAfterAMessageEqualsAFreshlyBuiltOne(t *testing.T) {
	f := newScrollFixture(t)
	f.reg.Add(dashygotui.Hook[state]{Tick: func(*ctx, time.Time) tea.Cmd {
		f.rows = append(f.rows, numberedLines("new", len(f.rows), 3)...)
		return nil
	}})
	d := f.driver(80, 24)
	frames := func() (first, fresh string) {
		first = d.Raw()
		d.Send(noteMsg{})
		return first, d.Raw()
	}
	keys := []string{"x", "up", "up", "pgup", "ctrl+o", "k", "ctrl+t", "down", "pgdown", "end", "up", "ctrl+l", "home", "down", "end", "esc", "home", "esc", "esc"}
	sizes := [][2]int{{80, 24}, {40, 10}, {39, 9}, {1, 1}, {200, 200}, {81, 24}}
	for i, k := range keys {
		for j, sz := range sizes {
			for name, do := range map[string]func(){
				"resize": func() { d.Resize(sz[0], sz[1]) },
				"tick":   d.Tick,
			} {
				do()
				if first, fresh := frames(); first != fresh {
					t.Fatalf("key %d, size %d, %s: the frame after the message differs from a freshly built one:\n%s\n---\n%s",
						i, j, name, dashtest.Plain(first), dashtest.Plain(fresh))
				}
			}
		}
		d.Press(k)
		if first, fresh := frames(); first != fresh {
			t.Fatalf("key %d (%s): the frame after the key differs from a freshly built one", i, k)
		}
	}
}

// RULES.md section 7: only Update changes the model. Drawing leaves every field as
// it is, on a page, in a view, scrolled back and under a pop-up.
func TestDrawingDoesNotChangeTheModel(t *testing.T) {
	f := newScrollFixture(t)
	d := f.driver(80, 24)
	model := func() any { // the model's fields as they are now
		now := reflect.ValueOf(d.Model()).Elem()
		c := reflect.New(now.Type()).Elem()
		c.Set(now)
		return c.Interface()
	}
	for _, k := range []string{"down", "x", "up", "pgup", "ctrl+o", "k", "esc", "y", "down", "end"} {
		d.Press(k)
		before := model()
		d.Raw()
		if !reflect.DeepEqual(before, model()) {
			t.Errorf("after %q, drawing changed the model", k)
		}
	}
}
