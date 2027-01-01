// Package views tells the library's own addons where the user is, which a Context does not.
package views

// Where is kept by each dashboard, as its [dashygotui.Local] of this type with an empty key.
type Where struct {
	// In reports whether the view or window with that ID is open: on screen, or beneath one
	// that was opened from it.
	In func(id string) bool
	// Way is Context.RowRef for a text that stays while the user moves on: the whole way to
	// the row, from the tab.
	Way func(id string) string
	// Named is a text with the rows it names as {row:id} written as Context.RowRef does.
	Named func(text string) string
	// PopUps is how many pop-ups are open, as Context.ModalDepth is, but without the question
	// whether to leave.
	PopUps func() int
	// Again has the pop-up on screen, or else the view, take the key that is being pressed for the
	// one that opened it: pressed twice, or held down, it does nothing for a moment.
	Again func()
	// Anew says that the pop-up on screen has just turned to something else, such as how work has
	// ended. Unless a key has done that, it counts as one that has opened by itself now.
	Anew func()
	// Moves says that the pop-up on screen shows how the task with that tag goes, with something
	// that moves. It is drawn ten times a second then, once that is under way for work.Slow.
	Moves func(tag string)
}
