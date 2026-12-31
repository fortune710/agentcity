# Phase 2 Implementation Plan — Logging Foundation & Full WebGL 2.0 Miniature Metropolis Renderer

- **Milestone:** Phase 2: WebGL 2.0 Miniature Metropolis (+ Logging Foundation)
- **Issues:** `NEW-2.00` (repo rules, linting & CodeRabbit — delivered early against `main`), `NEW-2.0a`–`NEW-2.0b` (logging foundation), `DEF-280` through `DEF-284` (8 tasks total)
- **Target Release Tag:** `v0.2.0` (via GoReleaser)
- **Core References:** `/AgentCity/AgentCity-Plan.md` (§10, §13–§14) and `/AgentCity/AgentCity-Design-Integration-Plan.md` (§4.8)
- **Shared Workflow:** [`README.md`](./README.md) (TDD Red → Green → Refactor, stacked PRs via `git` + `gh`, CodeRabbit review, Zap/PostHog observability, CI & branch protection)

---

## Phase 2 Overview

### Goal
1. **Establish repo coding rules, strict linting, and CodeRabbit auto-review (`NEW-2.00` — delivered early as its own PR against `main`):** Add root `AGENTS.md` + `CLAUDE.md` git symlink, update `.coderabbit.yaml` to auto-review PRs targeting any branch (`base_branches: [".*"]`, `drafts: false`), and enforce strict frontend ESLint/TS/Prettier and Go `golangci-lint` rules in CI.
2. **Retrofit structured observability (`NEW-2.0a`–`NEW-2.0b`):** Introduce `internal/logging` using Uber's Zap (`go.uber.org/zap`), retrofit all Phase 1 packages (scanner, watcher, layout, local server, test ingestion, CLI commands), add opt-in OTLP/HTTP log shipping to PostHog Logs (`/i/v1/logs`), add install-time (`install.sh`) and first-run (`agentcity`) telemetry consent prompts + `agentcity telemetry on/off/status`, and enforce structured logging via `golangci-lint` (`forbidigo`).
3. **Ship first-class WebGL 2.0 (`DEF-280`–`DEF-284`):** Deliver a full WebGL 2.0 Miniature Metropolis render path on `agentcity up` so browsers without WebGPU render the exact same scene with documented equivalents or graceful approximations (**zero silent drops**) and **≥ 45 FPS** on 5,000 buildings on integrated GPUs.

### Phase 2 Observability
- **Components instrumented & enforced in Phase 2:**
  - `AGENTS.md` / `CLAUDE.md` symlink, `.golangci.yml` (`forbidigo`), `web/eslint.config.js` (`no-console` via logger wrapper), and `.coderabbit.yaml` (`NEW-2.00`)
  - `internal/logging` (Zap core, context propagation, redaction, rotating file sink, OTLP PostHog exporter)
  - Retrofitted Phase 1 packages: `internal/scanner`, `internal/watcher`, `internal/layout`, `internal/tests`, `internal/localserver`, `cmd/agentcity`
  - Telemetry consent & installer: `install.sh`, `cmd/agentcity/telemetry.go`
  - WebGL 2.0 renderer & fallback telemetry relay (`POST /api/client-logs` on local server → Zap → OTLP when CLI telemetry is opted in): `web/src/scene/renderer/detect.ts`, `web/src/scene/webgl2/*`
- **Events & high-cardinality fields added:**
  - CLI/engine retrofit: `cli.command_started`, `cli.command_completed`, `scanner.completed`, `layout.built`, `layout.replanned`, `watcher.event_processed`, `watcher.move_paired`, `tests.report_ingested`, `localserver.started`, `localserver.ws_connected` — carrying `request_id`, `trace_id`, `span_id`, `session_id`, `user_id` (pseudonymous install UUID), `city_id`, `building_id`, `cli_version`, `os`, `os_version`, `arch`, `go_version`, `duration_ms`.
  - Telemetry consent: `telemetry.consent_prompted`, `telemetry.consent_updated` (`enabled`, `source`: `installer` | `first_run` | `cli_command` | `env`).
  - WebGL 2.0 renderer: `renderer.selected`, `renderer.fallback_triggered`, `renderer.effects_initialized`, `renderer.quality_stepped_down`, `renderer.benchmark_sampled` — carrying `renderer` (`webgpu` | `webgl2`), `browser`, `session_id`, `city_id`, `fps_avg`, `draw_calls`, `duration_ms`.
- **Phase 2 PostHog Logs acceptance criterion:** Run `agentcity telemetry on && agentcity up` on the demo city fixture (with WebGPU disabled / `?renderer=webgl2`), trigger a scan + edit + WebGL 2.0 render, and verify end-to-end that the structured JSON records appear in PostHog Logs (`https://us.posthog.com/logs` or `https://eu.posthog.com/logs`) filtered by `service.name = agentcity-cli`, `renderer = webgl2`, `os`, `arch`, and `cli_version` (verified in CI against `POSTHOG_TEST_PROJECT_TOKEN` if configured, or via a documented pre-release manual check before tagging `v0.2.0`).

### Issue Map & Dependencies

| Issue | Title | Blocked By | Blocks |
| :--- | :--- | :--- | :--- |
| `NEW-2.00` | `AGENTS.md` coding rules, `CLAUDE.md` symlink, `.coderabbit.yaml`, and strict Go/Frontend linting *(delivered early as standalone PR against `main`)* | Phase 1 (`v0.1.0`) | `NEW-2.0a`, `NEW-2.0b`, `DEF-280`–`DEF-284`, all Phase 3–6 PRs |
| `NEW-2.0a` | Build `internal/logging` with Zap, OTLP PostHog shipping, and Phase 1 retrofit | `NEW-2.00` | `NEW-2.0b`, `DEF-280`–`DEF-284`, all Phase 3–6 logging |
| `NEW-2.0b` | Add install-time & first-run CLI telemetry consent and `agentcity telemetry` commands | `NEW-2.0a` | `DEF-280`–`DEF-284`, Phase 5 CLI analytics |
| `DEF-280` | Build full WebGL 2.0 render path | `DEF-278` (Phase 1), `NEW-2.0a` | `DEF-281`, `DEF-282`, `DEF-283`, `DEF-284` |
| `DEF-281` | Add WebGPU detection and WebGL 2.0 fallback | `DEF-278`, `DEF-280` | `DEF-284` |
| `DEF-282` | Implement WebGL 2.0 visual effects | `DEF-278`, `DEF-280` | `DEF-284` |
| `DEF-283` | Tune WebGL 2.0 performance for integrated GPUs | `DEF-278`, `DEF-280` | — |
| `DEF-284` | Verify demo city renders with WebGPU disabled | `DEF-278`, `DEF-280`, `DEF-281`, `DEF-282` | — |

### WebGPU → WebGL 2.0 Effect Parity Contract (from Design Plan §4.8)

| Effect | WebGPU Path (Phase 1) | WebGL 2.0 Equivalent / Approximation (Phase 2) |
| :--- | :--- | :--- |
| **Building kit & procedural facades** | `InstancedMesh` + WGSL/TSL node facade shader | Identical `InstancedMesh` + GLSL 300 es shader parity |
| **Tilt-shift depth of field** | Node-based bokeh DOF pass | 2-pass separable blur + vertical depth-band tilt-shift approximation |
| **Ambient occlusion** | Screen-space GTAO/SSAO | Grounded contact-shadow decals + procedural corner/crevice darkening in facade shader (optional half-res SSAO when FPS allows) |
| **Sun shadows** | Soft VSM/PCF shadows | `PCFSoftShadowMap` with adaptive shadow-map resolution step-down if FPS < 40 |
| **Fire, smoke, extinguish & weather** | High-count GPU particle nodes | Instanced billboard flame/smoke/steam + rain/snow streak pools with capped particle counts |
| **Ambient traffic updates** | Optional WebGPU compute shader | Typed-array CPU lane updater writing directly to `InstancedMesh` buffers |

### Expected Phase 2 PR Stack (`git` + `gh`, reviewed by CodeRabbit)

```text
main (post-v0.1.0)
 ├── new-2-00-agents-rules-lint-coderabbit [NEW-2.00] (delivered early as its own PR against main; merge first)
 └── (after NEW-2.00 merges)
      new-2-0a-logging-foundation [NEW-2.0a]
       └── new-2-0b-telemetry-consent [NEW-2.0b]
             └── def-280-webgl2-render-path [DEF-280]
                   ├── def-281-webgpu-detect-fallback [DEF-281]
                   ├── def-282-webgl2-visual-effects [DEF-282]
                   └── def-283-webgl2-igpu-perf [DEF-283]
                         └── (after DEF-281 + DEF-282 merge)
                              def-284-verify-webgpu-disabled [DEF-284]
```

---

## Task-by-Task Implementation Plans

### NEW-2.00: `AGENTS.md` coding rules, `CLAUDE.md` symlink, `.coderabbit.yaml`, and strict Go/Frontend linting

- **Delivery note:** Delivered early as its own standalone PR directly against `main` (`new-2-00-agents-rules-lint-coderabbit`, `gh pr create --base main`) so every subsequent Phase 2–6 PR immediately inherits the coding rules, strict linters, and universal CodeRabbit auto-review.
- **Dependencies:** Phase 1 (`v0.1.0`).
- **Position in PR Stack:** Early standalone root PR against `main` (`new-2-00-agents-rules-lint-coderabbit`). Merge before `NEW-2.0a`.
- **Files & Packages Touched:**
  - `AGENTS.md` (repo root coding rules: structured Uber Zap logging at every level including `debug` and `error`; canonical high-cardinality fields `request_id`, `actor`, `city_id`, `command`, `os`, `os_version`, `arch`, `cli_version`; OTLP/HTTP log shipping to PostHog `/i/v1/logs`; zero secrets or file contents in logs; TDD Red → Green → Refactor; stacked PRs via `git` + `gh`; CodeRabbit review expectations)
  - `CLAUDE.md` (git symlink pointing to `AGENTS.md` via `ln -s AGENTS.md CLAUDE.md`, verified as mode `120000` in git)
  - `.coderabbit.yaml` (CodeRabbit V2 config updated so CodeRabbit auto-reviews PRs targeting **any** branch — not just `main` or `def-*` — with `reviews.auto_review.enabled: true`, `reviews.auto_review.drafts: false`, and `reviews.auto_review.base_branches: [".*"]`, plus Go, React/TS, and test `path_instructions`)
  - `web/eslint.config.js` (or `web/eslint.config.mjs`) + `web/.prettierrc` + `web/package.json` + `web/tsconfig.json`:
    - `typescript-eslint` `strictTypeChecked` and `stylisticTypeChecked`
    - `eslint-plugin-react-hooks` v6+: `react-hooks/rules-of-hooks` (`error`), `react-hooks/exhaustive-deps` (`error`), and `react-hooks/error-boundaries` (`error` — requiring React error boundaries instead of wrapping JSX in `try`/`catch`)
    - `eslint-plugin-react`: `react/no-array-index-key` (`error`)
    - `@typescript-eslint/no-explicit-any` (`error`), `@typescript-eslint/no-floating-promises` (`error`), `@typescript-eslint/no-misused-promises` (`error`), `@typescript-eslint/no-unused-vars` (`error`), `@typescript-eslint/consistent-type-imports` (`error`), `@typescript-eslint/switch-exhaustiveness-check` (`error`)
    - `eqeqeq` (`error`), `no-console` (`error`, forcing all browser logging through a dedicated logger wrapper `web/src/lib/logger.ts`), `prefer-const` (`error`), `no-nested-ternary` (`error`)
    - `max-lines-per-function` (`warn`, max `~80`) and `complexity` (`warn`, max `~12`)
    - Prettier integration (`eslint-config-prettier` + `prettier --check`)
    - TypeScript `strict: true` and `noUncheckedIndexedAccess: true` in `web/tsconfig.json`
  - `web/src/lib/logger.ts` (minimal structured frontend logger wrapper exempt from `no-console` so UI/scene code never calls `console.*` directly)
  - `.golangci.yml` (Go `golangci-lint` config enabling `errcheck`, `govet`, `staticcheck`, `unused`, `ineffassign`, `revive`, `gosec`, `errorlint`, `bodyclose`, `misspell`, `gofumpt`, `goimports`, and `forbidigo` banning `fmt.Print*`, `log.Print*`, and `println` in non-test production Go code)
  - `.github/workflows/ci.yml` (ensure `go-lint-vet` runs `golangci-lint run` and `web-lint-typecheck-test` runs `eslint`, `prettier --check`, and `tsc --noEmit` on every PR and push to `main`)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing config & lint verification checks first:**
     - Add lint fixture/contract tests (e.g., `web/src/lib/logger.test.ts` + ESLint rule-verification test confirming `react/no-array-index-key`, `react-hooks/error-boundaries`, `no-console`, `no-explicit-any`, and `no-floating-promises` all report errors on violating snippets; Go/shell check confirming `CLAUDE.md` is a symlink to `AGENTS.md` and `.coderabbit.yaml` sets `auto_review.enabled: true`, `drafts: false`, `base_branches: [".*"]`).
     - Run `golangci-lint run`, `npm run lint`, and `tsc --noEmit` against the repo and confirm current violations/missing configs fail.
  2. **Green — Implement minimal configs, docs, and fixes to pass:**
     - Author `AGENTS.md`, create git symlink `CLAUDE.md -> AGENTS.md`, update `.coderabbit.yaml`, configure `web/eslint.config.js`, `web/.prettierrc`, `web/tsconfig.json`, `web/src/lib/logger.ts`, and `.golangci.yml`, wire both linters into `.github/workflows/ci.yml`, and fix any existing Phase 1 lint/type violations.
  3. **Refactor:**
     - Confirm zero `// eslint-disable` or `//nolint` suppressions without justification, verify `golangci-lint run` and `npm run lint && npm run typecheck` run cleanly and fast in CI.
- **Tests to Write:**
  - Frontend ESLint/logger tests: `web/src/lib/logger.test.ts` and ESLint rule-enforcement test covering `react/no-array-index-key`, `react-hooks/error-boundaries`, `no-console`, and strict TS rules.
  - Repo hygiene test/check: verifies `CLAUDE.md` symlink target is `AGENTS.md`, `.coderabbit.yaml` has `enabled: true`, `drafts: false`, `base_branches: [".*"]`, and `golangci-lint` / `eslint` / `tsc` pass.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `web-lint-typecheck-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - `AGENTS.md` and `CLAUDE.md` symlink committed at repo root; `.coderabbit.yaml` auto-reviews PRs targeting any branch (`base_branches: [".*"]`, `drafts: false`); strict frontend ESLint/Prettier/TS (`noUncheckedIndexedAccess`, `react/no-array-index-key`, `react-hooks/error-boundaries`) and Go `golangci-lint` (including `forbidigo` banning `fmt.Print*`, `log.Print*`, `println`) run and pass in CI.
  - **Logging & observability:** Establishes and enforces the repo-wide structured Zap + PostHog OTLP logging contract in `AGENTS.md`, bans raw `fmt.Print*`/`log.Print*`/`println` via `forbidigo`, and routes frontend logs through `web/src/lib/logger.ts` (`no-console`), verified by `logger.test.ts` and CI lint checks.
  - CI green, CodeRabbit comments resolved, PR squash-merged directly into `main`.

---

### NEW-2.0a: Build `internal/logging` with Zap, OTLP PostHog shipping, and Phase 1 retrofit

- **Dependencies:** Blocked by `NEW-2.00` (merged to `main`).
- **Position in PR Stack:** Stack root PR after `NEW-2.00` (`new-2-0a-logging-foundation`, `gh pr create --base main`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `go.mod` (add `go.uber.org/zap`, `gopkg.in/natefinch/lumberjack.v2`, `go.opentelemetry.io/otel/sdk/log`, `go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp`, `go.opentelemetry.io/contrib/bridges/otelzap`)
  - `internal/logging/logger.go` (Zap JSON constructor, levels, sampling via `zapcore.NewSamplerWithOptions`, platform fields `cli_version`/`os`/`os_version`/`arch`/`go_version`, local rotating file sink `~/.config/agentcity/logs/agentcity.log`)
  - `internal/logging/context.go` (`WithRequestID`, `WithTrace`, `FromContext` propagating `request_id`, `trace_id`, `span_id`, `session_id`, `city_id`)
  - `internal/logging/redact.go` (redacts `Bearer`, `phc_`, `gho_`, `ghp_`, `session_token`, and `$HOME` path prefixes; blocks any `file_content`/`source` keys)
  - `internal/logging/otlp.go` (`otlploghttp.New` targeting `us.i.posthog.com` or `eu.i.posthog.com` with `WithURLPath("/i/v1/logs")` and `Authorization: Bearer <phc_project_token>`, `BatchProcessor`, `otelzap.NewCore`, clean `Shutdown(ctx)` flush; strictly disabled unless `ShipToPostHog: true`)
  - Retrofit: `internal/scanner`, `internal/watcher`, `internal/layout`, `internal/tests`, `internal/localserver` (add `POST /api/client-logs` for frontend renderer logs + request-ID middleware), `cmd/agentcity` (`doctor.go` inspects rotating log file health & last errors)
  - `.golangci.yml` (verify `forbidigo` established in `NEW-2.00` passes cleanly across all retrofitted Phase 1 packages)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/logging/logger_test.go`: tests using `zaptest/observer` verifying canonical high-cardinality fields (`event`, `request_id`, `trace_id`, `span_id`, `session_id`, `user_id`, `city_id`, `building_id`, `cli_version`, `os`, `os_version`, `arch`, `go_version`, `duration_ms`), level filtering, and sampling under high burst.
     - `internal/logging/redact_test.go`: table-driven tests confirming tokens (`phc_...`, `gho_...`, `Bearer ...`) and `$HOME` paths are scrubbed and never reach either the rotating file or OTLP exporter.
     - `internal/logging/otlp_test.go`: spins up a local `httptest.Server` mimicking `/i/v1/logs`, verifies `Authorization: Bearer <token>` header, OTLP payload delivery on flush, `service.name = agentcity-cli`, and **zero HTTP requests** when `ShipToPostHog: false`.
     - Add `zaptest/observer` assertions in existing Phase 1 package tests (`scanner`, `watcher`, `layout`, `tests`, `localserver`) verifying structured log emission.
     - Run `go test -race ./internal/logging/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement `internal/logging` (Zap + lumberjack + `otelzap` + `otlploghttp`), retrofit Phase 1 packages to inject `*zap.Logger` / `logging.FromContext(ctx)`, add `POST /api/client-logs` on `localserver`, update `agentcity doctor` to inspect rotating log status, and enable `forbidigo` in `.golangci.yml`.
  3. **Refactor:**
     - Verify `golangci-lint run` passes with zero `fmt.Print*`/`log.Print*` violations in non-test code and zero goroutine leaks on OTLP provider shutdown.
- **Tests to Write:**
  - Go unit: `logger_test.go`, `context_test.go`, `redact_test.go`, `otlp_test.go` (using `zaptest/observer` + `httptest.Server`).
  - Retrofit assertions: `zaptest/observer` checks in `scanner`, `watcher`, `layout`, `tests`, `localserver`.
  - Coverage target: `internal/logging` ≥ 90%.
- **CI Checks Required:** `go-lint-vet` (with `forbidigo`), `go-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - `internal/logging` ships structured Zap logs to a local rotating file and (when enabled) via OTLP/HTTP (`otelzap` + `otlploghttp`) to PostHog `/i/v1/logs`; all Phase 1 packages are retrofitted; `forbidigo` passes in CI.
  - **Logging & observability:** Emits `scanner.completed`, `layout.built`, `watcher.event_processed`, `tests.report_ingested`, `localserver.started`, and `cli.command_completed` with canonical high-cardinality fields and secret/path redaction, verified via `zaptest/observer` and local OTLP collector tests.
  - Coverage ≥ 90%, CI green, CodeRabbit comments resolved, PR squash-merged.

---

### NEW-2.0b: Add install-time & first-run CLI telemetry consent and `agentcity telemetry` commands

- **Dependencies:** Blocked by `NEW-2.0a`.
- **Position in PR Stack:** Stacked on `new-2-0a-logging-foundation` (`new-2-0b-telemetry-consent`, `gh pr create --base new-2-0a-logging-foundation`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `scripts/install.sh` (curl installer interactive `Y/n` opt-in prompt with plain explanation of collected fields — never source code or file contents — saving choice to `~/.config/agentcity/config.yaml`)
  - `internal/config/telemetry.go` (`TelemetryConfig`: `Enabled bool`, `Prompted bool`, `InstallID string` (pseudonymous UUID), `Host string`; env override `AGENTCITY_TELEMETRY=on|off`, CI/non-TTY detection defaulting to `off`)
  - `cmd/agentcity/consent.go` (first-run interactive `Y/n` prompt for Homebrew / direct binary installs when `!cfg.Telemetry.Prompted && isTTY && !isCI`, running strictly **before** initializing the OTLP exporter)
  - `cmd/agentcity/telemetry.go` (`agentcity telemetry on | off | status`, global `--telemetry=on|off` flag)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/config/telemetry_test.go`: table-driven tests verifying: (a) default is `Enabled: false, Prompted: false`, (b) CI (`CI=true`) or non-TTY stdin skips prompt and stays `off`, (c) `AGENTCITY_TELEMETRY=on` or `--telemetry=on` overrides non-interactive default, (d) pseudonymous `InstallID` persists across runs.
     - `cmd/agentcity/consent_test.go`: tests with fake TTY `io.Reader`/`io.Writer` verifying `y`/`Y`/Enter saves `Enabled: true, Prompted: true`; `n`/`N` saves `Enabled: false, Prompted: true`; second run does not re-prompt; **asserts zero OTLP HTTP requests occur before consent is granted**.
     - `cmd/agentcity/telemetry_test.go`: tests `agentcity telemetry on`, `off`, and `status` updating config and logging `telemetry.consent_updated` via `zaptest/observer`.
     - Run `go test -race ./internal/config/... ./cmd/agentcity/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement `internal/config/telemetry.go`, first-run consent hook in `cmd/agentcity/root.go` (`PersistentPreRunE`), `cmd/agentcity/telemetry.go`, and the interactive prompt block in `scripts/install.sh`.
  3. **Refactor:**
     - Ensure `agentcity hook` never prompts interactively (always silent & fast exit 0); verify `scripts/install.sh` passes `shellcheck` in CI.
- **Tests to Write:**
  - Go unit & integration: `telemetry_test.go`, `consent_test.go`, `cmd/agentcity/telemetry_test.go` (including `zaptest/observer` and mock OTLP server asserting zero pre-consent shipping).
  - Shell check: `shellcheck scripts/install.sh`.
  - Coverage target: `internal/config` ≥ 90%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - `install.sh` prompts interactively, Homebrew/binary installs prompt on first interactive run before shipping anything, CI/non-TTY defaults to off, and `agentcity telemetry on/off/status` persists cleanly (also governing Phase 5 CLI analytics).
  - **Logging & observability:** Logs `telemetry.consent_prompted` and `telemetry.consent_updated` with `user_id` (pseudonymous `InstallID`), `cli_version`, `os`, `arch`, and `source` via `zaptest/observer`, and verifies zero OTLP packets ship when `Enabled: false`.
  - Coverage ≥ 90%, CI green, CodeRabbit comments resolved, PR squash-merged.

---

### DEF-280: Build full WebGL 2.0 render path

- **Dependencies:** Blocked by `DEF-278` (Phase 1), `NEW-2.0a`.
- **Position in PR Stack:** Stacked on `new-2-0b-telemetry-consent` (`def-280-webgl2-render-path`, `gh pr create --base new-2-0b-telemetry-consent`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `web/src/scene/renderer/types.ts` (`RendererBackend = "webgpu" | "webgl2"`, shared material/effect factory interface)
  - `web/src/scene/webgl2/facadeMaterial.ts` (GLSL 300 es procedural window-grid, floor-divider, spandrel, and language-tint shader matching Phase 1's TSL/WGSL facade)
  - `web/src/scene/webgl2/WebGL2Scene.tsx` (shared `InstancedMesh` building kit, district LOD, road graph, parks, water, and CPU typed-array traffic updater wired to Three.js `WebGLRenderer`)
  - `web/src/scene/webgl2/trafficUpdater.ts` (typed-array `Float32Array` lane follower writing directly into `InstancedMesh.instanceMatrix`)
  - `web/src/state/clientLogger.ts` (structured frontend logger posting batched JSON events with `renderer`, `browser`, `session_id`, `city_id`, `duration_ms` to local server `POST /api/client-logs`)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `web/src/scene/webgl2/facadeMaterial.test.ts` (Vitest): verifies GLSL 300 es uniforms, per-instance attributes, and zero undefined macros.
     - `web/src/scene/webgl2/trafficUpdater.test.ts`: tests deterministic car advancement, headway spacing, zero per-frame allocations, and direct `Float32Array` buffer writes.
     - `web/src/scene/renderer/parity.test.ts` & `web/src/state/clientLogger.test.ts`: verifies API parity and structured log payload shape (`event: "renderer.scene_initialized"`, `renderer: "webgl2"`, `browser`, `city_id`, `duration_ms`).
     - Run `vitest run` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Extract shared scene-graph geometry/buffer updaters, implement GLSL 300 es procedural facade material, `trafficUpdater.ts`, `WebGL2Scene.tsx`, and `clientLogger.ts`.
  3. **Refactor:**
     - Remove any duplicated mesh-building code between WebGPU and WebGL 2.0 paths; verify `tsc --noEmit` and `vitest run` pass.
- **Tests to Write:**
  - Frontend unit (Vitest): `facadeMaterial.test.ts`, `trafficUpdater.test.ts`, `parity.test.ts`, `clientLogger.test.ts`.
  - Coverage target: `web/src/scene/webgl2` ≥ 85%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `web-lint-typecheck-test`, `e2e-playwright`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - WebGL 2.0 path renders the complete Miniature Metropolis scene geometry from the same WS snapshot as WebGPU.
  - **Logging & observability:** Emits structured `renderer.scene_initialized` log with `renderer: "webgl2"`, `browser`, `session_id`, `city_id`, `building_count`, and `duration_ms` relayed to `internal/logging` (asserted in `clientLogger.test.ts` and `localserver` `zaptest/observer` test).
  - Coverage ≥ 85%, CI green, CodeRabbit comments resolved, PR squash-merged.

---

### DEF-281: Add WebGPU detection and WebGL 2.0 fallback

- **Dependencies:** Blocked by `DEF-278`, `DEF-280`.
- **Position in PR Stack:** Stacked on `def-280-webgl2-render-path` (`def-281-webgpu-detect-fallback`, `gh pr create --base def-280-webgl2-render-path`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `web/src/scene/renderer/detect.ts` (probes `navigator.gpu` + `requestAdapter()`, honors `?renderer=webgl2` / `?renderer=webgpu`, automatic fallback to `webgl2` on failure)
  - `web/src/scene/CityCanvas.tsx` (top-level canvas selector choosing WebGPU or WebGL 2.0 cleanly)
  - `web/src/ui/RendererBadge.tsx` (subtle HUD badge showing `WebGPU` or `WebGL2`)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `web/src/scene/renderer/detect.test.ts`: table-driven Vitest tests covering WebGPU available, WebGPU absent, `requestAdapter()` returning `null`/throwing, `?renderer=webgl2` override, and neither available, plus assertions that `renderer.selected` and `renderer.fallback_triggered` structured log events carry `renderer`, `browser`, `reason`, and `duration_ms`.
     - `web/src/ui/RendererBadge.test.tsx`: verifies `WebGPU` vs `WebGL2` badge text.
     - Run `vitest run` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement async `detectRendererBackend`, structured logging emission, `CityCanvas.tsx`, and `RendererBadge.tsx`.
  3. **Refactor:**
     - Ensure startup detection completes in `< 50 ms` with timeout guard on `requestAdapter()`; re-run Vitest.
- **Tests to Write:**
  - Frontend unit (Vitest): `detect.test.ts` (with log-field assertions), `RendererBadge.test.tsx`.
  - Coverage target: `web/src/scene/renderer` ≥ 90%, `web/src/ui` ≥ 75%.
- **CI Checks Required:** `web-lint-typecheck-test`, `e2e-playwright`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Automatic WebGPU → WebGL 2.0 fallback, `?renderer=webgl2` override, and accurate HUD badge work seamlessly.
  - **Logging & observability:** Emits `renderer.selected` (and `renderer.fallback_triggered` on fallback) with `renderer`, `browser`, `reason`, `session_id`, and `duration_ms`, verified in `detect.test.ts`.
  - CI green, CodeRabbit comments resolved, PR squash-merged.

---

### DEF-282: Implement WebGL 2.0 visual effects

- **Dependencies:** Blocked by `DEF-278`, `DEF-280`.
- **Position in PR Stack:** Stacked on `def-280-webgl2-render-path` (`def-282-webgl2-visual-effects`, `gh pr create --base def-280-webgl2-render-path`; parallel sibling to `DEF-281`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `web/src/scene/webgl2/tiltShiftPass.ts`, `contactShadows.ts`, `shadows.ts`, `waterMaterial.ts`, `particlePools.ts`
  - `docs/webgl2-effect-parity.md` (documented equivalents & approximations — zero silent drops)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `web/src/scene/webgl2/particlePools.test.ts`, `tiltShiftPass.test.ts`, `shadows.test.ts`: test pool capacity caps, lifecycle recycling, focal-band math, `PCFSoftShadowMap` frustum fitting, and structured `renderer.effects_initialized` log emission with active effect flags and particle caps.
     - Run `vitest run` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement 2-pass separable tilt-shift, contact-shadow + crevice AO darkening, `PCFSoftShadowMap` sun shadows, GLSL water shader, instanced billboard particle pools, and `docs/webgl2-effect-parity.md`.
  3. **Refactor:**
     - Verify status readability in every weather state and zero WebGL warnings or framebuffer leaks on resize.
- **Tests to Write:**
  - Frontend unit (Vitest): `particlePools.test.ts`, `tiltShiftPass.test.ts`, `shadows.test.ts`.
  - Coverage target: `web/src/scene/webgl2` ≥ 85%.
- **CI Checks Required:** `web-lint-typecheck-test`, `e2e-playwright`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Tilt-shift, contact AO, soft shadows, water, weather, and fire/extinguish/flag effects render on WebGL 2.0 with zero silent drops and documented approximations.
  - **Logging & observability:** Emits `renderer.effects_initialized` (and `renderer.shader_error` on any compile failure) with `renderer: "webgl2"`, `browser`, `particle_cap`, and `reduced_effects`, verified in Vitest.
  - CI green, CodeRabbit comments resolved, PR squash-merged.

---

### DEF-283: Tune WebGL 2.0 performance for integrated GPUs

- **Dependencies:** Blocked by `DEF-278`, `DEF-280`.
- **Position in PR Stack:** Stacked on `def-280-webgl2-render-path` (`def-283-webgl2-igpu-perf`, `gh pr create --base def-280-webgl2-render-path`; parallel sibling to `DEF-281` and `DEF-282`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `web/src/scene/webgl2/perfBudget.ts`, `adaptiveQuality.ts`, `benchmarkFixture.ts`
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `web/src/scene/webgl2/adaptiveQuality.test.ts` & `benchmarkFixture.test.ts`: test step-down tiers when rolling FPS < 40 for 3s, step-up hysteresis > 55 FPS, manual overrides, 5,000-building fixture validity, and structured `renderer.quality_stepped_down` / `renderer.benchmark_sampled` log emission.
     - Run `vitest run` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement `perfBudget.ts`, `adaptiveQuality.ts`, frustum culling, disposal hygiene, and DPR clamping.
  3. **Refactor:**
     - Confirm zero GC churn in `useFrame` and draw calls ≤ 35 on 5,000 buildings; re-run Vitest.
- **Tests to Write:**
  - Frontend unit (Vitest): `adaptiveQuality.test.ts`, `benchmarkFixture.test.ts`, `perfBudget.test.ts`.
  - Perf check: Playwright draw-call (≤ 35) and frame-time check under `?renderer=webgl2`.
  - Coverage target: `web/src/scene/webgl2` ≥ 85%.
- **CI Checks Required:** `web-lint-typecheck-test`, `e2e-playwright`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Integrated-GPU performance budget met (`≥ 45 FPS`, ≤ 35 draw calls on 5,000 buildings) with clean adaptive quality step-down.
  - **Logging & observability:** Emits `renderer.quality_stepped_down` and `renderer.benchmark_sampled` with `renderer: "webgl2"`, `browser`, `fps_avg`, `draw_calls`, `shadow_map_size`, and `quality_tier`, verified in `adaptiveQuality.test.ts`.
  - CI green, CodeRabbit comments resolved, PR squash-merged.

---

### DEF-284: Verify demo city renders with WebGPU disabled

- **Dependencies:** Blocked by `DEF-278`, `DEF-280`, `DEF-281`, `DEF-282`.
- **Position in PR Stack:** Top PR of Phase 2 stack (`def-284-verify-webgpu-disabled`, `gh pr create --base main` after `DEF-280`–`DEF-283` merge). Tests are the primary deliverable of this PR.
- **Files & Packages Touched:**
  - `web/e2e/webgl2-fallback.spec.ts`, `web/e2e/__snapshots__/webgl2-*.png`
  - `.github/workflows/ci.yml` (add required `e2e-playwright-webgl2` matrix job with Chromium `--disable-unsafe-webgpu` and `?renderer=webgl2`)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - Create `web/e2e/webgl2-fallback.spec.ts` verifying `WebGL2` HUD badge, zero console/WebGL errors, visual-regression baseline match, live edit + fire → extinguish → crane flag transitions, draw-call/FPS budget, and that `POST /api/client-logs` receives `renderer.selected { renderer: "webgl2" }` on the local server.
  2. **Green — Wire CI matrix and verify end-to-end PostHog log ingestion:**
     - Add `e2e-playwright-webgl2` job to `.github/workflows/ci.yml` and register as a required status check on `main`.
     - Verify Phase 2 CLI + WebGL 2.0 structured logs appear in PostHog Logs (automated via `POSTHOG_TEST_PROJECT_TOKEN` if configured, or documented manual check before release).
  3. **Refactor:**
     - Deduplicate shared Playwright fixtures; tag `v0.2.0` after merge and verify GoReleaser release.
- **Tests to Write:**
  - Playwright e2e & visual regression: `web/e2e/webgl2-fallback.spec.ts` (both `--disable-unsafe-webgpu` and `?renderer=webgl2`).
- **CI Checks Required:** `go-lint-vet`, `go-test`, `web-lint-typecheck-test`, `e2e-playwright`, `e2e-playwright-webgl2`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Demo city renders accurately on `agentcity up` with WebGPU disabled, displays `WebGL2`, passes visual regression and `≥ 45 FPS` assertions, and has zero silent drops.
  - **Logging & observability:** Playwright verifies `renderer.selected` (`renderer: "webgl2"`) is logged by the local server, and Phase 2 logs (retrofitted CLI + WebGL 2.0) are confirmed arriving in PostHog Logs end to end.
  - All CI checks green, CodeRabbit comments resolved, PR squash-merged, and `v0.2.0` tagged & published via GoReleaser.
