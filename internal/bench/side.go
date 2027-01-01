package bench

import (
	"math"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Of the main unit: the controller that writes what comes from the head into the memory.
const (
	streamAt   = 0x40026428 // its control, how many bytes are to come, and where they go
	streamWhat = 0x40026400
	fromSide   = 0x2000D6D0 // the message about the jack on the side
)

// Teller is what the head says about the jack on its side, for a main unit alone.
type Teller struct {
	m    *emu.Machine
	kind int // of key
	past [2]int
	ms   int
	last int
}

// NewTeller is one with a HandKey or a Paddle there.
func NewTeller(m *emu.Machine, kind int) *Teller { return &Teller{m: m, kind: kind} }

// Tell comes before each ms of the main unit: which contacts are closed.
func (s *Teller) Tell(contacts int) {
	for n := range s.past {
		s.past[n] = (s.past[n]<<1 | contacts>>n&1) & 0x3FFF
	}
	if s.ms++; contacts != s.last {
		s.ms = 0
	}
	s.last = contacts
	if s.ms%20 == 0 {
		word := s.past[0] | s.past[1]<<14 | (1+s.kind)<<28
		s.m.Put(0x2000D744, 1)
		s.m.Put(streamAt+4, 0x60-8)
		s.m.Put(fromSide, word, ^word)
	}
}

// What the jack on the side is.
const (
	SidePort     = iota // for a computer, as with stock
	SidePaddle          // like the one on the back
	SideStraight        // a straight key

	Ring = Dit // the contacts of its plug, as the pins of the head have them
	Tip  = Dah
)

// What the chip in a USB cable does with a line.
const (
	Loose = iota // nothing, as if it was not there
	High
	Low
)

// Of the head.
const (
	SideIs     = 0x20008880 + 126 // what is saved about the jack
	HandIs     = SideIs + 1       // the last paddle that Key Type had
	SideLate   = 0x2000DC04       // main unit: how many ms the side jack is late
	pinsOfHead = 0x0801315C       // the function that sets them all
	sidePins   = 0x40011000       // the port with the jack
	SideModes  = sidePins + 4
	SideSerial = 0x40004800 + 12 // the serial port behind it
	dma        = 0x40020000      // status; what clears it; from 0x44 on what sends the frames

	halfMsOfHead = 36009. / 72 // us
	msOfMain     = 1e6 / 1071
	byteOnWire   = 1e7 / 115200
)

// PairView is how the two are set. Zero values: a computer at the side, a straight key at the back.
type PairView struct {
	Side      int
	Back      KeyerView            // 25 WPM if it has no speed
	Phase     float64              // how far the main unit's clock is behind, in ms of its own
	Version   int                  // of the main unit; ours if it is 0
	Closed    int                  // contacts at the side when it is switched on
	NotSaved  bool                 // there is nothing about the side jack in the settings
	Hand      int                  // what they have about the last paddle, if it is not 0
	StockHead bool                 // it sends with its own function
	Cable     func(ms float64) int // a computer at the side, and what it does with contact 2 at this time: Loose, High or Low
}

// Pair has both units with stock's own code for the link, byte by byte, each with its own clock.
type Pair struct {
	Head    *emu.Head
	Main    *Keyer
	Started []Began                       // the frames and messages that the head has sent
	Frames  []float64                     // when the main unit had a good one, in ms
	Loses   func(n int, sent []byte) bool // whether the last byte of these gets lost, in the n-th
	Cable   func(ms float64) int          // as in PairView
	Stopped bool                          // the head does nothing any more
	us      float64
	closed  int  // contacts at the side
	down    bool // contact 2 is pulled down by the head, and not up
	atHead  float64
	atMain  float64
	wire    *onWire
	last    []byte
	size    int
	link    any
	log     []pairTick
}

// Began is when the head began to send so many bytes.
type Began struct {
	Ms   float64
	Size int
}

type onWire struct {
	start      float64
	from, size int
	sent       int
}

type pairTick struct {
	ms float64
	Tick
}

// Closes are contacts that are closed from one time to another, in ms.
type Closes struct {
	From, To float64
	Contacts int
}

// Edge is when a key goes down or up.
type Edge struct {
	Ms float64
	On bool
}

// CRC is a check sum, as both processors work it out.
func CRC(data []byte) int {
	c := uint32(0xFFFFFFFF)
	for _, word := range emu.AsWords(data) {
		c ^= uint32(word)
		for range 32 {
			c = c<<1 ^ c>>31*0x04C11DB7
		}
	}
	return int(c)
}

// NewPair has been on for 150 ms, and a second more with a key at the side.
func NewPair(t testing.TB, v PairView) *Pair {
	t.Helper()
	if v.Back.WPM == 0 {
		v.Back.WPM, v.Back.Hang = 25, 500
	}
	v.Back.QSK = true
	p := &Pair{Head: emu.NewHead(t, emu.HeadPatches()...), Main: NewKeyer(t, v.Back), atMain: v.Phase * msOfMain, link: "link", Cable: v.Cable}
	p.Loses = func(int, []byte) bool { return false }
	if v.StockHead {
		p.link = 0x0800F914
	}
	h, m := p.Head, p.Main.Machine
	h.OnWrite(sidePins+0x10, sidePins+0x14, func(address, _, value int) { // which way the inputs are pulled
		if address == sidePins+0x14 {
			value <<= 16
		}
		if value&(1<<11|1<<27) != 0 {
			p.down = value&(1<<11) == 0
			p.pins11()
		}
	})
	h.Original(pinsOfHead, 0x60)
	h.Put(SideSerial, 0x202C)
	h.Call(pinsOfHead, 0) // as at power-on
	if !v.NotSaved {
		h.PutByte(SideIs, v.Side)
	}
	if v.Hand != 0 {
		h.PutByte(HandIs, v.Hand)
	}
	h.PutByte(Settings+AtKeyType, h.Byte(Settings+AtKeyType)&^3|v.Back.Kind)
	h.Put(FromMain, 0, or(v.Version, 0x1121)<<16)
	h.PutByte(0x20007601, 1, 0)
	h.Skip(0x0800E674, 0x080137FC, 0x080052DC)
	h.Stub(0x080052E8, func(r [4]int) int { return CRC(h.Read(r[0], 4*r[1])) })
	h.OnWrite(dma+0x44, dma+0x44, func(_, _, value int) {
		if value&1 != 0 {
			check.That(t, p.wire == nil, "the line is busy")
			size := h.Word(dma + 0x48)
			p.wire = &onWire{start: p.us, from: h.Word(dma + 0x50), size: size}
			p.Started = append(p.Started, Began{p.Now(), size})
		}
	})
	h.OnWrite(dma+4, dma+4, func(_, _, value int) { h.Put(dma, h.Word(dma)&^value) })
	p.Contacts(v.Closed)

	m.Original(0x0800E65C, 0x400)
	m.Skip(0x08007020, 0x08011C14)
	m.Stub(0x08011C2C, func(r [4]int) int { return CRC(m.Read(r[0], 4*r[1])) })
	m.OnWrite(streamAt, streamAt, func(_, _, value int) {
		if value&1 != 0 {
			p.size = m.Word(streamAt + 4)
		}
	})
	m.OnWrite(streamWhat+8, streamWhat+8, func(_, _, value int) { m.Put(streamWhat, m.Word(streamWhat)&^value) })
	p.Main.Switches = true
	p.Run(150, nil, nil)
	if v.Side != SidePort {
		p.Run(1000, nil, nil) // a key counts after a second
	}
	return p
}

// Now is the time in ms.
func (p *Pair) Now() float64 { return p.us / 1000 }

// Contacts are those that are closed at the side.
func (p *Pair) Contacts(closed int) {
	p.closed = closed
	p.pins11()
}

// pins11 is what the head reads there: contact 2 (PC11) has what drives it, or goes where it is pulled.
func (p *Pair) pins11() {
	closed, line := p.closed, Loose
	if p.Cable != nil {
		line = p.Cable(p.Now())
	}
	if line == Low || line == Loose && p.down {
		closed |= Tip
	}
	p.Head.Put(sidePins+8, 0xFFFF&^(closed<<10))
}

// PulledUp says whether contact 2 is, as with stock.
func (p *Pair) PulledUp() bool { return !p.down }

// IsPort says whether the pins are as stock leaves them, and the serial port listens.
func (p *Pair) IsPort() bool { return p.pins(0x8B, 0x202C) }

// IsKey says whether they are for a key.
func (p *Pair) IsKey() bool { return p.pins(0x88, 0x2008) }

func (p *Pair) pins(modes, serial int) bool {
	return p.Head.Word(SideModes)>>8&0xFF == modes && p.Head.Word(SideSerial) == serial
}

// arrives is one byte.
func (p *Pair) arrives() {
	h, m, w := p.Head, p.Main.Machine, p.wire
	b := h.Read(w.from+w.sent, 1)
	if w.sent == 0 {
		p.last = nil
	}
	p.last = append(p.last, b...)
	left := m.Word(streamAt + 4)
	if !p.Loses(len(p.Started)-1, p.last) && m.Word(streamAt)&1 != 0 && left != 0 {
		m.Write(m.Word(streamAt+12)+p.size-left, b)
		m.Put(streamAt+4, left-1)
		if left == 1 {
			m.Put(streamAt, m.Word(streamAt)&^1)
			m.Put(streamWhat, m.Word(streamWhat)|0x800)
		}
	}
	w.sent++
	if w.sent == w.size-1 { // it has taken the last one from memory
		h.Put(dma, h.Word(dma)|0x2000)
	}
	if w.sent == w.size {
		p.wire = nil
	}
}

func closedAt(marks []Closes, ms float64) int {
	for _, c := range marks {
		if c.From <= ms && ms < c.To {
			return c.Contacts
		}
	}
	return 0
}

// Run is so many ms, with these contacts closed at the side and at the back, in ms from now on. When the key goes down and up, and when the radio
// transmits and stops.
func (p *Pair) Run(ms float64, side, back []Closes) (key, air []Edge) {
	h, m := p.Head, p.Main
	h.T.Helper()
	start, first := p.us, len(p.log)
	for {
		next := math.Inf(1)
		if p.wire != nil {
			next = p.wire.start + float64(p.wire.sent+1)*byteOnWire
		}
		p.us = min(next, p.atHead, p.atMain)
		now := (p.us - start) / 1000
		if now >= ms {
			break
		}
		switch p.us {
		case next:
			p.arrives()
		case p.atHead:
			p.atHead += halfMsOfHead
			if !p.Stopped {
				if side != nil {
					p.closed = closedAt(side, now)
				}
				p.pins11()
				h.Call(p.link)
				h.Put(HalfMs, h.Word(HalfMs)+1)
			}
		default:
			p.atMain += msOfMain
			m.Close(closedAt(back, now))
			tick := m.Tick()
			if m.Byte(newFrame) == 1 { // a good one, which the main loop looks at now
				m.PutByte(newFrame, 0)
				p.Frames = append(p.Frames, p.Now())
			}
			p.log = append(p.log, pairTick{now, tick})
		}
	}
	return edges(p.log[first:], Tick.IsDown), edges(p.log[first:], Tick.IsTX)
}

func edges(log []pairTick, is func(Tick) bool) (out []Edge) {
	on := false
	for _, tick := range log {
		if is(tick.Tick) != on {
			on = !on
			out = append(out, Edge{tick.ms, on})
		}
	}
	return out
}

// Lengths are the ms from each edge to the next one.
func Lengths(all []Edge) []float64 {
	var out []float64
	for n := 1; n < len(all); n++ {
		out = append(out, all[n].Ms-all[n-1].Ms)
	}
	return out
}

// Pull is the cable between the two.
func (p *Pair) Pull() { p.Stopped, p.wire = true, nil }
