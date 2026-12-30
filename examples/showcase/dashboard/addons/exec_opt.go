package addons

import (
	"context"
	"os/exec"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
)

// Run External Command: Context.Exec suspends the dashboard, runs a program
// attached to the terminal, and resumes. The function after the tag takes the
// outcome. (This one needs a Unix shell; elsewhere it reports the error.)

var execOption = dashboard.Option{
	Label: "Run External Command",
	Run: func(c *dashboard.Ctx) tea.Cmd {
		cmd := exec.CommandContext(context.Background(), "sh", "-c", `printf '\nHello from a child process.\n\nThe dashboard is suspended while this runs.\n'; printf 'Press Enter to return... '; read _`)
		return c.Exec(cmd, "exec", func(c *dashboard.Ctx, res dashygotui.TaskResult) tea.Cmd {
			if res.Err == nil { // the footer shows a failure by itself
				c.Flash("External command finished")
			}
			return nil
		})
	},
}
