package bias

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"perpquant/internal/core"
)

// Entry is one declared discretionary thesis: direction and conviction for
// a market, with a hard expiry. Dir 0 (or expiry passed) means flat.
type Entry struct {
	Market  string    `json:"market"`
	Dir     float64   `json:"dir"`    // -1 short, +1 long, 0 flat
	Weight  float64   `json:"weight"` // 0..1 fraction of the bias vol budget
	Note    string    `json:"note"`
	Expires time.Time `json:"expires"`
}

// Store is the file-backed thesis book. The trader edits the JSON; the loop
// picks changes up by mtime without a restart. Markets are fixed at startup
// (adding a NEW market needs a restart); direction/weight/expiry are live.
type Store struct {
	path string

	mu      sync.Mutex
	entries map[string]Entry
	mtime   time.Time
	version int
}

func Load(path string) (*Store, error) {
	s := &Store{path: path, entries: map[string]Entry{}}
	if err := s.reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) reload() error {
	st, err := os.Stat(s.path)
	if err != nil {
		return err
	}
	if st.ModTime().Equal(s.mtime) {
		return nil
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var rows []Entry
	if err := json.Unmarshal(b, &rows); err != nil {
		return fmt.Errorf("bias %s: %w", s.path, err)
	}
	next := map[string]Entry{}
	for _, e := range rows {
		if e.Market == "" {
			continue
		}
		if e.Weight <= 0 || e.Weight > 1 {
			e.Weight = 1
		}
		next[e.Market] = e
	}
	s.entries = next
	s.mtime = st.ModTime()
	s.version++
	return nil
}

// Markets returns the declared market set (read once at startup).
func (s *Store) Markets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.reload()
	out := make([]string, 0, len(s.entries))
	for m := range s.entries {
		out = append(out, m)
	}
	return out
}

// Score returns the live thesis score for a market in [-1, 1].
func (s *Store) Score(market string, now time.Time) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.reload()
	e, ok := s.entries[market]
	if !ok || e.Dir == 0 {
		return 0
	}
	if !e.Expires.IsZero() && now.After(e.Expires) {
		return 0
	}
	if e.Dir > 0 {
		return e.Weight
	}
	return -e.Weight
}

// Version increments whenever the file content is re-read; the watcher uses
// it to trigger immediate rebalances on edits.
func (s *Store) Version() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.reload()
	return s.version
}

// Signal adapts one market's thesis to the ensemble interface.
type Signal struct {
	S      *Store
	Market string
	last   time.Time
}

func (b *Signal) Name() string { return "bias" }

func (b *Signal) Update(c core.Candle) {
	if c.Final {
		b.last = time.UnixMilli(c.CloseTime)
	}
}

func (b *Signal) Score() float64 {
	t := b.last
	if t.IsZero() {
		t = time.Now()
	}
	return b.S.Score(b.Market, t)
}

func (b *Signal) Ready() bool { return true }
