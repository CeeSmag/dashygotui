# Writing features

A feature is **one file** in the application's `addons/` directory, named
`<name>_<kind>.go`. It declares its addons as unexported top-level values and says
only what they do. The **map**, `addons/addons.go`, places them: it is the only file
that says where anything goes. Adding a feature is its file and its line in the
map; no other file is edited.

`dashygotui new app` writes a small dashboard to start from, a copy of
[`examples/starter`](../examples/starter/) (see the [README](../README.md#start)), and
`dashygotui new <kind> <name>` adds a feature to one: it writes the file from
[`templates/`](../templates/) and prints the line to add to the map. The
[`examples/showcase`](../examples/showcase/) app shows every kind and every feature
([`examples/README.md`](../examples/README.md) maps each to its file).

| You want | File | Declare | Place it in the map |
| --- | --- | --- | --- |
| a numbered row | `<name>_opt.go` | an `Option` | in a panel's `Items` |
| a saved setting (`new setting`) | `<name>_opt.go` | a `stdaddons.Toggle`, `Number`, `Pick` or `Text` | in a panel's `Items` |
| work that takes a while (`new job`) | `<name>_opt.go` | a `stdaddons.Job` | in a panel's `Items` |
| things to be done in order (`new steps`) | `<name>_map.go` | a function returning a `steps.List` | in a panel's `Items`: `setupSteps()` |
| a read-only panel | `<name>_widget.go` | a `Widget` | as a panel: `{Widget: x}` |
| a full-screen view | `<name>_view.go` | a `View` | in a panel's `Items` (the row opens it), or `Map.Views` |
| a window: panels opened from a row | `<name>_subpage.go` | the `Option` that opens it (no action, no hotkey), and its `Session` and `Badge` | a `Page` with that `Row`, in a panel's `Items`, with its `Panels` |
| a row, widget, view or pop-up inside a window | `<subpage>_<name>_subopt.go`, `_subwidget.go`, `_subview.go`, `_submodal.go` | as its plain kind | inside its subpage's window, and nowhere else |
| what a tab does (badge, fallback, session) | `<name>_page.go` | functions | on the tab in the map |
| the map of one page or window | `<name>_map.go` | a function returning the `Page` | in `Map.Pages`, or a panel's `Items` |
| a custom pop-up | `<name>_modal.go` | an `Option` with a `Modal` | in a panel's `Items` |
| a key that is not a row | `<name>_shortcut.go` | a `Shortcut` | `Map.Shortcuts` |
| a reaction to ticks, messages, results | `<name>_hook.go` | a `Hook` | `Map.Hooks` |

Declare each as `var <name> = <literal>` at the top of the file, one addon per
`var`, with an unexported name (`backupOpt`, `systemWidget`). Before writing
anything, check `COOKBOOK.md`: it begins with a table that says which of these you want, and
most features are a few lines.

Helpers a file needs (a function, a constant, a type) are package-level too, so
they share one namespace with every other feature file: name them after the file
(`networkHistory`, not `history`) to keep two files from clashing. A clash is a
compile error, never a silent one.

**A feature is self-contained.** It uses the library and, from the `dashboard`
package, only types: `State` with its fields and methods, and the short type names
(`Ctx`, `Option`...). What the application knows and does (its backend, its
loggers, a computed figure) is a field or method of `State`. Nothing of a sibling
feature file, ever.

## The map

```go
// addons/addons.go
package addons

func Map() dashboard.Map {
	return dashboard.Map{
		Shortcuts: []dashboard.Shortcut{stopShortcut},
		Hooks:     []dashboard.Hook{exportDone},
		Pages: []dashboard.Page{
			{Title: "Monitor", Layout: dashygotui.LayoutAuto, Panels: []dashboard.Panel{
				{Widget: systemWidget},
				{Widget: networkWidget},
			}},
			{Title: "Control", Panels: []dashboard.Panel{
				{Title: "Quick Actions", Subtitle: "things to do", Items: []dashboard.Addon{
					backupOpt,  // [1]
					restartOpt, // [2]
					logsView,   // [3] a row that opens the view
				}},
				{Title: "Settings", Number: 10, Items: []dashboard.Addon{storageOpt, notifyOpt}}, // [10] [11]
			}},
		},
	}
}
```

- **Pages** are the tabs, in order. A page's **panels** are arranged by its
  `Layout`, in order; a panel is one widget or a list of rows.
- **Rows are numbered by position**, across the tab pages in map order. A panel's
  `Number` sets where its count starts; typing `1` then `0` jumps to `[10]`. Two
  rows with one number is a startup error.
- **Hotkeys are the map's**, like numbers: `dashboard.Hotkey{Key: "d", Hint:
  "Diagnostics", Item: …}` gives the row it wraps a key that runs it without
  selecting it (from every tab for a row of a tab, only inside the window for a row
  of a window), shown as `Label (d)`. `Display` writes the key (`"Ctrl+O"`), `Tone`
  colours it and `Hint` lists it in the footer. A feature never has a hotkey.
- A **`View`** placed as a row is opened by that row; its `Row` (an `Option` with no
  action) says how the row reads (`Label`, `Status`, `Badge`, `Note`).
- A **`Page`** placed as a row is a **window**, opened from a **subpage**: the row
  opens it full-screen with panels of its own, numbered from 1, and Back returns.
  Its `Row` is the subpage's option, a plain option in `<name>_subpage.go`; its
  title defaults to that option's label. Its `Session` and `Badge` work as a tab's
  do. Everything inside it is named after it, `<name>_<element>_sub<kind>.go`, and
  the map places those inside it and nowhere else (rule A14).
- **The map can be split by page.** `addons.go` holds `Map()` and lists the tabs;
  a page or window that is longer than a screen gets its own `<name>_map.go` with
  a function returning it (`func setupPage() dashboard.Page`). Map files place
  features and nothing else: no variables, no behaviour.
- A ready-made addon from `stdaddons` is placed directly, with no file.
- Each feature is placed once. A second way into a view is an option with `Opens`.
- Panel `Title`, `Subtitle`, `Badge` and `Noun` dress a list of rows; on a widget
  panel they replace the widget's own.

Every mistake names its place: `Control > Quick Actions > row 3: option "Trash"
needs exactly one of Run, Do, Opens and Modal, has 0`.

## Options

```go
var storageOpt = dashboard.Option{
	Label: "Storage Limit",
	Badge: func(c *dashboard.Ctx) string { return c.Badge("50 GB") },
	Modal: func(c *dashboard.Ctx) dashboard.Modal { return &modal.Edit[State]{...} },
}
```

(A setting like this one is a single `stdaddons.Number`; see "Ready-made settings".)

- `Badge` runs on every frame; keep it cheap. Helpers: `c.OnOff(bool)`,
  `c.Badge(text)`, `c.Count(n, "files")`.
- `Status` says how what the row is about stands: a tone and a few words, read from the
  state. It is drawn as the badge, and a list of steps goes by it too. See "How a row
  stands".
- `Help` says what the row is for, in a sentence or two. A list of steps shows it.
- `ID` is the name other features use for the row. See "One row names another".
- Its number and its hotkey are the map's (`dashboard.Hotkey{Key: "s", Item:
  storageOpt}`). A hotkey may not be a navigation key, a digit, or the same as a
  shortcut or another row's hotkey; a clash is a startup error naming both places.

## What an option does

An option and a shortcut say what happens when they are used by setting
**exactly one** of:

| Field | Use it for |
| --- | --- |
| `Do func(*Ctx)` | an action with nothing to return |
| `Opens string` | opening a registered view by ID (checked at startup) |
| `Modal func(*Ctx) Modal` | opening a pop-up |
| `Run func(*Ctx) tea.Cmd` | when you must return a command |

`Ask` beside a `Run` or `Do` puts a question first. It returns the pop-up to show, or
`nil` when there is nothing to ask this time:

```go
var restartOpt = dashboard.Option{
	Label: "Restart Service",
	Ask: func(c *dashboard.Ctx) dashboard.Modal {
		return &modal.Confirm[dashboard.State]{Title: "Restart the service?", Accept: "Restart"}
	},
	Run: func(c *dashboard.Ctx) tea.Cmd { return c.RunTask("restart", "Restarting...", c.State().Restart) },
}
```

The question is asked however the row is reached: Enter, its number, its hotkey or
`c.RunRow`. Once it is accepted the row is busy with the task, as if it had not asked.

`Note: "text"` draws fixed muted text where a badge would go.

### How a row stands

```go
var passwordOpt = dashboard.Option{
	Label: "Password",
	Status: func(s dashboard.State) dashygotui.Status {
		if s.HasPassword {
			return dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Set"}
		}
		return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Not set"}
	},
	Modal: passwordEditor,
}
```

| Tone | Means | Drawn |
| --- | --- | --- |
| `ToneGood` | needs nothing more | `[✓ Set]` |
| `ToneWarn` | done, but something is off | `[! Set, not applied]` |
| `ToneDanger` | still to be done, or failed | `[✗ Not set]` |
| `ToneMuted` | deliberately not used, which is fine | `[- Off]` |
| `ToneDefault`, `ToneInfo` | just a value | `[main]` |

The zero `Status` is "not known yet" and draws nothing. Nor does any other before the first
poll has succeeded: your function is given `Config.Initial` until then. The marks are the
theme's, so the text is only words. On a narrow panel a long text is cut short; the mark
stays.

A row shows one thing after its label: how far its own task is while that is running and
says so (`[63%]`), else its `Badge`, else its `Status`, else its `Note`. One that is set
decides, also when it draws nothing.

`c.StatusBadge(st)` draws the same badge for a page, a panel or a widget.

### One row names another

A row's number is the map's, so a text never has one typed in it. Give the row an `ID`
and name it with `c.RowRef`:

```go
var restartOpt = dashboard.Option{ID: "restart", Label: "Restart Server", Run: restartRun}
```

```go
// in another file:
c.Flash("Saved. To apply it: " + c.RowRef("restart")) // "Saved. To apply it: [8] Restart Server"
```

Where the number does not work, the text says how to get there: `[6] Network > [2]
Address` from a tab, `Setup > [8] Restart Server` from a window. A row that opens a view
or a window goes by that one's ID. A tab, or a view that no row opens, is named by its title.

`return c.RunRow("restart")` runs the row as if the user had opened it: it asks its own
question, shows the spinner, and does not run twice. It works from a row, a pop-up, a
`then` function and a hook. Do not ask before it. With the ID of a tab or a view it goes
there.

Two rows with one ID, or a row and a view, are a startup error. A name that nothing has
is not: the text shows the name, `RunRow` says so in the footer, and `dashygotui check`
reports it (rule A15).

Anything that implements `Addon` (an `Addons()` method returning some) is an
addon too: the ready-made settings in `stdaddons` are written that way, and a file
that declares several alike rows can define a small type of its own that returns
them (see `goto_opt.go` in the showcase).

## Ready-made settings

`stdaddons.Toggle`, `Number`, `Pick` and `Text` are options that edit one value, with a
badge, a pop-up, validation and a confirmation. One with a `Key` is remembered in the
`Store`:

```go
var storageLimitSetting = stdaddons.Number[dashboard.State]{
	Key: "storage.limit_gb", Label: "Storage Limit",
	Unit: "GB", Min: 1, Max: 1000, Default: 50,
}
```

One that the application keeps itself has a `Get` and a `Save` instead:

```go
var portSetting = stdaddons.Number[dashboard.State]{
	Label: "Port", Min: 1024, Max: 65535,
	Get:  func(s dashboard.State) int { return s.Port },
	Save: func(ctx context.Context, s dashboard.State, n int) (string, error) { return s.Server.SetPort(ctx, n) },
}
```

A new value goes the same way in all four, wherever it is kept:

1. `Ask`, if there is one, returns a question, or nil for a value that needs none. After
   a "no" the user is back in the pop-up, with what was typed or chosen.
2. It is saved, once, in the background (a `Toggle` in the `Store` at once). `Save` gets
   the state that `Ask` saw. Esc tells it to stop and waits for its end, as in any pop-up;
   the row of a `Toggle` is busy meanwhile, so a second press does nothing.
3. An error is shown in the pop-up, beside the value, which can be corrected or tried
   again. A `Toggle` has no pop-up, so its error is in the footer.
4. The footer shows the message that `Save` returned, or else a sentence such as "Port set
   to 8080." Then `OnChange` runs, once, with the new value.

What the row shows:

- **A `Status`**, if there is one, and otherwise the value: the `Label` of a `Pick`'s item,
  `[not set]` for an empty one. With `Rows` it is the saved value itself, because the
  choices are known only while the pop-up is open.
- **After a change, the new value** in the next frame. With a `Get` that is the one that
  was saved, until a poll that began after the save is in: from then on it is what `Get`
  says, also where the application has made something else of it. A `Status` is read from
  the state, so it follows with that poll. So does `c.State()` in `OnChange`: use the value
  that it is given.
- **A value changed by something other than the row** shows by the next tick from the
  `Store`, which is read at most once per tick, and by the next poll from a `Get`.
- **A `Secret`** never. The badge says `[set]`, the editor starts empty, and where the
  application names the value in a message or an error, `***` stands there.

Hidden is not encrypted. A `Secret` with a `Key` is written to the settings file as it was
typed; the file can be read by its owner only (mode 0600), and by whatever backs it up. Give a
password or a token a `Save` instead, which puts it where it belongs: a hash, the system's
keyring, the service that it is for.

A `Pick` with an `Own` takes any text for the user's own value. What is typed is checked by
`Save`, whose error is shown beside it, so one that needs a check has a `Get` and a `Save`, not a
`Key`.

A setting that makes no sense is a startup error naming its place in the map, like any
other mistake: neither a `Key` nor a `Save`, a `Key` with a `Get` or a `Save`, one of those
two without the other (a `Secret` needs no `Get`), a `Default` with a `Get`, an empty
number range, a `Pick` with no items or with two of the same label or value, a `Key`
starting with `dashygotui.`, which the library keeps for its own settings.

## Widgets

A panel of labelled numbers is its `Fields`:

```go
var machineWidget = dashboard.Widget{
	Title: "Machine",
	Fields: func(c *dashboard.Ctx) []panel.Field {
		s := c.State()
		return []panel.Field{
			{Label: "CPU", Meter: &s.CPU},
			{Label: "Memory", Meter: &s.Mem, Note: "(16 GB)"},
			{Label: "Disk", Value: "210 GB used", More: []string{"99 GB free"}},
		}
	},
}
```

The labels share a column and the meters are equally wide. On a narrow panel the note
goes first, then the last of `More`, then the meters, each whole; only a `Value` that is
too wide on its own is cut. The panel is as tall as its fields (`MinHeight` sets another
height), so return the same fields whatever the numbers are: one that comes and goes
moves the panels below it. `panel.Fields(c.Theme(), size.Cols, ...)` draws the same rows
in a view, a pop-up or a `Fallback`.

Anything else is a `Render`:

```go
var cpuWidget = dashboard.Widget{
	Title: "CPU", MinHeight: 6,
	Render: func(c *dashboard.Ctx, size dashygotui.Size) []string { ... },
}
```

`Render` returns the **body rows** for the inner size and runs on every frame,
so read from `c.State()`. With both, `Render` draws below the fields, a graph say, in the
rows they leave. The map places the widget as a panel, `{Widget: cpuWidget}`,
among the page's other panels in the order written.

A widget that **samples over time** keeps its history with `dashygotui.Local` (state
that belongs to the dashboard; see "State that outlives a poll"), fed by its own
`Tick`, which runs on every refresh:

```go
var networkWidget = dashboard.Widget{
	Title: "Network",
	Tick: func(c *dashboard.Ctx, now time.Time) tea.Cmd {
		h := networkHistory(c) // dashygotui.Local, see below
		h.add(c.State().NetIn, c.State().NetOut)
		return nil
	},
	Render: func(c *dashboard.Ctx, size dashygotui.Size) []string { ... },
}
```

See `examples/demo/dashboard/addons/network_widget.go`. The only package-level
variables in a feature file are its addon values, and nothing assigns to them: a
variable that changes would be shared by every dashboard in the process.

## The Context

Every callback receives a `*Context[S]`. It is valid **only during that
callback**: do not keep it or use it from another goroutine.

| Need | Use |
| --- | --- |
| the data | `c.State()`, `c.Ready()`, `c.Err()` |
| colours | `c.Theme()` (pass to `panel`, `chart`) |
| a footer message | `c.Flash`, `c.FlashError`, `c.FlashResult(msg, err)` |
| a pop-up | `c.OpenModal(m)`, `c.CloseModal()`; over the open one: `c.PushModal(m)`, `c.PopModal()` |
| a question first | `c.Ask(question, yes)` |
| the bound keys | `c.Keys()` (match with `key.Matches` in a pop-up or view of your own) |
| another screen | `c.OpenView(id)`, `c.Back()`, `c.GotoPage(id)` |
| another row | `c.RowRef(id)` names it in a text, `c.RunRow(id)` runs it |
| work that takes time | `c.RunTask(tag, pending, fn)`, and what comes next as a fourth argument |
| how that work stands, and an end to it | `c.Task(tag)`, `c.StopTask(tag)`; a row that shows and does all of it: a [job](#jobs) |
| fresh data now | `c.Refresh()` (from outside the UI: `Dashboard.Notify()`) |
| a terminal program | `c.Exec(cmd, tag)`, and what comes next as a third argument |
| saved settings | `c.Store().Get/Set` (namespace with your `Key`) |
| end the program | `c.Quit(reason, message)` |

### Tasks

`RunTask` runs `fn` in the background and reports in the footer (`✓ text` or
`✗ error`), then refreshes the data. Take what the task needs **before**
starting it; the Context is not for other goroutines:

```go
st := c.Store()
return c.RunTask("backup", "Backing up…", func(ctx context.Context) (string, error) {
	return "done", st.Set("backup.last", time.Now())
})
```

**What comes next** is a function after `fn`. It is called once the task has ended, well
or badly, with the footer already showing the message or the error, so a failure needs no
words of its own:

```go
return c.RunTask("build", "Building...", s.Build, func(c *dashboard.Ctx, res dashygotui.TaskResult) tea.Cmd {
	if res.Err != nil {
		return nil
	}
	return c.RunTask("deploy", "Deploying...", s.Deploy)
})
```

The result goes there and nowhere else. The new state is not in yet, so do not look for
the change in `c.State()`. The text a task returns is for the footer; what it finds out for
the next step goes in a variable of the `Run` that starts both.

A task without a next step offers its result to the open pop-ups and then to the `Result`
function of every `Hook`, before the footer shows it. Return `handled == true` for a tag
that you take care of. A hook is the way to notice the tasks of another feature.

**A busy row.** While a task that a row's own `Run` started is running, the row shows a
spinner and pressing it again only says so, so Enter twice on "Restart" restarts once.
The same goes for `c.Exec`, and for a chain: the row is busy until its last task ends, and
free again when one fails. A task started from a pop-up or a view does not block the row
that opened it. Nor does a task block a row whose `Run` also opens a pop-up or moves to
another page or view, such as one that shows the task's progress: the user can close it
and open it again from the row. Such a row starts its task again each time, unless its
`Run` checks `c.Task(tag).Running()` first.

**A command that must come first**, to ask for a password or a login, is an error that
`fn` returns: a `*dashygotui.RunFirst`. The dashboard gives the command the terminal and
then runs `fn` again, or the `Then` of the `RunFirst`. When the command fails, the footer
says `Refused`. This works in a chain and in a pop-up's `Save` too. `fn` runs in the
background, so it can take its time to find out whether the password is needed.

**What a task writes** to `logs.TaskOutput(ctx)` can be seen while it runs and
afterwards. That is an `io.Writer`, for a command's output; it keeps the newest 5000 lines
and drops colours and every other escape sequence. Its `Progress(done, total)` says how
far the work is, which the task's row shows as `[63%]`. `c.Task(tag)` returns when the task
began and ended, why it failed, and its `Output`; ask again on every frame.

**Stopping.** `c.StopTask(tag)` cancels the `ctx` of `fn`, as quitting does. The task ends
when `fn` returns, not before, so pass `ctx` on to everything that waits. Its error is then
`dashygotui.ErrStopped`, unless it was done all the same. To stop a command together with
what it has started, see the [cookbook](COOKBOOK.md#stop-a-command-and-what-it-has-started).

**Quitting** while a task runs cancels its `ctx` too. `Run` then waits for the tasks that
are under way, for a second at most and with the terminal back to normal, so that a command
gets its signal before the program ends. What needs longer than that is on its own.

### Jobs

Work that takes a while should be seen and can be stopped. `stdaddons.Job` is a row that
does all of that, so the feature holds only the work:

```go
var runnerJob = stdaddons.Job[dashboard.State]{
	Label: "Install the Runner",
	Help:  "The program that does the builds on this computer.",
	Status: func(s dashboard.State) dashygotui.Status {
		if s.Runner == "" {
			return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Missing"}
		}
		return dashygotui.Status{Tone: dashygotui.ToneGood, Text: s.Runner}
	},
	Changes: func(dashboard.State) []string { return []string{"Installs the package runner (94 MB)."} },
	Work:    func(ctx context.Context, s dashboard.State) (string, error) { return s.InstallRunner(ctx) },
}
```

Only `Label` and `Work` are required. `Work` is the function of a `RunTask`: it writes what
the user should see to `logs.TaskOutput(ctx)`, and returns when `ctx` is cancelled. A
message that it returns with an error is not shown.

| The row shows | when |
| --- | --- |
| `[63% 0:42]` or `[0:42]` | the work is under way, and until the state has been polled after it |
| `[! stopping]` | the user has stopped it and it has not returned yet |
| `[✗ failed]` | it failed, and `Status` does not say that all is well meanwhile |
| its `Status` | otherwise; without one `[✓ done]` or `[- stopped]`, once it has run |

| Opening the row | when |
| --- | --- |
| shows the work in a pop-up: x stops it, r does it again, y copies what it wrote | it is under way, or failed and nobody has seen why |
| runs `WhenDone`, or says that there is nothing to do | `Status` says `ToneGood` |
| asks about the `Changes`, gets the `Rights` and starts the work | otherwise |

- **It is done when `Status` says so**, not when `Work` returned. Without a `Status` it is
  never done, and opening the row does the work each time.
- **The pop-up can be closed**; the work goes on. When the work fails, the pop-up opens by
  itself. While the user is in another one it does not: the footer and the row say it.
- **`Changes`** is asked wherever the job is started from: a hotkey, `c.RunRow` and the r of
  the pop-up too. It is asked each time, with the state of that moment.
- **`Rights`** comes before `Work`, once: nil, a `RunFirst` with the command that asks for
  the password, or another reason why not. When the user refuses, nothing has been changed,
  so the job has not failed. Nor has one that the user stopped.
- **Two jobs with one `Label`** need an `ID` each; without it that is a startup error.
- **To show or stop a job elsewhere**, give it an `ID`. Its task goes by `"job."` and that:
  `c.Task("job.backup")` and `c.StopTask("job.backup")` for `ID: "backup"`.
- No `Hook` is offered the result of a job.

For work of a second or two that says nothing, an option with a `RunTask` is enough: its
row shows a spinner and the footer the result.

### Updates from outside the UI

Polling covers data you can fetch on a timer. When something else learns of a
change first (a file watcher, a socket reader, another service), have it call
`Dashboard.Notify()`. It is safe from any goroutine and any number of times; the
dashboard polls at once, and requests that arrive during a poll are merged into
one more poll.

```go
d, _ := dashygotui.New(cfg)
go func() { // you own this goroutine: stop it with your context
	for range changes {
		d.Notify()
	}
}()
d.Run(ctx)
```

`Notify` does nothing when the dashboard is not running, and it waits for the
update loop to take the message, so never call it from an addon callback; return
`c.Refresh()` there instead. When you embed `Model()` in a program of your own,
connect it with `Dashboard.Attach(program)`; `dashtest.Driver.Notify` does that
for tests.

### Ending the program

`c.Quit("reset", "message")` ends the dashboard; `Run` returns `ExitInfo`. The
application's `main` then does what the reason asks (uninstall, restart, print),
with the terminal back to normal. The library has no exit-handler registry.

## Persisted settings

Use `c.Store()` with a key of the feature's own, named after it:

```go
var on bool
_, _ = c.Store().Get("notifications.enabled", &on)
err := c.Store().Set("notifications.enabled", !on)
```

The `dashygotui.` key prefix belongs to the library (theme, spacing, refresh
rate).

## Views

A view is a full-screen body: a log, a long text, a table with keys of its own. The
map places it as a row (the row opens it) or in `Map.Views` (opened by a shortcut,
`Opens`, `c.OpenView(id)` or `StartView`); Back leaves it. For a page of panels
opened from a row, use a subpage instead (a `Page` placed as a row).

- **`Scroll: true`** makes the dashboard scroll a `Body` that returns more rows
  than fit: arrows, PgUp/PgDn, Home and End, a scroll bar down the right-hand
  edge and a "Scroll" hint. Your `Body` is given one column less when there is
  something to scroll, so the bar has room. The position starts at the top each
  time the view opens.
- **`Tail: true`** (with `Scroll`) is for a body that grows at the bottom, like
  `tail -f`: the view starts at the newest rows, Up goes back in time, End returns
  to live, and a view scrolled back **holds its place** while rows are appended.
  `Body` runs on every message in this mode, so it should be cheap.
- **`OnEnter` / `OnLeave`** run when the view becomes visible and when it stops
  being: opened, left with Back, covered by another view, uncovered again, or
  abandoned by `GotoPage`. They return a `tea.Cmd`, so a view can start a probe
  when it appears and stop it when it goes. They do not run when the dashboard
  quits; stop long work with the context you gave `Run`.
- **`Keys`** sees every key first.
- **`Row`** is how the row that opens the view looks, when the view is placed as
  a row: an `Option` with its hotkey and footer hint, a note or badge, and no
  action. `Label` defaults to the view's title.
- **`Follow`** is a log: `Scroll`, `Tail` and a panel. **`Framed`** draws any `Body` in
  a panel with the view's title. Both need `Body`.
- **`Tag`** adds a short muted note to the header (`"Mode: ON"`).
- **`Session`** is `OnEnter` and `OnLeave` in one: it returns the function to call
  when the view stops being on screen.
- **`Mode`** defaults to the title in capitals.
- **`Appended`** is for a `Tail` view whose body is a bounded history that drops its
  oldest rows: it returns how many rows were ever appended, so a view scrolled back
  holds its place even when the list is full (its length no longer changes).
- **`Panel`** draws a `Body` in a bordered panel instead of edge to edge: `Panel: &dashygotui.ViewPanel[S]{Title:
  "Live Logs", Subtitle: "newest first"}`. `Body` is then given the panel's inner
  size, and a scrolling body shows `rows 12-40 of 310` in the bottom border.
- **`Header`** returns extra header segments (`panel.Segment`) shown after the
  view's title and before the clock, such as `Mode: ON`. On a narrow terminal the
  lowest `Prio` goes first; the app title and view title stay.
- **`Hints`** returns extra footer hints (`dashygotui.Hint{Key, Label, Tone,
  Prio}`) for the view's own keys.

To open at a view, or a stack of them, set `Config.StartView` (bottom first); the
last is on screen and Back walks down the rest. Each is opened as if the user had
navigated, so `OnEnter` and `OnLeave` run.

### State that outlives a poll

`State` is replaced by every poll, so it is the wrong place for UI state such as a
pending restart, a selection or a sampled history. Use `dashygotui.Local`:

```go
cpu := dashygotui.Local[[]float64](c, "cpu_trace")   // zero value on first use
*cpu = append(*cpu, c.State().CPU)

graph := dashygotui.LocalWith(c, "load", func() *chart.Stream { return chart.NewStream(chart.StreamOpts{}) })
```

The value belongs to the dashboard, not to the process. That is the difference from a
package-level variable, which every dashboard in the process shares:
two dashboards (a test, an embedding) then corrupt each other, and tests depend on
their order. The same key with another type is a different value, so name keys after
the addon. Call `Local` on the update loop (hooks, `Render`, `Body`, `Keys`); a function
started with `RunTask` runs elsewhere, so read the value first and hand the task what
it needs.

## Live graphs

[`chart.Stream`](../chart/stream.go) and `chart.DualStream` are graphs that keep
their own history and adaptive scale, so a widget needs no series, resampling or
scaler code. `Push` a sample on each tick (from the widget's `Tick`) and `Render` on
every frame:

```go
io := chart.NewDualStream("Read", "Write", chart.StreamOpts{})
// Hook.Tick: io.Push(readRate, writeRate)
// Render:  return io.Render(c.Theme(), size.Cols, size.Rows)
```

`DualStream` draws the two streams mirrored around a centre line that carries the
labels and the scale (`▲ Read ── [≤1.2M/s] ── ▼ Write`, shortened to the width);
`Stream` draws one, plus `Sparkline` (`[⡀⣀⠤⠒⠂]`) and `ScaleTag`. The scale
follows the samples on screen, so a crest still travelling across keeps the
ceiling up. In TTY mode the glyphs are ASCII. For full control use the
primitives they are built from (`Braille`, `DualWave`, `WaveScaler`, `Resample`).

## Compact pages

A page can offer a compact version for terminals too small for its layout:

```go
{ID: "monitor", Title: "Monitor", Layout: dashygotui.LayoutGrid2x2,
	Fallback:      func(c *Ctx, size dashygotui.Size) []string { ... },
	FallbackBelow: dashygotui.Size{Cols: 60, Rows: 15}},
```

When the page body is narrower than `Cols` or shorter than `Rows` (a zero field is
ignored), the dashboard draws the `Fallback` rows in a panel titled with the page
instead of its panels. While it shows, the page is read-only: its options cannot
be selected and number keys skip it.

For a rule that is not "narrower or shorter", use `FallbackWhen` instead, which
receives the page body size:

```go
FallbackWhen: func(s dashygotui.Size) bool { return (s.Cols < 80 && s.Rows < 22) || s.Rows < 8 },
```

`Fallback` needs exactly one of `FallbackBelow` and `FallbackWhen`; anything else
is a startup error.

## Work that runs only while a page is shown

A page's `Session` works like a view's: it is called when the page becomes the
one on screen and returns the function to call when it stops being.

```go
{ID: "diag", Title: "Diagnostics", Session: func(c *Ctx) func() {
	backend.WantDetail(true)
	return func() { backend.WantDetail(false) }
}},
```

The session ends when the user moves to another page or opens a view over the
page, and a new one starts when they come back. A pop-up over the page does not
end it. The page shown at start begins its session when the dashboard starts,
unless `Config.StartView` covers it. Like a view's, the session is not ended
when the dashboard quits.

## Modals

Ready-made in [`modal`](../modal/): `Edit` (with `Validate`, `Submit` or a
background `Save`), `Confirm`, `Typed`, `Notice`, `Choice` (with `OnSelect` or a
background `Save`), `Slider`.

```go
c.OpenModal(&modal.Confirm[dashboard.State]{
	Title: "Delete?", Lines: []string{"This cannot be undone."}, Accept: "Delete",
	OnAccept: func(c *dashboard.Ctx) tea.Cmd { ... },
})
```

`OnSaved(c, message)` of an `Edit` or a `Choice` runs, with the pop-up closed, after a
background `Save` succeeded, and returns the next command: restart a server with the
new setting, say. `Choice` takes a `Badge` for the top border, an `Intro` for live
lines above the list, `Rows` (instead of `Items`) to recompute the entries on every
frame, and `FooterSelect` / `FooterCancel` to reword the footer.

### What every key does

"Out" closes the pop-up, or goes back to the one it was opened over.

| | Esc | b, q | Enter | Space |
| --- | --- | --- | --- | --- |
| `Confirm`, `Slider` | out | out | accepts, closes all | nothing |
| `Confirm` with `Accept: "Back"` | out | out | out | nothing |
| `Typed` | out | types | accepts, closes all | types |
| `Choice` | out | out | accepts, closes all | the same as Enter |
| `Edit` | out | types | accepts, closes all | types |
| `Notice` | out | out | out | out |
| `Notice` with `Keys` or `OnClose` | out, then `OnClose` | the same | nothing | nothing |
| any of them as a question | back to what it was asked over | the same | closes the question only, then goes on | as above |

- These are the default keys. With `Config.Keys` the keys bound to Back, Select, Up,
  Down, Left, Right, Home and End do in a pop-up what they do elsewhere, and its last
  line names them.
- Some keys never change. Esc leads out of every pop-up, whatever it is bound to.
  Enter accepts, a digit jumps in a `Choice`, and `y` and `n` answer a `Confirm`. In a
  text field a key that types or edits does just that, even when it is bound to Back.
  Select does not accept a `Confirm` or a `Slider`: that takes a deliberate Enter.
- A pop-up with a `Save` stays open while it saves, and closes all once it has saved.
- **Esc during a save** tells the save to stop, by its `ctx`, and waits. When it
  stopped, the text is still there. When it finished after all, that is a save like any
  other: the pop-up closes and `OnSaved` runs. A second Esc leaves at once; the footer
  then says how the save ended. When it ended well `OnSaved` runs all the same, as it does
  when another pop-up has taken the editor's place meanwhile.
- Enter on an empty `Edit` or a `Typed` with an `OnEmpty` accepts nothing, so it goes
  back like Esc.
- **An `Edit` with `Repeat`** asks twice: the first Enter leads to "Type it once more", and
  Esc there goes back to the first time, with its text. When the two differ both are typed
  again. Once they were the same, a "no" or a failed save does not ask for it again.

### Pasting

What the user pastes with the terminal's own key goes into the field of an `Edit` or a
`Typed`, at the cursor, and into the search of a `DirBrowser`. Anywhere else a paste does
nothing, and nowhere is it taken as keys: it cannot accept, cancel or choose.

- It becomes one line. A line break at its end is dropped, one inside is a space, and
  characters that nobody can see are left out.
- When it does not fit the `Limit`, the pop-up says how much of it did. A `Secret` also
  says when there was something in it that cannot be seen.
- Ctrl+V in a field reads the clipboard of the computer the program runs on, which over
  ssh is not the user's. It needs `wl-clipboard`, `xclip` or `xsel` on Linux; the footer
  says so when there is none.
- A terminal that does not mark a paste as one ("bracketed paste") sends it as typed keys,
  and a line break in it is Enter. Nearly all of them do mark it.

### Pop-ups over pop-ups

`c.OpenModal` replaces what is open. `c.PushModal` opens over it: the pop-up beneath
keeps its text, its highlighted entry and its place, and Esc comes back to it.

- **The steps of a flow** are pushed from the callback for Enter (`OnSelect`, `Submit`,
  `OnAccept`...). The pop-up has closed by then, but Esc in the next one still comes
  back to it. Accepting the last step closes them all. Once `OnAccept` has started the
  work, use `OpenModal`: Esc would come back to the question, and Enter would do it again.
- After a save it is over: what `OnSaved` opens does not lead back to the editor.
- `c.PopModal()` goes back one: call it in `OnSaved` or `OnDone` to return to the list
  the pop-up was opened from. `c.CloseModal()` closes them all.
- **A task that ends while the user is typing** (a `Hook`, or the function after a
  `RunTask`) should use `PushModal`, not `OpenModal`, which takes the text away. When
  the news can wait, do nothing while `c.ModalDepth() > 0`.
- A result is offered to the pop-up on top, then to those beneath it. An editor whose
  save ends under another pop-up shows its error or closes; the other one stays. The
  pop-up that started the task comes first, and gets the result also when it has been
  closed.
- **No key answers a pop-up that the user has not seen.** The key that opened it does
  nothing in it for 0.7 seconds, or while it is held down; any other key pressed in it ends
  that. One that a task opens at its end takes only Esc when the user was typing, until they
  have paused for a second. The footer says so when a key is not taken. A test
  whose clock stands still never meets the first; `d.Advance(time.Second)` is the pause.
- A row whose `Run` opens or pushes a pop-up is not held by its tasks. A question does
  not free its row.

### Questions

A question is a pop-up with no callback of its own for Enter: a `Confirm` with no
`OnAccept`, a `Typed` with no `OnConfirm`. Give it to an `Ask`: of an option or a
shortcut before its `Run`, of an `Edit` or a `Choice` before its value is saved, of a
notice's key. Or ask in the middle of something with `c.Ask(question, yes)`.

```go
&modal.Edit[dashboard.State]{
	Title: "Listen on",
	Ask: func(c *dashboard.Ctx, addr string) dashboard.Modal {
		if strings.HasPrefix(addr, "127.") {
			return nil // nothing to ask
		}
		return &modal.Confirm[dashboard.State]{Title: "Let other machines in?", Accept: "Yes"}
	},
	Save: c.State().SetAddress,
}
```

"No" comes back to the editor with what was typed. After "yes" the editor saves, and an
error is shown in it, beside the text.

### Live pop-ups

A `Notice` with a `Content` function shows live state. `Keys` gives it keys of its own,
`OnClose` runs when the user closes it, and `Tail` keeps it at its last line until the
user scrolls up.

```go
&modal.Notice[dashboard.State]{
	Tail:    true,
	Content: func(c *dashboard.Ctx, inner int) (string, string, []string) { return "Backup", "", c.State().BackupLog },
	Keys: func(c *dashboard.Ctx) []dashboard.Shortcut {
		if !c.State().BackingUp {
			return nil
		}
		return []dashboard.Shortcut{{Key: "x", Label: "Stop", Tone: dashygotui.ToneDanger, Do: func(c *dashboard.Ctx) { c.StopTask("backup") }}}
	},
}
```

- `Keys` is asked on every frame and key press, so a key can come and go. The bottom
  border names those with a `Label`; on a narrow terminal their words go first.
- A key leaves the notice open. Its `Ask` and its `Modal` open over the notice; `Opens`
  closes it, runs `OnClose` and opens the view.
- Esc, the keys bound to moving and the force-quit keys keep their meaning, so they
  cannot be among `Keys`. `b`, `q`, Enter and Space can.
- What the pop-up shows belongs in `State` or `dashygotui.Local`, not in the pop-up, when
  the user should be able to leave it and find it again.

### A pop-up of your own

It implements `Modal[S]` (`HandleKey`, `Render`). Its state lives in the modal value,
never in a package variable. Return only the box from `Render`; the dashboard centres
and clips it.

- Close it with `c.PopModal()` on Esc and with `c.CloseModal()` when the work is done.
  One that only knows `CloseModal` still works, but closes those beneath it too.
- As a question it calls `c.Accept()` when the user says yes.
- `ScrollableModal` (`ScrollMax`) scrolls it with the movement keys, and `ResultModal`
  (`OnResult`) lets it take the result of its own tasks.
- `PasteModal` (`HandlePaste`) gives it what the user pastes, as it was copied. With a
  `textinput` of your own: `m.input, cmd = m.input.Update(tea.PasteMsg{Content: text})`.

## Keys

Three kinds of key, from narrow to wide:

| | Use it for | Where it works |
| --- | --- | --- |
| a number | jumping to a row | every page (typed digits, then Enter); in a window, only that window's rows |
| a `Hotkey` in the map | running one row directly | every page; in a window, only that window's rows |
| a `Shortcut` | anything that is not a menu row | its `Scope` |

A **shortcut** has a `Scope`. `ScopePages` (the default) works on the dashboard
pages only. `ScopeEverywhere` works on pages, in views and over pop-ups, and
comes before everything else, including the force-quit keys. That makes it the
right scope for a "stop everything" key:

```go
var stopShortcut = dashygotui.Shortcut[dashboard.State]{
	Key: "ctrl+q", Label: "Stop", Scope: dashygotui.ScopeEverywhere,
	Ask: func(*dashboard.Ctx) dashboard.Modal { return &modal.Confirm[dashboard.State]{Title: "Stop?", Accept: "Stop"} },
	Run: func(c *dashboard.Ctx) tea.Cmd { return c.Quit("stop", "Stopped.") },
}
```

Its `Ask` or `Modal` opens over an open pop-up, which keeps what was typed into it.
Pressed again while that is up, the key does nothing. A shortcut with only a `Run` or
`Do` is called every time.

A shortcut's footer hint can be worded and coloured: `Display: "Ctrl+Q"` writes
the key as people say it, and `Tone` (`ToneDanger`, `ToneWarn`, `ToneInfo`,
`ToneGood`, `ToneMuted`) draws the whole hint in a colour the theme chooses, so it
follows the palette. A `Hotkey`'s `Display` and `Tone` do the same for the `(key)`
shown after a row's label.

A shortcut may use any key Bubble Tea reports (`ctrl+r`, `f5`, `d`), except a
navigation key or a digit. Only an `ScopeEverywhere` shortcut may take over the
force-quit keys (`ctrl+q`, `ctrl+c`); if you do, keep a way out.

To keep the default quit but intercept it, set `Config.OnForceQuit` (for
instance to open a "Stop and exit?" confirmation, with `c.PushModal`, so that what the user
is typing stays). Rebind the built-in keys with
`Config.Keys`; the tab bar, the footer and the ready-made pop-ups then show the
keys you bound. To flash a footer hint when a key nothing handles is pressed, set
`Config.OnUnboundKey`. On a view or subpage, `q` backs out like Esc; it only
quits from a dashboard tab page. While the terminal is too small to draw the
dashboard, `q` and the force-quit keys quit from anywhere (without calling
`OnForceQuit`, whose pop-up nobody could see) and no other key does anything.

## Logs

A full-screen UI cannot share the terminal with the standard logger. Capture it
in a [`logs.Buffer`](../logs/) before the dashboard starts, and declare the log
view:

In `dashboard.go`:

```go
var Logs = logs.NewBuffer(2000)
```

In `main.go`:

```go
restore := dashboard.Logs.Divert(log.Default())
defer restore()
```

In the map, as a row:

```go
dashboard.Hotkey{Key: "g", Item: stdaddons.LogView[dashboard.State]{Buffer: dashboard.Logs}}
```

Entries can carry a **category**, and the view then shows tabs along the top.
File a logger's output under one with `buf.In("net")`, which gives an
`io.Writer`, a `Divert` and an slog `Handler`, and give the view its tabs:

```go
var NetLog = slog.New(Logs.In("net").Handler(nil)) // in dashboard.go

stdaddons.LogView[dashboard.State]{ // a row in the map
	Buffer:      dashboard.Logs,
	Categories:  []string{"net", "disk"}, // tabs always shown, in this order
	CategoryKey: "c",                     // c: next tab, C: previous (wraps)
}
```

The strip reads `All  [net]  disk (2)  auth`: exactly one tab, the selected one,
is in brackets and highlighted; a tab you are not on counts the entries that
arrived since you left it. Categories nobody declared get their tab when their
first entry arrives. Each tab keeps its own scroll position, and `f` filters by
level inside it. The developer chooses the key: without `CategoryKey` the tabs
are shown but cannot be switched. Entries added without a category are in
`General`.

The view shows the **newest entry on top**. Scroll with the arrows (or `j`/`k`),
PgUp/PgDn; **Home** returns to the live top and **End** jumps to the oldest.
Scrolled away from the top, the view holds the line you are reading while new
entries arrive, and the badge counts how many are newer. **f** cycles the
minimum level. Both the standard `log` package and `log/slog`
(`buf.Handler(nil)`) are captured; a leading `[ERROR]`, `WARN:` or slog's
`level=` sets the level. Control characters in log text are replaced, so a
message can never move the cursor or restyle the screen.

## Display mode (TTY)

Some terminals, notably the **Linux console**, have a small font and no
rounded corners, `●`, `✓` or Braille. The dashboard has a second symbol set for
them, [`theme.TTYGlyphs`](../theme/glyphs.go): ASCII plus straight line-drawing,
shade-block graphs and the 16-colour palette.

- `Config.Glyphs` is `GlyphsAuto` by default: the TTY set when `TERM=linux` (or
  `DASHYGOTUI_TTY=1`), Unicode otherwise. `GlyphsUnicode` and `GlyphsTTY` force
  one.
- `Config.DetectTTY` replaces the detection when the application can tell better
  (for instance by asking the operating system whether the terminal is a virtual
  console). A forced `GlyphsUnicode` or `GlyphsTTY` still wins over it.
- The user's choice, made in the `stdaddons.DisplayPicker`, is saved and wins
  over detection. `c.TTY()` tells an addon which set is in use.
- **Never hard-code a symbol in an addon.** Use the theme: `th.G.Bullet`,
  `th.G.Up`, `th.G.Down`, `th.G.Check`, `th.G.Cross`, `th.G.Pointer`,
  `th.G.Ellipsis`, `th.G.MeterFill`... and prefer plain ASCII in your own text
  (`...`, not `…`). The charts, panels and modals already do.

## Themes and backgrounds

Every built-in palette except the 16-colour console one sets a `Background` and
`Foreground` (`#RRGGBB`), the default included, so the app has a background out
of the box. The dashboard asks the terminal to use them, so the whole screen
matches the theme, and Bubble Tea restores the terminal's own colours on exit.
Add your own palettes with `Config.Palettes`; leave `Background` empty to keep
the terminal's colour.

**The developer** picks the starting mode with `Config.Background`; **the user**
can change it any time (saved, and it wins over the config):

| Mode | What it does | Transparent terminal |
| --- | --- | --- |
| `BackgroundTerminal` (default) | asks the terminal to use the palette's colours | usually stays transparent |
| `BackgroundPaint` | does that, and also paints every cell, for terminals that ignore the request | opaque |
| `BackgroundOff` (`BackgroundTransparent`) | never touches the terminal's colours | always transparent |

Place the pickers in the map as rows:

```go
stdaddons.BackgroundPicker[dashboard.State]{},   // choose a mode, with live preview
stdaddons.TransparencyToggle[dashboard.State]{}, // a one-key transparent on/off
```

`TransparencyToggle` flips between Off and the mode that was in use before, and
always agrees with `BackgroundPicker` because they change the same setting. If you see no
background at all, try Paint: some terminals, and multiplexers such as tmux, do
not pass the colour request through.

**Transparent terminals.** Alacritty applies its `window.opacity` to the default
background, which `BackgroundTerminal` changes, so a transparent window should
stay transparent. Cells with an explicit colour, which Paint writes, stay opaque
unless Alacritty's `colors.transparent_background_colors` is on. For a terminal
that is always see-through, use `BackgroundTransparent`. Nothing is applied in
TTY mode.

## Waveforms

[`chart`](../chart/) draws a series of values several ways. All take the values
oldest to newest (right-aligned, newest at the right), a `scale` that fills the
full height, and fall back to ASCII in TTY mode.

| | Draws | Use it for |
| --- | --- | --- |
| `Sparkline` | one row of eighth-blocks | a trend beside a label |
| `HeatStrip` | one row, colour carries the value | many series stacked |
| `BarGraph` | vertical bars, eighth-block tops | a spectrum or histogram |
| `LineTrace` | a thin Braille line | an oscilloscope-style trace |
| `DualWave` | two streams mirrored on an axis | download over upload |
| `Braille` | a filled Braille area | a compact traffic graph |

Feed them from a history kept with `dashygotui.Local` and filled by the widget's
`Tick` (see `waves_widget.go` and `network_widget.go` in the demo). `chart.WaveScaler` keeps the scale steady with
hysteresis; `chart.Resample` maps timestamped samples onto columns.

## Things to be done in order

Setting a machine up is a list: choose this, install that, start it. `steps.List`, in the
package [`steps`](../steps/), places the rows of such a list in a panel, and a window that
leads the user through them. It is a function in the map, once, and used for the rows, the
window and the badge. As a variable in a feature file it would use other features, which only
the map does (rule A3 says so). `dashygotui new steps setup` writes one:

```go
// setup_map.go
func setupPage() dashboard.Page {
	return dashboard.Page{Title: "Setup", Badge: setupSteps().Badge, Panels: []dashboard.Panel{
		{Title: "Start Here", Items: []dashboard.Addon{setupOpt}},
		{Title: "The Steps", Items: []dashboard.Addon{setupSteps()}},
	}}
}

func setupSteps() dashboard.Steps { // Steps = steps.List[State]
	return dashboard.Steps{ID: "setup", Title: "Set Up", Next: setupNext, Items: []dashboard.Addon{
		passwordSetting, folderPick, toolsJob, serverJob, accessPage(),
	}}
}
```

```go
// setup_opt.go
var setupOpt = dashboard.Option{Label: "Lead Me Through It", Opens: "setup"}

func setupNext(s dashboard.State) []string { return []string{"Everything runs. Open:", "", "  " + s.Address} }
```

**What can be a step.** The window asks each step's `Status` how it stands, and shows its
`Help`:

| A step is | In the window |
| --- | --- |
| a `stdaddons.Job` | the window does its work, in view. Its `Changes` are read before starting |
| any row with a `Status` that shows something when it is opened: a pop-up, a question (`Ask`), a setting with an editor or a choice, a `DirBrowser`, a view, a page | it asks the user: it is opened when its turn comes |
| any row with a `Status` that does something at once: a `Toggle`, an option with a `Do` or `Run` and no `Ask` | the user does it: the list stops there, says so, and waits for Enter on it. Once it is done, Enter does nothing |

The label of a step says what to do: "Name the Server". For a setting, return a message from
`Save` then, such as "The server is called attic." Without one the footer says "Name the Server
saved."

So the list does nothing on its own but the work of jobs, which the user has read about on
the first line. To have a step asked about rather than pressed, give the option an `Ask`.

| `Status` says | The step |
| --- | --- |
| `ToneGood` | is done |
| `ToneDanger`, `ToneWarn` | is left to do |
| `ToneMuted` | is optional: left out unless the user includes it |
| `ToneInfo`, `ToneDefault`, with a text | is only a value, such as the name of a branch: nothing is left to do |
| the zero `Status` | is left to do, and shown as "not known yet" |

A job without a `Status` is done when it has run, until the program ends.

**What the user can do.** The first line stands for everything that is left, the others for
one step each:

| Key | On the first line | On a step |
| --- | --- | --- |
| Enter | does everything that is left | does or opens that one |
| Space | says how to leave a step out | leaves it out, or includes it |
| x | stops what is under way | the same |
| o | | shows all that the job wrote, in its pop-up: y copies it there |
| y | copies what to do next, when all is done | |
| PgUp, PgDn | scroll the text beside or below the list | the same |
| Esc, b, q | leave; the work goes on | the same |

What the user has said with Space holds until the step is done. If it is undone later, it
is a step like the others again, so that a check-up does not miss it.

**How a run goes.**

- Rights are asked for once, at the start, so that the user can walk away. A job whose turn
  comes when they have run out asks again. If they are refused at the start, nothing begins.
- A step is done when its `Status` says so, not when its `Work` returned. The status has ten
  seconds to follow; after that the step has failed, with the words of the status. The list
  moves on with the refresh, so give a setup an `Interval` of a second or so.
- A failure ends the run. The window shows the error and the last lines the step wrote.
  Enter tries again and goes on with the rest. If the user was somewhere else, the job's own
  row says why as well, before it does the work again.
- When the user is in another window or pop-up, nothing opens and nothing moves: the footer
  and `Badge` ("3/7 ready, 1 failed", "3/7 ready, needs you") say it.
- Once a step that asked the user is done, the run goes on wherever they are by then, as soon
  as no pop-up is open and they have left the page or view that the step opened.
- The numbers count what is done and what will be. A step that is left out is in neither, so
  a list begins at "0/6 ready" and ends at "6/6 ready".
- Nothing is saved. After a restart each step says how it stands, and what is done is done.
  So `Work` must be able to run twice: after a failure in the middle it does.

**The first thing a new user sees** is set where the configuration is made, in
`dashboard.Config`. It is before the first poll, so ask the application itself:

```go
cfg := dashygotui.Config[State]{...}
if !srv.IsSetUp() { // the service that State carries
	cfg.StartView = []string{"setup"}
}
return cfg
```

**Later the same list is a check-up.** Its statuses come from `Poll`, so a server that has
stopped is a step that is left to do, and Enter mends it. Keep the row that opens the window,
or give it a hotkey. For checks that are of no use in a setup, write a second list.

**Where the library stops.** It knows order, state, questions, output, stopping and trying
again. It does not know packages, files, templates, operating systems, undo, variables, other
machines, two steps at a time, or which step needs which. The test for a wish is: *does the
library have to know what the step does?* Then it belongs to the application. A step is a Go
function, a method of `State`, and the library never looks inside. A step that comes too
early returns an error that says so, and one that must be undone has a row of its own for that.

## Ready-made addons

[`stdaddons`](../stdaddons/) provides a theme picker, the four spacing sliders, a
refresh-rate picker, a display-mode picker, the background and transparency
switches, the log view, the settings above and `Job`. Each is placed in the map as a row,
directly; a hotkey is the map's, as for any row:

```go
dashboard.Hotkey{Key: "m", Item: stdaddons.ThemePicker[dashboard.State]{}},
```

## Rules an addon must follow

They are in [APP-RULES.md](APP-RULES.md), numbered, with the check that enforces each
(`dashygotui check`). In short: one file and its line in the map, no edits
elsewhere; the `<name>_<kind>.go` name; nothing of a sibling feature or of the
application but the `dashboard` package's types; every feature placed once; no
package-level or `init`-captured mutable state (use `Local`); no goroutines (use
`RunTask`); theme glyphs and plain ASCII.

## Testing an addon

Drive the whole dashboard with [`dashtest`](../dashtest/): a fake clock and fake
timers, so a test never sleeps.

```go
func TestStorage(t *testing.T) {
	d := dashtest.New(t, dashboard.Config(store.NewMemory(), addons.Map()), 140, 40)
	d.Type("10")        // jump to [10]
	d.Press("enter")    // open it
	d.Type("75")
	d.Press("enter")
	d.RequireContains("Storage limit set to 75 GB.")
	d.Tick()            // fire timers: refresh ticks, scheduled polls
}
```

A command run with `c.Exec` is never started under `dashtest`: the driver records it
and waits. `d.Execs()` lists the waiting commands as command lines, and
`d.FinishExec(err)` ends the oldest one as if it had exited with `err` (nil for
success), so the addon receives its `TaskResult` as it would in a terminal:

```go
d.Press("e")                          // edit the notes in the user's editor
if got := d.Execs(); len(got) != 1 || got[0] != "vi notes.txt" {
	t.Fatalf("Execs = %q", got)
}
d.FinishExec(nil)                     // the editor exited cleanly
d.RequireContains("Notes saved.")
```

The command of a `RunFirst` waits in the same way: `d.FinishExec(nil)` lets the task go on,
and an error refuses it.

A task runs on the test's own goroutine, inside the `Press` that starts it, and is over
when that returns. To see the dashboard while it runs, let the fake that does the work
look. It may use the same driver:

```go
fake.BackUp = func(ctx context.Context) (string, error) {
	fmt.Fprintln(logs.TaskOutput(ctx), "copying photos")
	logs.TaskOutput(ctx).Progress(1, 4)
	d.RequireContains("copying photos", "[25%]")
	d.Press("x") // the key that stops it
	return "", ctx.Err()
}
d.Press("a")
d.RequireContains("stopped before it was done")
```

A test that changes the application's data itself calls `d.Tick()` before it reads the
screen: a setting's badge and the body of a scrolling view may be kept until then.

Match menu rows with a whitespace-tolerant pattern such as `\[10\]\s+Storage`:
the number column widens when another addon adds a longer number, and your test
must not break because someone added a file.

An addon's own state (`dashygotui.Local`) belongs to the dashboard a test builds, so
tests do not inherit each other's counters or histories and can run in any order
(`make race` shuffles them). The application's shared pieces, such as a log buffer
the application owns, are still process-wide: clear them when a test needs a known
start.

Add one `dashtest.Audit(t, cfg)` test per application: it draws every page and view at
ten terminal sizes (exact frames, no panic) and in TTY mode (only console-safe
characters). `new app` writes it. With `dashtest.WalkOptions()` it opens every option
too, which runs the real actions: use that only where all of them may run in a test.
