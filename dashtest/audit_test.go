package dashtest_test

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
)

type auditState struct{}

type actx = dashygotui.Context[auditState]

// failureLog is a testing.TB that records failures instead of failing the test.
type failureLog struct {
	testing.TB
	mu   sync.Mutex
	errs []string
}

func (r *failureLog) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, strings.TrimSpace(sprintf(format, args...)))
}

func (r *failureLog) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	runtimeGoexit()
}

// audit runs dashtest.Audit on cfg against a failureLog and returns what failed.
func audit(t *testing.T, cfg dashygotui.Config[auditState], opts ...dashtest.AuditOption) []string {
	t.Helper()
	rec := &failureLog{TB: t}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		dashtest.Audit(rec, cfg, opts...)
	}()
	wg.Wait()
	return rec.errs
}

// goodConfig is a small dashboard that obeys every rule.
func goodConfig() dashygotui.Config[auditState] {
	r := collect.New[auditState]()
	r.Add(
		dashygotui.Option[auditState]{Label: "About",
			Modal: func(*actx) dashygotui.Modal[auditState] {
				return &modal.Notice[auditState]{Title: "About", Lines: []string{"plain ascii text"}}
			}},
		dashygotui.View[auditState]{ID: "v", Title: "A View",
			Body: func(*actx, dashygotui.Size) []string { return []string{"hello"} },
			Row:  dashygotui.Option[auditState]{Note: "full screen"}},
	)
	return dashygotui.Config[auditState]{
		Title: "T", Map: dashygotui.Map[auditState]{Pages: []dashygotui.Page[auditState]{{ID: "p", Title: "Page", Panels: []dashygotui.Panel[auditState]{
			{Widget: dashygotui.Widget[auditState]{Title: "Widget", Render: func(*actx, dashygotui.Size) []string { return []string{"ok"} }}},
			{Title: "Section", Items: []dashygotui.Addon[auditState]{r.All("s")}},
		}}}},
		Poll: func(context.Context) (auditState, error) { return auditState{}, nil },
	}
}

// addWidget adds w as a panel of the configuration's page.
func addWidget(c *dashygotui.Config[auditState], w dashygotui.Widget[auditState]) {
	c.Map.Pages[0].Panels = append(c.Map.Pages[0].Panels, dashygotui.Panel[auditState]{Widget: w})
}

func TestAuditPassesAWellBehavedDashboard(t *testing.T) {
	if errs := audit(t, goodConfig(), dashtest.WalkOptions()); len(errs) != 0 {
		t.Errorf("a good dashboard failed the audit:\n%s", strings.Join(errs, "\n"))
	}
}

// newFormsConfig is goodConfig with rows that have a Status and a name, a widget of
// Fields, and a window; its texts end in mark.
func newFormsConfig(mark string) dashygotui.Config[auditState] {
	type option = dashygotui.Option[auditState]
	cfg := goodConfig()
	pct := 41.5
	status := func(tone dashygotui.Tone, words string) func(auditState) dashygotui.Status {
		return func(auditState) dashygotui.Status { return dashygotui.Status{Tone: tone, Text: words + mark} }
	}
	addWidget(&cfg, dashygotui.Widget[auditState]{Title: "Fields", Fields: func(c *actx) []panel.Field {
		return []panel.Field{
			{Label: "Load", Meter: &pct, More: []string{"3 of 8"}, Note: "a note" + mark},
			{Label: "See", Value: c.RowRef("inside")},
			{Label: "Error", Value: strings.Repeat("a long line of text ", 20)},
		}
	}})
	collect.From(cfg).Add(
		option{ID: "good", Label: "Good", Status: status(dashygotui.ToneGood, "Running"), Do: func(c *actx) { c.Flash("See " + c.RowRef("inside")) }},
		option{ID: "bad", Label: "Bad", Status: status(dashygotui.ToneDanger, "a reason that is much too long for the row it is shown in"),
			Ask: func(*actx) dashygotui.Modal[auditState] { return &modal.Confirm[auditState]{Title: "Sure?"} }, Do: func(*actx) {}},
		option{Label: "Again", Status: status(dashygotui.ToneMuted, "Off"), Run: func(c *actx) tea.Cmd { return c.RunRow("bad") }},
		dashygotui.Page[auditState]{Title: "Window", Panels: []dashygotui.Panel[auditState]{{Title: "Inside", Items: []dashygotui.Addon[auditState]{
			option{ID: "inside", Label: "Inside", Status: status(dashygotui.ToneWarn, "not applied"), Do: func(*actx) {}}}}}},
	)
	return cfg
}

func TestAuditCoversStatusFieldsAndNamesOfRows(t *testing.T) {
	if errs := audit(t, newFormsConfig(""), dashtest.WalkOptions()); len(errs) != 0 {
		t.Errorf("a good dashboard failed the audit:\n%s", strings.Join(errs, "\n"))
	}
	errs := strings.Join(audit(t, newFormsConfig(" \u2713")), "\n")
	for _, where := range []string{"page p (tty)", "Window (tty)"} { // the page's rows and fields, and the window's row
		if !strings.Contains(errs, where+" drew") {
			t.Errorf("a symbol the console cannot show is not reported for %s:\n%s", where, errs)
		}
	}
}

func TestAuditFailsOnABrokenRegistration(t *testing.T) {
	cfg := goodConfig()
	collect.From(cfg).Add(dashygotui.Option[auditState]{Label: "Idle"}) // does nothing: a startup error
	errs := audit(t, cfg)
	if len(errs) == 0 || !strings.Contains(errs[0], "building the dashboard") || !strings.Contains(errs[0], `option "Idle" needs exactly one`) {
		t.Errorf("errors = %v", errs)
	}
}

func TestAuditCatchesAPanicWithItsLocation(t *testing.T) {
	cfg := goodConfig()
	addWidget(&cfg, dashygotui.Widget[auditState]{Title: "Boom",
		Render: func(*actx, dashygotui.Size) []string { panic("kaboom") }})
	errs := audit(t, cfg)
	found := false
	for _, e := range errs {
		if strings.Contains(e, "panicked: kaboom") && strings.Contains(e, "page p") {
			found = true
		}
	}
	if !found {
		t.Errorf("want a panic report naming the page, got:\n%s", strings.Join(errs, "\n"))
	}
}

func TestAuditCatchesGlyphsTheConsoleCannotShow(t *testing.T) {
	cfg := goodConfig()
	addWidget(&cfg, dashygotui.Widget[auditState]{Title: "Glyph",
		Render: func(*actx, dashygotui.Size) []string { return []string{"done ✓"} }})
	errs := audit(t, cfg)
	found := false
	for _, e := range errs {
		if strings.Contains(e, "U+2713") && strings.Contains(e, "tty") {
			found = true
		}
	}
	if !found {
		t.Errorf("want the check mark reported in TTY mode, got:\n%s", strings.Join(errs, "\n"))
	}
	for _, e := range errs {
		if strings.Contains(e, "(unicode)") {
			t.Errorf("a glyph is fine in Unicode mode: %s", e)
		}
	}
}

// The help is drawn over every page and view, with the text of its first row, and nothing of the
// application's runs for it.
// The names of people, files and places are the application's data, in whatever script. A symbol is
// not, though it may look like a letter.
func TestAuditLetsLettersPass(t *testing.T) {
	draws := func(s string) []string {
		c := goodConfig()
		addWidget(&c, dashygotui.Widget[auditState]{Title: "People", Render: func(*actx, dashygotui.Size) []string { return []string{s} }})
		return audit(t, c)
	}
	for _, name := range []string{"José", "Zoë Ångström", "Jose\u0301", "Łukasz", "Ελένη", "Борис", "山田太郎", "محمد", "शर्मा", "٣٤", "ß æ ø"} {
		if errs := draws(name); len(errs) > 0 {
			t.Errorf("%s: %q", name, errs)
		}
	}
	for _, symbol := range []string{"…", "“", "–", "✓", "●", "→", "€", "°", "²", "½", "\u00a0", "⠋", "🙂", "╭"} {
		if errs := draws("a " + symbol + " b"); len(errs) == 0 || !strings.Contains(errs[0], fmt.Sprintf("drew %q", []rune(symbol)[0])) {
			t.Errorf("%s has passed: %q", symbol, errs)
		}
	}
}

func TestAuditDrawsTheHelp(t *testing.T) {
	cfg := goodConfig()
	cfg.Map.Pages[0].Help = "Everything \u2013 and more"
	ran := 0
	cfg.Map.Shortcuts = []dashygotui.Shortcut[auditState]{{Key: "?", Do: func(*actx) { ran++ }}, {Key: "f1", Do: func(*actx) { ran++ }}}
	collect.From(cfg).Add(dashygotui.Page[auditState]{ID: "w", Row: dashygotui.Option[auditState]{Label: "Window", Help: "A window \u2026"}, Panels: []dashygotui.Panel[auditState]{
		{Widget: dashygotui.Widget[auditState]{Title: "In it", Render: func(*actx, dashygotui.Size) []string { return nil }}}}})
	errs := strings.Join(audit(t, cfg), "\n")
	for _, want := range []string{"the help of page p (tty) drew", "the help of view w (tty) drew"} {
		if !strings.Contains(errs, want) {
			t.Errorf("the audit does not say %q:\n%s", want, errs)
		}
	}
	if strings.Contains(errs, "(unicode)") || strings.Contains(errs, "audit: page") || ran > 0 {
		t.Errorf("the shortcuts ran %d times:\n%s", ran, errs)
	}
	cfg.Keys.Help = key.NewBinding(key.WithKeys("?"), key.WithDisabled())
	if errs := audit(t, cfg); len(errs) > 0 {
		t.Errorf("a help that is switched off is drawn:\n%s", strings.Join(errs, "\n"))
	}
}

// With other keys, or none, for the next page and for opening a row, and with a view to start in,
// the audit still draws every page and opens every row.
func TestAuditGoesEverywhereWithAnyKeys(t *testing.T) {
	off := key.NewBinding(key.WithKeys("tab"), key.WithDisabled())
	bind := func(name string) key.Binding { return key.NewBinding(key.WithKeys(name)) }
	for name, change := range map[string]func(*dashygotui.Config[auditState]){
		"default keys": func(*dashygotui.Config[auditState]) {},
		"other keys": func(c *dashygotui.Config[auditState]) {
			c.Keys.NextPage, c.Keys.Select = bind("ctrl+n"), bind("ctrl+o")
		},
		"switched off":       func(c *dashygotui.Config[auditState]) { c.Keys.NextPage, c.Keys.Select = off, off },
		"keys that do harm":  func(c *dashygotui.Config[auditState]) { c.Keys.NextPage, c.Keys.Quit = bind("ctrl+n"), bind("tab") },
		"a view to start in": func(c *dashygotui.Config[auditState]) { c.StartView = []string{"v"} },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := goodConfig()
			opened := 0
			cfg.Map.Pages = append(cfg.Map.Pages, dashygotui.Page[auditState]{Title: "Two", Panels: []dashygotui.Panel[auditState]{
				{Widget: dashygotui.Widget[auditState]{Title: "W", Render: func(*actx, dashygotui.Size) []string { return []string{"\u2713"} }}},
				{Title: "Rows", Items: []dashygotui.Addon[auditState]{dashygotui.Option[auditState]{Label: "Open", Do: func(*actx) { opened++ }}}}}})
			change(&cfg)
			errs := strings.Join(audit(t, cfg, dashtest.WalkOptions()), "\n")
			if !strings.Contains(errs, "audit: page Two (tty) drew") || strings.Contains(errs, "page p") {
				t.Errorf("page Two was not drawn:\n%s", errs)
			}
			if opened != 2 { // in both modes
				t.Errorf("the row was opened %d times, want 2", opened)
			}
		})
	}
}

// A symbol may be drawn only where there is little room, such as the one with which text.Trunc cuts a
// line short.
func TestAuditLooksForSymbolsAtEverySize(t *testing.T) {
	drawn := func(cut func(*actx, string, int) string) string {
		cfg := goodConfig()
		cfg.Map.Pages[0].Panels = []dashygotui.Panel[auditState]{{Widget: dashygotui.Widget[auditState]{Title: "Long",
			Render: func(c *actx, s dashygotui.Size) []string {
				return []string{cut(c, strings.Repeat("words ", 9), s.Cols)}
			}}}}
		return strings.Join(audit(t, cfg), "\n")
	}
	if errs := drawn(func(c *actx, s string, w int) string { return c.Theme().Trunc(s, w) }); errs != "" {
		t.Errorf("the theme's ellipsis is reported:\n%s", errs)
	}
	errs := drawn(func(_ *actx, s string, w int) string { return text.Trunc(s, w) })
	if !strings.HasPrefix(errs, "audit: page p (tty) drew '\u2026' (U+2026) in TTY mode, at 40x10") {
		t.Errorf("one that is only drawn on a narrow terminal is not reported:\n%s", errs)
	}
}

func TestAuditWalksOptionsOnlyWhenAsked(t *testing.T) {
	cfg := goodConfig()
	opened := 0
	collect.From(cfg).Add(dashygotui.Option[auditState]{Label: "Probe",
		Do: func(*actx) { opened++ }})
	if audit(t, cfg); opened != 0 {
		t.Fatalf("Audit ran an option without WalkOptions (%d times)", opened)
	}
	audit(t, cfg, dashtest.WalkOptions())
	if opened == 0 {
		t.Error("WalkOptions should have opened the option")
	}
}

func TestOutline(t *testing.T) {
	dash, err := dashygotui.New(goodConfig())
	if err != nil {
		t.Fatal(err)
	}
	out := dash.Outline()
	if len(out.Pages) != 1 || out.Pages[0] != "p" || len(out.Views) != 1 || out.Views[0] != "v" {
		t.Errorf("outline = %+v", out)
	}
	if len(out.Options) != 2 || out.Options[0].Number != 1 || out.Options[1].Label != "A View" || out.Options[0].Page != "p" {
		t.Errorf("options = %+v", out.Options)
	}
}

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

func runtimeGoexit() { runtime.Goexit() }
