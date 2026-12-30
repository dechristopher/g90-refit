package knobs

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The knobs with real contacts: stock's routine and ours, called by the head's 1 ms timer, get the same ones.

const (
	theDial = iota
	theFilterKnob
	theVolumeKnob
	knobCount

	knobsAt = 0x20000368 // what stock keeps for each, 36 bytes
	knobMs  = 0x0800900C // the timer
	ourKept = 0x20009820 // what the patch keeps
)

type pin struct{ port, bit int }

var (
	inputs   = [3]int{0x40010808, 0x40010C08, 0x40011008} // of ports A, B, C
	contactA = [knobCount]pin{{1, 3}, {2, 14}, {2, 15}}
	contactB = [knobCount]pin{{1, 4}, {0, 1}, {0, 0}}
	lags     = []float64{0.12, 0.25, 0.38} // clicks from A to B
	way      = [knobCount]int{1, -1, 1}
	stocks   = "head"
	ours     = "knob-head"
)

// quality is what is wrong with a contact.
type quality struct {
	bounce int     // ms of chatter after a change
	bad    float64 // how often it makes no contact when it should, at random
	spots  float64 // in how many clicks it makes none at all
	width  float64 // how much of a click it is closed: 0 is a half
}

// contact says for every ms whether it is open.
func contact(position []float64, lag float64, q quality, r *rand.Rand) []bool {
	if q.width == 0 {
		q.width = 0.5
	}
	open, missing := make([]bool, len(position)), map[float64]bool{}
	for n, x := range position {
		in := x - lag - math.Floor(x-lag)
		open[n] = math.Abs(in-0.5) > q.width/2
	}
	out := slices.Clone(open)
	for n, is := range open {
		if n > 0 && is != open[n-1] {
			for k := n; k < min(n+q.bounce, len(out)); k++ {
				out[k] = r.IntN(2) == 0
			}
		}
	}
	for n, x := range position {
		if q.bad > 0 && r.Float64() < q.bad {
			out[n] = true
		}
		if q.spots > 0 {
			click := math.Floor(x - lag)
			none, known := missing[click]
			if !known {
				none = r.Float64() < q.spots
				missing[click] = none
			}
			out[n] = out[n] || none
		}
	}
	return out
}

// contacts of a knob: open or not for every ms, or nil if nobody turns it.
type contacts struct{ a, b []bool }

// steps that are counted in every ms by each knob.
type steps [knobCount][]int

func (s steps) sum(knob int) (sum int) {
	for _, n := range s[knob] {
		sum += n
	}
	return sum
}

func (s steps) moves(knob int) (sum int) {
	for _, n := range s[knob] {
		sum += max(n, -n)
	}
	return sum
}

// read gives these contacts to the timer. It also returns what stock keeps for each knob in the end.
func read(t *testing.T, patch string, turned [knobCount]contacts, ram []byte) (out steps, kept []byte) {
	t.Helper()
	m := emu.New(t, patch)
	if ram != nil {
		m.Write(ourKept, ram)
	}
	m.Returns(1, 0x080063FC)
	m.Skip(0x08006414, 0x080132C0, 0x0800F914, 0x0800BFC4, 0x08012C2C, 0x08006F70) // the rest of it
	length := 0
	for _, c := range turned {
		length = max(length, len(c.a))
	}
	var last [knobCount]int
	for ms := range length {
		levels := [3]int{0xFFFF, 0xFFFF, 0xFFFF}
		for knob, c := range turned {
			if ms < len(c.a) && !c.a[ms] {
				levels[contactA[knob].port] &^= 1 << contactA[knob].bit
			}
			if ms < len(c.b) && !c.b[ms] {
				levels[contactB[knob].port] &^= 1 << contactB[knob].bit
			}
		}
		for port, level := range levels {
			m.Put(inputs[port], level)
		}
		m.Call(knobMs)
		for knob := range last {
			now := m.Word(knobsAt + 0x24*knob + 4)
			out[knob] = append(out[knob], now-last[knob])
			last[knob] = now
		}
	}
	for knob, c := range turned {
		check.That(t, c.a != nil || out.moves(knob) == 0, "knob %d counts, too", knob)
	}
	return out, m.Read(knobsAt, knobCount*0x24)
}

// turn is the position of a knob in clicks, for every ms, from rest to rest. snap: it jumps from click to click, and waits there.
func turn(speed, clicks float64, snap bool) []float64 {
	far, sign := math.Abs(clicks), math.Copysign(1, clicks)
	out := make([]float64, 20)
	for ms := range int(1000*far/speed) + 1 {
		x := min(float64(ms)*speed/1000, far)
		if snap {
			whole := math.Floor(x)
			x = whole + max(0, min(1, (x-whole-0.5)*2))
		}
		out = append(out, sign*x)
	}
	return append(out, slices.Repeat([]float64{clicks}, 20)...)
}

// three is the dial forward, the filter knob back, the volume knob forward and a little slower, all at once.
func three(speed float64, clicks int, snap bool, lag float64, a, b quality) (out [knobCount]contacts) {
	for knob := range out {
		s := speed
		if knob == theVolumeKnob {
			s *= 0.93
		}
		x := turn(s, float64(way[knob]*clicks), snap)
		out[knob] = contacts{contact(x, 0, a, emu.Rand(knob)), contact(x, lag, b, emu.Rand(knob+9))}
	}
	return out
}

func off(got, want int) int { return max(got-want, want-got) }

// ---- good knobs ----

func TestEveryClickOfAGoodKnobCountsAsInStock(t *testing.T) {
	// In the same ms, and with nothing else different that stock keeps.
	t.Parallel()
	for _, c := range [][2]int{{2, 2}, {8, 2}, {20, 2}, {30, 1}, {40, 0}} {
		for _, lag := range lags {
			for _, snap := range []bool{false, true} {
				check.Each(t, named(c, lag, snap), func(t *testing.T) {
					clicks := 40
					if c[0] == 2 {
						clicks = 8
					}
					q := quality{bounce: c[1]}
					knobs := three(float64(c[0]), clicks, snap, lag, q, q)
					stock, kept := read(t, stocks, knobs, nil)
					own, keptToo := read(t, ours, knobs, nil)
					for k := range knobs {
						check.Equal(t, stock.sum(k), way[k]*clicks)
						check.Equal(t, own[k], stock[k])
					}
					check.Equal(t, keptToo, kept)
				})
			}
		}
	}
}

func TestNeverWorseThanStock(t *testing.T) {
	// Up to five turns a second, where stock begins to miscount, and with contacts that chatter for as long as they are apart. Where stock is right,
	// so are we.
	t.Parallel()
	for _, speed := range []int{25, 35, 45, 60, 80, 100} {
		for bounce := range 3 {
			check.Each(t, named(speed, bounce), func(t *testing.T) {
				inStock, inOurs := 0, 0
				for _, lag := range lags {
					for _, snap := range []bool{false, true} {
						q := quality{bounce: bounce}
						knobs := three(float64(speed), 40, snap, lag, q, q)
						stock, _ := read(t, stocks, knobs, nil)
						own, _ := read(t, ours, knobs, nil)
						for k := range knobs {
							a, b := off(stock.sum(k), 40*way[k]), off(own.sum(k), 40*way[k])
							inStock += a
							inOurs += b
							if speed*bounce > 100 || snap && speed*bounce == 100 { // hardly a clean ms is left: here chance decides, too
								continue
							}
							check.That(t, b <= a, "knob %d: %d clicks wrong, in stock %d", k, b, a)
							check.That(t, a > 0 || slices.Equal(own[k], stock[k]), "knob %d counts at another time", k)
						}
					}
				}
				check.That(t, inOurs < inStock || inStock == 0 && inOurs == 0, "%d clicks wrong, in stock %d", inOurs, inStock)
			})
		}
	}
}

func TestGoodKnobsOfAllKinds(t *testing.T) {
	// Any speed, any distance between the contacts, which need not be equal. Over 55,000 clicks were tried this way once.
	t.Parallel()
	for seed := range 4 {
		check.Each(t, seed, func(t *testing.T) {
			r := emu.Rand(seed)
			for range 12 {
				var knobs [knobCount]contacts
				var wanted [knobCount]int
				for k := range knobs {
					speed := math.Exp(emu.Uniform(r, math.Log(3), math.Log(70)))
					wanted[k] = (1 - 2*r.IntN(2)) * max(3, min(30, int(speed*2)))
					x := turn(speed, float64(wanted[k]), speed < 40 && r.IntN(2) == 1)
					a, b := quality{bounce: r.IntN(3), width: emu.Uniform(r, 0.4, 0.6)}, quality{width: emu.Uniform(r, 0.4, 0.6)}
					b.bounce = a.bounce
					knobs[k] = contacts{contact(x, 0, a, r), contact(x, emu.Uniform(r, 0.1, 0.4), b, r)}
				}
				stock, _ := read(t, stocks, knobs, nil)
				own, _ := read(t, ours, knobs, nil)
				for k, n := range wanted {
					if stock.sum(k) == n && stock.moves(k) == max(n, -n) {
						check.Equal(t, own[k], stock[k])
					} else {
						a, b := off(stock.sum(k), n), off(own.sum(k), n)
						check.That(t, b <= a, "%d clicks wrong, in stock %d", b, a)
					}
				}
			}
		})
	}
}

func TestTurningRoundInTheMiddleOfAClick(t *testing.T) {
	// Into the click and out again on the same side is no step. Stock counts it, away from where the knob was.
	t.Parallel()
	x := make([]float64, 20)
	for _, far := range []float64{0.4, 0.6, -0.4, -0.6} {
		for range 10 {
			for n := range 120 {
				x = append(x, far*float64(min(n, 119-n))/59)
			}
		}
	}
	var knobs [knobCount]contacts
	for k := range knobs {
		knobs[k] = contacts{contact(x, 0, quality{}, nil), contact(x, 0.25, quality{}, nil)}
	}
	stock, _ := read(t, stocks, knobs, nil)
	own, _ := read(t, ours, knobs, nil)
	for k := range knobs {
		check.That(t, stock.moves(k) >= 30 && own.moves(k) == 0, "knob %d: %d steps, in stock %d", k, own.moves(k), stock.moves(k))
	}
}

func TestWanderingAbout(t *testing.T) {
	// An hour of tuning, as it were: slowly back and forth. The frequency is where the dial is.
	t.Parallel()
	inStock, inOurs := 0.0, 0.0
	for seed := range 4 {
		r := emu.Rand(seed)
		var paths [knobCount][]float64
		var knobs [knobCount]contacts
		for k := range paths {
			push, at, speed := make([]float64, 10149), 0.0, 0.0
			for n := range push {
				push[n] = r.NormFloat64()
			}
			paths[k] = make([]float64, 20)
			for n, p := range push { // the mean of the last 150, but as strong as one
				if speed += p; n < 149 {
					continue
				}
				at += 0.003 * speed / math.Sqrt(150)
				paths[k] = append(paths[k], at)
				speed -= push[n-149]
			}
			q := quality{bounce: 1}
			knobs[k] = contacts{contact(paths[k], 0, q, emu.Rand(k)), contact(paths[k], 0.25, q, emu.Rand(k+9))}
		}
		away := func(patch string) (sum float64) {
			s, _ := read(t, patch, knobs, nil)
			for k, x := range paths {
				at, most := 0, 0.0
				for n, step := range s[k] {
					at += step
					most = max(most, math.Abs(float64(at)-x[n]))
				}
				sum += most
			}
			return sum
		}
		inStock += away(stocks)
		inOurs += away(ours)
	}
	check.That(t, inOurs < inStock/2, "%g clicks away, in stock %g", inOurs, inStock)
}

func TestItDoesNotMatterWhatTheMemoryHoldsAtPowerOn(t *testing.T) {
	t.Parallel()
	knobs := three(15, 6, true, 0.25, quality{}, quality{})
	want, _ := read(t, stocks, knobs, nil)
	r, anything := emu.Rand(5), make([]byte, 120)
	for n := range anything {
		anything[n] = byte(r.IntN(256))
	}
	for _, ram := range [][]byte{slices.Repeat([]byte{0xFF}, 120), slices.Repeat([]byte{0x7F}, 120), anything} {
		got, _ := read(t, ours, knobs, ram)
		check.Equal(t, got, want)
	}
}

// ---- bad ones ----

// score is how many per cent of the clicks count the right way and the wrong way, on the dial and on the filter knob.
type score struct{ right, wrong, rightBack, wrongBack int }

func scoreOf(t *testing.T, patch string, knobs [knobCount]contacts, clicks int) score {
	t.Helper()
	s, _ := read(t, patch, knobs, nil)
	percent := func(knob, sign int) int {
		n := 0
		for _, step := range s[knob] {
			if step*sign > 0 {
				n++
			}
		}
		return int(math.Round(100 * float64(n) / float64(clicks)))
	}
	return score{percent(theDial, 1), percent(theDial, -1), percent(theFilterKnob, -1), percent(theFilterKnob, 1)}
}

func TestABadDirectionContact(t *testing.T) {
	// What the owner's filter knob did: turned one way, it steps back and forth.
	t.Parallel()
	for _, bad := range []float64{0.2, 0.5, 0.8} {
		for _, speed := range []float64{5, 15, 30} { // snapping, it is twice as fast in between
			for _, snap := range []bool{false, true} {
				check.Each(t, named(bad, speed, snap), func(t *testing.T) {
					knobs := three(speed, 60, snap, 0.25, quality{bounce: 1}, quality{bounce: 1, bad: bad})
					stock, own := scoreOf(t, stocks, knobs, 60), scoreOf(t, ours, knobs, 60)
					check.That(t, float64(stock.wrong) > 55*bad && stock.rightBack == 100 && stock.wrongBack == 0, "stock: %+v", stock)
					enough, most := 95.0, 3.0
					if bad == 0.8 {
						enough -= 1.7 * speed
						most += speed / 4
					}
					check.That(t, float64(max(own.wrong, own.wrongBack)) <= most && float64(min(own.right, own.rightBack)) >= enough, "ours: %+v", own)
				})
			}
		}
	}
}

func TestAContactThatMissesWholeClicks(t *testing.T) {
	// Those are lost, but none goes the wrong way.
	t.Parallel()
	knobs := three(15, 100, true, 0.25, quality{bounce: 1}, quality{bounce: 1, spots: 0.4})
	stock, own := scoreOf(t, stocks, knobs, 100), scoreOf(t, ours, knobs, 100)
	check.That(t, stock.wrong > 25, "stock: %+v", stock)
	check.That(t, own.wrong == 0 && own.wrongBack == 0 && min(own.right, own.rightBack) > 45, "ours: %+v", own)
}

func TestABadDirectionContactTurnedBackFast(t *testing.T) {
	// The next click has begun before stock has counted this one.
	t.Parallel()
	for _, b := range []quality{{bounce: 1, bad: 0.5}, {bounce: 1, spots: 0.5}} {
		own := scoreOf(t, ours, three(40, 120, true, 0.25, quality{bounce: 1}, b), 120)
		check.That(t, own.wrongBack <= 1, "%+v", own)
	}
}

func TestADeadDirectionContact(t *testing.T) {
	// Nothing is better than always down.
	t.Parallel()
	knobs := three(15, 30, true, 0.25, quality{}, quality{bad: 1})
	check.Equal(t, scoreOf(t, stocks, knobs, 30), score{0, 100, 100, 0})
	check.Equal(t, scoreOf(t, ours, knobs, 30), score{})
}

func TestTheOtherContactIsBad(t *testing.T) {
	t.Parallel()
	for _, speed := range []float64{5, 15} {
		check.Each(t, speed, func(t *testing.T) {
			knobs := three(speed, 60, true, 0.25, quality{bounce: 1, bad: 0.2}, quality{bounce: 1})
			stock, own := scoreOf(t, stocks, knobs, 60), scoreOf(t, ours, knobs, 60)
			check.That(t, stock.wrong+stock.wrongBack > 15, "stock: %+v", stock)
			check.That(t, max(own.wrong, own.wrongBack) <= 5 && min(own.right, own.rightBack) > 75, "ours: %+v", own)
		})
	}
}
