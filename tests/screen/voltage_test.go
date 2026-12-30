package screen

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The supply voltage at the top right of the screen: its color, from a sample in the main unit to the pixels of the head. And what a low battery does.

const (
	frameMs   = 85 // the tests of the power button have seen it
	second    = 1000/frameMs + 1
	batteryAt = FilterMode + 1
	lowPower  = Newer + 2
	wattsAt   = Settings + AtPower
)

const (
	lifepo4 = iota
	liIon
	leadAcid
	noBattery
)

// frameWith is the start of what the main unit's own code sends for a voltage at its converter, which reads 1/8 of it with 3.3 V = 4096.
func frameWith(t testing.TB, volts float64) []byte {
	t.Helper()
	m := emu.New(t, emu.MainPatches()...)
	m.Skip(0x08007020, 0x080073D4) // the serial port
	m.Returns(1, 0x08012504)
	m.PutHalf(emu.Converter, int(math.Round(volts/8/3.3*4096))+1)
	m.Call(0x0800E31C)
	m.Call(0x0800E65C)
	return m.Read(Reply, 12)
}

func arrives(h *emu.Head, frame []byte, times int) *emu.Picture {
	h.T.Helper()
	for range times {
		h.Write(FromMain, frame)
		h.PutByte(0x20000334, 1)
		h.Call(0x0800C170)
	}
	return h.Look()
}

func TestTheNumberHasItsColorAndNothingElseChanges(t *testing.T) {
	t.Parallel()
	oldLook := emu.HeadPatches("usual-head")                                                                                      // which moves it: usual_test.go
	without := emu.HeadPatches("usual-head", "voltage-head", "cwview-head", "tuner-head", "scroll-head", "vfo-head", "menu-head") // they need it
	for volts, color := range map[float64]int{13.8: InWhite, 12.0: InWhite, 11.9: InAmber, 11.5: InAmber, 11.4: InRed, 10.5: InRed} {
		check.Each(t, volts, func(t *testing.T) {
			frame := frameWith(t, volts)
			check.Equal(t, int(frame[3]), int(math.Round(volts*10)))
			ours, stock := arrives(emu.NewHead(t, oldLook...), frame, 10*second), emu.NewHead(t, without...)
			before := arrives(stock, frame, 10*second)
			changed := slices.Clone(frame)
			changed[3] ^= 0x3F
			other, count := arrives(stock, changed, 1), 0
			for y := range 20 { // that is where stock prints this byte
				for x := range emu.WIDTH {
					if other[y][x] != before[y][x] {
						count++
						check.That(t, x >= 131 && y <= 8, "stock prints it at %d, %d", x, y)
					}
				}
			}
			check.That(t, count >= 10, "stock does not print it")
			lit, full := 0, 0
			for y := range emu.HEIGHT {
				for x := range emu.WIDTH {
					if y < 2 || y >= 9 || x < 131 {
						check.Equal(t, ours[y][x], before[y][x], "%d, %d", x, y)
						continue
					}
					check.Equal(t, ours[y][x] > 0, before[y][x] > 0, "the digits at %d, %d", x, y)
					if before[y][x] > 0 {
						lit++
					}
					if before[y][x] == emu.White {
						full++
						check.Equal(t, ours[y][x], uint16(color>>19&31<<11|color>>10&63<<5|color>>3&31))
					}
				}
			}
			check.That(t, lit > 40 && full > 20, "there is no number")
		})
	}
}

// supply is the color that the hook chooses, frame by frame.
type supply struct {
	*emu.Head
	color int
}

func newSupply(t testing.TB, battery int) *supply {
	t.Helper()
	s := &supply{emu.NewHead(t, emu.HeadPatches()...), -1}
	s.PutByte(batteryAt, battery)
	s.Stub(0x080153E0, func(r [4]int) int { s.color = r[0]; return 0 })
	return s
}

// always is a supply that does not change.
func always(volts float64) func() float64 { return func() float64 { return volts } }

func (s *supply) runs(volts func() float64, seconds float64, sends bool) (seen []int) {
	s.T.Helper()
	tx := 0
	if sends {
		tx = 1 << 30
	}
	for range int(math.Round(seconds * 1000 / frameMs)) {
		s.Put(FromMain, int(math.Round(volts()*10))<<24|0xA0C8, 0x01810010, tx)
		s.Call("voltage_colour")
		if len(seen) == 0 || seen[len(seen)-1] != s.color {
			seen = append(seen, s.color)
		}
	}
	return seen
}

// has these colors for so many seconds of a voltage, without repeats.
func (s *supply) has(volts, seconds float64, want ...int) {
	s.T.Helper()
	check.Equal(s.T, s.runs(always(volts), seconds, false), want, "%g V for %g s", volts, seconds)
}

// sending has them while it transmits.
func (s *supply) sending(volts, seconds float64, want ...int) {
	s.T.Helper()
	check.Equal(s.T, s.runs(always(volts), seconds, true), want, "%g V for %g s, sending", volts, seconds)
}

func (s *supply) becomes(volts, seconds float64, want int) {
	s.T.Helper()
	seen := s.runs(always(volts), seconds, false)
	check.Equal(s.T, seen[len(seen)-1], want, "%g V for %g s", volts, seconds)
}

func TestItTakesAboutFourSecondsAndComesBackWithAMargin(t *testing.T) {
	t.Parallel()
	s := newSupply(t, lifepo4)
	s.has(12.6, 5, InWhite)
	s.has(11.8, 3.8, InWhite)
	s.becomes(11.8, 0.5, InAmber)
	s.has(12.1, 20, InAmber)
	s.has(12.2, 5, InAmber, InWhite)
	s.has(11.0, 10, InWhite, InAmber, InRed)
	s.has(11.6, 20, InRed)
	s.has(11.7, 20, InRed, InAmber)
	s.has(13.8, 5, InAmber, InWhite)
}

func TestEveryBatteryHasItsLimits(t *testing.T) {
	t.Parallel()
	for battery, limits := range map[int][2]float64{lifepo4: {12.0, 11.5}, liIon: {11.1, 10.8}, leadAcid: {12.2, 11.8}, 255: {12.0, 11.5}} {
		s, amber, red := newSupply(t, battery), limits[0], limits[1]
		s.has(13.6, 5, InWhite)
		s.has(amber, 5, InWhite)
		s.has(amber-0.1, 5, InWhite, InAmber)
		s.has(red, 5, InAmber)
		s.has(red-0.1, 5, InAmber, InRed)
		s.has(13.6, 10, InRed, InAmber, InWhite)
	}
	newSupply(t, noBattery).has(10.5, 60, InWhite)
}

func TestTheSagWhileTransmittingDoesNotCount(t *testing.T) {
	t.Parallel()
	s := newSupply(t, lifepo4)
	s.has(12.4, 3, InWhite)
	s.sending(10.6, 60, InWhite)
	s.has(11.2, 0.5, InWhite) // still recovering just after
	s.has(12.3, 5, InWhite)
	for range 100 { // CW: back to receiving between the letters
		s.sending(10.8, 0.4, InWhite)
		s.has(11.3, 0.3, InWhite)
	}
	s.has(11.7, 5, InWhite, InAmber)
	s.sending(10.6, 10, InAmber) // a warning stays while transmitting
}

func TestTheMainUnitMarksTheFramesOfATransmission(t *testing.T) {
	t.Parallel()
	m := NewMain(t)
	for _, sends := range []bool{true, false} {
		m.Key(map[bool]int{true: 0xFF}[sends], sends)
		m.Passes(1)
		check.Equal(t, m.Word(Reply+8)>>30&1 == 1, sends)
	}
}

func TestItDoesNotFlickerAtALimit(t *testing.T) {
	t.Parallel()
	for _, limit := range []float64{12.0, 11.5} {
		s, r := newSupply(t, lifepo4), emu.Rand(int(limit*10))
		s.runs(always(limit+0.05), 10, false)
		seen := s.runs(func() float64 { return limit - 0.05 + []float64{-0.1, 0, 0, 0.1}[r.IntN(4)] }, 300, false)
		check.That(t, len(seen) <= 2, "%g V: %d changes", limit, len(seen)-1)
	}
}

func TestSingleBadSamplesAndAMissingMainUnitAreIgnored(t *testing.T) {
	t.Parallel()
	s, r := newSupply(t, lifepo4), emu.Rand(1)
	s.has(0, 10, InWhite) // nothing has arrived yet
	check.Equal(t, s.runs(func() float64 {
		if r.Float64() < 0.2 {
			return 9.0
		}
		return 12.8
	}, 120, false), []int{InWhite})
}

func TestOurRAMIsFreeAndCleared(t *testing.T) {
	// docs/memory.md has who uses what of it.
	t.Parallel()
	const start, end = 0x20008858, 0x20008968
	h := emu.NewHead(t, emu.HeadPatches()...)
	check.Equal(t, h.Word(0x08009518), end) // the heap starts here
	before := h.Read(start, 6)
	h.Put(FromMain, 110<<24, 0, 0)
	for range 100 {
		h.Call("voltage_colour")
	}
	check.Equal(t, h.Read(start, 6), before)
	check.That(t, h.Half(start+6) != 0, "it counts somewhere else")
	h.Write(start-8, slices.Repeat([]byte{0xAA}, 0x120))
	h.SetReg(emu.SP, h.Stack)
	h.RunCode(0x08011818, 0x08011842) // from reset until main
	check.Equal(t, h.Read(start-8, 0x120), slices.Concat(make([]byte, 0x118), slices.Repeat([]byte{0xAA}, 8)))
}

// ---- choosing the battery ----

func TestTheBatteryIsChosenInTheSystemMenu(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.PutByte(FilterMode, 1, 0, 0, 0)
	d.Call("mode_chosen", 0)
	check.Equal(t, Values(t, d.In("Battery", ByKnob(1), ByKnob(1), ByKnob(1), ByKnob(1), ByKnob(-2))),
		[]string{"LiFePO4", "Li-ion 3S", "Lead-acid", "Off", "LiFePO4", "Lead-acid"})
	check.Equal(t, d.Read(FilterMode, 4), []byte{1, leadAcid, 0, 0})
}

func TestTheFilterModeIsChosenBesideIt(t *testing.T) {
	t.Parallel()
	for _, way := range [][2]int{{0, 1}, {0, 5}, {1, -1}, {2, -1}} {
		h := emu.NewHead(t, emu.HeadPatches()...)
		h.PutByte(FilterMode, way[0], leadAcid, 0, 0)
		h.SystemMenu("Filter Mode", emu.Clicks(way[1]), emu.Press(KeyFunc))
		check.Equal(t, h.Read(FilterMode, 4), []byte{byte((way[0] + way[1] + 3) % 3), leadAcid, 0, 0})
	}
}

func TestANewBatteryStartsFromWhite(t *testing.T) {
	t.Parallel()
	s := newSupply(t, leadAcid)
	s.has(11.7, 10, InWhite, InAmber, InRed)
	s.SystemMenu("Battery", emu.Clicks(-1), emu.Press(KeyFunc))
	check.Equal(t, s.Byte(batteryAt), liIon)
	s.has(11.7, 10, InWhite)
}

func TestTheBatterySurvivesAPowerCycleAndDoesNotReachTheMainUnit(t *testing.T) {
	t.Parallel()
	m := NewFilters(t, FilterView{Simple: liIon<<8 | 1}, emu.HeadPatches()...)
	m.PutHalf(Settings, -0x55AB)
	check.Equal(t, m.PowerCycle(emu.HeadPatches()...).Read(FilterMode, 2), []byte{1, liIon})
	sent := func(battery int) []byte { // the frame ends with a CRC in the place of our bytes
		m := NewFilters(t, FilterView{}, emu.HeadPatches()...)
		m.PutByte(batteryAt, battery)
		return m.Sent()
	}
	check.Equal(t, sent(lifepo4), sent(noBattery))
}

// ---- less power from a low battery ----

func newLow(t testing.TB, limit, watts int) *supply {
	t.Helper()
	s := newSupply(t, lifepo4)
	s.PutByte(lowPower, limit)
	s.PutByte(wattsAt, watts)
	return s
}

// asks is the power in a frame to the main unit, built by the head's own code.
func (s *supply) asks(want int) {
	s.T.Helper()
	const frame = 0x20007604
	s.Write(frame, s.Read(Settings, 0x60))
	s.Call("before_crc")
	set, sent := s.Read(Settings, 0x54), s.Read(frame, 0x54)
	for n := range sent {
		check.That(s.T, sent[n] == set[n] || slices.Contains([]int{AtPower, 0x37, 0x35}, n), "byte %#x has changed", n)
	}
	check.Equal(s.T, int(sent[AtPower]), want, "W")
}

func TestALowBatterySendsLess(t *testing.T) {
	t.Parallel()
	for _, way := range [][3]int{{5, 20, 5}, {5, 5, 5}, {5, 3, 3}, {1, 20, 1}, {20, 20, 20}, {0, 20, 20}, {255, 20, 20}, {21, 20, 20}} {
		check.Each(t, way, func(t *testing.T) {
			s, watts := newLow(t, way[0], way[1]), way[1]
			s.has(13.2, 5, InWhite)
			s.asks(watts)
			s.becomes(11.7, 5, InAmber)
			s.asks(watts)
			s.becomes(11.3, 5, InRed)
			s.asks(way[2])
			check.Equal(t, s.Byte(wattsAt), watts) // what was set stays
		})
	}
}

func TestTheFullPowerComesBackWithAGoodBatteryOnly(t *testing.T) {
	t.Parallel()
	s := newLow(t, 5, 20)
	s.becomes(11.3, 10, InRed)
	s.asks(5)
	s.becomes(11.8, 20, InAmber) // it has only recovered a little
	s.asks(5)
	s.becomes(11.3, 10, InRed)
	s.asks(5)
	s.becomes(13.3, 10, InWhite)
	s.asks(20)
	s.becomes(11.8, 10, InAmber) // amber on the way down is no reason yet
	s.asks(20)
}

func TestThePowerDoesNotChangeWhileTransmitting(t *testing.T) {
	t.Parallel()
	s := newLow(t, 5, 20)
	s.has(12.5, 3, InWhite)
	s.sending(10.8, 60, InWhite)
	s.asks(20)
	s.becomes(11.3, 12, InRed)
	s.asks(5)
	s.sending(13.8, 30, InRed)
	s.asks(5)
}

func TestAnotherBatteryStartsAgain(t *testing.T) {
	t.Parallel()
	s := newLow(t, 5, 20)
	choose := func(battery int) { s.Call(s.Word(s.Address("battery_type")+8)&^1, 0, battery) }
	s.becomes(11.3, 10, InRed)
	choose(liIon)
	s.asks(20)
	s.has(11.3, 20, InWhite)
	s.asks(20)
	choose(noBattery)
	s.has(10.5, 60, InWhite)
	s.asks(20)
}

// told is a desk that notes its windows.
type told struct {
	*Desk
	windows []string // what stock's function gets: the title, the format, and the number
}

func newTold(t testing.TB, limit int, volts float64, seconds int) *told {
	t.Helper()
	d := &told{Desk: NewSaved(t)}
	d.PutByte(lowPower, limit)
	d.PutByte(wattsAt, 20)
	d.On(0x08009A54, func() {
		d.windows = append(d.windows, fmt.Sprintf("%s: %s %d", d.Text(d.Reg(emu.R1)), d.Text(d.Reg(emu.R2)), d.Reg(emu.R3)))
	})
	arrives(d.Head, frameWith(t, volts), seconds*second)
	return d
}

func TestTheRadioSaysSoOnce(t *testing.T) {
	t.Parallel()
	d := newTold(t, 5, 11.3, 12)
	check.Equal(t, len(d.windows), 0)
	before, freq := d.Look(), d.Freq()
	d.Passes(3)
	check.Equal(t, d.windows, []string{"LOW BATT: MAX %dW 5"})
	check.Between(t, d.Word(popupMs), 7901, 8000)
	check.Equal(t, d.Word(PopupOf), 0)
	for y := range d.LCD {
		for x := range d.LCD[y] { // where stock has all of its windows
			check.That(t, d.LCD[y][x] == before[y][x] || x >= 106 && y >= 23 && y <= 50, "%d, %d has changed", x, y)
		}
	}
	d.Put(popupMs, 5)
	d.Passes(3)
	arrives(d.Head, frameWith(t, 11.3), 10)
	d.Passes(20)
	check.That(t, len(d.windows) == 1 && d.Freq() == freq && samePart(d.LCD, before, 100, 20, emu.WIDTH, 52), "it does not go away")
}

func TestItSaysSoAgainOnlyAfterTheBatteryWasGood(t *testing.T) {
	t.Parallel()
	d := newTold(t, 5, 11.3, 0)
	for _, step := range []struct {
		volts float64
		told  int // so far
	}{{11.3, 1}, {11.9, 1}, {11.3, 1}, {13, 1}, {11.3, 2}} { // red, amber, red, white, red
		arrives(d.Head, frameWith(t, step.volts), 12*second)
		d.Put(popupMs, 0)
		d.Passes(5)
		check.Equal(t, len(d.windows), step.told, "%g V", step.volts)
	}
}

func TestItSaysNothingIfNothingChanges(t *testing.T) {
	t.Parallel()
	for _, way := range [][2]float64{{0, 11.3}, {20, 11.3}, {5, 11.7}, {5, 12.5}} {
		d := newTold(t, int(way[0]), way[1], 12)
		d.Passes(5)
		check.Equal(t, d.windows, nil, way)
	}
}

func TestItWaitsUntilNobodyIsInTheMiddleOfSomething(t *testing.T) {
	t.Parallel()
	d := newTold(t, 5, 11.3, 0)
	d.Press(keyPOW)
	arrives(d.Head, frameWith(t, 11.3), 12*second)
	d.Passes(5)
	check.That(t, len(d.windows) == 1 && d.windows[0][:5] == "POWER" && d.Word(PopupOf) == 1, "the windows are %q", d.windows)
	d.Put(popupMs, 0)
	d.Passes(5)
	check.That(t, len(d.windows) == 2 && d.windows[1] == "LOW BATT: MAX %dW 5", "the windows are %q", d.windows)
}

func TestThePowerWindowShowsBoth(t *testing.T) {
	t.Parallel()
	for _, way := range []struct {
		limit int
		volts float64
		want  string
	}{{5, 11.3, "%d>%dW"}, {5, 13.0, "%dW"}, {0, 11.3, "%dW"}, {20, 11.3, "%dW"}} {
		d := newTold(t, way.limit, way.volts, 12)
		d.Press(keyPOW)
		check.Equal(t, d.windows[len(d.windows)-1], "POWER: "+way.want+" 20")
	}
}

func TestTheMenuWantsABatteryFirst(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	words := func() []string {
		return Map(d.Page("Low Batt Power").Help, func(l emu.HelpLine) string { return l.Text })
	}
	with := words()
	d.Set("Battery", -1)
	without := words()
	check.Equal(t, without[:2], with[:2])
	check.Equal(t, without[len(without)-1], "Set Battery first")
}
