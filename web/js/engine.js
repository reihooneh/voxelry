// Promise wrapper around the engine worker. One worker, one queue; a run
// that takes too long can be cancelled by restarting the worker.
let worker = null;
let seq = 0;
const pending = new Map();

function start() {
  worker = new Worker(new URL('./worker.js', import.meta.url));
  worker.onmessage = (ev) => {
    const { id, ok, json, error } = ev.data;
    const p = pending.get(id);
    if (!p) return;
    pending.delete(id);
    if (!ok) { p.reject(new Error(error)); return; }
    try { p.resolve(JSON.parse(json)); } catch (e) { p.reject(e); }
  };
  worker.onerror = (e) => {
    for (const p of pending.values()) p.reject(new Error(e.message || 'engine crashed'));
    pending.clear();
  };
}

function call(msg) {
  if (!worker) start();
  const id = ++seq;
  return new Promise((resolve, reject) => {
    pending.set(id, { resolve, reject });
    worker.postMessage({ id, ...msg });
  });
}

export const meta = () => call({ op: 'meta' });
export const run = (tool, inputs) => call({ op: 'run', tool, inputs });

/** Stop whatever is running (the worker restarts lazily). */
export function cancel() {
  if (!worker) return;
  worker.terminate();
  worker = null;
  for (const p of pending.values()) p.reject(new Error('cancelled'));
  pending.clear();
}
