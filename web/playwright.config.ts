import { defineConfig, devices } from "@playwright/test";

const webgl2 = process.env.PLAYWRIGHT_WEBGL2 === "1";
const webgl2Port = process.env.AGENTCITY_E2E_PORT ?? "4176";
const webgl2Base = `http://127.0.0.1:${webgl2Port}`;
if (webgl2 && !process.env.AGENTCITY_E2E_CITY_ROOT) {
  process.env.AGENTCITY_E2E_CITY_ROOT = "/tmp/agentcity-e2e-demo";
}

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: !webgl2,
  workers: webgl2 ? 1 : undefined,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  snapshotPathTemplate: "{testDir}/__snapshots__/{arg}{ext}",
  expect: {
    toHaveScreenshot: {
      maxDiffPixelRatio: 0.08,
      animations: "disabled",
    },
  },
  use: {
    baseURL: process.env.PLAYWRIGHT_BASE_URL ?? (webgl2 ? webgl2Base : "http://127.0.0.1:4173"),
    trace: "on-first-retry",
  },
  webServer: webgl2
    ? {
        command: "bash e2e/start-webgl2-server.sh",
        url: `${webgl2Base}/healthz`,
        reuseExistingServer: false,
        timeout: 180_000,
        env: {
          ...process.env,
          AGENTCITY_E2E_CITY_ROOT: process.env.AGENTCITY_E2E_CITY_ROOT ?? "/tmp/agentcity-e2e-demo",
          AGENTCITY_E2E_PORT: webgl2Port,
          AGENTCITY_TELEMETRY: "off",
        },
      }
    : {
        command: "npm run build && npx vite preview --host 127.0.0.1 --port 4173",
        url: "http://127.0.0.1:4173",
        reuseExistingServer: !process.env.CI,
        timeout: 120_000,
      },
  projects: webgl2
    ? [
        {
          name: "webgl2",
          testMatch: /webgl2-fallback\.spec\.ts/,
          use: {
            ...devices["Desktop Chrome"],
            launchOptions: {
              // Hide navigator.gpu in the spec init script; Chromium's disable flag is ineffective.
              args: ["--use-gl=angle", "--use-angle=swiftshader"],
            },
          },
        },
      ]
    : [
        {
          name: "chromium",
          testIgnore: /webgl2-fallback\.spec\.ts/,
          use: { ...devices["Desktop Chrome"] },
        },
      ],
});
