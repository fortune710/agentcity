#!/usr/bin/env bash
# Tests remote-deploy.sh on a throwaway checkout, with stand-ins for docker,
# haproxy, systemctl and curl. It is fed to bash on stdin, as over ssh.
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/remote-deploy.sh"
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT

mkdir "$root/bin"
cat >"$root/bin/docker" <<'STUB'
#!/bin/sh
cat >/dev/null # like `compose exec`, which reads stdin
echo "docker $*" >>"$CALLS"
case "$*" in *config*) [ -z "$BAD_CONFIG" ] ;; esac
STUB
for tool in haproxy systemctl; do
  printf '#!/bin/sh\necho "%s $*" >>"$CALLS"\n' "$tool" >"$root/bin/$tool"
done
printf '#!/bin/sh\necho "curl $*" >>"$CALLS"\n[ -z "$BAD_HEALTH" ]\n' >"$root/bin/curl"
chmod +x "$root/bin/"*
export PATH="$root/bin:$PATH" CALLS="$root/calls" BAD_CONFIG='' BAD_HEALTH=''
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com

git init -q -b main "$root/origin"
commit() {
  echo "$1" >"$root/origin/file"
  git -C "$root/origin" add -A && git -C "$root/origin" commit -qm "$1"
  git -C "$root/origin" rev-parse HEAD
}
echo '.env.*' >"$root/origin/.gitignore"
first=$(commit one)
git clone -q "$root/origin" "$root/vps"
second=$(commit two)
git -C "$root/origin" switch -qc side && side=$(commit side) && git -C "$root/origin" switch -q main
git -C "$root/vps" fetch -q origin side

deploy() { # commit, value of the new env file
  echo "VALUE=$2" >"$root/vps/.env.production.next"
  : >"$CALLS"
  bash -se -- "$1" city.example.com "$root/vps" <"$script" >"$root/out" 2>&1
}
fail() { echo "FAIL $1" >&2; cat "$root/out" >&2; exit 1; }
head_is() { [[ "$(git -C "$root/vps" rev-parse HEAD)" == "$1" ]]; }
env_is() { [[ "$(cat "$root/vps/.env.production")" == "VALUE=$1" ]]; }

deploy "$second" new || fail "a newer commit on main deploys"
head_is "$second" && env_is new || fail "the checkout and settings move"
grep -q 'up -d --build --wait' "$CALLS" || fail "the stack is started"
grep -q -- '--resolve city.example.com:58443:127.0.0.1' "$CALLS" || fail "HTTPS is checked after docker read stdin"
[[ "$(cat "$root/vps/.git/agentcity-deployed-revision")" == "$second" ]] || fail "the revision is recorded"
echo "ok   deploys a newer commit on main"

# The host is shared: only this stack's superseded images may go.
prune='docker image prune --force --filter label=com.docker.compose.project=agentcity'
grep -qx -- "$prune" "$CALLS" || fail "superseded images of this stack are removed"
[[ "$(grep -c prune "$CALLS")" == 1 ]] || fail "nothing else is pruned"
! BAD_HEALTH=1 RETRY_SECONDS=0 deploy "$second" new || fail "an unhealthy stack was reported deployed"
! grep -q prune "$CALLS" || fail "images were removed although the stack is unhealthy"
echo "ok   removes only its own old images, and only after a healthy deploy"

! deploy "$first" old || fail "an older commit was deployed"
head_is "$second" && env_is new && [[ ! -e "$root/vps/.env.production.next" ]] || fail "rollback changed something"
echo "ok   refuses to go back to an older commit"

! deploy "$side" side || fail "a commit outside main was deployed"
head_is "$second" && env_is new || fail "a side commit changed something"
echo "ok   refuses a commit that is not on main"

echo changed >"$root/vps/file"
! deploy "$second" dirty || fail "a dirty checkout was deployed"
git -C "$root/vps" checkout -q file
echo "ok   refuses a dirty checkout"

! BAD_CONFIG=1 deploy "$second" broken || fail "a broken configuration was deployed"
env_is new || fail "the live settings were replaced"
! grep -q 'up -d' "$CALLS" || fail "a broken configuration was started"
echo "ok   keeps the live settings when the new ones do not parse"
