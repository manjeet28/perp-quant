package core

type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

type AssetClass string

const (
	Crypto AssetClass = "crypto"
	Forex  AssetClass = "forex"
	Index  AssetClass = "index"
)

type Candle struct {
	Provider  string  `json:"provider"`
	Symbol    string  `json:"symbol"`
	Interval  string  `json:"interval"`
	OpenTime  int64   `json:"openTime"`
	CloseTime int64   `json:"closeTime"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Close     float64 `json:"close"`
	Volume    float64 `json:"volume"`
	Final     bool    `json:"final"`
}

type MarketStat struct {
	Provider        string   `json:"provider"`
	Symbol          string   `json:"symbol"`
	Time            int64    `json:"time"`
	MarkPx          *float64 `json:"markPx,omitempty"`
	OpenInterestUsd *float64 `json:"openInterestUsd,omitempty"`
	FundingHourly   *float64 `json:"fundingHourly,omitempty"`
}
