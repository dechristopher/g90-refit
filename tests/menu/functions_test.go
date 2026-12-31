package menu

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// FUNC, then PRE or VM, which can do what a held button does, and those functions that the menu carries out itself: CW Focus, Split, Daylight, Low
// Power and Favorites.

// afterFunc are the two lines, and the keys behind FUNC.
var afterFunc = map[string]int{"F+PRE": KeyPre, "F+VM": KeyVM}

func funcAnd(d *Desk, key int) { d.T.Helper(); d.Press(KeyFunc); d.Press(key) }

// counted counts how often one of the menus opens.
func counted(d *Desk) *int {
	n := new(int)
	for _, name := range []string{"system_menu", "define_choice"} {
		d.On(d.Address(name)&^1, func() { *n++ })
	}
	return n
}

func watts(d *Desk) int { return d.Byte(Settings + 0x2C) }

func breakIn(d *Desk) bool { return d.Byte(Settings+0x26)&1 != 0 }

func TestFUNCAndAButtonOpenTheListUntilSomethingIsChosen(t *testing.T) {
	t.Parallel()
	for line, key := range afterFunc {
		check.Each(t, line, func(t *testing.T) {
			d := NewSaved(t)
			d.System(stay, Close)
			d.Passes(5)
			before, screen := d.Kept(), d.Look()
			for range 2 { // EXIT leaves it as it is, and it opens again
				seen := d.MenuBy(func() { funcAnd(d, key) }, stay, ByKnob(1), exit)
				list := ListOf(t, seen[0])
				check.Equal(t, []string{list.Title, list.Was, list.At, list.Keys}, []string{"FUNC, then " + line[2:], "Not set", "Not set", keysOf(line)})
				check.Equal(t, ListOf(t, seen[1]).At, "Break-In")
				check.Equal(t, d.Byte(FuncIsOn), 0)
				check.Equal(t, d.Kept(), before)
				d.Passes(5)
				equalPictures(t, d.Look(), screen)
			}
			d.MenuBy(func() { funcAnd(d, key) }, ByKnob(1), ok)
			check.Equal(t, d.Value(line), "Break-In")
			opened, was := counted(d), breakIn(d)
			for range 2 {
				funcAnd(d, key)
				was = !was
				check.Equal(t, []any{breakIn(d), d.Byte(FuncIsOn), *opened}, []any{was, 0, 0})
				(&Knob{Desk: d}).MustShow("Break-In", map[bool]string{false: "OFF", true: "ON"}[was])
			}
			PowerOn(d.Head) // and it is still there without the supply
			funcAnd(d, key)
			check.Equal(t, []any{breakIn(d), *opened}, []any{!was, 0})
			d.Set(line, -1) // Not set
			check.Equal(t, d.Value(line), "Not set")
			d.MenuBy(func() { funcAnd(d, key) }, exit)
		})
	}
}

func TestTheOtherOneIsLeftAlone(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Set("F+PRE", 1)
	d.Set("F+VM", 3)
	check.Equal(t, []string{d.Value("F+PRE"), d.Value("F+VM"), d.Value("PRE")}, []string{"Break-In", "Noise Blanker", "Span Wide"})
	before := sentNow(d)
	funcAnd(d, KeyVM)
	check.Equal(t, Changes(sentNow(d), before), map[int]byte{0x24: before[0x24] ^ 0x10})
	funcAnd(d, KeyVM)
	funcAnd(d, KeyPre)
	check.Equal(t, Changes(sentNow(d), before), map[int]byte{0x26: before[0x26] ^ 1})
}

func TestTheLightOfFUNCIsOnInItsListsAndOffBehindThem(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Held(KeyFilter, exit) // it has its list without FUNC, too
	check.Equal(t, d.Byte(FuncIsOn), 0)
	open := map[string]func(d *Desk){"PRE": func(d *Desk) { funcAnd(d, KeyPre) }, "VM": func(d *Desk) { funcAnd(d, KeyVM) }}
	for name, key := range map[string]int{"VOL": KeyVolume, "MW": KeyMW, "A/B": KeyAB, "PRE": KeyPre, "CMP": KeyCmp, "NB": KeyNB, "VM": KeyVM, "KNOB": KeyFilter} {
		open["hold "+name] = func(d *Desk) { d.Press(KeyFunc); d.Hold(key) }
	}
	for name, how := range open {
		check.Each(t, name, func(t *testing.T) {
			d := NewSaved(t)
			lit := false
			d.OnWrite(0x40010C10, 0x40010C17, func(at, _, pins int) { // off, on
				if pins == 1<<10 {
					lit = at != 0x40010C10
				}
			})
			for _, end := range []Act{exit, ok, Close} {
				var there []any
				d.MenuBy(func() { how(d) }, Do(func() { there = append(there, lit, d.Byte(FuncIsOn)) }), end)
				check.Equal(t, there, []any{true, 1})
				check.Equal(t, []any{lit, d.Byte(FuncIsOn)}, []any{false, 0})
			}
		})
	}
}

func TestFUNCAndHoldingPREHasBothLists(t *testing.T) {
	// NEXT goes from one to the other and takes nothing along that is only marked.
	t.Parallel()
	for _, start := range []struct {
		open   func(*Desk)
		titles [2]string
	}{{func(d *Desk) { d.Press(KeyFunc); d.Hold(KeyPre) }, [2]string{"Hold PRE", "FUNC, then PRE"}},
		{func(d *Desk) { funcAnd(d, KeyPre) }, [2]string{"FUNC, then PRE", "Hold PRE"}}} {
		check.Each(t, start.titles[0], func(t *testing.T) {
			d := NewSaved(t)
			before := d.Kept()
			seen := d.MenuBy(func() { start.open(d) }, stay, ByKnob(2), next, ByKnob(3), next, next, exit)
			titles := Map(seen, func(p *emu.Picture) string { return ListOf(t, p).Title })
			a, b := start.titles[0], start.titles[1]
			check.Equal(t, titles, []string{a, a, b, b, a, b})
			for _, n := range []int{0, 2, 4, 5} {
				list := ListOf(t, seen[n])
				check.Equal(t, list.At, list.Was, n)
			}
			check.Equal(t, d.Kept(), before)
			d.MenuBy(func() { start.open(d) }, ByKnob(2), next, ByKnob(1), ok)
			want := []string{"Notch", "Not set"}
			if b != "Hold PRE" {
				want = []string{"Span Wide", "Break-In"}
			}
			check.Equal(t, []string{d.Value("PRE"), d.Value("F+PRE")}, want)
		})
	}
}

func TestNEXTAlsoWorksInTheListsOfTheMenu(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	seen := d.In("PRE", pressDial, next, ByKnob(1), ok)
	check.Equal(t, []string{ListOf(t, seen[1]).Title, ListOf(t, seen[2]).Title}, []string{"Hold PRE", "FUNC, then PRE"})
	AreLines(t, seen[4:], Line("PRE", "Span Wide")) // back where it was
	check.Equal(t, d.Value("F+PRE"), "Break-In")
	seen = d.In("NB", pressDial, next, exit)
	equalPictures(t, seen[1], seen[2]) // the others have no second one
}

const callsignPage = 0x0800BFB4 // of stock: VM held

func TestFUNCAndHoldingVMOpensTheListAndVMAloneTheCallsign(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	callsign := 0
	d.Stub(callsignPage, func([4]int) int { callsign++; return 0 })
	for _, chosen := range []string{"Not set", "Break-In"} { // whether there is something already or not
		seen := d.Menu(KeyVM, stay, ByKnob(1), ok)
		check.Equal(t, []string{ListOf(t, seen[0]).Title, ListOf(t, seen[0]).Was}, []string{"FUNC, then VM", chosen})
		check.Equal(t, []int{callsign, d.Byte(FuncIsOn)}, []int{0, 0})
	}
	opened := counted(d)
	d.Hold(KeyVM)
	check.Equal(t, []int{callsign, *opened}, []int{1, 0})
}

func TestVMAloneIsStillStocks(t *testing.T) {
	// It goes from the VFO to the memories and back, whatever it does after FUNC.
	t.Parallel()
	const inMemory = 0x40
	for _, function := range []int{0, 1, 8} {
		d := NewSaved(t)
		d.Set("F+VM", function)
		opened, calls := counted(d), 0
		d.Stub(0x0800ACA8, func(r [4]int) int { calls += r[0]; return 0 })
		d.Press(KeyVM)
		d.Press(KeyVM)
		check.Equal(t, []int{calls, *opened}, []int{2, 0})
	}
}

func TestVMAloneDoesNotStepThePeakFilter(t *testing.T) {
	// That is for the button that has turned it on, while its window is there.
	t.Parallel()
	for _, on := range []string{"PRE", "CMP"} {
		d, calls := NewSaved(t), 0
		d.SetMode(0, CW)
		if on == "PRE" {
			d.Set("PRE", 3)
		}
		check.Equal(t, d.Value(on), "Peak Filter")
		d.Stub(0x0800ACA8, func(r [4]int) int { calls += r[0]; return 0 })
		d.Hold(map[string]int{"PRE": KeyPre, "CMP": KeyCmp}[on])
		d.Press(KeyVM)
		check.Equal(t, calls, 1)
		check.Equal(t, d.Value("Peak Width"), "80 Hz")
	}
}

func TestEachFunctionIsTheSameAfterFUNCAsOnAHeldButton(t *testing.T) {
	t.Parallel()
	for n, name := range slices.Concat(switches...) {
		if name == "Favorites" || name == "Notch" { // they open something, and FUNC closes the settings of the notch. See below
			continue
		}
		for line, key := range afterFunc {
			check.Each(t, fmt.Sprint(name, " ", line), func(t *testing.T) {
				held, after := NewSaved(t), NewSaved(t)
				for _, d := range []*Desk{held, after} {
					d.SetMode(0, CW)
					d.PutByte(Settings+0x2C, 10)
				}
				held.Set("MW", n-1)
				check.Equal(t, held.Value("MW"), name)
				after.Set(line, n+1)
				check.Equal(t, after.Value(line), name)
				held.Passes(400) // both at a quiet moment
				after.Passes(400)
				for range 3 {
					held.Hold(KeyMW)
					after.Press(KeyFunc)
					after.Press(key)
					after.Passes(60)
					check.Equal(t, sentNow(after), sentNow(held))
					check.Equal(t, after.Read(Newer, 8), held.Read(Newer, 8))
					a, b := (&Knob{Desk: after}).Icon(), (&Knob{Desk: held}).Icon()
					check.That(t, a == b, "the windows differ")
				}
			})
		}
	}
}

func TestTheNotchAfterFUNCAndVMGoesOnWithVM(t *testing.T) {
	// As with the button that it is on: a press goes to the next of its four settings, and after the last one they close.
	t.Parallel()
	for line, key := range afterFunc {
		check.Each(t, line, func(t *testing.T) {
			d := NewSaved(t)
			d.Set(line, 8)
			check.Equal(t, d.Value(line), "Notch")
			var stock int
			for _, at := range []int{0x0800ACA8, 0x0800A804} { // VM and PRE
				d.Stub(at, func([4]int) int { stock++; return 0 })
			}
			funcAnd(d, key)
			k := &Knob{Desk: d}
			k.MustShow("NOTCH", "OFF")
			for _, title := range [][2]string{{"N PITCH", "1000 Hz"}, {"N WIDTH", "200 Hz"}, {"N FOLLOW", "ON"}} {
				d.Press(key)
				k.MustShow(title[0], title[1])
			}
			d.Press(key)
			d.Passes(5)
			check.Equal(t, []int{d.Word(0x200071B0), stock}, []int{0, 0})
			d.Press(key)
			check.Equal(t, stock, 1)
		})
	}
}

func TestLockedKeysDoNothingAfterFUNC(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Set("F+PRE", 1)
	d.Put(Settings+AtFlags, d.Word(Settings+AtFlags)|1)
	d.Passes(3)
	opened, before := counted(d), sentNow(d)
	for _, key := range afterFunc {
		funcAnd(d, key)
	}
	check.Equal(t, *opened, 0)
	check.Equal(t, sentNow(d), before)
}

// ---- what the menu does itself ----

// onMW has a function on MW.
func onMW(t *testing.T, name string, mode int) *Desk {
	t.Helper()
	d := NewSaved(t)
	d.SetMode(0, mode)
	d.Set("MW", slices.Index(slices.Concat(switches...), name)-1) // it has Filter Mode
	check.Equal(t, d.Value("MW"), name)
	return d
}

func TestCWFocusAndDaylightAreTheSameAsInTheMenu(t *testing.T) {
	// All of the screen, once the small window is gone, on and off again.
	t.Parallel()
	isOn := map[string]func(*Desk) bool{"CW Focus": func(d *Desk) bool { return d.Byte(Newer+3)&1 != 0 }, "Daylight": func(d *Desk) bool { return d.Byte(Newer) == 1 }}
	for name, title := range map[string]string{"CW Focus": "CW FOCUS", "Daylight": "DAYLIGHT"} {
		for _, mode := range []int{CW, USB} {
			check.Each(t, fmt.Sprint(name, mode), func(t *testing.T) {
				button, menu := onMW(t, name, mode), onMW(t, name, mode)
				first := button.Look()
				for _, on := range []bool{true, false, true} {
					button.Hold(KeyMW)
					text, clicks := "OFF", -1
					if on {
						text, clicks = "ON", 1
					}
					if name != "CW Focus" || mode != CW { // that one has windows of its own
						(&Knob{Desk: button}).MustShow(title, text)
					}
					menu.Set(name, clicks)
					alike(t, button, menu)
					check.Equal(t, isOn[name](button), on)
					check.Equal(t, button.Kept(), menu.Kept())
				}
				check.That(t, *button.Look() != *first || name == "CW Focus" && mode == USB, "nothing has changed")
				PowerOn(button.Head)
				check.That(t, isOn[name](button), "it is off after power-on")
			})
		}
	}
}

func TestTheScreenIsCompleteOnceTheWindowIsGone(t *testing.T) {
	// Nothing is left of the other one, and nothing is missing, before anything else has drawn it all again.
	t.Parallel()
	for _, name := range []string{"CW Focus", "Daylight"} {
		for _, mode := range []int{CW, USB} {
			check.Each(t, fmt.Sprint(name, mode), func(t *testing.T) {
				both := []*Desk{onMW(t, name, mode), onMW(t, name, mode)}
				for n, clicks := range []int{1, -1, 1} {
					both[0].Hold(KeyMW)
					both[1].Set(name, clicks)
					for _, d := range both {
						closePopup(d)
						(&Knob{Desk: d}).Screen() // a line of the waterfall
					}
					equalPictures(t, both[0].Look(), both[1].Look(), n)
				}
			})
		}
	}
}

func TestSplitIsTheSameAsWithFUNCAndAGC(t *testing.T) {
	t.Parallel()
	button, stock := onMW(t, "Split", USB), onMW(t, "Split", USB)
	for _, text := range []string{"ON", "OFF", "ON"} {
		button.Hold(KeyMW)
		(&Knob{Desk: button}).MustShow("SPLIT", text)
		funcAnd(stock, KeyAGC)
		stock.Press(KeyFunc) // which stays on there
		alike(t, button, stock)
		check.Equal(t, button.Value("Split"), map[string]string{"ON": "On", "OFF": "Off"}[text])
	}
}

func TestLowPowerAndBack(t *testing.T) {
	t.Parallel()
	d := onMW(t, "Low Power", USB)
	k := &Knob{Desk: d}
	goes := func(want string) {
		t.Helper()
		d.Hold(KeyMW)
		k.MustShow("POWER", want)
		d.PutHalf(MainNumber, Version()) // to look at the window needs a frame, and that is one of stock's main unit
		check.Equal(t, d.Value("Power"), want)
	}
	// From a radio at 1 W, where the low power begins, too: there is no other to go back to, so it stays there.
	goes("1 W")
	goes("1 W")
	d.PutByte(Settings+0x2C, 20)
	goes("1 W")
	goes("20 W")
	d.PutByte(Settings+0x2C, 7) // by hand: this is the usual one now
	goes("1 W")
	goes("7 W")
	goes("1 W")
	d.PutByte(Settings+0x2C, 5) // and also from the low one
	goes("1 W")
	goes("5 W")
	d.Set("Low Power", -1)
	check.Equal(t, d.Value("Low Power"), "0.5 W")
	goes("0.5 W")
	d.Kept() // it is in the flash
	PowerOn(d.Head)
	check.Equal(t, []string{d.Value("Power"), d.Value("Low Power")}, []string{"0.5 W", "0.5 W"})
	goes("5 W")
	d.Set("Low Power", 10)
	check.Equal(t, d.Value("Low Power"), "10 W") // even if that is more
	goes("10 W")
	goes("5 W")
}

func TestLowPowerWithAnOlderMainUnit(t *testing.T) {
	// It has nothing below 1 W, and the usual power is not forgotten there.
	t.Parallel()
	d := onMW(t, "Low Power", USB)
	d.Set("Low Power", -9)
	check.Equal(t, d.Value("Low Power"), "0.1 W")
	d.PutHalf(MainNumber, 0)
	d.PutByte(Settings+0x2C, 15)
	for _, want := range []int{1, 15, 1, 15} {
		d.Hold(KeyMW)
		check.Equal(t, watts(d), want)
	}
}

func TestFavoritesOnAButton(t *testing.T) {
	// The page opens from anywhere, and leaving it is as always.
	t.Parallel()
	for _, open := range []struct {
		line string
		by   func(*Desk)
	}{{"MW", func(d *Desk) { d.Hold(KeyMW) }}, {"F+PRE", func(d *Desk) { funcAnd(d, KeyPre) }}, {"F+VM", func(d *Desk) { funcAnd(d, KeyVM) }}} {
		check.Each(t, open.line, func(t *testing.T) {
			d := NewSaved(t)
			d.Set(open.line, -1)
			if open.line == "MW" {
				d.Set(open.line, -1) // it had Filter Mode, the second one
			}
			check.Equal(t, d.Value(open.line), "Favorites")
			d.In("Squelch", pin)
			d.Value("Battery") // the menu was somewhere else
			d.Passes(5)
			screen := d.Look()
			page := PageOf(t, d.MenuBy(func() { open.by(d) }, stay, Close)[0])
			check.Equal(t, page.Tab, "Favorites")
			check.Equal(t, page.Lines, []emu.Line{Line("Squelch", "Off")})
			d.Passes(5)
			equalPictures(t, d.Look(), screen)
			check.Equal(t, d.Byte(FuncIsOn), 0)
			d.PutByte(emu.MenuPlace, 0, 0)                                 // as after power-on, when the menu begins with the page of all topics
			seen := d.MenuBy(func() { open.by(d) }, ByKnob(4), exit, exit) // one level up, and out
			check.Equal(t, TopicsOf(t, seen[1]).At, "Favorites")
			check.Equal(t, sentNow(d)[0x2D], byte(4))
		})
	}
}

func TestTheHelpNamesTheButtonsOfTheNewFunctions(t *testing.T) {
	t.Parallel()
	for name, usual := range map[string]string{"CW Focus": "", "Daylight": "", "Split": "Button: FUNC, AGC", "Low Power": "Choose a button in Buttons"} {
		d := NewSaved(t)
		n := slices.Index(slices.Concat(switches...), name)
		check.Equal(t, d.Told(name, emu.Amber), usual)
		d.Set("F+VM", n+1)
		check.Equal(t, d.Told(name, emu.Amber), "Button: FUNC, VM", name)
		d.Set("F+PRE", n+1)
		check.Equal(t, d.Told(name, emu.Amber), "Button: FUNC, PRE", name)
		d.Set("MW", n-1)
		check.Equal(t, d.Told(name, emu.Amber), "Button: hold MW", name) // that needs one hand less
	}
	d := NewSaved(t)
	d.Set("F+VM", 1)
	d.Set("A/B", 1)
	check.Equal(t, d.Told("Break-In", emu.Amber), "Button: FUNC, VM")
}
