// Talks to the G90's bootloader. Both units have one, and it is never overwritten, so a transfer that fails can always be started again.
//
//   Main unit   for some seconds after power-on it says "Hit a key to abort booting", and any key opens its menu
//   Head unit   opens its menu if the volume knob is held in at power-on, else it says "Normal boot". In older radios, whose serial number does not start
//               with V, it does the same as the main unit, without the knob. So the page presses the key wherever it is asked for one
//   Both        "1.Update FW": the key 1 erases the old firmware ("Erasing..100%"). Then "Wait FW file", a C every second, XMODEM with blocks of
//               1024 bytes and a CRC, EOT, "Complete!"
//
// What is known about it comes from g90updatefw by Dale Farnsworth and from xg-flasher by He-no3opbc9l, who found that there are two makes of the main
// unit's bootloader. Both are licensed under the GPL, version 3, as this is. New here: replies that come late are never taken for the reply to the next
// block. In g90updatefw one of them uses up all ten tries, and then it says that it is done.
//
// port needs: read(ms) => Promise<Uint8Array>, what has come, or nothing after so long; write(bytes), which fails with a Stall if the cable does not take
// them in time; again(), which opens it anew; now() in ms. So time can be simulated.

const STX = 0x02, EOT = 0x04, ACK = 0x06, NAK = 0x15, CAN = 0x18, PAD = 0x1a;
export const BLOCK = 1024, TRIES = 10;
const FILLER = new Uint8Array(BLOCK + 5).fill(PAD);

const FAILED = /flash error|update error|system halted/i;     // the bootloader gives up, and hangs until power-off
const MENU = /update fw|exit in/i, COUNTDOWN = /hit a key|abort boot/i, ERASING = /erasing[.\s]*(\d+)\s*%/gi, WAITS = /wait fw file/i;
const KEY = [0x20], UPDATE = [0x31];
const SILENCE = 4000, RESTARTS = 6000;                        // ms: the radio has been switched off, and all begins anew; so long it may take to start again
const STARTS = /xg bootloader|normal boot|hit a key|abort boot|1\.\s*update fw/i;               // somebody has switched it off and on
const GONE = 5, STALLS = 3;                                   // so many blocks without any reply, or so many stalls of the cable in a row: give up

/** All errors here have a code, which is for the statistics. */
export class Stopped extends Error { constructor() { super('Stopped.'); this.code = 'stopped'; } }
/** The cable does not take any more data. Nothing but opening it again helps, or pulling it out of the computer. */
export class Stall extends Error { constructor() { super('The USB cable stopped taking data. Unplug it from the computer, and plug it in again.'); this.code = 'stalled'; } }
class Restarted extends Error {}                               // the radio, in the middle of a transfer
/** why: a sentence. The message also has what to do. */
export class RadioError extends Error { constructor(code, why) { super(`${why} ${AGAIN}`); this.code = code, this.why = why; } }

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
 *   on.state(name, percent)  stays: the main unit is complete, and does not start again by itself. Older ones do not.
 *                            waiting, restarting (by itself: nobody has to do anything), running (its firmware runs: it has to be switched off),
 *                            missed (head: the volume knob was not held),
 *                            erasing, writing, again (it sends the same block once more), finishing. If somebody switches the radio off and on in
 *                            the middle, all begins anew: waiting
 *   on.progress(done, all)   blocks
 *   on.text(text)            what the bootloader says, and in square brackets what went wrong
 *   stopped()                true = give up
 *   begins                   waiting, or restarting
 */
export async function flash(port, unit, file, on, stopped = () => false, begins = 'waiting') {
  const latin1 = new TextDecoder('latin1'), rest = [];
  let silent = 0, receives = false;                            // blocks since anything has come; the radio waits for blocks
  const hear = async ms => {                                   // text
    if (stopped()) throw new Stopped();
    const bytes = rest.length ? Uint8Array.from(rest.splice(0)) : await port.read(ms), text = latin1.decode(bytes);
    if (text) on.text(text);
    return text;
  };
  const failure = () => new RadioError('failed', 'The radio could not erase or write its memory.');
  for (;;)
    try {
      receives = false;
      await openMenuAndErase();
      receives = true;
      await sendAll();
      return await finish();
    } catch (error) {
      if (error instanceof Restarted) {                        // what it has said so far is in rest
        on.text('\n[the radio has started again]\n');
        begins = 'waiting';
        continue;
      }
      if (error instanceof Stopped && receives) await port.write([CAN, CAN, CAN]).catch(() => {});
      throw error;
    }

  function giveUp() {                                          // if somebody wants to
    if (stopped()) throw new Stopped();
  }
  async function send(bytes) {
    for (let stalls = 1; ; stalls++)
      try {
        return await port.write(bytes);
      } catch (error) {
        if (!(error instanceof Stall) || stalls === STALLS) throw error;
        giveUp();
        on.text('\n[the USB cable took no more data, so the page opens it again]\n');
        await port.again();
        if (bytes.length > 1) await quiet(1500);               // the radio has a part of the block. It gets tired of waiting for the rest
      }
  }

  async function openMenuAndErase() {
    let said = '', state = '', heard = port.now(), asked = -1e9, chose = -1e9, talks = false, chatter = 0, since = 0, erased = false, idle = begins;
    const say = (name, percent) => { if (name + percent !== state) on.state(name, percent); state = name + percent; }, until = heard + RESTARTS;
    say(idle);
    for (;;) {
      if (idle === 'restarting' && port.now() > until) say(idle = 'waiting');                // it has gone off instead
      const text = await hear(50), now = port.now();
      if (text) {
        said = (said + text).slice(-800);
        heard = now;
      } else if (now - heard > SILENCE && (said || talks)) {
        said = '', talks = false, chatter = 0, erased = false;
        if (idle !== 'restarting') say(idle = 'waiting');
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
        say(idle === 'restarting' ? idle : 'waiting');
        if (now - chose > 1500) {
          await send(UPDATE);
          chose = now, said = '';
        }
      } else if (COUNTDOWN.test(said)) {
        talks = true;
        if (now - asked > 300) await send(KEY), asked = now;
      } else if (unit === 'head' && /normal boot/i.test(said)) {
        said = '';
        say('missed');
      } else if (text) {
        if (!chatter) since = now;
        chatter += text.length;
        if (!talks && chatter > 40 && now - since > 1500) say('running');   // more than what a bootloader says before its countdown
      } else if (unit === 'main' && !talks && now - asked > 150) {
        await send(KEY);                                       // its countdown may begin at any moment. A head that runs takes bytes for CAT
        asked = now;
      }
    }
  }

  async function answer(ms) {                                  // ACK, NAK or CAN, or 0 after so long. Anything else is skipped: a late C, or text
    let skipped = '';
    for (const end = port.now() + ms; ;) {
      giveUp();
      const bytes = rest.length ? rest.splice(0) : [...await port.read(Math.min(250, Math.max(0, end - port.now())))];
      if (bytes.length) silent = 0;
      const at = bytes.findIndex(byte => byte === ACK || byte === NAK || byte === CAN);
      skipped += latin1.decode(Uint8Array.from(at < 0 ? bytes : bytes.slice(0, at)));
      if (at >= 0) rest.push(...bytes.slice(at + 1));
      restarted(skipped);
      if (at >= 0 || port.now() >= end) {
        if (/[^C\s\0]/.test(skipped)) on.text(skipped);
        if (FAILED.test(skipped)) throw failure();
        return at >= 0 ? bytes[at] : 0;
      }
    }
  }
  async function quiet(ms) {                                   // until nothing has come for so long, or too much. Returns what did
    let text = latin1.decode(Uint8Array.from(rest.splice(0)));
    for (const end = port.now() + 4 * ms; ;) {
      giveUp();
      const bytes = await port.read(ms);
      if (bytes.length) silent = 0;
      text += latin1.decode(bytes);
      restarted(text);
      if (!bytes.length || port.now() >= end) return text;
    }
  }
  function restarted(text) {
    const at = text.search(STARTS);
    if (at < 0) return;
    rest.unshift(...[...text.slice(at)].map(c => c.charCodeAt(0)));
    throw new Restarted();
  }
  async function reason() {                                    // it has cancelled: does it say why?
    const text = await quiet(600);
    on.text(text);
    return FAILED.test(text) ? failure() : new RadioError('cancelled', 'The radio canceled the transfer.');
  }

  async function sendAll() {
    const all = Math.ceil(file.length / BLOCK);
    on.state('writing', 0);
    await quiet(20);
    for (let n = 0; n < all; n++) {
      const block = packet(n + 1, file.subarray(n * BLOCK, (n + 1) * BLOCK));
      for (let tries = 1; ; tries++) {
        if (tries > 1) on.state('again'), on.text(`\n[block ${n + 1} of ${all}: try ${tries}]\n`);
        giveUp();
        if (tries > 3) await send(FILLER), await quiet(300);   // if it does not, this is the rest. Nothing in it looks like the beginning of another block
        await send(block);
        silent++;
        const reply = await answer(3000);
        if (reply === ACK) {
          if (tries > 1) await quiet(100);                     // the reply to an earlier copy may still come, and it is not for the next block
          break;
        }
        if (reply === CAN) throw await reason();
        if (silent === GONE) throw new RadioError('silent', 'The radio stopped answering.');
        if (tries === TRIES) throw new RadioError('refused', `The radio did not accept block ${n + 1} of ${all}.`);
        await quiet(300);                                      // and it may be in the middle of something: let it finish
      }
      on.progress(n + 1, all);
    }
  }

  async function finish() {
    on.state('finishing');
    let reply = 0;
    for (let tries = 0; tries < TRIES && reply !== ACK; tries++) {
      await send([EOT]);
      reply = await answer(1000);
      if (reply === CAN) throw await reason();
    }
    if (reply !== ACK) throw new RadioError('unfinished', 'The radio did not confirm the end of the transfer.');
    let said = '';
    for (const end = port.now() + 5000; port.now() < end && !/complete/i.test(said);) {
      said += await hear(200);
      if (FAILED.test(said)) throw failure();
    }
    const complete = /complete/i.test(said);
    for (const end = port.now() + 300; complete && port.now() < end && !/reboot|execute/i.test(said);) said += await hear(50);
    if (/please reboot/i.test(said)) on.state('stays');
    return complete;
  }
}
