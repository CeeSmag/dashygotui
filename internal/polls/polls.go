// Package polls numbers the polls of a dashboard, so that the library's settings can tell
// whether the state was read before or after they saved something.
package polls

// Count is kept by each dashboard, as its [dashygotui.Local] of this type with an empty
// key. A change that was saved, and a refresh asked for, is in the state once Seen has
// reached what Next was then.
type Count struct {
	Last int // the newest poll that has begun; the first is 1
	Seen int // the one that has brought the state
	Next int // the first one to begin after the last refresh was asked for
}
