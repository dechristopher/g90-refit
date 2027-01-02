package bench

import (
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// Radios is all of both units, with the link between them. The pages of the head wait in short delays; there the time goes on.
type Radios struct {
	Head  *emu.Head
	Main  *Booth
	Now   int  // ms
	Ticks bool // the head counts its half ms, too, for which the limits of the transmitter and some settings wait
	Gone  bool // the main unit stands still, and the head only has its last frame
	wire  []sent
	at    int // where the head goes on after a delay, or 0
	left  int // ms of it
	waits bool
}

// NewRadios are on 14.225 MHz in USB, if the view says nothing else, and have no messages. With Stock both units are.
func NewRadios(t testing.TB, v RadioView) *Radios {
	t.Helper()
	v.Mode, v.Freq = or(v.Mode, USB), or(v.Freq, 14_225_000)
	patches := emu.HeadPatches()
	if v.Patches == Stock {
		patches = []string{string(firmware.Head)}
	}
	r := &Radios{Head: emu.NewHeadIn(t, emu.Boot{Mode: v.Mode, Pitch: 700, Freq: v.Freq}, patches...), Main: NewBooth(t, v)}
	h := r.Head
	h.Write(emu.MessagesPage, slices.Repeat([]byte{0xFF}, 2048))
	h.PutByte(0x20007601, 1, 0)
	h.Skip(0x0800E674, 0x080137FC, 0x08005324)
	h.Stub(0x080137D8, func(a [4]int) int { // start sending
		r.wire = append(r.wire, sent{r.Now + 9, h.Read(a[0], a[1])})
		return 0
	})
	h.Stub(0x08005308, func(a [4]int) int { return b2i(a[0] == 0x2000) }) // "sent"
	h.OnDelay = func(ms int) { r.waits, r.left = true, ms; h.Halt() }
	return r
}

// InPage says whether the head waits somewhere, as in a menu or on the page of a message.
func (r *Radios) InPage() bool { return r.at != 0 }

func (r *Radios) interrupt(where int) {
	stack := r.Head.Stack
	if r.InPage() {
		stack = r.Head.Reg(emu.SP)
	}
	r.Head.InterruptOn(stack-0x80, where)
}

// loop lets the head go on, until it waits or has gone round once.
func (r *Radios) loop() {
	h := r.Head
	if !r.InPage() {
		h.Enter()
		r.at = mainPass
	}
	r.waits = false
	h.Go(r.at, h.Leaves())
	r.at = 0
	if r.waits {
		r.at = h.Reg(emu.LR) &^ 1
	}
}

// Run is so many ms.
func (r *Radios) Run(ms int) {
	h, m := r.Head, r.Main
	h.T.Helper()
	for range ms {
		if r.Now++; r.Ticks {
			h.Put(HalfMs, 2*r.Now)
		}
		r.interrupt(0x0800F914) // the head's 1 ms code
		r.interrupt(everyMs)
		for len(r.wire) > 0 && r.wire[0].at <= r.Now {
			copy(m.Config, r.wire[0].frame[:len(m.Config)])
			r.wire = r.wire[1:]
		}
		if !r.Gone {
			m.runFor(1)
			if r.Now%10 == 0 {
				m.PassesOf(1, 0)
			}
			if r.Now%40 == 0 {
				h.Put(FromMain+8, m.Word(KeyReply))
				h.PutByte(FrameIsHere, 1)
			}
		}
		if !r.InPage() && r.left <= 0 {
			r.left = 10
		}
		if r.left--; r.left <= 0 {
			r.loop()
		}
	}
}

// PressFor is a key for so many ms, and then none for 60.
func (r *Radios) PressFor(key, ms int) {
	r.Head.T.Helper()
	r.Head.Put(emu.Keys, key)
	r.Run(ms)
	r.Head.Put(emu.Keys, 0)
	r.Run(60)
}

// Press is a short one.
func (r *Radios) Press(key int) { r.Head.T.Helper(); r.PressFor(key, 60) }

// Message is the key of one, held until it is sent.
func (r *Radios) Message(number int) { r.Head.T.Helper(); r.PressFor(MessageKeys[number], 1150) }
