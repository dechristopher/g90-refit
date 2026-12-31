package bench

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// VFO Scroll: where the scope is, for the main unit alone, the head alone, and both.

// Ways are the choices of VFO Scroll, as they are saved.
const (
	Centered = iota
	Straight
	Push
	Page
)

// Of both units.
const (
	Home        = 14_025_000
	ScopeAt     = 0x200098A0 // the head's own state: a mark, and the place
	PlaceAt     = ScopeAt + 4
	HeadFrame   = 0x20007604 // the settings on their way to the main unit
	LevelsSent  = 0x2000D820 // of the main unit's frame
	PlaceSent   = 0x2000D800
	PlaceIn     = 0x20005688 // where the head has it
	NewestRow   = 0x200001F8 // of the waterfall
	LevelsShown = 0x20006F08 // what the scope shows now
	LevelsNew   = 0x20007048 // what is about to be
	RecenterAt  = Newer + 5  // in its upper half
	WithPlace   = -1 << 31   // in PlaceSent: there is one. The span is in bits 16 up
	scrollAt    = More       // bits 9 and 10 of this half
	receivedAt  = 0x200058FC // one block
	sentAt      = 0x200056F8 // one block
	perPicture  = 64         // blocks: 43 ms
	Hears       = 25200      // Hz to each side of the receiver
)

func scrollStep(code int) int { return Span(code) / 20 }

// Near is the place of the scope with a frequency in the middle. A place is a multiple of the width of a column.
func Near(hz, code int) int {
	return FloorDiv(8*hz+Span(code)/40, scrollStep(code))
}

// FloorDiv rounds down, for negative numbers too.
func FloorDiv(a, b int) int {
	n := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		n--
	}
	return n
}

// OnScope is the column of a frequency.
func OnScope(hz float64, place, code int) int {
	step := float64(scrollStep(code))
	return int(math.Floor((2*(8*hz-float64(place)*step) + 161*step) / (2 * step)))
}

// HzAt is the frequency of a place.
func HzAt(place, code int) float64 { return float64(place*scrollStep(code)) / 8 }

// Air is what the receiver hears, through stock's DC filter. Its stations have frequencies of their own, and go on while the receiver is tuned.
type Air struct {
	Stations []Station // Hz is the frequency
	Noise    float64
	Raw      bool // without that filter, which has an echo of every strong station nearby when the receiver moves
	random   *rand.Rand
	at       int
	turned   float64
	x, y     complex128
}

// NewAir has these stations.
func NewAir(noise float64, stations ...Station) *Air {
	return &Air{Stations: stations, Noise: noise, random: emu.Rand(5)}
}

// Block is the next one, with the receiver on this frequency.
func (a *Air) Block(receiver int) []complex128 {
	z, r := make([]complex128, Block), float64(receiver)
	for n := range z {
		z[n] = White(a.random, a.Noise)
	}
	for _, s := range a.Stations {
		if math.Abs(s.Hz-r) >= 24000 {
			continue
		}
		for n := range z {
			_, there := math.Modf(s.Hz * float64(a.at+n) / Rate)
			_, here := math.Modf(a.turned + r*float64(n)/Rate)
			z[n] += cmplx.Rect(s.Level, 2*math.Pi*(here-there))
		}
	}
	a.at += Block
	_, a.turned = math.Modf(a.turned + r*Block/Rate)
	if !a.Raw {
		for n, x := range z {
			a.y, a.x = x-a.x+0.995*a.y, x
			z[n] = a.y
		}
	}
	return z
}

// ---- the main unit ----

func (m *Scope) tuneTo(receiver int) {
	bits := math.Float64bits(float64(receiver))
	m.Call("tuned", int(uint32(bits)), int(bits>>32))
}

func (m *Scope) hear(air *Air, receiver int, transmits bool) {
	if transmits {
		m.PutFloat(sentAt, slices.Repeat([]float64{10, 0}, Block)...)
		m.Call("feed_transmitted")
		return
	}
	m.PutFloat(receivedAt, flat(air.Block(receiver))...)
	m.Call("feed_received")
}

// Ear is the main unit alone.
type Ear struct {
	*Scope
	View    View
	Air     *Air
	Place   int // of the scope
	Sending int // the frequency on which it transmits, or 0
	heard   int
}

// NewEar has these stations in some noise.
func NewEar(t testing.TB, v View, stations ...Station) *Ear {
	t.Helper()
	v.Mode, v.Pitch, v.Ave = or(v.Mode, CW), or(v.Pitch, 700), or(v.Ave, 1)
	return &Ear{Scope: NewScope(t, v), View: v, Air: NewAir(1e-5, stations...)}
}

// Tune is the dial, with the scope around it.
func (e *Ear) Tune(hz int) { e.T.Helper(); e.TuneAt(hz, Near(hz, e.View.Code)) }

// TuneAt has the scope at a place.
func (e *Ear) TuneAt(hz, place int) {
	e.T.Helper()
	e.Place = place
	e.tune(hz, 128+place-Near(hz, e.View.Code))
}

// TuneStock is without a place, as in Center.
func (e *Ear) TuneStock(hz int) { e.T.Helper(); e.tune(hz, 0) }

func (e *Ear) tune(hz, where int) {
	e.T.Helper()
	check.That(e.T, where == byteOf(where), "the head cannot say %d", where)
	e.Set(e.View)
	e.PutByte(Frame+2, where)
	e.Put(Frame+AtFreq, hz)
	e.heard = hz + e.View.RIT - StationAt(e.View.Mode, e.View.Pitch)
	if e.Sending != 0 {
		e.heard = e.Sending
	}
	e.tuneTo(e.heard)
}

func byteOf(n int) int { return n & 0xFF }

// Send tunes and transmits, with XIT and the scope at a place.
func (e *Ear) Send(hz, place, xit int) {
	e.T.Helper()
	e.Sending, e.View.XIT = hz+xit, xit
	e.TuneAt(hz, place)
}

// Receive ends that.
func (e *Ear) Receive() { e.Sending, e.View.XIT = 0, 0 }

// Hear is so many blocks.
func (e *Ear) Hear(blocks int) {
	e.T.Helper()
	for range blocks {
		e.hear(e.Air, e.heard, e.Sending != 0)
	}
}

// Full is long enough for a whole new picture.
func (e *Ear) Full() {
	e.T.Helper()
	rate := 8 // so many samples of the receiver are one in the ring
	for wide, n := range map[int]int{48000: 1, 16000: 2, 8000: 4} {
		if Span(e.View.Code) >= wide {
			rate = min(rate, n)
		}
	}
	e.Hear(40 * rate)
}

// After so many blocks, these are the levels in dB, whether the head gets them or not.
func (e *Ear) After(blocks int) []float64 { e.T.Helper(); e.Hear(blocks); return e.Levels() }

// Sent says which columns the head gets, and the word that goes with them.
func (e *Ear) Sent() (columns []bool, word int) {
	e.T.Helper()
	e.Levels()
	e.PutHalf(Pixels, slices.Repeat([]int{9}, 160)...)
	e.Call("send_levels", Pixels, LevelsSent, 160)
	columns = Map(emu.AsHalves(e.Read(LevelsSent, 320)), func(level int) bool {
		check.That(e.T, level == 0 || level == 9, "the head gets %d", level)
		return level == 9
	})
	return columns, e.Word(PlaceSent)
}

// ---- both units ----

// ScrollView is what somebody has set. Code is 48, Hz is Home, Mode is CW (LSB if -1), Pitch 700, Ave 3 and the noise 1e-5 if they are 0. AsWide is
// code 0.
type ScrollView struct {
	Way, Code, Hz, Mode, Pitch, Ave int
	Noise                           float64
}

// AsWide is the code of stock's span.
const AsWide = -1

func (v ScrollView) filled() ScrollView {
	v.Code, v.Hz, v.Mode, v.Pitch, v.Ave, v.Noise = max(or(v.Code, 48), 0), or(v.Hz, Home), max(or(v.Mode, CW), 0), or(v.Pitch, 700), or(v.Ave, 3), or(v.Noise, 1e-5)
	return v
}

// CodeOf is how a ScrollView has a span: code 0 is AsWide there.
func CodeOf(code int) int {
	if code == 0 {
		return AsWide
	}
	return code
}

// ModeOf is the same for a mode: LSB is -1.
func ModeOf(mode int) int {
	if mode == LSB {
		return -1
	}
	return mode
}

// Units are both of them. Every step is a picture: the head's settings go to the main unit, and that sends what it has heard since.
type Units struct {
	Head     *emu.Head
	Main     *Scope
	Air      *Air
	RIT, XIT int
	Transmit bool
	View     ScrollView
	Place    int // the word that came with the last picture
	Levels   []int
	heard    int
}

// NewUnits has shown some pictures.
func NewUnits(t testing.TB, v ScrollView, stations ...Station) *Units {
	t.Helper()
	v = v.filled()
	b := &Units{View: v, Air: NewAir(v.Noise, stations...)}
	b.Head = emu.NewHeadIn(t, emu.Boot{Mode: v.Mode, Pitch: 700, Freq: v.Hz}, emu.HeadPatches()...)
	b.Main = NewScope(t, View{Mode: v.Mode, Pitch: v.Pitch}, emu.MainPatches()...)
	h := b.Head
	h.PutHalf(scrollAt, v.Way<<9)
	h.PutByte(Zoom, v.Code)
	h.Put(Settings+AtTone, v.Pitch<<4)
	h.Put(Settings+AtVolume, v.Ave<<20)
	b.Run(12, 0, perPicture)
	return b
}

// Hz is that of the dial.
func (b *Units) Hz() int { return b.Head.Word(Settings + AtFreq) }

// Turn turns the dial by so many Hz.
func (b *Units) Turn(hz int) { b.Head.Put(Settings+AtFreq, b.Hz()+hz) }

// Exchange is what the head sends, and what the main unit then does with the synthesizer.
func (b *Units) Exchange() {
	b.Head.T.Helper()
	b.Head.Write(HeadFrame, b.Head.Read(Settings, 0x60))
	b.Head.Call("before_crc")
	b.Main.Write(Frame, b.Head.Read(HeadFrame, 0x60))
	b.heard = b.Hz() + b.RIT - StationAt(b.View.Mode, b.View.Pitch)
	if b.Transmit {
		b.heard = b.Hz() + b.XIT
		if b.Head.Word(Flags)&FlagSplit != 0 {
			b.heard = b.Head.Word(Settings+16+AtFreq) + b.XIT
		}
	}
	b.Main.tuneTo(b.heard)
}

// Hear is so many blocks.
func (b *Units) Hear(blocks int) {
	b.Head.T.Helper()
	for range blocks {
		b.Main.hear(b.Air, b.heard, b.Transmit)
	}
}

// Show makes a picture and shows it.
func (b *Units) Show() {
	b.Head.T.Helper()
	b.Main.PutByte(DrawNow, 1)
	b.Main.Call(DrawIt)
	b.Main.Call("send_levels", Pixels, LevelsSent, 160)
	b.Levels, b.Place = emu.AsHalves(b.Main.Read(LevelsSent, 320)), b.Main.Word(PlaceSent)
	b.Head.SpectrumAt(b.Levels, b.Transmit, b.Place)
}

// Run shows so many. The dial turns by so many Hz with every frame of the settings, one every so many blocks.
func (b *Units) Run(pictures, hz, blocks int) {
	b.Head.T.Helper()
	for range pictures {
		for range perPicture / blocks {
			b.Turn(hz)
			b.Exchange()
			b.Main.PutByte(Sending, b2i(b.Transmit))
			b.Hear(blocks)
		}
		b.Show()
	}
}

// OnScreen has a color of the patches, 0xRRGGBB, as the bits of the screen.
func OnScreen(c int) int { return c>>8&0xF800 | c>>5&0x7E0 | c>>3&0x1F }

// Trail is where the strongest level is, in every row of the waterfall that has something, within so many columns.
func (b *Units) Trail(column, wide int) (at []float64) {
	h := b.Head
	h.T.Helper()
	level := map[int]int{}
	for n := 600; n >= 0; n-- {
		level[OnScreen(h.Call("waterfall_colour", n))] = n
	}
	rows := emu.AsHalves(h.Read(Waterfall, 15*320))
	first, end := max(column-wide, 0), min(column+wide+1, emu.WIDTH)
	for y := range 15 {
		part := Map(rows[160*y+first:160*y+end], func(c int) int {
			n, known := level[c]
			check.That(h.T, known, "the color %04x is not one of the waterfall", c)
			return n
		})
		if most := slices.Max(part); most > 120 {
			at = append(at, Mean(Where(part, func(n int) bool { return n == most }))+float64(first))
		}
	}
	return at
}

// ---- the head ----

// Scroller is the head alone, with pictures that were made for where the scope is.
type Scroller struct {
	*emu.Head
	View     ScrollView // as it is now
	RIT, XIT int
}

// NewScroller has these patches, or all.
func NewScroller(t testing.TB, v ScrollView, patches ...string) *Scroller {
	t.Helper()
	v = v.filled()
	if len(patches) == 0 {
		patches = emu.HeadPatches()
	}
	s := &Scroller{Head: emu.NewHeadIn(t, emu.Boot{Mode: v.Mode, Pitch: 700, Freq: v.Hz}, patches...), View: v}
	s.SetWay(v.Way)
	s.PutByte(Zoom, v.Code)
	s.Put(Settings+AtTone, v.Pitch<<4)
	s.Put(Settings+16+AtFreq, v.Hz)
	s.Put(Settings+24, s.Word(Settings+8))
	return s
}

// SetWay chooses another.
func (s *Scroller) SetWay(way int) { s.View.Way = way; s.PutHalf(scrollAt, way<<9) }

// SetHz turns the dial to a frequency.
func (s *Scroller) SetHz(hz int) { s.Put(Settings+AtFreq, hz) }

// SetSpan has another code.
func (s *Scroller) SetSpan(code int) { s.View.Code = code; s.PutByte(Zoom, code) }

// SetOffsets are RIT and XIT.
func (s *Scroller) SetOffsets(rit, xit int) {
	s.RIT, s.XIT = rit, xit
	s.PutHalf(Offsets, rit, 2*xit)
}

// SetMode is that of VFO A.
func (s *Scroller) SetMode(mode int) { s.PutByte(Settings+AtMode, mode) }

// Split transmits on this frequency. 0: not any more.
func (s *Scroller) Split(hz int) {
	flags := s.Word(Flags) &^ FlagSplit
	if hz != 0 {
		flags |= FlagSplit
	}
	s.Put(Flags, flags)
	s.Put(Settings+16+AtFreq, or(hz, Home))
}

// Hz is that of the dial, Place that of the scope.
func (s *Scroller) Hz() int    { return s.Word(Settings + AtFreq) }
func (s *Scroller) Place() int { return s.Word(PlaceAt) }

// Step is the width of a column in eighths of a Hz.
func (s *Scroller) Step() int { return scrollStep(s.View.Code) }

// PlaceWord is what the main unit sends with a picture for a place.
func (s *Scroller) PlaceWord(place int) int {
	return WithPlace | slices.Index(Codes(), s.View.Code)<<16 | place&0xFFFF
}

// UsualLevels are something on every column.
var UsualLevels = func() (out []int) {
	for x := range emu.WIDTH {
		out = append(out, x%7+5)
	}
	return out
}()

// Next is a picture for where the scope was with the last one. It returns where it is now.
func (s *Scroller) Next() int { s.T.Helper(); return s.NextOf(UsualLevels) }

// NextOf has these levels.
func (s *Scroller) NextOf(levels []int) int {
	s.T.Helper()
	return s.With(levels, false, s.PlaceWord(s.Place()))
}

// NextSent is one while the radio transmits.
func (s *Scroller) NextSent() int {
	s.T.Helper()
	return s.With(UsualLevels, true, s.PlaceWord(s.Place()))
}

// With is any picture.
func (s *Scroller) With(levels []int, transmit bool, word int) int {
	s.T.Helper()
	s.SpectrumAt(levels, transmit, word)
	return s.Place()
}

// Edges of the passband, in Hz from the dial with RIT 0.
func (s *Scroller) Edges() [2]int {
	s.T.Helper()
	mode := s.Byte(Settings + AtMode)
	s.Call(0x08008C6C, mode, s.View.Pitch)
	low, high := s.Word(0x20005670), s.Word(0x20005674)
	if mode > CWR {
		low = -high
	}
	if mode == LSB || mode == LData || mode == CWR {
		low, high = -high, -low
	}
	station := StationAt(mode, s.View.Pitch)
	return [2]int{low - station, high - station}
}

// InView is what has to be there, from the lowest to the highest frequency, as columns with their fraction.
func (s *Scroller) InView() (low, high float64) {
	s.T.Helper()
	e, xit := s.Edges(), s.XIT
	if s.Word(Flags)&FlagSplit != 0 {
		xit = 0
	}
	column := func(hz int) float64 { return 80.5 + float64(8*(s.Hz()+hz)-s.Place()*s.Step())/float64(s.Step()) }
	return column(min(e[0], 0) + min(s.RIT, xit, 0)), column(max(e[1], 0) + max(s.RIT, xit, 0))
}

// OffMiddle is how many columns the middle of that is away from the middle of the scope.
func (s *Scroller) OffMiddle() float64 {
	s.T.Helper()
	low, high := s.InView()
	return (low+high)/2 - 80.5
}

// Passband has the first and the last column that is drawn in its color.
func (s *Scroller) Passband() (first, last int) {
	teal := Where(s.LCD[ScopeTop+26][:], func(c uint16) bool { return !slices.Contains([]uint16{emu.Black, GridLine, Orange, SkyBlue}, c) })
	return teal[0], teal[len(teal)-1]
}

// Grid has the columns of its lines, and of those where the radio transmits and where it receives.
func (s *Scroller) Grid() (lines, sent, heard []int) {
	s.T.Helper()
	*s.LCD = emu.Picture{}
	s.NextOf(make([]int, emu.WIDTH))
	row := s.LCD[ScopeTop+26][:] // below the words for RIT and XIT
	in := func(colors ...uint16) []int {
		return Where(row, func(c uint16) bool { return slices.Contains(colors, c) })
	}
	return in(GridLine, GridLit), in(Orange), in(SkyBlue)
}

// Rows are those of the waterfall in memory.
func Rows(h *emu.Head) (rows [15][emu.WIDTH]int) {
	all := emu.AsHalves(h.Read(Waterfall, 15*2*emu.WIDTH))
	for y := range rows {
		copy(rows[y][:], all[emu.WIDTH*y:])
	}
	return rows
}

// PutRows fills it.
func PutRows(h *emu.Head, rows [15][emu.WIDTH]int) {
	for y := range rows {
		h.PutHalf(Waterfall+2*emu.WIDTH*y, rows[y][:]...)
	}
}

// RandomRows are any colors but black.
func RandomRows(r *rand.Rand) (rows [15][emu.WIDTH]int) {
	for y := range rows {
		for x := range rows[y] {
			rows[y][x] = 1 + r.IntN(65535)
		}
	}
	return rows
}

// Walk turns the dial and everything else that moves the passband.
type Walk struct {
	s      *Scroller
	random *rand.Rand
	far    bool
}

// NewWalk is one. far: to other bands and modes, too.
func NewWalk(s *Scroller, seed int, far bool) *Walk { return &Walk{s, emu.Rand(seed), far} }

func pick(r *rand.Rand, from ...int) int { return from[r.IntN(len(from))] }

// Step is one thing.
func (w *Walk) Step() {
	s, r := w.s, w.random
	switch kind := r.IntN(12); {
	case kind < 8:
		s.SetHz(s.Hz() + pick(r, -1, 1)*pick(r, 10, 50, 300, 1000, 2500))
	case kind == 8:
		s.SetOffsets(r.IntN(1001)-500, s.XIT)
	case kind == 9:
		s.SetOffsets(s.RIT, r.IntN(1001)-500)
	case kind == 10 && w.far:
		s.SetHz(pick(r, 7_030_000, 14_025_000, 28_400_000, 1_810_000, 14_100_000))
	case kind == 11 && w.far:
		s.SetMode(r.IntN(8))
	}
}
