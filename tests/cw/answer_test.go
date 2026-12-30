package cw

import (
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// What the main unit tells CW Focus: where the station is, how many characters there have been, and which of the last ones are our own. It has one
// word for that, and the head says what it wants to have in it.

const (
	asksAt    = Frame + 0x37
	asks      = 4
	frameGoes = 0x2000D74C // 1 while the main unit sends its frame
	isAnswer  = 1 << 27
	notYet    = 0x7FF // where the station is: it cannot tell
)

type answer struct {
	station, count, own int
	is                  bool
}

func answerOf(word int) answer {
	return answer{word >> 4 & 0x7FF, word >> 15 & 31, word >> 20 & 127, word&isAnswer != 0}
}

// questioned is a main unit that is asked.
func questioned(t *testing.T, wpm int) *Operator {
	t.Helper()
	o := NewOperator(t, AtPaddle(wpm))
	o.PutByte(asksAt, asks)
	return o
}

func now(o *Operator) answer { return answerOf(o.Uint(KeyReply)) }

func TestItCountsTheCharactersAndTellsWhoseTheyAre(t *testing.T) {
	t.Parallel()
	o := questioned(t, 30)
	o.Wait(200)
	first := now(o)
	check.That(t, first.station == notYet && !first.is, "it has not heard anything yet, and says %+v", first)
	is := func(more, own int) {
		t.Helper()
		a := now(o)
		check.Equal(t, []int{a.count, a.own}, []int{(first.count + more) % 32, own})
	}
	o.Receive("KF1BER")
	o.Wait(300)
	is(6, 0)
	o.Paddles("TU", 30, nil)
	o.Wait(300)
	_, said, _ := strings.Cut(o.Line(), "KF1BER")
	check.That(t, strings.Contains(said, "TU"), "it has sent %q", said)
	own := now(o).own
	is(6+len(said), own)
	check.That(t, own == 1<<len(said)-1 || own == (1<<len(trim(said))-1)<<1, "of %q it takes %07b for ours", said, own) // the space is nobody's
	o.Receive("K")
	o.Wait(100)
	is(7+len(said), own<<1&127)
	o.Receive("ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	o.Wait(700)
	is(33+len(said), 0)
}

func TestWithoutTheQuestionTheWordIsWhatItWas(t *testing.T) {
	t.Parallel()
	o := questioned(t, 30)
	o.Paddles("K", 30, nil)
	o.Wait(300)
	check.That(t, o.Uint(KeyReply)&0xFFFFFFF != 0, "it says nothing")
	o.PutByte(asksAt, 0)
	o.Wait(5)
	check.Equal(t, o.Uint(KeyReply)&0xFFFFFFF, 0)
}

func TestAFrameThatIsOnItsWayDoesNotChange(t *testing.T) {
	t.Parallel()
	o := questioned(t, 30)
	o.Receive("CQ")
	o.Wait(100)
	last := -1
	for range 12 {
		o.Put(frameGoes, 1)
		before := o.Uint(KeyReply)
		o.Receive("E")
		for range 32 {
			o.Wait(1)
			check.Equal(t, o.Uint(KeyReply), before)
		}
		o.Put(frameGoes, 2)
		o.Wait(50)
		count := now(o).count
		check.That(t, last < 0 || count == (last+1)%32, "it has counted %d after %d", count, last)
		last = count
	}
	for i := range 12 {
		o.Put(KeyWord, []int{MessageWord(1, 0, "CQ "), MessageWord(1, 1, "K\x5f\x5f"), MessageEnd(1)}[i%3])
		o.Wait(20)
	}
	check.Equal(t, o.Uint(KeyReply)&15, 9)
	o.Put(frameGoes, 1)
	o.Run(Dit, 20)
	o.Wait(20)
	check.Equal(t, o.Uint(KeyReply)&8, 0, "a message has ended, and the head has to know that at once")
}

// What is received and what is sent, in the frames that the main unit sends, is what the head writes. Some of them may be lost.
func TestBothUnitsTogether(t *testing.T) {
	t.Parallel()
	for name, loss := range map[string]float64{"no loss": 0, "a third is lost": 0.3} {
		check.Each(t, name, func(t *testing.T) {
			o, f, r := questioned(t, 25), NewFocus(t, FocusView{}), emu.Rand(9)
			o.AfterMs = func() {
				if len(o.Log)%85 == 0 && r.Float64() >= loss {
					f.PutByte(FromMain, 0xB0, 0, 0, 132)
					f.PutHalf(FromMain+4, 0, 0x1123)
					f.Put(FromMain+8, o.Uint(KeyReply))
					f.Write(0x2000568C, o.Read(DecoderLine, 28))
					f.PutByte(0x20000334, 1)
					f.Call(0x0800C170)
				}
			}
			var letters string // without spaces, and whose each one is
			var own []bool
			for _, part := range []struct {
				text string
				own  bool
			}{{"KF1BER DE K4SWL K4SWL ", false}, {"TU EE 5NN ", true}, {"EEE ES TT 73 ", false}, {"EE", true}} {
				if part.own {
					o.Paddles(part.text, 25, nil)
				} else {
					for _, c := range part.text {
						o.Receive(string(c))
						o.Wait(60)
					}
				}
				o.Wait(400)
				for _, c := range strings.ReplaceAll(part.text, " ", "") {
					letters, own = letters+string(c), append(own, part.own)
				}
			}
			o.Wait(6 * 85)
			lines, _ := f.Written()
			shown, there := strings.Fields(lines[0].Text+" "+lines[1].Text), strings.Fields(o.Line())
			check.That(t, len(shown) >= 4, "there is only %q", shown)
			check.Equal(t, shown, there[len(there)-len(shown):])
			check.That(t, strings.HasSuffix(letters, strings.Join(shown, "")), "%q is not the end of %q", shown, letters)
			var amber []bool
			for n, line := range lines {
				for i := range 16 {
					if ink, ok := line.Inks[i]; ok {
						amber = append(amber, Same(ink, map[int]int{0: 0x00779F, 1: InAmber}[n]))
					}
				}
			}
			check.Equal(t, amber, own[len(own)-len(amber):], "which letters of %q are amber", shown)
		})
	}
}

// The main unit tells either what is keyed or where the station is. CW Focus asks for that, and the editor must not.
func TestTheEditorHearsThePaddleWhileCWFocusIsOn(t *testing.T) {
	t.Parallel()
	f := NewFocus(t, FocusView{View: FocusThin})
	f.Station = 40
	f.Hear("CQ CQ")
	check.Equal(t, f.Byte(WantsCW), 1)
	look := EditDial(0)
	say := func(word int) Edit { return EditDo(func() { f.Put(FromMain+8, word) }) }
	keyed := func(count int, last string) Edit { // the last three
		word := count & 31 << 22
		for i, c := range []byte(last) {
			word |= int(c-32) << (16 - 6*i)
		}
		return say(word)
	}
	script := edits(look, EditDo(func() { check.Equal(t, f.Byte(WantsCW), 0) }))
	for _, hz := range []int{notYet, 1064 | 1<<23, 1000 | 1<<23, notYet} { // answers that were already on their way
		script = append(script, say(hz<<4|29<<15|5<<20), look, look)
	}
	for _, k := range []Edit{keyed(30, "  E"), keyed(31, "  K"), keyed(33, "K1A"), keyed(33, "K1A"), keyed(35, "ABC")} {
		script = append(script, k, look, look)
	}
	EditMessage(f.Head, 1, append(script, SaveText)...)
	isSaved(f.Head, 1, "K1ABC", 0)
	f.Frame()
	check.Equal(t, f.Byte(WantsCW), 1)
	f.Whole()
}
