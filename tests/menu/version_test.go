package menu

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The Version line and the page behind it.

func TestTheVersionLineKnowsBothUnitsAtOnce(t *testing.T) {
	// With two numbers there is no V: it would touch the name on the left. And nothing yet from the main unit is short enough for it.
	t.Parallel()
	for main, other := range map[int]string{Version(): "", 0: "/--", 0x181: "/1.81", 0x199: "/1.99", 0x1199: "/1.199", 0x505: "/5.5"} {
		check.Each(t, fmt.Sprintf("%x", main), func(t *testing.T) {
			shown := number
			if main == 0 {
				shown += other
			} else if other != "" {
				shown = VersionName() + other
			}
			check.That(t, len("Version"+shown) <= 18, "%s is too long", shown) // 19 letters fill the line
			d, waited := NewSaved(t), 0
			d.PutHalf(MainNumber, main)
			d.OnDelay = func(int) { waited++ }
			check.Equal(t, Marked(t, d.In("Version", ByKnob(3))[1]), Line("Version", shown))
			check.Equal(t, waited, 0)
			check.Equal(t, TopicsOf(t, d.System(exit, Close)[0]).Version, shown)
		})
	}
}

func TestAPressOpensTheVersionPage(t *testing.T) {
	t.Parallel()
	for n, press := range []Act{pressDial, pressKnob, pressVol} {
		for m, back := range []Act{exit, Close, ok, pressDial} {
			check.Each(t, fmt.Sprint(n, m), func(t *testing.T) {
				d := NewSaved(t)
				d.PutByte(Asked, 1)
				d.Write(BuiltText, []byte("3fa9c1b\x00"))
				seen := d.In("Version", press, back)
				equalPictures(t, seen[0], seen[2])
				check.Equal(t, Marked(t, seen[0]).Name, "Version")
				check.Equal(t, AboutOf(t, seen[1]), About{Head: Refit(VersionName(), "local"), Main: Refit(VersionName(), "3fa9c1b"), Region: "CHN"})
				check.Equal(t, d.Byte(Asked), 0) // so it asks again next time
			})
		}
	}
}

func TestANumberCanHaveThreeDigitsAfterThePoint(t *testing.T) {
	// What the page makes of the frame from the main unit.
	t.Parallel()
	for version, shown := range map[int]string{0x181: "1.81", 0x182: "1.82", 0x199: "1.99", 0x1100: "1.100", 0x1117: "1.117", 0x1999: "1.999", 0x200: "2.0",
		0x201: "2.1", 0x210: "2.10", 0x2100: "2.100", 0: ""} {
		check.Each(t, fmt.Sprintf("%x", version), func(t *testing.T) {
			h := emu.NewHead(t, emu.HeadPatches()...)
			h.Put(FromMain+4, version<<16|0x1234)
			h.PutByte(Asked, 1)
			h.Write(BuiltText, []byte("8e0147c\x00"))
			want := UnitInfo{}
			if version > 0x181 {
				want = Refit(shown, "8e0147c")
			} else if version > 0 {
				want = StockUnit(shown)
			}
			check.Equal(t, AboutOf(t, VersionPage(h)).Main, want)
		})
	}
}

func TestTheVersionPageShowsBothUnits(t *testing.T) {
	t.Parallel()
	ours, link := Refit(VersionName(), "local"), NewLink(t, emu.HeadPatches(), emu.MainPatches())
	check.Equal(t, link.Main.Word(0x2000BCA0), Version())
	check.Equal(t, AboutOf(t, link.Page()), About{Head: ours, Main: ours, Region: "CHN"})
	link = NewLink(t, emu.HeadPatches(), []string{"main"}) // the main unit still has stock: there is nothing to ask for
	check.Equal(t, AboutOf(t, link.Page()), About{Head: ours, Main: StockUnit("1.81"), Region: "CHN"})
}

func TestTheWordIsWrittenAsItsLettersCome(t *testing.T) {
	// The versions are there from the beginning. A cursor is where the next letter will be, and dots where more are likely.
	t.Parallel()
	const word = "8e0147c1d"
	link := NewSlowLink(t, word+", from V1.81")
	page := link.Open()[0]
	check.Equal(t, AboutOf(t, page).Main, Refit(VersionName(), word))
	check.That(t, link.Ms < 2400 && !link.AskedFor(), "it took %d ms", link.Ms)
	const y = MainRow + BuiltRow
	var seen []int
	blinks := map[bool]bool{}
	for _, p := range link.Pictures[:len(link.Pictures)-1] {
		cell := func(i, width int) []uint16 { return p.Colors(WhoseX+6*i, y, WhoseX+6*i+width, y+7) }
		one := func(i, width int, color uint16) bool { return slices.Equal(cell(i, width), []uint16{color}) }
		n := 0
		for !one(n, 5, emu.Black) && !one(n, 5, Gold) && !slices.Contains(cell(n, 5), DarkGray) {
			n++
		}
		r := emu.Reader{Picture: p, T: t}
		check.Equal(t, r.Text(WhoseX, y, n, emu.Small).Text, word[:n])
		check.Equal(t, strings.TrimSpace(r.Text(3, MainRow+9, 5, Digits).Text), VersionName())
		for i := n + 1; i < 5; i++ { // as many dots as "local" has
			check.Equal(t, cell(i, 6), []uint16{emu.Black, DarkGray})
		}
		check.That(t, p.Blank(WhoseX+6*max(n+1, 5), y, emu.WIDTH, y+7), "something is behind the dots")
		blinks[one(n, 5, Gold)] = true
		seen = append(seen, n)
	}
	check.That(t, seen[0] == 0 && slices.Max(seen) == len(word) && len(blinks) == 2, "the letters came like this: %v", seen)
	for i := range seen[1:] {
		check.Between(t, seen[i+1]-seen[i], 0, 1)
	}
	check.That(t, page.Blank(WhoseX+54, y, emu.WIDTH, y+7), "something is behind the word")
}

func TestItAsksForNoMoreThanThatAndOnlyOnce(t *testing.T) {
	t.Parallel()
	link := NewSlowLink(t, "8e0147c1d, from V1.81")
	pages := link.Open(emu.Press(KeyDial), emu.TakePicture, emu.Press(KeyExit))
	check.Equal(t, AboutOf(t, pages[0]), AboutOf(t, pages[1]))
	var asked []int
	for word := range link.Words {
		if word>>28 == 0xB {
			asked = append(asked, word&0xFFFF)
		}
	}
	slices.Sort(asked)
	check.Equal(t, asked, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 29, 30, 31}) // the last three are the day on which it was flashed
	check.That(t, link.Ms < 2400, "it took %d ms", link.Ms)
	check.Equal(t, link.Head.Byte(Asked), 0) // the menu is closed: it asks again next time
}

func TestTheDayOnWhichItWasFlashed(t *testing.T) {
	// Of the head or the main unit: the later one.
	t.Parallel()
	never := [3]int{}
	for n, c := range []struct {
		head, main [3]int
		shown      string
	}{{never, never, ""}, {[3]int{26, 12, 31}, never, "31 Dec 2026"}, {never, [3]int{26, 12, 31}, "31 Dec 2026"}, {[3]int{26, 12, 31}, [3]int{27, 1, 2}, "2 Jan 2027"},
		{[3]int{27, 1, 2}, [3]int{26, 12, 31}, "2 Jan 2027"}, {[3]int{27, 3, 1}, [3]int{27, 2, 28}, "1 Mar 2027"}, {[3]int{27, 2, 28}, [3]int{27, 3, 1}, "1 Mar 2027"},
		{[3]int{27, 5, 8}, [3]int{27, 5, 7}, "8 May 2027"}, {[3]int{27, 5, 7}, [3]int{27, 5, 8}, "8 May 2027"}} {
		check.Each(t, n, func(t *testing.T) {
			link := NewLinkFlashed(t, c.head, c.main)
			seen := link.Open(emu.Press(KeyDial), emu.TakePicture, emu.Press(KeyExit)) // twice: the second time it does not ask again
			for _, p := range seen {
				check.Equal(t, AboutOf(t, p).Flashed, c.shown)
			}
			check.Equal(t, AboutOf(t, seen[0]).Main, Refit(VersionName(), "local"))
			check.That(t, link.Ms < 2400, "it took %d ms", link.Ms)
		})
	}
	for month := range 12 { // and with stock in the main unit it is the head's
		h := emu.NewHead(t, emu.HeadPatches()...)
		h.Put(FromMain+4, 0x181<<16)
		FlashOn(h.Machine, [3]int{50, month + 1, 2*month + 1})
		check.Equal(t, AboutOf(t, VersionPage(h)).Flashed, fmt.Sprintf("%d %s 2050", 2*month+1, "JanFebMarAprMayJunJulAugSepOctNovDec"[3*month:3*month+3]))
	}
}

func TestTheDayComesBeforeTheWord(t *testing.T) {
	// The head's is there at once, and the main unit's before the first letter: nothing changes any more while somebody reads.
	t.Parallel()
	link := NewLinkFlashed(t, [3]int{26, 11, 30}, [3]int{26, 12, 31})
	last := AboutOf(t, link.Open()[0])
	check.Equal(t, last.Flashed, "31 Dec 2026")
	var days []string
	for _, p := range link.Pictures[:len(link.Pictures)-1] {
		day := DayOf(t, p)
		if len(days) == 0 || days[len(days)-1] != day {
			days = append(days, day)
		}
		if day != "31 Dec 2026" {
			check.That(t, p.Blank(WhoseX+6, MainRow+BuiltRow, WhoseX+7, MainRow+BuiltRow+7), "there is a letter before the day")
		}
	}
	check.Equal(t, days, []string{"30 Nov 2026", "31 Dec 2026"})
}

func TestAMainUnitThatDoesNotAnswer(t *testing.T) {
	// Or stops to in the middle of the word: a part of it could be taken for all.
	t.Parallel()
	for _, after := range []int{1, 700, 2050} {
		check.Each(t, after, func(t *testing.T) {
			link := NewSlowLink(t, "local 3fa9c1, from V1.81")
			link.SilentAfter = after
			FlashOn(link.Head.Machine, [3]int{26, 12, 31})
			page := AboutOf(t, link.Open()[0])
			main := page.Main
			check.Equal(t, page.Flashed, "31 Dec 2026") // the head's
			check.That(t, main.Built == "no answer" && main.Ink == emu.Gray, "it says %v", main)
			check.That(t, link.Ms < after+1300 && !link.AskedFor(), "it took %d ms", link.Ms)
			check.Equal(t, link.Head.Byte(Asked), 0)
		})
	}
}

func TestTheRegionIfThereIsOne(t *testing.T) {
	t.Parallel()
	for region, shown := range map[int]string{0: "CHN", 3: "EU", 4: "NA", 5: "OTHER", 6: "", -1: ""} {
		check.Each(t, region, func(t *testing.T) {
			h := emu.NewHead(t, emu.HeadPatches()...)
			h.PutByte(Asked, 1)
			h.Put(RegionAt, region)
			check.Equal(t, AboutOf(t, VersionPage(h)).Region, shown)
		})
	}
}

func TestAKeyEndsTheWaiting(t *testing.T) {
	t.Parallel()
	link := NewSlowLink(t, "8e0147c1d, from V1.81")
	link.LeaveAt = 400
	link.Head.SystemMenu("Version", emu.Press(KeyDial), emu.Press(KeyExit), emu.Press(KeyFunc))
	check.That(t, link.Ms < 700, "it took %d ms", link.Ms)
}

func TestAFrameDiffersFromStocksInTheVersionAndTheSWROnly(t *testing.T) {
	t.Parallel()
	frame := func(patches []string) []int {
		link := NewLink(t, emu.HeadPatches(), patches)
		link.Main.PutFloat(0x2000D690, 0.4, 1.7, 138) // see the tests of the meter
		link.Main.PutFloat(0x2000EFF0, 1.7)
		link.Exchange()
		return emu.AsWords(link.Main.Read(Reply, 0x10))
	}
	ours, stock := frame(emu.MainPatches()), frame([]string{"main"})
	check.That(t, ours[1]>>16 == Version() && stock[1]>>16 == 0x181, "the versions are %x and %x", ours[1]>>16, stock[1]>>16)
	ours[1], stock[1] = ours[1]&0xFFFF, stock[1]&0xFFFF
	check.Equal(t, ours, stock)
}
