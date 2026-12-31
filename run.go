package dashygotui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Model returns a fresh Bubble Tea model for the dashboard, for embedding in a
// larger program or driving from tests (see the dashtest package). Most
// applications call [Dashboard.Run] instead.
//
// ctx cancels the dashboard's background work (polls and tasks), but for a job that must
// finish. A program that embeds the model decides for itself how long to wait for that when it
// ends; [Dashboard.Run] waits.
func (d *Dashboard[S]) Model(ctx context.Context) tea.Model { return newModel(ctx, d) }

// Run shows the dashboard full-screen and blocks until the user quits or ctx is
// cancelled. It returns why the dashboard ended; the application decides what
// to do about it, for example printing ExitInfo.Message or starting an
// uninstaller once the terminal is back to normal.
//
// A quit the user asked for, and a cancelled ctx, are not errors.
//
// A user who quits while something is under way that they know of is asked first, and can wait
// for its end; see [Context.RunTask]. A cancelled ctx, and a signal that ends the program,
// ask nobody.
//
// Quitting cancels the ctx of every task that is under way. Run then gives them a second to
// return, with the terminal back to normal already: the program may end right after Run, and
// a command that a task has started would live on, because nobody had told it to stop. With
// no task under way Run returns at once.
//
// A job that must finish (stdaddons.Job.MustFinish) is not told to stop, and Run returns only
// after it has ended, however long that takes.
//
// Closing the terminal sends the program a signal that ends it at once, tasks and all. To have
// it stop them as quitting does, and to let a job finish that must, turn that signal into a
// cancelled ctx in main:
//
//	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP)
//	defer stop()
//	info, err := d.Run(ctx)
func (d *Dashboard[S]) Run(ctx context.Context) (ExitInfo, error) { return d.runWith(ctx) }

// tasksEnd is how long Run waits for the tasks that are under way when the user quits.
const tasksEnd = time.Second

// runWith is Run with options for Bubble Tea, which a test needs.
func (d *Dashboard[S]) runWith(ctx context.Context, opts ...tea.ProgramOption) (ExitInfo, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newModel(ctx, d)
	final, err := d.show(m, append(opts, tea.WithContext(ctx)))
	cancel()
	m.working.wait(tasksEnd)
	m.finishing.wait(0)

	last := m
	if f, ok := final.(*model[S]); ok && f != nil {
		last = f
	}
	if err != nil && !errors.Is(err, tea.ErrInterrupted) && !errors.Is(err, tea.ErrProgramKilled) && !errors.Is(err, context.Canceled) {
		return last.exit, fmt.Errorf("running dashboard: %w", err)
	}
	return last.exit, nil
}

// show runs m in the terminal, which is back to normal when it returns.
func (d *Dashboard[S]) show(m *model[S], opts []tea.ProgramOption) (tea.Model, error) {
	if d.cfg.AltScroll {
		restore := enableAltScroll(os.Stdout)
		defer restore()
	}
	prog := tea.NewProgram(m, opts...)
	defer d.Attach(prog)()
	return prog.Run()
}

// enableAltScroll asks the terminal to translate wheel notches into arrow keys
// while the alternate screen is up (DEC private mode 1007), after saving
// whatever the terminal had set, and returns a function that puts the setting
// back. Terminals that do not implement it ignore both sequences and only the
// keyboard scrolls. This writes terminal control sequences only, never
// application output.
func enableAltScroll(w io.Writer) func() {
	_, _ = io.WriteString(w, "\x1b[?1007s\x1b[?1007h") // best effort: a terminal that rejects it just keeps its default
	return func() { _, _ = io.WriteString(w, "\x1b[?1007r") }
}
