package addons

import (
	"context"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
)

// An action that takes time: RunTask does it in the background and shows the result.
var freeMemoryOpt = dashboard.Option{
	Label: "Free Memory",
	Help:  "Gives memory that is not needed any more back to the computer. Nothing is lost.",
	Run: func(c *dashboard.Ctx) tea.Cmd {
		return c.RunTask("free_memory", "Freeing memory...", func(context.Context) (string, error) {
			debug.FreeOSMemory()
			return "Memory freed.", nil
		})
	},
}
