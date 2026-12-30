package addons

import (
	"time"

	"github.com/CeeSmag/dashygotui/examples/demo/dashboard"
	"github.com/CeeSmag/dashygotui/panel"
)

// System: meters for CPU, memory and disk, read straight from the polled state.

var systemWidget = dashboard.Widget{
	Title: "System", Subtitle: "synthetic readings",
	Badge: func(c *dashboard.Ctx) string {
		if !c.Ready() {
			return c.Badge("starting")
		}
		th := c.Theme()
		return th.Green.Render(th.G.Bullet + " LIVE")
	},
	Fields: func(c *dashboard.Ctx) []panel.Field {
		s := c.State()
		return []panel.Field{
			{Label: "CPU", Meter: &s.CPU},
			{Label: "Memory", Meter: &s.Mem},
			{Label: "Disk", Meter: &s.Disk},
			{Label: "Uptime", Value: s.Uptime.Truncate(time.Second).String()},
		}
	},
}
