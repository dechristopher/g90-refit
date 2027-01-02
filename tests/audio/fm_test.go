package audio

import (
	"math"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// What one hears in FM. The receiver is tuned 100 Hz beside the dial.

// What the head sends for the filter in FM: twice what is to each side, and from 50 Hz on. The bench takes a 0 for no choice.
const fmWidth = 9000

func fmReceiver(t *testing.T, p Patches, width, code int) *Radio {
	t.Helper()
	r := Receiver(t, RadioView{Mode: FM, Low: 1, High: 90, Patches: p})
	r.Config[AtHigh], r.Config[AtLow] = byte(width/50-1), 0
	if code != 0 {
		r.Config.AskFM(code)
	}
	r.Passes(5)
	return r
}

// hz is one tone in a transmission: its frequency, and how far it turns the carrier.
type hz struct{ pitch, deviation float64 }

func fmStation(seconds float64, tones ...hz) []complex128 {
	turn := make([]float64, samples(seconds))
	for n := range turn {
		for _, t := range tones {
			turn[n] += t.deviation * math.Sin(2*math.Pi*t.pitch*float64(n)/Rate)
		}
	}
	return Modulate(1e-4, 100, turn)
}

// hearFM is what comes out of the speaker. code: what the head asks for, or 0.
func hearFM(t *testing.T, p Patches, code int, z []complex128) []float64 {
	t.Helper()
	return last(listen(fmReceiver(t, p, fmWidth, code), float64(len(z))/Rate, z), 0.4)
}

// In stock the same voice gets louder by 30 dB when the filter gets narrower.
func TestTheWidthOfTheFilterDoesNotChangeTheVolume(t *testing.T) {
	t.Parallel()
	z := fmStation(0.6, hz{700, 1500})
	heard := func(p Patches, width int) float64 {
		return tone(last(listen(fmReceiver(t, p, width, 0), 0.6, z), 0.3), 700)
	}
	usual := heard("", fmWidth)
	for _, width := range []int{3000, 4500, 6000, 7500} {
		check.Near(t, heard("", width), usual, 1.5, "%d Hz", width)
	}
	check.That(t, heard(Without("fm-main"), 4500)-heard(Without("fm-main"), fmWidth) > 24, "stock does not do that")
}

func TestFMIsNearlyAsLoudAsSSB(t *testing.T) {
	t.Parallel()
	z := fmStation(0.8, hz{1000, 2500})
	stock, ours := hearFM(t, Without("fm-main"), 0, z), hearFM(t, "", 0, z)
	ssb := Receiver(t, RadioView{Mode: USB, Low: 6, High: 54})
	voice := db(last(listen(ssb, 0.8, nil, Station{Level: 1e-4, Hz: 1000}), 0.4))
	check.Between(t, db(ours)-voice, -9, -3, "dB more than in USB")
	check.Between(t, db(stock)-voice, -23, -17, "dB more than in USB, in stock")
}

// Only the level is another one. What is left is the last bit of stock's, which is that quiet.
func TestItSoundsAsInStock(t *testing.T) {
	t.Parallel()
	z := fmStation(0.8, hz{400, 1200}, hz{1000, 1000}, hz{2200, 700})
	stock, ours := hearFM(t, Without("fm-main"), 0, z), hearFM(t, "", 0, z)
	check.That(t, Farthest(Loud(stock, Peak(ours)/Peak(stock)), ours) < 3e-3*Peak(ours), "it is not the same")
}

func TestTheRepeatersToneIsNotHeard(t *testing.T) {
	t.Parallel()
	z := fmStation(1, hz{100, 600}, hz{400, 1000}, hz{1000, 1500}, hz{2000, 1000})
	plain, clean := hearFM(t, "", 0, z), hearFM(t, "", 13, z)
	check.That(t, tone(clean, 100) < tone(plain, 100)-35, "the tone: only %.0f dB less", tone(plain, 100)-tone(clean, 100))
	check.Near(t, tone(clean, 400), tone(plain, 400), 1, "400 Hz")
	for _, pitch := range []float64{1000, 2000} {
		check.Near(t, tone(clean, pitch), tone(plain, pitch), 0.1, "%.0f Hz", pitch)
	}
	high := fmStation(1, hz{203.5, 600}, hz{1000, 1500})
	check.That(t, tone(hearFM(t, "", 41, high), 203.5) < tone(hearFM(t, "", 0, high), 203.5)-12, "a high tone is still there")
}

// An older head has the number of the memory channel in that byte.
func TestAMemoryChannelIsNoTone(t *testing.T) {
	t.Parallel()
	z := fmStation(0.8, hz{100, 600}, hz{1000, 1500})
	r := fmReceiver(t, "", fmWidth, 0)
	r.Config[AtFM] = 13
	check.That(t, same(last(listen(r, 0.8, z), 0.4), hearFM(t, "", 0, z)), "it is not the same")
}

func TestTheOtherModesDoNotHearOfIt(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{USB, CW, AM} {
		v := RadioView{Mode: mode, Low: 6, High: 54}
		z := speech(0.6, 1, 140, 1e-4)
		want := listen(Receiver(t, v.With(Without("fm-main"))), 0.6, z)
		r := Receiver(t, v)
		r.Config.AskFM(WideFM | 13)
		check.That(t, same(listen(r, 0.6, z), want), "mode %d: it is not the same", mode)
	}
}
