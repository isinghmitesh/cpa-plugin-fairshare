package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A model's price comes from the first of these that has it:
//  1. prices in this plugin's config;
//  2. EasyCLIProxyAPI's model_prices table, read-only, reread every 5 minutes;
//  3. models.dev, downloaded each time the plugin starts (so after every app
//     update), once a day, and soon after a request for an unpriced model;
//  4. the built-in table, ending in a catch-all.
// A row in the app's table may set only some prices. The rest come from the
// next source down.

const (
	srcConfig    = "config"
	srcApp       = "app"
	srcModelsDev = "models.dev"
	srcBuiltIn   = "built-in"
	srcFallback  = "fallback"

	appReadEvery   = 5 * time.Minute
	devSyncEvery   = 24 * time.Hour
	devRetryAfter  = time.Hour // after a failure, or for an unpriced model
	devMaxDownload = 64 << 20
)

var modelsDevURL = "https://models.dev/api.json"

// firstParty are the model makers whose own list prices count. Resellers on
// models.dev charge their own prices for the same models.
var firstParty = []string{"anthropic", "openai", "google", "xai", "deepseek", "minimax", "moonshotai", "zai", "mistral"}

// effortSuffixes are added by some providers, for example
// gemini-4-hydrogen-high, and are not part of the priced model id.
var effortSuffixes = []string{"-thinking", "-xhigh", "-high", "-medium", "-low", "-minimal", "-max", "-tiered"}

// appRow is one row of the app's table. has* is false for prices the row
// leaves unset.
type appRow struct {
	Price
	hasIn, hasOut, hasRead, hasWrite bool
}

var book struct {
	sync.RWMutex
	app       map[string]appRow
	appFound  bool
	appReadAt time.Time
	appErr    string
	dev       map[string]Price
	devAt     time.Time // when the models.dev prices in use were downloaded
	devTried  time.Time // last download attempt in this process
	devErr    string
}

// unpriced is set when a request needed the catch-all price.
var unpriced atomic.Bool

// priceFor returns the price per million tokens for model and where it came from.
func priceFor(cfg *parsedConfig, model string) (Price, string) {
	m := strings.ToLower(strings.TrimSpace(model))
	if cfg != nil {
		for _, pr := range cfg.prices {
			if glob(pr.Match, m) {
				return pr, srcConfig
			}
		}
	}
	p, src := lookupPrice(m)
	// Kick after unlocking book: startPriceSync takes syncer, then book.
	if src == srcFallback && !unpriced.Swap(true) {
		kickPriceSync()
	}
	return p, src
}

func lookupPrice(m string) (Price, string) {
	keys := modelKeys(m)
	book.RLock()
	defer book.RUnlock()
	p, src := Price{}, ""
	for _, k := range keys {
		if dp, ok := book.dev[k]; ok {
			p, src = dp, srcModelsDev
			break
		}
	}
	if src == "" {
		p, src = builtInPrice(m)
	}
	for _, k := range keys {
		if row, ok := book.app[k]; ok {
			return row.over(p), srcApp
		}
	}
	return p, src
}

func builtInPrice(m string) (Price, string) {
	for _, pr := range defaultPrices[:len(defaultPrices)-1] {
		if glob(pr.Match, m) {
			return pr, srcBuiltIn
		}
	}
	return defaultPrices[len(defaultPrices)-1], srcFallback
}

// modelKeys lists the names to look a model up by: as given, without a
// provider/ prefix, and without up to two effort suffixes.
func modelKeys(m string) []string {
	keys := []string{m}
	if i := strings.LastIndex(m, "/"); i >= 0 && i < len(m)-1 {
		m = m[i+1:]
		keys = append(keys, m)
	}
	for range 2 {
		cut := false
		for _, s := range effortSuffixes {
			if strings.HasSuffix(m, s) && len(m) > len(s) {
				m = strings.TrimSuffix(m, s)
				keys = append(keys, m)
				cut = true
				break
			}
		}
		if !cut {
			break
		}
	}
	return keys
}

func (r appRow) over(p Price) Price {
	if r.hasIn {
		p.Input = r.Input
	}
	if r.hasOut {
		p.Output = r.Output
	}
	if r.hasRead {
		p.CacheRead = r.CacheRead
	}
	if r.hasWrite {
		p.CacheWrite = r.CacheWrite
	}
	return p
}

// ---------- models.dev ----------

type devCost struct {
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
}

// parseModelsDev keeps first-party prices by lower-case model id. A missing
// cache price counts as the input price. Long-context tiers are ignored.
func parseModelsDev(raw []byte) (map[string]Price, error) {
	var doc map[string]struct {
		Models map[string]struct {
			Cost *devCost `json:"cost"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("models.dev: %w", err)
	}
	out := map[string]Price{}
	for _, prov := range firstParty {
		for id, m := range doc[prov].Models {
			c, k := m.Cost, strings.ToLower(id)
			if _, seen := out[k]; seen || c == nil || c.Input == nil || c.Output == nil || *c.Input < 0 || *c.Output < 0 {
				continue
			}
			p := Price{Match: k, Input: *c.Input, Output: *c.Output, CacheRead: *c.Input, CacheWrite: *c.Input}
			if c.CacheRead != nil && *c.CacheRead >= 0 {
				p.CacheRead = *c.CacheRead
			}
			if c.CacheWrite != nil && *c.CacheWrite >= 0 {
				p.CacheWrite = *c.CacheWrite
			}
			out[k] = p
		}
	}
	if len(out) == 0 {
		return nil, errors.New("models.dev: no prices from known model makers")
	}
	return out, nil
}

var priceClient = &http.Client{Timeout: 2 * time.Minute}

// fetchModelsDev downloads the public price list. The request carries no
// usage data.
func fetchModelsDev(ctx context.Context) (map[string]Price, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsDevURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "fairshare/"+pluginVersion)
	resp, err := priceClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("models.dev: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("models.dev: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, devMaxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("models.dev: %w", err)
	}
	if len(raw) > devMaxDownload {
		return nil, errors.New("models.dev: price list is larger than 64 MB")
	}
	return parseModelsDev(raw)
}

// devCache keeps the last download next to the usage file, so prices hold
// across restarts without a network.
type devCache struct {
	FetchedMS int64                 `json:"fetched_ms"`
	Prices    map[string][4]float64 `json:"prices"`
}

func saveDevCache(path string, at time.Time, prices map[string]Price) error {
	c := devCache{FetchedMS: at.UnixMilli(), Prices: make(map[string][4]float64, len(prices))}
	for k, p := range prices {
		c.Prices[k] = [4]float64{p.Input, p.Output, p.CacheRead, p.CacheWrite}
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadDevCache(path string) (map[string]Price, time.Time, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	var c devCache
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, time.Time{}, err
	}
	out := make(map[string]Price, len(c.Prices))
	for k, v := range c.Prices {
		out[k] = Price{Match: k, Input: v[0], Output: v[1], CacheRead: v[2], CacheWrite: v[3]}
	}
	return out, time.UnixMilli(c.FetchedMS), nil
}

// ---------- the app's table ----------

// defaultAppDB is where EasyCLIProxyAPI keeps usage.db on each system.
func defaultAppDB() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "com.cpa.gui", "usage-records", "usage.db")
	case "windows":
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "com.cpa.gui", "usage-records", "usage.db")
		}
		return filepath.Join(home, "AppData", "Roaming", "com.cpa.gui", "usage-records", "usage.db")
	default:
		d := os.Getenv("XDG_DATA_HOME")
		if d == "" {
			d = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(d, "com.cpa.gui", "usage-records", "usage.db")
	}
}

const appPriceQuery = `SELECT model, prompt_per_1m, completion_per_1m, cache_read_per_1m, cache_creation_per_1m,
	prompt_configured, completion_configured, cache_read_configured, cache_creation_configured FROM model_prices`

// readAppPrices reads the app's table without changing the database.
func readAppPrices(path string) (map[string]appRow, error) {
	db, err := sqliteOpen(path, false)
	if err != nil {
		return nil, err
	}
	defer db.close()
	rows := map[string]appRow{}
	err = db.query(appPriceQuery, func(r sqliteRows) {
		m := strings.ToLower(strings.TrimSpace(r.text(0)))
		if m == "" {
			return
		}
		row := appRow{Price: Price{Match: m, Input: r.float(1), Output: r.float(2), CacheRead: r.float(3), CacheWrite: r.float(4)}}
		row.hasIn = r.float(5) != 0 || row.Input > 0
		row.hasOut = r.float(6) != 0 || row.Output > 0
		row.hasRead = r.float(7) != 0 || row.CacheRead > 0
		row.hasWrite = r.float(8) != 0 || row.CacheWrite > 0
		if row.hasIn || row.hasOut || row.hasRead || row.hasWrite {
			rows[m] = row
		}
	})
	if err != nil {
		return nil, fmt.Errorf("EasyCLIProxyAPI's price table could not be read, it may have changed in an app update: %w", err)
	}
	return rows, nil
}

// ---------- background refresh ----------

type priceSettings struct {
	sync      bool   // download models.dev
	appDB     string // "" when off
	cacheFile string
}

var syncer struct {
	sync.Mutex
	set     priceSettings
	running bool
	stop    context.CancelFunc
	kick    chan struct{}
	done    chan struct{}
}

// startPriceSync is called on every configure. The first call in a process
// loads the cached prices and starts the refresh loop, which downloads
// models.dev right away.
func startPriceSync(s priceSettings) {
	syncer.Lock()
	defer syncer.Unlock()
	changed := syncer.set != s
	syncer.set = s
	if !syncer.running {
		if prices, at, err := loadDevCache(s.cacheFile); err == nil && len(prices) > 0 {
			book.Lock()
			book.dev, book.devAt = prices, at
			book.Unlock()
		}
		ctx, cancel := context.WithCancel(context.Background())
		syncer.running, syncer.stop = true, cancel
		syncer.kick, syncer.done = make(chan struct{}, 1), make(chan struct{})
		go priceLoop(ctx, syncer.kick, syncer.done)
		return
	}
	if changed {
		select {
		case syncer.kick <- struct{}{}:
		default:
		}
	}
}

func stopPriceSync() {
	syncer.Lock()
	if !syncer.running {
		syncer.Unlock()
		return
	}
	syncer.running = false
	syncer.stop()
	done := syncer.done
	syncer.Unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

func kickPriceSync() {
	syncer.Lock()
	k := syncer.kick
	syncer.Unlock()
	if k != nil {
		select {
		case k <- struct{}{}:
		default:
		}
	}
}

func priceLoop(ctx context.Context, kick <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	tick := time.NewTicker(appReadEvery)
	defer tick.Stop()
	for {
		refreshPrices(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-kick:
		case <-tick.C:
		}
	}
}

func refreshPrices(ctx context.Context, now time.Time) {
	syncer.Lock()
	s := syncer.set
	syncer.Unlock()

	var rows map[string]appRow
	var appErr string
	found := false
	if s.appDB != "" {
		if _, err := os.Stat(s.appDB); err == nil {
			found = true
			var err error
			if rows, err = readAppPrices(s.appDB); err != nil {
				appErr = err.Error()
			}
		}
	}
	book.Lock()
	if appErr == "" {
		book.app = rows
	}
	book.appFound, book.appErr, book.appReadAt = found, appErr, now
	due := s.sync && (book.devTried.IsZero() ||
		now.Sub(book.devTried) >= devSyncEvery ||
		(book.devErr != "" || unpriced.Load()) && now.Sub(book.devTried) >= devRetryAfter)
	if due {
		book.devTried = now
	}
	book.Unlock()
	if !due {
		return
	}
	unpriced.Store(false)
	prices, err := fetchModelsDev(ctx)
	book.Lock()
	if err != nil {
		book.devErr = err.Error()
	} else {
		book.dev, book.devAt, book.devErr = prices, now, ""
	}
	book.Unlock()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fairshare:", err)
		return
	}
	if err := saveDevCache(s.cacheFile, now, prices); err != nil {
		fmt.Fprintln(os.Stderr, "fairshare: saving models.dev prices:", err)
	}
}

// ---------- report ----------

type priceStatus struct {
	ModelsDev struct {
		Enabled  bool   `json:"enabled"`
		SyncedAt string `json:"synced_at,omitempty"`
		Models   int    `json:"models"`
		Error    string `json:"error,omitempty"`
	} `json:"models_dev"`
	App struct {
		Enabled bool   `json:"enabled"`
		Found   bool   `json:"found"`
		Models  int    `json:"models"`
		ReadAt  string `json:"read_at,omitempty"`
		Error   string `json:"error,omitempty"`
	} `json:"app"`
	Models []modelPrice `json:"models"`
}

type modelPrice struct {
	Model      string  `json:"model"`
	Source     string  `json:"source"`
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	Requests7d int     `json:"requests_7d"`
}

// priceReport needs st locked. It lists the models people used in the last
// 7 days, busiest first, with the price that applies now.
func priceReport(now time.Time) priceStatus {
	var out priceStatus
	syncer.Lock()
	s := syncer.set
	syncer.Unlock()
	used := map[string]int{}
	if st.led != nil {
		used = st.led.models(window7d, now)
	}
	out.Models = []modelPrice{}
	for m, n := range used {
		p, src := priceFor(st.cfg, m)
		out.Models = append(out.Models, modelPrice{Model: m, Source: src, Input: p.Input, Output: p.Output,
			CacheRead: p.CacheRead, CacheWrite: p.CacheWrite, Requests7d: n})
	}
	sort.Slice(out.Models, func(i, j int) bool {
		a, b := out.Models[i], out.Models[j]
		return a.Requests7d > b.Requests7d || a.Requests7d == b.Requests7d && a.Model < b.Model
	})
	book.RLock()
	defer book.RUnlock()
	out.ModelsDev.Enabled, out.ModelsDev.Models, out.ModelsDev.Error = s.sync, len(book.dev), book.devErr
	if !book.devAt.IsZero() {
		out.ModelsDev.SyncedAt = book.devAt.Format(time.RFC3339)
	}
	out.App.Enabled, out.App.Found, out.App.Models, out.App.Error = s.appDB != "", book.appFound, len(book.app), book.appErr
	if !book.appReadAt.IsZero() {
		out.App.ReadAt = book.appReadAt.Format(time.RFC3339)
	}
	return out
}
