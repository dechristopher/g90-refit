package bench

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The system menu with real keys and knobs, on a radio that has saved its settings.

// Where the head keeps what is saved: all of stock's words, ours in the settings, and ours beyond them.
const (
	Stored     = 0x20007FD8 // 39 words
	StoredSize = 4 * 39
	OurSaved   = 0x20008880
	Favorites  = OurSaved + 8 // 78 bytes
	Newer      = 0x20008948   // 8 bytes
	Latest     = 0x200097FC   // 4 bytes, see define.go
	More       = Settings + 0x59
	MainNumber = 0x2000567E // the version of the main unit, in every frame from it
)

// Version is the number that the firmware has, like 0x1154.
var Version = sync.OnceValue(func() int {
	n, err := emu.Project().VersionNumber()
	if err != nil {
		panic(err)
	}
	return int(n)
})

// VersionName is that number as people know it, without a V.
var VersionName = sync.OnceValue(func() string {
	name, err := emu.Project().Version()
	if err != nil {
		panic(err)
	}
	return name
})

type savedRadio struct {
	ram, flash []byte
	picture    *emu.Picture
}

var (
	savedOnce  sync.Once
	theSaved   savedRadio
	flashStart = emu.SettingsPage
)

// NewSaved is a head with stock's settings, saved, in the USA.
func NewSaved(t testing.TB) *Desk {
	t.Helper()
	check.NeedsStock(t)
	savedOnce.Do(func() {
		d := NewDesk(t)
		d.Write(emu.WordsPage, slices.Repeat([]byte{0xFF}, StoredSize))
		for _, zero := range []int{Stored, 0x20007FDC, OnFilterKnob, 0x20008068} { // our choices, the region, the filter knob, the clock: -1 would be valid
			d.Write(zero-Stored+emu.WordsPage, make([]byte, 4))
		}
		PowerOn(d.Head)
		d.PutByte(OurSaved+86, 0x80, 0x80) // in the USA, and it has been asked
		d.Call(usualPage)
		d.Passes(5)
		d.Call("keep_ours")
		d.PutByte(0x200098BE, 0) // that is no reason to save more slowly
		d.PutHalf(MainNumber, Version())
		theSaved = savedRadio{d.Read(0x20000000, 0x30000), d.Read(flashStart, 0x1000), d.Look()}
	})
	check.That(t, theSaved.ram != nil, "the radio with saved settings has not started")
	d := NewDesk(t)
	d.Write(0x20000000, theSaved.ram)
	d.Write(flashStart, theSaved.flash)
	*d.LCD = *theSaved.picture
	return d
}

// Close is FUNC, which closes the menu from anywhere.
var Close = Key(KeyFunc)

// ByDial turns the dial, which goes through the lines.
func ByDial(clicks int) Act { return Turn(emu.Dial, clicks) }

// ByKnob turns the filter knob, which changes what is marked.
func ByKnob(clicks int) Act { return Turn(emu.Filter, clicks) }

// ByVolume turns the volume knob, which does the same.
func ByVolume(clicks int) Act { return Turn(emu.Volume, clicks) }

// Times has an act so many times.
func Times(n int, act Act) []Act { return slices.Repeat([]Act{act}, n) }

// Acts puts some of them, and lists of them, into one list.
func Acts(parts ...any) (acts []Act) {
	for _, part := range parts {
		switch p := part.(type) {
		case Act:
			acts = append(acts, p)
		case []Act:
			acts = append(acts, p...)
		case func(*Desk) []step:
			acts = append(acts, p)
		default:
			panic("that is not an act")
		}
	}
	return acts
}

// In does this on a line of the system menu and closes it. The first picture is from before the first act.
func (d *Desk) In(line string, acts ...Act) []*emu.Picture {
	d.T.Helper()
	return d.System(slices.Concat([]Act{GoTo(line)}, acts, []Act{Close})...)
}

// MainLoop goes round once, as main() has it, until it is the main screen again. If the radio asks for the country, it does this then.
func (d *Desk) MainLoop(acts ...Act) (pictures []*emu.Picture, asked bool) {
	d.T.Helper()
	d.begin(acts)
	done := d.Call("is_set_up") != 0 // then it returns at once
	hook := d.On(d.Address("first_start")&^1, func() {
		if !done {
			asked, done = true, true
			d.opened()
		}
	})
	defer hook.Remove()
	d.Call("main_loop_once")
	check.That(d.T, !d.open, "it still asks")
	return d.Pictures, asked
}

// Of the country and the license. A country has bit 7 if it was chosen here, and is not what an older firmware has had there.
const (
	CountryAt    = OurSaved + 86
	LicensedInAt = OurSaved + 87
	SoldInAt     = Stored + 4 // where stock says that the radio was sold
	Chosen       = 0x80
)

// Set turns the filter knob on a line.
func (d *Desk) Set(line string, clicks int) { d.T.Helper(); d.In(line, ByKnob(clicks)) }

// Page opens the menu at a line and reads it.
func (d *Desk) Page(line string) emu.Page { d.T.Helper(); return PageOf(d.T, d.In(line)[0]) }

// Value is what a line has now.
func (d *Desk) Value(line string) string {
	d.T.Helper()
	marked := Marked(d.T, d.In(line)[0])
	check.Equal(d.T, marked.Name, line)
	return marked.Value
}

// PageOf reads one.
func PageOf(t testing.TB, p *emu.Picture) emu.Page {
	t.Helper()
	return emu.Reader{Picture: p, T: t}.Page()
}

// PagesOf reads them.
func PagesOf(t testing.TB, pictures []*emu.Picture) []emu.Page {
	t.Helper()
	out := make([]emu.Page, len(pictures))
	for n, p := range pictures {
		out[n] = PageOf(t, p)
	}
	return out
}

// Marked is the marked line.
func Marked(t testing.TB, p *emu.Picture) emu.Line {
	t.Helper()
	page := PageOf(t, p)
	check.That(t, page.At >= 0, "no line is marked in %s", page.Tab)
	return page.Lines[page.At]
}

// Line is one with this value.
func Line(name, value string) emu.Line { return emu.Line{Name: name, Value: value} }

// AreLines compares the marked lines of some pictures.
func AreLines(t testing.TB, pictures []*emu.Picture, want ...emu.Line) {
	t.Helper()
	check.Equal(t, Map(pictures, func(p *emu.Picture) emu.Line { return Marked(t, p) }), want)
}

// Values are those of the marked lines.
func Values(t testing.TB, pictures []*emu.Picture) []string {
	t.Helper()
	return Map(pictures, func(p *emu.Picture) string { return Marked(t, p).Value })
}

// ListOf reads one of choices.
func ListOf(t testing.TB, p *emu.Picture) emu.List {
	t.Helper()
	return emu.Reader{Picture: p, T: t}.Choices()
}

// TopicsOf reads the page of all topics.
func TopicsOf(t testing.TB, p *emu.Picture) emu.Overview {
	t.Helper()
	return emu.Reader{Picture: p, T: t}.Topics()
}

// Told is the part of the help in this color, line by line.
func Told(p emu.Page, ink uint16) []string {
	out := []string{}
	for _, line := range p.Help {
		if line.Ink == ink {
			out = append(out, line.Text)
		}
	}
	return out
}

// Told is the same for a line that the menu opens with, in one piece.
func (d *Desk) Told(line string, ink uint16) string {
	d.T.Helper()
	return strings.Join(Told(d.Page(line), ink), " ")
}

// Kept is what a menu can change.
type Kept struct{ Stock, Settings, Ours, Newer, Latest []byte }

// Kept has all of it, and looks whether stock's words are in the flash.
func (d *Desk) Kept() Kept {
	d.T.Helper()
	k := Kept{d.Read(Stored, StoredSize), d.Read(Settings, 0x60), d.Read(OurSaved, 0x80), d.Read(Newer, 8), d.Read(Latest, 4)}
	check.Equal(d.T, d.Saved().Part(0, StoredSize/4), k.Stock, "what is in the flash")
	return k
}

// Since says which bytes have changed: their addresses and new values.
func (k Kept) Since(before Kept) map[int]byte {
	out := map[int]byte{}
	for _, part := range []struct {
		at       int
		old, new []byte
	}{{Stored, before.Stock, k.Stock}, {Settings, before.Settings, k.Settings}, {OurSaved, before.Ours, k.Ours}, {Newer, before.Newer, k.Newer},
		{Latest, before.Latest, k.Latest}} {
		for n, b := range part.new {
			if b != part.old[n] {
				out[part.at+n] = b
			}
		}
	}
	return out
}

// MenuLine is a line of the menu with its topic.
type MenuLine struct{ Topic, Name string }

// MenuLines are all of them, in their order.
var MenuLines = func() (out []MenuLine) {
	for _, topic := range emu.Topics {
		for _, name := range topic.Lines {
			out = append(out, MenuLine{topic.Name, name})
		}
	}
	return out
}()

// OffAndOn is stock's own saving when it is switched off, then from the start, on a radio with a screen.
func (d *Desk) OffAndOn() *Desk {
	d.T.Helper()
	SwitchOffAndOn(d.Head)
	next := NewSaved(d.T)
	next.PutPages(d.Pages())
	next.Call(loadSettings)
	next.Passes(3)
	return next
}
