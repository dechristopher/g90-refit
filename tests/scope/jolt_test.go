package scope

import (
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Switching over jolts the receiver, and what fades slowly looks like a carrier where the receiver is tuned. In CW that is one pitch from the dial.

type slow struct {
	View
	still  bool    // the scope is at a place, as with VFO Scroll
	level  float64 // of the jolt, which fades to 1/e in so many ms. 1 is full scale
	fades  float64
	offset float64 // Hz from where the receiver is tuned to a station that comes after the transmission, or 0: none
	after  int     // ms from then on
	zoomed int     // the code of another span 150 ms after the transmission, or 0
}

// slowly receives noise, transmits for 0.3 s, and receives again. These are the pictures from then on.
func slowly(t *testing.T, c slow) (after []picture) {
	t.Helper()
	const hz, pitch = 14_030_000, 700
	c.Mode, c.Pitch = CW, pitch
	m, r, at, x := receiving(t, c.View, input-0x800, emu.MainPatches()...), emu.Rand(3), 0, make([]float64, 64)
	station := Tone(c.offset, 1e-4)
	dial := func() {
		m.Set(c.View)
		m.Put(Frame+AtFreq, hz)
		if c.still {
			m.PutByte(Frame+2, 128)
		}
	}
	for _, part := range []struct{ ms, transmit int }{{400, 0}, {300, 1}, {c.after, 0}} {
		dial()
		if c.still {
			bits := math.Float64bits(float64(hz - pitch*(1-part.transmit)))
			m.Call("tuned", int(bits&0xFFFFFFFF), int(bits>>32))
		}
		for range part.ms * 3 / 2 {
			since := float64(at)/48 - 700
			if c.zoomed != 0 && math.Abs(since-150) < .4 {
				c.Code = c.zoomed
				dial()
			}
			for n := range 32 {
				z := White(r, 3e-5)
				if part.transmit == 1 {
					z = 0.02
				} else if since >= 0 {
					z += complex(c.level, c.level/3) * complex(math.Exp(-(since+float64(n)/48)/c.fades), 0)
					if c.offset != 0 {
						z += station(at + n)
					}
				}
				x[2*n], x[2*n+1] = real(z), imag(z)
			}
			at += 32
			swapped := Converter(x...)
			m.Write(input-0x800, swapped)
			m.Write(input, swapped)
			m.PutByte(0x20005AE8, part.transmit)
			m.PutFloat(0x20004B58, 0.5*float64(part.transmit))
			m.Call(ISR)
			if m.Byte(DrawNow) == 0 {
				continue
			}
			m.Call(DrawIt)
			if p := (picture{float64(at)/48 - 700, m.Picture()}); p.ms > 0 {
				after = append(after, p)
			}
		}
	}
	return after
}

// around is the strongest pixel within some of where the receiver is tuned.
func around(p picture, code, hz, wide int) int {
	c := int(pixelOf(hz, code))
	return slices.Max(p.levels[max(c-wide, 0):min(c+wide+1, 160)])
}

func TestASlowJoltIsNotDrawn(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 41, 45, 48, 52, 55} {
		for _, still := range []bool{false, true} {
			for _, fades := range []float64{40, 100} {
				check.Each(t, name(code, still, fades), func(t *testing.T) {
					c := slow{View: View{Code: code, Ave: 1}, still: still, fades: fades, after: 700}
					quiet := slowly(t, c)
					c.level = 0.03
					jolted := slowly(t, c)
					check.That(t, len(quiet) == len(jolted) && len(quiet) > 12, "%d and %d pictures", len(quiet), len(jolted))
					for n, p := range jolted { // the same noise, which has pixels of up to 10 or so, and next to the strip there may be a little more of it
						for x, level := range p.levels {
							check.That(t, level <= max(quiet[n].levels[x], 6)+3, "pixel %d, %.0f ms after it: %d, and %d without a jolt", x, p.ms, level, quiet[n].levels[x])
						}
					}
				})
			}
		}
	}
}

// For a second the strip shows what was there before, but not for longer, and not in a span that had no picture before.
func TestTheStripIsLiveAgainAfterASecond(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 45, 52} {
		for _, still := range []bool{false, true} {
			check.Each(t, name(code, still), func(t *testing.T) {
				for _, zoomed := range []int{0, 48} {
					after := slowly(t, slow{View: View{Code: code, Ave: 1}, still: still, fades: 1, offset: 25, after: 1500, zoomed: zoomed})
					first, shown := math.Inf(1), code
					if zoomed != 0 {
						shown = zoomed
					}
					for _, p := range after {
						if around(p, shown, -675, 3) >= 20+slices.Min(p.levels) && around(p, shown, -675, 3) == slices.Max(p.levels) {
							first = min(first, p.ms)
						}
					}
					if zoomed != 0 {
						check.Between(t, first, 150, 500, "zoomed, ms until it is there")
					} else {
						check.Between(t, first, 1050, 1250, "ms until it is there")
					}
				}
			})
		}
	}
}
