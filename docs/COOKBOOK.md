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
| opens a list of things, to look at each and do something with it | a `View` with a [`Table`](#show-a-list-of-things) |
| leads the user through several of these | a [list of steps](#lead-the-user-through-a-setup) |

A panel holds as many rows, and a page as many panels, as belong together: what does not fit
[scrolls](ADDONS.md#pages-with-many-panels).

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

`go tool dashygotui new job backup` writes one file and prints its line for the map. The kinds
are `opt`, `job`, `setting`, `widget`, `view`, `table`, `subpage`, `steps`, and `modal`,
`shortcut`, `hook`, `page` and `map`.

A job and a setting are rows, so their file is `<name>_opt.go`, and a table is a view,
`<name>_view.go`. What is inside a window begins with the window's name: `new setting diag_limit`
writes `diag_limit_subopt.go`. A list of steps is a piece of the map: a function in a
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
`dashygotui new subpage diag`, `new subopt diag_checkhealth` and `new job diag_scan` write the files.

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
that opens a view or a window goes by that one's ID. Where there is no Context, in a `Status` and in
what a task or a `Save` returns, write `"Saved. To apply it: {row:restart}"`.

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

What went wrong goes to `c.FlashError("Could not reach " + host)`, and with an `err` at hand to
`c.FlashResult("Saved.", err)`, which says either. The user can read each again with `!`.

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

## Show an address to open, here or on a phone

```go
var openOpt = dashboard.Option{Label: "Open It on a Phone", Modal: func(c *dashboard.Ctx) dashboard.Modal {
	return &modal.Notice[State]{Title: "Open It on a Phone", Lines: []string{"Open this address on a phone in your home:"},
		Link: func(c *dashboard.Ctx) string { return c.State().Address }}
}}
```

It can be clicked, `y` copies it, and it is a QR code where there is room for one. Return `""`
while there is no address. [More](ADDONS.md#an-address-to-open)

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
message is for the footer; with `""` it is "Parallel Jobs: 8." To show more in the
row than the value, add a `Status`.

- **A password:** `Secret: true, Repeat: true` on a `Text`, with a `Save` that puts it where
  a password belongs. Say in `Validate` what is wrong with it, so that a bad one is refused
  before it is typed a second time. It needs no `Get`. A `Status` says whether there is one.
  Not with a `Key`: `Secret` hides it on the screen, but the `Store` writes it to the settings file as it
  was typed.
- **Automatic, or a value of the user's own:** `Items: []modal.Item{{Label: "Automatic", Value: "auto"}}`
  and `Own: modal.Item{Label: "Another...", Detail: "A number from 1 to 64"}` on a `Pick`. Its
  `Validate: func(v string) error {...}` checks what was typed.
- **Choices found at run time:** `Rows: func(c *dashboard.Ctx) []modal.Item { return c.State().Cameras() }`
  instead of `Items`.
- **Hundreds of choices:** nothing to do. `/` finds one by the words in its `Label` or `Detail`,
  and "current" finds the one that is chosen.
- **Ask before some values:** `Ask`, as in "Ask before a value is saved". It gets the new value.
- **Saved, but not in use yet:** `Warn: func(s State) string {...}` returns "restart to use it", or "" when
  there is nothing to say. It stands beside the value.

## Run something in the background

`return c.RunTask("tag", "Working...", func(ctx context.Context) (string, error) {...})`.
The message it returns is for success, and is shown in the footer. With an error only the error
is, so `return "Installed.", s.Install(ctx)` is right. Until then the row shows a spinner and
cannot be run again. Never `go func()`.

## Do something that takes a while, in view

```go
var backupOpt = stdaddons.Job[State]{Label: "Back Up Now",
	Work: func(ctx context.Context, s State) (string, error) { return s.BackUp(ctx) }}
```

When it takes longer than half a second a pop-up opens by itself: how far `BackUp` is, the last
lines of what it writes to `logs.TaskOutput(ctx)`, all of them after o, and x to cancel it. It stays
until the user has seen how it ended. They can close it meanwhile: the row shows `[63% 0:42]`, and opens it
again. Add a `Status` for a thing that is done or not, and `Changes` for what the user must
know and accept first, or an `Ask` for a question of your own, such as a word to type out.

## Show the steps of the work

Say at the start what will be done, and then which of it you are at:

```go
func (s State) Update(ctx context.Context) (string, error) {
	out := logs.TaskOutput(ctx)
	out.Step("Download the new version", "Check it", "Restart the server") // all of them, once
	if err := s.download(ctx, out.Progress); err != nil { // calls Progress(done, total): the bar fills
		return "", err
	}
	out.Step("Check it") // nobody knows how long that takes: a piece of the bar moves to and fro
	if err := s.check(ctx); err != nil {
		return "", err
	}
	out.Step("Restart the server")
	return "The new version is running.", s.restart(ctx)
}
```

The pop-up of a `Job` marks what is done, what is under way and where it failed, and its row names
the step: `[Restart the server 0:42]`. A `Save` that does this shows its step and the bar in the
window that saves. A step that is not needed is passed over by naming a later one, and one that
was not announced is put in where it comes.

## Leave after an update

An application that replaces itself must not be stopped halfway, and has to be started again:

```go
var updateOpt = stdaddons.Job[State]{Label: "Install the Update",
	Changes:    func(s State) []string { return []string{"Installs version " + s.Newest + " and closes the dashboard."} },
	Work:       func(ctx context.Context, s State) (string, error) { return s.Update(ctx) },
	MustFinish: true,
	OnSuccess:  func(c *dashboard.Ctx, message string) tea.Cmd { return c.Quit("updated", message) }}
```

`Run` returns `ExitInfo{Reason: "updated", Message: message}` to `main`, which prints the message
or starts the new version. While something else is under way the dashboard waits for that first.
In a list of steps it waits for the rest of the list. When the update fails, the dashboard stays
and shows why.

`MustFinish` keeps the user from canceling it, and `Run` from returning before its end. For a
closed terminal that takes the line with `SIGHUP` in `main`
([why](ADDONS.md#leaving-while-something-runs)), and a command in a group of its own, as
[below](#stop-a-command-and-what-it-has-started). Give `s.Update` a time limit where it can hang:
`ctx, stop := context.WithTimeout(ctx, 20*time.Minute)`.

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

The row shows `[63%]` by itself, and a `Job` shows the lines too, and a bar. Another pop-up, view or
widget of your own asks for the task by its tag on every frame, while it runs and
afterwards:

```go
t := c.Task("backup")          // t.Running(), t.Began, t.Ended, t.Err
lines := t.Output.Lines()      // the newest last
pct, known := t.Output.Percent()
bar := chart.Progress(c.Theme(), pct, known, c.Now().Sub(t.Began), 30)
```

A `chart.Meter` is for what can run out, such as a disk: it turns red as it fills.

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
not listen lives on, until it writes something that nobody reads any more. The user is asked
before that, and can wait for its end. A closed terminal does the same as quitting when `main`
[catches it](ADDONS.md#leaving-while-something-runs).

## Lead the user through a setup

Things to be done in order, and a window that does them with the user: a `steps.List` in the map.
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
here: without one it would be "Name the Server: saved."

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
// start_opt.go: a step that does something at once. The ID is for a second row.
var startOpt = dashboard.Option{
	ID: "start", Label: "Start the Server",
	Help:   "Your family can open it then.",
	Status: func(s dashboard.State) dashygotui.Status { return s.Has(s.Address, "Stopped") },
	Run: func(c *dashboard.Ctx) tea.Cmd {
		return c.RunTask("start", "Starting the server...", c.State().Server.Start)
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
	return dashboard.Steps{ID: "setup", Title: "Set Up", Items: []dashboard.Addon{nameSetting, toolsJob, startOpt}}
}

func setupPage() dashboard.Page {
	return dashboard.Page{Title: "Setup", Badge: setupSteps().Badge, Panels: []dashboard.Panel{
		{Title: "Setup", Items: []dashboard.Addon{setupOpt, setupSteps()}}, // [1], and [2] to [4] for the steps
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
later, the same list is a check-up. [How to test it](ADDONS.md#testing-a-list-of-steps).

## A row in two places

The map places a feature once, but the name of the server is a step of the setup and a setting,
and its start is a step and a row on the first page. There are two ways:

- **Place the steps where their rows belong.** `setupSteps()` in a panel of the settings window
  is those settings, and the row with `Opens: "setup"` leads through them from any page. The
  steps keep their file names there.
- **Give the feature an `ID`, and run it from a second row** in a file of its own:

```go
// menu_start_opt.go
var menuStartOpt = dashboard.Option{
	Label:  "Start the Server",
	Status: func(s dashboard.State) dashygotui.Status { return s.Has(s.Address, "Stopped") },
	Run:    func(c *dashboard.Ctx) tea.Cmd { return c.RunRow("start") },
}
```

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

`Ask` beside `OnSelect` puts a question first, or returns `nil`: no goes back to the folders.

```go
Ask: func(c *Ctx, path string) Modal { return &modal.Confirm[State]{Title: "Move your files to " + path + "?"} },
```

With a `Status` it is a step of a [setup](#lead-the-user-through-a-setup) as it is. To open it from
something else, the last entry of a choice say, leave out the `Label`: it then has no row. Place it
in the panel all the same, `folderPicker` beside `setupSteps()`:

```go
var folderPicker = stdaddons.DirBrowser[State]{ID: "folder", Title: "Another Folder", OnSelect: folderUse}
```

```go
OnSelect: func(c *Ctx, i int) tea.Cmd { // of the modal.Choice of the step
	if i == 2 { // "Another folder..."
		_ = c.OpenView("folder") // it is in the map
		return nil
	}
	return c.RunTask("folder", "Saving...", c.State().UseDisk(i))
},
```

Enter opens, Space selects the highlighted directory, Ctrl+B goes up, Ctrl+S or `/`
opens a search bar above the panels, Ctrl+H toggles dot-directories (hidden by
default), letters jump, Ctrl+D creates a folder, q closes, whatever `Config.Keys`
binds. While searching, letters, digits and Space type, and the names with all of the
words are left, in any order and without regard to accents; Ctrl+S again keeps the filter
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

## Show a list of things

```go
var usersView = dashboard.View{ID: "users", Title: "Users", Table: dashboard.Table[dashboard.User]{
	Rows: func(s dashboard.State) []dashboard.User { return s.Users }, // a list that is there already
	Key:  func(u dashboard.User) string { return u.Name },
	Columns: []dashygotui.Column[dashboard.User]{ // the most important first
		{Title: "Name", Text: func(u dashboard.User) string { return u.Name }},
		{Title: "Files", Right: true, Text: func(u dashboard.User) string { return strconv.Itoa(u.Files) }},
	},
}}
```

As a panel of a page: `dashboard.Widget{Title: "Users", Table: ...}`. Moving, finding with `/`,
the columns that fit and a pop-up with all of a thing are there. Not a `Body` that draws rows
and a cursor itself. More in [Tables](ADDONS.md#tables).

## Do something with a thing in a list

```go
Keys: func(_ *dashboard.Ctx, u dashboard.User) []dashboard.Shortcut {
	return []dashboard.Shortcut{{Key: "x", Label: "Remove", Tone: dashygotui.ToneDanger,
		Ask: func(*dashboard.Ctx) dashboard.Modal {
			return &modal.Confirm[dashboard.State]{Title: "Remove " + u.Name + "?", Accept: "Remove"}
		},
		Run: func(c *dashboard.Ctx) tea.Cmd {
			s := c.State()
			return c.RunTask("remove", "Removing...", func(ctx context.Context) (string, error) { return s.Remove(ctx, u.Name) })
		}}}
},
```

A field of the `Table`. The keys work in the pop-up that Enter opens, which names them. Leave out
one that makes no sense for `u` as it is now, or for the state, which the context has. One that
the user would look for says why not:

```go
if c.State().Running {
	return []dashboard.Shortcut{{Key: "x", Label: "Remove", Modal: func(*dashboard.Ctx) dashboard.Modal {
		return &modal.Notice[dashboard.State]{Title: "Not Now", Lines: []string{"Stop the server first."}}
	}}}
}
```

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
	Server               *server.Server
	Name, Tools, Address string
}

// poll reads a new State from srv.
func poll(srv *server.Server) func(context.Context) (State, error) {
	return func(ctx context.Context) (State, error) {
		now, err := srv.Read(ctx)
		return State{Server: srv, Name: now.Name, Tools: now.Tools, Address: now.Address}, err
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

With `Prio: -1` it is only on the help screen, for a key that the footer need not name.

A key that nothing handles says "[z] does nothing here. ? for help, / to find." by itself.
`Config.OnUnboundKey` can return another text, or `""` to stay silent.

## Say what a row is for

`Help: "Lets phones and computers in your home open your cloud. Nobody from outside gets in."`
on the option, setting, job or page: one or two sentences about what it does for the person,
not how. It stands below the rows while the row is highlighted, and on the help screen (`?`),
which names the keys, too, without any code. See "Help for the user" in `ADDONS.md`.

## Let the user find a row by its name

Nothing to do: `/` lists every page, row and window, and Enter goes there without running
anything. It also finds a row by the words in its `Help`. A view without a row is listed when a
`Shortcut` opens it.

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
