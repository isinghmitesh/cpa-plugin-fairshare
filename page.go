package main

// markPath draws the Fair Share mark, three bars on a 22 by 22 grid.
const markPath = "M1 4a2 2 0 0 1 2-2h16v5H1zm0 5h13v5H1zm0 7h8v5H3a2 2 0 0 1-2-2z"

// usagePage is served at /v0/resource/plugins/fairshare/usage, the same bytes
// for every request. Teammates sign in with their own key and see their usage,
// which the plugin returns on GET /v1/models when asked with X-Fairshare-Usage.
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
    color-scheme: light;
    --bg: #fff; --text: #191b22; --muted: #636977; --line: #e3e5eb; --soft: #f6f7f9; --edge: #d5d8e0;
    --ink: #514ad6; --volume: #8996bd; --ok: #18845e; --warn: #aa6605; --bad: #c23939;
  }
  :root[data-theme=dark] {
    color-scheme: dark;
    --bg: #121316; --text: #eeeef1; --muted: #a2a6b2; --line: #2b2d34; --soft: #1b1c21; --edge: #393c46;
    --ink: #a49aff; --volume: #7e8cba; --ok: #4ec69b; --warn: #ecb35c; --bad: #ff8080;
  }
  * { box-sizing: border-box; }
  html { -webkit-text-size-adjust: 100%; }
  body { margin: 0; background: var(--bg); color: var(--text); font: 14px/1.45 -apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif;
    font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .wrap { max-width: 1144px; margin: 0 auto; padding: 0 max(24px, env(safe-area-inset-right)) 44px max(24px, env(safe-area-inset-left)); }
  /* The Management Center's floating buttons reach 76px down from the top of the frame. */
  [data-embedded] .wrap { padding-top: 80px; }
  [hidden], #msg:empty { display: none !important; }
  .top, .toolbar, .row, .btns, .check, .heading, .controls, .status, .line, .ch { display: flex; align-items: center; gap: 8px; }
  .top, .heading, .line, .ch { justify-content: space-between; }
  .top { min-height: 64px; border-bottom: 1px solid var(--line); }
  .brand { font-size: 16px; font-weight: 650; letter-spacing: -.035em; white-space: nowrap; }
  .brand svg { color: var(--ink); }
  .version { font-size: 12px; font-weight: 450; letter-spacing: 0; color: var(--muted); }
  #who { font-size: 13px; color: var(--muted); padding-left: 12px; margin-left: 4px; border-left: 1px solid var(--edge); }
  .toolbar, .btns, .heading { flex-wrap: wrap; }
  h1, h2, h3, p { margin: 0; }
  h1 { font-size: 25px; font-weight: 650; letter-spacing: -.04em; }
  h2 { font-size: 18px; font-weight: 620; letter-spacing: -.025em; }
  .heading, #out > h2 { margin: 26px 0 14px; }
  .muted, .small, .hint, .count, .check, label { font-size: 13px; color: var(--muted); }
  #updated { margin-right: 6px; }
  button, select, summary { font: inherit; font-size: 13px; font-weight: 500; min-height: 34px; padding: 0 11px; border-radius: 6px;
    border: 1px solid var(--edge); background: var(--bg); color: var(--text); cursor: pointer; touch-action: manipulation; }
  select { max-width: min(40vw, 300px); }
  button:hover, summary:hover, select:hover { background: var(--soft); }
  button.primary { color: var(--bg); background: var(--text); border-color: var(--text); }
  button.primary:hover { opacity: .88; }
  button.danger { color: var(--bg); background: var(--bad); border-color: var(--bad); }
  button.danger:hover { background: var(--bad); opacity: .88; }
  button.slim { min-height: 30px; padding: 0 9px; }
  #signout, summary { border-color: transparent; }
  input:not([type=checkbox]):not([type=range]) { font: inherit; font-size: 16px; min-height: 40px; width: 100%; min-width: 0;
    padding: 0 10px; border: 1px solid var(--edge); border-radius: 6px; background: var(--bg); color: var(--text); }
  input::placeholder { color: var(--muted); }
  :focus-visible, .charts:focus-within { outline: 2px solid var(--ink); outline-offset: 3px; }
  .card, .overview, .people { border: 1px solid var(--line); border-radius: 10px; }
  .card { padding: 18px; }
  #msg { margin: 12px 0; padding: 10px 12px; border-radius: 6px; background: var(--soft); }
  #msg.err { color: var(--bad); }
  #msg.ok { color: var(--ok); }
  .signin { max-width: 420px; margin: 10vh auto 0; display: grid; gap: 16px; }
  .row input { flex: 1; }
  .check input { width: 18px; height: 18px; margin: 0; }

  .period { display: flex; border-radius: 7px; background: var(--soft); padding: 2px; }
  .period button { min-height: 30px; color: var(--muted); background: transparent; border-color: transparent; }
  .period button[aria-pressed=true] { background: var(--bg); border-color: var(--line); color: var(--text); box-shadow: 0 1px 2px #0000000a; }
  .overview { display: grid; grid-template-columns: minmax(218px, 24%) 1fr; }
  .totals { display: grid; align-content: space-between; gap: 16px; padding: 22px 24px; border-right: 1px solid var(--line); }
  .total strong { display: inline-block; font-weight: 600; font-size: 25px; letter-spacing: -.035em; }
  .total .bar { margin: 4px 0 6px; }
  .running { display: flex; align-items: baseline; gap: 6px; flex-wrap: wrap; border-top: 1px solid var(--line); padding-top: 13px; }
  .running b { font-size: 16px; }
  .running .status { margin-left: auto; }
  .models { font-size: 12px; color: var(--muted); width: 100%; }
  .charts { display: flex; flex-direction: column; justify-content: center; position: relative; min-width: 0; padding: 17px 22px 14px; font-size: 12px; color: var(--muted); }
  .charts b { color: var(--text); font-weight: 550; font-size: 13px; }
  .charts b::before { content: ""; display: inline-block; width: 9px; height: 9px; border-radius: 2px; margin-right: 7px; background: var(--ink); }
  .charts .volume b::before { background: var(--volume); }
  .charts output { color: var(--text); }
  .plot { flex-grow: 2; height: 78px; position: relative; margin: 12px 0 16px 46px; }
  .plot.volume { flex-grow: 1; height: 54px; margin-bottom: 6px; }
  .tick { position: absolute; width: 100%; border-top: 1px dashed var(--line); }
  .tick span { white-space: nowrap; position: absolute; right: calc(100% + 9px); transform: translateY(-55%); }
  .plot svg { width: 100%; height: 100%; position: relative; display: block; color: var(--ink); }
  .volume svg { color: var(--volume); }
  .axis { display: flex; justify-content: space-between; margin-left: 46px; position: relative; height: 18px; }
  .axis span { position: absolute; transform: translateX(-50%); }
  .axis span:last-child { position: static; transform: none; margin-left: auto; }
  .cursor { position: absolute; inset-block: 0; border-left: 1px solid currentColor; }
  .inspect { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; opacity: 0; cursor: crosshair; touch-action: pan-y; }
  .quiet { position: absolute; inset: 0; display: grid; place-items: center; }

  .day { position: relative; min-width: 0; font-size: 12px; color: var(--muted); }
  .day .line { margin-bottom: 8px; }
  .day strong { font-weight: 600; font-size: 14px; color: var(--text); }
  .trace { cursor: crosshair; touch-action: pan-y; position: relative; height: 48px; border-bottom: 1px solid var(--line); }
  .trace .inspect { pointer-events: none; }
  .trace::after { content: ""; position: absolute; inset: 0 -5px; }
  .trace svg { position: relative; display: block; width: 100%; height: 100%; color: var(--ink); overflow: visible; }
  .trace:has(:focus-visible) { outline: 2px solid var(--ink); outline-offset: 4px; }
  .hour { position: absolute; inset-block: 0; background: var(--ink); opacity: .16; border-inline: 1px solid var(--ink); min-width: 1px; }
  .day output { font-size: 12px; font-weight: 550; color: var(--ink); }
  .day output:not([hidden]) + b { display: none; }
  @media (min-width: 741px) {
    .person .day output { position: absolute; z-index: 1; bottom: calc(100% + 3px); transform: translateX(-50%); padding: 4px 9px;
      white-space: nowrap; background: var(--text); color: var(--bg); border-radius: 5px; pointer-events: none; }
  }
  .overview .day { align-self: center; padding: 20px 24px; }
  .overview .trace { height: 144px; margin: 18px 0 0 46px; }
  .overview .day .axis { margin-top: 6px; }
  .overview .day b { color: var(--text); font-weight: 550; font-size: 13px; }
  .person .day { --gap: 12px; --amount: 64px; display: flex; gap: var(--gap); align-items: center; }
  .person .trace { flex: 1; }
  .person .day strong { font-size: 13px; font-weight: 550; display: block; text-align: right; }
  .person .day .line { flex: 0 0 var(--amount); justify-content: flex-end; order: 1; margin: 0; }
  .person .day .axis, .person .day b { display: none; }
  .labels .line { font-size: 12px; }
  .labels .line span { font-weight: 400; }

  .count { margin-left: 6px; font-weight: 500; }
  .flags { display: flex; gap: 14px; margin: 0 auto 0 12px; }
  .ok { color: var(--ok); } .warn { color: var(--warn); } .bad { color: var(--bad); } .off { color: var(--muted); }
  .status { gap: 6px; font-size: 12px; font-weight: 500; }
  .status::before { content: ""; background: currentColor; width: 6px; height: 6px; border-radius: 50%; flex: none; }
  .columns { display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(0, 2fr) 130px repeat(2, minmax(0, 1fr)) 106px 66px 54px;
    align-items: center; gap: 1.5%; padding: 14px 18px; }
  .pace { font-size: 12px; color: var(--muted); }
  .pace strong { display: block; font-size: 13px; font-weight: 550; color: var(--text); }
  .person .pace { text-align: right; }
  .totals .pace { font-size: 13px; }
  .totals .pace strong { font-size: 16px; }
  .labels { color: var(--muted); background: var(--soft); font-size: 12px; font-weight: 500; padding-block: 9px; border-radius: 10px 10px 0 0; }
  .person { position: relative; border-top: 1px solid var(--line); }
  .person h3 { font-weight: 580; font-size: 14px; margin-bottom: 3px; }
  .meter, .metric { font-size: 13px; text-align: right; }
  .labels .metric { font-size: inherit; }
  .meter span, .metric span { color: var(--muted); }
  .meter b { font-weight: 550; }
  .meter .limit { min-height: 0; padding: 0; border: 0; border-radius: 3px; background: none; color: var(--muted); font-size: inherit;
    font-weight: 400; text-decoration: underline dashed var(--edge); text-underline-offset: 3px; }
  .meter .limit:hover { background: none; color: var(--text); text-decoration-color: currentColor; }
  .bar { height: 4px; border-radius: 2px; background: var(--line); overflow: hidden; margin-top: 6px; }
  .bar i { display: block; height: 100%; background: var(--ok); }
  .bar i.warn { background: #db911b; } .bar i.full { background: var(--bad); }
  .bar.none { visibility: hidden; }
  .mobile { display: none; }
  summary { list-style: none; display: inline-flex; align-items: center; gap: 9px; }
  summary::-webkit-details-marker { display: none; }
  summary::after { content: ""; width: 6px; height: 6px; border: solid currentColor; border-width: 0 1.5px 1.5px 0; transform: translateY(-2px) rotate(45deg); }
  details[open] > summary::after { transform: translateY(2px) rotate(225deg); }
  .person > .edit { position: absolute; top: 21px; right: 10px; border-color: transparent; }
  .newkey { margin-bottom: 14px; }
  .newkey > p { margin-bottom: 10px; font-size: 14px; font-weight: 600; }

  /* One dialog edits a person, the team defaults or adds a person. */
  dialog { width: min(480px, calc(100% - 24px)); max-height: calc(100% - 24px); padding: 0; overflow: auto; overscroll-behavior: contain;
    border: 1px solid var(--edge); border-radius: 12px; background: var(--bg); color: var(--text); box-shadow: 0 24px 60px #00000038; }
  [data-embedded] dialog { max-height: calc(100% - 168px); }
  dialog::backdrop { background: #10121880; }
  [data-theme=dark] dialog::backdrop { background: #000000b3; }
  .dlg { display: grid; gap: 16px; padding: 20px 22px 22px; }
  .dlg header { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
  .dlg h2 { font-size: 17px; }
  .dlg .x { flex: none; width: 32px; min-height: 32px; padding: 0; margin: -6px -10px 0 0; border-color: transparent; color: var(--muted); font-size: 20px; line-height: 1; }
  .dlg fieldset { display: grid; gap: 16px; min-width: 0; margin: 0; padding: 0; border: 0; }
  .fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 16px; }
  .dlg label:not(.check) { display: grid; gap: 5px; align-content: start; color: var(--text); font-weight: 500; }
  .help, .error { font-size: 12px; font-weight: 400; color: var(--muted); }
  .error { color: var(--bad); }
  .error:empty, .alert:empty { display: none; }
  input[aria-invalid=true] { border-color: var(--bad); }
  .access { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding-top: 16px; border-top: 1px solid var(--line); }
  .access .check { align-items: flex-start; color: var(--text); font-weight: 500; }
  .access .check input { margin-top: 1px; flex: none; }
  .access .help { display: block; margin-top: 2px; }
  button.remove { flex: none; margin-right: -11px; border-color: transparent; color: var(--bad); }
  .alert { padding: 9px 11px; border-radius: 6px; background: var(--soft); color: var(--bad); font-size: 13px; }
  .dlg footer { display: flex; justify-content: flex-end; gap: 8px; }
  .empty { text-align: center; color: var(--muted); padding: 28px 12px; }
  .setup { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
  .setup .hint, .more { grid-column: 1/-1; }
  .code { border: 1px solid var(--line); border-radius: 7px; overflow: hidden; }
  .pricebox > summary { display: flex; flex-wrap: wrap; gap: 6px 10px; width: fit-content; max-width: 100%; margin: 26px 0 14px;
    padding-left: 0; cursor: pointer; }
  .pricebox > summary:hover { background: none; }
  .pricebox:not([open]) > summary { margin-bottom: 0; }
  .pricebox > summary .count { margin-left: 0; color: var(--muted); font-size: 13px; }
  .prices { padding-block: 6px; }
  .prices > .hint { margin: 10px 0; }
  .price { display: grid; grid-template-columns: minmax(0, 1.2fr) minmax(0, .8fr) minmax(0, 2.2fr); gap: 12px;
    align-items: baseline; padding: 11px 0; border-top: 1px solid var(--line); font-size: 13px; }
  .prices > .hint + .price { border-top: 0; }
  .price b { font-weight: 550; overflow-wrap: anywhere; }
  .price span { color: var(--muted); font-variant-numeric: tabular-nums; }
  .price .warn { color: var(--warn); }
  .ch { padding: 6px 8px 6px 12px; background: var(--soft); font-size: 13px; font-weight: 550; }
  pre { margin: 0; padding: 12px; font: 12.5px/1.55 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; white-space: pre-wrap; word-break: break-all; }
  .more pre { margin-top: 6px; background: var(--soft); }
  .more summary { padding-left: 0; color: var(--ink); }

  @media (max-width: 1080px) {
    .columns { grid-template-columns: minmax(0, 1fr) minmax(0, 1.7fr) 126px repeat(2, minmax(0, 1fr)) 56px 60px;
      gap: 1.3%; padding-inline: 12px; }
    .calls { display: none; }
    .meter .mobile:last-child { display: block; margin-top: 5px; font-size: 12px; }
    .person .day { --gap: 6px; }
    .labels .line span { display: none; }
  }
  @media (max-width: 880px) {
    .totals { padding: 18px; }
    .charts { padding-inline: 14px; }
    .wrap { padding-inline: 16px; }
    .axis span:nth-child(even):not(:last-child) { display: none; }
  }
  @media (min-width: 741px) and (max-width: 880px) {
    .columns { grid-template-columns: minmax(0, 1fr) minmax(0, 1.45fr) 126px 90px 106px 50px 60px; gap: 8px; }
    .person .day { --amount: 50px; }
    .meter, .metric { font-size: 12px; }
  }
  @media (max-width: 740px) {
    .overview .day { padding: 14px; }
    .overview .trace { height: 100px; }
    .overview .tick { font-size: 11px; }
    .person .day { grid-column: 1/-1; display: block; }
    .person .day .line { justify-content: space-between; margin: 0 0 6px; }
    .person .day .axis { display: flex; margin: 5px 0 0; }
    .person .day b { display: block; font-weight: 400; }
    .person .trace { height: 55px; }
    .day .axis { font-size: 11px; }
    .person > .edit { top: 14px; }
    .price { grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; }
    .price span:last-child { grid-column: 1/-1; }
    .top { flex-wrap: wrap; padding: 10px 0; gap: 0; }
    .overview, .setup { grid-template-columns: minmax(0, 1fr); }
    .totals { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px 14px; padding: 14px; border: 0; border-bottom: 1px solid var(--line); }
    .total strong { font-size: 21px; }
    .running { grid-column: 1/-1; border: 0; padding: 0; }
    .charts { padding-block: 12px; }
    .plot { margin-left: 46px; height: 65px; }
    .plot.volume { height: 43px; }
    .labels, .bar.none { display: none; }
    .person:first-of-type { border: 0; }
    .columns:not(.labels) { grid-template-columns: repeat(2, minmax(0, 1fr)); padding: 14px; gap: 10px 16px; }
    .identity { grid-column: 1/-1; padding-right: 58px; }
    .identity h3 { font-size: 15px; }
    .mobile { display: block; font-size: 12px; }
    .meter, .metric { text-align: left; align-self: start; }
    .pace { grid-column: 1/-1; display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
    .totals .pace strong { font-size: 14px; }
    .metric:not(.calls) { grid-column: 1/-1; display: flex; gap: 4px; font-size: 12px; }
    .metric .models { width: auto; margin-left: auto; }
    .flags { order: 3; width: 100%; margin: 0; }
    .heading { margin: 20px 0 10px; }
    .heading h1 { font-size: 22px; }
    button, select, summary, button.slim { min-height: 38px; }
    .period button { min-height: 34px; }
    .card { padding: 12px; }
  }
  @media (max-width: 480px) {
    .dlg { padding: 16px; }
    .fields { grid-template-columns: minmax(0, 1fr); }
    .access { flex-wrap: wrap; }
    button.remove { margin: 0 0 0 -11px; }
    .dlg footer button { flex: 1; }
  }
  @media (max-width: 540px) {
    .top { row-gap: 6px; }
    .toolbar { width: 100%; gap: 4px; }
    #updated { margin-right: auto; }
    .filters:has(select) { width: 100%; justify-content: space-between; }
    select { max-width: calc(100% - 155px); }
    .axis, .charts { font-size: 11px; }
    .brand { margin-block: 4px; }
  }
  @media (max-width: 365px) {
    .wrap { padding-inline: 10px; }
    .btns { gap: 6px; }
    .period button { padding-inline: 8px; }
    .overview .day { padding: 12px; }
    .total strong { font-size: 19px; }
    .total .small { font-size: 12px; }
    button, select { padding-inline: 8px; }
    .meter, .muted, .hint { font-size: 12px; }
    .charts { padding-inline: 10px; }
  }
</style>
</head>
<body>
<main class="wrap">
<header class="top">
  <div class="row">
    <div class="brand row">
      <svg width="22" height="22" viewBox="0 0 22 22" fill="currentColor" aria-hidden="true">
        <path d="{{mark}}"/>
      </svg>Fair Share<span class="version">v{{version}}</span>
    </div>
    <span id="who" hidden></span>
  </div>
  <div id="bar" class="toolbar" hidden>
    <span id="updated" class="muted"></span>
    <button id="refresh" class="slim row" type="button">
      <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M14 6A6 6 0 1 0 13.5 11M14 2v4h-4"/>
      </svg>Refresh
    </button>
    <button id="signout" class="slim" type="button">Sign out</button>
  </div>
</header>
<form id="signin" class="card signin">
  <h1>View usage</h1>
  <input id="key" type="password" aria-label="API or management key" placeholder="Your API key" autocomplete="off" required>
  <label class="check"><input id="admin" type="checkbox"> Admin (management key)</label>
  <button class="primary">Sign in</button>
</form>
<p id="msg" role="status" class="muted"></p>
<div id="out"></div>
<dialog id="editor" aria-labelledby="editor-title"></dialog>
</main>

<script>
"use strict";
const CFG = "/v8/management/config/plugins/configs/fairshare";
let selected = "", hours = 24;
let key = "", admin = false, cfg = null, etag = "", busy = false;
// Whether the model price list is open, kept across refreshes and visits.
const PRICES_OPEN = "fairshare-prices-open";
let pricesOpen = false;
try { pricesOpen = localStorage.getItem(PRICES_OPEN) === "1"; } catch (e) {}
const $ = s => document.querySelector(s);
const el = (tag, props = {}, ...kids) => { const e = Object.assign(document.createElement(tag), props); for (const k of kids) e.append(k); return e; };
// One dialog edits a person, the team defaults or adds a person. It sits
// outside #out, so a refresh that redraws the list leaves it open.
const editor = $("#editor");
let saving = false, changed = () => false, alertBox = null, opener = "";
// The buttons that open the dialog, by name. A save redraws the list, so focus
// goes back to the new copy of the button that opened the dialog.
let openers = new Map();
const msg = (t, cls = "muted") => {
  // The page's message line is behind the open dialog, so errors go inside it.
  if (cls === "err" && alertBox && editor.open) { alertBox.textContent = t; return; }
  $("#msg").textContent = t; $("#msg").className = cls;
  if (cls === "err") $("#msg").scrollIntoView({ block: "nearest" });
};
const api = (path, opts = {}) => fetch(path, { ...opts, cache: "no-store", headers: { Authorization: "Bearer " + key, ...(opts.headers || {}) } });
const usd = v => "$" + (Math.round(v * 100) / 100).toFixed(2);
const usdLimit = v => Number.isInteger(v) ? "$" + v : usd(v);
const hhmm = d => d.toTimeString().slice(0, 5);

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

// The web Management Center shows plugin pages in a frame and floats its own
// buttons over the frame's top corners, so a framed page leaves room for them.
try { if (window.self !== window.top) document.documentElement.setAttribute("data-embedded", ""); } catch (e) {}
try {
  window.addEventListener("storage", e => { if (e.key === "cli-proxy-theme") applyTheme(); });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", applyTheme);
} catch (e) {}

$("#signin").addEventListener("submit", e => {
  e.preventDefault();
  if (busy) return;
  key = $("#key").value.trim(); admin = $("#admin").checked; $("#key").value = "";
  load(true);
});
$("#refresh").addEventListener("click", () => { if (!busy) return refresh(); });
function signOut() {
  opener = "";
  if (editor.open) editor.close();
  key = ""; admin = false; cfg = null; selected = ""; hours = 24;
  $("#out").replaceChildren(); $("#bar").hidden = true; $("#who").hidden = true; $("#signin").hidden = false;
  msg("");
}
$("#signout").addEventListener("click", signOut);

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

// Usage refreshes every minute while the page is visible, nobody is typing and
// the dialog is closed.
setInterval(() => {
  if (!key || busy || document.hidden || editor.open) return;
  const a = document.activeElement;
  if (a && (a.tagName === "INPUT" || a.tagName === "TEXTAREA" || a.tagName === "SELECT")) return;
  refresh();
}, 60000);

// Escape closes the dialog without saving, except while a save is running.
editor.addEventListener("cancel", e => { if (saving) e.preventDefault(); });
// A click on the backdrop closes the dialog only if nothing in it was changed.
editor.addEventListener("click", e => { if (e.target === editor && !saving && !changed()) editor.close(); });
editor.addEventListener("close", () => {
  editor.replaceChildren(); alertBox = null; changed = () => false; saving = false;
  const back = openers.get(opener);
  opener = "";
  if (back && back.isConnected !== false) back.focus();
});

function signedIn(label) {
  $("#signin").hidden = true; $("#bar").hidden = false;
  $("#who").textContent = label; $("#who").hidden = false;
  $("#updated").textContent = "Updated " + hhmm(new Date());
}

async function load(first) {
  const requestKey = key;
  busy = true;
  try {
    if (first) msg("Loading...");
    if (!admin) {
      // The plugin answers this model-list request with the caller's own
      // usage. The core checks the key first, as for any API request.
      const r = await api("/v1/models", { headers: { "X-Fairshare-Usage": "1" } });
      if (requestKey !== key) return;
      if (!r.ok) {
        signOut();
        return msg("That key was not accepted.", "err");
      }
      if (r.headers.get("X-Fairshare-Usage") !== "1") {
        signOut();
        return msg("The proxy accepts that key, but it is not a Fair Share key. Use the key an admin gave you.", "err");
      }
      const me = await r.json();
      if (requestKey !== key) return;
      render([me]);
      const s = me.setup || {};
      $("#out").append(el("h2", {}, "Set up your coding agents"),
        el("div", { className: "card" }, setupBlock(publicBase(s.public_url), key, s.agy_model, s.agy_models)));
      signedIn(me.name || "Teammate");
      return msg("");
    }
    const r = await api("/v0/management/fairshare/usage");
    if (requestKey !== key) return;
    if (!r.ok) {
      signOut();
      return msg("That management key was not accepted. After 5 wrong tries the management API locks for 30 minutes.", "err");
    }
    const data = await r.json();
    if (requestKey !== key) return;
    const c = await api(CFG);
    if (!c.ok) {
      if (first) signOut();
      return msg("Could not read the plugin config. HTTP " + c.status, "err");
    }
    const config = await c.json();
    if (requestKey !== key) return;
    // Cloudflare and some other proxies turn the ETag into a weak one (W/"...")
    // when they compress the response. The core compares If-Match strongly.
    etag = (c.headers.get("ETag") || "").replace(/^W\//, "");
    cfg = config;
    if (!Array.isArray(cfg.users)) cfg.users = [];
    render(data.users, data.prices);
    signedIn("Admin");
    msg("");
    return true;
  } catch (e) {
    if (first) signOut();
    msg("Could not load usage. Check the connection and try again.", "err");
  } finally { busy = false; }
}

const pct = (spend, limit) => limit > 0 ? spend / limit * 100 : 0;
const level = p => p >= 100 ? "full" : p >= 80 ? "warn" : "";

function progress(spend, limit) {
  const p = pct(spend, limit);
  const fill = el("i", { className: level(p) });
  fill.style.width = Math.min(100, p) + "%";
  return el("div", { className: "bar" + (limit ? "" : " none") }, fill);
}

const count = v => (v || 0).toLocaleString();
const cap = v => v ? " of " + usdLimit(v) : " · no limit";
const running = u => count(u.running) + (u.max_concurrent ? " of " + u.max_concurrent : "");
function userStatus(u) {
  const s = stateOf(u);
  return el("span", { className: "status " + s.cls }, s.text);
}

function pace(u) {
  const rate = u.dollars_per_hour || 0;
  let forecast;
  if (u.disabled || u.blocked_until) forecast = "No projection";
  else if (!u.limit_5h) forecast = "No 5h limit";
  else if (!rate) forecast = "Idle";
  else if (u.projected_5h_ms) forecast = "5h limit around " + hhmm(new Date(u.projected_5h_ms));
  else forecast = "Stays under 5h limit";
  return el("div", { className: "pace", title: "The rate uses the last 60 minutes of spend and drops to zero after 15 minutes without a paid request." },
    el("strong", {}, dollars(rate) + "/hr"), el("span", {}, forecast));
}

function totals(users, personal) {
  const sum = f => users.reduce((a, u) => a + (u[f] || 0), 0);
  const person = personal && users[0];
  function total(label, field) {
    const spend = sum("spend_" + field), limit = person && person["limit_" + field];
    const box = el("div", { className: "total" }, el("div", { className: "muted" }, label), el("strong", {}, usd(spend)));
    if (person) box.append(el("span", { className: "small" }, cap(limit)), progress(spend, limit));
    const n = sum("requests_" + field);
    box.append(el("div", { className: "muted" }, count(n) + (n === 1 ? " request" : " requests")));
    return box;
  }
  const live = el("div", { className: "running" }, el("b", {}, person ? running(person) : count(sum("running"))), "running now");
  if (person) {
    live.append(userStatus(person));
    if (person.rpm) live.append(el("div", { className: "models" }, "Max " + person.rpm + " per minute"));
    if (person.models?.length) live.append(el("div", { className: "models" }, "Models: " + person.models.join(", ")));
  }
  const box = el("div", { className: "totals" }, total("Last 5 hours", "5h"), total("Last 7 days", "7d"));
  if (person) box.append(pace(person));
  box.append(live);
  return box;
}

// Every report in a response uses the same ten-minute intervals, oldest first,
// on the clock. The newest one is still filling, so a view of N hours shows
// one interval more than N hours.
function combine(users, hours) {
  const size = Math.min(users[0].series.length, hours * 3600 / users[0].bucket_seconds + 1);
  const bins = users[0].series.slice(-size).map(() => ({ cost: 0, requests: 0 }));
  for (const u of users) {
    u.series.slice(-size).forEach((b, i) => {
      bins[i].cost += b.cost;
      bins[i].requests += b.requests;
    });
  }
  return bins;
}

function svg(tag, attrs) {
  const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [name, value] of Object.entries(attrs)) node.setAttribute(name, value);
  return node;
}

const dollars = v => v > 0 && v < .01 ? "<$0.01" : usd(v);
function chartMax(peak, cost) {
  const unit = Math.pow(10, Math.floor(Math.log10(peak || 1)));
  return [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].map(n => n * unit).find(n => n >= peak && (cost || Number.isInteger(n)));
}
function tickValue(amount) {
  return amount > 0 && amount < .001 ? amount.toExponential(0)
    : amount.toLocaleString("en-US", { notation: "compact", maximumSignificantDigits: 3 });
}
function plot(values, cost) {
  const cls = cost ? "" : " volume";
  const box = el("div", { className: "plot" + cls });
  const peak = Math.max(...values);
  const max = chartMax(peak, cost);
  for (const fraction of cost ? [0, .5, 1] : [0, 1]) {
    const value = tickValue(max * fraction);
    const tick = el("div", { className: "tick" }, el("span", {}, (cost ? "$" : "") + value));
    tick.style.bottom = fraction * 100 + "%";
    box.append(tick);
  }
  const width = values.length * 10;
  const chart = svg("svg", { viewBox: "0 0 " + width + " 100", preserveAspectRatio: "none", role: "img",
    "aria-label": (cost ? "Spend" : "Requests") + " per 10 minutes. Peak " + (cost ? dollars(peak) : count(peak)) + "." });
  const heights = values.map(v => v / max * 100);
  if (cost) {
    const points = heights.map((h, i) => (i * 10 + 5) + "," + (100 - h)).join(" ");
    chart.append(svg("polygon", { points: "5,100 " + points + " " + (width - 5) + ",100", fill: "currentColor", opacity: .09 }),
      svg("polyline", { points, fill: "none", stroke: "currentColor", "stroke-width": 2, "stroke-linejoin": "round", "vector-effect": "non-scaling-stroke" }));
  } else {
    heights.forEach((h, i) => chart.append(svg("rect", { x: i * 10 + 1.5, y: 100 - h, width: 7, height: h, rx: .7, fill: "currentColor" })));
  }
  const cursor = el("div", { className: "cursor", hidden: true });
  box.append(chart, cursor);
  return { box, cursor };
}

function charts(users, hours) {
  if (!users[0]?.series?.length) return el("div", { className: "empty" }, "No usage history yet.");
  const bins = combine(users, hours);
  const step = users[0].bucket_seconds * 1000;
  const start = users[0].series_end_ms - bins.length * step;
  const time = i => hhmm(new Date(start + i * step));
  const spend = plot(bins.map(b => b.cost), true);
  const requests = plot(bins.map(b => b.requests), false);
  const costLabel = el("output"), requestLabel = el("output");
  // Label whole hours. In time zones off the ten-minute grid, label every hour back from now instead.
  const axis = el("div", { className: "axis" }), n = bins.length, perHour = 3600000 / step;
  let marks = [];
  for (let j = 0; j <= n; j++) if (new Date(start + j * step).getMinutes() === 0) marks.push(j);
  if (!marks.length) for (let j = n - perHour; j > 0; j -= perHour) marks.unshift(j);
  for (const j of marks.filter(j => j / n <= .9)) {
    const label = el("span", {}, time(j));
    label.style.left = j / n * 100 + "%";
    axis.append(label);
  }
  axis.append(el("span", {}, "Now"));
  const inspect = el("input", { type: "range", className: "inspect", min: 0, max: bins.length - 1, value: bins.length - 1,
    ariaLabel: "Usage per 10 minutes over the last " + hours + " hours" });
  function read(i) {
    const b = bins[i], when = time(i) + " to " + (i === bins.length - 1 ? "now" : time(i + 1));
    const n = count(b.requests) + (b.requests === 1 ? " request" : " requests");
    for (const { cursor } of [spend, requests]) {
      cursor.hidden = false;
      cursor.style.left = (i + .5) / bins.length * 100 + "%";
    }
    inspect.value = i;
    inspect.setAttribute("aria-valuetext", when + ", " + dollars(b.cost) + ", " + n);
    costLabel.textContent = when + " · " + dollars(b.cost);
    requestLabel.textContent = n;
  }
  function reset() {
    spend.cursor.hidden = requests.cursor.hidden = true;
    costLabel.textContent = requestLabel.textContent = "Per 10 min";
  }
  function point(e) {
    const rect = spend.box.getBoundingClientRect();
    const index = Math.floor((e.clientX - rect.left) / rect.width * bins.length);
    read(Math.max(0, Math.min(bins.length - 1, index)));
  }
  inspect.onfocus = inspect.oninput = () => read(Number(inspect.value));
  inspect.onblur = reset;
  inspect.onpointerdown = e => { e.preventDefault(); point(e); };
  inspect.onpointermove = point;
  inspect.onpointerleave = e => { if (e.pointerType === "mouse" && document.activeElement !== inspect) reset(); };
  read(bins.length - 1);
  reset();
  if (!bins.some(b => b.requests)) spend.box.append(el("span", { className: "quiet" }, "No requests in the last " + hours + " hours"));
  return el("div", { className: "charts" },
    el("div", { className: "line" }, el("b", {}, "Spend"), costLabel), spend.box,
    el("div", { className: "line volume" }, el("b", {}, "Requests"), requestLabel), requests.box, axis, inspect);
}

// Quarter hours end on the UTC grid. Split at local clock hours, using
// elapsed time for widths so both partial hours and DST changes fit.
function hourly(users) {
  const now = users[0].as_of_ms, start = now - 86400000, quarter = 900000;
  const bins = [];
  let from = start, cost = 0, total = 0;
  const end = Math.ceil(now / quarter) * quarter;
  const n = users[0].costs_15m.length;
  for (let i = 0; i < n; i++) {
    const to = Math.min(end - (n - 1 - i) * quarter, now);
    if (to <= start) continue;
    for (const u of users) cost += u.costs_15m[i];
    if (to !== now && new Date(to).getMinutes() !== 0) continue;
    total += cost;
    bins.push({ from, to, cost, total });
    from = to;
    cost = 0;
  }
  return bins;
}

function dayChart(bins, name, sharedMax) {
  const total = bins.at(-1).total, max = sharedMax || chartMax(total, true);
  const x = t => (t - bins[0].from) / 86400000 * 100;
  const trace = el("div", { className: "trace" });
  const times = el("div", { className: "axis" });
  const chart = svg("svg", { viewBox: "0 0 100 100", preserveAspectRatio: "none", "aria-hidden": "true" });
  if (!sharedMax) {
    for (const f of [0, .5, 1]) {
      const tick = el("div", { className: "tick" }, el("span", {}, "$" + tickValue(max * f)));
      tick.style.bottom = f * 100 + "%";
      trace.append(tick);
    }
  }
  for (const b of bins) {
    const t = new Date(b.from);
    if (t.getHours() % 4 || t.getMinutes() || x(b.from) < 5 || x(b.from) > 85) continue;
    const label = el("span", {}, hhmm(t));
    label.style.left = x(b.from) + "%";
    times.append(label);
  }
  times.append(el("span", {}, "Now"));
  const points = "0,100 " + bins.map(b => x(b.to) + "," + (100 - b.total / max * 100)).join(" ");
  chart.append(svg("polygon", { points: points + " 100,100", fill: "currentColor", opacity: .07 }),
    svg("polyline", { points, fill: "none", stroke: "currentColor", "stroke-width": 2,
      "stroke-linejoin": "round", "vector-effect": "non-scaling-stroke" }));
  const band = el("div", { className: "hour", hidden: true });
  const tip = el("output", { hidden: true });
  const last = bins.length - 1;
  const inspect = el("input", { type: "range", className: "inspect", min: 0, max: last, value: last,
    ariaLabel: name + ", hourly spend over the last 24 hours, total " + dollars(total) });
  function read(i) {
    const b = bins[i], left = x(b.from), right = x(b.to);
    const from = new Date(b.from), to = new Date(b.to);
    // At the autumn clock change an hour can start and end at 01:00.
    const repeated = from.getTimezoneOffset() < to.getTimezoneOffset();
    const time = d => hhmm(d) + (repeated ? " " + d.toTimeString().slice(9, 17) : "");
    const when = time(from) + " to " + (i === last ? "now" : time(to));
    band.hidden = tip.hidden = false;
    band.style.left = left + "%";
    band.style.width = right - left + "%";
    if (sharedMax) tip.style.left = "calc((100% - var(--amount) - var(--gap)) * " + (left + right) / 200 + ")";
    tip.textContent = when + " · " + dollars(b.cost);
    inspect.value = i;
    inspect.setAttribute("aria-valuetext", when + ", " + dollars(b.cost));
  }
  function reset() { band.hidden = tip.hidden = true; }
  function point(e) {
    const rect = trace.getBoundingClientRect();
    const position = (e.clientX - rect.left) / rect.width * 100;
    const i = bins.findIndex(b => position <= x(b.to));
    const index = i < 0 ? last : i;
    if (tip.hidden || index !== Number(inspect.value)) read(index);
  }
  // Native range thumbs reserve space on both ends and use equal widths.
  // Handle pointers on the plot so taps match even a partial hour.
  inspect.oninput = inspect.onfocus = () => read(Number(inspect.value));
  inspect.onblur = reset;
  trace.onpointerdown = e => { e.preventDefault(); inspect.focus({ preventScroll: true }); point(e); };
  trace.onpointermove = point;
  trace.onpointerleave = e => { if (e.pointerType === "mouse" && document.activeElement !== inspect) reset(); };
  read(last);
  reset();
  trace.append(chart, band, inspect);
  return el("div", { className: "day" },
    el("div", { className: "line" }, tip, el("b", {}, sharedMax ? "Last 24 hours" : "Running total · last 24 hours"), el("strong", {}, dollars(total))),
    trace, times);
}

function overview(users) {
  const panel = el("section", { className: "overview" });
  const filters = el("div", { className: "controls filters" });
  if (admin) {
    if (!users.some(u => u.name === selected)) selected = "";
    const picker = el("select", { ariaLabel: "Show usage for" }, el("option", { value: "" }, "Whole team"),
      ...users.map(u => el("option", { value: u.name }, u.name)));
    picker.value = selected;
    picker.onchange = () => { selected = picker.value; draw(); };
    filters.append(picker);
  }
  const periods = [4, 5, 24];
  const buttons = periods.map(h => el("button", { type: "button", ariaLabel: "Last " + h + " hours",
    onclick: () => { hours = h; draw(); } }, h + "h"));
  filters.append(el("div", { className: "period" }, ...buttons));
  function draw() {
    buttons.forEach((b, i) => b.setAttribute("aria-pressed", String(hours === periods[i])));
    const view = selected ? users.filter(u => u.name === selected) : users;
    const graph = hours === 24 && view.length
      ? dayChart(hourly(view), selected || (admin ? "Whole team" : view[0].name))
      : charts(view, hours);
    panel.replaceChildren(totals(view, !admin || !!selected), graph);
  }
  draw();
  return el("section", {}, el("div", { className: "heading" }, el("h1", {}, admin ? "Team usage" : "Your usage"), filters), panel);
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

function numInput(value, placeholder, whole) {
  const i = el("input", { type: "number", min: "0", step: whole ? "1" : "any", inputMode: whole ? "numeric" : "decimal", placeholder });
  if (value !== undefined && value !== null) i.value = value;
  return i;
}

// The four limits, in the order the dialogs show them.
const LIMITS = [
  { field: "limit_5h", label: "5-hour limit ($)", dollars: true },
  { field: "limit_7d", label: "7-day limit ($)", dollars: true },
  { field: "max_concurrent", label: "Max running requests" },
  { field: "rpm", label: "Requests per minute" },
];
const limitText = (v, dollars) => v > 0 ? (dollars ? usdLimit(v) : String(v)) : "no limit";
const valueOf = input => String(input.value ?? "").trim();

// A labelled box with an optional hint under it and room for an error.
let fieldIDs = 0;
function boxField(label, input, hint) {
  const id = "f" + ++fieldIDs, error = el("span", { className: "error", id: id + "-error" });
  const kids = [el("span", {}, label), input];
  if (hint) kids.push(el("span", { className: "help", id: id + "-help" }, hint));
  kids.push(error);
  input.setAttribute("aria-describedby", (hint ? id + "-help " : "") + id + "-error");
  return { input, error, node: el("label", {}, ...kids) };
}
const limitFields = (value, placeholder, hint) => LIMITS.map(l =>
  ({ ...l, ...boxField(l.label, numInput(value(l.field), placeholder, !l.dollars), hint(l)) }));
const values = fields => fields.map(f => valueOf(f.input)).join("|");

// Marks each wrong box and focuses the first one. Empty is always allowed.
function checkFields(fields) {
  let first = null;
  for (const f of fields) {
    const v = valueOf(f.input), n = Number(v), whole = !f.dollars;
    const err = f.input.validity?.badInput ? "Enter a number."
      : v !== "" && (!Number.isFinite(n) || n < 0 || (whole && !Number.isInteger(n)))
        ? (whole ? "Enter a whole number, 0 or more." : "Enter an amount, 0 or more.") : "";
    f.error.textContent = err;
    f.input.setAttribute("aria-invalid", err ? "true" : "false");
    if (err && !first) first = f.input;
  }
  if (first) first.focus();
  return !first;
}

// Shows a form in the dialog. check() marks wrong fields, dirty() says whether
// anything changed, and save() returns true once saved, which closes the
// dialog. A failed save keeps the dialog open with what was typed. Cancel,
// Escape and the close button never save.
function openDialog({ from, title, intro, body, submit, check, dirty, save, focus }) {
  opener = from;
  changed = dirty;
  saving = false;
  alertBox = el("p", { className: "alert", role: "alert" });
  const x = el("button", { type: "button", className: "x", ariaLabel: "Close", title: "Close", textContent: "×", onclick: () => editor.close() });
  const cancel = el("button", { type: "button", textContent: "Cancel", onclick: () => editor.close() });
  const ok = el("button", { className: "primary", textContent: submit });
  const fields = el("fieldset", {}, ...body);
  const form = el("form", { className: "dlg", noValidate: true },
    el("header", {}, el("h2", { id: "editor-title" }, title), x),
    ...(intro ? [el("p", { className: "hint" }, intro)] : []), fields, alertBox, el("footer", {}, cancel, ok));
  form.onsubmit = async e => {
    e.preventDefault();
    if (saving) return;
    alertBox.textContent = "";
    if (!check()) return;
    if (!dirty()) return editor.close();
    saving = true;
    const lock = on => { fields.disabled = x.disabled = cancel.disabled = ok.disabled = on; ok.textContent = on ? "Saving..." : submit; };
    lock(true);
    let saved = false;
    try { saved = await save(); } finally { saving = false; lock(false); }
    if (saved && editor.open) editor.close();
    else if (editor.open) ok.focus();
  };
  editor.replaceChildren(form);
  if (!editor.open) editor.showModal();
  focus.focus();
  focus.select?.();
  return form;
}

// One person's own limits and whether their key works. An empty box follows the
// team default, so later changes to the defaults reach them. 0 means no limit.
function editPerson(name, at, from) {
  const conf = cfg && cfg.users.find(x => x.name === name);
  if (!conf) return msg(name + " is not in the config.", "err");
  const fields = limitFields(f => conf[f], "Team default", l => "Team default: " + limitText(cfg[l.field], l.dollars));
  const enabled = el("input", { type: "checkbox", checked: !conf.disabled });
  const start = values(fields) + enabled.checked;
  const remove = el("button", { type: "button", className: "remove", textContent: "Remove person" });
  const access = el("div", { className: "access" }, el("label", { className: "check" }, enabled,
    el("span", {}, "Key enabled", el("span", { className: "help" }, "Turn off to block their requests and keep their settings."))), remove);
  const form = openDialog({
    from, title: "Edit " + name, submit: "Save",
    intro: "Leave a box empty to use the team default. 0 means no limit.",
    body: [el("div", { className: "fields" }, ...fields.map(f => f.node)), access],
    check: () => checkFields(fields),
    dirty: () => values(fields) + enabled.checked !== start,
    save: () => edit(name, c => {
      for (const f of fields) setNum(c, f.field, valueOf(f.input));
      if (enabled.checked) delete c.disabled; else c.disabled = true;
    }),
    focus: (fields.find(f => f.field === at) || fields[0]).input,
  });
  remove.onclick = () => confirmRemove(name, form, remove);
}

// Removing asks inside the dialog. Back returns to the edits, still unsaved.
function confirmRemove(name, form, remove) {
  const draft = [...form.children], draftAlert = alertBox;
  alertBox = el("p", { className: "alert", role: "alert" });
  const back = el("button", { type: "button", textContent: "Back" });
  const yes = el("button", { type: "button", className: "danger", textContent: "Remove " + name });
  back.onclick = () => { form.replaceChildren(...draft); alertBox = draftAlert; remove.focus(); };
  yes.onclick = async () => {
    if (saving) return;
    saving = true;
    const lock = on => { back.disabled = yes.disabled = on; yes.textContent = on ? "Removing..." : "Remove " + name; };
    lock(true);
    let removed = false;
    try { removed = await removeUser(name); } finally { saving = false; lock(false); }
    if (removed && editor.open) { opener = "add"; editor.close(); }
  };
  form.replaceChildren(el("header", {}, el("h2", { id: "editor-title" }, "Remove " + name + "?")),
    el("p", {}, name + "'s key stops working. Adding them again makes a new key."), alertBox, el("footer", {}, back, yes));
  back.focus();
}

// The team defaults apply to everyone without their own limit.
function editDefaults() {
  const fields = limitFields(f => cfg[f], "No limit", () => "");
  const start = values(fields);
  openDialog({
    from: "defaults", title: "Team defaults", submit: "Save defaults",
    intro: "People without their own limit get these. Empty or 0 means no limit.",
    body: [el("div", { className: "fields" }, ...fields.map(f => f.node))],
    check: () => checkFields(fields),
    dirty: () => values(fields) !== start,
    save: () => saveDefaults(...fields.map(f => valueOf(f.input))),
    focus: fields[0].input,
  });
}

function addPerson() {
  const name = boxField("Name", el("input", { type: "text", placeholder: "for example alice", autocapitalize: "off", autocomplete: "off", spellcheck: false }),
    "Letters, numbers, dot, dash, underscore or @.");
  openDialog({
    from: "add", title: "Add a person", submit: "Add person",
    intro: "This makes an API key for them and shows the setup commands to send.",
    body: [name.node],
    check: () => {
      const err = valueOf(name.input) ? "" : "Enter a name.";
      name.error.textContent = err;
      name.input.setAttribute("aria-invalid", err ? "true" : "false");
      if (err) name.input.focus();
      return !err;
    },
    dirty: () => valueOf(name.input) !== "",
    save: async () => {
      const added = await addUser(valueOf(name.input));
      if (added) opener = "newkey";
      return added;
    },
    focus: name.input,
  });
}

function personRow(u, bins, max) {
  const identity = el("div", { className: "identity" }, el("h3", {}, u.name), userStatus(u));
  if (u.models?.length) identity.append(el("div", { className: "models" }, "Models: " + u.models.join(", ")));
  function meter(label, spend, field, short, requests) {
    const limit = u[field];
    return el("div", { className: "meter" }, el("span", { className: "mobile" }, label),
      el("b", {}, usd(spend)), el("span", {}, limit ? " " : " · "), limitButton(u, field, short), progress(spend, limit),
      el("span", { className: "mobile" }, count(requests) + (requests === 1 ? " request" : " requests")));
  }
  const calls = el("div", { className: "metric calls" },
    count(u.requests_5h), el("span", {}, " / "), count(u.requests_7d));
  const live = el("div", { className: "metric" }, el("span", { className: "mobile" }, "Running "), running(u));
  if (u.rpm) live.append(el("div", { className: "models" }, "Max " + u.rpm + "/min"));
  const edit = el("button", { type: "button", className: "edit", textContent: "Edit", ariaLabel: "Edit " + u.name, ariaHasPopup: "dialog",
    onclick: () => editPerson(u.name, "limit_5h", u.name + "|edit") });
  openers.set(u.name + "|edit", edit);
  return el("article", { className: "person" },
    el("div", { className: "columns" }, identity, dayChart(bins, u.name, max), pace(u),
      meter("Last 5 hours", u.spend_5h, "limit_5h", "5h", u.requests_5h),
      meter("Last 7 days", u.spend_7d, "limit_7d", "7d", u.requests_7d), calls, live), edit);
}

// The limit in a person's row opens the dialog with that limit's box focused.
function limitButton(u, field, short) {
  const now = u[field] ? usdLimit(u[field]) : "no limit";
  const b = el("button", { type: "button", className: "limit", textContent: u[field] ? "of " + now : now, ariaHasPopup: "dialog",
    title: "Change " + u.name + "'s limits", ariaLabel: "Change " + u.name + "'s " + short + " limit, now " + now,
    onclick: () => editPerson(u.name, field, u.name + "|" + field) });
  openers.set(u.name + "|" + field, b);
  return b;
}

function render(users, prices) {
  const out = $("#out");
  openers = new Map();
  out.replaceChildren(overview(users));
  if (!admin) return;
  peopleList(users);
  out.append(...priceSection(prices));
}

function peopleList(users) {
  const out = $("#out");
  const flags = el("div", { className: "flags" });
  const at = users.filter(u => !u.disabled && u.blocked_until).length;
  const near = users.filter(u => stateOf(u).cls === "warn").length;
  if (at) flags.append(el("span", { className: "status bad" }, at + " at limit"));
  if (near) flags.append(el("span", { className: "status warn" }, near + " near limit"));
  const defaults = el("button", { type: "button", textContent: "Defaults", ariaHasPopup: "dialog", onclick: editDefaults });
  const add = el("button", { type: "button", className: "primary", textContent: "+ Add person", ariaHasPopup: "dialog", onclick: addPerson });
  openers.set("defaults", defaults);
  openers.set("add", add);
  out.append(el("div", { className: "heading" }, el("h2", {}, "People", el("span", { className: "count" }, count(users.length))), flags,
    el("div", { className: "btns" }, defaults, add)), el("div", { id: "newkey" }));
  if (!users.length) return out.append(el("div", { className: "empty" }, "Add a person to create their first key."));
  const days = users.map(u => hourly([u]));
  const max = Math.max(...days.map(bins => bins.at(-1).total)) || 1;
  const scale = el("div", { className: "line" }, "Last 24 hours", el("span", {}, "$0 to " + dollars(max)));
  const labels = el("div", { className: "columns labels" }, "Person", scale, ...["Current pace", "Last 5 hours", "Last 7 days"].map(
    label => el("span", { className: "metric" }, label)),
    el("span", { className: "metric calls" }, "Requests 5h / 7d"), el("span", { className: "metric" }, "Running"));
  out.append(el("div", { className: "people" }, labels, ...users.map((u, i) => personRow(u, days[i], max))));
}

const perMillion = v => "$" + (Number.isInteger(v) ? String(v)
  : Math.abs(v * 100 - Math.round(v * 100)) < 1e-9 ? v.toFixed(2) : String(+v.toPrecision(3)));
const priceSource = { config: "Your config", app: "EasyCLIProxyAPI", "models.dev": "models.dev", "built-in": "Fair Share's table", fallback: "No price found" };
function whenSynced(iso) {
  const d = new Date(iso), today = new Date();
  return (d.toDateString() === today.toDateString() ? "today" : d.toLocaleDateString("en-GB", { day: "numeric", month: "short" })) + " at " + hhmm(d);
}

// Where each model's price comes from, for models used in the last 7 days.
function priceSection(p) {
  if (!p || !Array.isArray(p.models)) return [];
  const dev = p.models_dev || {}, app = p.app || {};
  const box = el("div", { className: "card prices" });
  const notes = [];
  notes.push(!dev.enabled ? "Downloading prices from models.dev is off."
    : dev.synced_at ? "Prices from models.dev, downloaded " + whenSynced(dev.synced_at) + "."
    : "Prices from models.dev have not been downloaded yet.");
  if (app.enabled) notes.push(!app.found ? "EasyCLIProxyAPI's price table was not found on this computer."
    : app.models ? "EasyCLIProxyAPI's price table sets " + count(app.models) + (app.models === 1 ? " model." : " models.")
    : "EasyCLIProxyAPI's price table is empty.");
  box.append(el("p", { className: "hint" }, notes.join(" ")));
  if (dev.error) box.append(el("p", { className: "hint warn" }, "The last models.dev download failed: " + dev.error));
  if (app.error) box.append(el("p", { className: "hint warn" }, app.error));
  const missing = p.models.filter(m => m.source === "fallback").map(m => m.model);
  if (missing.length) box.append(el("p", { className: "hint warn" }, (missing.length === 1 ? "1 model has" : missing.length + " models have") +
    " no price and costs $1 input and $5 output per million tokens until models.dev lists it: " + missing.join(", ")));
  if (!p.models.length) box.append(el("p", { className: "hint" }, "No requests in the last 7 days."));
  for (const m of p.models) {
    box.append(el("div", { className: "price" }, el("b", {}, m.model),
      el("span", { className: m.source === "fallback" ? "warn" : "" }, priceSource[m.source] || m.source),
      el("span", {}, perMillion(m.input) + " in, " + perMillion(m.output) + " out, " +
        perMillion(m.cache_read) + " cache read, " + perMillion(m.cache_write) + " cache write")));
  }
  // Closed by default. Problems stay visible in the summary line.
  const problems = [];
  if (missing.length) problems.push(missing.length + " without a price");
  if (dev.error) problems.push("download failed");
  if (app.error) problems.push("app table unreadable");
  const n = p.models.length;
  const summary = el("summary", {}, el("h2", {}, "Model prices"),
    el("span", { className: "count" }, count(n) + (n === 1 ? " model" : " models") + ", per million tokens"));
  if (problems.length) summary.append(el("span", { className: "warn" }, problems.join(", ")));
  const section = el("details", { className: "pricebox", open: pricesOpen }, summary, box);
  section.ontoggle = () => {
    pricesOpen = section.open;
    try { localStorage.setItem(PRICES_OPEN, pricesOpen ? "1" : "0"); } catch (e) {}
  };
  return [section];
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

async function put(next) {
  if (busy) { msg("The page is still loading or saving. Try again in a moment.", "err"); return false; }
  busy = true;
  try {
    const r = await api(CFG, { method: "PUT", headers: { "Content-Type": "application/json", ...(etag ? { "If-Match": etag } : {}) }, body: JSON.stringify(next) });
    if (r.status === 412 || r.status === 409) { await load(); msg("The config changed somewhere else. Try again with the latest settings.", "err"); return false; }
    if (!r.ok) { msg("Save failed: HTTP " + r.status + " " + (await r.text()).slice(0, 300), "err"); return false; }
    // Give the core's config file watcher time to reload the plugin.
    await new Promise(resolve => setTimeout(resolve, 1500));
    return !!(key && await refresh());
  } catch (e) {
    msg("Could not confirm the save. Refresh and check your changes.", "err");
    return false;
  } finally { busy = false; }
}

async function edit(name, change, done = "Saved " + name + ".") {
  const next = structuredClone(cfg);
  const u = next.users.find(x => x.name === name);
  if (!u) { msg(name + " is not in the config.", "err"); return false; }
  change(u);
  const saved = await put(next);
  if (saved) msg(done, "ok");
  return saved;
}

async function removeUser(name) {
  const next = structuredClone(cfg);
  next.users = next.users.filter(x => x.name !== name);
  const removed = await put(next);
  if (removed) msg(name + " removed.", "ok");
  return removed;
}

async function saveDefaults(l5, l7, mc, rpm) {
  const err = invalid(l5, l7, mc, rpm);
  if (err) { msg(err, "err"); return false; }
  const next = structuredClone(cfg);
  setNum(next, "limit_5h", l5); setNum(next, "limit_7d", l7); setNum(next, "max_concurrent", mc); setNum(next, "rpm", rpm);
  const saved = await put(next);
  if (saved) msg("Defaults saved.", "ok");
  return saved;
}

async function addUser(name) {
  if (!/^[A-Za-z0-9._@-]+$/.test(name)) { msg("Use letters, numbers, dot, dash, underscore or @ in the name.", "err"); return false; }
  if (cfg.users.some(x => x.name.toLowerCase() === name.toLowerCase())) { msg(name + " already exists.", "err"); return false; }
  const bytes = crypto.getRandomValues(new Uint8Array(24));
  const newKey = "sk-team-" + Array.from(bytes, b => b.toString(16).padStart(2, "0")).join("");
  const next = structuredClone(cfg);
  next.users.push({ name, key: newKey });
  if (!(await put(next))) return false;
  // The add dialog closes onto this card, so it can take focus.
  const card = el("div", { className: "card newkey", tabIndex: -1 },
    el("p", {}, "Added " + name + ". Send them this. The key is shown only here."),
    setupBlock(publicBase(cfg.public_url), newKey, cfg.agy_model, cfg.agy_models));
  $("#newkey").replaceChildren(card);
  openers.set("newkey", card);
  msg("");
  return true;
}

// The address teammates reach the proxy at: public_url, or else this page's
// own address. Inside the app the page runs on 127.0.0.1, which teammates
// cannot reach, so the app's owner sets public_url.
function publicBase(u) {
  return typeof u === "string" && /^https?:\/\/[A-Za-z0-9:\/._-]+$/.test(u.trim())
    ? u.trim().replace(/\/+$/, "") : location.origin;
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

// The one-line installers run setup.sh and setup.ps1 from this plugin's GitHub
// repository, at the tag of the running version. The plugin doesn't serve them:
// its resource routes are public, and the plugin store allows only static
// pages there. The line passes the proxy address, the key and the agy models.
// They configure whichever of Claude Code, Codex and agy the person has installed.
// The Windows line starts Windows PowerShell itself, so it works when pasted into
// PowerShell, Command Prompt or Git Bash. It has no $, " or % inside the quotes,
// and the values in single quotes have no quotes of their own.
// 3072 turns on TLS 1.2, which Windows PowerShell 5.1 may leave off for https.
const SCRIPTS = "{{scripts}}";
function setupBlock(base, k, agyModel, agyModels) {
  const label = typeof agyModel === "string" && /^[A-Za-z0-9 ._()-]+$/.test(agyModel) ? agyModel : "";
  const pool = (Array.isArray(agyModels) ? agyModels : []).filter(m => typeof m === "string" && /^[A-Za-z0-9._:-]+$/.test(m)).join(" ");
  const shVars = "FAIRSHARE_URL=" + base + " FAIRSHARE_KEY=" + k +
    (label ? " FAIRSHARE_AGY_MODEL='" + label + "'" : "") + (pool ? " FAIRSHARE_AGY_MODELS='" + pool + "'" : "");
  const script = SCRIPTS + "setup.sh";
  const oneLine = "curl -fsSL " + script + " | " + shVars + " sh";
  const ps = arg => "powershell -NoProfile -Command \"[Net.ServicePointManager]::SecurityProtocol = " +
    "[Net.ServicePointManager]::SecurityProtocol -bor 3072; & ([scriptblock]::Create((irm " +
    SCRIPTS + "setup.ps1))) " + arg + "\"";
  const psLine = ps("-Url " + base + " -Key " + k +
    (label ? " -AgyModel '" + label + "'" : "") + (pool ? " -AgyModels '" + pool + "'" : ""));
  const text = [
    "Key: " + k, "",
    "One-step setup. It configures Claude Code, Codex and agy, whichever are installed.",
    "Mac or Linux, in a terminal:",
    "  " + oneLine,
    "  Without curl: wget -qO- " + script + " | " + shVars + " sh",
    "  Undo: curl -fsSL " + script + " | sh -s -- --undo",
    "Windows, in PowerShell or Command Prompt:",
    "  " + psLine,
    "  Undo: " + ps("-Undo"), "",
    "Or by hand. On Windows, run setx NAME value where these say export NAME=value.",
    "Claude Code:", "  export ANTHROPIC_BASE_URL=" + base, "  export ANTHROPIC_AUTH_TOKEN=" + k, "",
    "Codex and other OpenAI-compatible tools:", "  base URL: " + base + "/v1", "  API key:  " + k, "",
    "Antigravity CLI (agy):", "  export GOOGLE_GEMINI_BASE_URL=" + base, "  export GEMINI_API_KEY=" + k,
    "  in ~/.gemini/antigravity-cli/settings.json set \"modelProvider\": \"gemini\"" +
      (label ? " and \"model\": \"" + label + "\"" : ", then pick a model with /model"), "",
    "Usage page: " + base + "/v0/resource/plugins/fairshare/usage",
  ].join("\n");
  return el("div", { className: "setup" },
    codeBox("Mac or Linux, in a terminal", oneLine, "Copy Mac or Linux command"),
    codeBox("Windows, in PowerShell or Command Prompt", psLine, "Copy Windows command"),
    el("p", { className: "hint" }, "Each one sets up Claude Code, Codex and agy, whichever are installed. Open a new terminal afterwards."),
    el("details", { className: "more" }, el("summary", {}, "Key, undo and manual setup"),
      el("div", { className: "btns" }, copyButton("Copy all", text, "Copy all")), el("pre", {}, text)));
}

// Reloads without losing a new person's key that is on screen. It moves the
// old box over, not a copy, so its copy buttons keep working.
async function refresh() {
  const keep = $("#newkey");
  const loaded = await load();
  if (keep && $("#newkey")) $("#newkey").replaceWith(keep);
  return loaded;
}
</script>
</body>
</html>
`
