package dashygotui_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

type statusT = dashygotui.Status

func TestStatusBadge(t *testing.T) {
	t.Parallel()
	styles := func(th *theme.Theme) map[dashygotui.Tone]lipgloss.Style {
		return map[dashygotui.Tone]lipgloss.Style{dashygotui.ToneGood: th.Green, dashygotui.ToneWarn: th.Amber,
			dashygotui.ToneDanger: th.Red, dashygotui.ToneMuted: th.Muted, dashygotui.ToneInfo: th.Cyan}
	}
	tests := []struct {
		name         string
		status       statusT
		unicode, tty string
	}{
		{"not known yet", statusT{}, "", ""},
		{"good", statusT{Tone: dashygotui.ToneGood, Text: "Running"}, "[✓ Running]", "[+ Running]"},
		{"off", statusT{Tone: dashygotui.ToneWarn, Text: "not applied"}, "[! not applied]", "[! not applied]"},
		{"to do", statusT{Tone: dashygotui.ToneDanger, Text: "Not set"}, "[✗ Not set]", "[x Not set]"},
		{"not used", statusT{Tone: dashygotui.ToneMuted, Text: "Off"}, "[- Off]", "[- Off]"},
		{"informs", statusT{Tone: dashygotui.ToneInfo, Text: "saved"}, "[saved]", "[saved]"},
		{"a value", statusT{Text: "main"}, "[main]", "[main]"},
		{"a tone that is none", statusT{Tone: 99, Text: "main"}, "[main]", "[main]"},
		{"nothing to say but the tone", statusT{Tone: dashygotui.ToneGood}, "[✓]", "[+]"},
		{"a tone with no mark and nothing to say", statusT{Tone: dashygotui.ToneInfo}, "", ""},
		{"an error of several lines", statusT{Tone: dashygotui.ToneDanger, Text: "exit 1:\n\tno such file"}, "[✗ exit 1: no such file]", "[x exit 1: no such file]"},
		{"what a command wrote", statusT{Tone: dashygotui.ToneDanger, Text: "\x1b[31mexit\x1b[0m 1\x07\x1bPq#0\x1b\\\u202e"}, "[✗ exit 1]", "[x exit 1]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for mode, want := range map[dashygotui.GlyphMode]string{dashygotui.GlyphsUnicode: tt.unicode, dashygotui.GlyphsTTY: tt.tty} {
				r := collect.New[state]()
				r.Shortcut(dashygotui.Shortcut[state]{Key: "x", Do: func(c *ctx) {
					got := c.StatusBadge(tt.status)
					if plain := dashtest.Plain(got); plain != want {
						t.Errorf("%v: %q, want %q", mode, plain, want)
					}
					style, ok := styles(c.Theme())[tt.status.Tone]
					if !ok {
						style = c.Theme().White
					}
					if want != "" && got != style.Render(want) {
						t.Errorf("%v: %q is not in the colour of its tone", mode, got)
					}
				}})
				c := baseConfig(r)
				c.Glyphs = mode
				dashtest.New(t, c, 80, 24).Press("x")
			}
		})
	}
}

// What a row shows when several things could: the progress of its own task, then its
// Badge, its Status and its Note. One that is set and says nothing is not made up for.
func TestWhatARowShowsAfterItsLabel(t *testing.T) {
	t.Parallel()
	badge := func(s string) func(*ctx) string { return func(*ctx) string { return s } }
	good := func(state) statusT { return statusT{Tone: dashygotui.ToneGood, Text: "Status"} }
	unknown := func(state) statusT { return statusT{} }
	tests := []struct {
		name string
		row  option
		want string
	}{
		{"nothing", option{}, ""},
		{"a note", option{Note: "Note"}, "[Note]"},
		{"a status", option{Status: good, Note: "Note"}, "[✓ Status]"},
		{"a status not known yet", option{Status: unknown, Note: "Note"}, ""},
		{"a badge", option{Badge: badge("[Badge]"), Status: good, Note: "Note"}, "[Badge]"},
		{"a badge with nothing in it", option{Badge: badge(""), Status: good, Note: "Note"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var d *dashtest.Driver
			var during []string
			tt.row.Label = "Label"
			tt.row.Run = func(c *ctx) tea.Cmd {
				return c.RunTask("", "", func(ctx context.Context) (string, error) {
					during = append(during, rowWith(t, d, "Label")) // no progress is known yet
					logs.TaskOutput(ctx).Progress(5, 8)
					during = append(during, rowWith(t, d, "Label"))
					return "", nil
				})
			}
			r := collect.New[state]()
			r.Row("actions", tt.row)
			d = dashtest.New(t, baseConfig(r), 100, 24)
			d.Press("tab")
			after := func(row string) string {
				_, s, _ := strings.Cut(row, "Label")
				return strings.TrimSpace(strings.Trim(s, "│ "))
			}
			if got := after(rowWith(t, d, "Label")); got != tt.want {
				t.Errorf("at rest: %q, want %q", got, tt.want)
			}
			d.Press("1", "enter")
			if len(during) != 2 {
				t.Fatal("the task did not run")
			}
			if got := after(during[0]); got != tt.want {
				t.Errorf("running: %q, want %q", got, tt.want)
			}
			if got := after(during[1]); got != "[62%]" {
				t.Errorf("at 5 of 8: %q, want the progress", got)
			}
			if got := after(rowWith(t, d, "Label")); got != tt.want {
				t.Errorf("done: %q, want %q", got, tt.want)
			}
		})
	}
}

// Before the first poll has ended well nobody knows how a row stands, whatever a Status
// makes of the state it is given. A dashboard without a Poll knows all it ever will.
func TestAStatusBeforeTheFirstPoll(t *testing.T) {
	t.Parallel()
	down := errors.New("no answer")
	for _, polls := range []bool{true, false} {
		r := collect.New[state]()
		r.Row("actions", option{Label: "Label", Run: noop, Status: func(s state) statusT {
			return statusT{Tone: dashygotui.ToneDanger, Text: fmt.Sprint("Count ", s.Count)}
		}})
		c := baseConfig(r)
		if c.Poll = nil; polls {
			c.Poll = func(context.Context) (state, error) { return state{Count: 1}, down }
		}
		d := dashtest.New(t, c, 100, 24)
		d.Press("tab")
		row := rowWith(t, d, "Label")
		if !polls {
			if !strings.Contains(row, "[✗ Count 0]") {
				t.Errorf("without a Poll: %q, want its status", row)
			}
			continue
		}
		if strings.Contains(row, "Count") {
			t.Errorf("before the first poll: %q, want nothing", row)
		}
		down = nil
		d.Notify()
		down = errors.New("gone again")
		d.Notify()
		if row = rowWith(t, d, "Label"); !strings.Contains(row, "[✗ Count 1]") {
			t.Errorf("after it: %q, want the last that is known", row)
		}
	}
}

// A long status on a narrow panel: the row keeps its mark, its label is not cut to make
// room for more than a few words, and what is cut ends in the ellipsis, which never stands
// alone.
func TestALongBadgeOnANarrowPanel(t *testing.T) {
	t.Parallel()
	const name = "Who Can Connect" // 15 cells
	says := func(s string) func(*ctx) string { return func(c *ctx) string { return c.Badge(s) } }
	mark := func(c *ctx) string {
		return c.StatusBadge(statusT{Tone: dashygotui.ToneGood, Text: "Everybody at home"})
	}
	for _, tt := range []struct {
		cols     int // of the terminal: the row has 10 less after its number
		row      option
		uni, tty string
	}{
		{60, option{Badge: says("Everybody at home")}, name + " [Everybody at home]", name + " [Everybody at home]"},
		{45, option{Badge: says("Everybody at home")}, name + " [Everybody at home]", name + " [Everybody at home]"}, // it just fits
		{44, option{Badge: says("Everybody at home")}, name + " [Everybody at ho…]", name + " [Everybody at ho~]"},
		{40, option{Badge: says("Everybody at home")}, name + " [Everybody a…]", name + " [Everybody a~]"},
		{40, option{Badge: mark}, name + " [✓ Everybody…]", name + " [+ Everybody~]"},
		{40, option{Note: "Everybody at home"}, name + " [Everybody a…]", name + " [Everybody a~]"},
		{40, option{Badge: says("On")}, name + " [On]", name + " [On]"},
		// The name goes on giving way when it is long itself, but keeps more than half.
		{40, option{Label: "Who Can Connect From Afar", Badge: says("Everybody at home")}, "Who Can Connect … [Everybody…]", "Who Can Connect ~ [Everybody~]"},
		{40, option{Label: "Who Can Connect From Far Away", Badge: says("On")}, "Who Can Connect From Far… [On]", "Who Can Connect From Far~ [On]"},
		// What is not in brackets is cut as any text.
		{40, option{Badge: func(*ctx) string { return "everybody at home" }}, name + " everybody at …", name + " everybody at ~"},
	} {
		for glyphs, want := range map[dashygotui.GlyphMode]string{dashygotui.GlyphsUnicode: tt.uni, dashygotui.GlyphsTTY: tt.tty} {
			row := tt.row
			row.Run = noop
			if row.Label == "" {
				row.Label = name
			}
			c := onePage(panelT{Title: "Rows", Items: []addonT{row}})
			c.Glyphs = glyphs
			d := dashtest.New(t, c, tt.cols, 12)
			if line := rowWith(t, d, "[1]"); !strings.Contains(line, "[1] "+want+" ") {
				t.Errorf("%d wide: the row is %q, want %q", tt.cols, line, want)
			}
			d.Press("?") // which has room for all of it
			d.RequireContains(tt.row.Note, "[1]")
		}
	}
}

func TestALongStatusOnANarrowPanel(t *testing.T) {
	t.Parallel()
	const label, long = "Listen Address", "192.0.2.17 port 8080, not applied"
	tones := []dashygotui.Tone{dashygotui.ToneDefault, dashygotui.ToneDanger, dashygotui.ToneWarn, dashygotui.ToneInfo, dashygotui.ToneGood, dashygotui.ToneMuted}
	var items []addonT
	for _, tone := range tones {
		items = append(items, option{Label: label, Run: noop, Status: func(state) statusT { return statusT{Tone: tone, Text: long} }})
	}
	modes := []struct {
		glyphs   dashygotui.GlyphMode
		ellipsis string
		marks    []string // in the order of tones
	}{
		{dashygotui.GlyphsUnicode, "…", []string{"", "✗", "!", "", "✓", "-"}},
		{dashygotui.GlyphsTTY, "~", []string{"", "x", "!", "", "+", "-"}},
	}
	for _, mode := range modes {
		for _, columns := range []int{2, 6} {
			panels := []panelT{{Title: "Rows", Items: items}}
			for len(panels) < columns {
				panels = append(panels, panelT{Title: "Other", Items: []addonT{validOption("x")}})
			}
			d := dashtest.New(t, cfg{Glyphs: mode.glyphs, Map: mapT{Pages: []pageT{{Title: "Main", Layout: dashygotui.LayoutColumns, Panels: panels}}}}, 80, 40)
			seen := map[string]bool{}
			for cols := max(40, 20*columns-14); cols <= 70*columns; cols += columns * columns / 2 {
				d.Resize(cols, 40)
				screen := d.Screen()
				if bad := offenders(screen); mode.glyphs == dashygotui.GlyphsTTY && len(bad) > 0 {
					t.Fatalf("cols=%d: not for the console: %v", cols, bad)
				}
				for i, mark := range mode.marks {
					line := screen[strings.Index(screen, fmt.Sprintf("[%d] ", i+1))+4:]
					line, _, _ = strings.Cut(line, "│")
					before, badge, found := strings.Cut(line, "[")
					badge, _, _ = strings.Cut(badge, "]")
					says, marked := strings.CutPrefix(badge, mark)
					says = strings.TrimPrefix(says, " ")
					start, isCut := strings.CutSuffix(says, mode.ellipsis)
					switch {
					case !found && mark == "":
						seen["nothing"] = true // there is no mark to keep
					case !found || !marked:
						t.Errorf("%d columns, cols=%d: row %d has lost its mark: %q", columns, cols, i+1, line)
					case says == long:
						seen["whole"] = true
					case says == "" && mark != "":
						seen["mark"] = true
					case isCut && start != "" && strings.HasPrefix(long, start):
						seen["cut"] = true
					default:
						t.Errorf("%d columns, cols=%d: row %d says %q", columns, cols, i+1, badge)
					}
					if found && !strings.HasPrefix(before, label) && text.Width(badge)+2 > 12 {
						t.Errorf("%d columns, cols=%d: the label is cut for the text %q: %q", columns, cols, says, line)
					}
				}
			}
			for _, want := range map[int][]string{2: {"whole", "cut"}, 6: {"whole", "cut", "mark", "nothing"}}[columns] {
				if !seen[want] {
					t.Errorf("%d columns: the sweep does not reach %q", columns, want)
				}
			}
		}
	}
}

// The row of a window and that of a view take a Status, too.
func TestStatusOfARowThatOpensSomething(t *testing.T) {
	t.Parallel()
	st := func(s string) option {
		return option{Label: s, Status: func(state) statusT { return statusT{Tone: dashygotui.ToneWarn, Text: s + "!"} }}
	}
	c := cfg{Map: mapT{Pages: []pageT{{Title: "Main", Panels: []panelT{{Title: "Rows", Items: []addonT{
		pageT{Row: st("Window"), Panels: []panelT{{Title: "Inside", Items: []addonT{validOption("x")}}}},
		dashygotui.View[state]{Title: "View", Row: st("View"), Body: func(*ctx, dashygotui.Size) []string { return nil }},
	}}}}}}}
	dashtest.New(t, c, 80, 24).RequireContains("[! Window!]", "[! View!]")
}
