package addons

import (
	"context"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
)

// An optional step: muted while it is off, so the guide leaves it out unless the user
// includes it with Space.

var practiceReportOpt = dashboard.Job{
	Label: "Send a Daily Report",
	Help:  "Not needed. Include it with Space.",
	Status: func(s dashboard.State) dashygotui.Status {
		st := s.Practice.Status("report", "Off - optional")
		if st.Tone == dashygotui.ToneDanger {
			st.Tone = dashygotui.ToneMuted
		}
		return st
	},
	Work: func(ctx context.Context, s dashboard.State) (string, error) { return s.Practice.Report(ctx) },
}
