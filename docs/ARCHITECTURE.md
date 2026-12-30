# Architecture

## The idea

A dashboard is a **frame**, **features** and a **map**. The frame (the
`dashboard` package) holds the state, the poll and the short type names. Each
feature is one file of values that says what it does. The map, `addons/addons.go`,
says where everything goes. Nothing is registered: there is no `init()` and no
global state.

```
main.go ──imports──▶ dashboard         State (and its methods), Poll, Run
        └─imports──▶ dashboard/addons  addons.go (Map), *_opt.go *_widget.go *_view.go
                                       *_page.go *_modal.go *_shortcut.go *_hook.go
                                       <sub>_subpage.go <sub>_*_sub{opt,widget,view,modal}.go
addons ──imports──▶ dashboard ──imports──▶ dashygotui
dashboard never imports addons
```

`main` passes `addons.Map()` to the dashboard, which takes it in `Config.Map`. The
map refers to the feature values by name, so a feature that is not placed does
not appear (`dashygotui check` reports it, rule A13), and a placed feature that
is deleted is a compile error at its line in the map.

## Packages

| Package | Role |
| --- | --- |
| `dashygotui` (root) | `Config`, `Map`, `Page`, `Panel`, `Dashboard`, `Addon`, `Hook`, `Context`, `Local` (per-dashboard state of a feature), the Bubble Tea model, keys, `Run` |
| `text` | ANSI- and wide-character-aware width, truncation, padding, wrapping |
| `theme` | `Palette`, the symbol sets (`Glyphs`) and the immutable `Theme` built from them |
| `panel` | bordered panels, labelled rows (`Fields`), stacking, joining, overlay, header and footer fitting |
| `chart` | meter, slider, waveforms (sparkline, bars, line trace, mirrored wave, heat strip, Braille), time series, adaptive wave scaler |
| `logs` | a bounded log `Buffer` (std `log` and `slog`) and a scrollable, newest-first `Viewer` |
| `modal` | edit, confirm, typed, notice, choice, slider pop-ups |
| `stdaddons` | opt-in addons: theme picker, spacing sliders, refresh rate, display mode, background, log view, the one-line settings `Toggle`, `Number`, `Pick`, `Text`, and `Job`, a row for work that takes a while |
| `store` | `Store` implementations: JSON file, in-memory |
| `steps` | opt-in: a `List` of rows to be done in order, and the window that leads through them |
| `dashtest` | terminal-free test driver with a fake clock and timers, and `Audit` |
| `cmd/dashygotui` | the companion command: `rules`, `check`, `new`, `init` (standard library only) |
| `docs`, `templates`, `examples` | the design documents, the addon templates and the starter application, embedded for the command |
| `internal/job` | how a job is started and shown, shared by `stdaddons.Job` and `steps.List` |
| `internal/keylabel` | how a bound key is written in the footer and the pop-ups |
| `internal/pasted` | pasted text as one line, without what nobody can see |
| `internal/polls` | how a setting knows that the state was read after it saved something |
| `internal/views` | how a list of steps knows whether the page of a step is open, and names the way to its window |
| `internal/toosmall` | what is shown on a terminal below the minimum size |
| `internal/guard` | the source-level rules, shared by the library's guard tests and the command |
| `layout` | page arrangement, spacing and edge insets; pure and non-generic (re-exported by the root as `Layout` and `Spacing`) |

Leaf packages (`text`, `theme`, `panel`, `chart`, `layout`) know nothing
about Bubble Tea or application state and are tested without them.

## Why generics, and why there is no global

`Dashboard[S]` is parameterised by the application's state type `S`, so addons
receive a typed `*Context[S]` and never type-assert. An addon is a value of a
generic type (`Option[S]`, `Hook[S]`, ...), and a dashboard is built from a map of
them, so neither the library nor the application needs a package-level registry:
the map is passed in, the way Go code passes its dependencies. A test builds the
map it needs; two dashboards in one program pass two maps. A feature's own state
lives in `Local`, per dashboard, so nothing leaks between them.

## Lifecycle

1. **`New(cfg)`** compiles the map: it walks the pages, their panels and their
   rows in order, expands ready-made addons (one may stand for several rows, or
   bring a view, a shortcut or a hook along), numbers the rows by position, turns
   each sub-page into a view that draws a page, and validates everything
   together: rows with no action, duplicate hotkeys and IDs, reserved keys,
   unknown views. Each problem names its place in the map; all are reported at
   once, wrapped in `ErrInvalidConfig`; nothing panics. `New` reads the map once.
2. **`Run(ctx)`**: starts Bubble Tea. Settings load from the `Store`.

The order of the map is the order on screen.

## Data flow

```
Poll ──(tea.Cmd)──▶ stateMsg[S] ──▶ Update ──▶ model.state ──▶ View ──▶ Render funcs
                                       ▲
              key / tick / task result ┘
```

- Polling is a `tea.Cmd`, not a goroutine with a channel. The result arrives as a
  message and is applied in `Update`.
- **All model state changes happen in `Update`.** Addon callbacks run there (or
  in `View`, read-only). That is why a `Context` must not leave its callback.
- One poll is in flight at a time, and one timer pending; `Refresh()` never
  piles up chains. A refresh asked for while a poll is in flight repeats that
  poll once when it ends.
- Every poll runs under `Config.PollTimeout`. A poll past its deadline is a failed
  poll; one that ignores its ctx is abandoned (its goroutine ends when the call
  returns, into a buffered channel nobody reads). While the latest poll failed the
  footer shows `STALE`.
- **Pushing in from outside.** `Dashboard.Notify()` hands the running program a
  `notifyMsg` (through the `Sender` that `Run` attaches), which polls at once; a
  request made while a poll is in flight sets a flag and one more poll follows,
  so a change is never lost and requests never pile up. The goroutine that calls
  `Notify` is the application's; the library starts none of its own.
- Code running inside `Update` that cannot return a command (the `OnEnter` and
  `OnLeave` hooks of a view, run by `OpenView` and `Back`) queues it, and
  `Update` batches the queue with its own result.
- **Pop-ups are a stack** on the model, each with its scroll offset; what is typed into
  one is in the modal value. The last is on screen and gets the keys. A question is a
  pop-up with a function to go on with and the row it was asked for, so what that
  function starts is recorded against the row. While a callback of a pop-up runs, the
  model remembers whose it is and the stack it began with (`callback`): ready-made pop-ups
  close themselves before they call back, and what the callback for a key pushes then goes
  over them again. The callback for a result does not go back: what was saved is done. A
  result is offered from the top down, each pop-up seeing the stack as if it were on top.
- **A task knows the pop-up that started it**, if that was open then. That one is offered the
  result first. When it has been closed since, the result goes its usual way and then to
  that pop-up as well, for an `OnSaved` must follow every save.
- **A pop-up knows what the user was doing when it came.** It keeps the key pressed last, and
  ignores it while it may be a second press or a held key. When the end of a task opens it,
  and there has been a key since that task (or the first of its chain) began, less than a
  second ago, it ignores all but Esc until a key comes after a pause.
- Time is injectable (`Config.Clock`, `Config.Timer`), which is what lets
  `dashtest` run without sleeping.

## Tasks

They are in `tasks.go`, and what needs the terminal is in `exec.go`.

```
RunTask ──▶ task ──(tea.Cmd: fn, off the loop)──▶ taskMsg ──▶ endTask ──▶ then
             ▲                                       │         or: pop-ups, hooks, footer
             └── firstDoneMsg ◀──(its command)───────┘ when fn returned a RunFirst
```

- **The model holds weak pointers to its tasks.** Only the task's command holds it, so
  one that waits its turn in a `tea.Sequence` counts as under way, and one that an
  action dropped stops counting once it is garbage collected.
- **What has ended is remembered** for `Context.Task`: the last run of each tag. How it
  ended takes next to nothing and is kept for 1000 tags, because a pop-up that saves has a
  tag of its own each time, and those must not push out a backup that failed. What a run
  has written can be a megabyte, so only the last 16 that wrote anything keep it.
- **A row is busy while there is a task of its.** A task belongs to the row whose action
  is running when it starts, and so does one that a `then` or a `Result` hook starts when
  a task of that row has ended. While a row has one, its spinner turns and it does not run
  again. Tasks started from a view or a pop-up belong to no row, nor do those of an action
  that opens a pop-up or leaves its page or view.
- **A result goes one way.** The task's own `then` functions take it if there are any,
  with the footer already showing it. Otherwise the open pop-ups are offered it, then the
  hooks, then the footer.
- **Stopping is a cancelled context** with `ErrStopped` as its cause. The task is under
  way until its function returns; the library cannot end a function that does not listen.
- **Quitting cancels the tasks and waits for them**, for a second at most. A command gets
  its signal from a goroutine of its own, so a program that ended at once would often be
  gone before that, and the command would live on. `Run` counts the task functions that are
  running, off the loop, and waits after Bubble Tea has given the terminal back. A command
  that has the terminal is not one of them: Bubble Tea waits for that itself.
- **What a task writes** goes straight from its goroutine to the `logs.Output` in its
  context, which has a mutex. Nothing of it passes through `Update`, so a command that
  writes 10,000 lines a second does not slow the keys down.
- **A frame is drawn for a task only when it has something new to show.** Bubble Tea draws
  after every message, so a timer that sends one ten times a second is ten frames a
  second. Instead each `Update` arranges for a look a tenth of a second later, off the
  loop: has a task written something, or come a percent further? If so a message goes out.
  If not there is another look, and after ten the message goes out all the same, for the
  time the task has taken. A newer frame makes the look give up. So a task that writes
  without end costs ten frames a second, a silent one costs one, and one that has ended
  none. The spinner turns with the refresh tick, whatever a task writes.

## Steps

`steps.List` is an addon like those an application writes: it returns its rows, a `View` and
a `Hook`, and keeps its state in `Local`. It uses no more of the engine than they can.

```
start ──▶ rights ──▶ goOn ──▶ begin ──▶ working ──▶ proving ──▶ goOn ──▶ ... ──▶ the end
          (a task)     ▲               (its job)   (its Status)  │
                       │                   └────────────┴──▶ fail, which ends the run
                       └── asking ◀── a row that needs the user
```

- **A run is one position and what it waits for**: the work, the status, or the user. The
  tick moves it on, and so does the end of a job. Each step has one turn in a run, so a run
  ends even when two steps undo each other.
- **The task says what happened, the status whether it is done.** The list starts a job
  through `internal/job`, as the job's own row does, with the same tag. So it waits for work
  that was started from the row, and the row shows the work of the list.
- **The window never acts behind the user's back.** The cursor follows the run until the user
  moves it. A row is opened for them only while they look at its step, in no pop-up, and have
  left the keys alone for two seconds, because the next key would answer a question nobody
  has read. A row that shows nothing and acts at once is never opened for them: they press
  Enter on it, and not with a key they pressed before the list came to it. A run that waits
  for the user goes on once the step is done and they are not in the middle of it, in the
  window or not. The engine says through `internal/views` whether the step's page is open.
- **The output belongs to the job's pop-up**, which scrolls and copies it. The window draws
  its last lines in the room below the text.
- **Before the first poll nothing is known**, so nothing is claimed and nothing begins.

## Rendering

`View` builds exactly `rows` lines of exactly `cols` cells, for every size from
0x0 up:

```
dashScreen  = Inset(terminal gap)  [ header, tab bar, page, footer ]
page        = Inset(page gap)      Arrange(panels, layout mode, section gap)
panel       = section → menu rows  |  widget → its Fields, then its Render rows
modal       = Overlay(box) centred, clipped (keeps the keys and bottom border); the top one only
```

- Below 40x10 a "terminal too small" notice replaces the frame, and no key works
  but those that quit.
- `layout.Inset` shrinks a gap whenever it would leave too little room, so no
  setting can overflow a small terminal.
- Layout degrades gracefully: side-by-side panels stack on narrow terminals.
- Width is always measured in cells (`text.Width`), never bytes or runes.
- A widget's `Fields` are asked for once a frame, before the panels are arranged: a panel
  with no `MinHeight` asks for as many rows as it has fields, and draws those.
- The mouse is not captured, so the terminal keeps selection and copy.

## Navigation

- Up/down move within a section; left/right move between sections on a page;
  Tab/Shift+Tab switch pages; each page remembers its cursor.
- **Typing a number jumps to that option on any page.** The option with exactly
  that number wins, wherever it is; without one, the first whose number starts
  with the digits, on the current page before the others. "1" then "2" selects
  `[12]` (a digit that cannot continue the number starts afresh); Enter opens it.
  Nothing opens by accident and there is no timer.
- Numbers are unique across the dashboard, enforced at startup.
- **A row has a name as well**, its ID or that of the view or window it opens, unique among
  rows and views. `New` lists every row once: the tabs' first, then those of each window
  after the first row that opens it. `RowRef` walks back along that order to say how to
  get to a row, so windows that open each other cannot lead it in a circle. `RunRow` runs
  a row through the same function as a key press, for the row's own place, so the row is
  held by its task wherever the user is; a row whose action is running at that moment is
  refused, so two rows that run each other stop.

## Keys

On a terminal too small to draw the dashboard, the Quit and Force keys end the
program at once (without `Config.OnForceQuit`) and every other key does nothing.
Otherwise the dispatch order for a key press is: shortcuts with `ScopeEverywhere`
(even over a pop-up and ahead of the force-quit keys, so an application can
rebind them); the force-quit keys (or `Config.OnForceQuit`); the pop-up on top; the open view; or
the page. In a view or subpage, Back and Quit (`q`) both leave (pop the stack);
Quit only ends the program from a dashboard tab page. On a page: pages-scope
shortcuts, then option hotkeys, then navigation, then typed digits (or, for a
non-digit that nothing claimed, `Config.OnUnboundKey`). Reserved keys
(navigation, digits, and for most shortcuts the force-quit keys) and duplicate
keys are startup errors.

## Symbols and colour modes

Every symbol a renderer draws comes from the theme's `Glyphs`, one of two sets:
Unicode (rounded corners, Braille, `●`, `✓`) and TTY (ASCII plus the straight
line-drawing characters the console font has, shade-block graphs). The set is
picked by `Config.Glyphs`: auto-detected from `TERM=linux`, or forced, or chosen
by the user and saved. In TTY mode the 16-colour `console` palette is the
default unless a palette was chosen, and the choice of palette is kept
separate from the palette in effect, so switching back restores the original.

A palette may carry a `Background` and `Foreground`. The model sets them on the
Bubble Tea `View`, which applies them to the terminal and restores them on exit;
`BackgroundPaint` additionally writes the colour into every cell after every
style reset, for terminals that ignore the request.

## Logs

`logs.Buffer` is a mutex-protected ring that implements `io.Writer`, so
`Divert(log.Default())` points the standard logger at it, and `Handler` gives an
`slog` handler. The `Viewer` shows it newest first and anchors the view to an
entry's sequence number, not a row, which is why new entries do not push the line
being read, and why eviction of the anchor degrades gracefully to the oldest
kept entry. Log text is stripped of control characters before drawing.

Categories are a field on `Entry`, set by `Buffer.In(name)`. The viewer keeps one
anchor per category, so tabs have independent scroll positions, and one
"newest seen" sequence number per category, set when you leave it while live, so
inactive tabs can count what is new. The tab strip is drawn by the viewer and
is the first row of `Rows`; the switch key is the developer's.

## Scrolling views and compact pages

A `View` with `Scroll` has its `Body` run, then run again one column narrower if
the result does not fit, so the engine can draw a scroll bar without the body
knowing. The offset is one integer on the model, reset when the view changes,
and clamped on every key and every frame. A body that `Update` had to build, to
clamp a scroll key or to hold a `Tail` view's place, is what is drawn until the
next message, so a message and its frame build it once; `Update` starts by
dropping it, because the message may change what `Body` returns. A
`Page.Fallback` is decided from the page body size, by the same arithmetic the
renderer uses, so the key handler and the renderer always agree on whether
options are on screen.

## Settings

Theme, spacing, refresh rate and display mode are changeable at run time and
saved in the `Store` under `dashygotui.*` keys. Pickers **preview without
saving** (`PreviewPalette`, `PreviewSpacing`, `PreviewGlyphMode`) and save only
on confirm, so a cursor move
never writes the settings file. The badges of `stdaddons.Toggle`, `Number`, `Pick`
and `Text` read the `Store` once per refresh tick, and again after a change made
from a row, because a frame is drawn after every message and a `Store` may parse a
file on every `Get`. For one that the application keeps, the state is as old as the
last poll. So the row shows what was saved until a poll that began after the save
has succeeded: the dashboard numbers its polls, and a refresh asked for during a poll
means the next one. The JSON file store writes atomically
(temp file and rename) with mode 0600, and moves an unreadable file aside
rather than overwriting it.

## Not included

Addon-defined pages (pages are declared in the dashboard file) and mouse support. A
third-party chart library ([ntcharts](https://github.com/NimbleMarkets/ntcharts)) is
deliberately not a dependency: it is large, ties the module to a Bubble Tea version, and
does not follow the theme's glyph sets. Its charts can still be used inside any widget,
because a widget's `Render` returns plain strings.

## Governance: keeping the design on the rails

The library's value is that applications stay small. Four mechanisms keep it so,
for the library and for the applications built on it (the charter is in
`DESIGN.md`):

- **One rule engine.** `internal/guard` holds every source-level rule as a small
  function over parsed Go. The library's own guard tests (`arch_test.go`) and the
  `dashygotui check` command use the same code, so what the library demands of
  itself and of an application cannot drift apart.
- **The command travels with the module.** `cmd/dashygotui` embeds the design
  documents and the addon templates (`docs.FS`, `templates.FS`), so `go run
  ...@<version> rules` always prints rules that match the API an application
  compiles against. `init` writes the instruction files, `new` scaffolds a feature
  and says where it goes in the map, `check` lints. `new app` copies
  `examples/starter`, an example that is compiled, checked and audited like the
  others, with its import path changed: there is no second copy to keep right.
- **The library governs itself.** `api/dashygotui.txt` is a snapshot of the exported
  API (a change needs `CHANGELOG.md`: `make api-check`); `docs/REFERENCE.md` is
  generated from the field doc comments and must match; a scan rejects application
  vocabulary in the library; `examples/buildwatch` is an unrelated second
  application that must pass the same checks.
- **The consumer simulation** (`scripts/consumer-test.sh`) builds a throw-away
  application on the working tree, scaffolds and places every feature kind, requires
  a clean `check`, and requires `check` to fail on a bad feature for each rule. Then
  it goes a newcomer's whole way, from an empty folder and with the commands the
  README prints.

`dashtest.Audit` covers rendering for an application: every page and view at ten
sizes, exact frames, and only console-safe characters in TTY mode.
