package bench

import (
	"math"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/emu"
)

// The scope and the waterfall as the head paints them, with the CW decoder's line below.
const (
	ScopeTop      = 76 // first row of the spectrum
	WaterfallTop  = 113
	WithDecoder   = 107 // where the waterfall begins if the decoder has its line
	DecoderTop    = 118
	SignLine      = 127        // prosigns are underlined
	DecoderText   = 0x2000568C // 27 letters from the main unit
	decoderSwitch = 0x0800AE44
	Palettes      = 10
	TextColors    = 8
	ColorsAt      = Stored + 3 // bits 0 to 3 the palette, 4 to 7 the color of the text
)

// Signs are the prosigns: one byte in the decoder's line, letters on the screen.
var Signs = map[byte]string{1: "SK", 2: "BK", 3: "KA", 4: "SN", 5: "UR", 6: "SOS"}

// NoiseFrames are 40 rows of noise for the scope.
var NoiseFrames = sync.OnceValue(func() [][]int {
	r, out := emu.Rand(5), make([][]int, 40)
	for n := range out {
		out[n] = make([]int, emu.WIDTH)
		for x := range out[n] {
			out[n][x] = int(math.Min(math.Max(12+6*r.NormFloat64(), 0), 60))
		}
	}
	return out
})

// SwitchDecoder is stock's key handler that turns the decoder on and off.
func SwitchDecoder(h *emu.Head) { h.T.Helper(); h.Call(decoderSwitch, 1) }

// SetDecoded is what the main unit has decoded.
func SetDecoded(h *emu.Head, text string) {
	line := make([]byte, 28)
	copy(line, text)
	h.Write(DecoderText, line)
}

// ShowDecoded has it in some of the NoiseFrames.
func ShowDecoded(h *emu.Head, text string, frames int) {
	h.T.Helper()
	for _, levels := range NoiseFrames()[:frames] {
		SetDecoded(h, text)
		h.Spectrum(levels)
	}
}

// Ramp has every level from 0 to 39 on four columns.
func Ramp() []int {
	out := make([]int, emu.WIDTH)
	for n := range out {
		out[n] = n / 4
	}
	return out
}

// Flat has one level everywhere.
func Flat(level int) []int {
	out := make([]int, emu.WIDTH)
	for n := range out {
		out[n] = level
	}
	return out
}

// PaintedView is a head with some rows of the waterfall.
type PaintedView struct {
	Patches    []string // all of them if nil
	Colors     int      // the byte at ColorsAt
	Decoder    bool
	Text       string // "CQ SK DE", with the sign, if empty
	RIT, XIT   int
	Frames     [][]int // the first 16 of NoiseFrames if nil
	BeforeThat func(h *emu.Head)
}

// NewPainted makes one.
func NewPainted(t testing.TB, v PaintedView) *emu.Head {
	t.Helper()
	if v.Patches == nil {
		v.Patches = emu.HeadPatches()
	}
	if v.Frames == nil {
		v.Frames = NoiseFrames()[:16]
	}
	h := emu.NewHead(t, v.Patches...)
	h.PutByte(ColorsAt, v.Colors)
	h.PutHalf(Offsets, v.RIT, 2*v.XIT)
	if v.BeforeThat != nil {
		v.BeforeThat(h)
	}
	if v.Decoder {
		SwitchDecoder(h)
	}
	for _, levels := range v.Frames {
		if v.Decoder {
			SetDecoded(h, or(v.Text, "CQ \x01 DE"))
		} else {
			SetDecoded(h, "")
		}
		h.Spectrum(levels)
	}
	return h
}

// Light is how bright a color looks, from 0 to 255.
func Light(color uint16) float64 {
	c := emu.RGB(color)
	return 0.299*float64(c[0]) + 0.587*float64(c[1]) + 0.114*float64(c[2])
}

// ColorAway is how far two colors are from each other: the sum of red, green and blue.
func ColorAway(a, b uint16) (sum int) {
	x, y := emu.RGB(a), emu.RGB(b)
	for n := range x {
		sum += max(x[n]-y[n], y[n]-x[n])
	}
	return sum
}
