package calendar

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

// Event is one scheduled macro release in the risk calendar.
type Event struct {
	Title    string `json:"title"`
	Currency string `json:"currency"`
	Impact   string `json:"impact"`
	// Time is the scheduled release in unix ms UTC.
	Time int64 `json:"time"`
}

// Windows answers "are we inside a macro risk window?" from a calendar file
// that a weekly refresh (cmd/calendar) rewrites. The file's mtime is checked
// on every query so a refresh lands without restarting the loop.
type Windows struct {
	path      string
	pre, post time.Duration

	mu     sync.Mutex
	events []Event
	mtime  time.Time
}

func NewFile(path string, pre, post time.Duration) (*Windows, error) {
	w := &Windows{path: path, pre: pre, post: post}
	if err := w.reload(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Windows) reload() error {
	st, err := os.Stat(w.path)
	if err != nil {
		return err
	}
	if st.ModTime().Equal(w.mtime) {
		return nil
	}
	b, err := os.ReadFile(w.path)
	if err != nil {
		return err
	}
	var events []Event
	if err := json.Unmarshal(b, &events); err != nil {
		return fmt.Errorf("calendar %s: %w", w.path, err)
	}
	sort.Slice(events, func(i, k int) bool { return events[i].Time < events[k].Time })
	w.events = events
	w.mtime = st.ModTime()
	return nil
}

// Active reports whether t falls inside [event-pre, event+post] of any event,
// and which one.
func (w *Windows) Active(t time.Time) (bool, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.reload(); err == nil || len(w.events) > 0 {
		ms := t.UnixMilli()
		lo := ms - w.post.Milliseconds()
		hi := ms + w.pre.Milliseconds()
		i := sort.Search(len(w.events), func(i int) bool { return w.events[i].Time >= lo })
		if i < len(w.events) && w.events[i].Time <= hi {
			return true, w.events[i].Title
		}
	}
	return false, ""
}

// Next returns the first event at or after t, for logging.
func (w *Windows) Next(t time.Time) (Event, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.reload()
	ms := t.UnixMilli()
	i := sort.Search(len(w.events), func(i int) bool { return w.events[i].Time >= ms })
	if i < len(w.events) {
		return w.events[i], true
	}
	return Event{}, false
}

// Stale reports whether the last calendar event is in the past, meaning the
// weekly refresh has stopped running and the loop is flying uncovered.
func (w *Windows) Stale(t time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.reload()
	return len(w.events) == 0 || w.events[len(w.events)-1].Time < t.UnixMilli()
}
