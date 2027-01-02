// Package scroll has the tests of VFO Scroll, with a band full of stations that have frequencies of their own.
package scroll

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The main unit alone.

func name(v ...any) string { return fmt.Sprint(v...) }

// on is a station so many columns to the right of a place.
func on(place, code int, level float64) Station { return Station{Level: level, Hz: HzAt(place, code)} }

func farFrom(x, wide int, columns ...int) bool {
	return !slices.ContainsFunc(columns, func(c int) bool { return max(x-c, c-x) <= wide })
}

// mostWhere is the highest level of the columns like this.
func mostWhere(p []float64, f func(x int) bool) float64 {
	most := math.Inf(-1)
	for x, v := range p {
		if f(x) {
			most = max(most, v)
		}
	}
	return most
}

func TestEveryStationHasItsOwnColumn(t *testing.T) {
	t.Parallel()
	for n, code := range Codes() { // it depends on the frequency of the station and on where the scope is, and on nothing else
		for _, v := range []View{{Mode: SSB}, {Mode: CW}, {Mode: CWR, Pitch: 600}, {Mode: AM}} {
			check.Each(t, name(code, " ", v.Mode), func(t *testing.T) {
				v.Code = code
				home, columns := Near(Home, code), []int{-55, -20, 9, 40}
				var stations []Station
				for _, x := range columns {
					stations = append(stations, on(home+x, code, 1e-3))
				}
				e := NewEar(t, v, stations...)
				for _, c := range []struct{ hz, place, rit int }{{Home, home, 0}, {Home + 1230, home, -300}, {Home - 10, home + 15, 500}, {Home - 670, home - 30, 0}} {
					if away := Near(c.hz, code) - c.place; away >= 128 || away <= -128 {
						continue
					}
					e.View.RIT = c.rit
					e.TuneAt(c.hz, c.place)
					e.Full()
					e.Levels()
					p, least := e.Levels(), math.Inf(1)
					at := Map(columns, func(x int) int { return 80 + home + x - c.place })
					for _, x := range at {
						check.That(t, p[x] == slices.Max(p[max(x-3, 0):min(x+4, len(p))]), "%v: the station is not in column %d", c, x)
						least = min(least, p[x])
					}
					check.That(t, mostWhere(p, func(x int) bool { return farFrom(x, 4, at...) }) < least-25, "%v: there is something between the stations", c)
					_, word := e.Sent()
					check.Equal(t, word, WithPlace|n<<16|c.place&0xFFFF)
				}
			})
		}
	}
}

type how int

const (
	stands  how = iota // the scope, while the dial turns
	goes               // the scope goes with it
	inStock            // Center
)

// turning has pictures of two stations: 10 while nothing moves, and then while the dial goes by 60 columns in 0.7 s. In dB, moved to where they were,
// and NaN where there is nothing.
func turning(t *testing.T, code int, h how) (still, rows [][]float64) {
	const pictures = 16
	step, home := Span(code)/20, Near(Home, code)
	e := NewEar(t, View{Code: code, Mode: SSB, Ave: 3}, on(home-15, code, 1e-3), on(home+74, code, 1e-3))
	e.Air.Raw = true
	tune := func(hz, place int) {
		if h == inStock {
			e.TuneStock(hz)
		} else {
			e.TuneAt(hz, place)
		}
	}
	tune(Home, home)
	e.Hear(512)
	for range 16 {
		still = append(still, e.After(64))
	}
	hz := float64(Home)
	for range pictures {
		moved := 0
		for range 8 {
			hz += 60 * float64(step) / 8 / pictures / 8
			now, place := int(math.Round(hz/10))*10, home
			if h != stands {
				moved = Near(now, code) - home
				place = home + moved
			}
			tune(now, place)
			e.Hear(8)
		}
		p, row := e.Levels(), make([]float64, emu.WIDTH)
		for x := range row {
			row[x] = math.NaN()
			if from := x - moved; from >= 0 && from < emu.WIDTH {
				row[x] = p[from]
			}
		}
		rows = append(rows, row)
	}
	return still[6:], rows
}

// columnOf is one column of all pictures, without those that do not have it.
func columnOf(rows [][]float64, x int) (out []float64) {
	for _, row := range rows {
		if !math.IsNaN(row[x]) {
			out = append(out, row[x])
		}
	}
	return out
}

func TestThePictureStaysSharpWhileTheDialTurns(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 42, 45, 48, 52, 55} {
		for _, h := range []how{stands, goes} {
			check.Each(t, name(code, " ", h), func(t *testing.T) {
				still, rows := turning(t, code, h)
				var away []float64
				for x := range emu.WIDTH {
					usual, got := Mean(columnOf(still, x)), columnOf(rows, x)
					if x == 65 || x == 154 {
						check.Equal(t, len(got), 16)
						for _, level := range got {
							check.Near(t, level, usual, 1, "column", x)
						}
					}
					if farFrom(x, 3, 65, 154) {
						away = append(away, Map(got, func(level float64) float64 { return level - usual })...)
					}
				}
				check.That(t, slices.Max(away) < 14 && math.Abs(Median(away)) < 2, "beside the stations it is up to %g dB, and %g mostly", slices.Max(away), Median(away))
			})
		}
	}
}

func TestInCenterItDoesNot(t *testing.T) {
	t.Parallel()
	for _, code := range []int{45, 48, 55} { // which shows that the test above would notice
		check.Each(t, code, func(t *testing.T) {
			still, rows := turning(t, code, inStock)
			check.That(t, Mean(columnOf(still, 154))-rows[len(rows)-1][154] > 5, "it is as sharp as with a place")
		})
	}
}

func TestNoHoleWhereTheReceiverIs(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 45, 48, 55} { // nor a hill. The receiver has just moved there, so the filters for DC had other frequencies before
		check.Each(t, code, func(t *testing.T) {
			e := NewEar(t, View{Code: code})
			e.Air.Noise = 1e-4
			e.Tune(Home - 90)
			e.Hear(200)
			e.TuneAt(Home, Near(Home, code)+7)
			e.Full()
			level := make([]float64, emu.WIDTH)
			for range 40 {
				for x, v := range e.After(64) {
					level[x] += math.Pow(10, v/10) / 40
				}
			}
			level = Map(level, func(v float64) float64 { return 10 * math.Log10(v) })
			x := OnScope(Home-700, e.Place, code)
			for _, v := range level[max(x-2, 0) : x+3] {
				check.Near(t, v, Median(level), 3, "near column", x)
			}
		})
	}
}

func TestWhatIsNotReceivedIsEmpty(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 41, 42} { // the passband is 50 columns to the side. The receiver has 24 kHz, and a bit, to both
		check.Each(t, code, func(t *testing.T) {
			e, home, column := NewEar(t, View{Code: code}), Near(Home, code), float64(Span(code))/160
			for _, side := range []int{-1, 1} {
				e.TuneAt(Home, home-50*side)
				e.Full()
				got, _ := e.Sent()
				want := make([]bool, emu.WIDTH)
				for x := range want {
					want[x] = math.Abs(float64(home-50*side+x-80)*column-(Home-700)) <= Hears
				}
				check.Equal(t, got, want)
				check.That(t, code == 42 || slices.Contains(want, false), "all of it is received")
			}
		})
	}
}

func TestNewSpaceFillsAfterZoomingOut(t *testing.T) {
	t.Parallel()
	// Whenever that happens. How often the receiver's samples are counted depends on the span, and up to V1.123 the count could get out of step with a
	// new span. What the dial reached from then on stayed empty for good.
	for _, c := range [][2]int{{51, 50}, {51, 48}, {55, 47}, {48, 45}, {50, 44}, {47, 41}, {51, 0}} {
		narrow, wide := c[0], c[1]
		check.Each(t, c, func(t *testing.T) {
			by := Span(wide) / 40
			start := NewEar(t, View{Code: wide}) // a radio that starts there
			start.Air.Noise = 1e-3
			start.TuneAt(Home+40*by, Near(Home+40*by, wide)-40)
			start.Full()
			want, _ := start.Sent()
			if wide > 41 {
				check.That(t, !slices.Contains(want, false), "it is not full there either")
			} else { // the rest of a wide scope is out of the receiver's reach
				check.That(t, Count(want, func(there bool) bool { return there }) > 100, "it is not full there either")
			}
			for blocks := 1; blocks < 17; blocks++ {
				e := NewEar(t, View{Code: narrow})
				e.Air.Noise = 1e-3
				e.Tune(Home)
				e.Hear(blocks)
				e.View.Code = wide
				e.Tune(Home)
				e.Full()
				for n := 1; n < 41; n++ { // Push: in the end this is a whole scope further
					e.TuneAt(Home+n*by, Near(Home+n*by, wide)-40)
					e.Hear(8)
				}
				e.Full()
				there, _ := e.Sent()
				check.Equal(t, there, want, "after %d blocks", blocks)
			}
		})
	}
}

func TestAfterAJumpOnlyWhatHasBeenHeard(t *testing.T) {
	t.Parallel()
	// There is a strong station where the scope gets to. Until the ring has all of it, that part is empty. It is never seen anywhere else.
	for _, c := range []struct{ code, soonest, latest int }{{42, 0, 45}, {45, 43, 90}, {48, 85, 130}, {55, 0, 260}} { // ms
		check.Each(t, c.code, func(t *testing.T) {
			home := Near(Home, c.code)
			e := NewEar(t, View{Code: c.code}, on(home+110, c.code, 3e-3))
			dial, usual := int(math.RoundToEven(HzAt(home+40, c.code))), 0.0
			e.TuneAt(dial, home)
			e.Hear(600)
			for n := range 8 {
				most := slices.Max(e.After(64))
				if n == 0 || most > usual {
					usual = most
				}
			}
			e.TuneAt(dial, home+60)
			full, level := 0.0, []float64{}
			for n := range 8 {
				e.Hear(32)
				got, word := e.Sent()
				p := e.Levels()
				check.Equal(t, word&0xFFFF, (home+60)&0xFFFF)
				check.That(t, !slices.Contains(got[:95], false), "there is a hole in what was there before")
				check.That(t, mostWhere(p, func(x int) bool { return got[x] && farFrom(x, 12, 130) }) < usual+12, "picture %d has something at a wrong place", n)
				if got[130] {
					level = append(level, p[130]) // not before all of it is there
				}
				if !slices.Contains(got, false) {
					if full == 0 {
						full = float64((n+1)*32) * 2 / 3
					}
					check.Equal(t, ArgMax(p), 130)
				}
			}
			check.Between(t, full, float64(c.soonest), float64(c.latest))
			check.That(t, slices.Max(level)-slices.Min(level) < 0.5, "it comes in slowly: %v", level)
		})
	}
}

func TestAJumpToAVeryStrongStation(t *testing.T) {
	t.Parallel()
	for _, c := range []struct { // 85 dB above the noise. It must not come in at once, or the whole scope lights up
		code, ave int
		most      float64
	}{{45, 1, 27}, {48, 1, 25}, {48, 8, 23}} { // the noise alone makes 4 to 9 dB of difference
		check.Each(t, c, func(t *testing.T) {
			step, home := Span(c.code)/20, Near(Home, c.code)
			e := NewEar(t, View{Code: c.code, Ave: c.ave}, on(home+110, c.code, 3e-2))
			e.Air.Raw = true
			e.TuneAt(Home+5*step, home)
			e.Hear(600)
			usual := math.Inf(-1)
			for range 4 {
				usual = max(usual, slices.Max(e.After(64)))
			}
			e.TuneAt(Home+5*step, home+60)
			for n := range 9 {
				e.Hear(24)
				got, _ := e.Sent()
				rise := mostWhere(e.Levels(), func(x int) bool { return got[x] && farFrom(x, 12, 130) }) - usual
				check.That(t, rise < c.most && (n < 6 || rise < 9), "picture %d is %g dB brighter", n, rise)
			}
		})
	}
}

func TestNoGhostAtTheOtherEdge(t *testing.T) {
	t.Parallel()
	for _, c := range [][3]int{{45, 3, 2}, {45, 8, 2}, {48, 8, 4}} { // 1024 bins are more than the scope is wide, but after a jump some are for other frequencies
		code, ave, rate := c[0], c[1], c[2]
		check.Each(t, c, func(t *testing.T) {
			step, home, wide := Span(code)/20, Near(Home, code), 48000*160/Span(code)/rate
			e := NewEar(t, View{Code: code, Ave: ave}, on(home-75, code, 1e-3))
			e.Air.Raw = true
			e.TuneAt(Home, home)
			e.Hear(600)
			for range 12 {
				e.After(64)
			}
			e.TuneAt(Home+9*step, home+92)
			ghost, level := 80-75-92+wide, []float64{}
			check.That(t, ghost > 100 && ghost < 157, "it is in column %d", ghost)
			for range 12 {
				e.Hear(64)
				if got, _ := e.Sent(); got[ghost] {
					level = append(level, slices.Max(e.Levels()[ghost-2:ghost+3]))
				}
			}
			check.That(t, len(level) > 5 && slices.Max(level) < Median(level)+15, "there is one: %v", level)
		})
	}
}

func TestNothingIsAddedToAStrongStation(t *testing.T) {
	t.Parallel()
	// The turning has to be exact: anything that is wrong the same way in every block has lines of its own.
	for code, clean := range map[int]float64{0: 125, 45: 92, 48: 92, 55: 80} {
		check.Each(t, code, func(t *testing.T) {
			home := Near(Home, code)
			e := NewEar(t, View{Code: code}, on(home+20, code, 0.1))
			e.Air.Noise, e.Air.Raw = 0, true
			e.TuneAt(Home, home+3)
			e.Full()
			e.Levels()
			p := e.Levels()
			check.Equal(t, ArgMax(p), 97)
			beside := mostWhere(p, func(x int) bool { return x < 90 || x >= 105 })
			check.That(t, beside < p[97]-clean, "%g dB", beside-p[97])
		})
	}
}

func TestWhatIsSentHasItsColumnToo(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 42, 45, 50, 55} {
		for _, mode := range []int{SSB, CW, AM} {
			check.Each(t, name(code, " ", mode), func(t *testing.T) {
				e, home := NewEar(t, View{Code: code, Mode: mode}), Near(Home, code)
				for _, c := range []struct{ hz, place, xit int }{{Home, home, 0}, {Home + 20*Span(code)/160, home, 200}, {Home, home + 30, -100}} {
					e.Receive()
					e.TuneAt(c.hz, c.place)
					e.Hear(60)
					e.Send(c.hz, c.place, c.xit)
					e.Hear(40)
					x, p := OnScope(float64(c.hz+c.xit), c.place, code), e.Levels()
					// a carrier that has just started, and not one from before
					check.Between(t, ArgMax(p), x-1, x+1)
					check.That(t, mostWhere(p, func(at int) bool { return farFrom(at, 40, x) }) < slices.Max(p)-40, "%v: there is another one", c)
					_, word := e.Sent()
					check.Equal(t, word&0xFFFF, c.place&0xFFFF)
					e.Full()
					check.Equal(t, ArgMax(e.Levels()), x)
				}
			})
		}
	}
}

func TestACarrierOffTheScopeIsShownAsInCenter(t *testing.T) {
	t.Parallel()
	var pictures [2][]float64
	for n, tune := range []func(*Ear){func(e *Ear) { e.Tune(Home) }, func(e *Ear) { e.TuneStock(Home) }} {
		e := NewEar(t, View{Code: 50})
		tune(e)
		e.Hear(300)
		e.Sending = Home + 9000
		tune(e)
		pictures[n] = e.After(300)
		_, word := e.Sent()
		check.Equal(t, word, 0)
	}
	check.Equal(t, pictures[0], pictures[1])
	check.Equal(t, ArgMax(pictures[0]), 80)
}

func TestTheReceiversRingWaitsWhileTheRadioTransmits(t *testing.T) {
	t.Parallel()
	// After it, the picture from before is there again at once, also if the dial has been turned meanwhile.
	station := Near(Home, 48) + 20
	e := NewEar(t, View{Code: 48}, on(station, 48, 1e-3))
	e.Tune(Home)
	e.After(400)
	e.Sending = Home
	e.Tune(Home)
	e.After(100)
	e.Sending = 0
	e.Tune(Home + 500)
	e.Put(Muted, 80)
	e.Hear(1)
	e.Put(Muted, 0)
	check.Equal(t, ArgMax(e.After(3)), 90)
	check.Equal(t, OnScope(HzAt(station, 48), Near(Home+500, 48), 48), 90)
}

func TestCenterSendsWhatStockSends(t *testing.T) {
	t.Parallel()
	m := NewScope(t, View{})
	for x := range emu.WIDTH {
		m.PutHalf(Pixels+2*x, x)
	}
	m.Call("send_levels", Pixels, LevelsSent, 160) // before the first picture
	check.Equal(t, m.Read(LevelsSent, 320), m.Read(Pixels, 320))
	check.Equal(t, m.Word(PlaceSent), 0)
	e := NewEar(t, View{Code: 48})
	e.Tune(Home)
	e.Full()
	e.TuneStock(Home)
	e.Full()
	got, word := e.Sent()
	check.That(t, !slices.Contains(got, false) && word == 0, "it sends %v with %#x", got, word)
}

// sites are where the main unit tunes its synthesizer.
var sites = []int{0x0800BA5E, 0x0800BFB8, 0x0800C14C, 0x0800C2F0, 0x0800C76A}

func TestTheMainUnitKnowsWhereTheRadioIsTuned(t *testing.T) {
	t.Parallel()
	const table, driver, tuned = 0x2000BC68, 0x080057A8, 2*Sent - Received + 4096 + 12
	for _, site := range sites { // the frequency gets to the synthesizer as before, and only then the scope knows it
		m := emu.New(t, emu.MainPatches()...)
		type got struct {
			bits uint64
			word int
		}
		var seen []got
		m.Put(table, 0, driver|1)
		m.On(driver, func() {
			seen = append(seen, got{uint64(uint32(m.Reg(emu.S0))) | uint64(uint32(m.Reg(emu.S0+1)))<<32, m.Word(tuned)})
		})
		for _, hz := range []float64{0, 500_000, 14_025_000, 14_024_300, 29_999_999, 53_999_999, 7_000_000.125} {
			before, bits := m.Word(tuned), math.Float64bits(hz)
			m.SetReg(emu.S0, int(uint32(bits)))
			m.SetReg(emu.S0+1, int(bits>>32))
			m.SetReg(emu.R3, table)
			m.SetReg(emu.SP, m.Stack-0x100)
			m.RunCode(site, site+4)
			check.Equal(t, seen, []got{{bits, before}}, "at %#x", site)
			check.Equal(t, m.Word(tuned), int(8*hz))
			seen = nil
		}
	}
}

func TestThereAreNoOtherPlacesWhereItIsTuned(t *testing.T) {
	t.Parallel()
	stock, ours := emu.Build(t, "main").Image, emu.Build(t, emu.MainPatches()...).Image
	call, _ := hex.DecodeString("5b689847")
	var found []int
	for i := 0; i < len(stock)-4; i += 2 {
		if bytes.Equal(stock[i:i+4], call) && bytes.Contains(stock[max(i-0x10, 0):min(i+0x400, len(stock))], []byte{0x68, 0xBC, 0x00, 0x20}) {
			found = append(found, 0x08004000+i)
		}
	}
	check.Equal(t, found, sites)
	for _, site := range sites {
		at := site - 0x08004000
		check.That(t, !bytes.Equal(ours[at:at+4], stock[at:at+4]), "%#x is as in stock", site)
	}
}

func TestTheInterruptHasTimeForIt(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 45, 48, 55} { // 120,000 cycles from one to the next, and stock needs less than a third of them
		e, count := NewEar(t, View{Code: code}), 0
		e.Tune(Home)
		e.Full()
		e.TuneAt(Home, Near(Home, code)+60) // the filters follow
		hook := e.OnAll(0x08004000, 0x080FFFFF, func(int) { count++ })
		e.Hear(1)
		hook.Remove()
		check.That(t, count > 1000 && count < 10000, "span %d takes %d instructions", code, count)
	}
}

// ---- the link ----

func TestStocksMainUnitHasNoUseForByteOrWord(t *testing.T) {
	t.Parallel()
	for mode := range 8 {
		check.Each(t, mode, func(t *testing.T) {
			r, read, written := NewRadio(t, RadioView{}.OfStock()), map[int]bool{}, map[int]bool{}
			r.SetVolume(10|1<<20, mode)
			r.OnRead(Frame, Frame+0x5F, func(at, size int) {
				for n := range size {
					read[at-Frame+n] = true
				}
			})
			r.OnWrite(PlaceSent, PlaceSent+3, func(at, _, _ int) { written[at] = true })
			r.Ready()
			r.Passes(2)
			for _, paddle := range []int{0xFF, 0} {
				r.Key(paddle, mode == CW || mode == CWR)
				r.Passes(2)
			}
			check.That(t, read[AtMode] && !read[0] && !read[1] && !read[2] && !read[3], "stock reads %v", read)
			delete(written, PlaceSent)
			check.That(t, len(written) == 0 && r.Word(PlaceSent) == 0, "stock writes to %v", written)
		})
	}
}

func TestNorHasStocksHead(t *testing.T) {
	t.Parallel()
	d, used := NewDesk(t, "head"), false
	d.OnRead(PlaceIn, PlaceIn+3, func(int, int) { used = true })
	d.OnRead(ScopeAt, ScopeAt+11, func(int, int) { used = true }) // what we keep there
	d.OnWrite(ScopeAt, ScopeAt+11, func(int, int, int) { used = true })
	for _, key := range []int{0x42, 0x14, 0x12, 0x11, 0x24, 0x22, 0x21, 0x41, 0x84, 0x82, 0x81, 0x18, 0x28, 0x48, 0x88, 0x101, 0x102, 0x104} {
		d.Press(key)
		d.Tune(2)
		d.Turn(emu.Filter, 1)
		d.Turn(emu.Volume, 1)
		d.Passes(2)
		d.Spectrum(slices.Repeat([]int{5}, emu.WIDTH))
		check.Equal(t, d.Uint(Settings), 0xAA55)
		check.That(t, !used, "stock uses it after key %#x", key)
	}
}

// ---- AVE ---- As in Center, and only for what was on the scope before.

func most(e *Ear) float64 { e.Levels(); return slices.Max(e.Bins()) }

func TestAVEAtAPlace(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 45, 55} {
		check.Each(t, code, func(t *testing.T) {
			var peaks []float64
			for _, ave := range []int{1, 5} {
				e := NewEar(t, View{Code: code, Ave: ave})
				e.Air.Noise, e.Air.Raw = 0, true
				e.Tune(Home)
				e.Full()
				e.Levels()
				e.Air.Stations = []Station{on(Near(Home, code)+20, code, 0.01)}
				e.Full()
				peaks = append(peaks, most(e))
			}
			check.Near(t, peaks[1]/peaks[0], 0.6, 0.01)
		})
	}
}

func TestAnotherWayToScrollStartsAnew(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 45, 55} {
		for _, center := range []bool{true, false} { // to this, from the other one
			check.Each(t, name(code, " ", center), func(t *testing.T) {
				ear := func(before bool) []float64 {
					e := NewEar(t, View{Code: code, Ave: 10}, on(Near(Home, code)+20, code, 0.01))
					e.Air.Noise, e.Air.Raw = 0, true
					tune := map[bool]func(int){true: e.TuneStock, false: e.Tune}
					if before {
						tune[!center](Home)
						e.Full()
						e.Levels()
					}
					tune[center](Home)
					e.Full()
					return e.Levels()
				}
				fresh, changed := ear(false), ear(true)
				loud := slices.Max(fresh) - 40
				for x := range fresh {
					if max(fresh[x], changed[x]) > loud {
						check.Near(t, changed[x], fresh[x], 1, "column %d", x)
					}
				}
			})
		}
	}
}
