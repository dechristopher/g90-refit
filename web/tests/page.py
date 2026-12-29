"""The page in a real browser, with the simulated radio behind its serial port. Needs Xiegu's V1.81 in ../firmware/stock and a release in firmware/.

  uv run --with playwright playwright install chromium-headless-shell
  uv run --with playwright python web/tests/page.py [FOLDER for pictures]
"""
import functools
import http.server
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

        expect(page.locator("#edition")).to_contain_text("for OEM 1.81")
        shoot("1-files")
        files = {n: STOCK / f"G90_{n}Unit_Fw_V1.81.xgf" for n in ("Main", "Disp")}
        page.set_input_files("#choose", STOCK / "G90_MainUnit_Fw_V1.80b01.xgf")
        expect(page.locator("#files-note")).to_contain_text("is V1.80b01")
        expect(page.locator("#go")).to_be_disabled()
        archive = Path(tempfile.mkdtemp()) / "G90_V1.81.zip"
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as z:
            [z.write(f, f"G90 V1.81/{f.name}") for f in files.values()]
        page.set_input_files("#choose", archive)
        expect(page.locator("#units li.good")).to_have_count(2)
        shoot("2-ready")
        with page.expect_download() as first:
            page.click("#save")
        assert first.value.suggested_filename.startswith("G90_")
        page.click("#go")
        expect(page.locator("#unit-title")).to_have_text("Main unit")
        shoot("3-main")
        radio("main", "r.switchOn(30000)")
        page.click("#start")
        expect(page.locator("#now")).to_contain_text("press POWER")
        shoot("4-main-waiting")
        expect(page.locator("#now")).to_contain_text("Erasing", timeout=20000)
        shoot("5-erasing")
        page.wait_for_function("/Writing, [5-7][0-9] %/.test(document.querySelector('#now').textContent)", timeout=60000)
        shoot("6-writing")
        expect(page.locator("#unit-title")).to_have_text("Head unit", timeout=60000)
        same = "async ([unit]) => { const { putTogether } = await import('/js/refit.js'); const r = await (await fetch('/firmware/refit.json')).json(); " \
               "const db = await new Promise(ok => { const q = indexedDB.open('g90-refit'); q.onsuccess = () => ok(q.result); }); " \
               "const old = await new Promise(ok => { const q = db.transaction('stock').objectStore('stock').get(unit); q.onsuccess = () => ok(q.result); }); " \
               "const file = await putTogether(r, unit, old); return window.radio.memory.length >= file.length && file.every((b, i) => b === window.radio.memory[i]); }"
        assert page.evaluate(same, ["main"])                     # the radio has what the release promises
        shoot("7-head")
        radio("head", "r.switchOn(15000); r.switchOff(60000); r.switchOn(90000, { held: true }); r.faults[50] = { noise: true }")
        page.click("#start")
        expect(page.locator("#now")).to_contain_text("started as usual", timeout=20000)
        shoot("8-head-missed")
        expect(page.locator("#step-done")).to_be_visible(timeout=60000)
        assert page.evaluate(same, ["head"])
        shoot("9-done")
        # next time the stock files are there already
        page.reload()
        expect(page.locator("#units li.good")).to_have_count(2)
        page.click("text=Go back to stock 1.81")
        expect(page.locator("#go")).to_be_enabled()
        page.click("#go")
        radio("main", "r.switchOn(3000); r.faults[20] = { error: true }")
        page.click("#start")
        expect(page.locator("#now")).to_contain_text("could not erase or write", timeout=60000)
        expect(page.locator("#start")).to_be_visible()
        shoot("10-error")
        page.set_viewport_size({"width": 390, "height": 1500})
        shoot("11-phone")
        assert not wrong, wrong
        browser.close()
    server.shutdown()
    print("all as it should be")


if __name__ == "__main__":
    main()
