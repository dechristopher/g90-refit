package knobs

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// User define 3 to 7: what holding the MW, A/B, PRE, CMP and NB buttons does.

const (
	flagsAt  = Settings + AtFlags
	typeAt   = Settings + AtKeyType
	modeAt   = Settings + AtMode
	zoomAt   = Settings + 0x58
	lastZoom = Settings + 0x5F
	wattsAt  = Settings + 0x2C
)

var (
	// showing are the functions that show something for 3 s; the notch has tests of its own
	showing   = with(all(DoNotchOnOff, DoAutoTune), with(all(DoBreakIn, DoSpan), DoSplit, DoLowPower)...)
	modeNames = []string{"LSB", "L-D", "USB", "U-D", "CW", "CWR", "NFM", "AM"}
	names     = []string{"Break-In", "Filter Mode", "Noise Blanker", "Sideband", "Key Type", "RIT/XIT", "Span Wide", "Notch", "Notch On/Off",
		"Peak Filter", "CW Auto Tune", "Digital NR", "Auto Notch", "CW Focus", "Split", "Daylight", "Low Power", "Favorites"}
)

// lsb is a mode for a view: 0 would be CW there.
func lsb(mode int) int {
	if mode == LSB {
		return Bare
	}
	return mode
}

func eachButton(t *testing.T, f func(t *testing.T, key int)) {
	t.Helper()
	for n, key := range HeldButtons {
		check.Each(t, ButtonNames[n], func(t *testing.T) { f(t, key) })
	}
}

type change = map[int]byte

func changed(d *Buttons, before Config, want change) {
	d.T.Helper()
	check.Equal(d.T, Changes(d.Config(), before), want)
}

func TestEachOneChangesItsOwnSettingAndSaysSo(t *testing.T) {
	t.Parallel()
	type state struct {
		title, text string
		change
	}
	steps := map[int][]state{
		DoBreakIn:    {{"BREAK-IN", "OFF", change{0x26: 2}}, {"BREAK-IN", "ON", change{}}},
		DoNB:         {{"NB", "ON", change{0x24: 0x10}}, {"NB", "OFF", change{}}},
		DoFilterMode: {{"FILTER", "Edges", change{0x5C: 2}}, {"FILTER", "Stock", change{0x5C: 0}}, {"FILTER", "Simple", change{}}},
		DoSideband:   {{"MODE", "CWR", change{9: 5}}, {"MODE", "CW", change{}}},
		DoKeyType:    {{"KEY TYPE", "PADDLE L", change{0x3D: 1}}, {"KEY TYPE", "PADDLE R", change{0x3D: 2}}, {"KEY TYPE", "STRAIGHT", change{}}},
		DoSplit:      {{"SPLIT", "ON", change{0x24: 2}}, {"SPLIT", "OFF", change{}}},
		DoLowPower:   {{"POWER", "1 W", change{0x2C: 1}}, {"POWER", "10 W", change{}}},
	}
	eachButton(t, func(t *testing.T, key int) {
		for n, states := range steps {
			d := NewButton(t, key, n, simple)
			d.PutByte(typeAt, d.Byte(typeAt)&^3)
			d.PutByte(wattsAt, 10)
			d.Passes(2)
			before := d.Config()
			for _, s := range slices.Concat(states, states) {
				d.Hold(key)
				now := Changes(d.Config(), before)
				if v, ok := now[AtKeyType]; ok {
					now[AtKeyType] = v & 3
				}
				check.Equal(t, now, s.change)
				d.MustShow(s.title, s.text)
			}
			check.Equal(t, len(d.Stock), 0) // letting go did not write a memory or swap the VFOs
		}
	})
}

const (
	keyPage  = 0x20006D1D // what the KEY button sets now
	keyTurns = 0x0800BA6C
)

func TestTheSameAsStockDoesIt(t *testing.T) {
	// Break-in, the key type and the noise blanker against stock's own functions for them, picture included.
	t.Parallel()
	for n, page := range map[int]int{DoBreakIn: 3, DoKeyType: 1, DoNB: 0} {
		for turns := 1; turns < 5; turns++ {
			check.Each(t, named(n, turns), func(t *testing.T) {
				ours, stock := NewButtons(t, simple, n), NewButtons(t, simple)
				for _, d := range []*Buttons{ours, stock} {
					d.PutByte(typeAt, 0x64) // MODE-B and a dash ratio, in the same byte as the key type
				}
				for range turns {
					ours.Hold(KeyMW)
					if page == 0 {
						stock.Call(0x0800AA88, 1)
					} else {
						stock.PutByte(keyPage, page)
						stock.Call(keyTurns, 1)
					}
					stock.Passes(2)
				}
				check.Equal(t, ours.Config(), stock.Config())
				ours.Ms(30100)
				stock.Ms(30100)
				check.That(t, *ours.Screen() == *stock.Screen(), "the screens differ")
			})
		}
	}
}

func TestTheWindowsOfTheKeyButtonHaveTheNewNames(t *testing.T) {
	// KEY four and five times. Everything else is stock's own.
	t.Parallel()
	d := NewButtons(t, simple, DoBreakIn)
	for _, c := range []struct {
		page, turn  int
		title, text string
	}{{3, 1, "Break-In", "OFF"}, {3, 1, "Break-In", "ON"}, {4, 1, "BK Delay", "300 ms"}, {4, -1, "BK Delay", "200 ms"}} {
		d.PutByte(keyPage, c.page)
		d.Call(keyTurns, c.turn)
		d.Passes(2)
		d.MustShow(c.title, c.text)
	}
}

// As on the main screen: FM with 5 kHz of deviation is not called NFM.
func TestTheWindowSaysFMWhenItIsWide(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		fm, hz int
		want   string
	}{{0x40, 29_600_000, "FM"}, {0, 29_600_000, "NFM"}, {0x40, 28_990_000, "NFM"}} {
		d := NewButtons(t, TwoView{Mode: FM}, DoSideband)
		d.Main = Version() // in all frames from now on, and in the last one
		d.PutHalf(MainNumber, d.Main)
		d.PutHalf(OurSaved+84, c.fm)
		for vfo := range 2 {
			d.Put(Settings+AtFreq+16*vfo, c.hz)
		}
		d.Passes(3) // the new name on the main screen comes with the filter's icon, which is where the window is
		d.Hold(KeyMW)
		d.MustShow("MODE", c.want)
	}
}

func TestSideband(t *testing.T) {
	t.Parallel()
	const modeKey = 0x28
	other := []int{USB, UData, LSB, LData, CWR, CW, FM, AM}
	for mode := range 8 {
		check.Each(t, modeNames[mode], func(t *testing.T) {
			v := TwoView{Mode: lsb(mode)}
			d := NewButtons(t, v, DoSideband)
			v.Filter, v.Volume = OnSpeed, OnSpeed
			byButton := NewTwo(t, v)
			for _, want := range []int{other[mode], mode} {
				d.Hold(KeyMW)
				check.Equal(t, []int{d.Byte(modeAt), d.Byte(modeAt + 16)}, []int{want, mode}) // the other VFO keeps its own
				d.MustShow("MODE", modeNames[want])
				for byButton.Byte(modeAt) != want {
					byButton.Press(modeKey)
				}
				d.Ms(3100)
				check.Equal(t, d.Config(), byButton.Config())
				check.Equal(t, d.Windows(), byButton.Windows())
				check.That(t, d.Icon() == byButton.Icon(), "the filter's icon is another one")
				check.That(t, slices.Equal(d.LCD[:55], byButton.LCD[:55]), "something above the S-meter is different")
			}
		})
	}
}

func TestSidebandOnTheSecondVFO(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, simple, DoSideband)
	d.Press(KeyAB)
	d.Hold(KeyMW)
	check.Equal(t, []int{d.Byte(modeAt), d.Byte(modeAt + 16)}, []int{CW, CWR})
	check.Equal(t, d.Stock, []string{"A/B"})
}

func offsets(d *Buttons, rit, xit int) {
	d.T.Helper()
	check.Equal(d.T, []int{d.RIT(), d.XIT()}, []int{rit, xit})
}

// setOffsets on the dial, as the operator does it.
func setOffsets(d *Buttons, rit, xit int) {
	d.T.Helper()
	if rit != d.RIT() {
		d.Hold(KeyDial)
		d.Tune(rit - d.RIT())
		d.Press(KeyDial)
	}
	if xit != d.XIT() {
		d.Press(KeyFunc)
		d.Hold(KeyDial)
		d.Tune(xit - d.XIT())
		d.Press(KeyDial)
	}
	offsets(d, rit, xit)
	check.Equal(d.T, d.Word(PopupOf), 0)
}

// scale is where the offsets are shown.
func scale(p *emu.Picture) [][emu.WIDTH]uint16 { return p[70:85] }

func TestRITAndXITOffAndBack(t *testing.T) {
	t.Parallel()
	eachButton(t, func(t *testing.T, key int) {
		for _, c := range [][2]int{{250, 0}, {0, -300}, {-50, 0}, {250, -300}, {120, 120}, {-500, 500}, {1, 0}, {0, -1}} {
			check.Each(t, c, func(t *testing.T) {
				d := NewButton(t, key, DoOffsets, simple)
				setOffsets(d, c[0], c[1])
				d.Ms(100)
				before, screen, plain := d.Config(), d.Screen(), NewButton(t, key, DoOffsets, simple).Screen()
				for range 2 {
					d.Hold(key)
					offsets(d, 0, 0)
					for at := range Changes(d.Config(), before) {
						check.Between(t, at, 0x54, 0x57)
					}
					d.MustShow("RIT/XIT", "OFF")
					check.That(t, slices.Equal(scale(d.Screen()), scale(plain)), "a label is left, or a second line")
					d.Hold(key)
					check.Equal(t, d.Config(), before)
					d.MustShow("RIT/XIT", "ON")
					check.That(t, slices.Equal(scale(d.Screen()), scale(screen)), "the labels are not back")
				}
			})
		}
	})
}

func TestOnlyTheLatestOffsetsComeBack(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, simple, DoOffsets)
	d.Hold(KeyMW)
	offsets(d, 0, 0)
	d.MustShow("RIT/XIT", "OFF") // nothing to bring back
	setOffsets(d, 100, -200)
	d.Hold(KeyMW)
	setOffsets(d, -30, 0)
	d.Hold(KeyMW)
	offsets(d, 0, 0)
	d.Hold(KeyMW)
	offsets(d, -30, 0)
}

func TestWhatStockLeavesBesideARITOf0IsNotAnOffset(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, simple, DoOffsets)
	d.Put(Offsets, 0xFFFF0000)
	for range 3 {
		d.Hold(KeyMW)
		offsets(d, 0, 0)
		d.MustShow("RIT/XIT", "OFF")
	}
}

func TestTheDialTunesAfterAResetWhileItWasSettingRIT(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, simple, DoOffsets)
	d.Hold(KeyDial)
	d.Tune(70)
	d.Hold(KeyMW)
	start := d.Freq()
	d.Tune(3)
	offsets(d, 0, 0)
	check.That(t, d.Freq() != start, "it does not")
}

func TestTheEdgeOfTheBandCountsWithAndWithoutXIT(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, TwoView{Freq: 14_349_900}, DoOffsets)
	setOffsets(d, 0, 200)
	check.Equal(t, d.MayTransmit(), false)
	for _, want := range []bool{true, false, true} {
		d.Hold(KeyMW)
		check.Equal(t, d.MayTransmit(), want)
	}
}

func TestSpanWideAndBack(t *testing.T) {
	t.Parallel()
	for _, key := range []int{KeyAB, KeyCmp} {
		check.Each(t, key, func(t *testing.T) {
			d := NewButton(t, key, DoSpan, simple)
			d.Put(zoomAt, 51) // 4 kHz
			d.Passes(2)
			before := d.Config()
			for range 2 {
				d.Hold(key)
				changed(d, before, change{0x58: 0, 0x5F: 51})
				d.MustShow("SPAN", "48 kHz")
				d.Hold(key)
				changed(d, before, change{0x5F: 51})
				d.MustShow("SPAN", "4 kHz")
			}
			d.Put(zoomAt, 55)
			d.Hold(key)
			d.Hold(key)
			check.Equal(t, d.Word(zoomAt), 55)
		})
	}
}

func TestSpanGoesTo5kHzIfItHasNeverBeenNarrow(t *testing.T) {
	t.Parallel()
	for _, last := range []int{0, 1, 25, 39, 40, 56, 255} { // 1 to 39: what a version before V1.107 left there
		check.Each(t, last, func(t *testing.T) {
			d := NewButtons(t, simple, DoSpan)
			d.PutByte(lastZoom, last)
			d.Hold(KeyMW)
			check.Equal(t, d.Word(zoomAt), 50)
			d.MustShow("SPAN", "5 kHz")
			d.Hold(KeyMW)
			check.Equal(t, []int{d.Word(zoomAt), d.Byte(lastZoom)}, []int{0, 50})
		})
	}
}

func TestWhatIsLeftAfterSwitchingOffWhileBothAreOff(t *testing.T) {
	// The span remembers, the offsets do not. Stock's own code saves, clears the memory at reset, and reads the settings.
	t.Parallel()
	d := NewButtons(t, simple, DoOffsets, DoSpan)
	d.Put(zoomAt, 53)
	setOffsets(d, 100, 100)
	d.Hold(KeyMW)
	d.Hold(KeyAB)
	ours := d.Read(Offsets, 12)
	Save(d.Head)
	d.Call(0x0800FF44)
	d.Write(Settings, make([]byte, 0x60))
	d.SetReg(emu.SP, d.Stack)
	d.RunCode(0x08011818, 0x08011842)
	PowerOn(d.Head)
	check.Equal(t, d.Read(Offsets, 12), ours)
	check.Equal(t, d.Word(0x20008860), 0)
	check.Equal(t, []int{d.Byte(lastZoom), d.Word(zoomAt)}, []int{53, 0})
}

func TestOurByteForTheSpanDoesNotShowInTheMenus(t *testing.T) {
	t.Parallel()
	var pictures [][]*emu.Picture
	for _, last := range []int{0, 55} {
		d := NewTwo(t, TwoView{Filter: OnSpeed, Volume: OnSpeed})
		d.PutByte(lastZoom, last)
		pictures = append(pictures, d.SystemMenu("Filter Mode", emu.TakePicture, emu.Clicks(-1), emu.TakePicture, emu.Press(KeyFunc)))
		check.Equal(t, []int{d.Byte(lastZoom), d.Byte(FilterMode)}, []int{last, 0})
	}
	check.Equal(t, len(pictures[0]), 2)
	for n, p := range pictures[0] {
		check.That(t, *p == *pictures[1][n], "it shows in picture %d", n)
	}
	check.That(t, *pictures[0][0] != *pictures[0][1], "the knob does nothing")
}

func TestTheFilterModeIsTheOneOfTheMenu(t *testing.T) {
	t.Parallel()
	kinds := []FilterKind{StockFilters, Simple, EdgeFilters} // as the menu has them, and as they are saved
	for n, kind := range kinds {
		check.Each(t, n, func(t *testing.T) {
			d, menu := NewButtons(t, TwoView{Filters: kind}, 0, DoFilterMode), NewTwo(t, TwoView{Filter: OnSpeed, Volume: OnSpeed, Filters: kind})
			for turn := range 6 {
				for _, each := range []*Two{d.Two, menu} {
					each.Press(KeyFilter)
					each.Filter(3 + turn)
				}
				d.Hold(KeyAB)
				menu.PutByte(FilterMode, (n+turn+1)%3)
				menu.Call("mode_chosen", 0)
				menu.PutByte(FilterActive, 0)
				menu.Call(mainPage)
				menu.Passes(2)
				d.Ms(3100) // as after any popup, the filter knob is not selected any more
				check.Equal(t, d.Config(), menu.Config())
				check.Equal(t, d.Windows(), menu.Windows())
				check.That(t, d.Icon() == menu.Icon(), "the icon is another one")
			}
		})
	}
}

func TestWhatTheButtonsStartWith(t *testing.T) {
	// 0 is what older versions left there, 15 what a radio has that never saved any.
	t.Parallel()
	for _, stored := range []int{0, 15} {
		check.Each(t, stored, func(t *testing.T) {
			d := NewButtons(t, simple)
			d.PutByte(OnVolumeKnob, OnSpeed|stored<<4, stored|stored<<4, stored|stored<<4)
			before := d.Config()
			d.Hold(KeyMW)
			changed(d, before, change{0x5C: 2}) // filter mode
			d.Hold(KeyAB)
			changed(d, before, change{0x26: 2, 0x5C: 2}) // break-in
			d.Hold(KeyPre)
			changed(d, before, change{0x26: 2, 0x5C: 2, 0x58: 50}) // span wide and back
			d.Hold(KeyCmp)
			d.MustShow("PEAK", "80 Hz")
			d.Hold(KeyNB)
			check.Equal(t, d.Word(PopupOf), 14)
			d.MustShow("NOTCH", "OFF")
		})
	}
}

func TestAShortPressIsStillStocks(t *testing.T) {
	t.Parallel()
	eachButton(t, func(t *testing.T, key int) {
		name := ButtonNames[slices.Index(HeldButtons, key)]
		want := []string{name, "FUNC " + name}
		if key == KeyPre { // stock has nothing for FUNC and PRE. later_test.go has what we have
			want = want[:1]
		}
		for _, n := range with(showing, DoNotch) {
			d := NewButton(t, key, n, simple)
			d.Press(key)
			if len(want) > 1 {
				d.Press(KeyFunc)
				d.Press(key)
			}
			check.Equal(t, d.Stock, want, n)
		}
	})
}

func TestEveryKeyDoesOnceWhatItDoesInStock(t *testing.T) {
	// All events of stock's table: which functions are called, how often and with which argument.
	t.Parallel()
	image, table := NewDesk(t, "head"), [][3]int{}
	for n := range 40 {
		at := 0x08020204 + 12*n
		table = append(table, [3]int{image.Uint(at), image.Uint(at + 4), image.Uint(at + 8)})
	}
	for n, event := range table {
		check.Each(t, fmt.Sprintf("%d_%x", n, event[0]), func(t *testing.T) {
			var seen [][][2]int
			for _, patches := range [][]string{{"head"}, nil} {
				d, calls := NewDesk(t, patches...), [][2]int{}
				stubbed := map[int]bool{}
				for _, e := range table {
					if at := e[2] &^ 1; !stubbed[at] {
						stubbed[at] = true
						d.Stub(at, func(r [4]int) int { calls = append(calls, [2]int{at, r[0]}); return 0 })
					}
				}
				d.PutByte(FuncIsOn, event[0]>>31&1)
				if event[0]>>30&1 != 0 {
					d.Hold(event[0] & 0xFFF)
				} else {
					d.Press(event[0] & 0xFFF)
				}
				seen = append(seen, calls)
			}
			check.Equal(t, seen[1], seen[0])
			check.Equal(t, len(seen[0]), 1)
		})
	}
}

func TestThePopupIsGoneAfterThreeSecondsAndTheDialTunes(t *testing.T) {
	t.Parallel()
	for _, key := range []int{KeyAB, KeyCmp} {
		for _, n := range showing {
			check.Each(t, named(key, n), func(t *testing.T) {
				d := NewButton(t, key, n, simple)
				d.Hold(key)
				shown, before, start := d.Icon(), d.Read(Settings+0x10, 0x50), d.Freq()
				d.Tune(1)
				check.That(t, d.Freq() != start, "it does not")
				check.Equal(t, d.Read(Settings+0x10, 0x50), before)
				d.Ms(2800)
				check.That(t, d.Icon() == shown, "it is gone too early")
				d.Ms(300)
				gone(t, d.Knob, shown)
			})
		}
	}
}

func TestTheVolumeKnobGoesOnWithItsFunction(t *testing.T) {
	t.Parallel()
	for _, n := range showing {
		check.Each(t, n, func(t *testing.T) {
			d := NewButtons(t, simple, n)
			d.Hold(KeyVolume)
			bar := d.Bar()
			d.Hold(KeyMW)
			d.Ms(10_000)
			check.Equal(t, d.Bar(), bar)
			check.Equal(t, bar.Color, BarHalf)
			speed := d.Byte(speedAt)
			d.Volume(2)
			check.Equal(t, d.Byte(speedAt), speed+2)
		})
	}
}

func TestRITOnTheDialIsOverButStaysOn(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, simple, DoBreakIn)
	d.Hold(KeyDial)
	d.Tune(40)
	d.Hold(KeyMW)
	start := d.Freq()
	d.Tune(5)
	check.Equal(t, d.RIT(), 40)
	check.That(t, d.Freq() != start, "the dial does not tune")
}

func TestNothingHappensWhileTheKeysAreLocked(t *testing.T) {
	t.Parallel()
	const ours, notch = 0x20008868, 0x20008900
	want := append(make([]byte, 0x18), slices.Repeat([]byte{0xFF}, 0x28)...)
	want[0x20008877-ours] = 0x40 // the other VFO is gray, whatever one does
	eachButton(t, func(t *testing.T, key int) {
		for _, n := range []int{DoNotch, DoNotchOnOff, DoBreakIn, DoFilterMode, DoSpan, DoPeak, DoAutoTune, DoCWFocus, DoSplit, DoDaylight, DoLowPower} {
			d := NewButton(t, key, n, simple)
			d.Put(flagsAt, d.Word(flagsAt)|1)
			d.Passes(3)
			before := d.Config()
			d.Hold(key)
			check.Equal(t, d.Config(), before)
			check.Equal(t, len(d.Stock), 0)
			check.Equal(t, d.Read(ours, 0x40), want)
			check.Equal(t, d.Read(notch, 0x1C), make([]byte, 0x1C))
			check.Equal(t, d.Read(Newer, 8), slices.Repeat([]byte{0xFF}, 8)) // Daylight and CW Focus are there
		}
	})
}

func TestChoosing(t *testing.T) {
	// FUNC, then hold. One click at a time, both ways; the other choices stay, and it is all there after power-on.
	t.Parallel()
	for which, key := range HeldButtons {
		for n := 1; n <= ButtonFunctions; n++ {
			check.Each(t, named(ButtonNames[which], n), func(t *testing.T) {
				for _, click := range []int{1, -1} {
					others := make([]int, 5)
					for k := range others {
						others[k] = (n+k)%ButtonFunctions + 1
					}
					others[which] = n
					d := NewButtons(t, simple, others...)
					before := d.Config()
					d.Choose(key, click, KeyOK)
					others[which] = (n-1+click+ButtonFunctions)%ButtonFunctions + 1
					kept := func() {
						t.Helper()
						buttons, volume := OnButtons(d.Head)
						check.Equal(t, buttons, others)
						check.Equal(t, []int{volume, d.Word(OnFilterKnob)}, []int{OnSpeed, OnSpeed})
					}
					kept()
					check.Equal(t, d.Config(), before)
					check.Equal(t, len(d.Stock), 0)
					check.Equal(t, d.Byte(FuncIsOn), 0)
					PowerOn(d.Head)
					kept()
				}
				d := NewButton(t, key, n, simple)
				Save(d.Head)
				seen := emu.Reader{Picture: d.Choose(key, 1, KeyExit), T: t}.Choices()
				check.Equal(t, seen.Title, fmt.Sprintf("Hold %s", ButtonNames[which]))
				shown, was := names[:14], names[n-1] // two of the three columns, and more only if it has to be
				if n >= 14 && n < ButtonFunctions {
					shown = names[7:]
				}
				if !slices.Contains(shown, was) {
					was = ""
				}
				check.Equal(t, slices.Concat(seen.Names...), shown)
				check.Equal(t, []string{seen.Was, seen.At}, []string{was, names[n%ButtonFunctions]})
			})
		}
	}
}

func TestWhatIsChosenIsWhatTheButtonDoes(t *testing.T) {
	t.Parallel()
	first := []int{DoFilterMode, DoBreakIn, DoSpan, DoPeak, DoNotch} // what each has at the beginning
	eachButton(t, func(t *testing.T, key int) {
		d := NewButton(t, key, 0, simple)
		d.Choose(key, DoNB-first[slices.Index(HeldButtons, key)], KeyOK)
		d.Passes(3)
		before := d.Config()
		d.Hold(key)
		changed(d, before, change{0x24: 0x10}) // to the noise blanker
	})
}

func TestExitKeepsTheOldChoiceOfAButton(t *testing.T) {
	t.Parallel()
	eachButton(t, func(t *testing.T, key int) {
		d := NewButton(t, key, DoKeyType, simple)
		Save(d.Head)
		d.Choose(key, 2, KeyExit)
		buttons, _ := OnButtons(d.Head)
		check.Equal(t, buttons[slices.Index(HeldButtons, key)], DoKeyType)
	})
}

func TestTheMenuOfTheVolumeKnobLeavesTheButtonsAlone(t *testing.T) {
	t.Parallel()
	want := []int{DoNB, DoSpan, DoBreakIn, DoNotch, DoNotchOnOff}
	d := NewButtons(t, simple, want...)
	d.Choose(KeyVolume, 2, KeyOK)
	PowerOn(d.Head)
	buttons, volume := OnButtons(d.Head)
	check.Equal(t, buttons, want)
	check.Equal(t, []int{volume, d.Byte(OnVolumeKnob + 3)}, []int{OnCWVolume, 0})
}

func TestWithoutTheButtonPatchAHeldButtonDoesNothing(t *testing.T) {
	t.Parallel()
	d := NewKnob(t, emu.HeadPatches("button-head", "cwview-head", "usual-head", "tuner-head", "scroll-head", "vfo-head", "menu-head")...)
	before, picture := d.Config(), d.Look()
	for _, key := range HeldButtons {
		d.Hold(key)
	}
	check.Equal(t, d.Config(), before)
	for y := 22; y < 52; y++ {
		check.Equal(t, d.LCD[y][106:], picture[y][106:])
	}
}
