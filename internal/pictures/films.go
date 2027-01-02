package pictures

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The films are for the page of the flasher.

const (
	perFrame = 90 // ms; the main unit sends one every 85
	across   = 4  // frames side by side: a picture in a browser may not be higher than 16383
)

// Film is what the radio shows, for as long as it does.
type Film struct{ steps []step }

type step struct {
	picture *emu.Picture
	ms      int
}

func (f *Film) add(p *emu.Picture, ms int) {
	if n := len(f.steps); n > 0 && *f.steps[n-1].picture == *p {
		f.steps[n-1].ms += ms
		return
	}
	f.steps = append(f.steps, step{p, ms})
}

// Seconds is how long it is.
func (f *Film) Seconds() float64 {
	ms := 0
	for _, s := range f.steps {
		ms += s.ms
	}
	return float64(ms) / 1000
}

// Sheet is one picture with all different frames of a film, four in a row, and a list: a frame, for how many ms, the next frame ...
func (f *Film) Sheet() (*image.NRGBA, []int) {
	var frames []*emu.Picture
	var order []int
	for _, s := range f.steps {
		n := slices.IndexFunc(frames, func(p *emu.Picture) bool { return *p == *s.picture })
		if n < 0 {
			n, frames = len(frames), append(frames, s.picture)
		}
		order = append(order, n, s.ms)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, across*emu.WIDTH, (len(frames)+across-1)/across*emu.HEIGHT))
	draw.Draw(sheet, sheet.Bounds(), image.Black, image.Point{}, draw.Src)
	for n, p := range frames {
		draw.Draw(sheet, place(n), toImage(p), image.Point{}, draw.Src)
	}
	return sheet, order
}

// place is where a frame is on the sheet.
func place(n int) image.Rectangle {
	return image.Rect(0, 0, emu.WIDTH, emu.HEIGHT).Add(image.Pt(n%across*emu.WIDTH, n/across*emu.HEIGHT))
}

// List is the file of the list.
func List(order []int) []byte {
	text, _ := json.Marshal(order) // numbers always work
	return append(text, '\n')
}

// films by the names that they have in web/films.
var films = []struct {
	name string
	take func(t testing.TB) *Film
}{{"zoom", zoom}, {"cw", cw}, {"repeater", repeaters}, {"tune", tune}, {"sweep", sweeps}, {"menu", favorites}, {"colors", colors}}

// Films are their names.
func Films() []string {
	var out []string
	for _, f := range films {
		out = append(out, f.name)
	}
	return out
}

// Take makes one.
func Take(t testing.TB, name string) *Film {
	t.Helper()
	n := slices.Index(Films(), name)
	if n < 0 {
		t.Fatal(fmt.Sprint("there is no film ", name))
	}
	return films[n].take(t)
}

// scene is a radio with the band, somebody at its knobs, and a camera.
type scene struct {
	radio
	film Film
}

// newScene has seen some of the band before the film begins.
func newScene(t testing.TB, v FocusView, span, way, before int) *scene {
	t.Helper()
	s := &scene{radio: newRadio(t, v)}
	s.setSpan(span)
	s.palette(0)
	s.PutHalf(More, way<<9)
	s.wait(before)
	return s
}

// wait lets some frames pass without the camera, and roll with it.
func (s *scene) wait(frames int) {
	s.TX, s.Power, s.SWR = false, -1, -1
	s.Signal = 256 - 73
	for range frames {
		code, middle := s.Byte(Settings+0x58), s.Freq()
		s.span, s.Place = Span(code), 0
		if way := s.Byte(More+1) >> 1 & 3; way != 0 { // the scope does not follow the dial, and the main unit says where it is
			at := s.Word(PlaceAt)
			middle = at * (s.span / 20) / 8
			s.Place = WithPlace | code<<16 | at&0xFFFF
		}
		s.Levels = s.band.levels(s.span, middle-dial)
		s.Frame()
	}
}

func (s *scene) roll(frames int) {
	for range frames {
		s.wait(1)
		s.film.add(s.Look(), perFrame)
	}
}

func (s *scene) tune(hz int) { s.Put(Settings+AtFreq, s.Freq()+hz) }

// zoom: the span, by FUNC and LOCK and the dial, down to a few stations.
func zoom(t testing.TB) *Film {
	s := newScene(t, usual, 48000, 0, 80)
	s.roll(16)
	s.Press(KeyFunc)
	s.Press(KeyLock)
	s.roll(4)
	for n := range 15 {
		s.Tune(1)
		if n < 14 {
			s.roll(4)
		} else {
			s.roll(24)
		}
	}
	return &s.film
}

// cw is CW Focus: a contact, from the end of the CQ on, and at last the same text in large letters.
func cw(t testing.TB) *Film {
	const called = 22 // letters of the CQ that are there when the film begins
	s, seen := newScene(t, FocusView{View: FocusThin}, 8000, 0, 80), 0
	s.contact(lettersOf(len(contact)), 2, func() {
		if seen++; seen > 2*called {
			s.film.add(s.Look(), 72)
		}
	})
	s.roll(5)
	s.PutByte(CWView, FocusOn)
	s.paint()
	s.roll(20)
	return &s.film
}

// tune is VFO Scroll on Push: the scope stands still, and the filter moves across it.
func tune(t testing.TB) *Film {
	s := newScene(t, noText, 16000, 2, 80)
	s.roll(6)
	for _, turn := range []struct{ hz, frames int }{{100, 8}, {200, 13}, {0, 7}, {-200, 8}, {-300, 17}, {0, 7}, {200, 9}, {100, 14}, {0, 14}} {
		for range turn.frames {
			s.tune(turn.hz)
			s.roll(1)
		}
	}
	return &s.film
}

// sweeps: the SWR of one band, a look along the curve, and then all bands.
func sweeps(t testing.TB) *Film {
	film, s, every := &Film{}, NewSweeps(t, antennaWithTraps), 85
	s.DialIs(7_061_500)
	s.After = func() {
		if s.Ms%every == 0 {
			film.add(s.Look(), 85)
		}
	}
	look := func(ms, then int) Act { return Do(func() { film.add(s.Look(), ms); every = then }) }
	acts := []Act{look(900, 85), sweepKey, look(900, 85)}
	for _, way := range []struct{ clicks, times int }{{1, 16}, {-1, 26}, {1, 9}} { // along the curve
		for range way.times {
			acts = append(acts, ByDial(way.clicks), look(70, 85))
		}
	}
	s.SweepPage(append(acts, look(900, 255), Key(KeyDial), look(500, 255), sweepKey, look(2200, 85), exit)...)
	return film
}

// repeaters: the tone, the shift and the deviation in the menu, and then somebody on a repeater. We answer, and hear that it is open.
func repeaters(t testing.TB) *Film {
	const tone = 13 // clicks from Off to 100.0 Hz
	film := &Film{}
	for n, picture := range NewSaved(t).System(Acts(GoTo("FM Tone"), Times(tone, ByKnob(1)), ByDial(1), ByKnob(1), ByDial(1), ByKnob(1), Close)...) {
		ms := 1000
		switch {
		case n == 0:
			ms = 700
		case n < tone:
			ms = 90
		case n == tone+1, n == tone+3:
			ms = 450
		}
		film.add(picture, ms)
	}
	r, tick := onRepeater(t), 0
	roll := func(frames int, loud func(int) float64, camera bool) {
		r.TX, r.Power, r.SWR = false, -1, -1
		for range frames {
			r.Levels, tick = r.band.inFM(r.span, loud(tick)), tick+1
			if r.Frame(); camera {
				film.add(r.Look(), perFrame)
			}
		}
	}
	silent := func(int) float64 { return 0 } // only the carrier of the repeater
	roll(80, loudness, false)
	roll(22, loudness, true)
	roll(8, silent, true)
	r.TX, r.Power, r.SWR = true, 100, 3
	for range 24 {
		r.Levels = carrier(true)
		r.Frames(1)
		film.add(r.Look(), perFrame)
	}
	roll(9, silent, true)
	roll(20, loudness, true)
	return film
}

// favorites finds CW Focus in the menu, turns it on, and pins it.
func favorites(t testing.TB) *Film {
	const down = 8 // from Speed to CW Focus
	pin := Key(KeyOK)
	acts := Acts(GoTo("RIT"), exit, Times(3, ByDial(-1)), pin, Times(down, ByDial(1)), ByKnob(1), pin, Close)
	film := &Film{}
	for n, picture := range NewSaved(t).System(acts...)[1:] {
		ms := 1300
		switch {
		case n == 0, n == 3, n == 4:
			ms = 900
		case n < 3:
			ms = 330
		case n < 4+down:
			ms = 210
		}
		film.add(picture, ms)
	}
	return film
}

// colors: more contrast, four of the palettes, and Daylight. The waterfall begins anew each time, so it has to fill first.
func colors(t testing.TB) *Film {
	s := newScene(t, noText, 16000, 0, 80)
	show := func(frames int) {
		s.paint()
		s.wait(75)
		s.roll(frames)
	}
	s.contrast(0)
	show(14)
	s.contrast(2)
	for _, palette := range []int{0, 2, 3, 4, 5} {
		s.palette(palette)
		show(map[bool]int{true: 14, false: 11}[palette == 0])
	}
	s.palette(0)
	SetDay(s.Head, true)
	show(22)
	return &s.film
}
