package power

import (
	"bytes"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Daylight: every page of the radio in dark on light, and the pictures when switching on and off.

const (
	setWindow  = 0x080118A4
	toMemory   = 0x08011AB0 // what follows are pixels
	pixels     = 0x080134F8
	daylightOn = 2 // in keeping
)

// luminance is what the eye sees of a color, from 0 to 1.
func luminance(color uint16) float64 {
	part := func(v uint16, most float64) float64 {
		x := float64(v) / most
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*part(color&31, 31) + 0.7152*part(color>>5&63, 63) + 0.0722*part(color>>11, 31)
}

func contrast(a, b uint16) float64 {
	x, y := luminance(a)+0.05, luminance(b)+0.05
	return max(x, y) / min(x, y)
}

func byDay(p *emu.Picture) *emu.Picture {
	var out emu.Picture
	for y, row := range p {
		for x, c := range row {
			out[y][x] = ByDay(c)
		}
	}
	return &out
}

// mostly is the share of a picture for which this is so.
func mostly(is func(x, y int) bool) float64 {
	return float64(whole().count(is)) / float64(emu.WIDTH*emu.HEIGHT)
}

func TestAllColors(t *testing.T) {
	t.Parallel()
	const at, size = 0x20020000, 0x4000 // pixels at a time
	h := emu.NewHead(t, emu.HeadPatches()...)
	SetDay(h, true)
	for first := 0; first < 0x10000; first += size {
		colors := make([]int, size)
		for n := range colors {
			colors[n] = first + n
		}
		data := emu.Halves(colors...)
		h.Write(at, data)
		h.Call(setWindow, 0, emu.WIDTH-1, 0, emu.HEIGHT-1)
		h.Call(toMemory)
		h.Call(pixels, at, size)
		for n, c := range colors {
			got := h.LCD[n/emu.WIDTH][n%emu.WIDTH]
			check.That(t, got == ByDay(uint16(c)), "%#x becomes %#x, not %#x", c, got, ByDay(uint16(c)))
		}
		check.That(t, bytes.Equal(h.Read(at, 2*size), data), "they change in memory") // they may be needed again
	}
}

func TestWhatIsDarkGetsLightAndColorsStayWhatTheyAre(t *testing.T) {
	t.Parallel()
	check.Equal(t, []uint16{ByDay(0), ByDay(emu.White)}, []uint16{emu.White, 0})
	named := map[string]uint16{"green": 63 << 5, "amber": 31 | 47<<5, "red": 31, "yellow": 31 | 63<<5, "sky": 12 | 50<<5 | 31<<11, "gray": 16 | 32<<5 | 16<<11}
	for name, least := range map[string]float64{"green": 4.5, "amber": 4.5, "red": 7, "yellow": 3.5, "sky": 4.5, "gray": 4} {
		c := named[name]
		check.That(t, contrast(ByDay(c), emu.White) > least, "%s: a contrast of %.1f", name, contrast(ByDay(c), emu.White))
		if name == "gray" {
			continue
		}
		parts := func(c uint16) []int { return []int{int(c & 31), int(c >> 6 & 31), int(c >> 11)} }
		least := func(x []int) int { return ArgMax(Map(x, func(v int) int { return -v })) }
		before, after := parts(c), parts(ByDay(c))
		check.That(t, ArgMax(before) == ArgMax(after) && least(before) == least(after), "%s: %v becomes %v", name, before, after)
	}
	last := 2.0
	for n := range uint16(32) {
		now := luminance(ByDay(n | (n<<1|n>>4)<<5 | n<<11))
		check.That(t, now < last, "gray %d is not darker than the one before", n)
		last = now
	}
}

// Turned round like the others they were dark brown, and small ones looked black. Each amber of our patches is among them.
func TestSmallAmberLettersAreNeitherBlackNorWhite(t *testing.T) {
	t.Parallel()
	const setColor, fill = 0x080153E0, 0x080161EC
	h := emu.NewHead(t, emu.HeadPatches()...)
	SetDay(h, true)
	known := []int{0x00BFFF, 0x45BCF6, 0x46BCF6} // 0xBBGGRR
	for _, rgb := range known {
		*h.LCD = emu.Picture{}
		h.Call(setColor, rgb)
		h.Call(fill, 0, 0, 9, 9)
		check.That(t, part{0, 0, 10, 10}.all(func(x, y int) bool { return h.LCD[y][x] == BurntOrange }), "%#x becomes %#x", rgb, h.LCD[0][0])
	}
	check.That(t, contrast(BurntOrange, emu.White) > 4.5 && contrast(BurntOrange, 0) > 4.4, "its contrast is too low")
	red, green, blue := BurntOrange&31, BurntOrange>>6&31, BurntOrange>>11
	check.That(t, float64(red) > 2.5*float64(green) && blue == 0, "it is no orange")
	check.That(t, float64(red) > 1.4*float64(ByDay(31)&31), "it looks like a warning in red")
	used, name := []int{}, regexp.MustCompile(`(?:AMBER|GOLD)\s*=?\s*(0x\w{6})\b`)
	err := filepath.WalkDir(filepath.Join(emu.Project().Root, "patches"), func(path string, _ fs.DirEntry, err error) error {
		if ext := filepath.Ext(path); err != nil || ext != ".c" && ext != ".h" {
			return err
		}
		text, err := os.ReadFile(path)
		for _, m := range name.FindAllSubmatch(text, -1) {
			v, _ := strconv.ParseInt(string(m[1]), 0, 64)
			used = append(used, int(v))
		}
		return err
	})
	check.That(t, err == nil, "%v", err)
	slices.Sort(used)
	check.Equal(t, slices.Compact(used), known)
}

// In the dark it is the other way round. The empty band has to be light in both ways of looking at it, for each of the palettes.
func TestStationsAreDarkOnALightWaterfall(t *testing.T) {
	t.Parallel()
	for palette := range Palettes {
		check.Each(t, palette, func(t *testing.T) {
			row := Flat(8)
			for x := 40; x < 44; x++ {
				row[x] = 34
			}
			h := NewPainted(t, PaintedView{Frames: slices.Repeat([][]int{row}, 30), Colors: palette})
			mean := func(x0, x1 int, of func(uint16) uint16) float64 {
				sum, p := 0.0, part{x0, 118, x1, 124}
				p.all(func(x, y int) bool { sum += luminance(of(h.LCD[y][x])); return true })
				return sum / float64((p.x1-p.x0)*(p.y1-p.y0))
			}
			same := func(c uint16) uint16 { return c }
			empty, station := mean(100, 120, ByDay), mean(41, 43, ByDay)
			check.That(t, empty > 2.2*station && empty > 0.25, "by day the band has %.2f and a station %.2f", empty, station)
			check.That(t, mean(100, 120, same) < mean(41, 43, same), "in the dark a station is darker")
		})
	}
}

// ---- all pages ----

func theMainScreen(d *Desk) (seen []*emu.Picture) {
	look := func() { seen = append(seen, d.Look()) }
	SwitchDecoder(d.Head)
	for _, row := range levels() {
		SetDecoded(d.Head, "CQ CQ DE K4SWL K")
		d.Spectrum(row)
	}
	look()
	for _, key := range []int{0x84, KeyNB, KeyAGC} { // the windows of POW, KEY and AGC
		d.Press(key)
		look()
	}
	d.Put(0x200071BC, 0)
	d.Passes(3)
	look()
	for _, row := range levels()[:5] {
		d.SpectrumAt(row, true, 0)
	}
	look()
	return seen
}

func theMenus(d *Desk) []*emu.Picture {
	pages := []Act{}
	for range 9 {
		pages = append(pages, Key(KeyNext), Key(KeyDial))
	}
	return slices.Concat(d.In("Receive", pages...), d.In("Palette", ByKnob(3), Key(KeyDial), Key(KeyExit)))
}

func theLists(d *Desk) []*emu.Picture {
	return append(append(d.Menu(KeyVolume, ByDial(9), Key(KeyExit)), d.Menu(KeyAB, ByDial(3), Key(KeyOK))...), d.Look())
}

func theEditor(d *Desk) (seen []*emu.Picture) {
	clicks := []int{3, 1}
	d.OnDelay = func(int) {}
	d.Stub(0x08012EA4, func(r [4]int) int { // it asks for the knobs
		if r[0] != 2 {
			return 0
		}
		if len(seen) == 4 {
			d.Put(emu.Keys, KeyVM)
		}
		seen = append(seen, d.Look())
		if n := len(seen) - 1; n < len(clicks) {
			return clicks[n]
		}
		return 0
	})
	d.Stub(d.Address("leave_page")&^1, func([4]int) int { return 0 })
	d.Call("edit_message", 1)
	return seen
}

// own: the rows of scope and waterfall, and of the samples of their colors. There Daylight has some of its own: see tests/screen.
func TestEveryPageIsTheSameInOtherColors(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		pages func(d *Desk) []*emu.Picture
		own   [2]int
	}{"main screen": {theMainScreen, [2]int{76, 128}}, "menus": {theMenus, [2]int{78, 112}}, "lists": {theLists, [2]int{}}, "editor": {theEditor, [2]int{}}} {
		check.Each(t, name, func(t *testing.T) {
			var seen [2][]*emu.Picture
			for n, day := range []bool{false, true} {
				d := NewSaved(t)
				SetDay(d.Head, day)
				d.Call(mainScreen)
				d.PutByte(Newer, 0) // so that its own line says the same, and that of Contrast
				d.PutByte(Newer+4, 0x80)
				seen[n] = c.pages(d)
			}
			check.That(t, len(seen[0]) == len(seen[1]) && len(seen[0]) >= 3, "%d and %d pictures", len(seen[0]), len(seen[1]))
			for n, dark := range seen[0] {
				day, want := seen[1][n], byDay(dark)
				if Same(dark[1][41], InRed) { // the letters of the TX tile stay white: black ones could not be read on that red
					for y := 1; y < 11; y++ {
						for x := 41; x < 59; x++ {
							if dark[y][x] == emu.White {
								want[y][x] = emu.White
							}
						}
					}
				}
				for y := range day {
					check.That(t, day[y] == want[y] || y >= c.own[0] && y < c.own[1], "picture %d, row %d", n, y)
				}
				check.That(t, mostly(Differs(day, dark)) > 0.9, "picture %d is dark", n)
			}
		})
	}
}

func TestTheMenuTurnsRoundAtOnce(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	is := func(want int) { t.Helper(); check.Equal(t, d.Byte(keeping), want) }
	seen := d.In("Daylight", ByKnob(1), ByKnob(-1))
	before, on := seen[0], seen[1]
	check.That(t, *seen[2] == *before, "it does not turn back")
	check.That(t, *d.System(ByKnob(1), Close)[0] == *on && mostly(Differs(on, before)) > 0.9, "a part stays as it was")
	check.That(t, *d.System(ByDial(0), Close)[0] == *on, "it is another one when it opens again")
	is(daylightOn)
	check.That(t, mostly(Is(d.Look(), emu.White)) > 0.5, "the main screen is dark")
	check.That(t, *d.System(Key(KeyDial), Close)[0] == *before, "a press does not flip it")
	is(0)
}

func TestItIsOffUntilSomebodyWantsIt(t *testing.T) {
	t.Parallel()
	for _, saved := range []int{0, 2, 255} {
		h := emu.NewHead(t, emu.HeadPatches()...)
		h.PutByte(Newer, saved)
		h.Call("use_daylight")
		check.Equal(t, h.Byte(keeping), 0, saved)
	}
}

// ---- on and off ----

func TestTheStartIsDarkAndThenComesTheDay(t *testing.T) {
	t.Parallel()
	for day, color := range map[int]uint16{0: 0, 1: emu.White} {
		h := emu.NewHead(t, emu.HeadPatches()...)
		h.PutByte(Newer, day)
		h.PutByte(keeping, 0)
		before, times := h.Look(), 0
		h.On(h.Address("use_daylight")&^1, func() {
			times++
			check.That(t, *h.LCD == *before, "the screen changes too early")
		})
		h.Call("leave_logo")
		check.Equal(t, times, 1)
		check.Equal(t, mostly(Is(h.Look(), color)), 1.0)
	}
}

func TestThePictureThatCollapsesIsTheOneOnTheScreen(t *testing.T) {
	t.Parallel()
	for name, v := range map[string]screenView{"empty": {}, "all": everything, "transmitting": {send: true}} {
		check.Each(t, name, func(t *testing.T) {
			v.day = true
			h := busy(t, v)
			want := nextFrame(h)
			rows := keepOnly(h)
			check.That(t, alike(rows, want) > 0.999, "only %.4f of it are the same", alike(rows, want))
			white := 0
			for _, row := range rows {
				white += Count(row[:], func(c uint16) bool { return c == emu.White })
			}
			check.That(t, white > 3*emu.WIDTH*emu.HEIGHT/20, "it is dark")
		})
	}
}

func TestAroundThePictureTheTubeIsBlack(t *testing.T) {
	t.Parallel()
	h := busy(t, screenView{day: true})
	choose(h, crt, crt)
	h.Skip(lightPin)
	h.Put(fromMain+4, 4) // the main unit has cut the supply already
	var heights []int
	h.OnDelay = func(int) {
		rows, _ := lit(h.LCD)
		if len(rows) == 0 || rows[0] == 0 {
			return
		}
		check.That(t, inOnePiece(rows) && math.Abs(middle(rows)-63.5) <= 0.5, "not in one piece in the middle: %v", rows)
		heights = append(heights, len(rows))
	}
	h.Call("switch_off")
	check.That(t, len(heights) > 9 && heights[0] > 120, "the heights: %v", heights)
	check.That(t, pairs(heights[:9], func(a, b int) bool { return a >= b }), "it grows: %v", heights)
	check.That(t, whole().dark(h.LCD), "something is left on the screen")
}

// The main unit sends a frame every 85 ms, and painting one takes 35 ms in stock. The outlines of the numbers take 2 ms.
func TestPaintingTakesLittleLonger(t *testing.T) {
	t.Parallel()
	takes := func(day bool) float64 {
		h := busy(t, everything)
		SetDay(h, day)
		h.Call(mainScreen)
		h.Spectrum(levels()[0])
		clock := h.Clock(func(int) {}, HalfMs, 1)
		start := clock.Us()
		h.Spectrum(levels()[1])
		return (clock.Us() - start) / 1000
	}
	dark, day := takes(false), takes(true)
	check.That(t, dark < 47 && day-dark < 12, "%.1f ms, by day %.1f", dark, day)
}
