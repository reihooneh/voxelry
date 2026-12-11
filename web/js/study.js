// Live reader study: the one part of Voxelry that needs the server. The
// organiser creates a study; readers rate server-rendered cases on their own
// devices; the organiser sees per-reader and pooled ROC results.
import { call } from './api.js';
import { renderChart } from './charts.js';
import { download } from './export.js';

const ID = /^[a-f0-9]{10}$/;
const KEY = /^[a-f0-9]{32}$/;
const LABELS = ['Definitely normal', 'Probably normal', 'Unsure', 'Probably lesion', 'Definitely lesion'];

function paintCase(canvas, b64, n) {
  const s = atob(b64);
  canvas.width = n; canvas.height = n;
  const ctx = canvas.getContext('2d');
  const id = ctx.createImageData(n, n);
  for (let i = 0; i < n * n; i++) { const g = s.charCodeAt(i); id.data.set([g, g, g, 255], 4 * i); }
  ctx.putImageData(id, 0, 0);
}

export function renderStudy(main, route, h) {
  document.title = 'Reader study — Voxelry';
  const page = h('section', { class: 'page' });
  main.replaceChildren(page);
  const waitMsg = (el) => (s) => { el.textContent = `Waking the server (the free tier sleeps when idle) — ${s} s…`; };
  if (route.id && KEY.test(route.params.key || '')) return organiser(page, route.id, route.params.key, h, waitMsg);
  if (route.id) return reader(page, route.id, h, waitMsg);
  landing(page, h, waitMsg);
}

function landing(page, h, waitMsg) {
  const status = h('p', { class: 'status', role: 'status' });
  const f = (key, label, val, min, max, step) => h('div', { class: 'field' }, h('label', { for: `s-${key}`, text: label }),
    h('input', { id: `s-${key}`, type: 'number', min, max, step, value: val }));
  const form = h('form', { onsubmit: async (e) => {
    e.preventDefault();
    const v = (k) => Number(form.querySelector(`#s-${k}`).value);
    const body = { cases: v('cases'), dose: v('dose'), contrastHU: v('contrast'), sizeMM: v('size'), filter: form.querySelector('#s-filter').value };
    status.classList.remove('err');
    status.textContent = 'Creating…';
    try {
      const r = await call('/v1/studies', { method: 'POST', body, onWait: waitMsg(status) });
      location.hash = `#/study/${r.id}?key=${r.adminKey}`;
    } catch (err) { status.textContent = err.message; status.classList.add('err'); }
  } },
  f('cases', 'Cases (even, 6–40)', 20, 6, 40, 2), f('dose', 'Photons per ray', 30000, 2000, 1000000, 1000),
  f('contrast', 'Lesion contrast (HU)', 12, 3, 80, 1), f('size', 'Lesion diameter (mm)', 8, 3, 20, 0.5),
  h('div', { class: 'field' }, h('label', { for: 's-filter', text: 'Reconstruction filter' }),
    h('select', { id: 's-filter' }, [['hann', 'Hann (smooth)'], ['shepplogan', 'Shepp–Logan'], ['ramlak', 'Ram-Lak (sharp)']].map(([v, l]) => h('option', { value: v, text: l })))),
  h('div', { class: 'actions' }, h('button', { class: 'btn', type: 'submit', text: 'Create study' })));
  const code = h('input', { id: 'join-code', type: 'text', maxlength: 10, placeholder: 'e.g. 3fa9c01b2e', spellcheck: 'false', autocomplete: 'off' });
  const jstatus = h('p', { class: 'status', role: 'status' });
  const join = h('form', { onsubmit: (e) => {
    e.preventDefault();
    const c = code.value.trim().toLowerCase();
    if (!ID.test(c)) { jstatus.textContent = 'A study code is 10 characters, 0–9 and a–f.'; jstatus.classList.add('err'); return; }
    location.hash = `#/study/${c}`;
  } }, h('div', { class: 'field' }, h('label', { for: 'join-code', text: 'Study code' }), code), h('div', { class: 'actions' }, h('button', { class: 'btn', type: 'submit', text: 'Join' })), jstatus);
  const file = h('input', { type: 'file', accept: 'application/json', 'aria-label': 'Exported study file' });
  const rstatus = h('p', { class: 'status', role: 'status' });
  file.addEventListener('change', async () => {
    const f0 = file.files && file.files[0];
    if (!f0 || f0.size > 60000) { rstatus.textContent = 'Choose an exported study (.json, under 60 kB).'; return; }
    try {
      const doc = JSON.parse(await f0.text());
      rstatus.textContent = 'Restoring…';
      const r = await call('/v1/studies/import', { method: 'POST', body: doc, onWait: waitMsg(rstatus) });
      location.hash = `#/study/${r.id}?key=${r.adminKey}`;
    } catch (err) { rstatus.textContent = err.message; rstatus.classList.add('err'); }
  });
  page.append(h('p', { class: 'eyebrow', text: 'Runs on the Voxelry API' }), h('h1', { text: 'Reader study' }),
    h('p', { class: 'intro', text: 'Can people see a faint lesion in a low-dose CT slice? Create a study, share the code, and everyone rates the same server-rendered cases on their own device. The server keeps the answers secret until you, the organiser, open the results: per-reader AUC and a pooled ROC curve from the ROC tool.' }),
    h('div', { class: 'study-grid' },
      h('div', { class: 'study-card' }, h('h2', { text: 'Create' }), form, status),
      h('div', { class: 'study-card' }, h('h2', { text: 'Join' }), join,
        h('h2', { text: 'Restore' }), h('p', { class: 'help', text: 'Studies live in server memory for 12 hours. If the server restarted, re-upload your export to rebuild the same cases and ratings.' }), file, rstatus)));
}

async function reader(page, id, h, waitMsg) {
  const status = h('p', { class: 'status', role: 'status', text: 'Loading the study…' });
  page.append(h('p', { class: 'eyebrow', text: `Study ${id}` }), h('h1', { text: 'Rate each slice' }), status);
  let st;
  try { st = await call(`/v1/studies/${id}`, { onWait: waitMsg(status) }); } catch (e) { status.textContent = e.message; status.classList.add('err'); return; }
  status.textContent = '';
  const n = st.cases.length;
  const ratings = new Array(n).fill(0);
  const name = h('input', { id: 'r-name', type: 'text', maxlength: 24, placeholder: 'Your name or initials', autocomplete: 'off' });
  const canvas = h('canvas', { role: 'img', 'aria-label': 'CT slice to rate' });
  const counter = h('p', { class: 'eyebrow' });
  const bar = h('i');
  const scale = h('div', { class: 'scale', role: 'group', 'aria-label': 'Rating' });
  const send = h('button', { class: 'btn', type: 'button', text: 'Submit ratings', disabled: true });
  let k = 0;
  const show = () => {
    paintCase(canvas, st.cases[k].image, st.size);
    counter.textContent = `Case ${k + 1} of ${n}`;
    bar.style.width = `${(ratings.filter(Boolean).length / n) * 100}%`;
    [...scale.children].forEach((b, i) => b.setAttribute('aria-pressed', String(ratings[k] === i + 1)));
    send.disabled = ratings.some((r) => !r);
  };
  LABELS.forEach((l, i) => scale.append(h('button', { class: 'chip', type: 'button', 'aria-pressed': 'false', onclick: () => {
    ratings[k] = i + 1;
    if (k < n - 1) k++;
    show();
  } }, `${i + 1}`, h('br'), h('small', { text: l }))));
  const nav = h('div', { class: 'actions' },
    h('button', { class: 'btn ghost', type: 'button', text: '← Previous', onclick: () => { k = Math.max(0, k - 1); show(); } }),
    h('button', { class: 'btn ghost', type: 'button', text: 'Next →', onclick: () => { k = Math.min(n - 1, k + 1); show(); } }), send);
  const out = h('p', { class: 'headline', role: 'status' });
  send.addEventListener('click', async () => {
    const nm = name.value.trim();
    if (!/^[\p{L}\p{N} ._-]{1,24}$/u.test(nm)) { out.textContent = 'Enter a name: letters, digits, spaces, dots or dashes (up to 24).'; return; }
    send.disabled = true;
    try {
      const r = await call(`/v1/studies/${id}/ratings`, { method: 'POST', body: { name: nm, ratings } });
      out.textContent = `Thank you. Your AUC is ${r.auc}: ${r.headline}`;
    } catch (e) { out.textContent = e.message; send.disabled = false; }
  });
  page.append(h('div', { class: 'case-view' },
    h('div', {}, canvas),
    h('div', {}, h('div', { class: 'field' }, h('label', { for: 'r-name', text: 'Reader' }), name), counter, h('div', { class: 'progress' }, bar),
      h('p', { text: 'Is there a small round lesion anywhere in the brain? Rate your confidence.' }), scale, nav, out)));
  show();
}

async function organiser(page, id, key, h, waitMsg) {
  const status = h('p', { class: 'status', role: 'status', text: 'Loading results…' });
  const body = h('div');
  const link = `${location.origin}${location.pathname}#/study/${id}`;
  page.append(h('p', { class: 'eyebrow', text: `Study ${id} · organiser view` }), h('h1', { text: 'Results' }),
    h('p', { class: 'intro', text: 'Share the reader link. Keep this page’s address private: it contains your organiser key.' }),
    h('p', { class: 'keybox', text: link }), status, body);
  const load = async () => {
    status.classList.remove('err');
    try {
      const r = await call(`/v1/studies/${id}/results`, { key, onWait: waitMsg(status) });
      status.textContent = `${r.readers.length} reader(s) so far.`;
      const kids = [];
      if (r.pooled) {
        kids.push(h('p', { class: 'headline', text: `Pooled: ${r.pooled.headline}` }));
        for (const ch of r.pooled.charts || []) kids.push(renderChart(ch));
      }
      kids.push(h('div', { class: 'tbl-wrap' }, h('table', {}, h('caption', { text: 'Readers' }),
        h('thead', {}, h('tr', {}, h('th', { text: 'Reader' }), h('th', { text: 'AUC' }))),
        h('tbody', {}, r.readers.map((x) => h('tr', {}, h('td', { text: x.name }), h('td', { text: x.auc })))))));
      body.replaceChildren(...kids);
    } catch (e) { status.textContent = e.message; status.classList.add('err'); }
  };
  page.append(h('div', { class: 'actions' },
    h('button', { class: 'btn', type: 'button', text: 'Refresh', onclick: load }),
    h('button', { class: 'btn ghost', type: 'button', text: 'Export study (JSON)', onclick: async () => {
      try {
        const doc = await call(`/v1/studies/${id}/export`, { key });
        download(`voxelry-study-${id}.json`, new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' }));
      } catch (e) { status.textContent = e.message; }
    } })));
  load();
}
