package dashtest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"charm.land/bubbles/v2/key"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/text"
)

// AuditOption tunes [Audit].
type AuditOption func(*auditSettings)

type auditSettings struct{ walk bool }

// WalkOptions makes [Audit] also open every option of every page and check what
// it shows. That runs the application's real actions, so use it with a fake
// poll function and an in-memory store, and not with options that start real
// processes.
func WalkOptions() AuditOption { return func(s *auditSettings) { s.walk = true } }

// auditSizes are the terminal sizes an audit draws everything at, from absurdly
// small to large.
func auditSizes() [][2]int {
	return [][2]int{{1, 1}, {5, 3}, {20, 6}, {39, 9}, {40, 10}, {41, 11}, {60, 15}, {80, 24}, {120, 40}, {200, 60}}
}

// ttySafe reports whether r may be drawn on the Linux console. A letter, a mark on one and a digit
// are of a name, in whatever script: that is the application's data, and nobody can choose another.
func ttySafe(r rune) bool {
	return (r >= 0x20 && r <= 0x7e) || strings.ContainsRune("─│┌┐└┘├┤░▒▓█", r) || unicode.In(r, unicode.L, unicode.M, unicode.Nd)
}

// Audit checks an application's dashboard against the library's rendering
// rules, with no application code of its own to write: put one call in the
// application's tests.
//
// It builds the dashboard (a configuration or registration error fails the
// test), then draws every page and every view, each also with the help screen over
// it, at a sweep of terminal sizes from 1x1 to 200x60 and requires each frame to be
// exactly the terminal's size, with no panic. It then repeats the pages and views in TTY
// mode and requires that at each size only characters the Linux console can show were drawn:
// text.Trunc, for one, ends in "…", where the theme's Trunc has what the console can show.
// Letters and digits of any script pass, since they are in the names of people and files.
// With [WalkOptions] it also opens every option of every page and checks that the result
// obeys the same rules. Which keys the application has bound makes no difference.
//
// The audit never touches the user's settings if cfg.Store is nil (it is in
// memory then), and cfg.Poll should be a fake.
func Audit[S any](tb testing.TB, cfg dashygotui.Config[S], opts ...AuditOption) {
	tb.Helper()
	var set auditSettings
	for _, o := range opts {
		o(&set)
	}
	dash, err := dashygotui.New(cfg)
	if err != nil {
		tb.Fatalf("dashtest.Audit: building the dashboard: %v", err)
	}
	out := dash.Outline()
	keys, own := dashygotui.DefaultKeyMap(), &cfg.Keys
	own.Help = withKey(own.Help, keys.Help, helpKey)
	own.NextPage = withKey(own.NextPage, keys.NextPage, nextKey)
	own.Select = withKey(own.Select, keys.Select, openKey)
	cfg.StartView = nil // or else that would be drawn in place of the pages

	for _, tty := range []bool{false, true} {
		c := cfg
		if tty {
			c.Glyphs = dashygotui.GlyphsTTY
		}
		mode := map[bool]string{false: "unicode", true: "tty"}[tty]

		for i, id := range out.Pages {
			what := "page " + id + " (" + mode + ")"
			try(tb, what, func() {
				d := New(tb, c, 120, 40)
				fill(d)
				for range i {
					d.Press(nextKey)
				}
				audit(tb, d, what, tty)
				d.Press(helpKey)
				audit(tb, d, "the help of "+what, tty)
			})
		}
		for _, id := range out.Views {
			what := "view " + id + " (" + mode + ")"
			try(tb, what, func() {
				vc := c
				vc.StartView = []string{id}
				d := New(tb, vc, 120, 40)
				fill(d)
				audit(tb, d, what, tty)
				d.Press(helpKey)
				audit(tb, d, "the help of "+what, tty)
			})
		}
		if set.walk {
			for _, o := range out.Options {
				what := fmt.Sprintf("option [%d] %s (%s)", o.Number, o.Label, mode)
				try(tb, what, func() {
					d := New(tb, c, 120, 40)
					fill(d)
					d.Type(fmt.Sprint(o.Number))
					d.Press(openKey)
					audit(tb, d, what, tty)
				})
			}
		}
	}
}

// These keys are on no keyboard. With them the audit opens the help, turns the pages and opens the
// rows, whatever the application has bound to that: the keys for the user may be for something of
// its own, which an audit must not do.
const (
	helpKey = "dashtest.help"
	nextKey = "dashtest.next"
	openKey = "dashtest.open"
)

// withKey is b, by default def, with the key name after its own, so that the screen still names one
// of those. A help that is switched off stays so, but no page and no row is left out for that.
func withKey(b, def key.Binding, name string) key.Binding {
	if len(b.Keys()) == 0 {
		b = def
	}
	if name != helpKey {
		b.SetEnabled(true)
	}
	if b.Enabled() {
		b.SetKeys(append(slices.Clone(b.Keys()), name)...)
	}
	return b
}

// try runs one audited scenario and reports a panic in it, instead of letting
// it end the test with no hint of where.
func try(tb testing.TB, what string, f func()) {
	tb.Helper()
	defer func() {
		if r := recover(); r != nil {
			tb.Errorf("audit: %s panicked: %v", what, r)
		}
	}()
	f()
}

// fill lets the graphs and logs gather a few samples.
func fill(d *Driver) {
	for range 4 {
		d.Advance(time.Second)
	}
}

// audit draws what is on screen at every size and reports every broken rule. A
// panic ends the scenario; try reports it.
func audit(tb testing.TB, d *Driver, what string, tty bool) {
	tb.Helper()
	seen := map[rune]bool{}
	for _, sz := range auditSizes() {
		cols, rows := sz[0], sz[1]
		d.Resize(cols, rows)
		lines := d.Lines()
		if len(lines) != rows {
			tb.Errorf("audit: %s at %dx%d drew %d rows, want %d", what, cols, rows, len(lines), rows)
			continue
		}
		for _, r := range strings.Join(lines, "") {
			if tty && !ttySafe(r) && !seen[r] {
				seen[r] = true
				tb.Errorf("audit: %s drew %q (U+%04X) in TTY mode, at %dx%d; use the theme's glyphs (Context.Theme().G) and plain ASCII", what, r, r, cols, rows)
			}
		}
		for i, l := range lines {
			if w := text.Width(l); w != cols {
				tb.Errorf("audit: %s at %dx%d: row %d is %d cells wide, want %d", what, cols, rows, i+1, w, cols)
				break
			}
		}
	}
	d.Resize(120, 40)
}
