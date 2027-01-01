# Changelog

All notable changes to this project are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project follows
[Semantic Versioning](https://semver.org/). Until 1.0, a minor version may change
the API; each such change is listed under **Changed** or **Removed**.

## [0.8.0] - Unreleased

Slow work shows that it goes on. Applications on 0.7.1 compile as before, and what their users see
changes without a line of code; what that is, is under **Changed**.

### Added

- **The pop-up of a job opens by itself** when its work takes longer than half a second. It shows the
  steps of the work, each with its mark, a bar, and the last lines of what the work writes. Esc closes
  it and the work goes on in the background, o shows all that was written, x cancels the work. It stays
  until the user has seen how the work ended, and no Enter from before the end closes it.
- **`logs.Output.Step`** names the step that the work is at, and those to come:
  `logs.TaskOutput(ctx).Step("Download", "Check", "Restart")`. Each name is also a line of the output.
  **`Steps`** returns them.
- **`chart.Progress`**: a bar that fills while it is known how far the work is, and in which a piece
  moves to and fro otherwise. It has one colour; a `chart.Meter` turns red as it fills, which is for
  what can run out.

### Changed

What an application sees that changes nothing:

- Every `stdaddons.Job` that takes longer than half a second opens its pop-up where it was started: also
  after a hotkey or a `RunRow` from another page, and over the pop-up of a thing in a `Table`. It does
  not open when the user has gone somewhere else by then, is at the keys or has opened another one.
  Without steps it has the `Pending` message. An application that said how far its work is with
  `Progress` has a bar that fills.
- The pop-up of a job is a new one, and Enter closes it once the work is over. What the old one had, all
  that the work wrote, is behind o, where r does the work again after a success as well.
- The row of a job whose share is not known names the step: `[Restart the server 0:42]`.
- A `modal.Edit` or `modal.Choice` whose `Save` takes longer than half a second, and the settings of
  `stdaddons` made of them, show the same bar, and the step if the `Save` has named one.
- **A pop-up that opens by itself**, and not at a key press, takes no Enter for the first 0.7 seconds:
  a page's `Session` or the end of a task opened it, say, and the user has not read it yet. Until now
  that held only for the key that was pressed last. Esc closes it at once. The Enter that closes it does
  nothing to the row behind it, pressed twice or held down.
- An `OnSuccess` that leads to another page or view has the pop-up with the result on top of that, if the
  user has not closed it. `c.CloseModal()` takes it away.
- **A `modal.Notice` that only shows text** ends with `[Enter] OK`, as the pop-up of a job does, and with
  `[↑↓] Scroll` when there is more, in place of "press [↵], [b] or [q] to return". The same keys close it.
- The window of a list of steps opens no pop-up. Its bar has one colour.
- **A job is canceled, not stopped**, in its pop-up (`[x] Cancel`, "Canceling...", "Canceled."), in its row
  (`[! canceling]`, `[- canceled]`), in the footer ("Back Up: canceled") and in the question whether to
  leave ("Cancel it and leave"), which also says "cannot be canceled" of one with `MustFinish`. The
  pop-up says "Running in the background. You can close this window." and "Failed: ...". `ErrStopped`,
  `StopTask` and their words stay as they are, and so does a list of steps.
- A test that lets time go by inside the work of a job finds the pop-up open: `d.Press("esc")` closes
  it. One that looks for the old words in the pop-up of a job finds those above, and `[r] Again` after o
  when the work has succeeded.

### Fixed

- An error that a pop-up had shown to somebody who had opened it before the work failed still
  counted as one that nobody had seen.
- **A secret that the dashboard knows** reads `***` in what a task has written as well, where the library
  shows or copies that: in the pop-up of a job and in the window of a list of steps. Of one with several
  lines, such as a key, so does each line of four characters or more.
- What a task writes has no marks any more that turn the direction of writing around, with which a line
  can be made to read as another.

## [0.7.1] - 2026-12-31

What CloudVault, the first application to move to 0.7.0, was missing. Applications on 0.7.0 compile and
behave as before, but for the two faults under **Fixed** and what is under **Changed**.

### Added

- **`stdaddons.Job.Ask`**: a question of your own in place of the one that `Changes` makes, such as a
  word to type out.
- **`Warn`** on `stdaddons.Toggle`, `Number`, `Pick` and `Text`: a few words beside the value, as in
  `[ON ✓] [! restart to use it]`.
- **`{row:restart}`** in a `Status`, and in the message or error of a task or a `Save`, names a row
  where there is no `Context`, as `Context.RowRef` does. Rule A15 finds a name that nothing has.
- **`stdaddons.DirBrowser.Ask`**: a question before the chosen folder is used. A `DirBrowser` without a
  `Label` has no row and is opened with `Context.OpenView`.
- **`Column.Opened`**: a column that only the pop-up of an opened thing shows.
- A message that is cut off in the footer says `[!] Read all`, where there is room.

### Changed

- **`steps.List` asks for administrator rights when the first job that needs them is next**, after the
  questions that come before it, and not at the start: people mixed up the two passwords. A test calls
  `FinishExec` there, not after the first Enter.
- **A list of steps is a check-up** when something is done and a step that is to be done has a
  `ToneWarn`: it says how each step stands. Keep that tone for what was done once and is not as it
  should be any more.
- The QR code on the last screen of a list of steps comes right after the address, before less
  important text.
- `dashygotui new app` says what to do in a folder that holds other projects, and in a module of its
  own no longer minds dashboards of other modules below it.

### Fixed

- **A force-quit key that a `ScopeEverywhere` shortcut has taken**, such as Ctrl+Q for "stop the
  server", closed the dashboard over the question whether to leave.
- A command that the user ended with Ctrl+C, such as a log that is followed, counted as an error. It
  ends with `ErrStopped`.

## [0.7.0] - 2026-12-31

### Added

Finding the way:

- **A help screen** on `?` and F1: where the user is, what the highlighted row is for, what
  Enter does with it, and what can be pressed. **`Page.Help`** says what a page is for. An
  `Option.Help` is also shown below the rows of its panel while the row is highlighted. The
  ready-made rows have one.
- **`/` goes anywhere**: to a page, a row, a window or a panel, by its name, number, hotkey,
  place or `Help`. It runs nothing, and Esc leads back. In a `modal.Choice`, a view with a
  `Table` and `DirBrowser` it finds in the list.
- **`!` shows again what the footer has said**, the newest first, and `y` copies a message.
  `[!] 1 error` stays in the footer until somebody has seen the error. It is in memory only.
- **`KeyMap.Help`, `Find` and `Messages`** are these keys. They give way: a shortcut, a hotkey
  or a view of the application with the same key keeps it.
- **A page with more panels than fit scrolls**, and its last row names those above and below.
  Whatever has more rows than fit shows a bar in its border and "rows 7-14 of 20".
- The title of the terminal says how the work goes and how it ended.
- A `Prio` below 0 names a key on the help screen only. `dashtest.Audit` draws the help of
  every page and view.

Showing things:

- **`Table` and `Column`**, as `Widget.Table` and `View.Table`: a list of things in columns
  that fit any width. The cursor stays on its thing while others come and go. Enter opens a
  thing, and what can be done with it.
- **`modal.Notice.Link`**: an address to click, to copy with `y`, and as a QR code where there
  is room. An address in the `Next` of a list of steps has the same.

Starting an application:

- **`dashygotui new app [name]`** writes a small dashboard in the current folder: it runs,
  passes `check` and has an audit test. It never overwrites a file. It is a copy of the
  new `examples/starter`.
- **`dashygotui new setting <name>`**, **`new job <name>`**, **`new steps <name>`** and
  **`new table <name>`** write a saved setting, a job, a list of steps and a table. Named after a
  window, as `<window>_<name>`, a setting, a job and a table get the file name that belongs there.

Rows and panels:

- **`Option.Status`**, `Status` and `Context.StatusBadge`: how a row stands, marked and
  coloured by its tone, such as `[✓ Running]`. Nothing is drawn before the first poll has
  ended well. **`Option.Help`** says what a row is for. `DirBrowser` has both.
- **`Option.ID`, `Context.RowRef` and `Context.RunRow`**: name another row in a text, so
  that its number is always right, or run it as if the user had opened it. A tab, and a view
  that no row opens, can be named and gone to as well. Rule **A15** of
  `dashygotui check` finds a name that nothing has.
- **`Widget.Fields`, `panel.Fields` and `panel.Field`**: labelled rows and meters, lined
  up and fitted to the panel.

Pop-ups:

- **`Context.PushModal`, `PopModal` and `ModalDepth`**: pop-ups over pop-ups. Esc goes back
  one, with what was typed still there.
- **`Ask`** on `Option`, `Shortcut`, `modal.Edit`, `modal.Choice` and the settings, and
  `Context.Ask` and `Accept`: a question first.
- **`modal.Notice.Keys`, `OnClose` and `Tail`**: a live pop-up with keys of its own.
- `modal.Choice.Save`, `Pending` and `OnSaved`; `modal.Edit.Repeat`, which asks twice;
  `modal.Item.Value`.
- **`PasteModal`**: a pop-up of your own takes what the user pastes. `modal.Choice.TakePaste`
  does so for its search.

Work and settings:

- **`stdaddons.Job`**: a row for work that takes a while, with progress, live output, stop,
  try again, a question and administrator rights first. `MustFinish` is for work that nothing
  may stop halfway, and `OnSuccess` runs after each success.
- **`RunTask` and `Exec` take a `then`**, called with the result when the task has ended. No
  hook and no pop-up sees that result.
- **`RunFirst`**, an error with which a task has a command run in the terminal first: one
  that asks for a password, say.
- **`logs.TaskOutput`, `logs.Output` and `logs.WithOutput`**, `Context.Task`,
  `Context.StopTask` and `ErrStopped`: what a task writes, how far it is, and an end to it.
  A busy row shows `[63%]`.
- **`stdaddons.Toggle`, `Number`, `Pick` and `Text`** can be kept by the application:
  `Get` and `Save`, beside `Ask`, `Status` and `ID`. `Toggle.Help`, `Pick.Rows` (choices
  known at run time), `Pick.Own` (a value of the user's own) with `Pick.Validate`,
  `Text.Repeat`.
- **Package `steps`**: `List`, things to be done in order, such as setting a machine up.
  Their rows, a window that leads through them, and `List.Badge`.

Also:

- **`Context.Keys()`** returns the active key bindings, so a pop-up or view of
  your own can obey them. Additive.
- **`browse.NewUncounted` and `Navigator.NextCount`**: list a directory at once and
  count its folders in the background. `browse.New` still counts before it returns.
  Additive.
- `browse.Navigator.Len` and `logs.Viewer.Position`: how much there is, and where the user is
  in it.

### Changed

- **Leaving asks first while something runs that the user knows of**: Enter waits for its end,
  x stops it, Esc stays. This goes for `q`, the force-quit keys and `Context.Quit`. Work of
  less than two seconds, such as saving a setting, is waited for without a question. While the
  question is on screen every key is an answer to it: no `ScopeEverywhere` shortcut and no
  `OnForceQuit` runs.
  `Context.Quit` takes effect when its command runs, so it works in a `tea.Sequence`, and
  `ModalDepth` counts the question.
- **A closed terminal ends the work properly** in what `new app` writes. An existing
  application adds `signal.NotifyContext(context.Background(), syscall.SIGHUP)` in `main`.
- **A question is read before it is accepted.** Where the text of a `modal.Confirm` or a
  `modal.Typed` does not fit, Enter goes on a page, as the last row says, until its end has been on
  screen. The first line of a list of steps does the same with what will happen.
- **The key that led to a window, a view or a page does nothing there for 0.7 seconds**, or while it
  is held down. Back and Quit always lead out.
- **`dashtest.Audit` finds more**: it checks the symbols at every size, and reaches every page and
  row whatever keys are bound. In an existing application it may name a place that was wrong all the
  time: write `c.Theme().Trunc(s, w)` for `text.Trunc(s, w)`. Letters and digits of any script pass.
- **A long `Badge` or `Note` is cut short before the name of its row**, down to 12 cells or half of
  the row. Put what matters first.
- A row whose `Run` calls `Context.RunRow` is busy with it, and shows the same spinner.
- The footer says "Row 12" where it said "#12", while a number is typed.
- **Five panels and more stand in rows of two**, or of three from 150 columns, where they
  stood in one column. `LayoutRows` stays one column.
- **PgUp and PgDn go a page** everywhere, and on a page of panels then on to the next ones.
  Only a panel in which the user can do something takes the focus, which a table does.
- **A key that does nothing says so**, "[z] does nothing here. ? for help, / to find.", unless
  `OnUnboundKey` is set. That is no longer called for `?`, F1 and `/`.
- **The footer offers `[/] Find` and `[?] Help`**, so other hints give way sooner: the refresh
  rate first, at 60 columns `[←→] Panel`, and at 80 a view's own hints with the default `Prio`.
  "Page 3/3" is gone: the tab bar names the key.
- **What a `Secret` hides reads `***` in every message, task result and poll error**, whatever its
  length. Of one with less than four characters the whole word goes that it is in.
- `Flash`, `FlashError` and `FlashResult` are kept for the list of past messages, and shown on one
  line without control characters.
- Settings say "Name: saved.", "Limit: 50 GB." and "Bell: on." where they said "Name saved.",
  "Limit set to 50 GB." and "Bell on.".
- Web addresses can be clicked on in the texts of pop-ups, in the reason a value was refused and in
  what a job writes.
  `modal.Notice.Lines` keep their colours, and other escape sequences are taken out.
  `dashtest.Plain` takes out links as well.
- Meters show what is missing as `□`, and `chart.HeatStrip` draws `░▒▓█`, so both can be read
  without colour.
- A scrolling `View` with a panel has one column more for its `Body`.
- **Code that stores `RunTask` or `Exec` in a variable or an interface of the old type, or
  writes a `modal.Item` without field names, no longer compiles.** Calls are as before.
- **A pop-up is not answered by a key that was not meant for it.** The key that opened it
  does nothing in it for 0.7 seconds, or while it is held down, but for a letter in a text
  field; another key ends that. One that the end of a task opens while the user is at the keys takes no key but
  Esc until they have paused for a second. The footer says so. On a clock that stands still, as in `dashtest`,
  nothing changes.
- **Esc while a pop-up saves** tells the save to stop and waits for its end; a second Esc
  leaves. `Pick` saves in the background, as `Number` and `Text` do, so its `OnChange` runs
  a moment later, and an error stays in the list. A `Pick` with two items of one `Value` is
  a startup error.
- **The `Modal` of a `ScopeEverywhere` shortcut opens over an open pop-up** instead of
  replacing it, so what was typed is kept. Pressed again it does nothing.
- What `Config.OnForceQuit` opens with `PushModal` goes over an open pop-up, and the key pressed
  again does not open it twice.
- **`Dashboard.Run` waits up to a second, on quitting, for tasks under way**, so that a
  command they have started is told to stop. With none it returns at once.
- **While a task runs, the screen is drawn when there is something new**, at most ten times
  a second and at least once a second. `Config.Timer` may be called off the update loop, and
  `ScrollableModal.ScrollMax` is asked for after every message.
- A long error in `Edit`, `Choice` and `Typed` wraps, and a `Choice` with no entries says so.
- `Widget.Render` is optional with `Fields`; `MinHeight` then follows the fields.
- **`dashygotui new`** takes flags after the name too, and its files no longer start with
  steps it has already done. The README starts with `new app`, and the cookbook with "Which
  one do I want?".
- **A row whose own task is still running shows a spinner and does not run again**;
  pressing it flashes "<Label> is still running." This covers `RunTask` and `Exec`
  called from the row's `Run`, and a task its `Result` hook starts next. A row whose
  `Run` also opens a pop-up or leaves its page or view is not held, so it can show
  the progress again. A row meant to be pressed again to stop its own task is a
  `stdaddons.Job`, or needs a second row for that.
- **The tab bar, the footer and the `modal` pop-ups follow `Config.Keys`**: they name
  the bound keys, and the pop-ups obey them. A disabled binding gets no hint. Esc
  still closes them and Enter still accepts, whatever is bound (in a `Notice`, which has
  nothing to accept, a key bound to scrolling scrolls), and in a text field a key that
  the field uses edits, even when it is bound to Back. With the default keys, `b`
  now also cancels a `Choice`, `Confirm` and `Slider`, and `j`/`k` adjust a `Slider`.
- **Tabs are no longer numbered.** A typed number selects a row, never a tab.
- **On a terminal too small to draw the dashboard, only the quit and force-quit keys
  work**, and they quit from anywhere, without `OnForceQuit` or a `ScopeEverywhere`
  shortcut, whose result nobody could see. The notice names the bound key.
- **`stdaddons.DirBrowser`**: Space selects the highlighted directory, once another
  key has been pressed or after a second's pause, so the Space that opened the picker
  cannot select (Ctrl+Enter still selects at once, where the terminal can tell it from
  Enter). Directories are listed at once; items and sizes show `...` until they are
  counted in the background, those on screen first, and counting stops when the
  directory changes or the view closes. The key panel has shorter labels.
- **`browse`**: a count that was cut off ends in `+` (`10000+`), and a walk is also
  limited by the number of entries it visits.
- **`stdaddons.Toggle`, `Number`, `Pick` and `Text`** read the `Store` at most once
  per refresh tick to draw. A value changed elsewhere shows by the next tick, and
  pressing a `Toggle` flips what its row shows.
- **A scrolling view's `Body` is built once per message and frame**, not up to four
  times.
- **`dashygotui init`** writes `go tool dashygotui` when go.mod has the tool directive
  for it, so the instructions, skill and hook always match the library in use.
  Without the directive it pins the version, as before, and says how to add it.

### Fixed

- **Leaving stopped an installation, or lost a value that was being saved, without a word.**
- **A `Confirm` or a `Typed` with more text than fits hid the end of it.** The text scrolls,
  and the border says which lines are shown. A long `Accept` no longer cuts off the key that
  cancels, and a long `Help` in an `Edit`, a `Choice` or a `Slider` leaves the rest in sight.
- **Panels and rows were cut off without a word on small terminals.**
- Panels above each other get the height they want where there is room.
  `LayoutTwoTopOneBottom` went by the bottom panel, and other layouts cut panels beside empty
  rows.
- The cursor and the scroll position stay where they were: in a panel the focus has left, in a
  window or view that another was opened over, after `GotoPage`, and on a page that showed its
  `Fallback`.
- While a pop-up is open, the footer names only keys that work, and the footer of `DirBrowser`
  no longer names Back keys that do something else there. A narrow tab bar keeps `[Tab]` and the
  tab of the page on screen.
- **A `Secret` could be read in an error**: of a save, of a poll, or in what `Submit` and `OnChange`
  say.
- **A failure was shown together with the message of a success**: "✗ The server is running. exit
  status 1". With an error only the error is said.
- The error for a hotkey or a shortcut on a key that is taken says where it is in the map, and what
  the key does.
- "Setting not saved" was covered at once by "Refresh rate".
- **The highlight of a `modal.Choice` with `Rows` slid to another entry** when one above it came or
  went, and Enter took that. It stays on its entry, and when that goes none is highlighted.
- **A settings editor put an old value back** when the value had changed elsewhere and Enter was
  pressed without typing.
- A folder name with a line break broke the folder picker, a Backspace that was held in its search
  led out to the parent folders, and the "Terminal too small" notice drew a symbol that the console
  may not have.
- `Typed.Prompt` was cut off on a narrow terminal; it takes up to three lines.
- **Escape sequences in a text from outside**, such as the error of a command, reached the terminal
  in the footer, in a badge and in the errors of an editor, and marks that turn the direction of
  writing around could make a name read as another.
- **Pasting works.** Pasted text, and Ctrl+V, go into the field of `modal.Edit` and
  `modal.Typed` and into the search of `DirBrowser`; it was lost. A paste is never taken as
  keys.
- **A command that a task had started could live on after quitting.**
- **A value that was stored without `OnSaved` or `OnChange`**: both now run whenever the save
  succeeds, also when the pop-up has been left or closed meanwhile.
- Two Esc that arrive together, as when it is held, no longer do nothing. The tab bar says
  "Next Page" only when there is one.
- A task whose command was dropped no longer leaves its message in the footer, and a scroll
  key works again after a pop-up's text became shorter. The field of `Edit` and `Typed` no
  longer ends in a stray "…".
- **`dashygotui new`** wrote files that did not compile when the dashboard package was not
  called `dashboard`, files gofmt would change, and, for a window's elements, comments
  naming values that do not exist. Rule A2 says which line to add when the dashboard package
  lacks a short name such as `View`, and a duplicate view ID says to give one an ID of its own.
- **Typing a number selects the option with exactly that number**, on any page, before
  one that only starts with it: `1` no longer lands on 19.
- **`stdaddons.DirBrowser`**: every letter, digit and symbol types while searching (`j`,
  `k` and `+` did not), and `q` closes the view, as its key panel says, whatever
  `Config.Keys` binds, instead of jumping to a name.
- **`dashygotui init` run again updates the command** in the files it wrote, the hook
  included, in either direction between `go tool` and a pinned version. It changes the
  command only where `check`, `rules`, `new` or `init` follows it, and nothing else in
  them. It no longer panics on a settings file that contains `null`.
- **The help text and `AGENTS.md` list every kind `dashygotui new` takes.**

### Removed

- Two compiled copies of the `dashygotui` command that had been committed by mistake.

## [0.6.7] - 2026-11-17

### Changed

- **`browse` / `stdaddons.DirBrowser`**: left arrow goes to the parent, right
  arrow opens the highlighted directory (browse and search). Ctrl+Enter while
  searching selects the highlighted directory.

## [0.6.6] - 2026-11-17

### Changed

- **`stdaddons.DirBrowser`**: Ctrl+S shows a one-line search bar above the
  Folders and Keys panels instead of appending the query to the left subtitle.

## [0.6.5] - 2026-11-17

### Changed

- **`stdaddons.DirBrowser` / `browse`**: Ctrl+Enter selects the **highlighted**
  directory (not the cwd). Search is **Ctrl+S**. Dot-directories are hidden by
  default; **Ctrl+H** toggles them. The view is a ~75%/25% split with key hints
  in a right-hand panel (footer view hints cleared).

## [0.6.4] - 2026-11-17

### Added

- **`browse` package and `stdaddons.DirBrowser`**: a full-screen directory picker
  with columnar name / items / size / modified, letter-jump, Ctrl+F search,
  Ctrl+B parent, Ctrl+Enter to select the current directory, and Ctrl+D to create
  a folder (via `modal.Edit`). Additive.
- **`modal.Edit` cancels on Ctrl+B** as well as Esc, so create-directory and other
  editors share the browser's back key. Additive.

## [0.6.3] - 2026-11-17

### Changed

- **`q` backs out of views and subpages.** On a full-screen view or window, Quit
  (`q` by default) leaves like Back (Esc/`b`) instead of ending the dashboard.
  It still quits from a tab page. The view footer shows `[Esc/b/q] Back`. Force-quit
  (`ctrl+q` / `ctrl+c`) is unchanged.

## [0.6.2] - 2026-11-17

### Added

- **`Config.OnUnboundKey`**: when a key on a page or in a view is not bound to
  anything, return a footer hint string (or `""` to stay silent). Digits that match
  no option still use the built-in "No option" flash. Additive.

## [0.6.1] - 2026-11-17

### Added

- **`Config.Initial`**: the state before the first poll returns. A key pressed in the
  first moment, or a start view and its `Session`, see it instead of the zero value,
  so handles the state carries (services, clients) are never empty. A failed first
  poll keeps it. `Context.Ready` still reports false until the first poll succeeds.
  Additive: without it, the state starts as the zero value as before.

## [0.6.0] - 2026-11-16

**A window is a subpage, and the map gives the keys.** A feature says only what it
does: no number and no hotkey, both are the map's. An option that opens a window is
a subpage (`<name>_subpage.go`), everything inside the window is named after it
(`<name>_<element>_sub<kind>.go`), and the map opens the window and fills it. The map
can be split by page. The decision is in `docs/DESIGN.md`. This release breaks the
API; see **Removed** and **Migrating from 0.5**.

### Added

- **`Hotkey`**, the map's way to give a row a key: `Hotkey{Key, Display, Tone, Hint,
  Item}` wraps an option, a view, a window or a ready-made setting.
- **`Page.Row`**: the option that opens a page placed as a row (a window). It is an
  ordinary `Option` with a label and badge and no action; the map gives it its
  action. A window's `Title` defaults to its row's label.
- **Subpages.** New feature kinds `subpage`, `subopt`, `subwidget`, `subview` and
  `submodal`. Rule **A14**: a window opens from a `<name>_subpage.go` option, and its
  elements, named `<name>_<element>_sub<kind>.go`, are placed inside it and nowhere
  else. `dashygotui new subpage <name>` writes one, and `new subopt <subpage>_<name>`
  (and the other sub kinds) an element, refusing one whose subpage does not exist.
- **Map files.** The map may be split by page: `addons.go` keeps `Map()`, and a page
  or window gets `<name>_map.go`, a function returning it. `dashygotui new map
  <name>` writes one. `make deletion-test` allows a deleted feature to break any map
  file.
- Templates `subpage` and `map`; the `page` template is now a tab's behaviour.
- A row that opens a view or a window and sets an action of its own is a startup
  error.

### Changed

- **`View.Row`** replaces `View.Entry`: the row that opens a placed view is an
  `Option`, like any row.
- The examples: Diagnostics is a subpage with its elements named after it, every
  hotkey is given in the map, and the showcase's map is split by page.

### Removed

- **`Option.Hotkey`, `HotkeyDisplay`, `HotkeyTone`, `HotkeyHint`**: use `Hotkey` in the
  map. The `Hotkey` fields of the `stdaddons` values go too.
- **`Entry`**, `Page.Entry` and `View.Entry`: use `Row`.

### Migrating from 0.5

1. Move every option's `Hotkey`, `HotkeyDisplay`, `HotkeyTone` and `HotkeyHint` into
   the map: `dashboard.Hotkey{Key: "s", Display: ..., Tone: ..., Hint: ..., Item:
   storageOpt}`. The same for a `stdaddons` value's `Hotkey`. Add the alias
   `Hotkey = dashygotui.Hotkey[State]`.
2. `Entry: &dashboard.Entry{...}` becomes `Row: dashboard.Option{...}`, without its
   hotkey fields (step 1). Remove the `Entry` alias.
3. Turn each window into a subpage: its row into `<name>_subpage.go`
   (`var diagSubpage = dashboard.Option{Label: "Diagnostics"}`), with its `Session`
   and `Badge` functions; rename what is inside it to `<name>_<element>_sub<kind>.go`;
   give the window `Row: diagSubpage`.
4. Optionally, split a long map: a function per page in `<name>_map.go`, listed in
   `addons.go`.
5. Run `dashygotui check`: A14 names every element placed in the wrong window.

## [0.5.0] - 2026-11-16

**The map.** A feature says only what it does, and one hand-written file, the map
(`addons/addons.go`), says where everything goes: the pages, the panels on each
page and the rows in each panel. Rows are numbered by their place in the map, there
is nothing to generate, and a feature that is not placed does not appear. The
decision is in `docs/DESIGN.md`. This release breaks the API; see **Removed** and
**Migrating from 0.4**.

### Added

- **`Map`** (`Pages`, `Shortcuts`, `Hooks`, `Views`) and **`Config.Map`**.
- **`Panel`**: one widget, or a list of rows (`Items`). Rows are numbered by
  position across the tab pages; `Panel.Number` sets where a panel's count starts.
- **`Page.Panels`** and **`Page.Entry`**. A `Page` placed as a row of a panel is a
  sub-page: the row opens it full-screen with its own panels, its own numbering
  from 1, its own hotkeys, its `Session` and its badge in the header, and Back
  returns. `Context.OpenView` and `Config.StartView` open a sub-page by its `ID`.
- A `View` placed as a row is opened by that row (`Entry` says how the row looks).
  A ready-made addon such as `stdaddons.LogView` is placed the same way; one may
  bring a view, a shortcut or a hook along, registered without a row.
- **`Widget.Tick`**: a widget that samples on every tick is one value, without a
  separate `Hook`.
- Mistakes are reported with their place in the map, such as
  `Control > Quick Actions > row 3: option "Trash" needs exactly one of Run, Do,
  Opens and Modal, has 0`.
- **`dashygotui check`**: rule **A13**, every feature is placed in the map exactly
  once (and an addons package has a map).
- **`dashygotui new`** writes `<name>_<kind>.go` for the kinds `opt`, `widget`,
  `view`, `page`, `modal`, `shortcut` and `hook`, and prints the line that places it
  in `addons.go`. Two new templates: `page` and `hook`.
- A `stdaddons` setting (`Toggle`, `Number`, `Pick`, `Text`) without a `Key`, or
  with one in the library's reserved prefix, is a startup error.

### Changed

- **A1**: feature files are named `<name>_<kind>.go`; the map is `addons.go`.
- **A2**: a feature uses nothing of a sibling feature file, no other application
  package, and of the `dashboard` package only its types. What the application
  knows and does is a method of `State`.
- **C1**: adding a feature may edit the map.
- **`View`** is a full-screen `Body`. A view that was a status panel above a menu
  becomes a sub-page. `View.ID` is optional for a view placed as a row.
- **`Entry`** says only how the row that opens a view or a sub-page looks.
- **`AddonError.Site`** is the place in the map.
- **`Outline`**: a page with no ID is named by its title, sub-pages are listed with
  the views, and `OutlineOption` has no `Key`.
- **`dashygotui init`** writes instructions for the map; its agent hook runs only
  the check.
- **`make deletion-test`** deletes each feature file and requires that only the
  map's lines that placed it break.
- **The examples are on the map.** A ready-made addon such as the theme picker is
  placed in the map directly and needs no file; Diagnostics is a sub-page; widgets
  sample with `Tick`. The showcase keeps its option numbers, except that the
  navigation rows are numbered in the order they are listed.

### Removed

- `Config.Pages`, `Config.Sections`, `Config.Addons` and `SectionSpec`: the map
  replaces them.
- `Option.Key`, `Option.Section`, `Option.Number`, `Option.Order`;
  `Widget.Key`, `Widget.Page`, `Widget.Order`; `Entry.Section`, `Entry.Number`,
  `Entry.Order`: the map places and numbers.
- `View.Status`, `View.Options`, `View.Items`, `View.OptionsTitle`,
  `View.OptionsSubtitle`, `View.Subtitle`: use a sub-page.
- `At`: errors name the place in the map.
- `Section`, `Number` and `Order` on the `stdaddons` values.
- The `dashygotui gen` command, `addons_gen.go`, the addons package's `doc.go`, and
  rule A11: the map is the list.

### Migrating from 0.4

1. Write `addons/addons.go` with `func Map() dashboard.Map`: move the pages from
   `Config.Pages` into `Map.Pages` and turn each `SectionSpec` into a `Panel` of
   its page, with the options that named it as its `Items`, in the order you want
   them on screen. A widget becomes `{Widget: x}` among its page's panels. Use
   `Panel.Number` where a section's numbers started somewhere else than where the
   previous one stopped.
2. Delete `Key`, `Section`, `Number` and `Order` from options and widgets, `Page`
   from widgets, and `Section`, `Number` and `Order` from entries and `stdaddons`
   values. A `stdaddons` setting keeps its `Key`: it is where the setting is saved.
3. Shortcuts go in `Map.Shortcuts` and hooks in `Map.Hooks`; a widget's sampling
   hook can become its `Tick`. A view that no row opens goes in `Map.Views`.
4. A view with `Status` and `Items` becomes a `Page` placed as a row: a widget
   panel for the status and a panel of rows for the items.
5. Rename the files `opt_x.go` to `x_opt.go` (and likewise for every kind), and
   delete `addons_gen.go`, `doc.go` and the `go:generate` line.
6. Give `Config` the map (`Map: addons.Map()`) instead of `Addons: addons.All()`.
7. Run `dashygotui check`. A feature that uses a function or variable of the
   `dashboard` package (A2) needs it as a method of `State`; one the map does not
   place is A13.

## [0.4.2] - 2026-11-16

### Added

- **`Page.Session`** does for a page what `View.Session` does for a view: it is
  called when the page becomes the one on screen and returns the function to call
  when it stops being (another page is chosen, or a view opens over it). Use it to
  ask a backend for detail only while the page is visible. A pop-up does not end
  it; quitting does not call the end function. Additive: existing pages are
  unchanged.
- **`Config.Exec`** is the command that hands the terminal to a program for
  `Context.Exec`, a test seam like `Config.Timer`. The default is `tea.Exec`, so a
  running dashboard behaves as before.
- **`dashtest.Driver.Execs` and `Driver.FinishExec`**: under `dashtest`, a command
  given to `Context.Exec` is recorded instead of run. `Execs` lists the waiting
  command lines (`"vi notes.txt"`) and `FinishExec(err)` ends the oldest with that
  outcome, delivering the `TaskResult` the addon expects. Until now a test could
  not get past the point where the dashboard handed the terminal over.

## [0.4.1] - 2026-11-16

### Changed

- The examples say which graphs follow the clock and which follow refreshes. The
  Network graph spans the last 2 minutes of clock time, so it scrolls at the same
  speed whatever the refresh rate; the CPU Waveforms keep the last 120 refreshes and
  speed up with `+`. Their subtitles ("last 2 minutes, by the clock", "last 120
  refreshes, four styles") and comments now say so. The library is unchanged.

## [0.4.0] - 2026-11-16

**Addons are values.** An addon is an unexported top-level value in its own file;
`dashygotui gen` (run by `go generate`) writes `addons_gen.go`, whose `All()` lists
them, and the application passes that list to `New` in `Config.Addons`. There is no
`init()` and no registry. Adding a feature is still one hand-written file. The
decision and its costs are in `docs/DESIGN.md`. This release breaks the API; see
**Removed** and **Migrating from 0.3**.

### Added

- **`Config.Addons`** takes the dashboard's addons as a list. A dashboard with no
  addons at all is valid, so deleting the last addon file keeps it building.
- **`At(site, addon)`** records where an addon is declared, so startup errors name
  that place; without it an error names the addon's index, such as `Config.Addons[2]`.
- **`Hook`** is an addon with `Tick`, `Msg` and `Result` functions.
- **`stdaddons.ThemePicker`, `RefreshRatePicker`, `SpacingMenu`, `DisplayPicker`,
  `BackgroundPicker`, `TransparencyToggle` and `LogView`**: the ready-made addons as
  values, with optional `Hotkey` and `Order` fields.
- **`dashygotui gen`** writes `addons_gen.go`. `-state` names the state type
  (`<import path>.<Type>`) and is recorded in the file's header, so a later `gen`
  needs no flags; `-all` regenerates every list under a directory. A package without
  a `doc.go` gets one with the `//go:generate` line. `dashygotui new` regenerates the
  list and renames a template's Go names after the addon; the agent hook that `init` writes runs
  `gen -all` before the check.
- **Rules A11 and A12** in `dashygotui check`: every addons package has an
  `addons_gen.go` that matches what `gen` writes now (A11), and no `init()` (A12).
  `doc.go` and `addons_gen.go` are exempt from A1, A2 and the one-file rule C1, and
  `make deletion-test` regenerates the list after deleting an addon.
- **`Config.PollTimeout`** (default `DefaultPollTimeout`, ten seconds; negative for no
  deadline). A poll that runs past it fails with an error wrapping
  `context.DeadlineExceeded` and the next poll starts on schedule, so a poll that
  never returns can no longer freeze the dashboard.
- **Poll failures are visible.** While the latest poll failed, the footer shows
  `STALE` in place of the refresh rate, and says `poll failed: <reason>` once when the
  data goes stale (unless an addon's own message is showing).

### Changed

- **Every `OnMsg` hook (now `Hook.Msg`) sees every message.** Before, the first hook
  that returned a command hid the message from the rest, so the outcome depended on
  the order the hooks were registered in. The commands of all hooks are run together.
- **Rule A3** now says what a package-level variable of an addon file must be: one
  unexported addon literal of a named type, never assigned to.
- **`RegistrationError` is now `AddonError`.** Its `Site` is the place `At` recorded,
  or the addon's index in `Config.Addons`.
- The examples and templates declare their addons as values.

### Fixed

- `Context.Refresh` while a poll is in flight now repeats that poll when it ends,
  as `Dashboard.Notify` already did; before, it returned nil and the screen could show
  data read before the change until the next interval. A task that succeeds and is
  not handled by a hook refreshes the same way.
- A task's "working..." message stays up for as long as the task runs. Before, it
  vanished after 30 seconds, and when two tasks ran, the first one ending removed the
  second one's message.

### Removed

- **`Registry`**, `NewRegistry` and all of its methods (`Add`, `Option`, `Widget`,
  `View`, `Shortcut`, `OnTick`, `OnMsg`, `OnResult`, `Validate`), and
  **`Config.Registry`**. Use `Config.Addons`.
- **`stdaddons.Theme`, `RefreshRate`, `Spacing`, `Display`, `Background`,
  `Transparency`, `Logs`, `LogsWith`**, and their **`Setup`** and **`LogOptions`**
  types. Use the value types above.
- **Rule A10** (state captured in `init`): A12 forbids `init`, and A3 forbids
  assigning to an addon value.

### Migrating from 0.3

1. In each addon file, turn `func init() { dashboard.Registry.Add(x, y) }` into
   `var xOption = x` and `var yView = y` (unexported names, one per value).
   `Registry.OnTick(fn)` becomes `var xTick = dashboard.Hook{Tick: fn}`, and
   `stdaddons.Theme(dashboard.Registry, "s", 20, stdaddons.Setup{Hotkey: "m"})`
   becomes `var themeOption = stdaddons.ThemePicker[dashboard.State]{Section: "s",
   Number: 20, Hotkey: "m"}`.
2. Helpers that lived inside `init` become package-level functions and constants;
   name them after their file so two files do not clash.
3. In the dashboard file, delete `var Registry`, add `type Addon =
   dashygotui.Addon[State]` and `type Hook = dashygotui.Hook[State]`, and take the
   addons as a parameter: `Config{Addons: addons, ...}`.
4. Run `dashygotui gen -state <import path of the dashboard package>.State
   ./dashboard/addons` once; it writes `doc.go` and `addons_gen.go`. Add
   `tool github.com/CeeSmag/dashygotui/cmd/dashygotui` to `go.mod`; from then on
   `go generate ./...` keeps the list current.
5. In `main`, replace the blank import with `addons.All()`, passed to the dashboard.

## [0.3.0] - 2026-11-11

Keeps applications on the library's rails: shorter addons, rules that travel with
the module, and checks for both the library and the applications built on it.
Everything is additive except one visible default (see Changed).

### Added

- **Short forms.** `Option.Opens`, `Do`, `Modal` and `Note`; `Shortcut.Opens`, `Do`
  and `Modal` (exactly one of `Run`, `Do`, `Opens`, `Modal`, checked at startup, and
  `Opens` is checked against the registered views). `Option.HotkeyHint` advertises a
  hotkey in the footer.
- **`Registry.Add(...)`** registers any mix of options, shortcuts, views and widgets
  in one call, and the `Addon` interface (an `Addons()` method) lets a type of your
  own stand for several.
- **View declarations.** `View.Entry` (the option that opens the view, with hotkey and
  footer hint), `Items` (a fixed menu, numbered by position), `Follow` (Scroll + Tail
  + panel), `Framed`, `Tag` (a muted header note) and `Session` (start and end
  together).
- **Ready-made settings.** `stdaddons.Toggle`, `Number`, `Pick` and `Text`: a value
  remembered in the `Store`, with badge, pop-up, validation, saving, confirmation and
  an `OnChange` hook.
- **`dashygotui` command** (`cmd/dashygotui`, standard library only):
  `rules` prints the design rules that match the pinned version, `check` lints an
  application's addons (rules A1 to A10, gap markers, allow comments), `new` writes an
  addon from a template, `init` writes AGENTS.md, CLAUDE.md and GAPS.md.
- **`dashtest.Audit`**: one call in an application's tests draws every page and view
  at ten sizes (exact frames, no panic) and in TTY mode (only console-safe
  characters); `WalkOptions` also opens every option. `Dashboard.Outline` describes
  a dashboard's pages, views and options.
- **Docs**: `docs/DESIGN.md` (the charter and the gap protocol), `docs/APP-RULES.md`,
  `docs/COOKBOOK.md`, and a generated `docs/REFERENCE.md` of every field an addon
  fills in.
- **Governance of the library**: an exported-API snapshot (`api/dashygotui.txt`)
  that must change with `CHANGELOG.md`, a generated field reference that must match
  the code, a scan for application vocabulary, `examples/buildwatch` (an unrelated
  second application), a consumer simulation, and a gap issue template.

- **`dashygotui.Local` and `LocalWith`**: state an addon keeps for one dashboard (a
  history, a selection, a counter), instead of a variable captured in `init`, which
  every dashboard in the process shares. `stdaddons.Logs` keeps its viewer this way.
  `make race` now runs the tests in random order.
- **`View.Appended`**: a counter that lets a `Tail` view scrolled back hold its place
  when its body is a bounded history (its length stops changing once full).
- **Startup validation** for the new forms: duplicate numbers in a view's `Items`,
  an option `Key` starting with `ReservedKeyPrefix` ("dashygotui."), and bad
  `stdaddons` settings (empty number range, empty or duplicate `Pick` items, an
  unknown default), reported through the new `Invalid` addon with the call site.
- **`dashygotui check -changed`** applies the one-file rule (C1) to the git change set: a
  change that adds an addon and edits another Go file is reported (advice; `-strict`
  fails). **`dashygotui init -claude`** writes a Claude Code skill and merges a hook that runs
  the check after every edit, keeping the user's other settings.
- **Rule A10** in `dashygotui check`: a variable declared in an addon's `init` and changed
  by a callback (`n++`, `list = append(...)`, `m[k] = v`) is flagged, with
  `dashygotui.Local` as the fix.
- **`dashygotui check` reaches the whole application**: A5, A7 and A8 now apply to every
  file that imports the library, not only to addons, and the rules catch dot-imports,
  `lipgloss.Style{}` literals, `os.Stdout`/`Stderr`/`Stdin`, and escape sequences in
  strings. A docs check requires every Go sample to parse; the examples README counts
  are tested.

### Changed

- A view's footer `Mode` now defaults to its title in capitals (it was `VIEW`).
- The position shown in a panelled view's border is joined to its subtitle with the
  theme's separator, which is ASCII in TTY mode (found by `dashtest.Audit`).
- The examples and templates use the short forms, register with `Registry.Add`, and
  keep their state with `Local`; the example tests no longer depend on test order.
- Showcase tests that worked around process-wide addon state (`oncePerProcess`) are
  gone, and the demo test clears the shared log buffer.

### Fixed

- The showcase's Event Stream numbered every event #2001 once its capped history
  filled (found by running the tests repeatedly); it now counts events ever recorded.

## [0.2.0] - 2026-11-11

Closes the gaps found while moving a real application onto the library. Every
change is additive; v0.1.0 code builds unchanged.

### Added

- **Footer hints you can word and colour.** `Shortcut.Display` writes the key as
  `Ctrl+Q`, and `Shortcut.Tone` (`ToneDanger`, `ToneWarn`, `ToneInfo`, `ToneGood`,
  `ToneMuted`) draws the whole hint in a theme colour. `Option.HotkeyDisplay` and
  `Option.HotkeyTone` do the same for the `(key)` after an option's label.
- **`Page.FallbackWhen func(Size) bool`** for any compact-page rule, such as
  "narrow and short, or very short". `FallbackBelow` stays for the simple case;
  setting both is a startup error.
- **View chrome.** `View.OptionsTitle`, `OptionsSubtitle`, `Header` (extra header
  segments, dropped before the title on narrow terminals) and `Hints` (extra
  footer hints, as `dashygotui.Hint`).
- **`View.Panel`** draws a `Body` inside a bordered panel with a title, a badge
  and a subtitle; a scrolling body shows its position (`rows 12-40 of 310`) in
  the bottom border. `Body` is given the panel's inner size.
- **`Config.StartView`**, a stack of views to open at start, with `OnEnter` and
  `OnLeave` running as if the user had navigated there.
- **`modal.Edit.OnSaved`** chains a follow-up command after a successful `Save`.
- **`modal.Choice`** gains `Badge` (top border), `Intro` (live lines above the
  list), `Rows` (entries recomputed on every frame and key) and `FooterSelect` /
  `FooterCancel`.

### Notes

- Per-dashboard state that must survive polls (a pending restart, a pop-up flag)
  belongs behind a pointer inside `S`; see "State that outlives a poll" in
  `docs/ADDONS.md`.
- An application that keeps its settings elsewhere implements `Store` as an
  adapter; see "Persisted settings".

## [0.1.0] - 2026-11-11

The first release.

### Added

- **Core.** A generic `Dashboard[S]` built from a `Config` and the application's
  single `Registry[S]`. Pages, sections and widgets; numbered options; polling as
  a command; background tasks; hooks (`OnTick`, `OnResult`, `OnMsg`); a `Store`
  interface with JSON-file and in-memory implementations; `Run` returns
  `ExitInfo`.
- **One-file addons.** Options, widgets, views and shortcuts register from
  `init()`. Registration never panics: mistakes, including number collisions, are
  reported together, with `file:line`, when the dashboard is built.
- **Layouts.** Auto, columns, rows, one-over-two, two-over-one and 2x2 grid; four
  spacing gaps; exact output size at any terminal size down to 1x1.
- **Keys.** Number jump across pages, per-option hotkeys, global shortcuts
  (`ScopePages`, `ScopeEverywhere`, including `ctrl+` combinations that work over
  pop-ups), an overridable force-quit, and a configurable `KeyMap`.
- **Pop-ups.** `Edit`, `Confirm`, `Typed`, `Notice`, `Choice`, `Slider`, and the
  `Modal`, `ResultModal` and `ScrollableModal` interfaces for custom ones.
- **Views.** Full-screen views with status, options or a custom body;
  `View.Scroll` for engine-managed scrolling with a scroll bar; `View.Tail` for
  log-style bodies that hold their place; `View.OnEnter` and `OnLeave`.
- **Compact pages.** `Page.Fallback` and `FallbackBelow` draw a read-only
  summary on small terminals.
- **Pushing updates in.** `Dashboard.Notify` and `Dashboard.Attach`; requests made
  during a poll are merged into one more poll.
- **Logs.** The `logs` package: a bounded, concurrency-safe buffer for the
  standard logger and `slog`, a newest-first viewer that holds the reader's place,
  and category tabs switched with a developer-chosen key (`Buffer.In`,
  `stdaddons.LogsWith`).
- **Charts.** Meters, sliders, sparklines, bar graphs, line traces, mirrored
  waves, heat strips and Braille graphs; `WaveScaler`, `Series` and `Resample`;
  and the self-contained `Stream` and `DualStream`.
- **Themes.** Built-in palettes with terminal backgrounds, runtime palette,
  spacing, refresh-rate, glyph and background pickers, a one-key transparent
  switch, and saved settings.
- **TTY mode.** An ASCII-plus-line-drawing symbol set and a 16-colour palette,
  detected for the Linux console (`TERM=linux`) or by `Config.DetectTTY`, and
  switchable at run time.
- **Testing.** The `dashtest` package: a driver with a fake clock and timers, key
  presses, resizes, `Notify`, and screen assertions, with no sleeping.
- **Tooling.** `RULES.md`, architecture guard tests, `make check` (format, vet,
  staticcheck, golangci-lint, govulncheck, race tests, the addon deletion test
  and the template test), CI, addon templates, and two example applications.
