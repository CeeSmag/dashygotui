package guard_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CeeSmag/dashygotui/internal/guard"
)

const (
	mapModule = "example.com/app"
	mapDash   = "app/dashboard/"
	mapAddons = "app/dashboard/addons/"
)

// mapSrc is a Source of the application example.com/app, whose files are under
// app/.
func mapSrc(t *testing.T, rel, text string) guard.Source {
	t.Helper()
	s := src(t, rel, text)
	s.Module = mapModule
	s.Pkg = mapModule + "/" + strings.TrimPrefix(filepath.ToSlash(filepath.Dir(rel)), "app/")
	return s
}

// mapApp is a clean map-laid-out application: the dashboard package, the map
// and one feature, plus the files given.
func mapApp(t *testing.T, extra ...guard.Source) []guard.Source {
	t.Helper()
	files := []guard.Source{
		mapSrc(t, mapDash+"dashboard.go", `package dashboard
type State struct{ N int }
type (
	Ctx    = int
	Option = int
)
func Helper() int { return 1 }
var Shared = 1
const PageMain = "main"`),
		mapSrc(t, mapAddons+guard.MapFile, `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Items: []any{backupOpt}} }`),
		mapSrc(t, mapAddons+"backup_opt.go", `package addons
import "example.com/app/dashboard"
var backupOpt = dashboard.Option{Label: "Backup", Do: func(c *dashboard.Ctx) { _ = c.State().N }}`),
	}
	return append(files, extra...)
}

func TestMapLayoutRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		rel   string
		code  string
		want  string // space-separated rule IDs; "" for none
		inMsg string // a part of the first finding's message
	}{
		{name: "clean"},
		{name: "a feature that is not placed", rel: mapAddons + "restart_opt.go", code: `package addons
import "example.com/app/dashboard"
var restartOpt = dashboard.Option{Label: "Restart"}`, want: "A13", inMsg: "restartOpt is not placed in the map"},
		{name: "a helper file", rel: mapAddons + "helpers.go", code: `package addons`, want: "A1", inMsg: "<name>_<kind>.go"},
		{name: "a v0.4 name", rel: mapAddons + "opt_backup2.go", code: `package addons`, want: "A1"},
		{name: "a leftover generated list", rel: mapAddons + guard.GenFile, code: `package addons`, want: "A1", inMsg: "belongs to the v0.4 layout"},
		{name: "doc.go", rel: mapAddons + guard.DocFile, code: `package addons`, want: "A1"},
		{name: "a function of the dashboard package", rel: mapAddons + "x_widget.go", code: `package addons
import "example.com/app/dashboard"
func xRows() int { return dashboard.Helper() }`, want: "A2", inMsg: "uses dashboard.Helper"},
		{name: "a variable and a constant of the dashboard package", rel: mapAddons + "x_widget.go", code: `package addons
import d "example.com/app/dashboard"
func xRows() (int, string) { return d.Shared, d.PageMain }`, want: "A2 A2"},
		{name: "another application package", rel: mapAddons + "x_widget.go", code: `package addons
import "example.com/app/internal/backend"
func xRows() int { return backend.N }`, want: "A2", inMsg: "imports example.com/app/internal/backend"},
		{name: "a library or other module is fine", rel: mapAddons + "x_widget.go", code: `package addons
import (
	"strings"
	"github.com/CeeSmag/dashygotui/text"
)
func xRows() string { return text.Pad(strings.ToUpper("x"), 3) }`},
		{name: "a sibling feature", rel: mapAddons + "x_widget.go", code: `package addons
var xWidget = backupOpt`, want: "A13 A2 A3"},
		{name: "init in a feature", rel: mapAddons + "x_hook.go", code: `package addons
func init() {}`, want: "A12"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var extra []guard.Source
			if tt.rel != "" {
				extra = append(extra, mapSrc(t, tt.rel, tt.code))
			}
			rep := guard.CheckApp(mapApp(t, extra...))
			if got := strings.Join(rules(rep.Findings), " "); got != tt.want {
				t.Fatalf("rules = %q, want %q: %v", got, tt.want, rep.Findings)
			}
			if tt.inMsg != "" && !strings.Contains(rep.Findings[0].Msg, tt.inMsg) {
				t.Errorf("message = %q, want it to contain %q", rep.Findings[0].Msg, tt.inMsg)
			}
		})
	}
}

// A feature that uses a short name the frame lacks is not told to put it on State.
func TestMissingShortNameSaysWhatToAdd(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"View":     "add the short name there: type View = dashygotui.View[State]",
		"Hotkey":   "add the short name there: type Hotkey = dashygotui.Hotkey[State]",
		"Job":      "add the short name there: type Job = stdaddons.Job[State]",
		"Steps":    "add the short name there: type Steps = steps.List[State]",
		"Table":    "add the short name there: type Table[R any] = dashygotui.Table[State, R]",
		"Settings": "make it a field or method of State",
	} {
		rep := guard.CheckApp(mapApp(t, mapSrc(t, mapAddons+"x_view.go", `package addons
import "example.com/app/dashboard"
func xView() any { return dashboard.`+name+`{} }`)))
		if len(rep.Findings) != 1 || rep.Findings[0].Rule != "A2" || !strings.Contains(rep.Findings[0].Hint, want) {
			t.Errorf("dashboard.%s: %v, want A2 with the advice %q", name, rep.Findings, want)
		}
	}
	files := mapApp(t)
	files[0] = mapSrc(t, mapDash+"dashboard.go", "package dashboard\ntype State struct{}\ntype Option = int")
	if rep := guard.CheckApp(files); len(rep.Findings) != 1 || !strings.Contains(rep.Findings[0].Hint, "type Ctx = dashygotui.Context[State]") {
		t.Errorf("dashboard.Ctx: %v", rep.Findings)
	}
}

// The advice is what the starter has, name for name.
func TestShortNamesAreThoseOfTheStarter(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("../../examples/starter/dashboard/dashboard.go")
	if err != nil {
		t.Fatal(err)
	}
	names := regexp.MustCompile(`(?m)^\t(\w+)\s+= (\w+\.\w+)\[State\]$`).FindAllStringSubmatch(string(src), -1)
	if len(names) < 14 {
		t.Fatalf("found only %d short names in the starter", len(names))
	}
	for _, n := range names {
		rep := guard.CheckApp(mapApp(t, mapSrc(t, mapAddons+"x_view.go", `package addons
import "example.com/app/dashboard"
func xView() any { return dashboard.`+n[1]+`{} }`)))
		if n[1] == "Ctx" || n[1] == "Option" { // the application of the test has them
			continue
		}
		if want := "type " + n[1] + " = " + n[2] + "[State]"; len(rep.Findings) != 1 || !strings.Contains(rep.Findings[0].Hint, want) {
			t.Errorf("dashboard.%s: %v, want the advice %q", n[1], rep.Findings, want)
		}
	}
}

// A list of steps uses other features, so as a variable it breaks half of the rules at
// once. What to do about it is one thing.
func TestListOfStepsAsAVariableIsOneFinding(t *testing.T) {
	t.Parallel()
	const items = "{ID: \"setup\", Items: []any{\n\tnameSetting,\n\ttoolsJob,\n}}\n"
	features := []guard.Source{
		mapSrc(t, mapAddons+"name_opt.go", "package addons\nvar nameSetting = text{}\ntype text struct{}"),
		mapSrc(t, mapAddons+"tools_opt.go", "package addons\nvar toolsJob = job{}\ntype job struct{}"),
	}
	placed := mapSrc(t, mapAddons+guard.MapFile, `package addons
func Map() any { return []any{backupOpt, setupSteps, setupSteps.Badge} }`)
	short := "package addons\nimport \"example.com/app/dashboard\"\nvar setupSteps = dashboard.Steps" + items
	long := "package addons\nimport (\n\"example.com/app/dashboard\"\nlead \"github.com/CeeSmag/dashygotui/steps\"\n)\nvar setupSteps = lead.List[dashboard.State]" + items
	for name, tt := range map[string]struct{ file, code, want, write string }{
		"in a feature file":     {"setup_opt.go", short, "A3", "func setupSteps() dashboard.Steps"},
		"by its long name":      {"setup_opt.go", long, "A3", "func setupSteps() lead.List[dashboard.State]"},
		"in a file of the map":  {"setup_map.go", short, "A3", "func setupSteps() dashboard.Steps"},
		"in a file named so":    {"setup_steps.go", short, "A1 A3", "func setupSteps() dashboard.Steps"},
		"beside a real mistake": {"setup_opt.go", short + "func setupX() any { return nameSetting }\n", "A3 A2", "func setupSteps() dashboard.Steps"},
	} {
		files := mapApp(t, append(features, mapSrc(t, mapAddons+tt.file, tt.code))...)
		files[0] = mapSrc(t, mapDash+"dashboard.go", "package dashboard\ntype State struct{ N int }\ntype ( Ctx = int; Option = int; Steps = int )")
		files[1] = placed
		rep := guard.CheckApp(files)
		if got := strings.Join(rules(rep.Findings), " "); got != tt.want {
			t.Errorf("%s: rules = %q, want %q: %v", name, got, tt.want, rep.Findings)
			continue
		}
		for _, f := range rep.Findings {
			if f.Rule == "A3" && !strings.Contains(f.Hint, "a function in the map, "+tt.write) {
				t.Errorf("%s: %v, want the advice to write %q", name, f, tt.write)
			}
		}
	}
}

// A file named after what is in it, but not a kind, gets the name it should have, and
// nothing about its value, which is right.
func TestWrongKindInAFileNameSaysTheRightOne(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"disk_job.go":     "a job is a row: rename the file to disk_opt.go",
		"disk_setting.go": "a setting is a row: rename the file to disk_opt.go",
		"disk_option.go":  "an option is a row: rename the file to disk_opt.go",
		"disk_steps.go":   "a list of steps is a piece of the map: rename the file to disk_map.go",
		"disk.go":         "rename the file, for example disk_opt.go",
		"disk_check.go":   "rename the file, for example disk_check_opt.go",
	} {
		rep := guard.CheckApp(mapApp(t, mapSrc(t, mapAddons+file, `package addons
import "example.com/app/dashboard"
var diskJob = dashboard.Option{Label: "Disk"}`)))
		if len(rep.Findings) != 1 || rep.Findings[0].Rule != "A1" || !strings.Contains(rep.Findings[0].Hint, want) {
			t.Errorf("%s: %v, want only A1 with the advice %q", file, rep.Findings, want)
		}
	}
	rep := guard.CheckApp(mapApp(t, mapSrc(t, mapAddons+"helpers.go", "package addons\nvar counter int")))
	if got := strings.Join(rules(rep.Findings), " "); got != "A1 A3" {
		t.Errorf("a variable that is no addon: rules = %q, want A1 and A3: %v", got, rep.Findings)
	}
}

func TestMapFileHoldsNoVariables(t *testing.T) {
	t.Parallel()
	files := mapApp(t)
	files[1] = mapSrc(t, mapAddons+guard.MapFile, `package addons
import "example.com/app/dashboard"
var extra = dashboard.Option{}
func Map() dashboard.Map { return dashboard.Map{Items: []any{backupOpt, extra}} }`)
	rep := guard.CheckApp(files)
	if got := strings.Join(rules(rep.Findings), " "); got != "A3" || !strings.Contains(rep.Findings[0].Msg, "in the map") {
		t.Fatalf("findings = %v, want one A3 about a variable in the map", rep.Findings)
	}
}

func TestOneFileRuleLetsTheMapChange(t *testing.T) {
	t.Parallel()
	got := guard.ChangeFindings([]guard.ChangedFile{
		{Path: "dashboard/addons/restart_opt.go", Status: 'A'},
		{Path: "dashboard/addons/" + guard.MapFile, Status: 'M'},
		{Path: "dashboard/dashboard.go", Status: 'M'},
	})
	if len(got) != 1 || got[0].File != "dashboard/dashboard.go" {
		t.Fatalf("findings = %v, want C1 for dashboard.go only", got)
	}
}

func TestLoadKnowsEachFilesPackage(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/app\n")
	write("internal/dashboard/addons/x_opt.go", "package addons\n")
	srcs, err := guard.Load(filepath.Join(root, "internal"))
	if err != nil {
		t.Fatal(err)
	}
	if len(srcs) != 1 || srcs[0].Pkg != "example.com/app/internal/dashboard/addons" || srcs[0].Module != "example.com/app" {
		t.Fatalf("sources = %+v", srcs)
	}
}

func TestAFeaturePlacedTwiceIsA13(t *testing.T) {
	t.Parallel()
	files := mapApp(t)
	files[1] = mapSrc(t, mapAddons+guard.MapFile, `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Items: []any{backupOpt, backupOpt}} }`)
	rep := guard.CheckApp(files)
	if got := strings.Join(rules(rep.Findings), " "); got != "A13" || !strings.Contains(rep.Findings[0].Msg, "more than once") {
		t.Fatalf("findings = %v, want one A13 about placing it twice", rep.Findings)
	}
}

// A map can be split: addons.go lists the pages, and a <name>_map.go file maps
// one page or window. Map files place features and use anything of the
// dashboard package; they hold no variables.
func TestMapPartFiles(t *testing.T) {
	t.Parallel()
	root := mapSrc(t, mapAddons+guard.MapFile, `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Pages: []any{setupPage()}} }`)
	part := func(code string) guard.Source { return mapSrc(t, mapAddons+"setup_map.go", code) }
	tests := []struct {
		name, code, want string
	}{
		{"places a feature and uses the dashboard package", `package addons
import "example.com/app/dashboard"
func setupPage() any { _ = dashboard.Helper(); return []any{backupOpt} }`, ""},
		{"a variable in a map file", `package addons
import "example.com/app/dashboard"
var extra = dashboard.Option{}
func setupPage() any { return []any{backupOpt, extra} }`, "A3"},
		{"placed in two map files", `package addons
func setupPage() any { return []any{backupOpt} }`, "A13"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := mapApp(t)
			files[1] = root
			if tt.want == "A13" { // the root places it as well
				files[1] = mapSrc(t, mapAddons+guard.MapFile, `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Pages: []any{setupPage(), backupOpt}} }`)
			}
			files = append(files, part(tt.code))
			rep := guard.CheckApp(files)
			if got := strings.Join(rules(rep.Findings), " "); got != tt.want {
				t.Fatalf("rules = %q, want %q: %v", got, tt.want, rep.Findings)
			}
		})
	}
	if got := guard.ChangeFindings([]guard.ChangedFile{
		{Path: "dashboard/addons/restart_opt.go", Status: 'A'},
		{Path: "dashboard/addons/setup_map.go", Status: 'M'},
	}); len(got) != 0 {
		t.Errorf("C1 for a page's map file: %v", got)
	}
	if got := guard.AddonNameViolations("x/addons/setup_map.go"); len(got) != 0 {
		t.Errorf("AddonNameViolations = %v", got)
	}
}

// A subpage is a window opened from a row: diag_subpage.go is its option, and
// everything inside it is named after it and placed inside it (A14).
func TestSubpages(t *testing.T) {
	t.Parallel()
	sub := mapSrc(t, mapAddons+"diag_subpage.go", `package addons
import "example.com/app/dashboard"
var diagSubpage = dashboard.Option{Label: "Diagnostics"}`)
	logs := mapSrc(t, mapAddons+"diag_logs_subopt.go", `package addons
import "example.com/app/dashboard"
var diagLogsSubopt = dashboard.Option{Label: "Logs"}`)
	nested := mapSrc(t, mapAddons+"diag_deep_subpage.go", `package addons
import "example.com/app/dashboard"
var diagDeepSubpage = dashboard.Option{Label: "Deep"}`)
	deep := mapSrc(t, mapAddons+"diag_deep_x_subopt.go", `package addons
import "example.com/app/dashboard"
var diagDeepXSubopt = dashboard.Option{Label: "X"}`)
	tests := []struct {
		name  string
		root  string
		extra []guard.Source
		want  string
		inMsg string
	}{
		{name: "placed inside its window", root: `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Pages: []dashboard.Page{{Title: "Main", Panels: []dashboard.Panel{{Items: []any{
	backupOpt,
	dashboard.Hotkey{Key: "d", Item: dashboard.Page{Row: diagSubpage, Panels: []dashboard.Panel{{Items: []any{diagLogsSubopt}}}}},
}}}}}} }`, extra: []guard.Source{sub, logs}},
		{name: "a window inside a window", root: `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Pages: []dashboard.Page{{Title: "Main", Panels: []dashboard.Panel{{Items: []any{
	backupOpt,
	dashboard.Page{Row: diagSubpage, Panels: []dashboard.Panel{{Items: []any{diagLogsSubopt,
		dashboard.Page{Row: diagDeepSubpage, Panels: []dashboard.Panel{{Items: []any{diagDeepXSubopt}}}}}}}},
}}}}}} }`, extra: []guard.Source{sub, logs, nested, deep}},
		{name: "an element placed outside its window", root: `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Pages: []dashboard.Page{{Title: "Main", Panels: []dashboard.Panel{{Items: []any{
	backupOpt, diagLogsSubopt,
	dashboard.Page{Row: diagSubpage},
}}}}}} }`, extra: []guard.Source{sub, logs}, want: "A14", inMsg: "is an element of the diag subpage, placed outside it"},
		{name: "a plain feature placed inside a window", root: `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Pages: []dashboard.Page{{Title: "Main", Panels: []dashboard.Panel{{Items: []any{
	dashboard.Page{Row: diagSubpage, Panels: []dashboard.Panel{{Items: []any{diagLogsSubopt, backupOpt}}}},
}}}}}} }`, extra: []guard.Source{sub, logs}, want: "A14", inMsg: "is placed inside the diag subpage, but it is not one of its elements"},
		{name: "a window that does not open from a subpage", root: `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Pages: []dashboard.Page{{Title: "Main", Panels: []dashboard.Panel{{Items: []any{
	dashboard.Page{Row: backupOpt},
}}}}}} }`, want: "A14", inMsg: "a window opens from a subpage"},
		{name: "an element with no subpage", root: `package addons
import "example.com/app/dashboard"
func Map() dashboard.Map { return dashboard.Map{Items: []any{backupOpt, diagLogsSubopt}} }`,
			extra: []guard.Source{logs}, want: "A14", inMsg: "no <subpage>_subpage.go starts its name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := mapApp(t, tt.extra...)
			files[1] = mapSrc(t, mapAddons+guard.MapFile, tt.root)
			rep := guard.CheckApp(files)
			if got := strings.Join(rules(rep.Findings), " "); got != tt.want {
				t.Fatalf("rules = %q, want %q: %v", got, tt.want, rep.Findings)
			}
			if tt.inMsg != "" && !strings.Contains(rep.Findings[0].Msg, tt.inMsg) {
				t.Errorf("message = %q, want it to contain %q", rep.Findings[0].Msg, tt.inMsg)
			}
		})
	}
}
