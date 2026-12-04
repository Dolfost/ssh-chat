package sshchat

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // the formats an image may arrive in
	_ "image/jpeg"
	"image/png"
	"sync"
	"time"

	_ "golang.org/x/image/webp"
)

// Images in the room are never drawn into the chat. An image is a line of
// text (its label) like any other message; the picture is kept here, in
// memory only, and a client asks to see it. See session.go for the viewer.

// DefaultImageMaxBytes is the largest image accepted unless configured.
const DefaultImageMaxBytes = 32 << 20

// DefaultImageKeepBytes is how much image data is kept unless configured.
const DefaultImageKeepBytes = 256 << 20

// maxImagePixels bounds what gets decoded for terminals that need a PNG.
const maxImagePixels = 64 << 20

// ErrImagesDisabled is returned when the server takes no images.
var ErrImagesDisabled = errors.New("images are disabled on this server")

// Image is one picture sent to the room.
type Image struct {
	ID     int
	Name   string // the file's name, if the sender gave one
	Format string // png, jpeg, gif or webp
	Width  int
	Height int
	Data   []byte // the file as it was sent
	From   string
	At     time.Time

	pngOnce sync.Once
	png     []byte
	pngErr  error
}

// Label is the text that stands for the image in the chat.
func (i *Image) Label() string {
	return fmt.Sprintf("[img #%d %s]", i.ID, i.Describe())
}

// Describe says what the image is: its file name, or its format when it
// came without one (straight from a clipboard), then its dimensions and
// size.
func (i *Image) Describe() string {
	what := i.Name
	if what == "" {
		what = i.Format
	}
	return fmt.Sprintf("%s %dx%d %s", what, i.Width, i.Height, humanSize(len(i.Data)))
}

// PNG returns the image as a PNG, for terminals that take nothing else.
// An animation becomes its first frame.
func (i *Image) PNG() ([]byte, error) {
	if i.Format == "png" {
		return i.Data, nil
	}
	i.pngOnce.Do(func() {
		if i.Width*i.Height > maxImagePixels {
			i.pngErr = errors.New("image too large to convert")
			return
		}
		img, _, err := image.Decode(bytes.NewReader(i.Data))
		if err != nil && i.Format == "webp" {
			// An animation, most likely: its first frame will do.
			if frame, ferr := webpFirstFrame(i.Data); ferr == nil {
				img, _, err = image.Decode(bytes.NewReader(frame))
			}
		}
		if err != nil {
			i.pngErr = err
			return
		}
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if i.pngErr = enc.Encode(&buf, img); i.pngErr == nil {
			i.png = buf.Bytes()
		}
	})
	return i.png, i.pngErr
}

// Portable returns the image in a format every terminal that draws images
// can be trusted with: PNG, JPEG and GIF as they were sent (a GIF keeps
// moving), WebP as a PNG. WezTerm for one takes WebP in name only. If the
// conversion fails the original is all there is.
func (i *Image) Portable() []byte {
	if i.Format != "webp" {
		return i.Data
	}
	if data, err := i.PNG(); err == nil {
		return data
	}
	return i.Data
}

func humanSize(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%dK", n>>10)
	}
	return fmt.Sprintf("%dB", n)
}

// ImageStore keeps the most recent images of the room in memory. Nothing
// is written to disk, and the oldest go once KeepBytes is exceeded.
type ImageStore struct {
	mu        sync.Mutex
	items     []*Image // oldest first
	lastID    int
	total     int
	maxBytes  int
	keepBytes int
}

// NewImageStore makes a store taking images of up to maxBytes each and
// keeping about keepBytes of them. maxBytes of 0 disables images.
func NewImageStore(maxBytes, keepBytes int) *ImageStore {
	if keepBytes < maxBytes {
		keepBytes = maxBytes
	}
	return &ImageStore{maxBytes: maxBytes, keepBytes: keepBytes}
}

// MaxBytes is the largest image the store takes, 0 if it takes none.
func (s *ImageStore) MaxBytes() int {
	return s.maxBytes
}

// Add checks that data is an image of a known format and keeps it. name is
// the file's name, empty if it has none.
func (s *ImageStore) Add(data []byte, from, name string) (*Image, error) {
	if s.maxBytes == 0 {
		return nil, ErrImagesDisabled
	}
	if len(data) == 0 {
		return nil, errors.New("no image data")
	}
	if len(data) > s.maxBytes {
		return nil, fmt.Errorf("image too large (the limit is %s)", humanSize(s.maxBytes))
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, errors.New("not a png, jpeg, gif or webp image")
	}

	img := &Image{
		Name:   name,
		Format: format,
		Width:  cfg.Width,
		Height: cfg.Height,
		Data:   data,
		From:   from,
		At:     time.Now(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastID++
	img.ID = s.lastID
	s.items = append(s.items, img)
	s.total += len(data)
	for s.total > s.keepBytes && len(s.items) > 1 {
		s.total -= len(s.items[0].Data)
		s.items[0] = nil
		s.items = s.items[1:]
	}
	return img, nil
}

// Get returns the image with the given id, nil if it is not kept (any more).
func (s *ImageStore) Get(id int) *Image {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, img := range s.items {
		if img.ID == id {
			return img
		}
	}
	return nil
}

// Latest returns the most recent image, nil if there is none.
func (s *ImageStore) Latest() *Image {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.items) == 0 {
		return nil
	}
	return s.items[len(s.items)-1]
}

// Step returns the image dir places after the one with the given id (before
// it if dir is negative), nil if there is no such image.
func (s *ImageStore) Step(id, dir int) *Image {
	s.mu.Lock()
	defer s.mu.Unlock()
	for n, img := range s.items {
		if img.ID != id {
			continue
		}
		if n += dir; n >= 0 && n < len(s.items) {
			return s.items[n]
		}
		break
	}
	return nil
}

// Position returns where the image with the given id stands among the kept
// ones, counting from 1, and how many there are.
func (s *ImageStore) Position(id int) (n, of int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for n, img := range s.items {
		if img.ID == id {
			return n + 1, len(s.items)
		}
	}
	return 0, len(s.items)
}

// Image protocols a terminal may speak.
const (
	ImagesAuto  = ""
	ImagesITerm = "iterm" // iTerm2 inline images: WezTerm, iTerm2, VS Code, mintty, Konsole
	ImagesKitty = "kitty" // kitty graphics: kitty, Ghostty
	ImagesOff   = "off"
)

// fitWidth returns how many columns wide to draw a w by h pixel image so
// that it fits cols by rows cells. cellRatio is a cell's height over its
// width; only the width is ever given to the terminal, which derives the
// height itself, so the picture is never stretched. cellWidth, if known,
// keeps a small image from being blown up to more than twice its size.
func fitWidth(w, h, cols, rows int, cellRatio, cellWidth float64) int {
	if w <= 0 || h <= 0 || rows < 1 {
		return 1
	}
	width := cols
	// As wide as the height allows.
	if byHeight := int(float64(rows) * cellRatio * float64(w) / float64(h)); byHeight < width {
		width = byHeight
	}
	if cellWidth > 0 {
		if natural := int(2*float64(w)/cellWidth + 0.5); natural < width {
			width = natural
		}
	}
	if width < 1 {
		width = 1
	}
	return width
}

// renderITerm draws data width columns wide at the cursor with iTerm2's
// inline image protocol. The terminal decodes the file itself.
func renderITerm(data []byte, width int) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "\x1b]1337;File=inline=1;size=%d;width=%d;height=auto;preserveAspectRatio=1:", len(data), width)
	buf.WriteString(base64.StdEncoding.EncodeToString(data))
	buf.WriteByte('\a')
	return buf.Bytes()
}

// kittyClear removes every image the kitty protocol has placed.
const kittyClear = "\x1b_Ga=d,q=2\x1b\\"

// renderKitty draws a PNG width columns wide at the cursor with the kitty
// graphics protocol, which wants the data in chunks.
func renderKitty(pngData []byte, width int) []byte {
	const chunk = 4096
	enc := base64.StdEncoding.EncodeToString(pngData)
	var buf bytes.Buffer
	for first := true; first || len(enc) > 0; first = false {
		n := len(enc)
		if n > chunk {
			n = chunk
		}
		more := 0
		if len(enc) > n {
			more = 1
		}
		buf.WriteString("\x1b_G")
		if first {
			// Transmit and display, PNG, never answer.
			fmt.Fprintf(&buf, "a=T,f=100,q=2,c=%d,", width)
		}
		fmt.Fprintf(&buf, "m=%d;%s\x1b\\", more, enc[:n])
		enc = enc[n:]
	}
	return buf.Bytes()
}
