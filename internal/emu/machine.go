// Package emu runs the real V1.81 firmware routines, stock or patched, in a Cortex-M4 emulator. It proves logic, not behavior on a radio.
//
// It needs Unicorn (https://www.unicorn-engine.org), which is a C library.
package emu

/*
#cgo CFLAGS: -O2 -std=c11 -Wall -Wextra -Werror
#cgo pkg-config: unicorn
#include <stdlib.h>
#include "fast.h"
*/
import "C"

import (
	"encoding/binary"
	"fmt"
	"math"
	"runtime/cgo"
	"testing"
	"time"
	"unsafe"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

// stopAt is a place without code, to which a called routine returns.
const stopAt = 0x080FF000

// Settings is where the head has those that stock knows, too.
const Settings = 0x200057EC

// data: where the image has the first contents of the RAM, how much of it, and where the stack begins
var data = map[firmware.Unit][3]int{firmware.Main: {0x0802D4A8, 0x1674, 0x2002FF00}, firmware.Head: {0x08024078, 0x5B8, 0x2000BF00}}

// Registers for Reg and SetReg.
const (
	R0      = int(C.UC_ARM_REG_R0)
	R1      = int(C.UC_ARM_REG_R1)
	R2      = int(C.UC_ARM_REG_R2)
	R3      = int(C.UC_ARM_REG_R3)
	R4      = int(C.UC_ARM_REG_R4)
	R5      = int(C.UC_ARM_REG_R5)
	R6      = int(C.UC_ARM_REG_R6)
	R7      = int(C.UC_ARM_REG_R7)
	R8      = int(C.UC_ARM_REG_R8)
	R9      = int(C.UC_ARM_REG_R9)
	R10     = int(C.UC_ARM_REG_R10)
	R11     = int(C.UC_ARM_REG_R11)
	R12     = int(C.UC_ARM_REG_R12)
	SP      = int(C.UC_ARM_REG_SP)
	LR      = int(C.UC_ARM_REG_LR)
	PC      = int(C.UC_ARM_REG_PC)
	APSR    = int(C.UC_ARM_REG_APSR)
	XPSR    = int(C.UC_ARM_REG_XPSR)
	FPSCR   = int(C.UC_ARM_REG_FPSCR)
	PRIMASK = int(C.UC_ARM_REG_PRIMASK)
	S0      = int(C.UC_ARM_REG_S0)
)

// Machine is a unit of the radio, or its processor and its memory. All addresses, words and registers are just ints here. A word is signed.
type Machine struct {
	T     testing.TB
	Image []byte
	Stack int
	syms  map[string]uint32
	uc    *C.uc_engine
	end   *C.Stop
	shut  *C.Contacts
	runs  *C.uint32_t // a page of RAM that may hold code, or 0
	pages map[int]*page
	keep  []unsafe.Pointer
	calls []cgo.Handle
	since time.Time // when it began to run, or 0
	stuck string
}

// New is a machine with these patches, or with stock if the name is that of a unit. It is gone when the test is over.
func New(t testing.TB, names ...string) *Machine {
	t.Helper()
	made := Build(t, names...)
	m := &Machine{T: t, Image: made.Image, syms: made.Syms, pages: map[int]*page{}}
	where := data[made.Unit]
	load, size := where[0]-firmware.Base, where[1]
	m.Stack = where[2]
	m.must(C.start(&m.uc))
	t.Cleanup(m.close)
	for _, part := range [][2]int{{0, 0x10000}, {0x08000000, 0x100000}, {0x20000000, 0x30000}, {0x40000000, 0x100000}, {0xE0000000, 0x100000}} {
		m.Map(part[0], part[1])
	}
	m.Write(firmware.Base, m.Image)
	m.Write(0x20000000, m.Image[load:load+size])
	m.SetReg(int(C.UC_ARM_REG_FPEXC), 0x40000000)
	m.end, m.shut = own[C.Stop](m), own[C.Contacts](m)
	m.end.at = stopAt
	m.runs = own[C.uint32_t](m)
	m.must(C.memory_on(m.uc, unsafe.Pointer(m.runs)))
	m.must(C.stop_on(m.uc, m.end))
	m.must(C.forget_all(m.uc))
	return m
}

func (m *Machine) must(err C.int) {
	if err != 0 {
		m.T.Helper()
		m.T.Fatalf("emulator: %s", C.GoString(C.uc_strerror(C.uc_err(err))))
	}
}

// Map adds memory that can be read and written, and if it is below the RAM, run.
func (m *Machine) Map(at, size int) {
	rights := C.uint32_t(C.UC_PROT_ALL)
	if at > 0x08000000 {
		rights = C.UC_PROT_READ | C.UC_PROT_WRITE
	}
	m.must(C.int(C.uc_mem_map(m.uc, C.uint64_t(at), C.uint64_t(size), rights)))
}

// RunsIn allows code in this page of RAM. Anywhere else it is a mistake, and ends the test.
func (m *Machine) RunsIn(page int) {
	*m.runs = C.uint32_t(page)
	m.must(C.allow(m.uc, *m.runs))
}

// own is memory for something that C keeps an address of. It is there as long as the machine.
func own[T any](m *Machine) *T {
	var one T
	at := C.calloc(1, C.size_t(unsafe.Sizeof(one)))
	m.keep = append(m.keep, at)
	return (*T)(at)
}

func (m *Machine) handle(f any) C.uintptr_t {
	h := cgo.NewHandle(f)
	m.calls = append(m.calls, h)
	return C.uintptr_t(h)
}

func (m *Machine) close() {
	C.uc_close(m.uc)
	for _, at := range m.keep {
		C.free(at)
	}
	for _, h := range m.calls {
		h.Delete()
	}
	*m = Machine{T: m.T}
}

// ---- memory ----

// Write puts bytes there.
func (m *Machine) Write(at int, data []byte) {
	if len(data) == 0 {
		return
	}
	if p := m.pages[at&^0xFFF]; p != nil { // the test itself is not watched
		copy(unsafe.Slice((*byte)(&p.c.bytes[0]), 0x1000)[at&0xFFF:], data)
		return
	}
	m.must(C.int(C.uc_mem_write(m.uc, C.uint64_t(at), unsafe.Pointer(&data[0]), C.uint64_t(len(data)))))
}

// Read has so many bytes from there.
func (m *Machine) Read(at, size int) []byte {
	out := make([]byte, size)
	if size == 0 {
		return out
	}
	if p := m.pages[at&^0xFFF]; p != nil {
		copy(out, unsafe.Slice((*byte)(&p.c.bytes[0]), 0x1000)[at&0xFFF:])
		return out
	}
	m.must(C.int(C.uc_mem_read(m.uc, C.uint64_t(at), unsafe.Pointer(&out[0]), C.uint64_t(size))))
	return out
}

// Put writes words of 32 bits.
func (m *Machine) Put(at int, words ...int) { m.Write(at, Words(words...)) }

// PutHalf writes some of 16 bits.
func (m *Machine) PutHalf(at int, values ...int) { m.Write(at, Halves(values...)) }

// PutByte writes some of 8 bits.
func (m *Machine) PutByte(at int, values ...int) { m.Write(at, Bytes(values...)) }

// PutFloat writes some of 32 bits.
func (m *Machine) PutFloat(at int, values ...float64) { m.Write(at, Floats(values...)) }

// Word is one of 32 bits, with its sign.
func (m *Machine) Word(at int) int { return int(int32(binary.LittleEndian.Uint32(m.Read(at, 4)))) }

// Uint is one without a sign.
func (m *Machine) Uint(at int) int { return int(binary.LittleEndian.Uint32(m.Read(at, 4))) }

// Half has 16 bits and no sign.
func (m *Machine) Half(at int) int { return int(binary.LittleEndian.Uint16(m.Read(at, 2))) }

// Byte has 8 bits and no sign.
func (m *Machine) Byte(at int) int { return int(m.Read(at, 1)[0]) }

// Float has 32 bits.
func (m *Machine) Float(at int) float64 { return AsFloats(m.Read(at, 4))[0] }

// ReadFloats has so many of them.
func (m *Machine) ReadFloats(at, n int) []float64 { return AsFloats(m.Read(at, 4*n)) }

// Text is what is there up to a zero byte.
func (m *Machine) Text(at int) string {
	text := m.Read(at, 40)
	for n, c := range text {
		if c == 0 {
			return string(text[:n])
		}
	}
	return string(text)
}

// Words are the bytes of these numbers of 32 bits.
func Words(values ...int) []byte {
	out := make([]byte, 0, 4*len(values))
	for _, v := range values {
		out = binary.LittleEndian.AppendUint32(out, uint32(v))
	}
	return out
}

// Halves are the bytes of these numbers of 16 bits.
func Halves(values ...int) []byte {
	out := make([]byte, 0, 2*len(values))
	for _, v := range values {
		out = binary.LittleEndian.AppendUint16(out, uint16(v))
	}
	return out
}

// Bytes are just these.
func Bytes(values ...int) []byte {
	out := make([]byte, len(values))
	for i, v := range values {
		out[i] = byte(v)
	}
	return out
}

// Floats are the bytes of these numbers as floats of 32 bits.
func Floats(values ...float64) []byte {
	out := make([]byte, 0, 4*len(values))
	for _, v := range values {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v)))
	}
	return out
}

// AsWords is the other way round, with signs. So are the next ones.
func AsWords(data []byte) []int {
	out := make([]int, len(data)/4)
	for i := range out {
		out[i] = int(int32(binary.LittleEndian.Uint32(data[4*i:])))
	}
	return out
}

// AsHalves has no signs.
func AsHalves(data []byte) []int {
	out := make([]int, len(data)/2)
	for i := range out {
		out[i] = int(binary.LittleEndian.Uint16(data[2*i:]))
	}
	return out
}

// AsShorts has signs.
func AsShorts(data []byte) []int {
	out := AsHalves(data)
	for i, v := range out {
		out[i] = int(int16(v))
	}
	return out
}

// AsFloats has those of 32 bits.
func AsFloats(data []byte) []float64 {
	out := make([]float64, len(data)/4)
	for i := range out {
		out[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:])))
	}
	return out
}

// ---- registers ----

// Reg is what is in a register, without a sign.
func (m *Machine) Reg(r int) int { return int(C.get(m.uc, C.int(r))) }

// SetReg puts something in one.
func (m *Machine) SetReg(r, value int) { C.set(m.uc, C.int(r), C.uint32_t(uint32(value))) }

// S is a float register.
func (m *Machine) S(n int) float64 { return float64(math.Float32frombits(uint32(m.Reg(S0 + n)))) }

// SetS puts something in one.
func (m *Machine) SetS(n int, value float64) {
	m.SetReg(S0+n, int(math.Float32bits(float32(value))))
}

// Registers keeps all registers, and gives a function that puts them back.
func (m *Machine) Registers() func() {
	var before *C.uc_context
	m.must(C.int(C.uc_context_alloc(m.uc, &before)))
	m.must(C.int(C.uc_context_save(m.uc, before)))
	return func() {
		m.must(C.int(C.uc_context_restore(m.uc, before)))
		C.uc_context_free(before)
	}
}

// ---- hooks. Unicorn only looks for them when it translates code, so that code has to be translated again after one is added or taken away. ----

// Hook can be taken away.
type Hook struct{ remove func() }

// Remove takes it away.
func (h Hook) Remove() { h.remove() }

func (m *Machine) hook(kind C.int, first, last int, f any) Hook {
	var handle C.uc_hook
	m.must(C.go_hook(m.uc, &handle, kind, C.uint32_t(first), C.uint32_t(last), m.handle(f)))
	again := func() {
		if kind < C.GO_READ && last < first+0x1000 {
			m.Forget(first, last+2)
		} else {
			m.must(C.forget_all(m.uc))
		}
	}
	again()
	return Hook{func() { m.must(C.int(C.uc_hook_del(m.uc, handle))); again() }}
}

// Forget has to be called after code between these has changed.
func (m *Machine) Forget(first, end int) {
	m.must(C.forget(m.uc, C.uint32_t(first), C.uint32_t(end)))
}

// Stub calls f with r0 to r3 instead of the code there, and returns with what it returns.
func (m *Machine) Stub(at int, f func(r [4]int) int) Hook { return m.StubAll(at, at, f) }

// StubAll does it for all addresses from first to last.
func (m *Machine) StubAll(first, last int, f func(r [4]int) int) Hook {
	return m.hook(C.GO_STUB, first, last, f)
}

// Skip makes functions do nothing.
func (m *Machine) Skip(functions ...int) { m.Returns(0, functions...) }

// Returns makes functions do nothing but return a small constant; much faster than Stub.
func (m *Machine) Returns(value int, functions ...int) {
	for _, f := range functions {
		m.PutHalf(f, 0x2000|value, 0x4770) // movs r0, #value; bx lr
		m.Forget(f, f+4)
	}
}

// Original puts back code that something else has been put in the place of.
func (m *Machine) Original(first, size int) {
	at := first - firmware.Base
	m.Write(first, m.Image[at:at+size])
	m.Forget(first, first+size)
}

// On calls f before the instruction at this address.
func (m *Machine) On(at int, f func()) Hook { return m.OnAll(at, at, func(int) { f() }) }

// OnAll calls f before every instruction from first to last.
func (m *Machine) OnAll(first, last int, f func(at int)) Hook {
	return m.hook(C.GO_CODE, first, last, f)
}

// OnRead calls f before the firmware reads something from first to last.
func (m *Machine) OnRead(first, last int, f func(at, size int)) Hook {
	if first>>28 == 4 && first&^0xFFF == last&^0xFFF {
		return m.watch(watcher{first, last, false, func(at, size, _ int) { f(at, size) }})
	}
	return m.hook(C.GO_READ, first, last, func(at, size, _ int) { f(at, size) })
}

// OnWrite calls f before the firmware writes something from first to last. value has a sign if it is a word.
func (m *Machine) OnWrite(first, last int, f func(at, size, value int)) Hook {
	if first>>28 == 4 && first&^0xFFF == last&^0xFFF {
		return m.watch(watcher{first, last, true, f})
	}
	return m.hook(C.GO_WRITE, first, last, f)
}

// page: see fast.c
type page struct {
	c        *C.Page
	watchers []*watcher
}

type watcher struct {
	first, last int
	writes      bool
	f           func(at, size, value int)
}

func (m *Machine) watch(w watcher) Hook {
	base := w.first &^ 0xFFF
	p := m.pages[base]
	if p == nil {
		p = &page{c: own[C.Page](m)}
		p.c.base, p.c.who = C.uint32_t(base), m.handle(p)
		p.c.watched, p.c.written = [2]C.int32_t{0x1000, -1}, [2]C.int32_t{0x1000, -1}
		m.must(C.page_on(m.uc, p.c))
		m.must(C.forget_all(m.uc))
		m.pages[base] = p
	}
	p.watchers = append(p.watchers, &w)
	part := &p.c.watched
	if w.writes {
		part = &p.c.written
	}
	part[0], part[1] = min(part[0], C.int32_t(w.first-base)), max(part[1], C.int32_t(w.last-base))
	return Hook{func() { w.first, w.last = 0, -1 }}
}

//export goWatch
func goWatch(who C.uintptr_t, writes C.int, at C.uint32_t, size C.int, value C.uint32_t) {
	v := int(value)
	if size == 4 {
		v = int(int32(value))
	}
	switch f := cgo.Handle(who).Value().(type) {
	case func(at, size, value int):
		f(int(at), int(size), v)
	case *page:
		for _, w := range f.watchers {
			if w.writes == (writes != 0) && int(at) <= w.last && int(at)+int(size) > w.first {
				w.f(int(at), int(size), v)
			}
		}
	}
}

//export goStub
func goStub(who C.uintptr_t, r0, r1, r2, r3 C.uint32_t) C.uint32_t {
	return C.uint32_t(uint32(cgo.Handle(who).Value().(func([4]int) int)([4]int{int(r0), int(r1), int(r2), int(r3)})))
}

//export goCode
func goCode(who C.uintptr_t, at C.uint32_t) { cgo.Handle(who).Value().(func(int))(int(at)) }

//export goChanged
func goChanged(who C.uintptr_t, ms C.int) { cgo.Handle(who).Value().(func(int))(int(ms)) }

// ---- running ----

func (m *Machine) check() {
	if m.stuck != "" {
		m.T.Helper()
		m.T.Fatal(m.stuck)
	}
}

func (m *Machine) stop(why string) {
	m.stuck = why
	C.uc_emu_stop(m.uc)
}

// run is around everything that runs the firmware.
func (m *Machine) run(how func() C.int) {
	m.T.Helper()
	m.check()
	if m.since.IsZero() { // else a hook of something that runs already has called this
		m.since = time.Now()
		defer guard(m)()
	}
	if err := how(); err != 0 {
		m.T.Fatalf("emulator: %s at %#x, called from %#x", C.GoString(C.uc_strerror(C.uc_err(err))), m.Reg(PC), m.Reg(LR))
	}
	m.check()
}

// Address is that of a function of ours, or just the number that it is.
func (m *Machine) Address(where any) int {
	switch where := where.(type) {
	case int:
		return where
	case string:
		if at, ok := m.syms[where]; ok {
			return int(at)
		}
	}
	m.T.Helper()
	m.T.Fatalf("there is no function %v", where)
	return 0
}

// Has says whether there is a function of ours with this name.
func (m *Machine) Has(name string) bool { _, ok := m.syms[name]; return ok }

// RunCode runs any piece of the firmware, from start until it comes to end.
func (m *Machine) RunCode(start, end int) {
	m.T.Helper()
	m.run(func() C.int { return C.run(m.uc, C.uint32_t(start), C.uint32_t(end)) })
}

// Stop is a place where Go stops.
type Stop struct{ c *C.Stop }

// NewStop makes one.
func (m *Machine) NewStop(at int) Stop {
	s := own[C.Stop](m)
	s.at = C.uint32_t(at)
	m.must(C.stop_on(m.uc, s))
	m.must(C.forget_all(m.uc))
	return Stop{s}
}

// Go runs from here until it comes to this Stop, for the second time if it starts there, or until something else stops it. It returns where it is.
func (m *Machine) Go(start int, stop Stop) int {
	m.T.Helper()
	m.run(func() C.int { return C.run_to(m.uc, C.uint32_t(start), stop.c) })
	return m.Reg(PC)
}

// Enter prepares a routine that Go shall run, with pauses if a hook wants them: the stack, and where it returns to. There Go stops.
func (m *Machine) Enter() Stop {
	m.SetReg(SP, m.Stack)
	m.SetReg(LR, stopAt|1)
	return m.Leaves()
}

// Leaves is where such a routine ends.
func (m *Machine) Leaves() Stop { return Stop{m.end} }

// Halt stops it, out of a hook.
func (m *Machine) Halt() { C.uc_emu_stop(m.uc) }

// Call runs a routine, a function of ours by its name or any other by its address, and returns what it returns, with its sign.
func (m *Machine) Call(where any, args ...int) int {
	m.T.Helper()
	return m.CallOn(m.Stack, where, args...)
}

// CallOn does it with the stack there.
func (m *Machine) CallOn(stack int, where any, args ...int) int {
	m.T.Helper()
	return m.call(false, stack, where, args)
}

// Interrupt is a Call in the middle of something else, whose part of the stack stays as it is.
func (m *Machine) Interrupt(where any, args ...int) int {
	m.T.Helper()
	const registers = 0x68 // which the processor puts there first
	stack := m.Stack
	if now := m.Reg(SP); now > ramAt && now < stack {
		stack = (now - registers) &^ 7
	}
	return m.call(true, stack, where, args)
}

// InterruptOn does it with the stack there.
func (m *Machine) InterruptOn(stack int, where any, args ...int) int {
	m.T.Helper()
	return m.call(true, stack, where, args)
}

func (m *Machine) call(inside bool, stack int, where any, args []int) int {
	m.T.Helper()
	at := C.uint32_t(m.Address(where))
	var in, out [4]C.uint32_t
	for i, a := range args {
		in[i] = C.uint32_t(uint32(a))
	}
	m.run(func() C.int {
		if inside {
			return C.interrupt(m.uc, at, &in[0], C.int(len(args)), C.uint32_t(stack), stopAt, &out[0])
		}
		return C.call(m.uc, at, &in[0], C.int(len(args)), C.uint32_t(stack), stopAt, &out[0])
	})
	if out[3] == 0 || int(out[1]) != stack {
		m.T.Fatalf("%v stopped at %#x with the stack at %#x", where, uint32(out[0]), uint32(out[1]))
	}
	return int(int32(out[2]))
}

// ---- the main unit's contacts ----

// Contacts lets the firmware read its pins from Close. Its own PTT in the socket is on one of them while it transmits: see fast.c.
func (m *Machine) Contacts() {
	m.must(C.paddle_on(m.uc, m.shut))
	m.must(C.forget_all(m.uc))
}

// Close closes these contacts, and opens all others: 1 left, 2 right, and the pins from 8 on in general.
func (m *Machine) Close(contacts int) { m.shut.closed = C.int32_t(contacts) }

// Closed are those that are.
func (m *Machine) Closed() int { return int(m.shut.closed) }

// KeysAmplifier says whether the radio pulls PTT in the socket down.
func (m *Machine) KeysAmplifier() bool { return m.shut.pulled != 0 }

func (m *Machine) String() string { return fmt.Sprintf("machine at %#x", m.Reg(PC)) }

// FirstRAM is what the RAM begins with.
func (m *Machine) FirstRAM() []byte {
	where := data[must(firmware.UnitOf(m.Image))]
	return m.Image[where[0]-firmware.Base : where[0]-firmware.Base+where[1]]
}
