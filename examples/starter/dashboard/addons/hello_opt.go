package addons

import "github.com/CeeSmag/dashygotui/examples/starter/dashboard"

// An action that is done at once: Do. It reads the setting saved as "name".
var helloOpt = dashboard.Option{
	Label: "Say Hello",
	Do: func(c *dashboard.Ctx) {
		name := "you"
		if _, err := c.Store().Get("name", &name); err != nil {
			c.FlashError(err.Error())
			return
		}
		c.Flash("Hello, " + name + ".")
	},
}
