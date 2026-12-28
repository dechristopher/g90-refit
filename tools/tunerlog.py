#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["numpy"]
# ///
"""What the G90's antenna tuner does, from the COMM jack of the main unit. Firmware 1.127 and up sends it there after every tune.

Switch the radio on before you plug the cable in, and unplug it before you switch off: with the cable in, switching on can start an update.

  uv run tools/tunerlog.py record [PORT]        writes what comes in to logs/tuner-DATE.txt until Ctrl-C, and sums it up. It never sends anything
  uv run tools/tunerlog.py show FILE...         a line for every tune
  uv run tools/tunerlog.py parts FILE...        works out the coils, the capacitors and the sensors, best from tests of the page "Tuner Test"

PORT is only needed if there is more than one USB serial adapter. The lines are explained in patches/tuner-main/log.h.
"""
import datetime, glob, math, os, re, select, sys, time
from collections import namedtuple
from pathlib import Path

LINE = re.compile(rb"\$([A-Z][^$*\r\n]*)\*([0-9A-F]{2})")
OUTCOMES, HOW = ("not tuned", "matched", "no match", "no power"), ("without the tuner", "as saved", "calculated", "Xiegu's search")
Reading = namedtuple("Reading", "ms why word wait trace forward back reflection blind")
# why: b without, s saved, p to find out about the antenna, a calculated, r a step, v check, x Xiegu's result, c a part, l low power
SENSOR_VOLT, ZERO = 1241, 3.5                                    # steps of the converter
KNEE, SOFT, BLIND = 0.1833, 0.0273, 0.002                         # V, as in patches/tuner-main/search.h


def seen(forward, back):
    """(reflection, blind) from the sensors' voltages. blind: nothing can be seen, and it is this at most. Logs of 1.127 have another formula."""
    def waves(v):
        return v + KNEE + SOFT * math.log(1 - math.exp(-v / SOFT))
    f, b = (forward - ZERO) / SENSOR_VOLT, (back - ZERO) / SENSOR_VOLT
    return (waves(max(b, BLIND)) / waves(f), b <= BLIND) if f > 0.05 else (1.0, False)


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
            forward, back = int(f[0]) / 10, int(f[1]) / 10
            tune.readings.append(Reading(*looking, forward, back, *seen(forward, back)))
            looking = None
        elif kind == "F":
            tune.antenna = int(f[0]) / 10, int(f[1]) / 10, int(f[2]), int(f[3])
        elif kind == "S":
            tune.stock = int(f[0]) / 1e4, int(f[1]), int(f[2], 16)
        elif kind == "E":
            names = "outcome how word swr time moves readings settle about".split()
            tune.end = dict(zip(names, (int(f[0]), int(f[1]), int(f[2], 16), *map(int, f[3:]))))
    last = {}
    for t in tunes.values():                                     # sent again: the same number on the same frequency
        key = t.number, t.hz, tuple(r.forward for r in t.readings[:3])
        if key not in last or len(t.readings) >= len(last[key].readings):
            last[key] = t
    return list(last.values()), bad


def swr(reading, reflection=None):
    m = reading.reflection if reading else reflection
    return "<" * (reading is not None and reading.blind) + (f"{(1 + m) / (1 - m):.2f}" if m < 0.98 else ">90")


def place(word):
    return f"{word & 255}/{word >> 8 & 255}{'a' if word >> 23 & 1 else 't'}"


def line(t):
    text = f"{t.hz / 1e6:8.4f} MHz  "
    if not t.end:
        return text + "the end is missing"
    e, before = t.end, next((r for r in t.readings if r.why == "b"), None)
    after = next((swr(r) for r in t.readings if r.why == "v"), "?")
    if "about" in e and e["outcome"] != 3:
        after = "~" * e["about"] + f"{e['swr'] / 100:.2f}"       # by calculation
    text += f"SWR {swr(before) if before else '?':>5} -> {after:>5}  {e['time'] / 10:5.0f} ms  {e['moves']:4} relays  "
    text += f"L/C {place(e['word']):8}  {OUTCOMES[e['outcome']]}, {HOW[e['how']]}, relays waited for {e['settle'] / 2} ms"
    if t.antenna:
        text += f", antenna about {t.antenna[0]:.0f}{t.antenna[1]:+.0f}j ohms"
    if t.stock:
        result = next((r for r in t.readings if r.why == "x"), None)
        text += f"\n{'':14}Xiegu's: SWR {swr(result) if result else '?'}  {t.stock[0] * 1000:.0f} ms  "
        text += f"{t.stock[1]} relays  "
        text += f"L/C {place(t.stock[2])}"
    return text


def show(tunes, bad):
    for t in tunes:
        print(line(t))
    damaged = f", {bad} damaged line{'s' * (bad != 1)}. SEND on the page Tuner Test repeats them" if bad else ""
    print(f"{len(tunes)} tune{'s' * (len(tunes) != 1)}{damaged}")


# ---- the parts ----

# What is in patches/tuner-main/search.h: uH, pF, then strays (uH; pF with the capacitors, at the radio, at the antenna, across a coil), KNEE and
# SOFT, GAIN, LOSS, and LEAK and SOURCE. The fit starts here, and stays here where the readings say nothing.
COILS, CAPACITORS = (0.0377, 0.0674, 0.1111, 0.1635, 0.376, 0.7766, 1.433, 3.146), (11.4, 28.2, 50.7, 115.0, 205.2, 483.3, 935.8, 1732.0)
OTHERS, LEAKS = (0.0762, 33.3, 48.6, 10.7, 0.1, KNEE, SOFT, 1.059, 0.015), (0.013, -0.0305, -0.0538, 0.0173)
NUMBERS = 29                                                     # of these; then come two for each antenna


class Model:
    """What the sensors show, for numbers that are all changed until they show what they did."""

    def __init__(self, tunes):
        import numpy as np
        self.np, self.tunes = np, []
        for t in tunes:
            r = [r for r in t.readings if r.forward > 100]
            if len(r) > 5:
                self.tunes.append((t, np.array([x.word for x in r]), *(np.array([x[i] for x in r]) - ZERO for i in (5, 6))))
        self.usual = np.concatenate([np.log(COILS + CAPACITORS + OTHERS), LEAKS])
        self.free = np.concatenate([np.full(16, 1.0), [1, 1, 1.5, 1.5, 1.2, 0.5, 1, 0.08, 1], np.full(4, 0.1)])        # how far they may be off

    def antenna(self, x, i):
        np = self.np
        a, b = x[NUMBERS + 2 * i:NUMBERS + 2 * i + 2]            # any two numbers: a point inside the circle
        size = np.hypot(a, b)
        return (a + 1j * b) * (0.998 * np.tanh(size) / size if size > 1e-9 else 1)

    def reflection(self, x, i, words):
        """(itself, as the sensors see it)"""
        np, hz = self.np, self.tunes[i][0].hz
        omega, n = 2 * np.pi * hz * 1e-6, np.exp(x[:25])         # MHz: with uH that is ohms, with pF micro
        bits = lambda shift: words[:, None] >> (shift + np.arange(8)) & 1
        coil = bits(0) @ (1 / (1 / (1j * omega * n[:8]) + 1j * omega * n[20] * 1e-6)) + 1j * omega * n[16]
        capacitor = 1e-6j * omega * (bits(8) @ n[8:16] + n[17]) * (1 - 1j * n[24])
        g, at_radio = self.antenna(x, i), 1e-6j * omega * n[18]
        y = (1 - g) / (1 + g) / 50 + 1e-6j * omega * n[19]
        y = np.where(words >> 23 & 1, 1 / (1 / (y + capacitor) + coil), 1 / (1 / y + coil) + capacitor) + at_radio
        g = (1 - 50 * y) / (1 + 50 * y)
        return g, n[23] * np.abs(g + 14e6 / hz * (x[25] + 1j * x[26])) / np.abs(1 + (x[27] + 1j * x[28]) * g)

    def error(self, x):
        """Of each reading, in parts of the forward voltage"""
        np, out = self.np, []
        knee, soft = np.exp(x[21:23])
        for i, (_, words, forward, back) in enumerate(self.tunes):
            f, b = forward / SENSOR_VOLT, np.maximum(back, 0) / SENSOR_VOLT
            m = self.reflection(x, i, words)[1]
            out.append((soft * np.logaddexp(0, (m * (f + knee) - knee) / soft) - b) / f)
        return out

    def residuals(self, x):
        np = self.np
        d = np.concatenate([e / (0.01 + 0.02 * np.maximum(b, 0) / f) for e, (_, _, f, b) in zip(self.error(x), self.tunes)])
        return np.concatenate([np.sign(d) * np.sqrt(6 * (np.sqrt(9 + d * d) - 3)), 0.3 * (x[:NUMBERS] - self.usual) / self.free, 0.01 * x[NUMBERS:]])

    def antennas(self, x):
        """The best one for each tune from a grid, with these parts"""
        np, all_ = self.np, self.tunes
        sizes = np.concatenate([np.arange(0.1, 0.9, 0.08), [0.9, 0.95]])
        grid = [np.arctanh(q / 0.998) * np.array([np.cos(p), np.sin(p)]) for q in sizes
                for p in np.arange(0, 2 * np.pi, 2 * np.pi / max(8, int(70 * q)))]
        out = [x[:NUMBERS]]
        for t in all_:
            self.tunes = [t]
            out.append(min(grid, key=lambda g: np.minimum(np.abs(self.error(np.concatenate([x[:NUMBERS], g]))[0]), 0.2).sum()))
        self.tunes = all_
        return np.concatenate(out)

    def improve(self, x, turns=60):
        """Levenberg and Marquardt"""
        np, damping, e = self.np, 1e-2, self.residuals(x)
        for _ in range(turns):
            slopes = np.stack([(self.residuals(x + step) - e) / 1e-5 for step in np.eye(len(x)) * 1e-5], 1)
            normal, better = slopes.T @ slopes, False
            while damping < 1e9 and not better:
                new = x + np.clip(np.linalg.solve(normal + damping * np.diag(np.diag(normal) + 1e-9), -slopes.T @ e), -0.3, 0.3)
                there = self.residuals(new)
                better = there @ there < e @ e
                damping = damping / 5 if better else damping * 6
            if not better:
                break
            gained, x, e = e @ e - there @ there, new, there
            if gained < 1e-5 * (e @ e):
                break
        return x, e @ e

    def solve(self):
        """Antennas and parts in turn: with better parts, some antennas turn out to be quite different ones."""
        x, best = self.improve(self.antennas(self.usual))
        for _ in range(4):
            new, error = self.improve(self.antennas(x))
            if error > best * 0.999:
                break
            x, best = new, error
        self.x = x
        return self


def show_parts(tunes):
    model = Model(tunes)
    np = model.np
    if not model.tunes:
        sys.exit("There are not enough readings in it. Hold TUNE on the page Tuner Test, on several bands.")
    x, off = model.solve().x, np.abs(np.concatenate(model.error(model.x)))
    n = np.exp(x[:25])
    print(f"From {len(off)} readings in {len(model.tunes)} tunes. Half of them are within {np.median(off):.3f} of what these parts would show, and "
          f"the mean square is {np.sqrt(np.mean(off ** 2)):.3f}\n")
    for name, values in (("COILS_UH", n[:8]), ("CAPACITORS_PF", n[8:16]), ("STRAY_UH, _PF, RADIO_PF, ANTENNA_PF, ACROSS_PF", n[16:21]),
                         ("KNEE, SOFT, GAIN, LOSS", n[21:25]), ("LEAK, SOURCE", x[25:29])):
        print(f"{name}: " + ", ".join(f"{v:.4g}" for v in values))
    print("\nWhat the sensors do not see below 1.5 or so, by calculation:")
    for i, (t, words, _, _) in enumerate(model.tunes):
        g = model.antenna(x, i)
        z, text = 50 * (1 + g) / (1 - g), f"{t.hz / 1e6:8.4f} MHz  "
        for name, word in (("ours", t.end and t.end["word"]), ("Xiegu's", t.stock and t.stock[2])):
            if word is not None:
                m = float(abs(model.reflection(x, i, np.array([word]))[0][0]))
                text += f"{name} {(1 + m) / (1 - m):.2f} ({place(word)}), "
        print(text + f"antenna {z.real:.0f}{z.imag:+.0f}j ohms")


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
