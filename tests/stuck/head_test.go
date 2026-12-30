package stuck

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

// What the head shows and does about it, and then both units together.

const (
	newerAt    = 0x20008948 // settings: 4 is Stuck Key, 5 is TX Limit
	toldAt     = 0x20008854 // the memory of stuck-head
	catAt      = 0x200071C8 // CAT wants to transmit
	onAirAt    = 0x200071C7
	popupShown = 0x200071C6
	popupTime  = 0x200071BC
	dialDoes   = 0x200071B0
	popupAt    = 0x08009A54
	replyAt    = FromMain + 8
	powerKey   = 0x84
)

// watcher is somebody who notes every window of the head.
type watcher struct {
	*Desk
	told  []string
	now   int // half ms
	least int // of the time that a window had left
}

func watch(d *Desk) *watcher {
	w := &watcher{Desk: d, now: d.Word(HalfMs)}
	d.On(popupAt, func() {
		text := strings.ReplaceAll(d.Text(d.Reg(emu.R2)), "%d", fmt.Sprint(d.Reg(emu.R3)))
		w.told = append(w.told, d.Text(d.Reg(emu.R1))+": "+text)
	})
	return w
}

func newWatcher(t *testing.T) *watcher {
	t.Helper()
	w := watch(NewSaved(t))
	w.goesOn(0.5, fine)
	w.told = nil
	return w
}

// goesOn is so many seconds with this in the main unit's frames.
func (w *watcher) goesOn(seconds float64, state int) {
	w.T.Helper()
	w.Put(replyAt, w.Word(replyAt)&^(3<<28)|state<<28)
	w.least = math.MaxInt
	for range int(math.Round(seconds / 0.05)) {
		w.now += 100
		w.Put(HalfMs, w.now)
		w.Put(popupTime, max(w.Word(popupTime)-100, 0))
		w.Call(0x0800D2B8)
		w.least = min(w.least, w.Word(popupTime))
	}
}

func (w *watcher) ptt(down bool, seconds float64, state int) {
	w.T.Helper()
	w.Put(emu.Keys, map[bool]int{true: MicKey}[down])
	w.goesOn(seconds, state)
}

// sends: PTT in the word that goes to the main unit, which is what the head itself thinks, too.
func (w *watcher) sends(want bool) {
	w.T.Helper()
	on := w.Byte(Flags)&FlagPTT != 0
	check.Equal(w.T, []bool{on, w.Byte(onAirAt) == 1}, []bool{want, want})
}

func (w *watcher) window() bool {
	w.T.Helper()
	w.Call(0x0800D2B8)
	return w.Byte(popupShown) != 0 && w.Word(popupTime) != 0
}

func (w *watcher) saw(want ...string) {
	w.T.Helper()
	check.Equal(w.T, slices.Concat(w.told, nil), slices.Concat(want, nil))
}

const (
	stuckKey = "KEY: STUCK"
	stopped  = "TX LIMIT: STOPPED"
)

func TestTheWindowOfAStuckKey(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	before := w.Look()
	w.goesOn(1, keyIsStuck)
	w.saw(stuckKey)
	check.That(t, w.window() && w.Word(dialDoes) == 0, "there is no window")
	for y, row := range w.LCD {
		for x, color := range row {
			check.That(t, color == before[y][x] || x >= 106 && y >= 23 && y <= 50, "%d, %d is not where stock has all of its windows", x, y)
		}
	}
	w.goesOn(5, keyIsStuck)
	check.That(t, !w.window() && *w.LCD == *before, "it does not close")
	w.goesOn(23, keyIsStuck)
	w.saw(stuckKey)
	w.goesOn(3, keyIsStuck)
	w.saw(stuckKey, stuckKey) // again after half a minute
	w.goesOn(40, fine)
	w.saw(stuckKey, stuckKey)
	check.That(t, !w.window(), "it is open")
	w.goesOn(1, keyIsStuck)
	w.saw(stuckKey, stuckKey, stuckKey)
}

func TestItWaitsUntilOtherWindowsAreGone(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	w.Press(powerKey)
	w.goesOn(0.5, keyIsStuck)
	check.That(t, len(w.told) == 1 && strings.HasPrefix(w.told[0], "POWER: ") && w.Word(dialDoes) == 1, "it shows %q", w.told)
	w.Put(popupTime, 0)
	w.goesOn(0.5, keyIsStuck)
	check.Equal(t, w.told[len(w.told)-1], stuckKey)
}

func countdown(from, to int) (all []string) {
	for s := from; s >= to; s-- {
		all = append(all, fmt.Sprintf("TX LIMIT: %d s", s))
	}
	return all
}

func TestItCountsDownAndStops(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	w.ptt(true, 2, fine)
	w.sends(true)
	w.saw()
	w.PutByte(newerAt+5, 2) // 1 min
	w.goesOn(9.9, soon)
	w.saw(countdown(10, 1)...)
	w.sends(true)
	check.That(t, w.window(), "there is no window")
	w.goesOn(2, soon)
	w.saw(countdown(10, 1)...) // the two clocks do not agree
	w.told = nil
	w.goesOn(0.2, isUp)
	w.saw(stopped)
	w.sends(false)
	for _, state := range []int{isUp, fine} { // the main unit forgets it as soon as the head has let go
		w.goesOn(10, state)
		least := w.least
		check.That(t, w.window(), "there is no window")
		w.sends(false)
		check.Equal(t, slices.Compact(slices.Clone(w.told)), []string{stopped})
		check.That(t, least > 500, "opened again when only %d half ms are left: it flickers", least)
	}
	w.ptt(false, 0.2, fine)
	check.That(t, !w.window(), "it does not close")
	w.sends(false)
	w.told = nil
	w.ptt(true, 5, fine)
	w.sends(true)
	w.saw()
}

func TestTheCountdownDoesNotWaitForAnotherWindow(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	w.ptt(true, 1, fine)
	w.Press(powerKey | MicKey)
	w.PutByte(dialDoes, 1)
	w.PutByte(popupShown, 1)
	w.Put(popupTime, 8000)
	w.told = nil
	w.goesOn(0.2, soon)
	w.saw(countdown(10, 10)...)
	check.Equal(t, w.Word(dialDoes), 0)
}

// There is no countdown before it if the head has missed that. It stays until PTT is off, whatever closes it.
func TestStoppedDoesNotWaitForAnotherWindowEither(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	w.ptt(true, 1, fine)
	w.PutByte(popupShown, 1)
	w.Put(popupTime, 8000)
	w.told = nil
	w.goesOn(0.2, isUp)
	w.saw(stopped)
	w.PutByte(popupShown, 0)
	w.goesOn(0.2, isUp)
	w.saw(stopped, stopped)
	check.That(t, w.window(), "it does not open again")
}

func TestLettingGoInTimeClosesIt(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	w.ptt(true, 1, fine)
	w.goesOn(5, soon)
	w.saw(countdown(10, 6)...)
	w.ptt(false, 0.2, fine)
	w.saw(countdown(10, 6)...)
	check.That(t, !w.window(), "it does not close")
	w.sends(false)
}

func TestCATHasToAskAgain(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	asks := func() { w.PutByte(catAt, 1); w.goesOn(1, fine) }
	asks()
	w.sends(true)
	w.goesOn(0.2, isUp)
	w.sends(false)
	check.Equal(t, w.Byte(catAt), 0)
	w.goesOn(1, fine)
	w.sends(false)
	check.That(t, !w.window(), "the window is open")
	asks()
	w.sends(true)
}

// Then PTT does not help either, until all of them are off.
func TestTheSocketOrVOXWasIt(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	w.goesOn(5, isUp)
	w.ptt(true, 1, isUp)
	check.That(t, w.window(), "there is no window")
	w.sends(false)
	w.goesOn(1, fine)
	w.sends(false)
	w.ptt(false, 0.2, fine)
	w.ptt(true, 0.2, fine)
	w.sends(true)
}

func TestPTTDownAtPowerOn(t *testing.T) {
	for saved, sends := range map[int]bool{0: false, 255: false, 3: false, 1: true} {
		check.Each(t, saved, func(t *testing.T) {
			w := watch(NewSaved(t))
			w.Put(toldAt, 0)
			w.PutByte(newerAt+4, saved)
			w.ptt(true, 20, fine)
			w.sends(sends)
			if sends {
				w.saw()
			} else {
				w.saw("PTT: STUCK")
			}
			w.ptt(false, 0.2, fine)
			w.ptt(true, 0.2, fine)
			w.sends(true)
		})
	}
}

// Stock's head does the same with and without them, and its main unit never sets them.
func TestStockHasNoUseForTheTwoBits(t *testing.T) {
	for _, transmits := range []int{0, 1 << 30} {
		check.Each(t, transmits, func(t *testing.T) {
			var first []byte
			var picture *emu.Picture
			for bits := range 4 {
				d := NewDesk(t, "head")
				for _, key := range []int{0, 0x28, 0, MicKey, 0, powerKey, 0, KeyDial, 0} {
					d.Put(replyAt, transmits|bits<<28)
					d.Put(emu.Keys, key)
					d.Passes(12)
				}
				d.Put(replyAt, 0)
				if bits == 0 {
					first, picture = d.Read(0x20000000, 0xB000), d.Look()
					continue
				}
				check.That(t, slices.Equal(first, d.Read(0x20000000, 0xB000)) && *picture == *d.LCD, "with %d something is different", bits)
			}
		})
	}
	t.Run("main", func(t *testing.T) {
		t.Parallel()
		b := NewBooth(t, RadioView{Patches: Stock})
		for _, what := range []string{"key", "socket", "left", "band"} {
			for _, on := range []bool{true, false} {
				b.Switch(what, on)
				b.Passes(20)
				check.Equal(t, b.Word(KeyReply)&0x3FFFFFFF, 0, "%s", what)
			}
		}
	})
}

func TestOtherKeysGoOnWhilePTTIsIgnored(t *testing.T) {
	t.Parallel()
	w := newWatcher(t)
	w.ptt(true, 1, fine)
	w.goesOn(1, isUp)
	w.goesOn(5, fine)
	mode := w.Byte(Settings + AtMode)
	w.Put(emu.Keys, MicKey|0x28)
	w.Passes(3)
	w.Put(emu.Keys, MicKey)
	w.Passes(3)
	check.That(t, w.Byte(Settings+AtMode) != mode, "the mode is the same")
	w.sends(false)
}

// It has all windows as cards of its own.
func TestInCWFocus(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	w := watch(f.Desk)
	w.goesOn(0.5, fine)
	before := w.Look()
	w.goesOn(1, keyIsStuck)
	w.saw(stuckKey)
	check.That(t, *w.LCD != *before, "there is no card")
}

func TestWhatTheHeadSends(t *testing.T) {
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	for s, stuck := range seconds {
		for m, limit := range minutes {
			h.PutByte(newerAt+4, s+1, m+1)
			h.Put(HalfMs, 7*64)
			check.Equal(t, h.Call("quick_word"), limits(stuck, limit), "%d s and %d min", stuck, limit)
			h.Put(HalfMs, 0)
			check.Equal(t, h.Call("quick_word"), 0)
		}
	}
}

// ---- all of both units ----

func TestPTTFromTheMicrophoneToTheAntenna(t *testing.T) {
	t.Parallel()
	r := NewRadios(t, RadioView{})
	r.Ticks = true
	head, main := r.Head, r.Main
	ptt := func(down bool, ms int) { head.Put(emu.Keys, map[bool]int{true: MicKey}[down]); r.Run(ms) }
	head.PutByte(newerAt+5, 2)
	head.PutByte(Settings+AtPower, 20)
	r.Run(800)
	ptt(true, 500)
	check.That(t, main.Transmitting(), "it does not transmit")
	check.Between(t, onAirFor(main), 301, 599)
	already(main, 59)
	r.Run(300)
	sends(main, soon, true)
	r.Run(1000)
	sends(main, fine, false)
	check.Equal(t, head.Byte(Flags)&FlagPTT, 0)
	r.Run(1500) // the key is still down
	check.That(t, !main.Transmitting() && onAirFor(main) == 0, "it transmits again")
	ptt(false, 200)
	ptt(true, 300)
	check.That(t, main.Transmitting(), "it does not transmit")
	ptt(false, 200)
	check.That(t, !main.Transmitting(), "it goes on")
}

func TestTheSameInTheMiddleOfTakingOverFromAMessage(t *testing.T) {
	t.Parallel()
	r := NewRadios(t, RadioView{})
	r.Ticks = true
	head, main := r.Head, r.Main
	main.Keep(Short()[:33600], 1)
	head.PutByte(newerAt+5, 2)
	r.Run(800)
	r.Message(2)
	r.Run(300)
	check.That(t, main.Transmitting(), "it does not send")
	head.Put(emu.Keys, MicKey)
	r.Run(500)
	check.That(t, main.Transmitting() && main.Asks()&ByMessage != 0, "the message has not been in the way")
	already(main, 59.9)
	r.Run(1000)
	sends(main, fine, false)
	r.Run(1000)
	check.That(t, !main.Transmitting(), "it transmits again")
	head.Put(emu.Keys, 0)
	r.Run(200)
	r.PressFor(MicKey, 300)
	check.That(t, !main.Transmitting(), "it goes on")
}
