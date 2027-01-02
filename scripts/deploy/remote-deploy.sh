#!/usr/bin/env bash
# Runs on the VPS: .github/workflows/deploy.yml feeds it to `ssh ... bash` after
# writing .env.production.next into the checkout.
# Usage: remote-deploy.sh <commit> <public hostname> [checkout]
set -euo pipefail

# Everything is inside main so that bash has read the whole script before
# anything runs: `docker compose exec` reads stdin, which is the script itself.
main() {
  local deploy_sha="$1" site_address="$2"
  [[ "$deploy_sha" =~ ^[0-9a-f]{40}$ ]]
  cd "${3:-/root/agentcity}"
  trap 'rm -f .env.production.next' EXIT
  test "$(git branch --show-current)" = main
  git diff --quiet
  git diff --cached --quiet
  test -f .env.production.next
  export GIT_TERMINAL_PROMPT=0
  git fetch --quiet origin main
  # Only fast-forward to a commit that is on main and newer than what is
  # deployed, so an old re-run can never roll the VPS backwards.
  git merge-base --is-ancestor "$deploy_sha" origin/main
  git merge-base --is-ancestor HEAD "$deploy_sha"
  git merge --quiet --ff-only "$deploy_sha"
  test "$(git rev-parse HEAD)" = "$deploy_sha"
  # The shared ingress is managed on the host; it must already be valid and
  # running with this app's routes (see docs/production-deployment.md).
  haproxy -c -f /etc/haproxy/haproxy.cfg
  systemctl is-active --quiet haproxy

  export AGENTCITY_VERSION="${deploy_sha:0:12}"
  compose() {
    local env_file="$1"
    shift
    docker compose --env-file "$env_file" -f compose.production.yaml "$@"
  }
  # Validate the new settings before they replace the live ones.
  compose .env.production.next config --quiet
  mv -f .env.production.next .env.production
  compose .env.production up -d --build --wait --remove-orphans
  compose .env.production exec -T caddy caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
  compose .env.production exec -T server /server --healthcheck

  # HTTPS on the loopback port HAProxy forwards to. On the first deploy Caddy
  # needs a moment to obtain its certificate.
  local attempt
  for attempt in $(seq 1 24); do
    if curl --fail --silent --show-error --connect-timeout 5 --max-time 15 --noproxy '*' \
      --resolve "$site_address:58443:127.0.0.1" --output /dev/null \
      "https://$site_address:58443/healthz"; then
      printf '%s\n' "$deploy_sha" >.git/agentcity-deployed-revision.next
      mv -f .git/agentcity-deployed-revision.next .git/agentcity-deployed-revision
      # Each build leaves the images it replaced. Remove this stack's only:
      # other projects share the host, so never prune without the filter.
      docker image prune --force --filter label=com.docker.compose.project=agentcity >/dev/null ||
        echo "Deployed, but old images could not be removed." >&2
      return 0
    fi
    sleep "${RETRY_SECONDS:-5}"
  done
  echo "Health check failed on 127.0.0.1:58443 after attempt $attempt; the new stack is left running for diagnosis." >&2
  return 1
}

main "$@"
