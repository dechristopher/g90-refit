import assert from 'node:assert/strict';
import { test } from 'node:test';

let pages = 0;
/** A page that has just been opened: what it sends, and what somebody can do there. */
async function open({ at = 'https://g90refit.com/guide.html?ref=qrz#tuning', from = '', driven = false, kept = {}, fails = false, prerendering = false } = {}) {
  const sent = [], on = {};
  const own = { location: new URL(at), navigator: { webdriver: driven }, localStorage: kept,
    document: { referrer: from, prerendering, addEventListener: (name, does) => { on[name] = does; } },
    fetch: async (to, how) => { sent.push({ to, ...how, body: JSON.parse(how.body) }); if (fails) throw new TypeError('blocked'); } };
  for (const [name, value] of Object.entries(own)) Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });
  const { count } = await import(`../js/stats.js?${pages++}`);
  const press = (name, href, button = 0) => on[name]({ button, target: { closest: () => href && Object.assign(new URL(href, at), { href: new URL(href, at).href }) } });
  return { sent, count, press, on };
}
const events = sent => sent.map(one => one.body);

test('a visit is counted once, without the chapter', async () => {
  const { sent } = await open({ from: 'https://www.qrz.com/' });
  assert.deepEqual(events(sent), [{ n: 'pageview', u: 'https://g90refit.com/guide.html?ref=qrz', d: 'g90refit.com', r: 'https://www.qrz.com/' }]);
  const { to, method, keepalive, credentials, headers } = sent[0];
  assert.deepEqual([to, method, keepalive, credentials, headers], ['https://bits.rollstone.net/api/event', 'POST', true, 'omit', undefined]);
});

test('nothing is sent from anywhere else, by a program, or by somebody who does not want it', async () => {
  for (const other of [{ at: 'http://localhost:8000/' }, { at: 'http://127.0.0.1:8123/' }, { at: 'https://dev-g90-refit.example.workers.dev/' }, { at: 'https://somebody.github.io/g90-refit/' }, { driven: true }, { kept: { plausible_ignore: 'true' } }]) {
    const { sent, count, press } = await open(other);
    count('Flash', { unit: 'Main unit' }), press('click', 'https://xiegu.eu/');
    assert.deepEqual(sent, [], JSON.stringify(other));
  }
});

test('a page that the browser loads in advance is counted when somebody sees it', async () => {
  const { sent, on } = await open({ prerendering: true });
  assert.equal(sent.length, 0);
  on.prerenderingchange();
  assert.equal(sent.length, 1);
});

test('links to other sites are counted, and no others', async () => {
  const { sent, press } = await open();
  sent.length = 0;
  press('click', 'https://xiegu.eu/file'), press('auxclick', 'https://github.com/a?b=c', 1);
  for (const href of ['#scope', 'install.html', '/', 'blob:https://g90refit.com/1', null]) press('click', href);
  press('auxclick', 'https://xiegu.eu/file', 2);
  assert.deepEqual(events(sent).map(({ n, p }) => [n, p.url]), [['Outbound Link: Click', 'https://xiegu.eu/file'], ['Outbound Link: Click', 'https://github.com/a?b=c']]);
});

test('nothing happens if it does not get through', async () => {
  const { sent, count } = await open({ fails: true });
  assert.equal(count('Flash', { result: 'Finished' }), undefined);
  await new Promise(resolve => setImmediate(resolve));                                       // here Node would stop, if nobody had caught it
  assert.equal(sent.length, 2);
});
