package place

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/CeeSmag/dashygotui/text"
)

// boxes are panels that want these heights and need three rows of their own, as those of a
// dashboard do.
func boxes(wants ...int) []Panel {
	out := make([]Panel, len(wants))
	for i, want := range wants {
		out[i] = Panel{Need: 5, Want: func(int) int { return want }, Draw: func(w, h int) []string {
			return slices.Repeat([]string{strings.Repeat(string(rune('A'+i)), w)}, h)
		}}
	}
	return out
}

// beside is how many panels stand in each row of p.
func beside(p Page) []int {
	var out []int
	for _, r := range p.rows {
		out = append(out, len(r.widths))
	}
	return out
}

func heights(p Page) []int {
	var out []int
	for _, r := range p.rows {
		out = append(out, r.height)
	}
	return out
}

func TestWhichPanelsStandSideBySide(t *testing.T) {
	const table = 60
	tests := []struct {
		name       string
		n          int
		mode       Mode
		cols, body int
		gap        int
		wide       []int // the panels that need the width of a table
		want       []int
	}{
		{"five, in one column", 5, Auto, 79, 40, 2, nil, []int{1, 1, 1, 1, 1}},
		{"five, by two", 5, Auto, 80, 40, 2, nil, []int{2, 2, 1}},
		{"five, by two however low", 5, Auto, 80, 5, 2, nil, []int{2, 2, 1}},
		{"seven, still by two", 7, Auto, 149, 40, 2, nil, []int{2, 2, 2, 1}},
		{"seven, by three", 7, Auto, 150, 40, 2, nil, []int{3, 3, 1}},
		{"twelve", 12, Auto, 200, 40, 2, nil, []int{3, 3, 3, 3}},
		{"rows are one column", 5, Rows, 200, 40, 2, nil, []int{1, 1, 1, 1, 1}},
		{"a layout for three says nothing about five", 5, OneTopTwoBottom, 100, 40, 2, nil, []int{2, 2, 1}},
		{"columns", 5, Columns, 100, 40, 2, nil, []int{5}},
		{"columns that nothing fits in", 5, Columns, 100, 40, 10, nil, []int{2, 2, 1}},
		{"the least columns", 6, Columns, 106, 40, 2, nil, []int{6}},
		{"and a cell less", 6, Columns, 105, 40, 2, nil, []int{2, 2, 2}},
		{"more columns than there is room for", 12, Columns, 200, 40, 2, nil, []int{3, 3, 3, 3}},

		{"two, one is a table", 2, Auto, 100, 40, 2, []int{1}, []int{1, 1}},
		{"two, and room for a table", 2, Auto, 122, 40, 2, []int{0}, []int{2}},
		{"three, the table on top", 3, Auto, 100, 40, 2, []int{0}, []int{1, 2}},
		{"three, the table last", 3, Auto, 100, 40, 2, []int{2}, []int{2, 1}},
		{"three, the table in the middle", 3, Auto, 100, 40, 2, []int{1}, []int{1, 1, 1}},
		{"four, one is a table", 4, Auto, 100, 40, 2, []int{2}, []int{2, 1, 1}},
		{"six, one is a table", 6, Auto, 100, 40, 2, []int{1}, []int{1, 1, 2, 2}},
		{"by three a table is alone", 6, Auto, 150, 40, 2, []int{0}, []int{1, 3, 2}},
		{"columns are what the page wants", 3, Columns, 100, 40, 2, []int{0}, []int{3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := boxes(slices.Repeat([]int{5}, tt.n)...)
			for _, i := range tt.wide {
				ps[i].Wide = table
			}
			if got := beside(Fit(ps, tt.mode, tt.gap, tt.cols, tt.body)); !slices.Equal(got, tt.want) {
				t.Errorf("%d panels in %d columns: rows of %v, want %v", tt.n, tt.cols, got, tt.want)
			}
		})
	}
}

// A page scrolls only when a panel would get less than it needs. Until then the panels with
// room to spare give to those without.
func TestWhenAPageScrolls(t *testing.T) {
	tests := []struct {
		name  string
		wants []int
		needs []int // of a panel, 5 without
		body  int
		want  []int // the heights, 0 for a panel that is not on screen
	}{
		{"what each needs", []int{11, 11, 11, 11}, nil, 20, []int{5, 5, 5, 5}},
		{"a row less than that", []int{11, 11, 11, 11}, nil, 19, []int{11, 7, 0, 0}},
		{"small ones need less", []int{4, 3, 11, 3}, nil, 15, []int{4, 3, 5, 3}},
		{"one needs more than its share", []int{30, 30}, []int{5, 12}, 18, []int{6, 12}},
		{"it takes that from who has most", []int{30, 30, 30}, []int{5, 5, 12}, 24, []int{6, 6, 12}},
		{"one that wants more than the screen has", []int{50, 6, 6}, nil, 16, []int{5, 5, 6}},
		{"the same, and it scrolls", []int{50, 6, 6}, nil, 14, []int{13, 0, 0}},
		{"room that is left is the last one's", []int{6, 6, 11}, nil, 15, []int{5, 5, 5}},
		{"room that is too little for the next", []int{9, 8, 9, 9}, nil, 19, []int{9, 9, 0, 0}},
		{"a single panel has nowhere to go", []int{50}, nil, 5, []int{5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := boxes(tt.wants...)
			for i, n := range tt.needs {
				ps[i].Need = n
			}
			p := Scroll(ps, Rows, 2, 60, tt.body, 0, -1)
			if got := heights(p); !slices.Equal(got, tt.want) {
				t.Errorf("panels that want %v of %d rows are %v high, want %v", tt.wants, tt.body, got, tt.want)
			}
			if p.Scrolls != slices.Contains(tt.want, 0) {
				t.Errorf("Scrolls is %v", p.Scrolls)
			}
		})
	}
}

// The ways through a page of rows as high as these on a screen of 20, a line of which is not
// for panels.
func TestWhereAPageScrollsTo(t *testing.T) {
	ps := boxes(8, 8, 8, 30, 6, 6)
	at := func(top, focus int) Page { return Scroll(ps, Rows, 2, 60, 20, top, focus) }
	names := func(p Page) string { a, b := p.Shown(); return "ABCDEF"[a:b] }

	for _, tt := range []struct {
		what       string
		top, focus int
		want       string
	}{
		{"the start", 0, -1, "AB"}, // three rows are left, and C needs five
		{"further", 1, -1, "BC"},
		{"the last does not leave an empty screen", 5, -1, "EF"},
		{"nor does anything else", 99, -1, "EF"},
		{"nor before the start", -3, -1, "AB"},
		{"the focus is below", 0, 2, "BC"},
		{"the focus is above", 4, 1, "BC"},
		{"the focus is on screen", 1, 2, "BC"},
		{"no such panel", 1, 17, "BC"},
	} {
		if got := names(at(tt.top, tt.focus)); got != tt.want {
			t.Errorf("%s: %s on screen, want %s", tt.what, got, tt.want)
		}
	}

	var down, up []string
	for p := at(0, -1); ; p = at(p.Next(), -1) {
		down = append(down, names(p))
		if p.Next() == p.Top {
			break
		}
	}
	for p := at(99, -1); ; p = at(p.Prev(), -1) {
		up = append(up, names(p))
		if p.Prev() == p.Top {
			break
		}
	}
	if want := []string{"AB", "CD", "D", "EF"}; !slices.Equal(down, want) {
		t.Errorf("going down: %v, want %v (D is cut short beside C)", down, want)
	}
	if want := []string{"EF", "D", "BC", "AB"}; !slices.Equal(up, want) {
		t.Errorf("going up: %v, want %v", up, want)
	}
	if got := at(0, -1).Last(); got != 4 {
		t.Errorf("the end begins with row %d, want 4", got)
	}

	// Bring moves as little as shows the whole panel.
	if p := at(0, 0); p.Bring(0) != 0 || p.Bring(1) != 0 || p.Bring(2) != 1 || p.Bring(3) != 3 || p.Bring(5) != 4 {
		t.Errorf("from the start to each panel: %d %d %d %d %d", p.Bring(0), p.Bring(1), p.Bring(2), p.Bring(3), p.Bring(5))
	}
	if p := at(4, 4); p.Bring(5) != 4 || p.Bring(3) != 3 || p.Bring(0) != 0 {
		t.Errorf("from the end to each panel: %d %d %d", p.Bring(5), p.Bring(3), p.Bring(0))
	}
	if p := at(2, 2); p.Bring(3) != 3 { // it is on screen, but cut short
		t.Errorf("to a panel that is cut short: %d, want 3", p.Bring(3))
	}
}

// Whatever the page and the screen, nothing is lost: what is on screen has what it needs and
// fills the screen, the focus is on it, and going on in either direction shows every panel as
// high as it can be.
func TestEveryPanelCanBeReached(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	for range 20000 {
		ps := boxes(make([]int, 1+r.IntN(12))...)
		for i := range ps {
			want := 1 + r.IntN(12)
			if r.IntN(5) == 0 {
				want = 300
			}
			ps[i].Want = func(int) int { return want }
			ps[i].Need = r.IntN(9)
			ps[i].Wide = r.IntN(2) * 60
			ps[i].Draw = func(int, int) []string { return nil }
		}
		mode, cols, body, gap := Mode(r.IntN(6)), 40+r.IntN(161), 5+r.IntN(56), r.IntN(11)
		top, focus := r.IntN(14)-1, r.IntN(len(ps)+1)-1
		what := fmt.Sprintf("%d panels, mode %d, %dx%d, top %d, focus %d", len(ps), mode, cols, body, top, focus)
		p := Scroll(ps, mode, gap, cols, body, top, focus)

		sum, needs := 0, 0
		for i, row := range p.rows {
			sum, needs = sum+row.height, needs+row.need
			if row.height > 0 && row.height < min(row.need, p.high(i)) {
				t.Fatalf("%s: row %d is %d high and needs %d", what, i, row.height, row.need)
			}
		}
		if p.Scrolls != (needs > body && len(p.rows) > 1) {
			t.Fatalf("%s: Scrolls is %v, and the rows need %d", what, p.Scrolls, needs)
		}
		if p.Scrolls {
			sum++ // the line that says what is not on screen
		}
		if sum != body {
			t.Fatalf("%s: %v fill %d rows", what, heights(p), sum)
		}
		if from, end := p.Shown(); focus >= 0 && (focus < from || focus >= end) {
			t.Fatalf("%s: panels %d to %d are on screen", what, from, end)
		}
		if !p.Scrolls {
			if p.Top != 0 || p.Next() != 0 || p.Prev() != 0 || p.Last() != 0 || p.Bring(focus) != 0 {
				t.Fatalf("%s: a page that is one screen has somewhere to go", what)
			}
			continue
		}

		whole := func(q Page, i int) bool { _, h := q.Size(i); return h >= q.high(q.rowOf(i)) }
		for name, way := range map[string]struct {
			from int
			next func(Page) int
		}{"down": {0, Page.Next}, "up": {99, Page.Prev}} {
			seen := make([]bool, len(ps))
			q := Scroll(ps, mode, gap, cols, body, way.from, -1)
			for steps := 0; ; steps++ {
				for i := range ps {
					seen[i] = seen[i] || whole(q, i)
				}
				to := way.next(q)
				if to == q.Top {
					break
				}
				if steps > len(ps) {
					t.Fatalf("%s: going %s never ends", what, name)
				}
				q = Scroll(ps, mode, gap, cols, body, to, -1)
				if q.Top != to {
					t.Fatalf("%s: going %s leads to %d, which is shown from %d", what, name, to, q.Top)
				}
			}
			if slices.Contains(seen, false) {
				t.Fatalf("%s: going %s shows %v", what, name, seen)
			}
		}
		for i := range ps {
			if q := Scroll(ps, mode, gap, cols, body, p.Bring(i), i); !whole(q, i) || q.Top != p.Bring(i) {
				t.Fatalf("%s: Bring(%d) = %d, and it is %v of %d", what, i, p.Bring(i), heights(q), q.high(q.rowOf(i)))
			}
		}
	}
}

func TestDraw(t *testing.T) {
	ps := boxes(5, 5, 5, 5, 5, 5)
	got := Scroll(ps, Auto, 2, 80, 11, 1, -1).Draw("what is not on screen")
	want := []string{"C", "C", "C", "C", "C", "E", "E", "E", "E", "E", "w"}
	for i, line := range got {
		if text.Width(line) != 80 || !strings.HasPrefix(line, want[i]) {
			t.Errorf("row %d is %q, want 80 cells of %s", i, line, want[i])
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d rows, want %d", len(got), len(want))
	}
	if !strings.HasPrefix(got[0], strings.Repeat("C", 39)+"  D") {
		t.Errorf("C and D are not side by side: %q", got[0])
	}
	if got := Fit(ps, Rows, 2, 50, 30).Draw("not said"); len(got) != 30 || strings.Contains(strings.Join(got, ""), "not said") {
		t.Errorf("a page that is one screen: %d rows, the last is %q", len(got), got[len(got)-1])
	}
	if got := Scroll(nil, Columns, 2, 50, 3, 0, -1).Draw(""); len(got) != 3 {
		t.Errorf("a page without panels has %d rows", len(got))
	}
}

func TestSize(t *testing.T) {
	p := Scroll(boxes(5, 5, 5, 5, 5, 5), Auto, 2, 81, 11, 1, -1)
	for i, want := range [][2]int{{0, 0}, {0, 0}, {39, 5}, {40, 5}, {39, 5}, {40, 5}, {0, 0}} {
		if w, h := p.Size(i); w != want[0] || h != want[1] {
			t.Errorf("panel %d is %dx%d, want %v", i, w, h, want)
		}
	}
}
