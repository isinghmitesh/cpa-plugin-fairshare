#!/bin/sh
# Team proxy setup for Claude Code, Codex and the Antigravity CLI (agy).
#
#   curl -fsSL <this file's URL> | FAIRSHARE_URL=https://<proxy> FAIRSHARE_KEY=sk-team-... sh
#   curl -fsSL <this file's URL> | sh -s -- --undo
#   wget -qO- <this file's URL> | FAIRSHARE_URL=https://<proxy> FAIRSHARE_KEY=sk-team-... sh
#
# The usage page gives each person this line with their key, the proxy address and
# the agy models (FAIRSHARE_AGY_MODEL, FAIRSHARE_AGY_MODELS) filled in. It downloads
# this file from GitHub at the tag of the plugin version the proxy runs.
#
# For each agent it finds in your home folder:
#   Claude Code  ~/.claude/settings.json: ANTHROPIC_BASE_URL and ANTHROPIC_AUTH_TOKEN under "env".
#   Codex        ~/.codex/config.toml: a "fairshare" model provider, made the default.
#   agy          ~/.gemini/antigravity-cli/settings.json: modelProvider "gemini", a default model
#                and team models. Your shell profile gets GOOGLE_GEMINI_BASE_URL and GEMINI_API_KEY.
# The key is saved once in ~/.config/fairshare/key, readable only by you. Each file is copied to
# <file>.fairshare-<time> before it changes. Run it again to change the key; --undo removes it all.
# The only network request is the key check against the team proxy.
set -eu

BASE="${FAIRSHARE_URL:-}"
AGY_MODEL="${FAIRSHARE_AGY_MODEL:-}"
AGY_MODELS="${FAIRSHARE_AGY_MODELS:-}"

MODE=install
case "${1:-}" in
  --undo|undo) MODE=undo ;;
  "") ;;
  *) echo "usage: setup.sh [--undo]" >&2; exit 2 ;;
esac

DIR="$HOME/.config/fairshare"
KEYFILE="$DIR/key"
STATE="$DIR/setup-state"
STAMP=$(date +%Y%m%d-%H%M%S)
BEGIN="# >>> fairshare >>>"
END="# <<< fairshare <<<"
CLAUDE_DIR="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"
CODEX_DIR="${CODEX_HOME:-$HOME/.codex}"
AGY_DIR="$HOME/.gemini/antigravity-cli"

say() { printf '%s\n' "$*"; }
die() { printf 'fairshare setup: %s\n' "$*" >&2; exit 1; }

case "$HOME" in *'"'*|*'\'*) die "your home folder path contains a quote or backslash; set up by hand" ;; esac

# State from the last install, so --undo removes exactly what was added.
state_get() { [ -f "$STATE" ] && sed -n "s/^$1=//p" "$STATE" | head -n 1 || true; }
if [ "$MODE" = undo ]; then
  s=$(state_get base); [ -n "$s" ] && BASE="$s"
  s=$(state_get agy_model); [ -n "$s" ] && AGY_MODEL="$s"
fi

# ---- JSON editing: osascript (macOS), node or python3. Same edit logic in each. ----
JS_EDIT='function fairshareEdit(text, ops) {
  text = (text || "").replace(/^\uFEFF/, "");
  var o = text.trim() ? JSON.parse(text) : {};
  if (o === null || typeof o !== "object" || Array.isArray(o)) throw new Error("not a JSON object");
  ops.forEach(function (x) {
    var op = x[0], path = x[1], cur = o;
    for (var j = 0; j < path.length - 1; j++) {
      var nx = cur[path[j]];
      if (nx === null || typeof nx !== "object" || Array.isArray(nx)) {
        if (op !== "set") return;
        nx = cur[path[j]] = {};
      }
      cur = nx;
    }
    var k = path[path.length - 1];
    if (op === "set") cur[k] = x[2];
    else if (op === "del") { if (x.length < 3 || JSON.stringify(cur[k]) === JSON.stringify(x[2])) delete cur[k]; }
    else if (op === "delprefix") { var t = cur[k]; if (t && typeof t === "object" && !Array.isArray(t)) Object.keys(t).forEach(function (n) { if (n.indexOf(x[2]) === 0) delete t[n]; }); }
    else if (op === "prune") { var p = cur[k]; if (p && typeof p === "object" && !Array.isArray(p) && Object.keys(p).length === 0) delete cur[k]; }
  });
  return JSON.stringify(o, null, 2) + "\n";
}'
JS_NODE='var fs = require("fs"); var f = process.argv[1], ops = JSON.parse(process.argv[2]);
var t = fs.existsSync(f) ? fs.readFileSync(f, "utf8") : "";
fs.writeFileSync(f, fairshareEdit(t, ops));'
JS_JXA='ObjC.import("Foundation");
function run(argv) {
  var f = argv[0], ops = JSON.parse(argv[1]), t = "";
  if ($.NSFileManager.defaultManager.fileExistsAtPath(f)) {
    var s = $.NSString.stringWithContentsOfFileEncodingError(f, $.NSUTF8StringEncoding, null);
    if (s.isNil()) throw new Error("cannot read " + f);
    t = ObjC.unwrap(s);
  }
  if (!$(fairshareEdit(t, ops)).writeToFileAtomicallyEncodingError(f, false, $.NSUTF8StringEncoding, null)) throw new Error("cannot write " + f);
  return "";
}'
PY_EDIT='import json, os, sys
f, ops = sys.argv[1], json.loads(sys.argv[2])
t = open(f, encoding="utf-8").read() if os.path.exists(f) else ""
t = t.lstrip("\ufeff")
o = json.loads(t) if t.strip() else {}
if not isinstance(o, dict): raise SystemExit("not a JSON object")
for x in ops:
    op, path, cur, ok = x[0], x[1], o, True
    for p in path[:-1]:
        nx = cur.get(p)
        if not isinstance(nx, dict):
            if op != "set": ok = False; break
            nx = cur[p] = {}
        cur = nx
    if not ok: continue
    k = path[-1]
    if op == "set": cur[k] = x[2]
    elif op == "del":
        if len(x) < 3 or (k in cur and cur[k] == x[2]): cur.pop(k, None)
    elif op == "delprefix" and isinstance(cur.get(k), dict):
        for n in [n for n in cur[k] if n.startswith(x[2])]: del cur[k][n]
    elif op == "prune" and isinstance(cur.get(k), dict) and not cur[k]: del cur[k]
open(f, "w", encoding="utf-8").write(json.dumps(o, indent=2, ensure_ascii=False) + "\n")'

JSON_TOOL="${FAIRSHARE_JSON_TOOL:-}"
if [ -z "$JSON_TOOL" ]; then
  if [ "$(uname -s)" = Darwin ] && command -v osascript >/dev/null 2>&1; then JSON_TOOL=jxa
  elif command -v node >/dev/null 2>&1; then JSON_TOOL=node
  elif command -v python3 >/dev/null 2>&1; then JSON_TOOL=python
  else JSON_TOOL=none
  fi
fi

json_edit() { # file ops-json
  case "$JSON_TOOL" in
    jxa) osascript -l JavaScript -e "$JS_EDIT
$JS_JXA" "$1" "$2" >/dev/null ;;
    node) node -e "$JS_EDIT
$JS_NODE" "$1" "$2" ;;
    python) python3 -c "$PY_EDIT" "$1" "$2" ;;
    *) return 3 ;;
  esac
}

# Drops the lines from BEGIN to END, and the one blank line the install put before BEGIN.
AWK_STRIP='
  $0 == b { skip = 1; pend = 0; next }
  $0 == e { skip = 0; next }
  skip { next }
  pend { print ""; pend = 0 }
  $0 == "" { pend = 1; next }
  { print }
  END { if (pend) print "" }'

backup() { if [ -f "$1" ]; then cp -p "$1" "$1.fairshare-$STAMP"; fi; }

# Writes through symlinks and keeps the file's permissions.
replace_with() { cat "$2" > "$1"; rm -f "$2"; }

strip_block() {
  [ -f "$1" ] || return 0
  grep -qF "$BEGIN" "$1" || return 0
  awk -v b="$BEGIN" -v e="$END" "$AWK_STRIP" "$1" > "$1.tg.$$" || return 1
  replace_with "$1" "$1.tg.$$"
}

# ---- Claude Code ----
claude_found() { command -v claude >/dev/null 2>&1 || [ -d "$CLAUDE_DIR" ]; }
claude_install() {
  f="$CLAUDE_DIR/settings.json"
  mkdir -p "$CLAUDE_DIR"
  backup "$f"
  json_edit "$f" "[[\"set\",[\"env\",\"ANTHROPIC_BASE_URL\"],\"$BASE\"],[\"set\",[\"env\",\"ANTHROPIC_AUTH_TOKEN\"],\"$KEY\"]]" || return 1
  chmod 600 "$f"
  say "  Claude Code: $f"
}
claude_undo() {
  f="$CLAUDE_DIR/settings.json"
  [ -f "$f" ] || return 0
  grep -q '"ANTHROPIC_AUTH_TOKEN"' "$f" || return 0
  backup "$f"
  ops="[[\"del\",[\"env\",\"ANTHROPIC_BASE_URL\"],\"$BASE\"]"
  [ -n "$KEY" ] && ops="$ops,[\"del\",[\"env\",\"ANTHROPIC_AUTH_TOKEN\"],\"$KEY\"]"
  json_edit "$f" "$ops,[\"prune\",[\"env\"]]]" || return 1
  say "  Claude Code: removed from $f"
}

# ---- Codex ----
codex_found() { command -v codex >/dev/null 2>&1 || [ -d "$CODEX_DIR" ]; }
codex_clean() {
  f="$1"
  [ -f "$f" ] || return 0
  awk -v b="$BEGIN" -v e="$END" '
    $0 == "model_provider = \"fairshare\" # fairshare" { next }
    /^# fairshare-previous: / { sub(/^# fairshare-previous: /, "") }
    '"$AWK_STRIP" "$f" > "$f.tg.$$" || return 1
  replace_with "$f" "$f.tg.$$"
}
codex_install() {
  f="$CODEX_DIR/config.toml"
  mkdir -p "$CODEX_DIR"
  backup "$f"
  codex_clean "$f" || return 1
  if [ -f "$f" ] && grep -q '^[[:space:]]*\[model_providers\.fairshare[].]' "$f"; then
    say "  Codex: skipped, $f already has its own [model_providers.fairshare]"
    return 0
  fi
  [ -f "$f" ] || : > "$f"
  awk -v url="$BASE/v1" -v keyfile="$KEYFILE" -v b="$BEGIN" -v e="$END" '
    !done && /^[ \t]*\[/ { print "model_provider = \"fairshare\" # fairshare"; done = 1 }
    !done && /^[ \t]*model_provider[ \t]*=/ { print "# fairshare-previous: " $0; next }
    { print }
    END {
      if (!done) print "model_provider = \"fairshare\" # fairshare"
      print ""
      print b
      print "[model_providers.fairshare]"
      print "name = \"Team proxy\""
      print "base_url = \"" url "\""
      print "wire_api = \"responses\""
      print "supports_websockets = false"
      print ""
      print "[model_providers.fairshare.auth]"
      print "command = \"/bin/cat\""
      print "args = [\"" keyfile "\"]"
      print e
    }' "$f" > "$f.tg.$$" || return 1
  replace_with "$f" "$f.tg.$$"
  say "  Codex: $f"
}
codex_undo() {
  f="$CODEX_DIR/config.toml"
  [ -f "$f" ] || return 0
  grep -qF "$BEGIN" "$f" || grep -q '# fairshare' "$f" || return 0
  backup "$f"
  codex_clean "$f" || return 1
  say "  Codex: removed from $f"
}

# ---- Antigravity CLI (agy) ----
agy_found() { command -v agy >/dev/null 2>&1 || [ -x "$HOME/.local/bin/agy" ] || [ -d "$AGY_DIR" ]; }
want_profile() {
  sh_name=$(basename "${SHELL:-sh}")
  case "$1" in
    "$HOME/.zshrc") [ "$sh_name" = zsh ] || [ -f "$1" ] ;;
    "$HOME/.bashrc") [ "$sh_name" = bash ] || [ -f "$1" ] ;;
    "$HOME/.bash_profile") [ "$sh_name" = bash ] && [ -f "$1" ] ;;
    *) return 1 ;;
  esac
}
agy_install() {
  f="$AGY_DIR/settings.json"
  mkdir -p "$AGY_DIR"
  backup "$f"
  ops="[[\"set\",[\"modelProvider\"],\"gemini\"],[\"delprefix\",[\"customModelsConfig\",\"customModels\"],\"team-\"]"
  [ -n "$AGY_MODEL" ] && ops="$ops,[\"set\",[\"model\"],\"$AGY_MODEL\"]"
  for m in $AGY_MODELS; do
    ops="$ops,[\"set\",[\"customModelsConfig\",\"customModels\",\"team-$m\"],{\"modelName\":\"gemini-api://$m\",\"label\":\"$m (team)\"}]"
  done
  json_edit "$f" "$ops,[\"prune\",[\"customModelsConfig\",\"customModels\"]],[\"prune\",[\"customModelsConfig\"]]]" || return 1
  say "  agy: $f"
  for p in "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile"; do
    want_profile "$p" || continue
    backup "$p"
    strip_block "$p" || return 1
    {
      printf '\n%s\n' "$BEGIN"
      printf 'export GOOGLE_GEMINI_BASE_URL="%s"\n' "$BASE"
      printf '%s\n' 'if [ -r "$HOME/.config/fairshare/key" ]; then export GEMINI_API_KEY="$(cat "$HOME/.config/fairshare/key")"; fi'
      printf '%s\n' "$END"
    } >> "$p"
    say "  agy: $p (GOOGLE_GEMINI_BASE_URL, GEMINI_API_KEY)"
  done
  case "$(basename "${SHELL:-sh}")" in
    zsh|bash|sh|dash) ;;
    *) say "  agy: add these to your shell's profile by hand:"
       say "    GOOGLE_GEMINI_BASE_URL=$BASE"
       say "    GEMINI_API_KEY=<the contents of $KEYFILE>" ;;
  esac
}
agy_undo() {
  f="$AGY_DIR/settings.json"
  if [ -f "$f" ] && grep -q '"modelProvider"' "$f"; then
    backup "$f"
    ops="[[\"del\",[\"modelProvider\"],\"gemini\"],[\"delprefix\",[\"customModelsConfig\",\"customModels\"],\"team-\"]"
    [ -n "$AGY_MODEL" ] && ops="$ops,[\"del\",[\"model\"],\"$AGY_MODEL\"]"
    json_edit "$f" "$ops,[\"prune\",[\"customModelsConfig\",\"customModels\"]],[\"prune\",[\"customModelsConfig\"]]]" || return 1
    say "  agy: removed from $f"
  fi
  for p in "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile"; do
    if [ -f "$p" ] && grep -qF "$BEGIN" "$p"; then
      backup "$p"
      strip_block "$p" || return 1
      say "  agy: removed from $p"
    fi
  done
}

# ---- main ----
[ "$JSON_TOOL" = none ] && die "needs python3 or node to edit JSON settings. Install python3 (for example: sudo apt install python3) and run this again."

if [ "$MODE" = undo ]; then
  KEY=$( [ -f "$KEYFILE" ] && cat "$KEYFILE" || true )
  say "Removing the team proxy setup:"
  claude_found && { claude_undo || say "  Claude Code: could not edit its settings, left as they were"; }
  codex_found && { codex_undo || say "  Codex: could not edit its config, left as it was"; }
  agy_found && { agy_undo || say "  agy: could not edit its settings, left as they were"; }
  rm -f "$KEYFILE" "$STATE"
  rmdir "$DIR" 2>/dev/null || true
  say "Done. Open a new terminal. Backups end in .fairshare-$STAMP"
  exit 0
fi

[ -n "$BASE" ] || die "set FAIRSHARE_URL to the team proxy address"
case "$BASE" in http://*|https://*) ;; *) die "FAIRSHARE_URL must start with https:// or http://" ;; esac
case "$BASE" in *[!A-Za-z0-9:/._-]*) die "FAIRSHARE_URL has unexpected characters" ;; esac
BASE="${BASE%/}"
case "$AGY_MODEL" in *[!A-Za-z0-9\ ._\(\)-]*) die "unexpected characters in the agy model name" ;; esac
case "$AGY_MODELS" in *[!A-Za-z0-9\ ._:-]*) die "unexpected characters in the agy model list" ;; esac

KEY="${FAIRSHARE_KEY:-}"
if [ -z "$KEY" ]; then
  if [ -f "$KEYFILE" ]; then
    KEY=$(cat "$KEYFILE")
  elif [ -r /dev/tty ]; then
    printf 'Team key (input hidden): ' > /dev/tty
    stty -echo < /dev/tty 2>/dev/null || true
    IFS= read -r KEY < /dev/tty || true
    stty echo < /dev/tty 2>/dev/null || true
    printf '\n' > /dev/tty
  fi
fi
[ -n "$KEY" ] || die "no key given; run it with FAIRSHARE_KEY=sk-team-..."
case "$KEY" in *[!A-Za-z0-9._-]*) die "that does not look like a team key" ;; esac

# Any API request checks the key. The model list is the cheapest one.
ME="$BASE/v1/models"
if command -v curl >/dev/null 2>&1; then
  code=$(curl -sS -o /dev/null -m 20 -w '%{http_code}' -H "Authorization: Bearer $KEY" "$ME" 2>/dev/null || true)
elif command -v wget >/dev/null 2>&1; then
  # GNU wget and BusyBox wget both print "  HTTP/1.1 200 OK" lines with -S. Keep the last.
  # GNU wget tries 20 times by default. BusyBox wget tries once and has no --tries.
  tries=""
  wget --help 2>&1 | grep -q -e '--tries' && tries="--tries=1"
  code=$(wget -S -O /dev/null -T 20 $tries --header "Authorization: Bearer $KEY" "$ME" 2>&1 | awk '$1 ~ /^HTTP\// { c = $2 } END { print c }' || true)
else
  die "needs curl or wget to check the key"
fi
case "$code" in
  200) ;;
  401) die "the team proxy did not accept that key" ;;
  *) die "could not reach $BASE (HTTP $code). Check the address, and that this computer can reach the proxy (VPN or tailnet)." ;;
esac

mkdir -p "$DIR"
chmod 700 "$DIR"
( umask 077; printf '%s' "$KEY" > "$KEYFILE" )
( umask 077; printf 'base=%s\nagy_model=%s\n' "$BASE" "$AGY_MODEL" > "$STATE" )

say "Setting up the team proxy at $BASE:"
found=0
if claude_found; then found=1; claude_install || say "  Claude Code: could not edit its settings, left as they were"; else say "  Claude Code: not found, skipped"; fi
if codex_found; then found=1; codex_install || say "  Codex: could not edit its config, left as it was"; else say "  Codex: not found, skipped"; fi
if agy_found; then found=1; agy_install || say "  agy: could not edit its settings, left as they were"; else say "  agy: not found, skipped"; fi
[ "$found" = 1 ] || say "  No supported agents found. Install one and run this again."
say "Done. Open a new terminal so agy picks up the new variables."
say "Backups end in .fairshare-$STAMP. To undo: curl -fsSL https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/setup.sh | sh -s -- --undo"
