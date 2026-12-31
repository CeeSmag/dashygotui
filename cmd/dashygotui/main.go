// Command dashygotui is the companion tool of the dashygotui library. It prints
// the library's design rules, checks an application's addons against them,
// writes new addons from templates, and sets an application up so that people
// and AI agents working on it find the rules.
//
// Run it with the version of the library the application uses, so the rules
// match the API it compiles against:
//
//	go tool dashygotui rules
//
// which needs a tool directive in the application's go.mod, added with
//
//	go get -tool github.com/CeeSmag/dashygotui/cmd/dashygotui@<version>
//
// or, without one, go run github.com/CeeSmag/dashygotui/cmd/dashygotui@<version> rules.
//
// Usage:
//
//	dashygotui rules [topic]            print the design rules (design, app-rules, cookbook, addons, reference, architecture)
//	dashygotui check [-changed] [dir]   lint the addons under dir (default .); exits 1 on findings; -changed also applies the one-file rule to the git change set
//	dashygotui new app [name]           write a small dashboard in this folder: it runs, passes check and has an audit test
//	dashygotui new <kind> <name>        write addons/<name>_<kind>.go from a template and say where it goes in the map
//	                                    (opt, widget, view, page, modal, shortcut, hook, subpage, subopt, subwidget, subview, submodal, job, setting, table, map, steps);
//	                                    a job and a setting are rows, in a <name>_opt.go; a table is a view, in a <name>_view.go; steps, things to be done in order, are a piece of the map, in a <name>_map.go;
//	                                    what is inside a window begins with the window's name, <window>_<name>, and its file is a _subopt.go or _subview.go
//	dashygotui init [-claude]           write AGENTS.md, CLAUDE.md and GAPS.md for the application; -claude adds a Claude Code skill and a check-after-edit hook;
//	                                    run again after an upgrade, it updates the command in the files that exist and nothing else
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// Exit codes.
const (
	exitOK       = 0
	exitFindings = 1
	exitUsage    = 2
)

// usage is the help text.
func usage() string {
	return `usage: dashygotui <command> [arguments]

commands:
  rules [topic]          print the design rules; topics: design, app-rules, cookbook, addons, reference, architecture
  check [-changed] [dir] lint the addons under dir (default "."); exit 1 when a rule is broken;
                         -changed also checks the git change set (adding an addon edits no other file)
  new app [name]         write a small dashboard in this folder: it runs, passes check and has an audit
                         test; nothing that exists is changed but go.mod and go.sum
  new <kind> <name>      write a new feature file from a template and say where it goes in the map;
                         kinds: ` + strings.Join(kinds(), ", ") + `
                         (a job and a setting are rows, in a <name>_opt.go; a table is a view, in a
                         <name>_view.go; steps, things to be done in order, are a piece of the map,
                         in a <name>_map.go; what is inside a window begins with the window's name,
                         as in new setting <window>_<name>, and its file is a _subopt.go or _subview.go)
  init [-claude]         write AGENTS.md, CLAUDE.md and GAPS.md; -claude adds a Claude Code skill and hook;
                         run it again after an upgrade to update the command in them

Run a command with -h for its flags.
`
}

// run executes one command and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage())
		return exitUsage
	}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "rules":
		return rulesCmd(rest, stdout, stderr)
	case "check":
		return checkCmd(rest, stdout, stderr)
	case "new":
		return newCmd(rest, stdout, stderr)
	case "init":
		return initCmd(rest, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage())
		return exitOK
	default:
		fmt.Fprintf(stderr, "dashygotui: unknown command %q\n\n%s", cmd, usage())
		return exitUsage
	}
}
