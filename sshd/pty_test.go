package sshd

import (
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestParseWinchRequest(t *testing.T) {
	// RFC 4254, 6.7: columns, rows, width and height in pixels.
	payload := ssh.Marshal(struct{ Cols, Rows, Width, Height uint32 }{148, 37, 888, 592})
	cols, rows, ok := parseWinchRequest(payload)
	if !ok || cols != 148 || rows != 37 {
		t.Errorf("got %dx%d (ok=%v), want 148x37", cols, rows, ok)
	}
	if _, _, ok := parseWinchRequest(payload[:6]); ok {
		t.Error("short request accepted")
	}
}

func TestTerminalCellSize(t *testing.T) {
	term := &Terminal{}
	term.setCell(ssh.Marshal(struct{ Cols, Rows, Width, Height uint32 }{148, 37, 888, 592}))
	if w, h := term.CellSize(); w != 6 || h != 16 {
		t.Errorf("got a %vx%v cell, want 6x16", w, h)
	}
	// A client that does not know its window's size in pixels says 0.
	term.setCell(ssh.Marshal(struct{ Cols, Rows, Width, Height uint32 }{148, 37, 0, 0}))
	if w, h := term.CellSize(); w != 0 || h != 0 {
		t.Errorf("got a %vx%v cell, want none", w, h)
	}
}
