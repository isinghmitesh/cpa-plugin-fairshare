package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const devFixture = `{
  "anthropic": {"models": {
    "claude-opus-5-5": {"cost": {"input": 4, "output": 20, "cache_read": 0.2, "cache_write": 5}},
    "claude-preview": {"name": "no cost listed"}
  }},
  "openai": {"models": {
    "gpt-6.2-sol": {"cost": {"input": 2, "output": 10, "cache_read": 0.1,
      "tiers": [{"input": 4, "output": 15, "tier": {"type": "context", "size": 272000}}]}},
    "bad-model": {"cost": {"input": -1, "output": 1}}
  }},
  "google": {"models": {"gemini-4-hydrogen": {"cost": {"input": 1.5, "output": 7.5, "cache_read": 0.075}}}},
  "minimax": {"models": {"MiniMax-M3": {"cost": {"input": 0.3, "output": 1.2, "cache_read": 0.06}}}},
  "cheap-reseller": {"models": {
    "claude-opus-5-5": {"cost": {"input": 1, "output": 2}},
    "reseller-only": {"cost": {"input": 9, "output": 9}}
  }}
}`

func TestParseModelsDev(t *testing.T) {
	got, err := parseModelsDev([]byte(devFixture))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Price{
		"claude-opus-5-5":   {"claude-opus-5-5", 4, 20, 0.2, 5},
		"gpt-6.2-sol":       {"gpt-6.2-sol", 2, 10, 0.1, 2}, // no cache_write: input price
		"gemini-4-hydrogen": {"gemini-4-hydrogen", 1.5, 7.5, 0.075, 1.5},
		"minimax-m3":        {"minimax-m3", 0.3, 1.2, 0.06, 0.3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if _, err := parseModelsDev([]byte(`{"cheap-reseller": {"models": {"x": {"cost": {"input": 1, "output": 1}}}}}`)); err == nil {
		t.Fatal("expected an error without first-party prices")
	}
	if _, err := parseModelsDev([]byte(`<html>`)); err == nil {
		t.Fatal("expected an error for a page that is not JSON")
	}
}

func TestModelKeys(t *testing.T) {
	for in, want := range map[string][]string{
		"claude-opus-5-5":                {"claude-opus-5-5"},
		"gemini-4-hydrogen-high":         {"gemini-4-hydrogen-high", "gemini-4-hydrogen"},
		"gemini-3.8-flash-tiered":        {"gemini-3.8-flash-tiered", "gemini-3.8-flash"},
		"openai/gpt-6.2-sol":             {"openai/gpt-6.2-sol", "gpt-6.2-sol"},
		"gemini-4-hydrogen-thinking-low": {"gemini-4-hydrogen-thinking-low", "gemini-4-hydrogen-thinking", "gemini-4-hydrogen"},
		"-high":                          {"-high"},
	} {
		if got := modelKeys(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", in, got, want)
		}
	}
}

func TestPriceOrder(t *testing.T) {
	setup(t, `prices:
  - match: "claude-opus-5-5"
    input: 100
    output: 100
`)
	book.Lock()
	book.dev = map[string]Price{
		"claude-opus-5-5":   {"claude-opus-5-5", 4, 20, 0.2, 5},
		"gpt-6.2-sol":       {"gpt-6.2-sol", 2, 10, 0.1, 2},
		"gemini-4-hydrogen": {"gemini-4-hydrogen", 1.5, 7.5, 0.075, 1.5},
		"minimax-m3":        {"minimax-m3", 0.3, 1.2, 0.06, 0.3},
	}
	// The app sets only the output price for gpt-6.2-sol.
	book.app = map[string]appRow{"gpt-6.2-sol": {Price: Price{Output: 12}, hasOut: true}}
	book.Unlock()
	for model, want := range map[string]struct {
		p   Price
		src string
	}{
		"claude-opus-5-5":        {Price{"claude-opus-5-5", 100, 100, 0, 0}, srcConfig},
		"gpt-6.2-sol":            {Price{"gpt-6.2-sol", 2, 12, 0.1, 2}, srcApp},
		"gemini-4-hydrogen-high": {Price{"gemini-4-hydrogen", 1.5, 7.5, 0.075, 1.5}, srcModelsDev},
		"MiniMax-M3":             {Price{"minimax-m3", 0.3, 1.2, 0.06, 0.3}, srcModelsDev},
		"claude-sonnet-9":        {defaultPrices[3], srcBuiltIn},
		"brand-new-model":        {defaultPrices[len(defaultPrices)-1], srcFallback},
	} {
		p, src := priceFor(st.cfg, model)
		if p != want.p || src != want.src {
			t.Errorf("%s: got %+v from %s, want %+v from %s", model, p, src, want.p, want.src)
		}
	}
	if !unpriced.Load() {
		t.Error("a model with no price should ask for an early models.dev download")
	}
}

func TestUsageUsesSyncedPricesAndReportsThem(t *testing.T) {
	setup(t, "")
	book.Lock()
	book.dev = map[string]Price{"claude-opus-5-5": {"claude-opus-5-5", 4, 20, 0.2, 5}}
	book.devAt = time.UnixMilli(1700002800000)
	book.Unlock()
	usage(t, "fairshare:alice", "a1", "claude-opus-5-5", 100_000, 10_000) // 0.4 + 0.2
	usage(t, "fairshare:alice", "a2", "claude-opus-5-5", 100_000, 10_000)
	usage(t, "fairshare:bob", "b1", "mystery-model", 1_000_000, 0) // fallback: $1
	r := call(t, "management.handle", map[string]any{"Path": "/v0/management/fairshare/usage", "Method": "GET"})
	var out struct {
		Users  []report
		Prices priceStatus
	}
	raw, err := base64.StdEncoding.DecodeString(r["Body"].(string))
	if err != nil || json.Unmarshal(raw, &out) != nil {
		t.Fatalf("bad body: %v %s", err, raw)
	}
	spend := map[string]float64{}
	for _, u := range out.Users {
		spend[u.Name] = u.Spend5h
	}
	if spend["alice"] != 1.2 || spend["bob"] != 1 {
		t.Fatalf("spend %v", spend)
	}
	want := []modelPrice{
		{Model: "claude-opus-5-5", Source: srcModelsDev, Input: 4, Output: 20, CacheRead: 0.2, CacheWrite: 5, Requests7d: 2},
		{Model: "mystery-model", Source: srcFallback, Input: 1, Output: 5, CacheRead: 0.1, CacheWrite: 1.25, Requests7d: 1},
	}
	if !reflect.DeepEqual(out.Prices.Models, want) {
		t.Fatalf("prices %+v", out.Prices.Models)
	}
	if out.Prices.ModelsDev.Enabled || out.Prices.ModelsDev.Models != 1 || out.Prices.ModelsDev.SyncedAt == "" || out.Prices.App.Enabled {
		t.Fatalf("status %+v", out.Prices)
	}
}

func TestModelsDevSyncAndCache(t *testing.T) {
	setup(t, "")
	var hits, fail atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if !strings.HasPrefix(r.UserAgent(), "fairshare/") {
			t.Errorf("user agent %q", r.UserAgent())
		}
		if fail.Load() == 1 {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		w.Write([]byte(devFixture))
	}))
	defer srv.Close()
	old := modelsDevURL
	modelsDevURL = srv.URL
	defer func() { modelsDevURL = old }()

	cache := filepath.Join(t.TempDir(), "models-dev-prices.json")
	syncer.Lock()
	syncer.set = priceSettings{sync: true, cacheFile: cache}
	syncer.Unlock()
	now := time.UnixMilli(1700002800000)
	ctx := context.Background()

	refreshPrices(ctx, now)
	if hits.Load() != 1 || len(book.dev) != 4 || !book.devAt.Equal(now) {
		t.Fatalf("first sync: hits %d, %d prices", hits.Load(), len(book.dev))
	}
	if fi, err := os.Stat(cache); err != nil || fi.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Fatalf("cache file: %v %v", fi, err)
	}
	// Not due again until a day has passed.
	refreshPrices(ctx, now.Add(23*time.Hour))
	if hits.Load() != 1 {
		t.Fatal("downloaded again within a day")
	}
	// A failed download keeps the old prices and retries after an hour.
	fail.Store(1)
	refreshPrices(ctx, now.Add(24*time.Hour))
	if hits.Load() != 2 || book.devErr == "" || len(book.dev) != 4 {
		t.Fatalf("failure: hits %d, err %q, %d prices", hits.Load(), book.devErr, len(book.dev))
	}
	refreshPrices(ctx, now.Add(24*time.Hour+30*time.Minute))
	if hits.Load() != 2 {
		t.Fatal("retried within an hour")
	}
	fail.Store(0)
	refreshPrices(ctx, now.Add(25*time.Hour))
	if hits.Load() != 3 || book.devErr != "" {
		t.Fatalf("retry: hits %d, err %q", hits.Load(), book.devErr)
	}
	// An unpriced model asks for a download an hour after the last one.
	unpriced.Store(true)
	refreshPrices(ctx, now.Add(25*time.Hour+59*time.Minute))
	if hits.Load() != 3 {
		t.Fatal("unpriced model downloaded within an hour")
	}
	refreshPrices(ctx, now.Add(26*time.Hour))
	if hits.Load() != 4 || unpriced.Load() {
		t.Fatalf("unpriced model: hits %d", hits.Load())
	}

	// A new process starts from the cache, then downloads.
	resetPrices()
	prices, at, err := loadDevCache(cache)
	if err != nil || len(prices) != 4 || !at.Equal(now.Add(26*time.Hour)) || prices["claude-opus-5-5"] != (Price{"claude-opus-5-5", 4, 20, 0.2, 5}) {
		t.Fatalf("cache: %v %v %v", prices, at, err)
	}
}

const appSchema = `CREATE TABLE model_prices (
	model TEXT PRIMARY KEY NOT NULL,
	prompt_per_1m REAL NOT NULL DEFAULT 0,
	completion_per_1m REAL NOT NULL DEFAULT 0,
	cache_per_1m REAL NOT NULL DEFAULT 0,
	cache_read_per_1m REAL NOT NULL DEFAULT 0,
	cache_creation_per_1m REAL NOT NULL DEFAULT 0,
	prompt_configured INTEGER NOT NULL DEFAULT 0,
	completion_configured INTEGER NOT NULL DEFAULT 0,
	cache_read_configured INTEGER NOT NULL DEFAULT 0,
	cache_creation_configured INTEGER NOT NULL DEFAULT 0,
	source TEXT NOT NULL DEFAULT '',
	source_model_id TEXT NOT NULL DEFAULT '',
	updated_at_ms INTEGER NOT NULL DEFAULT 0)`

func makeAppDB(t *testing.T, statements ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "usage.db")
	db, err := sqliteOpen(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()
	for _, s := range append([]string{"PRAGMA journal_mode=WAL"}, statements...) {
		if err := db.exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return path
}

func TestReadAppPrices(t *testing.T) {
	path := makeAppDB(t, appSchema,
		`INSERT INTO model_prices VALUES ('Claude-Opus-5-5', 4, 20, 0, 0.2, 5, 1, 1, 1, 1, 'models.dev', 'anthropic/claude-opus-5-5', 1)`,
		`INSERT INTO model_prices (model, completion_per_1m, completion_configured) VALUES ('gpt-6.2-sol', 12, 1)`,
		`INSERT INTO model_prices (model, cache_read_per_1m, cache_read_configured) VALUES ('free-cache', 0, 1)`,
		`INSERT INTO model_prices (model) VALUES ('nothing-set')`)
	before, _ := os.ReadFile(path)
	rows, err := readAppPrices(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]appRow{
		"claude-opus-5-5": {Price{"claude-opus-5-5", 4, 20, 0.2, 5}, true, true, true, true},
		"gpt-6.2-sol":     {Price{"gpt-6.2-sol", 0, 12, 0, 0}, false, true, false, false},
		"free-cache":      {Price{"free-cache", 0, 0, 0, 0}, false, false, true, false},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %+v", rows)
	}
	if after, _ := os.ReadFile(path); string(before) != string(after) {
		t.Fatal("reading changed the database file")
	}

	changed := makeAppDB(t, `CREATE TABLE model_prices (model TEXT, prompt REAL)`)
	if _, err := readAppPrices(changed); err == nil || !strings.Contains(err.Error(), "may have changed") {
		t.Fatalf("expected a changed-table error, got %v", err)
	}
}

func TestRefreshReadsAppTable(t *testing.T) {
	setup(t, "")
	path := makeAppDB(t, appSchema,
		`INSERT INTO model_prices (model, completion_per_1m, completion_configured) VALUES ('claude-opus-5-5', 30, 1)`)
	syncer.Lock()
	syncer.set = priceSettings{appDB: path}
	syncer.Unlock()
	book.Lock()
	book.dev = map[string]Price{"claude-opus-5-5": {"claude-opus-5-5", 4, 20, 0.2, 5}}
	book.Unlock()
	refreshPrices(context.Background(), time.Now())
	if p, src := priceFor(st.cfg, "claude-opus-5-5"); p != (Price{"claude-opus-5-5", 4, 30, 0.2, 5}) || src != srcApp {
		t.Fatalf("got %+v from %s", p, src)
	}
	// A broken table keeps the last good rows and reports the error.
	db, err := sqliteOpen(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.exec(`ALTER TABLE model_prices RENAME TO old_prices`); err != nil {
		t.Fatal(err)
	}
	db.close()
	refreshPrices(context.Background(), time.Now())
	if p, _ := priceFor(st.cfg, "claude-opus-5-5"); p.Output != 30 || book.appErr == "" || !book.appFound {
		t.Fatalf("after break: %+v, err %q", p, book.appErr)
	}
	// No app database: nothing found, no error.
	syncer.Lock()
	syncer.set = priceSettings{appDB: filepath.Join(t.TempDir(), "missing.db")}
	syncer.Unlock()
	refreshPrices(context.Background(), time.Now())
	if book.appFound || book.appErr != "" || book.app != nil {
		t.Fatalf("missing app database: found %v, err %q", book.appFound, book.appErr)
	}
}

func TestPriceConfig(t *testing.T) {
	dir := t.TempDir()
	data := "data_file: " + filepath.Join(dir, "usage.jsonl")
	p, err := parseConfig([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if !p.pricing.sync || p.pricing.appDB != defaultAppDB() || p.pricing.cacheFile != filepath.Join(dir, "models-dev-prices.json") {
		t.Fatalf("defaults: %+v", p.pricing)
	}
	p, err = parseConfig([]byte(data + "\nprice_sync: false\napp_prices_db: OFF"))
	if err != nil || p.pricing.sync || p.pricing.appDB != "" {
		t.Fatalf("off: %+v %v", p.pricing, err)
	}
	if _, err := parseConfig([]byte("app_prices_db: relative/usage.db")); err == nil || !strings.Contains(err.Error(), "app_prices_db") {
		t.Fatalf("expected a path error, got %v", err)
	}
}
