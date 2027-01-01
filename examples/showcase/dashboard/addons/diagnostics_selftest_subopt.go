package addons

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/logs"
	"github.com/CeeSmag/dashygotui/stdaddons"
)

// Run Self-Test, a row of the Diagnostics subpage: a job. It takes a little longer than half a
// second, so its pop-up opens by itself, with the checks as they pass, and x cancels it.

var diagnosticsSelfTestOpt = stdaddons.Job[dashboard.State]{
	Label: "Run Self-Test",
	Work: func(ctx context.Context, _ dashboard.State) (string, error) {
		out := logs.TaskOutput(ctx)
		for i := range 12 {
			select {
			case <-time.After(50 * time.Millisecond):
			case <-ctx.Done():
				return "", ctx.Err()
			}
			fmt.Fprintf(out, "check %d passed\n", i+1)
			out.Progress(int64(i+1), 12)
		}
		log.Print("[INFO] self-test passed")
		return "Self-test passed: 12 of 12 checks.", nil
	},
}
