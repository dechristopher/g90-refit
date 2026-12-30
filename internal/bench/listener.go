package bench

import "testing"

// Listener is the main unit from start-up on, which is fed with samples from its own converter and decodes them.
type Listener struct {
	*Main
	Text  string // all that has been printed
	Turns int    // of the main loop's part of the decoder in a block of audio
}

// ListenerView is how it is set. Zero values: all patches, CW, 700 Hz, from 450 to 950 Hz.
type ListenerView struct {
	Patches   Patches
	Mode      int
	Tone      int
	Low, High int // Hz
}

// NewListener makes one.
func NewListener(t testing.TB, v ListenerView) *Listener {
	t.Helper()
	l := &Listener{Main: bareMain(t, false, v.Patches.Names()), Turns: 1}
	l.noRelays()
	l.SetVolume(6, or(v.Mode, CW))
	l.Run(Started)
	l.Tune(or(v.Tone, UsualTone), or(v.Low, 450), or(v.High, 950))
	l.Put(Muted, 1) // nearly done with the silence at start-up
	return l
}

// Tune changes the tone and the edges of the filter, in Hz.
func (l *Listener) Tune(tone, low, high int) {
	l.T.Helper()
	l.SetTone(tone)
	l.Config[AtHigh], l.Config[AtLow] = byte(high/50-1), byte(low/50-1)
	l.Passes(2)
}

// printed is what the main unit has printed since the last time.
func (l *Listener) printed() (out string) {
	from, to := l.Byte(decodedAt-1), l.Byte(decodedAt)
	l.PutByte(decodedAt-1, to)
	for ; from != to; from = (from + 1) % 128 {
		out += string(rune(l.Byte(decoded + from)))
	}
	return out
}

// Feed lets it hear this. A tone of f Hz is what the receiver makes of a signal f Hz below its center.
func (l *Listener) Feed(audio []float64) {
	l.T.Helper()
	turns := l.Turns
	if !l.Has("turn") {
		turns = 0
	}
	z := Analytic(audio)
	for at := 0; at+Block <= len(z); at += Block {
		iq := make([]float64, 0, 2*Block)
		for _, v := range z[at : at+Block] {
			iq = append(iq, 1e-3*real(v), -1e-3*imag(v))
		}
		raw := Converter(iq...)
		l.Write(Buffers[1], raw)
		l.Write(Buffers[3], raw)
		l.Put(buffersAt, Buffers[:]...)
		l.Interrupt(ISR)
		if at/Block%3 != 0 { // a block is 2/3 ms
			l.Interrupt(timerISR)
		}
		for range turns {
			l.Call("turn")
		}
		l.Text += l.printed()
	}
}
