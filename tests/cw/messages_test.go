package cw

import (
	"maps"
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// CW messages: both units together, from the key that is held to the Morse that the main unit sends, and the editor.

func trim(s string) string    { return strings.TrimSpace(s) }
func words(s string) []string { return strings.Fields(s) }

func endsWith(t *testing.T, s, end string) {
	t.Helper()
	check.That(t, strings.HasSuffix(s, end), "%q does not end with %q", s, end)
}

// one is a radio with some messages, at this speed.
func one(t *testing.T, wpm int, messages map[int]Message) *Shack {
	t.Helper()
	return NewShack(t, ShackView{Messages: messages, Keyer: AtPaddle(wpm)})
}

// settings are those that the user can change with a key, to see that none was.
func settings(s *Shack) []byte { return s.Head.Read(Settings, 0x54) }

func lastOf(s *Shack, ms int) []Tick { return s.Log()[len(s.Log())-ms:] }

func quiet(s *Shack) bool {
	return !slices.ContainsFunc(s.Log(), func(t Tick) bool { return t != Tick{} })
}

func TestHoldAKeyAndTheMessageIsSent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		wpm, message int
		text         string
	}{{20, 1, "CQ TEST DE KF1BER/P"}, {45, 2, "5NN TU"}, {38, 3, "73 = GL? + (>"}, {50, 4, "E"},
		{60, 1, "THE QUICK BROWN FOX JUMPS OVER THE LAZY DOG 0123456789 0123456789 ,./?=+(>"}} {
		check.Each(t, c.text[:1]+name(c.wpm), func(t *testing.T) {
			s := one(t, c.wpm, map[int]Message{c.message: {Text: c.text}, c.message%4 + 1: {Text: "WRONG"}})
			s.Run(300) // the stock loop settles a few status bits first
			before := settings(s)
			s.Send(c.message)
			for s.Playing() != 0 && s.Now < 60000 {
				s.Run(100)
			}
			check.Equal(t, Decode(t, s.Log(), c.wpm), []string{c.text})
			first := slices.IndexFunc(s.Log(), Tick.IsDown)
			check.That(t, first < 1500 && !slices.ContainsFunc(s.Log()[first-1200/c.wpm:first], func(t Tick) bool { return !t.TX }), "it does not transmit before the first element")
			s.Run(700)
			check.Equal(t, lastOf(s, 1), []Tick{{}})
			check.Equal(t, s.Playing(), 0)
			check.Equal(t, settings(s), before) // the key did not also change mode or band
		})
	}
}

func TestLostFramesOnlyMakeItWait(t *testing.T) {
	t.Parallel()
	s := NewShack(t, ShackView{Messages: map[int]Message{1: {Text: "CQ CQ DE KF1BER KF1BER K"}}, Keyer: AtPaddle(30), Loss: 0.4})
	s.Send(1)
	s.Run(12000)
	check.Equal(t, DecodeLoosely(t, s.Log(), 30), "CQCQDEKF1BERKF1BERK")
	check.Equal(t, s.Playing(), 0)
}

func TestRepeatWithAPause(t *testing.T) {
	t.Parallel()
	s := one(t, 40, map[int]Message{1: {Text: "CQ K", Pause: 5}})
	s.Send(1)
	s.Run(8000)
	for isDown(lastOf(s, 1000)) && s.Now < 13000 {
		s.Run(100)
	}
	check.That(t, s.Playing() == 1 && s.Now < 13000, "it has stopped")
	sent := Decode(t, s.Log(), 40)
	check.That(t, len(sent) >= 3, "it was sent %d times", len(sent))
	check.Equal(t, sent[:len(sent)-1], slices.Repeat([]string{"CQ K"}, len(sent)-1))
	pauses, at := 0, slices.IndexFunc(s.Log(), Tick.IsDown)
	for _, r := range Runs(s.Log()) {
		if !r.Down && r.Ms > 1000 {
			check.Near(t, float64(r.Ms), 2500, 4*30)
			check.That(t, !isTX(s.Log()[at+900:at+1000]), "it does not receive in between")
			pauses++
		}
		at += r.Ms
	}
	check.That(t, pauses >= 2, "there are %d pauses", pauses)
}

func TestThePaddleStopsItAtOnce(t *testing.T) {
	t.Parallel()
	for _, contact := range []int{Dit, Dah} {
		check.Each(t, contact, func(t *testing.T) {
			s := one(t, 20, map[int]Message{2: {Text: "CQ CQ CQ", Pause: 4}})
			s.Send(2)
			for !(lastOf(s, 1)[0].Down && lastOf(s, 20)[0].Down) { // in the middle of an element
				s.Run(1)
			}
			start, element := len(s.Log()), map[int]int{Dit: 60, Dah: 180}[contact]
			s.Key(contact, 400)
			s.Run(400)
			after := s.Log()[start:]
			check.That(t, !after[4].Down, "the key is still down after 4 ms") // then a dit of silence, then the paddle
			sent := Runs(after[4:])
			check.Equal(t, sent[0], Run{Down: true, Ms: element})
			for _, r := range sent[1 : len(sent)-1] {
				check.That(t, r.Ms == 60 || r.Ms == 180, "there are %d ms", r.Ms)
			}
			s.Run(5000) // past the repeat pause
			check.That(t, s.Playing() == 0 && !isDown(lastOf(s, 4500)), "it goes on")
		})
	}
}

func TestATapInThePauseStopsTheRepeats(t *testing.T) {
	t.Parallel()
	s := one(t, 30, map[int]Message{1: {Text: "E", Pause: 6}})
	s.Send(1)
	s.Run(1200)
	check.Equal(t, s.Playing(), 1)
	s.Key(Dit, 10)
	s.Run(5000)
	check.Equal(t, s.Playing(), 0)
	check.Equal(t, len(Elements(s.Log())), 2) // the E, and the dit from the tap
}

func TestAnyButtonStopsItAndDoesNothingElse(t *testing.T) {
	t.Parallel()
	for _, key := range []int{MessageKeys[1], MessageKeys[3], KeyVM, KeyNB} {
		check.Each(t, key, func(t *testing.T) {
			s := one(t, 20, map[int]Message{1: {Text: "CQ CQ CQ CQ", Pause: 4}})
			s.Send(1)
			s.Run(700)
			before := settings(s)
			s.Press(key)
			check.Equal(t, s.Playing(), 0)
			check.Equal(t, settings(s), before)
			s.Run(3500)
			check.That(t, !isDown(lastOf(s, 3300)), "it goes on")
			s.Press(MessageKeys[2]) // and the next press works as usual: one mode up
			check.Equal(t, s.Head.Byte(Settings+AtMode), CWR)
		})
	}
}

func TestStoppingAndStartingAnother(t *testing.T) {
	t.Parallel()
	s := one(t, 40, map[int]Message{1: {Text: "CQ CQ CQ CQ", Pause: 4}, 4: {Text: "TU 73"}})
	s.Send(1)
	s.Run(400)
	s.Press(KeyNB)
	mark := len(s.Log())
	s.Send(4)
	s.Run(3000)
	check.Equal(t, Decode(t, s.Log()[mark:], 40), []string{"TU 73"})
}

func TestThePlayNumberWrapsRound(t *testing.T) {
	t.Parallel()
	s := one(t, 60, map[int]Message{4: {Text: "K"}})
	for range 9 {
		mark := len(s.Log())
		s.Send(4)
		s.Run(500)
		check.Equal(t, Decode(t, s.Log()[mark:], 60), []string{"K"})
		check.Equal(t, s.Playing(), 0)
	}
}

func TestNoTransmissionWhenItIsNotAllowed(t *testing.T) {
	t.Parallel()
	for _, v := range []ShackView{{Messages: map[int]Message{1: {Text: "CQ", Pause: 2}}, Mode: SSB}, {}} { // SSB, and nothing stored
		s := NewShack(t, v)
		s.Send(1)
		s.Run(500)
		check.That(t, s.Playing() == 0 && quiet(s), "it is sent")
	}
	s := one(t, 25, map[int]Message{1: {Text: "CQ CQ CQ CQ", Pause: 2}})
	s.Send(1)
	s.Run(500)
	check.That(t, s.Playing() != 0 && isDown(s.Log()), "it is not sent")
	s.Head.Put(Flags, FlagBreakIn) // out of the band
	s.Run(300)
	check.Equal(t, s.Playing(), 0)
	s.Run(3000)
	check.That(t, !isDown(lastOf(s, 2900)), "it goes on")
}

func TestIdleFramesOnlyCarryTheZoomAndTheDebounceTime(t *testing.T) {
	t.Parallel()
	for _, junk := range []int{-1, 0x2000001E, 31} {
		s := one(t, 25, map[int]Message{1: {Text: "CQ"}})
		s.Head.Put(Zoom, junk)
		for _, debounce := range []int{0, 5, 0xF9} {
			s.Head.PutByte(debounceSet, debounce)
			s.Run(200)
			check.Equal(t, s.Main.Word(KeyWord), junk&63|debounce&15<<6)
			check.That(t, quiet(s), "something is sent")
		}
	}
}

// debounceSet has the time in the head, XOR 5.
const debounceSet = Settings + 0x5E

// late closes a straight key for 40 ms, with a break of 1 ms, and says how late the tone was.
func late(t *testing.T, s *Shack) int {
	t.Helper()
	start := len(s.Log())
	s.Key(1, 20)
	s.Run(1)
	s.Key(1, 19)
	s.Run(80)
	down := Where(s.Log()[start:], Tick.IsDown)
	want := 40
	if down[0] == 0 {
		want = 39
	}
	check.That(t, len(down) == want && down[len(down)-1]-down[0] == 39, "the tone is at %v", down)
	return down[0]
}

func TestTheDebounceTimeIsSetInTheHead(t *testing.T) {
	t.Parallel()
	for _, ms := range []int{0, 1, 5, 6, 15} {
		check.Each(t, ms, func(t *testing.T) {
			s := one(t, 40, map[int]Message{1: {Text: "E"}, 2: {Text: "CQ TEST", Pause: 60}})
			is := func(want int) { t.Helper(); check.Equal(t, late(t, s), want) }
			s.Main.Put(KeyTypeAt, HandKey)
			is(5) // before the first frame
			s.Head.PutByte(debounceSet, ms^5)
			s.Run(100)
			is(ms)
			s.Send(1)
			s.Run(500) // a message uses the same bits
			is(ms)
			s.Send(2)
			check.Equal(t, s.Playing(), 2)
			s.Key(1, 10) // the key stops it, and is dead for a dit
			s.Run(400)
			check.Equal(t, s.Playing(), 0)
			is(ms)
			s.Head.PutByte(EditorIsOpen, 1)
			s.Run(600)
			is(ms)
			check.That(t, !isTX(lastOf(s, 600)), "it transmits from the editor")
		})
	}
}

func TestTheDebounceTimeIsChosenInTheSystemMenu(t *testing.T) {
	t.Parallel()
	d := NewDesk(t)
	d.PutByte(Settings+0x5C, 1, 2, 0, 0)
	pictures := d.In("Key Debounce", Acts(ByKnob(3), Times(20, ByKnob(1)), Times(20, ByKnob(-1)), ByKnob(3))...)
	said := Values(t, pictures)
	check.Equal(t, []string{said[0], said[1], said[21], said[41], said[42]}, []string{"5 ms", "8 ms", "15 ms", "Off", "3 ms"})
	check.Equal(t, d.Read(Settings+0x5C, 4), []byte{1, 2, 3 ^ 5, 0})
}

func TestDamagedStorageCountsAsEmpty(t *testing.T) {
	t.Parallel()
	for _, at := range []int{0, 4, 5, 40, 327} {
		s := one(t, 25, map[int]Message{1: {Text: "CQ"}})
		s.Head.PutByte(emu.MessagesPage+at, s.Head.Byte(emu.MessagesPage+at)^0x10)
		s.Send(1)
		check.Equal(t, s.Playing(), 0)
	}
}

func TestTheKeyTable(t *testing.T) {
	t.Parallel()
	type entry struct{ key, argument, handler int }
	h := emu.NewHead(t, emu.HeadPatches()...)
	table := func(at, count int) (out []entry) {
		for n := range count {
			w := emu.AsWords(h.Read(at+12*n, 12))
			out = append(out, entry{w[0], w[1], w[2]})
		}
		return out
	}
	const isHeld, afterFunc = 0x40000000, -0x80000000 // words are signed here
	at := h.Address("events") &^ 1
	stock, mine, pressed, held := table(0x08020204, 41), table(at, 57), h.Address("button_pressed"), h.Address("button_held")
	buttons := map[int]int{KeyMW: 1, KeyAB: 2, KeyPre: 3, KeyCmp: 4, KeyNB: 5}
	check.Equal(t, mine[0], entry{KeyPre, 3, pressed}) // a special one
	check.Equal(t, []int{stock[0].key, h.Word(0x0800DAF4)}, []int{KeyPre, pressed})
	both := map[int]bool{} // for these stock's handlers do nothing
	seen := map[int]bool{}
	for n, e := range mine[:56] {
		switch {
		case n < 5:
			check.Equal(t, e, entry{e.key, buttons[e.key], pressed})
		case n >= 13 && n < 18:
			check.Equal(t, e, entry{e.key, buttons[e.key-isHeld], held})
		}
		if seen[e.key] {
			both[e.key-isHeld] = true
		}
		seen[e.key] = true
	}
	check.Equal(t, mine[18:22], []entry{{KeyVM, 6, pressed}, {isHeld | KeyVM, 0, h.Address("vm_held")},
		{afterFunc | KeyPre, 0, h.Address("after_func_pressed")}, {afterFunc | KeyVM, 1, h.Address("after_func_pressed")}})
	var rest []entry
	for _, e := range stock[:40] {
		check.That(t, e.key != afterFunc|KeyPre && e.key != afterFunc|KeyVM, "stock has something there")
		if buttons[e.key] == 0 && e.key&^isHeld != KeyVM {
			rest = append(rest, e)
		}
	}
	check.Equal(t, mine[22:55], rest)
	check.Equal(t, mine[55], entry{isHeld | KeyVolume, 0, 0x0800A8C1}) // the volume knob held: its stock key handler, but with 0
	check.Equal(t, []entry{mine[56], stock[40]}, make([]entry, 2))
	check.Equal(t, both, map[int]bool{KeyCmp: true, KeyNB: true})
	for _, nothing := range []int{0x0800AE70, 0x0800A9B4} {
		check.Equal(t, h.Read(nothing, 4), []byte{0x00, 0x20, 0x70, 0x47})
	}
	for _, user := range []int{0x0800D714, 0x0800DA44, 0x0800DAF0} {
		check.Equal(t, h.Word(user), at)
	}
}

func TestTheHeadAsksForRecordingOnlyWhileTheEditorIsOpen(t *testing.T) {
	t.Parallel()
	s := one(t, 40, map[int]Message{1: {Text: "CQ"}})
	s.Head.Put(Zoom, 47)
	s.Run(100)
	check.Equal(t, s.Main.Word(KeyWord), 47)
	s.Head.PutByte(EditorIsOpen, 1)
	s.Run(100)
	check.Equal(t, s.Main.Word(KeyWord), Recording|47)
	s.Head.PutByte(EditorIsOpen, 0)
	s.Send(1)
	s.Run(1500)
	check.Equal(t, Decode(t, s.Log(), 40), []string{"CQ"}) // and messages play as before
}

// ---- the editor ----

func head(t *testing.T) *emu.Head { t.Helper(); return emu.NewHead(t, emu.HeadPatches()...) }

func edits(parts ...any) (out []Edit) {
	for _, part := range parts {
		switch p := part.(type) {
		case Edit:
			out = append(out, p)
		case []Edit:
			out = append(out, p...)
		case string:
			out = append(out, EditTyped(p)...)
		default:
			panic("that is nothing to do in the editor")
		}
	}
	return out
}

func saved(h *emu.Head) map[int]Message { h.T.Helper(); return SavedMessages(h, [4]byte{}) }

func isSaved(h *emu.Head, n int, text string, pause int) {
	h.T.Helper()
	check.Equal(h.T, saved(h)[n], Message{Text: text, Pause: pause})
}

func times(n int, e Edit) []Edit { return slices.Repeat([]Edit{e}, n) }

func TestKeyedTextGoesIntoTheEditor(t *testing.T) {
	t.Parallel()
	h := Blind(head(t)) // the reply words of a real session are replayed to the head at 90 ms intervals, with some lost
	session := func(wpm, message int, text string, loss float64, before, after []Edit) {
		t.Helper()
		o, r := NewEditor(t, AtPaddle(wpm)), emu.Rand(9)
		o.Paddles(text, wpm, nil)
		o.Wait(200)
		var frames []int
		for n := 0; n < len(o.Replies); n += 90 {
			if r.Float64() >= loss {
				frames = append(frames, o.Replies[n])
			}
		}
		last := o.Replies[len(o.Replies)-1]
		script := append(slices.Clone(before), EditDo(func() { check.Equal(t, h.Byte(EditorIsOpen), 1) }))
		for _, word := range append(frames, last, last) {
			script = append(script, EditDo(func() { h.Put(FromMain+8, word|1<<30) }), EditDial(0))
		}
		h.Put(FromMain+8, 0)
		EditMessage(h, message, append(script, after...)...)
		check.Equal(t, h.Byte(EditorIsOpen), 0)
	}
	session(25, 1, "CQ TEST DE KF1BER", 0, nil, edits(SaveText))
	isSaved(h, 1, "CQ TEST DE KF1BER", 0)
	session(25, 1, "K", 0, edits(EditKnob(0)), edits(EditKey(KeyNB, 3), "X", EditKey(KeyAGC, 3), SaveText))
	isSaved(h, 1, "CQ TEST DE KF1BER X", 1) // at the end, with a space; then the other controls
	session(25, 1, "DX", 0, edits(EditKnob(-99), EditKnob(3)), edits(SaveText))
	isSaved(h, 1, "CQ DXTEST DE KF1BER X", 1) // in the middle: no second space
	fast := strings.Repeat("EE EE TT IE ", 10)
	session(60, 2, fast, 0, nil, edits(SaveText)) // as fast as it gets, and more than fits
	isSaved(h, 2, fast[:75], 0)
	session(25, 3, "PARIS PARIS", 0.4, nil, edits(SaveText))
	isSaved(h, 3, "PARIS PARIS", 0)
}

func TestOldCharactersDoNotAppearWhenTheEditorOpens(t *testing.T) {
	t.Parallel()
	h := Blind(head(t))
	h.Put(FromMain+8, 1<<30|9<<22|0x2A5A5<<4)
	EditMessage(h, 1, edits(EditDial(0), "K", SaveText)...)
	isSaved(h, 1, "K", 0)
}

// Stock looks at POWER in its main loop, and not while the editor is open. So that closes, as with EXIT, and the main loop switches off.
func TestPowerClosesTheEditor(t *testing.T) {
	t.Parallel()
	const powerTime = 0x200071C2 // stock counts it down while POWER is held
	h := head(t)
	EditMessage(h, 1, edits("CQ", EditDo(func() { h.PutHalf(emu.PowerPin, 0); h.PutHalf(powerTime, 20) }), "D", EditDo(func() { h.PutHalf(powerTime, 0) }),
		EditDial(0))...)
	check.Equal(t, []int{h.Half(powerTime), h.Word(emu.MessagesPage)}, []int{0, 0}, "nothing is saved")
}

func TestTheEditor(t *testing.T) {
	t.Parallel()
	h := head(t)
	before := h.Read(Settings, 0x54)
	space := EditKey(KeyFilter, 3)
	EditMessage(h, 2, edits("CQ KF1BER", QuitText)...) // not saved
	check.Equal(t, h.Word(emu.MessagesPage), 0)
	EditMessage(h, 2, edits("CQ KF1BER", times(5, EditKey(KeyAGC, 3)), EditKey(KeyCmp, 3), SaveText)...)
	check.Equal(t, saved(h), map[int]Message{1: {}, 2: {Text: "CQ KF1BER", Pause: 4}, 3: {}, 4: {}})
	EditMessage(h, 4, edits("TU/?", SaveText)...)
	EditMessage(h, 2, edits(EditKnob(-7), space, "DE", space, EditKnob(99), EditKey(KeyNB, 3), SaveText)...) // insert, go to the end, delete
	check.Equal(t, saved(h), map[int]Message{1: {}, 2: {Text: "CQ DE  KF1BE", Pause: 4}, 3: {}, 4: {Text: "TU/?"}})
	EditMessage(h, 2, edits(EditKey(KeyNB, 2500), EditKey(KeyCmp, 1500), SaveText)...) // held: clears the text and the repeat
	isSaved(h, 2, "", 0)
	isSaved(h, 4, "TU/?", 0)
	check.Equal(t, h.Read(Settings, 0x54), before)
	check.Equal(t, h.Byte(FuncIsOn), 0) // it is off again
}

func TestTheScreenOfTheEditor(t *testing.T) {
	t.Parallel()
	// The text, the caret and the chosen cell are where they belong, and the main screen comes back unharmed.
	const amber = 0x05FF
	h := head(t)
	h.Spectrum(slices.Repeat([]int{5}, 160))
	for _, f := range []int{0x0801720C, 0x0800BCC0, 0x0800D2B8, 0x0800D2B8} {
		h.Call(f)
	}
	main := h.Look()
	var p *emu.Picture
	look := EditDo(func() { p = h.Look() })
	EditMessage(h, 1, edits("CQ DE", EditDial(0), EditKnob(-2), EditDial(9), EditKey(KeyAGC, 3), EditDial(0), look, QuitText)...)
	check.Equal(t, Where(p[27][:], func(c uint16) bool { return c == amber }), []int{21, 22, 23, 24, 25, 26}) // caret under the D
	var marked []int
	for n := range 45 {
		if p[52+n/13*11][2+n%13*12] == amber {
			marked = append(marked, n)
		}
	}
	check.Equal(t, marked, []int{13}) // E + 9 = N
	check.That(t, !p.Blank(3, 19, 33, 27) && p.Blank(33, 19, 160, 27) && !p.Blank(35, 99, 155, 107), "the text is at another place")
	check.That(t, *h.LCD == *main, "the main screen is not as before")
}

func TestTheLimitsOfTheEditor(t *testing.T) {
	t.Parallel()
	h, full := Blind(head(t)), (EditorLetters + EditorLetters)[:75]
	del, space, dial := EditKey(KeyNB, 3), EditKey(KeyFilter, 3), EditKey(KeyDial, 3)
	EditMessage(h, 1, edits(EditKnob(-3), del, full+"XX", space, times(70, EditKey(KeyAGC, 3)), SaveText)...)
	isSaved(h, 1, full, 60)
	EditMessage(h, 1, edits(EditKnob(-200), del, EditKnob(1), del, EditKnob(200), EditDial(-46*3), dial, SaveText)...)
	isSaved(h, 1, full[1:]+EditorLetters[42:43], 60)
}

func TestTheEditorAgainstAModel(t *testing.T) {
	t.Parallel()
	h, r, text, cell, caret, script := Blind(head(t)), emu.Rand(3), "", 0, 0, []Edit{}
	for range 400 {
		n := r.IntN(19) - 9
		switch pick(r, "dial", "dial", "knob", "letter", "letter", "letter", "letter", "space", "delete") {
		case "dial":
			script, cell = append(script, EditDial(n)), (cell+n+45)%45
		case "knob":
			script, caret = append(script, EditKnob(n)), max(0, min(len(text), caret+n))
		case "letter":
			script = append(script, EditKey(KeyDial, 3))
			if len(text) < 75 {
				text, caret = text[:caret]+EditorLetters[cell:cell+1]+text[caret:], caret+1
			}
		case "space":
			script = append(script, EditKey(KeyFilter, 3))
			if len(text) < 75 {
				text, caret = text[:caret]+" "+text[caret:], caret+1
			}
		case "delete":
			script = append(script, EditKey(KeyNB, 3))
			if caret > 0 {
				text, caret = text[:caret-1]+text[caret:], caret-1
			}
		}
	}
	EditMessage(h, 3, append(script, SaveText)...)
	isSaved(h, 3, text, 0)
	check.That(t, len(text) > 40, "that was too easy: %q", text)
}

// keying is what the main unit tells the head while somebody keys. It puts a space before a letter when the key has rested.
func keying(h *emu.Head) func(text string) []Edit {
	word := 0
	return func(text string) (out []Edit) {
		for _, c := range []byte(text) {
			word = ((word>>18)+1&31)<<18 | word&0xFFF<<6 | int(c-' ')
			now := word
			out = append(out, EditDo(func() { h.Put(FromMain+8, now<<4) }), EditDial(0), EditDial(0))
		}
		return out
	}
}

func TestSpacesOnlyComeWhereAWordEnds(t *testing.T) {
	t.Parallel()
	const text = "CQ DE KF1BR K"
	del, space, end := EditKey(KeyNB, 3), EditKey(KeyFilter, 3), EditKey(KeyVolume, 3)
	for name, c := range map[string]struct {
		before string
		does   []any // a string is keyed
		want   string
	}{
		"a missing letter":            {text, []any{EditKnob(-3), " E"}, "CQ DE KF1BER K"},
		"two, slowly":                 {"CQ DE KFER K", []any{EditKnob(-4), " 1", " B"}, "CQ DE KF1BER K"},
		"a wrong letter":              {"CQ DE KF1BIR K", []any{EditKnob(-3), del, " E"}, "CQ DE KF1BER K"},
		"the first of a word":         {"CQ DE F1BER K", []any{EditKnob(-7), " K"}, "CQ DE KF1BER K"},
		"the first of all":            {"Q DE KF1BER", []any{EditKnob(-99), " C"}, "CQ DE KF1BER"},
		"the last of a word":          {"CQ DE KF1BE K", []any{EditKnob(-2), " R"}, "CQ DE KF1BER K"},
		"the last of all, wrong":      {"CQ DE KF1BEE", []any{del, " R"}, "CQ DE KF1BER"},
		"a word, after a space":       {"CQ KF1BER", []any{EditKnob(-7), space, " D", "E"}, "CQ DE KF1BER"},
		"more words there":            {"CQ K", []any{EditKnob(-2), space, " D", "E", " K", "F"}, "CQ DE KF K"},
		"a word at the end":           {"CQ", []any{" D", "E"}, "CQ DE"},
		"the same after mending":      {text, []any{EditKnob(-3), " E", EditKnob(99), " K"}, "CQ DE KF1BER K K"},
		"with a press of VOL instead": {text, []any{EditKnob(-3), " E", end, " K"}, "CQ DE KF1BER K K"},
		"after mending with DEL":      {"CQ DE KF1BEER K", []any{EditKnob(-3), del, end, " K"}, "CQ DE KF1BER K K"},
		"VOL at the end":              {"Q", []any{end, " C", end, " K"}, "CQ K"},
		"behind a sign of the dial":   {"KF1BER", []any{EditDial(-9), EditKey(KeyDial, 3), " P"}, "KF1BER/P"},
		"behind a space at the end":   {"CQ", []any{space, EditKnob(-1), EditKnob(1), " D", "E"}, "CQ DE"},
		"without a pause":             {"CQ", []any{"D"}, "CQD"},
		"into nothing":                {"", []any{" C", "Q", " D", "E"}, "CQ DE"},
	} {
		check.Each(t, name, func(t *testing.T) {
			h := Blind(head(t))
			keys := keying(h)
			EditMessage(h, 1, edits(c.before, SaveText)...)
			script := edits(EditDial(0))
			for _, does := range c.does {
				if s, ok := does.(string); ok {
					script = append(script, keys(s)...)
				} else {
					script = append(script, does.(Edit))
				}
			}
			h.Put(FromMain+8, 0)
			EditMessage(h, 1, append(script, SaveText)...)
			isSaved(h, 1, c.want, 0)
		})
	}
}

// It moves the caret like the filter knob, and the volume stays what it was, also if it is turned while the page closes.
func TestTheVolumeKnobInTheEditor(t *testing.T) {
	t.Parallel()
	h := head(t)
	h.Call(0x0800D2B8)
	before := h.Read(Settings, 0x54)
	del := EditKey(KeyNB, 3)
	EditMessage(h, 1, edits("CQ DE KF", EditVolume(-3), del, EditVolume(9), del, EditVolume(5), SaveText)...)
	isSaved(h, 1, "CQ D K", 0)
	turned := false
	EditMessage(h, 1, edits(EditVolume(-3), EditDo(func() { // and while EXIT is still down
		goOn, ms := h.OnDelay, 0
		h.OnDelay = func(n int) {
			if goOn(n); ms == 1 {
				turned = true
				for _, knob := range []emu.Knob{emu.Volume, emu.Filter, emu.Dial} {
					h.Turn(knob, 4)
				}
			}
			ms++
		}
	}), QuitText)...)
	check.That(t, turned, "nobody has turned the knobs")
	h.Call(0x0800D2B8)
	check.Equal(t, h.Read(Settings, 0x54), before)
}

func TestEveryCharacterInTheGridCanBeSent(t *testing.T) {
	t.Parallel()
	known := maps.Clone(Morse)
	delete(known, '-')
	known[' '] = ""
	check.Equal(t, len(EditorLetters), 45)
	for _, c := range []byte(EditorLetters) {
		_, there := known[c]
		check.That(t, there, "there is no code for %q", c)
		delete(known, c)
	}
	check.Equal(t, len(known), 0)
	s, all := one(t, 60, nil), EditorLetters[:44]
	EditMessage(s.Head, 1, edits(all, SaveText)...)
	s.Send(1)
	for s.Playing() != 0 && s.Now < 20000 {
		s.Run(100)
	}
	check.Equal(t, Decode(t, s.Log(), 60), []string{all})
}

func TestTheStackStaysClearOfOurRAM(t *testing.T) {
	t.Parallel()
	// Fill the free RAM with a pattern, use the editor and the main screen, and see how far down the stack went.
	const free, end, pattern = 0x20008968, 0x2000BF00, 0xA5
	h := head(t)
	h.Stack = 0x2000BFF8
	h.Write(free, slices.Repeat([]byte{pattern}, end-free))
	EditMessage(h, 1, edits("CQ", SaveText)...)
	h.Spectrum(slices.Repeat([]int{5}, 160))
	data := h.Read(free, end-free)
	// the light of FUNC; saved-head's clocks; where the scope is; the number for the SWR, and if TX is there; saved-head's again
	for _, ours := range [][2]int{{0x2000981C, 0x2000981D}, {0x20009898, 0x200098A0}, {0x200098A0, 0x200098AC}, {0x200098B6, 0x200098BC}, {0x200098BC, 0x200098BE}} {
		part := data[ours[0]-free : ours[1]-free]
		check.That(t, slices.ContainsFunc(part, func(b byte) bool { return b != pattern }), "nothing is at %#x", ours[0])
		for n := range part {
			part[n] = pattern
		}
	}
	deepest := free + slices.IndexFunc(data, func(b byte) bool { return b != pattern })
	check.That(t, deepest > 0x2000A900, "it goes down to %#x", deepest)
}

// ---- storage ----

func TestMessagesLiveInAPageThatStockNeverTouches(t *testing.T) {
	t.Parallel()
	h, touched := head(t), map[int]bool{} // every stock routine that saves something, and the factory reset, with a message stored
	write := h.OnFlash
	h.OnFlash = func(at int, data []byte) { touched[at&^0x7FF] = true; write(at, data) }
	EditMessage(h, 1, edits("CQ", SaveText)...)
	check.Equal(t, touched, map[int]bool{emu.MessagesPage: true})
	before := h.Read(emu.MessagesPage, 2048)
	clear(touched)
	for _, routine := range []int{0x0800FD6C, 0x0800FDA4, 0x0800FED4, 0x0800FF44, 0x08010208} {
		h.Call(routine)
	}
	check.Equal(t, touched, map[int]bool{0x0803D800: true, 0x0803E000: true, 0x0803E800: true, 0x0803F800: true})
	check.Equal(t, h.Read(emu.MessagesPage, 2048), before)
	isSaved(h, 1, "CQ", 0)
}

// ---- what it says ----

// page reads the screen of the editor while these are done, and quits.
func page(h *emu.Head, n int, parts ...any) (read emu.Reader) {
	h.T.Helper()
	EditMessage(h, n, append(edits(parts...), EditDial(0), EditDo(func() { read = emu.Reader{Picture: h.Look(), T: h.T} }), QuitText)...)
	return read
}

func TestTheTextsOfTheEditor(t *testing.T) {
	t.Parallel()
	h := head(t)
	r := page(h, 3)
	says := func(x, y int, want string) {
		t.Helper()
		check.Equal(t, r.Text(x, y, len(want), emu.Small).Text, want)
	}
	title := func(want string) {
		t.Helper()
		text := r.Text(3, 0, len(want), emu.Large)
		check.That(t, text.Text == want && text.On(emu.Black, emu.White) && r.All(0, 16, emu.WIDTH, 17, emu.Gray), "the title is %v", text)
	}
	title("CW Message 3")
	says(126, 5, " 0/75")
	for x, key := range map[int]string{1: "SAVE", 33: "REP-", 69: "DEL", 99: "REP+", 133: "EXIT"} {
		says(x, 118, key)
	}
	says(3, 30, "SEND CW OR TURN THE DIAL")
	says(35, 99, "          NO REPEAT ")
	for n, c := range EditorLetters[:44] { // the letters are in rows of 13
		cell := r.Cell(4+n%13*12, 53+n/13*11, emu.Small)
		check.Equal(t, cell.Letter, byte(c), "cell %d", n)
		check.That(t, (cell.Paper == emu.Black) == (n > 0), "cell %d is on %04x", n, cell.Paper) // only the first is chosen
	}
	says(4+44%13*12, 53+44/13*11, "SPACE")
	r = page(h, 1, "CQ DE KF1BER", times(5, EditKey(KeyAGC, 3)))
	title("CW Message 1")
	says(126, 5, "12/75")
	says(3, 19, "CQ DE KF1BER             ")
	says(3, 28, strings.Repeat(" ", 25))
	says(35, 99, " REPEAT AFTER  2.5s")
	three := "THE QUICK BROWN FOX JUMPS" + "OVER THE LAZY DOG AND THE" + "CAT 1234567890 1234567890"
	r = page(h, 1, three) // with the caret behind the last one
	for n, y := range []int{19, 28, 38} {
		says(3, y, three[25*n:][:25])
	}
	check.That(t, r.All(153, 46, 159, 47, 0x05FF) || !r.Blank(3, 46, emu.WIDTH, 47), "there is no caret")
	for sign, name := range map[string]string{"+": "AR", "=": "BT", "(": "KN", ">": "SK", "A": "  "} {
		r = page(h, 1, sign)
		says(5, 99, name)
	}
}

func TestItSaysWhetherItIsSaved(t *testing.T) {
	t.Parallel()
	for _, works := range []bool{true, false} {
		h, says, waits := head(t), "", 0
		if !works {
			h.OnFlash = func(int, []byte) {} // nothing gets there
		}
		EditMessage(h, 1, edits("CQ", EditDo(func() {
			before := h.OnDelay
			h.OnDelay = func(ms int) {
				if ms > 100 {
					says, waits = trim(emu.Reader{Picture: h.LCD, T: t}.Text(35, 99, 19, emu.Small).Text), ms
				}
				before(ms)
			}
		}), SaveText)...)
		if works {
			check.Equal(t, says, "SAVED")
			check.Equal(t, waits, 400)
			isSaved(h, 1, "CQ", 0)
		} else {
			check.Equal(t, says, "SAVE FAILED")
			check.Equal(t, waits, 3000)
		}
	}
}

func TestTheWindowWhenAMessageIsSent(t *testing.T) {
	t.Parallel()
	s := one(t, 25, map[int]Message{2: {Text: "E"}, 3: {Text: "E", Pause: 4}})
	for n, says := range map[int]string{1: "EMPTY", 2: "SEND", 3: "REPEAT"} {
		s.Send(n)
		check.Equal(t, s.Head.Text(0x20000270), says, "message %d", n)
		check.Equal(t, s.Playing() != 0, n > 1, "message %d", n)
		s.Run(50)      // it has to see that the first key is up
		s.Press(KeyVM) // stops it
		s.Run(500)
		check.Equal(t, s.Playing(), 0)
	}
}
