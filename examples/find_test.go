package examples_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	showcase "github.com/CeeSmag/dashygotui/examples/showcase/dashboard"
	showcaseaddons "github.com/CeeSmag/dashygotui/examples/showcase/dashboard/addons"
	"github.com/CeeSmag/dashygotui/examples/starter/dashboard"
	"github.com/CeeSmag/dashygotui/examples/starter/dashboard/addons"
	"github.com/CeeSmag/dashygotui/store"
	"github.com/CeeSmag/dashygotui/text"
)

// The search, the help and a page that scrolls each count the panels of a page. When one of them
// counts otherwise, the user lands on another row than the one they have chosen.
func TestFindGoesToEveryRow(t *testing.T) {
	t.Run("showcase", func(t *testing.T) { goEverywhere(t, showcase.Config(showcase.Options{Map: showcaseaddons.Map()})) })
	t.Run("starter", func(t *testing.T) { goEverywhere(t, dashboard.Config(store.NewMemory(), addons.Map())) })
	t.Run("12 panels", func(t *testing.T) { goEverywhere(t, twelvePanels()) })
}

// twelvePanels is a page and a window with panels of all kinds, one of them longer than any
// terminal here.
func twelvePanels() dashygotui.Config[int] {
	panels := func(name string) (out []dashygotui.Panel[int]) {
		for i, rows := range []int{0, 1, 20, 0, 3, 3, 0, 1, 20, 0, 3, 1} {
			p := dashygotui.Panel[int]{Title: fmt.Sprintf("%d. %s", i, name)}
			if rows == 0 {
				p.Widget.Render = func(*dashygotui.Context[int], dashygotui.Size) []string { return []string{"to read"} }
			}
			for j := range rows {
				p.Items = append(p.Items, dashygotui.Option[int]{Label: fmt.Sprintf("%d-%d %s", i, j, name), Help: "What it is for.", Do: func(*dashygotui.Context[int]) {}})
			}
			out = append(out, p)
		}
		return out
	}
	window := dashygotui.Page[int]{Title: "Window", Panels: panels("Inner")}
	pages := []dashygotui.Page[int]{{Title: "First", Panels: panels("Outer")}, {Title: "Last", Panels: []dashygotui.Panel[int]{{Title: "Windows", Items: []dashygotui.Addon[int]{window}}}}}
	return dashygotui.Config[int]{Title: "Large", Map: dashygotui.Map[int]{Pages: pages}}
}

// highlighted is a row with the cursor: its number, if it has one, its name, and in the box of the
// search its place.
var highlighted = regexp.MustCompile(`❯ (?: |\S )?(\[\d+\])? *(\S.*?)(?:  +(\S.*?))? *[│■]`)

func goEverywhere[S any](t *testing.T, cfg dashygotui.Config[S]) {
	t.Parallel()
	board, err := dashygotui.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	const cols, rows = 120, 24 // where the box says all in full
	d := dashtest.New(t, cfg, cols, rows)
	cursor := func() []string { // in the box, which is in the middle
		cols, _ := d.Size()
		w, box := min(76, cols-4), ""
		for _, l := range d.Lines() {
			if l = text.Slice(l, (cols-w)/2, (cols+w)/2); box != "" || strings.Contains(l, "┐ Find ┌") {
				box += l + "\n"
			}
		}
		box, _, _ = strings.Cut(box, "Esc closes")
		if m := highlighted.FindStringSubmatch(box); m != nil {
			return m[1:]
		}
		return []string{"", "", ""}
	}
	var all [][]string // what the search lists: number, name, place
	d.Press("/", "home")
	for first := cursor(); len(all) == 0 || strings.Join(cursor(), "|") != strings.Join(first, "|"); d.Press("down") {
		all = append(all, cursor())
	}
	for _, o := range board.Outline().Options { // which knows nothing of the search
		if i := slices.IndexFunc(all, func(e []string) bool {
			return e[0] == fmt.Sprintf("[%d]", o.Number) && strings.HasPrefix(e[1], o.Label)
		}); i < 0 {
			t.Errorf("[%d] %s is not listed", o.Number, o.Label)
		}
	}
	d.Press("esc")
	for _, size := range [][2]int{{40, 10}, {80, 24}, {150, 50}} {
		went := 0
		for _, e := range all {
			number, name, place := e[0], e[1], e[2]
			label, _, _ := strings.Cut(name, " (")
			d.Resize(cols, rows)
			d.Press("/")
			d.Type(label)
			for n := 0; strings.Join(cursor(), "|") != strings.Join(e, "|"); n++ {
				if d.Press("down"); n > len(all) {
					t.Fatalf("%q is not found by its name", e)
				}
			}
			d.Resize(size[0], size[1])
			some := string([]rune(name)[:min(len([]rune(name)), 4)]) // the rest may be cut off
			if now := cursor(); now[0] != number || !strings.HasPrefix(now[1], some) {
				if d.Press("esc"); number != "" {
					t.Fatalf("%dx%d: %q cannot be gone to", size[0], size[1], e)
				}
				continue // its page shows its Fallback here
			}
			went++
			d.Press("enter")
			d.Advance(time.Second)
			if number == "" {
				title := "┐ " + some // of a panel
				switch place {
				case "page":
					title = "[● " + name
					d.Resize(cols, rows)
				case "screen":
					title = " │ " + some
				}
				if !d.Contains(title) {
					t.Fatalf("%dx%d: %q is not on screen:\n%s", size[0], size[1], e, d.Screen())
				}
				continue
			}
			m := slices.DeleteFunc(highlighted.FindAllStringSubmatch(d.Screen(), -1), func(m []string) bool { return m[1] == "" })
			if len(m) != 1 || m[0][1] != number || !strings.HasPrefix(m[0][2], some) {
				t.Fatalf("%dx%d: went to %q, not to %q:\n%s", size[0], size[1], m, e, d.Screen())
			}
			d.Resize(cols, rows)
			if tab, _, _ := strings.Cut(place, " > "); !strings.HasPrefix(place, "[") && !d.Contains("[● "+tab) {
				t.Fatalf("%q is on another page:\n%s", e, d.Screen())
			}
		}
		t.Logf("%dx%d: %d of %d", size[0], size[1], went, len(all))
	}
}
