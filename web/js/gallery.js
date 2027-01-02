// What Refit shows, as films that its firmware has drawn (cmd/docs), and some of the rest in figures. One after the other, until somebody chooses.

import { digits } from './lcd.js';

const FILMS = [
  ['zoom', 'Zoom', 'See 48 kHz of the band, or only 1.6 kHz. Two CW signals that are 50 Hz apart become two separate lines.'],
  ['cw', 'CW Focus', 'A screen for CW operators with a tall waterfall. In the decoded text, what you hear is green, and what you send is amber. The text can also be large.'],
  ['repeater', 'FM repeaters on 10 m', 'Set the CTCSS tone, the shift and the deviation once. In FM above 29 MHz, the scope then shows in amber what you send.'],
  ['tune', 'A scope that stands still', 'When you tune, the stations stay in place and your filter moves across them. You can also keep the stock behavior.'],
  ['sweep', 'SWR sweep', 'Hold POW and press SWEEP. The radio draws the SWR of one band in less than a second. All ten bands take nine seconds.'],
  ['menu', 'Categorized system menu', 'Every setting has a short explanation and shows the button that does the same thing. Pin the settings that you use most.'],
  ['colors', 'Contrast, colors and daylight', 'Make weak signals easier to see, select one of ten color palettes, or use a light screen in the sun.'],
];
const FIGURES = [
  ['0.2s', 'Antenna tuner', 'A new algorithm calculates the match, and then shows the SWR that it reached.'],
  ['0.1W', 'QRPp', 'You can set the power to 0.5, 0.2 or 0.1 W.'],
  ['12.0V', 'Battery warning', 'The voltage changes color at the right level for your battery. The radio can also reduce its power.', 'amber'],
  ['4+4', 'Messages', 'Four CW messages and four voice messages can call CQ for you.'],
  ['TUNED', 'CW Auto Tune', 'Hold a button, and the radio tunes to the CW station that you hear.', 'green'],
  ['2nd', 'Another key', 'Connect a second paddle or a straight key to the jack on the head unit.'],
  ['NR', 'Noise reduction', 'It has three levels. An automatic notch removes whistles in SSB.'],
  ['7.177', 'License limits', 'The frequency turns amber where your license does not permit your mode. You select your country and your class.', 'amber'],
  ['18+18', 'Your own functions', 'There are 18 functions for the two knobs, and 18 for the buttons. You select them on the radio.'],
];
const WIDE = 4;                                                // frames side by side in a sheet
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;

class Film {
  constructor(name) { this.name = name; }
  load() {
    return this.ready ??= Promise.all([fetch(`films/${this.name}.json`).then(answer => answer.json()), new Promise((ok, no) => {
      const sheet = new Image();
      sheet.onload = () => ok(sheet), sheet.onerror = no, sheet.src = `films/${this.name}.webp`;
    })]).then(([order, sheet]) => {
      this.sheet = sheet, this.steps = [], this.ms = 0;
      for (let i = 0; i < order.length; i += 2) this.steps.push([order[i], this.ms]), this.ms += order[i + 1];
    });
  }
  /** Every pixel as a square, as large as whole pixels of the display allow. */
  draw(canvas, ms) {
    const [frame] = this.steps.findLast(([, from]) => from <= ms) ?? this.steps[0], times = Math.max(1, Math.ceil(canvas.clientWidth * devicePixelRatio / 160 - 0.01));
    if (canvas.width !== 160 * times) canvas.width = 160 * times, canvas.height = 128 * times;
    const c = canvas.getContext('2d');
    c.imageSmoothingEnabled = false;
    c.drawImage(this.sheet, frame % WIDE * 160, Math.floor(frame / WIDE) * 128, 160, 128, 0, 0, canvas.width, canvas.height);
  }
}

export function gallery(root) {
  const canvas = root.querySelector('canvas'), list = root.querySelector('[role=tablist]'), pause = root.querySelector('#pause');
  const films = FILMS.map(([name]) => new Film(name));
  let at = 0, ms = 0, last = 0, seen = false, running = !calm, chosen = false;

  const tabs = FILMS.map(([name, title, text], i) => {
    const tab = document.createElement('button');
    tab.innerHTML = '<i></i><b></b><span><span></span></span>';
    Object.assign(tab, { id: `tab-${name}`, type: 'button' });
    tab.setAttribute('role', 'tab'), tab.setAttribute('aria-controls', 'film');
    tab.querySelector('b').textContent = title, tab.querySelector('span span').textContent = text;
    tab.onclick = () => { chosen = true, show(i), play(!calm); };
    return tab;
  });
  list.replaceChildren(...tabs);
  list.onkeydown = event => {
    const to = { ArrowDown: at + 1, ArrowRight: at + 1, ArrowUp: at - 1, ArrowLeft: at - 1, Home: 0, End: tabs.length - 1 }[event.key];
    if (to === undefined) return;
    event.preventDefault(), chosen = true, show((to + tabs.length) % tabs.length), tabs[at].focus();
  };

  function show(i) {
    at = i, ms = 0;
    tabs.forEach((tab, n) => { tab.setAttribute('aria-selected', n === i), tab.tabIndex = n === i ? 0 : -1, tab.style.setProperty('--part', 0); });
    canvas.setAttribute('aria-label', FILMS[i][2]), root.querySelector('#film').setAttribute('aria-labelledby', tabs[i].id);
    films[i].load().then(() => { if (at === i) films[i].draw(canvas, calm && !running ? films[i].ms : ms); }).then(() => films[(i + 1) % films.length].load()).catch(() => {});
  }
  function play(on) { running = on, pause.textContent = on ? 'Pause' : 'Play'; }
  pause.onclick = () => { if (!running && ms >= (films[at].ms ?? 1)) ms = 0; play(!running); };

  function tick(now) {
    const passed = Math.min(now - last, 200), film = films[at];
    last = now;
    if (seen && running && film.steps) {
      ms += passed;
      if (ms >= film.ms) chosen ? ms = 0 : show((at + 1) % films.length);
      else film.draw(canvas, ms);
      tabs[at].style.setProperty('--part', Math.min(1, ms / (films[at].ms ?? 1)));
    }
    if (seen) requestAnimationFrame(tick);
  }
  play(running);
  new IntersectionObserver(([entry]) => {
    if (entry.isIntersecting && !films[at].ready) show(at);
    if (entry.isIntersecting && !seen) last = performance.now(), requestAnimationFrame(tick);
    seen = entry.isIntersecting;
  }, { rootMargin: '120px' }).observe(canvas);
  addEventListener('resize', () => { if (films[at].steps) films[at].draw(canvas, ms); });

  document.querySelector('.figures').replaceChildren(...FIGURES.map(([figure, title, text, colour]) => {
    const item = document.createElement('div'), picture = digits(figure);
    if (colour) picture.classList.add(colour);
    const h = document.createElement('h3'), p = document.createElement('p');
    h.textContent = title, p.textContent = text;
    item.append(picture, h, p);
    return item;
  }));
}
