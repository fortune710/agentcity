/** Miniature Metropolis architectural tints keyed by canonical language ID. */
export type LanguageId =
  | "go"
  | "ts"
  | "tsx"
  | "js"
  | "py"
  | "rs"
  | "sql"
  | "md"
  | "json"
  | "yaml"
  | "other";

export type Palette = {
  facade: string;
  accent: string;
  roof: string;
};

const PALETTES: Record<LanguageId, Palette> = {
  go: { facade: "#d9ecec", accent: "#38bdf8", roof: "#0e7490" },
  ts: { facade: "#e8eef7", accent: "#3b82f6", roof: "#1e3a8a" },
  tsx: { facade: "#e8eef7", accent: "#2563eb", roof: "#1e3a8a" },
  js: { facade: "#f7f3e8", accent: "#eab308", roof: "#854d0e" },
  py: { facade: "#eef6e8", accent: "#84cc16", roof: "#3f6212" },
  rs: { facade: "#f3e9e4", accent: "#c2410c", roof: "#7c2d12" },
  sql: { facade: "#e8f4f2", accent: "#14b8a6", roof: "#115e59" },
  md: { facade: "#f5f0e6", accent: "#a8a29e", roof: "#57534e" },
  json: { facade: "#f5f0e6", accent: "#78716c", roof: "#44403c" },
  yaml: { facade: "#f5f0e6", accent: "#a1a1aa", roof: "#52525b" },
  other: { facade: "#f0ebe3", accent: "#94a3b8", roof: "#475569" },
};

export function paletteFor(language: string): Palette {
  if (language in PALETTES) {
    return PALETTES[language as LanguageId];
  }
  return PALETTES.other;
}

export function allLanguageIds(): LanguageId[] {
  return Object.keys(PALETTES) as LanguageId[];
}
