package license_test

import (
	"math"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The frequency turns amber where a license may not transmit.

func usaHead(t testing.TB) *emu.Head {
	t.Helper()
	h := emu.NewHead(t, emu.HeadPatches()...)
	abroad(h, usa, 0)
	return h
}

func TestTheSegmentsAreThoseOfTheChart(t *testing.T) {
	t.Parallel()
	var edges []int
	for _, charts := range []map[int]chart{usaCW, usaData, usaPhone} {
		for _, c := range charts {
			edges = append(edges, c.ends()...)
		}
	}
	edges = sorted(edges)
	for license := technician; license <= extra; license++ {
		check.Each(t, usaNames[license], func(t *testing.T) {
			h, r := usaHead(t), emu.Rand(license)
			for mode := range 8 {
				var try []int
				for _, e := range edges {
					for _, d := range signal[mode] {
						try = append(try, e-d-1, e-d, e-d+1)
					}
				}
				for range 60 {
					try = append(try, 500_000+r.IntN(29_500_000))
				}
				for range 120 {
					try = append(try, edges[r.IntN(len(edges))]+r.IntN(18000)-9000)
				}
				for _, hz := range try {
					if !on60m(hz) {
						want := inUSA(license, mode).has(hz+signal[mode][0], hz+signal[mode][1])
						check.Equal(t, h.Call("licensed", license, mode, hz) != 0, want, "mode %d, %d Hz", mode, hz)
					}
				}
			}
		})
	}
}

// 15 kHz for everything up to 2.8 kHz wide, and four channels outside it: the carrier 1.5 kHz below the middle, or in it for CW.
func TestThe60mBandSinceFebruary2026(t *testing.T) {
	t.Parallel()
	for _, license := range []int{general, advanced, extra} {
		check.Each(t, usaNames[license], func(t *testing.T) {
			h := usaHead(t)
			may := func(mode int, khz float64, want bool) {
				t.Helper()
				check.Equal(t, h.Call("licensed", license, mode, int(math.Round(khz*1000))) != 0, want, "mode %d, %.3f kHz", mode, khz)
			}
			for mode := range 8 {
				low, high := float64(signal[mode][0])/1000, float64(signal[mode][1])/1000
				narrow := mode != AM && mode != FM
				may(mode, 5351.5-low, narrow)
				may(mode, 5366.5-high, narrow)
				may(mode, 5358.5, narrow)
				may(mode, 5351.499-low, false)
				may(mode, 5366.501-high, false)
				for _, middle := range []float64{5332, 5348, 5373, 5405} {
					for _, by := range []float64{-4, -1.5, -0.5, 0, 0.5, 1.5, 4} {
						want := false
						switch mode {
						case USB, UData:
							want = by == -1.5
						case CW, CWR:
							want = by == 0
						}
						if middle < 5351.5 && 5351.5 < middle+by { // that is already in the 15 kHz
							want = narrow && middle+by+low >= 5351.5
						}
						may(mode, middle+by, want)
					}
				}
			}
			for mode := range 8 {
				for _, hz := range []int{5_330_500, 5_332_000, 5_355_000} {
					check.Equal(t, h.Call("licensed", technician, mode, hz), 0, "a Technician, mode %d, %d Hz", mode, hz)
				}
			}
		})
	}
}

// owner has a license, and looks at the two frequencies.
type owner struct {
	*Desk
	drawn  int
	jumper int // in the main unit: it transmits everywhere
}

func newOwner(t testing.TB, license int) *owner {
	t.Helper()
	r := &owner{Desk: NewDesk(t)}
	r.PutByte(More, license<<2)
	r.Flag(FlagSplit, false)
	r.PutByte(Settings+0x36, 0)
	r.On(0x0800AE74, func() { r.drawn++ })
	for vfo := range 2 {
		r.tune(vfo, 7_030_000, CW)
	}
	return r
}

func (r *owner) tune(vfo, hz, mode int) {
	r.Put(Settings+AtFreq+16*vfo, hz)
	r.SetMode(vfo, mode)
	r.Put(Redraw, r.Word(Redraw)|7)
}

const (
	white = "white"
	amber = "amber"
	red   = "red"
	gray  = "gray" // the VFO that is not in use
)

// both are the colors of the large and the small frequency.
type both [2]string

func (r *owner) looks(transmits bool) (out both) {
	r.T.Helper()
	sends := b2i(transmits)
	r.PutHalf(0x200056A8, Flat(3)...)
	r.PutByte(0x20000334, 1)
	r.PutByte(0x200071C7, sends)
	r.Put(0x20005678, 0x3000A0C8, r.FromMain()|r.jumper<<4, sends<<30)
	r.Call(0x0800C170)
	for n, rows := range [2][2]int{{12, 36}, {38, 52}} {
		seen := map[uint16]bool{}
		for y := rows[0]; y < rows[1]; y++ {
			for x := 23; x < 97; x++ {
				c := r.LCD[y][x]
				rgb := emu.RGB(c)
				zero := rgb[0] == rgb[2] && rgb[0] < 0x60+9 // the grey one in front
				if c != 0 && !zero {
					seen[c] = true
				}
			}
		}
		check.Equal(r.T, len(seen), 1, "colors of frequency %d: %v", n, seen)
		for c := range seen {
			least := math.MaxInt
			for name, want := range map[string][3]int{white: {255, 255, 255}, gray: {0x6C, 0x6C, 0x6C}, amber: {255, 0xBF, 0}, red: {255, 64, 64}} {
				away, rgb := 0, emu.RGB(c)
				for i := range rgb {
					away += max(rgb[i]-want[i], want[i]-rgb[i])
				}
				if away < least {
					out[n], least = name, away
				}
			}
		}
	}
	return out
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *owner) mustLook(top, below string) {
	r.T.Helper()
	check.Equal(r.T, r.looks(false), both{top, below}, "the frequencies")
}

func (r *owner) mustLookSending(top, below string) {
	r.T.Helper()
	check.Equal(r.T, r.looks(true), both{top, below}, "the frequencies while it transmits")
}

func TestTheDigitsSaySo(t *testing.T) {
	t.Parallel()
	r := newOwner(t, general)
	r.mustLook(white, gray)
	for _, c := range []struct {
		hz, mode int
		color    string
	}{{7_010_000, CW, amber}, {7_026_000, CW, white}, {7_150_000, LSB, amber}, {7_200_000, LSB, white}, {14_074_000, UData, white},
		{14_074_000, USB, amber}, {14_346_000, USB, white}, {14_348_000, USB, amber}} {
		r.tune(0, c.hz, c.mode)
		r.mustLook(c.color, gray)
	}
	r.mustLookSending(red, gray)
	r.mustLook(amber, gray)
	r.PutByte(More, extra<<2)
	r.tune(0, 7_010_000, CW)
	r.mustLook(white, gray)
	r.mustLookSending(white, gray)
}

func TestItFollowsAtOnceAndDrawsOnlyWhenSomethingChanges(t *testing.T) {
	t.Parallel()
	r := newOwner(t, general)
	r.looks(false)
	r.drawn = 0
	for range 5 {
		r.looks(false)
	}
	check.Equal(t, r.drawn, 0, "drawn for nothing")
	r.SetMode(0, USB) // the mode alone does not redraw the frequency in stock
	r.mustLook(amber, gray)
	check.Equal(t, r.drawn, 2, "drawn")
	r.PutByte(More, off)
	r.mustLook(white, gray)
	check.Equal(t, r.drawn, 4, "drawn")
	r.looks(false)
	check.Equal(t, r.drawn, 4, "drawn")
}

func TestTheVFOThatIsNotInUseIsGray(t *testing.T) {
	// With its label. With split it is the one that sends, and white again. No license is needed for that.
	t.Parallel()
	labels := func(r *owner) (out both) {
		for n, y := range []int{26, 44} {
			text := emu.Reader{Picture: r.LCD, T: t}.Text(2, y, 3, emu.Small)
			color := map[uint16]string{emu.White: white, 0x6B6D: gray}[text.Inks[0]]
			check.That(t, len(text.Inks) == 1 && color != "" && text.OnPaper(emu.Black), "%s has the colors %x", text.Text, text.Inks)
			out[n] = text.Text + " " + color
		}
		return out
	}
	hasZero := func(r *owner, ink uint16) { // in front of 7.030, darker than the digits behind it
		t.Helper()
		at := Where(r.LCD[45][23:97], func(c uint16) bool { return c == 0x630C || c == 0x39C7 })
		check.That(t, len(at) > 0 && r.LCD[45][23+at[0]] == ink, "the zero in front is not %x", ink)
	}
	for _, license := range []int{off, general} {
		r := newOwner(t, license)
		r.Put(Redraw, 0x202F)
		r.mustLook(white, gray)
		hasZero(r, 0x39C7)
		check.Equal(t, labels(r), both{"V-A white", "V-B gray"})
		r.Flag(FlagSplit, true) // stock does not draw any of it again for that
		r.mustLook(white, white)
		hasZero(r, 0x630C)
		check.Equal(t, labels(r), both{"V-A white", "V-B white"})
		r.drawn = 0
		r.mustLook(white, white)
		check.Equal(t, r.drawn, 0, "drawn for nothing")
		r.Flag(FlagSplit, false)
		r.PutByte(Settings+0x36, 1)
		r.Put(Redraw, 0x202F)
		r.mustLook(white, gray)
		check.Equal(t, labels(r), both{"V-B white", "V-A gray"})
	}
}

func TestSplitAndXITCount(t *testing.T) {
	t.Parallel()
	r := newOwner(t, general)
	r.tune(1, 7_010_000, CW)
	r.mustLook(white, gray)
	r.Flag(FlagSplit, true)
	r.mustLook(white, amber)
	r.tune(1, 7_030_000, CW)
	r.tune(0, 7_010_000, CW) // only listening there
	r.mustLook(white, white)
	r.Flag(FlagSplit, false)
	r.mustLook(amber, gray)
	r.tune(0, 7_025_200, CW)
	xit := func(hz int) { r.PutHalf(Offsets, 0, 2*hz) }
	r.mustLook(white, gray)
	xit(-300)
	r.mustLook(amber, gray)
	r.tune(0, 7_024_900, CW)
	r.mustLook(amber, gray)
	xit(300)
	r.mustLook(white, gray)
	r.PutHalf(Offsets, -300, -1) // RIT does not move the transmitter
	r.mustLook(amber, gray)
}

// Where a repeater listens counts, and not where it sends. Wide FM needs 2.5 kHz more to both sides.
func TestTheInputOfARepeaterCounts(t *testing.T) {
	t.Parallel()
	const shifted, wide, savedFM = 0x80, 0x40, OurSaved + 84
	r := newOwner(t, general)
	r.Main = Version()
	look := func(fm, hz int, want string) {
		t.Helper()
		r.PutHalf(savedFM, fm)
		r.tune(0, hz, FM)
		r.mustLook(want, gray)
	}
	look(0, 29_694_500, white)
	look(0, 29_696_000, amber)
	look(wide, 29_692_000, white)
	look(wide, 29_692_500, amber)
	look(shifted, 29_696_000, white) // it sends on 29.596
	look(shifted|wide, 29_700_000, white)
	for _, where := range []int{region1, region2, region3, japan} { // the inputs of all four repeaters, and no further
		abroad(r.Head, where, 1)
		for _, hz := range []int{29_620_000, 29_640_000, 29_660_000, 29_680_000} {
			look(shifted|wide, hz, white)
		}
		if where != region1 { // it has satellites there, but no end of FM
			look(0, 29_612_000, white)
			look(shifted, 29_612_000, amber)
		}
	}
}

func TestWithSplitTheTransmittedFrequencyIsRedWhereStockShowsIt(t *testing.T) {
	t.Parallel()
	const swapped = 0x200071D0 // stock swaps them while transmitting
	r := newOwner(t, general)
	r.Flag(FlagSplit, true)
	r.tune(1, 7_010_000, CW)
	r.looks(false)
	r.PutByte(swapped, 1)
	r.Put(Redraw, 0x2F)
	r.mustLookSending(red, white)
	r.PutByte(swapped, 0)
	r.Put(Redraw, 0x2F)
	r.mustLook(white, amber)
}

// Broadcast listening. Stock's own table of bands decides, unless a jumper in the main unit lets it transmit everywhere.
func TestWhereTheRadioDoesNotTransmitAnywayItStaysWhite(t *testing.T) {
	t.Parallel()
	const mayTransmit = 0x0800DD94
	r := newOwner(t, general)
	for _, c := range [][2]int{{9_500_000, AM}, {6_000_000, AM}, {15_000_000, USB}} {
		r.tune(0, c[0], c[1])
		r.jumper = 0
		r.mustLook(white, gray)
		check.Equal(t, r.Call(mayTransmit, c[0]), 0, "stock at %d Hz", c[0])
		r.jumper = 1
		r.mustLook(amber, gray)
		check.That(t, r.Call(mayTransmit, c[0]) != 0, "stock at %d Hz with the jumper", c[0])
	}
	r.jumper = 0
	r.tune(0, 7_010_000, CW)
	r.mustLook(amber, gray)
	check.That(t, r.Call(mayTransmit, 7_010_000) != 0, "stock at 7,010 kHz")
}

func TestOffIsWhatARadioHasAndStockToThePixel(t *testing.T) {
	t.Parallel()
	const grey, darkGrey, spare = 0x630C, 0x39C7, 0x6B6D // of the zero in front, of the one of the other VFO, and that one itself
	for _, c := range [][2]int{{7_010_000, CW}, {14_100_000, USB}, {3_900_000, UData}} {
		for _, split := range []bool{false, true} {
			var pictures []*emu.Picture
			for _, patches := range [][]string{emu.HeadPatches(), {"head"}} {
				d := &Desk{Head: emu.NewHead(t, patches...)}
				d.Put(Settings+AtFreq, c[0])
				d.SetMode(0, c[1])
				d.Flag(FlagSplit, split)
				d.Put(Redraw, 7)
				d.Spectrum(Flat(3))
				pictures = append(pictures, d.Look())
			}
			zeros, lit := 0, 0
			for y := 12; y < 52; y++ {
				for x := 23; x < 97; x++ {
					ours, stocks := pictures[0][y][x], pictures[1][y][x]
					if other := y > 37 && !split; other && ours == spare {
						ours = 0xFFFF
					} else if ours == grey || other && ours == darkGrey {
						zeros++
						check.Equal(t, stocks, 0xFFFF, "stock below the zero at %d, %d", x, y)
						continue
					}
					check.Equal(t, ours, stocks, "%d Hz at %d, %d", c[0], x, y)
					if ours != 0 {
						lit++
					}
				}
			}
			check.Equal(t, zeros > 0, c[0] < 10_000_000, "a zero in front of %d Hz", c[0])
			check.That(t, lit > 100, "the frequency is not there")
		}
	}
	for _, junk := range []int{5, 6, 7} { // licenses that do not exist
		r := newOwner(t, junk)
		r.tune(0, 7_010_000, CW)
		r.mustLook(white, gray)
	}
}

func TestTheSegmentsOfOtherCountries(t *testing.T) {
	t.Parallel()
	for where, c := range law {
		check.Each(t, c.name, func(t *testing.T) {
			h, r := usaHead(t), emu.Rand(where)
			abroad(h, where, 0)
			check.Equal(t, h.Call("licenses"), len(c.licenses), "licenses")
			var edges []int
			for _, l := range c.licenses {
				edges = append(edges, l.bands.ends()...)
			}
			for _, k := range []kind{data, voice, broadcast, repeaters} {
				edges = append(edges, planned(c.plan, k).ends()...)
			}
			edges = sorted(edges)
			for n, l := range c.licenses {
				some := 0
				for mode := range 8 {
					var try []int
					for _, e := range edges {
						for _, d := range signal[mode] {
							try = append(try, e-d-1, e-d, e-d+1)
						}
					}
					for range 60 {
						try = append(try, edges[r.IntN(len(edges))]+r.IntN(18000)-9000)
					}
					for range 20 {
						try = append(try, 500_000+r.IntN(29_500_000))
					}
					for _, hz := range try {
						if where == canada && on60m(hz) {
							continue
						}
						want := fits(where, l, mode, hz)
						check.Equal(t, h.Call("licensed", n+1, mode, hz) != 0, want, "%s, mode %d, %d Hz", l.name, mode, hz)
						some += b2i(want)
					}
				}
				check.Equal(t, some > 0, l.bands != nil, "%s may transmit somewhere", l.name)
			}
		})
	}
}

func Test60mInCanadaIsAsInTheUSA(t *testing.T) {
	t.Parallel()
	h := usaHead(t)
	for mode := range 8 {
		for _, hz := range []int{5_330_500, 5_332_000, 5_346_500, 5_351_500, 5_358_500, 5_360_000, 5_371_500, 5_405_000, 5_410_000} {
			abroad(h, usa, 0)
			want := h.Call("licensed", extra, mode, hz)
			abroad(h, canada, 0)
			got := []int{h.Call("licensed", 1, mode, hz), h.Call("licensed", 2, mode, hz), h.Call("licensed", 3, mode, hz)}
			check.Equal(t, got, []int{0, want, want}, "mode %d, %d Hz", mode, hz)
		}
	}
}

func TestTheLicenseOfBeforeIsForTheUSA(t *testing.T) {
	t.Parallel()
	r := newOwner(t, general)
	for _, junk := range [][2]int{{0, 0}, {255, 255}, {12, 91}} {
		r.PutByte(CountryAt, junk[0], junk[1])
		r.Put(SoldInAt, 3)
		r.tune(0, 7_010_000, CW)
		r.mustLook(amber, gray)
		check.That(t, r.Call("is_set_up") != 0, "it would ask for the country")
	}
}

// All names have to be those of the chart: a license is saved by its number.
func TestTheNamesOfTheLicenses(t *testing.T) {
	t.Parallel()
	h := usaHead(t)
	const room = 0x20009000
	names := func(setting string, n int) string {
		at := h.Word(h.Address(setting) + 12)
		return h.Text(h.Call(at, 0, n, room))
	}
	for where, c := range law {
		abroad(h, where, 0)
		check.Equal(t, names("country", where), c.name)
		for n, l := range c.licenses {
			check.Equal(t, strings.TrimSpace(names("license", n+1)), l.name)
		}
	}
}
