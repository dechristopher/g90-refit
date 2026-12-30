// Package transmitter tests all that is about sending with the voice, and the power in every mode.
package transmitter

import (
	"fmt"
	"math"
	"math/cmplx"
	"slices"
	"sync"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/native"
)

// The limiter that looks ahead, for SSB: its core alone, with many amplifiers.

const (
	full  = 0.75     // what a CW carrier has: the envelope stays at or below it
	most  = 0.971348 // of stock's gain at 0 dB
	ahead = 96       // samples, 2 ms
	sec   = Rate
)

// voices are five of them, each 5 s with two pauses. Their loudest is 0.3. Some things only hold for most of them.
var voices = sync.OnceValue(func() (out [][]complex128) {
	for seed := 1; seed <= 5; seed++ {
		out = append(out, Louder(VoiceOf(seed, 5, Pause{1.2, 2}, Pause{3.1, 3.9}), 0.3))
	}
	return out
})

func speech() []complex128 { return voices()[0] }

func newLoop(t *testing.T, a native.Amplifier) *native.Loop {
	l := native.NewLoop(t, a)
	l.Send(make([]complex128, Block))
	return l
}

func limited(t *testing.T, z []complex128, push float64) []complex128 {
	return newLoop(t, native.Good).Limit(z, push, 100)
}

// loud is what one hears as the loudness of speech: nearly the largest of the envelope.
func loud(z []complex128) float64 { return Percentile(Abs(z), 99) }

func TestTheEnvelopeNeverGoesOver(t *testing.T) {
	for _, c := range []struct{ push, room, size float64 }{{2.5, 1, 0.3}, {2.5, 8, 0.3}, {1, 30, 0.9}, {2.5, 100, 0.01}, {2.5, 1, 1.4}, {2.5, 3, 0}} {
		check.Each(t, c, func(t *testing.T) {
			r, z := emu.Rand(3), Louder(speech(), c.size/0.3)
			for n := 70000; n < 70010; n++ { // a knock on the microphone
				z[n] += complex(5*c.size, 0)
			}
			for n := 90000; n < 96400; n++ {
				z[n] = White(r, c.size)
			}
			y, phase := newLoop(t, native.Good).Limit(z, c.push, c.room), 0.0
			for n, v := range y {
				late := complex128(0)
				if n >= ahead {
					late = z[n-ahead]
				}
				check.That(t, cmplx.Abs(v) <= full*(1+1e-6), "sample %d is %g", n, cmplx.Abs(v))
				check.That(t, cmplx.Abs(v) <= cmplx.Abs(late)*c.room*(1+1e-5)+1e-9, "sample %d is %g, after %g", n, cmplx.Abs(v), cmplx.Abs(late))
				if cmplx.Abs(late) > 1e-3*c.size {
					phase = max(phase, math.Abs(imag(v/late)))
				}
			}
			check.That(t, phase < 1e-4*c.room, "it is more than a gain: %g", phase)
		})
	}
}

// noisy is with noise of 3 kHz from a room with a fan, this many dB below the peaks of the speech.
func noisy(z []complex128, below float64) []complex128 {
	size, r := 1, emu.Rand(5)
	for size < len(z) {
		size *= 2
	}
	n := make([]complex128, size)
	for i := range n {
		if math.Abs(HzOf(i, size)-1500) <= 1300 {
			n[i] = White(r, 1)
		}
	}
	n = FFT(n)[:len(z)]
	factor, out := complex(0.3*math.Pow(10, -below/20)/loud(n), 0), slices.Clone(z)
	for i := range out {
		out[i] += n[i] * factor
	}
	return out
}

// words are some seconds without the pauses.
func words(more int) []complex128 {
	return slices.Concat(speech()[:sec], slices.Repeat(speech()[2*sec:3*sec], more))
}

func TestALongPauseDoesNotBringUpTheNoise(t *testing.T) {
	for _, below := range []float64{40, 30, 24, 18, 14} {
		check.Each(t, below, func(t *testing.T) {
			z := noisy(slices.Concat(speech()[:sec], make([]complex128, 6*sec), speech()[2*sec:3*sec]), below)
			y := limited(t, z, 2.5)
			gain := Map([]int{62400, 180000, 300000}, func(at int) float64 {
				return math.Sqrt(Power(y[at+ahead:at+24000+ahead]) / Power(z[at:at+24000]))
			})
			check.That(t, gain[0] > 2 && max(gain[1], gain[2])/gain[0] < 1.1, "the gain is %v", gain)
		})
	}
}

// A fan that starts in a pause comes up with the first one, but by the next pause the limiter has to know it.
func TestAFanThatStartsLaterIsNoiseToo(t *testing.T) {
	word, pause := speech()[:sec], make([]complex128, 6*sec)
	all := slices.Concat(word, pause, word, pause)
	z := noisy(all, 60)
	copy(z[2*sec:], noisy(all, 26)[2*sec:])
	y := limited(t, z, 2.5)
	gain := Map([]int{8, 10, 12}, func(second int) float64 {
		return math.Sqrt(Power(y[second*sec+ahead:(second+1)*sec+ahead]) / Power(z[second*sec:(second+1)*sec]))
	})
	check.That(t, max(gain[1], gain[2])/gain[0] < 1.1, "the gain is %v", gain)
}

func TestAKnockOnTheMicrophoneIsForgotten(t *testing.T) {
	for _, c := range []struct {
		knock   float64
		seconds int
	}{{3, 4}, {10, 7}, {100, 18}} {
		check.Each(t, c, func(t *testing.T) {
			z := noisy(words(c.seconds+2), 35)
			copy(z[60000:], Louder(z[60000:60480], c.knock))
			y := limited(t, z, 2.5)
			before, after := loud(y[:sec]), loud(y[len(y)-2*sec:])
			check.That(t, before > 0.6 && after > 0.93*before, "%g, then %g", before, after)
		})
	}
}

func TestAQuieterVoiceAndAQuieterComputerComeUpAgain(t *testing.T) {
	tone := make([]complex128, 12*sec)
	for n := range tone {
		tone[n] = cmplx.Rect(0.3, 2*math.Pi*1500*float64(n)/Rate)
	}
	for n, c := range []struct {
		z          []complex128
		push, size float64
	}{{noisy(words(11), 35), 2.5, 0.2}, {tone, 1, 0.3}, {tone, 1, 0.03}} {
		check.Each(t, n, func(t *testing.T) {
			z := slices.Clone(c.z)
			clear(z[3*sec : 149600]) // over to the other station, and back
			copy(z[149600:], Louder(z[149600:], c.size))
			y := limited(t, z, c.push)
			before, after := loud(y[:3*sec]), loud(y[len(y)-2*sec:])
			check.That(t, after > 0.9*before, "%g, then %g", before, after)
		})
	}
}

func TestWhatIsSmallEnoughGoesThroughUnchanged(t *testing.T) {
	z := Louder(speech(), 0.7/0.3)
	y := newLoop(t, native.Good).Limit(z, 10, 1)
	for n := 3200; n < len(z)-ahead; n++ {
		check.That(t, cmplx.Abs(y[n+ahead]-z[n]) < 1e-6, "sample %d is %v, not %v", n, y[n+ahead], z[n])
	}
}

// amplifiers are some: W, W for full scale, W at the end, and the ms in which the sensor falls and rises.
var amplifiers = Map([][5]float64{
	{20, 1500, 30, 1, 0}, {20, 4000, 30, 1, 0}, {20, 4000, 60, 0.3, 0}, {20, 10000, 40, 5, 0}, {20, 4000, 30, 20, 0}, {20, 4000, 40, 5, 0.5},
	{10, 4000, 30, 1, 0}, {5, 4000, 30, 1, 0}, {1, 4000, 30, 5, 0}, {10, 1000, 25, 1, 0},
}, func(a [5]float64) native.Amplifier {
	return native.Amplifier{Watts: a[0], SmallSignal: a[1], EndsAt: a[2], Decay: a[3], Attack: a[4]}
})

const perSecond = Rate / Block // blocks

func TestThePowerIsRightAndTheGainKeepsStill(t *testing.T) {
	for _, a := range amplifiers {
		check.Each(t, fmt.Sprint(a), func(t *testing.T) {
			ours, stock := native.NewLoop(t, a), native.NewLoop(t, a).Stock()
			y, gain, power := ours.Send(speech())
			_, gain0, power0 := stock.Send(speech())
			top := func(p []float64) float64 { return Percentile(p[sec:], 99.8) }
			limit := 1.3*a.Watts + 0.7
			if a.Attack != 0 { // such a sensor shows too little, also to stock
				limit = 0.92 * top(power0)
			}
			check.That(t, top(power) > 0.75*a.Watts && top(power) < limit, "%g W, and at most %g", top(power), limit)
			check.That(t, Spread(gain[perSecond:]) < 2.5, "the gain moves by %g dB", Spread(gain[perSecond:]))
			check.That(t, Most(gain0[perSecond:]) > -0.5, "stock is at its maximum in every pause, and not at %g", Most(gain0[perSecond:]))
			check.Equal(t, Spread(gain[1.3*perSecond:2*perSecond]), 0, "in a pause")
			mean, mean0 := Mean(power[sec:]), Mean(power0[sec:])
			check.That(t, mean > 0.7*mean0, "it is much less loud: %g W, not %g", mean, mean0)
			for n := ahead; n < len(y); n++ {
				check.That(t, cmplx.Abs(y[n]) <= cmplx.Abs(speech()[n-ahead])*most*1.5, "sample %d is too large", n)
			}
		})
	}
}

// wider is by how many dB more is beside the channel than with stock, for most voices. What is louder may also have more there.
func wider(t *testing.T, a native.Amplifier, louder bool) float64 {
	return Median(Map(voices(), func(z []complex128) float64 {
		side := func(l *native.Loop) (dB, watts float64) {
			y, _, power := l.Send(z)
			return Beside(l.Air(y)[sec:], 3300, 12000), Mean(power[sec:])
		}
		ours, watts := side(native.NewLoop(t, a))
		stock, watts0 := side(native.NewLoop(t, a).Stock())
		if louder {
			stock += max(PowerDB(watts/watts0), 0.3)
		}
		return ours - stock
	}))
}

// Stock is weak after a slow sensor.
func TestTheSignalIsNeverWider(t *testing.T) {
	for _, a := range amplifiers {
		check.Each(t, fmt.Sprint(a), func(t *testing.T) {
			more := wider(t, a, true)
			check.That(t, more < 0, "beside the channel are %g dB more", more)
		})
	}
}

func TestTheSignalIsNarrower(t *testing.T) {
	for _, c := range []struct{ watts, small, better float64 }{{20, 4000, 2}, {5, 4000, 3}, {20, 10000, 3}} {
		check.Each(t, c, func(t *testing.T) {
			a := native.Good
			a.Watts, a.SmallSignal = c.watts, c.small
			better := -wider(t, a, false)
			check.That(t, better > c.better, "it is only %g dB narrower", better)
		})
	}
}

// 20 W are set, and it does not have them.
func TestAWeakAmplifierIsNotDrivenOnAndOn(t *testing.T) {
	for _, end := range []float64{10, 14, 18} {
		check.Each(t, end, func(t *testing.T) {
			a := native.Good
			a.EndsAt = end
			drive := func(l *native.Loop) float64 {
				y, _, _ := l.Send(speech())
				return a.SmallSignal * math.Pow(Most(Abs(y[2*sec:])), 2)
			}
			ours, stock := drive(native.NewLoop(t, a)), drive(native.NewLoop(t, a).Stock())
			check.That(t, ours < 3*end && stock > 4*end, "%g W, and stock %g", ours, stock)
		})
	}
}

func TestANewPowerStartsNearTheRightGain(t *testing.T) {
	l := native.NewLoop(t, native.Good)
	_, gain, _ := l.Send(speech())
	known := gain[len(gain)-1]
	for _, watts := range []float64{5, 20, 10} {
		l.NewPower(watts)
		_, gain, _ = l.Send(speech()[:sec/2])
		check.Near(t, gain[0], known+PowerDB((watts+0.5)/20.5), 4.5, watts, " W")
	}
	_, gain, _ = native.NewLoop(t, native.Good).Send(speech()[:sec/2])
	check.Equal(t, gain[0], -40, "with nothing known")
}

func TestFromNothingItIsThereAfterAWordOrTwo(t *testing.T) {
	_, gain, _ := native.NewLoop(t, native.Good).Send(speech())
	check.Equal(t, gain[0], -40)
	check.Near(t, gain[perSecond/2], gain[len(gain)-1], 3, "after half a second")
}

// twoTones are as steep as PSK31.
func twoTones(level float64, samples int) []complex128 {
	out := make([]complex128, samples)
	for n := range out {
		out[n] = cmplx.Rect(level, 2*math.Pi*1400*float64(n)/Rate) + cmplx.Rect(level, 2*math.Pi*1431.25*float64(n)/Rate)
	}
	return out
}

// Nothing is added in the digital modes: the leveller alone keeps such a signal below the limiter, and stands still from beat to beat.
func TestTwoTonesFromAComputerStayTwoTones(t *testing.T) {
	a := native.Good
	a.EndsAt = 1e6
	y, _, _ := native.NewLoop(t, a).Push(1).Send(twoTones(0.2, 4*sec))
	y = y[2*sec:]
	others := SpectrumOf(y, Blackman(len(y))).Share(func(hz float64) bool { return min(math.Abs(hz-1400), math.Abs(hz-1431.25)) >= 5 })
	check.That(t, others < -60, "all else has %g dB", others)
}
