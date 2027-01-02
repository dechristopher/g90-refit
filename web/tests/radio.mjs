// A G90 with nothing but its two bootloaders, in simulated time: what they say, how long they take, and what can go wrong on the way.
import { crc16, Stall } from '../js/bootloader.js';
import { request, sumOf } from '../js/messages.js';

const BYTE = 10_000 / 115_200;                                 // ms on the line
const text = s => [...s].map(c => c.charCodeAt(0));

/** A message of so many samples, as the radio keeps it. */
export function voice(samples, seed = 1) {
  const sound = Uint8Array.from({ length: (samples >> 1) + 3 >> 2 << 2 }, (_, i) => i * seed * 31 + (i >> 7) & 255);
  return { samples, loudest: 9000 + seed, sum: sumOf(sound), sound };
}

export class Radio {
  /** make: 'gd32' for a radio whose serial number starts with V, 'stm32' for an older one, as the screenshots in Xiegu's and its dealers' instructions show it.
   *  asks: its words while it counts down. repeats: what it answers to a block that it has already: 'ack' or 'nak'.
   *  patience: how long it waits for the next byte of a block, in ms. What the real one does in these two cases is not known.
   *  voices: the four messages of a Refit that can send them, or nothing for any other firmware. gets: what is flashed into it can do that.
   *  stock: any other firmware is V1.81, or 2.0 and 2.1, which say the same. Else it is one that says the worst it can.
   *  faults, besides those of blocks: mute: so many requests get no answer; mutes: this one never gets any; drops: the power goes off when it starts again; hangs: it
   *  does not start again after an update. */
  constructor(unit, { make = 'gd32', repeats = 'ack', patience = 1000, faults = {}, voices, gets = false, stock = false, chip = 7, asks } = {}) {
    Object.assign(this, { unit, make, asks, repeats, patience, faults, voices, gets, stock, chip, time: 0, line: [], plans: [], state: 'off', memory: [], next: 1, input: [], heard: [], menus: 0, asked: [], room: new Uint8Array(60_000), writes: 0, bare: false });
  }

  get old() { return this.make === 'stm32'; }
  now() { return this.time; }
  at(ms, what) { this.plans.push([ms, what]), this.plans.sort((a, b) => a[0] - b[0]); }
  say(bytes, ms = this.time) {
    let at = Math.max(ms, this.line.at(-1)?.[0] ?? 0);
    for (const byte of typeof bytes === 'string' ? text(bytes) : bytes) this.line.push([at += BYTE, byte]);
  }
  pass(until) {                                                // time goes on, and what is planned for it happens
    while (this.plans.length && this.plans[0][0] <= until) {
      const [ms, what] = this.plans.shift();
      this.time = Math.max(this.time, ms);
      what();
    }
    this.time = Math.max(this.time, until);
  }

  async read(ms) {
    if (this.gone) throw new Error('The cable is gone.');
    for (const end = this.time + ms; ;) {
      const due = Math.min(this.line[0]?.[0] ?? Infinity, this.plans[0]?.[0] ?? Infinity);
      if (this.line.length && this.line[0][0] <= this.time) break;
      if (due > end) return this.pass(end), new Uint8Array();
      this.pass(due);
    }
    const count = this.line.findIndex(([at]) => at > this.time);
    return Uint8Array.from(this.line.splice(0, count < 0 ? this.line.length : count), ([, byte]) => byte);
  }
  async write(bytes) {
    if (this.gone) throw new Error('The cable is gone.');
    const stall = bytes.length > 99 && this.state === 'receiving' && this.faults[this.next]?.stall;
    if (this.stalled || stall && !stall.used) {                // the cable takes so many bytes of this block, and then nothing until it is opened again
      if (!this.stalled) this.stalled = true, stall.used = !stall.always, bytes.slice(0, stall.after).forEach(byte => this.hear(byte));
      this.pass(this.time + 3000);
      throw new Stall();
    }
    this.pass(this.time + bytes.length * BYTE);
    const noise = bytes.length > 99 && this.state === 'receiving' && this.faults[this.next];
    if (noise?.drops && !noise.used) noise.used = true, bytes = [...bytes].toSpliced(200, noise.drops).slice(0, 1029 - noise.drops);
    for (const byte of bytes) this.hear(byte);
  }

  async again() { this.stalled = false, this.opened = (this.opened ?? 0) + 1; }

  // ---- the person at the radio ----

  switchOn(ms, { held = false } = {}) {
    this.at(ms, () => {
      Object.assign(this, { state: 'starting', input: [], next: 1, writes: 0 });
      this.say(this.old ? '\xee\xc5\xb9\xb20\xc7@(\r\n' : '\r\nXG Bootloader(v2.0)\r\nCopyright, build 2020\r\n');               // noise, while its supply comes up
      if (this.unit === 'head' && !this.old) return held ? this.menu() : (this.say('Normal boot...\r\n'), this.program());
      this.state = 'countdown';
      const on = this.start = {};
      for (let left = 5; left >= 0; left--)
        this.at(this.time + 1000 * (5 - left), () => {
          if (this.state !== 'countdown' || this.start !== on) return;
          if (left) this.say(`\r${this.asks ?? (this.old ? 'Hit a key to abort bootting..' : 'Hit a key to abort booting...')} ${left}`);           // the whole line, each second
          else this.program();
        });
    });
  }
  switchOff(ms) { this.at(ms, () => { Object.assign(this, { state: 'off', line: [], start: null }); }); }
  /** It has been on for so long that its firmware runs. */
  isOn() { this.at(0, () => this.program()); return this; }
  program() {                                                  // its firmware runs. The main unit prints a page every second
    if (this.bare) return void (this.state = 'hangs');
    Object.assign(this, { state: 'program', input: [] });
    const on = this.start = {};
    const page = () => {
      if (this.state !== 'program' || this.start !== on || this.unit === 'head') return;
      if (this.voices && this.time - (this.talked ?? -1e9) < 3000) {}                      // Refit is quiet then
      else if (this.voices) this.say('\rG90 V2.2 Running,   0 day(s), 00:00:07\r\nALC: 0.000000');
      else if (this.stock) this.say('\rG90 V1.81 Running,   0 day(s), 00:00:07\r\nALC: 0.000000');
      else this.say('VDD: 13.8V  I: 0.52A  T: 31C\r\nFWD: 0.00  REV: 0.00\r\nWait FW file? C 1 1 1\r\n');         // the text of its bootloader
      this.at(this.time + 1000, page);
    };
    this.at(this.time + 400, page);
  }

  /** What patches/comm-main does with a byte. */
  request(byte) {
    const { input } = this;
    input.push(byte);
    while (input.length && !'G90>'.split('').every((c, i) => i >= input.length || input[i] === c.charCodeAt(0))) input.shift();
    const length = input[6] | input[7] << 8;
    if (input.length < 16 || input.length < 16 + length) return;
    const all = Uint8Array.from(input.splice(0, 16 + length)), view = new DataView(all.buffer), what = String.fromCharCode(all[4]), message = all[5], at = view.getUint32(8, true), more = view.getUint16(12, true);
    const data = all.slice(16), same = request(what, message, at, more, data);
    if (!all.every((one, i) => one === same[i])) return;
    this.asked.push(what), this.talked = this.time;
    if (this.faults.mute > 0) return void this.faults.mute--;
    if (this.faults.mutes === what) return;
    const there = this.voices[message];
    let status = 0, out = new Uint8Array();
    if (this.inUse && 'PKB'.includes(what)) status = this.inUse-- && 1;
    else if (what === 'L') {
      const about = new DataView(new ArrayBuffer(64));
      about.setUint8(0, 1), about.setUint8(1, this.writes > this.time ? 1 : 0), about.setUint32(4, this.chip, true);
      this.voices.forEach((one, n) => one && [one.samples, one.loudest, one.sum].forEach((value, i) => about.setUint32(16 + 12 * n + 4 * i, value, true)));
      out = new Uint8Array(about.buffer);
    } else if (what === 'G') {
      if (there && at + more <= there.sound.length) out = there.sound.slice(at, at + more);
      else status = 2;
    } else if (what === 'P') this.room.set(data, at);
    else if (what === 'K') {
      const [samples, loudest, sum] = [0, 4, 8].map(i => new DataView(data.buffer).getUint32(i, true)), sound = this.room.slice(0, (samples >> 1) + 3 >> 2 << 2);
      if (sumOf(sound) !== sum) status = 2;
      else if (this.writes > this.time) status = 1;
      else this.writes = this.time + 700, this.at(this.writes, () => { if (!this.faults.worn) this.voices[message] = { samples, loudest, sum, sound }; });
    } else if (what === 'B') this.at(this.time + 20, () => { this.state = 'off', this.start = null; if (!this.faults.drops) this.switchOn(this.time + 50); });
    const answer = request(what, message, at, status, out);
    answer[3] = '<'.charCodeAt(0);
    new DataView(answer.buffer).setUint16(14, crc16([...answer.subarray(0, 14), ...out]), true);
    if (this.faults.noise?.delete(this.asked.length)) answer[answer.length - 1] ^= 16;
    this.say(answer, this.time + 8);
  }
  menu() {
    this.state = 'menu';
    this.menus++;
    this.say(this.old ? '\r\nXG Bootloader\r\n1.Update FW\r\n2.Exit\r\n' : '\r\n1.Update FW\r\n2.Exit\r\nExit in 20(s)');
  }

  // ---- the bootloader ----

  hear(byte) {
    this.heard.push(byte);
    if (this.state === 'countdown') return void this.at(this.time + 20, () => { if (this.state === 'countdown') this.menu(); });
    if (this.state === 'menu') {
      if (byte === 0x31) this.erase();
      else if (byte === 0x32) this.program();
      return;
    }
    if (this.state === 'program' && this.voices) return this.request(byte);
    if (this.state !== 'receiving') return;
    if (this.time - this.last > this.patience) this.input = [];
    this.last = this.time;
    if (!this.input.length && byte === 0x04) {
      this.say([0x06], this.time + 1);
      this.state = 'done';
      this.bare = false, this.voices = this.gets ? [null, null, null, null] : undefined;
      if (this.unit === 'head') return void (this.faults.silent || this.say('\r\nComplete! Execute user code...\r\n', this.time + 30));
      if (this.old) return void (this.faults.silent || this.say('\r\nComplete!\r\nPlease reboot your rig.\r\n', this.time + 30));         // and there it stays
      const end = this.time;
      for (let left = 5; left && !this.faults.silent; left--) this.at(end + 1000 * (5 - left), () => this.state === 'done' && this.say(`${left === 5 ? '\r\n' : '\r'}Complete!Reboot in... ${left}`, this.time + 30));
      if (!this.faults.hangs) this.at(end + 5000, () => this.state === 'done' && this.switchOn(this.time + 600));
      return;
    }
    if (!this.input.length && byte === 0x18) return void (this.state = 'hangs');
    if (!this.input.length && byte !== 0x02) return;
    this.input.push(byte);
    if (this.input.length === 1029) this.block(Uint8Array.from(this.input.splice(0)));
  }
  erase() {
    Object.assign(this, { state: 'erasing', memory: [], voices: undefined, bare: true });
    for (let i = 0; i <= 10; i++) this.at(this.time + 300 * i, () => this.state === 'erasing' && this.say(`\rErasing..${10 * i}%`));
    this.at(this.time + 3100, () => {
      if (this.faults.erase) return this.say('\r\nFlash error!..40%\r\nPlease reboot rig and try again.'), void (this.state = 'hangs');
      this.state = 'receiving';
      this.say('\r\nWait FW file...\r\n');
      const ask = () => { if (this.state === 'receiving' && this.next === 1 && !this.input.length) this.say('C'), this.at(this.time + 1000, ask); };
      ask();
    });
  }
  block(bytes) {
    const n = this.next, fault = this.faults[n], once = fault && !fault.used;
    if (once) fault.used = true;
    if (fault?.always || once) {
      if (fault.unplug) return void (this.gone = true);
      if (fault.noise) bytes[500] ^= 4;
      if (fault.error) return this.say([0x18, 0x18]), this.say('\r\nFlash error!..\r\nPlease reboot rig and try again.'), void (this.state = 'hangs');
      if (fault.before) this.say(fault.before);
    }
    const good = bytes[1] + bytes[2] === 255 && crc16(bytes.subarray(3, 1027)) === (bytes[1027] << 8 | bytes[1028]);
    let reply = 0x15;
    if (good && bytes[1] === (n & 255)) this.memory.push(...bytes.subarray(3, 1027)), this.next++, reply = 0x06;
    else if (good && bytes[1] === (n - 1 & 255) && this.repeats === 'ack') reply = 0x06;
    if (once && fault.lost) return;
    this.say([reply], this.time + 12 + (once && fault.late || 0));
  }
}
