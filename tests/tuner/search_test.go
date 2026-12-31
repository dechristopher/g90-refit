// Package tuner_test checks the antenna tuner and the SWR sweep, in both units, with a simulated antenna.
package tuner_test

import (
	"fmt"
	"math"
	"math/cmplx"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The main unit's own search, and what stock does with the result.

const (
	search  = 0x2000F000           // struct search: 64 readings, 64 lines, two times 256 parts, and then:
	countAt = search + 64*44 + 512 // so many readings
	foundAt = countAt + 12         // the reflection of the antenna
	matched = 1
	failed  = 3
)

type someAntenna struct {
	hz int
	z  complex128
}

func (a someAntenna) String() string {
	return fmt.Sprintf("%.1f MHz, %.0f ohms", float64(a.hz)/1e6, a.z)
}

func someAntennas(count, seed int, low, high float64) (out []someAntenna) {
	r := emu.Rand(seed)
	bands := []int{3_600_000, 5_350_000, 7_100_000, 10_100_000, 14_100_000, 18_100_000, 21_100_000, 24_900_000, 28_300_000}
	for range count {
		out = append(out, someAntenna{bands[r.IntN(9)], emu.AntennaAt(emu.Uniform(r, low, high), emu.Uniform(r, 0, 360))})
	}
	return out
}

// with changes the usual one.
func with(change func(v *TuneView)) TuneView { v := UsualTune(); change(&v); return v }

func bestSWR(r *Tunes) float64 { return emu.SWR(r.Tuner.Best()) }

func readings(r *Tunes) int { return r.Word(countAt) }

// Not only what the sensors take for a match, which is all below 1.5 or so. In a sixth of a second.
func TestItFindsNearlyTheBestThereIs(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		view TuneView
		most float64 // more reflection than the best
	}{
		"as measured":       {UsualTune(), 0.03},
		"parts a bit off":   {with(func(v *TuneView) { v.Parts.Tolerance = 0.08 }), 0.08},
		"larger coils":      {with(func(v *TuneView) { v.Parts.Coils, v.Parts.Capacitors = 1.2, 0.85 }), 0.14},
		"larger capacitors": {with(func(v *TuneView) { v.Parts.Coils, v.Parts.Capacitors = 0.85, 1.15 }), 0.14},
		"better sensors":    {with(func(v *TuneView) { v.Parts.Leak = 1e-9 }), 0.2},
		"worse sensors":     {with(func(v *TuneView) { v.Parts.Leak = 1.5 }), 0.2},
		"slow relays":       {with(func(v *TuneView) { v.Plug.Slowest = 11 }), 0.03},
		"noise":             {with(func(v *TuneView) { v.Plug.Noise = 3 }), 0.06},
		"late power":        {with(func(v *TuneView) { v.Plug.Late = 150 }), 0.03},
	} {
		check.Each(t, name, func(t *testing.T) {
			r := NewTunes(t)
			var times, off []float64
			for n, a := range someAntennas(16, 7, 0.1, 0.8) {
				check.Equal(t, r.Tune(a.hz, a.z, c.view.Seeded(n)), matched, a)
				off = append(off, r.Tuner.Reflection(r.Relays)-r.Tuner.Best())
				times = append(times, r.Ms)
			}
			usual := 170.0
			if name == "late power" {
				usual = 300
			}
			check.That(t, Median(off) < c.most/2 && Percentile(off, 90) < c.most, "more than the best: %.3f", off)
			check.That(t, Median(times) < usual && Most(times) < 400, "ms: %.0f", times)
		})
	}
}

// Those of the day when the radio was measured. V1.127 needed 0.4 to 0.6 s for three of them, and ended at 1.1 to 1.5.
func TestTheAntennasOfTheLog(t *testing.T) {
	t.Parallel()
	for hz, reflection := range emu.Dipole {
		check.Each(t, hz, func(t *testing.T) {
			r := NewTunes(t)
			check.Equal(t, r.Tune(hz, emu.Antenna(reflection), UsualTune()), matched)
			check.That(t, r.Ms < 170 && readings(r) <= 8 && r.Stocks == 0, "%.0f ms, %d readings, stock's search %d times", r.Ms, readings(r), r.Stocks)
			check.That(t, r.True < bestSWR(r)+0.06, "SWR %.2f, best %.2f", r.True, bestSWR(r))
			found := r.ReadFloats(foundAt, 2)
			check.Near(t, cmplx.Abs(complex(found[0], found[1])-reflection), 0, 0.03, "the antenna")
		})
	}
}

func TestItIsFasterAndBetterThanStock(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	type result struct {
		ms, swr float64
		moves   int
	}
	var ours, stocks [6]result
	t.Run("antennas", func(t *testing.T) {
		for n, a := range someAntennas(6, 12, 0.3, 0.7) {
			check.Each(t, a, func(t *testing.T) {
				r := NewTunes(t)
				r.Tune(a.hz, a.z, UsualTune().Seeded(n))
				ours[n] = result{r.Ms, r.True, r.Moves}
				r.Connect(r.Tuner, UsualTune().Seeded(n).Plug)
				r.Wait(100) // it has the power already
				check.Equal(t, r.Call(StockSearch), matched, "stock")
				stocks[n] = result{r.Ms, emu.SWR(r.Tuner.Reflection(r.Word(emu.Relays))), r.Moves}
				check.That(t, ours[n].ms < stocks[n].ms/5 && ours[n].swr < stocks[n].swr+0.03, "ours %+v, stock's %+v", ours[n], stocks[n])
			})
		}
	})
	moves := func(r result) int { return r.moves }
	swrs := func(r result) float64 { return r.swr }
	check.That(t, Mean(Map(ours[:], moves)) < Mean(Map(stocks[:], moves))/5, "relays move: ours %+v, stock's %+v", ours, stocks)
	check.That(t, Median(Map(ours[:], swrs)) < Median(Map(stocks[:], swrs))-0.05, "ours %+v, stock's %+v", ours, stocks)
}

// 1.6 and 0.7 times what we think: then it calculates with others. 2.5 and 0.4 times: then small steps help, and stock's search hardly has to.
func TestPartsThatAreQuiteDifferent(t *testing.T) {
	t.Parallel()
	check.Each(t, "different", func(t *testing.T) {
		r := NewTunes(t)
		var off []float64
		for n, a := range someAntennas(20, 21, 0.1, 0.8) {
			r.Tune(a.hz, a.z, with(func(v *TuneView) { v.Parts.Coils, v.Parts.Capacitors = 1.6, 0.7 }).Seeded(n))
			off = append(off, r.Tuner.Reflection(r.Relays)-r.Tuner.Best())
		}
		check.That(t, Median(off) < 0.05, "more than the best: %.3f", off)
	})
	check.Each(t, "very different", func(t *testing.T) {
		r, byStock := NewTunes(t), 0
		for n, a := range someAntennas(20, 21, 0.1, 0.8) {
			check.Equal(t, r.Tune(a.hz, a.z, with(func(v *TuneView) { v.Parts.Coils, v.Parts.Capacitors = 2.5, 0.4 }).Seeded(n)), matched, a)
			byStock += r.Stocks
		}
		check.Between(t, byStock, 0, 3, "stock's search")
	})
}

// A good antenna on a low band. Higher up, what is in the tuner without any part of it spoils that, and has to be made up for.
func TestNothingToDo(t *testing.T) {
	t.Parallel()
	r := NewTunes(t)
	check.Equal(t, r.Tune(3_600_000, 52+1i, UsualTune()), matched)
	check.Equal(t, r.At(), [3]int{})
	check.Equal(t, readings(r), 5, "readings")
	check.Between(t, r.Ms, 130, 200, "ms") // the head has to see that it tunes
	check.Equal(t, r.Tune(21_100_000, 52+1i, UsualTune()), matched)
	without := emu.SWR(r.Tuner.Reflection(TunerIsIn))
	check.That(t, r.At() != [3]int{} && without > 1.4 && r.True < 1.1, "at 21 MHz: %v, SWR %.2f, without any part %.2f", r.At(), r.True, without)
}

// And stays, if no other one is clearly better: then no relay moves for nothing.
func TestWhatIsSavedComesFirst(t *testing.T) {
	t.Parallel()
	const hz, antenna, lower = 7_100_000, 40 - 55i, 47 - 90i
	r := NewTunes(t)
	r.Tune(hz, antenna, UsualTune())
	good := r.At()
	stays := func(at [3]int) {
		t.Helper()
		r.Save(hz, at[0], at[1], at[2])
		check.Equal(t, r.Tune(hz, antenna, UsualTune()), matched)
		check.Equal(t, r.At(), at)
	}
	stays(good)
	check.That(t, readings(r) == 6 && r.True < 1.1, "%d readings, SWR %.2f", readings(r), r.True)
	check.Equal(t, r.Words[1].Word&TunerBits, r.Relays&TunerBits, "the second setting that it tries")
	next := [3]int{good[0] + 1, good[1], good[2]}
	stays(next)
	check.That(t, r.True < 1.15, "SWR %.2f", r.True)
	check.Equal(t, r.Tune(hz, lower, UsualTune()), matched) // the wire hangs lower: the sensors would still take it for a match
	check.That(t, r.At() != next && r.True < 1.1, "at %v, SWR %.2f", r.At(), r.True)
	r.Saved[66] = [3]byte{255, 255, 0x5F} // that is not a tuning
	check.Equal(t, r.Tune(hz, antenna, UsualTune()), matched)
	check.Equal(t, r.At(), good)
	check.Equal(t, readings(r), len(r.Words), "readings, and settings")
}

const nothingThere = 1e6 + 0i // no antenna

// Stock saves whatever it has then. Now everything stays as it was.
func TestNoAntenna(t *testing.T) {
	t.Parallel()
	for _, before := range []int{0, 0x2345, 0x80FF01} {
		check.Each(t, before, func(t *testing.T) {
			r := NewTunes(t)
			check.Equal(t, r.Tune(14_100_000, nothingThere, with(func(v *TuneView) { v.Before = before })), failed)
			check.Equal(t, r.Relays&TunerBits, before, "the relays")
			check.That(t, r.Ms < 250 && r.Stocks == 0, "%.0f ms, stock's search %d times", r.Ms, r.Stocks)
			if before == 0 {
				r.Connect(r.Tuner, emu.Usual)
				check.Equal(t, r.Call(StockSearch), matched, "stock")
				check.That(t, r.Ms > 5000, "stock needs only %.0f ms", r.Ms)
			}
		})
	}
}

func noSupply() TuneView { return with(func(v *TuneView) { v.Plug.NoSupply = true }) }

func TestNoPower(t *testing.T) {
	t.Parallel()
	r := NewTunes(t)
	check.Equal(t, r.Tune(14_100_000, 75, noSupply()), failed)
	check.Equal(t, r.Relays&TunerBits, 0x2345, "the relays")
	check.That(t, r.Ms < 800 && len(r.Words) == 2 && readings(r) == 0, "%.0f ms, %d settings, %d readings", r.Ms, len(r.Words), readings(r))
}

// POWER is let go, for example, or the supply sags. Three readings without any, and it gives up.
func TestThePowerGoesAwayMeanwhile(t *testing.T) {
	t.Parallel()
	r := NewTunes(t)
	r.Tune(21_100_000, 30+90i, UsualTune())
	end := r.Ms
	r.On(0x080073F6, func() { r.NoSupply = len(r.Words) >= 6 })
	check.Equal(t, r.Tune(21_100_000, 30+90i, UsualTune()), failed)
	check.Equal(t, r.Relays&TunerBits, 0x2345, "the relays")
	check.That(t, r.Ms < end+150 && r.Stocks == 0, "%.0f ms, %.0f with power, stock's search %d times", r.Ms, end, r.Stocks)
}

// Above 1.6, and only if the calculation does not work out: here most of the parts are quite different. And only once: the next time what is saved is
// the better one of both already.
func TestStocksSearchHasAGoIfOursIsNotGoodEnough(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	tried := make([]bool, 24)
	t.Run("antennas", func(t *testing.T) {
		for n, a := range someAntennas(24, 33, 0.6, 0.85) {
			check.Each(t, a, func(t *testing.T) {
				r, view := NewTunes(t), with(func(v *TuneView) { v.Parts.Coils, v.Parts.Capacitors = 3, 0.35 }).Seeded(n)
				returned := r.Tune(a.hz, a.z, view)
				check.That(t, returned == matched || returned == failed, "it returns %d", returned)
				check.That(t, r.Stocks <= 1 && r.Ms > 1000 == (r.Stocks == 1), "%.0f ms, stock's search %d times", r.Ms, r.Stocks)
				if r.Stocks == 1 && returned == matched && r.True < 2.3 {
					tried[n] = true
					at := r.At()
					r.Save(a.hz, at[0], at[1], at[2])
					check.Equal(t, r.Tune(a.hz, a.z, view), matched)
					check.Equal(t, r.Stocks, 0, "stock's search, the second time")
				}
			})
		}
	})
	check.That(t, slices.Contains(tried, true), "stock's search has never found anything")
}

// told is what the meter has from the tuner, until something else is sent.
func told(r *Tunes) float64 {
	r.T.Helper()
	check.Equal(r.T, r.Word(0x2000EFF0+12), 3000|1<<16, "how long it is shown")
	return r.Float(0x2000EFF0) - 0.034
}

// The real one, within 0.1, though the sensors see nothing of it.
func TestItTellsTheSWROfItsMatch(t *testing.T) {
	t.Parallel()
	r := NewTunes(t)
	for _, a := range someAntennas(12, 21, 0.1, 0.8) {
		check.Equal(t, r.Tune(a.hz, a.z, UsualTune()), matched)
		check.Near(t, told(r), r.True, 0.1, a)
	}
}

func TestItTellsWhatTheBestWouldBeWithoutAMatch(t *testing.T) {
	t.Parallel()
	r := NewTunes(t)
	check.Equal(t, r.Tune(3_600_000, 1.5-900i, UsualTune()), failed)
	check.That(t, told(r) > 3, "SWR %.2f", told(r))
	check.Equal(t, r.Tune(7_100_000, 80+20i, noSupply()), failed)
	check.Near(t, told(r), 1, 1e-6, "SWR") // 1.0 and no match: there was no power
}

// What the calculation says that no setting can do, stock's search cannot do either.
func TestNoWayToMatchIt(t *testing.T) {
	t.Parallel()
	r := NewTunes(t)
	for _, a := range []someAntenna{{3_600_000, nothingThere}, {1_840_000, 5 - 400i}, {14_100_000, nothingThere}, {28_300_000, nothingThere}} {
		check.Equal(t, r.Tune(a.hz, a.z, UsualTune()), failed, a)
		check.That(t, r.Ms < 250 && r.Stocks == 0, "%v: %.0f ms, stock's search %d times", a, r.Ms, r.Stocks)
	}
}

// Parts that are all more than twice as large, and three antennas for which that is too much for ours.
func TestTheBetterOneOfBothCounts(t *testing.T) {
	t.Parallel()
	for _, a := range []someAntenna{{10_100_000, emu.AntennaAt(0.71984, 9.921)}, {21_100_000, emu.AntennaAt(0.81537, 109.15)}, {21_100_000, emu.AntennaAt(0.82095, 68.877)}} {
		check.Each(t, a, func(t *testing.T) {
			r, instead := NewTunes(t), 0
			r.Stub(StockSearch, func([4]int) int { // with this result
				r.Put(emu.Relays, r.Word(emu.Relays)&^TunerBits|instead)
				r.Tell()
				r.Wait(2000)
				return matched
			})
			view := with(func(v *TuneView) { v.Parts.Coils, v.Parts.Capacitors = 2.2, 2.2 })
			returned, ours := r.Tune(a.hz, a.z, view), r.True
			check.That(t, r.Stocks == 1 && (returned == failed || r.Relays&TunerBits != 0), "a bad result of stock's counts: %d, %x", returned, r.Relays)
			_, instead = r.Tuner.BestWord()
			check.Equal(t, r.Tune(a.hz, a.z, view), matched)
			check.Equal(t, r.Relays&TunerBits, instead, "the relays")
			check.That(t, r.True < min(1.35, ours), "SWR %.2f, and ours %.2f", r.True, ours)
		})
	}
}

func TestTheSimulatedRadioHasThePartsThatTheSearchCalculatesWith(t *testing.T) {
	t.Parallel()
	read := func(file string) string {
		text, err := os.ReadFile(filepath.Join(emu.Project().Root, "patches", file))
		check.That(t, err == nil, "%v", err)
		return string(text)
	}
	between := func(text, from, to string) string {
		_, text, ok := strings.Cut(text, from)
		text, _, end := strings.Cut(text, to)
		check.That(t, ok && end, "there is nothing between %q and %q", from, to)
		return text
	}
	sensors := read("sensors.h")
	source := between(read("tuner-main/search.h"), "static const float COILS_UH", "#define FAIR") + between(sensors, "#pragma once", "#define BLIND") +
		between(sensors, "#define GAIN", "#define ZERO")
	var numbers []float64
	for line := range strings.Lines(source) {
		line, _, _ = strings.Cut(line, "/*")
		for _, number := range regexp.MustCompile(`(-?\d+\.\d+)f`).FindAllStringSubmatch(line, -1) {
			n, err := strconv.ParseFloat(number[1], 64)
			check.That(t, err == nil, "%v", err)
			numbers = append(numbers, n)
		}
	}
	want := emu.Sizes()
	slices.Sort(numbers)
	slices.Sort(want)
	check.Equal(t, len(numbers), len(want), "numbers")
	for n := range want {
		check.Near(t, numbers[n], want[n], 1e-6*math.Abs(want[n]), "number %d", n)
	}
}

// ---- what stock does around it ----

// around is TUNE in the main loop, from the call of the search until the power is as before. Returns the state in the frame to the head.
func around(r *Tunes, hz int, z complex128, v TuneView) int {
	r.T.Helper()
	const stack = 0x2002FE00
	r.Write(Frame, make([]byte, 96))
	r.Put(Frame+AtFreq, hz)
	r.Put(ToHead, 0, 2, 0, 0)
	r.Put(emu.Relays, OtherBits|TunerIsIn)
	r.Connect(emu.NewTuner(float64(hz), z), v.Plug)
	for register, value := range map[int]int{emu.R4: 0x2000BC50, emu.R8: Frame, emu.R10: ToHead, emu.SP: stack} {
		r.SetReg(register, value)
	}
	r.RunCode(0x0800C0F0, 0x0800C106)
	check.Equal(r.T, r.Reg(emu.SP), stack, "the stack")
	return r.Word(ToHead+4) & 3
}

func TestOnlyAMatchIsSaved(t *testing.T) {
	t.Parallel()
	const hz, antenna = 14_150_000, 75 + 20i
	r := NewTunes(t)
	written := func() { t.Helper(); check.Equal(t, r.Written, []int{136}) }
	check.Equal(t, around(r, hz, antenna, UsualTune()), matched)
	written()
	word := r.Word(emu.Relays)
	check.Equal(t, r.Saved[136], [3]byte{byte(word), byte(word >> 8), byte(0xA0 | word>>23&1)})
	check.Equal(t, around(r, hz, antenna, UsualTune()), matched)
	written() // the same again: the EEPROM is left alone
	check.Equal(t, around(r, hz, nothingThere, UsualTune()), failed)
	written()
	check.Equal(t, around(r, hz, antenna, noSupply()), failed)
	written()
}

func TestWhatIsSavedIsUsedByStockLater(t *testing.T) {
	t.Parallel()
	r := NewTunes(t)
	around(r, 14_150_000, 75+20i, UsualTune())
	good := r.Word(emu.Relays) & TunerBits
	r.Put(emu.Relays, OtherBits)
	r.Put(0x20000898, 0)
	r.Put(Frame+AtFlags, FlagTuner) // the tuner goes in on this band
	r.Call(0x0800E214)
	check.Equal(t, r.Word(emu.Relays), OtherBits|TunerIsIn|good)
}

func TestTheRelaysGetTheSameBytes(t *testing.T) {
	t.Parallel()
	const port, send = 0x40015400, 0x080130FC
	for _, word := range []int{0, 0x123456, 0xEDCBA9, 0xFFFFFF} {
		for _, patches := range [][]string{{"main"}, emu.MainPatches()} {
			m := emu.New(t, patches...)
			var sent [][2]int
			m.Stub(send, func(r [4]int) int { sent = append(sent, [2]int{r[0], r[1]}); return 0 })
			m.Put(port+8, 2)
			m.Put(emu.Relays, word)
			m.Call(RelayCall, word)
			check.Equal(t, sent, [][2]int{{port, word >> 16 & 255}, {port, word >> 8 & 255}, {port, word & 255}})
		}
	}
}

// Its printing uses it, with numbers after a point most of all.
func TestStocksHeapStaysBelow(t *testing.T) {
	t.Parallel()
	const format, heapEnd = 0x2002E800, 0x2000D67C
	r := NewTunes(t)
	r.Write(format, []byte("%f %d\r\n\x00"))
	r.Stub(0x0800AC24, func(r [4]int) int { return r[2] })
	for _, value := range []float64{0, -40, 1e300, 1e-300, 12345.678} {
		bits := math.Float64bits(value)
		r.Call(0x0801418C, format, 0, int(uint32(bits)), int(bits>>32))
	}
	check.Between(t, r.Word(heapEnd), 0x2000DC51, 0x2000EFF0, "the end of the heap")
}
