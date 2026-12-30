package emu

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
	"slices"
)

// An antenna, the tuner's parts, its relays and the sensors behind it, for the main unit's firmware in the emulator.
//
// The schematic says how the parts are connected, not how large they are. These sizes are from two logs of a real radio (2026-12-28): with them,
// half of its 506 readings come out right within 0.006, and the mean square of what is left is 0.017.

const parts = 8

// 8 coils in series, and 8 capacitors to ground on the transmitter's side of them or on the antenna's.
var (
	coils      = [parts]float64{0.0377e-6, 0.0674e-6, 0.1111e-6, 0.1635e-6, 0.376e-6, 0.7766e-6, 1.433e-6, 3.146e-6}
	capacitors = [parts]float64{11.4e-12, 28.2e-12, 50.7e-12, 115.0e-12, 205.2e-12, 483.3e-12, 935.8e-12, 1732.0e-12}
)

const (
	strayCoil, strayCapacitor   = 0.0762e-6, 33.3e-12
	atRadio, atAntenna, across  = 48.6e-12, 10.7e-12, 0.1e-12
	leaks, source               = 0.013 - 0.0305i, -0.0538 + 0.0173i
	sensorGain, sensorKnee, bow = 1.059, 0.1833, 0.0273
	capacitorLoss               = 0.015
)

// Dipole is what one for 10 m that is too long yet was on eight bands that day: Hz, and its reflection at the radio.
var Dipole = map[int]complex128{3_534_000: -0.6077 - 0.7198i, 7_056_000: -0.7144 + 0.4369i, 10_117_100: 0.4731 + 0.6275i,
	14_045_900: -0.1949 - 0.7936i, 18_081_000: -0.6807 + 0.2847i, 21_121_100: 0.3727 + 0.4162i, 24_893_000: 0.0161 - 0.3047i,
	28_060_000: -0.4415 - 0.4388i}

// Antenna is the impedance with this reflection at 50 ohms.
func Antenna(reflection complex128) complex128 { return 50 * (1 + reflection) / (1 - reflection) }

// AntennaAt has the reflection as a size and an angle.
func AntennaAt(reflection, degrees float64) complex128 {
	return Antenna(cmplx.Rect(reflection, degrees*math.Pi/180))
}

// SWR of a reflection.
func SWR(reflection float64) float64 {
	if reflection < 0.9999 {
		return (1 + reflection) / (1 - reflection)
	}
	return 9999
}

// Rand is always the same for a seed.
func Rand(seed int) *rand.Rand { return rand.New(rand.NewPCG(uint64(seed), 0x47393020)) }

// Uniform is a random number between these.
func Uniform(r *rand.Rand, from, to float64) float64 { return from + (to-from)*r.Float64() }

// ReflectedGain is how much more the sensor for the power that comes back shows.
const ReflectedGain = sensorGain

// Diode is what the one of a power sensor leaves of these volts. It shows nothing until it conducts.
func Diode(volts float64) float64 { return DiodeOf(volts, sensorKnee) }

// DiodeOf conducts from another voltage on, as at another temperature.
func DiodeOf(volts, knee float64) float64 { return bow * math.Log1p(math.Exp((volts-knee)/bow)) }

// Parts are how those of this tuner differ from the ones above.
type Parts struct {
	Coils, Capacitors, Leak float64 // times. 0 is 1
	Tolerance               float64 // each one is off by up to this
	Seed                    int
}

// Tuner is one with an antenna on one frequency.
type Tuner struct {
	Hz, omega  float64
	impedance  complex128
	leak       complex128
	coil       [256]complex128 // impedance of the chosen ones in series
	capacitor  [256]complex128 // admittance of the chosen ones
	reflection map[int]float64
}

// NewTuner has the parts of the real one.
func NewTuner(hz float64, impedance complex128) *Tuner { return NewTunerOf(hz, impedance, Parts{}) }

// NewTunerOf has others.
func NewTunerOf(hz float64, impedance complex128, p Parts) *Tuner {
	for _, v := range []*float64{&p.Coils, &p.Capacitors, &p.Leak} {
		if *v == 0 {
			*v = 1
		}
	}
	r := Rand(p.Seed)
	w := 2 * math.Pi * hz
	t := &Tuner{Hz: hz, omega: w, impedance: impedance, leak: complex(p.Leak, 0) * leaks, reflection: map[int]float64{}}
	var x, y [parts]complex128
	for n := range parts {
		l := coils[n] * p.Coils * (1 + p.Tolerance*Uniform(r, -1, 1))
		x[n] = 1 / (1/(complex(w*l, 0)*(0.0017+1i)) + complex(0, w*across))
	}
	for n := range parts {
		y[n] = complex(capacitors[n]*p.Capacitors*(1+p.Tolerance*Uniform(r, -1, 1)), 0)
	}
	for number := range 256 {
		c := complex(strayCapacitor, 0)
		for n := range parts {
			if number>>n&1 == 1 {
				t.coil[number] += x[n]
				c += y[n]
			}
		}
		t.coil[number] += complex(0, w*strayCoil)
		t.capacitor[number] = complex(0, w) * c * complex(1, -capacitorLoss)
	}
	return t
}

// Gamma is the reflection with these coils and capacitors.
func (t *Tuner) Gamma(coils, capacitors int, atAntennaSide, in bool) complex128 {
	z := t.impedance
	if in {
		x, y, radio := t.coil[coils], t.capacitor[capacitors], complex(0, t.omega*atRadio)
		load := 1/t.impedance + complex(0, t.omega*atAntenna)
		if atAntennaSide {
			z = 1 / (1/(1/(load+y)+x) + radio)
		} else {
			z = 1 / (1/(1/load+x) + y + radio)
		}
	}
	return (z - 50) / (z + 50)
}

func (t *Tuner) of(word int) complex128 {
	return t.Gamma(word&255, word>>8&255, word>>23&1 == 1, word>>22&1 == 1)
}

// Seen is what the sensors make of it: reflected to forward, and how much goes forward with this load.
func (t *Tuner) Seen(word int) (ratio, load float64) {
	g := t.of(word)
	return sensorGain * cmplx.Abs(g+t.leak*complex(14e6/t.Hz, 0)) / cmplx.Abs(1+source*g), 1 / cmplx.Abs(1-0.3*g)
}

// Reflection is that with this word for the relays. Bit 22: the tuner is in.
func (t *Tuner) Reflection(word int) float64 {
	word &= 0xC0FFFF
	r, ok := t.reflection[word]
	if !ok {
		r = cmplx.Abs(t.of(word))
		t.reflection[word] = r
	}
	return r
}

// Best is what the best of all 131,072 settings would give.
func (t *Tuner) Best() float64 { best, _ := t.BestWord(); return best }

// BestWord is the setting for it, too, without the bit for the tuner itself.
func (t *Tuner) BestWord() (best float64, word int) {
	best = math.Inf(1)
	for side := range 2 {
		for coils := range 256 {
			for capacitors := range 256 {
				if g := cmplx.Abs(t.Gamma(coils, capacitors, side == 1, true)); g < best {
					best, word = g, side<<23|capacitors<<8|coils
				}
			}
		}
	}
	return best, word
}

// Sizes are all the numbers of the radio above with which the search can calculate, too: uH, pF, and the others as they are.
func Sizes() []float64 {
	out := []float64{strayCoil * 1e6, strayCapacitor * 1e12, atRadio * 1e12, atAntenna * 1e12, across * 1e12, capacitorLoss, real(leaks), imag(leaks), real(source),
		imag(source), sensorGain, sensorKnee, bow}
	for n := range parts {
		out = append(out, coils[n]*1e6, capacitors[n]*1e12)
	}
	return out
}

// Of the main unit.
const (
	Converter = 0x200016A0
	Relays    = 0x20001ED0
	Cycles    = 0xE0001004
	WantedDB  = 0x20002024 // stock's power control: dB over 1 mW, plus 1
)

// Change is a relay that moves.
type Change struct {
	Ms  float64
	Bit int
	On  bool
}

// Sent is a word for the relays, and when it was sent.
type Sent struct {
	Ms   float64
	Word int
}

// Bench is a main unit with a tuner and an antenna. It only runs the search and what belongs to it.
type Bench struct {
	*Machine
	Plug
	Tuner    *Tuner
	Ms       float64
	Words    []Sent
	Moves    int // of relays
	Contacts int // as they are now
	since    float64
	changes  []Change
	told     int
	times    [2][24]float64
	random   *rand.Rand
	drive    float64
	sensors  [2]float64
	part     float64
	forward  [5]int // what stock makes of it every ms, for its own search: 0x0800e31c
	back     [5]int
	at       int
	smooth   float64
}

// Plug is how an antenna and the radio behave: see Usual.
type Plug struct {
	Slowest  float64 // ms that a relay takes at most. Each has its own time, and another one to let go
	Noise    float64 // steps of the converter
	Late     float64 // ms until the power comes
	Seed     int
	NoSupply bool
}

// Usual is as the real radio.
var Usual = Plug{Slowest: 6, Noise: 0.7, Late: 32, Seed: 1}

// NewBench puts this machine on one.
func NewBench(m *Machine) *Bench {
	b := &Bench{Machine: m}
	m.Skip(0x080130FC)       // a byte to the relays' shift registers ...
	m.On(0x080073F2, b.sent) // ... and the word is known here
	m.Stub(0x0800DFAC, func(r [4]int) int { b.Wait(float64(max(r[0]-1, 0)) * 0.978); return 0 })
	m.Stub(0x0800DF84, func(r [4]int) int { b.Wait(float64(r[0]) * 0.978e-3); return 0 })
	m.Stub(0x0800AA84, func([4]int) int { b.SetWatts(m.S(0)); b.since = b.Ms; return 0 })
	m.Put(0x40015408, 2) // the port is always ready
	b.Connect(nil, Usual)
	return b
}

// Connect connects another antenna, or none, and begins again.
func (b *Bench) Connect(t *Tuner, how Plug) {
	*b = Bench{Machine: b.Machine, Plug: how, Tuner: t, random: Rand(how.Seed)}
	for on := range b.times {
		for bit := range b.times[on] {
			b.times[on][bit] = Uniform(b.random, 0.5, 1) * how.Slowest
		}
	}
	b.SetWatts(5)
	b.told = b.Word(Relays) & 0xFFFFFF
	b.Contacts = b.told
	b.Put(Cycles, 0)
}

// Watts is what the firmware wants to send.
func (b *Bench) Watts() float64 { return (math.Pow(10, b.Float(WantedDB)/10) - 1) / 1000 }

// SetWatts changes that.
func (b *Bench) SetWatts(watts float64) { b.PutFloat(WantedDB, 10*math.Log10(1+1000*watts)) }

// Out is the power that goes out, in W.
func (b *Bench) Out() float64 {
	_, load := b.Tuner.Seen(b.Contacts)
	return 5 * math.Pow(b.drive*load/0.8, 2)
}

// Tell is what the firmware does after it has a new word for the relays, for a test in the place of its search.
func (b *Bench) Tell() { b.sent() }

func (b *Bench) sent() {
	word := b.Word(Relays) & 0xFFFFFF
	changed := (word ^ b.told) & 0xC0FFFF
	for bit := range 24 {
		if changed>>bit&1 == 1 {
			on := word >> bit & 1
			b.changes = append(b.changes, Change{b.Ms + b.times[on][bit], bit, on == 1})
			b.Moves++
		}
	}
	if changed != 0 {
		b.Words = append(b.Words, Sent{b.Ms, word})
	}
	b.told = word
}

// Values are forward and reflected, as the converter has them now.
func (b *Bench) Values() (forward, back int) {
	b.changes = slices.DeleteFunc(b.changes, func(c Change) bool {
		if c.Ms > b.Ms {
			return false
		}
		b.Contacts &^= 1 << c.Bit
		if c.On {
			b.Contacts |= 1 << c.Bit
		}
		return true
	})
	if b.Tuner == nil {
		return 0, 0
	}
	return b.sense()
}

// sense: the power is there after 40 ms, too much of it at first, and then it creeps up. The sensors rise at once, and fade with 1.45 ms.
func (b *Bench) sense() (forward, back int) {
	t, dt := b.Ms-b.since, b.part
	ratio, load := b.Tuner.Seen(b.Contacts)
	goal := 0.8 * math.Sqrt(b.Watts()/5)
	switch {
	case t < b.Late || b.NoSupply:
		b.drive = 0
	case t < b.Late+14:
		b.drive = goal * 1.05 * (t - b.Late) / 14
	default: // quick when it is too much, else slow
		off, tau := goal-b.drive*load, 90.0
		if off < 0 {
			tau = 6
		}
		b.drive += off * (1 - math.Exp(-dt/tau))
	}
	var out [2]int
	for n, v := range [2]float64{b.drive * load, ratio * b.drive * load} {
		there, tau := Diode(v), 1.45
		if there > b.sensors[n] {
			tau = 0.3
		}
		b.sensors[n] += (there - b.sensors[n]) * (1 - math.Exp(-dt/tau))
		out[n] = min(4095, max(0, int(math.RoundToEven(b.sensors[n]*1241+3.5+b.Noise*b.random.NormFloat64()))))
	}
	return out[0], out[1]
}

// Wait lets time pass.
func (b *Bench) Wait(ms float64) {
	for ms > 0 {
		b.part = min(ms, 0.978)
		ms -= b.part
		b.Ms += b.part
		forward, back := b.Values()
		b.PutHalf(Converter+2, forward, back)
		if b.part > 0.5 {
			b.tick(forward, back)
		}
	}
	b.Put(Cycles, int(b.Ms*180_000))
}

func (b *Bench) tick(forward, back int) {
	b.forward[b.at], b.back[b.at] = forward, back
	b.at = (b.at + 1) % 5
	f, r, now := 0, 0, 0.0
	for n := range 5 {
		f, r = f+b.forward[n], r+b.back[n]
	}
	if f > 10 {
		now = float64(r) / float64(f)
	}
	b.smooth = (b.smooth + now) / 2
	b.PutFloat(0x2000D69C, b.smooth)
}
