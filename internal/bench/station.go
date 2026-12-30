package bench

import (
	"math"
	"math/rand/v2"
	"strings"

	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/native"
)

// Stations in CW, as a receiver hears them, by all kinds of operators.

// Fist is how somebody sends.
type Fist struct {
	WPM     float64
	Seed    int     // of all that is random
	Uneven  float64 // relative spread of the lengths
	Weight  float64 // dits added to marks and taken from gaps
	Spread  float64 // of the gaps between letters and words
	Offset  float64 // Hz above the tone
	Drift   float64 // Hz a second
	Fading  float64 // dB, five seconds from one peak to the next
	Lead    float64 // s of silence before it, and after it
	Tail    float64
	Tone    float64 // Hz
	Rate    int     // samples a second
	Special string  // the code of "*"
}

// UsualTone is where one hears a station.
const UsualTone = 700

// Machine sends without any faults.
func Machine(wpm float64) Fist {
	return Fist{WPM: wpm, Seed: 1, Spread: 1, Lead: 1.5, Tail: 2, Tone: UsualTone, Rate: native.DecoderRate}
}

type keyFor struct {
	down    bool
	seconds float64
}

func (f Fist) keys(text string, random *rand.Rand) (out []keyFor) {
	dit := 1.2 / f.WPM
	length := func(dits float64) float64 { return dits * math.Exp(random.NormFloat64()*f.Uneven) }
	up := func(dits float64) { out = append(out, keyFor{false, dits * dit}) }
	for word := range strings.FieldsSeq(text) {
		if out != nil {
			up(length(7 * f.Spread))
		}
		for i, c := range []byte(word) {
			if i > 0 {
				up(length(3 * f.Spread))
			}
			code, ok := AllCodes[c]
			if c == '*' {
				code, ok = f.Special, true
			}
			if !ok {
				panic("nobody can send " + word)
			}
			for k, e := range code {
				if k > 0 {
					up(max(0.2, length(1)-f.Weight))
				}
				out = append(out, keyFor{true, (length(map[rune]float64{'.': 1, '-': 3}[e]) + f.Weight) * dit})
			}
		}
	}
	return out
}

// Keying is 1 with the key down, with soft edges.
func (f Fist) Keying(text string) []float64 {
	keys, all, rate := f.keys(text, emu.Rand(f.Seed)), f.Lead+f.Tail, float64(f.Rate)
	for _, k := range keys {
		all += k.seconds
	}
	x, at := make([]float64, int(rate*all)), f.Lead
	for _, k := range keys {
		if k.down {
			for n := int(at * rate); n < min(int((at+k.seconds)*rate), len(x)); n++ {
				x[n] = 1
			}
		}
		at += k.seconds
	}
	return Smooth(x, Hann(f.Rate/200+2))
}

// Send is the sound of it. The loudest is 1.
func (f Fist) Send(text string) []float64 {
	x := f.Keying(text)
	for n := range x {
		t := float64(n) / float64(f.Rate)
		level := math.Pow(10, -f.Fading/40*(1-math.Cos(2*math.Pi*0.2*t+float64(f.Seed))))
		x[n] *= level * math.Cos(2*math.Pi*((f.Tone+f.Offset)*t+f.Drift*t*t/2)+float64(f.Seed))
	}
	return x
}

// NoiseFor is the level of noise at so many samples a second, for a station of level 1 that is so many dB above it in 500 Hz.
func NoiseFor(rate int, snr float64) float64 {
	return math.Sqrt(float64(rate)/2/500/2) * math.Pow(10, -snr/20)
}

// Noises are samples of noise at this level.
func Noises(samples int, level float64, seed int) []float64 {
	random, out := emu.Rand(seed), make([]float64, samples)
	for n := range out {
		out[n] = random.NormFloat64() * level
	}
	return out
}

// WithNoise is x for the decoder, a mark so many dB above the noise in 500 Hz.
func WithNoise(x []float64, snr float64, seed int) []float64 {
	return Together(x, Noises(len(x), NoiseFor(native.DecoderRate, snr), seed+1000))
}

// Together is the sum of them, as long as the first one.
func Together(x []float64, others ...[]float64) []float64 {
	out := append([]float64(nil), x...)
	for _, y := range others {
		for n := range min(len(x), len(y)) {
			out[n] += y[n]
		}
	}
	return out
}

var usualWords = strings.Fields(`CQ DE TEST QRZ TU 73 5NN UR RST 599 NAME IS QTH ANT RIG WX FB OM TNX ES PSE K BK R THE AND WE ARE HOT COLD TEXAS
	OHIO MAINE`)

// Chat is what people send: usual words, and callsigns that do not have to exist.
func Chat(seed, letters int) string {
	r, text := emu.Rand(seed), ""
	of := func(what string) string { return string(what[r.IntN(len(what))]) }
	for len(text) < letters {
		call := []string{"K", "W", "N", "VE", "DL", "JA", "OH"}[r.IntN(7)] + of("0123456789")
		for range 3 {
			call += of("ABCDEFGHIJKLMNOPQRSTUVWXYZ")
		}
		if r.Float64() < 0.35 {
			text += call + " "
		} else {
			text += usualWords[r.IntN(len(usualWords))] + " "
		}
	}
	return strings.TrimSpace(text)
}

// Errors are how many characters one has to change, add or remove to make what was sent of what was printed. Spaces count; those at the ends do not.
func Errors(sent, printed string) int {
	a, b := strings.TrimSpace(sent), strings.TrimSpace(printed)
	row := make([]int, len(b)+1)
	for n := range row {
		row[n] = n
	}
	for i := range len(a) {
		last := row
		row = []int{i + 1}
		for j := range len(b) {
			row = append(row, min(last[j+1]+1, row[j]+1, last[j]+b2i(a[i] != b[j])))
		}
	}
	return row[len(b)]
}

// Analytic has only the positive frequencies of x: I and Q of it.
func Analytic(x []float64) []complex128 {
	size := 1
	for size < len(x) {
		size *= 2
	}
	z := make([]complex128, size)
	copy(z, Real(x))
	z = FFT(z)
	for n := range z {
		switch {
		case n == 0 || n >= size/2:
			z[n] = 0
		default:
			z[n] *= 2
		}
	}
	// and back: the inverse is the transform with everything turned round
	z = FFT(z)
	out := make([]complex128, len(x))
	for n := range out {
		out[n] = z[(size-n)%size] / complex(float64(size), 0)
	}
	return out
}
