package scope

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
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

// label has the green pixels of its line, from x = 90 on.
type label [8][70]bool

func labelOf(t *testing.T, patches []string, rit, xit int, transmit bool) (l label) {
	t.Helper()
	h := emu.NewHead(t, patches...)
	h.Put(Offsets, 2*xit<<16|rit&0xFFFF)
	h.SpectrumAt(make([]int, 160), transmit, 0)
	for y := range l {
		for x := range l[y] {
			l[y][x] = h.LCD[85+y][90+x] == emu.Green
		}
	}
	return l
}

// part is from one column of the screen to before another.
func (l label) part(from, to int) (out [8][]bool) {
	for y := range l {
		out[y] = l[y][from-90 : to-90]
	}
	return out
}

func (l label) blank(from, to int) bool {
	return !slices.ContainsFunc(l[:], func(row [70]bool) bool { return slices.Contains(row[from-90:to-90], true) })
}

func TestLabel(t *testing.T) {
	t.Parallel()
	stock := func(rit int) label { return labelOf(t, []string{"head"}, rit, 0, false) }
	for _, patches := range [][]string{{"colour-head", "xit-head"}, emu.HeadPatches("usual-head")} { // that one gives them colors, and has its own tests
		ours := func(rit, xit int) label { return labelOf(t, patches, rit, xit, false) }
		check.That(t, ours(0, 0).blank(90, 160), "a label without an offset")
		for _, hz := range []int{-500, -7, 60, 500} {
			check.Equal(t, ours(hz, 0), stock(hz)) // RIT alone, as in stock
			only := ours(0, hz)                    // XIT alone: the same place, another sign
			for y, row := range []string{"#####", "#.#.#", "#.#.#", "##.##", "#.#.#", "#.#.#", "#####"} {
				for x, c := range row {
					check.Equal(t, only[y][128-90+x], c == '#', "the X at %d, %d", x, y)
				}
			}
			check.Equal(t, only.part(134, 160), stock(hz).part(134, 160))
			check.That(t, only.blank(90, 128), "something is before the X")
			both := ours(hz, hz) // the same offset: once, with both signs
			check.Equal(t, both.part(128, 160), only.part(128, 160))
			check.Equal(t, both.part(122, 128), stock(hz).part(128, 134))
			check.That(t, both.blank(90, 122), "something is before both signs")
			two := ours(-hz, hz)
			check.Equal(t, two.part(128, 160), only.part(128, 160))
			check.Equal(t, two.part(94, 124), stock(-hz).part(128, 158))
			check.That(t, two.blank(124, 128) && two.blank(90, 94), "something is around the RIT")
		}
	}
}

// Stock uses that line for ALC then.
func TestNoLabelWhileTransmitting(t *testing.T) {
	t.Parallel()
	check.Equal(t, labelOf(t, emu.HeadPatches("usual-head"), 250, -300, true), labelOf(t, []string{"head"}, 0, 0, true))
	check.Equal(t, labelOf(t, emu.HeadPatches(), 250, -300, true), labelOf(t, emu.HeadPatches(), 0, 0, true))
}
