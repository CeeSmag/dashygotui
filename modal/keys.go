package modal

import (
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/internal/keylabel"
	"github.com/CeeSmag/dashygotui/internal/scroll"
	"github.com/CeeSmag/dashygotui/theme"
)

// action is what a key does in a pop-up.
type action int

const (
	actNone action = iota
	actAccept
	actCancel
	actType // a character for a text field, or an entry's number
	actFind // look for something in a list
	actUp   // the movement keys, in the order of package scroll; see moves
	actDown
	actPageUp
	actPageDown
	actFirst
	actLast
	actTaken // used by the dashboard before the pop-up sees it
	actOwn   // one of the application's keys, see [Notice.Keys]
	actMore  // go on in a text that has not been read, see [question]
)

// moves is the movement that a stands for, or scroll.None.
func (a action) moves() scroll.Key {
	if a < actUp || a > actLast {
		return scroll.None
	}
	return scroll.Up + scroll.Key(a-actUp)
}

// rule gives some keys an action.
type rule struct {
	does action
	has  func(name string) bool
}

// rules are what the keys of one pop-up do; the first rule that has a key
// wins. Each pop-up lists the keys that always mean the same in it, then the
// dashboard's own bindings, then the spare keys it accepts as well: a rebound
// key never takes over the pop-up's digits, y, n or text, and is never shadowed
// by a spare letter.
type rules []rule

// own is a rule for keys fixed by the pop-up. Capitals count too.
func own(does action, names ...string) rule {
	return rule{does, func(name string) bool { return slices.Contains(names, strings.ToLower(name)) }}
}

// bound is a rule for the keys of a dashboard binding.
func bound(does action, b key.Binding) rule {
	return rule{does, func(name string) bool { return slices.Contains(keylabel.Keys(b), name) }}
}

// action returns what the key called name does.
func (rs rules) action(name string) action {
	for _, r := range rs {
		if r.has(name) {
			return r.does
		}
	}
	return actNone
}

// keys returns the keys of b that do what is asked in this pop-up.
func (rs rules) keys(b key.Binding, does action) []string {
	return slices.DeleteFunc(keylabel.Keys(b), func(name string) bool { return rs.action(name) != does })
}

// first returns the first key of b that does what is asked in this pop-up, or
// def, the pop-up's own key for it.
func (rs rules) first(b key.Binding, does action, def string) string {
	return keylabel.First(rs.keys(b, does), def)
}

// upDown labels the keys that go up and down in the pop-up.
func (rs rules) upDown(th *theme.Theme, k dashygotui.KeyMap) string {
	return keylabel.Pair(th.G, rs.first(k.Up, actUp, "up"), rs.first(k.Down, actDown, "down"))
}

// back labels the key that cancels the pop-up.
func (rs rules) back(k dashygotui.KeyMap) string {
	return keylabel.Name(rs.first(k.Back, actCancel, "esc"))
}

// choiceRules are the keys of a [Choice].
func choiceRules(k dashygotui.KeyMap) rules {
	return rules{
		{actType, isDigit}, own(actAccept, "enter"), own(actCancel, "esc"),
		bound(actUp, k.Up), bound(actDown, k.Down), bound(actPageUp, k.PageUp), bound(actPageDown, k.PageDown),
		bound(actFirst, k.Home), bound(actLast, k.End), bound(actAccept, k.Select), bound(actCancel, k.Back),
		bound(actFind, k.Find),
		own(actUp, "up", "k"), own(actDown, "down", "j"), own(actPageUp, "pgup"), own(actPageDown, "pgdown"),
		own(actFirst, "home"), own(actLast, "end"), own(actAccept, "space"), own(actCancel, "q"),
	}
}

// confirmRules are the keys of a [Confirm]. Select goes on in its text and never accepts: what a
// confirmation guards takes a deliberate Enter or y.
func confirmRules(k dashygotui.KeyMap) rules {
	return rules{
		own(actAccept, "enter", "y"), own(actCancel, "esc", "n"),
		bound(actUp, k.Up), bound(actDown, k.Down), bound(actPageUp, k.PageUp), bound(actPageDown, k.PageDown),
		bound(actFirst, k.Home), bound(actLast, k.End), bound(actCancel, k.Back), bound(actMore, k.Select),
		own(actUp, "up", "k"), own(actDown, "down", "j"), own(actPageUp, "pgup"), own(actPageDown, "pgdown"),
		own(actFirst, "home"), own(actLast, "end"), own(actCancel, "q"),
	}
}

// sliderRules are the keys of a [Slider]; up is more and down is less. The page keys scroll
// its text.
func sliderRules(k dashygotui.KeyMap) rules {
	return rules{
		own(actAccept, "enter"), own(actCancel, "esc"), own(actUp, "+", "="), own(actDown, "-"),
		bound(actDown, k.Left), bound(actUp, k.Right), bound(actDown, k.Down), bound(actUp, k.Up),
		bound(actPageUp, k.PageUp), bound(actPageDown, k.PageDown),
		bound(actFirst, k.Home), bound(actLast, k.End), bound(actCancel, k.Back),
		own(actDown, "left", "down", "h"), own(actUp, "right", "up", "l"), own(actPageUp, "pgup"), own(actPageDown, "pgdown"),
		own(actFirst, "home"), own(actLast, "end"), own(actCancel, "q"),
	}
}

// takenRules are the keys that the application cannot have for a [Notice]: Esc, and
// those the dashboard uses before the pop-up sees them.
func takenRules(k dashygotui.KeyMap) rules {
	rs := rules{own(actCancel, "esc")}
	for _, b := range []key.Binding{k.Up, k.Down, k.PageUp, k.PageDown, k.Home, k.End, k.Force} {
		rs = append(rs, bound(actTaken, b))
	}
	return rs
}

// noticeRules are the keys of a [Notice]. Except for Esc, a scroll key never
// closes it, and neither does any of keys, the application's own. A live one, with
// such keys or something to do on closing, is not closed by a stray Enter or Space.
func noticeRules(k dashygotui.KeyMap, live bool, keys ...string) rules {
	rs := append(takenRules(k), own(actOwn, keys...))
	if live {
		return append(rs, own(actCancel, "q"), bound(actCancel, k.Back))
	}
	return append(rs, own(actCancel, "enter", "space", "b", "q"), bound(actCancel, k.Select), bound(actCancel, k.Back))
}

// editRules are the keys of an [Edit].
func editRules(k dashygotui.KeyMap) rules { return fieldRules(k, "esc", "ctrl+b") }

// typedRules are the keys of a [Typed].
func typedRules(k dashygotui.KeyMap) rules { return fieldRules(k, "esc") }

// fieldRules are the keys of a pop-up with a text field: a key that types or
// edits always does that, whatever it is bound to. Up and down do neither in a field of one
// line. They scroll the text above it, whatever they are bound to: a mouse wheel sends them.
// closers are the pop-up's own cancel keys.
func fieldRules(k dashygotui.KeyMap, closers ...string) rules {
	return rules{
		own(actAccept, "enter"), own(actCancel, closers...), own(actUp, "up"), own(actDown, "down"), {actType, isFieldKey},
		bound(actUp, k.Up), bound(actDown, k.Down), bound(actPageUp, k.PageUp), bound(actPageDown, k.PageDown),
		bound(actFirst, k.Home), bound(actLast, k.End), bound(actCancel, k.Back),
		own(actPageUp, "pgup"), own(actPageDown, "pgdown"),
	}
}

func isDigit(name string) bool { return len(name) == 1 && name[0] >= '0' && name[0] <= '9' }

// isFieldKey reports whether the key called name belongs to a text field: it
// types a character, the field binds it, or it is an editing key with a
// modifier the field makes nothing of ("shift+backspace").
func isFieldKey(name string) bool {
	if utf8.RuneCountInString(name) == 1 {
		return true
	}
	// Every binding of the field's key map, whatever a new version adds.
	km := reflect.ValueOf(textinput.DefaultKeyMap())
	for i := range km.NumField() {
		if !km.Field(i).CanInterface() {
			continue
		}
		if b, ok := km.Field(i).Interface().(key.Binding); ok && slices.Contains(b.Keys(), name) {
			return true
		}
	}
	base := name[strings.LastIndex(name, "+")+1:]
	return slices.Contains([]string{"backspace", "delete", "left", "right", "up", "down", "home", "end", "space"}, base)
}
