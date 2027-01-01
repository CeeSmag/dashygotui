# Field reference

Generated from the doc comments of the types an addon author fills in. Do not edit: change the
comment in the code and run `go test -run TestReferenceIsCurrent -update-api .`.
For when to use what, read `COOKBOOK.md`; for the narrative, `ADDONS.md`.

## Package dashygotui

### `Config`

Config describes a dashboard. Map is required; the rest have sensible defaults.

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title names the application in the header and the terminal window title. While work takes longer than a moment, that begins with how it goes: "13% Back Up Now - My App". |
| `Map` | `Map[S]` | Map is what the dashboard contains and where: its pages, their panels and rows, and the dashboard's shortcuts and hooks. An application writes it in addons/addons.go. Required: it needs at least one page. |
| `Poll` | `func(ctx context.Context) (S, error)` | Poll fetches the application state. It is called at Interval, in the background, and once at start. When nil the state stays Initial and nothing is polled. |
| `Initial` | `S` | Initial is the state before the first poll returns: what the dashboard shows, and what a key pressed or a start view opened in that moment sees. Put there what is known before polling, such as the handles to the services the state carries, so nothing reads them empty. Context.Ready stays false until the first poll succeeds. Optional; the zero value of S by default. |
| `Interval` | `time.Duration` | Interval is how often the dashboard refreshes. Default one second. The user can change it at run time; the choice is kept in Store. |
| `PollTimeout` | `time.Duration` | PollTimeout is the deadline of one Poll call. Default ten seconds; a negative value means no deadline. A poll that runs past it counts as failed, with an error wrapping [context.DeadlineExceeded], and the next poll starts on schedule. Poll should return when its ctx is done; a call that ignores it is abandoned and its result is discarded, so Poll may be called again while an abandoned call is still running. |
| `Header` | `func(*Context[S]) []panel.Segment` | Header returns the segments of the header strip. Lower priorities are dropped first on narrow terminals and the first is never dropped. The default shows Title and a clock. |
| `StartView` | `[]string` | StartView is a stack of view IDs to open at start, bottom first: the last is the one on screen and Back walks down the rest and then to the pages. Each is opened as if the user had, so OnEnter and OnLeave run. Optional. |
| `Store` | `Store` | Store keeps settings between runs. The default is in-memory. |
| `Palettes` | `[]theme.Palette` | Palettes are extra colour palettes offered next to the built-in ones. |
| `Palette` | `string` | Palette is the ID of the palette used when the user has not chosen one. Default [theme.DefaultID]. |
| `Glyphs` | `GlyphMode` | Glyphs selects the symbol set. The default, [GlyphsAuto], uses the TTY set when the environment looks like the Linux console and the Unicode set otherwise; the user's choice, saved in Store, wins over it. |
| `Background` | `BackgroundMode` | Background says how a palette's background colour reaches the terminal. The default sets the terminal's own colours. It is the mode the dashboard starts in; the user's saved choice (see stdaddons.Background) wins over it. Use [BackgroundOff] to never touch the terminal's colours. |
| `DetectTTY` | `func() bool` | DetectTTY decides what [GlyphsAuto] means, replacing the built-in check of the environment. Use it for a test the library cannot make for you, such as asking the operating system whether the terminal is a Linux virtual console. Optional. |
| `Getenv` | `func(string) string` | Getenv reads environment variables for glyph auto-detection. Default [os.Getenv]; tests inject their own. |
| `OnForceQuit` | `func(*Context[S]) tea.Cmd` | OnForceQuit is called instead of quitting when a force-quit key is pressed (ctrl+q and ctrl+c by default), for example to open a "Stop and exit?" confirmation. Open that with [Context.PushModal]: the user may be typing something, which [Context.OpenModal] would throw away. Pressed again, the key opens it afresh, not twice. Return the command to run. It is not called while the terminal is too small to draw the dashboard: the key then quits. A [Context.Quit] in it asks first while something is under way, as the key does without it. While that question is on screen the key is an answer to it, and this is not called. Optional. |
| `OnUnboundKey` | `func(*Context[S], string) string` | OnUnboundKey is called when a key on a page or in a view is not bound to anything (not a shortcut, hotkey, navigation key, digit jump, quit, rate change, the help or the search). Return a non-empty string to show it as a footer hint, or "" to stay silent. Without it the hint says that the key does nothing here, and which ones are for help and to find something. Neither takes the place of an error in the footer. Digits that match no option still show the built-in "No option" flash and do not call this. Optional. |
| `Keys` | `KeyMap` | Keys overrides the default key bindings. Unset bindings keep their defaults. |
| `Spacing` | `*Spacing` | Spacing overrides the default spacing; the user's saved choice in Store wins over both. |
| `AltScroll` | `bool` | AltScroll asks the terminal to turn the mouse wheel into arrow keys while the dashboard is up, which keeps text selection with the terminal. It is off by default. |
| `Clock` | `func() time.Time` | Clock supplies the current time. Default [time.Now]; tests inject their own. |
| `Timer` | `func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd` | Timer creates the command that delivers a message after d. Default [tea.Tick]. It is a test seam: the dashtest package substitutes timers it can fire on demand, so tests never sleep. While a task runs it is also called off the update loop. |
| `Exec` | `func(cmd tea.ExecCommand, done tea.ExecCallback) tea.Cmd` | Exec creates the command that hands the terminal to cmd and, when it ends, delivers done's message: what [Context.Exec] runs. Default [tea.Exec]. It is a test seam: the dashtest package records the command instead, and the test decides how it ends. |

### `Map`

Map is what a dashboard contains and where: its pages, the panels on each page, the rows in each panel, and the keys and hooks that belong to the whole dashboard. An application writes it in one file (addons/addons.go), so the map is the only place anything is placed; an addon says only what it does. Give it to [New] in [Config.Map].

| Field | Type | What it does |
| --- | --- | --- |
| `Pages` | `[]Page[S]` | Pages are the dashboard's tabs, in tab order. At least one is required. |
| `Shortcuts` | `[]Shortcut[S]` | Shortcuts are the keys that work on every page, or everywhere. |
| `Hooks` | `[]Hook[S]` | Hooks react to ticks, messages and task results for the whole dashboard. |
| `Views` | `[]View[S]` | Views are views with no row of their own: opened by a shortcut, by an option's Opens, by [Context.OpenView] or by [Config.StartView]. Each needs an ID. A view placed as a row of a panel is not listed here. |

### `Page`

Page is a tab of the dashboard, in [Map.Pages], or a sub-page: a page placed as a row of a panel, which the row opens full-screen. Its Panels are what it shows.

| Field | Type | What it does |
| --- | --- | --- |
| `ID` | `string` | ID is the name [Context.GotoPage] uses for a tab, and [Context.OpenView] and [Config.StartView] for a sub-page. Optional; unique when set. |
| `Title` | `string` | Title is the tab label, and the header of a sub-page. Required for a tab; a sub-page's defaults to its Row's Label. |
| `ShortTitle` | `string` | ShortTitle is used when the terminal is narrower than 100 columns. |
| `TinyTitle` | `string` | TinyTitle is used when the terminal is narrower than 75 columns. |
| `Help` | `string` | Help says in a sentence or two what the page is for. The help screen begins with it. That of a sub-page defaults to its Row's Help. Optional. |
| `Layout` | `Layout` | Layout arranges the page's panels. The zero value is [LayoutAuto]. |
| `Badge` | `func(*Context[S]) string` | Badge is shown after the title on the active tab. Optional. |
| `Fallback` | `func(*Context[S], Size) []string` | Fallback draws a compact version of the page for terminals too small for the full layout, such as a one-panel summary. It receives the size of the page body and returns its rows; the dashboard draws them in a panel titled with the page's Title. While it is shown, the page's options cannot be selected (the page is read-only) and number keys skip it. Optional; FallbackBelow says when it applies. |
| `FallbackBelow` | `Size` | FallbackBelow is the page body size under which Fallback is used: when the body is narrower than Cols or shorter than Rows. A zero field is ignored. Fallback needs FallbackBelow or FallbackWhen, not both. |
| `FallbackWhen` | `func(Size) bool` | FallbackWhen decides for any rule FallbackBelow cannot say, such as "narrow and short, or very short". It receives the size of the page body. Fallback needs FallbackBelow or FallbackWhen, not both. |
| `Session` | `func(*Context[S]) (end func())` | Session is called when the page becomes the one on screen and returns the function to call when it stops being: when the user moves to another page or opens a view over it. Coming back starts a new session. Use it for work that only matters while the page is visible, such as asking a backend for more detail. Like [View.Session], it is not called when the dashboard quits, and a pop-up over the page does not end it. Optional. |
| `Panels` | `[]Panel[S]` | Panels are what the page shows, in order: each a widget or a list of rows, arranged by Layout. Where one would get less than three rows of its own the page scrolls, and says which panels are not on screen. |
| `Row` | `Option[S]` | Row is the row that opens the page when the page is placed as a row of a panel: a sub-page, a window the row opens. It is an ordinary option, often declared in a feature file of its own (diag_subpage.go), with a Label, Status, Badge, Note or Help; its action is opening the page, so it sets no Run, Do, Opens or Modal. A tab has no row. Optional. |

### `Panel`

Panel is one bordered panel of a page: one widget, or a list of numbered rows. Set Widget or Items, not both.

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the panel's top border. Required for a list of rows; for a widget it replaces the widget's own Title. |
| `Subtitle` | `string` | Subtitle is shown in the bottom border. For a widget it replaces the widget's own Subtitle. Optional. |
| `Badge` | `func(*Context[S]) string` | Badge is shown in the top border, already styled. A list of rows shows a count, "[3 options]", by default; for a widget it replaces the widget's own Badge. Optional. |
| `Noun` | `string` | Noun is the word the default count badge counts, "option" by default. |
| `Number` | `int` | Number is the number of the first row; the rows after it count up from there. Without it the panel's rows continue from the rows before them, or start at 1. Optional. |
| `Widget` | `Widget[S]` | Widget is the panel's widget. Optional. |
| `Items` | `[]Addon[S]` | Items are the panel's rows, top to bottom: an [Option], a [View] (the row opens it), a [Page] (the row opens it as a sub-page), or a ready-made setting such as one from package stdaddons. |

### `Option`

Option is one numbered row of a panel: what happens when it is opened, and how its row reads. The map places it in a panel's Items; its position there is its number, and the map gives it a hotkey with [Hotkey].

| Field | Type | What it does |
| --- | --- | --- |
| `Label` | `string` | Label is the row text. Required. |
| `ID` | `string` | ID is the name other features use for the row: in a text with [Context.RowRef], or to run it with [Context.RunRow]. It is unique among the rows, views and windows. A row that opens a [View] or [Page] goes by that one's ID and needs none. Optional. |
| `Badge` | `func(*Context[S]) string` | Badge returns the row's current state, already styled, such as "[ON ✓]". While a task of the row says how far it is, that is shown instead: "[63%]". On a narrow panel the end of a long one is cut off before the Label is, so put what matters first. Optional. |
| `Status` | `func(s S) Status` | Status says how what the row is about stands, read from the state. It is drawn as the row's badge when Badge is not set, cut short on a narrow panel, and is what a list of steps (steps.List) goes by. It runs on every frame, and nothing is drawn until the first poll has succeeded, if there is a [Config.Poll]. Optional. |
| `Note` | `string` | Note is fixed, muted text shown in place of a badge, drawn "[Note]". It is ignored when Badge or Status is set. Optional. |
| `Help` | `string` | Help says in a sentence or two what the row is for: what it does for the person who reads it, not how. It is shown while the row is highlighted, below the rows of the panel where that has empty ones: all of it, or its first sentence when there is no room for more. The help screen ([KeyMap].Help) shows it at any size, and a list of steps as well. Optional. |
| `Run` | `func(*Context[S]) tea.Cmd` | Run is called when the user opens the row. Return the command to run, or nil. |
| `Do` | `func(*Context[S])` | Do is Run for an action with no command to return. |
| `Opens` | `string` | Opens is the ID of a registered [View] to open. It is checked at startup, so a mistyped ID is an error rather than a message at run time. |
| `Modal` | `func(*Context[S]) Modal[S]` | Modal returns a pop-up to open, such as a [modal.Confirm] or a notice. |
| `Ask` | `func(*Context[S]) Modal[S]` | Ask returns a question to put before Run or Do: a [modal.Confirm] with no OnAccept, say, or nil when there is nothing to ask this time. See [Context.Ask]. Optional. |

### `Widget`

Widget is a panel that shows something: a chart, a gauge, a status readout, or a list of things, its Table. The map places it as a panel of a page ([Panel].Widget).

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the panel's top border. Required. |
| `Subtitle` | `string` | Subtitle is shown in the panel's bottom border. Optional. |
| `MinHeight` | `int` | MinHeight is the height in rows, borders included, the widget would like when panels are stacked. It defaults to what Fields and Table need, and with a Render to 11 or more. It follows the number of fields, not what they say, so give a field that comes and goes its place all the time. |
| `Badge` | `func(*Context[S]) string` | Badge returns the state shown in the top border, already styled. Optional. |
| `Fields` | `func(*Context[S]) []panel.Field` | Fields are the labelled rows of a status panel: names, values and meters, lined up and fitted to the panel by [panel.Fields]. It is called once a frame. A widget needs Fields, Render or Table. |
| `Render` | `func(*Context[S], Size) []string` | Render returns the panel's body rows for the given inner size. Rows wider than the width are truncated and missing rows are left blank, but returning exactly the right size is faster and clearer. A widget does not scroll: when it returns more rows than fit, its border says so, "rows 1-4 of 9". With Fields it draws below them, a graph say, in the rows they leave, and is not called when they leave none. |
| `Table` | `tableOf[S]` | Table is a [Table], in place of Render. The user moves in it as in a panel of rows, and opens a thing with Enter. With Fields it stands below them. The Badge defaults to how many things there are, "[14]". |
| `Tick` | `func(*Context[S], time.Time) tea.Cmd` | Tick is called on every refresh tick, for a widget that samples data over time (a graph's history, say): the [Hook] Tick of the widget itself, so the widget is one value. It runs on the update loop and must not block. Optional. |

### `View`

View is a full-screen body opened from a row, a shortcut or [Context.OpenView], and left with Back or Quit (Esc/`b`/`q` by default): a log, a long text, a list of things. The map places it as a row of a panel (the row opens it), or in [Map.Views] when it has no row. For a full page of panels opened from a row, place a [Page] as the row instead: a sub-page. A view draws a header, its Body or its Table, and a footer.

| Field | Type | What it does |
| --- | --- | --- |
| `ID` | `string` | ID is the name [Context.OpenView], an option's Opens and [Config.StartView] use. A view in [Map.Views] needs one; a view placed as a row is named by its place in the map when it has none. |
| `Title` | `string` | Title names the view in the header and its panel. Required. |
| `Badge` | `func(*Context[S]) string` | Badge is shown in the view's panel (Follow, Framed, Panel, Table). Optional. |
| `Header` | `func(*Context[S]) []panel.Segment` | Header returns extra header segments, shown after the view title and before the clock, such as "Mode: ON". They are dropped before the title when the terminal is narrow. Optional. |
| `Hints` | `func(*Context[S]) []Hint` | Hints returns extra footer hints, shown with the view's own, and on the help screen, which can name more keys than the footer has room for: see [Hint].Prio. Name every key that Keys takes. One named here is the view's, and is not offered for anything else; for one that the view only takes as text, say while it has a search open, leave out the Label. Optional. |
| `Mode` | `string` | Mode is the footer's left-hand label, such as "LIVE". It defaults to the Title in capitals. |
| `Tag` | `func(*Context[S]) string` | Tag returns a short muted note for the header, such as "Mode: ON". Empty shows nothing. Header is the way to add several or styled segments. Optional. |
| `Row` | `Option[S]` | Row is the row that opens the view, when the view is placed as a row of a panel: its Label (the view's Title by default), Status, Badge, Note or Help. Its action is opening the view, so it sets no Run, Do, Opens or Modal. Optional. |
| `Body` | `func(*Context[S], Size) []string` | Body draws the view. It returns rows for the given body size. A view needs a Body or a Table. |
| `Table` | `tableOf[S]` | Table is a [Table], in place of Body: the view is a list of things in a panel, in which "/" finds something. |
| `Follow` | `bool` | Follow makes the view a log: Scroll and Tail, drawn in a panel. It needs Body. |
| `Framed` | `bool` | Framed draws the body in a bordered panel with the view's Title, as Panel does with no settings. It needs Body. |
| `Panel` | `*ViewPanel[S]` | Panel draws the body inside a bordered panel, as the status panel and the menu are, instead of edge to edge. Body is then given the panel's inner size, and a scrolling body shows its position in the panel's bottom border. It needs Body. Optional. |
| `Scroll` | `bool` | Scroll makes the engine scroll the body. Body may then return more rows than fit: the dashboard shows a window of them, scrolls it with the Up/Down, PageUp/PageDown, Home and End keys, and draws a scroll bar down the right-hand edge. That is the border of the panel; without a panel Body is given one column less to leave room for it, but only when there is something to scroll. It needs Body. The scroll position starts at the top each time the view is opened, and is kept while another one is open over it. |
| `Tail` | `bool` | Tail makes a scrolling body behave like a log being written at the bottom: the view starts at the newest rows (the bottom), Up goes back in time, End returns to the live bottom, and a view scrolled back holds its place while rows are appended instead of drifting. Without it the view starts at the top and scrolls from there. It needs Scroll. |
| `Appended` | `func(*Context[S]) int` | Appended, for a Tail view whose body is a bounded history that drops its oldest rows, returns how many rows have ever been appended (a count that only rises). A view scrolled back uses it to hold its place: without it the engine can only compare the body's length, which does not change once the history is full. It needs Tail. Optional. |
| `Keys` | `func(ctx *Context[S], msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool)` | Keys sees every key press first. Return handled == true to stop the dashboard from acting on it. Hints tells the user which keys these are. Optional. |
| `OnEnter` | `func(*Context[S]) tea.Cmd` | OnEnter is called when the view becomes the one on screen: when it is opened, and when the user comes back to it from a view opened over it. Use it to start work that only matters while the view is visible; return the command to run, or nil. Optional. |
| `OnLeave` | `func(*Context[S]) tea.Cmd` | OnLeave is called when the view stops being the one on screen: when the user goes back, opens another view over it, or moves to a page. It is not called when the dashboard quits; stop long-running work with the context given to [Dashboard.Model] or [Dashboard.Run]. Optional. |
| `Session` | `func(*Context[S]) (end func())` | Session is OnEnter and OnLeave in one: it is called when the view becomes the one on screen and returns the function to call when it stops being. Use it for work that starts and stops together, such as asking a backend for more detail only while the view is open. Like OnLeave, it is not called when the dashboard quits. Optional. |

### `ViewPanel`

ViewPanel is the frame of a view whose Body is drawn in a panel. See [View.Panel].

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the panel's top border. It defaults to the view's Title. |
| `Badge` | `func(*Context[S]) string` | Badge is shown in the top border, already styled. It defaults to the view's Badge. |
| `Subtitle` | `string` | Subtitle is shown in the bottom border, before the scroll position when the body scrolls, and cut short when there is no room for both. Optional. |

### `Table`

Table is a list of things in columns, each thing an R of the state's: the users of a server, builds, backups. It is the Table of a [Widget], a panel of a page, or of a [View], a full screen. The user opens a row with Enter: a pop-up with all of the thing, what the columns had no room for as well, and what can be done with it. In a view "/" leaves only the rows with the words that are typed. Until the user has moved, the cursor is on the first row, so a list with the newest thing on top goes on showing that. From then on it stays on its thing, whatever comes and goes around it. When the thing itself goes, its row stays, crossed out, until the user moves on, and nothing can be done with it: no key ever means another thing than the one it was pressed for.

| Field | Type | What it does |
| --- | --- | --- |
| `Rows` | `func(s S) []R` | Rows returns the things, read from the state, in the order they are shown in. It is called after every key press and message, so return a list that is there already, such as a field of the state, and do not make one. It is called before the first poll as well, with [Config.Initial]: without one, a state that is a pointer is nil then. Required. |
| `Key` | `func(r R) string` | Key is what tells one thing from all others for as long as it exists: an ID, a path, a name that is unique. With two that have the same one, nothing can be done. Required. |
| `Columns` | `[]Column[R]` | Columns are what is shown of a thing, the most important first: the first one names it, and where there is no room for all, the last are left out. Required. |
| `Empty` | `string` | Empty is shown when there is nothing: "No backups yet." Optional. |
| `Keys` | `func(ctx *Context[S], r R) []Shortcut[S]` | Keys returns what can be done with a thing as it and the state are now, so leave out what makes no sense. It is called on every key press and frame of its pop-up. The keys work there as those of a modal.Notice do, and the pop-up names those with a Label. An Ask is put first; when the thing has gone by the time it is answered, or is one that this key is not offered for any more, nothing is done. A key whose task is still running does not start it again from this table, and a user who wants to leave meanwhile is asked, as for a row. Scope is not used. Optional. |

### `Column`

Column is one column of a [Table].

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is the header, and the name in the pop-up with all of the thing. |
| `Text` | `func(r R) string` | Text is what the column says of a thing, without styling. In the table it is one line, cut short where it has to be; the pop-up has all of it. Set Text or Status. |
| `Status` | `func(r R) Status` | Status is how the thing stands, drawn with its mark: "✓ Running". Where there is no room for all of a long one it is cut short, but its mark and its first words stay. |
| `Right` | `bool` | Right puts the column to the right, for numbers. It is never cut short. |
| `Opened` | `bool` | Opened leaves the column to the pop-up with all of a thing: the table itself has more room for the others then. "/" finds what it says as well. The first column cannot have it. |

### `Shortcut`

Shortcut is a global key binding on the dashboard pages.

| Field | Type | What it does |
| --- | --- | --- |
| `Key` | `string` | Key is the key name as Bubble Tea reports it, e.g. "d" or "ctrl+r". It must not collide with a navigation key or a digit. |
| `Label` | `string` | Label is the footer hint text, and what the help screen says the key does. Leave it empty for no hint; the help screen then names the key only when it opens a view. |
| `Display` | `string` | Display is how the key is written in the footer hint, such as "Ctrl+Q" for the key "ctrl+q". It defaults to Key. |
| `Tone` | `Tone` | Tone colours the hint, key and label together, so a dangerous shortcut can look dangerous. The default is the plain key style. |
| `Prio` | `int` | Prio is the hint's priority; lower is dropped first. Default 30. With one below 0 the key is only on the help screen. |
| `Scope` | `Scope` | Scope says where the shortcut is active. The default is the dashboard pages. An [ScopeEverywhere] shortcut may use a force-quit key such as "ctrl+q" to replace the default quit; make sure the application still has a way out. |
| `Run` | `func(*Context[S]) tea.Cmd` | Run is called when the key is pressed. |
| `Do` | `func(*Context[S])` | Do is Run for an action with no command to return. |
| `Opens` | `string` | Opens is the ID of a registered [View] to open. |
| `Modal` | `func(*Context[S]) Modal[S]` | Modal returns a pop-up to open. |
| `Ask` | `func(*Context[S]) Modal[S]` | Ask returns a question to put before Run or Do: a [modal.Confirm] with no OnAccept, say, or nil when there is nothing to ask this time. See [Context.Ask]. Optional. |

### `Hook`

Hook is an addon that reacts to the dashboard's events rather than drawing anything: an addon that samples data on every tick, handles the messages of its own commands, or claims the results of its own tasks. Set at least one field.

| Field | Type | What it does |
| --- | --- | --- |
| `Tick` | `func(*Context[S], time.Time) tea.Cmd` | Tick is called on every refresh tick, for addons that sample data over time. It runs on the update loop and must not block. |
| `Msg` | `func(*Context[S], tea.Msg) tea.Cmd` | Msg is called with every message the dashboard does not recognise, so an addon can handle the messages of its own commands. Every hook sees every such message; return nil to ignore one. |
| `Result` | `func(*Context[S], TaskResult) (handled bool, cmd tea.Cmd)` | Result sees the result of every background task that was started without a then of its own (see [Context.RunTask]). Return handled == true to stop the other result hooks and the default footer message. |

### `Status`

Status is how what a row is about stands: a tone, and a few words such as "Running" or "Not set". ToneGood needs nothing more, ToneDanger is still to be done or has failed, ToneWarn is done but something is off, and ToneMuted is deliberately not used, which is fine. ToneDefault and ToneInfo with a text are just a value, such as the name of a branch. The zero value is not known yet, and draws nothing. Unlike a badge it can be read as well as drawn: a list of steps goes by it. The text can name another row, as {row:restart}: see [Context.RowRef].

| Field | Type | What it does |
| --- | --- | --- |
| `Tone` | `Tone` |  |
| `Text` | `string` |  |

### `RunFirst`

RunFirst is the error a task returns, before it has changed anything, when a command must run in the terminal first: one that asks for a password, a login or a licence to be accepted. The dashboard gives Cmd the terminal, as [Context.Exec] does, and then goes on with Then. func (s State) Publish(ctx context.Context) (string, error) { if !loggedIn(ctx) { return "", &dashygotui.RunFirst{Cmd: login(), Refused: "not logged in; nothing was published"} } return upload(ctx) } It works wherever the library runs a function in the background: in [Context.RunTask], a pop-up's Save, a setting's Save. To its row, its pop-up and its then it is one task: they see only how it ends. Whether the command is needed is found out in the background too, so it may take its time. A task may ask once. When it asks again, that is its error: a computer that forgets the password at once would ask for ever.

| Field | Type | What it does |
| --- | --- | --- |
| `Cmd` | `*exec.Cmd` | Cmd is the command to run first. Required. |
| `Then` | `func(context.Context) (string, error)` | Then is the work to do once Cmd has succeeded. It defaults to the task itself, from its start. |
| `Refused` | `string` | Refused is what to say when Cmd fails, such as "not logged in; nothing was changed". It defaults to the command's own error. |

### `Task`

Task is a run of [Context.RunTask] or [Context.Exec] as it stands. Get it with [Context.Task].

| Field | Type | What it does |
| --- | --- | --- |
| `Began` | `time.Time` | Began and Ended are when it did. Ended is zero while the task runs, and both are when there has been none. A task that asked for a [RunFirst] began when that command was done. |
| `Ended` | `time.Time` | Began and Ended are when it did. Ended is zero while the task runs, and both are when there has been none. A task that asked for a [RunFirst] began when that command was done. |
| `Stopping` | `bool` | Stopping is set from the moment the task was told to stop until it ends. |
| `Err` | `error` | Err is why it failed, [ErrStopped] when it was stopped, and nil while it runs. |
| `Output` | `*logs.Output` | Output is what it has written to [logs.TaskOutput], and how far it says it is. It is never nil. |

## Package modal

### `Edit`

Edit is a one-line text editor, optionally masked for passwords. On Enter the trimmed text is checked with Validate, then handed to Submit (which runs on the update loop and closes the modal first) or to Save (which runs in the background while the modal stays open, showing any error inline and closing on success). Set at most one of Submit and Save; with neither, Enter just closes the modal. Esc, Ctrl+B and the dashboard's Back key cancel, except a Back key that types or edits, such as the default b: the field gets it. Text that is pasted goes into the field at the cursor and is never taken as keys: a line break at its end is dropped, one inside is a space. When it is too long, or a Secret had characters in it that nobody can see, the modal says so. The field, the reason why a value was refused and the keys are always on screen. A Help that does not fit above them scrolls with the up, down and page keys, and the border says which of its lines are on screen; Home and End move in the field. Cancelling while Save runs tells it to stop, by its ctx, and waits for its end. A Save that stopped leaves the editor open, with the text; one that finished after all has saved, so the modal closes and OnSaved runs. Cancelling once more leaves at once, and the footer then says how Save ended. OnSaved runs whenever Save has succeeded, also when the modal was left or replaced before that.

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the pop-up's top border. |
| `Help` | `string` | Help is explanatory text shown above the input. |
| `Current` | `string` | Current is the present value, shown for reference unless Secret. |
| `Initial` | `string` | Initial prefills the input. |
| `Secret` | `bool` | Secret masks the input and hides Current. The value is not shown anywhere: where Validate or Save names it in a message or an error, that reads "***" instead, and so does all that the footer says from then on. Of a value of less than four characters the whole word reads so that it is in: it may be a part of any word. |
| `Repeat` | `bool` | Repeat asks for the value a second time and accepts it only when both are the same: for a new password, which nobody can see while typing it. Cancelling the second time goes back to the first, with its text. A value that was typed twice is not asked for again after a "no" to Ask or an error from Save, until it is changed. |
| `Limit` | `int` | Limit caps the input length. Default 200. |
| `AllowEmpty` | `bool` | AllowEmpty lets an empty value through to Submit or Save. By default an empty value closes the modal with "Nothing was changed." |
| `Pending` | `string` | Pending is the footer message while Save runs. It defaults to "Saving...". |
| `Validate` | `func(value string) error` | Validate rejects a value with an error shown inline. Optional. |
| `Ask` | `func(ctx *dashygotui.Context[S], value string) dashygotui.Modal[S]` | Ask returns a question to put before a value that passed Validate is saved or submitted: a [Confirm] with no OnAccept or a [Typed] with no OnConfirm, or nil to go straight on. Cancelling it comes back to the editor, with what was typed, and so does an error from Save. Optional. |
| `Submit` | `func(ctx *dashygotui.Context[S], value string) tea.Cmd` | Submit receives the accepted value. The modal is already closed. |
| `Save` | `func(ctx context.Context, value string) (message string, err error)` | Save stores the accepted value in the background and returns a message for the footer, or an error to show in the editor. It must return when ctx is cancelled. When it takes longer than half a second the modal shows a bar, and the step that Save has named with the Step of its logs.TaskOutput, if it has. |
| `OnSaved` | `func(ctx *dashygotui.Context[S], message string) tea.Cmd` | OnSaved is called, with the modal already closed, once Save has succeeded, with the message Save returned. Return the command to run next, for example one that restarts a server with the new setting; the dashboard refreshes and shows the message as well. Optional. |

### `Confirm`

Confirm is a yes/no confirmation. Enter or y accepts; Esc, n, q or the dashboard's Back key cancels. Lines that do not all fit scroll with the arrow, page, Home and End keys, and the border says which of them are on screen. Until the last one has been, Enter, y and the Select keys go on a page, as the last row says, and nothing is accepted.

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the pop-up's top border. |
| `Lines` | `[]string` | Lines describe what will happen; they are wrapped to fit. |
| `Accept` | `string` | Accept labels the accepting key, e.g. "Delete". Default "Confirm". The special label "Back" makes the modal an acknowledgement: Enter and Esc both just leave it. |
| `OnAccept` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | OnAccept runs, with the modal already closed, when the user accepts. A question needs none: accepting it carries on with whatever asked it, such as the Run of the option whose Ask this is (see [dashygotui.Context.Ask]). To show how the work goes, use OpenModal: Esc in a pop-up opened with PushModal comes back to this question, where Enter would do it all again. |
| `OnCancel` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | OnCancel runs, with the modal already closed, when the user cancels. Optional. |

### `Typed`

Typed asks the user to type a word out before an irreversible action, so it cannot be confirmed by a stray Enter. Esc and the dashboard's Back key cancel, except a Back key that types or edits, such as the default b: the field gets it. Lines that do not all fit scroll above the field, as the Help of an [Edit] does. Until the last one has been on screen Enter goes on a page, and what was typed stays, as in a [Confirm].

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the pop-up's top border. |
| `Lines` | `[]string` | Lines describe what is about to happen. |
| `Word` | `string` | Word is what must be typed, exactly. |
| `Prompt` | `string` | Prompt asks for it, e.g. "Type RESET to continue". |
| `OnConfirm` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | OnConfirm runs, with the modal already closed, when Word was typed. A question needs none: the right word carries on with whatever asked it (see [dashygotui.Context.Ask]). What it opens once the work has begun, it opens as [Confirm.OnAccept] says. |
| `OnEmpty` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | OnEmpty runs, with the modal already closed, when Enter is pressed on an empty input. That accepts nothing: a pop-up this one was opened over comes back, and a question does not go on. Optional; by default an empty input is an error like any other wrong word. |

### `Notice`

Notice is a read-only, scrollable pop-up for a report or a card. It closes on Enter, Esc, Space, b or q and on the dashboard's Select and Back keys, and scrolls with its movement keys (arrows, page, home and end by default). The border says which rows of a text that does not all fit are on screen. Give it static Title, Badge and Lines, or a Content function when the text depends on the width or on live state. With Keys, OnClose or Link it is a live pop-up: its bottom border names its keys, and Enter, Space and the Select keys no longer close it, so that the Enter that opened it cannot undo what it shows.

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title and Badge are shown in the top border. |
| `Badge` | `string` |  |
| `Lines` | `[]string` | Lines are the body text; they are wrapped to fit. A web address in them can be clicked on where the terminal can do that. Colours stay, and no other escape sequence does. |
| `Width` | `int` | Width is the desired width. Default 68, or 96 with Content. |
| `Content` | `func(ctx *dashygotui.Context[S], inner int) (title, badge string, lines []string)` | Content, when set, produces the title, badge and lines afresh on every frame for an inner width, and replaces Title, Badge and Lines. |
| `Keys` | `func(ctx *dashygotui.Context[S]) []dashygotui.Shortcut[S]` | Keys returns the notice's own keys, as they are now: it is called on every key press and frame, so a key can come and go with the state. Those with a Label are named in the bottom border. Pressing one leaves the notice open, except that Opens closes it; an Ask is asked first, and Modal opens, over the notice. Esc always closes, a key bound to moving always scrolls and a force-quit key always quits, so none of these can be one of them. Scope is not used. Optional. |
| `OnClose` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | OnClose runs, with the notice already closed, when the user closes it, with Esc say, or with one of Keys that Opens a view. Optional. |
| `Link` | `func(ctx *dashygotui.Context[S]) string` | Link returns an address for the user to open, here or on a phone, or "" while there is none. It is shown below the text, to click on where the terminal can do that, and as a QR code where there is room for one, for which the notice may become wider than Width. y copies it, unless that is one of Keys. Like Keys it is called on every key press and frame. The address stays on screen while the text scrolls. It begins with http:// or https:// and has only ASCII in it, no space, which is written %20, and at its end no mark that ends a sentence or a bracket. Anything else is shown and copied as it is, but leads nowhere. Optional. |
| `Tail` | `bool` | Tail starts the notice at its last line and keeps it there while the text changes, as [dashygotui.View.Tail] does. Scrolling up holds the place while lines are added; the end of the text, reached with End or because the text became shorter, is followed again. So that it does not climb up the screen while it is read, it is eight rows high at first, and twice as high each time the text has outgrown it. Optional. |

### `Choice`

Choice is a numbered list the user picks one entry from. Up and down (or j and k), PgUp, PgDn, Home and End move, a number jumps to that entry, Enter selects, Esc or q cancels. The dashboard's own bindings for these ([dashygotui.KeyMap]: Up, Down, PageUp, PageDown, Home, End, Select, Back) work too. Cancelling while Save runs is as in an [Edit]. The dashboard's Find key, "/" by default, looks for something: what is typed then leaves only the entries that have all of its words in their Label, Detail or Badge, in any order and whatever the case and the accents. They keep their numbers and their order. The highlight stays on its entry as long as that is shown, and goes to the one that fits best when it is not. Enter selects right away, an arrow key ends the typing, and Esc shows all entries again before it cancels. What is pasted meanwhile is typed, as one line. A Help that leaves the list no room for two entries is cut short.

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the pop-up's top border. |
| `Help` | `string` | Help is explanatory text shown above the list. |
| `Badge` | `func(ctx *dashygotui.Context[S]) string` | Badge is shown in the pop-up's top border, already styled, such as the current value. Optional. |
| `Intro` | `func(ctx *dashygotui.Context[S], inner int) []string` | Intro returns explanatory lines shown above the list, after Help, for the given inner width. It is called on every frame, so the lines can show live state. Optional. |
| `Items` | `[]Item` | Items are the entries. At least one is needed, from here or from Rows. |
| `Rows` | `func(ctx *dashygotui.Context[S]) []Item` | Rows returns the entries instead of Items, called on every frame and key press, so badges can show live state. An entry is told from the others by its Value, or else its Label: the highlight stays on it while others come and go, and when it goes itself none is highlighted, so that Enter never takes another one. Optional. |
| `FooterSelect` | `string` | FooterSelect words the Enter hint; the default is "Select". Optional. |
| `FooterCancel` | `string` | FooterCancel words the Esc hint; the default is "Cancel", or "Back" over another pop-up. Optional. |
| `Cursor` | `int` | Cursor is the highlighted entry; set it to the current value. |
| `OnMove` | `func(ctx *dashygotui.Context[S], index int)` | OnMove is called whenever the highlight moves, for live previews. Optional. |
| `Ask` | `func(ctx *dashygotui.Context[S], index int) dashygotui.Modal[S]` | Ask returns a question to put before the entry at index is saved or selected: a [Confirm] with no OnAccept or a [Typed] with no OnConfirm, or nil to go straight on. Cancelling it comes back to the list. What is saved or selected then is the entry that was asked about, with the index that it has by that time. When Rows does not return it any more, nothing is done. Optional. |
| `Save` | `func(ctx context.Context, index int) (message string, err error)` | Save stores the entry at index in the background and returns a message for the footer, or an error to show in the list, as [Edit]'s does. The modal stays open meanwhile. It must return when ctx is cancelled. Set at most one of Save and OnSelect. |
| `Pending` | `string` | Pending is the footer message while Save runs. It defaults to "Saving...". |
| `OnSaved` | `func(ctx *dashygotui.Context[S], message string) tea.Cmd` | OnSaved is called as it is in an [Edit], with the modal already closed, after Save succeeded. Optional. |
| `OnSelect` | `func(ctx *dashygotui.Context[S], index int) tea.Cmd` | OnSelect is called, with the modal already closed, when an entry is chosen. |
| `OnCancel` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | OnCancel is called, with the modal already closed, on Esc, for example to undo a live preview. Optional. |

### `Slider`

Slider lets the user pick an integer between Min and Max. Left and down decrease, right and up increase, Home and End jump to the ends, Enter keeps the value and Esc restores the original. So do the dashboard's own bindings for moving and for Back ([dashygotui.KeyMap]), and + and - always adjust. A Help that does not fit above the slider scrolls with the page keys, and the border says which of its lines are on screen.

| Field | Type | What it does |
| --- | --- | --- |
| `Title` | `string` | Title is shown in the pop-up's top border. |
| `Help` | `string` | Help is explanatory text shown above the slider. |
| `Unit` | `string` | Unit is appended to the value, e.g. "cells". |
| `Min` | `int` | Min, Max and Value are the range and the starting value. |
| `Max` | `int` | Min, Max and Value are the range and the starting value. |
| `Value` | `int` | Min, Max and Value are the range and the starting value. |
| `OnChange` | `func(ctx *dashygotui.Context[S], value int)` | OnChange is called on every change, so the effect shows live. On Esc it is called once more with the original value. Optional. |
| `OnDone` | `func(ctx *dashygotui.Context[S], value int) tea.Cmd` | OnDone is called, with the modal already closed, when Enter keeps the value. Optional. |
| `OnCancel` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | OnCancel is called, with the modal already closed, after Esc restored the original value. Optional. |

## Package stdaddons

### `Toggle`

Toggle is an on/off setting. Opening the row flips it. It has no pop-up, so an error from Save is in the footer, and while Save runs the row is busy.

| Field | Type | What it does |
| --- | --- | --- |
| `Key` | `string` | Key names the setting in the Store. Required and unique, unless the application keeps it: then set Get and Save. |
| `Label` | `string` | Label is the row text. Required. |
| `Default` | `bool` | Default is the value until the user changes it, for a setting with a Key. The zero value is off. |
| `Help` | `string` | Help says in a sentence or two what the setting is for. Optional. |
| `ID` | `string` | ID names the row for other features, as [dashygotui.Option.ID] does. Optional. |
| `Status` | `func(s S) dashygotui.Status` | Status says how the setting stands, instead of the badge that shows the value. Optional. |
| `Warn` | `func(s S) string` | Warn returns a few words of warning for the state, or "" for none. They stand beside the value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not with a Status, which can say all of it. Optional. |
| `Get` | `func(s S) bool` | Get reads the value from the state, for a setting the application keeps. |
| `Save` | `func(ctx context.Context, state S, on bool) (message string, err error)` | Save checks the new value and stores it, and returns a message for the footer or an error to show. It runs in the background with the state from when the row was opened, so it must not change what that points to. |
| `Ask` | `func(ctx *dashygotui.Context[S], on bool) dashygotui.Modal[S]` | Ask returns a question to put before the new value is saved: a [modal.Confirm] with no OnAccept, say, or nil for none. Optional. |
| `OnChange` | `func(ctx *dashygotui.Context[S], on bool) tea.Cmd` | OnChange is called with the new value after it was saved. Optional. |

### `Number`

Number is a whole-number setting, edited in a pop-up that validates the range.

| Field | Type | What it does |
| --- | --- | --- |
| `Key` | `string` | Key names the setting in the Store. Required and unique, unless the application keeps it: then set Get and Save. |
| `Label` | `string` | Label is the row text. Required. |
| `Unit` | `string` | Unit follows the value in the badge and messages, such as "GB". Optional. |
| `Min` | `int` | Min and Max bound the value, inclusive. Max must be greater than Min. |
| `Max` | `int` | Min and Max bound the value, inclusive. Max must be greater than Min. |
| `Default` | `int` | Default is the value until the user changes it, for a setting with a Key. It must be within the bounds. |
| `Help` | `string` | Help explains the setting in the pop-up. It defaults to a sentence naming the bounds. |
| `ID` | `string` | ID names the row for other features, as [dashygotui.Option.ID] does. Optional. |
| `Status` | `func(s S) dashygotui.Status` | Status says how the setting stands, instead of the badge that shows the value. Optional. |
| `Warn` | `func(s S) string` | Warn returns a few words of warning for the state, or "" for none. They stand beside the value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not with a Status, which can say all of it. Optional. |
| `Get` | `func(s S) int` | Get reads the value from the state, for a setting the application keeps. |
| `Save` | `func(ctx context.Context, state S, n int) (message string, err error)` | Save checks the new value and stores it, and returns a message for the footer or an error to show in the pop-up. It runs in the background with the state from when the value was accepted, so it must not change what that points to. |
| `Ask` | `func(ctx *dashygotui.Context[S], n int) dashygotui.Modal[S]` | Ask returns a question to put before the new value is saved: a [modal.Confirm] with no OnAccept, say, or nil for none. Optional. |
| `OnChange` | `func(ctx *dashygotui.Context[S], n int) tea.Cmd` | OnChange is called with the new value after it was saved. Optional. |

### `Pick`

Pick is a setting chosen from a list, shown in a pop-up with the current choice marked. What is saved is the chosen item's Label, or its Value if it has one.

| Field | Type | What it does |
| --- | --- | --- |
| `Key` | `string` | Key names the setting in the Store. Required and unique, unless the application keeps it: then set Get and Save. |
| `Label` | `string` | Label is the row text. Required. |
| `Items` | `[]modal.Item` | Items are the choices; at least one, with distinct labels and values. An item's Detail explains it under its label, and its Value is what is saved where that is not the Label. The row shows the Label. |
| `Rows` | `func(ctx *dashygotui.Context[S]) []modal.Item` | Rows returns the choices instead of Items when they are known only at run time. It is called once each time the pop-up opens, and the list stays as it was then. An item with no Label is left out. The row does not call it, so it shows the saved value itself: a Status can say it better. |
| `Own` | `modal.Item` | Own, when it has a Label, is a last choice that lets the user type a value of their own: a list with one item, "Automatic", and an Own is "automatic, or a value of yours". Its Detail also explains the value in the editor. A saved value that is none of the choices is then the user's own. Optional. |
| `Validate` | `func(value string) error` | Validate checks what the user typed for Own before it is saved. Optional. |
| `Default` | `string` | Default is what is chosen until the user picks, for a setting with a Key: a Label, or a Value where the item has one. It defaults to the first of Items. |
| `Help` | `string` | Help explains the setting above the list. Optional. |
| `ID` | `string` | ID names the row for other features, as [dashygotui.Option.ID] does. Optional. |
| `Status` | `func(s S) dashygotui.Status` | Status says how the setting stands, instead of the badge that shows the value. Optional. |
| `Warn` | `func(s S) string` | Warn returns a few words of warning for the state, or "" for none. They stand beside the value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not with a Status, which can say all of it. Optional. |
| `Get` | `func(s S) string` | Get reads the value from the state, for a setting the application keeps: what Save was given, or "" for none. |
| `Save` | `func(ctx context.Context, state S, value string) (message string, err error)` | Save checks the chosen value and stores it, and returns a message for the footer or an error to show in the list. It runs in the background with the state from when the value was chosen, so it must not change what that points to. The value is never "". |
| `Ask` | `func(ctx *dashygotui.Context[S], value string) dashygotui.Modal[S]` | Ask returns a question to put before the chosen value is saved: a [modal.Confirm] with no OnAccept, say, or nil for none. Optional. |
| `OnChange` | `func(ctx *dashygotui.Context[S], value string) tea.Cmd` | OnChange is called with the chosen value after it was saved. Optional. |

### `Text`

Text is a text setting, edited in a one-line pop-up. Secret masks the input and hides the value, for tokens and passwords.

| Field | Type | What it does |
| --- | --- | --- |
| `Key` | `string` | Key names the setting in the Store. Required and unique, unless the application keeps it: then set Get and Save. |
| `Label` | `string` | Label is the row text. Required. |
| `Default` | `string` | Default is the value until the user changes it, for a setting with a Key. Optional. |
| `Help` | `string` | Help explains the setting in the pop-up. Optional. |
| `Secret` | `bool` | Secret masks the input, and shows only "set" or "not set" as the badge. The value is not shown anywhere, as [modal.Edit.Secret] says. With a Save it needs no Get; then only a Status can say whether it is set. It hides the value on the screen only: with a Key, the Store writes it to the settings file as it was typed. Keep a password with a Save of your own. |
| `Repeat` | `bool` | Repeat asks for a new value twice, as [modal.Edit.Repeat] does: for a password. |
| `Limit` | `int` | Limit is the longest value accepted, in characters. The default is 200. |
| `AllowEmpty` | `bool` | AllowEmpty lets the user save an empty value, which clears the setting back to Default. Save is given "". |
| `Validate` | `func(value string) error` | Validate checks a value before it is saved. Optional. |
| `ID` | `string` | ID names the row for other features, as [dashygotui.Option.ID] does. Optional. |
| `Status` | `func(s S) dashygotui.Status` | Status says how the setting stands, instead of the badge that shows the value. Optional. |
| `Warn` | `func(s S) string` | Warn returns a few words of warning for the state, or "" for none. They stand beside the value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not with a Status, which can say all of it. Optional. |
| `Get` | `func(s S) string` | Get reads the value from the state, for a setting the application keeps: "" when there is none. |
| `Save` | `func(ctx context.Context, state S, value string) (message string, err error)` | Save checks the new value and stores it, and returns a message for the footer or an error to show in the pop-up. It runs in the background with the state from when the value was accepted, so it must not change what that points to. |
| `Ask` | `func(ctx *dashygotui.Context[S], value string) dashygotui.Modal[S]` | Ask returns a question to put before the new value is saved: a [modal.Confirm] with no OnAccept, say, or nil for none. Optional. |
| `OnChange` | `func(ctx *dashygotui.Context[S], value string) tea.Cmd` | OnChange is called with the new value after it was saved. Optional. |

### `ThemePicker`

ThemePicker is an option that opens a colour palette picker. Moving the highlight previews each palette live; Enter keeps one and saves the choice and Esc restores the previous palette.

| Field | Type | What it does |
| --- | --- | --- |

### `RefreshRatePicker`

RefreshRatePicker is an option that opens a refresh-rate picker. Declare it as an addon.

| Field | Type | What it does |
| --- | --- | --- |

### `SpacingMenu`

SpacingMenu is an option that opens the spacing menu: the four gaps that frame the dashboard, each adjusted with a live slider, plus a reset. Declare it as an addon.

| Field | Type | What it does |
| --- | --- | --- |

### `DisplayPicker`

DisplayPicker is an option that opens a display-mode picker: Auto (detect the Linux console), Unicode, or TTY. Moving the highlight previews each mode live; Enter keeps one and saves it, Esc restores the previous mode. Declare it as an addon.

| Field | Type | What it does |
| --- | --- | --- |

### `BackgroundPicker`

Background registers an option that lets the user choose how the palette's background reaches the terminal, and turn it off: - Terminal: ask the terminal to use the palette's background and foreground. The terminal's own colours come back when the dashboard exits. A transparent terminal usually stays transparent. - Paint: do that, and also paint every cell, for terminals that ignore the request (some multiplexers and older terminals). Painted cells are opaque. - Off (transparent): never touch the terminal's colours, so a transparent or blurred terminal shows through. BackgroundPicker is an option that lets the user choose how the palette's background reaches the terminal, and turn it off: - Terminal: ask the terminal to use the palette's background and foreground. The terminal's own colours come back when the dashboard exits. A transparent terminal usually stays transparent. - Paint: do that, and also paint every cell, for terminals that ignore the request (some multiplexers and older terminals). Painted cells are opaque. - Off (transparent): never touch the terminal's colours, so a transparent or blurred terminal shows through. Moving the highlight previews each mode live; Enter keeps one and saves it, Esc restores the previous mode. Palettes with no background of their own, and TTY mode, are unaffected by this setting. Declare it as an addon.

| Field | Type | What it does |
| --- | --- | --- |

### `TransparencyToggle`

TransparencyToggle is a one-key switch for a transparent background: on leaves the terminal's own background alone (so a transparent, blurred or wallpapered terminal shows through), off brings the themed background back in the mode that was in use before. It changes the same setting as [BackgroundPicker], so the two always agree. Declare it as an addon.

| Field | Type | What it does |
| --- | --- | --- |

### `LogView`

LogView is a full-screen log view of Buffer and the row that opens it. Place it in a panel's Items in the map: stdaddons.LogView[dashboard.State]{Buffer: dashboard.Logs} The view shows the newest entry on top and scrolls with the arrow keys (or j and k), PgUp and PgDn, and the dashboard's own bindings for them; Home returns to the live top and End jumps to the oldest entry. The border says which entries are on screen. Scrolled away from the top, it keeps the line being read while new entries arrive. The f key cycles the minimum level shown. Entries filed under a category with [logs.Buffer.In] get a strip of tabs along the top, "All" first; CategoryKey moves along them, each tab keeps its own scroll position, and a tab you are not on shows how many entries arrived since you left it. Divert the application's logger into Buffer before the dashboard starts: restore := buf.Divert(log.Default()) defer restore() The option's badge counts the entries, and the errors among them.

| Field | Type | What it does |
| --- | --- | --- |
| `Buffer` | `*logs.Buffer` | Buffer is the log buffer shown. Required. |
| `Categories` | `[]string` | Categories are tabs always shown, in this order, ahead of any category the buffer meets later. Optional. |
| `CategoryKey` | `string` | CategoryKey is the key that selects the next category tab; the same letter in upper case selects the previous one. Without it the tabs cannot be switched. Optional. |

### `DirBrowser`

DirBrowser is a full-screen directory picker and the row that opens it. Place it in a panel's Items in the map: stdaddons.DirBrowser[dashboard.State]{ Label: "Choose Folder", Start: func(c *dashboard.Ctx) string { return c.State().Home }, OnSelect: func(c *dashboard.Ctx, path string) tea.Cmd { return c.RunTask("folder", "Saving...", func(ctx context.Context) (string, error) { return c.State().SetFolder(ctx, path) }) }, } The view starts at Start (or the user home), lists directories with item count, size and modified time in a left panel (~75%), with key hints on the right (~25%). The arrow keys, PgUp, PgDn, Home and End move. Enter opens, Space selects the highlighted directory, Ctrl+B goes to the parent, Ctrl+H toggles dot-directories, letter and digit keys jump, Ctrl+D creates a directory, and q closes the view, whatever the dashboard's keys are bound to. A key of your own that moves, or a Quit or Back key, does that here too, unless the browser uses it itself: a letter jumps, Backspace goes to the parent. Dot-directories are hidden by default. Space may also be the key that opened the view. So that tapping it twice or holding it down does not select a directory the user has not looked at, Space does nothing until another key is pressed in the view or it has been left alone for a second. Ctrl+S, or the dashboard's Find key, opens a one-line search bar above both panels. While searching, letters, digits and Space type, and the arrow and page keys (or Ctrl+P and Ctrl+N) move. Ctrl+S again leaves search and keeps the filter, so Space can select; Esc clears it. Ctrl+Enter selects in both modes, but only in a terminal that tells it from Enter. A directory is listed at once. Its items and sizes show "..." until they have been counted in the background, the directories on screen first; opening another directory or closing the view stops the counting. A count that would take too long is cut off and marked: "10000+".

| Field | Type | What it does |
| --- | --- | --- |
| `Label` | `string` | Label is the row text. Without one there is no row: something else opens the view by its ID with [dashygotui.Context.OpenView], such as the last entry of a choice, "Another folder...". Then it needs a Title. |
| `Title` | `string` | Title is the view title. It defaults to Label. |
| `ID` | `string` | ID names the view for Opens, and with it the row, as [dashygotui.Option.ID] does. It defaults to "stdaddons.dirbrowser"; a second DirBrowser needs one. |
| `Badge` | `func(*dashygotui.Context[S]) string` | Badge, Status and Help are those of the row, as on [dashygotui.Option]: Status says how the choice stands, such as the folder that is chosen. Without a Help the row says that it shows folders to choose from. Optional. |
| `Status` | `func(s S) dashygotui.Status` |  |
| `Help` | `string` |  |
| `Start` | `func(*dashygotui.Context[S]) string` | Start returns the directory to open when the view is entered. Empty or unset uses the user home directory. |
| `Ask` | `func(ctx *dashygotui.Context[S], path string) dashygotui.Modal[S]` | Ask returns a question to put before OnSelect: a [modal.Confirm] with no OnAccept, say, or nil when there is nothing to ask about path. No goes back to the directories. Optional. |
| `OnSelect` | `func(ctx *dashygotui.Context[S], path string) tea.Cmd` | OnSelect runs after the user selects a directory with Space or Ctrl+Enter. The view has already closed. path is the absolute path of the highlighted directory. Optional. |
| `Pending` | `string` | Pending is the footer message while a create-directory Save runs. Defaults to "Creating the folder...". |

### `Job`

Job is a row that does something that takes a while: take a backup, install a package, start a service. Opening the row starts the work, which runs in the background. When it takes longer than half a second a pop-up opens by itself and shows its steps, how far it is and the end of what it writes: o shows all of that, and x cancels the work. The user can close the pop-up and the work goes on. The row then shows how far the work is, and opening it again brings the pop-up back, which stays until the user has seen how it ended. var backupOpt = stdaddons.Job[dashboard.State]{ Label: "Back Up Now", Work: func(ctx context.Context, s dashboard.State) (string, error) { return s.Disk.BackUp(ctx) }, } The pop-up opens where the work was started, for whoever waits there, wherever the row is: on a page, in a window or a view, or over a pop-up with a key that runs the row, such as that of a thing in a [dashygotui.Table]. It does not open for a user who has gone somewhere else by then, is at the keys or in a text field, or has another pop-up open: the row and the footer say how the work goes, and how it ended. Of work that is over sooner only the footer speaks, but when it fails the pop-up always opens and says why, unless another one is open. The row then says that it failed, and opening it says why before it is tried again. A work that the user has canceled, or not given the rights for, has not failed. What the work writes to [logs.TaskOutput], the steps it names there with [logs.Output.Step] and how far it says it is, is what the user sees. For work of a second or two that says nothing, an option's Run with [dashygotui.Context.RunTask] is enough. How the work ended is not offered to the Result hooks. Several jobs to be done in order are a steps.List.

| Field | Type | What it does |
| --- | --- | --- |
| `Label` | `string` | Label is the row text. Required. |
| `ID` | `string` | ID names the row for other features, as [dashygotui.Option.ID] does. Two jobs with one Label need it, or it is a startup error: they would be taken for the same job. |
| `Help` | `string` | Help says in a sentence or two what the job is for. Optional. |
| `Status` | `func(s S) dashygotui.Status` | Status says how what the job is about stands, read from the state. The job is done when it says ToneGood, not when Work returned. Without one it is never done: the row does the work each time. Optional. |
| `Changes` | `func(s S) []string` | Changes lists what Work will change, a line each. The user reads it before the work starts, each time and wherever it is started from, and says yes or no. Nothing listed, nothing asked. Optional. |
| `Ask` | `func(ctx *dashygotui.Context[S]) dashygotui.Modal[S]` | Ask returns a question of your own in place of the one that Changes makes, asked wherever that would be: a [modal.Typed] with a word to type out, or a [modal.Confirm] with words of its own, neither with a callback; nil when there is nothing to ask this time. In a list of steps such a job is one that needs the user. Set Changes or Ask. Optional. |
| `Rights` | `func(ctx context.Context, s S) error` | Rights is called before Work, in the background: nil when the application may do it, a [dashygotui.RunFirst] with the command that asks the user for administrator rights, or another reason why not. After that command comes Work, so a Then is not used, and Work cannot ask for a command of its own. Optional. |
| `Pending` | `string` | Pending is the footer message meanwhile, and what the pop-up says of work that names no steps. It defaults to "Working: " and the Label. |
| `Work` | `func(ctx context.Context, s S) (message string, err error)` | Work does the job, as the function of a [dashygotui.Context.RunTask] does. It must return when ctx is cancelled, because the user can cancel it. It returns the message to show, or why it failed: with an error the message is not shown. Required. |
| `WhenDone` | `func(ctx *dashygotui.Context[S]) tea.Cmd` | WhenDone is what opening the row does once the job is done, such as undoing it. It is called as the Run of an option is. By default the row only says that there is nothing to do. It needs a Status. Optional. |
| `OnSuccess` | `func(ctx *dashygotui.Context[S], message string) tea.Cmd` | OnSuccess runs once each time Work has succeeded, with its message, wherever it was started from: to leave the dashboard after an update, say. It comes after everything else that the end of the work does. Work that ends when the dashboard is gone has none. Optional. |
| `MustFinish` | `bool` | MustFinish says that Work leaves something broken when it is stopped halfway, such as an update of the system. The user is not offered to cancel it, its ctx is never cancelled, and who wants to leave can only wait for its end; so does [dashygotui.Dashboard.Run], also when the terminal is closed (see there for the line that this needs in main). Give what may hang a time limit of your own. Optional. |

## Package steps

### `List`

List is things to be done in order. Placed in a panel of the map it is their rows, each with how it stands, and a window that leads the user through them. There the user does one, or everything that is left, and can stop, try again and leave one out. An item is a [stdaddons.Job], or any row that has a Status: an option with a pop-up, a setting, a [stdaddons.DirBrowser], a page or a view. A row that is not a job needs the user. When its turn comes it is opened, if that shows something. One that does something at once, such as a switch or an option with a Do and no question, waits for the user to press Enter on it. The list goes on once the item's status is ToneGood; a job without a Status is done when it has run. An item whose status is ToneMuted is optional: it is left out unless the user includes it. One whose status is only a value, a text with ToneInfo or no tone, leaves nothing to do. What doing everything will do is read first: where it does not all fit, Enter goes on a page until its end has been on screen, and only then starts it. The rights that jobs need are asked for when the first of them is next, after the questions that come before it, and again only by a job that finds they have run out. A step that was done and is not as it should be any more says so with ToneWarn. Then, beside one that is done, the first line is a check-up: it says how each step stands, and not only what will be done. Nothing is remembered between runs of the program. Each item says how it stands, so after a restart the list goes on with what is left.

| Field | Type | What it does |
| --- | --- | --- |
| `ID` | `string` | ID names the window. Open it with an option's or a shortcut's Opens, or at the start with [dashygotui.Config.StartView]. Required. |
| `Title` | `string` | Title is the window's title. Required. |
| `Items` | `[]dashygotui.Addon[S]` | Items are the steps, in the order they are done. Required. |
| `Next` | `func(s S) []string` | Next is what to do once every step is done, but for optional ones, a line each. y copies it. A web address in it is one to click on where the terminal can do that, and where there is room for it a QR code leads a phone there, right after that line. Then y copies the address and nothing else; of several, code and y have the first. Optional. |

## Package panel

### `Field`

Field is one labelled row of a read-only panel: a muted label, then what it says. [Fields] lays a list of them out. An empty Field is an empty row.

| Field | Type | What it does |
| --- | --- | --- |
| `Label` | `string` | Label names the row. The same label as the row above is not repeated, so several values can stand under one name. |
| `Value` | `string` | Value is the text after the label, already styled. With Meter it defaults to the percentage. |
| `More` | `[]string` | More are more values, each after a separator. On a narrow panel the last are left out first, whole. An empty one is left out too. Optional. |
| `Meter` | `*float64` | Meter, when set, is a percentage from 0 to 100, drawn as a meter before Value. Outside that range the meter is empty or full and the percentage says what it is; one that is not a number, such as 0/0, is drawn as "-". Optional. |
| `Note` | `string` | Note is muted text at the end of the row, the first thing left out on a narrow panel. Optional. |

