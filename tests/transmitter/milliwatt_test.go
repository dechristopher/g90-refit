package transmitter

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Less than 1 W: the main unit with an amplifier and its real sensor, and the setting on the head.

// What is sent to the main unit for them.
const (
	oneWatt = iota
	half
	fifth
	tenth
)

var wattsOf = []float64{1, 0.5, 0.2, 0.1}

const (
	atLess    = 3 // in the config
	lessPower = Newer + 7
	wattsAt   = Settings + AtPower
	lowMemory = 0x2002DD80
	keyPOW    = 0x84
)

// sensor is a real one: it shows nothing until its diode conducts, and its converter has noise and does not begin at 0. It is late, too.
type sensor struct{ knee, zero float64 }

var usualSensor = sensor{0.1833, 3.5}

func weak(t *testing.T, code, watts, mode int, small float64, x sensor) *Sender {
	t.Helper()
	s, r := NewSender(t, RadioView{Mode: mode, Watts: watts}), emu.Rand(1)
	s.SmallSignal, s.Late = small, 4
	s.Shows = func(watts float64) float64 { return emu.DiodeOf(0.375*math.Sqrt(watts), x.knee) }
	s.Steps = func(volts float64) int {
		return int(min(max(math.Round(volts*1241+x.zero+0.7*r.NormFloat64()), 0), 4095))
	}
	s.Config[atLess] = byte(code)
	return s
}

func weakCW(t *testing.T, code, watts int, x sensor) *Sender {
	t.Helper()
	return weak(t, code, watts, CW, 4000, x)
}

// set is another power, from the head.
func set(s *Sender, watts, code int) {
	s.T.Helper()
	s.Config[AtPower], s.Config[atLess] = byte(watts), byte(code)
	s.Passes(5)
}

// powers are the means of the second half of each dit, and the most of all.
func powers(s *Sender, count int) (each []float64, top float64) {
	s.T.Helper()
	p := dits(s, count)
	for n := range count {
		each = append(each, Mean(p[2*dit*n+45:2*dit*n+80]))
	}
	return each, Most(p)
}

func within(t *testing.T, watts []float64, low, high float64) {
	t.Helper()
	check.That(t, Least(watts) > low && Most(watts) < high, "%.3f W, want %g to %g", watts, low, high)
}

func TestThePowerInCW(t *testing.T) {
	// Nothing is known about this band. Then it is about right in the first dit, and never much too strong.
	for code, want := range wattsOf {
		for _, small := range []float64{300, 4000, 30000} {
			check.Each(t, []float64{want, small}, func(t *testing.T) {
				p, top := powers(weak(t, code, 1, CW, small, usualSensor), 4)
				within(t, p[1:], 0.75*want, 1.2*want)
				check.That(t, top < 2.6*want, "%g W", top)
			})
		}
	}
}

func TestThePowerAfter5WOnThisBand(t *testing.T) {
	// That is what tells it how good the amplifier is. A sensor that is a bit different at another temperature makes little difference.
	for _, code := range []int{half, fifth, tenth} {
		for _, x := range []sensor{usualSensor, {0.1733, 3.5}, {0.1933, 3.5}, {0.1833, 1.5}, {0.1833, 5.5}} {
			check.Each(t, []any{wattsOf[code], x}, func(t *testing.T) {
				s, want := weakCW(t, oneWatt, 5, x), wattsOf[code]
				dits(s, 3)
				set(s, 1, code)
				p, top := powers(s, 4)
				within(t, p, 0.91*want, 1.09*want)
				check.That(t, top < 1.3*want, "%g W", top)
			})
		}
	}
}

func TestAnAmplifierNearItsEndIsNotWhatCounts(t *testing.T) {
	t.Parallel()
	s := weakCW(t, oneWatt, 20, usualSensor)
	dits(s, 3)
	set(s, 1, fifth)
	p, _ := powers(s, 6)
	check.That(t, p[0] < 0.26, "%g W at first", p[0])
	check.Near(t, p[5], 0.2, 0.016)
}

func TestAWrongIdeaOfTheAmplifierDoesNotLast(t *testing.T) {
	t.Parallel()
	p, _ := powers(weakCW(t, tenth, 1, sensor{0.1833, 5.5}), 8)
	check.Between(t, p[7], 0.07, 0.13)
}

func TestThePowerInTheOtherModes(t *testing.T) {
	for code, want := range wattsOf {
		for _, mode := range []int{UData, AM, FM} {
			check.Each(t, []any{want, mode}, func(t *testing.T) {
				tone := make([]float64, Rate)
				if mode == UData {
					tone = Whistle(1500, 0.3, Rate)
				}
				s := weak(t, code, 1, mode, 4000, usualSensor)
				z, _ := s.Talk(tone, nil)
				check.Near(t, s.SmallSignal*Power(z[24000:44000]), want, 0.06*want)
			})
		}
	}
}

func TestThePowerWithSpeech(t *testing.T) {
	// Its peaks. Without anything known about the band they can be 4 dB too strong for a moment.
	for code, want := range wattsOf {
		check.Each(t, want, func(t *testing.T) {
			peaks := func(s *Sender) (last, all float64) {
				z, _ := s.Talk(TwoSeconds(), nil)
				return s.SmallSignal * math.Pow(Most(Abs(z[len(z)*2/3:])), 2) / want, s.SmallSignal * math.Pow(Most(Abs(z)), 2) / want
			}
			last, all := peaks(weak(t, code, 1, USB, 4000, usualSensor))
			check.That(t, last > 0.8 && last < 2 && all < 4.2, "%.2f and %.2f times too strong", last, all)
			known := weakCW(t, oneWatt, 5, usualSensor)
			dits(known, 2)
			known.Config[AtMode] = USB
			set(known, 1, code)
			last, _ = peaks(known)
			check.Between(t, last, 0.8, 1.7, "after 5 W")
		})
	}
}

func TestBackToMorePower(t *testing.T) {
	// 5 W after 0.1 W: no more than 5, and at once.
	t.Parallel()
	s := weakCW(t, tenth, 1, usualSensor)
	dits(s, 3)
	set(s, 5, oneWatt)
	p, top := powers(s, 3)
	within(t, p, 4, 6.3)
	check.That(t, top < 7, "%g W", top)
}

func TestAByteThatNobodyKnowsIs1W(t *testing.T) {
	for _, code := range []int{4, 7, 255} {
		check.Each(t, code, func(t *testing.T) {
			p, _ := powers(weakCW(t, code, 1, usualSensor), 2)
			check.Between(t, p[1], 0.8, 1.1)
		})
	}
}

func TestTheByteOnlyCountsWith1W(t *testing.T) {
	t.Parallel()
	p, _ := powers(weakCW(t, tenth, 5, usualSensor), 3)
	check.Between(t, p[2], 4, 6.3)
}

func TestStocksMainUnitDoesNotLookAtTheByte(t *testing.T) {
	t.Parallel()
	sent := func(code int) []float64 {
		s := NewSender(t, RadioView{Patches: Stock, Mode: CW, Watts: 1})
		s.Config[atLess] = byte(code)
		return dits(s, 6)
	}
	a := sent(oneWatt)
	check.That(t, Most(a) > 0.8, "%g W", Most(a))
	check.Equal(t, sent(tenth), a)
}

func TestWhatWasInTheMemoryBelow1WDoesNotMatter(t *testing.T) {
	t.Parallel()
	s := weakCW(t, fifth, 1, usualSensor)
	s.Write(lowMemory, slices.Repeat([]byte{0xA5}, 0x200))
	p, _ := powers(s, 4)
	within(t, p[1:], 0.15, 0.24)
}

// ---- the head ----

// frameByte is what goes to the main unit.
func frameByte(d *Desk) int { d.T.Helper(); d.Call("before_crc"); return d.Byte(0x20007604 + atLess) }

func powerIs(d *Desk, value string) {
	d.T.Helper()
	check.Equal(d.T, d.Value("Power"), value)
}

func TestTheButtonGoesBelow1W(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Press(keyPOW)
	for _, c := range []struct {
		clicks, watts, code int
		shown               string
	}{{3, 4, 0, "4W"}, {-2, 2, 0, "2W"}, {-1, 1, 0, "1W"}, {-1, 1, 1, "0.5W"}, {-1, 1, 2, "0.2W"}, {-1, 1, 3, "0.1W"}, {-5, 1, 3, "0.1W"}, {2, 1, 1, "0.5W"},
		{1, 1, 0, "1W"}, {1, 2, 0, "2W"}, {99, 20, 0, "20W"}, {-99, 1, 3, "0.1W"}} {
		d.Tune(c.clicks)
		check.Equal(t, fmt.Sprint(d.Byte(wattsAt), frameByte(d), d.Popup()), fmt.Sprint(c.watts, c.code, c.shown), "%d clicks", c.clicks)
	}
}

func TestThePowerInTheMenu(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	acts := append(Times(4, ByKnob(-1)), ByKnob(4))
	check.Equal(t, Values(t, d.In("Power", acts...)), []string{"1 W", "0.5 W", "0.2 W", "0.1 W", "0.1 W", "2 W"})
}

func TestItSurvivesAPowerCycle(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Set("Power", -2)
	d = d.OffAndOn()
	d.PutHalf(MainNumber, Version())
	powerIs(d, "0.2 W")
	check.Equal(t, frameByte(d), fifth)
}

func TestAnOlderMainUnitSends1WSoThatIsTheLeast(t *testing.T) {
	t.Parallel()
	for _, version := range []int{0, 0x181, 0x199, 0x1133} {
		d := NewSaved(t)
		d.PutHalf(MainNumber, version)
		check.Equal(t, Values(t, d.In("Power", ByKnob(-1), ByKnob(-3))), []string{"1 W", "1 W", "1 W"}, "%#x", version)
		d.PutByte(lessPower, tenth) // it was set with a newer one
		d.Press(keyPOW)
		d.Tune(0)
		check.Equal(t, frameByte(d), 0)
		powerIs(d, "1 W")
	}
}

func TestNeverSavedIs1W(t *testing.T) {
	t.Parallel()
	for _, junk := range []int{0xFF, 4, 200} {
		d := NewSaved(t)
		d.PutByte(lessPower, junk)
		check.Equal(t, frameByte(d), 0)
		powerIs(d, "1 W")
	}
}

func TestTheBarInCWFocus(t *testing.T) {
	// On one end with 0.1 W, on the other with 20 W.
	t.Parallel()
	f := NewFocus(t, FocusView{Filter: OnPower})
	f.Version = Version()
	f.Frame() // the head learns it from a frame
	marks := []int{}
	for _, c := range []struct {
		clicks int
		value  string
	}{{-99, "0.1W"}, {1, "0.2W"}, {2, "1W"}, {99, "20W"}} {
		f.Filter(c.clicks)
		f.Frame()
		shown, there := f.Readout()
		check.That(t, there && shown.Value == c.value, "after %d clicks it shows %+v", c.clicks, shown)
		marks = append(marks, shown.Mark)
	}
	check.That(t, marks[0] == 0 && slices.IsSorted(marks) && marks[3] == 42, "the marks are at %v", marks)
}

func TestTheCATOnlyKnowsWholeWatts(t *testing.T) {
	// It writes stock's byte. What was set below 1 W does not count with 5 W, but with 1 W it does again.
	t.Parallel()
	d := NewSaved(t)
	d.Set("Power", -3)
	d.PutByte(wattsAt, 5)
	check.Equal(t, frameByte(d), 0)
	powerIs(d, "5 W")
	d.PutByte(wattsAt, 1)
	check.Equal(t, frameByte(d), tenth)
}

func TestCWFocusShowsWhatIsSet(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Version, f.TX, f.Power, f.SWR = Version(), true, 0, 0
	f.PutByte(wattsAt, 1)
	f.PutByte(lessPower, fifth)
	f.Frames(3)
	check.Equal(t, []string{f.Strength(InAmber), f.FirstRow(InAmber)}, []string{"0.2W", ""})
}

func TestARealWattIsShownAsOne(t *testing.T) {
	// Stock's formula makes 0.89 W of it.
	t.Parallel()
	for sensor, number := range map[int]string{8: "0.9W", 9: "1.0W", 11: "1.2W", 12: "1.2W", 20: "2.0W", 4: "0.4W"} {
		f := NewFocus(t, FocusView{})
		f.TX, f.Power = true, sensor
		f.Frames(3)
		check.Equal(t, f.Strength(InAmber), number, sensor)
	}
}
