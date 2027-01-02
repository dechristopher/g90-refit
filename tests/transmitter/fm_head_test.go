package transmitter

import (
	"fmt"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// FM for repeaters, on the head: when it asks the main unit for what.

const savedFM = OurSaved + 84

// inTheBand is a radio in FM on 29.64 MHz, VFO A, where a repeater sends.
func inTheBand(t *testing.T, fm int) *Desk {
	t.Helper()
	d := NewSaved(t)
	d.PutHalf(savedFM, fm)
	d.PutByte(Settings+0x36, 0)
	tuned(d, 0, 29_640_000, FM)
	return d
}

func tuned(d *Desk, vfo, hz, mode int) {
	d.Put(Settings+AtFreq+16*vfo, hz)
	d.PutByte(Settings+AtMode+16*vfo, mode)
}

// asks is what goes to the main unit: our byte, or -1 if it is the number of the memory channel.
func asks(d *Desk) int {
	d.T.Helper()
	const channel = 9
	d.PutByte(0x20007604+AtFM, channel) // stock has copied it there
	less, fm := frameByte(d), d.Byte(0x20007604+AtFM)
	check.Equal(d.T, less&3, 0, "the power below 1 W")
	if less&FMIsOurs != 0 {
		return fm
	}
	check.Equal(d.T, fm, channel, "the memory channel")
	return -1
}

func TestWhatIsAskedForInTheBand(t *testing.T) {
	t.Parallel()
	const all = 13 | WideFM | Shifted
	d := inTheBand(t, all)
	for _, c := range []struct{ hz, mode, want int }{
		{29_640_000, FM, all}, {29_610_000, FM, all}, {29_700_000, FM, all},
		{29_609_990, FM, 13 | WideFM}, {29_600_000, FM, 13 | WideFM}, {29_540_000, FM, 13 | WideFM}, {29_000_000, FM, 13 | WideFM}, // no shift from there
		{28_999_990, FM, -1}, {28_500_000, FM, -1}, {14_250_000, FM, -1}, // not wide, and no repeaters
		{29_640_000, AM, -1}, {29_640_000, USB, -1}, {29_640_000, CW, -1},
		{29_700_010, FM, 13 | WideFM},
	} {
		tuned(d, 0, c.hz, c.mode)
		check.Equal(t, asks(d), c.want, c)
	}
}

// With split the other VFO is the one that transmits, and where.
func TestWithSplitThereIsNoShift(t *testing.T) {
	t.Parallel()
	d := inTheBand(t, 13|Shifted)
	tuned(d, 1, 29_650_000, FM)
	d.PutByte(Settings+0x24, d.Byte(Settings+0x24)|2)
	check.Equal(t, asks(d), 13)
	tuned(d, 1, 14_250_000, USB)
	check.Equal(t, asks(d), -1, "it does not transmit in FM")
	d.PutByte(Settings+0x24, d.Byte(Settings+0x24)&^2)
	check.Equal(t, asks(d), 13|Shifted)
	d.PutByte(Settings+0x36, 1) // VFO B
	check.Equal(t, asks(d), -1)
}

// Of those the head has never saved, and where a favorite was up to V2.1, and of an older main unit, which would send 1 W instead of less.
func TestUsuallyItAsksForNothing(t *testing.T) {
	t.Parallel()
	for _, junk := range []int{0xFFFF, 0, 0x0D33, 0x00FF, 51, 0xFF0D} {
		d := inTheBand(t, junk)
		check.Equal(t, asks(d), -1, "%#x", junk)
		check.Equal(t, []string{d.Value("FM Tone"), d.Value("FM Shift"), d.Value("FM Deviation")}, []string{"Off", "Off", "Narrow"}, "%#x", junk)
	}
	for _, version := range []int{0, 0x181, 0x200, 0x201, 0x1162} {
		d := inTheBand(t, 13|WideFM|Shifted)
		d.PutHalf(MainNumber, version)
		check.Equal(t, asks(d), -1, "%#x", version)
	}
}

func TestTheSettingsInTheMenu(t *testing.T) {
	t.Parallel()
	d := inTheBand(t, 0xFFFF)
	names := []string{}
	for n := range CTCSS {
		d.Set("FM Tone", 1)
		check.Equal(t, asks(d), n+1)
		names = append(names, d.Value("FM Tone"))
	}
	for n, hz := range CTCSS {
		check.Equal(t, names[n], fmt.Sprintf("%.1f Hz", hz))
	}
	d.Set("FM Tone", 1)
	check.Equal(t, d.Value("FM Tone"), "254.1 Hz", "behind the last one")
	d.Set("FM Shift", 1)
	d.Set("FM Deviation", 1)
	check.Equal(t, []string{d.Value("FM Shift"), d.Value("FM Deviation")}, []string{"-100 kHz", "Wide"})
	check.Equal(t, asks(d), 50|WideFM|Shifted)
	d.Set("FM Tone", -50)
	check.Equal(t, asks(d), WideFM|Shifted)
	d.Set("FM Shift", -1)
	d.Set("FM Deviation", -1)
	check.Equal(t, asks(d), -1)
}

// The head's frame, and what the main unit then sends.
func TestBothUnitsTogether(t *testing.T) {
	t.Parallel()
	r := NewRadios(t, RadioView{Mode: FM, Freq: 29_640_000})
	r.Head.PutHalf(savedFM, 20|WideFM|Shifted)
	r.Head.PutHalf(MainNumber, Version())
	r.Run(300)
	check.Equal(t, []int{int(r.Main.Config[AtLess]), int(r.Main.Config[AtFM])}, []int{FMIsOurs, 20 | WideFM | Shifted})
	s := SenderOf(r.Main.Radio)
	s.Config.Bits(AtFlags, 0, FlagAllowed)
	check.Near(t, size(turned(s, make([]float64, 24000)), CTCSS[19]), 600, 10, "Hz of deviation")
}
