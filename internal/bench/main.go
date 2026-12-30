package bench

import (
	"encoding/binary"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Config are the settings that the head sends to the main unit, 96 bytes.
type Config []byte

// Word is 32 bits of it.
func (c Config) Word(at int) int { return int(binary.LittleEndian.Uint32(c[at:])) }

// SetWord changes them.
func (c Config) SetWord(at, value int) { binary.LittleEndian.PutUint32(c[at:], uint32(value)) }

// Bits changes only some bits of a word.
func (c Config) Bits(at, mask, value int) { c.SetWord(at, c.Word(at)&^mask|value) }

// Where the config has something.
const (
	AtFreq    = 4
	AtMode    = 9
	AtAGC     = 0x0A
	AtHigh    = 0x0C // the edges of the filter
	AtLow     = 0x0D
	AtFlags   = 0x24
	AtPower   = 0x2C // W
	AtVolume  = 0x30 // and averaging, in bits 20 up
	AtQSK     = 0x33 // 0.1 s
	AtSpeed   = 0x3C
	AtKeyType = 0x3D
	AtTone    = 0x50 // Hz in bits 4 up, the CW volume below
	AtExtra   = 0x58 // zoom, and what our patches send

	FlagBreakIn = 1 << 16
	FlagAllowed = 1 << 17
	FlagPTT     = 0x80
	FlagTuner   = 0x20
)

// Of the main unit.
const (
	topOfLoop  = 0x0800B87E
	reset      = 0x0800B57C
	timerISR   = 0x0800ADD8
	audioGain  = 0x200001CC
	newFrame   = 0x2000D751
	Sending    = 0x20005AE8
	Muted      = 0x20003028 // blocks of audio until it is on again
	buffersAt  = 0x20001EA8
	theCodec   = 0x0800667C
	audioFloat = 0x20004BE8
)

// Buffers of the audio interrupt: audio out, in; to the transmitter, from the receiver.
var Buffers = [4]int{0x20014000, 0x20014200, 0x20014400, 0x20014600}

// Place is a call of the amplifier in the main loop.
type Place int

// All of them.
const (
	Changed    Place = 0x0800BC52
	Started    Place = 0x0800B730
	BackFromTX Place = 0x0800C368
	Tuned      Place = 0x0800C1C8
)

// Places are all of them.
var Places = []Place{Changed, Started, BackFromTX, Tuned}

// Main is the main unit from start-up on, in its own main loop, with the settings where the link puts them. Nothing here says where the firmware
// looks for them: a patch once read the volume from another address, and a test that made the same mistake let it pass.
type Main struct {
	*emu.Machine
	Config  Config
	Lost    bool        // no frames arrive from the head
	Chip    map[int]int // the registers of the codec
	Audio   float64     // the gain of received audio
	Loudest float64     // dB
	Writes  int         // how often the volume was set
	Been    map[Place]bool
	page    int
	top     emu.Stop
	watched bool
	forward func(start int) // code until the next pass of the main loop
	between func(ms int)    // what happens before each pass
}

var usual = sync.OnceValue(func() (get func(t testing.TB) Config) {
	var once sync.Once
	var c Config
	return func(t testing.TB) Config {
		once.Do(func() { c = emu.NewHead(t, emu.HeadPatches()...).Read(Settings, 0x60) })
		check.That(t, c != nil, "the head has not started")
		return append(Config(nil), c...)
	}
})

// UsualConfig is what the head sends after its first start, with the shortest QSK time.
func UsualConfig(t testing.TB) Config {
	t.Helper()
	c := usual()(t)
	c[AtQSK] = 1
	c[0x2B] &^= 8 // no beep at start-up: it waits for the timer
	return c
}

// NewMain has started and watches its gain.
func NewMain(t testing.TB, patches ...string) *Main {
	t.Helper()
	m := bareMain(t, true, patches)
	m.noRelays()
	m.SetVolume(6, CW)
	m.Run(Started)
	return m
}

func bareMain(t testing.TB, watched bool, patches []string) *Main {
	t.Helper()
	if len(patches) == 0 {
		patches = emu.MainPatches()
	}
	m := &Main{Machine: emu.New(t, patches...), Config: UsualConfig(t), Chip: map[int]int{}, Audio: 1, Loudest: math.Inf(-1), Been: map[Place]bool{}, watched: watched}
	m.top = m.NewStop(topOfLoop)
	m.forward = m.goOn
	m.between = func(ms int) {
		for range ms {
			m.Interrupt(timerISR)
		}
	}
	m.Skip(0x0800DFAC, 0x0800DF84, 0x0801418C) // delays, printf
	m.Skip(0x0800AEC8, 0x08006F24, 0x080065DC, 0x0800ACCC, 0x0800E5B8, 0x08005CA0, 0x08005BE8, 0x0800EAE4, 0x08006FC4, 0x08006F7C, 0x08013524,
		0x080134E4, 0x080052FC, 0x0800F078, 0x0800E9A4, 0x0800DEB0) // other hardware, antenna tuner
	m.Returns(1, 0x0801356C)
	m.Skip(0x080135C0, 0x0800E65C, 0x0800E31C) // timers, link
	m.unknown()
	m.Contacts()
	m.Stub(theCodec, m.codec)
	if watched {
		m.OnWrite(audioGain, audioGain+3, func(_, _, value int) {
			m.Audio = float64(math.Float32frombits(uint32(value)))
			m.Loudest = max(m.Loudest, m.Level())
		})
	} else {
		m.Audio = math.NaN()
	}
	for _, place := range Places {
		m.On(int(place), func() { m.Been[place] = true })
	}
	return m
}

// noRelays leaves out what tells the relays of the tuner something.
func (m *Main) noRelays() { m.Skip(relays, 0x080075F8) }

const relays = 0x080073D4

// unknown is what start-up code before this has left, and the calibration: anything, as on a real radio.
func (m *Main) unknown() {
	m.Put(0x2000BC68, 0x080057A9, 0x080057A9)
	r, calibration := emu.Rand(3), make([]int, 0x9C)
	for n := range calibration {
		calibration[n] = r.IntN(256)
	}
	m.PutByte(0x2000D754, calibration...)
}

// SetVolume is what the head sends from now on; Run decides when the first of it arrives.
func (m *Main) SetVolume(word, mode int) {
	m.Config.SetWord(AtVolume, word&0xFFFFFF|1<<24)
	m.Config[AtMode] = byte(mode)
}

// SetTone is that of CW, in Hz.
func (m *Main) SetTone(hz int) { m.Config.Bits(AtTone, 0xFFF0, hz<<4) }

// SetCWVolume is stock's part of it, up to 15.
func (m *Main) SetCWVolume(volume int) { m.Config.Bits(AtTone, 15, volume) }

func (m *Main) codec(r [4]int) int {
	chip, data := r[0], m.Read(r[1], 2)
	register, value := int(data[0]), int(data[1])
	switch {
	case chip == 0x30 && register == 0:
		m.page = value
	case chip == 0x30 && m.page == 1:
		m.Chip[register] = value
		if register == Speaker {
			m.Writes++
		}
		m.Loudest = max(m.Loudest, m.Level())
	}
	return 0
}

// Amplifiers of the codec.
const (
	AuxOut   = 0x11
	Sidetone = 0x12
	Speaker  = 0x13 // and phones
)

// Amplifier is the gain of one in dB.
func (m *Main) Amplifier(register int) float64 {
	value, ok := m.Chip[register]
	if !ok || value&0x40 != 0 {
		return math.Inf(-1)
	}
	return float64(value&63 - 64*(value>>5&1))
}

// Level is what the received audio gets on its way to the speaker, in dB.
func (m *Main) Level() float64 { return m.Amplifier(Speaker) + DB(m.Audio) }

// Transmitting says whether it is.
func (m *Main) Transmitting() bool { return m.Byte(Sending) == 1 }

func (m *Main) goOn(start int) {
	m.T.Helper()
	if at := m.Go(start, m.top); at != topOfLoop {
		m.T.Fatalf("the main loop hangs at %#x", at)
	}
}

// Passes of the main loop, with a frame from the head for every one, and 10 ms of its timer.
func (m *Main) Passes(n int) { m.T.Helper(); m.PassesOf(n, 10) }

// PassesOf are some of so many ms.
func (m *Main) PassesOf(n, ms int) {
	m.T.Helper()
	for range n {
		m.between(ms)
		if !m.Lost {
			m.Write(Frame, m.Config)
		}
		m.PutByte(newFrame, b2i(!m.Lost))
		m.forward(topOfLoop)
	}
}

// Until lets it go on until something is so.
func (m *Main) Until(what string, done func() bool) {
	m.T.Helper()
	for range 2000 {
		if done() {
			return
		}
		m.Passes(1)
	}
	m.T.Fatalf("it takes too long: %s", what)
}

// Key closes these contacts of the paddle, and waits until it transmits or receives.
func (m *Main) Key(paddle int, transmitting bool) {
	m.T.Helper()
	m.Close(paddle)
	for range 100 {
		if m.Transmitting() == transmitting {
			return
		}
		m.Passes(1)
	}
	m.T.Fatalf("it does not switch over: transmitting should be %v", transmitting)
}

// Run lets the settings arrive at this point, and returns the level that this leads to.
func (m *Main) Run(place Place) float64 {
	m.T.Helper()
	config := m.Config
	if place == BackFromTX { // turned while transmitting
		m.Config = m.Read(Frame, 0x60)
		m.Key(0xFF, true)
		m.Config = config
	}
	m.Loudest, m.Writes = math.Inf(-1), 0
	clear(m.Been)
	switch place {
	case Started:
		clear(m.Chip)
		m.SetReg(emu.SP, m.Stack-0x200)
		m.Write(Frame, config)
		m.forward(reset)
	case BackFromTX:
		m.Key(0, false)
	case Tuned:
		config[0x25] |= 0x20 // start the antenna tuner
		m.Passes(1)
		config[0x25] &^= 0x20
	default:
		m.Passes(1)
	}
	check.That(m.T, place == Changed || m.Been[place], "it did not come to %#x", int(place))
	return m.Level()
}

// Samples are what the converter gets from the audio interrupt, the sidetone and the speaker, of the second half of so many blocks. A tone replaces
// what the AGC lets through.
func (m *Main) Samples(blocks int) (side, speaker []float64) {
	m.T.Helper()
	tone := make([]float64, 32)
	for n := range tone {
		tone[n] = 0.01 * math.Sin(2*math.Pi*float64(n)/32)
	}
	defer m.On(0x0800957A, func() { m.PutFloat(audioFloat, tone...) }).Remove()
	m.Put(Muted, 1) // the rest of the half second of silence after start-up
	for n := range blocks {
		if n%3 != 2 {
			m.Interrupt(timerISR)
		}
		a, b := m.Listen()
		if n >= blocks/2 {
			side, speaker = append(side, a...), append(speaker, b...)
		}
	}
	return side, speaker
}

// Listen is one audio interrupt, and what it makes.
func (m *Main) Listen() (side, speaker []float64) {
	m.T.Helper()
	m.Put(buffersAt, Buffers[:]...)
	m.Interrupt(ISR)
	return m.Phones()
}

// Phones are the samples of the sidetone and of the speaker that the audio interrupt has just made.
func (m *Main) Phones() (side, speaker []float64) {
	return pairs(FromConverter(m.Read(Buffers[0], 256)))
}

func pairs(x []float64) (a, b []float64) {
	a, b = make([]float64, len(x)/2), make([]float64, len(x)/2)
	for n := range a {
		a[n], b[n] = x[2*n], x[2*n+1]
	}
	return a, b
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Patches is a list of them that can be compared: "" are all.
type Patches string

// Stock is without any.
const Stock Patches = "main"

// Without are all patches of the main unit but these.
func Without(names ...string) Patches { return Patches(strings.Join(emu.MainPatches(names...), " ")) }

// Names are those that it stands for: none for all of them.
func (p Patches) Names() []string { return strings.Fields(string(p)) }
