// Command g90fw builds G90 Refit, an open-source patch set for the Xiegu G90, and makes and applies its releases.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

const usage = `G90 Refit, an open-source patch set for the Xiegu G90. This tool builds it, and makes and applies its releases.

  g90fw apply   [-into DIR] REFIT.json STOCK.xgf...   makes the files to flash out of a release and Xiegu's own V1.81, with today
                                                      as the day that the Version page shows. Needs no key

  g90fw info    FILE.xgf...                           the unit, and for one of ours the commit, and the day if it has one
  g90fw decrypt IN.xgf OUT.bin
  g90fw encrypt IN.bin OUT.xgf
  g90fw build   [-o OUT.xgf] [-id 3fa9c1] main | head | PATCH...
                                                      to try it: build/G90_MainUnit_v1.83.xgf. The Version page then says "local"
                                                      and six random digits, or these
  g90fw release                                       both units from the last commit, with its hash in them (docs/releasing.md)
  g90fw pack    MAIN.xgf HEAD.xgf OUT.json            what they have that stock V1.81 has not, as a release has it
  g90fw offer                                         packs both units of this version in build/ for the page: web/firmware/refit.json
  g90fw check   FILE.xgf...                           builds the commit that a release says it is from, and compares
  g90fw sizes                                         of the versions in build/, and the room that is left (docs/sizes.md)
  g90fw serve   [-port 8000] [REFIT.json]             the page of the flasher on this computer, with web/firmware/refit.json or this release

All but apply and serve need the AES key, from $G90_KEY or .g90key (64 hex digits). This tool never talks to the radio.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// commands: how many files each one takes, at least and at most, and what it does with them. -1: any number
var commands = map[string]struct {
	least, most int
	run         func(firmware.Project, []string) error
}{
	"info": {1, -1, info}, "decrypt": {2, 2, decrypt}, "encrypt": {2, 2, encrypt}, "release": {0, 0, release}, "pack": {3, 3, pack},
	"check": {1, -1, check}, "sizes": {0, 0, sizes}, "build": {1, -1, build}, "apply": {2, -1, apply},
	"serve": {0, 1, serve}, "offer": {0, 0, offer},
}

var (
	flags  = flag.NewFlagSet("g90fw", flag.ExitOnError)
	out    = flags.String("o", "", "build: the new file")
	id     = flags.String("id", "", "build: six hex digits for the Version page")
	commit = flags.String("commit", "", "build: only release and check use it, which know that the commit is true")
	into   = flags.String("into", "", "apply, build: the folder for the new files")
	port   = flags.String("port", "8000", "serve: where the page is")
)

func run(name string, args []string) error {
	c, ok := commands[name]
	if !ok {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	flags.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flags.Parse(args)
	files := flags.Args()
	if len(files) < c.least || c.most >= 0 && len(files) > c.most {
		return fmt.Errorf("%s takes other files than that. See g90fw", name)
	}
	var p firmware.Project
	if name != "apply" { // that works anywhere
		var err error
		if p, err = firmware.Find("."); err != nil {
			return err
		}
	}
	return c.run(p, files)
}

func write(path string, data []byte) error {
	if err := firmware.WriteNew(path, data); err != nil {
		return err
	}
	fmt.Printf("%s\n  %d bytes, sha256 %s\n", path, len(data), firmware.Sum(data))
	return nil
}

func info(p firmware.Project, files []string) error {
	for _, path := range files {
		xgf, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		image, err := p.Decrypt(xgf)
		if err != nil {
			return err
		}
		unit, err := firmware.UnitOf(image)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		source := firmware.SourceOf(image)
		if source == "" {
			source = "not in it"
		}
		if day := firmware.FlashedOn(image); day != "" {
			source += ", flashed " + day
		}
		fmt.Printf("%s\n  %s unit, %d bytes, ends at %#x, source %s\n  sha256 %s\n", filepath.Base(path), unit, len(xgf), firmware.Base+len(image), source,
			firmware.Sum(xgf))
	}
	return nil
}

// Both refuse what is no image, so a wrong key does not leave a file of nonsense.

func decrypt(p firmware.Project, files []string) error {
	xgf, err := os.ReadFile(files[0])
	if err != nil {
		return err
	}
	image, err := p.Decrypt(xgf)
	if err != nil {
		return err
	}
	if _, err := firmware.UnitOf(image); err != nil {
		return err
	}
	return write(files[1], image)
}

func encrypt(p firmware.Project, files []string) error {
	image, err := os.ReadFile(files[0])
	if err != nil {
		return err
	}
	if _, err := firmware.UnitOf(image); err != nil {
		return err
	}
	xgf, err := p.Encrypt(image)
	if err != nil {
		return err
	}
	return write(files[1], xgf)
}

func sizes(p firmware.Project, _ []string) error {
	text, err := p.Sizes()
	fmt.Print(text)
	return err
}

var sixDigits = regexp.MustCompile(`^[0-9a-f]{6}$`)

func build(p firmware.Project, what []string) error {
	var patches []firmware.Patch
	var err error
	if unit := firmware.Unit(what[0]); len(what) == 1 && (unit == firmware.Head || unit == firmware.Main) {
		patches, err = p.Patches(unit)
	} else { // folders, or only their names
		for i, name := range what {
			what[i] = filepath.Base(filepath.Clean(name))
		}
		patches, err = p.Patches("", what...)
	}
	if err != nil {
		return err
	}
	source := *commit
	if source == "" {
		if *id == "" {
			digits := make([]byte, 3)
			rand.Read(digits)
			*id = hex.EncodeToString(digits)
		}
		if !sixDigits.MatchString(*id) {
			return errors.New("-id has six hex digits")
		}
		source = "local " + *id
	}
	stock, err := p.Stock(patches)
	if err != nil {
		return err
	}
	image, _, err := p.Combine(stock.Image, patches, source)
	if err != nil {
		return err
	}
	unit := patches[0].Unit
	path := *out
	if path == "" {
		name, err := p.FileName(stock.Name(), patches)
		if err != nil {
			return err
		}
		if *into == "" {
			*into = filepath.Join(p.Root, "build")
		}
		path = filepath.Join(*into, name)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	changed := 0
	for i, b := range stock.Image {
		if image[i] != b {
			changed++
		}
	}
	names := make([]string, len(patches))
	for i, patch := range patches {
		names[i] = patch.Name
	}
	fmt.Printf("base %s: %d bytes changed in place, %d appended\npatches %s\nsource %s\n", stock.Name(), changed, len(image)-len(stock.Image), strings.Join(names, " "),
		source)
	built, err := p.Versions(unit) // without this one, which does not exist yet
	if err != nil {
		return err
	}
	xgf, err := p.Encrypt(image)
	if err != nil {
		return err
	}
	if err := write(path, xgf); err != nil {
		return err
	}
	fmt.Print("  ")
	if len(built) > 0 {
		fmt.Printf("%s bytes from the last version, ", firmware.Signed(len(image)-built[len(built)-1].Size))
	}
	fmt.Printf("%s from stock, %s free\n", firmware.Signed(len(image)-len(stock.Image)), firmware.Room(unit, len(image)))
	return nil
}

func release(p firmware.Project, _ []string) error {
	folder, err := p.MakeRelease()
	if err == nil {
		fmt.Println(folder)
	}
	return err
}

func pack(p firmware.Project, files []string) error {
	text, err := packed(p, files[0], files[1])
	if err != nil {
		return err
	}
	return write(files[2], text)
}

// offer has the page flash what has just been built. The file there may go: it can be packed again from the files in build/.
func offer(p firmware.Project, _ []string) error {
	version, err := p.Version()
	if err != nil {
		return err
	}
	made := filepath.Join(p.Root, "build", "G90_%sUnit_v"+version+".xgf")
	text, err := packed(p, fmt.Sprintf(made, "Main"), fmt.Sprintf(made, "Disp"))
	if err != nil {
		return err
	}
	path := filepath.Join(p.Root, "web", "firmware", "refit.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, text, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s\n  the page of the flasher has %s now\n", path, version)
	return nil
}

func packed(p firmware.Project, files ...string) ([]byte, error) {
	made, sources := map[firmware.Unit]firmware.NamedFile{}, []string{}
	for i, unit := range []firmware.Unit{firmware.Main, firmware.Head} {
		xgf, err := os.ReadFile(files[i])
		if err != nil {
			return nil, err
		}
		image, err := p.Decrypt(xgf)
		if err != nil {
			return nil, err
		}
		if is, err := firmware.UnitOf(image); err != nil || is != unit {
			return nil, fmt.Errorf("%s is not for the %s unit", files[i], unit)
		}
		made[unit] = firmware.NamedFile{Name: filepath.Base(files[i]), Data: xgf}
		sources = append(sources, firmware.SourceOf(image))
	}
	slices.Sort(sources)
	return p.Pack(made, strings.Join(slices.Compact(sources), "/"))
}

func apply(_ firmware.Project, files []string) error {
	text, err := os.ReadFile(files[0])
	if err != nil {
		return err
	}
	var r firmware.Release
	if err := json.Unmarshal(text, &r); err != nil {
		return fmt.Errorf("%s: %w", files[0], err)
	}
	type made struct {
		unit firmware.Unit
		file firmware.NamedFile
	}
	var all []made
	for _, path := range files[1:] { // all of them, before the first is written
		stock, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		unit, file, err := r.Apply(stock)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		file.Data = r.Flashed.On(file.Data, time.Now())
		all = append(all, made{unit, file})
	}
	for _, m := range all {
		if m.file.Name != filepath.Base(m.file.Name) {
			return fmt.Errorf("the release has a strange file name: %q", m.file.Name)
		}
		if err := write(filepath.Join(*into, m.file.Name), m.file.Data); err != nil {
			return err
		}
		fmt.Printf("  for the %s unit\n", m.unit)
	}
	return nil
}

func check(p firmware.Project, files []string) error {
	bad := 0
	for _, path := range files {
		xgf, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		same, about, err := p.Check(xgf)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %s\n", filepath.Base(path), about)
		if !same {
			bad++
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d of %d are not", bad, len(files))
	}
	return nil
}
