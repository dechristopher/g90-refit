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

// Switching on: the start-up screen, and from there to the main screen.

const (
	clearLogo = 0x0800A640 // where stock goes on after it
	stackTop  = colorsAt + 0x200
	fullLight = 639 // for Backlight 80
	callAt    = 0x2000587C
	call      = "KI7QCF"
)

func lightFor(bright int) int { return 999 * bright / 125 }

// starting is stock's start-up routine from its first line until the screen is cleared for the main screen.
type starting struct {
	last   *emu.Picture
	shots  []shot
	end    float64
	widths []shotOfLight
	on     []float64 // when the light was switched on
	atLogo int       // how wide it was when the logo was there
	keeps  int
	stack  int // how many bytes of it are free, if the view asks for it
}

type shotOfLight struct {
	ms    float64
	width int
}

// onView is how it is switched on. The key is held after so many ms. Backlight is 80 if bright is 0.
type onView struct {
	choice     int
	callsign   string
	stock      bool
	key, after int
	slower     float64
	bright     int
	stack      bool
}

// begin does it. The radio can go on from there.
func begin(t testing.TB, v onView) (*film, *starting) {
	t.Helper()
	names, s := emu.HeadPatches(), &starting{}
	if v.stock {
		names = []string{"head"}
	}
	h := emu.NewHead(t, names...)
	*h.LCD = emu.Picture{}
	h.Call(0x08017280)
	h.Call(ClearScreen)
	h.Skip(0x0801315C, 0x08006F68, 0x080072D0, 0x080101A8, 0x08010D40, 0x0800F8E8, 0x08005980)
	h.PutHalf(0x4000082C, 999)
	h.PutHalf(lightWide, 300)
	if v.bright == 0 {
		v.bright = 80
	}
	h.Put(0x2000800C, v.bright)
	for at, size := range map[int]int{pixelsAt: 23 * emu.WIDTH, moreRows: 45 * emu.WIDTH, 0x20005A5C: 4 * emu.WIDTH, colorsAt: 0x200} {
		h.Write(at, bytes.Repeat([]byte{0x5A}, size)) // nobody clears this memory at power-on
	}
	if v.slower == 0 {
		v.slower = 1
	}
	var f *film
	h.Stub(lightPin, func(r [4]int) int { s.on = append(s.on, f.ms()); return 0 })
	h.OnWrite(lightWide, lightWide+1, func(_, _, value int) { s.widths = append(s.widths, shotOfLight{f.ms(), value}) })
	h.On(0x0800A5B8, func() { s.atLogo = h.Half(lightWide) })
	choose(h, crt, v.choice)
	if v.callsign != "" {
		h.Put(callAt, 0xAA, len(v.callsign))
		h.Write(callAt+8, append([]byte(v.callsign), 0))
	}
	f = newFilm(h, v.slower)
	if v.key != 0 {
		f.then = func(ms float64) {
			if ms >= float64(v.after) {
				h.Put(emu.Keys, v.key)
			}
		}
	}
	if v.stack {
		h.Write(stackTop, bytes.Repeat([]byte{0xA5}, h.Stack-stackTop))
	}
	run(h, 0x0800A494, clearLogo)
	s.shots, s.end, s.last, s.keeps = f.shots, f.ms(), h.Look(), h.Byte(keeping)
	if v.stack {
		s.stack = slices.IndexFunc(h.Read(stackTop, h.Stack-stackTop), func(b byte) bool { return b != 0xA5 })
	}
	return f, s
}

var started = newOnce(func(t testing.TB, v onView) *starting { _, s := begin(t, v); return s })

var (
	moving = []int{crt, band, static}
	all    = []int{crt, band, ofStock, static, light}
)

func eachChoice(t *testing.T, choices []int, f func(t *testing.T, choice int)) {
	t.Helper()
	for _, choice := range choices {
		check.Each(t, []string{"CRT", "band", "stock", "noise", "light"}[choice], func(t *testing.T) { f(t, choice) })
	}
}

func TestAllOfThemEndWithTheLogoAndTheWords(t *testing.T) {
	t.Parallel()
	for _, callsign := range []string{"", call, "K4SWL/P", "KI7QCF/QRP"} {
		check.Each(t, callsign, func(t *testing.T) {
			stock := started(t, onView{choice: ofStock, callsign: callsign})
			check.Equal(t, len(stock.shots), 1)
			rows, _ := lit(stock.last)
			want := [2]int{19, 107} // in the middle
			if callsign == "" {
				want = [2]int{28, 99}
			}
			check.Equal(t, [2]int{rows[0], rows[len(rows)-1]}, want)
			for _, choice := range all {
				s := started(t, onView{choice: choice, callsign: callsign})
				check.That(t, *s.last == *stock.last, "%d ends with something else", choice)
				check.Equal(t, s.keeps, 0)
				if slices.Contains(moving, choice) {
					check.That(t, len(s.shots) > 10, "%d: only %d pictures", choice, len(s.shots))
				} else {
					check.Equal(t, len(s.shots), 1, "it does not move")
				}
			}
		})
	}
}

// At least 0.7 s when nothing moves any more, and no less in all than stock's 1.1 s.
func TestThereIsTimeToReadIt(t *testing.T) {
	t.Parallel()
	for _, callsign := range []string{"", call} {
		check.Each(t, callsign, func(t *testing.T) {
			stock := started(t, onView{choice: ofStock, callsign: callsign, stock: true}).end
			for _, choice := range all {
				s := started(t, onView{choice: choice, callsign: callsign})
				ready := s.shots[slices.IndexFunc(s.shots, func(p shot) bool { return *p.picture == *s.last })].ms
				if choice == light {
					ready = s.widths[len(s.widths)-1].ms
				}
				check.That(t, s.end-ready > 690, "%d: %.0f ms to read it", choice, s.end-ready)
				check.Between(t, s.end, stock-25, 1680, "ms with", choice)
				if choice == crt || choice == ofStock {
					check.Near(t, s.end, stock, 25)
				}
			}
		})
	}
}

// Then there is no time left to wait, and less than none must not become a wait without end.
func TestItAlsoEndsOnAMuchSlowerProcessor(t *testing.T) {
	t.Parallel()
	eachChoice(t, []int{crt, band, static, light}, func(t *testing.T, choice int) {
		s := started(t, onView{choice: choice, callsign: call, slower: 80})
		check.Between(t, s.end, 1100, 12000)
		check.That(t, *s.last == *started(t, onView{choice: ofStock, callsign: call}).last, "it ends with something else")
	})
}

func TestALineOpens(t *testing.T) {
	t.Parallel()
	var wide, high []int
	for _, s := range started(t, onView{choice: crt, callsign: call}).shots {
		rows, columns := lit(s.picture)
		wide, high = append(wide, len(columns)), append(high, len(rows))
	}
	check.That(t, rises(wide[:5]) && slices.Max(high[:6]) <= 16, "first %v wide and %v high", wide[:5], high[:6])
	check.That(t, rises(high[6:11]) && slices.Max(high) > 80, "then %v high", high[6:])
}

// G, 9, 0, then REFIT from the bottom to the top, then the line in the zero. left: where stock would begin to write the name.
func TestTheLogoIsPutTogetherAndThenTheWordsCome(t *testing.T) {
	t.Parallel()
	for callsign, left := range map[string]int{"": 0, "K4SWL/P": 51, call: 55, "KI7QCF/QRP": 39} {
		check.Each(t, callsign, func(t *testing.T) {
			top, below := 28, 93
			var name part
			if callsign != "" {
				top, below = 19, 101
				name = part{0, 81, emu.WIDTH, 95}
			}
			detail, line := part{0, below, emu.WIDTH, below + 8}, part{94, top + 16, 97, top + 34}
			s := started(t, onView{choice: band, callsign: callsign})
			frames, final := pictures(s.shots), s.last
			without := func(p part) func(is func(x, y int) bool) bool { // the line in the zero comes last
				return func(is func(x, y int) bool) bool {
					return p.all(func(x, y int) bool { return x >= line.x0 && x < line.x1 && y >= line.y0 && y < line.y1 || is(x, y) })
				}
			}
			first := func(is func(f *emu.Picture) bool) int {
				n := slices.IndexFunc(frames, is)
				check.That(t, n >= 0, "a part never comes")
				return n
			}
			letters := []part{{25, top, 50, top + 50}, {54, top, 79, top + 50}, {83, top, 108, top + 50}, {114, top, 135, top + 50}}
			var begun, ready []int
			for _, p := range letters {
				rest := without(p)
				begun = append(begun, first(func(f *emu.Picture) bool { return !rest(func(x, y int) bool { return f[y][x] == 0 }) }))
				ready = append(ready, first(func(f *emu.Picture) bool { return rest(func(x, y int) bool { return f[y][x] == final[y][x] }) }))
			}
			begun = append(begun, first(func(f *emu.Picture) bool { return !line.dark(f) }))
			ready = append(ready, first(func(f *emu.Picture) bool { return line.same(f, final) }))
			for n := 1; n < 5; n++ {
				check.That(t, ready[n-1] < begun[n], "part %d begins with picture %d, and the one before is ready with %d", n, begun[n], ready[n-1])
			}
			check.That(t, line.all(func(x, y int) bool { return final[y][x] != 0 }), "the line has a gap")
			for n, p := range letters[:3] { // each comes up as a whole, in 5 steps
				reds := Map(frames[begun[n]:ready[n]+1], func(f *emu.Picture) (most int) {
					p.all(func(x, y int) bool { most = max(most, int(f[y][x]&31)); return true })
					return most
				})
				check.That(t, len(reds) == 5 && rises(reds), "%c: %v", "G90"[n], reds)
			}
			refit := letters[3]
			grows := Map(frames[begun[3]:ready[3]+1], func(f *emu.Picture) int {
				for y := refit.y0; ; y++ {
					if !(part{refit.x0, y, refit.x1, y + 1}).dark(f) {
						return y - refit.y0
					}
				}
			})
			steps := slices.Compact(slices.Clone(grows))
			check.That(t, falls(steps) && len(steps) == 10 && steps[9] == 0, "REFIT: its top is at %v", grows)
			for n, f := range frames[begun[4] : ready[4]+1] { // out of its middle
				rows := []int{}
				for y := line.y0; y < line.y1; y++ {
					if !(part{line.x0, y, line.x1, y + 1}).dark(f) {
						rows = append(rows, y-line.y0)
					}
				}
				check.That(t, len(rows) == 2*n+2 && rows[0]+rows[len(rows)-1] == 17, "the line, step %d: %v", n, rows)
			}
			check.Equal(t, ready[4]-begun[4], 8)
			var small []int // then the small line comes up, all of it
			letter := 0
			for n, f := range frames {
				if n <= ready[4] {
					check.That(t, name.dark(f), "%d: the name comes too early", n)
				}
				if detail.dark(f) {
					if !name.dark(f) { // a letter at a time, and each of them whole
						letter++
						end := left + 8*letter
						check.That(t, part{0, name.y0, end, name.y1}.same(f, final) && part{end, name.y0, emu.WIDTH, name.y1}.dark(f), "letter %d of the name", letter)
					}
					continue
				}
				check.That(t, detail.all(func(x, y int) bool { return (f[y][x] != 0) == (final[y][x] != 0) }), "a part of the small line")
				most := 0
				detail.all(func(x, y int) bool { most = max(most, int(f[y][x]>>5&63)); return true })
				small = append(small, most)
				check.That(t, len(small) < 5 || detail.same(f, final), "the small line is not ready")
			}
			check.Equal(t, letter, len(callsign))
			check.That(t, len(small) == 5 && rises(small), "the small line: %v", small)
		})
	}
}

// FUNC leads to stock's reset, which asks its question below what is there then.
func TestAKeyLeavesTheWholeLogoThere(t *testing.T) {
	t.Parallel()
	for _, callsign := range []string{"", call} {
		for _, after := range []int{30, 150, 330, 480, 650, 800} {
			check.Each(t, fmt.Sprint(callsign, " ", after), func(t *testing.T) {
				s := started(t, onView{choice: band, callsign: callsign, key: KeyFunc, after: after})
				check.That(t, *s.last == *started(t, onView{choice: band, callsign: callsign}).last, "a part of it is not there")
			})
		}
	}
}

func TestTheNoiseClearsAndTheLogoIsInIt(t *testing.T) {
	t.Parallel()
	for _, callsign := range []string{"", "KI7QCF/QRP"} {
		check.Each(t, callsign, func(t *testing.T) {
			s := started(t, onView{choice: static, callsign: callsign})
			final, free := s.last, 24 // rows above the logo
			if callsign != "" {
				free = 18
			}
			check.That(t, whole().dark(s.shots[0].picture), "the first is not empty")
			shots := s.shots[1:]
			check.Equal(t, len(shots), 18)
			steps := Steps(Map(shots, func(p shot) float64 { return p.ms }))
			check.That(t, Spread(steps) < 2 && shots[17].ms < 600, "%.0f ms, in steps of %.1f to %.1f", shots[17].ms, Least(steps), Most(steps))
			empty := whole().count(func(x, y int) bool { return final[y][x] == 0 })
			var noisy, there []float64
			for _, p := range pictures(shots) {
				noise := whole().count(func(x, y int) bool { return final[y][x] == 0 && p[y][x] != 0 })
				logo := whole().count(func(x, y int) bool { return final[y][x] != 0 && p[y][x] == final[y][x] })
				noisy = append(noisy, float64(noise)/float64(empty))
				there = append(there, float64(logo)/float64(emu.WIDTH*emu.HEIGHT-empty))
			}
			check.That(t, noisy[0] > 0.9 && falls(noisy) && noisy[17] == 0, "the noise: %v", noisy) // the darkest grains are black
			check.That(t, there[0] < 0.02 && there[17] == 1 && there[8] > 0.3, "the logo: %v", there)
			check.That(t, related(there, noisy) < -0.99, "one is not there as much as the other has gone: %.3f", related(there, noisy))
			var before []float64
			for n, p := range pictures(shots[:12]) { // static has no pattern: not across, not down, and not from one to the next
				grain := func(x, y int) float64 { return float64(p[2*y][2*x] >> 5 & 63) } // by their green
				var a, right, down, two, next []float64
				for y := range free / 2 {
					for x := range emu.WIDTH / 2 {
						check.Equal(t, p[2*y][2*x], p[2*y+1][2*x+1], "a grain is a square")
						a = append(a, grain(x, y))
						if x < emu.WIDTH/2-2 && y < free/2-1 {
							right, down, two, next = append(right, grain(x+1, y)), append(down, grain(x, y+1)), append(two, grain(x+2, y)), append(next, grain(x, y))
						}
					}
				}
				for _, other := range [][]float64{right, down, two} {
					check.Near(t, related(next, other), 0, 0.15, "a pattern in", n)
				}
				if before != nil {
					check.Near(t, related(before, a), 0, 0.15, "a pattern from one to the next")
				}
				before = a
				red, blue := 0, 0
				part{0, 0, emu.WIDTH, free}.all(func(x, y int) bool { red, blue = max(red, int(p[y][x]&31)), max(blue, int(p[y][x]>>11)); return true })
				check.That(t, red <= blue && blue <= 24, "red %d, blue %d: not a cold gray, or glaring", red, blue)
			}
		})
	}
}

// From dark to what Backlight says. Nothing is seen before: the light is off when it is switched on, while the screen is still empty.
func TestTheLightComesUpAndTheLogoIsThere(t *testing.T) {
	t.Parallel()
	for _, bright := range []int{10, 45, 100} {
		check.Each(t, bright, func(t *testing.T) {
			s, full := started(t, onView{choice: light, callsign: call, bright: bright}), lightFor(bright)
			w := s.widths
			widths := Map(w, func(l shotOfLight) int { return l.width })
			check.That(t, len(s.on) == 1 && widths[0] == 0 && w[0].ms <= s.on[0], "it is switched on at %v, with %v", s.on, w[0])
			check.Equal(t, [2]int{s.atLogo, widths[len(widths)-1]}, [2]int{0, full})
			check.That(t, slices.IsSorted(widths), "it gets darker: %v", widths)
			check.That(t, len(slices.Compact(slices.Clone(widths))) > min(60, full/2), "the steps are large")
			begins, ends := w[1].ms, w[len(w)-1].ms
			check.Between(t, ends-begins, 650, 750, "ms")
			check.That(t, s.end-ends > 300, "%.0f ms to read it", s.end-ends)
			for n := 2; n < len(w); n++ {
				check.That(t, w[n].ms-w[n-1].ms < 13, "%.0f ms without a step", w[n].ms-w[n-1].ms)
			}
			half := float64(widths[1+len(widths[1:])/2])
			check.Between(t, half, 0.2*float64(full), 0.3*float64(full)+1) // to the eye that is about half
		})
	}
}

func TestTheOthersHaveTheirLightAtOnce(t *testing.T) {
	t.Parallel()
	eachChoice(t, []int{crt, band, ofStock, static}, func(t *testing.T, choice int) {
		s := started(t, onView{choice: choice, callsign: call, bright: 45})
		check.Equal(t, Map(s.widths, func(l shotOfLight) int { return l.width }), []int{lightFor(45)})
	})
}

func TestAKeyMakesItLightAtOnce(t *testing.T) {
	t.Parallel()
	for _, after := range []int{0, 300} {
		s := started(t, onView{choice: light, callsign: call, key: KeyDial, after: after})
		check.Equal(t, s.widths[len(s.widths)-1].width, fullLight)
		check.That(t, s.end < float64(max(after, 100)+70), "it goes on after %.0f ms", s.end)
	}
}

// Stock looks at the keys when 100 ms have passed. FUNC held then leads to its reset.
func TestAKeyEndsItButPOWERDoesNot(t *testing.T) {
	t.Parallel()
	eachChoice(t, all, func(t *testing.T, choice int) {
		alone := started(t, onView{choice: choice, callsign: call}).end
		for _, after := range []int{0, 150, 400, 700} {
			for _, key := range []int{KeyFunc, KeyDial} {
				end := started(t, onView{choice: choice, callsign: call, key: key, after: after}).end
				check.That(t, end < float64(max(after, 100)+70), "key %#x after %d ms: it goes on after %.0f", key, after, end)
			}
			check.Near(t, started(t, onView{choice: choice, callsign: call, key: keyPower, after: after}).end, alone, 5)
		}
	})
}

// ---- and from there to the main screen ----

const (
	loop         = 0x08009414 // stock's main loop
	onePass      = 0x0800D2B8
	keysEveryMs  = 0x080132C0
	darkFor      = 300 // ms at most
	noData       = -1
	mainScreenIs = 0x0800A7E6
)

// aFrame is what the link does with one from the main unit.
func aFrame(h *emu.Head, n int) {
	h.PutHalf(0x200056A8, levels()[n]...)
	h.Put(fromMain, 0x3000A0C8, 0x01810010, 0)
	h.PutByte(newFrame, 1)
}

// moment is the light and the screen in one ms.
type moment struct {
	ms      float64
	width   int
	picture *emu.Picture
}

// arriving has every ms from the end of the start-up screen on, in the interrupt that comes then.
type arriving struct {
	seen            []moment
	cleared         float64
	logo            *emu.Picture
	asked, answered []float64
	isSetUp         bool
}

// after are those after the logo has gone.
func (a *arriving) after() []moment { return a.seen[a.firstAt(a.cleared+1):] }

func (a *arriving) firstAt(ms float64) int {
	return slices.IndexFunc(a.seen, func(m moment) bool { return m.ms > ms })
}

func (a *arriving) end() moment { return a.seen[len(a.seen)-1] }

// lit is the first moment with some light after the logo has gone.
func (a *arriving) lit() moment {
	after := a.after()
	return after[slices.IndexFunc(after, func(m moment) bool { return m.width > 0 })]
}

// arrivalView is what happens then. The first frame comes after so many ms, or never.
type arrivalView struct {
	choice, bright, data int
	lastKeys             int
	noLoops              bool // the main loop does not come around
	focus                bool // CW Focus is on
	first                bool // nobody has set the country yet, and EXIT is pressed half a second after the radio asks for it
}

var arrives = newOnce(func(t testing.TB, v arrivalView) *arriving { a, _ := arrive(t, v); return a })

func arrive(t testing.TB, v arrivalView) (*arriving, *emu.Head) {
	t.Helper()
	f, s := begin(t, onView{choice: v.choice, callsign: call, bright: v.bright})
	h, a, start := f.Head, &arriving{logo: s.last}, f.ms()
	now := func() float64 { return f.ms() - start }
	h.Skip(0x0800597C, keysEveryMs)
	h.Put(0x200071A0, v.lastKeys)
	h.PutByte(CWView, map[bool]int{true: FocusThin}[v.focus])
	h.PutByte(OurSaved+86, map[bool]int{false: 0x80}[v.first])
	var cleared []float64
	inside, passes := false, 0
	f.then = func(float64) {
		if inside {
			return
		}
		inside = true
		h.InterruptOn(onStack(h), "each_ms")
		m := moment{ms: now(), width: h.Half(lightWide)}
		if n := len(a.seen); n > 0 && *a.seen[n-1].picture == *h.LCD { // mostly: a copy of every ms would need 1 GB for all these tests
			m.picture = a.seen[n-1].picture
		} else {
			m.picture = h.Look()
		}
		a.seen = append(a.seen, m)
		if a.asked != nil {
			key := 0
			if since := now() - a.asked[0]; since > 500 && since < 550 {
				key = KeyExit
			}
			h.Put(emu.Keys, key)
		}
		inside = false
	}
	h.On(ClearScreen, func() { cleared = append(cleared, now()) })
	if v.first {
		h.On(h.Address("first_start")&^1, func() {
			if a.asked == nil {
				a.asked = []float64{now()}
			}
		})
		h.On(h.Address("country_is_set")&^1, func() { a.answered = append(a.answered, now()) })
	}
	if v.data == 0 {
		aFrame(h, 0)
	}
	run(h, clearLogo, mainScreenIs)
	h.On(onePass, func() { passes++ })
	last := cleared[0] + darkFor + 400
	if v.first {
		last += 1000
	}
	for n := 0; now() < last; {
		if v.data != noData && now() >= float64(v.data+85*n) {
			aFrame(h, n)
			n++
		}
		if !v.noLoops {
			run(h, loop, loop+4)
		}
		h.SetReg(emu.SP, h.Stack)
		f.clock.Add(1000)
	}
	check.That(t, v.noLoops || passes > 100, "only %d passes of the main loop", passes)
	f.then = func(float64) {}
	a.cleared, a.isSetUp = cleared[0], h.Call("is_set_up") != 0
	return a, h
}

// Down on the start-up screen, up on a main screen that is complete, and nothing changes at once in between.
func TestItFadesToTheMainScreen(t *testing.T) {
	t.Parallel()
	for choice, bright := range map[int]int{crt: 80, band: 80, ofStock: 45, static: 100, light: 10} {
		check.Each(t, choice, func(t *testing.T) {
			a, full := arrives(t, arrivalView{choice: choice, bright: bright}), float64(lightFor(bright))
			check.Between(t, a.cleared, 140, 175, "ms")
			before := a.seen[:slices.IndexFunc(a.seen, func(m moment) bool { return m.ms >= a.cleared-1 })]
			width := func(m moment) float64 { return float64(m.width) }
			check.That(t, width(before[0]) > 0.8*full && width(before[len(before)-1]) <= 0.01*full+1, "from %v to %v", before[0].width, before[len(before)-1].width)
			for n, m := range before {
				check.That(t, *m.picture == *a.logo, "the logo changes")
				if n > 0 {
					check.Between(t, width(before[n-1])-width(m), 0, 0.13*full+1, "a step down")
				}
			}
			var up []moment
			dark := 0.0
			for _, m := range a.after() {
				if m.width == 0 {
					dark = m.ms
				} else {
					up = append(up, m)
				}
			}
			check.That(t, dark-a.cleared < 120, "dark for %.0f ms", dark-a.cleared) // what the head needs to draw the main screen, and the first steps
			for n := 1; n < len(up); n++ {
				check.Between(t, width(up[n])-width(up[n-1]), 0, 0.05*full+1, "a step up")
			}
			check.Equal(t, width(a.end()), full)
			done := up[slices.IndexFunc(up, func(m moment) bool { return width(m) == full })].ms
			check.That(t, done < 500 && done-up[0].ms < 245 && (bright < 20 || done-up[0].ms > 190), "up in %.0f ms, after %.0f", done-up[0].ms, done)
			half := up[slices.IndexFunc(up, func(m moment) bool { return m.ms > (up[0].ms+done)/2 })]
			check.Between(t, width(half), 0.15*full, 0.45*full+1) // to the eye that is about half
		})
	}
}

var (
	volts = part{118, 0, emu.WIDTH, 12}
	dbm   = part{100, 76, emu.WIDTH, 88}
)

// Or one would see 00.0V and -256dBm, which stock shows until the first frame is there.
func TestTheLightWaitsForTheMainUnitButNotForLong(t *testing.T) {
	t.Parallel()
	empty := arrives(t, arrivalView{data: noData}).end().picture // what a head shows that hears nothing
	for _, data := range []int{0, 260, 400, noData} {
		check.Each(t, data, func(t *testing.T) {
			a := arrives(t, arrivalView{data: data})
			dark := 0.0
			for _, m := range a.after() {
				if m.width == 0 {
					dark = m.ms - a.cleared
				}
			}
			first := a.lit().picture
			if data == noData {
				check.Between(t, dark, darkFor, darkFor+40)
				check.That(t, volts.same(first, empty), "there is a voltage")
			} else {
				check.That(t, dark < max(120, float64(data)-a.cleared+60), "dark for %.0f ms", dark)
				check.That(t, !volts.same(first, empty) && !dbm.same(first, empty), "no voltage, or no signal")
			}
			check.Equal(t, a.end().width, fullLight)
		})
	}
}

// Once, on a main screen that is complete. After EXIT it is there again, as if nothing had been asked.
func TestTheFirstStartAsksWhenTheLightIsUp(t *testing.T) {
	t.Parallel()
	a, usual := arrives(t, arrivalView{first: true}), arrives(t, arrivalView{})
	check.That(t, len(a.asked) == 1 && len(a.answered) == 1, "asked at %v, answered at %v", a.asked, a.answered)
	asked, answered := a.asked[0], a.answered[0]
	name := part{3, 0, 59, 14}
	question := a.seen[a.firstAt(asked+200)].picture
	after := a.after()
	up := after[slices.IndexFunc(after, func(m moment) bool { return m.width == fullLight })].ms
	check.That(t, up <= asked && asked < 700, "asked after %.0f ms, and the light is up after %.0f", asked, up)
	check.Between(t, answered-asked, 500, 600)
	during, then := 0, 0
	for _, m := range a.seen {
		is := name.same(m.picture, question)
		switch {
		case m.ms < asked:
			check.That(t, !is, "%.0f ms: the question is too early", m.ms)
		case m.ms > asked+60 && m.ms < answered-1:
			if during == 0 {
				check.Equal(t, emu.Reader{Picture: m.picture, T: t}.Text(3, 0, 7, emu.Large).Text, "Country")
			}
			during++
			check.That(t, is, "%.0f ms: the question has gone", m.ms)
		case m.ms > answered+120:
			then++
			check.That(t, !is, "%.0f ms: the question is still there", m.ms)
		}
		check.That(t, m.ms <= asked || m.width == fullLight, "%.0f ms: the light changes", m.ms)
	}
	check.That(t, during > 400 && then > 300, "%d ms with the question, %d after it", during, then)
	for _, p := range []part{volts, {0, 0, 118, 12}} {
		check.That(t, p.same(a.end().picture, usual.end().picture), "the main screen differs")
	}
	check.That(t, !volts.dark(a.end().picture), "there is no voltage")
	check.That(t, a.isSetUp, "it would ask again")
}

// A menu, say, is a loop of its own. The interrupt goes on in it.
func TestTheLightDoesNotDependOnTheMainLoop(t *testing.T) {
	t.Parallel()
	a := arrives(t, arrivalView{data: noData, noLoops: true})
	check.Between(t, a.lit().ms-a.cleared, darkFor, darkFor+40)
	check.Equal(t, a.end().width, fullLight)
}

// As in stock, and the light stays for the question of its reset. POWER is still down when it was held to switch on.
func TestWithAKeyDownItGoesOnAtOnce(t *testing.T) {
	t.Parallel()
	for key, fades := range map[int]bool{0: true, keyPower: true, KeyDial: false, KeyFunc: false} {
		check.Each(t, key, func(t *testing.T) {
			a := arrives(t, arrivalView{lastKeys: key})
			dark := slices.ContainsFunc(a.seen, func(m moment) bool { return m.width == 0 })
			if fades {
				check.That(t, dark && a.cleared > 140, "it does not fade")
				return
			}
			check.That(t, !slices.ContainsFunc(a.seen, func(m moment) bool { return m.width != fullLight }), "the light changes")
			check.That(t, a.cleared < 5, "it waits for %.0f ms", a.cleared)
		})
	}
}

// Backlight can be set again, and the keys are looked at every ms as before.
func TestThenTheLightIsLeftAlone(t *testing.T) {
	t.Parallel()
	_, h := arrive(t, arrivalView{choice: ofStock})
	h.PutHalf(lightWide, 123)
	writes, looks, passes := 0, 0, 0
	h.On(keysEveryMs, func() { looks++ })
	h.On(onePass, func() { passes++ })
	h.OnWrite(lightWide, lightWide+1, func(_, _, _ int) { writes++ })
	for range 400 {
		h.Call("each_ms")
	}
	for range 20 {
		run(h, loop, loop+4)
	}
	check.Equal(t, h.Half(lightWide), 123)
	check.Equal(t, []int{writes, looks, passes}, []int{0, 400, 20}, "changes, looks at the keys, passes")
}

// ---- the choices, and the memory ----

// It is saved as 2 all the same, also where there are four. When switching off, 3 does not exist.
func TestTheListEndsWithStock(t *testing.T) {
	t.Parallel()
	for name, wanted := range map[string][]int{"power_off": {0, 1, 2, 0}, "power_on": {0, 1, 4, 2, 3}} {
		for n, want := range wanted {
			h, isOn := emu.NewHead(t, emu.HeadPatches()...), name == "power_on"
			if isOn {
				choose(h, crt, n)
			} else {
				choose(h, n, crt)
			}
			at := h.Address(name)
			last := 2
			if isOn {
				last = 4
			}
			check.Equal(t, h.Half(at+2), last)
			check.Equal(t, h.Call(h.Word(at+4)&^1, h.Half(at)), want, name, n)
		}
	}
}

// One of them is saved in another place than the rest.
func TestAnyChoiceCanFollowAnyOther(t *testing.T) {
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	at := h.Address("power_on")
	now, change := h.Word(at+4)&^1, h.Word(at+8)&^1
	for _, n := range []int{3, 4, 3, 0, 3, 1, 3, 2, 4, 2, 3, 3, 0} {
		off := h.Byte(FilterMode) & 0x3F
		h.Call(change, 1, n)
		check.Equal(t, h.Call(now, 1), n)
		check.Equal(t, h.Byte(FilterMode)&0x3F, off)
	}
}

// A pattern in it is still there after a session with menus, lists and the main screen, and the stack stays clear of it.
func TestTheMemoryForThePictureIsUsedByNothingElse(t *testing.T) {
	t.Parallel()
	d, free := NewSaved(t), map[int]int{pixelsAt: 23 * emu.WIDTH, pictureAt: 0x28, moreRows: 45 * emu.WIDTH, colorsAt: 0x200}
	for at, size := range free {
		d.Write(at, bytes.Repeat([]byte{0xA5}, size))
	}
	d.PutByte(keeping, 0)
	d.System(ByVolume(8), Key(KeyDial), Key(KeyDial), ByDial(1), Key(KeyDial), Key(KeyOK), Key(KeyNext), Close)
	d.Passes(5)
	d.Choose(KeyMW, 1, KeyExit)
	for _, row := range levels() {
		d.Spectrum(row)
		d.Passes(1)
	}
	for at, size := range free {
		check.Equal(t, d.Read(at, size), bytes.Repeat([]byte{0xA5}, size), fmt.Sprintf("%#x", at))
	}
	check.Equal(t, d.Byte(keeping), 0)
}

// Down to the colors. The interrupts need up to 400 bytes on top of it.
func TestThereIsRoomForTheStack(t *testing.T) {
	t.Parallel()
	const top = 0x2000C000
	for _, choice := range []int{crt, band} {
		for _, day := range []bool{false, true} {
			check.Each(t, fmt.Sprint(choice, " ", day), func(t *testing.T) {
				h := busy(t, everything)
				h.PutByte(Newer, map[bool]int{true: 1}[day])
				h.Call("use_daylight")
				h.Write(stackTop, bytes.Repeat([]byte{0xA5}, top-stackTop))
				choose(h, choice, crt)
				h.Stack = top - 0x100 // the main loop's own share
				h.Skip(lightPin)
				newFilm(h, 1)
				h.Call("switch_off")
				free := slices.IndexFunc(h.Read(stackTop, top-stackTop), func(b byte) bool { return b != 0xA5 })
				check.That(t, free > 600, "only %d bytes are free", free)
			})
		}
	}
	eachChoice(t, []int{crt, band, static, light}, func(t *testing.T, choice int) {
		free := started(t, onView{choice: choice, callsign: "KI7QCF/QRP", stack: true}).stack
		check.That(t, free > 600, "at the start only %d bytes are free", free)
	})
}

// ---- dit dit, and the cut together with the picture ----

func TestTheHeadAsksForThem(t *testing.T) {
	t.Parallel()
	d := NewDesk(t)
	h := d.Head
	h.PutByte(0x20007601, 1, 0)
	h.Skip(0x0800E674, 0x080137FC, 0x08005324, 0x08005308)
	var last []byte
	h.Stub(0x080137D8, func(r [4]int) int { last = h.Read(r[0], r[1]); return 0 })
	send := func() (extra, beeps, flags int) {
		h.Put(0x200075FC, 0)
		h.Call(0x0800F914)
		return int(last[0x37]), int(last[0x2B] >> 3 & 1), int(last[0x25] >> 7)
	}
	flags := h.Word(Settings + AtFlags)
	const none, tunes, dits = 0, 1, 2 // of the choices for the sound
	for n := range 3 {
		h.Put(0x20008070, map[bool]int{true: 1}[n == tunes])
		h.PutByte(FilterMode+1, h.Byte(FilterMode+1)&0x7F|map[bool]int{true: 0x80}[n == dits])
		asked := map[int]int{dits: ditDit}[n]
		for off, more := range map[int]int{crt: together, band: 0, ofStock: 0, static: together} { // the picture and the supply end at once
			choose(h, off, crt)
			for _, leaves := range []int{0, 1} { // the rest of the time the byte is as it was
				h.Put(Settings+AtFlags, flags|leaves*switchOff)
				extra, beeps, bit := send()
				check.Equal(t, []int{extra, beeps, bit}, []int{asked | leaves*more, map[int]int{tunes: 1}[n], leaves}, "sound", n)
			}
		}
		h.Put(Settings+AtFlags, flags)
	}
	h.Put(0x20008070, 1) // an older head has saved "Enable" since
	extra, beeps, _ := send()
	check.Equal(t, []int{extra & ditDit, beeps}, []int{0, 1})
}
