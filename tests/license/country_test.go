package license_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The two lines of the menu, and the question at the first start.

const (
	light  = 0x20008864 // how far the light has come up, 0 at its end
	inside = 0x20005678 // the last frame from the main unit
	heard  = 0x11530000 // the version of the main unit in it
)

// Whoever looks through the countries comes back to the license of before, and none of another country counts.
func TestALicenseBelongsToItsCountry(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.PutByte(CountryAt, Chosen|usa, 0)
	check.Equal(t, d.Value("Country"), "USA")
	d.Set("License", 2)
	seen := d.In("Country", ByKnob(2), ByDial(1), ByDial(-1), ByKnob(-2), ByDial(1))
	AreLines(t, slices.Concat(seen[1:3], seen[4:]), Line("Country", "UK"), Line("License", "Off"), Line("Country", "USA"), Line("License", "General"))
	d.Set("Country", 3)
	check.Equal(t, Values(t, d.In("License", Times(4, ByKnob(1))...)), []string{"Off", "Class N", "Class E", "Class A", "Off"})
	check.Equal(t, Values(t, d.In("License", ByKnob(-1)))[1], "Class A") // to the left of Off is the last one
}

// Where stock says that the radio was sold. In the memory can be anything that an older firmware had there, such as favorites.
func TestWhatItBeginsWith(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		saved  [2]int
		region int
		want   string
	}{{[2]int{0, 0}, 4, "USA"}, {[2]int{255, 255}, 3, "IARU Reg. 1"}, {[2]int{0, 0}, 1, "Japan"}, {[2]int{255, 0}, 0, "IARU Reg. 3"},
		{[2]int{0, 0}, 77, "USA"}, {[2]int{17, 30}, 5, "USA"}, {[2]int{Chosen | 99, 0}, 4, "USA"}, {[2]int{Chosen | uk, 0}, 1, "UK"}} {
		check.Each(t, fmt.Sprint(c.saved, c.region), func(t *testing.T) {
			d := NewSaved(t)
			d.Put(SoldInAt, c.region)
			d.PutByte(CountryAt, c.saved[0], c.saved[1])
			check.Equal(t, d.Value("Country"), c.want)
		})
	}
}

// newUnset is a radio where nobody has chosen a country, when the light is on and the main unit has answered.
func newUnset(t testing.TB) *Desk {
	t.Helper()
	d := NewSaved(t)
	d.PutByte(CountryAt, 0, 0)
	d.PutHalf(light, 0)
	d.Put(inside+4, heard)
	d.PutByte(More, 0)
	d.Put(SoldInAt, 4)
	return d
}

// below are the words that explain it, on the last two lines: gray, and the key in amber.
func below(t testing.TB, p *emu.Picture) (out []string) {
	t.Helper()
	for y, ink := range map[int]uint16{93: emu.Light, 102: emu.Amber} {
		text := emu.Reader{Picture: p, T: t}.Text(2, y, 26, emu.Small)
		check.That(t, text.On(emu.Black, ink), "line %d has the colors %x", y, text.Inks)
		out = append(out, strings.TrimSpace(text.Text))
	}
	slices.Sort(out) // EXIT, Marks
	return out
}

var explained = []string{"EXIT: not now", "Marks where you may send."}

func TestTheFirstStartAsksOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answers          []Act
		country, license string
	}{
		"both":       {[]Act{ByDial(3), Key(KeyOK), ByDial(2), Key(KeyOK)}, "Germany", "Class E"},
		"as it is":   {[]Act{Key(KeyOK), Key(KeyOK)}, "USA", "Off"},
		"not now":    {[]Act{Key(KeyExit)}, "USA", "Off"},
		"no license": {[]Act{ByKnob(6), Key(KeyOK), Key(KeyExit)}, "Japan", "Off"},
	} {
		check.Each(t, name, func(t *testing.T) {
			d := newUnset(t)
			d.Call("keep_ours")
			black := false
			d.On(usualScreen, func() { black = *d.LCD == emu.Picture{} })
			seen, asked := d.MainLoop(c.answers...)
			check.That(t, asked, "it did not ask")
			check.That(t, black, "the main screen is painted over something")
			if len(seen) > 1 {
				check.Equal(t, emu.Reader{Picture: seen[0], T: t}.Text(3, 0, 7, emu.Large).Text, "Country")
				check.Equal(t, below(t, seen[0]), explained)
			}
			check.That(t, d.Call("is_set_up") != 0, "it will ask again")
			check.That(t, d.Saved().Log[231+21]>>16&Chosen != 0, "it is not saved at once")
			seen, asked = d.MainLoop() // the next pass
			check.That(t, !asked && len(seen) == 0, "it asks again")
			check.Equal(t, []string{d.Value("Country"), d.Value("License")}, []string{c.country, c.license})
		})
	}
}

const usualScreen = 0x0800BCC0

// With 13 the list goes on to the right, and does not cover the words below it. A long name has room there, too.
func TestThereIsRoomForMoreCountries(t *testing.T) {
	t.Parallel()
	for land, right := range map[string]int{"Land": 86, "Liechtenstein": 82} {
		check.Each(t, land, func(t *testing.T) { hasRoomFor(t, land, right) })
	}
}

func hasRoomFor(t *testing.T, land string, right int) {
	const name = 0x0803C800 // room in the flash
	d := newUnset(t)
	d.Write(name, slices.Concat([]byte{0x00, 0x48, 0x70, 0x47}, emu.Words(name+8), []byte(land+"\x00"))) // ldr r0, [pc]; bx lr: all have this name
	setting := d.Address("country")
	d.PutHalf(setting+2, 12)
	d.Put(setting+12, name|1)
	seen, asked := d.MainLoop(ByDial(4), ByDial(8), Key(KeyExit))
	check.That(t, asked && len(seen) == 2, "it did not ask")
	for n, bar := range [][2]int{{0, 106}, {53, 160}} {
		p := seen[n]
		words := func(x int) (out []string) {
			for row := range 5 {
				out = append(out, strings.TrimSpace(emu.Reader{Picture: p, T: t}.Text(x, 22+13*row, len(land), emu.Small).Text))
			}
			return out
		}
		check.Equal(t, below(t, p), explained)
		check.Equal(t, words(2), []string{land, land, land, land, land})
		for x := range emu.WIDTH {
			check.Equal(t, p[15][x] == 0xFFFF, x >= bar[0] && x < bar[1], "the bar at %d", x)
		}
		if n == 1 {
			check.Equal(t, words(right), []string{land, land, land, "", ""})
		}
	}
}

func TestItWaitsForTheMainUnitAndForTheLight(t *testing.T) {
	t.Parallel()
	for name, c := range map[string][2]int{"it is not bright yet": {100, heard}, "no main unit": {0, 0}, "it goes down": {0xFFF0, 0}} {
		check.Each(t, name, func(t *testing.T) {
			d := newUnset(t)
			d.PutHalf(light, c[0])
			d.Put(inside+4, c[1])
			_, asked := d.MainLoop(Key(KeyExit))
			check.That(t, !asked, "it asks")
		})
	}
	d := newUnset(t)
	_, asked := d.MainLoop(Key(KeyExit))
	check.That(t, asked, "it never asks")
}
