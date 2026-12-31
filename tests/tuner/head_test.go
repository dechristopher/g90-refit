package tuner_test

import (
	"fmt"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// TUNE on the head.

const (
	tuneKey     = 0x0800CB50 // what the button does
	powerIsUp   = 0x40010808 // the POWER key is not down, which would end TUNE
	stateAt     = FromMain + 4
	frameIsHere = 0x20000334
	idle        = 0
	tuning      = 2
)

// from says which state the main unit has, from so many ms after the request on.
type from struct{ ms, state int }

// pressTune holds TUNE. Returns how long it asked for it, in ms.
func pressTune(d *Desk, states ...from) int {
	d.T.Helper()
	now, asked := 0, -1
	d.OnDelay = func(ms int) {
		for range ms {
			now++
			if asked < 0 && d.Word(Flags)&FlagTuning != 0 {
				asked = now
			}
			check.That(d.T, now < 20_000, "it does not end")
			state := -1
			for _, s := range states {
				if asked >= 0 && now-asked >= s.ms {
					state = s.state
				}
			}
			if state >= 0 {
				d.Put(stateAt, d.Word(stateAt)&^3|state)
				d.PutByte(frameIsHere, 1)
			}
		}
	}
	d.PutByte(powerIsUp, 4)
	d.Call(tuneKey, 0)
	check.Equal(d.T, d.Word(Flags)&FlagTuning, 0, "it still asks")
	return now - asked
}

func TestTUNEEndsWhenTheMainUnitHasFinished(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ took, least, most int }{{130, 200, 330}, {300, 370, 500}, {1500, 1500, 1750}} {
		check.Each(t, c.took, func(t *testing.T) {
			d := NewSaved(t)
			before := d.Word(Flags)
			check.Between(t, pressTune(d, from{0, matched}, from{80, tuning}, from{80 + c.took, matched}), c.least, c.most+80, "ms")
			check.Equal(t, d.Word(Flags), before&^(FlagTuning|FlagPTT)|FlagTuner, "the flags")
			check.Equal(t, d.Byte(0x200071C7), 0, "it transmits")
		})
	}
}

func TestStockWaitsASecondAtLeast(t *testing.T) {
	t.Parallel()
	check.That(t, pressTune(NewDesk(t, "head"), from{0, matched}, from{80, tuning}, from{300, matched}) >= 1000, "it is faster")
}

func TestAnOldMainUnitAndNoAnswer(t *testing.T) {
	t.Parallel()
	check.Between(t, pressTune(NewSaved(t), from{0, matched}), 1000, 1099, "ms") // outside the bands, for example. As in stock
	check.Between(t, pressTune(NewSaved(t), from{0, matched}, from{80, tuning}, from{1800, matched}), 1800, 1999, "ms")
}

func TestStocksTUNEDoesNotAsk(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Put(Settings+AtFreq, 4_800_000)
	d.Passes(2)
	check.That(t, !d.MayTransmit(), "it may transmit at 4.8 MHz")
	check.That(t, pressTune(d, from{0, matched}, from{80, tuning}, from{300, matched}) > 300, "it does not wait")
}

// swrByte is an SWR as the frame has it.
func swrByte(swr float64) int { return min(44, int((swr-1)*14.66+0.5)) }

// how the main unit answers, and what the two screens make of it: the small window, and the card.
type how struct {
	state, version, swr       int
	title, text, value, below string
	color                     int
}

func results() []how {
	const old = 0x1136 // it does not tell the SWR
	var out []how
	for _, c := range []struct {
		swr   float64
		color int
	}{{1.2, InGreen}, {1.0, InGreen}, {2.0, InGreen}, {2.7, InAmber}} {
		swr := fmt.Sprintf("SWR %.1f", c.swr)
		out = append(out, how{matched, Version(), swrByte(c.swr), "MATCHED", swr, swr, "MATCHED", c.color})
	}
	return append(out, how{failed, Version(), swrByte(3.6), "TUNER", "NO MATCH", "NO MATCH", "best SWR 3.6", InAmber},
		how{failed, Version(), 44, "TUNER", "NO MATCH", "NO MATCH", "best SWR >4", InAmber},
		how{failed, Version(), 0, "TUNER", "NO POWER", "NO POWER", "", InAmber},
		how{matched, old, swrByte(1.7), "MATCHED", "OK", "MATCHED", "", InGreen},
		how{failed, old, 0, "TUNER", "NO MATCH", "NO MATCH", "", InAmber})
}

func (h how) String() string { return fmt.Sprintf("%x %s %s %d", h.version, h.title, h.text, h.swr) }

func TestTheUsualScreenSaysHowItWent(t *testing.T) {
	t.Parallel()
	for _, c := range results() {
		check.Each(t, c, func(t *testing.T) {
			d, shown := NewSaved(t), [][2]string{}
			d.PutHalf(MainNumber, c.version)
			d.On(d.Address("brief_popup")&^1, func() { shown = append(shown, [2]string{d.Text(d.Reg(emu.R0)), d.Text(d.Reg(emu.R1))}) })
			d.PutByte(FromMain+2, c.swr)
			pressTune(d, from{0, matched}, from{80, tuning}, from{900, c.state})
			check.Equal(t, shown, [][2]string{{c.title, c.text}})
			check.Equal(t, []int{d.Byte(0x200071C6), d.Word(0x200071BC)}, []int{1, 5000}, "how long it is shown")
			before := d.Look()
			d.Passes(3)
			d.Spectrum(Flat(3))
			for y := 22; y < 50; y++ { // still there after the screen has been painted
				check.Equal(t, d.LCD[y][107:159], before[y][107:159], "row %d", y)
			}
		})
	}
}

// The main unit has not begun: then its last result is from another time.
func TestWhatWasBeforeIsNotToldAgain(t *testing.T) {
	t.Parallel()
	for _, state := range []int{failed, matched, idle} {
		check.Each(t, state, func(t *testing.T) {
			d := NewSaved(t)
			for _, name := range []string{"brief_popup", "tuner_card"} {
				d.On(d.Address(name)&^1, func() { t.Errorf("%s is called", name) })
			}
			pressTune(d, from{0, state})
		})
	}
}

// While it tunes and for 2.5 s after that.
func TestTheCardInCWFocus(t *testing.T) {
	t.Parallel()
	for _, c := range results() {
		check.Each(t, c, func(t *testing.T) {
			f, waits := NewFocus(t, FocusView{}), 0
			f.Version = c.version
			f.PutHalf(MainNumber, c.version)
			card := func(want Card) {
				t.Helper()
				now, there := f.Card()
				check.That(t, there, "there is no card")
				check.Equal(t, now, want)
			}
			f.OnDelay = func(int) {
				if waits++; waits == 5 {
					card(Card{Title: "ANTENNA TUNER", Value: "TUNING", Color: InAmber})
				}
				state := c.state
				if waits < 9 && f.Word(Flags)&FlagTuning != 0 {
					state = tuning
				}
				f.Put(stateAt, f.Word(stateAt)&^3|state)
				f.PutByte(frameIsHere, 1)
				f.PutByte(FromMain+2, c.swr)
				check.That(t, waits < 1000, "it does not end")
			}
			f.PutByte(powerIsUp, 4)
			f.Call(tuneKey, 0)
			f.Frame()
			check.That(t, waits >= 5, "it has waited %d times", waits)
			want := Card{Title: "ANTENNA TUNER", Value: c.value, Below: c.below, Color: c.color}
			card(want)
			f.Rest(2200)
			f.Frame()
			card(want)
			f.Whole()
			f.Rest(300)
			f.Frame()
			_, there := f.Card()
			check.That(t, !there, "the card is still there")
			f.Whole()
		})
	}
}
