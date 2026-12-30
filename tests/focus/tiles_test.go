package focus

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The seven tiles at the left: what is on, what needs attention, and what has just been switched off.

const (
	off  = "off"
	isOn = "on"
	mind = "mind"
)

type shape [17][17]bool

// names has every tile as it is drawn, from tiles.h.
var names = sync.OnceValue(func() map[shape]string {
	data, err := os.ReadFile(filepath.Join(emu.Project().Root, "patches", "cwview-head", "tiles.h"))
	if err != nil {
		panic(err)
	}
	number := func(s string) int {
		n, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(s), "0x"), 16, 64)
		if err != nil {
			panic(err)
		}
		return int(n)
	}
	letters, pictures, out := map[rune]int{}, map[string][]int{}, map[shape]string{}
	for _, m := range regexp.MustCompile(`'(.)' << 20 \| 0x([0-9a-f]{5})`).FindAllStringSubmatch(string(data), -1) {
		letters[rune(m[1][0])] = number(m[2])
	}
	for _, m := range regexp.MustCompile(`\{\{([^}]*)\}, "([^"]*)"\}`).FindAllStringSubmatch(string(data), -1) {
		pictures[m[2]] = Map(strings.Split(m[1], ","), number)
	}
	for _, agc := range []string{"A-S", "A-F", "A--"} {
		pictures[agc] = pictures["AGC"]
	}
	for name, rows := range pictures {
		var s shape
		for y, row := range rows {
			for x := range 8 {
				s[y+1][4+x] = row>>(7-x)&1 != 0
			}
		}
		left := (17 - (5*len(name) - 1)) / 2
		for i, c := range name {
			bits, known := letters[c]
			if !known {
				panic("tiles.h has no letter " + string(c))
			}
			for n := range 20 {
				s[10+n/4][left+5*i+n%4] = bits>>(19-n)&1 != 0
			}
		}
		out[s] = name
	}
	return out
})

func TestEveryTileIsAnotherOne(t *testing.T) {
	check.Equal(t, len(names()), 22)
}

type tile struct{ name, state string }

// none is a place without one.
var none = tile{}

// tiles reads them from top to bottom.
func tiles(f *Focus) (seen [7]tile) {
	f.T.Helper()
	p := f.LCD
	corner := func(x, y int) bool { return x%16 == 0 && y%16 == 0 }
	for n, top := range []int{0, 18, 38, 56, 74, 92, 110} {
		paper, state, ink, s := p[top][2], off, InDim, shape{}
		if Same(paper, TileOn) {
			state, ink = isOn, InWhite
		} else if Same(paper, TileMind) {
			state, ink = mind, InWhite
		}
		check.That(f.T, state != off || paper == 0, "tile %d is on %04x", n, paper)
		for y := range s {
			for x := range s[y] {
				c := p[top+y][x]
				if state != off && corner(x, y) {
					check.That(f.T, c == 0, "tile %d is not round", n)
				} else if s[y][x] = c != paper; s[y][x] {
					check.That(f.T, Same(c, ink), "tile %d has the color %04x", n, c)
				}
			}
		}
		if s != (shape{}) {
			name, known := names()[s]
			check.That(f.T, known, "tile %d cannot be read", n)
			seen[n] = tile{name, state}
		}
	}
	check.That(f.T, p.Blank(17, 0, 19, emu.HEIGHT) && p.Blank(0, 37, 17, 38) && !slices.Contains(p[36][3:14], emu.Black), "the line between the tiles is not there")
	return seen
}

func has(f *Focus, name, state string) bool {
	f.T.Helper()
	all := tiles(f)
	return slices.Contains(all[:], tile{name, state})
}

// set switches something, as the menus and buttons leave it.
func set(f *Focus, name string, on bool) {
	f.T.Helper()
	more, n := f.Byte(More), b2i(on)
	switch name {
	case "NB":
		f.Flag(FlagNB, on)
	case "SPL":
		f.Flag(FlagSplit, on)
	case "TUN":
		f.Flag(FlagTune, on)
	case "LCK":
		f.Flag(FlagLock, on)
	case "PHN":
		f.Flag(FlagPhones, on)
	case "BK":
		f.Flag(FlagBreakIn, on)
	case "PRE":
		f.PutByte(Settings+8, n)
	case "ATT":
		f.PutByte(Settings+8, 2*n)
	case "A--", "A-S", "A-F":
		agc := 3
		if on {
			agc = map[string]int{"A--": 0, "A-S": 1, "A-F": 2}[name]
		}
		f.PutByte(Settings+AtAGC, agc)
	case "PK":
		f.PutByte(0x20008874, n)
	case "NF":
		f.PutByte(0x20008918, f.Byte(0x20008918)&^1|n)
	case "NR":
		f.PutByte(More, more&^0x20|0x20*n)
	case "KEY":
		f.PutByte(0x200088FE, n)
	case "MSG":
		f.PutByte(Playing, n, 1)
		f.Playing = 9 * n
	case "BAT":
		f.PutByte(0x2000894A, 5*n)
		f.PutByte(0x2000885E, 0x41*n)
		f.PutByte(Settings+AtPower, 20)
	case "LIC":
		f.PutByte(More, more&^0x1C|2<<2)
		for vfo := range 2 {
			f.Put(Settings+16*vfo+AtFreq, 14_061_500-51_500*n)
		}
	default:
		f.T.Fatalf("there is no %s", name)
	}
	f.Frame()
}

// quiet is a radio where nothing is on but break-in.
func quiet(t *testing.T) *Focus {
	f := NewFocus(t, FocusView{})
	set(f, "PRE", false)
	return f
}

func TestWhatIsThereAtFirst(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	check.Equal(t, tiles(f), [7]tile{{"BK", isOn}, {"RIT", off}}) // the others only if they have been used
	f.Whole()
}

func TestEachOfThem(t *testing.T) {
	t.Parallel()
	state := map[string]string{}
	for _, name := range []string{"NR", "NB", "PK", "NF", "PRE", "A-S", "A-F", "TUN", "PHN", "KEY"} {
		state[name] = isOn
	}
	for _, name := range []string{"ATT", "A--", "SPL", "LCK", "MSG", "BAT", "LIC"} {
		state[name] = mind
	}
	for name, how := range state { // what is on has a tile, and what one has switched stays for a while, dimmed
		check.Each(t, name, func(t *testing.T) {
			f := quiet(t)
			set(f, name, true)
			seen := tiles(f)
			check.Equal(t, Count(seen[:], func(s tile) bool { return s == tile{name, how} }), 1)
			for _, s := range seen[1:] {
				check.That(t, s == none || s.name == name || s.state == off, "%v is there, too", s)
			}
			f.Whole()
			set(f, name, false)
			left := name
			switch name {
			case "ATT":
				left = "PRE"
			case "A-S", "A-F", "A--":
				left = "AGC"
			}
			seen = tiles(f)
			for _, s := range seen[1:] {
				check.That(t, s == none || s.state == off, "%v is still there", s)
			}
			check.Equal(t, slices.Contains(seen[:], tile{left, off}), !slices.Contains([]string{"MSG", "KEY", "BAT", "LIC"}, name))
			f.Whole()
		})
	}
}

func TestTwoAreAlwaysThere(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		rit, xit int
		is       tile
	}{{0, 0, tile{"RIT", off}}, {10, 0, tile{"RIT", isOn}}, {0, -10, tile{"XIT", mind}}, {-10, 10, tile{"R+X", mind}}} {
		for _, qsk := range []bool{false, true} {
			f, state := NewFocus(t, FocusView{RIT: c.rit, XIT: c.xit}), off
			set(f, "BK", qsk)
			if qsk {
				state = isOn
			}
			for _, name := range []string{"NR", "NB", "PK", "NF", "PRE", "SPL", "LCK", "PHN", "TUN"} {
				set(f, name, true)
				seen := tiles(f)
				check.Equal(t, seen[:2], []tile{{"BK", state}, c.is})
			}
		}
	}
}

func TestWhatNeedsAttentionComesFirstThenWhatIsOnThenTheLatest(t *testing.T) {
	t.Parallel()
	f := quiet(t)
	is := func(state string, want ...string) {
		t.Helper()
		seen, there := tiles(f), []string{}
		for _, s := range seen[2:] {
			if s != none && s.state == state {
				there = append(there, s.name)
			}
		}
		slices.Sort(there)
		slices.Sort(want)
		check.Equal(t, there, want)
	}
	for _, name := range []string{"NR", "NB", "PK", "NF", "TUN", "PHN"} {
		set(f, name, true)
	}
	is(isOn, "NB", "PK", "NF", "TUN", "PHN") // the latest five
	before := tiles(f)
	set(f, "LCK", true)
	now, changed := tiles(f), 0
	for n := range now {
		changed += b2i(now[n] != before[n])
	}
	check.Equal(t, changed, 1) // the others stay
	is(mind, "LCK")
	is(isOn, "PK", "NF", "TUN", "PHN")
	for _, name := range []string{"SPL", "ATT", "MSG", "LIC"} {
		set(f, name, true)
	}
	is(mind, "LCK", "SPL", "ATT", "MSG", "LIC")
	for _, name := range []string{"SPL", "ATT", "MSG", "LIC", "LCK", "NB", "PK", "NF", "TUN"} {
		set(f, name, false)
	}
	is(isOn, "NR", "PHN")
	is(off, "TUN", "NF", "PK")
	f.Whole()
}

func TestAfterAMenuTheSameOnesAreThere(t *testing.T) {
	t.Parallel()
	f := quiet(t)
	for _, name := range []string{"TUN", "PHN", "SPL"} {
		set(f, name, true)
		set(f, name, false)
	}
	before := tiles(f)
	f.System(Key(KeyExit))
	f.Frame()
	check.Equal(t, tiles(f), before)
	for _, name := range []string{"TUN", "PHN", "SPL"} {
		check.That(t, has(f, name, off), "%s is not there", name)
	}
}

func TestTheLicenseIsAboutWhereItSends(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{Freq: 14_010_000})
	f.PutByte(More, 2<<2)
	at := func(a, b int, warns bool) {
		t.Helper()
		f.Put(Settings+AtFreq, a)
		f.Put(Settings+16+AtFreq, b)
		f.Frames(2)
		check.Equal(t, has(f, "LIC", mind), warns)
	}
	at(14_010_000, 14_061_500, true)
	f.Flag(FlagSplit, true)
	at(14_010_000, 14_061_500, false)
	check.Equal(t, f.SecondRow(InAmber), "TX 61.50")
	at(14_061_500, 14_010_000, true)
	check.Equal(t, f.SecondRow(InRed), "TX 10.00")
}
