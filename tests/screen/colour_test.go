package screen

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Palettes for the scope and the waterfall, contrast, and the color of the decoder's text.

const (
	contrastAt = Newer + 4 // 4 bits of something else, then 2 each for Daylight and for the dark screen
	asStock    = 0
	asMedium   = 1
	asHigh     = 2
)

// levelsOf are the 40 colors of a row with Ramp in it. The four columns of a level have to be alike.
func levelsOf(t testing.TB, h *emu.Head, row int) (out []uint16) {
	t.Helper()
	for x := range emu.WIDTH {
		if x%4 == 0 {
			out = append(out, h.LCD[row][x])
		}
		check.Equal(t, h.LCD[row][x], out[x/4], "column %d", x)
	}
	return out
}

func sixteen(levels []int) [][]int { return slices.Repeat([][]int{levels}, 16) }

// ramp are the colors of the waterfall for the levels 0 to 39.
func ramp(t testing.TB, colors int, decoder bool) []uint16 {
	t.Helper()
	h, first, last := NewPainted(t, PaintedView{Colors: colors, Decoder: decoder, Frames: sixteen(Ramp())}), WaterfallTop, emu.HEIGHT
	if decoder {
		first, last = WithDecoder, DecoderTop
	}
	for y := first; y < last; y++ {
		check.That(t, h.LCD[y] == h.LCD[first], "row %d of the waterfall differs", y)
	}
	return levelsOf(t, h, first)
}

func lights(colors []uint16) []float64 { return Map(colors, Light) }

func TestWithoutAChoiceEverythingLooksLikeStock(t *testing.T) {
	t.Parallel()
	oldLook := emu.HeadPatches("usual-head") // which has colors for RIT and XIT
	for _, colors := range []int{0, 0xFF, 0x0F, 0xF0, 0x9A} {
		ours := NewPainted(t, PaintedView{Colors: colors, Patches: oldLook})
		stock := NewPainted(t, PaintedView{Patches: []string{"zoom-head"}}) // which adds the amber line, and changes no color
		rowsAlike(t, ours.LCD, ScopeTop, emu.HEIGHT, stock.LCD, ScopeTop)
		check.That(t, len(ours.LCD.Colors(0, WaterfallTop, emu.WIDTH, emu.HEIGHT)) > 20, "the waterfall has few colors")
		text := NewPainted(t, PaintedView{Colors: colors, Decoder: true})
		check.That(t, *text.LCD == *NewPainted(t, PaintedView{Decoder: true}).LCD, "%#x changes something", colors)
		check.Equal(t, text.LCD.Colors(0, DecoderTop, emu.WIDTH, emu.HEIGHT), []uint16{emu.Black, emu.Green})
	}
}

func TestTheClassicWaterfallIsStocksWithAndWithoutTheDecoder(t *testing.T) {
	t.Parallel()
	stock := emu.NewHead(t, "head")
	for range 16 {
		stock.Spectrum(Ramp())
	}
	want := levelsOf(t, stock, WaterfallTop)
	check.Equal(t, ramp(t, 0, false), want)
	check.Equal(t, ramp(t, 0, true), want)
}

func TestAPaletteGetsBrighterWithTheLevel(t *testing.T) {
	t.Parallel()
	for n := 1; n < Palettes; n++ {
		check.Each(t, n, func(t *testing.T) {
			colors := ramp(t, n, false)
			check.Equal(t, ramp(t, n, true), colors)
			bright := lights(colors)
			for i := range 36 {
				check.That(t, bright[i+1]-bright[i] > -2.5, "level %d is darker than %d", i+1, i) // 5 or 6 bits a color: not quite even
			}
			check.That(t, bright[0] < 12 && bright[36] > 190, "it goes from %g to %g", bright[0], bright[36])
			for _, c := range colors[36:] {
				check.Equal(t, c, colors[36])
			}
			noise, weak := colors[8], colors[14]
			check.That(t, Light(noise) < 60 && ColorAway(noise, weak) > 60, "a weak station looks like noise: %x, %x", noise, weak)
		})
	}
}

// ---- contrast, and Daylight's own colors ----

type seenView struct {
	palette  int
	contrast int // chosen, or notChosen
	day      bool
	levels   [][]int // Ramp if nil
}

const notChosen = -1

// seen is a head with a full waterfall. The eye sees its lowest four rows.
func seen(t testing.TB, v seenView) *emu.Head {
	t.Helper()
	h := emu.NewHead(t, emu.HeadPatches()...)
	h.PutByte(ColorsAt, v.palette)
	if v.day {
		SetDay(h, true)
	}
	raw := 15
	if v.contrast != notChosen {
		raw = v.contrast | (2-v.contrast)<<2
	}
	h.PutByte(contrastAt, raw<<4)
	if v.levels == nil {
		v.levels = sixteen(Ramp())
	}
	for _, row := range v.levels {
		h.Spectrum(row)
	}
	return h
}

const eyeTop = 124

func ladder(t testing.TB, palette, contrast int, day bool) []uint16 {
	t.Helper()
	return levelsOf(t, seen(t, seenView{palette: palette, contrast: contrast, day: day}), eyeTop)
}

func TestContrastPushesTheNoiseDownAndWeakStationsUp(t *testing.T) {
	t.Parallel()
	for n := range Palettes {
		check.Each(t, n, func(t *testing.T) {
			plain := ladder(t, n, asStock, false)
			curve := func(contrast int) []float64 {
				colors := ladder(t, n, contrast, false)
				if n > 0 {
					return lights(colors)
				}
				return Map(colors, func(c uint16) float64 { // stock's are not in the order of their brightness: which level is it?
					return float64(ArgMax(Map(plain, func(p uint16) int { return -ColorAway(p, c) })))
				})
			}
			stock, medium, high := curve(asStock), curve(asMedium), curve(asHigh)
			away := func(c []float64) float64 { return c[13] - c[8] } // a weak station and the noise
			check.That(t, away(high) > away(medium) && away(medium) > 1.2*away(stock) && away(stock) > 0, "%g, %g, %g", away(stock), away(medium), away(high))
			check.That(t, high[8] < medium[8] && medium[8] < stock[8] && high[6] <= medium[6] && medium[6] <= stock[6], "the noise is not darker")
			check.That(t, n == 0 || high[13] > stock[13]-3 && high[20] > stock[20] && high[37] == medium[37] && medium[37] == stock[37], "stations are darker")
			for _, c := range [][]float64{medium, high} {
				for i := range 36 {
					check.That(t, c[i+1]-c[i] > -2.6, "level %d is darker than %d", i+1, i)
				}
			}
		})
	}
}

func TestContrastIsStocksAsLongAsNobodyChooses(t *testing.T) {
	t.Parallel()
	want := ladder(t, 0, asStock, false)
	check.Equal(t, ladder(t, 0, notChosen, false), want)
	for _, raw := range []int{0, 0x03, 0x30, 0xC0, 0xF0, 0xFF} { // never saved, from an older version, and only Daylight's
		h := emu.NewHead(t, emu.HeadPatches()...)
		h.PutByte(contrastAt, raw)
		for range 16 {
			h.Spectrum(Ramp())
		}
		check.Equal(t, levelsOf(t, h, eyeTop), want, "%#x", raw)
	}
}

func TestInDaylightStationsAreInkOnPaper(t *testing.T) {
	// High is what it begins with. The noise is nearly white, and each stronger level is darker.
	t.Parallel()
	r := emu.Rand(8)
	noise := make([][]int, 16) // as the main unit sends it: 1 % of it above 12
	for y := range noise {
		noise[y] = make([]int, emu.WIDTH)
		for x := range noise[y] {
			noise[y][x] = int(math.Round(min(max(8+1.7*r.NormFloat64(), 2), 14)))
		}
	}
	for n := range Palettes {
		check.Each(t, n, func(t *testing.T) {
			colors := ladder(t, n, notChosen, true)
			check.Equal(t, ladder(t, n, asHigh, true), colors)
			now := lights(colors)
			check.That(t, now[0] > 235 && now[8] > 222 && now[13] < 190, "empty %g, noise %g, weak %g", now[0], now[8], now[13])
			for _, l := range now[20:] {
				check.That(t, l < 125, "a strong station has %g", l) // some end in yellow, which is not quite so dark
			}
			for i := range 17 {
				check.That(t, now[i+1]-now[i] < 4, "level %d is lighter than %d", i+1, i)
			}
			h, all := seen(t, seenView{palette: n, contrast: notChosen, day: true, levels: noise}), []float64{}
			for y := eyeTop; y < emu.HEIGHT; y++ {
				all = append(all, lights(h.LCD[y][:])...)
			}
			slices.Sort(all)
			check.That(t, Median(all) > 222 && all[len(all)*3/100] > now[13]-1, "the noise has %g, and %g", Median(all), all[len(all)*3/100])
			before := lights(ladder(t, n, asStock, true))
			check.That(t, now[8]-now[13] > 1.5*(before[8]-before[13]) && before[8] > before[13], "High does not help")
		})
	}
}

func TestTheEmptyBandIsNoLongerDarkInClassic(t *testing.T) {
	// Up to V1.142 it was a dark teal, because stock's blue was turned round.
	t.Parallel()
	for contrast, least := range map[int]float64{asStock: 170, asMedium: 205, asHigh: 235} {
		h := seen(t, seenView{contrast: contrast, day: true, levels: sixteen(Flat(8))})
		for _, c := range h.LCD.Colors(0, eyeTop, emu.WIDTH, emu.HEIGHT) {
			rgb := emu.RGB(c)
			check.That(t, Light(c) > least && rgb[2] >= rgb[0], "contrast %d: %v", contrast, rgb)
		}
	}
}

func TestTheScopeInDaylight(t *testing.T) {
	// A dark trace, the same color for the signal strength, and a grid that keeps in the background.
	t.Parallel()
	levels := Flat(10)
	for x := 60; x < 100; x++ {
		levels[x] = 24
	}
	rows := slices.Repeat([][]int{levels}, 24)
	ratio := func(a, b float64) float64 { return (max(a, b)/255 + 0.05) / (min(a, b)/255 + 0.05) }
	const bottom = ScopeTop + 36
	for n := range Palettes {
		check.Each(t, n, func(t *testing.T) {
			h := seen(t, seenView{palette: n, contrast: notChosen, day: true, levels: rows})
			line, fill := Light(h.LCD[bottom-24][70]), Light(h.LCD[bottom-12][70])
			check.That(t, ratio(line, 255) > 2.4 && line < 130, "the trace has %g", line)
			grid := h.LCD.Colors(5, ScopeTop+6, 18, ScopeTop+7)
			check.That(t, len(grid) == 1 && Light(grid[0]) > 222 && Light(grid[0]) < 240, "the grid has %x", grid)
			check.That(t, line+60 < fill && fill < 225, "below the trace is %g", fill) // between the two
			dark := seen(t, seenView{palette: n, contrast: asStock, levels: rows})
			for y := bottom - 22; y < bottom; y++ { // half transparent as in the dark, so that grid and passband can be seen
				for x := 63; x < 78 && (y-bottom+36)%6 != 0; x++ {
					check.Equal(t, h.LCD[y][x], ByDay(dark.LCD[y][x]), "%d, %d", x, y)
				}
			}
		})
	}
}

func TestTheLineForContrast(t *testing.T) {
	// The dark screen and Daylight have one each. The sample shows what it does.
	t.Parallel()
	d := NewSaved(t)
	contrasts := func() []string { return Values(t, d.In("Contrast", ByKnob(1))) }
	p := d.In("Contrast", ByKnob(1), ByKnob(1), ByKnob(-2))
	AreLines(t, p, Line("Contrast", "Stock"), Line("Contrast", "Medium"), Line("Contrast", "High"), Line("Contrast", "Stock"))
	sample := func(n int) [14][emu.WIDTH]uint16 { return [14][emu.WIDTH]uint16(p[n][98:112]) }
	check.That(t, sample(0) != sample(1) && sample(1) != sample(2) && *p[0] == *p[3], "the sample does not change")
	d.Set("Daylight", 1)
	d.Set("Contrast", -1) // one down from High
	d.Call(0x0800FF44)
	PowerOn(d.Head)
	check.Equal(t, d.Byte(contrastAt)>>4, 1<<2)
	d.Set("Daylight", -1)
	check.Equal(t, contrasts(), []string{"Stock", "Medium"})
	d.Set("Stuck Key", 1)
	check.Equal(t, contrasts(), []string{"Medium", "High"})
	check.Equal(t, d.Value("Stuck Key"), "20 s")
	check.Equal(t, d.Byte(contrastAt), 1<<6|2<<4|4)
}

func TestPalettesAndTextsDiffer(t *testing.T) {
	t.Parallel()
	ramps, texts := map[string]bool{}, map[uint16]bool{}
	for n := range Palettes {
		ramps[fmt.Sprint(ramp(t, n, false))] = true
	}
	for n := 1; n < TextColors; n++ {
		h := NewPainted(t, PaintedView{Colors: n << 4, Decoder: true, Frames: NoiseFrames()[:2]})
		texts[slices.Max(h.LCD.Colors(0, SignLine, emu.WIDTH, SignLine+1))] = true
	}
	check.Equal(t, [2]int{len(ramps), len(texts)}, [2]int{Palettes, TextColors - 1})
}

func TestOnlyTheScopeChanges(t *testing.T) {
	t.Parallel()
	const amber, lightBlue = 0x05FF, 0xFE6C
	for n := range Palettes {
		check.Each(t, n, func(t *testing.T) {
			a := NewPainted(t, PaintedView{RIT: 120, XIT: 300}).LCD
			b := NewPainted(t, PaintedView{Colors: n, RIT: 120, XIT: 300}).LCD
			rowsAlike(t, b, 0, ScopeTop, a, 0)
			var label []uint16
			lines := map[uint16]int{}
			for y := ScopeTop; y < WaterfallTop; y++ {
				for x := range emu.WIDTH {
					if a[y][x] == emu.Green && x >= 90 && y < ScopeTop+16 {
						label = append(label, b[y][x])
					}
				}
			}
			check.That(t, len(label) > 70 && len(slices.Compact(slices.Clone(label))) == 1, "the signal strength has %d pixels in %x", len(label), label)
			for y := ScopeTop; y < WaterfallTop; y++ { // it is as bright as the trace, and RIT, XIT and their lines keep their colors
				for x := range emu.WIDTH {
					for _, line := range []uint16{amber, lightBlue} {
						if ColorAway(a[y][x], line) < 40 {
							lines[line]++
							check.Equal(t, b[y][x], a[y][x], "%d, %d", x, y)
							check.That(t, ColorAway(b[y][x], label[0]) > 60, "%x looks like the signal strength", b[y][x])
						}
					}
				}
			}
			check.That(t, lines[amber] > 5 && lines[lightBlue] > 5, "the lines are not there: %v", lines)
			for y := ScopeTop; y < ScopeTop+4; y++ { // the grid
				check.Equal(t, b[y][:60], a[y][:60])
			}
		})
	}
}

func inksIn(h *emu.Head, left, top, right, bottom int) []uint16 {
	return slices.DeleteFunc(h.LCD.Colors(left, top, right, bottom), func(c uint16) bool { return c == emu.Black })
}

func nearColor(t testing.TB, a, b uint16, most int, what ...any) {
	t.Helper()
	x, y := emu.RGB(a), emu.RGB(b)
	for n := range x {
		check.That(t, max(x[n]-y[n], y[n]-x[n]) <= most, "%s: %v is not %v", fmt.Sprint(what...), x, y)
	}
}

func TestTheTextHasItsOwnColorOrThatOfTheTrace(t *testing.T) {
	t.Parallel()
	for n := range Palettes {
		check.Each(t, n, func(t *testing.T) {
			for _, text := range []int{0, 2, 5} {
				h := NewPainted(t, PaintedView{Colors: text<<4 | n, Decoder: true, Frames: NoiseFrames()[:2]})
				letters, line := inksIn(h, 0, DecoderTop, emu.WIDTH, SignLine), inksIn(h, 0, SignLine, emu.WIDTH, emu.HEIGHT)
				check.That(t, len(letters) == 1 && len(line) == 1, "the colors are %x and %x", letters, line)
				nearColor(t, letters[0], line[0], 9) // prosigns are underlined in the same one; the library rounds in its way
				if text > 0 {
					check.Equal(t, emu.RGB(letters[0]), map[int][3]int{2: {255, 255, 255}, 5: {0, 222, 255}}[text])
					continue
				}
				trace := slices.MaxFunc(h.LCD.Colors(114, ScopeTop, emu.WIDTH, ScopeTop+9), func(a, b uint16) int {
					return int(1000 * (Light(a) - Light(b)))
				})
				check.Equal(t, letters[0], trace)
			}
		})
	}
}

func TestChoosingThemInTheSystemMenu(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.PutByte(Stored, 5, 2, 3, 0) // the user defines are beside them
	Save(d.Head)
	p, samples := d.In("Palette", Times(Palettes, ByKnob(1))...), map[[emu.WIDTH]uint16]bool{}
	for n, picture := range p {
		if n < Palettes {
			samples[picture[105]] = true
		}
		check.That(t, picture.Blank(0, 98, 16, 110) && picture.Blank(144, 98, emu.WIDTH, 110), "something is beside the sample")
	}
	check.That(t, len(samples) == Palettes && *p[Palettes] == *p[0], "there are %d samples", len(samples)) // and round again
	d.System(ByKnob(-1), Close)
	want := []byte{5, 2, 3, Palettes - 1}
	check.Equal(t, d.Read(Stored, 4), want)
	check.Equal(t, d.Saved().Part(0, 1), want)
	d.System(Acts(ByDial(2), Times(3, ByKnob(1)), Close)...)
	want[3] |= 3 << 4
	check.Equal(t, d.Read(Stored, 4), want)
	d.Put(Stored, 0)
	PowerOn(d.Head)
	check.Equal(t, d.Read(Stored, 4), want)
}

func TestAChoiceThatWasNeverSaved(t *testing.T) {
	t.Parallel()
	for line, want := range map[string][2]int{"Palette": {1, 1}, "Decoder": {2, 0x20}} {
		d := NewSaved(t)
		d.PutByte(ColorsAt, 0xFF)
		Save(d.Head)
		d.Set(line, want[0])
		check.Equal(t, d.Byte(ColorsAt), want[1], line)
	}
}

func TestTheSamplesAreWhatTheScopeAndTheDecoderLookLike(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	p := d.In("Palette", Acts(Key(KeyDial), Times(Palettes, ByDial(1)), Key(KeyExit))...)[1:]
	names := slices.Concat(ListOf(t, p[0]).Names...)
	check.Equal(t, len(names), Palettes)
	for n, name := range names {
		check.Equal(t, ListOf(t, p[n]).At, name)
		for level, color := range ramp(t, n, false)[:37] {
			nearColor(t, p[n][100][16+level*128/37], color, 9, "level ", level) // the library rounds in its way
		}
	}
	p = d.System(Acts(ByDial(2), Key(KeyDial), Times(TextColors, ByDial(1)), Key(KeyExit), Close)...)[1:]
	for n := range TextColors {
		d.LCD = p[n]
		inks := inksIn(d.Head, 0, 78, emu.WIDTH, 90)
		h := NewPainted(t, PaintedView{Colors: n << 4, Decoder: true})
		check.That(t, len(inks) == 1 && slices.Contains(h.LCD.Colors(0, DecoderTop, emu.WIDTH, SignLine), inks[0]), "text %d: %x", n, inks)
	}
}
