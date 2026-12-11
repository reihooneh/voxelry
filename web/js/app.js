// Voxelry front end: hub, tool pages, methods and the reader study. Every
// tool page is generated from the engine's own schema, so adding a tool to
// the Go registry adds its page, form, search entry and methods section.
import * as engine from './engine.js';
import { parseHash, toolHash, sanitize } from './url.js';
import { renderChart } from './charts.js';
import { renderImage } from './images.js';
import { download, resultCSV, svgToPNG, canvasToPNG } from './export.js';

const main = document.getElementById('main');
let META = null;
const CAT_NOTES = {
  'X-ray & CT': 'From the tube’s spectrum to the reconstructed slice.',
  MRI: 'Spins, relaxation and the Fourier space an image is sampled in.',
  Ultrasound: 'Beams, focus and the Doppler shift of moving blood.',
  'Nuclear medicine & safety': 'Generators that make tracers; walls that stop them.',
  'Image quality': 'Sharpness, noise texture and how well readers see.',
};

function h(tag, attrs = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v == null || v === false) continue;
    if (k === 'class') e.className = v;
    else if (k === 'text') e.textContent = v;
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v === true ? '' : String(v));
  }
  for (const k of kids.flat()) if (k != null) e.append(k instanceof Node ? k : document.createTextNode(String(k)));
  return e;
}

const num2 = (i) => String(i + 1).padStart(2, '0');
const indexOf = (id) => META.tools.findIndex((t) => t.id === id);

// ---------------------------------------------------------------- hub
function renderHub() {
  document.title = 'Voxelry — medical imaging physics, fifteen instruments';
  const canvas = h('canvas', { class: 'gantry', 'aria-label': 'A CT gantry rotating around a head phantom; the sinogram builds up and the slice is reconstructed', role: 'img' });
  const hero = h('section', { class: 'hero grid12' },
    h('div', { class: 'hero-text' },
      h('p', { class: 'eyebrow', text: 'Medical imaging physics · open instruments' }),
      h('h1', {}, 'Voxelry', h('span', { class: 'dot', text: '.' })),
      h('p', { class: 'lede', text: 'Fifteen working tools for how medical images are made, from an X-ray tube’s spectrum to a reader study’s ROC curve. One tested Go engine, running in your browser.' })),
    h('figure', { class: 'hero-figure' }, canvas,
      h('figcaption', { class: 'gantry-cap' }, h('span', { id: 'gantry-label', text: 'Parallel-beam CT · 0 / 180 views' }), h('span', { text: 'Drag to orbit' }))));
  const facts = h('section', { class: 'facts grid12' },
    ...[['15', 'tools, each with method, worked steps and limits'], ['5', 'categories: X-ray & CT, MRI, ultrasound, nuclear medicine, image quality'],
      ['1', 'Go engine compiled to WebAssembly and served by the API'], ['0', 'trackers, cookies or third-party requests']]
      .map(([b, s]) => h('div', { class: 'fact' }, h('b', { text: b }), h('span', { text: s }))));
  const cats = h('section', { class: 'cats', 'aria-label': 'Tools by category' });
  META.categories.forEach((c, ci) => {
    const tools = META.tools.filter((t) => t.category === c);
    cats.append(h('div', { class: 'cat' },
      h('div', { class: 'cat-head' }, h('span', { class: 'num', text: `${String.fromCharCode(65 + ci)} — ${tools.length} tools` }), h('h2', { text: c }), h('p', { text: CAT_NOTES[c] || '' })),
      h('ul', { class: 'tool-list' }, tools.map((t) => h('li', { class: 'tool-row' },
        h('a', { href: `#/t/${t.id}` }, h('span', { class: 'n', text: num2(indexOf(t.id)) }), h('span', { class: 't', text: t.title }), h('span', { class: 'p', text: t.problem }), h('span', { class: 'arr', 'aria-hidden': 'true', text: '→' })))))));
  });
  const flow = (label, steps) => h('li', {}, h('div', { class: 'chain' }, h('strong', { text: label }), h('br'),
    ...steps.flatMap((s, i) => [i ? ' → ' : '', h('a', { href: s.startsWith('#') ? s : `#/t/${s}` }, s.startsWith('#') ? 'reader study' : META.tools[indexOf(s)].title)])));
  const flows = h('section', { class: 'flows grid12' }, h('h2', { text: 'Tools that feed each other' }),
    h('ol', {},
      flow('Grade a CT scanner', ['spectrum', 'ct', 'mtf', 'nps', 'roc']),
      flow('Rescue a low-dose scan', ['ct', 'iterative']),
      flow('From spins to a T1 map', ['bloch', 'relaxometry', 'mrcontrast']),
      flow('Run a radiopharmacy', ['decay', 'shielding']),
      flow('Measure readers, live', ['#/study', 'roc'])));
  main.replaceChildren(hero, facts, cats, flows);
  import('./gantry.js').then((m) => m.mountGantry(canvas, document.getElementById('gantry-label'))).catch(() => {});
}

// ---------------------------------------------------------------- tool page
let runToken = 0;

function fieldFor(p, value, onChange) {
  const id = `f-${p.key}`;
  const label = h('label', { for: id }, h('span', { text: p.label }), p.unit ? h('span', { class: 'unit', text: p.unit }) : null);
  let control;
  if (p.kind === 'select') {
    control = h('select', { id, name: p.key }, p.options.map((o) => h('option', { value: o.value, text: o.label })));
    control.value = value;
    control.addEventListener('change', () => onChange(p.key, control.value));
  } else if (p.kind === 'text') {
    control = h('input', { id, name: p.key, type: 'text', maxlength: p.maxLen || 200, spellcheck: 'false', value });
    control.addEventListener('input', () => onChange(p.key, control.value));
  } else {
    const hi = p.browserMax > 0 ? p.browserMax : p.max;
    const step = p.kind === 'int' ? 1 : (p.step || 'any');
    const box = h('input', { id, name: p.key, type: 'number', min: p.min, max: hi, step, value, inputmode: 'decimal' });
    const wide = hi > 1000 * Math.max(p.min, 1);
    if (wide) {
      control = box;
    } else {
      const range = h('input', { type: 'range', min: p.min, max: hi, step, value, 'aria-label': `${p.label} slider`, tabindex: '-1' });
      range.addEventListener('input', () => { box.value = range.value; onChange(p.key, range.value); });
      box.addEventListener('input', () => { range.value = box.value; });
      control = h('div', { class: 'row' }, range, box);
    }
    box.addEventListener('input', () => onChange(p.key, box.value));
  }
  return h('div', { class: 'field', 'data-key': p.key }, label, control, p.help ? h('span', { class: 'help', text: p.help }) : null);
}

function renderTool(id, rawParams) {
  const tool = META.tools.find((t) => t.id === id);
  if (!tool) { renderNotFound(); return; }
  const idx = indexOf(id);
  document.title = `${tool.title} — Voxelry`;
  const { values, rejected } = sanitize(tool, rawParams);
  const state = { ...values };
  const status = h('p', { class: 'status', role: 'status', 'aria-live': 'polite' });
  const results = h('section', { class: 'results', 'aria-label': 'Results' });
  const presets = h('div', { class: 'presets' }, tool.presets.map((pr) => h('button', { class: 'chip', type: 'button', 'aria-pressed': 'false',
    onclick: (ev) => { applyPreset(pr.values); for (const b of presets.children) b.setAttribute('aria-pressed', String(b === ev.currentTarget)); } }, pr.name)));
  const form = h('form', { class: 'form', onsubmit: (e) => { e.preventDefault(); go(); } });
  let timer = null;
  const onChange = (k, v) => {
    state[k] = v;
    const p = tool.params.find((q) => q.key === k);
    const ok = sanitize({ params: [p] }, { [k]: v }).rejected.length === 0;
    form.querySelector(`[data-key="${k}"]`)?.classList.toggle('invalid', !ok);
    if (!ok) { status.textContent = `${p.label}: out of range.`; status.classList.add('err'); return; }
    clearTimeout(timer);
    timer = setTimeout(go, 380);
  };
  const buildFields = () => form.replaceChildren(...tool.params.map((p) => fieldFor(p, state[p.key], onChange)),
    h('div', { class: 'actions' }, h('button', { class: 'btn', type: 'submit', text: 'Run' }), h('button', { class: 'btn ghost', type: 'button', text: 'Reset', onclick: () => applyPreset({}) })));
  const applyPreset = (vals) => {
    for (const p of tool.params) state[p.key] = p.default;
    Object.assign(state, sanitize(tool, vals).values);
    buildFields();
    go();
  };
  buildFields();
  const head = h('section', { class: 'tool-head grid12' },
    h('div', { class: 'big', 'aria-hidden': 'true', text: num2(idx) }),
    h('div', { class: 'titles' }, h('p', { class: 'eyebrow', text: `${tool.category} · tool ${num2(idx)} of ${META.tools.length}` }), h('h1', { text: tool.title }),
      h('p', { class: 'problem', text: tool.problem }), h('p', { class: 'tech', text: tool.technique }),
      h('button', { class: 'linkbtn jump', type: 'button', text: 'Jump to results ↓', onclick: () => results.scrollIntoView({ behavior: 'smooth', block: 'start' }) })));
  const panel = h('aside', { class: 'panel', 'aria-label': 'Inputs' }, h('h2', { text: 'Presets' }), presets, h('h2', { text: 'Inputs' }), form, status);
  main.replaceChildren(head, h('div', { class: 'tool-body grid12' }, panel, results));
  if (rejected.length) { status.textContent = `Ignored invalid link values: ${rejected.slice(0, 5).join(', ')}.`; }

  let busy = false, again = false;
  async function go() {
    const { values: clean, rejected: bad } = sanitize(tool, state);
    if (bad.length) { status.textContent = `Fix: ${bad.join(', ')}`; status.classList.add('err'); return; }
    if (busy) { again = true; return; }
    busy = true;
    const token = ++runToken;
    status.classList.remove('err');
    status.textContent = 'Computing…';
    const t0 = performance.now();
    try {
      const out = await engine.run(tool.id, clean);
      if (token !== runToken) return;
      if (!out.ok) { status.textContent = out.error; status.classList.add('err'); }
      else {
        history.replaceState(null, '', toolHash(tool.id, diffDefaults(tool, clean)));
        showResult(tool, out.result, results, clean);
        status.textContent = `Done in ${Math.round(performance.now() - t0)} ms, in your browser.`;
      }
    } catch (e) {
      if (token === runToken) { status.textContent = `Engine error: ${e.message}`; status.classList.add('err'); }
    } finally {
      busy = false;
      if (again && token === runToken) { again = false; go(); }
    }
  }
  go();
}

function diffDefaults(tool, vals) {
  const out = {};
  for (const p of tool.params) if (vals[p.key] !== p.default) out[p.key] = vals[p.key];
  return out;
}

function showResult(tool, r, root, inputs) {
  const kids = [];
  kids.push(h('p', { class: 'headline', text: r.headline }));
  for (const w of r.warnings || []) kids.push(h('p', { class: 'warn', text: w }));
  kids.push(h('div', { class: 'stats' }, r.stats.map((s) => h('div', { class: 'stat' },
    h('span', { class: 'v' }, s.value, s.unit ? h('span', { class: 'u', text: s.unit }) : null), h('span', { class: 'l', text: s.label }), s.note ? h('span', { class: 'note', text: s.note }) : null))));
  if (tool.id === 'bloch' && r.extra && r.extra.frames) {
    const c = h('canvas', { class: 'bloch3d', role: 'img', 'aria-label': 'Isochromat vectors on the Bloch sphere' });
    const slider = h('input', { type: 'range', min: 0, max: r.extra.frames.length - 1, value: 0, 'aria-label': 'Time' });
    const tl = h('span', { text: 't = 0 ms' });
    kids.push(h('h2', { class: 'sec', text: 'Spins in 3D (rotating frame)' }), c, h('div', { class: 'bloch-ctl' }, h('span', { text: 'time' }), slider, tl));
    import('./bloch3d.js').then((m) => m.mountBloch(c, r.extra, slider, tl)).catch(() => {});
  }
  if (r.images && r.images.length) {
    kids.push(h('h2', { class: 'sec', text: 'Images' }));
    kids.push(h('div', { class: 'figs' }, r.images.map((im) => {
      const f = renderImage(im);
      f.append(h('div', { class: 'chart-tools' }, h('button', { class: 'linkbtn', type: 'button', text: 'PNG', onclick: () => canvasToPNG(f.querySelector('canvas'), `voxelry-${tool.id}-${im.id}.png`) })));
      return f;
    })));
  }
  if (r.charts && r.charts.length) {
    kids.push(h('h2', { class: 'sec', text: 'Charts' }));
    kids.push(h('div', { class: 'charts' }, r.charts.map((ch) => {
      const f = renderChart(ch);
      const bg = getComputedStyle(document.documentElement).getPropertyValue('--paper').trim();
      f.append(h('div', { class: 'chart-tools' }, h('button', { class: 'linkbtn', type: 'button', text: 'PNG', onclick: () => svgToPNG(f.querySelector('svg'), `voxelry-${tool.id}-${ch.id}.png`, bg) })));
      return f;
    })));
  }
  for (const t of r.tables || []) {
    kids.push(h('div', { class: 'tbl-wrap' }, h('table', {}, h('caption', { text: t.title }),
      h('thead', {}, h('tr', {}, t.columns.map((c) => h('th', { scope: 'col', text: c })))),
      h('tbody', {}, t.rows.map((row) => h('tr', {}, row.map((c) => h('td', { text: c }))))))));
  }
  kids.push(h('h2', { class: 'sec', text: 'Worked steps' }), h('ol', { class: 'steps' }, r.steps.map((s) => h('li', { text: s }))));
  kids.push(h('h2', { class: 'sec', text: 'Method' }), h('p', { class: 'method', text: tool.method }));
  kids.push(h('h2', { class: 'sec', text: 'Limits and uncertainty' }), h('ul', { class: 'limits' }, tool.limits.map((l) => h('li', { text: l }))));
  kids.push(h('h2', { class: 'sec', text: 'References' }), h('ul', { class: 'refs' }, tool.references.map((l) => h('li', { text: l }))));
  if (r.next && r.next.length) {
    kids.push(h('h2', { class: 'sec', text: 'Continue with' }), h('div', { class: 'next' }, r.next.map((n) =>
      h('a', { href: toolHash(n.tool, n.values) }, h('span', { text: n.label }), h('span', { text: `${num2(indexOf(n.tool))} →` })))));
  }
  const share = h('button', { class: 'btn ghost', type: 'button', text: 'Copy share link', onclick: async () => {
    try { await navigator.clipboard.writeText(location.href); share.textContent = 'Link copied'; } catch { share.textContent = 'Copy the address bar'; }
  } });
  kids.push(h('h2', { class: 'sec', text: 'Export' }), h('div', { class: 'exports' },
    h('button', { class: 'btn ghost', type: 'button', text: 'CSV', onclick: () => download(`voxelry-${tool.id}.csv`, new Blob([resultCSV(r)], { type: 'text/csv' })) }),
    h('button', { class: 'btn ghost', type: 'button', text: 'JSON', onclick: () => download(`voxelry-${tool.id}.json`, new Blob([JSON.stringify({ tool: tool.id, inputs, result: r }, null, 2)], { type: 'application/json' })) }),
    share));
  root.replaceChildren(...kids);
}

// ---------------------------------------------------------------- methods
function renderMethods() {
  document.title = 'Methods — Voxelry';
  const items = META.tools.map((t, i) => h('article', { class: 'm-item', id: `m-${t.id}` }, h('div', { class: 'grid12' },
    h('h2', {}, h('small', { text: `${num2(i)} · ${t.category}` }), h('a', { href: `#/t/${t.id}`, text: t.title })),
    h('div', { class: 'm-body' }, h('p', { class: 'method', text: t.method }), h('p', { class: 'tech', text: `Technique: ${t.technique}` }),
      h('ul', { class: 'limits' }, t.limits.map((l) => h('li', { text: l }))), h('ul', { class: 'refs' }, t.references.map((l) => h('li', { text: l })))))));
  main.replaceChildren(h('section', { class: 'page' }, h('p', { class: 'eyebrow', text: 'How every number is made' }), h('h1', { text: 'Methods' }),
    h('p', { class: 'intro', text: 'Each tool states its model, its formula and where it stops being true. Every tool is unit-tested against a closed form, a published dataset or a brute-force reference; the tests run on every commit.' }),
    ...items));
}

function renderNotFound() {
  main.replaceChildren(h('section', { class: 'page' }, h('h1', { text: 'Not found' }), h('p', {}, h('a', { href: '#/', text: 'Back to the index' }))));
}

// ---------------------------------------------------------------- search
function setupSearch() {
  const input = document.getElementById('search');
  const box = document.getElementById('search-results');
  let sel = -1;
  const score = (t, q) => {
    const hay = [t.title, t.problem, t.technique, t.category, ...(t.keywords || [])].join(' ').toLowerCase();
    return q.split(/\s+/).filter(Boolean).reduce((s, w) => s + (t.title.toLowerCase().includes(w) ? 3 : hay.includes(w) ? 1 : -99), 0);
  };
  const close = () => { box.hidden = true; sel = -1; };
  const show = () => {
    const q = input.value.trim().toLowerCase().slice(0, 60);
    if (!q || !META) { close(); return; }
    const hits = META.tools.map((t) => [t, score(t, q)]).filter(([, s]) => s > 0).sort((a, b) => b[1] - a[1]).slice(0, 8);
    box.replaceChildren(...(hits.length ? hits.map(([t]) => h('a', { href: `#/t/${t.id}`, role: 'option' }, h('span', { class: 'n', text: num2(indexOf(t.id)) }),
      h('span', {}, t.title, h('small', { text: t.category })))) : [h('p', { class: 'empty', text: 'No tool matches.' })]));
    box.hidden = false;
    sel = -1;
  };
  input.addEventListener('input', show);
  input.addEventListener('keydown', (e) => {
    const links = [...box.querySelectorAll('a')];
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      sel = (sel + (e.key === 'ArrowDown' ? 1 : -1) + links.length) % Math.max(links.length, 1);
      links.forEach((a, i) => a.setAttribute('aria-selected', String(i === sel)));
    } else if (e.key === 'Enter') {
      const a = links[Math.max(sel, 0)];
      if (a) { location.hash = a.getAttribute('href'); close(); input.blur(); }
    } else if (e.key === 'Escape') { close(); }
  });
  box.addEventListener('click', () => { close(); input.value = ''; });
  document.addEventListener('click', (e) => { if (!e.target.closest('.search') && !e.target.closest('.search-results')) close(); });
  document.addEventListener('keydown', (e) => {
    if (e.key === '/' && document.activeElement !== input && !/INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName)) { e.preventDefault(); input.focus(); }
  });
}

// ---------------------------------------------------------------- router
function route() {
  const r = parseHash(location.hash);
  for (const a of document.querySelectorAll('.topnav a')) {
    const target = a.getAttribute('href');
    const cur = (r.route === 'hub' && target === '#/') || (r.route === 'methods' && target === '#/methods') || (r.route === 'study' && target === '#/study');
    if (cur) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
  }
  runToken++;
  if (r.route === 'tool') renderTool(r.id, r.params);
  else if (r.route === 'methods') renderMethods();
  else if (r.route === 'study') import('./study.js').then((m) => m.renderStudy(main, r, h, META));
  else renderHub();
  window.scrollTo(0, 0);
}

async function boot() {
  try {
    META = await engine.meta();
  } catch (e) {
    main.replaceChildren(h('p', { class: 'loading', text: `The engine could not start (${e.message}). Voxelry needs WebAssembly.` }));
    return;
  }
  setupSearch();
  document.getElementById('search').placeholder = `Search ${META.tools.length} tools  ( / )`;
  window.addEventListener('hashchange', route);
  route();
}

boot();
