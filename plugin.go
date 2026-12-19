package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// pluginVersion is set at release time with -ldflags "-X main.pluginVersion=...".
var pluginVersion = "0.0.0-dev"

// usagePageHTML is the usage page with the mark and this build's version in its
// header, and the address of this version's setup scripts.
var usagePageHTML = []byte(strings.NewReplacer(
	"{{mark}}", markPath,
	"{{version}}", html.EscapeString(pluginVersion),
	"{{scripts}}", scriptsURL(pluginVersion),
).Replace(usagePage))

// scriptsURL is where teammates download setup.sh and setup.ps1: this
// repository at the release tag the plugin was built from, so the script that
// runs is the one published with this version. Development builds use main.
func scriptsURL(version string) string {
	ref := "main"
	if releaseVersionRe.MatchString(version) {
		ref = "v" + version
	}
	return "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/" + ref + "/"
}

var releaseVersionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// logoURL is logo.svg, the mark in the usage page's light and dark accent
// colors. The store entry in registry.json points at the same file.
// EasyCLIProxyAPI only loads http and https logo URLs. It drops a data: URI,
// so the logo has to be a link, not the SVG itself.
const logoURL = "https://raw.githubusercontent.com/isinghmitesh/cpa-plugin-fairshare/main/logo.svg"

const (
	pluginID       = "fairshare"
	maxSchema      = 13
	activeTTL      = 3 * time.Hour
	usageDedupeTTL = time.Hour
)

type activeRequest struct {
	user  string
	start time.Time
}

var st = struct {
	sync.Mutex
	cfg        *parsedConfig
	byScope    map[string]*user
	byPrincipl map[string]*user
	led        *ledger
	ledErr     error
	active     map[string]activeRequest
	recent     map[string][]time.Time // admitted request times for rpm
	seenUsage  map[string]time.Time
	schema     uint32
}{
	active:    map[string]activeRequest{},
	recent:    map[string][]time.Time{},
	seenUsage: map[string]time.Time{},
}

func handleMethod(method string, body []byte) ([]byte, error) {
	switch method {
	case "plugin.register", "plugin.reconfigure":
		return configure(body)
	case "plugin.quiesce":
		return okEnvelope(struct{}{})
	case "plugin.shutdown":
		stopPriceSync()
		return okEnvelope(struct{}{})
	case "frontend_auth.identifier":
		return okEnvelope(map[string]string{"identifier": pluginID})
	case "frontend_auth.authenticate":
		return authenticate(body)
	case "request.intercept_before":
		return interceptBefore(body)
	case "request.intercept_after":
		return okEnvelope(struct{}{})
	case "response.intercept_after":
		return interceptResponse(body)
	case "request.complete":
		return complete(body)
	case "usage.handle":
		return handleUsage(body)
	case "management.register":
		return registerManagement()
	case "management.handle":
		return handleManagement(body)
	default:
		return errorEnvelope("unknown_method", "unknown method: "+method), nil
	}
}

// ---------- registration and config ----------

type lifecycleRequest struct {
	ConfigYAML    []byte `json:"config_yaml"`
	SchemaVersion uint32 `json:"schema_version"`
}

func configure(body []byte) ([]byte, error) {
	var req lifecycleRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
	}
	if req.SchemaVersion < 2 {
		return nil, fmt.Errorf("fairshare needs plugin schema version 2 or newer, host sent %d", req.SchemaVersion)
	}
	cfg, err := parseConfig(req.ConfigYAML)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	st.Lock()
	defer st.Unlock()
	if st.led == nil || st.led.path != cfg.dataFile {
		led, err := loadLedger(cfg.dataFile, now)
		if err != nil {
			return nil, err
		}
		st.led = led
	}
	st.cfg = cfg
	st.byScope = map[string]*user{}
	st.byPrincipl = map[string]*user{}
	for _, u := range cfg.users {
		st.byScope[u.callerScope] = u
		st.byPrincipl[u.principal] = u
	}
	st.schema = min(req.SchemaVersion, maxSchema)
	startPriceSync(cfg.pricing)
	return okEnvelope(registration(st.schema))
}

func registration(schema uint32) map[string]any {
	field := func(name, typ string, def any, desc string) map[string]any {
		return map[string]any{"Name": name, "Type": typ, "Default": def, "Description": desc}
	}
	return map[string]any{
		"schema_version": schema,
		"metadata": map[string]any{
			"Name":    "Fair Share",
			"Version": pluginVersion,
			"Author":  "isinghmitesh",
			"Logo":    logoURL,
			// The core only displays this. Store installs and updates come
			// from the registry entry, not from here.
			"GitHubRepository": "https://github.com/isinghmitesh/cpa-plugin-fairshare",
			"ConfigFields": []any{
				field("limit_5h", "number", 0, "Dollars (API list prices) each person may use in any 5 hours. 0 means no limit."),
				field("limit_7d", "number", 0, "Dollars each person may use in any 7 days. 0 means no limit."),
				field("max_concurrent", "integer", 0, "Requests one person may have running at once. 0 means no limit."),
				field("rpm", "integer", 0, "Requests one person may start per minute. 0 means no limit."),
				field("users", "array", []any{}, "People: name and key, plus optional limit_5h, limit_7d, max_concurrent, rpm, models (glob list) and disabled."),
				field("prices", "array", []any{}, "Your own prices per million tokens: match, input, output, cache_read, cache_write. They win over every other price source."),
				field("price_sync", "boolean", true, "Download model prices from models.dev when the plugin starts, which happens after every EasyCLIProxyAPI update, and once a day. The download sends no usage data."),
				field("app_prices_db", "string", "", "EasyCLIProxyAPI's usage.db, read (never written) for prices set or synced in the app. Empty means the app's usual folder. off skips it."),
				field("data_file", "string", "~/.config/fairshare/usage.jsonl", "Where the last 7 days of team usage are kept."),
				field("public_url", "string", "", "Address teammates use to reach the proxy, for example https://proxy.example.com. Used in the setup lines for a new person."),
				field("agy_model", "string", "", "Default model label setup.sh gives the Antigravity CLI (agy), for example \"Gemini 4 Hydrogen (High)\". Empty keeps agy's own default."),
				field("agy_models", "array", []any{}, "Pool model IDs setup.sh adds to agy as extra models, for example claude-opus-5-5 or gpt-6.1-sol."),
			},
		},
		"capabilities": map[string]any{
			"frontend_auth_provider":                   true,
			"frontend_auth_provider_omit_body":         true,
			"request_interceptor":                      true,
			"request_interceptor_omit_body_before":     true,
			"request_interceptor_omit_body_after":      true,
			"response_interceptor":                     true,
			"response_interceptor_omit_request_bodies": true,
			"request_lifecycle_plugin":                 true,
			"usage_plugin":                             true,
			"management_api":                           true,
		},
	}
}

// ---------- key check ----------

type authRequest struct {
	Headers http.Header
	Query   url.Values
}

func presentedKey(h http.Header, q url.Values) string {
	get := func(k string) string {
		for hk, vs := range h {
			if strings.EqualFold(hk, k) && len(vs) > 0 {
				return strings.TrimSpace(vs[0])
			}
		}
		return ""
	}
	if a := get("Authorization"); a != "" {
		if len(a) > 7 && strings.EqualFold(a[:7], "bearer ") {
			return strings.TrimSpace(a[7:])
		}
		return a
	}
	if k := get("X-Api-Key"); k != "" {
		return k
	}
	if k := get("X-Goog-Api-Key"); k != "" {
		return k
	}
	return strings.TrimSpace(q.Get("key"))
}

func authenticate(body []byte) ([]byte, error) {
	var req authRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	key := presentedKey(req.Headers, req.Query)
	st.Lock()
	var u *user
	if st.cfg != nil && key != "" {
		u = st.cfg.byKey[keyHash(key)]
	}
	st.Unlock()
	if u == nil {
		// Not ours: the core tries its other providers, then answers 401.
		return okEnvelope(map[string]any{"Authenticated": false})
	}
	if u.Disabled {
		return okEnvelope(map[string]any{
			"Authenticated":  false,
			"DenyStatusCode": http.StatusForbidden,
			"DenyMessage":    "fairshare: the key for " + u.Name + " is disabled",
		})
	}
	return okEnvelope(map[string]any{
		"Authenticated": true,
		"Principal":     u.principal,
		"Metadata":      map[string]string{"fairshare_user": u.Name},
	})
}

// ---------- admission ----------

type interceptRequest struct {
	RequestID      string
	SourceFormat   string
	Model          string
	RequestedModel string
	CallerScope    string
	Metadata       map[string]any
}

func interceptBefore(body []byte) ([]byte, error) {
	var req interceptRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	pass := func() ([]byte, error) { return okEnvelope(struct{}{}) }
	scope := req.CallerScope
	if scope == "" {
		scope, _ = req.Metadata["caller_scope"].(string)
	}
	path, _ := req.Metadata["request_path"].(string)
	// Token counting is free and never blocked: Claude uses /count_tokens, Gemini uses :countTokens.
	if scope == "" || req.RequestID == "" || strings.HasSuffix(path, "/count_tokens") || strings.HasSuffix(path, ":countTokens") {
		return pass()
	}

	now := time.Now()
	st.Lock()
	defer st.Unlock()
	u := st.byScope[scope]
	if u == nil || st.cfg == nil {
		return pass()
	}
	if _, again := st.active[req.RequestID]; again {
		return pass()
	}
	for id, a := range st.active {
		if now.Sub(a.start) > activeTTL {
			delete(st.active, id)
		}
	}

	if u.Disabled {
		return reject(req.SourceFormat, http.StatusForbidden, "permission_error", "fairshare_key_disabled", "fairshare: the key for "+u.Name+" is disabled", 0, false)
	}
	if !u.modelAllowed(req.RequestedModel, req.Model) {
		m := req.RequestedModel
		if m == "" {
			m = req.Model
		}
		return reject(req.SourceFormat, http.StatusForbidden, "permission_error", "fairshare_model_not_allowed",
			fmt.Sprintf("fairshare: %s may not use model %s. Allowed: %s", u.Name, m, strings.Join(u.Models, ", ")), 0, false)
	}
	if st.led != nil {
		for _, w := range []struct {
			limit  float64
			window time.Duration
			label  string
		}{{u.Limit5h, window5h, "5 hours"}, {u.Limit7d, window7d, "7 days"}} {
			if w.limit <= 0 {
				continue
			}
			used, _ := st.led.spend(u.Name, w.window, now)
			if used >= w.limit {
				at := st.led.freesUpAt(u.Name, w.window, w.limit, now)
				wait := int(math.Ceil(at.Sub(now).Seconds()))
				return reject(req.SourceFormat, http.StatusTooManyRequests, "rate_limit_error", "fairshare_budget_exceeded",
					fmt.Sprintf("fairshare: %s has used $%.2f of the $%s limit for the last %s. Usage frees up from %s.",
						u.Name, used, money(w.limit), w.label, at.Local().Format("Mon 15:04 MST")), max(wait, 1), false)
			}
		}
	}
	if u.RPM > 0 {
		cut := now.Add(-time.Minute)
		recent := st.recent[u.Name][:0]
		for _, t := range st.recent[u.Name] {
			if t.After(cut) {
				recent = append(recent, t)
			}
		}
		st.recent[u.Name] = recent
		if len(recent) >= u.RPM {
			wait := int(math.Ceil(recent[0].Add(time.Minute).Sub(now).Seconds()))
			return reject(req.SourceFormat, http.StatusTooManyRequests, "rate_limit_error", "fairshare_rpm_exceeded",
				fmt.Sprintf("fairshare: %s may start %d requests per minute", u.Name, u.RPM), max(wait, 1), true)
		}
	}
	if u.MaxConcurrent > 0 {
		running := 0
		for _, a := range st.active {
			if a.user == u.Name {
				running++
			}
		}
		if running >= u.MaxConcurrent {
			return reject(req.SourceFormat, http.StatusTooManyRequests, "rate_limit_error", "fairshare_too_many_running",
				fmt.Sprintf("fairshare: %s already has %d requests running, the limit is %d", u.Name, running, u.MaxConcurrent), 2, true)
		}
	}
	st.active[req.RequestID] = activeRequest{user: u.Name, start: now}
	if u.RPM > 0 {
		st.recent[u.Name] = append(st.recent[u.Name], now)
	}
	return pass()
}

// usageHeader asks for the caller's own usage on GET /v1/models. The core
// checks the person's key before it builds that response, so a teammate's usage
// is served on a key-checked API route. Plugin resource routes are public, and
// management routes need the management key, which teammates don't have.
const usageHeader = "X-Fairshare-Usage"

// modelListPrefix starts every model-list response the core hands to
// interceptors: Kind is the frame's first field. Execution responses carry a
// whole model reply, so they are passed over without decoding them.
var modelListPrefix = []byte(`{"Kind":"model_list"`)

// teammateReport is a teammate's own usage, plus the settings their setup
// commands need.
type teammateReport struct {
	report
	Setup setupSettings `json:"setup"`
}

type setupSettings struct {
	PublicURL string   `json:"public_url,omitempty"`
	AgyModel  string   `json:"agy_model,omitempty"`
	AgyModels []string `json:"agy_models,omitempty"`
}

func interceptResponse(body []byte) ([]byte, error) {
	pass := func() ([]byte, error) { return okEnvelope(struct{}{}) }
	if !bytes.HasPrefix(body, modelListPrefix) {
		return pass()
	}
	var req struct {
		RequestHeaders http.Header
		Metadata       map[string]any
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	if req.RequestHeaders.Get(usageHeader) == "" {
		return pass()
	}
	scope, _ := req.Metadata["caller_scope"].(string)
	now := time.Now()
	st.Lock()
	var u *user
	var r teammateReport
	if st.cfg != nil {
		u = st.byScope[scope]
	}
	if u != nil {
		c := st.cfg.cfg
		r = teammateReport{reportFor(u, now), setupSettings{strings.TrimRight(strings.TrimSpace(c.PublicURL), "/"), c.AgyModel, c.AgyModels}}
	}
	st.Unlock()
	if u == nil {
		return pass()
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	h := http.Header{}
	h.Set("Cache-Control", "no-store")
	h.Set(usageHeader, "1")
	return okEnvelope(map[string]any{"Headers": h, "Body": raw})
}

func money(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// reject ends the request with an error in the client's own API format.
func reject(format string, status int, typ, code, msg string, retryAfter int, shouldRetry bool) ([]byte, error) {
	var body any
	switch format {
	case "claude":
		body = map[string]any{"type": "error", "error": map[string]any{"type": typ, "message": msg}}
	case "gemini", "gemini-cli", "antigravity":
		s := map[int]string{403: "PERMISSION_DENIED", 429: "RESOURCE_EXHAUSTED"}[status]
		body = map[string]any{"error": map[string]any{"code": status, "message": msg, "status": s}}
	default:
		body = map[string]any{"error": map[string]any{"message": msg, "type": typ, "code": code}}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("X-Should-Retry", strconv.FormatBool(shouldRetry))
	if retryAfter > 0 {
		h.Set("Retry-After", strconv.Itoa(retryAfter))
	}
	return okEnvelope(map[string]any{
		"Terminate":       true,
		"StatusCode":      status,
		"ResponseHeaders": h,
		"ResponseBody":    raw,
	})
}

func complete(body []byte) ([]byte, error) {
	var c struct{ RequestID string }
	if err := json.Unmarshal(body, &c); err != nil {
		return nil, err
	}
	st.Lock()
	delete(st.active, c.RequestID)
	st.Unlock()
	return okEnvelope(struct{}{})
}

// ---------- usage ----------

type usageRecord struct {
	RequestID     string
	Provider      string
	Model         string
	Alias         string
	ResponseModel string
	APIKey        string
	RequestedAt   time.Time
	Detail        struct {
		InputTokens         int64
		OutputTokens        int64
		CachedTokens        int64
		CacheReadTokens     int64
		CacheCreationTokens int64
		TotalTokens         int64
	}
}

func handleUsage(body []byte) ([]byte, error) {
	var r usageRecord
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	now := time.Now()
	st.Lock()
	defer st.Unlock()
	u := st.byPrincipl[r.APIKey]
	if u == nil || st.led == nil || st.cfg == nil {
		return okEnvelope(struct{}{})
	}
	if r.RequestID != "" {
		for id, t := range st.seenUsage {
			if now.Sub(t) > usageDedupeTTL {
				delete(st.seenUsage, id)
			}
		}
		if _, dup := st.seenUsage[r.RequestID]; dup {
			return okEnvelope(struct{}{})
		}
		st.seenUsage[r.RequestID] = now
	}
	model := firstNonEmpty(r.Model, r.ResponseModel, r.Alias)
	in, out, cr, cw := splitTokens(r.Provider, r.Detail.InputTokens, r.Detail.OutputTokens,
		r.Detail.CachedTokens, r.Detail.CacheReadTokens, r.Detail.CacheCreationTokens, r.Detail.TotalTokens)
	if in+out+cr+cw == 0 {
		return okEnvelope(struct{}{})
	}
	p, _ := priceFor(st.cfg, model)
	cost := (float64(in)*p.Input + float64(out)*p.Output + float64(cr)*p.CacheRead + float64(cw)*p.CacheWrite) / 1e6
	e := event{T: now.UnixMilli(), User: u.Name, Model: model, Cost: cost, In: in, Out: out, CR: cr, CW: cw}
	if err := st.led.add(e, now); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	return okEnvelope(struct{}{})
}

// splitTokens returns uncached input, output, cache reads and cache writes.
// Anthropic reports input without cache tokens and a total that adds them;
// OpenAI-style APIs count cached tokens inside input.
func splitTokens(provider string, input, output, cached, cacheRead, cacheWrite, total int64) (int64, int64, int64, int64) {
	if cacheRead == 0 && cacheWrite == 0 && cached > 0 {
		cacheRead = cached
	}
	cache := cacheRead + cacheWrite
	separate := false
	switch {
	case cache == 0:
		separate = true
	case total > 0:
		separate = total >= input+output+cache
	default:
		p := strings.ToLower(provider)
		separate = strings.Contains(p, "claude") || strings.Contains(p, "anthropic")
	}
	if !separate {
		input = max(input-cache, 0)
	}
	return input, output, cacheRead, cacheWrite
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return "unknown"
}

// ---------- usage reports ----------

type report struct {
	AsOfMS        int64     `json:"as_of_ms"`
	Costs15m      []float64 `json:"costs_15m"`
	SeriesEnd     int64     `json:"series_end_ms"`
	BucketSeconds int       `json:"bucket_seconds"`
	Series        []bucket  `json:"series"`
	Name          string    `json:"name"`
	Disabled      bool      `json:"disabled,omitempty"`
	Spend5h       float64   `json:"spend_5h"`
	Limit5h       float64   `json:"limit_5h"`
	Spend7d       float64   `json:"spend_7d"`
	Limit7d       float64   `json:"limit_7d"`
	Requests5h    int       `json:"requests_5h"`
	Requests7d    int       `json:"requests_7d"`
	Running       int       `json:"running"`
	MaxConcurrent int       `json:"max_concurrent"`
	RPM           int       `json:"rpm"`
	Models        []string  `json:"models,omitempty"`
	Blocked       string    `json:"blocked_until,omitempty"`

	DollarsPerHour float64 `json:"dollars_per_hour"`
	Projected5hMS  int64   `json:"projected_5h_ms,omitempty"`
}

// reportFor needs st locked.
func reportFor(u *user, now time.Time) report {
	r := report{Name: u.Name, Disabled: u.Disabled, Limit5h: u.Limit5h, Limit7d: u.Limit7d,
		MaxConcurrent: u.MaxConcurrent, RPM: u.RPM, Models: u.Models}
	if st.led != nil {
		r.AsOfMS = now.UnixMilli()
		r.Costs15m = st.led.costs15m(u.Name, now)
		r.SeriesEnd = seriesEnd(now)
		r.BucketSeconds = int(bucketWidth / time.Second)
		r.Series = st.led.series(u.Name, now)
		r.Spend5h, r.Requests5h = st.led.spend(u.Name, window5h, now)
		r.Spend7d, r.Requests7d = st.led.spend(u.Name, window7d, now)
		var until time.Time
		if u.Limit5h > 0 && r.Spend5h >= u.Limit5h {
			until = st.led.freesUpAt(u.Name, window5h, u.Limit5h, now)
		}
		if u.Limit7d > 0 && r.Spend7d >= u.Limit7d {
			if t := st.led.freesUpAt(u.Name, window7d, u.Limit7d, now); t.After(until) {
				until = t
			}
		}
		if !until.IsZero() {
			r.Blocked = until.Format(time.RFC3339)
		} else if !u.Disabled {
			r.DollarsPerHour = st.led.hourlyRate(u.Name, now)
			r.Projected5hMS = st.led.projected5h(u.Name, now, r.Spend5h, u.Limit5h, r.DollarsPerHour)
		}
	}
	r.Spend5h = math.Round(r.Spend5h*100) / 100
	r.Spend7d = math.Round(r.Spend7d*100) / 100
	for _, a := range st.active {
		if a.user == u.Name {
			r.Running++
		}
	}
	return r
}

func registerManagement() ([]byte, error) {
	return okEnvelope(map[string]any{
		"routes": []map[string]string{
			{"Method": "GET", "Path": "fairshare/usage", "Description": "Every team member's usage and limits."},
		},
		// Resource routes are public, so the only one is the page itself, the
		// same bytes for every request. The data it shows comes from key-checked
		// routes: /v0/management/fairshare/usage and GET /v1/models.
		"resources": []map[string]string{
			{"Path": "usage", "Menu": "Fair Share", "Description": "Usage page. Teammates sign in with their key, admins with the management key."},
		},
	})
}

type mgmtRequest struct {
	Method  string
	Path    string
	Headers http.Header
	Query   url.Values
}

func handleManagement(body []byte) ([]byte, error) {
	var req mgmtRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	now := time.Now()
	path := strings.TrimRight(req.Path, "/")
	switch {
	case strings.HasPrefix(path, "/v0/management/") && strings.HasSuffix(path, "/fairshare/usage"):
		// The core checked the management key before calling us.
		st.Lock()
		out := struct {
			Users  []report    `json:"users"`
			Prices priceStatus `json:"prices"`
		}{Users: []report{}}
		if st.cfg != nil {
			for _, u := range st.cfg.users {
				out.Users = append(out.Users, reportFor(u, now))
			}
		}
		out.Prices = priceReport(now)
		st.Unlock()
		sort.Slice(out.Users, func(i, j int) bool { return out.Users[i].Spend7d > out.Users[j].Spend7d })
		return jsonResponse(http.StatusOK, out)
	case strings.HasSuffix(path, "/plugins/"+pluginID+"/usage"):
		h := http.Header{}
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'")
		h.Set("Cache-Control", "no-store")
		return okEnvelope(map[string]any{"StatusCode": http.StatusOK, "Headers": h, "Body": usagePageHTML})
	}
	return jsonResponse(http.StatusNotFound, map[string]string{"error": "not found"})
}

func jsonResponse(status int, v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	return okEnvelope(map[string]any{"StatusCode": status, "Headers": h, "Body": raw})
}
