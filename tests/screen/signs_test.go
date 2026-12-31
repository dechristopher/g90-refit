package screen

import (
	"cmp"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Amber on the usual screen is for what is easy to forget, and then puzzling: one hears little, the dial does nothing, or nobody answers.
func TestWhatOneForgetsIsAmber(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		mode int
		set  func(f *Focus, on bool)
		at   [4]int // where all of it is
	}{
		"attenuator":           {CW, func(f *Focus, on bool) { f.PutByte(Settings+8, map[bool]int{true: 2}[on]) }, [4]int{0, 0, 41, 12}},
		"lock":                 {CW, func(f *Focus, on bool) { f.Flag(FlagLock, on) }, [4]int{95, 12, 106, 40}},
		"split":                {CW, func(f *Focus, on bool) { f.Flag(FlagSplit, on) }, [4]int{0, 30, 22, 50}},
		"CW without Break-In":  {CW, func(f *Focus, on bool) { f.Flag(FlagBreakIn, !on) }, [4]int{0, 12, 22, 23}},
		"CWR without Break-In": {CWR, func(f *Focus, on bool) { f.Flag(FlagBreakIn, !on) }, [4]int{0, 12, 22, 23}},
	} {
		check.Each(t, name, func(t *testing.T) {
			f := usual(t, FocusView{Mode: c.mode})
			show := func(on bool) *emu.Picture {
				c.set(f, on)
				f.Put(Redraw, f.Word(Redraw)|allSigns)
				f.Frames(3)
				p := f.Look()
				for y := 38; y < 53; y++ { // the other VFO is gray without split. tests/license looks at that
					for x := range 97 {
						p[y][x] = cmp.Or(map[uint16]uint16{0x6B6D: emu.White}[p[y][x]], p[y][x])
					}
				}
				return p
			}
			off, on := show(false), show(true)
			lit := 0
			for y := range 53 {
				for x := range emu.WIDTH {
					if on[y][x] == off[y][x] {
						continue
					}
					check.That(t, x >= c.at[0] && x < c.at[2] && y >= c.at[1] && y < c.at[3], "%d, %d has changed", x, y)
					check.That(t, on[y][x] == 0 || Same(on[y][x], InAmber), "%d, %d is %x", x, y, on[y][x])
					if on[y][x] != 0 {
						lit++
					}
				}
			}
			check.That(t, lit > 10, "there is nothing")
			check.That(t, samePart(show(false), off, 0, 0, emu.WIDTH, 53), "it does not go")
		})
	}
}

func TestAGCOffIsAmber(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{})
	for _, c := range []struct {
		agc  int
		text string
		ink  int
	}{{0, "AGC--", InAmber}, {1, "AGC-S", InWhite}, {2, "AGC-F", InWhite}, {0, "AGC--", InAmber}, {3, "AGC-A", InWhite}} {
		for f.Byte(Settings+AtAGC)&3 != c.agc {
			f.Press(KeyAGC)
		}
		f.Frames(2)
		check.Equal(t, f.Says(83, 2, 5, emu.Small, c.ink), c.text)
	}
	f.Call(drawMain) // and it is the only thing in amber: what stock paints next has its own color
	f.Frames(2)
	with := f.Look()
	f.PutByte(Settings+AtAGC, 0)
	f.Call(drawMain)
	f.Frames(2)
	check.That(t, samePart(f.LCD, with, 0, 12, emu.WIDTH, 53) && samePart(f.LCD, with, 0, 0, 83, 12) && samePart(f.LCD, with, 113, 0, emu.WIDTH, 12), "something else has changed")
}

// By day black is white. The red of the tile is a dark one then, and black letters on it could not be read.
func TestTheLettersOfTheTileByDay(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{})
	SetDay(f.Head, true)
	f.Call(drawMain)
	f.Frames(2)
	sendNow(f, 3)
	tile := f.LCD.Colors(41, 1, 59, 11)
	check.That(t, len(tile) == 2 && tile[1] == emu.White && tile[0] == f.LCD[1][41] && tile[0] != 0, "the tile has the colors %x", tile)
	receiveNow(f, 6)
	check.That(t, f.LCD.All(41, 1, 59, 11, f.LCD[0][0]), "something is left of it")
}
