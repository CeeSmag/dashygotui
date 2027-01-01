# Examples

Four applications, all built on the same library and tested end to end.

| | What it is | Run it |
| --- | --- | --- |
| [`showcase`](showcase/) | **Uses every feature.** Six pages, 48 options, 11 widgets, 9 views (two of them subpages), 3 shortcuts, standard and custom pop-ups, hooks, themes, TTY mode, all from 57 feature files and a map split by page. | `make run` |
| [`buildwatch`](buildwatch/) | **A second, unrelated app** (a CI build monitor) written entirely in the short forms: about 100 lines of addon code. Compare it with the showcase. | `go run ./examples/buildwatch` |
| [`starter`](starter/) | **Start here.** One page with live numbers, two actions, a saved setting and a window: ten short files. `dashygotui new app` writes a copy of it for a new application, so it is written to be read. | `go run ./examples/starter` |
| [`demo`](demo/) | A small dashboard: three pages and a handful of addons. Also the library's integration test. | `make run-demo` |

## Building

```sh
make example     # build the showcase into bin/showcase
make examples    # build the showcase and the demo into bin/
make run         # run the showcase without building a binary
make run-tty     # run it in TTY mode (the Linux console symbol set)
make dist        # cross-compile for Linux, macOS and Windows into bin/dist/
make clean       # delete the binaries those built
make help        # list every target
```

The binary takes a few flags:

```sh
./bin/showcase -h
./bin/showcase -glyphs tty                       # force the console symbol set
./bin/showcase -palette solarized                # a palette that recolours the terminal
./bin/showcase -palette solarized -background paint   # ...and paint every cell, for terminals that ignore it
./bin/showcase -background transparent           # leave the background to the terminal (transparent, blurred...)
./bin/showcase -ephemeral                        # remember nothing between runs
./bin/showcase -view diagnostics,stdaddons.logs   # start inside Diagnostics, then Live Logs
```

Settings are kept in `~/.config/dashygotui-showcase/dashboard.json`. **Reset All
Settings** deletes that file on exit.

## Where each feature is shown

Everything below is in [`showcase/dashboard/`](showcase/dashboard/). The number in
brackets is the option number: type it anywhere to jump there.

| Feature | Where |
| --- | --- |
| **The map**: every page, panel and row placed by the map, split by page; each feature in a file of its own that says only what it does | `addons/addons.go` and `addons/*_map.go`; `addons/*_<kind>.go` |
| Every layout: grid, rows, auto, columns, two-over-one, one-over-two | the `*_map.go` files |
| Tab badges; short and tiny tab titles (resize the terminal) | `Monitor` tab, every page title |
| Panel `Noun`, panel `Badge`, widget `Badge`, `MinHeight`, `Subtitle`; `Panel.Number` | `Actions` page, `system_widget.go` |
| Custom header; rebound key (Backspace goes back); `OnForceQuit` (ctrl+c asks) | `dashboard.go` |
| Custom palette that sets the terminal background | `Solarized` in `dashboard.go` |
| **Options**: badge, `Hotkey`, `OnOff`/`Badge`/`Count` helpers | `*_opt.go` |
| **How a row stands**: `Option.Status` | `[50]` diagnostics (`diagnostics_subpage.go`) |
| **One row names or runs another**: `Option.ID`, `Context.RowRef`, `Context.RunRow` | `[73]` names `[52]` in its message; `[16]` runs `[2]` after a save |
| **Tasks**: `RunTask`, pending message, a `Hook`'s `Result` | `[1]` backup, `[3]` export (opens a report) |
| **A job** (`stdaddons.Job`): work that takes a while, in a pop-up that opens by itself, with its output, a cancel and a try again | `[1]` self-test in `[50]` diagnostics; one that fails at a step: `[3]` tools in `[56]` practice |
| **A job in steps** (`logs.Output.Step`) that cannot be canceled (`MustFinish`) and ends the dashboard when it is done (`OnSuccess`); press `q` or ctrl+c while it runs | `[5]` update |
| **Hooks**: `Widget.Tick` (per-dashboard state with `Local`), a `Hook` with `Msg` (own message type) or `Result` | `*_widget.go`, `[70]` alert |
| `Context.Exec` (hand the terminal to a program) | `[72]` |
| `Context.Err` / `Ready` (stale data, last good state kept) | `[71]` simulate an outage |
| **A setting in one declaration**, remembered in the `Store` (`Key`): `stdaddons.Toggle`, `Number`, `Pick`, `Text` | `[11]`, `[16]`, `[17]`, `[18]` |
| **A setting the application keeps** (`Get`, `Save`), with a `Status`, an `Ask` and a `Secret` | `[12]` token, `[71]` outage |
| `Context.GotoPage` | `[60]`-`[62]` |
| **Pop-ups**: `Notice` (static, live, scrolling), `Confirm`, `Typed`, `Edit` (validate, save, submit, secret, empty, limit), `Choice`, `Slider` | `[30]`-`[38]`, `[10]`-`[15]` |
| **A live pop-up** with keys of its own (`Notice.Keys`) | `[40]` dice |
| **An address to open**: click, copy, QR code (`Notice.Link`) | Ctrl+O, Open Web UI |
| **Pop-ups over pop-ups** (`PushModal`): Esc goes back a step | `[42]` three steps |
| **A question first** (`Ask`), over whatever is open | ctrl+q: `stop_shortcut.go` |
| **A custom pop-up**: `Modal`, `ResultModal` | `[41]` ping |
| **Subpage**: a plain option opens it (`diagnostics_subpage.go`), the map fills it (`diagnostics_map.go`) with elements named after it (`diagnostics_<name>_sub<kind>.go`); its own numbering and hotkeys, a `Session` and a header badge; a row opening a view by ID | `[50]` diagnostics |
| **A guided setup** (`steps.List`): things to be done in order, their rows and a window that leads through them; a step that asks, one that fails the first time, one whose status comes later, an optional one | `[56]` practice setup: `practice_map.go`, or `-view practice.guide` |
| **Views**: custom body and keys | `[51]` processes |
| **A table** (`Table`): columns that fit, `/` finds, Enter opens a thing and what can be done with it, the cursor stays on it while others come in | `[57]` backups; as a panel: `buildwatch` |
| **Scrolling view** (`Scroll`) with a scroll bar; `OnEnter` / `OnLeave` hooks | `[53]` release notes (`n`) |
| **Tail view** (`Tail`): starts at the newest row, holds its place while rows arrive, End goes live | `[54]` event stream (`e`) |
| **Live graphs that keep their own history**: `chart.Stream`, `chart.DualStream` | `chart_streams_widget.go` (Charts page) |
| **Compact page** (`Page.Fallback`): shrink the window on the Monitor page (`FallbackBelow`) and the Charts page (`FallbackWhen`, any rule) | `monitor_page.go`, `charts_page.go` |
| **Hotkeys, given by the map**: `Hotkey{Key, Display, Tone, Hint, Item}`; coloured, worded hints also on `Shortcut.Display` / `Tone` | the `*_map.go` files: `[4]` open web UI (`Ctrl+O`), `t` in diagnostics; `*_shortcut.go` |
| **View in a panel** (`View.Panel`) with the scroll position in its border | `[54]` event stream |
| **`Config.StartView`**: open at a view stack (`-view diagnostics,stdaddons.logs`) | `main.go` |
| **`Edit.OnSaved`**: chain a follow-up after a save | `[10]` storage limit (reloads the service) |
| **`Choice`**: `Badge`, `Intro`, `Rows`, `FooterSelect`, `FooterCancel` | `[13]` region |
| **`Dashboard.Notify`**: events pushed from a goroutine outside the UI (see "Pushed" in Diagnostics) | `dashboard.go` (`feed`) |
| **Shortcuts** that work everywhere (`ScopeEverywhere`): ctrl+q, ctrl+r, ctrl+l | `*_shortcut.go` |
| **The way around**: `?` says where you are and what the row is for (`Page.Help`, `Option.Help`), `/` goes anywhere, `!` shows past messages | the `*_map.go` files; the rest is the library's |
| **Logs**: standard `log` and `slog` captured, newest first, scroll, filter, escape-safe | `[52]` logs (`g`), `[73]` writes entries |
| **Log categories**: tabs along the top, switched with `c` (`C` goes back); one logger per category, reached through `State.Logger` | `[52]`, `[73]`; `NetLog`, `DiskLog`... in `dashboard.go` |
| **Charts**: `Meter`, `Sparkline`, `HeatStrip`, `BarGraph`, `LineTrace`, `DualWave`, `Braille`, `WaveScaler`, `Series`, `Resample` | Monitor and Charts pages |
| **Panels of numbers**: `Widget.Fields` with meters, more values and notes, alone or above a `Render`; `panel.Fields` in a compact page; dividers; `text.Rate` | `system_widget.go`, `network_widget.go`, `glyphs_widget.go`, `monitor_page.go` |
| **Theme and display**: palettes, spacing sliders, refresh rate, TTY symbols, live preview | `[20]`-`[23]`; the `Theme` page shows the active glyphs and palette |
| **Background**: terminal / paint / off modes, and a one-key transparent switch (`t`) | `[24]`, `[25]`; or `-background` |
| Glyph modes (`auto`, `unicode`, `tty`) | `[23]`; or `-glyphs` |
| `Store`: JSON file or in memory (`-ephemeral`), restored on the next run | every setting under `Settings` |
| `ExitInfo`: reasons `stop`, `reset` and `updated` handled after the terminal is restored | `main.go` |

## Adding to the showcase

Add one file to [`showcase/dashboard/addons/`](showcase/dashboard/addons/) and run
`make run`. Nothing else is edited. See [`docs/ADDONS.md`](../docs/ADDONS.md).
