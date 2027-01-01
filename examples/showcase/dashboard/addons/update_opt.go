package addons

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
)

// Install an Update: a job in steps, which its pop-up shows with a bar: see Update in practice.go.
// It must not be stopped halfway (MustFinish). It offers no x, and
// who quits meanwhile can only wait for it. When it has succeeded it ends the showcase
// (OnSuccess), as an application does that has replaced itself. main prints the message.

var updateOption = dashboard.Job{
	Label: "Install an Update",
	Changes: func(dashboard.State) []string {
		return []string{"Nothing: it only pretends.", "The showcase ends when it is done."}
	},
	Work:       func(ctx context.Context, s dashboard.State) (string, error) { return s.Practice.Update(ctx) },
	MustFinish: true,
	OnSuccess:  func(c *dashboard.Ctx, message string) tea.Cmd { return c.Quit("updated", message) },
}
