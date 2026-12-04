package sshchat

import (
	"bufio"
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/shazow/ssh-chat/chat/message"
	"github.com/shazow/ssh-chat/sshd"
	"golang.org/x/crypto/ssh"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageStore(t *testing.T) {
	one := testPNG(t, 3, 2)
	store := NewImageStore(len(one), 2*len(one))

	if _, err := store.Add([]byte("not an image"), "foo", ""); err == nil {
		t.Error("took text for an image")
	}
	if _, err := store.Add(nil, "foo", ""); err == nil {
		t.Error("took nothing for an image")
	}
	if _, err := store.Add(testPNG(t, 300, 200), "foo", ""); err == nil {
		t.Error("took an image over the size limit")
	}
	if store.Latest() != nil {
		t.Error("rejected images were kept")
	}

	a, err := store.Add(one, "foo", "")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != 1 || a.Format != "png" || a.Width != 3 || a.Height != 2 {
		t.Errorf("unexpected image: %+v", a)
	}
	if got, want := a.Label(), "[img #1 png 3x2 "+humanSize(len(one))+"]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	b, _ := store.Add(one, "bar", "")
	if store.Step(a.ID, 1) != b || store.Step(b.ID, -1) != a {
		t.Error("stepping between two images")
	}
	if store.Step(b.ID, 1) != nil || store.Step(a.ID, -1) != nil {
		t.Error("stepped past the ends")
	}

	// A third one pushes the oldest out.
	c, _ := store.Add(one, "baz", "")
	if store.Get(a.ID) != nil {
		t.Error("oldest image kept past the limit")
	}
	if store.Get(b.ID) != b || store.Latest() != c {
		t.Error("newer images lost")
	}
	if n, of := store.Position(c.ID); n != 2 || of != 2 {
		t.Errorf("position: got %d/%d, want 2/2", n, of)
	}

	if _, err := NewImageStore(0, 0).Add(one, "foo", ""); err != ErrImagesDisabled {
		t.Errorf("disabled store: got %v", err)
	}
}

func TestImagePNG(t *testing.T) {
	store := NewImageStore(1<<20, 1<<20)
	img, err := store.Add(testGIF(t, 5, 4), "foo", "")
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "gif" {
		t.Fatalf("format: got %q", img.Format)
	}
	data, err := img.PNG()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 5 || cfg.Height != 4 {
		t.Errorf("converted image: %+v, %v", cfg, err)
	}
}

func TestFitWidth(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		w, h, cols, rows     int
		cellRatio, cellWidth float64
		want                 int
	}{
		{"wide image takes the full width", 2000, 100, 80, 24, 2, 0, 80},
		{"square image is bound by the height", 1000, 1000, 80, 20, 2, 0, 40},
		{"tall image", 100, 400, 80, 20, 2, 0, 10},
		{"small image is at most doubled", 40, 40, 80, 20, 2, 10, 8},
		{"never less than a column", 1, 1000, 80, 20, 2, 0, 1},
	} {
		if got := fitWidth(tc.w, tc.h, tc.cols, tc.rows, tc.cellRatio, tc.cellWidth); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestRenderKittyChunks(t *testing.T) {
	out := string(renderKitty(bytes.Repeat([]byte{1}, 10000), 12))
	chunks := strings.Split(strings.TrimSuffix(out, "\x1b\\"), "\x1b\\")
	if len(chunks) != 4 {
		t.Fatalf("got %d chunks, want 4", len(chunks))
	}
	if !strings.HasPrefix(chunks[0], "\x1b_Ga=T,f=100,q=2,c=12,m=1;") {
		t.Errorf("first chunk: %q", chunks[0][:40])
	}
	if !strings.HasPrefix(chunks[3], "\x1b_Gm=0;") {
		t.Errorf("last chunk: %q", chunks[3][:10])
	}
}

// runCommand runs `ssh host command` with the given key and input.
func runCommand(addr, name string, key ssh.Signer, command string, stdin []byte) (stdout, stderr []byte, err error) {
	conn, err := ssh.Dial("tcp", addr, sshd.NewClientConfigWithKey(name, key))
	if err != nil {
		return nil, nil, err
	}
	defer conn.Close()
	session, err := conn.NewSession()
	if err != nil {
		return nil, nil, err
	}
	defer session.Close()
	var out, errOut bytes.Buffer
	session.Stdin = bytes.NewReader(stdin)
	session.Stdout = &out
	session.Stderr = &errOut
	err = session.Run(command)
	return out.Bytes(), errOut.Bytes(), err
}

func TestHostImageCommand(t *testing.T) {
	s, host := getHost(t, NewAuth())
	defer s.Close()
	s.RateLimit = sshd.NewInputLimiter
	go host.Serve()
	addr := s.Addr().String()

	joined := make(chan *message.User, 1)
	host.OnUserJoined = func(u *message.User) { joined <- u }

	key, err := sshd.NewRandomSigner(1024)
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := sshd.NewRandomSigner(1024)
	if err != nil {
		t.Fatal(err)
	}

	lines := make(chan string, 32)
	done := make(chan struct{})
	defer close(done)
	go sshd.ConnectShellWithKey(addr, "foo", key, func(r io.Reader, w io.WriteCloser) error {
		go func() {
			scanner := bufio.NewScanner(r)
			for scanner.Scan() {
				lines <- scanner.Text()
			}
		}()
		<-done
		return nil
	})
	<-joined

	expect := func(what string) {
		t.Helper()
		timeout := time.After(3 * time.Second)
		for {
			select {
			case line := <-lines:
				if strings.Contains(line, what) {
					return
				}
			case <-timeout:
				t.Fatalf("never saw %q in the chat", what)
			}
		}
	}

	data := testPNG(t, 3, 2)

	// Whoever is not in the room has nobody to send as.
	if _, stderr, err := runCommand(addr, "foo", stranger, "img", data); err == nil {
		t.Error("image accepted from a key that is not in the room")
	} else if !strings.Contains(string(stderr), "not in the chat") {
		t.Errorf("unexpected refusal: %q", stderr)
	}

	// Not an image: refused, and the reason shows up in the chat.
	if _, _, err := runCommand(addr, "foo", key, "img", []byte("hello")); err == nil {
		t.Error("text accepted as an image")
	}
	expect("Image not sent: not a png, jpeg, gif or webp image.")

	stdout, stderr, err := runCommand(addr, "foo", key, "img look at  this", data)
	if err != nil {
		t.Fatalf("image refused: %v: %s", err, stderr)
	}
	if string(stdout) != "#1\n" {
		t.Errorf("got %q, want the image's number", stdout)
	}
	expect("[img #1 png 3x2 " + humanSize(len(data)) + "] look at this")

	// The picture itself was never written to the chat.
	if img := host.images.Get(1); img == nil || !bytes.Equal(img.Data, data) || img.From != "foo" {
		t.Errorf("image not kept as sent: %+v", img)
	}

	// A file name comes percent-encoded and is shown in place of the format,
	// without the directories it was in.
	if _, stderr, err := runCommand(addr, "foo", key, "img -n /home/foo/my%20cat.png so fluffy", data); err != nil {
		t.Fatalf("named image refused: %v: %s", err, stderr)
	}
	expect("[img #2 my cat.png 3x2 " + humanSize(len(data)) + "] so fluffy")
	if img := host.images.Get(2); img == nil || img.Name != "my cat.png" {
		t.Errorf("name not kept: %+v", img)
	}

	stdout, stderr, err = runCommand(addr, "foo", key, "get 1", nil)
	if err != nil || !bytes.Equal(stdout, data) {
		t.Errorf("get: %v: %s", err, stderr)
	}
	if _, _, err = runCommand(addr, "foo", key, "get 9", nil); err == nil {
		t.Error("got an image that does not exist")
	}
	if _, stderr, err = runCommand(addr, "foo", key, "frobnicate", nil); err == nil || !strings.Contains(string(stderr), "usage:") {
		t.Errorf("unknown command: %v: %q", err, stderr)
	}

	// More than the connection's typing rate allows, even with its opening
	// grace: an upload is not typing.
	big := testPNG(t, 600, 600)
	big = append(big, bytes.Repeat([]byte{0}, 3<<19)...)
	if _, stderr, err = runCommand(addr, "foo", key, "img", big); err != nil {
		t.Errorf("larger image refused: %v: %s", err, stderr)
	}
	expect("[img #3 png 600x600")
}

func TestHostReplyAndCopy(t *testing.T) {
	s, host := getHost(t, NewAuth())
	defer s.Close()
	go host.Serve()
	addr := s.Addr().String()

	joined := make(chan *message.User, 2)
	host.OnUserJoined = func(u *message.User) { joined <- u }

	done := make(chan struct{})
	defer close(done)
	connect := func(name string) (chan string, io.Writer) {
		lines := make(chan string, 64)
		input := make(chan io.Writer, 1)
		go sshd.ConnectShell(addr, name, func(r io.Reader, w io.WriteCloser) error {
			input <- w
			go func() {
				scanner := bufio.NewScanner(r)
				for scanner.Scan() {
					lines <- scanner.Text()
				}
			}()
			<-done
			return nil
		})
		<-joined
		return lines, <-input
	}
	expect := func(lines chan string, what string) string {
		t.Helper()
		timeout := time.After(3 * time.Second)
		for {
			select {
			case line := <-lines:
				if strings.Contains(line, what) {
					return line
				}
			case <-timeout:
				t.Fatalf("never saw %q", what)
			}
		}
	}

	fooOut, fooIn := connect("foo")
	barOut, barIn := connect("bar")

	fooIn.Write([]byte("first\r"))
	expect(barOut, "foo: first")
	fooIn.Write([]byte("second\r"))
	expect(barOut, "foo: second")

	// Ctrl+R twice picks "first"; the line typed next answers it.
	barIn.Write([]byte("\x12\x12"))
	barIn.Write([]byte("an answer\r"))
	expect(fooOut, "┌ foo: first")
	expect(fooOut, "bar: an answer")

	// The pick is gone with the line that used it.
	barIn.Write([]byte("no answer\r"))
	if line := expect(fooOut, "no answer"); strings.Contains(line, "┌") {
		t.Errorf("unexpected quote: %q", line)
	}
	select {
	case line := <-fooOut:
		if strings.Contains(line, "┌") {
			t.Errorf("a plain line was sent as a reply: %q", line)
		}
	case <-time.After(100 * time.Millisecond):
	}

	// Ctrl+R, Ctrl+R, Ctrl+T, Ctrl+C: picked and dropped, nothing is quoted.
	barIn.Write([]byte("\x12\x12\x14\x03still plain\r"))
	expect(fooOut, "bar: still plain")

	// Ctrl+Y copies the last message through the terminal (OSC 52).
	fooIn.Write([]byte("copy me\r"))
	expect(barOut, "foo: copy me")
	barIn.Write([]byte("\x19"))
	// base64("copy me")
	expect(barOut, "\x1b]52;c;Y29weSBtZQ==\a")
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"cat.png":                       "cat.png",
		"my%20cat.png":                  "my cat.png",
		"/tmp/x/%D0%BA%D1%96%D1%82.gif": "кіт.gif",
		`C:\pics\cat.png`:               "cat.png",
		"bad%zzname.png":                "bad%zzname.png",
		"evil%1b%5B2Jname.png":          "evil [2Jname.png",
		"..":                            "..",
		"/":                             "",
		"":                              "",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q): got %q, want %q", in, got, want)
		}
	}
}
