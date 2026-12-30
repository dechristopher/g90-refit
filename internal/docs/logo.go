package docs

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The logo on the start-up screen is a drawing, patches/boot-head/logo.svg, with one unit for a pixel. The radio has it as runs of pixels.

type point struct{ x, y float64 }

// Logo returns logo.h, made of logo.svg.
func Logo(root string) (header string, err error) {
	text, err := os.ReadFile(filepath.Join(root, "patches", "boot-head", "logo.svg"))
	if err != nil {
		return "", err
	}
	var svg struct {
		Box   string `xml:"viewBox,attr"`
		Paths []struct {
			D string `xml:"d,attr"`
		} `xml:"path"`
	}
	if err := xml.Unmarshal(text, &svg); err != nil {
		return "", fmt.Errorf("logo.svg: %w", err)
	}
	var wide, high int
	if _, err := fmt.Sscanf(svg.Box, "0 0 %d %d", &wide, &high); err != nil {
		return "", fmt.Errorf("logo.svg: its viewBox is %q", svg.Box)
	}
	var rings [][]point
	for _, p := range svg.Paths {
		more, err := outlines(p.D)
		if err != nil {
			return "", fmt.Errorf("logo.svg: %w", err)
		}
		rings = append(rings, more...)
	}
	first, err := outlines(svg.Paths[0].D)
	if err != nil {
		return "", err
	}
	same := 0 // so many columns are G90
	for _, ring := range first {
		for _, p := range ring {
			same = max(same, int(math.Ceil(p.x)))
		}
	}
	runs := inRuns(covered(rings, wide, high), same)
	var lines []string
	for part := range slices.Chunk(runs, 32) {
		var numbers []string
		for _, n := range part {
			numbers = append(numbers, strconv.Itoa(n))
		}
		lines = append(lines, strings.Join(numbers, ", "))
	}
	return fmt.Sprintf("/* Made of logo.svg by \"go run ./cmd/docs logo\": %d x %d pixels. Runs, row by row: how bright, 0 to 3, in the upper two bits, and how many pixels.\n"+
		" * 0: the first %d columns, which are G90, are as in the row above. */\nstatic const unsigned char logo[] = {\n    %s};\n",
		wide, high, same, strings.Join(lines, ",\n    ")), nil
}

// inRuns writes each row as runs of up to 63 pixels, or as a 0 for the first ones if they are those of the row above.
func inRuns(rows [][]int, same int) (out []int) {
	for y, row := range rows {
		x := 0
		if y > 0 && slices.Equal(row[:same], rows[y-1][:same]) {
			out, x = append(out, 0), same
		}
		for x < len(row) {
			n := 1
			for x+n < len(row) && row[x+n] == row[x] && n < 63 {
				n++
			}
			out, x = append(out, row[x]<<6|n), x+n
		}
	}
	return out
}

// covered is how much of each pixel is inside of these outlines, 0 to 3. What is inside of two of them is a hole.
func covered(rings [][]point, wide, high int) [][]int {
	const fine = 64 // lines for a pixel
	rows := make([][]int, high)
	for y := range rows {
		area := make([]float64, wide)
		for n := range fine {
			at := float64(y) + (float64(n)+.5)/fine
			var cuts []float64
			for _, ring := range rings {
				for i, a := range ring {
					b := ring[(i+1)%len(ring)]
					if a.y <= at != (b.y <= at) {
						cuts = append(cuts, a.x+(b.x-a.x)*(at-a.y)/(b.y-a.y))
					}
				}
			}
			slices.Sort(cuts)
			for i := 0; i+1 < len(cuts); i += 2 {
				for x := range area {
					area[x] += max(min(cuts[i+1], float64(x+1))-max(cuts[i], float64(x)), 0) / fine
				}
			}
		}
		for _, a := range area {
			rows[y] = append(rows[y], int(3*a+.55)) // up a little more often than down: this logo has thin lines
		}
	}
	return rows
}

var command = regexp.MustCompile(`([A-Za-z])([^A-Za-z]*)`)

// outlines are those of a path: M, L, Z, and A for a part of a circle, all with absolute numbers.
func outlines(path string) (rings [][]point, err error) {
	for _, c := range command.FindAllStringSubmatch(path, -1) {
		var v []float64
		for _, n := range strings.FieldsFunc(c[2], func(r rune) bool { return r == ' ' || r == ',' || r == '\n' }) {
			x, err := strconv.ParseFloat(n, 64)
			if err != nil {
				return nil, err
			}
			v = append(v, x)
		}
		last := len(rings) - 1
		switch {
		case c[1] == "M" && len(v) == 2:
			rings = append(rings, []point{{v[0], v[1]}})
		case c[1] == "L" && len(v) == 2 && last >= 0:
			rings[last] = append(rings[last], point{v[0], v[1]})
		case c[1] == "A" && len(v) == 7 && last >= 0 && v[0] == v[1]:
			from := rings[last][len(rings[last])-1]
			rings[last] = append(rings[last], arc(from, point{v[5], v[6]}, v[0], v[3] != 0, v[4] != 0)...)
		case c[1] == "Z" && len(v) == 0 && last >= 0:
		default:
			return nil, fmt.Errorf("it has %q, and only M, L, Z and A of a circle are known, all with capital letters", c[0])
		}
	}
	return rings, nil
}

// arc is that part of a circle as many short lines.
func arc(from, to point, r float64, large, sweep bool) (out []point) {
	dx, dy := to.x-from.x, to.y-from.y
	d := math.Hypot(dx, dy)
	r = max(r, d/2)
	h := math.Sqrt(r*r - d*d/4)
	if large == sweep {
		h = -h
	}
	middle := point{(from.x+to.x)/2 - h*dy/d, (from.y+to.y)/2 + h*dx/d}
	begin, end := math.Atan2(from.y-middle.y, from.x-middle.x), math.Atan2(to.y-middle.y, to.x-middle.x)
	if sweep && end < begin {
		end += 2 * math.Pi
	} else if !sweep && end > begin {
		end -= 2 * math.Pi
	}
	const steps = 64
	for n := 1; n < steps; n++ {
		t := begin + (end-begin)*float64(n)/steps
		out = append(out, point{middle.x + r*math.Cos(t), middle.y + r*math.Sin(t)})
	}
	return append(out, to)
}
