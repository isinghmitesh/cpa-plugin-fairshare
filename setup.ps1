# Team proxy setup for Claude Code, Codex and the Antigravity CLI (agy) on Windows.
# Works in Windows PowerShell 5.1 and PowerShell 7. Paste into PowerShell:
#
#   & ([scriptblock]::Create((irm <this file's URL>))) -Url https://<proxy> -Key sk-team-...
#   & ([scriptblock]::Create((irm <this file's URL>))) -Undo
#
# The usage page gives each person this line with their key, the proxy address and
# the agy models (-AgyModel, -AgyModels) filled in. It downloads this file from
# GitHub at the tag of the plugin version the proxy runs.
#
# For each agent it finds:
#   Claude Code  %USERPROFILE%\.claude\settings.json: ANTHROPIC_BASE_URL and ANTHROPIC_AUTH_TOKEN under "env".
#   Codex        %USERPROFILE%\.codex\config.toml: a "fairshare" model provider, made the default.
#                Codex reads the key from the FAIRSHARE_KEY environment variable.
#   agy          %USERPROFILE%\.gemini\antigravity-cli\settings.json: modelProvider "gemini", a default
#                model and team models, plus the GOOGLE_GEMINI_BASE_URL and GEMINI_API_KEY variables.
# Environment variables are set for your Windows user, so new terminals get them. -Undo puts back
# any value they replaced. Each file is copied to <file>.fairshare-<time> before it changes.
# Run it again to change the key. The only network request is the key check against the team proxy.
param([string]$Key = "", [switch]$Undo, [string]$Url = "", [string]$AgyModel = "", [string]$AgyModels = "")

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

# Arguments win over the FAIRSHARE_* variables, which setup.sh reads too.
$Base = $Url
if (-not $Base -and $env:FAIRSHARE_URL) { $Base = $env:FAIRSHARE_URL }
if (-not $PSBoundParameters.ContainsKey("AgyModel") -and $env:FAIRSHARE_AGY_MODEL) { $AgyModel = $env:FAIRSHARE_AGY_MODEL }
if (-not $PSBoundParameters.ContainsKey("AgyModels") -and $env:FAIRSHARE_AGY_MODELS) { $AgyModels = $env:FAIRSHARE_AGY_MODELS }

$H = $env:USERPROFILE
if (-not $H) { $H = $HOME }
$Dir = [IO.Path]::Combine($H, ".config", "fairshare")
$StateFile = [IO.Path]::Combine($Dir, "setup-state")
$Stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$Begin = "# >>> fairshare >>>"
$End = "# <<< fairshare <<<"
$CodexLine = 'model_provider = "fairshare" # fairshare'
$PrevPrefix = "# fairshare-previous: "
$ClaudeDir = [IO.Path]::Combine($H, ".claude")
if ($env:CLAUDE_CONFIG_DIR) { $ClaudeDir = $env:CLAUDE_CONFIG_DIR }
$CodexDir = [IO.Path]::Combine($H, ".codex")
if ($env:CODEX_HOME) { $CodexDir = $env:CODEX_HOME }
$AgyDir = [IO.Path]::Combine($H, ".gemini", "antigravity-cli")
$EnvNames = @("FAIRSHARE_KEY", "GOOGLE_GEMINI_BASE_URL", "GEMINI_API_KEY")
# Tests point this at a file instead of the Windows user environment.
$EnvFile = $env:FAIRSHARE_USER_ENV_FILE
$Utf8 = New-Object System.Text.UTF8Encoding $false

function Say([string]$s) { Write-Host $s }

# ---- Files ----
function Read-Text([string]$f) {
  if ([IO.File]::Exists($f)) { return [IO.File]::ReadAllText($f) }
  return ""
}
# Writes through symlinks and keeps the file's permissions. No byte order mark.
function Write-Text([string]$f, [string]$t) { [IO.File]::WriteAllText($f, $t, $Utf8) }
function Backup([string]$f) {
  if ([IO.File]::Exists($f)) { [IO.File]::Copy($f, $f + ".fairshare-" + $Stamp, $true) }
}
function Get-Newline([string]$t) {
  if ($t.Contains("`r`n")) { return "`r`n" }
  return "`n"
}
function Split-Lines([string]$t) {
  $list = New-Object System.Collections.Generic.List[string]
  if ($t.Length -gt 0) {
    foreach ($l in $t.Split([char]10)) { $list.Add($l.TrimEnd([char]13)) }
    if ($t[$t.Length - 1] -eq [char]10) { $list.RemoveAt($list.Count - 1) }
  }
  return , $list
}
function Join-Lines($list, [string]$nl) {
  if ($list.Count -eq 0) { return "" }
  return [string]::Join($nl, $list.ToArray()) + $nl
}
# Drops the lines from Begin to End, and the one blank line the install put before Begin.
function Remove-Block([string]$t) {
  $out = New-Object System.Collections.Generic.List[string]
  $skip = $false
  $pend = $false
  foreach ($l in (Split-Lines $t)) {
    if ($l -ceq $Begin) { $skip = $true; $pend = $false; continue }
    if ($l -ceq $End) { $skip = $false; continue }
    if ($skip) { continue }
    if ($pend) { $out.Add(""); $pend = $false }
    if ($l -eq "") { $pend = $true; continue }
    $out.Add($l)
  }
  if ($pend) { $out.Add("") }
  return Join-Lines $out (Get-Newline $t)
}

# ---- Environment variables for the Windows user, and for this window ----
function Get-UserEnv([string]$n) {
  if ($EnvFile) {
    if (-not [IO.File]::Exists($EnvFile)) { return $null }
    foreach ($l in [IO.File]::ReadAllLines($EnvFile)) {
      if ($l.StartsWith($n + "=", [StringComparison]::Ordinal)) { return $l.Substring($n.Length + 1) }
    }
    return $null
  }
  return [Environment]::GetEnvironmentVariable($n, [EnvironmentVariableTarget]::User)
}
function Set-UserEnv([string]$n, $v) {
  if ($EnvFile) {
    $keep = New-Object System.Collections.Generic.List[string]
    if ([IO.File]::Exists($EnvFile)) {
      foreach ($l in [IO.File]::ReadAllLines($EnvFile)) {
        if (-not $l.StartsWith($n + "=", [StringComparison]::Ordinal)) { $keep.Add($l) }
      }
    }
    if ($null -ne $v) { $keep.Add($n + "=" + $v) }
    [IO.File]::WriteAllLines($EnvFile, $keep.ToArray())
  } elseif ($null -ne $v) {
    [Environment]::SetEnvironmentVariable($n, [string]$v, [EnvironmentVariableTarget]::User)
  } else {
    [Environment]::SetEnvironmentVariable($n, [NullString]::Value, [EnvironmentVariableTarget]::User)
  }
  if ($null -ne $v) { Set-Item -LiteralPath ("Env:" + $n) -Value ([string]$v) }
  else { Remove-Item -LiteralPath ("Env:" + $n) -ErrorAction SilentlyContinue }
}

# State from the last install, so -Undo removes exactly what was added.
function Read-State {
  $s = @{}
  if ([IO.File]::Exists($StateFile)) {
    foreach ($l in [IO.File]::ReadAllLines($StateFile)) {
      $i = $l.IndexOf("=")
      if ($i -gt 0) { $s[$l.Substring(0, $i)] = $l.Substring($i + 1) }
    }
  }
  return $s
}

# ---- JSON: a small parser and writer, so key order and formatting stay predictable ----
# Objects are ordered and case-sensitive. Numbers keep their original text.
$JsonWs = [regex]'\G[ \t\r\n]*'
$JsonStr = [regex]'\G"((?:[^"\\\u0000-\u001F]|\\["\\/bfnrt]|\\u[0-9a-fA-F]{4})*)"'
$JsonNum = [regex]'\G-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?'
$JsonUnesc = [regex]'\\(?:u([0-9a-fA-F]{4})|(["\\/bfnrt]))'
$JsonUnescEval = [System.Text.RegularExpressions.MatchEvaluator] {
  param($m)
  if ($m.Groups[1].Success) { return [string][char][Convert]::ToInt32($m.Groups[1].Value, 16) }
  $c = $m.Groups[2].Value
  if ($c -ceq "b") { return [string][char]8 }
  if ($c -ceq "f") { return [string][char]12 }
  if ($c -ceq "n") { return [string][char]10 }
  if ($c -ceq "r") { return [string][char]13 }
  if ($c -ceq "t") { return [string][char]9 }
  return $c
}
$JsonEsc = [regex]'["\\\u0000-\u001F]'
$JsonEscEval = [System.Text.RegularExpressions.MatchEvaluator] {
  param($m)
  $c = $m.Value
  if ($c -ceq '"') { return '\"' }
  if ($c -ceq '\') { return '\\' }
  $n = [int][char]$c
  if ($n -eq 8) { return '\b' }
  if ($n -eq 12) { return '\f' }
  if ($n -eq 10) { return '\n' }
  if ($n -eq 13) { return '\r' }
  if ($n -eq 9) { return '\t' }
  return ('\u{0:x4}' -f $n)
}
function New-JsonObject { return , ([System.Collections.Specialized.OrderedDictionary]::new([StringComparer]::Ordinal)) }
function Skip-JsonWs($st) { $st.i += $JsonWs.Match($st.s, $st.i).Length }
function Get-JsonChar($st) {
  if ($st.i -lt $st.s.Length) { return [string]$st.s[$st.i] }
  return ""
}
function Read-JsonValue($st) {
  Skip-JsonWs $st
  $c = Get-JsonChar $st
  if ($c -ceq "{") {
    $st.i += 1
    $o = New-JsonObject
    Skip-JsonWs $st
    if ((Get-JsonChar $st) -ceq "}") { $st.i += 1; return , $o }
    while ($true) {
      Skip-JsonWs $st
      $m = $JsonStr.Match($st.s, $st.i)
      if (-not $m.Success) { throw ("bad JSON: expected a name at character " + $st.i) }
      $st.i += $m.Length
      $k = $JsonUnesc.Replace($m.Groups[1].Value, $JsonUnescEval)
      Skip-JsonWs $st
      if ((Get-JsonChar $st) -cne ":") { throw ("bad JSON: expected : at character " + $st.i) }
      $st.i += 1
      $v = Read-JsonValue $st
      $o[$k] = $v
      Skip-JsonWs $st
      $c = Get-JsonChar $st
      $st.i += 1
      if ($c -ceq ",") { continue }
      if ($c -ceq "}") { return , $o }
      throw ("bad JSON: expected , or } at character " + ($st.i - 1))
    }
  }
  if ($c -ceq "[") {
    $st.i += 1
    $a = New-Object System.Collections.ArrayList
    Skip-JsonWs $st
    if ((Get-JsonChar $st) -ceq "]") { $st.i += 1; return , $a }
    while ($true) {
      $v = Read-JsonValue $st
      [void]$a.Add($v)
      Skip-JsonWs $st
      $c = Get-JsonChar $st
      $st.i += 1
      if ($c -ceq ",") { continue }
      if ($c -ceq "]") { return , $a }
      throw ("bad JSON: expected , or ] at character " + ($st.i - 1))
    }
  }
  if ($c -ceq '"') {
    $m = $JsonStr.Match($st.s, $st.i)
    if (-not $m.Success) { throw ("bad JSON: bad string at character " + $st.i) }
    $st.i += $m.Length
    return $JsonUnesc.Replace($m.Groups[1].Value, $JsonUnescEval)
  }
  foreach ($w in @("true", "false", "null")) {
    if ([string]::CompareOrdinal($st.s, $st.i, $w, 0, $w.Length) -eq 0) {
      $st.i += $w.Length
      if ($w -ceq "true") { return $true }
      if ($w -ceq "false") { return $false }
      return $null
    }
  }
  $m = $JsonNum.Match($st.s, $st.i)
  if ($m.Success -and $m.Length -gt 0) {
    $st.i += $m.Length
    return [pscustomobject]@{ JsonNumber = $m.Value }
  }
  throw ("bad JSON: unexpected character at " + $st.i)
}
function Write-JsonString($sb, [string]$s) {
  [void]$sb.Append('"').Append($JsonEsc.Replace($s, $JsonEscEval)).Append('"')
}
# Same layout as JSON.stringify(value, null, 2).
function Write-JsonValue($sb, $v, [string]$ind) {
  if ($null -eq $v) { [void]$sb.Append("null"); return }
  if ($v -is [bool]) {
    if ($v) { [void]$sb.Append("true") } else { [void]$sb.Append("false") }
    return
  }
  if ($v -is [string]) { Write-JsonString $sb $v; return }
  $in = $ind + "  "
  # get_Count() and get_Keys(): on a dictionary, $v.Count would read a JSON key named "Count".
  if ($v -is [System.Collections.IDictionary]) {
    if ($v.get_Count() -eq 0) { [void]$sb.Append("{}"); return }
    [void]$sb.Append("{")
    $first = $true
    foreach ($k in @($v.get_Keys())) {
      if (-not $first) { [void]$sb.Append(",") }
      $first = $false
      [void]$sb.Append("`n").Append($in)
      Write-JsonString $sb ([string]$k)
      [void]$sb.Append(": ")
      Write-JsonValue $sb $v[$k] $in
    }
    [void]$sb.Append("`n").Append($ind).Append("}")
    return
  }
  if ($v -is [System.Collections.IList]) {
    if ($v.Count -eq 0) { [void]$sb.Append("[]"); return }
    [void]$sb.Append("[")
    for ($j = 0; $j -lt $v.Count; $j++) {
      if ($j -gt 0) { [void]$sb.Append(",") }
      [void]$sb.Append("`n").Append($in)
      Write-JsonValue $sb $v[$j] $in
    }
    [void]$sb.Append("`n").Append($ind).Append("]")
    return
  }
  if ($null -ne $v.PSObject.Properties["JsonNumber"]) { [void]$sb.Append($v.JsonNumber); return }
  if ($v -is [int] -or $v -is [long] -or $v -is [double] -or $v -is [decimal]) {
    [void]$sb.Append(([IFormattable]$v).ToString($null, [Globalization.CultureInfo]::InvariantCulture))
    return
  }
  throw ("cannot write a " + $v.GetType().FullName + " as JSON")
}
function Format-Json($v) {
  $sb = New-Object System.Text.StringBuilder
  Write-JsonValue $sb $v ""
  return $sb.ToString()
}
# ops: lists of (op, path, value). set creates missing objects on the path; del removes a key,
# only if it still holds the value when one is given; delprefix removes keys starting with
# the value from an object; prune removes an object that is empty.
function Edit-JsonFile([string]$f, $ops) {
  $text = Read-Text $f
  if ($text.Length -gt 0 -and $text[0] -eq [char]0xFEFF) { $text = $text.Substring(1) }
  if ($text.Trim().Length -gt 0) {
    $st = @{ s = $text; i = 0 }
    $o = Read-JsonValue $st
    Skip-JsonWs $st
    if ($st.i -lt $text.Length) { throw ("bad JSON: extra text at character " + $st.i) }
    if (-not ($o -is [System.Collections.IDictionary])) { throw "not a JSON object" }
  } else {
    $o = New-JsonObject
  }
  foreach ($x in $ops) {
    $op = $x[0]
    $path = @($x[1])
    $cur = $o
    $ok = $true
    for ($j = 0; $j -lt $path.Count - 1; $j++) {
      $nx = $null
      if ($cur.Contains($path[$j])) { $nx = $cur[$path[$j]] }
      if (-not ($nx -is [System.Collections.IDictionary])) {
        if ($op -cne "set") { $ok = $false; break }
        $nx = New-JsonObject
        $cur[$path[$j]] = $nx
      }
      $cur = $nx
    }
    if (-not $ok) { continue }
    $k = $path[$path.Count - 1]
    if ($op -ceq "set") { $cur[$k] = $x[2] }
    elseif ($op -ceq "del") {
      if ($cur.Contains($k) -and ($x.Count -lt 3 -or (Format-Json $cur[$k]) -ceq (Format-Json $x[2]))) { $cur.Remove($k) }
    } elseif ($op -ceq "delprefix") {
      $t = $null
      if ($cur.Contains($k)) { $t = $cur[$k] }
      if ($t -is [System.Collections.IDictionary]) {
        foreach ($n in @($t.get_Keys())) { if (([string]$n).StartsWith($x[2], [StringComparison]::Ordinal)) { $t.Remove($n) } }
      }
    } elseif ($op -ceq "prune") {
      if ($cur.Contains($k) -and $cur[$k] -is [System.Collections.IDictionary] -and $cur[$k].get_Count() -eq 0) { $cur.Remove($k) }
    }
  }
  Write-Text $f ((Format-Json $o) + "`n")
}
function New-Ops { return , (New-Object System.Collections.ArrayList) }

function Find-Command([string]$n) { return $null -ne (Get-Command $n -ErrorAction SilentlyContinue) }

# ---- Claude Code ----
function Test-Claude { return (Find-Command "claude") -or [IO.Directory]::Exists($ClaudeDir) }
function Install-Claude {
  $f = [IO.Path]::Combine($ClaudeDir, "settings.json")
  [void][IO.Directory]::CreateDirectory($ClaudeDir)
  $ops = New-Ops
  [void]$ops.Add(@("set", @("env", "ANTHROPIC_BASE_URL"), $Base))
  [void]$ops.Add(@("set", @("env", "ANTHROPIC_AUTH_TOKEN"), $Key))
  Backup $f
  Edit-JsonFile $f $ops
  Say ("  Claude Code: " + $f)
}
function Undo-Claude([string]$oldKey) {
  $f = [IO.Path]::Combine($ClaudeDir, "settings.json")
  if (-not (Read-Text $f).Contains('"ANTHROPIC_AUTH_TOKEN"')) { return }
  $ops = New-Ops
  [void]$ops.Add(@("del", @("env", "ANTHROPIC_BASE_URL"), $Base))
  if ($oldKey) { [void]$ops.Add(@("del", @("env", "ANTHROPIC_AUTH_TOKEN"), $oldKey)) }
  [void]$ops.Add(@("prune", @("env")))
  Backup $f
  Edit-JsonFile $f $ops
  Say ("  Claude Code: removed from " + $f)
}

# ---- Codex ----
function Test-Codex { return (Find-Command "codex") -or [IO.Directory]::Exists($CodexDir) }
function Clear-Codex([string]$t) {
  $out = New-Object System.Collections.Generic.List[string]
  foreach ($l in (Split-Lines $t)) {
    if ($l -ceq $CodexLine) { continue }
    if ($l.StartsWith($PrevPrefix, [StringComparison]::Ordinal)) { $l = $l.Substring($PrevPrefix.Length) }
    $out.Add($l)
  }
  return Remove-Block (Join-Lines $out (Get-Newline $t))
}
function Install-Codex {
  $f = [IO.Path]::Combine($CodexDir, "config.toml")
  [void][IO.Directory]::CreateDirectory($CodexDir)
  $orig = Read-Text $f
  $nl = Get-Newline $orig
  $t = Clear-Codex $orig
  Backup $f
  if ([regex]::IsMatch($t, '(?m)^[ \t]*\[model_providers\.fairshare[\].]')) {
    if ($t -cne $orig) { Write-Text $f $t }
    Say ("  Codex: skipped, " + $f + " already has its own [model_providers.fairshare]")
    return
  }
  $out = New-Object System.Collections.Generic.List[string]
  $done = $false
  foreach ($l in (Split-Lines $t)) {
    if (-not $done -and $l -cmatch '^[ \t]*\[') { $out.Add($CodexLine); $done = $true }
    if (-not $done -and $l -cmatch '^[ \t]*model_provider[ \t]*=') { $out.Add($PrevPrefix + $l); continue }
    $out.Add($l)
  }
  if (-not $done) { $out.Add($CodexLine) }
  foreach ($l in @("", $Begin, "[model_providers.fairshare]", 'name = "Team proxy"', ('base_url = "' + $Base + '/v1"'),
      'env_key = "FAIRSHARE_KEY"', 'wire_api = "responses"', "supports_websockets = false", $End)) { $out.Add($l) }
  Write-Text $f (Join-Lines $out $nl)
  Say ("  Codex: " + $f)
}
function Undo-Codex {
  $f = [IO.Path]::Combine($CodexDir, "config.toml")
  $orig = Read-Text $f
  if (-not ($orig.Contains($Begin) -or $orig.Contains("# fairshare"))) { return }
  Backup $f
  Write-Text $f (Clear-Codex $orig)
  Say ("  Codex: removed from " + $f)
}

# ---- Antigravity CLI (agy) ----
function Test-Agy {
  return (Find-Command "agy") -or [IO.File]::Exists([IO.Path]::Combine($H, ".local", "bin", "agy.exe")) -or [IO.Directory]::Exists($AgyDir)
}
function Install-Agy {
  $f = [IO.Path]::Combine($AgyDir, "settings.json")
  [void][IO.Directory]::CreateDirectory($AgyDir)
  $ops = New-Ops
  [void]$ops.Add(@("set", @("modelProvider"), "gemini"))
  [void]$ops.Add(@("delprefix", @("customModelsConfig", "customModels"), "team-"))
  if ($AgyModel) { [void]$ops.Add(@("set", @("model"), $AgyModel)) }
  foreach ($m in ($AgyModels -split " ")) {
    if (-not $m) { continue }
    $e = New-JsonObject
    $e["modelName"] = "gemini-api://" + $m
    $e["label"] = $m + " (team)"
    [void]$ops.Add(@("set", @("customModelsConfig", "customModels", ("team-" + $m)), $e))
  }
  [void]$ops.Add(@("prune", @("customModelsConfig", "customModels")))
  [void]$ops.Add(@("prune", @("customModelsConfig")))
  Backup $f
  Edit-JsonFile $f $ops
  Say ("  agy: " + $f)
  Set-TeamEnv "GOOGLE_GEMINI_BASE_URL" $Base
  Set-TeamEnv "GEMINI_API_KEY" $Key
  Say "  agy: GOOGLE_GEMINI_BASE_URL and GEMINI_API_KEY set for your Windows user"
}
function Undo-Agy {
  $f = [IO.Path]::Combine($AgyDir, "settings.json")
  if (-not (Read-Text $f).Contains('"modelProvider"')) { return }
  $ops = New-Ops
  [void]$ops.Add(@("del", @("modelProvider"), "gemini"))
  [void]$ops.Add(@("delprefix", @("customModelsConfig", "customModels"), "team-"))
  if ($AgyModel) { [void]$ops.Add(@("del", @("model"), $AgyModel)) }
  [void]$ops.Add(@("prune", @("customModelsConfig", "customModels")))
  [void]$ops.Add(@("prune", @("customModelsConfig")))
  Backup $f
  Edit-JsonFile $f $ops
  Say ("  agy: removed from " + $f)
}

# Sets a user variable and remembers it in the state, with the value it replaced.
function Set-TeamEnv([string]$n, [string]$v) {
  $cur = Get-UserEnv $n
  $was = $State["set." + $n]
  if (-not $State.Contains("prev." + $n) -and $cur -and ($null -eq $was -or $cur -cne $was)) { $State["prev." + $n] = $cur }
  $State["set." + $n] = $v
  Save-State
  Set-UserEnv $n $v
}
function Save-State {
  $lines = New-Object System.Collections.Generic.List[string]
  foreach ($k in @($State.Keys)) { $lines.Add($k + "=" + $State[$k]) }
  [void][IO.Directory]::CreateDirectory($Dir)
  [IO.File]::WriteAllLines($StateFile, $lines.ToArray())
}

function Invoke-Setup {
  if ($PSVersionTable.PSVersion.Major -ge 6 -and -not $IsWindows -and -not $EnvFile) {
    throw "this script is for Windows. On a Mac or Linux, use setup.sh instead."
  }
  $old = Read-State
  if ($Undo) {
    if ($old["base"]) { $Base = $old["base"] }
    if ($null -ne $old["agy_model"]) { $AgyModel = $old["agy_model"] }
    $oldKey = $old["set.FAIRSHARE_KEY"]
    Say "Removing the team proxy setup:"
    if (Test-Claude) { try { Undo-Claude $oldKey } catch { Say ("  Claude Code: could not edit its settings (" + $_.Exception.Message + "), left as they were") } }
    if (Test-Codex) { try { Undo-Codex } catch { Say ("  Codex: could not edit its config (" + $_.Exception.Message + "), left as it was") } }
    if (Test-Agy) { try { Undo-Agy } catch { Say ("  agy: could not edit its settings (" + $_.Exception.Message + "), left as they were") } }
    foreach ($n in $EnvNames) {
      $was = $old["set." + $n]
      if ($null -eq $was -or (Get-UserEnv $n) -cne $was) { continue }
      if ($old.ContainsKey("prev." + $n)) {
        Set-UserEnv $n $old["prev." + $n]
        Say ("  " + $n + ": put back your previous value")
      } else {
        Set-UserEnv $n $null
        Say ("  " + $n + ": removed")
      }
    }
    if ([IO.File]::Exists($StateFile)) { [IO.File]::Delete($StateFile) }
    if ([IO.Directory]::Exists($Dir) -and @([IO.Directory]::GetFileSystemEntries($Dir)).Count -eq 0) { [IO.Directory]::Delete($Dir) }
    Say ("Done. Close and reopen your terminal app. Backups end in .fairshare-" + $Stamp)
    return
  }

  if (-not $Base) { throw "set FAIRSHARE_URL to the team proxy address" }
  if ($Base -notmatch '^https?://[A-Za-z0-9:/._-]+$') { throw "FAIRSHARE_URL must be an https:// or http:// address" }
  $Base = $Base.TrimEnd("/")
  if ($AgyModel -notmatch '^[A-Za-z0-9 ._()-]*$') { throw "unexpected characters in the agy model name" }
  if ($AgyModels -notmatch '^[A-Za-z0-9 ._:-]*$') { throw "unexpected characters in the agy model list" }

  if (-not $Key) { $Key = $env:FAIRSHARE_KEY }
  if (-not $Key) { $Key = Get-UserEnv "FAIRSHARE_KEY" }
  if (-not $Key) {
    $ss = Read-Host -AsSecureString "Team key (input hidden)"
    $Key = (New-Object System.Net.NetworkCredential("", $ss)).Password
  }
  if (-not $Key) { throw "no key given. Run it with -Key sk-team-..." }
  $Key = $Key.Trim()
  if ($Key -notmatch '^[A-Za-z0-9._-]+$') { throw "that does not look like a team key" }

  $code = 0
  # Windows PowerShell 5.1 may not offer TLS 1.2 by default. PowerShell 7 ignores this.
  try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12 } catch { }
  try {
    $r = Invoke-WebRequest -UseBasicParsing -TimeoutSec 20 -Uri ($Base + "/v1/models") -Headers @{ Authorization = ("Bearer " + $Key) }
    $code = [int]$r.StatusCode
  } catch {
    $resp = $_.Exception.Response
    if ($null -ne $resp) { $code = [int]$resp.StatusCode }
  }
  if ($code -eq 401) { throw "the team proxy did not accept that key" }
  if ($code -ne 200) { throw ("could not reach " + $Base + " (HTTP " + $code + "). Check the address, and that this computer can reach the proxy (VPN or tailnet).") }

  $State = [ordered]@{ base = $Base; agy_model = $AgyModel }
  foreach ($n in $EnvNames) {
    foreach ($k in @(("prev." + $n), ("set." + $n))) { if ($old.ContainsKey($k)) { $State[$k] = $old[$k] } }
  }
  Set-TeamEnv "FAIRSHARE_KEY" $Key

  Say ("Setting up the team proxy at " + $Base + ":")
  $found = $false
  if (Test-Claude) {
    $found = $true
    try { Install-Claude } catch { Say ("  Claude Code: could not edit its settings (" + $_.Exception.Message + "), left as they were") }
  } else { Say "  Claude Code: not found, skipped" }
  if (Test-Codex) {
    $found = $true
    try { Install-Codex } catch { Say ("  Codex: could not edit its config (" + $_.Exception.Message + "), left as it was") }
  } else { Say "  Codex: not found, skipped" }
  if (Test-Agy) {
    $found = $true
    try { Install-Agy } catch { Say ("  agy: could not edit its settings (" + $_.Exception.Message + "), left as they were") }
  } else { Say "  agy: not found, skipped" }
  if (-not $found) { Say "  No supported agents found. Install one and run this again." }
  Say "Done. This window is ready. Close and reopen your terminal app, and restart editors such as VS Code, so they get the new variables."
  Say ("Backups end in .fairshare-" + $Stamp + ". To undo:")
  Say "  & ([scriptblock]::Create((irm https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/setup.ps1))) -Undo"
}

try {
  Invoke-Setup
} catch {
  Write-Host ("fairshare setup: " + $_.Exception.Message) -ForegroundColor Red
  $global:LASTEXITCODE = 1
}
