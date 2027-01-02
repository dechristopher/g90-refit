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

// Voice messages: recorded from the microphone, kept in the flash and sent by the whole emulated main unit.

// inBands is the level in dB of every 500 Hz, from -4 to 4 kHz.
func inBands(z []complex128) []float64 {
	const size = 4096
	var whole Spectrum
	for at := 0; at < len(z)-size; at += size / 2 {
		whole = whole.Add(SpectrumOf(z[at:at+size], Hann(size)))
	}
	out := make([]float64, 16)
	for n := range out {
		low := float64(500*n - 4000)
		out[n] = PowerDB(whole.Sum(func(hz float64) bool { return hz >= low && hz < low+500 }))
	}
	return out
}

// is1250 says whether that tone is what is sent: in the band from 1000 to 1500 Hz, on the side of USB.
func is1250(t *testing.T, z []complex128) {
	t.Helper()
	b := inBands(z)
	check.Equal(t, ArgMax(b), 5, "the strongest band")
	check.That(t, b[5] > Most(slices.Delete(slices.Clone(b), 5, 6))+25, "there is something else: %.0f dB", b)
}

// ---- sending ----

func TestAMessageGoesOnTheAirLikeLiveSpeech(t *testing.T) {
	for _, mode := range []int{lsb, USB, AM, FM} {
		check.Each(t, mode, func(t *testing.T) {
			view := RadioView{Mode: mode}
			if mode == FM {
				view.Freq = 29_600_000
			}
			b := NewBooth(t, view)
			b.Live(Short()[:24000]) // stock's power control has to find its gain after power-on, for both
			live := b.Live(Short())
			told := b.Keep(Short(), 0)
			check.That(t, told.State == IsSaved && !told.Busy, "the answer is %+v", told)
			check.Near(t, float64(told.Tenths)/10, float64(len(Short()))/Rate, 0.25)
			for range 2 { // as often as you like
				sent := b.SendAll(0)
				x, y, heard := inBands(live), inBands(sent), 0
				for n := range x {
					if x[n] > Most(x)-30 {
						heard++
						check.Near(t, y[n], x[n], 2, "band %d", n)
					}
				}
				check.That(t, heard >= 4, "only %d bands", heard)
				check.That(t, Unlike(Abs(live), Abs(sent)) < 1.8, "it differs by %g dB", Unlike(Abs(live), Abs(sent)))
				check.Near(t, Most(Abs(sent))/Most(Abs(live)), 1, 0.15)
				check.Near(t, float64(len(sent)-len(Short()))/Rate, 0, 0.4)
			}
			check.Equal(t, len(b.Cells.Erased), 0, "it was empty: nothing to erase")
		})
	}
}

// At the level and with the volume of the sidetone. The receiver is off, as always when transmitting.
func TestOneHearsWhatIsSent(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.SendAll(0)
	side, _ := AudioOf(b.Log)
	check.Between(t, Peak(side)/0.005, 0.3, 0.7) // the sidetone has 0.005, if it is not a soft one
	check.That(t, UnlikeInShape(side, Short()) < 2, "it differs by %g dB", UnlikeInShape(side, Short()))
}

func TestAMessageStopsAtOnce(t *testing.T) {
	for what, passes := range map[string]int{"key": 8, "left": 3, "right": 3, "band": 4, "mode": 4, "link": 4, "button": 4} {
		check.Each(t, what, func(t *testing.T) {
			b := NewBoothWith(t, RadioView{})
			b.Clear()
			b.Ask(SendIt, 0, 2)
			b.Passes(30)
			check.That(t, b.Transmitting() && b.Busy() && b.Asks()&ByMessage != 0, "it does not send: %+v", b.Told())
			if what == "button" {
				b.AskNothing()
			} else {
				b.Switch(what, true)
			}
			live := what == "key"
			if live {
				b.Speak(Whistle(1250, 0.2, Rate))
			}
			b.Until(passes, func() bool {
				if what == "button" {
					return b.Asks()&ByMessage == 0
				}
				return !b.Busy()
			})
			b.Passes(3)
			check.Equal(t, b.Transmitting(), live || what == "left" || what == "right", "stock keys the transmitter in this mode, too")
			if live { // and there is no gap
				first := slices.IndexFunc(b.Log, func(row Row) bool { return row.Transmitting })
				check.Equal(t, len(b.OnAir()), len(b.Log)-first, "blocks on the air")
				b.Clear()
				b.Passes(20)
				is1250(t, SentIn(b.OnAir())) // that is what one says now
			}
			if what != "button" {
				b.Switch(what, false)
				b.Passes(5)
				check.That(t, !b.Busy() && b.Asks()&ByMessage == 0, "it goes on: %+v", b.Told())
			}
			b.Passes(120) // nor does it come again
			check.That(t, !b.Transmitting() && b.Asks()&ByMessage == 0, "it comes again")
		})
	}
}

// A straight key that rests on its contact, and is then let go.
func TestWhatIsDownAlreadyDoesNotStopIt(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Switch("left", true)
	b.Passes(5)
	b.Ask(SendIt, 0, 0)
	b.Passes(20)
	check.That(t, b.Busy() && b.Transmitting(), "it does not send: %+v", b.Told())
	b.Switch("left", false)
	b.Passes(5)
	check.That(t, b.Busy(), "letting go has stopped it")
	b.Switch("left", true)
	b.Passes(3)
	check.That(t, !b.Busy(), "a touch does not stop it")
}

// Then the message goes out, and after it what one says.
func TestTheMicrophoneKeyWasDownFirst(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Switch("key", true)
	b.Passes(15)
	b.Speak(Whistle(1250, 0.2, 1e6))
	b.Do(SendIt, 0)
	b.IsDone()
	b.Passes(5)
	b.Clear()
	b.Passes(20)
	check.Equal(t, len(b.OnAir()), len(b.Log), "blocks on the air")
	is1250(t, SentIn(b.Log))
}

func TestItRepeatsAfterThePause(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Ask(SendIt, 0, 3)
	var changes []int // passes of 10 ms
	for n, was := 0, false; len(changes) < 3; n++ {
		check.That(t, n < 900, "it changes only at %v", changes)
		if b.Passes(1); b.Transmitting() != was {
			was = !was
			changes = append(changes, n)
		}
	}
	check.Between(t, changes[2]-changes[1], 140, 160, "1.5 s")
	check.Near(t, float64(changes[1]-changes[0]), 100*float64(len(Short()))/Rate, 40)
	b.AskNothing()
	b.Passes(3)
	check.That(t, !b.Transmitting(), "it goes on")
}

func TestOneCanAnswerDuringThePause(t *testing.T) {
	for _, what := range []string{"left", "key", "voice"} {
		check.Each(t, what, func(t *testing.T) {
			b := NewBoothWith(t, RadioView{})
			b.WithVOX(5)
			b.Ask(SendIt, 0, 4)
			b.Passes(10)
			b.Until(2000, func() bool { return !b.Transmitting() })
			b.Passes(30)
			check.That(t, b.Busy(), "it does not wait")
			if what == "voice" {
				b.Speak(Whistle(500, 0.3, 24000))
			} else {
				b.Switch(what, true)
				b.Passes(5)
				b.Switch(what, false)
			}
			b.Passes(20)
			check.That(t, !b.Busy() && b.Transmitting() == (what == "voice"), "transmitting is %v, the answer %+v", b.Transmitting(), b.Told())
			b.Passes(250)
			check.That(t, !b.Transmitting(), "it goes on")
		})
	}
}

// The microphone hears the loudspeaker. With VOX on, that would keep the transmitter on after the message.
func TestVOXDoesNotListenToTheMessage(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.WithVOX(20)
	b.Passes(5)
	b.Speak(Whistle(700, 0.3, 9600)) // it does work
	b.Passes(15)
	check.That(t, b.Transmitting(), "VOX is off")
	b.Until(2000, func() bool { return !b.Transmitting() })
	b.Speak(Whistle(700, 0.3, len(Short())))
	b.Do(SendIt, 0)
	b.Until(2000, func() bool { return !b.Busy() || b.Spoken >= len(Short()) })
	b.Speak(nil)
	b.IsDone()
	b.Passes(3)
	check.That(t, !b.Transmitting(), "it stays on")
}

// Nor does it take the message for an answer in the pause, however short the time is after which VOX lets go.
func TestVOXDoesNotEndTheRepeats(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.WithVOX(1)
	b.Ask(SendIt, 0, 1)
	b.Speak(Whistle(700, 0.3, len(Short())))
	for n := range 2 {
		b.Until(200, b.Transmitting)
		b.Spoken = 0
		b.Until(2000, func() bool { return !b.Transmitting() })
		b.Spoken = len(b.Speech) // the loudspeaker is silent
		check.That(t, b.Busy(), "it ends after %d", n+1)
	}
}

// ---- PTT in the socket on the back ----
//
// It is one wire for both ways: the radio pulls it down itself while it transmits, for an amplifier. Up to V2.0 a message took that for somebody's PTT. It
// stopped after 3 ms, the microphone was on the air instead, and the transmitter stayed on. The second time the message came, and then it stayed on again.

// transmitsUntil goes on to the end of a transmission, and returns how many passes it took.
func transmitsUntil(b *Booth) (passes int) {
	b.T.Helper()
	b.Until(2000, func() bool { passes++; return !b.Transmitting() })
	return passes
}

func TestTheRadioDoesNotTakeItsOwnPTTForSomebodyElses(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Speak(Whistle(1250, 0.2, 1e6)) // in the room, all the time
	check.That(t, !b.KeysAmplifier(), "it keys the amplifier")
	for n := range 3 {
		b.Clear()
		b.Do(SendIt, 0)
		b.Passes(2)
		check.That(t, b.Busy() && b.Transmitting() && b.KeysAmplifier(), "%d: it does not send: %+v", n, b.Told())
		b.IsDone()
		b.Passes(2)
		check.That(t, !b.Transmitting() && b.Asks() == 0 && !b.KeysAmplifier(), "%d: it stays on, %#x asks for it", n, b.Asks())
		side, _ := AudioOf(b.Log)
		check.That(t, UnlikeInShape(side, Short()) < 2, "%d: that is not the message", n)
		check.Near(t, float64(Block*len(b.OnAir())-len(Short()))/Rate, 0, 0.4, "%d: s too long", n)
		b.AskNothing()
		b.Passes(20)
		check.That(t, !b.Transmitting(), "%d: it comes again", n)
	}
}

// On the air nobody can tell. Then it counts, and one is live as long as it is down.
func TestTheSocketCountsAfterTheMessage(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Do(SendIt, 0)
	b.Passes(20)
	b.Switch("socket", true)
	b.Speak(Whistle(1250, 0.2, 1e6))
	b.Passes(20)
	check.That(t, b.Busy(), "it has stopped")
	b.IsDone()
	b.AskNothing()
	b.Passes(25)
	b.Clear()
	b.Passes(20)
	check.Equal(t, len(b.OnAir()), len(b.Log), "blocks on the air")
	is1250(t, SentIn(b.OnAir()))
	b.Switch("socket", false)
	check.That(t, transmitsUntil(b) < 5, "it goes on")
	b.Passes(30)
	check.That(t, !b.Transmitting(), "it comes again")
}

func TestTheSocketEndsTheRepeats(t *testing.T) {
	for _, when := range []string{"on the air", "in the pause"} {
		check.Each(t, when, func(t *testing.T) {
			b := NewBoothWith(t, RadioView{})
			b.Ask(SendIt, 0, 2)
			b.Passes(20)
			if when == "in the pause" {
				transmitsUntil(b)
				b.Passes(15)
			}
			b.Switch("socket", true)
			b.Until(400, func() bool { return !b.Busy() })
			b.Passes(5)
			check.That(t, b.Transmitting() && b.Asks()&ByMessage == 0, "it is not live")
			b.Switch("socket", false)
			b.Passes(5)
			check.That(t, !b.Transmitting(), "it goes on")
			b.Passes(200)
			check.That(t, !b.Transmitting(), "it comes again")
		})
	}
}

// Stock may find it in the same moment in which the message begins, and looks there again only when that is over.
func TestTheSocketAndAMessageAtOnce(t *testing.T) {
	for _, first := range []int{-3, -1, 0, 1, 2} { // passes from the one to the other
		for _, released := range []bool{false, true} { // while the message is on the air
			check.Each(t, []any{first, released}, func(t *testing.T) {
				b := NewBoothWith(t, RadioView{})
				press, send := func() { b.Switch("socket", true) }, func() { b.Ask(SendIt, 0, 0) }
				if first < 0 {
					press, send, first = send, press, -first
				}
				send()
				b.Passes(first)
				press()
				b.Passes(20)
				check.That(t, b.Transmitting(), "it does not transmit")
				if released {
					b.Switch("socket", false)
				}
				b.IsDone()
				b.Passes(25)
				check.Equal(t, b.Transmitting(), !released)
				b.Switch("socket", false)
				b.Passes(25)
				check.That(t, !b.Transmitting() && b.Asks() == 0, "it stays on, %#x asks for it", b.Asks())
			})
		}
	}
}

// From the message to the microphone there is no gap for the amplifier, either, and then it ends with the key, or if nobody can hear of it any more.
func TestTheEndOfLiveSpeechAfterAMessage(t *testing.T) {
	for _, how := range []string{"key", "link"} {
		check.Each(t, how, func(t *testing.T) {
			b := NewBoothWith(t, RadioView{})
			b.Do(SendIt, 0)
			b.Passes(20)
			b.Switch("key", true)
			b.Write(Frame, b.Config) // it comes right after a pass: the message stops before stock has seen the key
			for range 40 {
				b.Passes(1)
				check.That(t, b.Transmitting() && b.KeysAmplifier(), "there is a gap")
			}
			check.That(t, !b.Busy(), "the message goes on")
			b.AskNothing()
			b.Passes(3)
			if how == "key" {
				b.Switch("key", false)
			} else {
				b.Switch("link", true)
			}
			for range 5 {
				b.Passes(1) // after each the main unit hears about the link
			}
			check.That(t, !b.Transmitting() && !b.KeysAmplifier(), "it stays on, %#x asks for it", b.Asks())
		})
	}
}

func TestOnlyInTheVoiceModes(t *testing.T) {
	for _, mode := range []int{CW, CWR, LData, UData} {
		check.Each(t, mode, func(t *testing.T) {
			b := NewBoothWith(t, RadioView{})
			b.Config[AtMode] = byte(mode)
			b.Passes(3)
			b.Ask(SendIt, 0, 0)
			b.Passes(20)
			check.That(t, !b.Transmitting() && !b.Busy() && b.Asks()&ByMessage == 0, "it sends: %+v", b.Told())
		})
	}
}

// ---- recording ----

func TestNothingIsSentAndNothingHeardWhileRecording(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Stations = Hear(0.01, -1000)
	b.Passes(5)
	audible := func() bool { return Peak(b.Last(1)[0].Audio) > 1e-4 }
	check.That(t, audible(), "the station is not there")
	b.Do(RecordIt, 0)
	b.Clear()
	b.Speak(Short())
	loud := 0
	for range 75 {
		b.Passes(1)
		loud = max(loud, b.Told().Level)
	}
	check.Between(t, loud, 10, 13, "it peaks at -12 dB")
	told := b.Told()
	check.That(t, told.State == IsRecording && told.Busy && told.Tenths > 3 && told.Tenths < 6, "the answer is %+v", told)
	side, audio := AudioOf(b.Log)
	check.That(t, Silent(side) && Silent(audio) && len(b.OnAir()) == 0, "something is heard or sent")
	b.Ask(StopIt, 0, 0)
	b.Passes(4)
	check.Equal(t, b.Told().State, IsNotSaved)
	b.AskNothing()
	b.Passes(4)
	check.That(t, audible() && b.Asks()&ByMessage == 0, "the station does not come back")
	b.Do(LookAt, 0)
	told = b.Told()
	check.Equal(t, []int{told.State, told.Tenths}, []int{IsEmpty, 0}, "without SAVE it is gone")
}

// Out of the loudspeaker, through the volume control, like a station. Before and after it is saved.
func TestListeningToIt(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Record(Short(), 0)
	var loud []float64
	for _, action := range []int{HearIt, SaveIt, HearIt} {
		b.Clear()
		b.Do(action, 0)
		check.Equal(t, b.Told().State, map[int]int{HearIt: IsPlaying, SaveIt: IsWriting}[action])
		check.That(t, b.Busy(), "it does nothing")
		b.IsDone()
		check.Equal(t, len(b.OnAir()), 0, "blocks on the air")
		if _, audio := AudioOf(b.Log); action == HearIt {
			check.That(t, UnlikeInShape(audio, Short()) < 2, "it differs by %g dB", UnlikeInShape(audio, Short()))
			loud = append(loud, Peak(audio))
		}
	}
	check.That(t, loud[0] == loud[1] && loud[0] > 1e-3, "it is as loud as %v", loud)
	b.Ask(HearIt, 0, 0)
	b.Passes(20)
	check.Equal(t, b.Told().State, IsPlaying)
	b.Do(StopIt, 0)
	check.Equal(t, b.Told().State, IsSaved)
}

// loudness is in dB, weighted like the ear (A), of the louder half of the 50 ms pieces.
func loudness(x []float64) float64 {
	middle, size := Mean(x), 1
	for size < len(x) {
		size *= 2
	}
	z := make([]complex128, size)
	for n, v := range x {
		z[n] = complex(v-middle, 0)
	}
	z = FFT(z)
	for n := range z {
		f := math.Pow(HzOf(n, size), 2) + 1e-9
		ear := 12194 * 12194 * f * f / ((f + 20.6*20.6) * math.Sqrt((f+107.7*107.7)*(f+737.9*737.9)) * (f + 12194*12194))
		z[n] *= complex(ear/float64(size), 0)
	}
	z = FFT(z) // the same as the other way round, but backwards in time
	y := make([]float64, len(x))
	for n := range y {
		y[n] = real(z[(size-n)%size])
	}
	var pieces []float64
	for part := range slices.Chunk(y[:len(y)/2400*2400], 2400) {
		pieces = append(pieces, Mono(part))
	}
	slices.Sort(pieces)
	return PowerDB(Mean(pieces[len(pieces)/2:]))
}

// The same words, received. Short has 0.3 of full scale at its loudest, and 0.14 is enough for full power.
func TestPlayIsAsLoudAsAStationOrAsMuchQuieterAsTheTransmitter(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	words, start := Voice(2, Pause{0.8, 1.1}), b.At+4800
	b.Band = func(n int) complex128 {
		if n -= start; n < 0 || n >= len(words) {
			return 0
		}
		return complex(real(words[n]), -imag(words[n])) * 1e-3
	}
	b.Passes(210)
	_, audio := AudioOf(b.Log)
	station := loudness(audio[12000:])
	for _, c := range [][2]float64{{3, 0}, {1, 0}, {0.25, 5.4}, {0.05, 19.4}} {
		check.Each(t, c, func(t *testing.T) {
			b := NewBooth(t, RadioView{})
			b.Record(Loud(Short(), c[0]), 0)
			b.Clear()
			b.Do(HearIt, 0)
			b.IsDone()
			_, audio := AudioOf(b.Log)
			check.Near(t, loudness(audio), station-c[1], 1.5)
		})
	}
}

func TestARecordingEndsByItselfWhenItIsFull(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Ask(RecordIt, 0, 0)
	b.Passes(40)
	at := b.Word(VoiceAt)
	check.That(t, at > 0 && at < 8000 && b.Told().Tenths == at/800, "%d samples, and the answer is %+v", at, b.Told())
	b.Put(VoiceAt, 15*8000-400) // nearly
	b.Speak(Whistle(600, 0.2, 24000))
	b.Passes(8)
	told := b.Told()
	check.Equal(t, told, Answer{State: IsNotSaved, Tenths: 150, Level: told.Level})
	check.Near(t, float64(b.Word(VoiceLoud)), 0.2*32768, 300)
	b.Do(SaveIt, 0)
	b.IsDone()
	told = b.Told()
	check.Equal(t, []int{told.State, told.Tenths, b.Cells.Words}, []int{IsSaved, 150, 15000 + 5})
}

// REC clicks, and that shall not be in it. With PTT somebody speaks already.
func TestWithTheMicrophoneKeyItStartsAtOnce(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	for _, c := range [][3]float64{{RecordIt, 0.28, 0.33}, {TalkIt, 0.04, 0.09}} {
		b.Ask(int(c[0]), 0, 0)
		b.Passes(80)
		check.Equal(t, b.Told().State, IsRecording)
		check.Between(t, 0.8-float64(b.Word(VoiceAt))/8000, c[1], c[2])
		b.Do(StopIt, 0)
	}
}

// One hears them being pressed, right at the start and right before the end. They would be louder than the voice.
func TestTheKeysAreNotInIt(t *testing.T) {
	t.Parallel()
	b, r, click := NewBooth(t, RadioView{}), emu.Rand(1), make([]float64, 960)
	for n := range click {
		click[n] = 0.3 * r.NormFloat64()
	}
	for range 2 { // the second time after the clicks of the first
		b.Do(RecordIt, 0)
		b.Speak(slices.Concat(make([]float64, 960), click, make([]float64, 9600), Whistle(600, 0.02, 24000), click, click))
		b.Passes(24 + 50 + 4)
		b.Do(StopIt, 0)
		check.That(t, b.Told().State == IsNotSaved && b.Told().Tenths >= 3 && b.Told().Tenths <= 4, "the answer is %+v", b.Told())
		check.Near(t, float64(b.Word(VoiceLoud)), 0.02*32768, 40)
	}
	b.Clear()
	b.Do(HearIt, 0)
	b.IsDone()
	_, heard := AudioOf(b.Log)
	middle := heard[len(heard)/2-2400:][:4800]
	check.That(t, Peak(heard) < 1.5*Peak(middle), "%g, and in the middle %g", Peak(heard), Peak(middle))
}

// It starts when the transmitter is on and stock lets the sound through, softly, and ends softly.
func TestAllOfItGoesOutAndWithoutClicks(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Live(Short()[:24000])
	b.Speak(Whistle(1000, 0.1, 1e6))
	b.Ask(RecordIt, 0, 0)
	b.Passes(80)
	b.Do(StopIt, 0)
	long := float64(b.Word(VoiceLength)) / 8000
	b.Do(SaveIt, 0)
	b.IsDone()
	z := Abs(b.SendAll(0))
	check.That(t, Most(z[len(z)-1440:]) < 1e-4 && Most(z[len(z)-4800:]) > 1e-4, "there is no time for what is still on its way through the filters")
	level := Smooth(z, Even(48))
	loud := Median(slices.DeleteFunc(slices.Clone(level), func(v float64) bool { return v <= Most(level)/2 }))
	level = Loud(level, 1/loud)
	on, off := from(level, 0.5), len(level)-1-from(backwards(level), 0.5)
	check.Near(t, float64(off-on)/Rate, long-0.02, 0.01)
	for _, edge := range [][]float64{level[on-1500 : on+1500], backwards(level[off-1500 : off+1500])} {
		check.Between(t, float64(from(edge, 0.9)-from(edge, 0.1))/Rate, 0.01, 0.03)
	}
}

// Not before the message, not in the moment after it until the transmitter is off, and not after it was stopped.
func TestTheLiveMicrophoneIsNeverOnTheAir(t *testing.T) {
	for _, how := range []string{"ends", "button", "band"} {
		check.Each(t, how, func(t *testing.T) {
			b := NewBoothWith(t, RadioView{})
			b.Write(Sectors+20, make([]byte, 1<<15)) // its first 8 s: silence
			b.Speak(Whistle(1000, 0.3, 1e6))
			b.Clear()
			b.Ask(SendIt, 0, 0)
			b.Passes(20)
			check.That(t, b.Transmitting(), "it does not send")
			switch how {
			case "button":
				b.AskNothing()
			case "band":
				b.Switch("band", true)
			}
			b.Until(2000, func() bool { return !b.Transmitting() })
			b.Passes(3)
			check.That(t, Most(Abs(SentIn(b.OnAir()))) < 1e-5, "%g is sent", Most(Abs(SentIn(b.OnAir()))))
		})
	}
}

// In steps of 3 dB from -45, whatever DC the converter adds.
func TestTheMeterOfTheMicrophone(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Do(LookAt, 0)
	for _, loud := range []float64{0, 0.01, 0.1, 0.8} {
		b.Speak(Map(Whistle(800, loud, 24000), func(v float64) float64 { return v + 0.1 }))
		b.Passes(40)
		want, near := 0., 0.
		if loud > 0 {
			want, near = math.Floor((DB(loud)+45.2)/3)+1, 1
		}
		check.Near(t, float64(b.Told().Level), want, near, "for %g", loud)
	}
}

func TestTheExtraRAMHasItsClock(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Put(ExtraClock, 0x12) // as after power-on, if something had switched it off
	b.Put(VoiceState, 0)
	b.Passes(1)
	check.Equal(t, []int{b.Word(ExtraClock), b.Word(VoiceState)}, []int{0x100012, 0x564F4943})
}

func TestTooShortIsNothing(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Ask(RecordIt, 0, 0)
	b.Passes(45)
	b.Do(StopIt, 0) // the key's noise at the end is cut off, too
	check.Equal(t, []int{b.Told().State, b.Told().Tenths}, []int{IsEmpty, 0})
}

// ---- the flash ----

func erased(sectors int) []byte { return slices.Repeat([]byte{0xFF}, sectors*SectorSize) }

func TestEveryMessageHasItsOwnPlace(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	for _, n := range []int{2, 0, 3, 1} {
		before := b.Read(Sectors, 4*SectorSize)
		b.Keep(Whistle(float64(500+300*n), 0.2, 24000), n)
		after := b.Read(Sectors, 4*SectorSize)
		check.That(t, slices.Equal(before[:n*SectorSize], after[:n*SectorSize]) && slices.Equal(before[(n+1)*SectorSize:], after[(n+1)*SectorSize:]),
			"message %d has changed another one", n+1)
	}
	check.Equal(t, len(b.Cells.Erased), 0)
	b.Keep(Whistle(2500, 0.2, 24000), 2) // a new one instead of the old one
	check.Equal(t, b.Cells.Erased, []int{10})
	for n, hz := range []float64{500, 800, 2500, 1400} {
		z := b.SendAll(n)
		z = z[9600 : len(z)-9600]
		check.Near(t, math.Abs(SpectrumOf(z, Hann(len(z))).Top()), hz, 10, "message %d", n+1)
	}
	b.Do(DeleteIt, 1)
	check.Equal(t, b.Told().State, IsWriting)
	b.IsDone()
	check.Equal(t, []int{b.Told().State, b.Told().Tenths}, []int{IsEmpty, 0})
	check.That(t, slices.Equal(b.Read(Sectors+SectorSize, SectorSize), erased(1)), "it is still there")
	check.Equal(t, b.Cells.Erased, []int{10, 9})
	b.Do(LookAt, 3)
	check.Equal(t, b.Told().State, IsSaved)
	b.Ask(SendIt, 1, 0)
	b.Passes(10)
	check.That(t, b.Told().State == IsEmpty && !b.Busy() && !b.Transmitting(), "it sends nothing: %+v", b.Told())
}

// The page can be closed right after SAVE, or the head can ask for something else. Up to 2.1 the message was never written then.
func TestItIsSavedEvenIfThePageIsClosedAtOnce(t *testing.T) {
	t.Parallel()
	for _, closed := range []bool{true, false} {
		b := NewBooth(t, RadioView{})
		b.Record(Short(), 2)
		b.Ask(SaveIt, 2, 0)
		b.Passes(1)
		if closed {
			b.AskNothing()
		} else {
			b.Ask(LookAt, 1, 0)
		}
		b.Passes(40)
		b.Do(LookAt, 2)
		check.Equal(t, b.Told().State, IsSaved, "closed:", closed)
	}
}

func TestDeleteDropsANewRecordingFirst(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	before := b.Read(Sectors, SectorSize)
	b.Record(Whistle(500, 0.2, 24000), 0)
	b.Ask(DeleteIt, 0, 0)
	b.Passes(5)
	check.That(t, b.Told().State == IsSaved && b.Told().Tenths > 15, "the answer is %+v", b.Told())
	check.That(t, slices.Equal(b.Read(Sectors, SectorSize), before) && len(b.Cells.Erased) == 0, "the old one has changed")
}

func TestSomethingElseInThatPlaceStays(t *testing.T) {
	t.Parallel()
	b, r, other := NewBooth(t, RadioView{}), emu.Rand(3), make([]byte, SectorSize)
	for n := range other {
		other[n] = byte(r.IntN(256))
	}
	for _, spot := range []int{0, SectorSize - 4} { // anything counts, wherever it is
		b.Write(Sectors, erased(1))
		b.Write(Sectors+spot, other[:4])
		b.Ask(LookAt, 0, 0)
		b.Passes(5)
		check.Equal(t, b.Told().State, IsInUse)
	}
	b.Write(Sectors, other)
	check.Equal(t, b.Keep(Whistle(500, 0.2, 24000), 0).State, HasFailed)
	check.That(t, slices.Equal(b.Read(Sectors, SectorSize), other) && len(b.Cells.Erased) == 0 && b.Cells.Words == 0, "it has changed")
	b.Ask(SendIt, 0, 0)
	b.Passes(10)
	check.That(t, !b.Transmitting() && b.Told().State == IsInUse, "the answer is %+v", b.Told())
	b.Do(DeleteIt, 0)
	b.IsDone()
	check.Equal(t, b.Told().State, IsEmpty)
	check.Equal(t, b.Cells.Erased, []int{8})
}

// With 1 MB and the option for two banks, sector 8 is a small one somewhere else.
func TestOnlyOnAChipWhoseSectorsAreAsExpected(t *testing.T) {
	for _, c := range []struct {
		kb, options int
		works       bool
	}{{1024, 0x0FFFAAED, true}, {2048, 0x0FFFAAED, true}, {2048, 0x4FFFAAED, true}, {512, 0x0FFFAAED, false}, {1024, 0x4FFFAAED, false}} {
		check.Each(t, fmt.Sprintf("%d KB %#x", c.kb, c.options), func(t *testing.T) {
			b := NewBooth(t, RadioView{})
			b.PutHalf(ChipSize, 0, c.kb)
			b.Put(FlashOption, c.options)
			state := b.Keep(Whistle(500, 0.2, 24000), 0).State
			check.Equal(t, state, map[bool]int{true: IsSaved, false: HasFailed}[c.works])
			check.That(t, (b.Cells.Words > 0) == c.works && b.Cells.Locked, "%d words, locked: %v", b.Cells.Words, b.Cells.Locked)
		})
	}
}

func TestAWornOutCellIsNoticed(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Cells.Fails = 300
	check.Equal(t, b.Keep(Whistle(500, 0.2, 24000), 0).State, HasFailed)
	check.That(t, b.Cells.Locked, "the flash is not locked")
	b.Do(HearIt, 0)
	check.Equal(t, b.Told().State, IsPlaying, "it is still there, in RAM")
	b.Do(StopIt, 0)
	b.AskNothing()
	b.Passes(3)
	b.Do(LookAt, 0)
	check.Equal(t, b.Told().State, IsEmpty, "half a message is none")
}

// Cells looks at each word and each erase: this program is in RAM then, the interrupts are off, and so is the data cache. Here is that it ends well.
func TestAfterWritingAllIsAsBefore(t *testing.T) {
	t.Parallel()
	const access = 0x40023C00
	b := NewBooth(t, RadioView{})
	for range 2 { // the second time with an erase
		check.Equal(t, b.Keep(Short(), 0).State, IsSaved)
		check.Equal(t, []int{b.Reg(emu.PRIMASK), b.Word(access) & 0x1F00}, []int{0, 0x700}, "interrupts, caches")
		check.That(t, b.Cells.Locked, "the flash is open")
	}
	check.Equal(t, b.Cells.Erased, []int{8})
}

// It cannot stay busy, but the same processor has done that in other radios, and then nothing else can run. Up to the first V2.2 it waited for ever.
func TestAFlashThatStaysBusy(t *testing.T) {
	t.Parallel()
	b, starts := NewBooth(t, RadioView{}), 0
	b.OnReset(func() { starts++ })
	b.Record(Short(), 0)
	b.Cells.Hangs = true
	b.Ask(SaveIt, 0, 0)
	b.Until(60, func() bool { return starts > 0 })
	check.Equal(t, []int{starts, b.Word(VoiceState)}, []int{1, 0}, "and then it knows nothing of a message that it writes")
}

// The converter goes on playing the last two blocks for the second or two that an erase takes. And the head knows by then.
func TestTheLoudspeakerIsSilentWhileTheProcessorWaits(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Stations = Hear(0.01, -1000)
	b.Passes(5)
	told, seen := 0, 0
	b.OnWrite(0x40023C10, 0x40023C13, func(_, _, value int) {
		if value&(1<<16) != 0 {
			seen++
			check.That(t, slices.Equal(b.Read(0x20001AA8, 0x200), make([]byte, 0x200)), "the converter has something to play")
			check.That(t, told >= 12 && !b.Transmitting(), "the head has only %d frames about it", told)
		}
	})
	b.Ask(DeleteIt, 0, 0)
	b.Passes(2)
	for n := 0; n < 40 && seen == 0; n++ {
		if b.Passes(1); b.Told().State == IsWriting {
			told++
		}
	}
	check.Equal(t, seen, 1)
}

// ---- everything else stays as it is ----

func TestWithoutAMessageNothingChanges(t *testing.T) {
	for _, mode := range []int{USB, CW, AM} {
		check.Each(t, mode, func(t *testing.T) {
			run := func(patches Patches) ([]Row, int) {
				b := NewBooth(t, RadioView{Mode: mode, Patches: patches})
				b.Stations = Hear(0.02, -1000)
				b.Passes(10)
				b.Speak(Short())
				what := map[bool]string{true: "left", false: "key"}[mode == CW]
				b.Switch(what, true)
				b.Passes(30)
				b.Switch(what, false)
				b.Passes(20)
				return b.Log, b.Word(KeyReply)
			}
			ours, reply := run(refit)
			before, reply0 := run(Without("voice-main", "comm-main"))
			check.That(t, len(SentIn(ours)) > 10000 && slices.ContainsFunc(ours, func(row Row) bool { return row.Transmitting }), "nothing is sent")
			check.Equal(t, len(ours), len(before))
			for n := range ours {
				check.Equal(t, ours[n], before[n], "block %d", n)
			}
			check.Equal(t, reply, reply0)
		})
	}
}

func TestAfterThePageTheReceiverSoundsAsBefore(t *testing.T) {
	t.Parallel()
	b := NewBooth(t, RadioView{})
	b.Stations = Hear(0.02, -1000)
	b.Record(Whistle(500, 0.2, 24000), 0)
	b.AskNothing()
	b.Passes(5)
	check.That(t, b.Byte(VoiceState+4) == 0 && b.Word(KeyReply)&VoiceAnswer == 0, "it still answers")
	memory := func() []byte { return slices.Concat(b.Read(Extra, 0x100), b.Read(VoiceState, 0x100)) }
	before := memory()
	b.Passes(5)
	check.Equal(t, memory(), before, "it still does something")
}

func TestLostFramesDoNoHarm(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Ask(SendIt, 0, 0)
	b.Passes(40) // the same command arrives again and again: it is sent once
	check.That(t, b.Transmitting(), "it does not send")
	b.IsDone()
	b.Passes(30)
	check.That(t, !b.Transmitting() && !b.Busy(), "it comes again")
}
