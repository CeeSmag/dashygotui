package qr

import (
	_ "embed"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// knownCodes are a text each, and below it the code that qrencode 4.1.1 made of it with
// "qrencode -8 -m 0 -t ASCII" and -l M, or L where that saves a version. They have all eight
// masks between them, and the versions 1, 2, 6, 12 and 20, the last one full.
//
//go:embed testdata/codes.txt
var knownCodes string

func TestKnownCodes(t *testing.T) {
	t.Parallel()
	codes := strings.Split(strings.TrimSpace(knownCodes), "\n\n")
	if len(codes) != 11 {
		t.Fatalf("%d codes in the file, want 11", len(codes))
	}
	for _, c := range codes {
		text, want, _ := strings.Cut(c, "\n")
		if got := draw(modules(text)); got != want {
			t.Errorf("%.40q, %d bytes: got\n%s\nwant\n%s", text, len(text), got, want)
		}
	}
}

func draw(dark [][]bool) string {
	rows := make([]string, len(dark))
	for y, row := range dark {
		for _, d := range row {
			rows[y] += map[bool]string{true: "#", false: "."}[d]
		}
	}
	return strings.Join(rows, "\n")
}

// The lengths are those at which the standard says that a version is full.
func TestSize(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ bytes, cols, rows int }{
		{0, 0, 0},
		{1, 25, 13}, {17, 25, 13}, // version 1
		{18, 29, 15}, {32, 29, 15}, {33, 33, 17}, {53, 33, 17}, // 2 and 3
		{54, 37, 19}, {78, 37, 19}, {79, 41, 21}, {106, 41, 21}, {107, 45, 23},
		{230, 57, 29}, {231, 61, 31}, {271, 61, 31}, {272, 65, 33}, // the length takes more room from version 10 on
		{792, 97, 49}, {793, 101, 51}, {858, 101, 51}, {859, 0, 0}, {100000, 0, 0},
	} {
		text := strings.Repeat("a", tt.bytes)
		if cols, rows := Size(text, false); cols != tt.cols || rows != tt.rows {
			t.Errorf("%d bytes: %d x %d, want %d x %d", tt.bytes, cols, rows, tt.cols, tt.rows)
		}
		if cols, rows := Size(text, true); cols != 2*tt.cols || rows != tt.cols {
			t.Errorf("%d bytes in TTY mode: %d x %d, want %d x %d", tt.bytes, cols, rows, 2*tt.cols, tt.cols)
		}
		for _, tty := range []bool{false, true} {
			cols, rows := Size(text, tty)
			lines := Lines(text, tty)
			if len(lines) != rows {
				t.Errorf("%d bytes, tty %v: %d lines, Size said %d", tt.bytes, tty, len(lines), rows)
			}
			for _, l := range lines {
				if w := ansi.StringWidth(l); w != cols {
					t.Errorf("%d bytes, tty %v: a line of %d cells, Size said %d", tt.bytes, tty, w, cols)
				}
			}
		}
	}
}

// What is drawn is read back by the blocks alone, as a camera sees it on a dark terminal without
// colour, and the colours have to say the same.
func TestLinesShowTheCode(t *testing.T) {
	t.Parallel()
	const text = "https://anna.local:8443"
	code := strings.Split(draw(modules(text)), "\n")
	side := strings.Repeat(".", border)
	none := strings.Repeat(".", len(code)+2*border)
	rows := []string{none, none}
	for _, row := range code {
		rows = append(rows, side+row+side)
	}
	rows = append(rows, none, none)

	for _, tty := range []bool{false, true} {
		var got []string
		for _, l := range Lines(text, tty) {
			// Each half of a cell by its block, and the cell by the colour behind it.
			upper, lower, back, behind := "", "", "", ""
			for s := l; s != ""; {
				seq, w, n, _ := ansi.DecodeSequence(s, 0, nil)
				s = s[n:]
				switch {
				case w > 0:
					upper += map[string]string{" ": "#", "▀": ".", "▄": "#", "█": "."}[seq]
					lower += map[string]string{" ": "#", "▀": "#", "▄": ".", "█": "."}[seq]
					back += behind
				case seq == onBlack:
					behind = "#"
				case seq == onWhite:
					behind = "."
				case seq != white && seq != reset || seq == reset && s != "":
					t.Fatalf("tty %v: %q in a line", tty, seq)
				}
			}
			for i := range back {
				if (back[i] == '.') != (upper[i] == '.' && lower[i] == '.') {
					t.Fatalf("tty %v: cell %d of %q is not of the colour of its block", tty, i, l)
				}
			}
			got = append(got, upper, lower)
		}
		var want []string
		for _, row := range rows {
			if tty { // a module is two cells wide, and both halves of them high
				row = strings.NewReplacer("#", "##", ".", "..").Replace(row)
				want = append(want, row)
			}
			want = append(want, row)
		}
		if !tty { // the rows are an odd number, and the last cells are light down to the end
			want = append(want, none)
		}
		if got := strings.Join(got, "\n"); got != strings.Join(want, "\n") {
			t.Errorf("tty %v: got\n%s\nwant\n%s", tty, got, strings.Join(want, "\n"))
		}
	}
}
