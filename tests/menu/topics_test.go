// Package menu tests the menus with real keys and knobs: the topics of the system menu, its help, the favorites, and the lists of all choices.
package menu

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

var (
	topicNames = Map(emu.Topics, func(t emu.Topic) string { return t.Name })
	lineNames  = Map(MenuLines, func(l MenuLine) string { return l.Name })
	number     = "V" + VersionName()
	pressDial  = Key(KeyDial)
	pressKnob  = Key(KeyFilter)
	pressVol   = Key(KeyVolume)
	exit       = Key(KeyExit)
	ok         = Key(KeyOK)
	pin        = Key(KeyOK)
	next       = Key(KeyNext)
	prev       = Key(KeyPrev)
	stay       = ByDial(0)
)

func linesOf(topic string) []string {
	return emu.Topics[slices.Index(topicNames, topic)].Lines
}

// isLast says whether a line is the last one of its topic.
func isLast(name string) bool {
	topic, line := emu.FindLine(name)
	return line == len(emu.Topics[topic].Lines)-1
}

// openedWith is the line that the system menu opens with.
func openedWith(d *Desk) MenuLine {
	d.T.Helper()
	p := PageOf(d.T, d.System(stay, Close)[0])
	return MenuLine{Topic: p.Tab, Name: p.Lines[p.At].Name}
}

func equalPictures(t *testing.T, a, b *emu.Picture, what ...any) {
	t.Helper()
	check.That(t, *a == *b, "%s", "the pictures differ: "+fmt.Sprint(what...))
}

func TestThePageOfAllTopics(t *testing.T) {
	// It is what the menu starts with. Any knob goes on, OPEN and a press of a knob open a topic, EXIT there comes back, and here it closes.
	t.Parallel()
	for _, turn := range []func(int) Act{ByVolume, ByKnob, ByDial} {
		seen := NewSaved(t).System(Acts(stay, Times(10, turn(1)), Times(10, turn(-1)), exit)...)
		check.Equal(t, len(seen), 21)
		helps := map[string]string{}
		for n, picture := range seen {
			p := TopicsOf(t, picture)
			check.Equal(t, p.At, topicNames[min(n, 20-n)%10])
			check.Equal(t, p.Names, topicNames)
			check.Equal(t, []string{p.Version, p.Keys}, []string{number, "- OPEN EXIT -"})
			help := fmt.Sprint(p.Help)
			check.That(t, helps[p.At] == "" || helps[p.At] == help, "%s has two texts", p.At)
			helps[help], helps[p.At] = p.At, help
			for _, line := range p.Help {
				check.Equal(t, line.Ink, emu.Light)
			}
		}
		check.Equal(t, len(helps), 20) // ten topics, ten different texts
	}
	for _, key := range []Act{ok, pressDial, pressKnob, pressVol} {
		seen := NewSaved(t).System(ByDial(2), key, exit, key, Close)
		inside := PageOf(t, seen[1])
		check.Equal(t, inside.Tab, "Noise")
		check.Equal(t, inside.At, 0)
		check.Equal(t, TopicsOf(t, seen[2]).At, "Noise")
		equalPictures(t, seen[3], seen[1])
	}
	check.Equal(t, TopicsOf(t, NewSaved(t).System(ByDial(-3), Close)[0]).At, "Display") // FUNC closes it, too
}

// atFirst is every line with what stock starts with, and ours.
var atFirst = map[string][]string{
	"Receive": {"Auto", "50 %", "Preamp", "Stock", "---", "---", "---", "---", "Off"},
	"Noise":   {"Off", "Off", "Off", "1000 Hz", "200 Hz", "On", "Off", "80 Hz", "Off", "5", "0"},
	"CW": {"15 WPM", "1", "800 Hz", "50 %", "Soft", "On", "200 ms", "53 ms", "Off", "Off", "Thin", "Auto", "Straight", "A", "3.0", "CAT", "5 ms",
		"10 s"},
	"Voice":    {"10", "Off", "On", "1", "Off", "0", "0.0 s", "0", "Mic", "8", "15"},
	"Transmit": {"1 W", "1 W", "Off", "Open", "3.0", "10 min", "Off", "Off", "Narrow", "USA", "Off"},
	"Tuning":   {"0 Hz", "0 Hz", "Off", "Off", "15 s", "Ham", "Off"},
	"Display":  {"48 kHz", "1", "Stock", "Classic", "Center", "Off", "Off", "80 %", "Off"},
	"Buttons": {"Freq 100 kHz", "Freq 100 kHz", "Filter Mode", "Break-In", "Span Wide", "Peak Filter", "Notch", "Not set", "Not set", "Frequency", "PRE/ATT",
		"Split"},
	"System": {"LiFePO4", "Off", "5 s", "On", "CRT", "CRT", "Tune", "0 Hz", number},
}

func TestAllSettings(t *testing.T) {
	t.Parallel()
	for n, topic := range emu.Topics {
		check.Each(t, topic.Name, func(t *testing.T) {
			count, keys := len(topic.Lines), "PREV PIN EXIT NEXT"
			if count == 0 {
				keys = "PREV - EXIT NEXT"
			}
			seen := NewSaved(t).System(Acts(ByDial(n), ok, Times(max(count-1, 0), ByDial(1)), Close)...)[1:]
			check.Equal(t, len(seen), max(count, 1))
			got := map[string]string{} // from the last page that has a line: there it is not marked, so without zeros in front
			for i, p := range PagesOf(t, seen) {
				check.Equal(t, []string{p.Tab, p.Keys}, []string{topic.Name, keys})
				check.Equal(t, len(p.Lines), min(count, 5))
				check.That(t, len(p.Pinned) == 0 && len(p.Help) > 0, "%s: pinned %v, help %v", topic.Name, p.Pinned, p.Help)
				if count > 0 {
					check.Equal(t, p.Lines[p.At].Name, topic.Lines[i])
				}
				for _, line := range p.Lines {
					got[line.Name] = line.Value
				}
			}
			for i, name := range topic.Lines {
				check.Equal(t, got[name], atFirst[topic.Name][i], name)
			}
			check.Equal(t, len(got), count)
		})
	}
}

func TestTheDialGoesThroughTheLinesOfATopic(t *testing.T) {
	// And no further, however far it is turned: the next topic is for PREV and NEXT. It changes nothing.
	t.Parallel()
	for _, topic := range emu.Topics[1:] {
		check.Each(t, topic.Name, func(t *testing.T) {
			d, count := NewSaved(t), len(topic.Lines)
			before := d.Kept()
			pages := PagesOf(t, d.In(topic.Lines[0], Acts(Times(count+2, ByDial(1)), Times(count+2, ByDial(-1)), ByDial(300), ByDial(-300))...))
			var want []string
			for n := range count + 3 {
				want = append(want, topic.Lines[min(n, count-1)])
			}
			for n := range count + 2 {
				want = append(want, topic.Lines[max(count-2-n, 0)])
			}
			want = append(want, topic.Lines[count-1], topic.Lines[0])
			for n, p := range pages {
				check.Equal(t, p.Lines[p.At].Name, want[n])
				check.That(t, p.Tab == topic.Name && !p.Editing, "picture %d is in %s", n, p.Tab)
			}
			check.Equal(t, len(pages), len(want))
			check.Equal(t, d.Kept(), before)
		})
	}
}

// digits are how many a press goes through in each number.
var digits = map[string]int{"RF Gain": 2, "Squelch": 1, "NB Level": 1, "NB Width": 1, "Notch Width": 1, "Peak Width": 1, "Speed": 1, "Dah Ratio": 1,
	"Key Debounce": 1, "BK Delay": 1, "CW Tone": 1, "CW Volume": 1, "Mic Gain": 1, "VOX Gain": 2, "Anti-VOX": 2, "VOX Delay": 1, "Power": 1, "SWR Limit": 1,
	"Span": 1, "Averaging": 1, "AUX IN Volume": 1, "AUX OUT Volume": 1, "Notch Pitch": 2, "RIT": 3, "XIT": 3, "Backlight": 2, "RCLK Tune": 3,
	"Filter Width": 1, "Filter Center": 1, "Filter Low": 1, "Filter High": 1}

func TestAPressOfTheDialGoesIntoANumberAndOutAgain(t *testing.T) {
	// In it the dial does what the other knobs do. Then it goes through the lines again. EXIT is a way out, too, and gets no further than that.
	t.Parallel()
	for name, count := range digits {
		check.Each(t, name, func(t *testing.T) {
			d, other := NewSaved(t), NewSaved(t)
			d.Set("Filter Mode", 1)
			other.Set("Filter Mode", 1)
			by, away := 1, 1
			if name == "AUX OUT Volume" {
				by = -1
			}
			if isLast(name) {
				away = -1
			}
			seen := d.In(name, Acts(pressDial, ByDial(by), Times(count, pressDial), ByDial(away))...)
			changed := other.In(name, ByKnob(by))[1]
			before, inside, turned, more, out, last := seen[0], seen[1], seen[2], seen[3:2+count], seen[2+count], seen[3+count]
			a, b, c, plain := PageOf(t, before), PageOf(t, inside), PageOf(t, turned), PageOf(t, changed)
			check.Equal(t, []bool{a.Editing, b.Editing, c.Editing}, []bool{false, true, true})
			a.Editing, plain.Editing = true, true
			check.Equal(t, b, a)
			check.Equal(t, c, plain)
			check.That(t, Marked(t, turned) != Marked(t, before), "the dial does nothing")
			check.Equal(t, d.Kept(), other.Kept())
			for _, p := range more {
				check.That(t, PageOf(t, p).Editing, "it is out too early")
			}
			equalPictures(t, out, changed)
			check.That(t, !PageOf(t, out).Editing && Marked(t, last).Name != name, "it is still in")

			seen = d.In(name, pressDial, exit, exit)
			check.That(t, PageOf(t, seen[1]).Editing, "it does not go in again")
			equalPictures(t, seen[2], seen[0])
			check.Equal(t, TopicsOf(t, seen[3]).At, a.Tab)
		})
	}
}

func TestTheSmallKnobsChangeWhatIsMarked(t *testing.T) {
	// At once, and whether the dial is in it or not. The dial then goes on from line to line.
	t.Parallel()
	speed := func(value string) emu.Line { return Line("Speed", value+" WPM") }
	for name, knob := range map[string]emu.Knob{"volume": emu.Volume, "filter": emu.Filter} {
		check.Each(t, name, func(t *testing.T) {
			d := NewSaved(t)
			by := func(clicks int) Act { return Turn(knob, clicks) }
			seen := d.In("Speed", by(5), ByDial(1), by(1), ByDial(1), by(1), ByDial(-2), pressDial, by(2), ByDial(-1), by(-1), pressDial, ByDial(1))
			AreLines(t, seen, speed("15"), speed("20"), Line("CW Message", "1"), Line("CW Message", "2"), Line("CW Tone", "800 Hz"),
				Line("CW Tone", "810 Hz"), speed("20"), speed("20"), speed("22"), speed("21"), speed("20"), speed("20"), Line("CW Message", "2"))
			for n, p := range PagesOf(t, seen) {
				check.Equal(t, p.Editing, n >= 7 && n < 11, n)
			}
			seen = d.In("Speed", TurnBoth(knob, 3, 1), ByDial(-1), pressDial, TurnBoth(knob, 1, 1)) // both in the same pass
			AreLines(t, seen, speed("20"), Line("CW Message", "2"), speed("23"), speed("23"), speed("25"))
			check.Equal(t, PageOf(t, seen[1]).Lines[0], speed("23"))
		})
	}
}

func TestWhatEndsAVisitToASetting(t *testing.T) {
	// PREV, NEXT and UNPIN on Favorites go somewhere else. PIN does not, and the menu opens again with a line, not in it.
	t.Parallel()
	d := NewSaved(t)
	for _, c := range []struct {
		act   Act
		still bool
	}{{next, false}, {prev, false}, {pin, true}} {
		seen := PagesOf(t, d.In("Speed", pressDial, c.act)[1:])
		check.Equal(t, []bool{seen[0].Editing, seen[1].Editing}, []bool{true, c.still})
		check.That(t, !PageOf(t, d.System(stay, Close)[0]).Editing, "it opens in a line")
	}
	d.In("Power", pin)
	seen := PagesOf(t, d.In("Favorites", pressDial, pin))
	check.Equal(t, Map(seen, func(p emu.Page) string { return fmt.Sprint(p.Lines[p.At].Name, p.Editing) }), []string{"Speedfalse", "Speedtrue", "Powerfalse"})
}

func TestALongTopicKeepsTheNeighborsInSight(t *testing.T) {
	t.Parallel()
	for _, topic := range emu.Topics[1:] {
		check.Each(t, topic.Name, func(t *testing.T) {
			names, count := topic.Lines, len(topic.Lines)
			if count <= 5 {
				check.Equal(t, NewSaved(t).Page(names[0]).Bar, [2]int{})
				return
			}
			for _, click := range []int{1, -1} {
				at := 0
				if click < 0 {
					at = count - 1
				}
				for _, p := range PagesOf(t, NewSaved(t).In(names[at], Times(count-1, ByDial(click))...)) {
					first := min(max(at-2, 0), count-5)
					check.Equal(t, Map(p.Lines, func(l emu.Line) string { return l.Name }), names[first:first+5])
					check.Equal(t, p.Bar, [2]int{70 * first / count, 70 * (first + 5) / count})
					at += click
				}
			}
		})
	}
}

func TestPrevAndNextGoToTheNextTopic(t *testing.T) {
	t.Parallel()
	for key, by := range map[int]int{KeyNext: 1, KeyPrev: -1, 0x88: 1, 0x48: -1} { // stock has two codes for each
		check.Each(t, key, func(t *testing.T) {
			for n, p := range PagesOf(t, NewSaved(t).In("Notch Follow", Times(11, Key(key))...)) {
				at := 0
				switch {
				case p.Tab == "Favorites":
					at = -1
				case n == 0:
					at = slices.Index(linesOf("Noise"), "Notch Follow") - 3 // it is in the middle
				case p.Tab == "Noise": // where it was left
					at = 2
				}
				check.Equal(t, p.Tab, topicNames[((2+by*n)%10+10)%10])
				check.Equal(t, p.At, at)
			}
		})
	}
}

func TestTheSystemMenuOpensWhereItWasLeft(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	for _, name := range []string{"Notch", "Mic F1", "Filter Mode", "Version"} {
		d.In(name)
		check.Equal(t, openedWith(d).Name, name)
		check.Equal(t, openedWith(d).Name, name)
	}
	d.System(exit, exit)
	check.Equal(t, TopicsOf(t, d.System(stay, Close)[0]).At, "System")
	seen := d.System(ok, prev, Close)
	check.Equal(t, []string{Marked(t, seen[0]).Name, Marked(t, seen[1]).Name}, []string{"Version", "Mic F1"})
	for _, key := range []int{KeyFilter, KeyVolume, KeyMW, KeyAB, KeyNB} { // other menus do not change it
		for _, last := range []int{KeyExit, KeyOK} {
			d.Choose(key, 1, last)
			check.Equal(t, openedWith(d), MenuLine{Topic: "Buttons", Name: "Mic F1"})
		}
	}
	end := d.Word(0x08011864)
	check.Equal(t, end, 0x20008968)
	check.That(t, end >= emu.MenuPlace+2+len(emu.Topics), "start-up does not clear all of it")
}

// walk goes through all lines from the first one.
var walk = func() (acts []Act) {
	for n, topic := range emu.Topics[1:] {
		if n > 0 {
			acts = append(acts, next)
		}
		acts = append(acts, Times(len(topic.Lines)-1, ByDial(1))...)
	}
	return acts
}()

func TestALineLooksTheSameWhicheverWayOneGetsThere(t *testing.T) {
	t.Parallel()
	pictures := NewSaved(t).In(lineNames[0], walk...)
	check.Equal(t, len(pictures), len(lineNames))
	for n, name := range lineNames {
		check.Each(t, name, func(t *testing.T) {
			equalPictures(t, NewSaved(t).In(name)[0], pictures[n])
			there := 1
			if isLast(name) {
				there = -1
			}
			equalPictures(t, NewSaved(t).In(name, ByDial(there), ByDial(-there))[2], pictures[n])
		})
	}
}

// ---- favorites ----

func favorites(d *Desk) emu.Page {
	d.T.Helper()
	p := d.Page("Favorites")
	check.Equal(d.T, p.Tab, "Favorites")
	return p
}

func pinned(d *Desk, names ...string) (seen [][]*emu.Picture) {
	d.T.Helper()
	for _, name := range names {
		seen = append(seen, d.In(name, pin))
	}
	return seen
}

func namesOf(p emu.Page) []string { return Map(p.Lines, func(l emu.Line) string { return l.Name }) }

func TestNothingIsPinnedAtFirst(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	seen := d.System(stay, ok, next, prev, ByKnob(5), pin, Close)[1:]
	empty := seen[0]
	for _, n := range []int{2, 3, 4} {
		equalPictures(t, seen[n], empty, n)
	}
	check.Equal(t, PageOf(t, seen[1]).Tab, "Receive")
	p := PageOf(t, empty)
	check.That(t, len(p.Lines) == 0 && p.Keys == "PREV - EXIT NEXT", "%+v", p)
	last := p.Help[len(p.Help)-1].Text
	check.That(t, slices.Contains(splitWords(last), "PIN"), "it does not say how: %s", last)
	for _, press := range []Act{pressDial, pressKnob, pressVol} {
		equalPictures(t, d.System(stay, press, Close)[1], empty)
	}
	for _, turn := range []Act{ByDial(1), ByDial(-1), ByKnob(1), ByVolume(-1)} {
		equalPictures(t, d.System(turn, Close)[0], empty)
		check.Equal(t, d.Read(emu.MenuPlace, 3), []byte{0, 1, 0})
	}
}

func TestPinning(t *testing.T) {
	// PIN puts a line on the page Favorites, behind the others, with a star where it came from. UNPIN takes it away. Both are kept.
	t.Parallel()
	d, names := NewSaved(t), []string{"Backlight", "Notch Pitch", "Filter Mode", "NB", "Digital NR", "Version"}
	for n, seen := range pinned(d, names...) {
		a, b := PageOf(t, seen[0]), PageOf(t, seen[1])
		check.Equal(t, []string{a.Keys, b.Keys}, []string{"PREV PIN EXIT NEXT", "PREV UNPIN EXIT NEXT"})
		check.That(t, slices.Contains(b.Pinned, names[n]) && !slices.Contains(a.Pinned, names[n]), "%s: %v, then %v", names[n], a.Pinned, b.Pinned)
		a.Keys, b.Keys, a.Pinned, b.Pinned = "", "", nil, nil
		check.Equal(t, b, a)
	}
	places := d.Read(Favorites, 7)
	check.Equal(t, places[6], 0)
	slices.Sort(places)
	check.Equal(t, len(slices.Compact(places)), 7)
	p := favorites(d)
	check.Equal(t, p.Lines, []emu.Line{Line("Backlight", "80 %"), Line("Notch Pitch", "1000 Hz"), Line("Filter Mode", "Stock"), Line("NB", "Notch"),
		Line("Digital NR", "Off")})
	check.That(t, p.Keys == "PREV UNPIN EXIT NEXT" && len(p.Pinned) == 0 && p.At == 0, "%+v", p)
	seen := d.System(Acts(Times(7, ByDial(1)), Close)...)
	check.Equal(t, Map(seen, func(p *emu.Picture) string { return Marked(t, p).Name }), append(names[1:6:6], "Version", "Version"))
	pinned(d, "NB") // that is, not any more
	check.Equal(t, favorites(d).Lines[3].Name, "Digital NR")
	d.In("Favorites", ByDial(-4), ByDial(1), pin) // on the page itself
	p = favorites(d)
	check.Equal(t, namesOf(p), []string{"Backlight", "Filter Mode", "Digital NR", "Version"})
	check.Equal(t, p.Lines[p.At].Name, "Filter Mode")
	seen = d.System(pin, pin, pin, pin, Close)
	check.Equal(t, Map(seen[:3], func(p *emu.Picture) string { return Marked(t, p).Name }), []string{"Digital NR", "Version", "Backlight"})
	check.Equal(t, len(PageOf(t, seen[3]).Lines), 0)
}

func TestAFavoriteIsTheSameSetting(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	pinned(d, "Key Debounce", "Power Off", "RCLK Tune")
	seen := d.In("Favorites", ByKnob(2), ByDial(1), ByKnob(1), ByDial(1), pressKnob, ByKnob(-1))
	AreLines(t, []*emu.Picture{seen[1], seen[3], seen[6]}, Line("Key Debounce", "7 ms"), Line("Power Off", "Band fade"), Line("RCLK Tune", "-10 Hz"))
	check.Equal(t, PageOf(t, seen[6]).Digit, 1)
	check.Equal(t, PageOf(t, seen[1]).Help, d.Page("Key Debounce").Help)
	check.Equal(t, d.Value("Key Debounce"), "7 ms")
}

const saveSettings = 0x0800FF44 // stock saves them when it is switched off

func TestFavoritesSurviveAPowerCycle(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	pinned(d, "Text Color", "License")
	before := d.Read(OurSaved, 0x58)
	d.Call(saveSettings)
	d.Write(OurSaved, make([]byte, 0x58))
	PowerOn(d.Head)
	check.Equal(t, d.Read(OurSaved, 0x58), before)
	check.Equal(t, namesOf(favorites(d)), []string{"Text Color", "License"})
}

func TestTheNewerSettingsSurviveAPowerCycle(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	for _, c := range []struct {
		name   string
		clicks int
	}{{"Dim After", 3}, {"Low Batt Power", 7}, {"Daylight", 1}, {"CW Focus", 1}, {"Stuck Key", 2}, {"TX Limit", -9}, {"Recenter", 2}, {"Contrast", 1}} {
		d.Set(c.name, c.clicks)
	}
	kept, first := d.Read(Newer, 8), d.Read(OurSaved, 0x80)
	check.Equal(t, kept[:6], []byte{1, 3, 7, 1, 0xB5, 0x21})
	d.Call(saveSettings)
	d.Write(Newer, make([]byte, 8))
	d.Write(OurSaved, make([]byte, 0x80))
	PowerOn(d.Head)
	check.Equal(t, d.Read(Newer, 8), kept)
	check.Equal(t, d.Read(OurSaved, 0x80), first)
	check.Equal(t, d.Read(0x0803E5B4, 0x24C), slices.Repeat([]byte{0xFF}, 0x24C)) // and nothing beyond them is written
}

func TestAfterAnOlderFirmwareTheyAreAsUsual(t *testing.T) {
	t.Parallel()
	for _, left := range []byte{0xFF, 0} {
		d := NewSaved(t)
		d.Write(0x0803E400+0x80, slices.Repeat([]byte{left}, 8))
		PowerOn(d.Head)
		for name, want := range map[string]string{"Daylight": "Off", "Dim After": "Off", "Low Batt Power": "Off", "CW Focus": "Off", "Recenter": "Off",
			"Stuck Key": "10 s", "TX Limit": "10 min"} {
			check.Equal(t, d.Value(name), want, name)
		}
	}
}

const (
	versionPlace = 37 // "Version", in the order of topics.h
	noLongerUsed = 77 // a page that is gone
	mostPinned   = 76
)

func TestAllOfThemCanBePinned(t *testing.T) {
	t.Parallel()
	names := slices.Clone(lineNames)
	slices.Reverse(names)
	names = names[21:] // all but the last 21, because there is room for 76
	check.Equal(t, []int{len(names), len(lineNames)}, []int{mostPinned, 97})
	d := NewSaved(t)
	pinned(d, names...)
	seen := d.In("Favorites", Times(len(names), ByDial(1))...)
	check.Equal(t, Map(seen, func(p *emu.Picture) string { return Marked(t, p).Name }), append(slices.Clone(names), names[len(names)-1]))
	different := func(count int) []byte {
		places := d.Read(Favorites, count)
		slices.Sort(places)
		return slices.Compact(places)
	}
	places := different(mostPinned)
	check.Equal(t, len(places), mostPinned)
	for _, n := range places {
		check.That(t, n > 0 && n < 99 && n != versionPlace && n != noLongerUsed, "%d is pinned", n)
	}
	pinned(d, "Version") // nothing happens, and nothing behind them changes
	check.Equal(t, different(mostPinned), places)
	check.That(t, !slices.Contains(d.Read(Favorites, 80), versionPlace), "it is pinned, too")
}

func TestDamagedFavorites(t *testing.T) {
	t.Parallel()
	filled := func(with byte, first ...byte) []byte {
		return append(first, slices.Repeat([]byte{with}, mostPinned-len(first))...)
	}
	count := byte(len(lineNames))
	for n, c := range []struct {
		junk []byte
		want []string
	}{{filled(0xFF), []string{}}, {filled(0), []string{}}, {filled(0xFF, 0xEE, 1, 0xFF, 0, 2), []string{"Filter Mode", "Digital NR"}}, {filled(0x7F), []string{}},
		{filled(0xFF, count+2, count+1, noLongerUsed, 0), []string{"FM Deviation"}}} {
		check.Each(t, n, func(t *testing.T) {
			d := NewSaved(t)
			d.Write(Favorites, c.junk)
			check.Equal(t, namesOf(PageOf(t, d.System(stay, ok, Close)[1])), c.want)
			pinned(d, "License")
			check.Equal(t, namesOf(favorites(d)), append(slices.Clone(c.want), "License"))
			free := mostPinned - 1 - len(c.want)
			check.Equal(t, d.Read(Favorites+len(c.want)+1, free), make([]byte, free))
		})
	}
}
