// Package side tests a key in the jack on the side of the head: both units with stock's own code for the link, byte by byte, each with its own clock.
package side

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

const (
	both      = Tip | Ring
	frame     = 0x60 // bytes of a frame, and of a message about the jack
	message   = 8
	lostSoFar = 0x2000D750
)

func straight(phase float64) PairView { return PairView{Side: SideStraight, Phase: phase} }

func atBack(kind, wpm int) KeyerView { v := AtPaddle(wpm); v.Kind = kind; return v }

func paddles(back int) PairView {
	return PairView{Side: SidePaddle, Back: atBack(back, 25), Phase: 0.3}
}

// dits are so many, from this ms on.
func dits(count int, down, up, first float64) (marks []Closes) {
	for n := range count {
		from := first + float64(n)*(down+up)
		marks = append(marks, Closes{From: from, To: from + down, Contacts: Tip})
	}
	return marks
}

func closes(from, to float64, contacts int) []Closes {
	return []Closes{{From: from, To: to, Contacts: contacts}}
}

func later(marks []Closes, ms float64) []Closes {
	return Map(marks, func(c Closes) Closes { return Closes{From: c.From + ms, To: c.To + ms, Contacts: c.Contacts} })
}

func times(all []Edge) []float64 { return Map(all, func(e Edge) float64 { return e.Ms }) }

// evens and odds are the 1st, 3rd, ... and the 2nd, 4th, ... of them.
func evens(x []float64) (out []float64) {
	for n := 0; n < len(x); n += 2 {
		out = append(out, x[n])
	}
	return out
}

func odds(x []float64) []float64 { return evens(x[min(1, len(x)):]) }

func areNear(t *testing.T, got []float64, want, within float64) {
	t.Helper()
	for _, v := range got {
		check.Near(t, v, want, within, "of %.1f", got)
	}
}

func has(t *testing.T, key []Edge, count int) {
	t.Helper()
	check.Equal(t, len(key), count, "edges in %v", key)
}

func sizes(all []Began) map[int]int {
	out := map[int]int{}
	for _, b := range all {
		out[b.Size]++
	}
	return out
}

func spread(x []float64) float64 { return slices.Max(x) - slices.Min(x) }

// ---- one key ----

// Whatever the frames do meanwhile.
func TestAStraightKeyKeepsItsLengths(t *testing.T) {
	for _, phase := range []float64{0, 0.25, 0.5, 0.75} {
		for _, c := range [][2]float64{{60, 60}, {34, 41}, {30, 23}, {180, 60}} {
			check.Each(t, []any{phase, c}, func(t *testing.T) {
				p := NewPair(t, straight(phase))
				marks := dits(8, c[0], c[1], 20+7*phase)
				key, air := p.Run(marks[7].To+60, marks, nil)
				has(t, key, 16)
				areNear(t, evens(Lengths(key)), c[0], 1.5)
				areNear(t, odds(Lengths(key)), c[1], 1.5)
				for n, e := range key {
					at := marks[n/2].From
					if n%2 == 1 {
						at = marks[n/2].To
					}
					late := e.Ms - at // 5 of it are Key Debounce, 11 may be a frame at the first one
					check.That(t, late > 4 && late < 20, "it is %g ms late", late)
				}
				check.Equal(t, air[0].Ms, key[0].Ms)
			})
		}
	}
}

// If no frame has been in the way. It is a little more than what the way takes, so that the two clocks do not matter.
func TestTheDelayDoesNotGrowWithinAWord(t *testing.T) {
	for _, phase := range []float64{0, 0.3, 0.6, 0.9} {
		check.Each(t, phase, func(t *testing.T) {
			p := NewPair(t, straight(phase))
			p.Run(410, nil, nil)
			marks := dits(6, 34, 41, 20+7*phase)
			for n := range 24 {
				p.Run(20, later(marks, -20*float64(n)), nil)
				check.Equal(t, p.Main.Byte(SideLate), 2)
			}
		})
	}
}

// Mostly. Now and then a frame is in the way of the first element after a pause.
func TestItIsHardlyLaterThanOnTheBack(t *testing.T) {
	t.Parallel()
	var late []float64
	for n := range 12 {
		p := NewPair(t, straight(float64(n)/12))
		marks := dits(3, 60, 60, 20+2.6*float64(n))
		side, _ := p.Run(500, marks, nil)
		p.Run(400+3.7*float64(n), nil, nil)
		back, _ := p.Run(500, nil, marks)
		check.That(t, len(side) == 6 && len(back) == 6, "%v and %v", side, back)
		var each []float64
		for i, ms := range evens(times(side)) {
			each = append(each, ms-back[2*i].Ms)
		}
		check.That(t, spread(each) < 2.1, "from %.1f", each)
		late = append(late, each...)
	}
	check.Between(t, Percentile(late, 50), 2, 3.5)
	check.That(t, slices.Max(late) < 14, "it is %g ms late", slices.Max(late))
}

// The same paddle closes contact 2 here and PD9 there (radio), and Key Type counts for both.
func TestAPaddleDoesTheSameAsOnTheBack(t *testing.T) {
	for _, back := range []int{Paddle, PaddleTurned} {
		for _, contact := range []int{Tip, Ring, both} {
			check.Each(t, []int{back, contact}, func(t *testing.T) {
				p := NewPair(t, paddles(back))
				side, _ := p.Run(700, closes(20, 420, contact), nil)
				p.Run(300, nil, nil)
				there, _ := p.Run(700, nil, closes(20, 420, contact))
				check.That(t, len(side) == len(there) && len(side) >= 4, "%v and %v", side, there)
				want := Lengths(there)
				for n, ms := range Lengths(side) {
					check.Near(t, ms, want[n], 1.1)
				}
				if contact != both {
					check.Equal(t, want[0] > 100, (back == Paddle) == (contact == Tip), "a dah")
				}
			})
		}
	}
}

// 15 ms each, before the element that is being sent is over.
func TestQuickPressesOfAPaddleAllCount(t *testing.T) {
	for _, phase := range []float64{0.1, 0.6} {
		check.Each(t, phase, func(t *testing.T) {
			v := PairView{Side: SidePaddle, Back: atBack(Paddle, 20), Phase: phase}
			var marks []Closes
			for n := range 8 {
				from := 95 + 120*float64(n)
				marks = append(marks, closes(from, from+15, Ring)...)
			}
			key, _ := NewPair(t, v).Run(1500, marks, nil)
			has(t, key, 16)
			areNear(t, evens(Lengths(key)), 56, 0.1)
		})
	}
}

// For 4 ms when it closes and when it opens. Key Debounce is 5 ms.
func TestAContactThatBounces(t *testing.T) {
	t.Parallel()
	var marks []Closes
	for _, c := range dits(5, 60, 60, 20) {
		marks = append(marks, closes(c.From+4, c.To, Tip)...)
		for _, ms := range []float64{0, 1, 2, 3, 60, 61.5, 63} {
			marks = append(marks, closes(c.From+ms, c.From+ms+0.5, Tip)...)
		}
	}
	key, _ := NewPair(t, straight(0.3)).Run(800, marks, nil)
	has(t, key, 10)
	for _, ms := range evens(Lengths(key)) {
		check.That(t, ms > 57 && ms < 67, "a dit has %g ms", ms)
	}
}

// All of them are good, and volume and dial are never more than 0.25 s late.
func TestTheFramesGoOnWhileSomebodyKeys(t *testing.T) {
	t.Parallel()
	p := NewPair(t, paddles(Paddle))
	p.Run(60-math.Mod(p.Now(), 1), nil, nil)
	p.Frames, p.Started = nil, nil
	lost := p.Main.Byte(lostSoFar)
	marks := slices.Concat(closes(20, 1200, Ring), dits(20, 30, 45, 1300), closes(2850, 2990, Tip))
	p.Run(3000, marks, nil)
	var whole []float64
	for _, b := range p.Started {
		if b.Size == frame {
			whole = append(whole, b.Ms)
		}
	}
	check.Between(t, len(whole)-len(p.Frames), 0, 1)
	check.Equal(t, p.Main.Byte(lostSoFar), lost)
	for n := 1; n < len(p.Frames); n++ {
		check.That(t, p.Frames[n]-p.Frames[n-1] < 250, "there is nothing for %g ms", p.Frames[n]-p.Frames[n-1])
	}
	for n := 1; n < len(whole); n++ {
		check.That(t, whole[n]-whole[n-1] > 28, "two within %g ms", whole[n]-whole[n-1])
	}
	check.Equal(t, p.Main.Read(Frame, 0x48), p.Head.Read(0x20007604, 0x48))
}

func TestWhenNobodyKeysThereAreAsManyFramesAsEver(t *testing.T) {
	t.Parallel()
	var seen [2]map[int]int
	for n, v := range []PairView{straight(0.3), {Phase: 0.3}} {
		p := NewPair(t, v)
		p.Run(1200-p.Now(), nil, nil) // a key has been on for longer
		p.Started = nil
		p.Run(2000, nil, nil)
		seen[n] = sizes(p.Started)
	}
	key, port := seen[0], seen[1]
	check.That(t, key[frame] == port[frame] && len(port) == 1 && port[frame] >= 67, "%v and %v", key, port)
	check.Between(t, key[message], 14, 16)
}

// ---- what can go wrong ----

// The message about a change, or the one after it: it says it again after 20 ms.
func TestAMessageGetsLost(t *testing.T) {
	for which := 1; which <= 4; which++ {
		check.Each(t, which, func(t *testing.T) {
			p := NewPair(t, straight(0.3))
			seen, start := map[int]bool{}, p.Now()
			p.Started = nil
			p.Loses = func(n int, _ []byte) bool {
				if n < 0 || p.Started[n].Size != message || p.Started[n].Ms <= start+20 {
					return false
				}
				seen[n] = true
				return len(seen) == which
			}
			key, _ := p.Run(500, closes(20, 220, Tip), nil)
			has(t, key, 2)
			check.Near(t, Lengths(key)[0], 200, 30)
		})
	}
}

func TestAFrameGetsLost(t *testing.T) {
	t.Parallel()
	p := NewPair(t, straight(0.3))
	lost, start := 0, p.Now()
	p.Loses = func(n int, sent []byte) bool {
		b := p.Started[n]
		is := b.Size == frame && b.Ms > start+50 && b.Ms < start+110 && len(sent) == 40
		if is {
			lost++
		}
		return is
	}
	key, _ := p.Run(900, dits(6, 60, 60, 20), nil)
	has(t, key, 12)
	areNear(t, Lengths(key), 60, 2.1)
	check.That(t, lost > 0, "nothing got lost")
}

// The cable is pulled, or the head starts anew, with the key down.
func TestTheKeyGoesUpIfTheHeadStops(t *testing.T) {
	t.Parallel()
	p := NewPair(t, straight(0.3))
	p.Run(100, closes(20, 100, Tip), nil)
	p.Pull()
	key, _ := p.Run(400, nil, nil)
	check.That(t, len(key) == 2 && key[0].On && key[1].Ms < 150, "it goes on: %v", key)
}

func TestAnOlderMainUnitGetsNoMessages(t *testing.T) {
	for version, sends := range map[int]bool{0x181: false, 0x1120: false, 0x199: false, 0x1121: true, 0x1200: true, 0x200: true, 0x210: true} {
		check.Each(t, fmt.Sprintf("%x", version), func(t *testing.T) {
			v := straight(0.3)
			v.Version = version
			p := NewPair(t, v)
			p.Run(200, closes(20, 200, Tip), nil)
			check.Equal(t, sizes(p.Started)[message] > 0, sends)
		})
	}
}

func TestAnOlderHeadSendsNone(t *testing.T) {
	t.Parallel()
	p := NewPair(t, paddles(Paddle))
	p.Head.PutByte(SideIs, SidePort)
	p.Run(200, nil, nil)
	p.Started = nil
	key, _ := p.Run(300, closes(20, 200, Tip), nil)
	has(t, key, 0)
	check.That(t, len(p.Started) > 5 && sizes(p.Started)[frame] == len(p.Started), "it sends %v", sizes(p.Started))
}

func TestOutsideTheBandsItIsDeadAsTheOtherOne(t *testing.T) {
	for _, c := range [][2]int{{SideStraight, HandKey}, {SidePaddle, Paddle}, {SidePaddle, HandKey}, {SideStraight, Paddle}} {
		check.Each(t, c, func(t *testing.T) {
			p := NewPair(t, PairView{Side: c[0], Back: atBack(c[1], 25), Phase: 0.3})
			for _, flags := range []int{FlagBreakIn, 0} {
				p.Head.Put(Flags, flags)
				p.Run(100, nil, nil)
				key, air := p.Run(400, slices.Concat(closes(20, 100, Tip), closes(150, 250, Ring)), nil)
				check.That(t, len(key) == 0 && len(air) == 0, "it sends")
			}
			p.Head.Put(Flags, FlagBreakIn|FlagAllowed)
			p.Run(100, nil, nil)
			key, air := p.Run(400, closes(20, 100, Tip), nil)
			check.That(t, len(key) >= 2 && len(air) > 0, "it is dead")
		})
	}
}

// The messages may still come, but no frame.
func TestWithoutTheLinkItIsDead(t *testing.T) {
	t.Parallel()
	p := NewPair(t, paddles(Paddle))
	p.Loses = func(n int, _ []byte) bool { return n >= 0 && p.Started[n].Size == frame }
	p.Run(900, nil, nil)
	check.Equal(t, p.Main.Byte(LinkIsLost), 1)
	key, air := p.Run(300, closes(20, 100, Tip), nil)
	check.That(t, len(key) == 0 && len(air) == 0, "it sends")
}

// ---- the pins ----

// Not the pins, not the port, and the frames go out as with stock's own function.
func TestAsAPortNothingChanges(t *testing.T) {
	for _, saved := range []bool{true, false} {
		check.Each(t, saved, func(t *testing.T) {
			p := NewPair(t, PairView{NotSaved: !saved, Phase: 0.3})
			check.That(t, p.IsPort(), "it is no port")
			p.Run(200, closes(20, 100, both), nil) // a computer that sends
			check.That(t, p.IsPort() && sizes(p.Started)[message] == 0, "it is no port")
			stock := NewPair(t, PairView{StockHead: true, Phase: 0.3})
			stock.Run(200, nil, nil)
			check.Equal(t, p.Started, stock.Started)
		})
	}
}

// Each time the port is opened, a character that has come in is dropped. So that may only happen once, or a computer could not send any.
func TestAPortIsLeftAloneOnceItIsOne(t *testing.T) {
	t.Parallel()
	const byStock = 0x2088 // its receiver is off
	p := NewPair(t, PairView{Side: SideStraight, Phase: 0.3})
	p.Run(100, nil, nil)
	check.That(t, p.IsKey(), "it is no key")
	p.Head.PutByte(SideIs, SidePort)
	p.Run(100, nil, nil)
	check.That(t, p.IsPort(), "it is no port")
	p.Head.Put(SideSerial, byStock)
	p.Run(20, nil, nil)
	check.Equal(t, p.Head.Word(SideSerial), byStock)
}

func TestItBecomesAKeyAndAPortAgain(t *testing.T) {
	for _, contact := range []int{Tip, Ring} {
		check.Each(t, contact, func(t *testing.T) {
			p := NewPair(t, PairView{Phase: 0.3})
			is := func(key bool) {
				t.Helper()
				check.Equal(t, []bool{p.IsKey(), p.IsPort()}, []bool{key, !key})
			}
			p.Head.PutByte(SideIs, SideStraight)
			p.Run(2, nil, nil)
			is(true)
			p.Head.Put(SideModes, p.Head.Word(SideModes)&^0xFF00|0x8B00) // the main loop was setting another pin when that happened
			p.Run(2, nil, nil)
			is(true)
			p.Run(100, nil, nil)
			p.Contacts(contact) // a plug with two contacts
			p.Run(20, nil, nil)
			p.Head.PutByte(SideIs, SidePort)
			p.Run(300, nil, nil)
			is(true)
			p.Contacts(0)
			p.Run(40, nil, nil)
			is(true)
			p.Run(20, nil, nil)
			is(false)
		})
	}
}

func TestWhatIsClosedFromTheStartDoesNotCount(t *testing.T) {
	for _, closed := range []int{Tip, Ring, both} {
		for side, back := range map[int]int{SidePaddle: Paddle, SideStraight: HandKey} {
			check.Each(t, []int{side, closed}, func(t *testing.T) {
				p := NewPair(t, PairView{Side: side, Back: atBack(back, 25), Closed: closed, Phase: 0.3})
				key, air := p.Run(300, closes(0, 200, closed), nil)
				check.That(t, len(key) == 0 && len(air) == 0, "it sends")
				if closed&Tip != 0 { // it could be a cable, so that takes a second
					key, air = p.Run(890, closes(700, 800, Tip), nil)
					check.That(t, len(key) == 0 && len(air) == 0, "it sends after %v ms", 900)
					p.Run(1020, nil, nil)
				}
				key, _ = p.Run(300, closes(20, 80, Tip), nil)
				check.That(t, len(key) > 0, "it is dead")
			})
		}
	}
}

// The ring is always connected to ground then.
func TestAStraightKeyWithAMonoPlug(t *testing.T) {
	t.Parallel()
	v := straight(0.3)
	v.Closed = Ring
	key, _ := NewPair(t, v).Run(400, slices.Concat(closes(20, 80, both), closes(80, 140, Ring), closes(140, 200, both), closes(200, 400, Ring)), nil)
	has(t, key, 4)
	areNear(t, Lengths(key), 60, 2.1)
	// plugged in later
	key, _ = NewPair(t, straight(0.3)).Run(400, slices.Concat(closes(20, 80, Ring), closes(80, 140, both), closes(140, 400, Ring)), nil)
	has(t, key, 2)
	check.Between(t, key[0].Ms, 80, 100)
}

// ---- two keys ----

// A dah here and a dit there, squeezed: they alternate.
func TestTwoPaddlesAreLikeOne(t *testing.T) {
	t.Parallel()
	key, _ := NewPair(t, PairView{Side: SidePaddle, Back: atBack(Paddle, 20), Phase: 0.3}).Run(1000, closes(20, 700, Tip), closes(20, 700, Ring))
	dahs := Map(evens(Lengths(key)), func(ms float64) bool { return ms > 100 })
	check.That(t, len(dahs) >= 4 && len(slices.Compact(slices.Clone(dahs))) == len(dahs), "they do not alternate: %.0f", Lengths(key))
}

func TestTwoStraightKeysAreLikeOne(t *testing.T) {
	t.Parallel()
	key, _ := NewPair(t, straight(0.3)).Run(600, closes(30, 90, Tip), slices.Concat(closes(150, 210, 1), closes(270, 330, 2)))
	has(t, key, 6)
	areNear(t, Lengths(key), 60, 3)
}

// In turn, each as what it is.
func TestAPaddleAndAStraightKey(t *testing.T) {
	for _, c := range [][3]int{{SideStraight, Paddle, 0}, {SideStraight, PaddleTurned, 0}, {SidePaddle, HandKey, Paddle}, {SidePaddle, HandKey, 0}} {
		check.Each(t, c, func(t *testing.T) {
			side, back, hand := c[0], c[1], c[2]
			p := NewPair(t, PairView{Side: side, Back: atBack(back, 20), Hand: hand, Phase: 0.3})
			kind, element := or(back, or(hand, PaddleTurned)), 60.
			if kind == Paddle {
				element = 180
			}
			use := func(ms float64, atSide bool, marks []Closes) float64 {
				var key []Edge
				if atSide {
					key, _ = p.Run(ms, marks, nil)
				} else {
					key, _ = p.Run(ms, nil, marks)
				}
				has(t, key, 2)
				return Lengths(key)[0]
			}
			for range 2 {
				check.Near(t, use(400, side == SideStraight, closes(20, 110, Tip)), 90, 3)
				check.Near(t, use(700, side == SidePaddle, closes(20, 60, Tip)), element, 14, "one tap, a whole element")
			}
			check.Equal(t, p.Main.Word(KeyTypeAt), back)
		})
	}
}

func or(v, usual int) int {
	if v == 0 {
		return usual
	}
	return v
}

func TestTheOtherOneWaitsUntilTheFirstRests(t *testing.T) {
	t.Parallel()
	p := NewPair(t, PairView{Side: SideStraight, Back: atBack(Paddle, 20), Phase: 0.3})
	key, _ := p.Run(700, closes(60, 400, Tip), closes(20, 30, Tip))
	has(t, key, 4)
	check.Near(t, Lengths(key)[0], 180/1.071, 3)
}

// Key Type says which way round, and while it says straight key, what it was before.
func TestTheLastPaddleIsRememberedForTheSideJack(t *testing.T) {
	t.Parallel()
	p := NewPair(t, paddles(Paddle))
	for _, c := range [][2]int{{HandKey, Paddle}, {PaddleTurned, PaddleTurned}} {
		p.Head.PutByte(Settings+AtKeyType, c[0])
		p.Run(50, nil, nil)
		check.Equal(t, p.Head.Byte(HandIs), c[1])
	}
}
