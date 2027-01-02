package audio

import (
	"bytes"
	"fmt"
	"math"
	"math/cmplx"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Noise reduction and automatic notch: what one hears of a noisy band with stations and whistles, through the whole main unit.

const (
	noiseState = 0x20014800
	noiseSize  = 0x3800
)

var withoutBoth = Without("noise-main", "voice-main", "comm-main")

func TestNoiseGetsQuieter(t *testing.T) {
	t.Parallel()
	views := map[string]RadioView{"USB": inWide, "LSB": in(inWide, LSB), "CW": inNarrow, "CWR": in(inWide, CWR), "AM": {Mode: AM, Low: 2, High: 80}}
	for name, view := range views {
		for n, want := range [][2]float64{{5.5, 8.5}, {8.5, 12.5}, {13, 19}} {
			check.Each(t, fmt.Sprint(name, " ", n+1), func(t *testing.T) {
				r := Receiver(t, view)
				var carrier []Station
				if name == "AM" {
					carrier = Hear(2e-4, -100)
					listen(r, 0.8, nil, carrier...)
				}
				before := db(listen(r, 0.3, nil, carrier...))
				put(r, reduction(n+1))
				quieter := before - db(last(listen(r, 1.3, nil, carrier...), 0.5))
				check.Between(t, quieter, want[0], want[1], "dB")
			})
		}
	}
}

func TestAVoiceStaysAsLoud(t *testing.T) {
	t.Parallel()
	x := speech(1.5, 1, 125, QuietBand*1.5)
	level := func(t *testing.T, bits int) float64 {
		r := Receiver(t, inWide)
		put(r, bits)
		listen(r, 0.7, nil)
		return db(listen(r, 1.5, x))
	}
	for n, most := range []float64{1, 1.5, 2.5} {
		check.Each(t, n+1, func(t *testing.T) {
			check.Between(t, level(t, 0)-level(t, reduction(n+1)), -0.5, most, "dB less")
		})
	}
}

// In a filter of 500 Hz. The signal is told from the noise by taking the same noise with the opposite signal.
func TestMorseStaysAsLoudAndAsLong(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		wpm, snr float64
		n        int
		most     float64
	}{{20, 10, 2, 1.5}, {20, 5, 1, 2}, {20, 5, 2, 3}, {35, 10, 2, 2}, {35, 10, 3, 2.5}, {45, 15, 3, 1.5}} {
		check.Each(t, fmt.Sprintf("%v WPM %v dB %d", c.wpm, c.snr, c.n), func(t *testing.T) {
			x := at(700, calling(c.wpm, 1.2), in500(c.snr))
			view := inNarrow
			view.NoAGC = true
			outline := func(bits int) []float64 {
				var both [2][]float64
				for n, sign := range []float64{1, -1} {
					r := Receiver(t, view)
					put(r, bits)
					listen(r, 0.5, nil)
					both[n] = listen(r, 1.2, Louder(x, sign))
				}
				re, im := make([]float64, len(x)), make([]float64, len(x))
				for n := range x {
					re[n], im[n] = math.Sincos(2 * math.Pi * 700 * float64(n) / Rate)
					half := (both[0][n] - both[1][n]) / 2
					re[n], im[n] = re[n]*half, im[n]*half
				}
				re, im = Smooth(re, Even(137)), Smooth(im, Even(137)) // two waves
				for n := range re {
					re[n] = math.Hypot(re[n], im[n])
				}
				return re
			}
			stock, ours := outline(0), outline(reduction(c.n))
			late, best := 0, 0.0
			for d := 0; d < 2000; d += 20 {
				sum := 0.0
				for n, v := range stock[:len(stock)-2000] {
					sum += v * ours[n+d]
				}
				if sum > best {
					late, best = d, sum
				}
			}
			check.Near(t, float64(late)/48, 28, 2.5, "ms later") // without AGC stock does not delay it; with AGC by 10 ms
			stock, ours = stock[4800:len(stock)-4800], ours[4800+late:len(ours)-4800+late]
			top := Most(stock)
			loud := Median(Where2(stock, func(v float64) bool { return v > top/2 }))
			on := Where(stock, func(v float64) bool { return v > 0.95*loud })
			off := Where(stock, func(v float64) bool { return v < 0.05*top })
			of := func(x []float64, at []int) []float64 { return Map(at, func(n int) float64 { return x[n] }) }
			lost := db(of(stock, on)) - db(of(ours, on))
			check.Between(t, lost, -0.3, c.most, "dB lost")
			check.That(t, db(of(ours, off)) < db(of(ours, on))-20, "%.1f dB in the gaps", db(of(ours, off))-db(of(ours, on)))
			down := func(x []float64) float64 { // how much of the time the key seems to be down
				half := Median(of(x, on)) / 2
				return float64(Count(x, func(v float64) bool { return v > half })) / float64(len(x))
			}
			check.Near(t, down(ours), down(stock), 0.05, "time with the key down")
		})
	}
}

// Where2 are those of them that are like this.
func Where2(x []float64, f func(float64) bool) []float64 {
	return Map(Where(x, f), func(n int) float64 { return x[n] })
}

// If the reduction were ahead of the AGC, that would make up for it.
func TestTheNoiseDoesNotSwellWhenAStrongStationStops(t *testing.T) {
	t.Parallel()
	var out [2][]float64
	for n, bits := range []int{0, reduction(2)} {
		r := Receiver(t, inWide)
		put(r, bits)
		listen(r, 0.8, nil)
		listen(r, 0.3, nil, Station{Level: 1e-3, Hz: 1000})
		out[n] = levels(after(listen(r, 0.61, nil), 0.2), 2400, 2400)
	}
	check.Equal(t, len(out[0]), 8)
	for n := range out[0] {
		check.That(t, out[0][n]-out[1][n] > 8, "%d: only %.1f dB quieter", n, out[0][n]-out[1][n])
	}
}

// As loud as the noise in a filter of 500 Hz.
func TestMorseInTheNoiseIsNotTakenForNoiseInTime(t *testing.T) {
	t.Parallel()
	x, view := at(700, calling(18, 2.4), in500(0)), inNarrow
	view.NoAGC = true
	level := func(bits int) float64 {
		r := Receiver(t, view)
		put(r, bits)
		listen(r, 0.6, nil)
		return tone(after(listen(r, 2.4, x), 1), 700)
	}
	lost := level(0) - level(reduction(2))
	check.That(t, lost < 6, "%.1f dB quieter", lost)
}

// A station that gets 20 dB louder at once: ours is stock's, 18 ms later, every 5 ms. Too early, and there would be a hole.
func TestTheGainOfTheAGCFitsTheSound(t *testing.T) {
	t.Parallel()
	x := at(1000, Even(samples(0.8)), 1e-4)
	copy(x[Rate/2:], Louder(x[Rate/2:], 10))
	level := func(bits, late int) []float64 {
		r := Receiver(t, inWide)
		put(r, bits)
		listen(r, 0.6, nil)
		return levels(listen(r, 0.8, x)[samples(0.45)+late:samples(0.6)+late+1], 240, 240)
	}
	stock, ours := level(0, 0), level(reduction(1), 882)
	check.Equal(t, len(stock), 30)
	check.That(t, Farthest(stock, ours) < 1.5, "%.1f dB beside it", Farthest(stock, ours))
}

// 20 dB: it takes 3 s.
func TestItGetsUsedToNoiseThatIsMuchLouder(t *testing.T) {
	t.Parallel()
	x, r, plain := hiss(3, QuietBand*10), Receiver(t, inWide), Receiver(t, inWide)
	put(r, reduction(2))
	listen(r, 0.8, nil)
	quieter := db(last(listen(plain, 0.6, x), 0.2)) - db(last(listen(r, 3, x), 0.2))
	check.That(t, quieter > 7, "%.1f dB quieter", quieter)
}

func TestItGetsUsedToOtherNoise(t *testing.T) {
	t.Parallel()
	more := hiss(2.2, QuietBand*3)
	for _, change := range []string{"louder", "quieter", "filter"} {
		check.Each(t, change, func(t *testing.T) {
			view, seconds, now := inWide, 0.8, []complex128(nil)
			switch change {
			case "louder":
				seconds, now = 2.2, more
			case "filter":
				view.Low, view.High = 9, 19
			}
			r, plain := Receiver(t, view), Receiver(t, inWide)
			put(r, reduction(2))
			listen(r, 0.8, nil)
			if change == "quieter" {
				listen(r, 1.2, more)
			}
			r.Config[AtLow], r.Config[AtHigh] = byte(inWide.Low), byte(inWide.High)
			ours := db(last(listen(r, seconds, now), 0.2))
			quieter := db(last(listen(plain, 0.6, now), 0.2)) - ours
			check.That(t, quieter > 8, "%.1f dB quieter", quieter)
		})
	}
}

// 20 dB louder than when it was on the last time: it does not need the 3 s then.
func TestSwitchedOnAgainItListensAnew(t *testing.T) {
	t.Parallel()
	quieter := func(before float64) float64 {
		r, plain, x := Receiver(t, inWide), Receiver(t, inWide), hiss(0.8, QuietBand*10)
		put(r, reduction(2))
		listen(r, before, nil)
		put(r, 0)
		listen(r, 0.3, nil)
		put(r, reduction(2))
		return db(last(listen(plain, 0.8, x), 0.2)) - db(last(listen(r, 0.8, x), 0.2))
	}
	first, again := quieter(0), quieter(0.8)
	check.That(t, first > 8, "%.1f dB quieter", first)
	check.Near(t, again, first, 1, "as the first time")
}

// ---- automatic notch ----

// And the voice is as loud again as without them, because they no longer turn the receiver down.
func TestWhistlesVanish(t *testing.T) {
	t.Parallel()
	inUSB := speech(2, 1, 125, QuietBand*10)
	inLSB := Map(inUSB, cmplx.Conj)
	for _, mode := range []int{USB, LSB} {
		x, side := inUSB, 1.0
		if mode == LSB {
			x, side = inLSB, -1
		}
		for _, bits := range []int{whistle, whistle | reduction(2)} {
			for _, c := range []struct {
				louder  float64
				pitches []float64
			}{{30, []float64{1503.7}}, {10, []float64{812.5, 1300, 2210.3}}, {0, []float64{415}}} {
				check.Each(t, fmt.Sprint(mode, " ", bits, " ", len(c.pitches), " ", c.louder), func(t *testing.T) {
					stations := Map(c.pitches, func(hz float64) Station {
						return Station{Level: QuietBand * 10 * math.Pow(10, c.louder/20), Hz: side * hz}
					})
					hear := func(seconds float64, bits int, stations ...Station) []float64 {
						r := Receiver(t, in(inWide, mode))
						put(r, bits)
						return listen(r, seconds, x, stations...)
					}
					clean, whistling, ours := hear(2, 0), hear(1.2, 0, stations...), hear(2, bits, stations...)
					least := 35.0
					if c.louder == 0 {
						least = 20
					}
					for _, hz := range c.pitches {
						less := tone(after(whistling, 0.6), hz) - tone(after(ours, 0.8), hz)
						check.That(t, less > least, "%.1f Hz is only %.1f dB quieter", hz, less)
					}
					check.Near(t, db(after(ours, 1)), db(after(clean, 1)), 2, "level of the voice")
				})
			}
		}
	}
}

// Not a bit of the sound changes. The higher the voice, the more its overtones look like whistles.
func TestAVoiceIsNoWhistle(t *testing.T) {
	t.Parallel()
	for _, pitch := range []float64{125, 170, 230, 280} {
		check.Each(t, pitch, func(t *testing.T) {
			x, off, on := speech(2, 2, pitch, QuietBand*30), Receiver(t, inWide), Receiver(t, inWide)
			put(on, whistle)
			check.That(t, same(listen(off, 2, x), listen(on, 2, x)), "the sound changes")
		})
	}
}

// A new one at the same pitch, too short to be sure of, is as loud as if there had never been one.
func TestItLetsGoWhenTheWhistleStops(t *testing.T) {
	t.Parallel()
	station := Station{Level: 1e-4, Hz: 1000}
	level := func(before ...Station) float64 {
		r := Receiver(t, inWide)
		put(r, whistle)
		listen(r, 1, nil, before...)
		listen(r, 0.7, nil)
		return tone(last(listen(r, 0.12, nil, station), 0.05), 1000)
	}
	then, never := level(station), level()
	check.Near(t, then, never, 1)
	check.That(t, then > -52, "%.1f dB: it is hardly heard", then)
}

func TestItFollowsAWhistleThatDrifts(t *testing.T) {
	t.Parallel()
	x := make([]complex128, 2*Rate)
	for n := range x {
		s := float64(n) / Rate
		x[n] = cmplx.Rect(1e-4, -2*math.Pi*(1000*s+10*s*s)) // 20 Hz a second
	}
	r, plain := Receiver(t, inWide), Receiver(t, inWide)
	put(r, whistle)
	less := db(after(listen(plain, 0.5, x), 0.25)) - db(after(listen(r, 2, x), 1))
	check.That(t, less > 20, "only %.1f dB quieter", less)
}

// ---- when it is off, and where it does nothing ----

func TestOtherwiseTheSoundIsTheSameToTheLastBit(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{USB, 0}, {CW, 0}, {AM, 0}, {FM, 0}, {UData, 0x70}, {LData, 0x70}, {CW, whistle}, {AM, whistle}} {
		check.Each(t, c, func(t *testing.T) {
			view := RadioView{Mode: c[0], Low: 4, High: 30}
			first := Station{Level: 1e-3, Hz: 700}
			if c[0] >= FM {
				first.Hz = -100
			}
			r, without := Receiver(t, view), Receiver(t, view.With(withoutBoth))
			put(r, c[1])
			a, b := listen(r, 0.4, nil, first, Station{Level: 1e-4, Hz: 1200}), listen(without, 0.4, nil, first, Station{Level: 1e-4, Hz: 1200})
			check.That(t, same(a, b), "the sound changes")
			check.That(t, Peak(a) > 1e-4, "there is none")
		})
	}
}

func TestAfterwardsItIsTheSameAgain(t *testing.T) {
	t.Parallel()
	var out [2][]float64
	for n, bits := range []int{0, 0x70} {
		r := Receiver(t, inWide)
		put(r, bits)
		listen(r, 0.4, nil)
		put(r, 0)
		listen(r, 0.1, nil)
		out[n] = listen(r, 0.2, nil)
	}
	check.That(t, same(out[0], out[1]), "the sound differs")
}

// Its own filters are made for it.
func TestTheDecoderHearsTheNoiseAsItIs(t *testing.T) {
	t.Parallel()
	hears := func(bits int) (got []float64) {
		r := Receiver(t, inNarrow)
		put(r, bits)
		defer r.On(r.Address("heard")&^1, func() { got = append(got, r.S(0)) }).Remove()
		listen(r, 0.3, nil, Station{Level: 1e-4, Hz: 700})
		return got
	}
	plain := hears(0)
	check.That(t, same(plain, hears(reduction(3))) && len(plain) > 3000, "it hears something else, or nothing: %d samples", len(plain))
}

// ---- switching, transmitting, memory ----

func TestSwitchingMakesNoClickAndNoGap(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{0, reduction(3)}, {reduction(3), 0}, {reduction(1), reduction(3)}, {0, whistle}, {0x70, 0x20}} {
		check.Each(t, c, func(t *testing.T) {
			r := Receiver(t, inWide)
			put(r, c[0])
			listen(r, 1, nil)
			x := listen(r, 0.1, nil)
			put(r, c[1])
			x = append(x, listen(r, 0.25, nil)...)
			l := levels(x, 480, 240)
			before, then := Mean(l[:15]), Mean(l[len(l)-15:])
			check.Between(t, Least(l), min(before, then)-7.5, Most(l), "a gap")
			check.That(t, Most(l) < max(before, then)+5.5, "%.1f dB, with %.1f before and %.1f after", Most(l), before, then)
			rough := Steps(Steps(Steps(x))) // a click is much steeper than what the filter lets through
			most := Peak(rough[4800:]) / max(Peak(rough[:4000]), Peak(rough[len(rough)-4000:]))
			check.That(t, most < 1.8, "a click: %.2f times as steep as the noise", most)
		})
	}
}

// afterTransmitting is the level of the noise before, and from the end of the mute on every 10 ms.
func afterTransmitting(t *testing.T, bits int, jolt *Jolt) (float64, []float64) {
	r := Receiver(t, inWide)
	put(r, bits)
	r.Write(Frame, r.Config)
	r.Passes(80)
	quiet := LevelOf(r.Last(300))
	r.Clear()
	r.Key(0xFF, true)
	r.Passes(5)
	r.Jolt = jolt
	r.Key(0, false)
	r.Passes(60)
	muted := Where(r.Log, func(row Row) bool { return row.Muted != 0 })
	return quiet, levels(heard(r.Log[muted[len(muted)-1]+1:]), 480, 480)
}

// Without noise reduction the last of a jolt can be heard for some ms. With it, it is no louder, and the noise is quiet at once.
func TestAfterTransmittingThereIsNothingThatStockDoesNotPlay(t *testing.T) {
	t.Parallel()
	for name, jolt := range Jolts {
		check.Each(t, name, func(t *testing.T) {
			quiet, plain := afterTransmitting(t, 0, jolt)
			low, ours := afterTransmitting(t, reduction(2), jolt)
			_, both := afterTransmitting(t, 0x70, jolt)
			most := max(Most(plain)+3, low+5)
			check.That(t, Most(ours) < most && Most(both) < most, "%.1f and %.1f dB, stock %.1f", Most(ours), Most(both), Most(plain))
			check.That(t, Most(ours[12:]) < low+5 && Least(ours[12:]) > low-6, "%.1f to %.1f dB later, not %.1f", Least(ours[12:]), Most(ours[12:]), low)
			check.That(t, quiet-low > 8, "only %.1f dB quieter", quiet-low)
			if jolt == nil { // the silence of the mute has not been taken for noise
				check.That(t, Mean(ours[2:9]) < low+1.8, "%.1f dB right after it, then %.1f", Mean(ours[2:9]), low)
			}
		})
	}
}

func TestWhateverIsInRAMAtPowerOn(t *testing.T) {
	t.Parallel()
	random, noise := emu.Rand(4), make([]byte, noiseSize)
	for n := range noise {
		noise[n] = byte(random.Uint32())
	}
	numbers := func(v float64) []byte { return bytes.Repeat(emu.Floats(v), noiseSize/4) }
	play := func(t *testing.T, junk []byte) []float64 {
		r := Receiver(t, inWide)
		r.Write(noiseState, junk)
		put(r, 0x70)
		return listen(r, 0.8, nil, Station{Level: 1e-4, Hz: 700})
	}
	want := play(t, nil)
	for name, junk := range map[string][]byte{"zeros": make([]byte, noiseSize), "ones": bytes.Repeat([]byte{0xFF}, noiseSize), "random": noise,
		"huge": numbers(1e30), "not numbers": numbers(math.NaN())} {
		check.Each(t, name, func(t *testing.T) { check.That(t, same(play(t, junk), want), "the sound differs") })
	}
}

// Stock's filter behind it would keep it for good.
func TestOneBadNumberDoesNotSilenceTheRadio(t *testing.T) {
	t.Parallel()
	r := Receiver(t, inWide)
	put(r, reduction(2))
	listen(r, 0.5, nil)
	r.Write(noiseState+0x400, bytes.Repeat(emu.Floats(math.NaN()), 2200))
	put(r, 0)
	x := listen(r, 1.5, nil)
	check.Near(t, db(last(x, 0.2)), db(listen(Receiver(t, inWide), 0.3, nil)), 1)
}

func TestItsMemoryIsItsOwn(t *testing.T) {
	t.Parallel()
	r := Receiver(t, inWide)
	first := min(r.Address("filtered"), r.Address("gained"), r.Address("without_whistles")) &^ 1
	writes := 0
	r.OnWrite(noiseState, noiseState+noiseSize-1, func(at, _, _ int) {
		writes++
		pc := r.Reg(emu.PC) // ours, or stock's interpolator
		check.That(t, pc > first-0x800 && pc < first+0x2000 || pc > 0x0800FE00 && pc < 0x08010300, "%#x writes to %#x", pc, at)
	})
	put(r, 0x70)
	listen(r, 0.5, nil, Station{Level: 1e-4, Hz: 700})
	check.That(t, writes > 0, "nothing writes there")
}

// In instructions, on top of the 43,000 or so of a block. There is time for about 80,000 (findings.md).
func TestNoBlockTakesTooLong(t *testing.T) {
	t.Parallel()
	blocks := func(t *testing.T, p Patches, bits int) (cost []float64) {
		r, count := Receiver(t, inWide.With(p)), 0
		put(r, bits)
		listen(r, 0.6, nil, Station{Level: 1e-4, Hz: 700}, Station{Level: 1e-4, Hz: 1300}, Station{Level: 1e-4, Hz: 2100})
		defer r.OnAll(0x08004000, 0x080FFFFF, func(int) { count++ }).Remove()
		for range 48 {
			count = 0
			r.Block()
			cost = append(cost, float64(count))
		}
		return cost
	}
	for bits, most := range map[int]float64{0: 200, reduction(3): 12000, 0x70: 13000} {
		check.Each(t, bits, func(t *testing.T) {
			more := Most(blocks(t, "", bits)) - Least(blocks(t, withoutBoth, 0))
			check.Between(t, more, 0, most+2100, "instructions")
		})
	}
}

// ---- the head ----

const moreSwitches = 0x20005845

func withNR(t *testing.T, key, mode int) *Buttons {
	t.Helper()
	return NewButton(t, key, DoNR, TwoView{Mode: ModeOf(mode)})
}

func TestHoldSwitchesAndPressSetsHowMuch(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{KeyCmp, USB}, {KeyPre, CW}, {KeyCmp, AM}} {
		check.Each(t, c, func(t *testing.T) {
			key, d := c[0], withNR(t, c[0], c[1])
			is := func(n int, text string, stock int) {
				t.Helper()
				check.Equal(t, toMain(d.Knob), reduction(n))
				check.Equal(t, len(d.Stock), stock, "what stock did: %v", d.Stock)
				if text != "" {
					d.MustShow("NR", text)
				}
			}
			is(0, "", 0)
			d.Hold(key)
			is(2, "MEDIUM", 0)
			for _, next := range []struct {
				n    int
				text string
			}{{3, "HIGH"}, {1, "LOW"}, {2, "MEDIUM"}, {3, "HIGH"}} {
				d.Press(key)
				is(next.n, next.text, 0)
			}
			d.Hold(key)
			is(0, "OFF", 0)
			d.Press(key)
			is(0, "", 1)
			d.Hold(key)
			is(3, "", 1) // it is remembered
			d.Ms(3100)
			d.Press(key)
			is(3, "", 2)
		})
	}
}

func TestOnlyThePopupOfNoiseReductionTakesThePress(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]int{"its own": KeyCmp, "noise blanker": KeyPre} {
		check.Each(t, name, func(t *testing.T) {
			d := NewButtons(t, TwoView{Mode: USB}, 0, 0, DoNB, DoNR)
			d.Hold(KeyCmp)
			if key == KeyCmp {
				d.Press(KeyCmp)
				check.Equal(t, toMain(d.Knob), reduction(3))
				check.Equal(t, len(d.Stock), 0)
				return
			}
			d.Hold(key)
			d.Press(KeyCmp)
			check.Equal(t, toMain(d.Knob), reduction(2))
			check.Equal(t, d.Stock, []string{"CMP"})
		})
	}
}

func TestTheAutomaticNotchGoesOnAndOff(t *testing.T) {
	t.Parallel()
	d := NewButton(t, KeyCmp, DoAutoNotch, TwoView{Mode: USB})
	d.Hold(KeyCmp)
	check.Equal(t, toMain(d.Knob), whistle)
	d.MustShow("A-NOTCH", "ON")
	d.Press(KeyCmp)
	check.Equal(t, d.Stock, []string{"CMP"})
	check.Equal(t, toMain(d.Knob), whistle)
	d.Hold(KeyCmp)
	check.Equal(t, toMain(d.Knob), 0)
	d.MustShow("A-NOTCH", "OFF")
}

func TestWhereItDoesNothingItSaysSo(t *testing.T) {
	t.Parallel()
	for mode, says := range map[int][2]string{LSB: {"MEDIUM", "ON"}, LData: {"DATA:OFF", "SSB ONLY"}, UData: {"DATA:OFF", "SSB ONLY"},
		CW: {"MEDIUM", "SSB ONLY"}, FM: {"MEDIUM", "SSB ONLY"}} {
		check.Each(t, mode, func(t *testing.T) {
			d := NewButtons(t, TwoView{Mode: ModeOf(mode)}, 0, 0, DoAutoNotch, DoNR)
			d.Hold(KeyCmp)
			d.MustShow("NR", says[0])
			d.Hold(KeyPre)
			d.MustShow("A-NOTCH", says[1])
			want := 0
			if says[0] == "MEDIUM" {
				want = reduction(2)
			}
			if says[1] == "ON" {
				want |= whistle
			}
			check.Equal(t, toMain(d.Knob), want)
		})
	}
}

func TestTheSignSaysWhatIsAtWork(t *testing.T) {
	t.Parallel()
	const left, right, top, bottom = 114, 129, 2, 10
	d := NewButtons(t, TwoView{Mode: USB})
	look := func() *emu.Picture {
		d.Spectrum(slices.Repeat([]int{3}, 160))
		d.Passes(3)
		return d.Look()
	}
	plain := look()
	type sign [bottom - top][right - left]bool
	at := func(more, mode int) (s sign) {
		d.PutHalf(moreSwitches, more)
		d.PutByte(modeAt, mode)
		p := look()
		for y := range 12 {
			for x := range emu.WIDTH {
				if y >= top && y < bottom && x >= left && x < right {
					s[y-top][x-left] = p[y][x] > 0
					continue
				}
				check.That(t, p[y][x] == plain[y][x], "%d, %d changes, too", x, y)
			}
		}
		return s
	}
	size := func(s sign) (n int) {
		for _, row := range s {
			n += Count(row[:], func(on bool) bool { return on })
		}
		return n
	}
	noise, notch, both, inCW, data, off := at(0x0020, USB), at(0x0100, USB), at(0x0120, USB), at(0x0120, CW), at(0x0120, UData), at(0, USB)
	check.That(t, size(noise) > 0 && size(notch) > 0 && noise != notch, "one of them has no sign of its own")
	check.That(t, float64(size(noise)+size(notch)) < 1.2*float64(size(both)), "both: %d of %d and %d", size(both), size(noise), size(notch))
	check.That(t, inCW == noise && size(data) == 0 && size(off) == 0, "a sign for something that does nothing")
	whole := true
	for y, row := range both {
		whole = whole && row[0]
		check.That(t, y == 0 || y == 7 || row[0] && row[right-left-1], "row %d of the frame has a gap", y)
	}
	check.That(t, !whole, "its corners are not round")
	check.That(t, plain.Blank(112, top, 113, bottom-1), "the AGC is right beside it")
}

func TestWhatARadioHasThatNeverSavedItAndWhatIsKept(t *testing.T) {
	t.Parallel()
	d := withNR(t, KeyCmp, USB)
	check.Equal(t, d.Half(moreSwitches), 0)
	check.Equal(t, toMain(d.Knob), 0)
	d.PutHalf(moreSwitches, 0xFFFF) // and nothing else is sent, whatever is in there
	sent := toMain(d.Knob)
	check.That(t, sent&^0x70 == 0 && sent>>4&3 != 0, "it sends %#x", sent)
	for n := 1; n <= 3; n++ {
		d.PutHalf(moreSwitches, 0)
		d.Hold(KeyCmp)
		for range 3 {
			if toMain(d.Knob) != reduction(n) {
				d.Press(KeyCmp)
			}
		}
		d.Hold(KeyCmp)
		again := withNR(t, KeyCmp, USB)
		again.PutHalf(moreSwitches, d.Half(moreSwitches))
		check.Equal(t, toMain(again.Knob), 0)
		again.Hold(KeyCmp)
		check.Equal(t, toMain(again.Knob), reduction(n))
	}
}

// The byte that the head makes, given to the main unit.
func TestFromTheHeadToTheEar(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, TwoView{Mode: USB}, 0, 0, DoAutoNotch, DoNR)
	d.Hold(KeyCmp)
	d.Hold(KeyPre)
	r, station := Receiver(t, inWide), Station{Level: 1e-4, Hz: 1000}
	before := tone(listen(r, 0.3, nil, station), 1000)
	put(r, toMain(d.Knob))
	less := before - tone(last(listen(r, 1.2, nil, station), 1.0/3), 1000)
	check.That(t, less > 40, "only %.1f dB quieter", less)
}

func TestTheDialAndTheOtherPatchesDoNotMind(t *testing.T) {
	t.Parallel()
	d := withNR(t, KeyCmp, USB)
	d.Hold(KeyCmp)
	start := d.Freq()
	d.Tune(3)
	check.That(t, d.Freq() != start, "the dial does not tune")
	check.Equal(t, toMain(d.Knob), reduction(2))
	d.Hold(KeyDial)
	d.Press(KeyCmp)
	check.Equal(t, toMain(d.Knob), reduction(2))
	check.Equal(t, d.Stock, []string{"CMP"})
}
