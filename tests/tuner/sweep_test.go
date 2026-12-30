package tuner_test

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The SWR sweep: the main unit with an antenna.

const synthesizers = 4*64 + 1 // times that it moves: four settings of the tuner at each point, and back to the dial

// edgesOf has the ends of each band, in Hz.
var edgesOf = map[int][2]int{160: {1_800_000, 2_000_000}, 80: {3_500_000, 4_000_000}, 40: {7_000_000, 7_300_000}, 30: {10_100_000, 10_150_000},
	20: {14_000_000, 14_350_000}, 17: {18_068_000, 18_168_000}, 15: {21_000_000, 21_450_000}, 12: {24_890_000, 24_990_000}, 10: {28_000_000, 29_700_000}}

func resonantIn(band int, off float64) AntennaOf {
	return NewDipole(off*float64(edgesOf[band][0]+edgesOf[band][1])/2, DipoleView{})
}

func TestTheCurveIsThatOfTheAntenna(t *testing.T) {
	t.Parallel()
	for band, edges := range edgesOf {
		for _, c := range []struct {
			off, tolerance, most float64
		}{{1, 0, 0.04}, {0.985, 0, 0.04}, {1.03, 0.08, 0.13}} {
			check.Each(t, fmt.Sprint(band, " ", c.off), func(t *testing.T) {
				r, antenna, good := NewSweeper(t), resonantIn(band, c.off), 0
				back := r.Sweep(antenna, edges[0]+100, edges[1]-100, SweepView{Parts: emu.Parts{Tolerance: c.tolerance, Seed: 1}})
				for n, hz := range r.Points {
					if want := antenna.SWR(float64(hz)); want < 5 {
						good++
						check.Near(t, SWROf(back[n])/want, 1, c.most, "SWR %.2f at %d Hz", want, hz)
					}
				}
				check.That(t, good > 0 && r.Took < 900, "%d good points in %.0f ms", good, r.Took)
			})
		}
	}
}

// The frequency before it was far away, and the sensors fade slowly.
func TestTheFirstPointAndOneAfterAGapAreAsGoodAsTheRest(t *testing.T) {
	t.Parallel()
	quiet := emu.Usual
	quiet.Noise = 0
	for _, c := range []struct {
		band  int
		may   []int
		sharp []int
	}{{15, nil, []int{0, 63}}, {160, nil, []int{0, 63}}, {15, []int{0xFF, 0xFFFFF0, 0xFFFF}, []int{0, 63, 7, 28}}} {
		check.Each(t, fmt.Sprint(c.band, c.may), func(t *testing.T) {
			r, antenna := NewSweeper(t), resonantIn(c.band, 1)
			back := r.Sweep(antenna, edgesOf[c.band][0]+100, edgesOf[c.band][1]-100, SweepView{May: c.may, Plug: quiet})
			for _, n := range c.sharp {
				check.Near(t, SWROf(back[n])/antenna.SWR(float64(r.Points[n])), 1, 0.015, "point %d", n)
			}
		})
	}
}

// A magnetic loop. The points are 4.8 kHz apart, and its dip is not washed out.
func TestANarrowAntenna(t *testing.T) {
	t.Parallel()
	for _, wide := range []float64{12e3, 20e3, 60e3} {
		check.Each(t, wide, func(t *testing.T) {
			loop := AntennaOf(func(hz float64) complex128 { return complex(50, 50*0.707*7.15e6/wide*(hz/7.15e6-7.15e6/hz)) })
			r := NewSweeper(t)
			back := r.Sweep(loop, 7_000_100, 7_299_900, SweepView{})
			var want, now []float64
			for n, hz := range r.Points {
				want, now = append(want, -loop.SWR(float64(hz))), append(now, -SWROf(back[n]))
				if want[n] > -5 {
					check.Near(t, now[n]/want[n], 1, 0.1, "SWR %.2f at %d Hz", -want[n], hz)
				}
			}
			check.That(t, Most(want) > -1.3, "the dip has only %.2f", -Most(want))
			check.Near(t, float64(ArgMax(now)), float64(ArgMax(want)), 1, "the best point")
		})
	}
}

func TestItSendsWhereItMayAndNowhereElse(t *testing.T) {
	t.Parallel()
	r, may := NewSweeper(t), []int{0xFFF000, 0, 0xF}
	back := r.Sweep(NewDipole(14.1e6, DipoleView{}), 14_000_100, 14_349_900, SweepView{May: may})
	dial := r.Points[32]
	want, count := map[int]bool{dial: true}, 0
	for n, hz := range r.Points {
		if may[n/24]>>(n%24)&1 == 1 {
			want[hz] = true
			count++
			check.That(t, back[n] < NoReading, "no reading at %d Hz", hz)
		} else {
			check.Equal(t, back[n], NotSent, "%d Hz", hz)
		}
	}
	sent := map[int]bool{}
	for _, hop := range r.Hops {
		sent[hop.Hz] = true
	}
	check.Equal(t, sent, want, "where it has sent")
	check.Equal(t, len(r.Hops), 4*count+1, "the synthesizer")
	check.Equal(t, r.Hops[len(r.Hops)-1].Hz, dial, "the last one")
}

// 2 W, four settings, and all as it was in the end.
func TestThePowerAndTheRelays(t *testing.T) {
	t.Parallel()
	r := NewSweeper(t)
	r.Sweep(NewDipole(7.1e6, DipoleView{}), 7_000_100, 7_299_900, SweepView{})
	check.Between(t, r.Out(), 1.7, 2.6, "W")
	check.Near(t, r.Watts(), 5, 0.1, "what stock's control wants again")
	used := Map(r.Words, func(s emu.Sent) int { return s.Word })
	check.Equal(t, len(used), 6, "settings")
	check.Equal(t, []int{used[0], used[5]}, []int{OtherBits | TunerIsIn, OtherBits | 0x2345})
	four := slices.Clone(used[1:5])
	slices.Sort(four)
	check.Equal(t, len(slices.Compact(four)), 4, "different ones")
	check.That(t, r.Took < 800, "%.0f ms", r.Took)
}

func TestNoPowerAndNoAntenna(t *testing.T) {
	t.Parallel()
	r, none := NewSweeper(t), emu.Usual
	none.NoSupply = true
	check.Equal(t, r.Sweep(NewDipole(7.1e6, DipoleView{}), 7_000_100, 7_299_900, SweepView{Plug: none}), slices.Repeat([]int{NoReading}, 64))
	back := r.Sweep(func(float64) complex128 { return nothingThere }, 7_000_100, 7_299_900, SweepView{})
	check.That(t, slices.Min(back) > 215 && slices.Max(back) <= AllBack, "%v", back) // 20 and more
}

// noResult checks that the scope has its levels.
func noResult(r *Sweeper) {
	r.T.Helper()
	_, _, there := r.Result()
	check.That(r.T, !there, "there is a result")
}

// justTunes checks that TUNE is no sweep.
func justTunes(r *Sweeper) {
	r.T.Helper()
	r.Hops = nil
	r.Tune(14_100_000, 80+20i, UsualTune())
	check.Equal(r.T, len(r.Hops), 0, "the synthesizer")
	check.That(r.T, r.True < 1.2, "SWR %.2f", r.True)
}

// It is not cleared. A usual TUNE stays one, and the scope has its levels.
func TestMemoryAfterPowerOn(t *testing.T) {
	t.Parallel()
	for _, junk := range []byte{0, 0xFF, 0x5A} {
		check.Each(t, junk, func(t *testing.T) {
			r := NewSweeper(t)
			r.Write(0x20010000, bytes.Repeat([]byte{junk}, 0x1000))
			r.Write(Frame, make([]byte, 96))
			r.Call("every_frame")
			noResult(r)
			check.Equal(t, r.Word(ToHead+12), 0, "the answer")
			justTunes(r)
			r.Sweep(NewDipole(14.2e6, DipoleView{}), 14_000_100, 14_349_900, SweepView{})
		})
	}
}

// That takes 2 ms for each point, and the head asks in every frame.
func TestTheResultIsWorkedOutOnceAndNotBeforeTheSweep(t *testing.T) {
	t.Parallel()
	r := NewSweeper(t)
	r.Asks(AskNothing, 0)
	r.Asks(AskFrom, 140001)
	r.Asks(AskStep, 64<<16|555)
	r.Asks(AskArm, SweepNumber)
	r.Asks(AskResult, 0)
	noResult(r)
	first := r.Sweep(NewDipole(14.2e6, DipoleView{}), 14_000_100, 14_349_900, SweepView{})
	count := 0
	r.OnAll(0x08000000, 0x0803FFFF, func(int) { count++ })
	r.Asks(AskResult, 0)
	check.Between(t, count, 10, 5000, "instructions")
	_, again, there := r.Result()
	check.That(t, there, "the result is gone")
	check.Equal(t, again, first)
}

// Or the next TUNE would be a sweep. And a second TUNE with the same question is one, too.
func TestAClosedPageForgetsIt(t *testing.T) {
	t.Parallel()
	r := NewSweeper(t)
	r.Sweep(NewDipole(14.2e6, DipoleView{}), 14_000_100, 14_349_900, SweepView{})
	check.That(t, r.Asks(AskNothing, 0), "no answer") // the page is still open
	noResult(r)
	closes := func() { r.Put(Frame+AskedAt, 0); r.Call("every_frame") }
	first := func() { r.Asks(AskFrom, 140001) }
	for _, does := range [][]func(){{first, func() { r.Asks(AskStep, 64<<16|555) }, func() { r.Asks(AskArm, 9) }, closes}, {closes}, {first, closes}} {
		for _, do := range does {
			do()
		}
		noResult(r)
		justTunes(r)
	}
}

// Its function for the letters of the Version page, with the main unit as it is and with ours.
func TestStockDoesNothingWithOurQuestion(t *testing.T) {
	t.Parallel()
	for _, patches := range [][]string{{"main"}, emu.MainPatches()} {
		m := emu.New(t, patches...)
		for _, word := range []int{Kind, Kind | AskArm<<24 | 5} {
			m.Write(ToHead, make([]byte, 16))
			m.Put(0x2000BC7C, 0)
			m.Put(Frame+AskedAt, word)
			m.Call(0x0800B3A4)
			check.Equal(t, m.Read(ToHead, 16), make([]byte, 16), "the answer to %x", word)
			check.Equal(t, m.Byte(0x2000BC7C), 0)
		}
	}
}

func TestAnAnswerNeverChangesAFrameOnItsWay(t *testing.T) {
	t.Parallel()
	const answer, onItsWay = ToHead + 12, 0x2000D74C
	r := NewSweeper(t)
	r.Asks(AskNothing, 0)
	r.Put(answer, 65)
	r.Put(onItsWay, 1)
	check.That(t, !r.Asks(AskFrom, 5) && r.Word(answer) == 65, "the frame has changed")
	r.Put(onItsWay, 0)
	check.That(t, r.Asks(AskFrom, 5), "no answer")
	for _, other := range []int{0, 0x30000004, 0xB0000004} {
		r.Put(answer, 65)
		r.Put(Frame+AskedAt, other)
		r.Call("every_frame")
		check.Equal(t, r.Word(answer), 65, "the answer to %x", other)
	}
}
