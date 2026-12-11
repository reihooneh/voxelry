// CSV / JSON / PNG export and share links.

export function download(name, blob) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = name;
  document.body.append(a);
  a.click();
  setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
}

/** Quote a CSV cell (and neutralise spreadsheet formula injection). */
export function csvCell(v) {
  let s = String(v ?? '');
  if (/^[=+\-@\t\r]/.test(s) && !/^-?\d/.test(s)) s = `'${s}`;
  return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

/** All chart series as long-format CSV. */
export function resultCSV(result) {
  const rows = [['chart', 'series', 'x', 'y']];
  for (const ch of result.charts || []) {
    for (const s of ch.series) {
      for (let i = 0; i < s.x.length; i++) rows.push([ch.title, s.name, s.x[i], s.y[i]]);
    }
  }
  rows.push([]);
  rows.push(['stat', 'value', 'unit', '']);
  for (const st of result.stats || []) rows.push([st.label, st.value, st.unit || '', '']);
  return rows.map((r) => r.map(csvCell).join(',')).join('\n');
}

/** Rasterise an inline SVG (colours are attributes) to PNG. */
export function svgToPNG(svg, name, bg) {
  const xml = new XMLSerializer().serializeToString(svg);
  const img = new Image();
  const url = URL.createObjectURL(new Blob([xml], { type: 'image/svg+xml' }));
  img.onload = () => {
    const c = document.createElement('canvas');
    c.width = 1120; c.height = 600;
    const ctx = c.getContext('2d');
    ctx.fillStyle = bg;
    ctx.fillRect(0, 0, c.width, c.height);
    ctx.drawImage(img, 0, 0, c.width, c.height);
    URL.revokeObjectURL(url);
    c.toBlob((b) => b && download(name, b), 'image/png');
  };
  img.src = url;
}

export function canvasToPNG(canvas, name) {
  const c = document.createElement('canvas');
  const k = Math.max(1, Math.floor(512 / canvas.width));
  c.width = canvas.width * k; c.height = canvas.height * k;
  const ctx = c.getContext('2d');
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(canvas, 0, 0, c.width, c.height);
  c.toBlob((b) => b && download(name, b), 'image/png');
}
