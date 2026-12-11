// Web Worker that hosts the Go engine (WebAssembly) off the main thread.
/* global Go, voxelry */
importScripts('../wasm_exec.js');

let ready = null;

async function boot() {
  const go = new Go();
  let inst;
  try {
    inst = await WebAssembly.instantiateStreaming(fetch('../voxelry.wasm'), go.importObject);
  } catch {
    const buf = await (await fetch('../voxelry.wasm')).arrayBuffer();
    inst = await WebAssembly.instantiate(buf, go.importObject);
  }
  go.run(inst.instance);
  for (let i = 0; i < 200 && typeof self.voxelry === 'undefined'; i++) {
    await new Promise((r) => setTimeout(r, 5));
  }
  if (typeof self.voxelry === 'undefined') throw new Error('engine did not start');
}

self.onmessage = async (ev) => {
  const { id, op, tool, inputs } = ev.data || {};
  try {
    if (!ready) ready = boot();
    await ready;
    let out;
    if (op === 'meta') out = self.voxelry.meta();
    else if (op === 'run') out = self.voxelry.run(String(tool), JSON.stringify(inputs || {}));
    else throw new Error('unknown op');
    self.postMessage({ id, ok: true, json: out });
  } catch (err) {
    self.postMessage({ id, ok: false, error: String(err && err.message || err) });
  }
};
