package focus

import (
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// Decoded text: two lines of large letters, or a thin one that moves to the left.

// heard is a character from the decoder, and whether it came from our own key.
type heard struct {
	c   byte
	own bool
}

func all(text string, own bool) (out []heard) {
	for _, c := range []byte(text) {
		out = append(out, heard{c, own})
	}
	return out
}

// letter is what is on the screen for one. A prosign has more.
type letter struct {
	c         byte
	own, sign bool
	part      int  // of a prosign
	goesOn    bool // so does the line below it, to the next letter
}

// spelled is all of it as text, for messages.
func spelled(characters []heard) string {
	return string(Map(characters, func(h heard) byte { return h.c }))
}

func lettersOf(h heard) (out []letter) {
	sign, is := Signs[h.c]
	if !is {
		return []letter{{c: h.c, own: h.own}}
	}
	for n, c := range []byte(sign) {
		out = append(out, letter{c, h.own, true, n, n < len(sign)-1})
	}
	return out
}

func textOf(line []letter) string {
	return strings.TrimRight(string(Map(line, func(l letter) byte { return l.c })), " ")
}

// wrapped is what the two lines should say: words go on to the next line as a whole.
func wrapped(characters []heard) (upper, line []letter) {
	const wide = 16
	full := false
	for _, h := range characters {
		if h.c == ' ' {
			full = full || len(line) == wide
			if len(line) == 0 || len(line) == wide || line[len(line)-1].c == ' ' {
				continue
			}
		}
		group := lettersOf(h)
		for len(line)+len(group) > wide {
			start := len(line)
			for !full && start > 0 && line[start-1].c != ' ' {
				start--
			}
			if start == 0 {
				start = len(line)
			}
			upper, line, full = line[:start], slices.Clone(line[start:]), false
		}
		line = append(line, group...)
	}
	return upper, line
}

func dimmed(color int) (out int) {
	for shift := 0; shift < 24; shift += 8 {
		out |= (color >> shift & 255) * 160 / 256 << shift
	}
	return out
}

func inkOf(own bool) int {
	if own {
		return InAmber
	}
	return InGreen
}

// large looks at the two lines.
func large(f *Focus, characters []heard) {
	f.T.Helper()
	lines, cursor := f.Written()
	upper, lower := wrapped(characters)
	for n, want := range [][]letter{upper, lower} {
		check.Equal(f.T, lines[n].Text, textOf(want), "line %d of %q", n, spelled(characters))
		for i := range lines[n].Under {
			if i >= len(want) {
				check.That(f.T, !lines[n].Under[i], "there is a line below nothing")
				continue
			}
			l, ink := want[i], inkOf(want[i].own)
			if n == 0 {
				ink = dimmed(ink)
			}
			check.That(f.T, l.c == ' ' || Same(lines[n].Inks[i], ink), "letter %d of line %d has another color: %q", i, n, spelled(characters))
			check.Equal(f.T, lines[n].Under[i], l.sign, "the line below letter", i)
		}
	}
	if len(lower) == 16 {
		check.Equal(f.T, cursor, -1)
	} else {
		check.Equal(f.T, cursor, len(lower))
	}
}

func TestTheWordsGoOnToTheNextLineAsAWhole(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	for _, c := range [][3]string{{"CQ CQ DE K1ABC K1ABC PSE K ", "CQ CQ DE K1ABC", "K1ABC PSE K"}, {"THE WX HERE", "K1ABC PSE K THE", "WX HERE"},
		{"  ANTIDISESTABLISHMENT", "ANTIDISESTABLISH", "MENT"}} {
		f.Hear(c[0])
		check.Equal(t, f.Words(), [2]string{c[1], c[2]})
	}
	f.Whole()
}

func TestALineThatIsJustFull(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Hear("ABCDEFGH IJKLMNO")
	lines, cursor := f.Written()
	check.That(t, lines[0].Text == "" && lines[1].Text == "ABCDEFGH IJKLMNO" && cursor == -1, "it says %v, and the next letter comes at %d", lines, cursor)
	f.Hear(" ")
	check.Equal(t, f.Words()[1], "ABCDEFGH IJKLMNO")
	f.Hear("P")
	check.Equal(t, f.Words(), [2]string{"ABCDEFGH IJKLMNO", "P"})
	f.Whole()
}

func TestProsignsHaveTheirLettersWithALine(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Hear("TU \x01 73 \x02 ")
	lines, _ := f.Written()
	check.Equal(t, lines[1].Text, "TU SK 73 BK")
	check.Equal(t, Where(lines[1].Under[:], func(on bool) bool { return on }), []int{3, 4, 9, 10})
	line := Where(f.LCD[127][20:148], func(c uint16) bool { return c != 0 })
	var want []int // one line for both letters
	for x := range 128 {
		if x >= 24 && x < 39 || x >= 72 && x < 87 {
			want = append(want, x)
		}
	}
	check.Equal(t, line, want)
	f.Hear("\x06 ")
	check.Equal(t, f.Words(), [2]string{"", "TU SK 73 BK SOS"})
	large(f, all("TU \x01 73 \x02 \x06 ", false))
}

// ---- the same as a thin line ----

const thinLetters = 21

// thinLine is what it says. The letters are numbered from the left.
type thinLine struct {
	text      string
	inks      map[int]uint16
	under, on [thinLetters]bool // the line below a letter, and between it and the next
}

func thin(f *Focus) (out thinLine) {
	f.T.Helper()
	r := emu.Reader{Picture: f.LCD, T: f.T}
	out.inks = map[int]uint16{}
	for i := range thinLetters {
		x := 21 + 6*i
		c := r.Cell(x, 117, emu.Small)
		check.That(f.T, c.Paper == emu.Black, "letter %d is not on black", i)
		out.text += string(rune(c.Letter))
		if c.Letter != ' ' {
			out.inks[i] = c.Ink
		}
		line := f.LCD[125][x : x+6]
		out.under[i], out.on[i] = !slices.Contains(line[:5], emu.Black), line[5] != emu.Black
	}
	return out
}

// small looks at the thin line: the latest letters at the end.
func small(f *Focus, characters []heard) {
	f.T.Helper()
	var want []letter
	for _, h := range characters {
		if h.c != ' ' || len(want) > 0 && want[len(want)-1].c != ' ' {
			want = append(want, lettersOf(h)...)
		}
	}
	want = want[max(0, len(want)-thinLetters):]
	for len(want) > 0 && want[0].part > 0 { // the rest of a prosign that is no longer there as a whole
		want = want[1:]
	}
	want = append(slices.Repeat([]letter{{c: ' '}}, thinLetters-len(want)), want...)
	got := thin(f)
	check.Equal(f.T, got.text, string(Map(want, func(l letter) byte { return l.c })), "%q", spelled(characters))
	for i, l := range want {
		check.That(f.T, got.under[i] == l.sign && got.on[i] == l.goesOn, "the line below letter %d is wrong: %q", i, spelled(characters))
		check.That(f.T, l.c == ' ' || Same(got.inks[i], inkOf(l.own)), "letter %d has another color: %q", i, spelled(characters))
	}
}

func TestTheThinLineMovesToTheLeft(t *testing.T) {
	t.Parallel()
	f, sent := NewFocus(t, FocusView{View: FocusThin}), []heard{} // and the waterfall above it is 20 rows longer than with large text
	f.Frames(80)
	blank := func(left, top, right, end int) {
		t.Helper()
		check.That(t, f.LCD.Blank(left, top, right, end), "there is something from row %d to %d", top, end)
	}
	blank(19, 115, 148, 128)
	check.That(t, isFull(f, bottomThin), "the waterfall ends too early")
	for _, part := range []struct {
		text string
		own  bool
	}{{"CQ POTA DE KF1BER K", true}, {" K4SWL", false}, {" K4SWL UR 599 \x02", true}, {" \x02 TU 579 NC \x02", false}, {" \x03\x01  \x06", false}} {
		for _, h := range all(part.text, part.own) {
			sent = append(sent, h)
			f.HearFast(string([]byte{h.c}), 1, h.own)
			small(f, sent)
		}
	}
	blank(19, 126, 148, 128)
	blank(19, 115, 148, 117)
	blank(19, 115, 21, 126)
	f.Whole()
}

func TestItsColorIsThatOfTheSetting(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{View: FocusThin})
	f.Hear("CQ")
	f.HearOwn("K")
	f.PutByte(ColorsAt, 2<<4) // "Decoder" on White
	f.Frame()
	inks := thin(f).inks
	check.That(t, Same(inks[19], InWhite) && Same(inks[20], InAmber), "the colors are %v", inks)
}

func TestWhateverComes(t *testing.T) {
	t.Parallel()
	// Up to four characters in a frame, received and our own. From an older main unit they are told apart by who sends, and it cannot tell how many there
	// are if they repeat.
	for _, view := range []int{FocusOn, FocusThin} {
		for _, version := range []int{0x1123, 0x200, 0x1122, 0x181} {
			for seed := range 6 {
				check.Each(t, name(view, " ", version, " ", seed), func(t *testing.T) { comes(t, view, version, seed) })
			}
		}
	}
}

func comes(t *testing.T, view, version, seed int) {
	r, f, sent, right := emu.Rand(seed), NewFocus(t, FocusView{View: view}), []heard{}, large
	if view == FocusThin {
		right = small
	}
	f.Version = version
	counts := version == 0x1123 || version == 0x200
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	if counts {
		alphabet = "EEEETTTAN5  \x01\x02\x05"
	}
	for step := range 120 {
		own := r.Float64() < 0.3
		f.TX = own && !counts
		some := []byte{}
		for range r.IntN(5) {
			some = append(some, alphabet[r.IntN(len(alphabet))])
		}
		if !counts && step%7 == 0 {
			some = append(some[:min(1, len(some))], ' ')
		}
		f.HearBeside(string(some), own)
		sent = append(sent, all(string(some), own)...)
		f.Frame()
		if step%5 == 0 {
			right(f, sent)
		}
	}
	right(f, sent)
	f.Whole()
}

func TestTheCountMayBeFromAnotherMoment(t *testing.T) {
	t.Parallel()
	const said = "EEEE TEST ES 5NN 5NN EE TT K " // the frame has the text of one moment and the count of another
	for _, early := range []int{1, 2, -1, -2} {
		f := NewFocus(t, FocusView{})
		f.Hear("CQ ")
		for i, c := range []byte(said) {
			f.HearBeside(string([]byte{c}), false)
			f.Own = 0
			late := max(early, -i)
			if early > 0 {
				late = min(early, len(said)-1-i)
			}
			truth := f.Said
			if i%3 == 1 {
				f.Said += late
			}
			f.Frame()
			f.Said = truth
		}
		f.Frames(2)
		words := f.Words()
		if early == -1 { // nothing is lost, and nothing is there twice
			upper, lower := wrapped(all("CQ "+said, false))
			check.Equal(t, words, [2]string{textOf(upper), textOf(lower)})
		}
		last := strings.Fields(words[1])
		check.Equal(t, last[len(last)-1], "K")
	}
}

func TestTheCountIsAheadAndSoIsWhoseTheyAre(t *testing.T) {
	t.Parallel()
	f, said := NewFocus(t, FocusView{}), slices.Concat(all("CQ", false), all("TU", true), all("EE", false), all("5N", true), all("K ", false), all("EE", true))
	f.Hear(" ")
	line := ""
	for i, h := range said {
		line += string([]byte{h.c})
		f.Line = strings.Repeat(" ", 27-len(line)) + line
		ahead := min(i+1+i%2, len(said))
		f.Said, f.Own = 1+ahead, 0
		for _, h := range said[max(ahead-7, 0):ahead] {
			f.Own = f.Own<<1 | b2i(h.own)
		}
		f.Frame()
		large(f, said[:i+1])
	}
}

func TestACountThatIsNotQuiteRightIsABetterHintThanNone(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{}) // three more of these look like one more
	f.Line, f.Said = strings.Repeat("ET", 14)[:27], 27
	f.Frame()
	words := f.Words()
	check.That(t, words != [2]string{}, "it says nothing")
	f.Line, f.Said = strings.Repeat("TE", 14)[:27], 29
	f.Frame()
	f.Said = 30
	f.Frames(3)
	line := f.Words()[1]
	check.That(t, len(line) == (27+3-1)%16+1 && strings.HasSuffix(line, "TET"), "it says %q", line)
}

func TestAMenuDoesNotLoseIt(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Hear("CQ CQ DE K1ABC K1ABC PSE K")
	f.System(Key(KeyExit))
	f.Frame()
	check.Equal(t, f.Words(), [2]string{"CQ CQ DE K1ABC", "K1ABC PSE K"})
	f.Hear(" EE")
	check.Equal(t, f.Words(), [2]string{"CQ CQ DE K1ABC", "K1ABC PSE K EE"})
	f.Whole()
}

func TestNorWhoseTheLettersAre(t *testing.T) {
	t.Parallel()
	for _, view := range []int{FocusOn, FocusThin} { // the main unit only says so of the last seven
		for _, menus := range []int{1, 3} {
			for _, meanwhile := range []string{"", " TU", " UR 599 NC \x02"} { // what comes while the menu is open
				check.Each(t, name(view, " ", menus, " ", len(meanwhile)), func(t *testing.T) {
					f, sent, right := NewFocus(t, FocusView{View: view}), []heard{}, large
					if view == FocusThin {
						right = small
					}
					f.Write(0x200097F0, slices.Repeat([]byte{0x5A}, 16)) // as after power-on
					for n, text := range []string{"CQ CQ DE K1ABC K", " W1AW", " W1AW UR 599 \x02", " \x02 TU"} {
						f.HearFast(text, 1, n%2 == 0)
						sent = append(sent, all(text, n%2 == 0)...)
					}
					for range menus {
						f.System(Key(KeyExit))
						f.HearBeside(meanwhile, false)
						sent = append(sent, all(meanwhile, false)...)
						f.Frames(2)
						right(f, sent[len(sent)-27:]) // the rest is no longer in a frame
					}
					f.Whole()
				})
			}
		}
	}
}

func TestWhatIsNotTheSameTextIsNotTakenForIt(t *testing.T) {
	t.Parallel()
	// More has come than fits into a frame, and the count goes only up to 31: 32 later it is the same again.
	f := NewFocus(t, FocusView{View: FocusThin})
	f.HearOwn("CQ CQ DE K1ABC K1ABC PSE K")
	f.System(Key(KeyExit))
	f.Line, f.Said, f.Own = "THE QUICK BROWN FOX JUMPS O", f.Said+32, 0
	f.Frames(2)
	small(f, all(f.Line, false))
	f.Hear("ABC")
	f.System(Key(KeyExit))
	f.Said, f.Own = f.Said+25, 0 // and a count that would be right, but only two of the old ones are left
	f.Frames(2)
	for i, ink := range thin(f).inks {
		check.That(t, !Same(ink, InAmber), "letter %d is taken for our own", i)
	}
}

func TestNothingIsDecodedYet(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{})
	f.Write(DecoderText, make([]byte, 28))
	f.PutByte(0x20000334, 1)
	f.Call(drawAll)
	check.Equal(t, f.Words(), [2]string{})
}
