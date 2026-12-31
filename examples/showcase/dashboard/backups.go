package dashboard

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/CeeSmag/dashygotui"
)

// Table is a list of things in columns, each thing an R.
type Table[R any] = dashygotui.Table[State, R]

// Backup is one of the backups that the showcase pretends to have made.
type Backup struct {
	ID     int
	Made   time.Time
	GB     float64
	Reason string // why it failed, or ""
}

// Result is how it went.
func (b Backup) Result() dashygotui.Status {
	if b.Reason != "" {
		return dashygotui.Status{Tone: dashygotui.ToneDanger, Text: "Failed"}
	}
	return dashygotui.Status{Tone: dashygotui.ToneGood, Text: "Good"}
}

// vault is where the backups are. Nothing of it touches this computer.
type vault struct {
	mu      sync.Mutex
	next    int
	backups []Backup // the newest first
}

// withBackups gives every state of cfg the backups there are. Another is made now and then.
func withBackups(cfg dashygotui.Config[State]) dashygotui.Config[State] {
	v, poll, start := &vault{}, cfg.Poll, time.Now()
	for i := range 24 {
		v.make(start.Add(time.Duration(i-23) * 6 * time.Hour))
	}
	cfg.Initial.vault = v
	cfg.Poll = func(ctx context.Context) (State, error) {
		s, err := poll(ctx)
		s.vault, s.Backups = v, v.list(time.Now())
		return s, err
	}
	return cfg
}

// DeleteBackup deletes one of them.
func (s State) DeleteBackup(id int) (string, error) {
	s.vault.mu.Lock()
	defer s.vault.mu.Unlock()
	s.vault.backups = slices.DeleteFunc(slices.Clone(s.vault.backups), func(b Backup) bool { return b.ID == id })
	return "The backup is deleted.", nil
}

// list returns them, after a new one if the last is some time ago.
func (v *vault) list(now time.Time) []Backup {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.backups) == 0 || now.Sub(v.backups[0].Made) > 15*time.Second {
		v.make(now)
	}
	return v.backups
}

func (v *vault) make(at time.Time) {
	v.next++
	b := Backup{ID: v.next, Made: at, GB: 34 + float64(v.next)/5}
	if v.next%7 == 0 {
		b.Reason = `The disk "usb-backup" was not there when the backup was due`
	}
	v.backups = append([]Backup{b}, v.backups...)
}
