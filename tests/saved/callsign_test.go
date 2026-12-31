// Package saved_test checks that what somebody has set is still there: after POWER, without the DC cable, after flashing, and with another firmware.
package saved_test

import (
	"bytes"
	"math/bits"
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The callsign of the start-up screen. Stock keeps it in a page of the flash that is erased together with the old firmware, so there is a copy.

const (
	callsignAt   = 0x2000587C
	callsignSize = 28
	keptAt       = 0x7E0 // in the page of the messages
	copyOfV1149  = 0x488 // in the page of the settings
	switchOff    = 0x0800FF44
	factoryReset = 0x08010208
	someRoom     = 0x20009000
)

var (
	noCallsign = bytes.Repeat([]byte{0xFF}, callsignSize)
	stock      = []string{"head"}
)

// asSaved is what stock's editor leaves.
func asSaved(callsign string) []byte {
	out := make([]byte, callsignSize)
	if callsign != "" {
		copy(out, emu.Words(0xAA, len(callsign)))
		copy(out[8:], callsign)
	}
	return out
}

// owned is a radio of somebody with a callsign. Its flash goes on, and its memory does not.
type owned struct {
	*emu.Flash
	h     *emu.Head
	stock bool // the firmware
}

// three are the pages: of the callsign, the settings and the messages.
type three [3][]byte

var newFlash = three{noCallsign, emu.Erased, emu.Erased}

func newOwned(t testing.TB, patches []string, flash three) *owned {
	t.Helper()
	h := emu.NewHead(t, patches...)
	h.Write(emu.CallsignPage, flash[0])
	h.Write(emu.SettingsPage, flash[1])
	h.Write(emu.MessagesPage, flash[2])
	h.Write(emu.WordsPage, emu.Erased)
	r := &owned{h.Flash(), h, len(patches) == 1}
	h.Write(callsignAt, make([]byte, callsignSize))
	bench.PowerOn(h)
	return r
}

func ownedBy(t testing.TB, callsign string) *owned {
	t.Helper()
	return newOwned(t, emu.HeadPatches(), newFlash).edit(callsign)
}

func (r *owned) flash() three {
	return three{r.h.Read(emu.CallsignPage, callsignSize), r.h.Read(emu.SettingsPage, 0x800), r.h.Read(emu.MessagesPage, 0x800)}
}

// kept is the copy.
func (r *owned) kept() []byte { return r.h.Read(emu.MessagesPage+keptAt, callsignSize) }

// edit is the callsign editor: all is deleted, this written, and SAVE. For stock's that is what it does once the letters are in the memory. If they have
// been deleted, it leaves the old ones there.
func (r *owned) edit(callsign string) *owned {
	r.h.T.Helper()
	if !r.stock {
		bench.EditCallsign(r.h, slices.Concat(slices.Repeat([]bench.Edit{bench.EditKey(bench.KeyNB, 3)}, 19), bench.EditTypedCallsign(callsign), []bench.Edit{bench.SaveText})...)
		return r
	}
	if callsign != "" {
		r.h.Write(callsignAt, asSaved(callsign))
	} else {
		r.h.Write(callsignAt, make([]byte, 8))
	}
	r.h.SetReg(emu.SP, r.h.Stack)
	r.h.RunCode(0x0800F87A, 0x0800F87E)
	return r
}

func (r *owned) off() *owned { r.h.T.Helper(); r.h.Call(switchOff); return r }

// again is switched on again.
func (r *owned) again(patches ...string) *owned {
	r.h.T.Helper()
	if len(patches) == 0 {
		patches = emu.HeadPatches()
	}
	return newOwned(r.h.T, patches, r.flash())
}

// flashed is as well, but before that the bootloader has erased all below 0x0803e000, or left something there.
func (r *owned) flashed(left ...byte) *owned {
	r.h.T.Helper()
	flash := r.flash()
	flash[0] = noCallsign
	if len(left) > 0 {
		flash[0] = left
	}
	return newOwned(r.h.T, emu.HeadPatches(), flash)
}

// has looks at what the start-up screen shows. Stock's editor reads the page, so that has to be the same.
func (r *owned) has(callsign string) {
	r.h.T.Helper()
	page, ram := r.h.Read(emu.CallsignPage, callsignSize), r.h.Read(callsignAt, callsignSize)
	check.Equal(r.h.T, page, ram, "the page and the memory")
	check.That(r.h.T, !r.IsOpen(), "the flash is still open")
	now := ""
	if head := emu.AsWords(ram[:8]); head[0] == 0xAA {
		now = string(ram[8 : 8+head[1]])
	}
	check.Equal(r.h.T, now, callsign, "the callsign")
}

func (r *owned) hasErased(pages ...int) {
	r.h.T.Helper()
	check.That(r.h.T, slices.Equal(r.Erased, pages), "erased were %#x, not %#x", r.Erased, pages)
}

// message saves a CW message, as its editor does.
func (r *owned) message(n int, text string) {
	r.h.T.Helper()
	const size, all = 80, 4 + 4*80
	page := make([]byte, all)
	if old := r.h.Read(emu.MessagesPage, all); string(old[:4]) == "CWM1" {
		copy(page, old)
	}
	copy(page, "CWM1")
	one := make([]byte, size)
	one[0] = byte(len(text))
	copy(one[2:], text)
	copy(page[4+(n-1)*size:], one)
	total := uint32(0)
	for _, word := range emu.AsWords(page) {
		total = bits.RotateLeft32(total, 5) ^ uint32(word)
	}
	r.h.Write(emu.MessagesPage, append(page, emu.Words(int(total))...))
	r.says(n, text)
}

func (r *owned) says(n int, text string) {
	r.h.T.Helper()
	r.h.Write(someRoom, make([]byte, 80))
	r.h.Call("message_text", n, someRoom, 80)
	check.Equal(r.h.T, r.h.Text(someRoom), text, "message %d", n)
}

func TestTheCallsignIsStillThereAfterFlashing(t *testing.T) {
	t.Parallel()
	for _, callsign := range []string{"KF1BER", "K", "NR7Y/QRP", "KI7QCF/P PORTABLE 1"} {
		check.Each(t, callsign, func(t *testing.T) {
			r := ownedBy(t, callsign).off().flashed()
			r.has(callsign)
			r.hasErased(emu.CallsignPage) // it is written back once
			for range 2 {
				r = r.off().again()
				r.has(callsign)
				r.hasErased() // and not with every start
			}
			r.off().flashed().has(callsign) // the next time as well
		})
	}
}

func TestInStockItIsGone(t *testing.T) {
	t.Parallel()
	r := newOwned(t, stock, newFlash).edit("KF1BER").off()
	r.again(stock...).has("KF1BER")
	flash := r.flash()
	flash[0] = noCallsign
	newOwned(t, stock, flash).has("")
}

// The DC cable is pulled while the settings are saved, after any number of words. V1.149 had the callsign at the end of them, and saved them with the
// last of the power: it was gone after the next flash, and nothing else, so nobody could see why.
func TestThePowerMayFailAtAnyMoment(t *testing.T) {
	t.Parallel()
	ours := make([]int, 0x80)
	for n := range ours {
		ours[n] = n + 1
	}
	r := ownedBy(t, "KF1BER").off().again()
	r.message(2, "CQ POTA KF1BER")
	r.h.PutByte(bench.OurSaved, ours...)
	r.h.PutByte(bench.Newer, 1, 2, 3, 1, 4, 5, 6, 7)
	before := r.flash()
	r.Forget()
	r.off()
	whole := r.Words
	check.Between(t, whole, 281, 339, "words")
	moments := []int{0, 1, 24, 100, 226, 227, 228}
	for words := whole - 9; words <= whole; words++ {
		moments = append(moments, words)
	}
	for _, words := range moments {
		check.Each(t, words, func(t *testing.T) {
			cut := newOwned(t, emu.HeadPatches(), before)
			cut.h.PutByte(bench.OurSaved, ours...)
			cut.Forget()
			cut.Power = float64(1 + words)
			cut.off()
			cut.hasErased(emu.SettingsPage)
			check.Equal(t, cut.flash()[2], before[2], "the messages")
			after := cut.flashed()
			after.has("KF1BER")
			after.says(2, "CQ POTA KF1BER")
		})
	}
}

// The flash wears out, and what is not written cannot get lost.
func TestSwitchingOffOnlyWritesTheSettings(t *testing.T) {
	t.Parallel()
	r := ownedBy(t, "KF1BER").off().again()
	for range 3 {
		r.Forget()
		r.off()
		r.hasErased(emu.SettingsPage)
		r = r.again()
		r.hasErased()
		check.Equal(t, r.Words, 0, "words at the start")
	}
}

// They are in the same page. It is only erased for another callsign, and then they are written again.
func TestTheMessagesStay(t *testing.T) {
	t.Parallel()
	r := newOwned(t, emu.HeadPatches(), newFlash)
	say := func(texts ...string) {
		t.Helper()
		for n, text := range texts {
			r.says(n+1, text)
		}
	}
	r.message(1, "CQ CQ DE KF1BER")
	r.message(4, "TU 73")
	for range 2 { // the first time its place is still free, and the second time there is nothing new
		r.Forget()
		r.edit("KF1BER")
		r.hasErased(emu.CallsignPage)
		say("CQ CQ DE KF1BER", "", "", "TU 73")
	}
	r.edit("NR7Y").edit("").edit("K4SWL")
	say("CQ CQ DE KF1BER", "", "", "TU 73")
	r = r.off().flashed()
	r.has("K4SWL")
	say("CQ CQ DE KF1BER", "", "", "TU 73")
}

// The pause of a voice message goes the same way as SAVE in the editor of a CW message.
func TestANewMessageLeavesTheCallsign(t *testing.T) {
	t.Parallel()
	r := ownedBy(t, "KF1BER")
	r.message(3, "QRZ? KF1BER")
	r.Forget()
	check.Equal(t, r.h.Call("keep_voice_pause", 2, 7), 1, "saved")
	r.hasErased(emu.MessagesPage)
	check.Equal(t, r.h.Call("voice_pause", 2), 7, "the pause")
	r.says(3, "QRZ? KF1BER")
	r.flashed().has("KF1BER")
}

// SAVE in the editor is enough, and a new one replaces the old one everywhere.
func TestItDoesNotHaveToBeSwitchedOffProperly(t *testing.T) {
	t.Parallel()
	ownedBy(t, "NR7Y").off().again().edit("K4SWL").flashed().has("K4SWL")
}

func TestOneThatIsAsLongAsTheLastOne(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]string{{"K4SWL", "KF1BE"}, {"KF1BER", "KF1BEQ"}, {"KI7QCF PORTABLE 7 A", "KI7QCF PORTABLE 7 B"}} {
		check.Each(t, c[1], func(t *testing.T) {
			r := ownedBy(t, c[0]).edit(c[1])
			check.Equal(t, r.kept(), asSaved(c[1]))
			r.flashed().has(c[1])
		})
	}
}

func TestADeletedOneDoesNotComeBack(t *testing.T) {
	t.Parallel()
	r := ownedBy(t, "KF1BER").off().again().edit("")
	check.Equal(t, r.kept(), noCallsign)
	r.again().has("")
	r.flashed().has("")
	r = r.off().again()
	r.has("")
	r.hasErased()
}

func TestNorOneThatAnOlderFirmwareHasDeleted(t *testing.T) {
	t.Parallel()
	r := ownedBy(t, "KF1BER").off().again(stock...).edit("").again()
	r.has("")
	check.Equal(t, r.kept(), noCallsign)
	r.flashed().has("")
}

func TestNorOneThatAFactoryResetHasErased(t *testing.T) {
	t.Parallel()
	r := ownedBy(t, "KF1BER").off().again()
	r.message(1, "CQ")
	r.has("KF1BER")
	r.h.Call(factoryReset)
	r.has("")
	check.Equal(t, r.kept(), noCallsign)
	r.says(1, "CQ")
	r.again().has("")
	r.flashed().has("")
}

func TestOneFromBeforeThisFirmwareIsCopied(t *testing.T) {
	t.Parallel()
	r := newOwned(t, stock, newFlash).edit("KF1BER").off()
	check.Equal(t, r.flash()[2], emu.Erased)
	r = r.again() // as if it had come with it
	r.has("KF1BER")
	r.hasErased()
	check.Equal(t, r.kept(), asSaved("KF1BER"))
	r.flashed().has("KF1BER") // it does not even have to be switched off before
}

func TestTheCopyOfV1149IsUsedOnce(t *testing.T) {
	t.Parallel()
	settings := newOwned(t, emu.HeadPatches(), newFlash).off().flash()[1]
	copy(settings[copyOfV1149:], asSaved("KF1BER"))
	r := newOwned(t, emu.HeadPatches(), three{noCallsign, settings, emu.Erased})
	r.has("KF1BER")
	check.Equal(t, r.kept(), asSaved("KF1BER"))
	r.off()
	check.That(t, !bytes.Equal(r.flash()[1][copyOfV1149:][:8], asSaved("KF1BER")[:8]), "the old copy is still there")
	r.edit("NR7Y").flashed().has("NR7Y")
}

// If an older firmware has changed it since, the copy is out of date.
func TestTheOneInStocksPageCounts(t *testing.T) {
	t.Parallel()
	r := ownedBy(t, "NR7Y").off().flashed(asSaved("K4SWL")...)
	r.has("K4SWL")
	r.hasErased(emu.MessagesPage)
	r.flashed().has("K4SWL")
}

func someBytes(seed, size int) []byte {
	r, out := emu.Rand(seed), make([]byte, size)
	for n := range out {
		out[n] = byte(r.IntN(256))
	}
	return out
}

// That the page is all ones after flashing is a guess: nobody can read it on the radio.
func TestWhateverTheBootloaderLeavesThere(t *testing.T) {
	t.Parallel()
	for name, left := range map[string][]byte{
		"erased":     noCallsign,
		"one byte":   bytes.Repeat([]byte{0x5A}, callsignSize),
		"filled up":  bytes.Repeat([]byte{0x1A}, callsignSize),
		"anything":   someBytes(1, callsignSize),
		"half of it": append(asSaved("KF1BER")[:4], noCallsign[:24]...),
	} {
		check.Each(t, name, func(t *testing.T) { ownedBy(t, "KF1BER").off().flashed(left...).has("KF1BER") })
	}
}

func TestWhatIsNoCallsignIsNotTakenForOne(t *testing.T) {
	t.Parallel()
	one := asSaved("KF1BER")
	withLength := func(n int, text string) []byte {
		return slices.Concat(one[:4], emu.Words(n), []byte(text), make([]byte, 20-len(text)))
	}
	for name, junk := range map[string][]byte{
		"erased":           noCallsign,
		"deleted":          make([]byte, callsignSize),
		"no letters":       withLength(0, "KF1BER"),
		"too long":         withLength(20, "XXXXXXXXXXXXXXXXXXXX"),
		"cut off":          slices.Concat(one[:4], noCallsign[:24]),
		"one byte":         bytes.Repeat([]byte{0x5A}, callsignSize),
		"nearly":           append([]byte{0xAB}, one[1:]...),
		"without the sign": slices.Concat(make([]byte, 4), one[4:]),
	} {
		for page, at := range map[int]int{1: copyOfV1149, 2: keptAt} {
			check.Each(t, name+map[int]string{1: " from V1.149", 2: " now"}[page], func(t *testing.T) {
				flash := three{noCallsign, newOwned(t, emu.HeadPatches(), newFlash).off().flash()[1], bytes.Clone(emu.Erased)}
				copy(flash[page][at:], junk)
				r := newOwned(t, emu.HeadPatches(), flash)
				check.Equal(t, r.h.Read(callsignAt, callsignSize), noCallsign)
				r.hasErased()
				check.Equal(t, r.Words, 0, "words")
				r.edit("KF1BER").flashed().has("KF1BER") // and it is no obstacle
			})
		}
	}
}

// The settings are the same with a callsign and without one.
func TestNothingElseChanges(t *testing.T) {
	t.Parallel()
	with, without := ownedBy(t, "KF1BER").off().flash(), newOwned(t, emu.HeadPatches(), newFlash).off().flash()
	check.Equal(t, with[1], without[1], "the settings")
	check.Equal(t, without[2], emu.Erased, "the messages without one")
	check.Equal(t, with[2], slices.Concat(emu.Erased[:keptAt], asSaved("KF1BER"), emu.Erased[:4]), "the messages with one")
}
