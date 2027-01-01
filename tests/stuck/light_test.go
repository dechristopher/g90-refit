package stuck

import (
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The main unit tells the head that it transmits. The red light and the red TX are made of that, and the head only lets go of the microphone's key
// when it is not so.

const (
	lit       = 0x200071C7 // the head shows it
	receiver  = 0x2000D390 // the decoder's: what it does
	isOpen    = 0x4F50454E
	leftovers = 0x20014800 // from here on the main unit's memory has what was in there before power-on
	leftEnd   = 0x2002F000
	oneMs     = 0x0800ADD8
	asksAt    = Frame + 0x37
	asks      = 4
)

func says(r *Radio) bool { return r.Uint(KeyReply)>>30&1 == 1 }

// flashed is a main unit whose head starts long after it, as after flashing the head. Its memory has this in it where nothing clears it. The timer
// comes at the worst moment: when the decoder has just begun and does not know of any station yet.
func flashed(t *testing.T, left byte) *Radio {
	t.Helper()
	r := NewRadio(t, RadioView{Freq: 14_050_000, Watts: 20})
	r.Config.Bits(AtFlags, FlagBreakIn, 0)
	r.Config[asksAt-Frame] |= asks
	memory := make([]byte, leftEnd-leftovers)
	for n := range memory {
		memory[n] = left
	}
	r.Write(leftovers, memory)
	r.PowerOn(500)
	check.That(t, !says(r), "it says so without a head")
	came := false
	r.OnWrite(receiver, receiver+3, func(_, _, value int) {
		if value == isOpen && !came {
			came = true
			r.Interrupt(oneMs)
		}
	})
	r.Passes(1)
	check.That(t, came, "the decoder does not begin")
	return r
}

func TestWhatWasInTheMemoryDoesNotSayThatItTransmits(t *testing.T) {
	for _, left := range []byte{0, 0x40, 0xFF} {
		r := flashed(t, left)
		for range 30 {
			check.Equal(t, []bool{says(r), r.Transmitting()}, []bool{false, false})
			r.Passes(1)
		}
	}
}

// Whatever sets that bit, it is right again after one pass, and so it is when somebody transmits.
func TestItOnlySaysSoWhileItTransmits(t *testing.T) {
	r := flashed(t, 0)
	r.Config.Bits(AtFlags, 0, FlagBreakIn)
	r.Passes(5)
	for _, down := range []int{0, Dit | Dah, 0} {
		r.Close(down)
		r.Passes(80)
		for _, wrong := range []int{0, 1 << 30} {
			r.Put(KeyReply, r.Word(KeyReply)^wrong)
			r.Passes(1)
			check.Equal(t, []bool{says(r), r.Transmitting()}, []bool{down != 0, down != 0})
		}
	}
}

// both has the microphone's key and something else begin so close together that neither unit knows of the other one's. first: ms from the one to the
// other, less than 0 if the microphone's key is the later one.
func both(t *testing.T, patches Patches, how string, first int) *Radios {
	t.Helper()
	v := RadioView{Patches: patches, Mode: CW}
	if how == "vox" {
		v.Mode = USB
	}
	r := NewRadios(t, v)
	begin := func() { r.Main.Close(Dit | Dah) }
	if how == "vox" {
		r.Main.WithVOX(5)
		r.Head.Put(Settings+AtFlags, r.Head.Word(Settings+AtFlags)|1<<19)
		r.Head.Put(Settings+AtFlags+4, r.Main.Config.Word(AtFlags+4))
		begin = func() { r.Main.Speak(Whistle(500, 0.3, Rate/2)) }
	}
	press := func() { r.Head.Put(emu.Keys, MicKey) }
	r.Run(1500)
	if first < 0 {
		press, begin, first = begin, press, -first
	}
	press()
	r.Run(first)
	begin()
	r.Run(300)
	check.Equal(t, []any{r.Main.Transmitting(), r.Head.Byte(lit)}, []any{true, 1})
	return r
}

func ends(r *Radios) bool {
	r.Main.Close(0)
	r.Run(300)
	r.Head.Put(emu.Keys, 0)
	r.Run(3000)
	return !r.Main.Transmitting() && r.Head.Byte(lit) == 0 && r.Head.Word(Settings+AtFlags)&FlagPTT == 0
}

// Stock goes on for ever: the head waits for the main unit, and the main unit for the head.
func TestItStopsAfterPTTAndSomethingElseAtOnce(t *testing.T) {
	for _, how := range []string{"paddle", "vox"} {
		check.Each(t, how, func(t *testing.T) {
			check.That(t, !ends(both(t, Stock, how, 0)), "stock stops: then this test does not show anything")
			for _, first := range []int{-30, -10, 0, 10, 30, 60} {
				check.That(t, ends(both(t, "", how, first)), "it goes on, with %d ms between them", first)
			}
		})
	}
}

// With PTT up again and the key still down, it still transmits, and the head shows that.
func TestTheLightIsRightWhenOnlyPTTIsLetGo(t *testing.T) {
	r := both(t, "", "paddle", 0)
	r.Head.Put(emu.Keys, 0)
	r.Run(500)
	check.Equal(t, []any{r.Main.Transmitting(), r.Head.Byte(lit)}, []any{true, 1})
	r.Main.Close(0)
	r.Run(1500)
	check.Equal(t, []any{r.Main.Transmitting(), r.Head.Byte(lit)}, []any{false, 0})
}
