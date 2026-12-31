package dashygotui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// FirstSentence is what a panel shows of a Help when there is no room for all of it.
func FirstSentence(s string) string { return firstSentence(s) }

// Kept is how many messages m, the model of a dashboard, keeps, and in how many bytes.
func Kept[S any](m tea.Model) (n, bytes int) {
	for _, e := range m.(*model[S]).said {
		n, bytes = n+1, bytes+len(e.text)+len(e.why)
	}
	return n, bytes
}

// RunWith is [Dashboard.Run] with options for Bubble Tea, so that a test can run a
// dashboard without a terminal.
func (d *Dashboard[S]) RunWith(ctx context.Context, opts ...tea.ProgramOption) (ExitInfo, error) {
	return d.runWith(ctx, opts...)
}
