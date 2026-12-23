package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"perpquant/internal/core"
)

type Market struct {
	ID       string          `yaml:"id"`
	Provider string          `yaml:"provider"`
	Coin     string          `yaml:"coin"`
	Class    core.AssetClass `yaml:"class"`
}

type Risk struct {
	StartingBalance     float64 `yaml:"starting_balance"`
	DailyLossPct        float64 `yaml:"daily_loss_pct"`
	MaxDrawdownPct      float64 `yaml:"max_drawdown_pct"`
	BufferPct           float64 `yaml:"buffer_pct"`
	MaxPositionNotional float64 `yaml:"max_position_notional"`
	// MLLLockedToStart applies the funded first-withdrawal rule: the MLL
	// floor is the starting balance itself.
	MLLLockedToStart bool `yaml:"mll_locked_to_start"`
}

type Engine struct {
	Interval         string  `yaml:"interval"`
	Leverage         float64 `yaml:"leverage"`
	MarginMode       string  `yaml:"margin_mode"`
	RebalanceFrac    float64 `yaml:"rebalance_frac"`
	SlippageTolBps   float64 `yaml:"slippage_tol_bps"`
	MinOrderNotional float64 `yaml:"min_order_notional"`
}

type Config struct {
	BaseURL    string   `yaml:"base_url"`
	StreamURL  string   `yaml:"stream_url"`
	APIKeyEnv  string   `yaml:"api_key_env"`
	APIKeyFile string   `yaml:"api_key_file"`
	AccountID  string   `yaml:"account_id"`
	DataDir    string   `yaml:"data_dir"`
	Markets    []Market `yaml:"markets"`
	Intervals  []string `yaml:"intervals"`
	Risk       Risk     `yaml:"risk"`
	Engine     Engine   `yaml:"engine"`
}

func Default() Config {
	return Config{
		BaseURL:   "https://sandbox.myfundedperpetuals.com",
		StreamURL: "wss://api-stream.myfundedperpetuals.com/v1/market-data",
		APIKeyEnv: "FP_API_KEY",
		DataDir:   "data",
		Intervals: []string{"1m"},
		Risk: Risk{
			StartingBalance:     100000,
			DailyLossPct:        3,
			MaxDrawdownPct:      5,
			BufferPct:           25,
			MaxPositionNotional: 20000,
		},
		Engine: Engine{
			Interval:         "1m",
			Leverage:         2,
			MarginMode:       "cross",
			RebalanceFrac:    0.10,
			SlippageTolBps:   20,
			MinOrderNotional: 100,
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

func (c Config) APIKey() (string, error) {
	if k := os.Getenv(c.APIKeyEnv); k != "" {
		return k, nil
	}
	path := c.APIKeyFile
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = home + "/.config/perpquant/api-key"
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = home + path[1:]
	}
	if b, err := os.ReadFile(path); err == nil {
		if k := strings.TrimSpace(string(b)); k != "" {
			return k, nil
		}
	}
	return "", fmt.Errorf("API key not found: export %s or write it to %s", c.APIKeyEnv, path)
}

type UniverseEntry struct {
	ID              string          `json:"id"`
	Provider        string          `json:"provider"`
	Coin            string          `json:"coin"`
	Class           core.AssetClass `json:"class"`
	OpenInterestUsd float64         `json:"open_interest_usd"`
}

func SaveUniverse(path string, entries []UniverseEntry) error {
	b, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func LoadUniverse(path string) ([]UniverseEntry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []UniverseEntry
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}
