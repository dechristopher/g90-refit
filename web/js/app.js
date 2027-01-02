// The page: which files, then the main unit, then the head. Every step is a title, a view of the radio, and a panel.

import { flash, RadioError, Stopped } from './bootloader.js';
import { back, front, side } from './drawings.js';
import { gallery } from './gallery.js';
import { Lcd } from './lcd.js';
import { canFlash, Port } from './port.js';
import { dated, putTogether, UNITS, whatIs } from './refit.js';
import { count } from './stats.js';
import { keep, kept } from './store.js';
import { firmwareIn } from './zip.js';

const $ = id => document.getElementById(id);
const XIEGU = 'https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25';
const lcd = new Lcd($('lcd')), STEPS = ['files', 'main', 'head', 'done'], NAME = document.title, calm = matchMedia('(prefers-reduced-motion: reduce)').matches;

let release = null, early = false, goal = 'refit', step = 'files', port = null, stop = false;
let doing = '', before = '';                                   // with the radio: '' nothing, 'waiting' for it, 'going'; the same when the page was last drawn
let asks = ['main', 'waiting'];                                // what of it: where in WAIT
let part = '';                                                 // the voice messages, if the main unit's step is about them: save, saved, none, older, restore, restored
let home = 'main', fresh = false, stays = false;               // the step that they were asked for from; has the main unit just been flashed, and does it not start again by itself
let voices = null;                                             // the copy of them: { chip, messages, waits }. waits: they are not in the radio again yet
let news = null;                                               // what came of it: { back, newer }, numbers of messages
let percent = null;                                            // how much of the unit is written, also when it broke off there
let said = '', trouble = '', fetched = false;                  // about the files; what went wrong with a unit; has Xiegu's page been opened
const stock = {}, own = {}, flashed = {};                      // unit: { name, bytes }; what is to go in, if it is somebody's own; unit: true
const chosen = () => goal === 'own' ? own : stock;
const ready = () => goal === 'own' ? !!(own.main || own.head) : !!(stock.main && stock.head && (goal === 'stock' || release));

// early: the site is there before the first release, so there is nothing of Refit to flash yet

// ---- pieces of the page ----

function el(tag, more = {}, ...inside) {
  const made = document.createElement(tag), { html, on, ...rest } = more;
  if (html) made.innerHTML = html;
  if (on) made.onclick = on;
  for (const [name, value] of Object.entries(rest)) if (value !== undefined && value !== false) made.setAttribute(name, value === true ? '' : value);
  made.append(...inside.filter(piece => piece || piece === 0));
  return made;
}
const away = !canFlash() && matchMedia('(hover: none) and (pointer: coarse)').matches;         // a phone or a tablet
let here = false;                                              // it is to make the files, though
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
  main: ['Step 1 of 2', 'Flash the main unit', 'The main unit is the radio body with the antenna connector.'],
  head: ['Step 2 of 2', 'Flash the head unit', 'The head unit is the front panel with the screen and the knobs.'],
};

/** A place for the file of each unit, so one sees from the beginning that there are two. A click on one opens the dialog for files. */
function slots(has, optional) {
  return el('ul', { class: 'slots', 'aria-live': 'polite' }, ...Object.entries(UNITS).map(([unit, name]) => el('li', {}, el('button', { class: `slot ${has[unit] ? 'here' : optional ? 'optional' : ''}`, type: 'button', id: `slot-${unit}`, on: choose },
    el('i', { html: has[unit] ? CHECK : '' }), el('b', {}, name), el('span', {}, has[unit] ? optional ? 'Added' : 'Verified' : optional ? 'Optional' : 'Missing'),
    el('small', {}, has[unit] ? has[unit].name : optional ? 'No file' : FILE[unit])))));
}
const choose = () => $('choose').click();
/** The address of this page, for the computer. */
async function send() {
  const url = location.href.split('#')[0];
  try {
    if (navigator.share) await navigator.share({ title: 'G90 Refit', url });
    else await navigator.clipboard.writeText(url), $('send').firstChild.data = 'Copied ';
  } catch {}                                                   // somebody has changed their mind
}
/** Somebody wants to go on too early: the missing ones light up. */
function nudge() {
  for (const slot of document.querySelectorAll('.slot:not(.here)')) slot.classList.remove('look'), void slot.offsetWidth, slot.classList.add('look');
  document.querySelector('.slot:not(.here)')?.focus({ preventScroll: true });
  power(true);
}

function files() {
  const has = chosen(), count = Object.keys(UNITS).filter(unit => has[unit]).length, missing = Object.keys(UNITS).filter(unit => !has[unit]), all = ready();
  const both = stock.main && stock.head, refit = goal === 'refit', mine = goal === 'own', soon = refit && early;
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
  const elsewhere = away && !here;
  $('panel').replaceChildren(soon ? notice(sign('', CLOCK), 'Refit is not out yet', 'You will find the first release on this page.', elsewhere ? '' : 'You can already go back to stock 1.81 here, or flash your own files.', el('a', { class: 'cta', href: '#gallery', html: `See what it does ${ARROW}` }))
    : elsewhere ? notice(sign('', LAPTOP), 'Continue on a computer', 'To flash your radio, open this page in Chrome, Edge or Firefox on a computer. This device cannot use the USB cable.', '', button('send', navigator.share ? 'Send the link' : 'Copy the link', send))
    : el('div', { class: 'cells' }, first, second, third));
  others(refit && !soon && el('a', { href: '#gallery' }, 'See what\'s new'), voices?.waits && goal !== 'stock' && canFlash() && link('restore-voices', 'Restore your voice messages', () => talk('restore')), elsewhere && !soon ? link('here', 'Save the files here', () => { here = true, render(); }, true) : null, ...elsewhere ? [] : Object.keys(OTHER).filter(key => key !== goal).map(key => link(`goal-${key}`, OTHER[key], () => { goal = key, said = '', render(true); }, true)));
  $('view').innerHTML = front([], true);
  usual({ unit: refit ? 'G90 Refit' : 'Xiegu G90', line: soon ? 'Not out yet' : all ? 'Ready' : count ? `${count} of 2 files` : refit ? 'for OEM 1.81' : goal === 'stock' ? 'OEM firmware' : 'Your files', big: refit ? release?.version ?? '' : goal === 'stock' ? '1.81' : '', meter: null, note: '',
    tiles: Object.keys(UNITS).map(unit => [unit.toUpperCase(), has[unit] ? '#00ff00' : '#6a6a70']) });
}

/** While the radio is busy, its screen on the page tells how far it is, and only that. The panel tells what to do, one thing at a time. */
function notice(sign, title, text, note, act) {
  return el('div', { class: 'notice' }, sign, el('div', {}, el('h2', { id: 'todo', role: 'status' }, title), el('p', { class: 'say', id: 'now', role: !!trouble && 'alert' }, text), note && el('p', {}, note)), el('div', { class: 'act' }, act));
}
const sign = (name, d) => el('span', { class: `num ${name}`, html: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${d}"/></svg>` });
const POWER = 'M12 3.5v8M7 6.6a7.5 7.5 0 1 0 10 0', PLUG = 'M9 3v5M15 3v5M6.5 8h11v3.5a5.5 5.5 0 0 1 -11 0zM12 17v4', LAPTOP = 'M5 5.5h14v10h-14zM2.5 18.5h19', TICK = 'M5 12.5l4.5 4.5 9.5 -10', CLOCK = 'M12 7v5.5l3.5 2M12 3.5a8.5 8.5 0 1 0 .01 0';

const still = until => [sign('', PLUG), 'Do not disconnect anything', `Leave the DC power and the USB cable connected until ${until}.`];
const wrong = () => el('span', { class: 'num bad' }, '!');
/** What to do while the page waits for the radio. */
const waiting = stopping => notice(hot(...asks).length ? sign('wait', POWER) : sign('', CLOCK), ...WAIT[asks[0]][asks[1]], '', stopping);
const help = () => trouble && el('a', { href: 'install.html#troubleshooting', target: '_blank', html: `Troubleshooting ${OUT}` });

function unit() {
  const main = step === 'main', stopping = link('stop', 'Stop', halt, true);
  if (shows()) $('view').innerHTML = front(doing === 'waiting' ? hot(...asks) : []);
  else $('view').innerHTML = main ? back(['comm', 'still']) : side(['head', 'still']);
  if (part) return speech(stopping);
  $('panel').replaceChildren(doing === 'waiting' ? trouble ? notice(wrong(), 'Restart your radio', trouble, 'The bootloader still works, so you can try again as often as you need.', stopping)
    : waiting(stopping)
    : doing ? notice(...still('this unit is finished'), main ? 'COMM LOST may blink on the screen of your radio. This is normal.' : 'The screen of your radio stays dark during this step. This is normal.', stopping)
      : trouble ? notice(wrong(), 'Not finished', trouble, '', button('start', 'Try again', start))
        : el('div', { class: 'cells' },
          cell(1, 'now', 'Turn it off', 'Hold POWER until the radio turns off. If it stays on, disconnect the DC power cable for 5 seconds.'),
          cell(2, 'now', 'Connect the cable', main ? 'Connect the USB cable to the COMM jack on the back.' : 'Move the USB cable to the lower jack on the left side of the head unit.'),
          cell(3, 'now', 'Start the transfer', `Click Start before you turn on the radio.${main ? ' If the browser asks for a port, select the USB cable.' : ''}`, button('start', 'Start', start))),
  ...main && !doing && !trouble ? [voices?.waits ? strip(`${listed(there(voices.messages), 'saved on this page')} You can restore them after ${goal === 'stock' ? 'you install Refit again' : 'the main unit is flashed'}.`, link('save-voices', 'Save them again', () => talk('save')))
    : strip('The update erases them. If your radio has Refit 2.2 or later, you can save them first.', link('save-voices', 'Save them first', () => talk('save')))] : []);
  others(...doing ? [] : [
    link('back', 'Back', () => go(!main && chosen().main ? 'main' : 'files'), true), link('skip', `Skip the ${step} unit`, next, true)], help());
  if (!doing && percent !== null) usual({ ...shown, line: 'Stopped', note: '' });
}
const next = () => go(step === 'main' && chosen().head ? 'head' : 'done');
/** Is the front in sight? For the cable of a unit it is the back or the side. */
const shows = () => !UNITS[step] || !!doing || percent !== null || !!RESULT[part];

// ---- the voice messages ----

const theirs = () => import('./messages.js');                  // most people do not need it
const any = messages => !!messages?.some(Boolean);
const there = messages => messages.flatMap((one, n) => one ? [n + 1] : []);
const many = n => `${n} voice message${n === 1 ? '' : 's'}`;
/** "Messages 1 and 3 are ...", or only the first two words of it. */
function listed(numbers, are) {
  const names = `Message${numbers.length === 1 ? '' : 's'} ${numbers.join(', ').replace(/, (?=\d+$)/, ' and ')}`;
  return are ? `${names} ${numbers.length === 1 ? 'is' : 'are'} ${are}.` : names;
}
/** A line below the cells, for who has any. */
const strip = (text, act) => el('div', { class: 'strip' }, el('p', {}, el('b', {}, 'Voice messages'), text), act);
/** To their part of the main unit's step: save or restore. */
function talk(what, flashedNow = false) {
  home = flashedNow ? 'main' : step, fresh = flashedNow, theirs().catch(() => {});
  go('main', what);
}
const ABOUT_THEM = {
  save: ['Before the update', 'Save your voice messages', 'The update erases them. This page keeps a copy for you.'],
  restore: ['After the update', 'Restore your voice messages', 'This page has a copy, and writes it to your radio.'],
};
const RESULT = { saved: 'Saved', none: 'None found', older: 'Not possible', restored: 'Restored' };    // on the screen of the radio on the page

/** How it ended, for the panel: the sign, two lines, and the button. */
const OUTCOME = {
  saved: () => [sign('good', TICK), `${many(there(voices.messages).length)} saved`, `${listed(there(voices.messages), 'in this browser now')} ${goal === 'stock' ? 'You can restore them when you install Refit again.' : 'When the main unit is flashed, this page asks if you want to restore them.'}`, '', button('start', 'Flash the main unit', start)],
  none: () => [sign('good', TICK), 'Nothing to save', 'Your radio has no voice messages.', '', button('start', 'Flash the main unit', start)],
  older: () => [wrong(), 'Your radio cannot send its messages', 'Only Refit 2.2 and later can do this. If you continue, the update erases them.', '', button('on', 'Continue', () => go('main'))],
  restored: () => {
    const { back, newer } = news, said = [back.length && listed(back, 'in your radio again'), newer.length && `${listed(newer)} did not change, because your radio has ${newer.length === 1 ? 'a newer one' : 'newer ones'} there.`];
    return [sign('good', TICK), back.length ? `${many(back.length)} restored` : 'Nothing to restore', said.filter(Boolean).join(' '), '',
      button('on', fresh && chosen().head ? 'Flash the head unit' : 'Continue', fresh ? next : () => go(home === 'done' ? 'done' : 'files'))];
  },
};
/** The same three cells for both ways. */
function ways(saves) {
  return el('div', { class: 'cells' }, ...fresh ? [
    cell(1, 'done', 'Connect the cable', 'It is still in the COMM jack. Leave it there.'),
    stays ? cell(2, 'now', 'Restart your radio', 'Disconnect the DC power cable, wait 5 seconds, and connect it again. Then press POWER.')
      : cell(2, 'done', 'Turn on your radio', 'It starts again by itself after the update.')] : [
    cell(1, 'now', 'Connect the cable', 'Connect the USB cable to the COMM jack on the back.'),
    cell(2, 'now', 'Turn on your radio', `It must have Refit 2.2 or later.${saves ? ' Older versions cannot send their messages.' : ''}`)],
  saves ? cell(3, 'now', 'Save them', 'This changes nothing in your radio. If the browser asks for a port, select the USB cable.', button('start', 'Save', save))
    : cell(3, 'now', 'Restore them', `This page has ${listed(there(voices.messages)).replace('M', 'm')}. ${fresh ? 'It waits until your radio is on.' : 'If the browser asks for a port, select the USB cable.'}`, button('start', 'Restore', restore)));
}
function speech(stopping) {
  const saves = part === 'save', ended = RESULT[part], wavs = !saves && any(voices?.messages) && link('voices', 'Save them as WAV files', saveVoices, true);
  if (ended) usual({ unit: 'Voice messages', line: ended, big: part === 'saved' || part === 'restored' ? 'OK' : '', meter: part === 'older' ? 0 : 1, tiles: [USB], note: '' });
  else if (!doing && percent !== null) usual({ ...shown, line: 'Stopped', note: '' });
  $('panel').replaceChildren(ended ? notice(...OUTCOME[part]())
    : doing === 'waiting' ? waiting(stopping)
      : doing ? notice(...still(saves ? 'this page has your messages' : 'your radio has the messages'), saves ? 'This makes a copy and changes nothing in your radio.' : '', stopping)
        : trouble ? notice(wrong(), `Voice messages not ${saves ? 'saved' : 'restored'}`, trouble, saves ? 'Nothing has changed in your radio.' : 'The copy stays in this browser until your radio has the messages.', button('start', 'Try again', saves ? save : restore))
          : ways(saves));
  others(...doing ? [] : [part === 'restored' ? null : fresh ? link('later', 'Do this later', next, true) : link('back', 'Back', () => go(ended ? 'main' : home), true), part !== 'none' && part !== 'older' && wavs], help());
}

function done() {
  const all = flashed.main && flashed.head, refit = goal === 'refit' && all;
  $('panel').replaceChildren(el('div', { class: 'cells' },
    cell(1, 'now', 'Disconnect the cable', 'Disconnect the USB cable before you turn on the radio.'),
    cell(2, 'now', 'Turn it on', refit ? 'The start-up screen shows the G90 Refit logo. The first time, the radio asks for your country.' : all ? 'Your radio is ready to use.' : 'You flashed only one unit. The other unit must have the same version.'),
    refit ? cell(3, 'now', 'Open the menu', 'Hold FUNC to open the new menu. Most new functions are off until you turn them on there.', el('a', { class: 'cta', href: 'guide.html', html: `Open the guide ${ARROW}` }))
      : cell(3, 'now', 'If something is wrong', 'Do a factory reset. Turn off the radio, hold FUNC, press POWER, and press PRE to confirm.')),
  ...voices?.waits ? [strip(`${listed(there(voices.messages), 'saved on this page')} ${goal === 'stock' ? 'You can restore them when you install Refit again.' : 'They are not in your radio yet.'}`, goal !== 'stock' && link('restore-voices', 'Restore them', () => talk('restore')))] : []);
  others(link('again', 'Start over', () => { delete flashed.main, delete flashed.head, go('files'); }, true), any(voices?.messages) && link('voices', 'Save your voice messages as WAV files', saveVoices, true));
  $('view').innerHTML = front([], true);
  usual({ unit: all ? 'Both units' : 'Done', line: '73 de KF1BER', big: 'OK', meter: 1, tiles: [], note: '' });
}

/** jump: to the top, for another step. */
function render(jump) {
  const [eyebrow, title, lead] = step === 'files' ? GOALS[goal]() : step === 'done' ? ['All done', 'That\'s it. 73!', ''] : part ? ABOUT_THEM[part.startsWith('restore') ? 'restore' : 'save'] : ABOUT[step];
  $('eyebrow').textContent = eyebrow, $('title').textContent = title, $('lead').textContent = lead, $('lead').hidden = !lead;
  for (const li of $('path').children) {
    const at = STEPS.indexOf(li.dataset.step), here = STEPS.indexOf(step);
    li.className = at === here ? step === 'done' ? 'on past' : 'on' : at < here && (li.dataset.step === 'files' || flashed[li.dataset.step]) ? 'past' : '';
    at === here ? li.setAttribute('aria-current', 'step') : li.removeAttribute('aria-current');
  }
  $('questions').hidden = step !== 'files', $('refit').hidden = step !== 'files' || goal !== 'refit', bar();
  $('log-box').hidden = !$('log').textContent;
  ({ files, main: unit, head: unit, done })[step]();
  $('stage').classList.toggle('busy', !!UNITS[step] && shows());
  $('stage').classList.toggle('head-gets', step === 'head' && doing === 'going');            // the lights of the real one while it is flashed
  $('lcd').hidden = !shows(), $('lcd').setAttribute('aria-hidden', doing !== 'going');
  power(shows());                                              // whatever one does on the page brings the screen back
  lcd.draw();
  tab(step === 'done' ? 'Done' : trouble ? 'Not finished' : '');
  if (jump) scrollTo({ top: 0 }), $('title').focus({ preventScroll: true });
  if (jump || doing !== before) for (const part of [$('stage'), $('panel').firstChild]) part.animate?.({ opacity: [0, 1] }, { duration: calm ? 0 : 220, easing: 'ease-out' });
  before = doing;
}
const tab = text => { document.title = text ? `${text} · G90 Refit` : NAME; };
const go = (where, what = '') => { step = where, part = what, trouble = doing = '', percent = null, render(true); };
const begin = () => go(chosen().main ? 'main' : 'head');
const write = (id, text) => { if ($(id) && $(id).textContent !== text) $(id).textContent = text; };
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

function download(name, bytes, type) {
  const save = document.createElement('a');
  save.href = URL.createObjectURL(new Blob([bytes], { type }));
  save.download = name;
  save.click();
  setTimeout(() => URL.revokeObjectURL(save.href), 60_000);
}
async function saveFiles() {
  try {
    for (const unit of Object.keys(UNITS)) download(release.units[unit].refit.name, await fileFor(unit), 'application/octet-stream');
  } catch (error) {
    said = error.message, render();
  }
}
async function saveVoices() {
  const { wav } = await theirs();
  voices.messages.forEach((one, n) => one && download(`G90 voice message ${n + 1}.wav`, wav(one), 'audio/wav'));
}

// ---- flashing ----

/** Opens it anew each time: nobody can see from here whether the connection from before is still good. */
async function connect() {
  const before = port?.port;
  await port?.close(), port = null;
  const next = new Port(await Port.known(before) ?? await Port.choose());
  try {
    await next.open();
  } catch {
    throw Object.assign(new Error('Another program is using the USB cable. Close it and try again. If there is no other program, unplug the cable from the computer and plug it in again.'), { code: 'busy' });
  }
  port = next;
}
function halt() {
  if (doing !== 'going' || part || confirm('If you stop now, this unit has no firmware until you flash it again. Do you want to stop?')) stop = true;
}

/* For the statistics, and nothing else goes there: which unit, whose firmware, and how it ended. One that fails and then starts again by itself is two. */
const WHOSE = { refit: 'Refit', stock: 'Stock', own: 'Own file' };
const ENDED = { finished: 'Finished', unconfirmed: 'Finished, but no "Complete!"', stopped: 'Stopped by the user', failed: 'The radio could not erase or write', cancelled: 'The radio canceled',
  silent: 'The radio stopped answering', refused: 'The radio refused a block', unfinished: 'The radio did not confirm the end', stalled: 'The cable stalled', unplugged: 'The cable was disconnected',
  busy: 'Another program uses the cable', file: 'The file was not correct' };
const ended = (unit, how) => count('Flash', { unit: UNITS[unit], firmware: WHOSE[goal], result: ENDED[how] ?? `Other: ${how}` });
const codeOf = error => typeof error.code === 'string' ? error.code : error.name;            // the browser's own errors have numbers

async function start() {
  const unit = step, live = part === 'saved' || part === 'none';                              // live: the radio is on, and can start again by itself
  let awake = null;
  try {
    await connect();
    const file = await fileFor(unit);
    part = trouble = '', percent = null, stop = stays = false;
    awake = await stayAwake();
    const begins = live && await startsAgain() ? 'restarting' : 'waiting';
    log(`${$('log').textContent ? '\n' : ''}--- ${UNITS[unit]}, ${file.length} bytes ---\n`);
    let complete;
    for (let over = false; !over;)
      try {
        complete = await flash(port, unit, file, watch(unit), () => stop, trouble ? 'waiting' : begins), over = true;
      } catch (error) {
        if (!(error instanceof RadioError)) throw error;
        ended(unit, error.code);
        log(`\n${error.message}\n`);                          // and the page listens at once, however long the radio takes to come back
        doing = '', trouble = `${error.why} Disconnect the DC power cable, wait 5 seconds, and connect it again. Then ${unit === 'main' ? 'press POWER' : 'hold the VOL knob in and press POWER'}. The transfer starts again by itself.`;
      }
    ended(unit, complete ? 'finished' : 'unconfirmed');
    flashed[unit] = true;
    if (unit === 'main' && goal !== 'stock' && voices?.waits) talk('restore', true);
    else next();
    if (!complete) $('lead').hidden = false, $('lead').textContent = `The ${unit} unit received all data, but it did not send "Complete!". If the radio does not start, flash this unit again.`;
  } catch (error) {
    const waited = doing === 'waiting';
    doing = '';
    if (error instanceof Stopped && waited && !trouble) log(`\n${error.message}\n`);                      // nothing has happened: back to the three steps
    else if (error.name !== 'NotFoundError') {                 // else no port was chosen
      if (!waited || !trouble) ended(unit, codeOf(error));     // else it has been counted when it failed
      trouble = error instanceof Stopped ? 'You stopped the transfer, so this unit has no firmware now. To flash it again, disconnect the DC power cable, wait 5 seconds, and connect it again. Then click Try again.'
        : waited ? error.message : `${error.message} Restart the radio, too: disconnect the DC power cable, wait 5 seconds, and connect it again. Then click Try again.`;
      log(`\n${error.message}\n`);
    }
    render();
  } finally {
    await awake?.release().catch(() => {});
  }
}
const stayAwake = () => navigator.wakeLock?.request('screen').catch(() => null);

/** The messages are saved, so the radio is on, and somebody wants to go on. Without an answer they have to do it by hand. */
async function startsAgain() {
  waits('main', 'restarting');
  const { Messages } = await theirs(), radio = new Messages(port, { text: log, state() {} }, () => stop);
  return typeof await radio.meet({ patience: 8000 }) === 'object' && radio.restart();
}

/** Somebody has clicked Save or Restore. */
async function withRadio(work) {
  let awake = null;
  try {
    const { Messages } = await theirs();
    await connect();
    trouble = '', percent = null, stop = false;
    awake = await stayAwake();
    await work(new Messages(port, listen(), () => stop));
    percent = null;
  } catch (error) {
    if (error instanceof Stopped) percent = null;              // back to the three steps
    else if (error.name !== 'NotFoundError') trouble = error.message;
    log(`\n${error.message}\n`);
  } finally {
    doing = '', render();
    await awake?.release().catch(() => {});
  }
}
const save = () => withRadio(async radio => {
  const about = await radio.meet();
  if (about === 'older') return void (part = 'older');
  const before = voices?.waits && voices.chip === about.chip ? voices.messages : [];           // they have never come back
  const messages = (await radio.save(about)).map((one, n) => one ?? before[n] ?? null);
  if (!any(messages)) return void (part = 'none');
  voices = { chip: about.chip, messages, waits: true }, part = 'saved';
  await keep('voice', voices);
  log(`\n[saved voice messages: ${named(messages)}]\n`);
});
const restore = () => withRadio(async radio => {
  const about = await radio.meet({ sure: true, starts: fresh && !stays }), { messages } = voices;
  const put = await radio.restore(about, messages), back = there(messages).filter(n => put.includes(n - 1) || about.messages[n - 1].sum === messages[n - 1].sum);
  news = { back, newer: there(messages).filter(n => !back.includes(n)) };
  voices.waits = false, part = 'restored';
  await keep('voice', null);
  log(`\n[restored voice messages: ${back.join(', ') || 'none'}]\n`);
});
const named = messages => there(messages).map(n => `${n} (${(messages[n - 1].samples / 8000).toFixed(1)} s)`).join(', ');

/* POWER only asks the main unit to cut the supply. It cannot do that while the units do not hear each other, or without its firmware. */
const STUCK = 'If it does not turn off, disconnect the DC power cable, wait 5 seconds, and connect it again.';
const ON = 'If it is on already, check that the USB cable is in the COMM jack.';
const WAIT = {                                                 // what to do now, and more about it
  main: { waiting: ['Press POWER on your radio', 'The transfer starts when the radio turns on.'],
    restarting: ['Wait until your radio starts again', 'The transfer starts by itself.'],
    running: ['Turn your radio off first', `It is already on. Hold POWER until it turns off. Then press POWER again. ${STUCK}`] },
  head: { waiting: ['Hold the VOL knob in and press POWER', 'Release the knob when the screen on this page shows "Erasing".'],
    missed: ['Turn your radio off and try again', `It started normally. Hold POWER until it turns off. Then hold the VOL knob in and press POWER again. ${STUCK}`],
    running: ['Turn your radio off first', `It is already on. Hold POWER until it turns off. Then hold the VOL knob in and press POWER again. ${STUCK}`] },
  save: { looks: ['The page looks for your radio', 'This takes a few seconds.'],
    off: ['Press POWER on your radio', `The page saves your messages when the radio is on. ${ON}`],
    starts: ['Wait until your radio is on', 'Then the page saves your messages.'] },
  restore: { looks: ['The page looks for your radio', 'This takes a few seconds.'],
    off: ['Press POWER on your radio', `The page restores your messages when the radio is on. ${ON}`],
    starts: ['Wait until your radio is on', 'This takes about 15 seconds. Then the page restores your messages.'],
    again: ['Turn your radio off and on again', `The page restores your messages after that. Hold POWER until the radio turns off. Then press POWER again. ${STUCK}`] },
};
const LINE = { waiting: 'Waiting', looks: 'Listening', off: 'Waiting', starts: 'Starting', restarting: 'Restarting', running: 'Radio is on', again: 'Radio is on', missed: 'Normal start' };
/** What to press on the radio meanwhile. */
const hot = (where, name) => ['looks', 'starts', 'restarting'].includes(name) ? [] : where === 'head' ? ['volume', 'power'] : ['power'];
/** The page waits for the radio. */
function waits(where, name) {
  const other = doing !== 'waiting' || hot(...asks).length !== hot(where, name).length, stays = document.activeElement?.id === 'stop', [todo, now] = WAIT[where][name];
  doing = 'waiting', asks = [where, name];
  if (other) render(), stays && $('stop')?.focus();
  if (!trouble || name !== 'waiting') write('todo', todo), write('now', now);
  usual({ unit: part ? 'Voice messages' : UNITS[where], line: LINE[name], big: '', meter: 0, tiles: [USB], note: '' });
}

const USB = ['USB', '#00ff00'], TX = ['TX', '#ff4040'], RX = ['RX', '#00ff00'];
/** How far it is, on the screen: for the eye and for the ear. */
function far(unit, line, n, more) {
  const big = `${n}%`;
  percent = n;
  usual({ unit, line, big, meter: n / 100, tiles: [USB], note: '', ...more });
  for (const [name, value] of Object.entries({ role: 'progressbar', 'aria-label': unit, 'aria-valuenow': n, 'aria-valuetext': `${line}, ${big}` })) $('lcd').setAttribute(name, value);
  tab(`${big} ${line.toLowerCase()}`);
}
/** So much time is left, if it goes on like this. */
const left = (began, done, all) => {
  const s = Math.ceil((performance.now() - began) / done * (all - done) / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')} left`;
};

/** While the voice messages come or go. */
function listen() {
  const to = part, [line, tile] = to === 'save' ? ['Saving', RX] : ['Restoring', TX];
  let began = 0;
  return {
    text: log,
    state: name => waits(to, name),
    progress(done, all) {
      if (doing !== 'going') doing = 'going', render();
      began ||= performance.now();
      far('Voice messages', line, Math.min(99, Math.floor(100 * done / all)), { tiles: [USB, tile], note: done ? left(began, done, all) : '' });
    },
  };
}

function watch(unit) {
  let began = 0;
  return {
    text: log,
    state(name, erased) {
      $('stage').classList.toggle('erases', name === 'erasing');   // the light above the arrow is slower then
      if (name === 'stays') return void (stays = true);
      if (WAIT[unit][name]) return waits(unit, name);
      if (doing !== 'going') doing = 'going', trouble = '', render();
      if (name === 'erasing') far(UNITS[unit], 'Erasing', erased);
      else if (name === 'writing') began = performance.now();
      else if (name === 'again') far(UNITS[unit], 'Trying again', percent, { tiles: [USB, TX] });
      else if (name === 'finishing') far(UNITS[unit], 'Finishing', 100);
    },
    progress(sent, all) { far(UNITS[unit], 'Writing', Math.floor(100 * sent / all), { tiles: [USB, TX], note: left(began, sent, all) }); },
  };
}

// ---- the radio on the page can be touched ----

const KEYS = { VOL: '39 volume steps', FILTER: 'Width and center', PRE: 'Hold: all 48 kHz', CMP: 'Hold: peak filter', NB: 'Hold: notch filter', AGC: 'Hold: RF gain', VM: 'VFO or memory', FUNC: 'Hold: new menu', MW: 'Hold: filter mode',
  'A/B': 'Hold: Break-In', 'MODE left': 'Hold: message 1', 'MODE right': 'Hold: message 2', 'BAND left': 'Hold: message 3', 'BAND right': 'Hold: message 4', DIAL: 'Hold: RIT', TUNE: 'Hold: match antenna', POW: 'Hold: SWR sweep', KEY: 'Hold: CW decoder', LOCK: 'After FUNC: zoom' };
let shown = {}, later = 0;

/** On its screen. func: the light of FUNC, "steady" or "winks", which is on for as long as the screen shows this. */
function says(show, func) {
  if (func) $('stage').dataset.func = func;
  else delete $('stage').dataset.func;
  lcd.set(show);
}
/** What its screen shows when nothing is going on. */
function usual(show) {
  shown = show, clearTimeout(later);
  says(show);
}
function power(on) {
  const { classList } = $('lcd');
  if (on === classList.contains('off')) classList.toggle('off', !on), classList.toggle('on', on);             // on: as the picture of a television comes up
}
$('view').onclick = event => {
  const key = event.target.closest('[data-key]')?.dataset.key, off = $('lcd').classList.contains('off');
  if (!key || doing === 'going') return;
  if (doing) {                                                 // the page asks for POWER: that of the real one
    clearTimeout(later), says({ ...shown, line: 'On the real radio' });
    later = setTimeout(() => usual(shown), 2500);
    return;
  }
  power(key === 'POWER' ? off : true);
  if (key === 'POWER' || off) return usual(shown);             // as on the radio, the first key only brings the screen back
  if (key === 'FUNC' && $('stage').dataset.func) return usual(shown);                       // a second time turns it off
  clearTimeout(later);
  says({ ...shown, unit: key === 'DIAL' ? 'Main dial' : key === 'FILTER' ? 'Filter knob' : key, line: goal === 'refit' ? KEYS[key] : '', big: '' }, key === 'FUNC' && (goal === 'refit' ? 'winks' : 'steady'));          // what it does is Refit's
  later = setTimeout(() => usual(shown), 3500);
};

// ---- wiring ----

const over = on => {
  if (step === 'files') power(true), says(on ? { ...shown, line: 'Drop them here', big: '' } : shown);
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

/** A bar with the parts of the page, while the flasher is out of sight above. */
let below = false;
function bar() { $('bar').classList.toggle('on', below && !$('refit').hidden); }
new IntersectionObserver(([one]) => { below = !one.isIntersecting && one.boundingClientRect.top < 0, bar(); }).observe($('panel'));
const links = [...$('bar').querySelectorAll('div a')], sections = new Map(links.map(a => [$(a.hash.slice(1)), a]));
const middle = new IntersectionObserver(seen => { for (const { target, isIntersecting } of seen) sections.get(target).classList.toggle('here', isIntersecting); }, { rootMargin: '-45% 0px -55%' });
sections.forEach((_, section) => middle.observe(section));
/** The rest of the page is alive when somebody goes there. */
new IntersectionObserver((seen, me) => { if (seen[0].isIntersecting) me.disconnect(), import('./show.js').then(({ show }) => show()); }, { rootMargin: '200px' }).observe($('refit'));

render();
try {
  const answer = await fetch('firmware/refit.json', { cache: 'no-cache', priority: 'low' });
  if (!answer.ok) throw new Error();
  release = await answer.json(), early = !release;             // null: site.yml has found no release
} catch {
  said = 'The page could not load Refit. Reload the page to try again. You can still flash the stock firmware or your own files.';
}
voices = await kept('voice') ?? null;
for (const unit of Object.keys(UNITS)) {
  const bytes = await kept(unit);
  if (bytes && (await whatIs(bytes, release)).version === '1.81') stock[unit] = { name: 'V1.81, kept from last time', bytes };
}
render();
