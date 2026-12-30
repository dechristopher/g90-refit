package firmware

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

var cflags = []string{"-std=c11", "-fno-strict-aliasing", "-fno-unroll-loops", "-fno-vectorize", "-ffreestanding", "-fno-unwind-tables",
	"-fno-jump-tables", "-Wall", "-Wextra", "-Werror"}

// Compiler is the clang to use: $G90_CC, or the first one in the path.
func Compiler() string {
	if cc := os.Getenv("G90_CC"); cc != "" {
		return cc
	}
	return "clang"
}

// CompilerVersion is the first line that it says about itself.
func CompilerVersion() (string, error) {
	out, err := exec.Command(Compiler(), "--version").Output()
	line, _, _ := strings.Cut(string(out), "\n")
	return line, err
}

// compile returns the object file of one source. source: what BUILT_FROM is in the code, for the Version page.
func compile(path string, unit Unit, source string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "g90")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	object := filepath.Join(dir, "hook.o")
	flags := slices.Clone(units[unit].cpu)
	if filepath.Ext(path) == ".c" {
		flags = slices.Concat(flags, units[unit].small, cflags)
	}
	cmd := exec.Command(Compiler(), append(flags, fmt.Sprintf("-DBUILT_FROM=%q", source), "-c", path, "-o", object)...)
	if said, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%s does not compile: %w\n%s", path, err, said)
	}
	return os.ReadFile(object)
}

// compileAll does it for all patches, several at a time.
func (p Project) compileAll(patches []Patch, unit Unit, source string) ([][]byte, error) {
	p.lookAtSources()
	objects, errs := make([][]byte, len(patches)), make([]error, len(patches))
	free := make(chan bool, runtime.NumCPU())
	var all sync.WaitGroup
	for i, patch := range patches {
		if patch.Src == "" {
			continue
		}
		all.Go(func() {
			free <- true
			defer func() { <-free }()
			objects[i], errs[i] = compile(patch.source(), unit, source)
		})
	}
	all.Wait()
	return objects, errors.Join(errs...)
}

// lookAtSources is for "go test", which remembers the result of a test until a file changes that the test has looked at. The compiler reads the sources,
// and Go does not see that.
func (p Project) lookAtSources() {
	for _, pattern := range []string{"*.h", "*/*.h", "*/*.c"} {
		files, _ := filepath.Glob(p.path("patches", pattern))
		for _, file := range files {
			os.Stat(file)
		}
	}
}

// CheckSource tells whether some C code compiles, without making anything of it. For tests that let the compiler compare sizes.
func CheckSource(code string, unit Unit) error {
	cmd := exec.Command(Compiler(), slices.Concat(units[unit].cpu, cflags, []string{`-DBUILT_FROM="x"`, "-fsyntax-only", "-x", "c", "-"})...)
	cmd.Stdin = strings.NewReader(code)
	if said, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, said)
	}
	return nil
}
