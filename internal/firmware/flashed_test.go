package firmware

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/dechristopher/g90-refit/internal/check"
)

func on(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 23, 59, 0, 0, time.Local)
}

// daysOf is the list that a release brings along.
func daysOf(t testing.TB) *Flashed {
	t.Helper()
	f, err := here().flashed()
	check.That(t, err == nil, "%v", err)
	text, err := json.Marshal(f)
	check.That(t, err == nil && len(text) < 3000, "%d bytes, %v", len(text), err)
	var again *Flashed
	must(json.Unmarshal(text, &again))
	return again
}

func TestADayGetsIntoAFileWithoutTheKey(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	f, files := daysOf(t), ours(t)
	for unit, file := range files {
		day := func(xgf []byte) string {
			image, err := here().Decrypt(xgf)
			check.That(t, err == nil && len(daysIn(image)) == 3, "%s has not three numbers: %v", unit, err)
			return FlashedOn(image)
		}
		check.Equal(t, day(file.Data), "", "%s, as it is built", unit)
		now := file.Data
		for _, c := range []struct {
			day  time.Time
			want string
		}{{on(2026, 12, 31), "2026-12-31"}, {on(2027, 1, 1), "2027-01-01"}, {on(2028, 2, 29), "2028-02-29"}, {on(2026, 6, 6), "2026-06-06"},
			{on(2057, 12, 31), "2057-12-31"}, {on(2058, 1, 1), ""}, {on(2031, 10, 9), "2031-10-09"}, {on(2025, 12, 31), ""}, {time.Time{}, ""}} {
			next := f.On(now, c.day) // also in a file that has a day already
			check.Equal(t, day(next), c.want, "%s", unit)
			different := 0
			for at := 0; at < len(next); at += blockSize {
				if !bytes.Equal(next[at:at+blockSize], file.Data[at:at+blockSize]) {
					different++
				}
			}
			check.Equal(t, different, map[bool]int{true: 3}[c.want != ""], "%s: blocks", unit)
			now = next
		}
		check.That(t, bytes.Equal(now, file.Data), "%s is not as it was built", unit)
	}
	for _, unit := range []Unit{Head, Main} { // Xiegu's have no place for it, and a release from before has no list
		old := stocks[unit]().File
		check.That(t, bytes.Equal(f.On(old, on(2026, 12, 31)), old), "%s: Xiegu's file is another", unit)
		check.Equal(t, FlashedOn(stock(unit)), "")
		check.That(t, bytes.Equal((*Flashed)(nil).On(files[unit].Data, on(2026, 12, 31)), files[unit].Data), "there is no list")
	}
}
