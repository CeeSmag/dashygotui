package dashboard_test

import (
	"context"
	"testing"

	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/store"

	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
	"github.com/CeeSmag/dashygotui/examples/starter/dashboard/addons"
)

// TestAudit draws every page, view and window at every terminal size, with settings
// in memory and a made-up State: a test reads and changes nothing real.
func TestAudit(t *testing.T) {
	cfg := dashboard.Config(store.NewMemory(), addons.Map())
	cfg.Poll = func(context.Context) (dashboard.State, error) { return dashboard.State{}, nil }
	dashtest.Audit(t, cfg)
}
