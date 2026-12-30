package addons

import "github.com/CeeSmag/dashygotui/examples/showcase/dashboard"

// The Practice Setup window: a row that opens the guided setup, and the steps.
func practicePage() dashboard.Page {
	return dashboard.Page{ID: "practice", Row: practiceSubpage, Badge: practiceSteps().Badge, Panels: []dashboard.Panel{
		{Title: "Start Here", Items: []dashboard.Addon{practiceGuideOpt}},                                                        // [1]
		{Title: "The Steps", Subtitle: "in this order", Badge: practiceSteps().Badge, Items: []dashboard.Addon{practiceSteps()}}, // [2] to [5]
	}}
}

// practiceSteps are the steps, in order: written once, and used for the rows, the window
// and the badges. The steps are features of their own, practice_<name>_opt.go, because the
// list places them, not the window around it.
func practiceSteps() dashboard.Steps {
	return dashboard.Steps{ID: "practice.guide", Title: "Set Up a Practice Server", Next: practiceNext, Items: []dashboard.Addon{
		practiceNameOpt, practiceToolsOpt, practiceServerOpt, practiceReportOpt,
	}}
}
