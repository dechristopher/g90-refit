package bench

import (
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// What the filter knob and the volume knob can do besides their own work, as it is saved.
const (
	On100kHz     = 0
	OnPower      = 2
	OnSpeed      = 3
	OnSpan       = 4
	On10kHz      = 6
	On1kHz       = 7
	OnRIT        = 8
	OnXIT        = 9
	OnWidth      = 10
	OnCenter     = 11
	OnTone       = 12
	OnCWVolume   = 13
	OnLow        = 14
	OnHigh       = 15
	OnNotchPitch = 16
	OnMicGain    = 17
	Functions    = 18
)

// What holding a button can do, or FUNC and then PRE or VM.
const (
	DoBreakIn = 1 + iota
	DoFilterMode
	DoNB
	DoSideband
	DoKeyType
	DoOffsets
	DoSpan
	DoNotch
	DoNotchOnOff
	DoPeak
	DoAutoTune
	DoNR
	DoAutoNotch
	DoCWFocus
	DoSplit
	DoDaylight
	DoLowPower
	DoFavorites
	ButtonFunctions = DoFavorites
)

// FilterKind is the filter mode.
type FilterKind int

// All of them.
const (
	Simple FilterKind = iota
	StockFilters
	EdgeFilters
)

// Byte is how the firmware saves it.
func (k FilterKind) Byte() int { return [...]int{1, 0, 2}[k] }

// TwoView is a head with a function on each knob. Mode is CW, Freq 14.025 MHz and Pitch 700 Hz if they are 0. Mode -1 is LSB.
type TwoView struct {
	Filter, Volume int
	Filters        FilterKind
	Mode, Freq     int
	Pitch          int
	Patches        []string // all, if there are none
}

// Two has a function on each knob. The filter knob has not been pressed, so it sets its own.
type Two struct{ *Knob }

// NewTwo makes one.
func NewTwo(t testing.TB, v TwoView) *Two {
	t.Helper()
	how := Usual
	if v.Mode != 0 {
		how.Mode = max(v.Mode, 0)
	}
	if v.Freq != 0 {
		how.Freq = v.Freq
	}
	if v.Pitch != 0 {
		how.Pitch = v.Pitch
	}
	d := &Two{&Knob{NewDeskIn(t, how, v.Patches...)}}
	d.PutByte(FilterMode, v.Filters.Byte())
	d.Call("mode_chosen", 0) // as its menu does
	d.Call(usualPage)
	words := SavedAs(v.Filter, v.Volume)
	d.Put(OnFilterKnob, words[0])
	d.Put(OnVolumeKnob, words[1])
	d.Put(Latest, -1&^(7<<nearKnobs)|words[2]<<nearKnobs|4<<nearKnobs)
	d.PutByte(FilterActive, 0)
	d.Passes(1)
	return d
}

// FilterActive says whether the filter knob was pressed, so it sets the filter.
const FilterActive = 0x200071A8

// Where the bits are in the word Latest that say whether a button or a knob has one of the first functions, 1, or a later one, 0. Behind them is
// what FUNC and PRE, and FUNC and VM do, and then the low power and the one from before.
const (
	nearButtons = 3
	nearKnobs   = 8
	AfterPre    = 10
	AfterVM     = 15
	LowPower    = 20
	UsualPower  = 25
	NotSaved    = 31 // in each of the last four
)

// SavedAs is what is saved for the two knobs: stock's word, the first of ours, and a bit for each that is 0 from the 17th function on, which are 0,
// 1, ... again. The volume knob has half a byte, in which 15 is a new radio. So its 15th and 16th function are both 14 there, and bit 4 of stock's
// word tells them apart.
func SavedAs(onFilter, onVolume int) [3]int {
	out := [3]int{onFilter, onVolume, 3}
	for n := range 2 {
		if out[n] > OnHigh {
			out[n] -= OnHigh + 1
			out[2] &^= 1 << n
		}
	}
	if onVolume == OnHigh {
		return [3]int{out[0] | 16, OnLow, out[2]}
	}
	return out
}

// Saved are the three of them.
func (d *Two) Saved() [3]int {
	return [3]int{d.Word(OnFilterKnob), d.Word(OnVolumeKnob), d.Uint(Latest) >> nearKnobs & 3}
}

// Filter turns that knob.
func (d *Two) Filter(clicks int) { d.T.Helper(); d.Head.Turn(emu.Filter, clicks); d.Passes(2) }

// Windows are those of all filters, and what is with them.
func (d *Two) Windows() (all [5][28]byte) {
	for n := range all {
		copy(all[n][:], d.Read(d.Word(filterTables+4*n), 28))
	}
	return all
}

// Passband is the width and the center of the CW filter.
func (d *Two) Passband() (width, center int) {
	w := emu.AsWords(d.Read(d.Word(filterTables+4*ClassCW)+12, 8))
	width = w[1] - w[0]
	return width, (w[0] + w[1] - width%100) / 2 // an odd number of 50 Hz steps sits 25 Hz high
}

// CWSound is the tone in Hz, and the volume: stock's part of it, and the cut.
func (d *Two) CWSound() (tone, volume, cut int) {
	w := d.Uint(CWTone)
	return w >> 4 & 0xFFF, w & 15, w >> 20 & 15
}

// PowerOn is stock's own start-up routine, up to where it has read the settings from flash, checked them and used them.
func PowerOn(h *emu.Head) {
	h.T.Helper()
	h.Skip(0x0801315C, 0x08006F68, 0x080072D0, 0x08013130) // hardware
	h.Write(OnVolumeKnob, make([]byte, 39*4))
	h.SetReg(emu.SP, h.Stack)
	h.RunCode(0x0800A494, 0x0800A518)
}

// Save is stock's own routine, as at power-off.
func Save(h *emu.Head) { h.T.Helper(); h.Call(0x0800FD6C) }

// HeldButtons are those with a function, as the settings have them: user define 3, 4, ...
var HeldButtons = []int{KeyMW, KeyAB, KeyPre, KeyCmp, KeyNB}

// ButtonNames are theirs.
var ButtonNames = []string{"MW", "A/B", "PRE", "CMP", "NB"}

// Buttons has something on each button, and logs what they do in stock.
type Buttons struct {
	*Two
	Stock []string
}

// NewButtons has these functions on MW, A/B, PRE, CMP and NB. Missing ones are what older versions left there: 0. Both knobs have the CW speed.
func NewButtons(t testing.TB, v TwoView, on ...int) *Buttons {
	t.Helper()
	v.Filter, v.Volume = or(v.Filter, OnSpeed), or(v.Volume, OnSpeed)
	d := &Buttons{Two: NewTwo(t, v)}
	on = append(slices.Clone(on), make([]int, 5-len(on))...)
	near := d.Uint(Latest)
	for n := range on {
		if on[n] > perButton {
			on[n] -= perButton
			near &^= 1 << (nearButtons + n)
		}
	}
	d.Put(Latest, near)
	d.PutByte(OnVolumeKnob, d.Byte(OnVolumeKnob)|on[2]<<4, on[0]|on[3]<<4, on[1]|on[4]<<4)
	note := func(name string) func() { return func() { d.Stock = append(d.Stock, name) } }
	for at, name := range map[int]string{0x0800CEF4: "MW", 0x0800CC98: "FUNC MW"} { // they wait for keys
		d.Stub(at, func([4]int) int { note(name)(); return 0 })
	}
	for at, name := range map[int]string{0x0800A9F8: "A/B", 0x0800AA34: "FUNC A/B", 0x0800A804: "PRE", 0x0800A89C: "CMP", 0x0800B0D0: "FUNC CMP",
		0x0800B73C: "NB", 0x0800B090: "FUNC NB"} {
		d.On(at, note(name))
	}
	return d
}

// NewButton has a function on one of them.
func NewButton(t testing.TB, key, function int, v TwoView) *Buttons {
	t.Helper()
	on := make([]int, 5)
	on[slices.Index(HeldButtons, key)] = function
	return NewButtons(t, v, on...)
}

// perButton is how many functions fit into half a byte beside 0 and 15. The later ones begin with 1 again, with a bit in Latest that is 0.
const perButton = 14

// OnButtons is what is saved for the five of them, and for the volume knob.
func OnButtons(h *emu.Head) ([]int, int) {
	b, near := h.Read(OnVolumeKnob, 3), h.Uint(Latest)>>nearButtons
	on := []int{int(b[1] & 15), int(b[2] & 15), int(b[0] >> 4), int(b[1] >> 4), int(b[2] >> 4)}
	for n := range on {
		if near>>n&1 == 0 {
			on[n] += perButton
		}
	}
	return on, int(b[0] & 15)
}

// AfterFunc has these on FUNC and PRE, and on FUNC and VM.
func AfterFunc(h *emu.Head, pre, vm int) {
	h.Put(Latest, h.Uint(Latest)&^(NotSaved<<AfterPre|NotSaved<<AfterVM)|pre<<AfterPre|vm<<AfterVM)
}

// Screen is all of it, with a flat spectrum.
func (d *Knob) Screen() *emu.Picture { d.T.Helper(); d.flat(); return d.Look() }

// PopupIcon is what the popup's place looks like with this in it.
func (d *Knob) PopupIcon(title, text string) Icon {
	d.T.Helper()
	ram, screen := d.Read(0x20000000, 0xC000), d.Look()
	d.Write(0x2000B000, []byte(title+"\x00"))
	d.Write(0x2000B010, []byte(text+"\x00"))
	d.Call(0x08009A54, 0x20000224, 0x2000B000, 0x2000B010)
	want := d.Icon()
	d.Write(0x20000000, ram)
	*d.LCD = *screen
	return want
}

// Shows says whether this is in the small window. A bar below it is another matter.
func (d *Knob) Shows(title, text string) bool {
	d.T.Helper()
	now, want := d.Icon(), d.PopupIcon(title, text)
	return slices.Equal(now[:22], want[:22])
}

// MustShow ends the test if it does not.
func (d *Knob) MustShow(title, text string) {
	d.T.Helper()
	check.That(d.T, d.Shows(title, text), "the window does not say %q %q", title, text)
}

const loadSettings = 0x080101A8

// SwitchOffAndOn saves, and starts again without a screen: the RAM is cleared, and then come the settings.
func SwitchOffAndOn(h *emu.Head) {
	h.T.Helper()
	Save(h)
	h.Call(0x0800FF44)
	h.Write(Settings, make([]byte, 0x60))
	h.SetReg(emu.SP, h.Stack)
	h.RunCode(0x08011818, 0x08011842)
	check.Equal(h.T, h.Read(OurSaved, 0x28), make([]byte, 0x28), "the RAM is not clear")
	PowerOn(h)
}
