"""Less than 1 W: the main unit with an amplifier and its real sensor, and the setting on the head."""
import struct

import numpy as np
import pytest
from emu import SETTINGS
from test_about import VERSION
from test_carrier import BLOCKS, CW, Keyed
from test_cwview import AMBER, Focus, first_row, readout, strength
from test_define import power_on
from test_keyer import MAIN
from test_limiter import U_D, WORDS, sender
from test_menu import CLOSE, MAIN_NUMBER, desk, go, knob, marked
from test_meter_head import said, send, usual
from test_settle import AM, FM, USB

HALF, FIFTH, TENTH = 1, 2, 3
WATTS = {0: 1.0, HALF: 0.5, FIFTH: 0.2, TENTH: 0.1}


class Real(Keyed):
    """The sensor shows nothing until its diode conducts, and its converter has noise and does not begin at 0."""
    knee, soft, volts_of_1_w, zero_steps, unsteady = 0.1833, 0.0273, 0.375, 3.5, 0.7

    def sensor_shows(self, watts):
        return self.soft * np.logaddexp(0, (self.volts_of_1_w * np.sqrt(watts) - self.knee) / self.soft)

    def steps(self, volts):
        return int(np.clip(round(volts * 1241 + self.zero_steps + self.chance.normal(0, self.unsteady)), 0, 4095))


def radio(code=0, watts=1, small_signal=4000, ends_at=30, mode=CW, seed=1, **kw):
    r = sender(MAIN, mode, 0, watts)
    r.__class__ = Real
    r.small_signal, r.ends_at, r.late, r.chance = small_signal, ends_at, 4, np.random.default_rng(seed)
    for name, value in kw.items():
        setattr(r, name, value)
    r.settings[3] = code
    return r


def steady(p, dit):
    """The mean power in the second half of this dit."""
    return p[2 * BLOCKS * dit + 45:2 * BLOCKS * dit + 80].mean()


def after(r, dits=4):
    p = r.key(dits)
    return [steady(p, dit) for dit in range(dits)], p.max()


@pytest.mark.parametrize("code", WATTS)
@pytest.mark.parametrize("small_signal", (300, 4000, 30000))
def test_the_power_in_cw(code, small_signal):
    """Nothing is known about this band. Then it is about right in the first dit, and never much too strong."""
    powers, most = after(radio(code, small_signal=small_signal))
    want = WATTS[code]
    assert all(0.75 * want < p < 1.2 * want for p in powers[1:]) and most < 2.6 * want


@pytest.mark.parametrize("code", (HALF, FIFTH, TENTH))
@pytest.mark.parametrize("sensor", ({}, {"knee": 0.1733}, {"knee": 0.1933}, {"zero_steps": 1.5}, {"zero_steps": 5.5}))
def test_the_power_after_5_w_on_this_band(code, sensor):
    """That is what tells it how good the amplifier is. A sensor that is a bit different at another temperature makes little difference."""
    r = radio(0, watts=5, **sensor)
    r.key(3)
    r.settings[0x2C], r.settings[3] = 1, code
    r.passes(5)
    powers, most = after(r)
    assert all(abs(p / WATTS[code] - 1) < 0.09 for p in powers) and most < 1.3 * WATTS[code]


def test_an_amplifier_near_its_end_is_not_what_counts():
    r = radio(0, watts=20)
    r.key(3)
    r.settings[0x2C], r.settings[3] = 1, FIFTH
    r.passes(5)
    powers, _ = after(r, 6)
    assert powers[0] < 0.26 and abs(powers[-1] / 0.2 - 1) < 0.08


def test_a_wrong_idea_of_the_amplifier_does_not_last():
    r = radio(TENTH, zero_steps=5.5)
    powers, _ = after(r, 8)
    assert 0.07 < powers[-1] < 0.13


@pytest.mark.parametrize("code", WATTS)
@pytest.mark.parametrize("mode", (U_D, AM, FM))
def test_the_power_in_the_other_modes(code, mode):
    r = radio(code, mode=mode)
    tone = 0.3 * np.sin(2 * np.pi * 1500 * np.arange(48000) / 48000) if mode == U_D else np.zeros(48000)
    z, _ = r.talk(tone)
    p = r.small_signal * np.abs(z[24000:44000]) ** 2
    assert abs(p.mean() / WATTS[code] - 1) < 0.06


@pytest.mark.parametrize("code", WATTS)
def test_the_power_with_speech(code):
    """Its peaks. Without anything known about the band they can be 4 dB too strong for a moment."""
    r = radio(code, mode=USB)
    p = r.small_signal * np.abs(r.talk(WORDS)[0]) ** 2
    assert 0.8 < p[-len(p) // 3:].max() / WATTS[code] < 2 and p.max() < 4.2 * WATTS[code]
    known = radio(0, watts=5)
    known.key(2)
    known.settings[9], known.settings[0x2C], known.settings[3] = USB, 1, code
    known.passes(5)
    p = known.small_signal * np.abs(known.talk(WORDS)[0]) ** 2
    assert 0.8 < p[-len(p) // 3:].max() / WATTS[code] < 1.7


def test_back_to_more_power():
    """5 W after 0.1 W: no more than 5, and at once."""
    r = radio(TENTH)
    r.key(3)
    r.settings[0x2C], r.settings[3] = 5, 0
    r.passes(5)
    powers, most = after(r, 3)
    assert most < 7 and all(4 < p < 6.3 for p in powers)


@pytest.mark.parametrize("code", (4, 7, 255))
def test_a_byte_that_nobody_knows_is_1_w(code):
    assert 0.8 < after(radio(code), 2)[0][1] < 1.1


def test_the_byte_only_counts_with_1_w():
    powers, _ = after(radio(TENTH, watts=5), 3)
    assert 4 < powers[-1] < 6.3


def test_stocks_main_unit_does_not_look_at_the_byte():
    def sent(code):
        r = sender(("main",), CW, 0, 1)
        r.__class__ = Keyed
        r.settings[3] = code
        return r.key(6)
    a, b = sent(0), sent(TENTH)
    assert (a == b).all() and a.max() > 0.8


def test_what_was_in_the_memory_does_not_matter():
    r = radio(FIFTH)
    r.write(0x2002DD80, b"\xa5" * 0x200)
    powers, _ = after(r)
    assert all(0.75 * 0.2 < p < 1.2 * 0.2 for p in powers[1:])


# ---- the head ----

LESS, WATTS_BYTE, POW = 0x2000894F, SETTINGS + 0x2C, 0x84


def shown_power(d):
    """The window of the POW button."""
    return d.h.text(0x20000270)


def test_the_button_goes_below_1_w():
    d = desk()
    d.press(POW)
    seen = []
    for steps in (3, -2, -1, -1, -1, -1, -5, 2, 1, 1, 99, -99):
        d.turn(steps)
        seen.append((d.h.read(WATTS_BYTE, 1)[0], frame_byte(d), shown_power(d)))
    assert seen == [(4, 0, "4W"), (2, 0, "2W"), (1, 0, "1W"), (1, 1, "0.5W"), (1, 2, "0.2W"), (1, 3, "0.1W"), (1, 3, "0.1W"), (1, 1, "0.5W"),
                    (1, 0, "1W"), (2, 0, "2W"), (20, 0, "20W"), (1, 3, "0.1W")]


def frame_byte(d):
    d.h.call("before_crc")
    return d.h.read(0x20007604 + 3, 1)[0]


def test_the_menu():
    d = desk()
    values = [marked(p) for p in d.system(go("Power"), *[knob(-1)] * 4, knob(4), CLOSE)]
    assert values == [("Power", v) for v in ("1 W", "0.5 W", "0.2 W", "0.1 W", "0.1 W", "2 W")]


def test_it_survives_a_power_cycle():
    d = desk()
    d.system(go("Power"), knob(-2), CLOSE)
    d.h.call(0x0800FF44), power_on(d.h)
    d.h.write(MAIN_NUMBER, struct.pack("<H", VERSION))
    assert marked(d.system(go("Power"), CLOSE)[0]) == ("Power", "0.2 W") and frame_byte(d) == FIFTH


@pytest.mark.parametrize("version", (0, 0x181, 0x199, 0x1133))
def test_an_older_main_unit_sends_1_w_so_that_is_the_least(version):
    d = desk()
    d.h.write(MAIN_NUMBER, struct.pack("<H", version))
    assert [marked(p)[1] for p in d.system(go("Power"), knob(-1), knob(-3), CLOSE)] == ["1 W"] * 3
    d.h.write(LESS, bytes([TENTH]))                              # it was set with a newer one
    d.press(POW), d.turn(0)
    assert frame_byte(d) == 0 and marked(d.system(go("Power"), CLOSE)[0])[1] == "1 W"


@pytest.mark.parametrize("junk", (0xFF, 4, 200))
def test_never_saved_is_1_w(junk):
    d = desk()
    d.h.write(LESS, bytes([junk]))
    assert frame_byte(d) == 0 and marked(d.system(go("Power"), CLOSE)[0])[1] == "1 W"


def test_the_bar_in_cw_focus():
    """On one end with 0.1 W, on the other with 20 W."""
    d = Focus(on_filter=2)
    d.version = VERSION
    d.frame()                                                    # the head learns it from a frame
    seen = []
    for steps in (-99, 1, 2, 99):
        d.filter(steps), d.frame()
        seen.append(readout(d)[1:])
    assert [value for value, _ in seen] == ["0.1W", "0.2W", "1W", "20W"]
    places = [mark for _, (mark, _) in seen]
    assert places[0] == 0 and places == sorted(places) and places[-1] == 42


def test_cat_only_knows_whole_watts():
    """It writes stock's byte. What was set below 1 W does not count with 5 W, but with 1 W it does again."""
    d = desk()
    d.system(go("Power"), knob(-3), CLOSE)
    d.h.write(WATTS_BYTE, b"\5")
    assert frame_byte(d) == 0 and marked(d.system(go("Power"), CLOSE)[0])[1] == "5 W"
    d.h.write(WATTS_BYTE, b"\1")
    assert frame_byte(d) == TENTH


def test_cw_focus_shows_what_is_set():
    d = Focus()
    d.version, d.tx = VERSION, 1
    d.h.write(WATTS_BYTE, b"\1"), d.h.write(LESS, bytes([FIFTH]))
    d.frame(3, power=0, swr=0)
    assert strength(d, AMBER) == "0.2W" and first_row(d) == ""


@pytest.mark.parametrize("sensor,number", ((8, "0.9W"), (9, "1.0W"), (11, "1.2W"), (12, "1.2W"), (20, "2.0W"), (4, "0.4W")))
def test_a_real_watt_is_shown_as_one(sensor, number):
    """Stock's formula makes 0.89 W of it."""
    d = Focus()
    d.tx = 1
    d.frame(3, power=sensor)
    assert strength(d, AMBER) == number


def test_the_usual_screen_has_no_swr_then():
    d = usual()
    d.version = VERSION
    d.h.write(WATTS_BYTE, b"\1"), d.h.write(LESS, bytes([HALF]))
    assert said(send(d, 1.7)) == "SWR"
