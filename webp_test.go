package sshchat

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"
)

// 8x6 WebP files made with ImageMagick: animations of two or three frames,
// and a still.
var testWebP = map[string]string{
	"animated lossy":    "UklGRgwBAABXRUJQVlA4WAoAAAACAAAABwAABQAAQU5JTQYAAAD/////AABBTk1GSAAAAAAAAAAAAAcAAAUAAGQAAAJWUDggMAAAANABAJ0BKggABgACADQloAJ0ugH4AAOwAP7wxAv/ILlhdcjX/yA/5Af8gP/48gAAAEFOTUZEAAAAAAAAAAAABwAABQAAZAAAAFZQOCAsAAAA1AEAnQEqCAAGAAAANCWgAnS6AfgAA7AA/vDo9/8guWF1yNf+bArmufmoAABBTk1GRAAAAAAAAAAAAAcAAAUAAGQAAABWUDggLAAAAJQBAJ0BKggABgAAADQloAJ0ugADmAD++ZNv/5Af/5Af/5Af/yA/4hd7IDAA",
	"animated alpha":    "UklGRvQAAABXRUJQVlA4WAoAAAASAAAABwAABQAAQU5JTQYAAAD/////AABBTk1GYAAAAAAAAAAAAAcAAAUAAGQAAAJBTFBIDwAAAAEHUMCICAAE4X/bRET/QwBWUDggMAAAANABAJ0BKggABgACADQloAJ0ugH4AAOwAP7wxAv/ILlhdcjX/yA/5Af8gP/48gAAAEFOTUZgAAAAAAAAAAAABwAABQAAZAAAAkFMUEgPAAAAAQfQpogIAAThf9tERP9DAFZQOCAwAAAAEAIAnQEqCAAGAAIANCWgAnS6AfgB+AADyAD+5mnf+1oDg1X+Z//774UR26/zFAAA",
	"animated lossless": "UklGRowAAABXRUJQVlA4WAoAAAACAAAABwAABQAAQU5JTQYAAAD/////AABBTk1GLAAAAAAAAAAAAAcAAAUAAGQAAAJWUDhMFAAAAC8HQAEABxD9j/4HAILwv20iov8hQU5NRiwAAAAAAAAAAAAHAAAFAABkAAAAVlA4TBQAAAAvB0ABAAdQwIj+BwCC8L9tIqL/IQ==",
	"still":             "UklGRlQAAABXRUJQVlA4IEgAAAAwAwCdASoIAAYAAgA0JagCdLcAlgH8AwgD9APf/A9EArXgAP73nEpAeVM/+euOGOKv7kYY4q/99pf69v/gm/QruYB7V5jaAAA=",
}

func TestWebP(t *testing.T) {
	store := NewImageStore(1<<20, 1<<20)
	for name, encoded := range testWebP {
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}

		img, err := store.Add(data, "foo", "")
		if err != nil {
			t.Errorf("%s: not taken: %v", name, err)
			continue
		}
		if img.Format != "webp" || img.Width != 8 || img.Height != 6 {
			t.Errorf("%s: taken as %s %dx%d", name, img.Format, img.Width, img.Height)
		}

		frame, err := webpFirstFrame(data)
		if name == "still" {
			if err == nil {
				t.Errorf("%s: has a first frame", name)
			}
		} else if err != nil {
			t.Errorf("%s: no first frame: %v", name, err)
		} else if cfg, _, err := image.DecodeConfig(bytes.NewReader(frame)); err != nil || cfg.Width != 8 || cfg.Height != 6 {
			t.Errorf("%s: first frame is no 8x6 image: %+v, %v", name, cfg, err)
		}

		// Whatever kind it is, terminals get a PNG.
		shown := img.Portable()
		if cfg, err := png.DecodeConfig(bytes.NewReader(shown)); err != nil || cfg.Width != 8 || cfg.Height != 6 {
			t.Errorf("%s: not shown as an 8x6 png: %+v, %v", name, cfg, err)
		}
	}

	// Garbage of every length is refused, not sliced out of range.
	data, _ := base64.StdEncoding.DecodeString(testWebP["animated alpha"])
	for n := 0; n < len(data); n++ {
		webpFirstFrame(data[:n])
	}
}

func TestPortable(t *testing.T) {
	store := NewImageStore(1<<20, 1<<20)
	gif := testGIF(t, 5, 4)
	img, err := store.Add(gif, "foo", "")
	if err != nil {
		t.Fatal(err)
	}
	// A GIF may be an animation: it goes out as it came in.
	if !bytes.Equal(img.Portable(), gif) {
		t.Error("gif was converted")
	}
}
