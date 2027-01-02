package decoder

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// The decoder in the firmware.

const (
	receiverAt = 0x2000D390 // the memory of decoder.h: whether it listens
	isOpen     = 0x4F50454E
	ownTone    = 0x2000DC2C // how loud the sidetone is now
)

func inRadio(rate int) func(f *Fist) { return func(f *Fist) { f.Rate = rate } }
func at(tone float64) func(f *Fist)  { return func(f *Fist) { f.Tone = tone } }

func TestItReceivesInTheFirmware(t *testing.T) {
	for _, c := range [][4]float64{{13, 700, 0, 20}, {28, 700, 60, 10}, {20, 400, -70, 10}, {35, 1000, 0, 20}} {
		check.Each(t, c, func(t *testing.T) {
			tone := int(c[1])
			l := NewListener(t, ListenerView{Tone: tone, Low: tone - 250, High: tone + 250})
			x := by(c[0], offset(c[2]), at(c[1]), inRadio(Rate), between(0.7, 1.4)).Send(call)
			l.Feed(Together(x, Noises(len(x), NoiseFor(Rate, c[3]), 1)))
			check.Equal(t, trimmed(l.Text), call)
		})
	}
}

// So the signal above does arrive as on a radio, and there was something to improve.
func TestTheStockDecoderNeedsTheExactTone(t *testing.T) {
	for _, c := range []struct {
		hz          float64
		least, most int
	}{{0, 0, 4}, {60, 8, 99}} {
		check.Each(t, c.hz, func(t *testing.T) {
			l := NewListener(t, ListenerView{Patches: Stock})
			l.Feed(by(20, offset(c.hz), inRadio(Rate), between(0.7, 1)).Send(call))
			check.Between(t, Errors(call, l.Text), c.least, c.most, "%q", l.Text)
		})
	}
}

// air is the main unit with a key and something to hear, which it does not while it transmits. Time goes on in steps of 1 ms.
type air struct {
	*Operator
	audio   []float64
	stalled bool // the main loop is somewhere else
	leaks   bool // with QSK off the receiver goes on while we key, and gets a trace of the sidetone, exactly at the CW tone
	pass    int  // ms of the main loop, if it leaks
}

func onAir(t *testing.T, audio []float64, noise float64, v KeyerView) *air {
	t.Helper()
	a := &air{Operator: NewOperator(t, v), pass: 1}
	a.audio = Together(Noises(len(audio)+60*perSecond, noise, 1), audio)
	a.Put(Frame+AtTone, UsualTone<<4)
	a.PutByte(Frame+AtHigh, 950/50-1, 450/50-1)
	a.AfterMs = a.goesOn
	return a
}

func (a *air) goesOn() {
	a.T.Helper()
	now := len(a.Log) - 1
	part := a.audio[12*now : 12*now+12]
	if a.leaks {
		a.stalled = (now+1)%a.pass > 0
		if now > 0 && a.Log[now-1].Down {
			for n := range part {
				part[n] += 3e-4 * 1e3 * math.Cos(2*math.Pi*UsualTone*float64(12*now+n)/perSecond)
			}
		}
	}
	tick := a.Log[now]
	a.PutByte(Sending, b2i(tick.TX))
	if !tick.TX {
		for _, v := range part {
			a.SetS(0, v*1e-3)
			a.Call("heard")
		}
	}
	turns := b2i(!a.stalled)
	if a.leaks {
		a.PutFloat(ownTone, float64(b2i(tick.Down)))
		turns += turns * (a.pass / 8) // so that it does not fall behind
	}
	for range turns {
		a.Call("turn")
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (a *air) prints(want string) { a.T.Helper(); check.Equal(a.T, trimmed(a.Line()), want) }

func (a *air) listens() bool { return a.Word(receiverAt) == isOpen }

func TestTheSameInTheFirmwareAsHere(t *testing.T) {
	t.Parallel()
	const text = call + " 5NN TU"
	x := WithNoise(by(24, offset(33), between(0.6, 2)).Send(text), 8, 1)
	a := onAir(t, x, 0, AtPaddle(25))
	a.Wait(len(x) / 12)
	a.prints(text)
	check.Equal(t, trimmed(decode(t, x)), text)
}

func TestWhatCameBeforeOurOwnKeyingIsPrintedBeforeIt(t *testing.T) {
	for _, c := range [][2]int{{40, 25}, {400, 25}, {40, 50}} {
		check.Each(t, c, func(t *testing.T) {
			x := by(25, between(0.5, 0)).Send("DE K4SWL")
			a := onAir(t, x, 0.05, AtPaddle(c[1]))
			a.Wait(len(x)/12 + c[0])
			check.That(t, trimmed(a.Line()) != "DE K4SWL" && a.listens(), "it has all of it already") // so the end has yet to come out
			a.Paddles("E R", c[1], nil)
			a.Wait(300)
			a.prints("DE K4SWL E R")
		})
	}
}

func repeated(x []float64, count int) []float64 { return slices.Repeat(x, count) }

func directly(wpm int, qsk bool) KeyerView {
	v := AtPaddle(wpm)
	v.Hang, v.QSK = 0, qsk
	return v
}

// With the fastest QSK, on a frequency with someone else on it.
func TestItHearsNothingInTheGapsOfOurOwnKeying(t *testing.T) {
	t.Parallel()
	a := onAir(t, repeated(by(30, between(0, 0)).Send("EISH5 TEST"), 8), 0.05, directly(18, true))
	a.Paddles("CQ TEST DE K4SWL", 18, nil)
	a.prints("CQ TEST DE K4SWL")
	both := slices.ContainsFunc(a.Log, Tick.IsTX) && slices.ContainsFunc(a.Log, func(t Tick) bool { return !t.TX })
	check.That(t, both, "it does not switch over")
}

func TestItStopsListeningWhenTheFirmwareItselfTransmits(t *testing.T) {
	t.Parallel()
	l := NewListener(t, ListenerView{})
	is := func(states ...int) {
		t.Helper()
		check.That(t, slices.Contains(states, l.Word(receiverAt)), "it is %#x", l.Word(receiverAt))
	}
	l.Key(0, false)
	l.Passes(1)
	is(isOpen)
	l.Key(0xFF, true)
	l.Passes(1)
	is(isOpen+1, isOpen+2)
	l.Key(0, false)
	l.Passes(1)
	check.That(t, l.Word(receiverAt) != isOpen, "it listens at once: it could be a gap in our keying")
	l.Feed(make([]float64, Rate*7/10)) // 8 dits of 80 ms
	is(isOpen)
}

func leaky(t *testing.T, audio []float64, v KeyerView) *air {
	t.Helper()
	a := onAir(t, audio, 0.05, v)
	a.leaks = true
	return a
}

// Neither from ourselves nor from a station that goes on meanwhile. Slow gaps between words are longer than the 0.3 s after keying.
func TestNothingGetsBetweenOurOwnWords(t *testing.T) {
	for _, c := range []struct {
		wpm int
		qsk bool
	}{{8, false}, {8, true}, {13, false}, {13, true}, {28, false}} {
		check.Each(t, fmt.Sprint(c), func(t *testing.T) {
			other := by(25, offset(40), between(0, 0.3)).Send("EISH5 TEST DE NR7Y ")
			a := leaky(t, repeated(other, 6), directly(c.wpm, c.qsk))
			a.Wait(2500)
			a.Paddles("CQ DE KF1BER", c.wpm, nil)
			line := trimmed(a.Line())
			check.That(t, strings.HasSuffix(line, " CQ DE KF1BER") && strings.HasPrefix(line, "ISH5"), "it prints %q", line)
			a.Wait(8*1200/c.wpm + 2500)
			_, after, found := strings.Cut(a.Line(), " CQ DE KF1BER ")
			check.That(t, found && trimmed(after) != "", "it is not heard again: %q", a.Line())
		})
	}
}

// Drawing takes up to 60 ms, longer than a dit. What the receiver hears until then does not get into the decoder at all.
func TestABusyMainLoopSeesTheSidetoneTooLate(t *testing.T) {
	t.Parallel()
	v := AtPaddle(30)
	v.QSK = false
	a := leaky(t, nil, v)
	a.pass = 60
	a.Wait(1500)
	for _, text := range []string{"E", "I", "T", "A"} {
		a.Paddles(text, 30, nil)
		a.Wait(2500)
	}
	check.Equal(t, strings.Fields(a.Line()), []string{"E", "I", "T", "A"})
}

func TestItListensAgainAfterAGapBetweenWords(t *testing.T) {
	for _, c := range [][2]int{{8, 1200}, {20, 480}, {40, 300}} {
		check.Each(t, c[0], func(t *testing.T) {
			v, gap := AtPaddle(c[0]), 7*1200/c[0]
			v.QSK = false
			a := leaky(t, nil, v)
			a.Wait(300)
			a.Paddles("E", c[0], nil) // which has waited for 7 dits
			a.Wait(1)
			shut := gap
			for !a.listens() {
				a.Wait(1)
				shut++
			}
			check.Near(t, float64(shut), float64(max(c[1], gap)), 6)
		})
	}
}

// Ten seconds and three are no dah and dit of an operator, but the keyer takes them for that. Two seconds are the most it waits.
func TestTuningUpWithAStraightKeyDoesNotMakeItDeaf(t *testing.T) {
	t.Parallel()
	v := AtKey(25)
	v.QSK = false
	a := leaky(t, nil, v)
	a.pass = 100 // saves time
	a.Run(1, 9000)
	a.Wait(200)
	a.Run(1, 3000)
	a.pass = 1
	a.Wait(1800)
	check.That(t, !a.listens(), "it listens too early")
	a.Wait(200)
	check.That(t, a.listens(), "it is deaf")
}

// whole is all of the main unit with QSK off. A part of what it gives to the sidetone's amplifier comes back into its receiver.
type whole struct{ *Radio }

func newWhole(t *testing.T, part float64) whole {
	t.Helper()
	w := whole{NewRadio(t, RadioView{Mode: CW, Freq: 14_025_000, Low: 450/50 - 1, High: 950/50 - 1})}
	w.Config.Bits(AtFlags, FlagBreakIn, FlagAllowed)
	w.Config.SetWord(AtTone, UsualTone<<4|8)
	w.Config.SetWord(AtExtra, 0)
	w.Config[0x26] |= 0x10 // the decoder is on
	w.Ready()
	tone, others := make([]float64, Block), w.Antenna
	w.Antenna = func(n int) []complex128 {
		out := others(n)
		for i := range out {
			out[i] += complex(part*tone[i], 0)
		}
		return out
	}
	w.AfterRun = func(_ *Radio, row *Row) { tone = row.Side }
	w.spend(200)
	return w
}

func (w whole) spend(ms int) {
	w.T.Helper()
	for range ms / 10 {
		w.PassesOf(5, 2)
		w.Put(0x2000BC78, 1001) // stock asks for a letter every 1000 passes
		check.That(w.T, !w.Transmitting(), "it transmits")
	}
}

func (w whole) send(text string) {
	w.T.Helper()
	const dit = 60
	for _, c := range []byte(text) {
		for _, e := range Morse[c] {
			w.Close(1)
			w.spend(map[rune]int{'.': dit, '-': 3 * dit}[e])
			w.Close(0)
			w.spend(dit)
		}
		w.spend(2 * dit)
	}
}

func (w whole) prints(want string) {
	w.T.Helper()
	check.Equal(w.T, trimmed(string(w.Read(DecoderLine, 27))), want)
}

// The owner saw the last letter again, or one like it: 0.6 s after its end, when what comes from the receiver is no longer dropped.
func TestWithQSKOffNothingIsDecodedTwice(t *testing.T) {
	for _, part := range []float64{0.1, 1e-3, 1e-4} {
		check.Each(t, part, func(t *testing.T) {
			w := newWhole(t, part)
			w.send("RK")
			w.spend(1200)
			w.prints("RK")
			check.Equal(t, w.Word(receiverAt), isOpen)
		})
	}
}

func TestTheSampleOfASidetoneIsNotDecodedEither(t *testing.T) {
	t.Parallel()
	w := newWhole(t, 1e-2)
	w.Config.SetWord(AtExtra, 1<<24) // Warm
	w.spend(2000)
	w.prints("")
}

func TestItHearsTheAnswer(t *testing.T) {
	t.Parallel()
	a := onAir(t, nil, 0.05, AtPaddle(25))
	a.Paddles("K4SWL", 25, nil)
	x := by(22, offset(-50), between(0.5, 1.5)).Send("K4SWL UR 5NN BK")
	copy(a.audio[12*len(a.Log)+3600:], Together(x, Noises(len(x), 0.05, 3)))
	a.Wait(300 + len(x)/12)
	a.prints("K4SWL K4SWL UR 5NN BK")
}

func TestANewToneAndANewFilter(t *testing.T) {
	t.Parallel()
	l := NewListener(t, ListenerView{})
	for _, tone := range []int{700, 500} {
		l.Tune(tone, 450, 950)
		l.Feed(by(25, at(float64(tone)), inRadio(Rate), between(0.5, 1.2)).Send(call))
	}
	want := strings.Fields(call + " " + call)
	check.Equal(t, strings.Fields(l.Text), want)
	l.Tune(500, 450, 550)
	l.Feed(by(25, at(590), inRadio(Rate), between(0.5, 1.2)).Send("TEST"))
	got := strings.Fields(l.Text)
	check.Equal(t, got[:len(want)], want)
	check.That(t, !strings.Contains(strings.Join(got[len(want):], ""), "T"), "it still hears %q", got[len(want):])
}

func TestItRecoversWhenTheMainLoopWasAway(t *testing.T) {
	t.Parallel()
	x := by(25, between(0.5, 2)).Send("CQ CQ CQ CQ CQ DE K4SWL")
	a := onAir(t, x, 0.05, AtPaddle(25))
	a.Wait(1000)
	a.stalled = true
	a.Wait(3000)
	a.stalled = false
	a.Wait(len(x)/12 - 4000 + 1000)
	check.That(t, strings.HasSuffix(trimmed(a.Line()), "CQ DE K4SWL"), "it prints %q", a.Line())
}

// The notch and the peak filter, which are off here, need the decoder's hook.
var withoutIt = Without("decoder-main", "notch-main", "peak-main", "noise-main", "voice-main", "comm-main")

// audio_hook stands for two instructions.
func TestTheAudioIsUndisturbed(t *testing.T) {
	x := by(40, inRadio(Rate), between(0, 0)).Send("TE")
	for mode := 1; mode <= 7; mode++ {
		check.Each(t, mode, func(t *testing.T) {
			var heard [2][]string
			for n, patches := range []Patches{"", withoutIt} {
				l := NewListener(t, ListenerView{Patches: patches, Mode: mode})
				l.On(0x0800880C, func() { heard[n] = append(heard[n], string(l.Read(Buffers[0], 256))+string(l.Read(Buffers[2], 256))) })
				l.Feed(x)
			}
			check.That(t, slices.Equal(heard[0], heard[1]), "it is different")
			slices.Sort(heard[0])
			check.That(t, len(slices.Compact(heard[0])) > len(heard[1])/2, "it is silent")
		})
	}
}

// turn_hook stands for one instruction.
func TestTheRestOfTheMainLoopIsUndisturbed(t *testing.T) {
	t.Parallel()
	ours, without := NewMain(t), NewMain(t, withoutIt.Names()...)
	ours.Passes(5)
	without.Passes(5)
	a, b := ours.Read(0x20000000, 0xD000), without.Read(0x20000000, 0xD000)
	for n := range a {
		check.That(t, a[n] == b[n], "%#x is different", 0x20000000+n)
	}
	check.Equal(t, ours.Chip, without.Chip)
}

// The stack comes from above, and needs under 2 KB.
func TestItLeavesTheRAMOfTheOthersAlone(t *testing.T) {
	for last, end := range map[string]int{"decoder-main": 0x2002E000, "voice-main": 0x2002E400} {
		check.Each(t, last, func(t *testing.T) {
			v := AtPaddle(25)
			if last != "voice-main" {
				v.Patches = Without("voice-main", "comm-main")
			}
			a := onAir(t, nil, 0.05, v)
			check.Equal(t, a.Has("voice"), last == "voice-main")
			mark := func(size int) []byte { return slices.Repeat([]byte{0x5A}, size) }
			a.Write(0x20018000, mark(0x9000))
			a.Write(end, mark(0x1000))
			a.Wait(1500)
			check.That(t, slices.Equal(a.Read(0x20018000, 0x9000), mark(0x9000)) && slices.Equal(a.Read(end, 0x1000), mark(0x1000)), "it writes there")
		})
	}
}
