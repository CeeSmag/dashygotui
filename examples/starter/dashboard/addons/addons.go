// Package addons holds the features, one per file, and this map, which places them.
package addons

import "github.com/CeeSmag/dashygotui/examples/starter/dashboard"

// Map is what the dashboard shows, and where. Rows are numbered by their place.
func Map() dashboard.Map {
	return dashboard.Map{
		Pages: []dashboard.Page{
			{Title: "Overview", Help: "How this program is doing, and a few things to try.", Panels: []dashboard.Panel{
				{Widget: processWidget},
				{Title: "Actions", Items: []dashboard.Addon{
					helloOpt,
					freeMemoryOpt,
					nameSetting,
					dashboard.Page{Row: detailsSubpage, Panels: []dashboard.Panel{
						{Widget: detailsRuntimeSubwidget},
					}},
				}},
			}},
		},
	}
}
