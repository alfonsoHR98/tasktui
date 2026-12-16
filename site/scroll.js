// Interacciones de scroll de la página. app.js ya hace el scroll-spy, el % leído y --p;
// aquí va lo nuevo: título actual, parallax del héroe, relleno de títulos y visor de capturas.
(() => {
  'use strict';
  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => [...el.querySelectorAll(s)];
  const root = document.documentElement;
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const clamp = (v, a = 0, b = 1) => Math.min(b, Math.max(a, v));

  // ---------- títulos que se llenan palabra por palabra al leer ----------
  const rvs = calm ? [] : $$('.rv');
  const split = (node, out) => {
    [...node.childNodes].forEach((n) => {
      if (n.nodeType === 3) {
        const frag = document.createDocumentFragment();
        n.textContent.split(/(\s+)/).forEach((part) => {
          if (!part) return;
          if (/^\s+$/.test(part)) { frag.append(part); return; }
          const w = document.createElement('span');
          w.className = 'w'; w.textContent = part; out.push(w); frag.append(w);
        });
        n.replaceWith(frag);
      } else if (n.nodeType === 1) split(n, out);
    });
  };
  const words = new Map();
  rvs.forEach((el) => { const list = []; split(el, list); words.set(el, list); });
  if (rvs.length) root.classList.add('js');

  // ---------- título de sección en la cabecera ----------
  const secs = $$('[data-section]');
  const nowN = $('#now-n'), nowT = $('#now-t');
  let curId = '';
  const setNow = (s) => {
    if (!nowT || s.id === curId) return;
    curId = s.id;
    nowN.textContent = s.dataset.n || '';
    nowT.textContent = s.dataset.t || '';
    nowT.classList.remove('swap'); void nowT.offsetWidth; nowT.classList.add('swap');
  };

  // ---------- héroe: parallax con el scroll y con el puntero ----------
  const hero = $('.hero');
  let mx = 0, my = 0, tx = 0, ty = 0, raf = 0;
  const glide = () => {
    mx += (tx - mx) * 0.08; my += (ty - my) * 0.08;
    hero.style.setProperty('--mx', mx.toFixed(3)); hero.style.setProperty('--my', my.toFixed(3));
    raf = Math.abs(tx - mx) + Math.abs(ty - my) > 0.002 ? requestAnimationFrame(glide) : 0;
  };
  if (hero && !calm) {
    hero.addEventListener('pointermove', (e) => {
      const r = hero.getBoundingClientRect();
      tx = (e.clientX - r.left) / r.width - 0.5; ty = (e.clientY - r.top) / r.height - 0.5;
      if (!raf) raf = requestAnimationFrame(glide);
    });
    hero.addEventListener('pointerleave', () => { tx = 0; ty = 0; if (!raf) raf = requestAnimationFrame(glide); });
  }

  let ticking = false;
  const frame = () => {
    ticking = false;
    if (hero && !calm) hero.style.setProperty('--h', clamp(scrollY / Math.max(1, hero.offsetHeight)).toFixed(4));
    let cur = secs[0];
    for (const s of secs) if (s.getBoundingClientRect().top <= innerHeight * 0.4) cur = s;
    setNow(cur);
    for (const el of rvs) {
      const r = el.getBoundingClientRect();
      const t = clamp((innerHeight * 0.9 - r.top) / (innerHeight * 0.4));
      const list = words.get(el), n = Math.ceil(t * list.length);
      list.forEach((w, i) => w.classList.toggle('on', i < n));
    }
  };
  const tick = () => { if (!ticking) { ticking = true; requestAnimationFrame(frame); } };
  addEventListener('scroll', tick, { passive: true });
  addEventListener('resize', tick);
  frame();

  // ---------- visor de capturas ----------
  const lb = $('#lb');
  if (lb && lb.showModal) {
    $$('.card').forEach((c) => c.addEventListener('click', () => {
      $('#lb-img', lb).src = c.dataset.full;
      $('#lb-img', lb).alt = $('img', c).alt;
      $('#lb-cap', lb).textContent = c.dataset.cap;
      lb.showModal();
    }));
    $('#lb-x').addEventListener('click', () => lb.close());
    lb.addEventListener('click', (e) => { if (e.target === lb) lb.close(); });
  }
})();
