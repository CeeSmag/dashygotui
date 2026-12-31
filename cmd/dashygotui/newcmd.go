package main

import (
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CeeSmag/dashygotui/internal/guard"
	"github.com/CeeSmag/dashygotui/templates"
)

// kinds are what `new` can write, each with a template: the kinds of feature file; job
// and setting, which are rows like an option; table, which is a view; and map and steps, which
// are pieces of the map. The elements of a subpage share the template of their plain kind.
func kinds() []string { return append(guard.MapKinds(), "job", "setting", "table", "map", "steps") }

// appKind is the one kind of `new` that is not a file: a whole dashboard.
const appKind = "app"

var (
	moduleRe  = regexp.MustCompile(`(?m)^module\s+(\S+)`)
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	pkgNameRe = regexp.MustCompile(`(?m)^package\s+(\w+)`)
)

func newCmd(args []string, stdout, stderr io.Writer) int {
	fail := func(format string, args ...any) int {
		fmt.Fprintf(stderr, "dashygotui new: "+format+"\n", args...)
		return exitUsage
	}
	fl := flag.NewFlagSet("new", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("dir", "", "the addons directory (default: the only directory named addons under .; for new app: dashboard/addons)")
	dash := fl.String("dashboard", "", "import path of the dashboard package (default: the addons directory's parent)")
	module := fl.String("module", "", "new app: the module path, when there is no go.mod (default: the name)")
	version := fl.String("version", "", "new app: the library version to require, when go.mod has none (default: this command's own)")
	pos, err := parseMixed(fl, args)
	if err != nil {
		return exitUsage
	}
	forApp := len(pos) > 0 && pos[0] == appKind
	if msg := misplacedFlag(fl, forApp); msg != "" {
		return fail("%s", msg)
	}
	if forApp && len(pos) <= 2 {
		a := newApp{addons: *dir, module: *module, version: *version, own: ownVersion(), stdout: stdout, stderr: stderr}
		if len(pos) == 2 {
			a.name = pos[1]
		}
		return a.run()
	}
	if len(pos) != 2 {
		fmt.Fprintf(stderr, "usage: dashygotui new [-dir addons] [-dashboard import/path] <kind> <name>\nkinds: %s\n       dashygotui new app [-dir addons] [-module path] [-version v] [name]\n", strings.Join(kinds(), ", "))
		return exitUsage
	}
	kind, name := pos[0], pos[1]
	if !slices.Contains(kinds(), kind) {
		return fail("unknown kind %q (want %s, or %s)", kind, strings.Join(kinds(), ", "), appKind)
	}
	if !nameRe.MatchString(name) {
		return fail("name %q must be lower case letters, digits and underscores, starting with a letter", name)
	}

	addons, err := findAddonsDir(".", *dir)
	if err != nil {
		return fail("%v", err)
	}
	importPath, command := *dash, "dashygotui"
	if importPath == "" {
		var gomod string
		if importPath, gomod, err = moduleOf(filepath.Dir(addons)); err != nil {
			return fail("%v (pass -dashboard)", err)
		}
		if hasTool(gomod) {
			command = toolCommand
		}
	}
	if strings.HasPrefix(kind, "sub") && kind != "subpage" && subpageOf(addons, name) == "" {
		// An element of a subpage is named after it: <subpage>_<name>_sub<kind>.go.
		return fail("%s_%s.go needs its subpage: no <subpage>_subpage.go in %s starts %q (create one with dashygotui new subpage <name>)", name, kind, addons, name)
	}

	f := feature{kind: kind, name: name, addons: packageName(addons),
		inWindow:  slices.Contains([]string{"job", "setting", "table"}, kind) && subpageOf(addons, name) != "",
		dashboard: dashboardImport(importPath, packageName(filepath.Dir(addons)))}
	src, err := f.source()
	if err != nil {
		return fail("%v", err)
	}
	target := filepath.Join(addons, f.file())
	if err := createFile(target, src); errors.Is(err, fs.ErrExist) {
		return fail("%s already exists", target)
	} else if err != nil {
		return fail("%v", err)
	}
	fmt.Fprintf(stdout, "wrote %s\n", target)
	fmt.Fprintf(stdout, "Place it in %s, %s\n", filepath.Join(addons, guard.MapFile), f.placement())
	if kind == "subpage" {
		fmt.Fprintf(stdout, "What is inside is named after it: %s new setting %s_<name>, or job, table, subopt, subwidget, subview\n", command, name)
	}
	if _, err := os.Stat(filepath.Join(addons, guard.MapFile)); err != nil {
		fmt.Fprintf(stdout, "(there is no %s yet: it is the map, with func Map() dashboard.Map; see dashygotui rules design)\n", guard.MapFile)
	}
	fmt.Fprintf(stdout, "then run: %s check\n", command)
	return exitOK
}

// parseMixed parses flags before, between and after the other arguments, which it
// returns.
func parseMixed(fl *flag.FlagSet, args []string) (pos []string, err error) {
	for {
		if err := fl.Parse(args); err != nil {
			return nil, err
		}
		if fl.NArg() == 0 {
			return pos, nil
		}
		pos, args = append(pos, fl.Arg(0)), fl.Args()[1:]
	}
}

// misplacedFlag says which flag was given that means nothing here, "" for none.
func misplacedFlag(fl *flag.FlagSet, forApp bool) string {
	msg := ""
	fl.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "module", "version":
			if !forApp {
				msg = "-" + f.Name + " is for new app only"
			}
		case "dashboard":
			if forApp {
				msg = "-dashboard is not for new app, which writes that package: pass -dir"
			}
		}
	})
	return msg
}

// feature is a file `new` writes: one feature, or the map of one page.
type feature struct {
	kind, name string // storage_limit, as in the file's name
	dashboard  string // how the file imports the dashboard package
	addons     string // the name of the package the file joins; "" is addons
	inWindow   bool   // a job, a setting or a table whose name says that it is inside a subpage's window
}

// file is the file's name. A job and a setting are rows like any other, so their file is
// an option's; a table is a view, and a list of steps is a piece of the map. Named after a
// subpage, as <subpage>_<name>, the first three are elements of its window.
func (f feature) file() string {
	kind := f.kind
	switch kind {
	case "job", "setting":
		kind = "opt"
	case "table":
		kind = "view"
	case "steps":
		kind = "map"
	}
	if f.inWindow {
		kind = "sub" + kind
	}
	return f.name + "_" + kind + ".go"
}

// value is the Go name of what the file declares and the map places.
func (f feature) value() string {
	id := lowerCamel(f.name)
	switch f.kind {
	case "modal":
		return id + "ModalOpt" // the row; the pop-up itself is a type, idModal
	case "map":
		return id + "Page()"
	case "steps":
		return id + "Steps()"
	}
	return id + strings.ToUpper(f.kind[:1]) + f.kind[1:]
}

// source fills the kind's template.
func (f feature) source() (string, error) {
	plain := f // an element of a subpage is written like its plain kind
	if kind, ok := strings.CutPrefix(f.kind, "sub"); ok && f.kind != "subpage" {
		plain.kind = kind
	}
	raw, err := fs.ReadFile(templates.FS, plain.kind+".go.example")
	if err != nil {
		return "", fmt.Errorf("reading the %s template: %w", plain.kind, err)
	}
	plain.name = "my_feature" // as the templates call it
	src := strings.NewReplacer(
		`"example.com/yourapp/dashboard"`, f.dashboard,
		plain.value(), f.value(), // an element's value is named after its own kind
		"myFeature", lowerCamel(f.name), // other names: two files must not declare the same
		"my_feature", f.name,
		"My Feature", titleCase(f.name),
	).Replace(string(raw))
	if f.addons != "" {
		src = pkgNameRe.ReplaceAllString(src, "package "+f.addons)
	}
	out, err := format.Source([]byte(src)) // another import path may sort elsewhere
	if err != nil {
		return "", fmt.Errorf("the %s template: %w", plain.kind, err)
	}
	return string(out), nil
}

// placement says where the feature goes in the map, and how.
func (f feature) placement() string {
	v := f.value()
	if f.inWindow {
		return "in a panel inside its subpage's window: " + v
	}
	switch f.kind {
	case "subpage":
		return "in the Items of a panel, as a window: dashboard.Page{Row: " + v + ", Panels: ...}"
	case "subwidget":
		return "as a panel inside its subpage's window: {Widget: " + v + "}"
	case "subopt", "subview", "submodal":
		return "in a panel inside its subpage's window: " + v
	case "page":
		return "on its tab: Badge: " + lowerCamel(f.name) + "TabBadge, Session: " + lowerCamel(f.name) + "TabSession"
	case "widget":
		return "as a panel of a page: {Widget: " + v + "}"
	case "view", "table":
		return "in the Items of a panel: " + v + " (or in Map.Views, opened by its ID)"
	case "shortcut":
		return "in Map.Shortcuts: " + v
	case "hook":
		return "in Map.Hooks: " + v
	case "steps":
		return "in the Items of a panel, once its own Items have the steps: " + v
	case "map":
		return "in Map.Pages for a tab: " + v + "; or in a panel's Items for a window its Row opens"
	}
	return "in the Items of a panel: " + v
}

// subpageOf returns the subpage an element named name belongs to: the longest
// <subpage>_subpage.go in the addons directory whose subpage name, followed by
// "_", starts name. "" when there is none.
func subpageOf(addons, name string) string {
	entries, _ := os.ReadDir(addons)
	best := ""
	for _, e := range entries {
		sub, ok := strings.CutSuffix(e.Name(), "_subpage.go")
		if ok && strings.HasPrefix(name, sub+"_") && len(sub) > len(best) {
			best = sub
		}
	}
	return best
}

// lowerCamel turns my_feature into myFeature.
func lowerCamel(name string) string {
	t := strings.ReplaceAll(titleCase(name), " ", "")
	return strings.ToLower(t[:1]) + t[1:]
}

// titleCase turns my_feature, or my-app or my.app, into My Feature.
func titleCase(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("_-.", r) })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// findAddonsDir returns the addons directory: dir if given, else the only
// directory named addons under root.
func findAddonsDir(root, dir string) (string, error) {
	if dir != "" {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return "", fmt.Errorf("%s is not a directory", dir)
		}
		return dir, nil
	}
	found, err := addonsDirs(root)
	switch {
	case err != nil:
		return "", err
	case len(found) == 0:
		return "", fmt.Errorf("no directory named addons under %s: start a dashboard with dashygotui new app, or pass -dir", root)
	case len(found) > 1:
		return "", fmt.Errorf("several addons directories (%s); pass -dir", strings.Join(found, ", "))
	}
	return found[0], nil
}

// addonsDirs returns the directories named addons under root, sorted.
func addonsDirs(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != root && (d.Name() == ".git" || d.Name() == "vendor" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() && d.Name() == "addons" {
			found = append(found, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("looking for an addons directory: %w", err)
	}
	return found, nil // WalkDir goes in lexical order
}

// dashboardImport is how a file imports the dashboard package, given that package's own
// name. The file always calls it dashboard, as the templates, the starter and the
// documents do.
func dashboardImport(importPath, pkg string) string {
	if pkg == "dashboard" && path.Base(importPath) == pkg {
		return strconv.Quote(importPath)
	}
	return "dashboard " + strconv.Quote(importPath)
}

// errNoModule says that a directory is in no module.
var errNoModule = errors.New("no go.mod here or above")

// moduleOf returns the import path of the package in directory dir, and the text of
// the go.mod at or above it.
func moduleOf(dir string) (importPath, gomod string, err error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", "", fmt.Errorf("resolving %s: %w", dir, err)
	}
	for root := abs; ; root = filepath.Dir(root) {
		if b, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
			m := moduleRe.FindSubmatch(b)
			if m == nil {
				return "", "", fmt.Errorf("no module line in %s", filepath.Join(root, "go.mod"))
			}
			rel, err := filepath.Rel(root, abs)
			if err != nil {
				return "", "", fmt.Errorf("relating %s to its module: %w", abs, err)
			}
			return path.Join(strings.Trim(string(m[1]), "\"`"), filepath.ToSlash(rel)), string(b), nil
		}
		if filepath.Dir(root) == root {
			return "", "", errNoModule
		}
	}
}

// packageName is the package clause of the Go files in a directory, tests aside, ""
// when it has none.
func packageName(dir string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
			if m := pkgNameRe.FindSubmatch(b); m != nil {
				return string(m[1])
			}
		}
	}
	return ""
}
