// Isochromats on the Bloch sphere: grey arrows for a sample of spins and a
// red arrow for their sum (the signal), scrubbed with a time slider.
import * as THREE from '../vendor/three.module.min.js';

function css(name, fallback) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
}

export function mountBloch(canvas, extra, slider, label) {
  const frames = extra.frames || [];
  const times = extra.frameTimes || [];
  if (!frames.length) return;
  const ink = css('--ink', '#111'), red = css('--red', '#e2231a'), paper2 = css('--paper-2', '#e8e7e1'), hair = css('--hair', '#c9c8c1');
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: true });
  renderer.setPixelRatio(Math.min(devicePixelRatio || 1, 2));
  const scene = new THREE.Scene();
  scene.background = new THREE.Color(paper2);
  const camera = new THREE.PerspectiveCamera(36, 16 / 10, 0.1, 50);
  camera.position.set(2.0, 1.45, 1.75);
  camera.lookAt(0, 0, 0.1);
  camera.up.set(0, 0, 1);
  camera.lookAt(0, 0, 0.1);
  const root = new THREE.Group();
  scene.add(root);
  // Sphere wireframe: equator and meridians.
  const wire = new THREE.LineBasicMaterial({ color: hair });
  const circle = (rot) => {
    const pts = [];
    for (let i = 0; i <= 96; i++) { const a = (i / 96) * Math.PI * 2; pts.push(new THREE.Vector3(Math.cos(a), Math.sin(a), 0)); }
    const l = new THREE.Line(new THREE.BufferGeometry().setFromPoints(pts), wire);
    l.rotation.set(...rot);
    root.add(l);
  };
  circle([0, 0, 0]); circle([Math.PI / 2, 0, 0]); circle([0, Math.PI / 2, 0]);
  const axis = (v, col) => root.add(new THREE.ArrowHelper(v, new THREE.Vector3(), 1.25, col, 0.07, 0.04));
  axis(new THREE.Vector3(1, 0, 0), new THREE.Color(ink)); axis(new THREE.Vector3(0, 1, 0), new THREE.Color(ink)); axis(new THREE.Vector3(0, 0, 1), new THREE.Color(ink));
  const spins = [];
  for (let i = 0; i < 12; i++) {
    const a = new THREE.ArrowHelper(new THREE.Vector3(0, 0, 1), new THREE.Vector3(), 1, new THREE.Color(css('--ink-3', '#7a7a75')), 0.06, 0.035);
    root.add(a);
    spins.push(a);
  }
  const net = new THREE.ArrowHelper(new THREE.Vector3(0, 0, 1), new THREE.Vector3(), 1, new THREE.Color(red), 0.12, 0.07);
  net.line.material.linewidth = 3;
  root.add(net);
  const set = (arrow, x, y, z) => {
    const v = new THREE.Vector3(x, y, z);
    const len = v.length();
    if (len < 1e-4) { arrow.visible = false; return; }
    arrow.visible = true;
    arrow.setDirection(v.clone().normalize());
    arrow.setLength(len, Math.min(0.12, len * 0.3), Math.min(0.07, len * 0.2));
  };
  const show = (k) => {
    const f = frames[Math.max(0, Math.min(frames.length - 1, k))];
    for (let i = 0; i < 12; i++) set(spins[i], f[3 * i], f[3 * i + 1], f[3 * i + 2]);
    set(net, f[36], f[37], f[38]);
    if (label) label.textContent = `t = ${times[k] ?? 0} ms`;
  };
  let k = 0, playing = !matchMedia('(prefers-reduced-motion: reduce)').matches, last = 0, raf = 0, drag = false, px = 0, yaw = 0;
  slider.addEventListener('input', () => { k = Number(slider.value); playing = false; show(k); });
  canvas.addEventListener('pointerdown', (e) => { drag = true; px = e.clientX; canvas.setPointerCapture(e.pointerId); });
  canvas.addEventListener('pointermove', (e) => { if (drag) { yaw += (e.clientX - px) * 0.01; px = e.clientX; } });
  canvas.addEventListener('pointerup', () => { drag = false; });
  canvas.addEventListener('dblclick', () => { playing = true; });
  show(0);
  const tick = (t) => {
    if (!canvas.isConnected) { cancelAnimationFrame(raf); renderer.dispose(); return; }
    raf = requestAnimationFrame(tick);
    const w = canvas.clientWidth, hgt = canvas.clientHeight;
    if (canvas.width !== Math.round(w * renderer.getPixelRatio())) { renderer.setSize(w, hgt, false); camera.aspect = w / Math.max(hgt, 1); camera.updateProjectionMatrix(); }
    if (playing && t - last > 45) {
      last = t;
      k = (k + 1) % frames.length;
      slider.value = String(k);
      show(k);
    }
    root.rotation.z = yaw;
    renderer.render(scene, camera);
  };
  raf = requestAnimationFrame(tick);
}
