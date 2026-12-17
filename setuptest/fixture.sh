#!/bin/sh
# fixture.sh <home>: realistic existing configs with awkward JSON content.
H="$1"
mkdir -p "$H/.claude" "$H/.codex" "$H/.gemini/antigravity-cli"
cat > "$H/.claude/settings.json" <<'EOF'
{
  "env": {"FOO": "bar"},
  "permissions": {"allow": ["Bash(ls:*)", "Read(~/.zshrc)"], "deny": []},
  "Count": 3,
  "Keys": {"a": 1},
  "text": "caf\u00e9 \ud83d\ude00 \"q\" back\\slash tab\t nl\n ctl\u001b slash\/",
  "nums": [0, -1, 2.5, 100],
  "empty": {},
  "nested": [[], [{}], {"x": null, "y": true, "z": false}],
  "Überkey": "ok"
}
EOF
cat > "$H/.codex/config.toml" <<'EOF'
model = "gpt-6.1-sol"
model_provider = "openai"
approval_policy = "on-request"

[profiles.fast]
model = "gpt-6.1-luna"

[mcp_servers.docs]
command = "docs-mcp"
EOF
cat > "$H/.gemini/antigravity-cli/settings.json" <<'EOF'
{
  "theme": "dark",
  "model": "Gemini 3 Pro",
  "customModelsConfig": {"customModels": {"mine": {"modelName": "gemini-api://x", "label": "Mine"}}}
}
EOF
