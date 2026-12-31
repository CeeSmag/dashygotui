package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/format"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/CeeSmag/dashygotui/examples"
)

// libraryPath is the library's module path.
const libraryPath = "github.com/CeeSmag/dashygotui"

// starterPath is the import path of the example that `new app` copies: a real
// package of this module, so it is compiled, checked and audited with the rest.
const starterPath = libraryPath + "/examples/starter"

var (
	// A name is a folder and, by default, a module path.
	appNameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`)
	exactRe   = regexp.MustCompile(`^v\d+\.\d+\.\d+\S*$`)
	// The package clause of the starter's dashboard package, and its comment.
	dashboardClauseRe = regexp.MustCompile(`(?m)^(package|// Package) dashboard`)
)

// newApp is one run of `new app`: it writes a dashboard in the current directory.
type newApp struct {
	name    string // of the application; "" is the directory's
	addons  string // the addons directory to write; "" is dashboard/addons
	module  string // the module path to create, when there is no go.mod; "" is the name
	version string // the library version to require, when go.mod has none; "" is own
	own     string // the library version this command is part of, "" when it is none

	stdout, stderr io.Writer
}

// appPlan is what a run will do.
type appPlan struct {
	name    string
	base    string   // the import path of the current directory
	dash    string   // the dashboard package's directory, with slashes
	init    bool     // there is no go.mod: create one for base
	edit    []string // what go.mod still lacks, as go mod edit takes it
	note    string   // what the user should know about it, "" for nothing
	hasCode bool     // there is Go code here already, so main.go is not ours to write
	files   []sourceFile
}

// sourceFile is a file to write.
type sourceFile struct{ path, body string }

// run writes the starter, and makes go.mod fit it. Everything that can be refused is
// refused before anything is written, and a file that exists is never touched.
func (a newApp) run() int {
	p, err := a.plan()
	if err == nil && p.init {
		err = goCmd("mod", "init", p.base) // it refuses a malformed path itself
	}
	if err == nil && len(p.edit) > 0 {
		err = goCmd(append([]string{"mod", "edit"}, p.edit...)...)
	}
	if err != nil {
		fmt.Fprintf(a.stderr, "dashygotui new app: nothing written: %v\n", err)
		return exitUsage
	}
	if p.init {
		fmt.Fprintln(a.stdout, "wrote go.mod")
	}
	for _, f := range p.files {
		if err := createFile(f.path, f.body); err != nil {
			fmt.Fprintf(a.stderr, "dashygotui new app: %v\n", err)
			return exitFindings
		}
		fmt.Fprintln(a.stdout, "wrote "+f.path)
	}
	fmt.Fprintln(a.stdout, "go mod tidy...") // the first time it downloads the modules
	err = goCmd("mod", "tidy")
	fmt.Fprint(a.stdout, "\n"+p.next())
	if err != nil {
		fmt.Fprintf(a.stderr, "\ndashygotui new app: %v\n\nThe files are written, but go.mod is not finished. When the modules can be downloaded, run: go mod tidy\n", err)
		return exitFindings
	}
	return exitOK
}

// plan checks the arguments and the current directory, and changes nothing.
func (a newApp) plan() (appPlan, error) {
	var p appPlan
	if _, err := exec.LookPath("go"); err != nil {
		return p, fmt.Errorf("it needs the go command: %w", err)
	}
	wd, err := os.Getwd()
	if err != nil {
		return p, err
	}
	p.name = strings.ToLower(cmp.Or(a.name, filepath.Base(wd)))
	if !appNameRe.MatchString(p.name) {
		return p, fmt.Errorf("the name %q is not letters, digits, '-', '_' and '.': pass one, dashygotui new app <name>", p.name)
	}

	addons := a.addons
	if addons == "" {
		addons = "dashboard/addons"
		if found, err := addonsDirs("."); err != nil {
			return p, err
		} else if found, err = ownDashboards(found, cmp.Or(a.name, "my-dashboard")); err != nil {
			return p, err
		} else if len(found) > 0 {
			return p, fmt.Errorf("there is a dashboard here already (%s): add to it with dashygotui new <kind> <name>, or pass -dir to start another", strings.Join(found, ", "))
		}
	}
	addons = path.Clean(filepath.ToSlash(addons))
	p.dash = path.Dir(addons)
	pkg := path.Base(p.dash)
	if path.Base(addons) != "addons" || !filepath.IsLocal(addons) || !token.IsIdentifier(pkg) || pkg == "main" {
		return p, fmt.Errorf("-dir %s: want a directory below this one, <package>/addons, such as internal/ui/addons", a.addons)
	}
	if p.hasCode, err = goCodeIn(p.dash, addons); err != nil {
		return p, err
	}

	if err := a.planModule(&p); err != nil {
		return p, err
	}
	p.files, err = starterFiles(p, pkg)
	return p, err
}

// ownDashboards are those of the dashboards in dirs, below the current directory, that are not in
// a module of their own: other projects. When there are only such ones, and no module here either,
// this is the folder the user keeps projects in, and not the place for a new one. name is what the
// new one may be called.
func ownDashboards(dirs []string, name string) (own []string, err error) {
	var others []string
	for _, dir := range dirs {
		project := dir
		for ; project != "."; project = filepath.Dir(project) {
			if _, err := os.Stat(filepath.Join(project, "go.mod")); err == nil {
				break
			}
		}
		switch {
		case project == ".":
			own = append(own, dir)
		case !slices.Contains(others, project):
			others = append(others, project)
		}
	}
	if _, _, err := moduleOf("."); len(own) > 0 || len(others) == 0 || !errors.Is(err, errNoModule) {
		return own, nil
	}
	const most = 3
	list := strings.Join(others[:min(len(others), most)], ", ")
	if more := len(others) - most; more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return nil, fmt.Errorf("this folder holds other projects (%s). Your dashboard needs a folder of its own:\n\n  mkdir %s\n  cd %[2]s\n\nThen run the same command there", list, name)
}

// goCodeIn reports whether the current directory has Go code already. In one of dirs,
// which the dashboard would join, it is an error.
func goCodeIn(dirs ...string) (here bool, err error) {
	for _, dir := range append(dirs, ".") {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err // a file where the directory would be, for one
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			if dir != "." {
				return false, fmt.Errorf("%s exists already: pass -dir for another place, such as internal/ui/addons", path.Join(dir, e.Name()))
			}
			here = true
		}
	}
	return here, nil
}

// planModule settles the module the dashboard is in, and what its go.mod lacks.
func (a newApp) planModule(p *appPlan) error {
	base, gomod, err := moduleOf(".")
	switch {
	case errors.Is(err, errNoModule):
		p.init = true
		base = cmp.Or(a.module, p.name)
		if goCmd("list", "-find", base) == nil { // time, cmd, all: the go command has it already
			return fmt.Errorf("%q cannot be a module, it is a name of Go's own: pass -module, such as -module example.com/%s", base, p.name)
		}
	case err != nil:
		return err
	case a.module != "":
		return fmt.Errorf("-module is for a folder without a go.mod, and this one is in a module: its import path is %s", base)
	}
	p.base = base

	switch have := versionRe.FindStringSubmatch(gomod); {
	case have == nil:
		want := cmp.Or(a.version, a.own)
		if want == "" {
			return errors.New("this command was built from a working tree and has no version: pass the library's, such as -version v1.2.3")
		}
		if !exactRe.MatchString(want) {
			return fmt.Errorf("-version %s: want an exact version, such as v1.2.3", want)
		}
		p.edit = append(p.edit, "-require="+libraryPath+"@"+want)
	case a.version != "" && a.version != have[1]:
		return fmt.Errorf("-version is for a go.mod without the library, and this one requires %s", have[1])
	case a.own != "" && a.own != have[1]:
		p.note = fmt.Sprintf("go.mod requires the library's %s and these files were written for %s. If they do not build, run: go get %s@%s\n",
			have[1], a.own, libraryPath, a.own)
	}
	if !hasTool(gomod) {
		p.edit = append(p.edit, "-tool="+toolPath)
	}
	return nil
}

// starterFiles returns the starter's files as they are for this application, whose
// dashboard package is named pkg.
func starterFiles(p appPlan, pkg string) ([]sourceFile, error) {
	rename := strings.NewReplacer(
		strconv.Quote(starterPath+"/dashboard"), dashboardImport(p.base+"/"+p.dash, pkg),
		starterPath+"/dashboard", p.base+"/"+p.dash,
		starterPath, p.base,
		"dashygotui-starter", p.name,
		"Command starter", "Command "+p.name,
		`"Starter"`, strconv.Quote(titleCase(p.name)),
	)
	var out []sourceFile
	err := fs.WalkDir(examples.Starter, "starter", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(examples.Starter, name)
		if err != nil {
			return err
		}
		name = strings.TrimPrefix(name, "starter/")
		if name == "main.go" && p.hasCode {
			return nil
		}
		body := rename.Replace(string(b))
		body = dashboardClauseRe.ReplaceAllString(body, "$1 "+pkg)
		src, err := format.Source([]byte(body)) // another import path may sort elsewhere
		if err != nil {
			return fmt.Errorf("the starter's %s: %w", name, err)
		}
		if rest, ok := strings.CutPrefix(name, "dashboard/"); ok {
			name = path.Join(p.dash, rest)
		}
		out = append(out, sourceFile{path: filepath.FromSlash(name), body: string(src)})
		return nil
	})
	return out, err
}

// next is what to tell the user once the dashboard is there.
func (p appPlan) next() string {
	text := "Run it:            go run .\n"
	if p.hasCode {
		text = fmt.Sprintf(`There is Go code here already, so there is no main.go. To open the dashboard from
your code, import

	%q
	%s
	%q

and call

	settings, err := store.Open(%q)
	...
	info, err := dashboard.Run(ctx, settings, addons.Map())

`, libraryPath+"/store", dashboardImport(p.base+"/"+p.dash, path.Base(p.dash)), p.base+"/"+p.dash+"/addons", p.name)
	}
	text += `Add a feature:     go tool dashygotui new opt restart
Check it:          go tool dashygotui check && go test ./...
Your data goes in: ` + p.dash + `/dashboard.go (State and poll)
`
	if p.note != "" {
		text += "\n" + p.note
	}
	return text
}

// createFile writes a new file, creating its directory if need be. It never replaces
// one: the error is then fs.ErrExist.
func createFile(name, body string) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil { //nolint:gosec // a project directory, readable by design
		return fmt.Errorf("creating directory: %w", err)
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // a source file, readable by design
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, body)
	return errors.Join(err, f.Close())
}

// goCmd runs the go command here. What it complains about is in the error.
func goCmd(args ...string) error {
	out, err := exec.CommandContext(context.Background(), "go", args...).CombinedOutput() //nolint:gosec // the go command, with arguments built here
	if err != nil {
		return fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ownVersion is the released version of the library this command was built from, or
// "" for a build of a working tree.
func ownVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok || bi.Main.Path != libraryPath || !exactRe.MatchString(bi.Main.Version) || strings.Contains(bi.Main.Version, "+dirty") {
		return ""
	}
	return bi.Main.Version
}
