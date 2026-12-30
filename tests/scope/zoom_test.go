// Package scope tests the picture of the spectrum: zoom, RIT and XIT, and what the head draws of it.
package scope

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

func name(v ...any) string { return fmt.Sprint(v...) }

func TestSpansAreAnEvenScale(t *testing.T) {
	t.Parallel()
	table := SpanTable()
	check.Equal(t, len(table), 16)
	check.Equal(t, []int{table[0], table[15]}, []int{48000, 1600})
	check.That(t, slices.Max(Codes()) < 64, "a code has more than 6 bits: %v", Codes())
	for n := range table[1:] {
		check.Between(t, float64(table[n+1])/float64(table[n]), 0.78, 0.84)
	}
}

func TestZoomOffIsIdenticalToStock(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{SSB, CW, CWR} {
		check.Each(t, mode, func(t *testing.T) {
			signals := []Signal{Tone(700, 1e-2), Tone(-9000, 1e-3), Noise(1e-4)}
			stock := NewScope(t, View{Mode: mode, Ave: 3}, "main").Show(signals...)
			check.That(t, slices.Max(stock) > 0, "stock shows nothing")
			for _, code := range []int{0, 1, 39, 40, 56, 0xFFFFFFFF} { // an older version's spans, or nonsense from flash, also mean stock
				check.Equal(t, NewScope(t, View{Code: code, Mode: mode, Ave: 3}).Show(signals...), stock, code)
			}
		})
	}
}

// A station on the dial is on pixel 80, the middle line of the grid, and the others so many pixels beside it as they are Hz away.
func TestTonesLandWhereTheyShould(t *testing.T) {
	t.Parallel()
	for _, v := range []View{{Mode: SSB}, {Mode: CW}, {Mode: CWR}, {Mode: CW, Pitch: 400}, {Mode: CWR, Pitch: 1200}, {Mode: AM}} {
		for _, v.Code = range Codes()[1:] {
			check.Each(t, v, func(t *testing.T) {
				offset := StationAt(v.Mode, max(v.Pitch, 700*b2i(v.Pitch == 0)))
				for _, px := range []int{-60, 0, 45} {
					hz := float64(offset) + float64(px*Span(v.Code))/160
					check.Equal(t, ArgMax(NewScope(t, v).Show(Tone(hz, 1e-2))), 80+px)
				}
			})
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestTwoCWSignals50HzApart(t *testing.T) {
	t.Parallel()
	pair := []Signal{Tone(700, 1e-2), Tone(750, 1e-2)}
	above := func(v int) bool { return v > 30 }
	check.Between(t, Count(NewScope(t, View{Mode: CW}).Show(pair...), above), 1, 4, "stock: one blob")
	p := NewScope(t, View{Code: 55, Mode: CW}).Show(pair...) // 10 Hz per pixel
	const a, b = 80, 85
	dip := min(slices.Max(p[a-1:a+2]), slices.Max(p[b-1:b+2])) - slices.Min(p[a+2:b-1])
	check.That(t, dip >= 5, "%v", p[76:92])
}

func TestStrongSignalsOutsideTheViewDoNotFoldIn(t *testing.T) {
	t.Parallel()
	loudest := func(m *Scope, code int) (most float64) {
		for n, level := range m.Bins() {
			hz := float64((n+512)%1024-512) * 48000 / float64(m.Rate(Received)) / 1024
			if math.Abs(hz) <= float64(Span(code))/2 {
				most = max(most, level)
			}
		}
		return most
	}
	for code, rate := range map[int]int{45: 2, 48: 4, 55: 8} {
		check.Each(t, code, func(t *testing.T) {
			m := NewScope(t, View{Code: code})
			m.Show(Tone(300, 1e-3))
			check.Equal(t, m.Rate(Received), rate)
			inside, worst, band := loudest(m, code), 0.0, 48000/float64(rate)
			for _, hz := range []float64{band - 300, -band + 300, band + 200, 17000, -23000} {
				m := NewScope(t, View{Code: code})
				m.Show(Tone(hz, 1e-3))
				worst = max(worst, loudest(m, code))
			}
			check.That(t, DB(worst/inside) < -80, "%.1f dB", DB(worst/inside))
		})
	}
}

// In the firmware's own units before the reference of the display is subtracted.
func TestLevelOfASignalHardlyChangesWithZoom(t *testing.T) {
	t.Parallel()
	var peaks []float64
	for _, code := range []int{42, 45, 48, 50, 55} {
		m := NewScope(t, View{Code: code, Mode: CW})
		m.Show(Tone(700, 1e-2))
		best := 0.0
		for px := 77; px < 84; px++ {
			m.Call("pixel", px)
			best = max(best, m.S(0))
		}
		peaks = append(peaks, DB(best))
	}
	check.That(t, slices.Max(peaks)-slices.Min(peaks) < 9, "%v", peaks)
}

func TestChangingZoomWhileRunning(t *testing.T) {
	t.Parallel()
	m := NewScope(t, View{Code: 55, Mode: CW})
	m.Show(Tone(700, 1e-2))
	for _, code := range []int{48, 0, 45, 55, 41} {
		m.Set(View{Code: code, Mode: CW})
		want := 80
		if code == 0 {
			want = 82
		}
		check.Equal(t, ArgMax(m.Show(Tone(700, 1e-2))), want, code)
	}
}

// ---- RIT ---- The main unit retunes the receiver by the RIT offset, so a station moves the other way on the stock display.

func TestStationsStandStillWhenRITMoves(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 41, 45, 51, 55} {
		for _, mode := range []int{SSB, CW, CWR, AM, FM} {
			check.Each(t, name(code, " ", mode), func(t *testing.T) {
				off, within := StationAt(mode, 700), 0.0
				if code == 0 {
					within = 1.6
				}
				for _, px := range []int{-40, 0, 50} {
					hz := float64(off) + float64(px*Span(code))/160
					for _, rit := range []int{-500, -130, 0, 10, 500} {
						got := ArgMax(NewScope(t, View{Code: code, Mode: mode, RIT: rit}).Show(Tone(hz-float64(rit), 1e-2)))
						check.Near(t, float64(got)+0.5, Middle(code, off)+float64(px), within, px, rit)
					}
				}
			})
		}
	}
}

// Noise over the whole band: no holes or spikes at the edges, where the view runs past the FFT.
func TestRITAtFullSpanOnlySlidesThePicture(t *testing.T) {
	t.Parallel()
	stock := NewScope(t, View{}).Show(Noise(1e-3))
	for _, rit := range []int{-500, 500} {
		got := NewScope(t, View{RIT: rit}).Show(Noise(1e-3))
		check.Near(t, Mean(got), Mean(stock), 1.5, rit)
		check.That(t, max(slices.Max(got[:3]), slices.Max(got[157:])) <= slices.Max(stock)+4, "%d: %v", rit, got)
	}
}

// ---- transmitting ---- The radio retunes to exactly the dial frequency, so the carrier is at 0 whatever the mode or the pitch.

func TestTheCarrierIsSentWhereAStationOnTheDialWasHeard(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 41, 45, 51, 55} {
		for _, v := range []View{{Mode: SSB, Pitch: 700}, {Mode: CW, Pitch: 700}, {Mode: CW, Pitch: 1200}, {Mode: CWR, Pitch: 700}, {Mode: AM, Pitch: 700}, {Mode: FM, Pitch: 700}} {
			v.Code = code
			check.Each(t, v, func(t *testing.T) {
				off := StationAt(v.Mode, v.Pitch)
				here := ArgMax(NewScope(t, v).Show(Tone(float64(off), 1e-2)))
				for _, v.RIT = range []int{0, 400} {
					there := ArgMax(NewScope(t, v).ShowSent(Tone(0, 1e-2)))
					if code != 0 {
						check.Equal(t, []int{here, there}, []int{80, 80})
						continue
					}
					check.Near(t, float64(here), float64(there), 1)
					check.Near(t, float64(there)+0.5, Middle(0, off), 1.1)
				}
			})
		}
	}
}

func TestTransmittedCarrierIsAsSharpAsAReceivedOne(t *testing.T) {
	t.Parallel()
	wide := func(p []int) int { return Count(p, func(v int) bool { return v > slices.Max(p)-20 }) }
	v := View{Code: 55, Mode: CW}
	sent, received := wide(NewScope(t, v).ShowSent(Tone(0, 1e-2))), wide(NewScope(t, v).Show(Tone(700, 1e-2)))
	check.That(t, sent <= received+1, "%d pixels, and %d when it is received", sent, received)
}

func TestTheTwoRingsDoNotMix(t *testing.T) {
	t.Parallel()
	m := NewScope(t, View{Code: 52, Mode: CW})
	alone := m.Show(Tone(1200, 1e-2))
	m.ShowSent(Tone(0, 1e-2))
	m.Call("feed_received")
	check.Equal(t, m.Word(ZoomState+4), 0)
	again := m.Show(Tone(1200, 1e-2))
	check.Near(t, float64(ArgMax(alone)), float64(ArgMax(again)), 1)
	check.That(t, max(again[80], again[80-700/20]) < slices.Max(again)-20, "%v", again)
}

// The stock interrupt itself, transmitting with the key down: the carrier is at 0, and the hook sees it.
func TestRealCWTransmitter(t *testing.T) {
	t.Parallel()
	m := NewScope(t, View{Code: 52, Mode: CW})
	m.Put(0x20001EAC, 0x20028000, 0x20028000, 0x20028400) // audio buffers
	m.PutByte(0x200001C8, CW)
	m.PutByte(0x20005AE8, 1)
	for range 36 * 8 {
		m.PutFloat(0x20004B58, 0.5) // the keyer's envelope: down
		m.Call(ISR)
	}
	check.Equal(t, []int{m.Word(ZoomState + 4), m.Rate(Sent)}, []int{1, 8})
	check.Equal(t, ArgMax(Map(FFT(m.Ring(Sent)), abs)), 0)
	m.PutByte(DrawNow, 1)
	m.Call(DrawIt)
	check.Near(t, float64(ArgMax(m.Picture())), 80, 1)
}

func abs(z complex128) float64 { return math.Hypot(real(z), imag(z)) }

const input = 0x20028400

// receiving is a scope in the firmware's own receive interrupt.
func receiving(t *testing.T, v View, out int, patches ...string) *Scope {
	m := NewScope(t, v, patches...)
	window := m.Read(Window, 8192)
	m.Put(0x20001EAC, out, input-0x400, input)
	m.Call(0x08007BFC)
	m.Put(0x20001EAC, out, input-0x400, input)
	m.Write(Window, window)
	m.PutByte(0x200001C8, v.Mode)
	m.PutByte(0x20005AE8, 0)
	return m
}

// Stock removes DC from the samples, and 38 Hz around it. The noise must be level there, and a DC offset must not show.
func TestNoHoleWhereTheReceiverIsTuned(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ code, rate, pictures int }{{45, 2, 40}, {48, 4, 30}, {55, 8, 20}} {
		for _, dc := range []float64{0, 0.003} { // a third of the noise in a sample, but over 20 dB above it in a bin
			check.Each(t, name(c, dc), func(t *testing.T) {
				m := receiving(t, View{Code: c.code, Mode: CW}, input-0x400)
				r, power, x := emu.Rand(3), make([]float64, 160), make([]float64, 64)
				every := 32 * c.rate
				for n := range every * (c.pictures + 1) {
					for i := range x {
						x[i] = r.NormFloat64()*0.01 + dc
					}
					m.Write(input, Converter(x...))
					m.Call(ISR)
					if n%every == every-1 && n > every {
						for i, level := range m.Levels() {
							power[i] += math.Pow(10, level/20)
						}
					}
				}
				level := Map(power, DB)
				hole := int(Middle(c.code, 700) - 700/(float64(Span(c.code))/160)) // one pitch from the dial
				for _, near := range level[hole-2 : hole+3] {
					check.Near(t, near, Median(level), 3)
				}
			})
		}
	}
}

// ---- the moment after transmitting ----

type picture struct {
	ms     float64 // since the end of the transmission
	levels []int
}

// sound is the volume, 0 = muted, and the samples that the receiver works on.
type sound struct {
	volume  float64
	samples []float64
}

type event struct {
	View
	junk float64 // what the radio's switching adds to the samples while stock mutes the audio
	then float64 // Hz of the station after transmitting, or 0: the same
}

// afterTransmitting receives a station 900 Hz below the dial, transmits, and receives it (or another one) again, through the real interrupt and routine
// for the spectrum.
func afterTransmitting(t *testing.T, e event, patches ...string) (pictures []picture, sounds []sound) {
	if e.then == 0 {
		e.then = -900
	}
	e.Mode = CW
	m := receiving(t, e.View, input-0x800, patches...)
	r, at := emu.Rand(3), 0
	x := make([]float64, 64)
	for _, part := range []struct {
		ms, transmit int
		hz           float64
	}{{500, 0, -900}, {300, 1, 0}, {450, 0, e.then}} {
		station, hum := Tone(part.hz+700, 1e-3), Tone(400, 1)
		for block := range part.ms * 3 / 2 {
			for n := range 32 {
				z := station(at+n) + White(r, 3e-6)
				if part.transmit == 1 {
					z = 0.02 // the codec: here, a microphone input that is not quite at 0
				} else if at > 800*48 && block < 78 {
					z += complex(e.junk, 0) * (White(r, 1) + hum(at+n))
				}
				x[2*n], x[2*n+1] = real(z), imag(z)
			}
			at += 32
			swapped := Converter(x...)
			m.Write(input-0x800, swapped)
			m.Write(input, swapped)
			m.PutByte(0x20005AE8, part.transmit)
			m.PutFloat(0x20004B58, 0.5*float64(part.transmit))
			m.Call(ISR)
			sounds = append(sounds, sound{m.Float(0x20000180), m.ReadFloats(0x200058FC, 64)})
			if m.Byte(DrawNow) != 0 {
				m.Call(DrawIt)
				pictures = append(pictures, picture{float64(at)/48 - 800, m.Picture()})
			}
		}
	}
	return pictures, sounds
}

func pixelOf(hz, code int) float64 { return Middle(code, 700) + float64(hz)/(float64(Span(code))/160) }

func TestTheStationIsBackAtOnceAfterTransmitting(t *testing.T) {
	t.Parallel()
	for _, v := range []View{{Code: 0, Ave: 1}, {Code: 0, Ave: 10}, {Code: 41, Ave: 5}, {Code: 43, Ave: 5, XIT: -300}, {Code: 45, Ave: 1, XIT: 300}, {Code: 48, Ave: 1},
		{Code: 50, Ave: 10, XIT: -300}, {Code: 52, Ave: 5, XIT: -500}} {
		for _, junk := range []float64{0, 0.1} {
			check.Each(t, name(v, junk), func(t *testing.T) {
				pictures, _ := afterTransmitting(t, event{View: v, junk: junk})
				var before []int
				var during, after [][]int
				for _, p := range pictures {
					switch {
					case p.ms < -300:
						before = p.levels
					case p.ms > -200 && p.ms < 0:
						during = append(during, p.levels)
					case p.ms > 0:
						after = append(after, p.levels)
					}
				}
				check.That(t, len(during) >= 9 && len(after) >= 20, "%d and %d pictures", len(during), len(after))
				for _, p := range during {
					check.Near(t, float64(ArgMax(p))+0.5, pixelOf(v.XIT, v.Code), 1.6)
				}
				most := func(p []int, mirror bool) (most int) { // away from the station. mirror: around the receiver's center
					for n, level := range p {
						x := float64(n) + 0.5
						if math.Abs(x-pixelOf(-900, v.Code)) > 5 && (math.Abs(x-pixelOf(-500, v.Code)) < 2) == mirror {
							most = max(most, level)
						}
					}
					return most
				}
				usual := max(most(before, false), most(before, true))
				last, step := slices.Max(before)-6, 8 // stock lowers it after transmitting, and lets it rise again
				for n, p := range after {
					check.Near(t, float64(ArgMax(p))+0.5, pixelOf(-900, v.Code), 1.6, "picture %d", n)
					check.That(t, most(p, false) <= usual+8, "picture %d shows something else: %v", n, p)
					limit := usual + 8
					if junk > 0 { // noise makes stock's I/Q balancer a little less exact
						limit = slices.Max(p) - 25
					}
					check.That(t, most(p, true) <= limit, "picture %d has a mirror: %v", n, p)
					check.Near(t, float64(slices.Max(p)), float64(last), float64(step), "the level of picture %d", n)
					last, step = slices.Max(p), 3
				}
			})
		}
	}
}

func TestStockShowsAFalseStationThere(t *testing.T) {
	t.Parallel()
	for patch, seen := range map[string]bool{"main": true, "zoom-main": false} {
		pictures, _ := afterTransmitting(t, event{}, patch)
		var there []int
		for _, p := range pictures {
			if p.ms > 0 {
				there = append(there, p.levels[80])
			}
		}
		check.Equal(t, there[0] > slices.Max(there[1:])+20, seen, patch)
	}
}

// A station that was not there before the transmission. The first 80 ms are for switching over.
func TestThePictureIsLiveAgainSoon(t *testing.T) {
	t.Parallel()
	for code, limit := range map[int]float64{0: 130, 45: 150, 48: 195, 55: 285} {
		check.Each(t, code, func(t *testing.T) {
			hz := -900 + float64(Span(code))/160*30
			if code == 55 {
				hz = -100
			}
			pictures, _ := afterTransmitting(t, event{View: View{Code: code}, then: hz})
			want, first := Middle(code, 700)+hz/(float64(Span(code))/160), math.Inf(1)
			for _, p := range pictures {
				there := math.Abs(float64(ArgMax(p.levels))+0.5-want) <= 1.6
				if there && p.ms > 0 {
					first = min(first, p.ms)
				}
				check.That(t, there || p.ms < limit, "it is not there after %.0f ms", p.ms)
			}
			check.That(t, first < limit, "it is there after %.0f ms", first)
		})
	}
}

// The DC filter is only touched while stock mutes the audio, and that is enough to get the leftovers out of it.
func TestReceivedSamplesAreAsInStockOnceTheSoundIsOn(t *testing.T) {
	t.Parallel()
	_, stock := afterTransmitting(t, event{View: View{Code: 48}}, "main")
	_, ours := afterTransmitting(t, event{View: View{Code: 48}}, "zoom-main")
	check.Equal(t, len(ours), len(stock))
	signal, worst, muted := 0.0, map[bool]float64{}, 0
	for n, s := range ours {
		check.Equal(t, s.volume, stock[n].volume, n)
		worst[s.volume == 0] = max(worst[s.volume == 0], Farthest(s.samples, stock[n].samples))
		if n < 750 {
			signal = max(signal, Farthest(s.samples, make([]float64, 64)))
		}
		if n >= 1200 && s.volume == 0 {
			muted++
		}
	}
	check.That(t, signal > 5e-4 && worst[true] > 10*signal && worst[false] < 5e-3*signal, "signal %g, difference %v", signal, worst)
	check.Equal(t, muted, 80)
}

// Transmitted samples have not been through the DC filter, and the carrier is right where the correction would be.
func TestATransmittedPictureIsNotCorrected(t *testing.T) {
	t.Parallel()
	m, r, sum := NewScope(t, View{Code: 55, Mode: CW}), emu.Rand(1), make([]float64, 160)
	noise := []Signal{func(int) complex128 { return White(r, 10) }}
	for n := range 256 * 12 {
		m.Write(0x200056F8, Samples(noise, 0, 32))
		m.Call("feed_transmitted")
		if n%256 == 255 && n > 256 {
			for i, level := range m.Levels() {
				sum[i] += level / 11
			}
		}
	}
	for _, level := range sum[77:84] {
		check.Near(t, level, Median(sum), 6) // it would be 20 dB
	}
}

func TestAStationWhereTheHoleWasHasItsTrueStrength(t *testing.T) {
	t.Parallel()
	for _, code := range []int{45, 48, 55} {
		for _, hz := range []float64{-60, -25, -12, 12, 25, 60} {
			if code == 45 && math.Abs(hz) == 12 {
				continue // that is less than a bin from DC
			}
			check.Each(t, name(code, " ", hz), func(t *testing.T) {
				strongest := func(hz float64) float64 {
					z := Tone(hz, 1)(1)
					m := NewScope(t, View{Code: code, Mode: CW})
					m.Show(Tone(hz, 1e-3*abs((1-z)/(1-0.995*z)))) // what the DC filter leaves of it
					return slices.Max(m.Levels())
				}
				// the other is in the same place of its pixel: at an edge it is weaker
				check.Near(t, strongest(hz), strongest(hz+40*float64(Span(code))/160), 3)
			})
		}
	}
}

func TestTheSamplesOfTheConverterAreRight(t *testing.T) {
	t.Parallel()
	check.That(t, bytes.Equal(Converter(0.5, -1, 1), []byte{0, 0x40, 0, 0, 0, 0x80, 0, 0, 0xFF, 0x7F, 0xFF, 0xFF}), "% x", Converter(0.5, -1, 1))
	check.Equal(t, FromConverter(Converter(0.25, -0.75)), []float64{0.25, -0.75})
}

// ---- AVE ---- Stock's setting is for the zoomed scope as well: of every new picture it takes 0.6 at AVE 5.

func TestAVESmoothsTheZoomedScopeToo(t *testing.T) {
	t.Parallel()
	silence := func(int) complex128 { return 0 }
	for _, code := range []int{41, 45, 55} {
		full := NewScope(t, View{Code: code, Mode: CW})
		full.Show(silence)
		full.Show(Tone(700, 1e-2))
		smooth := NewScope(t, View{Code: code, Mode: CW, Ave: 5})
		smooth.Show(silence)
		for _, part := range []float64{0.6, 0.84} {
			smooth.Show(Tone(700, 1e-2))
			check.Near(t, slices.Max(smooth.Bins())/slices.Max(full.Bins()), part, 0.01, code)
		}
	}
}

// Beyond the edge of the FFT there is nothing, and not what is at its other edge.
func TestRITDoesNotShowTheOtherEdge(t *testing.T) {
	t.Parallel()
	for _, rit := range []int{-500, 500} {
		for _, hz := range []float64{-23700, 23700} {
			got := NewScope(t, View{RIT: rit}).Show(Tone(hz, 1e-2))
			far := got[:5] // from the station
			if hz < 0 {
				far = got[155:]
			}
			check.That(t, slices.Max(far) < 5, "RIT %d, a station at %g: %d", rit, hz, far)
		}
	}
}
