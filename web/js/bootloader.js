// Talks to the G90's bootloader. Both units have one, and it is never overwritten, so a transfer that fails can always be started again.
//
//   Main unit   for some seconds after power-on it says "Hit a key to abort booting", and any key opens its menu
//   Head unit   opens its menu if the volume knob is held in at power-on, else it says "Normal boot"
//   Both        "1.Update FW": the key 1 erases the old firmware ("Erasing..100%"). Then "Wait FW file", a C every second, XMODEM with blocks of
//               1024 bytes and a CRC, EOT, "Complete!"
//
// What is known about it comes from g90updatefw by Dale Farnsworth and from xg-flasher by He-no3opbc9l, who found that there are two makes of the main
// unit's bootloader. Both are licensed under the GPL, version 3, as this is. New here: replies that come late are never taken for the reply to the next
// block. In g90updatefw one of them uses up all ten tries, and then it says that it is done.
//
// port needs: read(ms) => Promise<Uint8Array>, what has come, or nothing after so long; write(bytes); now() in ms. So time can be simulated.

const STX = 0x02, EOT = 0x04, ACK = 0x06, NAK = 0x15, CAN = 0x18, PAD = 0x1a;
export const BLOCK = 1024, TRIES = 10;

const FAILED = /flash error|update error|system halted/i;     // the bootloader gives up, and hangs until power-off
const MENU = /update fw|exit in/i, COUNTDOWN = /hit a key|abort boot/i, ERASING = /erasing[.\s]*(\d+)\s*%/gi, WAITS = /wait fw file/i;
const KEY = [0x20], UPDATE = [0x31];
const SILENCE = 4000;                                         // ms: the radio has been switched off, and all begins anew

export class Stopped extends Error { constructor() { super('Stopped.'); } }
export class RadioError extends Error { constructor(code, message) { super(message); this.code = code; } }

const table = Uint16Array.from({ length: 256 }, (_, n) => {
  let crc = n << 8;
  for (let i = 0; i < 8; i++) crc = crc & 0x8000 ? crc << 1 ^ 0x1021 : crc << 1;
  return crc;
});
export function crc16(bytes) {
  let crc = 0;
  for (const byte of bytes) crc = (crc << 8 ^ table[crc >> 8 ^ byte]) & 0xffff;
  return crc;
}
export function packet(number, data) {
  const made = new Uint8Array(BLOCK + 5).fill(PAD);
  made.set([STX, number & 255, ~number & 255]);
  made.set(data, 3);
  const crc = crc16(made.subarray(3, 3 + BLOCK));
  made.set([crc >> 8, crc & 255], 3 + BLOCK);
  return made;
}

/* The old firmware is erased, so POWER cannot turn off the radio any more. */
const AGAIN = 'Disconnect the DC power cable, wait 5 seconds, and connect it again. Then flash this unit again.';

/**
 * Flashes one unit, from the wait for its bootloader to "Complete!". Returns whether that came.
 *   on.state(name, percent)  waiting, running (its firmware runs: it has to be switched off), missed (head: the volume knob was not held),
 *                            erasing, writing, finishing
 *   on.progress(done, all)   blocks
 *   on.text(text)            what the bootloader says
 *   stopped()                true = give up
 */
export async function flash(port, unit, file, on, stopped = () => false) {
  const latin1 = new TextDecoder('latin1'), rest = [];
  const hear = async ms => {                                   // text
    if (stopped()) throw new Stopped();
    const bytes = rest.length ? Uint8Array.from(rest.splice(0)) : await port.read(ms), text = latin1.decode(bytes);
    if (text) on.text(text);
    return text;
  };
  const failure = () => new RadioError('failed', `The radio could not erase or write its memory. ${AGAIN}`);
  await openMenuAndErase();
  await sendAll();
  return await finish();

  async function openMenuAndErase() {
    let said = '', state = '', heard = port.now(), asked = -1e9, chose = -1e9, talks = false, chatter = 0, since = 0, erased = false;
    const say = (name, percent) => { if (name + percent !== state) on.state(name, percent); state = name + percent; };
    say('waiting');
    for (;;) {
      const text = await hear(50), now = port.now();
      if (text) {
        said = (said + text).slice(-800);
        heard = now;
      } else if (now - heard > SILENCE && (said || talks)) {
        said = '', talks = false, chatter = 0, erased = false;
        say('waiting');
      }
      if (talks && FAILED.test(said)) throw failure();
      const percents = [...said.matchAll(ERASING)];
      if (percents.length) {
        talks = true;
        say('erasing', +percents.at(-1)[1]);
        erased ||= +percents.at(-1)[1] === 100;
        const waits = said.match(WAITS);                       // only behind the erasing: a running program may say anything
        if (erased && waits && said.slice(waits.index + waits[0].length).includes('C')) return;
      } else if (MENU.test(said)) {
        talks = true;
        say('waiting');
        if (now - chose > 1500) {
          await port.write(UPDATE);
          chose = now, said = '';
        }
      } else if (unit === 'main' && COUNTDOWN.test(said)) {
        talks = true;
        if (now - asked > 300) await port.write(KEY), asked = now;
      } else if (unit === 'head' && /normal boot/i.test(said)) {
        said = '';
        say('missed');
      } else if (text) {
        if (!chatter) since = now;
        chatter += text.length;
        if (!talks && chatter > 40 && now - since > 1500) say('running');   // more than what a bootloader says before its countdown
      } else if (unit === 'main' && !talks && now - asked > 150) {
        await port.write(KEY);                                 // its countdown may begin at any moment
        asked = now;
      }
    }
  }

  async function answer(ms) {                                  // ACK, NAK or CAN, or 0 after so long. Anything else is skipped: a late C, or text
    let skipped = '';
    for (const end = port.now() + ms; ;) {
      const bytes = rest.length ? rest.splice(0) : [...await port.read(Math.max(0, end - port.now()))];
      const at = bytes.findIndex(byte => byte === ACK || byte === NAK || byte === CAN);
      skipped += latin1.decode(Uint8Array.from(at < 0 ? bytes : bytes.slice(0, at)));
      if (at >= 0) rest.push(...bytes.slice(at + 1));
      if (at >= 0 || port.now() >= end) {
        if (/[^C\s\0]/.test(skipped)) on.text(skipped);
        if (FAILED.test(skipped)) throw failure();
        return at >= 0 ? bytes[at] : 0;
      }
    }
  }
  async function quiet(ms) {                                   // until nothing has come for so long. Returns what did
    let text = '';
    for (rest.length = 0; ;) {
      const bytes = await port.read(ms);
      if (!bytes.length) return text;
      text += latin1.decode(bytes);
    }
  }
  async function reason() {                                    // it has cancelled: does it say why?
    const text = latin1.decode(Uint8Array.from(rest)) + await quiet(600);
    on.text(text);
    return FAILED.test(text) ? failure() : new RadioError('cancelled', `The radio canceled the transfer. ${AGAIN}`);
  }

  async function sendAll() {
    const all = Math.ceil(file.length / BLOCK);
    on.state('writing', 0);
    await quiet(20);
    for (let n = 0; n < all; n++) {
      const block = packet(n + 1, file.subarray(n * BLOCK, (n + 1) * BLOCK));
      for (let tries = 1; ; tries++) {
        if (stopped()) {
          await port.write([CAN, CAN, CAN]);
          throw new Stopped();
        }
        await port.write(block);
        const reply = await answer(3000);
        if (reply === ACK) {
          if (tries > 1) await quiet(100);                     // the reply to an earlier copy may still come, and it is not for the next block
          break;
        }
        if (reply === CAN) throw await reason();
        if (tries === TRIES) throw new RadioError('refused', `The radio did not accept block ${n + 1} of ${all}. ${AGAIN}`);
        await quiet(300);                                      // and it may be in the middle of something: let it finish
      }
      on.progress(n + 1, all);
    }
  }

  async function finish() {
    on.state('finishing');
    let reply = 0;
    for (let tries = 0; tries < TRIES && reply !== ACK; tries++) {
      await port.write([EOT]);
      reply = await answer(1000);
      if (reply === CAN) throw await reason();
    }
    if (reply !== ACK) throw new RadioError('unfinished', `The radio did not confirm the end of the transfer. ${AGAIN}`);
    let said = '';
    for (const end = port.now() + 5000; port.now() < end && !/complete/i.test(said);) {
      said += await hear(200);
      if (FAILED.test(said)) throw failure();
    }
    return /complete/i.test(said);
  }
}
