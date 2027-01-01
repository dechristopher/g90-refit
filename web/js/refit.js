// What a firmware file is, and how a release and Xiegu's own V1.81 make the file that goes into the radio.
//
// Firmware files are encrypted 16 bytes at a time, each block for itself. So whatever Refit leaves alone is the same in the stock file and in ours, and a
// release only has the other blocks. Nothing here needs the key. g90fw makes the releases, and can put them together as well.

export const UNITS = { main: 'Main unit', head: 'Head unit' };

// The first block has the addresses where a unit's firmware starts. It is the same in stock V1.81 and in all that is made from it.
const BEGINS = { main: 'fa98d1b825a673bbf87e0ae68db115a4', head: '468abfbf0e909dbf8a6f2da7a079cf99' };

// Xiegu's firmware, by SHA-256. V1.81 is what Refit is made for; the others are here so that nobody sends one to the wrong unit.
export const STOCK = {
  'deeeece60f0f8091d83e315f1ea95e96e56f594f391d2b3c6e1e60a7fc8d71ac': ['main', '1.81'],
  '8d48b9f23dbd75453c621cbf49fe50b30ba84d70564a3f97035e33cf4bbeb334': ['head', '1.81'],
  '8ab40d9e2bdc40391299227827295acd8c9a6e8b249d449c70a52a6aa0657895': ['main', '1.80b01'],
  'b0730b08500dfdd2ba767b390cd349606252b0b44fbba7de3130f192a1493f3a': ['head', '1.80'],
  'e360a1dc02e779b78e735de2e8c8be5c90cd78b0f9d9aa3ec85d78cb633175a6': ['main', '1.79b03'],
  '13f9386daa0f1477ca673dc6a45e3351be70aeaadfd09d5fdccc28015a70ffe7': ['head', '1.79b03'],
  '63194c1cd30bd605f70e61e038fb5c1b989b0c9618033100011c33c20e33cc17': ['main', '1.79b02'],
  'b79fa5c5935e17c9033e241db1a72d7e2650209311d78e9833e890eff0670076': ['head', '1.79b02'],
  'a2e5974f3a2a5ff0194b29687edc9812b19ad4a80e05b23ad464ab4c3536018c': ['main', '1.78b2021123101'],
  'cdab25c6eeaa9fff9c9d5c39a2a965f163888dd7913c40fce75cc913545e4c9a': ['main', '1.78b01'],
  '79b20bd5f6e4705c4eedb735a16777c1ff5f4d25b1bed088a8fbbac052d1dc8e': ['head', '1.78b01'],
  '14461f1c527d3f7c1f6878861654fdf4486787694bcfe929b79d2ae84a292fb7': ['head', '1.77b2021032102'],
  'aea4114c4443cd2ca0a71cdf06fbed1e60e5a10ebdd9fc378ef2b2ff4c5a251d': ['main', '1.77b2021032101'],
  '25d008dea86eba53cb16eef3e7823be605c2ad20477d3be5a77018e3f783dca3': ['main', '1.04'],
  'b2c521f6358ed3f54f8d775fee53e867dbff74ef0431ea5680640f2cfe4b07b9': ['head', '1.04'],
};

/** What a block of 16 bytes looks like, as a text that a Map can find. */
const looks = (bytes, at) => String.fromCharCode(...bytes.subarray(at, at + 16));

/**
 * The file with this day in it, for the Version page of the radio, or as it was built without one. The year, the month and the day have a block each,
 * and a release brings along what these look like: first with no day, then for each year, month and day. A file without them stays as it is.
 */
export function dated(release, file, day) {
  const { from, years, months, days } = release?.flashed ?? {}, made = file.slice();
  if (!from) return made;
  let now = day ? [day.getFullYear() - from + 1, day.getMonth() + 1, day.getDate()] : [0, 0, 0];
  if (now[0] < 1 || now[0] >= years.length) now = [0, 0, 0];
  const known = new Map([years, months, days].flatMap((list, n) => list.map(block => [atob(block), fromBase64(list[now[n]])])));
  for (let at = 0; at + 16 <= made.length; at += 16) {
    const block = known.get(looks(made, at));
    if (block) made.set(block, at);
  }
  return made;
}

const hex = bytes => Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
const fromBase64 = text => Uint8Array.from(atob(text), c => c.charCodeAt(0));

export async function sha256(bytes) {
  return hex(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)));
}

/** { sha, unit: 'main' | 'head' | null, kind: 'stock' | 'refit' | 'based' | 'unknown', version } */
export async function whatIs(bytes, release) {
  const sha = await sha256(bytes);
  if (STOCK[sha]) {
    const [unit, version] = STOCK[sha];
    return { sha, unit, kind: 'stock', version };
  }
  const unit = Object.keys(BEGINS).find(name => BEGINS[name] === hex(bytes.subarray(0, 16))) ?? null;
  const built = release ? await sha256(dated(release, bytes)) : '';      // it may have the day on which somebody has saved it
  if (release && Object.values(release.units).some(about => about.refit.sha256 === built)) return { sha, unit, kind: 'refit', version: release.version };
  if (!unit || bytes.length % 16) return { sha, unit: null, kind: 'unknown' };
  return { sha, unit, kind: 'based' };
}

const wrong = text => Object.assign(new Error(text), { code: 'file' });
/** The file to flash, but for the day. Throws if the stock file is another one, or if the result is not exactly what the release promises. */
export async function putTogether(release, unit, stock) {
  const about = release.units[unit];
  if (await sha256(stock) !== about.stock.sha256) throw wrong('This is not the stock V1.81 for the ' + UNITS[unit].toLowerCase() + '.');
  const made = new Uint8Array(about.refit.size);
  made.set(stock.subarray(0, made.length));
  for (const [at, data] of about.changes) made.set(fromBase64(data), at);
  if (await sha256(made) !== about.refit.sha256) throw wrong('The patched file is not correct. Reload the page and try again.');
  return made;
}
