// Hand-written SVG line charts: nice ticks, optional log axis, guide markers
// whose labels never collide, colours read from the theme at draw time (so a
// PNG export looks the same as the page).

const NS = 'http://www.w3.org/2000/svg';

/** Round tick positions covering [lo, hi]. */
export function niceTicks(lo, hi, count = 5) {
  if (!Number.isFinite(lo) || !Number.isFinite(hi)) return [0, 1];
  if (hi === lo) { hi = lo + 1; lo -= 1; }
  const span = hi - lo;
  const raw = span / Math.max(1, count);
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => span / s <= count) || 10 * mag;
  const start = Math.ceil(lo / step - 1e-9) * step;
  const out = [];
  for (let v = start; v <= hi + step * 1e-9 && out.length < 50; v += step) out.push(+v.toPrecision(12));
  return out;
}

/** Short tick label. */
export function fmt(v) {
  if (v === 0) return '0';
  const a = Math.abs(v);
  if (a >= 1e5 || a < 1e-3) return v.toExponential(0).replace('e+', 'e');
  if (a >= 100) return String(Math.round(v));
  return String(+v.toPrecision(3));
}

function el(name, attrs = {}, text) {
  const e = document.createElementNS(NS, name);
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, String(v));
  if (text != null) e.textContent = text;
  return e;
}

function theme() {
  const cs = getComputedStyle(document.documentElement);
  const g = (n) => cs.getPropertyValue(n).trim() || '#111';
  return { ink: g('--ink'), ink2: g('--ink-2'), hair: g('--hair'), red: g('--red'), paper: g('--paper'),
    series: [g('--c0'), g('--c1'), g('--c2'), g('--c3'), g('--c4')], mono: getComputedStyle(document.body).getPropertyValue('--mono') };
}

/** Render a chart spec into a <figure>. */
export function renderChart(spec) {
  const t = theme();
  const W = 560, H = 300, L = 58, R = 16, T = 16, B = 46;
  const fig = document.createElement('figure');
  fig.className = 'chart';
  const cap = document.createElement('figcaption');
  cap.textContent = spec.title;
  fig.append(cap);
  const svg = el('svg', { viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': spec.title, 'font-family': 'Geist Mono, monospace' });
  let xs = [], ys = [];
  for (const s of spec.series || []) { xs = xs.concat(s.x); ys = ys.concat(s.y); }
  const logY = !!spec.logY;
  const yv = logY ? ys.filter((v) => v > 0).map(Math.log10) : ys;
  let x0 = Math.min(...xs), x1 = Math.max(...xs), y0 = Math.min(...yv), y1 = Math.max(...yv);
  for (const m of spec.markers || []) {
    if (m.axis === 'y') { const v = logY ? Math.log10(Math.max(m.at, 1e-12)) : m.at; y0 = Math.min(y0, v); y1 = Math.max(y1, v); }
  }
  if (!Number.isFinite(x0)) { x0 = 0; x1 = 1; }
  if (!Number.isFinite(y0)) { y0 = 0; y1 = 1; }
  if (x1 === x0) { x1 = x0 + 1; }
  if (y1 === y0) { y1 = y0 + 1; y0 -= 1; }
  const pad = (y1 - y0) * 0.06; y0 -= pad; y1 += pad;
  const sx = (v) => L + (v - x0) / (x1 - x0) * (W - L - R);
  const sy = (v) => T + (1 - ((logY ? Math.log10(Math.max(v, 1e-12)) : v) - y0) / (y1 - y0)) * (H - T - B);
  const syRaw = (lv) => T + (1 - (lv - y0) / (y1 - y0)) * (H - T - B);
  // Grid and ticks.
  const xt = niceTicks(x0, x1, 5).filter((v) => v >= x0 - 1e-9 && v <= x1 + 1e-9);
  for (const v of xt) {
    svg.append(el('line', { x1: sx(v), x2: sx(v), y1: T, y2: H - B, stroke: t.hair, 'stroke-width': 1 }));
    svg.append(el('text', { x: sx(v), y: H - B + 16, 'text-anchor': 'middle', 'font-size': 11, fill: t.ink2, class: 'tick' }, fmt(v)));
  }
  const ytv = logY ? niceTicks(Math.floor(y0), Math.ceil(y1), 5).filter((v) => Number.isInteger(v)) : niceTicks(y0, y1, 5);
  for (const v of ytv) {
    const yy = logY ? syRaw(v) : sy(v);
    if (yy < T - 0.5 || yy > H - B + 0.5) continue;
    svg.append(el('line', { x1: L, x2: W - R, y1: yy, y2: yy, stroke: t.hair, 'stroke-width': 1 }));
    svg.append(el('text', { x: L - 6, y: yy + 4, 'text-anchor': 'end', 'font-size': 11, fill: t.ink2, class: 'tick' }, logY ? fmt(10 ** v) : fmt(v)));
  }
  svg.append(el('line', { x1: L, x2: L, y1: T, y2: H - B, stroke: t.ink, 'stroke-width': 1.5 }));
  svg.append(el('line', { x1: L, x2: W - R, y1: H - B, y2: H - B, stroke: t.ink, 'stroke-width': 1.5 }));
  svg.append(el('text', { x: L + (W - L - R) / 2, y: H - 8, 'text-anchor': 'middle', 'font-size': 12, 'font-weight': 600, fill: t.ink, class: 'lab' }, spec.xLabel));
  svg.append(el('text', { x: 12, y: T + (H - T - B) / 2, 'text-anchor': 'middle', 'font-size': 12, 'font-weight': 600, fill: t.ink, class: 'lab',
    transform: `rotate(-90 12 ${T + (H - T - B) / 2})` }, spec.yLabel));
  // Clip path for data.
  const cid = `c${Math.random().toString(36).slice(2, 9)}`;
  const defs = el('defs');
  const cp = el('clipPath', { id: cid });
  cp.append(el('rect', { x: L, y: T, width: W - L - R, height: H - T - B }));
  defs.append(cp);
  svg.append(defs);
  const g = el('g', { 'clip-path': `url(#${cid})` });
  (spec.series || []).forEach((s, i) => {
    const col = t.series[i % t.series.length];
    let d = '';
    let pen = false;
    for (let k = 0; k < s.x.length; k++) {
      const yy = s.y[k];
      if (!Number.isFinite(yy) || (logY && yy <= 0)) { pen = false; continue; }
      d += `${pen ? 'L' : 'M'}${sx(s.x[k]).toFixed(1)},${sy(yy).toFixed(1)}`;
      pen = true;
    }
    g.append(el('path', { d, fill: 'none', stroke: col, 'stroke-width': i === 0 ? 2.25 : 2, 'stroke-dasharray': s.dashed ? '6 4' : 'none', 'stroke-linejoin': 'round' }));
    if (s.points) {
      for (let k = 0; k < s.x.length; k++) {
        if (!Number.isFinite(s.y[k]) || (logY && s.y[k] <= 0)) continue;
        g.append(el('rect', { x: sx(s.x[k]) - 2.5, y: sy(s.y[k]) - 2.5, width: 5, height: 5, fill: col }));
      }
    }
  });
  svg.append(g);
  // Markers with collision-free labels.
  const boxes = [];
  const place = (x, y, w) => {
    for (let tries = 0; tries < 12; tries++) {
      const hit = boxes.some((b) => x < b.x + b.w && x + w > b.x && y - 10 < b.y && y > b.y - 10);
      if (!hit) break;
      y += 12;
    }
    boxes.push({ x, y, w });
    return y;
  };
  for (const m of spec.markers || []) {
    const w = m.label.length * 6.2 + 4;
    if (m.axis === 'x') {
      if (!(m.at >= x0 && m.at <= x1)) continue;
      const x = sx(m.at);
      svg.append(el('line', { x1: x, x2: x, y1: T, y2: H - B, stroke: t.red, 'stroke-width': 1, 'stroke-dasharray': '3 3' }));
      const right = x + w + 4 > W - R;
      const lx = right ? x - 4 - w : x + 4;
      const ly = place(lx, T + 12, w);
      svg.append(el('text', { x: right ? x - 4 : x + 4, y: ly, 'text-anchor': right ? 'end' : 'start', 'font-size': 10, fill: t.red, class: 'marklab' }, m.label));
    } else {
      const yy = sy(m.at);
      if (!(yy >= T && yy <= H - B)) continue;
      svg.append(el('line', { x1: L, x2: W - R, y1: yy, y2: yy, stroke: t.red, 'stroke-width': 1, 'stroke-dasharray': '3 3' }));
      const lx = W - R - w;
      const ly = place(lx, Math.max(T + 10, yy - 4), w);
      svg.append(el('text', { x: W - R - 2, y: ly, 'text-anchor': 'end', 'font-size': 10, fill: t.red, class: 'marklab' }, m.label));
    }
  }
  fig.append(svg);
  const leg = document.createElement('div');
  leg.className = 'legend';
  (spec.series || []).forEach((s, i) => {
    const item = document.createElement('span');
    const sw = document.createElement('i');
    if (s.dashed) sw.className = 'dash';
    sw.style.color = t.series[i % t.series.length];
    item.append(sw, document.createTextNode(s.name));
    leg.append(item);
  });
  fig.append(leg);
  return fig;
}
