package scroll

import (
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Both units.

func TestNothingOnTheScopeIsOutOfReach(t *testing.T) {
	t.Parallel()
	// Tuning far down, and up again: from 32 kHz on the last columns on the other side stayed empty, 18 at 32 kHz, until V1.129.
	for _, way := range []int{Push, Page} {
		for _, c := range []struct {
			code, mode int
			away       float64 // columns that Push goes to the side
		}{{0, CW, 1.5}, {41, SSB, 17}, {42, CW, 40}, {42, SSB, 40}, {43, SSB, 40}} {
			check.Each(t, name(way, " ", c.code, " ", c.mode), func(t *testing.T) {
				v := view(way, c.code, c.mode)
				v.Hz = 14_050_000
				if c.mode == SSB {
					v.Hz = 14_200_000
				}
				b := NewUnits(t, v)
				for _, by := range []int{-1500, 1500} {
					for range 26 {
						b.Turn(by)
						b.Hear(6)
						b.Exchange()
						b.Show()
					}
					b.Hear(60)
					b.Exchange()
					b.Show()
					b.Exchange()
					b.Hear(60)
					b.Show()
					b.Main.PutHalf(Pixels, slices.Repeat([]int{9}, 160)...)
					b.Main.Call("send_levels", Pixels, LevelsSent, 160)
					check.Equal(t, emu.AsHalves(b.Main.Read(LevelsSent, 320)), slices.Repeat([]int{9}, 160), "after %d Hz", by)
					check.That(t, b.Place < 0, "the picture has no place")
				}
				column := float64(Span(c.code)) / 160
				away := math.Abs(float64(b.Head.Word(PlaceAt)) - float64(b.Hz()-StationAt(c.mode, 700))/column)
				check.That(t, way == Page || away > c.away, "Push only goes %g columns to the side", away)
			})
		}
	}
}

// onColumn says that every row of the waterfall has the station on its column.
func onColumn(t *testing.T, b *Units, station int) {
	t.Helper()
	x := 80 + station - b.Head.Word(PlaceAt)
	for _, at := range b.Trail(x, 6) {
		check.Near(t, at, float64(x), 0.5) // two columns can be equally bright
	}
}

func TestTrailsStayUpright(t *testing.T) {
	t.Parallel()
	for _, way := range []int{Straight, Push, Page} { // the dial goes up and down again
		for _, c := range [][2]int{{0, CW}, {42, SSB}, {45, CW}, {48, CW}, {48, SSB}, {52, CW}, {55, CW}} {
			code, mode := c[0], c[1]
			check.Each(t, name(way, " ", c), func(t *testing.T) {
				step, home := Span(code)/20, Near(Home, code)
				b := NewUnits(t, view(way, code, mode), on(home-30, code, 1e-3), on(home+25, code, 1e-3))
				b.Air.Raw = true
				for _, hz := range []int{step * 3 / 8, FloorDiv(-step*4, 8)} {
					for range 3 {
						b.Run(5, hz, 64)
						for _, station := range []int{home - 30, home + 25} {
							if x := 80 + station - b.Head.Word(PlaceAt); x > 3 && x < 156 {
								onColumn(t, b, station)
							}
						}
					}
				}
			})
		}
	}
}

func TestTrailsStayUprightWhileItGlides(t *testing.T) {
	t.Parallel()
	home := Near(Home, 48) // the main unit's pictures are for where the scope was a moment ago
	b := NewUnits(t, view(Push, 48, CW), on(home+10, 48, 1e-3), on(home+60, 48, 1e-3))
	b.Air.Raw = true
	b.Head.PutByte(RecenterAt, 0x13)
	b.Run(4, 550, 64)
	place := b.Head.Word(PlaceAt)
	b.Run(frames[1]+12, 0, 64)
	check.Between(t, b.Head.Word(PlaceAt)-place, 18, 25)
	onColumn(t, b, home+10)
	onColumn(t, b, home+60)
}

func TestInCenterTheyDoNot(t *testing.T) {
	t.Parallel()
	b := NewUnits(t, view(Centered, 48, CW), on(Near(Home, 48), 48, 1e-3))
	b.Run(12, 150, 64)
	x := b.Trail(80-18, 30)
	slices.Sort(x)
	check.That(t, len(x) >= 11 && x[len(x)-1] == 80 && x[0] < 52, "it is at %v", x)
	var apart []float64
	for n := range x[1:] {
		apart = append(apart, x[n+1]-x[n])
	}
	check.Near(t, Median(apart), 3, 0.4)
}
