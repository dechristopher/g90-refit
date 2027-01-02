package screen

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Details of the usual screen: what the head draws for those who do not use CW Focus, and when the dial tunes again.

const (
	keyPOW     = 0x84
	keyKEY     = 0x82
	keyLock    = 0x81
	dialReturn = OurSaved + 88 + 36 // in bits 5 up
	drawMain   = 0x0800BCC0
	allSigns   = 0x3FFF // for Redraw
	windowLeft = 106    // of stock's small window
	windowTop  = 22
	windowEnd  = 51
)

func usual(t testing.TB, v FocusView) *Focus { t.Helper(); return NewUsual(t, v) }

func sendNow(f *Focus, frames int)    { f.T.Helper(); f.TX = true; f.Frames(frames) }
func receiveNow(f *Focus, frames int) { f.T.Helper(); f.TX = false; f.Frames(frames) }

// samePart compares two pictures from left, top to right, bottom.
func samePart(a, b *emu.Picture, left, top, right, bottom int) bool {
	for y := top; y < bottom; y++ {
		for x := left; x < right; x++ {
			if a[y][x] != b[y][x] {
				return false
			}
		}
	}
	return true
}

func sameWindow(a, b *emu.Picture) bool {
	return samePart(a, b, windowLeft, windowTop, emu.WIDTH, windowEnd)
}

// ---- TX ----

// txTile says whether it is there: all of it, or nothing.
func txTile(f *Focus) bool {
	f.T.Helper()
	const left, top, right, bottom = 41, 1, 59, 11
	if f.LCD.Blank(left, top, right, bottom) {
		return false
	}
	check.Equal(f.T, f.SaysOn(44, 2, 2, emu.Small, InWhite, InRed), "TX")
	check.That(f.T, Same(f.LCD[top][left], InRed) && len(f.LCD.Colors(left, top, right, bottom)) == 2, "the tile has other colors")
	return true
}

func TestTheTileIsThereAsLongAsItTransmits(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{})
	check.That(t, !txTile(f), "it is there before")
	before := f.Look()
	for range 2 {
		sendNow(f, 3)
		check.That(t, txTile(f), "it is not there")
		receiveNow(f, 6)
		check.That(t, !txTile(f) && samePart(f.LCD, before, 0, 0, emu.WIDTH, 12), "something is left")
	}
}

// allOn is everything that stock has a sign for: attenuator, noise blanker, tuner, compressor, squelch, VOX, and Digital NR.
func allOn(f *Focus) *emu.Picture {
	f.T.Helper()
	f.Flag(1<<3|1<<4|1<<5|1<<19|1<<18|1<<1|1, true)
	f.PutByte(Settings+0x59, f.Byte(Settings+0x59)|0x20)
	f.PutByte(Settings+0x2D, 3)
	f.PutByte(Settings+8, 2)
	f.Put(Redraw, f.Word(Redraw)|allSigns)
	f.Frames(3)
	return f.Look()
}

func TestItTakesThePlaceOfSquelchOnly(t *testing.T) {
	// That is about receiving. The others stay as they are, and it is back afterwards.
	t.Parallel()
	f := usual(t, FocusView{})
	before := allOn(f)
	for _, sign := range [][2]int{{2, 10}, {12, 20}, {22, 30}, {33, 39}, {41, 59}, {61, 80}, {83, 113}, {118, 125}, {129, 158}} {
		check.That(t, !before.Blank(sign[0], 0, sign[1], 12), "there is no sign from column %d on", sign[0])
	}
	check.That(t, before.Blank(39, 0, 41, 12) && before.Blank(59, 0, 61, 12), "there is no gap")
	sendNow(f, 3)
	now := f.Look()
	check.That(t, txTile(f) && samePart(now, before, 0, 0, 41, 12) && samePart(now, before, 59, 0, emu.WIDTH, 12), "other signs have changed")
	check.That(t, samePart(allOn(f), now, 0, 0, emu.WIDTH, 12), "stock paints over it") // a button does that, or the menu
	receiveNow(f, 6)
	check.That(t, samePart(f.LCD, before, 0, 0, emu.WIDTH, 12), "the signs are not back")
}

func TestSquelchIsAsInStock(t *testing.T) {
	t.Parallel()
	const bitmap = 0x08020E84
	f := usual(t, FocusView{})
	sign := allOn(f)
	check.Equal(t, [2]int{f.Half(bitmap), f.Half(bitmap + 2)}, [2]int{18, 8})
	bits := f.Read(f.Word(bitmap+8), 8*3)
	for y := range 8 {
		for x := range 18 {
			check.Equal(t, sign[2+y][41+x] != 0, bits[3*y+x/8]>>(7-x%8)&1 != 0, "%d, %d", x, y)
		}
	}
	f.PutByte(Settings+0x2D, 0)
	f.Put(Redraw, f.Word(Redraw)|allSigns)
	f.Frame()
	check.That(t, f.LCD.Blank(41, 0, 59, 12), "it does not go")
}

func TestItComesBackWithTheScreen(t *testing.T) {
	// A menu or a page of stock has been in front of it. And whatever is in the memory after power-on.
	t.Parallel()
	for _, sends := range []bool{true, false} {
		f := usual(t, FocusView{})
		f.TX = sends
		f.Frames(2)
		for _, junk := range []int{0, 1, 255} {
			f.PutByte(0x200098BA, junk)
			f.Call(drawMain)
			f.Frame()
			check.Equal(t, txTile(f), sends)
		}
	}
}

func TestCWFocusHasNone(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	sendNow(f, 3)
	check.That(t, !Same(f.LCD[1][41], InRed), "it is there")
}

// ---- the small windows ----

type smallWindow struct {
	name, value, size string
	ink               int // InGreen, InAmber or InRed
	mark              int // of the bar, or -1
}

// windowOf reads it. The value is without its spaces.
func windowOf(f *Focus) smallWindow {
	f.T.Helper()
	const end = windowLeft + 52
	r, p := emu.Reader{Picture: f.LCD, T: f.T}, f.LCD
	check.That(f.T, p.Blank(end, windowTop, emu.WIDTH, windowEnd), "it touches the edge")
	name, ok := r.Title(windowLeft, end, windowTop+1)
	value, size, ok2 := r.Value(windowLeft, end, windowTop+9)
	for x := windowLeft; x < end-18 && !ok2; x++ { // a small word in front of a number: MAX 5W
		word, err := r.TryText(x, windowTop+14, 3, emu.Small)
		if value, size, ok2 = r.Value(x+18, end, windowTop+9); ok2 {
			ok2 = err == nil && slices.Equal(word.Inks, value.Inks) && p.Blank(windowLeft, windowTop+9, x, windowTop+23)
			value.Text = word.Text + value.Text
		}
	}
	check.That(f.T, ok && ok2, "it says %q and %q", name.Text, value.Text)
	out := smallWindow{name.Text, strings.ReplaceAll(value.Text, " ", ""), size, -1, -1}
	for _, ink := range []int{InGreen, InAmber, InRed} {
		if Same(name.Inks[0], ink) && Same(value.Inks[0], ink) {
			out.ink = ink
		}
	}
	check.That(f.T, out.ink >= 0, "it has the colors %x and %x", name.Inks, value.Inks)
	for x := range 52 {
		if out.mark < 0 && Same(p[windowTop+25][windowLeft+x], InWhite) {
			out.mark = x - 8
		}
	}
	return out
}

// windowNames has the names of the functions of a knob.
var windowNames = map[int]string{1: "SQL", 2: "POWER", 3: "SPEED", 4: "SPAN", 5: "RF GAIN", 8: "RIT", 9: "XIT", 12: "CW TONE", 13: "CW VOLUME"}

func TestTheValueIsLargeAndTheBarShowsWhereItIs(t *testing.T) {
	t.Parallel()
	for n, name := range windowNames {
		check.Each(t, name, func(t *testing.T) {
			f := usual(t, FocusView{Filter: n})
			icon := f.Look()
			f.Filter(2)
			f.Frame()
			seen, value := windowOf(f), strings.ReplaceAll(f.Popup(), " ", "")
			if n == OnTone { // stock has the number alone
				value += "Hz"
			}
			check.Equal(t, []string{seen.name, seen.value, seen.size}, []string{name, value, "large"})
			check.That(t, seen.mark >= 0 && seen.ink == InGreen, "it is %+v", seen)
			f.Filter(9)
			f.Frame()
			check.That(t, windowOf(f).mark > seen.mark, "the mark does not move")
			f.Idle(35 * 500)
			check.That(t, sameWindow(f.LCD, icon), "the filter icon is not back")
		})
	}
}

func TestAWindowWithoutANumberHasNoBar(t *testing.T) {
	// Also right after something that had one.
	t.Parallel()
	f := usual(t, FocusView{Filter: 2})
	f.Filter(3)
	f.Volume(2)
	f.Frame()
	f.Hold(KeyAB)
	f.Frame()
	check.Equal(t, windowOf(f), smallWindow{"BREAK-IN", "OFF", "large", InGreen, -1})
	f.Press(KeyNB)
	f.Frame()
	check.Equal(t, windowOf(f), smallWindow{"NB", "OFF", "large", InGreen, -1})
}

func TestTheSWROfTheTunerIsLarge(t *testing.T) {
	// With a small word in front.
	t.Parallel()
	f := usual(t, FocusView{})
	f.Write(0x2000B000, []byte("MATCHED\x00"))
	f.Write(0x2000B010, []byte("SWR 1.2\x00"))
	f.Call(0x08009A54, 0x20000224, 0x2000B000, 0x2000B010)
	check.Equal(t, windowOf(f), smallWindow{"MATCHED", "SWR1.2", "large", InGreen, -1})
	for _, empty := range [][4]int{{0, 9, 28, 14}, {0, 23, 54, 29}, {52, 0, 54, 29}, {24, 9, 28, 29}} {
		check.That(t, f.LCD.Blank(windowLeft+empty[0], windowTop+empty[1], windowLeft+empty[2], windowTop+empty[3]), "something is at %v", empty)
	}
}

func TestNothingAroundTheWindowChanges(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{})
	before := f.Look()
	f.Press(keyPOW)
	f.Frame()
	for y := range ScopeTop {
		for x := range emu.WIDTH {
			inside := y >= windowTop && y < windowEnd && x >= windowLeft
			tuned := y >= 12 && y < 38 && x >= 86 && x < 97 // that digit has no box while the dial is for the power
			check.That(t, inside || tuned || f.LCD[y][x] == before[y][x], "%d, %d has changed", x, y)
		}
	}
	check.That(t, !sameWindow(f.LCD, before), "there is no window")
}

// ---- the filter's label ----

func TestTheLabelIsMarkedWhileTheKnobIsForIt(t *testing.T) {
	t.Parallel()
	for kind, letter := range map[FilterKind]string{StockFilters: "B", Simple: "W", EdgeFilters: "L"} {
		check.Each(t, letter, func(t *testing.T) {
			f := usual(t, FocusView{Filters: kind})
			icon := f.Look()
			f.Press(KeyFilter)
			f.Frame()
			said := strings.TrimPrefix(f.Popup(), "> ")
			check.That(t, regexp.MustCompile(letter+`\d+`).MatchString(said), "the label is %q", said)
			x := windowLeft + (54-6*len(said))/2
			check.Equal(t, f.SaysOn(x, windowTop+2, len(said), emu.Small, InBlack, InBlue), said)
			end := x + 6*len(said) + 1
			for _, edge := range [][4]int{{x - 2, 1, end, 2}, {x - 2, 9, end, 10}, {x - 2, 1, x - 1, 10}} {
				check.That(t, AllSame(f.LCD, edge[0], windowTop+edge[1], edge[2], windowTop+edge[3], InBlue), "the box has an edge at %v", edge)
			}
			check.That(t, f.LCD.Blank(windowLeft, windowTop, x-2, windowTop+11), "something is on the left of it")
			check.That(t, kind == StockFilters || samePart(f.LCD, icon, windowLeft, windowTop+11, emu.WIDTH, windowEnd), "the icon has changed, too")
			f.Hold(KeyFilter)
			f.Frame()
			check.That(t, sameWindow(f.LCD, icon), "the icon is not back")
		})
	}
}

// ---- the numbers on the scope ----

// onScope is a line of text there that ends 2 columns before the edge, in this color.
func onScope(f *Focus, row, ink int) string {
	f.T.Helper()
	r, said := emu.Reader{Picture: OnlyInk(f.LCD, ink), T: f.T}, ""
	for y := range r.Picture {
		if y < ScopeTop+row || y >= ScopeTop+row+7 {
			clear(r.Picture[y][:])
		}
	}
	for n := 1; n < 13; n++ {
		c, err := r.TryCell(158-6*n, ScopeTop+row, emu.Small)
		if err != nil {
			break
		}
		said = string(rune(c.Letter)) + said
	}
	return strings.TrimSpace(said)
}

func TestTheSignalHasNoZerosInFront(t *testing.T) {
	t.Parallel()
	for _, dbm := range []int{-80, -121, -23, -9} {
		f := usual(t, FocusView{})
		f.Levels, f.Signal = Flat(0), dbm+256
		f.Frames(4)
		check.Equal(t, onScope(f, 1, InGreen), fmt.Sprint(dbm, " dBm"))
	}
}

func TestThePowerAndTheALC(t *testing.T) {
	t.Parallel()
	for power, want := range map[int]struct {
		said         string
		alc, percent int
	}{100: {"10.0 W", 0, 0}, 4: {"0.4 W", 64, 25}, 9: {"1.0 W", 255, 100}, 195: {"19.5 W", 8, 3}} {
		f := usual(t, FocusView{})
		f.Levels, f.Power, f.ALC = Flat(0), power, want.alc
		sendNow(f, 4)
		check.Equal(t, onScope(f, 1, InGreen), want.said)
		check.Equal(t, onScope(f, 9, InGreen), fmt.Sprint("ALC ", want.percent))
	}
}

func TestRITAndXITHaveTheColorsOfTheirLines(t *testing.T) {
	// In words, one below the other, and what is 0 is not there.
	t.Parallel()
	for _, want := range []struct {
		rit, xit     int
		first, below string
	}{{0, 0, "", ""}, {120, 0, "RIT +120", ""}, {0, -50, "", "XIT -50"}, {5, 0, "RIT +5", ""}, {-500, 490, "RIT -500", "XIT +490"},
		{30, -5, "RIT +30", "XIT -5"}, {250, 250, "RIT +250", "XIT +250"}} {
		check.Each(t, fmt.Sprint(want.rit, want.xit), func(t *testing.T) {
			f := usual(t, FocusView{RIT: want.rit, XIT: want.xit})
			f.Levels = Flat(0)
			f.Frames(3)
			xitRow := 17
			if want.rit == 0 { // it moves up
				xitRow = 9
			}
			check.Equal(t, onScope(f, 9, InBlue), want.first)
			check.Equal(t, onScope(f, xitRow, InAmber), want.below)
			for y := ScopeTop + 8; y < ScopeTop+26; y++ { // and nothing else
				for x := 100; x < emu.WIDTH; x++ {
					c, row := f.LCD[y][x], y-ScopeTop
					blue := want.rit != 0 && row >= 9 && row < 17
					amber := want.xit != 0 && row >= xitRow && row < xitRow+8
					check.That(t, (blue || !Same(c, InBlue)) && (amber || !Same(c, InAmber)), "%x is at %d, %d", c, x, row)
				}
			}
		})
	}
}

// The shift and the tone for a repeater are below RIT and XIT, and stay there while it transmits.
func TestTheSignOfARepeater(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		fm, hz, mode, rit, xit, row int
		said                        string
	}{{13 | 0x80, 29_640_000, FM, 0, 0, 9, "-100k T100.0"}, {50 | 0x80 | 0x40, 29_700_000, FM, -500, 0, 17, "-100k T254.1"},
		{0x80, 29_640_000, FM, 10, -10, 25, "-100k"}, {1, 29_640_000, FM, 0, 0, 9, "T67.0"}, {13 | 0x80, 29_600_000, FM, 0, 0, 9, "T100.0"},
		{0x40, 29_640_000, FM, 0, 0, 9, ""}, {0xFFFF, 29_640_000, FM, 0, 0, 9, ""}, {13 | 0x80, 29_640_000, USB, 0, 0, 9, ""}, {13 | 0x80, 28_400_000, FM, 0, 0, 9, ""}} {
		check.Each(t, c, func(t *testing.T) {
			f := usual(t, FocusView{RIT: c.rit, XIT: c.xit})
			f.Version, f.Levels, f.Power = Version(), Flat(0), 100
			f.PutHalf(OurSaved+84, c.fm)
			vfo := Settings + 16*(f.Byte(Settings+0x36)&1)
			f.Put(vfo+AtFreq, c.hz)
			f.PutByte(vfo+AtMode, c.mode)
			f.Frames(3)
			check.Equal(t, onScope(f, c.row, InAmber), c.said)
			sendNow(f, 4)
			check.Equal(t, onScope(f, 17, InAmber), c.said, "while it transmits")
			check.Equal(t, onScope(f, 1, InGreen), "10.0 W")
		})
	}
}

// NFM has 2.5 kHz of deviation. With 5 kHz it is called FM, and only as long as the radio would send that.
func TestWideFMIsNotCalledNFM(t *testing.T) {
	t.Parallel()
	const narrow, wide = 13 | 0x80, 13 | 0x80 | 0x40
	f := usual(t, FocusView{})
	f.Version, f.Levels = Version(), Flat(0)
	vfo := Settings + 16*(f.Byte(Settings+0x36)&1)
	for _, c := range []struct {
		what         string
		fm, hz, mode int
		named        string
	}{{"narrow", narrow, 29_640_000, FM, "NFM"}, {"wide", wide, 29_640_000, FM, "FM"}, {"narrow again", narrow, 29_640_000, FM, "NFM"},
		{"wide", wide, 29_000_000, FM, "FM"}, {"the dial goes below 29 MHz", wide, 28_999_990, FM, "NFM"}, {"and back", wide, 29_000_000, FM, "FM"},
		{"another mode", wide, 29_000_000, AM, "AM"}, {"FM again", wide, 29_000_000, FM, "FM"}, {"never saved", 0xFFFF, 29_640_000, FM, "NFM"}} {
		f.PutHalf(OurSaved+84, c.fm)
		f.Put(vfo+AtFreq, c.hz)
		f.PutByte(vfo+AtMode, c.mode)
		f.Frames(3)
		check.Equal(t, modeShown(f), c.named, c.what)
	}
	sendNow(f, 4)
	check.Equal(t, modeShown(f), "NFM", "while it transmits")
	f.PutHalf(OurSaved+84, wide)
	f.Frames(3)
	check.Equal(t, modeShown(f), "FM", "while it transmits")
	f.Version = 0x201 << 16 // the main unit knows nothing about it
	f.Frames(3)
	check.Equal(t, modeShown(f), "NFM", "with an older main unit")
}

func modeShown(f *Focus) string {
	f.T.Helper()
	r, said := emu.Reader{Picture: f.LCD, T: f.T}, ""
	for n := range 3 {
		c, err := r.TryCell(2+6*n, 14, emu.Small)
		check.That(f.T, err == nil, "letter %d: %v", n, err)
		said += string(rune(c.Letter))
	}
	return strings.TrimSpace(said)
}

func TestAStrongSignalDoesNotRunIntoTheNumbers(t *testing.T) {
	// Each letter has black around it, whatever is behind.
	t.Parallel()
	f := usual(t, FocusView{RIT: 120})
	f.Levels = Flat(36)
	f.Frames(8)
	lit := func(x, y int) bool { return Same(f.LCD[y][x], InBlue) }
	count := 0
	for y := ScopeTop + 10; y < ScopeTop+16; y++ {
		for x := 90; x < emu.WIDTH; x++ {
			if !lit(x, y) {
				continue
			}
			count++
			for _, d := range [][2]int{{0, 1}, {0, -1}, {1, 0}, {-1, 0}} {
				check.That(t, lit(x+d[1], y+d[0]) || f.LCD[y+d[0]][x+d[1]] == 0, "%d, %d has no edge", x, y)
			}
		}
	}
	check.That(t, count > 20, "there is no number")
}

// ---- the frequency and the voltage ----

func TestTheTunedDigitHasItsBoxOnlyWhileTheDialTunes(t *testing.T) {
	t.Parallel()
	const l, r, up, down = 23, 97, 12, 37 // where the frequency is
	for name, act := range map[string]func(f *Focus){"power": func(f *Focus) { f.Press(KeyPOW) }, "speed": func(f *Focus) { f.Press(keyKEY) },
		"RIT": func(f *Focus) { f.Hold(KeyDial) }, "volume": func(f *Focus) { f.Volume(3) }} {
		check.Each(t, name, func(t *testing.T) {
			f := usual(t, FocusView{})
			f.Frames(2)
			with := f.Look()
			act(f)
			f.Frames(2)
			without := f.Look()
			left, right, top, bottom := emu.WIDTH, 0, emu.HEIGHT, 0
			for y := up; y < down; y++ {
				for x := l; x < r; x++ {
					if with[y][x] != without[y][x] {
						left, right, top, bottom = min(left, x), max(right, x), min(top, y), max(bottom, y)
					}
				}
			}
			if name == "volume" { // that is not the dial's
				check.That(t, right == 0, "the box is gone")
				return
			}
			check.That(t, right-left > 4 && right-left < 10 && bottom-top > 20, "from %d, %d to %d, %d is something else", left, top, right, bottom)
			check.That(t, with[top][left] == emu.White && without[top][left] == emu.Black, "there is another box")
			check.Equal(t, without.Colors(l, up, r, down), []uint16{emu.Black, emu.White})
			waits(f, 16, false) // the dial tunes again
			check.That(t, samePart(f.LCD, with, l, up, r, down), "the box has not come back")
		})
	}
}

func TestTheZeroInFrontIsGray(t *testing.T) {
	// In the same place and of the same shape as the others.
	t.Parallel()
	const left, top, bottom, grayZero = 24, 13, 37, 0x630C
	for hz, gray := range map[int]bool{7_030_000: true, 1_810_120: true, 9_999_990: true, 10_000_000: false, 14_061_500: false} {
		for _, view := range []int{FocusOff, FocusOn} {
			check.Each(t, fmt.Sprint(hz, view), func(t *testing.T) {
				see := func(hz int) *emu.Picture {
					f := NewFocus(t, FocusView{View: view, NoDecoder: true, Freq: hz})
					f.Frames(2)
					return f.Look()
				}
				p, white := see(hz), see(7_030_000)
				ink := uint16(emu.White)
				if gray {
					ink = grayZero
					for y := top; y < bottom; y++ {
						for x := range 6 {
							check.Equal(t, p[y][left+x] != 0, white[y][48+x] != 0, "%d, %d", x, y)
						}
					}
				}
				check.Equal(t, p.Colors(left, top, left+6, bottom), []uint16{0, ink})
				check.Equal(t, p.Colors(left+6, top, 96, bottom), []uint16{0, emu.White})
			})
		}
	}
}

func TestTheVoltageKeepsAwayFromTheEdgeAndFromTheSignBesideIt(t *testing.T) {
	// Whatever has been there before. The sign for noise reduction and Auto Notch at once ends at column 128.
	t.Parallel()
	f := usual(t, FocusView{Mode: USB})
	for _, tenths := range []int{132, 98, 100, 99, 138} {
		f.Volts = tenths
		f.Frames(2)
		check.Equal(t, f.Says(129, 2, 5, emu.Small, AnyInk), fmt.Sprintf("%4.1fV", float64(tenths)/10))
		check.That(t, f.LCD.Blank(158, 0, emu.WIDTH, 12) && f.LCD.Blank(129, 0, 130, 12), "it touches something")
	}
}

// ---- Dial Returns ----

// waits lets so many seconds pass, while it transmits or not.
func waits(f *Focus, seconds int, sends bool) { f.T.Helper(); f.TX = sends; f.Idle(1000 * seconds) }

func setDialReturn(d *Desk, choice int) { d.PutByte(dialReturn, d.Byte(dialReturn)&31|choice<<5) }

func TestTheDialTunesAgainAfter(t *testing.T) {
	t.Parallel()
	for choice, seconds := range []int{3, 5, 10, 15} {
		for _, view := range []int{FocusOff, FocusOn} {
			check.Each(t, fmt.Sprint(seconds, view), func(t *testing.T) {
				f := NewFocus(t, FocusView{View: view, NoDecoder: true})
				setDialReturn(f.Desk, (choice+1)%4)
				f.Press(keyPOW)
				for range 2 { // each click begins it anew
					f.Tune(1)
					waits(f, seconds-1, false)
				}
				check.Equal(t, f.Word(PopupOf), 1)
				waits(f, 2, false)
				hz := f.Freq()
				f.Tune(1)
				check.That(t, f.Word(PopupOf) == 0 && f.Freq() != hz, "it does not tune")
				check.Equal(t, f.Byte(Settings+AtPower), 3)
			})
		}
	}
}

func TestItTunesAgainAfterAnOver(t *testing.T) {
	// 3 s into it, unless it is turned: whoever turns the dial while sending wants to see what the power or the speed does.
	t.Parallel()
	for _, key := range []int{keyPOW, keyKEY, keyLock, KeyNB} {
		f := usual(t, FocusView{})
		if key == keyLock {
			f.Press(KeyFunc)
		}
		f.Press(key)
		waits(f, 2, true)
		check.That(t, f.Word(PopupOf) != 0, "%#x: too early", key)
		f.Tune(1)
		waits(f, 2, true)
		check.That(t, f.Word(PopupOf) != 0, "%#x: too early after a click", key)
		waits(f, 2, true)
		check.Equal(t, f.Word(PopupOf), 0)
	}
}

func TestWhatIsSetByEarHasItsTime(t *testing.T) {
	t.Parallel()
	for number, open := range map[int]func(f *Focus){3: func(f *Focus) { f.Hold(KeyDial) },
		13: func(f *Focus) { f.Press(KeyFunc); f.Hold(KeyDial) }, 14: func(f *Focus) { f.Hold(KeyNB) }} {
		f := usual(t, FocusView{})
		setDialReturn(f.Desk, 1)
		open(f)
		waits(f, 5, true)
		waits(f, 8, false)
		check.Equal(t, f.Word(PopupOf), number)
		waits(f, 3, false)
		check.Equal(t, f.Word(PopupOf), 0)
	}
}

func TestDialReturnsInTheMenu(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	check.Equal(t, Values(t, d.In("Dial Returns", ByKnob(-3), ByKnob(1), ByKnob(1), ByKnob(5))), []string{"15 s", "3 s", "5 s", "10 s", "15 s"})
	d.Set("Dial Returns", -2)
	d.Call(0x0800FF44)
	PowerOn(d.Head)
	check.Equal(t, d.Value("Dial Returns"), "5 s")
	for _, junk := range []int{0, 4, 5, 6, 7} { // never saved is stock's
		setDialReturn(d, junk)
		check.Equal(t, d.Value("Dial Returns"), "15 s")
	}
}

// ---- De-FUNC ----

const (
	funcKey   = 0x0800B110 // stock's: 1 toggles it, 0 only shows its light
	funcAfter = Latest     // the lowest three bits
)

// setFuncOff has it go off after this choice of 0, 3, 5, 10 and 30 s.
func setFuncOff(d *Desk, choice int) { d.PutByte(funcAfter, d.Byte(funcAfter)&^7|choice) }

// lightOfFunc counts how often stock's function turns the light on and off from now on.
func lightOfFunc(f *Focus) (toggled *int) {
	toggled = new(int)
	f.On(funcKey, func() {
		if f.Reg(emu.R0) == 1 {
			*toggled++
		}
	})
	return toggled
}

// quiet lets so many ms pass by the clock that FUNC goes by: with a frame twice a second, which takes a moment, too.
func quiet(f *Focus, ms int) {
	f.T.Helper()
	for range ms / 500 {
		f.Rest(415)
		f.Frame()
	}
}

func TestFUNCGoesOffByItself(t *testing.T) {
	t.Parallel()
	for choice, seconds := range []int{0, 3, 5, 10, 30, 5, 5, 5} { // what was never saved, or cannot be, is 5 s
		check.Each(t, choice, func(t *testing.T) {
			f := usual(t, FocusView{})
			setFuncOff(f.Desk, choice)
			for range 2 {
				toggled := lightOfFunc(f)
				f.Press(KeyFunc)
				check.Equal(t, []int{f.Byte(FuncIsOn), *toggled}, []int{1, 1})
				if seconds == 0 { // as in stock
					quiet(f, 60_000)
					check.Equal(t, f.Byte(FuncIsOn), 1)
					f.Press(KeyFunc)
					check.Equal(t, f.Byte(FuncIsOn), 0)
					continue
				}
				quiet(f, 1000*seconds-500)
				check.Equal(t, f.Byte(FuncIsOn), 1, "too early")
				quiet(f, 1000)
				check.Equal(t, []int{f.Byte(FuncIsOn), *toggled}, []int{0, 2}, "too late, or its light is still on")
				quiet(f, 1000*seconds+1000)
				check.Equal(t, []int{f.Byte(FuncIsOn), *toggled}, []int{0, 2}, "it comes back")
				f.Press(KeyFunc) // and it is still a key as before
				f.Press(KeyFunc)
				check.Equal(t, f.Byte(FuncIsOn), 0)
			}
		})
	}
}

func TestWhatKeepsFUNCOn(t *testing.T) {
	// A key that is down, and whatever the dial is setting. Turning the dial to tune does not.
	t.Parallel()
	f := usual(t, FocusView{})
	setFuncOff(f.Desk, 1)
	f.Press(KeyFunc)
	quiet(f, 2500)
	f.Put(emu.Keys, KeyDial)
	quiet(f, 1500) // for longer than FUNC has left. After FUNC it is XIT, without it RIT
	f.Put(emu.Keys, 0)
	f.Passes(3)
	check.Equal(t, f.Word(PopupOf), 13)

	f = usual(t, FocusView{})
	setFuncOff(f.Desk, 1)
	f.Press(KeyFunc)
	f.Press(keyLock) // the span, and with the next press the averaging
	check.Equal(t, []int{f.Word(PopupOf), f.Byte(FuncIsOn)}, []int{OnSpan, 1})
	waits(f, 12, false)
	check.Equal(t, f.Byte(FuncIsOn), 1)
	f.Press(keyLock)
	waits(f, 12, false)
	check.Equal(t, []int{f.Word(PopupOf), f.Byte(FuncIsOn)}, []int{OnSpan, 1}, "it was only LOCK the second time") // else the window would be gone
	waits(f, 4, false)
	check.Equal(t, []int{f.Word(PopupOf), f.Byte(FuncIsOn)}, []int{0, 1}) // from here on it counts
	quiet(f, 3000)
	check.Equal(t, f.Byte(FuncIsOn), 0)

	f = usual(t, FocusView{})
	setFuncOff(f.Desk, 1)
	f.Press(KeyFunc)
	for range 4 {
		quiet(f, 1000)
		f.Tune(1)
	}
	check.Equal(t, f.Byte(FuncIsOn), 0)
}

// winking is the light of FUNC, at the pin that it hangs on, and the clock: how long it has been on and off by turns.
type winking struct {
	*Focus
	ms    float64 // since the last change
	lit   bool
	Times []float64 // on, off, on, and so on, from the first change
}

const (
	lightOff = 0x40010C10 // and the word behind it is on
	lightPin = 1 << 10
	onePass  = 0x0800D2B8 // of the main loop
)

func newWinking(t *testing.T, v FocusView) *winking {
	t.Helper()
	l := &winking{Focus: usual(t, v)}
	l.OnWrite(lightOff, lightOff+7, func(at, _, bits int) {
		if on := at != lightOff; bits == lightPin && on != l.lit {
			l.Times, l.lit, l.ms = append(l.Times, l.ms), on, 0
		}
	})
	return l
}

// tick is one of the timer.
func (l *winking) tick() {
	l.T.Helper()
	l.Now++
	l.Put(HalfMs, l.Now)
	l.ms += 0.5
	l.Call("func_light")
}

// passes lets so many ms go by, with the timer twice in each of them, and the main loop only once in so many.
func (l *winking) passes(ms, busy int) {
	l.T.Helper()
	for n := range 2 * ms {
		l.tick()
		if n%(2*busy) == 0 {
			l.Call(onePass)
		}
	}
}

func TestTheLightOfFUNCWinks(t *testing.T) {
	// Twice a second, 470 ms on and 30 ms off, for as long as it waits for a key. The main loop can be busy with a picture for longer than that, and the
	// winks stay even. The last dark goes over into the light being off, also when the main loop is late to turn FUNC off.
	t.Parallel()
	for choice, winks := range []int{28, 5, 9, 19, 59} { // those that end. Off: never, so they are those of 14.2 s
		for _, busy := range []int{1, 49} {
			check.Each(t, fmt.Sprint(choice, busy), func(t *testing.T) {
				l := newWinking(t, FocusView{})
				setFuncOff(l.Desk, choice)
				l.passes(3000, busy)
				check.Equal(t, len(l.Times), 0, "it winks without FUNC")
				for range 2 {
					l.Press(KeyFunc)
					check.That(t, l.lit, "it is off")
					l.Times = nil
					l.passes([]int{14_200, 4000, 6000, 11_000, 31_000}[choice], busy)
					if choice == 0 {
						l.Press(KeyFunc)
					}
					check.That(t, !l.lit && l.Byte(FuncIsOn) == 0, "it is still on")
					check.Equal(t, len(l.Times), 2*winks+1)
					for i, ms := range l.Times[:2*winks] {
						if i == 0 { // from the pass that has seen the key go up
							check.Between(t, ms, 430, 470+float64(busy))
						} else {
							check.Equal(t, ms, []float64{470, 30}[i%2])
						}
					}
				}
			})
		}
	}
}

func TestTheLightOfFUNCIsSteadyWhileSomethingIsOpen(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]int{"MIC GAIN": keyPOW, "VOX": KeyVolume, "SPAN": keyLock} {
		check.Each(t, name, func(t *testing.T) {
			l := newWinking(t, FocusView{})
			l.Press(KeyFunc)
			l.passes(1500, 20)
			l.Press(key)
			check.That(t, l.lit && l.Word(PopupOf) != 0, "nothing is open")
			l.Times = nil
			l.passes(5000, 20)
			check.Equal(t, len(l.Times), 0, "it winks")
			l.Put(PopupOf, 0) // it closes, and FUNC still waits for a key
			for l.passes(1, 1); l.lit && l.ms < 7000; l.passes(1, 1) {
			}
			check.That(t, !l.lit, "it does not wink")
			check.Between(t, l.Times[0]-5000, 0, 970) // the time that is left of the window, and 470 ms
		})
	}
}

func TestTheLightOfFUNCIsSteadyWithoutTheWink(t *testing.T) {
	// FUNC Wink is Off. FUNC still goes off by itself, and its light with it. Turned on again, it winks at once.
	t.Parallel()
	l := newWinking(t, FocusView{})
	d := l.Byte(Latest + 3)
	l.PutByte(Latest+3, d&^(1<<6))
	l.Press(KeyFunc)
	l.Times = nil
	l.passes(4900, 20)
	check.Equal(t, len(l.Times), 0, "it winks")
	check.That(t, l.lit, "it is dark")
	l.passes(200, 20)
	check.That(t, !l.lit && l.Byte(FuncIsOn) == 0, "it stays on")
	check.Equal(t, len(l.Times), 1)
	l.PutByte(Latest+3, d)
	l.Press(KeyFunc)
	l.Times = nil
	l.passes(700, 20)
	check.Equal(t, len(l.Times), 2, "it does not wink")
}

func TestTheLightOfFUNCIsSteadyOnAPage(t *testing.T) {
	// A page has a loop of its own, and the timer goes on. Whenever it opens: a wink that is about to begin is over in time, and no other follows.
	t.Parallel()
	for before, most := range map[int]float64{100: 0, 320: 0, 420: 30, 480: 30} {
		l := newWinking(t, FocusView{})
		l.Press(KeyFunc)
		l.Times = nil
		l.passes(before, 1)
		for range 2 * 5000 {
			l.tick()
		}
		dark := 0.0
		for i, ms := range l.Times {
			dark += ms * float64(i%2)
		}
		check.That(t, l.lit && dark <= most, "it winks on a page that opens after %d ms: %v", before, l.Times)
	}
}

func TestBehindTheLightOfFUNCTheTimerGoesOnAsInStock(t *testing.T) {
	t.Parallel()
	l := newWinking(t, FocusView{})
	times := 0
	l.On(0x08012C2C, func() { times++ }) // it is called in the place of this one
	l.passes(10, 5)
	l.Press(KeyFunc)
	l.passes(10, 5)
	check.Equal(t, times, 40)
}

func TestAKeyBringsTheLightOfFUNCBack(t *testing.T) {
	// Nobody sees an old wink when a page opens, which has a loop of its own: a key that goes down in the dark ends it.
	t.Parallel()
	l := newWinking(t, FocusView{})
	l.Press(KeyFunc)
	for l.passes(1, 1); l.lit; l.passes(1, 1) {
		check.That(t, l.ms < 520, "it does not wink")
	}
	l.Put(emu.Keys, KeyVM)
	l.passes(2, 1)
	check.That(t, l.lit, "it is dark")
	l.Times = nil
	l.passes(900, 1)
	check.Equal(t, len(l.Times), 0)
}

func TestDeFUNCInTheMenu(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	check.Equal(t, Values(t, d.In("De-FUNC", ByKnob(-9), ByKnob(1), ByKnob(1), ByKnob(1), ByKnob(5))), []string{"5 s", "Off", "3 s", "5 s", "10 s", "30 s"})
	d.Set("De-FUNC", -9)
	d.PutByte(funcAfter, 0xFF)
	PowerOn(d.Head)
	check.Equal(t, d.Value("De-FUNC"), "Off")
}

func TestFUNCWinkInTheMenu(t *testing.T) {
	// On, also in a radio that has never saved it, and it stays Off without power.
	t.Parallel()
	d := NewSaved(t)
	check.Equal(t, Values(t, d.In("FUNC Wink", ByKnob(-1), ByKnob(1), ByKnob(1))), []string{"On", "Off", "On", "On"})
	d.Set("FUNC Wink", -1)
	d.PutByte(Latest+3, 0xFF)
	PowerOn(d.Head)
	check.Equal(t, []string{d.Value("FUNC Wink"), d.Value("De-FUNC")}, []string{"Off", "5 s"})
}

// ---- the SWR as a number, above its bar ----

const swrLeft, swrTop, swrRight, swrBottom = 114, 53, 159, 60

// swrSays is the word, and the number if there is one.
func swrSays(f *Focus) string {
	f.T.Helper()
	r, p := emu.Reader{Picture: f.LCD, T: f.T}, f.LCD
	for _, at := range [][2]int{{120, 7}, {122, 6}, {128, 3}} {
		if x, end := at[0], at[0]+4*at[1]; p.Blank(swrLeft, swrTop, x, swrTop+6) && p.Blank(end, swrTop, swrRight, swrTop+6) {
			if text, err := r.TryText(x, swrTop, at[1], emu.Tiny); err == nil {
				return strings.TrimSpace(text.Text)
			}
		}
	}
	return "nothing that can be read"
}

func sendWith(f *Focus, swr float64) {
	f.T.Helper()
	f.Power, f.SWR = 50, int((swr-1)*14.66+0.5)
	sendNow(f, 2)
}

func TestTheNumberOfTheSWR(t *testing.T) {
	t.Parallel()
	for swr, number := range map[float64]string{1: "1.0", 1.5: "1.5", 2: "2.0", 2.3: "2.3", 3.9: "3.9", 4: ">4"} {
		f := usual(t, FocusView{Freq: 14_060_000})
		check.Equal(t, swrSays(f), "SWR")
		sendWith(f, swr)
		check.Equal(t, swrSays(f), "SWR "+number)
	}
}

func TestTheSWRStaysForTwoSeconds(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{Freq: 14_060_000})
	sendWith(f, 1.7)
	for range 2*1000/85 - 2 {
		receiveNow(f, 1)
		check.Equal(t, swrSays(f), "SWR 1.7")
	}
	f.Frames(6)
	check.Equal(t, swrSays(f), "SWR")
	sendWith(f, 1.2)
	check.Equal(t, swrSays(f), "SWR 1.2")
}

func TestThereIsNoSWRBelow1W(t *testing.T) {
	// The sensors show nothing then.
	t.Parallel()
	f := usual(t, FocusView{Freq: 14_060_000})
	f.Version = Version()
	f.PutByte(Settings+AtPower, 1)
	f.PutByte(Newer+7, 1)
	sendWith(f, 1.7)
	check.Equal(t, swrSays(f), "SWR")
	word := f.LCD.Colors(swrLeft, swrTop, swrRight, swrTop+6) // as bright as its scale
	check.That(t, len(word) == 2 && Same(word[1], InWhite), "it has the colors %x", word)
	receiveNow(f, 30)
	word = f.LCD.Colors(swrLeft, swrTop, swrRight, swrTop+6)
	check.That(t, len(word) == 2 && Same(word[1], dimWhite), "it has the colors %x", word)
}

func TestNothingElseChangesWithTheSWR(t *testing.T) {
	// Next to stock's two functions that it takes the place of a part of.
	t.Parallel()
	f := usual(t, FocusView{Freq: 14_060_000})
	before := f.Look()
	sendWith(f, 2.2)
	check.That(t, !samePart(f.LCD, before, swrLeft, swrTop, swrRight, swrBottom), "the number is not there")
	f.TX = false
	for x := 113; x < 159; x++ {
		check.That(t, (f.LCD[59][x] == 0) == (before[59][x] == 0) && !before.Blank(113, 59, 159, 60), "the top of the box has changed")
	}
	f.Frames(40)
	check.That(t, samePart(f.LCD, before, 0, 0, emu.WIDTH, 62), "it is not as before")
}

func TestTheSWRWithAnyMemoryAfterPowerOn(t *testing.T) {
	// It is not cleared. The word is right as soon as the screen is painted, and a menu that covered it leaves nothing behind.
	t.Parallel()
	for _, junk := range []int{0, -1, 0x12345678} {
		f := usual(t, FocusView{Freq: 14_060_000})
		f.Put(0x200098B6, junk)
		f.Call(drawMain)
		f.Frames(2)
		check.Equal(t, swrSays(f), "SWR")
		sendWith(f, 1.5)
		check.Equal(t, swrSays(f), "SWR 1.5")
		f.Call(drawMain)
		f.Frame()
		check.Equal(t, swrSays(f), "SWR 1.5")
	}
}
