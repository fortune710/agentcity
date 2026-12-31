#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PORT="${AGENTCITY_E2E_PORT:-4176}"
CITY="${AGENTCITY_E2E_CITY_ROOT:-/tmp/agentcity-e2e-demo}"
BIN="${AGENTCITY_E2E_BIN:-$ROOT/agentcity}"
MARKER="$CITY/.agentcity-e2e-fixture"

if [[ -e "$CITY" ]]; then
  if [[ ! -f "$MARKER" ]]; then
    echo "refusing to delete unmarked city fixture at $CITY (missing $MARKER); remove it manually" >&2
    exit 1
  fi
  rm -rf "$CITY"
fi
mkdir -p "$CITY"
# Marker identifies this tree as an e2e fixture so later runs may safely replace it.
: >"$MARKER"
cat > "$CITY/main.go" <<'EOF'
package demo

func main() {}
EOF
mkdir -p "$CITY/web/src"
cat > "$CITY/web/src/App.tsx" <<'EOF'
export function App() {
  return null;
}
EOF
cat > "$CITY/README.md" <<'EOF'
# Demo city fixture
EOF

(cd "$ROOT" && make build)

"$BIN" init "$CITY" --name demo

python3 - "$CITY/.agentcity/city.json" <<'PY'
import json, sys
path = sys.argv[1]
with open(path, encoding="utf-8") as fh:
    data = json.load(fh)
data["cityId"] = "cty_demo"
data["name"] = "demo"
with open(path, "w", encoding="utf-8") as fh:
    json.dump(data, fh, indent=2)
    fh.write("\n")
PY

export AGENTCITY_TELEMETRY="${AGENTCITY_TELEMETRY:-off}"
exec "$BIN" up "$CITY" --port "$PORT" --host 127.0.0.1
