// Package native has the parts of our patches that do not know the radio, compiled for this computer: the limiter of the transmitter and the CW
// decoder. So the tests can try them with far more signals than the emulator has time for.
package native

/*
#cgo CFLAGS: -O2 -std=c11 -Wall -Wextra -Werror
#cgo linux LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdlib.h>
static void *find(void *lib, const char *name) { return dlsym(lib, name); }
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

type library struct {
	at   unsafe.Pointer
	name string
}

// load compiles one of the files in the folder "host" and what it includes from the patches, and loads it.
func load(name string) (*library, error) {
	root := emu.Project().Root
	source := filepath.Join(root, "internal", "native", "host", name+".c")
	text, err := os.ReadFile(source)
	if err != nil {
		return nil, err
	}
	compiler := "cc"
	if other := os.Getenv("CC"); other != "" {
		compiler = other
	}
	path, err := emu.Once(name+".so", func(path string) error {
		out, err := exec.Command(compiler, "-O2", "-Wall", "-Wextra", "-Werror", "-shared", "-fPIC", "-I", filepath.Join(root, "patches"),
			"-o", path, source, "-lm").CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s %s: %w\n%s", compiler, source, err, out)
		}
		return nil
	}, compiler, firmware.Sum(text), emu.Sources())
	if err != nil {
		return nil, err
	}
	file := C.CString(path)
	defer C.free(unsafe.Pointer(file))
	at := C.dlopen(file, C.RTLD_NOW|C.RTLD_LOCAL)
	if at == nil {
		return nil, fmt.Errorf("%s: %s", path, C.GoString(C.dlerror()))
	}
	return &library{at, name}, nil
}

func must(t testing.TB, get func() (*library, error)) *library {
	t.Helper()
	lib, err := get()
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func (l *library) function(name string) unsafe.Pointer {
	text := C.CString(name)
	defer C.free(unsafe.Pointer(text))
	at := C.find(l.at, text)
	if at == nil {
		panic(l.name + ".c has no function " + name)
	}
	return at
}

// floats are those of z, I and Q in turn.
func floats(z []complex128) []C.float {
	out := make([]C.float, 0, 2*len(z))
	for _, v := range z {
		out = append(out, C.float(real(v)), C.float(imag(v)))
	}
	return out
}

func complexes(x []C.float) []complex128 {
	out := make([]complex128, len(x)/2)
	for n := range out {
		out[n] = complex(float64(x[2*n]), float64(x[2*n+1]))
	}
	return out
}
