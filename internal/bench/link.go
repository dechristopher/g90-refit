package bench

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The Version page of the system menu, and what the two units tell each other for it.

const (
	Reply    = 0x2000D7F0 // the first 16 bytes of the frame that the main unit answers with
	FromMain = 0x20005678 // where the head has them

	FrameIsHere = 0x20000334 // of the head: 1 = a new one has come

	Asked     = 0x200080E4 // not 0: the head knows what the main unit was built from, or that it does not say
	BuiltText = 0x20008108 // and this is it
	BuiltFrom = 0x2000BC80 // the main unit's own text
	RegionAt  = 0x20007FDC
	numberAt  = 0x2000BCA0 // the main unit's number
	request   = Settings + 0x48
)

// Link is both units, as far as the Version page needs them: the main unit's start-up, its frame, and its answers to the head.
type Link struct {
	Head *emu.Head
	Main *emu.Machine
}

// NewLink has units with these patches.
func NewLink(t testing.TB, head, main []string) *Link {
	t.Helper()
	l := &Link{emu.NewHead(t, head...), emu.New(t, main...)}
	l.Main.Returns(0, 0x08012504)
	l.start()
	l.Head.OnDelay = func(int) { l.Exchange() }
	l.Head.Put(0x2000813C, 0)
	return l
}

// start is the part of the main unit's start-up that makes the text and the number for the serial port.
func (l *Link) start() {
	l.Main.SetReg(emu.R4, 0x08017C58)
	l.Main.SetReg(emu.SP, l.Main.Stack)
	l.Main.RunCode(0x0800B46C, 0x0800B492)
}

// FlashOn has a unit flashed on this day: year since 2000, month, day. All 0: nobody knows when.
func FlashOn(m *emu.Machine, day [3]int) {
	m.T.Helper()
	const from, size = 0x08004000, 0x3C000
	image := m.Read(from, size)
	for n, mark := range []string{"flashed (year) ", "flashed (month)", "flashed (day)  "} {
		at := bytes.Index(image, []byte(mark))
		check.That(m.T, at > 0 && at%16 == 1, "there is no place for the day: %d", at)
		m.Write(from+at-1, []byte{byte(day[n])})
	}
}

// Exchange is a frame from each to the other.
func (l *Link) Exchange() { l.toMain(); l.toHead() }

func (l *Link) toMain() {
	l.Main.Write(Frame, l.Head.Read(Settings, 0x60))
	l.Main.Call(0x0800B3A4)
}

func (l *Link) toHead() {
	l.Main.Call(0x0800E65C)
	l.Head.Write(FromMain, l.Main.Read(Reply, 0x10))
	l.Head.PutByte(0x20000334, 1)
}

// Page is the Version page.
func (l *Link) Page() *emu.Picture {
	l.Head.T.Helper()
	l.Exchange()
	return VersionPage(l.Head)
}

// VersionPage opens it.
func VersionPage(h *emu.Head) *emu.Picture {
	h.T.Helper()
	return h.SystemMenu("Version", emu.Press(KeyDial), emu.TakePicture, emu.Press(KeyExit), emu.Press(KeyFunc))[0]
}

// SlowLink has the time that the link needs: the head's settings come every 28 ms, the main unit's frame every 85.
type SlowLink struct {
	*Link
	Ms          int
	Pictures    []*emu.Picture // one every 10 ms
	Words       map[int]bool   // what the head has asked for
	SilentAfter int            // ms, or 0
	LeaveAt     int            // when somebody presses EXIT, or 0
}

// NewSlowLink has a main unit that was built from this.
func NewSlowLink(t testing.TB, built string) *SlowLink {
	t.Helper()
	l := &SlowLink{Link: NewLink(t, emu.HeadPatches(), emu.MainPatches()), Words: map[int]bool{}}
	l.Exchange()
	l.Main.Write(BuiltFrom, append([]byte(built), 0))
	l.Head.OnDelay = l.wait
	return l
}

// NewLinkFlashed has units that were flashed on these days.
func NewLinkFlashed(t testing.TB, head, main [3]int) *SlowLink {
	t.Helper()
	l := NewSlowLink(t, "")
	FlashOn(l.Head.Machine, head)
	FlashOn(l.Main, main)
	l.start()
	return l
}

func (l *SlowLink) wait(ms int) {
	for range ms {
		l.Ms++
		l.Head.Put(0x200055D4, 2*l.Ms)
		l.Words[l.Head.Uint(request)] = true
		if l.Ms%28 == 0 {
			l.toMain()
		}
		if l.Ms%85 == 0 && (l.SilentAfter == 0 || l.Ms < l.SilentAfter) {
			l.Main.Call(0x0800E65C)
			l.Head.Write(FromMain, l.Main.Read(Reply, 0x10))
		}
		if l.Ms%10 == 0 {
			l.Pictures = append(l.Pictures, l.Head.Look())
		}
		if l.Ms == l.LeaveAt {
			l.Head.Put(emu.Keys, KeyExit)
		}
		check.That(l.Head.T, l.Ms < 20000, "it does not end")
	}
}

// Open opens the page and does this there.
func (l *SlowLink) Open(acts ...emu.Act) []*emu.Picture {
	l.Head.T.Helper()
	all := slices.Concat([]emu.Act{emu.Press(KeyDial), emu.TakePicture, emu.Press(KeyExit)}, acts, []emu.Act{emu.Press(KeyFunc)})
	return l.Head.SystemMenu("Version", all...)
}

// AskedFor says whether the head still asks for something.
func (l *Link) AskedFor() bool { return l.Head.Word(request) != 0 }

// Where the Version page has its parts.
const (
	Gold     = 0x45DE // in the bits of the screen
	DarkGray = 0x528A
	WhoseX   = 52
	FlashedX = 63
	DayX     = 97
	HeadRow  = 20
	MainRow  = 59
	BuiltRow = 23 // below its unit
)

// Digits is the font of the version numbers.
var Digits = emu.FontAt(0x080219DC, 8, 25)

// UnitInfo is what the Version page says about a unit. No Number: nothing at all.
type UnitInfo struct {
	Number, Whose, Built string
	Ink                  uint16 // of Built
}

// Refit is a unit with our firmware.
func Refit(number, built string) UnitInfo { return UnitInfo{number, "g90-refit", built, Gold} }

// StockUnit is one with stock's.
func StockUnit(number string) UnitInfo { return UnitInfo{Number: number, Whose: "stock"} }

// About is the page.
type About struct {
	Flashed    string // as 31 Dec 2026, or nothing
	Head, Main UnitInfo
	Region     string
}

// DayOf is the day of the last flash in the header.
func DayOf(t testing.TB, p *emu.Picture) string {
	t.Helper()
	r, words := emu.Reader{Picture: p, T: t}, []string{}
	for _, part := range [][2]int{{DayX, 2}, {DayX + 15, 3}, {DayX + 36, 4}} {
		text := r.Text(part[0], 6, part[1], emu.Small)
		check.That(t, slices.Equal(text.Inks, []uint16{Gold}) && p.Blank(part[0]-3, 6, part[0], 14), "the day is %v", text)
		words = append(words, strings.TrimSpace(text.Text))
	}
	return strings.Join(words, " ")
}

// AboutOf reads it. All else has to be as it always is.
func AboutOf(t testing.TB, p *emu.Picture) (a About) {
	t.Helper()
	r := emu.Reader{Picture: p, T: t}
	title := r.Text(3, 0, 7, emu.Large)
	check.That(t, title.Text == "Version" && slices.Equal(title.Inks, []uint16{emu.White}), "the title is %v", title)
	check.That(t, p.Blank(0, 14, emu.WIDTH, 16) && p.All(0, 16, emu.WIDTH, 17, p[16][0]), "the line below the title is not there")
	check.That(t, p.Blank(60, 0, FlashedX, 16) && p.Blank(FlashedX, 0, emu.WIDTH, 6) && p.Blank(157, 0, emu.WIDTH, 16), "something is around the day")
	if !p.Blank(FlashedX, 6, 157, 14) {
		word := r.Text(FlashedX, 8, 7, emu.Tiny)
		check.That(t, word.Text == "FLASHED" && slices.Equal(word.Inks, []uint16{emu.Gray}), "before the day it says %v", word)
		a.Flashed = DayOf(t, p)
	}
	if !p.Blank(157-60, 100, 157, 108) {
		words := strings.Fields(r.Text(79, 100, 13, emu.Small).Text)
		check.Equal(t, words[:len(words)-1], []string{"region"})
		a.Region = words[len(words)-1]
	}
	for _, unit := range []struct {
		name string
		y    int
		info *UnitInfo
	}{{"Head", HeadRow, &a.Head}, {"Main", MainRow, &a.Main}} {
		y := unit.y
		check.Equal(t, r.Text(3, y, 9, emu.Small).Text, unit.name+" unit")
		if p.Blank(0, y+9, emu.WIDTH, y+34) {
			continue
		}
		number, built := r.Text(3, y+9, 6, Digits), r.Text(WhoseX, y+BuiltRow, 17, emu.Small)
		check.That(t, slices.Equal(number.Inks, []uint16{Gold}) && p.Blank(43, y+9, WhoseX, y+34), "the number is %v", number)
		ink, _ := built.Ink()
		*unit.info = UnitInfo{strings.TrimSpace(number.Text), strings.TrimSpace(r.Text(WhoseX, y+12, 9, emu.Small).Text), strings.TrimSpace(built.Text), ink}
	}
	check.Equal(t, r.Text(3, 100, 10, emu.Small).Text, "from V1.81")
	check.Equal(t, r.Text(86, 112, 4, emu.Large).Text, "EXIT")
	check.That(t, p.Blank(0, 108, emu.WIDTH, 112) && p.Blank(0, 112, 86, emu.HEIGHT), "something is around EXIT")
	check.That(t, p.Blank(0, 17, 3, 112) && p.Blank(157, 17, emu.WIDTH, 112), "something is at the edges")
	return a
}
