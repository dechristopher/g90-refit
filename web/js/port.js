// The serial port of the browser, as bootloader.js wants it. Nothing here waits for good: a cable, its driver or the browser can stall, and then no
// promise of theirs ever ends.

import { Stall } from './bootloader.js';

const LINE_ERRORS = new Set(['BreakError', 'FramingError', 'ParityError', 'BufferOverrunError']);             // the line was quiet or noisy for a moment

const TAKES = 3000, LETS_GO = 2000;                           // ms: a block takes 90 to get through; for each step of closing
const gone = () => Object.assign(new Error('The USB cable was disconnected.'), { code: 'unplugged' });
const within = (ms, promise, late) => {
  let timer;
  return Promise.race([promise, new Promise((_, no) => { timer = setTimeout(() => no(late), ms); })]).finally(() => clearTimeout(timer));
};

export const canFlash = () => 'serial' in navigator;

export class Port {
  /** Asks which one, or takes the one from before, or the only one that this page has been allowed to use. */
  static async choose() {
    return await navigator.serial.requestPort();
  }
  static async known(before) {
    const ports = canFlash() ? (await navigator.serial.getPorts()).filter(port => port.getInfo().usbVendorId) : [];
    return ports.includes(before) ? before : ports.length === 1 ? ports[0] : null;
  }

  constructor(port) {
    this.port = port;
    this.came = [];
    this.error = null;
  }

  async open() {
    await this.port.open({ baudRate: 115_200, bufferSize: 8192 });
    this.closing = false;
    this.writer = this.port.writable.getWriter();
    this.listening = this.listen();
  }

  async listen() {
    try {
      while (this.port.readable && !this.closing) {
        this.reader = this.port.readable.getReader();
        try {
          for (;;) {
            const { value, done } = await this.reader.read();
            if (done) return;
            this.came.push(value);
            this.wake?.();
          }
        } catch (error) {                                      // a radio that is switched off pulls the line down. The port goes on after that
          if (!LINE_ERRORS.has(error.name)) throw error;
        } finally {
          this.reader.releaseLock();
        }
      }
      if (this.closing) return;
      throw gone();
    } catch (error) {
      this.error = error.name === 'NetworkError' ? gone() : error;
      this.wake?.();
    }
  }

  now() { return performance.now(); }

  async read(ms) {
    if (!this.came.length && !this.error && ms > 0)
      await new Promise(resolve => {
        const timer = setTimeout(resolve, ms);
        this.wake = () => { clearTimeout(timer), resolve(); };
      });
    this.wake = null;
    if (!this.came.length) {
      if (this.error) throw this.error;
      return new Uint8Array();
    }
    const parts = this.came.splice(0), all = new Uint8Array(parts.reduce((n, part) => n + part.length, 0));
    let at = 0;
    for (const part of parts) all.set(part, at), at += part.length;
    return all;
  }

  async write(bytes) {
    if (this.error) throw this.error;
    try {
      await within(TAKES, this.writer.write(Uint8Array.from(bytes)), new Stall());
    } catch (error) {
      throw error instanceof Stall ? error : this.error ?? gone();
    }
  }

  async close() {
    this.closing = true;
    for (const step of [() => this.writer?.abort(), () => this.reader?.cancel(), () => this.listening, () => this.writer?.releaseLock(), () => this.port.close()])
      try {
        await within(LETS_GO, step());
      } catch {}                                               // abort: what the cable has not taken does not count any more
  }
  async again() {
    await this.close();
    this.came = [], this.error = null;
    try {
      await this.open();
    } catch {
      throw this.error = new Stall();
    }
  }
}
