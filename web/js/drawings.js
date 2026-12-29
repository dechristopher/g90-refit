// The radio from the front, the back and the left side of its head, 680 x 280 each. hot: names of the parts to point at, and "still" if they should not
// pulse. live: the parts of the front can be clicked, and have their names in data-key. The page lays its little screen over the glass of the front.

const label = (x, y, text, more = '') => `<text x="${x}" y="${y}" ${more}>${text}</text>`;
const part = (name, hot, inside) => `<g class="${hot.includes(name) ? hot.includes('still') ? 'hot still' : 'hot' : ''}">${inside}</g>`;
const ring = (x, y, r, more = '') => `<circle cx="${x}" cy="${y}" r="${r}" ${more}/>`;
const knob = (x, y, r, n, depth) => {
  const ribs = Array.from({ length: n }, (_, i) => {
    const a = i * 2 * Math.PI / n, at = d => `${(x + d * Math.cos(a)).toFixed(1)} ${(y + d * Math.sin(a)).toFixed(1)}`;
    return `M${at(r - depth)}L${at(r - 1.5)}`;
  }).join('');
  return `${ring(x, y, r, 'class="key"')}<path class="ribs" d="${ribs}"/>${ring(x, y, r - depth - 2, 'class="well"')}`;
};
const jack = (x, y) => ring(x, y, 14, 'class="key"') + ring(x, y, 6.5, 'class="glass"');
const plug = (x, y, to) => `<path class="cable" d="M${x} ${y + 62}${to}"/><rect class="cable" x="${x - 10}" y="${y + 14}" width="20" height="48" rx="5"/><path class="cable" d="M${x} ${y + 13}v-9"/>`;
const key = (name, inside) => `<g class="key-of" data-key="${name}">${inside}</g>`;
const svg = (name, inside, more = '') => `<svg viewBox="0 0 680 280" role="img" aria-label="${name}"${more}>${inside}</svg>`;

export function front(hot = [], live = false) {
  const keys = ['PRE', 'CMP', 'NB', 'AGC', 'VM'].map((name, i) => key(name, `<rect class="key" x="${168 + i * 52}" y="247" width="40" height="18" rx="9"/>${label(188 + i * 52, 259.7, name)}`)).join('');
  const upper = ['FUNC', 'MW', 'A/B'].map((name, i) => key(name, `<rect class="key" x="${445 + i * 54}" y="22" width="44" height="24" rx="5"/>${label(467 + i * 54, 37.7, name)}`)).join('');
  const right = ['TUNE', 'POW', 'KEY', 'LOCK'].map((name, i) => key(name, `<path class="key" d="M617 ${78 + i * 43}h32l11 12.5l-11 12.5h-32a4 4 0 0 1 -4 -4v-17a4 4 0 0 1 4 -4z"/>${label(633, 94.2 + i * 43, name)}`)).join('');
  return svg('The front of the G90', `
    <rect class="body" x="1" y="1" width="678" height="278" rx="16"/>
    ${part('volume', hot, `${key('VOL', knob(92, 76, 42, 40, 7))}${label(92, 24, 'VOL')}`)}
    ${part('power', hot, key('POWER', '<rect class="key" x="16" y="128" width="42" height="24" rx="12"/><path d="M37 133.5v6.5M32.8 136.2a6.2 6.2 0 1 0 8.4 0"/>'))}
    ${key('FILTER', knob(92, 208, 42, 40, 7))}
    ${label(168, 21.5, 'G90', 'class="name"')}${label(416, 21, 'HF TRANSCEIVER', 'class="end"')}
    <rect class="glass" x="160" y="28" width="264" height="210" rx="8"/>
    ${keys}${upper}${right}${key('DIAL', knob(521, 161, 82, 84, 6))}`, live ? ' class="live"' : '');
}

export function back(hot = []) {
  const pins = [[-10, -9], [0, -13], [10, -9], [-13, 2], [13, 2], [-8, 12], [8, 12]].map(([x, y]) => ring(478 + x, 126 + y, 2)).join('');
  return svg('The back of the G90', `
    <rect class="body" x="1" y="1" width="678" height="278" rx="12"/>
    ${Array.from({ length: 24 }, (_, i) => `<path class="ribs" d="M${54 + i * 25} 279v-26h11v26"/>`).join('')}
    <g class="big">
      <rect class="key" x="88" y="84" width="84" height="84" rx="9"/>${ring(130, 126, 31, 'class="well"')}${ring(130, 126, 22)}${ring(130, 126, 6, 'class="glass"')}
      ${[[99, 95], [161, 95], [99, 157], [161, 157]].map(([x, y]) => ring(x, y, 3.5)).join('')}${label(130, 70, 'ANT')}
      ${jack(248, 126)}${label(248, 98, 'KEY')}
      ${part('comm', hot, `${jack(318, 126)}${label(318, 98, 'COMM')}`)}
      ${jack(388, 126)}${label(388, 98, 'I/Q')}
      ${ring(478, 126, 32, 'class="key"')}${ring(478, 126, 23, 'class="well"')}${pins}${label(478, 80, 'ACC')}
      ${part('dc', hot, `<rect class="key" x="556" y="108" width="80" height="36" rx="5"/><rect class="glass" x="567" y="116" width="24" height="20" rx="2"/><rect class="glass" x="601" y="116" width="24" height="20" rx="10"/>${label(596, 95, 'DC IN')}`)}
      ${ring(596, 194, 15, 'class="key"')}<path d="M588 194h16"/>
    </g>
    ${hot.includes('comm') ? `<g class="hot still">${plug(318, 126, 'c0 52 -34 60 -34 92')}</g>` : ''}`);
}

export function side(hot = []) {
  return svg('The left side of the head', `
    <defs><linearGradient id="far"><stop offset="0" stop-color="#000"/><stop offset=".45" stop-color="#fff"/></linearGradient><mask id="fade"><path style="fill:url(#far);stroke:none" d="M0 0h680v280h-680z"/></mask></defs>
    <g transform="translate(-6)">
    <g mask="url(#fade)" transform="translate(6)"><g transform="translate(-6)"><path class="body" d="M0 44h340v192h-340"/>${Array.from({ length: 7 }, (_, i) => `<path class="ribs" d="M0 ${68 + i * 24}h340"/>`).join('')}</g></g>
    <path class="body" d="M340 30h74l96 -20a14 14 0 0 1 17 14v232a14 14 0 0 1 -17 14l-96 -20h-74z"/>
    <path class="key" d="M613 58h34a12 12 0 0 1 12 12v140a12 12 0 0 1 -12 12h-34z"/><path class="ribs" d="M623 58v164M633 58v164M643 58v164"/>
    <path class="well" d="M527 44h86v192h-86z"/>
    <path class="well" d="M432 62l70 -14a9 9 0 0 1 11 9v166a9 9 0 0 1 -11 9l-70 -14z"/>
    ${jack(484, 100)}<path d="M443 103v-3a9.5 9.5 0 0 1 19 0v3"/><rect x="441" y="102" width="5" height="9" rx="2"/><rect x="459" y="102" width="5" height="9" rx="2"/>
    ${part('head', hot, jack(484, 164))}<g class="${hot.includes('head') ? 'hot still' : ''}"><path d="M443 157h19v12h-19zM448 173.5h9"/></g>
    ${hot.includes('head') ? `<g class="hot still">${plug(484, 164, 'c0 30 -30 34 -30 58')}</g>` : ''}</g>`);
}
