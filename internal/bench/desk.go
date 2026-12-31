// Package bench has radios for the tests, with somebody at the controls, an antenna and a microphone.
package bench

import (
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Keys, as the firmware numbers them. The user calls the knobs by what they do.
const (
	KeyDial   = 0x101
	KeyFilter = 0x102
	KeyVolume = 0x104
	KeyFunc   = 0x21
	KeyPre    = 0x14
	KeyCmp    = 0x12
	KeyNB     = 0x11
	KeyAGC    = 0x24
	KeyVM     = 0x22
	KeyMW     = 0x44
	KeyAB     = 0x42
	KeyPOW    = 0x84
	KeyLock   = 0x81

	// below the screen, in a menu
	KeyPrev = KeyPre
	KeyOK   = KeyCmp // PIN and OPEN, too
	KeyExit = KeyAGC
	KeyNext = KeyVM
)

// Settings of the head.
const (
	Settings   = emu.Settings
	allowed    = 0x20000 // may transmit there
	FuncIsOn   = 0x200071A9
	pollKnob   = 0x08012EA4
	usualPage  = 0x0800BCC0
	powerPage  = 0x0800BF96
	mainPass   = 0x0800D2B8
	everyMs    = 0x0800BFC4
	mostPolls  = 4000
	passesHeld = 110
)

// Desk is the head with someone at the controls; its real main loop looks up keys and knobs.
type Desk struct {
	*emu.Head
	Pictures []*emu.Picture // the screen after each act in a menu
	ready    bool
	acts     []Act
	todo     []step
	open     bool
	polls    int
	next     []func()
}

// NewDesk has a head with these patches, or all of them.
func NewDesk(t testing.TB, patches ...string) *Desk {
	t.Helper()
	return NewDeskIn(t, Usual, patches...)
}

// Usual is how a head starts here.
var Usual = emu.Boot{Mode: 4, Pitch: 700, Freq: 14_025_000}

// NewDeskIn has one that starts like this.
func NewDeskIn(t testing.TB, how emu.Boot, patches ...string) *Desk {
	t.Helper()
	if len(patches) == 0 {
		patches = emu.HeadPatches()
	}
	d := &Desk{Head: emu.NewHeadIn(t, how, patches...)}
	d.Call(mainPass)
	return d
}

// Passes lets the main loop go round so many times, with the 1 ms timer that measures how long a key is held.
func (d *Desk) Passes(n int) {
	d.T.Helper()
	for range n {
		for range 10 {
			d.Call(everyMs)
		}
		d.Call(mainPass)
	}
}

// Press is a key for a moment.
func (d *Desk) Press(key int) { d.T.Helper(); d.PressFor(key, 3) }

// PressFor is a key for so many passes.
func (d *Desk) PressFor(key, passes int) {
	d.T.Helper()
	d.Put(emu.Keys, key)
	d.Passes(passes)
	d.Put(emu.Keys, 0)
	d.Passes(3)
}

// Hold is a key for a second.
func (d *Desk) Hold(key int) { d.T.Helper(); d.PressFor(key, passesHeld) }

// Tune turns the dial.
func (d *Desk) Tune(clicks int) { d.T.Helper(); d.Head.Turn(emu.Dial, clicks); d.Passes(2) }

// Act is something that somebody does in a menu.
type Act func(d *Desk) []step

type step struct {
	do   func() // or nothing: take a picture
	key  bool   // it presses one or lets it go
	look bool
}

var look = step{look: true}

func (d *Desk) keyStep(key int) step {
	return step{do: func() { d.Put(emu.Keys, key) }, key: true}
}

// Key presses one.
func Key(key int) Act {
	return func(d *Desk) []step { return []step{d.keyStep(key), d.keyStep(0), look} }
}

// Turn turns a knob.
func Turn(knob emu.Knob, clicks int) Act {
	return func(d *Desk) []step { return []step{{do: func() { d.Head.Turn(knob, clicks) }}, look} }
}

// KeyAndTurn turns a knob as a key is let go.
func KeyAndTurn(key int, knob emu.Knob, clicks int) Act {
	return func(d *Desk) []step {
		return []step{d.keyStep(key), {do: func() { d.Head.Turn(knob, clicks) }}, look}
	}
}

// TurnBoth turns the filter knob and the dial in the same pass: the others have been read in this pass, but the dial has not.
func TurnBoth(knob emu.Knob, clicks, dial int) Act {
	return func(d *Desk) []step {
		return []step{{do: func() {
			d.Head.Turn(knob, clicks)
			d.next = append(d.next, func() { d.Head.Turn(emu.Dial, dial) })
		}}, look}
	}
}

// Do is something that happens outside of the radio.
func Do(f func()) Act { return func(*Desk) []step { return []step{{do: f}, look} } }

// GoTo is the way to a topic of the menu, by the page of all topics, or to a line, with the dial from where its topic was left.
func GoTo(name string) Act { return func(d *Desk) []step { return append(d.way(name), look) } }

func (d *Desk) way(name string) (way []step) {
	place := d.Read(emu.MenuPlace, 2+len(emu.Topics))
	topic, inside := int(place[0]), place[1] != 0
	to, line := -1, -1
	for n, t := range emu.Topics {
		if t.Name == name {
			to = n
		}
	}
	if to < 0 {
		to, line = emu.FindLine(name)
	}
	dial := func(clicks int) step { return step{do: func() { d.Head.Turn(emu.Dial, clicks) }} }
	if !inside || topic != to || line < 0 {
		if inside {
			way = append(way, d.keyStep(KeyExit), d.keyStep(0))
		}
		way = append(way, dial(to-topic), d.keyStep(KeyOK), d.keyStep(0))
	}
	if line >= 0 {
		way = append(way, dial(line-int(place[2+to])))
	}
	return way
}

// Menu is FUNC, then holding a key that opens a menu, and doing this in it. Keys and knobs are set where the interrupts leave them, and the firmware
// reads them there. The last act has to close it. It returns the screen after each of the others.
func (d *Desk) Menu(key int, acts ...Act) []*emu.Picture {
	d.T.Helper()
	return d.MenuBy(func() { d.Press(KeyFunc); d.Hold(key) }, acts...)
}

// System does it in the system menu, which FUNC opens alone.
func (d *Desk) System(acts ...Act) []*emu.Picture { d.T.Helper(); return d.Held(KeyFunc, acts...) }

// Held does it in the menu that a key opens alone.
func (d *Desk) Held(key int, acts ...Act) []*emu.Picture {
	d.T.Helper()
	return d.MenuBy(func() { d.Hold(key) }, acts...)
}

// MenuBy does it in the menu that opens when somebody does this.
func (d *Desk) MenuBy(open func(), acts ...Act) []*emu.Picture {
	d.T.Helper()
	d.begin(acts)
	open()
	check.That(d.T, d.polls > 0 && !d.open, "the menu did not open")
	return d.Pictures
}

func (d *Desk) begin(acts []Act) {
	if !d.ready {
		d.ready = true
		d.On(pollKnob, d.poll)
		for _, name := range []string{"system_menu", "define_choice", "define_knob"} {
			if d.Has(name) {
				d.On(d.Address(name)&^1, d.opened)
			}
		}
		d.On(powerPage, d.opened) // POW is held; the menu can open that page, too
		d.On(usualPage, d.closed) // the main screen again
	}
	d.acts, d.Pictures, d.polls, d.next = acts, nil, 0, nil
}

func (d *Desk) opened() {
	check.That(d.T, !d.open, "a menu that nobody expected")
	d.open, d.todo, d.polls = true, []step{d.keyStep(0)}, 0
	for _, act := range d.acts {
		d.todo = append(d.todo, act(d)...)
	}
}

func (d *Desk) closed() {
	if d.open {
		check.That(d.T, len(d.todo) == 1 && d.todo[0].look, "it closed too early: %d steps are left", len(d.todo)) // the last key closes it
		d.open = false
	}
}

func (d *Desk) poll() {
	if !d.open || d.Reg(emu.R0) != 2 { // the main dial comes last
		return
	}
	d.polls++
	check.That(d.T, d.polls < mostPolls, "the menu stays open")
	if n := len(d.next); n > 0 {
		d.next[n-1]()
		d.next = d.next[:n-1]
	}
	if d.polls%4 != 0 || len(d.todo) == 0 {
		return
	}
	act := d.todo[0]
	d.todo = d.todo[1:]
	if act.look {
		d.Pictures = append(d.Pictures, d.Look())
		return
	}
	if len(d.todo) > 0 && d.todo[0].look && !act.key && d.Word(emu.Keys) != 0 {
		d.Put(emu.Keys, 0)
	}
	act.do()
}

// RIT is its offset in Hz.
func (d *Desk) RIT() int { return int(int16(d.Half(Settings + 0x54))) }

// XIT is its offset in Hz. An odd number is something that stock left there.
func (d *Desk) XIT() int {
	if twice := int(int16(d.Half(Settings + 0x56))); twice&1 == 0 {
		return twice / 2
	}
	return 0
}

// Freq is that of the dial, in Hz.
func (d *Desk) Freq() int { return d.Word(Settings + 4) }

// MayTransmit says whether the head lets the main unit do it there.
func (d *Desk) MayTransmit() bool { return d.Word(Settings+0x24)&allowed != 0 }
