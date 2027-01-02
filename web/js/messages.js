// Copies the voice messages out of the radio, and back into it after an update has erased them. Refit can do that since 2.2, over the COMM jack:
// patches/comm-main/hook.c has the other end, and says what a request looks like.
//
// A request never goes out before the radio has said that its firmware runs. To the bootloader, every byte is a key, and the 1 erases.
//
// port: as in bootloader.js. tests/page/comm_test.go lets this talk to the firmware itself.

import { crc16, Stall, Stopped } from './bootloader.js';

const ASKS = 'G90>', ANSWERS = [...'G90<'].map(c => c.charCodeAt(0)), HEADER = 16;
const NOT_NOW = 1, WRITING = 1, TAKES = 2048, GIVES = 1024;    // status, state, and bytes at once
const TRIES = 5, STALLS = 3, PATIENCE = 6000;                 // ms: for somebody who uses the messages at the radio
const EXIT = [0x32];

const MENU = /update fw|exit in/i, BOOTS = /complete!|reboot|xg bootloader|hit a key|abort boot/i, RUNS = /G90 V[\w.]+ Running|day\(s\)/;
const OFF = 4000, STARTED = 20_000, STRANGE = 5000;           // ms: a radio that is on says something every second; from its bootloader to its firmware; of unknown text

const wrong = (code, text) => Object.assign(new Error(text), { code });
const size = samples => (samples >> 1) + 3 >> 2 << 2;         // bytes: two samples each, in whole words

/** As the radio adds them up. */
export function sumOf(sound) {
  const words = new DataView(sound.buffer, sound.byteOffset, sound.byteLength);
  let sum = 0;
  for (let at = 0; at < sound.length; at += 4) sum = ((sum << 5 | sum >>> 27) ^ words.getUint32(at, true)) >>> 0;
  return sum;
}

export function request(what, message, at, more = 0, data = new Uint8Array()) {
  const made = new Uint8Array(HEADER + data.length), view = new DataView(made.buffer);
  made.set([...ASKS + what].map(c => c.charCodeAt(0)));
  made[5] = message;
  view.setUint16(6, data.length, true), view.setUint32(8, at, true), view.setUint16(12, more, true);
  made.set(data, HEADER);
  view.setUint16(14, checksum(made), true);
  return made;
}
const checksum = frame => crc16([...frame.subarray(0, 14), ...frame.subarray(HEADER)]);

/**
 *   on.state(name)           what it waits for: looks (for any radio), off (nothing is heard from it), starts (its bootloader is at work), again (it does
 *                            not answer: somebody has to turn it off and on)
 *   on.progress(done, all)   bytes
 *   on.text(text)            what the radio says
 *   stopped()                true = give up
 */
export class Messages {
  constructor(port, on, stopped = () => false) {
    Object.assign(this, { port, on, stopped, come: [], said: '', asked: 0 });
  }

  async hear(ms) {                                            // true if something has come
    if (this.stopped()) throw new Stopped();
    const bytes = await this.port.read(ms);
    this.come.push(...bytes);
    return bytes.length > 0;
  }
  async pause(ms) { for (const end = this.port.now() + ms; this.port.now() < end;) await this.hear(end - this.port.now()); }
  async send(bytes) {
    for (let stalls = 1; ; stalls++)
      try {
        return await this.port.write(bytes);
      } catch (error) {
        if (!(error instanceof Stall) || stalls === STALLS) throw error;
        this.on.text('\n[the USB cable took no more data, so the page opens it again]\n');
        await this.port.again();
      }
  }

  /** The next whole answer in what has come, or nothing. All that is not part of one is text. */
  answer() {
    for (;;) {
      const { come } = this;
      let at = 0;
      while (at < come.length && !ANSWERS.every((byte, i) => at + i >= come.length || come[at + i] === byte)) at++;
      if (at) this.tell(come.splice(0, at));
      if (come.length < HEADER) return null;
      const all = HEADER + (come[6] | come[7] << 8);
      if (all <= HEADER + TAKES && come.length < all) return null;
      const made = Uint8Array.from(come.slice(0, all)), view = new DataView(made.buffer);
      if (made.length === all && checksum(made) === view.getUint16(14, true)) {
        come.splice(0, all);
        return { what: String.fromCharCode(made[4]), message: made[5], at: view.getUint32(8, true), status: view.getUint16(12, true), data: made.slice(HEADER) };
      }
      this.tell(come.splice(0, 1));
    }
  }
  tell(bytes) {
    const text = String.fromCharCode(...bytes);
    this.said = (this.said + text).slice(-600);
    this.on.text(text);
  }

  async ask(what, message, at, { more = 0, data, tries = TRIES, ms = 1000 } = {}) {
    const bytes = request(what, message, at, more, data);
    for (let n = 0; n < tries; n++) {
      if (BOOTS.test(this.said)) throw wrong('silent', 'The radio started again in the middle.');
      await this.send(bytes);
      for (const end = this.port.now() + ms; this.port.now() < end;) {
        await this.hear(end - this.port.now());
        for (let answer; (answer = this.answer());)            // one that comes late is for something else
          if (answer.what === what && answer.message === message && answer.at === at) return answer;
      }
    }
    throw wrong('silent', 'The radio stopped answering.');
  }
  /** The same, and if somebody is at the radio, it waits a while for them. */
  async does(what, message, at, more) {
    for (const end = this.port.now() + PATIENCE; ;) {
      const answer = await this.ask(what, message, at, more);
      if (!answer.status) return answer.data;
      if (answer.status !== NOT_NOW) throw wrong('refused', 'The radio did not accept the data.');
      if (this.port.now() >= end) throw wrong('busy', 'The radio is in use. It must not transmit, record or play.');
      await this.pause(300);
    }
  }

  async look(tries) {
    const { data } = await this.ask('L', 0, ++this.asked, { tries, ms: 600 }), view = new DataView(data.buffer);
    return {
      state: data[1], chip: Array.from(data.subarray(4, 16), b => b.toString(16).padStart(2, '0')).join(''),
      messages: [16, 28, 40, 52].map(at => view.getUint32(at, true) ? { samples: view.getUint32(at, true), loudest: view.getUint32(at + 4, true), sum: view.getUint32(at + 8, true) } : null),
    };
  }

  /**
   * Waits until the firmware of the radio runs, and asks what it has: look(). Or "older", for one that cannot tell.
   *   sure       it can, so if it does not answer, something has gone wrong, and it has to start again
   *   starts     its bootloader is at work now
   *   patience   so many ms, and then it is "off". Without it, it waits for good
   * After an update the bootloader says for 5 s that it will start again, does so, and counts down for 5 s more.
   */
  async meet({ sure = false, starts = false, patience = Infinity } = {}) {
    const began = this.port.now();
    let heard = began, from = starts ? began : 0, strange = 0, tried = 0, state = '';              // from: when its bootloader has said something, or 0
    const say = name => { if (name !== state) this.on.state(state = name); };
    this.said = '';
    say(starts ? 'starts' : 'looks');
    for (;;) {
      const some = await this.hear(50), now = this.port.now();
      if (some) heard = now, this.answer();
      if (MENU.test(this.said)) {                              // somebody was here before. The firmware has to run
        await this.send(EXIT);
        await this.pause(300);
        this.said = '', from = now;
      } else if (BOOTS.test(this.said)) {
        this.said = '', from = now, strange = 0;
        say('starts');
      } else if (RUNS.test(this.said)) {
        from = 0;
        try {
          return await this.look(3);
        } catch (error) {
          if (error.code !== 'silent') throw error;
        }
        if (BOOTS.test(this.said)) continue;
        this.said = '', heard = this.port.now();               // after a request, Refit does not print its page for 3 s
        if (++tried > 1 && !sure) return 'older';
        if (tried > 1) say('again');
      } else if (this.said.length > 40 && !sure) {             // other firmware, or a bootloader that nobody has seen. It hears nothing from here
        if (now - (strange ||= now) > STRANGE) return 'older';
      }
      if (from ? now - from > STARTED : now - heard > OFF) from = 0, say('off');
      if (now - began > patience) return 'off';
    }
  }

  /** All that the radio has: for each of the four, { samples, loudest, sum, sound } or null. One that is damaged in there comes as it is: the radio plays
   *  it like that, too, and nobody is to lose the others for it. */
  async save({ messages }) {
    const all = messages.reduce((n, one) => n + (one ? size(one.samples) : 0), 0), saved = [];
    let done = 0;
    if (all) this.on.progress(0, all);
    for (const [n, one] of messages.entries()) {
      if (!one) { saved.push(null); continue; }
      const sound = new Uint8Array(size(one.samples));
      for (let tries = 1; ; tries++) {
        for (let at = 0; at < sound.length; at += TAKES) {
          const part = Math.min(TAKES, sound.length - at);
          sound.set(await this.does('G', n, at, { more: part }), at);
          if (tries === 1) this.on.progress(done += part, all);
        }
        if (sumOf(sound) === one.sum) break;
        if (tries < 2) continue;
        this.on.text(`\n[voice message ${n + 1} is damaged in the radio, and stays as it is]\n`);
        break;
      }
      saved.push({ ...one, sum: sumOf(sound), sound });
    }
    return saved;
  }

  /** Puts back what the radio does not have, and says which. A message that is there now stays: it is newer. */
  async restore(about, messages) {
    const missing = messages.flatMap((one, n) => one && !about.messages[n] ? [[n, one]] : []), all = missing.reduce((sum, [, one]) => sum + one.sound.length, 0);
    let done = 0;
    if (all) this.on.progress(0, all);
    for (const [n, one] of missing) {
      for (let at = 0; at < one.sound.length; at += GIVES) {
        const data = one.sound.subarray(at, at + GIVES);
        await this.does('P', n, at, { data });
        this.on.progress(done += data.length, all);
      }
      const keep = new DataView(new ArrayBuffer(12));
      [one.samples, one.loudest, one.sum].forEach((value, i) => keep.setUint32(4 * i, value, true));
      await this.ask('K', n, ++this.asked, { data: new Uint8Array(keep.buffer), ms: 3000 });       // "not now": it has begun, and the answer got lost
      let now;
      do await this.pause(250), now = await this.look(); while (now.state === WRITING);
      if (now.messages[n]?.sum !== one.sum) throw wrong('refused', `The radio could not write voice message ${n + 1}.`);
    }
    return missing.map(([n]) => n);
  }

  /** The main unit starts again, and its bootloader listens. False: it does not want to now. */
  async restart() {
    try {
      await this.does('B', 0, ++this.asked);
      return true;
    } catch (error) {
      if (error.code === 'busy' || error.code === 'silent') return false;
      throw error;
    }
  }
}

// ---- what somebody can listen to ----

const STEPS = [7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449,
  494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487,
  12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767], CHANGE = [-1, -1, -1, -1, 2, 4, 6, 8];
const limit = (x, low, high) => Math.min(high, Math.max(low, x));

/** A WAV file, 8 kHz and 16 bits. In the radio a sample has 4 bits: IMA ADPCM. */
export function wav({ samples, sound }) {
  const made = new DataView(new ArrayBuffer(44 + 2 * samples)), text = (at, s) => [...s].forEach((c, i) => made.setUint8(at + i, c.charCodeAt(0)));
  text(0, 'RIFF'), made.setUint32(4, 36 + 2 * samples, true), text(8, 'WAVEfmt '), made.setUint32(16, 16, true);
  made.setUint16(20, 1, true), made.setUint16(22, 1, true), made.setUint32(24, 8000, true), made.setUint32(28, 16000, true), made.setUint16(32, 2, true), made.setUint16(34, 16, true);
  text(36, 'data'), made.setUint32(40, 2 * samples, true);
  for (let n = 0, value = 0, index = 0; n < samples; n++) {
    const code = sound[n >> 1] >> 4 * (n & 1) & 15, step = STEPS[index];
    const by = (step >> 3) + (code & 4 ? step : 0) + (code & 2 ? step >> 1 : 0) + (code & 1 ? step >> 2 : 0);
    value = limit(value + (code & 8 ? -by : by), -32768, 32767), index = limit(index + CHANGE[code & 7], 0, 88);
    made.setInt16(44 + 2 * n, value, true);
  }
  return new Uint8Array(made.buffer);
}
