package dashygotui

import tea "charm.land/bubbletea/v2"

// Modal is a pop-up drawn centred over the current page and given every key
// press while it is open. State lives in the modal value itself.
//
// Open one with [Context.OpenModal], or over another with [Context.PushModal].
// Close it with [Context.PopModal] when the user backs out and with
// [Context.CloseModal] when the work is done. One that is a question for
// [Context.Ask] calls [Context.Accept] when the user says yes.
//
// The modal package provides ready-made edit, confirm, typed-phrase, notice,
// choice and slider modals.
type Modal[S any] interface {
	// HandleKey handles one key press and returns an optional command.
	HandleKey(ctx *Context[S], msg tea.KeyPressMsg) tea.Cmd
	// Render returns the rows of the pop-up box for a terminal of the given
	// size. The dashboard centres and clips it; it need not fill the screen.
	Render(ctx *Context[S], size Size) []string
}

// ScrollableModal is implemented by modals whose body scrolls with the arrow,
// page, home and end keys.
type ScrollableModal[S any] interface {
	Modal[S]
	// ScrollMax is the largest scroll offset for a terminal of the given size. It is
	// asked for before the modal is scrolled and after every message, so keep it cheap.
	ScrollMax(ctx *Context[S], size Size) int
}

// PasteModal is implemented by modals with a text field, for what the user pastes with
// the terminal's own key. Without it a paste does nothing: it is never handed over as
// key presses, so that a line break in it accepts nothing.
type PasteModal[S any] interface {
	Modal[S]
	// HandlePaste takes the text that was pasted while the modal is the one on screen, and
	// returns an optional command. The text is as it was copied: it may be long, end in a
	// line break and have control characters in it.
	HandlePaste(ctx *Context[S], text string) tea.Cmd
}

// ResultModal is implemented by modals that want to see the result of a
// background task, such as an editor that shows a validation error. While it is
// open it is offered the result of every task that was started without a then
// (see [Context.RunTask]), its own or not: go by the Tag. The result of a task
// with a then goes there and nowhere else.
//
// The modal that started the task, by a key or in OnResult, is offered the result
// first. If it has been closed since, it gets it all the same, after the hooks and the
// footer have had it: what an editor has saved is saved, whether or not the user has
// waited. It is not shown again, and what it returns as handled does not count.
type ResultModal[S any] interface {
	Modal[S]
	// OnResult may consume the result. When handled is true no other modal and no
	// [Hook] sees it, and the footer does not show it. A modal under another one is
	// asked too, after those above it; closing itself then leaves the ones above it open.
	OnResult(ctx *Context[S], res TaskResult) (handled bool, cmd tea.Cmd)
}
