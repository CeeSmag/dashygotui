package logs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/CeeSmag/dashygotui/logs"
)

func TestOutputLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		writes []string
		want   []string
	}{
		{name: "nothing"},
		{name: "lines", writes: []string{"one\ntwo\n"}, want: []string{"one", "two"}},
		{name: "an empty line", writes: []string{"one\n\ntwo\n"}, want: []string{"one", "", "two"}},
		{name: "a line under way", writes: []string{"one\ntw"}, want: []string{"one", "tw"}},
		{name: "a line in pieces", writes: []string{"o", "n", "e\nt", "wo"}, want: []string{"one", "two"}},
		{name: "windows line ends", writes: []string{"one\r\ntwo\r", "\n"}, want: []string{"one", "two"}},
		{name: "a carriage return rewrites", writes: []string{"10% of it\r", "20%\r30%"}, want: []string{"30%"}},
		{name: "the line stays until it is rewritten", writes: []string{"10%\r"}, want: []string{"10%"}},
		{name: "a rewritten line ends", writes: []string{"10%\r100%\ndone\n"}, want: []string{"100%", "done"}},
		{name: "backspaces rewrite", writes: []string{" 9/12\b\b\b\b\b10/12\n\b\bé\b"}, want: []string{"10/12"}},
		{name: "a backspace after a carriage return", writes: []string{"abc\r\bx\n"}, want: []string{"x"}},
		{name: "tabs", writes: []string{"ok\tpkg\n"}, want: []string{"ok    pkg"}},
		{name: "marks that turn the direction", writes: []string{"\u202egpj.\u2066photo\u200f\n"}, want: []string{"gpj.photo"}},
		{name: "spaces at the end", writes: []string{"padded   \n"}, want: []string{"padded"}},
		{name: "a character in pieces", writes: []string{"caf\xc3", "\xa9 \xe2\x9c", "\x93\n"}, want: []string{"café ✓"}},
		{name: "half a character is not shown yet", writes: []string{"caf\xc3"}, want: []string{"caf"}},
		{name: "not UTF-8", writes: []string{"termin\xe9\nfini \xff\xfe.\n"}, want: []string{"termin\uFFFD", "fini \uFFFD."}},
		{name: "not UTF-8, and a terminal would start a sequence", writes: []string{"\x9b31mred \x9dtitle \x90x\nnext\n"},
			want: []string{"\uFFFD31mred \uFFFDtitle \uFFFDx", "next"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var o logs.Output
			for _, s := range tt.writes {
				if n, err := io.WriteString(&o, s); n != len(s) || err != nil {
					t.Fatalf("Write(%q) = %d, %v", s, n, err)
				}
			}
			if got := o.Lines(); !slices.Equal(got, tt.want) {
				t.Errorf("Lines() = %q, want %q", got, tt.want)
			}
		})
	}
}

// Nothing a program writes may move the cursor, change a colour or set the title of
// the terminal the dashboard is drawn on.
func TestOutputDropsEscapeSequences(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, in, want string }{
		{name: "colour", in: "\x1b[1;31mred\x1b[0m", want: "red"},
		{name: "true colour with colons", in: "\x1b[38:2::1:2:3mred\x1b[m", want: "red"},
		{name: "cursor and erase", in: "\x1b[2K\x1b[1A\x1b[10;20Htext\x1b[J", want: "text"},
		{name: "private mode", in: "\x1b[?1049h\x1b[?25ltext\x1b[!p", want: "text"},
		{name: "title, ended by a bell", in: "\x1b]0;a title\atext", want: "text"},
		{name: "link, ended by a string terminator", in: "\x1b]8;;http://example.com/a?b=c\x1b\\text\x1b]8;;\x1b\\", want: "text"},
		{name: "clipboard", in: "\x1b]52;c;aGVsbG8=\atext", want: "text"},
		{name: "device control string", in: "\x1bP+q544e\x1b\\text", want: "text"},
		{name: "application command", in: "\x1b_Gf=100;AAAA\x1b\\text", want: "text"},
		{name: "privacy message and start of string", in: "\x1b^x\x1b\\\x1bXy\x1b\\text", want: "text"},
		{name: "character set", in: "\x1b(0qqq\x1b(B", want: "qqq"},
		{name: "reset and save", in: "\x1bc\x1b7text\x1b8", want: "text"},
		{name: "an escape in a sequence", in: "\x1b[3\x1b[31mtext", want: "text"},
		{name: "an escape in an escape", in: "\x1b\x1b[31mtext", want: "text"},
		{name: "a sequence that breaks off at the end of the line", in: "\x1b[31\ntext", want: "\ntext"},
		{name: "a title that never ends hides one line at most", in: "\x1b]0;a title\ntext", want: "\ntext"},
		{name: "control characters", in: "a\x00b\ac\vd\fe\x7ff", want: "abcdef"},
		{name: "control characters spelled in UTF-8", in: "a\u009b31mb\u0085c\u009dd", want: "a31mbcd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var whole, pieces logs.Output
			_, _ = io.WriteString(&whole, tt.in)
			for i := range len(tt.in) {
				_, _ = io.WriteString(&pieces, tt.in[i:i+1])
			}
			if got := strings.Join(whole.Lines(), "\n"); got != tt.want {
				t.Errorf("Lines() = %q, want %q", got, tt.want)
			}
			if got := strings.Join(pieces.Lines(), "\n"); got != tt.want {
				t.Errorf("written byte by byte, Lines() = %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("half a sequence is not shown", func(t *testing.T) {
		t.Parallel()
		var o logs.Output
		for _, s := range []string{"text\x1b", "[3", "1"} {
			_, _ = io.WriteString(&o, s)
			if got := o.Lines(); !slices.Equal(got, []string{"text"}) {
				t.Errorf("Lines() = %q, want only the text", got)
			}
		}
	})
}

// requireSafe fails unless every line can be drawn as it is.
func requireSafe(t *testing.T, lines []string) {
	t.Helper()
	for _, l := range lines {
		if !utf8.ValidString(l) || strings.ContainsFunc(l, unicode.IsControl) {
			t.Fatalf("a line is not safe to draw: %q", l)
		}
	}
}

func FuzzOutput(f *testing.F) {
	f.Add([]byte("one\r\ntwo\x1b[31mred\x1b[0m\r\xe2\x9c\x93\b\b\t\x1b]0;title\x1b\\end"), uint8(3))
	f.Add([]byte("\x1b\x1b[\x9b\xc2\x9b31m\x1bP\n\x1b(\x1b"), uint8(1))
	f.Fuzz(func(t *testing.T, p []byte, size uint8) {
		var whole, pieces logs.Output
		_, _ = whole.Write(p)
		for c := range slices.Chunk(p, int(size)+1) {
			_, _ = pieces.Write(c)
			requireSafe(t, pieces.Lines())
		}
		if a, b := whole.Lines(), pieces.Lines(); !slices.Equal(a, b) {
			t.Fatalf("in one go %q, in pieces of %d %q", a, int(size)+1, b)
		}
	})
}

func TestOutputIsBounded(t *testing.T) {
	t.Parallel()
	const lines, line, bytes = 5000, 4096, 1 << 20
	size := func(ls []string) (n int) {
		for _, l := range ls {
			n += len(l)
		}
		return n
	}
	t.Run("lines", func(t *testing.T) {
		t.Parallel()
		var o logs.Output
		for i := range 3 * lines {
			fmt.Fprintf(&o, "line %d\n", i)
		}
		got := o.Lines()
		if len(got) != lines || got[0] != fmt.Sprintf("line %d", 2*lines) || got[lines-1] != fmt.Sprintf("line %d", 3*lines-1) {
			t.Errorf("%d lines, %q to %q, want the newest %d", len(got), got[0], got[len(got)-1], lines)
		}
	})
	t.Run("bytes", func(t *testing.T) {
		t.Parallel()
		var o logs.Output
		for i := range 2 * lines {
			fmt.Fprintf(&o, "%d %s\n", i, strings.Repeat("x", 2000))
		}
		got := o.Lines()
		if n := size(got); n > bytes || n < bytes/2 {
			t.Errorf("%d bytes kept, want at most %d and not much less", n, bytes)
		}
		if !strings.HasPrefix(got[len(got)-1], fmt.Sprintf("%d ", 2*lines-1)) {
			t.Error("the newest line is gone")
		}
	})
	t.Run("a line without an end", func(t *testing.T) {
		t.Parallel()
		var o logs.Output
		chunk := []byte(strings.Repeat("é", 16*1024))
		for range 1000 {
			_, _ = o.Write(chunk)
		}
		if got := o.Lines(); len(got) != 1 || len(got[0]) > line || len(got[0]) < line-utf8.UTFMax {
			t.Fatalf("%d lines, the first of %d bytes, want one of %d", len(got), len(got[0]), line)
		}
		_, _ = io.WriteString(&o, "\nnext\n")
		got := o.Lines()
		if len(got) != 2 || got[1] != "next" {
			t.Fatalf("%d lines, want the long one and the next", len(got))
		}
		if strings.Trim(got[0], "é") != "" {
			t.Errorf("the line is cut inside a character: %q", got[0][len(got[0])-8:])
		}
	})
}

// Spaces at the end of a line are not kept, so they must not take memory either. It is not
// parallel, for others would take some meanwhile.
func TestOutputLetsGoOfWhatItCutsOff(t *testing.T) {
	var before, after runtime.MemStats
	var o logs.Output
	line := []byte("x" + strings.Repeat(" ", 4000) + "\n")
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range 5000 {
		_, _ = o.Write(line)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if held := int64(after.HeapAlloc) - int64(before.HeapAlloc); held > 2<<20 {
		t.Errorf("%d bytes held for %d lines of one letter", held, len(o.Lines()))
	}
}

// A title that never ends must not be kept while the terminal would wait for its end.
func TestASequenceWithoutAnEndIsNotKept(t *testing.T) {
	var o logs.Output
	_, _ = io.WriteString(&o, "\x1b]0;")
	chunk := make([]byte, 64*1024)
	allocs := testing.AllocsPerRun(100, func() { _, _ = o.Write(chunk) })
	if allocs != 0 || len(o.Lines()) != 0 {
		t.Errorf("%v allocations a write and %d lines, want none", allocs, len(o.Lines()))
	}
}

func TestOutputProgress(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		done, total int64
		want        float64
		known       bool
	}{
		{name: "half", done: 5, total: 10, want: 50, known: true},
		{name: "none yet", total: 10, known: true},
		{name: "all", done: 10, total: 10, want: 100, known: true},
		{name: "more than all", done: 11, total: 10, want: 100, known: true},
		{name: "less than none", done: -1, total: 10, known: true},
		{name: "nobody knows", done: 5},
		{name: "a total that makes no sense", done: 5, total: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var o logs.Output
			if _, known := o.Percent(); known {
				t.Error("known before the first call")
			}
			o.Progress(tt.done, tt.total)
			if got, known := o.Percent(); got != tt.want || known != tt.known {
				t.Errorf("Percent() = %v, %v, want %v, %v", got, known, tt.want, tt.known)
			}
			if got := o.Lines(); len(got) != 0 {
				t.Errorf("Lines() = %q, want none", got)
			}
		})
	}
}

func TestOutputSteps(t *testing.T) {
	t.Parallel()
	first := []string{"load", "check", "start", "look"}
	tests := []struct {
		name  string
		calls [][]string
		want  []string
		at    int
	}{
		{name: "none", at: -1},
		{name: "the first names all", calls: [][]string{first}, want: first},
		{name: "one after the other", calls: [][]string{first, {"check"}, {"start"}}, want: first, at: 2},
		{name: "one is passed over", calls: [][]string{first, {"start"}}, want: []string{"load", "start", "look"}, at: 1},
		{name: "one was not announced", calls: [][]string{first, {"stop"}, {"check"}}, want: []string{"load", "stop", "check", "start", "look"}, at: 2},
		{name: "nothing is announced", calls: [][]string{{"a"}, {"b"}, {"c"}}, want: []string{"a", "b", "c"}, at: 2},
		{name: "something else comes", calls: [][]string{first, {"check", "mend", "look"}}, want: []string{"load", "check", "mend", "look"}, at: 1},
		{name: "the same once more", calls: [][]string{first, {"check"}, {"check"}}, want: first, at: 1},
		{name: "the same, and now it is known what comes", calls: [][]string{{"load"}, {"load", "start"}}, want: []string{"load", "start"}},
		{name: "one that is done is done again", calls: [][]string{first, {"check"}, {"load"}}, want: []string{"load", "check", "load", "start", "look"}, at: 2},
		{name: "twice in a row, as announced", calls: [][]string{{"try", "try", "give up"}, {"try"}}, want: []string{"try", "try", "give up"}, at: 1},
		{name: "a name that says nothing", calls: [][]string{first, {""}, {" \x1b[0m\n"}}, want: first},
		{name: "names are cleaned", calls: [][]string{{"\x1b[31mload\x1b[0m\nit ", "", "che\x07ck\tit"}, {"che\x07ck\tit"}}, want: []string{"load it", "check it"}, at: 1},
		{name: "marks that turn the direction", calls: [][]string{{"lo\u202ead", "\u2066check\u2069"}}, want: []string{"load", "check"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var o logs.Output
			for _, c := range tt.calls {
				o.Step(c[0], c[1:]...)
			}
			if names, at := o.Steps(); !slices.Equal(names, tt.want) || at != tt.at {
				t.Errorf("Steps() = %q, %d, want %q, %d", names, at, tt.want, tt.at)
			}
		})
	}
}

// What is known of a step is its own, and its name is among the lines: for the details, for a copy
// and for a run without a dashboard.
func TestAStepBeginsAnew(t *testing.T) {
	t.Parallel()
	var script bytes.Buffer
	o := logs.TaskOutput(logs.WithOutput(context.Background(), &script))
	o.Step("load", "check")
	_, _ = io.WriteString(o, "10%\r20%")
	o.Progress(1, 5)
	o.Step("load")
	if pct, known := o.Percent(); pct != 20 || !known {
		t.Errorf("Percent() = %v, %v after its own step was named again, want 20", pct, known)
	}
	o.Step("check")
	if _, known := o.Percent(); known {
		t.Error("how far the step before was is taken for the next")
	}
	_, _ = io.WriteString(o, "good\n")
	if got, want := o.Lines(), []string{"load", "20%", "check", "good"}; !slices.Equal(got, want) {
		t.Errorf("Lines() = %q, want %q", got, want)
	}
	if want := "load\n10%\r20%\ncheck\ngood\n"; script.String() != want {
		t.Errorf("a script sees %q, want %q", script.String(), want)
	}
	names, _ := o.Steps()
	names[0] = "changed"
	if again, _ := o.Steps(); again[0] != "load" {
		t.Error("a caller has changed the steps")
	}
}

func TestStepsAreBounded(t *testing.T) {
	t.Parallel()
	const most, line = 1000, 4096
	var o logs.Output
	for i := range 3 * most {
		o.Step(fmt.Sprint("step ", i))
	}
	if names, at := o.Steps(); len(names) != most || at != most-1 || names[at] != fmt.Sprint("step ", 3*most-1) {
		t.Errorf("%d steps, the one under way is %d, want the newest %d", len(names), at, most)
	}
	many := make([]string, 3*most)
	for i := range many {
		many[i] = strings.Repeat("é", line)
	}
	o.Step("now", many...)
	names, at := o.Steps()
	if len(names) != most || names[at] != "now" {
		t.Errorf("%d steps, %q under way, want %d and the one just named", len(names), names[at], most)
	}
	if last := names[len(names)-1]; len(last) > line || !utf8.ValidString(last) {
		t.Errorf("a name of %d bytes, valid = %v", len(last), utf8.ValidString(last))
	}
}

func TestOutputIsSafeForConcurrentUse(t *testing.T) {
	t.Parallel()
	const writers, each = 4, 500
	var o logs.Output
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range each {
				fmt.Fprintf(&o, "writer %d line %d\n", w, i)
				o.Progress(int64(i), each)
				if i%100 == 0 {
					o.Step("step", "another")
				}
			}
		})
		wg.Go(func() {
			for range each {
				requireSafe(t, o.Lines())
				o.Steps()
				o.Percent()
			}
		})
	}
	wg.Wait()
	if got := o.Lines(); len(got) != writers*each+1 { // one for the step, which all of them are at
		t.Errorf("%d lines, want %d", len(got), writers*each+1)
	}
}

func TestLinesIsACopy(t *testing.T) {
	t.Parallel()
	var o logs.Output
	_, _ = io.WriteString(&o, "one\ntwo\n")
	got := o.Lines()
	got[0] = "changed"
	_ = append(got, "three")
	if again := o.Lines(); !slices.Equal(again, []string{"one", "two"}) {
		t.Errorf("Lines() = %q after a caller changed its copy", again)
	}
}

func TestTaskOutput(t *testing.T) {
	t.Parallel()
	work := func(ctx context.Context) {
		fmt.Fprintln(logs.TaskOutput(ctx), "\x1b[32mworking\x1b[0m")
		logs.TaskOutput(ctx).Progress(1, 2)
	}
	t.Run("nobody looks", func(t *testing.T) {
		t.Parallel()
		work(context.Background()) // must not panic
		if logs.TaskOutput(context.Background()) == nil {
			t.Error("no Output")
		}
	})
	t.Run("an Output", func(t *testing.T) {
		t.Parallel()
		var o logs.Output
		ctx := logs.WithOutput(context.Background(), &o)
		if logs.TaskOutput(ctx) != &o {
			t.Error("another Output than the one given")
		}
		work(ctx)
		if pct, _ := o.Percent(); pct != 50 || !slices.Equal(o.Lines(), []string{"working"}) {
			t.Errorf("Lines() = %q at %v%%", o.Lines(), pct)
		}
	})
	t.Run("another writer gets everything as it is", func(t *testing.T) {
		t.Parallel()
		var b bytes.Buffer
		ctx := logs.WithOutput(context.Background(), &b)
		work(ctx)
		work(ctx)
		if want := strings.Repeat("\x1b[32mworking\x1b[0m\n", 2); b.String() != want {
			t.Errorf("wrote %q, want %q", b.String(), want)
		}
		if got := logs.TaskOutput(ctx).Lines(); len(got) != 2 {
			t.Errorf("Lines() = %q, want both", got)
		}
	})
	t.Run("a writer that fails does not stop the work", func(t *testing.T) {
		t.Parallel()
		ctx := logs.WithOutput(context.Background(), brokenWriter{})
		if n, err := io.WriteString(logs.TaskOutput(ctx), "text"); n != 4 || err != nil {
			t.Errorf("Write = %d, %v", n, err)
		}
	})
	t.Run("no writer", func(t *testing.T) {
		t.Parallel()
		work(logs.WithOutput(context.Background(), nil)) // must not panic
	})
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func BenchmarkOutputWrite(b *testing.B) {
	line := []byte("\x1b[32mGet:42\x1b[0m http://packages.example.com stable/main amd64 thing-42 [312 kB]\n")
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	var o logs.Output
	for b.Loop() {
		_, _ = o.Write(line)
	}
}

// BenchmarkOutputLines is what each frame that shows a full Output costs.
func BenchmarkOutputLines(b *testing.B) {
	var o logs.Output
	for i := range 6000 {
		fmt.Fprintf(&o, "line %d %s\n", i, strings.Repeat("x", rand.IntN(100)))
	}
	b.ReportAllocs()
	for b.Loop() {
		o.Lines()
	}
}
