package side

import (
	"fmt"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The USB cable for flashing is in the same jack, and the head starts again with the cable still there.

var bothKinds = map[string]PairView{"paddle": paddles(Paddle), "straight": straight(0.3)}

// staysQuiet is for so many ms with these contacts closed at the side.
func staysQuiet(t *testing.T, p *Pair, ms float64, side []Closes) {
	t.Helper()
	key, air := p.Run(ms, side, nil)
	check.That(t, len(key) == 0 && len(air) == 0, "it sends: %v %v", key, air)
}

// The line of a cable that works is high. Then somebody pulls out its other end, and the chip without a supply pulls the line down.
func TestACableDoesNotSend(t *testing.T) {
	for kind, v := range bothKinds {
		for _, high := range []float64{0, 0.4, 3, 12, 19.7, 20.3, 33, 400, 1000} {
			check.Each(t, fmt.Sprint(kind, high), func(t *testing.T) {
				from := 0.
				v.Cable = func(ms float64) int {
					if ms < from+high {
						return High
					}
					return Low
				}
				p := NewPair(t, v) // the cable is there from the first moment on, for 150 ms and more
				from = p.Now()
				staysQuiet(t, p, high+1500, nil)
			})
		}
	}
}

// Both lines go down then, if the chip also has hold of the other one.
func TestNeitherLineOfACableSends(t *testing.T) {
	for kind, v := range bothKinds {
		check.Each(t, kind, func(t *testing.T) {
			on := true
			v.Cable = func(float64) int {
				if on {
					return High
				}
				return Low
			}
			p := NewPair(t, v)
			staysQuiet(t, p, 300, nil)
			on = false
			staysQuiet(t, p, 1000, closes(0, 1000, both))
		})
	}
}

// A program on the computer that asks for the frequency, again and again, or noise.
func TestTheDataOfAComputerDoNotSend(t *testing.T) {
	for kind, v := range bothKinds {
		for seed := range 8 {
			check.Each(t, fmt.Sprint(kind, seed), func(t *testing.T) {
				r, line, until := emu.Rand(seed), High, 0.
				v.Cable = func(ms float64) int {
					if ms >= until {
						line = High + Low - line
						until = ms + []float64{0.5, 1, 4, 30}[r.IntN(4)]*r.Float64()
						if line == High {
							until += float64(r.IntN(3) * 20)
						}
					}
					return line
				}
				p := NewPair(t, v)
				staysQuiet(t, p, 3000, nil)
			})
		}
	}
}

// Without a supply it lives on what the head gives it, and its line goes up and down by itself.
func TestACableWithoutASupplyDoesNotSend(t *testing.T) {
	for kind, v := range bothKinds {
		for seed := range 6 {
			check.Each(t, fmt.Sprint(kind, seed), func(t *testing.T) {
				r, line, until := emu.Rand(seed), Low, 0.
				if seed%2 == 0 { // it had one at first
					line, until = High, 200
				}
				v.Cable = func(ms float64) int {
					for ms >= until {
						if until += 5 + 900*r.Float64(); line == Loose {
							line = Low
						} else {
							line = Loose
						}
					}
					return line
				}
				p := NewPair(t, v)
				staysQuiet(t, p, 6000, nil)
			})
		}
	}
}

// With a key that has worked before: the cable takes its place, and is found out while its line is still high.
func TestACableInsteadOfTheKey(t *testing.T) {
	for kind, v := range bothKinds {
		check.Each(t, kind, func(t *testing.T) {
			line := Loose
			v.Cable = func(float64) int { return line }
			p := NewPair(t, v)
			key, _ := p.Run(700, closes(20, 80, Tip), nil)
			check.That(t, len(key) >= 2, "the key is dead")
			line = High
			staysQuiet(t, p, 400, nil)
			line = Low
			staysQuiet(t, p, 1000, nil)
			line = High
			staysQuiet(t, p, 400, nil)
			line = Loose // and now the key is back
			staysQuiet(t, p, 1020, nil)
			key, _ = p.Run(700, closes(0, 60, Tip), nil)
			check.That(t, len(key) >= 2 && key[0].Ms < 20, "the key is dead: %v", key)
		})
	}
}

// The test is over before anybody can hear it, and never runs between two elements.
func TestTheTestForACableIsNotInTheWay(t *testing.T) {
	for kind, v := range bothKinds {
		check.Each(t, kind, func(t *testing.T) {
			p, tests, since := NewPair(t, v), 0, 0.
			p.Run(1000, nil, nil)
			p.Cable = func(ms float64) int { // asked before each tick, and whenever the line is pulled another way
				if down := !p.PulledUp(); down && since == 0 {
					since = ms
				} else if !down && since > 0 {
					check.Near(t, ms-since, 0.5, 0.01)
					tests++
					since = 0
				}
				return Loose
			}
			p.Run(1000, nil, nil)
			check.Between(t, tests, 100, 150)
			tests = 0
			p.Run(1000, dits(10, 50, 50, 10), nil)
			check.Between(t, tests, 0, 50) // none until 0.3 s after the last dit
			p.Head.PutByte(SideIs, SidePort)
			p.Run(100, nil, nil)
			check.That(t, p.IsPort() && p.PulledUp(), "the port is not as stock has it")
			tests = 0
			p.Run(300, nil, nil)
			check.Equal(t, tests, 0)
		})
	}
}
