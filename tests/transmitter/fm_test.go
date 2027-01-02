package transmitter

import (
	"math"
	"math/cmplx"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// FM for repeaters: the whole emulated main unit with what fm-head asks it for.

var inFM = RadioView{Mode: FM, Freq: 29_640_000}

// fmSender is a radio that the head has asked for this. -1: nothing, as from an older head.
func fmSender(t *testing.T, code int, p Patches) *Sender {
	t.Helper()
	s := NewSender(t, inFM.With(p))
	if code >= 0 {
		s.Config.AskFM(code)
	}
	s.Passes(5)
	return s
}

// turned is the deviation of what it sends, without the first and the last moments.
func turned(s *Sender, say []float64) []float64 {
	s.T.Helper()
	sent, _ := s.Talk(say, nil)
	check.That(s.T, len(sent) >= len(say), "only %d samples", len(sent))
	return Deviation(sent[4800 : len(say)-1200])
}

// wave is the size and the phase of one frequency in it, in Hz of deviation. Nothing of the others gets in.
func wave(x []float64, hz float64) complex128 {
	var sum complex128
	window, all := Blackman(len(x)), 0.0
	for n, w := range window {
		sum += cmplx.Rect(w*x[n], -2*math.Pi*hz*float64(n)/Rate)
		all += w
	}
	return sum * complex(2/all, 0)
}

func size(x []float64, hz float64) float64 { return cmplx.Abs(wave(x, hz)) }

// pitch is the exact frequency of a wave: its phase says so, half the time later.
func pitch(x []float64, about float64) float64 {
	half := len(x) / 2
	expected := cmplx.Rect(1, 2*math.Pi*about*float64(half)/Rate)
	off := cmplx.Phase(wave(x[half:2*half], about) * cmplx.Conj(wave(x[:half], about)*expected))
	return about + off/(2*math.Pi)*Rate/float64(half)
}

func TestWithoutAnythingItIsStocksFM(t *testing.T) {
	t.Parallel()
	say := Loud(Short(), 0.3)
	want, _ := fmSender(t, -1, Without("fm-main")).Talk(say, nil)
	for what, set := range map[string]func(Config){
		"an older head, and no memory channel": func(Config) {},
		"an older head, memory channel 13":     func(c Config) { c[AtFM] = 13 },
		"only the shift":                       func(c Config) { c.AskFM(Shifted) },
		"a tone that there is not":             func(c Config) { c.AskFM(len(CTCSS) + 1) },
	} {
		check.Each(t, what, func(t *testing.T) {
			s := NewSender(t, inFM)
			set(s.Config)
			sent, _ := s.Talk(say, nil)
			check.That(t, len(want) == len(sent) && Farthest(Reals(want), Reals(sent)) == 0, "it is not the same")
		})
	}
}

func TestTheToneIsExactAndHasTheRightSize(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 13, 27, 50} {
		check.Each(t, CTCSS[n-1], func(t *testing.T) {
			x := turned(fmSender(t, n, ""), make([]float64, Rate*6/5))
			check.Near(t, pitch(x, CTCSS[n-1]), CTCSS[n-1], 0.02, "Hz")
			check.Near(t, size(x, CTCSS[n-1]), 600, 6, "Hz of deviation")
			check.That(t, Peak(x) < 640, "there is something else: %.0f Hz", Peak(x))
		})
	}
}

// The table of the patch, in the order in which the head has the names.
func TestAllTonesAreInTheMainUnit(t *testing.T) {
	t.Parallel()
	s, before := fmSender(t, 1, ""), 0
	const turnAt = 0x2002DDF0 + 4
	s.Talk(make([]float64, 4800), nil)
	for n, hz := range CTCSS {
		s.Config.AskFM(n + 1)
		s.Passes(5)
		s.Begin(nil)
		s.PTT(true)
		s.Passes(20)
		turns := 0
		s.AfterRun = func(_ *Radio, row *Row) {
			now := s.Word(turnAt)
			if turns++; turns > 1 && row.Transmitting {
				check.Near(t, float64(uint32(now-before))/(1<<32)*Rate/Block, hz, 0.01)
			}
			before = now
		}
		s.Passes(2)
		check.That(t, turns > 10, "nothing is sent")
		s.AfterRun = nil
		s.PTT(false)
		s.Passes(5)
	}
}

func TestTheVoiceIsOutOfTheWayOfTheTone(t *testing.T) {
	t.Parallel()
	const hz = 100.0
	for _, low := range []float64{80, 120} { // a deep voice
		say := Whistle(low, 0.1, Rate*6/5)
		stock, ours := size(turned(fmSender(t, 0, ""), say), low), size(turned(fmSender(t, 13, ""), say), low)
		check.That(t, ours < stock/5, "%.0f Hz: %.0f Hz of deviation, and %.0f without a tone", low, ours, stock)
	}
	voice := func(code int) []float64 { return turned(fmSender(t, code, ""), Loud(Short(), 0.5)) }
	with, without := voice(13), voice(0)
	check.Near(t, size(with, hz), 600, 60, "the tone under a voice")
	for _, pitch := range []float64{480, 840, 1680} { // the voice itself is as loud as before
		a, b := band(with, pitch), band(without, pitch)
		check.Near(t, DB(a/b), 0, 0.8, "%.0f Hz", pitch)
	}
}

// band is all that is within 200 Hz of this.
func band(x []float64, hz float64) float64 {
	sum := 0.0
	for at := hz - 200; at <= hz+200; at += 5 {
		v := size(x, at)
		sum += v * v
	}
	return math.Sqrt(sum)
}

func TestTheDeviation(t *testing.T) {
	t.Parallel()
	for _, hz := range []float64{400, 1000, 2500} {
		narrow := turned(fmSender(t, 0, ""), Whistle(hz, 0.003, 24000))
		wide := turned(fmSender(t, WideFM, ""), Whistle(hz, 0.003, 24000))
		check.Near(t, size(wide, hz)/size(narrow, hz), 1.4, 0.01, "%.0f Hz", hz)
	}
	for _, level := range []float64{0.05, 0.3, 1} { // however loud somebody shouts
		x := turned(fmSender(t, WideFM|13, ""), Loud(Short(), level/Peak(Short())))
		check.Between(t, Peak(x), 3000, 5300, "the peaks with %g", level)
	}
}

// A voice message has to open the repeater as well.
func TestAMessageHasTheTone(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, inFM)
	b.Config.AskFM(13)
	sent := b.SendAll(0)
	check.That(t, len(sent) > len(Short())-4800, "only %d samples", len(sent))
	check.Near(t, size(Deviation(sent[4800:len(Short())-4800]), CTCSS[12]), 600, 60, "the tone under it")
}

// An FM transmitter has the same power all the time.
func TestTheCarrierIsAlwaysAsStrong(t *testing.T) {
	t.Parallel()
	s := fmSender(t, WideFM|13, "")
	s.Talk(Loud(Short(), 0.5), nil) // the power control finds its gain
	sent, _ := s.Talk(Loud(Short(), 0.5), nil)
	size := Abs(sent[9600 : len(Short())-1200])
	check.That(t, Most(size)/Least(size) < 1.03, "from %g to %g", Least(size), Most(size))
}

func TestInTheOtherModesNothingChanges(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{USB, AM} {
		say := func(code int, p Patches) []complex128 {
			s := NewSender(t, RadioView{Mode: mode, Freq: 29_640_000, Patches: p})
			if code != 0 {
				s.Config.AskFM(code)
			}
			sent, _ := s.Talk(Loud(Short(), 0.3), nil)
			return sent
		}
		a, b := say(0, Without("fm-main")), say(WideFM|13, "")
		check.That(t, len(a) == len(b) && Farthest(Reals(a), Reals(b)) == 0, "mode %d: it is not the same", mode)
	}
}
