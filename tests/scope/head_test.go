package scope

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

const popup, spanKnob, scaleKey = 0x08009A54, 0x0800AD94, 0x0800B34C

func TestSpanKnob(t *testing.T) {
	t.Parallel()
	for _, patches := range [][]string{{"zoom-head"}, {"zoom-head", "filter-head"}} {
		for vfo := range 2 {
			check.Each(t, name(patches, vfo), func(t *testing.T) {
				m, seen := NewFilters(t, FilterView{VFO: vfo}, patches...), ""
				m.Stub(popup, func(r [4]int) int {
					text := m.Text(r[2])
					values := []any{r[3], m.Word(m.Reg(emu.SP))}
					seen = m.Text(r[1]) + " " + fmt.Sprintf(text, values[:strings.Count(text, "%")]...)
					return 0
				})
				before := m.Read(Settings, 0x60)
				m.Call(scaleKey, 0) // the stock SCALE/AVE handler: the first press only shows it
				check.Equal(t, seen, "SPAN 48 kHz")
				check.Equal(t, m.Word(Zoom), 0)
				for code := 41; code < 58; code++ {
					check.Equal(t, m.Call(scaleKey, 1), 0)
					now := min(code, 55)
					check.Equal(t, m.Word(Zoom), now)
					check.Equal(t, seen, fmt.Sprintf("SPAN %g kHz", float64(Span(now))/1000))
				}
				m.Call(spanKnob, -100)
				check.Equal(t, m.Read(Settings, 0x60), before) // nothing else was touched
				m.Put(Zoom, 0xFFFFFFFF)                        // the upper bytes are for something else: MORE in menu.h
				m.Call(spanKnob, 1)
				check.Equal(t, m.Uint(Zoom), 0xFFFFFF29)
				for _, old := range []int{1, 26, 39, 40} { // a span of a version before V1.107 is stock's now
					m.PutByte(Zoom, old)
					m.Call(spanKnob, 0)
					check.Equal(t, seen, "SPAN 48 kHz")
					m.Call(spanKnob, 1)
					check.Equal(t, seen, "SPAN 40 kHz")
					check.Equal(t, m.Byte(Zoom), 41)
				}
			})
		}
	}
}

// band has what the passband depends on.
type band struct{ code, mode, pitch, low, high, rit, transmit int }

// painted runs the real painter with the graphics library stubbed; it returns the columns of the passband's rectangle, or nothing.
func painted(t *testing.T, b band, patches ...string) []int {
	t.Helper()
	m, rects := NewFilters(t, FilterView{}, patches...), [][]int{}
	m.Put(Zoom, b.code)
	m.Put(Offsets, 0xFFFF0000|b.rit&0xFFFF) // the high half is what stock leaves there
	m.Write(0x200058C0, slices.Concat(emu.Words(1), emu.Bytes(1, b.transmit, 0, b.mode), emu.Words(0, 0, b.pitch, 0, 0, 0, 0, b.high, b.low, 0), make([]byte, 20)))
	nothing := func([4]int) int { return 0 }
	m.StubAll(0x08014000, 0x080161EA, nothing)
	m.Stub(0x080161EC, func(r [4]int) int { rects = append(rects, []int{int(int32(r[0])), int(int32(r[2]))}); return 0 })
	m.StubAll(0x080161EE, 0x0801E000, nothing)
	if m.Has("paint") {
		m.Call("paint", 0x200058C0)
	} else {
		m.Call(0x0800955C, 0x200058C0)
	}
	check.Equal(t, []int{m.Word(0x200058E4), m.Word(0x200058E8), m.Word(0x200058D0), m.Byte(0x200058C7)}, []int{b.high, b.low, b.pitch, b.mode})
	if len(rects) == 0 {
		return nil
	}
	return rects[0]
}

func clamp(v, low, high float64) float64 { return max(low, min(high, v)) }

func TestPassbandIsDrawnToScale(t *testing.T) {
	t.Parallel()
	for _, b := range []band{{0, 2, 700, 300, 3000, 0, 0}, {0, 0, 700, 300, 3000, 0, 0}, {0, 4, 700, 450, 950, 0, 0}, {0, 5, 700, 450, 950, 0, 0},
		{0, 4, 1000, 900, 1100, 0, 0}, {0, 6, 700, -4500, 9000, 0, 0}} {
		check.Each(t, b, func(t *testing.T) {
			stock := painted(t, b, "head")
			check.That(t, stock != nil, "stock draws nothing")
			check.Equal(t, painted(t, b, "zoom-head"), stock)
			low, high := b.low, b.high
			switch b.mode {
			case LSB, CWR:
				low, high = -high, -low
			case FM:
				low = -high
			}
			dial := map[int]int{CW: b.pitch, CWR: -b.pitch, FM: -100}[b.mode]
			for _, b.code = range Codes()[1:] {
				at := func(hz int) float64 { return 80 + float64((hz-dial)*160)/float64(Span(b.code)) }
				got, want := painted(t, b, "zoom-head"), []float64{at(low), at(high)}
				if math.Abs(want[0]-80) < 0.5 && math.Abs(want[1]-80) < 0.5 { // stock's painter never draws less than two columns
					check.Equal(t, got, []int{80, 81})
					continue
				}
				for n := range want {
					check.Near(t, float64(got[n]), clamp(want[n], 0, 159), 0.5, b.code)
				}
				if (b.mode == CW || b.mode == CWR) && got[0] > 0 {
					check.Equal(t, got[0]+got[1], 160) // these are as wide on both sides of the dial
				}
			}
		})
	}
}

func TestPassbandFollowsRIT(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{LSB, USB, CW, CWR, FM, AM} {
		check.Each(t, mode, func(t *testing.T) {
			b := band{mode: mode, pitch: 700, low: 450, high: 950}
			within := 1.7
			if mode > CWR {
				b.low, b.high = -3000, 3000
			}
			if mode == AM {
				within = 2.7 // stock draws the AM band a pixel further left
			}
			for _, b.code = range []int{0, 45, 55} {
				b.rit, b.transmit = 0, 0
				still := painted(t, b, "zoom-head")
				for _, b.rit = range []int{-500, -200, 60, 500} {
					b.transmit = 0
					moved, shift := painted(t, b, "zoom-head"), float64(b.rit*160)/float64(Span(b.code))
					if moved == nil { // it is beyond the edge of the screen
						at := float64(still[0]) + shift
						check.That(t, b.code == 55 && !(-1 < at && at < float64(160-(still[1]-still[0]))), "%+v is not drawn", b)
						continue
					}
					for n, a := range still {
						if b.code == 0 {
							check.That(t, a == 0 || a == 160 || math.Abs(float64(moved[n])-clamp(float64(a)+shift, 0, 160)) <= within, "%+v: %v, %v", b, still, moved)
						} else if 0 < a && a < 159 { // in one piece with the receive line
							check.Equal(t, moved[n], max(0, min(159, a+Column(b.rit, b.code, 0)-80)), b)
						}
					}
					b.transmit = 1
					check.Equal(t, painted(t, b, "zoom-head"), still, b)
				}
			}
		})
	}
}

// With a pitch of 700, 800 Hz to either side are on the screen.
func TestAPassbandBeyondTheScreenIsNotDrawn(t *testing.T) {
	t.Parallel()
	for edges, want := range map[[2]int][]int{{1700, 1800}: nil, {-500, -400}: nil, {1450, 1800}: {155, 159}} {
		check.Equal(t, painted(t, band{code: 55, mode: CW, pitch: 700, low: edges[0], high: edges[1]}, "zoom-head"), want, edges)
	}
}

// ---- the grid ----

func zoomed(t *testing.T, code, mode, pitch int, patches ...string) *emu.Head {
	t.Helper()
	if len(patches) == 0 {
		patches = []string{"zoom-head"}
	}
	h := emu.NewHeadIn(t, emu.Boot{Mode: mode, Pitch: pitch, Freq: 14_025_000}, patches...)
	h.Put(Zoom, code)
	return h
}

// upright has the columns of the grid's upright lines, and of the orange one, from a row without anything else.
func upright(h *emu.Head) (columns []int) {
	h.T.Helper()
	for x, c := range Fresh(h, 0, false)[76+20] {
		if c == GridLine || c == GridLit || c == Orange {
			columns = append(columns, x)
		}
	}
	return columns
}

// A line every 200 Hz, 500 Hz, 1, 2 or 5 kHz, a whole number of pixels apart, and one where the dial is.
func TestTheGridIsInRoundNumbers(t *testing.T) {
	t.Parallel()
	for mode := range 8 {
		check.Each(t, mode, func(t *testing.T) {
			var every []int
			for _, code := range Codes()[1:] {
				h := zoomed(t, code, mode, 700)
				lines := upright(h)
				apart := lines[1] - lines[0]
				for n := range lines[1:] {
					check.Equal(t, lines[n+1]-lines[n], apart, code)
				}
				check.That(t, slices.Contains(lines, 80) && 0 < lines[0] && lines[0] <= apart && lines[len(lines)-1]+apart >= 160 && 16 <= apart && apart <= 32, "%v", lines)
				check.Equal(t, apart*Span(code)%160, 0)
				every = append(every, apart*Span(code)/160)
				h.Put(Offsets, 0xFFFF0000|-130&0xFFFF) // RIT: the grid stays
				check.Equal(t, upright(h), lines)
			}
			check.Equal(t, slices.Compact(every), []int{5000, 2000, 1000, 500, 200})
		})
	}
}

func TestTheGridOf48KHzIsStocks(t *testing.T) {
	t.Parallel()
	for mode := range 8 {
		check.Each(t, mode, func(t *testing.T) {
			stock, ours, old := zoomed(t, 0, mode, 700, "head"), zoomed(t, 0, mode, 700), zoomed(t, 26, mode, 700) // 26: 4.6 kHz up to V1.106
			for _, h := range []*emu.Head{stock, ours, old} {
				upright(h)
			}
			check.That(t, *ours.LCD == *old.LCD, "an old span is not stock's")
			check.Equal(t, ColumnsWhere(0, Differs(ours.LCD, stock.LCD)), []int{int(80 + float64(StationAt(mode, 700))/300)})
		})
	}
}

// A frequency that goes up by one pixel's worth goes one column to the right, wherever it is, and a smaller step never skips one.
func TestWhatIsDrawnMovesEvenly(t *testing.T) {
	t.Parallel()
	for _, code := range Codes()[1:] {
		check.Each(t, code, func(t *testing.T) {
			h, span := zoomed(t, code, CW, 700), Span(code)
			steps, pixels := span, 160 // Hz, columns: the least that is a whole number of both
			for a, b := span, 160; ; a, b = b, a%b {
				if b == 0 {
					steps, pixels = span/a, 160/a
					break
				}
			}
			by := 1171
			if span < 5000 {
				by = 137
			}
			for hz := -span; hz < span; hz += by {
				at := h.Call("column", hz)
				check.Equal(t, at, Column(hz, code, 700), hz)
				check.Equal(t, h.Call("column", hz+steps), at+pixels, hz)
			}
			last := h.Call("column", -610)
			for hz := -600; hz < 600; hz += 10 {
				now := h.Call("column", hz)
				check.Between(t, now-last, 0, 1, hz)
				last = now
			}
			for _, hz := range []int{0, 10, 50, 100, 250, 1500} {
				want := (2*hz*160 + span) / (2 * span)
				check.Equal(t, []int{h.Call("pixels", hz), h.Call("pixels", -hz)}, []int{want, -want}, hz)
			}
		})
	}
}

// Both units: the peak of the main unit's picture, in the column where the head has a line.
func TestAStationSoManyLinesAwayIsOnItsLine(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{USB, CW, CWR, FM} {
		check.Each(t, mode, func(t *testing.T) {
			for n := 1; n < 16; n += 3 {
				code := Codes()[n]
				lines := upright(zoomed(t, code, mode, 700))
				for _, x := range []int{lines[1], 80, lines[len(lines)-2]} {
					hz := float64(StationAt(mode, 700)) + float64((x-80)*Span(code))/160
					check.Equal(t, ArgMax(NewScope(t, View{Code: code, Mode: mode}).Show(Tone(hz, 1e-2))), x, code)
				}
			}
		})
	}
}

// Both units together: a signal in the middle of the real passband is drawn in the middle of the painted one.
func TestWhatYouHearIsWhatThePassbandShows(t *testing.T) {
	t.Parallel()
	for mode, edges := range map[int][2]int{USB: {300, 2700}, CW: {600, 800}, CWR: {600, 800}, FM: {-1000, 1000}} {
		for _, code := range []int{0, 45, 50, 53} {
			check.Each(t, name(mode, " ", code), func(t *testing.T) {
				heard := float64(edges[0]+edges[1]) / 2 // from the receiver's center, wherever RIT put it
				if mode == CWR {
					heard = -heard
				}
				for _, rit := range []int{-500, 0, 350} {
					p := painted(t, band{code: code, mode: mode, pitch: 700, low: edges[0], high: edges[1], rit: rit}, "zoom-head", "filter-head")
					got, within := float64(ArgMax(NewScope(t, View{Code: code, Mode: mode, RIT: rit}).Show(Tone(heard, 1e-2)))), 1.0
					if code == 0 {
						got, within = got+0.5, 2
					}
					if p[0] > 0 && p[1] < 159 {
						check.Near(t, got, float64(p[0]+p[1])/2, within, rit)
					}
				}
			})
		}
	}
}

// ---- the transmit line ----

func TestLineMarksTheTransmitFrequency(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ mode, pitch, offset int }{{USB, 700, 0}, {CW, 700, 700}, {CW, 400, 400}, {CWR, 700, -700}, {FM, 700, -100}} {
		for _, code := range []int{0, 45, 50, 55} {
			check.Each(t, name(c, code), func(t *testing.T) {
				want := 80
				if code == 0 {
					want = int(80 + float64(c.offset)/300)
				}
				for _, rit := range []int{0, 500, -500} { // which leaves it alone
					h := zoomed(t, code, c.mode, c.pitch)
					h.Put(Offsets, rit&0xFFFF)
					check.Equal(t, []int{LineAt(h, false), LineAt(h, true)}, []int{want, want}, rit)
				}
			})
		}
	}
}

func shown(column int) int {
	if column < 0 || column >= 160 {
		return NoLine
	}
	return column
}

func TestLineFollowsTheOtherVFOInSplit(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{0, 3000}, {0, -20000}, {45, 1000}, {45, -2000}, {0, 30000}, {55, 5000}, {55, -5000}, {0, 10_000_000}} {
		check.Each(t, c, func(t *testing.T) {
			code, up := c[0], c[1]
			h := zoomed(t, code, CW, 700)
			h.Put(Settings+0x14, 14_025_000+up)
			check.Equal(t, LineAt(h, false), int(Middle(code, 700)), "split is off")
			h.Put(Settings+0x24, h.Word(Settings+0x24)|2)
			check.Equal(t, LineAt(h, false), shown(Column(up, code, 700)))
			check.Equal(t, LineAt(h, true), int(Middle(code, 700)), "the radio is tuned to it now")
		})
	}
}

func TestEverythingButTheLineIsStock(t *testing.T) {
	t.Parallel()
	stock, ours := zoomed(t, 0, USB, 700, "head"), zoomed(t, 0, USB, 700)
	check.Equal(t, ColumnsWhere(0, Differs(Fresh(stock, 5, false), Fresh(ours, 5, false))), []int{80})
}

// ---- the receive line ----

type tuning struct {
	code, mode, rit, xit, pitch int
	split                       []int // how far away the other VFO is, or nothing
	cw                          []int // both windows of the CW filter, Hz from the dial
	transmit                    bool
}

// linesAt is where the receive frequency belongs, and the columns of the light blue and of the orange line in the picture.
func linesAt(t *testing.T, v tuning) (x int, blue, orange []int) {
	t.Helper()
	if v.pitch == 0 {
		v.pitch = 700
	}
	h := zoomed(t, v.code, v.mode, v.pitch)
	h.Put(Offsets, 2*v.xit<<16|v.rit&0xFFFF)
	if v.split != nil {
		h.Put(Settings+0x14, 14_025_000+v.split[0])
		h.Put(Settings+0x24, h.Word(Settings+0x24)|2)
	}
	if v.cw != nil {
		(&Filters{Machine: h.Machine}).SetWindows(ClassCW, v.cw...)
	}
	p := Fresh(h, 5, v.transmit)
	return Column(v.rit, v.code, StationAt(v.mode, v.pitch)), ColumnsWhere(8, Is(p, SkyBlue)), ColumnsWhere(8, Is(p, Orange)) // labels cover part
}

func TestALineAtTheReceiveFrequencyWhileXITIsOn(t *testing.T) {
	t.Parallel()
	for mode := range 8 {
		for _, code := range []int{0, 45, 50, 55} {
			check.Each(t, name(mode, " ", code), func(t *testing.T) {
				for _, o := range [][2]int{{0, 300}, {0, -500}, {400, -20}, {-500, 10}} {
					x, blue, orange := linesAt(t, tuning{mode: mode, code: code, rit: o[0], xit: o[1]})
					if shown(x) == NoLine {
						check.Equal(t, len(blue), 0, o)
					} else if len(blue) > 0 || !slices.Equal(orange, []int{x}) { // the orange line is on top
						check.Equal(t, blue, []int{x}, o)
					}
				}
			})
		}
	}
}

// As the owner has it: CW tone 390, center 290, width 450. The middle of the passband is 75 Hz lower.
func TestItStaysWhereTheDialWasWhateverTheFilterIs(t *testing.T) {
	t.Parallel()
	for _, cw := range [][]int{{-300, 150}, {-50, 50}, {0, 500}, {-300, -100}} {
		check.Each(t, cw, func(t *testing.T) {
			for _, code := range []int{48, 50, 53, 55} {
				_, _, before := linesAt(t, tuning{mode: CW, code: code, pitch: 390, cw: cw})
				for _, xit := range []int{60, -200, 500} {
					x, blue, orange := linesAt(t, tuning{mode: CW, code: code, xit: xit, pitch: 390, cw: cw})
					check.Equal(t, []int{x}, before)
					check.That(t, slices.Equal(blue, before) || slices.Equal(orange, before), "blue at %v, orange at %v", blue, orange)
				}
			}
		})
	}
}

func TestTheReceiveLineIsOnlyThereWhileTheRadioTransmitsSomewhereElse(t *testing.T) {
	t.Parallel()
	at := func(v tuning) (int, []int) {
		v.code, v.mode = 50, CW
		x, blue, _ := linesAt(t, v)
		return x, blue
	}
	for _, v := range []tuning{{}, {rit: 120, xit: 120}, {rit: -500, xit: -500}, {split: []int{250}, rit: 250}} { // in the last the other VFO is where the receiver is
		_, blue := at(v)
		check.Equal(t, len(blue), 0, v)
		if v.split == nil {
			v.split = []int{0}
			_, blue = at(v)
			check.Equal(t, len(blue), 0, v)
		}
	}
	for _, v := range []tuning{{xit: 250}, {rit: 250}, {rit: 250, xit: -250}, {split: []int{1500}}, {split: []int{-1500}}, {split: []int{30_000}}, {split: []int{250}, rit: -250}} {
		x, blue := at(v)
		check.Equal(t, blue, []int{x}, v)
		v.transmit = true
		_, blue = at(v)
		check.Equal(t, len(blue), 0, "the receiver is off")
	}
}

// The same picture as without XIT, but for the two lines and the X with its number.
func TestTheLinesChangeNothingElse(t *testing.T) {
	t.Parallel()
	var pictures []*emu.Picture
	for _, xit := range []int{0, 500} {
		h := zoomed(t, 50, CW, 700)
		h.Put(Offsets, 2*xit<<16)
		pictures = append(pictures, Fresh(h, 5, false))
	}
	_, blue, orange := linesAt(t, tuning{code: 50, mode: CW, xit: 500})
	_, _, before := linesAt(t, tuning{code: 50, mode: CW})
	for _, x := range ColumnsWhere(0, Differs(pictures[0], pictures[1])) {
		check.That(t, slices.Contains(slices.Concat(blue, orange, before), x), "column %d is another one", x)
	}
}
