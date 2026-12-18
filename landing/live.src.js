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
  const Q = '(min-width: 1024px) and (min-height: 700px)', stick = mm(Q); // same query as the story CSS
  const pr = new Intl.PluralRules(root.lang);

  // Reveals: fade and rise 16 px, 60 ms between siblings, once, at 15 % visible.
  // In the desktop story the chapters fade in and out instead.
  const R = io((el, ob) => { el.classList.add('rv-on'); ob.unobserve(el); }, { threshold: 0.15 });
  $('.section .split>div:first-child>:not(.items),.items>li,.section .phones,.cta-end .container>*').forEach((el) => {
    if (stick && el.closest('.story')) return;
    el.classList.add('rv');
    el.style.setProperty('--i', [...el.parentNode.children].indexOf(el));
    R.observe(el);
  });

  // Screens: the classes set on .in at each step (cumulative states)
  const S = {
    hero: ['k7', 'k8', 'k9', 'k10', 'k10 w'],
    simp: ['', 'tap', 'tap ok', 'b', 'b m2', 'b m2 m3', 'b m2 m3 re'],
    comp: ['ta', 'ta up', 'tp', 'ts', 'tm'],
    fun: ['', 'tap', 'tap pick', 'pick won', 'pick won d1', 'pick won d1 d2', 'pick won d1 d2 d4', 'pick won d1 d2 d4 d5', 'pick won d1 d2 d4 d5 lb'],
    list: ['', 'go'],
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

  // ms before step i: hero 900; Fun's last 5 every 500, then 1200 before its Leaderboard; the end 300
  const ms = (q) => (i) => (q === 'hero' ? 900 : q === 'list' ? 300 : q === 'fun' && i > 4 && i < 8 ? 500 : 1200);
  // Fun's tab line: where each label is (in the unscaled 390 px screen)
  const tabs = () => $('.m-tabs2').forEach((t) => $('span', t).forEach((s, n) => { t.style.setProperty('--x' + (n + 1), s.offsetLeft + 'px'); t.style.setProperty('--w' + (n + 1), s.offsetWidth + 'px'); }));
  tabs(); d.fonts && d.fonts.ready.then(tabs);
  $('.in[data-q]').forEach((el) => {
    const p = el.p = { el, st: S[el.dataset.q] };
    $('[data-to]', el).forEach((n) => { n.textContent = (0).toFixed(dec(n)); });
    set(p, 0, 1);
    // Narrow or short screens: each sequence plays once when 60 % of its phone is visible
    if (!stick) view(el.closest('.phone'), () => play(p, 0, p.st.length - 1, ms(el.dataset.q)));
  });
  // Desktop story: the four screens go into the one sticky phone; the chapter whose
  // text is stuck under the header is active, and in it the card for each 70vh.
  // Crossing the breakpoint puts the screens back in their own phones (final state).
  const story = $('.story')[0];
  if (!story) return;
  const stage = $('.stage', story)[0], phz = $('.phz', story)[0], chaps = [...$('.story>section')];
  const scr = chaps.map((c) => $('.scr', c)[0]), home = scr.map((s) => s.parentNode);
  const P = (i) => $('.in', scr[i])[0].p;
  const fit = () => { stage.style.setProperty('--k', Math.min(stage.clientHeight / 640, stage.clientWidth / 390)); tabs(); };
  const seen = new Set();
  let on = false, ci = -1, ca = -1, card = -1, half = 0;
  const go = (c, it) => {
    const p = P(chaps.indexOf(c));
    $('.item', c).forEach((x) => x.classList.toggle('on', x === it));
    const [a, b] = it.dataset.r.split('-').map(Number);
    if (seen.has(it)) { clearTimeout(p.t); set(p, b); } else { seen.add(it); play(p, a, b, () => 500); }
  };
  const tick = () => {
    if (!on) return;
    const top = chaps.map((c) => c.getBoundingClientRect().top);
    // the phone follows the panel that has reached the middle of the visible zone
    const mid = 65 + (innerHeight - 113) / 2;
    let i = 0;
    top.forEach((y, k) => { if (y <= mid) i = k; });
    // cards follow the chapter's own panel, once it is stuck (top 65)
    let a = 0;
    top.forEach((y, k) => { if (y <= 66) a = k; });
    const c = chaps[a], items = [...$('.item[data-r]', c)];
    const k = items.length ? Math.max(0, Math.min(items.length - 1, Math.floor((65 - top[a]) / (0.7 * innerHeight)))) : -1;
    if (a !== ca) {
      // a panel fully covered by the next one leaves the tab order
      ca = a; chaps.forEach((x, n) => x.toggleAttribute('inert', n < a));
      card = -1; half = 0;
    }
    if (i !== ci) {
      scr.forEach((s, n) => { s.classList.toggle('on', n === i); s.setAttribute('aria-hidden', n !== i); });
      // chapters without cards (hero, end) play when their screen comes in
      const c0 = chaps[i];
      if (!$('.item[data-r]', c0).length && !seen.has(c0)) { seen.add(c0); const p = P(i); play(p, 0, p.st.length - 1, ms(p.el.dataset.q)); }
      // a chapter with cards starts its first card as soon as its screen comes in
      const c1 = chaps[i], it1 = $('.item[data-r]', c1)[0];
      if (it1 && !seen.has(it1)) go(c1, it1);
      ci = i;
    }
    if (k !== card) { card = k; if (items.length) go(c, items[k]); }
    // a card with a second step (data-r2, Fun's Leaderboard) shows it for its second 70vh
    const it = items[k], h = it && it.dataset.r2 && (65 - top[a]) >= 0.7 * innerHeight ? 1 : 0;
    if (h !== half) { const p = P(i); clearTimeout(p.t); set(p, h ? +it.dataset.r2 : +it.dataset.r.split('-')[1]); half = h; }
    // The phone comes unstuck at the end of the story: its screen jumps to its final
    // state if its sequence (time-based) has not finished yet, and stays there
    if (phz.getBoundingClientRect().top < 64) { const p = P(i), f = p.st.length - 1; if (p.el.className !== 'in js ' + p.st[f]) { clearTimeout(p.t); set(p, f); } }
  };
  const mount = (m) => {
    on = m; ci = card = -1; ca = -1; chaps.forEach((x) => x.removeAttribute('inert'));
    if (m) stage.replaceChildren(); // the first hero screen of the HTML gives way to the real ones
    scr.forEach((s, i) => {
      if (m) { stage.append(s); return; }
      home[i].append(s); s.classList.remove('on'); s.removeAttribute('aria-hidden');
      const p = P(i); clearTimeout(p.t); set(p, p.st.length - 1, 1);
    });
    if (m) { fit(); tick(); }
  };
  // Scroll overlap on mobile and fallback: a panel taller than the visible zone
  // (between the header and the fixed footer) sticks higher up, so that its
  // bottom stops just above the footer before the next panel slides over it.
  if (!stick) {
    const foot = $('.footer')[0];
    const stack = () => chaps.forEach((c) => c.style.setProperty('--st', Math.min(65, innerHeight - foot.offsetHeight - c.offsetHeight) + 'px'));
    stack(); addEventListener('resize', stack); d.fonts && d.fonts.ready.then(stack);
  }
  chaps.forEach((c) => { if (c.matches('.nar')) c.dataset.a = 1; });
  let raf = 0;
  addEventListener('scroll', () => { raf = raf || requestAnimationFrame(() => { raf = 0; tick(); }); }, { passive: true });
  addEventListener('resize', () => on && fit());
  const mq = matchMedia(Q);
  mq.addEventListener('change', () => mount(mq.matches));
  if (stick) mount(true);
})();
