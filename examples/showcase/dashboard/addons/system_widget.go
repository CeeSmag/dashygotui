package addons

import (
	"time"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// System: meters, a labelled divider inside a panel, and the footer-style
// spinner driven by Context.Ticks. Shows Widget.Badge, MinHeight and Subtitle, and
// Fields with a Render below them.

var systemWidget = dashboard.Widget{
	Title: "System", Subtitle: "meters and a divider", MinHeight: 9,
	Badge: func(c *dashboard.Ctx) string {
		th := c.Theme()
		if c.Err() != nil {
			return th.Red.Render(th.G.Cross + " no data")
		}
		return th.Green.Render(th.Spinner(c.Ticks()) + " live")
	},
	Fields: func(c *dashboard.Ctx) []panel.Field {
		s := c.State()
		return []panel.Field{{Label: "CPU", Meter: &s.CPU}, {Label: "Memory", Meter: &s.Mem}, {Label: "Disk", Meter: &s.Disk}}
	},
	Render: func(c *dashboard.Ctx, size dashygotui.Size) []string {
		th, s := c.Theme(), c.State()
		return append([]string{panel.Divider("TRAFFIC")}, // a labelled rule across the panel
			panel.Fields(th, size.Cols,
				panel.Field{Label: "In", Value: th.Green.Render(th.G.Down+" ") + text.Rate(s.NetIn)},
				panel.Field{Label: "Out", Value: th.Cyan.Render(th.G.Up+" ") + text.Rate(s.NetOut)},
				panel.Field{Label: "Uptime", Value: s.Uptime.Truncate(time.Second).String()},
			)...)
	},
}
