// Package knobs tests what the knobs and the held buttons do: volume, the user-defined functions, Fast Dial, and the contacts themselves.
package knobs

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

const (
	speedAt   = Settings + AtSpeed
	mainPage  = 0x0800BCC0 // draws the usual screen again
	firstPage = 0x0803E800 // of what we save
)

var (
	oldLook = emu.HeadPatches("usual-head") // the usual screen as stock draws it: for comparing
	without = emu.HeadPatches("usual-head", "define-head", "notch-head", "peak-head", "autotune-head", "noise-head", "dial-head", "volume-head", "button-head",
		"milliwatt-head", "tuner-head", "cwview-head", "scroll-head", "vfo-head", "menu-head")
)

// function puts one on the volume knob.
func function(d *Knob, n int) { d.Put(OnVolumeKnob, n) }

func TestOtherSettingsInTheSameWordAreLeftAlone(t *testing.T) {
	t.Parallel()
	d := NewKnob(t)
	for _, others := range []int{0, 0xFFF0FF00, 0x02100A00} {
		d.SetVolumeWord(others | 6)
		for _, clicks := range []int{1, 1, -30, 1, 50, -3} {
			d.Volume(clicks)
			check.Equal(t, d.VolumeWord()&^VolumeBits, others)
		}
	}
}

func TestEveryStepShowsInTheBar(t *testing.T) {
	t.Parallel()
	d := NewKnob(t)
	d.Volume(-60)
	check.Equal(t, d.Bar(), LitBar(0, BarGray))
	last := 0
	for step := 1; step <= VolumeSteps; step++ {
		d.Volume(1)
		b := d.Bar()
		check.Equal(t, b.Color, BarWhite)
		check.That(t, b.Lit-last == 1 || step > 1 && b.Lit-last == 2, "step %d: %d pixels after %d", step, b.Lit, last)
		last = b.Lit
	}
	check.Equal(t, last, 51)
	for y := 12; y < 24; y++ {
		check.Equal(t, d.LCD[y][130] == BarWhite, y >= 15 && y < 21, y)
	}
	check.That(t, d.LCD.Blank(105, 14, 107, 22) && d.LCD.Blank(158, 14, 160, 22), "something is beside the bar")
}

func TestNothingElseOnTheScreenHasMoved(t *testing.T) {
	t.Parallel()
	ours, stock := NewKnob(t, oldLook...), NewKnob(t, without...)
	ours.Press(KeyVolume)
	stock.Press(KeyVolume)
	a, b := ours.Screen(), stock.Screen()
	for y := range a {
		for x := range a[y] {
			check.That(t, a[y][x] == b[y][x] || y >= 14 && y < 22 && x >= 105, "%d, %d has another color", x, y)
		}
	}
	check.That(t, ours.Phones(), "a press does not select the phones")
}

func TestMicrophoneKeysChangeTheVolume(t *testing.T) {
	t.Parallel()
	const key = 0x0800A9B8
	d := NewKnob(t)
	before := d.Bar().Lit
	d.Call(key, 1)
	louder := d.Bar().Lit
	d.Call(key, -1)
	d.Call(key, -1)
	quieter := d.Bar().Lit
	check.That(t, quieter < before && before < louder, "%d, %d, %d", quieter, before, louder)
}

// ---- user define 2 ----

func TestItDoesWhatTheStockOneDoesOnTheFilterKnob(t *testing.T) {
	t.Parallel()
	for n := range 6 {
		check.Each(t, n, func(t *testing.T) {
			stock, ours := NewKnob(t, without...), NewKnob(t)
			stock.Put(OnFilterKnob, n)
			function(ours, n)
			stock.PutByte(FilterActive, 0)
			ours.Hold(KeyVolume)
			before := stock.Config()
			check.Equal(t, ours.Config(), before, "holding only shows it")
			for i, clicks := range []int{3, -1, 1, 200, -300} {
				stock.Head.Turn(emu.Filter, clicks)
				stock.Passes(2)
				ours.Volume(clicks)
				want := Changes(stock.Config(), before)
				check.Equal(t, Changes(ours.Config(), before), want, clicks)
				check.That(t, i > 0 || len(want) > 0, "stock does nothing")
			}
		})
	}
}

func TestPopupAndGrayBarWhileItIsOn(t *testing.T) {
	t.Parallel()
	for n := range 6 {
		check.Each(t, n, func(t *testing.T) {
			d := NewKnob(t)
			function(d, n)
			icon, bar := d.Icon(), d.Bar()
			check.Equal(t, bar.Color, BarWhite)
			d.Hold(KeyVolume)
			check.Equal(t, d.Bar(), LitBar(bar.Lit, BarHalf))
			check.That(t, d.Icon() != icon && !d.Phones(), "there is no window, or the phones are on")
			d.Press(KeyVolume)
			check.Equal(t, d.Bar(), bar)
			check.That(t, d.Icon() == icon && !d.Phones(), "the window is still there, or the phones are on")
			d.Volume(1)
			check.That(t, d.Bar().Lit > bar.Lit, "the knob is not the volume again")
		})
	}
}

func TestTheDialGoesOnTuningWithEachFunction(t *testing.T) {
	t.Parallel()
	for n := range 6 {
		d := NewKnob(t)
		function(d, n)
		d.Hold(KeyVolume)
		d.Volume(1)
		start, others := d.Freq(), d.Read(Settings+0x20, 0x40)
		d.Tune(2)
		check.That(t, d.Freq() != start, "%d: the dial does not tune", n)
		check.Equal(t, d.Read(Settings+0x20, 0x40), others, n)
	}
}

func TestWaysBackToTheVolume(t *testing.T) {
	t.Parallel()
	for _, ending := range []string{"press", "hold", "time", "rit", "message"} {
		check.Each(t, ending, func(t *testing.T) {
			d := NewKnob(t)
			function(d, OnSpeed)
			bar, wpm := d.Bar(), d.Byte(speedAt)
			gray := LitBar(bar.Lit, BarHalf)
			d.Hold(KeyVolume)
			d.Volume(2)
			check.Equal(t, d.Byte(speedAt), wpm+2)
			check.Equal(t, d.Bar(), gray)
			switch ending {
			case "press":
				d.Press(KeyVolume)
			case "hold":
				d.Hold(KeyVolume)
			case "time":
				d.Ms(29000)
				check.Equal(t, d.Bar(), gray)
				d.Ms(1100)
			case "rit":
				d.Hold(KeyDial)
			default:
				d.Hold(0x18) // an empty message: a popup of its own, for two seconds
				d.Ms(2100)
			}
			check.Equal(t, d.Bar(), LitBar(bar.Lit, BarWhite))
			check.That(t, !d.Phones(), "the phones are on")
			d.Volume(1)
			check.Equal(t, d.Byte(speedAt), wpm+2)
			check.That(t, d.Bar().Lit > bar.Lit, "the knob is not the volume again")
			if ending == "rit" {
				d.Tune(7)
				check.Equal(t, d.RIT(), 7)
			}
		})
	}
}

func TestRITIsLeftAloneWhenTheVolumeKnobTakesThePopup(t *testing.T) {
	t.Parallel()
	d := NewKnob(t)
	function(d, OnSpeed)
	d.Hold(KeyDial)
	d.Tune(30)
	d.Hold(KeyVolume)
	d.Volume(1)
	start := d.Freq()
	d.Tune(1)
	check.Equal(t, d.RIT(), 30)
	check.That(t, d.Freq() != start, "the dial does not tune")
	check.Equal(t, d.Bar().Color, BarHalf)
}

func TestTakingOverWhatTheDialIsSetting(t *testing.T) {
	// Stock closes the popup when a function is asked for twice.
	t.Parallel()
	for n, handler := range map[int]int{1: 0x0800B2A5, 2: 0x0800B519, 5: 0x0800B209} {
		check.Each(t, n, func(t *testing.T) {
			d := NewKnob(t)
			icon := d.Icon()
			function(d, n)
			d.Call(handler, 0)
			check.That(t, d.Word(PopupOf) != 0, "there is no window")
			popup := d.Icon()
			d.Hold(KeyVolume)
			check.That(t, d.Icon() == popup && popup != icon, "the window is not the same")
			check.Equal(t, d.Bar().Color, BarHalf)
		})
	}
}

func TestTheDialFrequencyDoesNotMoveInAMemory(t *testing.T) {
	t.Parallel()
	d := NewKnob(t)
	d.Put(Settings+AtFlags, d.Word(Settings+AtFlags)|0x40)
	start := d.Freq()
	d.Hold(KeyVolume)
	d.Volume(3)
	check.Equal(t, d.Freq(), start)
}

// ---- choosing it ----

func TestFuncAndHoldOpensTheMenu(t *testing.T) {
	t.Parallel()
	d := NewKnob(t)
	function(d, 2)
	screen := d.Icon()
	picture := d.Choose(KeyVolume, 3, KeyOK)
	saved := func(n int) {
		t.Helper()
		check.Equal(t, []int{d.Word(OnVolumeKnob), d.Word(firstPage)}, []int{n, n}) // and in flash, with the rest of that page
	}
	saved(OnSpeed)
	check.Between(t, d.Word(OnFilterKnob), -1, 0) // the stock one is not touched
	check.Equal(t, d.Byte(FuncIsOn), 0)
	check.That(t, d.Icon() == screen && !d.Phones(), "the usual screen is not back")
	list := emu.Reader{Picture: picture, T: t}.Choices()
	check.Equal(t, []string{list.Was, list.At}, []string{"Power", "Speed"})
	check.Equal(t, d.Bar().Color, BarWhite) // still the volume, and not stock's volume menu of FUNC + press
	check.Equal(t, d.Word(PopupOf), 0)
	d.Put(OnVolumeKnob, 0)
	d.Call(0x0800FD58) // as at power-on
	check.Equal(t, d.Word(OnVolumeKnob), OnSpeed)
	wpm := d.Byte(speedAt)
	d.Hold(KeyVolume)
	d.Volume(1)
	check.Equal(t, d.Byte(speedAt), wpm+1)
}

func TestExitKeepsTheOldChoice(t *testing.T) {
	t.Parallel()
	d := NewKnob(t)
	function(d, 5)
	Save(d.Head)
	d.Choose(KeyVolume, -2, KeyExit)
	check.Equal(t, []int{d.Word(OnVolumeKnob), d.Word(firstPage)}, []int{5, 5})
}

func TestARadioThatNeverSavedOneStartsWith100kHz(t *testing.T) {
	t.Parallel()
	d := NewKnob(t)
	function(d, -1)
	start := d.Freq()
	d.Hold(KeyVolume)
	d.Volume(1)
	check.Equal(t, d.Freq(), start+100_000)
}

func TestWithoutTheVolumePatchHoldingTheKnobDoesNothing(t *testing.T) {
	t.Parallel()
	d := NewKnob(t, without...)
	before := d.Config()
	d.Hold(KeyVolume)
	check.Equal(t, d.Config(), before)
}

// names of all parts of a test: a function on a knob, for one.
func named(parts ...any) string {
	s := fmt.Sprintln(parts...)
	return s[:len(s)-1]
}

func all(first, last int) (out []int) {
	for n := first; n <= last; n++ {
		out = append(out, n)
	}
	return out
}

func with(some []int, more ...int) []int { return slices.Concat(more, some) }
