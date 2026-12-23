package binance

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// Public USDT-M futures endpoints: settled funding prints and open interest.
// No key, read-only; used by the crowding gate and meta-gate funding feed.
const base = "https://fapi.binance.com"

var client = &http.Client{Timeout: 15 * time.Second}

type FundingPrint struct {
	Time int64
	Rate float64
}

func LastFunding(symbol string, limit int) ([]FundingPrint, error) {
	var raw []struct {
		FundingTime int64  `json:"fundingTime"`
		FundingRate string `json:"fundingRate"`
	}
	url := fmt.Sprintf("%s/fapi/v1/fundingRate?symbol=%s&limit=%d", base, symbol, limit)
	if err := get(url, &raw); err != nil {
		return nil, err
	}
	out := make([]FundingPrint, 0, len(raw))
	for _, r := range raw {
		rate, err := strconv.ParseFloat(r.FundingRate, 64)
		if err != nil {
			continue
		}
		out = append(out, FundingPrint{Time: r.FundingTime, Rate: rate})
	}
	return out, nil
}

func OpenInterest(symbol string) (float64, error) {
	var raw struct {
		OpenInterest string `json:"openInterest"`
	}
	if err := get(fmt.Sprintf("%s/fapi/v1/openInterest?symbol=%s", base, symbol), &raw); err != nil {
		return 0, err
	}
	return strconv.ParseFloat(raw.OpenInterest, 64)
}

func get(url string, out any) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "perpquant/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fapi %s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}
