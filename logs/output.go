package logs

import (
	"context"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/CeeSmag/dashygotui/text"
)

// What an [Output] keeps at most: enough for a long installation, and a program that
// writes without end, or never ends a line, cannot fill the memory.
const (
	outputLines = 5000
	outputBytes = 1 << 20
	outputLine  = 4096
	outputSteps = 1000
)

// Output keeps what a command or a long task writes, so a dashboard can show it while
// it runs and still has it after a failure. It is an [io.Writer]: give it to a command
// as its Stdout and Stderr. [TaskOutput] returns the one of a task.
//
// It keeps text, not a terminal: colours, cursor movements, titles and every other escape
// sequence and control character are dropped, and so are the marks that turn the direction
// of writing around, so each line is safe to draw. A carriage return starts the line over
// and a backspace takes a character back, as progress meters expect. A tab is four spaces,
// and what is not UTF-8 becomes U+FFFD.
//
// It keeps the newest 5000 lines, or fewer when they are more than a megabyte
// together, and the first 4096 bytes of each. Of the steps it keeps the newest 1000.
//
// The zero value is ready to use, and it is safe for concurrent use.
type Output struct {
	mu          sync.Mutex
	lines       []string // the lines that have ended, as they are drawn
	size        int      // bytes in lines
	line        []byte   // the line being written, as it came
	rewind      bool     // a carriage return came: the next character starts the line over
	done, total int64
	steps       []string  // those that have begun, and then those to come
	begun       int       // how many have
	tee         io.Writer // also gets everything as it came, see WithOutput; nil for none
}

var _ io.Writer = (*Output)(nil)

// Write implements [io.Writer]. It never fails.
func (o *Output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.write(p)
	return len(p), nil
}

// write is Write for who holds the lock.
func (o *Output) write(p []byte) {
	for _, b := range p {
		switch {
		case b == '\n':
			o.endLine()
		case b == '\r':
			o.rewind = true
		case o.rewind:
			o.line, o.rewind = append(o.line[:0], b), false
		case len(o.line) < outputLine:
			o.line = append(o.line, b)
		}
	}
	if o.tee != nil {
		_, _ = o.tee.Write(p) // a failure to show the output must not stop the work that writes it
	}
}

// endLine files the line being written and lets go of the oldest that are too many.
// The caller holds the lock.
func (o *Output) endLine() {
	line := o.line
	if len(line) == outputLine { // cut, perhaps inside a character
		line = whole(line)
	}
	s := clean(line)
	o.lines, o.size = append(o.lines, s), o.size+len(s)
	o.line, o.rewind = o.line[:0], false
	for len(o.lines) > outputLines || o.size > outputBytes {
		o.size -= len(o.lines[0])
		o.lines[0] = "" // the array behind lines lives on for a while
		o.lines = o.lines[1:]
	}
}

// Lines returns the lines kept, oldest first, and last the one being written, if there
// is anything on it.
func (o *Output) Lines() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	lines := slices.Clone(o.lines)
	if s := clean(whole(o.line)); s != "" {
		lines = append(lines, s)
	}
	return lines
}

// Progress says how far the work is, or the step of it that is under way: done of total, in
// any unit. A total of 0 means nobody knows, as before the first call.
func (o *Output) Progress(done, total int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.done, o.total = done, total
}

// Percent returns how far the work is, from 0 to 100, and whether that is known.
func (o *Output) Percent() (pct float64, known bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.total <= 0 {
		return 0, false
	}
	return min(max(100*float64(o.done)/float64(o.total), 0), 100), true
}

// Step says that the work goes on with the step of that name, and which steps come after it, as
// far as that is known. The pop-up of a job shows them, each with its mark.
//
//	out := logs.TaskOutput(ctx)
//	out.Step("Download version 2", "Check it", "Restart the server") // once, at the start
//	out.Step("Check it")                                             // later, one at a time
//
// The step before it is done then, and what [Output.Progress] said of that is forgotten. A step to
// come that is passed over is dropped, and a name that was not announced is put in at this point.
// With next, those are the steps to come, whatever was announced before. The name is also written,
// as a line of its own. To name the step that is under way once more begins nothing, and nor does a
// name that comes when the function of the task has returned.
func (o *Output) Step(name string, next ...string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if w, ok := o.tee.(interface{ Over() bool }); ok && w.Over() {
		return // what the work has left behind does not say any more where it is
	}
	if name = stepName(name); name == "" {
		return
	}
	coming := slices.Clone(o.steps[o.begun:])
	at := slices.Index(coming, name)
	again := at < 0 && o.begun > 0 && o.steps[o.begun-1] == name
	if coming = coming[at+1:]; len(next) > 0 {
		coming = coming[:0]
		for _, n := range next[:min(len(next), outputSteps-1)] {
			if n = stepName(n); n != "" {
				coming = append(coming, n)
			}
		}
	}
	if again {
		o.begun-- // it takes its own place
	}
	o.steps = append(append(o.steps[:o.begun], name), coming...)
	o.begun++
	if over := len(o.steps) - outputSteps; over > 0 { // the oldest go, which are done
		clear(o.steps[:over])
		o.steps, o.begun = o.steps[over:], o.begun-over
	}
	if again {
		return
	}
	o.done, o.total = 0, 0
	if len(o.line) > 0 {
		name = "\n" + name
	}
	o.write([]byte(name + "\n"))
}

// stepName is the name of a step as it may be drawn, on one line.
func stepName(name string) string {
	line := []byte(text.OneLine(name))
	return clean(whole(line[:min(len(line), outputLine)]))
}

// Steps returns the steps that [Output.Step] has named, in order, and which of them is under way,
// or was when the work ended; at is -1 when the work has named none.
func (o *Output) Steps() (names []string, at int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.steps), o.begun - 1
}

// escape matches an escape sequence, or as much of one as there is before it breaks
// off: ESC [ and its parameters up to a letter, for colours and the cursor; ESC ] and
// the like, a title or a link, up to BEL or ESC \; and the short ones.
var escape = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]?|[\]PX^_][^\x07\x1b]*(?:\x07|\x1b\\)?|[ -/]*[0-~]?)`)

// dropped reports whether nothing of r is drawn: a control character, or a mark that turns the
// direction of writing around, with which a line could be made to read as another.
func dropped(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }

// clean is a line as it may be drawn. Whatever escape misses, no control character is
// left, and nothing moves the cursor or changes the terminal without one.
func clean(line []byte) string {
	s := escape.ReplaceAllString(strings.ToValidUTF8(string(line), "\uFFFD"), "")
	if strings.ContainsFunc(s, dropped) {
		out := make([]rune, 0, len(s))
		for _, r := range s {
			switch {
			case r == '\t':
				out = append(out, ' ', ' ', ' ', ' ')
			case r == '\b':
				out = out[:max(len(out)-1, 0)]
			case !dropped(r):
				out = append(out, r)
			}
		}
		s = string(out)
	}
	if cut := strings.TrimRight(s, " "); len(cut) < len(s) {
		return strings.Clone(cut) // not a piece of s, which would keep all of it
	}
	return s
}

// whole is line without a character at its end that is only half there.
func whole(line []byte) []byte {
	for i := len(line) - 1; i >= max(len(line)-utf8.UTFMax, 0); i-- {
		if utf8.RuneStart(line[i]) {
			if !utf8.FullRune(line[i:]) {
				return line[:i]
			}
			break
		}
	}
	return line
}

type outputKey struct{}

// TaskOutput is where the task that ctx belongs to writes what its user should see:
// use it in a function that a dashboard runs in the background, or in anything that
// one calls. A context without one gets an Output that nobody looks at, so the same
// function works outside a dashboard.
//
//	func install(ctx context.Context) (string, error) {
//		cmd := exec.CommandContext(ctx, "make", "install")
//		cmd.Stdout = logs.TaskOutput(ctx)
//		cmd.Stderr = cmd.Stdout
//		cmd.WaitDelay = 5 * time.Second // when it is stopped, do not wait for what it started
//		if err := cmd.Run(); err != nil {
//			return "", err
//		}
//		return "Installed.", nil
//	}
func TaskOutput(ctx context.Context) *Output {
	if o, ok := ctx.Value(outputKey{}).(*Output); ok {
		return o
	}
	return &Output{}
}

// WithOutput returns a context whose [TaskOutput] writes to w, for running such a
// function without a dashboard: [os.Stdout] in a script, or an [Output] in a test that
// reads what it wrote. An Output is used as it is; any other writer gets everything as
// it was written, escape sequences included.
func WithOutput(ctx context.Context, w io.Writer) context.Context {
	o, ok := w.(*Output)
	if !ok {
		o = &Output{tee: w}
	}
	return context.WithValue(ctx, outputKey{}, o)
}
