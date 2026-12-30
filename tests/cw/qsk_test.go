package cw

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// How soon the receiver is back after CW, and what the relay of the antenna needs: BK Delay with a real 0, RX Delay, and the wait before the first
// element. Main loop, timer and audio interrupt of the main unit in step, then the head, then both.

const (
	quickAt  = 0x2000DC0C // how late the transmitter is
	quickSet = quickAt + 8
	relaySet = 0x40020C18 // the port with the relay of the antenna
	quickIs  = 16         // in the top byte of the word: it is about these settings
	closes   = 5 * 1.071  // ms that the relay may take; here the radio's timer has 1000 Hz, not 1071
	inUse    = 79         // blocks of silence after a change, as in stock: 53 ms
)

var rxDelays = []int{53, 20, 25, 30, 35, 40, 45} // ms, by what is saved and sent

func quickWord(realZero bool, delay int) int { return quickIs<<24 | (b2i(realZero)|delay<<1)<<10 }

// view is how a radio is set.
type view struct {
	patches  Patches
	straight bool
	wpm      int // 20 if it is 0
	hang     int // as stock keeps it, in tenths of a second
	realZero bool
	delay    int
	mode     int // CW if it is 0
	zoom     int
}

// quick is a receiver with these settings, whose power control has settled.
func quick(t *testing.T, v view) *Sender {
	t.Helper()
	if v.mode == 0 {
		v.mode = CW
	}
	if v.wpm == 0 {
		v.wpm = 20
	}
	s := NewSender(t, RadioView{Patches: v.patches, Mode: v.mode, Settled: v.mode == CW})
	c := s.Config
	c[AtQSK], c[AtSpeed], c[AtKeyType] = byte(v.hang), byte(v.wpm), c[AtKeyType]&^3|byte(b2i(!v.straight))
	if v.patches == "" && (v.realZero || v.delay != 0) {
		c.SetWord(AtExtra, v.zoom|quickWord(v.realZero, v.delay))
		s.Passes(2)
	}
	c.SetWord(AtExtra, v.zoom)
	s.Passes(4)
	return s
}

// mark is when a key is closed, from and to these ms.
type mark [2]int

// keyed are some dits of a straight key.
func keyed(count, dit, first, gap int) (marks []mark) {
	for n := range count {
		from := first + n*(dit+gap)
		marks = append(marks, mark{from, from + dit})
	}
	return marks
}

func usualDits(count int) []mark { return keyed(count, 60, 20, 60) }

// played is what came of it: when the key, the transmitter, its relay and what is sent change, and what is heard.
type played struct {
	key, air, relay, sent []Edge
	envelope              []float64
	times                 []float64 // of the blocks, in ms
	muted                 []int
}

func edgesOf(on []bool, perMs float64) (out []Edge) {
	before := false
	for n, v := range on {
		if v != before {
			out = append(out, Edge{Ms: float64(n) / perMs, On: v})
		}
		before = v
	}
	return out
}

// play closes the key, or the left paddle, for so many ms. pass is how many the main loop needs to go round.
func play(s *Sender, marks []mark, ms, pass int) (p played) {
	s.T.Helper()
	start, now := float64(s.At)/48, 0
	var key, air []bool
	hook := s.OnWrite(relaySet, relaySet, func(_, _, value int) {
		if value == 1 || value == 1<<16 {
			p.relay = append(p.relay, Edge{Ms: float64(now), On: value == 1})
		}
	})
	s.BeforeMs = func() {
		s.Close(b2i(slices.ContainsFunc(marks, func(m mark) bool { return m[0] <= now && now < m[1] })))
	}
	s.AfterMs = func() {
		now++
		key, air = append(key, s.Word(KeyIsDown) != 0), append(air, s.Transmitting())
	}
	s.Begin(nil)
	for now < ms {
		s.PassesOf(1, pass)
	}
	s.BeforeMs, s.AfterMs = nil, nil
	hook.Remove()
	p.key, p.air = edgesOf(key, 1), edgesOf(air, 1)
	p.envelope = Abs(SentIn(s.Log))
	if most := Most(p.envelope); most > 0 {
		p.sent = edgesOf(Map(p.envelope, func(v float64) bool { return v > 0.4*most }), 48)
	}
	for _, row := range s.Log {
		p.times, p.muted = append(p.times, row.Ms-start), append(p.muted, row.Muted)
	}
	return p
}

// only are the times of the edges up, or down.
func only(all []Edge, on bool) (ms []float64) {
	for _, e := range all {
		if e.On == on {
			ms = append(ms, e.Ms)
		}
	}
	return ms
}

func every2nd(x []float64, first int) (out []float64) {
	for n := first; n < len(x); n += 2 {
		out = append(out, x[n])
	}
	return out
}

func alike(t *testing.T, got, want []float64, within float64) {
	t.Helper()
	check.Equal(t, len(got), len(want), "%.1f and %.1f", got, want)
	for n := range got {
		check.Near(t, got[n], want[n], within, "%.1f and %.1f", got, want)
	}
}

// ---- the transmitter ----

// And everything that belongs to it comes as much later, so that no length changes.
func TestTheFirstElementWaitsForTheRelayAndIsAsLongAsTheOthers(t *testing.T) {
	for _, pass := range []int{3, 10, 25, 40} { // ms for the main loop to go round
		for _, v := range []view{{straight: true}, {straight: true, realZero: true}, {realZero: true}} {
			check.Each(t, []any{pass, v.straight, v.realZero}, func(t *testing.T) {
				marks := []mark{{20, 340}}
				if v.straight {
					marks = usualDits(3)
				}
				p := play(quick(t, v), marks, 700, pass)
				check.That(t, p.sent[0].Ms-only(p.relay, true)[0] >= closes, "it begins at %g ms, and the relay at %g", p.sent[0].Ms, only(p.relay, true)[0])
				sent, key := Lengths(p.sent), Lengths(p.key)
				alike(t, every2nd(sent, 0), every2nd(key, 0), 0.8)
				if !v.straight { // it stays on air between them
					alike(t, sent, key, 0.8)
				}
			})
		}
	}
}

// The main loop switches over sooner or later, by a pass. That goes into the time before the first one, and not into the gaps.
func TestTheRhythmIsKeptWhenEachDitIsATransmissionOfItsOwn(t *testing.T) {
	for _, pass := range []int{3, 7, 10, 13} {
		check.Each(t, pass, func(t *testing.T) {
			p := play(quick(t, view{straight: true, realZero: true}), keyed(9, 60, 20, 61), 1300, pass)
			check.Equal(t, []int{len(only(p.air, true)), len(p.sent)}, []int{9, 18})
			sum := 0.0
			for _, ms := range every2nd(Lengths(p.sent), 1) {
				check.That(t, ms > 59, "a gap has %g ms", ms)
				sum += max(ms-61, 0)
			}
			check.That(t, sum < float64(pass+2), "all gaps together are %g ms longer", sum)
		})
	}
}

// The next transmission starts while the last dit is not 64 ms ago, which is how far back it looks.
func TestQuickDitsFromABugDoNotComeTwice(t *testing.T) {
	for _, c := range [][2]int{{35, 45}, {30, 38}} {
		check.Each(t, c, func(t *testing.T) {
			p := play(quick(t, view{straight: true, realZero: true}), keyed(6, c[0], 20, c[1]), 700, 3)
			check.Equal(t, []int{len(only(p.air, true)), len(p.sent)}, []int{6, 12})
			for _, ms := range every2nd(Lengths(p.sent), 0) {
				check.Near(t, ms, float64(c[0]), 1)
			}
		})
	}
}

// atOnce is a straight key that nothing is late for, and no break-in.
func atOnce(t *testing.T, extra int) *Keyer {
	t.Helper()
	v := AtKey(25)
	v.QSK, v.Debounce = false, 0
	k := NewKeyer(t, v)
	k.Put(KeyWord, 5<<6|extra)
	return k
}

// Break-in is off, the key is held, and then PTT.
func TestWithTheMicrophoneKeyDownAKeyThatWasOnlyPractisingIsNotLate(t *testing.T) {
	t.Parallel()
	k, first := atOnce(t, 0), -1
	k.Close(1)
	for ms := range 150 {
		if ms == 100 {
			k.PutByte(0x2000BCB0, 1)
			k.PutByte(Sending, 1) // and stock leaves bit 30 of the reply alone, as this is the microphone's key
		}
		k.Tick()
		if first < 0 && k.Word(quickAt) != 0 {
			first = ms
		}
	}
	check.Between(t, first, 105, 116)
}

// The main loop says first that someone wants to transmit, some ms later that it has switched; and first that nobody does any more.
func TestTheKeyWaitsUntilTheRadioHasSwitchedOverAndNotWhenItIsAboutTo(t *testing.T) {
	t.Parallel()
	k, first := atOnce(t, 0), -1
	k.Close(1)
	for ms := range 200 {
		k.PutByte(0x2000BCB0, b2i(ms >= 50 && ms < 150))
		k.PutByte(Sending, b2i(ms >= 80 && ms < 170))
		k.Tick()
		sends := k.Word(quickAt) != 0
		if first < 0 && sends {
			first = ms
		}
		check.That(t, sends || ms < 100 || ms >= 149, "it stops after %d ms", ms)
		check.That(t, !sends || ms <= 150, "it sends after %d ms", ms)
	}
	check.Between(t, float64(first), 80+closes-1, 100)
}

func TestOneThatWasVeryLateIsForgotten(t *testing.T) {
	t.Parallel()
	s := quick(t, view{straight: true, realZero: true})
	play(s, usualDits(1), 160, 45)
	p := play(s, slices.Concat(usualDits(3), keyed(3, 60, 900, 60)), 1500, 5)
	sent, key := only(p.sent, true), only(p.key, true)
	check.Equal(t, []int{len(sent), len(key)}, []int{6, 6})
	for n := range sent {
		wait := sent[n] - key[n]
		check.That(t, n < 3 && wait > 24 || n >= 3 && wait < 16, "dit %d waits for %g ms", n, wait)
	}
}

func TestStockDoesNotWaitAndMakesItShorter(t *testing.T) {
	t.Parallel()
	p := play(quick(t, view{patches: Stock, straight: true}), usualDits(3), 700, 25)
	check.That(t, p.sent[0].Ms-p.relay[0].Ms < closes && Lengths(p.sent)[0] < 55, "%v and %v", p.relay, p.sent)
}

// With a real 0 the transmitter goes off as soon as it may. By then the last edge has gone out, as round as all others.
func TestTheEndOfAnElementIsNeverCutOff(t *testing.T) {
	for _, wpm := range []int{12, 20, 28, 45} {
		for _, straight := range []bool{true, false} {
			check.Each(t, []any{wpm, straight}, func(t *testing.T) {
				dit := int(math.Round(1200 / float64(wpm)))
				marks := []mark{{20, 20 + dit/2}}
				if straight {
					marks = keyed(2, dit, 20, dit)
				}
				p := play(quick(t, view{straight: straight, wpm: wpm, realZero: true}), marks, 420, 7)
				check.That(t, Peak(Steps(p.envelope)) < 0.011*Most(p.envelope), "there is a step: the edges take 4 ms or more")
				off, down := only(p.air, false), only(p.sent, false)
				check.That(t, len(off) > 0 && p.envelope[len(p.envelope)-1] == 0, "it does not end")
				for _, o := range off {
					for _, d := range down {
						check.That(t, math.Abs(o-d) > 3, "it goes off at %g ms, and the element ends at %g", o, d)
					}
				}
			})
		}
	}
}

func TestWithoutTheNewSettingsTheReceiverIsBackWhenStocksIs(t *testing.T) {
	for _, straight := range []bool{true, false} {
		for _, hang := range []int{0, 1, 3} {
			check.Each(t, []any{straight, hang}, func(t *testing.T) {
				marks, late := []mark{{20, 60}}, 0.0
				if straight {
					marks, late = usualDits(3), 5 // the debounce time of our straight key
				}
				ours := play(quick(t, view{straight: straight, hang: hang}), marks, 900, 10)
				stock := play(quick(t, view{patches: Stock, straight: straight, hang: hang}), marks, 900, 10)
				for _, on := range []bool{true, false} {
					alike(t, only(ours.air, on), only(stock.air, on), late+5)
					alike(t, only(ours.relay, on), only(stock.relay, on), late+5)
				}
				check.Equal(t, []int{slices.Max(ours.muted), slices.Max(stock.muted)}, []int{inUse, inUse})
			})
		}
	}
}

// Stock's 0, the real 0, and that with the shortest delay: from the end of the last element at the key until there is sound. With 5 ms for a pass of
// the main loop.
func TestHowSoonOneHearsAgain(t *testing.T) {
	for _, c := range []struct {
		straight bool
		wpm      int
		most     [3]float64
	}{{false, 20, [3]float64{184, 144, 112}}, {false, 30, [3]float64{164, 124, 92}}, {true, 20, [3]float64{125, 92, 60}}} {
		check.Each(t, []any{c.straight, c.wpm}, func(t *testing.T) {
			marks := []mark{{20, 40}}
			if c.straight {
				marks = usualDits(1)
			}
			for n, v := range []view{{}, {realZero: true}, {realZero: true, delay: 1}} {
				v.straight, v.wpm = c.straight, c.wpm
				p := play(quick(t, v), marks, 420, 5)
				last := 0
				for i, blocks := range p.muted {
					if blocks != 0 {
						last = i
					}
				}
				ms := p.times[last] - p.key[len(p.key)-1].Ms
				check.That(t, ms > c.most[n]-14 && ms <= c.most[n], "%d: it takes %g ms", n, ms)
			}
		})
	}
}

func TestPracticeAndADeadBandSendNothing(t *testing.T) {
	for _, flag := range []int{FlagBreakIn, FlagAllowed} {
		check.Each(t, flag, func(t *testing.T) {
			s := quick(t, view{realZero: true, delay: 1})
			s.Config.Bits(AtFlags, flag, 0)
			p := play(s, []mark{{20, 200}}, 400, 10)
			check.That(t, len(p.air) == 0 && Most(p.envelope) == 0, "it transmits")
			check.Equal(t, len(p.key) > 0, flag == FlagBreakIn)
		})
	}
}

// The dial leaves the band while the key is down.
func TestWhatWasNotSentDoesNotComeWithTheNextWord(t *testing.T) {
	t.Parallel()
	s := quick(t, view{straight: true, realZero: true})
	play(s, []mark{{20, 60}}, 45, 10)
	s.Config.Bits(AtFlags, FlagBreakIn|FlagAllowed, 0)
	check.That(t, len(play(s, []mark{{0, 100}}, 300, 10).sent) <= 2, "it goes on")
	s.Config.Bits(AtFlags, 0, FlagBreakIn|FlagAllowed)
	p := play(s, []mark{{100, 160}}, 300, 10)
	check.Equal(t, len(p.sent), 2)
	check.Near(t, Lengths(p.sent)[0], 60, 0.8)
}

// The main loop does not switch over, whatever the reason: the keyer gives up what it has in 0.1 s.
func TestATransmitterThatNeverStartsIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	v := AtKey(25)
	v.Hang, v.Debounce = 0, 0
	k, last := NewKeyer(t, v), 0
	k.Put(KeyWord, 5<<6|quickWord(true, 0))
	for ms := range 300 {
		held := ms >= 20 && ms < 60
		k.Close(b2i(held))
		tick := k.Tick()
		check.Equal(t, []any{tick.Down, k.Word(quickAt)}, []any{held, 0}, "after %d ms", ms)
		if tick.TX {
			last = ms
		}
	}
	check.Between(t, last, 61, 159)
}

// ---- the mute ----

// starts are the blocks of each silence when it begins.
func starts(muted []int) (out []int) {
	before := 0
	for _, blocks := range muted {
		if blocks > before {
			out = append(out, blocks)
		}
		before = blocks
	}
	return out
}

func blocksOf(delay int) int {
	if delay == 0 || delay == 7 {
		return inUse
	}
	return rxDelays[delay]*3/2 - 1
}

func TestRXDelayIsForWhatComesAfterCW(t *testing.T) {
	for delay := range 8 {
		check.Each(t, delay, func(t *testing.T) {
			p := play(quick(t, view{realZero: true, delay: delay}), []mark{{20, 40}}, 300, 10)
			check.Equal(t, starts(p.muted), []int{inUse, blocksOf(delay)}, "going to transmit it is always stock's")
		})
	}
}

func TestTheOtherModesKeepStocks53Ms(t *testing.T) {
	for _, mode := range []int{USB, 6, 7} {
		check.Each(t, mode, func(t *testing.T) {
			s := quick(t, view{mode: mode, delay: 1, realZero: true})
			s.Clear()
			s.PTT(true)
			s.Passes(12)
			s.PTT(false)
			s.Passes(12)
			check.Equal(t, starts(Map(s.Log, func(row Row) int { return row.Muted })), []int{inUse, inUse})
		})
	}
}

// back is the receiver after a transmission in CW.
type back struct {
	Change
	readings []int  // of the meter, from the end of transmitting on
	memory   []byte // of the picture and of the balance of I and Q
	blocks   int    // of silence
}

func after(t *testing.T, delay int, jolt *Jolt, stations []Station, zoom int) (b back) {
	t.Helper()
	s := quick(t, view{straight: true, delay: delay, realZero: true, zoom: zoom})
	s.Config[AtAGC], s.Stations = AGCAuto, stations
	s.Passes(20)
	before, meter := LevelOf(s.Last(150)), s.Last(1)[0].Meter
	s.Close(1)
	s.Passes(3)
	s.Jolt = jolt
	s.Close(0)
	s.Passes(40)
	off := 0
	for n, row := range s.Log {
		if row.Transmitting {
			off = n + 1
		}
	}
	on := off + slices.IndexFunc(s.Log[off:], func(row Row) bool { return row.Muted == 0 })
	for _, row := range s.Log[on:] {
		b.Ms, b.Level = append(b.Ms, row.Ms-s.Log[on].Ms), append(b.Level, LevelOf([]Row{row})-before)
	}
	for _, row := range s.Log[off:min(off+400, len(s.Log))] {
		b.readings = append(b.readings, row.Meter-meter)
	}
	b.memory = slices.Concat(s.Read(0x20018000, 0x9000), s.Read(0x2000014C, 0x28), s.Read(0x2002C504, 8*12))
	b.blocks = on - off
	return b
}

func TestItIsQuietAfterAShortDelayToo(t *testing.T) {
	for _, delay := range []int{1, 3, 5} {
		for name, jolt := range Jolts {
			check.Each(t, []any{delay, name}, func(t *testing.T) {
				b := after(t, delay, jolt, nil, 0)
				check.Equal(t, b.blocks, blocksOf(delay))
				check.That(t, Most(b.Every10(0, 200)) < 6, "%.1f", b.Every10(0, 200))
				for n, ms := range b.Ms { // nor a click: single blocks of noise are louder than others
					check.That(t, ms >= 40 || b.Level[n] < 11, "%g dB after %g ms", b.Level[n], ms)
				}
			})
		}
	}
}

func TestAStationIsThereAtOnce(t *testing.T) {
	for _, name := range []string{"none", "both"} {
		for _, hz := range []float64{400, 700} {
			check.Each(t, []any{name, hz}, func(t *testing.T) {
				levels := after(t, 1, Jolts[name], Hear(3e-4, hz), 0).Every10(10, 200)
				check.That(t, Peak(levels) < 5, "%.1f", levels)
			})
		}
	}
}

// They leave out the first 53 ms as before, whatever is heard.
func TestTheMeterThePictureAndTheBalanceDoNotKnowAboutIt(t *testing.T) {
	for _, name := range []string{"none", "both", "slow"} {
		check.Each(t, name, func(t *testing.T) {
			usual, short := after(t, 0, Jolts[name], Hear(3e-5, 700), 8), after(t, 1, Jolts[name], Hear(3e-5, 700), 8)
			used := 0
			for _, word := range emu.AsWords(usual.memory[:0x9000]) {
				used += b2i(word != 0)
			}
			check.That(t, used > 1000, "only %d words of the picture are in use", used)
			check.Equal(t, short.readings, usual.readings)
			check.That(t, slices.Equal(short.memory, usual.memory), "the picture or the balance is different")
		})
	}
}

// ---- messages ----

// Stock's straight key, which plays it, would go off in every gap below 24 words a minute.
func TestAMessageStaysOnAirBetweenItsDits(t *testing.T) {
	for _, realZero := range []bool{false, true} {
		check.Each(t, realZero, func(t *testing.T) {
			v := AtPaddle(15)
			v.Hang = 0
			k := NewKeyer(t, v)
			k.Switches = true
			if realZero {
				k.Put(KeyWord, quickWord(true, 0))
				k.Tick()
			}
			for ms := range 2600 {
				k.Put(KeyWord, MessageWord(1, 0, "HS\x5f"))
				if ms%100 > 50 {
					k.Put(KeyWord, MessageEnd(1))
				}
				k.Tick()
			}
			log := k.Log[len(k.Log)-2600:]
			check.Equal(t, len(Elements(log)), 7)
			air := Runs(Map(log, func(t Tick) Tick { return Tick{Down: t.TX} }))
			check.That(t, len(air) <= 3, "it goes off %d times", len(air)/2)
		})
	}
}

// ---- the frame ----

// Notch, sidetone, Clean TX and the debounce time, in the main unit.
func TestTheSettingsOfThatWordStayWhileTheseAreInIt(t *testing.T) {
	t.Parallel()
	const word = 5<<6 | 0x1234<<10 | 2<<24 | 1<<26
	k := NewKeyer(t, AtPaddle(25))
	k.Put(KeyWord, word)
	k.Hold(0, 3)
	others := func() []int { return emu.AsWords(k.Read(0x2000DC18, 0x10)) } // the sidetone's
	before := others()
	k.Put(KeyWord, 5<<6|quickWord(true, 3))
	k.Tick()
	check.Equal(t, k.Word(quickSet), 1|3<<1)
	check.Equal(t, others(), before)
	k.Put(KeyWord, word)
	k.Tick()
	check.Equal(t, k.Word(quickSet), 1|3<<1)
}

// frames are the words of all that arrive in so many ms.
func frames(s *Shack, ms int) (words []int) {
	s.Drop()
	s.Frame = func(frame []byte) { words = append(words, Config(frame).Word(AtExtra)) }
	for range ms {
		s.Head.Put(HalfMs, s.Now) // its clock, another interrupt
		s.Run(1)
	}
	s.Frame = nil
	return words
}

func TestFromTheHeadToTheMainUnit(t *testing.T) {
	t.Parallel()
	const usual = 6<<7 | 3<<4 // of the limits: 10 min and 10 s
	s := NewShack(t, ShackView{Messages: map[int]Message{1: {Text: "CQ CQ CQ"}}})
	is := func(want int) { t.Helper(); check.Equal(t, s.Main.Word(quickSet), want) }
	seen, ours := frames(s, 1200), 0
	for _, word := range seen {
		if word>>24 == quickIs {
			ours++
			check.Equal(t, word, quickWord(false, 0)|usual<<10)
		}
	}
	check.Between(t, ours, 2, 5)
	check.That(t, len(seen) > 18, "only %d frames", len(seen))
	is(usual)
	s.Head.PutHalf(More, 1<<12|5<<13)
	frames(s, 700)
	is(1 | 5<<1 | usual)
	s.Head.PutByte(EditorIsOpen, 1)
	for _, word := range frames(s, 1200)[1:] {
		check.Equal(t, word>>24, Recording>>24)
	}
	s.Head.PutByte(EditorIsOpen, 0)
	s.Send(1) // and a message
	check.Equal(t, s.Playing(), 1)
	for _, word := range frames(s, 1200)[1:] {
		check.That(t, word>>29 != 0, "%#x is no part of the message", word)
	}
	is(1 | 5<<1 | usual)
}

// ---- the head ----

func hangNames() []string {
	names := []string{"0 ms", "50 ms"}
	for n := 1; n <= 10; n++ {
		names = append(names, fmt.Sprint(n, "00 ms"))
	}
	return names
}

func TestTheMenuOfTheDelays(t *testing.T) {
	t.Parallel()
	d, names := NewSaved(t), hangNames()
	set := func(line string, hang, more int, want []string, clicks ...int) {
		t.Helper()
		pictures := d.In(line, Map(clicks, ByKnob)...)
		AreLines(t, pictures[1:], Map(want, func(value string) emu.Line { return Line(line, value) })...)
		check.Equal(t, []int{d.Byte(Settings + AtQSK), d.Half(More)}, []int{hang, more})
	}
	up := func(first, count int) []int { return append([]int{first}, slices.Repeat([]int{1}, count)...) }
	check.Equal(t, []int{d.Byte(Settings + AtQSK), d.Half(More)}, []int{2, 0})
	set("BK Delay", 10, 0, append(slices.Clone(names), names[11]), up(-20, 12)...)
	set("BK Delay", 0, 0, names[1:2], -10)
	set("BK Delay", 0, 0x1000, names[:1], -1)
	set("BK Delay", 0, 0, names[1:2], 1)
	delays := Map([]int{20, 25, 30, 35, 40, 45, 53}, func(ms int) string { return fmt.Sprint(ms, " ms") })
	set("RX Delay", 0, 0, slices.Concat(delays[6:], delays, delays[6:]), append([]int{1}, up(-20, 7)...)...) // 53: as never saved
	set("RX Delay", 0, 0xA000, delays[4:5], -2)
}

// KEY five times, then the dial. Until something is turned nothing is changed.
func TestStocksWindowHasTheSameChoices(t *testing.T) {
	t.Parallel()
	d, names := NewKnob(t), hangNames()
	is := func(n, hang, more int) {
		t.Helper()
		check.Equal(t, d.Popup(), names[n])
		check.Equal(t, []int{d.Byte(Settings + AtQSK), d.Byte(More + 1)}, []int{hang, more})
	}
	for _, c := range [][3]int{{0, 0, 1}, {0, 0x10, 0}, {2, 0, 3}, {10, 0xE0, 11}} {
		hang, more, n := c[0], c[1], c[2]
		d.PutByte(Settings+AtQSK, hang)
		d.PutByte(More+1, more)
		for range 5 {
			d.Press(0x82)
		}
		is(n, hang, more)
		for _, clicks := range []int{-1, -1, -20, 1, 1, 1, 20, -3} {
			n = min(max(n+clicks, 0), 11)
			d.Tune(clicks)
			is(n, max(n-1, 0), more&0xE0|b2i(n == 0)<<4)
		}
		d.Put(0x200071BC, 0)
		d.Passes(20)
	}
}
