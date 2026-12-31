// Package focus has the tests of CW Focus, the head's own screen for CW.
package focus

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// When it is there, and what is on it above the waterfall.

const (
	keyPOW    = 0x84
	keyKEY    = 0x82
	drawAll   = 0x0800C170
	newScreen = 0x12F // for Redraw
	unlit     = 0x282424
	filterAt  = 0x20000014 // tables of the filters
)

func name(v ...any) string { return fmt.Sprint(v...) }

func samePart(a, b *emu.Picture, left, top, right, bottom int) bool {
	for y := top; y < bottom; y++ {
		if !slices.Equal(a[y][left:right], b[y][left:right]) {
			return false
		}
	}
	return true
}

// pair has CW Focus on one radio, and stock's screen on the other.
func pair(t *testing.T, v FocusView) (focus, plain *Focus) {
	t.Helper()
	return NewFocus(t, v), NewFocus(t, v.Off())
}

func TestNothingChangesWhenItIsOffOrInOtherModes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ view, mode int }{{FocusOff, CW}, {FocusOff, CWR}, {FocusOn, AM}, {FocusOn, USB}} { // as a firmware that does not have it
		check.Each(t, name(c), func(t *testing.T) {
			pictures, words := [2][]*emu.Picture{}, [2]int{}
			others := []string{"scroll-head", "menu-head", "usual-head", "tuner-head", "vfo-head"} // they need it, or need one that does
			for n, patches := range [][]string{emu.HeadPatches(others...), emu.HeadPatches(append(others, "cwview-head")...)} {
				f := NewFocus(t, FocusView{View: c.view, Mode: c.mode, Filter: OnSpeed, RIT: 30, Bits: FlagNB, Patches: patches})
				r := emu.Rand(3)
				look := func() { pictures[n] = append(pictures[n], f.Look()) }
				for _, act := range []func(){
					func() { f.HearFast("CQ CQ DE K1ABC", 3, false) }, func() { f.Filter(3) }, func() { f.Rest(16000) }, func() { f.Volume(-4) },
					func() { f.Press(KeyFilter) }, func() { f.Filter(-3) }, func() { f.Tune(40) }, func() { f.Rest(5000) },
				} {
					act()
					look()
					for x := range f.Levels {
						f.Levels[x] = r.IntN(37)
					}
					f.Frames(3)
					look()
				}
				f.TX = true
				f.Frames(3)
				look()
				f.TX = false
				words[n] = f.Word(Redraw)
				f.PutHalf(0x20000286, 0)
				f.Passes(1)
				look()
				check.That(t, !f.Shown() && f.Byte(WantsCW) == 0, "it is there, or the main unit is asked for something")
			}
			check.Equal(t, words[0], words[1])
			for n, p := range pictures[0] {
				check.That(t, *p == *pictures[1][n], "picture %d is another one", n)
			}
		})
	}
}

func TestTheScreenFollowsTheMode(t *testing.T) {
	t.Parallel()
	f, plain := pair(t, FocusView{}) // CW and CWR look like this, and each of the others as in a radio where it is off
	for _, mode := range []int{CWR, USB, CW, LData, CWR, CW, FM, CW} {
		for _, each := range []*Focus{f, plain} {
			each.SetMode(0, mode)
			each.Put(Redraw, each.Word(Redraw)|newScreen)
			each.Frames(2)
			each.Write(Waterfall, make([]byte, 0x12C0))
			each.Frames(3)
		}
		check.Equal(t, f.Shown(), mode == CW || mode == CWR)
		check.Equal(t, f.Byte(WantsCW) == 1, f.Shown())
		if !f.Shown() {
			check.That(t, *f.LCD == *plain.LCD, "mode %d is not as usual", mode)
			continue
		}
		check.Equal(t, f.Says(30, 2, 3, emu.Small, InGray), map[int]string{CW: "CW ", CWR: "CWR"}[mode])
		f.Whole()
	}
}

func TestTheMenuSwitchesItOnAndOff(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{}.Off())
	f.Set("CW Focus", 1)
	f.Frame()
	check.That(t, f.Shown(), "it is off")
	check.Equal(t, f.Says(51, 2, 5, emu.Small, AnyInk), "15WPM")
	f.Whole()
	f.Set("CW Focus", -1)
	f.Frame()
	off := NewFocus(t, FocusView{}.Off())
	off.In("CW Focus")
	off.Frame()
	check.That(t, !f.Shown() && samePart(f.LCD, off.LCD, 0, 0, emu.WIDTH, ScopeTop), "something is left")
}

func TestWhatWasNeverSavedIsOff(t *testing.T) {
	t.Parallel()
	for _, junk := range []int{2, 4, 5, 0x7F, 0xFF} {
		check.That(t, !NewFocus(t, FocusView{View: junk}).Shown(), "%#x is on", junk)
	}
}

func TestTheMenuChoosesTheStyleOfTheText(t *testing.T) {
	t.Parallel()
	// Thin is what a radio has that never saved it, also when CW Focus is switched on for the first time. The two choices leave each other alone.
	f := NewFocus(t, FocusView{View: 0xFF})
	is := func(shown bool, saved int) {
		t.Helper()
		f.Frame()
		check.Equal(t, f.Shown(), shown)
		check.Equal(t, f.Byte(CWView), saved)
	}
	f.Set("CW Focus", 1)
	f.Hear("CQ CQ")
	is(true, FocusThin)
	check.Equal(t, thin(f).text[16:], "CQ CQ")
	f.Set("Decoder Style", 1)
	is(true, FocusOn)
	check.Equal(t, f.Words(), [2]string{"", "CQ CQ"}) // nothing is lost
	f.Whole()
	f.Hear(" DE")
	f.Set("CW Focus", -1)
	is(false, FocusOff)
	f.Set("CW Focus", 1)
	is(true, FocusOn)
	f.Set("Decoder Style", -1)
	is(true, FocusThin)
	f.Whole()
}

// ---- what is on it ----

func TestTheLineAtTheTop(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	for _, c := range []struct {
		vfo, mode, speed int
		letter, says     string
	}{{0, CW, 15, "A", "CW "}, {1, CWR, 5, "B", "CWR"}, {0, CWR, 48, "A", "CWR"}} {
		f.PutByte(Settings+0x36, c.vfo)
		f.SetMode(c.vfo, c.mode)
		f.PutByte(Settings+AtSpeed, c.speed)
		f.Frame()
		check.Equal(t, f.Says(21, 2, 1, emu.Small, InAmber), c.letter)
		check.Equal(t, f.Says(30, 2, 3, emu.Small, InGray), c.says)
		check.Equal(t, f.Says(51, 2, 5, emu.Small, InWhite), fmt.Sprintf("%2dWPM", c.speed))
		check.Equal(t, f.Says(84, 2, 5, emu.Small, InBlue), "W500 ")
		f.Whole()
	}
	f.Flag(FlagMemory, true)
	f.PutByte(Settings+0x35, 7)
	f.Frame()
	check.Equal(t, f.Says(19, 2, 2, emu.Tiny, InAmber), "07")
	f.Whole()
}

func TestTheWidthOfTheFilterIsTheOtherWayRoundWhileTheKnobSetsIt(t *testing.T) {
	t.Parallel()
	f, says := NewFocus(t, FocusView{}), ""
	f.Press(KeyFilter)
	check.Equal(t, f.Byte(FilterActive), 1)
	check.Equal(t, f.SaysOn(84, 2, 4, emu.Small, InBlack, InBlue), "W500")
	for _, clicks := range []int{3, 12, -14} {
		f.Filter(clicks)
		width, _ := f.Passband()
		says = fmt.Sprintf("W%d", width)
		check.Equal(t, f.SaysOn(84, 2, len(says), emu.Small, InBlack, InBlue), says)
		check.That(t, f.LCD.Blank(84+6*len(says), 1, 115, 11), "something is behind it")
		f.Whole()
	}
	f.Hold(KeyFilter)
	f.Frame()
	check.Equal(t, f.Says(84, 2, 5, emu.Small, InBlue)[:len(says)], says)
	check.That(t, f.LCD.Blank(83, 1, 115, 2), "it is still the other way round")
	f.Whole()
}

func TestTheBattery(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	says := func(want string, ink int) { t.Helper(); check.Equal(t, f.Says(117, 2, 5, emu.Small, ink), want) }
	says("13.2V", InWhite)
	f.Volts = 129
	f.Frame()
	says("13.2V", InWhite) // it is not read all the time
	f.Frames(30)
	says("12.9V", InWhite)
	f.Volts = 119
	f.Frames(400)
	says("11.9V", InAmber)
	f.Volts = 98
	f.Frames(400)
	says(" 9.8V", InRed)
}

func TestTheFrequencyIsStocks(t *testing.T) {
	t.Parallel()
	for _, hz := range []int{14_061_500, 14_012_340, 7_030_120, 1_810_000, 29_600_990} {
		check.Each(t, hz, func(t *testing.T) {
			f, plain := pair(t, FocusView{Freq: hz})
			for _, each := range []*Focus{f, plain} {
				each.PutByte(Settings+0x34, 2)
				each.PutByte(More, 2<<2)
				each.Frames(3)
				each.Tune(3)
				each.Frame()
			}
			check.That(t, samePart(f.LCD, plain.LCD, 21, 12, 96, 37) && !f.LCD.Blank(21, 12, 96, 37), "it is not the same")
		})
	}
}

// bar is the meter at the right: 42 segments, from the bottom up. The colors are those of a column in it.
const (
	barLeft  = 150
	barRight = 159
	segments = 42
)

func segment(f *Focus, i, column int) uint16 { return f.LCD[125-3*i][barLeft+column] }

// lit says which segments are, in a column of the bar.
func lit(f *Focus, column int, like func(c uint16) bool) (on []int) {
	for i := range segments {
		if like(segment(f, i, column)) {
			on = append(on, i)
		}
	}
	return on
}

func isLit(c uint16) bool   { return c != 0 && !Same(c, unlit) }
func isWhite(c uint16) bool { return Same(c, InWhite) }

func TestTheStrength(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dbm      int
		says     string
		segments int
	}{{-73, "S9", 21}, {-79, "S8", 18}, {-85, "S7", 16}, {-121, "S1", 1}, {-127, "S1", 0}, {-68, "S9+10", 23}, {-63, "S9+10", 25}, {-53, "S9+20", 29},
		{-33, "S9+40", 38}, {-13, "S9+50", 42}} {
		check.Each(t, c.dbm, func(t *testing.T) {
			f := NewFocus(t, FocusView{})
			f.Signal = c.dbm + 256
			f.Frames(40)
			on := lit(f, 0, isLit)
			check.Equal(t, f.Strength(InWhite), c.says)
			check.Between(t, len(on), c.segments-1, c.segments+1)
			for n, i := range on {
				check.Equal(t, i, n, "there is a gap")
				want := InGreen
				if i >= 33 {
					want = InRed
				} else if i >= 21 {
					want = InAmber
				}
				check.That(t, Same(segment(f, i, 0), want), "segment %d has another color", i)
			}
			for y := 1; y < 127; y++ {
				check.That(t, f.LCD.All(barLeft, y, barRight, y+1, f.LCD[y][barLeft]), "row %d has two colors", y)
				check.That(t, y%3 != 1 || f.LCD[y][barLeft] == 0, "there is no gap in row %d", y)
			}
			f.Whole()
		})
	}
}

func TestTheStrengthStaysForAMomentAndThenFalls(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{}) // between dits one could not read it otherwise
	f.Signal = 256 - 73
	f.Frames(3)
	f.Signal = 256 - 121
	f.Frames(5)
	check.Equal(t, f.Strength(InWhite), "S9")
	held := lit(f, 2, isWhite)
	check.That(t, len(held) == 1 && (held[0] == 20 || held[0] == 21), "it holds %v", held)
	check.That(t, Same(segment(f, 12, 2), unlit), "the bar has not fallen")
	f.Frames(30)
	check.Equal(t, f.Strength(InWhite), "S1")
	check.That(t, slices.IndexFunc(lit(f, 2, isWhite), func(i int) bool { return i >= 2 }) < 0, "something is still held")
}

func TestWhileItSends(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		power, swr   int
		watts, ratio string
		color        int
	}{{100, 3, "10W", "SWR 1.2", InAmber}, {50, 0, "5.0W", "SWR 1.0", InAmber}, {4, 0, "0.4W", "SWR 1.0", InAmber}, {199, 44, "20W", "SWR 4.0", InRed},
		{96, 22, "9.6W", "SWR 2.5", InAmber}} {
		check.Each(t, c.watts, func(t *testing.T) {
			f := NewFocus(t, FocusView{})
			f.Station = 30
			f.Frames(8)
			f.TX, f.Power, f.SWR = true, c.power, c.swr
			f.Frames(3)
			check.Equal(t, []string{f.Strength(InAmber), f.FirstRow(c.color), f.SecondRow(AnyInk)}, []string{c.watts, c.ratio, ""})
			check.That(t, f.LCD.Blank(24, 39, 96, 43), "the tuning line is there")
			power, swr := len(lit(f, 0, func(c uint16) bool { return Same(c, InAmber) })), lit(f, 7, func(c uint16) bool { return !Same(c, unlit) })
			check.Between(t, power, c.power*segments/200-1, c.power*segments/200+1)
			check.Between(t, len(swr), c.swr*segments/44-1, c.swr*segments/44+1)
			for i := range min(14, c.swr*segments/44) {
				check.That(t, Same(segment(f, i, 7), InGreen), "segment %d of the SWR is not green", i)
			}
			check.That(t, f.LCD.Blank(barLeft+5, 1, barLeft+6, 127), "there is no gap between the two bars")
			f.Whole()
			f.Power, f.SWR = 0, 0 // between two dits
			f.Frames(3)
			check.Equal(t, []string{f.Strength(InAmber), f.FirstRow(AnyInk)}, []string{c.watts, c.ratio})
			f.TX, f.Power, f.SWR = false, -1, -1
			f.Frame()
			check.Equal(t, f.Strength(InWhite), "S8")
			check.That(t, Same(segment(f, 0, 7), InGreen), "the bar is not that of the signal again")
			f.Whole()
		})
	}
}

func TestWhatIsSentElsewhere(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		rit, xit, split int
		first, second   string
		ink             int
	}{
		{0, 0, 0, "", "", AnyInk}, {120, 0, 0, "", "RIT +120", InBlue}, {0, -50, 0, "", "XIT -50", InAmber}, {-500, 490, 0, "RIT -500", "XIT +490", InAmber},
		{0, 0, 14_063_000, "", "TX 63.00", InAmber}, {30, 0, 14_063_000, "RIT +30", "TX 63.00", InAmber}, {0, 20, 14_063_000, "", "TX 63.02", InAmber},
		{0, 0, 14_005_120, "", "TX 05.12", InAmber}, {0, 0, 7_005_120, "", "7.005.12", InAmber},
	} {
		check.Each(t, c.second, func(t *testing.T) {
			f := NewFocus(t, FocusView{RIT: c.rit, XIT: c.xit})
			f.Flag(FlagSplit, c.split != 0)
			f.Put(Settings+16+AtFreq, max(c.split, 14_061_500*b2i(c.split == 0)))
			f.Frame()
			check.Equal(t, f.FirstRow(InBlue), c.first)
			if c.second == "7.005.12" { // another band
				check.Equal(t, f.Says(147-4*8, 35, 8, emu.Tiny, c.ink), c.second)
			} else {
				check.Equal(t, f.SecondRow(c.ink), c.second)
			}
			f.Whole()
		})
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestTheOtherVFOIsShownWhileItSendsWithSplit(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{Bits: FlagSplit})
	f.Put(Settings+16+AtFreq, 14_063_000)
	f.Frames(2)
	before := f.Look()
	f.TX = true
	f.PutByte(0x200071D0, 1)
	f.Frames(2)
	other := NewFocus(t, FocusView{Freq: 14_063_000, Bits: FlagMemory}) // a frequency without a box around a digit
	check.Equal(t, f.Says(21, 2, 1, emu.Small, AnyInk), "B")
	check.That(t, !samePart(before, f.LCD, 21, 12, 96, 37) && samePart(f.LCD, other.LCD, 21, 14, 85, 34), "it is not the frequency of B")
}

// ---- the tuning line ----

// mark is where the mark is, from the middle, and its color.
type mark struct {
	at  int
	ink uint16
}

func markOf(f *Focus) (m mark, there bool) {
	f.T.Helper()
	const left, right = 24, 96
	row := f.LCD[39][left:right]
	check.That(f.T, slices.Equal(row, f.LCD[42][left:right]) && slices.Equal(f.LCD[40][left:right], f.LCD[41][left:right]), "the line is not even")
	isGray := func(c uint16) bool { return Same(c, InGray) }
	if isGray(row[36]) && Count(row, func(c uint16) bool { return c != 0 }) == 1 {
		return m, false
	}
	place := Where(row, func(c uint16) bool { return c != 0 && !isGray(c) })
	for _, x := range place {
		check.Equal(f.T, row[x], row[place[0]], "it has two colors")
	}
	first, last := place[0], place[len(place)-1]
	if m.at = first + 1; last < 36 || len(place) == 3 {
		m.at = last - 1
	}
	return mark{m.at - 36, row[first]}, true
}

func markAt(f *Focus) int {
	f.T.Helper()
	m, there := markOf(f)
	check.That(f.T, there, "there is no mark")
	return m.at
}

func noMark(f *Focus) {
	f.T.Helper()
	_, there := markOf(f)
	check.That(f.T, !there, "there is a mark")
	check.Equal(f.T, f.FirstRow(AnyInk), "")
}

func TestTheLineShowsHowFarAStationIsAway(t *testing.T) {
	t.Parallel()
	for mode, sign := range map[int]int{CW: 1, CWR: -1} {
		f := NewFocus(t, FocusView{Mode: mode})
		noMark(f)
		for _, c := range []struct {
			off  int
			says string
		}{{0, "TUNED"}, {4, "TUNED"}, {-60, "-60 HZ"}, {100, "+100 HZ"}, {250, "+250 HZ"}, {-24, "-24 HZ"}, {-499, "-499 HZ"}} {
			f.Station = c.off * sign
			f.Frames(6)
			m, _ := markOf(f)
			check.Near(t, float64(m.at), max(-35, min(35, float64(c.off)*0.35)), 1, c.off)
			check.Equal(t, f.FirstRow(AnyInk), c.says)
			if away := max(c.off, -c.off); away <= 8 {
				check.That(t, Same(m.ink, InGreen), "it is not green at %d Hz", c.off)
			} else if away >= 51 {
				check.That(t, Same(m.ink, InAmber), "it is not amber at %d Hz", c.off)
			}
			f.Whole()
		}
	}
}

func TestTheMarkMovesAsSoonAsTheDialDoes(t *testing.T) {
	t.Parallel()
	// The main unit needs a moment for its next answer, and the last one is about where the dial was.
	f := NewFocus(t, FocusView{})
	says := func(want string) { t.Helper(); check.Equal(t, f.FirstRow(AnyInk), want) }
	f.Station = 100
	f.Frames(6)
	before := markAt(f)
	f.Tune(5)
	f.Frame() // 50 Hz nearer
	check.Between(t, markAt(f), 16, 18)
	check.That(t, before > 18, "it was at %d", before)
	says("+50 HZ")
	f.Frames(2) // still 100
	says("+50 HZ")
	f.Station = NoStation
	f.Frames(10)
	says("+50 HZ")
	f.Station = 50
	f.Frames(2)
	says("+50 HZ")
	f.Station = NoStation
	f.Frames(35)
	noMark(f)
}

func TestAStationThatIsOutOfReachIsNotShown(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Station = 100
	f.Frames(6)
	f.Put(Settings+AtFreq, 14_071_000)
	f.Frame()
	noMark(f)
}

func TestItStaysForAMomentWhenTheStationPauses(t *testing.T) {
	t.Parallel()
	for _, nothing := range []int{NoStation, NotYet} {
		f := NewFocus(t, FocusView{})
		f.Station = 40
		f.Frames(8)
		place := markAt(f)
		f.Station = nothing
		f.Frames(26)
		check.Equal(t, markAt(f), place)
		check.Equal(t, f.FirstRow(AnyInk), "+40 HZ")
		f.Frames(6)
		noMark(f)
		f.Whole()
	}
}

func TestItDoesNotTremble(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Station = 40
	f.Frames(8)
	before := f.Look()
	for _, off := range []int{41, 39, 42, 38, 40} {
		f.Station = off
		f.Frame()
		check.That(t, samePart(f.LCD, before, 0, 39, emu.WIDTH, 43), "%d Hz moves it", off)
		check.Equal(t, f.FirstRow(AnyInk), "+40 HZ")
	}
}

func TestTheLightForTheKey(t *testing.T) {
	t.Parallel()
	f, seen := NewFocus(t, FocusView{}), []int{}
	f.Stub(0x08005980, func([4]int) int { seen = append(seen, 1); return 0 })
	f.Stub(0x0800597C, func([4]int) int { seen = append(seen, 0); return 0 })
	for _, on := range []bool{false, true, false} {
		f.TX = on
		f.Frame()
	}
	check.That(t, seen[len(seen)-1] == 0 && slices.Contains(seen, 1), "it goes %v", seen)
}

func TestTheFrequencyIsAmberWhereItMustNotSend(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{Freq: 14_025_100}) // with XIT, too, which the frequency itself does not show
	f.PutByte(More, 2<<2)
	f.Frames(2)
	part := func(ink int) *emu.Picture {
		p := &emu.Picture{}
		for y, row := range OnlyInk(f.LCD, ink) {
			if y >= 12 && y < 39 {
				copy(p[y][24:97], row[24:97])
			}
		}
		return p
	}
	fine := part(InWhite)
	check.That(t, *fine != emu.Picture{} && *part(InAmber) == emu.Picture{}, "it is not white")
	f.PutHalf(Settings+0x56, -400)
	f.Frames(2)
	check.That(t, *part(InAmber) == *fine, "it is not amber")
	f.Whole()
}

func TestPaintingTakesLessTimeThanStocks(t *testing.T) {
	t.Parallel()
	for _, view := range []int{FocusOn, FocusThin} {
		type times struct{ most, quiet, all float64 }
		took := func(view int) (out times) {
			f := NewFocus(t, FocusView{View: view})
			clock, r := f.Clock(func(int) {}, 0x2000B000, 1), emu.Rand(6)
			ms := func() float64 { start := clock.Us(); f.Call(drawAll); return (clock.Us() - start) / 1000 }
			for _, c := range "KF1BER" { // and a new letter
				for x := range f.Levels {
					f.Levels[x] = r.IntN(36)
				}
				f.HearBeside(string(c), false)
				f.Own = 0
				f.Send()
				out.most = max(out.most, ms())
			}
			out.quiet = ms()
			if view != FocusOff {
				f.PutByte(FocusRAM, 0)
				out.all = ms()
			}
			return out
		}
		focus, stock := took(view), took(FocusOff)
		check.That(t, focus.most < 20 && stock.most > 35 && focus.quiet < 1 && focus.all < 75, "it takes %+v ms, stock %+v", focus, stock)
	}
}

func TestItStaysInItsMemory(t *testing.T) {
	t.Parallel()
	const first, news, last = 0x200098AC, 0x200098BC, 0x2000AC00 // behind the heap and where the scope is; saved-head has four bytes there
	for _, view := range []int{FocusOn, FocusThin} {             // and it does not need more of the stack than the rest of the firmware does
		f := NewFocus(t, FocusView{View: view})
		f.Stack = 0x2000BFF8
		clean := slices.Repeat([]byte{0xA5}, last-first)
		f.Write(first, clean)
		f.Hear("CQ CQ DE K1ABC K1ABC")
		f.Volume(1)
		f.Press(KeyFilter)
		f.Filter(3)
		f.Frames(2)
		set(f, "LCK", true)
		f.PutByte(FocusRAM, 0)
		f.Frames(2)
		check.Equal(t, append(f.Read(first, news-first), f.Read(news+4, last-news-4)...), clean[4:])
	}
}
