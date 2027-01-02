package bench

import (
	"math"
	"math/cmplx"
)

// FM for repeaters: what the head asks the main unit for, and what turns a carrier.

// Of the frame from the head. The byte for FM is the memory channel, unless a bit in the one for the power below 1 W says that it is ours.
const (
	AtLess   = 3
	AtFM     = 0x35
	FMIsOurs = 0x80
	WideFM   = 0x40
	Shifted  = 0x80
)

// CTCSS are the usual tones, in Hz. The number of one is its place here, from 1 on.
var CTCSS = []float64{67.0, 69.3, 71.9, 74.4, 77.0, 79.7, 82.5, 85.4, 88.5, 91.5, 94.8, 97.4, 100.0, 103.5, 107.2, 110.9, 114.8, 118.8, 123.0, 127.3,
	131.8, 136.5, 141.3, 146.2, 151.4, 156.7, 159.8, 162.2, 165.5, 167.9, 171.3, 173.8, 177.3, 179.9, 183.5, 186.2, 189.9, 192.8, 196.6, 199.5,
	203.5, 206.5, 210.7, 218.1, 225.7, 229.1, 233.6, 241.8, 250.3, 254.1}

// AskFM is what fm-head sends: the number of a tone, WideFM, Shifted.
func (c Config) AskFM(code int) { c[AtLess], c[AtFM] = c[AtLess]|FMIsOurs, byte(code) }

// Deviation is how far the carrier is from its place, in Hz, from one sample to the next.
func Deviation(z []complex128) []float64 {
	out := make([]float64, len(z)-1)
	for n := range out {
		out[n] = cmplx.Phase(z[n+1]*cmplx.Conj(z[n])) * Rate / 2 / math.Pi
	}
	return out
}

// Modulate is a carrier that so many Hz per sample turn, away Hz from the middle.
func Modulate(level, away float64, deviation []float64) []complex128 {
	out, turn := make([]complex128, len(deviation)), 0.0
	for n, hz := range deviation {
		turn += 2 * math.Pi * (away + hz) / Rate
		out[n] = cmplx.Rect(level, turn)
	}
	return out
}
