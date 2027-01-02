# Production deployment (shared VPS)

AgentCity's sync server and website run on a VPS shared with other projects.
Public ports 80 and 443 belong to a **host-level HAProxy** that routes by
hostname; this app never binds a public port.

```text
public :80  ──HAProxy (HTTP, Host header)──▶ 127.0.0.1:58080 ─▶ caddy :80
public :443 ──HAProxy (TCP, SNI passthrough)▶ 127.0.0.1:58443 ─▶ caddy :443
                          caddy ─▶ server :8080 ─▶ redis, managed MongoDB
```

- Source lives at `/root/agentcity`; Compose project `agentcity`
  (`compose.production.yaml`).
- Caddy terminates TLS and obtains its own certificate, so HAProxy never holds
  it. It serves the web app and forwards `/v1/*` and `/healthz` to the server.
- HAProxy sends a PROXY header (`send-proxy-v2`, HTTPS backend only) so that
  rate limits apply per visitor, not to everyone at once.
- Redis is private to this stack and keeps nothing on disk. MongoDB is managed
  (for example Atlas) and named by `MONGODB_URI`; back it up there.
- Loopback ports follow the other projects on the host (trace `18080`/`18443`,
  keepsafe `28080`/`28443`, ghost-hands `38080`/`38443`, speaker-swarm
  `48080`/`48443`).

## Before the first deployment

1. **GitHub OAuth app.** Create one with **Enable Device Flow** ticked (the CLI
   signs in with it) and the callback URL
   `https://<hostname>/v1/auth/github/callback` (the website signs in with it).
2. **MongoDB.** Create the database and a user limited to it, and allow the
   VPS's address. Copy the connection string.
3. **HAProxy.** Add this app's routes to the host's HAProxy config using
   `deploy/haproxy/agentcity.cfg.example`, including `send-proxy-v2` on the
   HTTPS backend (and not on the HTTP one). Validate with `haproxy -c -f /etc/haproxy/haproxy.cfg` and reload.
4. **DNS.** Point the hostname's A/AAAA record at the VPS.
5. **Checkout.** On the VPS: `git clone <repo> /root/agentcity`, stay on `main`
   and keep it clean. `git fetch origin main` must work without a prompt.
6. **Secrets.** In the repository's `production` Environment:

| Secret | Value |
| --- | --- |
| `VPS_SSH_PRIVATE_KEY` | The VPS deploy SSH key. |
| `VPS_SSH_KNOWN_HOSTS` | The pinned host key of the VPS. |
| `VPS_SSH_TARGET` | `user@host` for SSH, for example `root@203.0.113.10`. |
| `SITE_ADDRESS` | Public hostname only: no scheme, port or path. |
| `MONGODB_URI` | The MongoDB connection string. |
| `SESSION_TOKEN_SECRET` | At least 32 characters: `openssl rand -hex 32`. |
| `AGENTCITY_GITHUB_OAUTH_CLIENT_ID` | Client ID of the OAuth app. |
| `AGENTCITY_GITHUB_OAUTH_CLIENT_SECRET` | Client secret of the OAuth app. |
| `POSTHOG_PROJECT_TOKEN` | Optional. A `phc_` project token; server logs ship there. |
| `POSTHOG_HOST` | Optional. `https://us.i.posthog.com` unless in the EU. |

GitHub does not allow secret names that start with `GITHUB_`, hence the
`AGENTCITY_` prefix. A value may not contain a single quote or a newline
(percent-encode a quote in a MongoDB password as `%27`). Enter secrets in
GitHub's UI or a private terminal, never in a command line or a pull request.
`.env.example` lists every setting the server reads.

## Deploying

Merge to `main`. When CI succeeds, the `Production Deployment` workflow runs; it
can also be started by hand from `main`. Require a reviewer on the `production`
Environment if a person should approve each deployment.

On the VPS, `scripts/deploy/remote-deploy.sh`:

1. Requires a clean checkout on `main` and fast-forwards to the CI-tested commit
   only if it is on `origin/main` and newer than the deployed one.
2. Checks that the HAProxy config is valid and HAProxy is running. It never
   reloads it.
3. Checks the new settings with `docker compose config` before they replace
   `.env.production`.
4. Runs `docker compose up -d --build --wait`, then checks Caddy's config, the
   server's health, and HTTPS on `127.0.0.1:58443`.
5. Records the commit in `.git/agentcity-deployed-revision`, then removes the
   images this stack's build replaced. It never touches other projects' images.

The runner then checks the public `/healthz` and the HTTP redirect through
HAProxy.

## Using the server

```bash
agentcity login --host https://<hostname>
agentcity sync
```

City pages are at `https://<hostname>/c/<cityId>`. Any other page only says
where city pages are.

## Operations

```bash
cd /root/agentcity
docker compose --env-file .env.production -f compose.production.yaml ps
docker compose --env-file .env.production -f compose.production.yaml logs -f server caddy
```

- **Rollback:** deploys only move forward. Revert the commit on `main` and let
  CI and the deploy run.
- **Certificates:** Caddy renews them and keeps them in the `caddy_data` volume.
  Do not delete that volume (`down -v`) in production.
- **Session secret:** changing `SESSION_TOKEN_SECRET` signs everyone out.
- **Disk:** each service keeps at most three 10 MB log files. Docker's build
  cache is shared by every project on the host, so the deploy leaves it alone.
- **Checking the stack locally:** `scripts/deploy/smoke-stack.sh`.
