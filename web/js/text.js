// The list of chapters beside a long text: it marks the one that is in sight. In a narrow window it is a bar at the top, which opens.

{
  const list = document.querySelector('.chapters'), box = list.firstElementChild, links = [...box.querySelectorAll('a')];
  const summary = box.querySelector('summary'), name = summary.querySelector('span'), narrow = matchMedia('(max-width: 960px)');

  const fit = () => { box.open = !narrow.matches, summary.tabIndex = narrow.matches ? 0 : -1; };
  list.classList.add('live'), narrow.addEventListener('change', fit), fit();
  addEventListener('click', event => { if (narrow.matches && !summary.contains(event.target)) box.open = false; });
  addEventListener('keydown', event => { if (narrow.matches && event.key === 'Escape') box.open = false; });

  let asked = false;
  const mark = () => {
    asked = false;
    const atEnd = innerHeight + scrollY >= document.documentElement.scrollHeight - 4;
    const here = atEnd ? links.at(-1) : links.findLast(a => document.getElementById(a.hash.slice(1))?.getBoundingClientRect().top < 140);
    for (const a of links) a === here ? a.setAttribute('aria-current', 'location') : a.removeAttribute('aria-current');
    name.textContent = here?.textContent ?? '';
  };
  const soon = () => { if (!asked) asked = true, requestAnimationFrame(mark); };
  addEventListener('scroll', soon, { passive: true }), addEventListener('resize', soon), addEventListener('DOMContentLoaded', mark);
}
