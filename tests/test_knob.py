"""The knobs with real contacts: stock's routine and ours, called by the head's 1 ms timer, get the same ones."""
import struct

import numpy as np
import pytest
from emu import Machine

DIAL, FILTER, VOLUME = range(3)
PORTS, KNOBS, TIMER = (0x40010808, 0x40010C08, 0x40011008), 0x20000368, 0x0800900C          # inputs of ports A, B, C
A, B = {DIAL: (1, 3), FILTER: (2, 14), VOLUME: (2, 15)}, {DIAL: (1, 4), FILTER: (0, 1), VOLUME: (0, 0)}     # port, pin
LAGS = 0.12, 0.25, 0.38                                          # clicks from A to B
CLICKS = 0x20009820                                              # what the patch keeps


def contact(position, lag=0.0, bounce=0, bad=0.0, spots=0.0, seed=0, width=0.5):
    """1 = open, for every ms. bounce: ms of chatter after a change. bad: how often it makes no contact when it should, at random, and
    spots: in how many clicks not at all. width: how much of a click it is closed."""
    rng = np.random.default_rng(seed)
    x = abs((position - lag) % 1 - 0.5) > width / 2
    out, changed = x.copy(), np.flatnonzero(np.diff(x.astype(int))) + 1
    for k in range(bounce):
        at = changed[changed + k < len(x)] + k
        out[at] = rng.random(len(at)) < 0.5
    out |= rng.random(len(x)) < bad
    click = np.floor(position - lag).astype(int)
    out |= (rng.random(np.ptp(click) + 1) < spots)[click - click.min()]
    return out


def read(names, turned, ram=None):
    """turned: {knob: (A, B)}. Returns {knob: steps counted in every ms}, and what stock keeps for each knob in the end."""
    m = Machine(*names)
    if ram:
        m.write(CLICKS, ram)
    m.returns(1, 0x080063FC), m.returns(0, 0x08006414, 0x080132C0, 0x0800F914, 0x0800BFC4, 0x08012C2C, 0x08006F70)      # the rest of it
    n = max(len(a) for a, _ in turned.values())
    levels = np.full((3, n), 0xFFFF, "<u4")
    for knob, both in turned.items():
        for (port, pin), x in zip((A[knob], B[knob]), both):
            levels[port, :len(x)] &= ~(np.where(x, 0, 1) << pin).astype("<u4")
    counts = np.zeros((n + 1, 3), int)
    for t in range(n):
        for port in range(3):
            m.u.mem_write(PORTS[port], levels[port, t].tobytes())
        m.call(TIMER)
        ram = m.read(KNOBS, 3 * 0x24)
        counts[t + 1] = [struct.unpack_from("<i", ram, 0x24 * k + 4)[0] for k in range(3)]
    steps = np.diff(counts, axis=0)
    assert all(not steps[:, k].any() for k in range(3) if k not in turned)
    return {k: steps[:, k] for k in turned}, ram


def turn(speed, clicks, snap=False):
    """The position of the knob in clicks, for every ms, from rest to rest. snap: it jumps from click to click, and waits there."""
    x = np.minimum(np.arange(int(1000 * abs(clicks) / speed) + 1) * speed / 1000, abs(clicks))
    if snap:
        x = np.floor(x) + np.clip((x % 1 - 0.5) * 2, 0, 1)
    return np.sign(clicks) * np.concatenate([np.zeros(20), x, np.full(20, float(abs(clicks)))])


def three(speed, clicks, snap, lag=0.25, bounce=0, bad_a=0.0, **bad):
    """The dial forward, the filter knob back, the volume knob forward and a little slower, all at once."""
    way = {DIAL: turn(speed, clicks, snap), FILTER: turn(speed, -clicks, snap), VOLUME: turn(speed * 0.93, clicks, snap)}
    return {k: (contact(x, 0, bounce, bad_a, seed=k), contact(x, lag, bounce, seed=k + 9, **bad)) for k, x in way.items()}


WAY = {DIAL: 1, FILTER: -1, VOLUME: 1}


# ---- good knobs ----

@pytest.mark.parametrize("snap", [False, True])
@pytest.mark.parametrize("lag", LAGS)
@pytest.mark.parametrize("speed,bounce", [(2, 2), (8, 2), (20, 2), (30, 1), (40, 0)])
def test_every_click_of_a_good_knob_counts_as_in_stock(speed, bounce, lag, snap):
    """In the same ms, and with nothing else different that stock keeps."""
    n = 8 if speed == 2 else 40
    knobs = three(speed, n, snap, lag, bounce)
    (stock, kept), (ours, kept_too) = read(("head",), knobs), read(("knob-head",), knobs)
    for k in knobs:
        assert stock[k].sum() == WAY[k] * n and (stock[k] == ours[k]).all()
    assert kept == kept_too


@pytest.mark.parametrize("bounce", [0, 1, 2])
@pytest.mark.parametrize("speed", [25, 35, 45, 60, 80, 100])
def test_never_worse_than_stock(speed, bounce):
    """Up to five turns a second, where stock begins to miscount, and with contacts that chatter for as long as they are apart. Where
    stock is right, so are we."""
    total = np.zeros(2, int)
    for lag in LAGS:
        for snap in (False, True):
            knobs = three(speed, 40, snap, lag, bounce)
            stock, ours = read(("head",), knobs)[0], read(("knob-head",), knobs)[0]
            for k in knobs:
                wrong = abs(stock[k].sum() - 40 * WAY[k]), abs(ours[k].sum() - 40 * WAY[k])
                total += wrong
                assert speed * bounce > 100 or wrong[1] <= wrong[0]
                assert wrong[0] or speed * bounce > 100 or (stock[k] == ours[k]).all()
    assert total[1] < total[0] or not total.any()


@pytest.mark.parametrize("seed", range(4))
def test_good_knobs_of_all_kinds(seed):
    """Any speed, any distance between the contacts, which need not be equal. Over 55,000 clicks were tried this way once."""
    rng = np.random.default_rng(seed)
    for _ in range(12):
        knobs, wanted = {}, {}
        for k in WAY:
            speed = np.exp(rng.uniform(np.log(3), np.log(70)))
            n = wanted[k] = int(rng.choice([-1, 1])) * max(3, min(30, int(speed * 2)))
            x, bounce, widths = turn(speed, n, speed < 40 and rng.integers(2)), int(rng.integers(3)), rng.uniform(0.4, 0.6, 2)
            knobs[k] = (contact(x, 0, bounce, seed=int(rng.integers(1e6)), width=widths[0]),
                        contact(x, rng.uniform(0.1, 0.4), bounce, seed=int(rng.integers(1e6)), width=widths[1]))
        stock, ours = read(("head",), knobs)[0], read(("knob-head",), knobs)[0]
        for k, n in wanted.items():
            if stock[k].sum() == n and abs(stock[k]).sum() == abs(n):
                assert (stock[k] == ours[k]).all()
            else:
                assert abs(ours[k].sum() - n) <= abs(stock[k].sum() - n)


def test_turning_round_in_the_middle_of_a_click():
    """Into the click and out again on the same side is no step. Stock counts it, away from where the knob was."""
    there_and_back = np.concatenate([np.zeros(20)] + 10 * [np.concatenate([np.linspace(0, d, 60), np.linspace(d, 0, 60)]) for d in (0.4, 0.6, -0.4, -0.6)])
    knobs = {k: (contact(there_and_back), contact(there_and_back, 0.25)) for k in WAY}
    stock, ours = read(("head",), knobs)[0], read(("knob-head",), knobs)[0]
    for k in knobs:
        assert abs(stock[k]).sum() >= 30 and not ours[k].any()


def test_wandering_about():
    """An hour of tuning, as it were: slowly back and forth. The frequency is where the dial is."""
    total = np.zeros(2)
    for seed in range(4):
        rng = np.random.default_rng(seed)
        way = {k: np.concatenate([np.zeros(20), np.cumsum(np.convolve(rng.normal(size=10149), np.ones(150) / 150**0.5, "valid")) * 0.003]) for k in WAY}
        knobs = {k: (contact(x, bounce=1, seed=k), contact(x, 0.25, 1, seed=k + 9)) for k, x in way.items()}
        for n, names in enumerate((("head",), ("knob-head",))):
            steps = read(names, knobs)[0]
            total[n] += sum(abs(np.cumsum(steps[k]) - x[:len(steps[k])]).max() for k, x in way.items())
    assert total[1] < total[0] / 2


@pytest.mark.parametrize("ram", [b"\xff" * 120, b"\x7f" * 120, np.random.default_rng(5).bytes(120)], ids=["ff", "7f", "any"])
def test_it_does_not_matter_what_the_memory_holds_at_power_on(ram):
    knobs = three(15, 6, True)
    assert all((a == b).all() for a, b in zip(read(("knob-head",), knobs, ram)[0].values(), read(("head",), knobs)[0].values()))


# ---- bad ones ----

def score(names, knobs, n):
    """Per cent of the clicks that count the right way and the wrong way, forward and back."""
    steps = read(names, knobs)[0]
    return [round(100 * (steps[k] * d > 0).sum() / n) for k in (DIAL, FILTER) for d in (WAY[k], -WAY[k])]


@pytest.mark.parametrize("snap", [False, True])
@pytest.mark.parametrize("speed", [5, 15, 30])                   # snapping, it is twice as fast in between
@pytest.mark.parametrize("bad", [0.2, 0.5, 0.8])
def test_a_bad_direction_contact(bad, speed, snap):
    """What the owner's filter knob did: turned one way, it steps back and forth."""
    knobs = three(speed, 60, snap, bounce=1, bad=bad)
    stock, ours = score(("head",), knobs, 60), score(("knob-head",), knobs, 60)
    assert stock[1] > 55 * bad and stock[2:] == [100, 0]
    assert max(ours[1], ours[3]) <= 3 and min(ours[0], ours[2]) >= (95 if bad < 0.8 else 95 - 1.7 * speed)


def test_a_contact_that_misses_whole_clicks():
    """Those are lost, but none goes the wrong way."""
    knobs = three(15, 100, True, bounce=1, spots=0.4)
    stock, ours = score(("head",), knobs, 100), score(("knob-head",), knobs, 100)
    assert stock[1] > 25 and ours[1] == ours[3] == 0 and min(ours[0], ours[2]) > 45


def test_a_bad_direction_contact_turned_back_fast():
    """The next click has begun before stock has counted this one."""
    for bad in (dict(bad=0.5), dict(spots=0.5)):
        assert score(("knob-head",), three(40, 120, True, bounce=1, **bad), 120)[3] <= 1


def test_a_dead_direction_contact():
    """Nothing is better than always down."""
    knobs = three(15, 30, True, bad=1)
    assert score(("head",), knobs, 30) == [0, 100, 100, 0] and score(("knob-head",), knobs, 30) == [0, 0, 0, 0]


@pytest.mark.parametrize("speed", [5, 15])
def test_the_other_contact_is_bad(speed):
    knobs = three(speed, 60, True, bounce=1, bad_a=0.2)
    stock, ours = score(("head",), knobs, 60), score(("knob-head",), knobs, 60)
    assert stock[1] + stock[3] > 15 and max(ours[1], ours[3]) <= 5 and min(ours[0], ours[2]) > 75
