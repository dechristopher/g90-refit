package pictures

import (
	"context"
	"fmt"
	"image"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/browser"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The films of the README. Each has the name of a screen in docs/images: that is what somebody sees who does not want things to move, and the guide and the
// texts of the releases have it, too. Two that stand side by side are equally long, or one is there twice while the other is there once.

const (
	ofMain     = 9000 // ms
	ofMenu     = 9000
	ofSweep    = 12000
	ofContact  = 20000
	ofDaylight = ofContact / 2
)

var moving = []struct {
	name string
	take func(t testing.TB) *Film
}{{"stock-main", stockBand}, {"refit-main", closer}, {"zoom", zoom}, {"cw-focus", cw}, {"stock-menu", stockPages}, {"refit-menu", inMenu}, {"swr-band", oneBand},
	{"swr-bands", allBands}, {"daylight-usual", toDaylight}, {"daylight", focusInDaylight}, {"fm-repeater", repeaters}}

// Moving are their names.
func Moving() []string {
	var out []string
	for _, f := range moving {
		out = append(out, f.name)
	}
	return out
}

// Move makes one.
func Move(t testing.TB, name string) *Film {
	t.Helper()
	n := slices.Index(Moving(), name)
	if n < 0 {
		t.Fatal(fmt.Sprint("the README has no film ", name))
	}
	return moving[n].take(t)
}

// WebP is the film as one file that moves by itself, in the frame that the pictures have.
func (f *Film) WebP(ctx context.Context) ([]byte, error) {
	var frames []frame
	for _, s := range f.steps {
		frames = append(frames, frame{inFrame(toImage(s.picture)), s.ms})
	}
	return animate(ctx, frames, 1)
}

// frame is a picture of a film, and for how long one sees it.
type frame struct {
	picture *image.NRGBA
	ms      int
}

// animate makes one file of them. Of each it has the part that is new. quality: 1 is without loss, which is best for the screen of the radio.
func animate(ctx context.Context, frames []frame, quality float64) ([]byte, error) {
	var pieces []piece
	var last *image.NRGBA
	for _, f := range frames {
		part := changed(last, f.picture)
		if part.Empty() {
			pieces[len(pieces)-1].ms += f.ms
			continue
		}
		part.Min = image.Pt(part.Min.X&^1, part.Min.Y&^1)
		data, err := PNG(f.picture.SubImage(part))
		if err != nil {
			return nil, err
		}
		if data, err = browser.WebP(ctx, data, quality); err != nil {
			return nil, err
		}
		pieces, last = append(pieces, piece{part.Min, part.Size(), f.ms, data}), f.picture
	}
	return animated(last.Bounds().Size(), pieces)
}

// ms is how long it is.
func (f *Film) ms() (all int) {
	for _, s := range f.steps {
		all += s.ms
	}
	return all
}

// until makes a film so long: its last picture stays.
func (f *Film) until(t testing.TB, ms int) *Film {
	t.Helper()
	left := ms - f.ms()
	if left < 0 {
		t.Fatalf("the film is %d ms too long", -left)
	}
	f.steps[len(f.steps)-1].ms += left
	return f
}

// stockBand is V1.81: 48 kHz of the band, and never anything else.
func stockBand(t testing.TB) *Film {
	film := &Film{}
	look, next := onStock(t)
	for range 80 {
		next()
	}
	for range ofMain / perFrame {
		next()
		film.add(look(), perFrame)
	}
	return film
}

// closer is the same band at the same time. The span goes from there to 3.2 kHz, and then RIT to a station beside the frequency.
func closer(t testing.TB) *Film {
	s, spans := newScene(t, usual, 48000, 0, 80), SpanTable()
	s.roll(10)
	for n := slices.Index(spans, 48000); spans[n] > 3200; {
		n++
		s.setSpan(spans[n])
		s.roll(2)
	}
	s.roll(10)
	for rit := -30; rit >= -420; rit -= 30 {
		s.PutHalf(Offsets, rit, 0)
		s.roll(1)
	}
	s.roll(ofMain/perFrame - s.film.frames())
	return &s.film
}

// frames is how many of the main unit's it has.
func (f *Film) frames() (n int) {
	for _, s := range f.steps {
		n += s.ms / perFrame
	}
	return n
}

// stockPages is the menu of V1.81: a setting has the whole screen, and somebody looks for one.
func stockPages(t testing.TB) *Film {
	film, h, polls := &Film{}, emu.NewHead(t, "head"), 0
	h.OnDelay = func(int) {}
	const each, pages = 24, 9 // of its looks at the knobs, for a page. The tenth is the version, and here is no main unit that has one
	h.Stub(pollKnob, func([4]int) int {
		switch polls++; {
		case polls == each*(pages+1): // it does not see the first key
			h.Halt()
		case polls%each == each-8:
			film.add(h.Look(), 1) // the page is complete
		case polls%each == each-7:
			h.Put(emu.Keys, KeyNext)
		case polls%each == 0:
			h.Put(emu.Keys, 0)
		}
		return 0
	})
	h.Go(stockMenuAt, h.Enter())
	for n := range film.steps {
		film.steps[n].ms = ofMenu / pages
	}
	return film.until(t, ofMenu)
}

// inMenu is the film of the site, and as long as the one beside it.
func inMenu(t testing.TB) *Film { return favorites(t).until(t, ofMenu) }

// oneBand draws the SWR of a band, and then somebody looks along the curve.
func oneBand(t testing.TB) *Film {
	film, s := &Film{}, NewSweeps(t, dipole)
	s.DialIs(7_061_500)
	s.After = func() {
		if s.Ms%85 == 0 {
			film.add(s.Look(), 85)
		}
	}
	look := func(ms int) Act { return Do(func() { film.add(s.Look(), ms) }) }
	acts := []Act{look(900), sweepKey, look(900)}
	for _, way := range []struct{ clicks, times int }{{1, 22}, {-1, 44}, {1, 16}} {
		for range way.times {
			acts = append(acts, ByDial(way.clicks), look(85))
		}
		acts = append(acts, look(600))
	}
	s.SweepPage(append(acts, exit)...)
	return film.until(t, ofSweep)
}

// allBands measures them one after the other, as fast as the radio does.
func allBands(t testing.TB) *Film {
	film, s, on := &Film{}, NewSweeps(t, antennaWithTraps), false
	s.DialIs(7_061_500)
	s.After = func() {
		if on && s.Ms%85 == 0 {
			film.add(s.Look(), 85)
		}
	}
	look := func(ms int, then bool) Act { return Do(func() { film.add(s.Look(), ms); on = then }) }
	s.SweepPage(Key(KeyDial), look(900, true), sweepKey, look(900, false), exit)
	return film.until(t, ofSweep)
}

// toDaylight is the main screen, and then somebody turns Daylight on.
func toDaylight(t testing.TB) *Film {
	s := newScene(t, FocusView{View: ViewZero, NoDecoder: true, RIT: 120}, 16000, 0, 80)
	s.roll(24)
	SetDay(s.Head, true)
	s.paint()
	s.wait(80) // the waterfall begins anew
	s.roll(ofDaylight/perFrame - 24)
	return s.film.until(t, ofDaylight)
}

// focusInDaylight is CW Focus there.
func focusInDaylight(t testing.TB) *Film { return answering(t, true) }

// answering is CW Focus: somebody calls, and we answer. The letters come as fast as in the film of the site, and nobody answers without a breath.
func answering(t testing.TB, day bool) *Film {
	s := newScene(t, FocusView{View: FocusThin}, 8000, 0, 0)
	SetDay(s.Head, day)
	s.paint()
	s.wait(80)
	seen := func() { s.film.add(s.Look(), 72) }
	for n := range answer {
		s.talk(answer[n:n+1], -1, 2, seen)
		s.TX, s.Power, s.SWR = false, -1, -1
		s.Levels = s.band.levels(s.span, 0)
		for range 4 {
			s.receive(1)
			seen()
		}
	}
	s.roll((ofContact - s.film.ms()) / perFrame)
	return s.film.until(t, ofContact)
}
