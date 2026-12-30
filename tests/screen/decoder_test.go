// Package screen tests what the head shows: the scope, the waterfall, the decoder's line, CW Focus, and the light behind it.
package screen

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The CW decoder's line on the head unit: a ticker that enters at the right, below a strip of waterfall.

const barLeft, barRight = 5, 155

// glyphs are the same letters, printed by the firmware's own font at the left of row 0.
func glyphs(t testing.TB, text string) *emu.Picture {
	t.Helper()
	h := emu.NewHead(t, emu.HeadPatches()...)
	*h.LCD = emu.Picture{}
	h.Call(0x080153C4, 0x08022E34)
	h.Call(0x080153E0, 0xFF00)
	for i, c := range []byte(text) {
		h.Call(0x08016F54, int(c), 6*i, 0)
	}
	return h.Look()
}

// hasText looks for these letters, and no others, in the line of the decoder.
func hasText(t testing.TB, h *emu.Head, text string) {
	t.Helper()
	check.That(t, len(text) <= 25, "%q is too long", text)
	left, want := barRight-6*len(text), glyphs(t, text)
	for y := DecoderTop; y < SignLine; y++ {
		for x := range emu.WIDTH {
			color := uint16(emu.Black)
			if y > DecoderTop && x >= left && x < barRight {
				color = want[y-DecoderTop-1][x-left]
			}
			check.That(t, h.LCD[y][x] == color, "%q: the pixel %d, %d is %#x", text, x, y, h.LCD[y][x])
		}
	}
}

func TestTheTextEndsAtTheRightInWholeCharacters(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "E", "CQ CQ DE", "CQ CQ DE KF1BER/P PSE K ,", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "0CQ CQ DE KF1BER/P PSE K ,;"} {
		h := emu.NewHead(t, emu.HeadPatches()...)
		SwitchDecoder(h)
		ShowDecoded(h, text, 1)
		hasText(t, h, text[max(0, len(text)-25):])
		check.That(t, h.LCD.Blank(0, SignLine, emu.WIDTH, emu.HEIGHT), "%q has a line below it", text)
	}
}

// laidOut has the 25 columns, and the underlined pixels of the screen's width. A prosign that does not fit at the left is not there at all.
func laidOut(text string) (shown string, line [emu.WIDTH]bool) {
	for i := len(text) - 1; i >= 0; i-- {
		letters, sign := Signs[text[i]]
		if !sign {
			letters = text[i : i+1]
		}
		if len(shown)+len(letters) > 25 {
			break
		}
		if shown = letters + shown; sign {
			x := barRight - 6*len(shown)
			for n := range 6*len(letters) - 1 { // one pixel between two prosigns
				line[x+n] = true
			}
		}
	}
	return strings.Repeat(" ", 25-len(shown)) + shown, line
}

func TestProsignsAreUnderlinedAndNeverCut(t *testing.T) {
	t.Parallel()
	h, r, many := emu.NewHead(t, emu.HeadPatches()...), emu.Rand(1), strings.Repeat("X", 24)
	SwitchDecoder(h)
	texts := []string{"TU \x01", "\x06\x03 \x02\x05\x04", "\x01" + many[1:], "\x01" + many, "\x06" + many[1:], "\x06" + many[2:], strings.Repeat("\x06", 9),
		"A\x02" + many}
	for range 25 {
		text := make([]byte, 27)
		for n := range text {
			text[n] = "\x01\x02\x03\x04\x05\x06 E5"[r.IntN(9)]
		}
		texts = append(texts, string(text))
	}
	for _, text := range texts {
		ShowDecoded(h, text, 1)
		shown, line := laidOut(text)
		hasText(t, h, shown)
		for x, on := range line {
			check.Equal(t, h.LCD[SignLine][x] == emu.Green, on, "%q: column %d", text, x)
		}
	}
	ShowDecoded(h, "\x07\x1f", 1) // those are no prosigns, and have no letters
	check.That(t, h.LCD.Blank(0, SignLine, emu.WIDTH, emu.HEIGHT), "something else is underlined")
}

func TestEachNewCharacterMovesTheTextOnePlaceToTheLeft(t *testing.T) {
	t.Parallel()
	h, text := emu.NewHead(t, emu.HeadPatches()...), "CQ TEST DE KF1BER/P KF1BER/P TEST"
	SwitchDecoder(h)
	ShowDecoded(h, "A", 1)
	old := h.Look()
	for n := 1; n <= len(text); n++ {
		line := "A" + text[:n]
		ShowDecoded(h, line[max(0, len(line)-27):], 1)
		for y := DecoderTop; y < emu.HEIGHT; y++ {
			check.Equal(t, h.LCD[y][5:149], old[y][11:155], "%q, row %d", line, y)
		}
		check.Equal(t, h.LCD.Blank(149, DecoderTop+1, 155, emu.HEIGHT), text[n-1] == ' ', line)
		old = h.Look()
	}
}

func TestNothingIsLeftBehindWhenTheDecoderIsSwitchedOn(t *testing.T) {
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	ShowDecoded(h, "", 20) // the waterfall fills all of it
	for y := WaterfallTop; y < emu.HEIGHT; y++ {
		check.That(t, !h.LCD.Blank(0, y, emu.WIDTH, y+1), "row %d is empty", y)
	}
	SwitchDecoder(h)
	ShowDecoded(h, "\x01", 1)
	hasText(t, h, "SK")
	check.That(t, h.LCD.Blank(0, SignLine, 143, SignLine+1) && h.LCD.All(143, SignLine, 154, SignLine+1, emu.Green), "the line below SK is not there")
}

func TestNothingIsLeftBehindWhenTheTextGetsShorter(t *testing.T) {
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	SwitchDecoder(h)
	ShowDecoded(h, strings.Repeat("W", 27), 1)
	ShowDecoded(h, "", 1)
	check.That(t, h.LCD.Blank(0, DecoderTop, emu.WIDTH, emu.HEIGHT), "something is left")
}

func rowsAlike(t testing.TB, a *emu.Picture, from, to int, b *emu.Picture, at int) {
	t.Helper()
	for y := from; y < to; y++ {
		check.That(t, a[y] == b[at+y-from], "row %d differs", y)
	}
}

func TestTheWaterfallGoesOnAboveIt(t *testing.T) {
	t.Parallel()
	ours, stock := emu.NewHead(t, emu.HeadPatches()...), emu.NewHead(t, "head")
	ShowDecoded(ours, "", 5)
	ShowDecoded(stock, "", 5)
	rowsAlike(t, ours.LCD, WaterfallTop, emu.HEIGHT, stock.LCD, WaterfallTop)
	SwitchDecoder(ours)
	for _, levels := range NoiseFrames()[5:30] {
		SetDecoded(ours, "CQ")
		ours.Spectrum(levels)
		stock.Spectrum(levels)
		rowsAlike(t, ours.LCD, WithDecoder, DecoderTop, stock.LCD, WaterfallTop)
		check.That(t, len(ours.LCD.Colors(0, WithDecoder, emu.WIDTH, DecoderTop)) > 20, "the waterfall has few colors")
	}
	SwitchDecoder(ours) // off again: all of it is back, with what happened meanwhile
	ours.Spectrum(NoiseFrames()[30])
	stock.Spectrum(NoiseFrames()[30])
	rowsAlike(t, ours.LCD, WaterfallTop, emu.HEIGHT, stock.LCD, WaterfallTop)
}

var decoderOnly = []string{"colour-head", "decoder-head"}

func TestTheRestOfTheScreenIsAsInStock(t *testing.T) {
	t.Parallel()
	ours, stock := emu.NewHead(t, decoderOnly...), emu.NewHead(t, "head")
	for _, h := range []*emu.Head{ours, stock} {
		SwitchDecoder(h)
		ShowDecoded(h, "CQ CQ DE KF1BER", 8)
	}
	rowsAlike(t, ours.LCD, 0, ScopeTop, stock.LCD, 0)
	check.Equal(t, ours.Read(Settings, 0x60), stock.Read(Settings, 0x60))
}

func TestItAlsoWorksWhileTransmitting(t *testing.T) {
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	SwitchDecoder(h)
	SetDecoded(h, "TU 5NN")
	h.SpectrumAt(NoiseFrames()[0], true, 0)
	hasText(t, h, "TU 5NN")
}

// ---- the spectrum above it: one section of six less ----

const clearLeft, clearRight = 1, 75 // no label, passband or transmit line; stock has another color for column 0

// trace is how many rows it, the greenest pixel of its column, is above the bottom row.
func trace(t testing.TB, h *emu.Head, bottom int) (out []int) {
	t.Helper()
	for x := clearLeft; x < clearRight; x++ {
		at := -1
		for y := ScopeTop; y <= bottom; y++ {
			if h.LCD[y][x]>>5&63 > 44 {
				check.That(t, at < 0, "column %d has two traces", x)
				at = bottom - y
			}
		}
		check.That(t, at >= 0, "column %d has no trace", x)
		out = append(out, at)
	}
	return out
}

func TestTheTraceIsSqueezedAndNotCutOff(t *testing.T) {
	t.Parallel()
	off, on := emu.NewHead(t, emu.HeadPatches()...), emu.NewHead(t, emu.HeadPatches()...)
	SwitchDecoder(on)
	mixed := make([]int, emu.WIDTH)
	for x := range mixed {
		mixed[x] = x % 45
	}
	for _, levels := range [][]int{mixed, Flat(0), Flat(500)} {
		for _, h := range []*emu.Head{off, on} {
			ShowDecoded(h, "", 1) // something else before
			for range 12 {        // the trace falls slowly
				h.Spectrum(levels)
			}
		}
		full, less := trace(t, off, WaterfallTop-1), trace(t, on, WithDecoder-1)
		for n, level := range levels[clearLeft:clearRight] {
			check.Equal(t, [2]int{full[n], less[n]}, [2]int{min(level, 35), min((level*5+3)/6, 29)}, "level %d", level)
		}
	}
}

func TestGridAndLabelsStayWhereTheyAre(t *testing.T) {
	t.Parallel()
	off, on := emu.NewHead(t, emu.HeadPatches()...), emu.NewHead(t, emu.HeadPatches()...)
	SwitchDecoder(on)
	for _, h := range []*emu.Head{off, on} {
		h.PutHalf(Offsets, 120, 2*-250)
		for range 3 {
			h.Spectrum(Flat(0))
		}
	}
	rowsAlike(t, on.LCD, 0, ScopeTop+29, off.LCD, 0) // five sections; the trace, at 0, tints the last row above it
	var grid []int
	for y := ScopeTop; y < WithDecoder; y++ {
		if on.LCD[y][5] != 0 {
			grid = append(grid, y-ScopeTop)
		}
	}
	check.Equal(t, grid, []int{0, 6, 12, 18, 24, 29, 30}) // 29 is that tint
	gray, last := on.LCD[ScopeTop][5], 0
	for x := 94; x < 158; x++ {
		label := Where(slices.Collect(func(yield func(uint16) bool) {
			for y := range 24 {
				if !yield(on.LCD[ScopeTop+y][x]) {
					return
				}
			}
		}), func(c uint16) bool { return c != 0 && c != gray })
		if len(label) > 0 && label[len(label)-1] < 17 { // else it is a line for RIT or XIT
			last = max(last, label[len(label)-1])
		}
	}
	check.Equal(t, last, 15) // the last row of the lower one
}

func TestNoiseStaysBelowTheLabels(t *testing.T) {
	// The levels that the main unit really sends for noise: half of them 8, 1 % above 12, zoomed in all the way 1 % above 16.
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	SwitchDecoder(h)
	for _, level := range []int{8, 12, 16} {
		for range 8 {
			h.Spectrum(Flat(level))
		}
		row := 30 - trace(t, h, WithDecoder-1)[0]
		check.That(t, row > 15, "level %d is in row %d", level, row)
	}
}

func TestNothingIsDifferentOnceTheDecoderIsOffAgain(t *testing.T) {
	t.Parallel()
	const locks = 0x2000870C + 0x1C
	for n, patches := range [][]string{emu.HeadPatches(), decoderOnly} {
		check.Each(t, n, func(t *testing.T) {
			used, never := emu.NewHead(t, patches...), emu.NewHead(t, patches...)
			before := used.Word(locks)
			for n := range 4 {
				SwitchDecoder(used)
				for i, levels := range NoiseFrames()[8*n : 8*n+8] {
					if i == 6 {
						SwitchDecoder(used)
					} else if i < 6 {
						SetDecoded(used, "CQ DE KF1BER \x01")
					}
					used.Spectrum(levels)
					never.Spectrum(levels)
					check.Equal(t, *used.LCD == *never.LCD, i >= 6, fmt.Sprint(n, i))
				}
			}
			check.Equal(t, used.Word(locks), before)
		})
	}
}

func TestCommLostUsesTheSameRows(t *testing.T) {
	// No frames for eight seconds. The message is drawn by the same painter, and must not cover the waterfall.
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	SwitchDecoder(h)
	ShowDecoded(h, "CQ", 12)
	below := h.Look()
	h.PutHalf(0x20000286, 0)
	h.Call(0x0800C170)
	text, empty := false, false
	for range 120 {
		h.Call(0x0800C170)
		rowsAlike(t, h.LCD, WithDecoder, emu.HEIGHT, below, WithDecoder)
		var lit []int
		for y := ScopeTop; y < WithDecoder; y++ {
			if !h.LCD.Blank(0, y, emu.WIDTH, y+1) {
				lit = append(lit, y-ScopeTop)
			}
		}
		empty = empty || len(lit) == 0
		text = text || slices.Equal(lit, []int{15, 16, 17, 18, 19, 20, 21})
	}
	check.That(t, text && empty, "it does not blink")
	ShowDecoded(h, "CQ", 1)
	for y := ScopeTop; y < WithDecoder; y++ {
		check.That(t, !h.LCD.Blank(0, y, emu.WIDTH, y+1), "row %d is empty", y)
	}
}
