# Voxelry

**Fifteen working instruments for the physics of medical images, from an X-ray tube's spectrum to a reader study's ROC curve, on one tested Go engine that runs in your browser and behind a small API.**

[![CI](https://github.com/reihooneh/voxelry/actions/workflows/ci.yml/badge.svg)](https://github.com/reihooneh/voxelry/actions/workflows/ci.yml)
[![Live demo](https://img.shields.io/badge/demo-live-e2231a)](https://reihooneh.github.io/voxelry/)
[![API](https://img.shields.io/badge/API-Render-111111)](https://voxelry-api.onrender.com/healthz)
![Go → WebAssembly](https://img.shields.io/badge/engine-Go%201.24%20%E2%86%92%20WebAssembly-00ADD8?logo=go&logoColor=white)
![Tools](https://img.shields.io/badge/tools-15-111111)
![Runtime dependencies](https://img.shields.io/badge/Go%20dependencies-0-2f8a57)
[![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

- **Live site:** https://reihooneh.github.io/voxelry/
- **API:** https://voxelry-api.onrender.com ([`/healthz`](https://voxelry-api.onrender.com/healthz), [`/v1/openapi.json`](https://voxelry-api.onrender.com/v1/openapi.json)) — free tier, so the first call after a quiet spell can take up to a minute to wake it.

![Voxelry hub with the 3D CT gantry rebuilding a slice](docs/hub.png)

## Why I built this

I study computer science alongside health and medicine, and the physics of imaging is where the two meet most directly. Every CT, MRI or ultrasound image is the output of an algorithm: a Radon transform inverted, spins rotated and relaxed, echoes delayed and summed. Yet students usually meet these ideas as formulas on a slide or in scattered one-off calculators that show a number and hide the method.

Voxelry is the opposite: each tool runs the real algorithm (an exact sinogram, a Bloch simulation, a delay-and-sum field, a maximum-likelihood ROC fit), shows its inputs, result, method, worked steps and limits, and can hand its output to the next tool. Every tool is unit-tested against a closed form, a published dataset or a brute-force reference.

## The tools

| # | Category | Tool | Problem it solves | Technique |
|---|---|---|---|---|
| 01 | X-ray & CT | [X-ray beam & HVL](https://reihooneh.github.io/voxelry/#/t/spectrum) | How penetrating is this beam, and how much survives the patient? | Kramers spectrum, NIST attenuation, air-kerma weighting, bisection for HVL₁/HVL₂ |
| 02 | X-ray & CT | [CT scanner & FBP](https://reihooneh.github.io/voxelry/#/t/ct) | How do shadows become a slice; what do fewer views or less dose cost? | Exact Radon transform of ellipses, Poisson noise, FFT ramp filters, back-projection |
| 03 | X-ray & CT | [Iterative reconstruction](https://reihooneh.github.io/voxelry/#/t/iterative) | Can we scan with fewer views and less dose? | SIRT / OS-SART on a matched projector, non-negativity, ASD-POCS total variation |
| 04 | X-ray & CT | [Dual-energy decomposition](https://reihooneh.github.io/voxelry/#/t/dualenergy) | How much iodine is in a lesion; can contrast be removed? | Spectrum-weighted basis attenuation, 2×2 inversion per pixel, noise propagation |
| 05 | MRI | [Bloch simulator](https://reihooneh.github.io/voxelry/#/t/bloch) | What do spins do in an FID, spin echo, inversion or pulse train? | Exact Bloch solution for a Lorentzian isochromat ensemble |
| 06 | MRI | [MR contrast optimiser](https://reihooneh.github.io/voxelry/#/t/mrcontrast) | Which TR/TE/TI/flip makes two tissues most different per minute? | SE, IR and spoiled-GRE signal equations, grid + golden-section search |
| 07 | MRI | [k-space explorer](https://reihooneh.github.io/voxelry/#/t/kspace) | Why do skipped lines cause ghosts, ringing or blur? | 2D FFT, sampling masks, zero-filled reconstruction |
| 08 | MRI | [T1/T2 mapping](https://reihooneh.github.io/voxelry/#/t/relaxometry) | How precisely can a scan measure T1 or T2? | Levenberg–Marquardt on Rician data, Jacobian covariance, Monte Carlo coverage |
| 09 | Ultrasound | [Beamforming & resolution](https://reihooneh.github.io/voxelry/#/t/beamform) | How sharp is the beam; when do grating lobes appear? | Narrowband delay-and-sum field, −6 dB width search, grating-lobe prediction |
| 10 | Ultrasound | [Doppler & aliasing](https://reihooneh.github.io/voxelry/#/t/doppler) | Why does fast flow wrap; how bad is an angle error? | Slow-time IQ simulation, Kasai autocorrelation, STFT spectrogram |
| 11 | Nuclear medicine & safety | [Generators & decay](https://reihooneh.github.io/voxelry/#/t/decay) | When is a Tc-99m or Ga-68 generator ready again? | Bateman equations with elutions, checked against RK4 |
| 12 | Nuclear medicine & safety | [PET room shielding](https://reihooneh.github.io/voxelry/#/t/shielding) | How much lead or concrete keeps the room next door safe? | AAPM TG-108 workload, Archer broad-beam transmission and its exact inverse |
| 13 | Image quality | [MTF from an edge](https://reihooneh.github.io/voxelry/#/t/mtf) | How much fine detail survives? | Circular-edge method: oversampled ESF → LSF → FFT |
| 14 | Image quality | [Noise power spectrum](https://reihooneh.github.io/voxelry/#/t/nps) | Is the noise fine-grained or blotchy? | Difference images, ROI periodograms, radial average, Parseval check |
| 15 | Image quality | [ROC analysis](https://reihooneh.github.io/voxelry/#/t/roc) | How well do readers separate disease from health? | Mann–Whitney AUC, Hanley–McNeil and DeLong SEs, Dorfman–Alf binormal ML |

Plus a **live reader study** (needs the API): an organiser creates a study, readers rate server-rendered low-dose CT slices on their own devices, and the organiser sees per-reader AUCs and a pooled ROC curve.

**Workflows** (one tool's output feeds the next, with inputs carried in the link): spectrum → CT → MTF → NPS → ROC · CT → iterative · Bloch → T1/T2 mapping → contrast optimiser · generators → shielding · reader study → ROC.

**Platform:** a hub with five categories, instant search across all tools (`/`), shareable URLs that encode every input (validated on load), CSV / JSON / PNG export, two to four presets per tool, a methods page, light and lightbox-dark themes.

## Screenshots

| | |
|---|---|
| ![Iterative reconstruction beating FBP at low dose](docs/iterative.png) | ![Ultrasound field with a grating lobe](docs/beamform.png) |
| ![Spins on the Bloch sphere during a spin echo](docs/bloch.png) | ![k-space undersampling and fold-over](docs/kspace.png) |

## Architecture

```mermaid
flowchart LR
  subgraph Browser
    UI["UI (ES modules)\nhub · tool pages · search · export"]
    W["Web Worker\nGo engine → WebAssembly"]
    T3["three.js\ngantry · Bloch sphere"]
    UI <-->|postMessage JSON| W
    UI --> T3
  end
  subgraph Pages["GitHub Pages (static, always on)"]
    S["index.html · css · js · voxelry.wasm\nself-hosted fonts and three.js"]
  end
  subgraph Render["Render (free web service, Singapore)"]
    A["Go API\n/v1/tools/*/run · /v1/studies · /healthz"]
    E["same engine, native"]
    A --> E
  end
  S -->|static files| UI
  UI -->|"CORS: reihooneh.github.io only"| A
```

```
engine/
  core/      tool contract: bounded schema, Result (stats, charts, images, steps), validation
  num/       FFT (1D/2D), Levenberg–Marquardt, Nelder–Mead, roots, special functions
  physics/   NIST μ/ρ tables, air μen, MR relaxation, nuclides, TG-108 Archer fits
  phantom/   analytic ellipse phantoms with exact line integrals
  ct/        sinograms, FBP, matched projector, SIRT / OS-SART / TV
  mri/       Bloch isochromats and signal equations
  study/     reader-study case generation
  tools/     the fifteen tools (one file each) and their tests
cmd/wasm     browser entry (syscall/js)        cmd/api   HTTP server entry
api/         handlers, CORS, rate limits, studies, OpenAPI generator
web/         HTML, Swiss-style CSS, ES modules, worker, three.js scenes
tests/e2e    Playwright audits at 390 / 820 / 1440 px
```

The same Go packages compile to WebAssembly for the browser and to a native binary for Render, so the browser and the API cannot disagree. The schema (bounds, options, defaults) is written once in Go and drives the form, URL validation, the API's validation and the generated OpenAPI document.

## The Render backend

Most tools run in the browser: they are fast, private and work when the server is asleep. The API exists where a server adds something real:

- **Live reader studies:** shared state across devices, cases rendered on the server, and a truth table the readers' browsers never see. Rooms live in memory for 12 hours (the free instance has no persistent disk and sleeps when idle), so organisers can export a room and re-import it to rebuild the same cases and ratings exactly.
- **A documented REST API** for scripts and notebooks: `POST /v1/tools/{id}/run` with the same validation as the site, higher limits for the iterative solver within a 20-second time budget, and an [OpenAPI 3.1 spec](https://voxelry-api.onrender.com/v1/openapi.json) generated from the registry.
- Hardened as a real service: strict JSON decoding with size limits, per-client rate limits (keyed on the proxy-appended address), a concurrency cap that sheds load with 503s, CORS locked to `https://reihooneh.github.io`, organiser keys as bearer tokens compared in constant time, structured JSON logs with hashed client tags, `/healthz`, graceful shutdown. Free plan only; no database, no secrets.

```bash
curl -s https://voxelry-api.onrender.com/v1/tools/roc/run \
  -H 'Content-Type: application/json' \
  -d '{"inputs":{"counts":"33,6,6,11,2 / 3,2,2,11,33"}}' | jq .result.headline
```

## Design

**Design: Swiss Design (International Typographic Style)** — a strict 12-column grid, flush-left ragged-right type, one grotesque (Inter Tight) in many weights with Geist Mono for numbers, heavy black rules instead of boxes or shadows, oversized red index numerals, and a black/white/signal-red palette. Dark mode is a radiologist's lightbox: film black with the same red. The 3D gantry and the Bloch sphere use the same flat palette. Motion respects `prefers-reduced-motion`. No images from third parties: everything is drawn with SVG, canvas or three.js.

## Stack

Go 1.24 (standard library only) → WebAssembly (`GOOS=js`) and native · vanilla ES modules · three.js 0.170 (self-hosted) · fonts self-hosted from @fontsource · Node test runner · Playwright 1.63 · GitHub Actions → GitHub Pages · Render (free web service, `render.yaml` blueprint).

## Run it

```bash
npm ci
npm run build          # Go → dist/voxelry.wasm, copies the site, three.js and fonts
npm run serve          # http://127.0.0.1:4173
go run ./cmd/api       # API on :8080 (ALLOWED_ORIGINS=http://127.0.0.1:4173 for local use)
```

## Tests

```bash
go test -race ./...    # 66 Go tests: every tool against closed forms, published data or brute force; API and security cases
npm run test:unit      # URL sanitising, chart ticks, CSV safety
npm run test:e2e       # Playwright at 390, 820 and 1440 px: hub, methods, study and all 15 tools
```

Examples of what the tests pin down: the analytic sinogram equals a numerical line integral; FBP recovers water at 0 HU; quadrupling dose halves noise; the projector pair is an exact adjoint; SIRT+TV beats FBP at low dose; a 60 keV line's HVL equals ln 2/μ; the spin echo equals e^(−TE/T2); a spoiled train converges to the Ernst formula; R = 2 undersampling obeys the fold-over identity; the Tc-99m peak is at 22.9 h; Hanley & McNeil's CT data give AUC 0.893 and SE 0.032; the NPS integrates to the pixel variance. The Playwright suite fails on overlapping text or controls, sideways scrolling, SVG text outside its chart, console errors, any request outside the site and its API, and a missing or weak CSP.

## Security

A strict Content Security Policy (no inline code, `connect-src` limited to the site and the API), every input bounded twice (in the page and in the engine), no `eval` or HTML injection sinks, and a hardened API. See [SECURITY.md](SECURITY.md) for the threat model and how to report a problem.

## Roadmap

- Fan-beam and helical CT geometry, with beam hardening from the spectrum tool.
- A compressed-sensing solver for the k-space explorer (the zero-filled artefacts become the input).
- Multi-reader multi-case (Obuchowski–Rockette) analysis for reader studies.
- Pulsed (broadband) ultrasound fields and a B-mode point-spread function.

## Licence

MIT © 2026 Reihaneh Rahmati. three.js is MIT; Inter Tight and Geist Mono are under the SIL Open Font License. Reference data from NIST, AAPM TG-108, Stanisz et al. and NNDC, as cited in each tool. Voxelry is a teaching and research tool, not a medical device: do not use it for clinical decisions or real shielding design.
