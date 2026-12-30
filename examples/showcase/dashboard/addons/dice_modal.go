package addons

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/panel"
)

// Dice: a modal.Notice with keys of its own, named in its bottom border. Clear is
// offered only when there is something to clear. The rolls belong to the open
// pop-up, never to a package variable.

var diceOption = dashboard.Option{
	Label: "Dice Roller",
	Modal: func(*dashboard.Ctx) dashboard.Modal {
		var rolls []string
		return &modal.Notice[dashboard.State]{
			Width: 48,
			Content: func(c *dashboard.Ctx, _ int) (string, string, []string) {
				th := c.Theme()
				last, all := th.Muted.Render("press Space"), th.Muted.Render("no rolls yet")
				if n := len(rolls); n > 0 {
					last, all = th.White.Render("[ "+rolls[n-1]+" ]"), strings.Join(rolls, " ")
				}
				return "Dice", "", []string{"Roll", "", "  " + last, "", panel.Row(th, "History", all)}
			},
			Keys: func(*dashboard.Ctx) []dashboard.Shortcut {
				keys := []dashboard.Shortcut{{Key: "space", Label: "Roll", Do: func(*dashboard.Ctx) {
					rolls = append(rolls, fmt.Sprint(rand.IntN(6)+1))
					rolls = rolls[max(len(rolls)-10, 0):]
				}}}
				if len(rolls) > 0 {
					keys = append(keys, dashboard.Shortcut{Key: "r", Label: "Clear", Do: func(*dashboard.Ctx) { rolls = nil }})
				}
				return keys
			},
		}
	},
}
