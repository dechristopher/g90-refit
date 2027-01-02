package page

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/firmware"
	"github.com/dechristopher/g90-refit/internal/pictures"
)

const (
	usualWide, usualHigh = 1240, 860
	cursor               = "getComputedStyle(document.querySelector('[data-key=\"%s\"]')).cursor"
	isDark               = "document.querySelector('#lcd').classList.contains('off')"
	comesUp              = "getComputedStyle(document.querySelector('#lcd')).animationName === 'expand'" // as the picture of an old television
	howFar               = "document.querySelector('#lcd').getAttribute('aria-valuetext')"
)

// What the page is made of has tests of its own, which need no browser.
func TestThePartsOfThePage(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node")
	}
	tests, _ := filepath.Glob(filepath.Join(web(), "tests", "*.test.mjs"))
	cmd := exec.Command(node, append([]string{"--test"}, tests...)...)
	cmd.Dir = web()
	said, err := cmd.CombinedOutput()
	check.That(t, err == nil, "%s", said)
	check.That(t, regexp.MustCompile(`(?m)^(#|ℹ) pass [1-9]`).Match(said), "no test has run: %s", said)
}

func TestWhatThePageBeginsWith(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	const last = "[...document.querySelectorAll('footer p')].at(-1)"
	check.Equal(t, ask[string](p, last+".textContent"), "Crafted in Fitchburg with tons of pure precision")
	check.Equal(t, ask[int](p, last+".querySelectorAll('a').length"), 0)
	p.shoot("files")
}

// The site is there before the first release. Then there is no Refit to flash, but the rest of the page works.
func TestBeforeTheFirstRelease(t *testing.T) {
	t.Parallel()
	const none = "window.fetch = (real => (what, ...more) => what === 'firmware/refit.json' ? Promise.resolve(new Response('null')) : real(what, ...more))(window.fetch);"
	p := visit(t, "", port+none, chromedp.EmulateViewport(usualWide, usualHigh, chromedp.EmulateScale(2)))
	p.is("#todo", "Refit is not out yet")
	p.is("#eyebrow", "Refit for OEM 1.81")
	check.Equal(t, p.count("#go, #save, #files-note"), 0, "it offers something to flash, or reports an error")
	p.shoot("early")
	p.click("#goal-stock")
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click("#goal-refit")
	p.is("#todo", "Refit is not out yet")
	p.click("#goal-stock")
	p.click("#go")
	p.is("#title", "Flash the main unit")

	p = visit(t, "", phone+none, inPhone(390, 844))
	p.is("#todo", "Refit is not out yet")
	check.That(t, !strings.Contains(p.text("#panel"), "flash"), "a phone cannot flash: %s", p.text("#panel"))
	p.shoot("early-phone")
}

// The buttons of the radio on the page tell what they do, and POWER is a switch.
func TestTheRadioOnThePageCanBeTouched(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	check.Equal(t, ask[string](p, fmt.Sprintf(cursor, "FUNC")), "pointer")
	p.point(`[data-key="FUNC"]`)
	const light = "getComputedStyle(document.querySelector('.lamp.func'))"
	const lit, out = light + ".fill === 'rgb(255, 159, 26)'", light + ".animationName === 'none' && " + light + ".fill === 'rgb(58, 42, 16)'"
	check.That(t, ask[bool](p, out), "FUNC has light before anybody presses it")
	for _, end := range []string{"FUNC", "PRE", "", "POWER"} { // what turns it off. "": it goes off by itself, with what the screen says about FUNC
		p.click(`[data-key="FUNC"]`)
		p.wait(lit)
		check.Equal(t, ask[string](p, light+".animationName+' '+"+light+".animationDuration"), "wink 0.5s") // as on the radio
		if end == "" {
			p.shoot("key")
		} else {
			p.click(fmt.Sprintf(`[data-key="%s"]`, end))
			check.That(t, ask[bool](p, out), "%s does not turn off the light of FUNC", end)
		}
		p.wait(out)
	}
	check.That(t, ask[bool](p, isDark), "POWER does not switch the screen off")
	p.shoot("off")
	check.That(t, !ask[bool](p, comesUp), "it comes up while it goes off")
	p.click(`[data-key="DIAL"]`)
	check.That(t, !ask[bool](p, isDark) && ask[bool](p, comesUp), "the screen stays dark, or is there at once")
	p.shoot("on")
	p.click("#goal-stock")
	p.is("#title", "Go back to stock")
	p.click(`[data-key="FUNC"]`) // it tells nothing about Refit there, and stock's light does not wink
	check.That(t, ask[bool](p, lit) && ask[string](p, light+".animationName") == "none", "on stock, the light of FUNC is not steady")

	for _, button := range []string{"#go", "#goal-own", "#goal-refit"} { // #go: there are no files yet, so it only shows what is missing
		p.click(`[data-key="POWER"]`)
		check.That(t, ask[bool](p, isDark), "before %s: POWER does not switch the screen off", button)
		p.click(button)
		check.That(t, !ask[bool](p, isDark) && ask[bool](p, comesUp), "%s leaves the screen dark", button)
	}
}

// The little screen of the page lies in the glass of the drawing, at any size.
func TestTheScreenIsInItsPlace(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	for _, size := range [][2]int{{1240, 860}, {1366, 700}, {390, 900}} {
		p.size(size[0], size[1])
		edge := ask[[5]float64](p, `(() => { const a = document.querySelector('#view .glass').getBoundingClientRect(), b = document.querySelector('#lcd').getBoundingClientRect(), one = a.width / 100;
			return [(b.left - a.left) / one, (a.right - b.right) / one, (b.top - a.top) / one, (a.bottom - b.bottom) / one, b.width / b.height]; })()`)
		for _, percent := range edge[:4] {
			check.Between(t, percent, 3.5, 6.5, "%v: %v", size, edge)
		}
		check.Between(t, edge[4], 1.24, 1.26, "%v", size)
	}
}

// Nobody is to turn the radio on before the page listens to it. While it does, the POWER on the page is not the one that it asks for.
func TestTheRadioIsTurnedOnAfterStart(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click(`[data-key="POWER"]`)
	p.click("#go")
	for _, now := range []struct {
		unit  firmware.Unit
		says  string
		parts int // that it points at
	}{{firmware.Main, "Press POWER on your radio", 1}, {firmware.Head, "Hold the VOL knob in and press POWER", 2}} {
		unit := now.unit
		p.is("#title", fmt.Sprintf("Flash the %s unit", unit))
		check.That(t, ask[bool](p, "document.querySelector('#lcd').hidden"), "%s: there is a screen where the cable goes", unit)
		said := p.text("#panel")
		check.That(t, !regexp.MustCompile("(?i)press power|turn it on|vol knob").MatchString(said), "%s: it says %s", unit, said)
		check.That(t, strings.Contains(said, "Click Start before you turn on the radio"), "%s: it says %s", unit, said)

		p.flash(unit, "")
		p.is("#todo", now.says)
		check.That(t, !ask[bool](p, isDark) && ask[bool](p, comesUp), "%s: the screen does not come up", unit)
		check.Equal(t, p.count(".hot"), now.parts)
		p.click(`[data-key="POWER"]`)
		check.That(t, !ask[bool](p, isDark), "%s: the POWER on the page switches the screen off", unit)
		p.click("#stop") // nothing has happened: it begins again
		p.wait("document.querySelectorAll('.cell').length === 3 && !!document.querySelector('#start')")
		check.Equal(t, p.text("#start"), "Start")
		p.click("#skip")
	}
	p.is("#title", "That's it. 73!")
}

func TestWhichFilesItTakes(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	disabled := func(want bool) {
		t.Helper()
		check.Equal(t, ask[bool](p, "document.querySelector('#go').getAttribute('aria-disabled') === 'true'"), want)
	}
	state := func(main, head string) {
		t.Helper()
		p.is("#slot-main span", main)
		p.is("#slot-head span", head)
	}
	if older := stock("Main", "1.80b01"); there(older) { // only V1.81 is needed for all the rest
		p.choose(older)
		p.has("#files-note", "is V1.80b01")
	}
	state("Missing", "Missing")
	check.Equal(t, p.text("#need"), "0 of 2 files")
	disabled(true)
	p.click("#go") // too early: it shows what is missing, and stays here
	p.wait("document.querySelectorAll('.slot.look').length === 2")
	check.Equal(t, p.text("#title"), "Refit your G90")

	p.choose(stock("Disp", "1.81")) // one of them is not enough
	state("Missing", "Verified")
	p.wait("[...document.querySelectorAll('.cell.now')][1]?.textContent.includes('The file for the main unit is still missing')")
	p.is("#need", "1 of 2 files")
	disabled(true)
	p.shoot("one")
	for _, wide := range []int{1240, 1000, 900, 390} { // the period is not alone on a line
		p.size(wide, 900)
		lines := ask[int](p, "(() => { const k = document.querySelector('.keep'), r = document.createRange(); r.selectNodeContents(k); return new Set([...r.getClientRects()].map(b => Math.round(b.bottom / 9))).size; })()")
		check.That(t, lines <= 2 && ask[int](p, "document.querySelector('.keep').offsetHeight") < 34, "%d wide: %d lines", wide, lines)
	}
	p.size(usualWide, usualHigh)

	p.choose(zipped(t, stock("Main", "1.81"), stock("Disp", "1.81")))
	p.wait("document.querySelector('main').innerText.includes('Both files verified')")
	p.wait("document.querySelectorAll('.cell.done').length === 2")
	state("Verified", "Verified")
	disabled(false)
	p.shoot("ready")
}

// zipped is an archive with these files in a folder, as from Xiegu's site.
func zipped(t testing.TB, paths ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "G90_V1.81.zip")
	f, err := os.Create(path)
	check.That(t, err == nil, "%v", err)
	defer f.Close()
	z := zip.NewWriter(f)
	for _, from := range paths {
		data, err := os.ReadFile(from)
		check.That(t, err == nil, "%v", err)
		w, err := z.Create("G90 V1.81/" + filepath.Base(from))
		check.That(t, err == nil, "%v", err)
		w.Write(data)
	}
	check.That(t, z.Close() == nil, "no archive")
	return path
}

// The files that it saves are those that these sources make, with the day in them.
func TestSavingTheFiles(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	into := t.TempDir()
	_, err := chromedp.CallBrowser(p.ctx, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow,
		BrowserContextID: chromedp.FromContext(p.ctx).BrowserContextID, DownloadPath: into})
	check.That(t, err == nil, "%v", err)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.click("#save")
	for unit, file := range files {
		var have []byte
		for range 200 {
			if have, _ = os.ReadFile(filepath.Join(into, file.Name)); len(have) >= len(file.Data) {
				break
			}
			pause(50)
		}
		check.That(t, slices.Equal(have, today(t, unit)), "%s: %d bytes, not the %d of the file", unit, len(have), len(file.Data))
	}
}

// The color of the power light, and what the one with the arrow does.
const (
	lights = "(() => { const of = name => getComputedStyle(document.querySelector('.lamp.' + name)), up = of('up'); " +
		"return [of('on').fill, up.animationName, up.animationDuration, up.animationIterationCount].join(' '); })()"
	usualLights = "rgb(182, 230, 46) none 0s 1"
)

// From the first file to the last word, and once more the next day.
func TestFlashingBothUnits(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click("#go")
	p.is("#title", "Flash the main unit")
	said := p.text("#panel")
	check.That(t, strings.Contains(said, "Hold POWER until the radio turns off") && strings.Contains(said, "If it stays on, disconnect the DC"), "it says %s", said)
	p.shoot("main")
	p.flash(firmware.Main, "r.switchOn(30000)")
	p.said("Press POWER")
	p.shoot("main-waiting")
	check.That(t, ask[string](p, fmt.Sprintf(cursor, "POWER")) != "pointer", "the POWER of the page can be pressed, but now it is about the real one")
	p.said("Erasing, ")
	p.shoot("erasing")
	p.wait("/^Writing, [5-7][0-9]%$/.test(" + howFar + ")")
	check.Equal(t, ask[string](p, lights), usualLights) // these are the head's
	p.click(`[data-key="POWER"]`)
	check.That(t, !ask[bool](p, isDark), "the screen can be switched off while it tells how far it is")
	check.That(t, !regexp.MustCompile(`\d|(?i)writing`).MatchString(p.text("#panel")), "the panel tells it, too: %s", p.text("#panel"))
	p.shoot("writing")
	p.is("#title", "Flash the head unit")
	p.received(today(t, firmware.Main))
	p.shoot("head")

	p.flash(firmware.Head, "r.switchOn(15000); r.switchOff(60000); r.switchOn(90000, { held: true }); r.faults[50] = { noise: true }")
	p.said("started normally")
	p.shoot("head-missed")
	check.Equal(t, ask[string](p, lights), usualLights)
	p.wait("/^Erasing, /.test(" + howFar + ") && " + lights + " === 'rgb(255, 59, 48) blink 0.5s infinite'") // red, and the one with the arrow blinks twice a second
	p.wait("/^Writing, [2-7][0-9]%$/.test(" + howFar + ")")                                                  // and then three times
	check.Equal(t, ask[string](p, lights), "rgb(255, 59, 48) blink 0.3333s infinite")
	for _, color := range []string{"rgb(255, 159, 26)", "rgb(58, 42, 16)"} {
		p.wait("getComputedStyle(document.querySelector('.lamp.up')).fill === '" + color + "'")
	}
	p.shoot("head-writing")
	p.is("#title", "That's it. 73!")
	p.received(today(t, firmware.Head))
	p.wait(lights + " === '" + usualLights + "'")
	const guide = ".cell a.cta"
	check.Equal(t, strings.TrimSpace(p.text(guide)), "Open the guide")
	p.point(guide)
	p.wait("getComputedStyle(document.querySelector('" + guide + "')).color === 'rgb(0, 0, 0)'") // dark on gold, like the other buttons
	p.shoot("done")

	p.do(chromedp.Reload())
	p.ready()
	p.wait("[...document.querySelectorAll('.slot')].filter(s => s.textContent.includes('kept from last time')).length === 2")
}

func TestAnErrorOnTheWayBackToStock(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.click("#goal-stock")
	p.is("#title", "Go back to stock")
	p.has("#panel", "Both files verified")
	p.click("#go")
	p.flash(firmware.Main, "r.switchOn(3000); r.faults[20] = { error: true }")
	p.has("#now", "could not erase or write")
	check.Equal(t, ask[string](p, "document.querySelector('#now').role"), "alert") // it is read out at once
	check.That(t, strings.HasSuffix(p.text("#now"), "Then press POWER. The transfer starts again by itself."), "it says %s", p.text("#now"))
	check.Equal(t, p.count("#start"), 0)                                                       // it listens already
	check.Equal(t, p.count("#other a[href='install.html#troubleshooting'][target=_blank]"), 1) // in a tab of its own, or the files are gone from here
	p.shoot("error")
	p.size(390, 1500)
	p.shoot("phone")
	xgf, err := os.ReadFile(stock("Main", "1.81"))
	check.That(t, err == nil, "%v", err)
	p.radio(firmware.Main, "r.switchOn(3000)") // somebody does what it says, and nothing on the page
	p.is("#title", "Flash the head unit")
	p.received(xgf)

	p.flash(firmware.Head, "r.switchOn(3000, { held: true }); r.faults[20] = { error: true }")
	p.has("#now", "Then hold the VOL knob in and press POWER. The transfer starts again by itself.")
	p.click("#stop") // or somebody has enough of it
	p.has("#start", "Try again")
	p.has("#now", "this unit has no firmware now")
	p.click("#back")
	p.shoot("phone-files")
	p.is("#title", "Flash the main unit")
}

// On the owner's radio it stood still at 54 %. Stop did nothing, and only loading the page again helped.
func TestACableThatStalls(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click("#go")
	p.flash(firmware.Main, "window.stall = 30; r.switchOn(3000)")
	p.is("#title", "Flash the head unit") // nobody has to do anything
	p.received(today(t, firmware.Main))
	check.Equal(t, ask[int](p, "window.opened"), 2)

	p.flash(firmware.Head, "window.stall = 30; r.switchOn(3000, { held: true })")
	p.wait("window.stall === 0")
	ask[bool](p, "(window.confirm = () => true, true)")
	p.click("#stop")
	p.has("#start", "Try again")
	p.click("#start")
	p.has("#todo", "Hold the VOL knob in and press POWER") // not before the cable is there again
	p.radio(firmware.Head, "r.switchOn(3000, { held: true })")
	p.is("#title", "That's it. 73!")
	p.received(today(t, firmware.Head))
}

// Somebody pulls the DC cable in the middle, and turns the radio on again before the page has given up.
func TestTheRadioStartsAgainInTheMiddle(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, usualHigh)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click("#go")
	p.flash(firmware.Main, "r.switchOn(3000); r.switchOff(15000); r.switchOn(80000)")
	p.said("Trying again, ")
	p.shoot("again")
	p.is("#title", "Flash the head unit")
	p.received(today(t, firmware.Main))
}

// older is a radio whose serial number does not start with V. Its head has the same bootloader as its main unit, and wants a key instead of the knob. The page
// presses it, and nobody has to tell the page which radio it is.
const older = "r.make = 'stm32'; "

func TestAnOlderRadio(t *testing.T) {
	t.Parallel()
	p := toMain(t)
	p.flash(firmware.Main, older+"r.switchOn(3000)")
	p.is("#title", "Flash the head unit")
	p.received(today(t, firmware.Main))
	p.flash(firmware.Head, older+"r.switchOn(3000)")
	p.is("#title", "That's it. 73!")
	p.received(today(t, firmware.Head))
	said := ask[string](p, "document.body.dataset.said")
	check.That(t, !strings.Contains(said, "already on") && !strings.Contains(said, "started normally"), "it says %s", said)
}

func TestTheQuestions(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, 2000)
	check.Equal(t, p.count("#questions details[open]"), 2) // one in each group
	check.Equal(t, p.count(".other .dot"), 2)
	check.That(t, ask[bool](p, "[...document.querySelectorAll('.other .dot')].every(d => !d.closest('a, button'))"), "a dot belongs to a link")
	ask[string](p, "[...document.querySelectorAll('#questions summary')].find(s => s.textContent === 'Can this damage my radio?').id = 'damage'")
	p.click("#damage")
	p.wait("[...document.querySelectorAll('#questions details[open] summary')].some(s => s.textContent === 'Can this damage my radio?')")
	check.Equal(t, p.count("#questions details[name=before][open]"), 1) // the one before is closed again
	p.click("#goal-stock")
	p.wait("document.querySelector('#refit').hidden") // it is about Refit
	p.shoot("questions")
	p.click("#goal-refit")
	p.wait("!document.querySelector('#refit').hidden")
}

// ---- the gallery ----

const (
	look = "(() => { const c = document.querySelector('.glass canvas'), d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data; let s = 0; for (let i = 0; i < d.length; i += 97) s = (s * 31 + d[i]) >>> 0; return s; })()"
	now  = "document.querySelector('.tabs [aria-selected=true]')"
	part = now + "?.style.getPropertyValue('--part')"
)

// The page goes on to the next film until somebody chooses.
func TestTheFilmsRunOneAfterTheOther(t *testing.T) {
	t.Parallel()
	p := open(t, usualWide, 1100)
	ask[any](p, "document.querySelector('#gallery').scrollIntoView({ behavior: 'instant' }), 0")
	p.wait(part + " > 0.05")
	check.Equal(t, ask[string](p, now+".id"), "tab-zoom")
	p.shoot("gallery")
	p.wait(now + ".id === 'tab-cw'")
	p.click("#tab-zoom")
	ask[any](p, "document.querySelector('#tab-zoom').focus(), 0")
	p.do(chromedp.KeyEvent(kb.ArrowDown))
	p.wait(now + ".id === 'tab-cw'")
	p.wait(part + " > 0.02")
	p.click("#pause")
	p.is("#pause", "Play")
	pause(100)
	first := ask[int](p, look)
	pause(400)
	check.Equal(t, ask[int](p, look), first, "it does not stop")
}

func TestEveryFilm(t *testing.T) {
	t.Parallel()
	for _, name := range pictures.Films() {
		check.Each(t, name, func(t *testing.T) {
			var order []int
			text, err := os.ReadFile(filepath.Join(web(), "films", name+".json"))
			check.That(t, err == nil && json.Unmarshal(text, &order) == nil, "no list: %v", err)
			most, ms := 0, 0
			for n := 0; n < len(order); n += 2 {
				most, ms = max(most, order[n]), ms+order[n+1]
			}
			check.Between(t, float64(ms), 6000, 14000)
			p := open(t, usualWide, 1100)
			ask[any](p, "document.querySelector('#gallery').scrollIntoView({ behavior: 'instant' }), 0")
			p.click("#tab-" + name)
			p.wait(now + ".id === 'tab-" + name + "' && " + part + " > 0.02")
			p.wait(fmt.Sprintf("%s !== %d", look, ask[int](p, look)))
			size := ask[[2]int](p, fmt.Sprintf("(async () => { const i = new Image(); i.src = 'films/%s.webp'; await i.decode(); return [i.naturalWidth, i.naturalHeight]; })()", name))
			check.That(t, size[0] == 640 && size[1]%128 == 0 && most < size[1]/128*4 && most >= size[1]/128*4-4, "%d frames in %v", most+1, size)
			p.shoot("film")
		})
	}
}

// ---- other sizes ----

func TestTheNextFilmDoesNotMoveWhatIsBelow(t *testing.T) {
	t.Parallel()
	for _, wide := range []int{320, 360, 390, 800, 1240} {
		check.Each(t, wide, func(t *testing.T) {
			p := open(t, wide, 900)
			var tall []int
			for _, name := range pictures.Films() {
				p.click("#tab-" + name)
				pause(330)
				tall = append(tall, ask[int](p, "document.querySelector('.show').offsetHeight"))
			}
			check.Equal(t, len(slices.Compact(slices.Clone(tall))), 1, "%v", tall)
			check.That(t, ask[int](p, "document.documentElement.scrollWidth") <= wide, "it is wider than the window")
		})
	}
}

func TestTheButtonOfTheFirstStepIsInSightOnALaptop(t *testing.T) {
	t.Parallel()
	p := open(t, 1366, 700)
	below := ask[float64](p, "document.querySelector('#go').getBoundingClientRect().bottom")
	check.Between(t, below, 1, 700)
	p.shoot("laptop")
	p.size(usualWide, 2900)
	p.shoot("whole")
	p.size(390, 4600)
	p.shoot("phone")
}
