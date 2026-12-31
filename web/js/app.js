// The page: which files, then the main unit, then the head. Every step is a title, a view of the radio, and a panel.

import { BLOCK, flash, RadioError, Stopped } from './bootloader.js';
import { back, front, side } from './drawings.js';
import { gallery } from './gallery.js';
import { Lcd } from './lcd.js';
import { canFlash, Port } from './port.js';
import { dated, putTogether, UNITS, whatIs } from './refit.js';
import { keep, kept } from './store.js';
import { firmwareIn } from './zip.js';

const $ = id => document.getElementById(id);
const REPO = 'https://github.com/dechristopher/g90-refit', XIEGU = 'https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25';
const lcd = new Lcd($('lcd')), STEPS = ['files', 'main', 'head', 'done'], NAME = document.title, calm = matchMedia('(prefers-reduced-motion: reduce)').matches;

let release = null, goal = 'refit', step = 'files', port = null, stop = false;
let doing = '', before = '';                                   // with the radio: '' nothing, 'waiting' for it, 'going'; the same when the page was last drawn
let said = '', trouble = '', fetched = false;                  // about the files; what went wrong with a unit; has Xiegu's page been opened
const stock = {}, own = {}, flashed = {};                      // unit: { name, bytes }; what is to go in, if it is somebody's own; unit: true
const chosen = () => goal === 'own' ? own : stock;
const ready = () => goal === 'own' ? !!(own.main || own.head) : !!(stock.main && stock.head && (goal === 'stock' || release));

// ---- pieces of the page ----

function el(tag, more = {}, ...inside) {
  const made = document.createElement(tag), { html, on, ...rest } = more;
  if (html) made.innerHTML = html;
  if (on) made.onclick = on;
  for (const [name, value] of Object.entries(rest)) if (value !== undefined && value !== false) made.setAttribute(name, value === true ? '' : value);
  made.append(...inside.filter(piece => piece || piece === 0));
  return made;
}
const icon = (d, box = '0 0 20 14') => `<svg class="arrow" viewBox="${box}" aria-hidden="true"><path d="${d}"/></svg>`;
const ARROW = icon('M1 7h17M12.5 1.5L18 7l-5.5 5.5'), OUT = icon('M3 11L13 1M5 1h8v8', '0 0 14 12'), CHECK = '<svg viewBox="0 0 16 16" aria-label="Done"><path d="M2.5 8.5l3.5 3.5 7.5 -8" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
const button = (id, text, on) => el('button', { id, class: 'cta', on, html: `${text} ${ARROW}` });
const link = (id, text, on, plain) => el('button', { id, class: plain ? 'link plain' : 'link', on }, text);
const out = (text, href) => el('a', { href, target: '_blank', rel: 'noopener', html: `${text}${OUT}` });

/** state: now, done, or nothing for what comes later. text: a string or pieces. */
function cell(n, state, title, text, ...act) {
  return el('div', { class: `cell ${state}` },
    el('h2', {}, el('span', { class: 'num', html: state === 'done' ? CHECK : `${n}` }), title), ...[text].flat().map(piece => typeof piece === 'string' ? el('p', {}, piece) : piece), el('div', { class: 'act' }, ...act));
}

/** The links below the panel, with a dot between two of them that belongs to neither. */
function others(...links) {
  $('other').replaceChildren(...links.filter(Boolean).flatMap((one, i) => i ? [el('span', { class: 'dot', 'aria-hidden': 'true' }, '·'), one] : [one]));
}

// ---- the steps ----

const GOALS = {
  refit: () => [`${release ? `Refit ${release.version}` : 'Refit'} for OEM 1.81`, 'Refit your G90',
    'Refit adds a zoomable scope, a new CW decoder, a clearer menu and many fixes & improvements. Install it from this page, or go back at any time.'],
  stock: () => ['OEM 1.81', 'Go back to stock', 'This installs Xiegu\'s original V1.81 on your radio again.'],
  own: () => ['Other firmware', 'Flash your own files', 'Use this for your own builds and for other versions of Xiegu\'s firmware. You can flash one unit or both.'],
};
const FILE = { main: 'G90_MainUnit_Fw_V1.81.xgf', head: 'G90_DispUnit_Fw_V1.81.xgf' };
const OTHER = { refit: 'Install Refit', stock: 'Go back to stock 1.81', own: 'Flash your own files' };
const ABOUT = {
  main: ['Step 1 of 2', 'Flash the main unit', 'The main unit is the box with the antenna connector.'],
  head: ['Step 2 of 2', 'Flash the head unit', 'The head unit is the front panel with the screen and the knobs.'],
};

/** A place for the file of each unit, so one sees from the beginning that there are two. A click on one opens the dialog for files. */
function slots(has, optional) {
  return el('ul', { class: 'slots', 'aria-live': 'polite' }, ...Object.entries(UNITS).map(([unit, name]) => el('li', {}, el('button', { class: `slot ${has[unit] ? 'here' : optional ? 'optional' : ''}`, type: 'button', id: `slot-${unit}`, on: choose },
    el('i', { html: has[unit] ? CHECK : '' }), el('b', {}, name), el('span', {}, has[unit] ? optional ? 'Added' : 'Verified' : optional ? 'Optional' : 'Missing'),
    el('small', {}, has[unit] ? has[unit].name : optional ? 'No file' : FILE[unit])))));
}
const choose = () => $('choose').click();
/** Somebody wants to go on too early: the missing ones light up. */
function nudge() {
  for (const slot of document.querySelectorAll('.slot:not(.here)')) slot.classList.remove('look'), void slot.offsetWidth, slot.classList.add('look');
  document.querySelector('.slot:not(.here)')?.focus({ preventScroll: true });
}

function files() {
  const has = chosen(), count = Object.keys(UNITS).filter(unit => has[unit]).length, missing = Object.keys(UNITS).filter(unit => !has[unit]), all = ready();
  const both = stock.main && stock.head, refit = goal === 'refit', mine = goal === 'own';
  const note = said && el('p', { class: 'say bad', id: 'files-note', role: 'alert' }, said);
  const pick = text => el('span', { class: 'keep' }, link('pick', text, choose), '.');           // the period stays with it
  const source = out('Download V1.81', XIEGU);
  source.onclick = () => { fetched = true, setTimeout(render); };
  const first = mine
    ? cell(1, all ? 'done' : 'now', 'Add your files', [note || el('p', {}, 'Drop them here, or ', pick('select them'), ' One unit is enough.'), slots(has, true)])
    : cell(1, both || fetched ? 'done' : 'now', 'Get the stock firmware', `${refit ? 'Refit is a patch for Xiegu\'s original V1.81. You need both files:' : 'You need both of Xiegu\'s V1.81 files:'} one for the main unit and one for the head unit.`, source);
  const second = mine
    ? cell(2, '', 'Check them first', 'This page cannot tell if your own build works. If it does not work, flash the stock firmware again.')
    : cell(2, both ? 'done' : 'now', both ? 'Both files verified' : 'Add both files', [note || (both ? el('p', {}, 'They are Xiegu\'s original V1.81. You can also ', pick('select other files'))
      : missing.length === 1 ? el('p', { class: 'say' }, `The file for the ${missing[0]} unit is still missing. Drop it here, or `, pick('select it'))
        : el('p', {}, 'Drop them here, or ', pick('select them'), ' They stay on your computer.')), slots(has)]);
  const wait = !all && el('span', { class: 'need', id: 'need' }, mine ? 'No file yet' : `${count} of 2 files`);
  const act = (id, text, on) => { const made = button(id, text, all ? on : nudge); return all || (made.setAttribute('aria-disabled', true), made.setAttribute('aria-describedby', 'need')), made; };
  const third = canFlash()
    ? cell(3, all ? 'now' : '', 'Flash your radio', `${mine ? 'You flash one unit at a time.' : 'You flash the main unit first, and then the head unit.'} You need the USB cable for G90 updates.`, act('go', 'Flash my G90', begin), wait || refit && link('save', 'Save files', saveFiles, true))
    : cell(3, all ? 'now' : '', refit ? 'Save the files' : 'Flash your radio', el('p', { class: 'say' }, `This browser cannot use the USB cable. Open this page in Chrome, Edge or Firefox on a computer. You can also ${refit ? 'save the files and flash them' : 'flash your files'} with g90updatefw.`), refit && act('save', 'Save both files', saveFiles), refit && wait);
  $('panel').replaceChildren(el('div', { class: 'cells' }, first, second, third));
  others(refit && el('a', { href: '#gallery' }, 'See what\'s new'), ...Object.keys(OTHER).filter(key => key !== goal).map(key => link(`goal-${key}`, OTHER[key], () => { goal = key, said = '', render(true); }, true)));
  $('view').innerHTML = front([], true);
  usual({ unit: refit ? 'G90 Refit' : 'Xiegu G90', line: all ? 'Ready' : count ? `${count} of 2 files` : refit ? 'for OEM 1.81' : goal === 'stock' ? 'OEM firmware' : 'Your files', big: refit ? release?.version ?? '' : goal === 'stock' ? '1.81' : '', meter: null, note: '',
    tiles: Object.keys(UNITS).map(unit => [unit.toUpperCase(), has[unit] ? '#00ff00' : '#6a6a70']) });
}

function unit() {
  const main = step === 'main', waiting = doing === 'waiting', state = waiting ? 'done' : 'now';
  $('view').innerHTML = doing ? front(!waiting ? [] : main ? ['power'] : ['volume', 'power']) : main ? back(['comm', 'still']) : side(['head', 'still']);
  if (doing === 'going') {
    $('panel').replaceChildren(el('div', { class: 'going' },
      el('p', { class: 'percent', id: 'percent', role: 'progressbar', 'aria-valuemin': 0, 'aria-valuemax': 100 }),
      el('div', {}, el('h2', { id: 'doing', role: 'status' }), el('p', { class: 'say', id: 'now' }), el('p', {}, main ? 'COMM LOST may blink on the screen of your radio. This is normal.' : 'The screen of your radio stays dark during this step. This is normal.')),
      el('div', { class: 'act' }, link('stop', 'Stop', halt, true))));
  } else if (trouble) {
    $('panel').replaceChildren(el('div', { class: 'going' },
      el('span', { class: 'num' }, '!'), el('div', {}, el('h2', {}, 'Not finished'), el('p', { class: 'say', id: 'now', role: 'alert' }, trouble)), el('div', { class: 'act' }, button('start', 'Try again', start))));
  } else {
    $('panel').replaceChildren(el('div', { class: 'cells' },
      cell(1, state, 'Turn it off', 'Hold POWER until the radio turns off. If it stays on, disconnect the DC power cable for 5 seconds.'),
      cell(2, state, 'Connect the cable', main ? 'Connect the USB cable to the COMM jack on the back.' : 'Move the USB cable to the lower jack on the left side of the head unit.'),
      cell(3, 'now', 'Turn it on',
        waiting ? el('p', { class: 'say', id: 'now', role: 'status' }) : main ? 'Click Start. Then press POWER.' : 'Click Start. Then hold the VOL knob in and press POWER.',
        ...waiting ? [el('span', { class: 'wait' }, 'Waiting for your radio'), link('stop', 'Stop', halt, true)] : [button('start', 'Start', start)])));
  }
  others(...doing ? [] : [
    link('back', 'Back', () => go(!main && chosen().main ? 'main' : 'files'), true), link('skip', `Skip the ${step} unit`, () => go(main && chosen().head ? 'head' : 'done'), true)]);
  if (!doing) lcd.set({ unit: UNITS[step], line: 'Ready', big: '', meter: null, tiles: [], note: '' });
}

function done() {
  const all = flashed.main && flashed.head, refit = goal === 'refit' && all;
  $('panel').replaceChildren(el('div', { class: 'cells' },
    cell(1, 'now', 'Disconnect the cable', 'Disconnect the USB cable before you turn on the radio.'),
    cell(2, 'now', 'Turn it on', refit ? 'The start-up screen shows the G90 Refit logo. The first time, the radio asks for your country.' : all ? 'Your radio is ready to use.' : 'You flashed only one unit. The other unit must have the same version.'),
    refit ? cell(3, 'now', 'Open the menu', 'Hold FUNC to open the new menu. Most new functions are off until you turn them on there.', el('a', { class: 'cta', href: `${REPO}/blob/HEAD/docs/guide.md`, html: `Open the guide ${ARROW}` }))
      : cell(3, 'now', 'If something is wrong', 'Do a factory reset. Turn off the radio, hold FUNC, press POWER, and press PRE to confirm.')));
  others(link('again', 'Start over', () => { delete flashed.main, delete flashed.head, go('files'); }, true));
  $('view').innerHTML = front([], true);
  usual({ unit: all ? 'Both units' : 'Done', line: '73 de KF1BER', big: 'OK', meter: 1, tiles: [], note: '' });
}

/** jump: to the top, for another step. */
function render(jump) {
  const [eyebrow, title, lead] = step === 'files' ? GOALS[goal]() : step === 'done' ? ['All done', 'That\'s it. 73!', ''] : ABOUT[step];
  $('eyebrow').textContent = eyebrow, $('title').textContent = title, $('lead').textContent = lead, $('lead').hidden = !lead;
  for (const li of $('path').children) {
    const at = STEPS.indexOf(li.dataset.step), here = STEPS.indexOf(step);
    li.className = at === here ? step === 'done' ? 'on past' : 'on' : at < here && (li.dataset.step === 'files' || flashed[li.dataset.step]) ? 'past' : '';
    li.toggleAttribute('aria-current', at === here);
  }
  $('questions').hidden = step !== 'files', $('gallery').hidden = step !== 'files' || goal !== 'refit';
  $('log-box').hidden = !$('log').textContent;
  ({ files, main: unit, head: unit, done })[step]();
  $('lcd').hidden = UNITS[step] && !doing;                    // only the front has a screen
  if (jump || UNITS[step]) power(true);
  lcd.draw();
  tab(step === 'done' ? 'Done' : trouble ? 'Not finished' : '');
  if (jump) scrollTo({ top: 0 }), $('title').focus({ preventScroll: true });
  if (jump || doing !== before) for (const part of [$('stage'), $('panel').firstChild]) part.animate?.({ opacity: [0, 1] }, { duration: calm ? 0 : 220, easing: 'ease-out' });
  before = doing;
}
const tab = text => { document.title = text ? `${text} · G90 Refit` : NAME; };
const go = where => { step = where, trouble = '', render(true); };
const begin = () => go(chosen().main ? 'main' : 'head');
const write = (id, text) => { if ($(id) && $(id).textContent !== text) $(id).textContent = text; };
const say = text => write('now', text);
const log = text => {
  const box = $('log');
  box.textContent = (box.textContent + text.replace(/\r\n?/g, '\n').replace(/[^\x20-\x7e\n]/g, '')).slice(-20_000);
  box.scrollTop = box.scrollHeight;
  $('log-box').hidden = false;
};

// ---- files ----

async function take(list) {
  said = '';
  try {
    const found = [], others = [];
    for (const file of list) found.push(...await firmwareIn(file.name, new Uint8Array(await file.arrayBuffer())));
    if (!found.length) said = 'There is no .xgf file in this download.';
    for (const { name, bytes } of found) {
      const what = await whatIs(bytes, release);
      if (goal !== 'own') {
        if (what.kind === 'stock' && what.version === '1.81') {
          stock[what.unit] = { name: 'Xiegu\'s original V1.81', bytes };
          keep(what.unit, bytes);
        } else others.push(`${name} is ${what.kind === 'stock' ? `V${what.version}` : what.kind === 'refit' ? 'already patched with Refit' : 'not a firmware file that this page knows'}.`);
      } else if (what.unit) {
        own[what.unit] = { name: `${what.kind === 'unknown' ? '' : what.version ? `V${what.version}: ` : 'Made from V1.81: '}${name}`, bytes };
      } else others.push(`This page does not know ${name} and cannot tell which unit it is for.`);
    }
    if (others.length && !(goal !== 'own' && stock.main && stock.head)) said = goal === 'own' ? others.join(' ') : `${others.join(' ')} ${goal === 'refit' ? 'Refit needs' : 'You need'} V1.81.`;
  } catch (error) {
    said = error.message;
  } finally {
    $('choose').value = '';
    render();
    if (ready() && canFlash()) $('go').focus({ preventScroll: true, focusVisible: false });          // Enter goes on
  }
}

/** With today in it, which the Version page of the radio shows. Xiegu's files have no place for that and stay as they are. */
const fileFor = async unit => dated(release, goal === 'refit' ? await putTogether(release, unit, stock[unit].bytes) : chosen()[unit].bytes, new Date());

async function saveFiles() {
  try {
    for (const unit of Object.keys(UNITS)) {
      const save = document.createElement('a');
      save.href = URL.createObjectURL(new Blob([await fileFor(unit)], { type: 'application/octet-stream' }));
      save.download = release.units[unit].refit.name;
      save.click();
      setTimeout(() => URL.revokeObjectURL(save.href), 60_000);
    }
  } catch (error) {
    said = error.message, render();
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
    throw new Error('Another program is using the USB cable. Close it and try again.');
  }
}
function halt() {
  if (doing !== 'going' || confirm('If you stop now, this unit has no firmware until you flash it again. Do you want to stop?')) stop = true;
}

async function start() {
  const unit = step;
  let awake = null;
  try {
    await connect();
    const file = await fileFor(unit);
    trouble = '', stop = false;
    awake = await navigator.wakeLock?.request('screen').catch(() => null);
    log(`${$('log').textContent ? '\n' : ''}--- ${UNITS[unit]}, ${file.length} bytes ---\n`);
    const complete = await flash(port, unit, file, watch(unit, file), () => stop);
    flashed[unit] = true, doing = '';
    go(unit === 'main' && chosen().head ? 'head' : 'done');
    if (!complete) $('lead').hidden = false, $('lead').textContent = `The ${unit} unit received all data, but it did not send "Complete!". If the radio does not start, flash this unit again.`;
  } catch (error) {
    const erased = doing === 'going';
    doing = '';
    if (error.name !== 'NotFoundError') {                      // else no port was chosen
      if (port?.error) await port.close(), port = null;
      trouble = error instanceof Stopped ? erased ? 'You stopped the transfer, so this unit has no firmware now. To flash it again, disconnect the DC power cable, wait 5 seconds, and connect it again. Then click Try again.' : 'You stopped before the transfer started. Your radio is not changed.'
        : `${error.message}${error instanceof RadioError ? ' The bootloader still works, so you can try again as often as you need.' : ''}`;
      log(`\n${error.message}\n`);
    }
    render();
  } finally {
    await awake?.release().catch(() => {});
  }
}

/* POWER only asks the main unit to cut the supply. It cannot do that while the units do not hear each other, or without its firmware. */
const STUCK = 'If it does not turn off, disconnect the DC power cable, wait 5 seconds, and connect it again.';
const WAIT = {
  main: { waiting: 'Press POWER.', running: `The radio is already on. Hold POWER until it turns off. Then press POWER again. ${STUCK}` },
  head: { waiting: 'Hold the VOL knob in and press POWER. Release the knob when this page shows "Erasing".', missed: 'The radio started normally. Turn it off. Then hold the VOL knob in and press POWER again.',
    running: `The radio is already on. Hold POWER until it turns off. Then hold the VOL knob in and press POWER again. ${STUCK}` },
};

function watch(unit, file) {
  let began = 0;
  const all = Math.ceil(file.length / BLOCK), usb = ['USB', '#00ff00'];
  const percent = n => { $('percent').innerHTML = `${n}<small>%</small>`, $('percent').setAttribute('aria-valuenow', n); };
  const phase = (title, text) => write('doing', title), hold = 'Do not disconnect the power or the USB cable.';
  return {
    text: log,
    state(name, erased) {
      const wait = WAIT[unit][name];
      if (wait) {
        if (doing !== 'waiting') doing = 'waiting', render();
        say(wait);
        $('now').classList.toggle('bad', name !== 'waiting');
        lcd.set({ unit: UNITS[unit], line: name === 'running' ? 'Turn it off' : name === 'missed' ? 'Hold VOL' : unit === 'head' ? 'Hold VOL + POWER' : 'Press POWER', big: '', meter: 0, tiles: [usb], note: '' });
        return;
      }
      if (doing !== 'going') doing = 'going', render();
      if (name === 'erasing') {
        percent(erased), phase('Erasing the old firmware'), say(hold), tab(`Erasing the ${unit} unit`);
        lcd.set({ unit: UNITS[unit], line: 'Erasing', big: `${erased}`, meter: 0, tiles: [usb], note: '' });
      } else if (name === 'writing') {
        began = performance.now();
      } else if (name === 'finishing') {
        percent(100), phase('Finishing'), say('Please wait.');
        lcd.set({ line: 'Finishing', big: '100', meter: 1, note: '' });
      }
    },
    progress(sent) {
      const left = Math.ceil((performance.now() - began) / sent * (all - sent) / 1000), n = Math.floor(100 * sent / all);
      percent(n), phase(`Writing the ${unit} unit`), say(`${left ? `About ${left} s left. ` : ''}${hold}`), tab(`${n}% ${unit} unit`);
      lcd.set({ line: 'Writing', big: `${n}`, meter: sent / all, tiles: [usb, ['TX', '#ff4040']], note: `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}` });
    },
  };
}

// ---- the radio on the page can be touched ----

const KEYS = { VOL: '39 volume steps', FILTER: 'Width and center', PRE: 'Hold: all 48 kHz', CMP: 'Hold: peak filter', NB: 'Hold: notch filter', AGC: 'Hold: RF gain', VM: 'VFO or memory', FUNC: 'Hold: new menu', MW: 'Hold: filter mode',
  'A/B': 'Hold: Break-In', DIAL: 'Hold: RIT', TUNE: 'Hold: match antenna', POW: 'Hold: SWR sweep', KEY: 'Hold: CW decoder', LOCK: 'After FUNC: zoom' };
let shown = {}, later = 0;

/** What its screen shows when nothing is going on. */
function usual(show) {
  shown = show, clearTimeout(later);
  lcd.set(show);
}
function power(on) { $('lcd').classList.toggle('off', !on); }
$('view').onclick = event => {
  const key = event.target.closest('[data-key]')?.dataset.key, off = $('lcd').classList.contains('off');
  if (!key) return;
  power(key === 'POWER' ? off : true);
  if (key === 'POWER' || off) return usual(shown);             // as on the radio, the first key only brings the screen back
  clearTimeout(later);
  lcd.set({ ...shown, unit: key === 'DIAL' ? 'Main dial' : key === 'FILTER' ? 'Filter knob' : key, line: goal === 'refit' ? KEYS[key] : '', big: '' });          // what it does is Refit's
  later = setTimeout(() => usual(shown), 3500);
};

// ---- wiring ----

const over = on => {
  if (step === 'files') lcd.set(on ? { ...shown, line: 'Drop them here', big: '' } : shown);
  for (const each of document.querySelectorAll('.cell:nth-child(-n+2)')) each.classList.toggle('over', on && step === 'files' && !!each.querySelector('#pick'));
};
$('choose').onchange = () => take([...$('choose').files]);
let above = false;
document.ondragover = event => { event.preventDefault(); if (!above) above = true, over(true); };
document.ondragleave = event => { if (!event.relatedTarget) above = false, over(false); };
document.ondrop = event => { event.preventDefault(), above = false, over(false); if (step === 'files') take([...event.dataTransfer.files]); };
$('copy').onclick = () => navigator.clipboard.writeText($('log').textContent);
addEventListener('beforeunload', event => { if (doing) event.preventDefault(); });
addEventListener('resize', () => lcd.draw());
gallery($('gallery'));

render();
try {
  const answer = await fetch('firmware/refit.json', { cache: 'no-cache' });
  if (!answer.ok) throw new Error();
  release = await answer.json();
} catch {
  said = 'The page could not load Refit. Reload the page to try again. You can still flash the stock firmware or your own files.';
}
for (const unit of Object.keys(UNITS)) {
  const bytes = await kept(unit);
  if (bytes && (await whatIs(bytes, release)).version === '1.81') stock[unit] = { name: 'V1.81, kept from last time', bytes };
}
render();
