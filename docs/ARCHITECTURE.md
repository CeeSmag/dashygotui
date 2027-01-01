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
| `chart` | meter, progress bar, slider, waveforms (sparkline, bars, line trace, mirrored wave, heat strip, Braille), time series, adaptive wave scaler |
| `logs` | a bounded log `Buffer` (std `log` and `slog`) and a scrollable, newest-first `Viewer` |
| `modal` | edit, confirm, typed, notice, choice, slider pop-ups |
| `stdaddons` | opt-in addons: theme picker, spacing sliders, refresh rate, display mode, background, log view, the one-line settings `Toggle`, `Number`, `Pick`, `Text`, and `Job`, a row for work that takes a while |
| `store` | `Store` implementations: JSON file, in-memory |
| `steps` | opt-in: a `List` of rows to be done in order, and the window that leads through them |
| `dashtest` | terminal-free test driver with a fake clock and timers, and `Audit` |
| `cmd/dashygotui` | the companion command: `rules`, `check`, `new`, `init` (standard library only) |
| `docs`, `templates`, `examples` | the design documents, the addon templates and the starter application, embedded for the command |
| `internal/find` | looking for something in a list: the text that is typed, the things that have its words, and which come first |
| `internal/harmless` | text from elsewhere without what would do something to the terminal: escape sequences, control characters, marks that turn its direction |
| `internal/job` | how a job is started and shown, shared by `stdaddons.Job` and `steps.List`; its pop-up is in `popup.go` |
| `internal/keylabel` | how a bound key is written in the footer and the pop-ups |
| `internal/link` | web addresses in a text: which they are, and how they are wrapped and made something to click on |
| `internal/pasted` | pasted text as one line, without what nobody can see, also typed into a search |
| `internal/place` | where the panels of a page go, and which are on screen when they do not all fit |
| `internal/polls` | how a setting knows that the state was read after it saved something |
| `internal/qr` | a text as a QR code, and how much room it takes |
| `internal/said` | what the ready-made addons say about a key only, and how a secret is taken out of a text |
| `internal/scroll` | what does not all fit: which rows are on screen, where the movement keys lead, the scroll bar and the position in the border |
| `internal/views` | how a list of steps knows whether the page of a step is open, and names the way to its window |
| `internal/work` | what work is under way and how it looks: what the ready-made addons tell the engine of it, and the line and the bar that the pop-up of a job and one that saves have in common |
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
  ignores it while it may be a second press or a held key. When it came by itself, and not while a
  key press was handled, it takes no Enter for 0.7 seconds (`hasty`); a pop-up that turns to how its
  work has ended counts as one that came then (`Where.Anew`). The Enter that closes it then does nothing
  behind it, as the key that opens a page does nothing there (`again`). When the end of a task opens it,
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
  that has the terminal is not one of them: Bubble Tea waits for that itself. A job that must
  finish has a context that nothing cancels and is counted by itself: for it `Run` waits without
  a limit. None begins once the context of `Run` is cancelled or the user has left.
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
  none. The spinner of a row turns with the refresh tick, whatever a task writes.
- **What moves in a pop-up is drawn at each look**, ten times a second, and only while it is on
  screen: a pop-up says that it has something of the kind, and for which task (`Where.Shows` in
  `internal/views`), and `follow` asks for the one on top. Where a piece of the bar is, and how the
  spinner stands, goes by the time the task has taken on the dashboard's clock. So nothing has to be
  counted, a frame more or less changes nothing, and a test sees exactly one picture.
- **A job that takes longer than half a second shows itself** (`showSlow`): the engine runs its row
  once more, which is what a user does who wants to see how it goes. The job has said which row that
  is (`work.Job.Row`); a list of steps says none. A task remembers what was on screen when it, or the
  first of its chain, began (`whereabouts`): the page or view, and the pop-up. Only a user who is there
  still is waiting for it, and the row may be anywhere. It is settled once for each task, at the first
  message after that half second, which a look sends in time, and one that a pop-up has shown already,
  which the user may have hidden, is not shown again. The clock of a task that asks for a
  command begins anew when that has given the terminal back, and so does this.
- **The pop-up keeps its height while the work goes on.** It has room for the last lines of output
  before there are any, and grows only for steps that nobody had announced, by some rows at once. In
  a small window the steps around the one under way stay, and the bar. The details are a pop-up of
  their own over it, so that Esc leads back and each has its own place in its text.

## Leaving

It is in `leave.go`. After every message `attend` looks at what is under way and has a name:
runs of a list, and tasks with a job, a row or a message. From that come the question, the end
of the waiting, and the title of the terminal.

- **`internal/work` is how the library's own addons say what they do**, since a `Context` has no
  words for it: a job its label, its row and whether it must finish, a list how its run stands, what it
  needs and how it has ended. The row of a job also says there what Enter does with it now, for
  the help screen.
- **The question is not one of the pop-ups.** An application that closes or replaces those at
  the end of its work would take it away, and the dashboard would never close. A pop-up that
  comes later is drawn over it and has to be closed first. `ModalDepth` counts the question, so
  that nobody opens anything under the user's hands; `views.Where.PopUps` does not, for a list
  that goes on beneath it and for the pop-up of a job that has failed.
- **`Context.Quit` returns a command that sends a message**, so that in a `tea.Sequence` it looks
  at what is under way when its turn has come. It knows whether a key was the reason. If not,
  nobody may be there to answer: the dashboard waits and asks nothing.
- **Only what the question offers is an answer**, and not in the first 0.7 seconds after it has
  come up or has turned to something else, unless nothing is left to lose. Esc always is one.
- **Only a question that can be seen is answered.** `onKey` gives it every key before anything of
  the application's (`answer`), and a force-quit key then insists (`insist`). Any other way to
  quit ends in `goAway`, which only ever asks: a question that a pop-up has come over is brought
  to the front.
- **What a key of a table does is a row of its own** (`rowID`), made of the panel, the thing and
  the key, so that it is busy as a row is. It carries its name, which no map has.

## Messages

It is in `said.go`. `say` shows a message in the footer and keeps it, `setFlash` only shows it:
that is for hints about a key and for the pending message of a task.

- **What is kept is bounded** by number and bytes, the errors apart from the others, so that a
  slider does not push out a failed backup. It is on no disk: what is said can be private.
- **A message is counted or replaced, not repeated.** The end of a job is said twice, by the task
  and then with the name of the job: a later message of the same `Update` with all the words of
  the last one takes its place. A poll that fails is one entry whatever numbers are in its error,
  and is news only when the failure before it was a minute ago.
- **Keys are all that is known of whoever sits there.** So `sawErrors` runs for every key press,
  before anything else, and settles which errors have been seen; its comment has the rules. The
  footer may be covered by a high pop-up, or by the notice that the terminal is too small.
- **Secrets are taken out where words come in**: the result of a task (`endTask`), the error of a
  poll, and every message (`wording`). What is behind that, such as the question whether to leave, a
  hook or the title of the terminal, cannot show one. What a task writes comes in off the loop, the
  names of its steps too, so those are seen to where the library draws or copies them (`job.Shown`);
  an application that draws a `Task`'s `Output` itself has it as it was written. An error keeps
  its type (`errors.As`) and only its text changes. An editor hands its value over as soon as it
  is accepted, and what was there before; a `Secret` setting is asked for its present value each
  time, so that the first poll cannot name it either.
- **The mark is drawn beside the hints, not as one of them**, because a message takes the place of
  those, and may stay for as long as a task runs.

## Steps

`steps.List` is an addon like those an application writes: it returns its rows, a `View` and
a `Hook`, and keeps its state in `Local`. It uses no more of the engine than they can.

```
start ──▶ goOn ──▶ begin ──▶ working ──▶ proving ──▶ goOn ──▶ ... ──▶ the end
           ▲               (its job)   (its Status)  │
           │                   └────────────┴──▶ fail, which ends the run
           └── asking ◀── a row that needs the user
```

- **A run is one position and what it waits for**: the work, the status, or the user. The
  tick moves it on, and so does the end of a job. Each step has one turn in a run, so a run
  ends even when two steps undo each other.
- **The task says what happened, the status whether it is done.** The list starts a job
  through `internal/job`, as the job's own row does, with the same tag. So it waits for work
  that was started from the row, and the row shows the work of the list. Rights are the job's
  too: the first one asks, when its turn comes, and the others find them there.
- **The window never acts behind the user's back.** The cursor follows the run until the user
  moves it. A row is opened for them only while they look at its step, in no pop-up, and have
  left the keys alone for two seconds, because the next key would answer a question nobody
  has read. A row that shows nothing and acts at once is never opened for them: they press
  Enter on it, and not with a key they pressed before the list came to it. A run that waits
  for the user goes on once the step is done and they are not in the middle of it, in the
  window or not. The engine says through `internal/views` whether the step's page is open.
- **The output belongs to the details of the job**, which scroll and copy it. The window draws
  its last lines in the room below the text.
- **Before the first poll nothing is known**, so nothing is claimed and nothing begins.

## Rendering

`View` builds exactly `rows` lines of exactly `cols` cells, for every size from
0x0 up:

```
dashScreen  = Inset(terminal gap)  [ header, tab bar, page, footer ]
page        = Inset(page gap)      place.Scroll(panels, layout mode, section gap, top, focus)
panel       = section → menu rows  |  widget → its Fields, then its Render rows or its Table
modal       = Overlay(box) centred, clipped (keeps the keys and bottom border); the top one only
```

- Below 40x10 a "terminal too small" notice replaces the frame, and no key works
  but those that quit.
- A `Confirm`, a `Typed`, an `Edit` and a `Slider` are drawn for the height there is (`tall`
  in the `modal` package): the text scrolls, and the field, an error and the keys stay. They
  scroll themselves, in `HandleKey`, and are no `ScrollableModal`: of that one the dashboard
  takes every key bound to scrolling, and here it may be a letter that is typed, or the `y` of
  an answer. A `Choice` moves its highlight, and cuts a long help short instead.
- **A question knows whether its end was on screen** (`question` in the `modal` package). It is
  noted while the box is laid out, for a key and for a frame, and never taken back. The row that
  says `Enter More` takes as many rows as the one it stands for, so that the end stays where it is.
  The key that gets there counts as the one that opened the pop-up (`views.Where.Again`), so
  that holding it down accepts nothing. The window of a list of steps does the same.
- A `Choice` notes the entry that the highlight is on, and not only its place, and looks for it
  in what `Rows` returns, for each key and each frame (`follow`).
- **Whatever may hold more than fits asks `internal/scroll`** which rows are shown and where a
  key leads, and draws its panel with `scroll.Box`: the keys, the bar and the position are the
  same in a view, a pop-up, a choice, the log view and the folder picker. A list shows its
  cursor in the middle, so rows that come in above it move nothing.
- The text of a `Notice` and what the window of a list of steps says are wrapped by
  `internal/link`, not by `text.Wrap`: the lines are the same, and each piece of an address in
  them leads to the whole of it. What a `Notice` shows, copies and draws as a code is one string,
  cleaned once.
- `layout.Inset` shrinks a gap whenever it would leave too little room, so no
  setting can overflow a small terminal.
- Layout degrades gracefully: side-by-side panels stack on narrow terminals.
- Panels above each other get the height they want (`place.Panel.Want`), if that is no more
  than a fair share, and at least what they need (`Need`). What one leaves goes to those that
  want more, and what nobody wants to the last; a grid of two rows is cut as near the middle
  as suits both halves. `layout.Arrange` is the same without a need, so it never scrolls.
- **A page scrolls when its rows of panels need more than there is**, by whole rows, each as
  high as it wants. Only the last one on screen may be cut short, to no less than it needs,
  and PgDn then goes on with that one. `internal/place` holds all of the arithmetic and no
  state: it is told where the page begins (`cursor.top`) and which panel has the focus, and
  corrects the beginning when that panel would not be on screen. So a frame is right whatever
  the size of the terminal has become, and only what is on screen is drawn.
- What does not fit in a panel is never left out without a word: `scroll.Box` draws the bar
  and the position in its border, for a list as for a widget.
- What only a colour says is lost on many terminals and for some people: a full and an empty
  cell of a meter are different symbols, and a status has its mark.
- **The help of the highlighted row takes only empty rows** (`rowHelp`): a panel does not ask
  for height because of it, and it is drawn after the rows have their places. It is whole, or
  its first sentence, or not there.
- Width is always measured in cells (`text.Width`), never bytes or runes.
- A widget's `Fields` are asked for once a frame, before the panels are arranged: a panel
  with no `MinHeight` asks for as many rows as it has fields, and draws those.
- **A table hides the type of its things.** A `Widget` or a `View` holds a `Table[S, R]` as a
  `tableOf[S]`, and where one is on screen there is a `list`, which has no type parameter: the
  model keeps those of a page beside its other cursors. After every message `sync` takes the
  list from the state, finds the cursor's thing in it by its `Key`, and notes how wide the texts
  are, anew when the user comes back to the page; drawing only reads that, so a frame, a key and the thing that Enter opens are of the same
  list, whatever `Rows` returns next. It looks at the rows around the cursor and at a hundred
  others, so 5,000 cost what 20 do.
- The mouse is not captured, so the terminal keeps selection and copy.

## Navigation

- Up/down move within a panel; left/right move between the panels of a page that have
  rows or a table; Tab/Shift+Tab switch pages.
- **Panels are counted in one way**, from 0 over all of a page, widgets too. `look` says what
  is where: which panels are on screen, how large, and which rows of each. It works that out
  as a frame does and draws nothing, so a key press costs no frame. `setCursor` goes to a row
  of a panel and brings it into view; everything that jumps ends there.
- **The focus is chosen or given** (`cursor.given`). One the user has chosen stays on screen,
  and the page goes with it. Until then `holdFocus` gives it, after every message, to the
  first panel on screen that has rows or a table, also an empty one, so a page opens at its start, and stays there when its
  widgets grow with the first poll. With no such panel on screen nothing has the focus, and
  Enter does nothing.
- **The cursor stays where it was** (`cursor` in the model): in a panel the focus has left,
  which goes on showing the same rows; on a page while another is on screen; and on a page or
  window beneath a view that was opened from it. It outlasts the rows, which a page that shows
  its `Fallback` does not have. A window opened anew starts at its first row.
- **The cursor of a table goes by the thing, not by the row.** When the thing has gone, the list
  shows one row more than there are things, between those that were beside it. A list that the
  user has not moved in has no thing yet, only a first row. A view that is a table is compiled to
  a page with one panel, so all of this is the same there; only that view finds in its table.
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
program (without `Config.OnForceQuit`; while something is under way, at the second press) and
every other key does nothing.
Otherwise the dispatch order for a key press is: the question whether to leave, while it is on
screen; shortcuts with `ScopeEverywhere`
(even over a pop-up and ahead of the force-quit keys, so an application can
rebind them); the force-quit keys (or `Config.OnForceQuit`); the
pop-up on top; the open view; or
the page. After a pop-up has closed by itself the page takes no key for 0.7 seconds (`justShut`). In a view or subpage, Back and Quit (`q`) both leave (pop the stack);
Quit only ends the program from a dashboard tab page. On a page: pages-scope
shortcuts, then option hotkeys, then navigation, then typed digits. A key that nothing has
claimed comes last to those that help the user find their way (`wayKeys` in `help.go`), and
then to `Config.OnUnboundKey` or the library's own answer. Reserved keys
(navigation, digits, and for most shortcuts the force-quit keys) and duplicate
keys are startup errors.

**The keys of `wayKeys` give way**, so they are not reserved: being last, one never takes a key
from the application. The footer, the help screen and the answer to an unknown key all name the
key that `offered` finds, and none when the application has it. A key that a view takes in its
`Keys` is known only from its `Hints`. A row in that list is all it takes for a new one: the key,
what the footer calls it, how the help lists it, and what it opens.

The footer names only keys that work. While a pop-up is open, which names its own, those
are the `ScopeEverywhere` shortcuts and the force-quit key. `[?]` is always among the hints of a
page or view (`fitHints`), and the name of the screen is cut short for it and for the way out.

**The help screen is a pop-up without state** (`helpScreen`). It asks the page or view behind it
on every frame, with the functions that draw that and handle its keys, so it cannot say anything
else than they do. As a pop-up it takes every key, and nothing behind it moves.

**The search is a pop-up as well** (`finder` in `find.go`). `targets` lists what there is when it
opens, by walking the map as `placed` does, with the panel and the row of each as the cursor counts
them; `internal/find` says what has the words and how well. The order is made when the text
changes, and the only thing that can change while the box is open is the size of the terminal:
`shown` leaves out, on every frame, what its page has no room to show. `visit` goes to an entry with
the functions that any other way there uses (`gotoPage`, `openView`, `setCursor`), opening a window
only when it is not open yet. Where the application sends the user somewhere else on the way, from a
`Session` say, it stops: no row is highlighted that only has the same place.

Whatever brings the user to another page, window or view by a key (`openView`, `GotoPage`,
`Context.Back`, the search) notes that in `arrived`. The screen is then deaf to that key while it is
held down or pressed twice, as a pop-up is to the key that opened it. The keys that lead out, and
those that turn the pages, are not among them.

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

## Looking for something

`internal/find` has the two halves of it. A `Field` is the text while it is typed: it takes
the keys that type and leaves the others to the list. A `Query` is that text as words, and
ranks one thing at a time by its name and its other texts. Upper case and accents are folded
on both sides into a buffer that is kept, so a list of 5,000 costs a millisecond or two for
each key and frame while something is looked for, and nothing before that. Nothing is
remembered between frames: a list may change on each. `find.Key` is the one place that says
which key it is.

## Scrolling views and compact pages

A `View` with `Scroll` has its `Body` run. In a panel the scroll bar is in the border;
without one the `Body` is run again one column narrower if the result does not fit, so
the engine can draw a scroll bar without the body knowing. The offset is one integer on
the model, reset when the view changes, and clamped on every key and every frame. A body
that `Update` had to build, to clamp a scroll key or to hold a `Tail` view's place, is
what is drawn until the next message, so a message and its frame build it once; `Update`
starts by dropping it, because the message may change what `Body` returns. A
`Page.Fallback` is decided from the page body size, by the same arithmetic the renderer
uses, so the key handler and the renderer always agree on whether options are on screen.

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
sizes, exact frames, and at each only console-safe characters in TTY mode. It gets there with
keys of its own, added to those that the application has bound.
