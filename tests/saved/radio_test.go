package saved_test

import (
	"bytes"
	"math/rand/v2"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The DC cable is pulled while the radio is on: every setting is still there. On the radio Recenter was not, up to V1.151, and Key Type and Iambic Mode
// were not in V1.153.
//
// Stock notices that its supply fails, erases the page with the settings, and writes it again with what is left of the power. Refit only adds what has
// changed in the last second. How long the power lasts nobody has measured, so the tests have every length, and no notice at all.
//
// emu.Saved reads the flash without any code of the firmware.

const (
	ticks        = 0x200055D4
	onAir        = 0x200071C7
	notchAt      = 0x20008900
	peakAt       = 0x20008874
	otherNotches = 0x2000892C // those of the VFO that is not in use
	bands        = 0x200071DC
	bandsSize    = 672
	filterTable  = 0x20000014
	firstLog     = emu.SettingsPage + 0x400 // the entry of saved-head in stock's page
	supplyFails  = 0x08009076               // the call when it does
	powerIsHeld  = 0x0800C078               // and when POWER turns the radio off
	passing      = 0xA000                   // of the flags: TUNE is running, the radio is to be turned off
	stocksSave   = 0x0800FD6C
)

func nothing() emu.Pages {
	out := emu.Pages{}
	for at := emu.CallsignPage; at <= emu.MemoriesPage; at += 0x800 {
		out[at] = emu.Erased
	}
	return out
}

// everything is what can be set in the menu, with a button or a knob.
type everything struct {
	stock    string // its words
	settings string
	bands    string
	ours     string
	newer    string
	latest   string
	filters  [5][5]int // 1 = the second one, and the edges of both
	notch    string
	others   string
	switches [3]int
}

func filtersOf(h *emu.Head) (out [5][5]int) {
	for n := range out {
		w := emu.AsWords(h.Read(h.Word(filterTable+4*n), 28))
		out[n] = [5]int{w[0], w[3], w[4], w[5], w[6]}
	}
	return out
}

func settingsOf(h *emu.Head) everything {
	read := func(at, size int) string { return string(h.Read(at, size)) }
	stocks := append(h.Read(Settings, 0x48), h.Read(Settings+0x4C, 0x14)...)
	stocks[0x26] &^= 2 // the permission to transmit is no setting: it follows from the frequency
	return everything{read(Stored, StoredSize), string(stocks), read(bands, bandsSize), read(OurSaved, 0x80), read(Newer, 8), read(Latest, 4), filtersOf(h),
		read(notchAt, 24), read(otherNotches, 24), [3]int{h.Byte(notchAt + 24), h.Byte(peakAt), h.Word(otherNotches+24) >> 20 & 31}}
}

// but is the same without what stock keeps for this band.
func (e everything) butBands() everything { e.bands = ""; return e }

// differs says in what, for a message.
func (e everything) differs(want everything) (out []string) {
	for name, pair := range map[string][2]string{"stock's words": {e.stock, want.stock}, "stock's settings": {e.settings, want.settings},
		"bands": {e.bands, want.bands}, "ours": {e.ours, want.ours}, "the newer ones": {e.newer, want.newer}, "the latest ones": {e.latest, want.latest}, "the notches": {e.notch, want.notch},
		"the other notches": {e.others, want.others}} {
		if pair[0] != pair[1] {
			out = append(out, name)
		}
	}
	if e.filters != want.filters {
		out = append(out, "the filters")
	}
	if e.switches != want.switches {
		out = append(out, "the switches")
	}
	return out
}

func same(t testing.TB, got, want everything, format string, args ...any) {
	t.Helper()
	if got != want {
		args = append(args, got.differs(want))
		t.Fatalf(format+": %v differ", args...)
	}
}

// flashed is a head with its flash, where the supply can fail.
type flashed struct {
	h *emu.Head
	f *emu.Flash
}

func (r flashed) now() everything { return settingsOf(r.h) }

func (r flashed) saved() emu.Saved { return r.h.Saved() }

// runs the code of a call, with the stack of the main loop.
func (r flashed) runs(at int) {
	r.h.T.Helper()
	r.h.SetReg(emu.SP, r.h.Stack)
	r.h.RunCode(at, at+4)
}

// fails is the supply doing so. So many words can still be written; emu.Always is as many as it likes.
func (r flashed) fails(words float64) {
	r.h.T.Helper()
	r.f.Power = words
	r.runs(supplyFails)
	r.f.Power = emu.Always
}

// off is POWER being held.
func (r flashed) off(words float64) {
	r.h.T.Helper()
	r.f.Power = words
	r.runs(powerIsHeld)
	r.f.Power = emu.Always
}

func (r flashed) keep() { r.h.T.Helper(); r.h.Call("keep_ours") }

func (r flashed) again() flashed { r.h.T.Helper(); return started(r.h.T, r.h.Pages()) }

// started is a new start with this flash, and nothing in the memory.
func started(t testing.TB, pages emu.Pages, patches ...string) flashed {
	t.Helper()
	if len(patches) == 0 {
		patches = emu.HeadPatches()
	}
	h := emu.NewHead(t, patches...)
	r := flashed{h, h.Flash()}
	h.PutPages(pages)
	for at, size := range map[int]int{Settings: 0x60, bands: bandsSize, OurSaved: 0x80, Newer: 8, Latest: 4, Stored: StoredSize, notchAt: 28, peakAt: 1,
		otherNotches: 28} {
		h.Write(at, make([]byte, size))
	}
	for n := range 5 {
		h.Write(h.Word(filterTable+4*n), make([]byte, 28))
	}
	h.PutByte(0x200098BE, 0x1E) // what nobody clears can be anything
	PowerOn(h)
	return r
}

// atDesk is a radio with somebody at it.
type atDesk struct {
	*Desk
	flashed
}

func (d atDesk) saved() emu.Saved { return d.flashed.saved() }

func newAtDesk(t testing.TB) atDesk {
	t.Helper()
	d := NewSaved(t)
	return atDesk{d, flashed{d.Head, d.Flash()}}
}

// later only turns the clock.
func (d atDesk) later(seconds float64) { d.Put(ticks, d.Word(ticks)+int(2000*seconds)) }

func (d atDesk) wait(seconds float64) {
	d.T.Helper()
	for range int(4*seconds + 0.5) {
		d.later(0.25)
		d.Passes(1)
	}
}

// rested is one where everything is saved.
func rested(t testing.TB) atDesk {
	t.Helper()
	d := newAtDesk(t)
	d.wait(35)
	d.f.Forget()
	return d
}

func (r flashed) wrote(t testing.TB, words int, erased ...int) {
	t.Helper()
	check.Equal(t, r.f.Words, words, "words written")
	check.That(t, bytes.Equal(emu.Words(r.f.Erased...), emu.Words(erased...)), "erased were %#x, not %#x", r.f.Erased, erased)
}

// someOf are bytes of a random stream.
func someOf(r *rand.Rand, size int) []byte {
	out := make([]byte, size)
	for n := range out {
		out[n] = byte(r.IntN(256))
	}
	return out
}
