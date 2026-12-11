# Security

Voxelry is a static site (GitHub Pages) plus a small API (Render, free plan). It stores no accounts, cookies or personal data; the only server-side state is short-lived reader-study rooms.

## Threat model

### Front end (GitHub Pages)

| Threat | Mitigation |
|---|---|
| Script injection via shared links (`#/t/roc?counts=<script>…`) | Hash values are length-limited and allow-listed by key (`url.js`), then validated against the tool schema in the page and again in the engine. All text is inserted with `textContent`; there are no `innerHTML`, `eval` or `new Function` sinks. |
| Injected or third-party script | Strict CSP via meta tag: `script-src 'self' 'wasm-unsafe-eval'`, `style-src 'self'`, no `unsafe-inline`, `object-src 'none'`, `base-uri 'none'`, `form-action 'none'`. Fonts and three.js are self-hosted and pinned by `package-lock.json`. |
| Data exfiltration | `connect-src 'self' https://voxelry-api.onrender.com`; Playwright fails the build on any other request. No analytics or trackers. |
| Denial of service in the browser (huge inputs) | Each parameter has a `browserMax` enforced by the same validator; the engine runs in a Web Worker so the page stays responsive. |
| Spreadsheet formula injection in CSV exports | Cells starting with `=`, `+`, `-`, `@` (non-numeric) are prefixed with `'` and quoted. |
| Leaking the organiser key | The key lives only in the URL fragment (never sent to servers or in `Referer`) and travels to the API as an `Authorization` header, never in a query string. `referrer` is `no-referrer`. |

### API (Render)

| Threat | Mitigation |
|---|---|
| Malformed or oversized bodies | `MaxBytesReader` (16 kB runs, 4 kB ratings, 64 kB imports), strict JSON (`DisallowUnknownFields`, single object), `Content-Type` check, header and read timeouts, 8 kB header limit. |
| Invalid values (NaN, ±Inf, huge numbers, wrong types, unknown keys) | Every input is validated against the registry schema (finite, within bounds, integer where required, option allow-lists, text length and regex). Covered by a test that throws hostile values at every parameter of every tool. |
| CPU exhaustion | Server maxima are bounded so the largest valid input of every tool is timed in tests; iterative runs stop at a 20 s budget; a two-slot semaphore returns `503` with `Retry-After` when busy; heavy calls (iterative runs, study creation and import) have their own stricter limit. |
| Request flooding | Per-client fixed-window rate limit (60/min; 6/min for heavy calls) keyed on the last `X-Forwarded-For` entry (the one Render's proxy appends), so forged leading entries do not reset limits. The limiter table is bounded. |
| Memory exhaustion via studies | At most 150 rooms (oldest evicted), 120 readers per room, 40 cases per room, 12-hour TTL. |
| Reading another organiser's results | 128-bit random keys from `crypto/rand`, compared in constant time; results and exports require the key; room ids are validated by regex before lookup. |
| Readers learning the truth table | Public study views omit truth and seed; truth is only in organiser results and exports. |
| Cross-origin abuse from other sites | CORS allows only `https://reihooneh.github.io` (configurable by `ALLOWED_ORIGINS`); other origins get `403`. |
| Information leakage | Errors are generic for internal failures (validation messages only describe the input); panics are recovered; logs record method, path, status, duration and a hashed client tag, not IPs, bodies or keys. |
| Secrets in the repository | None are needed. Any future secret goes in Render environment variables, never in git. |

### Known limits

- Rooms are in memory: a restart or idle sleep loses them unless the organiser exported the room (the UI and docs say so).
- A determined attacker with many IP addresses could fill the room table and evict legitimate rooms; exports are the recovery path.
- GitHub Pages cannot send HTTP security headers, so `frame-ancestors` cannot be enforced for the static site (meta CSP does not support it).
- Voxelry is a teaching tool. Its shielding and dosimetry numbers must not be used for real installations.

## Security review (before publishing)

The review threw these at every tool and endpoint and fixed what they found:

- `NaN`, `Inf`, `1e309`, `0x10`, empty strings, 40-digit numbers, `<script>`, shell metacharacters and unknown keys on every parameter (all rejected with `400`).
- The largest valid input of every tool, timed (two server maxima were lowered and the iterative solver was given a hard minimum of one iteration before its budget applies).
- Bodies over the limit (`413`), concatenated JSON objects, wrong types, extra fields, wrong content type (`415`), unknown routes and methods.
- Study names with HTML, wrong rating counts, out-of-range ratings, path-traversal-shaped ids, wrong and query-string keys, imports with mismatched sizes.
- Forged `X-Forwarded-For` chains (the limiter now uses the proxy-appended address).
- Shared links with hostile and oversized values (ignored, with a note to the user).

## Reporting a problem

Please email **reihaneh26686@gmail.com** with "Voxelry security" in the subject, a description and steps to reproduce. I aim to reply within a week. Please do not open a public issue for an undisclosed vulnerability, and do not run load tests against the free API.
