import fs from "node:fs";
const src = fs.readFileSync(process.argv[2], "utf8");
// The plugin fills in {{scripts}} when it serves the page.
const SCRIPTS = "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/v9.9.9/";
const js = src.slice(src.indexOf("<script>") + 8, src.indexOf("</script>")).replace("{{scripts}}", SCRIPTS);

// The element that last took focus.
let focused = null;
class Node_ {
  constructor(tag) { this.tagName = tag; this.children = []; this.style = {}; this.hidden = false; this.textContent = ""; this.listeners = {}; this.parent = null; }
  setAttribute(name, value) { this[name] = String(value); }
  scrollIntoView() {}
  focus() { focused = this; }
  select() {}
  showModal() { this.open = true; }
  close() { if (!this.open) return; this.open = false; this.listeners.close?.({}); }
  getBoundingClientRect() { return { left: 10, width: 240 }; }
  append(...ks) { for (const k of ks) { const n = typeof k === "string" ? Object.assign(new Node_("#text"), { textContent: k }) : k; n.parent = this; this.children.push(n); } }
  prepend(...ks) { const old = this.children; this.children = []; this.append(...ks); this.children.push(...old); }
  replaceChildren(...ks) { this.children = []; this.append(...ks); }
  addEventListener(t, f) { this.listeners[t] = f; }
  cloneNode() { const c = new Node_(this.tagName); Object.assign(c, this, { children: [...this.children] }); return c; }
  replaceWith(n) { const p = this.parent; if (!p) return; const i = p.children.indexOf(this); p.children[i] = n; n.parent = p; }
  get text() { return (this.textContent || "") + this.children.map(c => c.text).join(""); }
  find(pred) { if (pred(this)) return this; for (const c of this.children) { const r = c.find?.(pred); if (r) return r; } return null; }
}
function makeEnv({ stored, usageStatus = 200, putStatus = 200, publicURL = "", weakEtag = false, conflict = false, users, me, accepted = true, prices, prefs = {}, framed = false }) {
  const ids = {};
  for (const id of ["signin", "key", "admin", "msg", "out", "editor", "who", "bar", "updated", "refresh", "signout"]) ids[id] = Object.assign(new Node_(id), { id });
  const calls = [];
  const cfg = { enabled: true, limit_5h: 40, limit_7d: 400, users: [{ name: "alice", key: "k".repeat(30) }], ...(publicURL ? { public_url: publicURL, agy_model: "Gemini 4 Hydrogen (High)", agy_models: ["claude-opus-5-5", "gpt-6.1-sol"] } : {}) };
  const store = { ...(stored === undefined ? {} : { "cli-proxy-auth": stored }), ...prefs };
  const handlers = {}, copied = [];
  const media = { matches: false, addEventListener: (event, fn) => { handlers[event] = fn; } };
  const history = { as_of_ms: 1700000250000, costs_15m: [...Array(96).fill(0), 1], series_end_ms: 1700000400000, bucket_seconds: 600,
    series: Array.from({ length: 31 }, (_, i) => ({ cost: i === 30 ? 1 : 0, requests: i === 30 ? 1 : 0 })) };
  const env = {
    window: Object.assign({ addEventListener: (event, fn) => { handlers[event] = fn; } }, framed ? { top: {} } : {}),
    matchMedia: () => media,
    document: {
      documentElement: new Node_("html"),
      querySelector: s => { const id = s.slice(1); if (ids[id]) return ids[id]; return ids.out.find(n => n.id === id); },
      createElement: tag => new Node_(tag),
      createElementNS: (ns, tag) => new Node_(tag),
    },
    localStorage: { getItem: k => (k in store ? store[k] : null), setItem: (k, v) => { store[k] = String(v); } },
    location: { origin: "http://127.0.0.1:8317", host: "127.0.0.1:8317", pathname: "/v0/resource/plugins/fairshare/usage", href: "http://127.0.0.1:8317/v0/resource/plugins/fairshare/usage" },
    fetch: async (path, opts = {}) => {
      calls.push({ path, method: opts.method || "GET", ifMatch: opts.headers?.["If-Match"], auth: opts.headers?.Authorization, usage: opts.headers?.["X-Fairshare-Usage"] });
      const resp = (status, body, headers = {}) => ({ ok: status < 300, status, json: async () => body, text: async () => JSON.stringify(body), headers: { get: h => headers[h] || null } });
      // The plugin answers a Fair Share key's model-list request with that
      // person's usage. Other keys the core accepts get the plain model list.
      if (path === "/v1/models") {
        const a = opts.headers?.Authorization;
        if (a === "Bearer sk-team-abc") return resp(200, me || { ...history, name: "zoe", spend_5h: 1, limit_5h: 40, spend_7d: 0, limit_7d: 400, requests_7d: 0, running: 0, setup: {} }, { "X-Fairshare-Usage": "1" });
        if (a === "Bearer sk-core-key") return resp(200, { object: "list", data: [] });
        return resp(401, {});
      }
      if (path === "/v0/management/fairshare/usage") return usageStatus === 200 ? resp(200, { users: users || cfg.users.map(u => ({ ...history, name: u.name, disabled: u.disabled, spend_5h: 1, limit_5h: 40, spend_7d: 2, limit_7d: 400, requests_7d: 3, running: 0 })), ...(prices ? { prices } : {}) }) : resp(usageStatus, { error: "bad" });
      if (path.startsWith("/v8/management/config") && (opts.method || "GET") === "GET") return resp(200, cfg, { ETag: weakEtag ? 'W/"e1"' : '"e1"' });
      if (opts.method === "PUT") {
        // The core compares If-Match strongly: W/"e1" does not match "e1".
        const im = opts.headers?.["If-Match"];
        if (conflict || (im && im !== '"e1"')) return resp(412, { error: "precondition failed" });
        if (putStatus !== 200) return resp(putStatus, { error: "write failed" });
        Object.assign(cfg, JSON.parse(opts.body)); return resp(200, {});
      }
      return resp(404, {});
    },
    navigator: { clipboard: { writeText: async value => copied.push(value) }, userAgent: "TestAgent/1.0" },
    crypto: { getRandomValues: a => a.fill(171) },
    structuredClone, setTimeout: (f) => f(), setInterval: (fn, ms) => { handlers.tick = fn; handlers.delay = ms; }, confirm: () => accepted, console,
  };
  return { env, ids, calls, handlers, cfg, store, media, copied };
}
async function run(name, opts, check) {
  focused = null;
  const ctx = makeEnv(opts), { env } = ctx;
  const fn = new Function(...Object.keys(env), js + "\n;return { addUser, refresh, invalid, stateOf, level, saveDefaults };");
  const api = fn(...Object.values(env));
  await new Promise(r => setImmediate(r)); await new Promise(r => setImmediate(r));
  try { await check({ ...ctx, api }); console.log("PASS", name); }
  catch (e) { console.log("FAIL", name, "-", e.message); process.exitCode = 1; }
}
const assert = (c, m) => { if (!c) throw new Error(m); };
const MK = JSON.stringify({ state: { managementKey: "mgmt-key-123" }, version: 0 });

const flush = () => new Promise(r => setImmediate(r));
const button = (ids, label) => ids.out.find(n => n.tagName === "button" && n.text === label);
// The dialog: what is in it while open, a box by its label, and the ways to close it.
const inDlg = (ids, pred) => ids.editor.open ? ids.editor.find(pred) : null;
const dlgButton = (ids, label) => inDlg(ids, n => n.tagName === "button" && n.text === label);
const dlgLabel = (ids, label) => inDlg(ids, n => n.tagName === "label" && n.children[0]?.text === label);
const dlgBox = (ids, label) => dlgLabel(ids, label)?.children[1];
const dlgError = (ids, label) => dlgLabel(ids, label)?.children.find(c => c.className === "error").textContent;
const alertText = ids => inDlg(ids, n => n.className === "alert")?.textContent;
const submit = ids => ids.editor.find(n => n.tagName === "form").onsubmit({ preventDefault() {} });
// A browser fires cancel on Escape and closes the dialog unless a handler stops it.
const escape = ids => { let stop = false; ids.editor.listeners.cancel({ preventDefault() { stop = true; } }); if (!stop) ids.editor.close(); };
const puts = calls => calls.filter(c => c.method === "PUT").length;

await run("app key signs in as admin", { stored: MK, publicURL: "https://host.example.ts.net/" }, async ({ ids, calls, api }) => {
  assert(calls[0]?.path === "/v0/management/fairshare/usage" && calls[0].auth === "Bearer mgmt-key-123", "first call " + JSON.stringify(calls[0]));
  assert(ids.signin.hidden === true, "sign-in form should be hidden");
  assert(ids.out.text.includes("Last 7 days") && button(ids, "Edit")?.ariaLabel === "Edit alice", "admin columns missing");
  await api.addUser("carol");
  const t = ids.out.text;
  assert(t.includes("ANTHROPIC_BASE_URL=https://host.example.ts.net\n"), "base url not public_url: " + t.slice(t.indexOf("Claude"), t.indexOf("Claude") + 120));
  assert(t.includes("Usage page: https://host.example.ts.net/v0/resource/plugins/fairshare/usage"), "usage link wrong");
  const vars = "FAIRSHARE_URL=https://host.example.ts.net FAIRSHARE_KEY=sk-team-" + "ab".repeat(24) +
    " FAIRSHARE_AGY_MODEL='Gemini 4 Hydrogen (High)' FAIRSHARE_AGY_MODELS='claude-opus-5-5 gpt-6.1-sol' sh";
  assert(t.includes("curl -fsSL " + SCRIPTS + "setup.sh | " + vars + "\n"), "one-line setup missing: " + t.slice(t.indexOf("curl"), t.indexOf("curl") + 260));
  assert(t.includes("export GOOGLE_GEMINI_BASE_URL=https://host.example.ts.net\n") && t.includes('"model": "Gemini 4 Hydrogen (High)"'), "agy lines missing");
  const ps = 'powershell -NoProfile -Command "[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072; & ([scriptblock]::Create((irm ' + SCRIPTS + 'setup.ps1))) ';
  const psLine = t.split("\n").find(l => l.startsWith("  " + ps + "-Url "));
  assert(psLine === "  " + ps + "-Url https://host.example.ts.net -Key sk-team-" + "ab".repeat(24) +
    " -AgyModel 'Gemini 4 Hydrogen (High)' -AgyModels 'claude-opus-5-5 gpt-6.1-sol'\"", "Windows setup line wrong: " + psLine);
  // Command Prompt and PowerShell would change these inside the quotes.
  assert(!/[$%`]/.test(psLine) && psLine.split('"').length === 3, "Windows line has characters a shell would change: " + psLine);
  assert(t.includes("  Undo: " + ps + '-Undo"\n'), "Windows undo line missing");
  assert(t.includes("wget -qO- " + SCRIPTS + "setup.sh | " + vars + "\n"), "wget line missing");
  assert(t.includes("  Undo: curl -fsSL " + SCRIPTS + "setup.sh | sh -s -- --undo\n"), "Mac undo line missing");
  assert(!t.includes("/v0/resource/plugins/fairshare/setup"), "a setup line still points at the plugin");
  for (const label of ["Copy Mac or Linux command", "Copy Windows command", "Copy all"]) {
    assert(ids.out.find(n => n.tagName === "button" && n.ariaLabel === label), "button missing: " + label);
  }
  assert(ids.bar.hidden === false && ids.who.textContent === "Admin" && ids.signin.hidden === true, "toolbar not shown after sign-in");
  assert(calls.some(c => c.method === "PUT"), "no PUT");
});
await run("no public_url falls back to page origin", { stored: MK }, async ({ ids, api }) => {
  await api.addUser("dave");
  const t = ids.out.text;
  assert(t.includes("ANTHROPIC_BASE_URL=http://127.0.0.1:8317\n"), "fallback origin missing");
  assert(t.includes("setup.sh | FAIRSHARE_URL=http://127.0.0.1:8317 FAIRSHARE_KEY=sk-team-" + "ab".repeat(24) + " sh\n"), "setup line without agy models wrong");
});
await run("wrong app key shows the form again after one try", { stored: MK, usageStatus: 401 }, async ({ ids, calls }) => {
  assert(calls.length === 1, "expected exactly one request, got " + calls.length);
  assert(ids.signin.hidden === false, "form should be visible");
  assert(ids.msg.className === "err", "error message missing");
});
await run("no stored key does nothing", {}, async ({ ids, calls }) => {
  assert(calls.length === 0 && ids.signin.hidden === false, "should wait for manual sign-in");
});
await run("unreadable stored value is ignored", { stored: "enc::v1::abcdef" }, async ({ calls }) => {
  assert(calls.length === 0, "should not call with an unreadable value");
});
await run("teammate sign-in still works", {}, async ({ ids, calls }) => {
  ids.key.value = "sk-team-abc"; ids.admin.checked = false;
  ids.signin.listeners.submit({ preventDefault() {} });
  await new Promise(r => setImmediate(r));
  assert(calls[0]?.path === "/v1/models" && calls[0].auth === "Bearer sk-team-abc" && calls[0].usage === "1", "teammate call " + JSON.stringify(calls[0]));
  await new Promise(r => setImmediate(r));
  const t = ids.out.text;
  assert(t.includes("Set up your coding agents") && t.includes(SCRIPTS + "setup.sh | FAIRSHARE_URL=http://127.0.0.1:8317 FAIRSHARE_KEY=sk-team-abc sh"), "teammate setup block missing: " + t.slice(0, 200));
  assert(t.includes('setup.ps1))) -Url http://127.0.0.1:8317 -Key sk-team-abc"\n'), "teammate Windows line missing");
  assert(t.includes("then pick a model with /model"), "teammate agy hint missing");
});
await run("teammate setup lines use the proxy's public_url and agy models", {
  me: { as_of_ms: 1700000250000, costs_15m: Array(97).fill(0), series_end_ms: 1700000400000, bucket_seconds: 600,
    series: Array.from({ length: 31 }, () => ({ cost: 0, requests: 0 })),
    name: "zoe", spend_5h: 0, limit_5h: 40, spend_7d: 0, limit_7d: 400, requests_7d: 0, running: 0,
    setup: { public_url: "https://host.example.ts.net", agy_model: "Gemini 4 Hydrogen (High)", agy_models: ["claude-opus-5-5"] } },
}, async ({ ids }) => {
  ids.key.value = "sk-team-abc"; ids.admin.checked = false;
  ids.signin.listeners.submit({ preventDefault() {} });
  await new Promise(r => setImmediate(r)); await new Promise(r => setImmediate(r));
  const t = ids.out.text;
  assert(t.includes("setup.sh | FAIRSHARE_URL=https://host.example.ts.net FAIRSHARE_KEY=sk-team-abc FAIRSHARE_AGY_MODEL='Gemini 4 Hydrogen (High)' FAIRSHARE_AGY_MODELS='claude-opus-5-5' sh"), "teammate line: " + t.slice(t.indexOf("curl"), t.indexOf("curl") + 240));
  assert(t.includes("-Url https://host.example.ts.net -Key sk-team-abc -AgyModel 'Gemini 4 Hydrogen (High)' -AgyModels 'claude-opus-5-5'\""), "teammate Windows line");
});
await run("a key the core accepts but Fair Share doesn't know is refused", {}, async ({ ids }) => {
  ids.key.value = "sk-core-key"; ids.admin.checked = false;
  ids.signin.listeners.submit({ preventDefault() {} });
  await new Promise(r => setImmediate(r)); await new Promise(r => setImmediate(r));
  assert(ids.signin.hidden === false && ids.msg.className === "err" && ids.msg.textContent.includes("not a Fair Share key"), "msg: " + ids.msg.textContent);
});
await run("an unknown key is refused", {}, async ({ ids }) => {
  ids.key.value = "sk-team-nope"; ids.admin.checked = false;
  ids.signin.listeners.submit({ preventDefault() {} });
  await new Promise(r => setImmediate(r)); await new Promise(r => setImmediate(r));
  assert(ids.signin.hidden === false && ids.msg.textContent === "That key was not accepted.", "msg: " + ids.msg.textContent);
});

// Same scheme as the Management Center's storage obfuscation (kl/Tl in management.html).
function panelStore(json, v1) {
  const seed = new TextEncoder().encode("cli-proxy-api-webui::secure-storage|127.0.0.1:8317" + (v1 ? "|TestAgent/1.0" : ""));
  const b = new TextEncoder().encode(json).map((x, i) => x ^ seed[i % seed.length]);
  return (v1 ? "enc::v1::" : "enc::v2::") + btoa(String.fromCharCode(...b));
}
await run("web panel enc::v2 key signs in", { stored: panelStore(JSON.stringify({ state: { apiBase: "x", managementKey: "panel-key", rememberPassword: true }, version: 0 }), false) }, async ({ calls }) => {
  assert(calls[0]?.auth === "Bearer panel-key", "call " + JSON.stringify(calls[0]));
});
await run("web panel enc::v1 key signs in", { stored: panelStore(JSON.stringify({ state: { managementKey: "old-key" } }), true) }, async ({ calls }) => {
  assert(calls[0]?.auth === "Bearer old-key", "call " + JSON.stringify(calls[0]));
});
await run("web panel without remembered key explains why and ticks Admin", { stored: panelStore(JSON.stringify({ state: { apiBase: "x", rememberPassword: false } }), false) }, async ({ ids, calls }) => {
  assert(calls.length === 0, "should not call");
  assert(ids.msg.textContent.includes("Remember password"), "hint missing: " + ids.msg.textContent);
  assert(ids.admin.checked === true && ids.key.placeholder === "Management key", "admin not preselected");
});
await run("no panel use shows no panel hint", {}, async ({ ids }) => {
  assert(!ids.msg.textContent && !ids.admin.checked, "unexpected hint or Admin tick for a teammate");
});

await run("a fractional max running is refused before saving", { stored: MK }, async ({ ids, calls, cfg }) => {
  button(ids, "Edit").onclick();
  const running = () => dlgBox(ids, "Max running requests");
  running().value = "1.5";
  await submit(ids);
  assert(!puts(calls) && ids.editor.open, "saved anyway");
  assert(dlgError(ids, "Max running requests") === "Enter a whole number, 0 or more." && running()["aria-invalid"] === "true", "field error: " + dlgError(ids, "Max running requests"));
  assert(focused === running() && !ids.msg.textContent, "focus not on the wrong box, or the error went behind the dialog");
  running().value = "2"; dlgBox(ids, "5-hour limit ($)").value = "25";
  await submit(ids);
  assert(puts(calls) === 1 && !ids.editor.open && cfg.users[0].max_concurrent === 2 && cfg.users[0].limit_5h === 25, "valid values not saved");
});
await run("weak ETag from Cloudflare still saves", { stored: MK, weakEtag: true }, async ({ ids, calls, api }) => {
  await api.addUser("erin");
  const put = calls.find(c => c.method === "PUT");
  assert(put?.ifMatch === '"e1"', "weak or missing If-Match");
  assert(ids.out.text.includes("Added erin"), "person not added: " + ids.msg.textContent);
});
await run("conflict message survives the reload", { stored: MK, conflict: true }, async ({ ids, api }) => {
  await api.addUser("frank");
  assert(ids.msg.className === "err" && ids.msg.textContent.includes("changed somewhere else"), "message: " + ids.msg.textContent);
});
await run("name with a space gets a message", { stored: MK }, async ({ ids, calls, api }) => {
  await api.addUser("John Doe");
  assert(ids.msg.className === "err" && ids.msg.textContent.includes("letters"), "message: " + ids.msg.textContent);
  assert(!calls.some(c => c.method === "PUT"), "should not save");
});

const byTag = (ids, tag) => ids.out.find(n => n.tagName === tag);
const seriesUser = (name, multiplier) => ({
  name, as_of_ms: 1700000250000, costs_15m: Array(97).fill(multiplier), series_end_ms: 1700000400000, bucket_seconds: 600,
  series: Array.from({ length: 31 }, (_, i) => ({ cost: i * multiplier / 10, requests: i * multiplier })),
  spend_5h: 43.5 * multiplier, requests_5h: 435 * multiplier, limit_5h: 100,
  spend_7d: 50 * multiplier, requests_7d: 500 * multiplier, limit_7d: 200
});
const team = [seriesUser("alice", 1), seriesUser("bob", 2)];
const slider = ids => ids.out.find(n => n.type === "range");

const day = node => node.find(n => n.className === "day");
const line = node => day(node).find(n => n.tagName === "polyline").points.split(" ");
const hours = node => day(node).find(n => n.type === "range");
const people = ids => ids.out.find(n => n.className === "people").children.slice(1);

const fast = { ...team[0], spend_5h: 30, limit_5h: 40, dollars_per_hour: 20, projected_5h_ms: 1700002050000 };
const localHit = new Date(fast.projected_5h_ms).toTimeString().slice(0, 5);
const pace = node => node.find(n => n.className === "pace");
const totals = ids => ids.out.find(n => n.className === "totals");

await run("admin shows current pace and local projection per person", { stored: MK, users: [
  fast, { ...team[1], dollars_per_hour: 6 }
] }, async ({ ids, api }) => {
  const [alice, bob] = people(ids);
  assert(!pace(totals(ids)) && ids.out.text.includes("Current pace"), "team heading");
  assert(pace(alice).text === "$20.00/hr5h limit around " + localHit, "local hit: " + pace(alice).text);
  assert(alice.find(n => n.className === "status ok") && bob.find(n => n.className === "status warn"), "forecast changed status");
  assert(pace(bob).text === "$6.00/hrStays under 5h limit", "safe pace");
  const picker = byTag(ids, "select");
  picker.value = "alice"; picker.onchange();
  button(ids, "5h").onclick();
  await api.refresh();
  assert(pace(totals(ids)).text === pace(alice).text, "selected pace lost on refresh");
});

await run("idle, unlimited, blocked and disabled people have no warning", { stored: MK, users: [
  { ...team[0], dollars_per_hour: 0 },
  { ...team[0], limit_5h: 0, dollars_per_hour: .002 },
  { ...team[0], blocked_until: new Date(1700002800000).toISOString(), dollars_per_hour: 0 },
  { ...team[0], disabled: true, dollars_per_hour: 0 }
] }, async ({ ids }) => {
  const [idle, unlimited, blocked, disabled] = people(ids);
  assert(pace(idle).text === "$0.00/hrIdle", "idle");
  assert(pace(unlimited).text === "<$0.01/hrNo 5h limit", "unlimited or sub-cent rate");
  assert(blocked.text.includes("At limit until") && pace(blocked).text === "$0.00/hrNo projection", "blocked");
  assert(disabled.text.includes("Disabled") && pace(disabled).text === "$0.00/hrNo projection", "disabled");
});

await run("teammate sees their own pace in every chart view", { me: fast }, async ({ ids, calls }) => {
  ids.key.value = "sk-team-abc"; ids.signin.listeners.submit({ preventDefault() {} }); await flush();
  for (const period of ["24h", "4h", "5h"]) {
    button(ids, period).onclick();
    assert(pace(totals(ids)).text === "$20.00/hr5h limit around " + localHit, "personal pace " + period);
  }
  assert(calls.length === 1 && calls[0].path === "/v1/models", "unexpected team request");
});

await run("daily totals share a dollar scale and stay visible when filtering", { stored: MK, users: team }, async ({ ids }) => {
  const [alice, bob] = people(ids);
  assert(button(ids, "24h")["aria-pressed"] === "true" && day(ids.out).text.includes("$291.00"), "default team total");
  assert(line(alice)[0] === "0,100" && line(alice).at(-1) === "100,50" && line(bob).at(-1) === "100,0", "independent scales");
  assert(day(alice).text.includes("$97.00") && day(bob).text.includes("$194.00"), "daily totals");
  const picker = byTag(ids, "select");
  picker.value = "bob"; picker.onchange();
  assert(day(ids.out).text.includes("$194.00") && people(ids).length === 2, "filter affected the people list");
});

await run("local hours support hover, tap, arrows and partial hours", { stored: MK, users: team }, async ({ ids }) => {
  const alice = people(ids)[0], s = hours(alice), tip = day(alice).find(n => n.tagName === "output");
  const now = new Date(team[0].as_of_ms), hour = now.getHours();
  const clock = h => String((h + 24) % 24).padStart(2, "0") + ":00";
  const current = Math.ceil(now.getMinutes() / 15);
  assert(s.max === 24 && s.ariaLabel.includes("alice") && tip.hidden, "initial state");
  const trace = s.parent;
  trace.onpointermove({ clientX: 250 });
  assert(!tip.hidden && tip.text === clock(hour) + " to now · $" + current + ".00", "latest: " + tip.text);
  trace.onpointerleave({ pointerType: "mouse" });
  assert(tip.hidden, "tooltip stayed open");
  trace.onpointerdown({ clientX: 130, preventDefault() {} });
  assert(tip.text === clock(hour - 12) + " to " + clock(hour - 11) + " · $4.00", "tap: " + tip.text);
  s.value = "23"; s.oninput();
  assert(s["aria-valuetext"] === clock(hour - 1) + " to " + clock(hour) + ", $4.00", "keyboard: " + s["aria-valuetext"]);
  s.value = "0"; s.oninput();
  assert(tip.text === now.toTimeString().slice(0, 5) + " to " + clock(hour + 1) + " · $" + (5 - current) + ".00", "oldest: " + tip.text);
  s.onblur();
  assert(tip.hidden, "blur");
  const labels = day(ids.out).find(n => n.className === "axis").children;
  assert(labels.length >= 5 && labels.slice(0, -1).every(n => n.text.endsWith(":00")), "axis missed whole hours");
});

const onHour = new Date(1700002800000);
onHour.setMinutes(0);
await run("a day ending on the hour has 24 intervals and no empty lead", { stored: MK,
  users: [{ ...team[0], as_of_ms: onHour.getTime(), costs_15m: [0, ...Array(96).fill(.001)] }] }, async ({ ids }) => {
  const s = slider(ids);
  assert(s.max === 23 && s["aria-valuetext"].endsWith("to now, <$0.01"), "boundary hour");
  assert(line(ids.out).length === 25 && day(ids.out).text.includes("$0.10"), "lost sub-cent spend");
});

await run("the autumn clock change keeps both hours", { stored: MK, users: [
  { ...team[0], as_of_ms: new Date(2024, 10, 3, 3).getTime(), costs_15m: [0, ...Array(96).fill(1)] }
] }, async ({ ids }) => {
  const s = slider(ids);
  assert(s.max === 23 && day(ids.out).text.includes("$96.00"), "lost an elapsed hour");
  s.value = "21"; s.oninput();
  const when = s["aria-valuetext"];
  assert(when.endsWith("$4.00"), "combined two hours");
  if (new Date(Date.UTC(2024, 10, 3, 5)).getTimezoneOffset() === 240 && new Date(Date.UTC(2024, 10, 3, 6)).getTimezoneOffset() === 300) {
    assert(when === "01:00 GMT-0400 to 01:00 GMT-0500, $4.00", "ambiguous repeated hour: " + when);
  }
});

await run("empty day draws a flat line", { stored: MK, users: [seriesUser("idle", 0)] }, async ({ ids }) => {
  for (const node of [ids.out, people(ids)[0]]) {
    assert(line(node).every(p => p.endsWith(",100")) && hours(node)["aria-valuetext"].endsWith("$0.00"), "invalid zero history");
  }
});

await run("admin chart sums the last four hours and inspects aligned intervals", { stored: MK, users: team }, async ({ ids }) => {
  button(ids, "4h").onclick();
  const s = slider(ids);
  assert(s.max === 24 && s.ariaLabel.includes("4 hours"), "expected 25 intervals, the newest still filling");
  assert(byTag(ids, "polyline").points.split(" ").length === 25, "spend series length");
  assert(ids.out.find(n => n.tagName === "rect").parent.children.length === 25, "request series length");
  assert(s["aria-valuetext"].endsWith("$9.00, 90 requests"), "latest team sum");
  assert(s["aria-valuetext"].includes(" to now, "), "newest interval should end now");
  const labels = ids.out.find(n => n.className === "axis").children.map(c => c.text);
  // Whole hours, or hourly back from now where the time zone is off the ten-minute grid.
  const onGrid = new Date(1700000400000).getTimezoneOffset() % 10 === 0;
  const minutes = new Set(labels.slice(0, -1).map(t => t.slice(3)));
  assert(labels.length >= 4 && labels.at(-1) === "Now" && labels.slice(0, -1).every(t => /^\d\d:\d\d$/.test(t)) &&
    minutes.size === 1 && (!onGrid || minutes.has("00")), "hour labels: " + labels.join(" "));
  s.value = "0"; s.oninput();
  assert(s["aria-valuetext"].endsWith("$1.80, 18 requests"), "first four-hour bucket");
  s.onpointerdown({ preventDefault() {}, clientX: 25 });
  assert(s["aria-valuetext"].endsWith("$2.10, 21 requests"), "tap readout");
  s.onpointermove({ clientX: 500 });
  assert(s.value === 24, "right edge not clamped");
  s.onblur();
  assert(byTag(ids, "output").textContent === "Per 10 min", "readout did not reset");
});

await run("five-hour view and person selection survive a refresh", { stored: MK, users: team }, async ({ ids, api }) => {
  button(ids, "5h").onclick();
  assert(slider(ids).max === 30 && button(ids, "5h")["aria-pressed"] === "true", "five-hour range");
  const picker = byTag(ids, "select");
  picker.value = "bob"; picker.onchange();
  assert(slider(ids)["aria-valuetext"].endsWith("$6.00, 60 requests"), "person totals");
  assert(ids.out.find(n => n.className === "totals").text.includes("$87.00"), "wrong five-hour spend");
  await api.refresh();
  assert(byTag(ids, "select").value === "bob" && slider(ids).max === 30, "lost filters");
  button(ids, "4h").onclick();
  assert(slider(ids).max === 24, "range did not reset");
});

await run("empty history has an explicit message and finite coordinates", { stored: MK, users: [seriesUser("idle", 0)] }, async ({ ids }) => {
  button(ids, "4h").onclick();
  assert(ids.out.text.includes("No requests in the last 4 hours"), "idle message missing");
  assert(!/NaN|Infinity/.test(byTag(ids, "polyline").points), "invalid chart");
});
await run("empty team still has admin controls", { stored: MK, users: [] }, async ({ ids }) => {
  assert(ids.out.text.includes("No usage history") && button(ids, "+ Add person"), "empty team");
});
await run("teammate chart uses only me, with no admin controls", {}, async ({ ids, calls }) => {
  ids.key.value = "sk-team-abc"; ids.signin.listeners.submit({ preventDefault() {} }); await flush();
  assert(slider(ids).ariaLabel.startsWith("zoe, hourly") && slider(ids)["aria-valuetext"].endsWith("to now, $1.00"), "personal day missing");
  button(ids, "4h").onclick();
  assert(slider(ids)["aria-valuetext"].endsWith("$1.00, 1 request"), "personal history missing");
  assert(!byTag(ids, "select") && !button(ids, "Defaults") && calls.length === 1, "unexpected admin access");
  ids.signout.listeners.click();
  assert(!ids.signin.hidden && !ids.out.text && ids.bar.hidden, "sign out");
});
await run("manual admin sign-in and copy commands after refresh", {}, async ({ ids, api, copied }) => {
  ids.key.value = "test-admin"; ids.admin.checked = true; ids.signin.listeners.submit({ preventDefault() {} }); await flush();
  assert(ids.who.textContent === "Admin", "manual sign-in failed");
  button(ids, "+ Add person").onclick();
  dlgBox(ids, "Name").value = "sam";
  await submit(ids); await api.refresh();
  for (const title of ["Copy Mac or Linux command", "Copy Windows command"]) await ids.out.find(n => n.ariaLabel === title).onclick();
  assert(copied[0].includes("FAIRSHARE_KEY=sk-team-") && copied[1].includes(" -Key sk-team-"), "copy after refresh");
});
await run("disable, enable and remove from the dialog", { stored: MK }, async ({ ids, cfg, calls }) => {
  const enabled = () => inDlg(ids, n => n.type === "checkbox");
  button(ids, "Edit").onclick();
  assert(enabled().checked === true, "key should start enabled");
  enabled().checked = false;
  await submit(ids);
  assert(cfg.users[0].disabled && ids.out.text.includes("Disabled") && !ids.editor.open, "disable failed");
  button(ids, "Edit").onclick();
  assert(enabled().checked === false, "dialog lost the disabled state");
  enabled().checked = true;
  await submit(ids);
  assert(!cfg.users[0].disabled, "enable failed");

  button(ids, "Edit").onclick();
  dlgBox(ids, "5-hour limit ($)").value = "55";
  const before = puts(calls);
  dlgButton(ids, "Remove person").onclick();
  assert(ids.editor.text.includes("Remove alice?") && focused === dlgButton(ids, "Back"), "no confirmation, or focus not on Back");
  dlgButton(ids, "Back").onclick();
  assert(dlgBox(ids, "5-hour limit ($)")?.value === "55" && focused === dlgButton(ids, "Remove person"), "Back lost the edits");
  dlgButton(ids, "Remove person").onclick();
  await dlgButton(ids, "Remove alice").onclick();
  assert(cfg.users.length === 0 && !ids.editor.open && ids.msg.textContent === "alice removed.", "remove failed");
  assert(puts(calls) === before + 1 && focused === button(ids, "+ Add person"), "remove saved the edits too, or focus was lost");
});
await run("Escape, Cancel, close and the backdrop never save", { stored: MK }, async ({ ids, calls }) => {
  const seven = () => ids.out.find(n => n.className === "limit" && n.ariaLabel.startsWith("Change alice's 7d limit"));
  seven().onclick(); dlgBox(ids, "7-day limit ($)").value = "999"; escape(ids);
  assert(!ids.editor.open && focused === seven(), "Escape should close and return focus");
  seven().onclick(); dlgBox(ids, "7-day limit ($)").value = "999"; dlgButton(ids, "Cancel").onclick();
  assert(!ids.editor.open, "Cancel should close");
  seven().onclick(); dlgBox(ids, "7-day limit ($)").value = "999"; inDlg(ids, n => n.ariaLabel === "Close").onclick();
  assert(!ids.editor.open, "the close button should close");
  seven().onclick(); dlgBox(ids, "7-day limit ($)").value = "999";
  ids.editor.listeners.click({ target: ids.editor });
  assert(ids.editor.open, "a backdrop click dropped typed changes");
  ids.editor.listeners.click({ target: dlgBox(ids, "7-day limit ($)") });
  assert(ids.editor.open, "a click inside closed the dialog");
  dlgBox(ids, "7-day limit ($)").value = "";
  ids.editor.listeners.click({ target: ids.editor });
  assert(!ids.editor.open && !ids.editor.children.length, "a backdrop click should close an unchanged dialog and empty it");
  assert(!puts(calls), "something was saved");
});
await run("validate limits and save defaults", { stored: MK }, async ({ api, cfg, calls }) => {
  for (const nums of [[-1,0,0,0], [0,-1,0,0], [0,0,-1,0], [0,0,0,-1], [0,0,0,1.5]]) await api.saveDefaults(...nums);
  assert(!calls.some(c => c.method === "PUT"), "invalid defaults saved");
  await api.saveDefaults("1.25", "10", "0", "5");
  assert(cfg.limit_5h === 1.25 && cfg.limit_7d === 10 && cfg.max_concurrent === 0 && cfg.rpm === 5, "defaults not saved");
});
const limitButton = (ids, label) => ids.out.find(n => n.tagName === "button" && n.className === "limit" && n.ariaLabel.startsWith(label));
await run("a dollar limit opens the dialog at that limit", { stored: MK }, async ({ ids, cfg, calls }) => {
  const five = limitButton(ids, "Change alice's 5h limit");
  assert(five?.textContent === "of $40" && five.ariaLabel === "Change alice's 5h limit, now $40" && five.ariaHasPopup === "dialog", "5h button " + five?.textContent);
  five.onclick();
  const box = () => dlgBox(ids, "5-hour limit ($)");
  assert(ids.editor.open && ids.editor.text.includes("Edit alice") && focused === box(), "dialog not open at the 5h box");
  assert(!box().value && box().placeholder === "Team default", "a limit alice inherits should start empty");
  assert(ids.editor.text.includes("Team default: $40") && ids.editor.text.includes("Team default: $400") && ids.editor.text.includes("Team default: no limit"), "team defaults not shown");
  await submit(ids);
  assert(!puts(calls) && !ids.editor.open, "an unchanged form saved or stayed open");

  limitButton(ids, "Change alice's 5h limit").onclick();
  box().value = "120";
  await submit(ids);
  assert(cfg.users[0].limit_5h === 120 && cfg.limit_5h === 40, "own limit not saved: " + JSON.stringify(cfg.users[0]));
  assert(!["limit_7d", "max_concurrent", "rpm", "disabled"].some(f => f in cfg.users[0]), "untouched limits got overrides: " + JSON.stringify(cfg.users[0]));
  assert(ids.msg.className === "ok" && ids.msg.textContent === "Saved alice." && !ids.editor.open, "message: " + ids.msg.textContent);
  assert(focused === limitButton(ids, "Change alice's 5h limit"), "focus did not go back to the redrawn limit");

  limitButton(ids, "Change alice's 5h limit").onclick();
  assert(box().value === 120, "box should show alice's own limit");
  box().value = "";
  await submit(ids);
  assert(!("limit_5h" in cfg.users[0]), "clearing did not restore the team default");

  limitButton(ids, "Change alice's 5h limit").onclick();
  box().value = "40";
  await submit(ids);
  assert(cfg.users[0].limit_5h === 40, "an own limit equal to the default should stay alice's own");

  const before = puts(calls);
  limitButton(ids, "Change alice's 7d limit").onclick();
  const seven = () => dlgBox(ids, "7-day limit ($)");
  assert(focused === seven(), "the 7d limit should open at the 7d box");
  seven().value = "-5";
  await submit(ids);
  assert(puts(calls) === before && ids.editor.open && dlgError(ids, "7-day limit ($)") === "Enter an amount, 0 or more.", "negative saved");
  assert(seven().value === "-5", "a refused amount should stay in the box to fix");
  seven().value = "0";
  await submit(ids);
  assert(cfg.users[0].limit_7d === 0 && dlgError(ids, "7-day limit ($)") === undefined, "zero should mean no limit for alice");
});
await run("a failed save keeps the dialog open for another try", { stored: MK, putStatus: 500 }, async ({ ids }) => {
  limitButton(ids, "Change alice's 5h limit").onclick();
  dlgBox(ids, "5-hour limit ($)").value = "75";
  await submit(ids);
  assert(ids.editor.open && alertText(ids).startsWith("Save failed: HTTP 500") && !ids.msg.textContent.includes("Save failed"), "alert: " + alertText(ids));
  assert(dlgBox(ids, "5-hour limit ($)").value === "75" && !inDlg(ids, n => n.tagName === "fieldset").disabled, "edits lost or still locked");
  assert(!dlgButton(ids, "Save").disabled && focused === dlgButton(ids, "Save"), "Save still locked");
});
await run("a conflict keeps the dialog and its edits", { stored: MK, conflict: true }, async ({ ids }) => {
  limitButton(ids, "Change alice's 5h limit").onclick();
  dlgBox(ids, "5-hour limit ($)").value = "75";
  await submit(ids);
  assert(ids.editor.open && alertText(ids).includes("changed somewhere else") && dlgBox(ids, "5-hour limit ($)").value === "75", "alert: " + alertText(ids));
});
await run("a second Save or Escape while saving does nothing", { stored: MK }, async ({ ids, calls }) => {
  button(ids, "Edit").onclick();
  dlgBox(ids, "5-hour limit ($)").value = "75";
  const first = submit(ids), second = submit(ids);
  assert(dlgButton(ids, "Saving...")?.disabled, "Save not locked while saving");
  escape(ids);
  assert(ids.editor.open, "Escape closed the dialog mid-save");
  await first; await second;
  assert(puts(calls) === 1 && !ids.editor.open, "saved twice, or stayed open");
});
await run("minute refresh waits while the dialog is open", { stored: MK }, async ({ ids, calls, handlers }) => {
  const before = calls.length;
  limitButton(ids, "Change alice's 5h limit").onclick();
  handlers.tick();
  assert(calls.length === before && ids.editor.open, "refreshed under the dialog");
  dlgButton(ids, "Cancel").onclick();
  handlers.tick(); await flush();
  assert(calls.length > before, "refresh did not resume after Cancel");
});
await run("team defaults in the dialog", { stored: MK }, async ({ ids, cfg, calls }) => {
  button(ids, "Defaults").onclick();
  const rpm = () => dlgBox(ids, "Requests per minute");
  assert(ids.editor.text.includes("Team defaults") && dlgBox(ids, "5-hour limit ($)").value === 40 && dlgBox(ids, "7-day limit ($)").value === 400 && !rpm().value, "defaults not filled");
  assert(focused === dlgBox(ids, "5-hour limit ($)"), "focus");
  rpm().value = "1.5";
  await submit(ids);
  assert(!puts(calls) && dlgError(ids, "Requests per minute") === "Enter a whole number, 0 or more.", "a fraction was accepted");
  rpm().value = "5";
  await submit(ids);
  assert(cfg.rpm === 5 && cfg.limit_5h === 40 && !ids.editor.open && ids.msg.textContent === "Defaults saved.", "defaults not saved");
  assert(focused === button(ids, "Defaults"), "focus did not go back to Defaults");
});
await run("add a person from the dialog", { stored: MK }, async ({ ids, calls }) => {
  button(ids, "+ Add person").onclick();
  const name = () => dlgBox(ids, "Name");
  assert(focused === name(), "name not focused");
  await submit(ids);
  assert(ids.editor.open && dlgError(ids, "Name") === "Enter a name." && !puts(calls), "empty name");
  name().value = "John Doe";
  await submit(ids);
  assert(ids.editor.open && alertText(ids).includes("letters") && !puts(calls), "bad name: " + alertText(ids));
  name().value = "sam";
  await submit(ids);
  assert(!ids.editor.open && ids.out.text.includes("Added sam") && focused?.className === "card newkey", "person not added, or focus not on the new key");
});
await run("signing out closes the dialog", { stored: MK }, async ({ ids }) => {
  button(ids, "Edit").onclick();
  ids.signout.listeners.click();
  assert(!ids.editor.open && !ids.signin.hidden, "dialog left open after sign-out");
});
await run("a person without a limit shows no limit as the button", { stored: MK, users: [{ ...seriesUser("alice", 1), limit_5h: 0 }] }, async ({ ids }) => {
  const five = limitButton(ids, "Change alice's 5h limit");
  assert(five?.textContent === "no limit" && five.parent.find(n => n.text === " · "), "no limit button " + five?.textContent);
});
await run("teammates cannot click their limits", {}, async ({ ids }) => {
  ids.key.value = "sk-team-abc"; ids.signin.listeners.submit({ preventDefault() {} }); await flush();
  assert(ids.who.textContent === "zoe" && !ids.out.find(n => n.className === "limit"), "teammate got a limit button");
});
await run("limit thresholds and status priority", {}, async ({ api }) => {
  assert(api.level(79.9) === "" && api.level(80) === "warn" && api.level(100) === "full", "thresholds");
  const u = { spend_5h: 8, limit_5h: 10 };
  assert(api.stateOf(u).text === "Near limit" && api.stateOf({ ...u, limit_5h: 0 }).text === "OK", "near limit");
  u.blocked_until = new Date().toISOString();
  assert(api.stateOf(u).text.startsWith("At limit until ") && api.stateOf({ ...u, disabled: true }).text === "Disabled", "blocked or disabled");
});
await run("panel theme and system changes", {}, async ({ env, store, handlers, media }) => {
  const current = () => env.document.documentElement["data-theme"];
  for (const theme of ["dark", "white", "auto"]) {
    store["cli-proxy-theme"] = JSON.stringify({ state: { theme } });
    handlers.storage({ key: "cli-proxy-theme" });
    assert(current() === (theme === "dark" ? "dark" : "light"), "wrong theme " + theme);
  }
  media.matches = true; handlers.change();
  assert(current() === "dark", "OS change ignored");
});
await run("minute refresh pauses while hidden, editing, focused or busy", { stored: MK }, async ({ ids, calls, handlers, env }) => {
  const doc = env.document, before = calls.length;
  assert(handlers.delay === 60000, "wrong refresh interval");
  doc.hidden = true; handlers.tick(); doc.hidden = false;
  doc.activeElement = { tagName: "INPUT" }; handlers.tick(); doc.activeElement = null;
  button(ids, "Defaults").onclick(); handlers.tick(); dlgButton(ids, "Cancel").onclick();
  button(ids, "+ Add person").onclick(); handlers.tick(); escape(ids);
  assert(calls.length === before, "refreshed while paused");
  handlers.tick(); handlers.tick(); await flush();
  assert(calls.length === before + 2, "expected one usage and config refresh");
});

const synced = new Date().toISOString();
const priceData = (over = {}) => ({
  models_dev: { enabled: true, synced_at: synced, models: 312 }, app: { enabled: true, found: true, models: 0 },
  models: [
    { model: "claude-opus-5-5", source: "models.dev", input: 4, output: 20, cache_read: 0.2, cache_write: 5, requests_7d: 9 },
    { model: "gemini-4-hydrogen-high", source: "app", input: 1.5, output: 7.5, cache_read: 0.075, cache_write: 1.5, requests_7d: 4 },
    { model: "mystery-model", source: "fallback", input: 1, output: 5, cache_read: 0.1, cache_write: 1.25, requests_7d: 1 },
  ], ...over });
await run("model prices show each source after the people list", { stored: MK, prices: priceData() }, async ({ ids }) => {
  const t = ids.out.text;
  for (const want of ["Model prices", "per million tokens", "Prices from models.dev, downloaded today at ", "EasyCLIProxyAPI's price table is empty.",
    "1 model has no price and costs $1 input and $5 output per million tokens until models.dev lists it: mystery-model",
    "$4 in, $20 out, $0.20 cache read, $5 cache write", "$1.50 in, $7.50 out, $0.075 cache read, $1.50 cache write", "EasyCLIProxyAPI", "No price found"])
    assert(t.includes(want), "missing " + want);
  const kids = ids.out.children, heading = kids.findIndex(n => n.text.startsWith("Model prices"));
  assert(heading > kids.findIndex(n => n.className === "people") && heading === kids.length - 1, "prices not after the people list");
  assert(ids.out.find(n => n.text === "No price found").className === "warn", "fallback not flagged");
});
await run("a page inside the Management Center leaves room for its floating buttons", { stored: MK, framed: true }, async ({ env }) => {
  assert(env.document.documentElement["data-embedded"] === "", "framed page not marked");
});
await run("a page opened on its own keeps its normal top", { stored: MK }, async ({ env }) => {
  assert(!("data-embedded" in env.document.documentElement), "unframed page marked as embedded");
});
await run("model prices start closed and flag problems in the summary", { stored: MK, prices: priceData() }, async ({ ids }) => {
  const box = ids.out.find(n => n.tagName === "details" && n.className === "pricebox");
  assert(box && !box.open, "price list should start closed");
  const summary = box.children[0];
  assert(summary.tagName === "summary" && summary.text.startsWith("Model prices") && summary.text.includes("3 models, per million tokens"), "summary " + summary.text);
  assert(summary.find(n => n.className === "warn")?.text === "1 without a price", "problem hidden while closed");
});
await run("opening model prices survives a refresh and the next visit", { stored: MK, prices: priceData({ models: priceData().models.slice(0, 1) }) }, async ({ ids, api, store }) => {
  const box = () => ids.out.find(n => n.className === "pricebox");
  assert(!box().children[0].find(n => n.className === "warn") && box().children[0].text.includes("1 model, per"), "single model summary");
  box().open = true; box().ontoggle();
  assert(store["fairshare-prices-open"] === "1", "choice not saved");
  await api.refresh();
  assert(box().open === true, "closed again after a refresh");
  box().open = false; box().ontoggle();
  assert(store["fairshare-prices-open"] === "0", "closing not saved");
});
await run("a saved open choice opens model prices on load", { stored: MK, prices: priceData(), prefs: { "fairshare-prices-open": "1" } }, async ({ ids }) => {
  assert(ids.out.find(n => n.className === "pricebox").open === true, "saved choice ignored");
});
await run("download and app table problems show while closed", { stored: MK, prices: priceData({
  models_dev: { enabled: true, models: 0, error: "models.dev: HTTP 502" }, app: { enabled: true, found: true, models: 0, error: "locked" }, models: [] }) }, async ({ ids }) => {
  const summary = ids.out.find(n => n.className === "pricebox").children[0];
  assert(summary.text.includes("0 models") && summary.find(n => n.className === "warn").text === "download failed, app table unreadable", "summary " + summary.text);
});
await run("price errors, empty prices and missing app table", { stored: MK, prices: priceData({
  models_dev: { enabled: true, models: 0, error: "models.dev: HTTP 502" }, app: { enabled: true, found: false, models: 0 }, models: [] }) }, async ({ ids }) => {
  const t = ids.out.text;
  for (const want of ["Prices from models.dev have not been downloaded yet.", "The last models.dev download failed: models.dev: HTTP 502",
    "EasyCLIProxyAPI's price table was not found on this computer.", "No requests in the last 7 days."])
    assert(t.includes(want), "missing " + want);
});
await run("price sync off, app prices in use, and no prices for teammates", { stored: MK, prices: priceData({
  models_dev: { enabled: false, models: 0 }, app: { enabled: true, found: true, models: 1, error: "EasyCLIProxyAPI's price table could not be read" } }) }, async ({ ids }) => {
  const t = ids.out.text;
  assert(t.includes("Downloading prices from models.dev is off.") && t.includes("EasyCLIProxyAPI's price table sets 1 model.") &&
    t.includes("could not be read"), "status lines");
});
await run("teammates never see model prices", { prices: priceData() }, async ({ ids }) => {
  ids.key.value = "sk-team-abc"; ids.signin.listeners.submit({ preventDefault() {} }); await flush();
  assert(ids.who.textContent === "zoe" && !ids.out.text.includes("Model prices"), "teammate saw prices");
});
await run("older plugin responses without prices still render", { stored: MK }, async ({ ids }) => {
  assert(ids.out.text.includes("People") && !ids.out.text.includes("Model prices"), "prices section without data");
});
