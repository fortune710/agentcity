# Phase 1 Implementation Plan — Local Engine and WebGPU Demo

- **Milestone:** Phase 1: Local engine and WebGPU demo
- **Linear Issues:** `DEF-269` through `DEF-279` (11 issues)
- **Target Release Tag:** `v0.1.0` (via GoReleaser)
- **Core References:** `/AgentCity/AgentCity-Plan.md` (§4–§10, §13–§14) and `/AgentCity/AgentCity-Design-Integration-Plan.md` (§2–§4.7, §4.9)
- **Shared Workflow:** [`README.md`](./README.md) (TDD Red → Green → Refactor, stacked PRs via `git` + `gh`, CodeRabbit review, CI & branch protection)

---

## Phase 1 Overview

### Goal
Ship a zero-friction, single-binary local developer tool (`agentcity`) that turns any folder (git or non-git) into a live, 60 FPS WebGPU **Miniature Metropolis** 3D city served on `127.0.0.1:4747` (with automatic port fallback). Developers can initialize a city, watch live edits/moves via `fsnotify`, ingest Vitest/Jest/JUnit test reports into `.agentcity/state.json`, inspect diffs on click, and record clean demo clips.

### Issue Map & Dependencies

| Issue | Title | Blocked By | Blocks (in Phase 1 / Later) |
| :--- | :--- | :--- | :--- |
| `DEF-269` | Set up Go monorepo, Cobra CLI skeleton, and GoReleaser | — | `DEF-270`–`DEF-279` |
| `DEF-270` | Implement agentcity init and cityId support | `DEF-269` | `DEF-271` |
| `DEF-271` | Implement file discovery with or without git | `DEF-269`, `DEF-270` | `DEF-272`, `DEF-274`, `DEF-275` |
| `DEF-272` | Implement line counting, language detection, and size tiers | `DEF-269`, `DEF-271` | `DEF-273`, `DEF-274` |
| `DEF-273` | Build the city layout engine and replan | `DEF-269`, `DEF-272` | `DEF-278`, `DEF-279` |
| `DEF-274` | Add anti-inflation check for city.json | `DEF-269`, `DEF-271`, `DEF-272` | — |
| `DEF-275` | Add fsnotify watcher with debounce and move detection | `DEF-269`, `DEF-271` | — |
| `DEF-276` | Add test report ingestion and state.json | `DEF-269` | `DEF-291` (Phase 3) |
| `DEF-277` | Build local server with embedded React app and WebSocket | `DEF-269` | `DEF-278`, `DEF-279`, `DEF-285` (Phase 3) |
| `DEF-278` | Build Miniature Metropolis renderer v1 on WebGPU | `DEF-269`, `DEF-273`, `DEF-277` | `DEF-280`–`DEF-284` (Phase 2), `DEF-290`–`DEF-292` (Phase 3) |
| `DEF-279` | Implement scan, up, doctor, and demo recording mode | `DEF-269`, `DEF-273`, `DEF-277` | — |

### Phase 1 Testing & Coverage Targets
- **Unit tests:** Table-driven Go `testing` + `testify` (`-race`) across all `internal/*` packages; Vitest for `web/src/state` and pure `web/src/scene` modules.
- **Integration tests:** `t.TempDir()` fixture repos (both git and non-git) for scanner, metrics, layout, anti-inflation, `fsnotify` rename/create pairing, and test-report ingestion.
- **Golden-file snapshots:** `internal/layout/testdata/*.golden.json` and `internal/city/testdata/*.golden.json` verifying deterministic layout stability and `city.json` serialization.
- **Fuzz tests:** `testing.F` on `internal/metrics` LOC lexer, `internal/scanner` ignore/binary-sniff parser, and `internal/tests` Vitest JSON / JUnit XML parsers.
- **E2E & visual regression:** Playwright against live `agentcity up` on a fixture city (WebGPU canvas mount, WS snapshot/event updates, click-to-diff drawer, baseline screenshot).
- **Coverage targets:** `internal/city` ≥ 90%, `internal/scanner` & `internal/gitutil` ≥ 85%, `internal/metrics` ≥ 90%, `internal/layout` ≥ 90%, `internal/watcher` ≥ 80%, `internal/tests` ≥ 85%, `internal/protocol` & `internal/localserver` ≥ 85%, `web/src/state` & pure `web/src/scene` ≥ 85%, `web/src/ui` ≥ 75%.

### Expected Phase 1 PR Stacks (`git` + `gh`, reviewed by CodeRabbit)
Phase 1 splits cleanly into **three parallelizable stacks** rooted on `DEF-269` (merged first into `main`), keeping every PR ≤ 400 net prod LOC:

```text
main
 └── PR 1: def-269-monorepo-scaffold [DEF-269] (merge first to unblock all stacks)

Stack A — Core Engine (merge bottom-up):
main ──▶ def-270-init-cityid [DEF-270]
       └──▶ def-271-file-discovery [DEF-271]
             ├──▶ def-272-metrics-tiers [DEF-272]
             │     ├──▶ def-273-layout-replan [DEF-273]
             │     └──▶ def-274-anti-inflation [DEF-274]
             └──▶ def-275-fsnotify-watcher [DEF-275]

Stack B — Test State & Local Server (parallel to Stack A after DEF-269):
main ──▶ def-276-test-ingestion [DEF-276]
main ──▶ def-277-local-server-ws [DEF-277]

Stack C — WebGPU Renderer & CLI Integration (after DEF-273 + DEF-277 merge):
main ──▶ def-278-a-webgpu-kit-facades [DEF-278 slice 1/3]
       └──▶ def-278-b-roads-parks-water [DEF-278 slice 2/3]
             └──▶ def-278-c-live-events-diff-ui [DEF-278 slice 3/3]
                   └──▶ def-279-scan-up-doctor-demo [DEF-279]
```

---

## Task-by-Task Implementation Plans

### DEF-269: Set up Go monorepo, Cobra CLI skeleton, and GoReleaser

- **Dependencies:** None (root task for all of Phase 1).
- **Position in PR Stack:** Base PR (`def-269-monorepo-scaffold`, `gh pr create --base main`). Merge to `main` first so Stacks A, B, and C branch cleanly off it. Tests live in the same PR.
- **Files & Packages Touched:**
  - `go.mod`, `go.sum`, `Makefile`, `.golangci.yml`, `.goreleaser.yaml`, `.gitignore`
  - `cmd/agentcity/main.go`, `cmd/agentcity/root.go`, `cmd/agentcity/version.go`
  - `internal/config/config.go` (`~/.config/agentcity/config.yaml` loader with default port `4747`)
  - `web/package.json`, `web/tsconfig.json`, `web/vite.config.ts`, `web/eslint.config.js`, `web/index.html`, `web/src/main.tsx` (minimal placeholder build for `//go:embed`)
  - `.coderabbit.yaml`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/pull_request_template.md`
  - `schemas/city.schema.json` (initial schema skeleton)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - Create `cmd/agentcity/root_test.go` testing root command execution (`agentcity --help`, `agentcity version --json`, unknown flag error handling, and registered subcommand stubs: `init`, `scan`, `up`, `watch`, `hook`, `test`, `replan`, `doctor`).
     - Create `internal/config/config_test.go` (table-driven) testing default config values (`port: 4747`, default skipped personal scan roots), YAML loading from a `t.TempDir()`, and env override precedence.
     - Run `go test ./...` and confirm failure (packages/symbols do not exist yet).
  2. **Green — Implement minimal code to pass:**
     - Initialize `go.mod` with `github.com/spf13/cobra` and `github.com/stretchr/testify`.
     - Implement `cmd/agentcity/main.go`, `root.go` (injectable `io.Writer` for stdout/stderr), `version.go` (ldflags `version`, `commit`, `date`), and `internal/config/config.go`.
     - Scaffold `web/` (React 19 + Vite + TypeScript + Vitest + ESLint) with a minimal smoke test (`web/src/App.test.tsx`).
     - Add `Makefile` (`build-web`, `build`, `test`, `lint`), `.golangci.yml`, `.goreleaser.yaml` (`CGO_ENABLED=0`, `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, `windows/amd64`, Homebrew tap formula stub), `.coderabbit.yaml` (with `reviews.auto_review.base_branches` for `^def-[0-9]+-.*$` and Go/React/test `path_instructions`), `.github/workflows/ci.yml`, `.github/workflows/release.yml`, and `.github/pull_request_template.md`.
     - Run `go test -race ./...`, `make build`, and `goreleaser release --snapshot --clean` until all pass.
  3. **Refactor:**
     - Deduplicate flag registration helpers, tighten `.golangci.yml` linters (`errcheck`, `govet`, `staticcheck`, `revive`, `gosec`), and re-run `go vet ./...`, `golangci-lint run`, `go test -race ./...`, and `web` checks.
- **Tests to Write:**
  - Go unit: `cmd/agentcity/root_test.go`, `internal/config/config_test.go` (target ≥ 85%).
  - Frontend unit: `web/src/App.test.tsx` (Vitest harness verification).
  - Build/packaging check: `make build` produces a single static binary; `goreleaser release --snapshot --clean` succeeds.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `web-lint-typecheck-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed (tests written first, confirmed failing, then passing).
  - `agentcity --help` and `agentcity version` work on a static `CGO_ENABLED=0` binary.
  - CI pipeline and GoReleaser snapshot build are green on the PR; branch protection rules configured on `main`; PR squash-merged.

---

### DEF-270: Implement agentcity init and cityId support

- **Dependencies:** Blocked by `DEF-269`.
- **Position in PR Stack:** Stack A, PR 1 (`def-270-init-cityid`, `gh pr create --base main`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `schemas/city.schema.json` (complete v1 JSON Schema: `$schema`, `version`, optional `cityId`, `name`, `grid`, `districts`, `buildings`, `overrides`; explicitly forbids height/test/weather fields)
  - `internal/city/schema.go`, `internal/city/types.go`, `internal/city/overrides.go`, `internal/city/init.go`, `internal/city/gitignore.go`
  - `cmd/agentcity/init.go`
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/city/schema_test.go`: table-driven tests validating valid `city.json` (with and without `cityId`), rejecting unknown/forbidden fields (`height`, `testStatus`, `weather`), and verifying `cityId` round-trip persistence.
     - `internal/city/overrides_test.go`: tests merging `.agentcity/overrides.yaml` and `.agentcity/overrides.jsonc` so manual overrides always win over defaults.
     - `internal/city/init_test.go`: integration tests in `t.TempDir()` for both a **non-git folder** and a **git folder** verifying `.agentcity/city.json` creation, `--name`, `--force` idempotency, refusal to overwrite without `--force`, and automatic `.gitignore` append of `.agentcity/state.json`, `.agentcity/cache.db`, `.agentcity/reports/` without duplicating existing lines.
     - Run `go test ./internal/city/... ./cmd/agentcity/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Finalize `schemas/city.schema.json` and embed it in `internal/city` for runtime validation.
     - Implement `City`, `District`, `Building`, `Overrides` structs with optional `CityID string \`json:"cityId,omitempty"\`` and stable ID generator (`b_<short-hash>` / `dst_<slug>`).
     - Implement `.gitignore` updater (idempotent, only runs when `.git` or `.gitignore` exists, never requires git).
     - Wire `agentcity init [path] --name --force` in `cmd/agentcity/init.go`.
  3. **Refactor:**
     - Extract atomic file write helper (write temp file + rename) for `city.json`, add golden-file snapshot test `internal/city/testdata/init_city.golden.json`, and re-run `go test -race ./...`.
- **Tests to Write:**
  - Go unit: `schema_test.go`, `overrides_test.go`, `gitignore_test.go`.
  - Go integration: `init_test.go` (`t.TempDir()` git & non-git folders) + golden file for serialized `city.json`.
  - Coverage target: `internal/city` ≥ 90%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - `agentcity init` works in both git and non-git folders, writes valid `.agentcity/city.json` with optional `cityId` support, and updates `.gitignore` idempotently.
  - `internal/city` coverage ≥ 90%, CI green, self-review checklist complete, PR squash-merged.

---

### DEF-271: Implement file discovery with or without git

- **Dependencies:** Blocked by `DEF-269`, `DEF-270`.
- **Position in PR Stack:** Stack A, PR 2 (`def-271-file-discovery`, `gh pr create --base def-270-init-cityid`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `internal/scanner/scanner.go`, `internal/scanner/ignore.go`, `internal/scanner/binary.go`, `internal/scanner/hash.go`
  - `internal/gitutil/git.go` (optional `git ls-files`, `git diff -M`, repo detection, `HEAD` blob SHAs)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/scanner/binary_test.go`: table-driven tests verifying PDFs, `.docx`/`.xlsx`/`.pptx`, images (`.png`, `.jpg`), audio/video, archives (`.zip`, `.tar.gz`), NUL-byte files, and invalid UTF-8 files are skipped; valid UTF-8 code/text files pass.
     - `internal/scanner/ignore_test.go`: tests `.gitignore`, `.agentcityignore`, and built-in default ignores (`node_modules`, `vendor`, `build`, `dist`, `out`, `.git`, `.next`, `.cache`, lockfiles).
     - `internal/scanner/scanner_test.go`: `t.TempDir()` integration tests for both **non-git** and **git** fixture repos verifying identical relative normalized paths, deterministic sort order, and SHA-256/BLAKE3 content hashing.
     - `internal/scanner/ignore_fuzz_test.go`: `FuzzIgnoreMatch` and `FuzzBinarySniff`.
     - Run `go test ./internal/scanner/... ./internal/gitutil/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement extension skip list + 8 KB opening-byte binary sniff (`NUL` byte + `utf8.Valid` check).
     - Implement ignore matcher layering built-in defaults → `.gitignore` → `.agentcityignore`.
     - Implement parallel content hasher (BLAKE3 or SHA-256) and `internal/gitutil` adapter (`git ls-files -z`, graceful fallback to FS walker when `.git` is absent or `git` binary is missing).
  3. **Refactor:**
     - Pool worker goroutines bounded by `runtime.NumCPU()` for `< 3 s` cold scan on large repos; avoid symlink loops; re-run `go test -race` and fuzz smoke test.
- **Tests to Write:**
  - Go unit: `binary_test.go`, `ignore_test.go`, `hash_test.go`, `gitutil/git_test.go`.
  - Go integration: `scanner_test.go` with git and non-git `t.TempDir()` fixture repos.
  - Go fuzz: `FuzzIgnoreMatch`, `FuzzBinarySniff`.
  - Coverage target: `internal/scanner` & `internal/gitutil` ≥ 85%.
- **CI Checks Required:** `go-lint-vet`, `go-test` (including 5s fuzz smoke), `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Scanner discovers code/text files identically in git and non-git folders, skips all documents and binaries, respects `.agentcityignore`, and computes deterministic content hashes.
  - Coverage ≥ 85%, race-free, CI green, PR squash-merged.

---

### DEF-272: Implement line counting, language detection, and size tiers

- **Dependencies:** Blocked by `DEF-269`, `DEF-271`.
- **Position in PR Stack:** Stack A, PR 3 (`def-272-metrics-tiers`, `gh pr create --base def-271-file-discovery`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `internal/metrics/loc.go` (fast lexer skipping blank lines, single-line & block comments, generated headers `Code generated ... DO NOT EDIT`, `.pb.go`, `*.min.js`)
  - `internal/metrics/language.go` (canonical language IDs: `go`, `ts`, `tsx`, `js`, `py`, `rs`, `sql`, `md`, `json`, `yaml`, `other`)
  - `internal/metrics/footprint.go` (clamped function-count / size footprint `1..6` grid units)
  - `internal/metrics/tier.go` (absolute LOC tiers with hysteresis: House `1–149` promote `≥ 165` / demote `≤ 135`; Mid-rise `150–499` promote `≥ 540` / demote `≤ 460`; Tower `≥ 500`, supertall crown `≥ 1500`)
  - `internal/metrics/dedup.go` (exact-duplicate detection by content hash excluded from total LOC)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/metrics/loc_test.go`: table-driven tests across Go, TS/JS, Python, Rust, SQL, Markdown verifying blank lines, `//`, `/* ... */`, `#`, docstrings, generated-file headers, and minified files are excluded from real LOC.
     - `internal/metrics/tier_test.go`: state-machine table tests covering exact hysteresis cutoffs (`149 → 164` stays house, `165` promotes to midrise, `136` stays midrise, `135` demotes to house; `539` stays midrise, `540` promotes to tower, `461` stays tower, `460` demotes to midrise; `1500` sets supertall flag).
     - `internal/metrics/language_test.go`, `footprint_test.go`, `dedup_test.go`.
     - `internal/metrics/loc_fuzz_test.go`: `FuzzCountLOC` ensuring the lexer never panics or loops infinitely on arbitrary bytes.
     - Run `go test ./internal/metrics/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement line-comment / block-comment / string-literal-aware LOC counter (or wrap slimmed `scc/v3` tables), canonical language detector, clamped footprint calculator, exact-duplicate flagger, and hysteresis `ResolveTier(loc int, prev Tier) Tier`.
  3. **Refactor:**
     - Parallelize batch counting with bounded worker pool and add Go benchmarks (`BenchmarkCountLOC_5000Files`) to verify cold-start performance budget (`< 300 ms` on 1,000 files).
- **Tests to Write:**
  - Go unit: `loc_test.go`, `language_test.go`, `footprint_test.go`, `tier_test.go`, `dedup_test.go`.
  - Go fuzz: `FuzzCountLOC`.
  - Benchmark: `BenchmarkCountLOC_1000Files`.
  - Coverage target: `internal/metrics` ≥ 90%.
- **CI Checks Required:** `go-lint-vet`, `go-test` (including fuzz smoke), `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Real LOC excludes blanks, comments, generated/minified files, lockfiles, and exact duplicates; canonical language IDs emitted; hysteresis prevents tier flicker across boundaries.
  - Coverage ≥ 90%, CI green, PR squash-merged.

---

### DEF-273: Build the city layout engine and replan

- **Dependencies:** Blocked by `DEF-269`, `DEF-272`.
- **Position in PR Stack:** Stack A, PR 4 (`def-273-layout-replan`, `gh pr create --base def-272-metrics-tiers`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `internal/layout/packer.go` (deterministic district placement, 20–30% spare lot buffer, outward perimeter growth)
  - `internal/layout/moves.go` (cross-folder move → spare lot + old lot `"empty"`, same-folder rename → stationary lot, pinned building moved → stays pinned + moved badge)
  - `internal/layout/replan.go` (`--compact`, `--dry-run`, `--preserve-pinned`)
  - `internal/layout/stylehash.go` (`fnv1a64(building.id)` deterministic style seed helper)
  - `cmd/agentcity/replan.go`
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/layout/packer_test.go`: tests deterministic packing (two runs on identical input produce byte-identical output), **place-once invariant** (adding 20 new files never moves existing buildings), outward district expansion when spare lots exhaust, and non-overlapping district bounds + road clearance (`grid.roadWidth`).
     - `internal/layout/moves_test.go`: table-driven tests for cross-folder move (same `id`, updated `districtId`/`pos`, old lot `lotStatus: "empty"`), same-folder rename (same `id`/`pos`, only `path` changes), and pinned building move (`pos` and `districtId` unchanged).
     - `internal/layout/replan_test.go`: tests `agentcity replan` reclaiming empty lots, `--dry-run` making zero writes, and `--preserve-pinned` keeping pinned coordinates intact.
     - Golden-file snapshot tests in `internal/layout/testdata/` (`small_repo.golden.json`, `after_moves.golden.json`, `after_replan.golden.json`).
     - Run `go test ./internal/layout/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement deterministic district grid packer with configurable spare-lot reserve, stable ID preservation, move/rename reconciliation (using `git diff -M` when git exists and content-hash matching otherwise), and `Replan` compaction engine.
     - Wire `agentcity replan [path] --compact --dry-run --preserve-pinned`.
  3. **Refactor:**
     - Add invariant assertion helper in tests (`assertNoOverlaps`, `assertStablePositions`) and re-run `go test -race ./internal/layout/...`.
- **Tests to Write:**
  - Go unit & invariant tests: `packer_test.go`, `moves_test.go`, `replan_test.go`, `stylehash_test.go`.
  - Golden-file snapshots: `testdata/*.golden.json` (with `-update` flag).
  - Go integration: `t.TempDir()` multi-step scan → edit → move → delete → `replan` test.
  - Coverage target: `internal/layout` ≥ 90%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Buildings are placed once and never reshuffled on normal scans; moves/renames/deletes follow all core plan rules; `replan` reclaims empty lots while honoring overrides; golden files pass deterministically.
  - Coverage ≥ 90%, CI green, PR squash-merged.

---

### DEF-274: Add anti-inflation check for city.json

- **Dependencies:** Blocked by `DEF-269`, `DEF-271`, `DEF-272`.
- **Position in PR Stack:** Stack A, PR 5 (`def-274-anti-inflation`, `gh pr create --base def-272-metrics-tiers`; parallel sibling to `DEF-273`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `internal/city/reconcile.go` (tracked file-set reconciliation against `git ls-files` or scanned non-git set, footprint clamping, fake/missing building detection, audit report struct)
  - `internal/city/reconcile_test.go`
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/city/reconcile_test.go`: table-driven tests with tampered `city.json` fixtures:
       1. Fake building path not on disk → dropped and flagged in report.
       2. Missing real tracked file → added back into a spare lot and flagged.
       3. Inflated `footprint` (`{w: 20, d: 20}`) → clamped to metric-derived max (`1..6`) and flagged.
       4. Ignored/binary/document file manually injected into `city.json` → dropped and flagged.
       5. Exact duplicate file → excluded from total LOC and flagged.
     - Run `go test ./internal/city/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement `Reconcile(city *City, scanned []scanner.File, metrics map[string]metrics.FileMetrics) (*ReconcileResult, error)` enforcing all anti-inflation rules on every load.
  3. **Refactor:**
     - Expose structured `Finding` codes (`FAKE_BUILDING`, `MISSING_FILE`, `FOOTPRINT_CLAMPED`, `IGNORED_FILE_INJECTED`, `DUPLICATE_FILE`) for reuse by `agentcity doctor` (`DEF-279`) and Phase 4 sync.
- **Tests to Write:**
  - Go unit & integration: `internal/city/reconcile_test.go` against both git and non-git `t.TempDir()` fixtures.
  - Coverage target: `internal/city` ≥ 90%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Every load reconciles `city.json` against the actual tracked/scanned file set, drops fake entries, restores missing files, clamps inflated footprints, and reports all findings.
  - Coverage ≥ 90%, CI green, PR squash-merged.

---

### DEF-275: Add fsnotify watcher with debounce and move detection

- **Dependencies:** Blocked by `DEF-269`, `DEF-271`.
- **Position in PR Stack:** Stack A, PR 6 (`def-275-fsnotify-watcher`, `gh pr create --base def-271-file-discovery`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `internal/watcher/watcher.go` (recursive `fsnotify` wrapper, auto-watches new subdirs, respects ignore rules)
  - `internal/watcher/debounce.go` (75–150 ms per-file debounce + atomic-save handling for Vim/VS Code/Cursor)
  - `internal/watcher/moves.go` (500 ms `Rename`/`Create` pairing buffer matching content hash or inode on macOS/Linux)
  - `internal/watcher/events.go` (normalized internal file-change events + `staleSinceEdit` trigger hook)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/watcher/debounce_test.go`: deterministic unit tests with a fake clock verifying rapid bursts of writes within 100 ms collapse into one event and atomic-save (`write tmp → rename over target`) emits a single `Modified` event.
     - `internal/watcher/moves_test.go`: unit tests verifying `Rename` + `Create` within 500 ms with matching content hash (or inode) pairs into `Moved(oldPath, newPath)`; unpaired `Rename` after 500 ms emits `Deleted`; unpaired `Create` emits `Created`.
     - `internal/watcher/watcher_integration_test.go`: real `fsnotify` tests on `t.TempDir()` creating nested subdirectories, editing files, renaming within a folder, moving across folders, deleting files, and ignoring `.gitignore`/`.agentcityignore`/binary files.
     - Run `go test -race ./internal/watcher/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement recursive directory watcher using `github.com/fsnotify/fsnotify`, per-path debounce timers, 500 ms `Rename`/`Create` pairing table with content-hash + `syscall.Stat_t` inode fallback (POSIX build tag + hash-only Windows fallback), and clean `context.Context` shutdown.
  3. **Refactor:**
     - Eliminate goroutine leaks on shutdown (verify with `go.uber.org/goleak` or channel-close assertions) and keep `-race` clean under rapid concurrent file churn.
- **Tests to Write:**
  - Go unit: `debounce_test.go`, `moves_test.go` (fake clock, zero flakiness).
  - Go integration: `watcher_integration_test.go` (real `fsnotify` events in `t.TempDir()`).
  - Coverage target: `internal/watcher` ≥ 80%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Watcher recursively tracks new directories, debounces edits (75–150 ms), pairs `Rename`+`Create` within 500 ms via hash/inode, handles atomic saves, and shuts down cleanly without races or leaks.
  - Coverage ≥ 80%, CI green, PR squash-merged.

---

### DEF-276: Add test report ingestion and state.json

- **Dependencies:** Blocked by `DEF-269`.
- **Position in PR Stack:** Stack B, PR 1 (`def-276-test-ingestion`, `gh pr create --base main`; independent of Stack A). Tests live in the same PR.
- **Files & Packages Touched:**
  - `internal/tests/state.go` (`.agentcity/state.json` schema, atomic read/write, partial-run merge, `staleSinceEdit` updater)
  - `internal/tests/vitest.go` (Vitest / Jest JSON report parser)
  - `internal/tests/junit.go` (Pytest / Go `gotestsum` / generic JUnit XML parser)
  - `internal/tests/mapper.go` (maps test files to source buildings via naming conventions `foo.test.ts → foo.ts`, `packer_test.go → packer.go`, plus optional coverage map)
  - `internal/cache/sqlite.go` (optional pure-Go `modernc.org/sqlite` store `.agentcity/cache.db` for large monorepos)
  - `cmd/agentcity/test.go` (`agentcity test -- <cmd...>` wrapper injecting reporter flags into `.agentcity/reports/`)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/tests/vitest_test.go` & `junit_test.go`: table-driven tests with recorded Vitest JSON, Jest JSON, Pytest JUnit XML, and `gotestsum` JUnit XML fixtures (pass, fail, skipped, malformed).
     - `internal/tests/state_test.go`: tests **partial-run merge** (running tests for 1 building updates only that building's `status`, `previous`, `failing`, `lastRunAt`, resets `staleSinceEdit: false`, and leaves all other buildings untouched), plus `MarkStale(buildingId, editTime)` setting `staleSinceEdit: true` when `editTime > lastRunAt`.
     - `internal/tests/mapper_test.go`: tests Go/TS/JS/Python test-to-source mapping and `"unknown"` fallback.
     - `internal/tests/parsers_fuzz_test.go`: `FuzzParseVitestJSON` and `FuzzParseJUnitXML`.
     - Run `go test ./internal/tests/... ./internal/cache/...` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement Vitest/Jest JSON and JUnit XML parsers, filename/coverage mapper, atomic `.agentcity/state.json` store, SQLite fallback when building count exceeds threshold (default `10,000`), and `agentcity test -- <cmd>` command wrapper.
  3. **Refactor:**
     - Share a unified `ReportParser` interface across JSON and XML parsers; confirm `state.json` is never written to `city.json` and deletes/rebuilds cleanly.
- **Tests to Write:**
  - Go unit: `vitest_test.go`, `junit_test.go`, `mapper_test.go`, `state_test.go`.
  - Go integration: `internal/cache/sqlite_test.go`, `cmd/agentcity/test_cmd_test.go`.
  - Go fuzz: `FuzzParseVitestJSON`, `FuzzParseJUnitXML`.
  - Coverage target: `internal/tests` ≥ 85%.
- **CI Checks Required:** `go-lint-vet`, `go-test` (including fuzz smoke), `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Vitest/Jest JSON and JUnit XML reports ingest cleanly into `.agentcity/state.json` (or SQLite cache), partial runs preserve untouched buildings, `staleSinceEdit` flips on post-run edits, and `building.test {id, status, previous}` transitions are emitted.
  - Coverage ≥ 85%, CI green, PR squash-merged.

---

### DEF-277: Build local server with embedded React app and WebSocket

- **Dependencies:** Blocked by `DEF-269`.
- **Position in PR Stack:** Stack B, PR 2 (`def-277-local-server-ws`, `gh pr create --base main`; parallel to `DEF-276`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `internal/protocol/events.go` (typed WS envelope with monotonic `seq: uint64`, `snapshotSeq`, `city.snapshot` with canonical `language` IDs + `tier`, `building.*`, `agent.*`, `diff.request`/`diff.response`)
  - `internal/localserver/embed.go` (`//go:embed` of `web/dist`)
  - `internal/localserver/server.go` (`127.0.0.1:4747` bind + auto-fallback `4748+`, `Origin` validation on `/ws`, `GET /api/preferences`, `GET /healthz`)
  - `internal/localserver/hub.go` (thread-safe WS client hub, monotonic sequence counter, broadcast fan-out, `diff.request` handler using `gitutil` or file preview)
  - `web/src/state/wsStore.ts` (TypeScript WS client + reconnect + `snapshotSeq` drop-stale logic)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `internal/protocol/events_test.go`: JSON round-trip and schema tests verifying `language` (not raw `color`), `tier`, `seq`, and `snapshotSeq`.
     - `internal/localserver/server_test.go`: tests binding `127.0.0.1:4747`, automatic fallback to next free port when port is occupied, rejecting cross-site WS `Origin` headers (403), serving embedded SPA index/assets, `GET /api/preferences`, and full WS lifecycle (`city.snapshot` on connect, incremental broadcast with strictly increasing `seq`, `diff.request` → `diff.response`).
     - `web/src/state/wsStore.test.ts` (Vitest): tests initial snapshot hydration, dropping events with `seq <= snapshotSeq`, and reconnect reconciliation.
     - Run `go test -race ./internal/protocol/... ./internal/localserver/...` and `vitest run` and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Implement protocol structs, WS hub (using `nhooyr.io/websocket` or `github.com/coder/websocket`), localhost-only HTTP server with port fallback and `Origin` allowlist (`http://127.0.0.1:<port>`, `http://localhost:<port>`), `//go:embed` SPA handler, and `web/src/state/wsStore.ts`.
  3. **Refactor:**
     - Add backpressure/slow-client drop policy in `hub.go` so one stalled browser tab never blocks file watching; verify `-race` under 20 concurrent WS clients.
- **Tests to Write:**
  - Go unit & integration: `protocol/events_test.go`, `localserver/server_test.go`, `localserver/hub_test.go` (with `-race`).
  - Frontend unit (Vitest): `web/src/state/wsStore.test.ts`.
  - Coverage target: `internal/protocol` & `internal/localserver` ≥ 85%, `web/src/state` ≥ 85%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `web-lint-typecheck-test`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - Local server binds `127.0.0.1:4747` (auto-fallback if busy), serves embedded React app, enforces WS `Origin` check, streams `city.snapshot` + sequenced live events, and answers `diff.request`.
  - Coverage targets met, CI green, PR squash-merged.

---

### DEF-278: Build Miniature Metropolis renderer v1 on WebGPU

- **Dependencies:** Blocked by `DEF-269`, `DEF-273`, `DEF-277`.
- **Position in PR Stack:** Stack C, split into **3 stacked PRs** (each ≤ 400 net prod LOC) once `DEF-273` and `DEF-277` are on `main`:
  1. `def-278-a-webgpu-kit-facades` — R3F + `three/webgpu` canvas, modular bevelled building kit (`InstancedMesh`), `fnv1a64(building.id)` archetype selector, WGSL/TSL procedural facade shader, `palettes.ts` language mapping, LOC tier swap + district LOD.
  2. `def-278-b-roads-parks-water` — Client-side deterministic `roadGraph.ts` (intersections, lane curves, A*), ambient logarithmic traffic (`InstancedMesh`), deterministic parks/trees on spare/empty lots, outer canal/water planes.
  3. `def-278-c-live-events-diff-ui` — Live floor-growth interpolation, `building.moved` carry animation, fire/extinguish/crane-flag/smolder test visuals, raycast click-to-diff slide-over drawer, city switcher HUD, and Playwright visual-regression baseline.
- **Files & Packages Touched:**
  - `web/src/scene/WebGPUCanvas.tsx`, `web/src/scene/buildingKit.ts`, `web/src/scene/facadeShader.ts`, `web/src/scene/palettes.ts`, `web/src/scene/districtLOD.ts`
  - `web/src/scene/roadGraph.ts`, `web/src/scene/ambientTraffic.ts`, `web/src/scene/scenery.ts` (parks, trees, water)
  - `web/src/scene/testEffects.ts` (fire, smoke, extinguish, crane flag, smolder/faded flag), `web/src/scene/picking.ts`
  - `web/src/ui/Hud.tsx`, `web/src/ui/DiffDrawer.tsx`, `web/src/ui/CitySwitcher.tsx`
  - `web/e2e/city-render.spec.ts` (Playwright)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first (per slice):**
     - Slice 1: `web/src/scene/buildingKit.test.ts` (deterministic `fnv1a64(id)` archetype/roof/window selection, survival across path renames), `palettes.test.ts` (all canonical language IDs map to Miniature Metropolis architectural tints), `districtLOD.test.ts` (distance threshold switches to merged district blocks).
     - Slice 2: `web/src/scene/roadGraph.test.ts` (deterministic nodes/edges from `districts[].bounds` + `grid.roadWidth`, A* finds valid route between any two districts), `scenery.test.ts` (spare/empty lots deterministically map to parks/trees/cleared lots from `cityId + lotCoord`), `ambientTraffic.test.ts` (capped logarithmic density curve).
     - Slice 3: `web/src/ui/DiffDrawer.test.tsx` (renders unified diff hunks for git repos and file preview for non-git folders), `web/e2e/city-render.spec.ts` (Playwright against `agentcity up`: canvas mounts, snapshot renders buildings, live file edit updates building height, clicking a building opens diff drawer, screenshot regression matches baseline).
     - Run `vitest run` and confirm failures before implementing each slice.
  2. **Green — Implement minimal code to pass (slice by slice):**
     - Build R3F + `three/webgpu` scene with directional sun shadows, hemisphere fill, GTAO/SSAO, and subtle tilt-shift DOF.
     - Implement instanced bevelled building parts writing directly to GPU instance buffers (no per-building React re-renders).
     - Implement deterministic road graph, ambient traffic, parks/water, live WS event animations, raycast picking, and diff drawer UI.
  3. **Refactor:**
     - Profile 5,000-building synthetic fixture in Chromium WebGPU to confirm 60 FPS and minimal draw calls; verify no voxel theme code exists; re-run Vitest + Playwright.
- **Tests to Write:**
  - Frontend unit (Vitest): `buildingKit.test.ts`, `palettes.test.ts`, `districtLOD.test.ts`, `roadGraph.test.ts`, `scenery.test.ts`, `ambientTraffic.test.ts`, `DiffDrawer.test.tsx`.
  - E2E & visual regression (Playwright): `web/e2e/city-render.spec.ts` against live `agentcity up`.
  - Coverage target: `web/src/scene` (pure logic) & `web/src/state` ≥ 85%, `web/src/ui` ≥ 75%.
- **CI Checks Required:** `web-lint-typecheck-test`, `e2e-playwright`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed across all 3 slices.
  - Miniature Metropolis WebGPU renderer displays instanced bevelled buildings, procedural facades, road graph, ambient traffic, parks/water, live edit/move/test animations, and click-to-diff drawer at 60 FPS on the 5k-building benchmark.
  - All Vitest and Playwright tests (including screenshot baseline) pass in CI; all 3 stacked PRs squash-merged bottom-up.

---

### DEF-279: Implement scan, up, doctor, and demo recording mode

- **Dependencies:** Blocked by `DEF-269`, `DEF-273`, `DEF-277`.
- **Position in PR Stack:** Stack C, PR 4 (`def-279-scan-up-doctor-demo`, `gh pr create --base def-278-c-live-events-diff-ui`). Tests live in the same PR.
- **Files & Packages Touched:**
  - `cmd/agentcity/scan.go` (`agentcity scan` / alias `list`, `--roots`, `--json`; skips `~/Documents`, `~/Downloads`, `~/Desktop`, `~/Library` by default unless explicitly initialized)
  - `cmd/agentcity/up.go` (`agentcity up` / alias `serve`, `--port 4747`, `--open`, `--all`, `--host`, `--demo`; wires scanner + layout + anti-inflation + watcher + test ingestor + local server)
  - `cmd/agentcity/watch.go` (headless `agentcity watch --json`)
  - `cmd/agentcity/doctor.go` (`agentcity doctor --verbose`: git availability, Linux `inotify` `max_user_watches`, port `4747` availability, config validity, anti-inflation check)
  - `web/src/ui/DemoMode.tsx` (clean chrome-free HUD toggle + scripted camera orbit / "Follow Active" preset for `@Claudebender` X clips)
- **Ordered Implementation Steps (TDD: Red → Green → Refactor):**
  1. **Red — Write failing tests first:**
     - `cmd/agentcity/scan_test.go`: tests discovering multiple `.agentcity/city.json` folders (git + non-git), `--json` output, and skipping personal folders by default unless explicitly targeted.
     - `cmd/agentcity/doctor_test.go`: table-driven tests for healthy environment, busy port warning, missing git (info, not error), and low `inotify` limit warning.
     - `cmd/agentcity/up_integration_test.go`: starts `agentcity up` in a `t.TempDir()` fixture repo on an ephemeral port, verifies `/healthz`, WS `city.snapshot`, live file edit → `building.updated` within `< 150 ms`, and graceful `SIGINT` shutdown; also tests `--all` multi-city switcher API.
     - `web/e2e/demo-mode.spec.ts`: Playwright test verifying `?demo=1` / demo recording mode hides non-essential HUD chrome and engages smooth camera framing.
     - Run `go test -race ./cmd/agentcity/...` and Playwright and confirm failures.
  2. **Green — Implement minimal code to pass:**
     - Wire all Phase 1 subsystems together in `cmd/agentcity/up.go`, implement `scan.go`, `watch.go`, `doctor.go`, and the frontend `DemoMode` recording view.
  3. **Refactor:**
     - Check binary size (`< 25 MB` uncompressed) and cold-start latency (`< 300 ms` on 1,000-file fixture); tag `v0.1.0` after merge and verify GoReleaser release workflow.
- **Tests to Write:**
  - Go unit & integration: `scan_test.go`, `doctor_test.go`, `up_integration_test.go`.
  - Playwright e2e: `web/e2e/demo-mode.spec.ts`.
  - Coverage target: `cmd/agentcity` ≥ 80%.
- **CI Checks Required:** `go-lint-vet`, `go-test`, `web-lint-typecheck-test`, `e2e-playwright`, `build-and-goreleaser-snapshot`.
- **Definition of Done:**
  - TDD Red → Green → Refactor cycle completed.
  - `agentcity init && agentcity up` works end-to-end on both git and non-git folders with live `fsnotify` updates, test state visuals, `scan`, `doctor`, and clean demo recording mode; binary `< 25 MB`.
  - All CI checks green, PR squash-merged, and `v0.1.0` tagged & published via GoReleaser.
