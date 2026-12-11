// Draws engine images (8-bit, base64) onto canvases with a colour map and a
// colour bar.

export function colormap(name, v) {
  const t = v / 255;
  if (name === 'heat') {
    // black → red → amber → white
    const r = Math.min(1, t * 2.2), gg = Math.max(0, Math.min(1, (t - 0.42) * 2.1)), b = Math.max(0, (t - 0.8) * 5);
    return [r * 255, gg * 230, b * 255];
  }
  if (name === 'diverging') {
    const c = (t - 0.5) * 2;
    return c < 0 ? [255 * (1 + c), 255 * (1 + c * 0.75), 255] : [255, 255 * (1 - c * 0.85), 255 * (1 - c)];
  }
  return [v, v, v];
}

function decode(b64) {
  const s = atob(b64);
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
  return out;
}

/** Paint an image spec into a new canvas. */
export function paint(spec) {
  const c = document.createElement('canvas');
  c.width = spec.w; c.height = spec.h;
  const ctx = c.getContext('2d');
  const id = ctx.createImageData(spec.w, spec.h);
  const px = decode(spec.data);
  for (let i = 0; i < px.length && i < spec.w * spec.h; i++) {
    const [r, g, b] = colormap(spec.colormap, px[i]);
    id.data[4 * i] = r; id.data[4 * i + 1] = g; id.data[4 * i + 2] = b; id.data[4 * i + 3] = 255;
  }
  ctx.putImageData(id, 0, 0);
  return c;
}

function fmt(v) {
  const a = Math.abs(v);
  if (a !== 0 && (a >= 1e5 || a < 1e-2)) return v.toExponential(1);
  return String(+v.toPrecision(3));
}

/** A figure with the image, caption and colour bar. */
export function renderImage(spec) {
  const fig = document.createElement('figure');
  fig.className = 'fig';
  const c = paint(spec);
  c.setAttribute('role', 'img');
  c.setAttribute('aria-label', spec.title);
  c.dataset.id = spec.id;
  if (spec.w / spec.h > 1.4) c.style.aspectRatio = `${spec.w} / ${spec.h}`;
  const cap = document.createElement('figcaption');
  cap.textContent = spec.title;
  const bar = document.createElement('div');
  bar.className = 'cbar';
  const lo = document.createElement('span');
  lo.textContent = fmt(spec.lo);
  const hi = document.createElement('span');
  hi.textContent = `${fmt(spec.hi)}${spec.unit ? ` ${spec.unit}` : ''}`;
  const g = document.createElement('canvas');
  g.width = 128; g.height = 1;
  const gc = g.getContext('2d');
  const gd = gc.createImageData(128, 1);
  for (let i = 0; i < 128; i++) {
    const [r, gg, b] = colormap(spec.colormap, Math.round(i / 127 * 255));
    gd.data.set([r, gg, b, 255], 4 * i);
  }
  gc.putImageData(gd, 0, 0);
  bar.append(lo, g, hi);
  fig.append(c, cap, bar);
  return fig;
}
