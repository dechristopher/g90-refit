package firmware

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// piece is a part of an object file that can be anywhere: a function with its constants, a table, or a single string.
type piece struct {
	data    []byte
	align   int
	code    bool
	text    bool   // a string that ends with a 0
	names   []name // the global symbols in it
	needs   []need // places in it that need an address
	address int    // where it is, 0 until that is known
}

type name struct {
	name   string
	offset int // odd for a function: Thumb code
}

type need struct {
	at   int
	kind elf.R_ARM
	what target
}

// target is what a piece needs the address of: a place in another piece of the same object file, or an address.
type target struct {
	piece  int // its number, or isAddress, or isPairTable
	offset int // in the piece; or the address
}

const (
	isAddress   = -1
	isPairTable = -2 // the linker makes it: texts.go
)

const exceptions elf.SectionType = 0x70000001 // SHT_ARM_EXIDX, which debug/elf does not have

const stockName = "stock_" // stock_0x0800a465 is what is at this address in Xiegu's part: patches/direct.h

// spot is where a piece begins in its section.
type spot struct{ offset, piece int }

// takeApart makes pieces of an object file. known: the addresses of all that is there already. folds: whether the linker will look for pieces that
// are there already. Then each string is one, for the others may be new.
func takeApart(path string, object []byte, known map[string]uint32, folds bool) ([]*piece, error) {
	fail := func(format string, args ...any) ([]*piece, error) {
		return nil, fmt.Errorf(path+": "+format, args...)
	}
	file, err := elf.NewFile(bytes.NewReader(object))
	if err != nil {
		return fail("%w", err)
	}

	// 1. the pieces: a section, or a string of one that only has strings
	var pieces []*piece
	where := map[int][]spot{} // number of a section: its pieces
	for i, s := range file.Sections {
		if s.Flags&elf.SHF_ALLOC == 0 || s.Size == 0 || s.Type == exceptions {
			continue
		}
		if s.Flags&elf.SHF_WRITE != 0 || s.Type != elf.SHT_PROGBITS {
			return fail("writable data in %s; use an explicit RAM address instead", s.Name)
		}
		data, err := s.Data()
		if err != nil {
			return fail("%w", err)
		}
		texts, parts := folds && s.Flags&elf.SHF_STRINGS != 0, [][]byte{data}
		if texts {
			parts = bytes.SplitAfter(data, []byte{0})
			parts = parts[:len(parts)-1] // what comes after the last 0 is nothing
		}
		offset := 0
		for _, part := range parts {
			where[i] = append(where[i], spot{offset, len(pieces)})
			pieces = append(pieces, &piece{data: bytes.Clone(part), align: max(int(s.Addralign), 1), code: s.Flags&elf.SHF_EXECINSTR != 0, text: texts})
			offset += len(part)
		}
	}
	find := func(section, offset int) target {
		spots := where[section]
		n := sort.Search(len(spots), func(i int) bool { return spots[i].offset > offset }) - 1
		return target{spots[n].piece, offset - spots[n].offset}
	}

	// 2. the names that later patches may use or change
	symbols, err := file.Symbols()
	if err != nil {
		return fail("%w", err)
	}
	isOurs := func(s elf.Symbol) bool { return where[int(s.Section)] != nil }
	for _, s := range symbols {
		if elf.ST_BIND(s.Info) != elf.STB_LOCAL && isOurs(s) {
			at := find(int(s.Section), int(s.Value&^1))
			pieces[at.piece].names = append(pieces[at.piece].names, name{s.Name, at.offset | int(s.Value&1)})
		}
	}
	// what an entry with this symbol needs the address of
	meant := func(s elf.Symbol, value int) (target, error) {
		if isOurs(s) {
			at := find(int(s.Section), value&^1)
			if value&1 == 1 && pieces[at.piece].code {
				return target{at.piece, at.offset | 1}, nil
			}
			return find(int(s.Section), value), nil
		}
		if s.Name == pairTable {
			return target{isPairTable, 0}, nil
		}
		if text, ok := strings.CutPrefix(s.Name, stockName); ok {
			address, err := strconv.ParseUint(text, 0, 32)
			return target{isAddress, int(address) + value}, err
		}
		address, ok := known[s.Name]
		if !ok {
			return target{}, fmt.Errorf("undefined symbol %s; is it in a patch that has to come before this one?", s.Name)
		}
		return target{isAddress, int(address) + value}, nil
	}

	// 3. the places in the pieces that need an address
	for _, s := range file.Sections {
		if s.Type == elf.SHT_RELA {
			return fail("unexpected RELA relocations")
		}
		if s.Type != elf.SHT_REL || where[int(s.Info)] == nil { // Info: the section that these are for
			continue
		}
		data, err := s.Data()
		if err != nil {
			return fail("%w", err)
		}
		for ; len(data) >= 8; data = data[8:] {
			place, info := binary.LittleEndian.Uint32(data), binary.LittleEndian.Uint32(data[4:])
			symbol, kind, at := symbols[elf.R_SYM32(info)-1], elf.R_ARM(elf.R_TYPE32(info)), find(int(s.Info), int(place))
			p, value := pieces[at.piece], int(symbol.Value)
			if kind == elf.R_ARM_ABS32 { // it may point behind the symbol: how far is written where the address will be
				value += int(int32(binary.LittleEndian.Uint32(p.data[at.offset:])))
				binary.LittleEndian.PutUint32(p.data[at.offset:], 0)
			}
			what, err := meant(symbol, value)
			if err != nil {
				return fail("%w", err)
			}
			p.needs = append(p.needs, need{at.offset, kind, what})
		}
	}
	return pieces, nil
}

// missing has the names that an object file uses and does not have.
func missing(object []byte) (out []string, err error) {
	file, err := elf.NewFile(bytes.NewReader(object))
	if err != nil {
		return nil, err
	}
	symbols, err := file.Symbols()
	for _, s := range symbols {
		if s.Section == elf.SHN_UNDEF {
			out = append(out, s.Name)
		}
	}
	return out, err
}
