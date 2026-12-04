package sshchat

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/shazow/rateio"
	"github.com/shazow/ssh-chat/chat"
	"github.com/shazow/ssh-chat/chat/message"
	"github.com/shazow/ssh-chat/internal/sanitize"
	"github.com/shazow/ssh-chat/set"
	"github.com/shazow/ssh-chat/sshd"
)

// A terminal carries text, so images take another road: a second connection
// with the same key that runs a command instead of joining the room.
//
//	ssh -p PORT NAME@HOST img [-n FILENAME] [CAPTION] < FILE
//	                                              send an image to the room
//	ssh -p PORT NAME@HOST get ID > FILE           fetch an image back
//
// The key says who is asking: the command acts as the room member who joined
// with it, so one has to be in the room first.

const execUsage = `usage: img [-n FILENAME] [CAPTION] < FILE
                              send an image to the room (png, jpeg, gif, webp);
                              FILENAME is shown with it, %20 for a space
       get ID > FILE          fetch image number ID
`

// execTimeout bounds a command, the upload included.
const execTimeout = 2 * time.Minute

// captionLen is how long an image's caption may be, nameLen its file name.
const captionLen = 200
const nameLen = 48

// Exec runs the command of a session that asked for one instead of a shell,
// then ends the session.
func (h *Host) Exec(term *sshd.Terminal, command string) {
	timeout := time.AfterFunc(execTimeout, func() { term.Close() })
	defer timeout.Stop()

	err := h.exec(term, strings.Fields(command))
	if err == nil {
		term.Exit(0)
		return
	}
	fmt.Fprintf(term.Channel.Stderr(), "ssh-chat: %s\n", err)
	logger.Debugf("[%s] Command %q failed: %s", term.Conn.RemoteAddr(), command, err)
	term.Exit(1)
}

func (h *Host) exec(term *sshd.Terminal, args []string) error {
	if len(args) == 0 {
		return errors.New("no command\n" + execUsage)
	}
	switch args[0] {
	case "img":
		member, err := h.memberOf(term.Conn)
		if err != nil {
			return err
		}
		args = args[1:]
		name := ""
		if len(args) >= 2 && args[0] == "-n" {
			name, args = cleanName(args[1]), args[2:]
		}
		err = h.execImg(term, member, name, strings.Join(args, " "))
		if err != nil {
			// The paste was most likely a key press in the chat window:
			// that is where the reason has to show up.
			member.Send(message.NewSystemMsg(fmt.Sprintf("Image not sent: %s.", err), member.User))
		}
		return err
	case "get":
		if _, err := h.memberOf(term.Conn); err != nil {
			return err
		}
		if len(args) != 2 {
			return errors.New("which image?\n" + execUsage)
		}
		id, _ := strconv.Atoi(strings.TrimPrefix(args[1], "#"))
		img := h.images.Get(id)
		if img == nil {
			return fmt.Errorf("no image %s (it may be too old to be kept)", args[1])
		}
		_, err := term.Channel.Write(img.Data)
		return err
	}
	return fmt.Errorf("unknown command %q\n%s", args[0], execUsage)
}

// execImg reads an image from the session and sends it to the room as member.
func (h *Host) execImg(term *sshd.Terminal, member *chat.Member, name, caption string) error {
	max := h.images.MaxBytes()
	if max == 0 {
		return ErrImagesDisabled
	}
	if member.IsMuted() {
		return errors.New("you are muted")
	}
	fingerprint := sshd.Fingerprint(term.Conn.PublicKey())
	if !h.uploadAllowed(fingerprint) {
		return errors.New("too many images at once, wait a little")
	}

	data, err := io.ReadAll(io.LimitReader(term.Channel, int64(max)+1))
	if err != nil {
		return err
	}
	img, err := h.images.Add(data, member.Name(), name)
	if err != nil {
		return err
	}

	label := img.Label()
	if caption = message.Shorten(strings.Map(printable, caption), captionLen); caption != "" {
		label += " " + caption
	}
	h.HandleMsg(message.NewImageMsg(label, img.ID, member.User))
	fmt.Fprintf(term.Channel, "#%d\n", img.ID)
	return nil
}

// memberOf finds the room member a connection speaks for: the one who
// joined with the same public key. Should several have, the one whose name
// the connection asked for is preferred.
func (h *Host) memberOf(conn sshd.Connection) (*chat.Member, error) {
	key := conn.PublicKey()
	if key == nil {
		return nil, errors.New("commands need a public key: connect with the key you joined the chat with")
	}
	fingerprint := sshd.Fingerprint(key)
	name := sanitize.Name(conn.Name())

	var found *chat.Member
	h.Members.Each(func(_ string, item set.Item) error {
		member, ok := item.Value().(*chat.Member)
		if !ok {
			return nil
		}
		id, ok := member.Identifier.(*Identity)
		if !ok || id.PublicKey() == nil || sshd.Fingerprint(id.PublicKey()) != fingerprint {
			return nil
		}
		if found == nil || member.ID() == name {
			found = member
		}
		return nil
	})
	if found == nil {
		return nil, errors.New("you are not in the chat: join it first, with this key")
	}
	return found, nil
}

// uploadAllowed counts an image sent with the given key against that key's
// rate, and reports whether it is within it.
func (h *Host) uploadAllowed(fingerprint string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	limit, ok := h.uploads[fingerprint]
	if !ok {
		limit = rateio.NewSimpleLimiter(5, 10*time.Second)
		h.uploads[fingerprint] = limit
	}
	return limit.Count(1) == nil
}

// printable drops control characters, for text that comes from a command
// line rather than through the terminal.
func printable(r rune) rune {
	if r < ' ' || r == 0x7f {
		return ' '
	}
	return r
}

// cleanName turns the file name given to img into what is shown: a command
// line is split at spaces, so the name comes percent-encoded, and only its
// last path element is anybody's business.
func cleanName(raw string) string {
	name, err := url.PathUnescape(raw)
	if err != nil {
		name = raw
	}
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = message.Shorten(strings.Map(printable, name), nameLen)
	if name == "." || name == "/" {
		return ""
	}
	return name
}
