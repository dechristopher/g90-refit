package emu

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// bytesOfMaxrss: macOS counts bytes, Linux KB
var bytesOfMaxrss = map[bool]int{true: 1 << 20, false: 1 << 10}[runtime.GOOS == "darwin"]

var (
	running = map[*Machine]bool{}
	runs    sync.Mutex
	begin   = sync.OnceFunc(func() { go watchdog() })
)

var (
	longest    = 2 * time.Minute // for one call, on a computer that has much else to do
	mostMemory = 3000            // MB, for all machines of a test program
)

// Memory is the largest number of MB that this test program had so far.
func Memory() int {
	var usage syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &usage) != nil {
		return 0
	}
	return int(usage.Maxrss) / bytesOfMaxrss
}

// guard lets the watchdog look at a machine, until what it returns is called.
func guard(m *Machine) func() {
	begin()
	runs.Lock()
	running[m] = true
	runs.Unlock()
	return func() {
		runs.Lock()
		delete(running, m)
		m.since = time.Time{}
		runs.Unlock()
	}
}

// watchdog stops code that hangs. A test may keep a picture of every ms, and wait for something that never comes: it would fill the memory until the
// whole computer stands still. Unicorn's own timeout starts a thread for every call, which doubles the time of short ones.
func watchdog() {
	for range time.Tick(time.Second / 2) {
		much := Memory() > mostMemory
		runs.Lock()
		for m := range running {
			if much {
				m.stop(fmt.Sprintf("the tests need more than %d MB", mostMemory))
			} else if time.Since(m.since) > longest {
				m.stop(fmt.Sprintf("it runs for more than %v", longest))
			}
		}
		runs.Unlock()
	}
}
