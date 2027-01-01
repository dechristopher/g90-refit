// The radio from the front, the back and the left side of its head, 860 x 320 each, to the measures of the drawings in Xiegu's manual: 6.17 to a millimeter.
// The back is that of the newer radios, with the red and black DC connector. hot: names of the parts to point at, and "still" if they should not pulse.
// live: the parts of the front can be clicked, and have their names in data-key. The page lays its little screen over the glass of the front.

const label = (x, y, text, more = '') => `<text x="${x}" y="${y}" ${more}>${text}</text>`;
const part = (name, hot, inside) => `<g class="${hot.includes(name) ? hot.includes('still') ? 'hot still' : 'hot' : ''}">${inside}</g>`;
const ring = (x, y, r, more = '') => `<circle cx="${x}" cy="${y}" r="${r}" ${more}/>`;
const box = (x, y, w, h, r, more = '') => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" ${more}/>`;
const key = (name, inside) => `<g class="key-of" data-key="${name}">${inside}</g>`;
const svg = (name, inside, more = '') => `<svg viewBox="0 0 860 320" role="img" aria-label="${name}"${more}>${inside}</svg>`;
const times = (n, draw) => Array.from({ length: n }, (_, i) => draw(i)).join('');
/** A place at this distance from the center, by the clock: 0 is up, 90 is right. */
const at = (x, y, d, degrees) => { const a = degrees * Math.PI / 180; return [x + d * Math.sin(a), y - d * Math.cos(a)].map(n => +n.toFixed(1)); };
const hexagon = (x, y, r) => `<path d="M${Array.from({ length: 6 }, (_, i) => at(x, y, r, 60 * i).join(' ')).join('L')}z"/>`;
const screw = (x, y, r = 13) => `<g class="screw">${ring(x, y, r)}${hexagon(x, y, r * .45)}</g>`;

/** One of the two small knobs, with twelve grooves and its white line. */
const knob = (x, y, to) => `<path class="key" d="M${at(x, y, 45.5, 5).join(' ')}${times(12, i => `A45.5 45.5 0 0 1 ${at(x, y, 45.5, 30 * i + 25).join(' ')}Q${[...at(x, y, 40.5, 30 * i + 30), ...at(x, y, 45.5, 30 * i + 35)].join(' ')}`)}z"/>`
  + `${ring(x, y, 34, 'class="well"')}<path class="line" d="M${at(x, y, 20, to).join(' ')}L${at(x, y, 41, to).join(' ')}"/>`;
const jack = (x, y) => ring(x, y, 20, 'class="nut"') + ring(x, y, 11.5, 'class="glass"');
/** The plug of the USB cable, halfway in its jack: the tip is in the dark already, and the ring and the sleeve can be seen, with the black between them.
 *  turn: how it leans, in degrees. body: how long its grip is. to: the way of the cable from there. */
const plug = (x, y, turn, body, to) => `<g class="hot still" transform="rotate(${turn} ${x} ${y})"><path class="cable" d="M${x} ${y + body + 52}${to}"/>
  <path class="shaft" d="M${x - 7.5} ${y + 40}v-33.5h15v33.5z"/><path class="tip" d="M${x - 7.5} ${y + 5}c0 -2 2.5 -2.5 2.5 -4.5s-1.5 -2.5 -1.5 -4c0 -2.5 4 -5 6.5 -5s6.5 2.5 6.5 5c0 1.5 -1.5 2 -1.5 4s2.5 2.5 2.5 4.5z"/>
  <path class="band" d="M${x - 7.5} ${y + 6.4}h15M${x - 7.5} ${y + 16.5}h15"/>
  <path class="cable cuff" d="M${x - 11} ${y + body + 38}h22l-3 15h-16z"/>${box(x - 18, y + 31, 36, body + 8, 7, 'class="cable"')}
  <path class="grip" d="${times(3, i => `M${x - 8.5} ${y + 35 + body / 2 + 7.5 * (i - 1)}h17`)}"/></g>`;
/** What sticks out at both sides: the handles of the head. */
const handles = () => [0, 1].map(right => `<g${right ? ' transform="matrix(-1 0 0 1 860 0)"' : ''}><path class="metal" d="M62 14L18 4.5a6 6 0 0 0 -7 6v299a6 6 0 0 0 7 6L62 306zM34 45l14 3a6 6 0 0 1 5 6v212a6 6 0 0 1 -5 6l-14 3a5 5 0 0 1 -6 -5v-220a5 5 0 0 1 6 -5z" fill-rule="evenodd"/><path class="ribs" d="M18 6v308"/></g>`).join('');

export function front(hot = [], live = false) {
  const lower = [['PRE', 'ATT'], ['CMP', 'F-L'], ['NB', 'F-H'], ['AGC', 'SPL'], ['VM']].map(([name, second], i) => {
    const x = 272.5 + 57.6 * i;
    return key(name, `${box(x - 23, 262.5, 46, 24.5, 12.25, 'class="key rim"')}${label(x, 278.9, name)}`) + (second ? label(x + 1, 299.5, second, 'class="under"') : ring(x, 295, 2.2, 'class="ink"'));
  }).join('');
  const upper = [['FUNC'], ['MW', 'MC'], ['A/B', 'A▸B']].map(([name, second], i) => {
    const x = 557.6 + 57.6 * i;
    return key(name, box(x - 21.75, 45.8, 43.5, 30, 5, 'class="key rim"') + (second ? label(x - 17, 59, name, 'class="two"') + label(x + 17.5, 70, `•${second}`, 'class="two end"') : label(x, 64.8, name)));
  }).join('');
  const right = ['TUNE', 'POW', 'KEY', 'LOCK'].map((name, i) => {
    const y = 96 + 42.4 * i;
    return key(name, `<path class="key rim" d="M719.7 ${y - 15}h33.3l15.8 15l-15.8 15h-33.3a4 4 0 0 1 -4 -4v-22a4 4 0 0 1 4 -4z"/>${label(738, y + 4, name)}`) + ring(781.3, y, 2.2, 'class="ink"');
  }).join('');
  const above = [['MODE left', 295], ['MODE right', 355.7], ['BAND left', 419], ['BAND right', 480]].map(([name, x]) => key(name, box(x - 18.5, 8, 37, 14, 3, 'class="key"') + box(x - 27, 0, 54, 16, 0, 'class="touch"'))).join('');
  return svg('The front of the G90', `
    ${handles()}${above}
    <path class="metal" d="M134 15c2 -11 33 -11 35 0zM692 15c2 -11 33 -11 35 0zM134 304c2 11 33 11 35 0zM692 304c2 11 33 11 35 0z"/>
    ${box(60, 15, 740, 289, 9, 'class="body"')}
    ${screw(85.5, 41)}${screw(774.5, 41)}${screw(85.5, 278)}${screw(774.5, 278)}
    <path class="print" d="M153.5 37a57.5 57.5 0 0 0 -34 38M196.5 37a57.5 57.5 0 0 1 34 38"/><path class="ink" d="M116 69l9 2l-6.5 11zM234 69l-9 2l6.5 11z"/>
    ${part('volume', hot, `${key('VOL', knob(175, 90, -58))}${label(175, 38.5, 'VOL', 'class="under"')}`)}
    ${ring(111, 105, 10, 'class="lamp on"')}
    ${part('power', hot, key('POWER', `${box(86.5, 144, 49, 30, 15, 'class="key rim"')}<path class="sign" d="M111 151.5v7M106.3 154a7.2 7.2 0 1 0 9.4 0"/>`))}
    ${label(219, 163.5, 'XIEGU', 'class="maker"')}
    ${times(9, i => ring(...at(175, 229, 54.5, 31 * i - 124), i % 8 ? 2 : 3, 'class="ink"'))}
    ${key('FILTER', knob(175, 229, -115))}
    ${label(272.5, 43.5, 'G90', 'class="name"')}${label(490, 43.5, 'HF TRANSCEIVER', 'class="end kind"')}
    ${box(266.5, 52.5, 242.5, 199.5, 13, 'class="glass"')}
    ${lower}${upper}
    <path class="print" d="M557.6 79.5v5"/>${ring(557.6, 97.5, 10, 'class="lamp func"')}${ring(672.8, 97.5, 10, 'class="lamp up"')}
    ${box(547.6, 112.5, 20, 15.5, 3, 'class="print"')}${label(560.5, 124.5, 'F', 'class="f"')}<path class="ink" d="M672.8 112.5l8.5 15.5h-17z"/>
    ${right}${label(716, 288, 'SDR', 'class="sdr"')}
    ${key('DIAL', `${ring(615.2, 205, 76, 'class="key"')}${ring(615.2, 205, 57, 'class="well"')}${times(14, i => ring(...at(615.2, 205, 48, 360 / 14 * i), 2.6, 'class="dimple"'))}${ring(615.2, 205, 38, 'class="hollow"')}<path class="ribs" d="M${at(615.2, 205, 76, -12).join(' ')}L${at(615.2, 205, 69, -12).join(' ')}"/>`)}`, live ? ' class="live"' : '');
}

export function back(hot = []) {
  const pins = [[-5, -11], [5, -11], [-13, -1], [-3, -1], [13, -1], [-10.5, 9], [0, 9], [10.5, 9]].map(([x, y]) => ring(527 + x, 118 + y, 2.4, 'class="glass"')).join('');
  const pole = (x, name) => `${box(x, 92, 50, 52, 3, `class="${name}"`)}<path class="${name}" d="M${x + 9} 100h32v14h-32zM${x + 5} 120h40v20h-40z"/><path class="metal" d="M${x + 14} 117h22"/>`;
  const fins = times(6, i => box(47, 68 + i * 32, 16, 17, 5) + box(797, 68 + i * 32, 16, 17, 5));
  return svg('The back of the G90', `
    <g class="far">${handles()}</g>
    <g class="metal">${fins}${box(40, 22, 11, 275, 4)}${box(809, 22, 11, 275, 4)}<path d="M134 15c2 -11 33 -11 35 0zM692 15c2 -11 33 -11 35 0zM134 304c2 11 33 11 35 0zM692 304c2 11 33 11 35 0z"/></g>
    ${box(60, 15, 740, 289, 7, 'class="body"')}
    ${screw(85, 41, 16)}${screw(775, 41, 16)}${screw(85, 276, 16)}${screw(775, 276, 16)}
    <g class="big">
      <path class="steel" d="M113 98h66c20 0 34 9 45 28l38 58a21 21 0 0 1 -17 35h-66c-20 0 -36 -9 -46 -28l-38 -61a21 21 0 0 1 18 -32z"/>${screw(113, 120, 16)}${screw(245, 199, 16)}
      ${ring(179, 158, 50, 'class="steel"')}<path class="ribs" d="${times(32, i => `M${at(179, 158, 49, 11.25 * i).join(' ')}L${at(179, 158, 41, 11.25 * i).join(' ')}`)}"/>${ring(179, 158, 38, 'class="white"')}${ring(179, 158, 18, 'class="steel"')}${ring(179, 158, 12, 'class="glass"')}
      ${label(181, 77, 'ANT', 'class="large"')}
      ${jack(277, 117)}${label(278, 78, 'KEY')}
      ${part('comm', hot, `${jack(357, 117)}${label(358, 78, 'COMM')}`)}
      ${jack(437, 117)}${label(437, 78, 'I/Q')}
      <path class="steel" d="M503 83a42.5 42.5 0 0 1 48 0a42.5 42.5 0 0 1 0 70a42.5 42.5 0 0 1 -48 0a42.5 42.5 0 0 1 0 -70z"/>${ring(527, 118, 30, 'class="glass"')}${ring(527, 118, 23, 'class="well"')}${pins}<path class="glass" d="M522 141v-7h10v7"/>${label(530, 66, 'ACC')}
      ${part('dc', hot, `${pole(631, 'black')}${pole(682, 'red')}${label(680, 77, 'DC IN', 'class="large"')}`)}${screw(609, 116, 16)}${screw(753, 116, 16)}
      ${times(10, i => box(293 + 37 * i, 204, 12, 75, 6, 'class="glass"'))}
      ${ring(699, 236, 35, 'class="steel"')}<path class="ribs" d="${times(40, i => `M${at(699, 236, 34.5, 9 * i).join(' ')}L${at(699, 236, 31, 9 * i).join(' ')}`)}"/>${ring(699, 236, 29, 'class="steel"')}<path class="print" d="M699 274v7M690 281.5h18M693.5 286h11M697 290.5h4"/>
      ${box(123, 243, 106, 37, 3, 'class="tag"')}<path class="bars" d="${times(27, i => i * i % 7 % 3 ? `M${133 + 3.3 * i} 250v23` : '')}"/>
    </g>
    ${hot.includes('comm') ? plug(357, 117, 0, 38, 'c0 56 -40 60 -40 120') : ''}`);
}

export function side(hot = []) {
  const ribbed = (y, h) => `${box(594, y, 66, h, 4, 'class="key"')}<path class="ribs" d="${[.12, .3, .5, .7, .88].map(part => `M596 ${(y + h * part).toFixed(1)}h64`).join('')}"/>`;
  return svg('The left side of the head', `
    <defs><linearGradient id="far"><stop offset="0" stop-color="#000"/><stop offset=".4" stop-color="#fff"/></linearGradient><mask id="fade"><path style="fill:url(#far);stroke:none" d="M0 0h860v320h-860z"/></mask>
      <clipPath id="hole">${box(574, 47, 80.5, 228, 9)}</clipPath></defs>
    <g mask="url(#fade)">
      <path class="metal" d="M284 21.8c2 -13 35 -13 37 0zM140 21.8c2 -13 35 -13 37 0z"/>
      <path class="body" d="M-9 21.8h342v284h-342z"/><path class="ribs" d="M-9 34h342M-9 294h342"/>
    </g>
    <path class="body" d="M333 16h220v286h-220z"/><path class="ribs" d="M333 27h200M333 291h200"/>
    <g mask="url(#fade)"><path class="well" d="M-9 74h398v174h-398z"/>${times(5, i => box(-20, 79 + 36.2 * i, 411, 19, 4, 'class="key"') + `<path class="ribs" d="M-9 ${84.5 + 36.2 * i}h396"/>`)}</g>
    <g clip-path="url(#hole)"><path class="glass" d="M574 47h81v228h-81z"/><path class="body" d="M560 16h18v286h-18z"/><path class="key" d="M578 92h5v28h-5zM578 146h6v26h-6zM578 262h5v20h-5zM578 48h4v14h-4z"/>${box(582, 130, 90, 152, 4, 'class="well"')}${ribbed(44, 92)}${ribbed(183, 92)}</g>
    <path class="metal" fill-rule="evenodd" d="M331 34.5h104c10 0 14 -3 22 -6l53 -20c6 -2.5 10 -4 18 -4h166a6 6 0 0 1 6 6v302a6 6 0 0 1 -6 6h-166c-8 0 -12 -1.5 -18 -4l-53 -19c-8 -3 -12 -6 -22 -6h-104a6 6 0 0 1 -6 -6v-35.5h64.5v-169h-64.5v-38a6 6 0 0 1 6 -6z
      M424 78a9 9 0 0 0 -9 9v149a9 9 0 0 0 9 9h16c6 0 9 1 14 3l64 22a11 11 0 0 0 14.5 -10v-196a11 11 0 0 0 -14.5 -10l-64 21c-5 2 -8 3 -14 3z
      M583 47a9 9 0 0 0 -9 9v210a9 9 0 0 0 9 9h62.5a9 9 0 0 0 9 -9v-210a9 9 0 0 0 -9 -9z"/>
    <path class="ribs" d="M553.5 5v313M688 5v313M416 97h116M416 109h116"/>
    ${screw(350, 56, 17)}${screw(350, 265, 17)}
    <g class="screw">${ring(439, 131, 11)}<path d="M434.5 131h9M439 126.5v9"/></g>
    ${jack(487, 165)}<g class="sign"><path d="M431 168v-4a11.5 11.5 0 0 1 23 0v4"/>${box(429, 166, 6, 11, 2, 'class="ink"')}${box(450, 166, 6, 11, 2, 'class="ink"')}</g>
    ${part('head', hot, jack(487, 227))}
    <g class="${hot.includes('head') ? 'hot still' : 'sign'}">${ring(442.5, 227, 14)}<circle class="ink" cx="442.5" cy="226" r="4"/><path class="ink" d="M433.5 237.5a10.5 10.5 0 0 1 18 0a14 14 0 0 1 -18 0z"/></g>
    ${hot.includes('head') ? plug(487, 227, -32, 30, 'c0 14 -4 20 -8 40') : ''}`);
}
