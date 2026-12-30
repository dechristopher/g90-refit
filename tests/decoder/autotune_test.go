package decoder

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// CW Auto Tune in both units, on a band.

const (
	searchAt   = 0x2002CC80 // the memory of finder.h
	searchEnd  = 0x2002D800
	isAnswer   = 1 << 27 // in the reply
	asksAt     = Frame + 0x37
	asks       = 4
	toneOfHead = Settings + 0x54 // RIT, and XIT twice as large
	dial       = 14_025_000
	minute     = 60 * perSecond
)

// caller is a station: Hz on the air, and its key, again and again.
type caller struct {
	hz    int
	key   []float64
	phase float64
}

// band is the head with its keys, the main unit with what it hears, and the link: its real frames one way, answers 11 times a second. The pitch of a
// station is what it is on such a radio: with the dial on it, it is at the CW tone. In CWR a higher frequency has a lower pitch.
type band struct {
	*Buttons
	main     *Keyer
	stations []*caller
	noise    []float64
	now      int // ms
	sent     []byte
	took     int  // ms, the last time
	away     bool // the main loop does something else
	deaf     bool // an older main unit, without all of this
	cut      bool // the link
}

type bandView struct {
	mode, tone, freq int // CW, 700 Hz and 14.025 MHz if they are 0
	quiet            bool
	old              bool
}

func on(t *testing.T, v bandView, stations ...*caller) *band {
	t.Helper()
	kv := AtPaddle(25)
	if v.old {
		kv.Patches = withoutIt
	}
	b := &band{Buttons: NewButton(t, KeyMW, DoAutoTune, TwoView{Mode: v.mode, Pitch: v.tone, Freq: v.freq}), main: NewKeyer(t, kv), stations: stations}
	b.noise, b.deaf = Noises(minute, 0.02, 1), v.old
	h := b.Head
	h.PutByte(0x20007601, 1, 0)
	h.Skip(0x0800E674, 0x080137FC, 0x08005324)
	h.Stub(0x080137D8, func(r [4]int) int { b.sent = h.Read(r[0], r[1]); return 0 }) // start sending
	h.Stub(0x08005308, func(r [4]int) int { return b2i(r[0] == 0x2000) })            // "sent"
	for b.sent == nil {
		b.timer()
	}
	b.main.Write(Frame, b.sent)
	h.OnDelay = b.run
	return b
}

// timer is the head's interrupt that sends the frames, every ms, also in the middle of something.
func (b *band) timer() {
	stack := b.Reg(emu.SP)
	if stack == 0 {
		stack = b.Stack
	}
	b.InterruptOn((stack-0x100)&^7, 0x0800F914)
}

// pitch is that of a frequency on the air, with the settings that the main unit has now.
func (b *band) pitch(hz int) float64 {
	c, vfo := Config(b.sent), 16*(int(b.sent[0x36])&1)
	away := hz - c.Word(AtFreq+vfo) - int(int16(binary.LittleEndian.Uint16(b.sent[0x54:])))
	if b.sent[AtMode+vfo] == CWR {
		away = -away
	}
	return float64(c.Word(AtTone)>>4&0xFFF + away)
}

func (b *band) run(ms int) {
	b.T.Helper()
	if b.cut {
		b.now += ms
		return
	}
	m := b.main
	for range ms {
		b.now++
		b.timer()
		m.Write(Frame, b.sent)
		if b.now%90 == 0 {
			b.Put(FromMain+8, m.Word(KeyReply))
		}
		var x [12]float64
		for n := range x {
			x[n] = b.noise[(12*b.now+n)%len(b.noise)]
		}
		for _, s := range b.stations {
			step := 2 * math.Pi * b.pitch(s.hz) / perSecond
			for n := range x {
				x[n] += s.key[(12*b.now+n)%len(s.key)] * math.Cos(s.phase+step*float64(n))
			}
			s.phase = math.Mod(s.phase+12*step, 2*math.Pi)
		}
		m.Tick()
		if b.deaf {
			continue
		}
		for _, v := range x {
			m.SetS(0, v*1e-3)
			m.Call("heard")
		}
		if !b.away {
			m.Call("turn")
		}
	}
}

// tune holds the button. What the window says.
func (b *band) tune() string {
	b.T.Helper()
	b.run(150)
	start := b.now
	b.Hold(KeyMW)
	b.took = b.now - start
	return b.Popup()
}

func (b *band) says(want string) {
	b.T.Helper()
	check.Equal(b.T, b.tune(), want)
	b.MustShow("CW TUNE", want)
}

func (b *band) unchanged(before Config) {
	b.T.Helper()
	check.Equal(b.T, Changes(b.Config(), before), map[int]byte{})
}

// sends is somebody who calls there, with soft edges.
func sends(hz int, text string, wpm float64, n int) *caller {
	f := by(wpm, seed(n), between(0, 1./3))
	return &caller{hz: hz, key: f.Keying(text)}
}

func calls(hz int) *caller { return sends(hz, "CQ CQ DE KF1BER KF1BER K", 24, 1) }

func always(hz int, level float64) *caller { return &caller{hz: hz, key: []float64{level}} }

func TestTheDialGoesToTheStation(t *testing.T) {
	for _, c := range [][3]int{{CW, 700, 130}, {CW, 700, -170}, {CWR, 700, 130}, {CWR, 700, -170}, {CW, 500, 90}, {CWR, 1000, -200}} {
		check.Each(t, c, func(t *testing.T) {
			there := dial + c[2]
			b := on(t, bandView{mode: c[0], tone: c[1]}, calls(there))
			b.Put(b.Word(0x20000014+4*ClassCW)+12, -250, 250, -250, 250)
			b.run(1500)
			before := b.Config()
			b.says(fmt.Sprintf("%+d Hz", c[2]))
			check.Equal(t, b.Freq(), there)
			for at := range Changes(b.Config(), before) {
				check.That(t, at >= AtFreq && at < AtFreq+4, "setting %#x has changed, too", at)
			}
			check.Equal(t, len(b.Stock), 0)
			b.run(1500)
			check.Equal(t, b.tune(), "0 Hz")
			check.Equal(t, b.Freq(), there)
			check.That(t, b.took < 200, "it takes %d ms", b.took)
		})
	}
}

func TestToTheNearest10Hz(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{freq: dial + 3}, calls(dial+126))
	b.run(1500)
	check.Equal(t, b.tune(), "+127 Hz")
	check.Equal(t, b.Freq(), dial+130, "the dial was between two steps")
}

func TestWithRITOnlyTheReceiverMoves(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+190))
	b.Hold(KeyDial)
	b.Tune(60)
	b.Press(KeyDial)
	b.run(1500)
	check.Equal(t, b.RIT(), 60)
	check.Equal(t, b.tune(), "+130 Hz")
	check.Equal(t, []int{b.RIT(), b.XIT(), b.Freq()}, []int{190, 0, dial})
}

func TestXITIsNotTouched(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+190))
	b.PutHalf(toneOfHead, -30, 2*250)
	b.run(1500)
	b.tune()
	check.Equal(t, []int{b.RIT(), b.XIT(), b.Freq()}, []int{190, 250, dial})
}

func TestRITHasALimit(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+560))
	b.PutHalf(toneOfHead, 400)
	b.run(1500)
	before := b.Config()
	b.says("TOO FAR")
	b.unchanged(before)
}

// Stock does not let the dial move there.
func TestAMemoryIsTunedWithRIT(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial-120))
	b.Put(Flags, b.Word(Flags)|0x40)
	b.run(1500)
	check.Equal(t, b.tune(), "-120 Hz")
	check.Equal(t, []int{b.RIT(), b.Freq()}, []int{-120, dial})
}

func TestNothingThere(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{})
	b.run(1500)
	before := b.Config()
	b.says("NO SIG")
	b.unchanged(before)
	check.That(t, b.took < 200, "it takes %d ms", b.took)
}

func TestOnlyInCW(t *testing.T) {
	for _, mode := range []int{USB, AM} {
		check.Each(t, mode, func(t *testing.T) {
			b := on(t, bandView{mode: mode}, calls(dial+100))
			before := b.Config()
			b.says("CW ONLY")
			b.unchanged(before)
			check.Equal(t, b.took, 0)
		})
	}
}

func TestWithoutAnAnswerItGivesUp(t *testing.T) {
	for _, old := range []bool{true, false} {
		check.Each(t, map[bool]string{true: "older main unit", false: "link lost"}[old], func(t *testing.T) {
			b := on(t, bandView{old: old}, calls(dial+100))
			b.cut = !old
			before := b.Config()
			b.says("NO SIG")
			b.unchanged(before)
			check.Equal(t, []int{b.took, b.Byte(WantsCW)}, []int{1500, 0})
		})
	}
}

// What was heard before does not count, and the answer comes within the second that the button is held.
func TestRightAfterTheDialHasMoved(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+100), sends(dial+2050, "TEST DE NR7Y", 20, 3))
	b.run(1500)
	b.Put(Settings+AtFreq, dial+2000)
	check.Equal(t, b.tune(), "+50 Hz")
	check.Equal(t, b.Freq(), dial+2050)
	check.That(t, b.took < 900, "it takes %d ms", b.took)
}

func TestRightAfterSomethingElseHasMovedThePitch(t *testing.T) {
	for name, c := range map[string]struct {
		move func(b *band)
		said string
	}{
		"RIT":  {func(b *band) { b.PutHalf(toneOfHead, 150) }, "-50 Hz"},
		"mode": {func(b *band) { b.PutByte(Settings+AtMode, CWR) }, "+100 Hz"},
		"tone": {func(b *band) { b.Put(Settings+AtTone, 600<<4) }, "+100 Hz"},
	} {
		check.Each(t, name, func(t *testing.T) {
			b := on(t, bandView{}, calls(dial+100))
			b.run(1500)
			c.move(b)
			check.Equal(t, b.tune(), c.said)
			check.Between(t, b.took, 501, 899)
		})
	}
}

// The answer is only there while the head asks, and never while the editor is open.
func TestTheEditorAndMessagesHaveTheWordAsBefore(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+100))
	b.run(1500)
	m := b.main
	plain := m.Uint(KeyReply)
	check.Equal(t, plain&isAnswer, 0)
	reply := func() int { m.Tick(); return m.Uint(KeyReply) }
	m.PutByte(asksAt, asks)
	m.Call("turn")
	m.PutByte(asksAt, asks)
	answer := reply()
	check.That(t, answer&isAnswer != 0 && answer&15 == plain&15, "%#x is no answer", answer)
	check.Near(t, float64(answer>>4&0x7FF-1024), 100, 3)
	m.Put(KeyWord, Recording) // the editor is open
	check.Equal(t, reply()&isAnswer, 0)
	m.Put(KeyWord, 0)
	m.PutByte(asksAt, 0)
	check.Equal(t, reply(), plain)
	m.Put(KeyReply, 0xF0000005)
	check.Equal(t, reply(), 0xC0000000|plain, "stock's bits stay; the two below them are stuck-main's")
}

// While we transmit nothing is taken in, and the station is still where it was.
func TestOurOwnSignalDoesNotCount(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+100))
	b.run(1500)
	b.main.PutByte(Sending, 1)
	b.stations = []*caller{always(dial, 30)}
	b.run(1000)
	check.That(t, b.main.Word(receiverAt) != isOpen, "it listens")
	b.stations = nil
	b.main.PutByte(Sending, 0)
	b.run(350)
	check.Equal(t, b.tune(), "+100 Hz")
}

// The silence that the decoder gets while we send would make every carrier look like keying.
func TestAfterTransmittingACarrierStillDoesNotCount(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+100), always(dial-100, 4))
	b.run(1500)
	b.main.PutByte(Sending, 1)
	b.run(700)
	b.main.PutByte(Sending, 0)
	b.run(400)
	check.Equal(t, b.tune(), "+100 Hz")
}

// An overflow somewhere ahead of it, and a main loop that was away.
func TestItRecoversFromNonsense(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+100))
	b.run(300)
	for _, v := range []float64{math.Inf(1), math.NaN()} {
		b.main.SetS(0, v)
		b.main.Call("heard")
	}
	b.run(300)
	b.away = true
	b.run(700)
	b.away = false
	b.run(1)
	waiting := b.main.Word(searchAt+16+2048) - b.main.Word(searchAt+16+2052)
	check.That(t, waiting < 128, "it goes on with what it has missed, and not with what is new")
	b.run(1500)
	check.Equal(t, b.tune(), "+100 Hz")
}

func TestItsRAMIsItsOwn(t *testing.T) {
	t.Parallel()
	b, writes := on(t, bandView{}, calls(dial+100)), 0
	mark := make([]byte, 0x800)
	for n := range mark {
		mark[n] = 0x5A
	}
	b.main.Write(searchEnd, mark)
	start := b.main.Address("heard")
	b.main.OnWrite(searchAt, searchEnd-1, func(int, int, int) {
		writes++
		check.Near(t, float64(b.main.Reg(emu.PC)), float64(start), 0x3000, "code that writes there")
	})
	b.run(800)
	check.That(t, writes > 0, "nothing does")
	check.Equal(t, b.main.Read(searchEnd, len(mark)), mark)
}

// It needs an answer that is newer than the last click, and lets CW Focus go on asking.
func TestItWorksWhileCWFocusIsOn(t *testing.T) {
	t.Parallel()
	b := on(t, bandView{}, calls(dial+130))
	b.PutByte(CWView, FocusThin)
	still := func() {
		t.Helper()
		b.Passes(1)
		check.Equal(t, []int{b.Byte(InView), b.Byte(WantsCW)}, []int{1, 1})
	}
	b.run(1500)
	still()
	b.run(1000)
	check.That(t, b.Uint(FromMain+8)&isAnswer != 0, "it has no answer")
	check.Equal(t, b.tune(), "+130 Hz")
	check.Equal(t, b.Freq(), dial+130)
	still()
	b.run(1000)
	b.Put(Settings+AtFreq, dial+100) // and the last answer is still "0 Hz"
	b.Call("auto_tune")
	check.Equal(t, b.Popup(), "+30 Hz")
	check.Equal(t, b.Freq(), dial+130)
}
