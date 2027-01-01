// A G90 with nothing but its two bootloaders, in simulated time: what they say, how long they take, and what can go wrong on the way.
import { crc16, Stall } from '../js/bootloader.js';

const BYTE = 10_000 / 115_200;                                 // ms on the line
const text = s => [...s].map(c => c.charCodeAt(0));

export class Radio {
  /** make: 'gd32' or 'stm32' for the main unit. repeats: what it answers to a block that it has already: 'ack' or 'nak'.
   *  patience: how long it waits for the next byte of a block, in ms. What the real one does in these two cases is not known. */
  constructor(unit, { make = 'gd32', repeats = 'ack', patience = 1000, faults = {} } = {}) {
    Object.assign(this, { unit, make, repeats, patience, faults, time: 0, line: [], plans: [], state: 'off', memory: [], next: 1, input: [], heard: [], menus: 0 });
  }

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
      Object.assign(this, { state: 'starting', input: [], next: 1, memory: [] });
      this.say(this.make === 'stm32' ? '\r\nXG Bootloader\r\n' : '\r\nXG Bootloader(v2.0)\r\nCopyright, build 2020\r\n');
      if (this.unit === 'head') return held ? this.menu() : (this.say('Normal boot...\r\n'), this.program());
      this.state = 'countdown';
      const on = this.start = {};
      for (let left = 5; left >= 0; left--)
        this.at(this.time + 1000 * (5 - left), () => {
          if (this.state !== 'countdown' || this.start !== on) return;
          if (left) this.say(left === 5 ? `Hit a key to abort ${this.make === 'stm32' ? 'bootting..' : 'booting...'} 5` : `\b${left}`);
          else this.program();
        });
    });
  }
  switchOff(ms) { this.at(ms, () => { Object.assign(this, { state: 'off', line: [], start: null }); }); }
  program() {                                                  // its firmware runs. The main unit prints a page of numbers every second
    this.state = 'program';
    const on = this.start = {};
    const page = () => {
      if (this.state !== 'program' || this.start !== on || this.unit === 'head') return;
      this.say('VDD: 13.8V  I: 0.52A  T: 31C\r\nFWD: 0.00  REV: 0.00\r\nWait FW file? C 1 1 1\r\n');
      this.at(this.time + 1000, page);
    };
    page();
  }
  menu() {
    this.state = 'menu';
    this.menus++;
    this.say('\r\n1.Update FW\r\n2.Exit\r\nExit in 20(s)');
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
    if (this.state !== 'receiving') return;
    if (this.time - this.last > this.patience) this.input = [];
    this.last = this.time;
    if (!this.input.length && byte === 0x04) {
      this.say([0x06], this.time + 1);
      this.state = 'done';
      if (!this.faults.silent) this.say('\r\nComplete!\r\n', this.time + 30);
      return;
    }
    if (!this.input.length && byte === 0x18) return void (this.state = 'hangs');
    if (!this.input.length && byte !== 0x02) return;
    this.input.push(byte);
    if (this.input.length === 1029) this.block(Uint8Array.from(this.input.splice(0)));
  }
  erase() {
    this.state = 'erasing';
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
