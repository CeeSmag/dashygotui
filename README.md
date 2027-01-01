# dashygotui

A Go library for building terminal dashboards on
[Bubble Tea v2](https://charm.land/), with as little application code as
possible.

An application's dashboard is **a directory of features and one map**. Each
feature is a single file that says only what it does: an option, a widget, a view,
a subpage, a shortcut, a pop-up. The map, one hand-written file, says where
everything goes: the pages, the panels on each page, the rows in each panel. Add a
feature's file and its line in the map; no other file is edited.

![status: pre-release](https://img.shields.io/badge/status-pre--release-orange)

## Start

You need Go 1.27. In an empty folder, or in the module you want a dashboard in:

```sh
go run github.com/CeeSmag/dashygotui/cmd/dashygotui@latest new app
go run .
```

That is a running dashboard: live numbers, two actions, a saved setting and a window.
Quit it with `q`. It is about 250 lines in ten files, and they are the ones to learn
from:

| File | What to change there |
| --- | --- |
| `dashboard/dashboard.go` | `State`, what your dashboard knows, and `poll`, which reads it |
| `dashboard/addons/<name>_<kind>.go` | one feature each: what it does |
| `dashboard/addons/addons.go` | the map: which page and panel each feature is in |
| `main.go` | where the settings are kept |

(In a folder that has Go code already there is no `main.go`; the command prints how to
open the dashboard from yours.)

To start from a copy of the library on your disk, without a network or before a release, run
`go mod init myapp`, `go mod edit -replace=github.com/CeeSmag/dashygotui=../dashygotui` and
`go get -tool github.com/CeeSmag/dashygotui/cmd/dashygotui`, and then `go tool dashygotui new app`.

Add a feature. The command writes its file and prints the line to add to the map:

| Command | What it adds |
| --- | --- |
| `go tool dashygotui new opt restart` | a row that does something |
| `go tool dashygotui new job backup` | a row for work that takes a while, such as a backup or an install |
| `go tool dashygotui new setting notify` | a row that is a saved setting |
| `go tool dashygotui new widget network` | a panel that shows something |
| `go tool dashygotui new view history` | a full screen, opened from a row |
| `go tool dashygotui new table users` | a list of things in columns, opened from a row |
| `go tool dashygotui new subpage tools` | a window with panels of its own |
| `go tool dashygotui new steps setup` | things to be done in order, and a window that leads through them |

To move a feature, move its line in the map. To delete one, delete its file and its
line. Before you commit:

```sh
go tool dashygotui check && go test ./...
```

The [cookbook](docs/COOKBOOK.md) says which of these you want for what, and has the shortest
form of everything else. `go tool dashygotui init` writes the instruction files for people and
AI agents.

## What it looks like

A feature is a value in a file of its own. This is one of the starter's two actions:

```go
// dashboard/addons/free_memory_opt.go
var freeMemoryOpt = dashboard.Option{
	Label: "Free Memory",
	Help:  "Gives memory that is not needed any more back to the computer. Nothing is lost.",
	Run: func(c *dashboard.Ctx) tea.Cmd {
		return c.RunTask("free_memory", "Freeing memory...", func(context.Context) (string, error) {
			debug.FreeOSMemory()
			return "Memory freed.", nil
		})
	},
}
```

And this is its map, the only file that places anything:

```go
// dashboard/addons/addons.go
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
```

Most features are shorter: an action with nothing to return is `Do: ...`, an option
that opens a view is `Opens: "logs"`, one that shows a pop-up is `Modal: ...`, and a
saved setting is one `stdaddons.Toggle`, `Number`, `Pick` or `Text`. Work that takes a
while is a `Job`: a row with progress, live output and a way to stop it. An option that
opens a **window** is a **subpage**, a plain option in `details_subpage.go`; everything
inside the window is named after it (`details_runtime_subwidget.go`). The map gives
every row its number and, with `Hotkey`, its key. A big dashboard splits the map by
page into `<name>_map.go` files. Ready-made addons such as the theme picker go in the
map directly, with no file.

## What you get

- **Pages, panels and widgets** laid out automatically: 1 to N panels, stacked on
  narrow terminals, and scrolled with PgUp and PgDn when they need more room than there is.
- **Numbered options**, numbered by their place in the map: type a number
  anywhere to jump to that option, even on another page.
- **Tables**: a list of things in columns that fit any width. The user finds in it, opens a
  thing for all of it and for what can be done with it, and never loses their place while the
  list changes.
- **Windows**: a plain option opens a page of panels of its own, which the map
  fills.
- **Modals**: edit, confirm, type-the-word, notice, choice list, slider
  ([`modal`](modal/)). They open over each other, and Esc goes back one. Any row can
  put a question first (`Ask`).
- **Full-screen views** (with engine-managed scrolling and enter/leave hooks),
  a compact **fallback** for pages on small terminals, background **tasks**, tick
  hooks, ready-made live graphs (`chart.Stream`, `chart.DualStream`), and
  `Dashboard.Notify()` for pushing updates in from outside the UI.
- **Work that takes a while** (`stdaddons.Job`): a pop-up opens by itself after half a second
  and shows the steps of the work, a bar, what it writes and how it ended. The user can close
  it while the work goes on, cancel the work and try again. With administrator rights, and what to do next (`then`).
- **Guided setup** ([`steps`](steps/)): things to be done in order, in a window that
  says what will happen, does it, stops at a failure with the reason and goes on from
  there. The same list serves later as a check-up.
- **Keys**: option hotkeys, global shortcuts (including `ctrl+` combinations that
  work over pop-ups), and an overridable force-quit.
- **Help** that writes itself: `?` says where the user is, what the highlighted row is for,
  what Enter does with it, and every key that works there. A row's `Help` also stands below
  the rows, where there is room. `/` finds any row, page or window by a few letters of its
  name, and goes there. `!` shows again what the footer has said, and an error that came while
  nobody was there stays marked until somebody has seen it.
- **Leaving safely**: while something runs, `q` asks first whether to wait for its end or to
  cancel it. A `Job` can say that it cannot be canceled.
- **Links**: a web address in a pop-up can be clicked on, and a `modal.Notice` or the last
  screen of a guided setup shows it as a QR code for a phone, where there is room.
- **Logs**: capture the standard logger and `slog`, and browse them newest first,
  scrollable, with category tabs you switch with a key you choose
  ([`logs`](logs/)).
- **TTY mode**: a conservative symbol set and 16-colour palette, auto-detected
  for the Linux console and switchable at run time.
- **Themes that reach the terminal**: palettes set the terminal's own background
  and foreground, with a switch for the user to turn it off or make it
  transparent.
- **Primitives**: panel, meter, slider, six waveform styles (sparkline, bars,
  line trace, mirrored wave, heat strip, Braille) with adaptive scaling, time
  series, ANSI-aware text helpers ([`panel`](panel/), [`chart`](chart/),
  [`text`](text/)).
- **Themes and spacing** at run time, saved between runs
  ([`stdaddons`](stdaddons/), [`theme`](theme/), [`store`](store/)).
- **Short features.** An option that opens a view, a pop-up or an action is one
  declaration (`Opens`, `Modal`, `Do`); a widget that samples is one value
  (`Tick`), and one that shows numbers lists its `Fields`; a saved setting is one line
  (`stdaddons.Toggle`, `Number`, `Pick`, `Text`), also when the application keeps the
  value itself (`Get`, `Save`).
- **Deterministic tests** with a fake clock and no sleeping, and a one-call
  `dashtest.Audit` that checks every page and view at every size
  ([`dashtest`](dashtest/)).
- **Rules that stay with the application.** The `dashygotui` command prints the
  design rules for the version you use, lints your addons, scaffolds new ones and
  sets up `AGENTS.md` for people and AI agents (see below).

## Mistakes are loud and early

A feature that is not where the map says is a compile error at that line. And
`dashygotui.New` checks the whole map and reports every problem, with its place in
the map, before the UI starts:

```
invalid dashboard configuration: Control > Quick Actions > row 3: option "Trash"
needs exactly one of Run, Do, Opens and Modal, has 0
```

## Keeping an application on the rails

The point of the library is that an application's dashboard code stays tiny. The
rules that make that so travel with the module, so they reach whoever (or
whatever) works on an application:

| Command | What it does |
| --- | --- |
| `go tool dashygotui init` | writes `AGENTS.md`, `CLAUDE.md` and `GAPS.md` |
| `go tool dashygotui init -claude` | ...and a Claude Code skill and a check-after-edit hook |
| `go tool dashygotui rules` | prints the charter, the rules and the cookbook |
| `go tool dashygotui new opt storage` | writes `storage_opt.go` and prints its line for the map |
| `go tool dashygotui check` | lints the features (exit 1 on a break) |
| `go tool dashygotui check -changed` | ...and that adding a feature edits nothing but the map |

`new app` has put the command in `go.mod`, at the version of the library you use, so the
rules match its API. An application that was started without it adds it once:

```sh
go get -tool github.com/CeeSmag/dashygotui/cmd/dashygotui@$(go list -m -f '{{.Version}}' github.com/CeeSmag/dashygotui)
```

Without that tool directive, `go run github.com/CeeSmag/dashygotui/cmd/dashygotui@<version>`
does the same, and `init` pins that version in the files it writes. After an upgrade,
or after adding or removing the directive, run the same `init` again: it updates the
command where those files run it, and nothing else.

Add `check`, and a test that calls `dashtest.Audit(t, cfg)`, as `new app` writes one, to
your own `make check`. If the library cannot do something, record a gap instead of
working around it; see [docs/DESIGN.md](docs/DESIGN.md).

## Try it

```sh
make run        # the showcase: every feature of the library, on six pages
make run-demo   # a small demo, on three pages
go run ./examples/starter      # what `new app` writes
go run ./examples/buildwatch   # a second, unrelated app in the short forms
make example    # build the showcase into bin/showcase
make help       # every target, including cross-compiling with `make dist`
```

The [showcase](examples/showcase/) uses every feature; [`examples/README.md`](examples/README.md)
maps each feature to the file that shows it. [`buildwatch`](examples/buildwatch/) is a
second, unrelated application written entirely in the short forms,
[`demo`](examples/demo/) is a small one on three pages, and
[`starter`](examples/starter/) is the one that `new app` copies.
`DASHYGOTUI_TTY=1 go run ./examples/demo` shows the console symbol set.

## Docs

- [docs/DESIGN.md](docs/DESIGN.md): the design charter, the generic gate, the gap protocol
- [docs/COOKBOOK.md](docs/COOKBOOK.md): "I want X, so use Y"
- [docs/ADDONS.md](docs/ADDONS.md): writing options, widgets, views and modals
- [docs/REFERENCE.md](docs/REFERENCE.md): every field an addon fills in (generated)
- [docs/APP-RULES.md](docs/APP-RULES.md): the rules for applications, checked by `dashygotui check`
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): how it fits together
- [RULES.md](RULES.md): the mandatory architecture and coding rules for the library itself

## Requirements

Go 1.27 or newer. The library is OS-agnostic; platform-specific behaviour
belongs in the application.

## Development

```sh
make check   # format, vet, staticcheck, golangci-lint, govulncheck, race tests,
             # deletion test, template test, consumer simulation, application
             # rules on the examples, API/changelog check, tidy check
```

All contributors, human and AI, follow [RULES.md](RULES.md).

## License

MIT, see [LICENSE](LICENSE).
