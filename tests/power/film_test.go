// Package power has the tests of switching on and off: the moving pictures, the light, what is saved when the supply is cut, and Daylight.
package power

import (
	"math"
	"slices"
	"sync"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// What Power Off and Power On can be. The last two are only there when switching on.
const (
	crt = iota
	band
	ofStock
	static
	light
)

const (
	extraByte = Settings + 0x37
	switchOff = 0x8000 // in the flags
	ditDit    = 8      // in the extra byte
	together  = 0x80

	keeping   = 0x20008876 // 1: what goes to the screen is kept. 2: Daylight
	newFrame  = 0x20000334
	paint     = 0x0800C170
	lightPin  = 0x08013114 // switches the light on and off
	lightWide = 0x40000840 // how long it is on, of 999
	screenOff = 0x200071C9
	powerPin  = 0x40010808
	fromMain  = 0x20005678 // the last frame from the main unit
)

// The picture that collapses. What nobody has cleared at power-on is in its place.
const (
	pixelsAt  = 0x20008968 // 23 rows
	pictureAt = 0x200097C8 // three words: it is whole, how many colors, and more
	moreRows  = 0x200098C0 // 41 rows
	colorsAt  = 0x2000B4E0
)

// levels are some rows of noise with a few stations.
var levels = sync.OnceValue(func() [][]int {
	r, out := emu.Rand(4), make([][]int, 30)
	for n := range out {
		out[n] = make([]int, emu.WIDTH)
		for x := range out[n] {
			sum := 0.0
			for range 4 {
				sum += r.ExpFloat64()
			}
			if x%37 == 5 {
				sum += 25 / 0.9
			}
			out[n][x] = min(int(0.9*sum), 39)
		}
	}
	return out
})

// choose sets both.
func choose(h *emu.Head, off, on int) {
	h.PutByte(FilterMode, h.Byte(FilterMode)&15|off<<4|on&3<<6)
	bit := 0
	if on == light {
		bit = 8
	}
	h.PutByte(More+1, h.Byte(More+1)&^8|bit)
}

// shot is what the screen shows from this ms on.
type shot struct {
	ms      float64
	picture *emu.Picture
}

// film keeps the screen as it is whenever the code waits, or begins a new picture around the middle. Time passes while it waits, 1 us for every
// pixel it sends, and for the code: 64 MHz, 1.8 clocks an instruction, of 2.6 bytes.
type film struct {
	*emu.Head
	clock emu.Clock
	shots []shot
	then  func(ms float64) // with every new ms
}

func newFilm(h *emu.Head, slower float64) *film {
	f := &film{Head: h, then: func(float64) {}}
	f.clock = h.Clock(func(int) { f.then(f.ms()) }, HalfMs, slower)
	h.On(0x080118A4, func() {
		x0, x1, y0, y1 := h.Reg(emu.R0), h.Reg(emu.R1), h.Reg(emu.R2), h.Reg(emu.R3)
		if x0 == 0 && x1 == emu.WIDTH-1 && (y0+y1 == emu.HEIGHT-1 || y0+y1 == emu.HEIGHT) { // HEIGHT: an odd number of rows
			f.keep()
		}
	})
	h.OnDelay = func(ms int) { f.keep(); f.clock.Add(1000 * float64(ms)) }
	return f
}

func (f *film) ms() float64 { return f.clock.Us() / 1000 }

func (f *film) keep() {
	if len(f.shots) == 0 || *f.shots[len(f.shots)-1].picture != *f.LCD {
		f.shots = append(f.shots, shot{f.ms(), f.Look()})
	}
}

func pictures(shots []shot) []*emu.Picture {
	return Map(shots, func(s shot) *emu.Picture { return s.picture })
}

// run is code that does not come back.
func run(h *emu.Head, start, end int) {
	h.T.Helper()
	h.SetReg(emu.SP, h.Stack)
	h.RunCode(start, end)
	check.Equal(h.T, h.Reg(emu.PC), end)
}

// onStack is a place for an interrupt, below what is there.
func onStack(h *emu.Head) int { return (h.Reg(emu.SP) - 0x100) &^ 7 }

// ---- looking at pictures ----

// part is a piece of the screen: columns from x0 and rows from y0, up to but without x1 and y1.
type part struct{ x0, y0, x1, y1 int }

func whole() part { return part{0, 0, emu.WIDTH, emu.HEIGHT} }

func (p part) all(is func(x, y int) bool) bool {
	for y := p.y0; y < p.y1; y++ {
		for x := p.x0; x < p.x1; x++ {
			if !is(x, y) {
				return false
			}
		}
	}
	return true
}

func (p part) same(a, b *emu.Picture) bool {
	return p.all(func(x, y int) bool { return a[y][x] == b[y][x] })
}

func (p part) dark(a *emu.Picture) bool {
	return p.all(func(x, y int) bool { return a[y][x] == 0 })
}

func (p part) count(is func(x, y int) bool) (n int) {
	p.all(func(x, y int) bool { n += map[bool]int{true: 1}[is(x, y)]; return true })
	return n
}

// lit are the rows and the columns in which something is not black.
func lit(a *emu.Picture) (rows, columns []int) {
	seen := [emu.WIDTH]bool{}
	for y := range a {
		row := false
		for x, c := range a[y] {
			row = row || c != 0
			seen[x] = seen[x] || c != 0
		}
		if row {
			rows = append(rows, y)
		}
	}
	return rows, Where(seen[:], func(on bool) bool { return on })
}

// brightness is the sum of all light in a part.
func (p part) brightness(a *emu.Picture) (sum float64) {
	p.all(func(x, y int) bool {
		c := int(a[y][x])
		sum += float64(c&31) + float64(c>>5&63)/2 + float64(c>>11)
		return true
	})
	return sum
}

func middle(at []int) float64 { return float64(at[0]+at[len(at)-1]) / 2 }

func inOnePiece(at []int) bool { return at[len(at)-1]-at[0] == len(at)-1 }

// falls says whether each is less than the one before; rises, more.
func falls[T int | float64](x []T) bool { return pairs(x, func(a, b T) bool { return a > b }) }
func rises[T int | float64](x []T) bool { return pairs(x, func(a, b T) bool { return a < b }) }

func pairs[T any](x []T, are func(a, b T) bool) bool {
	for n := 1; n < len(x); n++ {
		if !are(x[n-1], x[n]) {
			return false
		}
	}
	return true
}

// related is the correlation of two rows of numbers.
func related(a, b []float64) float64 {
	am, bm, ab, aa, bb := Mean(a), Mean(b), 0.0, 0.0, 0.0
	for n := range a {
		x, y := a[n]-am, b[n]-bm
		ab += x * y
		aa += x * x
		bb += y * y
	}
	return ab / math.Sqrt(aa*bb)
}

// ---- the picture that is kept ----

// screenView is a screen with something on it.
type screenView struct {
	colors                 int
	decoder, offsets, send bool
	day                    bool
}

var everything = screenView{decoder: true, offsets: true}

// busy has the levels of a new frame already there.
func busy(t testing.TB, v screenView) *emu.Head {
	t.Helper()
	p := PaintedView{Colors: v.colors, Decoder: v.decoder, Frames: levels()[:20]}
	if v.offsets {
		p.RIT, p.XIT = 50, 50
	}
	h := NewPainted(t, p)
	if v.day {
		SetDay(h, true)
	}
	h.Call(mainScreen)
	for _, row := range levels()[20:] {
		h.SpectrumAt(row, v.send, 0)
	}
	return h
}

const mainScreen = 0x0800BCC0

// kept is what the collapsing picture is made of: every other row.
func kept(h *emu.Head) (rows [emu.HEIGHT / 2][emu.WIDTH]uint16) {
	h.T.Helper()
	is, count := h.Word(pictureAt), h.Word(pictureAt+4)
	check.That(h.T, is == 1 && count > 0 && count <= 128, "no whole picture: %d, %d colors", is, count)
	colors := emu.AsHalves(h.Read(colorsAt, 2*count))
	for n, c := range slices.Concat(h.Read(pixelsAt, 23*emu.WIDTH), h.Read(moreRows, 41*emu.WIDTH)) {
		check.That(h.T, int(c) < count, "there is no color %d", c)
		rows[n/emu.WIDTH][n%emu.WIDTH] = uint16(colors[c])
	}
	return rows
}

// keepOnly switches off, but stops once the picture is there, and makes sure that the screen is still as it was.
func keepOnly(h *emu.Head) (rows [emu.HEIGHT / 2][emu.WIDTH]uint16) {
	h.T.Helper()
	choose(h, crt, crt)
	before, times := h.Look(), 0
	hook := h.OnWrite(keeping, keeping, func(_, _, value int) {
		if value&1 == 0 {
			times++
			check.That(h.T, *h.LCD == *before, "the screen changes before that")
			h.Halt()
		}
	})
	defer hook.Remove()
	h.Go(h.Address("switch_off")&^1, h.Enter())
	check.Equal(h.T, times, 1, "it has the picture")
	return kept(h)
}

// alike is how many of the pixels are the same.
func alike(rows [emu.HEIGHT / 2][emu.WIDTH]uint16, p *emu.Picture) float64 {
	n := 0
	for y := range rows {
		for x, c := range rows[y] {
			if c == p[2*y][x] {
				n++
			}
		}
	}
	return float64(n) / float64(len(rows)*emu.WIDTH)
}

// nextFrame is what the screen shows after one more, and leaves the radio as it was.
func nextFrame(h *emu.Head) *emu.Picture {
	h.T.Helper()
	ram, before := h.Read(0x20000000, 0xC000), h.Look()
	h.PutByte(newFrame, 1)
	h.Call(paint)
	want := h.Look()
	check.That(h.T, *want != *before, "the frame changes nothing")
	h.Write(0x20000000, ram)
	*h.LCD = *before
	return want
}

// newOnce remembers what has been made for each view. It may not keep a radio, because that belongs to the first test which has asked.
func newOnce[V comparable, R any](makes func(t testing.TB, v V) *R) func(t testing.TB, v V) *R {
	type entry struct {
		once sync.Once
		is   *R
	}
	var lock sync.Mutex
	all := map[V]*entry{}
	return func(t testing.TB, v V) *R {
		t.Helper()
		check.NeedsStock(t)
		lock.Lock()
		e := all[v]
		if e == nil {
			e = &entry{}
			all[v] = e
		}
		lock.Unlock()
		e.once.Do(func() { e.is = makes(t, v) })
		check.That(t, e.is != nil, "%+v did not work in another test", v)
		return e.is
	}
}
