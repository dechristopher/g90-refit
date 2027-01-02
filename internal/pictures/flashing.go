package pictures

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dechristopher/g90-refit/internal/browser"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// Films of our own pages.

// bannerFilm is the head of the README, and the three radios in it are on.
func bannerFilm(ctx context.Context, root string) ([]byte, error) {
	const pace = 2 * 72 // one letter
	films := make([]*Film, len(inBanner))
	if err := check.Outside(func(t testing.TB) {
		for n, p := range inBanner[:len(inBanner)-1] {
			films[n] = Move(t, p.name)
		}
		films[len(films)-1] = answering(t, false)
	}); err != nil {
		return nil, err
	}
	address, stop := browser.Serve(root, onBanner)
	defer stop()
	tab, end := chromedp.NewContext(ctx)
	defer end()
	if err := chromedp.Do(tab, chromedp.EmulateViewport(bannerWide, bannerHigh, chromedp.EmulateScale(2)), browser.OnEveryPage(still), chromedp.Navigate(address+"picture.html"),
		chromedp.Evaluate[chromedp.Void]("document.fonts.ready", chromedp.EvalAwaitPromise), chromedp.Sleep(900*time.Millisecond)); err != nil {
		return nil, err
	}
	c := &camera{page: tab}
	for at := 0; at < ofContact; at += pace {
		for n, p := range inBanner {
			now := at
			if films[n].ms() <= ofContact/2 { // it is there twice
				now %= ofContact / 2
			}
			zoom := 2 * p.width / emu.WIDTH // whole pixels of the picture for each of the radio's
			data, err := PNG(framed(toImage(films[n].at(now)), zoom, (2*p.width-zoom*emu.WIDTH)/2))
			if err != nil {
				return nil, err
			}
			c.do("const p = document.querySelectorAll('body > img')[%d]; p.src = 'data:image/png;base64,%s'; await p.decode()", n, base64.StdEncoding.EncodeToString(data))
		}
		c.look(1, pace)
	}
	if c.err != nil {
		return nil, c.err
	}
	return animate(ctx, c.frames, 1)
}

// at is what one sees after so many ms.
func (f *Film) at(ms int) *emu.Picture {
	for _, s := range f.steps {
		if ms -= s.ms; ms < 0 {
			return s.picture
		}
	}
	return f.steps[len(f.steps)-1].picture
}

// A film of the flasher page: somebody flashes both units. The radio is that of its tests, web/tests/radio.mjs, and everything takes as long as it does
// there. The film is shorter: it only looks now and then.

// slowly is a page that only moves when the camera says so. The time of the radio is also that of the page, and it stands still at stopAt.
const slowly = calm + `
window.radio = null, window.stopAt = 0;
performance.now = () => window.radio?.now() ?? 0;
class Cable {
  getInfo() { return { usbVendorId: 0x0403, usbProductId: 0x6001 }; }
  async open() {
    this.readable = new ReadableStream({ start: c => { this.timer = setInterval(async () => {
      const { radio } = window, came = [];
      if (!radio) return;
      for (const until = Math.min(stopAt, radio.now() + 60); radio.now() < until;) came.push(...await radio.read(until - radio.now()));
      if (came.length) c.enqueue(Uint8Array.from(came));
    }, 2); }, cancel: () => clearInterval(this.timer) });
    this.writable = new WritableStream({ async write(bytes) { await window.radio?.write(bytes); } });
  }
  async close() {}
}
{ const cable = new Cable(), asked = [];
  Object.defineProperty(navigator, 'serial', { value: { requestPort: async () => (asked[0] = cable), getPorts: async () => asked } }); }
window.onceTrue = is => new Promise((ok, no) => { let n = 0; const at = setInterval(() => {
  if (is()) clearInterval(at), setTimeout(ok, 40);
  else if (++n > 1000) clearInterval(at), no(new Error('waits in vain: ' + is + ' at ' + window.radio?.now() + ' ' + document.querySelector('#title').textContent + ' / ' + document.querySelector('#panel').textContent));
}, 5); });`

// camera looks at a page.
type camera struct {
	page   context.Context
	frames []frame
	ms     int
	err    error // the first. Nothing happens after it
}

func (c *camera) do(script string, more ...any) {
	if c.err == nil {
		_, c.err = chromedp.Run(c.page, chromedp.Evaluate[any](fmt.Sprintf("(async () => { "+script+"; return 0; })()", more...), chromedp.EvalAwaitPromise))
	}
}

// when waits until this is true.
func (c *camera) when(is string) { c.do("await onceTrue(() => %s)", is) }

// look takes so many pictures, each for so many ms. What blinks on the page is where it would be by then.
func (c *camera) look(times, ms int) {
	for range times {
		c.do(`document.getAnimations().forEach(a => { a.pause(); const { iterations, endTime } = a.effect.getComputedTiming(); a.currentTime = iterations === Infinity ? %d : endTime; });
			await new Promise(requestAnimationFrame)`, c.ms)
		if c.err != nil {
			return
		}
		var data []byte
		var p image.Image
		if data, c.err = chromedp.Run(c.page, chromedp.CaptureScreenshot()); c.err != nil {
			return
		}
		if p, c.err = png.Decode(bytes.NewReader(data)); c.err != nil {
			return
		}
		out := image.NewNRGBA(p.Bounds())
		draw.Draw(out, out.Bounds(), p, image.Point{}, draw.Src)
		c.frames = append(c.frames, frame{out, ms})
		c.ms += ms
	}
}

// flashingFilm is the whole way through the page.
func flashingFilm(ctx context.Context, root string) ([]byte, error) {
	files, release, err := thisVersion(root)
	if err != nil {
		return nil, err
	}
	address, stop := browser.Serve(root, map[string]string{"web/firmware/refit.json": string(release)})
	defer stop()
	tab, end := chromedp.NewContext(ctx)
	defer end()
	tab, cancel := context.WithTimeout(tab, 90*time.Second)
	defer cancel()
	if err := chromedp.Do(tab, chromedp.EmulateViewport(1240, 900, chromedp.EmulateScale(1.25)), browser.OnEveryPage(slowly), chromedp.Navigate(address+"web/"),
		chromedp.Evaluate[chromedp.Void]("document.fonts.ready", chromedp.EvalAwaitPromise), chromedp.Sleep(900*time.Millisecond)); err != nil {
		return nil, err
	}
	c := &camera{page: tab}
	c.look(1, 1500)
	c.do("window.dropped = new DataTransfer()")
	for _, unit := range []firmware.Unit{firmware.Main, firmware.Head} {
		c.do("dropped.items.add(new File([Uint8Array.from(atob('%s'), c => c.charCodeAt(0))], '%s'))", base64.StdEncoding.EncodeToString(files[unit].Data), files[unit].Name)
	}
	c.do("const input = document.querySelector('#choose'); input.files = dropped.files; input.dispatchEvent(new Event('change'))")
	c.when("document.querySelectorAll('.slot.here').length === 2")
	c.look(1, 1700)
	c.do("document.querySelector('#go').click()")
	for _, unit := range []firmware.Unit{firmware.Main, firmware.Head} {
		c.when(fmt.Sprintf("document.querySelector('#title').textContent === 'Flash the %s unit'", unit))
		c.look(1, 1700)
		c.do(`const { Radio } = await import('/web/tests/radio.mjs'); stopAt = 0, window.radio = new Radio('%s'); document.querySelector('#start').click()`, unit)
		c.when("document.querySelector('#todo')")
		c.look(7, 200) // the page points at what to press
		c.do("radio.switchOn(100, { held: true }); window.past = () => document.querySelector('#lcd').getAttribute('aria-valuetext') ?? ''")
		for n := 0; c.err == nil && n < 60; n++ {
			c.do("stopAt = radio.now() + (past().startsWith('Writing') ? 1100 : 300); await onceTrue(() => radio.now() >= stopAt || document.querySelector('#stage').classList.contains('busy') === false)")
			over, err := chromedp.Run(tab, chromedp.Evaluate[bool](fmt.Sprintf("document.querySelector('#title').textContent !== 'Flash the %s unit'", unit)))
			if err != nil {
				return nil, err
			}
			if over {
				break
			}
			c.look(1, 120)
		}
	}
	c.when("document.querySelector('#title').textContent.startsWith('That')")
	c.look(1, 3000)
	if c.err != nil {
		return nil, c.err
	}
	return animate(ctx, c.frames, .85)
}
