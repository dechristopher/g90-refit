package side

import (
	"slices"
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// What else listens to a key.

func repeated(t *testing.T) *Shack {
	t.Helper()
	return NewShack(t, ShackView{Messages: map[int]Message{2: {Text: "CQ CQ CQ", Pause: 4}}, Keyer: AtPaddle(20)})
}

// inAnElement waits until one has begun 20 ms ago.
func inAnElement(s *Shack) {
	for log := s.Log(); !log[len(log)-1].Down || !log[len(log)-20].Down; log = s.Log() {
		s.Run(1)
	}
}

func quiet(t *testing.T, s *Shack) {
	t.Helper()
	log := s.Log()
	check.That(t, s.Playing() == 0 && !slices.ContainsFunc(log[len(log)-4500:], Tick.IsDown), "it goes on")
}

// In the middle of an element, as the key on the back does. Then it sends.
func TestItStopsACWMessage(t *testing.T) {
	for _, c := range [][3]int{{HandKey, 1, 2}, {Paddle, 60, 1}, {Paddle, 180, 2}, {PaddleTurned, 180, 1}} {
		check.Each(t, c, func(t *testing.T) {
			kind, first, contact := c[0], c[1], c[2]
			s := repeated(t)
			s.Main.Put(KeyTypeAt, or(kind, Paddle))
			s.Send(2)
			inAnElement(s)
			start, head := len(s.Log()), NewTeller(s.Main.Machine, kind)
			for ms := range 800 {
				if ms < 500 {
					head.Tell(contact)
				} else {
					head.Tell(0)
				}
				s.Run(1)
			}
			after := s.Log()[start:]
			check.That(t, !after[12].Down, "it is not up within 12 ms")
			s.Run(5000) // past the repeat pause
			quiet(t, s)
			if kind != HandKey {
				runs := Runs(s.Log()[start+12:])
				check.That(t, len(runs) > 2 && runs[0].Ms == first, "it sends %v", runs)
			}
		})
	}
}

// A straight key at the side has sent last, and a paddle is at the back.
func TestTheBackStopsACWMessageWhileTheSideIsInUse(t *testing.T) {
	t.Parallel()
	s := repeated(t)
	head := NewTeller(s.Main.Machine, HandKey)
	for ms := range 400 {
		if ms > 100 && ms < 200 {
			head.Tell(Tip)
		} else {
			head.Tell(0)
		}
		s.Run(1)
	}
	check.That(t, slices.ContainsFunc(s.Log(), Tick.IsDown), "it is dead")
	s.Send(2)
	inAnElement(s)
	start := len(s.Log())
	s.Key(1, 100)
	s.Run(6000)
	check.That(t, !s.Log()[start+4].Down, "it is not up within 4 ms")
	quiet(t, s)
}

func TestItStopsAVoiceMessage(t *testing.T) {
	for _, contact := range []int{Ring, Tip} {
		check.Each(t, contact, func(t *testing.T) {
			b := NewBoothWith(t, RadioView{})
			b.Ask(SendIt, 0, 2)
			b.Passes(30)
			check.That(t, b.Transmitting() && b.Busy(), "it does not send")
			head := NewTeller(b.Machine, Paddle)
			tell := func(ms, contacts int) {
				for range ms {
					head.Tell(contacts)
					b.Call(0x0800ADD8)
				}
			}
			tell(40, 0) // it has not been closed since power-on
			check.That(t, b.Busy(), "it has stopped")
			tell(30, contact)
			b.Passes(3)
			check.That(t, !b.Busy() && b.Asks()&ByMessage == 0, "it goes on")
			tell(200, 0)
			b.Passes(120)
			check.That(t, !b.Transmitting() && b.Asks()&ByMessage == 0, "it goes on")
		})
	}
}

func TestTheEditorHearsIt(t *testing.T) {
	for _, kind := range []int{HandKey, Paddle} {
		check.Each(t, kind, func(t *testing.T) {
			o := NewEditor(t, AtPaddle(20))
			o.Side = NewTeller(o.Machine, kind)
			if kind == HandKey {
				o.Straight("CQ DE KF1BER", 20, nil)
			} else {
				o.Paddles("CQ DE KF1BER", 20, nil)
			}
			check.That(t, strings.HasSuffix(strings.TrimSpace(o.Text), "DE KF1BER"), "it has %q", o.Text)
			check.That(t, !slices.ContainsFunc(o.Log, Tick.IsTX), "it transmits")
		})
	}
}
