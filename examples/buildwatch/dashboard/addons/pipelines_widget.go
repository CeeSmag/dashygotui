package addons

import (
	"strconv"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/examples/buildwatch/dashboard"
)

// The latest build of every pipeline: a table. Enter opens one, and r there runs it again.

var pipelinesWidget = dashboard.Widget{
	Title: "Pipelines",
	Table: dashboard.Table[dashboard.Build]{
		Rows: func(s dashboard.State) []dashboard.Build { return s.Builds },
		Key:  func(b dashboard.Build) string { return b.Pipeline },
		Columns: []dashygotui.Column[dashboard.Build]{
			{Title: "Pipeline", Text: func(b dashboard.Build) string { return b.Pipeline }},
			{Title: "Status", Status: dashboard.Build.Stands},
			{Title: "Build", Right: true, Text: func(b dashboard.Build) string { return "#" + strconv.Itoa(b.Number) }},
			{Title: "Took", Right: true, Text: func(b dashboard.Build) string { return b.Took.String() }},
		},
		Keys: func(_ *dashboard.Ctx, b dashboard.Build) []dashboard.Shortcut {
			return []dashboard.Shortcut{{Key: "r", Label: "Run Again", Do: func(c *dashboard.Ctx) { c.Flash("Running " + b.Pipeline + " again") }}}
		},
	},
}
