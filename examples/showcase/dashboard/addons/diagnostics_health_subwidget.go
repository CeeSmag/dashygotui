package addons

import (
	"fmt"
	"time"

	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

// Health: the top panel of the Diagnostics subpage. MinHeight leaves room for the
// error, so the panel below does not move when there is one.

var diagnosticsHealthWidget = dashboard.Widget{
	Title: "Health", Subtitle: "health of the service", MinHeight: 8,
	Fields: func(c *dashboard.Ctx) []panel.Field {
		s := c.State()
		fields := []panel.Field{
			{Label: "Uptime", Value: s.Uptime.Truncate(time.Second).String()},
			{Label: "Requests", Value: fmt.Sprintf("%d served", s.Requests)},
			{Label: "Pushed", Value: fmt.Sprintf("%d events (Dashboard.Notify)", s.Events)},
			{Label: "Traffic", Value: text.Rate(s.NetIn) + " in, " + text.Rate(s.NetOut) + " out"},
		}
		if err := c.Err(); err != nil {
			fields = append(fields, panel.Field{Label: "Error", Value: c.Theme().Red.Render(err.Error())})
		}
		return fields
	},
}
