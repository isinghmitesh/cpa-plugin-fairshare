import fs from "node:fs";
const src = fs.readFileSync(process.argv[2], "utf8");
const js = src.slice(src.indexOf("<script>") + 8, src.indexOf("</script>"));

class Node_ {
  constructor(tag) { this.tagName = tag; this.children = []; this.style = {}; this.hidden = false; this.textContent = ""; this.listeners = {}; this.parent = null; }
  append(...ks) { for (const k of ks) { const n = typeof k === "string" ? Object.assign(new Node_("#text"), { textContent: k }) : k; n.parent = this; this.children.push(n); } }
  prepend(...ks) { const old = this.children; this.children = []; this.append(...ks); this.children.push(...old); }
  replaceChildren(...ks) { this.children = []; this.append(...ks); }
  addEventListener(t, f) { this.listeners[t] = f; }
  cloneNode() { const c = new Node_(this.tagName); Object.assign(c, this, { children: [...this.children] }); return c; }
  replaceWith(n) { const p = this.parent; if (!p) return; const i = p.children.indexOf(this); p.children[i] = n; n.parent = p; }
  get text() { return (this.textContent || "") + this.children.map(c => c.text).join(""); }
  find(pred) { if (pred(this)) return this; for (const c of this.children) { const r = c.find?.(pred); if (r) return r; } return null; }
}
function makeEnv({ stored, usageStatus = 200, publicURL = "", weakEtag = false, conflict = false }) {
  const ids = {};
  for (const id of ["signin", "key", "admin", "msg", "out", "who", "bar", "updated", "refresh", "signout"]) ids[id] = Object.assign(new Node_(id), { id });
  const calls = [];
  const cfg = { enabled: true, limit_5h: 40, limit_7d: 400, users: [{ name: "alice", key: "k".repeat(30) }], ...(publicURL ? { public_url: publicURL, agy_model: "Gemini 4 Hydrogen (High)" } : {}) };
  const store = stored === undefined ? {} : { "cli-proxy-auth": stored };
  const env = {
    document: {
      querySelector: s => { const id = s.slice(1); if (ids[id]) return ids[id]; return ids.out.find(n => n.id === id); },
      createElement: tag => new Node_(tag),
    },
    localStorage: { getItem: k => (k in store ? store[k] : null) },
    location: { origin: "http://127.0.0.1:8317", host: "127.0.0.1:8317", pathname: "/v0/resource/plugins/fairshare/usage", href: "http://127.0.0.1:8317/v0/resource/plugins/fairshare/usage" },
    fetch: async (path, opts = {}) => {
      calls.push({ path, method: opts.method || "GET", auth: opts.headers?.Authorization });
      const resp = (status, body, headers = {}) => ({ ok: status < 300, status, json: async () => body, text: async () => JSON.stringify(body), headers: { get: h => headers[h] || null } });
      if (path === "me") return opts.headers?.Authorization === "Bearer sk-team-abc" ? resp(200, { name: "zoe", spend_5h: 0, limit_5h: 40, spend_7d: 0, limit_7d: 400, requests_7d: 0, running: 0 }) : resp(401, {});
      if (path === "/v0/management/fairshare/usage") return usageStatus === 200 ? resp(200, { users: [{ name: "alice", spend_5h: 1, limit_5h: 40, spend_7d: 2, limit_7d: 400, requests_7d: 3, running: 0 }] }) : resp(usageStatus, { error: "bad" });
      if (path.startsWith("/v8/management/config") && (opts.method || "GET") === "GET") return resp(200, cfg, { ETag: weakEtag ? 'W/"e1"' : '"e1"' });
      if (opts.method === "PUT") {
        // The core compares If-Match strongly: W/"e1" does not match "e1".
        const im = opts.headers?.["If-Match"];
        if (conflict || (im && im !== '"e1"')) return resp(412, { error: "precondition failed" });
        Object.assign(cfg, JSON.parse(opts.body)); return resp(200, {});
      }
      return resp(404, {});
    },
    navigator: { userAgent: "TestAgent/1.0" },
    crypto: { getRandomValues: a => a.fill(171) },
    structuredClone, setTimeout: (f) => f(), setInterval: () => 0, confirm: () => true, console,
  };
  return { env, ids, calls };
}
async function run(name, opts, check) {
  const { env, ids, calls } = makeEnv(opts);
  const fn = new Function(...Object.keys(env), js + "\n;return { addUser };");
  const api = fn(...Object.values(env));
  await new Promise(r => setImmediate(r)); await new Promise(r => setImmediate(r));
  try { await check({ ids, calls, api }); console.log("PASS", name); }
  catch (e) { console.log("FAIL", name, "-", e.message); process.exitCode = 1; }
}
const assert = (c, m) => { if (!c) throw new Error(m); };
const MK = JSON.stringify({ state: { managementKey: "mgmt-key-123" }, version: 0 });

await run("app key signs in as admin", { stored: MK, publicURL: "https://host.example.ts.net/" }, async ({ ids, calls, api }) => {
  assert(calls[0]?.path === "/v0/management/fairshare/usage" && calls[0].auth === "Bearer mgmt-key-123", "first call " + JSON.stringify(calls[0]));
  assert(ids.signin.hidden === true, "sign-in form should be hidden");
  assert(ids.out.text.includes("7d limit"), "admin columns missing");
  await api.addUser("carol");
  const t = ids.out.text;
  assert(t.includes("ANTHROPIC_BASE_URL=https://host.example.ts.net\n"), "base url not public_url: " + t.slice(t.indexOf("Claude"), t.indexOf("Claude") + 120));
  assert(t.includes("Usage page: https://host.example.ts.net/v0/resource/plugins/fairshare/usage"), "usage link wrong");
  assert(/curl -fsSL https:\/\/host\.example\.ts\.net\/v0\/resource\/plugins\/fairshare\/setup\.sh \| FAIRSHARE_KEY=sk-team-[0-9a-f]{48} sh/.test(t), "one-line setup missing");
  assert(t.includes("export GOOGLE_GEMINI_BASE_URL=https://host.example.ts.net\n") && t.includes('"model": "Gemini 4 Hydrogen (High)"'), "agy lines missing");
  assert(/& \(\[scriptblock\]::Create\(\(irm https:\/\/host\.example\.ts\.net\/v0\/resource\/plugins\/fairshare\/setup\.ps1\)\)\) -Key sk-team-[0-9a-f]{48}\n/.test(t), "Windows setup line missing");
  assert(t.includes("setup.ps1))) -Undo\n"), "Windows undo line missing");
  for (const label of ["Copy Mac or Linux command", "Copy Windows command", "Copy all"]) {
    assert(ids.out.find(n => n.tagName === "button" && n.ariaLabel === label), "button missing: " + label);
  }
  assert(ids.bar.hidden === false && ids.who.textContent === "Admin" && ids.signin.hidden === true, "toolbar not shown after sign-in");
  assert(calls.some(c => c.method === "PUT"), "no PUT");
});
await run("no public_url falls back to page origin", { stored: MK }, async ({ ids, api }) => {
  await api.addUser("dave");
  assert(ids.out.text.includes("ANTHROPIC_BASE_URL=http://127.0.0.1:8317\n"), "fallback origin missing");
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
  assert(calls[0]?.path === "me" && calls[0].auth === "Bearer sk-team-abc", "teammate call " + JSON.stringify(calls[0]));
  await new Promise(r => setImmediate(r));
  const t = ids.out.text;
  assert(t.includes("Set up your coding agents") && t.includes("setup.sh | FAIRSHARE_KEY=sk-team-abc sh"), "teammate setup block missing: " + t.slice(0, 200));
  assert(t.includes("setup.ps1))) -Key sk-team-abc\n"), "teammate Windows line missing");
  assert(t.includes("then pick a model with /model"), "teammate agy hint missing");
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

await run("a fractional max running is refused before saving", { stored: MK }, async ({ ids, calls }) => {
  const details = ids.out.find(n => n.tagName === "details" && n.className === "edit");
  const inputs = details.children[1].children.map(label => label.children[1]);
  inputs[2].value = "1.5";
  await details.find(n => n.tagName === "button" && n.textContent === "Save").onclick();
  assert(!calls.some(c => c.method === "PUT"), "saved anyway");
  assert(ids.msg.className === "err" && ids.msg.textContent.includes("Max running must be a whole number"), "message: " + ids.msg.textContent);
  inputs[2].value = "2"; inputs[0].value = "25";
  await details.find(n => n.tagName === "button" && n.textContent === "Save").onclick();
  assert(calls.some(c => c.method === "PUT"), "valid values not saved");
});
await run("weak ETag from Cloudflare still saves", { stored: MK, weakEtag: true }, async ({ ids, calls, api }) => {
  await api.addUser("erin");
  const put = calls.find(c => c.method === "PUT");
  assert(put, "no PUT");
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
