package page

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/docs"
	"github.com/dechristopher/g90-refit/internal/pictures"
)

// What is below the flasher, the guide, and all of it in windows of any size.

// phone is a browser that cannot use a cable, in a phone.
const phone = "delete Navigator.prototype.serial;"

func inPhone(wide, high int) chromedp.Action[chromedp.Void] {
	return chromedp.EmulateViewport(int64(wide), int64(high), chromedp.EmulateScale(3), chromedp.EmulateMobile, chromedp.EmulateTouch)
}

func inWindow(wide, high int) chromedp.Action[chromedp.Void] {
	return chromedp.EmulateViewport(int64(wide), int64(high))
}

// to scrolls to a part of the page.
func (p tab) to(which string) {
	p.t.Helper()
	ask[any](p, "document.querySelector("+quoted(which)+").scrollIntoView({ block: 'start', behavior: 'instant' }), 0")
}

// through goes down the whole page, so that all of it has been in sight.
func (p tab) through() {
	p.t.Helper()
	ask[any](p, "import(new URL('js/show.js', location)).then(() => 0)")
	for y, tall := 0.0, 1.0; y < tall; {
		at := ask[[2]float64](p, fmt.Sprintf(`(async () => {
			scrollTo({ top: %f, behavior: 'instant' });
			await new Promise(ok => setTimeout(ok, 60));
			for (let n = 0; n < 5; n++) await new Promise(requestAnimationFrame); // on a busy computer 60 ms can be over before the page has seen where it is
			return [innerHeight * .7, document.documentElement.scrollHeight];
		})()`, y))
		y, tall = y+at[0], at[1]
	}
}

func measured(t testing.TB) (m pictures.Measured) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(web(), "measured.json"))
	check.That(t, err == nil && json.Unmarshal(text, &m) == nil, "it cannot be read: %v", err)
	return m
}

func TestStockAndRefitInOnePicture(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, 1000)
	p.to("#compare")
	p.wait("document.querySelector('#is')?.naturalWidth === 160 && document.querySelector('#was').naturalWidth === 160")
	const at = "parseFloat(document.querySelector('.slide').style.getPropertyValue('--at'))"
	p.wait(at + " > 55") // it moves by itself once, so that one sees that it can
	r := ask[[4]float64](p, "(() => { const r = document.querySelector('.pair').getBoundingClientRect(); return [r.x, r.y, r.width, r.height]; })()")
	p.do(chromedp.MouseClickXY(r[0]+r[2]/4, r[1]+r[3]/2))
	check.Near(t, ask[float64](p, at), 25, 0.5)
	pause(150)
	check.Near(t, ask[float64](p, at), 25, 0.5, "it moves on")
	ask[any](p, "document.querySelector('#edge').focus(), 0")
	p.do(chromedp.KeyEvent(kb.ArrowRight))
	p.wait(at + " === 26")
	p.shoot("compare")
	p.click(".choices button:nth-child(3)")
	p.wait("document.querySelector('#is').src.endsWith('contrast.webp')")
	p.is(".slide .right", "High")
	p.do(chromedp.KeyEvent(kb.ArrowDown))
	p.wait("document.querySelector('.choices [aria-checked=true] b').textContent === 'In the sun'")
	check.Equal(t, ask[string](p, "document.querySelector('#is').alt"), "In the sun: Daylight")
}

func TestTheFirstDits(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, 1000)
	ask[any](p, `(() => { // on a busy computer it is over before one can look, so this writes down how far each line was
		window.lines = { stock: [], refit: [] };
		new MutationObserver(all => { for (const { target } of all) window.lines[target.parentNode.id?.slice(5)]?.push(+target.getAttribute('width')); })
			.observe(document.querySelector('#dits .plot'), { subtree: true, attributes: true, attributeFilter: ['width'] });
	})(), 0`)
	began := func(kind string, times int) {
		t.Helper()
		p.wait(fmt.Sprintf("window.lines.%s.filter(at => at === 0).length >= %d", kind, times))
	}
	p.to("#dits")
	p.wait("document.querySelectorAll('#dits .peaks text').length === 16")
	peaks := ask[[]string](p, "[...document.querySelectorAll('#dits .peaks text')].map(t => t.textContent)")
	check.Equal(t, peaks[:3], []string{"1.7", "6.2", "11.6"})
	check.Equal(t, peaks[8], "19.0")
	began("stock", 1)
	// The first frame may come late.
	ask[any](p, `(real => document.querySelector('[data-play=stock]').addEventListener('click', () => {
		window.requestAnimationFrame = draw => { window.requestAnimationFrame = real; return setTimeout(() => real(draw), 1200); };
	}, { capture: true, once: true }))(window.requestAnimationFrame), 0`)
	p.click("[data-play=stock]")
	began("stock", 2)
	p.shoot("dits")
	p.wait("window.lines.stock.at(-1) > 900 && window.lines.refit.at(-1) > 900")
	last := ask[[]float64](p, "window.lines.stock.slice(window.lines.stock.lastIndexOf(0))")
	check.That(t, slices.IsSorted(last), "the first drawing goes on beside the new one: %.0f", last)

	// A computer without sound still shows it.
	ask[any](p, "AudioContext.prototype.resume = () => new Promise(() => {}), 0")
	p.click("[data-play=refit]")
	began("refit", 2)
	p.wait("window.lines.refit.at(-1) > 900")
}

func TestTheSpectrumOfAVoice(t *testing.T) {
	t.Parallel()
	p, m := open(t, usualWide, 1000), measured(t)
	watts := func(v float64) string { return fmt.Sprintf("%g\u00a0W", v) }
	check.Equal(t, []string{p.text("#peak-was"), p.text("#peak-is")}, []string{watts(m.Voice["5"].Stock.Peaks), watts(m.Voice["5"].Refit.Peaks)}, "what index.html has")
	p.to("#signal")
	p.wait("!!document.querySelector('#spectrum .refit .edge')?.getAttribute('d')")
	p.click("[data-watts='20']")
	p.is("#peak-was", watts(m.Voice["20"].Stock.Peaks))
	p.do(chromedp.KeyEvent(kb.ArrowLeft))
	p.is("#peak-was", watts(m.Voice["5"].Stock.Peaks))
	pause(500)
	ask[any](p, "document.querySelector('#spectrum svg').focus(), 0")
	for range 10 {
		p.do(chromedp.KeyEvent(kb.ArrowRight))
	}
	p.has("#spread-says", "+5.0 kHz")
	near := func(v float64) string { return fmt.Sprintf("−%.0f dB", -v) }
	p.has("#spread-says", near(m.Voice["5"].Stock.DB[150]))
	p.has("#spread-says", near(m.Voice["5"].Refit.DB[150]))
	p.shoot("spectrum")
}

func TestTheCardsForRepeatersAndMessages(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, 1000)
	p.to("#repeaters")
	p.wait("document.querySelectorAll('.drawn .plot.go > svg').length === 2")
	pause(1500)
	p.shoot("drawn")
	links := ask[[]string](p, "[...document.querySelectorAll('.drawn a')].map(a => a.getAttribute('href'))")
	check.Equal(t, len(links), 2)
	for _, link := range links {
		page, chapter, _ := strings.Cut(link, "#")
		text, err := os.ReadFile(filepath.Join(web(), page))
		check.That(t, err == nil && strings.Contains(string(text), `id="`+chapter+`"`), "%s leads nowhere", link)
	}
}

// It is far down, and one can go there at once.
func TestTheMapSaysWhatEachPlaceIs(t *testing.T) {
	t.Parallel()
	var units []docs.ChangedInUnit
	text, err := os.ReadFile(filepath.Join(web(), "changed.json"))
	check.That(t, err == nil && json.Unmarshal(text, &units) == nil, "it cannot be read: %v", err)
	places := 0
	for _, unit := range units {
		places += len(unit.Sites)
	}
	p := open(t, usualWide, 1000)
	p.has("#inside", "Each gold point")
	check.That(t, ask[bool](p, fmt.Sprintf("document.querySelector('#map').getAttribute('aria-label').includes('the %d places')", places)), "there are %d places", places)
	p.to("#inside")
	p.wait("document.querySelector('#map canvas')?.height > 200") // 150 at first
	r := ask[[4]float64](p, "(() => { const r = document.querySelector('#map canvas').getBoundingClientRect(); return [r.x, r.y, r.width, r.height]; })()")
	const per = 960
	first := (units[0].Size + per - 1) / per
	rows := first + (units[1].Size+per-1)/per
	at := units[1].Sites[len(units[1].Sites)-1] // the last one
	x, y := float64(at[0]%per)+float64(at[1])/2, float64(first+at[0]/per)+0.5
	p.do(chromedp.MouseEvent("mouseMoved", r[0]+x/per*r[2], r[1]+y/float64(rows)*r[3]))
	p.has("#map-says", units[1].Patches[at[2]][0]+", ")
	p.shoot("map")
}

func TestTheFixesAndTheWayThroughThePage(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, 1000)
	check.That(t, !ask[bool](p, "document.querySelector('#bar').classList.contains('on')"), "the bar is there though the flasher is in sight")
	p.to("#fixes")
	p.wait("document.querySelectorAll('.fixes .plot.go > svg').length === 6")
	p.wait("document.querySelector('#bar').classList.contains('on') && document.querySelector('#bar .here')?.hash === '#fixes'")
	pause(1500)
	p.shoot("fixes")
	p.click("#bar .cta")
	p.wait("scrollY === 0 && !document.querySelector('#bar').classList.contains('on')")
	for _, part := range ask[[]string](p, "[...document.querySelectorAll('#bar div a')].map(a => a.hash)") {
		check.Equal(t, p.count(part), 1, "%s", part)
	}
}

// Somebody who marks the page gets its text, and not what is printed on the radio or on a chart.
func TestTheDrawingsAreNoText(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, 1000)
	p.through()
	p.wait("document.querySelectorAll('.fixes .plot.go > svg').length === 6")
	const marked = "(() => { getSelection().selectAllChildren(document.body); const s = getSelection().toString(); getSelection().removeAllRanges(); return s; })()"
	text := ask[string](p, marked)
	check.That(t, strings.Contains(text, "Get the stock firmware") && strings.Contains(text, "The SWR meter is right"), "the text of the page cannot be marked: %q", text)
	for _, printed := range []string{"HF TRANSCEIVER", "TUNE", "SDR", "After an update"} {
		check.That(t, !strings.Contains(text, printed), "%q can be marked", printed)
	}
	left := ask[[]string](p, "[...document.querySelectorAll('svg text')].filter(e => getComputedStyle(e).userSelect !== 'none').map(e => e.textContent)")
	check.Equal(t, len(left), 0, "%q", left)
}

func TestAPhoneSendsTheLinkToAComputer(t *testing.T) {
	t.Parallel()
	p := visit(t, "", phone, inPhone(390, 844))
	p.ready()
	p.is("#todo", "Continue on a computer")
	check.Equal(t, p.count("#send"), 1)
	check.Equal(t, p.count("#pick"), 0)
	p.shoot("phone-first")
	p.click("#here")
	p.wait("!!document.querySelector('#pick')")
	p.has("#panel", "Save both files")
}

func TestNothingMovesWhileItLoads(t *testing.T) {
	t.Parallel()
	const watched = `window.moved = 0, window.who = []; new PerformanceObserver(list => { for (const e of list.getEntries()) {
		moved += e.value;
		for (const s of e.sources) who.push(` + "`${Math.round(e.startTime)} ms: ${s.node?.id || s.node?.className || s.node?.nodeName} from ${s.previousRect.y} to ${s.currentRect.y}`" + `);
	} }).observe({ type: 'layout-shift', buffered: true });`
	for name, how := range map[string]struct {
		script string
		window chromedp.Action[chromedp.Void]
	}{"phone": {phone, inPhone(390, 844)}, "tablet": {phone, inPhone(820, 1180)}, "small laptop": {port, inWindow(1024, 768)}, "laptop": {port, inWindow(1366, 700)}, "large": {port, inWindow(1920, 1080)}} {
		check.Each(t, name, func(t *testing.T) {
			p := visit(t, "", watched+how.script, how.window)
			p.ready()
			pause(300)
			moved := ask[float64](p, "moved")
			check.That(t, moved < 0.02, "%.3f: %q", moved, ask[[]string](p, "who")) // up to 0.1 is good, they say
		})
	}
}

// What is further down comes when somebody goes there. (The browser itself is a bit earlier with one picture.) The release itself is large, but nothing waits for it.
func TestTheFirstStepIsLight(t *testing.T) {
	t.Parallel()
	p := open(t, 1366, 700)
	pause(300)
	const all = "[...performance.getEntriesByType('navigation'), ...performance.getEntriesByType('resource')].filter(r => !r.name.endsWith('/refit.json'))"
	check.That(t, ask[int](p, all+".reduce((sum, r) => sum + r.encodedBodySize, 0)") < 218_000, "%d bytes", ask[int](p, all+".reduce((sum, r) => sum + r.encodedBodySize, 0)"))
	names := ask[[]string](p, all+".map(r => r.name.split('/').pop())")
	for _, name := range names {
		check.That(t, (filepath.Ext(name) != ".webp" || name == "cw-focus.webp") && name != "measured.json" && name != "changed.json" && name != "messages.js", "%s is there already", name)
	}
	p.through()
	p.wait("performance.getEntriesByType('resource').some(r => r.name.endsWith('/changed.json'))")
}

func TestItFitsEveryWindow(t *testing.T) {
	t.Parallel()
	for _, wide := range []int{320, 360, 600, 768, 861, 1024, 1366, 2560} {
		check.Each(t, wide, func(t *testing.T) {
			for _, path := range []string{"", "guide.html", "install.html"} {
				p := visit(t, path, port, inWindow(wide, 800))
				if path == "" {
					p.ready()
					p.through()
					p.wait("!!document.querySelector('#map canvas') && document.querySelectorAll('.fixes .plot.go').length === 6")
				}
				check.That(t, ask[int](p, "document.documentElement.scrollWidth") <= wide, "%s is wider than the window", path)
				cut := ask[[]string](p, "[...document.querySelectorAll('h1, h2, h3, button, a, .card p')].filter(e => e.offsetParent && e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).display !== 'inline').map(e => e.textContent.trim().slice(0, 40))")
				check.Equal(t, len(cut), 0, "%s: too wide: %q", path, cut)
			}
		})
	}
}

// On a phone that lies on its side, a picture of the screen still has to fit.
func TestTheScreensFitAPhoneOnItsSide(t *testing.T) {
	t.Parallel()
	for _, window := range [][2]int{{568, 320}, {667, 375}, {844, 390}, {932, 430}} {
		check.Each(t, window, func(t *testing.T) {
			p := visit(t, "", phone, inPhone(window[0], window[1]))
			p.wait("!document.querySelector('#refit').hidden")
			for _, which := range []string{"#film .glass", ".slide .glass", ".focus .glass"} {
				tall := ask[float64](p, "document.querySelector("+quoted(which)+").offsetHeight")
				check.That(t, tall > 120 && tall < float64(window[1]-40), "%s is %.0f high", which, tall)
			}
		})
	}
}

// The list of the chapters says where one is, and on a phone it is a bar at the top that opens and closes.
func TestTheChaptersOfTheGuide(t *testing.T) {
	t.Parallel()
	const here = "document.querySelector('.chapters [aria-current]')?.textContent"
	check.Each(t, "beside the text", func(t *testing.T) {
		p := visit(t, "guide.html", port, inWindow(usualWide, 900))
		check.Equal(t, p.count(".chapters [aria-current]"), 0)
		for _, part := range [][2]string{{"cw-focus", "CW Focus"}, {"transmit", "Transmit"}, {"the-menu", "The menu"}} { // also upwards, and the parts of the settings
			p.click(".chapters [href='#" + part[0] + "']")
			p.wait(here + " === " + quoted(part[1]))
		}
		check.That(t, ask[bool](p, "document.querySelector('.chapters details').open"), "the list is closed")
	})
	for name, size := range map[string][2]int{"on a phone": {390, 844}, "on a tablet": {820, 1180}} {
		check.Each(t, name, func(t *testing.T) {
			p := visit(t, "guide.html", phone, inPhone(size[0], size[1]))
			const open = "document.querySelector('.chapters details').open"
			check.That(t, !ask[bool](p, open), "the list covers the text")
			check.Equal(t, ask[float64](p, "document.querySelector('.chapters').getBoundingClientRect().width - document.documentElement.clientWidth"), 0) // no gap beside it
			const text = "(r => [r.left, document.documentElement.clientWidth - r.right])(document.querySelector('article p').getBoundingClientRect())"
			sides := ask[[]float64](p, text)
			check.That(t, sides[0] >= 20 && sides[1] >= 20 && sides[0] == sides[1], "the text has %v px at its sides", sides)
			p.click(".chapters summary")
			p.wait(open)
			p.shoot("chapters")
			p.click(".chapters [href='#messages']")
			p.wait("!" + open + " && document.querySelector('.chapters summary span').textContent === 'Messages'")
			p.wait("Math.abs(document.querySelector('.chapters').getBoundingClientRect().top) < 1")
			p.wait("document.querySelector('#messages').getBoundingClientRect().top >= document.querySelector('.chapters').getBoundingClientRect().bottom") // the bar does not hide the title
		})
	}
}

func TestTheGuideOnTheSite(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"guide.html", "install.html"} {
		check.Each(t, path, func(t *testing.T) {
			p := visit(t, path, port, inWindow(usualWide, 900))
			check.Equal(t, p.count("h1"), 1)
			check.That(t, p.count(".chapters a") >= p.count("article h2"), "a chapter is missing")
			p.through()
			p.wait("[...document.querySelectorAll('img')].every(i => i.complete && i.naturalWidth > 0)")
			p.shoot("text")
		})
	}
}
