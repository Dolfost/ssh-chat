package message

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// Message is an interface for messages.
type Message interface {
	Render(*Theme) string
	String() string
	Command() string
	Timestamp() time.Time
}

type MessageTo interface {
	Message
	To() *User
}

type MessageFrom interface {
	Message
	From() *User
}

func ParseInput(body string, from *User) Message {
	m := NewPublicMsg(body, from)
	cmd, isCmd := m.ParseCommand()
	if isCmd {
		return cmd
	}
	return m
}

// Msg is a base type for other message types.
type Msg struct {
	body      string
	timestamp time.Time
	// TODO: themeCache *map[*Theme]string
}

func NewMsg(body string) *Msg {
	return &Msg{
		body:      body,
		timestamp: time.Now(),
	}
}

// Render message based on a theme.
func (m Msg) Render(t *Theme) string {
	// TODO: Render based on theme
	// TODO: Cache based on theme
	return m.String()
}

func (m Msg) String() string {
	return m.body
}

func (m Msg) Command() string {
	return ""
}

func (m Msg) Timestamp() time.Time {
	return m.timestamp
}

// PublicMsg is any message from a user sent to the room.
type PublicMsg struct {
	Msg
	from *User

	id    uint64
	reply *Quote // the message this one answers, if any
	image int    // id of the image this message carries, 0 for none
}

// Quote is what a reply keeps of the message it answers.
type Quote struct {
	Name string // who wrote it
	Body string // what it said, shortened
}

const quoteLen = 60

var lastMsgID uint64

func NewPublicMsg(body string, from *User) PublicMsg {
	return PublicMsg{
		Msg: Msg{
			body:      body,
			timestamp: time.Now(),
		},
		from: from,
		id:   atomic.AddUint64(&lastMsgID, 1),
	}
}

// NewImageMsg is the public message that stands for an image in the room:
// its body is only a label, the picture itself stays with whoever keeps
// image number id and is shown on request.
func NewImageMsg(label string, id int, from *User) PublicMsg {
	m := NewPublicMsg(label, from)
	m.image = id
	return m
}

// ID is unique to the message for as long as the server runs.
func (m PublicMsg) ID() uint64 {
	return m.id
}

// Text is what the message says, without who said it.
func (m PublicMsg) Text() string {
	return m.body
}

// Image is the id of the image the message carries, 0 if it has none.
func (m PublicMsg) Image() int {
	return m.image
}

// Reply is the message this one answers, nil if it answers none.
func (m PublicMsg) Reply() *Quote {
	return m.reply
}

// InReplyTo returns the message as a reply to other.
func (m PublicMsg) InReplyTo(other PublicMsg) PublicMsg {
	m.reply = &Quote{
		Name: other.from.Name(),
		Body: Shorten(other.body, quoteLen),
	}
	return m
}

// Shorten cuts s down to one line of at most n characters.
func Shorten(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

// RenderQuote renders the line shown above a reply: who and what it
// answers. Empty when the message is not a reply. The answer itself goes
// under it behind RenderReplyMark, so the two read as one block and the
// message after them does not look like more of the answer:
//
//	┌ foo: are you coming to lunch
//	└ bar: in ten minutes
//	bar: save me a seat
func (m PublicMsg) RenderQuote(t *Theme) string {
	if m.reply == nil {
		return ""
	}
	s := fmt.Sprintf("┌ %s: %s", m.reply.Name, m.reply.Body)
	if t == nil {
		return s
	}
	return t.ColorSys(s)
}

// RenderReplyMark renders what a reply's own line starts with, indenting it
// under its quote. Empty when the message is not a reply.
func (m PublicMsg) RenderReplyMark(t *Theme) string {
	if m.reply == nil {
		return ""
	}
	if t == nil {
		return "└ "
	}
	return t.ColorSys("└") + " "
}

func (m PublicMsg) From() *User {
	return m.from
}

func (m PublicMsg) ParseCommand() (*CommandMsg, bool) {
	// Check if the message is a command
	if !strings.HasPrefix(m.body, "/") {
		return nil, false
	}

	// Parse
	// TODO: Handle quoted fields properly
	fields := strings.Fields(m.body)
	command, args := fields[0], fields[1:]
	msg := CommandMsg{
		PublicMsg: m,
		command:   command,
		args:      args,
	}
	return &msg, true
}

func (m PublicMsg) Render(t *Theme) string {
	if t == nil {
		// Not String(): what a reply answers is rendered apart, see
		// RenderQuote.
		return fmt.Sprintf("%s: %s", m.from.Name(), m.body)
	}

	return fmt.Sprintf("%s: %s", t.ColorName(m.from), m.body)
}

// RenderFor renders the message for other users to see.
func (m PublicMsg) RenderFor(cfg UserConfig) string {
	if cfg.Highlight == nil || cfg.Theme == nil {
		return m.Render(cfg.Theme)
	}

	if !cfg.Highlight.MatchString(m.body) {
		if cfg.Bell && m.reply != nil && cfg.Highlight.MatchString(m.reply.Name) {
			// An answer to me rings like a mention does.
			return m.Render(cfg.Theme) + Bel
		}
		return m.Render(cfg.Theme)
	}

	body := cfg.Highlight.ReplaceAllString(m.body, cfg.Theme.Highlight("${1}"))
	if cfg.Bell {
		body += Bel
	}
	return fmt.Sprintf("%s: %s", cfg.Theme.ColorName(m.from), body)
}

// RenderSelf renders the message for when it's echoing your own message.
func (m PublicMsg) RenderSelf(cfg UserConfig) string {
	if cfg.Theme == nil {
		return fmt.Sprintf("[%s] %s", m.from.Name(), m.body)
	}
	return fmt.Sprintf("[%s] %s", cfg.Theme.ColorName(m.from), m.body)
}

// String is the message on one line, as the room's log has it. What a reply
// answers goes last, so the line still starts with what was said.
func (m PublicMsg) String() string {
	if m.reply != nil {
		return fmt.Sprintf("%s: %s [re %s: %s]", m.from.Name(), m.body, m.reply.Name, m.reply.Body)
	}
	return fmt.Sprintf("%s: %s", m.from.Name(), m.body)
}

// EmoteMsg is a /me message sent to the room.
type EmoteMsg struct {
	Msg
	from *User
}

func NewEmoteMsg(body string, from *User) *EmoteMsg {
	return &EmoteMsg{
		Msg: Msg{
			body:      body,
			timestamp: time.Now(),
		},
		from: from,
	}
}

func (m EmoteMsg) From() *User {
	return m.from
}

func (m EmoteMsg) Render(t *Theme) string {
	return fmt.Sprintf("** %s %s", m.from.Name(), m.body)
}

func (m EmoteMsg) String() string {
	return m.Render(nil)
}

// PrivateMsg is a message sent to another user, not shown to anyone else.
type PrivateMsg struct {
	PublicMsg
	to *User
}

func NewPrivateMsg(body string, from *User, to *User) PrivateMsg {
	return PrivateMsg{
		PublicMsg: NewPublicMsg(body, from),
		to:        to,
	}
}

func (m PrivateMsg) To() *User {
	return m.to
}

func (m PrivateMsg) From() *User {
	return m.from
}

func (m PrivateMsg) Render(t *Theme) string {
	format := "[PM from %s] %s"
	if t == nil {
		return fmt.Sprintf(format, m.from.ID(), m.body)
	}
	s := fmt.Sprintf(format, m.from.Name(), m.body)
	return t.ColorPM(s)
}

func (m PrivateMsg) String() string {
	return m.Render(nil)
}

// SystemMsg is a response sent from the server directly to a user, not shown
// to anyone else. Usually in response to something, like /help.
type SystemMsg struct {
	Msg
	to *User
}

func NewSystemMsg(body string, to *User) *SystemMsg {
	return &SystemMsg{
		Msg: Msg{
			body:      body,
			timestamp: time.Now(),
		},
		to: to,
	}
}

func (m *SystemMsg) Render(t *Theme) string {
	if t == nil {
		return m.String()
	}
	return t.ColorSys(m.String())
}

func (m *SystemMsg) String() string {
	return fmt.Sprintf("-> %s", m.body)
}

func (m *SystemMsg) To() *User {
	return m.to
}

// AnnounceMsg is a message sent from the server to everyone, like a join or
// leave event.
type AnnounceMsg struct {
	Msg
}

func NewAnnounceMsg(body string) *AnnounceMsg {
	return &AnnounceMsg{
		Msg: Msg{
			body:      body,
			timestamp: time.Now(),
		},
	}
}

func (m AnnounceMsg) Render(t *Theme) string {
	if t == nil {
		return m.String()
	}
	return t.ColorSys(m.String())
}

func (m AnnounceMsg) String() string {
	return fmt.Sprintf(" * %s", m.body)
}

type CommandMsg struct {
	PublicMsg
	command string
	args    []string
}

func (m CommandMsg) Command() string {
	return m.command
}

func (m CommandMsg) Args() []string {
	return m.args
}

func (m CommandMsg) Body() string {
	return m.body
}
