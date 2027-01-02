package emu

// #include "fast.h"
import "C"

import (
	"bytes"
	"fmt"
	"slices"
	"sync"
	"testing"
	"unsafe"
)

// Picture is what the screen shows, as rows of colors of 16 bits: blue in the lowest 5 bits, then 6 of green and 5 of red.
type Picture [HEIGHT][WIDTH]uint16

// HEIGHT and WIDTH are those of the screen.
const (
	HEIGHT = int(C.HEIGHT)
	WIDTH  = int(C.WIDTH)
)

// Keys is where the firmware has the key that is pressed.
const Keys = 0x200081F0

// Knob is where the firmware counts the clicks of a knob.
type Knob int

const (
	Volume Knob = 0x200003B4
	Filter Knob = 0x20000390
	Dial   Knob = 0x2000036C
)

// Head is the head unit with its LCD, buttons and knobs. The firmware's own graphics library draws; LCD is what it sent.
type Head struct {
	*Machine
	LCD     *Picture
	OnDelay func(ms int)               // when the firmware waits
	OnFlash func(at int, words []byte) // when it erases or writes some: see Flash
	Main    int                        // the version that the main unit has in its frames. 0 = stock
	screen  *C.Screen
}

// Boot is how a head starts.
type Boot struct{ Mode, Pitch, Freq int }

type booted struct {
	ram, flash []byte
	picture    Picture
}

var (
	starts    = map[string]func() booted{} // RAM, saved settings and picture after start-up, which takes a second
	startLock sync.Mutex
)

// NewHead is a head that has started in CW on 14.025 MHz.
func NewHead(t testing.TB, names ...string) *Head {
	t.Helper()
	return NewHeadIn(t, Boot{Mode: 4, Pitch: 700, Freq: 14_025_000}, names...)
}

// NewHeadIn is one that starts like this.
func NewHeadIn(t testing.TB, how Boot, names ...string) *Head {
	t.Helper()
	key := fmt.Sprint(how, names)
	startLock.Lock()
	start := starts[key]
	startLock.Unlock()
	h := bareHead(t, names)
	if start != nil {
		b := start()
		h.Write(0x20000000, b.ram)
		h.Write(0x0803E000, b.flash)
		*h.LCD = b.picture
		return h
	}
	h.start(how)
	b := booted{h.Read(0x20000000, 0x30000), h.Read(0x0803E000, 0x800), *h.LCD}
	startLock.Lock()
	starts[key] = func() booted { return b }
	startLock.Unlock()
	return h
}

// PowerPin are some contacts of the head. This one is open while nobody presses POWER.
const PowerPin, PowerIsUp = 0x40010808, 4

func bareHead(t testing.TB, names []string) *Head {
	m := New(t, names...)
	h := &Head{Machine: m, OnDelay: func(int) {}, screen: own[C.Screen](m)}
	h.OnFlash = h.Write
	h.screen.window = [4]C.int32_t{0, C.int32_t(WIDTH - 1), 0, C.int32_t(HEIGHT - 1)}
	h.LCD = (*Picture)(unsafe.Pointer(&h.screen.lcd))
	h.must(C.screen_on(m.uc, h.screen))
	h.must(C.forget_all(m.uc))
	h.PutHalf(PowerPin, PowerIsUp)
	h.Stub(0x0800A464, func(r [4]int) int { h.OnDelay(r[0]); return 0 })
	h.Stub(0x08005404, func([4]int) int { return 0 }) // flash: unlock, lock, erase page, write word
	h.Stub(0x0800541C, func([4]int) int { return 0 })
	h.Stub(0x0800542C, func(r [4]int) int { h.OnFlash(r[0], Erased); return 0 })
	h.Stub(0x080054F8, func(r [4]int) int { h.OnFlash(r[0], Words(r[1])); return 0 })
	return h
}

func (h *Head) start(how Boot) {
	h.Call(0x08017280) // start the graphics library, clear the screen
	h.Call(0x0801720C)
	h.Write(0x0803E38C, bytes.Repeat([]byte{0xFF}, 0x474)) // stock erases the page of its settings and does not fill it
	h.Call(0x080101A8)                                     // settings: flash is empty, so the stock defaults
	for _, vfo := range []int{0x04, 0x14} {
		h.Put(Settings+vfo, how.Freq)
		h.PutByte(Settings+vfo+4, 0, how.Mode)
	}
	h.Put(Settings+0x24, 0x30000) // break-in on, inside a band
	h.Put(Settings+0x50, h.Word(Settings+0x50)&^0xFFF0|how.Pitch<<4)
	h.Call(0x0800BCC0) // draw the main screen
}

// Look is a copy of what the screen shows.
func (h *Head) Look() *Picture { p := *h.LCD; return &p }

func (h *Head) looked() {
	if h.screen.wrong != 0 {
		h.T.Helper()
		h.T.Fatal("the screen would not take that")
	}
}

// Call is as for every Machine, but also looks whether the screen took everything.
func (h *Head) Call(where any, args ...int) int {
	h.T.Helper()
	defer h.looked()
	return h.Machine.Call(where, args...)
}

// Interrupt does, too.
func (h *Head) Interrupt(where any, args ...int) int {
	h.T.Helper()
	defer h.looked()
	return h.Machine.Interrupt(where, args...)
}

// Clock is time that passes with the code and the pixels.
type Clock struct {
	c *C.Clock
	m *Machine
}

// Clock calls changed for every new ms, which it writes to ticks before. slower: than the real one, 1 is the same.
func (h *Head) Clock(changed func(ms int), ticks int, slower float64) Clock {
	c := own[C.Clock](h.Machine)
	c.slower, c.at, c.ticks, c.who = C.double(slower), -1, C.uint32_t(ticks), h.handle(changed)
	h.screen.clock = c
	h.must(C.clock_on(h.uc, c))
	h.must(C.forget_all(h.uc))
	return Clock{c, h.Machine}
}

// Add lets time pass.
func (c Clock) Add(us float64) { C.clock_add(c.m.uc, c.c, C.double(us)) }

// Us is the time now.
func (c Clock) Us() float64 { return float64(c.c.us) }

// SetSlower changes how much slower it is.
func (c Clock) SetSlower(slower float64) { c.c.slower = C.double(slower) }

// RGB has the colors as 0 to 255.
func RGB(color uint16) [3]int {
	c := int(color)
	return [3]int{(c & 31) * 255 / 31, (c >> 5 & 63) * 255 / 63, (c >> 11) * 255 / 31}
}

// Turn turns a knob by so many clicks.
func (h *Head) Turn(knob Knob, clicks int) { h.Put(int(knob), h.Word(int(knob))+clicks) }

// Spectrum is one frame from the main unit, then the stock screen update.
func (h *Head) Spectrum(levels []int) { h.SpectrumAt(levels, false, 0) }

// FromMain is the word of its frame that has the version of the main unit.
func (h *Head) FromMain() int {
	if h.Main == 0 {
		return 0x0181 << 16
	}
	return h.Main << 16
}

// SpectrumAt is one while transmitting, or with the picture for another place.
func (h *Head) SpectrumAt(levels []int, transmit bool, place int) {
	h.T.Helper()
	sends, bit := 0, 0
	if transmit {
		sends, bit = 0x40000000, 1
	}
	h.PutHalf(0x200056A8, levels...)
	h.Put(0x20005688, place)
	h.Put(0x20005678, 0x3000A0C8, h.FromMain()|0x10, sends)
	h.PutByte(0x20000334, 1)
	h.PutByte(0x200071C7, bit)
	h.Call(0x0800C170)
}

// Topic is a page of the menu.
type Topic struct {
	Name  string
	Lines []string
}

// Topics are all of them.
var Topics = []Topic{{"Favorites", nil},
	{"Receive", []string{"AGC", "RF Gain", "PRE/ATT", "Filter Mode", "Filter Width", "Filter Center", "Filter Low", "Filter High", "Squelch"}},
	{"Noise", []string{"Digital NR", "Auto Notch", "Notch", "Notch Pitch", "Notch Width", "Notch Follow", "Peak Filter", "Peak Width",
		"Noise Blanker", "NB Level", "NB Width"}},
	{"CW", []string{"Speed", "CW Message", "CW Tone", "CW Volume", "Sidetone", "Break-In", "BK Delay", "RX Delay", "CW Focus", "CW Decoder",
		"Decoder Style", "Text Color", "Key Type", "Iambic Mode", "Dah Ratio", "Side Jack", "Key Debounce", "Stuck Key"}},
	{"Voice", []string{"Mic Gain", "Compressor", "Clean TX", "Voice Message", "VOX", "VOX Gain", "VOX Delay", "Anti-VOX", "Mic Input", "AUX IN Volume",
		"AUX OUT Volume"}},
	{"Transmit", []string{"Power", "Low Power", "Tuner", "SWR Sweep", "SWR Limit", "TX Limit", "FM Tone", "FM Shift",
		"FM Deviation", "Country", "License"}},
	{"Tuning", []string{"RIT", "XIT", "Split", "Fast Dial", "Dial Returns", "Band Stack", "Separate VFOs"}},
	{"Display", []string{"Span", "Averaging", "Contrast", "Palette", "VFO Scroll", "Recenter", "Daylight", "Backlight", "Dim After"}},
	{"Buttons", []string{"KNOB", "VOL", "MW", "A/B", "PRE", "CMP", "NB", "F+PRE", "F+VM", "Mic Up/Dn", "Mic F1", "Mic F2"}},
	{"System", []string{"Battery", "Low Batt Power", "De-FUNC", "FUNC Wink", "Power On", "Power Off", "Power Beep", "RCLK Tune", "Version"}}}

// FindLine says where a line of the menu is.
func FindLine(name string) (topic, line int) {
	for n, topic := range Topics {
		if at := slices.Index(topic.Lines, name); at >= 0 {
			return n, at
		}
	}
	panic("the menu has no line " + name)
}

// MenuPlace is where the menu is: topic, inside, the line of each topic.
const MenuPlace = 0x2000891C

// Act is something that a script does in the menu.
type Act struct {
	key, clicks int
	look        bool
}

// Press is a key, pressed and let go. Clicks turns the filter knob. TakePicture has one of the screen.
func Press(key int) Act { return Act{key: key} }

// Clicks turns the filter knob.
func Clicks(n int) Act { return Act{clicks: n} }

// TakePicture has one of the screen.
var TakePicture = Act{look: true}

// SystemMenu opens the menu at this line and does this in it. It returns the pictures.
func (h *Head) SystemMenu(line string, script ...Act) (pictures []*Picture) {
	h.T.Helper()
	topic, at := FindLine(line)
	h.PutByte(MenuPlace, topic, 1)
	h.PutByte(MenuPlace+2+topic, at) // the tests of the menu go there with the knobs
	h.Put(Keys, 0x21)                // FUNC has opened it and is let go now
	todo := []func() int{func() int { h.Put(Keys, 0); return 0 }, nil}
	for _, act := range script {
		switch {
		case act.look:
			todo = append(todo, func() int { pictures = append(pictures, h.Look()); return 0 }, nil)
		case act.key != 0:
			todo = append(todo, func() int { h.Put(Keys, act.key); return 0 }, func() int { h.Put(Keys, 0); return 0 }, nil)
		default:
			todo = append(todo, func() int { return act.clicks }, nil)
		}
	}
	polls := 0
	h.Stub(0x08012EA4, func(r [4]int) int {
		if r[0] != 1 {
			return 0
		}
		if polls++; polls >= 100+20*len(script) {
			h.T.Fatal("the menu stays open")
		}
		if polls%3 != 0 || len(todo) == 0 {
			return 0
		}
		act := todo[0]
		todo = todo[1:]
		if act == nil {
			return 0
		}
		return act()
	})
	h.Call(0x08010F18)
	if len(todo) != 1 {
		h.T.Fatalf("%d steps of the script are left", len(todo))
	}
	return pictures
}
