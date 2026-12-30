// Package examples embeds the starter application, which `dashygotui new app`
// copies into a new project.
package examples

import "embed"

// Starter holds the files under starter/.
//
//go:embed starter
var Starter embed.FS
