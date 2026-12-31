package addons

import (
	"github.com/CeeSmag/dashygotui/stdaddons"

	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
)

// A saved setting: the row, its pop-up and the saving come with it.
var nameSetting = stdaddons.Text[dashboard.State]{
	Key: "name", Label: "Your Name",
	Help: "What Say Hello calls you.",
}
