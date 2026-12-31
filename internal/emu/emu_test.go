package emu

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dechristopher/g90-refit/internal/check"
)

const loop = 0x08001000 // where the bootloader is in a radio. Here that is empty

// failing is a test that goes wrong without the one around it doing so.
type failing struct {
	testing.TB
	why string
}

func (f *failing) Fatal(args ...any) {
	f.why = fmt.Sprint(args...)
	runtime.Goexit()
}

func (f *failing) Fatalf(format string, args ...any) { f.Fatal(fmt.Sprintf(format, args...)) }

func failure(t *testing.T, f func(t testing.TB)) string {
	try, done := &failing{TB: t}, make(chan bool)
	go func() {
		defer close(done)
		f(try)
	}()
	<-done
	return try.why
}

// endless is a head that never comes back, and does something every ms.
func endless(t testing.TB, every func(h *Head)) {
	h := NewHead(t, "head")
	h.Write(loop, []byte{0xFE, 0xE7})   // b .
	h.Write(loop+8, []byte{0x70, 0x47}) // bx lr
	h.Forget(loop, loop+12)
	h.Clock(func(int) { every(h) }, 0x2000B000, 1)
	h.Call(loop)
}

// limits are others for one test.
func limits(t *testing.T, memory int, time time.Duration) {
	m, l := mostMemory, longest
	mostMemory, longest = memory, time
	t.Cleanup(func() { mostMemory, longest = m, l })
}

// It fails, and says why, long before the computer has no memory left.
func TestATestCannotFillTheMemory(t *testing.T) {
	check.NeedsStock(t)
	limits(t, Memory()+100, time.Minute)
	var pictures []*Picture
	why := failure(t, func(t testing.TB) { endless(t, func(h *Head) { pictures = append(pictures, h.Look()) }) })
	if !strings.Contains(why, "MB") {
		t.Errorf("it says %q", why)
	}
	if mb := len(pictures) * 2 * HEIGHT * WIDTH >> 20; mb < 50 || mb > 700 {
		t.Errorf("after %d MB", mb)
	}
}

// Also when it is an interrupt that keeps it busy, over and over.
func TestATestCannotRunForever(t *testing.T) {
	check.NeedsStock(t)
	limits(t, mostMemory, time.Second)
	for _, nested := range []bool{false, true} {
		why := failure(t, func(t testing.TB) {
			endless(t, func(h *Head) {
				if nested {
					h.Interrupt(loop + 8)
				}
			})
		})
		if !strings.Contains(why, "more than 1s") {
			t.Errorf("nested %v: it says %q", nested, why)
		}
	}
}

func TestAFailureInAHookEndsTheTest(t *testing.T) {
	check.NeedsStock(t)
	why := failure(t, func(t testing.TB) { endless(t, func(h *Head) { h.T.Fatal("so it is") }) })
	if why != "so it is" {
		t.Errorf("it says %q", why)
	}
	h := NewHead(t, "head") // and the next one works
	h.Spectrum(make([]int, 160))
}

// Each one takes some MB, which are there again after its test.
func TestMachinesGoAway(t *testing.T) {
	for n := range 60 {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			h := NewHead(t, HeadPatches()...)
			h.Clock(func(int) {}, 0x2000B000, 1)
			h.Spectrum(make([]int, 160))
		})
	}
	if mb := Memory(); mb > 1000 {
		t.Errorf("%d MB", mb)
	}
}

// As in the radio: what it interrupts may have something on the stack.
func TestAnInterruptLeavesTheStackAlone(t *testing.T) {
	m := New(t, "main")
	m.Write(loop, []byte{0x30, 0xB5, 0x00, 0xBF, 0x30, 0xBD}) // push {r4, r5, lr}; nop; pop {r4, r5, pc}
	m.Forget(loop, loop+6)
	m.SetReg(R4, 0x1234)
	m.SetReg(R5, 0x5678)
	inside := false
	m.On(loop+2, func() {
		m.SetReg(R4, 1)
		m.SetReg(R5, 2)
		if !inside {
			inside = true
			m.Interrupt(loop)
		}
	})
	m.Call(loop)
	if m.Reg(R4) != 0x1234 || m.Reg(R5) != 0x5678 {
		t.Errorf("they are %#x and %#x", m.Reg(R4), m.Reg(R5))
	}
}
