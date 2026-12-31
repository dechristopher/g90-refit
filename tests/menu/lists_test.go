package menu

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The lists of all choices.

var (
	functions = [][]string{{"Freq 100 kHz", "Freq 10 kHz", "Freq 1 kHz", "RIT", "XIT", "Filter Width", "Filter Center"},
		{"Filter Low", "Filter High", "Notch Pitch", "Squelch", "Power", "RF Gain", "Span"}, {"Speed", "CW Tone", "CW Volume", "Mic Gain"}}
	switches = [][]string{{"Break-In", "Filter Mode", "Noise Blanker", "Sideband", "Key Type", "RIT/XIT", "Span Wide"},
		{"Notch", "Notch On/Off", "Peak Filter", "CW Auto Tune", "Digital NR", "Auto Notch", "CW Focus"},
		{"Split", "Daylight", "Low Power", "Favorites"}}
)

// define is a line with the function of a knob or a button.
type define struct {
	key   int
	title string
	names [][]string
	start int
}

var defines = map[string]define{
	"KNOB": {KeyFilter, "Filter knob", functions, 0}, "VOL": {KeyVolume, "Volume knob", functions, 0},
	"MW": {KeyMW, "Hold MW", switches, 1}, "A/B": {KeyAB, "Hold A/B", switches, 0}, "PRE": {KeyPre, "Hold PRE", switches, 6},
	"CMP": {KeyCmp, "Hold CMP", switches, 9}, "NB": {KeyNB, "Hold NB", switches, 7}}

// menuOf opens the list of a user define: FUNC, then hold, or just hold for the filter knob.
func menuOf(d *Desk, key int, acts ...Act) []*emu.Picture {
	d.T.Helper()
	if key == KeyFilter {
		return d.Held(key, acts...)
	}
	return d.Menu(key, acts...)
}

// keysOf is what a list has below it. PRE has two of them, and NEXT goes to the other one.
func keysOf(line string) string {
	if strings.HasSuffix(line, "PRE") {
		return "- OK EXIT NEXT"
	}
	return "- OK EXIT -"
}

func round(n, count int) int { return (n%count + count) % count }

func TestTheListOfAUserDefine(t *testing.T) {
	// All choices are there, the one so far in green.
	t.Parallel()
	for name, def := range defines {
		check.Each(t, name, func(t *testing.T) {
			d, every, count, start := NewSaved(t), slices.Concat(def.names...), 0, def.start
			count = len(every)
			before := d.Kept()
			pictures := menuOf(d, def.key, Acts(Times(count, ByKnob(1)), ByKnob(-2), exit)...)
			check.Equal(t, len(pictures), count+1)
			for n, p := range pictures {
				list, at := ListOf(t, p), every[(start+n+1)%count]
				if n == count {
					at = every[round(start-2, count)]
				}
				check.Equal(t, []string{list.At, list.Title, list.Keys}, []string{at, def.title, keysOf(name)})
				left := 0 // it goes back only when it has to
				if len(def.names) > 2 && slices.Contains(def.names[2], at) || slices.Equal(list.Names[0], def.names[1]) {
					left = 1
				}
				check.Equal(t, list.Names, def.names[left:left+2])
				was, bar := "", [2]int{}
				if slices.Contains(slices.Concat(list.Names...), every[start]) {
					was = every[start]
				}
				if len(def.names) > 2 {
					bar = [2]int{left * 160 / 3, (left + 2) * 160 / 3}
				}
				check.Equal(t, list.Was, was)
				check.Equal(t, list.Bar, bar)
			}
			check.Equal(t, d.Kept(), before)
			for _, last := range []Act{ok, pressDial, pressKnob, pressVol} {
				menuOf(d, def.key, ByKnob(1), last)
				start = (start + 1) % count
				check.Equal(t, d.Value(name), every[start])
				list := ListOf(t, menuOf(d, def.key, ByKnob(0), exit)[0])
				check.Equal(t, []string{list.Was, list.At}, []string{every[start], every[start]})
			}
		})
	}
}

// lists are all lines that open one, with how many choices.
var lists = func() map[string]int {
	out := map[string]int{"Palette": 10, "Contrast": 3, "Text Color": 8, "Mic Up/Dn": 3, "License": 5}
	for name, count := range choices {
		if count > 2 {
			out[name] = count
		}
	}
	return out
}()

func TestAPressListsWhatTheDialGoesThrough(t *testing.T) {
	t.Parallel()
	for name, count := range lists {
		check.Each(t, name, func(t *testing.T) {
			values := Values(t, NewSaved(t).In(name, Times(count, ByKnob(1))...))
			d := NewSaved(t)
			before := d.Kept()
			seen := d.In(name, Acts(pressDial, Times(count, ByKnob(1)), ByKnob(1), exit, pressDial, ByKnob(1), ok, pressDial, ByKnob(1), pressKnob)...)
			title := name
			if def, ok := defines[name]; ok {
				title = def.title
			} else if button, ok := strings.CutPrefix(name, "F+"); ok {
				title = "FUNC, then " + button
			}
			offered := map[string]bool{}
			var first emu.List
			for n, p := range seen[1 : count+3] {
				list := ListOf(t, p)
				if n == 0 {
					first = list
					check.Equal(t, []string{list.Title, list.Was}, []string{title, values[0]})
				}
				check.Equal(t, []string{list.At, list.Keys}, []string{append(values, values[1])[n], keysOf(name)})
				check.That(t, list.Was == values[0] || list.Was == "" && count > 14, "%q is green", list.Was)
				check.That(t, count > 14 || slices.EqualFunc(list.Names, first.Names, slices.Equal[[]string]), "the names move")
				for _, choice := range slices.Concat(list.Names...) {
					offered[choice] = true
				}
			}
			check.Equal(t, slices.Sorted(maps.Keys(offered)), slices.Compact(slices.Sorted(slices.Values(values))))
			rest := seen[count+3:]
			equalPictures(t, rest[0], seen[0]) // EXIT: nothing has changed
			AreLines(t, []*emu.Picture{rest[3], rest[6]}, Line(name, values[1]), Line(name, values[2%count]))
			direct, _ := flashAfter(t, name, ByKnob(2))
			check.Equal(t, d.Kept().Since(before), direct)
		})
	}
}

func TestAShortListTellsWhatTheMarkedChoiceDoes(t *testing.T) {
	// The same as on the page, in the same place: all but the amber line. With five choices there is only room for what the marked one does.
	t.Parallel()
	for name, count := range lists {
		if count >= 6 || name == "License" || name == "Contrast" { // these two have no room for it
			continue
		}
		check.Each(t, name, func(t *testing.T) {
			d := NewSaved(t)
			pages := PagesOf(t, d.In(name, Times(count, ByKnob(1))...))
			seen := d.In(name, Acts(pressDial, Times(count, ByKnob(1)), exit)...)[1 : count+2]
			for n, p := range pages {
				check.Equal(t, ListOf(t, seen[n]).At, p.Lines[p.At].Value)
				r := emu.Reader{Picture: seen[n], T: t}
				if count == 5 {
					check.Equal(t, []string{trimmed(r.Text(2, 102, 26, emu.Small).Text)}, Told(p, emu.Green))
					check.That(t, seen[n].Blank(0, 95, emu.WIDTH, 102), "something is above it")
					continue
				}
				check.Equal(t, r.Help(3), slices.DeleteFunc(slices.Clone(p.Help), func(l emu.HelpLine) bool { return l.Ink == emu.Amber }))
			}
		})
	}
}

func trimmed(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		s = s[:len(s)-1]
	}
	for len(s) > 0 && s[0] == ' ' {
		s = s[1:]
	}
	return s
}

func TestAChoiceCanBeHeardBeforeItIsTaken(t *testing.T) {
	// The list sets each one that is marked, and EXIT takes it back.
	t.Parallel()
	d, seen := NewSaved(t), []int{}
	d.On(pollAt, func() {
		if now := d.Byte(More); len(seen) == 0 || seen[len(seen)-1] != now {
			seen = append(seen, now)
		}
	})
	d.In("Digital NR", pressDial, ByKnob(1), ByKnob(1), exit)
	check.Equal(t, seen, []int{0, 0xA0, 0x20, 0})
}

func TestAnyKnobMovesInAList(t *testing.T) {
	t.Parallel()
	for name, by := range map[string]func(int) Act{"volume": ByVolume, "filter": ByKnob, "dial": ByDial} {
		check.Each(t, name, func(t *testing.T) {
			d := NewSaved(t)
			volume := d.Word(Settings + AtVolume)
			seen := d.Menu(KeyVolume, by(1), by(1), by(1), by(7), by(-4), by(-20), exit)
			check.Equal(t, Map(seen, func(p *emu.Picture) string { return ListOf(t, p).At }),
				[]string{"Freq 10 kHz", "Freq 1 kHz", "RIT", "Squelch", "Filter Center", "XIT"})
			d.Passes(5)
			check.Equal(t, d.Word(Settings+AtVolume), volume) // none of the clicks is left over for the volume
		})
	}
}

func TestTheSampleInAListFollowsAndComesBack(t *testing.T) {
	t.Parallel()
	seen := NewSaved(t).In("Palette", pressDial, ByKnob(3), exit)
	page, first, fire, again := seen[0], seen[1], seen[2], seen[3]
	check.That(t, slices.Equal(page[98:110], first[90:102]), "the list has another sample than the page")
	check.That(t, !slices.Equal(first[90:102], fire[90:102]), "the sample does not follow")
	equalPictures(t, again, page)
	check.That(t, first.Blank(0, 102, emu.WIDTH, 112) && first.Blank(0, 85, emu.WIDTH, 90), "something is around the sample")
	seen = NewSaved(t).In("Text Color", pressDial, ByKnob(3), exit)
	for n, ink := range []uint16{emu.Green, 0x07FF} {
		text := sampleText(t, seen[n+1], 80)
		check.Equal(t, text.Text, "CQ CQ DE")
		check.Equal(t, text.Inks, []uint16{ink})
	}
}

// ---- lists that are longer than the screen ----

// longList is a radio with so many choices for User define 2, named 0 to count - 1. The second result is the one that is chosen.
func longList(t *testing.T, count, at int) (*Desk, *int) {
	t.Helper()
	d, state := NewSaved(t), at
	setting := d.Address("knob_settings") + 20
	d.PutHalf(setting+2, count-1)
	d.Stub(d.Word(setting+4)&^1, func([4]int) int { return state })
	d.Stub(d.Word(setting+8)&^1, func(r [4]int) int { state = r[1]; return 0 })
	d.Stub(d.Word(setting+12)&^1, func(r [4]int) int {
		d.Write(r[2], []byte(fmt.Sprintf("Choice %d\x00", r[1])))
		return r[2]
	})
	return d, &state
}

func choice(n int) string { return fmt.Sprintf("Choice %d", n) }

func TestALongListMovesOnByOneColumn(t *testing.T) {
	// The marked choice is always there, its neighbors too, and a step moves the columns by one at most, except round the end.
	t.Parallel()
	for _, count := range []int{15, 20, 21, 22, 30, 99} {
		check.Each(t, count, func(t *testing.T) {
			d, state := longList(t, count, 0)
			columns := (count + 6) / 7
			for _, click := range []int{1, -1} {
				left := 0
				for n, p := range d.Menu(KeyVolume, Acts(Times(min(count+2, 40), ByDial(click)), exit)...) {
					list, at := ListOf(t, p), round(click*(n+1), count)
					left = min(max(left, at/7-1), at/7)
					var names [][]string
					for c := left; c < left+2; c++ {
						names = append(names, nil)
						for i := 7 * c; i < min(7*c+7, count); i++ {
							names[c-left] = append(names[c-left], choice(i))
						}
					}
					was := ""
					if left == 0 {
						was = choice(0)
					}
					check.Equal(t, []string{list.At, list.Was}, []string{choice(at), was})
					check.Equal(t, list.Names, names)
					check.Equal(t, list.Bar, [2]int{160 * left / columns, 160 * (left + 2) / columns})
				}
				check.Equal(t, *state, 0)
			}
		})
	}
}

func TestALongListOpensWithTheChoiceInSight(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]int{{15, 14}, {30, 0}, {30, 20}, {30, 29}, {99, 50}} {
		check.Each(t, c, func(t *testing.T) {
			count, at := c[0], c[1]
			d, state := longList(t, count, at)
			seen := d.Menu(KeyVolume, stay, ByDial(-at), ByDial(at), exit)
			first, far := ListOf(t, seen[0]), ListOf(t, seen[1])
			check.Equal(t, []string{first.At, first.Was, far.At}, []string{choice(at), choice(at), choice(0)})
			check.That(t, slices.Contains(slices.Concat(first.Names...), first.At), "it is not in sight")
			check.Equal(t, *state, at)
			d.Menu(KeyVolume, ByDial(3), ok)
			check.Equal(t, *state, (at+3)%count)
		})
	}
}

func TestOnlyALongListHasAScrollBar(t *testing.T) {
	t.Parallel()
	for count, bar := range map[int][2]int{13: {}, 14: {}, 15: {0, 106}} {
		d, _ := longList(t, count, 0)
		check.Equal(t, ListOf(t, d.Menu(KeyVolume, stay, exit)[0]).Bar, bar, count)
	}
}

// ---- damaged settings ----

func TestNonsenseShowsAsSomethingThatCanBeChosen(t *testing.T) {
	t.Parallel()
	for _, junk := range []byte{0xFF, 0, 0x7F, 0xEE} {
		check.Each(t, junk, func(t *testing.T) {
			d := NewSaved(t)
			d.Write(emu.WordsPage, slices.Repeat([]byte{junk}, StoredSize))
			d.Write(ours, slices.Repeat([]byte{junk}, 3))
			for n, p := range PagesOf(t, d.In(lineNames[0], walk...)) {
				check.Equal(t, MenuLine{Topic: p.Tab, Name: p.Lines[p.At].Name}, MenuLines[n])
				check.That(t, len(p.Help) > 0, "%s has no help", lineNames[n])
			}
			for _, def := range defines {
				if def.key != KeyFilter {
					was := ListOf(t, d.Menu(def.key, stay, exit)[0]).Was
					check.That(t, slices.Contains(slices.Concat(slices.Concat(functions, switches)...), was), "%s has %q", def.title, was)
				}
			}
		})
	}
}
