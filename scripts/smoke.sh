#!/usr/bin/env bash
# Starts a real CLIProxyAPI core with a built Fair Share library and checks the
# plugin through the core's HTTP API. CI runs it on Mac, Linux and Windows.
#
#   scripts/smoke.sh <cli-proxy-api binary> <plugin library> <goos> <goarch> [command...]
#
# If a command follows, it runs after the checks pass, while the core is still
# up, with FAIRSHARE_URL and FAIRSHARE_KEY set to the core and a working key, and
# FAIRSHARE_SCRIPTS set to a local address that serves this checkout's setup.sh
# and setup.ps1 the way GitHub serves them to teammates.
#
# Everything lives in a temporary folder that is deleted afterwards. No upstream
# accounts are configured, so no model request leaves the machine.
set -euo pipefail

CORE=$1 LIB=$2 OS=$3 ARCH=$4
PORT=${SMOKE_PORT:-18417}
URL="http://127.0.0.1:$PORT"
W=$(mktemp -d)

# The core is a native program, so on Windows it needs C:/... paths, not /tmp/...
native() { if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else printf '%s' "$1"; fi; }

mkdir -p "$W/plugins/$OS/$ARCH" "$W/auth"
cp "$LIB" "$W/plugins/$OS/$ARCH/"
MGMT="smoke-$RANDOM-$RANDOM-$RANDOM"
ON=sk-team-smokeonsmokeonsmokeon00
OFF=sk-team-smokeoffsmokeoffsmokeof

cat >"$W/config.yaml" <<EOF
config-version: 8
server:
  host: "127.0.0.1"
  port: $PORT
  kv-store:
    disabled: true
management:
  secret-key: "$MGMT"
oauth:
  auth-dir: "$(native "$W/auth")"
plugins:
  enabled: true
  dir: "$(native "$W/plugins")"
  configs:
    fairshare:
      enabled: true
      data_file: "$(native "$W/usage.jsonl")"
      limit_5h: 5
      users:
        - {name: smoke-on, key: $ON}
        - {name: smoke-off, key: $OFF, disabled: true}
EOF

"$CORE" -config "$(native "$W/config.yaml")" >"$W/core.log" 2>&1 &
PID=$!
stop() {
  kill "$PID" 2>/dev/null || true
  if command -v taskkill >/dev/null 2>&1; then taskkill //F //IM "$(basename "$CORE")" >/dev/null 2>&1 || true; fi
  sleep 1
  rm -rf "$W" 2>/dev/null || true
}
fail() {
  echo "FAIL: $*" >&2
  echo "--- core log" >&2
  tail -n "${SMOKE_LOG_LINES:-60}" "$W/core.log" >&2 || true
  stop
  exit 1
}
trap stop EXIT
trap 'exit 1' INT TERM HUP PIPE

for _ in $(seq 1 60); do
  curl -fsS -o /dev/null "$URL/v0/management/plugins" -H "Authorization: Bearer $MGMT" 2>/dev/null && break
  sleep 1
done

# req <method> <path> <key> [body]: sets CODE and BODY
# REQ_HEADER adds one more request header. Response headers go to $W/headers.
req() {
  local args=(-sS -o "$W/body" -D "$W/headers" -w '%{http_code}' -X "$1" "$URL$2")
  [ -n "${3:-}" ] && args+=(-H "Authorization: Bearer $3")
  [ -n "${REQ_HEADER:-}" ] && args+=(-H "$REQ_HEADER")
  [ -n "${4:-}" ] && args+=(-H 'Content-Type: application/json' -d "$4")
  CODE=$(curl "${args[@]}") || fail "curl $1 $2"
  BODY=$(cat "$W/body")
}
expect() { # <code> <text the body must contain> <what>
  [ "$CODE" = "$1" ] || fail "$3: wanted HTTP $1, got $CODE: ${BODY:0:300}"
  case "$BODY" in *"$2"*) ;; *) fail "$3: body lacks '$2': ${BODY:0:300}" ;; esac
  echo "ok: $3"
}

req GET /v0/management/plugins "$MGMT"
[ "$CODE" = 200 ] || fail "plugin list: HTTP $CODE"
node -e '
  const p = JSON.parse(process.argv[1]).plugins.find(x => x.id === "fairshare");
  if (!p || !p.registered) { console.error(JSON.stringify(p || "fairshare missing")); process.exit(1); }
  if (p.version && !/^\d/.test(p.version)) process.exit(1);
' "$BODY" || fail "fairshare is not registered"
echo "ok: the core loaded and registered fairshare"

REQ_HEADER="X-Fairshare-Usage: 1" req GET /v1/models "$ON"
expect 200 '"smoke-on"' "a team key reads its own usage from the model list"
grep -qi '^X-Fairshare-Usage: 1' "$W/headers" || fail "the usage answer lacks its X-Fairshare-Usage header"

REQ_HEADER="X-Fairshare-Usage: 1" req GET /v1/models sk-team-notarealkeynotarealkey
[ "$CODE" = 401 ] || fail "an unknown key got its model list: HTTP $CODE"
echo "ok: the core refuses an unknown key before the plugin answers"

req GET /v1/models "$ON"
expect 200 '"object"' "without the header the model list is the core's own"
case "$BODY" in *smoke-on*) fail "the plugin changed a plain model list: ${BODY:0:300}" ;; esac

req GET /v0/resource/plugins/fairshare/usage ""
expect 200 '<title>Team usage</title>' "the usage page is served"

# The plugin store allows only static pages on the public resource routes.
for gone in me setup.sh setup.ps1; do
  req GET "/v0/resource/plugins/fairshare/$gone" "$ON"
  [ "$CODE" = 404 ] || fail "/v0/resource/plugins/fairshare/$gone is still served: HTTP $CODE"
done
echo "ok: the only resource route is the usage page"

chat='{"model":"claude-sonnet-5-5","messages":[{"role":"user","content":"hi"}]}'
req POST /v1/chat/completions "$OFF" "$chat"
expect 403 'smoke-off is disabled' "a disabled person's request is refused by the plugin"

req POST /v1/chat/completions "$ON" "$chat"
case "$CODE" in 401 | 403) fail "an allowed person was refused: HTTP $CODE: ${BODY:0:300}" ;; esac
case "$BODY" in *fairshare_*) fail "the plugin refused an allowed person: ${BODY:0:300}" ;; esac
echo "ok: an allowed person's request passes the plugin (HTTP $CODE, no upstream account configured)"

echo "smoke test passed on $OS/$ARCH"

if [ $# -gt 4 ]; then
  # Serves setup.sh and setup.ps1 as raw.githubusercontent.com does: the
  # committed bytes as text/plain.
  SPORT=$((PORT + 1))
  node -e '
    const fs = require("fs"), path = require("path");
    require("http").createServer((q, s) => {
      const f = path.basename(q.url);
      if (f !== "setup.sh" && f !== "setup.ps1") { s.writeHead(404); return s.end(); }
      s.writeHead(200, { "Content-Type": "text/plain; charset=utf-8" });
      s.end(fs.readFileSync(path.join(process.argv[1], f)));
    }).listen(+process.argv[2], "127.0.0.1");
  ' "$(native "$PWD")" "$SPORT" &
  SPID=$!
  for _ in $(seq 1 20); do curl -fsS -o /dev/null "http://127.0.0.1:$SPORT/setup.ps1" 2>/dev/null && break; sleep 0.5; done
  echo "--- running: ${*:5}"
  FAIRSHARE_URL=$URL FAIRSHARE_KEY=$ON FAIRSHARE_SCRIPTS="http://127.0.0.1:$SPORT/" "${@:5}" || { kill "$SPID" 2>/dev/null; fail "${*:5}"; }
  kill "$SPID" 2>/dev/null || true
fi
