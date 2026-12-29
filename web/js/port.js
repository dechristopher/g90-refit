// The serial port of the browser, as bootloader.js wants it.

const LINE_ERRORS = new Set(['BreakError', 'FramingError', 'ParityError', 'BufferOverrunError']);             // the line was quiet or noisy for a moment

export const canFlash = () => 'serial' in navigator;

export class Port {
  /** Asks which one, or takes the only one that this page has been allowed to use before. */
  static async choose() {
    return await navigator.serial.requestPort();
  }
  static async known() {
    const ports = canFlash() ? (await navigator.serial.getPorts()).filter(port => port.getInfo().usbVendorId) : [];
    return ports.length === 1 ? ports[0] : null;
  }

  constructor(port) {
    this.port = port;
    this.came = [];
    this.error = null;
  }

  async open() {
    await this.port.open({ baudRate: 115_200, bufferSize: 8192 });
    this.writer = this.port.writable.getWriter();
    this.listening = this.listen();
  }

  async listen() {
    try {
      while (this.port.readable) {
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
      throw new Error('The USB cable was disconnected.');
    } catch (error) {
      this.error = error.name === 'NetworkError' ? new Error('The USB cable was disconnected.') : error;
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
    await this.writer.write(Uint8Array.from(bytes));
  }

  async close() {
    await this.reader?.cancel().catch(() => {});
    await this.listening;
    this.writer?.releaseLock();
    await this.port.close().catch(() => {});
  }
}
