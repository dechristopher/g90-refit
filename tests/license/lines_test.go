package license_test

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Dashed lines on the scope and the waterfall, where the segments end.

const boundary = 0x421F // #ff4040 as the screen has it

// rows of the picture: from, and to but not with it
type rows [2]int

var (
	scopeRows     = rows{ScopeTop, 112}
	waterfallRows = rows{WaterfallTop, emu.HEIGHT}
	aboveDecoder  = rows{WithDecoder, DecoderTop}
)

func newLines(t testing.TB, license, code int) *owner {
	t.Helper()
	r := newOwner(t, license)
	r.PutByte(Zoom, code)
	return r
}

func (r *owner) frames(n int) {
	r.T.Helper()
	for range n {
		r.Spectrum(Flat(0))
	}
}

func (r *owner) red(x, y int) bool { return r.LCD[y][x] == boundary }

// dashed are the columns with such a line: three rows on, two off. In the waterfall it moves down by a row each time.
func (r *owner) dashed(where rows) (seen []int) {
	r.T.Helper()
	shifts, most := 5, 0
	if where == scopeRows { // the other lines, the labels and the trace are on top of it
		shifts, most = 1, 16
	}
	for x := range emu.WIDTH {
		any, least := false, emu.HEIGHT
		for shift := range shifts {
			wrong := 0
			for y := where[0]; y < where[1]; y++ {
				any = any || r.red(x, y)
				wrong += b2i(r.red(x, y) != ((y-where[0]+shift)%5 < 3))
			}
			least = min(least, wrong)
		}
		if any {
			check.That(r.T, least <= most, "the line in column %d is not dashed: %d pixels are wrong", x, least)
			seen = append(seen, x)
		}
	}
	return seen
}

// expected are the columns where these places are, if they are on the screen.
func expected(ends []int, dial, mode, code int) (out []int) {
	for _, e := range ends {
		if x := Column(e-dial, code, StationAt(mode, 700)); x >= 0 && x < emu.WIDTH {
			out = append(out, x)
		}
	}
	return sorted(out)
}

// mustEnd compares the dashed lines of the scope with the ends of segments. The orange line where the radio transmits is on top of them.
func (r *owner) mustEnd(ends []int, dial, mode, code int) int {
	r.T.Helper()
	orange := map[int]bool{}
	for x := range emu.WIDTH {
		n := 0
		for y := scopeRows[0]; y < scopeRows[1]; y++ {
			n += b2i(r.LCD[y][x] == Orange)
		}
		orange[x] = n > 8
	}
	want := expected(ends, dial, mode, code)
	count := len(want)
	want = slices.DeleteFunc(want, func(x int) bool { return orange[x] })
	check.Equal(r.T, fmt.Sprint(r.dashed(scopeRows)), fmt.Sprint(want), "mode %d, %d Hz, span %d", mode, dial, code)
	return count
}

func TestDashedLinesWhereTheSegmentsOfTheChartEnd(t *testing.T) {
	t.Parallel()
	for license := technician; license <= extra; license++ {
		check.Each(t, usaNames[license], func(t *testing.T) {
			x, r, some := emu.Rand(license), newLines(t, license, 0), 0
			every := sorted(slices.Concat(usaCW[license].ends(), usaData[license].ends(), usaPhone[license].ends()))
			codes := []int{0, 0, 43, 46, 51, 55}
			for range 130 {
				mode, code := x.IntN(8), codes[x.IntN(len(codes))]
				hz := every[x.IntN(len(every))] + x.IntN(Span(code)) - Span(code)/2
				r.PutByte(Zoom, code)
				r.tune(0, hz, mode)
				r.frames(1)
				some += r.mustEnd(inUSA(license, mode).ends(), hz, mode, code)
			}
			check.That(t, some > 25, "only %d lines", some)
		})
	}
}

func TestDashedLinesOn60m(t *testing.T) {
	t.Parallel()
	r := newLines(t, extra, 0)
	for _, c := range []struct {
		mode, half int // of a signal in a channel
		band       bool
	}{{USB, 1400, true}, {UData, 1400, true}, {CW, 125, true}, {LSB, 0, true}, {AM, 0, false}, {FM, 0, false}} {
		var ends []int
		if c.band {
			ends = append(ends, 5_351_500, 5_366_500)
		}
		if c.half != 0 {
			for _, middle := range []int{5_332_000, 5_348_000, 5_373_000, 5_405_000} {
				ends = append(ends, middle-c.half, middle+c.half)
			}
		}
		for _, dial := range []int{5_340_000, 5_358_500, 5_390_000} {
			r.tune(0, dial, c.mode)
			r.frames(1)
			r.mustEnd(ends, dial, c.mode, 0)
		}
	}
	r = newLines(t, technician, 0)
	r.tune(0, 5_358_500, CW)
	r.frames(1)
	check.Equal(t, len(r.dashed(scopeRows)), 0, "lines for a Technician")
}

func TestTheWaterfallHasThemTooAndOldRowsKeepTheirs(t *testing.T) {
	t.Parallel()
	for _, decoder := range []bool{false, true} {
		check.Each(t, decoder, func(t *testing.T) {
			r, where := newLines(t, general, 48), waterfallRows
			r.Flag(FlagDecoder, decoder)
			if decoder {
				where = aboveDecoder
			}
			r.tune(0, 14_026_000, CW)
			r.frames(20)
			first := expected([]int{14_025_000}, 14_026_000, CW, 48)
			check.Equal(t, len(first), 1, "lines")
			check.Equal(t, r.dashed(where), first)
			for range 4 {
				before := r.Look()
				r.frames(1)
				for y := where[0] + 1; y < where[1]; y++ { // it moves down with the rest
					for x := range emu.WIDTH {
						check.Equal(t, r.red(x, y), before[y-1][x] == boundary, "%d, %d", x, y)
					}
				}
			}
			r.tune(0, 14_024_000, CW)
			r.frames(5)
			second := expected([]int{14_025_000}, 14_024_000, CW, 48)
			count := func(x, from, to int) (n int) {
				for y := from; y < to; y++ {
					n += b2i(r.red(x, y))
				}
				return n
			}
			top, end := where[0], where[1]
			check.Equal(t, []int{count(second[0], top, top+5), count(second[0], top+5, end), count(first[0], top, top+5)}, []int{3, 0, 0}, "new rows")
			check.That(t, count(first[0], top+5, end) >= 3, "the old line is gone")
			r.frames(15)
			check.Equal(t, r.dashed(where), second)
		})
	}
}

// The lines are for the mode and the segments of the VFO that transmits, on the picture of the one that receives.
func TestSplitAndTransmitting(t *testing.T) {
	t.Parallel()
	r := newLines(t, general, 46)
	must := func(want []int) { t.Helper(); check.Equal(t, r.dashed(scopeRows), want) }
	r.tune(0, 14_222_000, CW)
	r.tune(1, 14_230_000, USB)
	r.frames(1)
	must(expected([]int{14_225_000}, 14_222_000, CW, 46))
	r.tune(0, 14_148_000, CW)
	r.tune(1, 14_230_000, USB)
	r.frames(1)
	must(expected([]int{14_150_000}, 14_148_000, CW, 46))
	r.Flag(FlagSplit, true)
	r.frames(1)
	must(nil) // nothing ends there for a voice of a General
	r.tune(0, 14_222_000, CW)
	r.tune(1, 14_227_000, USB)
	r.frames(1)
	must(expected([]int{14_225_000}, 14_222_000, CW, 46))
	r.SpectrumAt(Flat(0), true, 0)
	must(expected([]int{14_225_000}, 14_227_000, CW, 46))
}

// The middle of the scope is where the radio is tuned: to the input of the repeater, while it transmits.
func TestDashedLinesAtTheInputOfARepeater(t *testing.T) {
	t.Parallel()
	r := newLines(t, off, 46)
	abroad(r.Head, region3, 1)
	r.Main = Version()
	r.PutHalf(OurSaved+84, 0x80)
	r.tune(0, 29_612_000, FM)
	r.frames(1)
	r.mustEnd(nil, 29_612_000, FM, 46)
	r.SpectrumAt(Flat(0), true, 0)
	check.Equal(t, r.dashed(scopeRows), expected([]int{29_510_000}, 29_512_000, FM, 46))
	r.tune(0, 29_698_000, FM)
	r.frames(1)
	r.mustEnd([]int{29_700_000}, 29_698_000, FM, 46)
}

func TestWithoutALicenseThereAreNone(t *testing.T) {
	t.Parallel()
	for _, license := range []int{off, 5, 6, 7} {
		check.Each(t, license, func(t *testing.T) {
			r := newLines(t, license, 0)
			for _, c := range [][2]int{{14_026_000, CW}, {5_358_500, USB}} {
				r.tune(0, c[0], c[1])
				r.frames(20)
				for y := range emu.HEIGHT {
					for x := range emu.WIDTH {
						check.That(t, !r.red(x, y), "red at %d, %d", x, y)
					}
				}
			}
		})
	}
}

func TestDashedLinesAbroad(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		where, license, mode, dial int
		ends                       []int
	}{
		{germany, 2, CW, 3_798_000, []int{3_800_000}},
		{germany, 2, USB, 21_150_000, []int{21_151_000}},
		{uk, 3, USB, 5_300_000, []int{5_292_000, 5_298_000, 5_307_000}},
		{germany, 1, CW, 5_353_000, nil},
		{germany, 3, CW, 5_353_000, []int{5_351_500}},
		{uk, 3, CW, 5_262_000, []int{5_258_500, 5_264_000}},
		{australia, 3, CW, 3_702_000, []int{3_700_000}},
		{japan, 3, LSB, 3_600_000, []int{3_599_000, 3_612_000}},
		{japan, 1, CW, 7_031_000, nil},
		{region1, 1, LSB, 7_051_000, []int{7_050_000}},
		{region2, 1, AM, 14_290_000, []int{14_285_000, 14_300_000}},
	} {
		check.Each(t, fmt.Sprint(law[c.where].name, " ", c.dial), func(t *testing.T) {
			r := newLines(t, off, 46) // 12.8 kHz
			abroad(r.Head, c.where, c.license)
			r.tune(0, c.dial, c.mode)
			r.frames(1)
			r.mustEnd(c.ends, c.dial, c.mode, 46)
		})
	}
}
