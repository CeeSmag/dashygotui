# Cookbook: I want to..., so use...

The shortest correct form for each common need. If a feature file is longer than
these, look here first. Each feature is a top-level `var` in its own file,
`<name>_<kind>.go`, and the map (`addons/addons.go`, and `<name>_map.go` files for
a page or window that needs its own) places it.

The names in the samples:

| Name | What it is |
| --- | --- |
| `dashygotui` | `github.com/CeeSmag/dashygotui` |
| `stdaddons`, `steps`, `modal`, `panel`, `chart`, `logs`, `store`, `dashtest` | packages of the library: `github.com/CeeSmag/dashygotui/stdaddons`, and so on |
| `tea` | `tea "charm.land/bubbletea/v2"` |
| `dashboard` | your own package, with your `State` and the short names for the library's types: `Map`, `Page`, `Panel`, `Ctx`, `Option`, `Job`, `Steps`... A sample with a bare `State` means `dashboard.State` |

## Which one do I want?

| A row that | is |
| --- | --- |
| does something at once | an `Option` with a [`Do`](#run-an-action-that-returns-nothing) |
| works for a second or two, with nothing to see: restart, reload, send | an `Option` with a [`RunTask`](#run-something-in-the-background) |
| works longer, writes something, or is worth stopping: back up, scan | a [`Job`](#do-something-that-takes-a-while-in-view) |
| does what is done once and stays done: install, set up, open a port | a `Job` with a `Status` |
| keeps a value for the dashboard: on or off, a number, one of a few, a text | a [setting](#save-a-setting) with a `Key` |
| keeps a value that your application needs, checks, or must keep secret | a setting with a [`Get` and a `Save`](#a-setting-saved-by-the-application) |
| asks for something that is used once and is no setting: the name of a new user | an `Option` whose `Modal` is a [`modal.Edit`](#ask-for-a-text-and-use-it) |
| opens a full screen, or a window with panels of its own | a [`View`](#open-a-view-from-a-row), a [subpage](#an-option-that-opens-a-window-a-subpage) |
| leads the user through several of these | a [list of steps](#lead-the-user-through-a-setup) |

A step of such a list is one of these rows too, with a `Status`: a setting for what the user
decides, a job for what the computer does (it can do without the `Status`), and an option for the
rest, such as something to confirm.

## Start a dashboard

In an empty folder, or in the module you want a dashboard in:

```sh
go run github.com/CeeSmag/dashygotui/cmd/dashygotui@latest new app
go run .
```

It writes a small dashboard that runs, passes `check` and has an audit test. It never
overwrites: a folder that has a dashboard, or code where it would write, is refused.
`-dir internal/ui/addons` puts it elsewhere.

## Add a feature

| Command | What it adds |
| --- | --- |
| `go tool dashygotui new opt restart` | a row that does something |
| `go tool dashygotui new job backup` | a row for work that takes a while |
| `go tool dashygotui new setting notify` | a row that is a saved setting |
| `go tool dashygotui new widget network` | a panel that shows something |
| `go tool dashygotui new view history` | a full screen, opened from a row |
| `go tool dashygotui new subpage tools` | a window with panels of its own |
| `go tool dashygotui new steps setup` | things to be done in order, and a window that leads through them |

Each writes one file and prints its line for the map. A job and a setting are rows, so their
file is `<name>_opt.go`. A list of steps is a piece of the map: a function in a
`<name>_map.go`, never a variable.

## Place a feature

In the map, `addons/addons.go`:

```go
{Title: "Tools", Items: []dashboard.Addon{backupOpt, logsView, diagPage}}, // rows [1] [2] [3]
{Widget: networkWidget},                                                  // a panel
```

Shortcuts go in `Map.Shortcuts`, hooks in `Map.Hooks`, and a view with no row of
its own in `Map.Views`. Rows are numbered by position; `Number: 10` on a panel
starts its count at 10.

## Open a view from a row

Place the view itself as the row: `Items: []dashboard.Addon{logsView}`. Its
`Row` says how the row reads (`Label`, `Status`, `Badge`, `Note`). To open the same
view from a second place, an option with `Opens`:

```go
var logsAgainOpt = dashboard.Option{Label: "Logs", Opens: "logs"}
```

Not `Run: func(c) tea.Cmd { return OpenView(...) }`. `Opens` is checked at startup.

## An option that opens a window: a subpage

The subpage is a plain option with no action and no hotkey, and what the window
does while open:

```go
// diag_subpage.go
var diagSubpage = dashboard.Option{Label: "Diagnostics"}

func diagSession(c *dashboard.Ctx) func() { return c.State().WantDiag() }
```

Everything inside it is named after it: `diag_logs_subview.go`,
`diag_checkhealth_subopt.go`, `diag_health_subwidget.go`. The map opens it, gives it
its hotkey, and fills it (in `addons.go`, or `diag_map.go`):

```go
// diag_map.go
func diagPage() dashboard.Page {
	return dashboard.Page{Row: diagSubpage, Session: diagSession, Panels: []dashboard.Panel{
		{Widget: diagHealthSubwidget},
		{Title: "Tools", Items: []dashboard.Addon{diagCheckhealthSubopt, diagLogsSubview}}, // [1] [2]
	}}
}
```

Place it as a row, with its hotkey: `dashboard.Hotkey{Key: "d", Hint: "Diagnostics",
Item: diagPage()}`. The window's title is the option's label; it numbers its own
rows from 1, its rows' hotkeys work only inside it, and Back returns.
`dashygotui new subpage diag` and `dashygotui new subopt diag_logs` write the files.

## Say how a row stands

```go
Status: func(s dashboard.State) dashygotui.Status {
	if s.Running {
		return dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Running"} // [✓ Running]
	}
	return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Stopped"} // [✗ Stopped]
},
```

`ToneWarn` is done but something is off, `ToneMuted` is deliberately not used, and the zero
`Status` is not known yet and draws nothing. Not a `Badge` that colours text itself.
`c.StatusBadge(st)` draws one for a page, a panel or a widget.

## Name another row in a text, or run it

Give the row an `ID: "restart"`. Then, in any other file:

```go
c.Flash("Saved. To apply it: " + c.RowRef("restart")) // "... [8] Restart Server"
return c.RunRow("restart")                            // as if the user had opened it
```

Never a number in a text: numbers are the map's. `RunRow` asks what the row asks. A row
that opens a view or a window goes by that one's ID.

## Give a row a hotkey

In the map: `dashboard.Hotkey{Key: "s", Display: "S", Tone: dashygotui.ToneInfo,
Hint: "Storage", Item: storageOpt}`. A feature never has a hotkey, as it never has a
number.

## Split the map by page

`addons.go` lists the tabs, and each page that is longer than a screen gets a file:

```go
// addons.go
Pages: []dashboard.Page{monitorPage(), setupPage(), themePage()},
```

```go
// setup_map.go
func setupPage() dashboard.Page {
	return dashboard.Page{Title: "Setup", Panels: []dashboard.Panel{{Title: "Actions", Items: []dashboard.Addon{restartOpt, diagPage()}}}}
}
```

`dashygotui new map setup` writes one. A map file places features and holds no
variables.

## Run an action that returns nothing

`Do: func(c *dashboard.Ctx) { c.Flash("done") }`, on an option or a shortcut. Use
`Run` only when you must return a `tea.Cmd`.

## Show a pop-up from a row or a key

`Modal: func(c *dashboard.Ctx) dashboard.Modal { return &modal.Confirm[State]{...} }`

## Ask before doing something

`Ask` beside the `Run` or `Do`, on an option or a shortcut. No callback in the pop-up:

```go
Ask: func(*dashboard.Ctx) dashboard.Modal { return &modal.Confirm[State]{Title: "Delete old builds?", Accept: "Delete"} },
Run: func(c *dashboard.Ctx) tea.Cmd { return c.RunTask("purge", "Deleting...", c.State().Purge) },
```

Return `nil` when there is nothing to ask. For a word to type out, `modal.Typed` with a
`Word`. In the middle of a callback: `return c.Ask(question, func(c *dashboard.Ctx) tea.Cmd {...})`.

## Ask before a value is saved

`Ask` on the setting, the `modal.Edit` or the `modal.Choice`: "no" comes back to what was
typed.

```go
Ask: func(c *dashboard.Ctx, name string) dashboard.Modal { return &modal.Confirm[State]{Title: "Rename to " + name + "?"} },
```

## Open a pop-up from a pop-up, and come back

`c.PushModal(next)` instead of `c.OpenModal(next)`, in `OnSelect`, `Submit` or `OnAccept`.
Esc goes back a step; accepting the last one closes them all. To return to the list
after a save: `OnSaved: func(c *dashboard.Ctx, _ string) tea.Cmd { c.PopModal(); return nil }`.

## A pop-up with keys of its own

```go
&modal.Notice[State]{
	Content: func(c *dashboard.Ctx, inner int) (string, string, []string) { return "Pairing", "", c.State().PairingText() },
	Keys: func(c *dashboard.Ctx) []dashboard.Shortcut {
		return []dashboard.Shortcut{{Key: "n", Label: "New code", Run: pairingNewCode}}
	},
	OnClose: pairingStop, // optional
}
```

Leave a key out while it makes no sense. Add `Tail: true` for text that grows.

## A key that asks "Stop and exit?", also while the user is typing

```go
var stopShortcut = dashboard.Shortcut{Key: "ctrl+q", Label: "Stop", Scope: dashygotui.ScopeEverywhere,
	Ask: func(*dashboard.Ctx) dashboard.Modal { return &modal.Confirm[State]{Title: "Stop and exit?", Accept: "Stop"} },
	Run: func(c *dashboard.Ctx) tea.Cmd { return c.Quit("stop", "Stopped.") }}
```

## Save a setting

One line each, remembered in the `Store`, with a badge, a pop-up, validation and a
confirmation:

```go
var notifySetting = stdaddons.Toggle[State]{Key: "notify", Label: "Notifications", Default: true}
var limitSetting = stdaddons.Number[State]{Key: "limit", Label: "Storage Limit", Unit: "GB", Min: 1, Max: 1000, Default: 50}
var regionSetting = stdaddons.Pick[State]{Key: "region", Label: "Region", Items: []modal.Item{{Label: "eu"}, {Label: "us"}}}
var nameSetting = stdaddons.Text[State]{Key: "name", Label: "Display Name"}
```

Another feature reads it with `c.Store().Get("limit", &gb)`, which leaves `gb` as it is when
nothing is saved yet.

Each takes an `OnChange` to apply the new value (restart a service, say). To keep all
of them elsewhere than in the library's file, give `Config.Store` an adapter.

## A setting saved by the application

`Get` reads the value from the state, and `Save` checks and stores it. No `Key`:

```go
var debugSetting = stdaddons.Toggle[State]{Label: "Debug Log",
	Get:  func(s State) bool { return s.Debug },
	Save: func(ctx context.Context, s State, on bool) (string, error) { return s.SetDebug(ctx, on) }}

var jobsSetting = stdaddons.Number[State]{Label: "Parallel Jobs", Min: 1, Max: 64,
	Get:  func(s State) int { return s.Jobs },
	Save: func(ctx context.Context, s State, n int) (string, error) { return s.SetJobs(ctx, n) }}

var branchSetting = stdaddons.Pick[State]{Label: "Branch", Items: []modal.Item{{Label: "main"}, {Label: "develop"}},
	Get:  func(s State) string { return s.Branch },
	Save: func(ctx context.Context, s State, name string) (string, error) { return s.SetBranch(ctx, name) }}

var addressSetting = stdaddons.Text[State]{Label: "Address",
	Get:  func(s State) string { return s.Address },
	Save: func(ctx context.Context, s State, addr string) (string, error) { return s.SetAddress(ctx, addr) }}
```

An error from `Save` is shown beside what was typed, so it is the validation too. The
message is for the footer; with `""` it is "Parallel Jobs set to 8." To show more in the
row than the value, add a `Status`.

- **A password:** `Secret: true, Repeat: true` on a `Text`, with a `Save` that puts it where
  a password belongs. It needs no `Get`. A `Status` says whether there is one. Not with a
  `Key`: `Secret` hides it on the screen, but the `Store` writes it to the settings file as it
  was typed.
- **Automatic, or a value of the user's own:** `Items: []modal.Item{{Label: "Automatic", Value: "auto"}}`
  and `Own: modal.Item{Label: "Another...", Detail: "A number from 1 to 64"}` on a `Pick`. It is
  `Save` that checks what was typed. With a `Key` any text is taken.
- **Choices found at run time:** `Rows: func(c *dashboard.Ctx) []modal.Item { return c.State().Cameras() }`
  instead of `Items`.
- **Ask before some values:** `Ask`, as in "Ask before a value is saved". It gets the new value.

## Run something in the background

`return c.RunTask("tag", "Working...", func(ctx context.Context) (string, error) {...})`.
The message it returns is shown in the footer. Until then the row shows a spinner and
cannot be run again. Never `go func()`.

## Do something that takes a while, in view

```go
var backupOpt = stdaddons.Job[State]{Label: "Back Up Now",
	Work: func(ctx context.Context, s State) (string, error) { return s.BackUp(ctx) }}
```

The row shows `[63% 0:42]`. Opened again it shows what `BackUp` writes to
`logs.TaskOutput(ctx)`, and x stops it there. When it fails, that opens by itself with the
reason. Add a `Status` for a thing that is done or not, and `Changes` for what the user must
know and accept first.

## Run a command with its output in view

```go
var updateOpt = stdaddons.Job[State]{Label: "Update the Packages",
	Work: func(ctx context.Context, s State) (string, error) { return "Up to date.", s.Run(ctx, "./update.sh") }}
```

`State.Run` belongs in the `dashboard` package. It is the `run` of
[Stop a command](#stop-a-command-and-what-it-has-started): the command's output goes to the
pop-up, and x ends the command with all that it has started.

## Do something that needs administrator rights

`Rights` is asked for after the `Changes` and before the `Work`, once:

```go
var installOpt = stdaddons.Job[State]{Label: "Install the Runner",
	Status:  func(s State) dashygotui.Status { return s.Runner },
	Changes: func(State) []string { return []string{"Installs the package runner (94 MB)."} },
	Rights:  func(ctx context.Context, s State) error { return s.Rights(ctx) },
	Work:    func(ctx context.Context, s State) (string, error) { return s.InstallRunner(ctx) }}
```

```go
// Rights is nil when no password is needed. Otherwise it has sudo ask for it.
func (s State) Rights(ctx context.Context) error {
	if exec.CommandContext(ctx, "sudo", "-n", "true").Run() == nil {
		return nil
	}
	return &dashygotui.RunFirst{Cmd: exec.Command("sudo", "-v"), Refused: "no password given; nothing was changed"}
}
```

`InstallRunner` then starts its command with `sudo -n`, and stops it as
[below](#stop-a-command-and-what-it-has-started).

## Do one thing, then another

The next step is a function after the task's own, or after the tag of `c.Exec`. The footer
already shows an error when it is called, so all it has to do is stop there:

```go
var deployOpt = dashboard.Option{Label: "Build and Deploy", Run: func(c *dashboard.Ctx) tea.Cmd {
	s := c.State()
	return c.RunTask("build", "Building...", s.Build, func(c *dashboard.Ctx, res dashygotui.TaskResult) tea.Cmd {
		if res.Err != nil {
			return nil
		}
		return c.RunTask("deploy", "Deploying...", s.Deploy)
	})
}}
```

The row is busy until the last step has ended. No `Hook` is needed.

## Ask for a password or a login before the work

Return a `RunFirst` from the work, before it has changed anything. The command gets the
terminal, and then the work runs again from its start:

```go
func (s State) Publish(ctx context.Context) (string, error) {
	if exec.CommandContext(ctx, "registry", "whoami").Run() != nil {
		return "", &dashygotui.RunFirst{Cmd: exec.Command("registry", "login"), Refused: "not logged in; nothing was published"}
	}
	if err := exec.CommandContext(ctx, "registry", "push").Run(); err != nil {
		return "", err
	}
	return "Published.", nil
}
```

`c.RunTask("publish", "Publishing...", c.State().Publish)` starts it, and a pop-up's `Save`
can return one too. A task may ask once. Where a password is not remembered, put the work
that follows the command in `Then`, so that it is not asked for again.

## Show what a task writes, and how far it is

```go
func (s State) BackUp(ctx context.Context) (string, error) {
	out := logs.TaskOutput(ctx)
	for i, f := range s.Files {
		fmt.Fprintln(out, "copying", f)
		out.Progress(int64(i), int64(len(s.Files)))
		if err := s.copy(ctx, f); err != nil {
			return "", err
		}
	}
	return "Backup finished.", nil
}
```

The row shows `[63%]` by itself, and a `Job` shows the lines too. Another pop-up, view or
widget of your own asks for the task by its tag on every frame, while it runs and
afterwards:

```go
t := c.Task("backup")     // t.Running(), t.Began, t.Ended, t.Err
lines := t.Output.Lines() // the newest last
```

`c.StopTask("backup")` stops it. The task of a `Job` goes by `"job."` and the job's `ID`:
`c.Task("job.backup")` for one with `ID: "backup"`. In a script the same function writes to the terminal:
`s.BackUp(logs.WithOutput(ctx, os.Stdout))`.

## Stop a command, and what it has started

`exec.CommandContext` kills the command and nothing else: the programs that a script has
started go on, and `Run` waits for them, because they hold the output. Give the command a
group of its own, ask the whole group to end, and do not wait for ever. This is for Unix;
it belongs in the `dashboard` package:

```go
// run runs a command as a part of the task that ctx belongs to.
func run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = logs.TaskOutput(ctx)
	cmd.Stderr = cmd.Stdout
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // a group: the command and all it starts
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second // to clean up
	err := cmd.Run()
	if ctx.Err() != nil && cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // whatever did not listen
	}
	return err
}
```

A command under `sudo` belongs to root. A dashboard that does not may neither signal nor
kill it, and the task would be stopping until the command has ended by itself. Send the
signal as root too, and `sudo` passes it on to its command, which it cannot do with a kill:

```go
cmd.Cancel = func() error { return exec.Command("sudo", "-n", "kill", strconv.Itoa(cmd.Process.Pid)).Run() }
```

Quitting cancels every task as well, and waits for them for a second at most. So the command
gets its signal, but one that needs longer to clean up finishes that alone, and one that does
not listen lives on.

## Lead the user through a setup

Rows to be done in order, and a window that does it with the user: a `steps.List` in the map.
The `Server` is that of [An application with a service](#an-application-with-a-service).

```go
// name_opt.go: a step that asks the user, here a setting that the application keeps.
var nameSetting = stdaddons.Text[dashboard.State]{
	Label:  "Name the Server",
	Help:   "So that you can tell it from others.",
	Status: func(s dashboard.State) dashygotui.Status { return s.Has(s.Name, "Not set") },
	Get:    func(s dashboard.State) string { return s.Name },
	Save: func(ctx context.Context, s dashboard.State, name string) (string, error) {
		return "The server is called " + name + ".", s.Server.SetName(ctx, name)
	},
}
```

The label of a step says what to do. Then let `Save` return the message for the footer, as
here: without one it would be "Name the Server saved."

```go
// tools_opt.go: a step that the computer does, a job.
var toolsJob = dashboard.Job{
	Label:   "Install the Tools",
	Help:    "The server needs them to work.",
	Status:  func(s dashboard.State) dashygotui.Status { return s.Has(s.Tools, "Missing") },
	Changes: func(dashboard.State) []string { return []string{"Installs the package tools (94 MB)."} },
	Rights:  func(ctx context.Context, s dashboard.State) error { return s.Admin(ctx) },
	Work: func(ctx context.Context, s dashboard.State) (string, error) {
		return "The tools are installed.", s.Server.InstallTools(ctx)
	},
}
```

```go
// setup_opt.go: the row that opens the window.
var setupOpt = dashboard.Option{Label: "Set This Machine Up", Opens: "setup"}
```

```go
// setup_map.go: the list, which places its steps, and the page it is on.
func setupSteps() dashboard.Steps {
	return dashboard.Steps{ID: "setup", Title: "Set Up", Items: []dashboard.Addon{nameSetting, toolsJob}}
}

func setupPage() dashboard.Page {
	return dashboard.Page{Title: "Setup", Badge: setupSteps().Badge, Panels: []dashboard.Panel{
		{Title: "Setup", Items: []dashboard.Addon{setupOpt, setupSteps()}}, // [1], and [2] [3] for the steps
	}}
}
```

```go
// dashboard/setup.go: how something stands that is there or not, and the password.
func (State) Has(what, missing string) dashygotui.Status {
	if what == "" {
		return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: missing}
	}
	return dashygotui.Status{Tone: dashygotui.ToneGood, Text: what}
}

func (State) Admin(ctx context.Context) error {
	if exec.CommandContext(ctx, "sudo", "-n", "true").Run() == nil {
		return nil
	}
	return &dashygotui.RunFirst{Cmd: exec.Command("sudo", "-v"), Refused: "no administrator rights; nothing was changed"}
}
```

`ToneMuted` makes a step optional. To start in the window while there is something to set up,
set `StartView` in `dashboard.Config`: see [Start in a view](#start-in-a-view). Opened again
later, the same list is a check-up.

## Ask for a text and use it

For what is typed once and kept nowhere. A value that is kept is a [setting](#save-a-setting),
whose row shows it.

```go
var inviteOpt = dashboard.Option{Label: "Invite Somebody", Modal: func(c *dashboard.Ctx) dashboard.Modal {
	return &modal.Edit[State]{Title: "Name", Save: c.State().Invite} // func(ctx, name) (message, error)
}}
```

To do something with it afterwards, such as a restart: `OnSaved: func(c *dashboard.Ctx, message string)
tea.Cmd {...}`. A setting has an `OnChange` for that.

## Pick a directory

```go
stdaddons.DirBrowser[State]{
	Label: "Choose Folder",
	Start: func(c *Ctx) string { return c.State().Home },
	OnSelect: func(c *Ctx, path string) tea.Cmd {
		return c.RunTask("folder", "Saving...", func(ctx context.Context) (string, error) {
			return c.State().SetFolder(ctx, path)
		})
	},
}
```

Enter opens, Space selects the highlighted directory, Ctrl+B goes up, Ctrl+S
opens a search bar above the panels, Ctrl+H toggles dot-directories (hidden by
default), letters jump, Ctrl+D creates a folder, q closes, whatever `Config.Keys`
binds. While searching, letters, digits and Space type; Ctrl+S again keeps the filter
and gives Space back. Ctrl+Enter selects in both modes where the terminal can tell it
from Enter. Keys are shown in a right-hand panel.

Space may also have opened the picker, so tapping it twice or holding it down selects
nothing: it works once another key has been pressed or after a second's pause.

A directory is listed at once; its items and sizes show `...` until they have been
counted in the background. A count that was cut off ends in `+`: `10000+`.

## Show a log, or a long body

`View{Follow: true, Body: ...}` is a scrolling log that starts at the newest row and
holds your place. `Scroll: true` scrolls from the top; add `Framed: true` for a
panel with the scroll position in its border. `Body` is given the size to fill.

## Show numbers in a panel

```go
var machineWidget = dashboard.Widget{Title: "Machine", Fields: func(c *dashboard.Ctx) []panel.Field {
	s := c.State()
	return []panel.Field{{Label: "CPU", Meter: &s.CPU}, {Label: "Disk", Value: "210 GB used", More: []string{s.Free}}}
}}
```

Lined up and fitted to the panel, which is as tall as they need. A `Render` beside it draws
below them. In a view, a pop-up or a `Fallback`: `panel.Fields(c.Theme(), size.Cols, ...)`.

## Show a number that changes: a graph

`chart.Stream` / `chart.DualStream`: `Push` on each tick (the widget's own `Tick`),
`Render` on each frame. The widget stays one value.

## React to every tick, a message of your own, or another feature's task

`var sampler = dashboard.Hook{Tick: ..., Msg: ..., Result: ...}`, placed in
`Map.Hooks`: set the ones you need. Every `Msg` sees every message the dashboard
does not handle itself, and `Result` the result of every task that was started without a
next step. A widget that only samples needs no hook: `Widget.Tick`.

## An application with a service

What the features work with, a client, a database or a server that you control, is a package of
your own that knows nothing of the dashboard. `State` carries it, so `c.State().Server` is there
in every feature:

```go
// dashboard/dashboard.go: the service goes in here, and through State to the features.
type State struct {
	Server      *server.Server
	Name, Tools string
}

// poll reads a new State from srv.
func poll(srv *server.Server) func(context.Context) (State, error) {
	return func(ctx context.Context) (State, error) {
		now, err := srv.Read(ctx)
		return State{Server: srv, Name: now.Name, Tools: now.Tools}, err
	}
}

// Config is the dashboard of srv: st keeps the settings, mp is what it shows.
func Config(srv *server.Server, st dashygotui.Store, mp Map) dashygotui.Config[State] {
	return dashygotui.Config[State]{Title: "My Server", Map: mp, Store: st, Poll: poll(srv), Initial: State{Server: srv}}
}

// Run shows the dashboard until the user quits.
func Run(ctx context.Context, srv *server.Server, st dashygotui.Store, mp Map) (dashygotui.ExitInfo, error) {
	d, err := dashygotui.New(Config(srv, st, mp))
	if err != nil {
		return dashygotui.ExitInfo{}, err
	}
	return d.Run(ctx)
}
```

`Initial` is the state until the first poll returns. With the service in it, a key pressed in the
first second, or a start view, never finds it missing. `c.Ready()` stays false until the first
poll has succeeded.

`main` opens the service and passes it on: `dashboard.Run(ctx, srv, settings, addons.Map())`. A
test gives `Config` one that is made up, or that works in a `t.TempDir()`.

## Start in a view

`Config.StartView: []string{"diag", "log"}` (bottom first). It belongs where the configuration is
made, in `dashboard.Config`, which can ask the service before the first poll:

```go
cfg := dashygotui.Config[State]{...}
if !srv.IsSetUp() {
	cfg.StartView = []string{"setup"}
}
return cfg
```

## React to something outside the UI

`dash.Notify()` from any goroutine (not from a callback). The dashboard polls once.

## Keep an addon's own state (a history, a selection, a counter)

`history := dashygotui.Local[[]float64](c, "cpu")` returns a pointer to a value that
belongs to this dashboard (zero on first use); `LocalWith(c, "key", func() *T {...})`
builds it first. Not a package-level variable: that is shared by every dashboard in
the process.

## Several alike rows from one file

A small type of the file's own with an `Addons()` method, one value per row:
`var gotoCharts = jump{label: "Jump to Charts", page: "charts"}` (see the
showcase's `goto_opt.go`).

## Test with only some features

`cfg.Map = dashboard.Map{Pages: []dashboard.Page{{Title: "T", Panels: []dashboard.Panel{{Title: "Rows", Items: []dashboard.Addon{backupOpt, restartOpt}}}}}}`
(in the addons package's own tests), or `addons.Map()` for the whole dashboard.

## Use what the application knows

A feature uses, from the `dashboard` package, only types. What it needs of the
application is a field or a method of `State`: `c.State().Logger("net")`,
`c.State().Setup(3)`. Never a function or variable of the `dashboard` package.

`State` is replaced by every poll, so it is the wrong place for UI state.

## Show a key hint

`Shortcut{Key: "ctrl+q", Display: "Ctrl+Q", Tone: dashygotui.ToneDanger, Label: "Stop"}`;
for a row, the map's `Hotkey{Key, Hint, Item}`. Tones follow the theme.

When a key nothing handles is pressed, `Config.OnUnboundKey` can return a footer
hint (`"Nothing on [z]. Use [Tab], [1-9], or [q]."`), or `""` to stay silent.

## Colour something

`c.Theme().Green.Render(...)`, `c.Theme().Muted...`, or a `Tone`. Never a colour
literal or `lipgloss.NewStyle`.

## Draw a symbol

`c.Theme().G.Bullet`, `.Cross`, `.Pointer`... Plain ASCII elsewhere.

## Test it

`dashtest.New(t, cfg, cols, rows)` then `Press`, `Type`, `Tick`, `Resize`,
`RequireContains`. Add `dashtest.Audit(t, cfg)` once per application. The function of a
task may use the driver too, to look at the dashboard while it runs. `d.FinishExec(err)`
ends a command that has the terminal, that of a `RunFirst` included.

## Something is not here

Record a gap (`DESIGN.md`). Do not work around it silently.
