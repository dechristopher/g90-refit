package decoder

import (
	"math"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/native"
)

// CW Auto Tune: how the main unit finds the station, on simulated bands. An answer comes every 32 ms.

func search(t *testing.T, x []float64, low, high float64) []native.Found {
	t.Helper()
	return native.Search(t, UsualTone, low, high, x)
}

// scene is a band with a station on it. The station changes its speed with the seed if it has none.
type scene struct {
	fist      Fist
	snr       float64
	low, high float64 // of the filter; -250 and 250 if they are 0
	seeds     int     // 6 if it is 0
	others    func(samples, seed int) []float64
}

// right is how often the answer is within 5 Hz of the station, from 1.5 s after it began to send.
func right(t *testing.T, s scene) float64 {
	t.Helper()
	if s.low == 0 {
		s.low, s.high = -250, 250
	}
	if s.seeds == 0 {
		s.seeds = 6
	}
	good, all, any := 0, 0, s.fist.WPM == 0
	for n := range s.seeds {
		f := s.fist
		f.Seed, f.Lead = n, 1
		if any {
			f.WPM = float64(14 + 4*n)
		}
		x := f.Send(Chat(n, 40))
		if s.others != nil {
			x = Together(x, s.others(len(x), n))
		}
		found := search(t, WithNoise(x, s.snr, n), s.low, s.high)
		for _, one := range found[78 : len(found)-64] {
			all++
			if one.Station && math.Abs(float64(one.Hz)-f.Offset) <= 5 {
				good++
			}
		}
	}
	return float64(good) / float64(all)
}

func isRight(t *testing.T, least float64, s scene) {
	t.Helper()
	got := right(t, s)
	check.That(t, got >= least, "it is right in %.1f %% of the time", 100*got)
}

func TestItFindsAStation(t *testing.T) {
	for name, c := range map[string]struct {
		least float64
		scene
	}{
		"on the tone": {1, scene{fist: by(0), snr: 20}}, "37 above": {1, scene{fist: by(0, offset(37)), snr: 20}},
		"240 below": {1, scene{fist: by(0, offset(-240)), snr: 10}},
		"495 above": {1, scene{fist: by(0, offset(495)), snr: 20, low: -650, high: 900}},
		"450 below": {1, scene{fist: by(0, offset(-450)), snr: 20, low: -650, high: 900}},
		"5 dB":      {1, scene{fist: by(0, offset(-160)), snr: 5}},
		"0 dB":      {0.99, scene{fist: by(0, offset(-160)), snr: 0}},
		"-3 dB":     {0.95, scene{fist: by(0, offset(120)), snr: -3}},
		"slow":      {1, scene{fist: by(8, offset(90)), snr: 5, seeds: 3}},
		"fast":      {1, scene{fist: by(40, offset(90)), snr: 5}},
		"fading":    {0.9, scene{fist: by(0, offset(90), func(f *Fist) { f.Fading = 20 }), snr: 10}},
		"by hand":   {0.99, scene{fist: by(0, offset(60), func(f *Fist) { f.Uneven = 0.15 }), snr: 10}},
	} {
		check.Each(t, name, func(t *testing.T) { isRight(t, c.least, c.scene) })
	}
}

func steady(hz, level float64, samples int) []float64 {
	return carrier(UsualTone+hz, level, samples/perSecond+1)[:samples]
}

// beside is another station.
func beside(hz, level float64) func(int, int) []float64 {
	return func(_, n int) []float64 { return Loud(by(20, seed(n+9), offset(hz)).Send(Chat(n+50, 60)), level) }
}

func TestItPrefersWhatIsMeant(t *testing.T) {
	for name, c := range map[string]struct {
		least  float64
		others func(samples, seed int) []float64
	}{
		"carrier":      {0.99, func(samples, _ int) []float64 { return steady(150, 10, samples) }}, // 20 and 40 dB louder
		"loud carrier": {0.99, func(samples, _ int) []float64 { return steady(-140, 100, samples) }},
		"another":      {0.95, beside(-200, 1)}, // as loud, but further away
		"outside":      {0.99, beside(300, 3)},  // louder, but the filter keeps it out
		"loud outside": {0.99, beside(300, 30)},
	} {
		check.Each(t, name, func(t *testing.T) { isRight(t, c.least, scene{fist: by(0, offset(50)), snr: 15, others: c.others}) })
	}
}

func TestMuchLouderWinsOverNear(t *testing.T) {
	t.Parallel()
	isRight(t, 0.99, scene{fist: by(0, offset(-200)), snr: 15, others: beside(20, 0.1)})
}

func TestOnlyNoiseIsNothing(t *testing.T) {
	t.Parallel()
	for n := range 5 {
		found := search(t, WithNoise(make([]float64, 60*perSecond), 0, n), -500, 500)
		for i, one := range found {
			check.That(t, !one.Station && (i < 25 || !one.NotYet), "seed %d, answer %d: %+v", n, i, one)
		}
	}
	for _, one := range search(t, make([]float64, 10*perSecond), -250, 250) {
		check.That(t, !one.Station, "it finds something in silence")
	}
}

func TestACarrierOnItsOwnIsBetterThanNothing(t *testing.T) {
	t.Parallel()
	for _, one := range search(t, WithNoise(steady(77, 1, 20*perSecond), 5, 1), -250, 250)[25:] {
		check.That(t, one.Station && one.Hz >= 75 && one.Hz <= 79, "%+v", one)
	}
}

func TestStaticCrashesDoNotMoveIt(t *testing.T) {
	t.Parallel()
	crashes := func(samples, seed int) []float64 {
		r, x := emu.Rand(seed), make([]float64, samples)
		for range samples / perSecond {
			crash(x, r.IntN(samples-600), 600, 30, Noises(600, 1, r.IntN(1<<30)))
		}
		return x
	}
	isRight(t, 0.9, scene{fist: by(0, offset(100)), snr: 15, others: crashes})
}

func TestOnlyRatiosMatterForItToo(t *testing.T) {
	for _, scale := range []float64{1e-6, 1e3} {
		check.Each(t, scale, func(t *testing.T) {
			x := WithNoise(by(22, offset(-70)).Send(Chat(2, 30)), 10, 1)
			a, b := search(t, Loud(x, scale), -250, 250)[78:], search(t, x, -250, 250)[78:]
			for n := range a {
				check.That(t, a[n].Station && b[n].Station, "there is a station")
				check.Near(t, float64(a[n].Hz), float64(b[n].Hz), 1) // rounding
			}
		})
	}
}
