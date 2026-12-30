package bench

import (
	"bytes"
	"math"
	"math/cmplx"
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The antenna tuner and the SWR sweep, with a simulated antenna.

// Of the main unit.
const (
	ToHead      = 0x2000D7F0 // its frame
	Levels      = ToHead + 0x30
	TunerIsIn   = 1 << 22  // of the word for the relays
	TunerBits   = 0x80FFFF // coils, capacitors and their side
	OtherBits   = 0x2A0000 // the band filter, and something else that has to stay
	StockSearch = 0x0800DEB0
	writeROM    = 0x0800EAD4
	tuned       = 0x2000D680 // what stock saves
	synthesizer = 0x080060F0
)

// Tunes is a main unit that is asked to tune, with what it has saved for each 100 kHz.
type Tunes struct {
	*emu.Bench
	Saved   map[int][3]byte
	Written []int   // where it has saved something
	Stocks  int     // how often stock's search ran
	Relays  int     // the word that they have
	True    float64 // the SWR that there really is
}

// NewTunes has these patches, or all.
func NewTunes(t testing.TB, patches ...string) *Tunes {
	t.Helper()
	if len(patches) == 0 {
		patches = emu.MainPatches()
	}
	m := emu.New(t, patches...)
	r := &Tunes{Bench: emu.NewBench(m), Saved: map[int][3]byte{}}
	r.Stub(readROM, func(a [4]int) int {
		if saved, ok := r.Saved[a[2]]; ok {
			r.Write(a[0], saved[:])
		} else {
			r.PutByte(a[0], 255, 255, 255)
		}
		return 0
	})
	r.Stub(writeROM, func(a [4]int) int {
		r.Written = append(r.Written, a[2])
		r.Saved[a[2]] = [3]byte(r.Read(a[0], 3))
		return 0
	})
	r.On(StockSearch, func() { r.Stocks++ })
	return r
}

// TuneView is how the parts and the radio are. Before is what the relays have when it begins.
type TuneView struct {
	Before int
	Parts  emu.Parts
	Plug   emu.Plug
}

// UsualTune is as the real radio.
func UsualTune() TuneView { return TuneView{Before: 0x2345, Plug: emu.Usual} }

// Seeded is the same with other random numbers.
func (v TuneView) Seeded(seed int) TuneView { v.Parts.Seed, v.Plug.Seed = seed, seed; return v }

// Tune is what the main loop gets.
func (r *Tunes) Tune(hz int, impedance complex128, v TuneView) int {
	r.T.Helper()
	r.Write(Frame, make([]byte, 96))
	r.Put(Frame+AtFreq, hz)
	r.Put(emu.Relays, OtherBits|TunerIsIn|v.Before)
	r.Connect(emu.NewTunerOf(float64(hz), impedance, v.Parts), v.Plug)
	r.Stocks = 0
	returned := r.Call("tune")
	r.Relays = r.Word(emu.Relays)
	check.Equal(r.T, r.Relays>>16&0x7F, (OtherBits|TunerIsIn)>>16, "the band filter and the tuner") // not touched, and in
	at := r.At()
	check.Equal(r.T, r.Read(tuned+4, 3), emu.Bytes(at[:]...), "what stock saves")
	r.True = emu.SWR(r.Tuner.Reflection(r.Relays))
	return returned
}

// At are the coils, the capacitors and their side.
func (r *Tunes) At() [3]int { return [3]int{r.Relays & 255, r.Relays >> 8 & 255, r.Relays >> 23 & 1} }

// Save is as if it had saved this for a frequency.
func (r *Tunes) Save(hz, coils, capacitors, side int) {
	r.Saved[(hz-500_000)/100_000] = [3]byte{byte(coils), byte(capacitors), byte(0xA0 | side)}
}

// ---- the sweep ----

// What the head asks for, in the lower bits of the word that has a letter's place in stock.
const (
	AskNothing = iota
	AskFrom
	AskStep
	AskMay
	AskArm    = 6
	AskResult = 7
	AskedAt   = 0x48 // in the settings
	Kind      = 4 << 28
	NotSent   = 255 // of a point
	NoReading = 254
	AllBack   = 240
)

// AntennaOf is the impedance at each frequency.
type AntennaOf func(hz float64) complex128

// DipoleView is how one is made, and its coax. Zero values: 62 ohms, 9 m.
type DipoleView struct{ Quality, Ohms float64 }

// NewDipole has its impedance at the radio's end of some metres of RG-58.
func NewDipole(resonant float64, v DipoleView) AntennaOf {
	quality, ohms := or(v.Quality, 9), or(v.Ohms, 62)
	return func(hz float64) complex128 {
		z := complex(ohms*math.Pow(hz/resonant, 1.6), quality*ohms*(hz/resonant-resonant/hz))
		g := (z - 50) / (z + 50) * cmplx.Rect(math.Pow(10, -0.045*math.Sqrt(hz/28e6)), -4*math.Pi*hz/(3e8*0.66)*9)
		return emu.Antenna(g)
	}
}

// SWR is that at one frequency.
func (a AntennaOf) SWR(hz float64) float64 {
	z := a(hz)
	return emu.SWR(cmplx.Abs((z - 50) / (z + 50)))
}

// Hop is a new frequency of the synthesizer, and when.
type Hop struct {
	Ms float64
	Hz int
}

// Sweeper is a main unit whose antenna is another one at each frequency. The synthesizer needs a ms.
type Sweeper struct {
	*Tunes
	Antenna AntennaOf
	Parts   emu.Parts
	Hops    []Hop
	Points  []int   // where the last sweep measured
	Took    float64 // ms
}

// NewSweeper makes one.
func NewSweeper(t testing.TB) *Sweeper {
	t.Helper()
	r := &Sweeper{Tunes: NewTunes(t)}
	r.Put(0x2000BC6C, synthesizer|1)
	r.Stub(synthesizer, func([4]int) int {
		hz := math.Float64frombits(uint64(uint32(r.Reg(emu.S0+1)))<<32 | uint64(uint32(r.Reg(emu.S0))))
		r.Wait(0.978)
		r.Hops = append(r.Hops, Hop{r.Ms, int(math.Round(hz))})
		r.Bench.Tuner = r.TunerAt(hz)
		return 0
	})
	return r
}

// TunerAt is the one with the antenna at this frequency, or nil if there is none.
func (r *Sweeper) TunerAt(hz float64) *emu.Tuner {
	if r.Antenna == nil {
		return nil
	}
	return emu.NewTunerOf(hz, r.Antenna(hz), r.Parts)
}

// Asks is a frame from the head. Returns whether the main unit has repeated it.
func (r *Sweeper) Asks(item, value int) bool {
	r.T.Helper()
	r.Put(Frame+AskedAt, Kind|item<<24|value)
	r.Call("every_frame")
	return r.Word(ToHead+12) == r.Word(Frame+AskedAt)
}

// Result is what comes back at each point, from the frame to the head, and the number of the question. there is false if the scope's levels are in it.
func (r *Sweeper) Result() (number int, back []int, there bool) {
	r.T.Helper()
	const room = 0x20011000
	usual := emu.Halves(slices.Repeat([]int{7}, 160)...)
	r.Write(room, usual)
	r.Write(Levels, make([]byte, 320))
	r.Call("send_levels", room, Levels, 160)
	frame := r.Read(Levels, 320)
	if bytes.Equal(frame, usual) {
		return 0, nil, false
	}
	head := emu.AsHalves(frame[:8])
	check.That(r.T, head[0] == 0x5357 && head[2] <= 64, "that is no result: %x", head)
	return head[1], Map(frame[8:8+head[2]], func(b byte) int { return int(b) }), true
}

// SweepView is how a sweep differs from the usual one. May: where it is allowed, 24 points in each.
type SweepView struct {
	May   []int
	Parts emu.Parts
	Plug  emu.Plug // the usual one if it is zero
}

// SweepNumber is that of the question.
const SweepNumber = 5

// Sweep measures 64 points between these, and returns what comes back at each.
func (r *Sweeper) Sweep(antenna AntennaOf, low, high int, v SweepView) []int {
	r.T.Helper()
	const points = 64
	r.Antenna, r.Parts = antenna, v.Parts
	step := (high - low) / (points - 1) / 10 * 10
	dial := low + points/2*step
	r.Write(Frame, make([]byte, 96))
	r.Put(Frame+AtFreq, dial)
	ask := func(item, value int) { r.T.Helper(); check.That(r.T, r.Asks(item, value), "no answer to %d", item) }
	ask(AskFrom, low/100)
	ask(AskStep, points<<16|step/10)
	for n, word := range v.May {
		ask(AskMay+n, word)
	}
	ask(AskArm, SweepNumber)
	const before = OtherBits | 0x2345
	r.Put(emu.Relays, before)
	r.Connect(r.TunerAt(float64(dial)), or(v.Plug, emu.Usual))
	r.Hops = nil
	check.Equal(r.T, r.Call("tune"), 3, "a sweep") // nothing to save
	r.Took, r.Points = r.Ms, nil
	for n := range points {
		r.Points = append(r.Points, low+n*step)
	}
	check.Equal(r.T, r.Word(emu.Relays), before, "the relays") // as before, and the tuner is still out
	ask(AskResult, 0)
	number, back, there := r.Result()
	check.That(r.T, there && number == SweepNumber, "the result has the number %d", number)
	return back
}

// SWROf is that of a number in the result.
func SWROf(back int) float64 {
	if back >= AllBack {
		return 99
	}
	return float64(AllBack+back) / float64(AllBack-back)
}

// ---- both units ----

// Sweeps is a head and a main unit, with the frames between them: every 28 ms to the main unit, every 85 ms to the head.
type Sweeps struct {
	*Desk
	Main    *Sweeper
	Ms      int
	OnAir   int // so many ms it has sent
	Tuned   []TunedAt
	DeafTo  int  // the main unit does not hear this question
	Silent  bool // nor anything else
	Late    bool // the levels in a frame are those of the one before
	Plug    emu.Plug
	Before  func() // every ms
	After   func()
	state   int
	until   int // it is busy
	then    int // and has this state after that
	latched bool
	levels  []byte
}

// TunedAt is a TUNE that the main unit has got: the dial, how often the synthesizer has moved, and the flags.
type TunedAt struct{ Hz, Hops, Flags int }

// NewSweeps has a head with saved settings, on 28.06 MHz.
func NewSweeps(t testing.TB, antenna AntennaOf) *Sweeps {
	t.Helper()
	s := &Sweeps{Desk: NewSaved(t), Main: NewSweeper(t), Plug: emu.Usual, Before: func() {}, After: func() {}, levels: make([]byte, 320)}
	s.Main.Antenna = antenna
	s.OnDelay = s.wait
	s.Main.Write(Frame, make([]byte, 96))
	s.Main.Call("every_frame")
	s.DialIs(28_060_000)
	return s
}

// DialIs sets it.
func (s *Sweeps) DialIs(hz int) { s.Put(Settings+AtFreq, hz) }

// VFOIs sets which one is in use, with this frequency.
func (s *Sweeps) VFOIs(vfo, hz int) {
	s.Put(Settings+AtFreq+16*vfo, hz)
	s.PutByte(Settings+0x36, s.Byte(Settings+0x36)&0xFE|vfo)
}

// Busy says whether it tunes or measures, and for how many ms.
func (s *Sweeps) Busy() int { return max(0, s.until-s.Ms) }

func (s *Sweeps) wait(ms int) {
	for range ms {
		s.Before()
		s.Ms++
		if s.until != 0 {
			s.OnAir++
			if s.Ms >= s.until {
				s.state, s.until = s.then, 0
			}
		}
		if s.Ms%28 == 0 && !s.Silent {
			s.toMain()
		}
		if s.Ms%85 == 0 && !s.Silent {
			s.toHead()
		}
		s.After()
	}
}

func (s *Sweeps) toMain() {
	m := s.Main
	item := s.Word(Settings+AskedAt) >> 24 & 15
	if s.until != 0 || item != 0 && item == s.DeafTo {
		return
	}
	m.Write(Frame, s.Read(Settings, 0x5C))
	m.Call("every_frame")
	flags, dial := s.Word(Flags), s.Word(Settings+AtFreq)
	if flags&FlagTuning == 0 {
		s.latched = false
	} else if flags&FlagPTT != 0 && !s.latched {
		s.latched = true
		before, hops := m.Word(emu.Relays), len(m.Hops)
		m.Connect(m.TunerAt(float64(dial)), s.Plug)
		s.then = 3
		if m.Call("tune") == 1 {
			s.then = 1
		}
		s.Tuned = append(s.Tuned, TunedAt{dial, len(m.Hops) - hops, flags})
		check.Equal(s.T, m.Word(emu.Relays), before, "the relays")
		s.state, s.until = 2, s.Ms+int(math.Round(m.Ms))
	}
}

func (s *Sweeps) toHead() {
	const room = 0x20011000
	m := s.Main
	m.PutHalf(room, slices.Repeat([]int{3}, 160)...)
	m.Call("send_levels", room, Levels, 160)
	s.Put(FromMain+4, 0x1133<<16|s.state)
	s.Write(FromMain+12, m.Read(ToHead+12, 4))
	before := s.levels
	s.levels = m.Read(Levels, 320)
	if !s.Late {
		before = s.levels
	}
	s.Write(0x200056A8, before)
}

// SweepPage does this on the page of the sweep, which holding POW opens. The last act has to close it.
func (s *Sweeps) SweepPage(acts ...Act) []*emu.Picture { s.T.Helper(); return s.Held(KeyPOW, acts...) }

// SweepBand is one that the page knows, in Hz.
type SweepBand struct {
	Low, High int
	Used      bool
}

// SweepBands are all of them.
func (s *Sweeps) SweepBands() (out []SweepBand) {
	for n := range 10 {
		w := emu.AsWords(s.Read(0x20000290+12*n, 12))
		out = append(out, SweepBand{w[0], w[1], w[2] != 0})
	}
	return out
}
