package screen

import (
	"bytes"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The see-through columns of the scope: every pixel as stock's graphics library has it, and in a fraction of the time.

const (
	drawColumn = 0x0801588C // stock's functions
	onePixel   = 0x08015820
	context    = 0x200003DC
	keepsAlpha = 0x200086ED
	alphaAt    = 0x20008460
	pictureRAM = 0xB800
)

// noisyLevels are like those on the air, with some spread around 80.
func noisyLevels(seed int, spread float64) []int {
	r, out := emu.Rand(seed), make([]int, emu.WIDTH)
	for n := range out {
		out[n] = int(min(max(80+spread*r.NormFloat64(), 0), 360))
	}
	return out
}

// twoPainters are stock and ours in the middle of a picture, with the same memory.
type twoPainters struct {
	stock, ours             *emu.Head
	ram                     []byte
	device                  int
	context, picture, marks int
	wide, high              int
	slow                    int // so many pixels were left to stock
}

func newPainters(t testing.TB) *twoPainters {
	t.Helper()
	b := &twoPainters{stock: emu.NewHead(t, "head"), ours: emu.NewHead(t, "blend-head")}
	b.stock.On(drawColumn, func() {
		if b.ram == nil {
			b.ram, b.device = b.stock.Read(0x20000000, pictureRAM), b.stock.Reg(emu.R0)
		}
	})
	b.stock.Spectrum(noisyLevels(1, 25))
	h := b.stock
	h.Write(0x20000000, b.ram)
	b.context = h.Word(context)
	objects := h.Word(0x20008740)
	b.picture = h.Word(objects+8*h.Word(b.context+0x60)+4) + 8
	b.marks = h.Word(objects+8*h.Word(b.picture+0x14)+4) + 8
	size := emu.AsShorts(h.Read(b.picture+8, 4))
	b.wide, b.high = size[0], size[1]
	b.ours.On(onePixel, func() { b.slow++ })
	return b
}

// draw is the memory of both after this column.
func (b *twoPainters) draw(x, y0, y1 int, change func(h *emu.Head)) (stock, ours []byte) {
	b.stock.T.Helper()
	b.slow = 0
	one := func(h *emu.Head) []byte {
		h.Write(0x20000000, b.ram)
		change(h)
		h.Call(drawColumn, b.device, x, y0, y1)
		return h.Read(0x20000000, pictureRAM)
	}
	return one(b.stock), one(b.ours)
}

func TestEveryPixelIsAsInStock(t *testing.T) {
	// Any colors, any transparency, any column, on any picture. And so are the marks for what has been drawn.
	t.Parallel()
	for seed := range 6 {
		check.Each(t, seed, func(t *testing.T) {
			b, r := newPainters(t), emu.Rand(seed)
			for range 40 {
				few := make([]int, 1+r.IntN(6))
				for n := range few {
					few[n] = r.IntN(65536)
				}
				for _, c := range slices.Clone(few) { // some that are nearly the same
					few = append(few, c^1<<r.IntN(16))
				}
				pixels, any := make([]int, b.wide*b.high), r.Float64() < 0.4
				for n := range pixels {
					if pixels[n] = few[r.IntN(len(few))]; any {
						pixels[n] = r.IntN(65536)
					}
				}
				ink, alpha, marks := r.IntN(65536), r.IntN(256), make([]int, 20*b.high)
				for n := range marks {
					marks[n] = r.IntN(256)
				}
				x, y0, y1 := r.IntN(b.wide), r.IntN(b.high), r.IntN(b.high)
				if y0, y1 = min(y0, y1), max(y0, y1); r.Float64() < 0.1 {
					y0, y1 = y1+1, y0 // nothing to draw
				}
				left, top := r.IntN(81)-40, r.IntN(81)-40 // of the picture, and of the marks: these may begin further out
				stock, ours := b.draw(x+left, y0+top, y1+top, func(h *emu.Head) {
					h.PutHalf(b.picture+0x18, pixels...)
					h.PutByte(b.marks+0x14, marks...)
					h.PutHalf(b.picture+4, left, top)
					h.PutHalf(b.marks, left-x%8, top)
					h.Put(h.Word(b.context+0x3C), ink)
					h.PutByte(alphaAt+h.Word(h.Word(0x200086FC)+0x18), alpha)
				})
				check.That(t, bytes.Equal(stock, ours), "column %d, rows %d to %d", x, y0, y1)
				check.Equal(t, b.slow, 0)
				check.That(t, y0 > y1 || !bytes.Equal(stock, b.ram), "nothing is drawn")
			}
		})
	}
}

func TestWhatItDoesNotKnowIsLeftToStock(t *testing.T) {
	t.Parallel()
	b := newPainters(t)
	stock, ours := b.draw(20, 3, 30, func(h *emu.Head) { h.PutByte(b.context+0x10, h.Byte(b.context+0x10)|1) })
	check.That(t, bytes.Equal(stock, ours) && !bytes.Equal(stock, b.ram), "it inverts, and is different")
	stock, ours = b.draw(20, 3, 30, func(h *emu.Head) { h.PutByte(keepsAlpha, 1) })
	check.That(t, bytes.Equal(stock, ours) && !bytes.Equal(stock, b.ram), "it keeps the transparency, and is different")
	check.Equal(t, b.slow, 28)
	stock, ours = b.draw(20, 3, 30, func(h *emu.Head) { // without marks
		h.Put(b.picture+0x14, 0)
		h.Write(b.marks+0x14, make([]byte, 20*b.high))
	})
	check.That(t, bytes.Equal(stock, ours) && b.slow == 0, "it has no marks, and is different")
}

func TestALineThatGoesStraightToTheScreen(t *testing.T) {
	// No picture in memory: stock's code draws it.
	t.Parallel()
	draw := func(patch string) *emu.Picture {
		h := emu.NewHead(t, patch)
		*h.LCD = emu.Picture{}
		h.Call(0x080153E0, 0x40FF20)
		h.Call(0x08015488, 0x60)
		for x := 30; x < 60; x++ {
			h.Call(0x080164A4, x, 20, 90+x%7)
		}
		return h.Look()
	}
	stock := draw("head")
	check.That(t, *draw("blend-head") == *stock, "the lines differ")
	check.That(t, !slices.Contains(stock.Colors(30, 20, 60, 90), 0) && stock.Blank(60, 0, emu.WIDTH, emu.HEIGHT), "stock draws something else")
}

func TestWholePictures(t *testing.T) {
	// With all other patches, at any span, received and sent.
	t.Parallel()
	for _, mode := range []int{CW, USB, AM} {
		check.Each(t, mode, func(t *testing.T) {
			r, how := emu.Rand(mode), Usual
			how.Mode = mode
			without, ours := emu.NewHeadIn(t, how, emu.HeadPatches("blend-head")...), emu.NewHeadIn(t, how, emu.HeadPatches()...)
			for k := range 12 {
				levels := noisyLevels(100*mode+k, 30)
				for n := range levels {
					if k%5 == 0 {
						levels[n] = min(levels[n]+r.IntN(200), 360)
					}
				}
				span := 33 + k%7
				if k%3 == 0 {
					span = 0
				}
				for _, h := range []*emu.Head{without, ours} {
					h.PutByte(Zoom, span)
					h.SpectrumAt(levels, k%8 == 7, 0)
				}
				check.That(t, *without.LCD == *ours.LCD, "picture %d differs", k)
			}
		})
	}
}

func TestThereIsTimeLeftForEverythingElse(t *testing.T) {
	// A new picture comes every 85 ms. Painting it took 82 of them with noise as it is on the air: the main unit puts that at level 8.
	t.Parallel()
	takes := func(h *emu.Head) float64 {
		clock := h.Clock(func(int) {}, 0x20000FF0, 1)
		start := clock.Us()
		for range 3 {
			h.Spectrum(noisyLevels(1, 25))
		}
		return (clock.Us() - start) / 3000
	}
	without, ours := takes(emu.NewHead(t, emu.HeadPatches("blend-head")...)), takes(emu.NewHead(t, emu.HeadPatches()...))
	check.That(t, without > 70 && ours < 36, "it takes %.1f ms, and without it %.1f", ours, without)
	focus := emu.NewHead(t, emu.HeadPatches()...)
	focus.Call(focus.Word(focus.Address("cw_view")+8)&^1, 0, 1)
	focus.Call(drawMain)
	focus.Spectrum(noisyLevels(1, 25))
	check.That(t, takes(focus) < 18, "CW Focus takes longer")
}
