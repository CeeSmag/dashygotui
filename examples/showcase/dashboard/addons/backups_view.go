package addons

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/modal"
)

// Backups: a view that is a table (Table). The library does the moving, the finding with "/" and
// the pop-up of a backup; what is here is what a backup is, and that it can be deleted. A new
// one comes in on top every quarter of a minute, and the cursor stays on its own.

var backupsView = dashboard.View{
	ID: "backups", Title: "Backups",
	Badge: func(c *dashboard.Ctx) string { return c.Count(len(c.State().Backups), "kept") },
	Table: dashboard.Table[dashboard.Backup]{
		Rows: func(s dashboard.State) []dashboard.Backup { return s.Backups },
		Key:  func(b dashboard.Backup) string { return strconv.Itoa(b.ID) },
		Columns: []dashygotui.Column[dashboard.Backup]{
			{Title: "Made", Text: func(b dashboard.Backup) string { return b.Made.Format("2006-01-02 15:04:05") }},
			{Title: "Result", Status: dashboard.Backup.Result},
			{Title: "Size", Right: true, Text: func(b dashboard.Backup) string { return fmt.Sprintf("%.1f GB", b.GB) }},
			{Title: "Reason", Text: func(b dashboard.Backup) string { return b.Reason }},
		},
		Empty: "No backups yet.",
		Keys: func(_ *dashboard.Ctx, b dashboard.Backup) []dashboard.Shortcut {
			return []dashboard.Shortcut{{Key: "x", Label: "Delete", Tone: dashygotui.ToneDanger,
				Ask: func(*dashboard.Ctx) dashboard.Modal {
					return &modal.Confirm[dashboard.State]{Title: "Delete this backup?", Lines: []string{"It is gone for good."}, Accept: "Delete"}
				},
				Run: func(c *dashboard.Ctx) tea.Cmd {
					s := c.State()
					return c.RunTask("backups.delete", "Deleting...", func(context.Context) (string, error) { return s.DeleteBackup(b.ID) })
				}}}
		},
	},
}
