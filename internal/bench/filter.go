package bench

import (
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Filter classes: the firmware has one filter for each.
const (
	ClassSSB = iota
	ClassDigital
	ClassCW
	ClassAM
	ClassNFM
)

// Of the settings.
const (
	Zoom         = Settings + 0x58
	FilterMode   = Settings + 0x5C // 0 stock, 1 width and center, 2 edges
	CWTone       = Settings + 0x50 // Hz, from bit 4 on
	Offsets      = Settings + 0x54 // RIT, and twice the XIT in the high half
	filterKnob   = 0x0800ABA8
	knobLetGo    = 0x08009B30
	filterTables = 0x20000014
)

// Filters is a head that only has its settings: the main loop does not run.
type Filters struct{ *emu.Machine }

// FilterView is how it starts. Mode and Pitch are CW and 700 if they are 0.
type FilterView struct{ Mode, Pitch, VFO, Simple int }

// Bare is a mode of 0, which is LSB.
const Bare = -1

// NewFilters has these patches, or stock with just "head", with stock's filters.
func NewFilters(t testing.TB, v FilterView, patches ...string) *Filters {
	t.Helper()
	if v.Mode == 0 {
		v.Mode = CW
	}
	if v.Pitch == 0 {
		v.Pitch = 700
	}
	m := &Filters{emu.New(t, patches...)}
	f := make([]byte, 0x60)
	f[0x36], f[9+16*v.VFO] = byte(v.VFO), byte(max(v.Mode, 0))
	copy(f[0x50:], emu.Words(v.Pitch<<4))
	copy(f[0x5C:], emu.Words(v.Simple))
	m.Write(Settings, f)
	m.Call(0x08008D14)
	return m
}

// Quiet makes the function that shows the filter do nothing.
func (m *Filters) Quiet() { m.Stub(knobLetGo, func([4]int) int { return 0 }) }

// NewSimple has our filter modes, and a knob that was pressed.
func NewSimple(t testing.TB, v FilterView) *Filters {
	t.Helper()
	m := NewFilters(t, v, "filter-head")
	m.Quiet()
	m.Knob(0) // the first press only activates it
	check.Equal(t, m.Byte(0x200071A8), 1)
	return m
}

// Knob turns the filter knob by one event, or presses it with 0.
func (m *Filters) Knob(clicks int) { m.T.Helper(); m.Call(filterKnob, clicks) }

// KnobTimes does it so many times.
func (m *Filters) KnobTimes(times, clicks int) {
	m.T.Helper()
	for range times {
		m.Knob(clicks)
	}
}

// Table is where the firmware has the filter of a class.
func (m *Filters) Table(class int) int { return m.Word(filterTables + 4*class) }

// Windows are both of a class, and what is before them.
func (m *Filters) Windows(class int) []int { return emu.AsWords(m.Read(m.Table(class), 28)) }

// SetWindows changes them: both the same, or two.
func (m *Filters) SetWindows(class int, edges ...int) {
	if len(edges) == 2 {
		edges = append(edges, edges...)
	}
	m.Put(m.Table(class)+12, edges...)
}

// Edges are those of the filter in Hz, for CW from the dial. Both of stock's windows have to be the same.
func (m *Filters) Edges(class int) [2]int {
	m.T.Helper()
	w := m.Windows(class)
	check.Equal(m.T, [2]int(w[3:5]), [2]int(w[5:7]), "the two windows")
	return [2]int(w[3:5])
}

// Label is the text of the filter's button.
func (m *Filters) Label(selected bool) string {
	style := 0x080201F8
	if selected {
		style = 0x080201FC
	}
	m.Call("icon_label", 0x2000B000, style, 1234)
	return m.Text(0x2000B000)
}

// Sent is a frame for the main unit from the real frame builder.
func (m *Filters) Sent() []byte {
	var frame []byte
	m.Stub(0x080137D8, func(r [4]int) int { frame = m.Read(r[0], r[1]); return 0 })
	m.PutByte(m.Word(0x0800FBB8), 1) // enable, state, busy
	m.Put(m.Word(0x0800FBBC), 0)
	m.PutByte(m.Word(0x0800FBC0), 0)
	m.Stub(0x0800E674, func([4]int) int { return 0 })
	m.Call(0x0800F914)
	return frame
}

// Heard are the edges in Hz that a frame has for the main unit.
func Heard(frame []byte) [2]int {
	vfo := 16 * int(frame[0x36]&1)
	return [2]int{50 + 50*int(frame[0x0D+vfo]), 50 + 50*int(frame[0x0C+vfo])}
}

// PowerCycle saves with the stock routine's layout, then runs the stock settings loader in a fresh machine.
func (m *Filters) PowerCycle(patches ...string) *Filters {
	m.T.Helper()
	fresh, words := &Filters{emu.New(m.T, patches...)}, 0
	m.Skip(0x08005404, 0x0800542C, 0x0800541C) // flash unlock, erase, lock
	h := m.Stub(0x080054F8, func(r [4]int) int { fresh.Put(r[0], r[1]); words++; return 0 })
	m.Call(0x0800FF44)
	h.Remove()
	check.That(m.T, words > 20, "only %d words were saved", words)
	fresh.Call(0x0800FFE0)
	return fresh
}
