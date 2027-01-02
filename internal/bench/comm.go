package bench

import (
	"bytes"
	"encoding/binary"
	"slices"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The COMM jack on the back, with a computer at the other end of the cable: the serial port of the main unit, and the DMA that serves it.

const (
	dma2       = 0x40026400
	toComm     = dma2 + 0xB8 // stream 7
	fromComm   = dma2 + 0x88 // stream 5
	serial     = 0x40011000
	writeBytes = 0x0800AC24 // stock's own way out of this jack
	chipNumber = 0x1FFF7A10

	perMs  = 11.52 // bytes, each way
	header = 16    // bytes of a request ahead of its data
)

// What a computer can ask for, and the status that the radio answers.
const (
	AskLook = 'L'
	AskGet  = 'G'
	AskPut  = 'P'
	AskKeep = 'K'
	AskBoot = 'B'

	CommDone = iota - 5
	CommNotNow
	CommWrong
)

// Comm is the jack.
type Comm struct {
	*Booth
	Line    []byte // on its way to the radio
	Heard   []byte // what the radio has sent
	Printed []byte // by stock's way, which waits for each byte
	Resets  int    // so often has the radio started again
	ring    struct{ at, size, next int }
	out     struct{ at, size, next int }
	parts   [2]float64 // of a byte that the line has taken, each way
	place   int
}

// NewComm connects a computer to this radio.
func NewComm(b *Booth) *Comm {
	c := &Comm{Booth: b}
	b.PutHalf(chipNumber, 0x1234, 0x5678, 0x9ABC, 0xDEF0, 0x1111, 0x2222)
	b.OnRead(serial, serial+1, func(at, _ int) {
		if c.out.size == 0 {
			b.PutHalf(at, 0xC0)
		} else {
			b.PutHalf(at, 0)
		}
	})
	b.OnWrite(toComm, toComm+3, func(_, _, value int) {
		if value&1 == 0 {
			return
		}
		check.Equal(b.T, value, 0x08000441, "the stream that sends")
		check.That(b.T, c.out.size == 0, "it sends something else at the same time")
		c.out.at, c.out.size, c.out.next = b.Uint(toComm+12), b.Uint(toComm+4), 0
		check.Equal(b.T, b.Uint(toComm+8), serial+4)
	})
	b.OnWrite(fromComm, fromComm+3, func(_, _, value int) {
		c.ring.size = 0
		if value&1 == 0 {
			return
		}
		check.Equal(b.T, value, 0x08000501, "the stream that receives")
		c.ring.at, c.ring.size, c.ring.next = b.Uint(fromComm+12), b.Uint(fromComm+4), 0
		check.Equal(b.T, b.Uint(fromComm+8), serial+4)
		check.Equal(b.T, b.Half(serial+0x14)&0xC0, 0xC0, "the port asks for DMA")
	})
	b.Stub(writeBytes, func(r [4]int) int {
		check.That(b.T, c.out.size == 0, "stock prints into an answer")
		c.Printed = append(c.Printed, b.Read(r[1], r[2])...)
		return r[2]
	})
	b.OnReset(func() {
		check.Equal(b.T, c.out.size, 0, "it starts again in the middle of its answer")
		c.Resets++
	})
	b.Put(fromComm, 0) // it has listened already, but not to us
	b.AfterMs = c.ms
	b.Passes(2)
	return c
}

func (c *Comm) bytes(way int) int {
	c.parts[way] += perMs
	n := int(c.parts[way])
	c.parts[way] -= float64(n)
	return n
}

func (c *Comm) ms() {
	n := min(c.bytes(0), len(c.Line))
	for _, one := range c.Line[:n] {
		if c.ring.size == 0 {
			break // nobody listens
		}
		c.PutByte(c.ring.at+c.ring.next, int(one))
		c.ring.next = (c.ring.next + 1) % c.ring.size
		c.Put(fromComm+4, c.ring.size-c.ring.next)
	}
	c.Line = c.Line[n:]
	if n = min(c.bytes(1), c.out.size-c.out.next); c.out.size > 0 {
		c.Heard = append(c.Heard, c.Read(c.out.at+c.out.next, n)...)
		if c.out.next += n; c.out.next == c.out.size {
			c.out.size = 0
			c.Put(toComm, c.Uint(toComm)&^1)
		}
		c.Put(toComm+4, c.out.size-c.out.next)
	}
}

// Print is what stock does with its page, once a second.
func (c *Comm) Print(text string) {
	c.T.Helper()
	const at = 0x20020000 - 0x200 // free
	defer c.Registers()()
	before := c.Read(at, len(text))
	c.Write(at, []byte(text))
	check.Equal(c.T, c.Call(0x080144BC, 0, 1, at, len(text)), len(text), "it must think that all went out")
	c.Write(at, before)
}

// xmodem is the one of XMODEM.
func xmodem(data []byte) int {
	crc := 0
	for _, one := range data {
		crc ^= int(one) << 8
		for range 8 {
			if crc <<= 1; crc&0x10000 != 0 {
				crc ^= 0x11021
			}
		}
	}
	return crc
}

// Request is one as the computer sends it.
func Request(what byte, message, at, more int, data []byte) []byte {
	return frame("G90>", what, message, at, more, data)
}

func frame(magic string, what byte, message, at, more int, data []byte) []byte {
	out := append([]byte(magic), what, byte(message))
	out = binary.LittleEndian.AppendUint16(out, uint16(len(data)))
	out = binary.LittleEndian.AppendUint32(out, uint32(at))
	out = binary.LittleEndian.AppendUint16(out, uint16(more))
	return append(binary.LittleEndian.AppendUint16(out, uint16(xmodem(append(slices.Clone(out), data...)))), data...)
}

// CommReply is what the radio answers.
type CommReply struct {
	What            byte
	Message, Status int
	At              int
	Data            []byte
}

// Replies are all that it has sent, and nothing else may be there.
func (c *Comm) Replies() (all []CommReply) {
	c.T.Helper()
	for rest := c.Heard; len(rest) > 0; {
		if c.out.size > 0 && len(rest) < header+2048 {
			break // it is not all there yet
		}
		check.That(c.T, len(rest) >= header && bytes.HasPrefix(rest, []byte("G90<")), "it sends % x", rest[:min(len(rest), 40)])
		size := header + int(binary.LittleEndian.Uint16(rest[6:]))
		r := CommReply{rest[4], int(rest[5]), int(binary.LittleEndian.Uint16(rest[12:])), int(binary.LittleEndian.Uint32(rest[8:])), rest[header:size]}
		check.That(c.T, bytes.Equal(rest[:size], frame("G90<", r.What, r.Message, r.At, r.Status, r.Data)), "an answer is damaged")
		all, rest = append(all, r), rest[size:]
	}
	return all
}

// Asked sends one and waits for what comes, for up to half a second.
func (c *Comm) Asked(what byte, message, at, more int, data []byte) (CommReply, bool) {
	c.T.Helper()
	c.Heard = nil
	c.Line = append(c.Line, Request(what, message, at, more, data)...)
	for range 50 {
		c.Passes(1)
		if c.out.size == 0 && len(c.Heard) > 0 {
			all := c.Replies()
			check.Equal(c.T, len(all), 1, "answers")
			r := all[0]
			check.That(c.T, r.What == what && r.Message == message && r.At == at, "%+v is no answer to this", r)
			return r, true
		}
	}
	return CommReply{}, false
}

// Does is the same for what has to work.
func (c *Comm) Does(what byte, message, at, more int, data []byte) []byte {
	c.T.Helper()
	r, ok := c.Asked(what, message, at, more, data)
	check.That(c.T, ok, "%c: it does not answer", what)
	check.Equal(c.T, r.Status, CommDone, string(what))
	return r.Data
}

// CommVoice is a message as the computer has it.
type CommVoice struct {
	Samples, Loudest int
	Sum              uint32
	Sound            []byte
}

func (k CommVoice) about() []byte {
	return binary.LittleEndian.AppendUint32(Words(k.Samples, k.Loudest), k.Sum)
}

// Words are some, as bytes.
func Words(values ...int) []byte { return emu.Words(values...) }

// Seen is what the radio says about itself.
type Seen struct {
	Version, State int
	Chip           [12]byte
	Messages       [4]CommVoice // without the sound
}

// Look asks for it.
func (c *Comm) Look() (s Seen) {
	c.T.Helper()
	c.place++
	d := c.Does(AskLook, 0, c.place, 0, nil)
	check.Equal(c.T, len(d), 64)
	s.Version, s.State, s.Chip = int(d[0]), int(d[1]), [12]byte(d[4:16])
	for n := range s.Messages {
		w := d[16+12*n:]
		s.Messages[n] = CommVoice{Samples: int(binary.LittleEndian.Uint32(w)), Loudest: int(binary.LittleEndian.Uint32(w[4:])), Sum: binary.LittleEndian.Uint32(w[8:])}
	}
	return s
}

// SumOf is the one that is with a message in the flash.
func SumOf(sound []byte) (sum uint32) {
	for n := 0; n < len(sound); n += 4 {
		sum = sum<<5 | sum>>27
		sum ^= binary.LittleEndian.Uint32(sound[n:])
	}
	return sum
}

// Save takes a message out of the radio, as the page does.
func (c *Comm) Save(message int) CommVoice {
	c.T.Helper()
	k := c.Look().Messages[message]
	size := (k.Samples/2 + 3) / 4 * 4
	for at := 0; at < size; at += 2048 {
		k.Sound = append(k.Sound, c.Does(AskGet, message, at, min(2048, size-at), nil)...)
	}
	check.Equal(c.T, SumOf(k.Sound), k.Sum, "the sum")
	return k
}

// Load sends the sound of one to the radio. KeepIt has it put into the flash, and waits for that.
func (c *Comm) Load(k CommVoice, message int) {
	c.T.Helper()
	for at := 0; at < len(k.Sound); at += 1024 {
		c.Does(AskPut, message, at, 0, k.Sound[at:min(at+1024, len(k.Sound))])
	}
}

// KeepIt says how it went: the state is 0 if all is well.
func (c *Comm) KeepIt(k CommVoice, message int) (state int) {
	c.T.Helper()
	c.Does(AskKeep, message, 0, 0, k.about())
	c.Booth.Until(200, func() bool { state = c.Look().State; return state != 1 })
	return state
}
