package scroll

import (
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The head alone: where the scope is.

// apart are the columns between two lines of the grid, for every span.
var apart = []int{20, 20, 25, 32, 16, 20, 25, 16, 20, 25, 16, 20, 25, 32, 16, 20}

func view(way, code, mode int) ScrollView {
	return ScrollView{Way: way, Code: CodeOf(code), Mode: ModeOf(mode)}
}

// allHeard says whether a span has all that the receiver hears. Then Page is as Straight, as there is nowhere to go.
func allHeard(code int) bool { return code == 0 || code == 41 }

func TestARadioThatNeverSetItHasCenter(t *testing.T) {
	t.Parallel()
	s := NewScroller(t, view(Centered, 48, CW))
	s.Next()
	check.Equal(t, s.Half(More), 0)
	check.Equal(t, s.Call("place_code"), 0)
}

func TestCenterDrawsWhatThereWasWithoutIt(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 45, 48, 55} {
		for _, mode := range []int{SSB, CW, CWR, AM} {
			check.Each(t, name(code, " ", mode), func(t *testing.T) {
				units := []*Scroller{NewScroller(t, view(Centered, code, mode)), NewScroller(t, view(Centered, code, mode), emu.HeadPatches("scroll-head", "menu-head")...)}
				walks := []*Walk{NewWalk(units[0], 1, mode == CW), NewWalk(units[1], 1, mode == CW)}
				r := emu.Rand(2)
				for n := range 40 {
					levels := make([]int, emu.WIDTH)
					for x := range levels {
						levels[x] = r.IntN(37)
					}
					for i, s := range units {
						walks[i].Step()
						s.With(levels, false, 0)
					}
					if n%4 == 0 {
						check.That(t, *units[0].LCD == *units[1].LCD, "picture %d is another one", n)
					}
					for at, size := range map[int]int{Waterfall: 4800, LevelsShown: 320, LevelsNew: 320} {
						check.That(t, slices.Equal(units[0].Read(at, size), units[1].Read(at, size)), "%#x is not the same in step %d", at, n)
					}
				}
			})
		}
	}
}

func TestStraightHasTheDialInTheMiddle(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 42, 47, 55} {
		s := NewScroller(t, view(Straight, code, CW))
		w := NewWalk(s, 1, true)
		for range 60 {
			w.Step()
			check.Equal(t, s.Next(), Near(s.Hz(), code))
			check.Equal(t, s.Call("place_code"), 128)
		}
	}
}

func TestThePassbandIsAlwaysInView(t *testing.T) {
	t.Parallel()
	// In Push and Page the scope only moves if it has to: when the passband comes within 16 columns of an edge, or the receiver does not hear what would
	// be on the other one.
	for _, code := range []int{0, 41, 42, 45, 48, 50, 52} {
		for _, way := range []int{Push, Page} {
			for _, mode := range []int{CW, SSB} {
				check.Each(t, name(code, " ", way, " ", mode), func(t *testing.T) { inView(t, way, code, mode) })
			}
		}
	}
}

func inView(t *testing.T, way, code, mode int) {
	s, column := NewScroller(t, view(way, code, mode)), float64(Span(code))/160
	hears, stood := Hears/column-80, 0 // so many columns it may be away from the receiver
	asStraight := way == Page && allHeard(code)
	s.Next()
	w := NewWalk(s, 1, true)
	for step := range 150 {
		w.Step()
		a, b := s.InView()
		before, after := s.Place(), s.Next()
		c, d := s.InView()
		receiver := float64(s.Hz()+s.RIT-StationAt(s.Byte(Settings+AtMode), s.View.Pitch)) / column
		away, off := float64(after)-receiver, math.Abs((c+d)/2-80.5)
		check.That(t, math.Abs(away) <= max(hears, 0)+0.1 || asStraight, "step %d: it is %g columns away from the receiver", step, away)
		if b-a > 128.5 || asStraight {
			check.Equal(t, after, Near(s.Hz(), code), "step", step)
			continue
		}
		if b-a >= 126.5 {
			continue
		}
		check.That(t, c > 15 && d < 145, "step %d: the passband is from %g to %g", step, c, d)
		switch {
		case max(math.Abs(away), math.Abs(float64(before)-receiver)) > hears-2.6:
			stood += b2i(after == before)
			check.That(t, way == Push || after == before || off <= 1.5, "step %d: it jumps to a wrong place", step) // it jumps earlier, too
		case a > 17 && b < 143:
			check.Equal(t, after, before, "step", step)
			stood++
		case after == before:
			check.That(t, a > 15 && b < 145, "step %d: it stands", step) // rounded: just as well
		case way == Page || b < 0 || a > 160:
			check.That(t, off <= 1.5, "step %d: the passband is %g columns off the middle", step, off)
		case a < 15:
			check.Near(t, float64(before-after), 16-a, 1.6, "step", step)
		case b > 145:
			check.Near(t, float64(after-before), b-144, 1.6, "step", step)
		}
		check.Equal(t, s.Next(), after, "step %d: and there it stays", step)
	}
	check.That(t, stood > 10 || asStraight || mode == SSB && code >= 50, "it only stood %d times", stood)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestNoRoomForThePassband(t *testing.T) {
	t.Parallel()
	for _, way := range []int{Push, Page} {
		s := NewScroller(t, view(way, 55, SSB))
		w := NewWalk(s, 1, false)
		for range 40 {
			w.Step()
			check.Equal(t, s.Next(), Near(s.Hz(), 55))
			check.Equal(t, s.Call("place_code"), 128)
		}
	}
}

// filled puts something into the waterfall. After the next picture, the function that it returns has the rows without the new one, now and before.
func filled(s *Scroller) func() (now, before [][]int) {
	rows := RandomRows(emu.Rand(1))
	PutRows(s.Head, rows)
	return func() (now, before [][]int) {
		there := Rows(s.Head)
		for y := range rows {
			if y != newest(s) {
				now, before = append(now, there[y][:]), append(before, rows[y][:])
			}
		}
		return now, before
	}
}

// newest is the row of the last picture.
func newest(s *Scroller) int { return (s.Byte(NewestRow) + 1) % 15 }

// oneColor says whether all of a part is the same.
func oneColor(rows [][]int, from int) bool {
	for _, row := range rows {
		for _, c := range row[from:] {
			if c != rows[0][from] {
				return false
			}
		}
	}
	return true
}

func TestANewSpanOrWayStartsInTheMiddle(t *testing.T) {
	t.Parallel()
	for _, way := range []int{Straight, Push, Page} {
		s := NewScroller(t, view(Push, 48, CW))
		s.Next()
		s.SetHz(Home + 2500)
		s.Next()
		s.SetWay(way)
		if way == Push {
			s.SetSpan(47)
		}
		after, was := filled(s), s.Place()
		by := s.Next() - was
		check.Between(t, s.Place()-Near(s.Hz(), s.View.Code), -1, 1)
		now, before := after()
		if way == Push { // they are of another scale
			check.Equal(t, now, before)
			continue
		}
		check.Between(t, by, 1, 159)
		for y := range now {
			check.Equal(t, now[y][:160-by], before[y][by:])
		}
		var rest [][]int
		for _, row := range now {
			rest = append(rest, row[160-by:])
		}
		check.That(t, oneColor(rest, 0), "what comes in is not empty")
	}
}

func TestTheOtherVFOWithAnotherWay(t *testing.T) {
	t.Parallel()
	// With Full each VFO has its own. What A has heard is not in the waterfall of B, unless B has Center, which is stock.
	for _, ways := range [][2]int{{Centered, Straight}, {Centered, Push}, {Straight, Push}, {Push, Page}, {Page, Straight}, {Push, Centered}} {
		s := NewScroller(t, view(ways[0], 48, CW))
		s.Next()
		s.SetHz(Home + 1500)
		s.Next()
		after := filled(s)
		s.SetHz(7_030_000)
		s.SetWay(ways[1])
		s.Next()
		now, before := after()
		check.Between(t, s.Place()-Near(s.Hz(), 48), -1, 1)
		if ways[1] == Centered {
			check.Equal(t, now, before)
		} else {
			check.That(t, oneColor(now, 0), "%v: something is left", ways)
		}
	}
}

// moved is a row of columns that has gone to the left by so many, and what comes in.
func moved(row []int, by, empty int) []int {
	out := make([]int, len(row))
	for x := range out {
		out[x] = empty
		if from := x + by; from >= 0 && from < len(row) {
			out[x] = row[from]
		}
	}
	return out
}

func TestWhatIsOnTheScreenGoesAlong(t *testing.T) {
	t.Parallel()
	const levelsAreThere = 0x0800A398
	for _, way := range []int{Straight, Push, Page} { // the waterfall and the levels: by whole columns, and what comes in is empty
		check.Each(t, way, func(t *testing.T) {
			s, r, moves := NewScroller(t, view(way, 48, CW)), emu.Rand(3), map[int]bool{}
			s.Next()
			empty := OnScreen(s.Call("waterfall_colour", 0))
			w := NewWalk(s, 1, true)
			for range 120 {
				w.Step()
				old, levels := RandomRows(r), make([]int, emu.WIDTH)
				for x := range levels {
					levels[x] = 1 + r.IntN(36)
				}
				PutRows(s.Head, old)
				s.PutHalf(LevelsShown, levels...)
				last, before, seen := s.Byte(NewestRow), s.Place(), []int(nil)
				hook := s.On(levelsAreThere, func() {
					if seen == nil {
						seen = emu.AsHalves(s.Read(LevelsShown, 320))
					}
				})
				by := s.Next() - before
				hook.Remove()
				now := Rows(s.Head)
				for y := range now {
					if y != last {
						check.Equal(t, now[y][:], moved(old[y][:], by, empty), "row %d after %d columns", y, by)
					}
				}
				check.Equal(t, seen, moved(levels, by, 0))
				moves[max(min(by, 200), -200)] = true
			}
			check.That(t, moves[200] && moves[-200] && len(moves) > 8, "it only moved by %v", moves)
		})
	}
}

func TestAPictureThatWasMadeForAnotherPlace(t *testing.T) {
	t.Parallel()
	// The dial has turned since. What it shows is drawn where it belongs. Without a place, or for another span, it is drawn as it is.
	s := NewScroller(t, view(Push, 48, CW))
	s.Next()
	shows := func(want []int, what ...any) {
		t.Helper()
		check.Equal(t, emu.AsHalves(s.Read(LevelsNew, 320)), want, what...)
	}
	for _, by := range []int{0, 1, -3, 40, 159, -159, 160, 5000, -5000} {
		s.With(UsualLevels, false, s.PlaceWord(s.Place()-by))
		shows(moved(UsualLevels, by, 0), by)
	}
	for _, word := range []int{0, s.PlaceWord(s.Place()+9) ^ 1<<16, 0x12345678} {
		s.With(UsualLevels, false, word)
		shows(UsualLevels, word)
	}
}

func TestTheGridStandsWithTheScope(t *testing.T) {
	t.Parallel()
	// In Push and Page the lines are at round frequencies: whole multiples of what is between two of them. In Straight one is at the dial.
	for n, code := range Codes() {
		check.Each(t, code, func(t *testing.T) {
			for _, way := range []int{Straight, Push, Page} {
				s := NewScroller(t, view(way, code, CW))
				for _, steps := range []int{0, 7, 25} {
					s.SetHz(Home + steps*s.Step())
					lines, _, _ := s.Grid()
					check.That(t, len(lines) >= 159/apart[n]-1, "there are only %d lines", len(lines)) // one may be behind the dial's
					first := 0
					if way == Push || way == Page && !allHeard(code) {
						first = s.Place()
					}
					for _, x := range lines {
						check.Equal(t, (first+x-80)%apart[n], 0, "way %d, column %d", way, x)
					}
				}
			}
		})
	}
}

func TestAllLinesAreAtTheirFrequencies(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{Straight, 0}, {Straight, 48}, {Push, 0}, {Push, 45}, {Push, 48}, {Page, 48}, {Page, 43}} {
		way, code := c[0], c[1]
		for _, mode := range []int{LSB, SSB, CW, CWR, AM} {
			check.Each(t, name(c, " ", mode), func(t *testing.T) {
				s := NewScroller(t, view(way, code, mode))
				s.Next()
				for _, c := range []struct{ hz, rit, xit int }{{Home, 0, 0}, {Home + 1500, 0, 0}, {Home + 1500, 300, 0}, {Home + 1700, 0, -400}, {Home + 1200, -500, 500}} {
					s.SetHz(c.hz)
					s.SetOffsets(c.rit, c.xit)
					_, sent, heard := s.Grid()
					sends, hears := OnScope(float64(c.hz+c.xit), s.Place(), code), OnScope(float64(c.hz+c.rit), s.Place(), code)
					check.Equal(t, sent, []int{sends})
					if hears != sends {
						check.Equal(t, heard, []int{hears})
					} else {
						check.Equal(t, len(heard), 0)
					}
					first, last := s.Passband()
					e := s.Edges()
					for n, column := range []int{first, last} {
						want := 80.5 + float64(8*(c.hz+c.rit+e[n])-s.Place()*s.Step())/float64(s.Step())
						check.Near(t, float64(column), min(max(want, 0), 159), 1.6, "%+v", c)
					}
				}
			})
		}
	}
}

func TestSplitToAFrequencyOnTheScope(t *testing.T) {
	t.Parallel()
	s := NewScroller(t, view(Push, 48, CW)) // the scope stands still while the radio transmits there
	s.Split(Home + 2000)
	s.Next()
	place := s.Next()
	want := OnScope(Home+2000, place, 48)
	_, sent, _ := s.Grid()
	check.Equal(t, sent, []int{want})
	check.Equal(t, s.NextSent(), place)
	check.Equal(t, s.Call("column", 0), want)
	check.Equal(t, s.Next(), place)
}

func TestXITIsTheOtherVFOsInSplit(t *testing.T) {
	t.Parallel()
	s := NewScroller(t, view(Push, 48, CW)) // so it does not move the scope
	s.Next()
	s.SetHz(Home + 2500)
	place := s.Next()
	s.Split(Home + 9000)
	s.SetOffsets(0, 500)
	check.Equal(t, s.Next(), place)
	s.Split(0)
	check.That(t, s.Next() > place, "XIT does not move it without split")
}

func TestSplitToOneThatIsNot(t *testing.T) {
	t.Parallel()
	var first *emu.Picture // transmitting is shown as in Center then, and nothing in the waterfall moves
	for _, way := range []int{Centered, Straight, Push, Page} {
		s := NewScroller(t, view(way, 50, CW))
		s.Split(Home + 9000)
		s.Next()
		place := s.Next()
		before := Rows(s.Head)
		s.Write(LevelsShown, make([]byte, 320))
		check.Equal(t, s.With(UsualLevels, true, 0), place)
		for y, row := range Rows(s.Head) {
			check.That(t, y == newest(s) || row == before[y], "row %d has moved", y)
		}
		scope := &emu.Picture{}
		copy(scope[ScopeTop:112], s.LCD[ScopeTop:112])
		if first == nil {
			first = scope
		}
		check.That(t, *scope == *first, "way %d looks different", way)
		check.Equal(t, s.Next(), place)
	}
}

// ---- Recenter ----

// frames are the pictures of 85 ms until it begins: about 3, 5 and 10 s.
var frames = []int{0, 33, 55, 110}

// rested has the passband away from the middle, and the dial has just been let go.
func rested(t *testing.T, v ScrollView, choice, by int) *Scroller {
	s := NewScroller(t, v)
	s.PutByte(RecenterAt, choice<<4|3)
	s.Next()
	s.SetHz(s.Hz() + by)
	s.Next()
	return s
}

// stander is one that should not move.
type stander struct {
	*Scroller
	t *testing.T
}

// stands says that it does not move for so many pictures.
func (s stander) stands(pictures int) {
	s.t.Helper()
	place := s.Place()
	for n := range pictures {
		check.Equal(s.t, s.Next(), place, "picture", n)
	}
}

func TestItGlidesBack(t *testing.T) {
	t.Parallel()
	for _, way := range []int{Push, Page} { // after that time, a column or two with every picture, and it ends in the middle. The waterfall goes along
		for choice := 1; choice < 4; choice++ {
			for _, by := range []int{2500, -2400} {
				check.Each(t, name(way, " ", choice, " ", by), func(t *testing.T) { glides(t, way, choice, by) })
			}
		}
	}
}

func glides(t *testing.T, way, choice, by int) {
	s := rested(t, view(way, 48, CW), choice, by)
	start, stood := s.OffMiddle(), s.Place()
	check.Between(t, math.Abs(start), 30, 64)
	stander{s, t}.stands(frames[choice])
	seen, before := []int{stood}, RandomRows(emu.Rand(1))
	PutRows(s.Head, before)
	for n := range 60 {
		seen = append(seen, s.Next())
		if n == 9 {
			now, far := Rows(s.Head), seen[len(seen)-1]-stood
			check.Between(t, max(far, -far), 16, 19)
			for i := 11; i < 15; i++ { // these are from before
				y := (newest(s) + i) % 15
				check.Equal(t, now[y][30:130], before[y][30+far:130+far])
			}
		}
	}
	var steps []int
	for n := range seen[1:] {
		steps = append(steps, (seen[n+1]-seen[n])*int(math.Copysign(1, start)))
	}
	begins, ends := slices.IndexFunc(steps, func(n int) bool { return n != 0 }), slices.Index(steps, 0)
	if begins > 0 {
		ends = begins + slices.Index(steps[begins:], 0)
	}
	glide := slices.Clone(steps[begins:ends]) // without a stop, and slower at the end
	check.That(t, slices.Contains(glide, 1) && slices.Contains(glide, 2) && slices.Max(glide) == 2 && slices.Min(glide) == 1, "it goes by %v", steps)
	check.That(t, slices.IsSortedFunc(glide, func(a, b int) int { return b - a }), "it gets faster again: %v", steps)
	check.That(t, ends < len(steps)-8 && slices.Max(steps[ends:]) == 0 && slices.Min(steps[ends:]) == 0, "it does not stop: %v", steps)
	check.Between(t, s.OffMiddle(), -1, 1)
	check.Equal(t, s.Next(), seen[len(seen)-1])
}

func TestOffIsWhatThereWas(t *testing.T) {
	t.Parallel()
	for _, raw := range []int{0, 0xF0, 0xFF, 0x40, 0x83} { // never saved, and what does not exist
		s := rested(t, view(Push, 48, CW), 1, 2500)
		s.PutByte(RecenterAt, raw)
		stander{s, t}.stands(300)
	}
}

func TestTheOtherTwoHaveTheDialInTheMiddleAnyway(t *testing.T) {
	t.Parallel()
	for _, way := range []int{Centered, Straight} {
		s := rested(t, view(way, 48, CW), 1, 2500)
		check.Equal(t, s.Place(), Near(s.Hz(), 48))
		stander{s, t}.stands(80)
	}
}

func TestWhoeverTurnsOrSendsIsLeftAlone(t *testing.T) {
	t.Parallel()
	for what, do := range map[string]func(s *Scroller){ // it stops at once, and waits again. While the radio sends it never moves
		"dial":            func(s *Scroller) { s.SetHz(s.Hz() + 300) },
		"a step of 10 Hz": func(s *Scroller) { s.SetHz(s.Hz() - 10) },
		"RIT":             func(s *Scroller) { s.SetOffsets(20, 0) },
		"XIT":             func(s *Scroller) { s.SetOffsets(0, -20) },
		"sending":         nil,
	} {
		check.Each(t, what, func(t *testing.T) {
			s := rested(t, view(Push, 48, CW), 1, 2500)
			for range frames[1] + 8 {
				s.Next()
			}
			before := s.Place()
			if do == nil {
				for range 100 {
					check.Equal(t, s.NextSent(), before)
				}
			} else {
				do(s)
				check.Equal(t, s.Next(), before)
			}
			stander{s, t}.stands(frames[1])
			s.Next()
			check.That(t, s.Next() != before, "it does not begin again")
		})
	}
}

func TestAFewColumnsAreNotWorthIt(t *testing.T) {
	t.Parallel()
	for hz, moves := range map[int]bool{300: false, 360: false, 460: true} { // a column is 50 Hz
		s := rested(t, view(Push, 48, CW), 1, hz)
		stood := s.Place()
		for range frames[1] + 30 {
			s.Next()
		}
		check.Equal(t, s.Place() != stood, moves, hz)
		check.That(t, !moves || math.Abs(s.OffMiddle()) <= 1, "it is %g columns off the middle", s.OffMiddle())
	}
}

func TestNorDoesItGoWhereTheReceiverHearsNothing(t *testing.T) {
	t.Parallel()
	// At 40 kHz the scope may only be 20 columns away from the receiver. With CW the dial is not where that is.
	s, column := rested(t, view(Push, 41, SSB), 1, 9000), float64(Span(41))/160
	for range frames[1] + 60 {
		receiver := float64(s.Hz()+s.RIT) / column
		check.Between(t, math.Abs(float64(s.Next())-receiver), 0, Hears/column-80+0.6)
	}
}

func TestTheLineForItAndItsNeighborInTheByte(t *testing.T) {
	t.Parallel()
	d := NewSaved(t) // TX Limit has the other half
	pictures := d.In("Recenter", ByKnob(-1), ByKnob(1), ByKnob(1), ByKnob(5), ByKnob(-1))
	check.Equal(t, Values(t, pictures), []string{"Off", "Off", "3 s", "5 s", "10 s", "5 s"})
	limit := d.Value("TX Limit")
	d.Set("TX Limit", 1)
	d = d.OffAndOn()
	check.Equal(t, d.Value("Recenter"), "5 s")
	check.That(t, d.Value("TX Limit") != limit, "TX Limit is as before")
	d.Set("Recenter", -3)
	check.That(t, d.Value("TX Limit") != limit, "Recenter has changed TX Limit")
	check.Equal(t, d.Value("Recenter"), "Off")
}

// ---- what it tells the main unit ----

func TestTheMainUnitGetsThePlace(t *testing.T) {
	t.Parallel()
	for _, way := range []int{Centered, Straight, Push, Page} {
		s := NewScroller(t, view(way, 48, CW))
		s.Next()
		a, b := s.InView()
		w := NewWalk(s, 1, true)
		for n := range 80 {
			w.Step()
			if n%3 != 0 { // else the dial has moved since the last picture
				s.Next()
				a, b = s.InView()
			}
			s.Write(HeadFrame, s.Read(Settings, 0x60))
			s.Call("before_crc")
			sent, now, near := s.Read(HeadFrame, 0x60), s.Read(Settings, 0x60), Near(s.Hz(), 48)
			check.That(t, sent[0] == 0x55 && sent[1] == 0xAA && slices.Equal(sent[3:0x37], now[3:0x37]) && now[2] == 0 && now[3] == 0, "way %d, step %d: something else has changed", way, n)
			said := int(sent[2])
			switch {
			case way == Centered:
				check.Equal(t, said, 0)
			case way == Straight || b-a > 128.5: // there is no room for the passband
				check.Equal(t, said, 128)
			case b-a > 126.5:
				check.That(t, said != 0, "it says nothing")
			case n%3 != 0:
				check.Equal(t, near+said-128, s.Place())
			default:
				check.Equal(t, near+said-128, max(min(s.Place(), near+127), near-127))
			}
		}
	}
}

func TestBeforeTheFirstPictureAndAfterAChange(t *testing.T) {
	t.Parallel()
	var s *Scroller
	says := func(want ...int) {
		t.Helper()
		got := s.Call("place_code")
		check.That(t, slices.Contains(want, got), "it says %d", got)
	}
	for _, junk := range [][]int{{0, 0, 0, 0}, {-1, -1, -1, -1}, {0x03020100, 0x07060504, 0x0B0A0908, 0x0F0E0D0C}} { // whatever is in the RAM that nothing clears
		s = NewScroller(t, view(Push, 48, CW))
		s.Put(ScopeAt, junk...)
		says(128)
		s.Next()
		check.Equal(t, s.Word(ScopeAt), 0x53434F50)
		check.Between(t, s.Place()-Near(Home, 48), -1, 1)
	}
	below := func() {
		t.Helper()
		s.Next()
		check.That(t, s.Call("place_code") < 128, "it is not away from the dial")
	}
	s.SetHz(Home + 1500)
	below()
	s.PutByte(ScopeAt, 0) // all of it is right but the word that says so
	says(128)
	s.Next()
	says(127, 128)
	s.SetHz(Home + 3000)
	below()
	s.SetSpan(47)
	says(128)
	s.SetSpan(48)
	s.SetWay(Page)
	says(128)
}
