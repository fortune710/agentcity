import type { RendererBackend } from "../scene/renderer/types";

export interface RendererBadgeProps {
  renderer: RendererBackend;
}

export function RendererBadge({ renderer }: RendererBadgeProps) {
  const label = renderer === "webgpu" ? "WebGPU" : "WebGL2";
  return (
    <span className="badge renderer-badge" data-testid="renderer-badge" data-renderer={renderer}>
      {label}
    </span>
  );
}
