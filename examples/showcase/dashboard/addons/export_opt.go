package addons

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/modal"
)

// Export Report: a task that says what comes next: the report, in a scrollable
// modal.Notice. The task leaves it in a variable of the Run that started it; its
// message is for the footer.

var exportOption = dashboard.Option{
	Label: "Export Report",
	Run: func(c *dashboard.Ctx) tea.Cmd {
		s := c.State() // a copy for the task to read
		var report []string
		return c.RunTask("export", "Building the report...", func(ctx context.Context) (string, error) {
			select {
			case <-time.After(700 * time.Millisecond):
			case <-ctx.Done():
				return "", ctx.Err()
			}
			report = exportReport(s)
			return "Report exported.", nil
		}, func(c *dashboard.Ctx, res dashygotui.TaskResult) tea.Cmd {
			if res.Err == nil { // the footer shows a failure by itself
				c.OpenModal(&modal.Notice[dashboard.State]{Title: "Report", Badge: c.Badge("exported"), Lines: report})
			}
			return nil
		})
	},
}

func exportReport(s dashboard.State) []string {
	lines := []string{
		"Report generated at " + time.Now().Format("15:04:05"),
		"",
		fmt.Sprintf("CPU       %5.1f%%", s.CPU),
		fmt.Sprintf("Memory    %5.1f%%", s.Mem),
		fmt.Sprintf("Disk      %5.1f%%", s.Disk),
		fmt.Sprintf("Requests  %d served", s.Requests),
		fmt.Sprintf("Uptime    %s", s.Uptime.Truncate(time.Second)),
		"",
		"Top processes:",
	}
	for _, p := range s.Processes[:min(len(s.Processes), 5)] {
		lines = append(lines, fmt.Sprintf("  %-14s %5.1f%% %5d MB", p.Name, p.CPU, p.MemMB))
	}
	return lines
}
