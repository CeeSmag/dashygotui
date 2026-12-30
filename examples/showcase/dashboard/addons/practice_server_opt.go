package addons

import (
	"context"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
)

// A step whose status follows its work a little later. The guide waits for it.

var practiceServerOpt = dashboard.Job{
	Label:  "Start the Server",
	Help:   "It then runs in the background.",
	Status: func(s dashboard.State) dashygotui.Status { return s.Practice.Status("server", "Stopped") },
	Work:   func(ctx context.Context, s dashboard.State) (string, error) { return s.Practice.Start(ctx) },
}
