// Package editor provides the full-screen terminal editor.
package editor

import (
	"strings"

	"github.com/gdamore/tcell/v2"

	"i/core"
	"i/internal/vim"
)

// Editor handles input and draws a single view. Drive it from one event loop.
type Editor struct {
	screen  tcell.Screen
	session *core.Session
	view    *core.View
	parser  vim.Parser
	frame   screenFrame
	options Options

	top, left    int
	softWrap     bool
	wrapTop      core.Position
	wrapGoal     int // Desired screen column plus one; zero means unset.
	prompt       rune
	promptCount  int
	command      string
	message      string
	listing      []core.BufferStatus
	pasting      bool
	paste        strings.Builder
	indentSpaces bool
	syntaxOff    bool
	syntax       *syntaxWorker
}

// Options configures an editor created by NewWithOptions. The zero value
// preserves the standalone editor's behavior.
type Options struct {
	// SingleBuffer restricts editor commands to the active buffer. It disables
	// file access and buffer switching through the editor, and lets :q return
	// to the host without saving or discarding text. It hides the unsaved marker
	// because persistence belongs to the host. It does not sandbox the host.
	SingleBuffer bool

	// RequestSave handles :w and Ctrl+S in SingleBuffer mode. The callback runs
	// on the editor event loop and can enqueue a host save. A nil callback keeps
	// saving unavailable. The editor never writes the buffer to a file in this mode.
	RequestSave func()

	// DisableForceQuit disables :q! independently of SingleBuffer.
	DisableForceQuit bool

	// SoftWrap starts with visual line wrapping enabled.
	SoftWrap bool
}

// New attaches the editor to an initialized screen and a view with an active
// buffer. The caller owns the screen and handles polling, resize, and flushing.
// Enable paste on the screen to forward bracketed paste events. Redraw after
// interrupts as well as input events: syntax updates can wake the event loop.
func New(screen tcell.Screen, view *core.View) *Editor {
	return NewWithOptions(screen, view, Options{})
}

// NewWithOptions is like New with explicit editor options.
func NewWithOptions(screen tcell.Screen, view *core.View, options Options) *Editor {
	return &Editor{screen: screen, session: view.Session(), view: view, options: options, softWrap: options.SoftWrap}
}

// Close stops background work. Call it when done with the editor, before
// releasing the screen. It does not close the screen or remove buffers.
func (e *Editor) Close() {
	if e.syntax != nil {
		e.syntax.close()
	}
}

// HandleEvent processes a key or paste event. A true result requests that the
// caller leave the editor; it does not close the screen or remove buffers.
// Other events, including resize, are left to the caller.
func (e *Editor) HandleEvent(event tcell.Event) (quit bool) {
	switch event := event.(type) {
	case *tcell.EventKey:
		return e.key(event)
	case *tcell.EventPaste:
		e.pasteEvent(event)
	}
	return false
}

// Run takes over the terminal until the editor requests exit or the screen
// stops delivering events, then restores it. The view must have an active
// buffer. The caller must release the terminal before calling Run.
func Run(view *core.View) error {
	screen, err := newEditorScreen()
	if err != nil {
		return err
	}
	if err := screen.Init(); err != nil {
		return err
	}
	defer screen.Fini()
	screen.EnablePaste()

	e := New(screen, view)
	defer e.Close()
	for {
		if !e.pasting {
			e.Draw()
			screen.Show()
		}
		// Draw once for a burst of already queued events (e.g. gg or key
		// repeat). Limit the batch so a busy queue can't starve rendering.
		for i := 0; i < 32; i++ {
			event := screen.PollEvent()
			if event == nil || e.HandleEvent(event) {
				return nil
			}
			if _, ok := event.(*tcell.EventResize); ok {
				screen.Sync()
			}
			if !screen.HasPendingEvent() {
				break
			}
		}
	}
}
