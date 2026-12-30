package docs

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

// Command makes everything here again.
const Command = "go run ./cmd/docs maps"

const made = "<!-- Made by `" + Command + "` from docs/memory.toml and patches/. Change those, and run it again. -->\n"

// Pages are the files that go into docs/, by name.
func (d *Docs) Pages() map[string]string {
	return map[string]string{"memory.md": d.memoryPage(), "patches.md": d.patchesPage()}
}

func (r Region) owners() string {
	var out []string
	for _, owner := range r.Owners {
		if !slices.Contains(NotPatches, owner) {
			owner = "`" + owner + "`"
		}
		out = append(out, owner)
	}
	text := strings.Join(out, ", ")
	if r.Sometimes {
		text += " (at certain times)"
	}
	return text
}

func (d *Docs) memoryPage() string {
	lines := []string{made, "# Memory maps", "",
		"Who has which part of the memory, in both units. [architecture.md](architecture.md) explains how the parts work together.", "",
		"If your patch needs memory, take a free region in [memory.toml](memory.toml) and run `" + Command + "`. A test in `internal/docs` compares the table with the",
		"sources. It finds an address that nobody has claimed, and a structure that is larger than its region.", ""}
	for _, m := range d.Memories {
		lines = append(lines, "## "+m.Name, "")
		if picture := fmt.Sprintf("map-%s-%s", m.Unit, m.Kind); pictures[picture] != nil {
			lines = append(lines, fmt.Sprintf("![Map: %s](images/%s.svg)", strings.ToLower(m.Name), picture), "")
		}
		lines = append(lines, "| From | To | Size | Owner | What |", "|---|---|---:|---|---|")
		for _, r := range m.Regions {
			lines = append(lines, fmt.Sprintf("| `%#08x` | `%#08x` | %s | %s | %s |", r.Start, r.End-1, firmware.Thousands(r.size()), r.owners(), r.What))
		}
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (d *Docs) patchesPage() string {
	lines := []string{made, "# All patches", "",
		"In the order in which the build tool applies them. [architecture.md](architecture.md) explains the columns, and [findings.md](findings.md) describes what each patch does and how it was tested.", "",
		"- **Bytes:** what the patch adds behind the firmware. In the head, code and texts that an earlier patch has already are not added again, so a different order gives different numbers.",
		"- **Sites:** how many places it changes in Xiegu's firmware.",
		"- **Replaces:** functions of earlier patches that it replaces.",
		"- **Uses:** patches whose functions it calls. They must come before it."}
	for _, unit := range []struct {
		firmware.Unit
		name string
	}{{firmware.Head, "Head unit"}, {firmware.Main, "Main unit"}} {
		parts, all, home := d.Patches[unit.Unit], 0, map[string]string{} // home: the patch that has this function
		for _, p := range parts {
			all += p.Added
			for _, function := range p.Functions {
				home[function] = p.Name
			}
		}
		lines = append(lines, "", fmt.Sprintf("## %s: %d patches, %s bytes", unit.name, len(parts), firmware.Thousands(all)), "",
			"| Patch | Bytes | Sites | Replaces | Uses | Purpose |", "|---|---:|---:|---|---|---|")
		for _, p := range parts {
			sites, places, uses := 0, []string{}, map[string]bool{}
			for _, function := range p.Needs {
				if home[function] != "" {
					uses[home[function]] = true
				}
			}
			for _, s := range p.Sites {
				if _, function := s.Address(); function == "" {
					sites++
				} else if place := fmt.Sprintf("`%s` in %s", function, home[function]); !slices.Contains(places, place) {
					places = append(places, place)
				}
			}
			for _, s := range p.Sites {
				_, function := s.Address()
				delete(uses, home[function])
			}
			names := slices.SortedFunc(maps.Keys(uses), func(a, b string) int { return indexOf(parts, a) - indexOf(parts, b) })
			count := ""
			if sites > 0 {
				count = fmt.Sprint(sites)
			}
			lines = append(lines, fmt.Sprintf("| `%s` | %s | %s | %s | %s | %s |", p.Name, firmware.Thousands(p.Added), count, strings.Join(places, ", "),
				strings.Join(names, ", "), p.About))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func indexOf(parts []firmware.Part, name string) int {
	return slices.IndexFunc(parts, func(p firmware.Part) bool { return p.Name == name })
}
