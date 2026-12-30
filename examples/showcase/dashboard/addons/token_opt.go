package addons

import (
	"context"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// API Token: a setting that the application keeps, and that nobody gets to see. Secret
// masks it, Status says how it stands in place of the value, Ask puts a question before
// one that is there is replaced, and Save is where the application checks and stores it.

var tokenSetting = stdaddons.Text[dashboard.State]{
	Label: "API Token", Secret: true, Limit: 64,
	Help: "Paste the token. It is hidden as you type and is never stored by this demo.",
	Status: func(s dashboard.State) dashygotui.Status {
		if s.HasToken {
			return dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Set"}
		}
		return dashygotui.Status{Tone: dashygotui.ToneMuted, Text: "Not set"}
	},
	Ask: func(c *dashboard.Ctx, _ string) dashboard.Modal {
		if !c.State().HasToken {
			return nil
		}
		return &modal.Confirm[dashboard.State]{Title: "Replace the token?", Lines: []string{"The one that is set now is gone for good."}, Accept: "Replace"}
	},
	Save: func(_ context.Context, s dashboard.State, token string) (string, error) { return s.SetToken(token) },
}
