package audio

import (
	"bytes"
	"fmt"
	"math"
	"math/cmplx"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The notch in the main unit: what the filter does, by itself and in the receiver. The settings are in notch_head_test.go.

const notchMemory = 0x2002C600

var (
	narrowOnes   = []int{50, 100, 200, 300}
	wideOnes     = []int{500, 700, 1000, 1500}
	notchWidths  = slices.Concat(narrowOnes, wideOnes)
	withoutNotch = Without("notch-main")
	allBits      = notchOf(8190, 1500)
)

// notchOf is a pitch and a width in the word for it.
func notchOf(pitch, width int) int {
	n := slices.Index(notchWidths, width)
	return pitch/2<<10 | n&3<<22 | n>>2<<27
}

type notchFilter struct{ filter }

func newNotch(t testing.TB) notchFilter { return notchFilter{filter{NewMain(t), "notch"}} }

func (f notchFilter) set(word int) { f.Put(Frame+AtExtra, word) }

// gain is what it does in dB, as a function of the frequency in Hz, once it has taken a new setting.
func (f notchFilter) gain(pitch, width, size int) func(hz float64) float64 {
	f.T.Helper()
	f.set(notchOf(pitch, width) | 25)
	r := f.response(100, size)
	return func(hz float64) float64 { return dbOf(r(hz)) }
}

var somePitches = []int{300, 850, 1500, 2700, 4400}

func eachNotch(t *testing.T, widths []int, f func(t *testing.T, pitch, width float64, gain func(float64) float64)) {
	for _, width := range widths {
		for _, pitch := range somePitches {
			check.Each(t, fmt.Sprint(pitch, " ", width), func(t *testing.T) { f(t, float64(pitch), float64(width), newNotch(t).gain(pitch, width, 6000)) })
		}
	}
}

func TestTheShapeOfTheNotch(t *testing.T) {
	t.Parallel()
	eachNotch(t, narrowOnes, func(t *testing.T, pitch, width float64, gain func(float64) float64) {
		for n := -4; n <= 4; n++ { // deep enough to miss the middle by a fifth of the width
			hz := pitch + 0.05*float64(n)*width
			check.That(t, gain(hz) < -27, "%.1f dB at %.0f Hz", gain(hz), hz)
		}
		others := []float64{50, 5900}
		for _, side := range []float64{-1, 1} {
			check.Between(t, gain(pitch+side*width/2), -7, -2.5, "dB at the edge")
			check.Between(t, gain(pitch+side*width), -1.6, 0.2, "dB beside it")
			for _, k := range []float64{2, 3, 5} {
				others = append(others, pitch+side*k*width)
			}
		}
		for _, hz := range others {
			if hz > 40 && hz < 5950 && math.Abs(hz-pitch) >= 2*width {
				check.Between(t, gain(hz), -0.5, 0.3, "dB at", hz)
			}
		}
	})
}

func TestAWideOneIsDeepOverMostOfItsWidth(t *testing.T) {
	t.Parallel()
	eachNotch(t, wideOnes, func(t *testing.T, pitch, width float64, gain func(float64) float64) {
		low, high := max(pitch-width/2, 30), pitch+width/2
		steps := make([]float64, 601) // every 10 Hz
		for n := range steps {
			steps[n] = gain(10 * float64(n))
		}
		deep := Where(steps, func(v float64) bool { return v < -40 })
		first, last := deep[0], deep[len(deep)-1]
		check.That(t, float64(10*len(deep)) > 0.6*(high-low), "only %d Hz are deep", 10*len(deep))
		check.Equal(t, last-first+1, len(deep), "there is a gap")
		check.That(t, float64(10*first) < pitch+20 && float64(10*last) > pitch-20, "from %d to %d Hz", 10*first, 10*last)
		tenth := len(deep) / 10
		check.Between(t, Most(steps[deep[tenth]:deep[len(deep)-1-tenth]]), -43.8, -43.2, "dB") // all of it as deep as it was designed
		for _, edge := range []float64{low, high} {
			check.Between(t, gain(edge), -2.8, -2.3, "dB at the edge") // 3 dB below the highest, which is 0.5 dB up
		}
		for n, v := range steps {
			if hz := float64(10 * n); hz > high+width/8 || hz < low-width/8 {
				check.Between(t, v, -0.1, 0.6, "dB at", hz)
			}
		}
	})
}

// Half of it would be below 0 Hz, or above 6 kHz. It is just narrower there.
func TestAWideOneNearTheEndOfTheRange(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ pitch, width, middle int }{{40, 500, 100}, {40, 1500, 100}, {700, 1500, 700}, {5800, 500, 5800}, {5800, 1500, 5800}} {
		check.Each(t, fmt.Sprint(c.pitch, " ", c.width), func(t *testing.T) {
			gain := newNotch(t).gain(c.pitch, c.width, 9000)
			check.Between(t, gain(max(float64(c.pitch-c.width/2), 30)), -3.3, -2.3, "dB at the lower edge")
			check.Between(t, gain(min(float64(c.pitch+c.width/2), 5900)), -2.8, -2.3, "dB at the upper edge")
			check.That(t, gain(float64(c.middle)) < -40 && gain(3500) > -0.1, "%.1f dB in it, %.1f away from it", gain(float64(c.middle)), gain(3500))
		})
	}
}

// A tone in it is gone to the last bit that matters, and noise does not build up over 10 s.
func TestTheWideFilterIsAsGoodAsTheRadioCanCalculate(t *testing.T) {
	t.Parallel()
	f := newNotch(t)
	f.set(notchOf(300, 1500))
	out := f.feed(append(sine(300, 12000, 0.1), make([]float64, 12000)...)...)
	check.That(t, Peak(out[9000:12000]) < 0.001, "%g is left", Peak(out[9000:12000]))
	check.That(t, Peak(out[20000:]) < 1e-7, "%g comes out without anything", Peak(out[20000:]))
}

// Its text is in the same bits.
func TestAMessageDoesNotMoveIt(t *testing.T) {
	t.Parallel()
	f := newNotch(t)
	say := func(word int) int {
		f.set(word)
		f.feed(make([]float64, 80)...)
		return f.Word(notchMemory + 4)
	}
	for _, width := range []int{200, 1000} {
		code := say(notchOf(850, width))
		check.Equal(t, code, 850/2|slices.Index(notchWidths, width)<<12)
		for _, text := range []int{0x123450, 0xFFFFC0, 0} {
			for _, part := range []int{2, 8, 30, 31} { // some have the bit of the wide ones, others not
				check.Equal(t, say(3<<29|part<<24|text), code, "part", part)
			}
		}
		check.Equal(t, say(30<<24|notchOf(1200, 50)), code) // the editor is open: the same bit says so
		check.Equal(t, say(30<<24), code)
	}
	check.Equal(t, say(0), 0)
}

// Nothing clears it there. 3f is a number near 1 everywhere, so it would be a filter.
func TestWhateverIsInTheNotchAtPowerOn(t *testing.T) {
	t.Parallel()
	x := make([]float64, 200)
	for n := range x {
		x[n] = math.Sin(float64(n))
	}
	play := func(junk byte) (off, on []float64) {
		f := newNotch(t)
		f.Write(notchMemory, bytes.Repeat([]byte{junk}, 0x80))
		f.set(0)
		off = f.feed(x...)
		f.set(notchOf(850, 100))
		return off, f.feed(x...)
	}
	_, want := play(0)
	for _, junk := range []byte{0x5A, 0xFF, 0x3F} {
		off, on := play(junk)
		check.That(t, same(on, want), "%#x: the filter differs", junk)
		check.That(t, Farthest(off, x) < 1e-7, "%#x: it does something while it is off", junk)
	}
}

// While it runs. The fourth section has never been used, or holds what was there long ago.
func TestFromOneKindToTheOther(t *testing.T) {
	t.Parallel()
	f, x := newNotch(t), sine(1500, 6*700, 0.1)
	f.Write(notchMemory, bytes.Repeat([]byte{0x3F}, 0x100))
	for n, width := range []int{200, 1000, 100, 1500, 500, 50} {
		f.set(notchOf(1500, width))
		out := f.feed(x[700*n : 700*n+700]...)
		check.That(t, Peak(out) < 0.25, "%d Hz: a jump to %.2f", width, Peak(out))
		if n > 0 && n < 5 {
			check.That(t, Peak(out[600:]) < 0.1/50, "%d Hz: %g is left", width, Peak(out[600:]))
		}
		if width == 1500 {
			check.That(t, Peak(out[400:]) < 0.1/90, "%d Hz: %g is left", width, Peak(out[400:]))
		}
	}
}

// ---- in the receiver ----

const wantedLevel = -95.0 // dB, of the wanted station at the antenna

func inDB(level float64) float64 { return math.Pow(10, level/20) }

func notched(r *Radio, word int) { r.Config.Bits(AtExtra, ^63, word) }

// inNotch is the sound of these stations with this word, once the AGC has settled.
func inNotch(t testing.TB, mode, agc, word int, stations ...Station) []float64 {
	view := in(inWide, mode)
	if mode == CW {
		view = inNarrow
	}
	view.AGC = agc
	r := Receiver(t, view)
	notched(r, word)
	return last(listen(r, 0.8, nil, stations...), 1.0/3)
}

func TestACarrierNoLongerTurnsTheReceiverDown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		mode            int
		wanted, carrier float64
		louder          float64
		width, agc      int
	}{{CW, 700, 850, 40, 100, AGCAuto}, {CW, 700, 820, 60, 100, AGCAuto}, {CW, 700, 780, 40, 50, AGCAuto}, {USB, 800, 1500, 40, 200, AGCAuto},
		{USB, 800, 1500, 60, 200, AGCSlow}, {USB, 1500, 400, 40, 300, AGCAuto}} {
		check.Each(t, fmt.Sprint(c), func(t *testing.T) {
			station, carrier := Station{Level: inDB(wantedLevel), Hz: c.wanted}, Station{Level: inDB(wantedLevel + c.louder), Hz: c.carrier}
			alone := tone(inNotch(t, c.mode, c.agc, 0, station), c.wanted)
			with, without := inNotch(t, c.mode, c.agc, notchOf(int(c.carrier), c.width), station, carrier), inNotch(t, c.mode, c.agc, 0, station, carrier)
			check.That(t, tone(without, c.wanted) < alone-25 && tone(without, c.carrier) > alone, "nothing is wrong without it")
			check.Near(t, tone(with, c.wanted), alone, 2.5, "the wanted station")
			check.That(t, tone(with, c.carrier) < alone-25, "the carrier is only %.1f dB below it", alone-tone(with, c.carrier))
		})
	}
}

// Speech is wider than any carrier: here some tones, 40 dB louder than the wanted one altogether.
func TestANeighboringStationNoLongerTurnsTheReceiverDown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		pitch, width int
		tones        []float64
	}{{2000, 700, []float64{1800, 2000, 2200}}, {2300, 1000, []float64{2000, 2150, 2300, 2450, 2600}}, {2400, 1500, []float64{2000, 2200, 2400, 2600, 2850}}} {
		check.Each(t, c.width, func(t *testing.T) {
			wanted := Station{Level: inDB(wantedLevel), Hz: 800}
			level := func(word int, tones ...float64) (float64, float64) {
				stations := []Station{wanted}
				for _, hz := range tones {
					stations = append(stations, Station{Level: inDB(wantedLevel+40) / float64(len(tones)), Hz: hz})
				}
				x := inNotch(t, USB, AGCAuto, word, stations...)
				return tone(x, 800), Most(Map(c.tones, func(hz float64) float64 { return tone(x, hz) }))
			}
			alone, _ := level(0)
			covered, there := level(0, c.tones...)
			with, gone := level(notchOf(c.pitch, c.width), c.tones...)
			narrow, _ := level(notchOf(c.pitch, 300), c.tones...) // what V1.108 could do
			check.That(t, covered < alone-20 && there > alone-8, "nothing is wrong without it")
			check.Near(t, with, alone, 2.5, "the wanted station")
			check.That(t, gone < alone-10, "the other is only %.1f dB below it", alone-gone)
			check.That(t, narrow < alone-15, "300 Hz would do, too: %.1f dB", narrow-alone)
		})
	}
}

func TestHowFarOffItMayBe(t *testing.T) {
	t.Parallel()
	station := Station{Level: inDB(wantedLevel), Hz: 700}
	for _, c := range []struct {
		width     int
		off, lost float64
	}{{50, 10, 4}, {100, 20, 5}, {200, 30, 2}, {300, 50, 5}} {
		check.Each(t, c.width, func(t *testing.T) {
			alone := tone(inNotch(t, CW, AGCAuto, 0, station), 700)
			x := inNotch(t, CW, AGCAuto, notchOf(850, c.width), station, Station{Level: inDB(wantedLevel + 40), Hz: 850 + c.off})
			check.That(t, tone(x, 700) > alone-c.lost, "%.1f dB lost", alone-tone(x, 700))
		})
	}
}

func TestSwitchedOffTheSoundIsTheSameToTheLastBit(t *testing.T) {
	t.Parallel()
	play := func(p Patches, word int) []float64 {
		r := Receiver(t, RadioView{Patches: p})
		r.Config.SetWord(AtExtra, word)
		return listen(r, 0.12, nil, Station{Level: 1e-3, Hz: 700}, Station{Level: 3e-2, Hz: 850})
	}
	on := 10 | notchOf(850, 100)
	check.That(t, same(play("", 10), play(withoutNotch, 10)), "the sound changes")
	check.That(t, !same(play("", on), play(withoutNotch, on)), "it does nothing")
	check.That(t, same(play(withoutNotch, on), play(withoutNotch, 10)), "an older main unit does not ignore it")
}

// The dial moves by 10 Hz 25 times a second. A new frequency and a new pitch arrive in the same frame.
func TestItMovesWhenTheCarrierGetsThere(t *testing.T) {
	t.Parallel()
	r := Receiver(t, inNarrow)
	carrier, pitch := complex(inDB(wantedLevel+40), 0), 850.0
	r.Stations = Hear(inDB(wantedLevel), 700)
	r.Band = func(n int) complex128 { return carrier * cmplx.Rect(1, -2*math.Pi*pitch*float64(n)/Rate) }
	notched(r, notchOf(850, 100))
	r.Passes(50)
	r.Clear()
	for n := range 12 {
		step := 10.0
		if n >= 6 {
			step = -10
		}
		carrier *= cmplx.Rect(1, 2*math.Pi*step*float64(r.At)/Rate) // retuning does not make the phase jump
		pitch += step
		notched(r, notchOf(int(pitch), 100))
		r.Write(Frame+AtExtra, r.Config[AtExtra:AtExtra+4])
		r.PassesOf(1, 40)
	}
	x := heard(r.Log)
	var l []float64
	for at := 0; at+480 <= len(x); at += 480 {
		l = append(l, tone(x[at:at+480], 700))
	}
	check.That(t, Median(l) > -57 && Least(l) > -63, "%.1f dB, once %.1f", Median(l), Least(l)) // -56 without a carrier, -88 with it and without the notch
}

func TestTheDecoderAndTheSpeakerGetTheSame(t *testing.T) {
	t.Parallel()
	r := Receiver(t, inNarrow)
	r.Stations = []Station{{Level: 1e-3, Hz: 700}, {Level: 3e-2, Hz: 850}}
	notched(r, notchOf(850, 100))
	r.Passes(10)
	var decoder, speaker []float64
	r.On(r.Address("heard")&^1, func() { decoder = append(decoder, r.S(0)) })
	r.On(0x080098FE, func() { speaker = append(speaker, r.Float(r.Reg(emu.SP)+0x30+r.Reg(emu.R1))) })
	r.Passes(5)
	check.That(t, len(decoder) > 500 && same(decoder, speaker), "%d and %d samples, and not the same", len(decoder), len(speaker))
}
