package bench

import (
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Of the volume knob.
const (
	VolumeBits  = 0xF00FF // of the word with the volume: stock's step, and our cut
	VolumeSteps = 39
	volumeSet   = 0x200071A4 // bit 6: the word has changed

	OnFilterKnob = 0x20007FEC // what User Define and User Define 2 are, as they are saved
	OnVolumeKnob = 0x20007FD8
	PopupOf      = 0x200071B0 // the function that has the popup and the dial, or 0

	BarGray  = 0x4208
	BarHalf  = 0x8410 // the knob has its second function
	BarWhite = 0xFFFF
)

// Knob is someone at the volume knob.
type Knob struct{ *Desk }

// NewKnob has a head with these patches, or all of them.
func NewKnob(t testing.TB, patches ...string) *Knob { t.Helper(); return &Knob{NewDesk(t, patches...)} }

// Volume turns the knob.
func (d *Knob) Volume(clicks int) { d.T.Helper(); d.Head.Turn(emu.Volume, clicks); d.Passes(2) }

// VolumeWord is the one with the volume, and some other settings.
func (d *Knob) VolumeWord() int { return d.Uint(Settings + AtVolume) }

// SetVolumeWord changes it as the firmware does.
func (d *Knob) SetVolumeWord(value int) {
	d.Put(Settings+AtVolume, value)
	d.Put(volumeSet, d.Word(volumeSet)|0x40)
}

// Bar is how many of the 51 pixels in the middle of the volume bar are lit, and in which color.
type Bar struct {
	Lit   int
	Color uint16
}

// LitBar is one like this.
func LitBar(lit int, color uint16) Bar { return Bar{lit, color} }

// Bar reads it.
func (d *Knob) Bar() Bar {
	d.T.Helper()
	d.flat()
	row := d.LCD[17][107:158]
	end := row[len(row)-1]
	lit := Count(row, func(c uint16) bool { return c != end })
	if lit == 0 && row[0] != BarGray {
		lit = len(row)
	}
	for n, c := range row {
		check.That(d.T, c == row[0] || n >= lit && c == end, "the bar has more than two parts: %x", row)
	}
	return Bar{lit, row[0]}
}

func (d *Knob) flat() {
	levels := make([]int, 160)
	for n := range levels {
		levels[n] = 3
	}
	d.Spectrum(levels)
}

// Phones says whether the sound goes there.
func (d *Knob) Phones() bool { return d.Word(Settings+AtFlags)&4 != 0 }

// Icon is the part of the screen with the filter, where popups are, too.
type Icon [30][54]uint16

// Icon copies it.
func (d *Knob) Icon() (icon Icon) {
	d.T.Helper()
	d.flat()
	for y := range icon {
		copy(icon[y][:], d.LCD[22+y][106:])
	}
	return icon
}

// Config is all that the head sends.
func (d *Knob) Config() Config { return d.Read(Settings, 0x60) }

// Ms lets some time pass.
func (d *Knob) Ms(ms int) {
	d.T.Helper()
	for range ms {
		d.Call(everyMs)
	}
	d.Passes(2)
}

// Choose is a function for a knob, in its menu: the dial by so many clicks, then OK or EXIT. It returns the picture before that.
func (d *Desk) Choose(knob, clicks, key int) *emu.Picture {
	d.T.Helper()
	acts := []Act{Turn(emu.Dial, clicks), Key(key)}
	if knob == KeyFilter { // this one opens it without FUNC
		return d.Held(knob, acts...)[0]
	}
	return d.Menu(knob, acts...)[0]
}

// Changes are the bytes of the settings that differ.
func Changes(now, before Config) map[int]byte {
	out := map[int]byte{}
	for n := range now {
		if now[n] != before[n] {
			out[n] = now[n]
		}
	}
	return out
}
