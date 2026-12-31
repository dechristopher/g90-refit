package focus

import (
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The waterfall: 129 columns for the 160 of the scope, in 15 shades.

const (
	columns    = FocusRight - FocusLeft + 1
	bottom     = 95  // with large letters below it
	bottomThin = 114 // with a thin line
	bottomAll  = 119 // without text
	ringRows   = 73
	ringBytes  = 65
	newestAt   = FocusRAM + 2
	brightest  = 14
)

// fall is a pixel of it.
func fall(f *Focus, x, y int) uint16 { return f.LCD[FocusTop+y][FocusLeft+x] }

func fallRow(f *Focus, y int) []uint16 { return f.LCD[FocusTop+y][FocusLeft : FocusRight+1] }

// kept is all of it as it is in memory, 0 to 15 for every column.
func kept(h *emu.Head) (rows [ringRows][columns]int) {
	all := h.Read(Waterfall, ringRows*ringBytes)
	for y := range rows {
		for x := range rows[y] {
			rows[y][x] = int(all[y*ringBytes+x/2] >> (4 * (x % 2)) & 15)
		}
	}
	return rows
}

func only(x, level int) []int {
	levels := make([]int, emu.WIDTH)
	levels[x] = level
	return levels
}

func isFull(f *Focus, end int) bool {
	for y := FocusTop; y < end; y++ {
		if f.LCD.Blank(FocusLeft, y, FocusRight+1, y+1) {
			return false
		}
	}
	return true
}

func TestEveryColumnOfTheScopeHasItsPlace(t *testing.T) {
	t.Parallel()
	f, seen := NewFocus(t, FocusView{}), []int{}
	for x := range emu.WIDTH {
		f.Levels = only(x, 35)
		f.Frames(2) // there are dots on every second row
		row, usual := fallRow(f, 1), 100
		if x > 40 {
			usual = 5
		}
		at := Where(row, func(c uint16) bool { return c != row[usual] })
		if x == 0 {
			continue // the row before it is another
		}
		check.Equal(t, at, []int{Squeezed(x)}, "column", x)
		seen = append(seen, at[0])
	}
	check.That(t, slices.IsSorted(seen) && seen[79] == 64, "they are at %v", seen)
	check.Equal(t, len(slices.Compact(seen)), columns)
}

// shades are the levels of the 15, close together where the noise ends and weak stations begin.
var shades = []int{0, 4, 6, 8, 9, 10, 11, 12, 13, 15, 18, 21, 25, 30, 35}

// shadeOf is the number of the nearest one, the brighter of two.
func shadeOf(level int) (best int) {
	for n, s := range shades {
		if max(s-level, level-s) <= max(shades[best]-level, level-shades[best]) {
			best = n
		}
	}
	return best
}

func TestItFallsByARowWithEveryFrameAndTheStrongerOneIsSeen(t *testing.T) {
	t.Parallel()
	r, f := emu.Rand(4), NewFocus(t, FocusView{NoDecoder: true})
	var rows [][]int
	for range 80 {
		levels := make([]int, emu.WIDTH)
		for x := range levels {
			levels[x] = r.IntN(36)
		}
		rows, f.Levels = append(rows, levels), levels
		f.Frame()
	}
	colors := map[int]uint16{}
	for y := 1; y < ringRows; y += 2 {
		var want [columns]int
		for x, level := range rows[len(rows)-1-y] {
			want[Squeezed(x)] = max(want[Squeezed(x)], shadeOf(level))
		}
		for x, shade := range want {
			if x >= 62 && x <= 66 { // the mark in the middle
				continue
			}
			if _, known := colors[shade]; !known {
				colors[shade] = fall(f, x, y)
			}
			check.Equal(t, fall(f, x, y), colors[shade], "column %d of row %d", x, y)
		}
	}
	different := map[uint16]bool{}
	for _, c := range colors {
		different[c] = true
	}
	check.That(t, len(colors) >= 14 && len(different) >= 14, "there are only %d colors for %d shades", len(different), len(colors))
	f.Whole()
}

func TestItsShadesAreCloseTogetherWhereTheNoiseEnds(t *testing.T) {
	t.Parallel()
	for _, contrast := range []int{0, 2} { // the color of each level is that of the usual screen, or of one close to it for strong stations
		check.Each(t, contrast, func(t *testing.T) {
			f, plain := pair(t, FocusView{NoDecoder: true})
			for _, each := range []*Focus{f, plain} {
				each.PutByte(Newer+4, contrast<<4)
				each.Put(Redraw, -1)
			}
			for level := range 36 {
				for _, each := range []*Focus{f, plain} {
					each.Levels = Flat(level)
					each.Frames(8)
				}
				near, most := shades[shadeOf(level)], 2
				if level >= 8 && level <= 13 {
					most = 0
				}
				check.Between(t, near-level, -most, most)
				if level == near {
					check.Equal(t, f.LCD[47][25], plain.LCD[114][5], "level", level)
				}
			}
		})
	}
}

func TestItsColorsAreThoseOfThePalette(t *testing.T) {
	t.Parallel()
	for _, palette := range []int{0, 3, 7} {
		f, plain := pair(t, FocusView{NoDecoder: true})
		for _, each := range []*Focus{f, plain} {
			each.PutByte(ColorsAt, palette)
			each.Put(Redraw, -1)
			each.Levels = append(make([]int, 40), slices.Repeat([]int{35}, 120)...)
			each.Frames(60)
		}
		check.Equal(t, f.LCD[60][25], plain.LCD[124][5])
		check.Equal(t, f.LCD[60][140], plain.LCD[124][150])
	}
}

func TestThePassbandIsAboveItAndItsEdgesInIt(t *testing.T) {
	t.Parallel()
	for _, code := range []int{50, 53, 0} {
		for _, mode := range []int{CW, CWR} {
			check.Each(t, name(code, " ", mode), func(t *testing.T) {
				f, plain := pair(t, FocusView{Mode: mode})
				for _, each := range []*Focus{f, plain} {
					each.Levels = make([]int, emu.WIDTH)
					each.PutByte(Zoom, code)
					each.Press(KeyFilter)
					each.Filter(5)
					each.PutByte(FilterActive, 0)
					each.Rest(3000)
					each.Frames(60)
				}
				row := plain.LCD[96][:] // of stock's scope, between two lines of the grid
				teal := Where(row, func(c uint16) bool { return c != 0 && c != GridLine && !Same(c, InAmber) })
				bar := Where(f.LCD[44][FocusLeft:FocusRight+1], func(c uint16) bool { return Same(c, InBlue) })
				ends := []int{bar[0], bar[len(bar)-1]}
				for n, x := range []int{teal[0], teal[len(teal)-1]} {
					check.Between(t, ends[n], Squeezed(x)-1, Squeezed(x)+1)
				}
				for _, x := range ends {
					dots := fall(f, x, 0) != fall(f, x, 1)
					for y := 0; y < bottom-FocusTop; y += 2 {
						dots = dots && fall(f, x, y) == fall(f, x, 0)
					}
					check.That(t, dots || x >= 63 && x <= 65, "there are no dots below column %d", x)
				}
				f.Whole()
			})
		}
	}
}

// above are the columns of the row over the waterfall that have this color.
func above(f *Focus, ink int) []int {
	return Where(f.LCD[43][FocusLeft:FocusRight+1], func(c uint16) bool { return Same(c, ink) })
}

func TestWhereItSendsAndWhereItListens(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{RIT: 100, XIT: -200})
	f.PutByte(Zoom, 53)
	f.Frames(2)
	sends, listens := Squeezed(Column(-200, 53, 0)), Squeezed(Column(100, 53, 0))
	check.Equal(t, above(f, InAmber), []int{sends})
	check.Equal(t, above(f, InBlue), []int{listens})
	check.Equal(t, Count(f.LCD[43][FocusLeft:FocusRight+1], func(c uint16) bool { return c != 0 }), 2)
	check.That(t, Same(fall(f, sends, 0), InAmber) && Same(fall(f, listens, 0), InBlue), "the lines do not go on")
	f.Whole()
	split := NewFocus(t, FocusView{Bits: FlagSplit})
	split.PutByte(Zoom, 50)
	split.Put(Settings+16+AtFreq, 14_063_000)
	split.Frames(2)
	check.That(t, slices.Contains(above(split, InAmber), Squeezed(Column(1500, 50, 0))), "it is at %v", above(split, InAmber))
	split.Put(Settings+16+AtFreq, 7_063_000) // not to be seen here
	split.Frames(2)
	check.Equal(t, len(above(split, InAmber)), 0)
}

func TestItGoesAlongWithTheScope(t *testing.T) {
	t.Parallel()
	for _, by := range []int{1, -1, 7, -40, 159, -300} { // VFO Scroll: what has been drawn is where its frequency is now
		check.Each(t, by, func(t *testing.T) {
			f, r := NewFocus(t, FocusView{NoDecoder: true}), emu.Rand(5)
			for range 75 {
				for x := range f.Levels {
					f.Levels[x] = r.IntN(36)
				}
				f.Frame()
			}
			before := kept(f.Head)
			check.Equal(t, f.Call("view_moves", 1000, 1000+by), 1)
			far := columns*(1000+by)/emu.WIDTH - columns*1000/emu.WIDTH
			now := kept(f.Head)
			for y := range now {
				check.Equal(t, now[y][:], shifted(before[y][:], far), "row", y)
			}
			f.Call("view_moves", 1000+by, 1000)
			now = kept(f.Head)
			for y := range now {
				check.That(t, max(far, -far) > 40 || slices.Equal(now[y][41:88], before[y][41:88]), "row %d is not back", y)
			}
		})
	}
}

// shifted is a row that has gone to the left by so many columns.
func shifted(row []int, by int) []int {
	out := make([]int, len(row))
	for x := range out {
		if from := x + by; from >= 0 && from < len(row) {
			out[x] = row[from]
		}
	}
	return out
}

func TestSmallStepsAddUp(t *testing.T) {
	t.Parallel()
	const first = 175_321
	f := NewFocus(t, FocusView{})
	f.Levels = only(80, 35)
	f.Frame()
	for place := first; place > first-60; place-- {
		f.Call("view_moves", place, place-1)
	}
	f.Levels = make([]int, emu.WIDTH)
	f.Frame()
	row := fallRow(f, 1)
	at := Where(row, func(c uint16) bool { return c != row[0] })
	check.Equal(t, at[len(at)-1], 64+columns*first/emu.WIDTH-columns*(first-60)/emu.WIDTH)
}

// stationIn says where the station is in the newest rows of the waterfall: at most a column beside this one.
func stationIn(t *testing.T, h *emu.Head, rows, column int) (seen int) {
	t.Helper()
	ring, newest := kept(h), h.Byte(newestAt)
	for n := range min(rows, ringRows) {
		at := Where(ring[(newest+n)%ringRows][:], func(shade int) bool { return shade == brightest })
		for _, x := range at {
			check.Between(t, x, column-1, column+1, "row", n)
		}
		seen += b2i(len(at) > 0)
	}
	return seen
}

func TestAStationStaysAStraightLineWhileTheDialTurns(t *testing.T) {
	t.Parallel()
	for _, code := range []int{46, 50} { // VFO Scroll as a whole: every row that is still there has the station where it is now
		for _, way := range []int{Straight, Push, Page} {
			check.Each(t, name(code, " ", way), func(t *testing.T) {
				s, r := NewScroller(t, ScrollView{Way: way, Code: code}), emu.Rand(1)
				s.PutByte(CWView, FocusThin)
				station, places, most := float64(s.Hz()+400), map[int]bool{}, 0
				for step := range 70 {
					by := []int{-1, 2, 3}[r.IntN(3)] * Span(code) / 40
					if step >= 35 {
						by = -by
					}
					s.SetHz(s.Hz() + by)
					levels := make([]int, emu.WIDTH)
					if x := OnScope(station, s.Place(), code); x >= 0 && x < emu.WIDTH {
						levels[x] = 35
					}
					place := s.NextOf(levels)
					places[place] = true
					most = max(most, stationIn(t, s.Head, step+1, Squeezed(OnScope(station, place, code))))
				}
				check.That(t, len(places) > 3 && most >= 8 && s.Byte(InView) == 1, "it was in %d rows, at %d places", most, len(places))
			})
		}
	}
}

func TestTheWaterfallGoesAlongWhenTheScopeGlidesBack(t *testing.T) {
	t.Parallel()
	s := NewScroller(t, ScrollView{Way: Push}) // Recenter: the station stays a straight line, and the bar above it goes to the middle
	s.PutByte(CWView, FocusThin)
	s.PutByte(RecenterAt, 0x13)
	station := float64(s.Hz() + 2500)
	next := func() {
		levels := make([]int, emu.WIDTH)
		if x := OnScope(station, s.Place(), 48); x >= 0 && x < emu.WIDTH {
			levels[x] = 35
		}
		s.NextOf(levels)
	}
	next()
	s.SetHz(s.Hz() + 2600)
	next()
	start := s.Place()
	for n := range 33 + 45 {
		next()
		stationIn(t, s.Head, n, Squeezed(OnScope(station, s.Place(), 48)))
	}
	check.That(t, s.Place()-start > 30 && math.Abs(s.OffMiddle()) <= 1, "it is %g columns off the middle", s.OffMiddle())
}

func TestTheBoundariesOfTheLicense(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{Freq: 14_025_600})
	f.PutByte(More, 2<<2)
	f.PutByte(Zoom, 50)
	f.Levels = make([]int, emu.WIDTH)
	f.Frames(60)
	places := []int{}
	for _, away := range []int{-600, -600, -600, -900, -900, -2300, 2300} { // they stand still while the waterfall runs, and move with the dial at once
		if hz := 14_025_000 - away; f.Freq() != hz {
			f.Put(Settings+AtFreq, hz)
			f.Call(0x0800D2B8)
		}
		at := Squeezed(Column(away, 50, 0))
		for y := 43; y < bottom; y++ {
			check.Equal(t, Same(f.LCD[y][FocusLeft+at], InRed), y < 46 || (y-46)%5 < 3, "%d Hz, row %d", away, y)
			for x := range columns {
				check.That(t, x == at || y < 46 || !Same(f.LCD[y][FocusLeft+x], InRed), "%d Hz: column %d is red, too", away, x)
			}
		}
		places = append(places, at)
		f.Frame()
	}
	check.That(t, slices.Min(places) < 10 && slices.Max(places) > 118 && len(slices.Compact(places)) == 4, "they are at %v", places)
}

func TestTheSpanIsBelowItIfThereIsNoText(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{NoDecoder: true})
	says := func(want string) {
		t.Helper()
		check.Equal(t, f.Says(84-2*len(want), 120, len(want), emu.Tiny, InGray), want)
	}
	last := ""
	for _, c := range []struct {
		code int
		says string
	}{{0, "48 kHz"}, {50, "5 kHz"}, {53, "2.5 kHz"}, {46, "12.8 kHz"}, {55, "1.6 kHz"}} {
		f.PutByte(Zoom, c.code)
		f.Frames(80)
		last = c.says
		says(last)
		check.That(t, isFull(f, bottomAll), "the waterfall ends too early")
		f.Whole()
	}
	f.Flag(FlagDecoder, true)
	f.Frames(2)
	lines, cursor := f.Written()
	check.That(t, lines[0].Text == "" && lines[1].Text == "" && cursor == 0, "the text says %v", lines)
	f.Whole()
	f.Flag(FlagDecoder, false)
	f.Frames(2)
	says(last)
	f.Whole()
}

// The bar has a gap where the notch is, with its line in the middle.
func TestTheNotchIsAGapInTheBar(t *testing.T) {
	t.Parallel()
	const notch, at50, at100, at300 = 0x20008900, 0, 1, 3 // see notch.h
	for _, mode := range []int{CW, CWR} {
		for width, hz := range map[int]int{at50: 50, at100: 100, at300: 300} {
			check.Each(t, name(mode, " ", hz), func(t *testing.T) {
				f := NewFocus(t, FocusView{Mode: mode, Filters: StockFilters, Pitch: 700})
				f.PutByte(Zoom, 53)
				f.PutHalf(OurSaved, width<<12|1<<15|350) // at 700 Hz, whatever the dial does
				f.PutHalf(notch+16, 700)
				f.PutByte(notch+24, 1)
				f.Frames(2)
				bar := Where(f.LCD[44][FocusLeft:FocusRight+1], func(c uint16) bool { return Same(c, InBlue) })
				line := Where(fallRow(f, 0), func(c uint16) bool { return c == emu.White })
				check.Equal(t, line, []int{Squeezed(80)})
				before, after := bar[0], bar[len(bar)-1]
				check.That(t, before < line[0] && line[0] < after, "the bar goes from %d to %d", before, after)
				for _, x := range bar {
					if x < line[0] {
						before = x
					} else {
						after = min(after, x)
					}
				}
				half := float64(hz) / 2 / float64(Span(53)) * 129
				check.Near(t, float64(line[0]-before), half+1, 1.1)
				check.Near(t, float64(after-line[0]), half+1, 1.1)
			})
		}
	}
}
