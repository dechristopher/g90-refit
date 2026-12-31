package menu

import (
	"fmt"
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

func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return c == ' ' || c == '.' || c == ',' })
}

// source is a file of the patches without its comments.
func source(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(emu.Project().Root, "patches", name))
	if err != nil {
		t.Fatal(err)
	}
	return regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(text), "")
}

func texts(t *testing.T) string {
	return strings.NewReplacer(`" name "`, "A/B", `" name)`, `A/B")`).Replace(source(t, "menu-head/topics.h"))
}

var quoted = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

func TestEveryLineOfTheHelpFits(t *testing.T) {
	t.Parallel()
	code := regexp.MustCompile(`(?s)_Static_assert\(.*?;`).ReplaceAllString(texts(t), "")
	count := 0
	for _, found := range quoted.FindAllStringSubmatch(code, -1) {
		text := strings.TrimPrefix(found[1], "|")
		if text == "" {
			continue
		}
		count++
		lines := strings.Split(text, `\n`)
		check.That(t, len(lines) <= 3, "%q has too many lines", text)
		for _, line := range lines {
			check.That(t, len(line) > 0 && len(line) <= 26 && line == strings.TrimSpace(line), "%q does not fit", line)
		}
	}
	check.That(t, count > 150, "there are only %d texts", count)
}

// wordsOf is what the source says about each line: what it is good for, its button, what each choice does.
func wordsOf(t *testing.T) map[string][][]string {
	out := map[string][][]string{}
	for _, found := range regexp.MustCompile(`TEXT\(((?:"(?:[^"\\]|\\.)*"\s*)+)\)`).FindAllStringSubmatch(texts(t), -1) {
		text := ""
		for _, part := range quoted.FindAllStringSubmatch(found[1], -1) {
			text += part[1]
		}
		parts := strings.Split(text, "|")
		for _, part := range parts[1:] {
			out[parts[0]] = append(out[parts[0]], strings.Split(part, `\n`))
		}
	}
	return out
}

// choices are how many each line has with a text of its own.
var choices = map[string]int{"Filter Mode": 3, "Digital NR": 4, "Notch Follow": 2, "Sidetone": 3, "Decoder Style": 2, "Separate VFOs": 3, "Fast Dial": 4,
	"Band Stack": 2, "VFO Scroll": 4, "KNOB": 18, "VOL": 18, "MW": 18, "A/B": 18, "PRE": 18, "CMP": 18, "NB": 18, "F+PRE": 19, "F+VM": 19, "Mic F1": 5, "Mic F2": 5, "Power On": 5,
	"Power Off": 3, "Power Beep": 3, "Battery": 4, "AGC": 4, "PRE/ATT": 3, "Key Type": 3, "Side Jack": 3, "Iambic Mode": 2, "Break-In": 2, "Mic Input": 2}

func TestTheHelpOfEachLine(t *testing.T) {
	// First what it is for, then in green what this choice does, then in amber the button. And the same lines however one gets there.
	t.Parallel()
	inSource := wordsOf(t)
	tells := []string{"Filter Width", "Filter Center", "Filter Low", "Filter High", "CW Message"} // why not. The tests of the settings have more
	for _, name := range lineNames {
		check.Each(t, name, func(t *testing.T) {
			d, count := NewSaved(t), max(choices[name], 1)
			if count == 2 { // it stops at its ends
				d.Set(name, -1)
			}
			pictures := d.In(name, Acts(Times(count-1, ByKnob(1)), ByKnob(1-count))...)
			last := len(pictures) - 1
			equalPictures(t, pictures[0], pictures[last]) // nothing is left of what another choice has had to say
			pages := PagesOf(t, pictures[:last])
			purpose := Told(pages[0], emu.Light)
			check.That(t, len(purpose) > 0, "it does not say what it is for")
			seen := map[string]bool{}
			for _, p := range pages {
				check.Equal(t, Told(p, emu.Light), purpose)
				order := Map(p.Help, func(l emu.HelpLine) int { return slices.Index([]uint16{emu.Light, emu.Green, emu.Amber}, l.Ink) })
				check.That(t, slices.IsSorted(order) && order[0] >= 0, "the colors are in the order %v", order)
				green := Told(p, emu.Green)
				check.Equal(t, len(green) > 0, choices[name] > 0 || slices.Contains(tells, name))
				seen[strings.Join(green, " ")] = true
			}
			check.That(t, choices[name] == 0 || len(seen) == count, "there are only %d texts for %d choices", len(seen), count)
			said, ok := inSource[name]
			if !ok { // MW to NB: made by a macro
				check.Equal(t, purpose, []string{fmt.Sprintf("Hold %s for a second:", name)})
				return
			}
			check.Equal(t, purpose, said[0])
			for _, p := range pages {
				amber := Told(p, emu.Amber)
				if len(amber) == 0 || len(said) > 1 && slices.Equal(amber, said[1]) {
					continue
				}
				check.That(t, slices.ContainsFunc([]string{"Button: hold ", "VOL knob: hold, turn", "Filter knob: ", "Send it: hold "}, func(s string) bool { return strings.HasPrefix(amber[0], s) }),
					"in amber it says %q", amber)
			}
			if len(said) > 2 { // they are in the order of the source, from any one on
				each := said[2:]
				first := slices.IndexFunc(each, func(text []string) bool { return slices.Equal(text, Told(pages[0], emu.Green)) })
				check.That(t, first >= 0, "%q is not in the source", Told(pages[0], emu.Green))
				for n, p := range pages {
					check.Equal(t, Told(p, emu.Green), each[(first+n)%count])
				}
			}
		})
	}
}

func TestWhatTheKnobsAndButtonsDoIsToldInTheRightOrder(t *testing.T) {
	// The green line belongs to the choice beside it: a word of it, or of what it does.
	t.Parallel()
	for name, words := range map[string]map[string]string{
		"KNOB": {"Freq 100 kHz": "100 kHz", "Freq 10 kHz": "10 kHz", "Freq 1 kHz": "1 kHz", "RIT": "receiver", "XIT": "your signal", "Filter Width": "wide",
			"Filter Center": "sits", "Filter Low": "lowest", "Filter High": "highest", "Squelch": "silence", "Power": "power", "RF Gain": "sensitive",
			"Span": "scope", "Speed": "speed", "CW Tone": "pitch of", "CW Volume": "loudness", "Notch Pitch": "notch", "Mic Gain": "mic"},
		"MW": {"Break-In": "only practice", "Filter Mode": "filter", "Noise Blanker": "ticking", "Sideband": "USB", "Key Type": "paddle",
			"RIT/XIT": "both to 0", "Span Wide": "scope", "Notch": "four settings", "Notch On/Off": "cuts out", "Peak Filter": "stands out",
			"CW Auto Tune": "tunes to", "Digital NR": "hiss", "Auto Notch": "whistles in SSB", "CW Focus": "made for CW", "Split": "other VFO",
			"Daylight": "light screen", "Low Power": "low power", "Favorites": "favorites"},
		"Mic F1": {"PRE/ATT": "preamp", "Split": "other VFO", "NB": "ticking", "Compressor": "voice", "AGC": "volume"},
	} {
		check.Each(t, name, func(t *testing.T) {
			got := map[string]bool{}
			for _, p := range PagesOf(t, NewSaved(t).In(name, Times(len(words)-1, ByKnob(1))...)) {
				choice, green := p.Lines[p.At].Value, Told(p, emu.Green)
				got[choice] = true
				check.That(t, words[choice] != "" && strings.Contains(green[0], words[choice]), "%s: %q", choice, green)
			}
			check.Equal(t, len(got), len(words))
		})
	}
}

func textOf(p emu.Page) []string { return Map(p.Help, func(l emu.HelpLine) string { return l.Text }) }

func TestWhatBreakInDoesIsToldInTheWordsOfOtherRadios(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	pages := PagesOf(t, d.In("Break-In", ByKnob(-1)))
	check.Equal(t, textOf(pages[0]), []string{"Xiegu's QSK. When you key:", "you transmit", "Button: hold A/B"})
	check.Equal(t, textOf(pages[1]), []string{"Xiegu's QSK. When you key:", "practice. Hold PTT to send", "Button: hold A/B"})
	pages = PagesOf(t, d.In("BK Delay", ByKnob(-20), ByKnob(1))[1:])
	first, usual := pages[0].Help, pages[1].Help
	check.Equal(t, []int{len(first), len(usual)}, []int{3, 3})
	check.Equal(t, first[2], helpLine("0 ms is the closest to QSK", emu.Green))
	check.Equal(t, usual[2], helpLine("Button: KEY 5 times", emu.Amber))
}

func helpLine(text string, ink uint16) emu.HelpLine { return emu.HelpLine{Text: text, Ink: ink} }

func TestAValueBeyondItsEndIsShownAsTheLastOne(t *testing.T) {
	// Whatever is in the memory: no number that cannot be chosen, and no name from behind the list.
	t.Parallel()
	d := NewSaved(t)
	for _, at := range []int{0x3C, 8, 0x2D} {
		d.PutByte(Settings+at, 0xFF)
	}
	check.Equal(t, []string{d.Value("Speed"), d.Value("PRE/ATT"), d.Value("Squelch")}, []string{"50 WPM", "Attenuator", "9"})
}

func TestTheBatteryHelpHasTheLimitsThatCount(t *testing.T) {
	t.Parallel()
	limits := map[string]string{}
	for _, found := range regexp.MustCompile(`\{"([^"]+)", \{(\d+), (\d+), 0\}\}`).FindAllStringSubmatch(source(t, "voltage-head/hook.c"), -1) {
		amber, _ := strconv.Atoi(found[2])
		red, _ := strconv.Atoi(found[3])
		if amber > 0 {
			limits[found[1]] = fmt.Sprintf("amber %.1f V, red %.1f V", float64(amber)/10, float64(red)/10)
		}
	}
	check.Equal(t, len(limits), 3)
	for _, p := range PagesOf(t, NewSaved(t).In("Battery", ByKnob(1), ByKnob(1))) {
		check.Equal(t, p.Help[len(p.Help)-1].Text, limits[p.Lines[p.At].Value])
	}
}

func TestTheHelpKnowsWhichButtonDoesItNow(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	told := func(want string, names ...string) {
		t.Helper()
		for _, name := range names {
			check.Equal(t, d.Told(name, emu.Amber), want, name)
		}
	}
	told("Button: hold NB", "Notch", "Notch Pitch", "Notch Width", "Notch Follow")
	told("Button: hold CMP", "Peak Filter")
	told("Button: hold MW", "Filter Mode")
	told("", "Digital NR", "Auto Notch")
	d.Set("NB", -3)
	check.Equal(t, d.Value("NB"), "Key Type")
	told("", "Notch")
	d.Set("A/B", -6)
	check.Equal(t, d.Value("A/B"), "Auto Notch")
	told("Button: hold A/B", "Auto Notch")
	told("Shortcut: FUNC, hold PRE", "PRE")
	d.Set("MW", 7) // from Filter Mode on: this one turns the notch on and off, and the other lines are still where Notch leads to
	check.Equal(t, d.Value("MW"), "Notch On/Off")
	told("Button: hold MW", "Notch")
	told("", "Notch Pitch", "Filter Mode")
}
