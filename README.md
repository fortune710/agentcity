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

### Background daemon

One background process keeps every city on the machine up to date and serves them all on `127.0.0.1:4747`. The installer and your first `agentcity init` set it up as a per-user service (launchd, systemd or Task Scheduler). Set `AGENTCITY_DAEMON=off` to skip that.

```bash
agentcity daemon status      # also: enable, disable, start, stop
agentcity untrack [path]     # stop tracking a city
agentcity up --standalone    # run a separate server for one folder
```

### Sync

Nothing leaves your machine until you sign in. Synced cities are private, and source code is never uploaded.

```bash
agentcity login --host https://your-server
agentcity sync               # this city; --all for every tracked one, --dry-run to preview
agentcity up --auto-sync     # keep syncing while serving
```

While you are signed in, the daemon also syncs the cities you set up with `init` or `up`, and any you have synced before. Commits and pushes are sent at once, other changes after a short pause, and changes made offline are sent when the server is reachable again.

To share a city you own with a teammate who has signed in to the same server:

```bash
agentcity members add <github-user>                 # may see it
agentcity members add <github-user> --role editor   # may also sync changes
agentcity members list
agentcity members remove <github-user>
```

To run the sync server and website on a VPS, see
[docs/production-deployment.md](docs/production-deployment.md).

## Development

```bash
make test          # go test -race + vitest
make lint          # go vet, golangci-lint, eslint, tsc
make build         # build web + static agentcity binary
```

### Layout

```text
cmd/agentcity/     # Cobra CLI entrypoint
internal/          # city, scanner, metrics, layout, watcher, tests, localserver, logging, …
web/               # React + Vite + R3F frontend (embedded via //go:embed)
schemas/           # city.json JSON Schema
docs/plans/        # Phase implementation plans
```

### Telemetry & PostHog Logs (opt-in)

AgentCity ships structured Zap logs to a local rotating file always, and to **PostHog Logs** over OTLP/HTTP **only when the user opts in**. Never source code or file contents.

| Knob            | Name                                                                                               | Notes                                                                                                            |
| :-------------- | :------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------- |
| Runtime token   | `AGENTCITY_POSTHOG_TOKEN`                                                                          | `phc_` **project** token. Never a `phx_` personal key. Shipping is a no-op if unset.                             |
| Runtime host    | `AGENTCITY_POSTHOG_HOST`                                                                           | Default `https://us.i.posthog.com` (EU: `https://eu.i.posthog.com`). Path `/i/v1/logs`.                          |
| Release embed   | GitHub Actions secret `POSTHOG_PROJECT_TOKEN`                                                      | GoReleaser **ldflags** embed the `phc_` project token into release binaries (safe to embed; still never `phx_`). |
| CI verification | `POSTHOG_TEST_PROJECT_TOKEN`                                                                       | Optional secret for automated PostHog Logs checks.                                                               |
| Consent         | `AGENTCITY_TELEMETRY=on\|off`, `agentcity telemetry on\|off\|status`, installer / first-run prompt | Consent **gates all shipping**. CI / non-TTY defaults to off.                                                    |

See `AGENTS.md` and `docs/plans/Phase-2-Implementation-Plan.md` for the full observability contract.

## License

License TBD (MIT or Apache-2.0) — not yet committed.
