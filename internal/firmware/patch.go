package firmware

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

// Patch is one folder of patches/.
type Patch struct {
	Dir   string
	Name  string
	Unit  Unit
	Base  string // SHA-256 of the file of Xiegu's that it is made for
	About string
	Src   string // hook.c, or nothing
	Sites []Site `toml:"site"`
}

// Site is a place in Xiegu's program that a patch changes. It has the bytes that are expected there, so a patch for another version of the firmware
// cannot do any harm. What replaces them is one of these, filled up with instructions that do nothing:
//
//	new = "..."     these bytes
//	bl = "name"     a call of this function
//	b = "name"      a jump to it
//	word = "name"   its address, in a table
type Site struct {
	Addr         any // where: a number, or the name of a function of an earlier patch
	Old, New     string
	BL, B, Word  string
	address      int
	function     string
	old, replace []byte
}

var nop = []byte{0x00, 0xBF}

// ReadPatch reads the patch.toml of a folder.
func ReadPatch(dir string) (Patch, error) {
	p := Patch{Dir: dir}
	path := filepath.Join(dir, "patch.toml")
	if _, err := toml.DecodeFile(path, &p); err != nil {
		return p, fmt.Errorf("%s: %w", path, err)
	}
	for i := range p.Sites {
		s := &p.Sites[i]
		switch where := s.Addr.(type) {
		case int64:
			s.address = int(where)
		case string:
			s.function = where
		default:
			return p, fmt.Errorf("%s: a site has no address", path)
		}
		var err error
		if s.old, err = hex.DecodeString(s.Old); err != nil {
			return p, fmt.Errorf("%s: %w", path, err)
		}
		if s.replace, err = hex.DecodeString(s.New); err != nil {
			return p, fmt.Errorf("%s: %w", path, err)
		}
	}
	return p, nil
}

// Address is where the site is, or 0 and the name of the function that it is in.
func (s Site) Address() (int, string) { return s.address, s.function }

// Size is how many bytes it changes.
func (s Site) Size() int { return len(s.old) }

// Target is the function that this site leads to.
func (s Site) Target() string { return s.BL + s.B + s.Word }

func (p Patch) source() string { return filepath.Join(p.Dir, p.Src) }

// ReadPatches reads several of them.
func ReadPatches(dirs ...string) ([]Patch, error) {
	var out []Patch
	for _, dir := range dirs {
		p, err := ReadPatch(dir)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Order is patches/order.toml: the names of the patches of each unit, in the order in which they are applied.
func (p Project) Order() (map[Unit][]string, error) {
	var order map[Unit][]string
	_, err := toml.DecodeFile(p.path("patches", "order.toml"), &order)
	return order, err
}

// Patches are those of a unit in this order: a patch can use the functions of those before it. Or only the named ones.
func (p Project) Patches(unit Unit, only ...string) ([]Patch, error) {
	if len(only) == 0 {
		order, err := p.Order()
		if err != nil {
			return nil, err
		}
		if only = order[unit]; only == nil {
			return nil, fmt.Errorf("order.toml has no unit %s", unit)
		}
	}
	dirs := make([]string, len(only))
	for i, name := range only {
		dirs[i] = p.path("patches", name)
	}
	return ReadPatches(dirs...)
}

// Combine applies patches to an image of Xiegu's. It returns the new image, and the addresses of the code that was added.
// source: for the Version page, a commit, or "local" and some digits.
//
// If two patches want to change the same byte, that is a mistake, and refused.
func (p Project) Combine(image []byte, patches []Patch, source string) ([]byte, map[string]uint32, error) {
	l, _, err := p.combine(image, patches, source)
	if err != nil {
		return nil, nil, err
	}
	return l.out, l.known, nil
}

// Part is what a patch adds to an image.
type Part struct {
	Patch
	Added     int      // bytes
	Functions []string // others can use and change them
	Needs     []string // what it uses of patches before it
}

// Measure builds a unit to see what each patch adds. It returns where the image ends, too.
func (p Project) Measure(unit Unit) (end int, parts []Part, err error) {
	patches, err := p.Patches(unit)
	if err != nil {
		return 0, nil, err
	}
	stock, err := p.Stock(patches)
	if err != nil {
		return 0, nil, err
	}
	l, parts, err := p.combine(stock.Image, patches, "local 000000") // as long as what a build says
	if err != nil {
		return 0, nil, err
	}
	return Base + len(l.out), parts, nil
}

func (p Project) combine(image []byte, patches []Patch, source string) (*linker, []Part, error) {
	l, err := newLinker(image, patches)
	if err != nil {
		return nil, nil, err
	}
	objects, err := p.compileAll(patches, l.unit, source)
	if err != nil {
		return nil, nil, err
	}
	var parts []Part
	taken := map[int]string{}
	for i, patch := range patches {
		names, part, before := map[string]uint32{}, Part{Patch: patch}, len(l.out)
		if patch.Src != "" {
			if names, err = l.add(patch.source(), objects[i]); err != nil {
				return nil, nil, err
			}
			part.Added, part.Functions = len(l.out)-before, slices.Sorted(maps.Keys(names))
			if part.Needs, err = missing(objects[i]); err != nil {
				return nil, nil, err
			}
		}
		for _, s := range patch.Sites {
			if err := l.change(patch.Name, s, names, image, taken); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", patch.Name, err)
			}
		}
		parts = append(parts, part)
	}
	if err := l.check(); err != nil {
		return nil, nil, err
	}
	l.out = filled(l.out)
	if end := Base + len(l.out); end > units[l.unit].limit {
		return nil, nil, fmt.Errorf("the image ends at %#x and runs into reserved flash, which begins at %#x", end, units[l.unit].limit)
	}
	return l, parts, nil
}

// change is for one site. names: the functions of its patch.
func (l *linker) change(patch string, s Site, names map[string]uint32, image []byte, taken map[int]string) error {
	address, now := s.address, image
	if s.function != "" { // of a patch before this one
		at, ok := l.known[s.function]
		if !ok {
			return fmt.Errorf("there is no function %s", s.function)
		}
		address, now = int(at&^1), l.out
	}
	fresh := bytes.Clone(s.replace)
	if name := s.Target(); name != "" {
		to, ok := names[name]
		if !ok {
			return fmt.Errorf("its source has no function %s", name)
		}
		if s.Word != "" {
			fresh = binary.LittleEndian.AppendUint32(nil, to)
		} else {
			var err error
			if fresh, err = branch(address, int(to), s.BL != ""); err != nil {
				return err
			}
		}
	}
	for len(fresh)+len(nop) <= len(s.old) {
		fresh = append(fresh, nop...)
	}
	at := address - Base
	if at < 0 || at+len(s.old) > len(now) || len(fresh) != len(s.old) || !bytes.Equal(now[at:at+len(s.old)], s.old) {
		holds := "nothing"
		if at >= 0 && at+len(s.old) <= len(now) {
			holds = fmt.Sprintf("%x", now[at:at+len(s.old)])
		}
		return fmt.Errorf("%#x holds %s, expected %s", address, holds, s.Old)
	}
	for i := range s.old {
		if other, ok := taken[at+i]; ok && other != patch {
			return fmt.Errorf("%s changes %#x, too", other, address+i)
		}
		taken[at+i] = patch
	}
	copy(l.out[at:], fresh)
	return nil
}
