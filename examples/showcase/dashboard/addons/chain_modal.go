package addons

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/modal"
)

// New Project: pop-ups chained into a flow, each opened by the callback of the one
// before: Confirm, then Edit, then Notice. PushModal opens a step that Esc leads
// back from; OpenModal ends the flow, because the project is there now.

var chainOption = dashboard.Option{
	Label: "New Project (3 steps)",
	Modal: func(c *dashboard.Ctx) dashboard.Modal {
		return &modal.Confirm[dashboard.State]{
			Title: "Step 1 of 3", Lines: []string{"Create a new project?"}, Accept: "Continue",
			OnAccept: func(c *dashboard.Ctx) tea.Cmd {
				c.PushModal(&modal.Edit[dashboard.State]{
					Title: "Step 2 of 3", Help: "Name the project.",
					Submit: func(c *dashboard.Ctx, name string) tea.Cmd {
						c.OpenModal(&modal.Notice[dashboard.State]{
							Title: "Step 3 of 3", Badge: c.Badge("done"),
							Lines: []string{"Project \"" + name + "\" was created."},
						})
						return nil
					},
				})
				return nil
			},
		}
	},
}
