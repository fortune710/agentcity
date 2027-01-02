#!/usr/bin/env bash
# Builds the production stack, runs it here with a throwaway MongoDB and Caddy's
# own certificate for "localhost", checks that it answers, and removes it.
set -euo pipefail
cd "$(dirname "$0")/../.."

env_file="$(mktemp)"
compose=(docker compose -p agentcity-smoke --env-file "$env_file"
  -f compose.production.yaml -f deploy/compose.smoke.yaml)

cleanup() {
  local status=$?
  if ((status != 0)); then "${compose[@]}" logs --tail 40 server caddy >&2 || true; fi
  "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  rm -f "$env_file"
  exit "$status"
}
trap cleanup EXIT

cat >"$env_file" <<ENV
SITE_ADDRESS=localhost
PUBLIC_URL=https://localhost:58443
MONGODB_URI=mongodb://mongo:27017
SESSION_TOKEN_SECRET=$(openssl rand -hex 32)
GITHUB_OAUTH_CLIENT_ID=smoke-client-id
GITHUB_OAUTH_CLIENT_SECRET=smoke-client-secret
ENV

"${compose[@]}" up -d --build --wait

fetch() { curl --silent --insecure --noproxy '*' --max-time 10 "$@"; }
status_of() { fetch --output /dev/null --write-out '%{http_code}' "$@"; }
expect() { # what, got, wanted
  [[ "$2" == *"$3"* ]] || { echo "FAIL $1: got '$2'" >&2; exit 1; }
  echo "ok   $1"
}

expect "health through Caddy" "$(status_of https://localhost:58443/healthz)" 200
expect "HTTP redirects to HTTPS" "$(status_of http://localhost:58080/)" 308
expect "city page serves the web app" \
  "$(fetch https://localhost:58443/c/cty_000000000000000000000000)" '<div id="root">'
expect "API reaches the server" \
  "$(fetch https://localhost:58443/v1/auth/github/config)" smoke-client-id
expect "private city is not public" \
  "$(status_of https://localhost:58443/v1/cities/cty_000000000000000000000000)" 404
