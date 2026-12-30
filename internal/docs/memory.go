// Package docs makes the parts of docs/ that come from the sources: memory.md and patches.md, and the maps and diagrams in docs/images.
// The command cmd/docs writes them.
package docs

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

// Region is a part of a memory that belongs to somebody.
type Region struct {
	Start, End int
	Owners     []string // patches, or one of NotPatches
	What       string
	Sometimes  bool // it is only in use at certain times
}

// NotPatches are the other owners that a region can have.
var NotPatches = []string{"Xiegu", "Refit", "bootloader", "stack", "free"}

func (r Region) size() int    { return r.End - r.Start }
func (r Region) free() bool   { return r.Owners[0] == "free" }
func (r Region) name() string { return r.Owners[0] }

// Is tells whether nobody but this one has it.
func (r Region) Is(owner string) bool { return len(r.Owners) == 1 && r.Owners[0] == owner }

// Memory is one of the memories of a unit, from its first to its last address.
type Memory struct {
	Unit    firmware.Unit
	Kind    string // flash, ram or ccm
	Name    string
	Regions []Region
}

// Docs has all that the pages are made of.
type Docs struct {
	Project  firmware.Project
	Memories []Memory
	Patches  map[firmware.Unit][]firmware.Part
}

var kinds = []struct {
	unit firmware.Unit
	kind string
}{{firmware.Head, "flash"}, {firmware.Head, "ram"}, {firmware.Main, "flash"}, {firmware.Main, "ram"}, {firmware.Main, "ccm"}}

// Read reads docs/memory.toml, and builds both units to see how large each patch is.
func Read(p firmware.Project) (*Docs, error) {
	var file map[firmware.Unit]map[string]struct {
		Name    string
		From    int
		Regions []struct {
			To, Owner any
			What      string
			Sometimes bool
		}
	}
	path := filepath.Join(p.Root, "docs", "memory.toml")
	if _, err := toml.DecodeFile(path, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	d := &Docs{Project: p, Patches: map[firmware.Unit][]firmware.Part{}}
	ends := map[firmware.Unit]int{}
	for _, unit := range []firmware.Unit{firmware.Head, firmware.Main} {
		var err error
		if ends[unit], d.Patches[unit], err = p.Measure(unit); err != nil {
			return nil, err
		}
	}
	for _, k := range kinds {
		table := file[k.unit][k.kind]
		m := Memory{Unit: k.unit, Kind: k.kind, Name: table.Name}
		start := table.From
		for _, r := range table.Regions {
			region := Region{Start: start, What: r.What, Sometimes: r.Sometimes}
			switch to := r.To.(type) {
			case int64:
				region.End = int(to)
			case string: // "end"
				region.End = ends[k.unit]
			}
			switch owner := r.Owner.(type) {
			case string:
				region.Owners = []string{owner}
			case []any:
				for _, one := range owner {
					region.Owners = append(region.Owners, fmt.Sprint(one))
				}
			}
			if region.End == 0 || region.Owners == nil {
				return nil, fmt.Errorf("%s: the region at %#x of %s.%s needs both \"to\" and \"owner\"", path, start, k.unit, k.kind)
			}
			m.Regions = append(m.Regions, region)
			start = region.End
		}
		d.Memories = append(d.Memories, m)
	}
	return d, nil
}

// Regions are those of one memory.
func (d *Docs) Regions(unit firmware.Unit, kind string) []Region {
	n := slices.IndexFunc(d.Memories, func(m Memory) bool { return m.Unit == unit && m.Kind == kind })
	return d.Memories[n].Regions
}
