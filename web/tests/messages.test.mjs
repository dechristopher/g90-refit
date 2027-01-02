import assert from 'node:assert/strict';
import { test } from 'node:test';
import { flash, Stall, Stopped } from '../js/bootloader.js';
import { Messages, request, sumOf, wav } from '../js/messages.js';
import { Radio, voice } from './radio.mjs';

const FOUR = () => [voice(120_000), null, voice(8_000, 2), null];
const talk = (radio, stopped) => {
  const log = { states: [], progress: [], text: '' };
  return [new Messages(radio, { state: name => log.states.push(name), progress: (...is) => log.progress.push(is), text: s => { log.text += s; } }, stopped), log];
};

test('a request looks as the radio expects it', () => {
  assert.deepEqual([...request('L', 0, 5)], [0x47, 0x39, 0x30, 0x3e, 0x4c, 0, 0, 0, 5, 0, 0, 0, 0, 0, 0xf4, 0x0d]);
  assert.equal(sumOf(Uint8Array.of(1, 0, 0, 0, 2, 0, 0, 0)), 34);
});

test('all messages come out of a radio that is on, and go back after the update', async () => {
  const radio = new Radio('main', { voices: FOUR(), gets: true }).isOn(), [messages, log] = talk(radio);
  const about = await messages.meet(), began = radio.now(), saved = await messages.save(about);
  assert.ok(began < 1000, `it takes ${began} ms to see who is there`);
  assert.deepEqual(saved, FOUR());
  assert.deepEqual(log.progress.at(-1), [64_000, 64_000]);
  assert.ok(radio.now() - began < 7500, `${radio.now() - began} ms`);

  assert.equal(await messages.restart(), true);
  assert.equal(await flash(radio, 'main', new Uint8Array(40_000), { state() {}, progress() {}, text() {} }), true);
  assert.equal(radio.voices.some(Boolean), false);             // the bootloader has erased them
  const then = await messages.meet({ sure: true, starts: true });
  assert.deepEqual(then.messages, [null, null, null, null]);
  assert.deepEqual(log.states, ['looks', 'starts']);           // it waits for that, and nobody has to do anything
  assert.deepEqual(await messages.restore(then, saved), [0, 2]);
  assert.deepEqual(radio.voices, FOUR());
  assert.equal(radio.menus, 1);                                // nobody has stopped its start after that
  assert.ok(!radio.heard.slice(radio.heard.lastIndexOf(0x04)).slice(1, 5).includes(0x20));
});

test('a radio that cannot do it says so at once, and hears nothing that could harm it', async () => {
  for (const stock of [true, false]) {
    const radio = new Radio('main', { stock }).isOn(), [messages] = talk(radio);
    assert.equal(await messages.meet(), 'older');
    assert.ok(radio.now() < 7000, `${radio.now()} ms`);
    assert.equal(radio.heard.length > 0, stock);               // nothing goes to a program that has not said its name
  }
});

test('a radio that is off: it may take its time', async () => {
  for (const [voices, want] of [[FOUR(), 'object'], [undefined, 'string']]) {
    const radio = new Radio('main', { voices }), [messages, log] = talk(radio);
    radio.switchOn(20_000);
    assert.equal(typeof await messages.meet(), want);
    assert.deepEqual(log.states, ['looks', 'off', 'starts']);
    assert.equal(radio.menus, 0);
    assert.equal(radio.asked.length > 0, !!voices);            // nothing goes out before its firmware runs: to the bootloader it is a key
  }
});

test('the bootloader has its menu open, or there is no firmware', async () => {
  const radio = new Radio('main', { voices: FOUR() }), [messages] = talk(radio);
  radio.at(0, () => radio.menu());
  assert.deepEqual((await messages.meet()).messages.map(Boolean), [true, false, true, false]);

  const bare = new Radio('main'), [other, log] = talk(bare);
  bare.bare = true, bare.switchOn(1000);
  assert.equal(await other.meet({ patience: 40_000 }), 'off');
  assert.deepEqual(log.states, ['looks', 'starts', 'off']);
  const off = new Radio('main'), [another] = talk(off);
  assert.equal(await another.meet({ patience: 30_000 }), 'off');
  assert.ok(off.now() < 31_000);
});

test('after an update it waits for the radio, whatever that takes', async () => {
  const after = async (faults, later = () => {}) => {
    const radio = new Radio('main', { gets: true, faults }), [messages, log] = talk(radio);
    radio.switchOn(500);
    await flash(radio, 'main', new Uint8Array(40_000), { state() {}, progress() {}, text() {} });
    later(radio, radio.now());
    assert.equal(typeof await messages.meet({ sure: true, starts: true }), 'object');
    assert.equal(radio.menus, 1);
    return log.states;
  };
  assert.deepEqual(await after({}), ['starts']);
  assert.deepEqual(await after({ silent: true }), ['starts']);                                 // it does not say that it is complete
  assert.deepEqual(await after({ hangs: true }, (radio, now) => radio.switchOn(now + 60_000)), ['starts', 'off', 'starts']);               // somebody has to press POWER
  assert.deepEqual(await after({}, (radio, now) => { radio.faults.mutes = 'L', radio.at(now + 40_000, () => { radio.faults.mutes = ''; }), radio.switchOff(now + 30_000), radio.switchOn(now + 41_000); }),
    ['starts', 'again', 'off', 'starts']);                     // it runs and does not answer
});

test('answers get lost or damaged on the way', async () => {
  const radio = new Radio('main', { voices: FOUR(), faults: { noise: new Set([1, 4, 5, 20]) } }).isOn(), [messages] = talk(radio);
  const about = await messages.meet();
  radio.faults.mute = 3;
  assert.deepEqual(await messages.save(about), FOUR());
  radio.voices = [null, voice(800, 5), null, null], radio.faults.noise = new Set([radio.asked.length + 2, radio.asked.length + 9]);
  const k = radio.writes;
  assert.deepEqual(await messages.restore(await messages.look(), FOUR()), [0, 2]);
  assert.deepEqual(radio.voices, [FOUR()[0], voice(800, 5), FOUR()[2], null]);               // the new one stays
  assert.ok(radio.writes > k);
});

test('one is damaged in the radio: it comes as it is, and so do the others', async () => {
  const radio = new Radio('main', { voices: FOUR() }).isOn(), [messages] = talk(radio);
  radio.voices[2].sound[5] ^= 1;
  const there = radio.voices[2].sound.slice(), saved = await messages.save(await messages.meet());
  assert.deepEqual(saved.slice(0, 2), FOUR().slice(0, 2));
  assert.deepEqual(saved[2].sound, there);
  radio.voices = [null, null, null, null];
  assert.deepEqual(await messages.restore(await messages.look(), saved), [0, 2]);                       // the radio takes it again
  assert.deepEqual(radio.voices[2].sound, there);
});

test('the answer to the last request of a message is lost: it is not written twice', async () => {
  const radio = new Radio('main', { voices: [null, null, null, null] }).isOn(), [messages] = talk(radio), one = voice(1600, 3);
  const about = await messages.meet();
  radio.faults.noise = new Set([radio.asked.length + 2]);
  await messages.restore(about, [one, null, null, null]);
  assert.deepEqual(radio.voices[0], one);
  assert.equal(radio.asked.filter(what => what === 'K').length, 2);
});

test('it gives up instead of saying that all is well', async () => {
  const radio = new Radio('main', { voices: FOUR() }).isOn(), [messages] = talk(radio), about = await messages.meet();
  radio.faults.mute = 1000;
  await assert.rejects(messages.save(about), { code: 'silent' });
  radio.faults.mute = 0;
  radio.faults.worn = true, radio.voices = [null, null, null, null];
  await assert.rejects(messages.restore(await messages.look(), FOUR()), { code: 'refused', message: 'The radio could not write voice message 1.' });
  radio.switchOff(radio.now() + 500);
  radio.switchOn(radio.now() + 900);
  await assert.rejects(messages.restore(about, [null, voice(100_000), null, null]), { code: 'silent' });
  assert.equal(radio.menus, 0);                                // what it sent was not taken for a key
});

test('somebody uses the radio', async () => {
  const radio = new Radio('main', { voices: [null, null, null, null] }).isOn(), [messages] = talk(radio), about = await messages.meet();
  radio.inUse = 5;
  assert.deepEqual(await messages.restore(about, FOUR()), [0, 2]);
  radio.inUse = 1000;
  await assert.rejects(messages.restore(about, FOUR()), { code: 'busy' });
  assert.equal(await messages.restart(), false);
  radio.inUse = 0;
  assert.equal(await messages.restart(), true);
});

test('the cable stalls, and it can be stopped', async () => {
  const radio = new Radio('main', { voices: FOUR() }).isOn(), write = radio.write.bind(radio);
  let stall = 3;
  radio.write = bytes => --stall ? write(bytes) : Promise.reject(new Stall());
  const [messages] = talk(radio);
  assert.deepEqual(await messages.save(await messages.meet()), FOUR());
  assert.equal(radio.opened, 1);
  let stop = false;
  const [another] = talk(radio, () => stop), about = await another.meet();
  another.on.progress = () => { stop = true; };
  await assert.rejects(another.save(about), Stopped);
});

test('a message is a WAV file for everybody else', () => {
  // As voice-main packs them: 0, then up as fast as it goes, and down again
  const file = wav({ samples: 8, sound: Uint8Array.of(0x77, 0x77, 0xff, 0x0f) }), view = new DataView(file.buffer);
  assert.equal(new TextDecoder().decode(file.subarray(0, 4)), 'RIFF');
  assert.equal(file.length, 44 + 16);
  assert.equal(view.getUint32(24, true), 8000);
  const heard = Array.from({ length: 8 }, (_, i) => view.getInt16(44 + 2 * i, true));
  assert.deepEqual(heard.slice(0, 4), [11, 41, 104, 240]);
  assert.ok(heard[4] < heard[3] && heard[5] < 0 && Math.abs(heard[7] - heard[6]) < Math.abs(heard[6] - heard[5]), `${heard}`);
});
