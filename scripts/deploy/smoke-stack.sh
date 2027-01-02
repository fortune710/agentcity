#!/usr/bin/env bash
# Builds the production stack, runs it here with a throwaway MongoDB and Caddy's
# own certificate for "localhost", checks that it answers, and removes it.
set -euo pipefail
cd "$(dirname "$0")/../.."

env_file="$(mktemp)"
haproxy_cfg="$(mktemp)"
compose=(docker compose -p agentcity-smoke --env-file "$env_file"
  -f compose.production.yaml -f deploy/compose.smoke.yaml)

cleanup() {
  local status=$?
  if ((status != 0)); then "${compose[@]}" logs --tail 40 server caddy >&2 || true; fi
  "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  rm -f "$env_file" "$haproxy_cfg"
  exit "$status"
}
trap cleanup EXIT

# The example routes as a whole config, for "localhost" on unprivileged ports.
{
  printf 'defaults\n    timeout connect 5s\n    timeout client 60s\n    timeout server 60s\n'
  sed -e 's/city\.example\.com/localhost/g' -e 's/bind :80$/bind 127.0.0.1:10080/' \
    -e 's/bind :443$/bind 127.0.0.1:10443/' deploy/haproxy/agentcity.cfg.example
} >"$haproxy_cfg"
chmod 644 "$haproxy_cfg"

cat >"$env_file" <<ENV
SMOKE_HAPROXY_CFG=$haproxy_cfg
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

expect "HTTPS through HAProxy" "$(status_of https://localhost:10443/healthz)" 200
expect "HTTP through HAProxy redirects" \
  "$(status_of -H 'Host: localhost' http://127.0.0.1:10080/)" 308
expect "health through Caddy" "$(status_of https://localhost:58443/healthz)" 200
expect "HTTP redirects to HTTPS" "$(status_of http://localhost:58080/)" 308
page="$(fetch https://localhost:58443/c/cty_000000000000000000000000)"
expect "city page serves the web app" "$page" '<div id="root">'
# The page names the current build, whose files never change under their names.
headers_of() { fetch --head "$1" | tr '[:upper:]' '[:lower:]'; }
asset="$(grep -o '/assets/[^"]*\.js' <<<"$page" | head -n 1)"
expect "the page is checked for again" \
  "$(headers_of https://localhost:58443/)" "cache-control: no-cache"
expect "a built file is kept" \
  "$(headers_of "https://localhost:58443$asset")" "cache-control: public, max-age=31536000, immutable"
expect "a file of an old build is missing, not the page" \
  "$(status_of https://localhost:58443/assets/index-gone.js)" 404
[[ "$(headers_of https://localhost:58443/assets/index-gone.js)" != *immutable* ]] ||
  { echo "FAIL a missing file would be kept" >&2; exit 1; }
expect "API reaches the server" \
  "$(fetch https://localhost:58443/v1/auth/github/config)" smoke-client-id

# A real city: refused while private, and served once the same one is public.
city=cty_000000000000000000000001
mongo_do() {
  "${compose[@]}" exec -T mongo mongosh --quiet agentcity --eval "$1" >/dev/null </dev/null
}
mongo_do "db.cities.insertOne({ _id: '$city', ownerId: 'usr_smoke', name: 'smoke',
  visibility: 'private', members: [], version: NumberLong(1) })"
expect "a private city is refused" "$(status_of "https://localhost:58443/v1/cities/$city")" 401
mongo_do "db.cities.updateOne({ _id: '$city' }, { \$set: { visibility: 'public' } })"
expect "the same city, made public, is served" \
  "$(status_of "https://localhost:58443/v1/cities/$city")" 200
