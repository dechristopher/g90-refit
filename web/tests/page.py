"""The page in a real browser, with the simulated radio behind its serial port. Needs Xiegu's V1.81 in ../firmware/stock and a release in firmware/.

  uv run --with playwright playwright install chromium-headless-shell
  uv run --with playwright python web/tests/page.py [FOLDER for pictures]
"""
import functools
import http.server
import json
import re
import sys
import tempfile
import threading
import zipfile
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

WEB = Path(__file__).resolve().parent.parent
STOCK = WEB.parent / "firmware/stock"
FASTER = 15                                                      # than a radio
MOCK = """
window.radio = null;
class MockPort {
  getInfo() { return { usbVendorId: 0x0403, usbProductId: 0x6001 }; }
  async open() {
    const send = bytes => window.radio?.write(bytes);
    this.readable = new ReadableStream({ start: c => { this.timer = setInterval(async () => {
      if (!window.radio) return;
      const bytes = await window.radio.read(5 * %d);
      if (bytes.length) c.enqueue(bytes);
    }, 5); }, cancel: () => clearInterval(this.timer) });
    this.writable = new WritableStream({ async write(bytes) { await send(bytes); if (bytes.length > 99) await new Promise(ok => setTimeout(ok, 15)); } });
  }
  async close() {}
}
const ports = [];
Object.defineProperty(navigator, 'serial', { value: { async requestPort() { ports.push(new MockPort()); return ports[0]; }, async getPorts() { return ports; } } });
""" % FASTER


def main():
    pictures = Path(sys.argv[1]) if len(sys.argv) > 1 else None
    handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=WEB)
    handler.log_message = lambda *_: None
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    with sync_playwright() as p:
        browser = p.chromium.launch()
        page = browser.new_page(viewport={"width": 1240, "height": 860}, device_scale_factor=2)
        wrong = []
        page.on("pageerror", lambda e: wrong.append(str(e))), page.on("console", lambda m: m.type == "error" and wrong.append(m.text))
        page.add_init_script(MOCK)
        page.goto(f"http://127.0.0.1:{server.server_port}/")

        def shoot(name):
            if pictures:
                page.screenshot(path=pictures / f"{name}.png")

        def radio(unit, script):
            page.evaluate("async ([unit, script]) => { const { Radio } = await import('/tests/radio.mjs'); const r = new Radio(unit); eval(script); window.radio = r; }", [unit, script])

        expect(page.locator("#eyebrow")).to_have_text(re.compile(r"^Refit \d+\.\d+ for OEM 1\.81$"))
        last = page.locator("footer p").last
        expect(last).to_have_text("Crafted in Fitchburg with tons of pure precision")
        assert not last.locator("a").count()
        page.evaluate("document.fonts.ready")
        page.wait_for_timeout(300)
        shoot("1-files")
        # the radio on the page: a button tells what it does, and POWER is a switch
        said = "[...document.querySelectorAll('#lcd')].map(c => c.classList.contains('off'))[0]"
        func = page.locator('[data-key="FUNC"]')
        assert func.evaluate("g => getComputedStyle(g).cursor") == "pointer"
        func.hover()
        func.click()
        shoot("1b-key")
        page.locator('[data-key="POWER"]').click()
        assert page.evaluate(said)
        page.wait_for_timeout(500)
        shoot("1c-off")
        page.locator('[data-key="DIAL"]').click()
        assert not page.evaluate(said)
        files = {n: STOCK / f"G90_{n}Unit_Fw_V1.81.xgf" for n in ("Main", "Disp")}
        page.set_input_files("#choose", STOCK / "G90_MainUnit_Fw_V1.80b01.xgf")
        expect(page.locator("#files-note")).to_contain_text("is V1.80b01")
        expect(page.locator("#go")).to_be_disabled()
        slots = [page.locator(f"#slot-{unit}") for unit in ("main", "head")]
        assert [s.inner_text().split("\n")[1] for s in slots] == ["Missing", "Missing"] and page.locator("#need").inner_text() == "0 of 2 files"
        page.locator("#go").click(force=True)                                            # too early: it shows what is missing, and stays here
        expect(page.locator(".slot.look")).to_have_count(2)
        expect(page.locator("#title")).to_have_text("Refit your G90")
        page.set_input_files("#choose", files["Disp"])                                   # one of them is not enough
        expect(slots[1]).to_contain_text("Verified")
        expect(slots[0]).to_contain_text("Missing")
        expect(page.locator(".cell.now")).to_contain_text(["", "The file for the main unit is still missing"])
        expect(page.locator("#need")).to_have_text("1 of 2 files")
        expect(page.locator("#go")).to_be_disabled()
        page.wait_for_timeout(300)
        shoot("1d-one")
        for wide in (1240, 1000, 900, 390):                                              # the period is not alone on a line
            page.set_viewport_size({"width": wide, "height": 900})
            assert page.evaluate("(() => { const k = document.querySelector('.keep'), r = document.createRange(); r.selectNodeContents(k); return new Set([...r.getClientRects()].map(b => Math.round(b.bottom / 9))).size; })()") <= 2
            assert page.locator(".keep").evaluate("k => k.offsetHeight < 34")
        page.set_viewport_size({"width": 1240, "height": 860})
        archive = Path(tempfile.mkdtemp()) / "G90_V1.81.zip"
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as z:
            [z.write(f, f"G90 V1.81/{f.name}") for f in files.values()]
        page.set_input_files("#choose", archive)
        expect(page.get_by_text("Both files verified")).to_be_visible()
        expect(page.locator(".cell.done")).to_have_count(2)
        shoot("2-ready")
        with page.expect_download() as first:
            page.click("#save")
        assert first.value.suggested_filename.startswith("G90_")
        page.click("#go")
        expect(page.locator("#title")).to_have_text("Flash the main unit")
        page.wait_for_timeout(300)
        assert "Hold POWER until the radio turns off" in page.locator("#panel").inner_text() and "If it stays on, disconnect the DC" in page.locator("#panel").inner_text()
        shoot("3-main")
        radio("main", "r.switchOn(30000)")
        page.click("#start")
        expect(page.locator("#now")).to_contain_text("Press POWER")
        page.wait_for_timeout(300)
        shoot("4-main-waiting")
        assert page.locator('[data-key="POWER"]').evaluate("g => getComputedStyle(g).cursor") != "pointer"      # now it is about the real one
        expect(page.locator("#doing")).to_contain_text("Erasing", timeout=20000)
        shoot("5-erasing")
        page.wait_for_function("/^Writing/.test(document.querySelector('#doing')?.textContent) && /^[5-7][0-9]%$/.test(document.querySelector('#percent').textContent)", timeout=60000)
        shoot("6-writing")
        expect(page.locator("#title")).to_have_text("Flash the head unit", timeout=60000)
        same = "async ([unit]) => { const { putTogether } = await import('/js/refit.js'); const r = await (await fetch('/firmware/refit.json')).json(); " \
               "const db = await new Promise(ok => { const q = indexedDB.open('g90-refit'); q.onsuccess = () => ok(q.result); }); " \
               "const old = await new Promise(ok => { const q = db.transaction('stock').objectStore('stock').get(unit); q.onsuccess = () => ok(q.result); }); " \
               "const file = await putTogether(r, unit, old); return window.radio.memory.length >= file.length && file.every((b, i) => b === window.radio.memory[i]); }"
        assert page.evaluate(same, ["main"])                     # the radio has what the release promises
        page.wait_for_timeout(300)
        shoot("7-head")
        radio("head", "r.switchOn(15000); r.switchOff(60000); r.switchOn(90000, { held: true }); r.faults[50] = { noise: true }")
        page.click("#start")
        expect(page.locator("#now")).to_contain_text("started normally", timeout=20000)
        shoot("8-head-missed")
        expect(page.locator("#title")).to_have_text("That's it. 73!", timeout=60000)
        guide = page.get_by_role("link", name="Open the guide")
        guide.hover()
        page.wait_for_timeout(300)
        assert guide.evaluate("a => getComputedStyle(a).color") == "rgb(0, 0, 0)"        # dark on gold, like the other buttons
        assert page.evaluate(same, ["head"])
        shoot("9-done")
        # next time the stock files are there already
        page.reload()
        expect(page.get_by_text("kept from last time")).to_have_count(2)
        page.click("text=Go back to stock 1.81")
        expect(page.locator("#title")).to_have_text("Go back to stock")
        page.locator('[data-key="FUNC"]').click()                # it tells nothing about Refit there
        expect(page.locator("#go")).to_be_enabled()
        page.click("#go")
        radio("main", "r.switchOn(3000); r.faults[20] = { error: true }")
        page.click("#start")
        expect(page.locator("#now")).to_contain_text("could not erase or write", timeout=60000)
        expect(page.locator("#start")).to_be_visible()
        shoot("10-error")
        page.set_viewport_size({"width": 390, "height": 1500})
        shoot("11-phone")
        page.click("#back")
        shoot("12-phone-files")
        page.set_viewport_size({"width": 1240, "height": 2000})
        page.click("text=Can this damage my radio?")
        page.wait_for_timeout(400)
        shoot("13-questions")
        assert page.locator("#questions details[open]").count() == 2                     # one in each group
        assert page.locator("#gallery").is_hidden()                                      # it is about Refit

        # the gallery: every film loads and moves, and the page goes on to the next until somebody chooses
        page.click("text=Install Refit")
        assert page.evaluate("[...document.querySelectorAll('.other .dot')].every(d => !d.closest('a, button'))") and page.locator(".other .dot").count() == 2
        page.set_viewport_size({"width": 1240, "height": 1100})
        page.locator("#gallery").scroll_into_view_if_needed()
        look = "(() => { const c = document.querySelector('.glass canvas'), d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data; let s = 0; for (let i = 0; i < d.length; i += 97) s = (s * 31 + d[i]) >>> 0; return s; })()"
        chosen = "document.querySelector('.tabs [aria-selected=true]').id"
        page.wait_for_function("document.querySelector('.tabs [aria-selected=true]')?.style.getPropertyValue('--part') > 0.05", timeout=10000)
        assert page.evaluate(chosen) == "tab-zoom"
        page.locator("#gallery").evaluate("g => scrollTo({ top: g.offsetTop - 30, behavior: 'instant' })")
        page.wait_for_timeout(1500)
        shoot("15-gallery")
        page.wait_for_function(f"{chosen} === 'tab-cw'", timeout=12000)
        for name in ("sweep", "menu", "colors", "tune", "cw", "zoom"):
            order = json.loads((WEB / f"films/{name}.json").read_text())
            page.click(f"#tab-{name}")
            page.wait_for_function("document.querySelector('.tabs [aria-selected=true]').style.getPropertyValue('--part') > 0.02", timeout=10000)
            first = page.evaluate(look)
            page.wait_for_function(f"{look} !== {first}", timeout=5000)
            high = page.evaluate("async name => { const i = new Image(); i.src = `films/${name}.webp`; await i.decode(); return [i.naturalWidth, i.naturalHeight]; }", name)
            assert high[0] == 640 and max(order[::2]) < high[1] // 128 * 4 and 6000 < sum(order[1::2]) < 14000, (name, high)
            page.wait_for_timeout(2600)
            shoot(f"16-{name}")
        page.locator("#tab-zoom").press("ArrowDown")
        assert page.evaluate(chosen) == "tab-cw"
        page.click("#pause")
        page.wait_for_timeout(200)
        first = page.evaluate(look)
        page.wait_for_timeout(400)
        assert page.evaluate(look) == first and page.locator("#pause").inner_text() == "Play"
        page.set_viewport_size({"width": 1240, "height": 2900})
        page.evaluate("scrollTo({ top: 0, behavior: 'instant' })")
        page.wait_for_timeout(500)
        shoot("17-whole")
        page.set_viewport_size({"width": 390, "height": 4600})
        page.wait_for_timeout(500)
        shoot("18-phone-whole")
        for wide in (320, 360, 390, 800, 1240):                                          # the next film does not move what is below
            page.set_viewport_size({"width": wide, "height": 900})
            tall = set()
            for name in ("zoom", "cw", "tune", "sweep", "menu", "colors"):
                page.click(f"#tab-{name}")
                page.wait_for_timeout(330)
                tall.add(page.evaluate("document.querySelector('.show').offsetHeight"))
            assert len(tall) == 1 and page.evaluate("document.documentElement.scrollWidth") <= wide, (wide, tall)
        page.set_viewport_size({"width": 1240, "height": 1100})
        page.click("text=Go back to stock 1.81")
        flat = browser.new_page(viewport={"width": 1366, "height": 700})          # a plain laptop: the button of the first step is in sight
        flat.add_init_script(MOCK), flat.goto(page.url), flat.wait_for_timeout(500)
        box = flat.locator("#go").bounding_box()
        assert box["y"] + box["height"] < 700, box
        if pictures:
            flat.screenshot(path=pictures / "14-laptop.png")
        assert not wrong, wrong
        browser.close()
    server.shutdown()
    print("all as it should be")


if __name__ == "__main__":
    main()
