package page

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"slices"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
)

// What the page says to the radio, and what the firmware makes of it: both as they are, with nothing simulated between them but the cable.

// cable is a port for the page whose time only goes on when the test says so. step takes what the radio has sent, and returns what goes to it.
const cable = `(async () => {
	const { Messages } = await import('/js/messages.js');
	let time = 0, came = [], sent = [], wake = [];
	const port = {
		now: () => time, again: async () => {}, write: async bytes => { sent.push(...bytes); },
		async read(ms) {
			for (const end = time + ms; !came.length && time < end;) await new Promise(ok => wake.push(ok));
			return Uint8Array.from(came.splice(0));
		},
	};
	window.step = async (bytes, ms) => {
		came.push(...Uint8Array.from(atob(bytes), c => c.charCodeAt(0))), time += ms;
		for (let n = 0; n < 5; n++) wake.splice(0).forEach(ok => ok()), await new Promise(ok => setTimeout(ok));
		return btoa(String.fromCharCode(...sent.splice(0)));
	};
	window.radio = new Messages(port, { state() {}, text(text) { window.text = (window.text ?? '') + text; }, progress(...so) { window.far = so; } });
	return 0;
})()`

func TestThePageAndTheFirmware(t *testing.T) {
	t.Parallel()
	c := NewComm(NewBoothWith(t, RadioView{}))
	first := c.Read(Sectors, SectorSize)
	c.Write(Sectors+2*SectorSize, first)
	before := c.Read(Sectors, 4*SectorSize)
	p := open(t, usualWide, usualHigh)
	ask[int](p, cable)
	passes := 0
	run := func(what string) {
		t.Helper()
		ask[any](p, fmt.Sprintf("(async () => { window.over = ''; try { %s; window.over = 'yes'; } catch (error) { window.over = error.message; } })(), 0", what))
		for n := 0; ; n++ {
			heard := base64.StdEncoding.EncodeToString(c.Heard)
			c.Heard = nil
			out, err := base64.StdEncoding.DecodeString(ask[string](p, fmt.Sprintf("step('%s', 10)", heard)))
			check.That(t, err == nil, "%v", err)
			if over := ask[string](p, "window.over"); over != "" {
				check.Equal(t, over, "yes", what)
				return
			}
			check.That(t, n < 1500, "it does not come to an end: %s", what)
			c.Line = append(c.Line, out...)
			if c.Passes(1); passes%100 == 50 {
				c.Printed = nil
				c.Print("\rG90 V2.2 Running,   0 day(s), 00:01:02\r\n")
				c.Heard = append(c.Heard, c.Printed...)
			}
			passes++
		}
	}
	run("window.about = await radio.meet()")
	check.Equal(t, ask[string](p, "about.messages.map(m => m ? 1 : 0).join('')"), "1010")
	check.Equal(t, ask[string](p, "about.chip"), "34127856bc9af0de11112222", "the number of the chip")
	run("window.saved = await radio.save(about)")
	check.Equal(t, ask[bool](p, "far[0] === far[1] && far[1] > 15000"), true)

	c.Write(Sectors, slices.Repeat([]byte{0xFF}, 4*SectorSize)) // as the bootloader leaves it
	run("window.count = await radio.restore(await radio.look(), saved)")
	check.Equal(t, ask[string](p, "count.join()"), "0,2")
	check.That(t, bytes.Equal(c.Read(Sectors, 4*SectorSize), before), "the messages are not what they were")
	check.Equal(t, c.Resets, 0)

	c.Heard = nil
	c.Booth.Until(20, func() bool { return true })
	run("window.again = await radio.restart()")
	check.Equal(t, ask[bool](p, "again"), true)
	c.Booth.Until(20, func() bool { return c.Resets == 1 })
}
