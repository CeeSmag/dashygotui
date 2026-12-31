package main

import (
	"bytes"
	"context"
	"encoding/json"
	"go/format"
	"os"
	osexec "os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"

	"github.com/CeeSmag/dashygotui"
)

// runCLI runs the command in the current directory and returns its output.
func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// write creates path (and its directories) under dir.
func write(t *testing.T, dir, path, body string) {
	t.Helper()
	full := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNoArgumentsAndUnknownCommand(t *testing.T) {
	if code, _, errOut := runCLI(t); code != exitUsage || !strings.Contains(errOut, "usage:") {
		t.Errorf("no args: code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := runCLI(t, "frobnicate"); code != exitUsage || !strings.Contains(errOut, `unknown command "frobnicate"`) {
		t.Errorf("unknown: code %d, stderr %q", code, errOut)
	}
	if code, out, _ := runCLI(t, "help"); code != exitOK || !strings.Contains(out, "commands:") {
		t.Errorf("help: code %d, stdout %q", code, out)
	}
}

func TestRulesPrintsTheCharterByDefault(t *testing.T) {
	code, out, errOut := runCLI(t, "rules")
	if code != exitOK || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"design charter", "The generic gate", "Rules for applications built on dashygotui", "| A5 |", "Cookbook"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
}

func TestRulesTopicsAndList(t *testing.T) {
	if code, out, _ := runCLI(t, "rules", "cookbook"); code != exitOK || !strings.Contains(out, "I want to...") || strings.Contains(out, "design charter") {
		t.Errorf("cookbook: code %d", code)
	}
	if code, _, errOut := runCLI(t, "rules", "nope"); code != exitUsage || !strings.Contains(errOut, `unknown topic "nope"`) {
		t.Errorf("unknown topic: code %d, stderr %q", code, errOut)
	}
	code, out, _ := runCLI(t, "rules", "-list")
	if code != exitOK || !strings.Contains(out, "app-rules") || !strings.Contains(out, "A9") || !strings.Contains(out, "G1") {
		t.Errorf("list: code %d, out %q", code, out)
	}
}

func TestEveryTopicHasADocument(t *testing.T) {
	for topic := range topics() {
		if code, out, errOut := runCLI(t, "rules", topic); code != exitOK || len(out) < 200 {
			t.Errorf("topic %s: code %d, %d bytes, stderr %q", topic, code, len(out), errOut)
		}
	}
}

// mapFile is an addons package's map, enough for the check: it places nothing.
const mapFile = "package addons\n\nfunc Map() {}\n"

// generate writes the map of dir's addons package.
func generate(t *testing.T, dir string) {
	t.Helper()
	write(t, dir, "addons.go", mapFile)
}

// withGenerated returns files plus the map of their ui/addons package.
func withGenerated(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{"ui/addons/addons.go": mapFile}
	for p, body := range files {
		out[p] = body
	}
	return out
}

func TestCheck(t *testing.T) {
	good := "package addons\nimport \"fmt\"\nfunc f() { _ = fmt.Sprint(1) }\n"
	t.Run("clean", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ui/addons/a_opt.go", good)
		generate(t, filepath.Join(dir, "ui", "addons"))
		code, out, _ := runCLI(t, "check", dir)
		if code != exitOK || !strings.Contains(out, "ok: 1 feature file(s)") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("a broken rule fails", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ui/addons/a_opt.go", "package addons\nimport \"time\"\nfunc f() {\n\ttime.Sleep(1)\n}\n")
		write(t, dir, "ui/addons/helpers.go", "package addons\n")
		generate(t, filepath.Join(dir, "ui", "addons"))
		code, out, _ := runCLI(t, "check", dir)
		if code != exitFindings {
			t.Fatalf("code %d, out %q", code, out)
		}
		for _, want := range []string{"ui/addons/a_opt.go:4: A4: time.Sleep", "ui/addons/helpers.go:1: A1", "2 finding(s)"} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
		}
	})
	t.Run("an allow comment excuses and is listed", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ui/addons/a_opt.go", "package addons\nimport \"time\"\nfunc f() {\n\ttime.Sleep(1) //dashygotui:allow A4 hardware settle time\n}\n")
		generate(t, filepath.Join(dir, "ui", "addons"))
		code, out, _ := runCLI(t, "check", dir)
		if code != exitOK || !strings.Contains(out, "excused by //dashygotui:allow") || !strings.Contains(out, "hardware settle time") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("gap markers are listed, a bare one fails", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ui/addons/a_opt.go", good)
		generate(t, filepath.Join(dir, "ui", "addons"))
		write(t, dir, "ui/actions.go", "package ui\n// dashygotui:gap GAPS.md#restart needs OnSaved\nfunc f() {}\n")
		code, out, _ := runCLI(t, "check", dir)
		if code != exitOK || !strings.Contains(out, "marked //dashygotui:gap") || !strings.Contains(out, "GAPS.md#restart") {
			t.Errorf("code %d, out %q", code, out)
		}
		write(t, dir, "ui/bare.go", "package ui\n//dashygotui:gap\nfunc g() {}\n")
		if code, out, _ := runCLI(t, "check", dir); code != exitFindings || !strings.Contains(out, "G1") {
			t.Errorf("a bare marker: code %d, out %q", code, out)
		}
	})
	t.Run("quiet hides the lists", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ui/addons/a_opt.go", good)
		write(t, dir, "ui/actions.go", "package ui\n// dashygotui:gap GAPS.md#x y\nfunc f() {}\n")
		if _, out, _ := runCLI(t, "check", "-q", dir); strings.Contains(out, "marked") {
			t.Errorf("out %q", out)
		}
	})
	t.Run("no addons directory is said, not an error", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "main.go", "package main\n")
		code, _, errOut := runCLI(t, "check", dir)
		if code != exitOK || !strings.Contains(errOut, "no addons directory") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
	})
	t.Run("a file that does not parse is a usage error", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ui/addons/a_opt.go", "package addons\nfunc (")
		if code, _, errOut := runCLI(t, "check", dir); code != exitUsage || !strings.Contains(errOut, "parsing") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
	})
}

// app builds a module with an addons package (its map) and returns its
// directory.
func app(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n\ngo 1.27\n\nrequire github.com/CeeSmag/dashygotui v0.3.0\n")
	write(t, dir, "internal/ui/addons/addons.go", "package addons\n\nfunc Map() {}\n")
	return dir
}

func TestNewWritesAnAddonFromATemplate(t *testing.T) {
	dir := app(t)
	t.Chdir(dir)
	code, out, errOut := runCLI(t, "new", "opt", "storage_limit")
	if code != exitOK {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "storage_limit_opt.go") || !strings.Contains(out, "addons.go, in the Items of a panel: storageLimitOpt") {
		t.Errorf("out %q: want the file and where to place it in the map", out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "internal/ui/addons/storage_limit_opt.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"package addons", `"example.com/app/internal/ui"`, "var storageLimitOpt", `"Storage Limit"`} {
		if !strings.Contains(got, want) {
			t.Errorf("the new file lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "yourapp") || strings.Contains(got, "my_feature") || strings.Contains(got, "myFeature") {
		t.Errorf("template placeholders were left behind:\n%s", got)
	}

	if code, _, errOut := runCLI(t, "new", "opt", "storage_limit"); code != exitUsage || !strings.Contains(errOut, "already exists") {
		t.Errorf("overwrite: code %d, stderr %q", code, errOut)
	}
}

func TestNewWritesEveryKind(t *testing.T) {
	dir := app(t)
	t.Chdir(dir)
	for _, kind := range kinds() { // subpage comes before its elements
		name, file := "thing", kind
		switch {
		case strings.HasPrefix(kind, "sub") && kind != "subpage":
			name = "thing_part" // an element of the thing subpage
		case kind == "setting", kind == "job": // they are rows
			name, file = "a_"+kind, "opt"
		case kind == "table": // it is a view
			name, file = "a_table", "view"
		case kind == "steps": // a piece of the map
			name, file = "thing_steps", "map"
		}
		if code, _, errOut := runCLI(t, "new", kind, name); code != exitOK {
			t.Errorf("%s: code %d, stderr %q", kind, code, errOut)
		}
		if _, err := os.Stat(filepath.Join(dir, "internal/ui/addons", name+"_"+file+".go")); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "internal/ui/addons", "thing_part_subopt.go")); err != nil || !strings.Contains(string(b), "var thingPartSubopt =") {
		t.Errorf("an element of a subpage is named after its kind: %v\n%s", err, b)
	}
}

// A new file is ready as it is, in a module of any name: formatted, with nothing left of
// the template, and it speaks of no other value than the one it declares, which is the one
// the command says to place.
func TestNewFilesNeedNoCleaning(t *testing.T) {
	for _, module := range []string{"statusboard", "example.com/app", "zeta.dev/app"} { // sorts before, in and after the library
		dir := t.TempDir()
		t.Chdir(dir)
		write(t, dir, "go.mod", "module "+module+"\n")
		write(t, dir, "ui/ui.go", "package screen\n")
		write(t, dir, "ui/addons/a_test.go", "package addons_test\n")
		write(t, dir, "ui/addons/addons.go", "package addons\n")
		runCLI(t, "new", "subpage", "disk")
		for _, kind := range kinds() {
			name := "disk_use" + kind // a name of its own: the file of a setting is an option's
			_, out, errOut := runCLI(t, "new", kind, name)
			m := regexp.MustCompile(`^wrote (\S+)\nPlace it in \S+, (.*)\n`).FindStringSubmatch(out)
			if m == nil {
				t.Fatalf("%s: stdout %q, stderr %q", kind, out, errOut)
			}
			src := read(t, m[1])
			if b, err := format.Source([]byte(src)); err != nil || string(b) != src {
				t.Errorf("%s in %s is not as gofmt writes it (%v):\n%s", kind, module, err, src)
			}
			if left := regexp.MustCompile(`(?i)template|to use it|copy|yourapp|my.?feature`).FindString(src); left != "" {
				t.Errorf("%s still says %q:\n%s", kind, left, src)
			}
			if !strings.HasPrefix(src, "package addons\n") || !strings.Contains(src, `dashboard "`+module+`/ui"`) {
				t.Errorf("%s is not of the package, or does not import the dashboard, which has another name:\n%s", kind, src)
			}
			id := lowerCamel(name)
			declared := map[string]bool{}
			for _, d := range regexp.MustCompile(`(?m)^(?:var|type|func) (\w+)`).FindAllStringSubmatch(src, -1) {
				declared[d[1]] = true
			}
			for _, used := range regexp.MustCompile(`\b`+id+`\w*`).FindAllString(src+m[2], -1) {
				if !declared[used] {
					t.Errorf("%s names %s and declares only %v:\n%s\n%s", kind, used, declared, src, m[2])
				}
			}
			if !strings.Contains(m[2], id) {
				t.Errorf("%s: %q does not name what to place", kind, m[2])
			}
		}
	}
}

// The files call the dashboard package dashboard, which needs saying only when its name
// or its directory is another one.
func TestDashboardImport(t *testing.T) {
	for _, tt := range []struct{ path, pkg, want string }{
		{"example.com/x/dashboard", "dashboard", `"example.com/x/dashboard"`},
		{"example.com/x/ui", "ui", `dashboard "example.com/x/ui"`},
		{"example.com/x/ui", "dashboard", `dashboard "example.com/x/ui"`},
		{"example.com/x/dashboard", "ui", `dashboard "example.com/x/dashboard"`},
		{"example.com/x/dashboard", "", `dashboard "example.com/x/dashboard"`}, // not known
	} {
		if got := dashboardImport(tt.path, tt.pkg); got != tt.want {
			t.Errorf("dashboardImport(%q, %q) = %s, want %s", tt.path, tt.pkg, got, tt.want)
		}
	}
}

func TestNewTakesFlagsAfterTheName(t *testing.T) {
	dir := app(t)
	t.Chdir(dir)
	for _, args := range [][]string{
		{"new", "-dir", "internal/ui/addons", "opt", "one"},
		{"new", "opt", "-dir", "internal/ui/addons", "two"},
		{"new", "opt", "three", "-dir", "internal/ui/addons", "-dashboard", "example.com/other/ui"},
	} {
		if code, _, errOut := runCLI(t, args...); code != exitOK {
			t.Errorf("%v: code %d, stderr %q", args, code, errOut)
		}
	}
	if got := read(t, "internal/ui/addons/three_opt.go"); !strings.Contains(got, `"example.com/other/ui"`) {
		t.Errorf("-dashboard after the name was ignored:\n%s", got)
	}
	if code, _, _ := runCLI(t, "new", "opt", "four", "-nope"); code != exitUsage {
		t.Errorf("an unknown flag after the name: code %d", code)
	}
}

func TestNewElementNeedsItsSubpage(t *testing.T) {
	dir := app(t)
	t.Chdir(dir)
	code, _, errOut := runCLI(t, "new", "subopt", "diag_logs")
	if code != exitUsage || !strings.Contains(errOut, "needs its subpage") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := runCLI(t, "new", "subpage", "diag"); code != exitOK {
		t.Fatalf("subpage: %d %s", code, errOut)
	}
	if code, out, errOut := runCLI(t, "new", "subopt", "diag_logs"); code != exitOK || !strings.Contains(out, "inside its subpage's window: diagLogsSubopt") {
		t.Errorf("code %d, out %q, stderr %q", code, out, errOut)
	}
}

// A setting, a job and a table are elements of a window when their name says so, and then
// their file has the name that rule A14 wants.
func TestNewNamesWhatIsInsideAWindow(t *testing.T) {
	t.Chdir(app(t))
	if _, out, _ := runCLI(t, "new", "subpage", "disk"); !strings.Contains(out, "new setting disk_<name>") {
		t.Errorf("new subpage does not say what is inside is called:\n%s", out)
	}
	for _, tt := range []struct{ kind, name, file, place string }{
		{"setting", "limit", "limit_opt.go", "in the Items of a panel: limitSetting"},
		{"setting", "disk_limit", "disk_limit_subopt.go", "in a panel inside its subpage's window: diskLimitSetting"},
		{"job", "disk_check", "disk_check_subopt.go", "in a panel inside its subpage's window: diskCheckJob"},
		{"table", "disk_files", "disk_files_subview.go", "in a panel inside its subpage's window: diskFilesTable"},
		{"steps", "disk_setup", "disk_setup_map.go", "diskSetupSteps()"},
	} {
		code, out, errOut := runCLI(t, "new", tt.kind, tt.name)
		if code != exitOK || !strings.Contains(out, "/"+tt.file+"\n") || !strings.Contains(out, tt.place+"\n") {
			t.Errorf("new %s %s: code %d, %s%s\nwant %s, %s", tt.kind, tt.name, code, out, errOut, tt.file, tt.place)
		}
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	dir := app(t)
	t.Chdir(dir)
	for name, args := range map[string][]string{
		"unknown kind": {"new", "gadget", "x"},
		"capital name": {"new", "opt", "Storage"},
		"dash in name": {"new", "opt", "my-thing"},
		"missing name": {"new", "opt"},
		"bad -dir":     {"new", "-dir", "nope", "opt", "x"},
	} {
		code, _, _ := runCLI(t, args...)
		if code != exitUsage {
			t.Errorf("%s: code %d, want usage error", name, code)
		}
	}
}

func TestNewNeedsExactlyOneAddonsDirectory(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/app\n")
	write(t, dir, "a/addons/addons.go", "package addons\n")
	write(t, dir, "b/addons/addons.go", "package addons\n")
	t.Chdir(dir)
	if code, _, errOut := runCLI(t, "new", "opt", "z"); code != exitUsage || !strings.Contains(errOut, "several addons directories") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := runCLI(t, "new", "-dir", "a/addons", "opt", "z"); code != exitOK {
		t.Errorf("with -dir: code %d, stderr %q", code, errOut)
	}
}

func TestInitWritesTheInstructionFiles(t *testing.T) {
	dir := app(t)
	t.Chdir(dir)
	code, out, _ := runCLI(t, "init")
	if code != exitOK || !strings.Contains(out, "wrote   AGENTS.md") || !strings.Contains(out, "dashygotui-check") {
		t.Fatalf("code %d, out %q", code, out)
	}
	agents, err := os.ReadFile("AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cmd/dashygotui@v0.3.0 rules", "cmd/dashygotui@v0.3.0 check -changed", "record a gap", "One feature, one file"} {
		if !strings.Contains(string(agents), want) {
			t.Errorf("AGENTS.md lacks %q:\n%s", want, agents)
		}
	}
	claude, _ := os.ReadFile("CLAUDE.md")
	if !strings.HasPrefix(string(claude), "# CLAUDE.md") || !strings.Contains(string(claude), "dashygotui@v0.3.0") {
		t.Errorf("CLAUDE.md:\n%s", claude)
	}
	if _, err := os.Stat("GAPS.md"); err != nil {
		t.Error(err)
	}

	if err := os.WriteFile("GAPS.md", []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := runCLI(t, "init"); !strings.Contains(out, "kept    GAPS.md") {
		t.Errorf("a second init must keep existing files: %q", out)
	}
	if b, _ := os.ReadFile("GAPS.md"); string(b) != "mine" {
		t.Error("init overwrote GAPS.md without -force")
	}
	runCLI(t, "init", "-force")
	if b, _ := os.ReadFile("GAPS.md"); string(b) == "mine" {
		t.Error("-force should overwrite")
	}
}

func TestInitWithoutAVersionPinsLatest(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	code, _, errOut := runCLI(t, "init")
	if code != exitOK || !strings.Contains(errOut, "latest") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if b, _ := os.ReadFile("AGENTS.md"); !strings.Contains(string(b), "dashygotui@latest") {
		t.Errorf("AGENTS.md:\n%s", b)
	}
	runCLI(t, "init", "-force", "-version", "v1.2.3")
	if b, _ := os.ReadFile("AGENTS.md"); !strings.Contains(string(b), "dashygotui@v1.2.3") {
		t.Errorf("-version ignored:\n%s", b)
	}
}

// gitRepo makes a repository with one commit of the given files, or skips the
// test when git is not installed.
func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := osexec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	for p, body := range files {
		write(t, dir, p, body)
	}
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base"},
	} {
		if out, err := osexec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestCheckChangedAppliesTheOneFileRule(t *testing.T) {
	base := withGenerated(t, map[string]string{
		"ui/dashboard.go":        "package ui\n",
		"ui/addons/first_opt.go": "package addons\n",
	})
	t.Run("a clean tree", func(t *testing.T) {
		dir := gitRepo(t, base)
		code, out, _ := runCLI(t, "check", "-changed", dir)
		if code != exitOK || !strings.Contains(out, "0 changed file(s)") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("only a new addon", func(t *testing.T) {
		dir := gitRepo(t, base)
		write(t, dir, "ui/addons/second_opt.go", "package addons\n")
		code, out, _ := runCLI(t, "check", "-changed", dir)
		if code != exitOK || strings.Contains(out, "C1") || !strings.Contains(out, "follow the one-file rule") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("a new feature and its line in the map", func(t *testing.T) {
		dir := gitRepo(t, base)
		write(t, dir, "ui/addons/second_opt.go", "package addons\n")
		write(t, dir, "ui/addons/addons.go", mapFile+"// placed\n")
		if code, out, _ := runCLI(t, "check", "-changed", "-strict", dir); code != exitOK || strings.Contains(out, "C1") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("a new addon that edits the dashboard file is advice", func(t *testing.T) {
		dir := gitRepo(t, base)
		write(t, dir, "ui/addons/second_opt.go", "package addons\n")
		write(t, dir, "ui/dashboard.go", "package ui\n// edited\n")
		code, out, _ := runCLI(t, "check", "-changed", dir)
		if code != exitOK || !strings.Contains(out, "ui/dashboard.go:1: C1: edited while adding ui/addons/second_opt.go") || !strings.Contains(out, "advice") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("-strict makes it fail", func(t *testing.T) {
		dir := gitRepo(t, base)
		write(t, dir, "ui/addons/second_opt.go", "package addons\n")
		write(t, dir, "ui/addons/first_opt.go", "package addons\n// edited\n")
		code, out, _ := runCLI(t, "check", "-changed", "-strict", dir)
		if code != exitFindings || !strings.Contains(out, "C1") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("editing without adding is not this rule", func(t *testing.T) {
		dir := gitRepo(t, base)
		write(t, dir, "ui/dashboard.go", "package ui\n// edited\n")
		if code, out, _ := runCLI(t, "check", "-changed", "-strict", dir); code != exitOK || strings.Contains(out, "C1") {
			t.Errorf("code %d, out %q", code, out)
		}
	})
	t.Run("a base revision to compare with", func(t *testing.T) {
		dir := gitRepo(t, base)
		if code, _, errOut := runCLI(t, "check", "-changed", "-base", "no-such-rev", dir); code != exitUsage || !strings.Contains(errOut, "git diff") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
	})
	t.Run("not a git checkout", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ui/addons/a_opt.go", "package addons\n")
		if code, _, errOut := runCLI(t, "check", "-changed", dir); code != exitUsage || !strings.Contains(errOut, "git") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
	})
}

func TestInitClaudeWritesTheSkillAndMergesTheHook(t *testing.T) {
	dir := app(t)
	t.Chdir(dir)
	write(t, dir, ".claude/settings.json", `{"model": "opus", "hooks": {"PostToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo mine"}]}], "Stop": []}}`)

	code, out, errOut := runCLI(t, "init", "-claude")
	if code != exitOK {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, ".claude/skills/dashygotui/SKILL.md") || !strings.Contains(out, "a hook that runs the check") {
		t.Errorf("out %q", out)
	}

	skill, err := os.ReadFile(".claude/skills/dashygotui/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"name: dashygotui", "description: Use when", "cmd/dashygotui@v0.3.0 rules", "check -changed", "dashygotui.Local", "stop."} {
		if !strings.Contains(string(skill), want) {
			t.Errorf("SKILL.md lacks %q:\n%s", want, skill)
		}
	}

	raw, _ := os.ReadFile(".claude/settings.json")
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("settings.json is not valid JSON: %v\n%s", err, raw)
	}
	if doc["model"] != "opus" {
		t.Error("the user's other settings must survive")
	}
	post := doc["hooks"].(map[string]any)["PostToolUse"].([]any)
	if len(post) != 2 || !strings.Contains(string(raw), "echo mine") {
		t.Errorf("the user's own hook must survive and ours be added: %s", raw)
	}
	if !strings.Contains(string(raw), "dashygotui@v0.3.0 check -q 1>&2 || exit 2") || !strings.Contains(string(raw), "Edit|Write|MultiEdit") {
		t.Errorf("hook not as expected:\n%s", raw)
	}
	if _, ok := doc["hooks"].(map[string]any)["Stop"]; !ok {
		t.Error("other hook events must survive")
	}

	// A second run changes nothing.
	before := string(raw)
	_, out, _ = runCLI(t, "init", "-claude")
	after, _ := os.ReadFile(".claude/settings.json")
	if string(after) != before || !strings.Contains(out, "the hook is already there") {
		t.Errorf("a second init must not add the hook twice:\n%s\nout %q", after, out)
	}
}

func TestInitClaudeCreatesSettingsAndNeverOverwritesBrokenOnes(t *testing.T) {
	t.Run("no settings yet", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if code, _, errOut := runCLI(t, "init", "-claude"); code != exitOK {
			t.Fatalf("code %d, stderr %q", code, errOut)
		}
		raw, err := os.ReadFile(".claude/settings.json")
		if err != nil || !json.Valid(raw) {
			t.Errorf("settings.json: %v, valid %v", err, json.Valid(raw))
		}
	})
	t.Run("a settings file that is not an object is left alone", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		write(t, dir, ".claude/settings.json", `["not", "an", "object"]`)
		code, _, errOut := runCLI(t, "init", "-claude")
		if code != exitUsage || !strings.Contains(errOut, "left alone") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
		if b, _ := os.ReadFile(".claude/settings.json"); string(b) != `["not", "an", "object"]` {
			t.Errorf("the file was overwritten: %s", b)
		}
	})
	t.Run("hooks of the wrong shape are left alone", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		write(t, dir, ".claude/settings.json", `{"hooks": {"PostToolUse": "nope"}}`)
		if code, _, errOut := runCLI(t, "init", "-claude"); code != exitUsage || !strings.Contains(errOut, "not a list") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
	})
}

// goMod is an application's go.mod that requires the library at version, with
// more directives after it.
func goMod(version, more string) string {
	return "module example.com/app\n\ngo 1.27\n\nrequire github.com/CeeSmag/dashygotui " + version + "\n\n" + more
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const (
	skillFile    = ".claude/skills/dashygotui/SKILL.md"
	settingsFile = ".claude/settings.json"
	toolLine     = "tool github.com/CeeSmag/dashygotui/cmd/dashygotui\n"
)

func TestInitUsesTheToolDirective(t *testing.T) {
	for name, tc := range map[string]struct {
		directive string
		tool      bool
	}{
		"single line":           {toolLine, true},
		"with a comment":        {"tool github.com/CeeSmag/dashygotui/cmd/dashygotui // the dashboard's rules\n", true},
		"quoted":                {"tool \"github.com/CeeSmag/dashygotui/cmd/dashygotui\"\n", true},
		"in a block":            {"tool (\n\tgolang.org/x/tools/cmd/stringer\n\tgithub.com/CeeSmag/dashygotui/cmd/dashygotui\n)\n", true},
		"none":                  {"", false},
		"another tool":          {"tool golang.org/x/tools/cmd/stringer\n", false},
		"a longer path":         {"tool github.com/CeeSmag/dashygotui/cmd/dashygotui/extra\n", false},
		"commented out":         {"// tool github.com/CeeSmag/dashygotui/cmd/dashygotui\n", false},
		"commented out, block":  {"tool (\n\tgolang.org/x/tools/cmd/stringer\n\t// github.com/CeeSmag/dashygotui/cmd/dashygotui\n)\n", false},
		"in another directive":  {"ignore (\n\tgithub.com/CeeSmag/dashygotui/cmd/dashygotui\n)\n", false},
		"after the block ended": {"tool (\n)\n\nignore (\n\tgithub.com/CeeSmag/dashygotui/cmd/dashygotui\n)\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			write(t, dir, "go.mod", goMod("v0.6.7", tc.directive))
			code, out, errOut := runCLI(t, "init", "-claude")
			if code != exitOK || errOut != "" {
				t.Fatalf("code %d, stderr %q", code, errOut)
			}
			want, unwanted := "go tool dashygotui", "go run "
			if !tc.tool {
				want, unwanted = "go run github.com/CeeSmag/dashygotui/cmd/dashygotui@v0.6.7", "go tool "
			}
			for _, f := range []string{"AGENTS.md", "CLAUDE.md", skillFile, settingsFile} {
				if got := read(t, f); !strings.Contains(got, want+" ") || strings.Contains(got, unwanted) {
					t.Errorf("%s: want the command %q and no %q:\n%s", f, want, unwanted, got)
				}
			}
			const how = "go get -tool github.com/CeeSmag/dashygotui/cmd/dashygotui@v0.6.7"
			if n := strings.Count(out, how); (n == 0) != tc.tool || n > 1 {
				t.Errorf("the output says how to add the directive %d time(s):\n%s", n, out)
			}
		})
	}
}

// Running init again must move every file to the command the application uses now,
// whichever it was before, and leave what the user wrote alone.
func TestInitAgainUpdatesOnlyTheCommand(t *testing.T) {
	const (
		run  = "go run github.com/CeeSmag/dashygotui/cmd/dashygotui@"
		tool = "go tool dashygotui"
	)
	// The user's own words, layout and key order around the command, which is written
	// CMD where it is run. Prose that only names a command stays, and so does a
	// permission the user granted.
	mine := map[string]string{
		"AGENTS.md": "# Mine\r\n\r\nWe pinned `" + run + "v0.4.0` once: never use it, nor `" + tool + "`.\r\n" +
			"Run CMD check.\r\n`CMD rules`, CMD new opt x\r\nWe use dashygotui@v0.6.1 and <b>tabs</b>\t.\r\n",
		skillFile: "---\nname: dashygotui\n---\nmy text\n    CMD rules\n    CMD checks\n",
		settingsFile: `{
    "zeta": 12345678901234567890, "alpha": "<&>",
    "permissions": {"allow": ["Bash(` + run + `v0.6.1 check:*)", "Bash(` + tool + ` check:*)"]},
    "hooks": {
        "PostToolUse": [
            {"matcher": "Bash", "hooks": [{"type": "command", "command": "echo '` + run + `v0.4.0 is old'"}]},
            {"matcher": "Edit", "hooks": [{"timeout": 60, "type": "command",
                "command": "sh -c '[ -d internal/dashboard ] || exit 0; CMD check -q internal/dashboard 1>&2 || exit 2'"}]}
        ],
        "Stop": [{"hooks": [{"type": "command", "command": "CMD check"}]}]
    }
}`,
	}
	fill := func(body, cmd string) string {
		body = strings.ReplaceAll(body, "CMD checks", run+"v0.4.0 checks") // not a command of ours
		return strings.ReplaceAll(body, "CMD", cmd)
	}
	for name, tc := range map[string]struct {
		mod      string
		args     []string
		old, now string
	}{
		"to a new version":           {goMod("v0.7.0-rc.1", ""), nil, run + "v0.6.1", run + "v0.7.0-rc.1"},
		"from latest":                {goMod("v0.7.0", ""), nil, run + "latest", run + "v0.7.0"},
		"to the tool directive":      {goMod("v0.7.0", toolLine), nil, run + "v0.6.1", tool},
		"the directive was removed":  {goMod("v0.7.0", ""), nil, tool, run + "v0.7.0"},
		"to a version by name":       {goMod("v0.7.0", toolLine), []string{"-version", "v0.6.7"}, tool, run + "v0.6.7"},
		"the directive, no version":  {"module example.com/app\n", nil, tool, run + "latest"},
		"no go.mod, a version named": {"", []string{"-version", "v0.6.7"}, tool, run + "v0.6.7"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			for f, body := range mine {
				write(t, dir, f, fill(body, tc.old))
			}
			gaps := "gone since " + run + "v0.6.1 check\n"
			write(t, dir, "GAPS.md", gaps)
			if tc.mod != "" {
				write(t, dir, "go.mod", tc.mod)
			}
			args := append([]string{"init", "-claude"}, tc.args...)

			code, out, errOut := runCLI(t, args...)
			if code != exitOK {
				t.Fatalf("code %d, stderr %q", code, errOut)
			}
			for f, body := range mine {
				if got, want := read(t, f), fill(body, tc.now); got != want {
					t.Errorf("%s: got\n%s\nwant\n%s", f, got, want)
				}
				if !strings.Contains(out, "updated "+f+"\n") {
					t.Errorf("the output does not say %s was updated:\n%s", f, out)
				}
			}
			if !strings.Contains(out, "wrote   CLAUDE.md") || !strings.Contains(out, "kept    GAPS.md") {
				t.Errorf("a missing file is written and GAPS.md is kept:\n%s", out)
			}
			if got := read(t, "GAPS.md"); got != gaps {
				t.Errorf("GAPS.md is the user's record, not instructions: %q", got)
			}

			// Nothing left to change: nothing is written.
			past := time.Now().Add(-time.Hour)
			files := []string{"AGENTS.md", "CLAUDE.md", "GAPS.md", skillFile, settingsFile}
			for _, f := range files {
				if err := os.Chtimes(f, past, past); err != nil {
					t.Fatal(err)
				}
			}
			_, out, _ = runCLI(t, args...)
			for _, f := range files {
				if st, err := os.Stat(f); err != nil || time.Since(st.ModTime()) < time.Minute {
					t.Errorf("%s was written again (%v)", f, err)
				}
				if !strings.Contains(out, "kept    "+f) {
					t.Errorf("the output does not say %s was kept:\n%s", f, out)
				}
			}
			if strings.Contains(out, "updated") || strings.Contains(out, "wrote") {
				t.Errorf("a run with nothing to change says otherwise:\n%s", out)
			}
		})
	}
}

// A hook that is there, in any of the forms init has written, is not added twice.
func TestInitRecognisesItsHook(t *testing.T) {
	for _, cmd := range []string{
		"go tool dashygotui check -q",
		"sh -c 'go tool dashygotui check -q ui 1>&2 || exit 2'",
		"go run github.com/CeeSmag/dashygotui/cmd/dashygotui@latest check -q",
		"go run ./cmd/dashygotui check -q",
	} {
		dir := t.TempDir()
		t.Chdir(dir)
		write(t, dir, "go.mod", goMod("v0.7.0", toolLine))
		write(t, dir, settingsFile, `{"hooks": {"PostToolUse": [{"hooks": [{"type": "command", "command": "`+cmd+`"}]}]}}`)
		if code, _, errOut := runCLI(t, "init", "-claude"); code != exitOK {
			t.Fatalf("%s: code %d, stderr %q", cmd, code, errOut)
		}
		if got := read(t, settingsFile); strings.Count(got, `"command":`) != 1 {
			t.Errorf("%s: the hook was added twice:\n%s", cmd, got)
		}
	}
}

// With no version in go.mod, "latest" is a guess: it must not replace a pin. With no
// go.mod here at all (a folder inside the module), "go tool" may well work.
func TestInitDoesNotReplaceACommandWithAGuess(t *testing.T) {
	const (
		pinned = "go run github.com/CeeSmag/dashygotui/cmd/dashygotui@v0.6.1 rules\n"
		tool   = "go tool dashygotui rules\n"
	)
	for name, tc := range map[string]struct{ mod, body string }{
		"a pin, no version": {"module example.com/app\n", pinned},
		"a pin, no go.mod":  {"", pinned},
		"tool, no go.mod":   {"", tool},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			if tc.mod != "" {
				write(t, dir, "go.mod", tc.mod)
			}
			write(t, dir, "AGENTS.md", tc.body)
			if _, out, _ := runCLI(t, "init"); read(t, "AGENTS.md") != tc.body || !strings.Contains(out, "kept    AGENTS.md") {
				t.Errorf("AGENTS.md: %q, output:\n%s", read(t, "AGENTS.md"), out)
			}
		})
	}
}

func TestInitNeverWritesSettingsThatAreNotAnObject(t *testing.T) {
	const cmd = "go run github.com/CeeSmag/dashygotui/cmd/dashygotui@v0.6.1 check"
	for _, body := range []string{`["` + cmd + `"]`, `"` + cmd + `"`, "null", `{"hooks": {"Stop": "` + cmd + `"}`, "// " + cmd} {
		dir := t.TempDir()
		t.Chdir(dir)
		write(t, dir, "go.mod", goMod("v0.7.0", ""))
		write(t, dir, settingsFile, body)
		code, _, errOut := runCLI(t, "init", "-claude")
		if code != exitUsage || !strings.Contains(errOut, "left alone") {
			t.Errorf("%s: code %d, stderr %q", body, code, errOut)
		}
		if got := read(t, settingsFile); got != body {
			t.Errorf("%s was overwritten: %s", body, got)
		}
	}
}

// The kinds `new` takes are listed in three places a person reads.
func TestKindsAreListedInFull(t *testing.T) {
	list := strings.Join(kinds(), ", ")
	if _, out, _ := runCLI(t, "help"); !strings.Contains(out, "kinds: "+list+"\n") {
		t.Errorf("the usage text does not list the kinds %s:\n%s", list, out)
	}
	doc, _, _ := strings.Cut(read(t, "main.go"), "package main")
	doc = strings.ReplaceAll(doc, "\n//", "")
	if !strings.Contains(strings.Join(strings.Fields(doc), " "), "("+list+")") {
		t.Errorf("the package comment does not list the kinds %s:\n%s", list, doc)
	}
	if v := regexp.MustCompile(`@v\d\S*`).FindString(doc); v != "" {
		t.Errorf("the package comment names the version %s, which will be out of date", v)
	}
	t.Chdir(app(t))
	runCLI(t, "init")
	if got := read(t, "AGENTS.md"); !strings.Contains(got, "new <"+strings.Join(kinds(), "|")+"> <name>") {
		t.Errorf("AGENTS.md does not list the kinds:\n%s", got)
	}
}

// The guide names every key that the library has: a hotkey on one of them is an error, and
// an author looks there for what is free.
func TestTheGuideNamesEveryKey(t *testing.T) {
	_, out, _ := runCLI(t, "rules", "addons")
	_, keys, _ := strings.Cut(out, "\n## Keys\n")
	keys, _, _ = strings.Cut(keys, "\n## ")
	km := reflect.ValueOf(dashygotui.DefaultKeyMap())
	for i := range km.NumField() {
		for _, name := range km.Field(i).Interface().(key.Binding).Keys() {
			if !strings.Contains(keys, "`"+name+"`") {
				t.Errorf("the section on keys does not name `%s`, of KeyMap.%s", name, km.Type().Field(i).Name)
			}
		}
	}
}
