// The site can change at any time, but what one can flash there is the latest release. So a page that is about to go out has to be able to use that one.
// web/firmware/refit.json is the release: from GitHub in .github/workflows/site.yml, and from "make build" on your computer.

import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { test } from 'node:test';
import { dated, putTogether, STOCK, UNITS, whatIs } from '../js/refit.js';

const file = path => new URL(path, import.meta.url), has = file('../firmware/refit.json'), release = existsSync(has) ? JSON.parse(readFileSync(has)) : null;
const NAMES = { main: 'Main', head: 'Disp' };

test('the page can read the release that it comes with', { skip: !release && 'there is none' }, () => {
  assert.equal(release.format, 1);
  assert.match(release.version, /^\d+\.\d+$/);
  for (const unit of Object.keys(UNITS)) {
    const { stock, refit, changes } = release.units[unit];
    assert.deepEqual(STOCK[stock.sha256], [unit, '1.81']);
    assert.match(refit.sha256, /^[0-9a-f]{64}$/);
    assert.ok(changes.length > 0);
    for (const [at, data] of changes) {
      const { length } = Buffer.from(data, 'base64');
      assert.ok(at % 16 === 0 && length > 0 && length % 16 === 0 && at + length <= refit.size, `${unit}: ${length} bytes at ${at}`);
    }
  }
});

for (const unit of Object.keys(UNITS)) {
  const xiegu = file(`../../firmware/stock/G90_${NAMES[unit]}Unit_Fw_V1.81.xgf`);
  test(`the page makes the file for the ${unit} unit`, { skip: !(release && existsSync(xiegu)) && 'there is no release, or no V1.81' }, async () => {
    const stock = new Uint8Array(readFileSync(xiegu)), about = release.units[unit];
    assert.deepEqual(await whatIs(stock, release), { sha: about.stock.sha256, unit, kind: 'stock', version: '1.81' });
    const made = await putTogether(release, unit, stock);      // it throws if a byte is another one
    assert.deepEqual(await whatIs(made, release), { sha: about.refit.sha256, unit, kind: 'refit', version: release.version });
    assert.equal((await whatIs(dated(release, made, new Date()), release)).kind, 'refit');
    assert.equal((await whatIs(Uint8Array.from([...made, ...made.subarray(0, 16)]), release)).kind, 'based');
  });
}
