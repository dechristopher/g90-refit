// The little screen on the page: 160 x 128 pixels like the G90's, with a meter that shows how far it is, and a waterfall that never stops.

const WIDTH = 160, HEIGHT = 128;
const C = { back: '#000', text: '#fff', gold: '#f6bc45', green: '#00ff00', gray: '#8c8c92', dim: '#3a3a40', red: '#ff4040', blue: '#6accff', yellow: '#ffff00' };

// The usual 5 x 7 letters, a column a byte, from the space to z
const LETTERS = ('0000000000 00005f0000 0007000700 147f147f14 242a7f2a12 2313086462 3649562050 0008070300 001c224100 0041221c00 2a1c7f1c2a 08083e0808 0080703000 '
  + '0808080808 0000606000 2010080402 3e5149453e 00427f4000 7249494946 2141494d33 1814127f10 2745454539 3c4a494931 4121110907 3649494936 464949291e 0000140000 '
  + '0040340000 0008142241 1414141414 0041221408 0201590906 3e415d594e 7c1211127c 7f49494936 3e41414122 7f4141413e 7f49494941 7f09090901 3e41415173 7f0808087f '
  + '00417f4100 2040413f01 7f08142241 7f40404040 7f021c027f 7f0408107f 3e4141413e 7f09090906 3e4151215e 7f09192946 2649494932 03017f0103 3f4040403f 1f2040201f '
  + '3f4038403f 6314081463 0304780403 6159494d43 007f414141 0204081020 004141417f 0402010204 4040404040 0003070800 2054547840 7f28444438 3844444428 384444287f '
  + '3854545418 00087e0902 18a4a49c78 7f08040478 00447d4000 2040403d00 7f10284400 00417f4000 7c04780478 7c08040478 3844444438 fc18242418 18242418fc 7c08040408 '
  + '4854545424 04043f4424 3c4040207c 1c2040201c 3c4030403c 4428102844 4c9090907c 4464544c44').split(' ').map(hex => hex.match(/../g).map(byte => parseInt(byte, 16)));

// Noise is dark blue, stations go over cyan and yellow to red, as in the radio
const HEAT = Array.from({ length: 37 }, (_, level) => {
  const stops = [[0, 0, 90], [0, 60, 255], [0, 220, 255], [255, 255, 0], [255, 60, 0], [190, 0, 0]], at = Math.min(level / 36 * 5, 4.999), i = Math.floor(at);
  return stops[i].map((from, c) => Math.round(from + (stops[i + 1][c] - from) * (at - i)));
});
const STATIONS = [[17, 26, 7], [44, 15, 5], [71, 32, 9], [96, 19, 6], [118, 13, 4], [141, 29, 8]];             // column, level, and how fast its dits are

/** A figure in the tall digits of the radio's screen, as a drawing. */
export function digits(text) {
  let d = '', x = 0;
  for (const letter of text) {
    if (letter === '.') { d += `M${x} 18h2v3h-2z`, x += 4; continue; }
    LETTERS[letter.charCodeAt(0) - 32].forEach((bits, i) => { for (let j = 0; j < 7; j++) if (bits >> j & 1) d += `M${x + 2 * i} ${3 * j}h2v3h-2z`; });
    x += 12;
  }
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', `0 0 ${x - 2} 21`), svg.setAttribute('role', 'img'), svg.setAttribute('aria-label', text);
  svg.innerHTML = `<path d="${d}"/>`;
  return svg;
}

export class Lcd {
  constructor(canvas) {
    this.canvas = canvas;
    this.c = Object.assign(document.createElement('canvas'), { width: WIDTH, height: HEIGHT }).getContext('2d');
    this.fall = Array.from({ length: 44 }, () => new Uint8Array(WIDTH).fill(5));
    this.levels = new Float32Array(WIDTH).fill(6);
    this.show = { unit: '', line: '', big: '', meter: null, tiles: [], note: '' };                      // meter: 0 to 1, or null for the band
    this.tick = 0;
    this.calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
    for (let i = 0; i < 44; i++) this.listen();
    this.draw();
    if (!this.calm) this.timer = setInterval(() => { this.listen(), this.draw(); }, 85);           // the radio's own pace
  }

  /** Every pixel as a square of whole pixels of the display, at least as large as the picture will be. The browser takes care of the rest. */
  enlarge() {
    const wide = this.canvas.clientWidth;
    if (!wide) return;                                         // not in sight
    const times = Math.max(1, Math.ceil(wide * devicePixelRatio / WIDTH - 0.01)), out = this.canvas.getContext('2d');
    if (this.canvas.width !== WIDTH * times) this.canvas.width = WIDTH * times, this.canvas.height = HEIGHT * times;
    out.imageSmoothingEnabled = false;
    out.drawImage(this.c.canvas, 0, 0, WIDTH * times, HEIGHT * times);
  }

  /** unit: small, at the left. line: what happens. big: a number, as the frequency is, and larger with a %. meter: 0 to 1. tiles: [[text, colour]]. note: below it */
  set(show) {
    Object.assign(this.show, show);
    this.draw();
  }

  listen() {
    this.tick++;
    const row = new Uint8Array(WIDTH);
    for (let x = 0; x < WIDTH; x++) row[x] = 5 + Math.random() * 3 + Math.random() * 4;
    for (const [x, level, speed] of STATIONS)
      if (Math.sin(this.tick * speed / 11 + x) + Math.sin(this.tick * speed / 29) > -0.4) row[x] = level, row[x + 1] = level * 0.7, row[x - 1] = level * 0.55;
    this.fall.pop(), this.fall.unshift(row);
    for (let x = 0; x < WIDTH; x++) this.levels[x] = row[x] > this.levels[x] ? row[x] : this.levels[x] * 0.8 + row[x] * 0.2;
  }

  box(x, y, w, h, colour) { this.c.fillStyle = colour, this.c.fillRect(x, y, w, h); }
  print(text, x, y, colour, wide = 1, tall = 1) {
    this.c.fillStyle = colour;
    for (const letter of text) {
      const columns = LETTERS[letter.charCodeAt(0) - 32] ?? LETTERS[31];
      columns.forEach((bits, i) => { for (let j = 0; j < 8; j++) if (bits >> j & 1) this.c.fillRect(x + i * wide, y + j * tall, wide, tall); });
      x += 6 * wide;
    }
  }
  right(text, x, y, colour, wide = 1, tall = 1) { this.print(text, x - 6 * wide * text.length + wide, y, colour, wide, tall); }

  draw() {
    const { unit, line, big, meter, tiles, note } = this.show;
    this.box(0, 0, WIDTH, HEIGHT, C.back);
    let x = 2;
    for (const [text, colour] of tiles) {
      const w = 6 * text.length + 5;
      this.box(x + 1, 1, w - 2, 11, colour), this.box(x, 2, w, 9, colour);
      this.print(text, x + 3, 3, '#000');
      x += w + 3;
    }
    if (note) this.right(note, 157, 3, C.text);
    this.print(unit, 3, 18, C.gray);
    this.print(line, 3, 30, C.gold);
    if (big.endsWith('%')) this.right('%', 156, 26, C.text, 2, 3), this.right(big.slice(0, -1), 143, 14, C.text, 4, 5);          // how far it is, to be read from afar
    else this.right(big, 156, 17, C.text, 2, 3);
    this.meter(meter ?? (this.levels[80] + this.levels[81] + this.levels[72]) / 60, meter === null);
    this.scope();
    this.enlarge();
  }

  meter(part, scale) {                                         // the S-meter, or without its scale how far it is
    const lit = Math.round(part * 36);
    if (!scale) {
      for (let i = 0; i < 39; i++) this.box(3 + i * 4, 53, 3, 8, i < part * 39 ? C.green : C.dim);
      return;
    }
    this.print('S', 2, 50, C.gray);
    ['1', '3', '5', '7', '9', '+20', '+40', '+60'].forEach((label, i) => this.print(label, [12, 28, 44, 60, 76, 92, 114, 136][i], 43, C.gray));
    for (let i = 0; i < 36; i++) this.box(12 + i * 4, 52, 3, 8, i < lit ? i < 22 ? C.green : i < 27 ? C.yellow : C.red : C.dim);
  }

  scope() {
    const TOP = 64, BOTTOM = 84;
    for (let y = TOP; y <= BOTTOM; y += 5) this.box(0, y, WIDTH, 1, '#1c1c20');
    for (let gx = 20; gx < WIDTH; gx += 20) this.box(gx, TOP, 1, 20, '#1c1c20');
    for (let sx = 0; sx < WIDTH; sx++) {
      const h = Math.round(this.levels[sx] / 36 * 20);
      this.box(sx, BOTTOM - h, 1, h, '#004000'), this.box(sx, BOTTOM - h, 1, 1, '#00be00');
    }
    const picture = this.c.createImageData(WIDTH, HEIGHT - BOTTOM);
    this.fall.slice(0, HEIGHT - BOTTOM).forEach((row, y) => row.forEach((level, sx) => {
      picture.data.set([...HEAT[level], 255], 4 * (y * WIDTH + sx));
    }));
    this.c.putImageData(picture, 0, BOTTOM);
  }
}
