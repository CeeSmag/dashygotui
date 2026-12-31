package dashygotui_test

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// screen is a terminal nobody looks at. It notes when it was last written to.
type screen struct {
	bytes.Buffer
	last time.Time
}

func (s *screen) Write(p []byte) (int, error) {
	s.last = time.Now()
	return s.Buffer.Write(p)
}

// quitAfter starts a dashboard, presses x, which runs work, and quits with q. It returns how
// long it took from then until Run returned, and how long before that the last was
// written to the terminal, and what. Time is synctest's.
func quitAfter(t *testing.T, work func(*ctx) tea.Cmd) (all, after time.Duration, out string) {
	t.Helper()
	t.Cleanup(func() { time.Sleep(2 * time.Hour) }) // synctest wants every goroutine to end, Bubble Tea's timers too
	dash, err := dashygotui.New(baseConfig(shortcut(work)))
	if err != nil {
		t.Fatal(err)
	}
	keyboard, press := io.Pipe()
	defer keyboard.Close()
	var pressed time.Time
	go func() {
		for _, key := range "xq" {
			time.Sleep(time.Second)
			pressed = time.Now()
			_, _ = io.WriteString(press, string(key))
		}
	}()
	tty := &screen{}
	if _, err := dash.RunWith(t.Context(), tea.WithInput(keyboard), tea.WithOutput(tty), tea.WithWindowSize(120, 30), tea.WithoutSignalHandler()); err != nil {
		t.Errorf("Run: %v", err)
	}
	return time.Since(pressed), time.Since(tty.last), tty.String()
}

// The process ends soon after Run returns. A command that a task has started must have
// got its signal by then, so Run waits for the task to return: not for ever, and with the
// terminal as it was.
func TestQuittingWaitsForTheTasksUnderWay(t *testing.T) {
	t.Parallel()
	const slow, never = 300 * time.Millisecond, time.Hour
	task := func(ends time.Duration, ended *atomic.Bool) func(*ctx) tea.Cmd {
		return func(c *ctx) tea.Cmd {
			return c.RunTask("work", "", func(run context.Context) (string, error) {
				<-run.Done()
				time.Sleep(ends)
				ended.Store(true)
				return "", run.Err()
			})
		}
	}
	tests := []struct {
		name  string
		ends  time.Duration // how long after it is told to
		ended bool
		waits time.Duration
	}{
		{"it listens", 0, true, 0},
		{"it cleans up first", slow, true, slow},
		{"it does not listen", never, false, time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var ended atomic.Bool
				_, waited, _ := quitAfter(t, task(tt.ends, &ended))
				if got := ended.Load(); got != tt.ended || waited != tt.waits {
					t.Errorf("Run returned after %v with the task ended = %v, want %v and %v", waited, got, tt.waits, tt.ended)
				}
			})
		})
	}
	t.Run("several", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			var one, two atomic.Bool
			_, waited, _ := quitAfter(t, func(c *ctx) tea.Cmd { return tea.Batch(task(0, &one)(c), task(slow, &two)(c)) })
			if !one.Load() || !two.Load() || waited != slow {
				t.Errorf("Run returned after %v with the tasks ended = %v and %v, want all of them", waited, one.Load(), two.Load())
			}
		})
	})
	t.Run("the terminal is as it was meanwhile", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			var ended atomic.Bool
			_, waited, out := quitAfter(t, task(slow, &ended))
			if waited != slow || !strings.Contains(out, "\x1b[?1049l") {
				t.Errorf("the terminal was written to %v before Run returned, want %v: nothing is left to restore after the wait", waited, slow)
			}
		})
	})
}

func TestQuittingWithNothingUnderWayDoesNotWait(t *testing.T) {
	t.Parallel()
	never := func(context.Context) (string, error) { t.Error("the second task ran"); return "", nil }
	for name, work := range map[string]func(*ctx) tea.Cmd{
		"no task":            noop,
		"one that has ended": func(c *ctx) tea.Cmd { return c.RunTask("work", "", ok) },
		"one whose command was dropped": func(c *ctx) tea.Cmd {
			_ = c.RunTask("work", "", ok)
			return nil
		},
		"one that waits its turn": func(c *ctx) tea.Cmd {
			return tea.Sequence(func() tea.Msg { time.Sleep(time.Minute); return nil }, c.RunTask("work", "", never))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				if all, _, _ := quitAfter(t, work); all != 0 {
					t.Errorf("Run returned %v after the key, want at once", all)
				}
			})
		})
	}
}

// A job that must finish is not told to stop by what ends the dashboard, and Run returns only
// once it has ended.
func TestRunWaitsForWhatMustFinish(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ takes, waits time.Duration }{
		"however long":                   {3 * time.Hour, 3*time.Hour - time.Second},
		"and not for one that has ended": {time.Millisecond, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				t.Cleanup(func() { time.Sleep(4 * time.Hour) }) // see quitAfter
				var done, told atomic.Bool
				dash, err := dashygotui.New(baseConfig(mustFinish(func(run context.Context) {
					time.Sleep(tt.takes)
					done.Store(true)
					told.Store(run.Err() != nil)
				})))
				if err != nil {
					t.Fatal(err)
				}
				run, closed := context.WithCancel(t.Context())
				keyboard, press := io.Pipe()
				defer keyboard.Close()
				var at time.Time
				go func() {
					_, _ = io.WriteString(press, "x")
					time.Sleep(time.Second)
					at = time.Now()
					closed() // as main does when the terminal is closed
				}()
				if _, err := dash.RunWith(run, tea.WithInput(keyboard), tea.WithOutput(io.Discard), tea.WithWindowSize(120, 30), tea.WithoutSignalHandler()); err != nil {
					t.Errorf("Run: %v", err)
				}
				if waited := time.Since(at); waited != tt.waits || !done.Load() || told.Load() {
					t.Errorf("Run returned after %v with the work done = %v and told to stop = %v, want %v, done and not told", waited, done.Load(), told.Load(), tt.waits)
				}
			})
		})
	}
}

// mustFinish is a job on the key x that must finish.
func mustFinish(work func(run context.Context)) *collect.List[state] {
	r := collect.New[state]()
	r.Add(dashygotui.Hotkey[state]{Key: "x", Item: stdaddons.Job[state]{Label: "Update", MustFinish: true,
		Work: func(run context.Context, _ state) (string, error) { work(run); return "", nil }}})
	return r
}

// What must finish does not begin when the dashboard is over: nobody would see it.
func TestWhatMustFinishDoesNotBeginAfterTheEnd(t *testing.T) {
	t.Parallel()
	dash, err := dashygotui.New(baseConfig(mustFinish(func(context.Context) { t.Error("it began after the end") })))
	if err != nil {
		t.Fatal(err)
	}
	run, quit := context.WithCancel(context.Background())
	m := &rawModel{t: t, m: dash.Model(run)}
	cmd := m.send(dashtest.KeyPress("x"))
	quit()
	for _, msg := range messages(cmd) {
		m.send(msg)
	}
}

// A list of jobs, or a then, goes on where work ends. After the user has chosen to stop and
// leave it must not begin the next one, in the moment before the program is over.
func TestNothingBeginsOnceTheUserHasLeft(t *testing.T) {
	t.Parallel()
	never := func(context.Context) (string, error) { t.Error("the next one ran"); return "", nil }
	m, start := newRaw(t, baseConfig(shortcut(func(c *ctx) tea.Cmd {
		return c.RunTask("one", "One...", ok, func(c *ctx, _ result) tea.Cmd { return c.RunTask("two", "Two...", never) })
	})))
	m.exec(start)
	ends := messages(m.send(dashtest.KeyPress("x")))
	m.send(dashtest.KeyPress("ctrl+c"))
	left := messages(m.send(dashtest.KeyPress("ctrl+c")))
	for _, msg := range ends {
		m.exec(m.send(msg))
	}
	if !slices.Contains(left, tea.Msg(tea.QuitMsg{})) {
		t.Errorf("the second key sent %v, want it to quit", left)
	}
}
