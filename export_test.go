package dashygotui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// RunWith is [Dashboard.Run] with options for Bubble Tea, so that a test can run a
// dashboard without a terminal.
func (d *Dashboard[S]) RunWith(ctx context.Context, opts ...tea.ProgramOption) (ExitInfo, error) {
	return d.runWith(ctx, opts...)
}
