package saved_test

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// ---- the menu ----

func TestEverySettingOfTheMenuSurvives(t *testing.T) {
	t.Parallel()
	nothingToSet := []string{"SWR Sweep", "Version", "CW Message", "Voice Message"}
	before := map[string]struct {
		line   string
		clicks int
	}{"Low Batt Power": {"Battery", 1}, "Filter Width": {"Filter Mode", 1}, "Filter Center": {"Filter Mode", 1}, "Filter Low": {"Filter Mode", 2},
		"Filter High": {"Filter Mode", 2}} // else there is nothing to set
	for _, line := range MenuLines {
		name := line.Name
		if slices.Contains(nothingToSet, name) {
			continue
		}
		check.Each(t, name, func(t *testing.T) {
			d := newAtDesk(t)
			if first, ok := before[name]; ok {
				d.Set(first.line, first.clicks)
			}
			old := d.now()
			d.Set(name, 1)
			if d.now() == old { // it was at its end
				d.Set(name, -1)
			}
			after := d.now()
			check.That(t, after != old, "nothing has changed")
			same(t, d.again().now().butBands(), after.butBands(), "nobody notices that the supply fails")
			d.wait(1.75) // what stock keeps for this band follows when the menu is closed
			same(t, d.now(), after, "after two seconds")
			same(t, d.again().now(), after, "nobody notices it two seconds later")
			d.f.Forget()
			for _, words := range []float64{0, 1, emu.Always} { // or it is noticed, and there is nothing left to do
				d.fails(words)
				d.wrote(t, 0)
				same(t, d.again().now(), after, "the supply fails, and %g words", words)
			}
			d.off(emu.Always)
			same(t, d.again().now(), after, "POWER")
		})
	}
}

// A second after the last click it is saved, too.
func TestWithTheMenuStillOpen(t *testing.T) {
	t.Parallel()
	for pause, saved := range map[float64]bool{0.8: false, 1.2: true} {
		check.Each(t, pause, func(t *testing.T) {
			d := newAtDesk(t)
			d.keep()
			d.f.Forget()
			type look struct {
				pages emu.Pages
				now   everything
			}
			var seen []look
			later := Do(func() { d.later(pause) })
			looks := Do(func() {
				seen = append(seen, look{d.Head.Pages(), d.now()})
				check.Equal(t, len(d.f.Erased), 0, "pages erased") // there is room in the log
			})
			d.In("Recenter", ByKnob(1), later, looks, ByDial(1), ByDial(-1), later, looks)
			check.Equal(t, len(seen), 2, "looks")
			for _, l := range seen {
				check.Equal(t, started(t, l.pages).now() == l.now, saved, "it is saved")
			}
		})
	}
}

func TestNotWhileItTransmitsWithTheMenuOpen(t *testing.T) {
	t.Parallel()
	d := newAtDesk(t)
	var seen []int
	later := Do(func() { d.later(4) })
	sends := func(on int) Act { return Do(func() { d.PutByte(onAir, on) }) }
	look := Do(func() { seen = append(seen, d.f.Words) })
	d.In("Recenter", ByKnob(1), sends(1), later, look, sends(0), later, look)
	check.That(t, seen[0] == 0 && seen[1] > 0, "words while it transmits, and after that: %v", seen)
}

func TestALookAtTheMenuWritesNothing(t *testing.T) {
	t.Parallel()
	d := newAtDesk(t)
	d.Set("Recenter", 1)
	d.f.Forget()
	later := Do(func() { d.later(10) })
	d.System(ByDial(1), later, ByDial(3), later, Close)
	d.In("Speed", ByKnob(1), ByKnob(-1), later, Key(KeyExit))
	d.wrote(t, 0)
}

// ---- buttons and knobs ----

// setKeyType does what the KEY button of stock does.
func (d atDesk) setKeyType() { d.PutByte(Settings+AtKeyType, d.Byte(Settings+AtKeyType)&0xF0|5) }

func TestWhatAButtonChangesIsSavedWithinASecondOrSo(t *testing.T) {
	t.Parallel()
	for what, change := range map[string]func(d atDesk){ // what is changed outside of the menu, and how
		"Key Type and Iambic Mode":   atDesk.setKeyType,
		"speed":                      func(d atDesk) { d.PutByte(Settings+AtSpeed, 0x19) },
		"a click of the filter knob": func(d atDesk) { d.Press(KeyFilter); d.Turn(emu.Filter, 4); d.Passes(2) },
		"volume":                     func(d atDesk) { d.Turn(emu.Volume, 3); d.Passes(2) },
		"notch": func(d atDesk) {
			d.Put(notchAt, 0, 14_026_000, 0, 0)
			d.PutHalf(notchAt+16, 0, 900, 0, 0)
			d.PutByte(notchAt+24, 2)
		},
		"peak":          func(d atDesk) { d.PutByte(peakAt, 1) },
		"the other VFO": func(d atDesk) { d.Press(KeyAB) },
		"side jack":     func(d atDesk) { d.PutByte(OurSaved+126, 2) },
		"backlight":     func(d atDesk) { d.Put(Stored+0x34, 33) },
		"notches of the other VFO": func(d atDesk) {
			d.Put(otherNotches, 1, 2, 3, 4)
			d.PutHalf(otherNotches+16, 5, 6, 7, 8)
			d.Put(otherNotches+24, 21<<20)
		},
	} {
		check.Each(t, what, func(t *testing.T) {
			d := rested(t)
			before := d.now()
			change(d)
			after, first := d.now(), d.Head.Pages()
			check.That(t, after != before && d.f.Words == 0, "it has not changed, or is saved already")
			d.fails(emu.Always) // at once: the last words
			check.Between(t, d.f.Words, 1, 24, "the last words")
			d.wrote(t, d.f.Words)
			same(t, d.again().now(), after, "the supply fails at once")
			d.PutPages(first)
			d.wait(1.75)
			check.Equal(t, len(d.f.Erased), 0, "pages erased")
			same(t, d.again().now(), after, "nobody notices")
			d.f.Forget()
			d.wait(60)
			d.fails(emu.Always)
			d.wrote(t, 0)
		})
	}
}

func TestThePowerDoesNotLastForTheLastWords(t *testing.T) {
	t.Parallel()
	for _, words := range []float64{0, 0.5, 1, 1.5, 2} {
		check.Each(t, words, func(t *testing.T) {
			d := rested(t)
			want := d.now()
			d.setKeyType()
			if words == 2 {
				want = d.now()
			}
			d.fails(words)
			again := d.again()
			same(t, again.now(), want, "with %g words", words)
			again.h.PutByte(Settings+AtSpeed, 0x21) // and it goes on from there
			again.keep()
			check.Equal(t, again.again().h.Byte(Settings+AtSpeed), 0x21)
		})
	}
}

// counts every instruction from now on.
func (d atDesk) counts() *int {
	n := new(int)
	d.OnAll(0x08000000, 0x0803FFFF, func(int) { *n++ })
	return n
}

// At 72 MHz, with a full list, without waiting for the flash.
func TestTheLastWordsTakeLessThanAMs(t *testing.T) {
	t.Parallel()
	d := rested(t)
	for used := d.saved().Used; used < emu.SavedChanges-12; used = d.saved().Used {
		d.PutHalf(OurSaved, used+100)
		d.keep()
	}
	check.Equal(t, len(d.f.Erased), 0, "pages erased")
	d.PutByte(OurSaved, 0x31, 2)
	d.setKeyType()
	count := d.counts()
	d.f.Forget()
	d.fails(emu.Always)
	d.wrote(t, 4)
	check.Between(t, *count, 100, 40_000, "instructions")
}

// Stock restarts the head after that. Not before the supply is back, but it does not wait forever.
func TestItWaitsForTheEnd(t *testing.T) {
	t.Parallel()
	const supply, low = 0x40007004, 4
	for name, times := range map[string]int{"it is back": 0, "for a while": 10, "for good": -1} {
		check.Each(t, name, func(t *testing.T) {
			d := rested(t)
			d.setKeyType()
			if times != 0 {
				d.Put(supply, low)
			} else {
				d.Put(supply, 0)
			}
			looks, early := 0, 0
			d.OnRead(supply, supply+3, func(int, int) {
				looks++
				if d.f.Words != 2 { // it is saved first
					early++
				}
				if times >= 0 && looks > times {
					d.Put(supply, 0)
				}
			})
			d.fails(emu.Always)
			check.Equal(t, early, 0, "looks before it is saved")
			if times >= 0 {
				check.Between(t, looks, max(times, 1), times+2, "looks")
			} else {
				check.That(t, looks > 1000, "it waits for %d looks only", looks)
			}
		})
	}
}

// The supply can fail while the main loop has the flash open. Then the interrupt leaves it alone.
func TestNotInTheMiddleOfWriting(t *testing.T) {
	t.Parallel()
	d := rested(t)
	d.f.Open()
	d.setKeyType()
	d.fails(emu.Always)
	d.wrote(t, 0)
	check.That(t, d.f.IsOpen(), "it has closed the flash")
}

func TestAKnobIsSavedWhenItRests(t *testing.T) {
	t.Parallel()
	d := rested(t)
	for n := range 8 {
		d.PutHalf(OurSaved, 100+n) // the pitch of the notch, two clicks a second
		d.wait(0.5)
	}
	check.Equal(t, d.f.Words, 0, "words while it turns")
	d.wait(1)
	d.wrote(t, 2)
	check.Equal(t, d.again().h.Read(OurSaved, 8), d.Read(OurSaved, 8))
}

func TestTheDialIsSavedWhenItRestsForHalfAMinute(t *testing.T) {
	t.Parallel()
	d := rested(t)
	first := d.Freq()
	there := func() { t.Helper(); check.Equal(t, d.again().h.Word(Settings+AtFreq), d.Freq(), "the frequency") }
	for range 5 {
		d.Turn(emu.Dial, 7)
		d.wait(25)
	}
	check.That(t, d.Freq() != first && d.f.Words == 0, "it is saved too early")
	d.wait(7)
	check.Between(t, d.f.Words, 1, 4, "words")
	there()
	d.f.Forget()
	d.Turn(emu.Dial, 9)
	d.wait(1)
	d.setKeyType()
	d.wait(1.75) // it goes along with a setting
	check.Equal(t, d.f.Words, 6, "words")
	there()
	d.Turn(emu.Dial, 9)
	d.Passes(2)
	d.fails(emu.Always)
	there()
}

func TestASettingDoesNotWaitForTheDial(t *testing.T) {
	t.Parallel()
	d := rested(t)
	d.setKeyType()
	for range 8 {
		d.Turn(emu.Dial, 3)
		d.wait(0.25)
	}
	check.That(t, d.f.Words > 0, "nothing is saved")
	check.Equal(t, d.again().h.Byte(Settings+AtKeyType), d.Byte(Settings+AtKeyType))
}

// Everything is only looked at eight times a second, and the flash once a second.
func TestItTakesNoTime(t *testing.T) {
	t.Parallel()
	d := rested(t)
	count := d.counts()
	var each []int
	for range 320 {
		*count = 0
		d.Put(ticks, d.Word(ticks)+50)
		d.Call("keep_in_time")
		each = append(each, *count)
	}
	slices.Sort(each)
	check.That(t, each[250] < 40 && each[300] < 30_000 && each[319] < 90_000 && each[319] > 1000, "instructions: %d, %d, %d", each[250], each[300], each[319])
}

// keepInTime lets a quarter of a second go by.
func (r flashed) keepInTime() {
	r.h.T.Helper()
	r.h.Put(ticks, r.h.Word(ticks)+500)
	r.h.Call("keep_in_time")
}

// The processor stands still while the flash is written.
func TestNotOnTheAir(t *testing.T) {
	t.Parallel()
	d := rested(t)
	d.PutHalf(OurSaved, 0x3412)
	d.PutByte(onAir, 1)
	for range 80 {
		d.keepInTime()
	}
	d.wrote(t, 0)
	d.PutByte(onAir, 0)
	for range 8 {
		d.keepInTime()
	}
	check.Equal(t, d.saved().Log[231]&0xFFFF, 0x3412)
}

// What is in the memory at power-on is anything, and the clock goes round.
func TestTheClockAndTheMemoryMayBeginAnywhere(t *testing.T) {
	t.Parallel()
	for _, begins := range []int{0, 0xFFFFF000, 0x001FFFE0} {
		for name, junk := range map[string][]byte{"zeros": make([]byte, 8), "ones": {255, 255, 255, 255, 255, 255, 255, 255},
			"anything": {0x12, 0x34, 0x56, 0x78, 0x12, 0x34, 0x56, 0x78}} {
			check.Each(t, fmt.Sprintf("%x %s", begins, name), func(t *testing.T) {
				d := newAtDesk(t)
				d.keep()
				before := d.saved().Used
				d.Write(0x20009898, junk)
				d.Write(0x200098BC, junk[:2])
				d.PutHalf(OurSaved, 0x177)
				for n := range 20 {
					d.Put(ticks, (begins+500*n)&0xFFFFFFFF)
					d.Call("keep_in_time")
				}
				check.Equal(t, d.saved().Used, before+1, "places in the list")
				check.Equal(t, d.saved().Log[231]&0xFFFF, 0x177)
			})
		}
	}
}

// Nothing in the radio should. But if something did, every 1.5 s, the flash would last for weeks. So then it waits for longer, until power-off.
func TestSomethingThatChangesByItselfDoesNotWearItOut(t *testing.T) {
	t.Parallel()
	d := rested(t)
	for n := range 4000 {
		if n%6 == 0 {
			d.PutHalf(OurSaved, n)
		}
		d.keepInTime()
	}
	check.Equal(t, d.f.Erased, []int{emu.SettingsPage, emu.WordsPage}, "pages erased")
	check.Between(t, d.saved().Used, 0, 19, "places in the list") // once a minute
	comesBack := func(r flashed) bool {
		return string(r.again().h.Read(OurSaved, 2)) == string(r.h.Read(OurSaved, 2))
	}
	d.wait(3)
	check.That(t, comesBack(d.flashed), "it is not saved when it rests")
	d.PutByte(OurSaved, 7, 7)
	d.wait(1.75)
	check.That(t, !comesBack(d.flashed), "it is saved as fast as always")
	r := d.again() // after a new start it is as fast as before
	r.h.Put(ticks, 0)
	r.h.Call("keep_in_time")
	r.h.PutByte(OurSaved, 7, 7)
	for range 8 {
		r.keepInTime()
	}
	check.Equal(t, r.again().h.Read(OurSaved, 2), []byte{7, 7})
}

// That TUNE is running, that the radio is to be turned off, and what the head asks the main unit.
func TestWhatIsBusyIsNotSaved(t *testing.T) {
	t.Parallel()
	d := rested(t)
	d.Flag(passing, true)
	d.PutByte(Settings+0x48, 5, 0, 0, 0xB0)
	d.wait(40)
	d.fails(emu.Always)
	check.Equal(t, d.f.Words, 0, "words")
	d.setKeyType()
	d.keep()
	r := d.again()
	check.Equal(t, r.h.Word(Flags)&passing, 0, "it is still busy")
	check.Equal(t, r.h.Word(Settings+0x48), 0, "what the head asks")
}
