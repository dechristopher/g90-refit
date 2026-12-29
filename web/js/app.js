// The page: which files, then the main unit, then the head, and the little screen that goes along.

import { BLOCK, flash, RadioError, Stopped } from './bootloader.js';
import { back, front, side } from './drawings.js';
import { Lcd } from './lcd.js';
import { canFlash, Port } from './port.js';
import { putTogether, UNITS, whatIs } from './refit.js';
import { keep, kept } from './store.js';
import { firmwareIn } from './zip.js';

const $ = id => document.getElementById(id);
const lcd = new Lcd($('lcd'));
const SOURCE = 'https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25';

let release = null, goal = 'refit', step = 'files', busy = false, stop = false, port = null;
const stock = {}, own = {}, flashed = {};                      // unit: { name, bytes }; what is to go in, if it is somebody's own; unit: true
const chosen = () => goal === 'own' ? own : stock;

// ---- words ----

const FILES = {
  refit: ['Install Refit', `Refit is a patch. Your browser applies it to Xiegu's own firmware, so it needs their V1.81 once. <a href="${SOURCE}" target="_blank" rel="noopener">Download it from xiegu.eu</a>.`],
  stock: ['Go back to stock', `This puts Xiegu's V1.81 back into your radio, as it came from them. <a href="${SOURCE}" target="_blank" rel="noopener">Download it from xiegu.eu</a> if this browser does not have it yet.`],
  own: ['Flash your own files', 'For builds of your own, and for other versions of Xiegu\'s firmware. One file is enough.'],
};
const TODO = {
  main: ['Switch the radio off and unplug its DC power.', 'Plug the USB cable into <b>COMM</b> on the back.', 'Click Start.', 'Plug the DC power in again and press <b>POWER</b>.'],
  head: ['Switch the radio off and unplug its DC power.', 'Move the cable to the <b>lower jack</b> on the left side of the head.', 'Click Start.',
    'Plug the DC power in again. Hold the <b>VOL knob</b> in and press <b>POWER</b>. Let go when this page says that it erases.'],
};
const NOW = {
  main: { waiting: 'Waiting for the radio. Plug the DC power in and press POWER.' },
  head: { waiting: 'Waiting for the radio. Plug the DC power in, hold the VOL knob in and press POWER.', missed: 'The radio started as usual. Switch it off, hold the VOL knob in, and press POWER again.' },
  running: 'The radio is on. Switch it off, unplug the DC power, wait a moment, and start it again.',
};
const dark = { main: 'The radio may blink COMM LOST meanwhile. That is normal.', head: 'The screen of the radio stays dark meanwhile. That is normal.' };

// ---- the page ----

function render() {
  for (const name of ['files', 'done']) $(`step-${name}`).hidden = step !== name;
  $('step-unit').hidden = !UNITS[step];
  const order = ['files', 'main', 'head', 'done'];
  for (const key of $('keys').children) {
    key.classList.toggle('on', key.dataset.step === step);
    key.classList.toggle('past', order.indexOf(key.dataset.step) < order.indexOf(step) && (key.dataset.step === 'files' || flashed[key.dataset.step] === true));
  }
  $('edition').textContent = `Refit ${release?.version ?? ''} for OEM 1.81 · by KF1BER`.replace('  ', ' ');
  if (step === 'files') renderFiles();
  if (UNITS[step]) renderUnit();
  if (step === 'done') renderDone();
}

function renderFiles() {
  const [title, about] = FILES[goal], has = chosen(), ready = goal === 'own' ? own.main || own.head : stock.main && stock.head && (goal === 'stock' || release);
  $('files-title').textContent = title + (goal === 'refit' && release ? ` ${release.version}` : '');
  $('files-about').innerHTML = about;
  $('units').replaceChildren(...Object.entries(UNITS).map(([unit, name]) => {
    const row = document.createElement('li'), b = document.createElement('b'), what = document.createElement('span');
    b.textContent = name;
    what.textContent = has[unit] ? has[unit].name : goal === 'own' ? 'nothing' : 'V1.81 is still missing';
    row.classList.toggle('good', !!has[unit]);
    row.append(b, what);
    return row;
  }));
  $('go').disabled = !ready;
  $('save').hidden = goal !== 'refit' || !ready;
  lcd.set({ unit: 'G90 Refit', line: ready ? 'Ready' : 'Waiting for the files', big: '', meter: 0, tiles: [], note: '' });
}

function renderUnit() {
  const waiting = busy && busy !== 'going';
  $('unit-title').textContent = UNITS[step];
  $('picture').innerHTML = step === 'main' ? waiting ? front(['power']) : back(busy ? ['comm', 'still'] : ['comm', 'dc']) : waiting ? front(['volume', 'power']) : side(busy ? ['head', 'still'] : ['head']);
  $('todo').innerHTML = TODO[step].map((text, i) => `<li${waiting && i === 3 ? ' class="now-do"' : ''}>${text}</li>`).join('');
  $('todo').classList.toggle('running', !!busy);
  $('start').hidden = !!busy, $('skip').hidden = !!busy, $('back').hidden = !!busy, $('stop').hidden = !busy;
  $('start').disabled = !canFlash();
  if (!canFlash()) now('This browser cannot reach a serial port. Chrome, Edge and Firefox on a computer can. Or go back, save the files, and use g90updatefw.', true);
  if (!busy) lcd.set({ unit: UNITS[step], line: 'Ready', big: '', meter: 0, tiles: port ? [['USB', '#00ff00']] : [], note: '' });
}

function renderDone() {
  const all = flashed.main && flashed.head, refit = goal === 'refit' && all;
  $('done-about').innerHTML = `<p>Unplug the cable, then switch the radio on.</p>${refit
    ? '<p>You will see <b>G90 Refit</b> on the start-up screen. Hold <b>FUNC</b> for the new menu: System, Version shows both units.</p><p>Most of what is new waits in the menu until you want it. The <a href="https://github.com/dechristopher/g90-refit/blob/HEAD/docs/guide.md">guide</a> tells you where to look first.</p>'
    : all ? '' : '<p>Only one unit has been flashed. That is fine if the other one has the same version already.</p>'}
    <p class="note">Something looks odd? A factory reset helps after a change of firmware: radio off, hold FUNC, press POWER, confirm with PRE.</p>`;
  lcd.set({ unit: 'Both units', line: '73 de KF1BER', big: 'OK', meter: 1, tiles: [], note: '' });
}

const now = (text, bad = false) => { $('now').textContent = text, $('now').classList.toggle('bad', bad); };
const go = where => { step = where, now(''), render(); };
const log = text => {
  const box = $('log');
  box.textContent = (box.textContent + text.replace(/\r\n?/g, '\n').replace(/[^\x20-\x7e\n]/g, '')).slice(-20_000);
  box.scrollTop = box.scrollHeight;
};

// ---- files ----

async function take(list) {
  const note = (text, bad = true) => { $('files-note').textContent = text, $('files-note').classList.toggle('bad', bad); };
  note('');
  try {
    const found = [];
    for (const file of list) found.push(...await firmwareIn(file.name, new Uint8Array(await file.arrayBuffer())));
    if (!found.length) return note('There is no .xgf file in that.');
    const others = [];
    for (const { name, bytes } of found) {
      const what = await whatIs(bytes, release);
      if (goal !== 'own') {
        if (what.kind === 'stock' && what.version === '1.81') {
          stock[what.unit] = { name: 'Stock V1.81, verified', bytes };
          keep(what.unit, bytes);
        } else others.push(`${name} is ${what.kind === 'stock' ? `V${what.version}` : what.kind === 'refit' ? 'Refit already' : 'something else'}.`);
      } else if (what.unit) {
        own[what.unit] = { name: `${name}${what.kind === 'unknown' ? '' : what.version ? `, V${what.version}` : ', made from V1.81'}`, bytes };
      } else others.push(`${name} is no G90 firmware that this page knows, so it cannot tell which unit it is for.`);
    }
    if (others.length && !(goal !== 'own' && stock.main && stock.head)) note(goal === 'own' ? others.join(' ') : `${others.join(' ')} Refit needs V1.81.`);
  } catch (error) {
    note(error.message);
  } finally {
    $('choose').value = '';
    render();
  }
}

const fileFor = async unit => goal === 'refit' ? await putTogether(release, unit, stock[unit].bytes) : chosen()[unit].bytes;

async function saveFiles() {
  for (const unit of Object.keys(UNITS)) {
    const link = document.createElement('a');
    link.href = URL.createObjectURL(new Blob([await fileFor(unit)], { type: 'application/octet-stream' }));
    link.download = release.units[unit].refit.name;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
  }
}

// ---- flashing ----

async function connect() {
  if (port && !port.error) return;
  port = new Port(await Port.known() ?? await Port.choose());
  try {
    await port.open();
  } catch {
    port = null;
    throw new Error('The cable is there, but something else is using it. Close other radio programs and try again.');
  }
}

async function start() {
  const unit = step;
  let awake = null;
  now('');
  try {
    await connect();
    const file = await fileFor(unit);
    busy = 'waiting', stop = false;
    render();
    awake = await navigator.wakeLock?.request('screen').catch(() => null);
    log(`\n--- ${UNITS[unit]}, ${file.length} bytes ---\n`);
    const complete = await flash(port, unit, file, watch(unit, file), () => stop);
    flashed[unit] = true;
    busy = false;
    if (unit === 'main' && chosen().head) {
      go('head');
      now(complete ? 'The main unit is done. Now the head.' : 'The main unit has everything, but did not say "Complete!". If the radio does not start later, do this unit again.');
    } else go('done');
  } catch (error) {
    busy = false;
    render();
    if (error.name === 'NotFoundError') return;                // no port was chosen
    if (port?.error) await port.close(), port = null;
    lcd.set({ line: error instanceof Stopped ? 'Stopped' : 'Not finished', tiles: [['!', '#ff4040']] });
    now(error instanceof Stopped ? 'Stopped. If it had begun to erase, this unit has no firmware until you start it again.'
      : `${error.message}${error instanceof RadioError ? ' The bootloader is still there, so nothing is lost.' : ''}`, true);
    log(`\n${error.message}\n`);
  } finally {
    busy = false;
    await awake?.release().catch(() => {});
  }
}

function watch(unit, file) {
  let began = 0;
  const all = Math.ceil(file.length / BLOCK), usb = ['USB', '#00ff00'];
  return {
    text: log,
    state(name, percent) {
      const wait = NOW[unit][name] ?? NOW[name];
      if (wait) {
        if (busy !== 'waiting') busy = 'waiting', render();
        now(wait, name !== 'waiting');
        lcd.set({ unit: UNITS[unit], line: name === 'running' ? 'Switch it off' : name === 'missed' ? 'Hold VOL' : unit === 'head' ? 'Hold VOL + POWER' : 'Press POWER', big: '', meter: 0, tiles: [usb], note: '' });
        return;
      }
      if (busy !== 'going') busy = 'going', render();
      if (name === 'erasing') {
        now(`Erasing the old firmware. ${dark[unit]}`);
        lcd.set({ line: 'Erasing', big: `${percent}`, meter: 0, tiles: [usb], note: '' });
      } else if (name === 'writing') {
        began = performance.now();
      } else if (name === 'finishing') {
        now('Finishing.');
        lcd.set({ line: 'Finishing', big: '100', meter: 1 });
      }
    },
    progress(done) {
      const left = Math.ceil((performance.now() - began) / done * (all - done) / 1000);
      now(`Writing, ${Math.floor(100 * done / all)} %. ${left ? `About ${left} s left. ` : ''}Leave the power and the cable alone.`);
      lcd.set({ line: 'Writing', big: `${Math.floor(100 * done / all)}`, meter: done / all, tiles: [usb, ['TX', '#ff4040']], note: `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}` });
    },
  };
}

// ---- wiring ----

for (const input of document.querySelectorAll('input[name=goal]')) input.onchange = () => { goal = input.value, $('files-note').textContent = '', render(); };
$('choose').onchange = () => take([...$('choose').files]);
$('drop').ondragover = event => { event.preventDefault(), $('drop').classList.add('over'); };
$('drop').ondragleave = () => $('drop').classList.remove('over');
$('drop').ondrop = event => { event.preventDefault(), $('drop').classList.remove('over'), take([...event.dataTransfer.files]); };
$('go').onclick = () => go(chosen().main ? 'main' : 'head');
$('save').onclick = () => saveFiles().catch(error => { $('files-note').textContent = error.message; });
$('start').onclick = start;
$('stop').onclick = () => { if (busy !== 'going' || confirm('If you stop now, this unit has no firmware until you flash it again. Stop?')) stop = true; };
$('skip').onclick = () => go(step === 'main' && chosen().head ? 'head' : 'done');
$('back').onclick = () => go(step === 'head' && chosen().main ? 'main' : 'files');
$('again').onclick = () => { delete flashed.main, delete flashed.head, go('files'); };
$('copy').onclick = () => navigator.clipboard.writeText($('log').textContent);
addEventListener('beforeunload', event => { if (busy) event.preventDefault(); });

render();
try {
  const answer = await fetch('firmware/refit.json', { cache: 'no-cache' });
  if (!answer.ok) throw new Error();
  release = await answer.json();
} catch {
  $('files-note').textContent = 'The release could not be loaded. Reload the page to try again. Stock and your own files still work.';
  $('files-note').classList.add('bad');
}
for (const unit of Object.keys(UNITS)) {
  const bytes = await kept(unit);
  if (bytes && (await whatIs(bytes, release)).version === '1.81') stock[unit] = { name: 'Stock V1.81, from last time', bytes };
}
render();
