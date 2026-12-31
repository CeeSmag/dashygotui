package main

import (
	"bytes"
	"go/format"
	"io/fs"
	"maps"
	"os"
	osexec "os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	// What the new application is built from: with these imports go test has
	// downloaded it, so that a build in a test needs no network.
	_ "github.com/CeeSmag/dashygotui/dashtest"
	_ "github.com/CeeSmag/dashygotui/examples/starter/dashboard/addons"
	_ "github.com/CeeSmag/dashygotui/store"
)

// offline keeps the go commands of a test away from the network and from the
// machine's own settings.
func offline(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{"GOPROXY": "off", "GOSUMDB": "off", "GOWORK": "off", "GOTOOLCHAIN": "local", "GOFLAGS": "-p=2"} {
		t.Setenv(k, v)
	}
}

// inFolder makes an empty folder of this name, with files in it, the current one.
func inFolder(t *testing.T, name string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for f, body := range files {
		write(t, dir, f, body)
	}
	t.Chdir(dir)
}

// tree returns every file below the current directory with its text.
func tree(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		out[filepath.ToSlash(p)] = read(t, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// goRun runs the go command in the current directory and fails the test with its output.
func goRun(t *testing.T, args ...string) {
	t.Helper()
	if out, err := osexec.CommandContext(t.Context(), "go", args...).CombinedOutput(); err != nil {
		t.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// localModule is a module that uses this working tree as the library, at v0.0.0. Its
// go.mod and go.sum have what a build needs already, because go mod tidy wants modules
// that nothing here has downloaded (the tests of what the library uses).
func localModule(t *testing.T, path string) map[string]string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	mod := strings.Replace(read(t, "../../go.mod"), "module "+libraryPath+"\n", "module "+path+"\n", 1)
	return map[string]string{
		"go.mod": mod + "\nrequire " + libraryPath + " v0.0.0\n\nreplace " + libraryPath + " => " + root + "\n",
		"go.sum": read(t, "../../go.sum"),
	}
}

// writtenOffline reports whether new app did all it can without a network: it wrote
// everything, and only go mod tidy may have failed.
func writtenOffline(code int, errOut string) bool {
	return code == exitOK && errOut == "" || code == exitFindings && strings.Contains(errOut, "GOPROXY=off")
}

const goMain = "package main\n\nfunc main() {}\n"

// What new app cannot do it refuses with a reason, and then the folder is as it was.
func TestNewAppRefuses(t *testing.T) {
	lib := "module example.com/m\n\ngo 1.27\n\nrequire " + libraryPath + " v0.6.7\n"
	for name, tt := range map[string]struct {
		folder string
		files  map[string]string
		args   []string // after new app
		say    string
	}{
		"a dashboard is here": {files: map[string]string{"internal/ui/addons/addons.go": "package addons\n"},
			say: "a dashboard here already (internal/ui/addons): add to it with dashygotui new <kind> <name>"},
		"two dashboards are here": {files: map[string]string{"a/addons/addons.go": "package addons\n", "b/addons/addons.go": "package addons\n"},
			say: "a dashboard here already (a/addons, b/addons)"},
		"other projects are here": {files: map[string]string{"blog/go.mod": "module blog\n", "blog/ui/addons/addons.go": "package addons\n",
			"shop/go.mod": "module shop\n", "shop/a/addons/addons.go": "package addons\n", "shop/b/addons/addons.go": "package addons\n"},
			say: "nothing written: this folder holds other projects (blog, shop). Your dashboard needs a folder of its own:\n\n  mkdir my-dashboard\n  cd my-dashboard\n\nThen run the same command there\n"},
		"more of them than there is room for": {files: map[string]string{"a/go.mod": "module a\n", "a/addons/a.go": "package addons\n", "b/go.mod": "module b\n", "b/addons/a.go": "package addons\n",
			"c/go.mod": "module c\n", "c/addons/a.go": "package addons\n", "d/go.mod": "module d\n", "d/addons/a.go": "package addons\n", "e/go.mod": "module e\n", "e/addons/a.go": "package addons\n"},
			args: []string{"garden"}, say: "(a, b, c and 2 more). Your dashboard needs a folder of its own:\n\n  mkdir garden\n  cd garden\n"},
		"a dashboard here and in another project": {files: map[string]string{"blog/go.mod": "module blog\n", "blog/ui/addons/addons.go": "package addons\n", "ui/addons/addons.go": "package addons\n"},
			say: "a dashboard here already (ui/addons): add to it"},
		"a file it would write": {files: map[string]string{"dashboard/dashboard.go": "package dashboard\n"},
			say: "dashboard/dashboard.go exists already: pass -dir"},
		"another package where it would write": {files: map[string]string{"dashboard/server.go": "package web\n"},
			say: "dashboard/server.go exists already"},
		"the same in -dir": {files: map[string]string{"ui/addons/list_opt.go": "package addons\n"}, args: []string{"-dir", "ui/addons"},
			say: "ui/addons/list_opt.go exists already"},
		"a file where a directory goes":  {files: map[string]string{"dashboard": "notes\n"}, say: "dashboard: not a directory"},
		"a folder named as a package":    {folder: "time", say: `"time" cannot be a module, it is a name of Go's own: pass -module, such as -module example.com/time`},
		"a name that means all packages": {args: []string{"all"}, say: `"all" cannot be a module`},
		"-module named as a package":     {args: []string{"-module", "net/http", "web"}, say: `"net/http" cannot be a module`},
		"-module that is no path":        {args: []string{"-module", "a b"}, say: "malformed module path"},
		"-module inside a module":        {files: map[string]string{"go.mod": lib}, args: []string{"-module", "example.com/x"}, say: "its import path is example.com/m"},
		"-version that go.mod has":       {files: map[string]string{"go.mod": lib}, args: []string{"-version", "v0.7.0"}, say: "this one requires v0.6.7"},
		"-version that is not exact":     {args: []string{"-version", "latest"}, say: "-version latest: want an exact version"},
		"a go.mod without a module":      {files: map[string]string{"go.mod": "go 1.27\n"}, say: "no module line in"},
		"a folder with a space":          {folder: "my app", say: `the name "my app" is not letters, digits, '-', '_' and '.': pass one, dashygotui new app <name>`},
		"a name that ends in a dot":      {args: []string{"app."}, say: `the name "app."`},
		"-dir outside this folder":       {args: []string{"-dir", "../ui/addons"}, say: "want a directory below this one"},
		"-dir with no package":           {args: []string{"-dir", "addons"}, say: "-dir addons: want a directory"},
		"-dir with another last part":    {args: []string{"-dir", "ui/features"}, say: "-dir ui/features: want a directory"},
		"-dir with no Go package name":   {args: []string{"-dir", "my-ui/addons"}, say: "-dir my-ui/addons: want a directory"},
		"-dashboard":                     {args: []string{"-dashboard", "example.com/x"}, say: "-dashboard is not for new app"},
		"two names":                      {args: []string{"my", "app"}, say: "usage:"},
	} {
		t.Run(name, func(t *testing.T) {
			offline(t)
			folder := tt.folder
			if folder == "" {
				folder = "statusboard"
			}
			inFolder(t, folder, tt.files)
			before := tree(t)
			args := []string{"new", "app"}
			if !slices.Contains(tt.args, "-version") && tt.files["go.mod"] == "" {
				args = append(args, "-version", "v0.6.7")
			}
			code, out, errOut := runCLI(t, append(args, tt.args...)...)
			if code != exitUsage || out != "" || !strings.Contains(errOut, tt.say) {
				t.Errorf("code %d, stdout %q, stderr %q, want %q", code, out, errOut, tt.say)
			}
			if after := tree(t); !maps.Equal(before, after) {
				t.Errorf("the folder changed: %v, was %v", slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(before)))
			}
		})
	}
	t.Run("a build with no version", func(t *testing.T) {
		offline(t)
		inFolder(t, "statusboard", nil)
		if code, _, errOut := runCLI(t, "new", "app"); code != exitUsage || !strings.Contains(errOut, "pass the library's, such as -version") || len(tree(t)) > 0 {
			t.Errorf("code %d, stderr %q, wrote %v", code, errOut, tree(t))
		}
	})
	t.Run("no go command", func(t *testing.T) {
		inFolder(t, "statusboard", nil)
		t.Setenv("PATH", "")
		if code, _, errOut := runCLI(t, "new", "app", "-version", "v0.6.7"); code != exitUsage || !strings.Contains(errOut, "it needs the go command") || len(tree(t)) > 0 {
			t.Errorf("code %d, stderr %q, wrote %v", code, errOut, tree(t))
		}
	})
	t.Run("a flag of new app for another kind", func(t *testing.T) {
		t.Chdir(app(t))
		if code, _, errOut := runCLI(t, "new", "opt", "x", "-version", "v0.6.7"); code != exitUsage || !strings.Contains(errOut, "-version is for new app only") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
	})
}

// In an empty folder the names come from it, or from the name given. The modules cannot
// be downloaded here: the files stay, go.mod says what they need, and the exit code is 1.
func TestNewAppInAnEmptyFolder(t *testing.T) {
	for name, tt := range map[string]struct {
		folder                string
		args                  []string
		module, app, titleBar string
	}{
		"the folder's name": {folder: "statusboard", module: "statusboard", app: "statusboard", titleBar: "Statusboard"},
		"with dashes":       {folder: "status-board", module: "status-board", app: "status-board", titleBar: "Status Board"},
		"with a dot":        {folder: "status.board", module: "status.board", app: "status.board", titleBar: "Status Board"},
		"with capitals":     {folder: "StatusBoard", module: "statusboard", app: "statusboard", titleBar: "Statusboard"},
		"with digits first": {folder: "2048_stats", module: "2048_stats", app: "2048_stats", titleBar: "2048 Stats"},
		"a name given":      {folder: "tmp x", args: []string{"Disk-Watch"}, module: "disk-watch", app: "disk-watch", titleBar: "Disk Watch"},
		"a name and flags after it": {folder: "time", args: []string{"clock", "-module", "example.com/me/clock"},
			module: "example.com/me/clock", app: "clock", titleBar: "Clock"},
	} {
		t.Run(name, func(t *testing.T) {
			offline(t)
			inFolder(t, tt.folder, nil)
			args := append([]string{"new", "app", "-version", "v0.0.1"}, tt.args...)
			code, out, errOut := runCLI(t, args...)
			if code != exitFindings || !strings.Contains(errOut, "The files are written") || !strings.Contains(errOut, "run: go mod tidy") {
				t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
			}
			got := tree(t)
			want := []string{
				"dashboard/addons/addons.go", "dashboard/addons/details_runtime_subwidget.go", "dashboard/addons/details_subpage.go",
				"dashboard/addons/free_memory_opt.go", "dashboard/addons/hello_opt.go", "dashboard/addons/name_opt.go",
				"dashboard/addons/process_widget.go", "dashboard/dashboard.go", "dashboard/dashboard_test.go", "go.mod", "main.go",
			}
			if files := slices.Sorted(maps.Keys(got)); !slices.Equal(files, want) {
				t.Errorf("wrote %v\nwant  %v", files, want)
			}
			for _, f := range want {
				if !strings.Contains(out, "wrote "+filepath.FromSlash(f)+"\n") {
					t.Errorf("the output does not name %s:\n%s", f, out)
				}
			}
			for file, line := range map[string]string{
				"go.mod":                     "module " + tt.module + "\n",
				"main.go":                    `const app = "` + tt.app + `"`,
				"dashboard/dashboard.go":     `Title: "` + tt.titleBar + `"`,
				"dashboard/addons/addons.go": `import "` + tt.module + `/dashboard"`,
			} {
				if !strings.Contains(got[file], line) {
					t.Errorf("%s lacks %q:\n%s", file, line, got[file])
				}
			}
			if mod := got["go.mod"]; !strings.Contains(mod, libraryPath+" v0.0.1") || !hasTool(mod) {
				t.Errorf("go.mod lacks the library or its tool:\n%s", mod)
			}
			asWritten(t, got)

			// Nothing is written twice.
			if code, _, errOut := runCLI(t, args...); code != exitUsage || !strings.Contains(errOut, "a dashboard here already") {
				t.Errorf("a second run: code %d, stderr %q", code, errOut)
			}
			if !maps.Equal(tree(t), got) {
				t.Error("a second run changed the files")
			}
		})
	}
}

// asWritten checks what every new Go file must be: formatted, and with nothing left of
// the example it comes from.
func asWritten(t *testing.T, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		if src, err := format.Source([]byte(body)); err != nil || !bytes.Equal(src, []byte(body)) {
			t.Errorf("%s is not as gofmt writes it (%v):\n%s", name, err, body)
		}
		if left := regexp.MustCompile(`(?i)starter|examples/`).FindString(body); left != "" {
			t.Errorf("%s still says %q:\n%s", name, left, body)
		}
	}
}

// What it writes builds, passes go vet and the check, and its own test passes: in a
// folder of its own, and beside Go code in a folder of a bigger module.
func TestNewAppRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two applications")
	}
	everyRule := func(t *testing.T) {
		t.Helper()
		goRun(t, "vet", "./...")
		goRun(t, "test", "./...")
		if code, out, errOut := runCLI(t, "check"); code != exitOK || !strings.Contains(out, "ok: 6 feature file(s)") {
			t.Errorf("check: code %d, %s%s", code, out, errOut)
		}
	}
	t.Run("in its own folder", func(t *testing.T) {
		files := localModule(t, "statusboard")
		offline(t)
		inFolder(t, "statusboard", files)
		if code, out, errOut := runCLI(t, "new", "app"); !writtenOffline(code, errOut) || !strings.Contains(out, "Run it:            go run .") {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
		}
		everyRule(t)
		goRun(t, "build", "-o", os.DevNull, ".")
		if mod := read(t, "go.mod"); !hasTool(mod) {
			t.Errorf("go.mod has no tool directive:\n%s", mod)
		}
	})
	t.Run("beside other code", func(t *testing.T) {
		files := localModule(t, "example.com/big")
		files["tools/disk/main.go"] = goMain
		offline(t)
		inFolder(t, "big", files)
		t.Chdir("tools/disk")
		code, out, errOut := runCLI(t, "new", "app", "-dir", "internal/app/addons")
		if !writtenOffline(code, errOut) || !strings.Contains(out, "there is no main.go") || strings.Contains(out, "go run .") {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
		}
		got := tree(t)
		if got["main.go"] != goMain {
			t.Errorf("main.go was changed:\n%s", got["main.go"])
		}
		if !strings.HasPrefix(got["internal/app/dashboard.go"], "// Package app is") || !strings.Contains(got["internal/app/dashboard.go"], "\npackage app\n") {
			t.Errorf("the package is not named after its directory:\n%s", got["internal/app/dashboard.go"])
		}
		asWritten(t, got)

		// What it prints is what calls the dashboard.
		var imports, calls []string
		for line := range strings.Lines(out) {
			switch code, ok := strings.CutPrefix(line, "\t"); {
			case ok && strings.HasSuffix(code, "\"\n"):
				imports = append(imports, code)
			case ok:
				calls = append(calls, strings.Replace(code, "...", "if err != nil {\nreturn err\n}", 1))
			}
		}
		write(t, ".", "dashboard.go", "package main\n\nimport (\n\"context\"\n"+strings.Join(imports, "")+")\n\n"+
			"func openDashboard(ctx context.Context) error {\n"+strings.Join(calls, "")+"_ = info\nreturn err\n}\n\nvar _ = openDashboard\n")
		everyRule(t)

		// Every kind of feature fits a dashboard package of another name too.
		for _, kind := range kinds() {
			name := "disk"
			if strings.HasPrefix(kind, "sub") && kind != "subpage" {
				name = "disk_part"
			}
			if kind == "job" || kind == "setting" || kind == "table" || kind == "steps" {
				name = "disk_" + kind // their file is one of another kind
			}
			if code, out, errOut := runCLI(t, "new", kind, name); code != exitOK || !strings.Contains(out, "then run: go tool dashygotui check\n") {
				t.Errorf("new %s: code %d, stdout %q, stderr %q", kind, code, out, errOut)
			}
		}
		goRun(t, "vet", "./...")
	})
}

// The files are of the command's version. A go.mod that has another is told so.
func TestNewAppBesideAnotherVersion(t *testing.T) {
	for own, noted := range map[string]bool{"v0.7.0": true, "v0.0.0": false, "": false} {
		offline(t)
		files := localModule(t, "example.com/m")
		t.Run("command "+own, func(t *testing.T) {
			inFolder(t, "m", files)
			var out, errOut bytes.Buffer
			if code := (newApp{own: own, stdout: &out, stderr: &errOut}).run(); !writtenOffline(code, errOut.String()) {
				t.Fatalf("code %d, stderr %q", code, errOut.String())
			}
			if got := strings.Contains(out.String(), "go get "+libraryPath+"@v0.7.0"); got != noted {
				t.Errorf("says so: %v, want %v:\n%s", got, noted, out.String())
			}
		})
	}
}

func TestNewWithoutADashboardPointsToNewApp(t *testing.T) {
	inFolder(t, "empty", map[string]string{"go.mod": "module example.com/m\n"})
	if code, _, errOut := runCLI(t, "new", "opt", "backup"); code != exitUsage || !strings.Contains(errOut, "start a dashboard with dashygotui new app") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

// scripts/consumer-test.sh turns the starter's main.go into that of an application with a service, by
// replacing a text in it. This says so sooner when the text is not there any more.
func TestTheConsumerScriptFitsTheStarter(t *testing.T) {
	script, mainGo := read(t, "../../scripts/consumer-test.sh"), read(t, "../../examples/starter/main.go")
	_, after, _ := strings.Cut(script, "; s#Run(")
	args, _, found := strings.Cut(after, "#")
	if !found || !strings.Contains(mainGo, "dashboard.Run("+args) {
		t.Errorf("the script replaces %q, which the starter's main.go does not have", "Run("+args)
	}
}

// A module of its own below this one is another project, and its dashboard is not in the way here.
func TestNewAppAboveAnotherProject(t *testing.T) {
	offline(t)
	files := localModule(t, "example.com/m")
	files["tools/go.mod"], files["tools/ui/addons/addons.go"] = "module tools\n", "package addons\n"
	inFolder(t, "m", files)
	var out, errOut bytes.Buffer
	if code := (newApp{own: "v0.0.0", stdout: &out, stderr: &errOut}).run(); !writtenOffline(code, errOut.String()) || !strings.Contains(out.String(), "wrote main.go") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}
