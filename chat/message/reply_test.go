package message

import (
	"strings"
	"testing"
)

func TestReply(t *testing.T) {
	foo := NewUser(SimpleID("foo"))
	bar := NewUser(SimpleID("bar"))

	first := NewPublicMsg("are   you coming\tto lunch", foo)
	second := NewPublicMsg("yes", bar)
	if first.ID() == second.ID() {
		t.Error("messages share an id")
	}
	if second.Reply() != nil || second.RenderQuote(nil) != "" {
		t.Error("plain message claims to be a reply")
	}

	reply := second.InReplyTo(first)
	if got, want := reply.String(), "bar: yes [re foo: are you coming to lunch]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := reply.RenderQuote(nil), "┌ foo: are you coming to lunch"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if second.Reply() != nil {
		t.Error("InReplyTo changed the original")
	}

	// A user sees the quote on a line of its own, above the answer.
	if got, want := foo.render(reply), "┌ foo: are you coming to lunch"+Newline+"└ bar: yes"+Newline; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := bar.render(reply), "┌ foo: are you coming to lunch"+Newline+"└ [bar] yes"+Newline; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// An answer to me rings like a mention.
	foo.SetHighlight("foo")
	cfg := foo.Config()
	cfg.Theme = MonoTheme
	foo.SetConfig(cfg)
	if got := foo.render(reply); !strings.HasSuffix(got, "bar: yes"+Bel+Newline) {
		t.Errorf("reply to me does not ring: %q", got)
	}
}

func TestShorten(t *testing.T) {
	for _, tc := range []struct {
		in   string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"exactly ten", 11, "exactly ten"},
		{"one two three", 8, "one two…"},
		{" spaces\r\n and   lines ", 40, "spaces and lines"},
		{"привіт як справи", 8, "привіт …"},
	} {
		if got := Shorten(tc.in, tc.n); got != tc.want {
			t.Errorf("Shorten(%q, %d): got %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}

func TestImageMsg(t *testing.T) {
	foo := NewUser(SimpleID("foo"))
	m := NewImageMsg("[img #7 png 3x2 80B]", 7, foo)
	if m.Image() != 7 {
		t.Errorf("image id: got %d, want 7", m.Image())
	}
	if got, want := m.String(), "foo: [img #7 png 3x2 80B]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if NewPublicMsg("hi", foo).Image() != 0 {
		t.Error("plain message claims an image")
	}
}
