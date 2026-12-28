#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["numpy"]
# ///
"""What the G90's antenna tuner does, from the COMM jack of the main unit. Firmware 1.127 and up sends it there after every tune.

Switch the radio on before you plug the cable in, and unplug it before you switch off: with the cable in, switching on can start an update.

  uv run tools/tunerlog.py record [PORT]        writes what comes in to logs/tuner-DATE.txt until Ctrl-C, and sums it up. It never sends anything
  uv run tools/tunerlog.py show FILE...         a line for every tune
  uv run tools/tunerlog.py parts FILE...        works out the coils and capacitors, from the tests of the page "Tuner Test"

PORT is only needed if there is more than one USB serial adapter. The lines are explained in patches/tuner-main/log.h.
"""
import datetime, glob, os, re, select, sys, time
from collections import namedtuple
from pathlib import Path

LINE = re.compile(rb"\$([A-Z][^$*\r\n]*)\*([0-9A-F]{2})")
OUTCOMES, HOW = ("not tuned", "matched", "no match", "no power"), ("without the tuner", "as saved", "calculated", "Xiegu's search")
WHY = dict(b="without", s="saved", p="probe", a="calculated", r="step", v="check", x="Xiegu's result", c="part", l="low power")
Reading = namedtuple("Reading", "ms why word wait trace forward back reflection")
SENSOR_VOLT = 1241                                               # steps of the converter


class Tune:
    def __init__(self, number, version, hz, test, before):
        self.number, self.version, self.hz, self.test, self.before = int(number), version, int(hz), test == "1", int(before, 16)
        self.power, self.readings, self.antenna, self.stock, self.end = [], [], None, None, None


def read(data):
    """(tunes, damaged lines). One that came twice counts once, and the later one is the better one if it is whole."""
    tunes, bad, tune, looking = {}, 0, None, None
    for text, total in LINE.findall(data):
        check = 0
        for c in text:
            check ^= c
        if check != int(total, 16):
            bad += 1
            continue
        kind, *f = text.decode().split(",")
        if kind == "T":
            tune = Tune(*f)
            tunes[len(tunes)] = tune
        elif tune is None:
            continue
        elif kind == "P":
            tune.power.append((int(f[0]), [int(f[1][i:i + 3], 16) for i in range(0, len(f[1]), 3)]))
        elif kind == "R":
            trace = [(int(f[4][i:i + 3], 16), int(f[4][i + 3:i + 6], 16)) for i in range(0, len(f[4]), 6)]
            looking = int(f[0]) / 10, f[1], int(f[2], 16), int(f[3]), trace
        elif kind == "M" and looking:
            tune.readings.append(Reading(*looking, int(f[0]) / 10, int(f[1]) / 10, int(f[2]) / 1000))
            looking = None
        elif kind == "F":
            tune.antenna = int(f[0]) / 10, int(f[1]) / 10, int(f[2]), int(f[3])
        elif kind == "S":
            tune.stock = int(f[0]) / 1e4, int(f[1]), int(f[2], 16)
        elif kind == "E":
            tune.end = dict(zip("outcome how word swr time moves readings settle".split(), (int(f[0]), int(f[1]), int(f[2], 16), *map(int, f[3:]))))
    last = {}
    for t in tunes.values():                                     # sent again: the same number on the same frequency
        key = t.number, t.hz, tuple(r.forward for r in t.readings[:3])
        if key not in last or len(t.readings) >= len(last[key].readings):
            last[key] = t
    return list(last.values()), bad


def swr(reflection):
    return f"{(1 + reflection) / (1 - reflection):.2f}" if reflection < 0.98 else ">90"


def place(word):
    return f"{word & 255}/{word >> 8 & 255}{'a' if word >> 23 & 1 else 't'}"


def line(t):
    text = f"{t.hz / 1e6:8.4f} MHz  "
    if not t.end:
        return text + "the end is missing"
    e, before = t.end, next((r for r in t.readings if r.why == "b"), None)
    after = f"{e['swr'] / 100:5.2f}" if e["outcome"] != 3 else "    ?"
    text += f"SWR {swr(before.reflection) if before else '?':>5} -> {after}  {e['time'] / 10:5.0f} ms  {e['moves']:4} relays  "
    text += f"L/C {place(e['word']):8}  {OUTCOMES[e['outcome']]}, {HOW[e['how']]}, relays waited for {e['settle'] / 2} ms"
    if t.antenna:
        text += f", antenna about {t.antenna[0]:.0f}{t.antenna[1]:+.0f}j ohms"
    if t.stock:
        result = next((r for r in t.readings if r.why == "x"), None)
        text += f"\n{'':14}Xiegu's: SWR {swr(result.reflection) if result else '?'}  {t.stock[0] * 1000:.0f} ms  "
        text += f"{t.stock[1]} relays  "
        text += f"L/C {place(t.stock[2])}"
    return text


def show(tunes, bad):
    for t in tunes:
        print(line(t))
    damaged = f", {bad} damaged line{'s' * (bad != 1)}. SEND on the page Tuner Test repeats them" if bad else ""
    print(f"{len(tunes)} tune{'s' * (len(tunes) != 1)}{damaged}")


# ---- the parts ----

def reflections(x, bands):
    """What all readings should be. x: logs of 8 coils (uH), 8 capacitors (pF), two strays, and then two numbers for each band's antenna"""
    import numpy as np
    coils, capacitors, (stray_coil, stray_capacitor) = np.exp(x[:8]) * 1e-6, np.exp(x[8:16]) * 1e-12, np.exp(x[16:18]) * (1e-6, 1e-12)
    out = []
    for i, (hz, words, _) in enumerate(bands):
        re, im = np.tanh(x[18 + 2 * i:20 + 2 * i]) * 0.985
        g = re + 1j * im
        g = g / max(1, abs(g) / 0.985)
        z, omega = 50 * (1 + g) / (1 - g), 2 * np.pi * hz
        bits = lambda shift: words[:, None] >> (shift + np.arange(8)) & 1
        reactance = omega * (bits(0) @ coils + stray_coil) * (1j + 1 / 120)
        y = 1j * omega * (bits(8) @ capacitors + stray_capacitor)
        shown = np.where(words >> 23 & 1, 1 / (1 / z + y) + reactance, 1 / (1 / (z + reactance) + y))
        out.append(np.abs((shown - 50) / (shown + 50)))
    return np.concatenate(out)


def parts(tunes, starts=12):
    """Coils in uH, capacitors in pF, strays, and how far the readings are from what those would show. From several bands at once: a large coil
    says nothing on 10 m, and a small one nothing on 80 m."""
    import numpy as np
    bands = []
    for t in tunes:
        got = {r.word: r.reflection for r in t.readings if r.why != "l" and r.forward > 124}
        if any(r.why == "c" for r in t.readings):
            bands.append((t.hz, np.array(list(got)), np.array(list(got.values()))))
    if not bands:
        return None
    measured, random, best = np.concatenate([b[2] for b in bands]), np.random.default_rng(1), None
    weight = 1 / np.sqrt(0.03 + 0.05 * measured)
    usual = np.concatenate([np.log(0.05 * 2.0 ** np.arange(8)), np.log(10 * 2.0 ** np.arange(8)), np.log([0.04, 15])])
    keep = np.concatenate([np.full(16, 0.02), np.full(2, 0.05), np.full(2 * len(bands), 0.001)])               # what no reading tells stays usual
    for _ in range(starts):
        scale = random.uniform(-0.9, 0.9, 2)
        x = np.concatenate([usual, random.normal(0, 0.6, 2 * len(bands))])
        x[:8] += scale[0]
        x[8:16] += scale[1]
        home, damping = x.copy(), 1e-2
        error = lambda x: np.concatenate([(reflections(x, bands) - measured) * weight, (x - home) * keep])
        e = error(x)
        for _ in range(150):                                     # Levenberg and Marquardt
            slopes = np.stack([(error(x + step) - e) / 1e-5 for step in np.eye(len(x)) * 1e-5], 1)
            normal = slopes.T @ slopes
            step = np.linalg.solve(normal + damping * np.diag(np.diag(normal) + 1e-9), -slopes.T @ e)
            new = error(x + np.clip(step, -0.5, 0.5))
            if new @ new < e @ e:
                gained, x, e, damping = e @ e - new @ new, x + np.clip(step, -0.5, 0.5), new, max(damping / 4, 1e-9)
                if gained < 1e-9:
                    break
            else:
                damping *= 5
                if damping > 1e8:
                    break
        rest = float(np.sqrt(np.mean((reflections(x, bands) - measured) ** 2)))
        if best is None or rest < best[-1]:
            best = np.exp(x[:8]), np.exp(x[8:16]), np.exp(x[16:18]), len(bands), rest
    return best


def curve(tunes):
    """The b in P = V (7 V + b) with which the same setting has the same reflection at 5 W and at 2 W, the average difference then, and with 3.5,
    which is what stock's power meter has and the tuner uses."""
    import numpy as np
    pairs = []
    for t in tunes:
        usual = {r.word: r for r in t.readings if r.why != "l"}
        pairs += [(usual[r.word], r) for r in t.readings if r.why == "l" and r.word in usual and min(r.forward, usual[r.word].forward) > 124]
    if not pairs:
        return None

    def apart(b):
        watts = lambda steps: steps / SENSOR_VOLT * (7 * steps / SENSOR_VOLT + b)
        return float(np.mean([abs(np.sqrt(watts(p.back) / watts(p.forward)) - np.sqrt(watts(q.back) / watts(q.forward))) for p, q in pairs]))
    best = min(np.arange(0, 20, 0.1), key=apart)
    return float(best), apart(best), apart(3.5)


def show_parts(tunes):
    found = parts(tunes)
    if not found:
        sys.exit("There is no test in it. Hold TUNE on the page Tuner Test, on several bands.")
    coils, capacitors, strays, bands, rest = found
    print(f"From {bands} test{'s' * (bands != 1)}; the readings are {rest:.3f} away from that on average (0.02 is good)")
    print("coils, uH:      ", "  ".join(f"{v:.3g}" for v in coils), f"  and {strays[0]:.2g} always")
    print("capacitors, pF: ", "  ".join(f"{v:.3g}" for v in capacitors), f"  and {strays[1]:.2g} always")
    sensors = curve(tunes)
    if sensors:
        print("sensors: P = V (7 V + {:.1f}) fits best, 5 W and 2 W are {:.3f} apart then, and {:.3f} with 3.5".format(*sensors))
    waits = [t.end["settle"] / 2 for t in tunes if t.end]
    print(f"relays: the tuner waited up to {max(waits)} ms for them" if waits else "")


# ---- the jack ----

def record(port=None):
    import termios
    sys.stdout.reconfigure(line_buffering=True)                  # also into a pipe
    names = "/dev/cu.*usb*", "/dev/cu.*USB*", "/dev/cu.*SLAB*", "/dev/ttyUSB*"
    ports = [port] if port else sorted({p for name in names for p in glob.glob(name)})
    if len(ports) != 1:
        sys.exit("Which port? " + ", ".join(ports) if ports else "No USB serial adapter found. Is the cable plugged in?")
    path = Path("logs") / f"tuner-{datetime.datetime.now():%Y-%m-%d-%H%M%S}.txt"
    path.parent.mkdir(exist_ok=True)
    only_read = lambda name, _: os.open(name, os.O_RDONLY | os.O_NOCTTY | os.O_NONBLOCK)
    with open(ports[0], "rb", buffering=0, opener=only_read) as jack, open(path, "wb") as out:
        settings = termios.tcgetattr(jack)
        settings[0:4] = [0, 0, termios.CS8 | termios.CREAD | termios.CLOCAL, 0]                  # nothing is changed on the way
        settings[4:6] = [termios.B115200] * 2
        termios.tcsetattr(jack, termios.TCSANOW, settings)
        print(f"Listening on {ports[0]}, writing to {path}. Ctrl-C ends it.")
        data, shown, heard, since = b"", 0, False, time.monotonic()
        try:
            while True:
                if select.select([jack], [], [], 1)[0]:
                    new = jack.read(4096) or b""
                    data += new
                    out.write(new), out.flush()
                if not heard and b"G90" in data:
                    heard = True
                    print("The radio is there. Now tune.")
                if not heard and since and time.monotonic() - since > 10:
                    since = 0
                    print("Nothing yet. It has to be the COMM jack of the main unit, and the radio has to be on.")
                tunes = [t for t in read(data)[0] if t.end]
                for t in tunes[shown:]:
                    print(line(t))
                shown = max(shown, len(tunes))
        except KeyboardInterrupt:
            print()
    show(*read(data))


if __name__ == "__main__":
    match sys.argv[1:]:
        case ["record", *port] if len(port) < 2:
            record(*port)
        case ["show" | "parts" as what, first, *more]:
            got = read(b"\n".join(Path(f).read_bytes() for f in (first, *more)))
            show(*got) if what == "show" else show_parts(got[0])
        case _:
            sys.exit(__doc__)
