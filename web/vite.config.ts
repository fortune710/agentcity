import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// The config runs in Node; its types are not installed for one variable.
declare const process: { env: Record<string, string | undefined> };

// City pages talk to a sync server, which a deployment serves from the same origin.
const api = {
  "/v1": { target: process.env.AGENTCITY_SERVER ?? "http://127.0.0.1:8080", ws: true },
};

export default defineConfig({
  plugins: [react()],
  server: { proxy: api },
  preview: { proxy: api },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    sourcemap: true,
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: "./src/test/setup.ts",
    exclude: ["**/node_modules/**", "**/dist/**", "**/e2e/**"],
    coverage: {
      provider: "v8",
      reporter: ["text", "html"],
      include: ["src/**/*.{ts,tsx}"],
      exclude: ["src/test/**", "src/main.tsx"],
    },
  },
});
