package addons

import (
	"fmt"
	"time"

	"github.com/CeeSmag/dashygotui/examples/demo/dashboard"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// Health: the top panel of the Diagnostics subpage.

var diagnosticsHealthSubwidget = dashboard.Widget{
	Title: "Health", Subtitle: "health of the demo service",
	Badge: func(c *dashboard.Ctx) string { return c.Theme().Green.Render(c.Theme().G.Bullet + " HEALTHY") },
	Fields: func(c *dashboard.Ctx) []panel.Field {
		s := c.State()
		return []panel.Field{
			{Label: "Uptime", Value: s.Uptime.Truncate(time.Second).String()},
			{Label: "Requests", Value: fmt.Sprintf("%d served", s.Requests)},
			{Label: "Traffic", Value: text.Rate(s.NetIn) + " in, " + text.Rate(s.NetOut) + " out"},
		}
	},
}
