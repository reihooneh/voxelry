// Builds the static site into dist/: compiles the Go engine to WebAssembly,
// copies the web app, self-hosts three.js and the fonts, and writes the API
// address into config.js (and the CSP's connect-src).
import { execFileSync } from 'node:child_process';
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const dist = join(root, 'dist');
const api = process.env.VOXELRY_API || 'https://voxelry-api.onrender.com';
if (!/^https:\/\/[a-z0-9.-]+$/.test(api) && !/^http:\/\/127\.0\.0\.1:\d+$/.test(api)) {
  throw new Error('VOXELRY_API must be an https origin');
}

rmSync(dist, { recursive: true, force: true });
mkdirSync(join(dist, 'vendor'), { recursive: true });
mkdirSync(join(dist, 'fonts'), { recursive: true });

// 1. Engine → WebAssembly.
if (!process.env.SKIP_WASM) {
  execFileSync('go', ['build', '-trimpath', '-buildvcs=false', '-ldflags=-s -w', '-o', join(dist, 'voxelry.wasm'), './cmd/wasm'], {
    cwd: root, stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' },
  });
} else if (existsSync(join(root, 'bin', 'voxelry.wasm'))) {
  cpSync(join(root, 'bin', 'voxelry.wasm'), join(dist, 'voxelry.wasm'));
}
const goroot = execFileSync('go', ['env', 'GOROOT']).toString().trim();
const execJs = [join(goroot, 'lib', 'wasm', 'wasm_exec.js'), join(goroot, 'misc', 'wasm', 'wasm_exec.js')].find(existsSync);
cpSync(execJs, join(dist, 'wasm_exec.js'));

// 2. App files.
cpSync(join(root, 'web'), dist, { recursive: true, filter: (p) => !p.endsWith('.test.js') });

// 3. three.js (self-hosted, pinned by package-lock).
cpSync(join(root, 'node_modules', 'three', 'build', 'three.module.min.js'), join(dist, 'vendor', 'three.module.min.js'));
cpSync(join(root, 'node_modules', 'three', 'LICENSE'), join(dist, 'vendor', 'three.LICENSE.txt'));

// 4. Fonts: keep the latin, latin-ext and greek subsets of the weights we use.
let css = '/* Self-hosted from @fontsource (SIL Open Font License 1.1). */\n';
const fonts = [['inter-tight', [400, 500, 700, 800]], ['geist-mono', [400, 500]]];
for (const [pkg, weights] of fonts) {
  const dir = join(root, 'node_modules', '@fontsource', pkg);
  for (const w of weights) {
    const src = readFileSync(join(dir, `${w}.css`), 'utf8');
    for (const block of src.split('/*').slice(1)) {
      const name = block.slice(0, block.indexOf('*/')).trim();
      if (!/-(latin|latin-ext|greek)-\d+-normal$/.test(name)) continue;
      const face = block.slice(block.indexOf('@font-face'));
      const file = `${name}.woff2`;
      cpSync(join(dir, 'files', file), join(dist, 'fonts', file));
      css += face.replace(/src:[^;]+;/, `src: url(./${file}) format('woff2');`).trim() + '\n';
    }
  }
  cpSync(join(dir, 'LICENSE'), join(dist, 'fonts', `${pkg}.LICENSE.txt`));
}
writeFileSync(join(dist, 'fonts', 'fonts.css'), css);

// 5. API address in config and CSP.
writeFileSync(join(dist, 'js', 'config.js'), `export const API = ${JSON.stringify(api)};\n`);
for (const f of readdirSync(dist).filter((f) => f.endsWith('.html'))) {
  const p = join(dist, f);
  writeFileSync(p, readFileSync(p, 'utf8').replaceAll('__API__', api));
}
writeFileSync(join(dist, '.nojekyll'), '');
console.log(`built dist/ (API ${api})`);
