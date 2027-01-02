package transmitter

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Back to receiving. The transmitter has to be off the air before the radio is tuned to where the receiver listens, or it is heard there for a moment.

const (
	portC, portD = 0x40020800, 0x40020C00
	setPins      = 0x18 // and the same 16 bits behind that clear them
	opens        = 6    // ms: the relay may take 5, and stock's delays are 1 ms shorter than they say
)

// leaving is what happens on the way back, in ms since the unit has started.
type leaving struct {
	relay, tuned, back float64
	amplifier          bool // it was on when the radio was tuned
	hz                 float64
}

// watchLeaving fills it in while the radio runs.
func watchLeaving(s *Sender) *leaving {
	l, on, held := &leaving{}, false, false
	now := func() float64 { return float64(s.At) / 48 }
	s.OnWrite(portC+setPins, portC+setPins+3, func(at, _, pins int) {
		if pins&2 != 0 {
			on = at != portC+setPins
		}
	})
	s.OnWrite(portD+setPins, portD+setPins+3, func(at, _, pins int) {
		if pins&1 != 0 && held != (at == portD+setPins) {
			held = !held
			l.relay = now()
		}
	})
	synthesizer := s.Word(0x2000BC68+4) &^ 1
	s.On(synthesizer, func() {
		if from := s.Reg(emu.LR) &^ 1; s.Transmitting() && from != 0x0800C34E { // stock calls it there, too, without a frequency
			hz := math.Float64frombits(binary.LittleEndian.Uint64(emu.Words(s.Reg(emu.S0), s.Reg(emu.S0+1))))
			l.tuned, l.amplifier, l.hz = now(), on, hz
		}
	})
	s.OnWrite(Sending, Sending, func(_, _, sends int) {
		if sends == 0 {
			l.back = now()
		}
	})
	return l
}

func TestTheTransmitterIsOffBeforeTheRadioIsTunedToReceive(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		mode, hz, fm int
		to           float64
	}{{"CW", CW, 14_030_000, 0, 14_029_500}, {"USB", USB, 14_225_000, 0, 14_225_000}, {"AM", AM, 14_286_000, 0, 14_286_100},
		{"FM", FM, 29_600_000, 0, 29_600_100}, {"FM repeater", FM, 29_640_000, 13 | WideFM | Shifted, 29_640_100}} {
		check.Each(t, c.name, func(t *testing.T) {
			back := [2]float64{}
			for n, patches := range []Patches{Stock, ""} {
				s := NewSender(t, RadioView{Patches: patches, Mode: c.mode, Freq: c.hz})
				s.SetTone(500)
				if c.fm != 0 && patches != Stock {
					s.Config.AskFM(c.fm)
				}
				if c.mode == CW { // a straight key, and back as soon as stock can
					s.Config[AtKeyType] &^= 3
					s.Config[AtQSK] = 0
				}
				s.Passes(5)
				l := watchLeaving(s)
				if c.mode == CW {
					s.Dits(1, 60, 200)
				} else {
					s.Talk(make([]float64, 4800), nil)
				}
				what := fmt.Sprintf("patches %q: the amplifier is on: %v. The relay comes at %.1f ms, and it is tuned at %.1f", patches, l.amplifier, l.relay, l.tuned)
				check.That(t, !s.Transmitting() && l.back > 0, "it still transmits")
				check.Equal(t, l.hz, c.to, "where it receives")
				if patches == Stock {
					check.That(t, l.amplifier && l.tuned == l.relay, "%s", what)
				} else {
					check.That(t, !l.amplifier && l.tuned >= l.relay+opens, "%s", what)
				}
				back[n] = l.back - l.relay
			}
			check.Near(t, back[1], back[0], .7, "ms until it receives")
		})
	}
}

// After a tune-up, too, which has its own way back.
func TestTheCarrierOfATuneUpIsOffBeforeTheRadioIsTuned(t *testing.T) {
	t.Parallel()
	for _, way := range [][2]int{{0x0800C140, 0x0800C16C}, {0x0800C2E4, 0x0800C30A}} {
		m, did := emu.New(t, emu.MainPatches()...), []string{}
		m.Put(0x2000BC68, 0x0800ACC1, 0x0800AC95)
		m.Stub(0x0800AC94, func([4]int) int { did = append(did, "tuned"); return 0 })
		m.Stub(0x08012538, func(a [4]int) int { did = append(did, fmt.Sprintf("%x+%x", a[0], a[1])); return 0 })
		m.Stub(0x08012556, func(a [4]int) int { did = append(did, fmt.Sprintf("%x-%x", a[0], a[1])); return 0 })
		m.Stub(0x0800DFAC, func(a [4]int) int { did = append(did, fmt.Sprint(a[0], " ms")); return 0 })
		m.SetReg(emu.SP, m.Stack-0x100)
		m.SetReg(emu.R0, 0)
		m.SetReg(emu.R2, 14_029_500)
		m.RunCode(way[0], way[1])
		off := []string{"40020800+2", "40020c00-1"}
		check.Equal(t, did, append(append(append([]string{}, off...), "7 ms", "tuned"), append(off, "3 ms")...), fmt.Sprintf("%#x", way[0]))
	}
}
