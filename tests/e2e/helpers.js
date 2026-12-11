// Shared checks: network isolation, console errors, layout integrity.
import { expect } from '@playwright/test';

export const API = 'https://voxelry-api.onrender.com';
export const TOOLS = ['spectrum', 'ct', 'iterative', 'dualenergy', 'bloch', 'mrcontrast', 'kspace', 'relaxometry',
  'beamform', 'doppler', 'decay', 'shielding', 'mtf', 'nps', 'roc'];

/** Fail on any request that is not the site itself or its own API (mocked). */
export async function guard(page, apiMock = {}) {
  const foreign = [];
  const errors = [];
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', (e) => errors.push(String(e)));
  await page.route('**/*', async (route) => {
    const url = route.request().url();
    if (url.startsWith('http://127.0.0.1:4173/') || url.startsWith('data:') || url.startsWith('blob:')) return route.continue();
    if (url.startsWith(API)) {
      const path = new URL(url).pathname;
      const hit = Object.entries(apiMock).find(([p]) => path === p || path.startsWith(p));
      const body = hit ? hit[1] : { status: 'ok' };
      return route.fulfill({ status: body.__status || 200, contentType: 'application/json',
        headers: { 'access-control-allow-origin': 'http://127.0.0.1:4173' }, body: JSON.stringify(body) });
    }
    foreign.push(url);
    return route.abort();
  });
  return { foreign, errors };
}

/** Layout audit run inside the page. */
export async function audit(page) {
  return page.evaluate(() => {
    const problems = [];
    const doc = document.documentElement;
    if (doc.scrollWidth > window.innerWidth + 1) problems.push(`horizontal scroll: ${doc.scrollWidth} > ${window.innerWidth}`);
    const csp = document.querySelector('meta[http-equiv="Content-Security-Policy"]');
    if (!csp || !/connect-src 'self' https:\/\/voxelry-api\.onrender\.com/.test(csp.content) || /unsafe-inline/.test(csp.content)) problems.push('missing or weak CSP');
    const visible = (el) => {
      const s = getComputedStyle(el);
      if (s.visibility === 'hidden' || s.display === 'none' || Number(s.opacity) === 0) return false;
      return !el.closest('[hidden]') && !el.closest('.sr') && !el.closest('option');
    };
    // Text boxes from every visible text node (exact glyph runs).
    const boxes = [];
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (!n.textContent.trim() || !n.parentElement || !visible(n.parentElement)) continue;
      if (n.parentElement.closest('script,style,noscript,select,canvas')) continue;
      const r = document.createRange();
      r.selectNodeContents(n);
      for (const b of r.getClientRects()) if (b.width > 1 && b.height > 1) boxes.push({ b, el: n.parentElement, t: n.textContent.trim().slice(0, 30) });
    }
    for (const el of document.querySelectorAll('input, select, button, textarea')) {
      if (!visible(el)) continue;
      const b = el.getBoundingClientRect();
      if (b.width > 1 && b.height > 1) boxes.push({ b, el, t: `<${el.tagName.toLowerCase()} ${el.name || el.type || ''}>`, control: true });
    }
    const inter = (a, b) => Math.max(0, Math.min(a.right, b.right) - Math.max(a.left, b.left) - 1) * Math.max(0, Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) - 1);
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        const A = boxes[i], B = boxes[j];
        if (A.el === B.el || A.el.contains(B.el) || B.el.contains(A.el)) continue;
        if (inter(A.b, B.b) > 4) { problems.push(`overlap: "${A.t}" × "${B.t}"`); if (problems.length > 12) return problems; }
      }
    }
    // SVG text must stay inside its chart.
    for (const t of document.querySelectorAll('svg text')) {
      const svg = t.ownerSVGElement.getBoundingClientRect();
      const b = t.getBoundingClientRect();
      if (b.width === 0) continue;
      if (b.left < svg.left - 1 || b.right > svg.right + 1 || b.top < svg.top - 1 || b.bottom > svg.bottom + 1) problems.push(`svg text outside chart: "${t.textContent}"`);
    }
    return problems;
  });
}

export async function expectClean(page, ctx) {
  const problems = await audit(page);
  expect(problems, problems.join('\n')).toEqual([]);
  expect(ctx.foreign, `foreign requests: ${ctx.foreign.join(', ')}`).toEqual([]);
  expect(ctx.errors, `console errors: ${ctx.errors.join(' | ')}`).toEqual([]);
}
