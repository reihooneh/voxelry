# How Voxelry works

This is the guided tour: how the pieces fit, what each tool computes and why, how the backend earns its place, and the trade-offs behind the design.

## 1. Architecture in one paragraph

All the science lives in one Go module (`engine/`). It has no dependencies beyond the standard library. `cmd/wasm` compiles it to WebAssembly, which the site runs inside a Web Worker; `cmd/api` compiles the same packages into a native HTTP server on Render. Every tool is a `core.Tool`: a bounded parameter schema, presets, method notes, references, limits and a pure `Run(Values) (*Result, error)`. The browser asks the worker for the registry (`meta()`), builds every page, form, search entry and methods section from it, and calls `run(id, inputs)`. A `Result` is self-describing (headline, stats, charts as series, images as 8-bit maps, tables, worked steps, warnings and "next tool" links), so the UI has no tool-specific code apart from two optional 3D views.

```
Browser ──► Worker ──► Go/WASM engine            (all 15 tools, always available)
   │
   └──► Render API ──► same engine, native        (reader studies, scripted runs)
```

## 2. File tour

| Path | What it is |
|---|---|
| `engine/core/core.go` | The contract: `Param` (number/int/select/text with min, max, browser max), `Tool`, `Result`, the validator (`Validate`) and the registry. One place defines every bound. |
| `engine/num/num.go` | Radix-2 FFT (1D/2D), Levenberg–Marquardt with covariance, Nelder–Mead, numerical Hessian, bisection, golden-section search, normal CDF/quantile, Gaussian elimination, a seeded PCG random source with Poisson sampling. |
| `engine/physics/physics.go` | NIST mass attenuation tables (with K-edges), air μen/ρ, MR relaxation times at 1.5 T and 3 T, nuclide half-lives and dose-rate constants, TG-108 Archer fits. |
| `engine/phantom/phantom.go` | Ellipse phantoms in Hounsfield units with exact line integrals. |
| `engine/ct/ct.go` | Parallel-beam geometry, exact sinograms with Poisson noise, ramp filters, back-projection, the matched projector and SIRT / OS-SART / TV. |
| `engine/mri/mri.go` | Isochromat ensembles, RF rotations, exact free precession and relaxation, signal equations. |
| `engine/study/study.go` | Deterministic reader-study cases (lesion present in exactly half). |
| `engine/tools/*.go` | One file per tool, plus tests grouped by area (`tools_test.go` holds the suite-wide completeness and hostile-input tests). |
| `api/server.go` | Middleware (recovery, logging, security headers, CORS, rate limit), tool routes, run budget, load shedding. |
| `api/studies.go` | Reader-study rooms: create, view, rate, results, export, import. |
| `api/openapi.go` | Builds the OpenAPI 3.1 document from the registry. |
| `web/js/app.js` | Router, hub, schema-driven tool pages, methods page, search. |
| `web/js/worker.js`, `engine.js` | The worker that hosts the WASM engine and its promise wrapper. |
| `web/js/url.js` | Hash routes and shareable links; sanitises every decoded value against the schema. |
| `web/js/charts.js`, `images.js`, `export.js` | SVG charts with collision-free labels, colour-mapped canvases, CSV/JSON/PNG export. |
| `web/js/gantry.js`, `bloch3d.js` | three.js scenes. |
| `web/js/study.js`, `api.js` | Reader-study UI and the API client with the waking-server state. |
| `tests/e2e/*.spec.js` | Playwright audits and feature flows. |

## 3. The tools, simply

### 01 X-ray beam & half-value layer
An X-ray tube makes a spread of photon energies. Kramers' law gives the shape: photon number per keV ∝ (kVp − E)/E. Filters and tissue remove low energies more than high ones (μ falls steeply with energy), so the beam "hardens". The half-value layer is the aluminium thickness that halves the air kerma; we find it by bisection on the kerma integral Σ N·E·(μen/ρ)air. *Test:* for a monoenergetic 60 keV line, HVL must equal ln 2/μ_Al(60) exactly. *Read:* Bushberg, *Essential Physics of Medical Imaging*, ch. 6; NIST XCOM tables.

### 02 CT scanner & filtered back-projection
A CT projection is a line integral of μ. For ellipses it has a closed form (the chord length), so our sinograms are exact, with no pixel grid involved (avoiding the "inverse crime"). Back-projecting raw projections blurs every point as 1/r; filtering each projection with a ramp |f| undoes that. We use Kak & Slaney's spatial-domain band-limited ramp (no DC error) times a window (Shepp–Logan, cosine, Hann). Noise comes from Poisson photon counts. *Tests:* analytic projections equal numerical integrals; water reconstructs at 0 HU; 4× dose → ½ noise. *Read:* Kak & Slaney ch. 3.

### 03 Iterative reconstruction
Write the scan as A·x = p. SIRT repeatedly forward-projects the current image, compares with the data and back-projects the normalised difference: x ← x + λ·C·Aᵀ·R·(p − A·x). The projector and back-projector are exact adjoints (tested by ⟨Ax, y⟩ = ⟨x, Aᵀy⟩), which is what makes SIRT converge. Total-variation steps, sized by how far the data step moved the image (ASD-POCS), suppress noise and streaks while keeping edges. With few views and low dose this beats FBP by more than 2× in soft-tissue error. *Read:* Sidky & Pan 2008.

### 04 Dual-energy material decomposition
Two beams see each material differently, so two measurements per pixel can be solved for two basis materials (water and iodine): a 2×2 linear system. The catch is noise amplification: the closer the two beams' effective energies, the worse the conditioning. The tool computes the effective coefficients from the spectra (energy-integrating weights after 20 cm of water) and propagates noise through M⁻¹. *Read:* Alvarez & Macovski 1976.

### 05 Bloch simulator
Each isochromat is a vector. A hard RF pulse is a rotation; between pulses the exact solution is a rotation about z (off-resonance) plus exponential relaxation. A Lorentzian spread of off-resonance makes the ensemble decay as T2*; a 180° pulse mirrors phases, so the spread refocuses and only true T2 decay remains at the echo. *Tests:* echo = e^(−TE/T2); inversion recovery = 1 − 2e^(−TI/T1); a spoiled train converges to the Ernst formula. *Read:* Hahn 1950; Hargreaves' Bloch notes.

### 06 MR contrast optimiser
Image contrast comes from the signal equations (spin echo, inversion recovery, spoiled GRE). The tool maximises |S_A − S_B|/√TR (contrast per square root of time) on a grid, then refines with golden-section search; for IR it gives each tissue's null point TI = T1·ln(2/(1 + e^(−TR/T1))). *Test:* the optimum matches a brute-force fine grid. *Read:* Stanisz et al. 2005 for T1/T2.

### 07 k-space explorer
MRI measures the image's 2D Fourier transform, one phase-encoding line per TR. Keep fewer lines and the scan is faster, but: every R-th line → the image wraps with period N/R (fold-over); only the centre → Gibbs ringing (≈9% overshoot); one side only (partial Fourier) → blur when zero-filled; random lines → noise-like artefacts that compressed sensing can remove. *Test:* the R = 2 fold-over identity holds to 10⁻⁹. *Read:* Lustig, Donoho & Pauly 2007.

### 08 T1/T2 mapping fit
Fit S = |a + b·e^(−TI/T1)| or S₀·e^(−TE/T2) by Levenberg–Marquardt. The standard error comes from the Jacobian, σ̂²(JᵀJ)⁻¹. Monte Carlo refits check whether 95% intervals really cover the truth 95% of the time, and expose the Rician noise floor that biases T2 upwards at low SNR. *Read:* Gudbjartsson & Patz 1995.

### 09 Ultrasound beamforming & resolution
Delay each element so its wave reaches the focus in phase, then sum the spherical waves. The lateral −6 dB width at the focus is ≈ 1.206·λ·F# for an unapodised aperture (the tool checks this within 5%). If the pitch exceeds λ/2, steering creates grating lobes at sin θ = sin θ_s ± λ/p. *Read:* Szabo, *Diagnostic Ultrasound Imaging*, ch. 6–7.

### 10 Doppler velocity & aliasing
The Doppler shift is f_d = 2·v·f₀·cos θ/c. Pulsed Doppler samples once per pulse (at the PRF), so it can only represent ±PRF/2: faster flow wraps around. Kasai's estimator takes the phase of the lag-one autocorrelation of the slow-time signal; the spectrogram (short-time FFT) shows the wrapped energy. Angle errors grow with tan θ. *Read:* Kasai et al. 1985.

### 11 Radionuclide generators & decay
A generator holds a long-lived parent (Mo-99) that feeds a short-lived daughter (Tc-99m). The Bateman equation gives the daughter's activity; it peaks at t_max = ln(λ_d/λ_p)/(λ_d − λ_p) ≈ 22.9 h for Tc-99m, and each elution restarts the build-up. *Test:* the closed form matches RK4 integration to 10⁻⁸. *Read:* Cherry, Sorenson & Phelps ch. 4–5.

### 12 PET room shielding
Following AAPM TG-108: dose at 1 m per patient = Γ·(body absorption)·A·t·R_t, with R_t averaging the decay during uptake; scale by workload, distance², occupancy and the design goal to get the transmission needed. Archer's broad-beam fit B(x) has a closed-form inverse, so the thickness is exact rather than searched. *Read:* Madsen et al., TG-108 (2006).

### 13 Sharpness: MTF from an edge
Pixels near a circular edge sit at many sub-pixel distances from it; binning them gives a 4× oversampled edge-spread function. Its derivative is the line-spread function, and its Fourier magnitude is the MTF. *Test:* a Gaussian blur's measured MTF50 matches the exact √(ln2/2)/(πσ) within 3%; a Hann-filtered CT is softer than Ram-Lak. *Read:* Richard et al. 2012.

### 14 Noise texture: NPS
Subtract two scans and divide by √2 to keep only noise; average the periodograms of many ROIs. Parseval's theorem says the NPS integrates to the pixel variance, which the tool checks. CT's ramp filter gives a band-pass NPS: the Hann filter shifts it to lower frequencies (blotchier noise) at the same dose. *Read:* Boedeker et al. 2007.

### 15 Reader study: ROC analysis
The trapezoidal AUC equals the Mann–Whitney statistic; Hanley–McNeil and DeLong give its standard error. The binormal model (Dorfman–Alf) fits latent normal distributions with ordered thresholds by maximum likelihood (Nelder–Mead on a re-parameterisation that keeps thresholds ordered); Az = Φ(a/√(1 + b²)). *Test:* Hanley & McNeil's 1982 CT data reproduce AUC 0.893 and SE 0.032. *Read:* Metz 1978.

## 4. The backend and its API

**Why a server at all?** All fifteen tools work entirely in the browser, which is faster, private, and immune to the free instance sleeping. The server is used where it adds something a static site cannot:

1. **Reader studies need shared, secret state.** Readers on different devices must see the same cases while the truth table stays hidden; the organiser needs everyone's ratings pooled. The server renders the cases (CT reconstructions with or without a faint lesion), stores ratings and runs the ROC tool on the pooled counts.
2. **Scripting.** Researchers and students can call any tool from Python or a notebook with the same validation as the site and an OpenAPI spec generated from the registry.

**Endpoints**

| Method & path | Purpose |
|---|---|
| `GET /healthz` | Liveness, version, tool count |
| `GET /v1/tools`, `GET /v1/tools/{id}` | Registry and schemas |
| `POST /v1/tools/{id}/run` | Run a tool: `{"inputs": {...}}` |
| `GET /v1/openapi.json` | OpenAPI 3.1 |
| `POST /v1/studies` | Create a study (returns id and organiser key) |
| `GET /v1/studies/{id}` | Cases (images only) and settings, no truth |
| `POST /v1/studies/{id}/ratings` | Submit a reader's 1–5 ratings; returns their AUC |
| `GET /v1/studies/{id}/results` | Organiser only (`Authorization: Bearer <key>`): per-reader and pooled ROC, truth |
| `GET /v1/studies/{id}/export`, `POST /v1/studies/import` | Save and rebuild a room |

**Storage that tolerates restarts.** Render's free instance has no persistent disk and sleeps after about 15 idle minutes, and free Postgres is deleted after 30 days, so rooms live in memory (12-hour TTL, capped and evicted oldest-first). Because cases are generated deterministically from the settings and a seed, an export (settings, seed, ratings) rebuilds an identical room on any instance. The docs and the UI say so plainly.

**Service hygiene.** JSON bodies are size-limited and decoded strictly (unknown fields rejected); inputs are re-validated by the engine; per-client limits use the proxy-appended `X-Forwarded-For` entry (the leftmost ones are client-forgeable); a two-slot semaphore sheds excess load with `503` and `Retry-After`; iterative runs stop at a 20-second budget and say so; CORS allows only `https://reihooneh.github.io`; responses carry `nosniff`, a `default-src 'none'` CSP and `no-store`; logs are JSON with a hashed client tag rather than an IP; the server shuts down gracefully. The browser shows "waking the server" while `/healthz` comes up, and nothing else on the site depends on the API.

## 5. Trade-offs

- **Browser vs server.** Running the engine in WebAssembly keeps data on the user's machine and makes the site work offline from the API. The cost is a 4.5 MB WASM file (about 1.3 MB compressed) and single-threaded speed. Heavy inputs therefore have a lower `browserMax` than the API's maximum, and both are enforced by the same validator.
- **The free server is slow.** Render's free tier gives a fraction of a CPU, so the API's heaviest inputs are bounded (and the iterative solver has a time budget) to stay well inside request timeouts. That is why the server's job is shared state and scripting, not raw speed.
- **Exact phantoms.** Analytic projections avoid the "inverse crime" (testing a reconstruction on data made by its own discretisation), at the cost of supporting only ellipses.
- **Image-domain dual-energy** is simpler and teaches the conditioning problem clearly, but real scanners decompose in the projection domain to handle beam hardening.
- **CW ultrasound fields** show the geometry of focusing and grating lobes cleanly; a broadband pulse model would be more realistic but slower and harder to read.
- **8-bit images** keep results small enough to pass through `postMessage` and HTTP cheaply; the statistics are computed on full-precision data before quantisation.

## 6. Interview questions

**Q: Why compile the same Go engine to WebAssembly and to a native server instead of writing a JavaScript front end and a Go back end?**
A: One implementation means one set of tests and no drift between what the site shows and what the API returns. The schema lives in Go too, so validation, the form and the OpenAPI spec cannot disagree. The cost is WASM size and single-threaded execution, which I handled with browser-specific limits.

**Q: How do you know your iterative reconstruction is correct?**
A: Three layers. The projector/back-projector pair passes an adjoint test (⟨Ax, y⟩ = ⟨x, Aᵀy⟩ to 10⁻¹⁰), which is the property SIRT's convergence depends on. SIRT's data residual is tested to be non-increasing. And on a low-dose, 30-view scan it must beat FBP's soft-tissue error by at least 20%. The data come from analytic projections, not from the same discrete model, so the comparison is fair.

**Q: What stops someone abusing the free API?**
A: Strict decoding with size limits, engine-side bounds on every input (including the largest valid case, which a test times), per-client rate limits keyed on the address Render's proxy appends, a concurrency cap that sheds load, a run-time budget, and a capped in-memory store. Keys for organiser views travel in an `Authorization` header and are compared in constant time.

**Q: The reader-study rooms are in memory. Isn't that a bug?**
A: It's a deliberate fit to the free plan: no persistent disk, sleeping instances, and a database that would be deleted after 30 days. Rooms are meant for a live session; generation is deterministic from a seed, so an export rebuilds the identical room after a restart. If this needed durability I would add a small paid Postgres or object storage and keep the same export format.

**Q: Your layout tests check for overlapping text. How?**
A: Playwright walks every visible text node, takes the browser's exact glyph-run rectangles with `Range.getClientRects()`, adds every control's box, and fails if any two unrelated boxes intersect by more than a few pixels. It also checks that SVG text stays inside its chart, that the page never scrolls sideways, that the console is clean, that no request leaves the site or its API, and that the CSP is present and strict, at 390, 820 and 1440 px.

## 7. Extension ideas

1. **Fan-beam and helical CT.** Add fan-beam geometry with weighted FBP (or rebinning), then feed the spectrum tool's polyenergetic beam through it to show cupping and beam-hardening correction.
2. **Compressed-sensing MRI.** Add an iterative soft-thresholding solver (wavelet sparsity) to the k-space explorer, so the random-undersampling artefacts are visibly removed and the error vs acceleration curve can be plotted.
3. **MRMC reader studies.** Extend studies to several modalities (e.g. Ram-Lak vs Hann vs iterative) and analyse them with the Obuchowski–Rockette method, giving a confidence interval for the AUC difference between reconstructions.
