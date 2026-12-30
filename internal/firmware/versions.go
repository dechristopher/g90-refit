package firmware

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// number: 0x199 is 1.99, and 0x1100 is 1.100.
func number(version uint64) string {
	digits := 8
	if version > 0xFFF {
		digits = 12
	}
	return fmt.Sprintf("%X.%X", version>>digits, version&(1<<digits-1))
}

var versionLine = regexp.MustCompile(`#define VERSION (\w+)`)

// VersionNumber is what patches/version.h says, as the units send it: 0x1154 is 1.154.
func (p Project) VersionNumber() (uint64, error) {
	text, err := os.ReadFile(p.path("patches", "version.h"))
	if err != nil {
		return 0, err
	}
	found := versionLine.FindSubmatch(text)
	if found == nil {
		return 0, errors.New("patches/version.h has no VERSION")
	}
	return strconv.ParseUint(string(found[1]), 0, 32)
}

// Version is the same for people.
func (p Project) Version() (string, error) {
	version, err := p.VersionNumber()
	return number(version), err
}

// FileName is that of an image with these patches. With all of a unit it is named after the version that it shows. Anything less is named after the
// stock file and its patches.
func (p Project) FileName(stock string, patches []Patch) (string, error) {
	order, err := p.Order()
	if err != nil {
		return "", err
	}
	var names []string
	for _, patch := range patches {
		names = append(names, patch.Name)
	}
	stem := strings.TrimSuffix(stock, filepath.Ext(stock))
	if sorted := slices.Sorted(slices.Values(names)); !slices.Equal(sorted, slices.Sorted(slices.Values(order[patches[0].Unit]))) {
		return stem + "_" + strings.Join(names, "+") + ".xgf", nil
	}
	version, err := p.Version()
	stem, _, _ = strings.Cut(stem, "_Fw_")
	return stem + "_v" + version + ".xgf", err
}

// Built is a file in build/.
type Built struct{ Major, Minor, Size int }

var builtName = regexp.MustCompile(`_v(\d+)\.(\d+)\.xgf$`)

// Versions are those of a unit in build/, oldest first.
func (p Project) Versions(unit Unit) ([]Built, error) {
	paths, err := filepath.Glob(p.path("build", units[unit].name+"_v*.xgf"))
	if err != nil {
		return nil, err
	}
	var out []Built
	for _, path := range paths {
		found := builtName.FindStringSubmatch(path)
		if found == nil {
			continue
		}
		file, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		major, _ := strconv.Atoi(found[1])
		minor, _ := strconv.Atoi(found[2])
		out = append(out, Built{major, minor, int(file.Size())})
	}
	slices.SortFunc(out, func(a, b Built) int { return cmp.Or(a.Major-b.Major, a.Minor-b.Minor) })
	return out, nil
}

// Thousands writes 209632 as 209,632.
func Thousands(n int) string {
	text := strconv.Itoa(n)
	from := 0
	if n < 0 {
		from = 1
	}
	for at := len(text) - 3; at > from; at -= 3 {
		text = text[:at] + "," + text[at:]
	}
	return text
}

// Signed is the same with a plus.
func Signed(n int) string {
	if n < 0 {
		return Thousands(n)
	}
	return "+" + Thousands(n)
}

// Room is what an image of this size leaves free.
func Room(unit Unit, size int) string {
	of := units[unit].limit - Base
	return fmt.Sprintf("%s (%.0f %%)", Thousands(of-size), 100*float64(of-size)/float64(of))
}

// Sizes has all versions in build/ as Markdown.
func (p Project) Sizes() (string, error) {
	var b strings.Builder
	b.WriteString(`# Firmware sizes

In bytes, made by ` + "`make sizes`" + `. An image is filled up to a multiple of 16. Free is what is left of the
flash that an image may use, from ` + "`0x08004000`" + ` on. After that come the settings and the CW messages in the head, and the
voice messages in the main unit. Since V1.144 the head's patches are compiled for size (` + "`-Oz`) instead of for speed (`-O2`" + `).
`)
	for _, unit := range []Unit{Head, Main} {
		title, u := map[Unit]string{Head: "Head unit", Main: "Main unit"}[unit], units[unit]
		file, err := os.Stat(p.path("firmware", "stock", u.name+"_Fw_V1.81.xgf"))
		if err != nil {
			return "", err
		}
		stock := int(file.Size())
		fmt.Fprintf(&b, "\n## %s: %s bytes, up to `0x%08x`\n\n| Version | Size | Change | More than stock | Free |\n|---|---:|---:|---:|---:|\n", title, Thousands(u.limit-Base), u.limit)
		fmt.Fprintf(&b, "| Stock V1.81 | %s | | | %s |\n", Thousands(stock), Room(unit, stock))
		built, err := p.Versions(unit)
		if err != nil {
			return "", err
		}
		before := stock
		for _, v := range built {
			fmt.Fprintf(&b, "| V%d.%d | %s | %s | %s | %s |\n", v.Major, v.Minor, Thousands(v.Size), Signed(v.Size-before), Signed(v.Size-stock), Room(unit, v.Size))
			before = v.Size
		}
	}
	return b.String(), nil
}

// The Version page shows it, and menu-head and version-main have it: a commit, or "local" and six digits
var sourceText = regexp.MustCompile(`([0-9a-f]{7,12}|local [0-9a-f]{6}|local), from V1\.81\x00`)

// SourceOf is what the Version page of this image says: a commit, "local" and some digits, or nothing for stock and for ours up to V1.131.
func SourceOf(image []byte) string {
	if found := sourceText.FindSubmatch(image); found != nil {
		return string(bytes.Clone(found[1]))
	}
	return ""
}
