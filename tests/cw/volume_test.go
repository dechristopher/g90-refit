// Package cw tests everything about Morse: the keyer, the messages, the decoder, and what is heard while sending.
package cw

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// CW volume in percent, far below stock's quietest: made half in the amplifier and half in the samples, without a click.

const (
	stocksUsual = 10       // its volume in a new radio
	volumeBits  = 0xF0000F // stock's step, and our cut
	otherBits   = 0xAB06320A &^ volumeBits
	sideGain    = 0x2000017C
	stockGain   = 0.005
	testToneOn  = 0x2000301C
	tick        = 0x0800ADD8 // the 1 ms timer

)

var (
	percentTail = [17]int{20, 25, 30, 35, 40, 45, 50, 55, 60, 65, 70, 75, 80, 85, 90, 95, 100}
	percents    = append([]int{0, 5, 6, 7, 8, 9, 10, 12, 14, 16, 18}, percentTail[:]...)
	half        = slices.Index(percents, 50)
	silence     = math.Inf(-1)
	loudest     = len(percents)
)

func percentOf(n int) string {
	if n == 0 {
		return "Off"
	}
	return fmt.Sprint(percents[n], " %")
}

// loudness is the gain, in dB, that makes it: 10 dB less sound half as loud.
func loudness(percent int) float64 {
	if percent == 0 {
		return silence
	}
	return 23 + 10*math.Log2(float64(percent)/100)
}

// asked is what a word asks for, in dB. The first test compares that with what there is.
func asked(word int) float64 {
	switch stock, cut := word&15, float64(word>>20&15); stock {
	case 0:
		return silence
	case 1:
		return -5 - 1.5*cut
	default:
		return float64(2*stock-7) - 0.5*cut
	}
}

// steps are what the head stores for each step, by the clicks of a knob from off to full.
var steps = func() func(t testing.TB) []int {
	var once sync.Once
	var out []int
	return func(t testing.TB) []int {
		t.Helper()
		once.Do(func() {
			d := NewSaved(t)
			d.Put(CWTone, otherBits|5)
			for n := range percents {
				click := 1
				if n == 0 {
					click = -99
				}
				check.Equal(t, Marked(t, d.In("CW Volume", ByKnob(click))[1]), Line("CW Volume", percentOf(n)))
				word := d.Uint(CWTone)
				check.Equal(t, word&^volumeBits, otherBits)
				out = append(out, word&volumeBits)
			}
		})
		check.Equal(t, len(out), len(percents), "the steps")
		return out
	}
}()

// ear is a main unit whose sidetone is measured.
type ear struct{ *Main }

func newEar(t testing.TB, p Patches) ear { t.Helper(); return ear{NewMain(t, p.Names()...)} }

// set is the next frame from the head.
func (m ear) set(word, tone int) { m.Config.Bits(AtTone, volumeBits|0xFFF0, word|tone<<4) }

func (m ear) db() float64 { return m.Amplifier(Sidetone) + DB(m.Float(sideGain)/stockGain) }

// settles after the test tone of 0.1 s is over, and has faded.
func (m ear) settles(word int) float64 {
	m.T.Helper()
	m.set(word, 700)
	m.Passes(13)
	m.Samples(25)
	return m.db()
}

func (m ear) side(blocks int) []float64 { m.T.Helper(); s, _ := m.Samples(blocks); return s }

func (m ear) testTone() bool { return m.Byte(testToneOn) == 1 }

func nearDB(t testing.TB, got, want, within float64, what ...any) {
	t.Helper()
	if math.IsInf(want, -1) {
		check.Equal(t, got, want, what...)
		return
	}
	check.Near(t, got, want, within, what...)
}

// ---- the steps ----

func TestAPercentIsWhatTheEarMakesOfIt(t *testing.T) {
	t.Parallel()
	m, last, quieter := newEar(t, ""), silence, 0
	for n, word := range steps(t) {
		level := m.settles(word)
		nearDB(t, level, asked(word), 0.02, percentOf(n))
		if nearDB(t, level, loudness(percents[n]), 0.85, percentOf(n)); n > 1 {
			check.Between(t, level-last, 0.45, 3.3, percentOf(n))
		}
		if n > 0 && level < -5.01 {
			quieter++
		}
		switch percents[n] {
		case 5:
			check.Near(t, level, -20, 0.02)
		case 50:
			check.Near(t, level, 13, 0.001)
		case 100:
			check.Near(t, level, 23, 0.001)
		}
		last = level
	}
	check.Equal(t, quieter, 7) // than stock can be
	stock := newEar(t, Stock)
	for v := range 16 {
		nearDB(t, stock.settles(v), asked(v), 1e-5, v)
	}
}

func TestWhatIsSetNowStaysAsLoud(t *testing.T) {
	// The four bits beside it are 0, or 15 if the flash was erased. The number is the nearest one, and the first click goes the right way.
	t.Parallel()
	for _, left := range []int{0, 15 << 20} {
		check.Each(t, left, func(t *testing.T) {
			stock, ours, d := newEar(t, Stock), newEar(t, ""), NewSaved(t)
			for v := range 16 {
				before := stock.settles(v)
				nearDB(t, ours.settles(v|left), before, 1e-3, v)
				for _, click := range []int{0, 1, -1} {
					d.Put(CWTone, otherBits|v|left)
					shown := Marked(t, d.In("CW Volume", ByKnob(click))[1]).Value
					after := ours.settles(d.Word(CWTone) & volumeBits)
					switch {
					case click == 0:
						check.Equal(t, after, before, v)
						if v == 0 {
							check.Equal(t, shown, "Off")
							continue
						}
						percent, err := strconv.Atoi(strings.TrimSuffix(shown, " %"))
						check.That(t, err == nil, "it says %q", shown)
						check.Near(t, loudness(percent), before, 1.6, v)
					case click < 0 && v == 0 || click > 0 && v == 15:
						check.Equal(t, after, before, v)
					default:
						check.That(t, (after-before)*float64(click) > 0, "%d: a click of %d goes from %g to %g", v, click, before, after)
					}
				}
			}
		})
	}
}

func TestACutLeftByAnotherVersionDoesNotCount(t *testing.T) {
	// An older head changes stock's bits and leaves the others. Only below its 1 do they say so much.
	t.Parallel()
	ours := newEar(t, "")
	for _, v := range []int{2, 10, 15} {
		check.Near(t, ours.settles(v|9<<20), float64(2*v-7), 1e-3)
	}
}

func TestAFactoryResetAndANewRadioHaveStocksVolume(t *testing.T) {
	// And no cut is left from before: stock keeps these bits.
	t.Parallel()
	const reset, load = 0x08010208, 0x0800FFE0
	check.Equal(t, steps(t)[half], stocksUsual)
	for _, start := range []int{reset, load} { // the second loads settings that were never saved
		for _, old := range []int{steps(t)[1], 0xFFFFFFFF} {
			word := func(patches ...string) int {
				h := emu.NewHead(t, patches...)
				h.Skip(0x080138A8, 0x08005A00, 0x0800E4E0, 0x080108AC, 0x080138C8)
				h.Write(emu.SettingsPage, slices.Repeat([]byte{0xFF}, 0x60))
				h.Put(emu.SettingsPage+AtTone, old)
				if start == load {
					h.Call(start)
				} else {
					h.SetReg(emu.SP, h.Stack)
					h.RunCode(start, 0x080102E8)
				}
				return h.Uint(CWTone)
			}
			ours, stock := word(emu.HeadPatches()...), word("head")
			check.Equal(t, ours, stock&^0xF00000)
			check.Equal(t, ours&volumeBits, stocksUsual)
			check.Equal(t, stock>>20, old>>20)
		}
	}
}

func TestAStockMainUnitMakesTheNearestLouderStep(t *testing.T) {
	t.Parallel()
	m := newEar(t, Stock)
	for n, word := range steps(t)[1:] {
		more := m.settles(word) - max(asked(word), -5)
		check.That(t, more >= -1e-3 && more < 2, "%s: %g dB louder", percentOf(n+1), more)
	}
}

// ---- on the head ----

func TestKEYAfterFUNCShowsTheNumberAndTheDialChangesIt(t *testing.T) {
	// Until something is turned nothing is changed, not even what only looks odd.
	t.Parallel()
	d := NewKnob(t)
	for _, left := range []int{0, 15 << 20} {
		d.Put(CWTone, otherBits|9|left)
		d.Press(KeyFunc)
		d.Press(0x82)
		check.Equal(t, d.Popup(), "45 %")
		check.Equal(t, d.Uint(CWTone), otherBits|9|left)
		for _, way := range []struct {
			clicks int
			want   string
		}{{1, "50 %"}, {-3, "35 %"}, {99, "100 %"}, {-99, "Off"}, {1, "5 %"}, {6, "12 %"}} {
			d.Tune(way.clicks)
			check.Equal(t, d.Popup(), way.want)
			check.Equal(t, d.Uint(CWTone)&^volumeBits, otherBits)
		}
		d.Press(KeyFunc)
		d.Put(0x200071BC, 0)
		d.Passes(20)
	}
}

func TestAKnobThatGetsThisFunctionShowsTheSamePercent(t *testing.T) {
	// Before anything is turned.
	t.Parallel()
	d := NewKnob(t)
	d.Put(OnVolumeKnob, OnCWVolume)
	d.Put(CWTone, otherBits|10)
	d.Hold(KeyVolume)
	check.Equal(t, d.Popup(), "50 %")
	d.Volume(-1)
	check.Equal(t, d.Popup(), "45 %")
}

// ---- what is heard ----

func TestTheConverterGetsTheCutWhileSendingAndForTheTestTone(t *testing.T) {
	t.Parallel()
	stock, ours := newEar(t, Stock), newEar(t, "")
	loud := map[ear]float64{}
	for _, m := range []ear{stock, ours} {
		m.settles(stocksUsual)
		m.Key(0xFF, true)
		m.Samples(40)
		loud[m] = Peak(m.side(200))
		m.Key(0, false)
		m.Samples(60)
	}
	check.Near(t, loud[ours], loud[stock], 0.001*loud[stock])
	check.Near(t, loud[stock], stockGain, 0.01*stockGain)
	for _, n := range []int{1, 2, 5, 7, 8, 9, 11, 14, 18, loudest - 1} {
		word := steps(t)[n]
		ours.settles(word)
		want := loud[stock] * math.Pow(10, (asked(word)-ours.Amplifier(Sidetone))/20)
		ours.Key(0xFF, true)
		ours.Samples(40)
		side, speaker := ours.Samples(200)
		check.Near(t, Peak(side), want, 0.005*want, percentOf(n))
		check.That(t, Silent(speaker), "something is received while sending")
		ours.Key(0, false)
		ours.Samples(60)
		ours.set(word, 710+n) // a new pitch sounds
		ours.PassesOf(1, 1)
		ours.Interrupt(tick)
		check.Near(t, Peak(ours.side(90)), want, 0.005*want, percentOf(n))
		ours.Passes(12)
		ours.Samples(60)
	}
}

func TestTheSpeakerDoesNotDependOnIt(t *testing.T) {
	t.Parallel()
	m := newEar(t, "")
	var first []float64
	for _, n := range []int{half, 1, 8, loudest - 1, 0} {
		m.settles(steps(t)[n])
		m.Samples(60)
		_, heard := m.Samples(60)
		if first == nil {
			first = heard
			check.That(t, Peak(heard) > 1e-4, "nothing is received")
		}
		check.That(t, Farthest(heard, first) < 1e-9, "%s: the speaker is different", percentOf(n))
	}
}

func TestEveryStepSoundsTheTestTone(t *testing.T) {
	// Also those that only differ in the cut. The same again does not.
	t.Parallel()
	m, words := newEar(t, ""), steps(t)
	m.Passes(2)
	m.set(words[0], 700)
	m.Passes(30)
	order := []int{}
	for n := 1; n < len(words); n++ {
		order = append(order, n)
	}
	for n := len(words) - 2; n >= 0; n-- {
		order = append(order, n)
	}
	for _, n := range order {
		m.set(words[n], 700)
		m.PassesOf(1, 1)
		m.Interrupt(tick)
		check.That(t, m.testTone(), "%s: nothing sounds", percentOf(n))
		m.Passes(12)
		check.That(t, !m.testTone(), "%s: it goes on", percentOf(n))
		before := m.Chip[Sidetone]
		m.Passes(3)
		check.That(t, !m.testTone() && m.Chip[Sidetone] == before, "%s: it sounds again", percentOf(n))
	}
}

func TestTurningItDoesNotClick(t *testing.T) {
	// The second difference of a pure tone is small. Without the slow change the lower steps are seen in it.
	t.Parallel()
	for _, way := range []int{1, -1} {
		check.Each(t, way, func(t *testing.T) {
			m, words, first, last := newEar(t, ""), steps(t), 1, 8 // the samples do all of it here, and the amplifier nothing
			if way < 0 {
				first, last = last, first
			}
			m.Passes(2)
			m.settles(words[first])
			var sound []float64
			for n := range 7 {
				m.set(words[first+(n+1)*way], 700)
				m.PassesOf(1, 1)
				for range 50 {
					sound = append(sound, m.side(1)...)
				}
			}
			sound = sound[8*Block:]
			var top []float64
			for at := 0; at < len(sound)-480; at += 480 {
				top = append(top, Peak(sound[at:at+480]))
			}
			pure := math.Pow(2*math.Pi*700/Rate, 2)
			for i := range sound[2:] {
				bend := math.Abs(sound[i+2] - 2*sound[i+1] + sound[i])
				check.That(t, bend < 2.2*pure*top[min(i/480, len(top)-1)], "it clicks at sample %d", i) // a step of 1.5 dB at its top would be 19 times that
			}
			want := math.Pow(10, (asked(words[last])-asked(words[first+way]))/20)
			check.Near(t, top[len(top)-1]/top[0], want, 0.2*want)
		})
	}
}

func TestAChangeIsNotLouderThanBeforeAndAfter(t *testing.T) {
	// While a tone goes on. The amplifier and the cut change one after the other: at most by a step for a moment.
	t.Parallel()
	m, words := newEar(t, ""), steps(t)
	m.Passes(2)
	m.settles(words[1])
	m.Key(0xFF, true)
	for _, n := range []int{2, 1, 0, 1, 7, 8, 9, 8, 10, 11, 12, 11, 1, loudest - 1, 1, 9, 7, 0, half} {
		before, most := m.db(), silence
		m.set(words[n], 700)
		for i := range 400 {
			m.Write(Frame, m.Config)
			m.Samples(1)
			most = max(most, m.db())
			if i == 20 { // the main loop looks at it every 10 ms or so
				m.PassesOf(1, 1)
			}
		}
		nearDB(t, m.db(), asked(words[n]), 0.02, percentOf(n))
		check.That(t, most <= max(before, asked(words[n]))+1.6, "%s: %g dB on the way", percentOf(n), most)
	}
}

func TestTheTuneAtPowerOnIsAsQuiet(t *testing.T) {
	// The first sound there is. Stock sets the level of it once, after the first settings have come.
	t.Parallel()
	for _, n := range []int{1, 8, half} {
		m, word := newEar(t, ""), steps(t)[n]
		m.set(word, 700)
		m.PutByte(0x2000D751, 1)
		m.Run(Started)
		m.Samples(3)
		check.Near(t, m.db(), asked(word), 0.02)
		m.Call(0x0800F124, 0x08017F9C)
		m.Interrupt(tick)
		want := stockGain * math.Pow(10, (asked(word)-m.Amplifier(Sidetone))/20)
		check.Near(t, Peak(m.side(40)), want, 0.01*want)
	}
}

func TestWithoutThePatchTheVolumeSoundsTheSame(t *testing.T) {
	// Every setting stock can have sounds as before, sample by sample.
	t.Parallel()
	for _, v := range []int{1, 10, 15} {
		hear := func(p Patches) ([]float64, []float64, float64) {
			m := newEar(t, p)
			m.settles(v)
			m.Key(0xFF, true)
			a, b := m.Samples(120)
			return a, b, m.Amplifier(Sidetone)
		}
		a, b, gain := hear("")
		a2, b2, gain2 := hear(Without("cwvolume-main"))
		check.That(t, slices.Equal(a, a2) && slices.Equal(b, b2) && gain == gain2, "%d sounds different", v)
	}
}
