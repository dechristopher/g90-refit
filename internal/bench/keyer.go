package bench

import (
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The keyer of the main unit, with somebody at the key, and the CW messages. The Morse is decoded with a table of its own.

// Of the main unit.
const (
	KeyerAt     = 0x2000BCF8 // stock's state of the keyer
	KeyTypeAt   = KeyerAt + 0xC
	KeyReply    = Reply + 8       // what is keyed, and which message is being sent
	KeyWord     = Frame + AtExtra // what the head asks for: a message, or the editor
	KeyIsDown   = 0x20004B58
	KeyFlags    = 0x2000BCA4   // bit 4: it transmits
	LinkIsLost  = 0x2000D752   // 1: no frames come from the head
	DecoderAt   = 0x2000BD48   // stock's
	DecoderLine = Reply + 0x14 // 27 letters, and a 0
	Recording   = 30 << 24     // in KeyWord while the editor is open
	LostMessage = 31 << 24     // the end of one
)

// Morse is the code of every letter that a message can have, and "-", which only stock's decoder knows.
var Morse = func() map[byte]string {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/?.,+=(>-"
	codes := strings.Fields(`.- -... -.-. -.. . ..-. --. .... .. .--- -.- .-.. -- -. --- .--. --.- .-. ... - ..- ...- .-- -..- -.-- --..
		----- .---- ..--- ...-- ....- ..... -.... --... ---.. ----. -..-. ..--.. .-.-.- --..-- .-.-. -...- -.--. ...-.- -....-`)
	out := map[byte]string{}
	for n, c := range []byte(letters) {
		out[c] = codes[n]
	}
	return out
}()

// AllCodes has the prosigns, too, and "&", which stands for AS. See Signs.
var AllCodes = func() map[byte]string {
	out := maps.Clone(Morse)
	maps.Copy(out, map[byte]string{1: "...-.-", 2: "-...-.-", 3: "-.-.-", 4: "...-.", 5: "..-.-.", 6: "...---...", '&': ".-..."})
	return out
}()

// Tick is a ms of the main unit.
type Tick struct{ Down, TX bool }

// IsDown says whether the key is.
func (t Tick) IsDown() bool { return t.Down }

// IsTX says whether it transmits.
func (t Tick) IsTX() bool { return t.TX }

// Kinds of keys.
const (
	HandKey = iota
	Paddle  // dits at the left
	PaddleTurned
)

// Contacts.
const (
	Dit  = 1
	Dah  = 2
	Both = Dit | Dah
)

// KeyerView is how the keyer is set.
type KeyerView struct {
	WPM, Kind int
	ModeA     bool // else MODE-B
	Hang      int  // ms
	QSK       bool
	Debounce  int // ms
	Patches   Patches
}

// AtPaddle is a paddle, set as in a new radio.
func AtPaddle(wpm int) KeyerView {
	return KeyerView{WPM: wpm, Kind: Paddle, Hang: 500, QSK: true, Debounce: 5}
}

// AtKey is a straight key.
func AtKey(wpm int) KeyerView { v := AtPaddle(wpm); v.Kind = HandKey; return v }

// Keyer is the main unit with its timer interrupt only, on the air in CW.
type Keyer struct {
	*emu.Machine
	Log      []Tick
	Switches bool // it goes to transmit and back as soon as the keyer wants to
}

const debounceAt = 6 // in KeyWord. XOR 5, so that 0 is the usual time

// NewKeyer makes one.
func NewKeyer(t testing.TB, v KeyerView) *Keyer {
	t.Helper()
	patches := v.Patches.Names()
	if len(patches) == 0 {
		patches = emu.MainPatches()
	}
	k := &Keyer{Machine: emu.New(t, patches...)}
	k.Put(KeyerAt, 0x0800AD6D, 0x0800AD1D, v.WPM, v.Kind, b2i(!v.ModeA), 0, 0, 1, b2i(v.QSK), 1, 0, 0, v.Hang, 0)
	k.PutFloat(KeyerAt+56, 1200/float64(v.WPM), 3)
	f := make(Config, 0x60)
	f[AtMode] = CW
	f.SetWord(AtFlags, FlagBreakIn|FlagAllowed)
	f.SetWord(AtExtra, (v.Debounce^5)<<debounceAt)
	k.Write(Frame, f)
	k.PutByte(0x2000DC40, 15) // it has been on for a while: all contacts have been open
	k.Contacts()
	k.Returns(1, 0x0801356C)                                           // the timer has fired
	k.Skip(0x080135C0, 0x0800E65C, 0x0800E31C, 0x0800F14C, 0x0800F0DC) // its flag, the link, other timers, beeps, sidetone
	return k
}

// Tick is one ms of its timer interrupt.
func (k *Keyer) Tick() Tick {
	k.T.Helper()
	k.Call(timerISR)
	on := k.Word(KeyFlags) >> 4 & 1
	if k.Switches { // its main loop does, at once
		k.PutByte(0x2000BCB0, on)
		k.PutByte(Sending, on)
		k.PutByte(KeyReply+3, k.Byte(KeyReply+3)&^0x40|on<<6)
	}
	tick := Tick{k.Word(KeyIsDown) != 0, on != 0}
	k.Log = append(k.Log, tick)
	return tick
}

// Hold closes these contacts for so many ms, and returns what came out.
func (k *Keyer) Hold(contacts, ms int) []Tick {
	k.T.Helper()
	k.Close(contacts)
	for range ms {
		k.Tick()
	}
	return k.Log[len(k.Log)-ms:]
}

// Run is a time in which the key is down, or up.
type Run struct {
	Down bool
	Ms   int
}

// Runs are those of a log, without the silence at both ends.
func Runs(log []Tick) (out []Run) {
	for _, t := range log {
		if n := len(out); n > 0 && out[n-1].Down == t.Down {
			out[n-1].Ms++
		} else if n > 0 || t.Down {
			out = append(out, Run{t.Down, 1})
		}
	}
	if n := len(out); n > 0 && !out[n-1].Down {
		out = out[:n-1]
	}
	return out
}

// Elements are the ms of every dit and dah.
func Elements(log []Tick) (out []int) {
	for _, r := range Runs(log) {
		if r.Down {
			out = append(out, r.Ms)
		}
	}
	return out
}

func letterOf(t testing.TB, code string) string {
	t.Helper()
	for c, one := range Morse {
		if one == code {
			return string(rune(c))
		}
	}
	t.Fatalf("%q is no letter", code)
	return ""
}

func element(ms, dit int) string {
	if ms == dit {
		return "."
	}
	return "-"
}

// Decode reads some messages. Every element and gap has to be 1, 3 or 7 dits to the ms; a longer gap ends a message.
func Decode(t testing.TB, log []Tick, wpm int) []string {
	t.Helper()
	dit, dah, code, out := 1200/wpm, 3600/wpm, "", []string{""}
	for _, r := range Runs(log) {
		last := &out[len(out)-1]
		switch {
		case r.Down:
			check.That(t, r.Ms == dit || r.Ms == dah, "an element has %d ms, a dit %d", r.Ms, dit)
			code += element(r.Ms, dit)
		case r.Ms > dit:
			*last += letterOf(t, code)
			code = ""
			check.That(t, r.Ms == 3*dit || r.Ms == 7*dit || r.Ms > 9*dit, "a gap has %d ms, a dit %d", r.Ms, dit)
			if r.Ms == 7*dit {
				*last += " "
			} else if r.Ms > 9*dit {
				out = append(out, "")
			}
		}
	}
	if code != "" {
		out[len(out)-1] += letterOf(t, code)
	}
	return out
}

// DecodeLoosely does the same, but any gap from 3 dits up may be longer, and it does not tell the words apart.
func DecodeLoosely(t testing.TB, log []Tick, wpm int) string {
	t.Helper()
	dit, code, out := 1200/wpm, "", ""
	for _, r := range Runs(log) {
		if r.Down {
			code += element(r.Ms, dit)
		} else if r.Ms > dit {
			check.That(t, r.Ms >= 3*dit, "a gap has %d ms, a dit %d", r.Ms, dit)
			out, code = out+letterOf(t, code), ""
		}
	}
	return out + letterOf(t, code)
}

// ---- both units ----

// MessageKeys are those that send messages 1 to 4 while they are held: MODE -, MODE +, BAND -, BAND +.
var MessageKeys = [5]int{0, 0x18, 0x28, 0x48, 0x88}

// Shack has both units with the link between them. Times are in ms.
type Shack struct {
	Head   *emu.Head
	Main   *Keyer
	Now    int
	Loss   float64            // so many of the frames do not arrive
	Ticks  bool               // the head counts its half ms, too
	Frame  func(frame []byte) // each that arrives, or nil
	wire   []sent
	random *rand.Rand
}

type sent struct {
	at    int
	frame []byte
}

// ShackView is what there is. Mode is CW if it is 0.
type ShackView struct {
	Messages map[int]Message
	Keyer    KeyerView // a paddle at 25 WPM if it has no speed
	Mode     int
	Loss     float64
}

// NewShack is switched on, and idle.
func NewShack(t testing.TB, v ShackView) *Shack {
	t.Helper()
	if v.Keyer.WPM == 0 {
		v.Keyer = AtPaddle(25)
	}
	s := &Shack{Main: NewKeyer(t, v.Keyer), Loss: v.Loss, random: emu.Rand(5)}
	s.Head = emu.NewHeadIn(t, emu.Boot{Mode: or(v.Mode, CW), Pitch: Usual.Pitch, Freq: Usual.Freq}, emu.HeadPatches()...)
	h := s.Head
	h.Write(emu.MessagesPage, Messages(v.Messages, [4]byte{}))
	h.PutByte(0x20007601, 1, 0)
	h.Skip(0x0800E674, 0x080137FC, 0x08005324)
	h.Stub(0x080137D8, func(r [4]int) int { // start sending
		s.wire = append(s.wire, sent{s.Now + 9, h.Read(r[0], r[1])})
		return 0
	})
	h.Stub(0x08005308, func(r [4]int) int { return b2i(r[0] == 0x2000) }) // "sent"
	h.Call(mainPass)                                                      // one idle pass, or the first key counts as held
	return s
}

// Run is so many ms.
func (s *Shack) Run(ms int) {
	h, m := s.Head, s.Main
	h.T.Helper()
	for range ms {
		if s.Now++; s.Ticks {
			h.Put(HalfMs, 2*s.Now)
		}
		h.Call(0x0800F914) // its millisecond interrupt
		h.Call(everyMs)
		for len(s.wire) > 0 && s.wire[0].at <= s.Now {
			frame := s.wire[0].frame
			s.wire = s.wire[1:]
			if s.random.Float64() >= s.Loss {
				m.Write(Frame, frame)
				if s.Frame != nil {
					s.Frame(frame)
				}
			}
		}
		if s.Now%10 == 0 {
			h.Call(mainPass)
		}
		if s.Now%90 == 0 && s.random.Float64() >= s.Loss {
			h.Put(FromMain+8, m.Word(KeyReply)|m.Word(KeyFlags)>>4&1<<30)
		}
		m.Tick()
	}
}

// Drop is what is on the wire: it does not arrive.
func (s *Shack) Drop() { s.wire = nil }

// Log is what the main unit has done.
func (s *Shack) Log() []Tick { return s.Main.Log }

// Send holds the key of a message.
func (s *Shack) Send(message int) { s.Head.T.Helper(); s.SendFor(message, 1100) }

// SendFor holds it for so many ms.
func (s *Shack) SendFor(message, ms int) {
	s.Head.T.Helper()
	s.Head.Put(emu.Keys, MessageKeys[message])
	s.Run(ms)
	s.Head.Put(emu.Keys, 0)
}

// Press is a key for a moment.
func (s *Shack) Press(key int) {
	s.Head.T.Helper()
	s.Head.Put(emu.Keys, key)
	s.Run(60)
	s.Head.Put(emu.Keys, 0)
	s.Run(60)
}

// Key closes contacts for so many ms, and opens them.
func (s *Shack) Key(contacts, ms int) {
	s.Head.T.Helper()
	s.Main.Close(contacts)
	s.Run(ms)
	s.Main.Close(0)
}

// Playing is the number of the message that is being sent, or 0.
func (s *Shack) Playing() int { return s.Head.Byte(Playing) }

// ---- the editor ----

// EditorIsOpen is not 0 while it is.
const EditorIsOpen = Playing + 4

// Edit is something that somebody does in the editor of the messages.
type Edit struct {
	before func()
	knob   emu.Knob
	clicks int
	key    int
	ms     int
}

// EditDial turns the dial, EditKnob the filter knob, EditVolume the other one, EditKey holds a key for so many ms, and EditDo is something outside of
// the radio, right before what comes next.
func EditDial(clicks int) Edit   { return Edit{knob: emu.Dial, clicks: clicks} }
func EditKnob(clicks int) Edit   { return Edit{knob: emu.Filter, clicks: clicks} }
func EditVolume(clicks int) Edit { return Edit{knob: emu.Volume, clicks: clicks} }
func EditKey(key, ms int) Edit   { return Edit{key: key, ms: ms} }
func EditDo(f func()) Edit       { return Edit{before: f} }

// What ends it.
var (
	SaveText = EditKey(KeyPre, 3)
	QuitText = EditKey(KeyVM, 30)
)

// EditTyped turns to every letter and presses the dial.
func EditTyped(text string) []Edit { return typed(grid, text) }

// EditTypedCallsign is the same in the editor of the callsign, which has fewer signs.
func EditTypedCallsign(text string) []Edit { return typed(CallsignLetters, text) }

func typed(grid, text string) (out []Edit) {
	at, all := 0, len(grid)
	for _, c := range []byte(text) {
		to := strings.IndexByte(grid, c)
		out = append(out, EditDial((to-at+all/2+all)%all-all/2), EditKey(KeyDial, 3))
		at = to
	}
	return out
}

// Letters of the editor, for a message and for the callsign.
const (
	EditorLetters   = grid
	CallsignLetters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/?.- "
)

// EditMessage opens the editor for a message, with FUNC and its key, and does this there.
func EditMessage(h *emu.Head, message int, edits ...Edit) {
	h.T.Helper()
	h.PutByte(FuncIsOn, 1)
	h.Call(mainPass)
	inEditor(h, edits, func() {
		h.Put(emu.Keys, MessageKeys[message]) // press and release, through the stock main loop
		h.Call(mainPass)
		h.Put(emu.Keys, 0)
		h.Call(mainPass)
	})
}

// EditCallsign opens the one for the callsign: VM has been held for a second, and is let go there.
func EditCallsign(h *emu.Head, edits ...Edit) {
	h.T.Helper()
	inEditor(h, append([]Edit{EditKey(KeyVM, 3)}, edits...), func() {
		h.Put(emu.Keys, KeyVM)
		h.Call("vm_held", 0)
	})
}

func inEditor(h *emu.Head, edits []Edit, open func()) {
	h.T.Helper()
	wait := 0
	h.OnDelay = func(int) {
		if wait > 0 {
			if wait--; wait == 0 {
				h.Put(emu.Keys, 0)
			}
			return
		}
		for len(edits) > 0 && edits[0].before != nil {
			edits[0].before()
			edits = edits[1:]
		}
		check.That(h.T, len(edits) > 0, "the editor stays open")
		e := edits[0]
		edits = edits[1:]
		if e.key != 0 {
			h.Put(emu.Keys, e.key)
			wait = e.ms
		} else {
			h.Turn(e.knob, e.clicks)
		}
	}
	open()
	h.OnDelay = func(int) {}
	check.That(h.T, len(edits) == 0 && h.Word(emu.Keys) == 0, "the editor closed too early: %d steps are left", len(edits))
}

// Blind leaves out the drawing of text, for long sessions.
func Blind(h *emu.Head) *emu.Head {
	h.Skip(0x08016F54, 0x08016D94, 0x08016AC4, 0x080161EC)
	return h
}

// SavedMessages are those in the flash. They have to be there as the editor saves them, with these pauses of the voice messages.
func SavedMessages(h *emu.Head, voice [4]byte) map[int]Message {
	h.T.Helper()
	data, out := h.Read(emu.MessagesPage, 328), map[int]Message{}
	for n := 1; n < 5; n++ {
		slot := data[4+80*(n-1):]
		out[n] = Message{string(slot[2 : 2+int(slot[0])]), int(slot[1])}
	}
	check.Equal(h.T, data, Messages(out, voice))
	return out
}

// ---- somebody at the key ----

// Operator is somebody at the main unit's key.
type Operator struct {
	*Keyer
	Text    string // what the editor of the messages gets, if it is open
	Replies []int  // every ms
	Swapped bool   // the paddles are the other way round
	Codes   map[byte]string
	AfterMs func()  // or nil
	Side    *Teller // the key is in the jack on the side, or nil
	Count   int     // of the letters, as the head knows it
	editor  bool
}

// NewOperator is one in normal use. The text is in the line of the decoder.
func NewOperator(t testing.TB, v KeyerView) *Operator {
	t.Helper()
	o := &Operator{Keyer: NewKeyer(t, v), Codes: maps.Clone(AllCodes)}
	o.Receive("")
	return o
}

// NewEditor is one with the editor of the messages open.
func NewEditor(t testing.TB, v KeyerView) *Operator {
	t.Helper()
	o := &Operator{Keyer: NewKeyer(t, v), Codes: maps.Clone(AllCodes), editor: true}
	o.Put(KeyWord, Recording)
	return o
}

// Run holds these contacts for so many ms. 0 is none.
func (o *Operator) Run(contacts, ms int) {
	o.T.Helper()
	if o.Swapped && contacts != 0 && contacts != Both {
		contacts ^= Both
	}
	if o.Side == nil {
		o.Close(contacts)
	}
	for range ms {
		if o.Side != nil {
			o.Side.Tell(contacts)
		}
		o.Tick()
		if o.editor {
			o.report()
		} else if len(o.Log)%20 == 0 { // a turn of the main loop that asks for a character
			o.SetReg(emu.R10, Reply)
			o.SetReg(emu.SP, o.Stack-0x100)
			o.RunCode(0x0800C422, 0x0800C450)
		}
		if o.AfterMs != nil {
			o.AfterMs()
		}
	}
}

// Wait is Run without a contact.
func (o *Operator) Wait(ms int) { o.T.Helper(); o.Run(0, ms) }

func (o *Operator) report() {
	o.T.Helper()
	word := o.Uint(KeyReply)
	fresh := (word>>22 - o.Count) & 31
	check.That(o.T, fresh <= 2 && word&15 == 0, "the main unit reports %#x", word)
	for i := fresh - 1; i >= 0; i-- {
		o.Text += string(rune(32 + word>>(4+6*i)&63))
	}
	o.Count = word >> 22 & 31
	o.Replies = append(o.Replies, word)
}

func none() int { return 0 }

// Paddles sends a text with the paddles: each one is held until its element starts, and letters and words are spaced by ear. slack: more ms, or nil.
func (o *Operator) Paddles(text string, wpm int, slack func() int) {
	o.T.Helper()
	dit := 1200 / wpm
	if slack == nil {
		slack = none
	}
	down := func() bool { return len(o.Log) > 0 && o.Log[len(o.Log)-1].Down }
	for word := range strings.FieldsSeq(text) {
		for _, c := range []byte(word) {
			for _, e := range o.code(c) {
				for !down() {
					o.Run(map[rune]int{'.': Dit, '-': Dah}[e], 1)
				}
				for down() {
					o.Wait(1)
				}
			}
			o.Wait(3*dit + slack())
		}
		o.Wait(4*dit + slack())
	}
}

// Straight sends it with a straight key. slack: how much longer each part is, as a fraction, or nil.
func (o *Operator) Straight(text string, wpm int, slack func() float64) {
	o.T.Helper()
	dit := 1200 / float64(wpm)
	if slack == nil {
		slack = func() float64 { return 0 }
	}
	for word := range strings.FieldsSeq(text) {
		for _, c := range []byte(word) {
			for _, e := range o.code(c) {
				o.Run(1, int(dit*map[rune]float64{'.': 1, '-': 3}[e]*(1+slack())))
				o.Wait(int(dit * (1 + slack())))
			}
			o.Wait(int(2 * dit))
		}
		o.Wait(int(4 * dit))
	}
}

func (o *Operator) code(c byte) string {
	o.T.Helper()
	code, known := o.Codes[c]
	check.That(o.T, known, "nobody can send %q", c)
	return code
}

// Send is Straight or Paddles, by what is connected.
func (o *Operator) Send(text string, wpm int) {
	o.T.Helper()
	if o.Word(KeyTypeAt) == HandKey {
		o.Straight(text, wpm, nil)
	} else {
		o.Paddles(text, wpm, nil)
	}
}

const (
	decoded   = DecoderAt + 0x1740 // stock's ring of letters
	decodedAt = DecoderAt + 0x17C6 // where the next one goes
)

// Receive is as if stock's decoder had heard that.
func (o *Operator) Receive(text string) {
	at := o.Byte(decodedAt)
	for _, c := range []byte(text) {
		o.PutByte(decoded+at, int(c))
		at = (at + 1) & 0x7F
	}
	o.PutByte(decodedAt, at)
}

// Line is what the main unit sends to the head, without the spaces before it.
func (o *Operator) Line() string {
	o.T.Helper()
	line := o.Read(DecoderLine, 28)
	// always full, so that stock's code for a short line never runs
	check.That(o.T, line[27] == 0 && !slices.Contains(line[:27], 0), "the line has the 0 at the wrong place: %q", line)
	return strings.TrimLeft(string(line[:27]), " ")
}

// MessageWord is part of a message, as the head sends it: three letters, with "\x5f" for none.
func MessageWord(number, part int, letters string) int {
	word := number<<29 | part<<24
	for i, c := range []byte(letters) {
		word |= int(c-32) & 63 << (6 + 6*i)
	}
	return word
}

// MessageEnd is the word after the last part.
func MessageEnd(number int) int { return number<<29 | LostMessage }
