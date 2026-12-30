package pictures

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"
	"math"
	"slices"

	"github.com/dechristopher/g90-refit/internal/emu"
)

var bezel = color.NRGBA{44, 44, 44, 255}

// colorOf is what the screen shows for this: 5 bits of blue, 6 of green, 5 of red.
func colorOf(c uint16) color.NRGBA {
	full := func(shift, bits uint) uint8 {
		most := uint16(1)<<bits - 1
		return uint8(int(c>>shift&most) * 255 / int(most))
	}
	return color.NRGBA{full(0, 5), full(5, 6), full(11, 5), 255}
}

func toImage(p *emu.Picture) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, emu.WIDTH, emu.HEIGHT))
	for y, row := range p {
		for x, c := range row {
			out.SetNRGBA(x, y, colorOf(c))
		}
	}
	return out
}

// framed is a picture in a frame like that of the radio, with round corners.
func framed(p image.Image, zoom, edge int) *image.NRGBA {
	w, h := p.Bounds().Dx()*zoom+2*edge, p.Bounds().Dy()*zoom+2*edge
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := float64(edge)
	beyond := func(at, size int) float64 { // how far a pixel is in the corner, in one direction
		middle := float64(at) + .5
		return max(r-middle, middle-(float64(size)-r), 0)
	}
	for y := range h {
		for x := range w {
			c := bezel
			c.A = uint8(math.Round(255 * min(max(r+.5-math.Hypot(beyond(x, w), beyond(y, h)), 0), 1)))
			out.SetNRGBA(x, y, c)
		}
	}
	for y := range h - 2*edge {
		for x := range w - 2*edge {
			out.Set(edge+x, edge+y, p.At(p.Bounds().Min.X+x/zoom, p.Bounds().Min.Y+y/zoom))
		}
	}
	return out
}

// paletted is the same picture with a list of its colors, if there are not too many. Such a file is much smaller.
func paletted(p image.Image) image.Image {
	known, colors := map[color.NRGBA]uint8{}, color.Palette{}
	out := image.NewPaletted(p.Bounds(), nil)
	for y := p.Bounds().Min.Y; y < p.Bounds().Max.Y; y++ {
		for x := p.Bounds().Min.X; x < p.Bounds().Max.X; x++ {
			c := color.NRGBAModel.Convert(p.At(x, y)).(color.NRGBA)
			n, ok := known[c]
			if !ok {
				if len(colors) == 256 {
					return p
				}
				n = uint8(len(colors))
				known[c], colors = n, append(colors, c)
			}
			out.SetColorIndex(x, y, n)
		}
	}
	out.Palette = colors
	return out
}

// few is the same picture with 256 colors, without a trace of transparency. All colors begin in one group. The group with the largest error is split in
// two, again and again, and at the end each color becomes the average of its group.
func few(p image.Image) image.Image {
	if out, ok := paletted(p).(*image.Paletted); ok {
		return out
	}
	b, count := p.Bounds(), map[rgb]float64{}
	at := func(x, y int) rgb {
		c := color.NRGBAModel.Convert(p.At(x, y)).(color.NRGBA)
		return rgb{float64(c.R), float64(c.G), float64(c.B)}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			count[at(x, y)]++
		}
	}
	all := slices.SortedFunc(maps.Keys(count), func(a, b rgb) int { return slices.Compare(a[:], b[:]) })
	groups := []group{newGroup(all, count)}
	for len(groups) < 256 {
		n := 0
		for i, g := range groups {
			if g.wrong[g.axis] > groups[n].wrong[groups[n].axis] {
				n = i
			}
		}
		g := groups[n]
		var low, high []rgb
		for _, c := range g.colors {
			if c[g.axis] <= g.average[g.axis] {
				low = append(low, c)
			} else {
				high = append(high, c)
			}
		}
		groups[n] = newGroup(low, count)
		groups = append(groups, newGroup(high, count))
	}
	palette, number := color.Palette{}, map[rgb]uint8{}
	for n, g := range groups {
		palette = append(palette, color.NRGBA{uint8(g.average[0] + .5), uint8(g.average[1] + .5), uint8(g.average[2] + .5), 255})
		for _, c := range g.colors {
			number[c] = uint8(n)
		}
	}
	out := image.NewPaletted(b, palette)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.SetColorIndex(x, y, number[at(x, y)])
		}
	}
	return out
}

type rgb [3]float64

type group struct {
	colors         []rgb
	average, wrong rgb // wrong: the sum of the squares of what each color is away from it
	axis           int // where that is most
}

func newGroup(colors []rgb, count map[rgb]float64) group {
	g, pixels := group{colors: colors}, 0.0
	for _, c := range colors {
		pixels += count[c]
		for i := range c {
			g.average[i] += c[i] * count[c]
		}
	}
	for i := range g.average {
		g.average[i] /= pixels
		for _, c := range colors {
			g.wrong[i] += (c[i] - g.average[i]) * (c[i] - g.average[i]) * count[c]
		}
		if g.wrong[i] > g.wrong[g.axis] {
			g.axis = i
		}
	}
	return g
}

// PNG is the file of a picture.
func PNG(p image.Image) ([]byte, error) {
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, paletted(p))
	return out.Bytes(), err
}

// on puts a picture on a color.
func on(p image.Image, c color.Color) *image.NRGBA {
	out := image.NewNRGBA(p.Bounds())
	draw.Draw(out, out.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), p, p.Bounds().Min, draw.Over)
	return out
}
