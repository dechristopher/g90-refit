package pictures

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/browser"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// If a picture cannot be drawn any more after a change of the firmware, that should not only be known when somebody makes a release.
func TestEveryPictureCanBeDrawn(t *testing.T) {
	t.Parallel()
	for _, name := range Screens() {
		check.Each(t, name, func(t *testing.T) {
			p := Screen(t, name)
			check.Equal(t, p.Bounds(), image.Rect(0, 0, 3*160+2*14, 3*128+2*14))
			known := map[color.Color]int{}
			for y := 14; y < 14+3*128; y += 3 {
				for x := 14; x < 14+3*160; x += 3 {
					known[p.At(x, y)]++
				}
			}
			most := 0
			for _, n := range known {
				most = max(most, n)
			}
			check.That(t, len(known) > 1 && most < 160*128*97/100, "it is empty: %d colors, one of them in %d pixels", len(known), most)
			have, err := os.ReadFile(filepath.Join(emu.Project().Root, "docs", "images", name+".png"))
			check.That(t, err == nil, "nobody has made it: %v", err)
			old, err := png.DecodeConfig(bytes.NewReader(have))
			check.That(t, err == nil && old.Width == p.Bounds().Dx() && old.Height == p.Bounds().Dy(), "the one in docs/images has another size: %v", old)
		})
	}
}

func TestEveryFilmCanBeMade(t *testing.T) {
	t.Parallel()
	for _, name := range Films() {
		check.Each(t, name, func(t *testing.T) {
			f := Take(t, name)
			check.Between(t, f.Seconds(), 6, 14)
			sheet, order := f.Sheet()
			check.That(t, sheet.Bounds().Dx() == 640 && sheet.Bounds().Dy() < 16384, "a browser cannot show %v", sheet.Bounds())
			ms := 0
			for n := 0; n < len(order); n += 2 {
				p := sheet.SubImage(place(order[n]))
				for y := range emu.HEIGHT {
					for x := range emu.WIDTH {
						at := p.Bounds().Min
						if want := colorOf(f.steps[n/2].picture[y][x]); p.At(at.X+x, at.Y+y) != want {
							t.Fatalf("frame %d is not where the list says", n/2)
						}
					}
				}
				ms += order[n+1]
			}
			check.Near(t, float64(ms)/1000, f.Seconds(), 1e-9)
		})
	}
}

// Where the main screen has both VFOs, two different bands say more than the same one twice.
func TestVFOBIsOnAnotherBand(t *testing.T) {
	t.Parallel()
	seen := map[string]*emu.Picture{"zoom": Take(t, "zoom").steps[0].picture, "dark": dark.draw(t)}
	for _, s := range screens {
		if slices.Contains([]string{"stock-main", "refit-main", "daylight-usual", "transmit", "window"}, s.name) {
			seen[s.name] = s.draw(t)
		}
	}
	check.Equal(t, len(seen), 7)
	for name, p := range seen {
		check.Equal(t, emu.Reader{Picture: p, T: t}.Text(23, 38, 9, emu.Large).Text, "07.030.00", "%s", name)
	}
}

// The settings move in the menu now and then, and the film counts the clicks to this one.
func TestTheFilmOfTheMenuPinsCWFocus(t *testing.T) {
	t.Parallel()
	f := Take(t, "menu")
	p := emu.Reader{Picture: f.steps[len(f.steps)-1].picture, T: t}.Page()
	check.Equal(t, []string{p.Lines[p.At].Name, p.Lines[p.At].Value}, []string{"CW Focus", "On"})
	check.Equal(t, p.Pinned, []string{"CW Focus"})
}

func TestTheListOfAFilm(t *testing.T) {
	t.Parallel()
	a, b := &emu.Picture{}, &emu.Picture{}
	b[5][7] = 0xFFFF
	same := *a
	var f Film
	f.add(a, 90)
	f.add(&same, 90) // nothing has moved
	f.add(b, 90)
	f.add(a, 30)
	sheet, order := f.Sheet()
	check.Equal(t, order, []int{0, 180, 1, 90, 0, 30})
	check.Equal(t, sheet.Bounds(), image.Rect(0, 0, 640, 128))
	check.Equal(t, string(List(order)), "[0,180,1,90,0,30]\n")
	check.Near(t, f.Seconds(), 0.3, 1e-9)
}

// ---- files ----

// The display has blue in the upper bits.
func TestColors(t *testing.T) {
	t.Parallel()
	for c, want := range map[uint16]color.NRGBA{0: {0, 0, 0, 255}, 0xFFFF: {255, 255, 255, 255}, 31: {255, 0, 0, 255}, 63 << 5: {0, 255, 0, 255}, 31 << 11: {0, 0, 255, 255},
		16 | 32<<5: {131, 129, 0, 255}} {
		check.Equal(t, colorOf(c), want, "%#x", c)
	}
}

func TestAFileWithFewColorsHasThemAll(t *testing.T) {
	t.Parallel()
	p := image.NewNRGBA(image.Rect(0, 0, 32, 8)) // 256 of them, one half transparent
	for n := range 256 {
		p.SetNRGBA(n%32, n/32, color.NRGBA{uint8(n), uint8(3 * n), 9, uint8(255 - n%2*100)})
	}
	data, err := PNG(p)
	check.That(t, err == nil, "%v", err)
	again, err := png.Decode(bytes.NewReader(data))
	check.That(t, err == nil, "%v", err)
	_, short := again.(*image.Paletted)
	check.That(t, short, "it has no list of its colors")
	for n := range 256 {
		check.Equal(t, color.NRGBAModel.Convert(again.At(n%32, n/32)), color.Color(p.NRGBAAt(n%32, n/32)))
	}
}

func TestFewerColorsLookTheSame(t *testing.T) {
	t.Parallel()
	random, p := emu.Rand(1), image.NewNRGBA(image.Rect(0, 0, 200, 200))
	for y := range 200 {
		for x := range 200 {
			p.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), uint8(100 + random.IntN(8)), 255})
		}
	}
	for x := range 60 { // a thin line that must not get lost in the background
		p.SetNRGBA(x, 3, color.NRGBA{246, 187, 70, 255})
	}
	out := few(p).(*image.Paletted)
	check.That(t, len(out.Palette) <= 256, "%d colors", len(out.Palette))
	sum := 0.0
	for y := range 200 {
		for x := range 200 {
			a, b := p.NRGBAAt(x, y), color.NRGBAModel.Convert(out.At(x, y)).(color.NRGBA)
			sum += math.Hypot(math.Hypot(float64(a.R)-float64(b.R), float64(a.G)-float64(b.G)), float64(a.B)-float64(b.B))
		}
	}
	check.That(t, sum/40000 < 8, "on average %.1f beside it", sum/40000)
	line := color.NRGBAModel.Convert(out.At(20, 3)).(color.NRGBA)
	check.Near(t, float64(line.R), 246, 4)
	check.Near(t, float64(line.B), 70, 4)
}

func TestTheFrameHasRoundCorners(t *testing.T) {
	t.Parallel()
	white := image.NewNRGBA(image.Rect(0, 0, 10, 6))
	for n := range white.Pix {
		white.Pix[n] = 255
	}
	p := framed(white, 2, 5)
	check.Equal(t, p.Bounds(), image.Rect(0, 0, 30, 22))
	check.Equal(t, p.NRGBAAt(0, 0).A, 0)
	check.Equal(t, p.NRGBAAt(29, 21).A, 0)
	check.Equal(t, p.NRGBAAt(15, 0), bezel)
	check.Equal(t, p.NRGBAAt(4, 10), bezel)
	check.Equal(t, p.NRGBAAt(5, 5), color.NRGBA{255, 255, 255, 255})
	check.Equal(t, p.NRGBAAt(24, 16), color.NRGBA{255, 255, 255, 255})
	check.Equal(t, p.NRGBAAt(25, 16), bezel)
}

// GitHub shows the README on white or on black. What is painted into the corners is wrong on one of them.
func TestNothingIsBehindTheCornersInTheREADME(t *testing.T) {
	t.Parallel()
	root := emu.Project().Root
	text, err := os.ReadFile(filepath.Join(root, "README.md"))
	check.That(t, err == nil, "%v", err)
	all := regexp.MustCompile(`<img [^>]*src="(docs/images/[\w-]+\.\w+)" width="(?:340|400)"`).FindAllSubmatch(text, -1)
	check.That(t, len(all) >= 11, "only %d pictures", len(all))
	for _, one := range all {
		check.Each(t, string(one[1]), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, string(one[1])))
			check.That(t, err == nil, "%v", err)
			if bytes.HasPrefix(data, []byte("RIFF")) { // its first picture
				ctx, stop, err := browser.Start()
				if errors.Is(err, browser.ErrNone) {
					t.Skip(err)
				}
				check.That(t, err == nil, "%v", err)
				defer stop()
				data, err = browser.ToPNG(ctx, data)
				check.That(t, err == nil, "%v", err)
			}
			p, err := png.Decode(bytes.NewReader(data))
			check.That(t, err == nil, "%v", err)
			check.Equal(t, p.Bounds(), image.Rect(0, 0, 508, 412))
			for _, corner := range []image.Point{{0, 0}, {507, 0}, {0, 411}, {507, 411}} {
				_, _, _, alpha := p.At(corner.X, corner.Y).RGBA()
				check.Equal(t, alpha, 0, "corner", corner)
			}
		})
	}
}

func TestWhatHasChanged(t *testing.T) {
	t.Parallel()
	a, b := image.NewNRGBA(image.Rect(0, 0, 40, 30)), image.NewNRGBA(image.Rect(0, 0, 40, 30))
	check.Equal(t, changed(nil, a), a.Bounds())
	b.SetNRGBA(7, 9, color.NRGBA{1, 0, 0, 255})
	b.SetNRGBA(20, 12, color.NRGBA{1, 0, 0, 255})
	check.Equal(t, changed(a, b), image.Rect(7, 9, 21, 13))
}

// The page must not say that it has no release, or show the one before.
func TestThePictureOfThePageHasThisVersion(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	_, text, err := thisVersion(emu.Project().Root)
	check.That(t, err == nil, "%v", err)
	var r firmware.Release
	check.That(t, json.Unmarshal(text, &r) == nil, "it cannot be read")
	version, err := emu.Project().Version()
	check.That(t, err == nil && r.Version == version, "it is %s and not %s: %v", r.Version, version, err)
	check.That(t, r.Units.Main != nil && r.Units.Head != nil && len(r.Units.Main.Changes)+len(r.Units.Head.Changes) == 0, "the units are wrong")
}

// Films are in WebP files, which only a browser can write here. It must not change a pixel.
func TestTheBrowserKeepsEveryPixel(t *testing.T) {
	t.Parallel()
	ctx, stop, err := browser.Start()
	if errors.Is(err, browser.ErrNone) {
		t.Skip(err)
	}
	check.That(t, err == nil, "%v", err)
	defer stop()
	random, p := emu.Rand(2), image.NewNRGBA(image.Rect(0, 0, 160, 128))
	for y := range 128 {
		for x := range 160 {
			p.SetNRGBA(x, y, color.NRGBA{uint8(random.IntN(256)), uint8(random.IntN(256)), uint8(random.IntN(256)), 255})
		}
	}
	data, err := PNG(p)
	check.That(t, err == nil, "%v", err)
	made, err := browser.WebP(ctx, data, 1)
	check.That(t, err == nil && bytes.HasPrefix(made, []byte("RIFF")) && bytes.Contains(made[:40], []byte("WEBP")), "no WebP: %v", err)
	back, err := browser.ToPNG(ctx, made)
	check.That(t, err == nil, "%v", err)
	again, err := png.Decode(bytes.NewReader(back))
	check.That(t, err == nil, "%v", err)
	for y := range 128 {
		for x := range 160 {
			check.Equal(t, color.NRGBAModel.Convert(again.At(x, y)), color.Color(p.NRGBAAt(x, y)))
		}
	}
}
