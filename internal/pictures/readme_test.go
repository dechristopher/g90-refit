package pictures

import (
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// part is a picture of a film as it is in the file.
type part struct {
	where image.Rectangle
	ms    int
}

// partsOf reads a file with a film, and how large it is.
func partsOf(t testing.TB, file []byte) (size image.Point, parts []part) {
	t.Helper()
	number := func(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }
	check.That(t, len(file) > 12 && string(file[:4]) == "RIFF" && string(file[8:12]) == "WEBP", "it is no WebP file")
	check.Equal(t, int(binary.LittleEndian.Uint32(file[4:])), len(file)-8, "its length")
	for rest := file[12:]; len(rest) > 0; {
		n := int(binary.LittleEndian.Uint32(rest[4:]))
		switch data := rest[8 : 8+n]; string(rest[:4]) {
		case "VP8X":
			size = image.Pt(number(data[4:])+1, number(data[7:])+1)
		case "ANMF":
			at := image.Pt(number(data)*2, number(data[3:])*2)
			parts = append(parts, part{image.Rectangle{Min: at, Max: at.Add(image.Pt(number(data[6:])+1, number(data[9:])+1))}, number(data[12:])})
		}
		rest = rest[8+n+n%2:]
	}
	return size, parts
}

func TestAFilmInOneFile(t *testing.T) {
	t.Parallel()
	still := chunk("RIFF", []byte("WEBP"), chunk("VP8X", make([]byte, 10)), chunk("VP8L", []byte{1, 2, 3}))
	pixels, err := inside(still)
	check.That(t, err == nil, "%v", err)
	check.Equal(t, string(pixels), "VP8L\x03\x00\x00\x00\x01\x02\x03\x00")
	file, err := animated(image.Pt(508, 412), []piece{{image.Pt(0, 0), image.Pt(508, 412), 90, still}, {image.Pt(14, 300), image.Pt(301, 7), 70000, still}})
	check.That(t, err == nil, "%v", err)
	size, parts := partsOf(t, file)
	check.Equal(t, size, image.Pt(508, 412))
	check.Equal(t, parts, []part{{image.Rect(0, 0, 508, 412), 90}, {image.Rect(14, 300, 315, 307), 70000}})
	_, err = animated(image.Pt(508, 412), []piece{{image.Pt(3, 0), image.Pt(5, 5), 90, still}})
	check.That(t, err != nil, "half of an odd number is not in the file")
	_, err = inside([]byte("RIFF\x04\x00\x00\x00WEBP"))
	check.That(t, err != nil, "there is nothing in it")
}

// Who does not want things to move sees the picture with the same name. Two films side by side begin again at the same time.
func TestTheFilmsInTheREADME(t *testing.T) {
	t.Parallel()
	root := emu.Project().Root
	text, err := os.ReadFile(filepath.Join(root, "README.md"))
	check.That(t, err == nil, "%v", err)
	one := regexp.MustCompile(`<picture><source media="\(prefers-reduced-motion: reduce\)" srcset="docs/images/([\w-]+)\.png"><img [^>]*src="docs/images/([\w-]+)\.webp"[^>]* alt="[^"]+"></picture>`)
	check.Equal(t, len(one.FindAll(text, -1)), strings.Count(string(text), "<img "), "pictures with a film and a still")
	seen := map[string]bool{}
	for line := range strings.Lines(string(text)) {
		var lengths []int
		for _, names := range one.FindAllStringSubmatch(line, -1) {
			name := names[2]
			check.Equal(t, names[1], name)
			seen[name] = true
			file, err := os.ReadFile(filepath.Join(root, "docs/images", name+".webp"))
			check.That(t, err == nil, "%v", err)
			size, parts := partsOf(t, file)
			check.That(t, len(parts) > 1, "%s does not move", name)
			check.Equal(t, parts[0].where, image.Rectangle{Max: size}, name, "begins with a whole picture")
			ms := 0
			for _, p := range parts {
				check.That(t, p.where.In(parts[0].where), "%s: %v is outside", name, p.where)
				ms += p.ms
			}
			lengths = append(lengths, ms)
			still, err := os.Open(filepath.Join(root, "docs/images", name+".png"))
			check.That(t, err == nil, "%v", err)
			defer still.Close()
			p, err := png.DecodeConfig(still)
			check.That(t, err == nil && p.Width*size.Y-p.Height*size.X < p.Width && p.Height*size.X-p.Width*size.Y < p.Width, "%s: %d x %d, and the film is %v: %v", name, p.Width, p.Height, size, err)
		}
		if len(lengths) == 2 {
			check.Equal(t, max(lengths[0], lengths[1])%min(lengths[0], lengths[1]), 0, line)
		}
	}
	for _, name := range Moving() {
		check.That(t, seen[name], "nobody sees the film %s", name)
	}
}

// As with the pictures: if a change of the firmware breaks one, that should be known before the release.
func TestEveryFilmOfTheREADMECanBeMade(t *testing.T) {
	t.Parallel()
	for _, name := range Moving() {
		check.Each(t, name, func(t *testing.T) {
			film := Move(t, name)
			check.That(t, len(film.steps) > 5 && film.Seconds() > 5 && film.Seconds() <= 20, "%d pictures in %.1f s", len(film.steps), film.Seconds())
		})
	}
}
