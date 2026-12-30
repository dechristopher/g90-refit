package emu

import "bytes"

// Snapshot is all that a machine knows: its RAM, its hardware registers and those of the processor. Another machine with the same program can go on
// from there. That saves the start-up, which takes a second.
type Snapshot struct {
	ram       []byte
	hardware  map[int][]byte
	registers map[int]int
}

const (
	ramAt, ramSize = 0x20000000, 0x30000
	pageSize       = 0x1000
)

var kept = func() (out []int) {
	out = append(out, R0, R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12, SP, LR, XPSR, PRIMASK, FPSCR)
	for n := range 32 {
		out = append(out, S0+n)
	}
	return out
}()

// Snapshot takes one.
func (m *Machine) Snapshot() *Snapshot {
	s := &Snapshot{ram: m.Read(ramAt, ramSize), hardware: map[int][]byte{}, registers: map[int]int{}}
	nothing := make([]byte, pageSize)
	for _, base := range []int{0x40000000, 0xE0000000} {
		for at := base; at < base+0x100000; at += pageSize {
			if page := m.Read(at, pageSize); !bytes.Equal(page, nothing) {
				s.hardware[at] = page
			}
		}
	}
	for _, r := range kept {
		s.registers[r] = m.Reg(r)
	}
	return s
}

// Restore puts everything back.
func (m *Machine) Restore(s *Snapshot) {
	m.Write(ramAt, s.ram)
	for at, page := range s.hardware {
		m.Write(at, page)
	}
	for _, r := range kept {
		m.SetReg(r, s.registers[r])
	}
}
