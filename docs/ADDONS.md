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
| a panel that shows something | `<name>_widget.go` | a `Widget` | as a panel: `{Widget: x}` |
| a list of things in columns (`new table`) | `<name>_view.go`, or `_widget.go` for a panel | a `View` or a `Widget` with a [`Table`](#tables) | as a view or a widget |
| a full-screen view | `<name>_view.go` | a `View` | in a panel's `Items` (the row opens it), or `Map.Views` |
| a window: panels opened from a row | `<name>_subpage.go` | the `Option` that opens it (no action, no hotkey), and its `Session` and `Badge` | a `Page` with that `Row`, in a panel's `Items`, with its `Panels` |
| a row (a setting or a job too), widget, view (or table) or pop-up inside a window | `<subpage>_<name>_subopt.go`, `_subwidget.go`, `_subview.go`, `_submodal.go` | as its plain kind | inside its subpage's window, and nowhere else |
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
  `Layout`, in order; a panel is one widget or a list of rows. There may be more of
  them than fit, see [Pages with many panels](#pages-with-many-panels).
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
- `Help` says what the row is for, in a sentence or two. See "Help for the user".
- `ID` is the name other features use for the row. See "One row names another".
- Its number and its hotkey are the map's (`dashboard.Hotkey{Key: "s", Item:
  storageOpt}`). A hotkey may not be one of the [keys that are taken](#keys), a digit, or the same as a
  shortcut or another row's hotkey; a clash is a startup error naming both places.

## Help for the user

`Option.Help` is one or two sentences for somebody who has never seen the application:

```go
var networkSubpage = dashboard.Option{
	Label: "Local Network Access",
	Help:  "Lets phones and computers in your home open your cloud. Nobody from outside gets in with this.",
}
```

Say what it does **for the person**, not how it is done, and what they may be afraid of.

| Not | But |
| --- | --- |
| Adds a firewall rule for TCP 8080. | Lets phones and computers in your home open your cloud. |
| Runs the backup job. | Copies your photos to the other disk. You can go on working meanwhile. |
| Network settings. | Who can open your cloud, and at which address. |

- Do not say the label again, nor how the row stands: the `Status` does.
- Put what matters most into the first sentence. Where there is no room for all of the text,
  it stands alone.
- Do not write which key opens the row, or what is in the window. The library says that.

The text is shown

- **below the rows** of the panel while the row is highlighted: whole, or its first sentence, or
  not at all, but never cut off in the middle. It takes only rows that are empty, so nothing
  moves for it, and a small terminal does not show it;
- **on the help screen**, always whole;
- in the search, for the entry that is highlighted, and the search finds the row by it;
- in the window of a list of steps.

`Page.Help` does the same for a page. That of a window defaults to the `Help` of its row. A
setting, a `Job` and a `DirBrowser` have a `Help` too. The rows that are the same in every
application, such as `ThemePicker` and `LogView`, say by themselves what they are for.

**The help screen** opens with `?` or F1, on a page, in a window and in a view. It says what
the page is for, then all about the highlighted row (its whole name, how it stands, its `Help`,
and what Enter does with it), and then every key that works there: the hotkeys and shortcuts
of the application, and the library's. There is nothing to write for it but the `Help` texts
and, for a view with `Keys`, its `Hints`. No key in it acts on what is behind it. A pop-up has
no help: it says itself what it is about and which keys it has.

**The search** opens with `/`, in the same places and from the help screen. It lists everything
in the map: the tabs, the rows on them and in every window, and the panels that are only read,
each with the place where it is. There is nothing to write for it. What is typed is looked for in
the name, the number, the hotkey, the place and the `Help`, whatever the order of the words, the
case and the accents, and what is called so comes first: "phones" finds the row above by its
`Help`. Enter goes to the row and never opens it: the window it is in opens, and Esc leads back
to where the user was. So a `Label` should have the word in it that people look for.

- A row on a page that shows its `Fallback` is not listed, for it is not there. Two rows that
  open the same view or window are one entry.
- A view in `Map.Views` is listed when a `Shortcut` opens it or `Config.StartView` names it. One
  that only your code opens is not: it may need something that is done before. Nor is any other
  `Shortcut`: the help screen names it.

If the application has `?` or `/` for something else, that keeps the key; see "Keys".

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
question, shows the spinner, and does not run twice. It works from a pop-up, a `then` function, a
hook, and from a row, which is busy with it then and shows the same: that is how a feature gets
[a second one](COOKBOOK.md#a-row-in-two-places).
Do not ask before it. With the ID of a tab or a view it goes there.

**Where there is no Context**, in a `Status` and in the message or the error that a task or a `Save`
returns, write `{row:restart}`. The dashboard puts the name there, so a package that knows nothing of
the dashboard can send the user to a row:

```go
var ErrOldPassword = errors.New("the server still has the old password: {row:restart}")
```

What a message says stays as it was said, also in the list that `!` opens. A `Help`, the texts of a
pop-up and the `Status` of a table's column are drawn as they are written.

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
4. The footer shows the message that `Save` returned, or else the label with the new value:
   "Port: 8080.", "Debug Log: on.", and for a `Text` "Address: saved." Then `OnChange` runs,
   once, with the new value.

What the row shows:

- **A `Status`**, if there is one, and otherwise the value: the `Label` of a `Pick`'s item,
  `[not set]` for an empty one. With `Rows` it is the saved value itself, because the
  choices are known only while the pop-up is open.
- **A `Warn`** beside the value, while it returns some words: `[ON ✓] [! restart to use it]`. It is for
  what is saved and not in use yet. A `Status` can say that itself, so a setting has one or the other.
- **After a change, the new value** in the next frame. With a `Get` that is the one that
  was saved, until a poll that began after the save is in: from then on it is what `Get`
  says, also where the application has made something else of it. A `Status` is read from
  the state, so it follows with that poll. So does `c.State()` in `OnChange`: use the value
  that it is given.
- **A value changed by something other than the row** shows by the next tick from the
  `Store`, which is read at most once per tick, and by the next poll from a `Get`. An editor
  that is open shows it as well, and has it in its field until the user presses a key: Enter
  alone never puts an older value back.
- **A `Secret`** never. The badge says `[set]`, the editor starts empty, and where the
  application names the value in a message or an error, `***` stands there: from `Save`, from
  `OnChange`, from a task or the poll, before and after it is changed. Of one with fewer than four
  characters the whole word reads `***`, since it may be a part of any word. Of one with several lines,
  such as a key, each line of four characters or more reads `***` by itself too. The same goes for what
  a task writes to its output, where the library shows or copies that. A script, and a view of your own
  that draws the `Output`, have it as it was written, so better do not write one there.

Hidden is not encrypted. A `Secret` with a `Key` is written to the settings file as it was
typed; the file can be read by its owner only (mode 0600), and by whatever backs it up. Give a
password or a token a `Save` instead, which puts it where it belongs: a hash, the system's
keyring, the service that it is for.

A `Pick` with an `Own` takes any text for the user's own value. Its `Validate` checks what is
typed, as that of a `Text` does, wherever the value is kept. The error is shown beside the text.

A setting that makes no sense is a startup error naming its place in the map, like any
other mistake: neither a `Key` nor a `Save`, a `Key` with a `Get` or a `Save`, one of those
two without the other (a `Secret` needs no `Get`), a `Default` with a `Get`, an empty
number range, a `Warn` with a `Status`, a `Pick` with no items or with two of the same label or value, a `Key`
starting with `dashygotui.`, which the library keeps for its own settings, a `Validate` of a
`Pick` with no `Own`.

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
rows they leave. A widget does not scroll: when it returns more rows than fit, its border
says `rows 1-4 of 9`, so put what matters first. The map places the widget as a panel,
`{Widget: cpuWidget}`, among the page's other panels in the order written.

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

## Tables

A list of things (users, builds, backups) is a `Table`: of a `View`, a full screen, or of a
`Widget`, a panel of a page. `dashygotui new table backups` writes one.

```go
var backupsView = dashboard.View{
	ID: "backups", Title: "Backups",
	Table: dashboard.Table[dashboard.Backup]{
		Rows: func(s dashboard.State) []dashboard.Backup { return s.Backups },
		Key:  func(b dashboard.Backup) string { return b.ID },
		Columns: []dashygotui.Column[dashboard.Backup]{
			{Title: "Made", Text: func(b dashboard.Backup) string { return b.Made.Format("2006-01-02 15:04") }},
			{Title: "Result", Status: dashboard.Backup.Result}, // a method: func (b Backup) Result() dashygotui.Status
			{Title: "Size", Right: true, Text: func(b dashboard.Backup) string { return b.Size }},
			{Title: "Reason", Text: func(b dashboard.Backup) string { return b.Reason }},
		},
		Empty: "No backups yet.",
		Keys: func(_ *dashboard.Ctx, b dashboard.Backup) []dashboard.Shortcut {
			return []dashboard.Shortcut{{Key: "x", Label: "Delete", Tone: dashygotui.ToneDanger, Ask: ..., Run: ...}}
		},
	},
}
```

`dashboard.Table` is a short name like the others, but for a list of anything:
`type Table[R any] = dashygotui.Table[State, R]`.

- **Rows** are read from the state, in the order they are shown in. The function runs after
  every key press and message, so return a list that is there already. Sort in `Poll`. It runs
  before the first poll too, with `Config.Initial`: a state that is a pointer may be nil then.
- **Key** is what tells a thing from all others for as long as it exists. The cursor stays on
  its thing by it, whatever comes and goes above and below. When two things have the same
  `Key`, the user can look at them, but nothing can be done with either.
- **Columns** fit the width by themselves, so put the most important first: the first one names
  the thing. Where there is no room the last are left out, whole, and the header says how many,
  `+2`. A text is cut short to make room, and so is a long `Status`, but its mark and its first
  words stay. A column that is `Right`, for numbers, is never cut. A column does not become
  narrower again while the list is on screen, only when the user comes back to it.
- **Enter opens a thing**: a pop-up with every column, those without room too, and texts to
  their end. It shows the thing as it is now.
- **Keys** are what can be done with it, in that pop-up, where no hotkey of the page reaches.
  The function is called with the context and the thing as they are now, so leave out what makes
  no sense: no "Stop" for what is not running, no "Remove" for the last one in `c.State()`. One
  that the user would miss opens a [`Notice` that says why not](COOKBOOK.md#do-something-with-a-thing-in-a-list).
  An `Ask` is put first. When the answer comes and the thing has gone, or its key means something
  else by then, nothing is done and the footer says so. While a task that a key has started is
  running, the key does not start it again in that table. Who leaves meanwhile
  [is asked](#leaving-while-something-runs), about "Delete" and the name of the thing.
- **A thing that goes** leaves its row under the cursor, crossed out, until the user moves on, so
  that no key ever means the next one. A list that nobody has moved in shows its first row
  instead: with the newest on top, that is the newest.
- **`Opened`** leaves a column to that pop-up, when the table needs the room for the others.
- **`/` finds** in a view that is a table, in all columns, as in a [`Choice`](#long-lists). Esc
  shows all again, and then leads back. In a panel the key is not the table's.
- **In a panel** the table takes the focus like a list of rows. With `Fields` it stands below
  them. Its panel is as high as its list, or `MinHeight`, and has no neighbour that would leave it
  less than 60 columns.

A value may come from anywhere: escape sequences are taken out of it, and marks that turn the
direction of the text, and a line break is a space in the table. A number that changes its unit, "9.8 MB" and "1.2 GB", is easier to compare when all
have the same.

## The Context

Every callback receives a `*Context[S]`. It is valid **only during that
callback**: do not keep it or use it from another goroutine.

| Need | Use |
| --- | --- |
| the data | `c.State()`, `c.Ready()`, `c.Err()` |
| colours | `c.Theme()` (pass to `panel`, `chart`) |
| a [footer message](#what-the-footer-says) | `c.Flash`, `c.FlashError`, `c.FlashResult(msg, err)` |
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

### What the footer says

`c.Flash` is for something to know, `c.FlashResult` for what was done or why not, and
`c.FlashError` for what went wrong. Each is gone after a few seconds, but not lost: `!` opens a
list of what was said, the newest first, where the highlighted message is shown whole and `y`
copies it. One that is cut off there says so where it has room: `[!] Read all`. You do nothing for
that. So:

- **Say what it is about.** The next morning "Backup failed: the disk is full" helps, and "exit
  status 1" does not. The library puts the label of the row or the job before an error or a result
  that does not name it.
- **An error that nobody has seen stays in the footer** as `[!] 1 error`, until somebody opens the
  list. It has been seen when it could be read for a second and then a key was pressed: while it
  was there, or within half a minute when it was the answer to a key, or in a pop-up that came
  with it. Use `c.Flash` for what needs nobody.
- **The same message again is counted**, "(5 times since 09:12:01)". One that follows at once and
  has all the words of the one before it takes its place, so a function after a task may say the
  error once more with more words. `c.Flash("")` right after an error says that it can be read
  somewhere else.
- **What is not kept:** the pending message of a task, and what the library says about a key.
- The list is in memory only: the newest 50 errors and 50 others, 2000 bytes of each. It is gone
  when the dashboard ends. What has to be found later belongs in a [log](#logs).

### Tasks

`RunTask` runs `fn` in the background and reports in the footer (`✓ text` or
`✗ error`), then refreshes the data. The text is for success only: beside an error it is
not shown. Take what the task needs **before**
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
and drops colours, every other escape sequence and the marks that turn the direction of writing. Its `Progress(done, total)` says how
far the work is, which the task's row shows as `[63%]`, and its `Step(name, next...)` which part of
it is under way and what comes after that. `c.Task(tag)` returns when the task began and ended, why
it failed, and its `Output`; ask again on every frame.

**Stopping.** `c.StopTask(tag)` cancels the `ctx` of `fn`, as quitting does. The task ends
when `fn` returns, not before, so pass `ctx` on to everything that waits. Its error is then
`dashygotui.ErrStopped`, unless it was done all the same. To stop a command together with
what it has started, see the [cookbook](COOKBOOK.md#stop-a-command-and-what-it-has-started).

**Quitting** cancels the `ctx` of every task too. `Run` then waits for those that are under
way, for a second at most and with the terminal back to normal, so that a command gets its
signal before the program ends. What needs longer than that is on its own. A user who knows of
the task is asked before that: see [below](#leaving-while-something-runs).

### Jobs

Work that takes a while should be seen and can be canceled. `stdaddons.Job` is a row that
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
the user should see to `logs.TaskOutput(ctx)`, and returns when `ctx` is cancelled.

| The row shows | when |
| --- | --- |
| `[63% 0:42]`, `[Check it 0:42]` with the step that is under way, or `[0:42]` | the work is under way, and until the state has been polled after it |
| `[! canceling]` | the user has canceled it and it has not returned yet |
| `[✗ failed]` | it failed, and `Status` does not say that all is well meanwhile |
| its `Status` | otherwise; without one `[✓ done]` or `[- canceled]`, once it has run |

| Opening the row | when |
| --- | --- |
| shows the work in its pop-up | it is under way, or failed and nobody has seen why |
| runs `WhenDone`, or says that there is nothing to do | `Status` says `ToneGood` |
| asks about the `Changes`, gets the `Rights` and starts the work | otherwise |

- **It is done when `Status` says so**, not when `Work` returned. Without a `Status` it is
  never done, and opening the row does the work each time.
- **The pop-up opens by itself** when the work takes longer than half a second. It has the steps
  that the work names with [`Step`](COOKBOOK.md#show-the-steps-of-the-work), or the `Pending`
  message, a bar that fills while it is known how far the work is and moves to and fro otherwise,
  and the last lines of what the work writes. The time for a password does not count.
- **It opens where the work was started**, wherever its row is, for whoever waits there: after a
  hotkey or `c.RunRow` from another page, in a view, and over a pop-up with a key that runs the row,
  such as that of a thing in a `Table`. Esc leads back there. It does not open for a user who has gone
  to another page or window by then, is at the keys or in a text field, or has opened another pop-up:
  the row and the footer say it. Nor does it in the window of a list of steps, which shows its jobs
  itself.
- **It stays until the user has seen how the work ended**, and Enter closes it, but not one that
  was pressed before the end came up. Work that is over sooner has no pop-up: the footer says how it
  went. A failure always opens it, unless the user is in another one.

  | Key | While the work goes on | When it is over |
  | --- | --- | --- |
  | Esc | closes it: the work goes on in the background, and Enter on the row brings the pop-up back | closes it |
  | o | shows all that the work wrote, where y copies it; o or Esc leads back | the same |
  | x | cancels the work | |
  | Enter | | closes it |
  | r, y | | after a failure or when it was canceled: does it again, copies what it wrote and why it failed |

- **`Changes`** is asked wherever the job is started from: a hotkey, `c.RunRow` and the r of
  the pop-up too. It is asked each time, with the state of that moment.
- **`Ask`** is a question of your own in place of the one that `Changes` makes: a `modal.Typed` with a
  word to type out for what cannot be undone, or a `modal.Confirm` that says it in your words. It is
  asked in the same places. See [Questions](#questions).
- **`Rights`** comes before `Work`, once: nil, a `RunFirst` with the command that asks for
  the password, or another reason why not. When the user refuses, nothing has been changed,
  so the job has not failed. Nor has one that the user canceled.
- **`OnSuccess`** is called once each time the work has succeeded, with its message, wherever
  it was started from: to [leave after an update](COOKBOOK.md#leave-after-an-update), say. It
  comes after everything else that the end of the work does. A page or view that it leads to is beneath
  the pop-up with the result; `c.CloseModal()` takes that away.
- **`MustFinish: true`** is for work that leaves something broken when it is stopped halfway.
  x is offered nowhere, the pop-up says why, `ctx` is never cancelled, and who wants to leave can
  only wait; see [below](#leaving-while-something-runs).
- **Two jobs with one `Label`** need an `ID` each; without it that is a startup error.
- **To show or stop a job elsewhere**, give it an `ID`. Its task goes by `"job."` and that:
  `c.Task("job.backup")` and `c.StopTask("job.backup")` for `ID: "backup"`.
- No `Hook` is offered the result of a job.

For work of a second or two that says nothing, an option with a `RunTask` is enough: its
row shows a spinner and the footer the result.

### Leaving while something runs

A user who quits is asked first when something is under way that they know of: a job, a list of
steps, a busy row, what a key of a [table](#tables) does with a thing, a pop-up that saves, or a
task with a message in the footer. An author does nothing for this.

| The user presses | and then |
| --- | --- |
| Enter | the dashboard closes by itself when all is done, with what comes next in a chain or a list |
| x | the work is canceled, and the dashboard closes |
| Esc, or the Back or the Quit key | they stay |
| a force-quit key again | the same as x, but not before the question could be read; it waits for what cannot be canceled. One that a `ScopeEverywhere` shortcut of yours has does nothing here, unless it was the key that asked to leave |

- Under two seconds nobody is asked. The saving of a setting is waited for, and then the
  dashboard closes.
- Once the question is there, only the user closes it. When the work ends before they have
  answered, it says so, and Enter leaves.
- All keys are the question's while it can be seen. No shortcut of yours runs, whatever its
  `Scope`, nor `OnForceQuit`.
- What fails meanwhile keeps the user here, and so does a step that needs them. The question
  says why until they have answered, or have tried it again and it has worked.
- A pop-up that comes up at the end of the work is read before the dashboard closes. A key that
  quits, pressed over it, stops nothing: it brings the question back to the front.
- Meanwhile the title of the terminal says how it goes, for a user who looks at another window:
  `13% Back Up Now - My App`, then `Done: ...` or `Failed: ...` until the next key.

What an author has to know:

- **A task with no message and no row** is the application's own affair: it is stopped, and
  nobody is asked. So a task that never ends, such as one that watches something, gets no
  message (`""`), and starts from a `Hook`, a `Session` or a pop-up, where it holds no row.
  Otherwise the user is asked about it each time, and to wait for its end is to wait for ever.
- **`c.Quit(reason, message)`** for a key of the user's asks in the same way. At the end of
  your own work, from a `then` or an `OnSuccess`, it asks nothing: the dashboard closes at once
  or, while something else is under way, as soon as that is done. The reason and the message
  arrive as they were given. A user who stays has taken the quit back.
- **An `OnForceQuit`, or a shortcut on a force-quit key**, comes before the question. When it
  quits, the user is asked then.
- **Work that must not be stopped** is a job with `MustFinish`. It may take as long as it
  likes, so give what can hang a time limit of its own: `context.WithTimeout` in `Work`.
- **A closed terminal** ends a Go program at once, in the middle of its work. `new app` writes
  the line that prevents it into `main.go`. An application that is older adds it, and gives the
  `ctx` to `Run`:

```go
ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP)
defer stop()
```

  Work is then told to stop as when the user quits, and a job with `MustFinish` goes on to its
  end, unseen. A command that it runs has to be in a group of its own, as in the
  [cookbook](COOKBOOK.md#stop-a-command-and-what-it-has-started): the terminal hangs up on
  those in the group of the dashboard by itself. Nothing calls `OnSuccess` then: the dashboard
  is gone.
- **To end a program from outside** that waits for such a job, send it SIGTERM (`kill`) twice:
  the first closes the dashboard, the second ends the program and leaves the work halfway.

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
with the terminal back to normal. The library has no exit-handler registry. While something is
under way the user may be [asked first](#leaving-while-something-runs).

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

A view is a full-screen body: a log, a long text, or a list of things, a [`Table`](#tables).
The map places it as a row (the row opens it) or in `Map.Views` (opened by a shortcut,
`Opens`, `c.OpenView(id)` or `StartView`); Back leaves it. For a page of panels
opened from a row, use a subpage instead (a `Page` placed as a row).

- **`Scroll: true`** makes the dashboard scroll a `Body` that returns more rows
  than fit: arrows, PgUp/PgDn, Home and End, a scroll bar down the right-hand
  edge and a "Scroll" hint. In a view with a panel the bar is in its border; without
  one your `Body` is given one column less when there is something to scroll, so the
  bar has room. The position starts at the top each time the view opens, and is kept while
  another view is open over it.
- **`Tail: true`** (with `Scroll`) is for a body that grows at the bottom, like
  `tail -f`: the view starts at the newest rows, Up goes back in time, End returns
  to live, and a view scrolled back **holds its place** while rows are appended.
  `Body` runs on every message in this mode, so it should be cheap.
- **`OnEnter` / `OnLeave`** run when the view becomes visible and when it stops
  being: opened, left with Back, covered by another view, uncovered again, or
  abandoned by `GotoPage`. They return a `tea.Cmd`, so a view can start a probe
  when it appears and stop it when it goes. They do not run when the dashboard
  quits; stop long work with the context you gave `Run`.
- **`Keys`** sees every key first, but not what the user types to find something in a table. Name them in
  `Hints`.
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
  size, and a scrolling body shows `rows 12-40 of 310` in the bottom border. Where there
  is no room for both, the `Subtitle` is cut short.
- **`Header`** returns extra header segments (`panel.Segment`) shown after the
  view's title and before the clock, such as `Mode: ON`. On a narrow terminal the
  lowest `Prio` goes first; the app title and view title stay.
- **`Hints`** returns extra footer hints (`dashygotui.Hint{Key, Label, Tone,
  Prio}`) for the view's own keys. The help screen lists them all, those for which the
  footer has no room as well. With a `Prio` below 0 a key is only there. While the view has
  a text field open, so that `?` and `/` are typed into it, add `{Key: "?", Prio: -1}` and
  `{Key: "/", Prio: -1}`, without a `Label`: the footer then offers F1 for the help, and no search.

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

## Pages with many panels

List as many panels as belong together. There is nothing to set:

- **Where they go.** Up to four as `Layout` says. Five and more stand in rows of two, of
  three from 150 columns, and below each other under 80. `LayoutRows` is one column at
  any width.
- **When it scrolls.** As long as every panel gets three rows of its own, or all it has if
  that is less, the page is one screen, and a panel with room to spare gives it to one
  without. When there is less than that, the page scrolls by whole panels. Its last row
  names what is above and below: `▲ 2 more: Actions, Machine │ ▼ 1 more: Disk`.
- **The keys.** PgDn goes through the rows of a long panel and then to the next panels,
  PgUp the other way. Left and Right go to the panels with rows and to tables, on screen or
  not; any other widget is passed over, there is nothing to do in it. Where there is no row to move to, or only
  one, Up and Down turn the page as well. A typed number, `GotoPage`, and coming back from a window
  show the row with its panel.
- **A panel with more rows than fit** has a scroll bar in its border and says
  `rows 7-14 of 20`.

Put first what people look at first: a page opens at its start, also when the first rows
one can open are further down.

## Compact pages

A page can offer a compact version for terminals too small for its layout. Without one it
scrolls, so give it one only where a summary says more than the first panels do:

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

### Long lists

A `Choice` may have thousands of entries. It needs nothing of you for that.

- PgUp and PgDn go a page and stop at the ends; Up and Down go round. More digits make a
  number: 1, 3, 7 goes to `[137]`.
- **`/` finds.** What is typed then leaves the entries that have all of its words in their
  `Label`, `Detail` or `Badge`, in any order, whatever the case and the accents: "malaga"
  finds "Málaga". So give an entry a `Detail` with the words that people look for. While
  typing, letters and digits are text. An arrow key or Enter ends that, and Esc shows all
  entries again before it cancels. They keep their numbers, and `index` in `OnSelect`, `Save`,
  `Ask` and `OnMove` is always the place in the whole list.
- The highlight stays on its entry as long as that is shown. When it is not, it goes to the
  entry that fits best: first those with the words in their `Label`. `OnMove` is called then,
  as it is for every other move.
- **`Rows` may return another list every time.** The highlight stays on its entry while others
  come and go, also while an `Ask` is open. An entry is told from the others by its `Value`,
  or else its `Label`: give it a `Value` when the label says how it stands. When the entry
  goes itself, none is highlighted, and Enter only says that it is not there any more.
- The list always has room for two entries. On a small terminal a long `Help` is cut short
  for it and ends in `…`, so say what matters first.

### What every key does

"Out" closes the pop-up, or goes back to the one it was opened over.

| | Esc | b, q | Enter | Space |
| --- | --- | --- | --- | --- |
| `Confirm`, once it was [read to its end](#long-texts) | out | out | accepts, closes all | nothing |
| `Slider` | out | out | accepts, closes all | nothing |
| `Confirm` with `Accept: "Back"` | out | out | out | nothing |
| `Typed`, once it was read to its end | out | types | accepts, closes all | types |
| `Confirm`, `Typed` before that | out | as above | goes on a page | goes on a page, or types |
| `Choice` | out | out | accepts, closes all | the same as Enter |
| `Edit` | out | types | accepts, closes all | types |
| `Notice` | out | out | out | out |
| `Notice` with `Keys`, `OnClose` or `Link` | out, then `OnClose` | the same | nothing | nothing |
| any of them as a question | back to what it was asked over | the same | closes the question only, then goes on | as above |

- These are the default keys. With `Config.Keys` the keys bound to Back, Select, Up,
  Down, Left, Right, PageUp, PageDown, Home and End do in a pop-up what they do elsewhere,
  and its last line names them.
- Some keys never change. Esc leads out of every pop-up, whatever it is bound to.
  Enter accepts, a number jumps in a `Choice`, and `y` and `n` answer a `Confirm`. In a
  text field a key that types or edits does just that, even when it is bound to Back.
  Select does not accept a `Confirm` or a `Slider`: that takes a deliberate Enter.
- A pop-up with a `Save` stays open while it saves, and closes all once it has saved. When that takes
  longer than half a second it shows a bar, as the pop-up of a [job](#jobs) does, and the step that
  the `Save` has named with `logs.TaskOutput(ctx).Step`, if it has.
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

### Long texts

Say all that will happen: the `Lines` of a `Confirm` or a `Typed`, the `Help` of an `Edit`
or a `Slider` and the text of a `Notice` may be longer than the terminal is high. They scroll,
and nothing is left out.

- **What the user needs to answer never scrolls away**, down to a terminal of 40x10: the
  keys, and in an `Edit` or a `Typed` the field with the reason why a value was refused.
- What does not all fit looks the same in a pop-up, a view, the log view and the folder
  picker: the right-hand border is a scroll bar, and the bottom one says how to go on and what
  is on screen, `lines 1-16 of 39` of a text above a field or a question, `rows 1-16 of 39` of
  all else. Where it is narrow the word goes first, then the position. When everything is on
  screen it says neither.
- The arrow keys scroll by a line, PgUp and PgDn by a page, of which one line stays on screen,
  Home and End to the ends. A mouse wheel arrives as arrow keys, so it scrolls and answers
  nothing. In a text field letters are typed, also `j` and `k`, and Home and End move in the
  field. In a `Slider` only PgUp and PgDn scroll: the others adjust it.
- Scrolling leaves what was typed alone, and works while a `Save` runs. A pop-up one comes
  back to is at the place where it was left.
- **A `Confirm` and a `Typed` are read before they are accepted.** Until the last line has been
  on screen Enter goes on a page, in a `Confirm` `y` and the Select keys as well, and the last
  row says `Enter More`. The Enter that gets to the end does nothing more for 0.7 seconds, or
  while it is held down. Then the question can be accepted, also when the user scrolls back or
  the terminal becomes smaller. A question that is short needs none of this.
- An `Edit` and a `Slider` do not wait for that: put what matters most first in their `Help`.

### Pasting

What the user pastes with the terminal's own key goes into the field of an `Edit` or a
`Typed`, at the cursor, and into the search of a `DirBrowser`. While the user looks for
something in a `Choice`, or in a view that is a table, it is added to that. Anywhere else a paste
does nothing, and nowhere is it taken as keys: it cannot accept, cancel or choose.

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
  that. One that opens by itself, such as the news that a page's `Session` shows at the start, takes
  no Enter that soon, whatever was pressed before, and the Enter that closes it then does nothing to
  the row behind it, pressed twice or held down. One that a task opens at its end takes only Esc
  when the user was typing, until they have paused for a second. The footer says so when a key is not
  taken. A test whose clock stands still never meets the first two; `d.Advance(time.Second)` is the
  pause.
- **Nor does a key open a row that they have not seen.** The key that led to a window, a view
  or another page, by a row, a hotkey, a shortcut or a pop-up, does nothing there for the same
  0.7 seconds. A list of steps that comes to a step which does something at once takes no Enter
  for it for two seconds. The Back and Quit keys always lead out, one step for each press.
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
user scrolls up. One with `Tail` is eight rows high at first and twice as high each time its
text has outgrown it, so that it does not climb up the screen while it is read.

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

### An address to open

A `Notice` with a `Link` shows an address that the user has to open somewhere: a web page of
the service, a page to log in on, a place to download from.

```go
&modal.Notice[dashboard.State]{
	Title: "Log In",
	Lines: []string{"Open this address and log in. This window closes by itself then."},
	Link:  func(c *dashboard.Ctx) string { return c.State().LoginURL }, // "" while there is none
}
```

- **Use it wherever the address is what the pop-up is for.** One that is only mentioned can stay
  in the `Lines`: it can be clicked there as well, but `y` does not copy it and it has no code.
  So can one in the `Lines` or the `Help` of any other pop-up, and in what a `Job` writes. What a
  `Content` function returns is drawn as it is, without links.
- **The user opens it in the way that works for them.** On this computer with a click, where the
  terminal can do that. On a phone with its camera: there is a QR code when there is room for
  it, from 80x24 on for a short address and a line of text. In a browser elsewhere with `y`, which
  copies the address and nothing else.
- **Where there is little room** the code goes first, and a sentence says that a larger window has
  it. The text scrolls above the address, which stays. An address that is too long for one line is
  broken where the line ends, and each piece of it leads to the whole.
- **Nobody can know whether the clipboard took it.** The terminal is asked to copy, which works
  over ssh as well, but some do not, or only when their settings allow it, and none answers. So
  the footer says "Copied, if your terminal allows it." Do not build on it, and do not say more
  in a text of your own.
- An address begins with `http://` or `https://` and has only ASCII in it, and no space: write
  those and other letters as `url.URL.String` does. One that leads elsewhere than it seems to, such
  as `https://bank.example@evil.example`, one that ends in a full stop or a bracket that belongs to
  no other, and any other text is shown and copied, without a link and without a code.
- `y` is the application's own when it is one of `Keys`. Then nothing copies the address, so better
  leave it free.
- Without colour (`NO_COLOR`) a light terminal shows the code with light and dark exchanged, which
  not every camera reads.

In a [list of steps](#things-to-be-done-in-order) an address in `Next` is all it takes.

### A pop-up of your own

It implements `Modal[S]` (`HandleKey`, `Render`). Its state lives in the modal value,
never in a package variable. Return only the box from `Render`; the dashboard centres
and clips it.

- Close it with `c.PopModal()` on Esc and with `c.CloseModal()` when the work is done.
  One that only knows `CloseModal` still works, but closes those beneath it too.
- As a question it calls `c.Accept()` when the user says yes.
- `ScrollableModal` (`ScrollMax`) scrolls it with the movement keys, by five rows with PgUp
  and PgDn, and `ResultModal`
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
comes before everything else, including the force-quit keys. Only the question
[whether to leave](#leaving-while-something-runs) comes before it. That makes it the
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
shown after a row's label. While a pop-up is open the footer has only the hints of
`ScopeEverywhere` shortcuts, because no other works.

**The keys that are taken.** A hotkey or a shortcut may be any key that Bubble Tea reports
(`ctrl+r`, `f5`, `d`), but for these of the library's. One of them is a startup error:

| Key | What it does |
| --- | --- |
| `up` `k`, `down` `j`, `pgup`, `pgdown`, `home`, `end` | moves |
| `left`, `right`, `tab`, `shift+tab` | goes to another panel, to another page |
| `0` to `9` | goes to a row |
| `enter`, `space` | opens the row |
| `esc`, `b` | leads back |
| `q` | quits; in a view or a window it leads back |
| `+` `=`, `-` `_` | refreshes more often, less often |
| `ctrl+q`, `ctrl+c` | quits from anywhere, the force-quit keys. A `ScopeEverywhere` shortcut may take them over; keep a way out then |

**The keys that give way.** `?` and `f1` (`KeyMap.Help`), `/` (`Find`, which in a `Choice`, a view
with a `Table` and a `DirBrowser` looks through the list) and `!` (`Messages`) are the
application's when it uses them: a shortcut, a hotkey, a view or a pop-up with the same key keeps
it, and so does a text field. Nothing warns of that, and the footer then does not offer the
library's: with `!` taken, nobody finds an error again that they have missed. Do not write a help
of your own on `?`: the library's follows every change of the map.

**Other keys** for the library's come from `Config.Keys`; the tab bar, the footer and the
ready-made pop-ups then show the keys you bound. Switch one off with
`key.NewBinding(key.WithKeys("?"), key.WithDisabled())`. To intercept the force-quit keys set
`Config.OnForceQuit`, for instance to open a "Stop and exit?" confirmation, with `c.PushModal`, so
that what the user is typing stays. While the terminal is too small to draw the dashboard, `q` and
the force-quit keys quit from anywhere (without calling `OnForceQuit`, whose pop-up nobody could
see) and no other key does anything. While something is under way there the first press only says
that the second one stops it.

**What the footer has room for.** It names the few keys for now, and `[?] Help` for the rest.
The least important go first: the refresh rate, then the hints of the application (`Prio` 30
unless you say otherwise), those of hotkeys (40), moving to another panel (50), `[/] Find` (52),
opening (55) and moving (60). Then `[?] Help` becomes `[?]`, so a hint with a `Prio` above 61 stays longer than
the word; use that for the one key that a view is about. The way out always stays. At 40 columns
a page has room for `[↑↓] Move [?] Help [q] Quit`. A `Prio` below 0 puts a hint on the help
screen only. `[!] 1 error` stands at the right-hand end. It becomes `[!]` where a hint above 61
needs the room, and goes only for one of 90 or more.

**A key that does nothing** says so: "[z] does nothing here. ? for help, / to find." To say
something else, set `Config.OnUnboundKey`; return `""` to stay silent. Keys that are typed into something
do not come there.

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
PgUp/PgDn or your own keys for them; **Home** returns to the live top and **End** jumps to
the oldest. The border says which entries are on screen: `rows 19-37 of 200`.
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
- **Do not let a colour say it alone.** Many terminals show none. Add a mark or a word, as
  `Status` does: `[✓ Running]`.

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
| `HeatStrip` | one row, colour and weight (`░▒▓█`) carry the value | many series stacked |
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
| a `stdaddons.Job` with an `Ask` and a `Status` | it asks the user when its turn comes, and their answer starts the work |
| any row with a `Status` that shows something when it is opened: a pop-up, a question (`Ask`), a setting with an editor or a choice, a `DirBrowser`, a view, a page | it asks the user: it is opened when its turn comes |
| any row with a `Status` that does something at once: a `Toggle`, an option with a `Do` or `Run` and no `Ask` | the user does it: the list stops there, says so, and waits for Enter on it. Once it is done, Enter does nothing |

The label of a step says what to do: "Name the Server". For a setting, return a message from
`Save` then, such as "The server is called attic." Without one the footer says "Name the Server:
saved."

So the list does nothing on its own but the work of jobs, which the user has read about on
the first line. To have a step asked about rather than pressed, give the option an `Ask`.

| `Status` says | The step |
| --- | --- |
| `ToneGood` | is done |
| `ToneDanger` | is left to do |
| `ToneWarn` | is left to do as well: it was done, and is not as it should be any more. The text says why |
| `ToneMuted` | is optional: left out unless the user includes it |
| `ToneInfo`, `ToneDefault`, with a text | is only a value, such as the name of a branch: nothing is left to do |
| the zero `Status` | is left to do, and shown as "not known yet" |

A job without a `Status` is done when it has run, until the program ends.

**What the user can do.** The first line stands for everything that is left, the others for
one step each:

| Key | On the first line | On a step |
| --- | --- | --- |
| Enter | does everything that is left, once what that is was on screen to its end; until then it goes on a page | does or opens that one |
| Space | says how to leave a step out | leaves it out, or includes it |
| x | stops what is under way, or ends the list after a job with `MustFinish` | the same |
| o | | shows all that the job wrote, in a pop-up: y copies it there |
| y | copies what to do next, when all is done: the address in it, if there is one | |
| PgUp, PgDn | scroll the text beside or below the list | the same |
| Esc, b, q | leave; the work goes on | the same |

What the user has said with Space holds until the step is done. If it is undone later, it
is a step like the others again, so that a check-up does not miss it.

**What is next.** When all is done the first line shows what `Next` returns. An address in it can
be clicked, `y` copies it without the words around it, and right after its line there is a QR code
for a phone when there is room for one, if need be in place of the list. What comes after the code
may have to be scrolled to, so put the address in one of the first lines. With several addresses,
code and `y` have the first. Addresses in a `Help`, in `Changes`, in a status and in the reason of a failure can be
clicked too. More about them is under [An address to open](#an-address-to-open).

**How a run goes.**

- Rights are asked for when the first job that needs them is next, and the jobs after it find
  them there. One that finds they have run out asks again. So put the questions first: the user
  answers them, gives the password of the computer, and can walk away. The first line says before
  which step it may be asked for. If it is refused, the run ends at that job, as at a failure.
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
- A user who [leaves the dashboard](#leaving-while-something-runs) during a run is asked, and
  can wait for the end of the list. While it waits for an answer nothing is under way, so there
  is nothing to ask: what is done stays done.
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
stopped is a step that is left to do, and Enter mends it. Give `ToneWarn` and the reason to what
was done and is not right any more: "Disk photos is not connected". Beside a step that is done, that
tells a check-up from a first setup, and the first line then says how each step stands, not only
what will be done. Keep the row that opens the window, or give it a hotkey. For checks that are of no use in a setup, write a second list.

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

A command run with `c.Exec`, or asked for with a `RunFirst`, is never started under `dashtest`:
the driver records it and waits. `d.Execs()` lists the waiting commands as command lines, such as
`vi notes.txt`, and `d.FinishExec(err)` ends the oldest one as if it had exited with `err`: with
nil the task goes on, and an error refuses it.

An address on the screen has escape sequences around it that make it one to click on. `Screen`,
`Lines` and `RequireContains` leave them out, `Raw` has them.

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

The pop-up of a `Job` opens when the clock says that the work has taken half a second. So the work
of a test that does not call `Advance` has none, and one that does sees it, and presses Esc first to
do something else. As it opens by itself, it takes no key but Esc until a second after the last one:

```go
fake.Update = func(ctx context.Context) (string, error) {
	logs.TaskOutput(ctx).Step("Load it", "Start it")
	d.Advance(time.Second)
	d.RequireContains("step 1 of 2", "Load it", "Running in the background.")
	return "All is new.", nil
}
d.Press("u")
d.RequireContains("All is new.", "[Enter] OK")
d.Press("enter")
```

A test that quits while a task runs is asked, as a user is, when the task has taken two
seconds: after `d.Advance(2 * time.Second)`, `d.Press("q", "x")` stops it and leaves, and for a
`Job` `d.Press("esc", "q", "x")`, because its pop-up is open. Before
that, `d.Press("q")` leaves by itself when the task is over.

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
ten terminal sizes (exact frames, no panic), and again in TTY mode (only console-safe
characters, at each size). To cut a text short write `c.Theme().Trunc(s, w)`: `text.Trunc`
ends in `…`, which the console may not have. Letters and digits of any script pass, since they are
in the names of people and files. `new app` writes the test. With `dashtest.WalkOptions()` it opens every option too, which runs the real actions: use
that only where all of them may run in a test.

### Testing a list of steps

The list goes on when a poll has shown that a step is done, so each step is followed by a
`d.Tick()`. This is the [setup of the cookbook](COOKBOOK.md#lead-the-user-through-a-setup), from
its first line to the end:

```go
// dashboard/setup_test.go: a run through the setup, with a server that is made up.
func TestSetup(t *testing.T) {
	t.Setenv("PATH", "") // no sudo: a test does not ask for a password
	cfg := dashboard.Config(&server.Server{}, store.NewMemory(), addons.Map())
	cfg.StartView = []string{"setup"}
	d := dashtest.New(t, cfg, 110, 34)
	d.Press("enter") // does everything that is left
	d.Type("attic")  // the editor of the first step is open
	d.Press("enter")
	d.Tick()          // the name is there: the job is next, which needs the administrator
	d.FinishExec(nil) // the command that asks for the password was given the right one
	d.Tick()          // the tools are there: the last step needs the user
	d.RequireContains("2/3 ready, needs you")
	d.Advance(2 * time.Second) // before that a step that acts at once takes no Enter
	d.Press("enter")
	d.Tick()
	d.RequireContains("3/3 ready")
}
```
