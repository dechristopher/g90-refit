package bench

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/emu"
)

// Modes, as the firmware numbers them.
const (
	LSB = iota
	LData
	USB
	UData
	CW
	CWR
	FM
	AM
	SSB = USB
)

// Of the main unit.
const (
	Frame   = 0x2000D968 // the settings from the head
	Pixels  = 0x20005B0C
	DrawNow = 0x2000BC5C // not 0: the main loop shall make a picture
	DrawIt  = 0x08008034
	Window  = 0x20009C5C
	ISR     = 0x0800880C // the audio interrupt
)

// Spans are those of zoom.h in Hz, by the code in the settings: 0, and 41 up. 1 to 39 were other spans before V1.107.
var (
	SpanTable = sync.OnceValue(func() (out []int) {
		text, err := os.ReadFile(filepath.Join(emu.Project().Root, "patches", "zoom.h"))
		if err != nil {
			panic(err)
		}
		table := regexp.MustCompile(`(?s)span_hz\[\] = \{.*?\n(.*?)\}`).FindSubmatch(text)
		for part := range strings.SplitSeq(string(table[1]), ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				panic(err)
			}
			out = append(out, n)
		}
		return out
	})
	Codes = sync.OnceValue(func() (out []int) {
		for n := range SpanTable() {
			out = append(out, codeOf(n))
		}
		return out
	})
)

func codeOf(n int) int {
	if n == 0 {
		return 0
	}
	return 40 + n
}

// Span is that of a code.
func Span(code int) int {
	if code == 0 {
		return SpanTable()[0]
	}
	return SpanTable()[code-40]
}

// Signal is what comes from the antenna, 48,000 times in a second. n: which sample
type Signal func(n int) complex128

// Tone is one that is so many Hz to the right of the center on the display.
func Tone(hz, level float64) Signal {
	return func(n int) complex128 {
		return cmplx.Rect(level, -2*math.Pi*hz*float64(n)/48000)
	}
}

// Noise is a fixed function of the number of the sample.
func Noise(level float64) Signal {
	r := emu.Rand(1)
	x := make([]complex128, 16384)
	for n := range x {
		x[n] = White(r, level)
	}
	return func(n int) complex128 { return x[n%len(x)] }
}

// White is one sample of noise.
func White(r *rand.Rand, level float64) complex128 {
	return complex(level*r.NormFloat64(), level*r.NormFloat64())
}

// Samples are those of some signals together, as the firmware has them: floats, I and Q in turn.
func Samples(signals []Signal, first, count int) []byte {
	out := make([]float64, 0, 2*count)
	for n := first; n < first+count; n++ {
		var z complex128
		for _, s := range signals {
			z += s(n)
		}
		out = append(out, real(z), imag(z))
	}
	return emu.Floats(out...)
}

// StationAt is where a station on the frequency of the dial is, seen from the receiver, with RIT 0.
func StationAt(mode, pitch int) int {
	switch mode {
	case CW:
		return pitch
	case CWR:
		return -pitch
	case AM, FM:
		return -100
	}
	return 0
}

// Middle is where the dial is, in pixels from the left edge. offset: of the dial from the receiver.
func Middle(code, offset int) float64 {
	if code != 0 {
		return 80.5
	}
	return 80 + float64(offset)/300
}

// Column is that of what is so many Hz from the dial, on the screen or not. Without rounding, as it has to be exact.
func Column(away, code, offset int) int {
	span := Span(code)
	above, below := 2*160*away+161*span, 2*span
	if code == 0 {
		above, below = 300*160*away+80*300*span+offset*span, 300*span
	}
	n := above / below
	if above%below < 0 {
		n--
	}
	return n
}

// Scope is a main unit that only makes pictures.
type Scope struct{ *emu.Machine }

// View is what the head has set.
type View struct{ Code, Mode, Pitch, Ave, RIT, XIT int }

// NewScope has the patch for the zoom, or these. Mode, Pitch and Ave are SSB, 700 and 1 if they are 0.
func NewScope(t testing.TB, v View, patches ...string) *Scope {
	t.Helper()
	if len(patches) == 0 {
		patches = []string{"zoom-main"}
	}
	m := &Scope{emu.New(t, patches...)}
	hann := make([]float64, 0, 2048)
	for n := range 1024 {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(n)/1024)
		hann = append(hann, w, w)
	}
	m.PutFloat(Window, hann...)
	m.Set(v)
	return m
}

// Set is a frame from the head.
func (m *Scope) Set(v View) {
	if v.Mode == 0 {
		v.Mode = SSB
	}
	if v.Pitch == 0 {
		v.Pitch = 700
	}
	if v.Ave == 0 {
		v.Ave = 1
	}
	f := make([]byte, 0x60)
	f[9] = byte(v.Mode)
	xit := 0xFFFF
	if v.XIT != 0 {
		xit = 2 * v.XIT & 0xFFFF
	}
	for at, word := range map[int]int{0x50: v.Pitch << 4, 0x30: v.Ave << 20, 0x58: v.Code, 0x54: xit<<16 | v.RIT&0xFFFF} {
		copy(f[at:], emu.Words(word))
	}
	m.Write(Frame, f)
	m.PutByte(0x200001CA, v.Mode)
	m.PutHalf(0x200003B2, v.Pitch)
}

// struct zoom and struct tap in the hook
const (
	ZoomState = 0x20018000
	ringSize  = 8192
	tapSize   = 16 + 3*(58+32)*8 + ringSize + 4096 + 296
	Received  = ZoomState + 24
	Sent      = ZoomState + 24 + tapSize
	ringAt    = 16 + 3*90*8
	sumsAt    = tapSize - 4096 - 296
)

// Rate is that of a tap: only every so many samples count.
func (m *Scope) Rate(tap int) int { return m.Word(tap + 4) }

// Ring is what a tap has collected.
func (m *Scope) Ring(tap int) []complex128 {
	x := m.ReadFloats(tap+ringAt, ringSize/4)
	out := make([]complex128, len(x)/2)
	for n := range out {
		out[n] = complex(x[2*n], x[2*n+1])
	}
	return out
}

// Bins are the levels behind the picture.
func (m *Scope) Bins() []float64 { return m.ReadFloats(Received+sumsAt, 1024) }

// Show runs long enough to fill the ring, then the firmware's routine for the spectrum, and returns the 160 levels.
func (m *Scope) Show(signals ...Signal) []int {
	m.T.Helper()
	return m.show("feed_received", 0x200058FC, 1, Received, signals)
}

// ShowSent is the same while transmitting.
func (m *Scope) ShowSent(signals ...Signal) []int {
	m.T.Helper()
	return m.show("feed_transmitted", 0x200056F8, 1000, Sent, signals)
}

func (m *Scope) show(name string, at int, scale float64, tap int, signals []Signal) []int {
	m.T.Helper()
	if m.Has(name) {
		louder := []Signal{func(n int) (z complex128) {
			for _, s := range signals {
				z += s(n)
			}
			return z * complex(scale, 0)
		}}
		for n := 0; n < 36 || n < 36*m.Rate(tap); n++ {
			m.Write(at, Samples(louder, 32*n, 32))
			m.Call(name)
		}
	}
	m.Write(0x20007C5C, Samples(signals, 0, 1024))
	m.PutByte(DrawNow, 1)
	m.Call(DrawIt)
	return m.Picture()
}

// Picture is what goes to the head.
func (m *Scope) Picture() []int { return emu.AsHalves(m.Read(Pixels, 320)) }

// Levels are those of all pixels in dB, before the display takes its reference off.
func (m *Scope) Levels() []float64 {
	out := make([]float64, 160)
	for n := range out {
		m.Call("pixel", n)
		out[n] = DB(max(m.S(0), 1e-12))
	}
	return out
}

// Converter are the bytes that the converters have for these samples from -1 to 1: 32 bits, with the halves the other way round.
func Converter(samples ...float64) []byte {
	out := make([]int, len(samples))
	for n, x := range samples {
		v := uint32(int32(min(max(x*(1<<31), -1<<31), 1<<31-1)))
		out[n] = int(v>>16 | v<<16)
	}
	return emu.Words(out...)
}

// FromConverter is the other way round.
func FromConverter(data []byte) []float64 {
	out := make([]float64, len(data)/4)
	for n, w := range emu.AsWords(data) {
		v := uint32(w)
		out[n] = float64(int32(v>>16|v<<16)) / (1 << 31)
	}
	return out
}
