package calendar

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

var feedURLs = []string{
	"https://nfs.faireconomy.media/ff_calendar_thisweek.json",
	"https://nfs.faireconomy.media/ff_calendar_nextweek.json",
}

type ffEvent struct {
	Title   string `json:"title"`
	Country string `json:"country"`
	Date    string `json:"date"`
	Impact  string `json:"impact"`
}

// DefaultCurrencies covers the platform's restricted-event list: US prints
// plus ECB/BOE/BOJ rate decisions (funded accounts restrict those too).
var DefaultCurrencies = []string{"USD", "EUR", "GBP", "JPY"}

// RefreshFile merges tier-1 events from the ForexFactory weekly feeds into
// the calendar file, keeping recent history for post-trade analysis.
// Returns the number of events written and how many are upcoming.
func RefreshFile(path string, keepDays int) (total, upcoming int, err error) {
	byKey := map[string]Event{}
	if b, rerr := os.ReadFile(path); rerr == nil {
		var existing []Event
		if json.Unmarshal(b, &existing) == nil {
			cutoff := time.Now().AddDate(0, 0, -keepDays).UnixMilli()
			for _, e := range existing {
				if e.Time >= cutoff {
					byKey[e.Title+"|"+fmt.Sprint(e.Time)] = e
				}
			}
		}
	}
	client := &http.Client{Timeout: 30 * time.Second}
	fetched := 0
	for _, url := range feedURLs {
		events, ferr := fetchFeed(client, url)
		if ferr != nil {
			// nextweek 404s until FF publishes it; only thisweek is load-bearing
			if !strings.Contains(url, "nextweek") {
				log.Printf("calendar fetch %s: %v", url, ferr)
			}
			continue
		}
		for _, e := range events {
			byKey[e.Title+"|"+fmt.Sprint(e.Time)] = e
			fetched++
		}
	}
	if fetched == 0 && len(byKey) == 0 {
		return 0, 0, fmt.Errorf("no events fetched and no existing calendar")
	}
	merged := make([]Event, 0, len(byKey))
	for _, e := range byKey {
		merged = append(merged, e)
	}
	sort.Slice(merged, func(i, k int) bool { return merged[i].Time < merged[k].Time })
	b, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return 0, 0, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return 0, 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return 0, 0, err
	}
	now := time.Now().UnixMilli()
	for _, e := range merged {
		if e.Time >= now {
			upcoming++
		}
	}
	return len(merged), upcoming, nil
}

func fetchFeed(client *http.Client, url string) ([]Event, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "perpquant-calendar/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var raw []ffEvent
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	var out []Event
	for _, e := range raw {
		if !strings.EqualFold(e.Impact, "High") || !currencyAllowed(e.Country) {
			continue
		}
		t, err := time.Parse(time.RFC3339, e.Date)
		if err != nil {
			log.Printf("calendar: skip %q: bad date %q", e.Title, e.Date)
			continue
		}
		out = append(out, Event{Title: e.Title, Currency: e.Country, Impact: "High", Time: t.UnixMilli()})
	}
	return out, nil
}

func currencyAllowed(c string) bool {
	for _, want := range DefaultCurrencies {
		if strings.EqualFold(c, want) {
			return true
		}
	}
	return false
}
