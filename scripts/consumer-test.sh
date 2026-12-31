#!/usr/bin/env bash
# Consumer simulation: build a throw-away application on this working tree, the
# way a real application would use the library, and prove the guardrails work.
#
#   1. a copy of the demo app, depending on this tree through a replace directive
#   2. `dashygotui init`, then `dashygotui new` for every feature kind, each placed
#      in the map
#   3. the app must build and `dashygotui check` must pass
#   4. a deliberately bad feature per rule (A1..A9, A12, A13, A14, G1) must make `check`
#      fail with exactly that rule
#   5. a newcomer's whole way in, with the commands the README prints: an empty folder,
#      `new app`, its checks, then features added and placed in the map, and the checks again
#   6. the same application gets a service of its own and a setup of three steps, a setting it
#      keeps itself, a job and an option, with the code the cookbook prints, and the checks
#      again, with the test that docs/ADDONS.md prints
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT

cli="$scratch/dashygotui"
(cd "$root" && go build -o "$cli" ./cmd/dashygotui)

app="$scratch/app"
mkdir -p "$app"
cp -R "$root/examples/demo/." "$app/"
rm -f "$app"/*_test.go
find "$app" -name '*.go' -exec sed -i 's#github.com/CeeSmag/dashygotui/examples/demo#example.com/consumer#g' {} +
cat >"$app/go.mod" <<MOD
module example.com/consumer

go 1.27

require github.com/CeeSmag/dashygotui v0.4.0

tool github.com/CeeSmag/dashygotui/cmd/dashygotui

replace github.com/CeeSmag/dashygotui => $root
MOD
(cd "$app" && go mod tidy >/dev/null 2>"$scratch/err" || { cat "$scratch/err"; exit 1; })

# a git baseline, for `check -changed`
# (inside the scratch application: never in the real repository)
(cd "$app" && git init -q && git add -A && git -c user.name=t -c user.email=t@example.com commit -q -m base)

fail=0
step() { echo "ok    $1"; }
bad()  { echo "FAIL  $1"; fail=1; }

cd "$app"

# 2. init and new
"$cli" init >/dev/null
if grep -q 'go tool dashygotui rules' AGENTS.md && [ -f CLAUDE.md ] && [ -f GAPS.md ]; then step "init writes AGENTS.md, CLAUDE.md, GAPS.md"; else bad "init"; fi

# the Claude Code skill and hook
"$cli" init -claude >/dev/null
if [ -f .claude/skills/dashygotui/SKILL.md ] && grep -q 'go tool dashygotui check -q' .claude/settings.json && python3 -c 'import json;json.load(open(".claude/settings.json"))'; then step "init -claude writes a skill and a valid hook"; else bad "init -claude"; fi
if go tool dashygotui rules -list >/dev/null 2>"$scratch/err"; then step "the command init writes runs"; else bad "go tool dashygotui: $(cat "$scratch/err")"; fi

for kind in opt widget view page modal shortcut hook map; do
	if "$cli" new "$kind" scaffold >"$scratch/out" 2>"$scratch/err" && grep -q 'Place it in .*addons.go' "$scratch/out"; then
		step "new $kind says where it goes"
	else
		bad "new $kind: $(cat "$scratch/err" "$scratch/out")"
	fi
done
for kind in opt widget view page modal shortcut hook map; do
	python3 "$root/scripts/place-in-map.py" dashboard/addons/addons.go "$kind" scaffold
done
# a subpage and an element of it, named after it and placed inside its window
if "$cli" new subpage scaffold >/dev/null 2>"$scratch/err" && "$cli" new subopt scaffold_part >/dev/null 2>>"$scratch/err"; then
	step "new subpage and new subopt"
else
	bad "new subpage/subopt: $(cat "$scratch/err")"
fi
python3 "$root/scripts/place-in-map.py" dashboard/addons/addons.go subpage scaffold scaffoldPartSubopt
gofmt -w dashboard/addons/addons.go

# 3. the app builds and passes the check
if go build ./... 2>"$scratch/err"; then step "the application builds"; else bad "build: $(cat "$scratch/err")"; fi
if "$cli" check . >"$scratch/out" 2>&1; then step "check passes on the scaffolded application"; else bad "check: $(cat "$scratch/out")"; fi

# one-file rule: new feature files and their lines in the map
if "$cli" check -changed -strict . >"$scratch/out" 2>&1; then step "check -changed passes when features and the map changed"; else bad "check -changed: $(cat "$scratch/out")"; fi
# editing the foundation file while adding an addon is flagged
echo '// edited' >>dashboard/dashboard.go
if "$cli" check -changed -strict . >"$scratch/out" 2>&1; then bad "C1: edit of dashboard.go while adding addons passed -strict"; elif grep -q ': C1:' "$scratch/out"; then step "C1 is caught (-strict)"; else bad "C1: failed without reporting it: $(cat "$scratch/out")"; fi
if "$cli" check -changed . >"$scratch/out" 2>&1 && grep -q 'advice' "$scratch/out"; then step "C1 is advice without -strict"; else bad "C1 advice: $(cat "$scratch/out")"; fi
git checkout -q -- dashboard/dashboard.go

# 4. each rule must trip on its own bad addon
dir=dashboard/addons
expect() { # rule, description, then files written by the caller
	local rule="$1"
	if "$cli" check . >"$scratch/out" 2>&1; then
		bad "$rule: check passed but should have failed"
	elif grep -q ": $rule:" "$scratch/out"; then
		step "$rule is caught"
	else
		bad "$rule: check failed without reporting it: $(cat "$scratch/out")"
	fi
}
reset() { rm -f "$dir"/bad*_opt.go "$dir"/helpers.go "$dir"/../bad_gap.go; }

printf 'package addons\n' >"$dir/helpers.go";                                                              expect A1; reset
printf 'package addons\nfunc helperX() int { return 1 }\n' >"$dir/bad_a_opt.go"
printf 'package addons\nfunc helperY() int { return helperX() }\n' >"$dir/bad_b_opt.go";                    expect A2; reset
# A2: from the dashboard package a feature uses only types
printf 'package addons\nimport "example.com/consumer/dashboard"\nfunc badLen() int { return dashboard.Logs.Len() }\n' >"$dir/bad_opt.go"; expect A2; reset
printf 'package addons\nvar counter int\n' >"$dir/bad_opt.go";                                             expect A3; reset
printf 'package addons\nimport "example.com/consumer/dashboard"\nvar Bad = dashboard.Option{}\n' >"$dir/bad_opt.go"; expect A3; reset
printf 'package addons\nimport "time"\nfunc init() { time.Sleep(1) }\n' >"$dir/bad_opt.go";                expect A4; reset
printf 'package addons\nvar _ = "#38BDF8"\n' >"$dir/bad_opt.go";                                           expect A5; reset
printf 'package addons\nvar _ = "done ✓"\n' >"$dir/bad_opt.go";                                            expect A6; reset
printf 'package addons\nimport tea "charm.land/bubbletea/v2"\nvar _ = tea.Quit\n' >"$dir/bad_opt.go";      expect A7; reset
printf 'package addons\nimport "github.com/CeeSmag/dashygotui/modal"\ntype m struct{ modal.Edit[int] }\n' >"$dir/bad_opt.go"; expect A8; reset
cat >"$dir/bad_opt.go" <<'GO'
package addons

import (
	tea "charm.land/bubbletea/v2"

	"example.com/consumer/dashboard"
)

var badOpt = dashboard.Option{Label: "Bad",
	Run: func(c *dashboard.Ctx) tea.Cmd { c.Flash("x"); return nil }}
GO
expect A9; reset
# A13: a feature that is not placed in the map
printf 'package addons\nimport "example.com/consumer/dashboard"\nvar lateOpt = dashboard.Option{Label: "Late", Do: func(*dashboard.Ctx) {}}\n' >"$dir/bad_opt.go"; expect A13; reset
printf 'package addons\nfunc init() {}\n' >"$dir/bad_opt.go";                                            expect A12; reset
# A14: an element of a subpage with no subpage of its name
printf 'package addons\nimport "example.com/consumer/dashboard"\nvar nopeXSubopt = dashboard.Option{Label: "X", Do: func(*dashboard.Ctx) {}}\n' >"$dir/nope_x_subopt.go"; expect A14; rm -f "$dir/nope_x_subopt.go"
printf 'package dashboard\n// dashygotui:gap\nfunc badGap() {}\n' >dashboard/bad_gap.go;                    expect G1; rm -f dashboard/bad_gap.go
# the original problem: a wrapper around a library modal in the dashboard package, not in an addon
printf 'package dashboard\nimport "github.com/CeeSmag/dashygotui/modal"\ntype SettingEdit struct{ *modal.Edit[State] }\n' >dashboard/bad_wrap.go; expect A8; rm -f dashboard/bad_wrap.go

# the escape hatch works and is reported
printf 'package addons\nimport "time"\nfunc pause() {\n\ttime.Sleep(1) //dashygotui:allow A4 a pause the demo needs\n}\n' >"$dir/bad_opt.go"
if "$cli" check . >"$scratch/out" 2>&1 && grep -q "a pause the demo needs" "$scratch/out"; then step "allow comment excuses and is listed"; else bad "allow: $(cat "$scratch/out")"; fi
reset

# 5. the whole way in. `go run <library>@latest` needs a module proxy that has the library:
# one in the scratch directory serves this tree, and the modules it needs come from the
# download cache, or else from the usual proxy.
python3 - "$root" "$scratch/proxy" <<'PY'
import os, subprocess, sys, zipfile
root, proxy = sys.argv[1:]
module, version = "github.com/CeeSmag/dashygotui", "v0.999.0"
out = os.path.join(proxy, "github.com/!cee!smag/dashygotui/@v")
os.makedirs(out)
ls = ["git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard"]
files = sorted(set(subprocess.run(ls, capture_output=True, check=True, text=True).stdout.split("\0")))
with zipfile.ZipFile(os.path.join(out, version + ".zip"), "w", zipfile.ZIP_DEFLATED) as z:
    for f in files:
        if os.path.isfile(os.path.join(root, f)):
            z.write(os.path.join(root, f), f"{module}@{version}/{f}")
for name, text in {
    version + ".mod": open(os.path.join(root, "go.mod")).read(),
    version + ".info": '{"Version": "%s"}' % version,
    "list": version + "\n",
}.items():
    open(os.path.join(out, name), "w").write(text)
PY
GOPROXY="file://$scratch/proxy,file://$(go env GOMODCACHE)/cache/download,$(go env GOPROXY)"
export GOPROXY GOSUMDB=off GOWORK=off GOMODCACHE="$scratch/modules"
# writable, so that the trap can delete the modules; trimpath, so that they are compiled once
export GOFLAGS="${GOFLAGS:-} -modcacherw -trimpath"

mkdir "$scratch/statusboard"
cd "$scratch/statusboard"
readme() { # run a command that the README prints
	if ! grep -qF -- "$1" "$root/README.md"; then
		bad "the README does not print: $1"
	elif bash -c "$1" >"$scratch/out" 2>&1; then
		step "$1"
	else
		bad "$1: $(cat "$scratch/out")"
	fi
}
holds() { # the application is whole: it builds, and passes what the README runs before a commit
	if go build ./... 2>"$scratch/err" && [ -z "$(gofmt -l .)" ]; then step "$1 builds"; else bad "$1: $(gofmt -l .) $(cat "$scratch/err")"; fi
	readme "go tool dashygotui check && go test ./..."
}
readme "go run github.com/CeeSmag/dashygotui/cmd/dashygotui@latest new app"
holds "the new application"
git init -q && git add -A && git -c user.name=t -c user.email=t@example.com commit -q -m base
for feature in "opt restart" "job backup" "setting notify" "widget network" "view history" "subpage tools"; do
	readme "go tool dashygotui new $feature"
	# shellcheck disable=SC2086 # the kind and the name
	python3 "$root/scripts/place-in-map.py" dashboard/addons/addons.go $feature
done
gofmt -w dashboard/addons/addons.go
holds "the application with six more features"
if go tool dashygotui check -changed -strict >"$scratch/out" 2>&1 && go mod tidy -diff >>"$scratch/out" 2>&1; then
	step "the features changed nothing but the map, and go.mod is tidy"
else
	bad "after the features: $(cat "$scratch/out")"
fi

# 6. a service and a setup, as the documents have them
sample() { # <first words of a sample in the cookbook or the guide> <file to write> <import>...
	local words="$1" file="$2"
	shift 2
	{
		echo "package $(basename "$(dirname "$file")")"
		printf 'import %s\n' "$@"
		awk -v words="$words" '/^```/ { on = 0 } on { print } index($0, words) == 1 { on = 1; found = 1 } END { exit !found }' "$root/docs/COOKBOOK.md" "$root/docs/ADDONS.md"
	} >"$file" || bad "the documents have no sample that begins: $words"
	gofmt -w "$file" || bad "$file"
}
lib="github.com/CeeSmag/dashygotui"
sed -n '/^\/\/ Short names/,$p' dashboard/dashboard.go >"$scratch/names"
sample "// dashboard/dashboard.go: the service" dashboard/dashboard.go '"context"' "\"$lib\"" "\"$lib/stdaddons\"" "\"$lib/steps\"" '"statusboard/server"'
cat "$scratch/names" >>dashboard/dashboard.go
sample "// dashboard/setup.go: " dashboard/setup.go '"context"' '"os/exec"' "\"$lib\""
mkdir server
cat >server/server.go <<'GO'
// Package server stands for what an application controls.
package server

import (
	"context"
	"sync"
)

// Info is how the server stands.
type Info struct{ Name, Tools, Address string }

// Server is a server that is only made up.
type Server struct {
	mu  sync.Mutex
	now Info
}

func (s *Server) Read(context.Context) (Info, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now, nil
}

func (s *Server) change(fn func(*Info)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.now)
	return nil
}

func (s *Server) SetName(_ context.Context, name string) error {
	return s.change(func(now *Info) { now.Name = name })
}

func (s *Server) InstallTools(context.Context) error {
	return s.change(func(now *Info) { now.Tools = "2.4" })
}

func (s *Server) Start(context.Context) (string, error) {
	return "The server runs.", s.change(func(now *Info) { now.Address = "http://attic.home" })
}
GO
sed -i 's#"statusboard/dashboard"#"statusboard/dashboard"\n\t"statusboard/server"#; s#Run(ctx, #&\&server.Server{}, #' main.go
cat >dashboard/dashboard_test.go <<'GO'
package dashboard_test

import (
	"testing"

	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/store"

	"statusboard/dashboard"
	"statusboard/dashboard/addons"
	"statusboard/server"
)

func TestAudit(t *testing.T) {
	dashtest.Audit(t, dashboard.Config(&server.Server{}, store.NewMemory(), addons.Map()))
}

func TestTheStateHasItsServerAtOnce(t *testing.T) {
	if dashboard.Config(&server.Server{}, store.NewMemory(), addons.Map()).Initial.Server == nil {
		t.Error("the state has no server before the first poll")
	}
}
GO
# the starter's own setting and widget go: the state is another one now
rm dashboard/addons/name_opt.go dashboard/addons/process_widget.go
sed -i '/nameSetting,/d; /processWidget/d' dashboard/addons/addons.go
sample "// dashboard/setup_test.go: " dashboard/setup_test.go '"testing"' '"time"' "\"$lib/dashtest\"" "\"$lib/store\"" '"statusboard/dashboard"' '"statusboard/dashboard/addons"' '"statusboard/server"'
sed -i '1s/.*/package dashboard_test/' dashboard/setup_test.go # the map imports the dashboard
for feature in "setting name" "job tools" "opt start" "steps setup" "opt setup" "opt menu_start"; do
	# shellcheck disable=SC2086 # the kind and the name
	go tool dashygotui new $feature >"$scratch/out" 2>&1 || bad "new $feature: $(cat "$scratch/out")"
done
sample "// name_opt.go: " dashboard/addons/name_opt.go '"context"' "\"$lib\"" "\"$lib/stdaddons\"" '"statusboard/dashboard"'
sample "// tools_opt.go: " dashboard/addons/tools_opt.go '"context"' "\"$lib\"" '"statusboard/dashboard"'
sample "// start_opt.go: " dashboard/addons/start_opt.go 'tea "charm.land/bubbletea/v2"' "\"$lib\"" '"statusboard/dashboard"'
sample "// menu_start_opt.go" dashboard/addons/menu_start_opt.go 'tea "charm.land/bubbletea/v2"' "\"$lib\"" '"statusboard/dashboard"'
sample "// setup_opt.go: " dashboard/addons/setup_opt.go '"statusboard/dashboard"'
sample "// setup_map.go: " dashboard/addons/setup_map.go '"statusboard/dashboard"'
python3 "$root/scripts/place-in-map.py" dashboard/addons/addons.go map setup
python3 "$root/scripts/place-in-map.py" dashboard/addons/addons.go opt menuStart
gofmt -w dashboard main.go
holds "the application with a service and a setup"

exit "$fail"
