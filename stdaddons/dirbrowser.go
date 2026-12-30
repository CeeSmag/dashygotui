package stdaddons

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeeSmag/dashygotui"
	"github.com/CeeSmag/dashygotui/browse"
	"github.com/CeeSmag/dashygotui/internal/pasted"
	"github.com/CeeSmag/dashygotui/modal"
	"github.com/CeeSmag/dashygotui/panel"
	"github.com/CeeSmag/dashygotui/text"
	"github.com/CeeSmag/dashygotui/theme"
)

// DirBrowser is a full-screen directory picker and the row that opens it. Place
// it in a panel's Items in the map:
//
//	stdaddons.DirBrowser[dashboard.State]{
//		Label: "Choose Folder",
//		Start: func(c *dashboard.Ctx) string { return c.State().Home },
//		OnSelect: func(c *dashboard.Ctx, path string) tea.Cmd {
//			return c.RunTask("folder", "Saving...", func(ctx context.Context) (string, error) {
//				return c.State().SetFolder(ctx, path)
//			})
//		},
//	}
//
// The view starts at Start (or the user home), lists directories with item count,
// size and modified time in a left panel (~75%), with key hints on the right
// (~25%). Enter opens, Space selects the highlighted directory, Ctrl+B goes to
// the parent, Ctrl+H toggles dot-directories, letter and digit keys jump, Ctrl+D
// creates a directory, and q closes the view, whatever the dashboard's keys are
// bound to. A Quit or Back key of your own closes it too, unless the browser uses
// that key itself: a letter jumps, Backspace goes to the parent. Dot-directories
// are hidden by default.
//
// Space may also be the key that opened the view. So that tapping it twice or
// holding it down does not select a directory the user has not looked at, Space
// does nothing until another key is pressed in the view or it has been left alone
// for a second.
//
// Ctrl+S opens a one-line search bar above both panels. While searching, letters,
// digits and Space type, and the arrow keys (or Ctrl+P and Ctrl+N) move. Ctrl+S
// again leaves search and keeps the filter, so Space can select; Esc clears it.
// Ctrl+Enter selects in both modes, but only in a terminal that tells it from
// Enter.
//
// A directory is listed at once. Its items and sizes show "..." until they have
// been counted in the background, the directories on screen first; opening another
// directory or closing the view stops the counting. A count that would take too
// long is cut off and marked: "10000+".
type DirBrowser[S any] struct {
	// Label is the row text. Required.
	Label string
	// Title is the view title. It defaults to Label.
	Title string
	// ID names the view for Opens, and with it the row, as [dashygotui.Option.ID]
	// does. It defaults to "stdaddons.dirbrowser"; a second DirBrowser needs one.
	ID string
	// Badge, Status and Help are those of the row, as on [dashygotui.Option]: Status
	// says how the choice stands, such as the folder that is chosen. Optional.
	Badge  func(*dashygotui.Context[S]) string
	Status func(s S) dashygotui.Status
	Help   string
	// Start returns the directory to open when the view is entered. Empty or
	// unset uses the user home directory.
	Start func(*dashygotui.Context[S]) string
	// OnSelect runs after the user selects a directory with Space or Ctrl+Enter.
	// The view has already closed. path is the absolute path of the highlighted
	// directory. Optional.
	OnSelect func(ctx *dashygotui.Context[S], path string) tea.Cmd
	// Pending is the footer message while a create-directory Save runs.
	// Defaults to "Creating the folder...".
	Pending string
}

// dirPicker is the state of one DirBrowser in one dashboard.
type dirPicker struct {
	nav  *browse.Navigator  // set when the view is first entered
	open bool               // the view is on screen, so directories are counted
	stop context.CancelFunc // ends the walk in flight; nil before the first

	spaceAt time.Time // when Space selects; until then it is ignored
}

// spacePause is how long Space must be left alone before it selects in a view
// that has just opened. It is longer than the usual wait before a held key starts
// to repeat (660 ms at most by default).
const spacePause = time.Second

// ignores reports whether the key pressed at now is a Space that may still be the
// one that opened the view. Each such Space starts the pause over, so a held key
// never gets through; any other key ends it.
func (p *dirPicker) ignores(key string, now time.Time) bool {
	if key == "space" && now.Before(p.spaceAt) {
		p.spaceAt = now.Add(spacePause)
		return true
	}
	p.spaceAt = time.Time{}
	return false
}

// search types pasted text into the search bar, up to the longest name there can be.
func (p *dirPicker) search(text string) {
	const longest = 255
	line, _ := pasted.Line(text, false)
	letters := []rune(line)
	for _, r := range letters[:min(len(letters), longest)] {
		name := string(r)
		if r == ' ' {
			name = "space"
		}
		p.nav.HandleKey(name, 1)
	}
}

// dirCounted brings a finished walk back to the update loop. Every DirBrowser
// sees it; only the one it is from may apply it.
type dirCounted struct {
	from  *dirPicker
	apply func()
}

// Addons implements [dashygotui.Addon].
func (a DirBrowser[S]) Addons() []dashygotui.Addon[S] {
	if strings.TrimSpace(a.Label) == "" {
		return invalid[S]("stdaddons.DirBrowser has no Label")
	}
	viewID := a.ID
	if viewID == "" {
		viewID = "stdaddons.dirbrowser"
	}
	title := a.Title
	if title == "" {
		title = a.Label
	}
	pending := a.Pending
	if pending == "" {
		pending = "Creating the folder..."
	}
	startOf := func(ctx *dashygotui.Context[S]) string {
		if a.Start != nil {
			if s := strings.TrimSpace(a.Start(ctx)); s != "" {
				return s
			}
		}
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "/"
		}
		return home
	}
	pickerOf := func(ctx *dashygotui.Context[S]) *dirPicker {
		return dashygotui.Local[dirPicker](ctx, viewID)
	}
	// count starts counting the next directories, if the view is open and nothing
	// is being counted. The command it returns must be run.
	count := func(ctx *dashygotui.Context[S]) tea.Cmd {
		p := pickerOf(ctx)
		if !p.open {
			return nil
		}
		run, stop := context.WithCancel(context.Background()) // a walk is bounded, so quitting need not end it
		walk := p.nav.NextCount(run)
		if walk == nil {
			stop()
			return nil
		}
		p.stop = stop
		return func() tea.Msg {
			defer stop()
			return dirCounted{from: p, apply: walk()}
		}
	}

	view := dashygotui.View[S]{
		ID:    viewID,
		Title: title,
		Mode:  "DIR",
		OnEnter: func(ctx *dashygotui.Context[S]) tea.Cmd {
			p := pickerOf(ctx)
			if p.nav == nil {
				p.nav = browse.NewUncounted(startOf(ctx))
			} else {
				p.nav.Reset(startOf(ctx))
			}
			p.open = true
			p.spaceAt = ctx.Now().Add(spacePause) // from when the listing is there, however slow the disk
			return count(ctx)
		},
		OnLeave: func(ctx *dashygotui.Context[S]) tea.Cmd {
			p := pickerOf(ctx)
			p.open = false
			if p.stop != nil {
				p.stop()
			}
			return nil
		},
		Body: func(ctx *dashygotui.Context[S], size dashygotui.Size) []string {
			return dirBrowserBody(ctx.Theme(), pickerOf(ctx).nav, title, size)
		},
		Hints: func(*dashygotui.Context[S]) []dashygotui.Hint { return nil },
		Keys: func(ctx *dashygotui.Context[S], msg tea.KeyPressMsg) (tea.Cmd, bool) {
			p, name := pickerOf(ctx), msg.String()
			if p.ignores(name, ctx.Now()) {
				ctx.Flash("Wait a second, then Space selects.")
				return nil, true
			}
			nav := p.nav
			bodyRows := max(ctx.Size().Rows-4, 1)
			act, handled := nav.HandleKey(name, bodyRows)
			switch act {
			case browse.ActionSelect:
				path, ok := nav.SelectedPath()
				if !ok {
					return nil, true
				}
				ctx.Back()
				if a.OnSelect != nil {
					return a.OnSelect(ctx, path), true
				}
				return nil, true
			case browse.ActionCreate:
				dir := nav.Dir()
				display := nav.DisplayPath(dir)
				ctx.OpenModal(&modal.Edit[S]{
					Title: "New Directory",
					Help:  "Name for the folder under " + display + ".",
					Validate: func(value string) error {
						return browse.ValidateName(dir, value)
					},
					Pending: pending,
					Save: func(_ context.Context, value string) (string, error) {
						name := strings.TrimSpace(value)
						if err := browse.ValidateName(dir, name); err != nil {
							return "", err
						}
						if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
							return "", err
						}
						return "Created " + name + ".", nil
					},
					OnSaved: func(c *dashygotui.Context[S], message string) tea.Cmd {
						name := strings.TrimSuffix(strings.TrimPrefix(message, "Created "), ".")
						n := pickerOf(c).nav
						n.Reload()
						if name != "" {
							n.Focus(name)
						}
						return count(c)
					},
				})
				return nil, true
			}
			if !handled {
				if name == "q" { // as the key panel says, whatever Quit is bound to
					ctx.Back()
					return nil, true
				}
				return nil, false // the dashboard closes the view on its Back and Quit keys
			}
			return count(ctx), true // the key may have listed or shown more directories
		},
	}
	counted := dashygotui.Hook[S]{
		Msg: func(ctx *dashygotui.Context[S], msg tea.Msg) tea.Cmd {
			p := pickerOf(ctx)
			switch msg := msg.(type) {
			case dirCounted:
				if msg.from != p {
					return nil
				}
				msg.apply()
			case tea.PasteMsg:
				if !p.open || !p.nav.Searching() || ctx.ModalDepth() > 0 {
					return nil
				}
				p.search(msg.Content)
			default:
				return nil
			}
			return count(ctx)
		},
	}
	option := dashygotui.Option[S]{
		Label:  a.Label,
		Badge:  a.Badge,
		Status: a.Status,
		Help:   a.Help,
		Opens:  viewID,
	}
	return []dashygotui.Addon[S]{view, counted, option}
}

func dirBrowserBody(th *theme.Theme, nav *browse.Navigator, title string, size dashygotui.Size) []string {
	const gap = 1
	if size.Cols < 20 || size.Rows < 4 {
		return panel.Panel(th, title, "", nav.DisplayPath(nav.Dir()), size.Cols, size.Rows, nil)
	}
	barH := 0
	var bar []string
	if nav.Searching() {
		barH = 1
		bar = []string{dirBrowserSearchBar(th, nav, size.Cols)}
	}
	panelsH := max(size.Rows-barH, 1)
	rightW := max(size.Cols/4, 18)
	leftW := size.Cols - rightW - gap
	if leftW < 12 {
		leftW = size.Cols
		rightW = 0
	}
	sub := nav.DisplayPath(nav.Dir())
	if err := nav.Err(); err != "" {
		sub += "  " + err
	}
	listInner := max(leftW-4, 1)
	listRows := max(panelsH-2, 1)
	left := panel.Panel(th, title, "", sub, leftW, panelsH, nav.Rows(th, listInner, listRows))
	var panels []string
	if rightW == 0 {
		panels = left
	} else {
		keysTitle := "Keys"
		hiddenBadge := ""
		if nav.ShowHidden() {
			hiddenBadge = th.Muted.Render("[.]")
		}
		right := panel.Panel(th, keysTitle, hiddenBadge, "", rightW, panelsH, dirBrowserKeyLines(th, nav, max(rightW-4, 1)))
		panels = panel.HJoin(gap, left, right)
	}
	if barH == 0 {
		return panels
	}
	return panel.Frame(panel.VStack(bar, panels), size.Cols, size.Rows)
}

func dirBrowserSearchBar(th *theme.Theme, nav *browse.Navigator, cols int) string {
	prompt := th.Key.Render("Search:") + " " + th.White.Render(nav.Filter()+th.G.EchoChar)
	hint := th.Muted.Render("Esc clear")
	gap := 2
	hintW := text.Width(hint)
	if cols > hintW+gap+10 {
		mid := cols - hintW - gap
		return th.Fit(prompt, mid) + strings.Repeat(" ", gap) + hint
	}
	return th.Fit(prompt, cols)
}

// dirBrowserKeyLines lists the keys that work now. The panel may be as narrow as
// 14 cells: a label that does not fit beside its key goes on a line of its own.
func dirBrowserKeyLines(th *theme.Theme, nav *browse.Navigator, cols int) []string {
	type row struct{ key, label string }
	var rows []row
	if nav.Searching() {
		rows = []row{
			{"type", "filter"},
			{th.G.UpDown, "move"},
			{"Enter", "open"},
			{"Ctrl+S, Space", "select"},
			{"Ctrl+S", "done"},
			{"Esc", "clear"},
			{"left", "parent"},
		}
	} else {
		rows = []row{
			{th.G.UpDown, "move"},
			{"Enter", "open"},
			{"Space", "select"},
			{"left", "parent"},
			{"a-z 0-9", "jump"},
			{"Ctrl+S", "search"},
			{"Ctrl+D", "create"},
			{"Ctrl+H", "hidden"},
			{"q", "close"},
		}
		if nav.Filter() != "" {
			rows = append([]row{{"Esc", "clear"}}, rows...)
		}
	}
	var out []string
	for _, r := range rows {
		key, label := th.Key.Render(r.key), th.Muted.Render(r.label)
		if text.Width(r.key)+2+text.Width(r.label) <= cols {
			out = append(out, th.Fit(key+"  "+label, cols))
			continue
		}
		out = append(out, th.Fit(key, cols), th.Fit("  "+label, cols))
	}
	return out
}
