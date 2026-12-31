# AgentCity — Per-Phase Implementation Plans

- **Owner:** Fortune Alebiosu (`@Claudebender` / GitHub `fortune710`)
- **Date:** December 30, 2026
- **Core Plan:** `/AgentCity/AgentCity-Plan.md`
- **Design & Renderer Plan:** `/AgentCity/AgentCity-Design-Integration-Plan.md`
- **Linear Project:** https://linear.app/fortunethedev/project/agentcity-bd01b5caae7e

This folder contains the step-by-step engineering implementation plans for all five phases of AgentCity, covering all 35 Linear issues (`DEF-269` through `DEF-303`). Every phase follows the shared TDD, stacked-PR, testing, CI, and release standards defined below.

---

## Phase Index

| Phase | Plan File | Linear Issues | Release Tag | Summary |
| :--- | :--- | :--- | :--- | :--- |
| **Phase 1** | [`Phase-1-Implementation-Plan.md`](./Phase-1-Implementation-Plan.md) | `DEF-269` – `DEF-279` (11) | `v0.1.0` | Go/Cobra CLI monorepo, git-optional scanner, LOC/tier metrics, deterministic layout + `replan`, anti-inflation, `fsnotify` watcher, test report ingestion (`state.json`), local server (`127.0.0.1:4747`), R3F WebGPU Miniature Metropolis renderer, `scan`/`up`/`doctor`/demo mode, GoReleaser |
| **Phase 2** | [`Phase-2-Implementation-Plan.md`](./Phase-2-Implementation-Plan.md) | `DEF-280` – `DEF-284` (5) | `v0.2.0` | First-class WebGL 2.0 Miniature Metropolis render path on the local server, WebGPU detection + fallback + `?renderer=webgl2` + HUD badge, WebGL 2.0 visual effects parity, integrated-GPU performance tuning (`≥ 45 FPS` at 5k buildings), WebGPU-disabled verification |
| **Phase 3** | [`Phase-3-Implementation-Plan.md`](./Phase-3-Implementation-Plan.md) | `DEF-285` – `DEF-292` (8) | `v0.3.0` | Unified `POST /hooks/{agent}` receiver + normalizer, Agent Plugins 1.1 plugin (`agentcity hook`), Claude Code HTTP adapter, native fallbacks (Codex, Antigravity, Grok Build/Cursor), `init --hooks`, workers/work trucks/height-tiered crews, per-building FIFO animation queue, local random-default weather & time of day |
| **Phase 4** | [`Phase-4-Implementation-Plan.md`](./Phase-4-Implementation-Plan.md) | `DEF-293` – `DEF-299` (7) | `v0.4.0` | Opt-in Go sync backend (`cmd/server`) on MongoDB, GitHub OAuth device flow + OS keychain, initial + RFC 6902 JSON Patch sync + `409 Conflict` merge, `--auto-sync` + offline queue, self-reported sanity checks + badge, public/private city pages, teammate `members[]` + Redis pub/sub presence, VPS deployment (mirroring `fortune710/speaker-swarm`) |
| **Phase 5** | [`Phase-5-Implementation-Plan.md`](./Phase-5-Implementation-Plan.md) | `DEF-300` – `DEF-303` (4) | `v0.5.0` | Low priority (deprioritized Dec 30): GitHub App + ephemeral sandbox recount (`self_reported` → `verified`), push webhooks + PR construction-zone overlays, verified leaderboards + OSS Data Bots, Ed25519 layout signing |

---

## Non-Negotiable Core Decisions

Every phase must preserve these invariants from `/AgentCity/AgentCity-Plan.md` and `/AgentCity/AgentCity-Design-Integration-Plan.md`:

- **No git required:** Any folder with `.agentcity/city.json` is a valid city. Git enhances discovery, diffs, and Phase 5 verification, but is never mandatory.
- **Code and text files only:** Documents (PDF, Office, spreadsheets) and binaries (images, audio, video, archives, NUL-byte/non-UTF-8 files) are skipped and never become buildings.
- **Self-reported LOC in v1:** Phase 4 sync stores `verification: "self_reported"` with server-side sanity checks and a UI badge; server-side recount waits for Phase 5.
- **MongoDB + Redis:** Flat ID-linked MongoDB collections (`users`, `cities`, `buildings`, `metrics`, `city_versions`) and Redis pub/sub for live presence.
- **Default port `4747`:** Local server binds `127.0.0.1:4747` with automatic fallback to `4748`, `4749`, … if busy.
- **Private by default:** Synced cities default to `visibility: "private"` and enforce owner/member write AuthZ. Source code is never uploaded.
- **Random weather by default (local only):** Cosmetic local user preference rotating every 10–20 minutes; never written to `.agentcity/city.json` and never synced.
- **Single visual look:** **Miniature Metropolis** only. No voxel theme and no theme switcher.

---

## Test-Driven Development (TDD) Workflow

All 35 issues (`DEF-269`–`DEF-303`) are implemented using strict **Red → Green → Refactor** TDD:

1. **Red — Write failing tests first:** Before writing production code for a step, write the unit, contract, integration, or e2e test describing the expected behavior and run it to confirm it fails for the right reason (missing symbol, wrong output, or unimplemented endpoint — not a broken test harness).
2. **Green — Minimal implementation:** Write the smallest clean implementation required to make the failing tests pass without breaking any existing tests.
3. **Refactor — Clean up under green:** Simplify logic, remove duplication, improve naming/types, and re-run the full relevant test suite (`go test -race ./...`, `vitest run`, or Playwright) to confirm everything stays green.

**How TDD maps to stacked PRs:**
- By default, **tests live in the same PR as the production code they verify**, so every PR in a stack is independently green in CI.
- For large cross-cutting contracts (for example, golden layout fixtures or hook contract fixtures), you may optionally open a small **tests-first / fixture PR at the bottom of that task's stack** (with skipped/pending or contract-interface tests) and land the implementation PRs stacked directly on top.

---

## Stacked Pull Requests & CodeRabbit Review Workflow

AgentCity uses **stacked pull requests** managed with plain **`git`** and the GitHub CLI (**`gh`**), paired with **CodeRabbit** for automated AI code review on every PR in the stack.

### Branch & PR Naming
- **Branch name:** `def-<number>-<short-slug>` (e.g., `def-270-init-cityid`). When an issue is split into slices, append a slice suffix: `def-278-a-building-kit`, `def-278-b-road-graph`.
- **PR title:** `[DEF-XXX] <concise imperative summary>` (e.g., `[DEF-273] Build deterministic district layout engine and replan`).
- **PR body:** Link the Linear issue (`Closes DEF-XXX` on the final slice, `Part of DEF-XXX` on earlier slices), state the stack parent branch, and include the self-review checklist.

### Creating, Rebasing & Merging a Stack (`git` + `gh`)
1. Start from an up-to-date `main`:
   ```bash
   git checkout main && git pull --ff-only
   ```
2. Create the bottom PR branch and open its PR against `main`:
   ```bash
   git checkout -b def-269-monorepo-scaffold
   # ... TDD red -> green -> refactor commits ...
   git push -u origin def-269-monorepo-scaffold
   gh pr create --base main --title "[DEF-269] Set up Go monorepo, Cobra CLI, and GoReleaser"
   ```
3. Stack the next dependent issue directly on top of the previous branch and open its PR targeting that parent branch:
   ```bash
   git checkout -b def-270-init-cityid
   # ... TDD red -> green -> refactor commits ...
   git push -u origin def-270-init-cityid
   gh pr create --base def-269-monorepo-scaffold --title "[DEF-270] Implement agentcity init and cityId support"
   ```
4. When review feedback changes a lower PR in the stack: check out that branch, commit/amend the fix, push it, then check out the top branch of the stack and rebase all upstack branches in one pass with `--update-refs`:
   ```bash
   git checkout <top-stack-branch>
   git rebase --update-refs <modified-lower-branch>
   git push --force-with-lease origin <each-rebased-branch>
   ```
5. **Merge strictly bottom-up with Squash Merge:** Once CI is green, all CodeRabbit comments are resolved/answered, and Fortune approves, squash-merge the bottom PR into `main` (`gh pr merge --squash`). Then retarget the next PR in the stack onto `main` (`gh pr edit <next-pr> --base main`), pull `main`, and rebase the remaining stack with `git rebase --update-refs main` before pushing with `--force-with-lease`. Repeat up the stack.

### Automated Review with CodeRabbit (`.coderabbit.yaml`)
CodeRabbit is linked to Fortune's GitHub account and automatically reviews **every PR in a stack**, including PRs whose base branch is another stack branch rather than `main`. Commit `.coderabbit.yaml` at the repo root in `DEF-269` (using CodeRabbit V2 configuration keys):

```yaml
language: en-US

reviews:
  profile: chill
  auto_review:
    enabled: true
    drafts: false
    auto_incremental_review: true
    base_branches:
      - "^def-[0-9]+-.*$"  # extends default branch (main) so stacked PRs targeting stack branches are reviewed

  path_instructions:
    - path: "**/*.go"
      instructions: |
        Check Go idioms, error wrapping, context.Context propagation, and race safety (`go test -race`).
        Enforce AgentCity invariants: git is never required, documents and binaries are skipped,
        and `.agentcity/city.json` stores layout, stable IDs, optional `cityId`, and overrides only
        (never height, test state, or weather).
    - path: "web/src/**"
      instructions: |
        Verify strict TypeScript types and React 19 / React Three Fiber best practices.
        Building updates must write directly to InstancedMesh GPU buffers rather than triggering
        per-building React re-renders. Preserve Miniature Metropolis as the single look (no voxel theme)
        and keep WebGPU and WebGL 2.0 paths in parity.
    - path: "**/*_test.go"
      instructions: |
        Verify table-driven Go tests using `testing` and `testify` (`require`/`assert`), deterministic
        fixtures (`t.TempDir()` / fake clocks), edge-case and error-path coverage, and fuzz targets for parsers.
    - path: "web/**/*.{test,spec}.{ts,tsx}"
      instructions: |
        Verify Vitest unit tests and Playwright e2e specs assert observable behavior deterministically
        with no flaky sleeps, and cover WebGL 2.0 fallback when WebGPU is disabled where applicable.
```

### Review & Merge Rules
- **PR size limit:** Target **≤ 400 lines of net production code diff** per PR (generated files, lockfiles, and test fixtures/golden snapshots excluded). Split larger issues (such as `DEF-278` or `DEF-293`) into 2–3 stacked PRs.
- **CI green + CodeRabbit review:** CodeRabbit's review is **in addition to** CI going green, never a replacement for it. Do not request final review until all required GitHub Actions checks are green **and** the author has resolved or answered every CodeRabbit comment.
- **Final approver & merger:** **Fortune** is the final approver and merger for every PR.
- **Squash-merge only:** Every PR lands as a single clean commit on `main`.
- **Required self-review checklist (in `.github/pull_request_template.md`):**
  - [ ] TDD Red → Green → Refactor completed (tests written first, verified failing, then passing).
  - [ ] `go test -race ./...` and/or `vitest run` pass locally; new edge cases covered.
  - [ ] All required CI checks are green and every CodeRabbit comment is resolved or answered.
  - [ ] Diff is ≤ 400 net prod LOC (or split into a stack) and scoped to one Linear issue/slice.
  - [ ] No secrets, tokens, `.agentcity/state.json`, or untracked artifacts committed.
  - [ ] Core plan invariants preserved (no git required, docs/binaries skipped, `city.json` stores layout/IDs/overrides only, no voxel theme).

## Testing Strategy & Coverage Targets

| Layer | Toolchain | Scope |
| :--- | :--- | :--- |
| **Go unit tests** | `testing` (table-driven) + `github.com/stretchr/testify` (`require`/`assert`), `-race` | Every `internal/*` package and Cobra command handler |
| **Go integration tests** | `t.TempDir()` fixture repos (git + non-git), `fsnotify` live events, `testcontainers-go` (MongoDB + Redis in Phase 4) | Scanner, layout, watcher rename/create pairing, test report ingestor, local server WS, remote sync API & `409 Conflict` |
| **Golden-file snapshots** | `testdata/*.golden.json` with `-update` flag | Deterministic layout, `city.json` serialization, JSON Patch diffs |
| **Go fuzz tests** | Native Go `testing.F` (`go test -fuzz=... -fuzztime=30s`) | LOC lexer, `.gitignore`/`.agentcityignore`, Vitest JSON / JUnit XML parsers, hook payload & Codex `apply_patch` parsers, JSON Patch & sync sanity validators, webhook & Ed25519 verifiers |
| **Frontend unit tests** | Vitest + `@testing-library/react` | WebSocket state store, per-building FIFO animation queue, road graph + A*, language palette, weather/time-of-day controller, tier hysteresis UI, diff drawer |
| **Frontend e2e & visual regression** | Playwright against live `agentcity up` | Canvas render, WS live events, click-to-diff, screenshot visual regression, WebGPU-disabled (`--disable-unsafe-webgpu` & `?renderer=webgl2`) in Phase 2 |

### Package Coverage Targets

| Package / Directory | Minimum Line Coverage | Notes |
| :--- | :--- | :--- |
| `internal/city` | **≥ 90%** | Schema validation, override merging, `cityId` round-trips |
| `internal/scanner` & `internal/gitutil` | **≥ 85%** | Both git and non-git paths, binary sniff, ignore rules |
| `internal/metrics` | **≥ 90%** | LOC lexer, language IDs, footprints, tier hysteresis, fuzzing |
| `internal/layout` | **≥ 90%** | Deterministic packing, spare lots, moves, `replan`, golden files |
| `internal/watcher` | **≥ 80%** | Debounce, 500 ms `Rename`/`Create` pairing, `staleSinceEdit` |
| `internal/tests` | **≥ 85%** | Vitest/Jest JSON, JUnit XML, partial-run `state.json` merge |
| `internal/hooks` | **≥ 90%** | All agent payload normalizers + recorded contract fixtures |
| `internal/protocol` & `internal/localserver` | **≥ 85%** | Monotonic `seq`, WS hub, Origin check, port fallback |
| `internal/auth` & `internal/server` (Phase 4–5) | **≥ 85%** | Device flow, MongoDB repos, AuthZ, sanity checks, Redis presence, verification/signing |
| `web/src/state` & pure `web/src/scene` logic | **≥ 85%** | Road graph, anim queue, palette, weather, WS reconciliation |
| `web/src/ui` | **≥ 75%** | HUD, diff drawer, settings drawer, city pages |

---

## CI/CD, Releases & Branch Protection

### Pull Request CI (`.github/workflows/ci.yml`)
Runs on every `pull_request` and `push` to `main`:
1. **`go-lint-vet`:** `go vet ./...` and `golangci-lint run` (pinned config in `.golangci.yml`).
2. **`go-test`:** `go test -race -coverprofile=coverage.out ./...` + coverage threshold check script; short fuzz smoke run (`-fuzztime=5s`) on parser packages.
3. **`web-lint-typecheck-test`:** `npm ci` (or `pnpm install --frozen-lockfile`), `eslint`, `tsc --noEmit`, `vitest run --coverage`.
4. **`e2e-playwright`:** Builds `agentcity`, runs Playwright tests against `agentcity up` on a fixture repo (Phase 2 adds a second matrix job with Chromium `--disable-unsafe-webgpu` and `?renderer=webgl2`).
5. **`build-and-goreleaser-snapshot`:** `make build` (`build-web` → `go build` with `//go:embed` + `< 25 MB` binary size check) and `goreleaser release --snapshot --clean`.
6. *(Phase 4+)* **`server-integration`:** Runs `internal/server` integration & contract tests against MongoDB and Redis testcontainers.

### Tagged Releases (`.github/workflows/release.yml`)
- Triggered on semver tags per phase: **`v0.1.0`** (Phase 1), **`v0.2.0`** (Phase 2), **`v0.3.0`** (Phase 3), **`v0.4.0`** (Phase 4), **`v0.5.0`** (Phase 5).
- Runs **GoReleaser** (`CGO_ENABLED=0`) building `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, and `windows/amd64`, publishing GitHub Release binaries, SHA-256 checksums, and updating the Homebrew tap (`claudebender/tap/agentcity`).

### Branch Protection on `main`
Configure GitHub branch protection rules on `main`:
- Require a pull request before merging (no direct pushes to `main`).
- Require status checks to pass before merging: `go-lint-vet`, `go-test`, `web-lint-typecheck-test`, `e2e-playwright`, `build-and-goreleaser-snapshot` (plus `server-integration` starting in Phase 4).
- Require branches to be up to date before merging (rebase upstack branches with `git rebase --update-refs main` after each bottom-up merge).
- Require linear history and **allow squash-merging only** (disable merge commits and rebase merges).
- Disallow force pushes and branch deletion.
