package addons

import (
	"context"
	"log"
	"time"

	"github.com/CeeSmag/dashygotui/examples/demo/dashboard"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// Run Self-Test: a row of the Diagnostics subpage, and a job: work that takes a while.

var diagnosticsSelftestSubopt = stdaddons.Job[dashboard.State]{
	Label: "Run Self-Test",
	Work: func(ctx context.Context, _ dashboard.State) (string, error) {
		select {
		case <-time.After(600 * time.Millisecond):
		case <-ctx.Done():
			return "", ctx.Err()
		}
		log.Print("[INFO] self-test passed")
		return "Self-test passed: 12 of 12 checks.", nil
	},
}
