package native

/*
#include <stdlib.h>
static void *start(void *f, float tone, float from, float to, unsigned at) { return ((void *(*)(float, float, float, unsigned))f)(tone, from, to, at); }
static void hear(void *f, void *s, const float *x, int n, char *out) { ((void (*)(void *, const float *, int, char *))f)(s, x, n, out); }
static int only_filter(void *f, void *s, const float *x, int n, float *out) { return ((int (*)(void *, const float *, int, float *))f)(s, x, n, out); }
static void again(void *f, void *s, const float *x, int before, int gaps, int gap, int n, char *out)
{
    ((void (*)(void *, const float *, int, int, int, int, char *))f)(s, x, before, gaps, gap, n, out);
}
static void search(void *f, float tone, float from, float to, const float *x, int n, int *out)
{
    ((void (*)(float, float, float, const float *, int, int *))f)(tone, from, to, x, n, out);
}
*/
import "C"

import (
	"runtime"
	"sync"
	"testing"
	"unsafe"
)

var decoder = sync.OnceValues(func() (*library, error) { return load("decoder") })

// DecoderRate is that of the samples that the decoder gets, in Hz.
const DecoderRate = 12000

// Decoder is that of decoder-main.
type Decoder struct {
	lib   *library
	state unsafe.Pointer
}

// NewDecoder listens around a tone, from low to high Hz beside it. at: as if it had been on for so many samples.
func NewDecoder(t testing.TB, tone, low, high float64, at int) *Decoder {
	t.Helper()
	d := &Decoder{lib: must(t, decoder)}
	d.state = C.start(d.lib.function("start"), C.float(tone), C.float(low), C.float(high), C.uint(at))
	runtime.AddCleanup(d, func(p unsafe.Pointer) { C.free(p) }, d.state)
	return d
}

func singles(x []float64) []C.float {
	out := make([]C.float, len(x)+1) // so that there is a first one
	for n, v := range x {
		out[n] = C.float(v)
	}
	return out
}

func text(out []C.char) string { return C.GoString(&out[0]) }

// Hear is what it prints.
func (d *Decoder) Hear(audio []float64) string {
	x, out := singles(audio), make([]C.char, 1000+len(audio)/100)
	C.hear(d.lib.function("hear"), d.state, &x[0], C.int(len(audio)), &out[0])
	runtime.KeepAlive(d)
	return text(out)
}

// Filtered is what comes out of its two filters: 500 samples a second.
func (d *Decoder) Filtered(audio []float64) []complex128 {
	x, out := singles(audio), make([]C.float, 2*(len(audio)/24+1))
	n := C.only_filter(d.lib.function("only_filter"), d.state, &x[0], C.int(len(audio)), &out[0])
	runtime.KeepAlive(d)
	return complexes(out[:2*n])
}

// Again hears so many samples, then our own keying with so many gaps of so many samples in which the receiver is on, and then the rest, of which it is
// what it prints.
func (d *Decoder) Again(audio []float64, before, gaps, gap int) string {
	x, out := singles(audio), make([]C.char, 1000)
	C.again(d.lib.function("again"), d.state, &x[0], C.int(before), C.int(gaps), C.int(gap), C.int(len(audio)), &out[0])
	runtime.KeepAlive(d)
	return text(out)
}

// Found is what Auto Tune thinks after some time. NotYet: it has not heard enough.
type Found struct {
	NotYet, Station bool
	Hz              int // above the tone, in the audio
}

// Search is that for every 32 ms.
func Search(t testing.TB, tone, low, high float64, audio []float64) []Found {
	t.Helper()
	x, out := singles(audio), make([]C.int, 2*(len(audio)/384)+1)
	C.search(must(t, decoder).function("search"), C.float(tone), C.float(low), C.float(high), &x[0], C.int(len(audio)), &out[0])
	found := make([]Found, len(audio)/384)
	for n := range found {
		found[n] = Found{out[2*n] < 0, out[2*n] > 0, int(out[2*n+1])}
	}
	return found
}
