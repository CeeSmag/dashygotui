package browse

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

// The limits of one recursive walk, so that a huge tree costs a bounded amount
// of work: the regular files it counts, and the entries of any kind it visits.
const (
	walkFileCap  = 10000
	walkEntryCap = 20000
)

// readEntries is how many entries of a directory are read at a time. A cancelled
// walk ends within one such read, however large the directory is.
const readEntries = 256

// dirStats is what a walk found: files and bytes are -1 when nothing could be
// read, and more is set when the walk was cut off with entries left over.
type dirStats struct {
	files int64
	bytes int64
	more  bool
}

// walkFunc counts the tree under root. It reports false when ctx ended it.
type walkFunc func(ctx context.Context, root string) (dirStats, bool)

// The limits of one batch of walks, which reach the host together: how long it
// may go on starting walks, and how many directories it takes on.
const (
	batchTime = 100 * time.Millisecond
	batchDirs = 4096
)

// uncountedDir is a directory to count, and its place in the listing.
type uncountedDir struct {
	at   int
	path string
}

// countBatch counts dirs in order, and returns what it found for as many of them
// as it got to before the time was up or ctx ended.
func countBatch(ctx context.Context, dirs []uncountedDir, count walkFunc, now func() time.Time) []dirStats {
	var found []dirStats
	end := now().Add(batchTime)
	for _, d := range dirs {
		st, done := count(ctx, d.path)
		if !done {
			break
		}
		found = append(found, st)
		if !now().Before(end) {
			break
		}
	}
	return found
}

// statsKey is the cache key of the directory at path, last changed at mod.
func statsKey(path string, mod time.Time) string {
	return path + "\x00" + mod.UTC().Format(time.RFC3339Nano)
}

// walkStats is the [walkFunc] that reads the disk, within the limits above.
func walkStats(ctx context.Context, root string) (dirStats, bool) {
	return walkWithin(ctx, root, walkFileCap, walkEntryCap)
}

func walkWithin(ctx context.Context, root string, fileCap, entryCap int64) (dirStats, bool) {
	w := walker{fileCap: fileCap, entryCap: entryCap, dirs: []string{root}}
	for len(w.dirs) > 0 && !w.stats.more {
		last := len(w.dirs) - 1
		dir := w.dirs[last]
		w.dirs = w.dirs[:last]
		if err := w.read(ctx, dir); err != nil {
			if ctx.Err() != nil {
				return dirStats{}, false
			}
			w.failed = true // count what can be read
		}
	}
	if w.failed && w.stats.files == 0 && !w.stats.more {
		return dirStats{files: -1, bytes: -1}, true
	}
	return w.stats, true
}

// walker is one walk under way.
type walker struct {
	fileCap, entryCap int64

	dirs    []string // found and not read yet
	visited int64
	stats   dirStats
	failed  bool // something could not be read
}

// read adds the entries of dir, stopping at a limit or when ctx ends.
func (w *walker) read(ctx context.Context, dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // only read from: nothing can be lost
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		ents, err := f.ReadDir(readEntries)
		for _, e := range ents {
			if err := ctx.Err(); err != nil {
				return err
			}
			if w.visited == w.entryCap {
				w.stats.more = true
				return nil
			}
			w.visited++
			if e.IsDir() {
				w.dirs = append(w.dirs, filepath.Join(dir, e.Name()))
				continue
			}
			if !e.Type().IsRegular() {
				continue
			}
			if w.stats.files == w.fileCap {
				w.stats.more = true
				return nil
			}
			info, ierr := e.Info()
			if ierr != nil {
				w.failed = true // it has gone, or may not be looked at
				continue
			}
			w.stats.files++
			w.stats.bytes += info.Size()
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
