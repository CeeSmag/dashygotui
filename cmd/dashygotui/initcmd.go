package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// toolPath is this command's package, as go.mod's tool directive names it.
const toolPath = "github.com/CeeSmag/dashygotui/cmd/dashygotui"

// toolCommand runs this command at the version go.mod requires. It needs the tool
// directive; without it init writes "go run" with the version pinned.
const toolCommand = "go tool dashygotui"

var versionRe = regexp.MustCompile(`(?m)github\.com/CeeSmag/dashygotui\s+(v\S+)`)

// The two forms of the command, where a file runs it: a subcommand follows. A
// sentence that only names the command is the user's own.
var (
	pinnedRe = regexp.MustCompile(`go run github\.com/CeeSmag/dashygotui/cmd/dashygotui@[0-9A-Za-z][0-9A-Za-z._+/-]*([ \t]+(?:rules|check|new|init)\b)`)
	toolRe   = regexp.MustCompile(`go tool dashygotui([ \t]+(?:rules|check|new|init)\b)`)
)

// agentsText is the file that tells a person or an AI agent how to work on the
// application. %[1]s is the dashygotui command, %[2]s the kinds `new` takes.
const agentsText = `# Working on this application

This application is built on the **dashygotui** library. Its design rules matter
more here than anywhere: the library does the work, the application stays small.

Before changing the dashboard, read the rules. They match the library version this
application uses:

    %[1]s rules

(topics: design, app-rules, cookbook; ` + "`rules -list`" + ` shows the checks.)

The short version:

1. **One feature, one file** in ` + "`addons/`" + `, placed by the map, ` + "`addons/addons.go`" + `.
   Add the file and its line in the map; edit nothing else. Start from
   ` + "`%[1]s new <%[2]s> <name>`" + `, which
   prints where the line goes.
   A feature file uses nothing of the application but the dashboard package's types:
   what the application knows and does is reached through ` + "`State`" + `.
2. **Use the short forms** from the cookbook (` + "`Opens`, `Do`, `Row`, `stdaddons.Toggle`" + `...).
   If an addon is long, something is missing from the library.
3. **If the library cannot do it, stop and record a gap** in GAPS.md. Do not wrap,
   copy or fork library code, and do not override a default to get around a limit.
   A workaround that cannot wait is marked ` + "`// dashygotui:gap <where it is recorded>`" + `.
4. **Do only what was asked.** Smallest diff; no files created, renamed or deleted
   that were not requested.
5. **Run the checks before declaring a task done:**

       %[1]s check -changed
       go test ./...

   A deliberate exception is ` + "`//dashygotui:allow <rule> <reason>`" + ` on the line.
6. Commit or push only when asked.
`

const gapsText = `# Gaps

Things this application needed that the dashygotui library does not provide yet.
Each is also a candidate issue for the library (use its gap template). Mark the
workaround in code with ` + "`// dashygotui:gap GAPS.md#<heading>`" + `, and delete both when
a release closes the gap.

Template for an entry:

## <short name>

- **Needed:** what the application tried to do.
- **Did instead:** the workaround, and where it is (file).
- **Shortest API that would have avoided it:** ...
- **Would a second application use it?** ...

(No gaps recorded yet.)
`

// setup is one run of init.
type setup struct {
	cmd   string           // the command the files tell people and agents to run
	stale []*regexp.Regexp // the forms that become cmd in a file that exists
	force bool             // overwrite files that exist

	stdout, stderr io.Writer
}

func initCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("init", flag.ContinueOnError)
	fl.SetOutput(stderr)
	force := fl.Bool("force", false, "overwrite files that already exist")
	version := fl.String("version", "", "pin this dashygotui version in the instructions (default: \"go tool dashygotui\" when go.mod has the tool directive, else the version in go.mod)")
	claude := fl.Bool("claude", false, "also write a Claude Code skill (.claude/skills/dashygotui/SKILL.md) and a hook in .claude/settings.json that runs the check after every edit")
	if err := fl.Parse(args); err != nil {
		return exitUsage
	}
	gomod, noMod := os.ReadFile("go.mod") // without one there is no version and no directive
	directive := hasTool(string(gomod))
	v := *version
	if m := versionRe.FindSubmatch(gomod); v == "" && m != nil {
		v = string(m[1])
	}
	s := setup{stale: []*regexp.Regexp{pinnedRe, toolRe}, force: *force, stdout: stdout, stderr: stderr}
	switch {
	case directive && *version == "":
		s.cmd = toolCommand
	case v == "":
		// A guess: it must not replace a version somebody pinned, nor a "go tool" that
		// may work here, in a folder inside the module.
		v, s.stale = "latest", nil
		if noMod == nil {
			s.stale = []*regexp.Regexp{toolRe}
		}
		fmt.Fprintln(stderr, "dashygotui init: no dashygotui version in go.mod; pinning \"latest\" (run init again once go.mod requires a version)")
		fallthrough
	default:
		s.cmd = "go run " + toolPath + "@" + v
	}
	agents := fmt.Sprintf(agentsText, s.cmd, strings.Join(kinds(), "|"))

	files := []struct{ name, body string }{
		{"AGENTS.md", agents},
		{"CLAUDE.md", strings.Replace(agents, "# Working on this application", "# CLAUDE.md", 1)},
		{"GAPS.md", gapsText},
	}
	code := exitOK
	for _, f := range files {
		if c := s.write(f.name, f.body); c != exitOK {
			code = c
		}
	}
	if *claude {
		if c := s.claude(); c != exitOK {
			code = c
		}
	}
	if !directive {
		fmt.Fprintf(stdout, "\nTo have these files always match go.mod, run `go get -tool %s@%s` and then init again: it writes `%s`.\n", toolPath, v, toolCommand)
	}
	fmt.Fprintf(stdout, "\nAdd the check to your build, for example in a Makefile:\n\n  dashygotui-check:\n\t%s check\n", s.cmd)
	return code
}

// hasTool reports whether a go.mod has the tool directive for this command, on
// a line of its own or in a tool ( ... ) block.
func hasTool(gomod string) bool {
	block := "" // the directive whose block the line is in
	for line := range strings.Lines(gomod) {
		line, _, _ = strings.Cut(line, "//")
		words := strings.Fields(strings.ReplaceAll(line, "(", " ( "))
		switch {
		case len(words) == 0:
			continue
		case words[0] == ")":
			block = ""
			continue
		case block != "":
			words = append([]string{block}, words...)
		case len(words) == 2 && words[1] == "(":
			block = words[0]
			continue
		}
		if len(words) == 2 && words[0] == "tool" && strings.Trim(words[1], "\"`") == toolPath {
			return true
		}
	}
	return false
}

// write writes an instruction file. In one that exists it changes nothing but
// the command, where body has the command at all.
func (s setup) write(name, body string) int {
	verb := "wrote  "
	old, err := os.ReadFile(name)
	switch {
	case errors.Is(err, os.ErrNotExist), s.force:
	case err != nil:
		fmt.Fprintf(s.stderr, "dashygotui init: reading %s: %v\n", name, err)
		return exitUsage
	default:
		verb = "updated"
		if strings.Contains(body, s.cmd) {
			body = string(s.renew(old))
		} else {
			body = string(old)
		}
		if body == string(old) {
			fmt.Fprintf(s.stdout, "kept    %s (exists; -force overwrites)\n", name)
			return exitOK
		}
	}
	if err := writeFile(name, []byte(body)); err != nil {
		fmt.Fprintf(s.stderr, "dashygotui init: %s: %v\n", name, err)
		return exitUsage
	}
	fmt.Fprintf(s.stdout, "%s %s\n", verb, name)
	return exitOK
}

// renew puts the command in place of its stale forms.
func (s setup) renew(text []byte) []byte {
	with := []byte(strings.ReplaceAll(s.cmd, "$", "$$") + "${1}")
	for _, re := range s.stale {
		text = re.ReplaceAll(text, with)
	}
	return text
}

// writeFile writes a file, creating its directory if need be.
func writeFile(name string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil { //nolint:gosec // a project directory, readable by design
		return fmt.Errorf("creating directory: %w", err)
	}
	if err := os.WriteFile(name, body, 0o644); err != nil { //nolint:gosec // documentation and settings, readable by design
		return fmt.Errorf("writing: %w", err)
	}
	return nil
}

// skillText is the Claude Code skill: when to load the rules, and the loop.
const skillText = `---
name: dashygotui
description: Use when adding or changing anything on this application's dashboard (an option, widget, view, shortcut, pop-up or setting), or when something the dashboard library should provide seems to be missing. The application is built on dashygotui and its rules are strict.
---

# Working on a dashygotui application

1. Read the rules for the library version this application uses:

       %[1]s rules

2. Look in the cookbook part of that output for the shortest form. Most addons are a few
   lines (` + "`Opens`, `Do`, `Modal`, `Row`, `stdaddons.Toggle/Number/Pick/Text`, `stdaddons.Job`" + `).
3. Add **one new file** in ` + "`addons/`" + ` (` + "`%[1]s new <kind> <name>`" + ` writes a starter
   and says where it goes), then place it in the map, ` + "`addons/addons.go`" + `.
   Edit no other file. If another file really must change, say why in your reply.
4. An addon is an unexported top-level value. It uses the library and, from the
   dashboard package, only types (` + "`State`" + ` and its methods, ` + "`Ctx`" + `, ` + "`Option`" + `...).
   Keep its own state with ` + "`dashygotui.Local`" + `, never in a package-level variable.
5. If the library cannot do what is needed: **stop.** Do not wrap, copy or fork library code, and do not
   override a default to get around a limit. Record the gap in GAPS.md and tell the user.
6. Before saying you are done:

       %[1]s check -changed
       go test ./...
`

// hookCommand runs the check after an edit and hands the findings to the agent
// (exit status 2 reports a hook's stderr back).
func hookCommand(cmd string) string {
	return "sh -c '" + cmd + " check -q 1>&2 || exit 2'"
}

// claude writes the skill and merges the hook into .claude/settings.json,
// leaving everything else in that file alone.
func (s setup) claude() int {
	if code := s.write(filepath.Join(".claude", "skills", "dashygotui", "SKILL.md"), fmt.Sprintf(skillText, s.cmd)); code != exitOK {
		return code
	}
	settings := filepath.Join(".claude", "settings.json")
	done, err := s.mergeHook(settings)
	if err != nil {
		fmt.Fprintf(s.stderr, "dashygotui init: %s: %v\n", settings, err)
		return exitUsage
	}
	fmt.Fprintln(s.stdout, done)
	return exitOK
}

// mergeHook brings the command in the settings file's hooks up to date, and adds a
// PostToolUse hook running the check when there is none, creating the file if
// need be. It returns the line that says what it did. A file that is not a JSON
// object is an error and is never overwritten.
func (s setup) mergeHook(path string) (done string, err error) {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("reading: %w", err)
	}
	raw := s.renewHooks(old)
	doc := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return "", fmt.Errorf("not a JSON object, left alone: %w", err)
		}
		if doc == nil { // the file says null
			return "", errors.New("not a JSON object, left alone")
		}
	}

	hooks, _ := doc["hooks"].(map[string]any)
	if hooks == nil {
		if _, exists := doc["hooks"]; exists {
			return "", errors.New(`"hooks" is not an object, left alone`)
		}
		hooks = map[string]any{}
	}
	post, _ := hooks["PostToolUse"].([]any)
	if _, exists := hooks["PostToolUse"]; exists && post == nil {
		return "", errors.New(`"hooks.PostToolUse" is not a list, left alone`)
	}
	if slices.ContainsFunc(post, runsThisCommand) {
		if bytes.Equal(raw, old) {
			return "kept    " + path + " (the hook is already there)", nil
		}
		return "updated " + path, writeFile(path, raw)
	}
	post = append(post, map[string]any{
		"matcher": "Edit|Write|MultiEdit",
		"hooks":   []any{map[string]any{"type": "command", "command": hookCommand(s.cmd)}},
	})
	hooks["PostToolUse"] = post
	doc["hooks"] = hooks

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep ">" and "&" readable in the command
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return "", fmt.Errorf("encoding: %w", err)
	}
	return "wrote   " + path + " (a hook that runs the check after every edit)", writeFile(path, buf.Bytes())
}

// runsThisCommand reports whether a hook of the settings file runs this command, in
// any form init has written it.
func runsThisCommand(hook any) bool {
	b, err := json.Marshal(hook)
	return err == nil && (bytes.Contains(b, []byte("cmd/dashygotui")) || bytes.Contains(b, []byte(toolCommand)))
}

// renewHooks is renew for the "hooks" of a settings file and nothing else in it. It
// edits the text, because decoding and encoding the file would reorder and reformat
// what the user wrote. What is not a JSON object is returned as it is.
func (s setup) renewHooks(raw []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return raw
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return raw
		}
		start := dec.InputOffset()
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return raw
		}
		if key == "hooks" {
			end := dec.InputOffset()
			return slices.Concat(raw[:start], s.renew(raw[start:end]), raw[end:])
		}
	}
	return raw
}
