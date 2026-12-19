# Fair Share

Fair Share is a [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) plugin for teams that pool their Claude, Codex and Gemini subscriptions behind one proxy. It gives each teammate their own API key, with limits on how much of the pool that person can use. It runs inside the core, so there is no separate server. It works with the plain core and with EasyCLIProxyAPI, which runs the same core.

Each person has a name and a key. The plugin enforces these limits per person:

- Dollar limits over the last 5 hours and the last 7 days, priced at API list prices from your config, EasyCLIProxyAPI's price table or models.dev.
- A cap on requests running at once.
- A cap on requests started per minute.
- An allowed-models list, written as globs such as `claude-*`.
- A disabled switch, which keeps the person in the config but refuses their key.

A request over a limit gets an error in the client's own format (Anthropic, OpenAI or Gemini). Budget errors carry `Retry-After` and `X-Should-Retry: false`. Token counting requests are never blocked. Keys listed in the core's own `access.api-keys` are never limited.

It also serves a usage page where each person sees their spend, admins manage people, and new teammates get one command that points Claude Code, Codex and the Antigravity CLI at the proxy.

## Install

Fair Share runs on Linux (amd64, arm64), macOS on Apple silicon and Windows (amd64, arm64). There is no build for Intel Macs, because there the core crashes on its first call into the plugin. This happened with core 8.1.29 on an Intel Mac runner and with 8.1.31 under Rosetta. The likely cause is that Go keeps a fixed thread-local slot on Intel macOS, which the core and the plugin, both Go programs, would share. Other Go plugins fail there too: the core refuses jshandler 1.2.0's Intel Mac build at its load check. Each release is built on its own platform and tested by loading it into a real CLIProxyAPI core. It needs a core with plugin support. It has been tested with CLIProxyAPI 8.1.25, 8.1.29 and 8.1.31. The Linux builds of the core marked `no-plugin` can't load it.

### From the plugin store

1. Open the core's `config.yaml`. In EasyCLIProxyAPI on a Mac it is `~/Library/Application Support/com.cpa.gui/cpa-core/config.yaml`. On other systems it sits in the `cpa-core` folder of the app's data folder.
2. Turn plugins on and add this repository's registry:

   ```yaml
   plugins:
     enabled: true
     store-sources:
       - "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/registry.json"
   ```

   The core reloads `config.yaml` when it changes.
3. Open the plugin store in the Management Center, find Fair Share and install it. Or install it through the management API:

   ```sh
   curl -X POST http://127.0.0.1:8317/v0/management/plugin-store/fairshare/install \
     -H "Authorization: Bearer <management key>"
   ```

The core downloads the zip for its own platform from this repository's latest release and checks it against `checksums.txt`. It saves the library as `plugins/<os>/<arch>/fairshare-v<version>.<ext>` and enables the plugin. To update after a new release, install it again from the store. On Windows, turn the plugin off first, because the core can't replace a library that is loaded there.

### By hand

1. Download `fairshare_<version>_<os>_<arch>.zip` for your platform and `checksums.txt` from the [latest release](https://github.com/isinghmitesh/cpa-plugin-fairshare/releases/latest). Check the zip with `sha256sum`, `shasum -a 256` or `Get-FileHash`.
2. Unzip `fairshare.so`, `fairshare.dylib` or `fairshare.dll` into the core's `plugins/<os>/<arch>/` folder, for example `plugins/linux/amd64/` or `plugins/windows/amd64/`.
3. In `config.yaml`, set `plugins.enabled: true` and `plugins.configs.fairshare.enabled: true`.

Use one route or the other on a machine, not both. Otherwise the core finds two copies of the plugin.

To remove Fair Share, turn it off in the Management Center or set `plugins.configs.fairshare.enabled: false`, then delete the library. The config block and the usage file stay.

## Managing people

Open the usage page at `/v0/resource/plugins/fairshare/usage` on the proxy, for example `https://proxy.example.com/v0/resource/plugins/fairshare/usage`. The Management Center lists it under Plugins as "Fair Share", with the Fair Share mark. The EasyCLIProxyAPI app lists it too and shows the mark on the plugin's card, but its sidebar shows the same icon for every plugin.

- **Teammates** paste their own key and see their usage against their limits, plus their setup command. The page gets their usage from the proxy's model list (`GET /v1/models`), which the core answers only for a key it accepts.
- **Admins** tick "Admin" and paste the management key. "+ Add person" asks for a name, generates a key and shows the setup commands to send. "Edit" in a person's row opens a dialog with that person's 5-hour and 7-day dollar limits, max running requests and requests per minute. The dialog can also turn their key off or remove them. "Defaults" opens the same kind of dialog for everyone's defaults.

To go straight to one person's 5-hour or 7-day limit, click the limit in their row, for example "of $200". The dialog opens with that box selected. Type the amount, then press Save or Enter. Each box shows the team default under it. An empty box puts the person back on the team default, so later changes to the defaults apply to them again. A number gives them their own limit, even one equal to today's default, and 0 means no limit. Cancel, Escape or the close button discards the changes. A click outside the dialog closes it only if nothing was changed. A wrong value is marked under its box, and a failed save keeps the dialog open with what you typed. Removing someone asks for confirmation inside the dialog. The page doesn't refresh while the dialog is open.

Inside the EasyCLIProxyAPI app, the page gets the management key from the app and signs in as admin by itself. In the web Management Center it signs in by itself if you logged in to the panel with "Remember password" on. Without that option the panel keeps the key in memory only and passes nothing to plugin pages, so the page asks for the management key. The panel shows plugin pages in a frame and floats its own buttons over the frame's top corners. Inside a frame, the page leaves 80px at the top for those buttons.

The page opens with a running total of spend over the last 24 hours. A steeper line means faster spending. Admins see a chart for each person on the same dollar scale. Hover, tap or use the arrow keys to see how much that person spent in one local hour. The first hour starts at the 24-hour cutoff. The last ends at "now".

Current pace is the dollar cost of requests completed in the last 60 minutes, or $0/hr after 15 minutes without spend. The page estimates when each person will reach their 5-hour limit in local time if they keep spending at that rate. The estimate accounts for older requests leaving the rolling window. It stays neutral because the bar and status colors describe actual spend. The page skips a 7-day estimate because one hour of activity tells little about nights and days off.

Choose "5h" to see spend and completed requests per 10 minutes over the rolling 5-hour limit window. "4h" gives a closer look at recent requests. Admins can switch "Whole team" to a name to inspect that person's usage. The charts in the people list stay on 24 hours.

Each person's spending bars are green below 80% of a limit, amber from 80%, and red at the limit. The list fits phones down to 320px wide. The page follows the Management Center's theme and refreshes every minute while visible. It pauses while you edit settings or use an input. The plugin version shows next to the name at the top of the page.

Set `public_url` to the address teammates use to reach the proxy. The setup commands use it. Without it they use the address the page was opened on, which may be `http://127.0.0.1:8317`.

If a reverse proxy in front of the core only lets some paths through, also allow `/v0/resource/plugins/fairshare/usage`. Teammates' usage comes from `/v1/models`, which agents use anyway.

## Setting up a teammate's agents

The usage page shows each person a setup command with their key, the proxy address and the `agy` models filled in. The command downloads [setup.sh](setup.sh) or [setup.ps1](setup.ps1) from this repository at the tag of the plugin version the proxy runs, for example `v0.7.0`. The plugin doesn't serve the scripts itself. Its resource routes need no key, and the plugin store allows only static pages there. The teammate's machine needs to reach `raw.githubusercontent.com`.

On a Mac or Linux, a teammate runs:

```sh
curl -fsSL https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/v<version>/setup.sh | FAIRSHARE_URL=https://<proxy> FAIRSHARE_KEY=sk-team-... FAIRSHARE_AGY_MODEL='Gemini 4 Hydrogen (High)' FAIRSHARE_AGY_MODELS='claude-opus-5-5' sh
curl -fsSL https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/setup.sh | sh -s -- --undo
```

The two `AGY` variables are left out when `agy_model` and `agy_models` are empty. On a Linux machine without curl, `wget -qO- <same URL> | <same variables> sh` does the same. The script checks the key with curl, or with wget when curl is missing.

[setup.sh](setup.sh) checks the key against the proxy's `/v1/models`, saves it in `~/.config/fairshare/key` (mode 600), and configures each agent it finds:

| Agent | What changes |
| --- | --- |
| Claude Code | `~/.claude/settings.json`: `env.ANTHROPIC_BASE_URL` and `env.ANTHROPIC_AUTH_TOKEN`. The file is set to mode 600. |
| Codex | `~/.codex/config.toml`: a `fairshare` model provider that reads the key file, made the default. A previous `model_provider` line is kept as a comment and restored on undo. |
| Antigravity CLI (`agy`) | `~/.gemini/antigravity-cli/settings.json`: `modelProvider: "gemini"`, `model` from `agy_model`, and one custom model per `agy_models` entry. `~/.zshrc` or `~/.bashrc` gets `GOOGLE_GEMINI_BASE_URL` and a `GEMINI_API_KEY` read from the key file. |

It copies each file to `<file>.fairshare-<time>` before changing it and leaves everything else in the file alone. Running it again gives the same result. Undo removes only what it added. Its only network request is the key check. It edits JSON with `osascript` on macOS, or with `node` or `python3`. Every Mac has `osascript`. A Linux machine with neither `node` nor `python3` gets an error that asks for `python3`, and nothing changes.

On Windows, a teammate pastes this into PowerShell, Command Prompt or Git Bash. It starts Windows PowerShell 5.1, which every Windows 10 and 11 machine has, so it needs nothing installed:

```powershell
powershell -NoProfile -Command "[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072; & ([scriptblock]::Create((irm https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/v<version>/setup.ps1))) -Url https://<proxy> -Key sk-team-... -AgyModel 'Gemini 4 Hydrogen (High)' -AgyModels 'claude-opus-5-5'"
powershell -NoProfile -Command "[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072; & ([scriptblock]::Create((irm https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/setup.ps1))) -Undo"
```

The first part turns on TLS 1.2 (3072), which Windows PowerShell 5.1 may leave off for https downloads. The line has no `$`, `%` or inner double quotes, so neither shell changes it. The `agy` values in single quotes have no quotes of their own, because the plugin's config rejects them. Execution policy doesn't apply, because no script file runs. Inside PowerShell 5.1 or 7 the part after `-Command` also works on its own.

[setup.ps1](setup.ps1) makes the same changes in `%USERPROFILE%\.claude`, `%USERPROFILE%\.codex` and `%USERPROFILE%\.gemini\antigravity-cli`, with three differences:

- The key and the `agy` variables are Windows user environment variables: `FAIRSHARE_KEY`, `GEMINI_API_KEY` and `GOOGLE_GEMINI_BASE_URL`. New terminals get them after the terminal app restarts.
- Codex reads the key from `FAIRSHARE_KEY` (`env_key`), not from a key file.
- If `GEMINI_API_KEY` or `GOOGLE_GEMINI_BASE_URL` already had a value, the script saves it in `%USERPROFILE%\.config\fairshare\setup-state`, and undo puts it back.

It has its own small JSON reader and writer, so it needs nothing installed. For the same input it writes the same bytes as `setup.sh`. It keeps the line endings of `config.toml`.

Neither script restores a JSON value it replaced. Undo removes `model` in `agy`'s settings and `ANTHROPIC_BASE_URL` in Claude's, even if they held something before.

`agy` needs a default model that the pool has. Its own default may not be in the pool. Set `agy_model` to a label from `agy`'s `/model` list, such as `Gemini 4 Hydrogen (High)`. `agy_models` adds pool models such as `claude-opus-5-5` to `agy`, labelled "claude-opus-5-5 (team)". The proxy translates the requests.

## Configuration

The usage page saves through the core's config API (`/v8/management/config/plugins/configs/fairshare`), and the core reloads the plugin within a second or two. You can also edit `plugins.configs.fairshare` in `config.yaml`:

```yaml
plugins:
  configs:
    fairshare:
      enabled: true
      data_file: ~/.config/fairshare/usage.jsonl     # the default
      public_url: https://proxy.example.com
      agy_model: Gemini 4 Hydrogen (High)            # agy's default model, by label
      agy_models: [claude-opus-5-5, gpt-6.1-sol]      # extra pool models offered in agy
      limit_5h: 40          # dollars per person in any 5 hours, 0 = no limit
      limit_7d: 400         # dollars per person in any 7 days, 0 = no limit
      max_concurrent: 0     # requests running at once, 0 = no limit
      rpm: 0                # requests started per minute, 0 = no limit
      users:
        - name: alice
          key: sk-team-...
        - name: bob
          key: sk-team-...
          limit_7d: 800     # overrides the default for bob only
          models: ["claude-*"]
          max_concurrent: 2
          disabled: false
      prices:               # optional, wins over every other price source
        - {match: "claude-opus*", input: 5, output: 25, cache_read: 0.5, cache_write: 6.25}
      price_sync: true      # download prices from models.dev, the default
      app_prices_db: ""     # EasyCLIProxyAPI's usage.db, "" = the app's usual place, off = skip
```

Keys must be at least 20 characters and unique. `data_file` and `app_prices_db` take an absolute path or one starting with `~/`. On Windows, `~/` is `%USERPROFILE%`. The core rejects a bad config and keeps the previous one active.

## Model prices

Limits count dollars at API list prices, in US dollars per million tokens of input, output, cache reads and cache writes. Each model takes its price from the first of these that has it:

1. `prices` in the plugin's config.
2. EasyCLIProxyAPI's own price table, the `model_prices` table in the app's `usage.db`. The plugin opens it read-only and rereads it every 5 minutes. A row can set some prices and leave the rest to the next source.
3. [models.dev](https://models.dev)'s public price list. The plugin downloads it each time it starts, so after every EasyCLIProxyAPI update, and again once a day. A request for a model with no price brings the next download forward, at most once an hour. The download sends no usage data. The plugin keeps the last download in `models-dev-prices.json` next to `data_file`, so prices survive a restart without a network.
4. The plugin's built-in table, which ends with a catch-all of $1 input and $5 output per million tokens.

Only the model makers' own prices count from models.dev: Anthropic, OpenAI, Google, xAI, DeepSeek, MiniMax, Moonshot AI, Z.ai and Mistral. Resellers listed there charge their own prices. Names match without case. A name also matches without a `provider/` prefix, and without effort suffixes such as `-high` or `-thinking`, so `gemini-4-hydrogen-high` takes the price of `gemini-4-hydrogen`. models.dev's long-context tiers are not used. A missing cache price counts as the input price.

EasyCLIProxyAPI keeps `usage.db` in `~/Library/Application Support/com.cpa.gui/usage-records/` on a Mac, `%APPDATA%\com.cpa.gui\usage-records\` on Windows and `~/.local/share/com.cpa.gui/usage-records/` on Linux. To read it the plugin loads the SQLite library that comes with the system: `/usr/lib/libsqlite3.dylib`, `libsqlite3.so.0` or `winsqlite3.dll`. Without the app or the library, prices come from the other sources.

A price applies to requests from then on. Past requests keep the cost they were charged. The admin page lists the models people used in the last 7 days with their prices and sources, and flags any model on the catch-all price. The list starts closed. Click "Model prices" to open it, and the page remembers your choice in that browser. While it's closed, the heading still names any problem: a model without a price, a failed download or an unreadable app table.

## Endpoints

| Path | Auth | Returns |
| --- | --- | --- |
| `/v0/resource/plugins/fairshare/usage` | none, the page asks for a key | The usage page, the same bytes for every request |
| `GET /v1/models` with `X-Fairshare-Usage: 1` | the person's key, checked by the core | That person's usage as JSON, plus `setup`: `public_url`, `agy_model` and `agy_models` for their setup command. The response has `X-Fairshare-Usage: 1`. Without the request header, or for a key that isn't a Fair Share key, the core's own model list. |
| `/v0/management/fairshare/usage` | management key | Everyone's usage, plus `prices`: the price sources' state and each model used in the last 7 days with its price and source |

The usage page is the plugin's only route under `/v0/resource/plugins/`. The core serves those routes without a key, so the CLIProxyAPI plugin store allows only static pages there.

Both usage endpoints include a `series` array in each person's report. It has 31 buckets, oldest first. Each bucket contains `cost` in US dollars before rounding to cents and `requests` as a count. Each bucket spans `bucket_seconds` (600 seconds), excludes its start and includes its end. Buckets sit on 10-minute boundaries of Unix time. The last one ends at `series_end_ms` in Unix milliseconds, the next boundary after the moment of the request, so it is still filling. The series counts the same requests as `spend_5h`. That 5-hour window needs 31 buckets, so the oldest one is partial. Reports in one admin response share the same end time.

Each report also includes `as_of_ms`, the report time in Unix milliseconds, and `costs_15m`, an array of 97 dollar amounts before rounding to cents, oldest first. These count events after `as_of_ms - 86400000` through `as_of_ms` inclusive. Each bucket excludes its start and includes its end. The last bucket ends at the first UTC quarter hour at or after the report time. The first and last buckets together cover 15 minutes. On a quarter hour the first bucket is empty. The page groups these amounts by the viewer's local clock hours, including in time zones such as UTC+5:30 and UTC+5:45.

Each report includes `dollars_per_hour`, the current pace in US dollars before rounding to cents. It sums costs after `as_of_ms - 3600000` through `as_of_ms` inclusive. The rate is zero if no paid request finished in the last 15 minutes, if the person is disabled or if either dollar limit blocks them.

`projected_5h_ms` is the first Unix millisecond when the rolling 5-hour spend would reach `limit_5h` at that rate. Each real cost drops out exactly 5 hours after the request finished. After 5 hours the window holds only projected spend and stays at five times the hourly rate. The report omits this field if the rate is zero, the person has no 5-hour limit or the projected spend stays below the limit.

## How it works

| Hook | What it does |
| --- | --- |
| `frontend_auth` | Accepts team keys. The core records the caller as `fairshare:<name>`. |
| `request.intercept_before` | Checks limits before the core picks an account. It receives no request body. |
| `request.complete` | Frees the running-request slot. |
| `response.intercept_after` | Answers a model-list request that carries `X-Fairshare-Usage` with the caller's usage. It passes every other response on without decoding it. |
| `usage.handle` | Prices each finished call (see [Model prices](#model-prices)) and appends it to `data_file`. |

The usage file keeps 7 days of events. The plugin rewrites it when it loads and after every 1000 events. If the plugin ever errors on a request, the core skips the plugin and lets the request through, so a plugin bug can't block other users.

The plugin uses the Go standard library plus `gopkg.in/yaml.v3`, and the system's SQLite library when present. It runs one background loop for prices. Its only network connection is the models.dev download, which `price_sync: false` turns off. Teammates' setup commands download the setup scripts from GitHub on their own machines. The usage page loads no external scripts. The C interface follows CLIProxyAPI's `examples/plugin`, ABI version 1.

## Building and testing

The plugin is a Go shared library, so building it needs cgo and a C compiler.

```sh
go test ./...
node pagetest.mjs page.go     # the usage page's script against a fake DOM
go build -trimpath -buildmode=c-shared -o fairshare.dylib .   # fairshare.so on Linux, fairshare.dll on Windows

# Load the library into a real core on a spare port and check it over HTTP.
bash scripts/smoke.sh /path/to/cli-proxy-api fairshare.dylib darwin arm64

# Then compare setup.sh with setup.ps1 on the same fixture homes. Needs pwsh and node.
# smoke.sh serves this checkout's scripts locally in place of GitHub.
bash scripts/smoke.sh /path/to/cli-proxy-api fairshare.dylib darwin arm64 bash setuptest/parity.sh
```

[The build workflow](.github/workflows/build.yml) runs all of this on every push. On Windows it also runs `setup.ps1` for real in Windows PowerShell 5.1 and PowerShell 7 ([setuptest/windows.ps1](setuptest/windows.ps1)). Pushing a tag such as `v1.2.3` publishes a release with one zip per platform and `checksums.txt`, which is what the plugin store installs from.

## License

MIT. See [LICENSE](LICENSE).
