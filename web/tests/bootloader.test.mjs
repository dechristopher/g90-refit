import assert from 'node:assert/strict';
import { test } from 'node:test';
import { crc16, flash, packet, RadioError, Stall, Stopped } from '../js/bootloader.js';
import { Radio } from './radio.mjs';

const FILE = Uint8Array.from({ length: 40_976 }, (_, i) => i * 7 + (i >> 8) * 13 & 255);       // 41 blocks, the last one short
const on = log => ({ state: (name, percent) => log.push(percent === undefined ? name : `${name} ${percent}`), progress: (n, all) => log.push([n, all]), text: s => { log.text = (log.text ?? '') + s; } });
const states = log => log.filter(s => typeof s === 'string' && !/^erasing/.test(s));

async function done(radio, { file = FILE, ...more } = {}) {
  const log = [];
  const complete = await flash(radio, radio.unit, file, on(log), more.stopped);
  assert.deepEqual(Uint8Array.from(radio.memory).subarray(0, file.length), file);
  assert.equal(radio.memory.length, Math.ceil(file.length / 1024) * 1024);
  return { complete, log };
}

test('the checksum is that of XMODEM', () => {
  assert.equal(crc16(new TextEncoder().encode('123456789')), 0x31c3);
  const p = packet(257, Uint8Array.of(1, 2, 3));
  assert.deepEqual([...p.subarray(0, 7)], [2, 1, 254, 1, 2, 3, 0x1a]);
  assert.equal(p.length, 1029);
});

for (const make of ['gd32', 'stm32'])
  test(`main unit, ${make}: switched on some seconds after the start`, async () => {
    const radio = new Radio('main', { make });
    radio.switchOn(7000);
    const { complete, log } = await done(radio);
    assert.equal(complete, true);
    assert.deepEqual(states(log), ['waiting', 'writing 0', 'finishing', ...make === 'stm32' ? ['stays'] : []]);
    assert.deepEqual(log.filter(Array.isArray).at(-1), [41, 41]);
    assert.ok(log.includes('erasing 0') && log.includes('erasing 100'));
    assert.equal(radio.menus, 1);
    assert.ok(radio.now() < 7000 + 3500 + 41 * 105 + 700, `it takes ${radio.now()} ms`);
  });

test('head unit: the volume knob is held', async () => {
  const radio = new Radio('head');
  radio.switchOn(3000, { held: true });
  const { complete, log } = await done(radio);
  assert.equal(complete, true);
  assert.deepEqual(states(log), ['waiting', 'writing 0', 'finishing']);
  assert.ok(!radio.heard.slice(0, 5).includes(0x20));          // nothing is sent before its menu is there
});

// Xiegu says that one has to press the space bar there, instead of holding the knob. Here the page presses it, so the steps are the same for everybody.
for (const asks of ['Hit a key to abort bootting..', 'Hit a key to entering bootloader..'])
  test(`head unit of an older radio, with or without the knob: "${asks}"`, async () => {
    for (const held of [true, false]) {
      const radio = new Radio('head', { make: 'stm32', asks });
      radio.switchOn(3000, { held });
      const { complete, log } = await done(radio);
      assert.equal(complete, true);
      assert.deepEqual(states(log), ['waiting', 'writing 0', 'finishing']);
      assert.equal(radio.menus, 1);
      assert.ok(radio.now() < 3000 + 3500 + 41 * 105 + 700, `it takes ${radio.now()} ms`);
    }
  });

test('head unit: a radio that runs hears nothing from the page', async () => {
  for (const make of ['gd32', 'stm32']) {
    const radio = new Radio('head', { make });
    radio.isOn(), radio.at(20_000, () => assert.deepEqual(radio.heard, [])), radio.switchOff(20_001), radio.switchOn(25_000, { held: true });
    await done(radio);
  }
});

test('head unit: the knob is not held the first time', async () => {
  const radio = new Radio('head');
  radio.switchOn(2000), radio.switchOff(6000), radio.switchOn(12_000, { held: true });
  const { log } = await done(radio);
  assert.deepEqual(states(log), ['waiting', 'missed', 'waiting', 'writing 0', 'finishing']);
});

test('main unit: the radio is still on. Its firmware says things that sound like the bootloader', async () => {
  const radio = new Radio('main');
  radio.program();
  radio.switchOff(6000), radio.switchOn(14_000);
  const { log } = await done(radio);
  assert.deepEqual(states(log), ['waiting', 'running', 'waiting', 'writing 0', 'finishing']);
});

test('the menu is already there', async () => {
  const radio = new Radio('main');
  radio.menu();
  await done(radio);
});

const replies = {
  'a block with noise is sent again': { 5: { noise: true } },
  'several of them': { 1: { noise: true }, 2: { noise: true }, 40: { noise: true }, 41: { noise: true } },
  'a lost reply': { 7: { lost: true } },
  'lost bytes': { 3: { drops: 1 }, 7: { drops: 1 }, 8: { drops: 600 }, 30: { drops: 1029 } },
  'a reply that comes after the block was sent again': { 9: { late: 3200 } },
  'late ones in a row': { 9: { late: 3050 }, 10: { late: 3900 }, 11: { late: 3100 } },
  'other bytes before a reply': { 27: { before: 'CC\r\n' }, 28: { before: 'C' } },
};
for (const [name, faults] of Object.entries(replies))
  test(`${name}, and nothing is lost or twice`, async () => {
    const radio = new Radio('main', { faults });
    radio.switchOn(500);
    assert.equal((await done(radio)).complete, true);
  });

async function fails(radio, code) {
  const log = [];
  await assert.rejects(flash(radio, radio.unit, FILE, on(log)), error => error instanceof RadioError && error.code === code && /Disconnect the DC power cable, .* flash this unit again/.test(error.message));
  return log;
}

test('it gives up instead of saying that all is well', async () => {
  let radio = new Radio('main', { faults: { 27: { noise: true, always: true } } });
  radio.switchOn(500);
  const log = await fails(radio, 'refused');
  assert.deepEqual(log.filter(Array.isArray).at(-1), [26, 41]);
  assert.ok(!log.includes('finishing') && radio.memory.length === 26 * 1024);
  radio = new Radio('main', { repeats: 'nak', faults: { 27: { lost: true } } });               // it has the block, and will not hear of it again
  radio.switchOn(500);
  await fails(radio, 'refused');
});

test('a cable that stalls is opened again, and nothing is lost or twice', async () => {
  for (const after of [0, 1, 500, 1028]) {
    const radio = new Radio('head', { faults: { 5: { stall: { after } }, 23: { stall: { after } } } });
    radio.switchOn(500, { held: true });
    assert.equal((await done(radio)).complete, true);
    assert.equal(radio.opened, 2);
  }
  const radio = new Radio('head', { faults: { 5: { stall: { after: 9, always: true } } } });      // and if that does not help, it says so
  radio.switchOn(500, { held: true });
  await assert.rejects(flash(radio, 'head', FILE, on([])), Stall);
  assert.ok(radio.opened === 2 && radio.now() < 20_000);
});

test('a bootloader that waits for the rest of a block for good: the page gets through, or says that it did not', async () => {
  let through = 0;
  for (let block = 2; block < 40; block++)
    for (const fault of [{ drops: 1 }, { drops: 600 }, { stall: { after: 500 } }]) {
      const radio = new Radio('main', { patience: Infinity, faults: { [block]: fault } });
      radio.switchOn(500);
      const end = await flash(radio, 'main', FILE, on([])).catch(error => error);
      if (end !== true) assert.ok(end instanceof RadioError, end);
      else assert.deepEqual(Uint8Array.from(radio.memory.slice(0, FILE.length)), FILE), through++;
      assert.ok(radio.now() < 60_000, `it takes until ${radio.now()} ms`);
    }
  assert.ok(through > 20, `only ${through} of 114`);
});

test('somebody switches the radio off and on in the middle: all begins anew', async () => {
  for (const [unit, away] of [['main', 700], ['main', 7000], ['head', 700], ['head', 7000]]) {
    const radio = new Radio(unit), log = [];
    radio.switchOn(500, { held: true }), radio.switchOff(6000), radio.switchOn(6000 + away, { held: true });
    assert.equal(await flash(radio, unit, FILE, on(log)), true);
    assert.deepEqual(Uint8Array.from(radio.memory.slice(0, FILE.length)), FILE);
    assert.equal(log.filter(one => one === 'writing 0').length, 2);
    assert.ok(log.filter(one => one === 'waiting').length >= 2);
  }
});

test('a radio that goes silent, or never stops talking', async () => {
  let radio = new Radio('head'), log = [];
  radio.switchOn(500, { held: true }), radio.switchOff(6000);
  await assert.rejects(flash(radio, 'head', FILE, on(log)), error => error.code === 'silent' && /stopped answering/.test(error.why));
  assert.ok(radio.now() < 24_000, `it takes until ${radio.now()} ms`);
  const talks = () => {
    const r = new Radio('head'), c = () => { r.say('C'), r.at(r.now() + 100, c); };
    r.switchOn(500, { held: true }), r.at(6000, () => { r.state = 'hangs', c(); });
    return r;
  };
  await assert.rejects(flash(radio = talks(), 'head', FILE, on([])), error => error.code === 'refused');
  assert.ok(radio.now() < 80_000, `it takes until ${radio.now()} ms`);
  for (const make of [talks, () => { const r = new Radio('head'); r.switchOn(500, { held: true }), r.switchOff(6000); return r; }]) {
    radio = make();                                            // Stop is heard at once
    await assert.rejects(flash(radio, 'head', FILE, on([]), () => radio.now() > 9000), Stopped);
    assert.ok(radio.now() < 9700, `it stops at ${radio.now()} ms`);
  }
});

test('what the bootloader says when it cannot go on', async () => {
  for (const faults of [{ erase: true }, { 12: { error: true } }]) {
    const radio = new Radio('main', { faults });
    radio.switchOn(500);
    assert.match((await fails(radio, 'failed')).text, /Flash error/);
  }
});

test('without "Complete!" it says that it does not know', async () => {
  const radio = new Radio('head', { faults: { silent: true } });
  radio.switchOn(500, { held: true });
  assert.equal((await done(radio)).complete, false);
});

test('the cable is pulled out', async () => {
  const radio = new Radio('main', { faults: { 20: { unplug: true } } });
  radio.switchOn(500);
  await assert.rejects(flash(radio, 'main', FILE, on([])), /cable is gone/);
});

test('it can be stopped, while it waits and while it writes', async () => {
  let radio = new Radio('main');
  await assert.rejects(flash(radio, 'main', FILE, on([]), () => radio.now() > 5000), Stopped);
  assert.ok(radio.now() < 5200);
  radio = new Radio('main');
  radio.switchOn(500);
  const log = [];
  await assert.rejects(flash(radio, 'main', FILE, on(log), () => log.some(s => s[0] === 10)), Stopped);
  assert.deepEqual(radio.heard.slice(-3), [0x18, 0x18, 0x18]);
});
