import type { QualityTier } from "../scene/webgl2/perfBudget";
import { RendererBadge } from "./RendererBadge";

export interface HudProps {
  cityName: string;
  buildingCount: number;
  renderer: "webgpu" | "webgl2";
  qualityTier?: QualityTier;
  demo?: boolean;
}

export function Hud({ cityName, buildingCount, renderer, qualityTier, demo }: HudProps) {
  if (demo) return null;
  return (
    <div className="hud" aria-label="city hud">
      <span>{cityName}</span>
      <span>{buildingCount} buildings</span>
      <RendererBadge renderer={renderer} />
      {qualityTier ? (
        <span className="badge" data-testid="quality-badge">
          {qualityTier}
        </span>
      ) : null}
    </div>
  );
}
