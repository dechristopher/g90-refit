package bench

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// CW Focus, the head's own screen for CW, with frames as the main unit sends them.

const (
	CWView    = 0x2000894B // what is saved: on in bit 0, large letters in bit 1. Anything else is off
	InView    = 0x20008958
	FocusRAM  = 0x20006DC8 // where it has its state. 0 at the beginning: paint all of it
	Waterfall = 0x20005A5C // the rows of the waterfall
	Redraw    = 0x200071A4 // what of the screen has to be painted anew
	HalfMs    = 0x200055D4 // stock counts them
	Flags     = Settings + AtFlags
	WantsCW   = 0x20008875 // the head asks the main unit for what CW Focus needs
)

// Bits of the flags in the settings.
const (
	FlagLock    = 1
	FlagSplit   = 2
	FlagPhones  = 4
	FlagNB      = 0x10
	FlagTune    = 0x20
	FlagMemory  = 0x40
	FlagTuning  = 0x2000
	FlagDecoder = 0x100000
)

// Views of CW Focus, as they are saved.
const (
	FocusOn   = 3 // with large letters
	FocusThin = 1
	FocusOff  = 2
)

// Where the other station is.
const (
	NoStation = math.MaxInt     // there is none
	NotYet    = math.MaxInt - 1 // the main unit cannot tell yet
	answers   = 1 << 27
	cannotYet = 0x7FF
)

// FocusView is a radio that shows it: on, with large letters and the decoder, on 14.0615 MHz with a tone of 600 Hz. No Is what a radio has that is not
// like this.
type FocusView struct {
	View           int // as it is saved, if not FocusOn. None is 0
	NoDecoder      bool
	Filter, Volume int
	Filters        FilterKind
	Mode           int // CW if 0, LSB if -1
	Freq, Pitch    int
	RIT, XIT       int
	Bits           int      // more of the flags
	Patches        []string // all, if there are none
}

// ViewZero is what is saved for off, with thin letters.
const ViewZero = -1

// Focus is such a radio.
type Focus struct {
	*Two
	Station       int    // Hz away from where one has to hear it, or NoStation or NotYet
	Said          int    // so many letters
	Own           int    // which of the last seven came from our own key
	Line          string // the last ones
	Version       int    // of the main unit
	TX            bool
	Playing       int // which message, in its bits of the answer
	Levels        []int
	Now           int // half ms
	Signal, Volts int
	ALC           int
	Power, SWR    int // what the meter has, or -1: 100 and 3 while transmitting
	Place         int // what the main unit says about the place of the levels, for VFO Scroll
}

// NewFocus makes one, after its first frame.
func NewFocus(t testing.TB, v FocusView) *Focus {
	t.Helper()
	f := &Focus{Station: NoStation, Version: 0x1123, Levels: slices.Repeat([]int{4}, 160), Now: 5000, Signal: 0xB0, Volts: 132, Power: -1, SWR: -1}
	f.Two = NewTwo(t, TwoView{Filter: v.Filter, Volume: v.Volume, Filters: v.Filters, Freq: or(v.Freq, 14_061_500), Pitch: or(v.Pitch, 600), Patches: v.Patches})
	f.SetMode(0, max(or(v.Mode, CW), 0))
	f.SetMode(1, max(or(v.Mode, CW), 0))
	f.PutByte(CWView, max(or(v.View, FocusOn), 0))
	f.PutHalf(Offsets, v.RIT, 2*v.XIT)
	f.Flag(FlagDecoder, !v.NoDecoder)
	f.Flag(v.Bits, true)
	f.Frame()
	return f
}

// SetMode is that of a VFO.
func (d *Desk) SetMode(vfo, mode int) { d.PutByte(Settings+16*vfo+AtMode, mode) }

// Flag sets or clears bits of the settings.
func (d *Desk) Flag(bits int, on bool) {
	word := d.Word(Flags)
	if on {
		word |= bits
	} else {
		word &^= bits
	}
	d.Put(Flags, word)
}

// Send lets the next frame arrive: its bytes are where the interrupt leaves them.
func (f *Focus) Send() {
	f.T.Helper()
	power, swr, sends := f.Power, f.SWR, b2i(f.TX)
	if power < 0 {
		power = 100 * sends
	}
	if swr < 0 {
		swr = 3 * sends
	}
	where := answers
	if f.Station != NoStation && f.Station != NotYet {
		where |= (f.Station + 1024) << 4
	}
	reply := f.Playing
	switch {
	case f.Version >= 0x1123 || f.Version >= 0x200 && f.Version < 0x1000:
		if f.Station == NotYet {
			where = cannotYet << 4
		}
		reply |= where | (f.Said&31)<<15 | f.Own<<20
	case f.Version > 0x181 && f.Station != NotYet:
		reply |= where
	}
	f.PutHalf(0x200056A8, f.Levels...)
	f.Put(PlaceIn, f.Place)
	f.PutByte(FromMain, f.Signal, power, swr, f.Volts)
	f.PutHalf(FromMain+4, 0x20*sends|f.ALC<<8, f.Version)
	f.Put(FromMain+8, reply|sends<<30)
	line := bytes.Repeat([]byte{' '}, 28)
	copy(line[27-len(f.Line):], f.Line)
	line[27] = 0
	f.Write(0x2000568C, line)
	f.PutByte(0x200071C7, sends)
	f.PutByte(0x20000334, 1)
}

// Frame is one from the main unit, and a pass of the main loop.
func (f *Focus) Frame() { f.T.Helper(); f.Frames(1) }

// Frames are some of them.
func (f *Focus) Frames(n int) {
	f.T.Helper()
	for range n {
		f.Now += 170
		f.Put(HalfMs, f.Now)
		f.Send()
		f.Call(mainPass)
	}
}

// Hear is what the decoder in the main unit finds, a letter in a frame.
func (f *Focus) Hear(text string) { f.T.Helper(); f.HearFast(text, 1, false) }

// HearOwn is our own keying.
func (f *Focus) HearOwn(text string) { f.T.Helper(); f.HearFast(text, 1, true) }

// HearFast has more letters in a frame.
func (f *Focus) HearFast(text string, atOnce int, own bool) {
	f.T.Helper()
	for i := 0; i < len(text); i += atOnce {
		f.HearBeside(text[i:min(i+atOnce, len(text))], own)
		f.Frame()
	}
}

// Rest lets so many ms pass without a frame.
func (f *Focus) Rest(ms int) {
	f.T.Helper()
	f.Now += 2 * ms
	f.Put(HalfMs, f.Now)
	f.Ms(2 * ms)
}

// Shown says whether CW Focus is on the screen.
func (f *Focus) Shown() bool { return f.Byte(InView) != 0 }

// Colors as the patches write them: 0xBBGGRR.
const (
	AnyInk     = -1
	InBlack    = 0
	InWhite    = 0xFFFFFF
	InGreen    = 0x00FF00
	InAmber    = 0x00BFFF
	InRed      = 0x4040FF
	InBlue     = 0xFFCC66
	InGray     = 0x928C8C
	InDim      = 0x4A4646
	TileOn     = 0x227000
	TileMind   = 0x00548C
	CardPaper  = 0x181010
	CardTitle  = 0xBEB0AA
	FocusLeft  = 19 // of the frame around the frequency
	FocusRight = 147
	FocusTop   = 46
)

// Tiny is the smallest font.
var Tiny = emu.FontAt(0x08023788, 4, 6)

// Same compares a color of the screen with one as 0xBBGGRR: stock rounds it, and we cut it off.
func Same(value uint16, color int) bool {
	for _, part := range [3][3]int{{11, 5, 16}, {5, 6, 8}, {0, 5, 0}} {
		most := 1<<part[1] - 1
		if math.Abs(float64(int(value)>>part[0]&most)-float64(color>>part[2]&255)/255*float64(most)) > 1 {
			return false
		}
	}
	return true
}

// Says is the text there, on black. All of it has to have this color.
func (f *Focus) Says(x, y, count int, font emu.Font, ink int) string {
	f.T.Helper()
	return f.SaysOn(x, y, count, font, ink, InBlack)
}

// SaysOn is the text there, on this paper.
func (f *Focus) SaysOn(x, y, count int, font emu.Font, ink, paper int) string {
	f.T.Helper()
	text := emu.Reader{Picture: f.LCD, T: f.T}.Text(x, y, count, font)
	for _, p := range text.Papers {
		check.That(f.T, Same(p, paper), "the paper of %v is not %06x", text, paper)
	}
	check.That(f.T, len(text.Inks) == 0 || len(text.Inks) == 1 && (ink == AnyInk || Same(text.Inks[0], ink)), "the ink of %v is not %06x", text, ink)
	return text.Text
}

// Corner is a text at the right of the box with the frequency, without the spaces around it.
func (f *Focus) Corner(y, count int, font emu.Font, ink int) string {
	f.T.Helper()
	return strings.TrimSpace(f.Says(FocusRight-count*font.Width, y, count, font, ink))
}

// Strength is the large word there, FirstRow and SecondRow the small ones below.
func (f *Focus) Strength(ink int) string  { f.T.Helper(); return f.Corner(12, 6, emu.Large, ink) }
func (f *Focus) FirstRow(ink int) string  { f.T.Helper(); return f.Corner(27, 8, emu.Small, ink) }
func (f *Focus) SecondRow(ink int) string { f.T.Helper(); return f.Corner(35, 8, emu.Small, ink) }

// Letters is a line of the decoded text in large letters.
type Letters struct {
	Text  string
	Inks  map[int]uint16 // of each letter that is not a space
	Under [16]bool       // which are underlined
}

// Written reads both lines, and where the next letter comes, or -1.
func (f *Focus) Written() (lines [2]Letters, cursor int) {
	f.T.Helper()
	cursor = -1
	for n, y := range []int{98, 113} {
		p := f.Look()
		r := emu.Reader{Picture: p, T: f.T}
		lines[n].Inks = map[int]uint16{}
		for i := range 16 {
			x := 20 + 8*i
			if y == 113 && !anyBlack(p, x+1, y+11, x+7, y+13) && p.Blank(x, y+11, x+1, y+13) && p.Blank(x, y, x+8, y+11) {
				check.That(f.T, cursor < 0, "there are two cursors")
				cursor = i
				for row := y + 11; row < y+13; row++ {
					clear(p[row][x : x+8])
				}
			}
			c := r.Cell(x, y, emu.Large)
			check.That(f.T, c.Paper == emu.Black, "the letter %q is not on black", c.Letter)
			lines[n].Text += string(rune(c.Letter))
			if c.Letter != ' ' {
				lines[n].Inks[i] = c.Ink
			}
			lines[n].Under[i] = !p.Blank(x, y+14, x+7, y+15)
		}
		lines[n].Text = strings.TrimRight(lines[n].Text, " ")
	}
	return lines, cursor
}

func anyBlack(p *emu.Picture, left, top, right, bottom int) bool {
	return slices.Contains(p.Colors(left, top, right, bottom), emu.Black)
}

// Words are the two lines.
func (f *Focus) Words() [2]string {
	f.T.Helper()
	lines, _ := f.Written()
	return [2]string{lines[0].Text, lines[1].Text}
}

// Readout is what the corner shows for something that has just been changed: its value without spaces, and below it a bar, or some text.
type Readout struct {
	Name, Value string
	Below       string
	Mark, Green int // the bar: where its mark is, from 0 to 42, and how much of it is green. Mark is -1 if there is none
}

// Readout reads it, if it is there.
func (f *Focus) Readout() (out Readout, there bool) {
	f.T.Helper()
	const left, top = 97, 12
	inks := slices.DeleteFunc(f.LCD.Colors(left, top, 147, 26), func(c uint16) bool { return c == emu.Black })
	if len(inks) != 1 || !Same(inks[0], InGreen) {
		return out, false
	}
	r, value := emu.Reader{Picture: f.LCD, T: f.T}, ""
	blank := func(x0, y0, x1, y1 int) bool { return f.LCD.Blank(left+x0, top+y0, left+x1, top+y1) }
	try := func(m, n, gap int) bool { // large, and behind it small
		x, end := 50-6*m-gap-8*n, 50-6*m
		if x < 0 || !blank(0, 0, x, 14) || m > 0 && !(blank(end, 0, 50, 5) && blank(end, 13, 50, 14)) {
			return false
		}
		number, err := r.TryText(left+x, top, n, emu.Large)
		unit, err2 := r.TryText(left+end, top+5, m, emu.Small)
		if err != nil || err2 != nil || strings.TrimSpace(number.Text) != number.Text || strings.TrimSpace(unit.Text) != unit.Text {
			return false
		}
		if last := number.Text[n-1]; m > 0 && (last < '0' || last > '9') {
			return false
		}
		value = number.Text + unit.Text
		return true
	}
	found := false
	for m := 0; m < 5 && !found; m++ {
		for n := 1; n < 7 && !found; n++ {
			found = try(m, n, 0) || m > 0 && try(m, n, 1)
		}
	}
	for _, font := range []emu.Font{emu.Small, Tiny} {
		for n := 1; n <= 50/font.Width && !found; n++ {
			x := 50 - font.Width*n
			if blank(0, 0, x, 14) && blank(0, font.Height, 50, 14) {
				text, err := r.TryText(left+x, top, n, font)
				found, value = err == nil, text.Text
			}
		}
	}
	check.That(f.T, found, "nothing that can be read")
	out = Readout{Name: f.FirstRow(InGreen), Value: strings.ReplaceAll(value, " ", ""), Mark: -1}
	row, brightest := f.LCD[38][left:147], slices.Max(f.LCD.Colors(left, 35, 147, 43))
	if Same(brightest, InGray) {
		out.Below = f.Corner(35, 12, Tiny, AnyInk)
	} else if slices.ContainsFunc(row, func(c uint16) bool { return c != 0 }) {
		mark := Where(row, func(c uint16) bool { return Same(c, InWhite) })
		check.That(f.T, len(mark) == 2 && mark[1] == mark[0]+1 && f.LCD.Blank(left, 38, left+6, 39), "the bar has its mark at %v", mark)
		out.Mark, out.Green = mark[0]-6, Count(row, func(c uint16) bool { return Same(c, InGreen) })
	}
	return out, true
}

// Card is the window over the waterfall.
type Card struct {
	Title, Value, Below string
	Color               int // InGreen, InAmber or InRed. No window has any
}

// Card reads it.
func (f *Focus) Card() (card Card, there bool) {
	f.T.Helper()
	p := f.LCD
	if !Same(p[52][60], CardPaper) || !Same(p[88][60], CardPaper) {
		return card, false
	}
	check.That(f.T, p.Blank(35, 49, 133, 50) && p.Blank(35, 90, 133, 91) && p.Blank(35, 49, 36, 91) && p.Blank(132, 49, 133, 91), "the window has no edge")
	type said struct {
		text string
		ink  uint16
	}
	var found []said
	r, paper := emu.Reader{Picture: p, T: f.T}, p[52][60]
	for want, y := range map[int]int{3: 49, 2: 55} { // with three lines, or two
		var here []said
		for _, line := range []struct {
			at    int
			font  emu.Font
			count int
		}{{4, emu.Small, 15}, {14, emu.Large, 11}, {30, emu.Small, 15}} {
			top, font := y+line.at, line.font
			if p.All(38, top, 130, top+font.Height, paper) {
				continue
			}
			for n := 1; n <= line.count; n++ {
				x, end := (38+130-font.Width*n)/2, (38+130-font.Width*n)/2+font.Width*n
				if !p.All(38, top, x, top+font.Height, paper) || !p.All(end, top, 130, top+font.Height, paper) {
					continue
				}
				if text, err := r.TryText(x, top, n, font); err == nil {
					ink, ok := text.Ink()
					check.That(f.T, ok, "%v has more than one color", text)
					here = append(here, said{strings.TrimSpace(text.Text), ink})
					break
				}
			}
		}
		if len(here) == want && len(found) < want {
			found = here
		}
	}
	check.That(f.T, len(found) >= 2 && Same(found[0].ink, CardTitle), "the window cannot be read: %v", found)
	card = Card{Title: found[0].text, Value: found[1].text, Color: -1}
	for _, color := range []int{InRed, InAmber, InGreen} {
		if Same(found[1].ink, color) {
			card.Color = color
		}
	}
	if len(found) == 3 {
		card.Below = found[2].text
		check.Equal(f.T, found[2].ink, found[1].ink)
	}
	check.That(f.T, card.Color >= 0, "the window has the color %x", found[1].ink)
	return card, true
}

// Whole looks whether anything is on the screen that is not there after painting all of it again.
func (f *Focus) Whole() {
	f.T.Helper()
	before := f.Look()
	f.PutByte(FocusRAM, 0)
	f.Call(0x0800C170)
	if *before != *f.LCD {
		rows, columns := map[int]bool{}, ColumnsWhere(0, Differs(before, f.LCD))
		for y := range before {
			rows[y] = before[y] != f.LCD[y]
		}
		first, last := -1, 0
		for y := range before {
			if rows[y] {
				if first < 0 {
					first = y
				}
				last = y
			}
		}
		f.T.Fatalf("not all of it was painted: rows %d to %d, columns %d to %d", first, last, columns[0], columns[len(columns)-1])
	}
}

// Idle is time in which nobody touches anything, and the main unit goes on sending.
func (f *Focus) Idle(ms int) {
	f.T.Helper()
	for range ms / 500 {
		f.Rest(500)
		f.Frame()
	}
}

// HearBeside is what comes while no frame does: the next one has it.
func (f *Focus) HearBeside(text string, own bool) {
	for _, c := range []byte(text) {
		f.Line += string([]byte{c})
		f.Line = f.Line[max(0, len(f.Line)-27):]
		f.Said++
		f.Own = (f.Own<<1 | b2i(own)) & 127
	}
}

// Off is the same radio without CW Focus.
func (v FocusView) Off() FocusView { v.View = FocusOff; return v }

// Squeezed is the column of the waterfall of CW Focus for one of the scope. It has 129 of them.
func Squeezed(x int) int { return FloorDiv(129*(x-80)+80, 160) + 64 }

// NewUsual is a radio with the usual screen, after three frames.
func NewUsual(t testing.TB, v FocusView) *Focus {
	t.Helper()
	v.View, v.NoDecoder = FocusOff, true
	f := NewFocus(t, v)
	f.Frames(2)
	return f
}

// Popup is the value in the window that was drawn last.
func (d *Desk) Popup() string { return d.Text(0x20000270) }

// OnlyInk is a copy of a picture where all that has this color is white, and the rest black.
func OnlyInk(p *emu.Picture, ink int) *emu.Picture {
	out := &emu.Picture{}
	for y, row := range p {
		for x, c := range row {
			if Same(c, ink) {
				out[y][x] = emu.White
			}
		}
	}
	return out
}

// AllSame says whether all of a part of the picture has this color.
func AllSame(p *emu.Picture, left, top, right, bottom, ink int) bool {
	return !slices.ContainsFunc(p.Colors(left, top, right, bottom), func(c uint16) bool { return !Same(c, ink) })
}
