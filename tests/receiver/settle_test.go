// Package receiver tests what one hears: just after transmitting, after the tuner's relays, at power-on, and the volume.
package receiver

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

var (
	big     = &Jolt{I: 0.05, Q: 0.5, Ms: 20}
	burst   = &Jolt{Burst: 0.02, Ms: 5}
	filters = map[string]RadioView{"cw": InCW, "narrow": InNarrow, "ssb": InSSB}
)

func largest(x []float64) (most float64) { return Farthest(x, make([]float64, len(x))) }

// ---- after transmitting ----

func TestAQuietBandIsQuietAgainAtOnce(t *testing.T) {
	t.Parallel()
	for filter, v := range filters {
		for name, jolt := range Jolts {
			for _, agc := range []int{AGCSlow, AGCAuto} {
				check.Each(t, fmt.Sprint(filter, " ", name, " ", agc), func(t *testing.T) {
					x := Receiver(t, v).AfterTransmitting(jolt, nil, nil, agc).Every10(0, 300)
					check.That(t, slices.Max(x) < 12, "%.0f", x)
					check.Near(t, Median(x), 0, 5)
				})
			}
		}
	}
}

func TestAStationIsAsLoudAsBefore(t *testing.T) {
	t.Parallel()
	for filter, v := range filters {
		for name, jolt := range Jolts {
			check.Each(t, filter+" "+name, func(t *testing.T) {
				x := Receiver(t, v).AfterTransmitting(jolt, Hear(1e-5, 700), nil, AGCAuto).Every10(10, 300)
				check.That(t, largest(x) < 2, "%.1f", x)
			})
		}
	}
}

// The same Jolts, so that it is known that they do something.
func TestStockTakesLong(t *testing.T) {
	t.Parallel()
	r, loud := Receiver(t, InCW.OfStock()), map[string][]float64{}
	for name, jolt := range Jolts {
		loud[name] = r.AfterTransmitting(jolt, nil, nil, AGCAuto).Every10(0, 300)
	}
	check.That(t, slices.Max(loud["none"]) < 8, "without a jolt %.0f", loud["none"])
	check.That(t, loud["I"][0] > 20 && slices.Min(loud["Q"]) > 9 && slices.Min(loud["slow"]) > 9 && Median(slices.Concat(loud["Q"], loud["slow"])) > 14, "%v", loud)
	deaf := r.AfterTransmitting(Jolts["I"], nil, nil, AGCSlow).Every10(100, 300)
	check.That(t, slices.Max(deaf) < -30, "%.0f", deaf)
}

// The gain does not have to come up slowly from where the other station had left it.
func TestAWeakStationAfterAStrongOne(t *testing.T) {
	t.Parallel()
	weak, strong := Hear(2e-5, 700), Hear(3e-2, 700)
	end := func(x []float64) float64 { return Mean(x[len(x)-60:]) }
	for _, agc := range []int{AGCSlow, AGCAuto} {
		check.Each(t, agc, func(t *testing.T) {
			r := Receiver(t, InCW)
			check.Near(t, end(r.AfterTransmitting(nil, weak, nil, agc).Level), 0, 1) // as before
			c := r.AfterTransmitting(nil, strong, weak, agc)
			late := end(c.Level)
			for _, x := range c.Every10(20, 300) {
				check.Near(t, x, late, 2)
			}
			stock := Receiver(t, InCW.OfStock()).AfterTransmitting(nil, strong, weak, agc).Every10(20, 300)
			check.That(t, agc != AGCSlow || slices.Max(stock) < late-25, "stock: %.0f, ours: %.0f", stock, late)
		})
	}
}

// One that was not there before transmitting: the AGC still sees it coming.
func TestAStrongStationIsNeverLouderThanUsual(t *testing.T) {
	t.Parallel()
	for _, agc := range []int{AGCSlow, AGCAuto} {
		x := Receiver(t, InCW).AfterTransmitting(nil, Hear(1e-6, 700), Hear(3e-2, 700), agc).Since(0)
		check.That(t, slices.Max(x) < Mean(x[len(x)-60:])+2.5, "%.1f", x) // while it recovers fast, the AGC settles a little higher
	}
}

// A strong station that stops 0.3 s after the end of a transmission holds the gain down, as it should with this setting.
func TestTheSlowAGCIsSlowAgainSoon(t *testing.T) {
	t.Parallel()
	r := Receiver(t, InCW)
	r.AfterTransmitting(nil, Hear(3e-2, 700), nil, AGCSlow)
	loud := LevelOf(r.Last(60))
	r.Stations = Hear(1e-3, 700)
	r.Passes(30)
	check.That(t, LevelOf(r.Last(60)) < loud-25, "%.0f dB, and %.0f before", LevelOf(r.Last(60)), loud)
}

// Not DC, but noise in the audio itself while the radio switches over. The slow AGC must not stay down after it.
func TestABurstIsGoneQuickly(t *testing.T) {
	t.Parallel()
	x := Receiver(t, InCW).AfterTransmitting(burst, nil, nil, AGCSlow).Every10(0, 300)
	check.That(t, x[0] < 25 && largest(x[4:]) < 9, "%.0f", x)
}

func TestTheMeterDoesNotJump(t *testing.T) {
	t.Parallel()
	all := map[string]*Jolt{"big": big}
	for name, jolt := range Jolts {
		all[name] = jolt
	}
	for name, jolt := range all {
		for _, ave := range []int{1, 10} {
			check.Each(t, fmt.Sprint(name, " ", ave), func(t *testing.T) {
				v := InSSB
				v.Ave = ave
				meter := Receiver(t, v).AfterTransmitting(jolt, Hear(1e-5, 1000), nil, AGCAuto).Meter
				if ave == 1 {
					check.That(t, largest(meter) <= 1, "%v", meter)
					return
				}
				last := meter[len(meter)-1] // still on its way up from noise to the station
				check.That(t, slices.Min(meter) >= -3 && 0 < last && last < 8 && slices.Max(meter) <= last+1, "%v", meter)
			})
		}
	}
}

func TestNorOnAQuietBand(t *testing.T) {
	t.Parallel()
	for _, jolt := range []*Jolt{big, burst} {
		meter := Receiver(t, InSSB).AfterTransmitting(jolt, nil, nil, AGCAuto).Meter
		check.That(t, slices.Max(meter) < 12, "%v", meter)
	}
}

func TestStocksMeterJumps(t *testing.T) {
	t.Parallel()
	meter := Receiver(t, InSSB.OfStock()).AfterTransmitting(Jolts["Q"], Hear(1e-4, 1000), nil, AGCAuto).Meter
	check.That(t, slices.Max(meter) > 20, "%v", meter)
}

// ---- the I/Q correction ----

// loudest of the last 0.2 s, in pieces of 10 ms.
func loudest(r *Radio) (most float64) {
	most = math.Inf(-1)
	for part := range slices.Chunk(r.Last(300), 15) {
		most = max(most, LevelOf(part))
	}
	return most
}

// A strong station at the image frequency, on a receiver whose I and Q are not equal, before and just after transmitting.
func TestTheOtherSideOfTheBandStaysAway(t *testing.T) {
	t.Parallel()
	for _, u := range [][2]float64{{0, 1}, {0.04, 1.03}, {-0.06, 0.94}} {
		check.Each(t, u, func(t *testing.T) {
			v := InCW
			v.Skew, v.Gain = u[0], u[1]
			r := Receiver(t, v)
			r.AfterTransmitting(nil, Hear(1e-3, 700), nil, AGCOff)
			wanted := LevelOf(r.Last(60))
			r.AfterTransmitting(Jolts["Q"], Hear(1e-3, -700), nil, AGCOff)
			check.That(t, loudest(r) < wanted-45, "%.0f dB, wanted %.0f", loudest(r), wanted)
		})
	}
}

// A jolt while receiving, with nothing muted, as when the band changes. Stock is far too loud long after it.
func TestARelayDoesNotUpsetIt(t *testing.T) {
	t.Parallel()
	for name, jolt := range map[string]*Jolt{"Q": Jolts["Q"], "big": big} {
		check.Each(t, name, func(t *testing.T) {
			after := func(v RadioView) float64 {
				r := Receiver(t, v)
				r.Passes(20)
				before := LevelOf(r.Last(150))
				r.Jolt, r.Since = jolt, r.At
				r.Passes(30)
				return LevelOf(r.Last(150)) - before
			}
			stock, ours := after(InCW.OfStock()), after(InCW)
			check.That(t, stock > 13 && math.Abs(ours) < 5, "stock %.0f dB, ours %.0f", stock, ours)
		})
	}
}

// The image of a strong station, from 80 ms after a relay (0) or after a transmission of 400 ms on.
func TestItIsStillExactAfterAJolt(t *testing.T) {
	t.Parallel()
	for relay, below := range map[bool]float64{true: 25, false: 50} {
		v := InCW
		v.Skew, v.Gain = 0.04, 1.03
		r := Receiver(t, v)
		r.AfterTransmitting(nil, Hear(1e-3, 700), nil, AGCOff)
		wanted := LevelOf(r.Last(60))
		if relay {
			r.AfterTransmitting(nil, Hear(1e-3, -700), nil, AGCOff)
			r.Jolt, r.Since = Jolts["Q"], r.At
			r.Passes(8)
			r.Clear()
			r.Passes(20)
		} else {
			r.AfterTransmitting(Jolts["Q"], Hear(1e-3, -700), nil, AGCOff)
		}
		check.That(t, loudest(r) < wanted-below, "%.0f dB, wanted %.0f", loudest(r), wanted)
	}
}

func TestOtherwiseTheAudioIsStocks(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		mode, low, high int
		hz              float64
	}{{CW, 9, 19, 500}, {CW, 9, 19, 900}, {USB, 2, 54, 200}, {USB, 2, 54, 1000}, {USB, 2, 54, 2500}, {AM, 2, 80, 937}, {FM, 2, 80, -100}} {
		check.Each(t, c, func(t *testing.T) {
			var levels []float64
			ours := Patches("")
			if c.mode == FM { // it has another volume
				ours = Without("fm-main")
			}
			for _, patches := range []Patches{Stock, ours} {
				r := NewRadio(t, RadioView{Patches: patches, Mode: c.mode, Low: c.low, High: c.high})
				r.Stations = Hear(1e-3, c.hz)
				if c.mode == AM {
					r.Stations = slices.Concat(r.Stations, Hear(4e-3, -100), Hear(1e-3, -1137))
				}
				r.Ready()
				if c.mode < AM && c.mode != FM {
					r.Passes(20)
				} else {
					r.Passes(80)
				}
				levels = append(levels, LevelOf(r.Last(150)))
			}
			within := 0.5
			if c.mode == FM { // noise
				within = 1.5
			}
			check.Near(t, levels[1], levels[0], within)
		})
	}
}

// ---- power-on ----

// pieces are the levels of every 50 ms.
func pieces(rows []Row) (out []float64) {
	for n := 0; n < len(rows)-75; n += 75 {
		out = append(out, LevelOf(rows[n:n+75]))
	}
	return out
}

var hum = &Jolt{I: 0.05, Q: 0.5, Ms: 50}

func TestTheSoundFadesIn(t *testing.T) {
	t.Parallel()
	for _, late := range []int{0, 600} {
		for _, station := range []float64{0, 1e-3} {
			check.Each(t, fmt.Sprint(late, " ", station), func(t *testing.T) {
				r, whole := NewRadio(t, InCW), station > 0 && late > 0
				r.Stations, r.Jolt = Hear(station, 700), hum
				r.PowerOn(late)
				if whole {
					r.Passes(380)
				} else {
					r.Passes(130)
				}
				tuned := slices.IndexFunc(r.Log, func(row Row) bool {
					return row.Muted != 0 && slices.ContainsFunc(row.Speaker, func(x float64) bool { return x != 0 }) || 1 <= row.Muted && row.Muted < 740
				})
				x, end := pieces(r.Log[tuned:]), LevelOf(r.Last(300))
				check.That(t, slices.Max(x[:9]) < -150, "half a second of silence, counted from the settings: %.0f", x)
				if !whole {
					most := -95.0
					if station > 0 {
						most = -75
					}
					check.That(t, slices.Max(x) < most, "%.0f", x) // where stock is at -45 or, with late settings, -35
					return
				}
				check.That(t, x[10] < end-40 && slices.Max(x) < end+1, "%.0f", x)
				opened := tuned + slices.IndexFunc(r.Log[tuned:], func(row Row) bool { return row.Muted == 0 })
				for n := opened; n < opened+300; n++ {
					check.That(t, LevelOf(r.Log[n:n+1]) < end-35, "block %d is loud", n)
				}
				for n := 12; n < len(x); n++ {
					step := x[n] - x[n-1]
					check.That(t, step < 1.5 && (n < 15 || n >= 65 || step > 0), "%.1f", x)
				}
				for _, v := range x[72:] {
					check.Near(t, v, end, 0.5)
				}
			})
		}
	}
}

func TestStockIsLoudAtPowerOnWhenTheSettingsComeLate(t *testing.T) {
	t.Parallel()
	r := NewRadio(t, InCW.OfStock())
	r.Jolt = &Jolt{I: 0.05, Q: 0.5, Ms: 100}
	r.PowerOn(600)
	r.Passes(230)
	check.That(t, slices.Max(pieces(r.Log)) > LevelOf(r.Last(150))+25, "%.0f", pieces(r.Log))
}

func TestTheMeterStartsLow(t *testing.T) {
	t.Parallel()
	for _, late := range []int{0, 600} {
		r := NewRadio(t, InCW)
		r.Stations, r.Jolt = Hear(1e-4, 700), hum
		r.PowerOn(late)
		r.Passes(70)
		meter := Map(r.Log, func(row Row) int { return row.Meter })
		last := meter[len(meter)-1]
		check.That(t, last > -110 && slices.Max(meter[r.Begun+600:]) <= last+1, "%v", meter) // 0 dB is a very strong signal
	}
}

func TestNoSoundWithoutSettings(t *testing.T) {
	t.Parallel()
	r := NewRadio(t, InCW)
	r.PowerOn(1500)
	check.That(t, LevelOf(r.Log) < -170 && r.Word(Muted) > 700, "%.0f dB, %d blocks to go", LevelOf(r.Log), r.Word(Muted))
}

func TestTransmittingDuringTheFadeDoesNotEndIt(t *testing.T) {
	t.Parallel()
	r := NewRadio(t, InCW)
	r.Stations = Hear(1e-3, 700)
	r.PowerOn(0)
	r.Passes(100)
	before := LevelOf(r.Last(30))
	r.Key(0xFF, true)
	r.Passes(3)
	r.Key(0, false)
	r.Passes(12)
	check.That(t, before < -65, "%.0f dB", before)
	check.Between(t, LevelOf(r.Last(30)), before-1, before+8)
}

// ---- the tuner's relays ----

var small, large = &Jolt{I: 1e-5, Q: 1e-4, Ms: 30}, &Jolt{I: 1e-4, Q: 1e-3, Ms: 30}

func onZoom(mode, code int) RadioView { return RadioView{Mode: mode, Extra: code} }

// lines is what switching the tuner adds to the strongest pixel at most, and where. Stock makes a picture of 21 ms in every 30, so it is luck whether
// a jolt gets into one.
func lines(r *Relays, jolt *Jolt) (above, where int) {
	r.Passes(60)
	quiet, _ := r.Brightest(40)
	r.Jolted = jolt
	for n, late := range []int{2, 6, 9, 12} {
		r.Late = late
		r.Switch(n&1 == 0)
		if level, at := r.Brightest(60); n == 0 || level-quiet > above {
			above, where = level-quiet, at
		}
		r.HaveMoved(60)
	}
	return above, where
}

// The strongest pixel is one of the noise, as it is if the relays do not jolt the receiver at all.
func TestTheTunerLeavesNoLine(t *testing.T) {
	t.Parallel()
	for _, v := range []RadioView{onZoom(CW, 0), onZoom(USB, 0), onZoom(CW, 48), onZoom(USB, 55)} {
		check.Each(t, fmt.Sprint(v.Mode, " ", v.Extra), func(t *testing.T) {
			still, _ := lines(NewRelays(t, v), &Jolt{Ms: 30})
			check.That(t, still < 8, "%d without a jolt", still)
			for _, jolt := range []*Jolt{small, large} {
				above, at := lines(NewRelays(t, v), jolt)
				check.That(t, above <= still+1, "%d at %d with %v, %d without", above, at, *jolt, still)
			}
		})
	}
}

// It is where the receiver is tuned: on the dial, or one pitch from it in CW.
func TestWithoutTheMuteThereIsALine(t *testing.T) {
	t.Parallel()
	for v, where := range map[RadioView]int{onZoom(CW, 0): 80, onZoom(USB, 0): 80, onZoom(CW, 48): 66, onZoom(USB, 55): 80} {
		check.Each(t, fmt.Sprint(v.Mode, " ", v.Extra), func(t *testing.T) {
			r := NewRelays(t, v)
			at := r.Address("relays") &^ 1
			r.Write(at, []byte{0x00, 0x0C, 0x00, 0xF0, 0xFF, 0x01, 0x70, 0x47}) // lsrs r0,r0,#16; and r1,r0,#255; bx lr: what stock does there
			r.Forget(at, at+8)
			above, line := lines(r, small)
			check.That(t, above > 10, "only %d", above)
			check.Between(t, line, where-1, where+1)
		})
	}
}

func TestStockHasTheLine(t *testing.T) {
	t.Parallel()
	above, line := lines(NewRelays(t, RadioView{Patches: Stock}), small)
	check.That(t, above > 10, "only %d", above)
	check.Between(t, line, 79, 81)
}

func TestNorDoesTheNextTuning(t *testing.T) {
	t.Parallel()
	r := NewRelays(t, RadioView{})
	r.Passes(20)
	r.Switch(true)
	r.Passes(60)
	quiet, _ := r.Brightest(40)
	r.Jolted = large
	for _, hz := range []int{14_125_000, 14_025_000, 14_125_000, 14_025_000} {
		r.Dial(hz)
		level, at := r.Brightest(60)
		check.That(t, level < quiet+6, "%d at %d, and %d before", level, at, quiet)
		r.HaveMoved(60)
	}
}

func TestTheRelaysAreToldTheSame(t *testing.T) {
	t.Parallel()
	told := map[Patches][]int{}
	for _, patches := range []Patches{Stock, ""} {
		r := NewRelays(t, RadioView{Patches: patches})
		r.Words = nil
		for _, act := range []func(){func() { r.Switch(true) }, func() { r.Dial(14_125_000) }, func() { r.Dial(14_225_000) }, func() { r.Dial(7_025_000) },
			func() { r.Switch(false) }, func() { r.Dial(14_025_000) }, func() { r.Key(0xFF, true) }, func() { r.Key(0, false) }} {
			act()
			r.Passes(8)
			r.Words = append(r.Words, Off)
		}
		told[patches] = r.Words
	}
	check.Equal(t, told[""], told[Stock])
	for _, word := range []int{0x840000, 0x840035, 0x841235, 0xC41235, 0xC41031} {
		check.That(t, slices.Contains(told[Stock], word), "%#x was not sent: %#x", word, told[Stock])
	}
}

func TestOnlyMutedIfARelayOfTheTunerMoves(t *testing.T) {
	t.Parallel()
	r := NewRelays(t, RadioView{})
	r.Passes(20)
	for _, c := range []struct {
		act   func()
		muted bool
		why   string
	}{{func() { r.Switch(true) }, true, "stock's 53 ms"},
		{func() { r.Dial(14_099_990) }, false, "the same 100 kHz"},
		{func() { r.Dial(14_100_010) }, true, "another one"},
		{func() { r.Dial(14_200_010) }, false, "the same tuning saved there"},
		{func() { r.Switch(false) }, true, "off"},
		{func() { r.Dial(7_025_000) }, false, "another band, which only moves the band filter"},
		{func() { r.Switch(true) }, false, "nothing saved for it: no relay moves"},
		{func() {}, false, "nothing"}} {
		c.act()
		r.Clear()
		r.Passes(12)
		n := Count(r.Log, func(row Row) bool { return row.Muted > 0 })
		check.That(t, c.muted && (n == 79 || n == 80) || !c.muted && n == 0, "%s: %d blocks", c.why, n)
	}
}

// And not too loud: a jolt used to upset the AGC and the balance of I and Q.
func TestTheSoundIsBackAfterTheTuner(t *testing.T) {
	t.Parallel()
	r := NewRelays(t, RadioView{})
	r.Stations = Hear(1e-4, 700)
	r.Passes(40)
	before := LevelOf(r.Last(150))
	r.Jolted = large
	r.Switch(true)
	r.Passes(9)
	r.Clear()
	r.Passes(20)
	check.Near(t, LevelOf(r.Log[:75]), before, 3)
	check.Near(t, LevelOf(r.Last(75)), before, 1)
}

func TestTheMeterDoesNotJumpWithTheTuner(t *testing.T) {
	t.Parallel()
	r := NewRelays(t, RadioView{})
	highest := func() (most int) { return slices.Max(Map(r.Log, func(row Row) int { return row.Meter })) }
	r.Passes(60)
	r.Clear()
	r.Passes(40)
	before := highest()
	r.Jolted = large
	for n, late := range []int{2, 9} {
		r.Late = late
		r.Clear()
		r.Switch(n == 0)
		r.Passes(50)
		check.That(t, highest() <= before+2, "%d dB, and %d before", highest(), before)
	}
}

// Until a station shows that was not there before. After the tuner it waits longer, but only that once.
func TestHowLongThePictureWaits(t *testing.T) {
	t.Parallel()
	wait := func(r *Relays, act func()) float64 {
		side := 3000.0
		if len(r.Stations) > 0 {
			side = r.Stations[0].Hz
		}
		r.Stations = Hear(1e-4, -side)
		act()
		start := r.At - 480
		for _, row := range r.Log {
			if row.Transmitting {
				start = max(start, int(math.Round(row.Ms*48)))
			}
		}
		for range 1000 {
			r.Passes(1)
			p := r.Picture()
			there := p[:75]
			if side < 0 {
				there = p[85:]
			}
			if slices.Max(there) > 10 {
				return float64(r.At-start) / 48
			}
		}
		t.Fatal("the station never shows")
		return 0
	}
	soon := func(r *Relays) {
		t.Helper()
		ms := wait(r, func() {
			r.Clear()
			r.Key(0xFF, true)
			r.Passes(3)
			r.Key(0, false)
		})
		check.That(t, ms < 150, "%.0f ms", ms)
	}
	for _, tuner := range []bool{false, true} {
		r := NewRelays(t, RadioView{})
		r.Passes(60)
		if tuner {
			check.Between(t, wait(r, func() { r.Switch(true) }), 250, 350)
			r.Passes(60)
		}
		soon(r)
		soon(r)
		if tuner {
			r.Passes(60)
			r.Switch(false)
			r.Passes(1)
			wait(r, func() { // the key goes down in the mute
				r.Clear()
				r.Key(0xFF, true)
				r.Passes(3)
				r.Key(0, false)
			})
			r.Passes(60)
			soon(r)
		}
	}
}

func TestTheTunerDoesNotMuteATransmissionOrShortenTheMuteAtPowerOn(t *testing.T) {
	t.Parallel()
	r := NewRelays(t, RadioView{})
	word := r.Words[len(r.Words)-1]
	for _, c := range [][3]int{{1, 0, 0}, {0, 0, 80}, {0, 30, 80}, {0, 700, 700}, {0, 80, 80}} {
		word ^= 0x400000
		r.PutByte(Sending, c[0])
		r.Put(Muted, c[1])
		r.Call(RelayCall, word)
		check.Equal(t, r.Word(Muted), c[2], c)
		check.Equal(t, r.Words[len(r.Words)-1], word)
	}
}

func TestTheKeyIsAsQuickRightAfterTheTuner(t *testing.T) {
	t.Parallel()
	delay := func(patches Patches) int {
		r := NewRelays(t, RadioView{Patches: patches})
		r.Passes(20)
		r.Switch(true)
		r.Passes(1)
		start := r.At
		r.Key(0xFF, true)
		return r.At - start
	}
	check.Equal(t, delay(""), delay(Stock))
}

// The audio interrupt has 0.67 ms, and stock needs more than half of it. Ours took 6,500 instructions up to V1.149, with all of our filters switched
// off, and 4,600 since then.
func TestWhatOurCodeCostsInEveryBlock(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{USB, CW} {
		r := Receiver(t, RadioView{Mode: mode})
		first, count, inside := emu.Build(t, "main").End(), 0, false
		r.On(ISR, func() { inside = true })
		r.OnAll(first, first+0x10000, func(int) { count += map[bool]int{true: 1}[inside] })
		for range 24 {
			inside = false
			r.Block()
		}
		check.Between(t, count/24, 2000, 5000)
	}
}
