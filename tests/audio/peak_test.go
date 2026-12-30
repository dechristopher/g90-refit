package audio

import (
	"bytes"
	"fmt"
	"math"
	"math/cmplx"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The peak filter: what it does to the sound in the main unit, and its button, its popup and its icon in the head.

const (
	peakState  = 0x2002CC40
	peakSwitch = 0x20008874
	filterRate = 12000 // samples a second in the filters of the audio interrupt
	usualWidth = 80
)

var (
	peakWidths  = []int{40, 80, 150}
	withoutPeak = Without("peak-main")
)

// peakOf is a width in the byte for it.
func peakOf(width int) int { return slices.Index(peakWidths, width) + 1 }

// filter is one of ours, by itself.
type filter struct {
	*Main
	name string
}

// feed lets samples through.
func (f filter) feed(x ...float64) []float64 {
	f.T.Helper()
	return Map(x, func(v float64) float64 {
		f.SetS(0, v)
		f.Call(f.name)
		return f.S(0)
	})
}

// response is what it does to a single 1 among zeros, as a function of the frequency in Hz. It settles first.
func (f filter) response(first, size int) func(hz float64) complex128 {
	f.T.Helper()
	check.That(f.T, Silent(f.feed(make([]float64, first)...)), "it is not silent")
	x := make([]float64, size)
	x[0] = 1
	x = f.feed(x...)
	check.That(f.T, Peak(x[size-100:]) < 1e-6, "it goes on ringing")
	return func(hz float64) (sum complex128) {
		for n, v := range x {
			sum += cmplx.Rect(v, -2*math.Pi*hz*float64(n)/filterRate)
		}
		return sum
	}
}

func dbOf(z complex128) float64 { return DB(cmplx.Abs(z) + 1e-12) }

// sine is a tone for it.
func sine(hz float64, size int, level float64) []float64 {
	out := make([]float64, size)
	for n := range out {
		out[n] = level * math.Sin(2*math.Pi*hz*float64(n)/filterRate)
	}
	return out
}

type peakFilter struct{ filter }

func newPeak(t testing.TB, pitch int) peakFilter {
	m := NewMain(t)
	m.Config[AtMode] = CW
	m.SetTone(pitch)
	return peakFilter{filter{m, "peak_filter"}}
}

// set is a width, or 0.
func (f peakFilter) set(width int) {
	f.Config[extra] = byte(peakOf(width))
	f.Write(Frame, f.Config)
}

func TestTheShapeOfThePeakFilter(t *testing.T) {
	t.Parallel()
	for _, width := range peakWidths {
		for _, pitch := range []int{400, 700, 1000} {
			check.Each(t, fmt.Sprint(width, " ", pitch), func(t *testing.T) {
				f := newPeak(t, pitch)
				f.set(width)
				gain, tone := f.response(20, 6000), float64(pitch)
				check.That(t, cmplx.Abs(gain(tone)-1) < 0.003, "the station itself becomes %v", gain(tone)) // its phase stays, too
				for _, side := range []float64{-1, 1} {
					check.Between(t, dbOf(gain(tone+side*float64(width)/2)), -3.6, -2.4, "dB at the edge")
					most := -12.0
					if width == 150 {
						most = -9
					}
					check.That(t, dbOf(gain(tone+side*300)) < most, "%.1f dB 300 Hz away", dbOf(gain(tone+side*300)))
				}
				var curve []float64
				for hz := 50.0; hz < 5900; hz += 25 {
					curve = append(curve, dbOf(gain(hz)))
				}
				check.That(t, Most(curve) < 0.01, "%.2f dB louder", Most(curve))
				check.That(t, Least(curve) > -15.7 && curve[len(curve)-1] < -15.4, "%.1f to %.1f dB", Least(curve), curve[len(curve)-1]) // a sixth is left
			})
		}
	}
}

// Else it would play what was left in it from the last time.
func TestItBeginsAnewAfterItWasOff(t *testing.T) {
	t.Parallel()
	f := newPeak(t, 700)
	f.set(80)
	check.That(t, !Silent(f.feed(Even(50)...)), "nothing comes out")
	f.set(0)
	check.That(t, Silent(f.feed(0)), "it is not off")
	f.set(80)
	check.That(t, Silent(f.feed(make([]float64, 50)...)), "something is left in it")
}

func withPeak(t testing.TB, bits, mode int, p Patches, passes int) []float64 {
	r := Receiver(t, RadioView{Mode: ModeOf(mode), Low: 4, High: 24, Patches: p})
	put(r, bits)
	x := listen(r, float64(passes)/100, nil, Station{Level: 1e-4, Hz: 700}, Station{Level: 1e-4, Hz: 900})
	return x[max(0, len(x)-500*Block):]
}

func TestAtTheSpeakerTheOthersGetQuieter(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{CW, CWR} {
		check.Each(t, mode, func(t *testing.T) {
			plain, on := withPeak(t, 0, mode, "", 60), withPeak(t, peakOf(80), mode, "", 60)
			between := func(x []float64) float64 { return tone(x, 700) - tone(x, 900) }
			check.Near(t, between(plain), 0, 2)
			check.That(t, between(on) > between(plain)+10, "only %.1f dB", between(on)-between(plain))
			check.That(t, tone(on, 700) > tone(plain, 700)-1, "the station gets quieter") // the AGC makes up for the rest, if anything
		})
	}
}

// Off, and outside CW.
func TestOtherwiseThePeakFilterDoesNothing(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{CW, 0}, {CWR, 0}, {CW, 4}, {USB, 2}, {AM, 2}, {USB, 1}} {
		check.Each(t, c, func(t *testing.T) {
			check.That(t, same(withPeak(t, c[1], c[0], "", 12), withPeak(t, c[1], c[0], withoutPeak, 12)), "the sound changes")
		})
	}
}

func TestAnOlderMainUnitIgnoresIt(t *testing.T) {
	t.Parallel()
	check.That(t, same(withPeak(t, peakOf(40), CW, withoutPeak, 12), withPeak(t, 0, CW, withoutPeak, 12)), "it does something")
	check.That(t, !same(withPeak(t, peakOf(40), CW, "", 12), withPeak(t, 0, CW, "", 12)), "ours does nothing")
}

func TestTheDecoderAndAutoTuneDoNotNotice(t *testing.T) {
	t.Parallel()
	fist := Machine(35)
	fist.Offset, fist.Rate, fist.Lead, fist.Tail = 80, Rate, 0.4, 1
	x := fist.Send("K1ABC")
	hear := func(bits int) (string, []byte) {
		l := NewListener(t, ListenerView{})
		l.Config[extra] = byte(bits)
		l.Tune(700, 450, 950)
		l.Feed(x)
		return l.Text, l.Read(0x20021000, 0xB000)
	}
	text, memory := hear(0)
	with, after := hear(peakOf(40))
	check.Equal(t, with, text)
	check.That(t, bytes.Equal(after, memory), "their memory differs")
	check.Equal(t, trim(text), "K1ABC")
}

func trim(s string) string { return string(bytes.TrimSpace([]byte(s))) }

// On, another width, off, while a tone at the middle is heard: no step is larger than the tone's own.
func TestSwitchingThePeakFilterMakesNoClick(t *testing.T) {
	t.Parallel()
	f, x, out := newPeak(t, 700), sine(700, 6000, 1), []float64(nil)
	for n, width := range []int{0, 80, 40, 150, 80, 0} {
		f.set(width)
		out = append(out, f.feed(x[1000*n:1000*n+1000]...)...)
	}
	own := Peak(Steps(out[:1000]))
	check.That(t, Peak(Steps(out[2000:5000])) < 1.3*own, "a click") // between widths it goes on from where it is
	check.That(t, Peak(out) < 1.2, "it gets louder: %.2f", Peak(out))
}

func TestStartsCleanWhateverTheMemoryHolds(t *testing.T) {
	t.Parallel()
	x := make([]float64, 50)
	for n := range x {
		x[n] = math.Sin(float64(n))
	}
	play := func(junk []byte) []float64 {
		f := newPeak(t, 700)
		f.set(80)
		f.Write(peakState, junk)
		return f.feed(x...)
	}
	want := play(make([]byte, 64))
	for name, v := range map[string]float64{"not numbers": math.NaN(), "huge": 1e20} {
		check.That(t, same(play(bytes.Repeat(emu.Floats(v), 16)), want), "%s: the sound differs", name)
	}
}

func TestTheMemoryOfThePeakFilterIsItsOwn(t *testing.T) {
	t.Parallel()
	r := Receiver(t, RadioView{})
	first, writes := r.Address("peak_filter")&^1, 0
	r.OnWrite(peakState, peakState+63, func(at, _, _ int) {
		writes++
		pc := r.Reg(emu.PC)
		check.That(t, pc > first-0x200 && pc < first+0x200, "%#x writes to %#x", pc, at)
	})
	put(r, peakOf(80))
	r.Passes(3)
	r.Key(0xFF, true)
	r.Passes(3)
	check.That(t, writes > 0, "nothing writes there")
}

// ---- the button ----

// peakSent is the width that goes to the main unit, or 0. Nothing else changes on the way.
func peakSent(d *Knob) int {
	d.T.Helper()
	bits := toMain(d)
	sent, own := d.Read(frame, 0x58), d.Config()[:0x58]
	check.Equal(d.T, own[extra], 0)
	sent[extra] = 0
	check.Equal(d.T, sent, []byte(own))
	if bits == 0 {
		return 0
	}
	return peakWidths[bits-1]
}

func modeByte(d *Knob) int { return d.Byte(FilterMode) }

// onCmp has the peak filter there.
func onCmp(t *testing.T, mode int) *Buttons {
	t.Helper()
	return NewButton(t, KeyCmp, DoPeak, TwoView{Mode: ModeOf(mode)})
}

func (is isPeak) of(width, stock int, text string) {
	d := is.d
	d.T.Helper()
	check.Equal(d.T, peakSent(d.Knob), width)
	check.Equal(d.T, len(d.Stock), stock, "what stock did: %v", d.Stock)
	if text != "" {
		d.MustShow("PEAK", text)
	}
}

type isPeak struct{ d *Buttons }

func TestHoldSwitchesAndPressSetsTheWidth(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{CW, CWR} {
		for _, key := range []int{KeyCmp, KeyAB} {
			check.Each(t, []int{mode, key}, func(t *testing.T) {
				d := NewButton(t, key, DoPeak, TwoView{Mode: mode})
				is, before := isPeak{d}, modeByte(d.Knob)
				is.of(0, 0, "")
				d.Hold(key)
				is.of(usualWidth, 0, "80 Hz")
				for _, width := range []int{150, 40, 80, 150} {
					d.Press(key)
					is.of(width, 0, fmt.Sprint(width, " Hz"))
				}
				d.Hold(key)
				is.of(0, 0, "OFF")
				d.Press(key)
				is.of(0, 1, "") // when it is off, a press is stock's
				d.Hold(key)
				is.of(150, 1, "") // the width is remembered
				d.Press(key)
				d.Press(key)
				is.of(80, 1, "")
				check.Equal(t, modeByte(d.Knob), before)
			})
		}
	}
}

func TestAfterThePopupAPressIsStocksAgain(t *testing.T) {
	t.Parallel()
	d := onCmp(t, CW)
	is := isPeak{d}
	d.Hold(KeyCmp)
	d.Ms(2700)
	d.Press(KeyCmp)
	is.of(150, 0, "")
	d.Ms(2700) // every press gives it another 3 s
	d.Press(KeyCmp)
	is.of(40, 0, "")
	d.Ms(3100)
	d.Press(KeyCmp)
	is.of(40, 1, "")
}

func TestOnlyItsOwnPopupTakesThePress(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		key  int
		says string
		do   func(d *Buttons)
	}{
		"noise blanker":  {KeyCmp, "CMP", func(d *Buttons) { d.Hold(KeyPre) }},
		"dial":           {KeyCmp, "CMP", func(d *Buttons) { d.Hold(KeyDial) }},
		"same words":     {KeyCmp, "CMP", func(d *Buttons) { d.Put(PopupOf, 1) }}, // the dial sets something that is 80 Hz, too
		"another button": {KeyPre, "PRE", func(d *Buttons) {}},
	} {
		check.Each(t, name, func(t *testing.T) {
			d := NewButtons(t, TwoView{}, 0, 0, DoNB, DoPeak)
			d.Hold(KeyCmp)
			c.do(d)
			d.Press(c.key)
			check.Equal(t, peakSent(d.Knob), 80)
			check.Equal(t, d.Stock, []string{c.says})
		})
	}
}

func TestTheDialStillTunes(t *testing.T) {
	t.Parallel()
	d := onCmp(t, CW)
	d.Hold(KeyCmp)
	start := d.Freq()
	d.Tune(3)
	check.That(t, d.Freq() != start, "the dial does not tune")
	check.Equal(t, peakSent(d.Knob), 80)
}

func into(d *Knob, mode int) {
	d.T.Helper()
	d.PutByte(modeAt, mode)
	d.Passes(3)
}

func TestOnlyInCW(t *testing.T) {
	t.Parallel()
	d := onCmp(t, USB)
	d.Hold(KeyCmp)
	isPeak{d}.of(0, 0, "CW ONLY")
	d.Press(KeyCmp)
	check.Equal(t, d.Stock, []string{"CMP"})
	into(d.Knob, CW)
	d.Hold(KeyCmp)
	into(d.Knob, USB)
	d.Hold(KeyCmp) // does not switch what cannot be heard
	into(d.Knob, CW)
	check.Equal(t, peakSent(d.Knob), 80)
}

func TestTheWidthIsSavedAndThatItIsOn(t *testing.T) {
	t.Parallel()
	d := onCmp(t, CW)
	d.Hold(KeyCmp)
	d.Press(KeyCmp)
	SwitchOffAndOn(d.Head)
	check.Equal(t, peakSent(d.Knob), 150)
	check.Equal(t, modeByte(d.Knob), 1|(2^1)<<2)
	pages, again := d.Read(0x0803E000, 0x1000), onCmp(t, CW)
	again.Write(0x0803E000, pages)
	again.Call(0x080101A8)
	check.Equal(t, peakSent(again.Knob), 150)
	again.Hold(KeyCmp)
	check.Equal(t, peakSent(again.Knob), 0)
}

// Neither changes the other, also in the menu and with the button for it. And damaged settings do no harm.
func TestTheFilterModeInTheSameByte(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, TwoView{}, 0, 0, DoFilterMode, DoPeak)
	d.Hold(KeyCmp)
	d.Press(KeyCmp)
	first := modeByte(d.Knob)
	check.That(t, first&3 == 1 && first > 3, "the byte is %#x", first)
	for _, mode := range []int{2, 0, 1, 2} {
		d.Hold(KeyPre)
		check.Equal(t, modeByte(d.Knob), first&^3|mode)
	}
	check.Equal(t, peakSent(d.Knob), 150)
	d.Set("Filter Mode", -1)
	check.Equal(t, modeByte(d.Knob), first)
	check.Equal(t, peakSent(d.Knob), 150)
	d.PutByte(FilterMode, 0xFF) // never written
	d.Call("load_filters")
	check.Equal(t, modeByte(d.Knob), 0)
	check.Equal(t, peakSent(d.Knob), 80)
	for junk := range 256 {
		d.PutByte(FilterMode, junk)
		d.Call("load_filters")
		check.That(t, modeByte(d.Knob)&3 < 3, "%#x: the filter mode is %d", junk, modeByte(d.Knob)&3)
		check.Between(t, d.Call("peak_bits"), 1, 3, junk)
	}
}

// The test for it in filter-head, in assembler, is for the lower bits only.
func TestTheKnobStillSeesStocksFilterMode(t *testing.T) {
	t.Parallel()
	turned := func(kind FilterKind, clicks int, bits ...int) [5][28]byte {
		d := NewButtons(t, TwoView{Filters: kind})
		if bits != nil {
			d.PutByte(FilterMode, bits...)
		}
		d.PutByte(FilterActive, 1)
		d.Filter(clicks)
		return d.Windows()
	}
	want := turned(StockFilters, 3)
	check.That(t, turned(StockFilters, 3, 8) == want, "the filters differ")
	check.That(t, turned(StockFilters, 0) != want, "the knob does nothing")
}

func TestStocksMainUnitNeverReadsTheByteInTheFrame(t *testing.T) {
	t.Parallel()
	for mode := range 8 {
		check.Each(t, mode, func(t *testing.T) {
			r, read := NewRadio(t, RadioView{Mode: ModeOf(mode)}.OfStock()), map[int]bool{}
			r.OnRead(Frame, Frame+0x5F, func(at, size int) {
				for n := range size {
					read[at+n-Frame] = true
				}
			})
			r.Ready()
			r.Passes(2)
			r.Key(0xFF, mode == CW || mode == CWR)
			r.Passes(2)
			check.That(t, read[AtMode] && !read[extra], "it reads %v", read)
		})
	}
}

// Whatever is done with the keys and knobs.
func TestStocksHeadNeverSetsIt(t *testing.T) {
	t.Parallel()
	d := NewDesk(t, "head")
	for _, key := range []int{KeyAB, KeyPre, KeyCmp, KeyNB, KeyAGC, KeyVM, KeyFunc, 0x41, 0x84, 0x82, 0x81, 0x18, 0x28, 0x48, 0x88, KeyDial, KeyFilter, KeyVolume} {
		d.Press(key)
		d.Tune(2)
		d.Turn(emu.Filter, 1)
		d.Turn(emu.Volume, 1)
		d.Passes(2)
		check.Equal(t, d.Byte(Settings+extra), 0, "after key %#x", key)
	}
}

func TestItIsInTheFramesOfAMessageToo(t *testing.T) {
	t.Parallel()
	s := NewShack(t, ShackView{Messages: map[int]Message{1: {Text: "CQ"}}})
	s.Head.PutByte(peakSwitch, 1)
	s.Run(100)
	s.Send(1)
	s.Run(300)
	check.That(t, s.Playing() == 1, "nothing is sent")
	check.That(t, s.Main.Uint(Frame+AtExtra)>>29 != 0, "the text is not on its way")
	check.Equal(t, s.Main.Byte(Frame+extra), 2)
}

// ---- the icon ----

// icon is the filter with this peak in it.
func icon(d *Knob, on, width int) Icon {
	d.T.Helper()
	d.PutByte(peakSwitch, on)
	d.PutByte(FilterMode, modeByte(d)&3|(slices.Index(peakWidths, width)^1)<<2)
	d.Call(0x0800BCC0)
	d.Passes(2)
	return d.Icon()
}

// lit are the pixels in each column that are not the same, and their colors.
func lit(a, b Icon) (heights []int, colors map[uint16]bool) {
	heights, colors = make([]int, len(a[0])), map[uint16]bool{}
	for y := range a {
		for x, c := range a[y] {
			if c != b[y][x] {
				heights[x]++
				colors[c] = true
			}
		}
	}
	return heights, colors
}

func positive(n int) bool { return n > 0 }

func TestASpikeInTheFilterIcon(t *testing.T) {
	t.Parallel()
	for name, kind := range map[string]FilterKind{"simple": Simple, "stock": StockFilters} {
		check.Each(t, name, func(t *testing.T) {
			plain := NewKnob(t, emu.HeadPatches("peak-head", "autotune-head", "button-head", "cwview-head", "usual-head", "tuner-head", "scroll-head",
				"vfo-head", "menu-head")...)
			plain.PutByte(FilterMode, kind.Byte())
			plain.Call("mode_chosen", 0)
			plain.Call(0x0800BCC0)
			plain.Passes(2)
			d := NewButtons(t, TwoView{Filters: kind}).Knob
			off, last := icon(d, 0, 80), 0
			check.That(t, off == plain.Icon(), "without it, the icon is not stock's")
			for _, width := range peakWidths {
				heights, colors := lit(icon(d, 1, width), off)
				at := Where(heights, positive)
				check.That(t, at[0] >= 15 && at[len(at)-1] <= 39, "from %d to %d", at[0], at[len(at)-1])
				for n := 1; n < 6; n++ {
					check.Equal(t, heights[27-n], heights[27+n], "beside the middle")
				}
				check.Equal(t, len(colors), 1)
				check.That(t, heights[27] == 0 && heights[26] == slices.Max(heights), "the white line does not stay: %v", heights)
				size := 0
				for _, h := range heights {
					size += h
				}
				check.That(t, size > last, "%d Hz is not wider", width)
				last = size
			}
			check.That(t, icon(d, 0, 80) == off, "it does not go away")
		})
	}
}

// Also with a filter beside the tone, whose edge cuts it off.
func TestTheSpikeStaysInsideThePassband(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, TwoView{}).Knob
	for _, c := range []struct {
		low, high int
		cut       int // the side at which the filter cuts it off, or 0
	}{{-50, 50, 0}, {0, 200, 0}, {100, 300, -1}, {-300, -100, 1}} {
		d.Put(d.Word(0x20000014+4*2)+12, c.low, c.high, c.low, c.high)
		off := icon(d, 0, 80)
		heights, _ := lit(icon(d, 1, 150), off)
		row := off[27][:53] // its widest, above the base line
		inside, spike := Where(row, func(c uint16) bool { return c != off[0][0] }), Where(heights, positive)
		check.That(t, len(spike) > 0, "%v: no spike", c)
		left, right, first, last := inside[0], inside[len(inside)-1], spike[0], spike[len(spike)-1]
		check.That(t, first >= left && last <= right, "%v: it is from %d to %d, and the passband from %d to %d", c, first, last, left, right)
		check.That(t, c.cut != -1 || first == left, "%v: a gap on the left", c)
		check.That(t, c.cut != 1 || last == right, "%v: a gap on the right", c)
	}
}

func TestNoSpikeOutsideCW(t *testing.T) {
	t.Parallel()
	d := NewButtons(t, TwoView{Mode: USB}).Knob
	check.That(t, icon(d, 0, 80) == icon(d, 1, 80), "there is one")
}

// valueIn is that of any line on a page.
func valueIn(t testing.TB, p *emu.Picture, name string) string {
	t.Helper()
	lines := PageOf(t, p).Lines
	at := slices.IndexFunc(lines, func(l emu.Line) bool { return l.Name == name })
	check.That(t, at >= 0, "there is no %s in %v", name, lines)
	return lines[at].Value
}

// And the menu can set it for later while the mode is not CW.
func TestThePeakFilterInTheMenuAsWithItsButton(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{CW, CWR, USB} {
		check.Each(t, mode, func(t *testing.T) {
			for _, width := range []int{40, 150, 80} {
				d, clicks := onCmp(t, mode), peakOf(width)-peakOf(usualWidth)
				seen := d.In("Peak Filter", ByKnob(1), ByDial(1), ByKnob(clicks))
				AreLines(t, []*emu.Picture{seen[0], seen[len(seen)-1]}, Line("Peak Filter", "Off"), Line("Peak Width", fmt.Sprint(width, " Hz")))
				check.Equal(t, valueIn(t, seen[len(seen)-1], "Peak Filter"), "On")
				check.Equal(t, valueIn(t, seen[0], "Peak Width"), "80 Hz")
				check.Equal(t, peakSent(d.Knob), width) // the main unit leaves it out in the other modes
				d.PutByte(modeAt, CW)
				d.Hold(KeyCmp)
				isPeak{d}.of(0, 0, "OFF") // the button goes on from there
				check.Equal(t, Values(t, d.In("Peak Filter", ByKnob(1), ByKnob(-1))), []string{"Off", "On", "Off"})
				check.Equal(t, peakSent(d.Knob), 0)
			}
		})
	}
}
