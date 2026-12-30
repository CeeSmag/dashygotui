package addons

import (
	"fmt"
	"strings"

	"github.com/CeeSmag/dashygotui/chart"
	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/panel"
)

// Symbols: the active glyph set. Switch it with [23] Display Mode, or start
// with -glyphs tty, to see the console-safe set.

var glyphsWidget = dashboard.Widget{
	Title: "Symbols", Subtitle: "theme.Glyphs in use",
	Badge: func(c *dashboard.Ctx) string {
		if c.TTY() {
			return c.Theme().Amber.Render("TTY")
		}
		return c.Theme().Green.Render("Unicode")
	},
	Fields: func(c *dashboard.Ctx) []panel.Field {
		th := c.Theme()
		g := th.G
		pair := func(name, glyph string) string { return name + " " + th.Key.Render(glyph) }
		return []panel.Field{
			{Label: "Mode", Value: map[bool]string{true: "TTY", false: "Unicode"}[c.TTY()], Note: fmt.Sprintf("(chosen: %s)", c.GlyphMode())},
			{Label: "Marks", Value: pair("pointer", g.Pointer), More: []string{pair("bullet", g.Bullet), pair("ok", g.Check), pair("fail", g.Cross)}},
			{Label: "Arrows", Value: pair("up", g.Up), More: []string{pair("down", g.Down), pair("ellipsis", g.Ellipsis)}},
			{Label: "Corners", Value: strings.Join([]string{g.CornerTL, g.CornerTR, g.CornerBL, g.CornerBR}, " ")},
			{Label: "Meter", Value: chart.Meter(th, 60, 12)},
			{Label: "Ramp", Value: th.Cyan.Render(strings.Join(g.Ramp, ""))},
		}
	},
}
