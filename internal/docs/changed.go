package docs

import (
	"cmp"
	"regexp"
	"slices"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

// ChangedInUnit is where the patches of a unit change Xiegu's program, for the page of the flasher: the places, and nothing of what is there.
type ChangedInUnit struct {
	Name    string      `json:"name"`
	Size    int         `json:"size"`    // bytes in the program
	Patches [][2]string `json:"patches"` // name, and what it does
	Sites   [][3]int    `json:"sites"`   // where, how many bytes, and by which of the patches
}

// order is what the rest of the words about a patch is about: which others it needs, and before or after which it goes.
var order = regexp.MustCompile(` (Needs|Goes) .*$`)

// Changed reads the patches of both units. What one patch changes in the code of another is not a change of Xiegu's.
func (d *Docs) Changed() (out []ChangedInUnit, err error) {
	for _, unit := range []firmware.Unit{firmware.Main, firmware.Head} {
		patches, err := d.Project.Patches(unit)
		if err != nil {
			return nil, err
		}
		stock, err := d.Project.Stock(patches)
		if err != nil {
			return nil, err
		}
		u := ChangedInUnit{Name: string(unit), Size: len(stock.Image)}
		for _, p := range patches {
			for _, s := range p.Sites {
				at, inside := s.Address()
				if inside != "" {
					continue
				}
				if n := len(u.Patches); n == 0 || u.Patches[n-1][0] != p.Name {
					u.Patches = append(u.Patches, [2]string{p.Name, order.ReplaceAllString(p.About, "")})
				}
				u.Sites = append(u.Sites, [3]int{at - firmware.Base, s.Size(), len(u.Patches) - 1})
			}
		}
		slices.SortFunc(u.Sites, func(a, b [3]int) int { return cmp.Compare(a[0], b[0]) })
		out = append(out, u)
	}
	return out, nil
}
