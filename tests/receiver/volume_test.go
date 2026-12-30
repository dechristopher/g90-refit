package receiver

import (
	"math"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// Volume: even steps down to a whisper.

var off = math.Inf(-1)

// volumes are what the head stores for each step, from off to full.
func volumes(t *testing.T) []int {
	t.Helper()
	d := NewKnob(t)
	d.Volume(-60)
	seen := []int{d.VolumeWord() & VolumeBits}
	for range VolumeSteps {
		d.Volume(1)
		seen = append(seen, d.VolumeWord()&VolumeBits)
	}
	d.Volume(1)
	check.Equal(t, d.VolumeWord()&VolumeBits, seen[VolumeSteps], "that was the last one")
	return seen
}

// levelOf is what a step should be, in dB.
func levelOf(step int) float64 {
	if step == 0 {
		return off
	}
	return 28 - 1.5*float64(VolumeSteps-step)
}

func isLevel(t *testing.T, got, want, within float64, what ...any) {
	t.Helper()
	if want == off {
		check.Equal(t, got, off, what...)
		return
	}
	check.Near(t, got, want, within, what...)
}

func TestStepsAreEvenFromAWhisperToStocksLoudest(t *testing.T) {
	t.Parallel()
	m := NewMain(t)
	for n, w := range volumes(t) {
		m.SetVolume(w, CW)
		isLevel(t, m.Run(Changed), levelOf(n), 0.01, n)
	}
	check.Near(t, levelOf(1), -29, 0.01) // 23 dB below the quietest step of the stock radio

	stock := NewMain(t, "main")
	for w := range 29 {
		stock.SetVolume(w, CW)
		want := float64(w - 7)
		switch {
		case w == 0:
			want = off
		case w > 21:
			want = float64(2*w - 28)
		}
		check.Equal(t, stock.Run(Changed), want, w)
	}
}

func TestTheVolumeIsRightWhereverItIsSet(t *testing.T) {
	t.Parallel()
	for name, place := range map[string]Place{"changed": Changed, "started": Started, "back from transmitting": BackFromTX, "tuned": Tuned} {
		check.Each(t, name, func(t *testing.T) {
			m := NewMain(t)
			for n, w := range volumes(t) {
				m.SetVolume(w, CW)
				isLevel(t, m.Run(place), levelOf(n), 0.01, n)
			}
		})
	}
}

func TestAChangeIsNeverLouderThanBeforeAndAfter(t *testing.T) {
	t.Parallel()
	steps, m := volumes(t), NewMain(t)
	m.SetVolume(steps[1], CW)
	m.Run(Started)
	for _, n := range []int{2, 1, 0, 1, 16, 17, 16, 39, 1, 39, 38, 0, 39, 0, 1, 20, 1} {
		before := m.Level()
		m.SetVolume(steps[n], CW)
		for _, place := range []Place{Changed, BackFromTX, Tuned} {
			m.Run(place)
			check.That(t, m.Loudest <= max(before, m.Level())+0.01, "step %d is %g on the way from %g to %g", n, m.Loudest, before, m.Level())
		}
	}
}

func TestTheVolumeIsOnlySetWhenItChanges(t *testing.T) {
	t.Parallel()
	steps, m := volumes(t), NewMain(t)
	writes := func(place Place, want int) {
		t.Helper()
		m.Run(place)
		check.Equal(t, m.Writes, want)
	}
	for _, n := range []int{3, 4, 30, 31} { // 3 and 4, and 30 and 31, only differ in the cut
		m.SetVolume(steps[n], CW)
		writes(Changed, 1)
		writes(Changed, 0)
		m.SetVolume(steps[n]|0x0A200A00, CW) // microphone gain, averaging and QSK time are in the same word
		writes(Changed, 0)
		for _, place := range []Place{BackFromTX, Tuned} {
			writes(place, 1)
			writes(Changed, 0)
		}
	}
	m.SetVolume(steps[31]|0x0A200A00, LData)
	writes(Changed, 1)
	check.Equal(t, m.Level(), 16)
	writes(Changed, 0)
}

func TestAuxOutDoesNotDependOnTheVolume(t *testing.T) {
	// In the data modes it is fed by the same converter channel, so the audio itself has to stay as it is.
	t.Parallel()
	for _, mode := range []int{LData, UData} {
		check.Each(t, mode, func(t *testing.T) {
			steps, m := volumes(t), NewMain(t)
			m.Config[0x53] |= 0xA0 // AUX OUT volume
			check.Equal(t, m.Amplifier(AuxOut), off)
			for _, n := range []int{1, 5, 16, 20, 30, 39, 0} {
				m.SetVolume(steps[n], mode)
				for _, place := range Places {
					m.Run(place)
					want := 17.0
					if place == Started {
						want = off
					}
					check.Equal(t, []float64{m.Audio, m.Amplifier(AuxOut)}, []float64{1, want}, n, place)
				}
				want := levelOf(n)
				if n > 0 && n < 17 {
					want = -6
				}
				isLevel(t, m.Level(), want, 1.51, n)
			}
		})
	}
}

func TestTheKnobOnTheHeadMovesTheSpeakerLevelOnTheMainUnit(t *testing.T) {
	// Both units: everything the head has in its settings, after every click, into the main unit's own main loop.
	t.Parallel()
	d, m := NewKnob(t), NewMain(t)
	d.Volume(-60)
	click := func(by, step int) {
		t.Helper()
		d.Volume(by)
		m.Config = d.Config()
		isLevel(t, m.Run(Changed), levelOf(step), 0.01, step)
		check.That(t, by == 0 || len(m.Been) == 1, "the volume is set in %d places", len(m.Been))
	}
	click(0, 0)
	for step := 1; step <= VolumeSteps; step++ {
		click(1, step)
	}
	for step := VolumeSteps - 1; step >= 0; step-- {
		click(-1, step)
	}
}

func TestTheCutReachesTheSpeakerButNotTheSidetone(t *testing.T) {
	t.Parallel()
	steps, stock, ours := volumes(t), NewMain(t, "main"), NewMain(t)
	side, loud := stock.Samples(60)
	check.That(t, Spread(loud) > 1e-4 && Silent(side), "stock: %g, %g", Spread(loud), Peak(side))
	for _, n := range []int{1, 10, 16, 17, 18, 39} {
		ours.SetVolume(steps[n], CW)
		ours.Run(Changed)
		cut := math.Pow(10, (ours.Level()-ours.Amplifier(Speaker))/20)
		_, now := ours.Samples(60)
		for i := range now {
			check.Near(t, now[i], loud[i]*cut, 2e-8+1e-5*math.Abs(loud[i]*cut), "step %d", n)
		}
		check.Equal(t, cut < 0.1, n == 1, n)
	}
}

func TestTheSidetoneIsAsLoudAsInStockAtAnyVolume(t *testing.T) {
	// Its amplifier for every CW volume, and what the converter gets while the paddle is held.
	t.Parallel()
	steps := volumes(t)
	both := []*Main{NewMain(t, "main"), NewMain(t)}
	for _, cw := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 10} {
		want := float64(2*cw - 7)
		if cw == 0 {
			want = off
		}
		for _, n := range []int{0, 1, 17, 39} {
			for _, m := range both {
				m.SetCWVolume(cw)
				m.SetVolume(steps[n], CW)
				for _, place := range []Place{Changed, BackFromTX} {
					m.Run(place)
				}
				check.Equal(t, m.Amplifier(Sidetone), want, "CW volume %d, step %d", cw, n)
			}
		}
	}
	for _, n := range []int{0, 1, 39} {
		var heard [][]float64
		for _, m := range both {
			m.SetVolume(steps[n], CW)
			m.Key(0xFF, true)
			side, speaker := m.Samples(60)
			check.That(t, Spread(side) > 0.009 && Silent(speaker), "sidetone %g, speaker %g", Spread(side), Peak(speaker))
			heard = append(heard, side)
			m.Key(0, false)
			m.Samples(30) // until the tone is gone
		}
		check.Equal(t, heard[1], heard[0])
	}
}

func TestAStockMainUnitMakesTheNearestLouderStep(t *testing.T) {
	t.Parallel()
	m := NewMain(t, "main")
	for n, w := range volumes(t)[1:] {
		m.SetVolume(w, CW)
		more := m.Run(Changed) - max(levelOf(n+1), -6)
		check.That(t, more >= 0 && more < 2, "step %d is %g dB louder", n+1, more)
	}
}

func TestTheVolumeHardlyMovesWhenThisIsFirstFlashed(t *testing.T) {
	// The byte that stock saved is still there, and the four bits above it are 0, or 15 after a factory reset.
	t.Parallel()
	for _, left := range []int{0, 15} {
		check.Each(t, left, func(t *testing.T) {
			stock, ours, d := NewMain(t, "main"), NewMain(t), NewKnob(t)
			for v := range 29 {
				end := v == 0 || v == 28
				d.SetVolumeWord(v | left<<16)
				now := func(m *Main) float64 {
					t.Helper()
					m.SetVolume(d.VolumeWord()&VolumeBits, CW)
					return m.Run(Changed)
				}
				before, was := now(ours), now(stock)
				if v != 1 || left == 0 {
					check.That(t, was == before || was-before >= 0 && was-before <= 0.51, "%d: stock %g, ours %g", v, was, before)
				}
				shown := d.Bar().Lit
				for _, click := range []int{1, -1} {
					d.SetVolumeWord(v | left<<16)
					before := now(ours)
					d.Volume(click)
					after, bar := now(ours), d.Bar().Lit
					check.That(t, (after-before)*float64(click) > 0 || end && after == before, "%d%+d: %g after %g", v, click, after, before)
					check.That(t, (bar-shown)*click > 0 || end && bar == shown, "%d%+d: the bar is %d after %d", v, click, bar, shown)
				}
			}
		})
	}
}
