# AgentCity agent & contributor rules

Concise rules for humans and AI agents working in this repo. Prefer small, focused changes. Fortune merges PRs; agents do not.

## Workflow

- **TDD:** red → green → refactor. Write a failing test first, then the minimal fix, then clean up.
- **Stacked PRs:** keep each PR around **~400 production LOC** (tests/docs extra). One concern per PR.
- **Branches:** `def-<issue>-short-slug` (example: `def-270-init-cityid`). Feature side-PRs may use `feat/...` when Fortune asks.
- **PR titles (merge order):** every PR title must start with its Fortune merge order so he can merge top-to-bottom without conflicts:
  - Stacked / ordered: `[P<phase> <n>/<total>] <conventional title>` — example: `[P2 1/7] chore: add AGENTS.md coding rules…`
  - Side PRs that can merge in any order: `[P<phase> any] <conventional title>`
  - If the stack changes, **renumber titles of all open PRs in that phase**.
  - When `<total>` is not yet known, use `[P<phase> <n>]` and fill in later.
- **PR description:** always state **merge order** (`n/total` or `any`) and **parent PR** (GitHub number / none if against `main`).
- **CodeRabbit:** `.coderabbit.yaml` sets `reviews.auto_review.enabled: true` with `base_branches: [".*"]` (drafts off) so PRs against **any** base branch are auto-reviewed—not only `main` / `def-*`. Still request `@coderabbitai review` / `full review` when a head needs a forced pass. Fix every valid finding on the introducing branch; reply and resolve invalid ones; re-request after pushes. Respect OSS rate limits (~1 review/hour; `<10` stars may require manual Trigger review).
- **Do not merge** unless Fortune explicitly asks.

## Observability (logging & telemetry)

- **Structured logs only.** Never plain-text `fmt.Print*`, `log.Print*` / `log.Fatal*`, `println`, or `console.log` / `console.*` for diagnostics.
- **Go:** use Uber Zap through `internal/logging` (Phase 2). Emit at every level that matters: debug, info, warn, error.
- **Every log** carries high-cardinality fields when available: `request_id`, actor/user identity, `city_id`, `command`, `os`, `os_version` / arch variant, CLI `version`.
- **Ship to PostHog via OTLP** from the CLI only, and **only with opt-in telemetry consent**. Never use `phx_` personal keys. Never log secrets, tokens, or file contents.
- **Errors:** wrap with context (`fmt.Errorf("…: %w", err)`). Log **once** at the process/command boundary—not at every intermediate return.

CLI user-facing progress/help may write to stdout/stderr through intentional CLI helpers (Cobra, `fmt.Fprintln` to the command’s writers). That is not a substitute for structured diagnostic logs.

## Go

- Modules, `go test ./…`, race where CI enables it.
- Lint via `.golangci.yml` / `golangci-lint run ./…` (errcheck, govet, staticcheck, unused, ineffassign, revive, gosec, errorlint, bodyclose, misspell, gofumpt, goimports, forbidigo).
- Forbidigo bans diagnostic `fmt.Print*`, `log.Print*`, and `println` outside allowed CLI output paths.
- Prefer small packages under `internal/`; keep `cmd/agentcity` thin.

## Frontend (`web/`)

- TypeScript **strict** + `noUncheckedIndexedAccess`.
- ESLint flat config: typescript-eslint `strictTypeChecked` + `stylisticTypeChecked`, `eslint-plugin-react-hooks` v7+ (`rules-of-hooks` / `exhaustive-deps` / `error-boundaries` error), `eslint-plugin-react` (`no-array-index-key` error), react-refresh, plus project rules in `web/eslint.config.js` (`no-explicit-any`, floating/misused promises, unused vars, `eqeqeq`, `no-console`, `prefer-const`, nested ternary, consistent type imports, switch exhaustiveness, complexity / max-lines warns).
- **Error boundaries:** do not `try/catch` around JSX; use `web/src/ui/ErrorBoundary.tsx` (wired at the app root in `main.tsx`).
- **No `console.*`.** Use `web/src/lib/logger.ts`.
- Format with Prettier (`npm run format:check`).

## Local commands

```bash
# Go
go test ./...
golangci-lint run ./...
go vet $(go list ./... | grep -v /node_modules/)

# Web
cd web
npm ci
npm run lint
npm run format:check
npm run typecheck
npm run test -- --run
```

CI runs the same lint/test/build jobs on pull requests and `main`.
