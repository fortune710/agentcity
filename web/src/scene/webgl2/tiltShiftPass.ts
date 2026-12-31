import {
  LinearFilter,
  RGBAFormat,
  ShaderMaterial,
  Vector2,
  WebGLRenderTarget,
  type Texture,
} from "three";

export const TILT_SHIFT_DEFAULTS = {
  focusCenter: 0.52,
  bandHalfWidth: 0.16,
  maxBlurPx: 5.5,
  reducedBlurPx: 2.2,
} as const;

export const TILT_SHIFT_VERTEX = `#version 300 es
in vec3 position;
in vec2 uv;
out vec2 vUv;
void main() {
  vUv = uv;
  gl_Position = vec4(position.xy, 0.0, 1.0);
}
`;

export const TILT_SHIFT_BLUR_FRAGMENT = `#version 300 es
precision highp float;
in vec2 vUv;
uniform sampler2D tDiffuse;
uniform vec2 uDirection;
uniform vec2 uTexel;
out highp vec4 fragColor;
void main() {
  vec2 step = uDirection * uTexel;
  vec4 sum = texture(tDiffuse, vUv) * 0.227027;
  sum += texture(tDiffuse, vUv + step * 1.384615) * 0.316216;
  sum += texture(tDiffuse, vUv - step * 1.384615) * 0.316216;
  sum += texture(tDiffuse, vUv + step * 3.230769) * 0.070270;
  sum += texture(tDiffuse, vUv - step * 3.230769) * 0.070270;
  fragColor = sum;
}
`;

export const TILT_SHIFT_COMPOSITE_FRAGMENT = `#version 300 es
precision highp float;
in vec2 vUv;
uniform sampler2D tSharp;
uniform sampler2D tBlur;
uniform float uFocusCenter;
uniform float uBandHalfWidth;
uniform float uMaxBlur;
out highp vec4 fragColor;
void main() {
  float dist = abs(vUv.y - uFocusCenter);
  float w = smoothstep(uBandHalfWidth, uBandHalfWidth + 0.28, dist);
  vec4 sharp = texture(tSharp, vUv);
  vec4 blur = texture(tBlur, vUv);
  fragColor = mix(sharp, blur, clamp(w * uMaxBlur / 5.5, 0.0, 1.0));
}
`;

export interface BlurOffset {
  dx: number;
  dy: number;
}

export interface TiltShiftPass {
  width: number;
  height: number;
  passes: 2;
  disposed: boolean;
  resize: (width: number, height: number) => void;
  dispose: () => void;
}

function clamp01(value: number): number {
  return Math.min(1, Math.max(0, value));
}

/** 0 inside the vertical focal band, ramping to 1 at the top and bottom edges. */
export function focalBandWeight(
  v: number,
  focusCenter: number = TILT_SHIFT_DEFAULTS.focusCenter,
  bandHalfWidth: number = TILT_SHIFT_DEFAULTS.bandHalfWidth,
): number {
  const dist = Math.abs(clamp01(v) - focusCenter);
  if (dist <= bandHalfWidth) return 0;
  const outer = Math.max(focusCenter, 1 - focusCenter);
  const span = Math.max(outer - bandHalfWidth, 1e-4);
  return clamp01((dist - bandHalfWidth) / span);
}

export function tiltShiftBlurRadius(v: number, reducedEffects = false): number {
  const maxPx = reducedEffects ? TILT_SHIFT_DEFAULTS.reducedBlurPx : TILT_SHIFT_DEFAULTS.maxBlurPx;
  return focalBandWeight(v) * maxPx;
}

export function separableBlurOffsets(
  radius: number,
  pass: "horizontal" | "vertical",
): BlurOffset[] {
  const taps = [-1, -0.5, 0, 0.5, 1];
  return taps.map((t) =>
    pass === "horizontal" ? { dx: t * radius, dy: 0 } : { dx: 0, dy: t * radius },
  );
}

function stripVersion(source: string): string {
  return source.replace(/^#version[^\n]*\n/, "");
}

export function createTiltShiftBlurMaterial(direction: Vector2): ShaderMaterial {
  return new ShaderMaterial({
    glslVersion: "300 es",
    uniforms: {
      tDiffuse: { value: null as Texture | null },
      uDirection: { value: direction },
      uTexel: { value: new Vector2(1, 1) },
    },
    vertexShader: stripVersion(TILT_SHIFT_VERTEX),
    fragmentShader: stripVersion(TILT_SHIFT_BLUR_FRAGMENT),
    depthTest: false,
    depthWrite: false,
  });
}

export function createTiltShiftCompositeMaterial(): ShaderMaterial {
  return new ShaderMaterial({
    glslVersion: "300 es",
    uniforms: {
      tSharp: { value: null as Texture | null },
      tBlur: { value: null as Texture | null },
      uFocusCenter: { value: TILT_SHIFT_DEFAULTS.focusCenter },
      uBandHalfWidth: { value: TILT_SHIFT_DEFAULTS.bandHalfWidth },
      uMaxBlur: { value: TILT_SHIFT_DEFAULTS.maxBlurPx },
    },
    vertexShader: stripVersion(TILT_SHIFT_VERTEX),
    fragmentShader: stripVersion(TILT_SHIFT_COMPOSITE_FRAGMENT),
    depthTest: false,
    depthWrite: false,
  });
}

function makeTarget(width: number, height: number): WebGLRenderTarget {
  return new WebGLRenderTarget(Math.max(1, width), Math.max(1, height), {
    minFilter: LinearFilter,
    magFilter: LinearFilter,
    format: RGBAFormat,
  });
}

export function createTiltShiftPass(width: number, height: number): TiltShiftPass {
  let w = width;
  let h = height;
  let disposed = false;
  const targets = [makeTarget(width, height), makeTarget(width, height)];
  return {
    get width() {
      return w;
    },
    get height() {
      return h;
    },
    passes: 2,
    get disposed() {
      return disposed;
    },
    resize(nextW: number, nextH: number) {
      w = nextW;
      h = nextH;
      for (const target of targets) target.setSize(Math.max(1, nextW), Math.max(1, nextH));
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      for (const target of targets) target.dispose();
    },
  };
}
