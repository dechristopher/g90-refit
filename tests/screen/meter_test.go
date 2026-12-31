package screen

import (
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The scales above and below the segments: one is for the signal and one for the power, and the one that does not count is dimmed.

const dimWhite = 0x5F5F5F

// The rows and columns of both scales, without the segments in between.
var (
	signalScale = [][4]int{{8, 53, 113, 59}, {0, 56, 7, 62}}
	powerScale  = [][4]int{{0, 68, 119, 75}, {114, 59, 158, 60}} // and the box of the SWR
)

// inkOf is the one color of all that is there.
func inkOf(f *Focus, parts [][4]int) int {
	f.T.Helper()
	var inks []uint16
	for _, p := range parts {
		for _, c := range f.LCD.Colors(p[0], p[1], p[2], p[3]) {
			if c != 0 && !slices.Contains(inks, c) {
				inks = append(inks, c)
			}
		}
	}
	check.That(f.T, len(inks) == 1, "the scale has the colors %x", inks)
	for _, ink := range []int{InWhite, dimWhite} {
		if Same(inks[0], ink) {
			return ink
		}
	}
	return int(inks[0])
}

func scalesAre(f *Focus, signal, power int) {
	f.T.Helper()
	check.Equal(f.T, [2]int{inkOf(f, signalScale), inkOf(f, powerScale)}, [2]int{signal, power})
}

func TestTheScalesAreWhereStockHasThem(t *testing.T) {
	t.Parallel()
	f, stock := usual(t, FocusView{}), usual(t, FocusView{Patches: emu.HeadPatches("meter-head")})
	for y := 53; y < 76; y++ {
		for x := range emu.WIDTH {
			check.That(t, y < 59 && x > 112 || (f.LCD[y][x] == 0) == (stock.LCD[y][x] == 0), "%d, %d is another one", x, y) // there is the SWR
		}
	}
}

func TestTheScaleThatCountsIsBright(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{Freq: 14_060_000})
	scalesAre(f, InWhite, dimWhite)
	before := f.Look()
	for range 3 {
		sendWith(f, 1.5)
		scalesAre(f, dimWhite, InWhite)
		receiveNow(f, 1)
		scalesAre(f, dimWhite, InWhite)
		f.Frames(500/85 + 1) // half a second later the signal has its scale again
		scalesAre(f, InWhite, InWhite)
		f.Frames(1000 / 85)
		scalesAre(f, InWhite, InWhite)
		f.Frames(600/85 + 1) // and 2 s later the power does not count any more, together with the SWR
		scalesAre(f, InWhite, dimWhite)
		check.Equal(t, swrSays(f), "SWR")
		check.That(t, samePart(f.LCD, before, 0, 53, emu.WIDTH, 60) && samePart(f.LCD, before, 0, 66, emu.WIDTH, 76), "it is not as before")
	}
}

// With Break-In the radio receives between two dits.
func TestTheScalesDoNotFlickerWithTheKey(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{Freq: 14_060_000})
	sendWith(f, 1.5)
	for n := range 60 {
		f.TX = n%5 < 2 // 3 frames are 255 ms
		f.Frame()
		scalesAre(f, dimWhite, InWhite)
	}
}

func TestTheScalesAfterAnotherScreen(t *testing.T) {
	// The painter of all of the screen does not know them. And whatever is in the memory after power-on.
	t.Parallel()
	for _, junk := range []int{0, -1, 0x12345678, 0x32F} { // the last one has just sent, with an SWR of 4.7
		f := usual(t, FocusView{Freq: 14_060_000})
		if junk == 0x32F {
			junk |= f.Now / 64 << 16
		}
		f.Put(0x200098B6, junk)
		f.Call(drawMain)
		scalesAre(f, InWhite, dimWhite) // at once
		f.Frame()
		scalesAre(f, InWhite, dimWhite)
		check.Equal(t, swrSays(f), "SWR")
		sendNow(f, 1)
		f.Call(drawMain)
		scalesAre(f, dimWhite, InWhite)
		f.Frame()
		scalesAre(f, dimWhite, InWhite)
	}
}

// The clock for it has 16 bits, and they are over after 35 minutes.
func TestTheScalesAfterALongTime(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{Freq: 14_060_000})
	sendWith(f, 1.5)
	last := f.Now
	receiveNow(f, 30)
	const wraps = 64 << 16 // half ms
	for n := range 24 {
		f.Now = last + (n+1)*wraps/8 + 500 // every eighth time it is what it was right after sending
		f.Put(HalfMs, f.Now)
		f.Frame()
		scalesAre(f, InWhite, dimWhite)
	}
}

func TestAnSWRAbove3IsRed(t *testing.T) {
	t.Parallel()
	for swr, ink := range map[float64]int{1: InWhite, 2: InWhite, 3: InWhite, 3.1: InRed, 3.6: InRed, 4: InRed} {
		f := usual(t, FocusView{Freq: 14_060_000})
		sendWith(f, swr)
		of := func() []uint16 { return f.LCD.Colors(swrLeft, swrTop, swrRight, swrTop+6) }
		for range 3 {
			seen := of()
			check.That(t, len(seen) == 2 && seen[0] == 0 && Same(seen[1], ink), "%.1f has the colors %x", swr, seen)
			receiveNow(f, 6) // it stays, and so does its color
		}
		f.Frames(30)
		seen := of()
		check.That(t, len(seen) == 2 && Same(seen[1], dimWhite), "the word has the colors %x", seen)
	}
}

// What is in between, and the end of the scale, have colors of their own in stock.
func TestTheMarksOfTheSWRKeepTheirColors(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{Freq: 14_060_000})
	colors := func() (out []uint16) {
		for _, x := range [][2]int{{127, 131}, {140, 144}, {152, 159}} {
			out = append(out, slices.DeleteFunc(f.LCD.Colors(x[0], 69, x[1], 75), func(c uint16) bool { return c == 0 })...)
		}
		return out
	}
	has := func(want ...int) {
		t.Helper()
		seen := colors()
		check.Equal(t, len(seen), len(want))
		for n, ink := range want {
			check.That(t, Same(seen[n], ink), "mark %d is %x", n, seen[n])
		}
	}
	has(0x005F5F, 0x00005F, 0x00005F)
	sendWith(f, 1.5)
	has(0x00FFFF, 0x0000FF, 0x0000FF)
}
