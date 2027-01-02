package menu

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Changing something.

const (
	ours    = FilterMode // three bytes of ours in the settings
	clockAt = 0x20008068 // RCLK Tune
	eraseAt = 0x0800542C
	writeAt = 0x080054F8
	pollAt  = 0x08012EA4 // the menu looks at the knobs
)

// flashAfter is what changes after this has been done on a line. It counts at once, and a power cycle must not undo it.
func flashAfter(t *testing.T, name string, acts ...Act) (map[int]byte, emu.Line) {
	t.Helper()
	d := NewSaved(t)
	before := d.Kept()
	pictures := d.In(name, acts...)
	after := d.Kept()
	d.Call(saveSettings) // stock saves its settings, and saved-head ours, when it is switched off
	PowerOn(d.Head)
	check.Equal(t, d.Read(Stored, StoredSize), after.Stock)
	check.Equal(t, d.Read(OurSaved, 0x58), after.Ours[:0x58])
	return after.Since(before), Marked(t, pictures[len(pictures)-1])
}

func TestNothingIsWrittenIfNothingChanged(t *testing.T) {
	// The flash wears out. A change is written once, when the menu closes, whatever has been done in between: two words, and nothing is erased.
	t.Parallel()
	d, erased, words := NewSaved(t), 0, 0
	d.On(eraseAt, func() { erased++ })
	d.On(writeAt, func() { words++ })
	wrote := func(settings int) {
		t.Helper()
		check.Equal(t, words, 2*settings)
	}
	d.System(GoTo("Backlight"), ByDial(5), next, pin, exit, exit)
	wrote(19) // the first favorite also clears the places of all others
	words = 0
	d.System(ByDial(3), exit)
	d.System(stay, Close)
	d.In("Backlight", ByKnob(1), ByKnob(-1))
	d.In("VFO Scroll", ByKnob(1), ByKnob(-1))
	d.Menu(KeyVolume, ByKnob(3), exit)
	d.Menu(KeyVolume, ok)
	wrote(0)
	d.System(GoTo("Backlight"), ByKnob(1), ByKnob(-2), ByDial(-1), ByKnob(1), ByDial(9), ByKnob(1), exit, exit)
	wrote(2) // these are three settings in two words
	d.Kept()
	d.Menu(KeyVolume, ByKnob(3), ok)
	wrote(3)
	d.Kept()
	d.Set("VFO Scroll", 1)
	wrote(4)
	d.Set("Recenter", 1)
	d.In("Recenter", pin)
	wrote(6)
	check.Equal(t, erased, 0)
}

type becomes = map[int]byte

func TestEveryLineChangesItsOwnSettingAndNothingElse(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		clicks int
		becomes
		value string
	}{
		{"Filter Mode", 1, becomes{ours: 1}, "Simple"},
		{"Key Debounce", 3, becomes{ours + 2: 8 ^ 5}, "8 ms"},
		{"Key Debounce", -5, becomes{ours + 2: 5}, "Off"},
		{"Battery", 1, becomes{ours + 1: 1}, "Li-ion 3S"},
		{"Battery", -1, becomes{ours + 1: 3}, "Off"},
		{"Band Stack", 1, becomes{0x2000806C: 1}, "Full"},
		{"RCLK Tune", 7, becomes{clockAt: 7}, "7 Hz"},
		{"RCLK Tune", -7, becomes{clockAt: 249, clockAt + 1: 255, clockAt + 2: 255, clockAt + 3: 255}, "-7 Hz"},
		{"Backlight", -3, becomes{0x2000800C: 50}, "50 %"},
		{"Dim After", 2, becomes{Newer + 1: 2}, "30 s"},
		{"Dim After", -1, becomes{Newer + 1: 6}, "10 min"},
		{"Low Batt Power", 5, becomes{Newer + 2: 5}, "5 W"},
		{"Low Batt Power", 25, becomes{Newer + 2: 20}, "20 W"},
		{"CW Focus", 1, becomes{Newer + 3: 1}, "On"},
		{"CW Focus", -1, becomes{Newer + 3: 0}, "Off"},
		{"Decoder Style", 1, becomes{Newer + 3: 2}, "Big"},
		{"Decoder Style", -1, becomes{Newer + 3: 0}, "Thin"},
		{"Stuck Key", 1, becomes{Newer + 4: 0xF4}, "20 s"},
		{"Stuck Key", -2, becomes{Newer + 4: 0xF1}, "Off"},
		{"Stuck Key", 9, becomes{Newer + 4: 0xF6}, "60 s"},
		{"Contrast", 1, becomes{Newer + 4: 0xDF}, "Medium"},
		{"Contrast", 2, becomes{Newer + 4: 0xEF}, "High"},
		{"TX Limit", -1, becomes{Newer + 5: 0xF5}, "5 min"},
		{"TX Limit", -5, becomes{Newer + 5: 0xF1}, "Off"},
		{"TX Limit", 9, becomes{Newer + 5: 0xF9}, "30 min"},
		{"Recenter", 1, becomes{Newer + 5: 0x1F}, "3 s"},
		{"Recenter", 9, becomes{Newer + 5: 0x3F}, "10 s"},
		{"VFO Scroll", 1, becomes{More + 1: 2}, "Straight"},
		{"VFO Scroll", 2, becomes{More + 1: 4}, "Push"},
		{"VFO Scroll", -1, becomes{More + 1: 6}, "Page"},
		{"Palette", 9, becomes{0x20007FDB: 9}, "Pink"},
		{"Text Color", -1, becomes{0x20007FDB: 7 << 4}, "Red"},
		{"AUX IN Volume", 2, becomes{0x20008014: 10}, "10"},
		{"AUX OUT Volume", -4, becomes{0x20008010: 11}, "11"},
		{"Power Beep", -1, becomes{0x20008070: 0}, "Off"},
		{"Power Beep", 3, becomes{}, "Tune"},
		{"Power Beep", 1, becomes{0x20008070: 0, ours + 1: 0x80}, "Dit dit"},
		{"Power On", 1, becomes{ours: 1 << 6}, "Refit"},
		{"Power On", 2, becomes{ours: 3 << 6}, "Noise"},
		{"Power On", -1, becomes{ours: 2 << 6}, "Stock"},
		{"Power On", 3, becomes{ours - 2: 8}, "Fade in"},
		{"Power Off", 1, becomes{ours: 1 << 4}, "Band fade"},
		{"Power Off", -1, becomes{ours: 2 << 4}, "Stock"},
		{"Sidetone", 1, becomes{ours + 1: 1 << 4}, "Warm"},
		{"Sidetone", -1, becomes{ours + 1: 2 << 4}, "Stock"},
		{"Digital NR", 1, becomes{More: 0xA0}, "Low"},
		{"Digital NR", 2, becomes{More: 0x20}, "Medium"},
		{"Digital NR", -1, becomes{More: 0x60}, "High"},
		{"Auto Notch", 1, becomes{More + 1: 1}, "On"},
		{"Mic Up/Dn", 1, becomes{0x20007FE0: 1}, "Band"},
		{"Mic Up/Dn", 2, becomes{0x20007FE0: 2}, "Volume"},
		{"Mic F1", 1, becomes{0x20007FE4: 1}, "Split"},
		{"Mic F1", 2, becomes{0x20007FE4: 2}, "NB"},
		{"Mic F1", -2, becomes{0x20007FE4: 3}, "Compressor"},
		{"Mic F2", 3, becomes{0x20007FE8: 4}, "AGC"},
		{"Clean TX", -1, becomes{ours + 1: 0x40}, "Off"},
		{"Fast Dial", 2, becomes{More: 2}, "Medium"},
		{"Fast Dial", -1, becomes{More: 3}, "High"},
		{"License", 1, becomes{More: 1 << 2}, "Technician"},
		{"License", 4, becomes{More: 4 << 2}, "Extra"},
		{"KNOB", 1, becomes{0x20007FEC: 6}, "Freq 10 kHz"},
		{"KNOB", -1, becomes{0x20007FEC: 1, Latest + 1: 0xFE}, "Mic Gain"},
		{"VOL", -1, becomes{0x20007FD8: 1, Latest + 1: 0xFD}, "Mic Gain"},
		{"VOL", -2, becomes{0x20007FD8: 13}, "CW Volume"},
		{"VOL", 8, becomes{0x20007FD8: 14, 0x20007FEC: 16}, "Filter High"},
		{"VOL", 9, becomes{Latest + 1: 0xFD}, "Notch Pitch"},
		{"MW", 1, becomes{0x20007FD9: 3}, "Noise Blanker"},
		{"MW", 12, becomes{0x20007FD9: 14}, "CW Focus"},
		{"MW", 13, becomes{0x20007FD9: 1, Latest: 0xF7}, "Split"},
		{"A/B", 1, becomes{0x20007FDA: 2}, "Filter Mode"},
		{"PRE", 1, becomes{0x20007FD8: 8 << 4}, "Notch"},
		{"CMP", 1, becomes{0x20007FD9: 11 << 4}, "CW Auto Tune"},
		{"NB", 1, becomes{0x20007FDA: 9 << 4}, "Notch On/Off"},
		{"NB", 10, becomes{0x20007FDA: 4 << 4, Latest: 0x7F}, "Favorites"},
		{"F+PRE", 1, becomes{Latest + 1: 0x87}, "Break-In"},
		{"F+PRE", 16, becomes{Latest + 1: 0xC3}, "Daylight"},
		{"F+VM", -1, becomes{Latest + 1: 0x7F, Latest + 2: 0xF9}, "Favorites"},
		{"Low Power", 1, becomes{Latest + 2: 0x4F, Latest + 3: 0xFE}, "2 W"},
		{"Low Power", -9, becomes{Latest + 2: 0x0F, Latest + 3: 0xFE}, "0.1 W"},
		{"FUNC Wink", -1, becomes{Latest + 3: 0xBF}, "Off"},
		{"FUNC Wink", 1, becomes{}, "On"},
		{"FM Tone", 13, becomes{OurSaved + 84: 13, OurSaved + 85: 0}, "100.0 Hz"},
		{"FM Tone", 99, becomes{OurSaved + 84: 50, OurSaved + 85: 0}, "254.1 Hz"},
		{"FM Shift", 1, becomes{OurSaved + 84: 0x80, OurSaved + 85: 0}, "-100 kHz"},
		{"FM Deviation", 1, becomes{OurSaved + 84: 0x40, OurSaved + 85: 0}, "Wide"},
		{"Peak Width", 1, becomes{ours: 3 << 2}, "150 Hz"},
		{"Peak Width", -1, becomes{ours: 1 << 2}, "40 Hz"},
		{"Peak Width", 9, becomes{ours: 3 << 2}, "150 Hz"},
		{"Notch Width", 4, becomes{OurSaved + 2: 0, OurSaved + 3: 6 << 4}, "1000 Hz"},
		{"Notch Width", -5, becomes{OurSaved + 2: 0, OurSaved + 3: 0}, "50 Hz"},
		{"Notch Pitch", 10, becomes{OurSaved + 2: 0x26, OurSaved + 3: 0x22}, "1100 Hz"},
	} {
		check.Each(t, fmt.Sprint(c.name, " ", c.clicks), func(t *testing.T) {
			one, times := 1, c.clicks
			if times < 0 {
				one, times = -1, -times
			}
			for _, acts := range [][]Act{{ByKnob(c.clicks)}, Times(times, ByKnob(one))} {
				got, line := flashAfter(t, c.name, acts...)
				check.Equal(t, got, c.becomes)
				check.Equal(t, line, Line(c.name, c.value))
			}
		})
	}
}

func TestStocksSettingsHaveStocksRangesAndWords(t *testing.T) {
	t.Parallel()
	const table = 0x08020A68 // its own
	for n, c := range [][2]string{{"Mic Up/Dn", "Handle Up Down:"}, {"Mic F1", "Handle F1:"}, {"Mic F2", "Handle F2:"}, {"Backlight", "LCD BL:"},
		{"AUX IN Volume", "AUX IN Volum:"}, {"AUX OUT Volume", "AUX OUT Volum:"}, {"RCLK Tune", "RCLK Tune:"}, {"Band Stack", "Band Stack Mode:"},
		{"Power Beep", "ON/OFF Beep:"}} {
		check.Each(t, c[0], func(t *testing.T) {
			h, at := emu.NewHead(t, "head"), table+0x34*n
			where, low, high := h.Word(at+0x10), h.Word(at+0x18), h.Word(at+0x1C)
			check.Equal(t, h.Text(h.Word(at)), c[1])
			d, seen := NewSaved(t), map[int]bool{}
			acts := []Act{ByKnob(5000), ByKnob(1), ByKnob(-9000), ByKnob(-1)}
			if high-low <= 20 {
				acts = Acts(Times(high-low+3, ByKnob(1)), Times(2*(high-low)+3, ByKnob(-1)))
			}
			d.On(pollAt, func() { seen[d.Word(where)] = true })
			d.In(c[0], acts...)
			least, most := low, high
			for value := range seen {
				least, most = min(least, value), max(most, value)
			}
			check.That(t, seen[low] && seen[high] && least == low && most == high, "%d to %d, in stock %d to %d", least, most, low, high)
			check.That(t, high-low > 20 || len(seen) == high-low+1, "there are only %d values", len(seen))
		})
	}
}

func TestNumbersAndSwitchesHaveTwoEndsAndNamesGoRound(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		clicks int
		value  string
	}{{"Key Debounce", 99, "15 ms"}, {"Key Debounce", -99, "Off"}, {"AUX IN Volume", 99, "15"}, {"AUX IN Volume", -99, "0"},
		{"Backlight", 99, "100 %"}, {"Backlight", -99, "10 %"}, {"Filter Mode", 5, "Edges"}, {"Filter Mode", -2, "Simple"}, {"Power Beep", 5, "Off"},
		{"Band Stack", -5, "Ham"}, {"Battery", 5, "Li-ion 3S"}, {"Palette", -11, "Pink"}, {"Mic Up/Dn", 3, "Frequency"}, {"KNOB", 19, "Freq 10 kHz"},
		{"NB", -19, "Span Wide"}, {"Peak Filter", 3, "On"}, {"Peak Width", -9, "40 Hz"}, {"Notch Width", 20, "1500 Hz"}, {"Notch", -1, "Off"},
		{"Notch Follow", 1, "On"}} {
		check.Equal(t, Marked(t, NewSaved(t).In(c.name, ByKnob(c.clicks))[1]), Line(c.name, c.value))
	}
}

// place is a line with the marked digit of its value, and whether the menu is in it.
type place struct {
	value string
	digit int
	in    bool
}

func places(t *testing.T, pictures []*emu.Picture) []place {
	t.Helper()
	return Map(PagesOf(t, pictures), func(p emu.Page) place { return place{p.Lines[p.At].Value, p.Digit, p.Editing} })
}

const none = -1

func TestTheDialGoesThroughTheDigits(t *testing.T) {
	// In with the first press, out with the last one, back at the digit that it began with.
	t.Parallel()
	d := NewSaved(t)
	seen := d.In("RCLK Tune", ByKnob(-3), pressDial, ByDial(-2), pressDial, ByDial(-3), pressDial, ByDial(-1), ByKnob(-1), pressDial, ByDial(-1), ByKnob(1))
	check.Equal(t, places(t, seen), []place{{"0 Hz", 0, false}, {"-3 Hz", 1, false}, {"-3 Hz", 1, true}, {"-5 Hz", 1, true}, {"-05 Hz", 1, true},
		{"-35 Hz", 1, true}, {"-035 Hz", 1, true}, {"-135 Hz", 1, true}, {"-235 Hz", 1, true}, {"-235 Hz", 3, false}, {"Tune", none, false}, {"Dit dit", none, false}})
	seen = d.In("RIT", pressDial, ByDial(3), pressKnob, ByDial(2), pressVol, ByDial(1), pressDial) // every knob's press does it
	check.Equal(t, places(t, seen), []place{{"00 Hz", 0, false}, {"00 Hz", 0, true}, {"30 Hz", 0, true}, {"030 Hz", 0, true}, {"230 Hz", 0, true},
		{"230 Hz", 2, true}, {"231 Hz", 2, true}, {"231 Hz", 1, false}})
	seen = d.In("RIT", pressVol, pressDial, pressDial, exit)
	for n, want := range []place{{"", 0, false}, {"", 1, true}, {"", 0, true}, {"", 1, false}} {
		got := places(t, seen[1:])[n]
		got.value = ""
		check.Equal(t, got, want, n)
	}
}

func TestAPressGoesOnToTheNextDigit(t *testing.T) {
	// The small knobs need not go in first.
	t.Parallel()
	type value struct {
		text  string
		digit int
	}
	for name, press := range map[string]Act{"filter": pressKnob, "volume": pressVol} {
		check.Each(t, name, func(t *testing.T) {
			d := NewSaved(t)
			are := func(pictures []*emu.Picture, want ...value) {
				t.Helper()
				check.Equal(t, Map(places(t, pictures), func(p place) value { return value{p.value, p.digit} }), want)
			}
			are(d.In("RCLK Tune", ByKnob(-3), press, ByKnob(-2), press, ByKnob(-5), press, ByKnob(1), press, ByKnob(3), press, ByKnob(20), ByDial(1), ByDial(-1)),
				value{"0 Hz", 0}, value{"-3 Hz", 1}, value{"-03 Hz", 1}, value{"-23 Hz", 1}, value{"-023 Hz", 1}, value{"-523 Hz", 1}, value{"-523 Hz", 3},
				value{"-522 Hz", 3}, value{"-522 Hz", 2}, value{"-492 Hz", 2}, value{"-492 Hz", 1}, value{"1000 Hz", 1}, value{number, none}, value{"1000 Hz", 3})
			check.Equal(t, d.Word(clockAt), 1000)
			are(d.In("Backlight", ByKnob(-1), press, ByKnob(4), press, ByKnob(1), ByKnob(9), ByKnob(-9), press, ByKnob(-6)),
				value{"80 %", 0}, value{"70 %", 0}, value{"70 %", 1}, value{"74 %", 1}, value{"74 %", 0}, value{"84 %", 0}, value{"100 %", 1}, value{"10 %", 0},
				value{"10 %", 1}, value{"10 %", 1})
			are(d.In("Notch Pitch", ByKnob(-1), press, ByKnob(-3), press, ByKnob(-90), press, ByKnob(2)), // by 10 Hz, or by 100 Hz
				value{"1000 Hz", 2}, value{"990 Hz", 1}, value{"990 Hz", 0}, value{"690 Hz", 0}, value{"690 Hz", 1}, value{"300 Hz", 1}, value{"300 Hz", 0},
				value{"500 Hz", 0})
		})
	}
}

func TestANumberThatIsShorterThanItsDigits(t *testing.T) {
	// In AM the notch goes down to 50 Hz.
	t.Parallel()
	d := NewSaved(t)
	d.PutByte(Settings+AtMode, FM)
	seen := d.In("Notch Pitch", ByKnob(-99), pressVol, ByKnob(1), pressVol, ByKnob(1), ByKnob(-1))
	check.Equal(t, places(t, seen[1:]), []place{{"50 Hz", 0, false}, {"050 Hz", 0, false}, {"150 Hz", 0, false}, {"150 Hz", 1, false}, {"160 Hz", 1, false},
		{"150 Hz", 1, false}})
}

func TestAPressFlipsASwitchAndLeavesPlainNumbersAlone(t *testing.T) {
	t.Parallel()
	for key, press := range map[string]Act{"dial": pressDial, "filter": pressKnob, "volume": pressVol} {
		for name, values := range map[string][2]string{"Band Stack": {"Full", "Ham"}, "Clean TX": {"Off", "On"}, "Notch": {"On", "Off"},
			"Peak Filter": {"On", "Off"}, "Notch Follow": {"Off", "On"}, "Auto Notch": {"On", "Off"}, "Notch Width": {"200 Hz", "200 Hz"},
			"Key Debounce": {"5 ms", "5 ms"}, "AUX IN Volume": {"8", "8"}, "AUX OUT Volume": {"15", "15"}} {
			check.Each(t, key+" "+name, func(t *testing.T) {
				d := NewSaved(t)
				flags := d.Word(Settings + AtFlags)
				AreLines(t, d.In(name, press, press)[1:], Line(name, values[0]), Line(name, values[1]))
				check.Equal(t, d.Word(Settings+AtFlags), flags)
			})
		}
	}
}

func TestTheLightFollowsAtOnce(t *testing.T) {
	t.Parallel()
	d, lights := NewSaved(t), []int{}
	d.On(0x08013130, func() { lights = append(lights, d.Reg(emu.R0)) })
	d.System(GoTo("Backlight"), ByKnob(-1), ByKnob(-2), exit, exit)
	check.Equal(t, lights, []int{70, 50})
	check.Equal(t, []int{d.Word(0x2000800C), int(d.Saved().Log[13])}, []int{50, 50})
	if d.Byte(emu.MenuPlace+1) != 0 {
		d.System(exit, ok, Close)
	} else {
		d.System(ok, Close)
	}
	check.Equal(t, len(lights), 2) // what LOCK has dimmed stays so
}

func TestANewFilterModeIsPutToUseWhenTheMenuCloses(t *testing.T) {
	// Not before: on the way past Stock the filters would lose what was set.
	t.Parallel()
	for name, leave := range map[string][]Act{"EXIT": {exit, exit}, "FUNC": {Close}} {
		for mode := range 3 {
			check.Each(t, fmt.Sprint(name, mode), func(t *testing.T) {
				d, calls := NewSaved(t), []int{}
				d.On(d.Address("mode_chosen")&^1, func() { calls = append(calls, d.Byte(ours)) })
				want := []int{mode}[:min(mode, 1)]
				d.System(Acts(GoTo("Filter Mode"), Times(3+mode, ByKnob(1)), leave)...)
				check.Equal(t, d.Byte(ours), mode)
				check.Equal(t, calls, want)
				d.System(stay, Close)
				d.Set("Power Off", 1) // which is in the same byte
				check.Equal(t, d.Byte(ours), mode|1<<4)
				check.Equal(t, calls, want)
			})
		}
	}
}

func TestEveryWayOutKeepsTheChanges(t *testing.T) {
	t.Parallel()
	const hold = 0x200
	for n, ways := range [][]Act{{Close}, {Key(hold)}, {exit, exit}, {exit, Close}} {
		check.Each(t, n, func(t *testing.T) {
			d := NewSaved(t)
			d.System(Acts(GoTo("Fast Dial"), ByKnob(2), ByDial(2), ByKnob(1), ways)...)
			check.Equal(t, d.Byte(FuncIsOn), 0) // FUNC is not left on
			d.Kept()
			check.Equal(t, []string{d.Value("Fast Dial"), d.Value("Band Stack")}, []string{"Medium", "Full"})
		})
	}
}

func TestNothingIsLeftOverWhenItCloses(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	screen := func(d *Desk) *emu.Picture { d.Passes(5); return (&Knob{Desk: d}).Screen() }
	freq, settings, fresh := d.Freq(), d.Read(Settings, 0x60), screen(NewSaved(t))
	for _, acts := range [][]Act{{GoTo("Fast Dial"), ByKnob(1), ByKnob(-1), ByDial(2), Close}, {ByVolume(-1), pressVol, exit, exit}} {
		d.System(acts...)
		equalPictures(t, screen(d), fresh)
		check.Equal(t, d.Freq(), freq)
		check.Equal(t, d.Read(Settings, 0x60), settings)
	}
}

func TestClicksFromBeforeItOpensDoNotCount(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.On(d.Address("system_menu")&^1, func() {
		for _, knob := range []emu.Knob{emu.Volume, emu.Filter, emu.Dial} {
			d.Turn(knob, 3)
		}
	})
	check.Equal(t, TopicsOf(t, d.System(stay, Close)[0]).At, "Favorites")
	d.In("Speed")
	AreLines(t, d.System(stay, Close), Line("Speed", "15 WPM"))
}

func TestAClickThatComesWithAKeyCountsFirst(t *testing.T) {
	// Both are there at once if they happen while the screen is drawn. One more click each time, and then the key.
	t.Parallel()
	d := NewSaved(t)
	seen := d.System(GoTo("VOL"), KeyAndTurn(KeyDial, emu.Filter, 1), KeyAndTurn(KeyDial, emu.Dial, 2), KeyAndTurn(KeyDial, emu.Dial, 1), KeyAndTurn(KeyExit, emu.Volume, 5),
		KeyAndTurn(KeyNext, emu.Volume, 1), KeyAndTurn(KeyPrev, emu.Dial, 1), KeyAndTurn(KeyOK, emu.Dial, 1), KeyAndTurn(KeyExit, emu.Filter, 1),
		KeyAndTurn(KeyOK, emu.Dial, 1), KeyAndTurn(KeyFunc, emu.Filter, 1))
	for n, value := range map[int]string{1: "Freq 10 kHz", 3: "Filter Mode"} {
		list := ListOf(t, seen[n])
		check.Equal(t, []string{list.Was, list.At}, []string{value, value})
	}
	check.Equal(t, PageOf(t, seen[2]).Lines[1], Line("VOL", "RIT"))
	AreLines(t, slices.Concat(seen[4:8]), Line("MW", "Filter Mode"), Line("Battery", "LiFePO4"), Line("MW", "Noise Blanker"), Line("A/B", "Break-In"))
	check.Equal(t, PageOf(t, seen[7]).Pinned, []string{"A/B"})
	check.Equal(t, TopicsOf(t, seen[8]).At, "Buttons")
	check.Equal(t, PageOf(t, seen[9]).Tab, "System")
	check.Equal(t, d.Read(Stored, 3), []byte{8, 3, 2})
	check.Equal(t, d.Word(OnFilterKnob), 0)
	check.Equal(t, d.Byte(Newer+2), 1) // Low Batt Power, where that topic was left
}

func TestTheSamples(t *testing.T) {
	// The page shows what the colors look like on its line, and only there.
	t.Parallel()
	seen := slices.Concat(NewSaved(t).In("Averaging", ByDial(2), ByKnob(3), ByDial(-2)), NewSaved(t).In("CW Decoder", ByDial(2), ByKnob(2), ByDial(-2)))
	scope, fire, decoder, white := seen[1], seen[2], seen[5], seen[6]
	for _, n := range []int{0, 4} {
		plain, back := seen[n], seen[n+3]
		check.That(t, slices.Equal(plain[82:], back[82:]), "something is left of a sample")
		check.Equal(t, len(PageOf(t, plain).Help), 3)
	}
	for n, p := range []*emu.Picture{scope, fire, decoder, white} {
		check.That(t, !p.Blank(0, 98, emu.WIDTH, 110), "%d has no sample", n)
		check.That(t, p.Blank(0, 92, emu.WIDTH, 98) && p.Blank(0, 110, emu.WIDTH, 112) && p.Blank(0, 98, 16, 110) && p.Blank(144, 98, emu.WIDTH, 110),
			"there is something around the sample %d", n)
		check.Equal(t, len(PageOf(t, p).Help), 1)
	}
	check.That(t, !slices.Equal(scope[98:110], fire[98:110]), "two palettes look the same")
	a, b := sampleText(t, decoder, 101), sampleText(t, white, 101)
	check.Equal(t, []string{a.Text, b.Text}, []string{"CQ CQ DE", "CQ CQ DE"})
	check.Equal(t, b.Inks, []uint16{emu.White})
	check.That(t, !slices.Equal(a.Inks, b.Inks), "both are white")
}

func sampleText(t *testing.T, p *emu.Picture, y int) emu.Text {
	t.Helper()
	return emu.Reader{Picture: p, T: t}.Text(16, y, 8, emu.Small)
}
