package store

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"perpquant/internal/core"
)

// Journal appends candles as gzipped NDJSON, partitioned by provider/coin/interval
// and day (or month for bulk imports). Two processes must never share files:
// give each writer its own tag.
type Journal struct {
	root    string
	tag     string
	monthly bool
	writers map[string]*fileWriter
}

type fileWriter struct {
	f  *os.File
	gz *gzip.Writer
	bw *bufio.Writer
}

func NewJournal(root string) *Journal {
	return &Journal{root: root, writers: map[string]*fileWriter{}}
}

func NewTaggedJournal(root, tag string) *Journal {
	return &Journal{root: root, tag: tag, writers: map[string]*fileWriter{}}
}

func NewMonthlyJournal(root, tag string) *Journal {
	return &Journal{root: root, tag: tag, monthly: true, writers: map[string]*fileWriter{}}
}

func (j *Journal) candlePath(c core.Candle) string {
	layout := "2006-01-02"
	if j.monthly {
		layout = "2006-01"
	}
	name := time.UnixMilli(c.OpenTime).UTC().Format(layout)
	if j.tag != "" {
		name += "." + j.tag
	}
	return filepath.Join(j.root, c.Provider, c.Symbol, c.Interval, name+".ndjson.gz")
}

func (j *Journal) Append(c core.Candle) error {
	path := j.candlePath(c)
	w, ok := j.writers[path]
	if !ok {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		gz := gzip.NewWriter(f)
		w = &fileWriter{f: f, gz: gz, bw: bufio.NewWriter(gz)}
		j.writers[path] = w
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if _, err := w.bw.Write(append(b, '\n')); err != nil {
		return err
	}
	return nil
}

func (j *Journal) Flush() error {
	for _, w := range j.writers {
		if err := w.bw.Flush(); err != nil {
			return err
		}
		if err := w.gz.Flush(); err != nil {
			return err
		}
	}
	return nil
}

func (j *Journal) Close() error {
	var firstErr error
	for path, w := range j.writers {
		if err := w.bw.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
		if err := w.gz.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		if err := w.f.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(j.writers, path)
	}
	return firstErr
}

// ReadCandles loads every journaled candle for one series, sorted by open time.
func ReadCandles(root, provider, coin, interval string) ([]core.Candle, error) {
	dir := filepath.Join(root, provider, coin, interval)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read journal dir: %w", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".gz" {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	var out []core.Candle
	for _, path := range files {
		candles, err := readFile(path)
		if err != nil {
			return nil, err
		}
		out = append(out, candles...)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].OpenTime < out[k].OpenTime })
	dedup := out[:0]
	var last int64 = -1
	for _, c := range out {
		if c.OpenTime == last {
			dedup[len(dedup)-1] = c
			continue
		}
		dedup = append(dedup, c)
		last = c.OpenTime
	}
	return dedup, nil
}

// readFile salvages what it can: a torn or corrupt gzip tail (a crashed or
// concurrent writer) loses the tail, not the run.
func readFile(path string) ([]core.Candle, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		fmt.Fprintf(os.Stderr, "store: skipping unreadable journal %s: %v\n", path, err)
		return nil, nil
	}
	defer gz.Close()
	var out []core.Candle
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var c core.Candle
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			continue
		}
		out = append(out, c)
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "store: journal %s truncated after %d candles: %v\n", path, len(out), err)
	}
	return out, nil
}
