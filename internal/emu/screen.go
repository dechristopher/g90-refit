package emu

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

// This reads the menus off the screen, with the firmware's own fonts. A cell that is not a letter in one color on another one is an error.

// Colors of the menus.
const (
	White = 0xFFFF
	Black = 0
	Green = 0x07E0
	Gray  = 0x9492
	Amber = 0x4DDE
	Brown = 0x0397
	Light = 0xCE79
)

// Font is one of the firmware's.
type Font struct{ at, Width, Height int }

// FontAt is one more of them.
func FontAt(at, width, height int) Font { return Font{at, width, height} }

// The two fonts of the menus, and one for what has no room.
var (
	Small = Font{0x08022E34, 6, 8}
	Large = Font{0x080210AC, 8, 14}
	Tiny  = Font{0x08023788, 4, 6} // the smallest
)

const mostPixels = 32 * 64

type shape [mostPixels / 64]uint64

var (
	fonts    = map[Font]map[shape]byte{}
	fontLock sync.Mutex
)

// shapeOf has a bit for each pixel that is of this color.
func (p *Picture) shapeOf(x, y int, f Font, ink uint16) (s shape) {
	for n := range f.Width * f.Height {
		if p[y+n/f.Width][x+n%f.Width] == ink {
			s[n/64] |= 1 << (n % 64)
		}
	}
	return s
}

// letters are those of a font.
func letters(t testing.TB, f Font) map[shape]byte {
	t.Helper()
	fontLock.Lock()
	defer fontLock.Unlock()
	if known := fonts[f]; known != nil {
		return known
	}
	h, known := NewHead(t, "head"), map[shape]byte{}
	h.Call(0x080153C4, f.at)
	h.Call(0x080153E0, 0xFFFFFF)
	h.Call(0x080153DC, 0)
	all := " .0123456789" // that one is for the frequency
	if f.Height < 25 {
		all = ""
		for c := byte(32); c < 127; c++ {
			all += string(rune(c))
		}
	}
	for _, c := range []byte(all) {
		*h.LCD = Picture{}
		h.Call(0x08016F54, int(c), 0, 0)
		if !h.LCD.Blank(0, f.Height, WIDTH, HEIGHT) || !h.LCD.Blank(f.Width, 0, WIDTH, HEIGHT) {
			t.Fatalf("%q is larger than its font", c)
		}
		s := h.LCD.shapeOf(0, 0, f, 0)
		for n := range f.Width * f.Height { // what is not black
			s[n/64] ^= 1 << (n % 64)
		}
		if _, ok := known[s]; !ok {
			known[s] = c
		}
	}
	fonts[f] = known
	return known
}

// All says whether everything from left, top to right, bottom (without these) has this color.
func (p *Picture) All(left, top, right, bottom int, color uint16) bool {
	for _, row := range p[top:bottom] {
		for _, c := range row[left:right] {
			if c != color {
				return false
			}
		}
	}
	return true
}

// Blank says whether it is black.
func (p *Picture) Blank(left, top, right, bottom int) bool {
	return p.All(left, top, right, bottom, Black)
}

// Colors are those in this part, the smallest first.
func (p *Picture) Colors(left, top, right, bottom int) []uint16 {
	var out []uint16
	for _, row := range p[top:bottom] {
		for _, c := range row[left:right] {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Cell is a letter on the screen. Of a space nobody knows the color.
type Cell struct {
	Letter     byte
	Ink, Paper uint16
}

// Reader reads one picture.
type Reader struct {
	*Picture
	T testing.TB
}

// TryCell reads a letter, or says why not.
func (r Reader) TryCell(x, y int, f Font) (Cell, error) {
	known, colors := letters(r.T, f), r.Colors(x, y, x+f.Width, y+f.Height)
	if len(colors) == 1 {
		return Cell{' ', 0, colors[0]}, nil
	}
	var found []Cell
	if len(colors) == 2 {
		for n, ink := range colors {
			if letter, ok := known[r.shapeOf(x, y, f, ink)]; ok {
				found = append(found, Cell{letter, ink, colors[1-n]})
			}
		}
	}
	if len(found) != 1 {
		return Cell{}, fmt.Errorf("no letter at %d, %d: colors %x", x, y, colors)
	}
	return found[0], nil
}

// Cell reads a letter.
func (r Reader) Cell(x, y int, f Font) Cell {
	r.T.Helper()
	c, err := r.TryCell(x, y, f)
	if err != nil {
		r.T.Fatal(err)
	}
	return c
}

// Text is a line of cells.
type Text struct {
	Text   string
	Inks   []uint16 // the colors of its letters
	Papers []uint16 // the color around each
}

func textOf(cells []Cell) Text {
	var out Text
	for _, c := range cells {
		out.Text += string(rune(c.Letter))
		if c.Letter != ' ' && !slices.Contains(out.Inks, c.Ink) {
			out.Inks = append(out.Inks, c.Ink)
		}
		out.Papers = append(out.Papers, c.Paper)
	}
	return out
}

// Ink is the one color of the letters.
func (t Text) Ink() (uint16, bool) {
	if len(t.Inks) != 1 {
		return 0, false
	}
	return t.Inks[0], true
}

// On says whether all of it is on paper of this color, and written in this one.
func (t Text) On(paper, ink uint16) bool {
	return slices.Equal(t.Inks, []uint16{ink}) && t.OnPaper(paper)
}

// OnPaper says whether all of it is on paper of this color.
func (t Text) OnPaper(paper uint16) bool {
	return !slices.ContainsFunc(t.Papers, func(c uint16) bool { return c != paper })
}

// TryText reads so many letters, or says why not.
func (r Reader) TryText(x, y, count int, f Font) (Text, error) {
	cells := make([]Cell, count)
	for i := range cells {
		var err error
		if cells[i], err = r.TryCell(x+f.Width*i, y, f); err != nil {
			return Text{}, err
		}
	}
	return textOf(cells), nil
}

// Text reads so many letters.
func (r Reader) Text(x, y, count int, f Font) Text {
	r.T.Helper()
	text, err := r.TryText(x, y, count, f)
	if err != nil {
		r.T.Fatal(err)
	}
	return text
}

// TryTall reads small letters that are twice as high: 14 rows, without the last row of the small ones, where commas end.
func (r Reader) TryTall(x, y, count int) (Text, error) {
	flat, end := *r.Picture, x+Small.Width*count
	for row := range Small.Height - 1 {
		line := r.Picture[y+2*row][x:end]
		if !slices.Equal(line, r.Picture[y+2*row+1][x:end]) {
			return Text{}, fmt.Errorf("row %d is not twice as high", row)
		}
		copy(flat[y+row][x:end], line)
	}
	clear(flat[y+Small.Height-1][x:end])
	return Reader{&flat, r.T}.TryText(x, y, count, Small)
}

// Title is the name of a small window, on black: it ends at end, and nothing else is in its 8 rows. One of nine letters has a narrow space.
func (r Reader) Title(left, end, y int) (Text, bool) {
	r.T.Helper()
	bare := func(t Text) bool { return strings.TrimSpace(t.Text) == t.Text && len(t.Inks) == 1 && t.OnPaper(Black) }
	for n := 1; n <= min(8, (end-left)/6); n++ {
		if text, err := r.TryText(end-6*n, y, n, Small); err == nil && bare(text) && r.Blank(left, y, end-6*n, y+8) {
			return text, true
		}
	}
	for n := 1; n < 8; n++ { // letters behind the space
		second, x := end-6*n, end-50
		one, err := r.TryText(x, y, 8-n, Small)
		two, err2 := r.TryText(second, y, n, Small)
		if err == nil && err2 == nil && bare(one) && bare(two) && slices.Equal(one.Inks, two.Inks) && r.Blank(left, y, x, y+8) && r.Blank(second-2, y, second, y+8) {
			one.Text += " " + two.Text
			return one, true
		}
	}
	return Text{}, false
}

// Value is what such a window says, in 14 rows: a number in large letters with its unit small behind it, or words that are as large as they fit.
func (r Reader) Value(left, end, y int) (Text, string, bool) {
	r.T.Helper()
	bare := func(t Text) bool { return strings.TrimSpace(t.Text) == t.Text && len(t.Inks) == 1 && t.OnPaper(Black) }
	for m := range 5 {
		for n := 1; n < 7; n++ {
			for gap := range min(m, 1) + 1 {
				unitAt := end - 6*m
				x := unitAt - gap - 8*n
				if x < left || !r.Blank(left, y, x, y+14) || m > 0 && !(r.Blank(unitAt, y, end, y+5) && r.Blank(unitAt, y+13, end, y+14)) {
					continue
				}
				number, err := r.TryText(x, y, n, Large)
				unit, err2 := r.TryText(unitAt, y+5, m, Small)
				if err != nil || err2 != nil || !bare(number) || m > 0 && (!bare(unit) || !slices.Equal(unit.Inks, number.Inks)) {
					continue
				}
				if last := number.Text[n-1]; m == 0 || last >= '0' && last <= '9' {
					number.Text += unit.Text
					return number, "large", true
				}
			}
		}
	}
	for n := 1; n <= (end-left)/6; n++ {
		if text, err := r.TryTall(end-6*n, y, n); err == nil && bare(text) && r.Blank(left, y, end-6*n, y+14) {
			return text, "tall", true
		}
	}
	for n := 1; n <= (end-left)/4; n++ {
		x := end - 4*n
		if text, err := r.TryText(x, y, n, Tiny); err == nil && bare(text) && r.Blank(left, y, x, y+14) && r.Blank(left, y+6, end, y+14) {
			return text, "tiny", true
		}
	}
	return Text{}, "", false
}

func (r Reader) must(ok bool, format string, args ...any) {
	if !ok {
		r.T.Helper()
		r.T.Fatalf("on the screen: "+format, args...)
	}
}

// Keys has what the four keys below the screen do: "PREV PIN EXIT NEXT". "-" is one that does nothing.
func (r Reader) Keys() string {
	r.T.Helper()
	r.must(r.Blank(0, 126, WIDTH, HEIGHT) && r.Blank(0, 112, 2, HEIGHT) && r.Blank(158, 112, WIDTH, HEIGHT), "something is around the keys")
	names := []string{r.Text(2, 112, 4, Large).Text, r.key(60), r.key(102), r.Text(126, 112, 4, Large).Text}
	for n, name := range names {
		if names[n] = strings.TrimSpace(name); names[n] == "" {
			names[n] = "-"
		}
	}
	return strings.Join(names, " ")
}

// key is a word of up to 5 letters around this column.
func (r Reader) key(middle int) (best string) {
	for n := 1; n < 6; n++ {
		x, end := middle-4*n, middle+4*n
		word, err := r.TryText(x, 112, n, Large)
		if err == nil && !strings.Contains(word.Text, " ") && r.Blank(x-2, 112, x, 126) && r.Blank(end, 112, end+2, 126) && n > len(best) {
			best = word.Text
		}
	}
	return best
}

// HelpLine is one of the text below the settings.
type HelpLine struct {
	Text string
	Ink  uint16
}

// Help reads that text. It has rules: gray from the top on, green right below it, and amber only at the bottom.
func (r Reader) Help(rows int) (lines []HelpLine) {
	r.T.Helper()
	inks, above := []uint16{Light, Green, Amber}, 0
	r.must(r.Blank(0, 83, WIDTH, 84) && r.Blank(0, 84, 2, 112) && r.Blank(158, 84, WIDTH, 112), "something is around the help")
	for y := 84; y < 84+9*rows; y += 9 {
		text := r.Text(2, y, 26, Small)
		r.must(text.OnPaper(Black) && len(text.Inks) < 2 && r.Blank(0, y+8, WIDTH, y+9), "the help has two colors: %v", text)
		ink, words := text.Ink()
		if !words {
			continue
		}
		line, n, at := HelpLine{strings.TrimRight(text.Text, " "), ink}, (y-84)/9, slices.Index(inks, ink)
		r.must(at >= above && (n > 0 || at == 0), "the colors of the help are in another order: %v, then %v", lines, line)
		r.must((at == 2) == (n == 2 && at == 2) && (at == 2 || n == len(lines)), "%v is on line %d of the help", line, n+1)
		lines, above = append(lines, line), at
	}
	r.must(rows < 3 || r.Blank(0, 111, WIDTH, 112), "something is below the help")
	return lines
}

// Overview is the page of all topics.
type Overview struct {
	Names   []string
	At      string
	Version string
	Help    []HelpLine
	Keys    string
}

// Topics reads it.
func (r Reader) Topics() Overview {
	r.T.Helper()
	title := r.Text(2, 1, 4, Small)
	r.must(title.Text == "Menu" && slices.Equal(title.Inks, []uint16{White}), "the title is %v", title)
	r.must(r.All(0, 11, WIDTH, 12, Gray) && r.Blank(0, 82, WIDTH, 83) && r.Blank(78, 12, 82, 82), "the lines around the topics are not there")
	var out Overview
	for n := range 10 {
		x, y := n/5*82, 12+n%5*14
		name := r.Text(x+4, y, 9, Large)
		paper := name.Papers[0]
		r.must(name.OnPaper(paper) && r.All(x, y, x+4, y+14, paper) && r.All(x+76, y, x+78, y+14, paper), "topic %d has two backgrounds", n)
		out.Names = append(out.Names, strings.TrimSpace(name.Text))
		if paper == White {
			r.must(out.At == "" && name.On(White, Black), "topic %d is marked, too", n)
			out.At = out.Names[n]
		} else {
			r.must(name.On(Black, White), "topic %d has other colors", n)
		}
	}
	r.must(out.At != "", "no topic is marked")
	out.Version = strings.TrimSpace(r.Text(80, 1, 13, Small).Text)
	out.Help, out.Keys = r.Help(3), r.Keys()
	return out
}

// find has the first and the last place where f is true, and how many there are.
func find(n int, f func(int) bool) (first, last, count int) {
	first = -1
	for i := range n {
		if f(i) {
			if first < 0 {
				first = i
			}
			last, count = i, count+1
		}
	}
	return first, last, count
}

// Header is the topic of a page. It also looks at those of PREV and NEXT.
func (r Reader) Header() string {
	r.T.Helper()
	left, right, _ := find(WIDTH, func(x int) bool { return r.Picture[0][x] == White })
	right++
	here := r.Text(left+4, 1, (right-left-8)/6, Small)
	at := slices.IndexFunc(Topics, func(t Topic) bool { return t.Name == here.Text })
	r.must(at >= 0 && here.On(White, Black) && r.All(left, 0, right, 1, White) && r.All(0, 11, WIDTH, 12, Gray), "the header is %v", here)
	before, after := Topics[(at+len(Topics)-1)%len(Topics)].Name, Topics[(at+1)%len(Topics)].Name
	end, start := 2+6*len(before), 158-6*len(after)
	for name, x := range map[string]int{before: 2, after: start} {
		shown := r.Text(x, 1, len(name), Small)
		r.must(shown.Text == name && shown.On(Black, Gray), "beside the header is %v", shown)
	}
	r.must(end+3 < left && right+3 < start, "the headers are too close")
	r.must(r.Blank(end, 0, left, 11) && r.Blank(right, 0, start, 11), "something is between the headers")
	return here.Text
}

var star = [5]string{"00100", "00100", "11111", "01110", "01010"}

// names are those of all lines, the longest first.
var names = sync.OnceValue(func() (out []string) {
	for _, topic := range Topics {
		out = append(out, topic.Lines...)
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
})

// nameIn: the value has a grid of its own, so the letters are only there up to the end of the name.
func (r Reader) nameIn(y int) string {
	shown := ""
	for len(shown) < 18 {
		c, err := r.TryCell(3+8*len(shown), y, Large)
		if err != nil {
			break
		}
		shown += string(rune(c.Letter))
	}
	for _, name := range names() {
		x := 3 + 8*len(name)
		if strings.HasPrefix(shown+" ", name) && r.All(x, y, x+1, y+14, r.Picture[y][0]) {
			return name
		}
	}
	r.must(false, "there is no line %q", shown)
	return ""
}

// Line of a page: its name and its value.
type Line struct{ Name, Value string }

// Page is a topic.
type Page struct {
	Tab     string
	Lines   []Line // as far as they are on the screen
	At      int    // the marked one, or -1
	Digit   int    // which letter of its value is the other way round, or -1. It can be before the value
	Keys    string
	Help    []HelpLine
	Bar     [2]int // the white part of the scroll bar, or two zeros
	Pinned  []string
	Editing bool // the bar is only on the value
}

// Page reads it. Everything on it has to be in its place, with nothing at the edges but the bars.
func (r Reader) Page() Page {
	r.T.Helper()
	page := Page{Tab: r.Header(), At: -1, Digit: -1}
	for y := 12; y < 82; y += 14 {
		if r.Blank(0, y, 156, y+14) {
			top := y
			if len(page.Lines) == 0 {
				top = 54
				r.must(r.Blank(0, 12, 158, 40) && page.Tab == "Favorites", "the page is empty")
				none := r.Text(8, 40, 18, Large)
				r.must(none.Text == "Nothing pinned yet" && none.On(Black, Gray), "it says %v", none)
			}
			r.must(r.Blank(0, top, 158, 82), "something is below the last line")
			break
		}
		r.line(&page, y)
	}
	if !r.Blank(158, 12, WIDTH, 82) {
		first, last, count := find(70, func(n int) bool { return r.Picture[12+n][159] == White })
		page.Bar = [2]int{first, last + 1}
		r.must(count == last+1-first && len(page.Lines) == 5 && len(r.Colors(158, 12, WIDTH, 82)) == 2, "the scroll bar has a gap")
		for _, row := range r.Picture[12:82] {
			r.must(row[158] == row[159], "the scroll bar is not straight")
		}
	}
	rows := 3
	if page.At >= 0 && slices.Contains([]string{"Palette", "Contrast", "Text Color"}, page.Lines[page.At].Name) { // they have a sample
		rows = 1
	}
	page.Keys, page.Help = r.Keys(), r.Help(rows)
	return page
}

func (r Reader) line(page *Page, y int) {
	r.T.Helper()
	own := *r.Picture // what is found gets painted over
	r.Picture = &own
	paper, there := own[y][0], own[y][155] // around the name, and around the value
	r.must(r.All(0, y, 3, y+14, paper) && r.All(154, y, 156, y+14, there) && r.Blank(156, y, 158, y+14), "the edges of the line at %d are not free", y)
	r.must(there == paper || paper == Black && there == Green, "the line at %d has the colors %x and %x", y, paper, there)
	name := r.nameIn(y)
	tab := page.Tab == "Favorites"
	for _, topic := range Topics {
		tab = tab || topic.Name == page.Tab && slices.Contains(topic.Lines, name)
	}
	r.must(tab, "%s is not in %s", name, page.Tab)
	end := 3 + 8*len(name)
	ink := r.Text(3, y, len(name), Large).Inks
	gold := uint16(Amber)
	if paper == White {
		gold = Brown
	}
	if slices.Contains(r.Colors(end+1, y+4, end+6, y+9), gold) {
		for n, row := range star {
			for x, c := range row {
				at := &own[y+4+n][end+1+x]
				r.must((*at != paper) == (c == '1'), "the star of %s has another shape", name)
				*at = paper
			}
		}
		page.Pinned = append(page.Pinned, name)
	}
	start := -1
	if there == Green { // the bar begins one pixel before the value
		first, _, _ := find(156, func(x int) bool { return own[y][x] == Green })
		start = first + 1
		r.must(page.At < 0 && !page.Editing && slices.Equal(ink, []uint16{White}), "%s is edited, too", name)
		r.must(r.All(first, y, start, y+14, Green) && start > end+1 && (154-start)%8 == 0, "the bar of %s begins at %d", name, first)
		page.Editing = true
		for n := range 14 {
			own[y+n][first] = Black
		}
	}
	count := (154 - end) / 8
	cells := make([]Cell, count)
	for i := range cells {
		cells[i] = r.Cell(154-8*(count-i), y, Large)
	}
	r.must(r.All(end, y, 154-8*count, y+14, paper), "something is behind %s", name)
	value := strings.TrimSpace(textOf(cells).Text)
	if start >= 0 {
		before := cells[:count-len(value)]
		r.must(len(value) == (154-start)/8 && textOf(before).OnPaper(Black), "the bar of %s is not as long as %q", name, value)
		cells = cells[count-len(value):]
	}
	var inks []uint16
	for _, c := range cells {
		if c.Letter != ' ' && c.Paper == there && !slices.Contains(inks, c.Ink) {
			inks = append(inks, c.Ink)
		}
	}
	if there != Black {
		r.must(page.At < 0 && (page.Editing || slices.Equal(ink, []uint16{Black})), "%s is marked, too", name)
		r.must(len(inks) == 0 || slices.Equal(inks, []uint16{Black}), "the value of %s has the colors %x", name, inks)
		page.At = len(page.Lines)
		first, _, marked := find(len(cells), func(i int) bool { return cells[i].Paper != there })
		if r.must(marked < 2, "%d digits of %s are marked", marked, name); marked == 1 {
			page.Digit = first - len(cells) + len(value)
			r.must(cells[first].Ink == there && cells[first].Paper == Black, "the digit of %s has other colors", name)
		}
	} else {
		r.must(paper == Black && slices.Equal(ink, []uint16{White}) && slices.Equal(inks, []uint16{valueInk(value)}), "%s has other colors", name)
	}
	page.Lines = append(page.Lines, Line{name, value})
}

var (
	// largeLists have so many choices in the large font
	largeLists = map[string]int{"Filter Mode": 3, "Digital NR": 4, "Sidetone": 3, "License": 5, "Fast Dial": 4, "Contrast": 3, "VFO Scroll": 4,
		"Separate VFOs": 3, "Mic Up/Dn": 3, "Mic F1": 5, "Mic F2": 5, "Battery": 4, "Power On": 5, "Power Off": 3, "Power Beep": 3, "AGC": 4,
		"PRE/ATT": 3, "Key Type": 3, "Side Jack": 3}
	silent = []string{"License", "Contrast"} // there is no room for the help
)

// valueInk is the color of a value on a line that is not marked: gray if there is nothing on.
func valueInk(value string) uint16 {
	if slices.Contains([]string{"Off", "Not set", "---"}, value) {
		return Gray
	}
	return Green
}

// List is one of choices.
type List struct {
	Title string
	Names [][]string // columns
	Was   string     // the green one, or nothing
	At    string     // the marked one, or nothing
	Keys  string
	Bar   [2]int // the part of the line below the title that is white, if it is a scroll bar
}

// Choices reads it.
func (r Reader) Choices() List {
	r.T.Helper()
	head := r.Text(3, 0, 19, Large)
	r.must(head.On(Black, White) && r.Blank(0, 0, 3, 14), "the title is %v", head)
	list := List{Title: strings.TrimSpace(head.Text)}
	first, last, count := find(WIDTH, func(x int) bool { return r.Picture[16][x] == White })
	for x, c := range r.Picture[15] {
		r.must((c == White) == (r.Picture[16][x] == White) && (c == White || c == Black), "the line below the title has two parts")
	}
	if colors := len(r.Colors(0, 16, WIDTH, 17)); count > 0 {
		list.Bar = [2]int{first, last + 1}
		r.must(count == last+1-first && colors == 2, "the scroll bar has a gap")
	} else {
		r.must(r.All(0, 16, WIDTH, 17, Gray), "the line below the title is missing")
	}
	type column struct{ left, right, x, most int } // where the text starts, and room for so many letters
	rows, columns := largeLists[list.Title], []column{{0, 160, 8, 18}}
	pitch, height, down, font := 15, 14, 0, Large
	if rows == 0 {
		rows, columns = 7, []column{{0, 81, 2, 13}, {82, 160, 86, 12}}
		if n, sample := map[string]int{"Palette": 5, "Text Color": 4}[list.Title]; sample {
			rows = n
		}
		pitch, height, down, font = 13, 12, 2, Small
	} else if !slices.Contains(silent, list.Title) { // what the marked one does is below
		end := 102
		if rows < 5 {
			end = 84
		}
		r.must(r.Blank(0, 20+rows*pitch, WIDTH, end) && !r.Blank(0, end, WIDTH, end+8) && r.Blank(0, 110, WIDTH, 112), "the help is not in its place")
		if text := r.Text(2, 102, 26, Small); rows < 5 {
			r.Help(3)
		} else {
			r.must(text.On(Black, Green), "the words about the choice are %v", text)
		}
	}
	bottom := 20 + rows*pitch
	for _, c := range columns {
		var names []string
		for y := 20; y < bottom; y += pitch {
			r.must(r.Blank(c.left, y+height, c.right, y+pitch), "something is between the lines")
			if r.Blank(c.left, y, c.right, y+height) {
				r.must(r.Blank(c.left, y, c.right, bottom), "something is below the last line")
				break
			}
			if c.x == 86 && !r.All(82, y, 86, y+height, r.Picture[y][159]) { // 13 letters need all of it
				c.x, c.most = 82, 13
			}
			text := r.Text(c.x, y+down, c.most, font)
			name, paper := strings.TrimSpace(text.Text), text.Papers[0]
			ink, one := text.Ink()
			r.must(one && text.OnPaper(paper), "%s has the colors %x on %x", name, text.Inks, text.Papers)
			right, low := c.x+font.Width*c.most, y+down+font.Height
			r.must(r.All(c.left, y, c.right, y+down, paper) && r.All(c.left, low, c.right, y+height, paper) && r.All(c.left, y, c.x, y+height, paper) &&
				r.All(right, y, c.right, y+height, paper), "something is around %s", name)
			if paper != Black {
				r.must(list.At == "" && ink == Black && (paper == White || paper == Green), "%s is marked, too", name)
				list.At = name
			}
			if ink == Green || paper == Green {
				r.must(list.Was == "", "%s is green, too", name)
				list.Was = name
			}
			names = append(names, name)
		}
		list.Names = append(list.Names, names)
	}
	list.Keys = r.Keys()
	return list
}
