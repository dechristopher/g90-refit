package screen

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// What shows that this is not the stock firmware: the words on the start-up screen.

const (
	stockLogo   = 2        // Power On, as it is saved
	logoGold    = 0xF6BA41 // the nearest to #f6bc45 and #909090 that the screen has, as 0xRRGGBB
	logoGray    = 0x949194
	logoWhite   = 0xFFFFFF
	logoWidth   = 110
	logoHeight  = 50
	resetPrompt = 0x0800A6A8
)

func rgbOf(color uint16) int { c := emu.RGB(color); return c[0]<<16 | c[1]<<8 | c[2] }

// started is the head when the stock start-up routine has drawn its screen, or when it has gone on with another part of it.
func started(t testing.TB, callsign string, powerOn int, then [2]int, patches ...string) *emu.Head {
	t.Helper()
	var saved []byte
	if callsign != "" {
		saved = slices.Concat(emu.Words(0xAA, len(callsign)), []byte(callsign), []byte{0})
	}
	return startedWith(t, saved, powerOn, then, patches...)
}

// startedWith is the same with anything where the callsign is.
func startedWith(t testing.TB, saved []byte, powerOn int, then [2]int, patches ...string) *emu.Head {
	t.Helper()
	h := emu.NewHead(t, patches...)
	h.Call(0x08017280) // the graphics library starts afresh, as after power-on
	h.Call(ClearScreen)
	h.Skip(0x0801315C, 0x08006F68, 0x080072D0, 0x080101A8, 0x08010D40, 0x08013130, 0x08013114, 0x0800DF84) // hardware, settings
	h.PutByte(FilterMode, powerOn<<6)
	h.Write(0x2000587C, saved)
	run := func(start, end int) { h.SetReg(emu.SP, h.Stack); h.RunCode(start, end) }
	run(0x0800A494, 0x0800A5E0)
	if then[0] != 0 {
		h.Call(ClearScreen)
		run(then[0], then[1])
	}
	return h
}

// logo is what logo.h has to say, read without the firmware: 0 to 3 for each pixel.
func logo(t testing.TB) (rows [logoHeight][logoWidth]int) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(emu.Project().Root, "patches/boot-head/logo.h"))
	check.That(t, err == nil, "%v", err)
	list := regexp.MustCompile(`(?s)logo\[\] = \{(.*?)\}`).FindSubmatch(text)
	check.That(t, list != nil, "logo.h has no logo")
	x, y := 0, 0
	for _, number := range strings.Split(string(list[1]), ",") {
		if number = strings.TrimSpace(number); number == "" {
			continue
		}
		code, err := strconv.Atoi(number)
		check.That(t, err == nil && y < logoHeight, "%v", err)
		if code == 0 { // the first 83 are those of the row above
			copy(rows[y][:83], rows[y-1][:83])
			x = 83
		} else {
			for range code & 63 {
				rows[y][x] = code >> 6
				x++
			}
		}
		if x == logoWidth {
			x, y = 0, y+1
		}
	}
	check.Equal(t, [2]int{x, y}, [2]int{0, logoHeight})
	return rows
}

func TestTheShapesOfTheLogo(t *testing.T) {
	// It is made of logo.svg. Here is what one can see: round ends that are alike, and straight strokes.
	t.Parallel()
	l := logo(t)
	const g, nine, zero, refit = 0, 29, 58, 89 // where they begin. The digits are 25 wide, REFIT is 21 and goes up
	for y := range l {
		for x := range 25 {
			check.That(t, l[y][zero+x] == l[49-y][zero+x] && l[y][zero+x] == l[y][zero+24-x], "the zero is not even at %d, %d", x, y)
			if y < 10 || y >= 40 {
				check.That(t, l[y][nine+x] == l[y][zero+x] && (y < 10 && x >= 18 || l[y][g+x] == l[y][zero+x]), "the round ends differ at %d, %d", x, y)
			}
		}
		for x := range logoWidth {
			between := x >= 25 && x < nine || x >= nine+25 && x < zero || x >= zero+25 && x < refit
			check.That(t, !between || l[y][x] == 0, "something is between the letters at %d, %d", x, y)
		}
	}
	all := func(value, x0, y0, x1, y1 int) {
		t.Helper()
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				check.Equal(t, l[y][x], value, "%d, %d", x, y)
			}
		}
	}
	all(3, zero, 14, zero+7, 36)
	all(3, zero+11, 16, zero+14, 34)
	all(0, zero+7, 14, zero+11, 36)
	along := func(x0, y0, x1, y1 int) { t.Helper(); all(3, refit+y0, 50-x1, refit+y1, 50-x0) } // as one reads it: 50 wide, 21 high
	for _, x := range []int{0, 13, 24, 35, 44} {                                               // the upright strokes of R, E, F, I and T
		along(x, 0, x+3, 21)
	}
	along(13, 0, 21, 3)
	along(13, 18, 21, 21)
	along(24, 0, 32, 3)
	along(41, 0, 50, 3)
}

// centered are these words on an empty screen, one pixel left of the middle if they cannot be in it, as stock does it.
func centered(t testing.TB, text string, font int, width int) *emu.Picture {
	t.Helper()
	h := emu.NewHead(t, "head")
	*h.LCD = emu.Picture{}
	h.Call(0x080153C4, font)
	h.Call(0x080153E0, 0xFFFFFF)
	for i, c := range []byte(text) {
		h.Call(0x08016F54, int(c), (159-width*len(text))/2+width*i, 0)
	}
	return h.Look()
}

func TestADeletedCallsignIsNotShown(t *testing.T) {
	// Stock leaves the letters there when somebody deletes them, and a page that nobody has written is all ones.
	t.Parallel()
	usual := started(t, "", stockLogo, [2]int{}, emu.HeadPatches()...).Look()
	for name, saved := range map[string][]byte{
		"deleted": slices.Concat(emu.Words(0, 0), []byte("KF1BER"), make([]byte, 14)),
		"never":   slices.Concat(emu.Words(-1, -1), []byte("KF1BER"), make([]byte, 14)),
	} {
		check.Each(t, name, func(t *testing.T) {
			now := startedWith(t, saved, stockLogo, [2]int{}, emu.HeadPatches()...).Look()
			check.That(t, *now == *usual, "the start-up screen is another one")
		})
	}
}

func TestTheWordsBelowTheLogo(t *testing.T) {
	// Neither Xiegu's logo nor XIEGU. G90 is golden, REFIT and the line in the zero are white. Then the callsign, if there is one, and the version.
	t.Parallel()
	for _, callsign := range []string{"", "KF1BER", "NR7Y/P", "KI7QCF/QRP"} {
		check.Each(t, callsign, func(t *testing.T) {
			ours, stock, bitmap := started(t, callsign, stockLogo, [2]int{}, emu.HeadPatches()...), started(t, callsign, 0, [2]int{}, "head"), logo(t)
			top, detail := 28, 93
			if callsign != "" {
				top, detail = 19, 101
			}
			var want [emu.HEIGHT][emu.WIDTH]int
			shades := map[[2]int]int{} // the color of each level, for golden and white
			for y := range bitmap {
				for x, level := range bitmap[y] {
					if level == 0 {
						continue
					}
					color := logoGold
					if x >= 89 || x >= 69 && x < 72 && y >= 16 && y < 34 {
						color = logoWhite
					}
					seen := rgbOf(ours.LCD[top+y][25+x])
					for shift := 0; shift < 24; shift += 8 { // as near as 5 bits come
						check.Near(t, float64(seen>>shift&255), float64(color>>shift&255)*float64(level)/3, 9, "%d, %d", x, y)
					}
					if shade, known := shades[[2]int{color, level}]; known {
						check.Equal(t, seen, shade)
					}
					shades[[2]int{color, level}] = seen
					want[top+y][25+x] = seen
				}
			}
			line := func(p *emu.Picture, y, height, color int) {
				for row := range height {
					for x := range emu.WIDTH {
						if p[row][x] != 0 {
							want[y+row][x] = color
						}
					}
				}
			}
			if callsign != "" {
				line(centered(t, callsign, 0x080210AC, 8), 81, 14, logoGold)
			}
			line(centered(t, "v"+VersionName(), 0x08022E34, 6), detail, 8, logoGray)
			count, first, last := map[int]int{}, -1, 0
			for y := range want {
				for x := range want[y] {
					check.Equal(t, rgbOf(ours.LCD[y][x]), want[y][x], "%d, %d", x, y)
					if count[want[y][x]]++; want[y][x] != 0 {
						if last = y; first < 0 {
							first = y
						}
					}
				}
			}
			check.That(t, count[logoGold] > 1800 && count[logoWhite] > 400 && count[logoGray] > 40, "the colors are %v", count)
			check.That(t, max(first-(127-last), 127-last-first) <= 1, "it is from row %d to %d", first, last) // in the middle
			white := 0                                                                                        // "WorkParam=96 Bytes" and "BandGroup=0 Bytes" are gone
			for _, row := range stock.LCD[:38] {
				white += Count(row[:], func(c uint16) bool { return c == emu.White })
			}
			check.That(t, white > 200 && ours.LCD.Blank(0, 0, emu.WIDTH, 19), "stock's words are still there")
		})
	}
}

func TestTheQuestionOfTheResetLooksAsInStock(t *testing.T) {
	// It is written with the font and the color that the start-up screen leaves.
	t.Parallel()
	question := [2]int{resetPrompt, resetPrompt + 0x1E}
	ours, stock := started(t, "", stockLogo, question, emu.HeadPatches()...), started(t, "", stockLogo, question, "head")
	check.That(t, *ours.LCD == *stock.LCD && slices.Contains(stock.LCD.Colors(0, 0, emu.WIDTH, emu.HEIGHT), emu.White), "the question differs")
}
