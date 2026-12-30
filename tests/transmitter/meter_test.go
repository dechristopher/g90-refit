package transmitter

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The SWR on the screen: what the sensors show with a real mismatch, and what the radio makes of it.

const (
	sensorsAt = 0x200016A0
	stocksSWR = 0x2000D694
	meterAt   = 0x2000EFF0 // our memory for it
)

// meter is a main unit with two diodes.
type meter struct {
	*emu.Machine
	noise  float64
	random *rand.Rand
}

func newMeter(t *testing.T, patches ...string) *meter {
	t.Helper()
	if len(patches) == 0 {
		patches = emu.MainPatches()
	}
	m := &meter{emu.New(t, patches...), 0.7, emu.Rand(1)}
	m.Skip(0x08012504, 0x08011C14, 0x08011C2C, 0x08007020, 0x0800709C) // pins, sums, the link
	m.PutFloat(stocksSWR, 1)
	return m
}

// send is the converter while it transmits, with the diodes as they were measured.
func (m *meter) send(watts, swr float64, ms int) *meter {
	m.T.Helper()
	forward := 0.8 * math.Sqrt(watts/5) // V on the line: 0.62 V from the sensor at 5 W, as in the logs
	volts := []float64{0, 0}
	if watts != 0 {
		volts = []float64{emu.Diode(forward), emu.Diode(emu.ReflectedGain * (swr - 1) / (swr + 1) * forward)}
	}
	for range ms {
		steps := Map(volts, func(v float64) int {
			return int(min(4095, max(0, math.Round(v*1241+3.5+m.noise*m.random.NormFloat64()))))
		})
		m.PutHalf(sensorsAt, 1800, steps[0], steps[1])
		m.Call(0x0800E31C)
	}
	return m
}

// shown is what the head gets, as it turns it into a number.
func (m *meter) shown() float64 {
	m.T.Helper()
	m.Put(0x2000D74C, 0)
	m.Call(0x0800E65C)
	return 1 + float64(m.Byte(Reply+2))/14.66
}

func (m *meter) shows(swr, within float64, what ...any) {
	m.T.Helper()
	check.Near(m.T, m.shown(), swr, within, what...)
}

func TestTheSWRIsRight(t *testing.T) {
	// From where the sensor begins to see something.
	for watts, blind := range map[float64]float64{1: 2, 5: 1.45, 10: 1.35, 20: 1.25} {
		check.Each(t, watts, func(t *testing.T) {
			m := newMeter(t)
			for _, swr := range []float64{1.5, 1.7, 2, 2.5, 3, 4} {
				if m.send(watts, swr, 200); swr >= blind+0.1 {
					m.shows(swr, 0.07*swr)
				}
			}
			for _, swr := range []float64{1, 1.1} {
				check.That(t, m.send(watts, swr, 200).shown() < 1.15, "%g is shown for %g", m.shown(), swr)
			}
		})
	}
}

func TestStockShowsMuchLess(t *testing.T) {
	t.Parallel()
	stock, ours := newMeter(t, "main"), newMeter(t)
	for _, c := range [][2]float64{{1.5, 1.1}, {2, 1.45}, {3, 2.3}} {
		check.That(t, stock.send(5, c[0], 200).shown() < c[1], "stock shows %g for %g", stock.shown(), c[0])
		ours.send(5, c[0], 200).shows(c[0], 0.12)
	}
}

func TestTheProtectionStillHasStocksNumber(t *testing.T) {
	t.Parallel()
	stock, ours := newMeter(t, "main"), newMeter(t)
	for _, c := range [][2]float64{{5, 1}, {5, 2}, {20, 1.4}, {20, 3}, {0, 1}, {10, 6}} {
		check.Equal(t, ours.send(c[0], c[1], 30).Float(stocksSWR), stock.send(c[0], c[1], 30).Float(stocksSWR), c)
	}
	check.Equal(t, ours.Read(0x2000D690, 0x44), stock.Read(0x2000D690, 0x44))
}

func TestItStaysBetweenTheElementsAndGoesAfterHalfASecond(t *testing.T) {
	t.Parallel()
	m := newMeter(t)
	for range 12 {
		m.send(5, 2, 50).send(0, 1, 50)
	}
	m.shows(2, 0.2)
	m.send(0, 1, 400).shows(2, 0.2)
	m.send(0, 1, 120).shows(1, 0)
}

func TestMemoryAfterPowerOn(t *testing.T) {
	t.Parallel()
	numbers := func(a, b float64, c, d int) []byte { return slices.Concat(emu.Floats(a, b), emu.Words(c, d)) }
	for n, junk := range [][]byte{slices.Repeat([]byte{0xFF}, 16), slices.Repeat([]byte{0x5A}, 16), make([]byte, 16), numbers(1.7, -3, 7, 2000),
		numbers(3, 1e20, 0, 0), numbers(7, 1.5, 0, 3001), numbers(7, 1.5, 0, 0xFFFF)} {
		m := newMeter(t)
		m.Write(meterAt, junk)
		m.send(0, 1, 1).shows(1, 0, n)
		m.send(5, 2.5, 200).shows(2.5, 0.15, n)
	}
}

func TestNothingComesBackFromNothing(t *testing.T) {
	t.Parallel()
	m := newMeter(t)
	m.noise = 0
	m.send(5, 1e6, 300).shows(4, 0.01) // the head's scale ends there
	check.That(t, m.send(0.2, 3, 300).shown() < 4.01, "%g", m.shown())
}

// tuned is the end of tuning, with this result.
func (m *meter) tuned(swr float64) *meter {
	m.T.Helper()
	m.SetS(0, swr)
	m.Call("show_swr")
	return m
}

func TestAfterTuningItIsWhatTheTunerSays(t *testing.T) {
	// While the power fades, and for 3 s. The sensors would show 1.0 for most of these.
	for _, swr := range []float64{1, 1.06, 1.33, 2.4, 3.7, 19} {
		check.Each(t, swr, func(t *testing.T) {
			m := newMeter(t).send(5, 1, 200).tuned(swr).send(5, 1, 60).send(0, 1, 30)
			for range 4 {
				m.shows(min(swr, 4), 0.036)
				m.send(0, 1, 700)
			}
			m.send(0, 1, 200).shows(1, 0)
		})
	}
}

func TestWhatIsSentNextCounts(t *testing.T) {
	t.Parallel()
	m := newMeter(t).send(5, 1, 200).tuned(1.2).send(5, 1, 40).send(0, 1, 200)
	m.shows(1.2, 0.04)
	m.send(5, 2.5, 200).shows(2.5, 0.15)
	m.send(0, 1, 100).shows(2.5, 0.15) // and not the tuner's again
}
