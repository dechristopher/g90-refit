package knobs

import (
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// What the filter knob ("User define") and the volume knob ("User define 2") can set.

// order is that of the functions in the menus.
var (
	order    = []int{0, 6, 7, 8, 9, 10, 11, 14, 15, 16, 1, 2, 5, 4, 3, 12, 13, 17}
	newOnes  = all(On10kHz, OnMicGain)
	bothOnes = []which{"filter", "volume"}
)

// which knob it is.
type which string

func (w which) turn(d *Two, clicks int) {
	d.T.Helper()
	if w == "filter" {
		d.Filter(clicks)
	} else {
		d.Volume(clicks)
	}
}

// ready has the function on this knob, which is ready to set it.
func (w which) ready(t *testing.T, function int, v TwoView) *Two {
	t.Helper()
	if w == "filter" {
		v.Filter = function
		return NewTwo(t, v)
	}
	v.Volume = function
	d := NewTwo(t, v)
	d.Hold(KeyVolume)
	return d
}

// onBoth does it for both knobs.
func onBoth(t *testing.T, f func(t *testing.T, w which)) {
	t.Helper()
	for _, w := range bothOnes {
		check.Each(t, w, func(t *testing.T) { f(t, w) })
	}
}

// forEach does it for both knobs with each of these functions.
func forEach(t *testing.T, functions []int, f func(t *testing.T, w which, n int)) {
	t.Helper()
	for _, w := range bothOnes {
		for _, n := range functions {
			check.Each(t, named(w, n), func(t *testing.T) { f(t, w, n) })
		}
	}
}

var simple = TwoView{}

func TestTheFirstSixAreStillStocks(t *testing.T) {
	t.Parallel()
	for n := range 6 {
		check.Each(t, n, func(t *testing.T) {
			stock, ours := NewKnob(t, without...), NewTwo(t, TwoView{Filter: n, Filters: StockFilters})
			stock.Put(OnFilterKnob, n)
			stock.PutByte(FilterActive, 0)
			before := stock.Config()
			var first map[int]byte
			for i, clicks := range []int{3, -1, 1, 200, -300} {
				stock.Head.Turn(emu.Filter, clicks)
				stock.Passes(2)
				ours.Filter(clicks)
				want := Changes(stock.Config(), before)
				check.Equal(t, Changes(ours.Config(), before), want, clicks)
				check.Equal(t, ours.Word(PopupOf), stock.Word(PopupOf)) // and so does what the dial sets now
				if i == 0 {
					first = want
				}
				check.That(t, len(want) > 0 || i != 0 && i != 3, "stock does nothing")
				check.That(t, i != 3 || len(want) != len(first) || !same(want, first), "200 clicks are like 3")
			}
		})
	}
}

func same(a, b map[int]byte) bool {
	for at, v := range a {
		if b[at] != v {
			return false
		}
	}
	return len(a) == len(b)
}

func TestFrequencySteps(t *testing.T) {
	t.Parallel()
	sizes := map[int]int{On100kHz: 100_000, On10kHz: 10_000, On1kHz: 1000}
	forEach(t, []int{On100kHz, On10kHz, On1kHz}, func(t *testing.T, w which, n int) {
		const start = 14_025_370
		d, hz := w.ready(t, n, TwoView{Freq: start}), sizes[n]
		w.turn(d, 3)
		w.turn(d, -5)
		check.Equal(t, d.Freq(), start-2*hz)
		w.turn(d, -400)
		w.turn(d, 1)
		check.Equal(t, d.Freq(), max(start-402*hz, 500_000)+hz)
		d.Put(Settings+AtFlags, d.Word(Settings+AtFlags)|0x40) // a memory is selected
		before := d.Config()
		w.turn(d, 2)
		check.Equal(t, d.Config(), before)
	})
}

func TestTheTransmitterFollowsAFrequencyStepOutOfTheBand(t *testing.T) {
	t.Parallel()
	d := NewTwo(t, TwoView{Filter: On10kHz, Freq: 14_345_000})
	check.That(t, d.MayTransmit(), "not at first")
	d.Filter(1)
	check.That(t, !d.MayTransmit(), "it may out of the band")
	d.Filter(-1)
	check.That(t, d.MayTransmit(), "not any more")
}

func TestOffsetsGoByTens(t *testing.T) {
	t.Parallel()
	forEach(t, []int{OnRIT, OnXIT}, func(t *testing.T, w which, n int) {
		d := w.ready(t, n, simple)
		value := func() int {
			if n == OnRIT {
				return d.RIT()
			}
			return d.XIT()
		}
		is := func(want int) {
			t.Helper()
			check.Equal(t, value(), want)
			check.Equal(t, d.RIT()+d.XIT(), want, "the other one")
		}
		byDial := func(hz int) {
			if d.Word(PopupOf) != 0 {
				d.Press(KeyDial)
			}
			if n == OnXIT {
				d.Press(KeyFunc)
			}
			d.Hold(KeyDial)
			d.Tune(hz)
			d.Press(KeyDial)
		}
		start := d.Freq()
		for _, c := range [][2]int{{3, 30}, {-7, -40}, {200, 500}, {1, 500}, {-200, -500}, {50, 0}} {
			w.turn(d, c[0])
			is(c[1])
		}
		for _, c := range [][3]int{{43, 1, 50}, {43, -1, 40}, {43, -5, 0}, {-43, 1, -40}, {-43, -1, -50}, {-43, 5, 0}, {7, -1, 0}, {-7, 1, 0}} {
			byDial(c[0] - value())
			is(c[0])
			if w == "volume" {
				d.Hold(KeyVolume)
				is(c[0])
			}
			w.turn(d, c[1])
			is(c[2])
		}
		check.Equal(t, d.Freq(), start)
	})
}

func TestXITFromAKnobCountsForTheEdgeOfTheBand(t *testing.T) {
	t.Parallel()
	d := which("volume").ready(t, OnXIT, TwoView{Freq: 14_349_900})
	check.That(t, d.MayTransmit(), "not at first")
	d.Volume(20)
	check.That(t, !d.MayTransmit(), "it may out of the band")
	d.Volume(-20)
	check.That(t, d.MayTransmit(), "not any more")
}

func TestCWToneAndVolume(t *testing.T) {
	t.Parallel()
	onBoth(t, func(t *testing.T, w which) {
		d := w.ready(t, OnTone, simple)
		others := func() int { return d.Uint(CWTone) >> 16 &^ 0xF0 }
		is := func(want [3]int) {
			t.Helper()
			tone, volume, cut := d.CWSound()
			check.Equal(t, [3]int{tone, volume, cut}, want)
		}
		before := others()
		tone, volume, cut := d.CWSound()
		w.turn(d, 2)
		w.turn(d, -5)
		is([3]int{tone - 30, volume, cut})
		w.turn(d, -200)
		is([3]int{300, volume, cut})
		w.turn(d, 200)
		is([3]int{1100, volume, cut})
		d = w.ready(t, OnCWVolume, simple)
		w.turn(d, -30)
		is([3]int{tone, 0, 0})
		w.turn(d, 4)
		is([3]int{tone, 1, 6}) // 8 %. The tests of the CW volume have them all
		w.turn(d, 31)
		is([3]int{tone, 15, 0})
		check.Equal(t, others(), before)
	})
}

func TestNotchPitch(t *testing.T) {
	// By 10 Hz, as the dial does it in the settings of the notch. What one turns has to be heard, so the first click turns the notch on, but only to
	// look at it does not.
	t.Parallel()
	forEach(t, []int{USB, LSB, CW, CWR, AM}, func(t *testing.T, w which, mode int) {
		v := TwoView{Mode: lsb(mode)}
		d := w.ready(t, OnNotchPitch, v)
		v.Filter, v.Volume = OnSpeed, OnSpeed
		byDial := NewButtons(t, v, DoNotch, DoNotchOnOff)
		notch := func(d *Two) string { return string(d.Read(notchAt, notchOn+1)) }
		start := notch(d)
		check.Equal(t, start[notchOn], byte(0)) // the volume knob has shown it already
		byDial.Hold(KeyAB)
		byDial.Hold(KeyMW)
		byDial.Press(KeyMW)
		for n, clicks := range []int{3, -5, 1, -400, 2, 900, -1} {
			w.turn(d, clicks)
			byDial.Tune(clicks)
			check.Equal(t, notch(d), notch(byDial.Two), n)
			check.That(t, notch(d)[notchOn] != 0, "it is off")
			check.Equal(t, d.Read(OurSaved, 8), byDial.Read(OurSaved, 8), n)
			check.That(t, notch(d) != start, "nothing has changed")
			check.That(t, d.Icon() == byDial.Icon(), "%d: the windows differ", n)
			start = notch(d)
		}
	})
}

// notchAt is where the notch is: on the air and in the audio, then whether it is on, a bit for each group of modes.
const notchAt, notchOn = 0x20008900, 0x18

// key of this knob.
func (w which) key() int { return map[which]int{"filter": KeyFilter, "volume": KeyVolume}[w] }

func TestHoldingTheKnobTurnsTheNotchOff(t *testing.T) {
	// And nothing else, with a window for 3 s. The next turn has it on again, a click away from where it was.
	t.Parallel()
	forEach(t, []int{USB, CW, AM}, func(t *testing.T, w which, mode int) {
		d := w.ready(t, OnNotchPitch, TwoView{Mode: mode})
		w.turn(d, 3) // in CW the filter ends after 5
		on, place := d.Byte(notchAt+notchOn), d.Read(notchAt, notchOn)
		check.That(t, on != 0, "a turn does not turn it on")
		before := d.Config()
		for again := range 2 {
			d.Hold(w.key())
			check.Equal(t, d.Byte(notchAt+notchOn), 0, again)
			check.Equal(t, d.Read(notchAt, notchOn), place, again)
			check.Equal(t, d.Config(), before, again)
			check.Equal(t, d.Bar().Color, BarWhite) // the volume knob is for the volume again
			d.MustShow("NOTCH", "OFF")
			shown := d.Icon()
			d.Ms(2700) // some of the 3 s went by while the key was still down
			check.That(t, d.Icon() == shown, "the window is gone too early")
			d.Ms(300)
			gone(t, d.Knob, shown)
			if w == "volume" {
				d.Hold(KeyVolume)
			}
			check.Equal(t, d.Byte(notchAt+notchOn), 0, again)
			w.turn(d, 1)
			w.turn(d, -1)
			check.Equal(t, d.Byte(notchAt+notchOn), on, again)
			check.Equal(t, d.Read(notchAt, notchOn), place, again)
		}
	})
}

func TestAPressOfTheKnobLeavesTheNotchOn(t *testing.T) {
	// It is the way back to the filter and to the volume, with the whistle gone.
	t.Parallel()
	onBoth(t, func(t *testing.T, w which) {
		d := w.ready(t, OnNotchPitch, simple)
		w.turn(d, 7)
		notch := d.Read(notchAt, 0x1C)
		d.Press(w.key())
		check.Equal(t, d.Read(notchAt, 0x1C), notch)
		width, _ := d.Passband()
		volume := d.VolumeWord()
		w.turn(d, -2)
		now, _ := d.Passband()
		check.Equal(t, []bool{now < width, d.VolumeWord() != volume}, []bool{w == "filter", w == "volume"})
		d.Hold(w.key()) // back to the pitch, and only the next one ends it
		check.Equal(t, d.Read(notchAt, 0x1C), notch)
		d.Hold(w.key())
		check.Equal(t, d.Byte(notchAt+notchOn), 0)
	})
}

func TestHoldingTheKnobIsWhatItWasWithoutANotch(t *testing.T) {
	// With the notch off, or on in another mode only, or with something else on the knob, or after FUNC: the filter knob opens its list, and the
	// volume knob is for the volume again. The notch stays as it is.
	t.Parallel()
	exit := Key(KeyExit)
	for name, c := range map[string]struct {
		function int
		on, fn   bool
		mode     int
	}{"off": {function: OnNotchPitch}, "FUNC": {function: OnNotchPitch, on: true, fn: true}, "other mode": {function: OnNotchPitch, on: true, mode: USB},
		"Mic Gain": {function: OnMicGain, on: true}, "Freq 100 kHz": {function: On100kHz, on: true}, "Filter High": {function: OnHigh, on: true}} {
		onBoth(t, func(t *testing.T, w which) {
			d := w.ready(t, c.function, simple)
			if c.on {
				d.PutByte(notchAt+notchOn, 1) // in CW
			}
			if c.mode != 0 {
				d.SetMode(0, c.mode)
			}
			notch := d.Read(notchAt, 0x1C)
			switch {
			case c.fn:
				d.Menu(w.key(), exit)
			case w == "filter":
				d.Held(KeyFilter, exit)
			default:
				check.Equal(t, d.Bar().Color, BarHalf, name)
				d.Hold(KeyVolume)
				check.Equal(t, d.Bar().Color, BarWhite, name)
				d.Ms(100)
				check.That(t, !d.Shows("NOTCH", "OFF"), "%s: it says that the notch is off", name)
			}
			check.Equal(t, d.Read(notchAt, 0x1C), notch, name)
		})
	}
}

func TestMicGain(t *testing.T) {
	// That of stock, also if FUNC and POW were left at the input.
	t.Parallel()
	const gainAt, inputAt, micPage, micKey = Settings + 0x31, Settings + 0x25, 0x20006D2A, 0x0800B418
	onBoth(t, func(t *testing.T, w which) {
		for _, page := range []int{0, 1} {
			d, stock := w.ready(t, OnMicGain, simple), NewTwo(t, TwoView{Filter: OnSpeed, Volume: OnSpeed})
			stock.Call(micKey, 0)
			d.PutByte(micPage, page)
			before := d.Config()
			for _, clicks := range []int{3, -1, 50, -2, -50, 1} {
				w.turn(d, clicks)
				stock.Tune(clicks)
				check.Equal(t, d.Byte(gainAt), stock.Byte(gainAt), clicks)
				check.That(t, d.Icon() == stock.Icon(), "the windows differ after %d", clicks)
			}
			check.Equal(t, d.Byte(gainAt), 1)
			for at := range Changes(d.Config(), before) {
				check.Equal(t, Settings+at, gainAt)
			}
			check.Equal(t, d.Byte(inputAt), stock.Byte(inputAt))
		}
	})
}

// upAndDown are clicks that come to both ends.
var upAndDown = slices.Concat([]int{1, 3, -2}, slices.Repeat([]int{5}, 12), slices.Repeat([]int{-5}, 30), []int{4})

func TestFilterWidthAndCenterAreThoseOfSimpleMode(t *testing.T) {
	// The same steps as with the filter knob pressed, once or twice, for the same function.
	t.Parallel()
	onBoth(t, func(t *testing.T, w which) {
		band := func(d *Two) [2]int { width, center := d.Passband(); return [2]int{width, center} }
		for _, n := range []int{OnWidth, OnCenter} {
			d, pressed := w.ready(t, n, simple), NewTwo(t, simple)
			first := band(pressed)
			pressed.Press(KeyFilter)
			if n == OnCenter {
				pressed.Press(KeyFilter)
			}
			check.Equal(t, band(d), band(pressed))
			for _, clicks := range upAndDown {
				w.turn(d, clicks)
				pressed.Filter(clicks)
				check.Equal(t, band(d), band(pressed), n, clicks)
			}
			check.That(t, band(d) != first, "%d: nothing has changed", n)
		}
	})
}

func TestLowAndHighAreThoseOfEdgesMode(t *testing.T) {
	// The same steps as with the filter knob pressed, once or twice, in that mode. As functions they work in Simple, too, like width and center in
	// Edges.
	t.Parallel()
	kinds := []FilterKind{Simple, EdgeFilters}
	for _, w := range bothOnes {
		for class, mode := range []int{USB, UData, CW} {
			check.Each(t, named(w, mode), func(t *testing.T) {
				for _, n := range []int{OnLow, OnHigh} {
					var both []*Two
					for _, kind := range kinds {
						both = append(both, w.ready(t, n, TwoView{Mode: mode, Filters: kind}))
					}
					pressed := NewTwo(t, TwoView{Mode: mode, Filters: EdgeFilters})
					pressed.Press(KeyFilter)
					if n == OnHigh {
						pressed.Press(KeyFilter)
					}
					for _, clicks := range upAndDown {
						pressed.Filter(clicks)
						want := pressed.Windows()[class]
						for _, d := range both {
							w.turn(d, clicks)
							got := d.Windows()[class]
							check.Equal(t, got[12:], want[12:], n, clicks)
						}
					}
					fresh, icon := NewTwo(t, TwoView{Mode: mode}).Windows()[class], pressed.Icon()
					for i, d := range both {
						check.That(t, d.Icon() == icon, "%d: the label is another one", n) // and nothing else has changed
						check.Equal(t, d.Byte(FilterMode), kinds[i].Byte())
						got := d.Windows()[class]
						check.Equal(t, got[:12], fresh[:12])
					}
				}
				for _, n := range []int{OnWidth, OnCenter} {
					a, b := w.ready(t, n, TwoView{Mode: mode}), w.ready(t, n, TwoView{Mode: mode, Filters: EdgeFilters})
					for _, clicks := range []int{1, 3, -2, 5} {
						w.turn(a, clicks)
						w.turn(b, clicks)
					}
					check.Equal(t, a.Windows(), b.Windows())
					check.That(t, a.Icon() == b.Icon(), "%d: the labels differ", n)
				}
			})
		}
	}
}

func TestTheFilterKnobDoesNotMindWhatTheVolumeKnobHas(t *testing.T) {
	t.Parallel()
	for _, onFilter := range []int{On100kHz, On1kHz, OnSpan, OnLow, OnHigh} {
		for _, onVolume := range []int{OnLow, OnHigh} {
			check.Each(t, named(onFilter, onVolume), func(t *testing.T) {
				d, alone := NewTwo(t, TwoView{Filter: onFilter, Volume: onVolume}), NewTwo(t, TwoView{Filter: onFilter, Volume: OnSpeed})
				settings, windows := d.Config(), d.Windows()
				for _, clicks := range []int{2, -1} {
					d.Filter(clicks)
					alone.Filter(clicks)
				}
				check.Equal(t, d.Config(), alone.Config())
				check.Equal(t, d.Windows(), alone.Windows())
				check.That(t, len(Changes(d.Config(), settings)) > 0 || d.Windows() != windows, "nothing has changed")
				d.Hold(KeyVolume)
				d.Volume(-1)
				check.That(t, d.Windows() != alone.Windows(), "the volume knob does nothing")
			})
		}
	}
}

func TestWidthOnOneKnobAndCenterOnTheOther(t *testing.T) {
	t.Parallel()
	d := NewTwo(t, TwoView{Filter: OnCenter, Volume: OnWidth})
	width, center := d.Passband()
	d.Hold(KeyVolume)
	bar := d.Bar()
	for range 3 {
		d.Filter(1)
		d.Volume(1)
	}
	w, c := d.Passband()
	check.That(t, w > width && c == center+150, "%d and %d after %d and %d", w, c, width, center)
	d.Ms(20000) // the filter knob does not cut the volume knob's 30 s short
	d.Filter(-3)
	d.Ms(5000)
	check.Equal(t, d.Bar(), bar)
	check.Equal(t, bar.Color, BarHalf)
	d.Volume(-1)
	last, c := d.Passband()
	check.That(t, last < w && c == center, "%d and %d after %d and %d", last, c, w, center)
	d.Press(KeyVolume)
	check.Equal(t, d.Bar(), LitBar(bar.Lit, BarWhite))
}

func TestTheFilterKnobItselfStillDoesBoth(t *testing.T) {
	t.Parallel()
	d := NewTwo(t, TwoView{Filter: OnRIT})
	_, center := d.Passband()
	d.Press(KeyFilter)
	d.Press(KeyFilter)
	d.Filter(2)
	_, now := d.Passband()
	check.Equal(t, now, center+100)
	check.Equal(t, d.RIT(), 0)
}

func TestTheVolumeKnobDoesNotChangeWhatTheFilterKnobIsSetting(t *testing.T) {
	t.Parallel()
	d := NewTwo(t, TwoView{Volume: OnLow, Filters: EdgeFilters})
	width := func() int { w, _ := d.Passband(); return w }
	d.Press(KeyFilter) // the filter knob sets the high end
	d.Press(KeyFilter)
	d.Hold(KeyVolume)
	for at := width(); at < width()+1 && at < 800; at += 100 {
		d.Volume(-1)
		check.Equal(t, width(), at+50)
		d.Filter(1)
		check.Equal(t, width(), at+100)
	}
	d = NewTwo(t, TwoView{Volume: OnWidth})
	d.Press(KeyFilter) // the filter knob sets the center
	d.Press(KeyFilter)
	d.Hold(KeyVolume)
	last, center := d.Passband()
	for n := 1; n < 4; n++ {
		d.Volume(1)
		d.Filter(1)
		w, c := d.Passband()
		check.That(t, w > last && c == center+50*n, "%d: %d and %d", n, w, c)
		last = w
	}
}

func TestAMAndFMHaveAWidthButNoCenter(t *testing.T) {
	t.Parallel()
	forEach(t, []int{FM, AM}, func(t *testing.T, w which, mode int) {
		for _, n := range []int{OnCenter, OnLow} {
			d := w.ready(t, n, TwoView{Mode: mode})
			tables, windows := d.Read(0x20000000, 0x40), d.Windows()
			w.turn(d, 3)
			w.turn(d, -1)
			check.Equal(t, d.Read(0x20000000, 0x40), tables)
			check.Equal(t, d.Windows(), windows)
		}
		var both []*Two
		for _, n := range []int{OnWidth, OnHigh} { // the high end is half of the width
			d := w.ready(t, n, TwoView{Mode: mode})
			start := d.Windows()
			w.turn(d, -3)
			check.That(t, d.Windows() != start, "%d does nothing", n)
			both = append(both, d)
		}
		check.Equal(t, both[1].Windows(), both[0].Windows())
		check.That(t, both[1].Icon() == both[0].Icon(), "the labels differ")
	})
}

func TestStockFiltersAreLeftAlone(t *testing.T) {
	t.Parallel()
	forEach(t, []int{OnWidth, OnCenter, OnLow, OnHigh}, func(t *testing.T, w which, n int) {
		d := w.ready(t, n, TwoView{Filters: StockFilters})
		settings, windows := d.Config(), d.Windows()
		w.turn(d, 3)
		check.Equal(t, d.Config(), settings)
		check.Equal(t, d.Windows(), windows)
	})
}

func TestTheDialGoesOnTuning(t *testing.T) {
	t.Parallel()
	forEach(t, with(newOnes, OnSpan), func(t *testing.T, w which, n int) {
		d := w.ready(t, n, simple)
		w.turn(d, 2)
		others, start := d.Read(Settings+0x10, 0x50), d.Freq()
		d.Tune(1)
		check.That(t, d.Freq() != start, "it does not")
		check.Equal(t, d.Read(Settings+0x10, 0x50), others)
		check.Equal(t, d.Word(PopupOf), 0)
	})
}

func TestWhatTheDialSetsAlreadyItGoesOnSetting(t *testing.T) {
	t.Parallel()
	const toneKey = 0x0800B614
	for _, c := range []struct {
		n, step int
		open    func(d *Two)
		value   func(d *Two) int
	}{
		{OnRIT, 1, func(d *Two) { d.Hold(KeyDial) }, func(d *Two) int { return d.RIT() }},
		{OnXIT, 1, func(d *Two) { d.Press(KeyFunc); d.Hold(KeyDial) }, func(d *Two) int { return d.XIT() }},
		{OnTone, 10, func(d *Two) { d.Call(toneKey, 0); d.Call(toneKey, 0) }, func(d *Two) int { tone, _, _ := d.CWSound(); return tone }},
	} {
		check.Each(t, c.n, func(t *testing.T) {
			d := NewTwo(t, TwoView{Filter: c.n})
			c.open(d)
			start, freq := c.value(d), d.Freq()
			d.Filter(2)
			d.Tune(3)
			check.Equal(t, []int{c.value(d), d.Freq()}, []int{start + 20 + 3*c.step, freq})
			d.Ms(29000)
			d.Tune(1)
			check.Equal(t, []int{c.value(d), d.Freq()}, []int{start + 20 + 4*c.step, freq})
			d.Ms(30100)
			d.Tune(1)
			check.Equal(t, c.value(d), start+20+4*c.step)
			check.That(t, d.Freq() != freq, "the dial does not tune again")
		})
	}
}

func TestSomethingElseOnTheDialIsOver(t *testing.T) {
	t.Parallel()
	d := NewTwo(t, TwoView{Filter: OnRIT})
	d.Call(0x0800B518, 0) // power
	d.Filter(1)
	before, freq := d.Read(Settings+0x10, 0x50), d.Freq()
	d.Tune(2)
	check.Equal(t, d.Read(Settings+0x10, 0x50), before)
	check.That(t, d.Freq() != freq, "the dial does not tune")
}

var withPopup = []int{OnSpan, OnRIT, OnXIT, OnWidth, OnCenter, OnLow, OnHigh, OnTone, OnCWVolume, OnNotchPitch, OnMicGain}

func TestThePopupOfTheFilterKnobIsGoneAfterThreeSeconds(t *testing.T) {
	t.Parallel()
	for _, n := range withPopup {
		check.Each(t, n, func(t *testing.T) {
			d := NewTwo(t, TwoView{Filter: n})
			d.Filter(1)
			d.Ms(1000)
			d.Filter(1)
			d.Filter(-1)
			shown := d.Icon()
			d.Ms(2900)
			check.That(t, d.Icon() == shown, "it is gone too early")
			d.Ms(200)
			gone(t, d.Knob, shown)
		})
	}
}

// gone: the window has made room for what the usual screen has there.
func gone(t *testing.T, d *Knob, shown Icon) {
	t.Helper()
	now := d.Icon()
	d.Call(mainPage)
	check.That(t, now == d.Icon() && now != shown, "it is still there")
}

func TestTuningDoesNotKeepThePopupOfTheFilterKnob(t *testing.T) {
	t.Parallel()
	for _, n := range withPopup {
		check.Each(t, n, func(t *testing.T) {
			d := NewTwo(t, TwoView{Filter: n})
			icon := d.Icon()
			d.Filter(1)
			d.Ms(1000)
			shown, start := d.Icon(), d.Freq()
			d.Tune(3)
			d.Ms(1000)
			d.Tune(3)
			check.That(t, d.Icon() == shown && shown != icon && d.Freq() != start, "the window changes, or the dial does not tune")
			d.Ms(1100)
			gone(t, d.Knob, shown)
		})
	}
}

func TestTuningStillKeepsTheVolumeKnobOnItsFunction(t *testing.T) {
	t.Parallel()
	d := which("volume").ready(t, OnRIT, simple)
	for range 4 {
		d.Ms(20_000)
		d.Tune(1)
	}
	check.Equal(t, d.Bar().Color, BarHalf)
	d.Ms(30_100)
	check.Equal(t, d.Bar().Color, BarWhite)
}

func TestFrequencyStepsHaveNoPopupOnTheFilterKnob(t *testing.T) {
	t.Parallel()
	for _, n := range []int{On100kHz, On10kHz, On1kHz} {
		d := NewTwo(t, TwoView{Filter: n})
		icon := d.Icon()
		d.Filter(1)
		check.That(t, d.Icon() == icon, "%d has one", n)
		shown := d.Screen()
		d.Call(mainPage)
		check.That(t, slices.Equal(d.Screen()[:55], shown[:55]), "%d: the frequency on the screen is the old one", n)
	}
}

func TestTheVolumeKnobShowsItForThirty(t *testing.T) {
	t.Parallel()
	for _, n := range with(newOnes, OnSpan) {
		check.Each(t, n, func(t *testing.T) {
			d := NewTwo(t, TwoView{Volume: n})
			lit, icon, before := d.Bar().Lit, d.Icon(), d.Config()
			d.Hold(KeyVolume)
			check.Equal(t, d.Config(), before)
			check.Equal(t, d.Bar(), LitBar(lit, BarHalf))
			check.That(t, d.Icon() != icon, "there is no window")
			d.Ms(29000)
			check.Equal(t, d.Bar(), LitBar(lit, BarHalf))
			d.Ms(1100)
			check.Equal(t, d.Bar(), LitBar(lit, BarWhite))
			check.That(t, d.Icon() == icon, "the window is still there")
		})
	}
}

// texts of the table of functions: their names, or what is behind them.
func texts(d *Two, part int) []string {
	out, table := make([]string, Functions), d.Address("functions")
	for n := range out {
		if at := d.Word(table + 12*n + part); at != 0 {
			out[n] = d.Text(at)
		}
	}
	return out
}

func TestBothMenusOfferAllAndKeepTheChoice(t *testing.T) {
	// Whatever the other knob has, which has to stay.
	t.Parallel()
	for _, key := range []int{KeyFilter, KeyVolume} {
		for _, other := range []int{OnSpeed, OnLow, OnHigh} {
			both := func(n int) TwoView {
				if key == KeyFilter {
					return TwoView{Filter: n, Volume: other}
				}
				return TwoView{Filter: other, Volume: n}
			}
			for n := range Functions {
				check.Each(t, named(key, other, n), func(t *testing.T) {
					at, want := slices.Index(order, n), SavedAs(both(n).Filter, both(n).Volume)
					d := NewTwo(t, both(OnSpeed))
					names := texts(d, 0)
					choices := func(clicks, end int) emu.List {
						return emu.Reader{Picture: d.Choose(key, clicks, end), T: t}.Choices()
					}
					Save(d.Head)
					seen := choices(at-slices.Index(order, OnSpeed), KeyOK)
					shown, was := order[7:], names[OnSpeed] // the last two of the three columns: Speed is in the third one
					if at < 7 {
						shown, was = order[:14], ""
					}
					check.Equal(t, []string{seen.Was, seen.At}, []string{was, names[n]})
					check.Equal(t, slices.Concat(seen.Names...), Map(shown, func(i int) string { return names[i] }))
					check.Equal(t, d.Saved(), want)
					PowerOn(d.Head)
					check.Equal(t, d.Saved(), want, "after power-on")
					d = NewTwo(t, both(n))
					Save(d.Head)
					seen, was = choices(1, KeyExit), names[n]
					if at == Functions-1 { // on another page than the first one
						was = ""
					}
					check.Equal(t, []string{seen.Was, seen.At}, []string{was, names[order[(at+1)%Functions]]})
					check.Equal(t, d.Saved(), want)
					check.Equal(t, choices(0, KeyExit).Was, names[n])
				})
			}
		}
	}
}

func TestNonsenseIsNotRun(t *testing.T) {
	t.Parallel()
	for _, choice := range []int{32, 0xEE, 0x7FFFFFF0, -1} {
		check.Each(t, choice, func(t *testing.T) {
			d := NewTwo(t, simple)
			d.Put(OnFilterKnob, choice)
			d.Put(OnVolumeKnob, -1)
			before := d.Config()
			d.Filter(2)
			check.Equal(t, d.Config(), before)
			start := d.Freq()
			d.Hold(KeyVolume)
			d.Volume(1)
			check.Equal(t, d.Freq(), start+100_000) // the volume knob falls back to the first one
		})
	}
}

func TestStockFirmwareIgnoresAChoiceItDoesNotKnow(t *testing.T) {
	t.Parallel()
	for _, n := range newOnes {
		d := NewDesk(t, "head")
		d.Put(OnFilterKnob, n)
		d.PutByte(FilterActive, 0)
		before := d.Read(Settings, 0x60)
		d.Head.Turn(emu.Filter, 3)
		d.Passes(2)
		check.Equal(t, d.Read(Settings, 0x60), before, n)
	}
}

func TestARadioThatNeverSavedItStartsWith100kHz(t *testing.T) {
	// All ones, or 0 from an older version: neither is Filter High, for which there was no number left in half a byte.
	t.Parallel()
	for _, word := range []int{0xFFFFFFFF, 0xFFFFFFF0, 15} {
		for _, knobWord := range []int{0, 16, 31} {
			d := NewTwo(t, simple)
			d.Put(OnVolumeKnob, word)
			d.Put(OnFilterKnob, knobWord)
			d.Hold(KeyVolume)
			start := d.Freq()
			d.Volume(1)
			check.Equal(t, d.Freq(), start+100_000, word, knobWord)
		}
	}
}

func TestTheMenusHaveTheFrequencyStepsTogether(t *testing.T) {
	// One click at a time, all the way round, both ways. The saved numbers are the old ones.
	t.Parallel()
	for _, key := range []int{KeyFilter, KeyVolume} {
		for i, n := range order {
			check.Each(t, named(key, n), func(t *testing.T) {
				for _, click := range []int{1, -1} {
					now := order[(i+click+Functions)%Functions]
					v, want := TwoView{Filter: n, Volume: 5}, SavedAs(now, 5)
					if key == KeyVolume {
						v, want = TwoView{Filter: 5, Volume: n}, SavedAs(5, now)
					}
					d := NewTwo(t, v)
					d.Choose(key, click, KeyOK)
					check.Equal(t, d.Saved(), want, click)
				}
			})
		}
	}
}

func TestFrequencyStepsAreNamedInKHz(t *testing.T) {
	t.Parallel()
	d := NewTwo(t, simple)
	names, steps := texts(d, 0), texts(d, 8)
	for n, step := range steps {
		want := map[int]string{On100kHz: "100 kHz", On10kHz: "10 kHz", On1kHz: "1 kHz"}[n]
		check.Equal(t, step, want, n)
		check.That(t, step == "" || names[n] == "Freq "+step, "%q is named %q", step, names[n])
	}
}

func TestStartUpKeepsWhatTheFilterKnobCanDo(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{0, 0}, {5, 5}, {13, 13}, {15, 15}, {31, 31}, {32, 0}, {99, 0}, {-1, 0}} {
		d := NewTwo(t, TwoView{Volume: On1kHz})
		d.Put(OnFilterKnob, c[0])
		Save(d.Head)
		PowerOn(d.Head)
		check.Equal(t, d.Saved(), [3]int{c[1], On1kHz, 3}, c[0])
	}
}
