import { RendererBadge } from "./RendererBadge";

export interface HudProps {
  cityName: string;
  buildingCount: number;
  renderer: "webgpu" | "webgl2";
  demo?: boolean;
}

export function Hud({ cityName, buildingCount, renderer, demo }: HudProps) {
  if (demo) return null;
  return (
    <div className="hud" aria-label="city hud">
      <span>{cityName}</span>
      <span>{buildingCount} buildings</span>
      <RendererBadge renderer={renderer} />
    </div>
  );
}
