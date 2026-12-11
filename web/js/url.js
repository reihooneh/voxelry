// Routes and shareable links. Everything decoded from a URL is treated as
// untrusted: keys and values are length-limited here and then validated
// against the tool's schema before the engine ever sees them.

const KEY = /^[a-z0-9]{1,16}$/;
const ID = /^[a-z0-9]{2,20}$/;

/** Parse a location hash into a route. */
export function parseHash(hash) {
  const h = String(hash || '').replace(/^#/, '');
  const [path, query = ''] = h.split('?');
  const parts = path.split('/').filter(Boolean);
  const params = {};
  if (query.length <= 2000) {
    let n = 0;
    for (const pair of query.split('&')) {
      if (!pair || ++n > 40) continue;
      const i = pair.indexOf('=');
      let k, v;
      try {
        k = decodeURIComponent(i < 0 ? pair : pair.slice(0, i));
        v = decodeURIComponent(i < 0 ? '' : pair.slice(i + 1));
      } catch { continue; }
      if (KEY.test(k) && v.length <= 200) params[k] = v;
    }
  }
  if (parts[0] === 't' && ID.test(parts[1] || '')) return { route: 'tool', id: parts[1], params };
  if (parts[0] === 'methods') return { route: 'methods', params };
  if (parts[0] === 'study') {
    const sid = /^[a-f0-9]{10}$/.test(parts[1] || '') ? parts[1] : null;
    return { route: 'study', id: sid, params };
  }
  return { route: 'hub', params };
}

/** Build a hash for a tool with its inputs. */
export function toolHash(id, values) {
  const q = Object.entries(values || {})
    .filter(([k]) => KEY.test(k))
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
    .join('&');
  return `#/t/${id}${q ? `?${q}` : ''}`;
}

/** Check raw values against a tool schema (browser limits). Returns the
 * accepted values (defaults where rejected) and the list of rejected keys. */
export function sanitize(tool, raw) {
  const values = {};
  const rejected = [];
  for (const p of tool.params) {
    const has = Object.prototype.hasOwnProperty.call(raw, p.key);
    let v = has ? String(raw[p.key]) : p.default;
    let ok = true;
    if (p.kind === 'number' || p.kind === 'int') {
      const s = v.trim();
      const x = s === '' || s.length > 32 ? NaN : Number(s);
      const hi = p.browserMax > 0 ? p.browserMax : p.max;
      ok = Number.isFinite(x) && x >= p.min && x <= hi && (p.kind !== 'int' || Number.isInteger(x));
      if (ok) v = s;
    } else if (p.kind === 'select') {
      ok = p.options.some((o) => o.value === v);
    } else if (p.kind === 'text') {
      ok = v.length <= (p.maxLen || 200);
    }
    if (!ok) { rejected.push(p.key); v = p.default; }
    values[p.key] = v;
  }
  for (const k of Object.keys(raw)) if (!tool.params.some((p) => p.key === k)) rejected.push(k);
  return { values, rejected };
}
