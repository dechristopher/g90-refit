package native

/*
struct loop { double watts, small_signal, ends_at, decay_ms, attack_ms, push, on, gain, smooth, volts, delayed[3], power; };
static int size(void *f) { return ((int (*)(void))f)(); }
static void fresh(void *f, void *s) { ((void (*)(void *))f)(s); }
static void transmit(void *f, void *s, struct loop *l, const float *in, float *out, float *gains, int blocks)
{
    ((void (*)(void *, struct loop *, const float *, float *, float *, int))f)(s, l, in, out, gains, blocks);
}
static void limit(void *f, void *s, const float *in, float *out, int blocks, float push, float room)
{
    ((void (*)(void *, const float *, float *, int, float, float))f)(s, in, out, blocks, push, room);
}
*/
import "C"

import (
	"math"
	"math/cmplx"
	"sync"
	"testing"
	"unsafe"
)

var limiter = sync.OnceValues(func() (*library, error) { return load("limiter") })

// Amplifier is one with its power sensor. SmallSignal: W for full scale while it is weak. EndsAt: the W that it cannot reach. The sensor falls and
// rises with these times.
type Amplifier struct{ Watts, SmallSignal, EndsAt, Decay, Attack float64 }

// Good is a usual one, set to 20 W.
var Good = Amplifier{Watts: 20, SmallSignal: 4000, EndsAt: 30, Decay: 1}

// Loop is the limiter of clean-main with stock's power control and an amplifier around it.
type Loop struct {
	lib   *library
	state []uint64
	now   C.struct_loop
}

// LimiterSize is that of its memory.
func LimiterSize(t testing.TB) int {
	t.Helper()
	return int(C.size(must(t, limiter).function("size")))
}

// NewLoop is one that has not transmitted yet, with 2.5 times the level of the microphone.
func NewLoop(t testing.TB, a Amplifier) *Loop {
	t.Helper()
	l := &Loop{lib: must(t, limiter), state: make([]uint64, (LimiterSize(t)+7)/8)}
	l.now = C.struct_loop{watts: C.double(a.Watts), small_signal: C.double(a.SmallSignal), ends_at: C.double(a.EndsAt), decay_ms: C.double(a.Decay),
		attack_ms: C.double(a.Attack), push: 2.5, on: 1, gain: -40}
	C.fresh(l.lib.function("fresh"), unsafe.Pointer(&l.state[0]))
	return l
}

// Stock turns the limiter off: only stock's power control is left.
func (l *Loop) Stock() *Loop { l.now.on = 0; return l }

// Push is how much louder the microphone gets.
func (l *Loop) Push(push float64) *Loop { l.now.push = C.double(push); return l }

// NewPower is what stock does if somebody changes it: the gain starts from the bottom.
func (l *Loop) NewPower(watts float64) { l.now.watts, l.now.gain = C.double(watts), -40 }

const block = 32

// Send transmits this: the drive of the amplifier, the gain of every block in dB, and the W.
func (l *Loop) Send(z []complex128) (drive []complex128, gain, watts []float64) {
	in, blocks := floats(z), len(z)/block
	out, gains := make([]C.float, len(in)), make([]C.float, blocks)
	C.transmit(l.lib.function("transmit"), unsafe.Pointer(&l.state[0]), &l.now, &in[0], &out[0], &gains[0], C.int(blocks))
	drive = complexes(out)
	for _, g := range gains {
		gain = append(gain, float64(g))
	}
	for _, v := range drive {
		p := float64(l.now.small_signal) * math.Pow(cmplx.Abs(v), 2)
		watts = append(watts, p/math.Sqrt(1+math.Pow(p/float64(l.now.ends_at), 2)))
	}
	return drive, gain, watts
}

// Air is what the amplifier makes of this drive.
func (l *Loop) Air(drive []complex128) []complex128 {
	out, k, end := make([]complex128, len(drive)), float64(l.now.small_signal), float64(l.now.ends_at)
	for n, v := range drive {
		p := k * math.Pow(cmplx.Abs(v), 2) / end
		out[n] = v * complex(math.Sqrt(k)/math.Pow(1+p*p, 0.25), 0)
	}
	return out
}

// Limit is only the limiter, with room for this gain behind it.
func (l *Loop) Limit(z []complex128, push, room float64) []complex128 {
	in := floats(z)
	out := make([]C.float, len(in))
	C.limit(l.lib.function("limit_only"), unsafe.Pointer(&l.state[0]), &in[0], &out[0], C.int(len(z)/block), C.float(push), C.float(room))
	return complexes(out)
}
