package emu

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"math/rand/v2"
)

// Pages of the head's flash.
const (
	CallsignPage = 0x0803D800 + 0x800*iota
	SettingsPage
	WordsPage
	MessagesPage
	MemoriesPage
	flashEnd
)

// Erased is an empty page.
var Erased = bytes.Repeat([]byte{0xFF}, 0x800)

// Of saved-head: so many words have all settings, and then come so many changes.
const (
	SavedWords   = 292
	SavedChanges = 109
	FirstChange  = WordsPage + 4*294
)

const flashControl, flashLocked = 0x40022010, 0x80

// Always is as much power as one likes.
const Always = -1

// Flash is the head's, as strict as the real one, and with a power supply that can fail. A word has to be erased before, and the flash opened, but
// not twice.
type Flash struct {
	Power   float64      // so many pages can still be erased and words written. With half a one the last is only half done. Then nothing gets there any more
	Worn    map[int]bool // places where a word does not get to be what it should
	Erased  []int        // the pages that were
	Words   int          // how many were written
	Head    *Head
	open    bool
	garbage *rand.Rand
}

// Flash watches what the firmware of this head writes from now on.
func (h *Head) Flash() *Flash {
	f := &Flash{Power: Always, Worn: map[int]bool{}, Head: h, garbage: rand.New(rand.NewPCG(1, 2))}
	h.Put(flashControl, flashLocked)
	h.On(0x08005404, func() { f.opens(true) })
	h.On(0x0800541C, func() { f.opens(false) })
	h.OnFlash = f.write
	return f
}

// IsOpen says whether something could be written now.
func (f *Flash) IsOpen() bool { return f.open }

// Open is what stock's routine does, for a test of what happens meanwhile.
func (f *Flash) Open() { f.opens(true) }

func (f *Flash) opens(now bool) {
	if f.open == now {
		f.Head.T.Fatalf("the flash is opened or closed twice: %v", now)
	}
	f.open = now
	control := flashLocked
	if now {
		control = 0
	}
	f.Head.Put(flashControl, control)
}

func (f *Flash) write(at int, data []byte) {
	page := len(data) == len(Erased)
	if !f.open {
		f.Head.T.Fatalf("the flash is closed when something is written at %#x", at)
	}
	if !page && f.Power == Always && f.Head.Word(at) != -1 {
		f.Head.T.Fatalf("%#x is not erased", at)
	}
	if page {
		f.Erased = append(f.Erased, at)
	} else {
		f.Words++
	}
	switch {
	case f.Power == 0:
		return
	case f.Power > 0 && f.Power < 1:
		old := f.Head.Read(at, len(data))
		if page {
			for i := range old {
				old[i] |= byte(f.garbage.IntN(256))
			}
			data = old
		} else {
			data = append(bytes.Clone(data[:2]), old[2:]...)
		}
		f.Power = 0
	case f.Power > 0:
		f.Power--
	}
	if f.Worn[at] {
		data = Words(int(binary.LittleEndian.Uint32(data)) ^ 0x00100000)
	}
	f.Head.Write(at, data)
}

// Forget begins to count again.
func (f *Flash) Forget() { f.Erased, f.Words = nil, 0 }

// Pages are what is in the flash behind the program.
type Pages map[int][]byte

// Pages has them all.
func (h *Head) Pages() Pages {
	out := Pages{}
	for at := CallsignPage; at < flashEnd; at += 0x800 {
		out[at] = h.Read(at, 0x800)
	}
	return out
}

// PutPages puts them back.
func (h *Head) PutPages(pages Pages) {
	for at, data := range pages {
		h.Write(at, data)
	}
}

// Total is the check word that saved-head writes behind some words.
func Total(words []uint32) uint32 {
	out := uint32(0x53415645)
	for _, word := range words {
		out = bits.RotateLeft32(out, 5) ^ word
	}
	return out
}

// Saved is what is in the two pages of the settings.
type Saved struct {
	Log         []uint32 // all the words with their changes, or nil
	Number      uint32   // of the log
	Used, Count int      // so many places for changes are used, and so many changes are whole
	Page        int      // the number of the entry in stock's page, or -1
}

// Saved reads them.
func (p Pages) Saved() Saved {
	words := make([]uint32, 512)
	binary.Decode(p[WordsPage], binary.LittleEndian, words)
	var s Saved
	if words[SavedWords+1] == Total(words[:SavedWords+1]) {
		s.Log, s.Number = words[:SavedWords:SavedWords], words[SavedWords]
	}
	for n := range SavedChanges {
		key, word := words[294+2*n], words[295+2*n]
		if key&word != 0xFFFFFFFF {
			s.Used = n + 1
		}
		both := Total([]uint32{key & 0xFFFF, word})
		if s.Log == nil || key>>16 != (both^both>>16)&0xFFFF || key&0xFFFF > SavedWords {
			continue
		}
		s.Count++
		if key&0xFFFF == SavedWords {
			s.Number = word
		} else {
			s.Log[key&0xFFFF] = word
		}
	}
	entry := make([]uint32, 48)
	binary.Decode(p[SettingsPage][0x400:], binary.LittleEndian, entry)
	s.Page = -1
	if entry[47] == Total(entry[:47]) {
		s.Page = int(entry[46])
	}
	return s
}

// Part has some of the words, as bytes.
func (s Saved) Part(first, count int) []byte {
	out, _ := binary.Append(nil, binary.LittleEndian, s.Log[first:first+count])
	return out
}

// Saved is the same for a head that is running.
func (h *Head) Saved() Saved { return h.Pages().Saved() }
