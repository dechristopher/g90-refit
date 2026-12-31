package focus

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Stock's windows: in the corner beside the frequency, or as a card over the waterfall.

const (
	windowMs   = 0x200071BC // how long stock's stays
	dialIsFor  = 0x200071B0
	windowName = 0x20009000 // any free place for a text
	windowText = 0x20000270
	aText      = 0x0801EE74
)

func readout(f *Focus) Readout {
	f.T.Helper()
	r, there := f.Readout()
	check.That(f.T, there, "there is no value in the corner")
	return r
}

func noReadout(f *Focus) {
	f.T.Helper()
	r, there := f.Readout()
	check.That(f.T, !there, "the corner still shows %v", r)
}

func noCard(f *Focus) {
	f.T.Helper()
	c, there := f.Card()
	check.That(f.T, !there, "there is a window: %v", c)
}

func isCard(f *Focus, want Card) {
	f.T.Helper()
	c, there := f.Card()
	check.That(f.T, there, "there is no window")
	check.Equal(f.T, c, want)
}

func freeWaterfall(f *Focus) {
	f.T.Helper()
	noCard(f)
	for y := FocusTop; y < bottom; y++ {
		check.That(f.T, !f.LCD.Blank(35, y, 133, y+1), "there is a hole in the waterfall")
	}
}

func unspaced(s string) string { return strings.ReplaceAll(s, " ", "") }

func after(f *Focus, ms int) { f.T.Helper(); f.Rest(ms); f.Frame() }

func TestStocksWindowIsInTheCorner(t *testing.T) {
	t.Parallel()
	// It says the same, for 0.75 s after the last change, also where stock's own stays for 15 s. Nothing is in front of the waterfall.
	for n, title := range map[int]string{1: "SQL", 2: "POWER", OnSpeed: "SPEED", OnSpan: "SPAN", 5: "RF GAIN", OnRIT: "RIT", OnXIT: "XIT", OnTone: "CW TONE", OnCWVolume: "CW VOLUME"} {
		check.Each(t, title, func(t *testing.T) {
			f, plain := pair(t, FocusView{Filter: n})
			icon := plain.Look()
			for _, each := range []*Focus{f, plain} {
				each.Filter(2)
				each.Frame()
			}
			r := readout(f)
			value := unspaced(plain.Popup())
			if n == OnTone { // stock has the number alone
				value += "Hz"
			}
			check.Equal(t, []string{r.Name, r.Value}, []string{title, value})
			check.That(t, r.Mark >= 0, "there is no bar")
			freeWaterfall(f)
			f.Whole()
			stays := plain.Word(windowMs) > 3000
			after(f, 500)
			readout(f)
			after(f, 200)
			after(plain, 1500)
			noReadout(f)
			check.Equal(t, f.Strength(InWhite), "S8")
			check.Equal(t, !samePart(plain.LCD, icon, 106, 22, emu.WIDTH, 52), stays)
			f.Whole()
		})
	}
}

func TestTheBarGoesFromOneEndToTheOther(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		on        int
		low, high string
	}{{1, "", ""}, {2, "1W", "20W"}, {OnSpeed, "5WPM", "50WPM"}, {5, "1%", "100%"}, {OnRIT, "-500Hz", "500Hz"}, {OnXIT, "-500Hz", "500Hz"}} {
		check.Each(t, c.on, func(t *testing.T) {
			f, none, all := NewFocus(t, FocusView{Filter: c.on}), 0, 42
			if c.on == OnRIT || c.on == OnXIT { // 0 is in the middle
				none, all = 20, 21
			}
			at := func(clicks, mark, green int, value string) {
				t.Helper()
				f.Filter(clicks)
				f.Frame()
				r := readout(f)
				check.Equal(t, []int{r.Mark, r.Green}, []int{mark, green})
				check.That(t, value == "" || r.Value == value, "it says %s", r.Value)
				f.Whole()
			}
			at(-1200, 0, none, c.low)
			places := []int{0}
			for range 6 {
				f.Filter(9)
				f.Frame()
				places = append(places, readout(f).Mark)
			}
			check.That(t, slices.IsSorted(places), "the mark goes %v", places)
			at(1200, 42, all, c.high)
		})
	}
}

// says opens a window with this text.
func says(f *Focus, value string) {
	f.Write(windowName, []byte("NAME\x00"))
	f.Write(windowText, append([]byte(value), 0))
	f.Call("window_text", 0, 0, 0, windowName)
}

func TestTheBarIsThereAtEveryPlace(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	for part := range 43 {
		for middle := 1; middle < 3; middle++ {
			f.PutByte(InView+2, middle, part)
			says(f, "1")
			f.Frame()
			check.Equal(t, readout(f).Mark, part)
			f.Whole()
		}
	}
}

func TestEveryValueFits(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{}) // a number is large and its unit small. Words are as large as they can be
	for size, values := range map[string][]string{"large": {"12.8 kHz", "-500 Hz", "100 kHz", "0.1W", "50WPM", "20>5W", "OFF", "SIMPLE", "3.0", "S9", "---"},
		"tall": {"TOO FAR", "DATA:OFF", "PADDLE L"}, "tiny": {"PREAMP ONCE", "SINGLE-90"}} {
		for _, value := range values {
			says(f, value)
			f.Put(windowMs, 3000)
			f.Frame()
			r := readout(f)
			check.Equal(t, []string{r.Name, r.Value, r.Size}, []string{"NAME", unspaced(value), size})
			f.Whole()
		}
	}
}

func TestTheVolume(t *testing.T) {
	t.Parallel()
	for _, phones := range []bool{false, true} {
		title, other := "SPEAKER", "PHONES"
		if phones {
			title, other = other, title
		}
		f, seen := NewFocus(t, FocusView{Bits: FlagPhones * b2i(phones)}), []int{}
		noReadout(f)
		for _, steps := range []int{1, -3, -60, 5, 60} {
			f.Volume(steps)
			f.Frame()
			r, percent := readout(f), 0
			_, err := fmt.Sscanf(r.Value, "%d%%", &percent)
			check.That(t, err == nil && r.Name == title && r.Mark == r.Green, "the corner shows %+v", r)
			check.Near(t, float64(r.Mark), float64(percent)*0.42, 1)
			seen = append(seen, percent)
			f.Whole()
		}
		check.Equal(t, []int{seen[2], seen[4]}, []int{0, 100})
		after(f, 500)
		readout(f)
		after(f, 200)
		noReadout(f)
		f.Whole()
		f.Flag(FlagPhones, !phones) // plugged in, or pulled out
		f.Frame()
		check.Equal(t, readout(f).Name, other)
	}
}

// windows are the edges of the CW filter, in stock's order.
func windows(f *Focus, n int) []int { return emu.AsWords(f.Read(f.Word(filterAt+8)+12, 4*n)) }

func TestTheFilterWhileItsKnobTurns(t *testing.T) {
	t.Parallel()
	for presses, title := range map[int]string{1: "WIDTH", 2: "CENTER"} { // and both ends in Hz. Its shape is in the waterfall itself, which nothing covers
		f := NewFocus(t, FocusView{})
		f.PutByte(Zoom, 51)
		f.Frame() // 4 kHz, so that each click can be seen
		for range presses {
			f.Press(KeyFilter)
		}
		for _, clicks := range []int{2, -5, 3} {
			before := f.Look()
			f.Filter(clicks)
			f.Frame()
			w := windows(f, 2)
			value := w[1] - w[0]
			if title == "CENTER" {
				value = FloorDiv(w[0]+w[1], 2) + 600
			}
			check.Equal(t, readout(f), Readout{Name: title, Value: fmt.Sprint(value, "Hz"), Size: "large", Below: fmt.Sprintf("%d-%d Hz", w[0]+600, w[1]+600), Mark: -1})
			freeWaterfall(f)
			check.That(t, !samePart(before, f.LCD, FocusLeft, 43, FocusRight+1, 46), "the bar above the waterfall is as before")
			f.Whole()
		}
		after(f, 3000)
		check.Equal(t, readout(f).Name, title)
		check.Equal(t, f.Byte(FilterActive), 1) // tests/screen has how long
		f.Whole()
	}
}

func TestTheTwoFiltersOfStock(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{Filters: StockFilters})
	f.Press(KeyFilter)
	f.Filter(-3)
	f.Frame()
	r, w := readout(f), windows(f, 4)
	check.That(t, strings.HasPrefix(r.Name, "BPF") && strings.HasSuffix(r.Value, "Hz") && w[0] != w[2], "the corner shows %+v", r)
	check.Equal(t, r.Below, fmt.Sprintf("%d-%d Hz", max(w[0], w[2])+600, min(w[1], w[3])+600)) // only what both let through
	f.Whole()
}

func TestTheLastChangeIsWhatTheCornerShows(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{Filter: OnSpeed})
	is := func(title string) { t.Helper(); f.Frame(); check.Equal(t, readout(f).Name, title) }
	f.Filter(1)
	is("SPEED")
	f.Volume(1)
	is("SPEAKER")
	f.Filter(1)
	is("SPEED")
	f.Volume(1)
	f.Frame()
	after(f, 800)
	noReadout(f) // stock's is still open, but its time is over, too
	f.Press(KeyFilter)
	f.Filter(1)
	is("WIDTH")
	f.Press(keyKEY)
	is("SPEED")
	after(f, 800)
	noReadout(f)
	check.Equal(t, f.FirstRow(AnyInk), "")
	f.Whole()
}

// digits are the frequency, with a box around the digit that the dial tunes.
func digits(f *Focus) *emu.Picture {
	p := &emu.Picture{}
	for y := 10; y < 42; y++ {
		copy(p[y][22:96], f.LCD[y][22:96])
	}
	return p
}

func TestTheNameGoesWithItsValueAndTheDialStillSetsIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct { // stock leaves both there for 15 s, because the dial sets that so long. It still does
		title string
		open  func(f *Focus)
		fun   bool
	}{
		{"POWER", func(f *Focus) { f.Press(keyPOW) }, false}, {"SPEED", func(f *Focus) { f.Press(keyKEY) }, false}, {"SPAN", func(f *Focus) { f.Press(KeyLock) }, true},
		{"CW VOLUME", func(f *Focus) { f.Press(keyKEY) }, true}, {"MIC GAIN", func(f *Focus) { f.Press(keyPOW) }, true}, {"RF GAIN", func(f *Focus) { f.Hold(KeyAGC) }, false},
	} {
		check.Each(t, c.title, func(t *testing.T) {
			f := NewFocus(t, FocusView{})
			boxed := digits(f)
			if c.fun {
				f.Press(KeyFunc)
			}
			c.open(f)
			f.Frame()
			freq := f.Freq()
			for range 3 {
				check.Equal(t, readout(f).Name, c.title)
				f.Tune(1)
				after(f, 550)
				check.Equal(t, readout(f).Name, c.title) // 0.75 s after the last click
				after(f, 200)
				noReadout(f)
				check.Equal(t, []string{f.Strength(InWhite), f.FirstRow(AnyInk), f.SecondRow(AnyInk)}, []string{"S8", "", ""})
				check.Equal(t, f.Freq(), freq)
				check.That(t, *digits(f) != *boxed, "there is a box, as if it tuned")
				f.Whole()
				f.Tune(1) // and there it is again
				f.Frame()
			}
			if c.fun {
				f.Press(KeyFunc)
			}
			f.Idle(15500)
			noReadout(f)
			check.Equal(t, f.FirstRow(AnyInk), "")
			check.That(t, *digits(f) == *boxed, "the box is not there again")
			f.Tune(1)
			f.Frame()
			noReadout(f)
			check.That(t, f.Freq() != freq, "the dial does not tune")
			f.Whole()
		})
	}
}

func TestRITAndXITAreThereWithTheirValue(t *testing.T) {
	t.Parallel()
	// In the row that shows them anyway, in green as long as the dial is for them, and also at 0.
	for _, c := range []struct {
		title string
		hz    int
		ink   int
	}{{"RIT", 30, InBlue}, {"XIT", 30, InAmber}, {"RIT", -30, InBlue}} {
		f, now := NewFocus(t, FocusView{}), fmt.Sprintf("%s %+d", c.title, c.hz)
		is := func(value, row string) {
			t.Helper()
			f.Frame()
			r := readout(f)
			check.Equal(t, []string{r.Name, r.Value}, []string{c.title, value})
			after(f, 800)
			noReadout(f)
			check.Equal(t, f.SecondRow(InGreen), row)
		}
		if c.title == "XIT" {
			f.Press(KeyFunc)
		}
		f.Hold(KeyDial)
		is("0Hz", c.title+" 0")
		f.Tune(c.hz)
		is(fmt.Sprint(c.hz, "Hz"), now)
		f.Whole()
		f.Press(KeyDial)
		f.Frames(2)
		noReadout(f)
		check.Equal(t, f.SecondRow(c.ink), now)
		f.Whole()
	}
}

func TestWhatIsOnTheVolumeKnob(t *testing.T) {
	t.Parallel()
	// The span, for 15 s after the last click. Then, and not before, it is for the volume again, whatever other window has been there.
	f := NewFocus(t, FocusView{Volume: OnSpan})
	loud := func() int { return f.Word(Settings+AtVolume) & 0xF00FF }
	boxed := digits(f)
	f.Hold(KeyVolume)
	f.Frame()
	span, volume := f.Byte(Zoom), loud()
	f.Volume(1)
	f.Frame()
	check.Equal(t, readout(f).Name, "SPAN")
	after(f, 800)
	noReadout(f)
	check.Equal(t, []string{f.FirstRow(AnyInk), f.SecondRow(AnyInk)}, []string{"", ""})
	check.That(t, *digits(f) == *boxed, "the dial does not go on tuning")
	f.Volume(1)
	f.Frame()
	now := f.Byte(Zoom)
	check.Equal(t, readout(f).Name, "SPAN")
	check.That(t, now != span && loud() == volume, "it does not set the span")
	f.Idle(15500)
	noReadout(f)
	check.Equal(t, f.FirstRow(AnyInk), "")
	f.Hold(KeyAB) // Break-In
	f.Frame()
	check.Equal(t, readout(f).Name, "BREAK-IN")
	after(f, 800)
	check.Equal(t, f.FirstRow(AnyInk), "") // the dial has nothing to do with it
	f.Volume(-3)
	f.Frame()
	check.That(t, f.Byte(Zoom) == now && loud() != volume, "it does not set the volume")
	check.Equal(t, readout(f).Name, "SPEAKER")
}

func TestAWarningStaysAsLongAsItDid(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{}) // 4 s. Nobody is waiting for it, so it needs time to be read
	f.PutByte(0x2000885E, 2|0xC0, 0)
	f.PutByte(0x2000894A, 5)
	f.PutByte(Settings+AtPower, 20)
	f.Frame()
	warning := Card{Title: "LOW BATT", Value: "MAX 5W", Color: InAmber}
	isCard(f, warning)
	noReadout(f)
	check.Equal(t, f.FirstRow(AnyInk), "")
	f.Whole()
	after(f, 3500)
	isCard(f, warning)
	after(f, 700)
	noCard(f)
}

func TestThereIsNoHoleWhereACardWas(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{}) // the waterfall is there again at once, and not only with the next frame, which may never come
	check.Equal(t, f.Call("tuner_card", aText, aText, InGreen), 1)
	f.Frame()
	_, there := f.Card()
	check.That(t, there, "there is no window")
	f.Now += 6000
	f.Put(HalfMs, f.Now)
	f.Call(0x0800D2B8)
	freeWaterfall(f)
	f.Whole()
}

func TestAShorterWordOnACardCoversTheLongerOne(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	for _, word := range []string{"LONG WORDS", "NO", "SHORT"} {
		f.Write(windowName, append([]byte(word), 0))
		check.Equal(t, f.Call("tuner_card", windowName, windowName, InGreen), 1)
		f.Frame()
		c, _ := f.Card()
		check.Equal(t, []string{c.Value, c.Below}, []string{word, word})
		f.Whole()
	}
}

func TestTheNotchBelongsToTheMode(t *testing.T) {
	t.Parallel()
	f, plain := pair(t, FocusView{Mode: USB}) // its window is open, and the mode changes to CW
	for _, each := range []*Focus{f, plain} {
		each.Put(0x20008900, 0, 0, 0, 0)
		each.PutHalf(0x20008910, 1000, 1000, 750, 1000)
		each.Hold(KeyNB)
		each.Press(KeyNB)
		check.Equal(t, each.Word(dialIsFor), 14)
		check.That(t, strings.Contains(each.Popup(), "1000"), "it says %s", each.Popup())
		each.SetMode(0, CW)
		each.Put(Redraw, each.Word(Redraw)|newScreen)
		each.Frames(3)
	}
	r := readout(f)
	check.Equal(t, strings.ToUpper(r.Name), "N PITCH")
	check.Equal(t, r.Value, unspaced(plain.Popup()))
	check.That(t, !strings.Contains(r.Value, "1000"), "it is still that of the other mode")
}

func TestTheAntennaTuner(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	tuning := Card{Title: "ANTENNA TUNER", Value: "TUNING", Color: InAmber}
	f.Flag(FlagTuning, true)
	f.Call("print_tuning", aText, 0x17, 0x26) // stock waits for a second now
	isCard(f, tuning)
	f.Frames(20)
	isCard(f, tuning)
	f.Whole()
	f.Flag(FlagTuning, false)
	f.Frames(7)
	noCard(f)
	f.Whole()
}

func TestOutsideOfTheBandsTheMicrophoneKeySaysSo(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{Freq: 13_500_000}) // as long as it is down: stock waits there, and paints nothing
	before, polls := f.Look(), 0
	f.OnDelay = func(int) {
		polls++
		isCard(f, Card{Title: "OUT OF BAND", Value: "NO TX", Color: InAmber})
		check.That(t, samePart(f.LCD, before, 0, 0, emu.WIDTH, 49), "it is somewhere else, too")
		if polls == 10 {
			f.Put(emu.Keys, 0)
		}
	}
	f.Put(emu.Keys, MicKey)
	f.Passes(1)
	check.That(t, polls >= 10, "it does not wait")
	f.OnDelay = func(int) {}
	check.Equal(t, f.Word(FromMain+8)>>30&1, 0)
	f.Frames(7)
	noCard(f)
	freeWaterfall(f)
	f.Whole()
}

func TestThereIsNoMemoryYet(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	before, polls := f.Look(), 0
	f.OnDelay = func(int) {
		if polls++; polls > 1 { // it blinks on stock's screen. This one stays
			isCard(f, Card{Title: "MEMORY", Value: "EMPTY", Color: InAmber})
			check.That(t, samePart(f.LCD, before, 0, 0, emu.WIDTH, 49), "it is somewhere else, too")
		}
	}
	f.Press(KeyVM)
	check.That(t, polls > 4, "it does not wait")
	f.OnDelay = func(int) {}
	check.Equal(t, f.Word(Flags)&FlagMemory, 0)
	f.Frames(7)
	noCard(f)
	f.Whole()
}

func TestBothVFOsAreTheSame(t *testing.T) {
	t.Parallel()
	for _, on := range []int{14_020_000, 7_030_000} { // nothing else on this screen says that FUNC and A/B have done something
		f := NewFocus(t, FocusView{})
		f.Put(Settings+16+AtFreq, on)
		f.Press(KeyFunc)
		f.Press(KeyAB)
		f.Frame()
		check.Equal(t, readout(f), Readout{Name: "VFO", Value: "A=B", Size: "large", Mark: -1})
		check.Equal(t, []int{f.Word(Settings + 16 + AtFreq), f.Byte(Settings + 16 + AtMode)}, []int{f.Word(Settings + AtFreq), CW})
		f.Whole()
		after(f, 800)
		noReadout(f)
		f.Whole()
	}
}

func TestTheMainUnitIsSilent(t *testing.T) {
	t.Parallel()
	silent := func(f *Focus) { f.PutHalf(0x20000286, 0); f.Passes(1) }
	f, plain := pair(t, FocusView{})
	for _, each := range []*Focus{f, plain} {
		each.TX = true
		each.Frame()
		silent(each)
		check.Equal(t, each.Word(FromMain+8)>>30&1, 0) // so that the head does not go on transmitting
	}
	const lost = 0x200071C0
	f = NewFocus(t, FocusView{})
	silent(f)
	card := Card{Title: "MAIN UNIT", Value: "COMM LOST", Color: InAmber}
	isCard(f, card)
	check.Equal(t, f.Byte(lost), 1)
	f.Rest(3000)
	isCard(f, card)
	f.Whole()
	f.Frames(7)
	noCard(f)
	check.Equal(t, f.Byte(lost), 0)
}

// inPage opens one of the two pages where a memory is chosen. They have a loop of their own, in which they read keys and paint the screen. It presses
// the keys, one every eight passes, and returns the pictures from the end of each four. nextMemory and lastMemory are a click of the dial.
func inPage(f *Focus, page int, keys ...int) (seen []*emu.Picture) {
	f.T.Helper()
	polls := 0
	hook := f.On(0x08012EA4, func() {
		if f.Reg(emu.R0) != 2 {
			return
		}
		polls++
		check.That(f.T, polls < 200, "it does not end")
		if polls%4 == 0 {
			seen = append(seen, f.Look())
			if f.Word(emu.Keys) != 0 {
				f.Put(emu.Keys, 0)
			} else {
				check.That(f.T, len(keys) > 0, "it stays open")
				switch keys[0] {
				case nextMemory:
					f.Turn(emu.Dial, 1)
				case lastMemory:
					f.Turn(emu.Dial, -1)
				default:
					f.Put(emu.Keys, keys[0])
				}
				keys = keys[1:]
			}
		}
		f.Send()
	})
	f.OnDelay = func(int) { seen = append(seen, f.Look()) }
	f.Call(page)
	f.OnDelay = func(int) {}
	hook.Remove()
	check.Equal(f.T, len(keys), 0)
	return seen
}

func TestChoosingAMemoryHasStocksScreen(t *testing.T) {
	t.Parallel()
	const toUse, toSave = 0x0800CC98, 0x0800CEF4
	for _, key := range []int{KeyMW, KeyExit} { // they print into it, so they get it, and then the view is back
		var seen [2][]*emu.Picture
		for n, view := range []int{FocusOff, FocusOn} {
			f := NewFocus(t, FocusView{View: view})
			f.Frames(3)
			seen[n] = inPage(f, toUse) // there is none yet
			f.Frames(3)
			for _, page := range [][]int{{toSave, key}, {toSave, KeyMW}, {toUse, key}} {
				seen[n] = append(seen[n], inPage(f, page[0], page[1:]...)...)
				check.That(t, !f.Shown(), "the view is there")
				f.Frames(3)
				check.Equal(t, f.Shown(), view == FocusOn)
				if f.Shown() {
					f.Whole()
					check.Equal(t, f.Says(51, 2, 5, emu.Small, AnyInk), "15WPM")
				}
			}
		}
		check.That(t, len(seen[0]) == len(seen[1]) && len(seen[0]) > 8, "there are %d and %d pictures", len(seen[0]), len(seen[1]))
		for n, a := range seen[0] {
			b := seen[1][n]
			// without the needle: it rises slowly, and has just begun
			check.That(t, samePart(a, b, 0, 0, emu.WIDTH, 57) && samePart(a, b, 0, 69, emu.WIDTH, ScopeTop) && !a.Blank(0, 0, emu.WIDTH, 57), "picture %d is another one", n)
		}
	}
}

const (
	nextMemory = -1
	lastMemory = -2
)

// Stock has a tiny E in a box behind the number of a memory that is free, on the page for saving one.
func TestAFreeMemoryIsEmpty(t *testing.T) {
	t.Parallel()
	const toSave = 0x0800CEF4
	for _, view := range []int{FocusOff, FocusOn} {
		f := NewFocus(t, FocusView{View: view})
		f.Frames(3)
		before := f.Look()
		is := func(p *emu.Picture, want string) {
			t.Helper()
			says := emu.Reader{Picture: p, T: t}.Text(48, 41, 5, emu.Small)
			check.That(t, strings.TrimSpace(says.Text) == want && (want == "" || Same(says.Inks[0], 0x808080)), "it says %v", says)
			check.That(t, p.Blank(41, 40, 48, 49), "stock's sign is there")
		}
		seen := inPage(f, toSave, KeyExit)
		is(seen[0], "EMPTY")
		f.Frames(3)
		check.That(t, samePart(f.LCD, before, 0, 0, emu.WIDTH, FocusTop), "something is left of it")
		inPage(f, toSave, KeyMW) // now there is one
		f.Frames(3)
		check.That(t, samePart(f.LCD, before, 0, 0, emu.WIDTH, FocusTop), "something is left of it")
		seen = inPage(f, toSave, nextMemory, nextMemory, lastMemory, lastMemory, nextMemory, KeyExit)
		for n, want := range []string{"", "EMPTY", "EMPTY", "EMPTY", "", "EMPTY"} { // 0, 1, 2, 1, 0, 1
			is(seen[n], want)
		}
		f.Frames(3)
		check.That(t, samePart(f.LCD, before, 0, 0, emu.WIDTH, FocusTop), "something is left of it")
	}
}

func TestNothingIsLeftBehind(t *testing.T) {
	t.Parallel()
	for seed := range 8 { // whatever one does, the screen is what it would be if it were painted now
		check.Each(t, seed, func(t *testing.T) { anything(t, seed) })
	}
}

func anything(t *testing.T, seed int) {
	r := emu.Rand(seed)
	between := func(low, high int) int { return low + r.IntN(high-low) }
	knobs := []int{1, 2, OnSpeed, OnSpan, 5, OnRIT, OnXIT, OnWidth, OnCenter, OnTone, OnCWVolume, OnLow}
	f := NewFocus(t, FocusView{NoDecoder: seed%2 == 0, Filter: knobs[r.IntN(len(knobs))], Filters: FilterKind(r.IntN(2))})
	names := strings.Fields("NR NB PK NF PRE ATT A-S A-F A-- SPL TUN LCK PHN MSG KEY BAT BK")
	offset := func() int { return 2 * between(-250, 250) * b2i(r.IntN(3) > 0) }
	acts := []func(){
		func() { f.Filter(between(-6, 7)) }, func() { f.Press(KeyFilter) }, func() { f.Volume(between(-5, 6)) }, func() { f.Press(KeyVolume) },
		func() { f.Tune(between(-30, 30)) }, func() { f.Press(KeyDial) }, func() { f.Rest(between(10, 3000)) },
		func() {
			text := ""
			for range 4 {
				text += string("ETAN5 \x01\x05"[r.IntN(8)])
			}
			f.HearFast(text, 1, r.IntN(2) == 0)
		},
		func() { f.PutHalf(Offsets, offset(), offset()) }, func() { set(f, names[r.IntN(len(names))], r.IntN(2) == 0) }, func() { f.Flag(FlagDecoder, r.IntN(4) > 0) },
		func() { f.PutByte(Zoom, between(40, 56)) }, func() { f.SetMode(0, []int{CW, CW, CWR}[r.IntN(3)]) }, func() { f.PutByte(CWView, 1|2*r.IntN(2)) },
		func() { f.Station = between(-200, 200) }, func() { f.Station = NoStation },
	}
	for range 60 {
		f.TX = r.Float64() < 0.15
		for x := range f.Levels {
			f.Levels[x] = r.IntN(37)
		}
		acts[r.IntN(len(acts))]()
		if f.TX {
			f.Power, f.SWR = r.IntN(200), r.IntN(60)
		} else {
			f.Signal = between(130, 250)
		}
		f.Frames(between(1, 4))
		f.Power, f.SWR, f.Signal = -1, -1, 0xB0
		check.That(t, f.Shown(), "the view is gone")
		f.Whole()
	}
}
