// The hub's centrepiece: a CT gantry turning around a 3D head phantom. Each
// view the engine's real sinogram gains a row, and the slice beside it is
// rebuilt by filtered back-projection, view by view, in front of you.
import * as THREE from '../vendor/three.module.min.js';
import * as engine from './engine.js';

const VIEWS = 90;
const N = 64;

function css(name, fallback) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
}

function decode(b64) {
  const s = atob(b64);
  const a = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) a[i] = s.charCodeAt(i);
  return a;
}

// Ramp-filter one sinogram row (Ram-Lak kernel in the spatial domain).
function rampRow(row) {
  const n = row.length;
  const out = new Float32Array(n);
  for (let i = 0; i < n; i++) {
    let s = row[i] * 0.25;
    for (let k = 1; k < n; k += 2) {
      const h = -1 / (k * k * Math.PI * Math.PI);
      if (i - k >= 0) s += h * row[i - k];
      if (i + k < n) s += h * row[i + k];
    }
    out[i] = s;
  }
  return out;
}

export async function mountGantry(canvas, label) {
  const res = await engine.run('ct', { phantom: 'head', n: String(N), views: String(VIEWS), filter: 'ramlak', dose: '0', wl: '40', ww: '400' });
  if (!res.ok || !canvas.isConnected) return;
  const sinoImg = res.result.images.find((i) => i.id === 'sinogram');
  const D = sinoImg.w;
  const sino = decode(sinoImg.data);
  const span = sinoImg.hi - sinoImg.lo;
  const filtered = [];
  for (let v = 0; v < VIEWS; v++) {
    const row = new Float32Array(D);
    for (let d = 0; d < D; d++) row[d] = sinoImg.lo + span * sino[v * D + d] / 255;
    filtered.push(rampRow(row));
  }

  const ink = css('--ink', '#111'), paper = css('--paper', '#f2f1ec'), red = css('--red', '#e2231a'), paper2 = css('--paper-2', '#e8e7e1');
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: true, alpha: false });
  renderer.setPixelRatio(Math.min(devicePixelRatio || 1, 2));
  const scene = new THREE.Scene();
  scene.background = new THREE.Color(paper2);
  const camera = new THREE.PerspectiveCamera(34, 1, 0.1, 100);
  camera.position.set(3.4, 2.0, 10.2);
  camera.lookAt(0.62, -0.05, 0);
  scene.add(new THREE.AmbientLight(0xffffff, 1.6));
  const sun = new THREE.DirectionalLight(0xffffff, 1.6);
  sun.position.set(3, 5, 6);
  scene.add(sun);

  const world = new THREE.Group();
  scene.add(world);
  // Gantry ring (stationary housing) and rotating assembly.
  const ring = new THREE.Mesh(new THREE.TorusGeometry(2.05, 0.16, 18, 96), new THREE.MeshStandardMaterial({ color: ink, roughness: 0.6 }));
  world.add(ring);
  const rotor = new THREE.Group();
  world.add(rotor);
  const tube = new THREE.Mesh(new THREE.BoxGeometry(0.55, 0.42, 0.5), new THREE.MeshStandardMaterial({ color: red, roughness: 0.5 }));
  tube.position.set(0, 1.78, 0);
  rotor.add(tube);
  const detMat = new THREE.MeshStandardMaterial({ color: ink, roughness: 0.4 });
  for (let i = -6; i <= 6; i++) {
    const cell = new THREE.Mesh(new THREE.BoxGeometry(0.17, 0.12, 0.42), detMat);
    cell.position.set(i * 0.19, -1.8, 0);
    rotor.add(cell);
  }
  // Parallel ray sheet.
  const rayMat = new THREE.LineBasicMaterial({ color: red, transparent: true, opacity: 0.55 });
  for (let i = -6; i <= 6; i++) {
    const g = new THREE.BufferGeometry().setFromPoints([new THREE.Vector3(i * 0.19, 1.55, 0), new THREE.Vector3(i * 0.19, -1.72, 0)]);
    rotor.add(new THREE.Line(g, rayMat));
  }
  // Head phantom: stacked ellipsoids (skull shell, brain, ventricles).
  const shell = new THREE.Mesh(new THREE.SphereGeometry(1, 40, 28), new THREE.MeshStandardMaterial({ color: 0xffffff, transparent: true, opacity: 0.28, roughness: 0.3, depthWrite: false }));
  shell.scale.set(0.69 * 1.6, 0.92 * 1.6, 0.9);
  world.add(shell);
  const brainMat = new THREE.MeshStandardMaterial({ color: css('--ink-3', '#7a7a75'), transparent: true, opacity: 0.45, depthWrite: false });
  for (const [a, b, x, y, z] of [[0.11, 0.31, 0.22, 0, 0.5], [0.16, 0.41, -0.22, 0, 0.5], [0.21, 0.25, 0, 0.35, 0.4]]) {
    const m = new THREE.Mesh(new THREE.SphereGeometry(1, 24, 16), brainMat);
    m.scale.set(a * 1.6, b * 1.6, z * 0.6);
    m.position.set(x * 1.6, y * 1.6, 0);
    world.add(m);
  }
  // Sinogram and slice planes.
  const mkTex = (w, hgt) => {
    const data = new Uint8Array(w * hgt * 4);
    const tex = new THREE.DataTexture(data, w, hgt, THREE.RGBAFormat);
    tex.magFilter = THREE.NearestFilter;
    tex.colorSpace = THREE.SRGBColorSpace;
    tex.needsUpdate = true;
    return { tex, data };
  };
  const sT = mkTex(D, VIEWS);
  const rT = mkTex(N, N);
  const frame = (w, hgt, tex, x, y, title) => {
    const grp = new THREE.Group();
    const plane = new THREE.Mesh(new THREE.PlaneGeometry(w, hgt), new THREE.MeshBasicMaterial({ map: tex }));
    const border = new THREE.Mesh(new THREE.PlaneGeometry(w + 0.08, hgt + 0.08), new THREE.MeshBasicMaterial({ color: ink }));
    border.position.z = -0.01;
    grp.add(border, plane);
    grp.position.set(x, y, -1.4);
    grp.userData.title = title;
    world.add(grp);
    return grp;
  };
  frame(1.2, 1.2 * VIEWS / D, sT.tex, 2.85, 0.8, 'sinogram');
  frame(1.2, 1.2, rT.tex, 2.85, -0.85, 'slice');

  const acc = new Float32Array(N * N);
  const c0 = (D - 1) / 2;
  const addView = (v) => {
    const th = Math.PI * v / VIEWS;
    const ct = Math.cos(th), st = Math.sin(th);
    const q = filtered[v];
    for (let j = 0; j < N; j++) {
      const y = N / 2 - j - 0.5;
      for (let i = 0; i < N; i++) {
        const x = i + 0.5 - N / 2;
        const t = x * ct + y * st + c0;
        const k = Math.floor(t);
        if (k < 0 || k >= D - 1) continue;
        const f = t - k;
        acc[j * N + i] += q[k] * (1 - f) + q[k + 1] * f;
      }
    }
    // Sinogram row v (texture row 0 is the bottom, so flip).
    const row = VIEWS - 1 - v;
    for (let d = 0; d < D; d++) {
      const g = sino[v * D + d];
      sT.data.set([g, g, g, 255], 4 * (row * D + d));
    }
    sT.tex.needsUpdate = true;
  };
  const paintSlice = () => {
    let lo = Infinity, hi = -Infinity;
    for (const a of acc) { if (a < lo) lo = a; if (a > hi) hi = a; }
    for (let j = 0; j < N; j++) {
      for (let i = 0; i < N; i++) {
        // Window on soft tissue once enough views are in.
        const val = acc[j * N + i];
        const g = Math.max(0, Math.min(255, 255 * (val - lo) / Math.max(hi - lo, 1e-9) * 1.15));
        const row = N - 1 - j;
        rT.data.set([g, g, g, 255], 4 * (row * N + i));
      }
    }
    rT.tex.needsUpdate = true;
  };

  // Drag to orbit.
  let yaw = 0, pitch = 0, dragging = false, px = 0, py = 0;
  canvas.addEventListener('pointerdown', (e) => { dragging = true; px = e.clientX; py = e.clientY; canvas.setPointerCapture(e.pointerId); });
  canvas.addEventListener('pointermove', (e) => {
    if (!dragging) return;
    yaw += (e.clientX - px) * 0.008; pitch += (e.clientY - py) * 0.006;
    pitch = Math.max(-0.7, Math.min(0.7, pitch));
    px = e.clientX; py = e.clientY;
  });
  canvas.addEventListener('pointerup', () => { dragging = false; });

  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
  let view = 0, last = 0, visible = true, raf = 0;
  const io = new IntersectionObserver((es) => { visible = es[0].isIntersecting; });
  io.observe(canvas);
  if (reduce) { for (; view < VIEWS; view++) addView(view); paintSlice(); }

  const resize = () => {
    const w = canvas.clientWidth, hgt = canvas.clientHeight;
    if (canvas.width !== Math.round(w * renderer.getPixelRatio()) || canvas.height !== Math.round(hgt * renderer.getPixelRatio())) {
      renderer.setSize(w, hgt, false);
      camera.aspect = w / Math.max(hgt, 1);
      camera.updateProjectionMatrix();
    }
  };
  const tick = (t) => {
    if (!canvas.isConnected) { cancelAnimationFrame(raf); io.disconnect(); renderer.dispose(); return; }
    raf = requestAnimationFrame(tick);
    if (!visible) return;
    resize();
    if (!reduce && t - last > 70) {
      last = t;
      if (view < VIEWS) { addView(view); paintSlice(); view++; }
      else if (view < VIEWS + 30) view++;
      else { view = 0; acc.fill(0); sT.data.fill(0); }
      if (label) label.textContent = `Parallel-beam CT · ${Math.min(view, VIEWS)} / ${VIEWS} views`;
    }
    rotor.rotation.z = -Math.PI * Math.min(view, VIEWS) / VIEWS;
    world.rotation.y = yaw + (reduce ? 0 : Math.sin(t / 4000) * 0.08);
    world.rotation.x = pitch;
    renderer.render(scene, camera);
  };
  raf = requestAnimationFrame(tick);
}
