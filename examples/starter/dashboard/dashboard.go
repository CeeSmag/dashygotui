// Package dashboard is the frame: what the dashboard knows (State), how it finds
// out (poll), and short names for the library's types. What it shows, and where, is
// the map in addons/addons.go.
package dashboard

import (
	"context"
	"runtime"
	"time"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/steps"
)

// State is what every feature reads, as c.State(). Put your own data here, and what the
// features work with, such as a client or a service: the cookbook has "An application with
// a service".
type State struct {
	Time       time.Time
	Memory     uint64 // bytes
	Goroutines int
}

// poll reads a new State. It runs once a second in the background, so it may take a
// while. When it returns an error, the last good State stays and the footer says why.
func poll(context.Context) (State, error) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return State{Time: time.Now(), Memory: m.HeapAlloc, Goroutines: runtime.NumGoroutine()}, nil
}

// Config is the dashboard: st keeps the settings, mp is what it shows.
func Config(st dashygotui.Store, mp Map) dashygotui.Config[State] {
	return dashygotui.Config[State]{Title: "Starter", Map: mp, Store: st, Poll: poll}
}

// Run shows the dashboard until the user quits.
func Run(ctx context.Context, st dashygotui.Store, mp Map) (dashygotui.ExitInfo, error) {
	d, err := dashygotui.New(Config(st, mp))
	if err != nil {
		return dashygotui.ExitInfo{}, err
	}
	return d.Run(ctx)
}

// Short names, so that the features and the map do not repeat [State].
type (
	Map      = dashygotui.Map[State]
	Page     = dashygotui.Page[State]
	Panel    = dashygotui.Panel[State]
	Addon    = dashygotui.Addon[State]
	Hotkey   = dashygotui.Hotkey[State]
	Ctx      = dashygotui.Context[State]
	Option   = dashygotui.Option[State]
	Widget   = dashygotui.Widget[State]
	View     = dashygotui.View[State]
	Modal    = dashygotui.Modal[State]
	Shortcut = dashygotui.Shortcut[State]
	Hook     = dashygotui.Hook[State]
	Job      = stdaddons.Job[State]
	Steps    = steps.List[State]

	Table[R any] = dashygotui.Table[State, R]
)
