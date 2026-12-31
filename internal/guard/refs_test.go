package guard_test

import (
	"strings"
	"testing"

	"github.com/CeeSmag/dashygotui/internal/guard"
)

// refApp is an application whose map has the window "network", whose restart_opt.go has the
// row "restart", and whose asks_opt.go has body as the body of its Run.
func refApp(t *testing.T, body string, more ...guard.Source) []guard.Source {
	t.Helper()
	files := []guard.Source{
		mapSrc(t, mapAddons+guard.MapFile, `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map {
	return dashboard.Map{Pages: []dashboard.Page{{ID: "main", Panels: []dashboard.Panel{{Items: []dashboard.Addon{
		restartOpt, asksOpt, dashboard.Page{ID: "network", Row: networkSubpage}}}}}}}
}`),
		mapSrc(t, mapAddons+"network_subpage.go", `package addons
import "example.com/app/dashboard"
var networkSubpage = dashboard.Option{Label: "Network"}`),
		mapSrc(t, mapAddons+"restart_opt.go", `package addons
import "example.com/app/dashboard"
var restartOpt = dashboard.Option{ID: "restart", Label: "Restart"}`),
		mapSrc(t, mapAddons+"asks_opt.go", `package addons
import "example.com/app/dashboard"
var asksOpt = dashboard.Option{Label: "Asks", Do: func(c *dashboard.Ctx) { `+body+` }}`),
	}
	return append(files, more...)
}

func TestA15NamesARowThatIsThere(t *testing.T) {
	t.Parallel()
	feature := func(name, code string) guard.Source {
		return mapSrc(t, mapAddons+name, "package addons\nimport (\n\"example.com/app/dashboard\"\n\"github.com/CeeSmag/dashygotui/stdaddons\"\n\"github.com/CeeSmag/dashygotui/steps\"\n)\n"+code)
	}
	dash := func(code string) guard.Source {
		return mapSrc(t, mapDash+"dashboard.go", "package dashboard\nimport \"github.com/CeeSmag/dashygotui\"\ntype (\nState struct{}\nCtx = dashygotui.Context[State]\n)\n"+code)
	}
	tests := []struct {
		name string
		body string // of a feature's Do
		more []guard.Source
		want int // findings
	}{
		{name: "a row of another feature", body: `c.Flash(c.RowRef("restart")); c.RunRow("restart")`},
		{name: "a window, by the ID its page has in the map", body: `c.RowRef("network")`},
		{name: "a typing mistake", body: "c.Flash(c.RowRef(\"restrat\")); c.RunRow(`restrat`)", want: 2},
		{name: "a mistake in an unplaced depth", body: `func() { if true { c.Flash("see " + c.RowRef("restrat")) } }()`, want: 1},

		{name: "a view", body: `c.RowRef("log")`, more: []guard.Source{feature("log_view.go", `var logView = dashboard.View{ID: "log"}`)}},
		{name: "a setting", body: `c.RowRef("token")`, more: []guard.Source{feature("token_opt.go", `var tokenOpt = stdaddons.Text[dashboard.State]{ID: "token"}`)}},
		{name: "a setting beside a type called ID", body: `c.RowRef("token")`, more: []guard.Source{feature("token_opt.go", `type ID string
var tokenOpt = stdaddons.Text[dashboard.State]{ID: "token"}`)}},
		{name: "a job", body: `c.RunRow("backup")`, more: []guard.Source{feature("backup_opt.go", `var backupOpt = stdaddons.Job[dashboard.State]{ID: "backup"}`)}},
		{name: "a list of steps", body: `c.RunRow("setup")`, more: []guard.Source{feature("setup_map.go", `func setup() any { return steps.List[dashboard.State]{ID: "setup"} }`)}},
		{name: "a view of the library's that takes no ID", body: `c.RowRef("stdaddons.logs")`},

		{name: "an ID in a constant", body: `c.RowRef("token"); c.RowRef("nope")`, want: 1, more: []guard.Source{feature("token_opt.go", `const tokenID = "token"
var tokenOpt = dashboard.Option{ID: tokenID}`)}},
		{name: "an ID in a constant of another file", body: `c.RowRef("token"); c.RowRef("nope")`, want: 1, more: []guard.Source{
			feature("token_map.go", `func token() dashboard.Page { return dashboard.Page{ID: tokenID} }`), feature("ids_map.go", `const tokenID = "token"`)}},
		{name: "an ID in a constant of the dashboard package", body: `c.RowRef("token"); c.RowRef("nope")`, want: 1, more: []guard.Source{
			feature("token_map.go", `func token() dashboard.Page { return dashboard.Page{ID: dashboard.PageToken} }`), dash(`const PageToken = "token"`)}},
		{name: "an ID in a constant that is a sum", body: `c.RowRef("token")`, more: []guard.Source{
			feature("token_map.go", `func token() dashboard.Page { return dashboard.Page{ID: tokenID} }`), feature("ids_map.go", `const tokenID = "to" + "ken"`)}},
		{name: "a constant that two applications have", body: `c.RowRef("token")`, more: []guard.Source{
			feature("token_map.go", `func token() dashboard.Page { return dashboard.Page{ID: tokenID} }`), feature("ids_map.go", `const tokenID = "token"`),
			src(t, "other/dashboard/addons/ids_map.go", "package addons\nconst tokenID = \"other\"")}},
		{name: "a constant names the row", body: `const there, not = "restart", "restrat"; c.RowRef(there); c.RowRef(not)`, want: 1},
		{name: "a variable names the row", body: `id := "restrat"; c.RowRef(id); c.RowRef(id + "x")`},
		{name: "an ID given later", body: `o := restartOpt; o.ID = "other"; c.RowRef("other"); c.RowRef("nope")`, want: 1},
		{name: "an ID made at run time may be any", body: `c.RowRef("jump.charts")`, more: []guard.Source{feature("jump_opt.go", `type jump struct{ page string }
func (j jump) Addons() []dashboard.Addon { return []dashboard.Addon{dashboard.Option{ID: "jump." + j.page}} }`)}},
		{name: "an ID made at run time and given later", body: `c.RowRef("x")`, more: []guard.Source{feature("jump_opt.go", `func jumpTo(o dashboard.Option, id string) dashboard.Option { o.ID = id; return o }`)}},

		{name: "the dashboard package names a row", want: 1, more: []guard.Source{dash(`func (State) Hint(c *Ctx) string { return c.RowRef("restart") + c.RowRef("restrat") }`)}},
		{name: "the dashboard package makes a row", body: `c.RowRef("made")`, more: []guard.Source{dash(`func Made() dashygotui.Option[State] { return dashygotui.Option[State]{ID: "made"} }`)}},
		{name: "the dashboard package makes a row at run time", body: `c.RowRef("made")`, more: []guard.Source{dash(`func Made(id string) dashygotui.Option[State] { return dashygotui.Option[State]{ID: id} }`)}},
		{name: "data with an ID is not a row", body: `c.RowRef("restrat")`, want: 1, more: []guard.Source{dash(`type Build struct{ ID string }
func build(id string) Build { return Build{ID: id} }`)}},

		{name: "a text names rows", body: `c.Flash("see {row:restart} or {row:network}")`},
		{name: "a text with a typing mistake", body: `c.Flash("see {row:restart} or {row:restrat}, {row:nope}")`, want: 2},
		{name: "a text that is put together", body: `id := "x"; c.Flash("see {row:" + id + "}")`},
		{name: "a status names a row", want: 1, more: []guard.Source{feature("old_opt.go", `var oldOpt = dashboard.Option{Status: func(dashboard.State) dashygotui.Status { return dashygotui.Status{Text: "old, {row:restrat}"} }}`)}},
		{name: "a package that knows nothing of the library", want: 1, more: []guard.Source{
			mapSrc(t, "internal/server/server.go", "package server\nimport \"errors\"\nvar ErrOld = errors.New(\"old; see {row:restart} or {row:restrat}\")")}},

		{name: "another RunRow", body: `c.State().DB.RunRow("select 1")`},
		{name: "a RunRow of something that is no Context", more: []guard.Source{dash(`type DB interface{ RunRow(string) error }
func query(db DB) { db.RunRow("select 1") }`)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []guard.Finding
			for _, f := range guard.CheckApp(refApp(t, tt.body, tt.more...)).Findings {
				if f.Rule == "A15" {
					got = append(got, f)
				}
			}
			if len(got) != tt.want {
				t.Fatalf("%d findings, want %d: %v", len(got), tt.want, got)
			}
		})
	}
}

// The message says what is wrong, where, and what to do about it.
func TestA15SaysWhatToDo(t *testing.T) {
	t.Parallel()
	rep := guard.CheckApp(refApp(t, `c.RunRow("restrat")`))
	var got string
	for _, f := range rep.Findings {
		if f.Rule == "A15" {
			got = f.String()
		}
	}
	want := mapAddons + `asks_opt.go:3: A15: RunRow names the row "restrat", but nothing has that ID ` +
		`(instead: write ID: "restrat" in that row's option, setting, view or page, or correct the name)`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestA15CanBeExcused(t *testing.T) {
	t.Parallel()
	rep := guard.CheckApp(refApp(t, "\n//dashygotui:allow A15 a plug-in brings the row\nc.RunRow(\"plugin\")\n"))
	for _, f := range rep.Findings {
		if strings.HasPrefix(f.Rule, "A15") {
			t.Errorf("not excused: %v", f)
		}
	}
	if len(rep.Exceptions) != 1 {
		t.Errorf("exceptions = %v", rep.Exceptions)
	}
}

func TestA15SaysWhichTextIsMeant(t *testing.T) {
	t.Parallel()
	var got string
	for _, f := range guard.CheckApp(refApp(t, `c.Flash("see {row:restrat}")`)).Findings {
		if f.Rule == "A15" {
			got = f.String()
		}
	}
	if want := `asks_opt.go:3: A15: a text names the row "restrat", but nothing has that ID`; !strings.Contains(got, want) {
		t.Errorf("got %q, want %q in it", got, want)
	}
}
