package power

import (
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// A fault of the processor. Stock stands still then, and the radio only comes back without DC.

const restart = 0xE000ED0C

// supply follows the pin that holds the supply of the radio, PB8, as stock's own code switches it.
type supply struct{ *emu.Machine }

const portB, pin8 = 0x40020400, 1 << 8

func newSupply(t *testing.T, patches ...string) supply {
	t.Helper()
	s := supply{emu.New(t, patches...)}
	s.OnWrite(portB+0x18, portB+0x1B, func(at, _, value int) { // the lower half sets what goes out, and the upper half clears it
		if at == portB+0x18 {
			s.PutHalf(portB+0x14, s.Half(portB+0x14)|value&0xFFFF)
		} else {
			s.PutHalf(portB+0x14, s.Half(portB+0x14)&^value)
		}
	})
	s.Call(0x0800B360) // the first thing that stock does when it starts
	check.That(t, s.on(), "nothing holds the supply")
	return s
}

func (s supply) on() bool { return s.Half(portB+0x14)&pin8 != 0 }
func (s supply) cut()     { s.Enter(); s.RunCode(0x0800C4C0, 0x0800C4CA) }

// fails is what the unit does after one: so often it starts again. Otherwise it stands still.
func fails(t *testing.T, m *emu.Machine) (starts int) {
	t.Helper()
	still, last := 0, 0
	m.OnAll(m.Address("start_again")&^1, m.Address("start_again")&^1+0x40, func(at int) {
		if still++; at != last {
			still, last = 0, at
		}
		if still > 1000 {
			m.Halt()
		}
	})
	m.OnWrite(restart, restart+3, func(_, _, value int) {
		check.Equal(t, value, 0x05FA0004)
		starts++
		m.Halt()
	})
	m.Enter()
	m.SetReg(emu.SP, 0x10)                         // the stack may be what is wrong
	m.Go(m.Word(firmware.Base+4*3)&^1, m.Leaves()) // where the processor goes then
	return starts
}

func TestAFaultOfTheMainUnit(t *testing.T) {
	const from, stack, size = 0x2000DB30, 0x2002F800, 0x800
	m := newSupply(t, emu.MainPatches()...)
	full := slices.Repeat([]byte{0x5A}, stack-from+size)
	m.Write(from, full)
	check.Equal(t, fails(t, m.Machine), 1)
	check.That(t, slices.Equal(m.Read(from, stack-from), make([]byte, stack-from)), "it remembers what was going on")
	check.Equal(t, m.Read(stack, size), full[:size])
}

// Stock goes on while the voltage falls, and the processor fails at the end. If it started again, it would switch the supply on again. That is the
// likely reason why the owner's radio did not go off all the way: one still heard it, and the light of the microphone was on.
func TestAFaultAfterTheSupplyIsCut(t *testing.T) {
	m := newSupply(t, emu.MainPatches()...)
	m.cut()
	check.That(t, !m.on(), "the supply is not cut")
	check.Equal(t, fails(t, m.Machine), 0)
	check.That(t, !m.on(), "it is on again")
}

func TestAFaultOfTheHead(t *testing.T) {
	check.Equal(t, fails(t, emu.New(t, emu.HeadPatches()...)), 1)
}
