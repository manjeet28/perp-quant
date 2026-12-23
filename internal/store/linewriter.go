package store

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
)

// LineWriter appends arbitrary records to one gzipped NDJSON file.
type LineWriter struct {
	f  *os.File
	gz *gzip.Writer
	bw *bufio.Writer
}

func NewLineWriter(path string) (*LineWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	gz := gzip.NewWriter(f)
	return &LineWriter{f: f, gz: gz, bw: bufio.NewWriter(gz)}, nil
}

func (w *LineWriter) Append(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.bw.Write(append(b, '\n'))
	return err
}

func (w *LineWriter) Flush() error {
	if err := w.bw.Flush(); err != nil {
		return err
	}
	return w.gz.Flush()
}

func (w *LineWriter) Close() error {
	if err := w.bw.Flush(); err != nil {
		return err
	}
	if err := w.gz.Close(); err != nil {
		return err
	}
	return w.f.Close()
}
