package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"perpquant/internal/calendar"
)

// calendar refreshes data/calendar.json from the ForexFactory weekly feeds:
// tier-1 (High impact) USD releases only — CPI, FOMC, NFP and friends are the
// prints where BTC vol doubles while ignoring the surprise's sign. The
// forward loop refreshes in-process too; this command is for manual runs
// and inspection.
func main() {
	out := flag.String("out", "data/calendar.json", "output path")
	keepDays := flag.Int("keep-days", 30, "keep past events this many days back")
	flag.Parse()

	total, upcoming, err := calendar.RefreshFile(*out, *keepDays)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("calendar: %d events written (%d upcoming) -> %s\n", total, upcoming, *out)

	b, err := os.ReadFile(*out)
	if err != nil {
		return
	}
	var events []calendar.Event
	if json.Unmarshal(b, &events) != nil {
		return
	}
	now := time.Now()
	for _, e := range events {
		t := time.UnixMilli(e.Time)
		if t.After(now) && t.Before(now.AddDate(0, 0, 14)) {
			fmt.Printf("  %s  %s\n", t.UTC().Format("Mon 2006-01-02 15:04"), e.Title)
		}
	}
}
