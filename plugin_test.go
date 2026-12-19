package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func call(t *testing.T, method string, req any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(req)
	raw, err := safeHandle(method, body)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	var env struct {
		OK     bool
		Result map[string]any
		Error  *envelopeError
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("%s: bad envelope %s", method, raw)
	}
	if !env.OK {
		t.Fatalf("%s: error %+v", method, env.Error)
	}
	return env.Result
}

const aliceKey = "sk-team-aaaaaaaaaaaaaaaaaaaaaaaa"
const bobKey = "sk-team-bbbbbbbbbbbbbbbbbbbbbbbb"

func setup(t *testing.T, extra string) {
	t.Helper()
	dir := t.TempDir()
	yml := "data_file: " + filepath.Join(dir, "usage.jsonl") + `
limit_5h: 1
limit_7d: 10
users:
  - name: alice
    key: ` + aliceKey + `
  - name: bob
    key: ` + bobKey + `
    limit_5h: 0
    models: ["claude-*"]
    max_concurrent: 1
` + extra
	// Tests never download prices or read this computer's app database.
	if !strings.Contains(extra, "price_sync:") {
		yml += "\nprice_sync: false"
	}
	if !strings.Contains(extra, "app_prices_db:") {
		yml += "\napp_prices_db: off"
	}
	st.led = nil
	st.active = map[string]activeRequest{}
	st.recent = map[string][]time.Time{}
	st.seenUsage = map[string]time.Time{}
	call(t, "plugin.register", map[string]any{"config_yaml": []byte(yml), "schema_version": 13})
	// Stop the refresh loop so tests can set prices without a race.
	stopPriceSync()
	resetPrices()
}

func resetPrices() {
	book.Lock()
	book.app, book.appFound, book.appReadAt, book.appErr = nil, false, time.Time{}, ""
	book.dev, book.devAt, book.devTried, book.devErr = nil, time.Time{}, time.Time{}, ""
	book.Unlock()
	unpriced.Store(false)
}

func auth(t *testing.T, key string) map[string]any {
	return call(t, "frontend_auth.authenticate", map[string]any{
		"Method": "POST", "Path": "/v1/messages",
		"Headers": map[string][]string{"X-Api-Key": {key}},
	})
}

func intercept(t *testing.T, principal, id, model string) map[string]any {
	return call(t, "request.intercept_before", map[string]any{
		"RequestID": id, "SourceFormat": "claude", "RequestedModel": model, "Model": model,
		"CallerScope": callerScopeFor(principal), "Metadata": map[string]any{"request_path": "/v1/messages"},
	})
}

func usage(t *testing.T, principal, id, model string, in, out int64) {
	call(t, "usage.handle", map[string]any{
		"RequestID": id, "Provider": "claude", "Model": model, "APIKey": principal,
		"Detail": map[string]any{"InputTokens": in, "OutputTokens": out, "TotalTokens": in + out},
	})
}

func TestAuth(t *testing.T) {
	setup(t, "")
	r := auth(t, aliceKey)
	if r["Authenticated"] != true || r["Principal"] != "fairshare:alice" {
		t.Fatalf("alice: %v", r)
	}
	if r := auth(t, "sk-team-unknownunknownunknown"); r["Authenticated"] != false || r["DenyStatusCode"] != nil {
		t.Fatalf("unknown key should be passed on: %v", r)
	}
	r = call(t, "frontend_auth.authenticate", map[string]any{"Headers": map[string][]string{"Authorization": {"Bearer " + bobKey}}})
	if r["Principal"] != "fairshare:bob" {
		t.Fatalf("bearer: %v", r)
	}
}

func TestLimitsAndUsage(t *testing.T) {
	setup(t, "")
	if r := intercept(t, "fairshare:alice", "r1", "claude-opus-5-5"); r["Terminate"] == true {
		t.Fatalf("first request blocked: %v", r)
	}
	call(t, "request.complete", map[string]any{"RequestID": "r1"})
	// 200k input at $4/M = $0.80; 10k output at $20/M = $0.20; total $1.00 hits the $1 5h limit.
	usage(t, "fairshare:alice", "r1", "claude-opus-5-5", 200_000, 10_000)
	usage(t, "fairshare:alice", "r1", "claude-opus-5-5", 200_000, 10_000) // duplicate delivery is ignored
	r := intercept(t, "fairshare:alice", "r2", "claude-opus-5-5")
	if r["Terminate"] != true || r["StatusCode"].(float64) != 429 {
		t.Fatalf("expected 429, got %v", r)
	}
	h := r["ResponseHeaders"].(map[string]any)
	if h["X-Should-Retry"].([]any)[0] != "false" || h["Retry-After"] == nil {
		t.Fatalf("headers: %v", h)
	}
	var body map[string]any
	raw, _ := json.Marshal(r["ResponseBody"])
	var b64 []byte
	json.Unmarshal(raw, &b64)
	json.Unmarshal(b64, &body)
	if body["type"] != "error" || !strings.Contains(body["error"].(map[string]any)["message"].(string), "$1.00 of the $1 limit for the last 5 hours") {
		t.Fatalf("body: %s", b64)
	}
	// bob has no 5h limit and is unaffected by alice.
	if r := intercept(t, "fairshare:bob", "r3", "claude-sonnet-5-5"); r["Terminate"] == true {
		t.Fatalf("bob blocked: %v", r)
	}
	// Native keys are never touched.
	if r := intercept(t, "owner-native-key", "r4", "claude-opus-5-5"); r["Terminate"] == true {
		t.Fatalf("native key blocked: %v", r)
	}
}

func TestModelsAndConcurrency(t *testing.T) {
	setup(t, "")
	if r := intercept(t, "fairshare:bob", "b1", "gpt-6-luna"); r["Terminate"] != true || r["StatusCode"].(float64) != 403 {
		t.Fatalf("model not allowed should be 403: %v", r)
	}
	if r := intercept(t, "fairshare:bob", "b2", "claude-haiku-5-5"); r["Terminate"] == true {
		t.Fatalf("allowed model blocked: %v", r)
	}
	if r := intercept(t, "fairshare:bob", "b2", "claude-haiku-5-5"); r["Terminate"] == true {
		t.Fatalf("same request id again should pass: %v", r)
	}
	if r := intercept(t, "fairshare:bob", "b3", "claude-haiku-5-5"); r["Terminate"] != true {
		t.Fatalf("second concurrent request should be refused: %v", r)
	}
	call(t, "request.complete", map[string]any{"RequestID": "b2"})
	if r := intercept(t, "fairshare:bob", "b4", "claude-haiku-5-5"); r["Terminate"] == true {
		t.Fatalf("slot should be free after completion: %v", r)
	}
}

func TestLedgerSurvivesReload(t *testing.T) {
	setup(t, "")
	usage(t, "fairshare:alice", "x1", "claude-sonnet-5-5", 100_000, 0) // $0.20
	path := st.led.path
	st.led = nil
	call(t, "plugin.reconfigure", map[string]any{"config_yaml": []byte("data_file: " + path + "\nusers: [{name: alice, key: " + aliceKey + "}]"), "schema_version": 13})
	if c, n := st.led.spend("alice", window7d, time.Now()); n != 1 || c < 0.199 || c > 0.201 {
		t.Fatalf("after reload: cost %v requests %d", c, n)
	}
}

func TestSplitTokens(t *testing.T) {
	// Anthropic: cache counted separately, total includes it.
	if in, _, cr, cw := splitTokens("claude", 10, 5, 100, 100, 50, 165); in != 10 || cr != 100 || cw != 50 {
		t.Fatalf("claude: %d %d %d", in, cr, cw)
	}
	// OpenAI style: cached tokens are part of input.
	if in, _, cr, _ := splitTokens("codex", 110, 5, 100, 0, 0, 115); in != 10 || cr != 100 {
		t.Fatalf("openai: %d %d", in, cr)
	}
}

func TestConfigErrors(t *testing.T) {
	bad := []string{
		"users: [{name: a, key: short}]",
		"users: [{name: a, key: " + aliceKey + "}, {name: A, key: " + bobKey + "}]",
		"users: [{name: a, key: " + aliceKey + "}, {name: b, key: " + aliceKey + "}]",
		"users: [{name: 'a b', key: " + aliceKey + "}]",
		"limit_5h: -1",
		"public_url: mac-mini.example.ts.net",
		"public_url: 'https://h.example/$(touch x)'",
		"public_url: \"https://h.example/'; calc; '\"",
		"agy_model: 'Gemini \"4\"'",
		"agy_model: \"it's\"",
		"agy_models: ['$(touch x)']",
		"agy_models: ['a b']",
	}
	for _, y := range bad {
		if _, err := parseConfig([]byte(y)); err == nil {
			t.Errorf("expected error for %q", y)
		}
	}
	if _, err := parseConfig([]byte("public_url: https://mac-mini.example.ts.net")); err != nil {
		t.Errorf("https public_url rejected: %v", err)
	}
}

func TestGlob(t *testing.T) {
	cases := map[[2]string]bool{
		{"claude-*", "claude-opus-5-5"}: true, {"gpt-*luna*", "gpt-6-luna"}: true,
		{"gpt-*luna*", "gpt-6-sol"}: false, {"*", "x/y"}: true, {"a*b*c", "abc"}: true, {"a*b*c", "acb"}: false,
	}
	for c, want := range cases {
		if glob(c[0], c[1]) != want {
			t.Errorf("glob(%q, %q) != %v", c[0], c[1], want)
		}
	}
}

func TestManagement(t *testing.T) {
	setup(t, "")
	r := call(t, "management.handle", map[string]any{"Method": "GET", "Path": "/v0/management/fairshare/usage"})
	if r["StatusCode"].(float64) != 200 {
		t.Fatalf("admin usage: %v", r)
	}
}

// Resource routes are public, and the plugin store allows only static pages
// there: the usage page, never usage data or setup scripts.
func TestOnlyThePageIsAResource(t *testing.T) {
	setup(t, "")
	raw, err := registerManagement()
	if err != nil {
		t.Fatal(err)
	}
	var reg struct {
		Result struct{ Resources []struct{ Path string } }
	}
	if err := json.Unmarshal(raw, &reg); err != nil || len(reg.Result.Resources) != 1 || reg.Result.Resources[0].Path != "usage" {
		t.Fatalf("resources should be the usage page only: %s", raw)
	}
	for _, p := range []string{"me", "setup.sh", "setup.ps1"} {
		r := call(t, "management.handle", map[string]any{"Method": "GET", "Path": "/v0/resource/plugins/fairshare/" + p,
			"Headers": map[string][]string{"Authorization": {"Bearer " + aliceKey}}})
		if r["StatusCode"].(float64) != 404 {
			t.Errorf("%s should not be served: %v", p, r)
		}
	}
}

// modelListFrame is a model-list response as the core hands it to response
// interceptors, with Kind as the first field.
type modelListFrame struct {
	Kind           string
	RequestHeaders map[string][]string
	Body           []byte
	StatusCode     int
	Metadata       map[string]any
}

func modelList(t *testing.T, kind, principal string, ask bool) map[string]any {
	t.Helper()
	h := map[string][]string{"Authorization": {"Bearer x"}}
	if ask {
		h["X-Fairshare-Usage"] = []string{"1"}
	}
	return call(t, "response.intercept_after", modelListFrame{Kind: kind, RequestHeaders: h,
		Body: []byte(`{"object":"list","data":[]}`), StatusCode: 200,
		Metadata: map[string]any{"caller_scope": callerScopeFor(principal)}})
}

func TestTeammateUsageOnModelList(t *testing.T) {
	setup(t, "public_url: https://proxy.example.ts.net/\nagy_model: Gemini 4 Hydrogen (High)\nagy_models: [claude-opus-5-5, gpt-6.1-sol]\n")
	caps := registration(maxSchema)["capabilities"].(map[string]any)
	if caps["response_interceptor"] != true || caps["response_interceptor_omit_request_bodies"] != true {
		t.Fatalf("response interceptor not declared: %v", caps)
	}
	usage(t, "fairshare:alice", "a", "claude-sonnet-5-5", 100_000, 0)
	r := modelList(t, "model_list", "fairshare:alice", true)
	raw, err := base64.StdEncoding.DecodeString(fmt.Sprint(r["Body"]))
	var me teammateReport
	if err != nil || json.Unmarshal(raw, &me) != nil {
		t.Fatalf("no usage in the model list: %v", r)
	}
	if me.Name != "alice" || me.Spend5h != 0.2 || strings.Contains(string(raw), "bob") {
		t.Errorf("wrong usage: %s", raw)
	}
	want := setupSettings{"https://proxy.example.ts.net", "Gemini 4 Hydrogen (High)", []string{"claude-opus-5-5", "gpt-6.1-sol"}}
	if fmt.Sprint(me.Setup) != fmt.Sprint(want) {
		t.Errorf("setup settings: got %+v, want %+v", me.Setup, want)
	}
	if h, _ := r["Headers"].(map[string]any); fmt.Sprint(h["X-Fairshare-Usage"]) != "[1]" {
		t.Errorf("the page tells usage from a model list by this header: %v", r["Headers"])
	}
	// Everything else passes through untouched.
	for name, r := range map[string]map[string]any{
		"no header":    modelList(t, "model_list", "fairshare:alice", false),
		"unknown key":  modelList(t, "model_list", "someone-else", true),
		"model reply":  modelList(t, "execution", "fairshare:alice", true),
		"count tokens": modelList(t, "count_tokens", "fairshare:alice", true),
	} {
		if len(r) != 0 {
			t.Errorf("%s: response changed: %v", name, r)
		}
	}
}

// Teammates download the setup scripts from GitHub at the plugin's release
// tag, so the script that runs is the one published with that version.
func TestScriptsURL(t *testing.T) {
	for v, want := range map[string]string{
		"0.7.0":     "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/v0.7.0/",
		"12.0.3":    "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/v12.0.3/",
		"0.0.0-dev": "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/",
		"":          "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/",
	} {
		if got := scriptsURL(v); got != want {
			t.Errorf("scriptsURL(%q) = %s, want %s", v, got, want)
		}
	}
	if !strings.Contains(string(usagePageHTML), `const SCRIPTS = "`+scriptsURL(pluginVersion)+`";`) {
		t.Error("usage page does not use this version's scripts")
	}
}

func TestUsagePageVersion(t *testing.T) {
	setup(t, "")
	r := call(t, "management.handle", map[string]any{"Method": "GET", "Path": "/v0/resource/plugins/fairshare/usage"})
	if r["StatusCode"].(float64) != 200 {
		t.Fatalf("usage page: %v", r)
	}
	raw, err := base64.StdEncoding.DecodeString(r["Body"].(string))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if want := `<span class="version">v` + pluginVersion + `</span>`; !strings.Contains(body, want) {
		t.Errorf("usage page is missing %s", want)
	}
	if strings.Contains(body, "{{") {
		t.Error("usage page still has a placeholder")
	}
	if want := `<path d="` + markPath + `"/>`; !strings.Contains(body, want) {
		t.Errorf("usage page is missing the mark %s", want)
	}
}

func TestSidebarEntry(t *testing.T) {
	// EasyCLIProxyAPI drops logos that are not http or https URLs.
	logo, _ := registration(maxSchema)["metadata"].(map[string]any)["Logo"].(string)
	if logo != logoURL || !strings.HasPrefix(logo, "https://") {
		t.Errorf("logo should be %s, got %q", logoURL, logo)
	}
	// The core HTML-escapes the logo before the Management Center sees it.
	if html.EscapeString(logo) != logo {
		t.Errorf("logo changes when HTML-escaped: %q", logo)
	}
	raw, err := registerManagement()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"Menu":"Fair Share"`) {
		t.Errorf("usage page menu entry is not named Fair Share: %s", raw)
	}
}

// The plugin store shows the registry logo before install and the plugin's own
// logo after it. Both are logo.svg, which draws the usage page's mark.
func TestStoreLogo(t *testing.T) {
	file, err := os.ReadFile("logo.svg")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(file), `<path d="`+markPath+`"/>`) {
		t.Errorf("logo.svg does not draw the mark:\n%s", file)
	}
	raw, err := os.ReadFile("registry.json")
	if err != nil {
		t.Fatal(err)
	}
	var reg struct{ Plugins []struct{ ID, Logo string } }
	if err := json.Unmarshal(raw, &reg); err != nil {
		t.Fatal(err)
	}
	if len(reg.Plugins) != 1 || reg.Plugins[0].ID != pluginID || reg.Plugins[0].Logo != logoURL {
		t.Errorf("registry entry should be %s with logo %s: %+v", pluginID, logoURL, reg.Plugins)
	}
}

// The setup scripts are plain files that teammates download from GitHub. sh
// stops at "set: -\r: invalid option" on CRLF line endings, and Windows
// PowerShell 5.1 reads a download without a byte order mark as Latin-1 in some
// paths, so both stay LF-only ASCII.
func TestSetupScriptFiles(t *testing.T) {
	for _, name := range []string{"setup.sh", "setup.ps1"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		for i, c := range body {
			if c > 126 || (c < 32 && c != '\n' && c != '\t') {
				t.Fatalf("%s has a character other than LF-only ASCII at byte %d", name, i)
			}
		}
		for _, gone := range []string{"__FAIRSHARE_URL__", "__AGY_MODEL", "/v0/resource/plugins/"} {
			if strings.Contains(body, gone) {
				t.Errorf("%s still mentions %s", name, gone)
			}
		}
		if !strings.Contains(body, "/v1/models") {
			t.Errorf("%s does not check the key on /v1/models", name)
		}
	}
}

func TestGeminiCountTokensNeverBlocked(t *testing.T) {
	setup(t, "")
	r := call(t, "request.intercept_before", map[string]any{"RequestID": "ct1", "SourceFormat": "gemini", "Model": "gemini-4-hydrogen",
		"CallerScope": callerScopeFor(principalFor("bob")), "Metadata": map[string]any{"request_path": "/v1beta/models/gemini-4-hydrogen:countTokens"}})
	if r["Terminate"] == true {
		t.Fatalf("countTokens was blocked: %v", r)
	}
	// bob may only use claude-* models, so the same model on a real call is refused.
	r = call(t, "request.intercept_before", map[string]any{"RequestID": "gc1", "SourceFormat": "gemini", "Model": "gemini-4-hydrogen",
		"CallerScope": callerScopeFor(principalFor("bob")), "Metadata": map[string]any{"request_path": "/v1beta/models/gemini-4-hydrogen:streamGenerateContent"}})
	if r["Terminate"] != true {
		t.Fatalf("expected the generate call to be refused: %v", r)
	}
}

func TestSeriesBoundaries(t *testing.T) {
	// Now is 450000 ms into a 10-minute interval, so the series ends at
	// the next boundary, 150000 ms later.
	now := time.UnixMilli(1700000250000)
	if end := seriesEnd(now); end != 1700000400000 {
		t.Fatalf("series end %d", end)
	}
	e := func(at time.Time, age time.Duration, cost float64) event {
		return event{T: at.Add(-age).UnixMilli(), User: "alice", Cost: cost}
	}
	l := ledger{events: map[string][]event{"alice": {
		e(now, window5h, 99), e(now, window5h-time.Millisecond, 1),
		e(now, 4*time.Hour, 2), e(now, 4*time.Hour-time.Millisecond, 3),
		e(now, bucketWidth, 4), e(now, bucketWidth-time.Millisecond, 0.5),
		e(now, 0, 0), e(now, -time.Millisecond, 99),
	}}}
	bins := l.series("alice", now)
	if len(bins) != 31 {
		t.Fatalf("got %d buckets", len(bins))
	}
	want := map[int]bucket{0: {1, 1}, 6: {5, 2}, 29: {4.5, 2}, 30: {0, 1}}
	for i, b := range bins {
		if b != want[i] {
			t.Errorf("bucket %d: got %+v, want %+v", i, b, want[i])
		}
	}
	for i, b := range l.series("bob", now) {
		if b != (bucket{}) {
			t.Errorf("unexpected usage for bob in bucket %d", i)
		}
	}

	// On a boundary the series ends now. A bucket excludes its start and
	// includes its end.
	on := time.UnixMilli(1700000400000)
	if end := seriesEnd(on); end != on.UnixMilli() {
		t.Fatalf("series end on a boundary %d", end)
	}
	l = ledger{events: map[string][]event{"alice": {
		e(on, window5h, 99), e(on, window5h-time.Millisecond, 1),
		e(on, bucketWidth, 2), e(on, bucketWidth-time.Millisecond, 3), e(on, 0, 4),
	}}}
	want = map[int]bucket{1: {1, 1}, 29: {2, 1}, 30: {7, 2}}
	for i, b := range l.series("alice", on) {
		if b != want[i] {
			t.Errorf("on a boundary, bucket %d: got %+v, want %+v", i, b, want[i])
		}
	}
}

// sum adds a series. Tests compare sums because a request recorded just
// before a 10-minute boundary lands in the bucket before the newest one.
func sum(bins []bucket) (b bucket) {
	for _, x := range bins {
		b.Cost += x.Cost
		b.Requests += x.Requests
	}
	return b
}

func TestCosts15m(t *testing.T) {
	const q = int64(900000)
	for _, now := range []int64{1700000250000, 1700002800000} {
		from := now - window24h.Milliseconds()
		end := (now + q - 1) / q * q
		l := ledger{events: map[string][]event{"alice": {
			{T: from, Cost: 99}, {T: from + 1, Cost: 1},
			{T: end - 4*q, Cost: 2}, {T: end - 4*q + 1, Cost: 3},
			{T: end - q, Cost: 4}, {T: end - q + 1, Cost: 0.00001},
			{T: now, Cost: 0.25}, {T: now + 1, Cost: 99},
		}}}
		first := 0
		if now == end {
			first = 1 // The leading bucket is empty on a quarter hour.
		}
		want := map[int]float64{first: 1, 92: 2, 93: 3, 95: 4, 96: 0.25001}
		costs := l.costs15m("alice", time.UnixMilli(now))
		if len(costs) != 97 {
			t.Fatalf("got %d quarters", len(costs))
		}
		for i, cost := range costs {
			if cost != want[i] {
				t.Errorf("now %d, quarter %d: got %v, want %v", now, i, cost, want[i])
			}
		}
		if costs := l.costs15m("bob", time.UnixMilli(now)); len(costs) != 97 || sumCosts(costs) != 0 {
			t.Fatalf("unexpected costs for bob: %v", costs)
		}
	}
}

func sumCosts(costs []float64) (total float64) {
	for _, cost := range costs {
		total += cost
	}
	return total
}

func TestSeriesReports(t *testing.T) {
	setup(t, "")
	usage(t, "fairshare:alice", "a", "claude-sonnet-5-5", 100_000, 0)
	usage(t, "fairshare:bob", "b", "claude-sonnet-5-5", 200_000, 0)
	get := func(path string, dst any) string {
		t.Helper()
		r := call(t, "management.handle", map[string]any{"Path": path, "Method": "GET",
			"Headers": map[string][]string{"Authorization": {"Bearer " + aliceKey}}})
		raw, err := base64.StdEncoding.DecodeString(r["Body"].(string))
		if err != nil || json.Unmarshal(raw, dst) != nil {
			t.Fatalf("bad report: %s", raw)
		}
		return string(raw)
	}
	var me report
	r := modelList(t, "model_list", "fairshare:alice", true)
	body, _ := base64.StdEncoding.DecodeString(fmt.Sprint(r["Body"]))
	if json.Unmarshal(body, &me) != nil {
		t.Fatalf("bad report: %s", body)
	}
	raw := string(body)
	if strings.Contains(raw, "bob") || me.Name != "alice" || me.SeriesEnd == 0 || me.BucketSeconds != 600 || len(me.Series) != 31 || sum(me.Series) != (bucket{0.2, 1}) || me.SeriesEnd%600000 != 0 {
		t.Fatalf("unexpected personal series: %s", raw)
	}
	if me.DollarsPerHour != 0.2 || me.Projected5hMS != me.AsOfMS+(4*time.Hour).Milliseconds() {
		t.Fatalf("unexpected personal pace: %s", raw)
	}
	if me.AsOfMS == 0 || len(me.Costs15m) != 97 || sumCosts(me.Costs15m) != 0.2 {
		t.Fatalf("unexpected personal costs: %s", raw)
	}
	var team struct {
		Users []report `json:"users"`
	}
	get("/v0/management/fairshare/usage", &team)
	if len(team.Users) != 2 || team.Users[0].SeriesEnd != team.Users[1].SeriesEnd {
		t.Fatalf("expected two aligned reports: %+v", team)
	}
	for _, u := range team.Users {
		if u.DollarsPerHour != u.Spend5h || (u.Name == "alice" && u.Projected5hMS != u.AsOfMS+(4*time.Hour).Milliseconds()) || (u.Name == "bob" && u.Projected5hMS != 0) {
			t.Errorf("unexpected pace for %s: %+v", u.Name, u)
		}
		if u.AsOfMS != team.Users[0].AsOfMS || len(u.Costs15m) != 97 || sumCosts(u.Costs15m) != u.Spend5h {
			t.Errorf("unexpected daily costs for %s: %+v", u.Name, u)
		}
		if len(u.Series) != 31 || sum(u.Series) != (bucket{u.Spend5h, u.Requests5h}) || u.Spend5h != map[string]float64{"alice": 0.2, "bob": 0.4}[u.Name] {
			t.Errorf("incorrect series for %s: %+v", u.Name, u)
		}
	}
}
