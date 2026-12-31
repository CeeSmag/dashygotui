package dashygotui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/dashtest"
	"github.com/CeeSmag/dashygotui/internal/collect"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/stdaddons"
	"github.com/CeeSmag/dashygotui/text"
)

var bodyLine = regexp.MustCompile(`line-(\d{4})`)

// onScreen is the numbers of the first and the last line of a body on screen, and how many
// there are.
func onScreen(t *testing.T, d *dashtest.Driver) (first, last, n int) {
	t.Helper()
	for _, m := range bodyLine.FindAllStringSubmatch(d.Screen(), -1) {
		var line int
		if _, err := fmt.Sscanf(m[1], "%d", &line); err != nil {
			t.Fatal(err)
		}
		if n++; n == 1 {
			first = line
		} else if line != last+1 {
			t.Fatalf("line %d comes after line %d:\n%s", line, last, d.Screen())
		}
		last = line
	}
	return first, last, n
}

func TestAScrollingViewAtEverySize(t *testing.T) {
	rebound := dashygotui.KeyMap{Up: bind("w"), Down: bind("s"), PageUp: bind("a"), PageDown: bind("d"), Home: bind("0"), End: bind("9")}
	i := 0
	for _, size := range [][2]int{{40, 10}, {60, 20}, {80, 24}, {200, 60}} {
		for _, total := range []int{0, 1, 200, 5000} {
			if total == 5000 && size[0] != 80 {
				continue // building so many takes long: one size is enough
			}
			for _, framed := range []bool{false, true} {
				for _, tail := range []bool{false, true} {
					i++
					c, glyphs, keys := collect.New[state](), dashygotui.GlyphsUnicode, strings.Fields("up down pgup pgdown home end")
					widths := map[int]bool{}
					c.Add(dashygotui.Shortcut[state]{Key: "v", Opens: "view"}, dashygotui.View[state]{ID: "view", Title: "List", Scroll: true, Tail: tail, Framed: framed,
						Body: func(_ *ctx, size dashygotui.Size) []string {
							widths[size.Cols] = true
							return numberedLines("line", 1, total)
						}})
					cfg := baseConfig(c)
					if i%2 == 0 {
						glyphs = dashygotui.GlyphsTTY
					}
					if i%3 == 0 {
						cfg.Keys, keys = rebound, strings.Fields("w s a d 0 9")
					}
					cfg.Glyphs = glyphs
					t.Run(fmt.Sprintf("%dx%d/%d/framed %v/tail %v/%v", size[0], size[1], total, framed, tail, glyphs), func(t *testing.T) {
						d := dashtest.New(t, cfg, size[0], size[1])
						d.Press("v")
						_, _, room := onScreen(t, d)
						up, down, pgup, pgdown, home, end := keys[0], keys[1], keys[2], keys[3], keys[4], keys[5]
						at := func(key string, first int) {
							t.Helper()
							d.Press(key)
							a, b, n := onScreen(t, d)
							if a != first || n != room {
								t.Fatalf("%s leads to the lines %d to %d, want %d to %d:\n%s", key, a, b, first, first+room-1, d.Screen())
							}
							if framed {
								d.RequireContains(fmt.Sprintf("┘ rows %d-%d of %d └─", a, b, total))
							}
							for i, line := range strings.Split(d.Raw(), "\n") {
								if text.Width(line) != size[0] {
									t.Fatalf("row %d is %d wide", i, text.Width(line))
								}
							}
							mark := map[dashygotui.GlyphMode]string{dashygotui.GlyphsUnicode: "■\n", dashygotui.GlyphsTTY: "#\n"}[glyphs]
							if !strings.Contains(d.Screen(), mark) {
								t.Fatalf("there is no scroll bar:\n%s", d.Screen())
							}
						}
						if room == total { // all of it is on screen
							d.Press(keys...)
							d.RequireAbsent("rows ", " of ")
							if _, _, n := onScreen(t, d); n != total {
								t.Errorf("%d lines are on screen, want %d", n, total)
							}
							return
						}
						most := total - room + 1
						at(end, most)
						at(down, most)
						at(up, most-1)
						at(pgdown, most)
						at(home, 1)
						at(up, 1)
						at(down, 2)
						at(home, 1)
						at(pgdown, room) // the last line of one page is the first of the next
						at(pgdown, 2*room-1)
						at(pgup, room)
						at(pgup, 1)
						at(pgup, 1)
						if (len(widths) == 1) != framed { // only without a panel the bar needs a column
							t.Errorf("Body was asked for the widths %v", widths)
						}
					})
				}
			}
		}
	}
}

// The position stays on screen where there is little room, and cuts the subtitle short.
func TestThePositionComesBeforeALongSubtitle(t *testing.T) {
	f := newFixture(t)
	f.reg.Add(dashygotui.Shortcut[state]{Key: "v", Opens: "view"}, dashygotui.View[state]{ID: "view", Title: "List", Scroll: true,
		Panel: &dashygotui.ViewPanel[state]{Subtitle: "everything that has happened since the start"},
		Body:  func(*ctx, dashygotui.Size) []string { return numberedLines("line", 1, 100) }})
	d := f.driver(120, 24)
	d.Press("v")
	d.RequireContains("┘ everything that has happened since the start └", "┘ rows 1-20 of 100 └")
	d.Resize(72, 24)
	d.RequireContains("┘ everything that has happened since the start └", "┘ 1-20 of 100 └")
	d.Resize(50, 24)
	d.RequireContains("┘ everything that has happe… └", "┘ 1-20 of 100 └")
}

// longModal is a pop-up of the application's that scrolls and does not say how far a page is.
type longModal struct{ stubModal }

func (*longModal) ScrollMax(*ctx, dashygotui.Size) int { return 100 }

// PgDn goes a page in a Notice, whatever pop-up was on screen before it. One of the
// application's goes by five rows, as it always did.
func TestHowFarAPageGoesInAPopUp(t *testing.T) {
	f := newFixture(t)
	var c *ctx
	own := &longModal{}
	f.reg.Add(dashygotui.Shortcut[state]{Key: "v", Run: func(cc *ctx) tea.Cmd {
		c = cc
		c.OpenModal(own)
		return nil
	}})
	d := f.driver(80, 24)
	d.Press("v", "pgdown", "pgdown", "pgup", "pgdown")
	if got := c.ModalScroll(); got != 10 {
		t.Errorf("scrolled by %d, want 10", got)
	}
	c.PushModal(&modal.Notice[state]{Title: "Notice", Lines: numberedLines("line", 1, 90)})
	d.Press("pgdown")
	if first, last, _ := onScreen(t, d); first != 20 || last != 39 {
		t.Errorf("a page of the notice leads to the lines %d to %d, want 20 to 39", first, last)
	}
	d.Press("esc", "pgdown")
	if got := c.ModalScroll(); got != 15 {
		t.Errorf("back in the pop-up beneath it is scrolled by %d, want 15", got)
	}
}

// BenchmarkLongList is what a frame costs, and a key with its frame, with a few entries and
// with 5,000 of them. A letter is two keys, each with its frame.
func BenchmarkLongList(b *testing.B) {
	texts := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("Entry %d: a place to keep the second copy", i)
		}
		return out
	}
	lists := map[string]func(n int) dashygotui.Addon[state]{
		"choice": func(n int) dashygotui.Addon[state] {
			items := make([]modal.Item, n)
			for i, s := range texts(n) {
				items[i] = modal.Item{Label: fmt.Sprintf("Entry %d", i), Detail: s}
			}
			return dashygotui.Shortcut[state]{Key: "v", Modal: func(*ctx) dashygotui.Modal[state] { return &modal.Choice[state]{Title: "List", Items: items} }}
		},
		"notice": func(n int) dashygotui.Addon[state] {
			lines := texts(n)
			return dashygotui.Shortcut[state]{Key: "v", Modal: func(*ctx) dashygotui.Modal[state] {
				return &modal.Notice[state]{Title: "List", Content: func(*ctx, int) (string, string, []string) { return "List", "", lines }}
			}}
		},
		"view": func(n int) dashygotui.Addon[state] {
			lines := texts(n)
			return dashygotui.View[state]{ID: "view", Title: "List", Scroll: true, Framed: true,
				Body: func(*ctx, dashygotui.Size) []string { return lines }}
		},
		"folders": func(n int) dashygotui.Addon[state] {
			root := b.TempDir()
			for i := range n {
				if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("folder-%04d", i)), 0o755); err != nil {
					b.Fatal(err)
				}
			}
			return stdaddons.DirBrowser[state]{Label: "List", ID: "view", Start: func(*ctx) string { return root }}
		},
	}
	for _, name := range []string{"choice", "notice", "view", "folders"} {
		for _, n := range []int{20, 5000} {
			reg := collect.New[state]()
			reg.Add(lists[name](n))
			if name == "view" || name == "folders" {
				reg.Add(dashygotui.Shortcut[state]{Key: "v", Opens: "view"})
			}
			d := dashtest.New(b, baseConfig(reg), 100, 30)
			d.Press("v")
			b.Run(fmt.Sprintf("%s/%d/frame", name, n), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					d.Raw()
				}
			})
			b.Run(fmt.Sprintf("%s/%d/key", name, n), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					d.Press("down")
					d.Raw()
				}
			})
			if name != "choice" {
				continue
			}
			d.Type("/entry 4 copy")
			b.Run(fmt.Sprintf("%s/%d/frame while finding", name, n), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					d.Raw()
				}
			})
			b.Run(fmt.Sprintf("%s/%d/letter", name, n), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					d.Press("backspace")
					d.Raw()
					d.Press("y")
					d.Raw()
				}
			})
		}
	}
}
