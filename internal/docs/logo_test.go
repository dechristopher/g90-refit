package docs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheLogoOfTheRadioIsMadeOfTheDrawing(t *testing.T) {
	want, err := Logo(read(t).Project.Root)
	if err != nil {
		t.Fatal(err)
	}
	have, err := os.ReadFile(filepath.Join(read(t).Project.Root, "patches", "boot-head", "logo.h"))
	if err != nil {
		t.Fatal(err)
	}
	if string(have) != want {
		t.Error(`logo.h is old: go run ./cmd/docs logo`)
	}
}

func TestOutlines(t *testing.T) {
	area := func(rows [][]int) (sum float64) {
		for _, row := range rows {
			for _, n := range row {
				sum += float64(n) / 3
			}
		}
		return sum
	}
	for _, c := range []struct {
		name, path string
		low, high  float64
	}{
		{"a square", "M2 2L12 2L12 12L2 12Z", 100, 100},
		{"a square with a hole", "M2 2L12 2L12 12L2 12ZM4 4L10 4L10 10L4 10Z", 64, 64},
		{"a circle of two halves", "M2 12A10 10 0 0 0 22 12A10 10 0 0 0 2 12Z", 312, 318},
		{"the same the other way round", "M2 12A10 10 0 0 1 22 12A10 10 0 0 1 2 12Z", 312, 318},
		{"a quarter", "M2 2L12 2A10 10 0 0 1 2 12Z", 77, 81},
		{"three quarters", "M12 12L22 12A10 10 0 1 1 12 2Z", 234, 238},
		{"a corner that is cut out", "M2 2L12 2A10 10 0 0 0 2 12Z", 20, 23},
	} {
		t.Run(c.name, func(t *testing.T) {
			rings, err := outlines(c.path)
			if err != nil {
				t.Fatal(err)
			}
			if a := area(covered(rings, 24, 24)); a < c.low || a > c.high {
				t.Errorf("got %.1f, want %g to %g", a, c.low, c.high)
			}
		})
	}
	for _, wrong := range []string{"m2 2L3 3Z", "M2 2C1 1 2 2 3 3Z", "M2 2L3", "L2 2Z", "M2 2A3 4 0 0 0 5 5Z", "M2 x"} {
		if _, err := outlines(wrong); err == nil {
			t.Errorf("%q is accepted", wrong)
		}
	}
}

func TestRuns(t *testing.T) {
	row := func(s string) (out []int) {
		for _, c := range s {
			out = append(out, int(c-'0'))
		}
		return out
	}
	got := inRuns([][]int{row("00312"), row("00311"), row("00211"), row(strings.Repeat("3", 5))}, 3)
	if want := []int{2, 193, 65, 129, 0, 66, 2, 129, 66, 197}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := inRuns([][]int{make([]int, 64)}, 3); !slices.Equal(got, []int{63, 1}) {
		t.Errorf("64 pixels: got %v", got)
	}
}
