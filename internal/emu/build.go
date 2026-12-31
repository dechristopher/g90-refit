package emu

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// Project is the folder with the patches.
var Project = sync.OnceValue(func() firmware.Project { return must(firmware.Find(".")) })

// Order has the names of all patches of a unit, in the order in which they are applied.
var order = sync.OnceValue(func() map[firmware.Unit][]string { return must(Project().Order()) })

// HeadPatches are all patches of the head unit, or all but these.
func HeadPatches(without ...string) []string { return all(firmware.Head, without) }

// MainPatches are all patches of the main unit, or all but these.
func MainPatches(without ...string) []string { return all(firmware.Main, without) }

func all(unit firmware.Unit, without []string) []string {
	return slices.DeleteFunc(slices.Clone(order()[unit]), func(name string) bool { return slices.Contains(without, name) })
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Built is an image, and where its functions are.
type Built struct {
	Unit  firmware.Unit
	Image []byte
	Syms  map[string]uint32
}

var (
	builds = map[string]func() (*Built, error){}
	lock   sync.Mutex
)

// Build applies patches, or gives the stock image for just the name of a unit.
func Build(t testing.TB, names ...string) *Built {
	t.Helper()
	check.NeedsStock(t)
	key := strings.Join(names, " ")
	lock.Lock()
	one, ok := builds[key]
	if !ok {
		one = sync.OnceValues(func() (*Built, error) { return build(names) })
		builds[key] = one
	}
	lock.Unlock()
	made, err := one()
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func build(names []string) (*Built, error) {
	p := Project()
	if unit := firmware.Unit(names[0]); order()[unit] != nil {
		stock, err := p.Stock(must(p.Patches(unit)))
		return &Built{unit, stock.Image, nil}, err
	}
	patches, err := p.Patches("", names...)
	if err != nil {
		return nil, err
	}
	stock, err := p.Stock(patches)
	if err != nil {
		return nil, err
	}
	made := &Built{Unit: patches[0].Unit}
	path, err := Once("image", func(path string) error {
		image, syms, err := p.Combine(stock.Image, patches, "local")
		if err != nil {
			return err
		}
		return os.WriteFile(path, must(json.Marshal(Built{made.Unit, image, syms})), 0o600)
	}, slices.Concat([]string{firmware.Sum(stock.Image), Sources()}, names)...)
	if err != nil {
		return nil, err
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return made, json.Unmarshal(text, made)
}

// Sources is a hash of everything that decides what comes out of the compiler.
var Sources = sync.OnceValue(func() string {
	h := sha256.New()
	fmt.Fprintln(h, must(firmware.CompilerVersion()))
	for _, dir := range []string{"patches", "internal/firmware"} {
		if err := filepath.WalkDir(filepath.Join(Project().Root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			fmt.Fprintf(h, "%s %d\n%s", path, len(data), data)
			return err
		}); err != nil {
			panic(err)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
})

// Once is the path of a file that make has made, now or before. All test programs share these, so that everything is only compiled once.
func Once(what string, make func(path string) error, from ...string) (string, error) {
	folder := filepath.Join(must(os.UserCacheDir()), "g90-refit")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(folder, firmware.Sum([]byte(strings.Join(from, "\n")))[:32]+"-"+what)
	there := func() bool { _, err := os.Stat(path); return err == nil }
	if there() {
		return path, nil
	}
	only, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", err
	}
	defer only.Close()
	if err := syscall.Flock(int(only.Fd()), syscall.LOCK_EX); err != nil || there() {
		return path, err
	}
	if err := make(path + ".new"); err != nil {
		return "", err
	}
	return path, os.Rename(path+".new", path)
}

// End is the first address behind the image.
func (b *Built) End() int { return firmware.Base + len(b.Image) }
