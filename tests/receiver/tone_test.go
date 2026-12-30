package receiver

import (
	"fmt"
	"math"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The tone that is heard when the CW volume or the CW tone changes.

const (
	toneOn   = 0x2000301C
	notes    = 0x2002C580
	timer    = 0x0800ADD8
	tunedTo  = 0x2000BCD4 // the CW tone that the main unit has
	setTone  = 12         // in functions[]
	setCWVol = 13
)

var (
	withoutTone = Without("tone-main")
	theKnobs    = []string{"volume", "tone"}
)

func newMain(t *testing.T, p Patches) *Main { t.Helper(); return NewMain(t, p.Names()...) }

func isOn(m *Main) bool { return m.Byte(toneOn) == 1 }

// turned: the knob has moved, the main loop sees it, and then the 1 ms timer starts the tone.
func turned(m *Main, ms int) {
	m.T.Helper()
	m.PassesOf(1, ms)
	m.Interrupt(timer)
}

func length(m *Main) (ms int) {
	m.T.Helper()
	for ; isOn(m); ms++ {
		check.That(m.T, ms < 1000, "it never ends")
		m.Interrupt(timer)
	}
	return ms
}

func lastsAsInStock(m *Main) { m.T.Helper(); check.Between(m.T, length(m), 100, 101) }

func side(m *Main, blocks int) []float64 { m.T.Helper(); s, _ := m.Samples(blocks); return s }

func TestItHasThePitchAndTheLevelOfTheSidetone(t *testing.T) {
	t.Parallel()
	for _, knob := range theKnobs {
		check.Each(t, knob, func(t *testing.T) {
			m := NewMain(t)
			m.Passes(2)
			for n, hz := range []int{300, 440, 610, 700, 850, 1100} {
				m.SetTone(hz)
				if knob == "volume" {
					m.Passes(30)
					check.That(t, !isOn(m), "it goes on for too long")
					m.SetCWVolume(5 + n)
				}
				turned(m, 1)
				check.That(t, isOn(m), "%d Hz: nothing is heard", hz)
				test := side(m, 90)
				check.That(t, length(m) > 0 && Silent(side(m, 60)), "%d Hz: it does not end", hz)
				m.Key(0xFF, true)
				sent := side(m, 90)
				m.Key(0, false)
				check.Near(t, Pitch(test), float64(hz), 1)
				check.Near(t, Pitch(sent), float64(hz), 1)
				check.Near(t, Peak(test), Peak(sent), 0.01*Peak(sent))
			}
		})
	}
}

func TestStockAlwaysPlaysTheSameNote(t *testing.T) {
	t.Parallel()
	m := newMain(t, Stock)
	m.Passes(2)
	for n, hz := range []int{300, 700} {
		m.SetTone(hz)
		m.SetCWVolume(6 + n)
		turned(m, 1)
		check.Near(t, Pitch(side(m, 90)), 523.3, 1)
	}
}

func TestANewToneIsHeardForAsLongAsANewVolume(t *testing.T) {
	t.Parallel()
	m, stock := NewMain(t), newMain(t, Stock)
	for _, one := range []*Main{m, stock} {
		one.Passes(2)
		one.SetTone(710)
		turned(one, 1)
	}
	lastsAsInStock(m)
	check.That(t, !isOn(stock), "stock plays it, too")
	for n := range 12 { // the knob goes on turning
		m.SetTone(720 + 10*n)
		turned(m, 30)
		check.That(t, isOn(m), "it is off after %d clicks", n+1)
	}
	lastsAsInStock(m)
	m.SetTone(300) // both at once
	m.SetCWVolume(9)
	turned(m, 1)
	lastsAsInStock(m)
}

func TestATurningKnobDoesNotClick(t *testing.T) {
	// The second difference of a pure tone is small. Stock starts the sine again for every step.
	t.Parallel()
	clicks := func(m *Main, knob string) (n int) {
		m.T.Helper()
		const blocks = 60
		m.SetTone(730) // a step is not a whole number of waves
		m.Passes(2)
		var sound []float64
		for n := range 6 {
			if knob == "tone" {
				m.SetTone(740 + 10*n)
			} else {
				m.SetCWVolume(3 + n)
			}
			m.PassesOf(1, 1)
			first, _ := m.Listen() // the timer, which reads the notes, may come after the next audio interrupt
			sound = append(sound, first...)
			for range blocks - 1 {
				sound = append(sound, side(m, 1)...)
			}
		}
		for i := 2; i < len(sound); i++ {
			if math.Abs(sound[i]-2*sound[i-1]+sound[i-2]) > 1e-4 {
				n++
			}
		}
		for i := range 6 {
			want := 730.0
			if knob == "tone" {
				want = float64(740 + 10*i)
			}
			if m.Has("mute") { // ours
				check.Near(m.T, Pitch(sound[i*blocks*Block+300:(i+1)*blocks*Block]), want, 2)
			}
		}
		return n
	}
	for _, knob := range theKnobs {
		check.Each(t, knob, func(t *testing.T) {
			check.Equal(t, clicks(NewMain(t), knob), 0)
			if knob == "volume" {
				n := clicks(newMain(t, Stock), knob)
				check.That(t, n >= 5, "stock clicks %d times", n)
			}
		})
	}
}

func TestTheSidetoneGoesOnWhenTheKnobIsTurnedWhileSending(t *testing.T) {
	t.Parallel()
	for _, knob := range theKnobs {
		check.Each(t, knob, func(t *testing.T) {
			sending := func(p Patches, turn bool) (sound []float64) {
				m := newMain(t, p)
				m.Passes(2)
				m.Key(0xFF, true)
				for n := range 8 {
					switch {
					case turn && knob == "tone":
						m.SetTone(710 + 10*n)
					case turn:
						m.SetCWVolume(3 + n)
					}
					m.Passes(3)
					sound = append(sound, side(m, 9)...)
					m.Passes(3)
				}
				return sound
			}
			ours, without := sending("", true), sending(withoutTone, true)
			dahs, size := 0, len(ours)/8
			for n := range 8 {
				if Peak(ours[n*size:(n+1)*size]) > 0.0045 {
					dahs++
				}
			}
			check.That(t, dahs >= 5, "there are only %d dahs", dahs) // the rest may be a gap between two dahs
			if knob == "tone" {
				check.Equal(t, ours, without) // as if there were no test tone
				return
			}
			check.Equal(t, ours, sending("", false)) // the volume itself is made in the amplifier
			check.That(t, Farthest(ours, without) > 0, "stock does the same")
		})
	}
}

func TestOtherChangesMakeNoSoundAndTuneAsBefore(t *testing.T) {
	// The same few instructions store the frequency, the mode, RIT and the tone.
	t.Parallel()
	r, ours, old := emu.Rand(5), NewMain(t), newMain(t, withoutTone)
	tuned := map[*Main][]int{}
	both := []*Main{ours, old}
	for _, m := range both {
		m.On(0x0800BA54, func() { tuned[m] = append(tuned[m], m.Reg(emu.R0)) })
		m.Passes(2)
	}
	for range 60 {
		what, value := r.IntN(4), 1+r.IntN(39)
		for _, m := range both {
			switch what {
			case 0:
				m.Config.SetWord(AtFreq, 14_000_000+1000*value)
			case 1:
				m.Config[AtMode] = byte(value % 8)
			case 2:
				offset := uint16(int16(10*value - 200))
				m.Config[0x54], m.Config[0x55] = byte(offset), byte(offset>>8)
			default:
				m.SetTone(300 + 20*value)
			}
			before := m.Word(tunedTo)
			turned(m, 1)
			check.Equal(t, isOn(m), m == ours && m.Word(tunedTo) != before)
			length(m)
		}
	}
	different := map[int]bool{}
	for _, v := range tuned[ours] {
		different[v] = true
	}
	check.Equal(t, tuned[ours], tuned[old])
	check.That(t, len(different) > 30, "there were only %d frequencies", len(different))
	check.Equal(t, ours.Read(0x2000BCB8, 0x40), old.Read(0x2000BCB8, 0x40))
}

func TestItLastsAsLongAsInStockAlsoWhenTheKnobTurnsFast(t *testing.T) {
	t.Parallel()
	for _, p := range []Patches{Stock, ""} {
		m := newMain(t, p)
		m.Passes(2)
		for _, volumes := range [][]int{{3}, {6, 7, 8, 9}, {10}} {
			for n, v := range volumes {
				check.That(t, n == 0 || isOn(m), "it is off before %d", v)
				m.SetCWVolume(v)
				turned(m, 30)
			}
			lastsAsInStock(m)
		}
	}
}

func TestNothingIsHeardAtPowerOn(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{300, 0}, {700, 9}, {800, 15}, {1100, 1}} { // stock's own start value is 800 Hz
		m := NewMain(t)
		m.SetTone(c[0])
		m.SetCWVolume(c[1])
		for range 3 { // what the head sends first is not a change
			turned(m, 1)
			check.That(t, !isOn(m), "%v is heard", c)
		}
	}
}

func TestTheOtherTunesAreStocks(t *testing.T) {
	t.Parallel()
	for _, tune := range []int{0x08017F70, 0x08017F9C} {
		var heard [][]string
		for _, p := range []Patches{Stock, ""} {
			m := newMain(t, p)
			m.Call(0x0800F124, tune)
			var played []string
			for range 1500 {
				m.Interrupt(timer)
				note := ""
				if isOn(m) {
					note = fmt.Sprint(m.Word(0x20003020))
				}
				played = append(played, note)
			}
			heard = append(heard, played)
		}
		different := map[string]bool{}
		for _, note := range heard[0] {
			different[note] = true
		}
		check.Equal(t, heard[1], heard[0])
		check.That(t, len(different) > 2 && heard[0][1499] == "", "%d notes, and at the end %q", len(different), heard[0][1499])
	}
}

func TestNothingElseWritesWhereItKeepsTheNotes(t *testing.T) {
	t.Parallel()
	m := NewMain(t)
	m.Passes(2)
	m.SetCWVolume(9)
	m.Passes(3)
	check.Equal(t, []int{m.Word(notes), m.Word(notes + 4), m.Word(notes + 8)}, []int{7000, 100, -1})
	m.OnWrite(notes, notes+15, func(at, size, value int) { t.Fatalf("%#x is changed at %#x", at, m.Reg(emu.PC)) })
	m.Passes(5)
	m.Samples(200)
	m.Key(0xFF, true)
	m.Samples(100)
	m.Key(0, false)
	m.Samples(100)
}

func TestFromTheKnobToTheTone(t *testing.T) {
	// Both units: the head's own functions set the tone and the volume, and the main unit gets what it would send.
	t.Parallel()
	d, m := NewKnob(t), NewMain(t)
	m.Passes(2)
	heard := func(clicks int) {
		t.Helper()
		d.Volume(clicks)
		m.Config = d.Config()
		turned(m, 1)
		check.That(t, isOn(m), "nothing is heard after %d clicks", clicks)
		check.Near(t, Pitch(side(m, 90)), 570, 1)
		length(m)
	}
	d.Put(OnVolumeKnob, setTone)
	d.Hold(KeyVolume)
	heard(-13)
	d.Press(KeyVolume)
	d.Put(OnVolumeKnob, setCWVol)
	d.Hold(KeyVolume)
	heard(1)
	heard(-1)
}
