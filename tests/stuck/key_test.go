// Package stuck tests what happens to a key or a PTT that is stuck: the main unit does not listen to it any more, and the head says so.
package stuck

import (
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

const (
	guardAt = 0x2000DC30 // the memory of stuck-main: how long it has been on the air
	goodAt  = guardAt + 0x10
	second  = 1071 // of the "ms" of the main unit
	rest    = 11   // ms that a contact has to be open
	call    = "CQ DE KF1BER"
)

// What the main unit answers.
const (
	fine = iota
	keyIsStuck
	soon
	isUp
)

var (
	seconds = []int{0, 5, 10, 20, 30, 60}
	minutes = []int{0, 1, 2, 3, 5, 10, 15, 20, 30}
)

// limits is the word that the head sends for them. 0 is off.
func limits(stuck, limit int) int {
	return 16<<24 | (1+slices.Index(seconds, stuck))<<14 | (1+slices.Index(minutes, limit))<<17
}

func alarm(m *emu.Machine) int { return m.Word(KeyReply) >> 28 & 3 }

func unit(t *testing.T, stuck, limit int, v KeyerView) *Keyer {
	t.Helper()
	k := NewKeyer(t, v)
	k.Put(KeyWord, limits(stuck, limit))
	k.Tick()
	return k
}

func paddle(wpm, kind int) KeyerView { v := AtPaddle(wpm); v.Kind = kind; return v }

func quickly(v KeyerView) KeyerView { v.Hang = 100; return v }

func alarmIs(k *Keyer, want int, what ...any) {
	k.T.Helper()
	check.Equal(k.T, alarm(k.Machine), want, what...)
}

func anyDown(log []Tick) bool { return slices.ContainsFunc(log, Tick.IsDown) }
func anyTX(log []Tick) bool   { return slices.ContainsFunc(log, Tick.IsTX) }

// onAir is the same log for Runs, but of the transmitter.
func onAir(log []Tick) []Tick { return Map(log, func(t Tick) Tick { return Tick{Down: t.TX} }) }

func down(ms int) []Run { return []Run{{Down: true, Ms: ms}} }

// The transmitter goes off after so many seconds, for as long as the key stays down. After that, all is as before.
func TestAStraightKeyThatStaysDown(t *testing.T) {
	for _, stuck := range seconds[1:] {
		for contact := 1; contact <= 3; contact++ {
			check.Each(t, []int{stuck, contact}, func(t *testing.T) {
				k := unit(t, stuck, 10, quickly(AtKey(25)))
				log := k.Hold(contact, stuck*second+3000)
				check.Equal(t, Runs(log), down(stuck*second), "to the ms")
				check.Equal(t, Runs(onAir(log)), down(stuck*second+100))
				alarmIs(k, keyIsStuck)
				k.Hold(0, 1)
				alarmIs(k, fine)
				k.Hold(0, rest)
				check.Equal(t, Runs(slices.Concat(k.Hold(contact, 300), k.Hold(0, 300))), down(300))
				alarmIs(k, fine)
			})
		}
	}
}

func TestAPaddleThatStaysClosed(t *testing.T) {
	for _, c := range [][2]int{{Paddle, Dit}, {Paddle, Dah}, {PaddleTurned, Dit}, {Paddle, Both}} {
		check.Each(t, c, func(t *testing.T) {
			k := unit(t, 5, 10, quickly(paddle(20, c[0])))
			log := k.Hold(c[1], 5*second+3000)
			runs, elements := Runs(log), Elements(log)
			sum := 0
			for _, r := range runs {
				sum += r.Ms
			}
			check.That(t, sum <= 5*second+4*180, "it takes %d ms", sum)
			slices.Sort(elements)
			want := []int{runs[0].Ms}
			if c[1] == Both {
				want = []int{60, 180}
			}
			check.Equal(t, slices.Compact(elements), want)
			check.That(t, !anyDown(log[len(log)-2000:]) && !anyTX(log[len(log)-2000:]), "it goes on")
			alarmIs(k, keyIsStuck)
			k.Hold(0, rest)
			alarmIs(k, fine)
			check.Equal(t, Runs(slices.Concat(k.Hold(c[1], 30), k.Hold(0, 400)))[0], runs[0])
		})
	}
}

// A mono plug in a jack for a paddle holds one side down.
func TestOnlyTheContactThatIsStuckIsOut(t *testing.T) {
	t.Parallel()
	k := unit(t, 5, 10, AtPaddle(20))
	k.Hold(Dah, 6*second)
	check.Equal(t, Runs(slices.Concat(k.Hold(Both, 30), k.Hold(Dah, 500))), down(60))
	alarmIs(k, keyIsStuck)
}

func TestABounceIsNoRelease(t *testing.T) {
	for _, gap := range []int{1, rest - 1, rest, 40} {
		check.Each(t, gap, func(t *testing.T) {
			letsGo := gap >= rest
			want := map[bool]int{true: fine, false: keyIsStuck}[letsGo]
			k := unit(t, 5, 10, AtKey(25))
			k.Hold(1, 3*second)
			k.Hold(0, gap)
			k.Hold(1, 3*second)
			alarmIs(k, want)
			k.Hold(1, 3*second)
			k.Hold(0, gap)
			k.Hold(1, 20)
			alarmIs(k, want)
			check.Equal(t, k.Tick().Down, letsGo)
		})
	}
}

func TestOffIsStock(t *testing.T) {
	t.Parallel()
	v := AtKey(25)
	v.Patches = Stock
	stock := NewKeyer(t, v)
	v = AtKey(25)
	v.Debounce = 0
	ours := unit(t, 0, 0, v)
	ours.Switches = true
	ours.Put(KeyWord, 5<<6) // no debounce either
	ours.Tick()
	for _, c := range [][2]int{{1, 70 * second}, {0, 900}, {1, 100}} {
		check.Equal(t, Runs(ours.Hold(c[0], c[1])), Runs(stock.Hold(c[0], c[1])))
		alarmIs(ours, fine)
	}
}

// An hour of everything that is keyed, against the shortest limit, would do no more than this: only a contact without a break counts.
func TestSendingIsNeverTakenForIt(t *testing.T) {
	t.Parallel()
	random := emu.Rand(4)
	one := func(of ...int) int { return of[random.IntN(len(of))] }
	k := unit(t, 5, 10, AtKey(25))
	for range 300 { // a bug and a straight key, 5 to 60 WPM
		dit := 1200 / one(5, 12, 20, 30, 45, 60)
		k.Hold(one(1, 2), dit*one(1, 1, 3))
		k.Hold(0, dit*one(1, 1, 3))
		alarmIs(k, fine)
		check.Equal(t, k.Byte(goodAt), 15)
	}
	k = unit(t, 5, 10, AtPaddle(20))
	for range 20 { // 4 s of dits or dahs at a time
		k.Hold(one(Dit, Dah, Both), 4*second)
		k.Hold(0, 60)
		alarmIs(k, fine)
	}
}

func TestPractisingAndTheEditorHaveItToo(t *testing.T) {
	t.Parallel()
	v := AtKey(25)
	v.QSK = false
	k := unit(t, 5, 10, v)
	log := k.Hold(1, 7*second)
	check.Equal(t, Runs(log), down(5*second))
	check.That(t, !anyTX(log), "it transmits")
	alarmIs(k, keyIsStuck)

	o := NewEditor(t, AtKey(20))
	o.Put(KeyWord, limits(10, 10))
	o.Tick()
	o.Put(KeyWord, Recording)
	o.Run(1, 12*second)
	last := o.Log[len(o.Log)-second:]
	check.That(t, !anyDown(last) && !anyTX(last), "it goes on")
	alarmIs(o.Keyer, keyIsStuck)
}

// Before the head has said anything, and after that. It counts from the first time that it is up.
func TestDownAtPowerOn(t *testing.T) {
	for kind := range 3 {
		for contact := 1; contact <= 3; contact++ {
			check.Each(t, []int{kind, contact}, func(t *testing.T) {
				k := NewKeyer(t, paddle(25, kind))
				k.Write(guardAt, make([]byte, 0x20))
				k.Hold(contact, 500)
				k.Put(KeyWord, limits(10, 10))
				k.Hold(contact, 500)
				check.That(t, !anyDown(k.Log) && !anyTX(k.Log), "it sends")
				alarmIs(k, keyIsStuck)
				k.Hold(0, rest)
				alarmIs(k, fine)
				check.That(t, anyDown(k.Hold(contact, 50)), "it is dead")
			})
		}
	}
}

func TestDownAtPowerOnWithTheSettingOff(t *testing.T) {
	t.Parallel()
	k := NewKeyer(t, AtKey(25))
	k.Write(guardAt, make([]byte, 0x20))
	check.That(t, !anyDown(k.Hold(1, 500)), "it sends before it knows")
	k.Put(KeyWord, limits(0, 10))
	for _, tick := range k.Hold(1, 500)[6:] {
		check.That(t, tick.Down, "it is up")
	}
	alarmIs(k, fine)
}

func TestAnOlderHeadGetsNothingThatItCannotSwitchOff(t *testing.T) {
	t.Parallel()
	k := NewKeyer(t, AtKey(25))
	check.Equal(t, Runs(k.Hold(1, 100*second)), down(100*second-5))
	alarmIs(k, fine)
	k.Call("allowed", 0x12)
	k.PutByte(Sending, 1)
	k.Put(guardAt, 100*60*second)
	k.Hold(0, 10)
	alarmIs(k, fine)
	check.Equal(t, k.Call("allowed", 0x12), 0x12)
}

func TestOurRAMIsClearedAndLongEnough(t *testing.T) {
	t.Parallel()
	m := emu.New(t, emu.MainPatches()...)
	check.Equal(t, []int{m.Word(0x0800F244), m.Word(0x0800D32C)}, []int{guardAt + 0x20, guardAt + 0x20})
	check.That(t, emu.NewHead(t, emu.HeadPatches()...).Word(0x08011864) > toldAt+4 && toldAt+4 <= Playing+4, "it is too short")
}

// ---- both jacks ----

func TestTheOtherJackGoesOn(t *testing.T) {
	for _, kind := range []int{HandKey, Paddle} {
		check.Each(t, kind, func(t *testing.T) {
			k := unit(t, 5, 10, AtPaddle(20))
			k.Put(KeyTypeAt, kind)
			head := NewTeller(k.Machine, kind)
			run := func(ms, back, side int) []Tick {
				t.Helper()
				k.Close(back)
				for range ms {
					head.Tell(side)
					k.Tick()
				}
				return k.Log[len(k.Log)-ms:]
			}
			sends := func(log ...[]Tick) {
				t.Helper()
				runs := Runs(slices.Concat(log...))
				if kind == HandKey {
					check.Equal(t, runs, down(300))
				} else {
					check.Equal(t, runs[0], down(60)[0])
				}
			}
			run(300, 0, 0)
			run(6*second, 1, 0) // the back one is stuck
			alarmIs(k, keyIsStuck)
			sends(run(300, 1, 1), run(500, 1, 0))
			run(50, 0, 0)
			alarmIs(k, fine)
			run(6*second, 0, 1) // and now the one on the side
			alarmIs(k, keyIsStuck)
			check.That(t, !run(1, 0, 1)[0].Down, "it goes on")
			sends(run(300, 1, 1), run(500, 0, 1))
			run(200, 0, 0)
			alarmIs(k, fine)
			check.That(t, anyDown(run(60, 0, 1)), "it is dead")
		})
	}
}

// It looks open until the head has told about it. That is no reason to believe it.
func TestTheSideJackAtPowerOn(t *testing.T) {
	for _, kind := range []int{HandKey, Paddle} {
		check.Each(t, kind, func(t *testing.T) {
			k := unit(t, 10, 10, paddle(25, kind))
			k.Write(guardAt, make([]byte, 0x20))
			k.Hold(0, 300)
			head := NewTeller(k.Machine, kind)
			run := func(ms, closed int) []Tick {
				for range ms {
					head.Tell(closed)
					k.Tick()
				}
				return k.Log[len(k.Log)-ms:]
			}
			log := run(500, 1)
			check.That(t, !anyDown(log) && !anyTX(log), "it sends")
			alarmIs(k, keyIsStuck)
			run(60, 0)
			check.That(t, anyDown(run(60, 1)), "it is dead")
			alarmIs(k, fine)
		})
	}
}

// Then the side jack looks open.
func TestALostLinkIsNoRelease(t *testing.T) {
	t.Parallel()
	k := unit(t, 5, 10, AtKey(25))
	head := NewTeller(k.Machine, HandKey)
	run := func(ms, closed int) []Tick {
		for range ms {
			if closed >= 0 {
				head.Tell(closed)
			}
			k.Tick()
		}
		return k.Log[len(k.Log)-ms:]
	}
	run(200, 0)
	run(6*second, 1)
	run(180, -1)
	check.That(t, !anyDown(run(300, 1)), "it sends again")
	alarmIs(k, keyIsStuck)
}

func TestAFrameOnItsWayDoesNotChange(t *testing.T) {
	t.Parallel()
	k := unit(t, 5, 10, AtKey(25))
	k.Put(0x2000D74C, 1)
	k.Hold(1, 6*second)
	alarmIs(k, fine)
	k.Put(0x2000D74C, 0)
	k.Hold(1, 1)
	alarmIs(k, keyIsStuck)
}

func TestAMessagePlaysWhileTheKeyIsStuck(t *testing.T) {
	t.Parallel()
	s := NewShack(t, ShackView{Messages: map[int]Message{1: {Text: call}}})
	s.Ticks = true
	idle := func() bool { last := s.Log()[len(s.Log())-1]; return !last.Down && !last.TX }
	s.Run(2500) // its link sends less often than the real one
	check.Equal(t, s.Main.Word(0x2000DC14)>>4, 6<<3|3, "from the head's own code: 10 min and 10 s")
	s.Main.Close(1)
	s.Run(11 * second)
	alarmIs(s.Main, keyIsStuck)
	check.That(t, idle(), "it goes on")
	start := len(s.Log())
	s.Send(1)
	s.Run(9000)
	check.Equal(t, Decode(t, s.Log()[start:], 25), []string{call})
	s.Main.Close(0)
	s.Run(100)
	s.Send(1)
	s.Run(2000)
	s.Key(1, 30) // and a real touch still stops one
	s.Run(2000)
	check.That(t, idle() && s.Playing() == 0, "it goes on")
}
