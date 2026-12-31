package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	needs "github.com/dechristopher/g90-refit/internal/check" // check is a command here
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// Xiegu's files take the place of new ones, under their names, in a folder that looks like the project. The page here keeps its own.
func TestThePageHasWhatWasBuiltLast(t *testing.T) {
	t.Parallel()
	needs.NeedsStock(t)
	real, err := firmware.Find(".")
	if err != nil {
		t.Fatal(err)
	}
	version, err := real.Version()
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := firmware.Project{Root: t.TempDir()}
	for _, name := range []string{"patches", "firmware", ".g90key"} {
		must(os.Symlink(filepath.Join(real.Root, name), filepath.Join(p.Root, name)))
	}
	page := filepath.Join(p.Root, "web", "firmware", "refit.json")
	must(os.MkdirAll(filepath.Join(p.Root, "build"), 0o755))
	built := func(unit string) string { return filepath.Join(p.Root, "build", "G90_"+unit+"Unit_v"+version+".xgf") }
	for _, unit := range []string{"Main", "Disp"} { // after the first one the other is still missing
		if err := offer(p, nil); err == nil {
			t.Errorf("without the file of the %s unit it says nothing", unit)
		}
		if _, err := os.Stat(page); err == nil {
			t.Error("the page has half a version")
		}
		data, err := os.ReadFile(filepath.Join(real.Root, "firmware", "stock", "G90_"+unit+"Unit_Fw_V1.81.xgf"))
		must(err)
		must(os.WriteFile(built(unit), data, 0o644))
	}
	must(os.MkdirAll(filepath.Dir(page), 0o755))
	must(os.WriteFile(page, []byte("an older one"), 0o644))
	must(offer(p, nil))
	text, err := os.ReadFile(page)
	must(err)
	var r firmware.Release
	must(json.Unmarshal(text, &r))
	if r.Version != version || r.Units.Main == nil || r.Units.Head == nil {
		t.Fatalf("the page has %q, main unit %v, head unit %v", r.Version, r.Units.Main != nil, r.Units.Head != nil)
	}
	for unit, name := range map[string]string{"Main": r.Units.Main.Refit.Name, "Disp": r.Units.Head.Refit.Name} {
		if name != filepath.Base(built(unit)) {
			t.Errorf("the file for the %s unit is %s", unit, name)
		}
	}
}
