// Package pictures makes the pictures in docs/images and the films in web/films. They are what the firmware itself draws, on the simulated radio of
// the tests, with a band that has been made up. The command cmd/docs writes them.
package pictures

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// band has stations in CW, each keyed at its own speed, some in SSB, and noise as the main unit sends it: at 8 of 36, 1 % of it above 12.
type band struct {
	random *rand.Rand
	tick   float64
}

const (
	dial    = 14_061_500 // where the radio is, in the middle of it
	other   = 7_030_000  // VFO B, so that the two are not the same in a picture
	loudest = 36
)

var inCW = []struct{ hz, top, speed float64 }{{-7300, 17, 1.1}, {-5200, 13, .7}, {-3400, 29, 1}, {-2150, 14, .9}, {-1100, 21, .8}, {-420, 16, 1.3},
	{250, 13, .6}, {700, 25, .9}, {1350, 18, 1.2}, {2300, 13, .6}, {3600, 20, 1.1}, {5300, 33, .75}, {6800, 15, 1}}

var inSSB = []struct{ hz, top float64 }{{-17500, 24}, {13500, 27}, {19800, 20}}

func newBand() *band { return &band{random: emu.Rand(4)} }

// levels are the next frame. middle: Hz from where the radio is.
func (b *band) levels(span, middle int) []int {
	b.tick++
	step := float64(span) / float64(emu.WIDTH)
	hz := func(x int) float64 { return float64(x-emu.WIDTH/2)*step + float64(middle) }
	level := make([]float64, emu.WIDTH)
	for x := range level {
		level[x] = min(max(8+1.6*b.random.NormFloat64(), 3), 13)
	}
	for _, s := range inCW {
		if math.Sin((b.tick+s.hz)*.9*s.speed)+.5*math.Sin(b.tick*.23*s.speed+s.hz) > -.35 { // the key is down
			for x := range level {
				level[x] = max(level[x], s.top-9*math.Pow(math.Abs(hz(x)-s.hz)/max(step, 45), 1.6))
			}
		}
	}
	for _, s := range inSSB {
		loud := min(1, .5+max(0, math.Sin(b.tick*.31+s.hz)+.6))
		for x := range level {
			if at := hz(x) - s.hz; at > 200 && at < 2800 {
				level[x] = max(level[x], (s.top-6*math.Abs(at-900)/2000-9*b.random.Float64())*loud)
			}
		}
	}
	return Map(level, func(v float64) int { return int(math.Round(min(max(v, 0), loudest))) })
}

// loudness of somebody who talks, from 0 up to 1.6.
func loudness(tick int) float64 {
	return math.Abs(math.Sin(float64(tick)*.7) + .6*math.Sin(float64(tick)*1.9))
}

// inFM is another band: there is one station, which is as wide as its voice is loud.
func (b *band) inFM(span int, loud float64) []int {
	out := make([]int, emu.WIDTH)
	for x := range out {
		hz := math.Abs(float64(x-emu.WIDTH/2) * float64(span) / float64(emu.WIDTH))
		level := min(max(8+1.6*b.random.NormFloat64(), 3), 13)
		level = max(level, 27-5*math.Pow(hz/(900+2200*loud), 2)-3*b.random.Float64())
		out[x] = int(math.Round(level))
	}
	return out
}

// KF1BER activates a park, and K4SWL answers. \x02 is the prosign BK.
var contact = []over{{"CQ POTA DE KF1BER KF1BER K", true}, {" K4SWL", false}, {" K4SWL GM UR 599 599 \x02", true}, {" \x02 TU UR 579 579 NC NC \x02", false},
	{" \x02 TU 73 E E", true}, {" E E", false}}

// answer is the other way round: K4SWL activates, and KF1BER hunts.
var answer = []over{{"CQ POTA DE K4SWL", false}, {" KF1BER", true}, {" KF1BER TU ES GM UR 599 599 \x02", false}, {" \x02 RR TU ES GM TOM UR 599 599 MA \x02", true},
	{" \x02 R TU MA 73 DE K4SWL EE", false}, {" EE", true}}

// over is what somebody sends at a time.
type over struct {
	text string
	own  bool // this radio sends it
}

// lettersOf the contact, up to this part.
func lettersOf(parts int) (n int) {
	for _, part := range contact[:parts] {
		n += len(part.text)
	}
	return n
}

// carrier is what the main unit has for the scope while it sends: nothing else.
func carrier(on bool) []int {
	level := make([]int, emu.WIDTH)
	if on {
		level[emu.WIDTH/2] = loudest
	}
	return level
}

// radio is one with this band in front of it.
type radio struct {
	*Focus
	band *band
	span int
}

func newRadio(t testing.TB, v FocusView) radio {
	t.Helper()
	r := radio{Focus: NewFocus(t, v), band: newBand()}
	r.Put(otherVFO, other)
	r.paint()
	return r
}

func (r *radio) setSpan(hz int) {
	for n, span := range SpanTable() {
		if span == hz {
			r.span = hz
			r.PutByte(Settings+0x58, Codes()[n])
			return
		}
	}
	r.T.Fatalf("there is no span of %d Hz", hz)
}

func (r *radio) palette(n int) { r.PutByte(ColorsAt, n) }

// contrast is 0 for that of stock, up to 2.
func (r *radio) contrast(n int) { r.PutByte(Newer+4, r.Byte(Newer+4)&15|(n|(2-n)<<2)<<4) }

// paint draws all of the screen again.
func (r *radio) paint() { r.Put(Redraw, 0x3FFF); r.Call(usualScreen) }

const (
	usualScreen = 0x0800BCC0
	otherVFO    = Settings + 16 + AtFreq
)

// receive takes some frames of the band.
func (r *radio) receive(frames int) {
	r.TX, r.Power, r.SWR = false, -1, -1
	r.Signal = 256 - 73 // dBm
	for range frames {
		r.Levels = r.band.levels(r.span, 0)
		r.Frame()
	}
}

// contact is so many letters of it, with some frames for each one. seen: after every frame.
func (r *radio) contact(letters, each int, seen func()) { r.talk(contact, letters, each, seen) }

// talk is the same with any text. All of it, if letters is -1.
func (r *radio) talk(parts []over, letters, each int, seen func()) {
	for _, part := range parts {
		for _, letter := range strings.Split(part.text, "") {
			if letters == 0 {
				return
			}
			letters--
			if !part.own {
				r.TX, r.Power, r.SWR = false, -1, -1
				r.Levels = r.band.levels(r.span, 0)
				r.Hear(letter)
				seen()
				for range each - 1 {
					r.receive(1)
					seen()
				}
				continue
			}
			r.TX, r.Power, r.SWR = true, 100, 2
			r.Levels = carrier(letters%4 != 3)
			r.HearOwn(letter)
			seen()
			for range each - 1 {
				r.Levels = carrier(letters%3 != 0)
				r.Frame()
				seen()
			}
		}
	}
}

// antennaWithTraps is for all bands: which part of it counts depends on the frequency.
func antennaWithTraps(hz float64) complex128 {
	for _, part := range []struct{ below, resonant, quality, ohms float64 }{{2.5, 3.3, 9, 62}, {4.5, 3.62, 9, 62}, {6, 4.6, 6, 62}, {8.5, 7.12, 9, 62},
		{12, 9.2, 8, 62}, {16, 14.18, 9, 62}, {19.5, 16.8, 9, 62}, {23, 21.3, 9, 80}, {26.5, 24.2, 9, 62}} {
		if hz < part.below*1e6 {
			return NewDipole(part.resonant*1e6, DipoleView{Quality: part.quality, Ohms: part.ohms})(hz)
		}
	}
	return NewDipole(27.4e6, DipoleView{Quality: 9, Ohms: 62})(hz)
}
