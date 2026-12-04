package sshchat

import (
	"encoding/binary"
	"errors"
)

// An animated WebP is a container of frames, each one a still WebP image
// without its file header. golang.org/x/image decodes stills only, so for an
// animation the first frame is cut out and wrapped as a file of its own.
// Layout: https://developers.google.com/speed/webp/docs/riff_container

var errNotAnimatedWebP = errors.New("not an animated webp")

// webpChunks calls f for every chunk in data, until f returns false.
func webpChunks(data []byte, f func(fourcc string, payload []byte) bool) {
	for len(data) >= 8 {
		size := int(binary.LittleEndian.Uint32(data[4:8]))
		if size < 0 || size > len(data)-8 {
			return
		}
		if !f(string(data[:4]), data[8:8+size]) {
			return
		}
		// Chunks are padded to an even size.
		data = data[8+size:]
		if size%2 == 1 && len(data) > 0 {
			data = data[1:]
		}
	}
}

func webpChunk(fourcc string, payload []byte) []byte {
	chunk := make([]byte, 8, 8+len(payload)+1)
	copy(chunk, fourcc)
	binary.LittleEndian.PutUint32(chunk[4:], uint32(len(payload)))
	chunk = append(chunk, payload...)
	if len(payload)%2 == 1 {
		chunk = append(chunk, 0)
	}
	return chunk
}

// webpFirstFrame returns the first frame of an animated WebP as a still
// WebP file.
func webpFirstFrame(data []byte) ([]byte, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, errNotAnimatedWebP
	}
	var frame []byte
	webpChunks(data[12:], func(fourcc string, payload []byte) bool {
		if fourcc == "ANMF" {
			frame = payload
			return false
		}
		return true
	})
	// A frame starts with its position (2x3 bytes), its size less one (2x3
	// bytes), its duration (3 bytes) and a byte of flags.
	if len(frame) < 16 {
		return nil, errNotAnimatedWebP
	}
	size := frame[6:12]

	var alpha, bitstream []byte
	webpChunks(frame[16:], func(fourcc string, payload []byte) bool {
		switch fourcc {
		case "ALPH":
			alpha = webpChunk(fourcc, payload)
		case "VP8 ", "VP8L":
			bitstream = webpChunk(fourcc, payload)
			return false
		}
		return true
	})
	if bitstream == nil {
		return nil, errors.New("webp: frame without image data")
	}

	var body []byte
	if alpha != nil {
		// Transparency kept apart from the picture needs the extended
		// header: flags (alpha), three reserved bytes, the canvas size.
		header := append([]byte{0x10, 0, 0, 0}, size...)
		body = append(body, webpChunk("VP8X", header)...)
		body = append(body, alpha...)
	}
	body = append(body, bitstream...)

	file := make([]byte, 12, 12+len(body))
	copy(file, "RIFF")
	binary.LittleEndian.PutUint32(file[4:], uint32(4+len(body)))
	copy(file[8:], "WEBP")
	return append(file, body...), nil
}
