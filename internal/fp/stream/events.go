package stream

import (
	"encoding/json"
	"strconv"

	"perpquant/internal/core"
)

type Tick struct {
	Provider string `json:"provider"`
	Symbol   string `json:"symbol"`
	Kind     string `json:"kind"`
	Price    string `json:"price"`
	Time     int64  `json:"time"`
}

func (t Tick) PriceF() float64 { return parseDec(t.Price) }

type Candle struct {
	Provider  string `json:"provider"`
	Symbol    string `json:"symbol"`
	Interval  string `json:"interval"`
	OpenTime  int64  `json:"openTime"`
	CloseTime int64  `json:"closeTime"`
	Open      string `json:"open"`
	High      string `json:"high"`
	Low       string `json:"low"`
	Close     string `json:"close"`
	Volume    string `json:"volume"`
	IsFinal   bool   `json:"isFinal"`
}

func (c Candle) Core() core.Candle {
	return core.Candle{
		Provider:  c.Provider,
		Symbol:    c.Symbol,
		Interval:  c.Interval,
		OpenTime:  c.OpenTime,
		CloseTime: c.CloseTime,
		Open:      parseDec(c.Open),
		High:      parseDec(c.High),
		Low:       parseDec(c.Low),
		Close:     parseDec(c.Close),
		Volume:    parseDec(c.Volume),
		Final:     c.IsFinal,
	}
}

type Trade struct {
	Provider string `json:"provider"`
	Symbol   string `json:"symbol"`
	TradeID  string `json:"tradeId"`
	Side     string `json:"side"`
	Price    string `json:"price"`
	Size     string `json:"size"`
	Time     int64  `json:"time"`
}

func (t Trade) PriceF() float64 { return parseDec(t.Price) }
func (t Trade) SizeF() float64  { return parseDec(t.Size) }

type MarketStats struct {
	Provider        string   `json:"provider"`
	Symbol          string   `json:"symbol"`
	Time            int64    `json:"time"`
	MarkPx          *float64 `json:"markPx"`
	OpenInterestUsd *float64 `json:"openInterestUsd"`
	FundingHourly   *float64 `json:"fundingHourly"`
}

func parseDec(s string) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

func parseEvent(sub string, raw json.RawMessage) (Event, bool) {
	var probe struct {
		Type string `json:"type"`
		// candles.history results carry candle fields without a type
		Interval string `json:"interval"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Event{}, false
	}
	typ := probe.Type
	if typ == "" && probe.Interval != "" {
		typ = "candle"
	}
	ev := Event{Sub: sub, Type: typ, Raw: raw}
	switch typ {
	case "tick":
		var t Tick
		if json.Unmarshal(raw, &t) == nil {
			ev.Tick = &t
		}
	case "candle":
		var c Candle
		if json.Unmarshal(raw, &c) == nil {
			ev.Candle = &c
		}
	case "trade":
		var tr Trade
		if json.Unmarshal(raw, &tr) == nil {
			ev.Trade = &tr
		}
	case "marketStats":
		var s MarketStats
		if json.Unmarshal(raw, &s) == nil {
			ev.Stats = &s
		}
	case "":
		return Event{}, false
	}
	return ev, true
}
