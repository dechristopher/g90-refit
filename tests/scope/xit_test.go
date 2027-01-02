package scope

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

func TestFuncAndHoldTheDial(t *testing.T) {
	t.Parallel()
	d := NewDesk(t)
	start := d.Freq()
	offsets := func(rit, xit int) {
		t.Helper()
		check.Equal(t, []int{d.RIT(), d.XIT()}, []int{rit, xit})
	}
	d.Hold(KeyDial)
	d.Tune(40)
	offsets(40, 0)
	check.Equal(t, d.Freq(), start)
	d.Press(KeyDial) // back to tuning
	d.Tune(3)
	offsets(40, 0)
	check.That(t, d.Freq() != start, "the dial does not tune")
	start = d.Freq()
	d.Press(KeyFunc)
	check.Equal(t, d.Byte(FuncIsOn), 1)
	d.Hold(KeyDial)
	check.Equal(t, d.Byte(FuncIsOn), 0) // FUNC is used up, and letting go of the dial did nothing else
	d.Tune(-120)
	d.Tune(-7)
	offsets(40, -127)
	check.Equal(t, d.Freq(), start)
	d.Press(KeyDial)
	d.Tune(1)
	offsets(40, -127)
	check.That(t, d.Freq() != start, "the dial does not tune")
	d.Hold(KeyDial) // RIT again, below zero: stock would spoil the high half here
	d.Tune(-90)
	offsets(-50, -127)
	for _, c := range [][2]int{{900, 500}, {-1200, -500}, {500, 0}} {
		d.Press(KeyDial)
		d.Press(KeyFunc)
		d.Hold(KeyDial)
		d.Tune(c[0])
		offsets(-50, c[1])
	}
}

func TestRITWorksAsInStockAndThePopupAddsTheUnit(t *testing.T) {
	t.Parallel()
	for _, hz := range []int{-60, 0, 500, -500} {
		check.Each(t, hz, func(t *testing.T) {
			var pictures []*emu.Picture
			for _, patches := range [][]string{{"head"}, {"colour-head", "xit-head"}} {
				d := NewDesk(t, patches...)
				d.Hold(KeyDial)
				d.Tune(hz)
				check.Equal(t, d.RIT(), hz)
				if len(pictures) == 0 { // stock's popup, with the text it should have now
					d.Write(0x20009000, fmt.Appendf(nil, "RIT\x00%d Hz\x00", hz))
					d.Call(popup, 0x20000224, 0x20009000, 0x20009004)
				}
				pictures = append(pictures, d.Look())
			}
			check.That(t, *pictures[0] == *pictures[1], "the popup is another one")
		})
	}
}

func TestWhatStockLeftThereIsNotAnOffset(t *testing.T) {
	t.Parallel()
	for _, left := range []int{0xFFFF, 0, 0x7FFE, 0x8000, 0x0055} {
		check.Each(t, left, func(t *testing.T) {
			d := NewDesk(t)
			d.Put(Offsets, left<<16|25)
			check.Equal(t, LineAt(d.Head, false), 82)
			d.Press(KeyFunc)
			d.Hold(KeyDial)
			check.Equal(t, []int{d.RIT(), d.XIT()}, []int{25, 0})
		})
	}
}

func TestTheBandLimitAppliesToTheTransmittedFrequency(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dial, xit int
		allowed   bool
	}{{14_349_900, 0, true}, {14_349_900, 200, false}, {14_350_100, -200, true}, {14_350_100, 0, false}, {14_000_100, -200, false}, {14_000_100, 200, true}} {
		check.Each(t, c, func(t *testing.T) {
			d := NewDeskIn(t, emu.Boot{Mode: CW, Pitch: 700, Freq: c.dial})
			d.Press(KeyFunc)
			d.Hold(KeyDial)
			d.Tune(c.xit)
			check.Equal(t, d.XIT(), c.xit)
			check.Equal(t, d.MayTransmit(), c.allowed)
			d.Tune(-c.xit)
			check.Equal(t, d.MayTransmit(), 14_000_000 <= c.dial && c.dial <= 14_350_000)
		})
	}
}

// The stock instructions that turn the frequency into what the synthesizer gets.
func TestTheMainUnitTransmitsThere(t *testing.T) {
	t.Parallel()
	for _, patches := range [][]string{{"main"}, emu.MainPatches()} {
		m := emu.New(t, patches...)
		for _, c := range [][2]int{{0, 0}, {0xFFFF0000 | -300&0xFFFF, 0}, {2 * 250 << 16, 250}, {(-2*499&0xFFFF)<<16 | 77, -499}} {
			m.Put(Frame+0x54, c[0])
			m.SetReg(emu.R5, 28_123_456)
			m.SetReg(emu.SP, m.Stack-0x100)
			m.RunCode(0x0800BFAC, 0x0800BFB2)
			hz := math.Float64frombits(binary.LittleEndian.Uint64(emu.Words(m.Reg(emu.R0), m.Reg(emu.R1))))
			want := 28_123_456
			if len(patches) > 1 {
				want += c[1]
			}
			check.Equal(t, hz, float64(want))
		}
	}
}

// For a repeater it is 100 kHz lower. In the byte that says so, an older head has the number of the memory channel.
func TestTheInputOfARepeater(t *testing.T) {
	t.Parallel()
	m := emu.New(t, emu.MainPatches()...)
	for _, c := range []struct{ less, fm, want int }{{0, 0, 29_640_250}, {0, 0xFF, 29_640_250}, {FMIsOurs, 13 | WideFM, 29_640_250},
		{FMIsOurs, Shifted, 29_540_250}, {FMIsOurs | 2, Shifted | 13 | WideFM, 29_540_250}} {
		m.Put(Frame+0x54, 2*250<<16)
		m.PutByte(Frame+AtLess, c.less)
		m.PutByte(Frame+AtFM, c.fm)
		m.SetReg(emu.R5, 29_640_000)
		m.SetReg(emu.SP, m.Stack-0x100)
		m.RunCode(0x0800BFAC, 0x0800BFB2)
		hz := math.Float64frombits(binary.LittleEndian.Uint64(emu.Words(m.Reg(emu.R0), m.Reg(emu.R1))))
		check.Equal(t, hz, float64(c.want), c)
	}
}

// And down to the chip, a VersaClock 5 with a crystal of 26 MHz, which has to run at four times the frequency. Stock's own program sets it.
func TestTheSynthesizerGetsThere(t *testing.T) {
	t.Parallel()
	m, chip := emu.New(t, emu.MainPatches()...), map[int]int{}
	m.Skip(0x0800DFAC) // a delay
	m.Stub(0x0800AC68, func(a [4]int) int {
		check.Equal(t, a[0], 0xD4, "the chip")
		data := m.Read(a[1], a[2])
		for n, v := range data[1:] {
			chip[int(data[0])+n] = int(v)
		}
		return 0
	})
	m.Put(0x2000BC68, 0x0800ACC1, 0x0800AC95) // what stock does with it at the start, and for a frequency
	m.Call(0x0800ACC0)
	for _, c := range []struct{ fm, want int }{{13 | WideFM, 29_640_000}, {13 | WideFM | Shifted, 29_540_000}, {0, 29_640_000}} {
		m.PutByte(Frame+AtLess, FMIsOurs)
		m.PutByte(Frame+AtFM, c.fm)
		m.SetReg(emu.R5, 29_640_000)
		m.SetReg(emu.SP, m.Stack-0x100)
		m.RunCode(0x0800BFAC, 0x0800BFBC)
		up := float64(chip[0x17]<<4|chip[0x18]>>4) + float64(chip[0x19]<<16|chip[0x1A]<<8|chip[0x1B])/(1<<24)
		down := float64(chip[0x2D]<<4|chip[0x2E]>>4) + float64(chip[0x22]<<22|chip[0x23]<<14|chip[0x24]<<6|chip[0x25]>>2)/(1<<24)
		check.Near(t, 26e6*up/2/down/4, float64(c.want), 0.1, "Hz")
	}
}

// The line for the transmitter is off the scope then, and the one for the receiver is there. While it transmits all is where it would be without a shift.
func TestTheLineOfARepeater(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 50} {
		for _, way := range []int{0, 2, 4, 6} { // VFO Scroll
			h := zoomed(t, code, FM, 700, emu.HeadPatches()...)
			h.Main = Version()
			h.Put(Settings+AtFreq+16*(h.Byte(Settings+0x36)&1), 29_640_000)
			h.PutByte(More+1, h.Byte(More+1)&^6|way)
			receiving, sending := LineAt(h, false), LineAt(h, true)
			check.That(t, receiving != NoLine && sending != NoLine, "there is no line: %d, %d", receiving, sending)
			h.PutHalf(OurSaved+84, Shifted)
			check.Equal(t, LineAt(h, false), NoLine, code, way)
			check.Equal(t, LineAt(h, true), sending, code, way)
		}
	}
}

// The line does not move when the key goes down, and the transmitted carrier appears on it.
func TestLineAndCarrierAgree(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 45, 50, 55} {
		for _, mode := range []int{SSB, CW, CWR, AM} {
			check.Each(t, name(code, " ", mode), func(t *testing.T) {
				for _, xit := range []int{-500, -90, 60, 400} {
					h := zoomed(t, code, mode, 700, emu.HeadPatches()...)
					h.Put(Offsets, 2*xit<<16|123)
					x := LineAt(h, false)
					check.Equal(t, x, LineAt(h, true))
					check.Equal(t, x, shown(Column(xit, code, StationAt(mode, 700))))
					if 2 < x && x < 157 {
						within := 0.0
						if code == 0 || xit*160%Span(code) != 0 {
							within = 1
						}
						m := NewScope(t, View{Code: code, Mode: mode, RIT: 123, XIT: xit})
						check.Near(t, float64(ArgMax(m.ShowSent(Tone(0, 1e-2)))), float64(x), within, xit)
					}
				}
			})
		}
	}
}

func TestXITDoesNotTouchReception(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{SSB, CW, CWR} {
		for _, code := range []int{0, 50} {
			v := View{Code: code, Mode: mode, RIT: 50}
			without := NewScope(t, v).Show(Tone(700, 1e-2), Tone(-2000, 1e-3))
			v.XIT = 300
			check.Equal(t, NewScope(t, v).Show(Tone(700, 1e-2), Tone(-2000, 1e-3)), without)
		}
	}
}

// ---- the label under the signal strength ----

// Stock uses that line for ALC then. What is there while it receives is in tests/screen/usual_test.go.
func TestNoLabelWhileTransmitting(t *testing.T) {
	t.Parallel()
	see := func(rit, xit int) *emu.Picture {
		h := emu.NewHead(t, emu.HeadPatches()...)
		h.Put(Offsets, 2*xit<<16|rit&0xFFFF)
		h.SpectrumAt(make([]int, 160), true, 0)
		return h.Look()
	}
	with, without := see(250, -300), see(0, 0)
	for y := ScopeTop; y < ScopeTop+26; y++ { // right of the lines in the middle
		check.Equal(t, with[y][90:], without[y][90:], "row %d", y-ScopeTop)
	}
}
