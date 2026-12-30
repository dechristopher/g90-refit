// Package decoder tests the CW decoder and Auto Tune: compiled for this computer, on simulated bands, and then inside the firmware.
package decoder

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
	"github.com/dechristopher/g90-refit/internal/native"
)

const (
	perSecond = native.DecoderRate
	call      = "CQ DE KF1BER K"
)

func decode(t *testing.T, audio []float64) string {
	t.Helper()
	return decodeIn(t, audio, -100, 100)
}

func decodeIn(t *testing.T, audio []float64, low, high float64) string {
	t.Helper()
	return native.NewDecoder(t, UsualTone, low, high, 0).Hear(audio)
}

// by is somebody who sends with this speed, and changes something about it.
func by(wpm float64, changes ...func(f *Fist)) Fist {
	f := Machine(wpm)
	for _, change := range changes {
		change(&f)
	}
	return f
}

func seed(n int) func(f *Fist)        { return func(f *Fist) { f.Seed = n } }
func offset(hz float64) func(f *Fist) { return func(f *Fist) { f.Offset = hz } }
func between(lead, tail float64) func(f *Fist) {
	return func(f *Fist) { f.Lead, f.Tail = lead, tail }
}

func reads(t *testing.T, want, got string, errors int) {
	t.Helper()
	check.That(t, Errors(want, got) <= errors, "%d errors: it reads %q of %q", Errors(want, got), got, want)
}

func trimmed(s string) string { return strings.TrimSpace(s) }

// Two filters make 500 samples a second out of 12000. All of their taps have the samples that belong to them, which a decoder that works does not prove:
// it would not mind if the last four were old ones.
func TestTheSamplesThatTheDecoderGets(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile(filepath.Join(emu.Project().Root, "patches/decoder-main/decoder.h"))
	check.That(t, err == nil, "%v", err)
	taps := func(name string, count int) []float64 {
		list := regexp.MustCompile(`(?s)` + name + `\[.*?\] = \{(.*?)\}`).FindSubmatch(source)
		check.That(t, list != nil, "there is no %s", name)
		var out []float64
		for _, one := range regexp.MustCompile(`(-?[\d.]+(?:e-?\d+)?)f`).FindAllSubmatch(list[1], -1) {
			v, err := strconv.ParseFloat(string(one[1]), 64)
			check.That(t, err == nil, "%v", err)
			out = append(out, v)
		}
		back := slices.Clone(out)
		slices.Reverse(back)
		out = append(out, back...)
		check.Equal(t, len(out), count)
		return out
	}
	first, second := taps("first_half", 36), taps("second_half", 56)
	x := Noises(4800, 1, 1)
	got := native.NewDecoder(t, UsualTone, -100, 100, 0).Filtered(x) // the decoder would limit what crackles
	check.Equal(t, len(got), 200)
	through := func(taps []float64, z []complex128, every int) (out []complex128) {
		for n := every - 1; n < len(z); n += every {
			sum := complex(0, 0)
			for i, tap := range taps {
				if at := n - len(taps) + 1 + i; at >= 0 {
					sum += complex(tap, 0) * z[at]
				}
			}
			out = append(out, sum)
		}
		return out
	}
	z := make([]complex128, len(x))
	for n, v := range x {
		z[n] = cmplx.Rect(v, -2*math.Pi*UsualTone/perSecond*float64(n))
	}
	want := through(second, through(first, z, 6), 4)
	check.Equal(t, len(want), 200)
	check.That(t, Most(Abs(want)) > 0.1, "there is nothing")
	for n := range want {
		check.That(t, cmplx.Abs(got[n]-want[n]) < 5e-5, "sample %d is %v and not %v", n, got[n], want[n])
	}
}

// rate is errors in percent of the characters, over several messages at different speeds, or at that of the operator if it has one.
func rate(t *testing.T, count int, snr float64, f Fist) float64 {
	t.Helper()
	wrong, total, any := 0, 0, f.WPM == 0
	for n := range count {
		text := Chat(n, 70)
		if f.Seed = n; any {
			f.WPM = 11 + 23*(float64(n)+0.5)/float64(count)
		}
		wrong += Errors(text, decode(t, WithNoise(f.Send(text), snr, n)))
		total += len(text)
	}
	return 100 * float64(wrong) / float64(total)
}

func TestItReadsAStation(t *testing.T) {
	drifting := func(f *Fist) { f.Drift, f.Offset = 2, -40 }
	for name, c := range map[string]struct {
		most  float64
		count int
		snr   float64
		fist  Fist
	}{
		"by machine": {0.5, 12, 40, by(0)},
		"60 above":   {0.5, 12, 15, by(0, offset(60))}, "90 below": {0.5, 12, 15, by(0, offset(-90))},
		"slow": {0.5, 6, 15, by(8.5)}, "fast": {1, 6, 15, by(42)},
		"10 dB": {0.5, 12, 10, by(0)}, "5 dB": {1, 12, 5, by(0)}, "1 dB": {4, 12, 1, by(0)}, // weak: stock gives up at none of these, but only by luck
		"weak, 45 above": {10, 12, -2, by(12, offset(45))}, "weak, 45 below": {10, 12, -2, by(12, offset(-45))}, // it has to follow exactly
		"by hand": {0.5, 12, 15, by(0, func(f *Fist) { f.Uneven = 0.08 })}, "worse": {4, 12, 15, by(0, func(f *Fist) { f.Uneven = 0.15 })},
		"heavy":  {3, 12, 15, by(0, func(f *Fist) { f.Weight, f.Uneven = 0.25, 0.05 })},
		"light":  {3, 12, 15, by(0, func(f *Fist) { f.Weight, f.Uneven = -0.2, 0.05 })},
		"apart":  {4, 12, 15, by(0, func(f *Fist) { f.Spread = 1.6 })}, // letters far apart
		"fading": {1, 12, 15, by(0, func(f *Fist) { f.Fading = 15 })}, "drifting": {1, 12, 15, by(0, drifting)},
	} {
		check.Each(t, name, func(t *testing.T) {
			percent := rate(t, c.count, c.snr, c.fist)
			check.That(t, percent <= c.most, "%.2f %% of the characters are wrong", percent)
		})
	}
}

const prosigns = "NR7Y \x05 5NN \x02 \x03 QRZ \x04 & \x06 DE KF1BER TU \x01"

func TestProsignsAreReadAsOne(t *testing.T) {
	for _, wpm := range []float64{12, 18, 25, 33, 40} {
		check.Each(t, wpm, func(t *testing.T) {
			wrong := 0
			for n := range 6 {
				f := by(wpm, seed(n), func(f *Fist) { f.Uneven = 0.08 })
				wrong += Errors(prosigns, decode(t, WithNoise(f.Send(prosigns), 12, n)))
			}
			check.That(t, wrong <= 2, "%d errors", wrong) // a stray E in the noise after it, once at 40 WPM
		})
	}
}

func TestWhatIsLongerThanAnyCharacterIsLeftOut(t *testing.T) {
	for _, code := range []string{"........", "..........", "...---....", "...---..--"} {
		check.Each(t, code, func(t *testing.T) {
			f := by(20, func(f *Fist) { f.Special = code })
			check.Equal(t, strings.Fields(decode(t, WithNoise(f.Send("DE KF1BER * KF1BER K"), 20, 1))), []string{"DE", "KF1BER", "KF1BER", "K"})
		})
	}
}

func TestItPrintsNothingWhenThereIsOnlyNoise(t *testing.T) {
	t.Parallel()
	text := trimmed(decode(t, WithNoise(make([]float64, 120*perSecond), 0, 1)))
	check.That(t, len(text) <= 2, "%q", text)
	check.Equal(t, decode(t, make([]float64, 10*perSecond)), "")
}

func carrier(hz, level float64, seconds int) []float64 {
	out := make([]float64, seconds*perSecond)
	for n := range out {
		out[n] = level * math.Cos(2*math.Pi*hz*float64(n)/perSecond)
	}
	return out
}

func TestACarrierIsNotAStationAndDoesNotKeepOneAway(t *testing.T) {
	text := Chat(3, 70)
	for _, c := range []struct {
		hz, level float64
		most      int // letters in 40 s without a station
	}{{-80, 1, 1}, {60, 3, 15}, {90, 10, 1}} { // that one makes some E and I of it, up to 12 with 60 different noises
		check.Each(t, c.hz, func(t *testing.T) {
			other := carrier(UsualTone+c.hz, c.level, 40)
			reads(t, text, decode(t, WithNoise(Together(by(22).Send(text), other), 15, 1)), 1)
			alone := trimmed(decode(t, WithNoise(other, 15, 1)))
			check.That(t, len(alone) <= c.most, "%q", alone)
		})
	}
}

func TestTheStrongerOfTwoStationsIsReadAndKept(t *testing.T) {
	text := Chat(4, 70)
	for _, hz := range []float64{-90, 80} {
		check.Each(t, hz, func(t *testing.T) {
			other := Loud(by(27, seed(5), offset(hz), between(0.7, 2)).Send(Chat(5, 120)), 0.3)
			reads(t, text, decode(t, WithNoise(Together(by(20).Send(text), other), 15, 1)), 4)
		})
	}
}

// crash is static of so many samples, which fades.
func crash(x []float64, at, size int, level float64, noise []float64) {
	for n := range size {
		if at+n < len(x) {
			x[at+n] += noise[n] * level * math.Exp(-float64(n)/float64(size)*4)
		}
	}
}

func TestStaticCrashesDoLittleHarm(t *testing.T) {
	t.Parallel()
	random, wrong, total := emu.Rand(2), 0, 0
	for n := range 6 {
		text := Chat(n, 70)
		x := WithNoise(by(20, seed(n)).Send(text), 15, n)
		for range len(x) / perSecond {
			size := 60 + random.IntN(540)
			crash(x, random.IntN(len(x)-1000), size, 15, Noises(size, 1, random.IntN(1<<30)))
		}
		wrong += Errors(text, decode(t, x))
		total += len(text)
	}
	check.That(t, float64(wrong) <= 0.15*float64(total), "%d of %d are wrong", wrong, total)
}

// Other speed, strength and frequency, 0.7 s after each other.
func TestBothSidesOfAContact(t *testing.T) {
	t.Parallel()
	overs := []string{"CQ CQ DE NR7Y NR7Y K", "NR7Y DE KF1BER KF1BER K", "KF1BER UR 599 5NN OHIO BK", "R TU UR 579 73 K"}
	x := make([]float64, perSecond)
	for n, text := range overs {
		wpm, hz, level := 20., 0., 1.
		if n%2 == 1 {
			wpm, hz, level = 26, -45, 0.3
		}
		x = append(x, Loud(by(wpm, seed(n), offset(hz), between(0.35, 0.35)).Send(text), level)...)
	}
	x = append(x, make([]float64, 2*perSecond)...)
	reads(t, strings.Join(overs, " "), decode(t, WithNoise(x, 20, 1)), 4)
}

func TestItFollowsTheAttenuator(t *testing.T) {
	const a, b = "CQ CQ DE KF1BER KF1BER", "KF1BER DE NR7Y UR 599 OHIO"
	for _, db := range []float64{-20, 20} {
		check.Each(t, db, func(t *testing.T) {
			first := WithNoise(by(20, between(1.5, 1)).Send(a), 20, 1)
			second := WithNoise(by(20, seed(2), between(1, 2)).Send(b), 20, 1)
			reads(t, a+" "+b, decode(t, slices.Concat(first, Loud(second, math.Pow(10, db/20)))), 4)
		})
	}
}

func TestOnlyRatiosMatter(t *testing.T) {
	for _, scale := range []float64{1e-5, 1e4} {
		check.Each(t, scale, func(t *testing.T) {
			x := WithNoise(by(20).Send("CQ DE KF1BER"), 20, 1)
			text := decode(t, x)
			check.That(t, text != "", "it reads nothing")
			check.Equal(t, decode(t, Loud(x, scale)), text)
		})
	}
}

func TestItStaysInsideTheFilter(t *testing.T) {
	t.Parallel()
	a := slices.Concat(by(20, offset(-60)).Send("CQ DE KF1BER"), make([]float64, perSecond))
	b := Loud(by(24, seed(2), offset(70)).Send("TEST NR7Y"), 2)
	x := WithNoise(Together(a, b), 20, 1)
	reads(t, "CQ DE KF1BER", decodeIn(t, x, -100, 20), 2)
	reads(t, "TEST NR7Y", decodeIn(t, x, -20, 100), 1)
}

// After 9.3 hours a counter of 1/256 samples would be full.
func TestItRunsForDays(t *testing.T) {
	x := WithNoise(by(25).Send(Chat(6, 70)), 20, 1)
	after := func(t *testing.T, samples int) string {
		return native.NewDecoder(t, UsualTone, -100, 100, samples).Hear(x)
	}
	for _, at := range []int{1<<24 - 2048, 1<<31 - 2048} {
		check.Each(t, at, func(t *testing.T) {
			text := after(t, at)
			check.Equal(t, text, after(t, 1<<20))
			reads(t, Chat(6, 70), text, 4)
		})
	}
}

// afterKeying is what is printed when x begins with 3 s of noise and then we send, with so many gaps of so many ms in which the receiver is on.
func afterKeying(t *testing.T, x []float64, gaps, ms int) string {
	t.Helper()
	return native.NewDecoder(t, UsualTone, -100, 100, 0).Again(x, 3*perSecond, gaps, 12*ms)
}

// Half silence in what the noise is measured by made letters of it, up to three times out of four.
func TestNoiseIsStillNoiseAfterOurOwnKeying(t *testing.T) {
	for _, ms := range []int{100, 200, 400, 750} {
		check.Each(t, ms, func(t *testing.T) {
			for n := range 60 {
				check.Equal(t, afterKeying(t, Noises(9*perSecond, 1, n), 3, ms), "", "seed %d", n)
			}
		})
	}
}

func TestAnAnswerThatComesAtOnce(t *testing.T) {
	t.Parallel()
	for n := range 20 {
		x := by(float64(16+n%12), seed(n), offset(float64(8*n-80)), between(3.05, 1.5)).Send("K4SWL UR 5NN")
		check.Equal(t, trimmed(afterKeying(t, WithNoise(x, 6, n), 0, 0)), "K4SWL UR 5NN", fmt.Sprint("seed ", n))
	}
}
