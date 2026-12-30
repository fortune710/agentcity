# AgentCity

Turn any folder into a live **Miniature Metropolis** 3D city.

AgentCity is a Go CLI (`agentcity`) that treats any folder containing `.agentcity/city.json` as a city, scans code/text files, and serves an embedded React + WebGPU renderer on `127.0.0.1:4747` (with automatic port fallback).

> Phase 1 (local engine + WebGPU demo) is in progress. See Linear project [AgentCity](https://linear.app/fortunethedev/project/agentcity-bd01b5caae7e).

## Quick start (once Phase 1 lands)

```bash
go install github.com/fortune710/agentcity/cmd/agentcity@latest
# or: brew install claudebender/tap/agentcity

cd your-project
agentcity init
agentcity up
```

## Development

```bash
make test          # go test -race + vitest
make lint          # go vet, golangci-lint, eslint, tsc
make build         # build web + static agentcity binary
```

### Layout

```text
cmd/agentcity/     # Cobra CLI entrypoint
internal/          # city, scanner, metrics, layout, watcher, tests, localserver, …
web/               # React + Vite + R3F frontend (embedded via //go:embed)
schemas/           # city.json JSON Schema
```

## License

License TBD (MIT or Apache-2.0) — not yet committed.
