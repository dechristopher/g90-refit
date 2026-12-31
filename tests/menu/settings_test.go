package menu

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The settings that buttons and knobs have, too: the menu, the button and the help that names it have to agree.

var buttonNames = map[string]int{"FUNC": KeyFunc, "KEY": 0x82, "POW": 0x84, "LOCK": 0x81, "AGC": KeyAGC, "CMP": KeyCmp, "PRE": KeyPre, "NB": KeyNB,
	"TUNE": 0x41, "VOL": KeyVolume, "DIAL": KeyDial, "MW": KeyMW, "A/B": KeyAB}

type pressOf struct {
	key  int
	held bool
}

var partOfHelp = regexp.MustCompile(`^(hold )?(\S+)(?: (\d) times)?$`)

// pressesOf makes "Button: FUNC, KEY 2 times" into what one has to do.
func pressesOf(t *testing.T, help string) (acts []pressOf) {
	t.Helper()
	for _, part := range strings.Split(strings.TrimPrefix(help, "Button: "), ", ") {
		m := partOfHelp.FindStringSubmatch(part)
		check.That(t, m != nil && buttonNames[m[2]] != 0, "the help says %q", part)
		times := 1
		if m[3] != "" {
			times, _ = strconv.Atoi(m[3])
		}
		acts = append(acts, slices.Repeat([]pressOf{{buttonNames[m[2]], m[1] != ""}}, times)...)
	}
	return acts
}

func sentNow(d *Desk) Config { return d.Read(Settings, 0x60) }

func closePopup(d *Desk) {
	d.T.Helper()
	d.Put(0x200071BC, 0)
	d.Passes(20)
}

// byButton does it as the help says, and then these turns of the dial. It returns the settings after each.
func byButton(t *testing.T, d *Desk, name string, turns ...int) (seen []Config) {
	t.Helper()
	help := d.Told(name, emu.Amber)
	if help == "" { // at 0 ms BK Delay has something else to say there
		help = NewSaved(t).Told(name, emu.Amber)
	}
	for _, p := range pressesOf(t, help) {
		if p.held {
			d.Hold(p.key)
		} else {
			d.Press(p.key)
		}
	}
	seen = append(seen, sentNow(d))
	for _, n := range turns {
		d.Tune(n)
		seen = append(seen, sentNow(d))
	}
	if d.Byte(FuncIsOn) != 0 {
		d.Press(KeyFunc)
	}
	closePopup(d)
	return seen
}

var (
	// a press is a step, without the dial: so many until it is where it was
	atOnce = map[string]int{"AGC": 4, "PRE/ATT": 3, "Tuner": 2, "Compressor": 2, "Split": 2, "CW Decoder": 2, "Break-In": 2}
	// a click is the other choice there. In the menu they have two ends
	clickSwitches = []string{"Noise Blanker", "Mic Input", "VOX", "Iambic Mode"}
	ends          = map[string][2]string{"RF Gain": {"1 %", "100 %"}, "NB Level": {"0", "10"}, "NB Width": {"0", "10"}, "Speed": {"5 WPM", "50 WPM"},
		"Dah Ratio": {"2.0", "3.5"}, "BK Delay": {"0 ms", "1000 ms"}, "CW Tone": {"300 Hz", "1100 Hz"}, "CW Volume": {"Off", "100 %"},
		"Mic Gain": {"0", "20"}, "VOX Gain": {"0", "100"}, "Anti-VOX": {"0", "100"}, "VOX Delay": {"0.0 s", "2.0 s"}, "Power": {"0.1 W", "20 W"},
		"SWR Limit": {"1.8", "3.6"}, "RIT": {"-500 Hz", "500 Hz"}, "XIT": {"-500 Hz", "500 Hz"}, "Span": {"48 kHz", "1.6 kHz"},
		"Averaging": {"1", "10"}}
	withButton = []string{"AGC", "PRE/ATT", "RF Gain", "Noise Blanker", "NB Level", "NB Width", "Speed", "Key Type", "Iambic Mode", "Dah Ratio",
		"Break-In", "BK Delay", "CW Tone", "CW Volume", "CW Decoder", "Mic Gain", "Mic Input", "Compressor", "VOX", "VOX Gain", "Anti-VOX", "VOX Delay",
		"Power", "SWR Limit", "Tuner", "Split", "RIT", "XIT", "Span", "Averaging"}
	// the functions of a knob from the fourth on, as User Define 1 and 2 have them
	onAKnob = []string{"RIT", "XIT", "Filter Width", "Filter Center", "Filter Low", "Filter High", "Notch Pitch", "Squelch", "Power", "RF Gain", "Span",
		"Speed", "CW Tone", "CW Volume", "Mic Gain"}
)

// byHertz is the way to a line, by single hertz: with RIT and XIT the menu starts with the tens.
func byHertz(name string) []Act {
	if name == "RIT" || name == "XIT" {
		return []Act{GoTo(name), pressVol, pressVol}
	}
	return []Act{GoTo(name)}
}

func allFilters(d *Desk) string {
	var out []byte
	for _, at := range filterTables(d) {
		out = append(out, d.Read(at, 28)...)
	}
	return string(out)
}

// alike are two radios with the same settings and the same main screen, with a frame from the main unit in it.
func alike(t *testing.T, a, b *Desk) {
	t.Helper()
	levels := make([]int, 160)
	for n := range levels {
		levels[n] = n % 50
	}
	for _, d := range []*Desk{a, b} {
		d.System(stay, Close)
		d.Passes(5)
		d.Spectrum(levels)
	}
	check.Equal(t, sentNow(a), sentNow(b))
	check.That(t, allFilters(a) == allFilters(b), "the filters differ")
	check.That(t, *a.LCD == *b.LCD, "the screens differ in the columns %v", ColumnsWhere(0, Differs(a.LCD, b.LCD)))
}

func TestTheHelpNamesAButtonForEachOfThem(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	held := []string{"Filter Mode", "Notch", "Notch Pitch", "Notch Width", "Notch Follow", "Peak Filter", "Peak Width", "SWR Sweep"} // see help_test.go
	var named, want []string
	for _, name := range lineNames {
		if strings.HasPrefix(d.Told(name, emu.Amber), "Button: ") && !slices.Contains(held, name) {
			named = append(named, name)
		}
		if slices.Contains(withButton, name) {
			want = append(want, name)
		}
	}
	check.Equal(t, named, want)
	check.Equal(t, len(named), len(withButton))
	check.Equal(t, pressesOf(t, d.Told("CW Tone", emu.Amber)), []pressOf{{KeyFunc, false}, {0x82, false}, {0x82, false}})
	check.Equal(t, pressesOf(t, d.Told("RIT", emu.Amber)), []pressOf{{KeyDial, true}})
}

func TestTheMenuDoesWhatTheButtonDoes(t *testing.T) {
	t.Parallel()
	for _, name := range withButton {
		check.Each(t, name, func(t *testing.T) {
			a, b := NewSaved(t), NewSaved(t)
			before, different := sentNow(a), map[string]bool{}
			round, isSwitch := atOnce[name], slices.Contains(clickSwitches, name)
			if isSwitch {
				round = 2
			}
			for range round {
				if isSwitch {
					byButton(t, a, name, 1)
				} else {
					byButton(t, a, name)
				}
				value := a.Value(name)
				clicks := []int{1, -1}
				if round > 2 {
					clicks = slices.Repeat([]int{1}, round)
				}
				for _, click := range clicks {
					if Marked(t, b.In(name, ByKnob(click))[1]).Value == value {
						break
					}
				}
				alike(t, a, b)
				different[value] = true
			}
			if round > 0 {
				check.Equal(t, len(different), round)
				check.Equal(t, sentNow(a), before)
				return
			}
			for _, turns := range [][]int{{1}, {1, -1}, {2, -1}, {1, 1, -1}} {
				for _, seen := range byButton(t, a, name, turns...) {
					different[string(seen)] = true
				}
				shown := b.System(Acts(byHertz(name), Map(turns, ByKnob), Close)...)
				alike(t, a, b)
				now := a.System(Acts(byHertz(name), Close)...)
				check.Equal(t, Marked(t, now[len(now)-1]), Marked(t, shown[len(shown)-1]), turns)
			}
			check.That(t, len(different) > 1, "nothing has changed")
		})
	}
}

func TestBothEndsAreThoseOfTheButton(t *testing.T) {
	t.Parallel()
	for name, both := range ends {
		check.Each(t, name, func(t *testing.T) {
			a, b := NewSaved(t), NewSaved(t)
			for n, clicks := range []int{-9999, 9999} {
				seen := byButton(t, a, name, clicks)
				shown := b.System(Acts(byHertz(name), ByKnob(clicks), Close)...)
				check.Equal(t, Marked(t, shown[len(shown)-1]), Line(name, both[n]))
				check.Equal(t, sentNow(b), seen[len(seen)-1])
			}
		})
	}
}

// ---- on a knob ----

func TestTheMenuDoesWhatTheKnobDoes(t *testing.T) {
	// With this on the volume knob, which the help knows. The filters of CW are narrow enough to go by 50 Hz with the knob, too.
	t.Parallel()
	for n, name := range onAKnob {
		check.Each(t, name, func(t *testing.T) {
			a, b := NewSaved(t), NewSaved(t)
			for _, d := range []*Desk{a, b} {
				d.SetMode(0, CW)
				d.Set("Filter Mode", 1)
				d.Set("VOL", 3+n)
				if name == "Notch Pitch" { // it is the knob that turns the notch on
					d.Set("Notch", 1)
				}
				check.Equal(t, d.Told(name, emu.Amber), "VOL knob: hold, turn")
			}
			state := func() string { return string(sentNow(a)) + allFilters(a) + string(a.Read(OurSaved, 8)) } // the notch is not in the others
			before, moved := state(), 0
			for _, clicks := range []int{3, -1, 2, -5, 1} {
				a.Hold(KeyVolume)
				a.Turn(emu.Volume, clicks)
				a.Passes(2)
				a.Press(KeyVolume)
				closePopup(a)
				b.Set(name, clicks)
				alike(t, a, b)
				if state() != before {
					moved++
				}
			}
			check.That(t, moved > 2, "it only moved %d times", moved)
		})
	}
}

func TestTheFilterKnobComesFirst(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Set("KNOB", 7+3)
	d.Set("VOL", 7+3)
	check.Equal(t, d.Told("Squelch", emu.Amber), "Filter knob: turn it")
	d.Set("KNOB", 1)
	check.Equal(t, d.Told("Squelch", emu.Amber), "VOL knob: hold, turn")
	check.Equal(t, d.Told("Power", emu.Amber), "Filter knob: turn it")
	d.Press(KeyFilter) // now it is for the filter
	check.Equal(t, d.Told("Power", emu.Amber), "Filter knob: hold, turn")
	d.Hold(KeyFilter)
	check.Equal(t, d.Told("Power", emu.Amber), "Filter knob: turn it")
}

func TestTheHintOfTheNotchTurnsItOnAndOff(t *testing.T) {
	// With Notch Pitch on a knob, that is what the line Notch says, and doing it does it. A button that turns it on and off is the shorter way, but
	// not one that opens its settings.
	t.Parallel()
	hold := func(key, times int) func(*Desk) {
		return func(d *Desk) {
			for range times {
				d.Hold(key)
			}
		}
	}
	todo := map[string]func(*Desk){
		"Filter knob: turn it":      func(d *Desk) { d.Turn(emu.Filter, 1) },
		"Filter knob: hold, turn":   func(d *Desk) { d.Hold(KeyFilter); d.Turn(emu.Filter, 1) },
		"Filter knob: hold":         hold(KeyFilter, 1),
		"Filter knob: hold 2 times": hold(KeyFilter, 2),
		"VOL knob: hold, turn":      func(d *Desk) { d.Hold(KeyVolume); d.Turn(emu.Volume, 1); d.Passes(2); d.Press(KeyVolume) },
		"VOL knob: hold 2 times":    hold(KeyVolume, 2),
	}
	const notchPitch = 9 // clicks from the first function
	for _, c := range []struct {
		knob    string
		pressed bool
		want    [2]string
	}{{"KNOB", false, [2]string{"Filter knob: turn it", "Filter knob: hold"}}, {"KNOB", true, [2]string{"Filter knob: hold, turn", "Filter knob: hold 2 times"}},
		{"VOL", false, [2]string{"VOL knob: hold, turn", "VOL knob: hold 2 times"}}, {"VOL", true, [2]string{"VOL knob: hold, turn", "VOL knob: hold 2 times"}}} {
		d := NewSaved(t)
		check.Equal(t, d.Told("Notch", emu.Amber), "Button: hold NB")
		d.Set(c.knob, notchPitch)
		check.Equal(t, d.Value(c.knob), "Notch Pitch")
		for n, want := range slices.Concat(c.want[:], c.want[:]) {
			if c.pressed { // the filter knob is for the filter
				d.Press(KeyFilter)
			}
			check.Equal(t, d.Value("Notch"), []string{"Off", "On"}[n%2], c, n)
			check.Equal(t, d.Told("Notch", emu.Amber), want, c, n)
			todo[want](d)
			d.Passes(2)
			check.Equal(t, d.Value("Notch"), []string{"On", "Off"}[n%2], c, n)
			closePopup(d)
		}
		d.Set("MW", 7)
		check.Equal(t, d.Value("MW"), "Notch On/Off")
		for range 2 {
			check.Equal(t, d.Told("Notch", emu.Amber), "Button: hold MW", c)
			d.Hold(KeyMW)
		}
	}
}

func TestAKnobIsOnlyNamedWhereItIsBound(t *testing.T) {
	// Whatever the two knobs have been given, the lines of the other functions do not name them, also after the radio has been off.
	t.Parallel()
	every := slices.Concat(functions...)
	for n, name := range every {
		check.Each(t, name, func(t *testing.T) {
			d, other := NewSaved(t), every[(n+5)%len(every)]
			d.Set("Filter Mode", 1) // in Stock the lines of the filter have something else to say
			d.Set("KNOB", n)
			d.Set("VOL", (n+5)%len(every))
			check.Equal(t, []string{d.Value("KNOB"), d.Value("VOL")}, []string{name, other})
			for again := range 2 {
				for _, line := range onAKnob {
					hint := d.Told(line, emu.Amber)
					check.Equal(t, []bool{hint == "Filter knob: turn it", hint == "VOL knob: hold, turn"}, []bool{line == name, line == other}, line, again)
				}
				PowerOn(d.Head)
			}
		})
	}
}

var filterLineNames = []string{"Filter Width", "Filter Center", "Filter Low", "Filter High"}

func TestTheFilterKnobIsNamedForWhatItSetsByItself(t *testing.T) {
	// Without any function of a user define, as the Filter Mode has it. The first press only makes it the filter's, and each one after it goes to
	// the other of its two. Holding it takes it away from the filter.
	t.Parallel()
	const turn, press, twice = "Filter knob: turn it", "Filter knob: press, turn", "Filter knob: press 2 times"
	for mode := range 3 {
		d := NewSaved(t)
		d.Set("Filter Mode", mode)
		for n, step := range []struct {
			do   func()
			want [2]string
		}{{func() {}, [2]string{press, twice}}, {func() { d.Press(KeyFilter) }, [2]string{turn, press}}, {func() { d.Press(KeyFilter) }, [2]string{press, turn}},
			{func() { d.Hold(KeyFilter) }, [2]string{twice, press}}, {func() { d.Press(KeyFilter) }, [2]string{press, turn}}} {
			step.do()
			for i, name := range filterLineNames {
				want := ""
				if mode > 0 && i/2 == mode-1 {
					want = step.want[i%2]
				}
				if mode == 0 {
					want = "Not with Filter Mode Stock"
				}
				check.Equal(t, d.Told(name, emu.Amber), want, mode, n, name)
				check.Equal(t, d.Told(name, emu.Green), "", mode, name)
			}
		}
	}
}

func TestTheHintIsTheShortestWay(t *testing.T) {
	// The volume knob has the width, too. That is nearer than pressing the filter knob, but not while a turn of that one is enough.
	t.Parallel()
	d := NewSaved(t)
	d.Set("Filter Mode", 1)
	d.Set("VOL", 5)
	check.Equal(t, d.Value("VOL"), "Filter Width")
	for _, want := range []string{"VOL knob: hold, turn", "Filter knob: turn it", "VOL knob: hold, turn"} {
		check.Equal(t, d.Told("Filter Width", emu.Amber), want)
		d.Press(KeyFilter)
	}
}

func TestTheFilterKnobDoesWhatItsHintSays(t *testing.T) {
	// Whatever state it is in: doing that changes this setting and no other.
	t.Parallel()
	todo := map[string]func(*Desk){"turn it": func(*Desk) {}, "press, turn": func(d *Desk) { d.Press(KeyFilter) },
		"press 2 times": func(d *Desk) { d.Press(KeyFilter); d.Press(KeyFilter) }, "hold, turn": func(d *Desk) { d.Hold(KeyFilter) }}
	seen := map[string]bool{}
	for _, name := range append(slices.Clone(filterLineNames), "Squelch") {
		for first, before := range []func(*Desk){func(*Desk) {}, func(d *Desk) { d.Press(KeyFilter) }, func(d *Desk) { d.Press(KeyFilter); d.Press(KeyFilter) },
			func(d *Desk) { d.Press(KeyFilter); d.Press(KeyFilter); d.Hold(KeyFilter) }} {
			d := NewSaved(t)
			d.SetMode(0, CW)
			d.Set("Filter Mode", 1)
			if name == "Filter Low" || name == "Filter High" {
				d.Set("Filter Mode", 1)
			}
			d.Set("KNOB", 7+3) // Squelch
			before(d)
			values := func() (out []string) {
				for _, line := range append(slices.Clone(filterLineNames), "Squelch") {
					out = append(out, d.Value(line))
				}
				return out
			}
			at, was := slices.Index(append(slices.Clone(filterLineNames), "Squelch"), name), values()
			hint, ok := strings.CutPrefix(d.Told(name, emu.Amber), "Filter knob: ")
			check.That(t, ok && todo[hint] != nil, "%s has the hint %q", name, hint)
			seen[hint] = true
			todo[hint](d)
			d.Turn(emu.Filter, 2)
			d.Passes(2)
			now := values()
			var others []string // that belong to it: a width moves both ends, and a low end moves the width and the center
			for n, line := range append(slices.Clone(filterLineNames), "Squelch") {
				if now[n] != was[n] {
					others = append(others, line)
				}
			}
			check.That(t, now[at] != was[at], "%s, %d: %q has only changed %v", name, first, hint, others)
			want := map[string][]string{"Filter Width": {"Filter Width", "Filter Low", "Filter High"}, "Filter Center": {"Filter Center", "Filter Low", "Filter High"},
				"Filter Low": {"Filter Width", "Filter Center", "Filter Low"}, "Filter High": {"Filter Width", "Filter Center", "Filter High"}, "Squelch": {"Squelch"}}[name]
			check.Equal(t, others, want, name, first)
		}
	}
	check.Equal(t, len(seen), len(todo))
}

func TestSquelch(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	check.Equal(t, Values(t, d.In("Squelch", Acts(Times(10, ByKnob(1)), ByKnob(-99))...)), strings.Fields("Off 1 2 3 4 5 6 7 8 9 9 Off"))
	d.Set("Squelch", 4)
	check.Equal(t, sentNow(d)[0x2D], byte(4))
}

// ---- what depends on the VFO, the mode and the band ----

func TestEachVFOHasItsOwnAGCAndPreamp(t *testing.T) {
	t.Parallel()
	for vfo := range 2 {
		d := NewSaved(t)
		d.PutByte(inUse, d.Byte(inUse)&^1|vfo)
		d.PutByte(Settings+0x10*vfo+8, 2)
		d.PutByte(Settings+0x10*vfo+10, 1)
		before := sentNow(d)
		AreLines(t, d.In("AGC", ByKnob(1), ByDial(1), ByDial(1), ByKnob(1)),
			Line("AGC", "Slow"), Line("AGC", "Fast"), Line("RF Gain", "50 %"), Line("PRE/ATT", "Attenuator"), Line("PRE/ATT", "Off"))
		check.Equal(t, Changes(sentNow(d), before), map[int]byte{16*vfo + 8: 0, 16*vfo + 10: 2})
	}
}

func TestAGCAndPreampHaveTheNamesThatTheMainScreenHas(t *testing.T) {
	// There it says AGC-A, AGC-S or AGC-F, and has a P or an A in a box.
	t.Parallel()
	d := NewSaved(t)
	shown := map[string]string{}
	for range 4 {
		name := Marked(t, d.In("AGC", ByKnob(1))[1]).Value
		d.Passes(5)
		shown[name] = emu.Reader{Picture: d.LCD, T: t}.Text(83, 2, 5, emu.Small).Text
	}
	check.Equal(t, []string{shown["Auto"], shown["Slow"], shown["Fast"]}, []string{"AGC-A", "AGC-S", "AGC-F"})
	check.That(t, len(shown) == 4 && !slices.Contains([]string{"AGC-A", "AGC-S", "AGC-F"}, shown["Off"]), "without it is %q", shown["Off"])
	boxes := map[string][11][12]uint16{}
	for range 3 {
		name := Marked(t, d.In("PRE/ATT", ByKnob(1))[1]).Value
		d.Passes(5)
		var box [11][12]uint16
		for y := range box {
			copy(box[y][:], d.LCD[y][:])
		}
		boxes[name] = box
	}
	check.That(t, boxes["Off"] == [11][12]uint16{} && boxes["Preamp"] != boxes["Attenuator"], "the boxes are the same")
}

func TestXITFromTheMenuCountsForTheEdgeOfTheBand(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Put(Settings+4, 14_349_900)
	d.Passes(5)
	check.That(t, d.MayTransmit(), "it may not transmit in the band")
	for _, way := range []struct {
		clicks, xit int
		may         bool
	}{{9, 90, true}, {2, 110, false}, {-20, -90, true}} {
		d.Set("XIT", way.clicks)
		d.Passes(5)
		check.Equal(t, []any{d.XIT(), d.RIT(), d.MayTransmit()}, []any{way.xit, 0, way.may})
	}
}

func TestRITAndXITLeaveEachOtherAlone(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	seen := d.In("RIT", ByKnob(-3), pressVol, ByKnob(-4), pressVol, ByKnob(1), ByDial(1), ByKnob(2), ByDial(-1))
	check.Equal(t, Values(t, seen), []string{"00 Hz", "-30 Hz", "-030 Hz", "-430 Hz", "-430 Hz", "-429 Hz", "00 Hz", "20 Hz", "-429 Hz"})
	check.Equal(t, [2]int{d.RIT(), d.XIT()}, [2]int{-429, 20})
	d.Put(Offsets, -30) // stock leaves ones where we keep XIT
	check.Equal(t, d.Value("XIT"), "00 Hz")
	d.Set("RIT", 4)
	check.Equal(t, d.Word(Offsets), 10)
}

func TestNothingOnThePageIsOutOfDate(t *testing.T) {
	// Whatever a click changes, also on the lines around, looks as if the menu had been opened just now.
	t.Parallel()
	for _, name := range lineNames {
		check.Each(t, name, func(t *testing.T) {
			d := NewSaved(t)
			d.SetMode(0, CW)
			d.Set("Filter Mode", 1)
			for _, click := range []int{1, 1, -1} {
				seen := d.In(name, ByKnob(click))
				equalPictures(t, seen[len(seen)-1], d.System(stay, Close)[0], click)
			}
		})
	}
}

// ---- the filters ----

func withMode(t testing.TB, mode int, kind FilterKind) *Desk {
	t.Helper()
	d := NewSaved(t)
	d.SetMode(0, mode)
	if kind != StockFilters {
		d.Set("Filter Mode", kind.Byte())
	}
	return d
}

// passbandOf are the ends of the one that is in use, from the carrier. Both windows of stock have to be the same.
func passbandOf(d *Desk) [2]int {
	d.T.Helper()
	d.Passes(2)
	w := emu.AsWords(d.Read(d.Call(0x08008C04, d.Byte(Settings+AtMode))+12, 16))
	check.Equal(d.T, [2]int(w[:2]), [2]int(w[2:]), "the two windows")
	return [2]int(w[:2])
}

func filterLines(t testing.TB, p *emu.Picture) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, line := range PageOf(t, p).Lines {
		if name, ok := strings.CutPrefix(line.Name, "Filter "); ok {
			out[name] = line.Value
		}
	}
	return out
}

func TestTheFourLinesOfAFilter(t *testing.T) {
	// They always belong together, and show what is heard, so in CW with the tone added.
	t.Parallel()
	for mode, tone := range map[int]int{USB: 0, LSB: 0, UData: 0, CW: 800, CWR: 800} {
		for kind, kindName := range map[FilterKind]string{Simple: "Simple", EdgeFilters: "Edges"} {
			check.Each(t, fmt.Sprint(mode, kindName), func(t *testing.T) {
				d := withMode(t, mode, kind)
				now := passbandOf(d)
				for _, act := range []struct {
					name   string
					clicks int
				}{{"Width", -3}, {"Center", 2}, {"Low", 1}, {"High", -2}, {"Width", 4}, {"Center", -1}, {"Low", -1}, {"High", 3}} {
					old := now
					picture := d.In("Filter "+act.name, ByKnob(act.clicks), ByDial(10))[1]
					now = passbandOf(d)
					low, high := now[0], now[1]
					lines := filterLines(t, d.In("Filter Center")[0])
					check.Equal(t, lines, map[string]string{"Mode": kindName, "Width": strconv.Itoa(high - low), "Low": strconv.Itoa(low + tone),
						"High": strconv.Itoa(high + tone), "Center": strconv.Itoa((low+high-(high-low)%100)/2 + tone)})
					shown := filterLines(t, picture)
					check.That(t, shown[act.name] != "", "%s is not on the page", act.name)
					for name, value := range shown {
						check.Equal(t, value, lines[name], name)
					}
					byLow, byHigh := low-old[0], high-old[1]
					want := map[string][3]int{"Width": {byLow, byHigh, byHigh - byLow}, "Center": {byLow, byLow, byLow}, "Low": {byLow, 0, byLow},
						"High": {0, byHigh, byHigh}}[act.name]
					check.Equal(t, [3]int{byLow, byHigh, want[2]}, [3]int{want[0], want[1], 50 * act.clicks}, act.name)
				}
			})
		}
	}
}

func TestTheEndsOfTheFilterLines(t *testing.T) {
	t.Parallel()
	for mode, limits := range map[int][2]int{USB: {50, 4600}, LSB: {50, 4600}, UData: {50, 4600}, CW: {100, 1500}, CWR: {100, 1500}} {
		check.Each(t, mode, func(t *testing.T) {
			lowest, highest := strconv.Itoa(limits[0]), strconv.Itoa(limits[1])
			endsOf := func(name string, clicks ...int) []string {
				return Values(t, withMode(t, mode, Simple).In("Filter "+name, Map(clicks, ByKnob)...))[1:]
			}
			check.Equal(t, endsOf("Width", -999, 999), []string{"50", strconv.Itoa(limits[1] - limits[0])})
			check.Equal(t, endsOf("Low", -999), []string{lowest})
			check.Equal(t, endsOf("High", 999), []string{highest})
			d := withMode(t, mode, Simple)
			d.Set("Filter Low", 999)
			at := passbandOf(d)
			check.Equal(t, at[1]-at[0], 50)
			d.Set("Filter High", -999)
			check.Equal(t, passbandOf(d), at) // the ends never meet
			for clicks, line := range map[int]Couple{999: {"Filter High", highest}, -999: {"Filter Low", lowest}} {
				d.Set("Filter Center", clicks)
				check.Equal(t, d.Value(line.name), line.value)
				at = passbandOf(d)
				check.Equal(t, at[1]-at[0], 50)
			}
		})
	}
}

// Couple is a line and its value.
type Couple struct{ name, value string }

func TestAWideFilterGivesTheCenterBack(t *testing.T) {
	t.Parallel()
	d := withMode(t, USB, Simple)
	check.Equal(t, passbandOf(d), [2]int{300, 3000})
	d.Set("Filter Width", 30)
	check.Equal(t, passbandOf(d), [2]int{50, 4250}) // it has pushed the center
	d.Set("Filter Width", -30)
	check.Equal(t, passbandOf(d), [2]int{300, 3000})
	d.In("Filter Width", ByKnob(30), ByDial(2), ByKnob(1), ByKnob(-1), ByDial(-2), ByKnob(-30))
	check.Equal(t, passbandOf(d), [2]int{800, 3500}) // not after one of the ends has been set, even if it is back again
}

func TestAMAndFMOnlyHaveAWidth(t *testing.T) {
	t.Parallel()
	for mode, width := range map[int]int{AM: 6000, FM: 9000} {
		check.Each(t, mode, func(t *testing.T) {
			d := withMode(t, mode, Simple)
			check.Equal(t, filterLines(t, d.In("Filter Center")[0]),
				map[string]string{"Mode": "Simple", "Width": strconv.Itoa(width), "Center": "---", "Low": "---", "High": "---"})
			seen := Values(t, d.In("Filter Width", ByKnob(1), ByKnob(-1), ByKnob(-2), ByKnob(1), ByKnob(-999), ByKnob(1)))
			check.Equal(t, seen, Map([]int{width, width, width - 100, width - 200, width - 100, 100, 200}, strconv.Itoa)) // the same on both sides
			for _, name := range []string{"Filter Center", "Filter Low", "Filter High"} {
				check.Equal(t, passbandOf(d), [2]int{-100, 100})
				d.In(name, ByKnob(5), ByKnob(-7))
				check.Equal(t, d.Told(name, emu.Amber), "AM, FM: only Filter Width")
			}
			check.Equal(t, passbandOf(d), [2]int{-100, 100})
			check.Equal(t, Told(d.Page("Filter Width"), emu.Amber), []string{"Filter knob: press, turn"})
		})
	}
}

func TestTheHelpIsRightAboutTheFilterKnob(t *testing.T) {
	t.Parallel()
	for kind, says := range map[FilterKind]string{StockFilters: "Overlap of two filters", Simple: "Width. Press for center", EdgeFilters: "Low end. Press for high"} {
		check.Each(t, kind, func(t *testing.T) {
			check.Equal(t, withMode(t, USB, kind).Told("Filter Mode", emu.Green), says)
			m := NewFilters(t, FilterView{Mode: USB, Simple: kind.Byte()}, "filter-head")
			m.Quiet()
			m.Knob(0) // the first press only wakes it up
			see := func() [4]int { return [4]int(m.Windows(ClassSSB)[3:]) }
			start := see()
			low, high := start[0], start[1]
			check.Equal(t, start, [4]int{low, high, low, high})
			m.Knob(-1)
			turned := see()
			m.Knob(0)
			check.Equal(t, see(), turned)
			m.Knob(-1)
			pressed := see()
			if kind == StockFilters { // one of the two, and then the other
				check.Equal(t, turned, [4]int{low - 50, high - 50, low, high})
				check.Equal(t, pressed, [4]int{low - 50, high - 50, low - 50, high - 50})
				return
			}
			byTurn, byPress := [2]int{turned[0] - low, turned[1] - high}, [2]int{pressed[0] - turned[0], pressed[1] - turned[1]}
			if kind == Simple {
				check.That(t, byTurn[1] < byTurn[0] && byPress[0] == byPress[1] && byPress[0] < 0, "the knob does %v and then %v", byTurn, byPress)
			} else {
				check.That(t, byTurn[0] < 0 && byTurn[1] == 0 && byPress[0] == 0 && byPress[1] < 0, "the knob does %v and then %v", byTurn, byPress)
			}
		})
	}
}

func TestStocksFilterWindowsAreLeftAlone(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	before := allFilters(d)
	for _, name := range []string{"Filter Width", "Filter Center", "Filter Low", "Filter High"} {
		check.Equal(t, Values(t, d.In(name, ByKnob(5), ByKnob(-7))), []string{"---", "---", "---"})
		check.Equal(t, d.Told(name, emu.Amber), "Not with Filter Mode Stock")
		check.That(t, !PageOf(t, d.In(name, pressDial)[1]).Editing, "%s: there is nothing to go into", name)
	}
	check.That(t, allFilters(d) == before, "the filters have changed")
}

func TestTheWidthCanBeSetRightAfterTheFilterMode(t *testing.T) {
	// It is put to use when its line is left. The lines below tell before that what it will be, and nothing is lost on the way past Stock.
	t.Parallel()
	ready := func() (*Desk, int) { // stock's two windows overlap from 700 to 3000 Hz
		d := NewSaved(t)
		f := d.Word(0x20000014)
		d.Put(f+12, 300, 3000, 700, 3400)
		return d, f
	}
	once, f := ready()
	windows := once.Read(f, 28)
	seen := once.In("Filter Mode", ByKnob(1), ByKnob(1), ByKnob(1), ByKnob(1), ByKnob(0), ByDial(1), ByKnob(-3))
	check.Equal(t, Map(seen, func(p *emu.Picture) string { return filterLines(t, p)["Width"] }),
		[]string{"---", "2300", "2300", "---", "2300", "2300", "2300", "2150"})
	twice, _ := ready()
	twice.Set("Filter Mode", 1)
	check.Equal(t, emu.AsWords(twice.Read(f+12, 16)), []int{700, 3000, 700, 3000})
	twice.Set("Filter Width", -3)
	alike(t, once, twice)
	past, _ := ready()
	past.In("Filter Mode", Acts(Times(3, ByKnob(1)), ByDial(1))...)
	check.Equal(t, past.Read(f, 28), windows) // Stock again
}

func TestTheCWToneTakesTheFilterAlongAsItsButtonDoes(t *testing.T) {
	t.Parallel()
	a, b := withMode(t, CW, Simple), withMode(t, CW, Simple)
	a.Set("Filter Low", -99)
	b.Set("Filter Low", -99)
	byButton(t, a, "CW Tone", -40)
	b.Set("CW Tone", -40)
	alike(t, a, b)
	low := passbandOf(b)[0]
	check.That(t, low >= -400+50, "the filter begins at %d", low)
	check.Equal(t, b.Value("Filter Low"), strconv.Itoa(low+400))
}

// ---- messages ----

func TestMessages(t *testing.T) {
	// A knob chooses one, a press opens its page, and EXIT comes back to the menu. Not in a mode that cannot send it. The dial needs a press more:
	// the first one goes in.
	t.Parallel()
	for mode := range 8 {
		for _, kind := range []struct {
			name, why string
			able      bool
		}{{"CW Message", "Only in CW and CWR", mode == CW || mode == CWR},
			{"Voice Message", "Only in LSB, USB, AM, FM", slices.Contains([]int{LSB, USB, AM, FM}, mode)}} {
			check.Each(t, fmt.Sprint(mode, kind.name), func(t *testing.T) {
				d := withMode(t, mode, StockFilters)
				d.LetsGo()
				for n, way := range [][]Act{{ByKnob(2), pressKnob}, {ByVolume(2), pressVol}, {ByKnob(2), pressDial, pressDial}, {pressDial, ByDial(2), pressDial}} {
					acts := slices.Clone(way)
					if kind.able {
						acts = append(acts, next, ByKnob(5))
					} else {
						acts = append(acts, ByKnob(0))
					}
					seen := d.In(kind.name, acts...)
					third := d.System(ByKnob(-9), ByKnob(2), Close)[1]
					check.Equal(t, Marked(t, seen[0]).Value, "1")
					check.Equal(t, Marked(t, third).Value, "3")
					for m, p := range seen[1:len(way)] {
						check.Equal(t, PageOf(t, p).Editing, n == 3 || n == 2 && m == 1, "%d: picture %d", n, m)
					}
					inside, back := seen[len(way)], seen[len(way)+1]
					equalPictures(t, back, third)
					if kind.able {
						check.Equal(t, emu.Reader{Picture: inside, T: t}.Text(3, 0, len(kind.name)+2, emu.Large).Text, kind.name+" 3")
						check.Equal(t, Marked(t, seen[len(way)+2]).Value, "4")
					} else {
						equalPictures(t, inside, third)
						check.Equal(t, d.Told(kind.name, emu.Amber), kind.why)
					}
					check.Equal(t, d.Byte(FuncIsOn), 0)
					d.Set(kind.name, -9)
				}
			})
		}
	}
}

func inGreen(t testing.TB, p *emu.Picture) string {
	t.Helper()
	return strings.Join(Told(PageOf(t, p), emu.Green), " ")
}

func TestTheMenuShowsHowAMessageBegins(t *testing.T) {
	t.Parallel()
	d := withMode(t, CW, StockFilters)
	d.LetsGo()
	d.Write(emu.MessagesPage, Messages(map[int]Message{1: {Text: "CQ CQ DE NR7Y NR7Y NR7Y PSE K", Pause: 4}, 3: {Text: "TU 73"}}, [4]byte{}))
	check.Equal(t, Map(d.In("CW Message", Times(3, ByKnob(1))...), func(p *emu.Picture) string { return inGreen(t, p) }),
		[]string{"CQ CQ DE NR7Y NR7Y NR7Y PS", "(empty)", "TU 73", "(empty)"})
	seen := d.In("CW Message", Acts(ByKnob(-9), ByKnob(1), pressVol, Typed("K"), Key(KeyPre))...)
	check.Equal(t, inGreen(t, seen[len(seen)-1]), "K") // it was saved, and the menu knows
}

func TestTheMenuShowsAMessageThatCannotBeSentNow(t *testing.T) {
	// In green what it says, in amber why it cannot be opened.
	t.Parallel()
	d := withMode(t, USB, StockFilters)
	d.LetsGo()
	d.Write(emu.MessagesPage, Messages(map[int]Message{1: {Text: "TU 73"}}, [4]byte{}))
	check.Equal(t, d.Page("CW Message").Help,
		[]emu.HelpLine{helpLine("Press to write or change.", emu.Light), helpLine("TU 73", emu.Green), helpLine("Only in CW and CWR", emu.Amber)})
}

func TestTheHelpKnowsHowAMessageIsSent(t *testing.T) {
	// Hold MODE or BAND, left or right.
	t.Parallel()
	for n := 1; n < 5; n++ {
		d, all := withMode(t, CW, StockFilters), map[int]Message{}
		for i := 1; i < 5; i++ {
			all[i] = Message{Text: "EEE"}
		}
		d.Write(emu.MessagesPage, Messages(all, [4]byte{}))
		for _, name := range []string{"CW Message", "Voice Message"} {
			d.In(name, ByKnob(-9), ByKnob(n-1))
		}
		said := d.Told("CW Message", emu.Amber)
		d.SetMode(0, USB)
		check.Equal(t, d.Told("Voice Message", emu.Amber), said)
		d.SetMode(0, CW)
		where, ok := strings.CutPrefix(said, "Send it: hold ")
		key := map[string]int{"MODE left": 0x18, "MODE right": 0x28, "BAND left": 0x48, "BAND right": 0x88}[where]
		check.That(t, ok && key != 0, "the help says %q", said)
		d.Hold(key)
		check.Equal(t, d.Byte(Playing), n)
	}
}
