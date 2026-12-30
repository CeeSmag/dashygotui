package dashygotui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// readings are n fields, whose first shows v.
func readings(n int, v *float64) func(*ctx) []panel.Field {
	return func(*ctx) []panel.Field {
		fields := []panel.Field{{Label: "First", Meter: v, Note: "a note"}}
		for i := 1; i < n; i++ {
			fields = append(fields, panel.Field{Label: fmt.Sprintf("Field %d", i+1), Value: "value"})
		}
		return fields[:n]
	}
}

// stacked is a dashboard of one page with w above a panel of rows.
func stacked(w widget) cfg {
	return cfg{Map: mapT{Pages: []pageT{{Title: "Main", Layout: dashygotui.LayoutRows, Panels: []panelT{
		{Widget: w}, {Title: "Below", Items: []addonT{validOption("x")}},
	}}}}}
}

// heightOf is how many rows the first panel of the page is tall.
func heightOf(t *testing.T, d *dashtest.Driver) int {
	t.Helper()
	top := -1
	for i, l := range d.Lines() {
		switch {
		case strings.Contains(l, "Numbers"):
			top = i
		case strings.Contains(l, "Below"):
			return i - top
		}
	}
	t.Fatalf("the panels are not there:\n%s", d.Screen())
	return 0
}

// A panel of fields is as tall as they need, and stays so while the numbers change.
func TestAWidgetIsAsTallAsItsFields(t *testing.T) {
	t.Parallel()
	draw := func(*ctx, dashygotui.Size) []string { return nil }
	v := 50.0
	tests := []struct {
		name string
		w    widget
		want int
	}{
		{"fields", widget{Fields: readings(4, &v)}, 6},
		{"no fields", widget{Fields: readings(0, &v)}, 3}, // the least a panel gets
		{"a height of its own", widget{Fields: readings(4, &v), MinHeight: 9}, 9},
		{"fields and a graph", widget{Fields: readings(4, &v), Render: draw}, 11},
		{"many fields and a graph", widget{Fields: readings(12, &v), Render: draw}, 14},
		{"a graph", widget{Render: draw}, 11},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.w.Title = "Numbers"
			d := dashtest.New(t, stacked(tt.w), 60, 40)
			for _, v = range []float64{0, 9.96, 100, -1, 1e6} {
				if got := heightOf(t, d); got != tt.want {
					t.Errorf("at %v it is %d rows tall, want %d:\n%s", v, got, tt.want, d.Screen())
				}
			}
		})
	}
}

// With both, Render draws below the fields, in the rows they leave, and is not asked
// when they leave none.
func TestAWidgetWithFieldsAndRender(t *testing.T) {
	t.Parallel()
	v := 50.0
	var got []dashygotui.Size
	c := cfg{Map: mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{{Widget: widget{Title: "Numbers", Fields: readings(3, &v),
		Render: func(_ *ctx, size dashygotui.Size) []string {
			got = append(got, size)
			return []string{panel.Divider("GRAPH"), strings.Repeat("#", size.Cols)}
		}}}}}}}}
	d := dashtest.New(t, c, 80, 24)
	d.RequireContains("First", "50.0%", "Field 3  value", "├── GRAPH ──", "│ #####")
	lines := d.Lines()
	for i, l := range lines {
		if strings.Contains(l, "Field 3") && !strings.Contains(lines[i+1], "GRAPH") {
			t.Errorf("the graph is not right below the fields:\n%s", d.Screen())
		}
	}
	for rows := 10; rows <= 24; rows++ {
		got = nil
		d.Resize(80, rows)
		screen := d.Screen()
		inner := strings.Count(screen, "\n") + 1 - 3 - 2 // header, tab bar and footer; borders
		if len(got) != 1 || got[0].Cols != text.Width(lines[0])-4 || got[0].Rows != inner-3 {
			t.Errorf("at %d rows Render was asked for %v, want once for %d rows", rows, got, inner-3)
		}
	}
	c.Map.Pages[0].Panels[0].Widget.Fields = readings(5, &v)
	got = nil
	dashtest.New(t, c, 80, 10).RequireContains("Field 5")
	if len(got) != 0 {
		t.Errorf("Render was asked for %v though the fields leave no room", got)
	}
}

// Fields is asked for once a frame, so the panel is as tall as what it draws even when
// the answer is another one each time.
func TestFieldsAreAskedForOnceAFrame(t *testing.T) {
	t.Parallel()
	calls, v := 0, 1.0
	d := dashtest.New(t, stacked(widget{Title: "Numbers", Fields: func(c *ctx) []panel.Field { calls++; return readings(3, &v)(c) }}), 60, 30)
	calls = 0
	_ = d.Raw()
	if calls != 1 {
		t.Errorf("%d calls for a frame, want 1", calls)
	}
}

// Whatever the terminal's size, fields of any kind leave the frame whole.
func TestFieldsAtEverySize(t *testing.T) {
	t.Parallel()
	v := 41.5
	fields := func(c *ctx) []panel.Field {
		return append(readings(6, &v)(c), panel.Field{Label: "日本語", Value: strings.Repeat("長い", 80), More: []string{"never"}},
			panel.Field{Label: "Error", Value: c.Theme().Red.Render("two\nlines")}, panel.Field{})
	}
	for _, mode := range []dashygotui.GlyphMode{dashygotui.GlyphsUnicode, dashygotui.GlyphsTTY} {
		c := cfg{Glyphs: mode, Map: mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{
			{Widget: widget{Title: "One", Fields: fields}},
			{Widget: widget{Title: "Two", Fields: fields, Render: func(*ctx, dashygotui.Size) []string { return []string{"more"} }}},
			{Widget: widget{Title: "Three", Fields: fields}}, {Widget: widget{Title: "Four", Fields: fields}},
		}}}}}
		d := dashtest.New(t, c, 80, 24)
		for _, cols := range []int{1, 7, 39, 40, 41, 47, 59, 60, 61, 73, 99, 100, 131} {
			for _, rows := range []int{1, 9, 10, 11, 14, 19, 26, 40} {
				d.Resize(cols, rows)
				lines := d.Lines()
				if len(lines) != rows {
					t.Fatalf("%dx%d: %d rows", cols, rows, len(lines))
				}
				for i, l := range lines {
					if text.Width(l) != cols {
						t.Fatalf("%dx%d: row %d is %d wide: %q", cols, rows, i+1, text.Width(l), l)
					}
				}
			}
		}
	}
}

func TestAWidgetNeedsFieldsOrRender(t *testing.T) {
	t.Parallel()
	got := errText(t, stacked(widget{Title: "Numbers", Tick: nil}))
	if !strings.Contains(got, `widget "Numbers" has no Render or Fields`) {
		t.Errorf("error %q", got)
	}
}
