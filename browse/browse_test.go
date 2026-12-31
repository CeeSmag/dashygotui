package browse

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/CeeSmag/dashygotui/theme"
)

func TestNavigatorListsDirsAndStats(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Alpha"))
	mustWrite(t, filepath.Join(root, "Alpha", "a.txt"), "hello")
	mustMkdir(t, filepath.Join(root, "Beta"))
	mustWrite(t, filepath.Join(root, "file.txt"), "skip")

	n := New(root)
	vis := n.Visible()
	if len(vis) != 2 {
		t.Fatalf("entries = %d, want 2 dirs (got %#v)", len(vis), names(vis))
	}
	if vis[0].Name != "Alpha" || vis[1].Name != "Beta" {
		t.Fatalf("order = %v", names(vis))
	}
	if vis[0].Files != 1 || vis[0].Bytes != 5 {
		t.Fatalf("Alpha stats files=%d bytes=%d", vis[0].Files, vis[0].Bytes)
	}
	if vis[1].Files != 0 || vis[1].Bytes != 0 {
		t.Fatalf("Beta stats files=%d bytes=%d", vis[1].Files, vis[1].Bytes)
	}
}

func TestLetterJumpCycles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Docs"))
	mustMkdir(t, filepath.Join(root, "Downloads"))
	mustMkdir(t, filepath.Join(root, "Music"))
	n := New(root)

	act, ok := n.HandleKey("d", 10)
	if !ok || act != ActionNone {
		t.Fatalf("first d: act=%v ok=%v", act, ok)
	}
	if e, _ := n.Selected(); e.Name != "Docs" {
		t.Fatalf("first d -> %q", e.Name)
	}
	_, _ = n.HandleKey("d", 10)
	if e, _ := n.Selected(); e.Name != "Downloads" {
		t.Fatalf("second d -> %q", e.Name)
	}
	_, _ = n.HandleKey("d", 10)
	if e, _ := n.Selected(); e.Name != "Docs" {
		t.Fatalf("third d wraps -> %q", e.Name)
	}
}

func TestSearchFilter(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "VaultStorage"))
	mustMkdir(t, filepath.Join(root, "Videos"))
	n := New(root)
	_, _ = n.HandleKey("ctrl+s", 10)
	if !n.Searching() {
		t.Fatal("expected search mode")
	}
	_, _ = n.HandleKey("v", 10)
	_, _ = n.HandleKey("a", 10)
	_, _ = n.HandleKey("u", 10)
	vis := n.Visible()
	if len(vis) != 1 || vis[0].Name != "VaultStorage" {
		t.Fatalf("filter %q -> %#v", n.Filter(), names(vis))
	}
}

func TestHiddenDirsDefaultAndToggle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Visible"))
	mustMkdir(t, filepath.Join(root, ".config"))
	n := New(root)
	if n.ShowHidden() {
		t.Fatal("hidden should be off by default")
	}
	if got := names(n.Visible()); len(got) != 1 || got[0] != "Visible" {
		t.Fatalf("visible = %v", got)
	}
	_, _ = n.HandleKey("ctrl+h", 10)
	if !n.ShowHidden() {
		t.Fatal("ctrl+h should show hidden")
	}
	if got := names(n.Visible()); len(got) != 2 {
		t.Fatalf("with hidden = %v", got)
	}
}

func TestParentStopsAtRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	child := filepath.Join(root, "child")
	mustMkdir(t, child)
	n := New(child)
	n.Parent()
	if n.Dir() != root {
		t.Fatalf("parent = %q, want %q", n.Dir(), root)
	}
	// filepath.Dir of a cleaned abs path stops changing at the volume root.
	n2 := &Navigator{home: "", cache: map[string]dirStats{}, dirsOnly: true}
	n2.open("/", "")
	before := n2.Dir()
	n2.Parent()
	if n2.Dir() != before {
		t.Fatalf("parent of / became %q", n2.Dir())
	}
}

func TestArrowOpenAndParent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Vault"))
	n := New(root)
	n.Focus("Vault")
	_, _ = n.HandleKey("right", 10)
	if n.Dir() != filepath.Join(root, "Vault") {
		t.Fatalf("right open cwd = %q", n.Dir())
	}
	_, _ = n.HandleKey("left", 10)
	if n.Dir() != root {
		t.Fatalf("left parent cwd = %q", n.Dir())
	}
}

func TestSearchCtrlEnterSelectsHighlight(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "VaultStorage"))
	mustMkdir(t, filepath.Join(root, "Videos"))
	n := New(root)
	_, _ = n.HandleKey("ctrl+s", 10)
	_, _ = n.HandleKey("v", 10)
	_, _ = n.HandleKey("a", 10)
	_, _ = n.HandleKey("u", 10)
	act, ok := n.HandleKey("ctrl+enter", 10)
	if !ok || act != ActionSelect {
		t.Fatalf("search ctrl+enter: act=%v ok=%v", act, ok)
	}
	path, ok := n.SelectedPath()
	if !ok || path != filepath.Join(root, "VaultStorage") {
		t.Fatalf("SelectedPath = %q ok=%v", path, ok)
	}
}

func TestOpenAndSelect(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Vault"))
	n := New(root)
	n.Focus("Vault")
	_, _ = n.HandleKey("enter", 10)
	if n.Dir() != filepath.Join(root, "Vault") {
		t.Fatalf("cwd = %q", n.Dir())
	}
	n.Parent()
	n.Focus("Vault")
	act, ok := n.HandleKey("ctrl+enter", 10)
	if !ok || act != ActionSelect {
		t.Fatalf("select: act=%v ok=%v", act, ok)
	}
	path, ok := n.SelectedPath()
	if !ok || path != filepath.Join(root, "Vault") {
		t.Fatalf("SelectedPath = %q ok=%v", path, ok)
	}
	// Empty listing: Ctrl+Enter is handled but does not select.
	n.Open("Vault")
	act, ok = n.HandleKey("ctrl+enter", 10)
	if !ok || act != ActionNone {
		t.Fatalf("empty select: act=%v ok=%v", act, ok)
	}
}

func TestValidateNameConflict(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Taken"))
	n := New(root)
	if err := ValidateName(n.Dir(), "Taken"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("conflict err = %v", err)
	}
	if err := ValidateName(n.Dir(), "a/b"); err == nil {
		t.Fatal("expected separator error")
	}
	if err := n.Mkdir("Fresh"); err != nil {
		t.Fatal(err)
	}
	n.Reload()
	if e, ok := n.Selected(); !ok || e.Name != "Fresh" && !n.Exists("Fresh") {
		n.Focus("Fresh")
	}
	if !n.Exists("Fresh") {
		t.Fatal("Fresh missing after mkdir")
	}
}

func TestStatsCache(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "D")
	mustMkdir(t, dir)
	mustWrite(t, filepath.Join(dir, "f"), "x")
	n := New(root)
	first := n.Visible()[0].Bytes
	n.Reload()
	if n.Visible()[0].Bytes != first {
		t.Fatal("cache/reload changed bytes")
	}
}

func TestRowsFit(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "A"))
	n := New(root)
	th := theme.New(theme.Default(), false)
	rows := n.Rows(th, 80, 5)
	if len(rows) != 5 {
		t.Fatalf("rows = %d", len(rows))
	}
	if !strings.Contains(rows[0], "NAME") {
		t.Fatalf("header = %q", rows[0])
	}
}

func TestSearchTypesEveryCharacter(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "backup"))
	n := New(root)
	_, _ = n.HandleKey("ctrl+s", 10)
	want := ""
	for _, k := range []string{"b", "a", "c", "k", "u", "p", "space", "j", "q", "K", "J", "7", "+"} {
		act, ok := n.HandleKey(k, 10)
		if !ok || act != ActionNone {
			t.Errorf("search %q: act=%v handled=%v", k, act, ok)
		}
		if k == "space" {
			k = " "
		}
		want += k
		if n.Filter() != want {
			t.Fatalf("filter = %q, want %q", n.Filter(), want)
		}
	}
}

func TestSearchMovesWithArrowsAndCtrl(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "a1"))
	mustMkdir(t, filepath.Join(root, "a2"))
	n := New(root)
	_, _ = n.HandleKey("ctrl+s", 10)
	for i, step := range []struct {
		key  string
		want int
	}{{"down", 1}, {"up", 0}, {"ctrl+n", 1}, {"ctrl+p", 0}} {
		if _, ok := n.HandleKey(step.key, 10); !ok || n.Cursor() != step.want {
			t.Errorf("step %d %q: handled=%v cursor=%d, want %d", i, step.key, ok, n.Cursor(), step.want)
		}
	}
	if n.Filter() != "" {
		t.Errorf("moving typed %q", n.Filter())
	}
}

func TestQIsLeftToTheHost(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "a"))
	mustMkdir(t, filepath.Join(root, "quotes"))
	n := New(root)
	if act, ok := n.HandleKey("q", 10); ok || act != ActionNone {
		t.Errorf("q: act=%v handled=%v, want it left to the host", act, ok)
	}
	if e, _ := n.Selected(); e.Name != "a" {
		t.Errorf("q moved the cursor to %q", e.Name)
	}
}

func TestSpaceSelectsOutsideSearch(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "my docs"))
	mustMkdir(t, filepath.Join(root, "zoo"))
	n := New(root)
	if act, ok := n.HandleKey("space", 10); !ok || act != ActionSelect {
		t.Fatalf("space: act=%v handled=%v, want a selection", act, ok)
	}
	// Search types the space; Ctrl+S keeps the filter and gives Space back.
	for _, k := range []string{"ctrl+s", "y", "space", "d"} {
		if act, ok := n.HandleKey(k, 10); !ok || act != ActionNone {
			t.Fatalf("search %q: act=%v handled=%v", k, act, ok)
		}
	}
	_, _ = n.HandleKey("ctrl+s", 10)
	if n.Searching() || n.Filter() != "y d" {
		t.Fatalf("after ctrl+s: searching=%v filter=%q", n.Searching(), n.Filter())
	}
	if act, ok := n.HandleKey("space", 10); !ok || act != ActionSelect {
		t.Fatalf("space after search: act=%v handled=%v, want a selection", act, ok)
	}
	if path, _ := n.SelectedPath(); path != filepath.Join(root, "my docs") {
		t.Fatalf("SelectedPath = %q", path)
	}
	// An empty listing has nothing to select.
	n.Open("")
	if act, ok := n.HandleKey("space", 10); !ok || act != ActionNone {
		t.Fatalf("space on an empty listing: act=%v handled=%v", act, ok)
	}
}

func TestCutOffCountIsMarked(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "exact"))
	mustMkdir(t, filepath.Join(root, "over"))
	for i := range walkFileCap + 1 {
		name := strconv.Itoa(i)
		if i < walkFileCap {
			mustWrite(t, filepath.Join(root, "exact", name), "x")
		}
		mustWrite(t, filepath.Join(root, "over", name), "x")
	}
	rows := New(root).Rows(theme.New(theme.Default(), true), 60, 3)
	if f := strings.Fields(ansi.Strip(rows[1])); f[2] != "10000" || f[3] != "9.8" || f[4] != "KB" {
		t.Errorf("a directory of exactly the cap is a full count: %q", rows[1])
	}
	if f := strings.Fields(ansi.Strip(rows[2])); f[1] != "10000+" || f[2] != "9.8" || f[3] != "KB+" {
		t.Errorf("a cut-off count must be marked: %q", rows[2])
	}
}

// blockingWalk is a walk that says it has started, then goes on until it is
// cancelled or the test lets it finish.
type blockingWalk struct {
	started chan string
	finish  chan dirStats
}

func (b blockingWalk) count(ctx context.Context, root string) (dirStats, bool) {
	b.started <- filepath.Base(root)
	select {
	case st := <-b.finish:
		return st, true
	case <-ctx.Done():
		return dirStats{files: 99, bytes: 99}, false
	}
}

// stepClock is a clock that moves on by step each time it is read, and so once
// for every directory of a batch.
func stepClock(step time.Duration) func() time.Time {
	now := time.Time{}
	return func() time.Time {
		now = now.Add(step)
		return now
	}
}

// Nothing but the walk itself waits for the walk: the walker here never returns
// on its own, so the test would hang if a listing did.
func TestUncountedListsWithoutWaitingForTheWalk(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "alpha", "in"))
	mustMkdir(t, filepath.Join(root, "beta"))
	w := blockingWalk{started: make(chan string), finish: make(chan dirStats)}
	n := NewUncounted(root)
	n.walk = w.count
	n.now = stepClock(batchTime) // the time is up after every directory
	applied := make(chan func())
	start := func(walk func() func()) string {
		t.Helper()
		if walk == nil {
			t.Fatal("no walk to start")
		}
		go func() { applied <- walk() }()
		return <-w.started
	}

	n.Reload()
	if got := strings.Join(names(n.Visible()), " "); got != "alpha beta" {
		t.Fatalf("listing = %q", got)
	}
	if e, _ := n.Selected(); e.Files != -1 || e.Bytes != -1 {
		t.Fatalf("counts before a walk: %d files, %d bytes", e.Files, e.Bytes)
	}

	// One directory is counted at a time, and its counts show when applied.
	if got := start(n.NextCount(t.Context())); got != "alpha" {
		t.Fatalf("counting %q first", got)
	}
	if n.NextCount(t.Context()) != nil {
		t.Fatal("a second walk while one is out")
	}
	w.finish <- dirStats{files: 1, bytes: 5}
	(<-applied)()
	if e, _ := n.Selected(); e.Files != 1 || e.Bytes != 5 {
		t.Fatalf("alpha has %d files, %d bytes", e.Files, e.Bytes)
	}

	// Opening a directory does not wait, and cancels the walk in flight. Its
	// result is dropped, and only then may the next walk start.
	if got := start(n.NextCount(t.Context())); got != "beta" {
		t.Fatalf("counting %q second", got)
	}
	n.Open("alpha")
	if got := names(n.Visible()); len(got) != 1 || got[0] != "in" {
		t.Fatalf("opened alpha: %v", got)
	}
	if n.NextCount(t.Context()) != nil {
		t.Fatal("a second walk while the cancelled one is out")
	}
	(<-applied)() // it can only have ended because it was cancelled
	if e, _ := n.Selected(); e.Files != -1 {
		t.Fatalf("a stale result was shown: %+v", e)
	}

	// A walk that finished just as the directory changed is as stale.
	if got := start(n.NextCount(t.Context())); got != "in" {
		t.Fatalf("counting %q in alpha", got)
	}
	w.finish <- dirStats{files: 7, bytes: 7}
	apply := <-applied
	n.Parent()
	apply()
	for _, e := range n.Visible() {
		if want := map[string]int64{"alpha": 1, "beta": -1}[e.Name]; e.Files != want {
			t.Errorf("back at the root: %s has %d files, want %d", e.Name, e.Files, want)
		}
	}

	// The caller's context ends a walk too, and the directory stays uncounted.
	ctx, cancel := context.WithCancel(t.Context())
	if got := start(n.NextCount(ctx)); got != "beta" { // alpha came from the cache
		t.Fatalf("counting %q at the root", got)
	}
	cancel()
	(<-applied)()
	if n.NextCount(t.Context()) == nil {
		t.Error("a cancelled walk must leave its directory to be counted")
	}
}

// Every message a host gets costs it a frame, so many small directories have to
// come back in few of them.
func TestCountingManyDirectoriesTakesFewWalks(t *testing.T) {
	t.Parallel()
	const dirs = 1000
	root := t.TempDir()
	for i := range dirs {
		mustMkdir(t, filepath.Join(root, strconv.Itoa(i)))
	}
	n := NewUncounted(root)
	n.walk = func(context.Context, string) (dirStats, bool) { return dirStats{files: 1, bytes: 1}, true }
	n.now = stepClock(0)
	walks := 0
	for walk := n.NextCount(t.Context()); walk != nil; walk = n.NextCount(t.Context()) {
		walk()()
		walks++
	}
	for _, e := range n.Visible() {
		if e.Files != 1 {
			t.Fatalf("%s was not counted", e.Name)
		}
	}
	if walks != 1 {
		t.Errorf("%d directories took %d walks, want 1", dirs, walks)
	}
}

// numbered makes a directory of dirs numbered directories, "00", "01" and so on.
func numbered(t *testing.T, dirs int) string {
	t.Helper()
	root := t.TempDir()
	for i := range dirs {
		mustMkdir(t, filepath.Join(root, fmt.Sprintf("%02d", i)))
	}
	return root
}

func TestBatchEndsWhenItsTimeIsUp(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		each time.Duration // what one directory takes
		want []int         // directories counted when each batch is applied
	}{
		{"quick ones share a batch", batchTime / 100, []int{10}},
		{"until the time is up", batchTime / 4, []int{4, 8, 10}},
		{"a slow one is a batch of its own", 5 * batchTime, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
	}
	root := numbered(t, 10)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := NewUncounted(root)
			n.now = stepClock(tt.each)
			var got []int
			for walk := n.NextCount(t.Context()); walk != nil; walk = n.NextCount(t.Context()) {
				walk()()
				counted := 0
				for _, e := range n.Visible() {
					if e.Files == 0 {
						counted++
					}
				}
				got = append(got, counted)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("counted %v after each batch, want %v", got, tt.want)
			}
		})
	}
}

func TestCountsWhatIsOnScreenFirst(t *testing.T) {
	t.Parallel()
	n := NewUncounted(numbered(t, 20))
	n.now = stepClock(batchTime) // one directory a batch
	var order []string
	n.walk = func(_ context.Context, root string) (dirStats, bool) {
		order = append(order, filepath.Base(root))
		return dirStats{}, true
	}
	count := func(want ...string) {
		t.Helper()
		order = nil
		for range want {
			if walk := n.NextCount(t.Context()); walk != nil {
				walk()()
			}
		}
		if !slices.Equal(order, want) {
			t.Errorf("counted %v, want %v", order, want)
		}
	}
	n.Rows(theme.New(theme.Default(), true), 60, 5) // a header and four rows
	count("00")
	_, _ = n.HandleKey("end", 4)
	count("16", "17", "18", "19", "01") // the last screen, then round to the top
	for _, k := range []string{"ctrl+s", "1", "2"} {
		_, _ = n.HandleKey(k, 4)
	}
	count("12")
	if n.NextCount(t.Context()) != nil {
		t.Error("counting a directory that the search has filtered out")
	}
	_, _ = n.HandleKey("esc", 4)
	if n.NextCount(t.Context()) == nil {
		t.Error("the directories that show again were not counted")
	}
}

// A cancelled batch goes no further, and keeps what it had already counted.
func TestCancelledBatchEndsAtOnce(t *testing.T) {
	t.Parallel()
	n := NewUncounted(numbered(t, 10))
	n.now = stepClock(0)
	ctx, cancel := context.WithCancel(t.Context())
	walked := 0
	n.walk = func(ctx context.Context, root string) (dirStats, bool) {
		if walked++; walked == 3 {
			cancel()
		}
		return walkStats(ctx, root)
	}
	n.NextCount(ctx)()()
	if walked != 3 {
		t.Errorf("walked %d directories, want to end at the third", walked)
	}
	for i, e := range n.Visible() {
		if counted := e.Files >= 0; counted != (i < 2) {
			t.Errorf("%s counted = %v", e.Name, counted)
		}
	}
}

// Drawing, moving and counting do not go through the whole listing again to find
// what is visible; a change of listing or filter does.
func TestVisibleIsWorkedOutOnce(t *testing.T) {
	t.Parallel()
	n := NewUncounted(numbered(t, 20))
	th := theme.New(theme.Default(), true)
	last := n.visible()
	same := func() bool {
		vis := n.visible()
		defer func() { last = vis }()
		return &vis[0] == &last[0]
	}
	n.Rows(th, 60, 5)
	for _, k := range []string{"down", "end", "pgup", "1", "ctrl+s"} {
		_, _ = n.HandleKey(k, 4)
		n.Rows(th, 60, 5)
	}
	n.NextCount(t.Context())()()
	if !same() {
		t.Error("the visible entries were worked out again with nothing changed")
	}
	for _, change := range []struct {
		name string
		do   func()
	}{
		{"typing", func() { _, _ = n.HandleKey("0", 4) }},
		{"clearing", func() { _, _ = n.HandleKey("esc", 4) }},
		{"showing hidden directories", n.ToggleHidden},
		{"reloading", n.Reload},
	} {
		if change.do(); same() {
			t.Errorf("%s left the visible entries as they were", change.name)
		}
	}
}

func TestListingOrderIgnoresCase(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, d := range []string{"b", "C", "a", "B", "d", "A"} {
		mustMkdir(t, filepath.Join(root, d))
	}
	if got := strings.Join(names(New(root).Visible()), ""); got != "AaBbCd" {
		t.Errorf("order = %q", got)
	}
}

func TestWalkLimits(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	// Seven entries: a file, three directories, and three files in them.
	mustWrite(t, filepath.Join(root, "f"), "12")
	for _, d := range []string{"a", "b", "c"} {
		mustMkdir(t, filepath.Join(root, d))
		mustWrite(t, filepath.Join(root, d, "f"), "12")
	}
	tests := []struct {
		name              string
		fileCap, entryCap int64
		files             int64
		more              bool
	}{
		{"within both", 100, 100, 4, false},
		{"exactly both", 4, 7, 4, false},
		{"files cut off", 3, 100, 3, true},
		{"entries cut off", 100, 6, 3, true},
		{"directories count as entries", 100, 4, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, done := walkWithin(t.Context(), root, tt.fileCap, tt.entryCap)
			want := dirStats{files: tt.files, bytes: 2 * tt.files, more: tt.more}
			if !done || st != want {
				t.Errorf("got %+v done=%v, want %+v", st, done, want)
			}
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if st, done := walkStats(ctx, root); done {
		t.Errorf("a cancelled walk reported %+v", st)
	}
	if st, _ := walkStats(t.Context(), filepath.Join(root, "missing")); st.files != -1 || st.bytes != -1 {
		t.Errorf("an unreadable directory reported %+v", st)
	}
}

// Whatever the width, the columns that are drawn line up and hold their longest
// value whole.
func TestColumnsAlignAtEveryWidth(t *testing.T) {
	t.Parallel()
	const kb = 1 << 10
	n := &Navigator{entries: []Entry{
		{Name: "pending", Files: -1, Bytes: -1, pending: true},
		{Name: "unknown", Files: -1, Bytes: -1},
		{Name: "small", Files: 3, Bytes: 12},
		{Name: "cut-off-with-a-rather-long-name", Files: walkFileCap, Bytes: 1023*kb*kb*kb + 1000*kb*kb, more: true},
	}}
	th := theme.New(theme.Default(), true)
	want := [][2]string{{"...", "..."}, {"-", "-"}, {"3", "12 B"}, {"10000+", "1024.0 GB+"}}
	for cols := 1; cols <= 120; cols++ {
		rows := n.Rows(th, cols, 5)
		items, size, _ := columns(cols)
		header := ansi.Strip(rows[0])
		for i, w := range want {
			row := ansi.Strip(rows[i+1])
			if len(row) != cols {
				t.Fatalf("%d columns: row is %d wide: %q", cols, len(row), row)
			}
			if end := strings.Index(header, "ITEMS") + len("ITEMS"); items && !strings.HasSuffix(row[:end], " "+w[0]) {
				t.Errorf("%d columns: want items %q ending under the header:\n%s\n%s", cols, w[0], header, row)
			}
			if end := strings.Index(header, "SIZE") + len("SIZE"); size && !strings.HasSuffix(row[:end], " "+w[1]) {
				t.Errorf("%d columns: want size %q ending under the header:\n%s\n%s", cols, w[1], header, row)
			}
		}
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(ents []Entry) []string {
	out := make([]string, len(ents))
	for i, e := range ents {
		out[i] = e.Name
	}
	return out
}

// A page leaves one entry of the last one on screen, stops at the ends, and works while
// searching too.
func TestPagesInTheList(t *testing.T) {
	t.Parallel()
	const rows = 4 // of the list
	n := New(numbered(t, 20))
	for _, searching := range []bool{false, true} {
		if searching {
			_, _ = n.HandleKey("ctrl+s", rows)
		}
		for i, step := range []struct {
			key  string
			want int
		}{
			{"pgup", 0}, {"pgdown", 3}, {"PgDown", 6}, {"pgup", 3}, {"end", 19}, {"pgdown", 19}, {"down", 19}, {"pgup", 16},
			{"home", 0}, {"up", 0},
		} {
			if _, ok := n.HandleKey(step.key, rows); !ok || n.Cursor() != step.want {
				t.Errorf("searching %v, step %d: %s leads to %d, want %d", searching, i, step.key, n.Cursor(), step.want)
			}
		}
		if n.Filter() != "" {
			t.Errorf("moving typed %q", n.Filter())
		}
	}
	empty := New(t.TempDir())
	for _, k := range []string{"up", "down", "pgup", "pgdown", "home", "end"} {
		if _, ok := empty.HandleKey(k, rows); !ok || empty.Cursor() != 0 {
			t.Errorf("%s in an empty directory leads to %d", k, empty.Cursor())
		}
	}
}

func TestTheSearchFindsWords(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, d := range []string{"Família 2025", "Photos of 2025", "Old Photos", "phone"} {
		mustMkdir(t, filepath.Join(root, d))
	}
	for typed, want := range map[string]string{
		"familia": "Família 2025", "2025 photos": "Photos of 2025", "PHOTO": "Old Photos|Photos of 2025", "photos old x": "", "": "Família 2025|Old Photos|phone|Photos of 2025",
	} {
		n := New(root)
		_, _ = n.HandleKey("ctrl+s", 10)
		for _, r := range typed {
			_, _ = n.HandleKey(strings.Replace(string(r), " ", "space", 1), 10)
		}
		if got := strings.Join(names(n.Visible()), "|"); got != want || n.Len() != len(n.Visible()) {
			t.Errorf("%q finds %q, want %q; Len is %d", typed, got, want, n.Len())
		}
	}
}

// The cursor stays on its directory while that is visible, whatever is typed or shown.
func TestTheCursorStaysOnItsDirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, d := range []string{".cache", "a log", "books", "catalog", "log", "zoo"} {
		mustMkdir(t, filepath.Join(root, d))
	}
	n := New(root)
	for i, step := range []struct{ key, want string }{
		{"end", "zoo"}, {"ctrl+h", "zoo"}, {"ctrl+h", "zoo"}, {"ctrl+s", "zoo"}, {"o", "zoo"},
		{"backspace", "zoo"}, {"l", "log"}, // the name that fits best, not the first that does
		{"backspace", "log"}, {"up", "catalog"}, {"l", "catalog"}, {"o", "catalog"}, {"esc", "catalog"},
		{"ctrl+s", "catalog"}, {"b", "books"}, {"ctrl+s", "books"}, {"esc", "books"},
	} {
		_, _ = n.HandleKey(step.key, 10)
		if e, _ := n.Selected(); e.Name != step.want {
			t.Fatalf("step %d: after %s the cursor is on %q, want %q", i, step.key, e.Name, step.want)
		}
	}
}
