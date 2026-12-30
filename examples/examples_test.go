package examples_test

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/examples"
	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
	"github.com/CeeSmag/dashygotui/examples/starter/dashboard/addons"
	"github.com/CeeSmag/dashygotui/store"
)

// The starter is what people learn from, so each thing its files say it does is tried
// here. Its own test is the one an application starts with.
func TestStarterDoesWhatItsFilesSay(t *testing.T) {
	now := dashtest.Epoch()
	cfg := dashboard.Config(store.NewMemory(), addons.Map())
	cfg.Poll = func(context.Context) (dashboard.State, error) {
		now = now.Add(time.Second)
		return dashboard.State{Time: now, Memory: 5 << 20, Goroutines: 7}, nil
	}
	d := dashtest.New(t, cfg, 120, 40)
	d.RequireContains("Starter", "12:00:01", "5120 KB")
	d.Advance(time.Second)
	d.RequireContains("12:00:02") // the numbers are live

	d.Type("1")
	d.Press("enter")
	d.RequireContains("Hello, you.")

	d.Type("2")
	d.Press("enter")
	d.RequireContains("Memory freed.")

	d.RequireContains("[not set]")
	d.Type("3")
	d.Press("enter")
	d.Type("Ada")
	d.Press("enter")
	d.RequireContains("[Ada]")
	d.Type("1")
	d.Press("enter")
	d.RequireContains("Hello, Ada.") // one feature reads what another saved

	d.Type("4")
	d.Press("enter")
	d.RequireContains("Details", "Runtime", "System")
	d.RequireAbsent("Say Hello")
	d.Press("esc")
	d.RequireContains("Say Hello")
	d.Press("q")
	if !d.Quit() {
		t.Error("q did not quit")
	}
}

// The code the README shows is the starter's, so that it compiles as printed.
func TestREADMEShowsTheStarter(t *testing.T) {
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	samples := regexp.MustCompile("(?s)```go\n// (\\S+)\n(.*?)```").FindAllStringSubmatch(string(readme), -1)
	if len(samples) == 0 {
		t.Fatal("no Go sample in the README names its file")
	}
	for _, m := range samples {
		if src, err := examples.Starter.ReadFile("starter/" + m[1]); err != nil {
			t.Error(err)
		} else if !strings.Contains(string(src), m[2]) {
			t.Errorf("%s does not contain what the README shows of it:\n%s", m[1], m[2])
		}
	}
}
