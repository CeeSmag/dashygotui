// Package browse is a tea-free directory navigator for dashboards: list a
// folder, jump by letter, filter by name, walk parent directories, and gather
// per-directory size and file counts. [stdaddons.DirBrowser] wires it into a
// full-screen view.
//
// [New] counts every directory before it returns a listing. A host that must not
// wait for the disk uses [NewUncounted] and [Navigator.NextCount] instead.
package browse

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Entry is one directory in the current listing.
type Entry struct {
	Name    string
	Path    string
	ModTime time.Time
	Files   int64 // recursive regular-file count, cut off in a huge tree; -1 when unknown
	Bytes   int64 // recursive size of those files; -1 when unknown

	pending bool // not counted yet
	more    bool // the count was cut off: there is at least this much
}

// Action is what [Navigator.HandleKey] asks the host to do beyond updating the
// navigator itself.
type Action int

// Actions a host may need to handle after [Navigator.HandleKey].
const (
	ActionNone   Action = iota
	ActionSelect        // confirm the highlighted directory
	ActionCreate        // open the create-directory UI
)

// Navigator holds the place in a directory tree: cwd, listing, cursor, search
// and letter-jump state. It is not safe for concurrent use; the dashboard
// drives it from its update loop.
type Navigator struct {
	cwd        string
	entries    []Entry
	cursor     int
	filter     string
	search     bool
	jump       rune // last letter-jump key; 0 when none
	err        string
	home       string
	cache      map[string]dirStats
	dirsOnly   bool
	showHidden bool // when false, names starting with '.' are omitted

	listing  int    // counts the listings: it changes whenever entries does
	vis      []int  // what visible returned last; nil before the first time
	visKey   visKey // what vis was made for
	listRows int    // the height of the list when it was last drawn

	uncounted bool               // the host counts, with NextCount
	walk      walkFunc           // counts one directory; nil is walkStats
	now       func() time.Time   // times a batch of them; nil is time.Now
	walking   bool               // a walk NextCount returned has not been applied
	stop      context.CancelFunc // ends that walk; nil before the first
}

// visKey is all that decides which entries are visible.
type visKey struct {
	listing    int
	filter     string
	showHidden bool
}

// New returns a navigator rooted at start (or the user home when start is
// empty), listing directories only. Every listing is counted before it is
// returned, which can take long in a large tree; see [NewUncounted].
func New(start string) *Navigator { return newNavigator(start, false) }

// NewUncounted is [New] for a host that must not wait for the disk, such as an
// interactive view. A directory is listed at once, with the counts that are not
// known yet at -1 (drawn as "..."); the host fills them in with
// [Navigator.NextCount].
func NewUncounted(start string) *Navigator { return newNavigator(start, true) }

func newNavigator(start string, uncounted bool) *Navigator {
	home, _ := os.UserHomeDir()
	n := &Navigator{
		home:      home,
		cache:     map[string]dirStats{},
		dirsOnly:  true,
		uncounted: uncounted,
	}
	if start == "" {
		start = home
	}
	if start == "" {
		start = "/"
	}
	n.Reset(start)
	return n
}

// Reset opens dir as the current directory and clears search and jump state.
func (n *Navigator) Reset(dir string) {
	n.search = false
	n.filter = ""
	n.jump = 0
	n.open(dir, "")
}

// Dir is the absolute current directory.
func (n *Navigator) Dir() string { return n.cwd }

// Err is a short listing error to show, or empty.
func (n *Navigator) Err() string { return n.err }

// Searching reports whether the filter input is active.
func (n *Navigator) Searching() bool { return n.search }

// Filter is the current search text.
func (n *Navigator) Filter() string { return n.filter }

// ShowHidden reports whether directories whose names start with '.' are listed.
func (n *Navigator) ShowHidden() bool { return n.showHidden }

// ToggleHidden shows or hides dot-directories and keeps the cursor valid.
func (n *Navigator) ToggleHidden() {
	n.showHidden = !n.showHidden
	n.clampCursor()
}

// Cursor is the index into [Navigator.Visible].
func (n *Navigator) Cursor() int { return n.cursor }

// Home is the user home directory used for "~" display, or empty.
func (n *Navigator) Home() string { return n.home }

// Visible returns the listing after hidden-name and search filters.
func (n *Navigator) Visible() []Entry {
	var out []Entry
	for _, i := range n.visible() {
		out = append(out, n.entries[i])
	}
	return out
}

// visible returns the places in entries of what [Navigator.Visible] lists. Every
// key and every frame asks for it, so it is worked out once for each listing and
// filter. The caller must not change it.
func (n *Navigator) visible() []int {
	key := visKey{listing: n.listing, filter: n.filter, showHidden: n.showHidden}
	if n.vis != nil && n.visKey == key {
		return n.vis
	}
	q := strings.ToLower(n.filter)
	vis := make([]int, 0, len(n.entries))
	for i, e := range n.entries {
		if !n.showHidden && strings.HasPrefix(e.Name, ".") {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Name), q) {
			continue
		}
		vis = append(vis, i)
	}
	n.vis, n.visKey = vis, key
	return vis
}

// Selected is the highlighted entry, or false when the list is empty.
func (n *Navigator) Selected() (Entry, bool) {
	vis := n.visible()
	if n.cursor < 0 || n.cursor >= len(vis) {
		return Entry{}, false
	}
	return n.entries[vis[n.cursor]], true
}

// SelectedPath is the absolute path of the highlighted directory, or false
// when nothing is highlighted.
func (n *Navigator) SelectedPath() (string, bool) {
	e, ok := n.Selected()
	if !ok {
		return "", false
	}
	return e.Path, true
}

// Reload re-reads the current directory.
func (n *Navigator) Reload() {
	var focus string
	if e, ok := n.Selected(); ok {
		focus = e.Name
	}
	n.open(n.cwd, focus)
}

// Focus moves the cursor to the entry named name when it is visible.
func (n *Navigator) Focus(name string) {
	for i, at := range n.visible() {
		if n.entries[at].Name == name {
			n.cursor = i
			return
		}
	}
}

// Parent moves to the parent directory. At the filesystem root it is a no-op.
func (n *Navigator) Parent() {
	parent := filepath.Dir(n.cwd)
	if parent == n.cwd {
		return
	}
	child := filepath.Base(n.cwd)
	n.search = false
	n.filter = ""
	n.jump = 0
	n.open(parent, child)
}

// Open enters the highlighted directory, or the named one when name is set.
func (n *Navigator) Open(name string) {
	if name == "" {
		e, ok := n.Selected()
		if !ok {
			return
		}
		name = e.Name
	}
	n.search = false
	n.filter = ""
	n.jump = 0
	n.open(filepath.Join(n.cwd, name), "")
}

// Exists reports whether name already exists under the current directory.
func (n *Navigator) Exists(name string) bool {
	_, err := os.Lstat(filepath.Join(n.cwd, name))
	return err == nil
}

// Mkdir creates a directory under the current directory. The name must already
// pass [ValidateName].
func (n *Navigator) Mkdir(name string) error {
	if err := ValidateName(n.cwd, name); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(n.cwd, name), 0o755); err != nil {
		return err
	}
	return nil
}

// ValidateName checks a new directory name under dir for emptiness, path
// separators, reserved names and collisions.
func ValidateName(dir, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("enter a folder name")
	}
	if name == "." || name == ".." {
		return errors.New("that name is reserved")
	}
	if strings.ContainsAny(name, `/\:`) || strings.Contains(name, string(os.PathSeparator)) {
		return errors.New("the name must not contain path separators")
	}
	if strings.ContainsRune(name, 0) {
		return errors.New("the name is not valid")
	}
	_, err := os.Lstat(filepath.Join(dir, name))
	if err == nil {
		return errors.New("a folder with that name already exists")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("checking the name: %w", err)
	}
	return nil
}

// DisplayPath returns path with the home prefix rewritten as "~".
func (n *Navigator) DisplayPath(path string) string {
	if n.home != "" {
		if path == n.home {
			return "~"
		}
		prefix := n.home + string(os.PathSeparator)
		if strings.HasPrefix(path, prefix) {
			return "~/" + path[len(prefix):]
		}
	}
	return path
}

// NextCount returns the work of counting the next directories of a
// [NewUncounted] listing, those on screen first, or nil when every visible one is
// counted or an earlier walk is still out: there is never more than one.
//
// Call walk away from the update loop: it reads the disk and nothing of the
// navigator. It counts directories for about a tenth of a second, and at least
// one, so a host draws the results a few times a second however many there are.
// It ends early when ctx is cancelled or the navigator opens another directory.
// Then always call the apply it returns, once, on the update loop: it fills in
// the entries, unless they are stale, and allows the next walk.
func (n *Navigator) NextCount(ctx context.Context) (walk func() (apply func())) {
	if n.walking {
		return nil
	}
	dirs := n.nextDirs()
	if len(dirs) == 0 {
		return nil
	}
	ctx, stop := context.WithCancel(ctx)
	n.walking, n.stop = true, stop
	listing, count, now := n.listing, n.counter(), n.now
	if now == nil {
		now = time.Now
	}
	return func() func() {
		found := countBatch(ctx, dirs, count, now)
		return func() {
			stop()
			n.walking = false
			if listing != n.listing {
				return
			}
			for i, st := range found {
				e := &n.entries[dirs[i].at] // entries keep their places within a listing
				n.cache[statsKey(e.Path, e.ModTime)] = st
				e.count(st)
			}
		}
	}
}

// nextDirs returns the visible directories to count next, starting with the
// first one on screen and going round to the ones above it.
func (n *Navigator) nextDirs() []uncountedDir {
	vis := n.visible()
	first := n.firstRow(n.listRows)
	var dirs []uncountedDir
	for i := range vis {
		at := vis[(first+i)%len(vis)]
		if e := &n.entries[at]; e.pending {
			dirs = append(dirs, uncountedDir{at: at, path: e.Path})
			if len(dirs) == batchDirs {
				break
			}
		}
	}
	return dirs
}

// counter is what counts one directory.
func (n *Navigator) counter() walkFunc {
	if n.walk != nil {
		return n.walk
	}
	return walkStats
}

// count fills in what a walk found.
func (e *Entry) count(st dirStats) {
	e.Files, e.Bytes, e.more, e.pending = st.files, st.bytes, st.more, false
}

func (n *Navigator) open(dir, focus string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		n.err = err.Error()
		return
	}
	abs = filepath.Clean(abs)
	n.listing++
	if n.stop != nil {
		n.stop()
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		n.err = err.Error()
		n.cwd = abs
		n.entries = nil
		n.cursor = 0
		return
	}
	n.err = ""
	n.cwd = abs
	n.entries = n.entries[:0]
	for _, e := range ents {
		if n.dirsOnly && !e.IsDir() {
			continue
		}
		info, err := e.Info()
		mod := time.Time{}
		if err == nil {
			mod = info.ModTime()
		}
		path := filepath.Join(abs, e.Name())
		entry := Entry{Name: e.Name(), Path: path, ModTime: mod, Files: -1, Bytes: -1, pending: true}
		key := statsKey(path, mod)
		st, known := n.cache[key]
		if !known && !n.uncounted {
			st, known = n.counter()(context.Background(), path)
			n.cache[key] = st
		}
		if known {
			entry.count(st)
		}
		n.entries = append(n.entries, entry)
	}
	sortEntries(n.entries)
	n.cursor = 0
	if focus != "" {
		n.Focus(focus)
	}
	n.clampCursor()
}

func (n *Navigator) clampCursor() {
	n.cursor = max(min(n.cursor, len(n.visible())-1), 0)
}

// sortEntries orders ents by name, whatever the case.
func sortEntries(ents []Entry) {
	slices.SortStableFunc(ents, func(a, b Entry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

// HandleKey updates the navigator for key. bodyRows is the visible list height
// for page scrolling. The returned Action is ActionNone when the host need not
// do more; handled is true when the key was consumed. Outside search "q" is not:
// it is the host's key for closing.
func (n *Navigator) HandleKey(key string, bodyRows int) (action Action, handled bool) {
	if n.search {
		return n.searchKey(key)
	}
	if key == "q" {
		return ActionNone, false
	}
	key = strings.ToLower(key)
	switch key {
	case "up", "k", "ctrl+p":
		n.move(-1)
		return ActionNone, true
	case "down", "j", "ctrl+n":
		n.move(1)
		return ActionNone, true
	case "pgup":
		n.move(-max(bodyRows, 1))
		return ActionNone, true
	case "pgdown":
		n.move(max(bodyRows, 1))
		return ActionNone, true
	case "home":
		n.cursor = 0
		return ActionNone, true
	case "end":
		n.cursor = max(len(n.visible())-1, 0)
		return ActionNone, true
	case "enter", "right":
		n.Open("")
		return ActionNone, true
	case "space", "ctrl+enter": // many terminals send Ctrl+Enter as Enter
		if _, ok := n.Selected(); !ok {
			return ActionNone, true
		}
		return ActionSelect, true
	case "ctrl+b", "backspace", "left":
		n.Parent()
		return ActionNone, true
	case "ctrl+s":
		n.search = true
		return ActionNone, true
	case "ctrl+h":
		n.ToggleHidden()
		return ActionNone, true
	case "ctrl+d":
		return ActionCreate, true
	case "esc":
		if n.filter != "" {
			n.filter = ""
			n.clampCursor()
			return ActionNone, true
		}
		return ActionNone, false
	}
	if r, ok := letterKey(key); ok {
		n.jumpTo(r)
		return ActionNone, true
	}
	return ActionNone, false
}

func (n *Navigator) searchKey(key string) (Action, bool) {
	low := strings.ToLower(key)
	switch low {
	case "esc", "ctrl+s":
		n.search = false
		if low == "esc" {
			n.filter = ""
			n.clampCursor()
		}
		return ActionNone, true
	case "enter", "right":
		n.search = false
		n.Open("")
		return ActionNone, true
	case "ctrl+enter":
		if _, ok := n.Selected(); !ok {
			return ActionNone, true
		}
		n.search = false
		return ActionSelect, true
	case "ctrl+h":
		n.ToggleHidden()
		return ActionNone, true
	case "ctrl+d":
		return ActionCreate, true
	case "ctrl+b", "left":
		n.search = false
		n.Parent()
		return ActionNone, true
	case "backspace":
		if n.filter != "" {
			r := []rune(n.filter)
			n.filter = string(r[:len(r)-1])
			n.clampCursor()
		} else {
			n.search = false
		}
		return ActionNone, true
	case "up", "ctrl+p":
		n.move(-1)
		return ActionNone, true
	case "down", "ctrl+n":
		n.move(1)
		return ActionNone, true
	case "space":
		n.filter += " "
		n.clampCursor()
		return ActionNone, true
	}
	if strings.HasPrefix(low, "ctrl+") || strings.HasPrefix(low, "alt+") ||
		low == "tab" || low == "shift+tab" || low == "pgup" || low == "pgdown" ||
		low == "home" || low == "end" {
		return ActionNone, false
	}
	if rs := []rune(key); len(rs) == 1 {
		n.filter += string(rs)
		n.clampCursor()
		return ActionNone, true
	}
	return ActionNone, false
}

func (n *Navigator) move(delta int) {
	n.cursor += delta
	n.clampCursor()
}

func (n *Navigator) jumpTo(r rune) {
	vis := n.visible()
	if len(vis) == 0 {
		return
	}
	r = unicode.ToLower(r)
	start := n.cursor
	if n.jump == r {
		start = n.cursor + 1
	}
	n.jump = r
	for i := 0; i < len(vis); i++ {
		idx := (start + i) % len(vis)
		name := []rune(strings.ToLower(n.entries[vis[idx]].Name))
		if len(name) > 0 && name[0] == r {
			n.cursor = idx
			return
		}
	}
}

func letterKey(key string) (rune, bool) {
	if strings.Contains(key, "+") {
		return 0, false
	}
	rs := []rune(key)
	if len(rs) != 1 {
		return 0, false
	}
	r := unicode.ToLower(rs[0])
	if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
		return r, true
	}
	return 0, false
}
