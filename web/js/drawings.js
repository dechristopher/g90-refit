// The radio from the front, the back and the side of its head, as line drawings. hot: names of the parts to point at, and "still" if they should not blink.

const label = (x, y, text, more = '') => `<text x="${x}" y="${y}" ${more}>${text}</text>`;
const part = (name, hot, inside) => `<g class="part${hot.includes(name) ? hot.includes('still') ? ' hot still' : ' hot' : ''}">${inside}</g>`;
const knob = (x, y, r) => {
  const ribs = Array.from({ length: 24 }, (_, i) => {
    const a = i * Math.PI / 12, from = r - 5;
    return `M${(x + from * Math.cos(a)).toFixed(1)} ${(y + from * Math.sin(a)).toFixed(1)}L${(x + r * Math.cos(a)).toFixed(1)} ${(y + r * Math.sin(a)).toFixed(1)}`;
  }).join('');
  return `<circle cx="${x}" cy="${y}" r="${r}"/><path d="${ribs}"/><circle cx="${x}" cy="${y}" r="${r - 9}"/>`;
};
const jack = (x, y) => `<circle cx="${x}" cy="${y}" r="13"/><circle cx="${x}" cy="${y}" r="6"/>`;
const plug = (x, y) => `<path class="cable" d="M${x} ${y + 60}c0 26 -20 34 -46 34"/><rect class="cable" x="${x - 9}" y="${y + 18}" width="18" height="42" rx="4"/><path class="cable" d="M${x} ${y + 18}v-10"/>`;
const svg = (name, w, h, inside) => `<svg viewBox="0 0 ${w} ${h}" role="img" aria-label="${name}">${inside}</svg>`;

export function front(hot = []) {
  const keys = ['PRE', 'CMP', 'NB', 'AGC', 'VM'].map((name, i) => `<rect x="${182 + i * 43}" y="216" width="34" height="16" rx="8"/>${label(199 + i * 43, 227.5, name, 'class="tiny"')}`).join('');
  const upper = ['FUNC', 'MW', 'A/B'].map((name, i) => `<rect x="${412 + i * 46}" y="22" width="36" height="24" rx="4"/>${label(430 + i * 46, 37.5, name, 'class="tiny"')}`).join('');
  const right = ['TUNE', 'POW', 'KEY', 'LOCK'].map((name, i) => `<path d="M562 ${50 + i * 36}h30l10 11l-10 11h-30z"/>${label(579, 64.5 + i * 36, name, 'class="tiny"')}`).join('');
  return svg('The front of the G90', 640, 252, `
    <rect x="2" y="6" width="636" height="240" rx="12"/>
    ${part('volume', hot, `${knob(98, 68, 40)}${label(98, 21, 'VOL')}`)}
    ${part('power', hot, `<rect x="22" y="112" width="40" height="24" rx="12"/><path d="M42 117v7M37.5 119.5a7 7 0 1 0 9 0"/>`)}
    ${knob(98, 180, 40)}
    ${label(182, 27, 'G90', 'class="name"')}${label(392, 27, 'HF TRANSCEIVER', 'class="tiny end"')}
    <rect x="178" y="36" width="218" height="170" rx="9"/><rect x="190" y="46" width="194" height="150" rx="3" class="glass"/>
    ${keys}${upper}${right}
    <circle cx="478" cy="146" r="74"/><circle cx="478" cy="146" r="66"/>`);
}

export function back(hot = []) {
  return svg('The back of the G90', 640, 212, `
    <rect x="2" y="6" width="636" height="200" rx="8"/>
    <path d="M106 54h22l60 60v22l-22 0l-60 -60z" transform="translate(-9 6)"/><circle cx="138" cy="101" r="32" class="fill"/><circle cx="138" cy="101" r="24"/><circle cx="138" cy="101" r="7"/>${label(116, 38, 'ANT', 'class="name"')}
    ${jack(232, 100)}${label(232, 72, 'KEY')}
    ${part('comm', hot, `${jack(292, 100)}${label(292, 72, 'COMM')}${hot.includes('comm') ? plug(292, 100) : ''}`)}
    ${jack(352, 100)}${label(352, 72, 'I/Q')}
    <circle cx="424" cy="100" r="29"/><circle cx="424" cy="100" r="21"/>${label(424, 58, 'ACC')}
    ${[[-9, -8], [0, -12], [9, -8], [-12, 2], [12, 2], [-7, 11], [7, 11]].map(([dx, dy]) => `<circle cx="${424 + dx}" cy="${100 + dy}" r="1.8"/>`).join('')}
    ${part('dc', hot, `<rect x="512" y="82" width="70" height="28" rx="3"/><rect x="522" y="88" width="20" height="16"/><rect x="550" y="88" width="20" height="16" rx="8"/>${label(547, 66, 'DC IN')}`)}
    <circle cx="547" cy="152" r="21"/>
    ${Array.from({ length: 19 }, (_, i) => `<path d="M${120 + i * 22} 206v-14h10v14"/>`).join('')}`);
}

export function side(hot = []) {
  return svg('The left side of the head', 640, 252, `
    <path d="M2 40h250M2 60h250M2 80h250M2 100h250M2 150h250M2 170h250M2 190h250M2 210h250"/>
    <path d="M252 24h70l92 -18h92v240h-92l-92 -18h-70z"/><path d="M506 40h38c8 0 12 4 12 12v148c0 8 -4 12 -12 12h-38z"/><path d="M516 40v172M534 40v172"/>
    <path d="M340 62l80 -16c10 -2 16 4 16 12v138c0 8 -6 14 -16 12l-80 -16z"/>
    ${jack(398, 104)}<path d="M352 108v-5a9 9 0 0 1 18 0v5M352 108v5M370 108v5"/>
    ${part('head', hot, `${jack(398, 162)}<circle cx="361" cy="160" r="4"/><path d="M353 170a8 8 0 0 1 16 0"/>${hot.includes('head') ? plug(398, 162) : ''}`)}`);
}
