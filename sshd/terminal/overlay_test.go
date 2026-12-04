package terminal

import (
	"bytes"
	"strings"
	"testing"
)

func TestOverlay(t *testing.T) {
	c := &MockTerminal{
		// Ctrl+O opens; n redraws; Ctrl+D is the overlay's, not an EOF; the
		// focus coming back is nothing; the focus leaving closes.
		toSend: []byte("\x0fn\x04\x1b[I\x1b[Oafter\r"),
	}
	ss := NewTerminal(c, "> ")

	var keys []rune
	draws := 0
	overlay := &Overlay{
		Draw: func(w, h int) []byte {
			draws++
			return []byte("<picture>")
		},
		Key: func(key rune) OverlayAction {
			keys = append(keys, key)
			if key == 'n' {
				ss.Write([]byte("said meanwhile\n"))
				return OverlayRedraw
			}
			return OverlayKeep
		},
		Cleanup: []byte("<cleanup>"),
	}
	ss.AutoCompleteCallback = func(line string, pos int, key rune) (string, int, bool) {
		if key == 0x0f {
			ss.ShowOverlay(overlay)
		}
		return "", 0, false
	}

	line, err := ss.ReadLine()
	if err != nil {
		t.Fatal(err)
	}
	if line != "after" {
		t.Errorf("line after the overlay: got %q, want %q", line, "after")
	}
	if got, want := string(keys), "n\x04"; got != want {
		t.Errorf("keys the overlay saw: got %q, want %q", got, want)
	}
	if draws != 2 {
		t.Errorf("draws: got %d, want 2", draws)
	}
	if ss.HasOverlay() {
		t.Error("overlay still shown")
	}

	out := string(c.received)
	enter := strings.Index(out, overlayEnter)
	leave := strings.Index(out, "<cleanup>"+overlayLeave)
	held := strings.Index(out, "said meanwhile\r\n")
	if enter < 0 || leave < enter {
		t.Fatalf("overlay not entered and left in order: %q", out)
	}
	if held < leave {
		t.Errorf("output written during the overlay was not held until it closed: %q", out)
	}
	if n := strings.Count(out[enter:leave], "<picture>"); n != 2 {
		t.Errorf("picture drawn %d times inside the overlay, want 2", n)
	}
}

func TestOverlayAnyKeyCloses(t *testing.T) {
	c := &MockTerminal{toSend: []byte("\x0fxok\r")}
	ss := NewTerminal(c, "> ")
	ss.AutoCompleteCallback = func(line string, pos int, key rune) (string, int, bool) {
		if key == 0x0f {
			ss.ShowOverlay(&Overlay{})
		}
		return "", 0, false
	}
	line, err := ss.ReadLine()
	if err != nil {
		t.Fatal(err)
	}
	// The x closed the overlay and is not part of the line.
	if line != "ok" {
		t.Errorf("got %q, want %q", line, "ok")
	}
}

func TestReplacePrompt(t *testing.T) {
	c := &MockTerminal{toSend: []byte("abc\x12d\r")}
	ss := NewTerminal(c, "> ")
	ss.AutoCompleteCallback = func(line string, pos int, key rune) (string, int, bool) {
		if key == 0x12 {
			ss.ReplacePrompt("[re] ")
		}
		return "", 0, false
	}
	line, err := ss.ReadLine()
	if err != nil {
		t.Fatal(err)
	}
	if line != "abcd" {
		t.Errorf("got %q, want %q", line, "abcd")
	}
	// The line is repainted behind the new prompt.
	if !bytes.Contains(c.received, []byte("[re] abc")) {
		t.Errorf("prompt not repainted: %q", c.received)
	}
}
