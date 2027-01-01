// Counts visits, clicks on links to other sites, and how each flash ended, with Plausible. It sets no cookie. Nothing of a file goes there, and nothing that
// the radio says.
// Only the real site counts, and not a copy on your computer or at somebody else's address. To leave out your own browser, type this into its console:
// localStorage.plausible_ignore = true

const SITE = 'g90refit.com', TO = 'https://bits.rollstone.net/api/event';

const leftOut = () => { try { return localStorage.plausible_ignore === 'true'; } catch { return false; } };
const counts = location.hostname === SITE && !navigator.webdriver && !leftOut();

/** props: words to sort by. Nobody waits for it, and if it gets lost, nothing else happens. */
export function count(name, props) {
  if (!counts) return;
  const event = { n: name, u: location.href.split('#')[0], d: SITE, r: document.referrer || null, p: props };                // the names of Plausible's own script
  fetch(TO, { method: 'POST', body: JSON.stringify(event), keepalive: true, credentials: 'omit' }).catch(() => {});          // keepalive: also if the page closes now
}

const visit = () => count('pageview');
document.prerendering ? document.addEventListener('prerenderingchange', visit, { once: true }) : visit();                    // the browser may load it before anybody asks

for (const press of ['click', 'auxclick'])                     // auxclick: the middle button opens a link, and the right one does not
  document.addEventListener(press, event => {
    const link = event.button < 2 && event.target.closest?.('a[href]');
    if (link && /^https?:$/.test(link.protocol) && link.host !== location.host) count('Outbound Link: Click', { url: link.href });
  });
