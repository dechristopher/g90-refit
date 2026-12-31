package firmware

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
)

// Files, versions and releases.

var fileNames = map[Unit]string{Head: "DispUnit", Main: "MainUnit"}

func TestTheFileIsNamedAfterTheVersion(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	version, err := here().Version()
	check.That(t, err == nil, "%v", err)
	for unit, name := range fileNames {
		patches, err := here().Patches(unit)
		check.That(t, err == nil, "%v", err)
		file, err := here().FileName(stocks[unit]().Name(), patches)
		check.That(t, err == nil, "%v", err)
		check.Equal(t, file, "G90_"+name+"_v"+version+".xgf")
		some, err := here().FileName(stocks[unit]().Name(), patches[:2]) // not all of it
		check.That(t, err == nil, "%v", err)
		check.Equal(t, some, "G90_"+name+"_Fw_V1.81_"+patches[0].Name+"+"+patches[1].Name+".xgf")
	}
}

func TestANumberCanHaveThreeDigitsAfterThePoint(t *testing.T) {
	t.Parallel()
	for version, shown := range map[uint64]string{0x181: "1.81", 0x182: "1.82", 0x199: "1.99", 0x1100: "1.100", 0x1117: "1.117", 0x1999: "1.999", 0x200: "2.0",
		0x201: "2.1", 0x210: "2.10", 0x2100: "2.100"} {
		check.Equal(t, number(version), shown)
	}
}

// elsewhere is a project of its own, with the stock files and the patches of this one.
func elsewhere(t testing.TB) Project {
	t.Helper()
	p := Project{t.TempDir()}
	for _, name := range []string{"firmware", "patches", ".g90key"} {
		if _, err := os.Stat(here().path(name)); err == nil {
			must(os.Symlink(here().path(name), p.path(name)))
		}
	}
	return p
}

// Versions in their order, not that of the names, and nothing that is not a version.
func TestTheReportOfTheSizes(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	p := elsewhere(t)
	must(os.Mkdir(p.path("build"), 0o755))
	for name, size := range map[string]int{"DispUnit_v1.100": 140_000, "DispUnit_v1.99": 139_984, "DispUnit_v10.0": 150_000, "MainUnit_v1.99": 200_000,
		"DispUnit_Fw_V1.81_zoom-head": 1, "DispUnit_v2.0-test": 2} {
		must(os.WriteFile(p.path("build", "G90_"+name+".xgf"), make([]byte, size), 0o644))
	}
	report, err := p.Sizes()
	check.That(t, err == nil, "%v", err)
	parts := strings.Split(report, "## ")
	check.Equal(t, len(parts), 3, "parts")
	var rows []string
	for _, line := range strings.Split(strings.TrimSpace(parts[1]), "\n")[5:] {
		rows = append(rows, strings.Join(strings.Split(line, " | ")[:4], " | "))
	}
	check.Equal(t, rows, []string{"| V1.99 | 139,984 | +7,328 | +7,328", "| V1.100 | 140,000 | +16 | +7,344", "| V10.0 | 150,000 | +10,000 | +17,344"})
	check.That(t, strings.Contains(parts[1], "231,424 bytes") && strings.Contains(parts[1], "| 81,424 (35 %) |"), "the head: %s", parts[1])
	check.That(t, strings.Contains(parts[2], "| V1.99 | 200,000 | +23,136 | +23,136 | 307,904 (61 %) |"), "the main unit: %s", parts[2])
}

func TestAnImageEndsBeforeWhatTheRadioSaves(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	for unit, end := range map[Unit]int{Head: 0x0803C800, Main: 0x08080000} {
		check.Equal(t, unit.Limit(), end)
		full := append(bytes.Clone(stock(unit)), make([]byte, end-Base-len(stock(unit)))...)
		again, _, err := here().Combine(full, nil, "local")
		check.That(t, err == nil && bytes.Equal(again, full), "%s: a full one is refused: %v", unit, err)
		_, _, err = here().Combine(append(full, make([]byte, 16)...), nil, "local")
		check.That(t, err != nil && strings.Contains(err.Error(), "reserved flash"), "%s: it says %v", unit, err)
	}
}

// These are all of the checks before a patch gets anywhere: the right file, the right key, the right unit.
func TestAWrongFileIsRefused(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	refuses := func(why string, err error) {
		t.Helper()
		check.That(t, err != nil && strings.Contains(err.Error(), why), "it should say %q, and says %v", why, err)
	}
	_, err := here().Decrypt(make([]byte, 17))
	refuses("whole number", err)
	_, err = here().Decrypt(nil)
	refuses("whole number", err)
	for _, wrong := range [][]byte{nil, make([]byte, 4096), stocks[Head]().File} { // the last one is still encrypted
		_, err = UnitOf(wrong)
		refuses("wrong key or wrong file", err)
	}
	head, err := here().Patches(Head)
	check.That(t, err == nil, "%v", err)
	mainUnit, err := here().Patches(Main)
	check.That(t, err == nil, "%v", err)
	_, err = here().Stock([]Patch{head[0], mainUnit[0]})
	refuses("different units", err)
	_, err = here().Stock(nil)
	refuses("no patches", err)
	other := head[0]
	other.Base = strings.Repeat("0", 64)
	_, err = here().Stock([]Patch{other})
	refuses("no stock image", err)
	_, _, err = here().Combine(stock(Main), head, "local")
	check.That(t, err != nil, "the main unit takes the patches of the head")
}

func TestAKeyHasToBeOne(t *testing.T) {
	p := Project{t.TempDir()}
	for _, key := range []string{"", "12", strings.Repeat("x", 64), strings.Repeat("1", 63)} {
		t.Setenv("G90_KEY", key)
		_, err := p.Key()
		check.That(t, err != nil && !strings.Contains(err.Error(), "xx"), "%q is one", key)
	}
	t.Setenv("G90_KEY", strings.Repeat("0a", 32)+"\n")
	key, err := p.Key()
	check.That(t, err == nil && len(key) == 32, "%v", err)
}

func TestAFileAndItsImage(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	for unit := range fileNames {
		again, err := here().Encrypt(stock(unit))
		check.That(t, err == nil && bytes.Equal(again, stocks[unit]().File), "%s: it is another file: %v", unit, err)
		is, err := UnitOf(stock(unit))
		check.That(t, err == nil && is == unit, "%s is taken for %s", unit, is)
	}
	longer, err := here().Encrypt([]byte("G90"))
	check.That(t, err == nil && len(longer) == blockSize, "%d bytes, %v", len(longer), err)
	image, err := here().Decrypt(longer)
	check.That(t, err == nil && bytes.Equal(image, append([]byte("G90"), make([]byte, 13)...)), "%q, %v", image, err)
}

func TestNothingIsWrittenOver(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a.xgf")
	check.That(t, WriteNew(path, []byte("first")) == nil, "it cannot be written")
	err := WriteNew(path, []byte("second"))
	check.That(t, err != nil && strings.Contains(err.Error(), "already exists"), "it says %v", err)
	data, _ := os.ReadFile(path)
	check.Equal(t, string(data), "first")
}

// packed is a release with some blocks of both files changed, and with a longer one.
func packedRelease(t testing.TB) (files map[Unit]NamedFile, text []byte) {
	t.Helper()
	files = map[Unit]NamedFile{}
	for unit, name := range fileNames {
		data := bytes.Clone(stocks[unit]().File)
		for _, at := range []int{0, 16, 17, 4000, len(data) - 1} {
			data[at] ^= 0x55
		}
		files[unit] = NamedFile{"G90_" + name + "_v9.9.xgf", append(data, bytes.Repeat([]byte{7}, 48)...)}
	}
	text, err := here().Pack(files, "0123456")
	check.That(t, err == nil, "%v", err)
	return files, text
}

func TestAReleaseMakesTheSameFilesAgain(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	files, text := packedRelease(t)
	var r Release
	check.That(t, json.Unmarshal(text, &r) == nil, "it cannot be read")
	check.Equal(t, []any{r.Format, r.Stock, r.Source}, []any{1, "1.81", "0123456"})
	for unit, file := range files {
		is, made, err := r.Apply(stocks[unit]().File)
		check.That(t, err == nil && is == unit && made.Name == file.Name && bytes.Equal(made.Data, file.Data), "%s is %s: %v", unit, is, err)
		about := r.Units.all()[unit]
		var at []int
		bytesIn := 0
		for _, run := range about.Changes {
			at = append(at, run.At)
			bytesIn += len(run.Data)
		}
		check.Equal(t, at, []int{0, 4000, len(stock(unit)) - 16}, "where it changes something")
		check.Equal(t, bytesIn, 32+16+16+48, "bytes in it") // and nothing else of Xiegu's
	}
	_, _, err := r.Apply(files[Head].Data)
	check.That(t, err != nil && strings.Contains(err.Error(), "not stock V1.81"), "it says %v", err)
}

func TestADamagedReleaseIsNoticed(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	_, text := packedRelease(t)
	damaged := func(why string, change func(u *ReleaseUnit)) {
		t.Helper()
		var r Release
		must(json.Unmarshal(text, &r))
		change(r.Units.Head)
		_, _, err := r.Apply(stocks[Head]().File)
		check.That(t, err != nil && strings.Contains(err.Error(), why), "it should say %q, and says %v", why, err)
	}
	damaged("not what it should be", func(u *ReleaseUnit) { u.Changes[1].Data[3] ^= 1 })
	damaged("not what it should be", func(u *ReleaseUnit) { u.Changes = u.Changes[1:] })
	damaged("outside of the file", func(u *ReleaseUnit) { u.Changes[0].At = 1 << 30 })
	damaged("outside of the file", func(u *ReleaseUnit) { u.Changes[0].At = -16 })
}

func TestWhatAFileWasBuiltFrom(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	for text, want := range map[string]string{"4b1a381, from V1.81\x00": "4b1a381", "local 7d6e22, from V1.81\x00": "local 7d6e22", "local, from V1.81\x00": "local",
		"xyz, from V1.81\x00": "", "4b1a381, from V1.81": ""} {
		check.Equal(t, SourceOf([]byte("..\x00"+text+"..")), want, "%q", text)
	}
	check.Equal(t, SourceOf(stock(Head)), "", "stock")
	file, err := here().Encrypt(stock(Head))
	check.That(t, err == nil, "%v", err)
	same, about, err := here().Check(file)
	check.That(t, !same && strings.Contains(about, "not known") && err == nil, "stock: %v %s %v", same, about, err)
	image := append(bytes.Clone(stock(Head)), "\x00local 7d6e22, from V1.81\x00"...)
	file, err = here().Encrypt(image)
	check.That(t, err == nil, "%v", err)
	same, about, err = here().Check(file)
	check.That(t, !same && strings.Contains(about, "local 7d6e22") && err == nil, "a local one: %v %s %v", same, about, err)
}
