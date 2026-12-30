package panel

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

func pct(v float64) *float64 { return &v }

// fieldCases are fields of every kind, each with what it may say after its label, in
// the order that is given up from the end.
func fieldCases(th *theme.Theme) (fields []Field, says [][]string) {
	add := func(f Field, parts ...string) { fields, says = append(fields, f), append(says, parts) }
	add(Field{Label: "CPU", Meter: pct(100)}, "100.0%")
	add(Field{Label: "Memory", Meter: pct(41.5), More: []string{"6.6 GB", "0 swap"}, Note: "(16.0G)"}, "41.5%", " │ 6.6 GB", " │ 0 swap", " (16.0G)")
	add(Field{Label: "Workers", Meter: pct(-3), Value: "0 of 9"}, "0 of 9")
	add(Field{Label: "Cores", Meter: pct(250)}, "250.0%")
	add(Field{Label: "Unknown", Meter: pct(math.NaN())}, "-")
	add(Field{Label: "Unbounded", Meter: pct(math.Inf(1))}, "+Inf%")
	add(Field{Label: "Addresses", Value: "192.0.2.1"}, "192.0.2.1")
	add(Field{Label: "Addresses", Value: "192.0.2.2", Note: "plain"}, "192.0.2.2", " plain")
	add(Field{Label: "Up", More: []string{"system 2h", "", "app 1h", "last"}}, "system 2h", " │ app 1h", " │ last")
	add(Field{Label: "Wide", Value: "日本語のテキスト", Note: "漢字"}, "日本語のテキスト", " 漢字")
	add(Field{Label: "日本語のラベル", Value: "x"}, "x")
	add(Field{Label: "Styled", Value: th.Green.Render("green"), More: []string{th.Red.Render("red"), th.Muted.Render("")}}, "green", " │ red")
	add(Field{Label: "Long", Value: strings.Repeat("0123456789", 30), More: []string{"never"}, Note: "never"}, strings.Repeat("0123456789", 30), " │ never", " never")
	add(Field{Label: "Broken\nup", Value: "two\nlines\tand a tab", Note: "a\nnote"}, "two lines and a tab", " a note")
	add(Field{Label: "Only", Note: "a note"}, "a note")
	add(Field{Label: "Nothing"})
	add(Field{})
	add(Field{Label: "A label far too long to keep", Value: "v"}, "v")
	return fields, says
}

// Whatever the width, there is one row for each field, none is too wide, equal input
// draws equal rows, and each value is there whole or not at all. Only a value that is
// too wide on its own is cut, and ends in the ellipsis.
func TestFieldsAtEveryWidth(t *testing.T) {
	t.Parallel()
	for _, tty := range []bool{false, true} {
		th := theme.New(theme.Default(), tty)
		fields, says := fieldCases(th)
		for w := -1; w <= 340; w += 1 + max(w-80, 0)/8 { // every width up to 80, then fewer
			rows := Fields(th, w, fields...)
			if len(rows) != len(fields) {
				t.Fatalf("w=%d: %d rows, want %d", w, len(rows), len(fields))
			}
			if !slices.Equal(rows, Fields(th, w, fields...)) {
				t.Errorf("w=%d: the same fields are not drawn the same twice", w)
			}
			labels := min(text.Width("A label far too long to keep"), max(w, 0)/2)
			for i, r := range rows {
				if got := text.Width(r); got > max(w, 0) || strings.ContainsAny(r, "\n\t") {
					t.Fatalf("tty=%v w=%d row %d is %d wide: %q", tty, w, i, got, r)
				}
				if tty && strings.ContainsAny(r, "…■●") {
					t.Errorf("w=%d row %d is not console-safe: %q", w, i, r)
				}
				if w < 4 {
					continue // no room for a label and a value
				}
				value := ansi.Strip(text.Slice(r, labels+1, w))
				if _, after, found := strings.Cut(value, "] "); found {
					value = after
				}
				if value = strings.TrimSpace(value); !wholeParts(value, says[i], th.G.Ellipsis) {
					t.Errorf("tty=%v w=%d row %d says %q, want whole parts of %q", tty, w, i, value, says[i])
				}
			}
		}
	}
}

// wholeParts reports whether value is the first few of parts, or the start of the first
// one and an ellipsis.
func wholeParts(value string, parts []string, ellipsis string) bool {
	if len(parts) == 0 {
		return value == ""
	}
	for n := range parts {
		if value == strings.Join(parts[:n+1], "") {
			return true
		}
	}
	start, cut := strings.CutSuffix(value, ellipsis)
	return cut && strings.HasPrefix(parts[0], start)
}

func TestFieldsLineUpAndGiveWay(t *testing.T) {
	t.Parallel()
	th := theme.New(theme.Default(), true)
	fields := []Field{
		{Label: "CPU", Meter: pct(50)},
		{Label: "RAM", Meter: pct(50), More: []string{"8 GB"}, Note: "(of 16)"},
		{Label: "From home", Value: "a"}, {Label: "From home", Value: "b"},
		{Label: "Up", More: []string{"system 2h", "app 1h"}},
	}
	tests := []struct {
		w    int
		want string
	}{
		{100, "" + // a meter is never wider than 60
			"CPU       [##############################..............................]  50.0%\n" +
			"RAM       [##############################..............................]  50.0% │ 8 GB (of 16)\n" +
			"From home a\n          b\nUp        system 2h │ app 1h"},
		{50, "" + // the meters are equally wide, and leave room for all that is beside them
			"CPU       [########........]  50.0%\n" +
			"RAM       [########........]  50.0% │ 8 GB (of 16)\n" +
			"From home a\n          b\nUp        system 2h │ app 1h"},
		{37, "" + // no room for the note
			"CPU       [######.....]  50.0%\n" +
			"RAM       [######.....]  50.0% │ 8 GB\n" +
			"From home a\n          b\nUp        system 2h │ app 1h"},
		{29, "" + // nor for the second value
			"CPU       [#####.....]  50.0%\n" +
			"RAM       [#####.....]  50.0%\n" +
			"From home a\n          b\nUp        system 2h │ app 1h"},
		{22, "" + // nor for a meter; the row without one gives up its last value too
			"CPU        50.0%\n" +
			"RAM        50.0%\n" +
			"From home a\n          b\nUp        system 2h"},
		{14, "" + // the labels take half at most, and the first value is cut
			"CPU      50.0%\n" +
			"RAM      50.0%\n" +
			"From h~ a\n        b\nUp      syste~"},
	}
	for _, tt := range tests {
		if got := ansi.Strip(strings.Join(Fields(th, tt.w, fields...), "\n")); got != tt.want {
			t.Errorf("w=%d:\n%s\nwant\n%s", tt.w, got, tt.want)
		}
	}
}

func TestFieldsMeterReadings(t *testing.T) {
	t.Parallel()
	th := theme.New(theme.Default(), true)
	for v, want := range map[float64]string{
		0:           "[..........]   0.0%",
		4.25:        "[..........]   4.2%",
		100:         "[##########] 100.0%",
		-7:          "[..........]  -7.0%", // the reading is what was measured
		250:         "[##########] 250.0%",
		math.Inf(1): "[##########]  +Inf%",
		math.NaN():  "[..........]      -", // not known
	} {
		got := ansi.Strip(strings.Join(Fields(th, 28, Field{Label: "CPU", Meter: pct(v)}), "\n"))
		if got != "CPU      "+want {
			t.Errorf("%v: %q, want %q", v, got, want)
		}
	}
}

// The numbers of a panel change all the time: what is beside them must not move.
func TestFieldsStayWhereTheyAreWhileNumbersChange(t *testing.T) {
	t.Parallel()
	th := theme.New(theme.Default(), true)
	shape := func(v float64) string {
		rows := Fields(th, 60, Field{Label: "CPU", Meter: pct(v), Note: "of 8"}, Field{Label: "Up", Value: "1h"})
		return strings.Map(func(r rune) rune {
			switch {
			case strings.ContainsRune("#.", r), r >= '0' && r <= '9':
				return ' '
			}
			return r
		}, ansi.Strip(strings.Join(rows, "\n")))
	}
	for _, v := range []float64{0, 9.94, 9.96, 50, 99.9, 100} {
		if got, want := shape(v), shape(10); got != want {
			t.Errorf("%v:\n%s\nwant\n%s", v, got, want)
		}
	}
}

func TestNoFields(t *testing.T) {
	t.Parallel()
	if rows := Fields(theme.New(theme.Default(), false), 40); len(rows) != 0 {
		t.Errorf("rows = %q, want none", rows)
	}
}
