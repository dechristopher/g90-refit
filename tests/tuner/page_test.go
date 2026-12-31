package tuner_test

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The page of the sweep on the head, with a main unit and an antenna.

// Colors as the screen has them, and where the graph is.
const (
	slate        = 0x41A6
	inRed        = 0x421F
	inYellow     = emu.Amber
	left, right  = 4, 155
	upper, lower = 21, 95 // SWR 10 and 1
	perDecade    = 74
	overBand     = 151.
)

var (
	sweepKey = Key(KeyOK)
	exit     = Key(KeyExit)
	names    = []string{"160", "80", "60", "40", "30", "20", "17", "15", "12", "10"}
)

func dipoleAt(mhz float64) AntennaOf { return NewDipole(mhz*1e6, DipoleView{}) }

func newPage(t testing.TB, mhz float64, dial int) *Sweeps {
	t.Helper()
	s := NewSweeps(t, dipoleAt(mhz))
	s.DialIs(dial)
	return s
}

// paper is a picture that can be read.
type paper struct{ emu.Reader }

// last is the page after the last of these acts, and each has all of them.
func last(s *Sweeps, acts ...Act) paper { s.T.Helper(); return each(s, acts...)[len(acts)-1] }

func each(s *Sweeps, acts ...Act) []paper {
	s.T.Helper()
	return Map(s.SweepPage(append(slices.Clone(acts), exit)...)[:len(acts)], func(p *emu.Picture) paper { return paper{emu.Reader{Picture: p, T: s.T}} })
}

func (p paper) says(x, y, count int, font emu.Font) string {
	p.T.Helper()
	return strings.TrimSpace(p.Text(x, y, count, font).Text)
}

func (p paper) reads(x, y int, words string, font emu.Font) bool {
	text, err := p.TryText(x, y, len(words), font)
	return err == nil && text.Text == words
}

// message is one in amber, in the middle of the page.
func (p paper) message() string {
	p.T.Helper()
	text := p.Text(2, 40, 26, emu.Small)
	check.Equal(p.T, text.Inks, []uint16{inYellow}, "the color of %q", text.Text)
	return strings.TrimRight(text.Text, " ")
}

// heading is the line at the top: the band, the frequency and its SWR. Only the first one if it is something else.
type heading struct{ band, mhz, swr string }

func (p paper) top() (h heading) {
	p.T.Helper()
	if p.Picture[5][3] != slate {
		return heading{band: p.says(3, 1, 9, emu.Large)}
	}
	wide := Count(p.Picture[5][:30], func(c uint16) bool { return c == slate || c == emu.White })
	h = heading{band: p.Text(5, 4, (wide-5)/6, emu.Small).Text, mhz: p.says(31, 1, 6, emu.Large)}
	if p.Picture[8][140] == inRed {
		h.swr = "TX"
	} else if !p.Blank(133, 1, 157, 15) {
		h.swr = p.says(133, 1, 3, emu.Large)
	}
	return h
}

func number(t testing.TB, text string) float64 {
	t.Helper()
	n, err := strconv.ParseFloat(text, 64)
	check.That(t, err == nil, "%q is no number", text)
	return n
}

func (p paper) mhz() float64 { p.T.Helper(); return number(p.T, p.top().mhz) }
func (p paper) swr() float64 { p.T.Helper(); return number(p.T, p.top().swr) }

func isCurve(c uint16) bool { return c == emu.Green || c == inYellow || c == inRed }

// curve is the SWR in each column where there is one, from the middle of its two or more bright rows.
func (p paper) curve() map[int]float64 {
	seen := map[int]float64{}
	for x := left; x <= right; x++ {
		sum, n := 0, 0
		for y := upper; y <= lower; y++ {
			if isCurve(p.Picture[y][x]) {
				sum, n = sum+y, n+1
			}
		}
		if n > 0 {
			seen[x] = math.Pow(10, (lower-float64(sum)/float64(n)+0.5)/perDecade)
		}
	}
	return seen
}

// cursor is the column of the upright line. The square on it is 5 columns wide.
func (p paper) cursor() int {
	p.T.Helper()
	var lit []int
	for x := left; x <= right; x++ {
		n := 0
		for y := upper; y <= lower; y++ {
			if p.Picture[y][x] == emu.Light {
				n++
			}
		}
		if n > 60 {
			lit = append(lit, x)
		}
	}
	check.Equal(p.T, len(lit), 1, "upright lines")
	return lit[0]
}

// bar are the columns that are green below the curve.
func (p paper) bar() (green []int) {
	p.T.Helper()
	for x := left; x <= right; x++ {
		check.That(p.T, p.Picture[97][x] == p.Picture[98][x] && p.Picture[98][x] == p.Picture[99][x], "the bar has different rows at %d", x)
		if p.Picture[97][x] == emu.Green {
			green = append(green, x)
		}
	}
	return green
}

// tile is a band on the page of all of them. The edge has a color if it is marked.
type tile struct {
	swr, mhz    string
	color, edge uint16
}

func placeOf(n int) (x, y int) { return 2 + n%5*32 - n%5/2, 18 + n/5*46 }

func (p paper) tiles() map[string]tile {
	p.T.Helper()
	out := map[string]tile{}
	for n, name := range names {
		x, y := placeOf(n)
		check.That(p.T, p.reads(x+15-3*len(name), y+3, name, emu.Small), "the tile of %s has another name", name)
		var one tile
		if !p.reads(x+7, y+14, "--", emu.Large) {
			text := p.Text(x+3, y+14, 3, emu.Large)
			one.swr = strings.TrimSpace(text.Text)
			one.color, _ = text.Ink()
		}
		one.edge = p.Picture[y-1][x]
		check.That(p.T, p.All(x, y-1, x+30, y, one.edge) && p.All(x, y+43, x+30, y+44, one.edge), "the edge of %s has more than one color", name)
		if one.edge != 0 { // neighbors can share the sides
			check.That(p.T, p.All(x-1, y, x, y+43, one.edge) && p.All(x+30, y, x+31, y+43, one.edge), "the edge of %s is not closed", name)
		}
		for _, count := range []int{5, 4} {
			if at := x + 15 - 2*count; one.mhz == "" && !p.Blank(at, y+33, at+1, y+38) {
				one.mhz = p.says(at, y+33, count, emu.Tiny)
			}
		}
		out[name] = one
	}
	return out
}

// marked are the bands with an edge of this color.
func (p paper) marked(color uint16) (out []string) {
	p.T.Helper()
	tiles := p.tiles()
	for _, name := range names {
		if tiles[name].edge == color {
			out = append(out, name)
		}
	}
	return out
}

func (p paper) isYellow(left, top, right, bottom int) (n int) {
	for y := top; y < bottom; y++ {
		n += Count(p.Picture[y][left:right], func(c uint16) bool { return c == inYellow })
	}
	return n
}

func TestThePageOfOneBand(t *testing.T) {
	t.Parallel()
	antenna := dipoleAt(28.45)
	s := newPage(t, 28.45, 28_060_000)
	page := last(s, sweepKey)
	check.Equal(t, page.Keys(), "PREV SWEEP EXIT NEXT")
	best := 28.0
	for mhz := 28.0; mhz < 29.7; mhz += 0.01 {
		if antenna.SWR(mhz*1e6) < antenna.SWR(best*1e6) {
			best = mhz
		}
	}
	h := page.top()
	check.Equal(t, []string{h.band, h.swr}, []string{"10m", "1.2"})
	check.Near(t, page.mhz(), best, 0.05, "the best frequency")
	column := func(mhz float64) float64 { return left + (mhz-28)/1.7*overBand }
	at := func(x int) float64 { return antenna.SWR(28e6 + 1.7e6*float64(x-left)/overBand) }
	check.Near(t, float64(page.cursor()), column(page.mhz()), 1, "the cursor")
	shown := page.curve()
	check.That(t, len(shown) > 140, "the curve has %d columns", len(shown))
	for x, swr := range shown {
		check.Near(t, swr/at(x), 1, 0.06, "the curve at %d", x)
	}
	good := page.bar() // where it is below 2
	end := good[len(good)-1]
	check.That(t, good[0] == left && end-good[0]+1 == len(good), "the bar has gaps: %v", good)
	check.That(t, at(end-2) < 2.02 && at(end+3) > 1.98, "the bar ends at an SWR of %.2f", at(end))
	for x := range emu.WIDTH { // the dial, a triangle
		check.Equal(t, page.Picture[19][x] == inYellow, x == int(math.Round(column(28.06))), "the mark of the dial at %d", x)
	}
	check.That(t, page.Blank(0, 0, 2, 112) && page.Blank(158, 0, emu.WIDTH, 112), "something is at the edges")
}

// And each is where it belongs.
func TestTheNumbersBelowAreRound(t *testing.T) {
	t.Parallel()
	for hz, said := range map[int]string{1_850_000: "1.80 1.85 1.90 1.95 2.00", 3_560_000: "3.6 3.8 4.0", 5_360_000: "5.355 5.360 5.365",
		7_060_000: "7.0 7.1 7.2 7.3", 10_110_000: "10.10 10.12 10.14", 14_060_000: "14.0 14.1 14.2 14.3", 18_090_000: "18.10 18.15",
		21_060_000: "21.0 21.2 21.4", 24_900_000: "24.90 24.95", 28_060_000: "28.0 28.5 29.0 29.5"} {
		check.Each(t, hz, func(t *testing.T) {
			s := newPage(t, float64(hz)/1e6, hz)
			page := last(s, ByDial(0))
			low, high := 5_351_600, 5_366_400
			for _, b := range s.SweepBands() {
				if hz/1_000_000 != 5 && b.Low <= hz && hz <= b.High {
					low, high = b.Low+100, b.High-100
				}
			}
			high = low + (high-low)/63/10*10*63 // the last of the 64 points
			letters := 0
			for _, word := range strings.Fields(said) {
				letters += len(word)
				x := left + (number(t, word)*1e6-float64(low))/float64(high-low)*overBand
				from := max(left, min(int(math.Round(x))-2*len(word), 156-4*len(word)))
				seen := 0
				for at := max(0, from-1); at <= from+1; at++ {
					if page.reads(at, 102, word, emu.Tiny) {
						seen++
					}
				}
				check.Equal(t, seen, 1, "%s at %d", word, from)
			}
			lit := 0
			for x := range emu.WIDTH {
				if !page.Blank(x, 102, x+1, 108) {
					lit++
				}
			}
			check.That(t, lit <= 4*letters, "there are other numbers, too") // and no others
		})
	}
}

// Only if there is something to say.
func TestWhatItSays(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		resonant float64
		dial     int
		best     float64
		words    string
		x        int
	}{{24.2, 28_060_000, 28.0, "< too long", 14}, {23.2, 21_060_000, 21.449, "too short >", 82}, {24.2, 24_900_000, 24.89, "", 14},
		{7.1, 14_060_000, 0, "not for 20 m", 14}} {
		check.Each(t, fmt.Sprint(c.resonant, " ", c.dial), func(t *testing.T) {
			page := last(newPage(t, c.resonant, c.dial), sweepKey)
			if c.words != "" {
				text := page.Text(c.x, 83, len(c.words), emu.Small)
				check.Equal(t, text.Text, c.words)
				check.Equal(t, text.Inks, []uint16{inYellow})
			} else {
				check.Equal(t, len(page.bar()), 152, "the bar")
				check.Equal(t, page.isYellow(0, 83, emu.WIDTH, 91), 0, "yellow pixels")
			}
			if c.best != 0 {
				check.Near(t, page.swr()/dipoleAt(c.resonant).SWR(c.best*1e6), 1, 0.05, "the SWR")
				check.Near(t, page.mhz(), c.best, 0.01, "the frequency")
			} else {
				check.Equal(t, page.top().swr, ">10")
				check.Equal(t, len(page.bar()), 0, "the bar")
			}
		})
	}
}

// From point to point, and it leaves nothing behind. It never tunes.
func TestTheDialMovesTheCursor(t *testing.T) {
	t.Parallel()
	antenna, s := dipoleAt(28.45), newPage(t, 28.45, 28_060_000)
	pages := each(s, sweepKey, ByDial(1), ByDial(20), ByDial(-200), ByDial(500), ByDial(-200), ByDial(21))
	first, low, high, again := pages[0], pages[3], pages[4], pages[5]
	check.Near(t, pages[1].mhz()-first.mhz(), 0.027, 0.0021, "one click")
	check.Near(t, pages[2].mhz()-pages[1].mhz(), 0.54, 0.02, "twenty")
	check.Equal(t, []float64{low.mhz(), high.mhz(), again.mhz()}, []float64{28, 29.7, 28}, "the ends")
	for n, p := range pages {
		swr, x := antenna.SWR(p.mhz()*1e6), p.cursor()
		check.Near(t, left+(p.mhz()-28)/1.7*overBand, float64(x), 1, "the cursor of page %d", n)
		check.Near(t, p.swr()/swr, 1, 0.05, "the SWR of page %d", n)
		y, white := int(math.Round(lower-perDecade*math.Log10(swr))), 0
		for row := upper; row <= lower; row++ {
			c := p.Picture[row][x]
			check.That(t, c == emu.White || c == emu.Light || isCurve(c), "the cursor of page %d has the color %x", n, c)
			if c == emu.White && row >= y-3 && row <= y+3 {
				white++
			}
		}
		check.That(t, white > 0, "there is no square on the curve of page %d", n)
	}
	check.That(t, *low.Picture == *again.Picture, "it is another page now")
	for _, p := range []paper{first, pages[2], pages[6]} {
		x := p.cursor()
		for row := 15; row < 112; row++ {
			for column := range emu.WIDTH {
				if (column < x-2 || column > x+2) && (column < left-2 || column > left+2) {
					check.Equal(t, p.Picture[row][column], low.Picture[row][column], "%d, %d", column, row)
				}
			}
		}
	}
	check.Equal(t, s.Freq(), 28_060_000, "the dial")
}

// A press of a knob goes to all the bands and back, and the other two knobs do as PREV and NEXT.
func TestOnlySWEEPSends(t *testing.T) {
	t.Parallel()
	const all = "All bands"
	s := newPage(t, 14.2, 14_060_000)
	pages := each(s, Key(KeyDial), ByDial(-1), Key(KeyDial), ByKnob(1), Key(KeyNext), Key(KeyPrev), ByVolume(-1), Key(KeyVolume), ByDial(2), Key(KeyFilter),
		ByDial(3), ByDial(-3))
	check.Equal(t, Map(pages, func(p paper) string { return p.top().band }),
		[]string{all, all, "30m", "20m", "17m", "20m", "30m", all, all, "17m", "17m", "17m"})
	check.That(t, len(s.Tuned) == 0 && s.OnAir == 0, "it has sent")
}

func TestItLeavesEverythingAsItWas(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		vfo   int
		split bool
	}{{0, false}, {0, true}, {1, true}} {
		check.Each(t, c, func(t *testing.T) {
			s := newPage(t, 14.2, 28_060_000)
			s.VFOIs(c.vfo, 14_060_000)
			s.Flag(FlagSplit, c.split)
			before := s.Read(Settings, 0x5C)
			last(s, sweepKey)
			check.Equal(t, len(s.Tuned), 1, "sweeps")
			one := s.Tuned[0]
			check.That(t, c.vfo == 1 || one.Hz > 14_000_000 && one.Hz < 14_350_000, "it began at %d Hz", one.Hz)
			check.That(t, one.Hops == synthesizers && one.Flags&FlagSplit == 0, "the sweep: %+v", one)
			check.Equal(t, s.Read(Settings, 0x5C), before, "the settings")
			check.Equal(t, s.Byte(0x200071C7), 0, "it transmits")
			check.Equal(t, s.Half(0x200056A8), 3, "the scope") // has its levels again, and never sees the numbers
			check.Equal(t, s.Main.Read(Frame+4, 0x20), before[4:0x24], "what the main unit has")
		})
	}
}

func TestAllBands(t *testing.T) {
	t.Parallel()
	s := newPage(t, 24.2, 27_000_000) // in no band: it opens with this page
	s.Flag(FlagAllowed, false)
	pages := each(s, ByDial(0), sweepKey, Key(KeyPrev), Key(KeyPrev), ByKnob(2), ByDial(-1), Key(KeyDial))
	empty, page, ten, twelve, over, moved, opened := pages[0], pages[1], pages[2], pages[3], pages[4], pages[5], pages[6]
	for _, one := range s.Tuned {
		check.That(t, one.Flags&FlagAllowed != 0, "it may not transmit") // else stock goes another way to transmit
	}
	check.Equal(t, s.Word(Flags)&FlagAllowed, 0, "the permission")
	check.Equal(t, page.top().band, "All bands")
	check.Equal(t, page.Keys(), "PREV SWEEP EXIT NEXT")
	check.That(t, len(s.Tuned) == 10 && s.OnAir < 3500 && s.Ms < 9500, "%d sweeps, %d ms on the air of %d", len(s.Tuned), s.OnAir, s.Ms)
	for name, one := range empty.tiles() {
		check.Equal(t, one.swr+one.mhz, "", "%s before the sweep", name)
	}
	check.Equal(t, empty.says(102, 6, 9, emu.Small), "sends 2 W")
	check.Equal(t, page.says(138, 6, 3, emu.Small), "SWR")
	found := page.tiles()
	for name, want := range map[string]tile{"160": {swr: ">10"}, "12": {"1.7", "24.89", emu.Green, 0}, "10": {"6.2", "28.00", inRed, 0}, "15": {"6.4", "21.45", inRed, 0}} {
		got := found[name]
		if name == "160" {
			got.color = 0
		}
		got.edge = 0
		check.Equal(t, got, want, name)
	}
	check.Equal(t, page.marked(emu.White), []string{"160"})
	check.Equal(t, ten.top().band, "10m")
	check.Equal(t, ten.says(14, 83, 10, emu.Small), "< too long") // with the same numbers
	check.Equal(t, twelve.top(), heading{"12m", "24.890", "1.7"})
	check.Equal(t, over.top().band, "All bands")
	check.Equal(t, over.marked(emu.White), []string{"12"})
	check.Equal(t, moved.marked(emu.White), []string{"15"})
	check.Equal(t, opened.top().band, "15m")
	check.That(t, page.Blank(0, 0, 1, 112) && page.Blank(159, 0, 160, 112), "something is at the edges")
}

// All of the frame, also after the page has been drawn anew, and no other tile has a part of it.
func TestEachTileCanHaveTheMark(t *testing.T) {
	t.Parallel()
	s := newPage(t, 14.2, 1_850_000)
	for n, name := range names {
		page := last(s, Key(KeyDial), ByDial(n), Key(KeyDial), Key(KeyDial)) // to the tiles, to this one, into it, and back
		x0, y0 := placeOf(n)
		for y := 16; y < 110; y++ {
			for x := range emu.WIDTH {
				inside := x >= x0-1 && x <= x0+30 && y >= y0-1 && y <= y0+43
				edge := inside && (x == x0-1 || x == x0+30 || y == y0-1 || y == y0+43)
				check.Equal(t, page.Picture[y][x] == emu.White, edge, "%s: %d, %d", name, x, y)
			}
		}
	}
}

func TestItSendsInTheBandsOnly(t *testing.T) {
	t.Parallel()
	s := newPage(t, 14.2, 28_060_000)
	last(s, Key(KeyPrev), Key(KeyNext), Key(KeyNext), sweepKey)
	bands := slices.DeleteFunc(s.SweepBands(), func(b SweepBand) bool { return !b.Used })
	check.Equal(t, len(s.Main.Hops), 10*(4*16+1), "the synthesizer")
	for _, hop := range s.Main.Hops {
		hz := hop.Hz
		check.That(t, slices.ContainsFunc(bands, func(b SweepBand) bool { return b.Low+100 <= hz && hz <= b.High-100 }), "%d Hz is in no band", hz)
		check.That(t, hz <= 5_330_000 || hz >= 5_351_600 && hz <= 5_366_400 || hz >= 5_406_000, "%d Hz on 60 m", hz)
	}
}

// licensed is the page for somebody with this license of the USA.
func licensed(t testing.TB, license int, mhz float64, dial int) *Sweeps {
	t.Helper()
	s := newPage(t, mhz, dial)
	s.PutByte(More, license<<2)
	return s
}

// CW may be sent wherever the class may send at all.
func TestItKeepsToTheLicense(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		license, dial int
		ranges        [][2]float64
	}{{1, 21_060_000, [][2]float64{{21.025, 21.2}}}, {2, 14_060_000, [][2]float64{{14.025, 14.15}, {14.225, 14.35}}}, {4, 3_560_000, [][2]float64{{3.5, 4}}},
		{1, 28_060_000, [][2]float64{{28, 28.5}}}} {
		check.Each(t, fmt.Sprint(c.license, " ", c.dial), func(t *testing.T) {
			s := licensed(t, c.license, 1.01*float64(c.dial)/1e6, c.dial)
			page, places := last(s, sweepKey), map[int]bool{}
			for _, hop := range s.Main.Hops {
				places[hop.Hz] = true
				mhz := float64(hop.Hz) / 1e6
				check.That(t, slices.ContainsFunc(c.ranges, func(r [2]float64) bool { return r[0] < mhz && mhz < r[1] }), "it sends at %.4f MHz", mhz)
			}
			check.That(t, len(places) > 15 && len(s.Tuned) == 1, "%d places in %d sweeps", len(places), len(s.Tuned))
			if len(c.ranges) == 1 {
				return
			}
			before, behind := 0, 0
			for x := range page.curve() { // it has a gap
				check.That(t, x <= 72 || x >= 98, "the curve is at %d", x)
				before, behind = before+b2i(x < 60), behind+b2i(x > 110)
			}
			check.That(t, before > 0 && behind > 0, "one side of the curve is missing")
			for _, x := range page.bar() {
				check.That(t, x <= 72 || x >= 98, "the bar is at %d", x)
			}
		})
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Without a license it keeps to what the highest one of the country may use there: in the UK, in Germany, and in Japan nothing.
func Test60mAbroad(t *testing.T) {
	t.Parallel()
	const uk, germany, japan = 2, 3, 6
	for _, c := range []struct {
		country, license int
		sends            bool
	}{{uk, 0, true}, {uk, 2, false}, {germany, 0, true}, {japan, 0, false}} {
		check.Each(t, fmt.Sprint(c.country, " ", c.license), func(t *testing.T) {
			s := licensed(t, c.license, 5.36, 5_357_000)
			s.PutByte(CountryAt, Chosen|c.country, Chosen|c.country)
			last(s, sweepKey)
			var sent []int
			for _, hop := range s.Main.Hops {
				if hop.Hz > 5_250_000 && hop.Hz < 5_450_000 {
					sent = append(sent, hop.Hz)
				}
			}
			check.Equal(t, len(sent) > 0, c.sends, "it sends")
			check.That(t, c.country != germany || slices.Min(sent) > 5_351_500 && slices.Max(sent) < 5_366_500, "it sends outside of 5351.5 to 5366.5 kHz")
		})
	}
}

func TestABandThatTheLicenseDoesNotHave(t *testing.T) {
	t.Parallel()
	s := licensed(t, 1, 14.1, 14_060_000) // Technician
	pages := each(s, sweepKey, Key(KeyDial), sweepKey)
	check.Equal(t, pages[0].message(), "Not in your license.")
	check.Equal(t, pages[0].top().band, "20m")
	check.Equal(t, pages[2].top().band, "All bands")
	for name, one := range pages[2].tiles() {
		check.Equal(t, one.swr != "", slices.Contains([]string{"80", "40", "15", "10"}, name), "%s has a value", name)
	}
	check.Equal(t, len(s.Tuned), 4, "sweeps")
}

func TestAKeyEndsTheRound(t *testing.T) {
	t.Parallel()
	s := newPage(t, 24.2, 27_000_000)
	s.After = func() {
		if len(s.Tuned) == 3 && s.Busy() > 0 {
			s.Put(emu.Keys, KeyExit)
		} else {
			s.Put(emu.Keys, 0)
		}
	}
	tiles := last(s, sweepKey).tiles()
	check.Equal(t, len(s.Tuned), 3, "sweeps")
	for n, name := range names {
		check.Equal(t, tiles[name].swr != "", n < 3, "%s has a value", name)
	}
}

// TUNE would be the usual one then, with 5 W, and save its match.
func TestAnOlderMainUnitOrOneThatDoesNotHear(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(s *Sweeps){"no answer": func(s *Sweeps) { s.Silent = true }, "not the step": func(s *Sweeps) { s.DeafTo = AskStep },
		"not the last one": func(s *Sweeps) { s.DeafTo = AskArm }} {
		check.Each(t, name, func(t *testing.T) {
			s := newPage(t, 24.2, 28_060_000)
			change(s)
			s.After = func() { check.Equal(t, s.Word(Flags)&(FlagTuning|FlagPTT), 0, "it tunes") }
			check.Equal(t, last(s, sweepKey).message(), "No answer from the main")
			check.That(t, len(s.Tuned) == 0 && s.Ms > 100 && s.Freq() == 28_060_000, "%d sweeps, %d ms, %d Hz", len(s.Tuned), s.Ms, s.Freq())
		})
	}
}

func TestTheScopeNeverSeesTheNumbers(t *testing.T) {
	t.Parallel()
	s := newPage(t, 28.45, 28_060_000)
	s.Late = true
	last(s, sweepKey)
	check.Equal(t, s.Half(0x200056A8), 3)
}

func TestNoPowerComesOut(t *testing.T) {
	t.Parallel()
	s := newPage(t, 24.2, 28_060_000)
	s.Plug.NoSupply = true
	check.Equal(t, last(s, sweepKey).message(), "No power came out.")
}

func TestNothingIsSentWithoutSWEEP(t *testing.T) {
	t.Parallel()
	s := newPage(t, 24.2, 28_060_000)
	first := each(s, Key(KeyPrev), Key(KeyPrev), Key(KeyNext), ByKnob(3), ByKnob(-2), Key(0x88))[0]
	check.That(t, len(s.Tuned) == 0 && s.OnAir == 0, "it has sent")
	check.Equal(t, first.top(), heading{"12m", "", "--"}) // the dial is not in this band
	here := last(newPage(t, 24.2, 28_060_000), ByDial(0))
	check.Equal(t, here.top(), heading{"10m", "28.060", "--"})
	check.Equal(t, here.says(14, 48, 23, emu.Small), "SWEEP sends 2 W for 1 s")
	check.Equal(t, len(here.bar()), 0, "the bar")
}

// And how far it is, for a band alone. Among the tiles the one that it is at has a frame.
func TestItSaysThatItIsOnTheAir(t *testing.T) {
	t.Parallel()
	s := newPage(t, 28.45, 28_060_000)
	var far []int
	look := func() paper { return paper{emu.Reader{Picture: s.LCD, T: t}} }
	s.Before = func() {
		if s.Busy() == 0 {
			return
		}
		if len(far)%50 == 0 {
			check.Equal(t, look().top().swr, "TX")
			check.Equal(t, s.Byte(0x200071C7), 1, "it transmits")
		}
		far = append(far, look().isYellow(left, 98, right+1, 99))
	}
	page := last(s, sweepKey)
	check.Equal(t, page.top().swr, "1.2")
	check.That(t, far[0] <= 2 && far[len(far)-1] > 120 && far[len(far)-1] <= 152, "the bar goes from %d to %d", far[0], far[len(far)-1])
	for n := 1; n < len(far); n++ {
		check.Between(t, far[n]-far[n-1], 0, 2, "a step of the bar")
	}
	check.Equal(t, page.isYellow(0, 98, emu.WIDTH, 99), 0, "what is left of the bar")
	var seen []string
	n := 0
	s.Before = func() {
		if s.Busy() == 0 {
			return
		}
		if n++; n%25 != 1 {
			return
		}
		now := look()
		check.Equal(t, now.Picture[8][140], inRed, "TX")
		marked := now.marked(inYellow)
		check.Equal(t, len(marked), 1, "yellow frames")
		if len(seen) == 0 || seen[len(seen)-1] != marked[0] {
			seen = append(seen, marked[0])
		}
	}
	last(s, Key(KeyDial), sweepKey)
	check.Equal(t, seen, names)
}

// The usual screen, or CW Focus, is as if it had never been there. The waterfall begins anew, as after the system menu.
func TestNothingOfThePageIsLeft(t *testing.T) {
	t.Parallel()
	for name, acts := range map[string][]Act{"opened": nil, "one band": {sweepKey}, "all": {Key(KeyDial)}, "all, swept": {Key(KeyDial), sweepKey}} {
		for _, focus := range []int{0, 1} {
			check.Each(t, fmt.Sprint(name, focus), func(t *testing.T) {
				s := newPage(t, 28.45, 28_060_000)
				s.PutByte(CWView, focus)
				s.SetMode(0, CW)
				paint := func() *emu.Picture {
					s.Put(Redraw, 0x3FFF)
					s.Write(Waterfall, make([]byte, 15*320))
					s.Call(0x0800BCC0) // it only draws over what is there, and leaves gaps
					for range 40 {
						s.Spectrum(Flat(3))
					}
					return s.Look()
				}
				*s.LCD = emu.Picture{}
				before := paint()
				pages := each(s, acts...)
				if strings.HasPrefix(name, "all") {
					check.That(t, pages[0].reads(3, 1, "All bands", emu.Large), "it is another page")
				}
				check.That(t, *paint() == *before && *before != emu.Picture{}, "the screen is another one")
			})
		}
	}
}

func TestTheLineInTheMenu(t *testing.T) {
	t.Parallel()
	s := newPage(t, 28.45, 28_060_000)
	pictures := s.In("SWR Sweep", Key(KeyDial), sweepKey, exit)
	page := func(n int) paper { return paper{emu.Reader{Picture: pictures[n], T: t}} }
	check.Equal(t, []string{page(1).top().band, page(2).top().band, page(2).top().swr}, []string{"10m", "10m", "1.2"})
	check.That(t, *pictures[0] == *pictures[3], "the menu is another one afterwards")
}
