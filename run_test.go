package dashygotui_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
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
