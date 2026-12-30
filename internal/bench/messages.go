package bench

import (
	"encoding/binary"
	"math/bits"
	"strings"

	"github.com/dechristopher/g90-refit/internal/emu"
)

// The CW messages.

// Message is one: its text, and the pause until it is sent again, in half seconds.
type Message struct {
	Text  string
	Pause int
}

// Playing is the number of the message that the head sends, or 0.
const Playing = 0x20008858

// Messages is what the editor saves, for the page emu.MessagesPage: numbers from 1 to 4, and the pauses of the voice messages.
func Messages(messages map[int]Message, voice [4]byte) []byte {
	out := []byte("CWM1")
	for n := 1; n <= 4; n++ {
		m := messages[n]
		slot := make([]byte, 80)
		slot[0], slot[1], slot[79] = byte(len(m.Text)), byte(m.Pause), voice[n-1]
		copy(slot[2:79], m.Text)
		out = append(out, slot...)
	}
	total := uint32(0)
	for at := 0; at < len(out); at += 4 {
		total = bits.RotateLeft32(total, 5) ^ binary.LittleEndian.Uint32(out[at:])
	}
	return binary.LittleEndian.AppendUint32(out, total)
}

// grid has the letters of the editor, in the order in which the dial goes through them.
const grid = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/?.,=+(> "

// Typed has a text in the editor: the dial to each letter, and a press.
func Typed(text string) (acts []Act) {
	at := 0
	for _, c := range text {
		to := strings.IndexRune(grid, c)
		acts = append(acts, ByDial((to-at+22+45)%45-22), Key(KeyDial))
		at = to
	}
	return acts
}

// LetsGo is for the pages of the messages. They wait until all keys are up before they close, and somebody lets go then.
func (d *Desk) LetsGo() {
	polls, waits := 0, 0
	d.OnDelay = func(int) {
		if d.polls != polls {
			polls, waits = d.polls, 0
			return
		}
		if waits++; waits > 20 {
			d.Put(emu.Keys, 0)
		}
	}
}
