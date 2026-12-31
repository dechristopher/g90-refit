package docs

import (
	"encoding/binary"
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
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// docs/memory.toml against the sources: who has which part of the memory. The maps in docs/ are made from it.

var here = sync.OnceValues(func() (*Docs, error) {
	p, err := firmware.Find(".")
	if err != nil {
		return nil, err
	}
	return Read(p)
})

func read(t testing.TB) *Docs {
	t.Helper()
	check.NeedsStock(t)
	d, err := here()
	check.That(t, err == nil, "%v", err)
	return d
}

func imageOfStock(t testing.TB, unit firmware.Unit) []byte {
	t.Helper()
	d := read(t)
	stock, err := d.Project.Stock([]firmware.Patch{d.Patches[unit][0].Patch})
	check.That(t, err == nil, "%v", err)
	return stock.Image
}

// ram is all RAM that a source for this unit can mean. In a header for both units an address can be the main unit's: the head has no memory there.
func (d *Docs) ram(unit firmware.Unit) []Region {
	out := slices.Clone(d.Regions(unit, "ram"))
	if unit == firmware.Head {
		out = append(out, after(d.Regions(firmware.Main, "ram"), out[len(out)-1].End)...)
	}
	return append(out, d.Regions(firmware.Main, "ccm")...)
}

func after(regions []Region, address int) (out []Region) {
	for _, r := range regions {
		if r.End > address {
			out = append(out, r)
		}
	}
	return out
}

func regionOf(t testing.TB, regions []Region, address int) Region {
	t.Helper()
	n := slices.IndexFunc(regions, func(r Region) bool { return r.Start <= address && address < r.End })
	check.That(t, n >= 0, "%#x is in no region", address)
	return regions[n]
}

var (
	comments  = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	includes  = regexp.MustCompile(`#include "([^"]+)"`)
	inRAM     = regexp.MustCompile(`\b0x(?:200[0-3][0-9a-fA-F]{4}|1000[0-9a-fA-F]{4})\b`)
	structure = regexp.MustCompile(`\(\(?(?:const )?(?:volatile )?struct (\w+) \*(?:const )?\)(0x[12]0[0-3][0-9a-fA-F]{5})`)
)

// sources of a patch, without comments, with every header that it includes.
func sources(t testing.TB, p firmware.Part) map[string]string {
	t.Helper()
	found := map[string]string{}
	for todo := []string{filepath.Join(p.Dir, p.Src)}; len(todo) > 0; todo = todo[1:] {
		path := todo[0]
		if _, ok := found[path]; ok {
			continue
		}
		text, err := os.ReadFile(path)
		check.That(t, err == nil, "%v", err)
		found[path] = comments.ReplaceAllString(string(text), "")
		for _, name := range includes.FindAllStringSubmatch(string(text), -1) {
			todo = append(todo, filepath.Join(filepath.Dir(path), name[1]))
		}
	}
	return found
}

func eachMemory(t *testing.T, f func(t *testing.T, m Memory)) {
	t.Helper()
	t.Parallel()
	for _, m := range read(t).Memories {
		check.Each(t, m.Name, func(t *testing.T) { f(t, m) })
	}
}

func eachPatch(t *testing.T, f func(t *testing.T, unit firmware.Unit, p firmware.Part)) {
	t.Helper()
	t.Parallel()
	for unit, parts := range read(t).Patches {
		check.That(t, len(parts) > 10, "%d patches", len(parts))
		for _, p := range parts {
			if p.Src != "" {
				check.Each(t, p.Name, func(t *testing.T) { f(t, unit, p) })
			}
		}
	}
}

// And end where the chip does. The names of the owners are those of patches of this unit.
func TestTheRegionsFollowEachOther(t *testing.T) {
	eachMemory(t, func(t *testing.T, m Memory) {
		ends := map[string]int{"head flash": 0x08040000, "head ram": 0x2000C000, "main flash": 0x08100000, "main ram": 0x20030000, "main ccm": 0x10010000}
		check.Equal(t, m.Regions[len(m.Regions)-1].End, ends[string(m.Unit)+" "+m.Kind], "the end")
		for n, r := range m.Regions {
			check.That(t, r.Start < r.End, "%#x is behind %#x", r.Start, r.End)
			check.That(t, n == 0 || m.Regions[n-1].End == r.Start, "a gap before %#x", r.Start)
			check.That(t, r.What != "" || r.Is("free"), "what is at %#x?", r.Start)
			for _, owner := range r.Owners {
				check.That(t, indexOf(read(t).Patches[m.Unit], owner) >= 0 || slices.Contains(NotPatches, owner) && len(r.Owners) == 1, "%s has %#x", owner, r.Start)
			}
		}
	})
}

func TestTheImageIsWhereTheMapHasIt(t *testing.T) {
	t.Parallel()
	d := read(t)
	for _, unit := range []firmware.Unit{firmware.Head, firmware.Main} {
		image, regions := imageOfStock(t, unit), d.Regions(unit, "flash")
		owned := func(owner string) Region { // the first one
			return regions[slices.IndexFunc(regions, func(r Region) bool { return r.Is(owner) })]
		}
		stock, ours, room := owned("Xiegu"), owned("Refit"), owned("free")
		check.Equal(t, []int{stock.Start, stock.End}, []int{firmware.Base, firmware.Base + len(image)}, "Xiegu's")
		check.That(t, ours.Start == stock.End && ours.End == room.Start && room.End == unit.Limit(), "ours is up to %#x, the room up to %#x", ours.End, room.End)
		ram := d.Regions(unit, "ram")
		check.Equal(t, int(binary.LittleEndian.Uint32(image)), ram[len(ram)-1].End, "where the stack begins")
		all := 0
		for _, p := range d.Patches[unit] {
			all += p.Added
		}
		check.Between(t, ours.size()-all, 0, 15, "bytes that no patch has added")
	}
}

// A new patch has to say in the table what it takes.
func TestNoAddressIsInMemoryThatNobodyHas(t *testing.T) {
	eachPatch(t, func(t *testing.T, unit firmware.Unit, p firmware.Part) {
		regions := read(t).ram(unit)
		for path, text := range sources(t, p) {
			for _, found := range inRAM.FindAllString(text, -1) {
				address, _ := strconv.ParseInt(found, 0, 64)
				if !slices.ContainsFunc(regions, func(r Region) bool { return r.Start == int(address) || r.End == int(address) }) {
					// the others are in a _Static_assert: up to here
					check.That(t, !regionOf(t, regions, int(address)).free(), "%s: nobody has %s", filepath.Base(path), found)
				}
			}
		}
	})
}

// And what a patch does not share in a header is in a region of its own, or in Xiegu's.
func TestEveryStructureFitsIntoItsRegion(t *testing.T) {
	eachPatch(t, func(t *testing.T, unit firmware.Unit, p firmware.Part) {
		code := fmt.Sprintf("#include %q\n", filepath.Join(p.Dir, p.Src))
		for path, text := range sources(t, p) {
			for _, found := range structure.FindAllStringSubmatch(text, -1) {
				address, _ := strconv.ParseInt(found[2], 0, 64)
				r, own := regionOf(t, read(t).ram(unit), int(address)), filepath.Dir(path) == p.Dir
				check.That(t, r.Is("Xiegu") || slices.Contains(r.Owners, p.Name) || !own && !r.free(), "struct %s at %s is in memory of %s", found[1], found[2], r.owners())
				code += fmt.Sprintf("_Static_assert(%s + sizeof(struct %s) <= %d, \"struct %[2]s at %[1]s ends behind its region\");\n", found[2], found[1], r.End)
			}
		}
		if strings.Contains(code, "_Static_assert") {
			err := firmware.CheckSource(code, unit)
			check.That(t, err == nil, "%v", err)
		}
	})
}

// Only the sizes may be those of an earlier version.
func TestTheTablesAreUpToDate(t *testing.T) {
	t.Parallel()
	numbers := regexp.MustCompile(`[\d,]*\d[\d,]*( bytes| \|)|0x08[0-9a-f]{6}|V[\d.]+`)
	d := read(t)
	for name, want := range d.Pages() {
		text, err := os.ReadFile(filepath.Join(d.Project.Root, "docs", name))
		check.That(t, err == nil, "%v", err)
		have, want := strings.Split(numbers.ReplaceAllString(string(text), "#$1"), "\n"), strings.Split(numbers.ReplaceAllString(want, "#$1"), "\n")
		check.Equal(t, len(have), len(want), "%s: lines. "+Command+" makes it again", name)
		for n := range want {
			check.Equal(t, have[n], want[n], "%s: "+Command+" makes it again", name)
		}
	}
}

// All of them can be drawn, in a card that is large enough, and none has a number that is none.
func TestThePictures(t *testing.T) {
	t.Parallel()
	d := read(t)
	page := d.Pages()["memory.md"]
	for name, svg := range d.Pictures() {
		file, err := os.ReadFile(filepath.Join(d.Project.Root, "docs/images", name))
		check.That(t, err == nil && strings.HasPrefix(string(file), "<svg "), "%s: %v", name, err)
		check.That(t, !strings.Contains(svg, "NaN") && !strings.Contains(svg, "Inf") && !strings.Contains(svg, "%!"), "%s has a wrong number", name)
		check.That(t, !strings.HasPrefix(name, "map-") || strings.Contains(page, "images/"+name), "%s is not in memory.md", name)
		height, _ := strconv.ParseFloat(regexp.MustCompile(` height="(\d+)"`).FindStringSubmatch(svg)[1], 64)
		for _, at := range regexp.MustCompile(`<(?:text|rect) x="([\d.-]+)" y="([\d.-]+)"`).FindAllStringSubmatch(svg, -1) {
			x, _ := strconv.ParseFloat(at[1], 64)
			y, _ := strconv.ParseFloat(at[2], 64)
			check.That(t, x >= edge-2 && x < width && y > 0 && y < height, "%s: something is at %s", name, at[1:])
		}
	}
}
