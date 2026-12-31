package stdaddons_test

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/modal"
)

// Nothing that a user or an application can do stops a job that must finish, and nothing
// offers to.
func TestAJobThatMustFinish(t *testing.T) {
	t.Parallel()
	var a *jobApp
	stopped, runs := true, 0
	stop := dashygotui.Option[shop]{Label: "Stop", Do: func(c *shopCtx) { stopped = c.StopTask("job.job") }}
	a = newJobApp(t, shopJob{ID: "job", Label: "Update", MustFinish: true, Work: func(ctx context.Context, _ shop) (string, error) {
		runs++
		a.Press("enter")
		a.RequireContains("This must not be stopped halfway. You can close this: the work goes on.", "[Esc] Close")
		a.RequireAbsent("[x]", "Stop it")
		a.Press("x", "esc", "2", "enter")
		if stopped || ctx.Err() != nil {
			t.Errorf("StopTask = %v, the context says %v", stopped, ctx.Err())
		}
		a.requireRow("Update", "[0:00]")
		return "Updated.", nil
	}}, stop)
	a.Press("enter")
	a.requireRow("Update", "[✓ done]")
	// Once it has ended it is a job like the others.
	a.Press("1", "enter")
	if runs != 2 {
		t.Errorf("run %d times, want 2", runs)
	}
}

// Once for each success, whichever way the work was started, and never for anything else.
func TestOnSuccess(t *testing.T) {
	t.Parallel()
	const stopped = "stopped"
	var a *jobApp
	var said []string
	ends := "" // how the next work ends
	a = newJobApp(t, shopJob{ID: "job", Label: "Copy",
		Work: func(ctx context.Context, _ shop) (string, error) {
			switch ends {
			case stopped:
				a.Press("enter", "x")
				return "Copied.", ctx.Err()
			case "":
				return "Copied.", nil
			}
			return "Copied.", errFull
		},
		OnSuccess: func(c *shopCtx, message string) tea.Cmd {
			said = append(said, message)
			c.OpenModal(&modal.Notice[shop]{Title: "What Now"})
			return nil
		}})
	for i, tt := range []struct {
		name, ends string
		keys       []string
		more       int
	}{
		{"the row", "", []string{"1", "enter"}, 1},
		{"RunRow", "", []string{"ctrl+b"}, 1},
		{"a failure", "fails", []string{"1", "enter"}, 0}, // its pop-up is open now
		{"r there", "", []string{"r"}, 1},
		{"stopped", stopped, []string{"1", "enter"}, 0},
	} {
		before := len(said)
		ends = tt.ends
		a.Press(tt.keys...)
		if len(said) != before+tt.more {
			t.Fatalf("%d, %s: called %d times, want %d", i, tt.name, len(said)-before, tt.more)
		}
		if tt.more > 0 {
			a.RequireContains("What Now")
			if said[before] != "Copied." {
				t.Errorf("%s: it was given %q", tt.name, said[before])
			}
			a.Press("esc")
		}
	}
}
