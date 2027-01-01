// Package work is what the library's own addons tell the engine about the work they do, so
// that it can name it to a user who wants to leave or looks somewhere else, and show it to one who
// waits. How work that is under way is drawn, wherever that is, is here as well.
package work

import (
	"fmt"
	"time"
)

// Known is kept by each dashboard, as its [dashygotui.Local] of this type with an empty key.
type Known struct {
	// Ended is told when a list of jobs, or the check of one, has come to its end: why is
	// empty when all went well. The engine sees the end of a task by itself.
	Ended func(name, why string)

	jobs map[string]Job // by the tag of the task
	runs []func() Run
}

// Job is a task that the user knows by the name of its row.
type Job struct {
	Label      string
	MustFinish bool   // stopping it halfway leaves something broken
	Row        string // the ID of its row, which the engine opens again when it takes longer than Slow; "" for none
}

// AddJob says what the tasks with that tag are, before one is started.
func (k *Known) AddJob(tag string, j Job) {
	if k.jobs == nil {
		k.jobs = map[string]Job{}
	}
	k.jobs[tag] = j
}

// Job is what the task with that tag is, the zero Job when nobody has said.
func (k *Known) Job(tag string) Job { return k.jobs[tag] }

// Row is what a row of the library's own tells the help screen. It is the [dashygotui.Local] of
// this type with the row's ID as its key, filled in when the row is first drawn.
type Row struct {
	// Does says what opening the row does now, after the name of the key: "shows why it
	// failed". It is "" when it runs, as any row does.
	Does func() string
}

// Run is how a list of jobs stands that are done one after the other.
type Run struct {
	Label string
	View  string    // the ID of the window that shows it
	Where string    // "step 3 of 8" while a run is under way, or else ""
	Since time.Time // when the last job was done, which is only being looked at; zero before that
	Task  string    // the tag of the job that is being done
	Needs string    // the step that waits for the user, if one does; nothing is under way then
}

// Slow is how long something may take before the user is shown unasked that it goes on. What is
// over by then would only flicker.
const Slow = 500 * time.Millisecond

// Canceled is what the user reads of a job whose task has ended with ErrStopped, wherever that is said.
const Canceled = "canceled"

// AddRun says how to ask how a list stands. It is asked on the update loop.
func (k *Known) AddRun(stands func() Run) { k.runs = append(k.runs, stands) }

// Runs asks every list how it stands.
func (k *Known) Runs() []Run {
	runs := make([]Run, len(k.runs))
	for i, stands := range k.runs {
		runs[i] = stands()
	}
	return runs
}

// Took is how long something has taken, in a few characters: "0:42" or "1:07:30".
func Took(d time.Duration) string {
	sec := int(d / time.Second)
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}
