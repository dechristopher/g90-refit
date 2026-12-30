package power

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// CW Focus, when the radio is switched on and off, and by day.

func TestCWFocusByDay(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Hear("CQ CQ DE K1ABC")
	f.Volume(1)
	f.Frame()
	night := byDay(f.Look())
	f.PutByte(Newer, 1)
	f.Call("use_daylight")
	f.PutByte(FocusRAM, 0)
	f.Call(paint)
	letters := 0
	for y, row := range f.LCD {
		for x, c := range row {
			own := y >= FocusTop && x >= FocusLeft && x <= FocusRight // the waterfall and the text have colors of their own: tests/screen
			check.That(t, own || c == night[y][x], "%d, %d is %04x by day, and not %04x", x, y, c, night[y][x])
			if own && y >= 96 {
				check.Equal(t, c == 0xFFFF, night[y][x] == 0xFFFF, "%d, %d is paper", x, y)
				if c != 0xFFFF {
					letters++
				}
			}
		}
	}
	check.That(t, letters > 100, "only %d pixels of the text", letters) // the same letters
}

// When the radio is switched off, power-head paints the screen once more to keep it.
func TestThePictureThatCollapsesIsCWFocus(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		view         FocusView
		filter, send bool
	}{"large": {}, "thin": {view: FocusView{View: FocusThin}}, "no text": {view: FocusView{NoDecoder: true, View: FocusThin}},
		"filter": {view: FocusView{View: FocusThin}, filter: true}, "sending": {view: FocusView{View: FocusThin}, send: true}} {
		check.Each(t, name, func(t *testing.T) {
			f, r := NewFocus(t, c.view), emu.Rand(8)
			f.Station = 30
			for range 60 {
				for x := range f.Levels {
					f.Levels[x] = r.IntN(37)
				}
				f.Frame()
			}
			f.HearOwn("CQ CQ DE K1ABC")
			if c.filter {
				f.Press(KeyFilter)
				f.Filter(2)
			}
			f.TX = c.send
			f.Frames(3)
			want := nextFrame(f.Head)
			same := alike(keepOnly(f.Head), want)
			if c.filter { // power-head closes stock's window, and draws the icon anew
				check.That(t, same > 0.97, "only %.3f of it", same)
			} else {
				check.Equal(t, same, 1.0, "the share that is the same")
			}
		})
	}
}

func TestThereIsRoomForTheStackWithCWFocus(t *testing.T) {
	t.Parallel()
	const top = 0x2000C000
	for _, view := range []int{FocusOn, FocusThin} {
		for day := range 2 {
			check.Each(t, fmt.Sprint(view, " ", day), func(t *testing.T) {
				f := NewFocus(t, FocusView{View: view})
				h := f.Head
				f.Hear("CQ CQ DE K1ABC")
				f.Volume(1)
				h.PutByte(Newer, day)
				h.Call("use_daylight")
				h.Write(stackTop, bytes.Repeat([]byte{0xA5}, top-stackTop))
				choose(h, crt, crt)
				h.Stack = top - 0x100 // the main loop's own share
				h.Skip(lightPin)
				newFilm(h, 1)
				h.Call("switch_off")
				free := slices.IndexFunc(h.Read(stackTop, top-stackTop), func(b byte) bool { return b != 0xA5 })
				check.That(t, free > 600, "only %d bytes are free", free)
			})
		}
	}
}

func TestTheLightComesUpOnCWFocus(t *testing.T) {
	t.Parallel()
	a, h := arrive(t, arrivalView{focus: true})
	check.Equal(t, h.Byte(InView), 1)
	check.Equal(t, a.end().width, lightFor(80))
	for _, m := range a.after() {
		if m.width == 0 {
			check.That(t, m.ms-a.cleared < 200, "it is still dark after %.0f ms", m.ms-a.cleared)
			continue
		}
		r := emu.Reader{Picture: m.picture, T: t}
		check.Equal(t, r.Text(51, 2, 5, emu.Small).Text, "15WPM")
		check.Equal(t, r.Text(117, 2, 5, emu.Small).Text, " 4.8V")
		check.That(t, !m.picture.Blank(0, 0, 17, 17), "the first tile is not there")
	}
}
