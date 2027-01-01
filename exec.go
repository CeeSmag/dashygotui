package dashygotui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Exec suspends the dashboard, runs cmd attached to the terminal (for example a
// pager, an editor or an interactive login), and resumes. The outcome arrives
// as a [TaskResult] with the given tag, with Err set when the command failed. It is [ErrStopped]
// when the user has ended it with Ctrl+C, as one ends a log that is followed. then,
// if given, is what comes next, and takes that result, as [Context.RunTask] says.
//
// This is the only place the library touches os/exec, and it is only a wrapper
// over Bubble Tea's own suspend-and-resume. [Config.Exec] runs it.
func (c *Context[S]) Exec(cmd *exec.Cmd, tag string, then ...func(*Context[S], TaskResult) tea.Cmd) tea.Cmd {
	t := c.m.newTask(tag, then) // made now: the callback runs off the update loop
	return c.m.d.cfg.Exec(execCommand{cmd}, func(err error) tea.Msg { return taskMsg{task: t, err: stoppedByUser(err)} })
}

// stoppedByUser is err, the end of a command that had the terminal, or [ErrStopped] when the user
// has ended it with Ctrl+C: the interrupt itself, or how a shell says it.
func stoppedByUser(err error) error {
	if err != nil && (err.Error() == "signal: interrupt" || err.Error() == "exit status 130") {
		return ErrStopped
	}
	return err
}

// RunFirst is the error a task returns, before it has changed anything, when a
// command must run in the terminal first: one that asks for a password, a login
// or a licence to be accepted. The dashboard gives Cmd the terminal, as
// [Context.Exec] does, and then goes on with Then.
//
//	func (s State) Publish(ctx context.Context) (string, error) {
//		if !loggedIn(ctx) {
//			return "", &dashygotui.RunFirst{Cmd: login(), Refused: "not logged in; nothing was published"}
//		}
//		return upload(ctx)
//	}
//
// It works wherever the library runs a function in the background: in
// [Context.RunTask], a pop-up's Save, a setting's Save. To its row, its pop-up and its
// then it is one task: they see only how it ends. Whether the command is needed is found
// out in the background too, so it may take its time.
//
// A task may ask once. When it asks again, that is its error: a computer that forgets
// the password at once would ask for ever.
type RunFirst struct {
	// Cmd is the command to run first. Required.
	Cmd *exec.Cmd
	// Then is the work to do once Cmd has succeeded. It defaults to the task itself,
	// from its start.
	Then func(context.Context) (string, error)
	// Refused is what to say when Cmd fails, such as "not logged in; nothing was
	// changed". It defaults to the command's own error.
	Refused string
}

// Error implements error. It is what the user reads when the task asks in vain.
func (r *RunFirst) Error() string {
	switch {
	case r.Refused != "":
		return r.Refused
	case r.Cmd == nil:
		return "a command has to run first"
	}
	return execCommand{r.Cmd}.String() + " has to run first"
}

// refused is the task's error when Cmd failed with err.
func (r *RunFirst) refused(err error) error {
	if r.Refused != "" {
		return r
	}
	return fmt.Errorf("%w: %w", r, err)
}

// wants returns what t asks for with err, the error of its function: nil when that is
// an ordinary one, or when t has asked before.
func (t *task) wants(err error) *RunFirst {
	first, ok := errors.AsType[*RunFirst](err)
	if !ok || first.Cmd == nil || t.asked || t.start == nil {
		return nil
	}
	return first
}

// runFirst gives the command of first the terminal. The task goes on meanwhile: its row
// is busy and its message stays up.
func (m *model[S]) runFirst(t *task, first *RunFirst) tea.Cmd {
	t.asked, t.settled = true, true // nothing opens while the command has the terminal
	if t.Stopping {                 // told to since it asked: do not ask the user for a password now
		return t.start(t.fn) // ends at once
	}
	return m.d.cfg.Exec(execCommand{first.Cmd}, func(err error) tea.Msg {
		return firstDoneMsg{task: t, first: first, err: err}
	})
}

// afterFirst goes on with a task once the command it asked for has ended.
func (m *model[S]) afterFirst(msg firstDoneMsg) tea.Cmd {
	work := msg.first.Then
	switch {
	case msg.err != nil:
		work = func(context.Context) (string, error) { return "", msg.first.refused(msg.err) }
	case work == nil:
		work = msg.task.fn
	}
	msg.task.Began, msg.task.settled = m.now(), false // not when the user was asked
	return msg.task.start(work)
}

// execCommand lets an *exec.Cmd run under [tea.Exec], as tea.ExecProcess does.
// String gives its arguments, so a test can see what was run without importing
// os/exec.
type execCommand struct{ cmd *exec.Cmd }

func (e execCommand) Run() error { return e.cmd.Run() }

func (e execCommand) SetStdin(r io.Reader) {
	if e.cmd.Stdin == nil {
		e.cmd.Stdin = r
	}
}

func (e execCommand) SetStdout(w io.Writer) {
	if e.cmd.Stdout == nil {
		e.cmd.Stdout = w
	}
}

func (e execCommand) SetStderr(w io.Writer) {
	if e.cmd.Stderr == nil {
		e.cmd.Stderr = w
	}
}

// String is the command line: the arguments joined by spaces, such as
// "vi notes.txt".
func (e execCommand) String() string { return strings.Join(e.cmd.Args, " ") }
