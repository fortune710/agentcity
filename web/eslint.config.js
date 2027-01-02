import js from "@eslint/js";
import pluginQuery from "@tanstack/eslint-plugin-query";
import globals from "globals";
import react from "eslint-plugin-react";
import reactHooks from "eslint-plugin-react-hooks";
import reactRefresh from "eslint-plugin-react-refresh";
import eslintConfigPrettier from "eslint-config-prettier";
import tseslint from "typescript-eslint";
import noApiInEffect from "./eslint-rules/no-api-in-effect.js";

const sources = ["src/**/*.{ts,tsx}"];
const tests = ["**/*.test.{ts,tsx}", "src/test/**"];
/** The one folder that talks to a server. */
const api = "src/lib/api/**";

export default tseslint.config(
  {
    ignores: [
      "dist",
      "coverage",
      "playwright-report",
      "test-results",
      "e2e/**",
      "playwright.config.ts",
      "eslint.config.js",
    ],
  },
  {
    extends: [
      js.configs.recommended,
      ...tseslint.configs.strictTypeChecked,
      ...tseslint.configs.stylisticTypeChecked,
    ],
    files: ["**/*.{ts,tsx}"],
    languageOptions: {
      ecmaVersion: 2022,
      globals: globals.browser,
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
        ecmaFeatures: { jsx: true },
      },
    },
    settings: {
      react: { version: "detect" },
    },
    plugins: {
      react,
      "react-hooks": reactHooks,
      "react-refresh": reactRefresh,
    },
    rules: {
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "error",
      "react-hooks/error-boundaries": "error",
      "react/no-array-index-key": "error",
      "react-refresh/only-export-components": ["warn", { allowConstantExport: true }],
      "@typescript-eslint/no-explicit-any": "error",
      "@typescript-eslint/no-floating-promises": "error",
      "@typescript-eslint/no-misused-promises": "error",
      "@typescript-eslint/no-unused-vars": [
        "error",
        {
          argsIgnorePattern: "^_",
          varsIgnorePattern: "^_",
          caughtErrorsIgnorePattern: "^_",
        },
      ],
      "@typescript-eslint/consistent-type-imports": [
        "error",
        { prefer: "type-imports", fixStyle: "separate-type-imports" },
      ],
      "@typescript-eslint/switch-exhaustiveness-check": "error",
      eqeqeq: ["error", "always"],
      "no-console": "error",
      "prefer-const": "error",
      "no-nested-ternary": "error",
      "max-lines-per-function": ["warn", { max: 80, skipBlankLines: true, skipComments: true }],
      complexity: ["warn", 12],
    },
  },
  ...pluginQuery.configs["flat/recommended"],
  {
    files: sources,
    plugins: { agentcity: { rules: { "no-api-in-effect": noApiInEffect } } },
    rules: { "agentcity/no-api-in-effect": "error" },
  },
  // Requests are made in src/lib/api and read through src/queries.
  {
    files: sources,
    ignores: [api, ...tests],
    rules: {
      "no-restricted-globals": ["error", "fetch", "XMLHttpRequest", "EventSource"],
      "no-restricted-properties": [
        "error",
        { object: "window", property: "fetch" },
        { object: "globalThis", property: "fetch" },
        { object: "self", property: "fetch" },
        { object: "navigator", property: "sendBeacon" },
      ],
    },
  },
  {
    files: sources,
    // The logger sends telemetry, which nothing waits for or reads.
    ignores: [api, "src/queries/**", "src/state/clientLogger.ts", ...tests],
    rules: {
      "@typescript-eslint/no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              group: ["**/api/*"],
              allowTypeImports: true,
              message: "Read and write through src/queries.",
            },
          ],
        },
      ],
    },
  },
  eslintConfigPrettier,
);
