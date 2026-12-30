package cw

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The keyer of the main unit: straight keys and paddles, beside stock's.

func name(v ...any) string { return fmt.Sprint(v...) }

func pick[T any](r *rand.Rand, from ...T) T { return from[r.IntN(len(from))] }

// both has stock's keyer and ours, set the same.
type both struct{ stock, ours *Keyer }

func pair(t *testing.T, v KeyerView) both {
	t.Helper()
	stock := v
	stock.Patches = Stock
	b := both{NewKeyer(t, stock), NewKeyer(t, v)}
	b.ours.Switches = true
	return b
}

// hold does the same on both, and expects the same from them.
func (b both) hold(contacts, ms int) Tick {
	b.ours.T.Helper()
	b.stock.Close(contacts)
	b.ours.Close(contacts)
	var last Tick
	for range ms {
		last = b.stock.Tick()
		if ours := b.ours.Tick(); ours != last {
			b.ours.T.Fatalf("after %d ms: got %+v, stock has %+v", len(b.ours.Log), ours, last)
		}
	}
	return last
}

func (b both) sameState() {
	b.ours.T.Helper()
	check.Equal(b.ours.T, b.ours.Read(KeyerAt, 0x4C), b.stock.Read(KeyerAt, 0x4C))
}

func TestAStraightKeyIsExactlyStockWithoutDebounce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		hang int
		qsk  bool
	}{{500, true}, {0, true}, {0, false}} {
		v := AtKey(25)
		v.Hang, v.QSK, v.Debounce = c.hang, c.qsk, 0
		b, r := pair(t, v), emu.Rand(7)
		for range 100 {
			b.hold(pick(r, 0, 0, 1, 2, 3), pick(r, 1, 2, 5, 15, 40))
		}
		b.sameState()
	}
}

// steady is a contact without its breaks of up to ms, and as much later.
func steady(contact []int, ms int) []int {
	out, last := make([]int, len(contact)), -1
	for n, closed := range contact {
		if closed == 0 {
			continue
		}
		out[n] = 1
		if last >= 0 && n-last <= ms+1 {
			for at := last; at < n; at++ {
				out[at] = 1
			}
		}
		last = n
	}
	return append(make([]int, ms), out[:len(out)-ms]...)
}

func TestAStraightKeyIsStockWithASteadierContact(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		ms, hang int
		qsk      bool
	}{{1, 0, true}, {2, 500, true}, {5, 500, true}, {5, 0, false}, {10, 100, true}, {15, 0, true}} {
		check.Each(t, c, func(t *testing.T) {
			r, contact := emu.Rand(c.ms), []int{}
			for len(contact) < 6000 {
				if r.IntN(2) == 0 { // keying, or a contact that is about to give up
					contact = append(contact, slices.Repeat([]int{pick(r, 1, 2, 3)}, 1+r.IntN(59))...)
					contact = append(contact, make([]int, 1+r.IntN(59))...)
				} else {
					for range r.IntN(60) {
						contact = append(contact, b2i(r.Float64() < 0.3))
					}
				}
			}
			contact = append(contact, make([]int, 100)...)
			v := AtKey(25)
			v.Hang, v.QSK, v.Debounce = c.hang, c.qsk, c.ms
			b := pair(t, v)
			for n, wanted := range steady(contact, c.ms) {
				b.stock.Close(wanted)
				b.ours.Close(contact[n])
				check.Equal(t, b.ours.Tick(), b.stock.Tick(), "after %d ms", n)
			}
		})
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestDitsFromABugWithABadContact(t *testing.T) {
	t.Parallel()
	// 30 WPM. The contact chatters when it closes and when it opens, and breaks twice for up to 4 ms in between.
	r, contact := emu.Rand(3), make([]int, 50)
	for range 50 {
		dit := slices.Repeat([]int{1}, 40)
		for _, at := range []int{1, 3, 4, 35, 37, 38} {
			dit[at] = 0
		}
		for _, at := range []int{8 + r.IntN(7), 22 + r.IntN(8)} {
			for i := range 1 + r.IntN(4) {
				dit[at+i] = 0
			}
		}
		contact = append(append(contact, dit...), make([]int, 40)...)
	}
	comes := func(debounce int) []Run {
		v := AtKey(25)
		v.Debounce = debounce
		k := NewKeyer(t, v)
		for _, closed := range contact {
			k.Hold(closed, 1)
		}
		return Runs(k.Log)
	}
	check.That(t, len(comes(0)) > 400, "it does not chatter")
	want := slices.Repeat([]Run{{Down: true, Ms: 40}, {Down: false, Ms: 40}}, 50)
	check.Equal(t, comes(5), want[:99])
}

func isDown(log []Tick) bool { return slices.ContainsFunc(log, Tick.IsDown) }
func isTX(log []Tick) bool   { return slices.ContainsFunc(log, Tick.IsTX) }

// upThenDown says whether a log is so many ms of silence, and then the key.
func upThenDown(t *testing.T, log []Tick, up int) {
	t.Helper()
	for n, tick := range log {
		check.Equal(t, tick.Down, n >= up, "ms", n)
	}
}

func TestTheTextOfAMessageIsNotADebounceTime(t *testing.T) {
	t.Parallel()
	k := NewKeyer(t, AtKey(25)) // the head goes on sending it for a moment after the key has stopped the message
	k.Tick()
	k.Put(KeyWord, 1<<29|('J'-32)<<6)
	k.Hold(0, 200)
	k.Hold(1, 20)
	check.That(t, !isDown(k.Hold(0, 200)[100:]), "the message goes on")
	upThenDown(t, k.Hold(1, 20), 5)
}

func TestNothingOfAStraightKeyIsLeftForLater(t *testing.T) {
	t.Parallel()
	for _, lost := range []struct{ at, off, on int }{{LinkIsLost, 1, 0}, {Frame + 0x26, 0, 3}, {KeyTypeAt, 1, 0}} { // link, band, type of key
		v := AtKey(25)
		v.Debounce = 15
		k := NewKeyer(t, v)
		k.Hold(1, 30)
		k.Hold(0, 1)
		upThenDown(t, k.Log, 15)
		k.PutByte(lost.at, lost.off)
		k.Hold(0, 3)
		k.PutByte(lost.at, lost.on)
		check.That(t, !isDown(k.Hold(0, 100)), "the rest comes when %#x is right again", lost.at)
	}
}

func TestHeldAndSqueezedPaddlesAreExactlyStock(t *testing.T) {
	t.Parallel()
	// Presses that stock sees too: a paddle is held until its element begins, for any time after that, or squeezed.
	for _, c := range []struct {
		kind  int
		modeA bool
		hang  int
		qsk   bool
	}{{Paddle, false, 0, true}, {PaddleTurned, true, 100, true}, {Paddle, true, 0, false}, {PaddleTurned, false, 500, true}} {
		check.Each(t, c, func(t *testing.T) {
			b := pair(t, KeyerView{WPM: 25, Kind: c.kind, ModeA: c.modeA, Hang: c.hang, QSK: c.qsk})
			r, squeezed := emu.Rand(c.kind+2*b2i(c.modeA)), 0
			left := func() bool { return b.stock.Word(KeyerAt+0x14) != 0 } // something of this element
			until := func(element, contacts int) {
				t.Helper()
				for range 5000 {
					if b.hold(contacts, 1); b.stock.Word(KeyerAt+0x40) != element {
						continue
					}
					if b.hold(contacts, 1); left() {
						return
					}
				}
				t.Fatal("the element does not begin")
			}
			for range 40 {
				first := pick(r, Dit, Dah)
				other, element := Both-first, first
				if c.kind == PaddleTurned {
					element = Both - first
				}
				until(element, first)
				if r.Float64() < 0.6 { // squeeze, and let go of both, or of one before the other
					until(Both-element, Both)
					for range r.IntN(4) {
						b.hold(Both, r.IntN(150))
					}
					b.hold(pick(r, first, other, Both), 1+r.IntN(99))
					squeezed++
				} else {
					b.hold(first, r.IntN(400))
				}
				b.hold(0, 400)
			}
			check.That(t, squeezed > 10, "it was only squeezed %d times", squeezed)
			b.sameState()
		})
	}
}

// tapped is an operator who taps every element with one short press, inside a letter so many ms before the end of the gap in front of it.
func tapped(k *Keyer, text string, wpm, tap, early, kind int, noise *rand.Rand) []Tick {
	k.T.Helper()
	type press struct{ at, contact int }
	dit, at, presses, from := 1200/wpm, 5, []press{}, len(k.Log)
	for _, c := range []byte(text) {
		for i, e := range Morse[c] {
			contact := Dah
			if (e == '.') == (kind == Paddle) {
				contact = Dit
			}
			presses = append(presses, press{at - early*b2i(i > 0), contact})
			at += dit * map[rune]int{'.': 2, '-': 4}[e]
		}
		at += 2*dit + 5 // a letter waits for its first press
	}
	for ms := range at + 5*dit {
		closed := 0
		for _, p := range presses {
			since := ms - p.at
			if since >= 0 && since < tap {
				closed |= p.contact
			}
			if noise != nil && (since >= 0 && since < 4 || since >= tap && since < tap+6) { // contacts bounce
				closed = closed&^p.contact | p.contact*noise.IntN(2)
			}
		}
		k.Hold(closed, 1)
	}
	return k.Log[from:]
}

func TestEveryQuickTapIsSent(t *testing.T) {
	t.Parallel()
	const text = "CQTESTDEKF1BER599HI"
	for _, c := range []struct {
		kind  int
		modeA bool
	}{{Paddle, false}, {PaddleTurned, false}, {Paddle, true}} {
		for _, s := range [][3]int{{20, 18, 50}, {20, 18, 20}, {20, 30, 55}, {13, 18, 80}, {30, 18, 30}, {25, 20, 45}} {
			wpm, tap, early := s[0], s[1], s[2]
			check.Each(t, name(c, s), func(t *testing.T) {
				b, all := pair(t, KeyerView{WPM: wpm, Kind: c.kind, ModeA: c.modeA, QSK: true, Debounce: 5}), 0
				for _, noise := range []*rand.Rand{nil, emu.Rand(wpm)} { // contacts that bounce send nothing twice
					check.Equal(t, DecodeLoosely(t, tapped(b.ours, text, wpm, tap, early, c.kind, noise), wpm), text)
				}
				for _, c := range []byte(text) {
					all += len(Morse[c])
				}
				sent := len(Elements(tapped(b.stock, text, wpm, tap, early, c.kind, nil)))
				check.That(t, float64(sent) < 0.9*float64(all), "stock sends %d of %d, too", sent, all) // what this is for
			})
		}
	}
}

func TestBounceAndBadContactsDoNotAddElements(t *testing.T) {
	t.Parallel()
	for _, modeA := range []bool{true, false} {
		b, r := pair(t, KeyerView{WPM: 20, Kind: Paddle, ModeA: modeA, QSK: true}), emu.Rand(3)
		for range 60 { // one held paddle with short breaks, then let go
			contact := pick(r, Dit, Dah)
			for ms := range 20 + r.IntN(480) {
				b.hold(contact*b2i(ms%25 >= 9 || ms <= 25 || r.Float64() >= 0.8), 1)
			}
			back := 12 + r.IntN(48)
			b.hold(0, back) // the lever springs back and touches the other side
			b.hold(Both-contact, 4)
			b.hold(0, 396-back)
		}
	}
}

// ---- paddles that rebound ----

type touch struct {
	off, on float64
	other   bool // the other paddle
}

const whenPressed = "when pressed"

// rebounds are what a paddle does when it is let go: ms open, ms closed again.
var rebounds = map[string]func(r *rand.Rand) []touch{
	"none": func(*rand.Rand) []touch { return nil },
	"the contact": func(r *rand.Rand) (out []touch) {
		for range 3 {
			out = append(out, touch{emu.Uniform(r, 3, 9), emu.Uniform(r, 2, 5), false})
		}
		return out
	},
	"the arm":           func(r *rand.Rand) []touch { return []touch{{emu.Uniform(r, 10, 25), emu.Uniform(r, 5, 12), false}} },
	"to the other side": func(r *rand.Rand) []touch { return []touch{{emu.Uniform(r, 12, 40), emu.Uniform(r, 5, 12), true}} },
	whenPressed:         nil,
}

const taps = 60

// elements says how many come out when each tap of 30 to 60 ms rebounds this way. It should be one a tap.
func elements(t *testing.T, v KeyerView, how string) int {
	t.Helper()
	type event struct {
		start, end float64
		contact    int
	}
	k, r, dit, at, events := NewKeyer(t, v), emu.Rand(3), 1200/float64(v.WPM), 20.0, []event{}
	for range taps {
		contact, tap := pick(r, Dit, Dah), emu.Uniform(r, 30, 60)
		if how == whenPressed { // it comes back at once, and only then stays
			short, off := emu.Uniform(r, 3, 10), emu.Uniform(r, 10, 18)
			events = append(events, event{at, at + short, contact}, event{at + short + off, at + short + off + tap, contact})
		} else {
			end := at + tap
			events = append(events, event{at, end, contact})
			for _, back := range rebounds[how](r) {
				one := contact
				if back.other {
					one = Both - contact
				}
				events = append(events, event{end + back.off, end + back.off + back.on, one})
				end += back.off + back.on
			}
		}
		at += dit*map[int]float64{Dit: 2, Dah: 4}[contact] + emu.Uniform(r, 40, 200)
	}
	for ms := range int(at) + 500 {
		closed := 0
		for _, e := range events {
			if float64(ms) >= e.start && float64(ms) < e.end {
				closed |= e.contact
			}
		}
		k.Hold(closed, 1)
	}
	return len(Elements(k.Log))
}

func TestAPaddleThatReboundsSendsNothingTwice(t *testing.T) {
	t.Parallel()
	// V1.86 to V1.129 took a second touch of 5 ms for a press to remember, and sent up to 1.8 elements a tap, where stock sent one.
	for how := range rebounds {
		for _, wpm := range []int{15, 22} {
			check.Each(t, name(how, " ", wpm), func(t *testing.T) {
				come := func(p Patches, debounce int) int {
					return elements(t, KeyerView{WPM: wpm, Kind: Paddle, QSK: true, Debounce: debounce, Patches: p}, how)
				}
				if how == "to the other side" { // MODE-B looks there all the time, in stock too: a longer time helps
					stock, usual, longer := come(Stock, 5), come("", 5), come("", 12)
					check.That(t, longer < stock-10 && longer < taps+14 && usual < stock+12, "%d elements, with 12 ms %d, stock %d", usual, longer, stock)
					return
				}
				for _, ms := range []int{5, 10} {
					check.Between(t, come("", ms), taps, taps+1, "%d ms", ms)
				}
				check.Equal(t, come(Stock, 5), taps)
			})
		}
	}
}

func TestAPressWaitsForOneElementOnlyAndNotOutsideTheBands(t *testing.T) {
	t.Parallel()
	k := NewKeyer(t, AtPaddle(20))
	press := func(contacts ...int) { // for 16 ms, with 21 between them
		for n, c := range contacts {
			k.Hold(c, map[bool]int{true: 3, false: 16}[n == 0])
			k.Hold(0, 21*b2i(n < len(contacts)-1))
		}
	}
	k.Hold(0, 30)
	press(Dit, Dit, Dit)
	k.Hold(0, 500)
	check.Equal(t, Elements(k.Log), []int{60, 60}) // two more taps during a dit: one more dit
	for _, lost := range [][2]int{{Frame + AtFlags, FlagBreakIn}, {LinkIsLost, 1}} {
		good := k.Word(lost[0])
		k.Log = nil
		press(Dit, Dit)
		k.Put(lost[0], lost[1])
		k.Hold(0, 100)
		k.Put(lost[0], good)
		k.Hold(0, 300)
		check.Equal(t, Elements(k.Log), []int{60})
	}
}

func TestTheDebounceTimeOfAPaddle(t *testing.T) {
	t.Parallel()
	// At once after a rest. A second press counts from this length on, and after this much rest. And a break of up to that time is none.
	for _, late := range []int{0, 5, 15} {
		check.Each(t, late, func(t *testing.T) {
			k := NewKeyer(t, KeyerView{WPM: 12, Kind: Paddle, QSK: true, Debounce: late}) // a dit has 100 ms
			sent := func(presses ...int) (down, up []int, first int) {                    // ms closed, ms open, and so on
				k.Hold(0, 300)
				k.Log = nil
				for n, ms := range append(presses, 900*b2i(len(presses)%2 == 1), 900*b2i(len(presses)%2 == 0)) {
					k.Hold(b2i(n%2 == 0 && n < len(presses)), ms)
				}
				for _, r := range Runs(k.Log) {
					if !r.Down {
						up = append(up, r.Ms)
					}
				}
				return Elements(k.Log), up, slices.IndexFunc(k.Log, Tick.IsDown)
			}
			down, _, first := sent(1)
			check.Equal(t, down, []int{100})
			check.Between(t, first, 0, 1)
			for _, c := range [][3]int{{10 + late, 15 + late, 2}, {9 + late, 15 + late, 1}, {10 + late, 14 + late, 1}, {40, 60, 2}} {
				down, _, _ = sent(20, c[1], c[0])
				check.Equal(t, len(down), c[2], "a press of %d ms after %d", c[0], c[1])
			}
			if late > 0 { // a bad contact that is held, open just when the next dit is due
				_, up, _ := sent(198, late, 100)
				check.Equal(t, up, []int{100})
				down, _, _ = sent(198-late, late+4, late-1) // let go, and it touches again when all is quiet
				check.Equal(t, down, []int{100})
			}
			down, _, _ = sent(198-late, late+4, late+1)
			check.Equal(t, len(down), 2)
		})
	}
}

func TestStartUpClearsTheRAMAndKeepsTheHeapAway(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		m                           *emu.Machine
		first, size, clearEnd, heap int
	}{
		{emu.NewHead(t, emu.HeadPatches()...).Machine, Playing, 0x110, 0x08011864, 0x08009518}, // all that is ours in the head
		{emu.New(t, emu.MainPatches()...), 0x2000DB30, 0x120, 0x0800F244, 0x0800D32C},
	} {
		check.Equal(t, []int{c.m.Word(c.clearEnd), c.m.Word(c.heap)}, []int{c.first + c.size, c.first + c.size})
		check.Equal(t, c.m.Word(c.clearEnd)%8, 0)
	}
}

// ---- the main unit with a message ----

const threeTs = 1<<29 | 0x34<<6 | 0x34<<12 | 0x34<<18

func TestALostLinkOrAnotherModeStopsIt(t *testing.T) {
	t.Parallel()
	for _, lost := range [][2]int{{LinkIsLost, 1}, {Frame + AtMode, USB}} {
		k := NewKeyer(t, AtPaddle(20))
		for _, word := range []int{1<<29 | 31<<24 | 4<<6, threeTs} {
			k.Put(KeyWord, word)
			k.Tick()
		}
		check.That(t, isDown(k.Hold(0, 300)) && k.Word(KeyReply) == 9, "it does not play")
		k.PutByte(lost[0], lost[1])
		check.That(t, !isDown(k.Hold(0, 3000)[3:]) && k.Word(KeyReply) == 1, "it goes on")
	}
}

func TestQSKOffGivesSidetoneOnly(t *testing.T) {
	t.Parallel()
	v := AtPaddle(20)
	v.QSK = false
	k := NewKeyer(t, v)
	k.Put(KeyWord, threeTs)
	k.Hold(0, 1000)
	check.That(t, isDown(k.Log) && !isTX(k.Log), "it transmits, or is silent")
}

// ---- keying a text into the editor ----

const everything = "THE QUICK BROWN FOX JUMPS OVER THE LAZY DOG 0123456789 ,./?=+(>"

func TestPaddleKeyingIsHeard(t *testing.T) {
	t.Parallel()
	for _, v := range []KeyerView{{WPM: 12, Kind: Paddle}, {WPM: 25, Kind: PaddleTurned}, {WPM: 35, Kind: Paddle, ModeA: true}, {WPM: 60, Kind: Paddle}} {
		check.Each(t, v.WPM, func(t *testing.T) {
			v.Hang, v.QSK, v.Debounce = 500, true, 5
			o, r, text := NewEditor(t, v), emu.Rand(v.WPM), "CQ TEST DE KF1BER/P 73 = ?"
			if v.WPM >= 35 {
				text = everything
			}
			o.Swapped = v.Kind == PaddleTurned
			o.Paddles(text, v.WPM, func() int { return (r.IntN(900) - 300) / v.WPM })
			check.Equal(t, trim(o.Text), text)
			check.That(t, !isTX(o.Log), "it transmits")
		})
	}
}

func TestAStraightKeyIsHeard(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{20, 20}, {15, 20}, {28, 20}, {13, 25}, {35, 20}} { // speed, and what is set
		check.Each(t, c, func(t *testing.T) {
			o, r := NewEditor(t, AtKey(c[1])), emu.Rand(1)
			o.Straight("CQ CQ DE KF1BER PSE K", c[0], func() float64 { return emu.Uniform(r, -0.15, 0.15) })
			endsWith(t, trim(o.Text), "CQ DE KF1BER PSE K")
			check.That(t, !isTX(o.Log), "it transmits")
		})
	}
}

func TestNonsenseIsIgnored(t *testing.T) {
	t.Parallel()
	o := NewEditor(t, AtPaddle(30))
	o.Paddles("K", 30, nil)
	for _, c := range [][2]int{{Dit, 2000}, {Dah, 3000}, {Both, 1500}} { // both paddles held, long rows
		o.Run(c[0], c[1])
		o.Wait(400)
	}
	o.Paddles("K", 30, nil)
	check.Equal(t, trim(o.Text), "K K")
	o = NewEditor(t, AtKey(30))
	for range 20 { // contact bounce
		o.Run(1, 2)
		o.Wait(5)
	}
	check.Equal(t, o.Text, "")
}

func TestRecordingWorksOffTheBandsAndInSSBAndNeverTransmits(t *testing.T) {
	t.Parallel()
	for _, flags := range []int{0, FlagBreakIn | FlagAllowed} {
		for _, mode := range []int{USB, CW, FM} {
			o := NewEditor(t, AtPaddle(30))
			o.Put(Frame+AtFlags, flags)
			o.PutByte(Frame+AtMode, mode)
			o.Paddles("TU", 30, nil)
			check.Equal(t, trim(o.Text), "TU")
			check.That(t, !isTX(o.Log) && isDown(o.Log), "it transmits, or is silent")
		}
	}
}

func TestThePaddleTransmitsAgainAfterTheEditor(t *testing.T) {
	t.Parallel()
	o := NewEditor(t, AtPaddle(30))
	o.Paddles("K", 30, nil)
	o.Put(KeyWord, 0)
	o.Run(Dah, 20)
	o.Wait(400)
	check.Equal(t, trim(o.Text), "K")
	check.That(t, isTX(o.Log[len(o.Log)-420:]), "it does not transmit")
	o.Put(KeyWord, Recording) // the hang time of that must not leave it transmitting
	o.Run(Dah, 20)
	o.Log = nil
	o.Wait(300)
	check.That(t, !isTX(o.Log), "it still transmits")
	o.PutByte(LinkIsLost, 1)
	before := o.Count
	o.Run(Dah, 600)
	check.Equal(t, o.Count, before)
}

func TestTheEditorOnlyTakesTheProsignThatItCanSend(t *testing.T) {
	t.Parallel()
	o := NewEditor(t, AtPaddle(30))
	o.Paddles("K \x02 \x05 \x06 & \x01 + K", 30, nil)
	check.Equal(t, words(o.Text), []string{"K", ">", "+", "K"})
}

// ---- sent keying in the line of the CW decoder ----

func TestSentKeyingIsInTheDecoderLine(t *testing.T) {
	t.Parallel()
	const text = "CQ DE KF1BER/P = 73 - K"
	for _, v := range []KeyerView{AtPaddle(15), AtPaddle(30), AtPaddle(60), AtKey(22)} {
		check.Each(t, v.WPM, func(t *testing.T) {
			o := NewOperator(t, v)
			o.Send(text, v.WPM)
			o.Wait(300)
			check.Equal(t, trim(o.Line()), text)
			check.That(t, isTX(o.Log), "it does not transmit")
			o.Send("TU 5NN", v.WPM)
			o.Wait(300)
			whole := text + " TU 5NN"
			check.Equal(t, o.Line(), whole[len(whole)-27:]) // the oldest text scrolls out
		})
	}
}

func TestProsignsAreOneCharacterInTheDecoderLine(t *testing.T) {
	t.Parallel()
	for _, v := range []KeyerView{AtPaddle(20), AtPaddle(35), AtKey(22)} {
		check.Each(t, v.WPM, func(t *testing.T) {
			o, text := NewOperator(t, v), "TU \x05 \x02\x03 \x04 & \x06 SK \x01"
			o.Send(text, v.WPM)
			o.Wait(300)
			check.Equal(t, trim(o.Line()), text)
		})
	}
}

func TestWhatIsNoCharacterIsLeftOutOfTheDecoderLine(t *testing.T) {
	t.Parallel()
	o := NewOperator(t, AtKey(30))
	for _, code := range []string{"........", "..........", "...---....", "...---..--", "...---...-------", "-...-.-."} { // errors, and more than a prosign
		o.Codes['*'] = code
		o.Straight("E * E", 30, nil)
	}
	o.Wait(300)
	check.Equal(t, words(o.Line()), slices.Repeat([]string{"E"}, 12))
}

func TestReceivedTextIsKeptApartFromOurOwnKeying(t *testing.T) {
	t.Parallel()
	o := NewOperator(t, AtPaddle(30))
	o.Receive("NR7Y ")
	o.Wait(300)
	check.Equal(t, o.Line(), "NR7Y ")
	o.Paddles("R R", 30, func() int { o.Receive("ET"); return 0 }) // what the receiver makes of the gaps in our keying
	check.Equal(t, o.Line(), "NR7Y  R R")
	o.Receive(" K")
	o.Wait(100)
	check.Equal(t, o.Line(), "NR7Y  R R K")
}

func TestAStockDecoderIsUnchangedWhileNothingIsSent(t *testing.T) {
	t.Parallel()
	o := NewOperator(t, AtPaddle(25))
	for _, text := range []string{"CQ CQ DE ", "NR7Y NR7Y", " PSE K", "                              ", "ABC"} {
		o.Receive(text)
		o.Wait(800)
	}
	check.Equal(t, o.Line(), "ABC")
	const text = "DE NR7Y NR7Y PSE QRS QRS 5NN 73"
	o.Receive(text)
	o.Wait(1500)
	check.Equal(t, o.Line(), text[len(text)-27:])
}

func TestMessagesAreInTheDecoderLineAndTheEditorIsNot(t *testing.T) {
	t.Parallel()
	o := NewOperator(t, AtPaddle(40))
	says := func(want string) { t.Helper(); check.Equal(t, trim(o.Line()), want) }
	plays := func(ms int, frames ...int) {
		for n := range 60 {
			o.Put(KeyWord, frames[n%len(frames)])
			o.Wait(ms)
		}
	}
	plays(40, MessageWord(1, 0, "CQ "), MessageWord(1, 1, "K\x5f\x5f"), MessageEnd(1))
	says("CQ K")
	o.Put(KeyWord, Recording)
	o.Wait(40)
	o.Paddles("TEST", 40, nil)
	o.Put(KeyWord, 0)
	o.Wait(400)
	says("CQ K")
	o.Paddles("73", 40, nil)
	o.Wait(300)
	says("CQ K 73")
	plays(20, MessageWord(2, 0, ">\x5f\x5f"), MessageEnd(2)) // SK in a message is >
	says("CQ K 73 \x01")
}

func TestTuningUpWithAStraightKeyDoesNotUpsetTheSpeed(t *testing.T) {
	t.Parallel()
	o := NewOperator(t, AtKey(20))
	o.Straight("TEST", 20, nil)
	o.Run(1, 5000)
	o.Wait(1000)
	o.Straight("DE KF1BER", 20, nil)
	o.Wait(500)
	check.Equal(t, words(o.Line()), []string{"TEST", "T", "DE", "KF1BER"})
}
