package pictures

import (
	"encoding/json"
	"math"
	"math/cmplx"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
)

// What the charts on the page of the flasher show: both firmwares do the same, in an emulator with the same amplifier.

// Measured are numbers of stock and of Refit.
type Measured struct {
	Dits  Dits              `json:"dits"`
	Voice map[string]Voices `json:"voice"` // by the power that is set, in W
}

// Dits are the first eight after a change of the power, at 20 W and 20 WPM: the power in W, every so many ms.
type Dits struct {
	Step  float64   `json:"step"`
	Stock []float64 `json:"stock"`
	Refit []float64 `json:"refit"`
}

// Voices are a voice in USB behind the amplifier: every so many Hz from this one on, counted from the frequency of the radio.
type Voices struct {
	From  int    `json:"from"`
	Step  int    `json:"step"`
	Stock Spoken `json:"stock"`
	Refit Spoken `json:"refit"`
}

// Spoken is its spectrum in dB below the strongest frequency, and the W of its peaks.
type Spoken struct {
	DB    []float64 `json:"db"`
	Peaks float64   `json:"peaks"`
}

const (
	eight      = 8
	blocksEach = 3     // 2 ms
	beside     = 10000 // Hz to both sides
	hzEach     = 100
	seconds    = 5
)

func rounded(v float64, digits int) float64 {
	by := math.Pow10(digits)
	return math.Round(v*by) / by
}

// Measure takes some seconds.
func Measure(t testing.TB) (m Measured) {
	t.Helper()
	m.Dits = Dits{Step: blocksEach * 1000 * Block / Rate, Stock: firstDits(t, Stock), Refit: firstDits(t, "")}
	m.Voice = map[string]Voices{}
	for name, watts := range map[string]int{"20": 20, "5": 5} {
		m.Voice[name] = Voices{From: -beside, Step: hzEach, Stock: voice(t, Stock, watts), Refit: voice(t, "", watts)}
	}
	return m
}

// JSON is the file of it.
func (m Measured) JSON() []byte {
	text, _ := json.Marshal(m) // numbers always work
	return append(text, '\n')
}

func firstDits(t testing.TB, patches Patches) (out []float64) {
	t.Helper()
	s := NewSender(t, RadioView{Patches: patches, Mode: CW})
	watts, _ := s.Keyed(eight, 6, 6)
	for n := 0; n+blocksEach <= len(watts); n += blocksEach {
		out = append(out, rounded(Most(watts[n:n+blocksEach]), 1))
	}
	return out
}

func voice(t testing.TB, patches Patches, watts int) (out Spoken) {
	t.Helper()
	const size = 2048
	s := NewSender(t, RadioView{Patches: patches, Mode: USB, Watts: watts})
	z, _ := s.Talk(Loud(Reals(Voice(seconds)), 0.6), nil)
	z = Map(z[Rate/2:], func(v complex128) complex128 { // stock's control settles first. The amplifier ends at 30 W
		size := cmplx.Abs(v)
		if size == 0 {
			return 0
		}
		return cmplx.Conj(v) * complex(math.Sqrt(s.Watts(size))/size, 0) // I and Q are the other way round in this radio
	})
	out.Peaks = rounded(math.Pow(Most(Abs(z)), 2), 1)
	var sum Spectrum
	for at := 0; at+size <= len(z); at += size / 2 {
		sum = sum.Add(SpectrumOf(z[at:at+size], Blackman(size)))
	}
	for hz := -beside; hz <= beside; hz += hzEach {
		out.DB = append(out.DB, sum.Sum(func(f float64) bool { return math.Abs(f-float64(hz)) <= hzEach/2 }))
	}
	most := Most(out.DB)
	for n, v := range out.DB {
		out.DB[n] = rounded(PowerDB(v/most), 1)
	}
	return out
}
