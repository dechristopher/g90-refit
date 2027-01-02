package cw

import (
	"math"
	"slices"
	"sync"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The sound of the sidetone: its curves and harmonics as the converter gets them, the choice in the system menu, and the sample of it.

const (
	soft = iota
	warm
	ofStock
)

const (
	toneState = 0x2000DC18 // the memory of sidetone-main
	toneTop   = 0.005      // the level of stock's, of full scale
	toneDit   = 90 * Block // samples in a dit of the sample
	soundIs   = Settings + 0x5D
)

var sounds = []int{soft, warm, ofStock}

// before is the firmware without it.
var beforeIt = Without("sidetone-main", "voice-main", "comm-main")

// Ways to key: the QSK time in units of 0.1 s; or QSK is off, or the editor for messages is open, and these two only make sidetone.
const (
	noQSK = -1 - iota
	inEditor
)

// phones is a radio of which all is kept that goes to the two converters.
type phones struct {
	*Radio
	on []bool // stock's oscillator, in every block
}

// earView is how one is set. Zero values: 600 Hz, volume 8, CW.
type earView struct {
	sound, way int
	patches    Patches
	hz, mode   int
	before     func(p *phones) // power-on, or nil
}

func listen(t testing.TB, v earView) *phones {
	t.Helper()
	if v.hz == 0 {
		v.hz = 600
	}
	if v.mode == 0 {
		v.mode = CW
	}
	p := &phones{Radio: NewRadio(t, RadioView{Patches: v.patches, Mode: v.mode, Freq: 14_025_000})}
	c := p.Config
	c.Bits(AtFlags, FlagBreakIn, FlagAllowed|FlagBreakIn*b2i(v.way != noQSK))
	c[AtQSK] = 1
	if v.way >= 0 {
		c[AtQSK] = byte(v.way)
	}
	c.SetWord(AtTone, v.hz<<4|8)
	p.choose(v.sound)
	if v.before != nil {
		v.before(p)
	}
	p.Ready()
	if v.way == inEditor {
		c.SetWord(AtExtra, Recording)
		p.Passes(2)
	}
	p.AfterRun = func(*Radio, *Row) { p.on = append(p.on, p.Byte(testToneOn) == 1) }
	p.forget()
	return p
}

func (p *phones) choose(sound int) { p.Config.SetWord(AtExtra, sound<<24) }

func (p *phones) forget() { p.Clear(); p.on = nil }

// noises is what was heard and sent.
type noises struct {
	side, audio []float64
	sent        []complex128
	on, air     []bool
}

// take has it, and forgets it.
func (p *phones) take() (n noises) {
	n.side, n.audio = AudioOf(p.Log)
	n.sent, n.on = SentIn(p.Log), p.on
	n.air = Map(p.Log, func(row Row) bool { return row.Transmitting })
	p.forget()
	return n
}

func (n noises) isOn() bool      { return slices.Contains(n.on, true) }
func (n noises) transmits() bool { return slices.Contains(n.air, true) }

// end is the sample at which the oscillator went off.
func (n noises) end() int {
	last := 0
	for block, on := range n.on {
		if on {
			last = block + 1
		}
	}
	return Block * last
}

// dits closes the key for so many passes of the main loop each.
func (p *phones) dits(passes ...int) noises {
	p.T.Helper()
	for _, n := range passes {
		p.Close(0xFF)
		p.Passes(n)
		p.Close(0)
		p.Passes(6)
	}
	p.Passes(10)
	return p.take()
}

// parts are the elements, each from its first sample to its last.
func parts(x []float64) (out [][]float64) {
	first, last := -1, 0
	for n, v := range x {
		if v == 0 {
			continue
		}
		if first >= 0 && n-last > 200 {
			out, first = append(out, x[first:last+1]), -1
		}
		if first < 0 {
			first = n
		}
		last = n
	}
	if first >= 0 {
		out = append(out, x[first:last+1])
	}
	return out
}

// expected is an element for which the oscillator was on for so many samples.
func expected(on int, hz float64, sound int) []float64 {
	up, down := 384, 576
	if sound == ofStock {
		up, down = 240, 240
	}
	out := make([]float64, on+down-1)
	for i := range out {
		n := float64(i + 1)
		p := min(n/float64(up), 1)
		if n > float64(on) {
			p = 1 - (n-float64(on))/float64(down)
		}
		w := 2 * math.Pi * hz * n / Rate
		s := math.Sin(w)
		if sound == warm {
			s += 0.1*math.Cos(2*w) + 0.03*math.Sin(3*w)
		}
		if sound != ofStock {
			p = p * p * (3 - 2*p)
		}
		out[i] = toneTop * s * p
	}
	return out
}

// isElement compares one with what is expected of it. Nothing cuts off the end: neither the receiver nor the volume.
func isElement(t *testing.T, x []float64, on int, hz float64, sound int) {
	t.Helper()
	want := expected(on, hz, sound)
	check.Near(t, float64(len(x)), float64(len(want)), 5, "samples")
	size := min(len(x), len(want))
	check.That(t, Farthest(x[:size], want[:size]) < 0.004*toneTop, "it is %g of its level away", Farthest(x[:size], want[:size])/toneTop)
}

type keyedView struct {
	sound, way int
	patches    Patches
}

var (
	allKeyed  = map[keyedView]func(t testing.TB) noises{}
	keyedLock sync.Mutex
)

// keyedAs has four elements, made only once for all tests.
func keyedAs(t testing.TB, v keyedView) noises {
	t.Helper()
	check.NeedsStock(t)
	keyedLock.Lock()
	get := allKeyed[v]
	if get == nil {
		var once sync.Once
		var n noises
		get = func(t testing.TB) noises {
			once.Do(func() { n = listen(t, earView{sound: v.sound & 3, way: v.way, patches: v.patches}).keyedWith(v.sound) })
			check.That(t, n.on != nil, "there is nothing to hear")
			return n
		}
		allKeyed[v] = get
	}
	keyedLock.Unlock()
	return get(t)
}

func (p *phones) keyedWith(sound int) noises {
	if sound > 3 { // Clean TX is off, too
		p.choose(sound)
	}
	return p.dits(2, 6, 6, 12)
}

var ways = []int{0, 1, 5, noQSK, inEditor}

func TestTheCurveAndTheHarmonics(t *testing.T) {
	for _, way := range ways {
		for _, sound := range sounds {
			check.Each(t, []int{way, sound}, func(t *testing.T) {
				n := keyedAs(t, keyedView{sound: sound, way: way})
				on := Elements(Map(n.on, func(v bool) Tick { return Tick{Down: v} }))
				elements := parts(n.side)
				check.Equal(t, []int{len(elements), len(on)}, []int{4, 4})
				check.That(t, n.transmits(), "it does not switch over") // which it does in any case
				for i, x := range elements {
					isElement(t, x, Block*on[i], 600, sound)
				}
			})
		}
	}
}

func TestStockStillSoundsLikeStock(t *testing.T) {
	for _, way := range []int{0, 1, noQSK, inEditor} {
		check.Each(t, way, func(t *testing.T) {
			ours, old := keyedAs(t, keyedView{sound: ofStock, way: way}).side, keyedAs(t, keyedView{way: way, patches: beforeIt}).side
			check.That(t, Farthest(ours, old) < 0.01*toneTop && Peak(old) > 0.99*toneTop, "it is %g away", Farthest(ours, old))
		})
	}
}

// Its bit is the next one in the same word.
func TestCleanTXOffDoesNotChangeTheSound(t *testing.T) {
	for _, sound := range sounds {
		check.Each(t, sound, func(t *testing.T) {
			ours, alone := keyedAs(t, keyedView{sound: sound | 4, way: 1}).side, keyedAs(t, keyedView{sound: sound, way: 1}).side
			check.That(t, Peak(alone) > 0.9*toneTop && slices.Equal(ours, alone), "it is different")
		})
	}
}

// clicks are dB of what is more than 150 Hz away from the tone and its harmonics, against all: near the tone, and farther than 1 kHz.
func clicks(x []float64, tone float64) (near, far float64) {
	s, all := Spectrum(SpectrumOf(Real(x), Blackman(len(x)))), 0.0
	for n, p := range s[:len(s)/2] {
		hz := HzOf(n, len(s))
		all += p
		if min(math.Abs(hz-tone), math.Abs(hz-2*tone), math.Abs(hz-3*tone)) > 150 {
			if math.Abs(hz-tone) < 1000 {
				near += p
			} else {
				far += p
			}
		}
	}
	return PowerDB(near / all), PowerDB(far / all)
}

func TestTheClicksAreWeaker(t *testing.T) {
	for _, sound := range []int{soft, warm} {
		check.Each(t, sound, func(t *testing.T) {
			near, far := clicks(keyedAs(t, keyedView{sound: sound, way: 1}).side, 600)
			oldNear, oldFar := clicks(keyedAs(t, keyedView{way: 1, patches: beforeIt}).side, 600)
			check.That(t, near < oldNear-6 && far < oldFar-6, "%.1f and %.1f dB, before %.1f and %.1f", near, far, oldNear, oldFar)
		})
	}
}

// What is received, and what is sent.
func TestAllElseIsTheSameToTheBit(t *testing.T) {
	for _, sound := range sounds {
		check.Each(t, sound, func(t *testing.T) {
			for _, way := range []int{0, 1, noQSK, inEditor} {
				ours, old := keyedAs(t, keyedView{sound: sound, way: way}), keyedAs(t, keyedView{way: way, patches: beforeIt})
				check.That(t, !Silent(ours.audio) && slices.Equal(ours.audio, old.audio), "what is received differs")
				check.That(t, slices.Equal(ours.sent, old.sent), "what is sent differs")
				check.That(t, slices.Equal(ours.on, old.on) && slices.Equal(ours.air, old.air), "it switches at another time")
			}
		})
	}
}

// Our code is in the place of a copy that only the scope needs.
func TestTheScopeGetsEverySample(t *testing.T) {
	t.Parallel()
	p, count := listen(t, earView{way: 1}), 0
	p.On(0x08008D7E, func() {
		copied := p.Read(0x200058FC, 256)
		check.That(t, slices.Equal(copied, p.Read(0x200057F8, 256)) && slices.ContainsFunc(copied, func(b byte) bool { return b != 0 }), "it has other samples")
		count++
	})
	p.Passes(5)
	check.That(t, count > 50, "only %d blocks", count)
}

// Instructions in one block of 0.67 ms, or 112,000 clock cycles. Stock's receiver uses some 40,000.
func TestTheTimeThatItTakes(t *testing.T) {
	for _, sound := range []int{soft, warm} {
		check.Each(t, sound, func(t *testing.T) {
			p, count, most := listen(t, earView{sound: sound, way: 1}), 0, 0
			at := p.Address("sidetone") &^ 1
			p.OnAll(at, at+0x400, func(int) { count++ })
			p.OnAll(0x08010EE0, 0x08010F67, func(int) { count++ })
			p.Close(0xFF)
			for range 6 {
				count = 0
				p.Block()
				most = max(most, count)
				p.Passes(1)
			}
			check.Between(t, most, 501, 5999)
		})
	}
}

// ---- the sample ----

// morse is the start and the length of what is louder than half, in dits of the sample.
func morse(x []float64) (out [][2]float64) {
	loud := Runs(Map(Smooth(Map(x, math.Abs), Even(480)), func(v float64) Tick { return Tick{Down: v > toneTop/math.Pi} }))
	at, dits := 0, func(samples int) float64 { return math.Round(float64(samples)/toneDit*10) / 10 }
	for _, r := range loud {
		if r.Down {
			out = append(out, [2]float64{dits(at), dits(r.Ms)})
		}
		at += r.Ms
	}
	return out
}

func TestANewChoiceIsHeardAtOnce(t *testing.T) {
	for _, mode := range []int{CW, USB, AM} {
		check.Each(t, mode, func(t *testing.T) {
			p := listen(t, earView{hz: 470, mode: mode, way: 1})
			p.Passes(20)
			check.That(t, Silent(p.take().side), "it is heard at power-on")
			for _, sound := range []int{warm, ofStock, soft} {
				p.choose(sound)
				p.Passes(60)
				n := p.take()
				check.Equal(t, morse(n.side), [][2]float64{{0, 1}, {2, 3}, {6, 1}})
				check.That(t, !n.isOn() && !n.transmits(), "it transmits, or stock's oscillator is on")
				check.Equal(t, len(slices.Compact(n.sent)), 1, "different samples sent")
				dah := parts(n.side)[1]
				check.Near(t, Peak(dah)/Peak(expected(9600, 470, sound)), 1, 0.01)
				check.Near(t, Pitch(dah), 470, 1)
				check.Near(t, float64(len(dah)), float64(3*toneDit+len(expected(1, 470, sound))), 6)
			}
		})
	}
}

func TestAQuickChangeStartsItAgain(t *testing.T) {
	t.Parallel()
	p := listen(t, earView{way: 1})
	p.choose(warm)
	p.Passes(20) // in the dah
	p.choose(ofStock)
	p.Passes(60)
	side := p.take().side
	heard := Map(morse(side), func(m [2]float64) float64 { return m[1] })
	check.That(t, len(heard) == 4 && heard[0] == 1 && heard[1] > 2 && heard[1] < 3 && heard[2] == 3 && heard[3] == 1,
		"the dah should go on as the new dit: %v", heard)
	check.That(t, Peak(Steps(side)) < toneTop*(2*math.Pi*600/Rate*1.3+1./240), "there is a jump")
}

func TestTheKeyGoesFirst(t *testing.T) {
	for _, way := range []int{1, noQSK} {
		check.Each(t, way, func(t *testing.T) {
			p := listen(t, earView{way: way})
			p.choose(warm)
			p.Passes(18) // in the dah
			p.Close(0xFF)
			p.Passes(6)
			p.Close(0)
			p.Passes(60)
			n := p.take()
			check.That(t, n.isOn() && Silent(n.side[n.end()+576:]), "the rest of it comes")
		})
	}
}

func TestOtherTonesGoFirstToo(t *testing.T) {
	t.Parallel()
	p := listen(t, earView{way: 1})
	p.choose(warm)
	p.Passes(8)
	p.Config[AtTone] ^= 1 // the tone for a new CW volume
	p.Passes(60)
	n := p.take()
	check.That(t, n.isOn() && Silent(n.side[n.end()+576:]), "the rest of it comes")
}

func TestNotWhileItTransmits(t *testing.T) {
	t.Parallel()
	p := listen(t, earView{way: 15}) // it waits for 1.5 s before it receives again
	p.dits(6)
	p.choose(warm)
	p.Passes(60)
	n := p.take()
	check.That(t, !slices.Contains(n.air, false) && Silent(n.side), "it is heard")
}

func TestATuneFadesWithItsOwnPitch(t *testing.T) {
	t.Parallel()
	p := listen(t, earView{way: 1})
	p.PutFloat(0x20003020, 1200*2*math.Pi/Rate)
	p.PutByte(testToneOn, 1)
	p.Passes(6)
	p.PutByte(testToneOn, 0)
	p.Passes(6)
	n := p.take()
	one := parts(n.side)
	check.Equal(t, len(one), 1)
	want := expected(n.end(), 1200, soft)
	size := min(len(one[0]), len(want))
	check.That(t, Farthest(one[0][:size], want[:size]) < 0.004*toneTop, "it is %g away", Farthest(one[0][:size], want[:size]))
}

// choice is the sound that the main unit has, and where it is in the sample.
func choice(p *phones, sound, sample int) {
	p.T.Helper()
	check.Equal(p.T, []int{p.Word(toneState + 4), p.Word(toneState + 8)}, []int{sound, sample})
}

// The bits are something else then.
func TestMessagesAndTheEditorLeaveTheChoiceAlone(t *testing.T) {
	t.Parallel()
	p := listen(t, earView{sound: warm, way: 1})
	for _, c := range [][2]int{{1, 0}, {1, 1}, {3, 2}, {3, 0}, {7, 31}, {0, 30}, {0, 31}} {
		p.Config.SetWord(AtExtra, c[0]<<29|c[1]<<24)
		p.Passes(3)
		choice(p, warm, 0) // and there is no sample
	}
	p.choose(warm)
	p.Passes(3)
	choice(p, warm, 0)
}

// Its bit is right above those of the choice and of Clean TX.
func TestAWideNotchDoesNotHoldItBack(t *testing.T) {
	t.Parallel()
	p := listen(t, earView{way: 1})
	for _, sound := range []int{warm, ofStock, soft} {
		for _, cleanOff := range []int{0, 4} {
			p.Config.SetWord(AtExtra, (8|cleanOff|sound)<<24|425<<10)
			p.Passes(3)
			check.Equal(t, p.Word(toneState+4), sound)
		}
	}
}

// Whatever it did before, and whether the first settings are there before the converter runs or after.
func TestNothingIsHeardAtPowerOn(t *testing.T) {
	for _, late := range []int{0, 300} {
		check.Each(t, late, func(t *testing.T) {
			p := listen(t, earView{way: 1})
			p.choose(warm)
			p.Passes(15) // in a sample
			check.That(t, p.Word(toneState+8) > 0, "there is none")
			p.on = nil
			p.PowerOn(late)
			p.Passes(30)
			check.That(t, Silent(p.take().side), "it is heard")
			check.Equal(t, p.Word(toneState+4), warm)
			one := parts(p.dits(6).side)
			check.Equal(t, len(one), 1)
			check.Near(t, Peak(one[0])/Peak(expected(2880, 600, warm)), 1, 0.01)
			check.Equal(t, p.Word(0x0800F244), toneState+24+0x20, "start-up clears it, and stuck-main's behind it")
		})
	}
}

// Without the paddle: the tone for a new CW volume.
func TestStocksLoopForReceiving(t *testing.T) {
	for _, sound := range sounds {
		check.Each(t, sound, func(t *testing.T) {
			p := listen(t, earView{sound: sound, way: 1})
			p.Config[AtTone] ^= 1
			p.Passes(20)
			n := p.take()
			one := parts(n.side)
			check.That(t, len(one) == 1 && !n.transmits(), "%d elements", len(one))
			on := Elements(Map(n.on, func(v bool) Tick { return Tick{Down: v} }))
			check.Equal(t, len(on), 1)
			isElement(t, one[0], Block*on[0], 600, sound)
		})
	}
}

func TestNothingElseWritesWhereItKeepsItsState(t *testing.T) {
	t.Parallel()
	p, writes := listen(t, earView{sound: warm, way: 1}), 0
	at := p.Address("sidetone") &^ 1
	p.OnWrite(toneState, toneState+23, func(int, int, int) {
		writes++
		check.Between(t, p.Reg(emu.PC), at, at+0x3FF, "code that writes there")
	})
	p.dits(6, 6)
	check.That(t, writes > 0, "nothing does")
}

// ---- the head ----

func sounding(value string) emu.Line { return Line("Sidetone", value) }

func TestTheMenuHasTheSidetoneAndSavesIt(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	pictures := d.In("Sidetone", ByKnob(1), ByKnob(1), ByKnob(1), ByKnob(-1), ByKnob(1))
	AreLines(t, pictures, Map([]string{"Soft", "Warm", "Stock", "Soft", "Stock", "Soft"}, sounding)...)
	check.Equal(t, d.Byte(soundIs), 0)
}

func TestTheListPlaysEveryChoiceAndEXITGoesBack(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	is := func(sound int) { t.Helper(); check.Equal(t, d.Call("sidetone_word")>>24, sound) }
	played := map[int]bool{}
	d.On(0x080153C4, func() { played[d.Byte(soundIs)>>4] = true })
	shown := d.In("Sidetone", Key(KeyDial), ByKnob(1), ByKnob(1), Key(KeyExit))
	a := ListOf(t, shown[1])
	check.Equal(t, []any{a.Title, a.Names, a.Was, a.At, a.Keys}, []any{"Sidetone", [][]string{{"Soft", "Warm", "Stock"}}, "Soft", "Soft", "- OK EXIT -"})
	check.Equal(t, ListOf(t, shown[3]).At, "Stock")
	check.That(t, played[soft] && played[warm] && played[ofStock], "it plays only %v", played)
	is(soft)
	d.System(Key(KeyDial), ByKnob(1), Key(KeyOK), Close)
	is(warm)
	check.Equal(t, d.Byte(soundIs)>>4, warm)
}

func TestTheBatteryAndTheSidetoneShareAByte(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Set("Sidetone", 2)
	d.Set("Battery", -1)
	check.Equal(t, d.Byte(soundIs), 3|ofStock<<4)
	check.Equal(t, []string{d.Value("Battery"), d.Value("Sidetone")}, []string{"Off", "Stock"})
	d.System(ByKnob(1), Close)
	check.Equal(t, d.Byte(soundIs), 3|soft<<4)
}

// The whole word, with a message and the editor in between.
func TestTheSoundFromTheHeadToTheMainUnit(t *testing.T) {
	for saved, sound := range map[int]int{0: soft, 3: soft, 0x12: warm, 0x21: ofStock, 0x30: soft, 0xBF: soft} {
		check.Each(t, saved, func(t *testing.T) {
			s := NewShack(t, ShackView{Messages: map[int]Message{1: {Text: "E"}}})
			top := func() int { return s.Main.Uint(KeyWord) >> 24 }
			s.Head.PutByte(soundIs, saved)
			s.Run(200)
			check.Equal(t, top(), sound)
			s.Send(1)
			again, message := false, false
			for range 20 {
				s.Run(50)
				again = again || message && top() == sound
				message = message || top()>>5 != 0
			}
			check.That(t, message && again, "the message, and then the choice again: %v, %v", message, again)
			s.Head.PutByte(EditorIsOpen, 1)
			s.Run(200)
			check.Equal(t, top(), Recording>>24, "with every choice")
		})
	}
}
