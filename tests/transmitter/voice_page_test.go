package transmitter

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The page of a voice message on the head, its keys, and then both units together.

const (
	keySave = 0x14
	keyRec  = 0x12
	keyDel  = 0x11
	keyPlay = 0x24
	keyQuit = 0x22

	numberAt  = Playing + 1 // of the last command
	pageIs    = Playing + 4 // bit 7: this page, the action, and the message
	fromMain  = FromMain + 8
	popupAt   = 0x08009A54
	popupLeft = 0x200071BC // ms

	lookAtPower = 0x0800C02C // the end of the main loop
	powerTime   = 0x200071C2 // stock counts it down while POWER is held

	longPress = 0x200071C1
)

// state is an answer of the main unit: what it does, tenths of a second, and the level.
type state struct{ is, tenths, level int }

// page is the head with a main unit that only answers.
type page struct {
	*emu.Head
	what     state
	next     *state   // with the first answer to the next command
	commands [][3]int // number, message, action
	seen     int      // of them
	mute     bool     // no answers
	old      bool     // it answers as V1.102 did
	ms       int
	wait     func(ms int) // in a script
}

func newPage(t *testing.T, mode int) *page {
	t.Helper()
	p := &page{Head: emu.NewHeadIn(t, emu.Boot{Mode: mode, Pitch: 700, Freq: 14_225_000}, emu.HeadPatches()...)}
	p.Write(emu.MessagesPage, slices.Repeat([]byte{0xFF}, 2048))
	return p
}

func (p *page) answer() {
	number, does := p.Byte(numberAt), p.Byte(pageIs)
	if p.old { // it takes that for a CW message, and waits for the rest of it
		p.Put(fromMain, number|8)
		p.PutByte(FrameIsHere, 1)
		return
	}
	if n := len(p.commands); n == 0 || p.commands[n-1][0] != number {
		p.commands = append(p.commands, [3]int{number, does & 3, does >> 2 & 15})
		if p.next != nil {
			p.what, p.next = *p.next, nil
		}
	}
	if !p.mute {
		busy := 0
		if p.what.is == IsRecording || p.what.is == IsPlaying || p.what.is == IsWriting {
			busy = 8
		}
		p.Put(fromMain, number|busy|p.what.is<<4|p.what.tenths<<7|p.what.level<<15|VoiceAnswer)
		p.PutByte(FrameIsHere, 1)
	}
}

// open opens the page of a message and does this there. The script says with wait how many ms go by. It takes turns with the head.
func (p *page) open(message int, script func()) {
	p.T.Helper()
	waits, goOn := make(chan int), make(chan bool)
	p.wait = func(ms int) { waits <- ms; <-goOn }
	go func() {
		defer close(waits)
		<-goOn
		script()
	}()
	next := func() (int, bool) { goOn <- true; ms, more := <-waits; return ms, more }
	p.OnDelay = func(int) {}
	p.PutByte(FuncIsOn, 1)
	p.Call(mainPass)
	p.Put(emu.Keys, MessageKeys[message])
	p.Call(mainPass)
	left, ends, stays := 1, false, false
	p.OnDelay = func(int) {
		p.ms++
		p.answer()
		if left--; left > 0 {
			return
		}
		if ends || p.T.Failed() {
			stays = true
			p.Halt()
		} else if ms, more := next(); more {
			left = ms
		} else {
			ends, left = true, 10_000 // it may close by itself
		}
	}
	p.Put(emu.Keys, 0)
	p.Call(mainPass)
	p.OnDelay = func(int) {}
	if stays {
		check.That(p.T, p.T.Failed(), "the page stays open")
		p.T.FailNow()
	}
	if !ends {
		_, more := next()
		check.That(p.T, !more, "the page was left before the end")
	}
}

func (p *page) press(key int) {
	p.Put(emu.Keys, key)
	p.wait(5)
	p.Put(emu.Keys, 0)
	p.wait(5)
}

func (p *page) isOpen() bool { return p.Byte(pageIs) != 0 }

// since are the commands since the last time.
func (p *page) has(actions ...int) {
	p.T.Helper()
	got := Map(p.commands[p.seen:], func(c [3]int) int { return c[2] })
	p.seen = len(p.commands)
	check.Equal(p.T, slices.Concat(got, nil), slices.Concat(actions, nil), "commands")
}

// look is what the page shows: words in the middle, the time, pixels of the bright bar and of the dark one, and how many lamps of the meter are lit.
type look struct {
	State, Repeat, Hint, Time string
	Bright, Dark, Lamps       int
}

func lookAt(t testing.TB, h *emu.Head) (l look) {
	t.Helper()
	r := emu.Reader{Picture: h.LCD, T: t}
	centered := func(y, letters int, font emu.Font) string {
		x := 80 - letters*font.Width/2
		if text, err := r.TryText(x, y, letters, font); err == nil {
			return strings.TrimSpace(text.Text)
		}
		return strings.TrimSpace(r.Text(x+font.Width/2, y, letters-1, font).Text) // else it began with half a letter
	}
	l.State, l.Repeat, l.Hint = centered(18, 14, emu.Large), centered(84, 20, emu.Small), centered(98, 25, emu.Small)
	l.Time = strings.TrimSpace(r.Text(126, 5, 5, emu.Small).Text)
	const dark = 0x4208
	for x, color := range h.LCD[40] {
		check.That(t, color == 0 || x >= 5 && x < 155, "the bar is too long")
		if color == dark {
			l.Dark++
		} else if color != 0 {
			l.Bright++
		}
	}
	for x := 29; x < 149; x += 8 {
		if h.LCD[69][x] != dark {
			l.Lamps++
		}
	}
	return l
}

func (p *page) look() look { p.T.Helper(); return lookAt(p.T, p.Head) }

func (p *page) says(state, repeat, hint string) {
	p.T.Helper()
	l := p.look()
	check.Equal(p.T, []string{l.State, l.Repeat, l.Hint}, []string{state, repeat, hint})
}

// Every key does what it says, and the main unit gets each command once.
func TestThePageOfAVoiceMessage(t *testing.T) {
	t.Parallel()
	p := newPage(t, USB)
	does := func(key int, next *state, actions ...int) {
		t.Helper()
		p.next = next
		p.press(key)
		p.has(actions...)
	}
	p.open(3, func() {
		p.wait(10)
		check.Equal(t, p.commands, [][3]int{{1, 2, LookAt}})
		p.has(LookAt)
		check.Equal(t, p.look().State, "EMPTY")
		r := emu.Reader{Picture: p.LCD, T: t} // the same head and keys as on the page of a CW message
		check.That(t, r.Text(3, 0, 15, emu.Large).On(emu.Black, emu.White) && p.LCD.All(0, 16, emu.WIDTH, 17, emu.Gray), "it has another head")
		check.Equal(t, []string{r.Text(3, 0, 15, emu.Large).Text, r.Text(133, 118, 4, emu.Small).Text}, []string{"Voice Message 3", "EXIT"})
		for _, key := range []int{keyDel, keyPlay, KeyDial, 0x102, 0x104} { // there is nothing yet
			does(key, nil)
		}
		does(keyRec, &state{IsRecording, 12, 9}, RecordIt)
		check.Equal(t, p.look(), look{"RECORDING", "NO REPEAT", "ANY KEY STOPS", "1.2s", 12, 0, 9})
		does(keyQuit, &state{IsNotSaved, 34, 2}, StopIt) // any key: also this one only stops it
		check.Equal(t, p.look(), look{"NOT SAVED YET", "NO REPEAT", "", "3.4s", 34, 0, 2})
		does(keyPlay, &state{IsPlaying, 10, 0}, HearIt)
		check.Equal(t, p.look(), look{"PLAYING", "NO REPEAT", "ANY KEY STOPS", "1.0s", 10, 24, 0})
		does(keySave, &state{IsNotSaved, 34, 2}, StopIt)
		does(keyDel, &state{IsEmpty, 0, 0}, DeleteIt) // not saved: no need to ask
		does(keyRec, &state{IsRecording, 150, 15}, RecordIt)
		l := p.look()
		check.Equal(t, []any{l.Time, l.Bright, l.Dark, l.Lamps}, []any{"15.0s", 150, 0, 15})
		p.what = state{IsNotSaved, 150, 0} // full: it has stopped by itself
		p.wait(5)
		does(keyRec, &state{IsRecording, 1, 0}, RecordIt) // once more
		does(keyRec, &state{IsNotSaved, 50, 0}, StopIt)
		p.Turn(emu.Dial, 2)
		p.Turn(emu.Filter, 2)
		p.Turn(emu.Volume, 1) // it does not wait and change the volume later
		p.wait(5)
		p.says("NOT SAVED YET", "REPEAT AFTER 2.5s", "")
		p.Turn(emu.Dial, 99)
		p.wait(5)
		check.Equal(t, p.look().Repeat, "REPEAT AFTER 30.0s")
		p.Turn(emu.Dial, -55)
		p.wait(5)
		does(keySave, &state{IsWriting, 0, 0}, SaveIt)
		p.says("ONE MOMENT", "REPEAT AFTER 2.5s", "")
		does(keyRec, nil) // wait
		p.what = state{IsSaved, 50, 0}
		p.wait(405)
	})
	check.That(t, !p.isOpen() && p.Byte(FuncIsOn) == 0, "it is still open")
	check.Equal(t, p.Read(emu.MessagesPage, 328), Messages(nil, [4]byte{0, 0, 5, 0}))
}

func TestTheBarSaysWithItsColorWhatHappens(t *testing.T) {
	t.Parallel()
	p := newPage(t, USB)
	const red, green = 0x001F, 0x05E0 // as the screen has them
	p.open(1, func() {
		p.wait(10)
		for _, c := range []struct {
			key, state int
			color      uint16
		}{{keyRec, IsRecording, red}, {KeyDial, IsNotSaved, emu.White}, {keyPlay, IsPlaying, green}, {KeyDial, IsNotSaved, emu.White}} {
			p.next = &state{c.state, 34, 0} // the time is the same in all of them
			p.press(c.key)
			check.Equal(t, p.LCD[40][5:39], slices.Repeat([]uint16{c.color}, 34), "state %d", c.state)
		}
		p.press(keyQuit)
	})
}

func TestHoldingTheMicrophoneKeyRecords(t *testing.T) {
	t.Parallel()
	p := newPage(t, USB)
	ptt := func(down bool, ms int) {
		p.Put(emu.Keys, map[bool]int{true: MicKey}[down])
		p.wait(ms)
	}
	transmits := func() bool { return p.Byte(Flags)&FlagPTT != 0 }
	p.open(3, func() {
		p.wait(10)
		p.has(LookAt)
		check.Equal(t, p.look().Hint, "HOLD PTT AND SPEAK")
		p.next = &state{IsRecording, 1, 9}
		ptt(true, 200)
		p.has(TalkIt) // once, however long
		p.says("RECORDING", "NO REPEAT", "LET GO TO STOP")
		p.next = &state{IsNotSaved, 34, 0}
		ptt(false, 5)
		p.has(StopIt)
		p.next = &state{IsPlaying, 5, 0}
		p.press(keyPlay)
		p.has(HearIt)
		p.next = &state{IsRecording, 1, 0} // again, right out of listening
		ptt(true, 5)
		p.has(TalkIt)
		p.what = state{IsNotSaved, 150, 0} // full. The key is still down
		p.wait(50)
		ptt(false, 5)
		p.has()
		p.next = &state{IsRecording, 1, 0}
		ptt(true, 5)
		p.next = &state{IsNotSaved, 20, 0}
		p.Put(emu.Keys, MicKey|keyQuit) // any key, as with REC
		p.wait(5)
		p.has(TalkIt, StopIt)
		ptt(true, 50)
		ptt(false, 5)
		p.has()
		p.next = &state{IsRecording, 1, 0}
		p.press(keyRec)
		check.Equal(t, p.look().Hint, "ANY KEY STOPS")
		p.next = &state{IsNotSaved, 20, 0}
		p.press(keyRec)
		p.has(RecordIt, StopIt)
		p.next = &state{IsWriting, 0, 0}
		p.press(keySave)
		ptt(true, 50) // too late: the page closes, and waits until the key is up
		p.what = state{IsSaved, 20, 0}
		p.wait(600)
		check.That(t, !p.isOpen() && !transmits(), "it is open, or transmits")
		p.has(SaveIt)
		ptt(false, 5)
	})
	check.That(t, !transmits(), "it transmits")
}

func TestAShortPressAndAnEarlyOne(t *testing.T) {
	t.Parallel()
	p := newPage(t, USB)
	hold := func(ms int) { p.Put(emu.Keys, MicKey); p.wait(ms) }
	release := func(ms int) { p.Put(emu.Keys, 0); p.wait(ms) }
	p.open(1, func() {
		p.wait(10)
		p.mute = true // the frames take a while
		hold(20)
		release(20)
		p.has(LookAt, TalkIt, StopIt)
		hold(20)
		p.has() // the last answer is not in yet
		p.mute, p.next = false, &state{IsRecording, 1, 0}
		p.answer()
		p.wait(5)
		p.has(TalkIt)
		p.next = &state{}
		release(5)
		p.has(StopIt)
		p.what = state{IsInUse, 0, 0} // there REC does nothing, either
		p.wait(5)
		hold(5)
		release(5)
		p.has()
		p.press(keyQuit)
	})
}

// visited is a page after a visit: what it showed after every step.
type visited struct {
	*page
	seen []look
}

// visit opens a page with this answer, and does this there.
func visit(t *testing.T, what state, slot int, texts map[int]Message, voice [4]byte, steps ...func(p *page)) visited {
	t.Helper()
	v := visited{page: newPage(t, USB)}
	v.what = what
	v.Write(emu.MessagesPage, Messages(texts, voice))
	v.open(slot, func() {
		v.wait(10)
		v.seen = append(v.seen, v.look())
		for _, step := range steps {
			before := v.ms
			step(v.page)
			if v.ms > before && v.isOpen() {
				v.seen = append(v.seen, v.look())
			}
		}
	})
	return v
}

func pressing(key int) func(p *page) { return func(p *page) { p.press(key) } }
func waiting(ms int) func(p *page)   { return func(p *page) { p.wait(ms) } }
func dialing(clicks int) func(p *page) {
	return func(p *page) { p.Turn(emu.Dial, clicks); p.wait(5) }
}

// then is the answer to the next command, and now is one that comes by itself.
func then(is, tenths int) func(p *page) { return func(p *page) { p.next = &state{is, tenths, 0} } }
func now(is, tenths int) func(p *page) {
	return func(p *page) { p.what = state{is, tenths, 0}; p.wait(5) }
}
func silent(on bool) func(p *page) { return func(p *page) { p.mute = on } }

func (v visited) states() []string {
	return Map(v.seen, func(l look) string { return l.State })
}

func TestOnlyThePause(t *testing.T) {
	t.Parallel()
	texts, voice := map[int]Message{1: {Text: "CQ DE KF1BER", Pause: 7}, 4: {Text: "73"}}, [4]byte{9, 1, 2, 3}
	v := visit(t, state{IsSaved, 62, 0}, 2, texts, voice, dialing(4), pressing(keySave))
	check.Equal(t, v.commands, [][3]int{{1, 1, LookAt}}, "the recording stays where it is")
	check.Equal(t, v.seen[0], look{"SAVED", "REPEAT AFTER 0.5s", "", "6.2s", 62, 0, 0})
	check.Equal(t, v.seen[1].Repeat, "REPEAT AFTER 2.5s")
	check.Equal(t, v.Read(emu.MessagesPage, 328), Messages(texts, [4]byte{9, 5, 2, 3})) // and the CW messages, too
	v = visit(t, state{IsSaved, 62, 0}, 2, texts, voice, dialing(4), pressing(keyQuit))
	check.Equal(t, v.Read(emu.MessagesPage, 328), Messages(texts, voice))
}

func TestTheCWEditorKeepsThePauses(t *testing.T) {
	t.Parallel()
	h, voice := emu.NewHead(t, emu.HeadPatches()...), [4]byte{9, 1, 60, 3}
	h.Write(emu.MessagesPage, Messages(map[int]Message{1: {Text: "E"}}, voice))
	EditMessage(h, 1, EditKey(keyPlay, 3), SaveText)
	check.Equal(t, SavedMessages(h, voice)[1], Message{Text: "E", Pause: 1})
}

func TestDeleteAsksFirst(t *testing.T) {
	t.Parallel()
	v := visit(t, state{IsSaved, 62, 0}, 1, nil, [4]byte{}, pressing(keyDel), waiting(4050), pressing(keyDel), pressing(keyPlay), pressing(keyPlay),
		pressing(keyDel), then(IsWriting, 62), pressing(keyDel), now(IsEmpty, 0), pressing(keyQuit))
	check.Equal(t, v.states(), []string{"SAVED", "DELETE IT?", "SAVED", "DELETE IT?", "SAVED", "SAVED", "DELETE IT?", "ONE MOMENT", "EMPTY"})
	check.Equal(t, v.seen[1].Hint, "PRESS DEL AGAIN")
	v.has(LookAt, HearIt, HearIt, DeleteIt)
}

func TestWhatIsNotOursHasToBeDeletedFirst(t *testing.T) {
	t.Parallel()
	v := visit(t, state{IsInUse, 0, 0}, 1, nil, [4]byte{}, pressing(keyRec), pressing(keyPlay), pressing(keySave), pressing(keyDel), pressing(keyDel),
		pressing(keyQuit))
	first := v.seen[0]
	check.Equal(t, []string{first.State, first.Repeat, first.Hint, v.seen[4].State}, []string{"IN USE", "NO REPEAT", "DEL MAKES ROOM FOR IT", "DELETE IT?"})
	v.has(LookAt, DeleteIt)
}

func TestARecordingThatCannotBeSaved(t *testing.T) {
	t.Parallel()
	v := visit(t, state{IsNotSaved, 40, 0}, 1, nil, [4]byte{}, then(IsWriting, 40), pressing(keySave), now(HasFailed, 40), pressing(keyPlay),
		pressing(keySave), pressing(keyDel), pressing(keyQuit))
	check.Equal(t, v.states()[:3], []string{"NOT SAVED YET", "ONE MOMENT", "FAILED"})
	check.Equal(t, v.seen[2].Hint, "IT IS NOT SAVED")
	v.has(LookAt, SaveIt, HearIt, SaveIt, DeleteIt) // one can still hear it, and try again
}

func TestAPauseThatCannotBeSaved(t *testing.T) {
	t.Parallel()
	p := newPage(t, USB)
	p.what = state{IsSaved, 40, 0}
	p.Write(emu.MessagesPage, Messages(nil, [4]byte{}))
	p.Stub(0x080054F8, func([4]int) int { p.PutByte(emu.MessagesPage+100, 0x55); return 0 }) // one of them does not stick
	p.open(1, func() {
		p.wait(10)
		p.Turn(emu.Dial, 1)
		p.wait(5)
		p.Put(emu.Keys, keySave)
		p.wait(3)
		check.Equal(t, p.look().State, "FAILED")
		p.Put(emu.Keys, 0)
	})
}

func TestAMainUnitThatCannotDoIt(t *testing.T) {
	t.Parallel()
	v := visit(t, state{}, 1, nil, [4]byte{}, silent(true), pressing(keyRec), waiting(1000), pressing(keyRec), silent(false), waiting(5), pressing(keyQuit))
	check.Equal(t, v.states(), []string{"EMPTY", "EMPTY", "NO ANSWER", "NO ANSWER", "EMPTY"})
	check.Equal(t, []string{v.seen[2].Repeat, v.seen[2].Hint}, []string{"NO REPEAT", "FROM THE MAIN UNIT"})
	v.has(LookAt, RecordIt) // without an answer the keys do nothing but EXIT
	v = visit(t, state{}, 1, nil, [4]byte{}, silent(true), pressing(keyRec), pressing(keyRec), silent(false), waiting(5), pressing(keyQuit))
	v.has(LookAt, RecordIt)

	p := newPage(t, USB)
	p.old = true
	p.open(1, func() {
		p.wait(10)
		p.says("OLD MAIN UNIT", "NO REPEAT", "IT NEEDS V1.103, TOO")
		for _, key := range []int{keyRec, keyPlay, keyDel, keyDel, keySave} {
			before := p.Read(Playing, 5)
			p.press(key)
			check.Equal(t, p.Read(Playing, 5), before, "%#x", key)
		}
		p.press(keyQuit)
	})
}

// ---- a main unit that is gone. Its last frame stays there, and up to the first V2.2 the page believed that one for ever. ----

func TestTheMainUnitStopsWhileItWrites(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		before int
		keys   []int
	}{"save": {IsNotSaved, []int{keySave}}, "delete": {IsSaved, []int{keyDel, keyDel}}} {
		check.Each(t, name, func(t *testing.T) {
			p := newPage(t, USB)
			p.what = state{c.before, 40, 0}
			p.open(1, func() {
				p.wait(10)
				for n, key := range c.keys {
					if n == len(c.keys)-1 {
						p.next = &state{IsWriting, 40, 0}
					}
					p.press(key)
				}
				p.mute = true
				p.wait(8900) // an erase takes its time
				check.Equal(t, p.look().State, "ONE MOMENT")
				p.wait(200)
				check.Equal(t, []string{p.look().State, p.look().Hint}, []string{"NO ANSWER", "FROM THE MAIN UNIT"})
				p.press(keyRec)
				p.press(keySave)
				check.Equal(t, p.commands[len(p.commands)-1][2], map[string]int{"save": SaveIt, "delete": DeleteIt}[name], "without an answer no key does anything")
				p.press(keyQuit)
			})
			check.That(t, !p.isOpen(), "it is still open")
		})
	}
}

func TestTheMainUnitStopsWhileItRecords(t *testing.T) {
	t.Parallel()
	p := newPage(t, USB)
	p.open(1, func() {
		p.wait(10)
		p.next = &state{IsRecording, 12, 9}
		p.press(keyRec)
		p.mute = true
		p.wait(900)
		check.Equal(t, p.look().State, "RECORDING")
		p.wait(200)
		check.Equal(t, p.look().State, "NO ANSWER")
		p.press(keyQuit)
	})
	check.That(t, !p.isOpen(), "it is still open")
}

// It comes back after a second or two, as after every erase.
func TestTheMainUnitComesBack(t *testing.T) {
	t.Parallel()
	for _, ms := range []int{2000, 12000} {
		check.Each(t, fmt.Sprint(ms, " ms"), func(t *testing.T) {
			p := newPage(t, USB)
			p.what = state{IsNotSaved, 40, 0}
			p.open(1, func() {
				p.wait(10)
				p.next = &state{IsWriting, 40, 0}
				p.press(keySave)
				p.mute = true
				p.wait(ms)
				p.what, p.mute = state{IsSaved, 40, 0}, false
				p.wait(405)
			})
			check.That(t, !p.isOpen(), "it is still open")
		})
	}
}

// The main unit goes on without the page: TestItIsSavedEvenIfThePageIsClosedAtOnce. But first it has to know.
func TestLeavingWhileItWrites(t *testing.T) {
	t.Parallel()
	p := newPage(t, USB)
	p.Write(emu.MessagesPage, Messages(nil, [4]byte{}))
	p.what = state{IsNotSaved, 40, 0}
	p.open(2, func() {
		p.wait(10)
		p.Turn(emu.Dial, 3)
		p.wait(5)
		p.next, p.mute = &state{IsWriting, 40, 0}, true
		p.press(keySave)
		p.press(keyQuit) // too early
		check.That(t, p.isOpen() && p.look().State == "ONE MOMENT", "it is %+v", p.look())
		p.mute = false
		p.wait(5)
		p.press(keyQuit)
	})
	check.That(t, !p.isOpen(), "it is still open")
	check.Equal(t, p.Read(emu.MessagesPage, 328), Messages(nil, [4]byte{0, 3}), "the pause is saved, too")
}

// Stock looks at POWER in its main loop, and not while a page of ours is open.
func TestPowerAlsoWorksOnThePage(t *testing.T) {
	t.Parallel()
	for name, gone := range map[string]bool{"usually": false, "without the main unit": true} {
		check.Each(t, name, func(t *testing.T) {
			p, off := newPage(t, USB), 0
			p.what = state{IsNotSaved, 40, 0}
			p.Stub(lookAtPower, func([4]int) int {
				off += b2i(p.Half(powerTime) == 0 && p.Half(emu.PowerPin) == 0)
				return 0
			})
			p.open(1, func() {
				p.wait(10)
				if gone {
					p.next = &state{IsWriting, 40, 0}
					p.press(keySave)
					p.mute = true
				}
				p.PutHalf(powerTime, 3)
				p.wait(5)
				check.Equal(t, p.Half(powerTime), 1500, "nobody holds it")
				p.PutHalf(emu.PowerPin, 0)
				for left := 1500; left > 0; left -= 100 { // stock's timer does that
					p.PutHalf(powerTime, left)
					p.wait(50)
					check.That(t, p.isOpen(), "it closes too early")
				}
				p.PutHalf(powerTime, 0)
			})
			check.Equal(t, off, 1, "the main loop switches off")
		})
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestInOtherModesTheKeysBelongToCW(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{CW, CWR, LData, UData} {
		p := newPage(t, mode)
		p.Write(emu.MessagesPage, Messages(nil, [4]byte{}))
		p.mute = true
		p.open(1, func() {
			p.wait(10)
			check.Equal(t, emu.Reader{Picture: p.LCD, T: t}.Text(3, 0, 12, emu.Large).Text, "CW Message 1")
			check.Equal(t, p.Byte(pageIs), 1)
			p.press(keyQuit)
		})
		if mode == LData || mode == UData {
			p.Put(emu.Keys, MessageKeys[1])
			p.Call(mainPass)
			p.Call("send_message", 1)
			check.Equal(t, p.Byte(Playing), 0)
		}
	}
}

// inFrame is the word for messages and the flags, as they go to the main unit.
func inFrame(h *emu.Head) (word, flags int) {
	h.T.Helper()
	const frame = 0x20007604
	h.Write(frame, h.Read(Settings, 0x60))
	h.Call("before_crc")
	return h.Uint(frame + AtExtra), h.Uint(frame + AtFlags)
}

const mainPass = 0x0800D2B8

func TestNothingCanTransmitWhileThePageIsOpen(t *testing.T) {
	t.Parallel()
	h := newPage(t, USB).Head
	h.Put(Flags, 0x000300B7) // inside a band, and the microphone's key is down
	word, flags := inFrame(h)
	check.Equal(t, []int{word >> 29, flags}, []int{0, 0x300B7})
	for _, c := range [][2]int{{LookAt, 0}, {RecordIt, 3}, {DeleteIt, 1}} {
		h.PutByte(numberAt, 5)
		h.PutByte(pageIs, 0x80|c[0]<<2|c[1])
		word, flags = inFrame(h)
		check.Equal(t, []int{word &^ 63, flags}, []int{5<<29 | 29<<24 | c[0]<<8 | c[1]<<6, 0x37})
		check.Equal(t, h.Word(Flags), 0x300B7, "only in what is sent")
	}
	h.PutByte(pageIs, 0)
	_, flags = inFrame(h)
	check.Equal(t, flags, 0x300B7)
}

// windows notes those of the head: the title and the text.
func windows(h *emu.Head) *[]string {
	var seen []string
	h.Stub(popupAt, func(r [4]int) int { seen = append(seen, h.Text(r[1])+": "+h.Text(r[2])); return 0 })
	return &seen
}

func TestHoldingAKeySendsTheMessage(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{LSB, USB, AM, FM} {
		h := newPage(t, mode).Head
		h.Write(emu.MessagesPage, Messages(nil, [4]byte{0, 5}))
		h.Put(fromMain, 0)
		shown := windows(h)
		for n, pause := range []int{0, 5} {
			h.Call("send_message", n+1)
			number := h.Byte(numberAt)
			for range 3 { // again and again
				word, _ := inFrame(h)
				check.Equal(t, word&^63, number<<29|29<<24|pause<<11|SendIt<<8|n<<6)
				h.Call(mainPass)
			}
			h.Put(fromMain, number|8|IsSaved<<4|VoiceAnswer)
			h.Call(mainPass)
			check.Equal(t, h.Byte(Playing), n+1)
			h.Put(fromMain, number|IsSaved<<4|VoiceAnswer)
			h.Call(mainPass)
			word, _ := inFrame(h)
			check.Equal(t, []int{h.Byte(Playing), word >> 29}, []int{0, 0}, "it has finished")
		}
		check.Equal(t, *shown, []string{"VOICE 1: SEND", "VOICE 2: REPEAT"})
	}
}

func TestWhyItIsNotSent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		reply int
		why   string
	}{{IsEmpty<<4 | VoiceAnswer, "EMPTY"}, {IsInUse<<4 | VoiceAnswer, "EMPTY"}, {8, "OLD MAIN"}, {0, "OLD MAIN"}} {
		h := newPage(t, USB).Head
		h.Write(emu.MessagesPage, Messages(nil, [4]byte{}))
		h.Put(fromMain, 0)
		shown := windows(h)
		h.Call("send_message", 3)
		h.Call(mainPass)
		check.Equal(t, h.Byte(Playing), 3)
		h.Put(fromMain, h.Byte(numberAt)|c.reply)
		h.Call(mainPass)
		h.Call(mainPass)
		check.Equal(t, *shown, []string{"VOICE 3: SEND", "VOICE 3: " + c.why})
		check.Equal(t, []int{h.Byte(Playing), h.Word(popupLeft)}, []int{0, 2000}, "long enough to read")
	}
}

func TestACWMessageDoesNotCareAboutTheAnswersOfVoice(t *testing.T) {
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	h.Write(emu.MessagesPage, Messages(map[int]Message{1: {Text: "CQ"}}, [4]byte{}))
	h.Put(fromMain, 0)
	h.Call("send_message", 1)
	h.Call(mainPass)
	h.Put(fromMain, h.Byte(numberAt)|8)
	h.Call(mainPass)
	check.Equal(t, h.Byte(Playing), 1)
}

func TestAnyKeyStopsIt(t *testing.T) {
	t.Parallel()
	h := newPage(t, USB).Head
	h.Write(emu.MessagesPage, Messages(nil, [4]byte{}))
	pass := func(key int) { h.Put(emu.Keys, key); h.Call(mainPass) }
	for _, key := range []int{0x14, 0x41, 0x21} {
		h.Put(fromMain, 0)
		pass(MessageKeys[1])
		h.Call("send_message", 1)
		h.PutByte(longPress, 1) // as stock does when a key is held
		h.Call(mainPass)
		check.Equal(t, h.Byte(Playing), 1, "it is still down")
		pass(0)
		before := h.Read(Settings, 0x60)
		pass(key)
		word, _ := inFrame(h)
		check.Equal(t, []int{h.Byte(Playing), word >> 29}, []int{0, 0})
		pass(0)
		check.Equal(t, h.Read(Settings, 0x60), before, "%#x does something else", key)
	}
}

// Speech has no place there, and nobody would tell stock about the release.
func TestTheMicrophoneKeyOnlyStopsACWMessage(t *testing.T) {
	t.Parallel()
	h := emu.NewHead(t, emu.HeadPatches()...)
	h.Write(emu.MessagesPage, Messages(map[int]Message{2: {Text: "CQ CQ"}}, [4]byte{}))
	pass := func(key int) { h.Put(emu.Keys, key); h.Call(mainPass) }
	h.Put(fromMain, 1<<30)
	pass(MessageKeys[2])
	h.Call("send_message", 2)
	h.PutByte(longPress, 1)
	h.Call(mainPass)
	check.Equal(t, h.Byte(Playing), 2)
	pass(0)
	pass(MicKey)
	check.Equal(t, []int{h.Byte(Playing), h.Byte(Flags) & FlagPTT}, []int{0, 0})
}

// ---- both units ----

func (r radios) says(state string) {
	r.Head.T.Helper()
	check.Equal(r.Head.T, lookAt(r.Head.T, r.Head).State, state)
}

type radios struct{ *Radios }

const spokenFor = 33600 // samples of Short: 0.7 s

func newRadios(t *testing.T) radios { t.Helper(); return radios{NewRadios(t, RadioView{})} }

func (r radios) ptt() bool { return r.Head.Byte(Flags)&FlagPTT != 0 }

// Open the page, record, set a pause, save, send it, and stop it, with all of both units.
func TestFromTheKeyToTheAntenna(t *testing.T) {
	t.Parallel()
	r := newRadios(t)
	head, main := r.Head, r.Main
	head.PutByte(wattsAt, 20) // with the 1 W it starts with, the power control flattens everything
	r.Run(300)
	head.PutByte(FuncIsOn, 1)
	r.Press(MessageKeys[2])
	r.Run(250)
	r.says("EMPTY")
	check.Equal(t, main.Word(KeyReply)>>4&7, IsEmpty)
	r.Press(keyRec)
	r.Run(400)
	main.Speak(Short()[:spokenFor])
	r.Run(700)
	r.says("RECORDING")
	check.That(t, lookAt(t, head).Bright >= 5 && !main.Transmitting(), "the page is %+v", lookAt(t, head))
	main.Speak(nil)
	r.Run(150)
	r.Press(keyRec)
	r.Run(100)
	r.says("NOT SAVED YET")
	head.Turn(emu.Dial, 1)
	r.Run(20)
	check.Equal(t, lookAt(t, head).Repeat, "REPEAT AFTER 0.5s")
	r.Press(keySave)
	r.Run(900)
	check.That(t, !r.InPage() && head.Byte(pageIs) == 0, "the page is open")
	check.Equal(t, head.Read(emu.MessagesPage, 328), Messages(nil, [4]byte{0, 1}))
	check.That(t, main.Word(Sectors+SectorSize) != -1 && !main.Transmitting(), "it is not saved, or it transmits")

	main.Clear()
	r.Message(2)
	r.Run(50)
	check.That(t, main.Transmitting(), "it does not send")
	var times [][]Row
	for len(times) < 3 || len(times[2]) <= 150 { // and 0.1 s of the third time
		check.That(t, len(main.Log) < 9000, "it does not repeat")
		r.Run(20)
		times = nil
		for n, row := range main.Log {
			if row.Transmitting && (n == 0 || !main.Log[n-1].Transmitting) {
				times = append(times, nil)
			}
			if row.Transmitting {
				times[len(times)-1] = append(times[len(times)-1], row)
			}
		}
	}
	second := Abs(SentIn(times[1])) // the first after power-on starts softly
	r.Press(0x41)                   // any key
	r.Run(40)
	check.That(t, !main.Transmitting() && head.Byte(Playing) == 0, "it goes on")
	r.Run(700)
	check.That(t, !main.Transmitting(), "it comes again")
	live := Abs(main.Live(Short()[:spokenFor]))
	check.That(t, Unlike(second, live) < 2 && Most(second) > 0.03, "it differs by %g dB, up to %g", Unlike(second, live), Most(second))
}

// As the owner saw it on the radio, with both units: "ONE MOMENT", and then nothing worked any more, not even POWER.
func TestTheMainUnitIsGone(t *testing.T) {
	t.Parallel()
	r := newRadios(t)
	r.Run(300)
	r.Head.PutByte(FuncIsOn, 1)
	r.Press(MessageKeys[2])
	r.Run(250)
	r.Press(keyRec)
	r.Run(400)
	r.Main.Speak(Short()[:spokenFor])
	r.Run(700)
	r.Press(keyRec)
	r.Run(100)
	r.says("NOT SAVED YET")
	r.Press(keySave)
	r.Run(20)
	r.says("ONE MOMENT")
	r.Gone = true
	r.Run(9000)
	r.says("NO ANSWER")
	check.That(t, r.InPage(), "the page has closed by itself")
	r.Press(keyQuit)
	check.That(t, !r.InPage() && r.Head.Byte(pageIs) == 0, "the page is open")
}

// Its key is on the head, and stock does not look at it while the main unit transmits by itself.
func TestTheMicrophoneKeyTakesOverFromAMessage(t *testing.T) {
	for _, held := range []int{500, 25} {
		check.Each(t, held, func(t *testing.T) {
			r := newRadios(t)
			head, main := r.Head, r.Main
			main.Keep(Short()[:spokenFor], 1)
			r.Run(300)
			for range 2 { // also when it has been done before
				r.Message(2)
				r.Run(300)
				check.That(t, main.Transmitting() && main.Word(KeyReply)>>30&1 != 0 && !r.ptt(), "it does not send")
				main.Clear()
				head.Put(emu.Keys, MicKey)
				r.Run(held)
				check.Equal(t, len(main.OnAir()), len(main.Log), "there is a gap")
				check.That(t, head.Byte(Playing) == 0 && r.ptt(), "the message goes on")
				check.That(t, held < 100 || main.Word(KeyReply)>>30&1 == 0, "the main unit still sends by itself")
				head.Put(emu.Keys, 0)
				r.Run(200)
				check.That(t, !main.Transmitting() && !r.ptt(), "it goes on")
				r.Run(500)
				check.That(t, !main.Transmitting(), "it comes again")
			}
		})
	}
}

// Hold it, speak, let go, save and send, with all of both units. Nothing is on the air before, whatever is down when the page closes.
func TestRecordingWithTheMicrophoneKey(t *testing.T) {
	t.Parallel()
	r := newRadios(t)
	head, main := r.Head, r.Main
	nothing := func() { t.Helper(); check.Equal(t, len(main.OnAir()), 0, "blocks on the air") }
	head.PutByte(wattsAt, 20)
	r.Run(300)
	main.Clear()
	head.PutByte(FuncIsOn, 1)
	r.Press(MessageKeys[1])
	r.Run(250)
	head.Put(emu.Keys, MicKey)
	r.Run(150)
	main.Speak(Short()[:spokenFor])
	r.Run(700)
	r.says("RECORDING")
	check.Equal(t, lookAt(t, head).Hint, "LET GO TO STOP")
	main.Speak(nil)
	r.Run(150)
	head.Put(emu.Keys, 0)
	r.Run(150)
	r.says("NOT SAVED YET")
	check.Between(t, float64(main.Word(VoiceLength))/8000, 0.75, 0.9, "all of the 0.7 s of speech, and little else")
	r.Press(keySave)
	head.Put(emu.Keys, MicKey) // and it stays down
	r.Run(1500)
	check.That(t, r.InPage(), "the page is closed")
	nothing()
	head.Put(emu.Keys, 0)
	r.Run(300)
	check.That(t, !r.InPage() && head.Byte(pageIs) == 0, "the page is open")
	nothing()
	r.Message(1)
	r.Run(1200) // the first after power-on starts softly
	main.Clear()
	r.Message(1)
	r.Run(1200)
	check.That(t, !main.Transmitting(), "it does not end")
	sent := Abs(SentIn(main.OnAir()))
	live := Abs(main.Live(Short()[:spokenFor]))
	check.That(t, Unlike(sent, live) < 2 && Most(sent) > 0.03, "it differs by %g dB, up to %g", Unlike(sent, live), Most(sent))
}

func TestTheMicrophoneKeyDuringThePause(t *testing.T) {
	t.Parallel()
	r := newRadios(t)
	head, main := r.Head, r.Main
	main.Keep(Short()[:16800], 1)
	head.Write(emu.MessagesPage, Messages(nil, [4]byte{0, 8}))
	r.Run(300)
	r.Message(2)
	r.Run(700)
	check.That(t, !main.Transmitting() && head.Byte(Playing) == 2, "it does not wait")
	head.Put(emu.Keys, MicKey)
	r.Run(300)
	check.That(t, main.Transmitting() && head.Byte(Playing) == 0 && main.Word(KeyReply)>>30&1 == 0, "the key does not transmit")
	head.Put(emu.Keys, 0)
	r.Run(200)
	check.That(t, !main.Transmitting() && !r.ptt(), "it goes on")
	r.Run(5000)
	check.That(t, !main.Transmitting(), "it comes again")
}
