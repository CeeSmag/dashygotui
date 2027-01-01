package stdaddons_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// The documents say what the task of a job goes by, for one who shows or stops it
// elsewhere: "job." and its ID.
func TestJobTaskGoesByItsID(t *testing.T) {
	type state struct{}
	var d *dashtest.Driver
	page := dashygotui.Page[state]{Title: "Home",
		Badge: func(c *dashygotui.Context[state]) string {
			return fmt.Sprintf("running %v: %s", c.Task("job.backup").Running(), strings.Join(c.Task("job.backup").Output.Lines(), ""))
		},
		Panels: []dashygotui.Panel[state]{{Title: "Rows", Items: []dashygotui.Addon[state]{
			stdaddons.Job[state]{ID: "backup", Label: "Back Up", Work: func(ctx context.Context, _ state) (string, error) {
				fmt.Fprintln(logs.TaskOutput(ctx), "copying")
				d.RequireContains("running true: copying")
				d.Press("s")
				return "", ctx.Err()
			}},
		}}}}
	stop := dashygotui.Shortcut[state]{Key: "s", Do: func(c *dashygotui.Context[state]) { c.StopTask("job.backup") }}
	d = dashtest.New(t, dashygotui.Config[state]{Title: "T",
		Poll: func(context.Context) (state, error) { return state{}, nil },
		Map:  dashygotui.Map[state]{Pages: []dashygotui.Page[state]{page}, Shortcuts: []dashygotui.Shortcut[state]{stop}}}, 110, 24)
	d.Press("enter")
	d.RequireContains("running false: copying", "[- canceled]")
}
