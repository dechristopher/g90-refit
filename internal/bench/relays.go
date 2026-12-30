package bench

import (
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Of the tuner.
const (
	RelayCall = relays // the function that tells them a word
	spi       = 0x40015400
	readROM   = 0x0800EAC4
)

// Relays is a radio with the real ones: they move some ms after they have been told something new, and that jolts the receiver.
type Relays struct {
	*Radio
	Late    int   // ms until they move
	Jolted  *Jolt // what that does
	Moved   int   // the sample at which they did, or Off
	Words   []int
	Tunings map[int][]byte // what is saved for each 100 kHz: coils, capacitors, side
	bytes   []int
}

// NewRelays receives with this zoom.
func NewRelays(t testing.TB, v RadioView) *Relays {
	t.Helper()
	v.Relays, v.Freq = true, or(v.Freq, 14_025_000)
	r := &Relays{Radio: NewRadio(t, v), Late: 5, Moved: Off,
		Tunings: map[int][]byte{140: {0x35, 0x12, 0xA1}, 141: {0x31, 0x10, 0xA1}, 142: {0x31, 0x10, 0xA1}}}
	r.OnWrite(spi+12, spi+13, func(_, _, value int) { r.shift(value & 0xFF) })
	r.Stub(readROM, func(a [4]int) int {
		saved, ok := r.Tunings[a[2]+5]
		if !ok {
			saved = []byte{0xFF, 0xFF, 0xFF}
		}
		r.Write(a[0], saved[:a[1]])
		return 0
	})
	r.PutHalf(spi+8, 2) // ready for the next byte
	r.Antenna = func(n int) []complex128 {
		r.Jolt, r.Since = nil, n
		if r.Moved != Off && n >= r.Moved {
			r.Jolt, r.Since = r.Jolted, r.Moved
		}
		return r.receive(n)
	}
	r.Ready()
	return r
}

func (r *Relays) shift(value int) {
	if r.bytes = append(r.bytes, value); len(r.bytes) < 3 {
		return
	}
	word := r.bytes[0]<<16 | r.bytes[1]<<8 | r.bytes[2]
	r.bytes = nil
	if n := len(r.Words); n > 0 && word != r.Words[n-1] {
		r.Moved = r.At + r.Late*48
	}
	r.Words = append(r.Words, word)
}

// Dial tunes.
func (r *Relays) Dial(hz int) { r.Config.SetWord(AtFreq, hz) }

// Switch turns the tuner on or off.
func (r *Relays) Switch(on bool) { r.Config.Bits(AtFlags, FlagTuner, FlagTuner*b2i(on)) }

// Picture is the one that the head gets.
func (r *Radio) Picture() []int { return emu.AsHalves(r.Read(Pixels, 320)) }

// Brightest is the strongest pixel of all that are shown in so many passes, and its place.
func (r *Radio) Brightest(passes int) (level, at int) {
	r.T.Helper()
	for range passes {
		r.Passes(1)
		if p := r.Picture(); slices.Max(p) > level {
			level, at = slices.Max(p), ArgMax(p)
		}
	}
	return level, at
}

// HaveMoved checks that the relays did, in the last so many passes.
func (r *Relays) HaveMoved(passes int) {
	r.T.Helper()
	check.That(r.T, r.Moved > r.At-passes*480, "no relay has moved")
}
