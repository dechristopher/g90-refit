package firmware

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"sort"
)

// branch is the four bytes of bl (link) or b.w from src to dst.
func branch(src, dst int, link bool) ([]byte, error) {
	off := dst&^1 - (src + 4)
	if off < -(1<<24) || off >= 1<<24 {
		return nil, fmt.Errorf("branch from %#x to %#x is out of range", src, dst)
	}
	s, i1, i2 := off>>24&1, off>>23&1, off>>22&1
	second := 0x9000
	if link {
		second = 0xD000
	}
	second |= (^(i1^s)&1)<<13 | (^(i2^s)&1)<<11 | off>>1&0x7FF
	out := binary.LittleEndian.AppendUint16(nil, uint16(0xF000|s<<10|off>>12&0x3FF))
	return binary.LittleEndian.AppendUint16(out, uint16(second)), nil
}

// linker puts one hook after the other behind an image, and knows what is there.
//
// In a unit that folds nothing is there twice. Before a string or a table gets a place of its own, we look whether the same bytes are anywhere in the
// image, which can be in Xiegu's part: they have an "Off", too. And a function that is the same as one of an earlier hook, down to the addresses
// that it uses, is that one. Many hooks have the same few helpers, so this happens a lot.
type linker struct {
	out     []byte
	unit    Unit
	known   map[string]uint32 // addresses of symbols. Odd for a function: that tells a Cortex-M that it is Thumb
	there   map[string]int    // where a function, or a table with addresses, with this signature is
	counted []found           // what was found instead of added, for check()
	changed []change          // what the sites of all patches change
	names   map[string]int    // the same in functions of ours: how many bytes. add() knows where they are
}

type found struct {
	address int
	data    []byte
}

type change struct{ from, to int } // offsets in the image

func newLinker(image []byte, patches []Patch) (*linker, error) {
	unit, err := UnitOf(image)
	if err != nil {
		return nil, err
	}
	l := &linker{out: bytes.Clone(image), unit: unit, known: map[string]uint32{}, there: map[string]int{}, names: map[string]int{}}
	maps.Copy(l.known, units[unit].knows)
	for _, patch := range patches {
		for _, s := range patch.Sites {
			if s.function != "" {
				l.names[s.function] = len(s.old)
			} else {
				l.changed = append(l.changed, change{s.address - Base, s.address - Base + len(s.old)})
			}
		}
	}
	return l, nil
}

// add puts what is new in an object file at the end. It returns the addresses of its symbols. path: its source, for what it says about mistakes.
func (l *linker) add(path string, object []byte) (map[string]uint32, error) {
	folds := units[l.unit].folds
	pieces, err := takeApart(path, object, l.known, folds)
	if err != nil {
		return nil, err
	}
	var texts []*piece
	for _, p := range pieces {
		if isPacked(p) {
			texts = append(texts, p)
		}
	}
	if texts != nil {
		table, err := packTexts(texts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		pieces = append(pieces, &piece{data: table, align: 1})
		for _, p := range pieces {
			for i := range p.needs {
				if p.needs[i].what.piece == isPairTable {
					p.needs[i].what = target{len(pieces) - 1, 0}
				}
			}
		}
	}
	twins := map[int]int{}
	if folds {
		twins = l.fold(pieces)
	}
	var fresh []*piece
	for n, p := range pieces {
		if _, twin := twins[n]; p.address == 0 && !twin {
			fresh = append(fresh, p)
		}
	}
	l.place(slices.Clone(fresh), folds)
	for twin, first := range twins {
		pieces[twin].address = pieces[first].address
	}
	for _, p := range fresh {
		if err := l.fillIn(path, pieces, p); err != nil {
			return nil, err
		}
		if signature := l.signature(pieces, p, nil); folds && signature != "" {
			if _, ok := l.there[signature]; !ok {
				l.there[signature] = p.address
			}
		}
	}
	names := map[string]uint32{}
	for _, p := range pieces {
		for _, n := range p.names {
			names[n.name] = uint32(p.address + n.offset)
		}
	}
	for name, address := range names {
		if _, ok := l.known[name]; ok { // those behind this one would get the wrong one without a word
			return nil, fmt.Errorf("%s: another patch has a function %s, too", path, name)
		}
		if size, ok := l.names[name]; ok {
			at := int(address) - 1 - Base
			l.changed = append(l.changed, change{at, at + size})
		}
	}
	maps.Copy(l.known, names)
	return names, nil
}

// ---- leaving out what is there ----

// find says where these bytes are in the image, but not where a patch changes something. 0 if they are nowhere.
func (l *linker) find(data []byte, align int) int {
	for from := 0; ; {
		at := bytes.Index(l.out[from:], data)
		if at < 0 {
			return 0
		}
		at += from
		if (Base+at)%align == 0 && !slices.ContainsFunc(l.changed, func(c change) bool { return c.from < at+len(data) && at < c.to }) {
			return Base + at
		}
		from = at + 1
	}
}

// signature is all that makes a piece what it is: its bytes, and what it needs. A piece without an address stands for itself by its number. Empty if a
// patch will change it, for then it is only the same as another one until that happens.
func (l *linker) signature(pieces []*piece, p *piece, twins map[int]int) string {
	for _, n := range p.names {
		if _, ok := l.names[n.name]; ok {
			return ""
		}
	}
	needs := slices.Clone(p.needs)
	for i := range needs {
		what := &needs[i].what
		if what.piece < 0 {
			continue
		}
		if first, ok := twins[what.piece]; ok {
			what.piece = first
		}
		if address := pieces[what.piece].address; address != 0 {
			*what = target{isAddress, address + what.offset}
		}
	}
	return fmt.Sprintf("%t %d %x %v", p.code, p.align, p.data, needs)
}

// fold gives those pieces their address that are in the image already. It returns for others the number of an earlier one that is the same.
func (l *linker) fold(pieces []*piece) map[int]int {
	for _, p := range pieces {
		if !p.code && len(p.needs) == 0 {
			if p.address = l.find(p.data, p.align); p.address != 0 {
				l.counted = append(l.counted, found{p.address, bytes.Clone(p.data)})
			}
		}
	}
	twins := map[int]int{}
	for again := true; again; { // what is found can make the next ones the same
		again = false
		first := map[string]int{}
		for n, p := range pieces {
			if _, twin := twins[n]; p.address != 0 || twin {
				continue
			}
			signature := l.signature(pieces, p, twins)
			if signature == "" {
				continue
			}
			if at, ok := l.there[signature]; ok {
				p.address, again = at, true
			} else if earlier, ok := first[signature]; ok {
				twins[n], again = earlier, true
			} else {
				first[signature] = n
			}
		}
	}
	return twins
}

// check is for the very end: is everything still there that was found instead of added?
func (l *linker) check() error {
	for _, f := range l.counted {
		if at := f.address - Base; !bytes.Equal(l.out[at:at+len(f.data)], f.data) {
			return fmt.Errorf("a patch has changed %#x, where another one counts on %q", f.address, f.data[:min(40, len(f.data))])
		}
	}
	return nil
}

// ---- adding the rest ----

// place puts them at the end of the image. In any order: as they fit, so that hardly a byte is lost to their alignment.
func (l *linker) place(left []*piece, inAnyOrder bool) {
	for len(l.out)%units[l.unit].align != 0 {
		l.out = append(l.out, 0xFF)
	}
	if inAnyOrder {
		sort.SliceStable(left, func(a, b int) bool { return left[a].align > left[b].align })
	}
	for len(left) > 0 {
		end := Base + len(l.out)
		n := slices.IndexFunc(left, func(p *piece) bool { return end%p.align == 0 })
		if n < 0 || n > 0 && !inAnyOrder {
			l.out = append(l.out, 0xFF)
			continue
		}
		left[n].address = end
		l.out = append(l.out, left[n].data...)
		left = slices.Delete(left, n, n+1)
	}
}

// fillIn writes the addresses that this piece needs into the image.
func (l *linker) fillIn(path string, pieces []*piece, p *piece) error {
	for _, n := range p.needs {
		to := n.what.offset
		if n.what.piece >= 0 {
			to += pieces[n.what.piece].address
		}
		place := p.address + n.at
		at := l.out[place-Base:]
		switch n.kind {
		case elf.R_ARM_ABS32:
			binary.LittleEndian.PutUint32(at, uint32(to))
		case elf.R_ARM_THM_PC22, elf.R_ARM_THM_JUMP24: // the first is bl, THM_CALL in later standards
			link := n.kind == elf.R_ARM_THM_PC22
			if usual, _ := branch(0, 0, link); !bytes.Equal(at[:4], usual) { // the compiler leaves the usual -4 there
				return fmt.Errorf("%s: unexpected branch addend at %#x", path, place)
			}
			code, err := branch(place, to, link)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			copy(at, code)
		case elf.R_ARM_THM_MOVW_ABS_NC, elf.R_ARM_THM_MOVT_ABS:
			hi, lo := binary.LittleEndian.Uint16(at), binary.LittleEndian.Uint16(at[2:])
			if hi&0x40F != 0 || lo&0x70FF != 0 {
				return fmt.Errorf("%s: unexpected movw/movt addend at %#x", path, place)
			}
			v := uint32(to)
			if n.kind == elf.R_ARM_THM_MOVT_ABS {
				v >>= 16
			}
			binary.LittleEndian.PutUint16(at, hi|uint16(v>>12&15|v>>11&1<<10))
			binary.LittleEndian.PutUint16(at[2:], lo|uint16(v>>8&7<<12|v&255))
		default:
			return fmt.Errorf("%s: relocation type %v is not supported", path, n.kind)
		}
	}
	return nil
}
