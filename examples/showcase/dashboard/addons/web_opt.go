package addons

import (
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/modal"
)

// Open Web UI. The map gives it a key combination as its hotkey (Ctrl+O), written
// and coloured there. Link makes the address one to click on and to copy with y, and draws
// it as a code for the camera of a phone where there is room.

var webOption = dashboard.Option{
	Label: "Open Web UI",
	Modal: func(*dashboard.Ctx) dashboard.Modal {
		return &modal.Notice[dashboard.State]{
			Title: "Open Web UI",
			Lines: []string{"Open this address here, or on a phone in your home. If the service existed, it would answer:"},
			Link:  func(*dashboard.Ctx) string { return "https://showcase.local:8443" },
		}
	},
}
