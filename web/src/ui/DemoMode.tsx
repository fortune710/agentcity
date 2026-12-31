import { useEffect, useMemo, useState } from "react";

export interface DemoModeProps {
  enabled: boolean;
  onOrbitTick?: (angle: number) => void;
}

/** Chrome-free recording mode with a scripted camera orbit preset. */
export function DemoMode({ enabled, onOrbitTick }: DemoModeProps) {
  const [angle, setAngle] = useState(0);
  const label = useMemo(() => (enabled ? "demo recording" : null), [enabled]);

  useEffect(() => {
    if (!enabled) return;
    const id = window.setInterval(() => {
      setAngle((prev) => {
        const next = (prev + 0.01) % (Math.PI * 2);
        onOrbitTick?.(next);
        return next;
      });
    }, 32);
    return () => {
      window.clearInterval(id);
    };
  }, [enabled, onOrbitTick]);

  if (!enabled) return null;
  return (
    <div className="demo-mode" data-testid="demo-mode" data-angle={angle.toFixed(3)} aria-hidden>
      <span className="demo-mode-label">{label}</span>
    </div>
  );
}
