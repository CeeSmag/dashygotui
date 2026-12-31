package stdaddons

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/polls"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/text"
)

// The settings in this file are the most common kind of option: a value the user can
// change. Each is a [dashygotui.Addon], declared as a value in its own file and placed
// in the map like any row. One with a Key is remembered between runs in the dashboard's
// Store:
//
//	var storageLimitSetting = stdaddons.Number[dashboard.State]{
//		Key: "storage.limit_gb", Label: "Storage Limit",
//		Unit: "GB", Min: 1, Max: 1000, Default: 50,
//	}
//
// One that the application keeps, in a file of its own or behind an API, has a Get and a
// Save instead:
//
//	var portSetting = stdaddons.Text[dashboard.State]{
//		Label: "Port",
//		Get:   func(s dashboard.State) string { return s.Port },
//		Save:  func(ctx context.Context, s dashboard.State, v string) (string, error) { return s.Server.SetPort(ctx, v) },
//	}
//
// All four do the same with a new value. Ask may put a question first; a "no" goes back
// to what was typed or chosen. Then it is saved, once, and an error is shown beside it.
// After a success the footer says so, the row shows the new value, and OnChange runs:
// the place to restart or reconfigure something.

// setting is what the four have in common: all but how a value is typed or chosen. The
// fields are theirs.
type setting[S any, T comparable] struct {
	kind, label, key, id, help string

	def      T
	hidden   bool // the value is not shown, so the application need not tell it
	status   func(S) dashygotui.Status
	warn     func(S) string
	get      func(S) T
	save     func(context.Context, S, T) (string, error)
	ask      func(*dashygotui.Context[S], T) dashygotui.Modal[S]
	onChange func(*dashygotui.Context[S], T) tea.Cmd
}

// row is the setting's row, which shows and changes the value with what o has. For a
// setting that makes no sense it is the mistake; also is one in the rest of it, or "".
func (s *setting[S, T]) row(also string, o dashygotui.Option[S]) []dashygotui.Addon[S] {
	if msg := cmp.Or(s.problem(), also); msg != "" {
		return invalid[S]("stdaddons.%s %q: %s", s.kind, s.label, msg)
	}
	if s.ask == nil {
		s.ask = func(*dashygotui.Context[S], T) dashygotui.Modal[S] { return nil }
	}
	o.Label, o.ID, o.Help, o.Status = s.label, s.id, s.help, s.status
	if s.status != nil {
		o.Badge = nil
	}
	if s.warn != nil {
		value := o.Badge
		o.Badge = func(c *dashygotui.Context[S]) string {
			var badges []string
			if value != nil {
				badges = append(badges, value(c))
			}
			// Before the first poll the state is empty, and there is nothing to warn of.
			if n := dashygotui.Local[polls.Count](c, ""); n.Last == 0 || n.Seen > 0 {
				if words := s.warn(c.State()); words != "" {
					badges = append(badges, c.StatusBadge(dashygotui.Status{Tone: dashygotui.ToneWarn, Text: words}))
				}
			}
			return strings.Join(badges, " ")
		}
	}
	return []dashygotui.Addon[S]{o}
}

// problem says what is wrong with where the value is kept, or "".
func (s *setting[S, T]) problem() string {
	var none T
	mine := s.get != nil || s.save != nil // the application keeps it
	switch {
	case mine && s.key != "":
		return "it has a Key, for the Store, and a Get or a Save, for the application: set one or the other"
	case mine && s.save == nil:
		return "it has a Get but no Save"
	case mine && s.get == nil && !s.hidden:
		return "it has a Save but no Get to show the value"
	case mine && s.def != none:
		return "it has a Default, which goes with a Key: here the Get says what the value is"
	case !mine && strings.TrimSpace(s.key) == "":
		return "it has no Key to keep the value in the Store, and no Get and Save to keep it in the application"
	case s.warn != nil && s.status != nil:
		return "it has both a Status and a Warn: a Status can say all of it"
	case strings.HasPrefix(s.key, dashygotui.ReservedKeyPrefix):
		return fmt.Sprintf("it has the Key %q: %q is reserved for the library's own settings", s.key, dashygotui.ReservedKeyPrefix)
	}
	return ""
}

// known is the newest value of a setting that the dashboard knows of by itself.
type known[T any] struct {
	value T
	at    [2]int // from the Store: the tick and the change at which it was read
	poll  int    // given to the application: the first poll that brings it back
}

// value is what the row shows. A frame is drawn after every message and a Store may parse
// a file on every Get, so the Store is read at most once per refresh tick; count a change
// first for what is in it now. A value that the application has just saved is shown until
// the state is one that was read after that: for good without a Poll, unless the state is
// a live one.
func (s *setting[S, T]) value(c *dashygotui.Context[S]) T {
	last := s.known(c)
	switch {
	case s.save == nil:
		if now := [2]int{c.Ticks() + 1, *changes(c)}; last.at != now {
			last.at, last.value = now, s.def
			_, _ = c.Store().Get(s.key, &last.value) // a missing or unreadable value keeps the default
		}
	case s.get != nil && dashygotui.Local[polls.Count](c, "").Seen >= last.poll:
		return s.get(c.State())
	}
	return last.value
}

func (s *setting[S, T]) known(c *dashygotui.Context[S]) *known[T] {
	return dashygotui.Local[known[T]](c, fmt.Sprintf("stdaddons.setting.%p", s))
}

// changes counts the changes made to settings. One more makes all of them read the Store
// again: for a change from a row, whose OnChange may have changed others, and for a pop-up
// that is about to show the value.
func changes[S any](c *dashygotui.Context[S]) *int {
	return dashygotui.Local[int](c, "stdaddons.settings")
}

// pending is the footer message while a new value is saved.
func (s *setting[S, T]) pending() string { return "Saving " + s.label + "..." }

// change is a new value on its way to being saved. The question and the Save both go by
// the state from when it was chosen.
type change[S any, T comparable] struct {
	*setting[S, T]
	to    T
	was   T      // what Get said before, if there is one
	words string // what the message says of it, if Save has none
	state S
	store dashygotui.Store
}

func (s *setting[S, T]) change(c *dashygotui.Context[S], to T, words string) change[S, T] {
	n := change[S, T]{setting: s, to: to, words: words, state: c.State(), store: c.Store()}
	if s.get != nil {
		n.was = s.get(n.state)
	}
	return n
}

// run saves it, off the update loop. The message for it fits any label, also one that says
// what to do: "Name the Server: saved."
func (n change[S, T]) run(ctx context.Context) (string, error) {
	said := n.label + ": " + n.words + "."
	if n.save == nil {
		if err := n.store.Set(n.key, n.to); err != nil {
			return "", fmt.Errorf("saving %s: %w", n.label, err)
		}
		return said, nil
	}
	msg, err := n.save(ctx, n.state, n.to)
	if err == nil {
		msg = cmp.Or(msg, said)
	}
	return msg, err
}

// done is what comes once it is saved.
func (n change[S, T]) done(c *dashygotui.Context[S]) tea.Cmd {
	*changes(c)++
	if n.get != nil {
		count := dashygotui.Local[polls.Count](c, "")
		k := known[T]{value: n.to, poll: count.Next}
		if count.Last == 0 && (n.to == n.was || n.get(c.State()) != n.was) {
			k.poll = 0 // there is no Poll, and Get says it already: the state is a live one
		}
		*n.known(c) = k
	}
	if n.onChange == nil {
		return nil
	}
	return n.onChange(c, n.to)
}

// editor makes ed, which has the texts and may have a Validate, the pop-up that changes the
// setting. show is a value as a text. read turns what was typed into a value and the words for it,
// or says what is wrong with it.
func (s *setting[S, T]) editor(ed *modal.Edit[S], show func(T) string, read func(typed string) (T, string, error)) dashygotui.Modal[S] {
	var to T
	var words string
	var n change[S, T]
	ed.Title, ed.Pending = s.label, s.pending()
	validate := ed.Validate
	ed.Validate = func(typed string) (err error) {
		if validate != nil {
			if err := validate(typed); err != nil {
				return err
			}
		}
		to, words, err = read(typed)
		return err
	}
	ed.Ask = func(c *dashygotui.Context[S], _ string) dashygotui.Modal[S] {
		n = s.change(c, to, words)
		return n.ask(c, n.to)
	}
	ed.Save = func(ctx context.Context, _ string) (string, error) { return n.run(ctx) }
	ed.OnSaved = func(c *dashygotui.Context[S], _ string) tea.Cmd { return n.done(c) }
	return &live[S]{Edit: ed, fills: !ed.Secret && ed.Initial == ed.Current,
		now: func(c *dashygotui.Context[S]) string { return show(s.value(c)) }}
}

// live is an editor that goes along with its value, which may change elsewhere while it is open. It
// says what that is now, and one that fills its field with it does so until the first key: Enter
// alone never puts an older value back.
type live[S any] struct {
	*modal.Edit[S]
	now   func(*dashygotui.Context[S]) string
	fills bool
	used  bool
}

// look sees how the value is now; key says that there is one, or a paste.
func (e *live[S]) look(c *dashygotui.Context[S], key bool) {
	if e.Current = e.now(c); e.fills && !e.used {
		e.Initial = e.Current
	}
	e.used = e.used || key
}

// Render implements [dashygotui.Modal]. An Edit fills its field when it is first drawn, so until
// there was a key it is a copy that is.
func (e *live[S]) Render(c *dashygotui.Context[S], size dashygotui.Size) []string {
	if e.look(c, false); e.used {
		return e.Edit.Render(c, size)
	}
	first := *e.Edit
	return first.Render(c, size)
}

// HandleKey implements [dashygotui.Modal].
func (e *live[S]) HandleKey(c *dashygotui.Context[S], msg tea.KeyPressMsg) tea.Cmd {
	e.look(c, true)
	return e.Edit.HandleKey(c, msg)
}

// HandlePaste implements [dashygotui.PasteModal].
func (e *live[S]) HandlePaste(c *dashygotui.Context[S], pasted string) tea.Cmd {
	e.look(c, true)
	return e.Edit.HandlePaste(c, pasted)
}

// Toggle is an on/off setting. Opening the row flips it. It has no pop-up, so an error
// from Save is in the footer, and while Save runs the row is busy.
type Toggle[S any] struct {
	// Key names the setting in the Store. Required and unique, unless the application
	// keeps it: then set Get and Save.
	Key string
	// Label is the row text. Required.
	Label string
	// Default is the value until the user changes it, for a setting with a Key. The zero
	// value is off.
	Default bool
	// Help says in a sentence or two what the setting is for. Optional.
	Help string
	// ID names the row for other features, as [dashygotui.Option.ID] does. Optional.
	ID string
	// Status says how the setting stands, instead of the badge that shows the value.
	// Optional.
	Status func(s S) dashygotui.Status
	// Warn returns a few words of warning for the state, or "" for none. They stand beside the
	// value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not
	// with a Status, which can say all of it. Optional.
	Warn func(s S) string
	// Get reads the value from the state, for a setting the application keeps.
	Get func(s S) bool
	// Save checks the new value and stores it, and returns a message for the footer or an
	// error to show. It runs in the background with the state from when the row was
	// opened, so it must not change what that points to.
	Save func(ctx context.Context, state S, on bool) (message string, err error)
	// Ask returns a question to put before the new value is saved: a [modal.Confirm] with
	// no OnAccept, say, or nil for none. Optional.
	Ask func(ctx *dashygotui.Context[S], on bool) dashygotui.Modal[S]
	// OnChange is called with the new value after it was saved. Optional.
	OnChange func(ctx *dashygotui.Context[S], on bool) tea.Cmd
}

// Addons implements [dashygotui.Addon].
func (t Toggle[S]) Addons() []dashygotui.Addon[S] {
	s := &setting[S, bool]{"Toggle", t.Label, t.Key, t.ID, t.Help, t.Default, false, t.Status, t.Warn, t.Get, t.Save, t.Ask, t.OnChange}
	return s.row("", dashygotui.Option[S]{
		Badge: func(c *dashygotui.Context[S]) string { return c.OnOff(s.value(c)) },
		Run: func(c *dashygotui.Context[S]) tea.Cmd {
			on := !s.value(c) // of what the row shows: the Store may have changed since
			n := s.change(c, on, map[bool]string{true: "on", false: "off"}[on])
			return c.Ask(n.ask(c, n.to), func(c *dashygotui.Context[S]) tea.Cmd {
				then := func(c *dashygotui.Context[S], r dashygotui.TaskResult) tea.Cmd {
					if r.Err != nil {
						return nil // the footer shows it
					}
					return n.done(c)
				}
				if t.Save != nil {
					return c.RunTask("", s.pending(), n.run, then)
				}
				msg, err := n.run(context.Background()) // the Store is at hand: nothing to wait for
				c.FlashResult(msg, err)
				return then(c, dashygotui.TaskResult{Err: err})
			})
		},
	})
}

// Number is a whole-number setting, edited in a pop-up that validates the range.
type Number[S any] struct {
	// Key names the setting in the Store. Required and unique, unless the application
	// keeps it: then set Get and Save.
	Key string
	// Label is the row text. Required.
	Label string
	// Unit follows the value in the badge and messages, such as "GB". Optional.
	Unit string
	// Min and Max bound the value, inclusive. Max must be greater than Min.
	Min, Max int
	// Default is the value until the user changes it, for a setting with a Key. It must
	// be within the bounds.
	Default int
	// Help explains the setting in the pop-up. It defaults to a sentence naming
	// the bounds.
	Help string
	// ID names the row for other features, as [dashygotui.Option.ID] does. Optional.
	ID string
	// Status says how the setting stands, instead of the badge that shows the value.
	// Optional.
	Status func(s S) dashygotui.Status
	// Warn returns a few words of warning for the state, or "" for none. They stand beside the
	// value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not
	// with a Status, which can say all of it. Optional.
	Warn func(s S) string
	// Get reads the value from the state, for a setting the application keeps.
	Get func(s S) int
	// Save checks the new value and stores it, and returns a message for the footer or an
	// error to show in the pop-up. It runs in the background with the state from when the
	// value was accepted, so it must not change what that points to.
	Save func(ctx context.Context, state S, n int) (message string, err error)
	// Ask returns a question to put before the new value is saved: a [modal.Confirm] with
	// no OnAccept, say, or nil for none. Optional.
	Ask func(ctx *dashygotui.Context[S], n int) dashygotui.Modal[S]
	// OnChange is called with the new value after it was saved. Optional.
	OnChange func(ctx *dashygotui.Context[S], n int) tea.Cmd
}

// Addons implements [dashygotui.Addon].
func (n Number[S]) Addons() []dashygotui.Addon[S] {
	s := &setting[S, int]{"Number", n.Label, n.Key, n.ID, n.Help, n.Default, false, n.Status, n.Warn, n.Get, n.Save, n.Ask, n.OnChange}
	bounds := ""
	switch {
	case n.Min >= n.Max:
		bounds = fmt.Sprintf("Min (%d) must be less than Max (%d)", n.Min, n.Max)
	case n.Get == nil && (n.Default < n.Min || n.Default > n.Max):
		bounds = fmt.Sprintf("Default (%d) is outside Min..Max (%d..%d)", n.Default, n.Min, n.Max)
	}
	words := func(v int) string { return strings.TrimSpace(strconv.Itoa(v) + " " + n.Unit) }
	return s.row(bounds, dashygotui.Option[S]{
		Badge: func(c *dashygotui.Context[S]) string { return c.Badge(words(s.value(c))) },
		Modal: func(c *dashygotui.Context[S]) dashygotui.Modal[S] {
			*changes(c)++
			help := cmp.Or(n.Help, fmt.Sprintf("A whole number from %d to %d.", n.Min, n.Max))
			return s.editor(&modal.Edit[S]{Help: help, Current: words(s.value(c))}, words, func(typed string) (int, string, error) {
				v, err := strconv.Atoi(typed)
				if err != nil || v < n.Min || v > n.Max {
					return 0, "", fmt.Errorf("%q is not a number from %d to %d", typed, n.Min, n.Max)
				}
				return v, words(v), nil
			})
		},
	})
}

// Pick is a setting chosen from a list, shown in a pop-up with the current choice
// marked. What is saved is the chosen item's Label, or its Value if it has one.
type Pick[S any] struct {
	// Key names the setting in the Store. Required and unique, unless the application
	// keeps it: then set Get and Save.
	Key string
	// Label is the row text. Required.
	Label string
	// Items are the choices; at least one, with distinct labels and values. An item's
	// Detail explains it under its label, and its Value is what is saved where that is
	// not the Label. The row shows the Label.
	Items []modal.Item
	// Rows returns the choices instead of Items when they are known only at run
	// time. It is called once each time the pop-up opens, and the list stays as it was
	// then. An item with no Label is left out. The row does not call it, so it shows the
	// saved value itself: a Status can say it better.
	Rows func(ctx *dashygotui.Context[S]) []modal.Item
	// Own, when it has a Label, is a last choice that lets the user type a value of
	// their own: a list with one item, "Automatic", and an Own is "automatic, or a
	// value of yours". Its Detail also explains the value in the editor. A saved value
	// that is none of the choices is then the user's own. Optional.
	Own modal.Item
	// Validate checks what the user typed for Own before it is saved. Optional.
	Validate func(value string) error
	// Default is what is chosen until the user picks, for a setting with a Key: a Label,
	// or a Value where the item has one. It defaults to the first of Items.
	Default string
	// Help explains the setting above the list. Optional.
	Help string
	// ID names the row for other features, as [dashygotui.Option.ID] does. Optional.
	ID string
	// Status says how the setting stands, instead of the badge that shows the value.
	// Optional.
	Status func(s S) dashygotui.Status
	// Warn returns a few words of warning for the state, or "" for none. They stand beside the
	// value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not
	// with a Status, which can say all of it. Optional.
	Warn func(s S) string
	// Get reads the value from the state, for a setting the application keeps: what Save
	// was given, or "" for none.
	Get func(s S) string
	// Save checks the chosen value and stores it, and returns a message for the footer or an
	// error to show in the list. It runs in the background with the state from when the
	// value was chosen, so it must not change what that points to. The value is never "".
	Save func(ctx context.Context, state S, value string) (message string, err error)
	// Ask returns a question to put before the chosen value is saved: a [modal.Confirm] with
	// no OnAccept, say, or nil for none. Optional.
	Ask func(ctx *dashygotui.Context[S], value string) dashygotui.Modal[S]
	// OnChange is called with the chosen value after it was saved. Optional.
	OnChange func(ctx *dashygotui.Context[S], value string) tea.Cmd
}

// Addons implements [dashygotui.Addon].
func (p Pick[S]) Addons() []dashygotui.Addon[S] {
	s := &setting[S, string]{"Pick", p.Label, p.Key, p.ID, p.Help, p.Default, false, p.Status, p.Warn, p.Get, p.Save, p.Ask, p.OnChange}
	if p.Key != "" && p.Default == "" && len(p.Items) > 0 {
		s.def = valueOf(p.Items[0])
	}
	value := func(c *dashygotui.Context[S]) string {
		v := s.value(c)
		if p.Key != "" && p.Rows == nil && p.Own.Label == "" && indexOf(p.Items, v) < 0 {
			return valueOf(p.Items[0]) // what the Store has is no longer on the list
		}
		return v
	}
	return s.row(p.itemProblem(), dashygotui.Option[S]{
		Badge: func(c *dashygotui.Context[S]) string { return c.Badge(inWords(p.Items, value(c))) },
		Modal: func(c *dashygotui.Context[S]) dashygotui.Modal[S] {
			*changes(c)++
			return p.list(c, s, value)
		},
	})
}

// list is the pop-up with the choices. value is the one that is chosen now.
func (p Pick[S]) list(c *dashygotui.Context[S], s *setting[S, string], value func(*dashygotui.Context[S]) string) dashygotui.Modal[S] {
	items := slices.Clone(p.Items)
	if p.Rows != nil {
		items = slices.DeleteFunc(slices.Clone(p.Rows(c)), func(it modal.Item) bool { return it.Label == "" })
	}
	own := -1 // the place of the user's own
	if p.Own.Label != "" {
		own = len(items)
		items = append(items, p.Own)
	}
	current := func(c *dashygotui.Context[S]) int {
		v := value(c)
		if i := indexOf(items, v); i >= 0 || v == "" {
			return i
		}
		return own
	}
	var n change[S, string]
	return &modal.Choice[S]{
		Title: p.Label, Help: p.Help, Cursor: max(current(c), 0), FooterSelect: "Save", Pending: s.pending(),
		Badge: func(c *dashygotui.Context[S]) string { return c.Badge("now " + inWords(items, value(c))) },
		Rows: func(c *dashygotui.Context[S]) []modal.Item {
			rows := slices.Clone(items)
			if i := current(c); i >= 0 {
				mark := "[current]"
				if i == own {
					mark = "[current: " + text.OneLine(value(c)) + "]"
				}
				rows[i].Badge = strings.TrimSpace(rows[i].Badge + " " + c.Theme().Green.Render(mark))
			}
			return rows
		},
		// For a value of the user's own the question is the editor. It saves by itself.
		Ask: func(c *dashygotui.Context[S], i int) dashygotui.Modal[S] {
			if i == own {
				return s.editor(&modal.Edit[S]{Help: p.Own.Detail, Current: inWords(items, value(c)), Validate: p.Validate},
					func(v string) string { return inWords(items, v) },
					func(typed string) (string, string, error) { return typed, typed, nil })
			}
			n = s.change(c, valueOf(items[i]), items[i].Label)
			return n.ask(c, n.to)
		},
		Save:    func(ctx context.Context, _ int) (string, error) { return n.run(ctx) },
		OnSaved: func(c *dashygotui.Context[S], _ string) tea.Cmd { return n.done(c) },
	}
}

// itemProblem says what is wrong with the choices, or "".
func (p Pick[S]) itemProblem() string {
	switch {
	case p.Validate != nil && p.Own.Label == "":
		return "it has a Validate, which checks what is typed for Own, but no Own"
	case p.Rows != nil && len(p.Items) > 0:
		return "it has both Items and Rows: use one"
	case p.Rows != nil:
		return ""
	case len(p.Items) == 0:
		return "it has no Items to pick from"
	}
	for i, it := range p.Items {
		before := p.Items[:i]
		switch {
		case it.Label == "":
			return "it has an item with no Label"
		case slices.ContainsFunc(before, func(other modal.Item) bool { return other.Label == it.Label }):
			return fmt.Sprintf("it has two items labelled %q", it.Label)
		case indexOf(before, valueOf(it)) >= 0:
			return fmt.Sprintf("it has two items with the Value %q", valueOf(it))
		}
	}
	if p.Default != "" && indexOf(p.Items, p.Default) < 0 && p.Own.Label == "" {
		return fmt.Sprintf("Default %q is not one of its items", p.Default)
	}
	return ""
}

// valueOf is what choosing it saves.
func valueOf(it modal.Item) string { return cmp.Or(it.Value, it.Label) }

// indexOf is the place of the first item with the value v, or -1.
func indexOf(items []modal.Item, v string) int {
	return slices.IndexFunc(items, func(it modal.Item) bool { return valueOf(it) == v })
}

// inWords is how a row and its pop-up name the value v: by the label of its item, if it
// has one.
func inWords(items []modal.Item, v string) string {
	if i := indexOf(items, v); i >= 0 {
		return items[i].Label
	}
	return shown(v)
}

// shown is a text as a badge shows it.
func shown(v string) string { return cmp.Or(text.OneLine(v), "not set") }

// Text is a text setting, edited in a one-line pop-up. Secret masks the input and
// hides the value, for tokens and passwords.
type Text[S any] struct {
	// Key names the setting in the Store. Required and unique, unless the application
	// keeps it: then set Get and Save.
	Key string
	// Label is the row text. Required.
	Label string
	// Default is the value until the user changes it, for a setting with a Key. Optional.
	Default string
	// Help explains the setting in the pop-up. Optional.
	Help string
	// Secret masks the input, and shows only "set" or "not set" as the badge. The value
	// is not shown anywhere, as [modal.Edit.Secret] says. With a Save it needs no Get;
	// then only a Status can say whether it is set. It hides the value on the screen only:
	// with a Key, the Store writes it to the settings file as it was typed. Keep a password
	// with a Save of your own.
	Secret bool
	// Repeat asks for a new value twice, as [modal.Edit.Repeat] does: for a password.
	Repeat bool
	// Limit is the longest value accepted, in characters. The default is 200.
	Limit int
	// AllowEmpty lets the user save an empty value, which clears the setting
	// back to Default. Save is given "".
	AllowEmpty bool
	// Validate checks a value before it is saved. Optional.
	Validate func(value string) error
	// ID names the row for other features, as [dashygotui.Option.ID] does. Optional.
	ID string
	// Status says how the setting stands, instead of the badge that shows the value.
	// Optional.
	Status func(s S) dashygotui.Status
	// Warn returns a few words of warning for the state, or "" for none. They stand beside the
	// value, "[ON ✓] [! restart to use it]", and are the first to go on a narrow panel. Not
	// with a Status, which can say all of it. Optional.
	Warn func(s S) string
	// Get reads the value from the state, for a setting the application keeps: "" when
	// there is none.
	Get func(s S) string
	// Save checks the new value and stores it, and returns a message for the footer or an
	// error to show in the pop-up. It runs in the background with the state from when the
	// value was accepted, so it must not change what that points to.
	Save func(ctx context.Context, state S, value string) (message string, err error)
	// Ask returns a question to put before the new value is saved: a [modal.Confirm] with
	// no OnAccept, say, or nil for none. Optional.
	Ask func(ctx *dashygotui.Context[S], value string) dashygotui.Modal[S]
	// OnChange is called with the new value after it was saved. Optional.
	OnChange func(ctx *dashygotui.Context[S], value string) tea.Cmd
}

// Addons implements [dashygotui.Addon].
func (t Text[S]) Addons() []dashygotui.Addon[S] {
	s := &setting[S, string]{"Text", t.Label, t.Key, t.ID, t.Help, t.Default, t.Secret, t.Status, t.Warn, t.Get, t.Save, t.Ask, t.OnChange}
	badge := func(c *dashygotui.Context[S]) string {
		v := s.value(c)
		if t.Secret && v != "" {
			v = "set"
		}
		return c.Badge(shown(v))
	}
	if t.Save != nil && t.Get == nil {
		badge = nil // nobody knows whether it is set
	}
	addons := s.row("", dashygotui.Option[S]{
		Badge: badge,
		Modal: func(c *dashygotui.Context[S]) dashygotui.Modal[S] {
			*changes(c)++
			ed := &modal.Edit[S]{Help: t.Help, Secret: t.Secret, Repeat: t.Repeat, Limit: t.Limit, AllowEmpty: t.AllowEmpty, Validate: t.Validate}
			ed.Current = s.value(c) // that of a Secret is not shown, and stays hidden when there is a new one
			if !t.Secret {
				ed.Initial = ed.Current
			}
			return s.editor(ed, func(v string) string { return v },
				func(typed string) (string, string, error) { return cmp.Or(typed, t.Default), "saved", nil })
		},
	})
	if t.Secret {
		addons = append(addons, hidden[S]{s})
	}
	return addons
}

// hidden stands for the value of a Secret. The dashboard asks for it by the method Hidden, to take
// it out of what is said.
type hidden[S any] struct{ *setting[S, string] }

func (h hidden[S]) Addons() []dashygotui.Addon[S] { return nil }
func (h hidden[S]) Hidden(c *dashygotui.Context[S], ready bool) string {
	if h.get != nil && !ready {
		return "" // the state may be empty
	}
	return h.value(c)
}

// invalid returns an addon that reports a mistake in a setting at startup.
func invalid[S any](format string, args ...any) []dashygotui.Addon[S] {
	return []dashygotui.Addon[S]{dashygotui.Invalid[S]{Reason: fmt.Sprintf(format, args...)}}
}
