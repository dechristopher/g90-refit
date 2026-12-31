package pictures

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The charts of the page say what the firmware does now, and the texts beside them say the same.
func TestTheChartsOfThePage(t *testing.T) {
	t.Parallel()
	var have Measured
	text, err := os.ReadFile(filepath.Join(emu.Project().Root, "web", "measured.json"))
	check.That(t, err == nil && json.Unmarshal(text, &have) == nil, "it cannot be read: %v", err)
	now := Measure(t)
	near := func(what string, a, b []float64, within float64) {
		t.Helper()
		check.Equal(t, len(a), len(b), "%s", what)
		for n := range a {
			if max(a[n], b[n]) > -90 { // what is below that, nobody hears
				check.Near(t, a[n], b[n], within, "%s, %d: go run ./cmd/docs films makes it again", what, n)
			}
		}
	}
	near("dits of stock", have.Dits.Stock, now.Dits.Stock, 0.3)
	near("dits of Refit", have.Dits.Refit, now.Dits.Refit, 0.5)
	for _, watts := range []string{"5", "20"} {
		a, b := have.Voice[watts], now.Voice[watts]
		near("voice of stock", a.Stock.DB, b.Stock.DB, 1)
		near("voice of Refit", a.Refit.DB, b.Refit.DB, 2)
		near("peaks", []float64{a.Stock.Peaks, a.Refit.Peaks}, []float64{b.Stock.Peaks, b.Refit.Peaks}, 0.5)
	}
	first := func(watts []float64) float64 { return Most(watts[:35]) }
	check.That(t, first(now.Dits.Stock) < 2 && first(now.Dits.Refit) > 18, "the first dits have %g and %g W", first(now.Dits.Stock), first(now.Dits.Refit))
}

func TestTheScreensOfThePage(t *testing.T) {
	t.Parallel()
	for _, name := range OnPage {
		check.Each(t, name, func(t *testing.T) {
			check.Equal(t, Plain(t, name).Bounds().Size().String(), "(160,128)")
			have, err := os.ReadFile(filepath.Join(emu.Project().Root, "web", "screens", name+".webp"))
			check.That(t, err == nil && bytes.HasPrefix(have, []byte("RIFF")), "nobody has made it: %v", err)
		})
	}
}
