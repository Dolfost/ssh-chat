package sshchat

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"

	"github.com/shazow/ssh-chat/chat/message"
	"github.com/shazow/ssh-chat/sshd"
	"github.com/shazow/ssh-chat/sshd/terminal"
)

// Keys of a chat session, besides the line editor's own.
const (
	keyCancel    = 3  // Ctrl+C
	keyCancelAlt = 7  // Ctrl+G
	keyOpen      = 15 // Ctrl+O
	keyOlder     = 18 // Ctrl+R
	keyNewer     = 20 // Ctrl+T
	keyPaste     = 22 // Ctrl+V
	keyCopy      = 25 // Ctrl+Y
)

const keysHelp = `Keys:
   Ctrl+R, Ctrl+T  Pick a message, older or newer. Type and press Enter to reply to it.
   Ctrl+Y          Copy the picked message, or the last one, to your clipboard.
   Ctrl+O          Show the picked image, or the last one. Arrows browse, any other key hides it.
   Ctrl+C          Drop the pick.
Sending an image: ssh -p PORT NAME@HOST img < FILE (the ssh-chat-paste helper does it from the clipboard, for a Ctrl+V binding).`

const pasteHelp = "An image cannot be pasted into the terminal itself: send it with `ssh -p PORT NAME@HOST img < FILE`, or bind Ctrl+V to the ssh-chat-paste helper."

// promptPickLen is how much of a picked message the prompt shows.
const promptPickLen = 32

// session is one user's terminal in the chat: what the keys do there, which
// message is picked for a reply, and the image viewer.
type session struct {
	host *Host
	user *message.User
	term *sshd.Terminal

	mu   sync.Mutex
	pick *message.PublicMsg // the message the next line replies to
}

// prompt renders the input prompt: the user's name, and the picked message
// when there is one.
func (s *session) prompt() string {
	pick := s.picked()
	if pick == nil {
		return GetPrompt(s.user)
	}
	name := s.user.Name()
	quote := "re " + message.Shorten(pick.From().Name()+": "+pick.Text(), promptPickLen)
	if theme := s.user.Config().Theme; theme != nil {
		name = theme.ColorName(s.user)
		quote = theme.ColorSys(quote)
	}
	return fmt.Sprintf("[%s %s] ", name, quote)
}

func (s *session) picked() *message.PublicMsg {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pick
}

// setPick changes the picked message (nil for none) and shows it.
func (s *session) setPick(m *message.PublicMsg) {
	s.mu.Lock()
	changed := s.pick != m
	s.pick = m
	s.mu.Unlock()
	if changed {
		s.term.ReplacePrompt(s.prompt())
	}
}

// takePick returns the picked message and drops the pick, for the line that
// was just entered. The prompt is painted anew after every line anyway.
func (s *session) takePick() *message.PublicMsg {
	s.mu.Lock()
	pick := s.pick
	s.pick = nil
	s.mu.Unlock()
	if pick != nil {
		s.term.SetPrompt(s.prompt())
	}
	return pick
}

// step moves the pick through the messages this user can still reach:
// towards older ones for dir < 0, newer ones otherwise. Past the newest
// there is no pick.
func (s *session) step(dir int) {
	msgs := s.host.Recent(s.user)
	at := len(msgs)
	if pick := s.picked(); pick != nil {
		for i := range msgs {
			if msgs[i].ID() == pick.ID() {
				at = i
				break
			}
		}
	}
	at += dir
	switch {
	case len(msgs) == 0 || at >= len(msgs):
		s.setPick(nil)
	case at < 0:
		// Already at the oldest.
	default:
		s.setPick(&msgs[at])
	}
}

// say tells the user something, in the chat's own voice.
func (s *session) say(format string, args ...interface{}) {
	s.user.Send(message.NewSystemMsg(fmt.Sprintf(format, args...), s.user))
}

// copyPick puts the text of the picked message, or of the last one, on the
// user's clipboard. OSC 52 asks the terminal to do it, so this works where
// there is nothing to select text with.
func (s *session) copyPick() {
	pick := s.picked()
	if pick == nil {
		msgs := s.host.Recent(s.user)
		if len(msgs) == 0 {
			s.say("Nothing to copy.")
			return
		}
		pick = &msgs[len(msgs)-1]
	}
	text := pick.Text()
	s.term.WriteRaw([]byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"))
	s.setPick(nil)
	s.say("Copied: %s", message.Shorten(text, 40))
}

// openPick shows the image of the picked message, or the last image.
func (s *session) openPick() {
	store := s.host.images
	var img *Image
	if pick := s.picked(); pick != nil && pick.Image() != 0 {
		if img = store.Get(pick.Image()); img == nil {
			s.say("Image #%d is not kept any more.", pick.Image())
			return
		}
	} else if img = store.Latest(); img == nil {
		s.say("No images yet.")
		return
	}
	s.view(img)
}

// protocol is how this user's terminal draws images.
func (s *session) protocol() string {
	switch p := s.user.Config().Images; p {
	case ImagesITerm, ImagesKitty, ImagesOff:
		return p
	}
	term := strings.ToLower(s.term.Term())
	if strings.Contains(term, "kitty") || strings.Contains(term, "ghostty") {
		return ImagesKitty
	}
	return ImagesITerm
}

// view shows img on the alternate screen until a key is pressed or the
// window loses the focus. Nothing of it stays in the scrollback.
func (s *session) view(img *Image) {
	proto := s.protocol()
	if proto == ImagesOff {
		s.say("Images are off for you, see /images.")
		return
	}
	store := s.host.images
	// Keys come from the reader, a redraw may also come from a resize.
	var mu sync.Mutex
	overlay := &terminal.Overlay{
		Draw: func(cols, rows int) []byte {
			mu.Lock()
			defer mu.Unlock()
			return s.draw(img, proto, cols, rows)
		},
		Key: func(key rune) terminal.OverlayAction {
			mu.Lock()
			defer mu.Unlock()
			var other *Image
			switch key {
			case terminal.KeyLeft, terminal.KeyUp, 'h', 'k', 'p':
				other = store.Step(img.ID, -1)
			case terminal.KeyRight, terminal.KeyDown, 'l', 'j', 'n':
				other = store.Step(img.ID, 1)
			default:
				return terminal.OverlayClose
			}
			if other == nil {
				return terminal.OverlayKeep
			}
			img = other
			return terminal.OverlayRedraw
		},
	}

	if proto == ImagesKitty {
		overlay.Cleanup = []byte(kittyClear)
	}
	s.term.ShowOverlay(overlay)
}

// draw renders img for a screen of cols by rows: the picture centred, a line
// about it at the bottom and its number in the corner.
func (s *session) draw(img *Image, proto string, cols, rows int) []byte {
	// Without the window's pixel size, assume cells on the narrow side, so
	// the picture comes out a little small rather than too tall.
	cellW, cellH := s.term.CellSize()
	ratio := 1.8
	if cellW > 0 && cellH > 0 {
		ratio = cellH / cellW
	}
	body := rows - 1
	width := fitWidth(img.Width, img.Height, cols, body, ratio, cellW)
	height := int(float64(width)*float64(img.Height)/float64(img.Width)/ratio + 0.999)

	var buf bytes.Buffer
	row, col := (body-height)/2+1, (cols-width)/2+1
	if row < 1 {
		row = 1
	}
	fmt.Fprintf(&buf, "\x1b[%d;%dH", row, col)
	switch proto {
	case ImagesKitty:
		buf.WriteString(kittyClear)
		if data, err := img.PNG(); err != nil {
			fmt.Fprintf(&buf, "Cannot show this image: %s", err)
		} else {
			buf.Write(renderKitty(data, width))
		}
	default:
		buf.Write(renderITerm(img.Portable(), width))
	}

	n, of := s.host.images.Position(img.ID)
	status := fmt.Sprintf("#%d %s: %s", img.ID, img.From, img.Describe())
	if of > 1 {
		status += fmt.Sprintf("  %d/%d, arrows browse", n, of)
	}
	status += "  any key hides"
	if r := []rune(status); len(r) > cols-1 && cols > 1 {
		status = string(r[:cols-1])
	}
	fmt.Fprintf(&buf, "\x1b[%d;1H%s%s%s", rows, message.Dim, status, message.Reset)

	// Its number in the top right corner, over the picture if it reaches that
	// far: the one to quote for /view, and the place to look while browsing.
	if corner := fmt.Sprintf(" #%d ", img.ID); len(corner) <= cols {
		fmt.Fprintf(&buf, "\x1b[1;%dH%s%s%s", cols-len(corner)+1, message.Invert, corner, message.Reset)
	}
	return buf.Bytes()
}

// keys wraps the terminal's completion callback with the session's own keys.
func (s *session) keys(complete func(string, int, rune) (string, int, bool)) func(string, int, rune) (string, int, bool) {
	return func(line string, pos int, key rune) (string, int, bool) {
		switch key {
		case keyOlder:
			s.step(-1)
		case keyNewer:
			s.step(1)
		case keyCancel, keyCancelAlt:
			s.setPick(nil)
		case keyCopy:
			s.copyPick()
		case keyOpen:
			s.openPick()
		case keyPaste:
			s.say(pasteHelp)
		default:
			return complete(line, pos, key)
		}
		return "", 0, false
	}
}
