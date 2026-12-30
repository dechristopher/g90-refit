package firmware

import (
	"bytes"
	"errors"
)

// The help of the menu is long, and English. In the source it is a string like any other, only with PACKED in front of it, which is a byte 1. In all
// such strings of a hook the linker takes the two letters that stand side by side most often and writes one byte from 0x80 on for them, then the
// next two, which can be such bytes themselves, and so on. The table with the pairs comes behind the texts, and the code finds it as text_pairs.
// How they are read again: patches/menu-head/hook.c, part_of().
const (
	packed    = 1 // how such a string begins. The byte itself does not go into the radio
	pairTable = "text_pairs"
	mostPairs = 128 // and part_of() has room for no more than so many inside one another:
	deepest   = 8
	apart     = '|' // stands between the parts of a text. It is never in a pair, so the parts can be counted without unpacking
	firstPair = 0x80
)

func isPacked(p *piece) bool { return p.text && p.data[0] == packed }

// packTexts packs these pieces, and returns the table: two bytes for each pair, the one for 0x80 first.
func packTexts(texts []*piece) ([]byte, error) {
	lines := make([][]byte, len(texts))
	for i, p := range texts {
		lines[i] = bytes.Clone(p.data[1 : len(p.data)-1])
		for _, c := range lines[i] {
			if c >= firstPair {
				return nil, errors.New("a packed text can only have ASCII letters")
			}
		}
	}
	var table []byte
	var depth [256]int
	for len(table) < 2*mostPairs {
		var seen [1 << 16]int
		for _, line := range lines {
			for i := 1; i < len(line); i++ {
				a, b := line[i-1], line[i]
				if a != apart && b != apart && max(depth[a], depth[b]) < deepest-1 {
					seen[int(a)<<8|int(b)]++
				}
			}
		}
		best := 0
		for pair, count := range seen {
			if count >= seen[best] {
				best = pair
			}
		}
		if seen[best] < 4 { // each one saves a byte, and the table needs two more
			break
		}
		pair, code := []byte{byte(best >> 8), byte(best)}, byte(firstPair+len(table)/2)
		depth[code] = 1 + max(depth[pair[0]], depth[pair[1]])
		table = append(table, pair...)
		for i := range lines {
			lines[i] = bytes.ReplaceAll(lines[i], pair, []byte{code})
		}
	}
	for i, p := range texts {
		p.data = append(lines[i], 0)
	}
	return table, nil
}
