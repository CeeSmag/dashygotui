// Command starter is a terminal dashboard: this file opens its settings and runs it.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/CeeSmag/dashygotui/store"

	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
	"github.com/CeeSmag/dashygotui/examples/starter/dashboard/addons"
)

// app names the folder of the settings file, in the user's config directory.
const app = "dashygotui-starter"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, app+":", err)
		os.Exit(1)
	}
}

func run() error {
	settings, err := store.Open(app)
	if err != nil {
		return err
	}
	info, err := dashboard.Run(context.Background(), settings, addons.Map())
	if err != nil {
		return err
	}
	if info.Message != "" { // what a feature said last, with c.Quit
		fmt.Println(info.Message)
	}
	return nil
}
