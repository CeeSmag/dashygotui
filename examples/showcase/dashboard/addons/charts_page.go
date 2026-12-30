package addons

import (
	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// The Charts page's compact form: the numbers without the graphs. When to show
// it is any rule at all (Page.FallbackWhen, in the map).

func chartsSummary(c *dashboard.Ctx, size dashygotui.Size) []string {
	th, s := c.Theme(), c.State()
	rows := panel.Fields(th, size.Cols,
		panel.Field{Label: "CPU", Meter: &s.CPU},
		panel.Field{Label: "Memory", Meter: &s.Mem},
		panel.Field{Label: "Traffic", Value: text.Rate(s.NetIn) + " in, " + text.Rate(s.NetOut) + " out"},
	)
	return append(rows, th.Muted.Render("compact view: the graphs need a larger window"))
}

func chartsTooSmall(s dashygotui.Size) bool { return (s.Cols < 80 && s.Rows < 22) || s.Rows < 10 }
