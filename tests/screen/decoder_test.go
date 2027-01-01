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
			for y := range 26 {
				if !yield(on.LCD[ScopeTop+y][x]) {
					return
				}
			}
		}), func(c uint16) bool { return c != 0 && c != gray })
		if len(label) > 0 && label[len(label)-1] < 25 { // else it is a line for RIT or XIT
			last = max(last, label[len(label)-1])
		}
	}
	check.Equal(t, last, 23) // the last row of the lowest one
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

// ---- whose text it is ----

// written reads the line: its letters, and for each whether it is our own. The rest has the color of the setting.
func written(f *Focus) (text string, own []bool) {
	f.T.Helper()
	r := emu.Reader{Picture: f.LCD, T: f.T}
	for x := barLeft; x < barRight; x += 6 {
		c := r.Cell(x, DecoderTop+1, emu.Small)
		text += string(rune(c.Letter))
		own = append(own, c.Letter != ' ' && Same(c.Ink, InAmber))
		line := f.LCD.Colors(x, SignLine, x+5, SignLine+1)
		check.That(f.T, len(line) == 1 && (line[0] == 0 || line[0] == c.Ink), "%q has a line with the colors %x", c.Letter, line)
	}
	return text, own
}

// ownText is what one of them has to be, with a mark below each letter of ours.
func ownText(text string, own []bool) string {
	marks := ""
	for n := range text {
		marks += map[bool]string{true: "^", false: " "}[own[n] && text[n] != ' ']
	}
	return text + "\n" + marks
}

func withDecoder(t testing.TB) *Focus {
	t.Helper()
	f := usual(t, FocusView{})
	f.Flag(FlagDecoder, true)
	f.Frames(2)
	return f
}

func TestWhatWeSendIsAmberHereToo(t *testing.T) {
	t.Parallel()
	f := withDecoder(t)
	f.Hear("CQ DE NR7Y K ")
	f.HearOwn("NR7Y DE KF1BER \x05 5NN")
	f.Hear(" R")
	check.Equal(t, ownText(written(f)), "K NR7Y DE KF1BER UR 5NN R\n  ^^^^ ^^ ^^^^^^ ^^ ^^^  ")
}

func TestWhateverComesHasItsColor(t *testing.T) {
	t.Parallel()
	// Up to six characters in a frame. An older main unit does not say whose they are, so it is who sends.
	for _, version := range []int{Version(), 0x1123, 0x1122, 0x181} {
		for seed := range 4 {
			check.Each(t, fmt.Sprintf("%x %d", version, seed), func(t *testing.T) {
				r, f, text, own := emu.Rand(seed), withDecoder(t), strings.Repeat(" ", 25), make([]bool, 25)
				f.Version = version
				counts, letters := version >= 0x1123 || version >= 0x200 && version < 0x1000, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
				if counts {
					letters = "EEEEEET5 " // the same again and again: only the count says how many are new
				}
				for range 80 {
					ours, some := r.Float64() < 0.4, ""
					for range r.IntN(7) {
						some += string(letters[r.IntN(len(letters))])
					}
					f.TX = ours && !counts
					f.HearBeside(some, ours)
					f.Frame()
					text = (text + some)[len(some):]
					own = append(own, slices.Repeat([]bool{ours}, len(some))...)[len(some):]
					check.Equal(t, ownText(written(f)), ownText(text, own))
				}
			})
		}
	}
}

// A frame can have the text of one moment and the count of another, one or two characters earlier or later.
func TestTheCountOfAnotherMoment(t *testing.T) {
	t.Parallel()
	for n := range 16 {
		inFocus, seed := n%2 == 1, n/2
		check.Each(t, fmt.Sprint(seed, inFocus), func(t *testing.T) {
			r, f := emu.Rand(seed), withDecoder(t)
			if inFocus {
				f = NewFocus(t, FocusView{})
			}
			type moment struct {
				line      string
				said, own int
			}
			now := func() moment { return moment{f.Line, f.Said, f.Own} }
			send := func(text, count moment) {
				latest := now()
				f.Line, f.Said, f.Own = text.line, count.said, count.own
				f.Frame()
				f.Line, f.Said, f.Own = latest.line, latest.said, latest.own
			}
			text, own, before := strings.Repeat(" ", 25), make([]bool, 25), now()
			for n := range 60 {
				ours, some := n%6 < 3, string(rune('A'+r.IntN(26)))
				if r.IntN(2) == 0 {
					some += string(rune('A' + r.IntN(26)))
				}
				f.HearBeside(some, ours)
				text = (text + some)[len(some):]
				own = append(own, slices.Repeat([]bool{ours}, len(some))...)[len(some):]
				switch r.IntN(3) {
				case 0:
					send(before, now()) // the text is from before
				case 1:
					if n%6 != 0 && n%6 != 3 { // the count is: the newest ones are taken for more of the same
						send(now(), before)
					}
				}
				f.Frames(3) // there are 12 in a second, so in most of them nothing is new
				before = now()
				if !inFocus {
					check.Equal(t, ownText(written(f)), ownText(text, own))
					continue
				}
				lines, _ := f.Written() // the lower one has the latest
				seen, marks := lines[1].Text, make([]bool, len(lines[1].Text))
				for i, ink := range lines[1].Inks {
					marks[i] = Same(ink, InAmber)
				}
				check.Equal(t, ownText(seen, marks), ownText(text[25-len(seen):], own[25-len(seen):]))
			}
		})
	}
	f := withDecoder(t)
	f.Hear("CQ DE ")
	f.HearOwn("K")
	f.Hear("EEE")
	f.HearBeside("EE", false) // two more, and the count has only one of them. Then both, and there is nothing new
	f.Said--
	f.Frame()
	f.Said++
	f.Frames(2)
	check.Equal(t, ownText(written(f)), ownText("             CQ DE KEEEEE", append(append(make([]bool, 19), true), make([]bool, 5)...)))
}

// Both screens keep whose it was when the other one takes over, and so does the menu.
func TestTheColorsStayWithTheText(t *testing.T) {
	t.Parallel()
	f := withDecoder(t)
	f.Hear("CQ DE NR7Y ")
	f.HearOwn("KF1BER")
	before := ownText(written(f))
	for _, act := range []func(){
		func() { f.PutByte(CWView, FocusThin); f.Put(Redraw, f.Word(Redraw)|1); f.Call(drawMain); f.Frames(3) },
		func() { f.PutByte(CWView, FocusOff); f.Call(drawMain); f.Frames(3) },
		func() { f.System(Key(KeyExit)); f.Frames(3) },
	} {
		act()
		if !f.Shown() {
			check.Equal(t, ownText(written(f)), before)
		}
	}
	check.That(t, strings.Contains(before, "^^^^^^"), "nothing was our own")
}

// The main unit is only asked where there is something to be shown.
func TestItAsksWhoseTheTextIs(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{})
	for _, c := range []struct {
		mode    int
		decodes bool
		asks    bool
	}{{CW, true, true}, {CWR, true, true}, {CW, false, false}, {USB, true, false}, {LSB, true, false}, {AM, true, false}, {LData, true, false}} {
		f.SetMode(0, c.mode)
		f.Flag(FlagDecoder, c.decodes)
		f.Frames(2)
		check.Equal(t, f.Call("ask_bits") != 0, c.asks, "mode ", c.mode, c.decodes)
	}
	f.SetMode(0, CW)
	f.Flag(FlagDecoder, true)
	asked := -1
	EditMessage(f.Head, 1, EditDial(0), EditDo(func() { asked = f.Interrupt("ask_bits") }), QuitText) // which wants to know what is keyed instead
	check.Equal(t, asked, 0)
	check.That(t, f.Call("ask_bits") != 0, "it does not go on")
}
