package addons

import (
	"context"

	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// Simulate Outage: an on/off setting that the application keeps, and that makes Poll
// fail. Watch the Monitor tab turn STALE and the header turn red: Context.Err reports the
// poll error while Context.State keeps the last good data. The row says ON all the same:
// it shows what was saved until a poll has brought it back.

var outageSetting = stdaddons.Toggle[dashboard.State]{
	Label: "Simulate Outage",
	Get:   func(s dashboard.State) bool { return s.Outage },
	Save:  func(_ context.Context, s dashboard.State, on bool) (string, error) { return s.SetOutage(on) },
}
