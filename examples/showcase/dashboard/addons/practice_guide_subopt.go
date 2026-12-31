package addons

import "github.com/CeeSmag/dashygotui/examples/showcase/dashboard"

// The row that opens the guided setup, and what the guide says when all is done.

var practiceGuideOpt = dashboard.Option{Label: "Lead Me Through It", Opens: "practice.guide"}

func practiceNext(s dashboard.State) []string {
	return []string{
		"The practice server " + s.Practice.Status("name", "").Text + " is ready. If it existed, you would open:", "",
		"  https://practice.local:8443", "",
		"Nothing on this computer was changed. Start the showcase again to practice once more.",
	}
}
