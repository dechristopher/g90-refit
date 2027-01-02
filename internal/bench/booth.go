package bench

import (
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The voice messages: recorded from the microphone, kept in the flash, and sent by the whole main unit.

// What the head asks for.
const (
	LookAt = iota
	SendIt
	RecordIt
	StopIt
	HearIt
	SaveIt
	DeleteIt
	TalkIt = RecordIt | 8 // with the microphone's key
)

// What the main unit answers: how it is with the message, or what it does.
const (
	IsEmpty = iota
	IsSaved
	IsNotSaved
	IsRecording
	IsPlaying
	IsWriting
	HasFailed
	IsInUse // by something else
)

// Of the main unit.
const (
	Extra       = 0x10000000 // RAM that stock does not use
	ExtraSize   = 0x10000
	Sectors     = 0x08080000 // of the flash: one of these for each message
	SectorSize  = 0x20000
	VoiceState  = 0x2002E000      // the memory of voice-main
	VoiceAt     = VoiceState + 24 // samples so far
	VoiceLength = VoiceState + 32 // of the recording
	VoiceLoud   = VoiceState + 36 // the loudest of them
	Requests    = 0x2000BCA4      // bits: who wants to transmit
	ByMessage   = 0x40            // one of them
	VoiceAnswer = 1 << 27         // in KeyReply: it is one about voice messages
	ChipSize    = 0x1FFF7A20      // the flash of the processor, behind 16 other bits, in KB
	FlashOption = controller + 0x14
	ExtraClock  = 0x40023830
	controller  = 0x40023C00
	chipAt      = 0x1FFF7000

	Socket = 0x20  // for PTT, as a contact
	MicKey = 0x400 // in emu.Keys
)

// Cells is the controller of the flash and the memory behind it. Anything the real one would not take ends the test. So does anything that could read the
// flash while it is busy: a program in there, an interrupt, or the data cache.
type Cells struct {
	m       *emu.Machine
	Hangs   bool  // it stays busy. The program then does not wait for as long as it would, but goes on as if it had
	Erased  []int // sectors
	Words   int   // so many were written
	Sticks  bool  // erasing does nothing
	Fails   int   // the word that does not come out right, or 0
	broken  int
	keys    []int
	Locked  bool
	control int
	status  int
}

func newCells(m *emu.Machine) *Cells {
	c := &Cells{m: m, Locked: true}
	m.RunsIn(VoiceState)
	m.PutHalf(ChipSize, 0, 1024)
	m.Put(FlashOption, 0x0FFFAAED)
	m.Put(controller, 0x705)
	m.OnRead(controller, controller+0x17, c.read)
	m.OnWrite(controller, controller+0x17, c.register)
	m.OnWrite(0x08000000, 0x080FFFFF, c.program)
	return c
}

func (c *Cells) read(at, _ int) {
	switch at - controller {
	case 0xC:
		c.m.Put(at, c.status|b2i(c.Hangs)<<16)
		if c.Hangs {
			c.m.SetReg(emu.R6, 1) // the last time that it looks
		}
		if c.broken != 0 {
			c.m.Put(c.broken, 0x12345678)
		}
	case 0x10:
		c.m.Put(at, c.control|b2i(c.Locked)<<31)
	}
}

func (c *Cells) register(at, size, value int) {
	t := c.m.T
	value &= 0xFFFFFFFF
	switch at -= controller; {
	case size != 4:
		t.Fatalf("%d bytes for %#x of the controller", size, at)
	case at == 0:
		check.Equal(t, value&^0x1800|0x400, 0x705)
	case at == 4:
		c.keys = append(c.keys, value)
		c.Locked = c.Locked && !slices.Equal(c.keys[max(len(c.keys)-2, 0):], []int{0x45670123, 0xCDEF89AB})
	case at == 0xC:
		c.status &^= value
	case at == 0x10:
		check.That(t, !c.Locked, "the controller is locked")
		c.Locked, c.control = value>>31 != 0, value&0x7FFFFFFF&^(1<<16)
		if value&(1<<16) != 0 {
			c.isAlone()
			sector := value >> 3 & 15
			check.That(t, value&^(0xF<<3) == 0x10202 && sector >= 8 && sector <= 11, "it would erase with %#x", value)
			if !c.Sticks {
				c.m.Write(Sectors+(sector-8)*SectorSize, slices.Repeat([]byte{0xFF}, SectorSize))
			}
			c.Erased = append(c.Erased, sector)
		}
	default:
		t.Fatalf("something for %#x of the controller", at)
	}
}

// isAlone makes sure that nothing but this piece of program, which is in RAM, can want something from the flash.
func (c *Cells) isAlone() {
	pc := c.m.Reg(emu.PC)
	check.That(c.m.T, pc >= VoiceState && pc < VoiceState+0x400, "the program is at %#x", pc)
	check.Equal(c.m.T, c.m.Reg(emu.PRIMASK), 1, "the interrupts are on")
	check.Equal(c.m.T, c.m.Word(controller)&(1<<10), 0, "the data cache is on")
}

func (c *Cells) program(at, size, _ int) {
	c.isAlone()
	check.That(c.m.T, size == 4 && at%4 == 0 && at >= Sectors && !c.Locked && c.control == 0x201, "%d bytes for %#x of the flash", size, at)
	check.That(c.m.T, c.m.Word(at) == -1, "%#x is written twice", at)
	if c.Words++; c.Words == c.Fails { // as if this cell were worn out
		c.broken = at
	}
}

// Booth is a radio with somebody at its microphone, who speaks all the time or is silent.
type Booth struct {
	*Sender
	Cells  *Cells
	Speech []float64
	Spoken int
	number int // of the last request
	count  int
}

// NewBooth has received for a while, with empty flash and whatever in the extra RAM. The mode is USB if the view has none.
func NewBooth(t testing.TB, v RadioView) *Booth {
	t.Helper()
	v.Mode, v.Low, v.High = or(v.Mode, USB), 4, 54
	if v.Mode == AM {
		v.Low, v.High = 2, 80
	}
	b := &Booth{Sender: NewSender(t, v)}
	b.Cells = newCells(b.Machine)
	b.Mic = func(int) []float64 {
		out := make([]float64, Block)
		if b.Spoken < len(b.Speech) {
			copy(out, b.Speech[b.Spoken:])
		}
		b.Spoken += Block
		return out
	}
	r := emu.Rand(7)
	b.Write(Extra, junk(r.IntN, ExtraSize))
	b.Write(VoiceState, junk(r.IntN, 0x400))
	b.Write(Sectors, slices.Repeat([]byte{0xFF}, 4*SectorSize))
	b.Put(ExtraClock, b.Word(ExtraClock)&^(1<<20))
	b.Passes(2)
	b.Clear()
	return b
}

// OnReset is what happens when the unit starts again. The bootloader is not here, so then comes the top of the main loop.
func (b *Booth) OnReset(f func()) {
	const at = 0xE000ED0C
	b.PutHalf(0x40020414, 1<<8) // PB8 holds the supply, since power-on. Without it fault-main takes the radio for switched off
	b.OnWrite(at, at+3, func(_, _, value int) {
		check.Equal(b.T, value, 0x05FA0004)
		f()
		b.SetReg(emu.PRIMASK, 0)
		b.SetReg(emu.PC, topOfLoop)
		b.Halt()
	})
}

func junk(random func(int) int, size int) []byte {
	out := make([]byte, size)
	for n := range out {
		out[n] = byte(random(256))
	}
	return out
}

// Passes are some of the main loop.
func (b *Booth) Passes(n int) { b.T.Helper(); b.PassesOf(n, 10) }

// PassesOf are some of so many ms.
func (b *Booth) PassesOf(n, ms int) {
	b.T.Helper()
	b.Sender.PassesOf(n, ms)
	b.PutByte(LinkIsLost, b2i(b.Lost)) // the link's own 1 ms code does not run here
}

// Until lets it go on until something is so, for at most so many passes, and says how many it took.
func (b *Booth) Until(most int, done func() bool) int {
	b.T.Helper()
	for n := range most {
		if done() {
			return n
		}
		b.Passes(1)
	}
	b.T.Fatalf("it takes more than %d passes of the main loop", most)
	return 0
}

// Ask is what the head does, for a message from 0 to 3. pause: in half seconds, for SendIt.
func (b *Booth) Ask(action, message, pause int) {
	b.count = b.count%7 + 1 // the head never takes the last number again
	b.number = b.count
	b.Config.SetWord(AtExtra, b.number<<29|29<<24|message<<6|action<<8|pause<<11)
}

// AskNothing any more: the page is closed, or a message stopped.
func (b *Booth) AskNothing() { b.number = 0; b.Config.SetWord(AtExtra, 0) }

// Answer is that of the main unit.
type Answer struct {
	State  int
	Tenths int // of a second
	Level  int // of the microphone, up to 15
	Busy   bool
}

// Told reads it.
func (b *Booth) Told() Answer {
	b.T.Helper()
	word := b.Uint(KeyReply)
	check.That(b.T, word&VoiceAnswer != 0 && word&7 == b.number, "%#x is no answer to number %d", word, b.number)
	return Answer{word >> 4 & 7, word >> 7 & 255, word >> 15 & 15, word&8 != 0}
}

// Busy says whether it still does something.
func (b *Booth) Busy() bool { b.T.Helper(); return b.Told().Busy }

// IsDone waits until it does not.
func (b *Booth) IsDone() { b.T.Helper(); b.Until(2000, func() bool { return !b.Busy() }) }

// Do asks for something and lets it begin.
func (b *Booth) Do(action, message int) { b.T.Helper(); b.Ask(action, message, 0); b.Passes(3) }

// Speak begins to say something into the microphone.
func (b *Booth) Speak(speech []float64) { b.Speech, b.Spoken = speech, 0 }

// Switch is the microphone's key, a lever of the paddle, or the socket on the back; or it leaves the band, changes to CW, or loses the link.
func (b *Booth) Switch(what string, on bool) {
	b.T.Helper()
	switch what {
	case "left", "right", "socket":
		bit := map[string]int{"left": Dit, "right": Dah, "socket": Socket}[what]
		b.Close(b.Closed()&^bit | bit*b2i(on))
	case "mode":
		b.Config[AtMode] = map[bool]byte{true: CW, false: USB}[on]
	case "link":
		b.Lost = on
	case "key":
		b.PTT(on)
	case "band":
		b.Config.Bits(AtFlags, FlagBreakIn|FlagAllowed, (FlagBreakIn|FlagAllowed)*b2i(!on))
	default:
		b.T.Fatal(what)
	}
}

// Asks says who wants to transmit.
func (b *Booth) Asks() int { return b.Word(Requests) }

// Live is the microphone's key, or the socket for one, and this speech. What is sent.
func (b *Booth) Live(speech []float64) []complex128 {
	b.T.Helper()
	b.Clear()
	b.Speak(nil)
	b.Close(Socket)
	b.Until(2000, b.Transmitting)
	b.Passes(7)
	b.Speak(speech)
	b.Until(2000, func() bool { return b.Spoken >= len(speech) })
	b.Speak(nil)
	b.Close(0)
	b.Until(2000, func() bool { return !b.Transmitting() })
	return SentIn(b.OnAir())
}

// SendAll sends a message. What is sent.
func (b *Booth) SendAll(message int) []complex128 {
	b.T.Helper()
	b.Clear()
	b.Do(SendIt, message)
	check.That(b.T, b.Busy(), "it does not begin: %+v", b.Told())
	b.IsDone()
	b.AskNothing()
	b.Until(2000, func() bool { return !b.Transmitting() })
	return SentIn(b.OnAir())
}

// Record makes a recording of that, and does not save it.
func (b *Booth) Record(speech []float64, message int) Answer {
	b.T.Helper()
	b.Do(LookAt, message)
	b.Do(RecordIt, message)
	b.Until(2000, func() bool { return b.Told().Tenths > 0 })
	b.Speak(speech)
	b.Until(2000, func() bool { return b.Spoken >= len(speech) })
	b.Speak(nil)
	b.Passes(16)
	b.Do(StopIt, message)
	return b.Told()
}

// Keep makes one and saves it.
func (b *Booth) Keep(speech []float64, message int) Answer {
	b.T.Helper()
	b.Record(speech, message)
	b.Do(SaveIt, message)
	b.IsDone()
	return b.Told()
}

// AudioOf is all the audio in the log: the sidetone, and what is received.
func AudioOf(rows []Row) (side, audio []float64) {
	for _, row := range rows {
		side, audio = append(side, row.Side...), append(audio, row.Audio...)
	}
	return side, audio
}

// Short is 2 s of speech for a microphone, up to 0.3 of what it takes.
var Short = sync.OnceValue(func() []float64 { return Loud(Reals(Voice(2, Pause{0.8, 1.1})), 0.3) })

var keptShort struct {
	sync.Once
	sectors []byte
}

// NewBoothWith is one that has saved Short as its first message.
func NewBoothWith(t testing.TB, v RadioView) *Booth {
	t.Helper()
	check.NeedsStock(t)
	keptShort.Do(func() {
		b := NewBooth(t, RadioView{})
		b.Keep(Short(), 0)
		keptShort.sectors = b.Read(Sectors, 4*SectorSize)
	})
	check.That(t, keptShort.sectors != nil, "there is no recording")
	b := NewBooth(t, v)
	b.Write(Sectors, keptShort.sectors)
	return b
}

// WithVOX lets a voice switch over to transmitting, with this delay.
func (b *Booth) WithVOX(delay int) {
	b.Config.Bits(AtFlags, 0, 1<<19)
	b.Config.SetWord(AtFlags+4, 60|delay<<14)
}

// ---- how recordings sound ----

// outline is the level of every 10 ms, without what is 40 dB below the loudest.
func outline(x []float64) []float64 {
	p := Smooth(Map(x, func(v float64) float64 { return v * v }), Even(1920))
	least := Most(p) * 1e-4
	out := make([]float64, 0, len(p)/480+1)
	for n := 0; n < len(p); n += 480 {
		out = append(out, PowerDB(p[n]+least))
	}
	return out
}

// Unlike is how much the outlines of two recordings differ, in dB, where they fit best.
func Unlike(a, b []float64) float64 {
	x, y, best := outline(a), outline(b), math.Inf(1)
	for shift := -60; shift < 60; shift++ {
		p, q := x[max(0, shift):], y[max(0, -shift):]
		n := min(len(p), len(q))
		if float64(n) <= 0.8*float64(min(len(x), len(y))) {
			continue
		}
		sum := 0.0
		for i := range n {
			sum += (p[i] - q[i]) * (p[i] - q[i])
		}
		best = min(best, math.Sqrt(sum/float64(n)))
	}
	return best
}

// UnlikeInShape does it for two of any loudness.
func UnlikeInShape(a, b []float64) float64 { return Unlike(Loud(a, 1/Peak(a)), Loud(b, 1/Peak(b))) }
