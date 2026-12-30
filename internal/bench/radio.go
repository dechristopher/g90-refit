package bench

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// How the AGC is set.
const (
	AGCOff  = 0
	AGCSlow = 1
	AGCAuto = 3
)

// Rate is that of all audio, in Hz. Block is how many samples the audio interrupt takes at once.
const (
	Rate  = 48000
	Block = 32
)

// QuietBand is the noise of one, of full scale.
const QuietBand = 3e-6

// Station is what an antenna gets on one frequency.
type Station struct{ Level, Hz float64 }

// Hear is one station.
func Hear(level, hz float64) []Station { return []Station{{level, hz}} }

// Jolt is what comes when the receiver is switched on, and fades: DC, or a burst of noise.
type Jolt struct{ I, Q, Burst, Ms float64 }

// Jolts are usual ones. The first is none at all.
var Jolts = map[string]*Jolt{"none": nil, "I": {I: 0.05, Q: 0.005, Ms: 5}, "Q": {I: 0.005, Q: 0.05, Ms: 5}, "both": {I: 0.05, Q: 0.05, Ms: 20},
	"slow": {I: 0.0002, Q: 0.002, Ms: 100}}

// Row is what a block of audio leaves in the log.
type Row struct {
	Ms           float64
	Transmitting bool
	Muted        int
	Side         []float64
	Audio        []float64 // what is received
	Speaker      []float64 // the same with its amplifier
	Meter        int
	Sent         []complex128 // to the transmitter
	Gain         float64      // dB, of the power control
}

// Radio is a main unit with main loop, timer and audio interrupt all in step, and with an antenna.
type Radio struct {
	*Main
	At       int // samples since the beginning
	Log      []Row
	Stations []Station
	Jolt     *Jolt
	Since    int                      // the sample at which the receiver was switched on, or Off
	Unequal  [2]float64               // how much of I is in Q, and the gain of Q
	Noise    float64                  // of the band
	Band     func(n int) complex128   // anything else at the antenna, or nil
	Antenna  func(n int) []complex128 // a block of what the receiver gets. See receive
	Mic      func(n int) []float64    // a block of what the microphone gets, or nil. n: the sample of the radio
	Sensor   func(r *Radio)           // sets what the converter reads back from the amplifier before a block, or nil
	AfterRun func(r *Radio, row *Row) // after each block, or nil
	BeforeMs func()                   // before and after each ms of its timer, or nil
	AfterMs  func()
	Delays   func(ms int) // before each delay in its code, or nil
	Zero     complex128   // what the transmitter gets when nothing is sent
	Begun    int          // where in the log the main loop began
	random   *rand.Rand
	half     int
	wait     int // the ms of a delay that the main loop has come to, or Off
	running  bool
	live     bool
	saved    *saved
}

// Off is no time at all.
const Off = -1

// RadioView is what a radio is made of. Zero values: all patches, CW, 700 to 1000 Hz, AGC auto, an average of 1, I and Q equal.
type RadioView struct {
	Patches Patches
	Mode    int // -1 for LSB
	Low     int // edges of the filter, in steps of 50 Hz from 50 Hz on
	High    int
	AGC     int
	NoAGC   bool
	Ave     int
	Skew    float64 // how much of I is in Q
	Gain    float64 // of Q
	Freq    int
	Watts   int
	Extra   int
	Relays  bool // what tells those of the tuner something is there, too
	Settled bool // some dits have been sent, so that the power control knows the amplifier
}

// Filter views.
var (
	InCW     = RadioView{Mode: CW, Low: 9, High: 19}
	InNarrow = RadioView{Mode: CW, Low: 13, High: 15}
	InSSB    = RadioView{Mode: USB, Low: 6, High: 54}
)

// OfStock is the same with stock's firmware.
func (v RadioView) OfStock() RadioView { v.Patches = Stock; return v }

// With is the same with these patches.
func (v RadioView) With(p Patches) RadioView { v.Patches = p; return v }

func or[T comparable](v, usual T) T {
	var zero T
	if v == zero {
		return usual
	}
	return v
}

const (
	delayMs     = 0x0800DFAC
	hasStarted  = 0x0800B60E // the converter
	meterAt     = 0x2000D7F0
	gainOfPower = 0x2000202C
	riseAt      = 0x2002C500 + 4 + 48 + 12 + 4
)

// NewRadio is one before power-on.
func NewRadio(t testing.TB, v RadioView) *Radio {
	t.Helper()
	r := &Radio{Main: bareMain(t, false, v.Patches.Names()), Since: Off, Unequal: [2]float64{v.Skew, or(v.Gain, 1)}, Noise: QuietBand, random: emu.Rand(1), wait: Off}
	r.Antenna = r.receive
	r.Map(Extra, ExtraSize) // for the voice messages
	r.Map(chipAt, 0x1000)
	if !v.Relays {
		r.noRelays()
	}
	r.SetVolume(10|or(v.Ave, 1)<<20, max(or(v.Mode, CW), LSB))
	agc := or(v.AGC, AGCAuto)
	if v.NoAGC {
		agc = AGCOff
	}
	c := r.Config
	c[AtAGC], c[AtHigh], c[AtLow] = byte(agc), byte(or(v.High, 19)), byte(or(v.Low, 9))
	if v.Freq != 0 {
		c.SetWord(AtFreq, v.Freq)
		c.Bits(AtFlags, 0, FlagAllowed)
	}
	if v.Watts != 0 {
		c[AtPower] = byte(v.Watts)
	}
	if v.Extra != 0 {
		c.SetWord(AtExtra, v.Extra)
	}
	r.On(delayMs, func() {
		if r.live {
			r.Pause(r.Reg(emu.R0))
		}
	})
	r.On(hasStarted, func() { r.running = true })
	r.forward = r.goOn
	r.between = r.runFor
	return r
}

// Pause is for a hook in place of a routine: so many ms go by, and then the routine returns.
func (r *Radio) Pause(ms int) { r.wait = ms; r.Halt() }

// goOn is code until the next pass of the main loop. Audio and timer go on during its delays.
func (r *Radio) goOn(start int) {
	r.T.Helper()
	for {
		at := r.Go(start, r.top)
		if r.wait == Off {
			check.That(r.T, at == topOfLoop, "the main loop hangs at %#x", at)
			return
		}
		ms := r.wait
		r.wait = Off
		start = r.Reg(emu.LR) &^ 1
		if r.Delays != nil {
			r.Delays(ms)
		}
		r.runFor(ms)
	}
}

func (r *Radio) runFor(ms int) {
	r.T.Helper()
	if !r.running {
		return
	}
	for range ms {
		if r.BeforeMs != nil {
			r.BeforeMs()
		}
		r.Interrupt(timerISR)
		if r.AfterMs != nil {
			r.AfterMs()
		}
		for r.half += 3; r.half >= 2; r.half -= 2 {
			r.Block()
		}
	}
}

// receive is what the antenna gets while receiving: noise, stations and a jolt.
func (r *Radio) receive(n int) []complex128 {
	out := make([]complex128, Block)
	// transmitting, or the first settings are not in yet: the receiver is off
	if r.Transmitting() || r.Byte(0x200001C8) == 8 || r.Word(Frame+AtFreq) == 0 {
		r.Since = Off
		return out
	}
	if r.Since == Off {
		r.Since = n
	}
	for i := range out {
		noise := White(r.random, 1)
		z := complex(r.Noise, 0) * noise
		for _, s := range r.Stations {
			z += Tone(s.Hz, s.Level)(n + i)
		}
		if j := r.Jolt; j != nil {
			z += (complex(j.I, j.Q) + complex(j.Burst, 0)*noise) * complex(math.Exp(-float64(n+i-r.Since)/48/j.Ms), 0)
		}
		if r.Band != nil {
			z += r.Band(n + i)
		}
		out[i] = complex(real(z), r.Unequal[1]*(imag(z)+r.Unequal[0]*real(z)))
	}
	return out
}

func flat(z []complex128) []float64 {
	out := make([]float64, 0, 2*len(z))
	for _, v := range z {
		out = append(out, real(v), imag(v))
	}
	return out
}

// Block is one of audio.
func (r *Radio) Block() {
	r.T.Helper()
	n := r.At
	r.At += Block
	received, mic := r.Antenna(n), make([]float64, 2*Block)
	if r.Mic != nil {
		for i, v := range r.Mic(n) {
			mic[2*i], mic[2*i+1] = v, v
		}
	}
	r.Write(Buffers[3], Converter(flat(received)...))
	r.Write(Buffers[1], Converter(mic...))
	r.Put(buffersAt, Buffers[:]...)
	if r.Sensor != nil {
		r.Sensor(r)
	}
	r.Interrupt(ISR)
	row := Row{Ms: float64(r.At) / 48, Transmitting: r.Transmitting(), Muted: r.Word(Muted), Meter: int(int8(r.Byte(meterAt))), Gain: r.Float(gainOfPower)}
	row.Side, row.Audio = r.Phones()
	gain := math.Pow(10, r.Amplifier(Speaker)/20)
	row.Speaker = Map(row.Audio, func(v float64) float64 { return v * gain })
	row.Sent = r.ToTransmitter()
	if r.AfterRun != nil {
		r.AfterRun(r, &row)
	}
	r.Log = append(r.Log, row)
}

// ToTransmitter is what its converter gets in this block.
func (r *Radio) ToTransmitter() []complex128 {
	i, q := pairs(FromConverter(r.Read(Buffers[2], 256)))
	out := make([]complex128, Block)
	for n := range out {
		out[n] = complex(i[n], q[n]) - r.Zero
	}
	return out
}

// PowerOn is from reset. The first settings are there in time, or only come so many ms after the main loop has started.
func (r *Radio) PowerOn(late int) {
	r.T.Helper()
	r.Write(0x20000000, make([]byte, 0x14000))
	r.Write(0x20000000, r.FirstRAM())
	r.unknown()
	r.live, r.running, r.Log = true, false, nil
	config := r.Config
	if late > 0 {
		r.Config = make(Config, 0x60)
	}
	r.Run(Started)
	r.Config, r.Begun = config, len(r.Log) // the main loop goes round now
	r.Lost = true
	r.Passes(late / 10)
	r.Lost = false
}

// saved is a radio that receives, long after power-on.
type saved struct {
	*emu.Snapshot
	config  Config
	chip    map[int]int
	at      int
	since   int
	zero    complex128
	running bool
}

func (r *Radio) save() {
	r.saved = &saved{r.Snapshot(), slices.Clone(r.Config), map[int]int{}, r.At, r.Since, r.Zero, r.running}
	for k, v := range r.Chip {
		r.saved.chip[k] = v
	}
}

// Again puts it back to when it was ready, with a new log and an antenna without a station.
func (r *Radio) Again() {
	r.Restore(r.saved.Snapshot)
	copy(r.Config, r.saved.config)
	clear(r.Chip)
	for k, v := range r.saved.chip {
		r.Chip[k] = v
	}
	r.At, r.Since, r.Zero, r.running, r.live = r.saved.at, r.saved.since, r.saved.zero, r.saved.running, true
	r.Log, r.half, r.Jolt, r.Stations, r.random = nil, 0, nil, nil, emu.Rand(1)
	r.Close(0)
}

// Ready lets it receive for a while after power-on.
func (r *Radio) Ready() *Radio {
	r.T.Helper()
	r.PowerOn(0)
	r.Passes(3)
	r.Put(Muted, 1)
	if r.Has("rise") {
		r.PutFloat(riseAt, 1)
	}
	r.Passes(3)
	r.Zero += r.ToTransmitter()[0]
	r.save()
	return r
}

var (
	ready     = map[RadioView]*sync.Once{}
	readySets = map[RadioView]*saved{}
	readyLock sync.Mutex
)

// Receiver is a radio that has been on for a while. Only the first one of a kind has to start up; the others go on from there.
func Receiver(t testing.TB, v RadioView) *Radio {
	t.Helper()
	readyLock.Lock()
	once := ready[v]
	if once == nil {
		once = &sync.Once{}
		ready[v] = once
	}
	readyLock.Unlock()
	once.Do(func() {
		r := NewRadio(t, v).Ready()
		if v.Settled {
			SenderOf(r).Keyed(12, 12, 3)
			r.Passes(30)
			r.save()
		}
		first := r.saved
		readyLock.Lock()
		readySets[v] = first
		readyLock.Unlock()
	})
	r := NewRadio(t, v)
	readyLock.Lock()
	r.saved = readySets[v]
	readyLock.Unlock()
	check.That(t, r.saved != nil, "the radio %+v has not started", v)
	r.Again()
	return r
}

// Change is what a transmission brings: the times since the sound came back in ms, and per block the level in dB above what it was before, and how
// much more the S-meter shows.
type Change struct{ Ms, Level, Meter []float64 }

// AfterTransmitting receives for 0.2 s, transmits, and receives again, with a jolt, and other stations if then is not nil.
func (r *Radio) AfterTransmitting(jolt *Jolt, stations, then []Station, agc int) Change {
	r.T.Helper()
	r.Again()
	r.Config[AtAGC], r.Stations = byte(agc), stations
	r.Passes(20)
	before, meter := LevelOf(r.Log[len(r.Log)-150:]), r.Log[len(r.Log)-1].Meter
	r.Key(0xFF, true)
	r.Passes(3)
	r.Jolt = jolt
	if then != nil {
		r.Stations = then
	}
	r.Key(0, false)
	r.Passes(36)
	off := 0
	for n, row := range r.Log {
		if row.Transmitting {
			off = n + 1
		}
	}
	on := off + slices.IndexFunc(r.Log[off:], func(row Row) bool { return row.Muted == 0 })
	check.Equal(r.T, on-off, 79, "stock's 53 ms")
	var c Change
	for n := off; n < len(r.Log); n++ {
		c.Ms = append(c.Ms, r.Log[n].Ms-r.Log[on].Ms)
		c.Level = append(c.Level, LevelOf(r.Log[n:n+1])-before)
		c.Meter = append(c.Meter, float64(r.Log[n].Meter-meter))
	}
	return c
}

// Every10 is the mean level of every 10 ms from first to last.
func (c Change) Every10(first, last int) (out []float64) {
	for from := first; from < last; from += 10 {
		sum, n := 0.0, 0
		for i, ms := range c.Ms {
			if ms >= float64(from) && ms < float64(from+10) {
				sum += math.Pow(10, c.Level[i]/10)
				n++
			}
		}
		out = append(out, 10*math.Log10(sum/float64(n)))
	}
	return out
}

// Since is the level from this time on.
func (c Change) Since(ms float64) (out []float64) {
	for i, at := range c.Ms {
		if at >= ms {
			out = append(out, c.Level[i])
		}
	}
	return out
}

// LevelOf is that of the speaker in dB.
func LevelOf(rows []Row) float64 {
	sum, n := 0.0, 0
	for _, row := range rows {
		for _, x := range row.Speaker {
			sum += x * x
			n++
		}
	}
	return DB(math.Sqrt(sum/float64(n)) + 1e-9)
}

// Last is the end of the log.
func (r *Radio) Last(blocks int) []Row { return r.Log[len(r.Log)-blocks:] }

// Clear forgets the log.
func (r *Radio) Clear() { r.Log = nil }
