package saved_test

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The log of changes behind all the settings, on a radio without anybody at the controls.

// set changes some of everything, or only a little: 2 of our bytes and the speed.
func (r flashed) set(seed int, few bool) everything {
	x := emu.Rand(seed)
	if few {
		r.h.Write(OurSaved, someOf(x, 2))
	} else {
		r.h.Write(OurSaved, someOf(x, 128))
	}
	r.h.PutByte(OurSaved+125, 0) // nothing is separate for the VFOs, or they would be exchanged at the start
	r.h.Write(Settings+AtSpeed, someOf(x, 1))
	if !few {
		r.h.Write(bands, someOf(x, bandsSize))
		r.h.Write(Newer, someOf(x, 8))
		r.h.Write(Latest, someOf(x, 4))
		r.h.Write(Stored+24, someOf(x, 16))
		r.h.Write(notchAt, someOf(x, 24))
		r.h.PutByte(peakAt, seed&1)
		r.h.Write(otherNotches, someOf(x, 24))
	}
	return r.now()
}

// count makes one small change, and saves it.
func (r flashed) count() {
	r.h.T.Helper()
	r.h.PutHalf(OurSaved, r.h.Half(OurSaved)+1)
	r.keep()
}

func TestAChangeIs8Bytes(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.set(1, false)
	r.keep()
	first := r.saved()
	check.That(t, first.Used == 0 && int(first.Number) > first.Page && first.Page >= 0, "the first log: %d used, number %d and %d", first.Used, first.Number, first.Page)
	check.Equal(t, r.f.Erased, []int{emu.SettingsPage, emu.WordsPage})
	for n := 2; n < 40; n++ {
		r.f.Forget()
		want := r.set(n, true)
		r.keep()
		saved := r.saved()
		r.wrote(t, 4)
		check.Equal(t, saved.Used, 2*(n-1), "places in the list")
		same(t, r.again().now(), want, "after change %d", n)
		for _, part := range [][4]int{{231, 32, OurSaved, 128}, {39, 18, Settings, 0x48}, {0, 39, Stored, StoredSize}, {63, 168, bands, bandsSize}} {
			check.Equal(t, saved.Part(part[0], part[1]), r.h.Read(part[2], part[3]), "the words from %d on", part[0])
		}
	}
}

// 1000 changes of a setting: each page is erased 9 times.
func TestTheFlashDoesNotWearOut(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.keep()
	r.f.Forget()
	for n := range 1000 {
		r.h.PutHalf(OurSaved, n)
		r.keep()
	}
	times := map[int]int{}
	for _, page := range r.f.Erased {
		times[page]++
	}
	check.Equal(t, times, map[int]int{emu.SettingsPage: 9, emu.WordsPage: 9})
	same(t, r.again().now(), r.now(), "after 1000 changes")
}

// Turned off with POWER the page is newer, and after that a change is in the log.
func TestThePageAndTheLogTakeTurns(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	for n := range 12 {
		want := r.set(n, n%5 != 0)
		if n%3 == 1 {
			r.off(emu.Always)
		} else {
			r.keep()
		}
		saved := r.saved()
		same(t, r.again().now(), want, "round %d", n)
		check.That(t, int(saved.Number) != saved.Page, "the page and the log have the same number")
		if n%4 == 0 {
			r = r.again()
		}
	}
}

// So the pages are not erased in the middle of a contact, if it can be avoided.
func TestTurningItOffLeavesRoom(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.keep()
	for _, c := range []struct {
		used   int
		erased []int
	}{{54, []int{emu.SettingsPage}}, {55, []int{emu.SettingsPage, emu.WordsPage}}} {
		for r.saved().Used < c.used {
			r.count()
		}
		r.f.Forget()
		r.off(emu.Always)
		check.Equal(t, r.f.Erased, c.erased, "with %d places used", c.used)
	}
}

// ---- the power fails at any moment ----

// fullList has no room in the list for another change.
func fullList(t testing.TB) flashed {
	t.Helper()
	r := started(t, nothing())
	r.set(1, false)
	r.keep()
	for r.saved().Used < emu.SavedChanges-9 {
		r.count()
	}
	r.f.Forget()
	return r
}

// moment is just before something is saved.
type moment struct {
	pages    emu.Pages
	memory   []byte
	old, new everything
	save     func(r flashed, words float64)
	r        flashed
}

func keepWith(r flashed, words float64) {
	r.h.T.Helper()
	r.f.Power = words
	r.keep()
	r.f.Power = emu.Always
}

const (
	oneChange  = "one change"
	listIsFull = "the list is full"
	turnedOff  = "off"
	afterStart = "after a start"
	afterStock = "after stock's firmware"
)

func readyFor(t testing.TB, what string) moment {
	t.Helper()
	r := started(t, nothing())
	r.set(1, false)
	r.keep()
	m := moment{save: keepWith}
	switch what {
	case listIsFull:
		r = fullList(t)
	case turnedOff:
		m.save = flashed.off
	case afterStart:
		r.off(emu.Always)
		r = r.again()
	case afterStock:
		r.off(emu.Always)
		old := started(t, r.h.Pages(), stock...)
		old.h.Call(switchOff)
		r = old.again()
	}
	m.old = r.now()
	m.new = r.set(2, what != listIsFull && what != turnedOff)
	m.pages, m.memory, m.r = r.h.Pages(), r.h.Read(0x20000000, 0xC000), r
	r.f.Forget()
	return m
}

// again is a radio at this moment.
func (m moment) again(t testing.TB) flashed {
	t.Helper()
	r := started(t, m.pages)
	r.h.Write(0x20000000, m.memory)
	return r
}

// Then every single setting is as before, or it is new, and it goes on from there.
func TestThePowerFailsWhileItIsSaved(t *testing.T) {
	t.Parallel()
	const parts = 8
	for _, what := range []string{oneChange, listIsFull, turnedOff, afterStart, afterStock} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			m := readyFor(t, what)
			m.save(m.r, emu.Always)
			steps := len(m.r.f.Erased) + m.r.f.Words
			same(t, m.r.again().now(), m.new, "when nothing fails")
			step := 1
			if steps >= 40 {
				step = 7
			}
			for part := range parts {
				check.Each(t, part, func(t *testing.T) {
					for n := part * step; n <= 2*steps; n += parts * step {
						t.Run(fmt.Sprint(n), func(t *testing.T) { m.failsAt(t, what, n) }) // its three radios are gone after it
					}
				})
			}
		})
	}
}

// failsAt lets the power go after so many halves of a step.
func (m moment) failsAt(t testing.TB, what string, n int) {
	t.Helper()
	r := m.again(t)
	m.save(r, float64(n)/2)
	after := r.again()
	now, speed := after.now(), func(e everything) byte { return e.settings[AtSpeed] }
	switch {
	case what != listIsFull && what != turnedOff:
		check.That(t, speed(now) == speed(m.old) || speed(now) == speed(m.new), "after %d halves: the speed is neither the old nor the new one", n)
		check.That(t, now.ours[:2] == m.old.ours[:2] || now.ours[:2] == m.new.ours[:2], "after %d halves: ours is neither the old nor the new one", n)
		rest := func(e everything) everything { e.stock, e.settings, e.ours = "", "", ""; return e }
		same(t, rest(now), rest(m.old), "after %d halves", n)
	case now != m.old && now != m.new: // only if it looks exactly as if stock had written the page. Then ours are from the log
		page := r.h.Read(emu.SettingsPage, 0x800)
		check.That(t, page[0x388] != 255 || page[0x389] != 255, "after %d halves: stock's part is not whole", n)
		check.Equal(t, page[0x400:], emu.Erased[:0x400], "after %d halves: ours in the page", n)
		want := m.old
		want.settings, want.bands, want.filters = m.new.settings, m.new.bands, m.new.filters
		same(t, now, want, "after %d halves", n)
	}
	if saved := r.saved(); what == listIsFull && saved.Page > int(saved.Number) {
		same(t, now, m.new, "after %d halves, with a whole new page", n) // it counts as soon as it is
	}
	want := after.set(1000+n, n%3 != 0)
	after.keep()
	same(t, after.again().now(), want, "after %d halves, and another change", n)
}

// What is new is in the log before stock's page is erased: so already after its few words nothing can get lost.
func TestTheCableIsPulledRightAfterPOWER(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.set(1, false)
	r.keep()
	r.set(2, true)
	r.keep()
	m := moment{pages: r.h.Pages(), new: r.set(3, true), memory: r.h.Read(0x20000000, 0xC000)}
	for _, words := range []float64{4, 5, 6, 100, 250, 330, 340} {
		r := m.again(t)
		r.off(words)
		same(t, r.again().now(), m.new, "after %g words", words)
	}
}

func TestNothingElseIsTakenForSettings(t *testing.T) {
	t.Parallel()
	usual := started(t, nothing()).now()
	const rest = 0x800 - StoredSize
	for name, fill := range map[string][]byte{"ones": emu.Erased[:rest], "zeros": make([]byte, rest), "one byte": slices.Repeat([]byte{0x5A}, rest),
		"anything": someBytes(4, rest)} {
		check.Each(t, name, func(t *testing.T) {
			pages := nothing()
			pages[emu.WordsPage] = slices.Concat(emu.Erased[:StoredSize], fill)
			r := started(t, pages)
			same(t, r.now(), usual, "at the start")
			check.Equal(t, r.f.Words, 0, "words")
			want := r.set(3, false)
			r.keep()
			same(t, r.again().now(), want, "after a change")
		})
	}
}

func TestADamagedChangeDoesNotCount(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	want := r.set(5, false)
	r.keep()
	for n, junk := range [][]byte{{3, 0, 0xFF, 0xFF, 0x12, 0x34, 0x56, 0x78}, {0xFF, 0xFF, 0xFF, 0xFF, 0x12, 0x34, 0xFF, 0xFF},
		{0x24, 1, 0x11, 0x11, 0, 0, 0, 0}, make([]byte, 8), {0xF0, 0xFF, 0xF0, 0xFF, 0xF0, 0xFF, 0xF0, 0xFF}} {
		r.h.Write(emu.FirstChange+16*n, junk)
		same(t, r.again().now(), want, "with junk %d", n)
		r.h.PutByte(Settings+AtSpeed, 20+n)
		r.keep()
		want = r.now()
		check.Equal(t, r.saved().Used, 2*n+2, "places in the list")
		same(t, r.again().now(), want, "after junk %d", n)
	}
}

func TestAPlaceThatIsWornOut(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.set(1, false)
	r.keep()
	for _, at := range []int{0, 4, 12} {
		r.f.Worn[emu.FirstChange+at] = true
	}
	want := r.set(6, true)
	r.keep()
	check.Equal(t, r.saved().Used, 4, "places in the list") // two of them for nothing
	same(t, r.again().now(), want, "after it")
}

// The list is never filled up to its end. For seven words, and the number.
func TestThereIsAlwaysRoomForTheLastWords(t *testing.T) {
	t.Parallel()
	r, used := fullList(t), 0
	for len(r.f.Erased) == 0 {
		used = r.saved().Used
		r.count()
	}
	check.Equal(t, used, emu.SavedChanges-9, "places in the list")
	r = fullList(t)
	r.h.PutByte(OurSaved, 5, 6)
	for n := range 24 {
		r.h.PutByte(notchAt+n, n+1)
	}
	want := r.now()
	r.fails(emu.Always)
	r.wrote(t, 14)
	same(t, r.again().now(), want, "after the last words")
}

// The power fails after its last word, before the log is erased.
func TestThePageCountsAsSoonAsItIsWhole(t *testing.T) {
	t.Parallel()
	r := fullList(t)
	old := r.now()
	m := moment{pages: r.h.Pages(), new: r.set(2, false), memory: r.h.Read(0x20000000, 0xC000)}
	r.keep()
	words := 227 + Count(emu.AsWords(r.h.Read(firstLog, 0x400)), func(w int) bool { return w != -1 })
	for more, want := range []everything{old, m.new, m.new} {
		r := m.again(t)
		keepWith(r, float64(words+more))
		same(t, r.again().now(), want, "after %d words", words+more)
	}
}

// Else both of them would be gone.
func TestTheLogStaysIfThePageIsWornOut(t *testing.T) {
	t.Parallel()
	r := fullList(t)
	old := r.now()
	r.f.Worn[firstLog] = true
	r.set(2, false)
	r.keep()
	check.Equal(t, r.f.Erased, []int{emu.SettingsPage})
	same(t, r.again().now(), old, "after it")
}

// Stock's functions refuse to write while one is noted.
func TestAnErrorOfTheFlashIsForgotten(t *testing.T) {
	t.Parallel()
	const status = 0x4002200C
	d := rested(t)
	d.Put(status, 0)
	d.setKeyType()
	d.keep()
	check.Equal(t, d.Word(status), 0x14)
	r := fullList(t) // now it is the page that is written
	write, first := r.h.OnFlash, -1
	r.h.OnFlash = func(at int, data []byte) {
		if first < 0 {
			first = r.h.Word(status)
		}
		write(at, data)
	}
	r.h.Put(status, 0)
	r.set(2, false)
	r.keep()
	check.Equal(t, first, 0x14)
}

// ---- other firmware ----

// entry is how V1.152 and V1.153 save ours.
func entry(ours []byte, number int) []byte {
	out := slices.Concat(ours, emu.Erased[:48], emu.Words(number))
	words := Map(emu.AsWords(out), func(w int) uint32 { return uint32(w) })
	return append(out, emu.Words(int(emu.Total(words)))...)
}

func (r flashed) ours() []byte { return append(r.h.Read(OurSaved, 0x80), r.h.Read(Newer, 8)...) }

// padded fills a page up.
func padded(parts ...[]byte) []byte {
	page := slices.Concat(parts...)
	return append(page, emu.Erased[len(page):]...)
}

// Its settings are in the page, without a number.
func TestWhatV1151HasSavedIsThere(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.set(5, false)
	pages := nothing()
	pages[emu.SettingsPage] = padded(emu.Erased[:0x400], r.ours())
	check.Equal(t, started(t, pages).ours(), r.ours())
}

// It has them in stock's page, and in a log of nine entries. And then our log takes its place, with the page still whole.
func TestWhatV1153HasSavedIsThere(t *testing.T) {
	t.Parallel()
	const none, inPage, inLog = -1, "page", "log"
	for _, c := range []struct {
		page int
		log  []int
		want string
	}{{3, []int{1, 2}, inPage}, {3, []int{3, 4}, inLog}, {none, []int{1}, inLog}, {2, nil, inPage}} {
		check.Each(t, fmt.Sprint(c.page, c.log), func(t *testing.T) {
			r, ours := started(t, nothing()), map[string][]byte{}
			for n, name := range []string{inLog, inPage} {
				r.set(20+n, false)
				ours[name] = r.ours()
			}
			r.h.Call(switchOff)
			pages := nothing()
			settings := [][]byte{r.h.Read(emu.SettingsPage, 0x38C), emu.Erased[:0x74]}
			if c.page != none {
				settings = append(settings, entry(ours[inPage], c.page))
			}
			pages[emu.SettingsPage] = padded(settings...)
			words := [][]byte{r.h.Read(Stored, StoredSize), emu.Erased[:4]}
			for i, n := range c.log {
				if i == len(c.log)-1 {
					words = append(words, entry(ours[inLog], n))
				} else {
					words = append(words, entry(make([]byte, 136), n))
				}
			}
			pages[emu.WordsPage] = padded(words...)
			next := started(t, pages)
			check.Equal(t, next.ours(), ours[c.want], "ours")
			check.Equal(t, next.h.Read(Settings, 0x48), r.h.Read(Settings, 0x48), "stock's settings")
			next.f.Forget()
			now := next.now()
			next.keep()
			if c.page != none {
				check.Equal(t, next.f.Erased, []int{emu.WordsPage})
			} else {
				check.Equal(t, next.f.Erased, []int{emu.SettingsPage, emu.WordsPage})
			}
			check.That(t, int(next.saved().Number) > slices.Max(append(c.log, c.page)), "the number is %d", next.saved().Number)
			same(t, next.again().now(), now, "after it is saved again")
		})
	}
}

// For the way back, after POWER: an entry like its own, with a number that is higher than all others.
func TestV1153FindsThem(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.set(9, false)
	r.keep()
	r.off(emu.Always)
	words := func(at int) []uint32 {
		return Map(emu.AsWords(r.h.Read(at, 4*48)), func(w int) uint32 { return uint32(w) })
	}
	page := words(firstLog)
	check.Equal(t, page[47], emu.Total(page[:47]), "the check word")
	check.Equal(t, page[40:46], slices.Repeat([]uint32{0xFFFFFFFF}, 6), "what is free")
	check.That(t, page[46] > r.saved().Number, "the number is %d, and that of the log %d", page[46], r.saved().Number)
	check.Equal(t, r.h.Read(firstLog, 136), r.ours())
	var edges []int
	second := 0xFFFFFFE0
	for n, f := range filtersOf(r.h) {
		second |= f[0] & 1 << n
		for _, e := range f[1:] {
			edges = append(edges, e/50)
		}
	}
	check.Equal(t, r.h.Read(firstLog+136, 24), append(emu.Bytes(edges...), emu.Words(second)...), "the filters")
	for i := range 9 {
		old := words(emu.WordsPage + 0xA0 + 192*i)
		check.That(t, old[47] != emu.Total(old[:47]), "entry %d of its log is valid", i)
	}
}

func TestStockFindsItsOwnAndOursAreStillThereAfterIt(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.set(6, false)
	r.keep()
	r.set(7, true)
	r.h.Put(Stored, 2)
	r.off(emu.Always)
	old := started(t, r.h.Pages(), stock...)
	a, b := old.now(), r.now()
	check.That(t, a.stock == b.stock && a.settings[:0x3C] == b.settings[:0x3C] && a.bands == b.bands, "stock does not find: %v", a.differs(b))
	check.Equal(t, old.f.Words, 0, "words")
	old.h.PutByte(Settings+AtSpeed, 0x2A)
	old.h.Call(switchOff)
	check.Equal(t, old.h.Read(firstLog, 0x400), emu.Erased[:0x400], "behind stock's settings")
	back := old.again()
	check.Equal(t, back.h.Byte(Settings+AtSpeed), 0x2A)
	check.Equal(t, back.ours(), r.ours())
	back.keep() // and from now on the page is like ours again
	check.That(t, back.saved().Page > 0, "the page has no entry")
	same(t, back.again().now(), back.now(), "after stock's firmware")
	old.h.Call(stocksSave) // a menu of stock's saves, and that erases the log. Then ours are gone
	check.Equal(t, old.again().ours(), emu.Erased[:136])
}

// Ours stay, as before, but the VFOs are equal then. It erases the log, so the page has them until something is saved.
func TestAfterAFactoryReset(t *testing.T) {
	t.Parallel()
	r := started(t, nothing())
	r.set(7, false)
	r.keep()
	r.h.Write(Stored+24, []byte("KF1BER"))
	r.keep()
	before := r.now()
	r.h.Skip(0x0800E4E0, 0x080108AC)
	r.h.Call(factoryReset)
	want := r.now()
	check.That(t, want.ours[:88] == before.ours[:88] && want.newer[:6] == before.newer[:6] && want.stock == before.stock, "changed: %v", want.differs(before))
	saved := r.saved()
	check.That(t, saved.Log == nil && saved.Page > 0, "the log is still there, or the page is not")
	same(t, r.again().now(), want, "after the next start")
	r = r.again()
	r.f.Forget()
	r.keep()
	check.Equal(t, r.f.Erased, []int{emu.WordsPage})
	same(t, r.again().now(), want, "after it is saved")
}

// ---- the filters ----

func TestFiltersFromTheLogFitTheMode(t *testing.T) {
	t.Parallel()
	for mode := range 3 {
		check.Each(t, mode, func(t *testing.T) {
			d := newAtDesk(t)
			d.Set("Filter Mode", 1)
			d.Set("Filter Width", -3)
			usual := filtersOf(started(t, nothing()).h)
			d.PutByte(FilterMode, d.Byte(FilterMode)&^3|mode)
			d.fails(emu.Always)
			h := d.again().h
			check.Equal(t, h.Byte(FilterMode)&3, mode, "the filter mode")
			for n, f := range filtersOf(h) {
				check.That(t, max(f[1], f[3]) < min(f[2], f[4]), "filter %d is empty: %v", n, f)
				check.That(t, mode == 0 || f[1] == f[3] && f[2] == f[4], "filter %d has two windows: %v", n, f)
				u := usual[n]
				check.That(t, mode != 0 || f[2]-f[1] == u[2]-u[1] && f[4]-f[3] == u[4]-u[3], "stock's windows always have the same width: %v", f)
			}
		})
	}
}

// The width or the center, in Stock BPF1 or BPF2.
func TestWhatTheFilterKnobSetsComesBackToo(t *testing.T) {
	t.Parallel()
	d := newAtDesk(t)
	d.Set("Filter Mode", 1)
	d.Put(d.Word(filterTable+4*2), 1)
	d.keep()
	for _, h := range []*emu.Head{d.h, d.again().h} {
		f := filtersOf(h)
		check.Equal(t, Map(f[:], func(f [5]int) int { return f[0] }), []int{0, 0, 1, 0, 0})
	}
}
