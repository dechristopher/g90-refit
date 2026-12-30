// Package audio has the tests of what one hears: digital noise reduction, automatic notch, peak filter and notch.
package audio

import (
	"math"
	"math/cmplx"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/emu"
)

const (
	extra   = 0x37 // of the settings: what our patches switch on
	whistle = 0x40 // in it: the automatic notch
	frame   = 0x20007604
	modeAt  = Settings + AtMode
)

// reduction is noise reduction from 1 to 3 in the byte for it.
func reduction(n int) int { return n << 4 }

// Views of the filter.
var (
	inWide   = RadioView{Mode: USB, Low: 4, High: 54}
	inNarrow = RadioView{Mode: CW, Low: 9, High: 19}
)

func in(view RadioView, mode int) RadioView { view.Mode = ModeOf(mode); return view }

// put switches things on and off in the main unit.
func put(r *Radio, bits int) { r.Config[extra] = byte(bits) }

// signal is these samples from now on, over and over, or nothing.
func signal(r *Radio, z []complex128) {
	r.Band = nil
	if start := r.At; z != nil {
		r.Band = func(n int) complex128 { return z[(n-start)%len(z)] }
	}
}

// listen is the sound of so many seconds.
func listen(r *Radio, seconds float64, z []complex128, stations ...Station) []float64 {
	r.T.Helper()
	signal(r, z)
	r.Stations = stations
	r.Clear()
	r.Passes(int(math.Round(100 * seconds)))
	return heard(r.Log)
}

func heard(rows []Row) []float64 {
	out := make([]float64, 0, Block*len(rows))
	for _, row := range rows {
		out = append(out, row.Speaker...)
	}
	return out
}

// samples in so many seconds.
func samples(seconds float64) int { return int(seconds * Rate) }

// after leaves out so many seconds.
func after(x []float64, seconds float64) []float64 { return x[samples(seconds):] }

// last are the last seconds of it.
func last(x []float64, seconds float64) []float64 { return x[len(x)-samples(seconds):] }

// db is the level of a sound.
func db(x []float64) float64 { return DB(math.Sqrt(Mono(x)) + 1e-12) }

// levels are those of pieces of this size, one every so many samples.
func levels(x []float64, size, every int) (out []float64) {
	for at := 0; at+size < len(x); at += every {
		out = append(out, db(x[at:at+size]))
	}
	return out
}

// tone is the level of one tone in dB. With that window there is nothing in it of those beside it.
func tone(x []float64, hz float64) float64 {
	var sum complex128
	window, all := Blackman(len(x)), 0.0
	for n, w := range window {
		sum += cmplx.Rect(w*x[n], -2*math.Pi*hz*float64(n)/Rate)
		all += w
	}
	return DB(cmplx.Abs(sum)*math.Sqrt2/all + 1e-12)
}

func same(a, b []float64) bool { return len(a) == len(b) && Farthest(a, b) == 0 }

// speech is something like that, as the antenna gets it in USB: a pitch that is never still, its overtones, and syllables.
func speech(seconds float64, seed int, pitch, level float64) []complex128 {
	r, z := emu.Rand(seed), make([]complex128, samples(seconds))
	first := 3
	if pitch > 200 {
		first = 1
	}
	starts := make([]float64, int(2600/pitch))
	for k := range starts {
		starts[k] = r.Float64()
	}
	turn := 0.0
	for n := range z {
		t := 2 * math.Pi * float64(n) / Rate
		now := pitch * (1 + 0.144*math.Sin(0.7*t) + 0.072*math.Sin(2.3*t+1))
		turn += now / Rate
		for k := first; k < len(starts); k++ {
			hz := float64(k) * now
			strength := math.Exp(-math.Pow((hz-600-250*math.Sin(1.1*t))/350, 2)) + 0.4*math.Exp(-math.Pow((hz-1700)/400, 2))
			z[n] += cmplx.Rect(strength, -2*math.Pi*(float64(k)*turn+starts[k]))
		}
		z[n] *= complex(min(max(2*math.Sin(3.1*t)+0.6, 0), 1), 0)
	}
	return Louder(z, level/math.Sqrt(Power(z)))
}

// calling is CQ over and over: 1 while the key is down, with soft edges.
func calling(wpm, seconds float64) []float64 {
	const cq = "11101011101000111011101011100000000"
	key := make([]float64, samples(seconds))
	for n := range key {
		key[n] = float64(cq[int(float64(n)/Rate/(1.2/wpm))%len(cq)] - '0')
	}
	return Smooth(key, Hann(481))
}

// at is a carrier so many Hz above the center, as strong as this says.
func at(hz float64, strength []float64, level float64) []complex128 {
	z := make([]complex128, len(strength))
	for n, v := range strength {
		z[n] = cmplx.Rect(v*level, -2*math.Pi*hz*float64(n)/Rate)
	}
	return z
}

// hiss is noise of this level.
func hiss(seconds float64, level float64) []complex128 {
	r, z := emu.Rand(5), make([]complex128, samples(seconds))
	for n := range z {
		z[n] = White(r, level)
	}
	return z
}

// in500 is the level of a carrier so many dB above the noise in 500 Hz.
func in500(snr float64) float64 {
	return QuietBand * math.Sqrt(500.0/Rate*2) * math.Pow(10, snr/20)
}

// toMain is the byte that goes to the main unit.
func toMain(d *Knob) int {
	d.T.Helper()
	d.Write(frame, d.Config())
	d.Call("before_crc")
	return d.Byte(frame + extra)
}
