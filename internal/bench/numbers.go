package bench

import (
	"math"
	"math/cmplx"
	"slices"
)

// Number is any of these.
type Number interface{ ~int | ~float64 | ~uint16 }

// Mean of some numbers.
func Mean[T Number](x []T) float64 {
	sum := 0.0
	for _, v := range x {
		sum += float64(v)
	}
	return sum / float64(len(x))
}

// Median of some numbers.
func Median[T Number](x []T) float64 {
	s := slices.Sorted(slices.Values(x))
	return (float64(s[(len(s)-1)/2]) + float64(s[len(s)/2])) / 2
}

// ArgMax is where the first of the largest is.
func ArgMax[T Number](x []T) int {
	best := 0
	for n, v := range x {
		if v > x[best] {
			best = n
		}
	}
	return best
}

// Count is how many of them are like this.
func Count[T any](x []T, f func(T) bool) (n int) {
	for _, v := range x {
		if f(v) {
			n++
		}
	}
	return n
}

// Where has the places of those that are like this.
func Where[T any](x []T, f func(T) bool) (at []int) {
	for n, v := range x {
		if f(v) {
			at = append(at, n)
		}
	}
	return at
}

// Map makes something else out of each of them.
func Map[T, U any](x []T, f func(T) U) []U {
	out := make([]U, len(x))
	for n, v := range x {
		out[n] = f(v)
	}
	return out
}

// Farthest is the largest distance between two rows of numbers.
func Farthest(a, b []float64) (most float64) {
	for n := range a {
		most = max(most, math.Abs(a[n]-b[n]))
	}
	return most
}

// Spread is from the smallest to the largest.
func Spread(x []float64) float64 { return slices.Max(x) - slices.Min(x) }

// Peak is the largest, with or without a minus.
func Peak(x []float64) (most float64) {
	for _, v := range x {
		most = max(most, math.Abs(v))
	}
	return most
}

// Silent says whether there is nothing at all.
func Silent(x []float64) bool { return Peak(x) == 0 }

// Pitch of a tone in Hz.
func Pitch(x []float64) float64 {
	const size = 1 << 16
	if len(x) > size {
		panic("a shorter piece is enough")
	}
	in, middle := make([]complex128, size), Mean(x)
	for n, v := range x {
		in[n] = complex((v-middle)*(0.5-0.5*math.Cos(2*math.Pi*float64(n)/float64(len(x)-1))), 0)
	}
	s := Map(FFT(in)[:size/2], cmplx.Abs)
	at := ArgMax(s)
	if at == 0 {
		return 0
	}
	a, b, c := math.Log(s[at-1]), math.Log(s[at]), math.Log(s[at+1]) // the top of a parabola through three of them
	return (float64(at) + (a-c)/(a-2*b+c)/2) * Rate / size
}

// DB of a level.
func DB(level float64) float64 { return 20 * math.Log10(level) }

// FFT of a number of samples that is a power of two. The first is 0 Hz.
func FFT(x []complex128) []complex128 {
	n := len(x)
	if n&(n-1) != 0 {
		panic("FFT needs a power of two")
	}
	out, shift := make([]complex128, n), 0
	for 1<<shift < n {
		shift++
	}
	for i := range x { // in the order of the turned bits
		j := 0
		for b := range shift {
			j |= i >> b & 1 << (shift - 1 - b)
		}
		out[j] = x[i]
	}
	for size := 2; size <= n; size *= 2 {
		turn := make([]complex128, size/2)
		for k := range turn {
			turn[k] = cmplx.Rect(1, -2*math.Pi*float64(k)/float64(size))
		}
		for at := 0; at < n; at += size {
			for k, w := range turn {
				a, b := out[at+k], out[at+k+size/2]*w
				out[at+k], out[at+k+size/2] = a+b, a-b
			}
		}
	}
	return out
}

// Percentile is the value below which so many percent of them are, on a straight line between two of them.
func Percentile(x []float64, percent float64) float64 {
	s := slices.Sorted(slices.Values(x))
	at := percent / 100 * float64(len(s)-1)
	n := int(at)
	if n+1 >= len(s) {
		return s[len(s)-1]
	}
	return s[n] + (at-float64(n))*(s[n+1]-s[n])
}

// Abs are the sizes of these.
func Abs(z []complex128) []float64 { return Map(z, cmplx.Abs) }

// Least and Most are of some numbers.
func Least(x []float64) float64 { return slices.Min(x) }
func Most(x []float64) float64  { return slices.Max(x) }

// Power is the mean square.
func Power(z []complex128) (sum float64) {
	for _, v := range z {
		sum += real(v)*real(v) + imag(v)*imag(v)
	}
	return sum / float64(len(z))
}

// Mono is Power of samples that are not complex.
func Mono(x []float64) (sum float64) {
	for _, v := range x {
		sum += v * v
	}
	return sum / float64(len(x))
}

// PowerDB is 10 log10.
func PowerDB(ratio float64) float64 { return 10 * math.Log10(ratio) }

// Steps are the differences from each number to the next.
func Steps(x []float64) []float64 {
	out := make([]float64, max(len(x)-1, 0))
	for n := range out {
		out[n] = x[n+1] - x[n]
	}
	return out
}

// Hann and Blackman are windows of so many samples.
func Hann(size int) []float64 { return window(size, 0.5, 0.5, 0) }
func Blackman(size int) []float64 {
	return window(size, 0.42, 0.5, 0.08)
}

func window(size int, a, b, c float64) []float64 {
	out := make([]float64, size)
	for n := range out {
		at := 2 * math.Pi * float64(n) / float64(size-1)
		out[n] = a - b*math.Cos(at) + c*math.Cos(2*at)
	}
	return out
}

// Smooth is every sample with those around it, by this shape. Its sum is made 1. The result is as long as x.
func Smooth(x, shape []float64) []float64 {
	sum, half := 0.0, (len(shape)-1)/2
	for _, v := range shape {
		sum += v
	}
	out := make([]float64, len(x))
	if len(shape) == 0 || slices.Min(shape) == slices.Max(shape) { // the same, and much faster
		total := make([]float64, len(x)+1)
		for n, v := range x {
			total[n+1] = total[n] + v
		}
		for n := range out {
			out[n] = (total[min(n+half+1, len(x))] - total[max(n+half+1-len(shape), 0)]) / float64(len(shape))
		}
		return out
	}
	for n, v := range x {
		if v == 0 {
			continue
		}
		for k, s := range shape {
			if at := n + k - half; at >= 0 && at < len(out) {
				out[at] += v * s / sum
			}
		}
	}
	return out
}

// Even is a shape for Smooth.
func Even(size int) []float64 { return slices.Repeat([]float64{1}, size) }

// Spectrum has the power of each frequency, from 0 Hz up and then from -Rate/2 to 0.
type Spectrum []float64

// SpectrumOf is that of z, seen through this window, or all of it as it is without one. There are zeros behind it.
func SpectrumOf(z []complex128, window []float64) Spectrum {
	size := 1
	for size < len(z) {
		size *= 2
	}
	in := make([]complex128, size)
	copy(in, z)
	for n, w := range window {
		in[n] *= complex(w, 0)
	}
	return Map(FFT(in), func(v complex128) float64 { return real(v)*real(v) + imag(v)*imag(v) })
}

// HzOf is the frequency of number n of so many.
func HzOf(n, size int) float64 {
	if n >= size/2 {
		n -= size
	}
	return float64(n) * Rate / float64(size)
}

// At is the frequency of number n in Hz.
func (s Spectrum) At(n int) float64 { return HzOf(n, len(s)) }

// Add is for a mean of several.
func (s Spectrum) Add(other Spectrum) Spectrum {
	if s == nil {
		return other
	}
	for n, v := range other {
		s[n] += v
	}
	return s
}

// Sum is the power of all frequencies for which this is so.
func (s Spectrum) Sum(is func(hz float64) bool) (sum float64) {
	for n, v := range s {
		if is(s.At(n)) {
			sum += v
		}
	}
	return sum
}

// Share is that of all power, in dB.
func (s Spectrum) Share(is func(hz float64) bool) float64 {
	return PowerDB(s.Sum(is) / s.Sum(func(float64) bool { return true }))
}

// Top is the strongest frequency.
func (s Spectrum) Top() float64 { return s.At(ArgMax(s)) }

// Real is x without an imaginary part.
func Real(x []float64) []complex128 {
	return Map(x, func(v float64) complex128 { return complex(v, 0) })
}
