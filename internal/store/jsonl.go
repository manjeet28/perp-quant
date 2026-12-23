package store

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"os"
)

// ReadJSONL decodes every record from one gzipped NDJSON file, salvaging a
// torn tail like the candle reader does.
func ReadJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil
	}
	defer gz.Close()
	var out []T
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var v T
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			continue
		}
		out = append(out, v)
	}
	return out, nil
}

// FundingPoint is one settled funding observation for a perp market.
type FundingPoint struct {
	Time int64   `json:"t"`
	Rate float64 `json:"r"`
}
