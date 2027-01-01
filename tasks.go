package dashygotui

import (
	"cmp"
	"context"
	"errors"
	"io"
	"iter"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui/internal/work"
	"github.com/CeeSmag/dashygotui/logs"
)

// RunTask runs fn in the background and shows its result in the footer: the message it
// returns, or its error. After a success the state is polled again. pending, if not
// empty, is in the footer meanwhile. fn must return when ctx is cancelled: when
// [Context.StopTask] stops the task, or when the dashboard quits, which waits for it for a
// second at most (see [Dashboard.Run]).
//
// A user who wants to leave meanwhile is asked first, when they know of the task: it has a
// pending message, or it keeps its row busy. One with neither is stopped without a word. So
// give one that never ends, such as one that watches something, no message, and start it
// from a hook, a session or a pop-up, where it holds no row.
//
// What fn writes to [logs.TaskOutput], and how far it says there that it is, can be
// shown while it runs and afterwards; see [Context.Task]. When a command has to run in
// the terminal first, to ask for a password say, fn returns a [RunFirst].
//
// then, if given, is what comes next. It is called once, on the update loop, when the
// task has ended, well or badly. The footer already shows the message or the error;
// what then flashes replaces that, but the pending message of a task it starts does not
// cover an error. The result goes to then and nowhere else: no [Hook] and no pop-up can
// take it. Without a then, the open pop-ups and the Result hooks are offered it before
// the footer; see [ResultModal]. A nil then is as good as none. The new poll is not in yet
// when then runs: go by the result, not by [Context.State], for what the task has just
// changed.
//
// A row whose own Run calls RunTask or [Context.Exec] cannot be run again until the task
// ends. It shows a spinner meanwhile and, in place of its badge, how far the task says
// it is. What a then, or a Result hook, starts is the same row's: a chain of any length
// keeps its row busy to its end, and leaves it free where it fails. A task started from
// a pop-up or a view holds no row. Nor does one whose row also opens a pop-up, or leaves
// the page or view it is on, so that running the row again can show the task again.
//
// Always return the command: an action that drops it leaves its row held until the
// garbage collector notices.
func (c *Context[S]) RunTask(tag, pending string, fn func(ctx context.Context) (string, error), then ...func(*Context[S], TaskResult) tea.Cmd) tea.Cmd {
	return c.m.runTask(tag, pending, fn, then)
}

// Task is a run of [Context.RunTask] or [Context.Exec] as it stands. Get it with
// [Context.Task].
type Task struct {
	// Began and Ended are when it did. Ended is zero while the task runs, and both are
	// when there has been none. A task that asked for a [RunFirst] began when that
	// command was done.
	Began, Ended time.Time
	// Stopping is set from the moment the task was told to stop until it ends.
	Stopping bool
	// Err is why it failed, [ErrStopped] when it was stopped, and nil while it runs.
	Err error
	// Output is what it has written to [logs.TaskOutput], and how far it says it is.
	// It is never nil.
	Output *logs.Output
}

// Running reports whether the task is under way.
func (t Task) Running() bool { return !t.Began.IsZero() && t.Ended.IsZero() }

// ErrStopped is the error of a task that [Context.StopTask] stopped.
var ErrStopped = errors.New("stopped before it was done")

// Task returns the newest task tagged tag that is under way or, when there is none, the
// one that ended last. Any page, view or pop-up can show it. What it returns is a copy: ask
// again on every frame.
//
// The dashboard remembers how the last task of a tag ended, for the 1000 tags that ended
// last, and keeps what the last 16 of them that wrote anything have written.
//
// While a task runs, the screen is drawn when it has written something or is a percent
// further, at most ten times a second, and once a second for the time it has taken. The
// library's own pop-ups that show with a moving bar how it goes are drawn ten times a second.
func (c *Context[S]) Task(tag string) Task {
	m, found := c.m, Task{Output: &logs.Output{}}
	for i := range m.ended {
		if m.ended[i].tag == tag {
			found = m.ended[i].Task
		}
	}
	for t := range m.underWay() {
		if t.tag == tag {
			found = t.Task
		}
	}
	return found
}

// StopTask tells every task tagged tag that is under way to stop, by cancelling its
// context, and reports whether there was one. A task ends when its function returns,
// and until then it is Stopping and its row stays busy: a function that ignores its
// context cannot be stopped. If it returns an error, the task's error is [ErrStopped],
// because its own is as a rule only the echo of that ("signal: terminated"); if it
// finished after all, the task has succeeded.
//
// An [Context.Exec] cannot be stopped: it has the terminal, and its own Ctrl+C. Nor can a
// job that must finish.
func (c *Context[S]) StopTask(tag string) bool {
	found := false
	for t := range c.m.underWay() {
		if t.tag == tag && t.cancel != nil && !t.firm {
			t.cancel(ErrStopped)
			t.Stopping, found = true, true
		}
	}
	return found
}

// Messages about a task. Like the model's others they cannot be sent from outside.
type (
	// taskMsg says that its function, or the command of an Exec, has returned.
	taskMsg struct {
		task *task
		text string
		err  error
	}
	// firstDoneMsg says that the command of the RunFirst it asked for has ended.
	firstDoneMsg struct {
		task  *task
		first *RunFirst
		err   error
	}
	// redrawMsg says that there is something new to draw; see [model.follow].
	redrawMsg struct{}
)

// task is a run of [Context.RunTask] or [Context.Exec], from the press to the result.
//
// Only its command holds it, and then the message with its result. The model's own
// pointers to it are weak, because an action may drop a command instead of returning
// it: that task never ends, but it is garbage collected, while one that waits its turn
// in a tea.Sequence is not. Nothing that outlives the command may point to a task.
type task struct {
	Task
	token   int
	tag     string
	pending string                     // its message in the footer meanwhile, if it has one
	row     rowID                      // the row it keeps busy, if any
	then    []func(TaskResult) tea.Cmd // what comes next
	starter any                        // the *popup that was open and started it, if one did
	keys    int                        // how many keys had been pressed when it began, or the first of its chain
	from    whereabouts                // those of the user then
	settled bool                       // whether it is shown unasked, see showSlow
	shown   bool                       // a pop-up has shown it

	// Of a RunTask only.
	fn     func(context.Context) (string, error)
	start  func(fn func(context.Context) (string, error)) tea.Cmd // runs fn as the task
	cancel context.CancelCauseFunc
	wrote  *writes
	asked  bool // it has asked for its RunFirst
	firm   bool // it must not be stopped halfway: nothing cancels its context
}

// whereabouts is what the user is looking at: the view or the tab, and the *popup over it, if one is open.
type whereabouts struct {
	view  string
	page  int
	popup any
}

// endedTask is what is remembered of a task.
type endedTask struct {
	Task
	tag   string
	wrote bool // there is something in its Output
}

// How many tasks are remembered. One that has ended takes next to nothing, but there is no
// end to them: a pop-up that saves has a tag of its own each time. What a task has written
// may take a megabyte.
const (
	keepEnded   = 1000
	keepOutputs = 16
)

// remember keeps t as the last task of its tag, and lets go of what is too much.
func (m *model[S]) remember(t *task) {
	m.ended = slices.DeleteFunc(m.ended, func(e endedTask) bool { return e.tag == t.tag })
	m.ended = append(m.ended, endedTask{Task: t.Task, tag: t.tag, wrote: len(t.Output.Lines()) > 0})
	if len(m.ended) > keepEnded {
		m.ended = slices.Delete(m.ended, 0, 1) // not m.ended[1:], which would keep its Output
	}
	outputs := 0
	for i, e := range slices.Backward(m.ended) {
		if !e.wrote {
			continue
		}
		if outputs++; outputs > keepOutputs {
			m.ended[i].Output, m.ended[i].wrote = &logs.Output{}, false
		}
	}
}

// rowID names a row: the window it is in ("" for a tab page) and its number,
// which is unique there and never 0. The zero rowID is no row. What a key of a [Table] does with a
// thing is under way as a row is, but is in no map: it brings its name along.
type rowID struct {
	view   string
	number int
	name   string // for labelOf, or "" for a row of the map
	by     *rowID // the row that has run this one, which is busy with it: see Context.RunRow
}

// is reports whether both are the same row. Their names do not count: a thing may be given another
// one while its task is running.
func (r rowID) is(o rowID) bool { return r.view == o.view && r.number == o.number }

// holds reports whether o is busy while r is: it is r, or has run it.
func (r rowID) holds(o rowID) bool { return r.is(o) || r.by != nil && r.by.holds(o) }

// rowOf names a row of the page or window on screen.
func (m *model[S]) rowOf(o Option[S]) rowID { return rowID{view: m.view, number: o.number} }

// newTask makes a task, for the row whose action is running if one is.
func (m *model[S]) newTask(tag string, then []func(*Context[S], TaskResult) tea.Cmd) *task {
	m.token++
	t := &task{token: m.token, tag: tag, row: m.actor, keys: m.keys, from: m.whereabouts(), Task: Task{Began: m.now(), Output: &logs.Output{}}}
	if m.after != nil {
		t.keys, t.from = m.after.keys, m.after.from
	}
	if cb := m.callback; cb != nil && slices.Contains(m.popups, cb.of) {
		t.starter = cb.of
	}
	for _, f := range then {
		if f != nil {
			t.then = append(t.then, func(res TaskResult) tea.Cmd { return f(m.ctx, res) })
		}
	}
	m.tasks = append(m.tasks, weak.Make(t))
	return t
}

// runTask implements [Context.RunTask]. The command is the task and nothing else: what
// draws it meanwhile is sent by Update.
func (m *model[S]) runTask(tag, pending string, fn func(context.Context) (string, error), then []func(*Context[S], TaskResult) tea.Cmd) tea.Cmd {
	if m.quitting {
		return nil // the user has left: a list of jobs that goes on now must not begin another
	}
	t := m.newTask(tag, then)
	t.fn, t.wrote, t.firm = fn, &writes{}, m.known.Job(tag).MustFinish
	run, inside, working := m.run, m.run, &m.working
	if t.firm {
		inside, working = context.WithoutCancel(run), &m.finishing
	}
	ctx, cancel := context.WithCancelCause(logs.WithOutput(inside, t.wrote))
	t.Output, t.cancel = logs.TaskOutput(ctx), cancel
	// If t is dropped, m.run would hold on to ctx for good.
	runtime.AddCleanup(t, func(cancel context.CancelCauseFunc) { cancel(nil) }, cancel)
	t.start = func(fn func(context.Context) (string, error)) tea.Cmd {
		return func() tea.Msg {
			working.add(1) // before the look at the contexts: who quits cancels run and then waits
			defer working.add(-1)
			text, err := "", run.Err() // nothing begins after that, not even what must finish
			if err == nil {
				err = ctx.Err() // it may have been stopped while it waited to begin
			}
			if err == nil {
				t.wrote.over.Store(false) // it may go on after the command it asked for
				text, err = fn(ctx)
				t.wrote.over.Store(true)
			}
			if err != nil && errors.Is(context.Cause(ctx), ErrStopped) {
				err = ErrStopped
			}
			return taskMsg{task: t, text: text, err: err}
		}
	}
	if pending != "" {
		t.pending = m.wording(pending)
		m.showPending()
	}
	return t.start(fn)
}

// underWay are the tasks that have not ended, oldest first.
func (m *model[S]) underWay() iter.Seq[*task] {
	return func(yield func(*task) bool) {
		for _, p := range m.tasks {
			if t := p.Value(); t != nil && !yield(t) {
				return
			}
		}
	}
}

// onTask handles the return of a task's function: the task goes on with the command it
// asked for, or has ended.
func (m *model[S]) onTask(msg taskMsg) tea.Cmd {
	t := msg.task
	if !t.Ended.IsZero() {
		return nil // its command was run twice
	}
	if first := t.wants(msg.err); first != nil {
		return m.runFirst(t, first)
	}
	return m.endTask(t, msg.text, msg.err)
}

// aftermath is what the end of a task opens and starts.
type aftermath struct {
	keys   int // see task
	from   whereabouts
	typing bool   // the user has pressed a key since that, and a moment ago: see popup.sudden
	label  string // of the job or the row
}

// endTask ends t and hands on its result. A pop-up that started it and has been closed
// since is told last: the result of a save is what its OnSaved waits for, and it stands
// whether or not anybody still looks.
func (m *model[S]) endTask(t *task, message string, err error) tea.Cmd {
	message, err = m.masked(message), m.maskErr(err)
	if t.cancel != nil {
		t.cancel(nil)
	}
	name := m.nameOf(t)
	t.Ended, t.Err, t.Stopping = m.now(), err, false
	m.tasks = slices.DeleteFunc(m.tasks, func(p weak.Pointer[task]) bool { return p.Value() == t })
	m.remember(t)
	m.after = &aftermath{keys: t.keys, from: t.from, label: cmp.Or(m.known.Job(t.tag).Label, m.labelOf(t.row)), typing: m.typing(t)}
	defer func() { m.after = nil }()
	switch {
	case name == "":
	case err == nil:
		m.workEnded(name, "")
	case errors.Is(err, ErrStopped):
		m.away.last = ""
	default:
		m.workEnded(name, err.Error())
	}

	// Take its "working..." message off the footer, or that its row is still running,
	// whoever handles the result, and show the next task's. A handler that has
	// something to say replaces it.
	itsRow := m.flashRow != rowID{} && !m.busy(m.flashRow)
	itsOwn := t.pending != "" && m.flash == t.pending && !m.flashBad
	if itsRow || itsOwn {
		m.setFlash("", false, 0)
		m.showPending()
	}

	res := TaskResult{Token: t.token, Tag: t.tag, Text: message, Err: err}
	starter, _ := t.starter.(*popup[S])
	left := starter != nil && len(t.then) == 0 && !slices.Contains(m.popups, starter)
	cmd := m.handResult(t, res, starter)
	if left {
		_, more := m.giveResult(starter, res)
		cmd = tea.Batch(cmd, more)
	}
	return cmd
}

// handResult hands the result of t to its own then functions if it has any, otherwise to
// the open pop-ups first, starter before the others, then to the hooks, then to the footer.
func (m *model[S]) handResult(t *task, res TaskResult, starter *popup[S]) tea.Cmd {
	if len(t.then) == 0 {
		if handled, cmd := m.popupResult(res, starter); handled {
			return cmd
		}
	}
	defer m.actFor(t.row)() // what is started from here on carries on the row's work
	if len(t.then) == 0 {
		for _, hook := range m.d.reg.onResult {
			if handled, cmd := hook(m.ctx, res); handled {
				return cmd
			}
		}
	}
	say := func() { m.flashResult(res.Text, res.Err) }
	if m.known.Job(t.tag).Row != "" && errors.Is(res.Err, ErrStopped) {
		say = func() { m.say(saidStopped, work.Canceled, "") } // in the words of its pop-up
	}
	say()
	var cmds []tea.Cmd
	if res.Err == nil {
		cmds = append(cmds, m.refresh()) // the task changed something: a poll already in flight may predate it
	}
	for _, then := range t.then {
		cmds = append(cmds, then(res))
	}
	if res.Err != nil && m.showingPending() {
		say() // the next task has started, but this must be read
	}
	return tea.Batch(cmds...)
}

// typing reports whether the user has pressed a key since t began, and a moment ago.
func (m *model[S]) typing(t *task) bool { return m.keys > t.keys && m.now().Sub(m.keyAt) < pause }

// whereabouts are those of the user now.
func (m *model[S]) whereabouts() whereabouts {
	return whereabouts{view: m.view, page: m.page, popup: m.topPopup()}
}

// showSlow opens the row of a job once more when that is not over soon, wherever the row is: it then
// shows how the job goes. This is settled once for each job. A user who does something else by then
// goes on with that, and sees it in the footer.
func (m *model[S]) showSlow() (cmd tea.Cmd) {
	for t := range m.underWay() {
		if t.settled || m.now().Sub(t.Began) < work.Slow {
			continue
		}
		t.settled = true
		row, before := m.known.Job(t.tag).Row, len(m.popups)
		if row == "" || !m.waitsFor(t) {
			continue
		}
		if cmd = m.ctx.RunRow(row); len(m.popups) > before {
			top := m.topPopup()
			top.sudden, top.key = true, "" // no key is meant for it yet, but Esc
		}
	}
	return cmd
}

// shows implements [views.Where].Shows.
func (m *model[S]) shows(tag string, moves bool) {
	if top := m.topPopup(); top != nil && moves {
		top.moves = tag
	}
	for t := range m.underWay() {
		t.shown = t.shown || t.tag == tag
	}
}

// waitsFor reports whether the user is still where t was started, has left the keys alone, and has not
// seen it in a pop-up, which they may have hidden. That place may be a pop-up, such as that of a thing
// in a [Table], but for one they type in. The window of a list of steps shows its jobs itself.
func (m *model[S]) waitsFor(t *task) bool {
	now := m.whereabouts()
	if top := m.topPopup(); top == nil {
		now.popup = t.from.popup // it may have closed since, as the one of a thing that has gone
	} else if _, field := top.modal.(PasteModal[S]); field {
		return false
	}
	return now == t.from && m.leaving == nil && !m.typing(t) && !t.shown &&
		!slices.ContainsFunc(m.known.Runs(), func(r work.Run) bool { return r.View == m.view })
}

// showingPending reports whether the footer shows a running task's message.
func (m *model[S]) showingPending() bool {
	if m.flash == "" || m.flashBad {
		return false
	}
	for t := range m.underWay() {
		if t.pending == m.flash {
			return true
		}
	}
	return false
}

// pendingFlash is how long a task's message stays up before the next tick puts it back;
// it is shown for as long as the task runs.
const pendingFlash = 30 * time.Second

// showPending puts the message of the newest task still running in the footer.
func (m *model[S]) showPending() {
	newest := ""
	for t := range m.underWay() {
		if t.pending != "" {
			newest = t.pending
		}
	}
	if newest != "" {
		m.setFlash(newest, false, pendingFlash)
	}
}

// busy reports whether a task holds row: one it started is yet to end.
func (m *model[S]) busy(row rowID) bool {
	for t := range m.underWay() {
		if t.row.holds(row) {
			return true
		}
	}
	return false
}

// progress is how far the task that holds row says it is.
func (m *model[S]) progress(row rowID) (pct float64, known bool) {
	for t := range m.underWay() {
		if t.row.holds(row) {
			if pct, known = t.Output.Percent(); known {
				return pct, true
			}
		}
	}
	return 0, false
}

// actFor makes the tasks started from now on row's, until the returned function
// is called.
func (m *model[S]) actFor(row rowID) (done func()) {
	prev, prevAt := m.actor, m.actorAt
	m.actor, m.actorAt = row, m.token
	return func() { m.actor, m.actorAt = prev, prevAt }
}

// release frees the row whose action is running from that action's tasks, those it
// has started and those it is yet to start. It is called when the action opens a
// pop-up or leaves the page or view: that already keeps a second press from the
// row, which must be able to show its task's progress again. A task from before,
// which a Result hook finds still running, keeps its row busy.
func (m *model[S]) release() {
	for t := range m.underWay() {
		for r := &t.row; r != nil && t.token > m.actorAt; r = r.by {
			if *r == m.actor {
				*r = rowID{}
			}
		}
	}
	m.actor = rowID{}
}

// workers counts the functions of tasks that are running, off the update loop, so that
// [Dashboard.Run] can wait for them. A sync.WaitGroup cannot be waited for with a limit,
// nor be added to by a task that begins just then.
type workers struct {
	mu   sync.Mutex
	n    int
	none chan struct{} // closed when n is back to 0; nil while nobody waits
}

func (w *workers) add(n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.n += n; w.n == 0 && w.none != nil {
		close(w.none)
		w.none = nil
	}
}

// wait returns when no function is running, or after limit unless that is 0.
func (w *workers) wait(limit time.Duration) {
	w.mu.Lock()
	if w.n == 0 {
		w.mu.Unlock()
		return
	}
	none := make(chan struct{})
	w.none = none
	w.mu.Unlock()
	var late <-chan time.Time
	if limit > 0 {
		late = time.After(limit)
	}
	select {
	case <-none:
	case <-late:
	}
}

// writes is set when a task has written something. It gets what the task writes, off
// the update loop, once that is in the task's Output.
type writes struct {
	atomic.Bool
	over atomic.Bool // the function of the task has returned
}

var _ io.Writer = (*writes)(nil)

// Write implements [io.Writer].
func (w *writes) Write(p []byte) (int, error) {
	w.Store(true)
	return len(p), nil
}

// Over tells the Output that what is written from now on is not the work any more: see
// [logs.Output.Step].
func (w *writes) Over() bool { return w.over.Load() }

// How often a task under way is looked at, and how many looks with nothing new are a
// second, after which the time it has taken is drawn. A pop-up that moves is drawn at each look.
const (
	lookEvery = 100 * time.Millisecond
	idleLooks = 10
)

// follow draws a new frame once a task under way has something new to show. Each Update
// calls it, and so each frame: it looks every tenth of a second from that frame on, and
// gives up when there has been another one meanwhile, which has looks of its own. So a
// task causes ten frames a second at most, and none once it has ended. It causes that many
// while the pop-up on screen shows with something that moves how it goes, see [views.Where].
//
// The looks happen in a command, off the update loop, because Bubble Tea draws after
// every message that reaches Update. They read nothing of the model but the number of
// the frame. A look that finds nothing returns the next one as a batch, which Bubble Tea
// runs without an Update.
func (m *model[S]) follow() tea.Cmd {
	frame := m.frame.Add(1)
	dropped := func(p weak.Pointer[task]) bool { return p.Value() == nil }
	m.tasks = slices.DeleteFunc(m.tasks, dropped)
	var news []func() bool // one for each task; like all that outlives it, they do not hold the task
	last, moves := idleLooks, ""
	if top := m.topPopup(); top != nil && !m.asks() && !m.tooSmall() {
		moves = top.moves
	}
	for t := range m.underWay() {
		if t.start == nil {
			continue // an Exec has the terminal: there is nothing to draw on
		}
		wrote, out := t.wrote, t.Output
		wrote.Store(false)
		pct := percent(out)
		news = append(news, func() bool { return wrote.Load() || percent(out) != pct })
		if moves != "" && t.tag == moves || !t.settled && m.known.Job(t.tag).Row != "" {
			left := work.Slow - m.now().Sub(t.Began) // until it is shown, or has something that moves
			last = min(last, max(int((left+lookEvery-1)/lookEvery), 1))
		}
	}
	if len(news) == 0 {
		return nil
	}
	var look func(n int) tea.Cmd
	look = func(n int) tea.Cmd {
		return m.d.cfg.Timer(lookEvery, func(time.Time) tea.Msg {
			switch {
			case m.frame.Load() != frame:
				return nil
			case n == last || slices.ContainsFunc(news, func(isNew func() bool) bool { return isNew() }):
				return redrawMsg{}
			}
			return tea.BatchMsg{look(n + 1)}
		})
	}
	return look(1)
}

// percent is how far o says the work is as a row shows it, rounded as "%.0f" does, or
// -1 when that is not known.
func percent(o *logs.Output) float64 {
	if pct, known := o.Percent(); known {
		return math.RoundToEven(pct)
	}
	return -1
}
