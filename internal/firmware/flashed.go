package firmware

import (
	"bytes"
	"fmt"
	"time"
)

// The Version page shows on which day the radio was flashed. Nobody knows that day when an image is built, and the same sources always have to make the
// same bytes, so there is a 0 for the year, the month and the day (patches/flashed.h). What makes the file to flash puts them in: the page, and
// "g90fw apply". Neither has the key. But each of the three numbers has a block of 16 bytes for itself, so a release can bring along what these look
// like in the file, for every year, month and day.

// marks are behind the three numbers, up to the end of the block.
var marks = [3]string{"flashed (year) ", "flashed (month)", "flashed (day)  "}

const (
	firstYear = 2026 // of those that a release has
	allYears  = 32
)

// Flashed is what the three blocks look like in a file: first with a 0, then for each year from From on, and for each month and day.
type Flashed struct {
	From   int      `json:"from"`
	Years  [][]byte `json:"years"`
	Months [][]byte `json:"months"`
	Days   [][]byte `json:"days"`
}

func (p Project) flashed() (*Flashed, error) {
	f := &Flashed{From: firstYear}
	for n, list := range []*[][]byte{&f.Years, &f.Months, &f.Days} {
		for i := range []int{allYears, 12, 31}[n] + 1 {
			value := i
			if n == 0 && i > 0 {
				value = firstYear - 2000 + i - 1
			}
			block, err := p.Encrypt(append([]byte{byte(value)}, marks[n]...))
			if err != nil {
				return nil, err
			}
			*list = append(*list, block)
		}
	}
	return f, nil
}

// On is this file with that day in it. It is as it was built if the day is zero, or in a year that the release does not have. In a file that has no
// place for a day nothing changes: those of Xiegu, and ours up to V1.160.
func (f *Flashed) On(file []byte, day time.Time) []byte {
	out := bytes.Clone(file)
	if f == nil {
		return out
	}
	now := [3]int{day.Year() - f.From + 1, int(day.Month()), day.Day()}
	if day.IsZero() || now[0] < 1 || now[0] >= len(f.Years) {
		now = [3]int{}
	}
	for n, list := range [][][]byte{f.Years, f.Months, f.Days} {
		for at := 0; at+blockSize <= len(out); at += blockSize {
			for _, block := range list {
				if bytes.Equal(out[at:at+blockSize], block) {
					copy(out[at:], list[now[n]])
					break
				}
			}
		}
	}
	return out
}

// daysIn is where the three numbers are in an image. Not all of them: it has no place for a day.
func daysIn(image []byte) (at []int) {
	for _, mark := range marks {
		if n := bytes.Index(image, []byte(mark)); n > 0 && n%blockSize == 1 {
			at = append(at, n-1)
		}
	}
	return at
}

// FlashedOn is the day in an image, or nothing if it has none.
func FlashedOn(image []byte) string {
	at := daysIn(image)
	if len(at) < len(marks) || image[at[0]] == 0 {
		return ""
	}
	return fmt.Sprintf("20%02d-%02d-%02d", image[at[0]], image[at[1]], image[at[2]])
}

// asBuilt is the image without a day.
func asBuilt(image []byte) []byte {
	image = bytes.Clone(image)
	for _, at := range daysIn(image) {
		image[at] = 0
	}
	return image
}
