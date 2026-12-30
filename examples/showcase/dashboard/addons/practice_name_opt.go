package addons

import (
	"context"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/modal"
)

// A step that needs the user: any row with a Status. The guide opens its pop-up and goes
// on once the status is good.

var practiceNameOpt = dashboard.Option{
	Label:  "Name the Server",
	Help:   "So that you can tell it from others. You can change it later.",
	Status: func(s dashboard.State) dashygotui.Status { return s.Practice.Status("name", "Not set") },
	Modal: func(c *dashboard.Ctx) dashboard.Modal {
		s := c.State()
		return &modal.Edit[dashboard.State]{Title: "Name the Server", Initial: "home", Save: func(_ context.Context, name string) (string, error) {
			s.Practice.Set("name", name, 0)
			return "The server is called " + name + ".", nil
		}}
	},
}
