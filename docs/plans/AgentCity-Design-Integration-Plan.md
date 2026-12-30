# AgentCity — Design & Renderer Integration Plan

- **Owner:** Mark (Senior Engineering Owner), for Fortune Alebiosu (`@Claudebender`)
- **Date:** December 30, 2026
- **Status:** Engineering Design Plan v1.2 (Standalone)
- **Core Technical Plan:** `/AgentCity/AgentCity-Plan.md`
- **Original Design Source Material:** `/AgentCity/AgentCity-Design-Plan.md` (Michael, Design)
- **Visual Direction Board:** https://cursor.com/canvas/store-f854d716-6966-44d0-aa8e-6ffff37bce16/0ca9c87d-278c-4e90-a4fa-26c578206124

---

## 1. Purpose & Ownership

This document is the standalone engineering design plan for AgentCity's visual identity, high-fidelity 3D renderer, and exact integration contract with `/AgentCity/AgentCity-Plan.md`. It consolidates and operationalizes the visual direction originally drafted in `/AgentCity/AgentCity-Design-Plan.md` into concrete geometry, shader, state, event, CLI, and milestone specifications.

The core architectural boundary from `/AgentCity/AgentCity-Plan.md` remains unchanged: **the Go CLI owns all repo, layout, and test state; the browser is a pure 3D renderer** fed by `city.snapshot` and incremental WebSocket events over `ws://127.0.0.1:4747/ws`. Building updates write directly into instanced-mesh GPU buffers (matrices, tints, status flags) rather than triggering per-building React re-renders.

---

## 2. Visual Direction: Miniature Metropolis

### 2.1 Single Unified Look
**Miniature Metropolis** is AgentCity's one and only visual look: a real city rendered as a high-fidelity, tilt-shift architectural diorama built from a modular miniature building kit.

- **Reference aesthetic:** Realistic **Cities: Skylines-style aerial view** — leafy low-rise suburbs around outer districts, a central dense pale tower skyline for core modules, a winding river with bridges spanning between district rings, and crisp bright daylight under a clear teal sky with soft directional shadows.
- **Lighting & atmosphere:** Single directional sun casting soft PCF/VSM shadows, hemisphere sky fill light, screen-space ambient occlusion (SSAO/GTAO on WebGPU; contact-shadow + facade corner darkening approximation on WebGL 2.0), and subtle tilt-shift depth of field to sell the tabletop miniature scale.
- **Camera:** High three-quarter aerial default with smooth orbit, pan, and zoom, plus the **"Follow Active Agent"** cinematic camera mode for recording `@Claudebender` clips.
- **Zoomed-out LOD (map view):** Inspired by Transit Atlas / Pastel Toy Town map views — past a distance threshold, individual buildings collapse into merged miniature district blocks with aggregated massing and language color accents, while street traffic simplifies to flowing light dots along primary arterials.

### 2.2 Palettes & Procedural Facades
- **Procedural shader facades:** Window grids, floor dividers, spandrels, and subtle brick/concrete/glass variation are generated in GLSL/WGSL node shaders rather than per-building bitmap textures, keeping VRAM flat and binary embed size small.
- **Language-to-palette mapping:** The server sends a canonical **language ID** (e.g., `go`, `ts`, `tsx`, `py`, `rs`, `sql`, `md`, `json`, `other`), and the frontend maps that ID to its Miniature Metropolis architectural palette:
  - Languages appear as tasteful architectural facade tints and roof/awning accents (pale limestone/cyan-glass for Go, cool steel-blue for TypeScript, terracotta/rust-brick for Rust, warm sandstone/sage for Python, neutral cream for docs/config) so the skyline reads cohesively while keeping language boundaries immediately legible.

---

## 3. Architectural Kit, Silhouettes, Scenery & Motion

### 3.1 Building Kit & Silhouettes
Miniature Metropolis uses a modular kit of **bevelled architectural parts**, each batched as its own `InstancedMesh`:
- **Structural parts:** Plinths/bases, shopfront ground floors, repeatable window-band stories, balconies, mechanical penthouses, rooftop HVAC/water-tower units.
- **Roof archetypes:** Gable, flat parapet, terraced setback, tapered crown, and mansard.
- **Deterministic identity:** `fnv1a64(building.id)` selects the building's archetype, roof style, window rhythm, and secondary detailing. Because the hash keys off the **rename-stable building ID** (not the current path), a building keeps its architectural identity across file renames, cross-folder moves, and tier promotions.
- **Three silhouette tiers:**
  - **House / Low-rise:** Compact residential/cottage footprint with gable or flat roof, porch/yard detail, and leafy suburb feel.
  - **Mid-rise:** Perimeter-block / apartment / studio massing with shopfront base, balconies, and flat or mansard roof.
  - **Tower:** High-rise office/skyline silhouette with setback shoulders, glass curtain-wall shader bands, rooftop units, and crown detailing.

### 3.2 Street Detail, Traffic & Generated Scenery
- **Deterministic road network:** Streets, intersections, crosswalks, curbs, and lane curves are derived deterministically on the client from district bounds and `grid.roadWidth`. Arterials separate district rings; local streets grid internal blocks.
- **Ambient traffic density:** Ambient cars scale with repo size on a **capped logarithmic curve** (a handful of cars in a 50-file repo; lively avenues in a 5,000-file monorepo). Cars follow road-graph lane curves with simple headway spacing, rendered via one `InstancedMesh` per vehicle archetype (upgradable to WebGPU compute updates for huge monorepos, with a CPU/typed-array lane updater on WebGL 2.0). When zoomed out, cars transition to flowing light dots on arterial roads.
- **Work trucks vs. ambient traffic:** Agent work trucks are visually distinct from ambient traffic (larger utility/crane truck silhouette, bold session-color livery, flashing roof beacon) so **busy streets always mean a large codebase, while work trucks always mean active agents**.
- **Generated parks, water & bridges (nothing stored):**
  - Spare lots and empty lots (deleted/moved files awaiting `agentcity replan`) render deterministically from a layout seed (`fnv1a64(cityId + lotCoord)`) as **pocket parks, tree clusters, plazas, or cleared construction lots** — never dead void space.
  - Gaps between major district rings or outer city bands generate **canals/rivers with spanning bridges**.
  - Pinned landmarks (`overrides.landmarks`) can render as signature monuments or civic bridges.

### 3.3 Construction Phases, Height-Tiered Crews & Relocation
- **Construction phases tied to agent lifecycle hooks:**
  1. **Dispatched (`agent.intent` / `PreToolUse`):** Work truck in the session's hashed color drives along the road graph to the building's curbside lot; crew deploys at the height-appropriate tier.
  2. **Editing (`agent.intent` active + `building.updated`):** Crane/scaffolding activates; floors animate smoothly up or down as LOC changes; dust/spark particles emit.
  3. **Tests running (`PostToolUse` on Bash test command):** Active hammering pauses and a yellow rooftop status lamp blinks until test reports land.
  4. **Complete / Idle (`agent.edited` → `agent.idle` / `Stop`):** Crane stops, crew packs up, and the work truck departs along the road graph.
- **Height-tiered construction crews:**
  - **House / Low-rise:** Ground crew with cones, hand tools, and foundation framing.
  - **Mid-rise:** Exterior scaffolding crew with hoist lift.
  - **Tower:** Climbing mast-crane platform and high-altitude facade rig workers.
- **Relocation & rename visuals:**
  - **Cross-folder move (`building.moved`):** Work crew/heavy transport carries the building along the road graph to the next spare lot at the edge of the target district; the old lot converts to an empty/park lot until `agentcity replan`.
  - **Same-folder rename:** Building remains stationary; only its floating/inspector label updates.
  - **Pinned building moved:** Building stays on its pinned lot with a compact badge indicating its path moved to another folder on disk.
- **Test-state visuals (`building.test {id, status, previous}`):**
  - **`pass` → `fail` (or `unknown` → `fail`):** Layered flame particles ignite on the roof with rising smoke, embers, and warm light cast onto nearby surfaces.
  - **`fail` → `pass`:** Extinguish animation plays (flames die down, steam/smoke clears), followed sequentially by raising the green crane flag.
  - **`unknown` → `pass`:** Green crane flag rises directly.
  - **`staleSinceEdit: true`:** Passing crane flag fades to translucent/desaturated; failing fire drops to a low smoldering ember until tests re-run.
  - **Partial test runs:** Only buildings whose tests actually executed receive `building.test` updates; untouched buildings keep their existing visuals.

### 3.4 Weather & Time of Day
Weather (`random`, `clear`, `cloudy`, `rain`, `fog`, `snow`, `storm`) and time of day (`daylight`, `golden-hour`, `night`) are strictly **local, cosmetic user preferences**:
- **Default `"random"` weather mode:** On startup, the local client randomly selects a weather state (`clear`, `cloudy`, `rain`, `fog`, `snow`, `storm`) and rotates to a new state on a client timer every **10–20 minutes** with smooth cross-fade transitions (sky dome, cloud cover, fog density, directional light intensity, shadow softness, and precipitation ramp).
- **Pinning weather:** Users can pin any specific weather state at any time in the local settings drawer.
- **Zero state/sync impact:** Weather never goes into `.agentcity/city.json`, never syncs to the remote backend, and never affects layout or metrics.
- **Status readability guarantee:** Fire, extinguish steam, crane flags, smoldering embers, blinking test lamps, work trucks, and construction crews remain high-contrast and clearly readable in **every** weather state (e.g., fog density caps well above status effects; rain/storm never extinguishes a failing-test fire). Precipitation uses lightweight instanced streaks/flakes on both WebGPU and WebGL 2.0 (capped particle counts on WebGL 2.0 and optional off-toggle via `reducedEffects`).

---

## 4. Integration Plan & Core Plan Deltas

Each integration item below specifies exactly what it adds or changes in `/AgentCity/AgentCity-Plan.md` across **Data Model**, **Events**, **CLI**, and **Milestones**.

### 4.1 Building Kit Chosen by Stable ID Hash
- **Spec:** Replace placeholder block geometry with the Miniature Metropolis bevelled building kit (house/mid-rise/tower archetypes + roof/window variants selected by `fnv1a64(building.id)`). Each archetype/part group is rendered as an `InstancedMesh` with procedural shader facades.
- **Data Model:** No change to `.agentcity/city.json` (style remains unstored and deterministic from `building.id`).
- **Events:** No change.
- **CLI:** No change.
- **Milestones:** **Phase 1** ships the modular bevelled miniature building kit + procedural facade shader on WebGPU; **Phase 2** ensures full parity on WebGL 2.0.

### 4.2 Promotion Rule (House → Mid-Rise → Tower) with Hysteresis
- **Spec:** Buildings promote or demote between architectural tiers based on **absolute real LOC** with hysteresis bands so edits near a threshold never cause rapid rebuild flicker:
  - **House / Low-rise:** `1 – 149 LOC` (promotes to mid-rise at **≥ 165 LOC**; demotes back to house at **≤ 135 LOC**).
  - **Mid-rise:** `150 – 499 LOC` (promotes to tower at **≥ 540 LOC**; demotes back to mid-rise at **≤ 460 LOC**).
  - **Tower:** `≥ 500 LOC` (supertall crown variant at `≥ 1,500 LOC`).
  - Crossing a promotion/demotion boundary plays a short scaffold-wrap rebuild transition while preserving `fnv1a64(building.id)` styling. Construction crew tier uses the same resolved tier.
- **Data Model:** Add ephemeral `tier` (`"house" | "midrise" | "tower"`) to the in-memory reconciled building state (computed by Go on scan/watch with hysteresis tracked in memory and persisted optionally in `.agentcity/state.json` so restarts don't pop tiers; **never** stored in committed `.agentcity/city.json`).
- **Events:** Include `tier` (and optional `previousTier`) on `city.snapshot` buildings and `building.updated` events.
- **CLI:** `internal/metrics` computes initial tier and applies hysteresis on incremental updates.
- **Milestones:** **Phase 1** implements LOC tier computation + hysteresis in `internal/metrics` and tier swap transitions in `web/src/scene`.

### 4.3 Deterministic Road Graph from District Bounds
- **Spec:** Derive intersections (nodes) and two-way lane curves (edges) deterministically on the browser client from `districts[].bounds` and `grid.roadWidth`. Used by ambient traffic, work-truck dispatch routing, and `building.moved` carry paths.
- **Data Model:** No change to `.agentcity/city.json` (zero road geometry committed).
- **Events:** No change.
- **CLI:** No change (optionally expose a shared test fixture in `internal/layout` to verify district bounds never overlap roads).
- **Milestones:** **Phase 1** adds `web/src/scene/roadGraph.ts` (graph builder + A* pathfinder for trucks + lane follower for ambient cars).

### 4.4 Language ID in Snapshot (Frontend Palette Mapping)
- **Spec:** `city.snapshot`, `building.created`, and `building.updated` transmit canonical `language` IDs (`"go"`, `"ts"`, `"py"`, `"rs"`, etc.) rather than pre-baked hex colors, allowing the frontend to map languages cleanly into the Miniature Metropolis architectural palette.
- **Data Model:** `internal/metrics` outputs canonical `language` string IDs alongside real LOC and footprint; `.agentcity/city.json` remains unchanged.
- **Events:** Update `city.snapshot`, `building.created`, and `building.updated` payloads to include `language: string` (replacing raw `color`).
- **CLI:** Update `internal/protocol` structs and `internal/metrics` language detector to emit standardized IDs.
- **Milestones:** **Phase 1** ships `language` IDs in the initial WebSocket snapshot and the palette map in `web/src/scene/palettes.ts`.

### 4.5 Work Trucks & Height-Tiered Crews Driven by Agent Events
- **Spec:** Extend the single worker figure to a **color-coded work truck** (color hashed from `sessionId`) that drives along the road graph to the building on `agent.intent` and deploys a **height-tiered crew** (ground crew for house, scaffolding for mid-rise, climbing crane rig for tower). If multiple agents edit the same building simultaneously, render one shared crane/rig with multi-color session bands and park up to 3 distinct trucks at the curb (`+N` badge beyond 3). Add a blinking rooftop lamp when `PostToolUse` detects a Bash test command running.
- **Data Model:** No change to `city.json` or `state.json`.
- **Events:** Ensure `agent.intent`, `agent.edited`, and `agent.idle` always carry `sessionId` and `buildingId`; add lightweight `agent.testing { sessionId, buildingId? }` (emitted when a Bash hook matches a test runner) to trigger the blinking test lamp.
- **CLI:** Update `internal/hooks` normalizer to emit `agent.testing` on `PostToolUse`/`PreToolUse` Bash test-runner matches.
- **Milestones:** **Phase 1** renders basic truck + tiered crew on `fsnotify` fallback; **Phase 3** wires full `agent.intent` / `agent.testing` / `agent.edited` / `agent.idle` lifecycle animations.

### 4.6 Per-Building Animation Queue & Smooth Snapshot Reconciliation
- **Spec:** Each building owns a deterministic FIFO animation queue in `web/src/state` so overlapping events play cleanly in sequence — e.g., `building.test` (`fail` → `pass` extinguish) → `building.updated` (floor growth/tier rebuild) → crane flag raise — without popping or clipped animations. Incoming `city.snapshot` resyncs reconcile target state smoothly (interpolating deltas rather than hard-resetting mid-animation).
- **Data Model:** No change.
- **Events:** Add monotonically increasing `seq: uint64` on all server-to-client WS events and `snapshotSeq` on `city.snapshot` so the frontend queue can drop stale events and reconcile cleanly after reconnects.
- **CLI:** Add sequence counter to `internal/localserver` WS hub.
- **Milestones:** **Phase 1** builds the per-building animation queue (`web/src/state/animQueue.ts`) before wiring complex fire/extinguish/move chains.

### 4.7 Generated Parks, Water & Bridges (Deterministic Layout Filler)
- **Spec:** Client procedurally populates spare lots, empty lots, and inter-district channels using a deterministic seed derived from `cityId` + lot/channel coordinates:
  - Spare lots → pocket parks, trees, or landscaped ready-lots.
  - Empty lots (from deleted/moved files) → cleared construction lots or grass patches until `agentcity replan`.
  - Inter-ring corridors → rivers/canals with auto-placed bridges where arterial road-graph edges cross water.
  - Pinned landmarks → optional civic monument or signature bridge archetype.
- **Data Model:** No change to `.agentcity/city.json` (nothing generated is persisted).
- **Events:** No change (`lotStatus: "empty"` and `spareLots` are already in `city.snapshot`).
- **CLI:** No change.
- **Milestones:** **Phase 1** ships deterministic parks/trees on spare/empty lots; **Phase 2** ensures WebGL 2.0 parity for parks and water; **Phase 3** adds river channels and auto-bridged arterial crossings.

### 4.8 First-Class WebGL 2.0 Miniature Metropolis Render Path (Phase 2)
- **Spec:** WebGPU (`three/webgpu`) remains the preferred renderer when available (Phase 1), while **Phase 2** delivers a **fully supported, first-class WebGL 2.0 render path** for the Miniature Metropolis look on the local server (`agentcity up`). It renders the **same scene** — bevelled building kit, procedural facades, tilt-shift feel, cranes, work trucks, random-default weather, parks, water, and fire/extinguish/flag test visuals.
- **No silent drops — documented WebGL 2.0 equivalents & graceful approximations:**

| Effect | WebGPU Path (Preferred, Phase 1) | WebGL 2.0 Equivalent / Approximation (Phase 2) |
| :--- | :--- | :--- |
| **Building kit & procedural facades** | `InstancedMesh` + WGSL/TSL node facade shader | Identical `InstancedMesh` + GLSL shader parity |
| **Tilt-shift depth of field** | Node-based bokeh DOF pass | Lightweight 2-pass separable blur + vertical depth-band tilt-shift approximation |
| **Ambient occlusion** | Screen-space GTAO/SSAO | Grounded contact-shadow decals + procedural corner/crevice darkening in facade shader (optional half-res SSAO when FPS budget allows) |
| **Sun shadows** | Soft VSM/PCF shadows | `PCFSoftShadowMap` (auto-stepped map resolution if frame rate dips below 40 FPS) |
| **Fire, smoke, extinguish & weather** | High-count GPU particle nodes | Instanced billboard flame/smoke/steam + rain/snow streak pools with capped particle counts preserving full readability |
| **Ambient traffic updates** | Optional WebGPU compute shader for huge repos | Typed-array CPU lane updater writing directly to `InstancedMesh` buffers |

- **Diagnostics & HUD:** Show a subtle HUD renderer badge (`WebGPU` vs. `WebGL2`) and support `?renderer=webgl2` on the local URL for deterministic testing. An optional `reducedEffects` user toggle remains available for low-power laptops.
- **Data Model:** No change.
- **Events:** No change.
- **CLI:** No change (`agentcity up` serves the same embedded React app with automatic WebGPU → WebGL 2.0 selection).
- **Phase 2 Scope, Deliverables & Acceptance Criteria:**
  - **Deliverables:** Full WebGL 2.0 Miniature Metropolis pipeline in `web/src/scene`, documented effect-parity matrix above, HUD renderer badge, and `?renderer=webgl2` test mode.
  - **Acceptance Criteria:**
    1. The demo city renders accurately on `agentcity up` in a browser with **WebGPU disabled** (e.g., Chromium `--disable-unsafe-webgpu`, Firefox, or Safari without WebGPU), displaying the complete Miniature Metropolis scene: bevelled kit, tilt-shift look, cranes, work trucks, random-default weather, parks, water, and fire/extinguish/flag transitions.
    2. Meets the **≥ 45 FPS** performance target on the 5,000-building benchmark under WebGL 2.0.
    3. HUD badge accurately reports `WebGL2` when running on the WebGL 2.0 path.
    4. Every WebGPU-specific effect has a verified WebGL 2.0 equivalent or documented graceful approximation with **zero silent drops**.

### 4.9 Weather & Time of Day as Local User Settings
- **Spec:** Visual atmosphere preferences live strictly in **local user settings** (browser `localStorage` with optional defaults in `~/.config/agentcity/config.yaml` served via `GET /api/preferences`), never in `.agentcity/city.json` and never synced. There is no theme switcher — Miniature Metropolis is the single look.
  ```ts
  type LocalVisualSettings = {
    weather: "random" | "clear" | "cloudy" | "rain" | "fog" | "snow" | "storm"; // default: "random" (rotates every 10-20 min)
    timeOfDay: "daylight" | "golden-hour" | "night";                             // default: "daylight"
    reducedEffects: "auto" | "on" | "off";                                       // default: "auto"
  };
  ```
- **Data Model:** Stored only in `localStorage` / `~/.config/agentcity/config.yaml`; never written to `city.json` or synced remotely.
- **Events:** No WebSocket event needed (local-only UI state).
- **CLI:** `internal/localserver` exposes optional `GET /api/preferences` from `~/.config/agentcity/config.yaml`.
- **Milestones:** **Phase 1** ships the local settings drawer with `weather: "random"` default (10–20 min smooth rotation + manual pin), `timeOfDay`, and `reducedEffects`; **Phase 2** verifies all weather/time-of-day states on WebGL 2.0.

### 4.10 Core Plan Impact Summary

| Area | Additions / Changes to `/AgentCity/AgentCity-Plan.md` |
| :--- | :--- |
| **Data Model** | Add ephemeral `tier` (with hysteresis) to reconciled building state (optional in `state.json`, never in `city.json`); keep `weather` (default `"random"`), `timeOfDay`, and `reducedEffects` in `localStorage` + `~/.config/agentcity/config.yaml`. Zero additions to committed `.agentcity/city.json`. |
| **Events** | Replace `color` with canonical `language` ID in `city.snapshot`/`building.created`/`building.updated`; add `tier`, `previousTier`, and monotonic `seq`; ensure `sessionId` on agent events; add `agent.testing` for blinking test lamp. |
| **CLI** | `internal/metrics` emits canonical `language` IDs + hysteresis-guarded `tier`; `internal/localserver` adds event `seq` and `/api/preferences`; `internal/hooks` emits `agent.testing`. |
| **Milestones** | **Phase 1 (WebGPU MVP):** Miniature Metropolis bevelled building kit, procedural facades, LOC tiers + hysteresis, client road graph + ambient traffic, `language` ID palette, per-building animation queue, generated parks, local settings drawer (`weather: "random"` default). **Phase 2 (WebGL 2.0):** First-class WebGL 2.0 Miniature Metropolis render path on `agentcity up` with documented effect equivalents/approximations, HUD badge, and WebGPU-disabled acceptance tests. **Phase 3 (Hooks & Live Construction):** Multi-agent work trucks + height-tiered crews + shared multi-agent cranes, rivers/bridges. **Phase 4:** Remote backend, MongoDB sync, multiplayer. **Phase 5:** GitHub App, server-side verification, leaderboards. |

---

## 5. Answers to Design Open Questions

These answer the four open questions from `/AgentCity/AgentCity-Design-Plan.md` Section 6:

### Q1. What are the promotion thresholds — absolute line counts or percentiles within the repo?
- **Decision (Mark):** **Absolute real-LOC tiers with hysteresis bands**, not repo percentiles.
  - **House / Low-rise:** `1 – 149 LOC` (promote to mid-rise at `≥ 165`, demote at `≤ 135`).
  - **Mid-rise:** `150 – 499 LOC` (promote to tower at `≥ 540`, demote at `≤ 460`).
  - **Tower:** `≥ 500 LOC` (supertall crown detailing at `≥ 1,500`).
- **Rationale:** Percentiles break anti-inflation and spatial stability — a tiny 40-line utility in a small repo should not render as a skyscraper, and adding one large file elsewhere must not demote existing buildings across the city. Hysteresis eliminates flickering rebuild loops when an agent edits across a boundary.

### Q2. Should the road graph be built on the client or sent in the snapshot?
- **Decision (Mark):** **Built deterministically on the client** from `districts[].bounds` and `grid.roadWidth`.
- **Rationale:** Keeps `.agentcity/city.json` minimal, keeps `city.snapshot` payloads small over WebSocket, and guarantees every browser (including Phase 4 multiplayer teammates) computes identical intersections and lane curves from the same pure function without wire overhead.

### Q3. How should two agents on one building be shown?
- **Decision (Mark):** **One shared crane/climbing rig with multi-color session bands**, paired with **separate color-coded work trucks parked at the curb** (one per active `sessionId`, capped visually at 3 trucks with a `+N` badge if more collide).
- **Rationale:** Stacking two cranes on one rooftop clips geometry and reads as a rendering bug in aerial shots. Banding the single crane in each active session's hashed color while parking distinct trucks along the street makes multi-agent contention unmistakable and visually clean.

### Q4. Should we keep a second theme?
- **Decided: single Miniature Metropolis look, Neon Voxel Night dropped (Dec 30).**
- **Rationale:** Focusing 100% of engineering and art polish on the Cities: Skylines-style Miniature Metropolis diorama keeps the brand iconic and avoids maintaining two competing palettes, shaders, and lighting pipelines. Time-of-day (`daylight`, `golden-hour`, `night`) and random/pinned weather provide all visual variety within the single Miniature Metropolis look.
