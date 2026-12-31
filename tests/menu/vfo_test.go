package menu

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// VFO A/B Split in the system menu: what each VFO has for itself, and what they share.

type separate int

const (
	ownOff separate = iota
	ownBasic
	ownFull
	ownNever // what an older firmware leaves
)

func (s separate) String() string { return [...]string{"Off", "Basic", "Full", "never saved"}[s] }

const (
	inUse       = Settings + 0x36
	otherVFO    = OurSaved + 88 // what the VFO that is not in use has. Behind it is the choice
	newerVolume = Newer + 6
	notchState  = 0x20008900
	drawnVFO    = 0x2027 // for Redraw: all that depends on the VFO
	loadButton  = 0x0800A9F8
)

// setting is where one of them is, and which bits of it. This is all that may change with the VFO, besides what stock has for each.
type setting struct {
	name     string
	at, size int
	mask     int // 0: all of it
	since    separate
	sends    bool // it is that of the VFO that sends
}

var settings = []setting{
	{"RIT", Settings + 0x54, 2, 0, ownBasic, false},
	{"RIT, the button", 0x20008860, 2, 0, ownBasic, false},
	{"XIT", Settings + 0x56, 2, 0, ownBasic, true},
	{"XIT, the button", 0x20008862, 2, 0, ownBasic, true},
	{"span", Settings + 0x58, 1, 0, ownBasic, false},
	{"span before Span Wide", Settings + 0x5F, 1, 0x7F, ownBasic, false},
	{"averaging", Settings + 0x32, 1, 0xF0, ownBasic, false},
	{"filters", 0, 0, 0, ownBasic, false},
	{"volume", 0, 0, 0, ownBasic, false},
	{"notch, saved", OurSaved, 8, 0, ownFull, false},
	{"notch", notchState, 24, 0, ownFull, false},
	{"notch on", notchState + 24, 1, 0, ownFull, false},
	{"peak on", 0x20008874, 1, 0, ownFull, false},
	{"peak width", Settings + 0x5C, 1, 0x0C, ownFull, false},
	{"NR", Settings + 0x59, 1, 0xE0, ownFull, false},
	{"auto notch", Settings + 0x5A, 1, 1, ownFull, false},
	{"NB", Settings + 0x24, 1, 0x10, ownFull, false},
	{"NB level and width", Settings + 0x2E, 1, 0, ownFull, false},
	{"step", Settings + 0x34, 1, 0, ownFull, false},
	{"scroll", Settings + 0x5A, 1, 6, ownFull, false},
}

func (s setting) isOwn(how separate) bool { return how != ownOff && how != ownNever && how >= s.since }

func named(name string) setting {
	return settings[slices.IndexFunc(settings, func(s setting) bool { return s.name == name })]
}

// get reads one of them.
func get(d *Desk, name string) string {
	switch name {
	case "volume":
		return string(emu.Words(d.Word(Settings+AtVolume) & VolumeBits))
	case "filters":
		var out []byte
		for _, at := range filterTables(d) {
			out = slices.Concat(out, d.Read(at, 4), d.Read(at+12, 16))
		}
		return string(out)
	}
	s := named(name)
	value := d.Read(s.at, s.size)
	if s.mask != 0 {
		value[0] &= byte(s.mask)
	}
	return string(value)
}

func put(d *Desk, name, value string) {
	data := []byte(value)
	switch name {
	case "volume":
		d.Put(Settings+AtVolume, d.Word(Settings+AtVolume)&^VolumeBits|emu.AsWords(data)[0])
		return
	case "filters":
		for n, at := range filterTables(d) {
			d.Write(at, data[20*n:20*n+4])
			d.Write(at+12, data[20*n+4:20*n+20])
		}
		return
	}
	s := named(name)
	if s.mask != 0 {
		data[0] |= byte(d.Byte(s.at) &^ s.mask)
	}
	d.Write(s.at, data)
}

func filterTables(d *Desk) []int { return emu.AsWords(d.Read(0x20000014, 20)) }

type values map[string]string

func all(d *Desk) values {
	out := values{}
	for _, s := range settings {
		out[s.name] = get(d, s.name)
	}
	return out
}

func (v values) with(name, value string) values {
	out := values{name: value}
	for n, old := range v {
		if n != name {
			out[n] = old
		}
	}
	return out
}

func equalValues(t *testing.T, got, want values, what ...any) {
	t.Helper()
	for _, s := range settings {
		check.That(t, got[s.name] == want[s.name], "%s %s: got %x, want %x", fmt.Sprint(what...), s.name, got[s.name], want[s.name])
	}
}

// volumeAt is what the radio makes of a step.
func volumeAt(t testing.TB, step int) string {
	h := emu.NewHead(t, emu.HeadPatches()...)
	h.Put(Settings+AtVolume, 0)
	h.Call("change_volume", step)
	return string(emu.Words(h.Word(Settings+AtVolume) & VolumeBits))
}

// anyValue is something that the controls could have set there. The filters are for Filter Mode Simple.
func anyValue(t testing.TB, name string, r *rand.Rand) string {
	from := func(low, high int) int { return low + r.IntN(high-low+1) }
	bits := func(shift, count int) string { return string([]byte{byte(r.IntN(count) << shift)}) }
	half := func(n int) string { return string(emu.Halves(n)) }
	switch name {
	case "RIT", "RIT, the button":
		return half(from(-500, 500))
	case "XIT", "XIT, the button":
		return half(2 * from(-500, 500))
	case "volume":
		return volumeAt(t, r.IntN(40))
	case "span", "span before Span Wide":
		codes := []int{0}
		for code := 41; code < 56; code++ {
			codes = append(codes, code)
		}
		return string([]byte{byte(codes[r.IntN(len(codes))])})
	case "averaging":
		return string([]byte{byte(from(1, 10) << 4)})
	case "filters":
		var out []byte
		for n, limits := range [][3]int{{50, 4600, 50}, {50, 4600, 50}, {-700, 700, 50}, {0, 3000, 0}, {0, 4500, 0}} {
			low, high, on := 0, 0, 0
			if n < 3 {
				for low == high {
					low, high = limits[0]+50*r.IntN((limits[1]-limits[0])/50+1), limits[0]+50*r.IntN((limits[1]-limits[0])/50+1)
				}
				low, high, on = min(low, high), max(low, high), r.IntN(2)
			} else {
				high = 50 * from(1, limits[1]/50)
				low = -high
			}
			out = append(out, emu.Words(on, low, high, low, high)...)
		}
		return string(out)
	case "notch, saved":
		return string(emu.Words(int(r.Uint32()), int(r.Uint32())))
	case "notch":
		var out []byte
		for range 4 {
			out = append(out, emu.Words(from(1_800_000, 29_999_999))...)
		}
		return string(append(out, emu.Halves(from(-6000, 5999), from(-6000, 5999), from(-6000, 5999), from(-6000, 5999))...))
	case "notch on":
		return bits(0, 16)
	case "peak on", "auto notch":
		return bits(0, 2)
	case "peak width":
		return bits(2, 4)
	case "NR":
		return bits(5, 8)
	case "NB":
		return bits(4, 2)
	case "NB level and width":
		return string([]byte{byte(from(0, 10)<<4 | from(0, 10))})
	case "step":
		return bits(0, 5)
	case "scroll":
		return bits(1, 4)
	}
	panic(name)
}

func putAny(d *Desk, r *rand.Rand) {
	for _, s := range settings {
		put(d, s.name, anyValue(d.T, s.name, r))
	}
}

// having is a radio in Filter Mode Simple where each VFO may have its own. A mode is for both, or -1.
func having(t testing.TB, how separate, mode int) *Desk {
	t.Helper()
	d := NewSaved(t)
	d.PutByte(FilterMode, Simple.Byte())
	d.PutByte(Settings+0x5F, 0)
	d.Call("mode_chosen", 0)
	put(d, "volume", volumeAt(t, 20)) // stock's own is half a dB beside a step
	if mode >= 0 {
		d.SetMode(0, mode)
		d.SetMode(1, mode)
	}
	choose(d, how)
	return d
}

func choose(d *Desk, how separate) {
	d.PutByte(otherVFO+37, d.Byte(otherVFO+37)&^3|int(how))
	d.Passes(1)
}

// withFunc is FUNC, then the key. FUNC stays on until it is pressed again.
func withFunc(d *Desk, key int) {
	d.T.Helper()
	d.Press(KeyFunc)
	d.Press(key)
	d.Press(KeyFunc)
	check.Equal(d.T, d.Byte(FuncIsOn), 0, "FUNC is still on")
}

func switchSplit(d *Desk) { d.T.Helper(); withFunc(d, KeyAGC) }

func setXIT(d *Desk, hz int) {
	d.T.Helper()
	d.Press(KeyFunc)
	setRIT(d, hz)
}

// setRIT turns the dial by so many Hz, after holding it.
func setRIT(d *Desk, hz int) {
	d.T.Helper()
	d.Hold(KeyDial)
	d.Tune(hz)
	d.Press(KeyDial)
}

func active(d *Desk) int { return d.Byte(inUse) & 1 }

func offsets(d *Desk, rit, xit int) {
	d.T.Helper()
	check.Equal(d.T, [2]int{d.RIT(), d.XIT()}, [2]int{rit, xit}, "RIT and XIT")
}

// drawnRight looks whether everything on the screen is there after drawing all of it anew, too.
func drawnRight(d *Desk) *emu.Picture {
	d.T.Helper()
	d.Passes(5)
	was := d.Look()
	d.Call(0x0800BCC0)
	d.Passes(5)
	check.That(d.T, *was == *d.LCD, "drawing it anew changes the columns %v", ColumnsWhere(0, Differs(was, d.LCD)))
	return was
}

// ---- all of it against a model ----

func TestAnyOrder(t *testing.T) {
	// Changes, the A/B key, split and A=B, as they come. Each VFO has its own of what is separate, XIT that of the VFO that sends.
	t.Parallel()
	for _, how := range []separate{ownOff, ownBasic, ownFull, ownNever} {
		for seed := range 4 {
			check.Each(t, fmt.Sprint(how, seed), func(t *testing.T) {
				r, d := emu.Rand(seed), having(t, how, -1)
				own, both := [2]values{all(d), all(d)}, all(d)
				split := 0
				for n := range 60 {
					vfo := active(d)
					sends := vfo ^ split
					act := []string{"change", "change", "A/B", "A/B", "split", "A=B"}[r.IntN(6)]
					switch act {
					case "change":
						for _, i := range r.Perm(len(settings))[:1+r.IntN(6)] {
							s := settings[i]
							value := anyValue(t, s.name, r)
							put(d, s.name, value)
							switch {
							case !s.isOwn(how):
								both[s.name] = value
							case s.sends:
								own[sends][s.name] = value
							default:
								own[vfo][s.name] = value
							}
						}
					case "A/B":
						d.Press(KeyAB)
						check.Equal(t, active(d), vfo^1)
					case "split":
						if r.IntN(2) > 0 {
							switchSplit(d)
						} else { // as the CAT and the menu do it, or the microphone
							d.PutByte(Flags, d.Byte(Flags)^FlagSplit)
						}
						split ^= 1
					default:
						withFunc(d, KeyAB)
						own[vfo^1] = own[vfo].with("RIT", own[vfo]["RIT"])
						check.Equal(t, d.Read(Settings+4, 16), d.Read(Settings+20, 16))
					}
					d.Passes(1)
					check.Equal(t, d.Byte(Flags)&FlagSplit != 0, split != 0)
					vfo = active(d)
					want := values{}
					for _, s := range settings {
						switch {
						case !s.isOwn(how):
							want[s.name] = both[s.name]
						case s.sends:
							want[s.name] = own[vfo^split][s.name]
						default:
							want[s.name] = own[vfo][s.name]
						}
					}
					equalValues(t, all(d), want, n, " ", act)
				}
			})
		}
	}
}

func TestNothingElseChanges(t *testing.T) {
	// Power, CW, microphone, compressor and all the rest are the same for both.
	t.Parallel()
	for _, how := range []separate{ownOff, ownNever, ownBasic, ownFull} {
		check.Each(t, how, func(t *testing.T) {
			d := having(t, how, -1)
			putAny(d, emu.Rand(1))
			beside := map[int]int{0x24: 0x04, 0x59: 0x1F, 0x5A: 0xF8, 0x5C: 0xF1, 0x5F: 0x80} // bits that are something else's
			for at, bits := range beside {
				d.PutByte(Settings+at, d.Byte(Settings+at)|bits)
			}
			own := how == ownBasic || how == ownFull
			may := map[int]bool{inUse - Settings: true, AtVolume: own} // the volume, and 0x32 has the rest of it
			for _, s := range settings {
				for n := range s.size {
					may[s.at+n-Settings] = true
				}
			}
			before, ours := d.Read(Settings, 0x60), d.Read(Favorites, 80)
			d.Press(KeyAB)
			d.Passes(3)
			after, later := d.Read(Settings, 0x60), false
			for n := range before {
				check.That(t, before[n] == after[n] || may[n], "byte %#x is %#x, it was %#x", n, after[n], before[n])
				later = later || n >= 0x54 && before[n] != after[n]
			}
			check.Equal(t, d.Read(Favorites, 80), ours)
			check.Equal(t, active(d), 1)
			for at, bits := range beside {
				check.Equal(t, int(before[at]^after[at])&bits, 0, "bits of byte %#x", at)
			}
			check.Equal(t, later, own)
			d.Press(KeyAB)
			d.Passes(3)
			check.Equal(t, d.Read(Settings, 0x60), before)
		})
	}
}

// ---- with the real controls ----

func useControls(d *Desk, rit, span, average, width int) {
	d.T.Helper()
	setRIT(d, rit)
	d.Press(KeyFunc)
	d.Press(keyLock)
	d.Tune(span)
	d.Press(keyLock)
	d.Tune(average)
	d.Press(KeyFunc)
	d.Press(KeyDial)
	if d.Byte(FilterActive) == 0 { // a press sets the center else
		d.Press(KeyFilter)
	}
	d.Turn(emu.Filter, width)
	d.Passes(3)
}

const keyLock = 0x81

// shown are the numbers that the system menu shows.
func shown(d *Desk) map[string]string {
	d.T.Helper()
	out := map[string]string{}
	for _, name := range []string{"RIT", "Span", "Averaging", "Filter Width", "Digital NR", "Noise Blanker", "Notch", "Peak Filter"} {
		out[name] = d.Value(name)
	}
	return out
}

func TestWhatIsSetOnOneVFOStaysThere(t *testing.T) {
	t.Parallel()
	for _, how := range []separate{ownBasic, ownFull} {
		check.Each(t, how, func(t *testing.T) {
			d := having(t, how, CW)
			useControls(d, 120, 5, 4, -4)
			d.Set("Digital NR", 2)
			d.Set("Notch", 1)
			d.Set("Peak Filter", 1)
			a := shown(d)
			check.Equal(t, a, map[string]string{"RIT": "120 Hz", "Span": "16 kHz", "Averaging": "5", "Filter Width": "300", "Digital NR": "Medium",
				"Noise Blanker": "Off", "Notch": "On", "Peak Filter": "On"})
			d.Press(KeyAB)
			b := map[string]string{"RIT": "00 Hz", "Span": "48 kHz", "Averaging": "1", "Filter Width": "500"}
			for _, name := range []string{"Digital NR", "Noise Blanker", "Notch", "Peak Filter"} {
				if b[name] = a[name]; how == ownFull {
					b[name] = "Off"
				}
			}
			check.Equal(t, shown(d), b)
			useControls(d, -50, 2, 1, 5)
			d.Press(KeyNB)
			d.Tune(1)
			for range 3 {
				d.Press(KeyNB)
			}
			b = shown(d)
			check.Equal(t, []string{b["RIT"], b["Span"], b["Averaging"], b["Filter Width"], b["Noise Blanker"]}, []string{"-50 Hz", "32 kHz", "2", "750", "On"})
			d.Press(KeyAB)
			if how == ownBasic {
				a["Noise Blanker"] = "On"
			}
			check.Equal(t, shown(d), a)
			d.Press(KeyAB)
			check.Equal(t, shown(d), b)
		})
	}
}

func TestTheScreenIsRightAtOnce(t *testing.T) {
	// After the A/B key everything looks as if it had always been so: filter, signs, RIT and XIT, the line of the tuning step.
	t.Parallel()
	for _, mode := range []int{USB, CW} {
		for _, split := range []bool{false, true} {
			check.Each(t, fmt.Sprint(mode, split), func(t *testing.T) {
				r, d := emu.Rand(mode), having(t, ownFull, mode)
				for range 2 {
					putAny(d, r)
					d.Press(KeyAB)
				}
				if split {
					switchSplit(d)
				}
				var pictures []*emu.Picture
				for range 4 {
					d.Press(KeyAB)
					pictures = append(pictures, drawnRight(d))
				}
				equalPictures(t, pictures[0], pictures[2])
				differ := 0
				for y := range pictures[0] {
					for x := range pictures[0][y] {
						if pictures[0][y][x] != pictures[1][y][x] {
							differ++
						}
					}
				}
				check.That(t, differ > 100, "both VFOs look alike")
				d.PutByte(inUse, active(d)^1) // the CAT: stock takes what is to be drawn from there
				d.Put(Redraw, drawnVFO)
				equalPictures(t, drawnRight(d), pictures[0])
			})
		}
	}
}

func TestTheCATIsFasterThanTheMainLoop(t *testing.T) {
	// It changes the VFO after the main loop has looked for that, and before it draws: with the old settings. So all is drawn once more.
	t.Parallel()
	r, d := emu.Rand(6), having(t, ownFull, CW)
	for range 2 {
		putAny(d, r)
		d.Press(KeyAB)
	}
	d.PutByte(inUse, 1)
	d.Put(Redraw, drawnVFO)
	d.Call(0x0800C170)
	drawnRight(d)
}

func TestNotchSettingsCloseWhenTheVFOChanges(t *testing.T) {
	// They were the other VFO's. In Basic both have the same notch, so there they stay open as in V1.112.
	t.Parallel()
	const notchPopup, ritPopup = 14, 3
	for _, how := range []separate{ownBasic, ownFull} {
		d := having(t, how, USB)
		d.Hold(KeyNB)
		d.Tune(1)
		check.Equal(t, d.Word(PopupOf), notchPopup)
		d.Press(KeyAB)
		d.Passes(3)
		if how == ownBasic {
			check.Equal(t, d.Word(PopupOf), notchPopup)
		} else {
			check.Equal(t, d.Word(PopupOf), 0)
		}
		d.Hold(KeyDial)
		d.Press(KeyAB)
		d.Tune(7)
		check.Equal(t, d.RIT(), 7) // RIT goes on, with the one of this VFO
		check.Equal(t, d.Word(PopupOf), ritPopup)
	}
}

func TestANotchComesBackWithItsVFO(t *testing.T) {
	// It follows the carrier on its own VFO, and the other one's dial does not matter to it.
	t.Parallel()
	d := having(t, ownFull, USB)
	d.Put(Settings+4, 7_100_000)
	d.Put(Settings+20, 14_200_000)
	d.Set("Notch", 1)
	sent := func() int {
		d.Write(0x20007604, d.Read(Settings, 0x60))
		d.Call("before_crc")
		return d.Uint(0x20007604+0x58) >> 10 & 0xFFF
	}
	check.Equal(t, sent(), 500)
	d.Press(KeyAB)
	check.Equal(t, sent(), 0)
	d.Tune(3)
	d.Press(KeyAB)
	check.Equal(t, sent(), 500)
	d.Tune(1)
	check.Between(t, sent(), 1, 499)
}

// ---- XIT and split ----

func TestXITIsThatOfTheVFOThatSends(t *testing.T) {
	t.Parallel()
	d := having(t, ownBasic, -1)
	setXIT(d, 100)
	setRIT(d, -30)
	offsets(d, -30, 100)
	switchSplit(d) // listens on A, sends on B
	offsets(d, -30, 0)
	setXIT(d, 250)
	switchSplit(d)
	offsets(d, -30, 100)
	d.Press(KeyAB)
	offsets(d, 0, 250)
	switchSplit(d) // listens on B, sends on A
	offsets(d, 0, 100)
	d.Press(KeyAB)
	offsets(d, -30, 250)
}

func TestSplitInTheMenu(t *testing.T) {
	// The XIT above it is the other VFO's at once, not when the menu closes.
	t.Parallel()
	d := having(t, ownBasic, -1)
	setXIT(d, 100)
	seen := d.In("Split", ByKnob(1), ByDial(-2), ByDial(1), ByKnob(4))
	AreLines(t, seen[1:], Line("Split", "On"), Line("RIT", "00 Hz"), Line("XIT", "00 Hz"), Line("XIT", "40 Hz"))
	check.Equal(t, d.XIT(), 40)
	d.Set("Split", -1)
	check.Equal(t, d.XIT(), 100)
}

func TestSplitAndXITSideBySide(t *testing.T) {
	// On Favorites both can be seen. The number beside it is right at once, by a knob and by a press.
	t.Parallel()
	d := having(t, ownBasic, -1)
	setXIT(d, 100)
	d.In("Split", pin)
	d.In("XIT", pin)
	for n, p := range PagesOf(t, d.In("Favorites", ByDial(-9), ByKnob(1), ByKnob(-1), pressDial, pressDial)[1:]) {
		want := []emu.Line{Line("Split", "Off"), Line("XIT", "100 Hz")}
		if n%2 == 1 {
			want = []emu.Line{Line("Split", "On"), Line("XIT", "0 Hz")}
		}
		check.Equal(t, p.Lines, want, n)
	}
}

func TestTheBandIsCheckedWithTheNewXIT(t *testing.T) {
	// 100 Hz below the end of 20 m, on both VFOs. A sends 200 Hz higher.
	t.Parallel()
	d := having(t, ownBasic, -1)
	d.Put(Settings+4, 14_349_900)
	d.Put(Settings+20, 14_349_900)
	d.Passes(2)
	setXIT(d, 200)
	check.That(t, !d.MayTransmit(), "it may send above the band")
	d.Press(KeyAB)
	check.That(t, d.XIT() == 0 && d.MayTransmit(), "B may not send")
	switchSplit(d)
	d.Passes(3)
	check.That(t, d.XIT() == 200 && !d.MayTransmit(), "split may send above the band")
}

// ---- one frame has either the old or the new ----

const funcUsed = 0x2000892A // when FUNC was last used, for De-FUNC

func TestAnInterruptCannotComeInBetween(t *testing.T) {
	// The frame for the main unit is built by one. From the new VFO on, all that changes is written with interrupts off, and not for long.
	t.Parallel()
	for _, by := range []string{"the key", "the CAT"} {
		check.Each(t, by, func(t *testing.T) {
			d := having(t, ownFull, -1)
			putAny(d, emu.Rand(5))
			act, outside := func() { d.Call(loadButton, 1) }, Redraw // stock's: what to draw
			if by == "the CAT" {                                     // an interrupt itself. The main loop finds it with its next pass
				d.PutByte(inUse, 1)
				act, outside = func() { d.Call("before_knobs", 0) }, int(emu.Volume) // the clicks of the knob
			}
			before := d.Read(0x20000000, 0xC000)
			act()
			after := d.Read(0x20000000, 0xB000)
			d.Write(0x20000000, before)
			off, count := map[int]bool{}, 0
			var open []int
			writes := d.OnWrite(0x20000000, 0x20008FFF, func(at, _, _ int) {
				if at >= d.Stack-0x1000 || at == funcUsed { // this is only the main loop's
					return
				}
				if d.Reg(emu.PRIMASK) == 0 {
					open = append(open, at)
				} else {
					off[at] = true
				}
			})
			code := d.OnAll(0x08004000, 0x0807FFFF, func(int) { count += d.Reg(emu.PRIMASK) })
			act()
			writes.Remove()
			code.Remove()
			check.That(t, bytes.Equal(d.Read(0x20000000, 0xB000), after), "it does something else the second time")
			check.Equal(t, d.Reg(emu.PRIMASK), 0)
			check.Equal(t, open, []int{outside})
			check.That(t, off[inUse] == (by == "the key") && off[Offsets], "it writes %v", off)
			check.Between(t, count, 501, 5999)
		})
	}
}

// ---- choosing it ----

func TestSplitInTheMenuChangesTheXITAtOnce(t *testing.T) {
	// It belongs to the VFO that sends, and that is the other one now. The radio may be made to transmit while the menu is still open.
	t.Parallel()
	d := having(t, ownBasic, -1)
	d.Set("XIT", 30)
	set := d.XIT()
	var seen []int
	see := Do(func() { seen = append(seen, d.XIT()) })
	d.In("Split", ByKnob(1), see, ByKnob(-1), see)
	check.That(t, set != 0, "there is no XIT")
	check.Equal(t, seen, []int{0, set})
}

func TestPassingOffInTheMenuLosesNothing(t *testing.T) {
	t.Parallel()
	d := having(t, ownFull, -1)
	d.Hold(KeyDial)
	d.Tune(80)
	d.Press(KeyAB)
	check.Equal(t, Values(t, d.In("Separate VFOs", ByKnob(-2), ByKnob(1), ByKnob(1))), []string{"Full", "Off", "Basic", "Full"})
	check.Equal(t, d.RIT(), 0)
	d.Press(KeyAB)
	check.Equal(t, d.RIT(), 80)
	d.In("Separate VFOs", ByKnob(-2), ByDial(1), ByDial(-1), ByKnob(2)) // but this was a decision
	d.Press(KeyAB)
	check.Equal(t, d.RIT(), 80)
}

func TestTheyStartOutTheSame(t *testing.T) {
	t.Parallel()
	for _, start := range []separate{ownNever, ownOff} {
		for _, split := range []bool{false, true} {
			check.Each(t, fmt.Sprint(start, split), func(t *testing.T) {
				r, d := emu.Rand(3), having(t, start, -1)
				if split {
					switchSplit(d)
				}
				putAny(d, r)
				want := all(d)
				d.Set("Separate VFOs", 1)
				d.Press(KeyAB)
				equalValues(t, all(d), want, "Basic")
				for _, name := range []string{"NR", "notch, saved"} { // in Basic, so both have it when Full begins
					want[name] = anyValue(t, name, r)
					put(d, name, want[name])
				}
				d.Set("Separate VFOs", 1)
				d.Press(KeyAB)
				equalValues(t, all(d), want, "Full")
				put(d, "NR", string([]byte{want["NR"][0] ^ 0x40}))
				d.Press(KeyAB)
				equalValues(t, all(d), want, "the other one")
			})
		}
	}
}

func TestBackToOffKeepsWhatIsInUse(t *testing.T) {
	t.Parallel()
	d := having(t, ownFull, -1)
	setRIT(d, 80)
	d.Press(KeyAB)
	setRIT(d, -20)
	d.Set("Separate VFOs", -2)
	check.Equal(t, d.RIT(), -20)
	d.Press(KeyAB)
	check.Equal(t, d.RIT(), -20)
}

func TestTheLineOfTheSplitInTheMenu(t *testing.T) {
	t.Parallel()
	for n, p := range PagesOf(t, NewSaved(t).In("Separate VFOs", ByKnob(1), ByKnob(1))) {
		check.Equal(t, p.Tab, "Tuning")
		check.Equal(t, p.Lines[p.At], Line("Separate VFOs", []string{"Off", "Basic", "Full"}[n]))
		check.Equal(t, Map(p.Help, func(l emu.HelpLine) string { return l.Text }), append([]string{"What the A/B key switches."}, [][]string{
			{"Frequency, mode, PRE/ATT,", "AGC. All else is shared"},
			{"Volume, RIT, XIT, span,", "averaging and filters too"},
			{"All of Basic, plus notch,", "peak, noise, step, scroll"}}[n]...))
	}
}

func TestVFOScrollInTheMenu(t *testing.T) {
	// Push for A, then Page for B. With Full B has not noticed the first, and A not the second.
	t.Parallel()
	for how, want := range map[separate][3]string{ownOff: {"Push", "Page"}, ownBasic: {"Push", "Page"}, ownFull: {"Center", "Push"}} {
		check.Each(t, how, func(t *testing.T) {
			d := having(t, how, -1)
			scroll := func(clicks int) string {
				seen := Values(t, d.In("VFO Scroll", ByKnob(clicks)))
				return seen[len(seen)-1]
			}
			check.Equal(t, scroll(2), "Push")
			d.Press(KeyAB)
			check.Equal(t, scroll(0), want[0])
			check.Equal(t, scroll(map[string]int{"Push": 1, "Center": 3}[want[0]]), "Page")
			d.Press(KeyAB)
			check.Equal(t, scroll(0), want[1])
		})
	}
}

func TestTheScrollOfARadioThatHadFullBefore(t *testing.T) {
	// Nobody has written these bits then. What is set stays, and from then on each has its own.
	t.Parallel()
	for _, junk := range []int{0, 5, 6, 7} {
		for way := range 4 {
			check.Each(t, fmt.Sprint(junk, way), func(t *testing.T) {
				d, first, second := having(t, ownFull, -1), string([]byte{byte(way << 1)}), string([]byte{byte((way ^ 1) << 1)})
				put(d, "scroll", first)
				d.PutByte(otherVFO+37, d.Byte(otherVFO+37)&15|junk<<4)
				d.Press(KeyAB)
				check.Equal(t, get(d, "scroll"), first)
				put(d, "scroll", second)
				d.Press(KeyAB)
				check.Equal(t, get(d, "scroll"), first)
				d.Press(KeyAB)
				check.Equal(t, get(d, "scroll"), second)
			})
		}
	}
}

func TestTheVolumeOfEachVFO(t *testing.T) {
	t.Parallel()
	d, loud, soft := having(t, ownBasic, -1), volumeAt(t, 30), volumeAt(t, 8)
	put(d, "volume", loud)
	d.Press(KeyAB)
	check.That(t, get(d, "volume") != loud, "it did not start out with what there was")
	put(d, "volume", soft)
	d.Put(Redraw, d.Word(Redraw)|0x40)
	d.Passes(1)
	d.Press(KeyAB)
	drawnRight(d) // the bar shows it, too
	check.Equal(t, get(d, "volume"), loud)
	d = d.OffAndOn()
	check.Equal(t, get(d, "volume"), loud)
	d.Press(KeyAB)
	check.Equal(t, get(d, "volume"), soft)
}

func TestTheVolumeOfARadioThatHadBasicBefore(t *testing.T) {
	t.Parallel()
	for _, junk := range []int{0, 41, 255} {
		check.Each(t, junk, func(t *testing.T) {
			d := having(t, ownBasic, -1)
			put(d, "volume", volumeAt(t, 17))
			d.PutByte(newerVolume, junk)
			d.Press(KeyAB)
			check.Equal(t, get(d, "volume"), volumeAt(t, 17))
			check.Equal(t, d.Byte(newerVolume), 18)
			put(d, "volume", volumeAt(t, 0))
			d.Press(KeyAB)
			d.Press(KeyAB)
			check.Equal(t, get(d, "volume"), "\x00\x00\x00\x00")
		})
	}
}

func TestCWFocusShowsNoCardForIt(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{NoDecoder: true})
	f.PutByte(otherVFO+37, f.Byte(otherVFO+37)&^3|int(ownBasic))
	f.Frames(3)
	put(f.Desk, "volume", volumeAt(t, 25))
	f.Frames(30)
	f.Press(KeyAB)
	f.Frames(2)
	_, there := f.Readout()
	check.That(t, !there && get(f.Desk, "volume") != volumeAt(t, 25), "it shows the volume of the other VFO")
	f.Volume(3)
	f.Frames(2)
	shown, _ := f.Readout()
	check.Equal(t, shown.Name, "SPEAKER")
}

// ---- filters that would not fit any more ----

func TestTheFilterModeChangesWhileTheOtherVFOWaits(t *testing.T) {
	// It is for both. The passband stays as far as the mode allows, just as on the VFO in use.
	t.Parallel()
	for _, kind := range []FilterKind{StockFilters, Simple, EdgeFilters} {
		check.Each(t, kind, func(t *testing.T) {
			d := having(t, ownBasic, USB)
			d.Press(KeyFilter)
			d.Turn(emu.Filter, -9)
			d.Passes(3)
			mine := get(d, "filters")
			d.Press(KeyAB)
			d.PutByte(FilterMode, kind.Byte())
			d.Call("mode_chosen", 0)
			d.Press(KeyAB)
			if kind != StockFilters {
				check.Equal(t, get(d, "filters"), mine)
				return
			}
			edges := emu.AsWords([]byte(get(d, "filters")[4:12]))
			check.Equal(t, edges[1]-edges[0], 2700)
		})
	}
}

func TestTheWindowsOfStock(t *testing.T) {
	// BPF1 and BPF2, and which of them the knob moves, in Filter Mode Stock.
	t.Parallel()
	d := NewSaved(t)
	choose(d, ownBasic)
	d.SetMode(0, USB)
	d.SetMode(1, USB)
	d.Passes(3)
	start := get(d, "filters")
	d.Press(KeyFilter)
	d.Press(KeyFilter)
	d.Turn(emu.Filter, 4)
	d.Passes(3)
	mine := get(d, "filters")
	check.Equal(t, emu.AsWords([]byte(mine[:20])), []int{1, 300, 3000, 350, 3050}) // one step in a pass, however fast
	d.Press(KeyAB)
	check.Equal(t, get(d, "filters"), start)
	d.Press(KeyFilter)
	d.Turn(emu.Filter, -3)
	d.Passes(3)
	d.Press(KeyAB)
	check.Equal(t, get(d, "filters"), mine)
}

func TestTheCWToneChangesWhileTheOtherVFOWaits(t *testing.T) {
	t.Parallel()
	d := having(t, ownBasic, CW)
	filters := get(d, "filters")
	put(d, "filters", filters[:40]+string(emu.Words(0, -650, -150, -650, -150))+filters[60:])
	d.Press(KeyAB)
	d.Set("CW Tone", -30) // 500 Hz: the filter would let 0 Hz through
	d.Press(KeyAB)
	check.Equal(t, emu.AsWords([]byte(get(d, "filters")[40:60])), []int{0, -450, 50, -450, 50})
}

// ---- power-off, other firmware, factory reset ----

func TestPowerOffAndOnWithTwoVFOs(t *testing.T) {
	t.Parallel()
	for vfo := range 2 {
		for _, split := range []bool{false, true} {
			check.Each(t, fmt.Sprint(vfo, split), func(t *testing.T) {
				r, d := emu.Rand(vfo), having(t, ownFull, -1)
				if split {
					switchSplit(d)
				}
				for range 2 {
					putAny(d, r)
					d.Press(KeyAB)
				}
				if vfo > 0 {
					d.Press(KeyAB)
				}
				var want [2]values // of the VFO in use, and of the other one
				for n := range want {
					want[n] = all(d).with("RIT, the button", "\x00\x00").with("XIT, the button", "\x00\x00")
					d.Press(KeyAB)
				}
				d = d.OffAndOn()
				check.Equal(t, active(d), vfo)
				for n := range 3 {
					equalValues(t, all(d), want[n%2], n)
					d.Press(KeyAB)
				}
			})
		}
	}
}

func TestWhatAnOlderFirmwareLeaves(t *testing.T) {
	// It erases the page and does not write ours, so all bits are 1. That is Off, whatever VFO is in use.
	t.Parallel()
	d := having(t, ownFull, -1)
	setRIT(d, 80)
	d.Press(KeyAB)
	d.Write(otherVFO, bytes.Repeat([]byte{0xFF}, 40))
	d.Passes(1)
	before := all(d)
	d.Press(KeyAB)
	equalValues(t, all(d), before)
	check.Equal(t, d.Value("Separate VFOs"), "Off")
}

func TestAFactoryResetIsForBoth(t *testing.T) {
	t.Parallel()
	r, d := emu.Rand(9), having(t, ownFull, -1)
	for range 2 {
		putAny(d, r)
		d.Press(KeyAB)
	}
	d.Press(KeyAB)
	d.Call(0x0800FF44)
	d.Skip(0x0800E4E0, 0x080108AC)
	d.Call(0x08010208)
	d = d.OffAndOn()
	a := all(d)
	check.Equal(t, []any{active(d), d.RIT(), a["NB"], a["averaging"], a["NB level and width"]}, []any{0, 0, "\x00", "\x10", "\x50"})
	d.Press(KeyAB)
	equalValues(t, all(d), a)
	check.Equal(t, d.Value("Separate VFOs"), "Full") // as all the settings of ours
}

func TestTheSecondSettingOfTheFilterKnobInEveryMode(t *testing.T) {
	// Width or center, low or high: which of them the knob sets. Each class of modes has that for itself, and each VFO, too.
	t.Parallel()
	d := having(t, ownBasic, -1)
	seconds := func() []int { return Map(filterTables(d), func(at int) int { return d.Word(at) }) }
	none, all := seconds(), slices.Repeat([]int{1}, 5)
	check.Equal(t, none, make([]int, 5))
	for _, at := range filterTables(d) {
		d.Put(at, 1)
	}
	for _, want := range [][]int{none, all, none} {
		d.Press(KeyAB)
		check.Equal(t, seconds(), want)
	}
}

// ---- CAT ----

func TestTheCATChangesTheVFO(t *testing.T) {
	// Command 07 B0. An interrupt runs it, and the next pass of the main loop does the rest.
	t.Parallel()
	for _, how := range []separate{ownOff, ownBasic, ownFull} {
		check.Each(t, how, func(t *testing.T) {
			d := having(t, how, -1)
			setRIT(d, 80)
			d.PutByte(0x20009000, 0xB0, 0xFD)
			d.Call(0x080072D4, 0x20009000, 0x20009010, 0x20009020, 0x20009030)
			check.Equal(t, [2]int{active(d), d.RIT()}, [2]int{1, 80})
			d.Passes(1)
			if how == ownOff {
				check.Equal(t, d.RIT(), 80)
			} else {
				check.Equal(t, d.RIT(), 0)
			}
		})
	}
}
