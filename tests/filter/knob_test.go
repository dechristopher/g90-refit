// Package filter tests the filter knob: stock's way, width and center, and the two edges.
package filter

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// modes has one mode of each class of filters, and widths what stock begins with.
var (
	modes  = map[int]int{ClassSSB: USB, ClassDigital: UData, ClassCW: CW, ClassNFM: FM, ClassAM: AM}
	widths = map[int]int{ClassSSB: 2700, ClassDigital: 3000, ClassCW: 500, ClassNFM: 9000, ClassAM: 6000}
)

const (
	filterKey, resetKey = 0x0800B090, 0x0800B0D0
	toneKnob            = 0x0800B614
	popup               = 0x08009A54
	saved               = -0x55AB // the first half word of settings that are
)

func width(e [2]int) int { return e[1] - e[0] }

// Every knob move gives the same filters and the same label arguments as the stock image.
func TestStockModeIsUnchanged(t *testing.T) {
	t.Parallel()
	moves := slices.Concat([]int{0, 1, 1, 1, 0, -1, -1, 0}, slices.Repeat([]int{1}, 40), []int{0}, slices.Repeat([]int{-1}, 70), []int{5, -5})
	for class, mode := range modes {
		a, b := NewFilters(t, FilterView{Mode: mode}, "head"), NewFilters(t, FilterView{Mode: mode}, "filter-head")
		a.Quiet()
		b.Quiet()
		for _, clicks := range moves {
			a.Knob(clicks)
			b.Knob(clicks)
			check.Equal(t, b.Windows(class), a.Windows(class))
			check.Equal(t, b.Read(0x200071A8, 0x18), a.Read(0x200071A8, 0x18))
		}
		for _, key := range []int{filterKey, resetKey} {
			a.Call(key, 0)
			b.Call(key, 0)
			check.Equal(t, b.Windows(class), a.Windows(class))
		}
		check.Equal(t, []string{b.Label(false), b.Label(true)}, []string{"B1234", "> B1234"})
	}
}

func TestSimpleWidthKeepsTheCenter(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 1})
	var seen []int
	for n := range 52 {
		if n < 12 {
			m.Knob(-1)
		} else {
			m.Knob(1)
		}
		e := m.Edges(ClassCW)
		check.Near(t, float64(e[0]+e[1]), 0, 50) // within 25 Hz of the center
		seen = append(seen, width(e))
	}
	check.Equal(t, seen[:12], []int{450, 400, 350, 300, 250, 200, 150, 100, 50, 50, 50, 50})
	var want []int
	for w := 100; w <= 1000; w += 50 {
		want = append(want, w)
	}
	check.Equal(t, seen[12:36], append(want, 1100, 1200, 1300, 1350, 1350))
	m.KnobTimes(14, -1) // 1300, 1200, 1100, 1000, 950 .. 500
	check.Equal(t, m.Edges(ClassCW), [2]int{-250, 250})
}

func TestSimpleCenterKeepsTheWidth(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 1})
	m.KnobTimes(6, -1) // 200 Hz wide
	m.Knob(0)          // press: now the knob sets the center
	check.Equal(t, m.Label(true), "> C700")
	for n := 1; n < 4; n++ {
		m.Knob(1)
		check.Equal(t, m.Edges(ClassCW), [2]int{-100 + 50*n, 100 + 50*n})
	}
	check.Equal(t, []string{m.Label(true), m.Label(false)}, []string{"> C850", "W1234"})
	m.KnobTimes(60, -1)
	check.Equal(t, m.Edges(ClassCW), [2]int{50 - 700, 250 - 700}) // stops with its lower edge at 50 Hz audio
	m.Knob(1)
	check.Equal(t, m.Edges(ClassCW), [2]int{100 - 700, 300 - 700}) // and comes back at once
	for range 60 {
		m.Knob(1)
		check.Equal(t, width(m.Edges(ClassCW)), 200)
	}
	check.Equal(t, m.Edges(ClassCW), [2]int{500, 700})
	m.Knob(0)
	check.Equal(t, m.Label(true), "> W1234")
}

func TestSimpleSSB(t *testing.T) {
	t.Parallel()
	for _, class := range []int{ClassSSB, ClassDigital} {
		m := NewSimple(t, FilterView{Simple: 1, Mode: modes[class]})
		e := m.Edges(class)
		m.KnobTimes(9, -1)
		check.Equal(t, m.Edges(class), [2]int{e[0] + 450, e[1] - 450})
		m.Knob(0)
		m.Knob(3) // a fast turn moves several steps
		check.Equal(t, m.Edges(class), [2]int{e[0] + 600, e[1] - 300})
		m.KnobTimes(99, 5)
		check.Equal(t, m.Edges(class)[1], 4600)
		m.KnobTimes(99, -5)
		check.Equal(t, m.Edges(class)[0], 50)
	}
}

func TestSimpleAMAndFMOnlyChangeWidth(t *testing.T) {
	t.Parallel()
	for _, class := range []int{ClassNFM, ClassAM} {
		m := NewSimple(t, FilterView{Simple: 1, Mode: modes[class]})
		for _, clicks := range []int{1, 0, 1, -1, -1, 0, -1, 9} {
			m.Knob(clicks)
			e := m.Edges(class)
			check.That(t, e[0] == -e[1] && width(e) <= widths[class], "%v", e)
		}
		check.Equal(t, m.Label(true), "> W1234")
	}
}

func TestEdgesMoveOneAtATime(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 2, Mode: USB})
	check.Equal(t, []string{m.Label(true), m.Label(false)}, []string{"> L300", "300-3000"})
	for _, c := range [][2]int{{1, 350}, {1, 400}, {-1, 350}, {-3, 200}, {-1, 150}, {-5, 50}, {-1, 50}, {2, 150}} {
		m.Knob(c[0])
		check.Equal(t, m.Edges(ClassSSB), [2]int{c[1], 3000})
		check.Equal(t, m.Label(true), fmt.Sprintf("> L%d", c[1]))
	}
	m.Knob(0) // press: now the high end
	for _, c := range [][2]int{{-1, 2900}, {-1, 2800}, {3, 3100}, {5, 3600}, {5, 4100}, {5, 4600}, {1, 4600}, {-1, 4500}} {
		m.Knob(c[0])
		check.Equal(t, m.Edges(ClassSSB), [2]int{150, c[1]})
		check.Equal(t, []string{m.Label(true), m.Label(false)}, []string{fmt.Sprintf("> H%d", c[1]), fmt.Sprintf("150-%d", c[1])})
	}
	m.Knob(0)
	check.Equal(t, m.Label(true), "> L150")
}

func TestEdgesAreShownAsYouHearThem(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 2, Pitch: 650})
	check.Equal(t, []string{m.Label(true), m.Label(false)}, []string{"> L400", "400-900"})
	m.Knob(0)
	m.Knob(1)
	check.Equal(t, m.Edges(ClassCW), [2]int{-250, 300})
	check.Equal(t, m.Label(true), "> H950")
	check.Equal(t, Heard(m.Sent()), [2]int{400, 950}) // and that is what the main unit gets
}

// limits are how far the edges can go.
func limits(class, pitch int) (bottom, top int) {
	if class == ClassCW {
		return max(-700, 50-pitch/50*50), 700
	}
	return 50, 4600
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func eachClassAndPitch(t *testing.T, f func(t *testing.T, class, pitch int)) {
	for _, class := range []int{ClassSSB, ClassDigital, ClassCW} {
		for _, pitch := range []int{300, 550, 700, 1100} {
			check.Each(t, fmt.Sprint(class, " ", pitch), func(t *testing.T) { f(t, class, pitch) })
		}
	}
}

// At random: the other one never moves. Steps are 50 Hz, and 100 above 1 kHz if the passband is wider than that, too.
func TestAnEdgeOnlyStopsAtALimit(t *testing.T) {
	t.Parallel()
	eachClassAndPitch(t, func(t *testing.T, class, pitch int) {
		m, r := NewSimple(t, FilterView{Simple: 2, Mode: modes[class], Pitch: pitch}), emu.Rand(pitch+class)
		bottom, top := limits(class, pitch)
		selected, steps := 0, map[int]bool{}
		for range 150 {
			if r.Float64() < 0.3 {
				m.Knob(0)
				selected ^= 1
			}
			clicks := 2*r.IntN(2) - 1
			for range []int{1, 3, 30}[r.IntN(3)] {
				before := m.Edges(class)
				m.Knob(clicks)
				after := m.Edges(class)
				ends := [2]int{bottom, before[1] - 50}
				if selected == 1 {
					ends = [2]int{before[0] + 50, top}
				}
				was, now := before[selected], after[selected]
				step := now - was
				check.Equal(t, after[1-selected], before[1-selected], "the other edge")
				check.Between(t, now, ends[0], ends[1])
				check.Equal(t, now%50, 0)
				if step == 0 {
					check.Equal(t, now, ends[(clicks+1)/2])
					continue
				}
				check.That(t, step*clicks > 0, "the edge goes the other way")
				edge, wide, size := max(was, now), max(width(before), width(after)), step*clicks
				check.That(t, size == 50 || edge > 1000 && wide > 1000 && size == 100 && now%100 == 0, "from %v to %v", before, after)
				check.That(t, size == 100 || edge <= 1000 || wide <= 1050 || (was%100+100)%100 == 50 || now == ends[0] || now == ends[1], "from %v to %v", before, after)
				steps[size] = true
			}
		}
		want := map[int]bool{50: true, 100: true}
		if class == ClassCW {
			delete(want, 100)
		}
		check.Equal(t, steps, want)
	})
}

// At random: width always moves unless it is at its limit. Center does unless an edge of the passband is, and keeps the width.
func TestTheKnobOnlyStopsAtALimit(t *testing.T) {
	t.Parallel()
	eachClassAndPitch(t, func(t *testing.T, class, pitch int) {
		m, r := NewSimple(t, FilterView{Simple: 1, Mode: modes[class], Pitch: pitch}), emu.Rand(pitch+class)
		bottom, top := limits(class, pitch)
		center := func(e [2]int) int { return e[0] + width(e)/100*50 }
		selected := false
		for range 120 {
			if r.Float64() < 0.3 {
				m.Knob(0)
				selected = !selected
			}
			up := r.IntN(2) == 1
			for range []int{1, 3, 30}[r.IntN(3)] {
				a := m.Edges(class)
				m.Knob(2*b2i(up) - 1)
				b := m.Edges(class)
				check.That(t, bottom <= b[0] && b[0] < b[1] && b[1] <= top && width(b)%50 == 0, "%v", b)
				ok := false
				switch {
				case selected && up:
					ok = width(a) == width(b) && (center(b)-center(a) == 50 || a[1] == top && b[1] == top)
				case selected:
					ok = width(a) == width(b) && (center(b)-center(a) == -50 || a[0] == bottom && b[0] == bottom)
				case up:
					ok = width(b) > width(a) || width(b) == top-bottom
				default:
					ok = width(b) < width(a) || width(b) == 50
				}
				check.That(t, ok, "center %v, up %v: from %v to %v", selected, up, a, b)
			}
		}
	})
}

func TestAMAndFMHaveAWidthInEdgesMode(t *testing.T) {
	t.Parallel()
	for _, class := range []int{ClassNFM, ClassAM} {
		a, b := NewSimple(t, FilterView{Simple: 2, Mode: modes[class]}), NewSimple(t, FilterView{Simple: 1, Mode: modes[class]})
		for _, clicks := range []int{1, 0, 1, -1, -1, 0, -1, 9, -9} {
			a.Knob(clicks)
			b.Knob(clicks)
			check.Equal(t, a.Windows(class), b.Windows(class))
			check.Equal(t, []string{a.Label(true), a.Label(false)}, []string{"> W1234", "W1234"})
		}
	}
}

// choose is what the menu does.
func choose(m *Filters, mode int) {
	m.PutByte(FilterMode, mode)
	m.Call("mode_chosen", m.Word(FilterMode))
}

func TestFromSimpleToEdgesAndBackKeepsThePassband(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 1, Mode: USB})
	m.Knob(-3)
	m.Knob(0)
	m.Knob(4)
	want := m.Edges(ClassSSB)
	for _, mode := range []int{2, 1, 2, 1} {
		choose(m, mode)
		check.Equal(t, m.Edges(ClassSSB), want)
	}
}

func TestACenterThatWasPushedAlongCountsUntilAnEdgeIsSet(t *testing.T) {
	t.Parallel()
	for touched, want := range map[bool][2]int{false: {-600, 100}, true: {-550, 150}} {
		m := NewSimple(t, FilterView{Simple: 1})
		m.Knob(0)
		m.Knob(-5)
		check.Equal(t, m.Edges(ClassCW), [2]int{-500, 0})
		m.Knob(0)
		m.Knob(4)
		m.Knob(4)
		check.Equal(t, m.Edges(ClassCW), [2]int{-650, 250}) // pushed up by 50 Hz
		if touched {                                        // "Filter Low" on the other knob
			m.Call("filter_step", 1, 2)
			m.Call("filter_step", -1, 2)
		}
		check.Equal(t, m.Edges(ClassCW), [2]int{-650, 250})
		m.Knob(-4)
		check.Equal(t, m.Edges(ClassCW), want)
	}
}

// ---- the CW tone ----

func tone(m *Filters) int { return m.Word(CWTone) >> 4 & 0xFFF }

// setTone turns the stock CW tone setting to hz, or as far as it goes.
func setTone(m *Filters, hz int) int {
	m.Stub(popup, func([4]int) int { return 0 })
	m.PutByte(0x20006D1E, 1) // the popup is on its second page: tone
	for {
		now := tone(m)
		if now == hz {
			return now
		}
		m.Call(toneKnob, 2*b2i(hz > now)-1)
		if tone(m) == now {
			return now
		}
	}
}

func TestEdgesFollowTheTone(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 2})
	m.Knob(-2)
	check.Equal(t, m.Edges(ClassCW), [2]int{-350, 250})
	check.Equal(t, m.Label(false), "350-950")
	check.Equal(t, setTone(m, 600), 600)
	check.Equal(t, m.Edges(ClassCW), [2]int{-350, 250})
	check.Equal(t, m.Label(false), "250-850")
}

// Seen on the radio: with the passband low and the tone then lowered, neither width nor center could be changed.
func TestALowerToneDoesNotFreezeTheFilter(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 1})
	m.Knob(0)
	m.KnobTimes(8, -1)
	check.Equal(t, m.Edges(ClassCW), [2]int{-650, -150}) // 50 to 550 Hz with a tone of 700
	m.Put(CWTone, 500<<4)                                // as if something else had set it
	for _, selected := range []int{1, 0} {
		m.Put(m.Table(ClassCW), selected)
		for _, clicks := range []int{1, 1, -1} {
			before := m.Edges(ClassCW)
			m.Knob(clicks)
			after := m.Edges(ClassCW)
			check.That(t, after != before && after[0] >= 50-500, "from %v to %v", before, after)
		}
	}
}

func TestTheFilterFollowsTheTone(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 1})
	m.Knob(0)
	m.KnobTimes(8, -1)
	check.Equal(t, setTone(m, 500), 500)
	check.Equal(t, m.Edges(ClassCW), [2]int{-450, 50}) // still 50 to 550 Hz
	stock := NewFilters(t, FilterView{}, "filter-head")
	setTone(stock, 500)
	check.Equal(t, stock.Edges(ClassCW), [2]int{-250, 250}) // stock mode, and filters that fit, stay as they are
}

func TestCWToneRange(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		patches []string
		lowest  int
	}{{[]string{"head"}, 500}, {[]string{"tone-head"}, 300}, {[]string{"filter-head", "tone-head"}, 300}} {
		m := NewFilters(t, FilterView{}, c.patches...)
		m.Put(CWTone, 0xABCD0007|700<<4)
		check.Equal(t, []int{setTone(m, 100), setTone(m, 1200), setTone(m, 700)}, []int{c.lowest, 1100, 700})
		check.Equal(t, m.Uint(CWTone), 0xABCD0007|700<<4) // the neighboring settings are untouched
		check.Equal(t, m.Edges(ClassCW), [2]int{-250, 250})
	}
	m := NewSimple(t, FilterView{Simple: 1, Pitch: 300})
	m.Knob(1)
	m.Knob(1)
	check.Equal(t, Heard(m.Sent()), [2]int{50, 650}) // 600 wide: the center moved up
}

func TestWidthGivesTheCenterBack(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 1})
	m.Knob(0)
	m.KnobTimes(6, 1)
	check.Equal(t, m.Edges(ClassCW), [2]int{50, 550}) // center 1000 Hz
	m.Knob(0)
	m.KnobTimes(30, 1)
	check.Equal(t, m.Edges(ClassCW), [2]int{-650, 700})
	for width(m.Edges(ClassCW)) > 500 {
		m.Knob(-1)
	}
	check.Equal(t, m.Edges(ClassCW), [2]int{50, 550})
}

func TestSimpleResetKeys(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{1, 2} {
		for _, key := range []int{filterKey, resetKey} {
			m := NewSimple(t, FilterView{Simple: mode})
			m.Knob(-4)
			m.Call(key, 0)
			check.Equal(t, m.Edges(ClassCW), [2]int{-250, 250})
		}
	}
}

// ---- what is sent, and what is saved ----

func TestMainUnitGetsTheEdgesAndZoomButNotTheModeFlag(t *testing.T) {
	t.Parallel()
	m := NewSimple(t, FilterView{Simple: 1})
	m.Knob(-4) // 300 Hz around 700
	m.Put(Zoom, 26)
	frame := m.Sent()
	check.Equal(t, Heard(frame), [2]int{550, 850})
	check.Equal(t, emu.AsWords(frame[0x58:0x5C]), []int{26})
	check.That(t, emu.AsWords(frame[0x5C:0x60])[0] != 1, "the CRC goes here")
}

func TestSettingsSurviveAPowerCycleAndGoingBackToStock(t *testing.T) {
	t.Parallel()
	both := []string{"zoom-head", "filter-head"}
	m := NewFilters(t, FilterView{Simple: 1}, both...)
	m.Quiet()
	m.PutHalf(Settings, saved)
	m.Knob(0)
	m.Knob(-5)
	m.Put(Zoom, 30)
	again := m.PowerCycle(both...)
	check.Equal(t, m.Edges(ClassCW), [2]int{-100, 150})
	check.Equal(t, again.Edges(ClassCW), [2]int{-100, 150})
	check.Equal(t, again.Edges(ClassSSB), [2]int{300, 3000})
	check.Equal(t, []int{again.Word(Zoom), again.Word(FilterMode)}, []int{30, 1})
	stock := m.PowerCycle("head") // stock firmware puts its own window back
	check.Equal(t, stock.Windows(ClassCW)[3:], []int{-250, 250, -250, 250})
	choose(m, 2)
	m.Knob(0)
	m.Knob(2)
	again = m.PowerCycle(both...)
	check.Equal(t, again.Edges(ClassCW), [2]int{-100, 250})
	check.Equal(t, again.Byte(FilterMode), 2)
	check.Equal(t, again.Label(true), "> H950")
}

func TestBadSavedValues(t *testing.T) {
	t.Parallel()
	for _, junk := range []int{3, 0xFFFFFFFF} {
		m := NewFilters(t, FilterView{Simple: junk}, "filter-head")
		m.PutHalf(Settings, saved)
		check.Equal(t, m.PowerCycle("filter-head").Byte(FilterMode), 0)
		m.Put(FilterMode, 1)
		for class, bad := range map[int][2]int{ClassCW: {17, 99}, ClassSSB: {3000, 300}, ClassAM: {-100, 4500}, ClassNFM: {math.MinInt32, math.MaxInt32}} {
			m.SetWindows(class, bad[0], bad[1])
		}
		again := m.PowerCycle("filter-head")
		for class := range modes {
			check.Equal(t, width(again.Edges(class)), widths[class], class)
		}
	}
}

func TestSwitchingModesFromTheMenu(t *testing.T) {
	t.Parallel()
	m := NewFilters(t, FilterView{}, "filter-head")
	m.PutByte(FilterMode+1, 3)                  // the battery is in the next byte
	m.SetWindows(ClassCW, -400, 100, -100, 400) // stock windows slid apart: 200 Hz left
	choose(m, 0)                                // Stock chosen again: nothing changes
	check.Equal(t, m.Windows(ClassCW)[3:], []int{-400, 100, -100, 400})
	choose(m, 1)
	check.Equal(t, m.Edges(ClassCW), [2]int{-100, 100})
	choose(m, 1)
	check.Equal(t, m.Edges(ClassCW), [2]int{-100, 100})
	choose(m, 0)
	check.Equal(t, m.Windows(ClassCW)[3:], []int{-250, 250, -250, 250})
}
