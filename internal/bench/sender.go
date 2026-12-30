package bench

import (
	"math"
	"math/cmplx"
	"slices"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The transmitter: somebody speaks or keys, and there are an amplifier, its power sensor and a power supply.

// Of the main unit.
const (
	converterAt = 0x200016A2 // 16 bits each: power forward, power back, supply
	swrAt       = 0x2000D694
	PowerGain   = 0x20002034 // dB, where stock's power control starts: -40 after every change
	LimiterAt   = 0x2002C700 // the memory of clean-main
	CleanOff    = 1 << 26    // in AtExtra
)

// Sender is a radio that transmits.
type Sender struct {
	*Radio
	SmallSignal float64                     // W for full scale while the amplifier is weak
	EndsAt      float64                     // W that it cannot reach
	Reflected   float64                     // of the voltage
	Supply      int                         // in steps of the converter
	Late        int                         // blocks until the sensor shows what the amplifier does
	Slow        float64                     // how much of the way up the sensor does not get in a block
	Shows       func(watts float64) float64 // what the sensor makes of it, in V
	Steps       func(volts float64) int     // and the converter
	Say         []float64                   // what the microphone gets while it transmits
	Said        int                         // so many samples of it
	volts       float64
	before      float64
	delayed     []float64
}

// NewSender has 20 W on 14.225 MHz in USB, if the view says nothing else, and has received for a while.
func NewSender(t testing.TB, v RadioView) *Sender {
	t.Helper()
	v.Mode, v.Freq, v.Watts = or(v.Mode, USB), or(v.Freq, 14_225_000), or(v.Watts, 20)
	return SenderOf(Receiver(t, v))
}

// SenderOf puts all of that around a radio.
func SenderOf(r *Radio) *Sender {
	s := &Sender{Radio: r, SmallSignal: 4000, EndsAt: 30, Supply: 3700}
	s.Shows = func(watts float64) float64 { return (math.Sqrt(12.25+28*watts) - 3.5) / 14 } // as stock thinks that it does
	s.Steps = func(volts float64) int { return int(min(4095, volts/8.05664e-4)) }
	r.Mic = s.microphone
	r.Sensor = func(*Radio) { s.sense() }
	r.AfterRun = func(_ *Radio, row *Row) { s.amplify(row) }
	return s
}

func (s *Sender) microphone(int) []float64 {
	out := make([]float64, Block)
	if s.Transmitting() {
		if s.Said < len(s.Say) {
			copy(out, s.Say[s.Said:])
		}
		s.Said += Block
	}
	return out
}

func (s *Sender) sense() {
	count := s.Steps(s.volts)
	s.PutHalf(converterAt, count, int(float64(count)*s.Reflected), s.Supply)
	if s.Reflected != 0 { // what its 1 ms timer finds out
		s.PutFloat(swrAt, (1+s.Reflected)/(1-s.Reflected))
	}
}

// Watts of the amplifier for this drive.
func (s *Sender) Watts(drive float64) float64 {
	p := s.SmallSignal * drive * drive
	return p / math.Sqrt(1+(p/s.EndsAt)*(p/s.EndsAt))
}

func (s *Sender) amplify(row *Row) {
	if !row.Transmitting {
		clear(row.Sent)
	}
	for _, z := range row.Sent {
		s.volts = max(s.Shows(s.Watts(cmplx.Abs(z))), s.volts*math.Exp(-1./48))
	}
	if s.Slow != 0 && s.volts > s.before {
		s.volts += (s.before - s.volts) * s.Slow
	}
	s.before = s.volts
	if s.Late != 0 { // what it shows now belongs to an older block
		s.delayed = append(s.delayed, s.volts)
		s.volts = 0
		if len(s.delayed) > s.Late {
			s.volts, s.delayed = s.delayed[0], s.delayed[1:]
		}
	}
}

// Begin forgets what was sent, and what the microphone shall get.
func (s *Sender) Begin(say []float64) { s.Say, s.Said = say, 0; s.Clear() }

// OnAir are the blocks in which it transmitted.
func (s *Sender) OnAir() (rows []Row) {
	for _, row := range s.Log {
		if row.Transmitting {
			rows = append(rows, row)
		}
	}
	return rows
}

// SentIn is what went to the transmitter in these blocks.
func SentIn(rows []Row) []complex128 {
	out := make([]complex128, 0, Block*len(rows))
	for _, row := range rows {
		out = append(out, row.Sent...)
	}
	return out
}

// GainIn is that of the power control in dB, of each block.
func GainIn(rows []Row) []float64 { return Map(rows, func(row Row) float64 { return row.Gain }) }

// PTT is the microphone's key, as the head tells about it.
func (s *Sender) PTT(down bool) { s.Config.Bits(AtFlags, FlagPTT, FlagPTT*b2i(down)) }

// Talk presses the key of the microphone, says this, and lets go. each is called after every pass of the main loop, or nil. What is sent, and the
// gain of each block.
func (s *Sender) Talk(say []float64, each func()) (sent []complex128, gain []float64) {
	s.T.Helper()
	return s.TalkOn(say, make([]float64, 9600), each)
}

// TalkOn goes on speaking after that, when nobody holds the key any more.
func (s *Sender) TalkOn(say, after []float64, each func()) (sent []complex128, gain []float64) {
	s.T.Helper()
	s.Begin(slices.Concat(say, after))
	s.PTT(true)
	for s.Said < len(say) {
		s.Passes(1)
		if each != nil {
			each()
		}
	}
	s.PTT(false)
	s.Passes(3)
	rows := s.OnAir()
	return SentIn(rows), GainIn(rows)
}

// Dits closes all contacts for some passes of the main loop, and opens them, so many times.
func (s *Sender) Dits(count, down, up int) {
	s.T.Helper()
	for range count {
		s.Close(0xFF)
		s.Passes(down)
		s.Close(0)
		s.Passes(up)
	}
}

// Keyed are such dits: the power in W at the end of each block from the first one on, and the gain in dB.
func (s *Sender) Keyed(count, down, up int) (watts, gain []float64) {
	s.T.Helper()
	s.Begin(nil)
	s.Dits(count, down, up)
	most := Map(s.Log, func(row Row) float64 { return Most(Abs(row.Sent)) })
	first := slices.IndexFunc(most, func(v float64) bool { return v > 0 }) // the relay of the antenna comes before it
	check.That(s.T, first >= 0, "nothing is sent")
	return Map(most[first:], s.Watts), GainIn(s.Log[first:])
}

// Tune is a new frequency.
func (s *Sender) Tune(hz int) { s.T.Helper(); s.Config.SetWord(AtFreq, hz); s.Passes(5) }

// ---- speech ----

// Pause is one in the speech, from and to these seconds.
type Pause [2]float64

// Voice is I and Q of something like speech: a buzz with formants, syllables, and pauses with a little noise. Its loudest is 1.
func Voice(seconds float64, pauses ...Pause) []complex128 { return VoiceOf(1, seconds, pauses...) }

// VoiceOf is another one for each seed.
func VoiceOf(seed int, seconds float64, pauses ...Pause) []complex128 {
	n, r := int(seconds*Rate)/Block*Block, emu.Rand(seed)
	starts := make([]float64, 23)
	for h := range starts {
		starts[h] = emu.Uniform(r, 0, 6.28)
	}
	z, shape, phase := make([]complex128, n), make([]float64, n), 0.0
	for i := range z {
		t := float64(i) / Rate
		phase += 2 * math.Pi * (120 + 25*math.Sin(2*math.Pi*0.7*t+float64(seed))) / Rate
		for h := 3; h < 23; h++ {
			f := 120 * float64(h)
			size := 1/(1+math.Pow((f-600)/250, 2)) + 0.5/(1+math.Pow((f-1700)/300, 2)) + 0.05
			z[i] += cmplx.Rect(size, float64(h)*phase+starts[h])
		}
		shape[i] = max(0.15+math.Sin(2*math.Pi*2.3*t)*(0.7+0.3*math.Sin(2*math.Pi*0.9*t)), 0)
		for _, p := range pauses {
			if t > p[0] && t < p[1] {
				shape[i] = 0
			}
		}
	}
	shape = Smooth(shape, Hann(960))
	most := Most(Abs(z))
	for i := range z {
		z[i] = z[i]*complex(shape[i]/most, 0) + White(r, 1e-4)
	}
	return Louder(z, 1/Most(Abs(z)))
}

// Louder is all of it times this.
func Louder(z []complex128, factor float64) []complex128 {
	return Map(z, func(v complex128) complex128 { return v * complex(factor, 0) })
}

// Loud is the same for a microphone.
func Loud(x []float64, factor float64) []float64 {
	return Map(x, func(v float64) float64 { return v * factor })
}

// Reals are the real parts.
func Reals(z []complex128) []float64 { return Map(z, func(v complex128) float64 { return real(v) }) }

// TwoSeconds is some speech for a microphone.
var TwoSeconds = sync.OnceValue(func() []float64 { return Loud(Reals(Voice(2.2, Pause{0.9, 1.5})), 0.6) })

// Whistle is a tone for a microphone, of this level.
func Whistle(hz, level float64, samples int) []float64 {
	out := make([]float64, samples)
	for n := range out {
		out[n] = level * math.Sin(2*math.Pi*hz*float64(n)/Rate)
	}
	return out
}

// Beside is how much of z is from low to high Hz away from the middle, on both sides, in dB of all of it.
func Beside(z []complex128, low, high float64) float64 {
	const size = 2048
	var sum Spectrum
	for at := 0; at+size <= len(z); at += size / 2 {
		sum = sum.Add(SpectrumOf(z[at:at+size], Blackman(size)))
	}
	return sum.Share(func(hz float64) bool { return math.Abs(hz) > low && math.Abs(hz) < high })
}
