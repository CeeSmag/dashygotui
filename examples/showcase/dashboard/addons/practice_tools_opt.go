package addons

import (
	"context"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
)

// A step that does something: a Job. It says what it will change, names the parts of its work, writes
// output, says how far it is, can be stopped, and fails the first time on purpose.

var practiceToolsOpt = dashboard.Job{
	Label:   "Install the Tools",
	Help:    "The server needs them to work. This one fails the first time, to show what you can do then.",
	Status:  func(s dashboard.State) dashygotui.Status { return s.Practice.Status("tools", "Missing") },
	Changes: func(dashboard.State) []string { return []string{"Nothing: it pretends to install 24 tools."} },
	Work:    func(ctx context.Context, s dashboard.State) (string, error) { return s.Practice.Install(ctx) },
}
