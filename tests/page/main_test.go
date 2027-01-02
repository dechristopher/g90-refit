// Package page tests the page of the flasher in a real browser, with a simulated radio behind its serial port.
package page

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/dechristopher/g90-refit/internal/browser"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

var folder = flag.String("pictures", "", "a `folder` for pictures of the page, to look at")

const faster = 15 // than a radio

// port is what the page finds instead of a real one. window.radio is the radio behind it: web/tests/radio.mjs. window.stall: so many blocks from now on, the
// cable takes half of one, and then the browser waits for it for good, until the port is closed and opened again. As the real one did.
var port = fmt.Sprintf(`
window.radio = null;
class MockPort {
  getInfo() { return { usbVendorId: 0x0403, usbProductId: 0x6001 }; }
  async open() {
    this.readable = new ReadableStream({ start: c => { this.timer = setInterval(async () => {
      const { radio } = window, came = [];
      if (!radio) return;
      for (const until = radio.now() + 5 * %d; radio.now() < until;) came.push(...await radio.read(until - radio.now()));
      if (came.length) c.enqueue(Uint8Array.from(came));
    }, 5); }, cancel: () => clearInterval(this.timer) });
    window.opened = (window.opened ?? 0) + 1;
    this.writable = new WritableStream({ async write(bytes) {
      if (bytes.length > 99 && window.stall && !--window.stall) await window.radio.write(bytes.slice(0, 500)), await new Promise(() => {});
      await window.radio?.write(bytes);
      if (bytes.length > 99) await new Promise(ok => setTimeout(ok, 15));
    } });
  }
  async close() { if (this.readable.locked || this.writable.locked) throw new TypeError('The port is in use.'); }
}
const ports = [];
Object.defineProperty(navigator, 'serial', { value: { async requestPort() { ports.push(new MockPort()); return ports[0]; }, async getPorts() { return ports; } } });
`, faster)

// started is one browser for all tests. Each has a tab with a memory of its own.
var started = sync.OnceValues(func() (context.Context, error) {
	ctx, end, err := browser.Start()
	stop = end
	return ctx, err
})
var stop = func() {}

func TestMain(m *testing.M) {
	code := m.Run()
	stop()
	os.Exit(code)
}

func web() string { return filepath.Join(emu.Project().Root, "web") }

// files are what these sources make for each unit, as a release has them.
var (
	files = map[firmware.Unit]firmware.NamedFile{}
	once  sync.Once
)

func release(t testing.TB) string {
	t.Helper()
	check.NeedsStock(t)
	p := emu.Project()
	once.Do(func() {
		for unit, patches := range map[firmware.Unit][]string{firmware.Head: emu.HeadPatches(), firmware.Main: emu.MainPatches()} {
			xgf, err := p.Encrypt(emu.Build(t, patches...).Image)
			check.That(t, err == nil, "%v", err)
			files[unit] = firmware.NamedFile{Name: fmt.Sprintf("G90_%s.xgf", unit), Data: xgf}
		}
	})
	text, err := p.Pack(files, "test")
	check.That(t, err == nil, "%v", err)
	return string(text)
}

// today is what the page makes of the file of a unit: it has the day in it.
func today(t testing.TB, unit firmware.Unit) []byte {
	t.Helper()
	var r firmware.Release
	err := json.Unmarshal([]byte(release(t)), &r)
	check.That(t, err == nil, "%v", err)
	dated := r.Flashed.On(files[unit].Data, time.Now())
	check.That(t, string(dated) != string(files[unit].Data), "there is no day in it")
	return dated
}

// stock is the path of a file of Xiegu's.
func stock(unit, version string) string {
	return filepath.Join(emu.Project().Root, "firmware", "stock", fmt.Sprintf("G90_%sUnit_Fw_V%s.xgf", unit, version))
}

func there(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

type tab struct {
	t   testing.TB
	ctx context.Context
}

// open opens the page in a window of this size, and waits until it has read the release. The test fails if the page reports an error, or if it asks
// for anything at another address.
func open(t testing.TB, wide, high int) tab {
	t.Helper()
	p := visit(t, "", port, chromedp.EmulateViewport(int64(wide), int64(high), chromedp.EmulateScale(2)))
	p.ready()
	return p
}

// visit is for any page of the site, in any window. script: what is there before the page.
func visit(t testing.TB, path, script string, window chromedp.Action[chromedp.Void]) tab {
	t.Helper()
	check.NeedsStock(t)
	all, err := started()
	if errors.Is(err, browser.ErrNone) {
		t.Skip(err)
	}
	check.That(t, err == nil, "%v", err)
	address, close := browser.Serve(web(), map[string]string{"firmware/refit.json": release(t)})
	var lock sync.Mutex
	var wrong []string
	ctx, end := chromedp.NewContext(all, chromedp.WithNewBrowserContext(), chromedp.WithListener(func(ev any) {
		said := ""
		switch ev := ev.(type) {
		case *runtime.EventExceptionThrown:
			if said = ev.ExceptionDetails.Text; ev.ExceptionDetails.Exception != nil {
				said += " " + ev.ExceptionDetails.Exception.Description
			}
		case *runtime.EventConsoleAPICalled:
			if ev.Type == runtime.ConsoleAPICalledTypeError {
				said = fmt.Sprintf("%s", ev.Args[0].Value)
			}
		case *network.EventRequestWillBeSent:
			if at := ev.Request.URL; !strings.HasPrefix(at, address) && !strings.HasPrefix(at, "data:") && !strings.HasPrefix(at, "blob:") {
				said = "it asks for " + at
			}
		case *log.EventEntryAdded:
			if ev.Entry.Level == log.EntryLevelError {
				said = ev.Entry.Text + " " + ev.Entry.URL
			}
		}
		if said != "" {
			lock.Lock()
			wrong = append(wrong, said)
			lock.Unlock()
		}
	}))
	p := tab{t, ctx}
	t.Cleanup(func() {
		end()
		close()
		lock.Lock()
		defer lock.Unlock()
		if len(wrong) > 0 {
			t.Errorf("the page reports: %s", strings.Join(wrong, "\n"))
		}
	})
	check.That(t, chromedp.Do(ctx, browser.OnEveryPage(script), focused) == nil, "no tab") // it lives as long as the context of its first step
	p.do(window, chromedp.Navigate(address+path))
	return p
}

// focused lets the page think that somebody looks at it, though there are other tabs.
func focused(ctx context.Context, t *chromedp.Target) (none chromedp.Void, err error) {
	_, err = cdp.Call(ctx, t, emulation.SetFocusEmulationEnabled, emulation.SetFocusEmulationEnabledParams{Enabled: true})
	return none, err
}

func (p tab) ready() {
	p.t.Helper()
	p.wait(`/^Refit \d+\.\d+ for OEM 1\.81$/.test(document.querySelector('#eyebrow')?.textContent)`)
}

func (p tab) do(steps ...chromedp.Action[chromedp.Void]) {
	p.t.Helper()
	ctx, end := context.WithTimeout(p.ctx, 20*time.Second)
	defer end()
	err := chromedp.Do(ctx, steps...)
	check.That(p.t, err == nil, "%v", err)
}

func (p tab) size(wide, high int) {
	p.t.Helper()
	p.do(chromedp.EmulateViewport(int64(wide), int64(high), chromedp.EmulateScale(2)))
}

// ask is what some JavaScript answers.
func ask[T any](p tab, js string) T {
	p.t.Helper()
	ctx, end := context.WithTimeout(p.ctx, 20*time.Second)
	defer end()
	v, err := chromedp.Run(ctx, chromedp.Evaluate[T](js, chromedp.EvalAwaitPromise))
	check.That(p.t, err == nil, "%s: %v", js, err)
	return v
}

// wait waits until this is true, for a minute at most: other tests may be running, too.
func (p tab) wait(js string) {
	p.t.Helper()
	_, err := chromedp.Run(p.ctx, chromedp.Poll[any](js, chromedp.WithPollingInterval(20*time.Millisecond), chromedp.WithPollingTimeout(time.Minute)))
	if err != nil {
		draws := ask[string](p, drawing)
		p.shoot("wrong")
		check.That(p.t, false, "never true: %s (%v). The tab draws %s. The page says: %s", js, err, draws, ask[string](p, "document.querySelector('main').innerText.slice(0, 900)"))
	}
}

// drawing tells a mistake of the page from a browser that has no time for this tab: without frames, nothing on the page moves.
const drawing = `new Promise(ok => {
	const began = performance.now(), took = () => Math.round(performance.now() - began) + ' ms';
	let n = 0;
	const frame = () => { if (++n > 10) ok('ten times in ' + took()); else requestAnimationFrame(frame); };
	frame(), setTimeout(() => ok(n - 1 + ' times in ' + took()), 3000);
})`

func quoted(text string) string {
	out, _ := json.Marshal(text)
	return string(out)
}

// text is what an element says. is and has wait until it says that, or something with that in it.
func (p tab) text(which string) string {
	p.t.Helper()
	return ask[string](p, "document.querySelector("+quoted(which)+").innerText")
}
func (p tab) is(which, text string) {
	p.t.Helper()
	p.wait(fmt.Sprintf("document.querySelector(%s)?.textContent === %s", quoted(which), quoted(text)))
}
func (p tab) has(which, text string) {
	p.t.Helper()
	p.wait(fmt.Sprintf("document.querySelector(%s)?.textContent.includes(%s)", quoted(which), quoted(text)))
}
func (p tab) count(which string) int {
	p.t.Helper()
	return ask[int](p, "document.querySelectorAll("+quoted(which)+").length")
}

// click presses it as soon as it is there and stands still, and again if the page has put another one in its place between press and release.
// A browser with a lot to do may draw nothing in this tab for many seconds. Then it tries again, too.
// chromedp.Click keeps to the element that it has found first: then it waits for good.
func (p tab) click(which string) {
	p.t.Helper()
	place := fmt.Sprintf(`(async () => {
		const which = %s, e = document.querySelector(which), about = document.body.dataset;
		if (!e || e.disabled) return null;
		e.scrollIntoViewIfNeeded();
		const middle = () => { const b = e.getBoundingClientRect(); return [b.x + b.width / 2, b.y + b.height / 2]; }, before = middle();
		if (await new Promise(ok => { requestAnimationFrame(() => requestAnimationFrame(() => ok(false))), setTimeout(ok, 2000, true); })) return [];
		const [x, y] = middle();
		if (x !== before[0] || y !== before[1] || !e.contains(document.elementFromPoint(x, y))) return null;
		about.pressed = 'no';
		addEventListener('click', c => { if (c.target.closest(which)) about.pressed = 'yes'; }, { capture: true, once: true });
		return [x, y];
	})()`, quoted(which))
	for start := time.Now(); time.Since(start) < time.Minute; pause(20) {
		at := ask[[]float64](p, place)
		if at == nil {
			continue
		}
		if len(at) == 0 {
			p.t.Logf("%s: the browser has drawn nothing for 2 s", which)
			continue
		}
		p.do(chromedp.MouseClickXY(at[0], at[1]))
		if ask[bool](p, "document.body.dataset.pressed !== 'no'") {
			return
		}
	}
	p.shoot("wrong")
	check.That(p.t, false, "there is no %s to press", which)
}

// point moves the mouse there.
func (p tab) point(which string) {
	p.t.Helper()
	at := ask[[2]float64](p, "(() => { const b = document.querySelector("+quoted(which)+").getBoundingClientRect(); return [b.x + b.width / 2, b.y + b.height / 2]; })()")
	p.do(chromedp.MouseEvent("mouseMoved", at[0], at[1]))
}

func (p tab) choose(paths ...string) {
	p.t.Helper()
	p.do(chromedp.SetUploadFiles(chromedp.CSS("#choose"), paths, chromedp.NodeReady))
}

func pause(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }

// shoot makes a picture if there is a folder for them.
func (p tab) shoot(name string) {
	p.t.Helper()
	if *folder == "" {
		return
	}
	pause(300) // it may still fade in
	png, err := chromedp.Run(p.ctx, chromedp.CaptureScreenshot())
	check.That(p.t, err == nil, "%v", err)
	name = strings.ReplaceAll(p.t.Name(), "/", "-") + "-" + name + ".png"
	check.That(p.t, os.WriteFile(filepath.Join(*folder, name), png, 0o644) == nil, "cannot write %s", name)
}

// flash presses the button to flash, and then somebody does this with the radio. Its time goes on while the page is busy, so it cannot be there first.
func (p tab) flash(unit firmware.Unit, script string) {
	p.t.Helper()
	ask[any](p, `(() => {
		window.radio = null, document.body.dataset.said = '';
		window.notes ??= new MutationObserver(() => { for (const say of [...document.querySelectorAll('#todo, #now')].map(e => e.textContent).concat(document.querySelector('#lcd').getAttribute('aria-valuetext') ?? '')) document.body.dataset.said += say + '\n'; });
		notes.observe(document.querySelector('main'), { subtree: true, childList: true, characterData: true, attributeFilter: ['aria-valuetext'] });
	})()`)
	p.click("#start")
	p.radio(unit, script)
}

// said waits until the page says this while it flashes. It may be over already: some of it is only there for a moment. What wait looks at has to be in the
// page: in some browsers it does not see its variables.
func (p tab) said(text string) {
	p.t.Helper()
	p.wait("document.body.dataset.said.includes(" + quoted(text) + ")")
}

// radio is a radio behind the port from now on, and what somebody does with it.
func (p tab) radio(unit firmware.Unit, script string) {
	p.t.Helper()
	ask[any](p, fmt.Sprintf("(async () => { const { Radio } = await import('/tests/radio.mjs'); const r = new Radio(%s); %s; window.radio = r; return 0; })()", quoted(string(unit)), script))
}

// received checks that the radio has this in its memory.
func (p tab) received(xgf []byte) {
	p.t.Helper()
	sum := ask[string](p, fmt.Sprintf(`crypto.subtle.digest('SHA-256', Uint8Array.from(radio.memory.slice(0, %d))).then(d => [...new Uint8Array(d)].map(b => b.toString(16).padStart(2, '0')).join(''))`, len(xgf)))
	check.Equal(p.t, sum, firmware.Sum(xgf), "what the radio has")
}
