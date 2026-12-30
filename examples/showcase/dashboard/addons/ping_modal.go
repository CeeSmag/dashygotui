package addons

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/panel"
)

// Ping Host: a custom pop-up, which implements dashygotui.Modal itself. All of its
// state lives in the modal value, never in a package variable. It is also a
// dashygotui.ResultModal: it starts a background task with RunTask and receives
// that task's result in OnResult, while it stays open, instead of the footer
// showing it.

type pingModal struct {
	host    string
	tag     string // identifies this pop-up's task among all tasks
	running bool
	result  string
}

// HandleKey pings on Enter and closes on Esc: PopModal goes back to the pop-up this
// one was opened over, if there is one.
func (m *pingModal) HandleKey(c *dashboard.Ctx, msg tea.KeyPressMsg) tea.Cmd {
	switch strings.ToLower(msg.String()) {
	case "enter":
		if m.running {
			return nil
		}
		m.running, m.result = true, ""
		return c.RunTask(m.tag, "", func(ctx context.Context) (string, error) {
			select {
			case <-time.After(600 * time.Millisecond):
			case <-ctx.Done():
				return "", ctx.Err()
			}
			return fmt.Sprintf("reply in %d ms", 8+rand.IntN(40)), nil
		})
	case "esc", "q":
		c.PopModal()
	}
	return nil
}

// OnResult takes the result of this pop-up's task and nobody else's.
func (m *pingModal) OnResult(_ *dashboard.Ctx, res dashygotui.TaskResult) (bool, tea.Cmd) {
	if res.Tag != m.tag {
		return false, nil
	}
	m.running = false
	m.result = res.Text
	if res.Err != nil {
		m.result = "failed: " + res.Err.Error()
	}
	return true, nil
}

// Render draws the box only; the dashboard centres and clips it.
func (m *pingModal) Render(c *dashboard.Ctx, size dashygotui.Size) []string {
	th := c.Theme()
	status := th.Muted.Render("press Enter to ping")
	switch {
	case m.running:
		status = th.Amber.Render("pinging" + strings.Repeat(".", 1+c.Ticks()%3))
	case m.result != "":
		status = th.Green.Render(th.G.Check + " " + m.result)
	}
	body := []string{panel.Row(th, "Host", m.host), panel.Row(th, "Status", status), "",
		th.Muted.Render("Enter") + " ping    " + th.Muted.Render("Esc") + " close"}
	return panel.Panel(th, "Ping", "", "", min(50, max(size.Cols, 1)), len(body)+2, body)
}

var pingOption = dashboard.Option{
	Label: "Ping Host",
	Modal: func(c *dashboard.Ctx) dashboard.Modal {
		m := &pingModal{host: "example.local"}
		m.tag = fmt.Sprintf("ping.%p", m)
		return m
	},
}
