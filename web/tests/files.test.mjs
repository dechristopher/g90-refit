import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { test } from 'node:test';
import { deflateRawSync } from 'node:zlib';
import { putTogether, sha256, STOCK, whatIs } from '../js/refit.js';
import { firmwareIn, isZip } from '../js/zip.js';

const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const some = (size, seed) => Uint8Array.from({ length: size }, (_, i) => Math.imul(i + seed, 2654435761) >>> 24);

/** A release for a stock file of ours: two blocks are others, and 48 bytes are new. */
function example() {
  const stock = some(1600, 1), made = new Uint8Array(1648);
  made.set(stock);
  const changes = [[32, some(16, 5)], [800, some(32, 6)], [1600, some(48, 7)]].map(([at, data]) => (made.set(data, at), [at, Buffer.from(data).toString('base64')]));
  const about = { stock: { size: 1600, sha256: sha(stock) }, refit: { size: 1648, sha256: sha(made) }, changes };
  return { stock, made, release: { version: '2.0', units: { main: about } } };
}

test('a release and the stock file make the file to flash', async () => {
  const { stock, made, release } = example();
  assert.deepEqual(await putTogether(release, 'main', stock), made);
  assert.deepEqual(await whatIs(made, release), { sha: sha(made), unit: null, kind: 'refit', version: '2.0' });
});

test('any other stock file, and a damaged release, are refused', async () => {
  const { stock, release } = example();
  await assert.rejects(putTogether(release, 'main', stock.with(700, stock[700] ^ 1)), /not the stock V1.81 for the main unit/);
  release.units.main.changes[1][0] += 16;
  await assert.rejects(putTogether(release, 'main', stock), /patched file is not correct/);
});

/** As a zip program writes it. */
function zip(files, { comment = '' } = {}) {
  const parts = [], list = [];
  let at = 0;
  for (const [name, data, stored] of files) {
    const n = Buffer.from(name), packed = stored ? Buffer.from(data) : deflateRawSync(data), head = Buffer.alloc(30), entry = Buffer.alloc(46);
    head.writeUInt32LE(0x04034b50, 0), head.writeUInt16LE(stored ? 0 : 8, 8), head.writeUInt16LE(n.length, 26), head.writeUInt16LE(4, 28);
    entry.writeUInt32LE(0x02014b50, 0), entry.writeUInt16LE(stored ? 0 : 8, 10), entry.writeUInt32LE(packed.length, 20), entry.writeUInt32LE(data.length, 24);
    entry.writeUInt16LE(n.length, 28), entry.writeUInt32LE(at, 42);
    parts.push(head, n, Buffer.alloc(4), packed), list.push(entry, n);
    at += 34 + n.length + packed.length;
  }
  const names = Buffer.concat(list), end = Buffer.alloc(22), c = Buffer.from(comment);
  end.writeUInt32LE(0x06054b50, 0), end.writeUInt16LE(files.length, 10), end.writeUInt32LE(names.length, 12), end.writeUInt32LE(at, 16), end.writeUInt16LE(c.length, 20);
  return new Uint8Array(Buffer.concat([...parts, names, end, c]));
}

test('firmware is found in zip files, also in one inside another', async () => {
  const main = some(5000, 2), head = some(3000, 3);
  const inner = zip([['G90_DispUnit.xgf', head]]);
  const file = zip([['G90 V1.81/readme.pdf', some(99, 1)], ['G90 V1.81/G90_MainUnit.XGF', main], ['__MACOSX/._G90_MainUnit.xgf', some(20, 1), true], ['G90 V1.81/head.zip', inner, true]], { comment: 'PK' });
  assert.ok(isZip(file) && !isZip(main));
  const found = await firmwareIn('download.zip', file);
  assert.deepEqual(found.map(f => f.name), ['G90_MainUnit.XGF', 'G90_DispUnit.xgf']);
  assert.deepEqual(found.map(f => f.bytes), [main, head]);
  assert.deepEqual(await firmwareIn('x.xgf', main), [{ name: 'x.xgf', bytes: main }]);
  assert.deepEqual(await firmwareIn('x.pdf', main), []);
  await assert.rejects(firmwareIn('x.zip', file.subarray(0, file.length - 60)), /damaged/);
});

test('each unit knows the firmware of the other one', async () => {
  assert.equal(Object.values(STOCK).filter(([unit]) => unit === 'main').length, Object.values(STOCK).filter(([unit]) => unit === 'head').length + 1);
  const file = some(320, 1);
  assert.deepEqual(await whatIs(file), { sha: await sha256(file), unit: null, kind: 'unknown' });
});

// ---- with Xiegu's files, where they are at hand ----

const here = name => new URL(`../../${name}`, import.meta.url), release = here('web/firmware/refit.json');
test('with the real files', { skip: !existsSync(here('firmware/stock')) || !existsSync(release) }, async () => {
  const refit = JSON.parse(readFileSync(release));
  for (const [unit, about] of Object.entries(refit.units)) {
    const stock = new Uint8Array(readFileSync(here(`firmware/stock/${about.stock.name}`)));
    assert.deepEqual(await whatIs(stock, refit), { sha: about.stock.sha256, unit, kind: 'stock', version: '1.81' });
    const made = await putTogether(refit, unit, stock);
    assert.deepEqual(await whatIs(made, refit), { sha: about.refit.sha256, unit, kind: 'refit', version: refit.version });
    assert.equal((await whatIs(Uint8Array.from([...made, ...made.subarray(0, 16)]), refit)).kind, 'based');
  }
});
