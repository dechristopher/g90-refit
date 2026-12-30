package audio

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The notch in the head: its settings, its place on the scope, and the way to the main unit.

const (
	notchState = 0x20008900 // for each kind of mode: where on the air, and the pitch it was set to; which are on; the page
	oldPlace   = 0x20005848 // where V1.108 had them
	zoomAt     = Settings + AtExtra
	freqAt     = Settings + AtFreq
	ritAt      = Settings + 0x54
	keyModeDn  = 0x18
	keyModeUp  = 0x28
	gray       = 0x9492
)

// notchDesk is a head with the notch on the NB button, unless there is something else.
type notchDesk struct{ *Buttons }

func onNB(t testing.TB, mode int) notchDesk {
	t.Helper()
	return notchDesk{NewButtons(t, TwoView{Mode: ModeOf(mode)})}
}

// kind is 0 for CW, 1 for SSB, 2 for data, 3 for AM and FM: each has a notch of its own.
func kind(mode int) int {
	switch mode {
	case CW, CWR:
		return 0
	case LSB, USB:
		return 1
	case LData, UData:
		return 2
	}
	return 3
}

func (d notchDesk) mode() int { return d.Byte(modeAt) }

func (d notchDesk) isOn() bool {
	return d.Byte(notchState+24)>>kind(d.mode())&1 != 0
}

func (d notchDesk) page() int { return d.Byte(notchState + 25) }

// setTo is the pitch it was set to.
func (d notchDesk) setTo() int { return int(int16(d.Half(notchState + 16 + 2*kind(d.mode())))) }

// setting is what is saved for a kind of mode. A width of 0 is never.
type setting struct {
	pitch, width int
	follows      bool
}

func (d notchDesk) saved() (out [4]setting) {
	for n, v := range emu.AsHalves(d.Read(OurSaved, 8)) {
		if v != 0xFFFF {
			out[n] = setting{2 * (v & 0xFFF), notchWidths[v>>12&7], v>>15 == 0}
		}
	}
	return out
}

// open opens the settings at a page: 0 on/off, 1 pitch, 2 width, 3 follow.
func (d notchDesk) open(page int) {
	d.T.Helper()
	d.Hold(KeyNB)
	d.next(page)
}

func (d notchDesk) next(times int) {
	d.T.Helper()
	for range times {
		d.Press(KeyNB)
	}
}

// shut closes them with the button.
func (d notchDesk) shut() { d.T.Helper(); d.Hold(KeyNB) }

// notch is a pitch and a width.
type notch struct{ pitch, width int }

var off notch

// sent is what the head puts into its frame.
func (d notchDesk) sent() (n notch) {
	d.T.Helper()
	d.Write(frame, d.Config())
	d.Call("before_crc")
	word := d.Uint(frame + AtExtra)
	check.Equal(d.T, word&63, d.Word(zoomAt), "the zoom")
	check.That(d.T, word&0xF7000000 == 0, "a bit too many in %#x", word)
	if pitch := word >> 10 & 0xFFF; pitch != 0 {
		return notch{2 * pitch, notchWidths[word>>22&3|word>>25&4]}
	}
	check.Equal(d.T, word&allBits, 0, "it is off, but not all of it")
	return off
}

func (d notchDesk) is(pitch, width int) {
	d.T.Helper()
	check.Equal(d.T, d.sent(), notch{pitch, width})
}
func (d notchDesk) isOff() { d.T.Helper(); check.Equal(d.T, d.sent(), off) }

// onDial says whether the dial changes the notch.
func (d notchDesk) onDial() bool { return d.Word(PopupOf) == 14 }

func (d notchDesk) isOpen(want bool) {
	d.T.Helper()
	check.That(d.T, d.onDial() == want, "the dial is on the notch: %v", !want)
}

func (d notchDesk) into(mode int) { d.PutByte(modeAt, mode) }
func (d notchDesk) moveTo(hz int) { d.Put(freqAt, hz) }

// readyAt is on, at this pitch, and the settings are closed.
func readyAt(t testing.TB, mode, pitch int) notchDesk {
	t.Helper()
	d := onNB(t, mode)
	d.Hold(KeyNB)
	d.Tune(1)
	d.next(1)
	d.Tune((pitch - d.setTo()) / 10)
	d.shut()
	d.isOpen(false)
	check.That(t, d.isOn() && d.setTo() == pitch && d.sent().pitch == pitch, "%d Hz: it is at %v", pitch, d.sent())
	return d
}

func hertz(hz int) string { return fmt.Sprint(hz, " Hz") }

// ---- the settings ----

// As for the noise blanker: hold, the dial changes, a press goes on, and after the last one the dial tunes again.
func TestTheSettingsOneAfterTheOther(t *testing.T) {
	t.Parallel()
	d := onNB(t, CW)
	start, icon := d.Freq(), d.Icon()
	d.isOff()
	d.Hold(KeyNB)
	d.MustShow("NOTCH", "OFF")
	d.isOpen(true)
	d.isOff()
	d.Tune(1)
	d.MustShow("NOTCH", "ON")
	d.is(900, 100) // 200 Hz beside the station
	d.next(1)
	d.MustShow("N PITCH", "900 Hz")
	d.Tune(-7)
	d.MustShow("N PITCH", "830 Hz")
	d.is(830, 100)
	d.next(1)
	d.MustShow("N WIDTH", "100 Hz")
	for _, width := range slices.Concat([]int{200, 300}, wideOnes, []int{1500}) {
		d.Tune(1)
		d.MustShow("N WIDTH", hertz(width))
		d.is(830, width)
	}
	d.Tune(-9)
	d.MustShow("N WIDTH", "50 Hz")
	d.is(830, 50)
	d.next(1)
	d.MustShow("N FOLLOW", "ON")
	d.Tune(1)
	d.MustShow("N FOLLOW", "OFF")
	d.Tune(1)
	d.MustShow("N FOLLOW", "ON")
	check.Equal(t, d.Freq(), start)
	d.next(1)
	d.Passes(3)
	d.isOpen(false)
	check.That(t, d.Icon() == icon, "the small window does not go away")
	d.is(830, 50)
	d.Tune(3)
	check.That(t, d.Freq() != start, "the dial does not tune")
	d.Hold(KeyNB)
	d.Tune(1)
	d.isOff()
	d.MustShow("NOTCH", "OFF")
	check.Equal(t, len(d.Stock), 0)
}

func TestOtherWaysToCloseThem(t *testing.T) {
	t.Parallel()
	for _, end := range []string{"hold", "wait"} {
		check.Each(t, end, func(t *testing.T) {
			d := onNB(t, CW)
			icon, start := d.Icon(), d.Freq()
			d.open(1)
			d.Tune(2)
			d.Ms(29_000)
			d.isOpen(true)
			d.Tune(1)
			d.Ms(28_000) // every turn gives it another 30 s
			d.isOpen(true)
			if end == "hold" {
				d.shut()
			} else {
				d.Ms(2100)
			}
			d.Passes(3)
			d.isOpen(false)
			check.That(t, d.Icon() == icon, "the small window does not go away")
			d.next(1)
			check.Equal(t, d.Stock, []string{"NB"}) // a press is stock's again
			d.Put(PopupOf, 0)
			d.Tune(1)
			check.That(t, d.Freq() != start, "the dial does not tune")
		})
	}
}

func TestOnAnyButtonAndOnlyThatOneGoesOn(t *testing.T) {
	t.Parallel()
	for n, key := range HeldButtons {
		check.Each(t, ButtonNames[n], func(t *testing.T) {
			on := slices.Repeat([]int{DoSpan}, 5)
			on[n] = DoNotch
			d := notchDesk{NewButtons(t, TwoView{}, on...)}
			d.Hold(key)
			for page := 1; page <= 3; page++ {
				d.Press(key)
				d.isOpen(true)
				check.Equal(t, d.page(), page)
			}
			d.Press(key)
			d.Passes(3)
			d.isOpen(false)
			check.Equal(t, len(d.Stock), 0)
			d.Press(key)
			check.Equal(t, d.Stock, []string{ButtonNames[n]})
			d.Passes(3)
			d.Hold(key)
			other, name := KeyPre, "PRE"
			if key == KeyPre {
				other, name = KeyCmp, "CMP"
			}
			d.Press(other)
			d.isOpen(true)
			check.Equal(t, d.page(), 0)
			check.Equal(t, d.Stock, []string{ButtonNames[n], name})
		})
	}
}

func TestAnotherFunctionOnTheDialClosesThem(t *testing.T) {
	t.Parallel()
	d := onNB(t, CW)
	d.Hold(KeyNB)
	d.Tune(1)
	d.Hold(KeyDial)
	d.Tune(40)
	check.Equal(t, d.RIT(), 40)
	d.isOpen(false)
	check.That(t, d.sent() != off, "it is off")
	d.next(1)
	check.Equal(t, d.Stock, []string{"NB"})
}

func TestItCanBeSwitchedByOneButton(t *testing.T) {
	t.Parallel()
	d := notchDesk{NewButton(t, KeyPre, DoNotchOnOff, TwoView{})}
	for mode, n := range map[int]notch{CW: {900, 100}, USB: {1000, 200}} { // each has its own
		d.into(mode)
		for _, says := range []string{"ON", "OFF", "ON"} {
			d.Hold(KeyPre)
			d.MustShow("NOTCH", says)
			d.isOpen(false)
			if says == "ON" {
				d.is(n.pitch, n.width)
			} else {
				d.isOff()
			}
		}
	}
}

func TestThePitchStaysWhereSomethingIsHeard(t *testing.T) {
	t.Parallel()
	for mode, edge := range map[int][2]int{CW: {450, 950}, CWR: {450, 950}, USB: {300, 3000}, LSB: {300, 3000}, UData: {100, 3100}, AM: {50, 3000},
		FM: {50, 4500}} {
		check.Each(t, mode, func(t *testing.T) {
			d, first := notchDesk{NewButtons(t, TwoView{Mode: ModeOf(mode), Filters: StockFilters})}, notch{1000, 200}
			if kind(mode) == 0 {
				first = notch{900, 100}
			}
			d.Hold(KeyNB)
			d.Tune(1)
			d.is(first.pitch, first.width)
			d.next(1)
			d.Tune(-700)
			d.is(edge[0], first.width)
			d.MustShow("N PITCH", hertz(edge[0]))
			d.Tune(700)
			d.is(edge[1], first.width)
		})
	}
}

// ---- it follows a carrier, or stays at one pitch ----

// pitchOf is what a carrier sounds like. It is written down mode by mode, from what these modes are.
func pitchOf(onAir int, d notchDesk, mode, tone int) int {
	zero := d.Freq() + d.RIT()
	switch mode {
	case USB, UData:
		return onAir - zero
	case LSB, LData:
		return zero - onAir
	case CW:
		return onAir - zero + tone
	case CWR:
		return zero - onAir + tone
	}
	panic("not in this mode")
}

// Tuning can leave it at any pitch.
func TestTheDialSetsRoundPitches(t *testing.T) {
	t.Parallel()
	for off, want := range map[int]int{4: 1510, -4: 1510, -6: 1520} {
		check.Each(t, off, func(t *testing.T) {
			d := readyAt(t, USB, 1500)
			d.moveTo(d.Freq() + off)
			d.is(1500-off, 200)
			d.open(1)
			d.Tune(1)
			d.is(want, 200)
		})
	}
}

func TestItFollowsTheCarrier(t *testing.T) {
	t.Parallel()
	for mode, pitch := range map[int]int{USB: 1500, UData: 1500, LSB: 1500, LData: 1500, CW: 850, CWR: 850} {
		check.Each(t, mode, func(t *testing.T) {
			d, away := readyAt(t, mode, pitch), pitch
			if kind(mode) == 0 {
				away -= 700
			}
			if mode == LSB || mode == LData || mode == CWR {
				away = -away
			}
			onAir := d.Freq() + away
			check.Equal(t, pitchOf(onAir, d, mode, 700), pitch)
			seen := map[int]bool{pitch: true}
			for _, move := range []func(){func() { d.Tune(5) }, func() { d.Tune(-9) }, func() { d.Hold(KeyDial); d.Tune(130) }, func() { d.Tune(-270) },
				func() { d.Press(KeyDial); d.Tune(3) }} {
				move()
				want := pitchOf(onAir, d, mode, 700)
				check.Near(t, float64(d.sent().pitch), float64(want), 1) // 2 Hz a step on the way
				seen[want] = true
			}
			check.That(t, len(seen) > 4, "it hardly moves: %v", seen)
		})
	}
}

// From one side to the other: each kind of mode has a notch of its own, see TestEachKindOfModeHasItsOwn.
func TestItFollowsThroughAChangeOfTheModeOrTheCWTone(t *testing.T) {
	t.Parallel()
	for _, modes := range [][]int{{USB, LSB, USB}, {UData, LData, UData}, {CW, CWR, CW}} {
		check.Each(t, modes[0], func(t *testing.T) {
			d := readyAt(t, modes[0], 850)
			onAir, width := d.Freq()+850, 200
			if modes[0] == CW {
				onAir, width = onAir-700, 100
			}
			d.moveTo(onAir - 100)
			for _, mode := range modes {
				d.into(mode)
				want := pitchOf(onAir, d, mode, 700)
				check.Equal(t, want, map[int]int{CW: 800, CWR: 600, LSB: -100, LData: -100, USB: 100, UData: 100}[mode])
				if want > 0 {
					d.is(want, width)
				} else {
					d.isOff()
				}
			}
			if modes[0] == CW {
				d.Put(Settings+AtTone, d.Uint(Settings+AtTone)&^0xFFF0|600<<4)
				check.Equal(t, pitchOf(onAir, d, CW, 600), 700)
				d.is(700, width)
			}
		})
	}
}

func TestOffWhileTheCarrierCannotBeHeardAndBackWithIt(t *testing.T) {
	t.Parallel()
	d := readyAt(t, USB, 1500)
	home := d.Freq()
	for _, c := range [][2]int{{1500, 0}, {1470, 0}, {1440, 60}, {-4200, 5700}, {-4500, 0}, {7_000_000, 0}, {-14_000_000, 0}, {0, 1500}} {
		d.moveTo(home + c[0])
		if c[1] == 0 {
			d.isOff()
		} else {
			d.is(c[1], 200)
		}
	}
	d.moveTo(home + 100_000)
	d.open(1)
	d.MustShow("N PITCH", "---")
	d.Tune(-1) // the dial fetches it
	n := d.sent()
	check.That(t, n == notch{3000, 200} || n == notch{300, 200}, "it is at %v", n)
}

func TestSwitchingItOnFindsAPlaceThatCanBeHeard(t *testing.T) {
	t.Parallel()
	d := readyAt(t, USB, 1500)
	d.Hold(KeyNB)
	d.Tune(1)
	d.shut()
	start := d.Freq()
	d.Tune(2) // still near: it is where it was
	d.Hold(KeyNB)
	d.Tune(1)
	check.Equal(t, d.sent().pitch, 1500+start-d.Freq())
	check.That(t, d.Freq() != start, "the dial does not tune")
	d.Tune(1)
	d.shut()
	for _, hz := range []int{7_030_000, 3_700_000} { // out of reach: where the dial had put it last
		last := d.setTo()
		d.moveTo(hz)
		d.Hold(KeyNB)
		d.Tune(1)
		d.is(last, 200)
		d.next(1)
		d.Tune(70)
		d.shut()
		d.is(last+700, 200)
		d.Hold(KeyNB)
		d.Tune(1)
		d.shut()
		d.isOff()
	}
	check.Equal(t, d.setTo(), 1500+2*700)
}

func TestOrItStaysAtOnePitch(t *testing.T) {
	t.Parallel()
	for mode, pitch := range map[int]int{USB: 1500, CWR: 850, AM: 1500} {
		check.Each(t, mode, func(t *testing.T) {
			d := readyAt(t, mode, pitch)
			if mode != AM { // there it always does
				d.other()
			}
			start := d.Freq()
			d.Tune(20)
			d.Hold(KeyDial)
			d.Tune(200)
			d.Press(KeyDial)
			check.That(t, d.Freq() != start && d.RIT() == 200, "the dial does not tune, or RIT is %d", d.RIT())
			check.Equal(t, d.sent().pitch, pitch)
		})
	}
}

// other changes whether it follows.
func (d notchDesk) other() {
	d.T.Helper()
	d.open(3)
	d.Tune(1)
	d.next(1)
	d.Passes(3)
}

// The dial, the mode or RIT may change between the copy that is sent and the next one.
func TestThePitchBelongsToTheFrequencyInTheSameFrame(t *testing.T) {
	t.Parallel()
	d := readyAt(t, USB, 1500)
	d.Write(frame, d.Config())
	word := func() int { d.Call("before_crc"); return d.Uint(frame+AtExtra) >> 10 }
	check.Equal(t, word(), notchOf(1500, 200)>>10)
	for _, change := range []func(){func() { d.moveTo(d.Freq() + 300) }, func() { d.PutHalf(ritAt, 100) }, func() { d.into(CW) }} {
		change()
		check.Equal(t, word(), notchOf(1500, 200)>>10)
	}
}

func TestFollowingStartsFromWhereItIs(t *testing.T) {
	t.Parallel()
	d := readyAt(t, USB, 1500)
	d.moveTo(d.Freq() + 200)
	d.other()
	d.is(1300, 200)
	d.moveTo(d.Freq() + 5000)
	d.is(1300, 200)
	d.other()
	d.is(1300, 200)
	d.moveTo(d.Freq() - 100)
	d.is(1400, 200)
}

// On or off, the pitch, the width, and whether it follows. LSB and USB share one, and so do the others with two.
func TestEachKindOfModeHasItsOwn(t *testing.T) {
	t.Parallel()
	d, modes := onNB(t, CW), []int{CW, USB, UData, AM}
	want := map[int]notch{CW: {870, 50}, USB: {1500, 1000}, UData: {2100, 500}, AM: {1230, 300}}
	for _, mode := range modes {
		d.into(mode)
		d.isOff() // the one before was on
		d.open(0)
		d.Tune(1)
		d.next(1)
		d.Tune((want[mode].pitch - d.setTo()) / 10)
		d.next(1)
		d.Tune(slices.Index(notchWidths, want[mode].width) - slices.Index(notchWidths, d.sent().width))
		d.next(1)
		if mode == USB || mode == AM {
			d.Tune(1) // these do not follow
		}
		d.next(1)
		d.Passes(3)
		check.Equal(t, d.sent(), want[mode])
		d.isOpen(false)
	}
	check.Equal(t, d.saved(), [4]setting{{870, 50, true}, {1500, 1000, false}, {2100, 500, true}, {1230, 300, false}})
	for _, c := range []struct {
		mode, twin int
		there      notch // what follows is lower there, or on the other side
	}{{CW, CWR, notch{530, 50}}, {USB, LSB, want[USB]}, {UData, LData, off}, {AM, FM, want[AM]}} {
		d.into(c.mode)
		check.Equal(t, d.sent(), want[c.mode])
		d.into(c.twin)
		check.Equal(t, d.sent(), c.there)
	}
	d.into(USB)
	d.Tune(30)
	check.Equal(t, d.sent(), want[USB]) // it stays at its pitch
	d.Tune(-30)
	d.into(UData)
	d.Tune(30)
	check.That(t, d.sent().pitch < want[UData].pitch, "it does not follow its carrier")
	d.Tune(-30)
	d.into(USB)
	d.open(0)
	d.Tune(1)
	d.shut()
	want[USB] = off
	for _, mode := range modes {
		d.into(mode)
		check.Equal(t, d.sent(), want[mode])
	}
}

// ---- what is saved ----

const (
	settingsPage = 0x0803E000
	loadSettings = 0x080101A8
	saveSettings = 0x0800FF44
)

// What the dial has set, that it is on, and where on the air. V1.153 only saved the first.
func TestWhatIsSaved(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ mode, pitch, start int }{{CW, 860, 900}, {USB, 1700, 1000}, {LData, 1700, 1000}, {AM, 1700, 1000}} {
		for _, follow := range []bool{true, false} {
			check.Each(t, fmt.Sprint(c.mode, " ", follow), func(t *testing.T) {
				d, first, want := onNB(t, c.mode), notch{c.start, 200}, notch{c.pitch, 700}
				if c.mode == CW {
					first.width, want.width = 100, 500
				}
				others := d.Read(oldPlace, 4)
				d.open(0)
				d.Tune(1)
				check.Equal(t, d.sent(), first)
				check.Equal(t, d.saved(), [4]setting{}) // only looked at
				d.next(1)
				d.Tune((c.pitch - c.start) / 10)
				d.next(1)
				d.Tune(3)
				d.next(1)
				if !follow {
					d.Tune(1)
				}
				d.next(1)
				check.Equal(t, d.sent(), want)
				var ours [4]setting
				ours[kind(c.mode)] = setting{want.pitch, want.width, follow}
				check.Equal(t, d.saved(), ours)
				check.Equal(t, d.Read(oldPlace, 4), others) // what V1.108 had saved stays, for a way back
				freq, there := d.Freq(), d.Read(notchState, 25)
				SwitchOffAndOn(d.Head)
				check.Equal(t, d.saved(), ours)
				check.Equal(t, d.Read(notchState, 28), append(there, 0, 0, 0))
				check.Equal(t, d.sent(), want)
				check.Equal(t, d.Freq(), freq)
				pages := d.Read(settingsPage, 0x1000)
				d = onNB(t, c.mode) // one with a screen
				d.Write(settingsPage, pages)
				d.Call(loadSettings)
				check.Equal(t, d.saved(), ours)
				check.Equal(t, d.sent(), want)
				d = onNB(t, c.mode)
				d.Write(settingsPage, append(pages[:0x4C0], bytes.Repeat([]byte{0xFF}, 0x1000-0x4C0)...)) // as V1.153 leaves it
				d.Call(loadSettings)
				check.Equal(t, d.saved(), ours)
				d.isOff()
				d.moveTo(freq + 50_000) // another frequency: the pitch is where it starts
				d.open(0)
				d.isOff()
				check.That(t, !d.isOn() && d.page() == 0 && d.setTo() == c.pitch, "it is on, or at %d Hz", d.setTo())
				d.Tune(1)
				check.Equal(t, d.sent(), want)
				d.Passes(3)
				d.shut()
				d.moveTo(freq + 50_100)
				check.Equal(t, d.sent() == want, !follow || c.mode == AM, "it stays")
			})
		}
	}
}

// Stock's settings are saved as before, and what is between them and ours and behind ours stays erased.
func TestNothingElseInThePageChanges(t *testing.T) {
	t.Parallel()
	count := func(first, last int) []byte {
		out := make([]byte, last-first)
		for n := range out {
			out[n] = byte(first + n)
		}
		return out
	}
	save := func(patches ...string) (page []byte, steps []string) {
		h := emu.NewHead(t, patches...)
		for name, at := range map[string]int{"open": 0x08005404, "close": 0x0800541C, "erase": 0x0800542C, "write": 0x080054F8} {
			h.On(at, func() { steps = append(steps, name) })
		}
		h.Write(settingsPage, bytes.Repeat([]byte{0xA5}, 0x800))
		h.Write(settingsPage+0x800, bytes.Repeat([]byte{0x12}, 16))
		h.Write(Settings, count(1, 97))
		h.Write(0x200071DC, slices.Concat(count(0, 512), count(0, 160)))
		h.Write(OurSaved, count(100, 228))
		h.Write(Newer, count(1, 9))
		h.Write(0x2000587C, count(200, 228)) // the callsign: V1.149 had a copy behind them
		h.Call(saveSettings)
		return h.Read(settingsPage, 0x810), steps
	}
	ours, steps := save(emu.HeadPatches()...)
	stock, stockSteps := save("zoom-head") // that one has nothing to do with saving
	equal := func(from, to int, want []byte) {
		t.Helper()
		check.Equal(t, ours[from:to], want, fmt.Sprintf("%#x to %#x", from, to))
	}
	erased := func(size int) []byte { return bytes.Repeat([]byte{0xFF}, size) }
	equal(0, 0x400, stock[:0x400])
	check.Equal(t, stock[0x38C:0x800], erased(0x474))
	equal(0x5B4, len(ours), stock[0x5B4:])
	equal(0x4A0, 0x4BC, append(erased(24), emu.Words(1)...)) // the filters before; room for more; the number, and a sum
	equal(0x400, 0x488, append(count(100, 228), count(1, 9)...))
	values := map[byte]bool{}
	for _, b := range stock[0x60:0x300] {
		values[b] = true
	}
	check.Equal(t, len(values), 256)
	check.Equal(t, stock[0x800:], bytes.Repeat([]byte{0x12}, 16))
	more := Count(emu.AsWords(ours[0x400:0x5B4]), func(v int) bool { return v != -1 }) // the others are there already
	writes := func(n int) []string {
		return slices.Concat([]string{"open", "erase"}, slices.Repeat([]string{"write"}, n), []string{"close"})
	}
	check.Equal(t, stockSteps, writes(227))
	check.Equal(t, steps, writes(227+more))
}

// As the other settings of ours. It loads, puts its own back to their defaults, saves and loads again.
func TestAFactoryResetLeavesThem(t *testing.T) {
	t.Parallel()
	d := onNB(t, USB)
	d.open(2)
	d.Tune(3)
	d.shut()
	before, ours := d.saved(), d.Read(oldPlace, 4)
	check.Equal(t, before, [4]setting{1: {0, 700, true}})
	d.Call(saveSettings)
	d.Write(OurSaved, make([]byte, 8))
	d.Skip(0x0800E4E0, 0x080108AC)
	d.Call(0x08010208)
	check.Equal(t, d.saved(), before)
	check.Equal(t, d.Read(oldPlace, 4), ours)
}

// A width for CW and one for the rest, XOR their defaults, and whether it follows; 255 = never saved.
func TestWhatAnOlderVersionHasSavedGoesOn(t *testing.T) {
	t.Parallel()
	for cw := range 4 {
		for other := range 4 {
			for _, last := range []int{0x80, 0x21, 0xFF} {
				check.Each(t, []int{cw, other, last}, func(t *testing.T) {
					d := onNB(t, CW)
					first := other<<6 | cw<<4 | 7
					d.PutByte(oldPlace+2, first, last)
					for _, mode := range []int{CW, USB, UData, AM} {
						width, follow := narrowOnes[other^2], "ON"
						if mode == CW {
							width = narrowOnes[cw^1]
						}
						if last == 0x80 {
							follow = "OFF"
						}
						d.into(mode)
						d.open(0)
						d.Tune(1)
						check.Equal(t, d.sent().width, width)
						d.next(3)
						d.MustShow("N FOLLOW", follow)
						d.next(1)
						d.Passes(3)
					}
					check.Equal(t, d.saved(), [4]setting{})
					check.Equal(t, d.Read(oldPlace+2, 2), emu.Bytes(first, last))
					d.open(1)
					d.Tune(-1)
					d.shut() // in AM. From now on it is in the new place
					check.Equal(t, d.saved(), [4]setting{3: {990, narrowOnes[other^2], last != 0x80}})
				})
			}
		}
	}
}

func TestOnlyWhatCanBeHeardIsSaved(t *testing.T) {
	t.Parallel()
	stays := func(d notchDesk, away int) {
		d.moveTo(d.Freq() + away)
		d.open(3)
		d.Tune(1)
		d.shut()
	}
	d := readyAt(t, USB, 1500)
	check.Equal(t, d.saved()[1], setting{1500, 200, true})
	stays(d, 1600) // now the carrier is 100 Hz on the other side
	check.Equal(t, d.saved()[1], setting{1500, 200, false})
	d.isOff()
	d = readyAt(t, USB, 1500)
	stays(d, 301)
	check.Equal(t, d.saved()[1], setting{1198, 200, false})
	d.is(1198, 200) // here it stays
}

func TestTheModeMayChangeWhileTheyAreOpen(t *testing.T) {
	t.Parallel()
	d := onNB(t, USB)
	d.open(1)
	d.Tune(5)
	check.Equal(t, d.saved()[1].pitch, 1050)
	d.Press(keyModeDn)
	d.Passes(2)
	check.Equal(t, d.mode(), LData)
	d.MustShow("N PITCH", "1000 Hz")
	d.isOpen(true)
	check.Equal(t, d.saved()[2], setting{})
	d.Press(keyModeUp)
	d.Passes(2)
	check.Equal(t, d.mode(), USB)
	d.MustShow("N PITCH", "1050 Hz")
	d.Ms(28_000)
	d.isOpen(true)
	d.Ms(2_100)
	d.Passes(3)
	d.isOpen(false)
	icon := d.Icon()
	for _, key := range []int{keyModeDn, keyModeUp} {
		d.Press(key)
		d.Passes(3)
	}
	d.isOpen(false)
	check.That(t, d.Icon() == icon, "something appears") // they are closed
	d.open(1)
	d.into(CW)
	d.Tune(1)
	d.MustShow("N PITCH", "910 Hz")
	saved := d.saved()
	check.Equal(t, Map(saved[:], func(s setting) int { return s.pitch }), []int{910, 1050, 0, 0})
	d.next(1)
	d.MustShow("N WIDTH", "100 Hz")
}

func TestTheOtherSettingsInTheSameBytesLeaveItAlone(t *testing.T) {
	t.Parallel()
	d := NewButton(t, KeyMW, DoSpan, TwoView{})
	d.PutByte(oldPlace+2, 0xB0, 0x80)
	d.Put(zoomAt, 51)
	d.Hold(KeyMW)
	check.Equal(t, d.Read(oldPlace+2, 2), []byte{0xB0, 0x80 | 51})
	check.Equal(t, d.Word(zoomAt), 0)
	d.Hold(KeyMW)
	check.Equal(t, d.Word(zoomAt), 51)
	d.PutByte(oldPlace+2, 0xB0)
	d.Set("Key Debounce", 1) // from 5 to 6 ms
	check.Equal(t, d.Byte(oldPlace+2), 0xB0|6^5)
}

func TestARadioThatNeverSavedAnything(t *testing.T) {
	t.Parallel()
	d := onNB(t, CW)
	d.PutByte(Settings+0x5F, 0xFF)
	d.Hold(KeyNB)
	d.Tune(1)
	before := d.sent().pitch
	d.moveTo(d.Freq() + 40)
	check.Equal(t, d.sent().pitch, before-40) // it follows
}

// ---- both units together ----

func TestFromTheDialToTheFilter(t *testing.T) {
	t.Parallel()
	const message = -1
	s := NewShack(t, ShackView{Messages: map[int]Message{1: {Text: "PARIS"}}})
	is := func(want int) {
		t.Helper()
		word := s.Main.Uint(Frame + AtExtra)
		if word>>29 != 0 {
			word = message
		} else {
			word &= allBits
		}
		check.Equal(t, word, want)
	}
	turn := func(clicks, want int) {
		t.Helper()
		s.Head.Turn(emu.Dial, clicks)
		s.Run(150)
		is(want)
	}
	s.Head.PutByte(0x200071C7, 0)
	s.Head.Put(emu.Keys, KeyNB)
	s.Run(1200)
	s.Head.Put(emu.Keys, 0)
	s.Run(100)
	is(0)
	turn(1, notchOf(900, 100))
	s.Press(KeyNB)
	turn(-5, notchOf(850, 100))
	s.Press(KeyNB)
	turn(3, notchOf(850, 500)) // a wide one
	turn(-3, notchOf(850, 100))
	s.Send(1)
	s.Run(400)
	check.Equal(t, s.Playing(), 1)
	is(message)
	s.Run(9000)
	check.Equal(t, s.Playing(), 0)
	is(notchOf(850, 100))
}

// ---- on the scope ----

const scopeRow = 76 + 20 // no line of the grid, and no label

// scope is the picture with a flat trace at the bottom.
func (d notchDesk) scope(transmit bool) *emu.Picture {
	d.T.Helper()
	*d.LCD = emu.Picture{}
	for range 30 {
		d.SpectrumAt(make([]int, 160), transmit, 0)
	}
	return d.Look()
}

func (d notchDesk) row() []uint16 { d.T.Helper(); return d.scope(false)[scopeRow][:] }

func are(color uint16) func(uint16) bool { return func(c uint16) bool { return c == color } }

// passband has blue and green, and hardly any red. It is brighter on a line of the grid.
func passband(row []uint16, red uint16) []int {
	return Where(row, func(c uint16) bool { return c>>11 > 7 && c&31 < red && c != Orange })
}

// The tests of the zoom check the passband against the signals of the main unit, so this ties the line to them.
func TestItIsDrawnWhereThePassbandHasThatPitch(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{USB, LSB, CW, CWR} {
		for _, c := range [][2]int{{0, 0}, {50, 0}, {50, 300}, {55, -120}} {
			check.Each(t, fmt.Sprint(mode, " ", c), func(t *testing.T) {
				d := notchDesk{NewButtons(t, TwoView{Mode: ModeOf(mode), Filters: StockFilters})}
				d.Put(zoomAt, c[0])
				d.PutHalf(ritAt, c[1])
				inside := Where(d.row(), func(v uint16) bool { return v>>11 > 7 && v&31 < 5 })
				left, right := inside[0], inside[len(inside)-1]
				d.open(0)
				d.Tune(1)
				d.next(1)
				ends := [2]int{left, right}
				if mode == LSB || mode == CWR {
					ends = [2]int{right, left}
				}
				for n, column := range ends {
					d.Tune(1400*n - 700)
					row := d.row()
					white := Where(row, are(emu.White))
					if column <= 2 || column >= 157 { // the passband goes on beyond the edge of the screen
						check.That(t, len(white) <= 1, "lines at %v", white)
						continue
					}
					found := len(white) == 1 && white[0] >= column-1 && white[0] <= column+1
					check.That(t, found || slices.Contains(row[column-1:column+2], Orange), "lines at %v, not at %d", white, column) // the dial comes first
				}
			})
		}
	}
}

// Both halves are rounded, and there is the line.
func TestTheGapIsAsWideAsTheNotch(t *testing.T) {
	t.Parallel()
	for width, columns := range map[int]int{50: 7, 100: 11, 200: 21, 300: 31} {
		check.Each(t, width, func(t *testing.T) {
			d := readyAt(t, CW, 850)
			d.Put(zoomAt, 55) // 1.6 kHz: 10 Hz a column
			d.PutHalf(OurSaved, slices.Index(notchWidths, width)<<12|425)
			d.moveTo(d.Freq() + 100) // to the middle of the passband
			row := d.row()
			line := Where(row, are(emu.White))
			check.Equal(t, len(line), 1)
			before, after := 0, emu.WIDTH // there is some of the passband on both sides
			for _, x := range passband(row, 4) {
				if x < line[0] {
					before = x
				} else if x > line[0] {
					after = min(after, x)
				}
			}
			check.Equal(t, after-before-1, columns)
			check.Equal(t, line[0]-before, after-line[0], "on both sides")
		})
	}
}

func inARow(at []int) bool { return at[len(at)-1]-at[0] == len(at)-1 }

func different(a, b []uint16) (at []int) {
	for x := range a {
		if a[x] != b[x] {
			at = append(at, x)
		}
	}
	return at
}

func TestAWideGap(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{USB, LSB} {
		for _, width := range wideOnes {
			check.Each(t, fmt.Sprint(mode, " ", width), func(t *testing.T) {
				d, without := readyAt(t, mode, 1600), onNB(t, mode)
				d.Put(zoomAt, 50) // 5 kHz: 31.25 Hz a column
				without.Put(zoomAt, 50)
				d.PutHalf(OurSaved+2, slices.Index(notchWidths, width)<<12|800)
				row := d.row()
				gap, line := different(row, without.row()), Where(row, are(emu.White))
				check.Near(t, float64(len(gap)), float64(width)/31.25, 2, "columns")
				check.That(t, inARow(gap) && len(line) == 1, "the gap: %v, lines: %v", gap, line)
				check.Near(t, float64(gap[0]+gap[len(gap)-1])/2, float64(line[0]), 0.5, "the middle")
				for _, x := range gap {
					check.That(t, row[x] == emu.Black || row[x] == emu.White, "%d: %#x in the gap", x, row[x])
				}
				side := 1600 / 31.25
				if mode == LSB {
					side = -side
				}
				check.Near(t, float64(line[0]), 80+side, 1.2, "the line")
			})
		}
	}
}

func TestAWideGapEndsAt0Hz(t *testing.T) {
	t.Parallel()
	const pitch, column = 400, 31.25
	for mode, rit := range map[int]int{USB: 300, LSB: -300, AM: 0} { // so the dial is elsewhere
		check.Each(t, mode, func(t *testing.T) {
			d, without := readyAt(t, mode, pitch), onNB(t, mode)
			for _, x := range []notchDesk{d, without} {
				x.Put(zoomAt, 50)
				x.PutHalf(ritAt, rit)
			}
			d.PutHalf(OurSaved+2*kind(mode), 7<<12|pitch/2)
			if mode != AM { // it follows, and was moved with RIT
				d.open(1)
				d.Tune(-300)
				d.Tune((pitch - 300) / 10)
				d.shut()
				d.Passes(3)
			}
			d.is(pitch, 1500)
			a, b := d.scope(false), without.scope(false)
			columns := ColumnsWhere(0, func(x, y int) bool { return y > 76 && y < 112 && a[y][x] != b[y][x] })
			first, last := float64(columns[0]), float64(columns[len(columns)-1])
			zero := 80 + float64(rit)/column
			switch mode {
			case USB:
				check.Between(t, first-zero, 0, 1.5)
				check.Near(t, last-zero, 1150/column, 1.5)
			case LSB:
				check.Between(t, zero-last, 0, 1.5)
				check.Near(t, zero-first, 1150/column, 1.5)
			case AM: // the receiver is 100 Hz higher
				check.Near(t, first-80, -1050/column, 1.5)
				check.Near(t, last-80, 1250/column, 1.5)
			}
		})
	}
}

func TestFromFarAwayThereIsOnlyTheLine(t *testing.T) {
	t.Parallel()
	for _, width := range []int{200, 500} { // less than a column, and a bit more: a gap would be one on each side
		check.Each(t, width, func(t *testing.T) {
			d := readyAt(t, USB, 1500)
			d.Put(zoomAt, 0)
			d.PutHalf(OurSaved+2, slices.Index(notchWidths, width)<<12|750)
			row := d.row()
			check.Equal(t, d.sent().width, width)
			check.Equal(t, Where(row, are(emu.White)), []int{85})
			check.That(t, row[84] != 0 && row[86] != 0, "there is a gap")
		})
	}
}

func TestGrayWhileItDoesNothing(t *testing.T) {
	t.Parallel()
	d := onNB(t, USB)
	plain := d.scope(false)
	lines := func(p *emu.Picture, grays, whites int) {
		t.Helper()
		row := p[scopeRow][:]
		check.Equal(t, []int{Count(row, are(gray)), Count(row, are(emu.White))}, []int{grays, whites}, "gray and white")
	}
	lines(plain, 0, 0)
	d.Hold(KeyNB) // off, but the settings are open: where it would be
	open := d.scope(false)
	lines(open, 1, 0)
	check.Equal(t, len(different(open[scopeRow][:], plain[scopeRow][:])), 1)
	d.shut()
	d.Passes(3)
	check.That(t, slices.Equal(d.row(), plain[scopeRow][:]), "it does not go away")
	d.Hold(KeyNB)
	d.Tune(1)
	d.shut()
	lines(d.scope(false), 0, 1)
	d.Put(zoomAt, 0)
	d.moveTo(d.Freq() + 3000) // below 0 Hz
	lines(d.scope(false), 1, 0)
}

func TestTheOneOfAnotherModeIsNotDrawn(t *testing.T) {
	t.Parallel()
	d, plain := onNB(t, USB), onNB(t, USB).row()
	d.Hold(KeyNB)
	d.shut()
	d.Passes(3) // looked at once, so it has a place; it is off
	d.into(CW)
	d.Hold(KeyNB)
	d.Tune(1)
	d.shut()
	d.Passes(3)
	check.Equal(t, Count(d.row(), are(emu.White)), 1)
	d.into(USB)
	check.That(t, slices.Equal(d.row(), plain), "it is drawn in USB")
	d.Hold(KeyNB)
	row := d.row()
	check.That(t, Count(row, are(gray)) == 1 && Count(row, are(emu.White)) == 0 && len(different(row, plain)) == 1, "there is a gap, or no gray line")
}

func TestTheRestOfThePictureStays(t *testing.T) {
	t.Parallel()
	d, without := readyAt(t, CW, 850), onNB(t, CW)
	look := func(x notchDesk) *emu.Picture {
		x.Put(zoomAt, 50)
		x.Put(ritAt, 2*300<<16) // XIT, so there is a light blue line
		p := x.scope(false)
		x.Passes(3)
		return p
	}
	a, b := look(d), look(without)
	columns := ColumnsWhere(0, func(x, y int) bool { return y >= 76 && y < 113 && a[y][x] != b[y][x] })
	check.That(t, len(columns) >= 1 && len(columns) <= 6 && inARow(columns), "it changes %v", columns)
	check.Equal(t, d.scope(true)[scopeRow], without.scope(true)[scopeRow], "while it transmits")
}

func TestAMHasTwoAndFMNone(t *testing.T) {
	t.Parallel()
	for mode, near := range map[int][]int{AM: {80 - 900*160/5000 - 1, 80 + 1100*160/5000}, FM: nil} {
		d := onNB(t, mode)
		d.Hold(KeyNB)
		d.Tune(1)
		far := Where(d.row(), are(emu.White))
		check.Equal(t, len(far), len(near))
		check.That(t, far == nil || far[0]+far[1] == 160, "they are at %v", far)
		d.is(1000, 200)
		d.Put(zoomAt, 50) // 31.25 Hz a column. The receiver is 100 Hz above the dial
		check.Equal(t, Where(d.row(), are(emu.White)), near)
	}
}

func TestFuncAndHoldIsTheMenuAndNotTheNotch(t *testing.T) {
	t.Parallel()
	d := onNB(t, CW)
	for n, key := range HeldButtons {
		check.Equal(t, ListOf(t, d.Choose(key, 0, KeyExit)).Title, fmt.Sprintf("User define %d: %s", n+3, ButtonNames[n]))
	}
	d.isOpen(false)
}

// ---- the same in the system menu ----

func when(yes bool, a, b string) string {
	if yes {
		return a
	}
	return b
}

// All four settings, for the mode that is set: afterwards the radio is in the same state.
func TestTheNotchInTheMenuAsWithItsButton(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{CW, CWR, USB, LSB, UData, AM, FM} {
		for _, c := range [][4]int{{1, 13, 0, 0}, {1, -11, 3, 1}, {0, 4, 0, 0}, {1, 999, -1, 1}, {1, -999, 99, 0}} { // on, pitch, width, follow
			check.Each(t, fmt.Sprint(mode, " ", c), func(t *testing.T) {
				button, menu := onNB(t, mode), onNB(t, mode)
				button.open(0)
				for _, clicks := range c {
					if clicks != 0 {
						button.Tune(clicks)
					}
					button.next(1)
				}
				pictures := menu.In("Notch", ByKnob(c[0]), ByDial(1), ByKnob(c[1]), ByDial(1), ByKnob(c[2]), ByDial(1), ByKnob(-c[3]))
				same := func() {
					t.Helper()
					check.Equal(t, menu.sent(), button.sent())
					check.Equal(t, menu.Freq(), button.Freq())
				}
				same()
				check.Equal(t, menu.sent() == off, c[0] == 0, "it is off")
				check.Equal(t, menu.saved(), button.saved())
				check.Equal(t, menu.Read(notchState, 0x18), button.Read(notchState, 0x18))
				lines := map[string]string{}
				for _, page := range PagesOf(t, pictures) {
					for _, l := range page.Lines {
						lines[l.Name] = l.Value
					}
				}
				check.Equal(t, []string{lines["Notch"], lines["Notch Pitch"], lines["Notch Follow"]},
					[]string{when(c[0] == 1, "On", "Off"), hertz(button.setTo()), when(c[3] == 0, "On", "Off")})
				menu.Tune(3)
				button.Tune(3)
				same()
			})
		}
	}
}

func TestTheMenuShowsWhatTheButtonHasSet(t *testing.T) {
	t.Parallel()
	d := readyAt(t, USB, 1700)
	d.open(2)
	d.Tune(2)
	d.shut()
	seen := d.In("Notch Width")[0]
	for name, want := range map[string]string{"Notch": "On", "Notch Pitch": "1700 Hz", "Notch Width": "500 Hz", "Notch Follow": "On"} {
		check.Equal(t, valueIn(t, seen, name), want, name)
	}
	saved, state, sent := d.saved(), d.Read(notchState, 0x18), d.sent()
	d.In("Digital NR", Times(6, ByDial(1))...)
	check.Equal(t, d.saved(), saved) // looking at them changes nothing
	check.Equal(t, d.Read(notchState, 0x18), state)
	check.Equal(t, d.sent(), sent)
	d.Hold(KeyNB)
	d.MustShow("NOTCH", "ON")
}
