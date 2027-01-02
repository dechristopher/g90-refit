// What Refit does, below the flasher: stock and Refit in one picture, charts of what an emulator has measured (cmd/docs films), and the places where
// Refit changes the firmware (cmd/docs maps). The page has all the words. This adds the pictures when somebody comes close to them.

import { digits } from './lcd.js';

const calm = matchMedia('(prefers-reduced-motion: reduce)').matches, GRAY = '#8c8c92', GOLD = '#f6bb46', RED = '#ff5c5c', LINE = '#333', SOFT = '#9ca3af';
const $ = (what, within = document) => within.querySelector(what), had = {}, read = name => had[name] ??= fetch(name).then(answer => answer.json());
const signed = (v, digits = 0) => `${v < 0 ? '−' : v > 0 ? '+' : ''}${Math.abs(v).toFixed(digits)}`;
const text = (x, y, words, more = '') => `<text x="${x}" y="${y}" ${more}>${words}</text>`;

/** Once, when it is soon in sight. */
function soon(what, begin, margin = '300px') {
  new IntersectionObserver((seen, me) => { if (seen.some(one => one.isIntersecting)) me.disconnect(), begin(what); }, { rootMargin: margin }).observe(what);
}
/** each(part) gets 0 to 1 in so many ms. The first frame is the beginning, however late it comes. */
function run(ms, each) {
  if (calm) return each(1);
  let began;
  const step = now => { const part = Math.min(1, (now - (began ??= now)) / ms); each(part); if (part < 1) requestAnimationFrame(step); };
  requestAnimationFrame(step);
}
const soft = part => 1 - (1 - part) ** 3;
/** Drawn again when it gets another width, so that its letters stay as large as those around it. */
function drawn(where, draw) {
  let wide = 0;
  new ResizeObserver(() => requestAnimationFrame(() => { if (where.clientWidth !== wide) wide = where.clientWidth, wide && draw(wide); })).observe(where);
}
/** Buttons of which one is on, as the arrow keys expect it. */
function choice(buttons, choose) {
  const on = i => { buttons.forEach((b, n) => { b.setAttribute('aria-checked', n === i), b.tabIndex = n === i ? 0 : -1; }), choose(i); };
  buttons.forEach((b, i) => {
    b.onclick = () => on(i);
    b.onkeydown = event => {
      const to = { ArrowDown: i + 1, ArrowRight: i + 1, ArrowUp: i - 1, ArrowLeft: i - 1 }[event.key];
      if (to !== undefined) event.preventDefault(), on((to + buttons.length) % buttons.length), buttons[(to + buttons.length) % buttons.length].focus();
    };
  });
  return on;
}

// ---- one picture over the other ----

const PAIRS = [
  ['stock-main', 'refit-main', 'Main screen', 'Both screens show the same band. The stock scope always shows 48 kHz of it. Refit shows 3.2 kHz here, with RIT on: you transmit on the amber line and listen on the light blue one.'],
  ['stock-menu', 'refit-menu', 'Menu', 'The stock menu shows one setting at a time. Refit has a list for each topic, explains every setting, and shows the button that does the same thing.'],
  ['contrast-stock', 'contrast', 'Weak signals', 'Both screens show the same signals. When you set Contrast to High, the noise becomes dark and the stations stand out.', 'Stock', 'High'],
  ['dark', 'daylight-usual', 'In the sun', 'Daylight gives you dark text on a light screen, so you can read it outdoors.', 'Usual', 'Daylight'],
];

function compare(root) {
  const pair = $('.pair', root), slide = $('.slide', root), edge = $('#edge', root), list = $('.choices', root);
  const at = part => {
    now = part, edge.value = 100 * part, slide.style.setProperty('--at', `${Math.min(100, Math.max(0, 100 * part))}%`);
    slide.classList.toggle('few', part < .2), slide.classList.toggle('much', part > .8);
  };
  const buttons = PAIRS.map(([, , title, words], i) => {
    const b = Object.assign(document.createElement('button'), { type: 'button', innerHTML: `<b>${title}</b><span>${words}</span>` });
    b.setAttribute('role', 'radio');
    return b;
  });
  let busy = true, now = .5;                                   // nobody has touched it
  list.replaceChildren(...buttons);
  const on = choice(buttons, i => {
    busy &&= i === 0;
    const [was, is, title, , left = 'Stock', right = 'Refit'] = PAIRS[i], from = now, to = is === 'refit-menu' ? .3 : .5;
    if (!busy) run(350, part => at(from + (to - from) * soft(part)));
    $('#was').src = `screens/${was}.webp`, $('#is').src = `screens/${is}.webp`;
    $('#was').alt = `${title}: ${left}`, $('#is').alt = `${title}: ${right}`;
    $('.left', root).textContent = left, $('.right', root).textContent = right;
  });
  on(0);
  edge.oninput = () => { busy = false, at(edge.value / 100); };
  const drag = event => { const r = pair.getBoundingClientRect(); at((event.clientX - r.left) / r.width); };
  pair.onpointerdown = event => { busy = false, pair.setPointerCapture(event.pointerId), drag(event); };
  pair.onpointermove = event => { if (pair.hasPointerCapture(event.pointerId)) drag(event); };
  soon(pair, () => run(2600, part => { if (busy) at(.5 + .36 * Math.sin(part * 2 * Math.PI) * (1 - part * .4)); }), '-160px');
}

// ---- CW ----

/** The parts of CW Focus, one after the other, until somebody points at one. */
function parts(list) {
  const box = document.createElement('i'), items = [...list.children];
  let at = -1, timer = 0;
  const on = i => {
    const [x, y, w, h] = items[at = i].dataset.box.split(' ');
    items.forEach((item, n) => item.classList.toggle('on', n === i));
    Object.assign(box.style, { left: `${x / 1.6}%`, top: `${y / 1.28}%`, width: `${w / 1.6}%`, height: `${h / 1.28}%` });
  };
  $('.parts').append(box), on(0);
  items.forEach((item, i) => { item.onpointerenter = item.onclick = () => { clearInterval(timer), timer = -1, on(i); }; });
  if (!calm) new IntersectionObserver(([one]) => {
    if (timer === -1) return;
    clearInterval(timer), timer = one.isIntersecting ? setInterval(() => on((at + 1) % items.length), 2600) : 0;
  }).observe(list);
}

/** The first eight dits, as an oscilloscope shows them, and as one hears them. */
async function dits(card) {
  const plot = $('.plot', card), { dits: { step, stock, refit } } = await read('measured.json'), most = 21.5, rows = { stock, refit };
  const size = watts => Math.sqrt(watts / most), all = Math.max(stock.length, refit.length), far = { stock: 1, refit: 1 }, last = {};
  let wide = 0, playing = null;
  const clip = kind => $(`#clip-${kind} rect`, plot)?.setAttribute('width', far[kind] * wide);
  drawn(plot, w => {
    wide = w;
    const left = 52, per = (w - left) / all, tall = 34, narrow = w < 520;
    plot.innerHTML = `<svg viewBox="0 0 ${w} 212" width="${w}" height="212">${Object.entries(rows).map(([kind, watts], n) => {
      const y = 62 + 106 * n, up = watts.map((v, i) => `${(left + i * per).toFixed(1)} ${(y - tall * size(v)).toFixed(1)}`), down = watts.map((v, i) => `${(left + i * per).toFixed(1)} ${(y + tall * size(v)).toFixed(1)}`).reverse();
      let peaks = '';
      for (let d = 0, i = 0; d < 8; d++) {
        while (watts[i] < .1) i++;
        const from = i;
        while (watts[i] >= .1) i++;
        const top = Math.max(...watts.slice(from, i));
        peaks += text(left + (from + i) / 2 * per, y - 42, top < 10 || !narrow ? top.toFixed(1) : Math.round(top));
      }
      return `<path d="M${left} ${y}H${w}" stroke="${LINE}"/>${text(0, y + 4, kind === 'stock' ? 'Stock' : 'Refit', 'class="name"')}${text(0, y - 42, 'Watts', 'class="unit"')}<g class="peaks">${peaks}</g>
        <clipPath id="clip-${kind}"><rect y="${y - 50}" width="${w}" height="100"/></clipPath><path clip-path="url(#clip-${kind})" fill="${kind === 'stock' ? GRAY : GOLD}" d="M${up.join('L')}L${down.join('L')}Z"/>`;
    }).join('')}</svg>`;
    clip('stock'), clip('refit');
  });
  const draw = (kinds, ms) => {
    const me = {};
    for (const kind of kinds) last[kind] = me;                 // the one before stops where it is
    run(ms, part => { for (const kind of kinds) if (last[kind] === me) far[kind] = part, clip(kind); });
  };
  soon(plot, () => draw(['stock', 'refit'], 2 * step * all), '-80px');
  for (const button of card.querySelectorAll('[data-play]')) button.onclick = async () => {
    const kind = button.dataset.play, audio = playing ??= new AudioContext();
    await Promise.race([audio.resume(), new Promise(ok => setTimeout(ok, 500))]);          // a computer without sound still shows it
    const tone = audio.createOscillator(), key = audio.createGain(), now = audio.currentTime + .05, long = rows[kind].length * step / 1000;
    tone.frequency.value = 600, key.gain.value = 0;
    key.gain.setValueCurveAtTime(Float32Array.from(rows[kind], v => .22 * size(v)), now, long);
    tone.connect(key).connect(audio.destination), tone.start(now), tone.stop(now + long);
    draw([kind], 1000 * long);
  };
}

// ---- voice ----

/** The spectrum of a voice: what of stock is beside that of Refit is what the others hear. */
async function signal(root) {
  const plot = $('#spectrum'), says = $('#spread-says'), usual = says.innerHTML, { voice } = await read('measured.json'), low = -100, buttons = [...root.querySelectorAll('[data-watts]')];
  let watts = '5', now = { stock: voice[5].stock.db, refit: voice[5].refit.db }, at = null, wide = 0;
  const { from, step } = voice[5], count = voice[5].stock.db.length, L = 40, T = 12, B = 28, H = 300;
  const x = i => L + i / (count - 1) * (wide - L - 6), y = v => T + Math.max(v, low) / low * (H - T - B), hz = i => from + i * step;
  const line = db => db.map((v, i) => `${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join('L');
  const curves = () => {
    const end = `L${x(count - 1)} ${y(low)}L${x(0)} ${y(low)}Z`;
    for (const [kind, db] of Object.entries(now)) $(`.${kind} .area`, plot).setAttribute('d', `M${line(db)}${end}`), $(`.${kind} .edge`, plot).setAttribute('d', `M${line(db)}`);
  };
  const mark = i => {
    at = i;
    const cross = $('.cross', plot);
    cross.toggleAttribute('hidden', i === null), cross.style.display = i === null ? 'none' : '';
    if (i === null) { says.innerHTML = usual; return; }
    const { stock, refit } = now;
    cross.innerHTML = `<path d="M${x(i)} ${T}V${H - B}" stroke="#6a6a70"/><circle cx="${x(i)}" cy="${y(stock[i])}" r="4.5" fill="${GRAY}"/><circle cx="${x(i)}" cy="${y(refit[i])}" r="4.5" fill="${GOLD}"/>`;
    says.innerHTML = `<b>${signed(hz(i) / 1000, 1)} kHz</b><i class="was"></i>Stock ${signed(stock[i])} dB <i></i>Refit ${signed(refit[i])} dB`;
  };
  drawn(plot, w => {
    wide = w;
    const grid = [0, -20, -40, -60, -80, -100].map(v => `<path d="M${L} ${y(v)}H${w - 6}" stroke="${LINE}"/>${text(L - 8, y(v) + 4, signed(v), 'text-anchor="end"')}`).join('');
    const ticks = (w > 330 ? [-10, -5, 0, 5, 10] : [-10, 0, 10]).map(k => text(x((k * 1000 - from) / step), H - 8, k === 10 ? `${signed(k)} kHz` : signed(k), `text-anchor="${k === 10 ? 'end' : k === -10 ? 'start' : 'middle'}"`)).join('');
    const a = x((200 - from) / step), b = x((2800 - from) / step);
    plot.innerHTML = `<svg viewBox="0 0 ${w} ${H}" width="${w}" height="${H}" tabindex="0" role="img" aria-label="The spectrum of a voice. 5 kHz beside the signal, stock is at −54 and Refit at −83 dB when 5 W are set. The arrow keys read other values.">
      <rect x="${a}" y="${T}" width="${b - a}" height="${H - T - B}" fill="#ffffff0b"/>${grid}${ticks}${w > 420 ? text(b + 10, T + 16, 'Stations next to you') : ''}
      <g class="stock"><path class="area" fill="${GRAY}" fill-opacity=".28"/><path class="edge" fill="none" stroke="${GRAY}" stroke-width="2" stroke-linejoin="round"/></g>
      <g class="refit"><path class="area" fill="${GOLD}" fill-opacity=".16"/><path class="edge" fill="none" stroke="${GOLD}" stroke-width="2" stroke-linejoin="round"/></g>
      ${text((a + b) / 2, H - B - 10, b - a > 74 ? 'Your signal' : 'You', 'text-anchor="middle" class="name"')}<g class="cross" style="display:none"></g></svg>`;
    curves();
    const svg = $('svg', plot), near = event => Math.min(count - 1, Math.max(0, Math.round((event.clientX - svg.getBoundingClientRect().left - L) / (w - L - 6) * (count - 1))));
    svg.onpointermove = svg.onpointerdown = event => mark(near(event));
    svg.onpointerleave = svg.onblur = () => mark(null);
    svg.onkeydown = event => {
      const by = { ArrowLeft: -5, ArrowRight: 5 }[event.key];
      if (by) event.preventDefault(), says.setAttribute('aria-live', 'polite'), mark(Math.min(count - 1, Math.max(0, (at ?? 100) + by)));
    };
    if (at !== null) mark(at);
  });
  const show = () => { $('#peak-was').textContent = `${voice[watts].stock.peaks}\u00a0W`, $('#peak-is').textContent = `${voice[watts].refit.peaks}\u00a0W`; };
  choice(buttons, i => {
    watts = buttons[i].dataset.watts;
    const before = now, to = voice[watts];
    show(), run(420, part => {
      const mix = kind => before[kind].map((v, n) => v + (to[kind].db[n] - v) * soft(part));
      now = { stock: mix('stock'), refit: mix('refit') }, curves();
    });
  });
  show();
}

// ---- fixes ----

const named = (y, name) => text(14, y, name, `class="${name === 'Refit' ? 'name' : 'unit'}"`);
const lcd = (words, x, y, colour) => `<g transform="translate(${x} ${y})" fill="${colour}">${digits(words).innerHTML}</g>`;
const grows = (d, late = 0) => `<g class="grow" style="transition-delay:${late}ms">${d}</g>`;
const DRAWN = {
  swr: () => [['Stock', '1.0', 1, GRAY, 26], ['Refit', '1.5', 1.5, GOLD, 74]].map(([name, says, swr, colour, y]) =>
    `${named(y + 15, name)}<rect x="66" y="${y + 1}" width="148" height="19" rx="3" fill="none" stroke="#4a4a4a"/>${grows(`<rect x="69" y="${y + 4}" width="${3 + 139 * (swr - 1)}" height="13" rx="1.5" fill="${colour}"/>`)}${lcd(says, 236, y, colour === GOLD ? '#fff' : colour)}`).join(''),
  volume: () => {
    const stock = Array.from({ length: 28 }, (_, i) => i < 21 ? i - 6 : 2 * i - 26), refit = Array.from({ length: 39 }, (_, i) => 28 - 1.5 * (38 - i));          // dB of the amplifier
    return [['Stock', stock, GRAY, 54], ['Refit', refit, GOLD, 108]].map(([name, steps, colour, y]) => {
      const w = 208 / steps.length;
      return named(y - 3, name) + steps.map((db, i) => { const h = 1 + (db + 29) / 57 * 41; return `<rect class="rise" style="transition-delay:${i * 14}ms" x="${(78 + i * w).toFixed(1)}" y="${(y - h).toFixed(1)}" width="${(w - 1.6).toFixed(1)}" height="${h.toFixed(1)}" fill="${colour}"/>`; }).join('');
    }).join('');
  },
  early: () => {
    const at = ms => 78 + ms * .345, dit = (ms, y, colour, long = 60) => `<rect class="pop" style="transition-delay:${ms * 2}ms" x="${at(ms)}" y="${y}" width="${long * .345}" height="14" rx="2.5" fill="${colour}"/>`;
    return [['Paddle', 22, [[0, 45], [115, 45], [186, 34, 1], [350, 45], [470, 45]]], ['Stock', 58, [[0], [120], [355], [475]]], ['Refit', 94, [[0], [120], [240], [360], [480]]]].map(([name, y, all]) =>
      named(y + 11, name) + all.map(([ms, long, early]) => dit(ms, y, name === 'Paddle' ? early ? '#fff' : '#5a5a60' : name === 'Stock' ? GRAY : GOLD, long)).join('')).join('') + text(at(186), 17, 'too early', 'class="unit"');
  },
  fade: () => [['Stock', 30, GRAY, t => t < .3 ? 1 : Math.max(.22, 1 - (t - .3) * 4)], ['Refit', 84, GOLD, t => .22 * Math.min(1, t / .75)]].map(([name, y, colour, loud], n) => named(y + 4, name)
    + grows(`<path stroke="${colour}" stroke-width="2" d="${Array.from({ length: 53 }, (_, i) => { const h = 1 + 23 * loud(i / 52) * (.55 + .45 * Math.abs(Math.sin(i * 12.9898 + n) * 43.7 % 1)); return `M${78 + i * 4} ${(y - h).toFixed(1)}v${(2 * h).toFixed(1)}`; }).join('')}"/>`)).join(''),
  call: () => `${text(78, 18, 'Before', 'class="unit"')}${text(206, 18, 'After an update', 'class="unit"')}${[['Stock', 32, GRAY], ['Refit', 78, GOLD]].map(([name, y, colour]) =>
    `${named(y + 15, name)}${lcd('KF1BER', 78, y, colour)}<path d="M164 ${y + 10}h22M181 ${y + 5}l5 5l-5 5" stroke="#6a6a70" fill="none" stroke-width="1.5"/><g class="late">${name === 'Stock' ? lcd('------', 206, y, '#4a4a4a') : lcd('KF1BER', 206, y, colour)}</g>`).join('')}`,
  stuck: () => `${named(41, 'Stock')}${named(89, 'Refit')}<linearGradient id="on"><stop offset=".7" stop-color="${RED}"/><stop offset="1" stop-color="${RED}" stop-opacity="0"/></linearGradient>${grows('<rect x="78" y="29" width="222" height="16" rx="2.5" fill="url(#on)"/>')}
    ${grows(`<rect x="78" y="77" width="120" height="16" rx="2.5" fill="${RED}"/>`)}<path d="M199 68v34" stroke="${GOLD}" stroke-width="2"/>${text(208, 89, 'TX Limit', 'class="name"')}`,
  repeater: () => {
    const hump = (x, wide, high) => `M${x - 2 * wide} 104C${x - wide} 104 ${x - wide * .7} ${104 - high} ${x} ${104 - high}S${x + wide} 104 ${x + 2 * wide} 104Z`;
    return `<path d="M20 104H440" stroke="#4a4a4a"/>${[120, 340].map(x => `<path d="M${x} 104v6" stroke="#4a4a4a"/>`).join('')}
      <path class="late" d="${hump(120, 34, 58)}" fill="${GOLD}"/><path d="${hump(340, 34, 46)}" fill="none" stroke="${GOLD}" stroke-width="1.5"/><path d="M308 30H154M161 24.500l-7 5.500l7 5.500" stroke="#6a6a70" fill="none" stroke-width="1.5"/>
      <g text-anchor="middle">${text(230, 21, '−100 kHz', 'class="name"')}${text(120, 34, 'You send', 'class="name"')}${text(340, 34, 'You hear', 'class="name"')}${text(120, 128, '29.540 MHz with tone')}${text(340, 128, '29.640 MHz')}</g>`;
  },
  recording: () => {
    const wave = (x, part = 1) => `<path stroke="${GOLD}" stroke-opacity="${part}" stroke-width="2.5" d="${Array.from({ length: 20 }, (_, i) => { const h = 3 + 21 * Math.abs(Math.sin(i * 1.13) * Math.cos(i * .41)); return `M${x + 2 + i * 5} ${(64 - h).toFixed(1)}v${(2 * h).toFixed(1)}`; }).join('')}"/>`;
    const arrow = x => `<path d="M${x} 64h34M${x + 27} 58.500l7 5.500l-7 5.500" stroke="#6a6a70" fill="none" stroke-width="1.5"/>`;
    return `${wave(20)}<g class="pop" style="transition-delay:.4s">${arrow(131)}${wave(181, .5)}</g><g class="late">${arrow(292)}${wave(342)}</g>
      <g text-anchor="middle">${text(69, 21, 'Before the update', 'class="name"')}${text(230, 21, 'Your browser', 'class="name"')}${text(391, 21, 'After it', 'class="name"')}${[69, 391].map(x => text(x, 114, 'Main unit')).join('')}${text(230, 114, 'keeps a copy')}</g>`;
  },
};
function fix(card) {
  const plot = $('.plot', card);
  plot.innerHTML = `<svg viewBox="${card.matches('.drawn') ? '0 0 460 140' : '0 0 300 118'}" aria-hidden="true">${DRAWN[card.dataset.fix]()}</svg>`;
  soon(plot, () => plot.classList.add('go'), '-60px');
  card.onpointerenter = event => { if (event.pointerType === 'mouse' && !calm) plot.classList.remove('go'), void plot.offsetWidth, plot.classList.add('go'); };
}

// ---- where it changes the firmware ----

async function map(where) {
  const units = await read('changed.json'), says = $('#map-says'), usual = says.textContent, all = units.reduce((sum, unit) => sum + unit.size, 0);
  const canvas = document.createElement('canvas'), c = canvas.getContext('2d');
  let points = [], per = 1, each = 1, rows = 0, part = calm ? 1 : 0, at = null;
  where.append(canvas);
  const paint = () => {
    const share = canvas.width / where.clientWidth, dot = Math.max(3 * share, each);
    let row = 0;
    c.clearRect(0, 0, canvas.width, canvas.height);
    units.forEach((unit, n) => {
      const high = Math.ceil(unit.size / per) * each;
      c.fillStyle = n ? '#262626' : '#202020', c.fillRect(0, row, canvas.width, high);
      c.fillStyle = '#ffffff06';
      for (let y = 0; y < high; y += 4 * share) c.fillRect(0, row + y, canvas.width, share);
      row += high;
      c.font = `600 ${12 * share}px "Open Sans", sans-serif`, c.fillStyle = '#9ca3af', c.fillText(`${unit.name === 'main' ? 'Main' : 'Head'} unit, ${unit.size.toLocaleString('en')} bytes`, 10 * share, row - 10 * share);
    });
    points.forEach((p, i) => {
      const age = part * (points.length + 60) - i;
      if (age <= 0) return;
      const on = p === at, big = on ? 2.4 : 1 + Math.max(0, 1 - age / 60) * 2, w = Math.max(dot, p.wide) * (on ? 1.4 : 1) + (big - 1) * dot, h = dot * big;
      c.fillStyle = on || age < 40 ? '#ffe9b8' : GOLD, c.shadowColor = '#f6bb46aa', c.shadowBlur = 5 * share * big;
      c.fillRect(p.x + p.wide / 2 - w / 2, p.y + each / 2 - h / 2, w, h);
    });
    c.shadowBlur = 0;
  };
  drawn(where, w => {
    per = matchMedia('(max-width: 660px)').matches ? 640 : 960, canvas.width = Math.round(w * Math.min(devicePixelRatio, 3)), each = canvas.width / per, points = [], rows = 0;          // on a phone it is higher
    for (const unit of units) {
      for (const [from, size, patch] of unit.sites) points.push({ x: from % per * each, y: (rows + Math.floor(from / per)) * each, wide: size * each, size, unit: unit.name, about: unit.patches[patch] });
      rows += Math.ceil(unit.size / per);
    }
    canvas.height = Math.round(rows * each);
    paint();
  });
  canvas.onpointermove = canvas.onpointerdown = event => {
    const r = canvas.getBoundingClientRect(), share = canvas.width / r.width, x = (event.clientX - r.left) * share, y = (event.clientY - r.top) * share;
    let near = null, best = (24 * share) ** 2;
    for (const p of points) { const d = (p.x + p.wide / 2 - x) ** 2 + (p.y - y) ** 2; if (d < best) best = d, near = p; }
    if (near === at) return;
    at = near, paint();
    says.textContent = at ? `${at.about[1]} (${at.about[0]}, ${at.size} bytes in the ${at.unit} unit)` : usual;
  };
  canvas.onpointerleave = event => { if (event.pointerType === 'mouse') at = null, says.textContent = usual, paint(); };
  soon(where, () => run(1900, done => { part = done, paint(); }), '-80px');
}

export function show() {
  soon($('#compare'), compare, '600px');
  parts($('#parts'));
  soon($('#dits'), dits);
  soon($('#signal'), signal);
  document.querySelectorAll('[data-fix]').forEach(card => soon(card, fix));
  soon($('#map'), map);
  document.querySelectorAll('.bars').forEach(list => soon(list, () => list.classList.add('go'), '-40px'));
}
