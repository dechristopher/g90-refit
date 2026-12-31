package screen

import (
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The small windows say the same on both screens, and have the names of the menu: what somebody has found in the one place is in the other, too.

// bothSay does the same on the usual screen and in CW Focus, and returns what the window of each says.
func bothSay(t testing.TB, does func(f *Focus)) (window smallWindow, corner Readout) {
	t.Helper()
	screens := [2]*Focus{usual(t, FocusView{}), NewFocus(t, FocusView{})}
	for _, f := range screens {
		does(f)
		f.Frame()
	}
	window, there := windowOf(screens[0]), false
	corner, there = screens[1].Readout()
	check.That(t, there, "CW Focus says nothing")
	check.Equal(t, []string{corner.Name, corner.Value, corner.Size}, []string{window.name, window.value, window.size})
	check.Equal(t, corner.Mark < 0, window.mark < 0)
	screens[1].Whole()
	return window, corner
}

func TestTheNamesAreThoseOfTheMenu(t *testing.T) {
	t.Parallel()
	const hold = 1 << 20
	for _, c := range []struct {
		fn      bool
		key     int
		windows [][3]string // one with every press: name, value, and how large that is
	}{
		{false, keyPOW, [][3]string{{"POWER", "1W", "large"}, {"SWR LIMIT", "3.0", "large"}}},
		{true, keyPOW, [][3]string{{"MIC GAIN", "10", "large"}, {"MIC INPUT", "MIC", "large"}}},
		{false, keyKEY, [][3]string{{"SPEED", "15WPM", "large"}, {"KEY TYPE", "STRAIGHT", "tall"}, {"IAMBIC", "MODEA", "large"}, {"BREAK-IN", "ON", "large"},
			{"BK DELAY", "200ms", "large"}, {"DAH RATIO", "3.0", "large"}}},
		{true, keyKEY, [][3]string{{"CW VOLUME", "50%", "large"}, {"CW TONE", "600Hz", "large"}}},
		{true, KeyVolume, [][3]string{{"VOX", "OFF", "large"}, {"VOX GAIN", "0", "large"}, {"ANTI-VOX", "0", "large"}, {"VOX DELAY", "0.0s", "large"}}},
		{true, KeyLock, [][3]string{{"SPAN", "48kHz", "large"}, {"AVERAGE", "1", "large"}}},
		{false, KeyNB, [][3]string{{"NB", "OFF", "large"}, {"NB LEVEL", "5", "large"}, {"NB WIDTH", "0", "large"}}},
		{false, KeyAGC | hold, [][3]string{{"RF GAIN", "50%", "large"}}},
		{false, KeyMW | hold, [][3]string{{"FILTER", "EDGES", "large"}, {"FILTER", "STOCK", "large"}, {"FILTER", "SIMPLE", "large"}}},
		{false, KeyAB | hold, [][3]string{{"BREAK-IN", "OFF", "large"}, {"BREAK-IN", "ON", "large"}}},
		{false, KeyCmp | hold, [][3]string{{"PEAK", "80Hz", "large"}, {"PEAK", "OFF", "large"}}},
	} {
		for presses, want := range c.windows {
			check.Each(t, want[0]+" "+want[1], func(t *testing.T) {
				seen, _ := bothSay(t, func(f *Focus) {
					if c.fn {
						f.Press(KeyFunc)
					}
					for range presses + 1 {
						if c.key&hold != 0 {
							f.Hold(c.key &^ hold)
						} else {
							f.Press(c.key)
						}
					}
				})
				check.Equal(t, [3]string{seen.name, seen.value, seen.size}, want)
				check.Equal(t, seen.ink, InGreen)
			})
		}
	}
}

// saysThere opens the window for a while with a name and a text.
func saysThere(f *Focus, title, text string) {
	f.Write(0x2000B000, append([]byte(title), 0))
	f.Write(0x2000B010, append([]byte(text), 0))
	f.Call("brief_popup", 0x2000B000, 0x2000B010)
}

func TestTheChoicesOfTheKeyAndTheModeOfTheRadio(t *testing.T) {
	t.Parallel()
	for _, c := range [][4]string{{"M/L/R", "L", "KEY TYPE", "PADDLEL"}, {"M/L/R", "R", "KEY TYPE", "PADDLER"}, {"MODE", "MODE-B", "IAMBIC", "MODEB"},
		{"MODE", "LSB", "MODE", "LSB"}, {"MODE", "CW", "MODE", "CW"}, {"PRE/ATT", "PRE", "PRE/ATT", "PRE"}, {"NR", "DATA:OFF", "NR", "DATA:OFF"}} {
		seen, _ := bothSay(t, func(f *Focus) { saysThere(f, c[0], c[1]) })
		check.Equal(t, [2]string{seen.name, seen.value}, [2]string{c[2], c[3]})
	}
}

// The tone has a bar between the limits of the menu, and none of a knob that has been turned before it.
func TestTheBarOfTheTone(t *testing.T) {
	t.Parallel()
	for tone, mark := range map[string]int{"300": 0, "700": 21, "1100": 42, "250": 0, "1200": 42} {
		seen, corner := bothSay(t, func(f *Focus) { saysThere(f, "CW Tone", tone) })
		check.Equal(t, [2]int{seen.mark, corner.Mark}, [2]int{mark, mark}, tone)
	}
}

// ---- warnings ----

// Red is for what does not go on any more, and amber for all else that one should know. It is the same on both screens.
func TestAWarningHasItsColor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		title, text string
		size        string
		ink         int
	}{{"KEY", "STUCK", "large", InRed}, {"PTT", "STUCK", "large", InRed}, {"TX LIMIT", "STOPPED", "tall", InRed}, {"TX LIMIT", "10 s", "large", InAmber},
		{"LOW BATT", "MAX 5W", "large", InAmber}, {"OFF BAND", "NO TX", "large", InAmber}, {"TUNER", "NO MATCH", "tall", InAmber},
		{"TUNER", "NO POWER", "tall", InAmber}, {"MATCHED", "OK", "large", InGreen}, {"MEM 1", "EMPTY", "large", InAmber}, {"MEM 1", "SEND", "large", InGreen}} {
		f := usual(t, FocusView{})
		icon := f.Look()
		saysThere(f, c.title, c.text)
		f.Frame()
		seen := windowOf(f)
		check.Equal(t, seen, smallWindow{c.title, seen.value, c.size, c.ink, -1}, c.title)
		f.Idle(2000)
		check.That(t, sameWindow(f.LCD, icon), "the icon is not back after %s", c.title)
		if c.ink == InGreen {
			continue
		}
		f = NewFocus(t, FocusView{})
		saysThere(f, c.title, c.text)
		f.Put(popupMs, 8000)
		f.Frame()
		card, there := f.Card()
		check.That(t, there, "there is no window")
		check.Equal(t, card, Card{Title: c.title, Value: c.text, Color: c.ink})
	}
}

// Stock writes NO MEMO in red over the other VFO, and it blinks six times.
func TestThereIsNoMemoryYetOnTheUsualScreen(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{})
	f.Frames(2)
	before, polls := f.Look(), 0
	f.OnDelay = func(int) {
		if polls++; polls > 1 { // before the first one it waits, too
			check.Equal(t, windowOf(f), smallWindow{"MEMORY", "EMPTY", "large", InAmber, -1})
			check.That(t, samePart(f.LCD, before, 0, 0, windowLeft, emu.HEIGHT), "it is somewhere else, too")
		}
	}
	f.Press(KeyVM)
	check.That(t, polls > 4, "it does not wait")
	f.OnDelay = func(int) {}
	check.Equal(t, f.Word(Flags)&FlagMemory, 0)
	f.Idle(2000)
	check.That(t, samePart(f.LCD, before, windowLeft, windowTop, emu.WIDTH, windowEnd), "the window stays")
	hz := f.Freq()
	f.Tune(1)
	check.That(t, f.Freq() != hz, "the dial does not tune")
}

// Stock has "TX ERROR" across the scope for the microphone's key outside of the bands, and nothing says what is wrong. Now it is a window that says why.
func TestOutsideOfTheBandsNothingIsSent(t *testing.T) {
	t.Parallel()
	f := usual(t, FocusView{Freq: 13_500_000})
	before, polls := f.Look(), 0
	f.OnDelay = func(int) {
		polls++
		check.Equal(t, windowOf(f), smallWindow{"OFF BAND", "NOTX", "large", InAmber, -1})
		check.That(t, samePart(f.LCD, before, 0, windowEnd, emu.WIDTH, emu.HEIGHT), "there is something on the scope")
		if polls == 10 {
			f.Put(emu.Keys, 0)
		}
	}
	f.Put(emu.Keys, MicKey)
	f.Passes(1)
	check.That(t, polls >= 10, "it does not wait")
	f.OnDelay = func(int) {}
	check.Equal(t, f.Word(FromMain+8)>>30&1, 0)
	f.Idle(2000)
	check.That(t, samePart(f.LCD, before, windowLeft, windowTop, emu.WIDTH, windowEnd), "the window stays")
	f.Tune(1)
	check.That(t, f.Freq() != 13_500_000, "the dial does not tune")
}
