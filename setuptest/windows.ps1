# Runs setup.ps1 the way a teammate does on real Windows: downloaded with irm
# and run as a scriptblock, once in Windows PowerShell 5.1 and once in
# PowerShell 7. It sets real user environment variables in the registry, so run
# it only on a throwaway machine such as a CI runner.
#
#   FAIRSHARE_URL and FAIRSHARE_KEY must point at a running core with the plugin,
#   and FAIRSHARE_SCRIPTS at an address that serves setup.ps1 as GitHub does.
#   scripts/smoke.sh sets all three:
#   bash scripts/smoke.sh <core> <library> windows amd64 pwsh -NoProfile -File setuptest/windows.ps1
$ErrorActionPreference = 'Stop'
$url = $env:FAIRSHARE_URL
$key = $env:FAIRSHARE_KEY
$scripts = $env:FAIRSHARE_SCRIPTS
if (-not $url -or -not $key -or -not $scripts) { throw 'Set FAIRSHARE_URL, FAIRSHARE_KEY and FAIRSHARE_SCRIPTS.' }
if ([Environment]::OSVersion.Platform -ne 'Win32NT') { throw 'This test only runs on Windows.' }

$script:fail = 0
function Check([bool]$ok, [string]$what, [string]$detail = '') {
  if ($ok) { Write-Output "PASS $what" } else { Write-Output "FAIL $what $detail"; $script:fail++ }
}
function UserVar([string]$n) { return [Environment]::GetEnvironmentVariable($n, 'User') }
function Canon([string]$path) { return (Get-Content -Raw -LiteralPath $path | ConvertFrom-Json | ConvertTo-Json -Depth 30 -Compress) }

$claudeJson = "{`r`n  `"env`": {`"FOO`": `"bar`"},`r`n  `"permissions`": {`"allow`": [`"Bash(dir:*)`"]}`r`n}`r`n"
$codexToml = "model = `"gpt-6.1-sol`"`r`nmodel_provider = `"openai`"`r`n`r`n[profiles.fast]`r`nmodel = `"gpt-6.1-luna`"`r`n"
$agyJson = "{`r`n  `"theme`": `"dark`",`r`n  `"model`": `"Gemini 3 Pro`"`r`n}`r`n"
$utf8 = New-Object System.Text.UTF8Encoding($false)
$download = "& ([scriptblock]::Create((irm '${scripts}setup.ps1')))"

foreach ($shell in @('powershell.exe', 'pwsh.exe')) {
  $ver = & $shell -NoProfile -Command '$PSVersionTable.PSVersion.ToString()'
  Write-Output "== $shell $ver"
  $h = Join-Path ([IO.Path]::GetTempPath()) ('fs-win-' + [guid]::NewGuid().ToString('N'))
  foreach ($d in @('.claude', '.codex', '.gemini\antigravity-cli')) { [void](New-Item -ItemType Directory -Force -Path (Join-Path $h $d)) }
  $claude = Join-Path $h '.claude\settings.json'
  $codex = Join-Path $h '.codex\config.toml'
  $agy = Join-Path $h '.gemini\antigravity-cli\settings.json'
  [IO.File]::WriteAllText($claude, $claudeJson, $utf8)
  [IO.File]::WriteAllText($codex, $codexToml, $utf8)
  [IO.File]::WriteAllText($agy, $agyJson, $utf8)
  [Environment]::SetEnvironmentVariable('GEMINI_API_KEY', 'my-own-google-key', 'User')

  # The child shell sees this folder as the user's home.
  $savedProfile = $env:USERPROFILE
  $env:USERPROFILE = $h
  foreach ($n in @('CLAUDE_CONFIG_DIR', 'CODEX_HOME', 'FAIRSHARE_KEY')) { Remove-Item "Env:$n" -ErrorAction SilentlyContinue }
  try {
    $out = (& $shell -NoProfile -NonInteractive -Command "$download -Url '$url' -Key '$key' -AgyModel 'Gemini 4 Hydrogen (High)'" 2>&1 | Out-String)
    Check ($out -match 'Claude Code' -and $out -notmatch 'could not') "install runs" $out
    $c = Get-Content -Raw -LiteralPath $claude | ConvertFrom-Json
    Check ($c.env.ANTHROPIC_BASE_URL -eq $url -and $c.env.ANTHROPIC_AUTH_TOKEN -eq $key -and $c.env.FOO -eq 'bar') "Claude Code settings point at the proxy"
    $t = [IO.File]::ReadAllText($codex)
    Check ($t.Contains('# >>> fairshare >>>') -and $t.Contains('env_key = "FAIRSHARE_KEY"')) "Codex config has the fairshare provider"
    $crlf = ([regex]::Matches($t, "`r`n")).Count
    $lf = ([regex]::Matches($t, "`n")).Count
    Check ($crlf -eq $lf) "Codex config keeps CRLF line endings" "crlf=$crlf lf=$lf"
    $a = Get-Content -Raw -LiteralPath $agy | ConvertFrom-Json
    Check ($a.theme -eq 'dark') "agy settings keep their other values"
    Check ($a.model -eq 'Gemini 4 Hydrogen (High)') "agy gets the default model from -AgyModel"
    Check ((UserVar 'FAIRSHARE_KEY') -eq $key) "FAIRSHARE_KEY is a user variable"
    Check ((UserVar 'GEMINI_API_KEY') -eq $key -and (UserVar 'GOOGLE_GEMINI_BASE_URL') -eq $url) "agy variables are set"

    $out = (& $shell -NoProfile -NonInteractive -Command "$download -Undo" 2>&1 | Out-String)
    Check ($out -notmatch 'could not') "undo runs" $out
    Check ([IO.File]::ReadAllText($codex) -ceq $codexToml) "undo restores the Codex config byte for byte"
    $orig = Join-Path $h 'orig.json'
    [IO.File]::WriteAllText($orig, $claudeJson, $utf8)
    Check ((Canon $claude) -ceq (Canon $orig)) "undo restores the Claude Code settings"
    Check ($null -eq (UserVar 'FAIRSHARE_KEY') -and $null -eq (UserVar 'GOOGLE_GEMINI_BASE_URL')) "undo removes the variables it added"
    Check ((UserVar 'GEMINI_API_KEY') -eq 'my-own-google-key') "undo puts back the earlier GEMINI_API_KEY"
    Check (-not (Test-Path -LiteralPath (Join-Path $h '.config\fairshare'))) "undo removes its state folder"

    $out = (& $shell -NoProfile -NonInteractive -Command "$download -Url '$url' -Key 'sk-team-0000wrong'" 2>&1 | Out-String)
    Check ($out -match 'did not accept that key' -and $null -eq (UserVar 'FAIRSHARE_KEY')) "a wrong key is refused and changes nothing"
  } finally {
    $env:USERPROFILE = $savedProfile
    foreach ($n in @('FAIRSHARE_KEY', 'GOOGLE_GEMINI_BASE_URL', 'GEMINI_API_KEY')) { [Environment]::SetEnvironmentVariable($n, $null, 'User') }
    Remove-Item -Recurse -Force -LiteralPath $h -ErrorAction SilentlyContinue
  }
}

# The usage page's Windows line, pasted into Command Prompt. It starts Windows
# PowerShell itself, so this also covers pasting it into PowerShell.
Write-Output "== the usage page's line in Command Prompt"
$h = Join-Path ([IO.Path]::GetTempPath()) ('fs-win-' + [guid]::NewGuid().ToString('N'))
[void](New-Item -ItemType Directory -Force -Path (Join-Path $h '.claude'))
$claude = Join-Path $h '.claude\settings.json'
$page = 'powershell -NoProfile -Command "[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072; & ([scriptblock]::Create((irm ' + $scripts + 'setup.ps1))) ARG"'
$bat = Join-Path $h 'line.cmd'
$savedProfile = $env:USERPROFILE
$env:USERPROFILE = $h
foreach ($n in @('CLAUDE_CONFIG_DIR', 'CODEX_HOME', 'FAIRSHARE_KEY')) { Remove-Item "Env:$n" -ErrorAction SilentlyContinue }
try {
  [IO.File]::WriteAllText($bat, '@' + $page.Replace('ARG', "-Url $url -Key $key -AgyModel 'Gemini 4 Hydrogen (High)' -AgyModels 'claude-opus-5-5 gpt-6.1-sol'") + "`r`n", $utf8)
  $out = (cmd.exe /d /c $bat 2>&1 | Out-String)
  $c = Get-Content -Raw -LiteralPath $claude | ConvertFrom-Json
  Check ($c.env.ANTHROPIC_BASE_URL -eq $url -and $c.env.ANTHROPIC_AUTH_TOKEN -eq $key) "install from Command Prompt" $out
  [IO.File]::WriteAllText($bat, '@' + $page.Replace('ARG', '-Undo') + "`r`n", $utf8)
  $out = (cmd.exe /d /c $bat 2>&1 | Out-String)
  $c = Get-Content -Raw -LiteralPath $claude | ConvertFrom-Json
  Check ($null -eq $c.env.ANTHROPIC_AUTH_TOKEN -and $null -eq (UserVar 'FAIRSHARE_KEY')) "undo from Command Prompt" $out
} finally {
  $env:USERPROFILE = $savedProfile
  foreach ($n in @('FAIRSHARE_KEY', 'GOOGLE_GEMINI_BASE_URL', 'GEMINI_API_KEY')) { [Environment]::SetEnvironmentVariable($n, $null, 'User') }
  Remove-Item -Recurse -Force -LiteralPath $h -ErrorAction SilentlyContinue
}

Write-Output "RESULT fail=$script:fail"
if ($script:fail) { exit 1 }
