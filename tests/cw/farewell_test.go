package cw

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// "Dit dit" when the radio is switched off, and the cut of the supply together with the picture: the main unit from the frame that switches it off
// until it has been switched on again for a while.

const (
	extraByte = 0x37
	ditDit    = 8
	together  = 0x80
	offBit    = 0x8000 // of the flags
	beepBit   = 8      // of the byte at 0x2B: stock's tunes
)

var withoutPower = Without("power-main")

// frameSent is one to the head, from this ms to that one.
type frameSent struct {
	from, to float64
	data     []byte
}

func (f frameSent) says() bool { return f.data[4]&4 != 0 } // that it is switched off

// farewell is what is heard and what happens, in ms.
type farewell struct {
	side, audible                  []float64 // the sidetone, and what is behind the amplifier
	answers, on, amplifierOff, cut float64
	saves                          int
	frames                         []frameSent
}

func (f *farewell) samples(ms float64) int { return int(48 * ms) }

// farewellView is how it is asked. Zero values: 20 WPM, 700 Hz, CW.
type farewellView struct {
	wpm, hz, mode int
	extra         int
	tunes         bool // stock's
	patches       Patches
	link          int // stock's own code sends the frames to the head
	later         int // ms
	more          int // passes of the main loop after it
}

const (
	noLink = iota
	linked
	stuck // it stops after 0.3 s
)

var said = func() func(t testing.TB, v farewellView) *farewell {
	type entry struct {
		once sync.Once
		is   *farewell
	}
	var lock sync.Mutex
	all := map[farewellView]*entry{}
	return func(t testing.TB, v farewellView) *farewell {
		t.Helper()
		check.NeedsStock(t)
		lock.Lock()
		e := all[v]
		if e == nil {
			e = &entry{}
			all[v] = e
		}
		lock.Unlock()
		e.once.Do(func() { e.is = sayFarewell(t, v) })
		check.That(t, e.is != nil, "%+v did not work in another test", v)
		return e.is
	}
}()

func orElse(v, usual int) int {
	if v == 0 {
		return usual
	}
	return v
}

func sayFarewell(t testing.TB, v farewellView) *farewell {
	t.Helper()
	f := &farewell{answers: -1, on: -1, amplifierOff: -1, cut: -1}
	var sending []frameSent // in samples
	before := func(p *phones) {
		if v.link == noLink {
			return
		}
		p.Original(0x0800E65C, 0x400) // at 115200 baud
		p.Skip(0x0800709C, 0x0801220C, 0x08012504, 0x08011C14, 0x08011C2C)
		isStuck := false
		p.Stub(0x08007020, func(r [4]int) int {
			isStuck = v.link == stuck && p.At > 0.3*Rate
			sending = append(sending, frameSent{from: float64(p.At), data: p.Read(r[0], r[1])})
			return 0
		})
		p.Stub(0x08012194, func(r [4]int) int {
			if len(sending) == 0 {
				return 0
			}
			last := &sending[len(sending)-1]
			if r[0] != 0x400264A0 || isStuck || float64(p.At)-last.from < 0x174*10*Rate/115200.0 {
				return 0
			}
			if last.to == 0 {
				last.to = float64(p.At)
			}
			return 1
		})
	}
	p := listen(t, earView{patches: v.patches, hz: orElse(v.hz, 700), mode: v.mode, before: before})
	c := p.Config
	c[AtSpeed] = byte(orElse(v.wpm, 20))
	c[0x2B] &^= beepBit
	if v.tunes {
		c[0x2B] |= beepBit
	}
	p.Passes(10)
	p.PassesOf(1, v.later)
	c.Bits(AtFlags, 0, offBit)
	c[extraByte] |= byte(v.extra)
	p.Skip(0x08005030) // saves the calibration
	began, waits := p.At, 0
	now := func() float64 { return float64(p.At-began) / 48 }
	first := func(at *float64) func() {
		return func() {
			if *at < 0 {
				*at = now()
			}
		}
	}
	isOff := func() bool { return p.Word(0x2000D7F4)&4 != 0 }
	p.Delays = func(ms int) {
		if waits++; ms != 100 {
			waits = 0
		}
		if f.on >= 0 || !isOff() {
			return
		}
		first(&f.answers)()
		if waits == 9 { // it waits for POWER, and there it is
			c.Bits(AtFlags, offBit, 0)
			c[extraByte] &^= ditDit | together
			f.on = now()
			p.Write(Frame, c)
			p.PutByte(0x2000D751, 1)
		}
	}
	p.BeforeMs = func() {
		if f.on < 0 && isOff() {
			first(&f.answers)()
		}
	}
	p.On(0x0800F1E8, func() { // stock asks if the tune is over, again and again: 1 ms each time
		over := 0
		if p.Word(0x2000D9D4) == 0 {
			over = 1
		}
		p.SetReg(emu.R0, over)
		p.Pause(1)
	})
	p.On(0x0800EA84, func() { f.saves++ })
	p.On(0x0800C4B6, first(&f.amplifierOff))
	p.On(0x0800C4C6, first(&f.cut))
	p.forget()
	p.Passes(60 + v.more)
	for _, row := range p.Log {
		f.audible = append(f.audible, row.Speaker...)
	}
	f.side = p.take().side
	for _, s := range sending {
		if s.to > float64(began) {
			f.frames = append(f.frames, frameSent{(s.from - float64(began)) / 48, (s.to - float64(began)) / 48, s.data})
		}
	}
	return f
}

func (f *farewell) beforeOn(x []float64) []float64 { return x[:f.samples(f.on)] }

func TestTwoDitsAtTheToneAndTheSpeedOfTheOperator(t *testing.T) {
	t.Parallel()
	for _, c := range []farewellView{{wpm: 5, hz: 600}, {wpm: 12, hz: 440}, {wpm: 20, hz: 700}, {wpm: 20, hz: 700, mode: USB}, {wpm: 35, hz: 850}, {wpm: 50, hz: 600}} {
		check.Each(t, fmt.Sprint(c.wpm, " ", c.mode), func(t *testing.T) {
			c.extra = ditDit
			f, dit := said(t, c), 48*1200/float64(c.wpm)
			both := parts(f.side)
			check.Equal(t, len(both), 2)
			for _, x := range both {
				check.Near(t, float64(len(x)), dit+576, 60) // sidetone-main lets it fade for 12 ms
			}
			sounds := Where(f.side, func(v float64) bool { return v != 0 })
			start, end := sounds[0], sounds[len(sounds)-1]+1
			check.Near(t, float64(end-len(both[1])-start), 4*dit, 100) // a dit and the space between two letters
			if c.wpm <= 35 {
				check.Near(t, Pitch(both[0]), float64(c.hz), 2)
			}
			over := float64(end) / 48
			check.Equal(t, f.saves, 1)
			check.That(t, start < 48*60, "it begins after %d ms", start/48)
			check.Between(t, f.answers, over+50, max(1200, over+250)) // it is over before the head switches off
		})
	}
}

func TestItIsAsLoudAsTheSidetone(t *testing.T) {
	t.Parallel()
	own := Peak(listen(t, earView{hz: 700}).dits(6).side)
	check.Near(t, Peak(said(t, farewellView{extra: ditDit}).side), own, 0.02*own)
}

func (f *farewell) times() []float64 {
	return []float64{f.answers, f.on, f.amplifierOff, f.cut, float64(f.saves)}
}

// Not for the other two choices, not from an older head, and never when it is switched on.
func TestOnlyWhenItIsAskedFor(t *testing.T) {
	t.Parallel()
	f := said(t, farewellView{extra: ditDit})
	check.That(t, Silent(f.side[f.samples(f.on):]) && !Silent(f.side), "it is heard when the radio is switched on, or not at all")
	check.That(t, Silent(said(t, farewellView{}).side), "it is heard without being asked for")
	check.That(t, Silent(said(t, farewellView{extra: ditDit, patches: withoutPower}).side), "an older main unit has it, too")
	ours, old := said(t, farewellView{tunes: true}), said(t, farewellView{tunes: true, patches: withoutPower}) // "Enable": stock's tunes, as in stock
	check.That(t, !Silent(ours.beforeOn(ours.side)) && !Silent(ours.side[ours.samples(ours.on):]), "there is no tune")
	check.That(t, slices.Equal(ours.side, old.side), "the tunes differ")
	check.Equal(t, ours.times(), old.times())
}

func TestTheOtherChoicesSwitchOffAsFastAsEver(t *testing.T) {
	t.Parallel()
	ours, old := said(t, farewellView{}), said(t, farewellView{patches: withoutPower})
	check.Equal(t, ours.times(), old.times())
	check.That(t, slices.Equal(ours.audible, old.audible), "the sound differs")
	check.Near(t, said(t, farewellView{extra: ditDit}).answers, ours.answers, 2)
}

// ---- the cut together with the picture ----

// saysSo is when the first whole frame with the answer is with the head.
func (f *farewell) saysSo(t *testing.T) float64 {
	t.Helper()
	n := slices.IndexFunc(f.frames, frameSent.says)
	check.That(t, n >= 0, "it never says so")
	return f.frames[n].to
}

func TestAFrameGoesToTheHeadEvery85Ms(t *testing.T) {
	t.Parallel()
	began := Map(said(t, farewellView{link: linked}).frames, func(f frameSent) float64 { return f.from })
	check.That(t, len(began) > 10, "only %d frames", len(began))
	for _, step := range Steps(began) {
		check.Near(t, step, 85, 2)
	}
}

// Wherever the frames are at that moment. One hears the band until then, and nothing after it.
func TestTheCutComesWithTheAnswer(t *testing.T) {
	t.Parallel()
	for later := 0; later < 88; later += 8 {
		check.Each(t, later, func(t *testing.T) {
			f := said(t, farewellView{extra: together, link: linked, later: later})
			check.Between(t, f.cut-f.saysSo(t), 0, 5)
			check.That(t, f.amplifierOff <= f.cut && f.cut < 220 && f.saves == 1, "the amplifier: %.0f, the supply: %.0f ms", f.amplifierOff, f.cut)
			cut := f.samples(f.cut)
			for n := 0; n < cut-960; n += 480 {
				check.That(t, !Silent(f.audible[n:n+480]), "silent after %d ms", n/48)
			}
			check.That(t, Silent(f.beforeOn(f.audible)[cut:]) && Silent(f.beforeOn(f.side)), "something is heard after the cut")
		})
	}
}

// And the band is silent as soon as they begin.
func TestTheDitsOrTheTuneAreOverBeforeTheCut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		wpm, length int
		tunes       bool
	}{{5, 1200, false}, {20, 300, false}, {20, 300, true}, {50, 120, false}} {
		for _, later := range []int{0, 30, 60} {
			check.Each(t, fmt.Sprint(c.wpm, " ", c.tunes, " ", later), func(t *testing.T) {
				v := farewellView{wpm: c.wpm, tunes: c.tunes, link: linked, later: later}
				if !c.tunes {
					v.extra = ditDit
				}
				whole := said(t, v)
				v.extra |= together
				f := said(t, v)
				sounds := Where(f.beforeOn(f.side), func(v float64) bool { return v != 0 })
				all := Count(f.beforeOn(whole.side), func(v float64) bool { return v != 0 })
				last := float64(sounds[len(sounds)-1]) / 48
				check.Near(t, last, float64(c.length+14), 16)
				check.Near(t, float64(len(sounds)), float64(all), 32, "samples")
				check.Between(t, f.cut-f.saysSo(t), 0, 5)
				check.Between(t, f.cut, last, last+160)
				check.That(t, Silent(f.beforeOn(f.audible)[960:]), "the band is heard")
			})
		}
	}
}

// The link is stuck. Then it is over after 0.3 s, and the head goes on by its own clock.
func TestWithoutAnAnswerOnItsWayTheCutComesAllTheSame(t *testing.T) {
	t.Parallel()
	f := said(t, farewellView{extra: together, link: stuck})
	check.Between(t, f.cut, 290, 420)
	check.That(t, !slices.ContainsFunc(f.frames, frameSent.says), "it said so")
}

// The answer and the cut after 1 s, the band silent at once.
func TestOtherPicturesAndOlderHeadsHaveStocksTiming(t *testing.T) {
	t.Parallel()
	for _, tunes := range []bool{false, true} {
		ours, old := said(t, farewellView{tunes: tunes}), said(t, farewellView{tunes: tunes, patches: withoutPower})
		check.Equal(t, ours.times(), old.times())
		check.That(t, slices.Equal(ours.audible, old.audible), "the sound differs")
		check.Between(t, ours.cut, 1000, 1030)
		check.That(t, Silent(ours.audible[960:Rate]), "the band is heard")
	}
}

// As after stock's way: the same sound, the same level.
func TestItCanBeSwitchedOnAgain(t *testing.T) {
	t.Parallel()
	var levels [2]float64
	for n, extra := range []int{0, together} {
		f := said(t, farewellView{extra: extra, link: linked, more: 100})
		after := f.audible[f.samples(f.on)+48*700:]
		levels[n] = math.Sqrt(Mono(after))
		check.That(t, len(after) > 4800 && !f.frames[len(f.frames)-1].says(), "%d samples, or it still says that it is off", len(after))
	}
	check.That(t, levels[0] > 0, "nothing is heard")
	check.Near(t, levels[1], levels[0], 0.1*levels[0])
}
