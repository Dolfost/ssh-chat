package terminal

import "io"

// Overlay is a full-screen view on the terminal's alternate screen, such as
// an image. While it is shown, key presses go to Key instead of the input
// line and whatever is written to the terminal is held back until it closes.
// Leaving the alternate screen brings the chat back exactly as it was, with
// nothing of the overlay left in the scrollback.
type Overlay struct {
	// Draw returns the content for a screen of the given size. It is called
	// when the overlay opens, when Key asks for it, and on resize.
	Draw func(width, height int) []byte
	// Key handles a key press, a rune or one of the Key constants, and says
	// what becomes of the overlay. Without it any key closes the overlay.
	// Losing the keyboard focus closes it without asking.
	Key func(key rune) OverlayAction
	// Cleanup, if set, is written before the alternate screen is left.
	Cleanup []byte
}

// OverlayAction is what an Overlay's Key function wants done after a key.
type OverlayAction int

const (
	OverlayClose  OverlayAction = iota // back to the chat
	OverlayKeep                        // nothing changed
	OverlayRedraw                      // call Draw again
)

// Keys an Overlay's Key function may receive besides plain runes.
const (
	KeyUp    rune = keyUp
	KeyDown  rune = keyDown
	KeyLeft  rune = keyLeft
	KeyRight rune = keyRight
)

const (
	// Alternate screen, cleared, cursor hidden, focus changes reported.
	overlayEnter = "\x1b[?1049h\x1b[2J\x1b[H\x1b[?25l\x1b[?1004h"
	overlayClear = "\x1b[2J\x1b[H"
	overlayLeave = "\x1b[?1004l\x1b[?25h\x1b[?1049l"
)

// ShowOverlay puts o on the screen, replacing an overlay that is already
// shown.
func (t *Terminal) ShowOverlay(o *Overlay) {
	t.lock.Lock()
	defer t.lock.Unlock()

	if t.overlay == nil {
		io.WriteString(t.c, overlayEnter)
	}
	t.overlay = o
	t.drawOverlay()
}

// HideOverlay closes the overlay, if one is shown, and writes out what was
// held back meanwhile.
func (t *Terminal) HideOverlay() {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.hideOverlay()
}

// HasOverlay reports whether an overlay is shown.
func (t *Terminal) HasOverlay() bool {
	t.lock.Lock()
	defer t.lock.Unlock()
	return t.overlay != nil
}

func (t *Terminal) drawOverlay() {
	// t.lock must be held at this point
	buf := []byte(overlayClear)
	if t.overlay.Draw != nil {
		buf = append(buf, t.overlay.Draw(t.termWidth, t.termHeight)...)
	}
	t.c.Write(buf)
}

func (t *Terminal) hideOverlay() {
	// t.lock must be held at this point
	if t.overlay == nil {
		return
	}
	t.c.Write(append(append([]byte{}, t.overlay.Cleanup...), overlayLeave...))
	t.overlay = nil
	if held := t.held; len(held) > 0 {
		t.held = nil
		t.write(held)
	}
}

// overlayKey passes a key press to the overlay.
func (t *Terminal) overlayKey(key rune) {
	// t.lock must be held at this point
	switch key {
	case keyFocusIn:
		return
	case keyFocusOut:
		t.hideOverlay()
		return
	}
	o := t.overlay
	action := OverlayClose
	if o.Key != nil {
		t.lock.Unlock()
		action = o.Key(key)
		t.lock.Lock()
	}
	if t.overlay != o {
		// Replaced or closed from inside Key.
		return
	}
	switch action {
	case OverlayClose:
		t.hideOverlay()
	case OverlayRedraw:
		t.drawOverlay()
	}
}

// ReplacePrompt sets the prompt and, unlike SetPrompt, repaints the input
// line if one is on the screen, so the change shows at once.
func (t *Terminal) ReplacePrompt(prompt string) {
	t.lock.Lock()
	defer t.lock.Unlock()

	t.prompt = []rune(prompt)
	if t.overlay != nil || (t.cursorX == 0 && t.cursorY == 0) {
		// Nothing of ours is on the screen; the next ReadLine paints it.
		return
	}
	t.clearAndRepaintLinePlusNPrevious(t.maxLine)
	t.c.Write(t.outBuf)
	t.outBuf = t.outBuf[:0]
}

// WriteRaw sends bytes to the client as they are, leaving the input line
// alone: for escape sequences that draw nothing, such as setting the
// clipboard.
func (t *Terminal) WriteRaw(buf []byte) (int, error) {
	t.lock.Lock()
	defer t.lock.Unlock()
	return t.c.Write(buf)
}

// Size returns the terminal's size in cells.
func (t *Terminal) Size() (width, height int) {
	t.lock.Lock()
	defer t.lock.Unlock()
	return t.termWidth, t.termHeight
}
