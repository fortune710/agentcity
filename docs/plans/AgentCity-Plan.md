# AgentCity — Product & Technical Plan

- **Owner:** Fortune Alebiosu (`@Claudebender`)
- **Date:** December 30, 2026
- **Status:** Architecture & Product Plan (Pre-build)
- **Distribution:** Single static Go binary (`agentcity`) + embedded React/WebGPU frontend + optional Go sync backend

---

## 1. Overview & Goals

**AgentCity** turns any local folder or code repository into a live, interactive 3D city. **Any folder containing `.agentcity/city.json` is a city — git is not required.**

- **Spatial mapping:** Folders are **districts**; code and text files are **buildings** (documents and binaries are skipped).
- **Visual encoding:** Building **height** maps to real lines of code (LOC); **color** maps to programming language; **footprint** maps to file size or function count; visual detailing derives from a deterministic hash of the building's rename-stable ID so its look survives file renames and moves.
- **Live developer & agent telemetry:**
  - When a coding agent (Claude Code, Codex, GitHub Copilot, Google Antigravity, Grok Build/Cursor, Kiro, etc.) edits a file, a **worker figure** walks to that building, starts a crane, and adds floors in real time; when a file moves across folders, the worker carries the building to its new district.
  - **Failing tests** ignite a fire on the corresponding building(s); **passing tests** extinguish any fire and raise a crane flag; editing a file after its last test run fades the flag or turns the fire to smoldering embers until tests re-run.
  - **Teammates** join the same city as avatars (when synced).
  - **Clicking a building** opens its live diff (when in a git repo) or file inspector.

### Primary Goals
1. **Zero-friction local developer tool:** Install one static binary, run `agentcity init --hooks && agentcity up` in any project folder (git or non-git), and immediately see it come alive in the browser.
2. **Signature demo piece for the Claudebender brand:** High visual clarity at 60 FPS so short X/video clips of coding agents building a city in real time are immediately legible and shareable.
3. **Local-first by default:** Nothing leaves the user's machine unless they explicitly opt into `agentcity login` and `agentcity sync`.
4. **Honest, stable spatial memory:** Buildings stay where they are placed so developers build spatial muscle memory of their codebase; anti-inflation rules ensure city size always reflects real code.

---

## 2. Non-Goals for v1

To ship a fast, rock-solid MVP demo first, v1 explicitly excludes:

- **In-browser code editing or IDE replacement** (read-only diff viewer on click is in scope; editing files is not).
- **Native desktop app wrapper (Electron/Tauri)** — the Go CLI + embedded local web app eliminates packaging bloat and cross-platform WebView bugs.
- **Rendering non-code documents or binary assets as buildings** — PDFs, Office docs, spreadsheets, images, media, archives, and other binaries are skipped.
- **Real-time collaborative editing or voice/video chat** inside the 3D viewport.
- **Full AST-level language servers** — v1 uses fast regex/lexer LOC and function-count heuristics (like `scc`/`gocloc`), not per-language LSPs.
- **GitHub App, server-side repo recount, and verified public leaderboards** — deprioritized by Fortune (Dec 30) to Phase 5 after the local engine, multi-agent hooks, and self-reported MongoDB sync ship. (Non-git cities work locally and sync as `self_reported` in v1; only Phase 5 GitHub App verification requires a git remote on GitHub.)

---

## 3. Architecture Diagram

```mermaid
flowchart TB
    subgraph Local["Local Machine (Single Static Go Binary: agentcity)"]
        CLI["Cobra CLI<br/>init [--hooks] | scan | up | watch | hook | test | replan | login | sync | doctor"]
        Scanner["Scanner & Metrics Engine<br/>git ls-files (if git) OR FS scan (.gitignore + .agentcityignore + binary sniff)<br/>+ SHA-256/BLAKE3 hash + scc/gocloc LOC + layout engine"]
        Watcher["Live Layer (Go)<br/>fsnotify (recursive + 500ms Rename/Create pairing)<br/>+ git diff (if git) + test report parser"]
        Hooks["Agent Hook Receiver<br/>POST /hooks/{agent}<br/>(Agent Plugins 1.1 + native shims via agentcity hook<br/>| Claude Code HTTP adapter)"]
        LocalSrv["Local HTTP + WebSocket Server<br/>127.0.0.1:4747 (auto-fallback)<br/>serves //go:embed React app"]
        CityFile[".agentcity/city.json<br/>(committed: layout, stable IDs, overrides, server cityId)"]
        StateFile[".agentcity/state.json<br/>(git-ignored: runtime test state per building)"]
        SQLite["Optional SQLite Cache (.agentcity/cache.db)<br/>(git-ignored: huge monorepo layout + test state)"]

        CLI --> Scanner
        CLI --> Watcher
        CLI --> LocalSrv
        Scanner <--> CityFile
        Scanner <--> SQLite
        Watcher <--> StateFile
        Watcher <--> SQLite
        Watcher --> LocalSrv
        Hooks --> LocalSrv
        Scanner --> LocalSrv
    end

    subgraph Browser["Browser (127.0.0.1:4747)"]
        UI["React UI + Diff Drawer"]
        Renderer["3D Engine: React Three Fiber + three/webgpu<br/>(WebGPU primary, WebGL2 auto-fallback)<br/>InstancedMesh + District LOD"]
        UI <--> Renderer
    end

    subgraph Cloud["Opt-In Remote Go Backend (cmd/server)"]
        API["REST + WebSocket API<br/>(GitHub Device Auth, JSON Patch Sync, Owner/Member AuthZ)"]
        Mongo[("MongoDB<br/>users, cities, buildings,<br/>metrics, city_versions")]
        Redis[("Redis Pub/Sub<br/>(Live Presence & Avatars)")]
        Verifier["Later (Phase 5): GitHub App + Sandbox Recount<br/>(git repos only: upgrades self_reported -> verified + Ed25519 sign)"]

        API <--> Mongo
        API <--> Redis
        Verifier -.-> Mongo
    end

    LocalSrv <-->|"HTTP (embedded bundle) + WS (live events)"| Browser
    CLI -.->|"Opt-in: agentcity login / sync<br/>(POST /v1/cities -> cityId, PATCH JSON Patch)"| API
    Browser -.->|"Multiplayer avatars (Phase 4)<br/>WS via Backend + Redis"| API
```

---

## 4. Repo / Monorepo Layout & `.gitignore`

CLI and backend share core domain logic (schema types, layout algorithm, LOC metrics, anti-inflation rules, WebSocket protocol) inside a single Go monorepo.

```text
agentcity/
├── cmd/
│   ├── agentcity/          # CLI entrypoint (Cobra root command)
│   └── server/             # Opt-in Go backend (API, MongoDB sync, Redis presence)
├── internal/
│   ├── city/               # city.json schema, JSON Schema validator, override merger
│   ├── layout/             # District packing, spare lots, outward growth, move/rename handling
│   ├── metrics/            # Fast LOC counter (scc/gocloc-style), binary sniff, SHA-256/BLAKE3 hash, footprints
│   ├── scanner/            # FS walker (.gitignore + .agentcityignore + default ignores) & git ls-files adapter
│   ├── gitutil/            # Optional git helpers: ls-files, rename detection (-M), blob SHAs, live diffs
│   ├── watcher/            # Recursive fsnotify wrapper, 500ms Rename/Create pairing, staleSinceEdit tracking
│   ├── tests/              # Parsers for Vitest/Jest JSON, pytest JUnit XML, partial-run state.json updater
│   ├── hooks/              # /hooks/{agent} normalizer, Agent Plugins 1.1, Claude/Codex/Antigravity/Cursor adapters
│   ├── protocol/           # Shared WebSocket event structs & serialization
│   ├── localserver/        # HTTP server, //go:embed assets, WS hub, port fallback
│   ├── cache/              # Optional SQLite cache (huge monorepo layout + runtime test state)
│   ├── auth/               # GitHub OAuth device-flow client & OS keychain token store
│   └── server/             # Backend handlers, MongoDB repositories, owner/member AuthZ, sanity checks, Redis presence
├── web/                    # React + Vite + TypeScript + R3F + three/webgpu frontend
│   ├── src/
│   │   ├── scene/          # Instanced buildings, district LOD, workers, carry-move, fire/extinguish, flags, avatars
│   │   ├── state/          # WebSocket store, city + runtime test-state reconciliation
│   │   └── ui/             # HUD, city switcher, diff drawer, inspector
│   └── dist/               # Built static assets embedded into cmd/agentcity via //go:embed
├── plugins/
│   ├── agent-plugin/       # Agent Plugins 1.1 portable plugin (root hooks.json using file.modify)
│   ├── claude-code/        # Claude Code native adapter (.claude/settings.json HTTP handler)
│   └── native-fallbacks/   # Native templates for Codex, Google Antigravity, Grok Build/Cursor
├── schemas/
│   └── city.schema.json    # Canonical JSON Schema for .agentcity/city.json
├── .goreleaser.yaml        # Cross-platform static builds (macOS/Linux/Windows) + Homebrew tap
├── Makefile                # build-web -> go build pipeline
└── go.mod
```

### Target Folder `.agentcity/`, `.agentcityignore` & `.gitignore` Hygiene
When a user initializes AgentCity in any folder (git or non-git), committed vs. ephemeral files are strictly separated:
- **Tracked/shared:** `.agentcity/city.json` (plus optional `.agentcity/overrides.yaml`/`.jsonc` and `.agentcityignore`).
- **Git-ignored (added automatically by `agentcity init` when `.gitignore` or `.git` is present):**
  ```gitignore
  .agentcity/state.json
  .agentcity/cache.db
  .agentcity/reports/
  ```
  `.agentcity/state.json` is ephemeral runtime state rebuilt from test reports and always safe to delete.

### Distribution Strategy
- **Single static binary** (`CGO_ENABLED=0` where possible; pure-Go SQLite via `modernc.org/sqlite` so cross-compilation stays trivial).
- **Release targets:** `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, `windows/amd64` via **GoReleaser**.
- **Install channels:**
  - Homebrew tap: `brew install claudebender/tap/agentcity`
  - Shell installer: `curl -fsSL https://agentcity.dev/install.sh | sh`
  - Direct GitHub Releases binary download.

---

## 5. CLI Command Reference

Built with **Cobra** (`github.com/spf13/cobra`). Config lives in `~/.config/agentcity/config.yaml` (scan roots, default port, auth token path).

| Command | Flags | Behavior |
| :--- | :--- | :--- |
| `agentcity init [path]` | `--name`, `--hooks`, `--force` | Opts **any folder** (git or non-git) into AgentCity by creating `.agentcity/city.json` with initial districts, rename-stable building IDs, and schema reference. Adds `.agentcity/state.json`, `.agentcity/cache.db`, and `.agentcity/reports/` to `.gitignore` if applicable. `--hooks` detects installed/configured coding agents and writes hook configs for **every detected agent** (Agent Plugins 1.1 portable `hooks.json`, native fallbacks where needed, and the Claude Code `.claude/settings.json` HTTP adapter). |
| `agentcity scan` (alias `list`) | `--roots <dirs>`, `--json` | Scans configured root directories for folders containing `.agentcity/city.json`. **Default scan roots skip large personal folders** (`~/Documents`, `~/Downloads`, `~/Desktop`, `~/Library`) unless a city is explicitly initialized there. Prints discovered cities, git/non-git status, building counts, and sync state. |
| `agentcity up [path]` (alias `serve`) | `--port <int>` (default `4747`), `--open`, `--all`, `--host`, `--auto-sync` | Starts the local HTTP + WebSocket server on `127.0.0.1:4747` serving the embedded React/WebGPU app, attaches the file/test/hook watchers, and opens the browser. If port `4747` is busy, automatically falls back to the next free port (`4748`, `4749`, ...) and prints the bound URL. `--all` serves all cities found by `scan` with a city switcher. Optional `--auto-sync` debounces layout/metric syncs and flushes on commit/push. |
| `agentcity watch [path]` | `--tests <glob>`, `--hook-port <int>` | Headless watcher mode (no browser open); streams live events to stdout (`--json`) or an already-running `agentcity up` instance. Useful for CI/debugging or tmux workflows. |
| `agentcity hook [agent]` | `--port <int>` (default `4747`) | Lightweight hook handler invoked as a single executable token with args by Agent Plugins 1.1 (`agentcity hook`) and native command-hook fallbacks (e.g., `agentcity hook codex`, `agentcity hook antigravity`, `agentcity hook cursor`). Reads JSON from stdin, POSTs it to `http://127.0.0.1:<port>/hooks/{agent}`, and exits immediately with status 0 (even if `agentcity up` is not running) so it never slows the agent. |
| `agentcity test -- <cmd...>` | `--report-dir <dir>` | Optional convenience wrapper around `vitest`, `jest`, `pytest`, or `go test` that injects the appropriate JSON/JUnit reporter flags into `.agentcity/reports/` so AgentCity immediately ingests pass/fail results into `.agentcity/state.json`. |
| `agentcity replan [path]` | `--compact`, `--dry-run`, `--preserve-pinned` | Explicitly reclaims empty lots left by deleted or moved files and repacks fragmented districts. **Never runs automatically** — honors manual overrides and pinned landmarks. |
| `agentcity login` | `--host <url>` | Runs the **GitHub OAuth device flow**: opens the browser to GitHub's device page with a short code, prints the URL and code on headless/SSH machines, exchanges the result for an AgentCity session token, and stores it in the OS keychain (encrypted file fallback). |
| `agentcity sync [path]` | `--all`, `--dry-run` | Opt-in sync to the remote Go backend (`POST /v1/cities` on first sync, writing the server-issued `cityId` back into `.agentcity/city.json`; `GET /head` + JSON Patch `PATCH /v1/cities/{id}` thereafter). Works for both git repos (using `HEAD`-committed files) and non-git folders (using scanned code/text files, synced as `self_reported`). Queues locally when offline and merges cleanly on `409 Conflict`. Never uploads source code. |
| `agentcity logout` | — | Revokes and deletes local backend session credentials. Local viewing remains unaffected. |
| `agentcity doctor` | `--verbose` | Checks environment health: optional git version, `fsnotify` / `inotify` watcher limits (Linux `max_user_watches`), detected agent hook wiring (Agent Plugins 1.1, Claude Code, Codex trust, Antigravity, Grok Build/Cursor), port availability, and backend connectivity. |

---

## 6. Data Model: `city.json` & Runtime `state.json`

### Strict Storage Rule for `.agentcity/city.json`
`.agentcity/city.json` (validated against `schemas/city.schema.json`; **JSONC/YAML** supported for user-edited override files such as `.agentcity/overrides.yaml`) stores **ONLY**:
1. Optional server-issued `cityId` (written back into `city.json` on first `agentcity sync`, linking local and remote; omitted until synced)
2. District bounds
3. Building positions and footprints
4. Rename-stable building IDs (survive `git mv`, same-folder renames, and cross-folder moves — IDs **never change on a move**, only `districtId`, `path`, and `pos`, keeping diffs small and reviewable)
5. Manual overrides (pinned buildings, landmarks, district names, colors, hidden folders)

**Height, test status, and agent activity are NEVER stored in `city.json`** — height is always recomputed from the folder/repo, and runtime test state lives in `.agentcity/state.json`.

### Example `.agentcity/city.json`

```json
{
  "$schema": "https://agentcity.dev/schemas/city.v1.schema.json",
  "version": 1,
  "cityId": "cty_01jgz8x9q2w4m6n8p0r2s4t6",
  "name": "agentcity",
  "grid": {
    "unit": 1,
    "roadWidth": 2
  },
  "districts": [
    {
      "id": "dst_internal_layout",
      "path": "internal/layout",
      "bounds": { "x": 0, "z": 0, "w": 24, "d": 20 },
      "spareLots": [
        { "x": 18, "z": 12, "w": 4, "d": 4 },
        { "x": 20, "z": 16, "w": 4, "d": 4 }
      ]
    }
  ],
  "buildings": [
    {
      "id": "b_7f3a9c",
      "path": "internal/layout/packer.go",
      "districtId": "dst_internal_layout",
      "pos": { "x": 4, "z": 4 },
      "footprint": { "w": 3, "d": 3 },
      "lotStatus": "occupied"
    },
    {
      "id": "b_4a8b1d",
      "path": null,
      "previousPath": "internal/layout/legacy.go",
      "districtId": "dst_internal_layout",
      "pos": { "x": 10, "z": 4 },
      "footprint": { "w": 2, "d": 2 },
      "lotStatus": "empty"
    }
  ],
  "overrides": {
    "pinnedBuildings": ["b_7f3a9c"],
    "landmarks": {
      "b_7f3a9c": { "label": "Layout Core", "style": "monument" }
    },
    "districts": {
      "dst_internal_layout": { "displayName": "Zoning Office", "accentColor": "#38bdf8" }
    },
    "hiddenFolders": ["vendor", "dist", "node_modules", ".git"]
  }
}
```

*Note on overrides:* Teams can keep `city.json` machine-managed and put hand-crafted overrides in `.agentcity/overrides.jsonc` or `.agentcity/overrides.yaml`. Overrides are merged at load time and **always win** over computed defaults.

### Runtime Test State: `.agentcity/state.json` (Git-Ignored)
Test state **never** goes in `.agentcity/city.json`. Instead, it lives in `.agentcity/state.json`, which is:
- **Git-ignored** and **safe to delete** at any time (rebuilt automatically from test reports).
- **Backed by SQLite (`.agentcity/cache.db`)** on huge monorepos to avoid rewriting a large JSON file on every partial test run.
- **Keyed by rename-stable building ID**, so test history stays attached across file renames and moves.

```json
{
  "version": 1,
  "buildings": {
    "b_7f3a9c": {
      "test": {
        "status": "pass",
        "previous": "fail",
        "failing": [],
        "lastRunAt": "2026-12-30T05:44:10Z",
        "source": "vitest",
        "staleSinceEdit": false
      }
    }
  }
}
```

- **`status` values:** `"pass"`, `"fail"`, or `"unknown"` (`"unknown"` means no tests map to the file).
- **`previous`:** Prior status before the most recent run, driving transition animations (e.g., `fail` → `pass` extinguish vs. `pass` → `fail` ignition).
- **Partial test runs:** Updating `.agentcity/state.json` from a partial test run touches **only** the buildings whose tests actually ran; every other building keeps its last recorded status.
- **Staleness (`staleSinceEdit`):** Editing a file after its `lastRunAt` timestamp flips `staleSinceEdit` to `true` until a subsequent test run covering that building completes.

---

## 7. File Discovery, Layout Algorithm & File Move Rules

### File Discovery (Git Optional)
Any folder containing `.agentcity/city.json` is a valid city:
- **Without git (filesystem scan):** The CLI walks the directory respecting:
  1. `.gitignore` (if present),
  2. `.agentcityignore` (AgentCity-specific ignore rules, gitignore syntax),
  3. Built-in default ignores: `node_modules`, `vendor`, `build`, `dist`, `out`, hidden directories (`.git`, `.next`, `.cache`, etc.), lockfiles, and generated files.
- **Code & text files only:** Documents and binaries **never become buildings** — PDF, Word/Office docs, spreadsheets, images, video, audio, archives, and other binaries are skipped using **file extension lists plus a binary sniff** (NUL-byte / non-UTF-8 check on the opening bytes).
- **Content hashing:** The CLI computes its own fast content hash (**SHA-256 or BLAKE3**) per file in place of git blob SHAs. This hash drives rename/move pairing, rename-stable IDs, duplicate detection, and sync.
- **With git (enhanced mode):** When `.git` is present, the CLI additionally leverages `git ls-files`, `git diff -M` rename detection, `HEAD`-committed counts for sync, live git diffs, and later Phase 5 GitHub App verification.

### Core Layout Invariants
The layout engine prioritizes **spatial stability** over mathematically optimal packing so developers recognize their codebase at a glance across weeks of work.

1. **Place once, never reshuffle:** Once a building receives `(x, z)` coordinates, it never moves during normal scans or live edits.
2. **Spare lots & outward growth:** Each district reserves a configurable buffer of spare lots (e.g., 20–30% capacity). New files claim the nearest fitting spare lot; when a district fills up, it expands outward along its outer perimeter edge without shifting existing buildings or neighboring districts (roads widen or new annex blocks spawn at the outer city ring if boxed in).
3. **Deterministic styles from stable ID:** Architectural style (roof type, window pattern, facade accent) is computed from `fnv1a64(building.id)` — hashing the **original rename-stable ID rather than the current file path** — so a building keeps its visual identity across renames and cross-folder moves without storing style metadata in `city.json`.
4. **Deleted files leave empty lots:** Deleting a file transitions `lotStatus` to `"empty"` (rendered as a cleared construction lot / grass patch) until the developer explicitly runs `agentcity replan`.
5. **Manual overrides always win:** Pinned coordinates, landmarks, custom district names, colors, and hidden folders take precedence over automated layout decisions.
6. **Large monorepo scaling:** Repos above a threshold (e.g., >10,000 tracked files) maintain an internal **SQLite cache** (`.agentcity/cache.db`) for fast incremental queries and runtime test state, exporting a clean `.agentcity/city.json` snapshot on demand or sync.

### File Moves & Renames (Decided)

| Scenario | Layout Behavior | `city.json` Diff |
| :--- | :--- | :--- |
| **Cross-folder move** | Building relocates to the target district, keeping its rename-stable ID, ID-hashed architectural style, and history (including `state.json` test state). Claims the next spare lot at the new district's outer edge; old lot becomes `"empty"` until `agentcity replan`. Nothing else reshuffles. | Same `id`; only `districtId`, `path`, and `pos` change (plus old lot marked empty). Small, reviewable diff. |
| **Same-folder rename** | Building stays on its existing lot; only its label (`path`) updates. | Same `id`, `districtId`, `pos`; only `path` changes. |
| **Pinned building moved** | Override wins: building stays on its pinned lot and district, with a small badge/marker indicating its folder changed on disk. | `path` updates; `districtId` and `pos` remain pinned. |

### Move Detection Pipeline
Because `fsnotify` emits `Rename` (old path) and `Create` (new path) as separate unlinked events:
1. **Live watcher pairing (`fsnotify`):** The CLI holds each `Rename` event in a pending buffer for **~500 ms** and pairs it with an incoming `Create` event that has a **matching content hash (SHA-256 / BLAKE3)** (or **same inode** via `stat` on macOS/Linux). Paired events emit `building.moved` (or label rename if same folder); unpaired `Rename` becomes `building.deleted`, and unpaired `Create` becomes `building.created`.
2. **Agent hook hints:** Pre/Post tool hooks showing `mv`, `git mv`, Agent Plugins 1.1 `file.modify` (`move`), or Codex `apply_patch` `*** Move to:` lines provide immediate move hints before `fsnotify` even finishes its 500 ms window.
3. **Offline reconciliation on load & sync:** In git repos, `git diff -M` reconciles offline moves/renames; in non-git folders, content-hash matching pairs deleted and newly appeared files with identical hashes.

---

## 8. Metrics Computation & Anti-Inflation

### LOC & Footprint Rules
Use a fast Go lexer/scanner modeled on **`scc` / `gocloc`** (either embedding `boyter/scc/v3` packages directly or implementing a slimmed-down equivalent in `internal/metrics`) to compute metrics in parallel across CPU cores.

- **Height (Real LOC):** Count only **code lines** on qualifying code/text files. Explicitly skip:
  - Blank lines
  - Single-line and block comments
  - Generated files (header markers like `Code generated ... DO NOT EDIT`, `.pb.go`, `*.min.js`, etc.)
  - Vendored & build directories (`vendor/`, `third_party/`, `node_modules/`, `build/`, `dist/`, `out/`)
  - Lockfiles (`package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`, `go.sum`, `Cargo.lock`, `poetry.lock`)
  - Documents and binaries (PDF, Office docs, spreadsheets, images, audio, video, archives, and anything failing the binary sniff)
  - Exact duplicate files (detected via SHA-256 / BLAKE3 content hash; duplicates are flagged and excluded from total LOC)
- **Color:** Mapped from detected programming language (Go = cyan, TypeScript = blue, Rust = rust-orange, Python = yellow/green, etc.).
- **Footprint:** Derived from clamped file size or function/method count (e.g., `clamp(ceil(sqrt(funcCount)), 1, 6)` grid units), capped to reality so a single file cannot claim a massive city block.

### Anti-Inflation Rules (Local & Synced)
1. **`city.json` never controls size:** Height is always computed fresh from disk/repo files; `footprint` in `city.json` is capped to the actual metric-derived max footprint on load.
2. **Tracked file-set reconciliation on load:** Every load reconciles `city.json` against the **tracked file set** — `git ls-files` when git exists, otherwise the **scanned and ignore-filtered code/text file set**:
   - Fake or non-existent buildings in `city.json` are **dropped**.
   - Missing tracked files are **added back** into spare lots.
3. **v1 Remote Sync (self-reported) vs. Later Verification (Phase 5):**
   - **v1:** The CLI computes LOC locally using `internal/metrics` — counting committed files at `HEAD` when git exists (uncommitted edits stay local-only) or the scanned code/text set for non-git folders — and sends per-file `loc`, `language`, `tier`, `bytes`, and content/blob hash (`blobSha`). The backend stores them with `verification: "self_reported"`, enforces sanity checks (LOC-vs-bytes ratio, caps on absurd values, valid relative paths, rate limits), displays a **self-reported badge**, and keeps leaderboards off or explicitly labeled self-reported. Non-git cities always sync as `self_reported`.
   - **Later (Phase 5 — deprioritized Dec 30):** For git repos hosted on GitHub, the GitHub App and server-side sandbox recount (shallow clone at `commitSha`, same `internal/metrics` package, delete after) upgrade cities to `verification: "verified"` using the stored `blobSha`s with zero data-model changes, adding Ed25519 layout signing and verified leaderboards.
4. **Holistic leaderboard rankings (when enabled):** Rankings do not reward raw LOC alone; they can weight real LOC alongside **commits, active contributors, and test presence/pass rates**.

---

## 9. Live Event Protocol & Multi-Agent Hook Support

The local Go server exposes a WebSocket endpoint (`ws://127.0.0.1:4747/ws`) pushing structured JSON events to the browser, plus a unified hook ingestion endpoint (`POST http://127.0.0.1:4747/hooks/{agent}`) that normalizes all hook payloads into `agent.intent {file, sessionId}`, `agent.edited`, and `agent.idle`.

### Local Live Layer (Go)
- **File watching (`fsnotify`):** Custom recursive watcher (registers newly created subdirectories, respects `.gitignore` / `.agentcityignore` / default ignores, handles atomic-save quirks from Vim/VS Code/Cursor) with a 75–150 ms per-file debounce window and the **500 ms `Rename`/`Create` pairing buffer** (matching SHA-256/BLAKE3 content hash or inode on macOS/Linux) for move detection. Replaces Node's `chokidar` from the earlier concept. **`fsnotify` stays the universal fallback for agents without hooks** and confirms all real on-disk changes. Whenever a watched file is modified after its `lastRunAt` in `.agentcity/state.json`, the watcher sets `staleSinceEdit: true` on that building's runtime test state and broadcasts the update.
- **Git-aware diffing (when git is present):** Computes incremental unified diffs for modified files so clicking a building displays its live diff immediately (non-git folders show file metadata/preview in the inspector).
- **Test result ingestion & partial runs:** Agent hooks only indicate that a test command ran (`PostToolUse` on `Bash` invoking `vitest`/`jest`/`pytest`); actual pass/fail status comes from watching structured test reports:
  - Vitest / Jest JSON (`vitest --reporter=json`, `jest --json`)
  - Pytest / Go / generic JUnit XML (`pytest --junitxml=...`, `gotestsum --junitfile=...`)
  - Optional `agentcity test -- <cmd>` wraps the runner and injects the reporter flags automatically.
  - Maps test cases back to source buildings via **naming conventions** (`foo.test.ts` → `foo.ts`, `packer_test.go` → `packer.go`) and **coverage maps** when available; unmapped files remain `"unknown"`.
  - **Partial-run merge:** On each report write, the ingestor updates `.agentcity/state.json` (or SQLite cache) **only** for the buildings whose tests actually ran — setting `previous` to the prior `status`, resetting `staleSinceEdit: false`, updating `failing` and `lastRunAt`, and emitting `building.test {id, status, previous}`. Untested buildings keep their previous status untouched.

### Multi-Agent Hook Support

#### Primary Path: Agent Plugins 1.1 Portable Hooks Standard
Ship **one canonical AgentCity plugin** implementing the **Agent Plugins 1.1 portable hooks standard** (released Dec 16, 2026):
- **Manifest:** Root `hooks.json` subscribing to `SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, and `Stop`.
- **Tool matching:** Uses the normalized **`file.modify`** tool profile covering `edit`, `write`, `delete`, and `move` across compliant agents without per-agent tool-name boilerplate.
- **Handler:** Invokes the Go binary `agentcity hook` as a single executable token with args; handlers receive JSON on stdin and POST normalized events to `http://127.0.0.1:4747/hooks/portable`.
- **Coverage:** One plugin covers **Codex**, **GitHub Copilot**, **Google Antigravity**, **Grok Build (formerly Cursor)**, and **Kiro**.

#### Exception: Claude Code (Dedicated Native HTTP Adapter)
**Claude Code is not on the Agent Plugins 1.1 list**, so it requires its own dedicated adapter in `.claude/settings.json`:
- **Transport:** Native `type: "http"` handler POSTing directly to `http://127.0.0.1:4747/hooks/claude` (no subprocess shim required).
- **Matchers & payload:** `PreToolUse` with matcher `Edit|Write` receives JSON containing `tool_name`, `tool_input.file_path`, `session_id`, and `cwd`; `PostToolUse` (`Edit|Write|Bash`) and `Stop` complete the lifecycle.
- **Animation mapping:** `PreToolUse` → worker walks + crane starts; `PostToolUse` → floor added + crane stops; `Stop` → worker goes idle.

#### Native Fallbacks Per Agent
When an environment does not yet load Agent Plugins 1.1 (or for standalone local installs), `agentcity init --hooks` writes native hook configs for **every detected agent**:

| Agent | Native Config Location | Transport / Handler | Events, Matchers & Path Extraction |
| :--- | :--- | :--- | :--- |
| **Codex** | `.codex/hooks.json` or `~/.codex/hooks.json` *(project hooks load only when trusted)* | `command` (`"async": true`) running `agentcity hook codex` *(no `http` handler)* | `PreToolUse` / `PostToolUse` / `Stop`; edits use `apply_patch` (matcher can also use `Edit\|Write`). Parses `*** Update File:`, `*** Add File:`, `*** Delete File:`, and `*** Move to:` lines. |
| **Google Antigravity** | `.agents/hooks.json` or `~/.gemini/config/hooks.json` *(works across app, CLI, and IDE extensions)* | `command` running `agentcity hook antigravity` | `PreToolUse` / `PostToolUse` match tool names like `write_to_file` and `replace_file_content`, extracting `TargetFile` from tool args. |
| **Grok Build (formerly Cursor)** | `.cursor/hooks.json` or `~/.cursor/hooks.json` (`version: 1`) | `command` handlers only (`agentcity hook cursor`) | `preToolUse` uses matcher `Write\|Edit\|Delete`; `afterFileEdit` provides `file_path` directly. |
| **Claude Code** *(exception — no Plugins 1.1)* | `.claude/settings.json` | Native `type: "http"` → `http://127.0.0.1:4747/hooks/claude` | `PreToolUse` (`Edit\|Write`), `PostToolUse` (`Edit\|Write\|Bash`), `Stop`; reads `tool_name`, `tool_input.file_path`, `session_id`, `cwd`. |

*Universal fallback:* Any hookless agent (or manual editing) still triggers live floor animations, moves, staleness updates, and diffs via the Go `fsnotify` watcher.

### WebSocket Event Types

| Event Type | Direction | Payload Highlights | Visual Effect |
| :--- | :--- | :--- | :--- |
| `city.snapshot` | Server → Client | Full reconciled districts, buildings, live heights, colors, and runtime test states from `state.json` | Initial city render / full resync |
| `agent.intent` | Server → Client | `{ file, buildingId, sessionId, agent, tool }` (from `PreToolUse`) | Worker spawns/walks along roads to target building; crane starts |
| `agent.edited` | Server → Client | `{ file, buildingId, sessionId, agent }` (from `PostToolUse` / `afterFileEdit`) | Crane stops; coordinates with `building.updated` floor addition |
| `agent.idle` | Server → Client | `{ sessionId, agent }` (from `Stop`) | Worker returns to idle / parks at plaza |
| `building.updated` | Server → Client | `buildingId`, `oldLoc`, `newLoc`, `deltaLoc`, `footprint`, `diffSummary`, `staleSinceEdit` | Floors animate up/down; if `staleSinceEdit: true`, flag fades or fire smolders |
| `building.created` | Server → Client | New `building` object + assigned lot `(x, z)` | Foundation + crane raises new building |
| `building.moved` | Server → Client | `{ id, fromDistrict, toDistrict, fromLot, toLot }` | Worker carries the building across to the new district; old lot becomes empty |
| `building.deleted` | Server → Client | `buildingId`, `lotStatus: "empty"` | Building demolishes into empty lot |
| `building.test` | Server → Client | `{ id, status, previous }` *(plus optional `failing`, `source`, `staleSinceEdit: false`)* | `fail` → `pass`: extinguish animation (fire dies down, smoke clears) then crane flag rises; `pass` → `fail`: fire ignites; `unknown`: neutral |
| `diff.request` / `diff.response` | Client ↔ Server | `buildingId` ↔ unified diff hunks + file metadata | Opens slide-over diff drawer on building click |
| `presence.state` | Backend → Client | `userId`, `avatar`, `pos`, `focusedBuildingId` (Phase 4 multiplayer) | Teammate avatars move/inspect buildings in shared city |

*Multiplayer transport note:* Local single-player uses the Go CLI's local WebSocket server. Shared multiplayer cities (Phase 4) use WebSockets on the Go backend backed by **Redis pub/sub** (replacing PartyKit from the earlier concept so the entire stack stays Go + MongoDB + Redis).

---

## 10. Frontend Rendering Plan

### Stack Correction & Recommendation
- **Correction from earlier call:** **TresJS** was mentioned on the call, but TresJS is a **Vue** wrapper around three.js — it is neither React nor a native WebGPU engine.
- **Recommended stack:** **React 19 + `@react-three/fiber` (R3F) + Three.js `WebGPURenderer` (`three/webgpu`)** as the preferred Phase 1 renderer, paired with a **first-class WebGL 2.0 Miniature Metropolis render path in Phase 2** on the local server (`agentcity up`).
  - WebGPU is used whenever supported; when WebGPU is unavailable or disabled, Phase 2's WebGL 2.0 path renders the same Miniature Metropolis scene with documented equivalents or graceful approximations for WebGPU-only effects (no silent drops; see `/AgentCity/AgentCity-Design-Integration-Plan.md` §4.8).
  - Keeps UI (diff drawer, city switcher, inspector) and 3D scene state unified in React + TypeScript.
- **Alternative to keep in mind:** **Babylon.js** has mature, production-hardened WebGPU support if the team ever decides to leave the React/Three.js ecosystem.

### Rendering Architecture for Scale
- **Instanced Meshes (`InstancedMesh`):** All building bodies, rooftops, and road tiles are batched into instanced draw calls (per-instance color, transform, height scale, and shader attributes for fire/smolder/highlight states) so 5,000+ buildings render in a handful of draw calls.
- **District-Level LOD:** When zoomed out past a camera distance threshold, individual buildings in a district collapse into merged **district silhouette blocks** (aggregated height/color massing) to maintain 60 FPS on massive monorepos.
- **Live Effects:**
  - Crisp orthographic or low-FOV perspective camera with orbit/pan/zoom and "follow active agent" camera mode (great for Claudebender X demos).
  - **Worker agent:** Pathfinds along district roads to the target lot (`agent.intent`), starts a crane, stacks floors on `building.updated` / `agent.edited`, carries a building across districts on `building.moved`, and returns to idle on `agent.idle`.
  - **Pinned-moved marker:** Small roof/lot indicator on pinned buildings whose underlying file moved folders on disk.
  - **Test state & transitions (`building.test {id, status, previous}`):**
    - **`pass` → `fail` (or `unknown` → `fail`):** GPU particle / billboard fire ignites on the rooftop with rising smoke.
    - **`fail` → `pass`:** Plays an **extinguish animation** (flames die down, smoke clears) and then raises the green crane flag atop the building.
    - **`unknown` → `pass`:** Raises the green crane flag directly.
    - **Stale test state (`staleSinceEdit: true`):** Renders a **faded crane flag** (for previously passing buildings) or a **low smoldering fire** (for previously failing buildings) until tests run again.
  - **Click-to-diff:** Raycast picking resolves `instanceId -> buildingId`, requests `diff.request` over WS, and opens a syntax-highlighted diff drawer.

*(For the high-fidelity Miniature Metropolis visual specification, building kit, road graph, and animation queue, see `/AgentCity/AgentCity-Design-Integration-Plan.md`.)*

---

## 11. Remote Backend: Storage & Sync (v1)

### 11.1 Two Separate Servers
- **Local server (inside `agentcity` binary):** `agentcity up` runs an embedded HTTP + WebSocket server on `127.0.0.1:4747` (auto-fallback if busy). It serves the embedded React frontend, WebSocket live events, the `/hooks/{agent}` receiver, and the `fsnotify`/test watcher. It never talks to the internet by default.
- **Remote Go backend (`cmd/server`):** A separate hosted service sharing `internal/` packages with the CLI. It is **only** contacted when the user explicitly opts in via `agentcity login` and `agentcity sync`.

### 11.2 Multi-User Model, MongoDB Schema & Redis Pub/Sub
- **Authentication & public identity (`agentcity login`):** Uses the **GitHub OAuth device flow**. The CLI opens the browser to GitHub's device verification page with a short code, prints the URL and code for headless/SSH sessions, exchanges the authorization for an AgentCity session token, and stores it in the OS keychain. The user's **GitHub username and avatar** serve as their public identity.
- **Flat ID-linked MongoDB collections (no per-user subcollections):** Documents link by ID: `users._id` → `cities.ownerId` → `buildings.cityId` (likewise `metrics.cityId` and `city_versions.cityId`).
- **Authorization:** Every write checks that the authenticated user is the city's `ownerId` or an authorized entry in `members`. Teammates (later) are stored as a `members: [{ userId, role }]` array on the `cities` document.
- **City identity & optional `repo`:** City identity is a **server-issued `cityId`** created on first sync and written back into `.agentcity/city.json` to link local and remote. `repo` is **optional** (`null` for non-git folders); when a git remote exists, it is stored **normalized** (no credentials, no `.git` suffix) for repo links, duplicate detection, and later GitHub App verification. Synced cities default to **`visibility: "private"`**.

| Collection | Indexes | Purpose |
| :--- | :--- | :--- |
| `users` | `{ githubId: 1 }` unique | GitHub OAuth identity, username/avatar, CLI device tokens |
| `cities` | `{ ownerId: 1 }` | One doc per synced folder/repo (with optional `repo`, `visibility`, `members[]`) |
| `buildings` | `{ cityId: 1, buildingId: 1 }` unique | One doc per building so huge monorepos stay under MongoDB's 16 MB doc limit |
| `metrics` | `{ cityId: 1, commitSha: 1, buildingId: 1 }` | Per-file metrics (`loc`, `language`, `tier`, `bytes`, `blobSha`/content hash) |
| `city_versions` | `{ cityId: 1, version: -1 }` | Layout history for rollback and time-lapse |

- **Redis pub/sub:** Fan-out for live multiplayer presence (`presence.state` avatars, camera/building focus) over `/v1/cities/{id}/ws` without writing ephemeral cursor state to MongoDB.

#### Example MongoDB Documents

**`users`:**
```json
{
  "_id": "usr_01jgza1k8m2n4p6q8r0s",
  "githubId": 91827364,
  "username": "claudebender",
  "avatarUrl": "https://avatars.githubusercontent.com/u/91827364",
  "deviceTokens": [{ "tokenHash": "sha256:...", "label": "macbook-pro", "createdAt": "2026-12-30T05:30:00Z" }]
}
```

**`cities`:**
```json
{
  "_id": "cty_01jgz8x9q2w4m6n8p0r2s4t6",
  "ownerId": "usr_01jgza1k8m2n4p6q8r0s",
  "members": [{ "userId": "usr_01jgzb9x3k5m7n9p1q3r", "role": "editor" }],
  "name": "agentcity",
  "repo": { "provider": "github", "remoteUrl": "https://github.com/claudebender/agentcity", "defaultBranch": "main" },
  "version": 12,
  "layoutHash": "blake3:8f4e2c...",
  "commitSha": "a1b2c3d4e5f6...",
  "visibility": "private",
  "districts": [{ "id": "dst_internal_layout", "path": "internal/layout", "bounds": { "x": 0, "z": 0, "w": 24, "d": 20 } }],
  "overrides": { "pinnedBuildings": ["b_7f3a9c"] },
  "verification": "self_reported",
  "updatedAt": "2026-12-30T06:30:00Z"
}
```
*(For a non-git folder, `"repo": null` and `"commitSha": null`.)*

**`buildings`:**
```json
{
  "cityId": "cty_01jgz8x9q2w4m6n8p0r2s4t6",
  "buildingId": "b_7f3a9c",
  "path": "internal/layout/packer.go",
  "districtId": "dst_internal_layout",
  "lot": { "x": 4, "z": 4 },
  "footprint": { "w": 3, "d": 3 },
  "kitVariant": 4
}
```

### 11.3 Sync Protocol
- **First sync:** `POST /v1/cities` uploads the full **gzipped `city.json`** plus per-file metrics, optional normalized git remote, and `HEAD` SHA (if git). Server creates the city with `visibility: "private"` and returns the server-issued `cityId`, which the CLI writes back into `.agentcity/city.json`.
- **Incremental sync:**
  1. CLI calls `GET /v1/cities/{id}/head`, which returns `{ version, layoutHash }`.
  2. If `layoutHash` (or `commitSha`) differs, the CLI sends `PATCH /v1/cities/{id}` containing a **JSON Patch (RFC 6902)** against `baseVersion` plus only the changed building metrics.
- **Conflict resolution:** A stale `baseVersion` returns **`409 Conflict`**. The CLI pulls the remote city, performs a deterministic merge (**manual overrides win; new buildings claim spare lots**), and retries the `PATCH`.
- **Auto-sync & offline resilience:**
  - Optional auto-sync while `agentcity up` runs: debounced a few seconds after layout or metric changes, plus triggered on `git commit` or `git push`.
  - When offline, pending syncs queue locally and flush automatically on reconnect.
- **Source code is never uploaded:** Sync transmits layout coordinates, IDs, paths, and numeric/hash metrics only — never file contents or uncommitted diffs.

### 11.4 v1 Self-Reported Line Counts & Sanity Checks
In v1, line counts are **self-reported** by the CLI:
- The CLI computes LOC locally with the shared `internal/metrics` package — counting **only files committed at `HEAD`** in git repos (uncommitted edits appear only in the local city) or the scanned, ignore-filtered code/text set for non-git folders — and uploads per-file `loc`, `language`, `tier`, `bytes`, and git `blobSha` / content hash.
- The server stores incoming cities with `verification: "self_reported"` and enforces server-side sanity checks before accepting writes:
  - Plausible **LOC-to-bytes ratio** per file
  - Hard **caps on absurd values** (LOC, building count, footprint)
  - Path validation (must look like valid relative paths; no traversal or control chars)
  - Per-user and per-city **rate limits**
- Self-reported cities display a **self-reported badge** in the web UI; public leaderboards are **off or explicitly labeled self-reported** in v1.

### 11.5 Later: GitHub App & Server-Side Verification (Deprioritized Dec 30)
Deprioritized by Fortune on Dec 30 to a later phase (Phase 5) so v1 ships faster:
- **GitHub App + sandbox recount (git repos with a GitHub remote):** Shallow-clones the repo at `commitSha` inside an ephemeral sandbox, runs the exact same `internal/metrics` package, compares against stored `blobSha`s, and deletes the clone immediately afterward — upgrading the city from `self_reported` to **`verified` with zero data-model changes**.
- **Ed25519 layout signing:** Ships alongside server-side verification to cryptographically sign verified layouts and commit SHAs.
- **Push webhooks:** Keeps online shared cities up to date automatically while the developer's laptop is closed.
- **PR overlays & Data Bots:** PR "construction-zone" overlays and scheduled OSS repo Data Bots for verified public leaderboards.

---

## 12. Security & Privacy

- **Local-first guarantee:** `agentcity init`, `scan`, `up`, `watch`, and `hook` make **zero outbound network requests** (no telemetry without explicit opt-in).
- **Localhost binding:** Local server binds strictly to `127.0.0.1` by default (never `0.0.0.0` unless explicitly passed via `--host`), with WebSocket `Origin` header validation to prevent cross-site localhost hijacking.
- **No source code uploaded on sync:** `agentcity sync` only transmits `city.json` (paths, coordinates, IDs), optional normalized remote metadata (credentials stripped), and numeric/hash metrics — never raw file contents, uncommitted diffs, or local `state.json`.
- **Private by default & owner/member AuthZ:** Synced cities default to `visibility: "private"`, and every remote write verifies the caller is `ownerId` or an entry in `members`. In Phase 5, private git repos are only verified on the server if the user explicitly grants the GitHub App access.
- **Secrets hygiene:** `.agentcity/city.json` contains no tokens, emails, or environment variables; CLI tokens live in the OS keychain (`~/.config/agentcity/` fallback with `0600` permissions).

---

## 13. Performance Targets

| Metric | Target | Notes |
| :--- | :--- | :--- |
| **CLI cold start (`agentcity up`)** | `< 300 ms` (medium project, ~1,000 files) | Parallel `git ls-files` / FS walker + `internal/metrics` worker pool |
| **Initial scan (large monorepo, 25,000 files)** | `< 3 s` cold / `< 400 ms` warm (SQLite cache) | Incremental mtime + content hash / git index stat checks |
| **File edit → browser floor animation** | `< 150 ms` end-to-end | 75 ms `fsnotify` debounce + WS push |
| **File move detection (`Rename` + `Create`)** | `≤ 500 ms` pairing window | Instant when paired early by hash/inode or agent hook hint |
| **Agent hook intent → worker starts walking** | `< 50 ms` | Direct `POST /hooks/claude` or async `agentcity hook [agent]` |
| **3D Viewport FPS (5,000 buildings)** | `60 FPS` (WebGPU) / `≥ 45 FPS` (WebGL2 fallback) | `InstancedMesh` + district LOD when zoomed out |
| **Binary size (static Go + embedded React)** | `< 25 MB` uncompressed | Gzipped embedded assets via `//go:embed` |

---

## 14. Milestones (Aligned with Agreed Build Order)

*Observability note (Dec 30):* Structured logging via Uber Zap (`go.uber.org/zap`) in `internal/logging` with high-cardinality fields and OTLP/HTTP shipping to PostHog Logs (`/i/v1/logs`, opt-in on CLI via install/first-run consent and `agentcity telemetry on/off`, always-on for `cmd/server`) is retrofitted at the start of Phase 2 and carried through Phases 2–6.

### Phase 1: Core Engine & Local Live Demo (MVP — Built First)
*Goal: Ship a jaw-dropping local CLI + WebGPU city demo for Claudebender X launch.*
- Go monorepo scaffold (`cmd/agentcity`, `internal/city`, `internal/scanner`, `internal/layout`, `internal/metrics`, `internal/watcher`, `internal/tests`, `internal/localserver`).
- `agentcity init`, `scan` (skipping personal folders by default), `up` (port `4747` + fallback), `test`, `replan`, `doctor`.
- Git-optional scanner (`.gitignore` + `.agentcityignore` + default ignores + binary sniff + SHA-256/BLAKE3 content hashing; enhanced with `git ls-files` / `git diff -M` when git exists).
- Deterministic layout algorithm with spare lots, ID-hashed styles, cross-folder move & rename handling (`fsnotify` 500 ms hash/inode pairing), empty lots, and anti-inflation tracked-file reconciliation.
- Runtime test-state engine (`.agentcity/state.json`, git-ignored, SQLite fallback for huge repos) supporting partial test runs, `staleSinceEdit` tracking, and `building.test {id, status, previous}` events.
- Embedded React + R3F + `three/webgpu` (WebGPU path) renderer with instanced Miniature Metropolis buildings, worker carry-move animation, click-to-diff drawer, live `fsnotify` floor growth, fire ignition, fail→pass extinguish + crane flag, and stale faded-flag / smoldering-fire states.
- GoReleaser pipeline + Homebrew tap + curl installer.

### Phase 2: Logging Foundation & Full WebGL 2.0 Miniature Metropolis Renderer (Local Server)
*Goal: Retrofit structured Zap/PostHog observability with opt-in CLI telemetry consent and deliver a first-class WebGL 2.0 render path for Miniature Metropolis on `agentcity up`.*
- **Repo rules, linting & CodeRabbit (`NEW-2.00`, delivered early against `main`):** Root `AGENTS.md` + `CLAUDE.md` git symlink, `.coderabbit.yaml` (`base_branches: [".*"]`, `drafts: false`), strict frontend ESLint/TS/Prettier (`react-hooks/error-boundaries`, `react/no-array-index-key`, `noUncheckedIndexedAccess`), and Go `golangci-lint` (including `forbidigo`) enforced in CI.
- **Logging foundation:** `internal/logging` (Uber Zap + `otelzap` + `otlploghttp` → PostHog `/i/v1/logs`, rotating local log file for `doctor`, Phase 1 retrofit) + install-time/first-run CLI telemetry consent prompt and `agentcity telemetry on/off/status`.
- **WebGL 2.0 deliverables:** Full WebGL 2.0 pipeline parity for the Miniature Metropolis scene (bevelled building kit, procedural facades, tilt-shift approximation, cranes, work trucks, random-default weather, parks, water, and fire/extinguish/flag test visuals), HUD renderer badge (`WebGPU` vs. `WebGL2`), `?renderer=webgl2` test flag, and documented WebGL 2.0 equivalents/approximations for every WebGPU-only effect (no silent drops; see `/AgentCity/AgentCity-Design-Integration-Plan.md` §4.8).
- **Acceptance criteria:** Demo city renders accurately in a browser with WebGPU disabled, meets the ≥ 45 FPS target on the 5,000-building benchmark, displays the `WebGL2` HUD badge, and ships Phase 2 structured logs to PostHog Logs.

### Phase 3: Multi-Agent Hooks & Live Construction (Agent Plugins 1.1 + Claude Code + Native Fallbacks)
*Goal: Real-time agent intent across every major coding agent — worker walks to the file and starts the crane BEFORE the edit lands.*
- Unified `POST /hooks/{agent}` endpoint normalizing into `agent.intent`, `agent.edited`, and `agent.idle`.
- Primary **Agent Plugins 1.1** plugin (`hooks.json` with `file.modify` invoking `agentcity hook`) covering Codex, GitHub Copilot, Google Antigravity, Grok Build (formerly Cursor), and Kiro.
- Dedicated **Claude Code** HTTP adapter (`.claude/settings.json` → `POST /hooks/claude`).
- Native fallback adapters (Codex `apply_patch` parser, Antigravity `TargetFile`, Grok Build/Cursor `version: 1`) written automatically by `agentcity init --hooks` for every detected agent.
- "Follow Agent" cinematic camera mode, per-building FIFO animation queue, local random-default weather & time of day, and Phase 3 Zap/PostHog observability.
- **Background auto-tracking service (`NEW-3.1`):** Per-user daemon (`launchd` LaunchAgent on macOS, `systemd` user unit on Linux, Task Scheduler logon task on Windows) registered at install/first-run, `~/.agentcity/registry.json` auto-updated by `agentcity init`/`untrack`, rate-limited project discovery, single-process multi-city watcher + local renderer + logged-in-only auto-sync (Phase 4), and `agentcity daemon status|start|stop|enable|disable`.

### Phase 4: Remote Backend, MongoDB Sync, Multiplayer & VPS Deployment (v1 Online)
*Goal: Shareable online cities and teammate avatars with zero GitHub App friction (git & non-git folders supported).*
- `cmd/server` Go backend + **MongoDB** (`users`, `cities`, `buildings`, `metrics`, `city_versions`; indexes `{ownerId:1}` and unique `{cityId:1, buildingId:1}`) + **Redis pub/sub** for live presence, with always-on server Zap/PostHog log shipping.
- GitHub OAuth device flow (`agentcity login` / `logout` with OS keychain storage, headless/SSH URL+code fallback, owner/member write AuthZ).
- Sync protocol: gzipped `POST /v1/cities` (issuing `cityId` written back to `city.json`, optional normalized `repo`, default `visibility: "private"`), `GET /v1/cities/{id}/head`, JSON Patch `PATCH /v1/cities/{id}` with `409 Conflict` merge/retry, optional debounced `--auto-sync`, and offline queue.
- Self-reported metrics (`loc`, `language`, `tier`, `bytes`, `blobSha`/content hash) with server sanity checks, rate limits, and self-reported UI badge.
- Multiplayer WebSocket presence (teammate avatars exploring shared cities) + `members: [{userId, role}]` + shared-VPS production deployment mirroring `fortune710/speaker-swarm`.

### Phase 5: Product Analytics with PostHog
*Goal: Measure end-to-end activation, renderer/platform adoption, and collaboration using PostHog with strict privacy and opt-in CLI consent.*
- Canonical event taxonomy (`cli_installed`, `city_initialized`, `city_rendered`, `renderer_selected`, `hook_installed`, `agent_session_seen`, `sync_completed`, `city_viewed`) with zero file contents/paths/PII.
- `github.com/posthog/posthog-go/v2` on `cmd/server` and opt-in CLI (sharing Phase 2's telemetry consent); `posthog-js` in `web/` with privacy-first defaults.
- CLI-to-GitHub identity stitching (`alias`/`identify`), PostHog feature flags with offline fallbacks, and activation/renderer/retention dashboards.

### Phase 6: GitHub App, Server-Side Verification & Public Leaderboards (Later — Deprioritized Dec 30)
*Goal: Cryptographically verified cities, always-fresh online repos, PR overlays, and verified leaderboards.*
- **GitHub App** + ephemeral sandbox shallow-clone recount using `internal/metrics` and stored `blobSha`s, upgrading git-backed cities from `self_reported` to `verified` with **no data-model change**.
- **Ed25519 layout signing** for verified cities.
- **Push webhooks** to keep online cities updated while laptops are offline.
- **PR construction-zone overlays**, OSS **Data Bots**, verified public leaderboards, and Phase 6 Zap/PostHog observability.

---

## 15. Open Questions

1. **WebGPU browser support & fallback UX:** `three/webgpu` falls back to WebGL2 automatically, but should we show a subtle HUD badge (`WebGPU` vs `WebGL2`) and disable heavy post-processing/particle counts on WebGL2? *(Addressed in `/AgentCity/AgentCity-Design-Integration-Plan.md` §4.8.)*
2. **Default port choice:** `4747` is proposed (uncommon, easy to remember, avoids `3000`/`5173`/`8080`). Confirm `4747` or pick another vanity port.
3. **Monetization model:** Keep local CLI 100% free & open-source (MIT/Apache-2.0) for maximum adoption and brand reach; monetize hosted private team cities, multiplayer seats, custom landmarks/themes, or GitHub App PR overlays?
4. **Multi-repo workspace view:** Should `agentcity up --all` render each discovered `.agentcity/city.json` as a separate city in a switcher, or optionally as neighboring islands in one archipelago?

---

## 16. References

- AgentCity Design & Renderer Integration Plan: `/AgentCity/AgentCity-Design-Integration-Plan.md`
- Agent Plugins 1.1 Portable Hooks (Dec 16, 2026): https://agentscamp.com/news/2026-12-17-agent-plugins-1-1-portable-hooks
- Codex Hooks Documentation: https://learn.chatgpt.com/docs/hooks
- Claude Code Hooks Guide: https://www.iconikai.com/blog/claude-code-hooks
- Google Antigravity Hooks Documentation: https://antigravity.google/docs/hooks.md
- Grok Build / Cursor Hooks Documentation: https://cursor.com/docs/hooks
