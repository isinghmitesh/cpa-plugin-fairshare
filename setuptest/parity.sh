#!/bin/sh
# Runs setup.sh (node JSON) and setup.ps1 (pwsh) on identical fixture homes and compares.
# FAIRSHARE_URL=https://<proxy> FAIRSHARE_KEY=sk-team-... [PWSH=/path/to/pwsh] sh setuptest/parity.sh
P=$(cd "$(dirname "$0")/.." && pwd)
PW="${PWSH:-pwsh}"
URL="${FAIRSHARE_URL:?set FAIRSHARE_URL to the proxy}"
KEY="${FAIRSHARE_KEY:?set FAIRSHARE_KEY to a working team key}"
AM="Gemini 4 Hydrogen (High)"
AMS="claude-opus-5-5 claude-sonnet-5-5 gpt-6.1-sol"
T=$(mktemp -d)
A="$T/a"; B="$T/b"; O="$T/orig"
for d in "$A" "$B" "$O"; do sh "$P/setuptest/fixture.sh" "$d"; done
printf 'GEMINI_API_KEY=my-own-google-key\n' > "$T/userenv"
pass=0; fail=0
ok() { pass=$((pass+1)); echo "PASS $*"; }
bad() { fail=$((fail+1)); echo "FAIL $*"; }
same() { if cmp -s "$1" "$2"; then ok "$3"; else bad "$3"; diff "$1" "$2" | head -20; fi; }

runps() { # home args...
  h="$1"; shift
  env -i PATH="$PATH" HOME="$h" USERPROFILE="$h" TERM=dumb FAIRSHARE_USER_ENV_FILE="$T/userenv" \
    FAIRSHARE_URL="$URL" FAIRSHARE_AGY_MODEL="$AM" FAIRSHARE_AGY_MODELS="$AMS" \
    "$PW" -NoProfile -NonInteractive -Command "& ([scriptblock]::Create([IO.File]::ReadAllText('$P/setup.ps1'))) $*" 2>&1
}
runsh() { # home args...
  h="$1"; shift
  env -i PATH="$PATH" HOME="$h" SHELL=/bin/zsh FAIRSHARE_URL="$URL" FAIRSHARE_AGY_MODEL="$AM" FAIRSHARE_AGY_MODELS="$AMS" \
    FAIRSHARE_JSON_TOOL=node FAIRSHARE_KEY="$KEY" sh "$P/setup.sh" "$@" 2>&1
}

echo "== install"
runsh "$A" >/dev/null
runps "$B" -Key "$KEY" | tee "$T/ps-install.txt"
same "$A/.claude/settings.json" "$B/.claude/settings.json" "claude settings match the Mac script"
same "$A/.gemini/antigravity-cli/settings.json" "$B/.gemini/antigravity-cli/settings.json" "agy settings match the Mac script"
sed -e '/^\[model_providers.fairshare.auth\]$/,/^args = /d' "$A/.codex/config.toml" | grep -v '^$' > "$T/a-codex"
grep -v '^env_key = ' "$B/.codex/config.toml" | grep -v '^$' > "$T/b-codex"
same "$T/a-codex" "$T/b-codex" "codex config matches apart from how the key is read"
grep -q '^env_key = "FAIRSHARE_KEY"$' "$B/.codex/config.toml" && ok "codex reads FAIRSHARE_KEY" || bad "codex env_key"
grep -qx "FAIRSHARE_KEY=$KEY" "$T/userenv" && grep -qx "GEMINI_API_KEY=$KEY" "$T/userenv" && grep -qx "GOOGLE_GEMINI_BASE_URL=$URL" "$T/userenv" && ok "user variables set" || { bad "user variables"; cat "$T/userenv"; }
grep -q '^prev.GEMINI_API_KEY=my-own-google-key$' "$B/.config/fairshare/setup-state" && ok "previous GEMINI_API_KEY remembered" || bad "prev not remembered"

echo "== second install changes nothing"
mkdir -p "$T/snap"; for f in .claude/settings.json .codex/config.toml .gemini/antigravity-cli/settings.json; do cp "$B/$f" "$T/snap/$(echo $f | tr / _)"; done
cp "$T/userenv" "$T/snap/userenv"; cp "$B/.config/fairshare/setup-state" "$T/snap/state"
runps "$B" >/dev/null   # no -Key: uses the saved FAIRSHARE_KEY
for f in .claude/settings.json .codex/config.toml .gemini/antigravity-cli/settings.json; do same "$T/snap/$(echo $f | tr / _)" "$B/$f" "rerun keeps $f"; done
same "$T/snap/userenv" "$T/userenv" "rerun keeps user variables"
same "$T/snap/state" "$B/.config/fairshare/setup-state" "rerun keeps state, including the previous GEMINI_API_KEY"

echo "== undo"
runsh "$A" --undo >/dev/null
runps "$B" -Undo | tee "$T/ps-undo.txt"
same "$A/.claude/settings.json" "$B/.claude/settings.json" "claude undo matches the Mac script"
same "$A/.gemini/antigravity-cli/settings.json" "$B/.gemini/antigravity-cli/settings.json" "agy undo matches the Mac script"
same "$O/.codex/config.toml" "$B/.codex/config.toml" "codex undo restores the file byte for byte"
node -e 'const fs=require("fs");const a=JSON.parse(fs.readFileSync(process.argv[1]));const b=JSON.parse(fs.readFileSync(process.argv[2]));process.exit(JSON.stringify(a)===JSON.stringify(b)?0:1)' "$O/.claude/settings.json" "$B/.claude/settings.json" && ok "claude undo equals the original" || bad "claude undo content"
[ "$(cat "$T/userenv")" = "GEMINI_API_KEY=my-own-google-key" ] && ok "undo put back GEMINI_API_KEY and removed the rest" || { bad "undo env"; cat "$T/userenv"; }
[ ! -e "$B/.config/fairshare" ] && ok "fairshare folder removed" || { bad "folder left"; ls -la "$B/.config/fairshare"; }
ls "$B/.claude/" | grep -q 'settings.json.fairshare-' && ok "backups made" || bad "no backups"

echo "== CRLF codex config"
C="$T/crlf"; sh "$P/setuptest/fixture.sh" "$C"; printf 'model = "x"\r\nmodel_provider = "openai"\r\n\r\n[profiles.a]\r\nmodel = "y"\r\n' > "$C/.codex/config.toml"; cp "$C/.codex/config.toml" "$T/crlf-orig"
runps "$C" -Key "$KEY" >/dev/null
[ "$(grep -c $'\r$' "$C/.codex/config.toml")" = "$(wc -l < "$C/.codex/config.toml" | tr -d ' ')" ] && ok "CRLF kept on every line" || { bad "mixed line endings"; cat -A "$C/.codex/config.toml" 2>/dev/null || od -c "$C/.codex/config.toml" | head; }
runps "$C" -Undo >/dev/null
same "$T/crlf-orig" "$C/.codex/config.toml" "CRLF codex undo restores byte for byte"

echo "== numbers keep their text, broken JSON is left alone"
N="$T/num"; sh "$P/setuptest/fixture.sh" "$N"
printf '{"big": 29384756102938475610, "tiny": 1e-7, "dec": 1.50}\n' > "$N/.claude/settings.json"
printf '{"theme": "dark",, }\n' > "$N/.gemini/antigravity-cli/settings.json"; cp "$N/.gemini/antigravity-cli/settings.json" "$T/broken-orig"
runps "$N" -Key "$KEY" | tee "$T/ps-num.txt" | grep -E 'agy|Claude'
grep -q '"big": 29384756102938475610' "$N/.claude/settings.json" && grep -q '"tiny": 1e-7' "$N/.claude/settings.json" && grep -q '"dec": 1.50' "$N/.claude/settings.json" && ok "numbers kept as written" || { bad "numbers"; cat "$N/.claude/settings.json"; }
same "$T/broken-orig" "$N/.gemini/antigravity-cli/settings.json" "broken agy settings left untouched"
grep -q 'GEMINI_API_KEY' "$T/userenv" && grep -qx "GEMINI_API_KEY=my-own-google-key" "$T/userenv" && ok "agy variables not set when its settings failed" || { bad "agy env after failure"; cat "$T/userenv"; }
runps "$N" -Undo >/dev/null

echo "== key problems"
W="$T/wrong"; sh "$P/setuptest/fixture.sh" "$W"; mkdir -p "$T/w-orig"; cp -R "$W/." "$T/w-orig/"
runps "$W" -Key sk-team-0000wrong | tee "$T/ps-wrong.txt"
grep -q 'did not accept that key' "$T/ps-wrong.txt" && ok "wrong key refused" || bad "wrong key message"
diff -r "$T/w-orig" "$W" -x .local -x .cache -x .config -x .dotnet >/dev/null && [ ! -e "$W/.config/fairshare" ] && ok "wrong key changed nothing" || bad "wrong key changed files"
env -i PATH="$PATH" HOME="$W" USERPROFILE="$W" TERM=dumb FAIRSHARE_USER_ENV_FILE="$T/userenv-x" FAIRSHARE_URL=http://127.0.0.1:9 \
  "$PW" -NoProfile -NonInteractive -Command "& ([scriptblock]::Create([IO.File]::ReadAllText('$P/setup.ps1'))) -Key $KEY" 2>&1 | tee "$T/ps-unreach.txt"
grep -q 'that this computer can reach the proxy' "$T/ps-unreach.txt" && ok "unreachable proxy explained" || bad "unreachable message"
runps "$W" "-Key 'sk-team-x;calc'" | grep -q 'does not look like a team key' && ok "odd characters in the key refused" || bad "key validation"
env -i PATH="$PATH" HOME="$W" TERM=dumb FAIRSHARE_URL="$URL" "$PW" -NoProfile -NonInteractive -Command "& ([scriptblock]::Create([IO.File]::ReadAllText('$P/setup.ps1'))) -Key $KEY" 2>&1 | grep -q 'On a Mac or Linux, use setup.sh' && ok "refuses to run outside Windows" || bad "non-Windows guard"

echo "RESULT pass=$pass fail=$fail"
if [ "$fail" = 0 ]; then rm -rf "$T"; else echo "files kept in $T"; exit 1; fi
