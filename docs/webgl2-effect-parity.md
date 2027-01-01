# WebGL 2.0 effect parity

This document records the WebGL 2.0 equivalents for every Miniature Metropolis effect in Design Plan §4.8. There are **zero silent drops**: each WebGPU-only technique has a first-class WebGL 2.0 path or a documented approximation.

| Effect | WebGPU (Phase 1) | WebGL 2.0 (Phase 2, DEF-282) |
| :--- | :--- | :--- |
| Building kit & procedural facades | `InstancedMesh` + WGSL/TSL node facade shader | Same `InstancedMesh` kit with GLSL 300 es facade shading (`facadeMaterial.ts`) |
| Tilt-shift depth of field | Node-based bokeh DOF pass | 2-pass separable Gaussian blur + vertical focal-band composite (`tiltShiftPass.ts`) |
| Ambient occlusion | Screen-space GTAO/SSAO | Grounded contact-shadow decals (`contactShadows.ts`) plus procedural corner/crevice darkening in the facade shader. Half-res SSAO is reserved for when the FPS budget allows (DEF-283). |
| Sun shadows | Soft VSM/PCF shadows | Request `PCFSoftShadowMap` with a fitted directional frustum (`shadows.ts`). three r186 remaps `PCFSoftShadowMap` to `PCFShadowMap` (still PCF soft shadows). Map resolution steps down when `reducedEffects` is on; FPS-driven step-down lands in DEF-283. |
| Fire, smoke, extinguish & weather | High-count GPU particle nodes | Instanced billboard flame/smoke/steam plus rain/snow streak pools with hard caps (`particlePools.ts`) |
| Water | Animated water material | GLSL 300 es water shader with time-based waves, sun lighting, and fresnel (`waterMaterial.ts`) |
| Ambient traffic | Optional WebGPU compute | CPU typed-array lane updater writing `InstancedMesh` buffers (`trafficUpdater.ts`, DEF-280) |

## Runtime flags

- `?renderer=webgl2` selects the WebGL 2.0 path.
- `?weather=clear|cloudy|rain|fog|snow|storm` pins weather. Without it the client picks a random state and rotates every 10–20 minutes with an 8 s cross-fade.
- `?timeOfDay=daylight|golden-hour|night` sets the lighting. The default is `daylight`.
- `?reducedEffects=auto|on|off` controls the effects budget. `on` turns rain and snow off, lowers status particle caps and shadow-map size, and drops tilt-shift blur and contact shadows. `auto` (the default) lowers the budget, but keeps precipitation, when adaptive quality reaches the low tier.

## Settings

The in-page **Settings** drawer picks weather, time of day and reduced effects. Choices are saved in the browser's `localStorage` only. Optional defaults go in `~/.config/agentcity/config.yaml` and are served by `GET /api/preferences`:

```yaml
visual:
  weather: random # or clear, cloudy, rain, fog, snow, storm
  timeOfDay: daylight # or golden-hour, night
  reducedEffects: auto # or on, off
```

Later layers win: built-in defaults, `config.yaml`, saved choices, URL flags, then choices made since the page loaded.

## Observability

On mount the WebGL 2.0 scene posts:

- `renderer.scene_initialized`
- `renderer.effects_initialized` with `renderer: "webgl2"`, `browser`, `particle_cap`, `reduced_effects`, and active effect flags
- `renderer.shader_error` if a WebGL program fails to compile
- `weather.changed` with `weather`, `time_of_day`, `mode` (`random` or `pinned`) and `next_change_ms`
- `visual_settings.changed` when a choice is made in the drawer

## Status readability

Fire, extinguish steam, crane flags, smolder, rain, and snow stay high-contrast. Weather never hides a failing-test fire. Status particles, test markers, crews, lamps and work trucks use materials that ignore scene fog, and are unlit, so dim light does not darken them. Fog reaches at most 50% at the far edge of the city. There are no cloud meshes, which would cover the top-down view; cloud cover is shown as a greyer sky, weaker sun and fainter, softer shadows.
