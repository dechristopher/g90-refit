package firmware

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
)

// What the build tool makes of patches: small ones, made up for this, next to stock's real image.

const (
	delayMs = 0x0800A464 // a function of stock's
	words   = 0x08020204 // and a table with the keys
)

var here = sync.OnceValue(func() Project { p, err := Find("."); must(err); return p })

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func stockOf(unit Unit) func() StockFile {
	return sync.OnceValue(func() StockFile {
		patches, err := here().Patches(unit)
		must(err)
		file, err := here().Stock(patches[:1])
		must(err)
		return file
	})
}

var stocks = map[Unit]func() StockFile{Head: stockOf(Head), Main: stockOf(Main)}

func stock(unit Unit) []byte { return stocks[unit]().Image }

// workshop makes patches in a folder of its own.
type workshop struct {
	t    *testing.T
	unit Unit
	dir  string
	made int
}

func newWorkshop(t *testing.T) *workshop {
	t.Helper()
	check.NeedsStock(t)
	t.Parallel()
	return &workshop{t: t, unit: Head, dir: t.TempDir()}
}

// patch makes one out of C code and sites, which are lines of patch.toml.
func (w *workshop) patch(code string, sites ...string) Patch {
	w.t.Helper()
	w.made++
	name := fmt.Sprintf("patch-%d", w.made)
	dir := filepath.Join(w.dir, name)
	must(os.Mkdir(dir, 0o755))
	source := fmt.Sprintf("#include %q\n#define TEXT(text) \"\\x01\" text\n%s\n", here().path("patches", "direct.h"), code)
	must(os.WriteFile(filepath.Join(dir, "hook.c"), []byte(source), 0o644))
	lines := []string{fmt.Sprintf("name = %q\nunit = %q\nsrc = \"hook.c\"", name, w.unit)}
	for _, site := range sites {
		lines = append(lines, "[[site]]", site)
	}
	must(os.WriteFile(filepath.Join(dir, "patch.toml"), []byte(strings.Join(lines, "\n")), 0o644))
	p, err := ReadPatch(dir)
	check.That(w.t, err == nil, "%v", err)
	return p
}

// built is an image, and where its functions are.
type built struct {
	t     testing.TB
	image []byte
	known map[string]uint32
}

func (w *workshop) build(patches ...Patch) built {
	w.t.Helper()
	image, known, err := here().Combine(stock(w.unit), patches, "local")
	check.That(w.t, err == nil, "%v", err)
	return built{w.t, image, known}
}

func (w *workshop) refuses(why string, patches ...Patch) {
	w.t.Helper()
	_, _, err := here().Combine(stock(w.unit), patches, "local")
	check.That(w.t, err != nil && strings.Contains(err.Error(), why), "it should say %q, and says %v", why, err)
}

// address of a function, without the bit for Thumb.
func (b built) address(name string) int {
	b.t.Helper()
	at, ok := b.known[name]
	check.That(b.t, ok, "there is no %s", name)
	return int(at &^ 1)
}

func at(image []byte, address, size int) []byte { return image[address-Base : address-Base+size] }

func (b built) at(address, size int) []byte { return at(b.image, address, size) }

func (b built) word(address int) int { return int(binary.LittleEndian.Uint32(b.at(address, 4))) }

func (b built) text(address int) string {
	text, _, _ := bytes.Cut(b.image[address-Base:], []byte{0})
	return string(text)
}

// calls says where the bl and b.w in this code go.
func (b built) calls(name string, size int) (out []int) {
	b.t.Helper()
	return b.callsAt(b.address(name), size)
}

func (b built) callsAt(address, size int) (out []int) {
	for i := 0; i < size-2; i += 2 {
		hi, lo := int(binary.LittleEndian.Uint16(b.at(address+i, 2))), int(binary.LittleEndian.Uint16(b.at(address+i+2, 2)))
		if hi>>11 == 0x1E && lo>>14 >= 2 && lo&0x1000 != 0 {
			s, j1, j2 := hi>>10&1, lo>>13&1, lo>>11&1
			out = append(out, address+i+4+(hi&0x3FF<<12|lo&0x7FF<<1|(1^j2^s)<<22|(1^j1^s)<<23)-s<<24)
		}
	}
	return out
}

// firstCall is where the first one goes.
func (b built) firstCall(name string) int {
	b.t.Helper()
	calls := b.calls(name, 16)
	check.That(b.t, len(calls) > 0, "%s calls nothing", name)
	return calls[0]
}

// site has the bytes that are there now.
func site(address, size int, what string) string {
	return fmt.Sprintf("addr = %d\nold = %q\n%s", address, hex.EncodeToString(at(stock(Head), address, size)), what)
}

// ---- what is there already ----

func helper(rest int, name string, plus int) string {
	return fmt.Sprintf("__attribute__((noinline)) static int helper(int n) { return n * 37 %% %d; }\nint %s(int n) { return helper(n) + %d; }", rest, name, plus)
}

func TestTheSameFunctionInTwoPatchesIsThereOnce(t *testing.T) {
	w := newWorkshop(t)
	b := w.build(w.patch(helper(101, "one", 5)), w.patch(helper(101, "two", 6)), w.patch(helper(103, "other", 7)))
	one, two, other := b.firstCall("one"), b.firstCall("two"), b.firstCall("other")
	check.That(t, one == two && two != other, "the helpers are at %x, %x and %x", one, two, other) // the third one is not the same
	check.Equal(t, b.at(one, 4), b.at(other, 4))                                                   // though it begins like it
}

func TestEqualBytesThatCallSomethingElseAreAnotherFunction(t *testing.T) {
	w := newWorkshop(t)
	code := func(delay int, name string) Patch {
		return w.patch(fmt.Sprintf("void delay(int) AT(%#x);\n__attribute__((noinline)) static void first(void) { delay(5); delay(3); }\n"+
			"void %s(void) { first(); first(); }", delay, name))
	}
	b := w.build(code(0x0800A465, "a"), code(0x0800A469, "b"), code(0x0800A465, "c"))
	first := func(name string) int { return b.calls(name, 12)[0] }
	check.That(t, first("a") == first("c") && first("a") != first("b"), "they are at %x, %x and %x", first("a"), first("b"), first("c"))
	check.Equal(t, b.callsAt(first("a"), 20)[:2], []int{0x0800A464, 0x0800A464})
	check.Equal(t, b.callsAt(first("b"), 20)[:2], []int{0x0800A468, 0x0800A468})
}

// Else a patch would change it for others, too.
func TestAFunctionThatALaterPatchChangesIsNeverShared(t *testing.T) {
	w := newWorkshop(t)
	seven := func(name string) Patch {
		return w.patch(fmt.Sprintf(`__attribute__((naked)) int %s(void) { __asm__("movs r0, #7\n nop\n nop\n bx lr"); }`, name))
	}
	b := w.build(seven("changed"), seven("as_it_was"), seven("another"),
		w.patch("int instead(void) { return 8; }", "addr = \"changed\"\nold = \"072000bf\"\nb = \"instead\""))
	check.That(t, b.address("changed") != b.address("as_it_was") && b.address("as_it_was") == b.address("another"), "%x", b.known)
	check.Equal(t, b.calls("changed", 4), []int{b.address("instead")})
	check.Equal(t, b.at(b.address("as_it_was"), 2), []byte{7, 0x20})
}

func (w *workshop) says(name, text string) Patch {
	w.t.Helper()
	return w.patch(fmt.Sprintf("const char *%s(void) { return %q; }", name, text))
}

// returns is the address that such a function has right behind its two instructions.
func (b built) returns(name string) int { b.t.Helper(); return b.word(b.address(name) + 4) }

// knownWord is one that stock has as a string of its own.
var knownWord = sync.OnceValue(func() string {
	word := regexp.MustCompile(`[A-Za-z]{8,12}\x00`).Find(stock(Head))
	return string(word[:len(word)-1])
})

func TestAStringThatStockHasIsNotAdded(t *testing.T) {
	w := newWorkshop(t)
	b := w.build(w.says("have", knownWord()), w.says("lack", "Nobody has this"), w.says("too", "has this"))
	have, lack, too, end := b.returns("have"), b.returns("lack"), b.returns("too"), Base+len(stock(Head))
	check.Equal(t, []string{b.text(have), b.text(lack), b.text(too)}, []string{knownWord(), "Nobody has this", "has this"})
	check.That(t, have < end && lack >= end, "they are at %x and %x", have, lack)
	check.Equal(t, too, lack+7) // the end of another one will do
}

// The string is there, but only until the second patch comes.
func TestWhatAPatchChangesIsNotCountedOn(t *testing.T) {
	w := newWorkshop(t)
	word := []byte(knownWord() + "\x00")
	var changes []string
	var where []int
	for from := 0; ; from++ {
		n := bytes.Index(stock(Head)[from:], word)
		if n < 0 {
			break
		}
		from += n
		where = append(where, Base+from)
		changes = append(changes, site(Base+from, 4, `new = "58585858"`))
	}
	b := w.build(w.says("says", knownWord()), w.patch("int unused(void) { return 1; }", changes...))
	check.Equal(t, b.text(b.returns("says")), knownWord())
	check.That(t, len(where) > 0, "stock has no %s", word)
	for _, address := range where {
		check.Equal(t, string(b.at(address, 4)), "XXXX")
	}
}

func TestATableWithAddressesIsSharedOnlyIfTheyAreTheSame(t *testing.T) {
	w := newWorkshop(t)
	table := func(n int, name string) Patch {
		return w.patch(fmt.Sprintf("static const char *const names[] = {\"Nobody 1\", \"Nobody %d\"};\nconst char *const *%s(void) { return names; }", n, name))
	}
	b := w.build(table(2, "a"), table(2, "b"), table(3, "c"))
	c := b.returns("c")
	check.That(t, b.returns("a") == b.returns("b") && b.returns("b") != c, "the tables are at %x, %x and %x", b.returns("a"), b.returns("b"), c)
	check.Equal(t, []string{b.text(b.word(c)), b.text(b.word(c + 4))}, []string{"Nobody 1", "Nobody 3"})
}

func TestTheLastCheckNoticesWhatHasChanged(t *testing.T) {
	w := newWorkshop(t)
	l, err := newLinker(stock(Head), nil)
	check.That(t, err == nil, "%v", err)
	path := w.says("says", knownWord()).source()
	object, err := compile(path, Head, "local")
	check.That(t, err == nil, "%v", err)
	_, err = l.add(path, object)
	check.That(t, err == nil && l.check() == nil, "%v", err)
	check.That(t, len(l.counted) > 0, "it counts on nothing")
	l.out[l.counted[0].address-Base] ^= 1
	err = l.check()
	check.That(t, err != nil && strings.Contains(err.Error(), "counts on"), "it says %v", err)
}

// There it is about time, not room: each patch is as the compiler has made it, one after the other.
func TestInTheMainUnitNothingIsSharedOrMoved(t *testing.T) {
	w := newWorkshop(t)
	w.unit = Main
	b := w.build(w.patch(helper(101, "one", 5)), w.patch(helper(101, "two", 5)))
	both := func(name string) []int {
		return slices.Sorted(slices.Values([]int{b.firstCall(name), b.address(name)}))
	}
	one, two := both("one"), both("two")
	check.That(t, one[1] < two[0] && two[0]%16 == 0, "they are at %x and %x", one, two)
	check.Equal(t, b.at(one[0], one[1]-one[0]), b.at(two[0], two[1]-two[0]))
}

// ---- calls ----

func TestStocksFunctionsAreCalledDirectly(t *testing.T) {
	w := newWorkshop(t)
	b := w.build(w.patch("void delay_ms(int) AT(0x0800a465);\nvoid (*const table[])(int) = {delay_ms};\nvoid waits(void) { delay_ms(3); delay_ms(4); }"))
	check.Equal(t, b.calls("waits", 20)[:2], []int{delayMs, delayMs})
	check.That(t, !bytes.Contains(b.at(b.address("waits"), 20), binary.LittleEndian.AppendUint32(nil, delayMs|1)), "the address is there, too")
	check.Equal(t, b.word(int(b.known["table"])), delayMs|1)
}

func TestWhatCannotWorkIsRefused(t *testing.T) {
	w := newWorkshop(t)
	first := w.patch("int before(void) { return 1; }")
	for code, why := range map[string]string{
		"int far(void);\nint near(void) { return far(); }": "undefined symbol far",
		"int before(void) { return 2; }":                   "has a function before",
		"static int n;\nint counts(void) { return n++; }":  "writable data",
		"int broken(void) { return }":                      "does not compile",
	} {
		w.refuses(why, first, w.patch(code))
	}
}

// The bytes that are expected, as many new ones, and no other patch at the same place.
func TestASiteHasToFit(t *testing.T) {
	w := newWorkshop(t)
	one := func(site string) Patch { return w.patch("int f(void) { return 1; }", site) }
	w.refuses("holds", one(fmt.Sprintf("addr = %d\nold = \"00000000\"\nb = \"f\"", delayMs)))
	w.refuses("holds", one(site(words, 4, `new = "010203040506"`)))
	w.refuses("no function g", one(site(words, 4, `b = "g"`)))
	w.refuses("no function nobody", one("addr = \"nobody\"\nold = \"00bf\"\nnew = \"00bf\""))
	w.refuses("holds nothing", one("addr = 0\nold = \"00bf\"\nnew = \"00bf\""))
	first := one(site(words, 4, `new = "01020304"`))
	b := w.build(first)
	check.Equal(t, b.at(words, 4), []byte{1, 2, 3, 4})
	w.refuses("changes", first, w.patch("int g(void) { return 1; }", site(words+2, 2, `new = "0304"`)))
}

func TestTheRestOfASiteDoesNothing(t *testing.T) {
	w := newWorkshop(t)
	b := w.build(w.patch("int f(void) { return 1; }", site(delayMs, 8, `bl = "f"`)))
	check.Equal(t, b.callsAt(delayMs, 8), []int{b.address("f")})
	check.Equal(t, b.at(delayMs+4, 4), []byte{0, 0xBF, 0, 0xBF})
	b = w.build(w.patch("int f(void) { return 1; }", site(words, 4, `word = "f"`)))
	check.Equal(t, b.word(words), b.address("f")|1)
}

func TestABranchHasItsLimits(t *testing.T) {
	t.Parallel()
	b := built{t: t}
	for _, far := range []int{-1 << 24, -4096, -2, 0, 2, 4096, 1<<24 - 2} {
		for _, link := range []bool{false, true} {
			code, err := branch(Base, Base+4+far, link)
			check.That(t, err == nil, "%d: %v", far, err)
			b.image = append(code, 0, 0, 0, 0)
			check.Equal(t, b.callsAt(Base, 4), []int{Base + 4 + far})
			check.Equal(t, code[3]&0x40 != 0, link, "it comes back")
		}
	}
	for _, far := range []int{-1<<24 - 2, 1 << 24} {
		_, err := branch(Base, Base+4+far, true)
		check.That(t, err != nil, "%d is too far", far)
	}
}

// ---- packed texts ----

func unpacked(letter byte, pairs []byte) []byte {
	if letter < firstPair {
		return []byte{letter}
	}
	n := 2 * int(letter-firstPair)
	return append(unpacked(pairs[n], pairs), unpacked(pairs[n+1], pairs)...)
}

func depth(letter byte, pairs []byte) int {
	if letter < firstPair {
		return 0
	}
	n := 2 * int(letter-firstPair)
	return 1 + max(depth(pairs[n], pairs), depth(pairs[n+1], pairs))
}

func readSource(t testing.TB, parts ...string) string {
	t.Helper()
	text, err := os.ReadFile(here().path(append([]string{"patches"}, parts...)...))
	check.That(t, err == nil, "%v", err)
	return string(text)
}

func textsOfTheMenu(t testing.TB) (out []string) {
	t.Helper()
	one := `"(?:[^"\\]|\\.)*"`
	for _, found := range regexp.MustCompile(`TEXT\(((?:`+one+`\s*)+)\)`).FindAllStringSubmatch(readSource(t, "menu-head", "topics.h"), -1) {
		text := ""
		for _, part := range regexp.MustCompile(one).FindAllString(found[1], -1) {
			part, err := strconv.Unquote(part)
			check.That(t, err == nil, "%v", err)
			text += part
		}
		out = append(out, text)
	}
	return out
}

func asPieces(texts []string) (out []*piece) {
	for _, text := range texts {
		out = append(out, &piece{data: append(append([]byte{packed}, text...), 0), align: 1, text: true})
	}
	return out
}

func sizeOf(pieces []*piece) (n int) {
	for _, p := range pieces {
		n += len(p.data)
	}
	return n
}

func TestAPackedTextCanBeReadAgain(t *testing.T) {
	t.Parallel()
	cases := map[string][]string{"the menu": textsOfTheMenu(t), "nothing": {""}, "one letter": {strings.Repeat("a", 5000)}}
	random := uint32(1)
	next := func(n int) int { random = random*1664525 + 1013904223; return int(random>>8) % n }
	for seed := range 12 {
		letters := []string{"ab", "abc |\n", "aaaaaab", "the quick brown fox|"}[seed%4]
		var texts []string
		for range 1 + next(79) {
			text := ""
			for range next(60) {
				text += string(letters[next(len(letters))])
			}
			texts = append(texts, text)
		}
		cases[fmt.Sprint("random ", seed)] = texts
	}
	for name, texts := range cases {
		check.Each(t, name, func(t *testing.T) {
			pieces, all := asPieces(texts), 0
			pairs, err := packTexts(pieces)
			check.That(t, err == nil && len(pairs) <= 2*mostPairs && bytes.IndexByte(pairs, 0) < 0, "%d pairs, %v", len(pairs)/2, err)
			for n, p := range pieces {
				line, end := p.data[:len(p.data)-1], p.data[len(p.data)-1]
				check.That(t, end == 0 && bytes.IndexByte(line, 0) < 0, "a 0 is not at the end")
				var text []byte
				for _, c := range line {
					text = append(text, unpacked(c, pairs)...)
				}
				check.Equal(t, string(text), texts[n])
				check.Equal(t, bytes.Count(line, []byte{apart}), strings.Count(texts[n], "|"), "parts") // so they can be counted without unpacking
				all += len(texts[n]) + 1
			}
			for n := range len(pairs) / 2 {
				check.That(t, depth(byte(firstPair+n), pairs) < deepest, "pair %d is too deep", n)
			}
			check.That(t, sizeOf(pieces)+len(pairs) <= all, "it is longer than before")
		})
	}
}

func TestPackingIsWorthItAndTheMenuHasRoomToUnpack(t *testing.T) {
	t.Parallel()
	texts := textsOfTheMenu(t)
	pieces := asPieces(texts)
	pairs, err := packTexts(pieces)
	check.That(t, err == nil && len(texts) > 80, "%d texts, %v", len(texts), err)
	now, before := sizeOf(pieces)+len(pairs), len(strings.Join(texts, ""))
	check.That(t, float64(now) < 0.65*float64(before), "%d bytes, %d before", now, before)
	room := regexp.MustCompile(`DEEPEST = (\d+)`).FindStringSubmatch(readSource(t, "menu-head", "hook.c"))
	check.Equal(t, room[1], strconv.Itoa(deepest), "DEEPEST")
}

func TestOnlyASCIICanBePacked(t *testing.T) {
	t.Parallel()
	_, err := packTexts(asPieces([]string{"café"}))
	check.That(t, err != nil && strings.Contains(err.Error(), "ASCII"), "it says %v", err)
}

// ---- all of it ----

// Built twice it is the same, no name is there twice, and fewer than 750 bytes of Xiegu's part are others: the site and docs/architecture.md say so.
// Each compiler puts the new code at other addresses, so the number is not the same for all of them.
func TestTheRealThing(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	for unit, most := range map[Unit]int{Head: 469, Main: 280} {
		check.Each(t, unit, func(t *testing.T) {
			patches, err := here().Patches(unit)
			check.That(t, err == nil, "%v", err)
			names := map[string]bool{}
			for _, p := range patches {
				check.That(t, !names[p.Name] && p.Name == filepath.Base(p.Dir) && p.Unit == unit && p.About != "", "patch %s", p.Name)
				names[p.Name] = true
			}
			one, known, err := here().Combine(stock(unit), patches, "local 000001")
			check.That(t, err == nil, "%v", err)
			two, again, err := here().Combine(stock(unit), patches, "local 000001")
			check.That(t, err == nil && bytes.Equal(one, two), "the second time it is another one: %v", err)
			check.Equal(t, known, again)
			check.Equal(t, len(one)%blockSize, 0)
			check.Equal(t, SourceOf(one), "local 000001")
			changed := 0
			for n, b := range stock(unit) {
				if one[n] != b {
					changed++
				}
			}
			check.Between(t, changed, 1, most, "bytes of Xiegu's part")
		})
	}
}

func TestAFunctionIsNotReplacedTwice(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	patches, err := here().Patches(Head)
	check.That(t, err == nil, "%v", err)
	n := slices.IndexFunc(patches, func(p Patch) bool { return p.Name == "button-head" })
	last := patches[n]
	last.Src = "" // else it says that all of its functions are there twice
	patches = patches[:n+1]
	_, _, err = here().Combine(stock(Head), patches, "local")
	check.That(t, err == nil, "%v", err)
	_, _, err = here().Combine(stock(Head), append(patches, last), "local")
	check.That(t, err != nil, "it does")
}
