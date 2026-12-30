package screen

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Dim After: the light goes down when nothing is touched, and is back before the radio has seen the key.

const (
	dimAfter    = Newer + 1
	hands       = 0x20008950 // when something was last touched, and how far down the light is
	pwmPeriod   = 0x4000082C
	pwmWidth    = 0x40000840
	brightness  = 0x2000800C
	setLight    = 0x08013130
	lockKey     = 0x0800A94C // it steps through the brightness
	lightTimer  = 0x08009034
	countsDown  = 0x08009038
	popupMs     = 0x200071BC
	lowestWidth = 999 * 10 / 125 // stock's own 10 %
)

type touch struct{ at, value int }

var touches = map[string]touch{"a button": {emu.Keys, 0x84}, "the microphone": {emu.Keys, 0x400}, "volume": {int(emu.Volume), 1},
	"filter": {int(emu.Filter), -1}, "dial": {int(emu.Dial), 1}, "transmitting": {FromMain + 8, 1 << 30}}

// lamp is the timer interrupt from where the light is looked after until its next call, every half ms.
type lamp struct {
	*emu.Head
	now, full int
}

func newLamp(t testing.TB, choice, bright, start int) *lamp {
	t.Helper()
	l := &lamp{Head: emu.NewHead(t, emu.HeadPatches()...)}
	l.PutByte(dimAfter, choice)
	l.PutHalf(pwmPeriod, 999)
	l.Put(hands, 0, 0)
	l.Put(brightness, bright)
	l.Call(setLight, bright)
	l.Put(FromMain+8, 0)
	l.at(start)
	l.Put(hands, start)
	l.full = l.width()
	return l
}

func (l *lamp) width() int { return l.Half(pwmWidth) }

func (l *lamp) at(ticks int) { l.now = ticks; l.Put(HalfMs, ticks) }

func (l *lamp) look(ticks int) int {
	l.T.Helper()
	l.SetReg(emu.SP, l.Stack)
	l.RunCode(lightTimer, countsDown)
	l.at(l.now + ticks)
	return l.width()
}

// until looks every step ticks until so much time has gone by.
func (l *lamp) until(seconds float64, step int) int {
	l.T.Helper()
	for left := int(math.Round(2000 * seconds)); left > 0; left -= step {
		l.look(min(step, left))
	}
	return l.look(0)
}

// wait looks every half a second.
func (l *lamp) wait(seconds float64) int { l.T.Helper(); return l.until(seconds, 1000) }

// goesDownAfter15 s, from now on.
func (l *lamp) goesDownAfter15() {
	l.T.Helper()
	check.Equal(l.T, l.wait(14.9), l.full, "too early")
	check.That(l.T, l.wait(2) < l.full, "it stays")
}

func (l *lamp) does(what string) { l.Put(touches[what].at, touches[what].value) }

func TestTheLightGoesDownAfterTheTime(t *testing.T) {
	t.Parallel()
	for choice, seconds := range map[int]float64{0: 0, 1: 15, 2: 30, 3: 60, 4: 120, 5: 300, 6: 600, 7: 0, 255: 0} {
		check.Each(t, choice, func(t *testing.T) {
			l := newLamp(t, choice, 80, 0)
			check.Equal(t, l.full, 999*80/125)
			if seconds == 0 {
				check.Equal(t, l.until(1300, 20000), l.full)
				return
			}
			check.Equal(t, l.wait(seconds), l.full)
			half := float64(l.until(0.5, 100)) / float64(l.full)
			check.That(t, half > 0.5 && half < 0.6, "after half a second it is at %g", half)
			check.Equal(t, l.until(0.5, 100), lowestWidth)
			check.Equal(t, l.until(2000, 100000), lowestWidth)
		})
	}
}

func TestItGoesDownSmoothly(t *testing.T) {
	t.Parallel()
	l := newLamp(t, 1, 100, 0)
	l.wait(15)
	last := l.look(1)
	for range 2099 {
		now := l.look(1)
		check.Between(t, last-now, 0, 1)
		last = now
	}
	check.Equal(t, last, lowestWidth)
}

func TestADarkScreenDoesNotGetBrighter(t *testing.T) {
	t.Parallel()
	for _, bright := range []int{10, 11, 50, 100} {
		l := newLamp(t, 1, bright, 0)
		check.Equal(t, l.full, 999*bright/125)
		widths := []int{l.width()}
		for range 5 { // LOCK's steps go below 10 % if the brightest one is dark
			l.Call(lockKey)
			before := l.width()
			widths = append(widths, before)
			l.does("a button")
			l.look(1)
			l.Put(emu.Keys, 0)
			check.Equal(t, l.wait(20), min(before, lowestWidth))
			l.does("a button")
			check.Equal(t, l.look(1), before)
		}
		check.That(t, slices.Min(widths) < lowestWidth || bright == 100, "%d has no darker step", bright)
	}
}

func TestAnyTouchBringsItBackAtOnce(t *testing.T) {
	t.Parallel()
	for what, touch := range touches {
		for _, seconds := range []float64{15.4, 40} {
			check.Each(t, fmt.Sprint(what, seconds), func(t *testing.T) {
				l := newLamp(t, 1, 80, 0)
				check.That(t, l.wait(seconds) < l.full, "it is not dark")
				before := l.Word(touch.at)
				l.does(what)
				check.Equal(t, l.look(1), l.full)
				l.Put(touch.at, before) // let go, or the main loop has counted the click
				l.look(1)
				l.goesDownAfter15()
			})
		}
	}
}

func TestItStaysWhileAKeyIsHeld(t *testing.T) {
	t.Parallel()
	for _, what := range []string{"a button", "transmitting"} {
		l := newLamp(t, 1, 80, 0)
		l.does(what)
		check.Equal(t, l.until(100, 5000), l.full)
		l.Put(touches[what].at, 0)
		l.goesDownAfter15()
	}
}

func TestAClickThatNobodyHasCountedIsOneTouch(t *testing.T) {
	// Some pages do not look at all of the knobs.
	t.Parallel()
	l := newLamp(t, 1, 80, 0)
	l.does("volume")
	l.look(1)
	l.goesDownAfter15()
}

func TestTheClockGoesRound(t *testing.T) {
	// After 25 days. One moment late or early does not matter, but the light must not stay down or up.
	t.Parallel()
	l := newLamp(t, 1, 80, -20000)
	l.goesDownAfter15()
	l.does("dial")
	check.Equal(t, l.look(1), l.full)
}

func TestTheLockKeyFindsTheStepThatWasThere(t *testing.T) {
	t.Parallel()
	steps := func(wait float64) (out []int) {
		l := newLamp(t, 1, 80, 0)
		for range 6 {
			l.wait(wait)
			l.Put(emu.Keys, KeyFunc)
			l.look(1)
			l.Call(lockKey)
			out = append(out, l.look(1))
			l.Put(emu.Keys, 0)
			l.look(1)
		}
		return out
	}
	fast, different := steps(0), map[int]bool{}
	check.Equal(t, steps(20), fast)
	for _, width := range fast {
		different[width] = true
	}
	check.Equal(t, len(different), 5)
}

func TestTheFirstTouchDoesWhatItAlwaysDoes(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.PutByte(hands, 0, 0, 0, 0, 0, 0, 0, 1) // the light is down
	d.Press(0x84)
	check.Equal(t, d.Word(PopupOf), 1) // the window of POW is open
	check.That(t, d.Word(popupMs) > 1000, "and closes too soon")
}

func TestStocksOwnTimesStillCountDown(t *testing.T) {
	t.Parallel()
	l := newLamp(t, 0, 80, 0)
	l.Put(popupMs, 100)
	for left := 99; left > 96; left-- {
		l.look(1)
		check.Equal(t, l.Word(popupMs), left)
	}
}

func TestDimAfterIsChosenInTheMenu(t *testing.T) {
	t.Parallel()
	check.Equal(t, Values(t, NewSaved(t).In("Dim After", Times(7, ByKnob(1))...)), []string{"Off", "15 s", "30 s", "1 min", "2 min", "5 min", "10 min", "Off"})
}
