package stuck

import (
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// The time limit, in the main unit's own main loop.

func whistles(b *Booth) { b.Speak(Whistle(500, 0.3, 40*Rate)) }

func onAirFor(b *Booth) int { return b.Word(guardAt) }

// already says how long it has been on the air.
func already(b *Booth, seconds float64) { b.Put(guardAt, int(seconds*second)) }

func sends(b *Booth, state int, transmits bool) {
	b.T.Helper()
	check.Equal(b.T, []any{alarm(b.Machine), b.Transmitting()}, []any{state, transmits})
}

func begins(b *Booth) { b.T.Helper(); check.Between(b.T, onAirFor(b), 1, 399, "of its ms on the air") }

func talking(t *testing.T, what string) *Booth {
	t.Helper()
	b := NewBooth(t, RadioView{})
	b.Config.SetWord(AtExtra, limits(10, 1))
	if what == "vox" {
		b.WithVOX(5)
		whistles(b)
	} else {
		b.Switch(what, true)
	}
	b.Passes(30)
	check.That(t, b.Transmitting(), "it does not transmit")
	check.Between(t, onAirFor(b), 21, 399, "of its ms on the air")
	return b
}

func TestTheTransmitterGoesOffWhenTheTimeIsUp(t *testing.T) {
	for _, what := range []string{"key", "socket", "vox"} {
		check.Each(t, what, func(t *testing.T) {
			b := talking(t, what)
			already(b, 49.5)
			b.Passes(20)
			check.Equal(t, alarm(b.Machine), fine)
			b.Passes(60)
			sends(b, soon, true)
			already(b, 59.5)
			b.Passes(20)
			sends(b, soon, true)
			b.Passes(60)
			sends(b, isUp, false)
			b.Passes(100)
			sends(b, isUp, false)
			check.Equal(t, b.Asks()&0x6E, 0)
			if what == "vox" {
				b.Speak(nil)
				b.Passes(100)
				whistles(b)
			} else {
				b.Switch(what, false)
				b.Passes(5)
				sends(b, fine, false)
				b.Switch(what, true)
			}
			b.Passes(30)
			sends(b, fine, true)
			begins(b)
		})
	}
}

// The count alone, because the longest is half an hour.
func TestEveryLimitToTheMs(t *testing.T) {
	for _, limit := range minutes {
		check.Each(t, limit, func(t *testing.T) {
			k := NewKeyer(t, AtPaddle(25))
			k.Put(KeyWord, limits(10, limit))
			k.Call("allowed", 0)
			k.Tick()
			check.Equal(t, k.Call("allowed", 0x02), 0x02)
			k.PutByte(Sending, 1)
			ends := 40 * 60 * second
			want, after := map[int]int{fine: 1, soon: second, isUp: 11 * second}, 0x10
			if limit > 0 {
				ends = limit * 60 * second
			} else {
				want, after = map[int]int{fine: 1}, 0x7E
			}
			k.Put(guardAt, ends-11*second)
			first := map[int]int{}
			for ms := 1; ms < 12*second; ms++ {
				k.Call("stuck_contacts", 0, 3)
				if _, seen := first[alarm(k.Machine)]; !seen {
					first[alarm(k.Machine)] = ms
				}
			}
			check.Equal(t, first, want)
			check.Equal(t, k.Call("allowed", 0x7E), after)
		})
	}
}

func TestAMinuteTakesAMinute(t *testing.T) {
	t.Parallel()
	k := unit(t, 10, 1, AtPaddle(25))
	k.Call("allowed", 0x02)
	k.PutByte(Sending, 1)
	for range 60*second - 1 {
		k.Call("stuck_contacts", 0, 3)
	}
	alarmIs(k, soon)
	k.Call("stuck_contacts", 0, 3)
	alarmIs(k, isUp)
}

func TestEveryOverStartsFromZero(t *testing.T) {
	t.Parallel()
	b := talking(t, "key")
	already(b, 55)
	b.Switch("key", false)
	b.Passes(10)
	check.That(t, !b.Transmitting() && onAirFor(b) == 0, "it counts %d", onAirFor(b))
	b.Switch("key", true)
	b.Passes(30)
	check.That(t, b.Transmitting(), "it does not transmit")
	begins(b)
}

func TestOnlyTimeOnTheAirCounts(t *testing.T) {
	t.Parallel()
	b := talking(t, "key")
	b.Switch("band", true)
	b.Passes(20)
	check.That(t, !b.Transmitting() && onAirFor(b) == 0, "it counts %d", onAirFor(b))
	b.Switch("band", false)
	b.Passes(30)
	check.That(t, b.Transmitting(), "it does not transmit")
	begins(b)
}

// A long over with a slow QSK keeps the transmitter on between the words, and no contact is closed for long.
func TestCWDoesNotCount(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{Mode: CW, Freq: 14_025_000})
	b.Config.SetWord(AtExtra, limits(10, 1))
	b.Config[AtQSK] = 10
	for range 12 {
		b.Dits(1, 10, 10)
		check.Equal(t, onAirFor(b), 0)
	}
	check.That(t, b.Transmitting(), "it does not stay on")
}

// After CW stock does not look at the socket for nine passes of its main loop.
func TestCWInBetweenDoesNotFreeTheSocket(t *testing.T) {
	t.Parallel()
	b := talking(t, "socket")
	already(b, 60)
	b.Passes(20)
	sends(b, isUp, false)
	b.Switch("mode", true)
	b.Passes(20)
	var on []bool
	for n := range 150 {
		b.Switch("left", n < 10)
		b.Passes(1)
		check.Equal(t, alarm(b.Machine), isUp)
		on = append(on, b.Transmitting())
	}
	check.That(t, slices.Contains(on[:20], true) && !slices.Contains(on[100:], true) && b.Asks()&4 == 0, "it is on the air: %v", on)
}

func TestAVoiceMessageIsNotCut(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Config.SetWord(AtExtra, limits(10, 1))
	b.Passes(5)
	b.Ask(SendIt, 0, 0)
	b.Passes(20)
	check.That(t, b.Transmitting(), "it does not send")
	begins(b)
	b.IsDone()
	b.Passes(20)
	check.Equal(t, []int{onAirFor(b), alarm(b.Machine)}, []int{0, fine})
}
