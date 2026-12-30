package bench

import (
	"slices"

	"github.com/dechristopher/g90-refit/internal/emu"
)

// Colors of the scope.
const (
	Orange   = 0x05FF // the line where the radio transmits
	SkyBlue  = 0xFE4C // the line where it receives
	GridLine = 0x4208
	GridLit  = 0x7384 // a line of the grid in the passband
)

// Differs says where two pictures do.
func Differs(a, b *emu.Picture) func(x, y int) bool {
	return func(x, y int) bool { return a[y][x] != b[y][x] }
}

// ColumnsWhere are those with more than so many pixels like this.
func ColumnsWhere(more int, f func(x, y int) bool) (out []int) {
	for x := range emu.WIDTH {
		n := 0
		for y := range emu.HEIGHT {
			if f(x, y) {
				n++
			}
		}
		if n > more {
			out = append(out, x)
		}
	}
	return out
}

// Is says where a picture has this color.
func Is(p *emu.Picture, color uint16) func(x, y int) bool {
	return func(x, y int) bool { return p[y][x] == color }
}

// Fresh paints the usual screen new, with a flat spectrum of this level.
func Fresh(h *emu.Head, level int, transmit bool) *emu.Picture {
	h.T.Helper()
	*h.LCD = emu.Picture{}
	h.SpectrumAt(slices.Repeat([]int{level}, 160), transmit, 0)
	return h.Look()
}

// NoLine is a column that does not exist.
const NoLine = -1

// LineAt is the column of the orange line in the drawn spectrum, or NoLine.
func LineAt(h *emu.Head, transmit bool) int {
	h.T.Helper()
	columns := ColumnsWhere(15, Is(Fresh(h, 5, transmit), Orange)) // labels may cover part of it
	switch len(columns) {
	case 0:
		return NoLine
	case 1:
		return columns[0]
	}
	h.T.Fatalf("there are %d orange lines: %v", len(columns), columns)
	return NoLine
}
