package knobs

import (
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Fast Dial: spun quickly, the dial goes further with each click. Off, it is stock's.

const (
	fastOff = iota
	fastLow
	fastMedium
	fastHigh

	moreAt  = Settings + 0x59
	stepAt  = Settings + 0x34
	ticksAt = 0x200055D4 // the firmware's ms
)

type spinner struct {
	*Desk
	ms int
}

type spinView struct {
	strength, step, hz int
	stock              bool
}

func newSpinner(t *testing.T, v spinView) *spinner {
	t.Helper()
	var d *spinner
	if v.stock {
		d = &spinner{NewDesk(t, "head"), 5000}
	} else {
		d = &spinner{NewDesk(t), 5000}
		d.PutByte(moreAt, v.strength)
	}
	if v.hz == 0 {
		v.hz = 14_100_000
	}
	d.PutByte(stepAt, v.step)
	d.PutByte(Settings+0x36, 0)
	d.Put(Settings+AtFreq, v.hz)
	d.Put(flagsAt, d.Word(flagsAt)&^0x42)
	return d
}

func newFast(t *testing.T, strength int) *spinner { return newSpinner(t, spinView{strength: strength}) }

// look is the main loop, once, with the dial turned before it by so many clicks.
func (d *spinner) look(clicks int) {
	d.T.Helper()
	d.Put(ticksAt, d.ms)
	if clicks != 0 {
		d.Head.Turn(emu.Dial, clicks)
	}
	d.Call(0x0800D2B8)
}

// spin is so many clicks a second for this long, with a main loop that looks after every so many ms. It returns the change in Hz.
func (d *spinner) spin(rate, ms, every int) int {
	d.T.Helper()
	before, done := d.Freq(), 0
	for i := 1; i <= ms/every; i++ {
		d.ms += every
		n := rate*every*i/1000 - done
		done += n
		d.look(n)
	}
	return d.Freq() - before
}

func (d *spinner) rest() { d.ms += 400 }

func TestTheFasterTheFurther(t *testing.T) {
	t.Parallel()
	for strength, times := range [][3]float64{{1, 1, 1}, {1.75, 3.25, 4}, {2.5, 5.5, 8}, {4, 10, 16}} {
		for _, every := range []int{5, 20, 45} { // 45: while the screen is drawn
			check.Each(t, named(strength, every), func(t *testing.T) {
				d := newFast(t, strength)
				for i, rate := range []int{30, 60, 150} {
					d.rest()
					d.spin(rate, 540, every)
					within := 0.09
					if times[i] == 16 {
						within = 0.03
					}
					check.Near(t, float64(d.spin(rate, 990, every))/(9.9*float64(rate)), times[i], within*times[i], rate)
				}
			})
		}
	}
}

func TestSlowTurningIsExact(t *testing.T) {
	// Up to 12 clicks a second, and a few clicks in a quick go.
	t.Parallel()
	for _, strength := range []int{fastLow, fastMedium, fastHigh} {
		check.Each(t, strength, func(t *testing.T) {
			d, r := newFast(t, strength), emu.Rand(strength)
			for _, rate := range []int{1, 4, 8, 12} {
				at := d.Freq()
				check.Equal(t, d.spin(rate, 3000, 10), 30*rate)
				check.Equal(t, d.spin(-rate, 3000, 10), -30*rate)
				check.Equal(t, d.Freq(), at)
			}
			for range 40 {
				n := []int{-2, -1, 1, 2}[r.IntN(4)]
				d.ms += 200 + r.IntN(700)
				before := d.Freq()
				d.look(n)
				check.Equal(t, d.Freq()-before, 10*n)
			}
		})
	}
}

func TestTurningBackStartsSlowlyAgain(t *testing.T) {
	t.Parallel()
	d := newFast(t, fastHigh)
	d.spin(100, 600, 10)
	at := d.Freq()
	d.look(-1)
	check.Equal(t, d.Freq(), at-10)
	d.ms += 10
	d.look(-1)
	check.Equal(t, d.Freq(), at-20)
	hz := d.spin(-100, 600, 10)
	check.That(t, hz < -5000, "then it goes only %d Hz", hz)
}

func TestItGoesAsFarOneWayAsTheOther(t *testing.T) {
	t.Parallel()
	d := newFast(t, fastMedium)
	up := d.spin(70, 1000, 10)
	d.rest()
	check.That(t, up > 2500, "only %d Hz", up)
	check.Equal(t, d.spin(-70, 1000, 10), -up)
}

func TestWholeStepsAndNeverMoreThan10kHzAClick(t *testing.T) {
	t.Parallel()
	for step, most := range []int{16, 16, 10, 1, 1, 1} {
		size, times := []int{10, 100, 1000, 10_000, 100_000, 1_000_000}[step], 40
		if step == 5 {
			times = 12
		}
		check.Each(t, step, func(t *testing.T) {
			d := newSpinner(t, spinView{strength: fastHigh, step: step, hz: 14_123_450})
			for _, way := range []int{1, -1} {
				d.rest()
				last := 0
				for range times {
					last = way * d.spin(way*100, 10, 10)
					check.That(t, last%size == 0 && last > 0 && last <= most*size, "%d Hz in a step of %d", last, size)
				}
				check.Equal(t, last, most*size)
			}
			check.Equal(t, d.Freq()%size, 14_123_450%size)
		})
	}
}

func TestOffIsStockAndSoIsEverythingElseTheDialDoes(t *testing.T) {
	t.Parallel()
	r := emu.Rand(3)
	turns := make([][2]int, 80)
	for n := range turns {
		turns[n] = [2]int{[]int{1, 1, 2, 5, -1, -3}[r.IntN(6)], []int{5, 10, 45, 300}[r.IntN(4)]}
	}
	var seen [][]int
	for _, stock := range []bool{true, false} {
		d, log := newSpinner(t, spinView{stock: stock}), []int{}
		for _, c := range turns {
			d.ms += c[1]
			d.look(c[0])
			log = append(log, d.Freq())
		}
		seen = append(seen, log)
	}
	check.Equal(t, seen[1], seen[0])
	slices.Sort(seen[0])
	different := len(slices.Compact(seen[0]))
	check.That(t, different > 30, "only %d frequencies", different)

	d := newFast(t, fastHigh)
	d.Hold(KeyDial)
	at := d.Freq()
	for range 10 {
		d.ms += 10
		d.look(1)
	}
	check.Equal(t, []int{d.RIT(), d.Freq()}, []int{10, at})
}

func TestAMemoryIsNotSkipped(t *testing.T) {
	t.Parallel()
	d := newFast(t, fastHigh)
	d.Put(flagsAt, d.Word(flagsAt)|0x40)
	for _, n := range []int{1, 1, 1, 3, 3, 3, 5, -5, 9, 9} {
		check.Equal(t, d.Call("faster", n), n)
	}
}

func TestEveryNumberOfClicksAndEveryPause(t *testing.T) {
	// The arithmetic itself, for clicks and pauses that no hand makes.
	t.Parallel()
	d, r := newFast(t, fastHigh), emu.Rand(1)
	ms := uint32(0xFFFFF000) // the counter runs over
	for range 600 {
		n := []int{-400, -30, -2, -1, 1, 2, 30, 400}[r.IntN(8)]
		ms += []uint32{0, 1, 9, 60, 127, 128, 129, 5000}[r.IntN(8)]
		d.Put(ticksAt, int(ms))
		times := float64(d.Call("faster", n)) / float64(n)
		check.Between(t, times, 1, 16.01, n)
		check.Equal(t, d.Call("faster", 0), 0)
	}
}

func TestTheZoomAndTheSettingsBesideItLeaveEachOtherAlone(t *testing.T) {
	// They share a word. What is sent of it is only the zoom, and in its other bits what keyer-head has always sent there.
	t.Parallel()
	d, sent := NewDesk(t), [][]byte{}
	d.PutByte(0x20007601, 1, 0)
	d.Skip(0x0800E674, 0x080137FC, 0x08005324, 0x08005308)
	d.Stub(0x080137D8, func(r [4]int) int { sent = append(sent, d.Read(r[0]+0x58, 4)); return 0 })
	span := func(clicks int) func() { return func() { d.Call("span_knob", clicks) } }
	hold := func() { d.Hold(KeyPre) }
	var before [][]byte
	for _, more := range []int{0, 0x1F} { // High, and a license that does not exist: every bit
		before, sent = sent, nil
		d.PutByte(zoomAt, 0, more)
		for _, c := range []struct {
			code int
			act  func()
		}{{47, span(7)}, {0, span(-40)}, {52, span(12)}, {0, hold}, {52, hold}} {
			c.act()
			check.Equal(t, d.Read(zoomAt, 4), []byte{byte(c.code), byte(more), 0, 0})
			d.Put(0x200075FC, 0)
			d.Call(0x0800F914)
		}
	}
	check.Equal(t, sent, before)
	check.Equal(t, []int{len(sent), int(sent[0][0] & 63)}, []int{5, 47})
}
