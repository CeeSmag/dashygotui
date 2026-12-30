package addons

import (
	"fmt"
	"time"

	"github.com/CeeSmag/dashygotui/panel"

	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
)

// A panel of live numbers. Fields runs for every frame and reads the latest State.
var processWidget = dashboard.Widget{
	Title: "This Program",
	Fields: func(c *dashboard.Ctx) []panel.Field {
		s := c.State()
		return []panel.Field{
			{Label: "Time", Value: s.Time.Format(time.TimeOnly)},
			{Label: "Memory", Value: fmt.Sprintf("%d KB", s.Memory/1024)},
			{Label: "Goroutines", Value: fmt.Sprint(s.Goroutines)},
		}
	},
}
