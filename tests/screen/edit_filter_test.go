package screen

import (
	"fmt"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// How long the filter knob is for the filter: from a press until it is held, and nothing else ends that.

const (
	editing = 0x20009814 // of filter-head
	warm    = 0x46494C54
)

func isForFilter(d *Desk) bool { return d.Byte(FilterActive) == 1 }

// edits: does the knob change the filter? Else it steps the frequency by 100 kHz, which is its User define.
func edits(f *Focus) bool {
	f.T.Helper()
	width, _ := f.Passband()
	hz := f.Freq()
	f.Filter(1)
	now, _ := f.Passband()
	check.That(f.T, (now != width) != (f.Freq() != hz), "the knob does both or nothing")
	f.Filter(-1)
	back, _ := f.Passband()
	check.Equal(f.T, [2]int{back, f.Freq()}, [2]int{width, hz})
	return now != width
}

var somethingElse = map[string]func(f *Focus){
	"POW":     func(f *Focus) { f.Press(keyPOW) },
	"KEY":     func(f *Focus) { f.Press(keyKEY) },
	"NB":      func(f *Focus) { f.Press(KeyNB) },
	"RF gain": func(f *Focus) { f.Hold(KeyAGC) },
	"RIT":     func(f *Focus) { f.Hold(KeyDial) },
	"button":  func(f *Focus) { f.Hold(KeyAB) },
	"span":    func(f *Focus) { f.Press(KeyFunc); f.Press(keyLock); f.Press(KeyFunc) },
	"FUNC":    func(f *Focus) { f.Press(KeyFunc); f.Press(KeyFunc) },
	"volume":  func(f *Focus) { f.Volume(2) },
	"phones":  func(f *Focus) { f.Press(KeyVolume) },
	"VOL":     func(f *Focus) { f.Hold(KeyVolume) }, // the volume knob's own function
	"tuning":  func(f *Focus) { f.Tune(3); f.Tune(-3) },
	"lock":    func(f *Focus) { f.Press(keyLock); f.Press(keyLock) },
}

func TestNothingElseEndsIt(t *testing.T) {
	// Stock does, when the window of the other setting closes, which can be 15 s later, and then a click is 100 kHz.
	t.Parallel()
	for name, act := range somethingElse {
		for _, kind := range []FilterKind{StockFilters, Simple, EdgeFilters} {
			if kind == StockFilters && name != "POW" {
				continue
			}
			for _, view := range []int{FocusOff, FocusOn} {
				check.Each(t, fmt.Sprint(name, kind, view), func(t *testing.T) {
					f := NewFocus(t, FocusView{View: view, NoDecoder: true, Filters: kind})
					check.That(t, !edits(f), "it is for the filter from the beginning")
					f.Press(KeyFilter)
					f.Frame()
					stays := func() { check.That(t, isForFilter(f.Desk) && (kind != Simple || edits(f)), "it is over") }
					stays()
					act(f)
					f.Frame()
					for _, ms := range []int{1000, 1000, 15000} {
						f.Idle(ms)
						stays()
					}
					if view == FocusOff {
						check.That(t, strings.HasPrefix(f.Popup(), "> "), "the icon says %q", f.Popup()) // as after the press
					}
					f.Hold(KeyFilter)
					f.Frame()
					check.That(t, !isForFilter(f.Desk) && !edits(f), "holding the knob does not end it")
					f.Idle(1000)
					check.That(t, !edits(f), "it begins again")
				})
			}
		}
	}
}

func TestStockEndsItBehindOnesBack(t *testing.T) {
	t.Parallel()
	d := NewDesk(t, "head")
	d.Press(KeyFilter)
	d.Press(keyPOW)
	check.That(t, isForFilter(d), "stock is different")
	for range 30001 {
		d.Call(0x0800BFC4)
	}
	d.Passes(3)
	check.That(t, !isForFilter(d), "stock does not end it")
	hz := d.Freq()
	d.Turn(emu.Filter, 1)
	d.Passes(3)
	check.Equal(t, max(d.Freq()-hz, hz-d.Freq()), 100_000)
}

func TestFUNCAndAHeldKnobStillOpenItsList(t *testing.T) {
	// Also while the knob is for the filter. After that it is not.
	t.Parallel()
	d := NewSaved(t)
	d.Press(KeyFilter)
	check.That(t, isForFilter(d), "the press does nothing")
	check.Equal(t, len(d.Menu(KeyFilter, ByKnob(0), Key(KeyExit))), 1)
	check.That(t, !isForFilter(d) && d.Word(editing) == 0, "it is still for the filter")
}

func TestAfterPowerOnItIsOff(t *testing.T) {
	// The memory is not cleared, and a head that starts anew without losing its supply still has the word there.
	t.Parallel()
	for _, junk := range []int{0, -1, warm} {
		h := emu.NewHead(t, emu.HeadPatches()...)
		h.Put(editing, junk, junk)
		h.Call("load_filters")
		check.Equal(t, h.Read(editing, 5), make([]byte, 5))
	}
}

// ---- the corner of CW Focus ----

// boxed says whether the width at the top is the other way round.
func boxed(f *Focus) bool { return Same(f.LCD[1][83], InBlue) }

func corner(f *Focus) Readout {
	f.T.Helper()
	out, there := f.Readout()
	check.That(f.T, there, "the corner shows no value")
	return out
}

func cornerIsFree(f *Focus) {
	f.T.Helper()
	out, there := f.Readout()
	check.That(f.T, !there, "the corner still shows %v", out)
}

func TestItStaysInTheCornerWhileOneEdits(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	first := Readout{Name: "WIDTH", Value: "500Hz", Size: "large", Below: "350-850 Hz", Mark: -1}
	f.Press(KeyFilter)
	f.Frame()
	check.Equal(t, corner(f), first) // before anything has been changed
	f.Idle(40000)
	check.Equal(t, corner(f), first)
	f.Filter(3)
	f.Frame()
	now := corner(f)
	f.Idle(5000)
	check.Equal(t, corner(f), now)
	check.That(t, now.Value != first.Value, "the knob does nothing")
	f.Press(KeyFilter)
	f.Frame()
	f.Idle(2000)
	check.Equal(t, corner(f).Name, "CENTER")
	f.Whole()
	f.Hold(KeyFilter)
	f.Frame()
	cornerIsFree(f)
	check.Equal(t, f.Strength(InWhite), "S8")
	f.Whole()
}

func TestTheVolumeOnlyCoversItForAMoment(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Press(KeyFilter)
	f.Filter(2)
	f.Frame()
	before := corner(f)
	f.Volume(1)
	f.Frame()
	check.Equal(t, corner(f).Name, "SPEAKER")
	f.Rest(800)
	f.Frame()
	check.Equal(t, corner(f), before)
	f.Whole()
}

func TestSomethingElseTakesTheCornerForGood(t *testing.T) {
	// Until the filter knob is touched again. It is still for the filter, and the line at the top says so.
	t.Parallel()
	for _, name := range []string{"tuning", "POW", "RIT", "button", "span", "send", "A/B"} {
		check.Each(t, name, func(t *testing.T) {
			f := NewFocus(t, FocusView{})
			f.Put(Settings+0x14, 14_030_000)
			f.Press(KeyFilter)
			f.Filter(1)
			f.Frame()
			switch name {
			case "send":
				f.Rest(800)
				f.Frame()
				sendNow(f, 2)
				cornerIsFree(f)
				check.Equal(t, f.Strength(InAmber), "10W")
				f.TX = false
			case "A/B":
				f.Press(KeyAB)
			case "tuning":
				f.Tune(1)
			default:
				somethingElse[name](f)
			}
			f.Frame()
			f.Idle(1000)
			cornerIsFree(f) // and not as soon as the value of the other setting has gone
			f.Idle(15000)
			cornerIsFree(f)
			check.Equal(t, []string{f.Strength(InWhite), f.FirstRow(AnyInk)}, []string{"S8", ""})
			check.That(t, isForFilter(f.Desk), "it is over")
			for range 8 {
				f.Rest(250)
				f.Frame()
				check.That(t, boxed(f), "it still blinks")
			}
			f.Filter(1)
			f.Frame()
			check.Equal(t, corner(f).Name, "WIDTH")
			f.Whole()
		})
	}
}

func TestTheWidthAtTheTopBlinksWhileOneEdits(t *testing.T) {
	// Half a second each. A click begins with the part that can be seen, so it is there while the knob turns.
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Press(KeyFilter)
	f.Frame()
	var seen []bool
	var turns []int
	for n := range 40 {
		f.Rest(100)
		f.Frame()
		if seen = append(seen, boxed(f)); n > 0 && seen[n] != seen[n-1] {
			turns = append(turns, n)
		}
	}
	check.That(t, seen[0] && len(turns) >= 5, "it changes at %v", turns)
	for n := range turns[1:] {
		check.Between(t, turns[n+1]-turns[n], 2, 6, turns)
	}
	for range 12 {
		f.Filter(1)
		f.Rest(200)
		f.Frame()
		check.That(t, boxed(f), "it is not there while the knob turns")
	}
	f.Hold(KeyFilter)
	f.Frame()
	for range 12 {
		f.Rest(100)
		f.Frame()
		check.That(t, !boxed(f), "it blinks after the end")
	}
	f.Whole()
}
