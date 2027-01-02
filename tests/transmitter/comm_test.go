package transmitter

import (
	"bytes"
	"math"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The computer on the COMM jack takes the voice messages out of the radio before an update, and puts them back.

// sector is the flash of a message, as far as it is written.
func sector(c *Comm, message int) []byte {
	return bytes.TrimRight(c.Read(Sectors+message*SectorSize, SectorSize), "\xff")
}

func TestAMessageComesOutAndGoesBack(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBoothWith(t, RadioView{}))
	before, seen := sector(c, 0), c.Look()
	check.Equal(t, seen.Version, 1)
	check.Equal(t, seen.Chip[:4], []byte{0x34, 0x12, 0x78, 0x56}, "the number of the chip")
	check.Between(t, seen.Messages[0].Samples, 15000, 18000) // 2 s
	for n := 1; n < 4; n++ {
		check.Equal(t, seen.Messages[n].Samples, 0, "there is no message", n+1)
	}
	k := c.Save(0)
	check.Equal(t, sector(c, 0), before, "it is still there")

	c.Write(Sectors, slices.Repeat([]byte{0xFF}, 4*SectorSize)) // as the bootloader leaves it
	check.Equal(t, c.Look().Messages[0].Samples, 0)
	for _, n := range []int{2, 0} {
		c.Load(k, n)
		check.Equal(t, len(sector(c, n)), 0, "nothing is written before all is there")
		check.Equal(t, c.KeepIt(k, n), 0)
		check.Equal(t, sector(c, n), before, "every byte is as it was")
		check.Equal(t, c.Look().Messages[n].Samples, k.Samples)
	}
	check.Equal(t, len(c.Cells.Erased), 0, "sectors")
	check.That(t, c.Cells.Locked, "the flash is open")

	sent := c.SendAll(2)
	check.That(t, len(SentIn(c.OnAir())) > 0 && len(sent) > Rate, "it does not go on the air")
	told := c.Keep(Short(), 1) // and the radio can record
	check.Equal(t, told.State, IsSaved)
}

// 15 s is the longest: all of the RAM for it, and more than half a minute of work for the emulator at the speed of a radio.
func TestTheLongestMessage(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBooth(t, RadioView{}))
	r := emu.Rand(5)
	k := CommVoice{Samples: 120000, Loudest: 32768, Sound: make([]byte, 60000)}
	for n := range k.Sound {
		k.Sound[n] = byte(r.IntN(256))
	}
	k.Sum = SumOf(k.Sound)
	c.Load(k, 3)
	check.Equal(t, c.KeepIt(k, 3), 0)
	got := c.Save(3)
	check.That(t, bytes.Equal(got.Sound, k.Sound) && got.Samples == k.Samples && got.Loudest == k.Loudest, "it comes back as something else")

	// A message that ends in the middle of a word. The rest of that word goes along.
	k.Samples, k.Sound = 2050, k.Sound[:1028]
	k.Sum = SumOf(k.Sound)
	c.Load(k, 1)
	check.Equal(t, c.KeepIt(k, 1), 0)
	check.Equal(t, c.Save(1).Sound, k.Sound)
}

// The cable loses bytes and turns some over, a terminal sends whatever it likes, and the page asks again.
func TestWhatIsDamagedHasNoAnswer(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBoothWith(t, RadioView{}))
	k, before, r := c.Save(0), sector(c, 0), emu.Rand(3)
	data := bytes.Repeat([]byte("G90>"), 256) // the worst that can be in there
	for n := range 60 {
		whole := Request(AskPut, 1, 0, 0, data)
		if n%3 == 0 {
			whole = Request(AskLook, 0, n, 0, nil)
		}
		broken := slices.Clone(whole)
		switch at := r.IntN(len(whole)); n % 4 {
		case 0:
			broken[at] ^= 1 << r.IntN(8)
		case 1:
			broken = slices.Delete(broken, at, min(at+1+r.IntN(5), len(broken)))
		case 2:
			broken = broken[:at]
		case 3:
			broken = slices.Insert(broken, at, 0x20, 0x31)
		}
		c.Heard, c.Line = nil, broken
		c.Passes(10)
		check.Equal(t, len(c.Replies()), 0, "%d: it answers to something that is damaged", n)
		c.Line = append(c.Line, whole...) // and then once more
		c.Booth.Until(60, func() bool { return len(c.Heard) >= 16 })
		c.Passes(8)
		check.Equal(t, len(c.Replies()), 1, "answers")
	}
	for _, junk := range []string{"     1     1   ", "FA;IF;FA00014060000;", "\xfe\xfe\x70\xe0\x03\xfd", "G90>G90>G90>G90>", "G90>L"} {
		c.Heard, c.Line = nil, []byte(junk)
		c.Passes(30)
		check.Equal(t, len(c.Heard), 0, junk)
	}
	check.Equal(t, sector(c, 0), before)
	check.Equal(t, sector(c, 1), []byte{}, "nothing was asked to be kept")
	c.Passes(400)
	check.Equal(t, c.Save(0).Sound, k.Sound)
}

// What makes no sense, and what came through well but is not what the page has sent.
func TestWhatItRefuses(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBoothWith(t, RadioView{}))
	k := c.Save(0)
	size := len(k.Sound)
	for _, ask := range []struct {
		what         byte
		message      int
		at, more     int
		data         []byte
		status, size int
	}{
		{AskGet, 0, 0, 2049, nil, CommWrong, 0}, {AskGet, 0, size - 8, 9, nil, CommWrong, 0}, {AskGet, 0, size - 8, 8, nil, CommDone, 8},
		{AskGet, 1, 0, 4, nil, CommWrong, 0}, {AskGet, 0, -4, 8, nil, CommWrong, 0}, {AskPut, 1, 59000, 0, make([]byte, 1001), CommWrong, 0},
		{AskPut, 1, -4, 0, make([]byte, 8), CommWrong, 0}, {AskPut, 1, 59000, 0, make([]byte, 1000), CommDone, 0},
		{AskKeep, 1, 0, 0, Words(0, 5, 0), CommWrong, 0}, {AskKeep, 1, 0, 0, Words(120001, 5, 0), CommWrong, 0}, {AskKeep, 1, 0, 0, Words(-8, 5, 0), CommWrong, 0},
		{AskKeep, 1, 0, 0, Words(800, 32769, 0), CommWrong, 0}, {AskKeep, 1, 0, 0, Words(800, 5, 1), CommWrong, 0}, {AskKeep, 1, 0, 0, nil, CommWrong, 0},
	} {
		if ask.at < 0 {
			ask.at = int(uint32(ask.at))
		}
		r, ok := c.Asked(ask.what, ask.message, ask.at, ask.more, ask.data)
		check.That(t, ok && r.Status == ask.status && len(r.Data) == ask.size, "%c %d %d: %v %d, %d bytes", ask.what, ask.at, ask.more, ok, r.Status, len(r.Data))
	}
	c.Line = Request('Z', 0, 0, 0, nil)
	c.Heard = nil
	c.Passes(30)
	check.Equal(t, len(c.Heard), 0)
	check.Equal(t, c.Cells.Words+len(c.Cells.Erased), 0, "written or erased")
}

// Whoever is at the radio comes first.
func TestNotWhileSomebodyUsesTheMessages(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBoothWith(t, RadioView{}))
	k := c.Save(0)
	piece := k.Sound[:1024]
	no := func(why string) {
		t.Helper()
		for _, what := range []byte{AskPut, AskBoot} {
			r, ok := c.Asked(what, 1, 0, 0, map[byte][]byte{AskPut: piece}[what])
			check.That(t, ok && r.Status == CommNotNow, "%s: %c has status %d", why, what, r.Status)
		}
	}
	c.Do(RecordIt, 2)
	no("recording")
	c.Speak(Short())
	c.Passes(100)
	c.Do(StopIt, 2)
	r, ok := c.Asked(AskPut, 1, 0, 0, piece)
	check.That(t, ok && r.Status == CommNotNow, "the new recording is lost")
	check.Equal(t, c.Told().State, IsNotSaved)
	c.Do(SaveIt, 2)
	c.IsDone()
	check.Equal(t, c.Told().State, IsSaved)
	c.Do(HearIt, 0)
	no("playing")
	c.IsDone()
	c.Ask(SendIt, 0, 0)
	c.Passes(30)
	check.That(t, c.Transmitting(), "it does not send")
	check.Equal(t, c.Look().Messages[0].Samples, k.Samples, "looking is always possible")
	no("sending")
	c.IsDone()
	c.AskNothing()
	c.Live(nil)
	c.Close(Socket)
	c.Booth.Until(2000, c.Transmitting)
	r, ok = c.Asked(AskBoot, 0, 0, 0, nil)
	check.That(t, ok && r.Status == CommNotNow && c.Resets == 0, "it starts again in the middle of a transmission")
	c.Close(0)
	c.Booth.Until(2000, func() bool { return !c.Transmitting() })

	// The other way round: the head has to wait. And if the computer goes away in the middle, only for a moment.
	c.Does(AskPut, 1, 0, 0, piece)
	c.Ask(RecordIt, 2, 0)
	c.Passes(3)
	word := c.Uint(KeyReply)
	check.Equal(t, word&7, 0, "it is no answer yet")
	n := c.Booth.Until(400, func() bool { return c.Uint(KeyReply)&7 != 0 })
	check.Between(t, n, 250, 330)
	check.Equal(t, c.Told().State, IsRecording)
}

// Writing stops the processor for a moment, so nothing may be heard then. While the message arrives, the receiver goes on.
func TestTheReceiverGoesOnWhileAMessageArrives(t *testing.T) {
	t.Parallel()
	b := NewBoothWith(t, RadioView{})
	b.Stations = Hear(0.001, 1000)
	b.Passes(60)
	c := NewComm(b)
	k := c.Save(0)
	c.Clear()
	c.Load(k, 1)
	_, audio := AudioOf(c.Log)
	var least, most float64 = math.Inf(1), 0
	for at := 0; at+480 <= len(audio); at += 480 {
		level := Peak(audio[at : at+480])
		least, most = min(least, level), max(most, level)
	}
	check.That(t, least > most*0.7, "it is between %g and %g", least, most)

	silent := 0.0
	c.On(c.Address("keep_it"), func() { c.Clear() })
	c.Cells.Erased = nil
	c.Write(Sectors+SectorSize, make([]byte, 64)) // something to erase
	c.PutByte(Sectors+SectorSize, 0x43, 0x49, 0x4F, 0x56)
	c.OnWrite(0x40023C10, 0x40023C13, func(_, _, _ int) {
		if c.Cells.Erased == nil {
			_, audio := AudioOf(c.Last(8))
			silent = Peak(audio)
		}
	})
	check.Equal(t, c.KeepIt(k, 1), 0)
	check.Equal(t, c.Cells.Erased, []int{9})
	check.Equal(t, silent, 0, "the loudspeaker while the processor waits")
	c.Passes(30)
	_, audio = AudioOf(c.Last(50))
	check.That(t, Peak(audio) > most*0.7, "the receiver stays silent")
}

func TestAMessageThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBoothWith(t, RadioView{}))
	k := c.Save(0)
	c.Load(k, 1)
	c.Cells.Fails = 100
	check.Equal(t, c.KeepIt(k, 1), 2, "state")
	check.Equal(t, c.Look().Messages[1].Samples, 0)
	c.Cells.Fails = 0
	c.Load(k, 2)
	check.Equal(t, c.KeepIt(k, 2), 0, "the next one is fine")
	// The same request for the second time, because the answer to the first was lost.
	c.Load(k, 3)
	keep := Request(AskKeep, 3, 7, 0, append(Words(k.Samples, k.Loudest), Words(int(k.Sum))...))
	c.Heard, c.Line = nil, append(slices.Clone(keep), keep...)
	c.Passes(40)
	all := c.Replies()
	check.That(t, len(all) == 2 && all[0].Status == CommDone && all[1].Status == CommNotNow, "the answers are %+v", all)
	check.Equal(t, c.Look().Messages[3].Samples, k.Samples)
}

// Stock's page about itself comes every second. It may not get into an answer.
func TestStocksPageWaits(t *testing.T) {
	t.Parallel()
	const page = "\rG90 V2.2 Running,   0 day(s), 00:01:02\r\n"
	c := NewComm(NewBoothWith(t, RadioView{}))
	c.Print(page)
	check.Equal(t, string(c.Printed), page)
	c.Look()
	c.Printed = nil
	for range 3 {
		c.Passes(90)
		c.Print(page)
	}
	check.Equal(t, string(c.Printed), "", "while it talks with a computer")
	c.Passes(60)
	c.Print(page)
	check.Equal(t, string(c.Printed), page, "after that")
}

func TestItStartsAgain(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBoothWith(t, RadioView{}))
	before := sector(c, 0)
	c.Heard, c.Line = nil, Request(AskBoot, 0, 77, 0, nil)
	c.Booth.Until(20, func() bool { return c.Resets > 0 })
	all := c.Replies()
	check.That(t, len(all) == 1 && all[0].Status == CommDone && all[0].At == 77, "the answer is %+v", all)
	check.Equal(t, c.Resets, 1)
	check.Equal(t, sector(c, 0), before)
	check.Equal(t, c.Word(VoiceState), 0, "nothing in RAM may look like something that is going on")
}
