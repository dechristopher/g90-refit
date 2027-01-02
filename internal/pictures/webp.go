package pictures

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
)

// piece is one picture of a film: a part that replaces what was there, and how long it is seen.
type piece struct {
	at    image.Point // both even: the file has half of it
	size  image.Point
	ms    int
	still []byte // the part, as a WebP file
}

// animated makes one WebP file of these, which goes round and round. A GIF would do, but there a pixel is either there or not, so round corners need the
// color of what is behind them, and GitHub has a light and a dark one. The form of the file: https://developers.google.com/speed/webp/docs/riff_container
func animated(size image.Point, pieces []piece) ([]byte, error) {
	const alpha, moves, replaces = 1 << 4, 1 << 1, 1 << 1
	body := chunk("VP8X", []byte{alpha | moves, 0, 0, 0}, three(size.X-1), three(size.Y-1))
	body = append(body, chunk("ANIM", make([]byte, 6))...) // nothing behind it, and no end
	for _, s := range pieces {
		if s.at.X%2 != 0 || s.at.Y%2 != 0 {
			return nil, errors.New("a part of a film has to begin at an even place")
		}
		pixels, err := inside(s.still)
		if err != nil {
			return nil, err
		}
		body = append(body, chunk("ANMF", three(s.at.X/2), three(s.at.Y/2), three(s.size.X-1), three(s.size.Y-1), three(s.ms), []byte{replaces}, pixels)...)
	}
	return chunk("RIFF", []byte("WEBP"), body), nil
}

// inside is the picture in a WebP file: a chunk, or two if it has lost something and is transparent in places.
func inside(file []byte) (out []byte, err error) {
	for rest := file[min(12, len(file)):]; len(rest) >= 8; {
		name, size := string(rest[:4]), int(binary.LittleEndian.Uint32(rest[4:]))
		all := 8 + size + size%2
		if all > len(rest) {
			break
		}
		if name == "VP8L" || name == "VP8 " || name == "ALPH" {
			out = append(out, rest[:all]...)
		}
		rest = rest[all:]
	}
	if len(out) == 0 {
		return nil, errors.New("there is no picture in this file")
	}
	return out, nil
}

func chunk(name string, parts ...[]byte) []byte {
	data := bytes.Join(parts, nil)
	out := append(binary.LittleEndian.AppendUint32([]byte(name), uint32(len(data))), data...)
	return append(out, make([]byte, len(data)%2)...)
}

func three(n int) []byte { return []byte{byte(n), byte(n >> 8), byte(n >> 16)} }
