package stuck

import (
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// CW with PTT held, as on other radios: with Break-In off, too, the key sends then. The whole main unit, up to the converter, beside stock.

func keying(t *testing.T, patches Patches, ptt string, breakIn bool, key int) *Booth {
	t.Helper()
	b := NewBooth(t, RadioView{Mode: CW, Freq: 14_025_000, Patches: patches})
	b.Config[AtKeyType] = b.Config[AtKeyType]&^3 | byte(key)
	b.Config.Bits(AtFlags, FlagBreakIn, map[bool]int{true: FlagBreakIn}[breakIn]|FlagAllowed)
	b.Passes(10)
	if ptt != "" {
		b.Switch(ptt, true)
	}
	b.Passes(40)
	b.Clear()
	return b
}

// elements closes the key, or a paddle, so many times, for so many passes of the main loop.
func elements(b *Booth, down, up, count int) {
	b.T.Helper()
	for range count {
		b.Switch("left", true)
		b.Passes(down)
		b.Switch("left", false)
		b.Passes(up)
	}
}

// sent are the ms of what went to the converter, on and off in turn, from the first on that is on to the last.
func sent(b *Booth) (ms []float64) {
	for _, r := range Runs(Map(Abs(SentIn(b.Log)), func(v float64) Tick { return Tick{Down: v > 2e-3} })) {
		ms = append(ms, float64(r.Ms)/48)
	}
	return ms
}

// As stock does it: the same number of elements, each as long, and the transmitter stays on in between.
func TestTheKeySendsWhilePTTIsHeld(t *testing.T) {
	for _, key := range []int{HandKey, PaddleTurned} {
		for _, breakIn := range []bool{false, true} {
			for _, ptt := range []string{"key", "socket"} {
				check.Each(t, []any{ptt, breakIn, key}, func(t *testing.T) {
					var seen [2][]float64
					for n, patches := range []Patches{Stock, ""} {
						b := keying(t, patches, ptt, breakIn, key)
						if key == HandKey {
							elements(b, 12, 12, 4)
						} else {
							elements(b, 60, 40, 1) // held, as ours remembers a press and stock does not
						}
						check.Equal(t, len(b.OnAir()), len(b.Log), "blocks on the air")
						seen[n] = sent(b)
					}
					stock, ours := seen[0], seen[1]
					check.That(t, len(ours) == len(stock) && len(ours) >= 3, "%d and %d elements", len(ours), len(stock))
					for n, ms := range ours {
						check.Near(t, ms, stock[n], 4)
					}
				})
			}
		}
	}
}

func TestWithoutPTTBreakInDecides(t *testing.T) {
	for _, key := range []int{HandKey, PaddleTurned} {
		check.Each(t, key, func(t *testing.T) {
			for breakIn, count := range map[bool]int{false: 0, true: map[int]int{HandKey: 7, PaddleTurned: 5}[key]} {
				b := keying(t, "", "", breakIn, key)
				elements(b, 12, 12, 4)
				check.Equal(t, len(sent(b)), count)
			}
		})
	}
}

// With Break-In on the rest goes out, too: six elements. With it off nothing does any more: two, and a part of the third.
func TestLettingGoOfPTTInTheMiddleOfAWord(t *testing.T) {
	for _, ptt := range []string{"key", "socket"} {
		check.Each(t, ptt, func(t *testing.T) {
			for breakIn, count := range map[bool]int{true: 11, false: 5} {
				b := keying(t, "", ptt, breakIn, HandKey)
				elements(b, 12, 12, 2)
				b.Switch("left", true)
				b.Passes(6)
				b.Switch(ptt, false)
				b.Passes(6)
				b.Switch("left", false)
				b.Passes(12)
				elements(b, 12, 12, 3)
				b.Passes(150)
				check.Equal(t, len(sent(b)), count)
				check.That(t, !b.Transmitting(), "it goes on")
			}
		})
	}
}

// One counts from PTT, so CW with it held is no way around the limit.
func TestTXLimitEndsIt(t *testing.T) {
	t.Parallel()
	b := keying(t, "", "key", false, HandKey)
	b.Config.SetWord(AtExtra, limits(10, 1))
	b.Passes(20)
	elements(b, 12, 12, 1)
	b.Put(guardAt, 60*second-5)
	b.Passes(20)
	b.Clear()
	elements(b, 12, 12, 4)
	check.That(t, !b.Transmitting() && len(sent(b)) == 0, "it goes on")
}
