// Client for the Voxelry API on Render. The free instance sleeps after about
// 15 idle minutes and takes up to a minute to wake, so the first call pings
// /healthz with patience and tells the user what is happening.
import { API } from './config.js';

const statusEl = () => document.getElementById('api-status');
let awake = false;

export function setStatus(state, text) {
  const el = statusEl();
  if (!el) return;
  el.dataset.state = state;
  el.textContent = text;
}

async function fetchJSON(path, opts = {}, timeout = 25000) {
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), timeout);
  try {
    const res = await fetch(API + path, {
      method: opts.method || 'GET',
      headers: { ...(opts.body ? { 'Content-Type': 'application/json' } : {}), ...(opts.key ? { Authorization: `Bearer ${opts.key}` } : {}) },
      body: opts.body ? JSON.stringify(opts.body) : undefined,
      signal: ctl.signal, credentials: 'omit', cache: 'no-store', referrerPolicy: 'no-referrer',
    });
    let data = null;
    try { data = await res.json(); } catch { data = null; }
    if (!res.ok) throw new Error((data && data.error) || `HTTP ${res.status}`);
    return data;
  } finally {
    clearTimeout(timer);
  }
}

/** Wake the server if needed; onWait(seconds) reports progress. */
export async function wake(onWait) {
  if (awake) return true;
  setStatus('waking', 'waking…');
  const start = Date.now();
  while (Date.now() - start < 90000) {
    try {
      await fetchJSON('/healthz', {}, 12000);
      awake = true;
      setStatus('up', 'online');
      return true;
    } catch {
      if (onWait) onWait(Math.round((Date.now() - start) / 1000));
      await new Promise((r) => setTimeout(r, 4000));
    }
  }
  setStatus('down', 'unreachable');
  return false;
}

export async function call(path, opts) {
  if (!(await wake(opts && opts.onWait))) throw new Error('The API did not answer. The rest of Voxelry still works in your browser.');
  return fetchJSON(path, opts);
}
