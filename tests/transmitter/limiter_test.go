package transmitter

import (
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/native"
)

// The limiter in the whole emulated radio, with a made-up voice.

const (
	lsb       = -1            // for a view
	limiterIs = LimiterAt + 8 // not 0: off
	refit     = Patches("")
)

// said is what is sent, and the gain of every block in dB.
type said struct {
	sent []complex128
	gain []float64
}

func say(s *Sender, x []float64) said {
	s.T.Helper()
	sent, gain := s.Talk(x, nil)
	return said{sent, gain}
}

func spoken(t *testing.T, patches Patches, mode, extra int) said {
	t.Helper()
	return say(NewSender(t, RadioView{Patches: patches, Mode: mode, Extra: extra}), TwoSeconds())
}

// apart is the largest difference.
func apart(a, b []complex128) (most float64) {
	for n := range a {
		most = max(most, Most(Abs([]complex128{a[n] - b[n]})))
	}
	return most
}

func TestOffIsStockToTheBit(t *testing.T) {
	for _, mode := range []int{lsb, USB, UData} {
		check.Each(t, mode, func(t *testing.T) {
			a, b := spoken(t, refit, mode, CleanOff), spoken(t, Stock, mode, 0)
			check.That(t, Most(Abs(a.sent)) > 0.01, "nothing is sent")
			check.Equal(t, a, b)
		})
	}
}

func TestTheRadioDoesWhatTheCoreDoes(t *testing.T) {
	for _, mode := range []int{lsb, USB, UData} {
		check.Each(t, mode, func(t *testing.T) {
			ours, stock := spoken(t, refit, mode, 0), spoken(t, Stock, mode, 0)
			power := func(s said) float64 { return 4000 * math.Pow(Most(Abs(s.sent)), 2) }
			check.That(t, power(ours) < 34 && power(stock) > 55, "27 W are needed for the 20 that are set: %g, and stock %g", power(ours), power(stock))
			const late = 0.7 * perSecond
			check.That(t, Spread(ours.gain[late:]) < 2.5 && Spread(stock.gain[late:]) > 5, "the gain moves by %g dB, stock's by %g",
				Spread(ours.gain[late:]), Spread(stock.gain[late:]))
			side, side0 := Beside(ours.sent[24000:], 6000, 12000), Beside(stock.sent[24000:], 6000, 12000)
			check.That(t, side < side0-6, "%g dB, and stock has %g", side, side0)
		})
	}
}

// Its power control is in carrier_test.go.
func TestInCWTheSettingMakesNoDifference(t *testing.T) {
	t.Parallel()
	sent := func(extra int) said {
		s := NewSender(t, RadioView{Mode: CW, Extra: extra})
		s.Begin(nil)
		s.Dits(5, 12, 6)
		return said{SentIn(s.Log), GainIn(s.Log)}
	}
	a, b := sent(0), sent(CleanOff)
	check.That(t, Most(Abs(b.sent)) > 0.05, "nothing is sent")
	check.Equal(t, a, b)
}

// Only the steps of the gain from block to block are slopes now. AM has the largest, while its power comes up.
func TestTheOtherModesKeepStocksControl(t *testing.T) {
	for mode, close := range map[int]float64{FM: -45, AM: -32} {
		check.Each(t, mode, func(t *testing.T) {
			speak := func(patches Patches, extra int) said {
				return say(NewSender(t, RadioView{Patches: patches, Mode: mode, Extra: extra}), TwoSeconds()[:24000])
			}
			on, off, stock := speak(refit, 0), speak(refit, CleanOff), speak(Stock, 0)
			loudest := Most(Abs(off.sent))
			check.That(t, len(on.sent) == len(off.sent) && loudest > 0.05, "%d and %d samples up to %g", len(on.sent), len(off.sent), loudest)
			check.That(t, Farthest(on.gain, off.gain) < 0.02, "the gain differs by %g dB", Farthest(on.gain, off.gain))
			other := apart(on.sent, off.sent)
			check.That(t, other > 0 && other < math.Pow(10, close/20)*loudest, "it differs by %g of %g", other, loudest)
			check.Equal(t, off, stock)
		})
	}
}

// After 50 ms it is at its end, which is lower than stock's. Until then it is no more than it was before.
func TestTheProtectionIsAsQuickAsStocks(t *testing.T) {
	for _, fault := range []string{"match", "supply"} {
		check.Each(t, fault, func(t *testing.T) {
			drive := func(patches Patches) (watts []float64) {
				s := NewSender(t, RadioView{Patches: patches})
				const when = 0.4 * Rate
				sent, _ := s.Talk(slices.Repeat(TwoSeconds()[4800:9600], 8), func() {
					if s.Said > when {
						if fault == "match" {
							s.Reflected = 0.77
						} else {
							s.Supply = 3000
						}
					}
				})
				const at = when + Block
				for _, part := range [][2]int{{-150, 0}, {15, 75}, {75, 300}, {300, 550}} {
					watts = append(watts, 4000*math.Pow(Most(Abs(sent[at+Block*part[0]:at+Block*part[1]])), 2))
				}
				return watts
			}
			ours, stock := drive(refit), drive(Stock)
			check.That(t, ours[0] > 15 && ours[1] < ours[0] && ours[2] < 6 && ours[3] < 5.5 && stock[3] > ours[3]+2, "%.1f W, stock %.1f", ours, stock)
		})
	}
}

func TestNothingIsLeftFromTheLastTransmission(t *testing.T) {
	t.Parallel()
	s, tone := NewSender(t, RadioView{}), Whistle(1000, 0.6, 19200)
	z, _ := s.TalkOn(tone[:9600], tone[9600:], nil) // let go in the middle of a sound
	check.That(t, Most(Abs(z[len(z)-320:])) > 0.01 && Peak(s.ReadFloats(LimiterAt+24, 2*ahead)) > 0.3, "there was no sound at the end")
	z, _ = s.Talk(make([]float64, 9600), nil)
	check.That(t, Most(Abs(z[:ahead])) < 1e-6, "it begins with %g", Most(Abs(z[:ahead]))) // then comes what is in stock's own filters, as in stock
}

func TestAnotherModeAfterSSBGetsItsPower(t *testing.T) {
	for _, mode := range []int{CW, AM} {
		check.Each(t, mode, func(t *testing.T) {
			gain := func(first bool) []float64 {
				s := NewSender(t, RadioView{})
				if first {
					s.Talk(TwoSeconds()[:9600], nil)
				}
				s.Config[AtMode] = byte(mode)
				s.Passes(20)
				if mode == AM {
					_, gain := s.Talk(TwoSeconds()[:24000], nil)
					return gain
				}
				s.Begin(nil)
				s.Dits(1, 60, 0)
				return GainIn(s.OnAir())
			}
			a, b := gain(true), gain(false)
			n := min(len(a), len(b))
			check.That(t, n > 400 && b[0] < -39 && b[n-1] > -30, "%d blocks from %g to %g dB", n, b[0], b[n-1])
			check.That(t, Farthest(a[:n], b[:n]) < 0.3, "it differs by %g dB", Farthest(a[:n], b[:n]))
		})
	}
}

// Speech may be squeezed, and this may not.
func TestTwoTonesFromAComputerThroughTheWholeRadio(t *testing.T) {
	t.Parallel()
	const samples = 6 * Rate / 5
	tones, second := Whistle(1400, 0.4, samples), Whistle(1431.25, 0.4, samples)
	for n := range tones {
		tones[n] += second[n]
	}
	others := func(mode int) float64 {
		z, _ := NewSender(t, RadioView{Mode: mode}).Talk(tones, nil)
		z = z[len(z)-28672 : len(z)-4096]
		return SpectrumOf(z, Blackman(len(z))).Share(func(hz float64) bool { return math.Abs(hz) < 1385 || math.Abs(hz) > 1447 })
	}
	check.That(t, others(UData) < -45 && others(USB) > -40, "%g dB in digital, %g in speech", others(UData), others(USB))
}

// But for a moment while the gain is found: it goes up by up to 3 dB while 2 ms of the speech are on their way.
func TestAWeakMicrophoneGetsNoMoreThanStocksHighestGain(t *testing.T) {
	t.Parallel()
	sent := func(patches Patches) []float64 {
		s := NewSender(t, RadioView{Patches: patches})
		s.SmallSignal = 300
		z, _ := s.Talk(Loud(TwoSeconds()[:28800], 0.05), nil)
		return Abs(z)
	}
	ours, stock := sent(refit), Most(sent(Stock))
	check.Between(t, Most(ours[9600:]), 0.8*stock, 1.02*stock)
	check.That(t, Most(ours) < 1.42*stock, "%g, and stock has %g", Most(ours), stock)
}

func TestItIsKnownFromOneTransmissionToTheNext(t *testing.T) {
	t.Parallel()
	s := NewSender(t, RadioView{})
	_, gain := s.Talk(TwoSeconds(), nil)
	_, again := s.Talk(TwoSeconds()[:9600], nil)
	last := gain[len(gain)-1]
	check.Near(t, again[0], last, 0.5)
	s.Config[AtPower] = 5
	s.Passes(3)
	check.Equal(t, s.Float(PowerGain), -40, "stock forgets it with every new power")
	_, less := s.Talk(TwoSeconds()[:9600], nil)
	check.Near(t, less[0], last+PowerDB(5.5/20.5), 3)
}

func TestAChangeWaitsForTheNextTransmission(t *testing.T) {
	t.Parallel()
	s := NewSender(t, RadioView{})
	off := func() int { return s.Word(limiterIs) }
	s.Talk(TwoSeconds()[:14400], func() {
		s.Config.SetWord(AtExtra, CleanOff)
		check.Equal(t, off(), 0, "in the middle of it")
	})
	seen := 0
	s.Talk(TwoSeconds()[:4800], func() { seen = off() })
	check.Equal(t, seen, 1)
	speak := func(extra, want int) {
		t.Helper()
		s.Config.SetWord(AtExtra, extra)
		s.Talk(TwoSeconds()[:4800], nil)
		check.Equal(t, off(), want, "with %#x", extra)
	}
	for _, extra := range []int{1 << 29, 1<<29 | 3<<24, 30 << 24, 31 << 24} { // a message, the editor: the bit is something else
		speak(extra, 1)
	}
	speak(1<<24, 0)                             // with a sound of the sidetone
	for want, bit := range []int{0, CleanOff} { // and with a wide notch
		speak(1<<27|1<<24|750<<10|bit, want)
	}
	speak(1<<27|1<<24|750<<10, 0)
}

func TestWhatWasInTheMemoryDoesNotMatter(t *testing.T) {
	t.Parallel()
	s := NewSender(t, RadioView{})
	s.Write(LimiterAt, slices.Repeat([]byte{0xFF}, 0x600))
	a, b := say(s, TwoSeconds()[:14400]), say(NewSender(t, RadioView{}), TwoSeconds()[:14400])
	check.That(t, Most(Abs(b.sent)) > 0.005, "nothing is sent")
	check.Equal(t, a.sent, b.sent)
}

// Stock's receiver takes 40,000 instructions for a block, and there are 112,000 cycles.
func TestTheTimeThatItTakesAndWhoWritesItsMemory(t *testing.T) {
	t.Parallel()
	s, count, seen, writes := NewSender(t, RadioView{}), 0, []int{}, 0
	patches := emu.Build(t, "main").End() // stock ends before
	s.OnAll(0x08004000, 0x080FFFFF, func(int) { count++ })
	s.OnWrite(LimiterAt, LimiterAt+native.LimiterSize(t)-1, func(at, _, _ int) {
		writes++
		check.That(t, s.Reg(emu.PC) >= patches, "stock writes to %#x at %#x", at, s.Reg(emu.PC))
	})
	before, after := s.Sensor, s.AfterRun
	s.Sensor = func(r *Radio) { count = 0; before(r) }
	s.AfterRun = func(r *Radio, row *Row) {
		if row.Transmitting {
			seen = append(seen, count)
		}
		after(r, row)
	}
	s.Talk(TwoSeconds()[:9600], nil)
	slices.Sort(seen)
	slices.Reverse(seen)
	check.Between(t, seen[0], 15000, 55000, "the first block") // how many depends on the version of clang
	check.Between(t, seen[1], 15000, 38000, "the others")
	check.That(t, writes > 0, "nobody writes there")
}

// ---- the head ----

func TestTheMenuLine(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	AreLines(t, d.In("Clean TX", ByKnob(-1), ByKnob(-1), ByKnob(1), Key(KeyDial)), Line("Clean TX", "On"), Line("Clean TX", "Off"), Line("Clean TX", "Off"),
		Line("Clean TX", "On"), Line("Clean TX", "Off"))
	check.Equal(t, d.Byte(Settings+0x5D), 0x40)
}

func TestBatterySidetoneAndThisShareAByte(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Set("Clean TX", -1)
	d.Set("Battery", -1)
	d.Set("Sidetone", 1)
	check.Equal(t, d.Byte(Settings+0x5D), 0x40|1<<4|3)
	d.Set("Clean TX", 1)
	check.Equal(t, d.Byte(Settings+0x5D), 1<<4|3)
}

func TestFromTheHeadToTheMainUnit(t *testing.T) {
	for _, c := range [][2]int{{0, 0}, {0x40, 4}, {0x51, 5}, {0x62, 6}, {0xBF, 0}} {
		check.Each(t, c, func(t *testing.T) {
			s := NewShack(t, ShackView{})
			arrives := func() int { s.Run(200); return s.Main.Uint(Frame+AtExtra) >> 24 }
			s.Head.PutByte(Settings+0x5D, c[0])
			check.Equal(t, arrives(), c[1])
			s.Head.PutByte(EditorIsOpen, 1)
			check.Equal(t, arrives(), Recording>>24)
		})
	}
}
