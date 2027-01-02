import { useEffect, useState } from "react";
import { detectRendererBackend } from "./detect";
import type { RendererBackend } from "./types";

/** The renderer this browser will draw with, once known. */
export function useDetectedRenderer(): RendererBackend | null {
  const [renderer, setRenderer] = useState<RendererBackend | null>(null);

  useEffect(() => {
    let cancelled = false;
    void detectRendererBackend().then((result) => {
      if (!cancelled) setRenderer(result.renderer);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  return renderer;
}
