import { logQualitySteppedDown } from "../../state/clientLogger";
import {
  STEP_DOWN_FPS,
  STEP_DOWN_HOLD_MS,
  STEP_UP_FPS,
  STEP_UP_HOLD_MS,
  nextHigherTier,
  nextLowerTier,
  settingsForTier,
  type QualitySettings,
  type QualityTier,
} from "./perfBudget";

export interface AdaptiveQualityOptions {
  initial?: QualityTier;
  override?: QualityTier | null;
  cityId?: string;
}

export interface QualitySampleStats {
  drawCalls?: number;
  fpsAvg?: number;
}

export interface QualitySampleResult {
  steppedDown: boolean;
  steppedUp: boolean;
  tier: QualityTier;
}

export interface AdaptiveQualityController {
  getTier: () => QualityTier;
  getSettings: () => QualitySettings;
  setOverride: (tier: QualityTier | null) => void;
  sample: (fps: number, nowMs: number, stats?: QualitySampleStats) => QualitySampleResult;
  sampleAndLog: (
    fps: number,
    nowMs: number,
    stats?: QualitySampleStats,
  ) => Promise<QualitySampleResult>;
}

export function createAdaptiveQuality(
  options: AdaptiveQualityOptions = {},
): AdaptiveQualityController {
  let override: QualityTier | null = options.override ?? null;
  let tier: QualityTier = override ?? options.initial ?? "high";
  let belowSince: number | null = null;
  let aboveSince: number | null = null;
  let upgradeHoldMs = STEP_UP_HOLD_MS;
  let lastSteppedUpAt: number | null = null;
  const cityId = options.cityId ?? "cty_local";

  const sample = (fps: number, nowMs: number, _stats?: QualitySampleStats): QualitySampleResult => {
    if (override) {
      tier = override;
      belowSince = null;
      aboveSince = null;
      return { steppedDown: false, steppedUp: false, tier };
    }

    let steppedDown = false;
    let steppedUp = false;

    if (fps < STEP_DOWN_FPS) {
      aboveSince = null;
      if (belowSince === null) {
        belowSince = nowMs;
      } else if (nowMs - belowSince >= STEP_DOWN_HOLD_MS) {
        const next = nextLowerTier(tier);
        if (next !== tier) {
          tier = next;
          steppedDown = true;
          if (lastSteppedUpAt !== null && nowMs - lastSteppedUpAt <= 6000) {
            upgradeHoldMs = Math.min(upgradeHoldMs * 2, 24_000);
          }
          lastSteppedUpAt = null;
        }
        belowSince = nowMs;
      }
    } else if (fps > STEP_UP_FPS) {
      belowSince = null;
      if (aboveSince === null) {
        aboveSince = nowMs;
      } else if (nowMs - aboveSince >= upgradeHoldMs) {
        const next = nextHigherTier(tier);
        if (next !== tier) {
          tier = next;
          steppedUp = true;
          lastSteppedUpAt = nowMs;
        }
        aboveSince = nowMs;
      }
    } else {
      belowSince = null;
      aboveSince = null;
    }

    return { steppedDown, steppedUp, tier };
  };

  return {
    getTier: () => override ?? tier,
    getSettings: () => settingsForTier(override ?? tier),
    setOverride: (next) => {
      override = next;
      if (next) tier = next;
      belowSince = null;
      aboveSince = null;
      lastSteppedUpAt = null;
    },
    sample,
    sampleAndLog: async (fps, nowMs, stats) => {
      const result = sample(fps, nowMs, stats);
      if (result.steppedDown) {
        const settings = settingsForTier(result.tier);
        await logQualitySteppedDown({
          renderer: "webgl2",
          city_id: cityId,
          fps_avg: stats?.fpsAvg ?? fps,
          draw_calls: stats?.drawCalls ?? 0,
          shadow_map_size: settings.shadowMapSize,
          quality_tier: result.tier,
        });
      }
      return result;
    },
  };
}
