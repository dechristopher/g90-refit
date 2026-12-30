package transmitter

import (
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// The power of the first dits in CW: main loop, timer and audio interrupt of the main unit, with an amplifier and its power sensor.

const (
	dit   = 90         // blocks of 0.67 ms in one at 20 WPM
	found = 0x2002DC80 // the memory of carrier.h
)

var bands = []int{1_840_000, 3_530_000, 5_352_000, 7_030_000, 10_110_000, 14_030_000, 18_080_000, 21_030_000, 24_900_000, 28_030_000}

// amp is W for full scale while the amplifier is weak, and the W where it ends.
type amp struct{ small, end float64 }

var amps = []amp{{4000, 30}, {300, 30}, {12000, 60}, {700, 24}}

func inCW(t *testing.T, patches Patches, a amp) *Sender {
	t.Helper()
	s := NewSender(t, RadioView{Patches: patches, Mode: CW})
	s.SmallSignal, s.EndsAt = a.small, a.end
	return s
}

// dits are some at 20 WPM.
func dits(s *Sender, count int) []float64 {
	s.T.Helper()
	watts, _ := s.Keyed(count, 6, 6)
	return watts
}

// forgets is what makes stock begin at the bottom again.
func forgets(s *Sender, how string) {
	s.T.Helper()
	at, other := AtPower, byte(5)
	if how == "mode" {
		at, other = AtMode, USB
	}
	usual := s.Config[at]
	s.Config[at] = other
	s.Passes(5)
	s.Config[at] = usual
	s.Passes(5)
	check.Equal(s.T, s.Float(PowerGain), -40)
}

// quick is the start of an element if the gain is known: 8 ms, 18 ms.
func quick(t *testing.T, watts []float64) {
	t.Helper()
	check.That(t, Most(watts) < 22, "%g W", Most(watts))
	check.That(t, Least(watts[12:18]) > 13.5 && Least(watts[27:82]) > 17.5, "%.1f W after 8 ms, %.1f after 18", Least(watts[12:18]), Least(watts[27:82]))
}

func TestTheFirstDitAfterPowerOn(t *testing.T) {
	for _, a := range amps {
		check.Each(t, a, func(t *testing.T) {
			p := dits(inCW(t, refit, a), 3)
			check.That(t, Least(p[54:82]) > 17, "%g W 36 ms after its start", Least(p[54:82]))
			check.That(t, Most(p) < 22, "%g W", Most(p))
			check.That(t, Least(p[2*dit+15:3*dit-10]) > 19, "%g W in the second", Least(p[2*dit+15:3*dit-10]))
		})
	}
}

func TestStockNeedsEight(t *testing.T) {
	for _, a := range amps {
		check.Each(t, a, func(t *testing.T) {
			p := dits(inCW(t, Stock, a), 3)
			check.That(t, Most(p[:80]) < 6 && Most(p[2*dit:260]) < 13, "%g W, %g W", Most(p[:80]), Most(p[2*dit:260]))
		})
	}
}

func TestAfterThatItIsKnown(t *testing.T) {
	for _, a := range amps {
		for _, how := range []string{"mode", "power"} {
			check.Each(t, []any{a, how}, func(t *testing.T) {
				s := inCW(t, refit, a)
				dits(s, 8)
				forgets(s, how)
				quick(t, dits(s, 2))
			})
		}
	}
}

func TestLessPowerNeverStartsWithTooMuch(t *testing.T) {
	for _, a := range []amp{{4000, 30}, {1500, 16}, {300, 12}} {
		for _, watts := range []float64{1, 5, 10} {
			check.Each(t, []any{a, watts}, func(t *testing.T) {
				s := inCW(t, refit, a)
				dits(s, 8)
				s.Config[AtPower] = byte(watts)
				s.Passes(5)
				p := dits(s, 2)
				check.That(t, Most(p) < 1.12*(watts+0.5) && Least(p[30:82]) > 0.85*watts, "from %g to %g W", Least(p[30:82]), Most(p))
			})
		}
	}
}

func TestEveryBandHasItsOwn(t *testing.T) {
	t.Parallel()
	s := inCW(t, refit, amps[0])
	small := []float64{9000, 7000, 6000, 5000, 4000, 3000, 2200, 1600, 1100, 700}
	to := func(band, offset int) { s.SmallSignal = small[band]; s.Tune(bands[band] + offset) }
	for band := range bands {
		to(band, 0)
		dits(s, 3)
	}
	for _, band := range []int{0, 9, 5, 3, 8, 1} {
		to(band, 5000)
		quick(t, dits(s, 1))
	}
}

// Stock goes on with the gain of the last band.
func TestANewBandIsNeverWorseThanStock(t *testing.T) {
	for _, small := range []float64{700, 15000} {
		check.Each(t, small, func(t *testing.T) {
			first := func(patches Patches) []float64 {
				s := inCW(t, patches, amp{3000, 30})
				dits(s, 14)
				s.SmallSignal = small
				s.Tune(bands[8])
				return dits(s, 2)
			}
			ours, stock := first(refit), first(Stock)
			check.That(t, Most(ours) < max(1.05*Most(stock), 21.5), "%g W, and stock %g", Most(ours), Most(stock))
			least := Least(ours[36:80])
			check.That(t, least > 17 && least > Least(stock[36:80])-1, "%g W, and stock %g", least, Least(stock[36:80]))
		})
	}
}

func TestWithSplitItIsTheBandOfTheOtherVFO(t *testing.T) {
	t.Parallel()
	s := inCW(t, refit, amp{9000, 30})
	s.Tune(bands[3])
	dits(s, 4)
	s.SmallSignal = 900
	s.Tune(bands[5])
	dits(s, 4)
	s.Config.SetWord(0x14, bands[3])
	s.Config.SetWord(0x18, s.Config.Word(8))
	s.Config.Bits(AtFlags, 0, 2)
	s.SmallSignal = 9000 // receives on 20 m and sends on 40 m
	s.Passes(5)
	quick(t, dits(s, 1))
}

func TestASlowSensorDoesNotMakeItTooMuch(t *testing.T) {
	try := func(name string, set func(s *Sender), most float64) {
		check.Each(t, name, func(t *testing.T) {
			s := inCW(t, refit, amps[0])
			set(s)
			p := dits(s, 4)
			check.That(t, Most(p) < 24 && Least(p[60:82]) > 14, "from %g to %g W", Least(p[60:82]), Most(p))
			forgets(s, "mode")
			p = dits(s, 2)
			check.That(t, Most(p) < most, "%g W", Most(p))
		})
	}
	for name, late := range map[string]int{"late 1": 1, "late 2": 2, "late 4": 4, "late 6": 6} {
		try(name, func(s *Sender) { s.Late = late }, 24)
	}
	for name, slow := range map[string]float64{"slow 60": 0.6, "slow 75": 0.75, "slow 85": 0.85} { // nor does one that rises slowly
		try(name, func(s *Sender) { s.Slow = slow }, 23)
	}
}

// The gain is known from a good antenna, and then that is gone; or the supply gets low.
func TestABadMatchAndALowSupplyGetNoMoreThanFromStock(t *testing.T) {
	for name, fault := range map[string]func(s *Sender){
		"SWR 3":      func(s *Sender) { s.Reflected = 0.5 },
		"SWR 8":      func(s *Sender) { s.Reflected = 0.77 },
		"low supply": func(s *Sender) { s.Supply = 3000 },
	} {
		for _, again := range []bool{false, true} {
			check.Each(t, []any{name, again}, func(t *testing.T) {
				bad := func(patches Patches) []float64 {
					s := inCW(t, patches, amps[0])
					dits(s, 14)
					fault(s)
					if again && patches == refit { // stock starts from nothing then
						forgets(s, "mode")
					}
					return dits(s, 4)
				}
				ours, stock := bad(refit), bad(Stock)
				soon := 40
				if again && name == "low supply" {
					soon = 22
				}
				check.That(t, Most(ours) < 1.05*Most(stock), "%g W, and stock %g", Most(ours), Most(stock))
				check.That(t, Most(ours[soon:]) < 1.12*Most(stock[60:]), "%g W later, and stock %g", Most(ours[soon:]), Most(stock[60:]))
			})
		}
	}
}

func TestAfterSomeDitsItIsStocksControlAgain(t *testing.T) {
	t.Parallel()
	end := func(patches Patches) (watts, gain []float64) {
		s := inCW(t, patches, amps[0])
		dits(s, 20)
		return s.Keyed(4, 6, 6)
	}
	ours, gain := end(refit)
	stock, gain0 := end(Stock)
	check.Near(t, Median(gain), Median(gain0), 0.2, "the gain")
	check.That(t, Spread(gain[20:]) < 0.5, "it moves by %g dB", Spread(gain[20:]))
	check.Near(t, Most(ours), Most(stock), 0.4, "W")
}

// 20 W are set, and it has 12. Stock goes on up to 0 dB while the key is down. That is not where the next start is.
func TestAnAmplifierAtItsEndIsNotDrivenFurtherThanByStock(t *testing.T) {
	t.Parallel()
	s, starts := inCW(t, refit, amp{1500, 12}), []float64{}
	for range 4 {
		_, gain := s.Keyed(8, 6, 6)
		starts = append(starts, gain[40])
		check.That(t, gain[len(gain)-1] > -2, "%g dB at the end", gain[len(gain)-1])
		forgets(s, "mode")
	}
	check.That(t, Most(starts) < -10 && Spread(starts[1:]) < 0.1, "it starts with %v dB, and -15 would do", starts)
}

func TestANewPowerWhileTheKeyIsDown(t *testing.T) {
	t.Parallel()
	s := inCW(t, refit, amps[0])
	dits(s, 8)
	press := func(watts int) []float64 {
		s.Config[AtPower] = byte(watts)
		s.Clear()
		s.Passes(10)
		return Map(s.Log, func(row Row) float64 { return s.Watts(Most(Abs(row.Sent))) })
	}
	s.Close(0xFF)
	s.Passes(5)
	p := press(10)
	check.Near(t, p[len(p)-1], 10.5, 0.84)
	check.That(t, Least(p[40:]) > 9 && Most(p[60:]) < 11.5, "from %g to %g W", Least(p[40:]), Most(p[60:]))
	p = press(20)
	check.Near(t, p[len(p)-1], 20.5, 1.64)
	check.That(t, Least(p[40:]) > 17, "%g W", Least(p[40:]))
}

func TestWhatWasInTheMemoryOfTheCarrierDoesNotMatter(t *testing.T) {
	t.Parallel()
	want, s := dits(inCW(t, refit, amps[0]), 2), inCW(t, refit, amps[0])
	for _, rest := range []byte{0xFF, 0x42} { // not a number, and 48.6
		s.Write(found, slices.Repeat([]byte{rest}, 0x200))
		check.Equal(t, dits(s, 2), want)
		forgets(s, "mode")
	}
}

// TUNE sends its carrier in AM.
func TestTuneUpAndTheOtherModesDoNotUseIt(t *testing.T) {
	t.Parallel()
	s := NewSender(t, RadioView{Mode: AM})
	junk := slices.Repeat([]byte{0xAA}, 0x200)
	s.Write(found, junk)
	s.Talk(make([]float64, 9600), nil)
	check.Equal(t, s.Read(found, 0x100), junk[:0x100]) // behind it is what belongs to the power below 1 W, for all modes
}

func TestTheFirstDitIsAsNarrowAsTheOthers(t *testing.T) {
	t.Parallel()
	s := inCW(t, refit, amps[0])
	dits(s, 8)
	forgets(s, "mode")
	dits(s, 8)
	loud := Map(s.Log, func(row Row) bool { return Most(Abs(row.Sent)) > 1e-6 })
	var beside []float64
	last := -100
	for n, on := range loud {
		if on && n > last+5 {
			one := make([]complex128, 1<<15)
			copy(one, SentIn(s.Log[n-2:min(n+115, len(s.Log))]))
			beside = append(beside, SpectrumOf(one, nil).Share(func(hz float64) bool { return math.Abs(hz) > 1000 && math.Abs(hz) < 5000 }))
		}
		if on {
			last = n
		}
	}
	check.Equal(t, len(beside), 8)
	check.That(t, Most(beside[1:]) < -90 && beside[0] < -70, "%.0f dB, and stock has -58", beside)
}
