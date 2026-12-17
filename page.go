package main

// usagePage is served at /v0/resource/plugins/fairshare/usage.
// Teammates sign in with their own key and see their usage.
// Admins sign in with the management key; the page then reads and writes
// plugins.configs.fairshare through the core's own v8 config API.
// No external scripts, fonts or images. Works from 320px wide upwards, and
// follows the Management Center's light or dark theme.
const usagePage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<title>Team usage</title>
<style>
  :root {
    --bg: #f5f6f8; --card: #ffffff; --text: #15181e; --muted: #5f6b7a; --line: #e3e6eb; --soft: #f0f2f5;
    --accent: #2563eb; --accent-soft: #e8efff; --accent-text: #1d4ed8;
    --ok: #22a352; --ok-soft: #e5f6eb; --ok-text: #11663a;
    --warn: #f0a020; --warn-soft: #fdf1dc; --warn-text: #8a4d00;
    --bad: #e5484d; --bad-soft: #fde7e8; --bad-text: #b0272c;
    --off-soft: #edeff2; --off-text: #555f6d;
    --radius: 14px; color-scheme: light;
  }
  :root[data-theme=dark] {
    --bg: #0e1116; --card: #161a21; --text: #e6e9ee; --muted: #98a2b2; --line: #282e39; --soft: #1e232c;
    --accent: #3b82f6; --accent-soft: #172447; --accent-text: #93b4ff;
    --ok: #2fbf63; --ok-soft: #11291b; --ok-text: #74dc9a;
    --warn: #f0a020; --warn-soft: #33250c; --warn-text: #f6c46a;
    --bad: #f0575c; --bad-soft: #36151a; --bad-text: #ff9a9d;
    --off-soft: #222832; --off-text: #a5aebb;
    color-scheme: dark;
  }
  * { box-sizing: border-box; }
  html { -webkit-text-size-adjust: 100%; }
  body { margin: 0; background: var(--bg); color: var(--text); font: 15px/1.45 -apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif; }
  .wrap { max-width: 1120px; margin: 0 auto; padding: 20px max(16px, env(safe-area-inset-right)) 48px max(16px, env(safe-area-inset-left)); }
  [hidden] { display: none !important; }
  header.top { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; margin-bottom: 16px; }
  h1 { font-size: 22px; line-height: 1.2; margin: 0; letter-spacing: -.01em; }
  h2 { font-size: 16px; margin: 28px 0 10px; }
  .toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .muted { color: var(--muted); } .small { font-size: 13px; }
  .badge { font-size: 12px; font-weight: 600; padding: 3px 9px; border-radius: 999px; background: var(--accent-soft); color: var(--accent-text); }
  button { font: inherit; font-size: 14px; font-weight: 500; min-height: 38px; padding: 0 14px; border-radius: 9px; border: 1px solid var(--line);
    background: var(--card); color: var(--text); cursor: pointer; touch-action: manipulation; }
  button:hover { background: var(--soft); }
  button.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
  button.primary:hover { filter: brightness(1.07); background: var(--accent); }
  button.danger { color: var(--bad-text); }
  button.slim { min-height: 32px; padding: 0 12px; font-size: 13px; }
  button:disabled { opacity: .55; cursor: default; }
  input[type=text], input[type=password], input[type=number] { font: inherit; font-size: 16px; min-height: 42px; width: 100%; min-width: 0;
    padding: 0 12px; border: 1px solid var(--line); border-radius: 9px; background: var(--card); color: var(--text); }
  input::placeholder { color: var(--muted); opacity: .8; }
  :focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .card { background: var(--card); border: 1px solid var(--line); border-radius: var(--radius); padding: 16px; }
  #msg { margin: 0 0 14px; padding: 10px 12px; border-radius: 10px; background: var(--soft); color: var(--muted); }
  #msg:empty { display: none; }
  #msg.err { background: var(--bad-soft); color: var(--bad-text); }
  #msg.ok { background: var(--ok-soft); color: var(--ok-text); }

  .signin { max-width: 520px; display: grid; gap: 12px; }
  .row { display: flex; gap: 8px; }
  .row input { flex: 1; }
  .check { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--muted); }
  .check input { width: 18px; height: 18px; margin: 0; }

  .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 10px; margin-bottom: 18px; }
  .stat { background: var(--card); border: 1px solid var(--line); border-radius: var(--radius); padding: 12px 14px; }
  .stat .v { font-size: 22px; font-weight: 650; font-variant-numeric: tabular-nums; line-height: 1.25; }
  .stat .k { font-size: 12.5px; color: var(--muted); }
  .stat.bad .v { color: var(--bad-text); } .stat.warn .v { color: var(--warn-text); } .stat.live .v { color: var(--accent-text); }

  .people { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr)); gap: 12px; align-items: start; }
  .person { display: grid; gap: 12px; border-left: 4px solid var(--ok); }
  .person.warn { border-left-color: var(--warn); } .person.bad { border-left-color: var(--bad); } .person.off { border-left-color: var(--line); }
  .phead { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
  .pname { font-weight: 650; font-size: 16.5px; overflow-wrap: anywhere; }
  .pill { font-size: 12px; font-weight: 600; padding: 3px 10px; border-radius: 999px; white-space: nowrap; }
  .pill.ok { background: var(--ok-soft); color: var(--ok-text); } .pill.warn { background: var(--warn-soft); color: var(--warn-text); }
  .pill.bad { background: var(--bad-soft); color: var(--bad-text); } .pill.off { background: var(--off-soft); color: var(--off-text); }
  .meter .mt { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; font-size: 13px; color: var(--muted); }
  .meter .amt { color: var(--text); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .meter .amt b { font-weight: 650; }
  .bar { height: 8px; background: var(--soft); border-radius: 999px; overflow: hidden; margin-top: 6px; }
  .bar i { display: block; height: 100%; border-radius: 999px; background: var(--ok); }
  .bar i.warn { background: var(--warn); } .bar i.full { background: var(--bad); }
  .bar.none i { background: transparent; }
  .facts { display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 13px; color: var(--muted); }
  .facts b { color: var(--text); font-weight: 600; font-variant-numeric: tabular-nums; }
  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: var(--accent); margin-right: 6px; vertical-align: 1px; }
  details.edit { border-top: 1px solid var(--line); padding-top: 4px; }
  details > summary { cursor: pointer; list-style: none; min-height: 36px; display: flex; align-items: center; gap: 6px; font-size: 14px; font-weight: 600; color: var(--accent-text); }
  details > summary::-webkit-details-marker { display: none; }
  details > summary::after { content: "\25BE"; font-size: 12px; transition: transform .15s; }
  details[open] > summary::after { transform: rotate(180deg); }
  .fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; margin: 6px 0 12px; }
  .fields label { display: grid; gap: 4px; font-size: 12.5px; color: var(--muted); }
  .btns { display: flex; flex-wrap: wrap; gap: 8px; }
  .btns .danger { margin-left: auto; }
  .empty { text-align: center; color: var(--muted); padding: 28px 16px; }

  .admin-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); gap: 12px; align-items: start; margin-top: 18px; }
  .admin-grid h2 { margin-top: 0; }
  .defaults { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
  .defaults label { display: grid; gap: 4px; font-size: 12.5px; color: var(--muted); }
  .hint { font-size: 13px; color: var(--muted); margin: 10px 0 0; }

  .newkey { margin-top: 14px; border: 1px solid var(--ok); background: var(--ok-soft); border-radius: 12px; padding: 12px; }
  .newkey > p { margin: 0 0 10px; color: var(--ok-text); font-weight: 600; }
  .setup { display: grid; gap: 10px; }
  .code { border: 1px solid var(--line); border-radius: 10px; overflow: hidden; background: var(--card); }
  .code .ch { display: flex; justify-content: space-between; align-items: center; gap: 8px; padding: 5px 5px 5px 12px; background: var(--soft); font-size: 13px; font-weight: 600; }
  .code pre { margin: 0; padding: 10px 12px; font: 13px/1.5 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; white-space: pre-wrap; word-break: break-all; }
  details.more pre { margin: 6px 0 0; padding: 12px; border-radius: 10px; background: var(--soft); font: 12.5px/1.5 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; white-space: pre-wrap; word-break: break-all; }

  @media (max-width: 560px) {
    .wrap { padding-top: 14px; }
    h1 { font-size: 20px; }
    .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
    .stat { padding: 10px 12px; } .stat .v { font-size: 19px; }
    .stat:last-child:nth-child(odd) { grid-column: 1 / -1; }
    .card { padding: 14px; }
    .row { flex-wrap: wrap; } .row button { flex: 1 0 100%; }
    .btns button { flex: 1 1 auto; } .btns .danger { margin-left: 0; }
  }
</style>
</head>
<body>
<div class="wrap">
<header class="top">
  <h1>Team usage</h1>
  <span id="who" class="badge" hidden></span>
  <div id="bar" class="toolbar" hidden>
    <span id="updated" class="muted small"></span>
    <button id="refresh" class="slim" type="button">Refresh</button>
    <button id="signout" class="slim" type="button">Sign out</button>
  </div>
</header>
<form id="signin" class="card signin">
  <div class="row">
    <input id="key" type="password" placeholder="Your API key" autocomplete="off" required>
    <button class="primary">Show</button>
  </div>
  <label class="check"><input id="admin" type="checkbox"> Admin (management key)</label>
</form>
<p id="msg" class="muted"></p>
<div id="out"></div>
</div>
<script>
"use strict";
const CFG = "/v8/management/config/plugins/configs/fairshare";
let key = "", admin = false, cfg = null, etag = "", busy = false;
const $ = s => document.querySelector(s);
const el = (tag, props = {}, ...kids) => { const e = Object.assign(document.createElement(tag), props); for (const k of kids) e.append(k); return e; };
const msg = (t, cls = "muted") => { $("#msg").textContent = t; $("#msg").className = cls; };
const api = (path, opts = {}) => fetch(path, { ...opts, cache: "no-store", headers: { Authorization: "Bearer " + key, ...(opts.headers || {}) } });
const usd = v => "$" + (Math.round(v * 100) / 100).toFixed(2);
const usdLimit = v => Number.isInteger(v) ? "$" + v : usd(v);
const hhmm = d => d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });

// Match the Management Center's theme ("auto", "dark" or "white"/"light" in
// cli-proxy-theme), and follow it when it changes in the panel.
function applyTheme() {
  try {
    const root = document.documentElement;
    if (!root) return;
    let t = "auto";
    try { t = JSON.parse(localStorage.getItem("cli-proxy-theme") || "{}").state.theme || "auto"; } catch (e) {}
    const osDark = typeof matchMedia === "function" && matchMedia("(prefers-color-scheme: dark)").matches;
    root.setAttribute("data-theme", t === "dark" || (t === "auto" && osDark) ? "dark" : "light");
  } catch (e) {}
}
applyTheme();
try {
  window.addEventListener("storage", e => { if (e.key === "cli-proxy-theme") applyTheme(); });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", applyTheme);
} catch (e) {}

$("#signin").addEventListener("submit", e => {
  e.preventDefault();
  key = $("#key").value.trim(); admin = $("#admin").checked; $("#key").value = "";
  load(true);
});
$("#refresh").addEventListener("click", () => refresh());
$("#signout").addEventListener("click", () => {
  key = ""; admin = false; cfg = null;
  $("#out").replaceChildren(); $("#bar").hidden = true; $("#who").hidden = true; $("#signin").hidden = false;
  msg("");
});

// The management key may already be in this origin's localStorage under
// cli-proxy-auth, so the owner does not have to paste it. One try per load.
// - The EasyCLIProxyAPI app writes it as plain JSON before the page runs.
// - The web Management Center, which shows this page in an iframe, writes it
//   when "Remember password" is on, XORed with a key made from the host
//   (enc::v2::) or the host and user agent (enc::v1::), then base64.
//   With it off, the panel keeps the key in memory and the iframe gets nothing.
let panelSeen = false;
function appKey() {
  try {
    let raw = localStorage.getItem("cli-proxy-auth");
    if (!raw) return "";
    const v1 = raw.startsWith("enc::v1::");
    if (v1 || raw.startsWith("enc::v2::")) {
      const seed = new TextEncoder().encode("cli-proxy-api-webui::secure-storage|" + location.host + (v1 ? "|" + navigator.userAgent : ""));
      const bytes = Uint8Array.from(atob(raw.slice(9)), c => c.charCodeAt(0));
      raw = new TextDecoder().decode(bytes.map((b, i) => b ^ seed[i % seed.length]));
    }
    const a = JSON.parse(raw);
    panelSeen = !!(a && a.state);
    const k = a && a.state && a.state.managementKey;
    return typeof k === "string" ? k.trim() : "";
  } catch (e) { return ""; }
}
const fromApp = appKey();
if (fromApp) {
  key = fromApp; admin = true;
  $("#signin").hidden = true;
  load(true);
} else if (panelSeen) {
  $("#admin").checked = true;
  $("#key").placeholder = "Management key";
  msg("The Management Center shares its sign-in with this page only if \"Remember password\" was ticked when you signed in. " +
    "Sign out there and sign in again with it ticked, and this page opens as admin by itself. Or paste the management key here.");
}

// Usage refreshes every minute while the page is visible and nobody is typing
// or has a person's settings open.
setInterval(() => {
  if (!key || busy || document.hidden) return;
  const a = document.activeElement;
  if (a && (a.tagName === "INPUT" || a.tagName === "TEXTAREA")) return;
  if (document.querySelector("#out details.edit[open]")) return;
  refresh();
}, 60000);

function signedIn(label) {
  $("#signin").hidden = true; $("#bar").hidden = false;
  $("#who").textContent = label; $("#who").hidden = false;
  $("#updated").textContent = "Updated " + hhmm(new Date());
}

async function load(first) {
  busy = true;
  try {
    if (first) msg("Loading...");
    if (!admin) {
      const r = await api("me");
      if (!r.ok) {
        $("#out").replaceChildren(); $("#signin").hidden = false; $("#bar").hidden = true;
        return msg("That key was not accepted.", "err");
      }
      const me = await r.json();
      render([me]);
      $("#out").append(el("h2", {}, "Set up your coding agents"),
        el("div", { className: "card" }, setupBlock(location.origin, key, "")));
      signedIn(me.name || "Teammate");
      return msg("");
    }
    const r = await api("/v0/management/fairshare/usage");
    if (!r.ok) {
      $("#out").replaceChildren(); $("#signin").hidden = false; $("#bar").hidden = true;
      return msg("That management key was not accepted. After 5 wrong tries the management API locks for 30 minutes.", "err");
    }
    const data = await r.json();
    const c = await api(CFG);
    if (!c.ok) return msg("Could not read the plugin config: HTTP " + c.status, "err");
    // Cloudflare and some other proxies turn the ETag into a weak one (W/"...")
    // when they compress the response. The core compares If-Match strongly.
    etag = (c.headers.get("ETag") || "").replace(/^W\//, "");
    cfg = await c.json();
    if (!Array.isArray(cfg.users)) cfg.users = [];
    render(data.users);
    signedIn("Admin");
    msg("");
  } finally { busy = false; }
}

const pct = (spend, limit) => limit > 0 ? spend / limit * 100 : 0;
const level = p => p >= 100 ? "full" : p >= 80 ? "warn" : "";

function meter(label, spend, limit) {
  const p = pct(spend, limit);
  const fill = el("i", { className: level(p) });
  fill.style.width = (limit > 0 ? Math.max(spend > 0 ? 2 : 0, Math.min(100, p)) : 0) + "%";
  const amt = el("span", { className: "amt" }, el("b", {}, usd(spend)), limit > 0 ? " of " + usdLimit(limit) : " \u00b7 no limit");
  return el("div", { className: "meter" }, el("div", { className: "mt" }, el("span", {}, label), amt),
    el("div", { className: "bar" + (limit > 0 ? "" : " none") }, fill));
}

// ok, warn (80% or more of a limit), bad (at a limit) or off (disabled).
function stateOf(u) {
  if (u.disabled) return { cls: "off", text: "Disabled" };
  if (u.blocked_until) {
    const d = new Date(u.blocked_until), today = d.toDateString() === new Date().toDateString();
    return { cls: "bad", text: "At limit until " + (today ? hhmm(d) : d.toLocaleString([], { weekday: "short", hour: "2-digit", minute: "2-digit" })) };
  }
  if (Math.max(pct(u.spend_5h, u.limit_5h), pct(u.spend_7d, u.limit_7d)) >= 80) return { cls: "warn", text: "Near limit" };
  return { cls: "ok", text: "OK" };
}

function numInput(value, placeholder) {
  const i = el("input", { type: "number", min: "0", step: "any", inputMode: "decimal", placeholder });
  if (value !== undefined && value !== null) i.value = value;
  return i;
}
const field = (label, input) => el("label", {}, label, input);
const dflt = v => v > 0 ? "default " + v : "default: none";

function personCard(u) {
  const s = stateOf(u);
  const card = el("article", { className: "card person " + s.cls },
    el("div", { className: "phead" }, el("div", { className: "pname" }, u.name), el("span", { className: "pill " + s.cls }, s.text)),
    meter("Last 5 hours", u.spend_5h, u.limit_5h),
    meter("Last 7 days", u.spend_7d, u.limit_7d));
  const facts = el("div", { className: "facts" },
    el("span", {}, el("b", {}, String(u.requests_5h || 0)), " requests in 5h"),
    el("span", {}, el("b", {}, String(u.requests_7d || 0)), " in 7d"));
  const running = el("span", {}, el("b", {}, String(u.running || 0)), " running" + (u.max_concurrent ? " of " + u.max_concurrent : ""));
  if (u.running > 0) running.prepend(el("i", { className: "dot" }));
  facts.append(running);
  if (u.rpm) facts.append(el("span", {}, "max ", el("b", {}, String(u.rpm)), " per minute"));
  if (u.models && u.models.length) facts.append(el("span", {}, "models: " + u.models.join(", ")));
  card.append(facts);
  if (admin) card.append(editPanel(u));
  return card;
}

function editPanel(u) {
  const conf = cfg.users.find(x => x.name === u.name) || {};
  const l5 = numInput(conf.limit_5h, dflt(cfg.limit_5h)), l7 = numInput(conf.limit_7d, dflt(cfg.limit_7d));
  const mc = numInput(conf.max_concurrent, dflt(cfg.max_concurrent)), rpm = numInput(conf.rpm, dflt(cfg.rpm));
  const save = el("button", { type: "button", className: "primary", textContent: "Save", onclick: () => {
    const err = invalid(l5.value, l7.value, mc.value, rpm.value);
    if (err) return msg(err, "err");
    return edit(u.name, c => {
      setNum(c, "limit_5h", l5.value); setNum(c, "limit_7d", l7.value); setNum(c, "max_concurrent", mc.value); setNum(c, "rpm", rpm.value);
    });
  } });
  const toggle = el("button", { type: "button", textContent: u.disabled ? "Enable" : "Disable",
    onclick: () => edit(u.name, c => { if (c.disabled) delete c.disabled; else c.disabled = true; }) });
  const remove = el("button", { type: "button", className: "danger", textContent: "Remove",
    onclick: () => { if (confirm("Remove " + u.name + "? Their key stops working.")) removeUser(u.name); } });
  return el("details", { className: "edit" }, el("summary", {}, "Limits and actions"),
    el("div", { className: "fields" }, field("5h limit ($)", l5), field("7d limit ($)", l7), field("Max running", mc), field("Per minute", rpm)),
    el("div", { className: "btns" }, save, toggle, remove));
}

function summary(users) {
  const sum = f => users.reduce((a, u) => a + (u[f] || 0), 0);
  const atLimit = users.filter(u => u.blocked_until && !u.disabled).length;
  const near = users.filter(u => stateOf(u).cls === "warn").length;
  const live = sum("running");
  const tile = (v, k, cls) => el("div", { className: "stat " + (cls || "") }, el("div", { className: "v" }, v), el("div", { className: "k" }, k));
  return el("div", { className: "stats" },
    tile(String(users.length), users.length === 1 ? "person" : "people"),
    tile(usd(sum("spend_5h")), "spent, last 5 hours"),
    tile(usd(sum("spend_7d")), "spent, last 7 days"),
    tile(String(atLimit), "at a limit" + (near ? ", " + near + " near" : ""), atLimit ? "bad" : near ? "warn" : ""),
    tile(String(live), "running now", live ? "live" : ""));
}

function render(users) {
  const out = $("#out");
  out.replaceChildren();
  if (admin) out.append(summary(users));
  const people = el("div", { className: "people" }, ...users.map(personCard));
  if (!users.length) people.append(el("div", { className: "card empty" }, "No one yet. Add a person below."));
  out.append(people);
  if (admin) out.append(adminForms());
}

function setNum(obj, field, value) {
  if (value === "" || value === null) delete obj[field]; else obj[field] = Number(value);
}

// The plugin rejects the whole config if a limit is negative or a count is not
// a whole number, so check before saving. Empty means "use the default".
function invalid(l5, l7, running, perMinute) {
  const checks = [["5h limit", l5, false], ["7d limit", l7, false], ["Max running", running, true], ["Per minute", perMinute, true]];
  for (const [label, v, whole] of checks) {
    if (v === "" || v === null || v === undefined) continue;
    const n = Number(v);
    if (!Number.isFinite(n) || n < 0 || (whole && !Number.isInteger(n))) return label + " must be " + (whole ? "a whole number" : "a number") + ", 0 or more.";
  }
  return "";
}

function adminForms() {
  const name = el("input", { type: "text", placeholder: "Name, for example alice", required: true, autocapitalize: "off", spellcheck: false });
  const add = el("form", { onsubmit: e => { e.preventDefault(); addUser(name.value.trim()); } },
    el("div", { className: "row" }, name, el("button", { className: "primary" }, "Add person")),
    el("p", { className: "hint" }, "This makes a key for them and shows the setup commands to send."));
  const d5 = numInput(cfg.limit_5h, "0"), d7 = numInput(cfg.limit_7d, "0"), dc = numInput(cfg.max_concurrent, "0"), dr = numInput(cfg.rpm, "0");
  const defaults = el("form", { onsubmit: e => { e.preventDefault(); saveDefaults(d5.value, d7.value, dc.value, dr.value); } },
    el("div", { className: "defaults" }, field("5h limit ($)", d5), field("7d limit ($)", d7), field("Max running", dc), field("Per minute", dr)),
    el("p", { className: "hint" }, "0 means no limit. A person's own limits override these."),
    el("div", { className: "btns" }, el("button", { className: "primary" }, "Save defaults")));
  return el("div", { className: "admin-grid" },
    el("section", { className: "card" }, el("h2", {}, "Add a person"), add, el("div", { id: "newkey" })),
    el("section", { className: "card" }, el("h2", {}, "Defaults for everyone"), defaults));
}

async function put(next) {
  const r = await api(CFG, { method: "PUT", headers: { "Content-Type": "application/json", ...(etag ? { "If-Match": etag } : {}) }, body: JSON.stringify(next) });
  if (r.status === 412 || r.status === 409) { await load(); msg("The config changed somewhere else. Reloaded; try again.", "err"); return false; }
  if (!r.ok) { msg("Save failed: HTTP " + r.status + " " + (await r.text()).slice(0, 300), "err"); return false; }
  return true;
}

async function edit(name, change) {
  const next = structuredClone(cfg);
  const u = next.users.find(x => x.name === name);
  if (!u) return msg(name + " is not in the config.", "err");
  change(u);
  if (await put(next)) { await waitReload(); msg("Saved " + name + ".", "ok"); }
}

async function removeUser(name) {
  const next = structuredClone(cfg);
  next.users = next.users.filter(x => x.name !== name);
  if (await put(next)) { await waitReload(); msg(name + " removed.", "ok"); }
}

async function saveDefaults(l5, l7, mc, rpm) {
  const err = invalid(l5, l7, mc, rpm);
  if (err) return msg(err, "err");
  const next = structuredClone(cfg);
  setNum(next, "limit_5h", l5); setNum(next, "limit_7d", l7); setNum(next, "max_concurrent", mc); setNum(next, "rpm", rpm);
  if (await put(next)) { await waitReload(); msg("Defaults saved.", "ok"); }
}

async function addUser(name) {
  if (!/^[A-Za-z0-9._@-]+$/.test(name)) return msg("Use letters, numbers, dot, dash, underscore or @ in the name.", "err");
  if (cfg.users.some(x => x.name.toLowerCase() === name.toLowerCase())) return msg(name + " already exists.", "err");
  const bytes = crypto.getRandomValues(new Uint8Array(24));
  const newKey = "sk-team-" + Array.from(bytes, b => b.toString(16).padStart(2, "0")).join("");
  const next = structuredClone(cfg);
  next.users.push({ name, key: newKey });
  if (!(await put(next))) return;
  await waitReload();
  // Inside the app the page runs on 127.0.0.1, which teammates cannot reach.
  const base = (typeof cfg.public_url === "string" && /^https?:\/\//.test(cfg.public_url.trim()))
    ? cfg.public_url.trim().replace(/\/+$/, "") : location.origin;
  $("#newkey").replaceChildren(el("div", { className: "newkey" },
    el("p", {}, "Added " + name + ". Send them this. The key is shown only here."),
    setupBlock(base, newKey, typeof cfg.agy_model === "string" ? cfg.agy_model : "")));
  msg("");
}

function copyButton(label, value, aria) {
  const b = el("button", { type: "button", className: "slim", textContent: label, ariaLabel: aria || label, title: aria || label });
  b.onclick = async () => {
    try { await navigator.clipboard.writeText(value); b.textContent = "Copied"; }
    catch (err) { b.textContent = "Copy failed, select the text"; }
    setTimeout(() => { b.textContent = label; }, 2000);
  };
  return b;
}
const codeBox = (title, value, aria) => el("div", { className: "code" },
  el("div", { className: "ch" }, el("span", {}, title), copyButton("Copy", value, aria)), el("pre", {}, value));

// The one-line installers are setup.sh and setup.ps1, served by this plugin.
// They configure whichever of Claude Code, Codex and agy the person has installed.
function setupBlock(base, k, agyModel) {
  const script = base + "/v0/resource/plugins/fairshare/setup.sh";
  const oneLine = "curl -fsSL " + script + " | FAIRSHARE_KEY=" + k + " sh";
  const ps = "& ([scriptblock]::Create((irm " + base + "/v0/resource/plugins/fairshare/setup.ps1)))";
  const psLine = ps + " -Key " + k;
  const text = [
    "Key: " + k, "",
    "One-step setup. It configures Claude Code, Codex and agy, whichever are installed.",
    "Mac or Linux, in a terminal:",
    "  " + oneLine,
    "  Undo: curl -fsSL " + script + " | sh -s -- --undo",
    "Windows, in PowerShell:",
    "  " + psLine,
    "  Undo: " + ps + " -Undo", "",
    "Or by hand. On Windows, run setx NAME value where these say export NAME=value.",
    "Claude Code:", "  export ANTHROPIC_BASE_URL=" + base, "  export ANTHROPIC_AUTH_TOKEN=" + k, "",
    "Codex and other OpenAI-compatible tools:", "  base URL: " + base + "/v1", "  API key:  " + k, "",
    "Antigravity CLI (agy):", "  export GOOGLE_GEMINI_BASE_URL=" + base, "  export GEMINI_API_KEY=" + k,
    "  in ~/.gemini/antigravity-cli/settings.json set \"modelProvider\": \"gemini\"" +
      (agyModel ? " and \"model\": \"" + agyModel + "\"" : ", then pick a model with /model"), "",
    "Usage page: " + base + location.pathname,
  ].join("\n");
  return el("div", { className: "setup" },
    codeBox("Mac or Linux, in a terminal", oneLine, "Copy Mac or Linux command"),
    codeBox("Windows, in PowerShell", psLine, "Copy Windows command"),
    el("p", { className: "hint" }, "Each one sets up Claude Code, Codex and agy, whichever are installed. Open a new terminal afterwards."),
    el("details", { className: "more" }, el("summary", {}, "Key, undo and manual setup"),
      el("div", { className: "btns" }, copyButton("Copy all", text, "Copy all")), el("pre", {}, text)));
}

// The core reloads plugin config from its config file watcher, usually within a second.
async function waitReload() {
  await new Promise(r => setTimeout(r, 1500));
  await refresh();
}

// Reloads without losing a new person's key that is on screen. It moves the
// old box over, not a copy, so its copy buttons keep working.
async function refresh() {
  const keep = $("#newkey");
  await load();
  if (keep && $("#newkey")) $("#newkey").replaceWith(keep);
}
</script>
</body>
</html>
`
