package transmitter

import (
	"math"
	"math/cmplx"
	"slices"
	"sync"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The edges of CW: a key held down for so many passes of the main loop, and what the converter for the transmitter gets.

const ramp = 288 // samples, 6 ms

var withoutClean = sync.OnceValue(func() Patches { return Without("clean-main") })

// speed is how many passes a dit takes, and the QSK time in units of 0.1 s.
type speed struct{ dit, qsk int }

var speeds = []speed{{2, 1}, {6, 1}, {6, 0}, {12, 5}}

type keyedBy struct {
	patches Patches
	speed
}

var levels sync.Map

// levelsOf are the last eight of 16 dits, without what the power control does to them.
func levelsOf(t *testing.T, patches Patches, v speed) [][]float64 {
	t.Helper()
	check.NeedsStock(t)
	get, _ := levels.LoadOrStore(keyedBy{patches, v}, sync.OnceValue(func() (out [][]float64) {
		r := Receiver(t, RadioView{Patches: patches, Mode: CW, Freq: 14_025_000})
		r.Config[AtQSK] = byte(v.qsk)
		r.Passes(2)
		r.PutHalf(0x200016A2, 0, 0, 3700) // no power comes back, so the control soon stays at its maximum
		r.Clear()
		for range 16 {
			r.Close(0xFF)
			r.Passes(v.dit)
			r.Close(0)
			r.Passes(v.dit)
		}
		r.Passes(60)
		var now []float64
		for _, row := range r.Log {
			for _, z := range row.Sent {
				if level := cmplx.Abs(z) / math.Pow(10, row.Gain/20); row.Transmitting && level >= 1e-5 {
					now = append(now, level)
				} else if now != nil {
					out, now = append(out, now), nil
				}
			}
		}
		return out
	}))
	all := get.(func() [][]float64)()
	check.Equal(t, len(all), 16)
	return all[8:]
}

func backwards(x []float64) []float64 { x = slices.Clone(x); slices.Reverse(x); return x }

// from is the first sample that is above this.
func from(x []float64, level float64) int {
	return slices.IndexFunc(x, func(v float64) bool { return v > level })
}

func TestTheCurve(t *testing.T) {
	for _, v := range speeds {
		check.Each(t, v, func(t *testing.T) {
			curve := make([]float64, 2*ramp)
			for n := range curve {
				p := min(float64(n+1)/ramp, 1)
				curve[n] = p * p * p * (p*(6*p-15) + 10)
			}
			top := Most(Map(levelsOf(t, Stock, v), Most))
			for _, one := range levelsOf(t, refit, v) {
				check.Near(t, Most(one), top, 1e-5*top)
				one = Loud(one, 1/top)
				for _, edge := range [][]float64{one, backwards(one)} { // up, and down in the same way
					half := from(edge, 0.5001)
					check.Between(t, half, 141, 144, "all of it is there: the receiver is not back before the end")
					best := math.Inf(1)
					for n := max(140-half, 0); n < 150-half; n++ {
						best = min(best, Farthest(edge[:270], curve[n:n+270]))
					}
					check.That(t, best < 1e-3, "it is another curve, by %g", best)
				}
				check.That(t, Peak(Steps(one)) < 1.875/ramp*1.01, "it is steeper: %g", Peak(Steps(one)))
			}
		})
	}
}

func TestElementsAreAsLongAsBefore(t *testing.T) {
	for _, v := range speeds {
		check.Each(t, v, func(t *testing.T) {
			long := func(patches Patches) []float64 {
				return Map(levelsOf(t, patches, v), func(one []float64) float64 {
					half := Most(one) / 2
					return float64(len(one)-1-from(backwards(one), half)-from(one, half)) / 48
				})
			}
			check.That(t, Farthest(long(refit), long(withoutClean())) < 0.1, "%v ms, not %v", long(refit), long(withoutClean()))
			if v.qsk != 0 { // without QSK the straight key's debounce takes a little off
				check.That(t, Farthest(long(refit), long(Stock)) < 0.1, "%v ms, and stock has %v", long(refit), long(Stock))
			}
			fast := func(patches Patches) []float64 {
				return Map(levelsOf(t, patches, v), func(one []float64) float64 {
					return float64(from(one, 0.9*Most(one))-from(one, 0.1*Most(one))) / 48
				})
			}
			check.That(t, Most(fast(refit)) < Least(fast(Stock)), "the edges take %v ms, stock's %v", fast(refit), fast(Stock))
		})
	}
}

func TestWhatIsBesideTheCarrier(t *testing.T) {
	for _, dit := range []int{2, 6} {
		check.Each(t, dit, func(t *testing.T) {
			parts := [][2]float64{{200, 500}, {500, 1000}, {1000, 2000}, {2000, 5000}}
			beside := func(patches Patches) (dB []float64) {
				var one []float64
				for _, d := range levelsOf(t, patches, speed{dit, 1}) {
					one = append(one, d...)
					one = append(one, make([]float64, 960*dit-len(d))...)
				}
				all := Real(slices.Repeat(one, 4))
				spectrum := SpectrumOf(all, Blackman(len(all)))
				for _, part := range parts {
					dB = append(dB, spectrum.Share(func(hz float64) bool { return hz >= part[0] && hz < part[1] }))
				}
				return dB
			}
			ours, stock := beside(refit), beside(Stock)
			for n, least := range []float64{0, 18, 28, 28} {
				check.That(t, stock[n]-ours[n] > least, "%v Hz away it is %.1f dB, and stock %.1f", parts[n], ours[n], stock[n])
			}
		})
	}
}

func TestOnlyOneRegisterChanges(t *testing.T) {
	t.Parallel()
	m := emu.New(t, emu.MainPatches()...)
	for _, p := range []float64{0, 1. / 288, 0.25, 0.5, 0.75, 287. / 288, 1} {
		for _, flags := range []int{0, 0xF0000000, 0x80000000, 0x20000000} {
			want := make([]float64, 32)
			for n := range want {
				want[n] = float64(n) + 0.5
			}
			want[15] = p
			for n, v := range want {
				m.SetS(n, v)
			}
			m.SetReg(emu.APSR, flags)
			m.Call("edge")
			want[14] = 0.75 * p * p * p * (p*(6*p-15) + 10)
			for n, v := range want {
				check.Near(t, m.S(n), v, 1e-6, "s%d for %g", n, p)
			}
			check.Equal(t, m.Reg(emu.APSR)&0xF0000000, flags)
		}
	}
}
