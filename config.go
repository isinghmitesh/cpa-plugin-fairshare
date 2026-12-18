package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is plugins.configs.fairshare in the core's config.yaml.
// Limits are US dollars at API list prices. 0 means no limit.
type Config struct {
	DataFile      string     `yaml:"data_file"`
	Limit5h       float64    `yaml:"limit_5h"`
	Limit7d       float64    `yaml:"limit_7d"`
	MaxConcurrent int        `yaml:"max_concurrent"`
	RPM           int        `yaml:"rpm"`
	Users         []UserConf `yaml:"users"`
	Prices        []Price    `yaml:"prices"`
	// PublicURL is the address teammates use to reach the proxy.
	// The usage page puts it in the setup lines for a new person.
	PublicURL string `yaml:"public_url"`
	// AgyModel is the default model label setup.sh gives the Antigravity CLI,
	// for example "Gemini 4 Hydrogen (High)". Empty leaves agy's own default.
	AgyModel string `yaml:"agy_model"`
	// AgyModels are pool model IDs setup.sh adds to agy as custom models.
	AgyModels []string `yaml:"agy_models"`
	// PriceSync downloads model prices from models.dev. Unset means on.
	PriceSync *bool `yaml:"price_sync"`
	// AppPricesDB is EasyCLIProxyAPI's usage.db, read for its model_prices
	// table. Empty means the app's usual place. "off" skips it.
	AppPricesDB string `yaml:"app_prices_db"`
}

// UserConf is one person. Unset limits use the plugin-wide value.
type UserConf struct {
	Name          string   `yaml:"name"`
	Key           string   `yaml:"key"`
	Limit5h       *float64 `yaml:"limit_5h"`
	Limit7d       *float64 `yaml:"limit_7d"`
	MaxConcurrent *int     `yaml:"max_concurrent"`
	RPM           *int     `yaml:"rpm"`
	Models        []string `yaml:"models"`
	Disabled      bool     `yaml:"disabled"`
}

// Price is US dollars per million tokens for models matching a glob.
type Price struct {
	Match      string  `yaml:"match"`
	Input      float64 `yaml:"input"`
	Output     float64 `yaml:"output"`
	CacheRead  float64 `yaml:"cache_read"`
	CacheWrite float64 `yaml:"cache_write"`
}

// defaultPrices is used when no other source has a model. First match wins.
// The last entry catches every other model.
var defaultPrices = []Price{
	{"claude-fable*", 8, 40, 0.40, 10},
	{"claude-opus-5-5*", 4, 20, 0.20, 5},
	{"claude-opus*", 5, 25, 0.50, 6.25},
	{"claude-sonnet*", 2, 10, 0.10, 2.50},
	{"claude-haiku-4*", 1, 5, 0.10, 1.25},
	{"claude-haiku*", 0.10, 0.50, 0.01, 0.125},
	{"gpt-*astra*", 8, 40, 0.40, 0},
	{"gpt-*sol*", 2, 10, 0.10, 2.50},
	{"gpt-*terra*", 1, 5, 0.10, 1.25},
	{"gpt-*luna*", 0.10, 0.50, 0.01, 0.125},
	{"*", 1, 5, 0.10, 1.25},
}

// user is a validated person with limits resolved.
type user struct {
	Name          string
	principal     string
	callerScope   string
	Limit5h       float64
	Limit7d       float64
	MaxConcurrent int
	RPM           int
	Models        []string
	Disabled      bool
}

// principalFor is what the core records as the caller for this person.
// The prefix keeps it from colliding with a native client key.
func principalFor(name string) string { return "fairshare:" + name }

// callerScopeFor matches session.CallerScope in the core
// (sdk/cliproxy/session/identity.go).
func callerScopeFor(principal string) string {
	sum := sha256.Sum256([]byte("cli-proxy-api:caller-scope:v1\x00" + principal))
	return hex.EncodeToString(sum[:])
}

func keyHash(key string) [32]byte { return sha256.Sum256([]byte(key)) }

var (
	publicURLRe = regexp.MustCompile(`^https?://[A-Za-z0-9:/._-]+$`)
	agyLabelRe  = regexp.MustCompile(`^[A-Za-z0-9 ._()-]*$`)
	agyModelRe  = regexp.MustCompile(`^[A-Za-z0-9._:-]*$`)
)

type parsedConfig struct {
	cfg      Config
	users    []*user
	byKey    map[[32]byte]*user
	dataFile string
	prices   []Price // from the config only
	pricing  priceSettings
}

func parseConfig(raw []byte) (*parsedConfig, error) {
	var cfg Config
	if len(raw) > 0 {
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("fairshare config: %w", err)
		}
	}
	if cfg.Limit5h < 0 || cfg.Limit7d < 0 || cfg.MaxConcurrent < 0 || cfg.RPM < 0 {
		return nil, fmt.Errorf("fairshare config: limits must be 0 (no limit) or positive")
	}
	// These values are written into setup.sh and setup.ps1, so keep them to plain characters.
	if u := strings.TrimSpace(cfg.PublicURL); u != "" && !publicURLRe.MatchString(u) {
		return nil, fmt.Errorf("fairshare config: public_url must start with https:// or http:// and use only letters, numbers and : / . _ -")
	}
	if !agyLabelRe.MatchString(cfg.AgyModel) {
		return nil, fmt.Errorf("fairshare config: agy_model may only use letters, numbers, spaces and . _ ( ) -")
	}
	for _, m := range cfg.AgyModels {
		if !agyModelRe.MatchString(m) || m == "" {
			return nil, fmt.Errorf("fairshare config: agy_models entry %q may only use letters, numbers and . _ : -", m)
		}
	}
	p := &parsedConfig{cfg: cfg, byKey: map[[32]byte]*user{}}
	names := map[string]bool{}
	for i, uc := range cfg.Users {
		name := strings.TrimSpace(uc.Name)
		key := strings.TrimSpace(uc.Key)
		switch {
		case name == "":
			return nil, fmt.Errorf("fairshare config: users[%d] has no name", i)
		case strings.ContainsAny(name, " \t\r\n<>\"'&"):
			return nil, fmt.Errorf("fairshare config: user name %q may not contain spaces, quotes or <>&", name)
		case names[strings.ToLower(name)]:
			return nil, fmt.Errorf("fairshare config: user name %q appears twice", name)
		case len(key) < 20:
			return nil, fmt.Errorf("fairshare config: key for %q must be at least 20 characters", name)
		}
		names[strings.ToLower(name)] = true
		h := keyHash(key)
		if _, dup := p.byKey[h]; dup {
			return nil, fmt.Errorf("fairshare config: key for %q is already used by another user", name)
		}
		u := &user{
			Name:          name,
			principal:     principalFor(name),
			Limit5h:       pick(uc.Limit5h, cfg.Limit5h),
			Limit7d:       pick(uc.Limit7d, cfg.Limit7d),
			MaxConcurrent: pick(uc.MaxConcurrent, cfg.MaxConcurrent),
			RPM:           pick(uc.RPM, cfg.RPM),
			Disabled:      uc.Disabled,
		}
		if u.Limit5h < 0 || u.Limit7d < 0 || u.MaxConcurrent < 0 || u.RPM < 0 {
			return nil, fmt.Errorf("fairshare config: limits for %q must be 0 (no limit) or positive", name)
		}
		for _, m := range uc.Models {
			if m = strings.ToLower(strings.TrimSpace(m)); m != "" {
				u.Models = append(u.Models, m)
			}
		}
		u.callerScope = callerScopeFor(u.principal)
		p.users = append(p.users, u)
		p.byKey[h] = u
	}
	for _, pr := range cfg.Prices {
		if strings.TrimSpace(pr.Match) == "" {
			return nil, fmt.Errorf("fairshare config: every price needs a match pattern")
		}
		pr.Match = strings.ToLower(strings.TrimSpace(pr.Match))
		p.prices = append(p.prices, pr)
	}

	df := strings.TrimSpace(cfg.DataFile)
	if df == "" {
		df = "~/.config/fairshare/usage.jsonl"
	}
	df, err := absPath("data_file", df)
	if err != nil {
		return nil, err
	}
	p.dataFile = df

	p.pricing = priceSettings{sync: cfg.PriceSync == nil || *cfg.PriceSync,
		cacheFile: filepath.Join(filepath.Dir(df), "models-dev-prices.json")}
	switch db := strings.TrimSpace(cfg.AppPricesDB); {
	case strings.EqualFold(db, "off"):
	case db == "":
		p.pricing.appDB = defaultAppDB()
	default:
		if p.pricing.appDB, err = absPath("app_prices_db", db); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// absPath expands a leading ~/ (or ~\ on Windows) and requires an absolute path.
func absPath(field, path string) (string, error) {
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("fairshare config: cannot resolve ~ in %s: %w", field, err)
		}
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("fairshare config: %s must be an absolute path or start with ~/ (~\\ on Windows)", field)
	}
	return path, nil
}

func pick[T any](override *T, fallback T) T {
	if override != nil {
		return *override
	}
	return fallback
}

func (u *user) modelAllowed(models ...string) bool {
	if len(u.Models) == 0 {
		return true
	}
	for _, m := range models {
		m = strings.ToLower(strings.TrimSpace(m))
		if m == "" {
			continue
		}
		for _, pat := range u.Models {
			if glob(pat, m) {
				return true
			}
		}
	}
	return false
}

// glob matches * against any run of characters, including "/".
func glob(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(s, mid)
		if i < 0 {
			return false
		}
		s = s[i+len(mid):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}
