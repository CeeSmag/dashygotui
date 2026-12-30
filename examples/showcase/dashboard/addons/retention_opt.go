package addons

import (
	"log"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// Log Retention: a whole-number setting. stdaddons.Number gives the badge,
// the pop-up with range validation, saving, and the confirmation; OnChange is
// where an application applies the new value. Here that is another row's work, run by
// its ID as if the user had opened it: its question comes first.

var retentionSetting = stdaddons.Number[dashboard.State]{
	Key: "logs.retention_days", Label: "Log Retention",
	Unit: "days", Min: 1, Max: 365, Default: 30,
	Help: "How long logs are kept before they are deleted.",
	OnChange: func(c *dashboard.Ctx, days int) tea.Cmd {
		log.Printf("[INFO] log retention is now %d days", days)
		return c.RunRow("restart")
	},
}
