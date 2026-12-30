package addons

import (
	"fmt"
	"runtime"

	"github.com/CeeSmag/dashygotui/panel"

	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
)

// A panel inside the Details window: the name of its file starts with the window's.
var detailsRuntimeSubwidget = dashboard.Widget{
	Title: "Runtime",
	Fields: func(*dashboard.Ctx) []panel.Field {
		return []panel.Field{
			{Label: "Go", Value: runtime.Version()},
			{Label: "System", Value: runtime.GOOS + "/" + runtime.GOARCH},
			{Label: "CPUs", Value: fmt.Sprint(runtime.NumCPU())},
		}
	},
}
