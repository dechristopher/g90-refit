package pictures

import (
	"fmt"
	"image"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/emu"
)

var (
	sweepKey = Key(KeyOK)
	exit     = Key(KeyExit)
	dipole   = NewDipole(7.12e6, DipoleView{Quality: 14, Ohms: 56}) // for 40 m
)

const (
	stockMenuAt = 0x08010F18
	pollKnob    = 0x08012EA4 // it asks for a knob
)

// screens are the pictures of the radio, by the names that they have in docs/images.
var screens = []struct {
	name string
	draw func(t testing.TB) *emu.Picture
}{
	{"stock-main", stock},
	{"refit-main", func(t testing.TB) *emu.Picture {
		return view{span: 3200, frames: 83, focus: FocusView{View: ViewZero, NoDecoder: true, RIT: -420}}.draw(t) // there is a station
	}},
	{"zoom", func(t testing.TB) *emu.Picture { return view{span: 1600, focus: usual}.draw(t) }},
	{"stock-menu", stockMenu},
	{"refit-menu", func(t testing.TB) *emu.Picture { return menu(t, GoTo("Break-In")) }},
	{"refit-menu-topics", func(t testing.TB) *emu.Picture { return menu(t, GoTo("RIT"), exit) }},
	{"cw-focus", func(t testing.TB) *emu.Picture { return view{span: 8000, frames: 70, letters: inReport}.draw(t) }},
	{"cw-focus-big", func(t testing.TB) *emu.Picture {
		return view{span: 8000, frames: 50, letters: inReport + 10, focus: FocusView{View: FocusOn}}.draw(t)
	}},
	{"transmit", func(t testing.TB) *emu.Picture { return view{send: true, focus: usual}.draw(t) }},
	{"fm-repeater", repeater},
	{"swr-band", func(t testing.TB) *emu.Picture {
		return sweep(t, dipole, 7_061_500, sweepKey)
	}},
	{"swr-bands", func(t testing.TB) *emu.Picture { return sweep(t, antennaWithTraps, dial, Key(KeyDial), sweepKey) }},
	{"daylight", func(t testing.TB) *emu.Picture {
		return view{span: 8000, frames: 70, letters: inReport, day: true}.draw(t)
	}},
	{"start", start},
	{"daylight-usual", func(t testing.TB) *emu.Picture {
		return view{day: true, focus: FocusView{View: ViewZero, NoDecoder: true, RIT: 120}}.draw(t)
	}},
	{"contrast", func(t testing.TB) *emu.Picture { return view{contrast: new(2), focus: noText}.draw(t) }},
	{"contrast-stock", func(t testing.TB) *emu.Picture { return view{contrast: new(0), focus: noText}.draw(t) }},
	{"window", func(t testing.TB) *emu.Picture {
		return view{focus: usual, then: func(r *radio) { r.Press(KeyPOW); r.Tune(9); r.receive(1) }}.draw(t)
	}},
}

// dark is daylight-usual without Daylight. Only the site of the flasher has it.
var dark = view{focus: FocusView{View: ViewZero, NoDecoder: true, RIT: 120}}

var (
	usual  = FocusView{View: ViewZero, NoDecoder: true}
	noText = FocusView{View: FocusThin, NoDecoder: true}
	// inReport is where K4SWL is sending the report.
	inReport = lettersOf(3) + 14
)

// OnPage are those that the site of the flasher shows.
var OnPage = []string{"stock-main", "refit-main", "contrast-stock", "contrast", "stock-menu", "refit-menu", "dark", "daylight-usual", "cw-focus", "cw-focus-big",
	"daylight", "start", "swr-band", "swr-bands", "transmit", "fm-repeater"}

// Screens are the names of these pictures.
func Screens() []string {
	var out []string
	for _, s := range screens {
		out = append(out, s.name)
	}
	return out
}

// Screen draws one of them, in a frame like that of the radio.
func Screen(t testing.TB, name string) image.Image {
	t.Helper()
	return inFrame(Plain(t, name))
}

// Plain is the same without a frame, a pixel for a pixel.
func Plain(t testing.TB, name string) image.Image {
	t.Helper()
	if name == "dark" {
		return toImage(dark.draw(t))
	}
	n := slices.Index(Screens(), name)
	if n < 0 {
		t.Fatal(fmt.Sprint("there is no picture ", name))
	}
	return toImage(screens[n].draw(t))
}

// view is the main screen or CW Focus, as FocusView has it, in thin letters if that says nothing. 80 frames of 16 kHz if these are 0.
type view struct {
	focus        FocusView
	span, frames int
	letters      int // of the contact, before the last frames
	contrast     *int
	send, day    bool
	then         func(r *radio)
}

func (v view) draw(t testing.TB) *emu.Picture {
	t.Helper()
	if v.focus.View == 0 {
		v.focus.View = FocusThin
	}
	r := newRadio(t, v.focus)
	r.setSpan(orElse(v.span, 16000))
	r.palette(0)
	if v.contrast != nil {
		r.contrast(*v.contrast)
	}
	if v.day {
		SetDay(r.Head, true)
		r.paint()
	}
	r.contact(v.letters, 1, func() {})
	r.receive(orElse(v.frames, 80))
	if v.send {
		r.TX, r.Power, r.SWR = true, 100, 3
		r.Levels = carrier(true)
		r.Frames(8)
	}
	if v.then != nil {
		v.then(&r)
	}
	return r.Look()
}

func orElse(v, usual int) int {
	if v == 0 {
		return usual
	}
	return v
}

// repeater is one on 10 m, which somebody is talking through.
func repeater(t testing.TB) *emu.Picture {
	t.Helper()
	r := onRepeater(t)
	for n := range 80 {
		r.Levels = r.band.inFM(r.span, loudness(n))
		r.Frame()
	}
	return r.Look()
}

// onRepeater is a radio that is ready to talk through one.
func onRepeater(t testing.TB) radio {
	t.Helper()
	const hz = 29_640_000
	r, tone := newRadio(t, usual), slices.Index(CTCSS, 100)+1
	r.Version = Version()
	vfo := Settings + 16*(r.Byte(Settings+0x36)&1)
	r.Put(vfo+AtFreq, hz)
	r.PutByte(vfo+AtMode, FM)
	r.Put(otherVFO, 28_400_000)
	r.PutHalf(OurSaved+84, tone|WideFM|Shifted)
	r.palette(0)
	r.setSpan(48000)
	r.paint()
	r.TX, r.Power, r.SWR, r.Signal = false, -1, -1, 256-79
	return r
}

// stock is the same band as V1.81 shows it.
func stock(t testing.TB) *emu.Picture {
	t.Helper()
	look, next := onStock(t)
	for range 40 {
		next()
	}
	return look()
}

// onStock is such a radio. next: a frame from the main unit.
func onStock(t testing.TB) (look func() *emu.Picture, next func()) {
	t.Helper()
	h, b := emu.NewHeadIn(t, emu.Boot{Mode: CW, Pitch: 600, Freq: dial}, "head"), newBand()
	h.Put(otherVFO, other)
	h.Put(Redraw, 0x3FFF)
	h.Call(usualScreen)
	return h.Look, func() {
		h.PutHalf(0x200056A8, b.levels(48000, 0)...)
		h.Put(PlaceIn, 0)
		h.PutByte(FromMain, 256-73, 0, 0, 132)
		h.PutHalf(FromMain+4, 0, 0x181)
		h.Put(FromMain+8, 0)
		h.PutByte(0x20000334, 1)
		h.PutByte(0x200071C7, 0)
		h.Call(0x0800C170)
	}
}

// stockMenu is the system menu of V1.81, on the line for the backlight.
func stockMenu(t testing.TB) (seen *emu.Picture) {
	t.Helper()
	h, polls := emu.NewHead(t, "head"), 0
	h.Stub(pollKnob, func([4]int) int {
		if polls++; polls > 30 && seen == nil {
			seen = h.Look()
			h.Halt()
		}
		return 0
	})
	h.Go(stockMenuAt, h.Enter())
	return seen
}

func menu(t testing.TB, acts ...Act) *emu.Picture {
	t.Helper()
	seen := NewSaved(t).System(append(acts, Close)...)
	return seen[len(seen)-1]
}

// sweep is the page of the sweep after the last of these acts.
func sweep(t testing.TB, antenna AntennaOf, hz int, acts ...Act) *emu.Picture {
	t.Helper()
	s := NewSweeps(t, antenna)
	s.DialIs(hz)
	return s.SweepPage(append(acts, exit)...)[len(acts)-1]
}

// start is the start-up screen with a callsign, when all of it is there.
func start(t testing.TB) *emu.Picture {
	t.Helper()
	const callsign = "KF1BER"
	h := emu.NewHead(t, emu.HeadPatches()...)
	h.Call(0x08017280)
	h.Call(ClearScreen)
	h.Skip(0x0801315C, 0x08006F68, 0x080072D0, 0x080101A8, 0x08010D40, 0x0800F8E8, 0x08005980, 0x08013114) // the parts of the board
	h.Put(0x2000587C, 0xAA, len(callsign))
	h.Write(0x20005884, append([]byte(callsign), 0))
	h.PutByte(FilterMode, h.Byte(FilterMode)|3<<6) // this start-up screen is that of stock, which does not move
	clock := h.Clock(func(int) {}, HalfMs, 1)
	h.OnDelay = func(ms int) { clock.Add(1000 * float64(ms)) }
	h.SetReg(emu.SP, h.Stack)
	h.RunCode(0x0800A494, 0x0800A640)
	return h.Look()
}
