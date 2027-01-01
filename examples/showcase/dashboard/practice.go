package dashboard

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/steps"
)

// Short names for the rows of a guided setup.
type (
	// Job is a row that does something that takes a while.
	Job = stdaddons.Job[State]
	// Steps are rows to be done in order, and a window that leads through them.
	Steps = steps.List[State]
)

// withPractice gives every state of cfg a server to practice on. Its work takes pace for a
// line of output, 120 milliseconds by default.
func withPractice(pace time.Duration, cfg dashygotui.Config[State]) dashygotui.Config[State] {
	p, poll := &Practice{pause: cmp.Or(pace, 120*time.Millisecond)}, cfg.Poll
	cfg.Initial.Practice = p
	cfg.Poll = func(ctx context.Context) (State, error) {
		s, err := poll(ctx)
		s.Practice = p
		return s, err
	}
	return cfg
}

// Practice is an invented server for the guided setup to set up. It is a few words in
// memory: nothing that is done to it touches this computer, and a new run of the program
// finds it as bare as before.
type Practice struct {
	pause time.Duration // between two lines of output

	mu    sync.Mutex
	parts map[string]part
	tried bool // the tools have been installed once, which fails
}

// part is a part of the server that is there from a moment on.
type part struct {
	value string
	from  time.Time
}

// Status is how a part stands: what it was set to, or missing.
func (p *Practice) Status(name, missing string) dashygotui.Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	if have, ok := p.parts[name]; ok && !time.Now().Before(have.from) {
		return dashygotui.Status{Tone: dashygotui.ToneGood, Text: have.value}
	}
	return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: missing}
}

// Set sets a part, which shows after a while.
func (p *Practice) Set(name, value string, after time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.parts == nil {
		p.parts = map[string]part{}
	}
	p.parts[name] = part{value: value, from: time.Now().Add(after)}
}

// Install pretends to install the tools. The first time it fails, to show what happens
// then.
func (p *Practice) Install(ctx context.Context) (string, error) {
	const tools = 24
	logs.TaskOutput(ctx).Step("Ask the package server", "Unpack the tools", "Look whether they work")
	if err := p.lines(ctx, 8, false, "Question %d ..."); err != nil {
		return "", err
	}
	logs.TaskOutput(ctx).Step("Unpack the tools")
	for i := 1; i <= tools; i++ {
		if err := p.write(ctx, i, tools, fmt.Sprintf("Unpacking invented-tool-%d ...", i)); err != nil {
			return "", err
		}
		if i == tools/2 && p.firstTry() {
			return "", errors.New("the invented package server did not answer: it does so the first time, try again")
		}
	}
	logs.TaskOutput(ctx).Step("Look whether they work")
	if err := p.lines(ctx, 8, false, "Trying invented-tool-%d ..."); err != nil {
		return "", err
	}
	p.Set("tools", "Installed", 0)
	return "The tools are installed.", nil
}

// Start pretends to start the server, which answers a little later, as servers do.
func (p *Practice) Start(ctx context.Context) (string, error) {
	for i, line := range []string{"Reading the settings", "Opening the door", "Listening"} {
		if err := p.write(ctx, i+1, 3, line); err != nil {
			return "", err
		}
	}
	p.Set("server", "Running", 20*p.pause)
	return "The server was started.", nil
}

// Report pretends to turn the daily report on.
func (p *Practice) Report(ctx context.Context) (string, error) {
	p.Set("report", "On", 0)
	return "The report is on.", p.write(ctx, 1, 1, "Reports go out at 7:00")
}

// Update pretends to install a new version of the showcase, in steps: how far it is can be said of
// some of them and not of others.
func (p *Practice) Update(ctx context.Context) (string, error) {
	out := logs.TaskOutput(ctx)
	out.Step("Download the new version", "Check it", "Replace the files", "See whether it starts")
	for _, step := range []struct {
		name, line string
		known      bool
	}{
		{"Download the new version", "Part %d ...", true},
		{"Check it", "Looking at part %d ...", false},
		{"Replace the files", "Replacing invented-file-%d ...", true},
		{"See whether it starts", "Waiting for an answer, try %d ...", false},
	} {
		out.Step(step.name)
		if err := p.lines(ctx, 16, step.known, step.line); err != nil {
			return "", err
		}
	}
	return "The update is installed. Start the showcase again.", nil
}

// lines writes n lines, which have their number in them. How far it is, is known or not.
func (p *Practice) lines(ctx context.Context, n int, known bool, line string) error {
	total := 0
	if known {
		total = n
	}
	for i := 1; i <= n; i++ {
		if err := p.write(ctx, i, total, fmt.Sprintf(line, i)); err != nil {
			return err
		}
	}
	return nil
}

func (p *Practice) firstTry() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	first := !p.tried
	p.tried = true
	return first
}

// write writes a line of output, says how far the work is, if total is not 0, and takes its time.
func (p *Practice) write(ctx context.Context, done, total int, line string) error {
	out := logs.TaskOutput(ctx)
	fmt.Fprintln(out, line)
	out.Progress(int64(done), int64(total))
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(p.pause):
		return nil
	}
}
