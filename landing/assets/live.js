// agoran.app: scroll reveals and the animated app screens (no library).
// The HTML shows every screen in its final state; this script rewinds them
// and plays them once. Nothing runs with prefers-reduced-motion.
(() => {
  const d = document, mm = (q) => matchMedia(q).matches;
  if (mm('(prefers-reduced-motion: reduce)') || !window.IntersectionObserver) return;
  const root = d.documentElement;
  root.classList.add('js');
  const $ = (s, r = d) => r.querySelectorAll(s);
  const io = (f, o) => { const ob = new IntersectionObserver((es) => es.forEach((e) => e.isIntersecting && f(e.target, ob)), o); return ob; };
  const stick = mm('(min-width: 1024px) and (min-height: 700px)'); // same query as the sticky CSS
  const pr = new Intl.PluralRules(root.lang);

  // Reveals: fade and rise 16 px, 60 ms between siblings, once, at 15 % visible.
  // The sticky phones are not revealed: their first screen is there from the start.
  const R = io((el, ob) => { el.classList.add('rv-on'); ob.unobserve(el); }, { threshold: 0.15 });
  $('.section .split>div:first-child>:not(.items),.items>li,.section .phones,.cta-end .container>*').forEach((el) => {
    if (stick && el.classList.contains('phones') && el.closest('.nar')) return;
    el.classList.add('rv');
    el.style.setProperty('--i', [...el.parentNode.children].indexOf(el));
    R.observe(el);
  });

  // Screens: the classes set on .in at each step (cumulative states)
  const S = {
    hero: ['k7', 'k8', 'k9', 'k10', 'k10 w'],
    simp: ['', 'tap', 'tap ok', 'b', 'b m2', 'b m2 m3', 'b m2 m3 re'],
    comp: ['ta', 'ta up', 'tp', 'ts', 'tm'],
    fun: ['', 'tap', 'tap pick', 'pick won', 'pick won d1', 'pick won d1 d2', 'pick won d1 d2 d4', 'pick won d1 d2 d4 d5'],
  };
  const dec = (n) => (n.dataset.to.split('.')[1] || '').length;
  const count = (n) => {
    const to = +n.dataset.to, t0 = performance.now();
    const f = (t) => { const k = Math.min(1, (t - t0) / 800); n.textContent = (to * (1 - (1 - k) ** 3)).toFixed(dec(n)); if (k < 1) requestAnimationFrame(f); };
    requestAnimationFrame(f);
  };
  const set = (p, i, quiet) => {
    const el = p.el;
    el.className = 'in js ' + p.st[i];
    $('[data-v]', el).forEach((n) => { n.textContent = n.dataset.v.split(' ')[i] + (n.dataset.s || ''); });
    $('[data-one]', el).forEach((n) => { const v = +$('.m-big', el)[0].textContent; n.textContent = v ? n.dataset[pr.select(v)] || n.dataset.other : n.dataset.zero; });
    if (!quiet) $('[data-on]', el).forEach((l) => { if (el.classList.contains(l.dataset.on) && !l.dataset.done) { l.dataset.done = 1; $('[data-to]', l).forEach(count); } });
  };
  const play = (p, a, b, ms) => { clearTimeout(p.t); const go = (i) => { set(p, i); if (i < b) p.t = setTimeout(() => go(i + 1), ms(i + 1)); }; go(a); };
  const view = (el, f) => io((e, ob) => { ob.unobserve(e); f(); }, { threshold: Math.min(0.6, (innerHeight * 0.9) / el.offsetHeight) }).observe(el);

  $('.in[data-q]').forEach((el) => {
    const p = el.p = { el, st: S[el.dataset.q] }, ph = el.closest('.phone'), sec = el.closest('.nar');
    $('[data-to]', el).forEach((n) => { n.textContent = (0).toFixed(dec(n)); });
    set(p, 0, 1);
    const n = p.st.length - 1;
    if (!stick || !sec) {
      // Hero, narrow screens: the whole sequence plays once when 60 % of the phone is visible
      const hero = el.dataset.q === 'hero';
      return view(ph, () => play(p, 0, n, (i) => (hero ? 900 : el.dataset.q === 'fun' && i > 4 ? 500 : 1200)));
    }
    // Desktop: the block sticks 105 px from the top; one sentinel per card (70vh each,
    // from where the block starts) crosses that line as the cards' scroll goes by
    const items = [...$('.item[data-r]', sec)], seen = new Set();
    const go = (it) => {
      if (it === p.cur) return;
      p.cur = it;
      sec.dataset.a = 1;
      items.forEach((x) => x.classList.toggle('on', x === it));
      const [a, b] = it.dataset.r.split('-').map(Number);
      if (seen.has(it)) { clearTimeout(p.t); set(p, b); } else { seen.add(it); play(p, a, b, () => 500); }
    };
    items[0].classList.add('on');
    sec.dataset.a = 1;
    view(ph, () => seen.size || go(items[0]));
    const N = io((s) => go(items[s.style.getPropertyValue('--i')]), { rootMargin: '-105px 0px ' + (106 - innerHeight) + 'px 0px' });
    items.forEach((x, i) => { const s = d.createElement('i'); s.className = 'sn'; s.style.setProperty('--i', i); sec.append(s); N.observe(s); });
  });
})();
