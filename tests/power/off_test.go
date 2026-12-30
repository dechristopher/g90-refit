package power

import (
	"fmt"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The same radio paints the next frame for the screen, and then once more to keep it.
func TestThePictureIsTheScreen(t *testing.T) {
	t.Parallel()
	views := map[string]screenView{"decoder": {decoder: true}, "offsets": {offsets: true}, "all": everything, "transmitting": {send: true}}
	for n := range 10 {
		views[fmt.Sprint("palette ", n)] = screenView{colors: n}
	}
	for name, v := range views {
		check.Each(t, name, func(t *testing.T) {
			h := busy(t, v)
			want := nextFrame(h)
			check.Equal(t, alike(keepOnly(h), want), 1.0)
		})
	}
}

// Then the filter icon is in its place, as it is once the popup has gone.
func TestAPopupIsClosedFirst(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, TwoView{})
	for _, row := range levels()[:12] {
		d.Spectrum(row)
		d.Passes(1)
	}
	d.Hold(KeyCmp) // the peak filter
	d.Spectrum(levels()[12])
	ram, screen := d.Read(0x20000000, 0xC000), d.Look()
	d.Passes(320) // it stays for 3 s
	gone := d.Look()
	icon := part{106, 22, emu.WIDTH, 52}
	check.That(t, icon.count(Differs(gone, screen)) > 100, "there is no popup")
	d.Write(0x20000000, ram)
	*d.LCD = *screen
	rows := keepOnly(d.Head)
	check.That(t, icon.all(func(x, y int) bool { return y&1 == 1 || rows[y/2][x] == gone[y][x] }), "the filter icon is not there")
	check.That(t, part{0, 0, 106, 58}.all(func(x, y int) bool { return y&1 == 1 || rows[y/2][x] == screen[y][x] }), "something else changes")
}

// Up to where stock's own code goes on, everything is the same but r3's way there.
func TestWhatGoesToTheScreenGoesThereAsInStock(t *testing.T) {
	t.Parallel()
	for _, at := range []int{0x0801345C, 0x080134AC, 0x080134F8} {
		check.Each(t, fmt.Sprintf("%#x", at), func(t *testing.T) {
			registers := func(patches ...string) (seen []int) {
				h := emu.NewHead(t, patches...)
				check.Equal(t, h.Byte(keeping), 0)
				h.Write(0x20003000, slices.Repeat([]byte{0x55, 0xAA}, 8))
				h.On(at+4, func() {
					for r := range 13 {
						seen = append(seen, h.Reg(emu.R0+r))
					}
					sp := h.Reg(emu.SP)
					seen = append(seen, sp, h.Word(sp-4)) // the emulated screen has taken r4 back already
				})
				for r := range 13 {
					h.SetReg(emu.R0+r, 0x1111*r)
				}
				h.Call(at, 0x20003000, 2)
				return seen
			}
			stock, ours := registers("head"), registers(emu.HeadPatches()...)
			check.Equal(t, ours, stock)
			check.Equal(t, stock[3], 0x40013000)
		})
	}
}

// ---- off ----

// event is something that happens at this ms.
type event struct {
	name string
	ms   int
}

// painting is the screen when it is painted again, and the signal that is told then.
type painting struct {
	shot
	signal int
}

// leaving is stock's routine that switches off.
type leaving struct {
	before, last *emu.Picture
	shots        []shot
	events       []event
	paints       []painting
	widths       []int // of the light
	bright       int   // the first of them
	end          float64
	keeps        int // what is left in keeping
	taking       int // 0: it takes frames
}

func (l *leaving) names() []string { return Map(l.events, func(e event) string { return e.name }) }

func (l *leaving) at(name string) int {
	n := slices.IndexFunc(l.events, func(e event) bool { return e.name == name })
	if n < 0 {
		return 1e9
	}
	return l.events[n].ms
}

// offView is how it is switched off. The main unit answers so many ms after it has been asked. 0 is as it does: after 1.05 s, but with CRT it is
// asked to do so at once.
type offView struct {
	choice, answer int
	stock, dark    bool
}

const never = 1 << 30

func (v offView) usual() int {
	if v.choice == crt || v.choice == static {
		return 150
	}
	return 1050
}

var wentOff = newOnce(func(t testing.TB, v offView) *leaving {
	answer, l := v.answer, &leaving{}
	if answer == 0 {
		answer = v.usual()
	}
	var h *emu.Head
	if v.stock {
		h = emu.NewHead(t, "head")
	} else {
		h = NewPainted(t, PaintedView{Frames: levels()[:12]})
	}
	h.Put(0x2000800C, 80)
	h.PutHalf(0x4000082C, 999)
	h.Put(0x4000802C, 0)
	h.Call(0x08013130, 80)
	l.bright = h.Half(lightWide)
	choose(h, v.choice, crt)
	l.before = h.Look()
	f := newFilm(h, 1)
	note := func(name string) { l.events = append(l.events, event{name, int(f.ms())}) }
	f.then = func(ms float64) {
		if h.Word(Settings+AtFlags)&switchOff != 0 && l.at("asked") > 1e8 {
			note("asked")
		}
		if int(ms) >= l.at("asked")+answer {
			h.Put(fromMain+4, h.Word(fromMain+4)|4)
		}
	}
	h.On(0x0800FF44, func() { note("saved") })
	h.On(0x08009978, func() { note("BYE") })
	h.Skip(0x08005A00)
	h.Stub(lightPin, func(r [4]int) int {
		note([]string{"dark", "light"}[r[0]])
		h.Put(powerPin, 4) // POWER is let go
		return 0
	})
	h.On(paint, func() { l.paints = append(l.paints, painting{shot{f.ms(), h.Look()}, h.Byte(fromMain)}) })
	h.OnWrite(lightWide, lightWide+1, func(_, _, value int) { l.widths = append(l.widths, value) })
	h.PutHalf(0x200071C2, 0)
	h.PutByte(0x20000288, 0)
	h.Put(powerPin, 0)
	start := 0x0800C02C
	if v.dark {
		h.PutByte(screenOff, 1)
		h.Put(emu.Keys, 0x200)
		start = 0x0800D2B8
	}
	run(h, start, 0x0800C0BE)
	l.shots, l.end, l.last = f.shots, f.ms(), h.Look()
	l.keeps, l.taking = h.Byte(keeping), h.Word(0x200075F4)
	return l
})

func went(t testing.TB, choice int) *leaving { t.Helper(); return wentOff(t, offView{choice: choice}) }

func byes(t testing.TB) *leaving {
	t.Helper()
	return wentOff(t, offView{choice: ofStock, stock: true})
}

// And the light stays off: there is no picture that nobody can see, and nothing to wait for but the main unit.
func TestHoldingPOWERWithTheScreenOffSwitchesOff(t *testing.T) {
	t.Parallel()
	for _, choice := range []int{crt, band, ofStock} {
		check.Each(t, choice, func(t *testing.T) {
			v := offView{choice: choice, dark: true}
			l := wentOff(t, v)
			check.Equal(t, l.names(), []string{"saved", "asked", "dark"})
			check.That(t, *l.last == *l.before && len(l.paints) == 0 && len(l.widths) == 0, "something is seen")
			check.Between(t, l.at("asked"), 0, 210)
			check.Between(t, l.at("dark")-l.at("asked"), 0, v.usual()+120) // it answers after that time, and stock looks every 0.1 s
		})
	}
}

// holder is someone at the power button: its pin and the keys as the interrupts leave them, and stock's count of the time, a pass every 10 ms.
type holder struct {
	*Desk
	lit, off bool
}

func newHolder(d *Desk) *holder {
	p := &holder{Desk: d, lit: true}
	d.Stub(lightPin, func(r [4]int) int { p.lit = r[0] != 0; return 0 })
	d.On(0x0800C072, func() { p.off = true; d.Halt() }) // it does not come back from there
	d.PutByte(0x20000288, 0)
	p.wait(100, 0)
	return p
}

const keyPower = 0x200

func (p *holder) wait(ms, key int) {
	p.T.Helper()
	for range ms / 10 {
		p.Put(emu.Keys, key)
		p.Put(powerPin, 4)
		if key == keyPower {
			p.Put(powerPin, 0)
		}
		for range 20 { // every half ms
			p.Call(0x0800BFC4)
		}
		if !p.off {
			p.Go(0x0800D2B8, p.Enter())
		}
	}
}

func (p *holder) click(key int) { p.T.Helper(); p.wait(100, key); p.wait(100, 0) }

func (p *holder) is(lit, off bool, what string) {
	p.T.Helper()
	check.That(p.T, p.lit == lit && p.off == off, "%s: the light is on: %v, the radio is off: %v", what, p.lit, p.off)
}

func TestAClickAHoldAndTheKeysThatWakeIt(t *testing.T) {
	t.Parallel()
	p := newHolder(NewSaved(t))
	p.click(keyPower)
	p.is(false, false, "after a click")
	p.wait(5000, 0)
	p.is(false, false, "it stays off")
	p.click(keyPower)
	p.is(true, false, "a click is on again, however long it has been off")
	p.click(keyPower)
	p.click(0x84)
	p.is(true, false, "so is another key")
	p.click(keyPower)
	p.wait(600, keyPower)
	p.is(false, false, "not yet")
	p.wait(300, keyPower)
	check.That(t, p.off, "holding it for 0.75 s does not switch the radio off")
	p = newHolder(NewSaved(t))
	p.wait(600, keyPower)
	p.is(true, false, "with the screen on")
	p.wait(300, keyPower)
	check.That(t, p.off, "holding it for 0.75 s does not switch the radio off")
}

func TestStockDidNothing(t *testing.T) {
	t.Parallel()
	p := newHolder(NewDesk(t, "head"))
	p.click(keyPower)
	p.wait(5000, keyPower)
	p.is(false, false, "held for 5 s")
	p.wait(100, 0)
	p.is(true, false, "let go")
}

func TestStockIsStocksOwn(t *testing.T) {
	t.Parallel()
	ours, stock := went(t, ofStock), byes(t)
	check.Equal(t, stock.names(), []string{"saved", "BYE", "asked", "dark"})
	check.Equal(t, ours.names(), stock.names())
	check.That(t, *ours.last == *stock.last, "the last picture differs")
	check.Between(t, whole().count(func(x, y int) bool { return stock.last[y][x] != 0 }), 400, 10000)
	for n, e := range stock.events {
		check.Near(t, float64(ours.events[n].ms), float64(e.ms), 5, e.name)
	}
	check.That(t, len(ours.paints) == 0 && len(ours.widths) == 0, "something moves")
}

func TestItTakesNoLongerThanBYE(t *testing.T) {
	t.Parallel()
	for _, choice := range []int{crt, band} {
		check.Each(t, choice, func(t *testing.T) {
			l := went(t, choice)
			check.Equal(t, l.names(), []string{"saved", "asked", "dark", "dark"}) // stock's own at the end
			check.Between(t, l.at("asked")-l.at("saved"), 0, 5)
			check.Between(t, l.at("dark"), 700, 1050)
			check.That(t, l.end < byes(t).end+5, "%.0f ms, stock %.0f", l.end, byes(t).end)
			check.That(t, *l.last == emu.Picture{}, "something is left on the screen")
			check.Equal(t, l.keeps, 0)
		})
	}
}

// 1.6 s for slow dits, and with none at all stock's 3 s. The CRT collapses when it comes, or after 2.2 s.
func TestItWaitsForAMainUnitThatNeedsLonger(t *testing.T) {
	t.Parallel()
	for choice, more := range map[int]float64{crt: 900, band: 0} {
		check.Each(t, choice, func(t *testing.T) {
			slow, none := wentOff(t, offView{choice: choice, answer: 1650}), wentOff(t, offView{choice: choice, answer: never})
			check.Between(t, slow.end, 1650, 1800+more)
			check.Between(t, none.end, 2200, 4200+3*more)
			for _, l := range []*leaving{slow, none} {
				check.Equal(t, l.events[len(l.events)-1].name, "dark")
			}
		})
	}
}

var upperPart = part{0, 0, emu.WIDTH, 58} // below it there may be a new frame

// Until then it stands still. 1050: an older main unit.
func TestTheScreenCollapsesWhenTheSupplyIsCut(t *testing.T) {
	t.Parallel()
	for _, answer := range []int{60, 150, 300, 1050, 1650} {
		check.Each(t, answer, func(t *testing.T) {
			l := wentOff(t, offView{choice: crt, answer: answer})
			cut := float64(l.at("asked") + answer)
			n := slices.IndexFunc(l.shots, func(s shot) bool { return !upperPart.same(s.picture, l.before) })
			check.Between(t, l.shots[n].ms-cut, 0, 45) // kept when the next one begins: 20 ms later
			check.Near(t, float64(l.at("dark"))-cut, 800, 60)
			for n := 2; n < len(l.shots); n++ {
				check.That(t, l.shots[n].ms-l.shots[n-1].ms < 45, "it stands still for %.0f ms", l.shots[n].ms-l.shots[n-1].ms)
			}
		})
	}
}

func TestTheScreenShrinksToALineAndThenADot(t *testing.T) {
	t.Parallel()
	const line = 11 // from this picture on
	shots := went(t, crt).shots
	var rows, columns [][]int
	for _, s := range shots {
		y, x := lit(s.picture)
		rows, columns = append(rows, y), append(columns, x)
	}
	size := func(at []int) int { return len(at) }
	height, width := Map(rows, size), Map(columns, size)
	dark := slices.Index(height, 0)
	check.That(t, dark == len(shots)-1 && dark > 30 && dark < 42, "%d pictures, the first dark one is %d", len(shots), dark)
	check.That(t, upperPart.same(shots[0].picture, went(t, crt).before), "it does not begin with the screen")
	check.That(t, height[1] >= 116, "%d rows", height[1])
	check.Equal(t, height[3:line], []int{112, 102, 90, 75, 60, 42, 23, 2}) // once the white shows where it ends
	for _, y := range rows[3:dark] {
		check.That(t, inOnePiece(y) && math.Abs(middle(y)-63.5) <= 0.5, "not in one piece in the middle: %v", y)
	}
	check.Equal(t, []int{width[line], width[19], width[dark-1]}, []int{emu.WIDTH, 10, 4})
	var bright, times []float64
	for n := line; n < dark; n++ {
		check.That(t, height[n] <= 10, "%d: %d rows", n, height[n])
		check.That(t, n == dark-1 || width[n] >= width[n+1] && math.Abs(middle(columns[n])-79.5) <= 0.5, "%d: from %d to %d", n, columns[n][0], width[n])
		bright = append(bright, whole().brightness(shots[n].picture))
	}
	check.That(t, falls(bright), "it gets brighter: %v", bright)
	for _, s := range shots[1:] {
		times = append(times, s.ms)
	}
	for _, step := range Steps(times) {
		check.Between(t, step, 15, 45, "ms from one picture to the next")
	}
}

// In the empty part of the screen: as much red as green and blue.
func TestTheWhiteIsWhite(t *testing.T) {
	t.Parallel()
	for _, s := range went(t, crt).shots[:9] {
		times, rows := map[uint16]int{}, 0
		for _, row := range s.picture {
			if slices.ContainsFunc(row[:], func(c uint16) bool { return c != 0 }) {
				rows++
				for _, c := range row[:emu.WIDTH/2] {
					times[c]++
				}
			}
		}
		most := uint16(0)
		for c, n := range times {
			if n > times[most] {
				most = c
			}
		}
		red, green, blue := int(most&31), int(most>>5&63), int(most>>11)
		check.That(t, red == blue && max(green-2*red, 2*red-green) <= 1, "%.0f ms: red %d, green %d, blue %d", s.ms, red, green, blue)
	}
}

func TestTheBandFadesAndNothingElseMoves(t *testing.T) {
	t.Parallel()
	l := went(t, band)
	check.Equal(t, len(l.paints), 20)
	signals := Map(l.paints, func(p painting) int { return p.signal })
	check.That(t, pairs(signals, func(a, b int) bool { return a > b || a == 129 && b == 129 }) && signals[19] == 129, "the signal: %v", signals)
	frequency := part{0, 8, 104, 58}
	var scope, fall []float64
	for n, p := range l.paints {
		check.That(t, frequency.same(p.picture, l.paints[0].picture), "%d: the frequency changes", n)
	}
	seen := append(Map(l.paints, func(p painting) *emu.Picture { return p.picture }), l.shots[len(l.shots)-2].picture)
	for _, p := range seen[1:20] {
		scope = append(scope, part{0, 78, emu.WIDTH, 98}.brightness(p))
		fall = append(fall, part{0, 114, emu.WIDTH, 116}.brightness(p))
	}
	check.That(t, scope[18] < scope[0] && scope[9] < scope[0], "the scope: %v", scope)
	check.That(t, fall[18] < 0.7*fall[0], "the waterfall: %v", fall)
	check.Equal(t, l.bright, 639)
	widths := append([]int{l.bright}, l.widths...)
	check.That(t, falls(widths) && widths[len(widths)-1] == 0 && widths[1] > 560, "the light: %v", widths)
	check.Equal(t, l.taking, 0, "it takes frames again")
}

// The real interrupt runs every ms, and there is always a good frame in its buffer, with the band as it was.
func TestFramesFromTheMainUnitDoNotBringTheBandBack(t *testing.T) {
	t.Parallel()
	const inBuffer, spectrum = 0x20007664, 0x200056A8
	h := NewPainted(t, PaintedView{Frames: levels()[:12]})
	choose(h, band, crt)
	h.PutByte(0x20007601, 1, 0)
	h.Skip(0x0800E674, 0x080137FC, 0x080137D8, 0x08005324, 0x080052DC, 0x080052E8, lightPin)
	h.Returns(1, 0x08005308)
	h.PutByte(inBuffer, 120) // -136 dBm: weaker than where the S-meter goes to
	h.PutHalf(inBuffer+0x30, Flat(30)...)
	strongest := func() int { return slices.Max(emu.AsHalves(h.Read(spectrum, 2*emu.WIDTH))) }
	var taking, painted []int
	interrupt := func(int) {
		h.InterruptOn(onStack(h), 0x0800F914)
		taking = append(taking, strongest())
	}
	h.Put(0x200075F4, 1)
	h.SetReg(emu.SP, h.Stack)
	interrupt(1)
	check.Equal(t, taking, []int{30}) // as usual
	h.OnDelay = interrupt
	h.On(paint, func() { painted = append(painted, strongest()) })
	h.Call("switch_off") // the clock stands still here, so it waits in full
	check.That(t, len(taking) > 800 && len(painted) == 20, "%d ms, %d pictures", len(taking), len(painted))
	check.Equal(t, h.Byte(fromMain), 120)
	check.That(t, pairs(painted, func(a, b int) bool { return a+1 >= b }) && painted[0] > 26 && painted[19] <= 2, "the strongest: %v", painted)
	check.That(t, taking[len(taking)-1] <= 2, "it comes back")
	interrupt(1)
	interrupt(1)
	check.Equal(t, taking[len(taking)-1], 30) // and then again: its answer comes in such a frame
}

func TestAChoiceThatOnlyExistsForSwitchingOnIsCRTWhenSwitchingOff(t *testing.T) {
	t.Parallel()
	a, b := went(t, static).shots, went(t, crt).shots
	check.Equal(t, len(a), len(b))
	for n := range a {
		check.That(t, *a[n].picture == *b[n].picture, "picture %d differs", n)
	}
}
