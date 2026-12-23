package stream

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const readIdleLimit = 75 * time.Second

type Client struct {
	conn    *websocket.Conn
	mu      sync.Mutex
	nextID  int
	events  chan Event
	errs    chan error
	pendMu  sync.Mutex
	pending map[int]chan histResult
}

type histResult struct {
	candles []Candle
	err     error
}

type Event struct {
	Sub    string
	Type   string
	Tick   *Tick
	Candle *Candle
	Trade  *Trade
	Stats  *MarketStats
	Raw    json.RawMessage
}

func Dial(ctx context.Context, url string) (*Client, error) {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, url, nil)
	if err != nil {
		return nil, fmt.Errorf("stream dial: %w", err)
	}
	c := &Client{conn: conn, nextID: 1, events: make(chan Event, 1024), errs: make(chan error, 1), pending: map[int]chan histResult{}}
	conn.SetReadDeadline(time.Now().Add(readIdleLimit))
	conn.SetPingHandler(func(data string) error {
		conn.SetReadDeadline(time.Now().Add(readIdleLimit))
		return conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(5*time.Second))
	})
	go c.readLoop()
	return c, nil
}

func (c *Client) Events() <-chan Event { return c.events }
func (c *Client) Errs() <-chan error   { return c.errs }

func (c *Client) Close() error { return c.conn.Close() }

type SubPayload struct {
	Symbols      []string `json:"symbols,omitempty"`
	Providers    []string `json:"providers,omitempty"`
	Intervals    []string `json:"intervals,omitempty"`
	HistoryLimit *int     `json:"historyLimit,omitempty"`
}

func (c *Client) Subscribe(channel string, payload SubPayload) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := c.nextID
	c.nextID++
	frame := map[string]any{"op": "sub", "id": id, "channel": channel, "payload": payload}
	if err := c.conn.WriteJSON(frame); err != nil {
		return 0, fmt.Errorf("subscribe %s: %w", channel, err)
	}
	return id, nil
}

type HistoryRequest struct {
	Provider  string
	Symbol    string
	Interval  string
	Limit     int
	StartTime int64
	EndTime   int64
}

// CandleHistory fetches one page of historical candles and waits for the result.
func (c *Client) CandleHistory(ctx context.Context, req HistoryRequest) ([]Candle, error) {
	payload := map[string]any{
		"provider": req.Provider, "symbol": req.Symbol, "interval": req.Interval, "limit": req.Limit,
	}
	if req.StartTime > 0 {
		payload["startTime"] = req.StartTime
	}
	if req.EndTime > 0 {
		payload["endTime"] = req.EndTime
	}
	ch := make(chan histResult, 1)
	c.mu.Lock()
	id := c.nextID
	c.nextID++
	c.pendMu.Lock()
	c.pending[id] = ch
	c.pendMu.Unlock()
	err := c.conn.WriteJSON(map[string]any{"op": "req", "id": id, "method": "candles.history", "payload": payload})
	c.mu.Unlock()
	if err != nil {
		c.dropPending(id)
		return nil, err
	}
	select {
	case <-ctx.Done():
		c.dropPending(id)
		return nil, ctx.Err()
	case res := <-ch:
		return res.candles, res.err
	}
}

func (c *Client) dropPending(id int) {
	c.pendMu.Lock()
	delete(c.pending, id)
	c.pendMu.Unlock()
}

func (c *Client) takePending(id int) chan histResult {
	c.pendMu.Lock()
	defer c.pendMu.Unlock()
	ch, ok := c.pending[id]
	if ok {
		delete(c.pending, id)
	}
	return ch
}

func (c *Client) failAllPending(err error) {
	c.pendMu.Lock()
	defer c.pendMu.Unlock()
	for id, ch := range c.pending {
		ch <- histResult{err: err}
		delete(c.pending, id)
	}
}

type serverFrame struct {
	Op     string            `json:"op"`
	ID     int               `json:"id"`
	Sub    string            `json:"sub"`
	Events []json.RawMessage `json:"events"`
	Result json.RawMessage   `json:"result"`
	Error  json.RawMessage   `json:"error"`
}

func (c *Client) readLoop() {
	defer close(c.events)
	for {
		c.conn.SetReadDeadline(time.Now().Add(readIdleLimit))
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			c.failAllPending(err)
			c.errs <- err
			return
		}
		var f serverFrame
		if err := json.Unmarshal(msg, &f); err != nil {
			continue
		}
		switch f.Op {
		case "events":
			for _, raw := range f.Events {
				if ev, ok := parseEvent(f.Sub, raw); ok {
					c.events <- ev
				}
			}
		case "res":
			ch := c.takePending(f.ID)
			var history []json.RawMessage
			if err := json.Unmarshal(f.Result, &history); err != nil {
				if ch != nil {
					ch <- histResult{err: fmt.Errorf("history result parse: %w", err)}
				}
				continue
			}
			candles := make([]Candle, 0, len(history))
			for _, raw := range history {
				if ev, ok := parseEvent("history", raw); ok && ev.Candle != nil {
					candles = append(candles, *ev.Candle)
				}
			}
			if ch != nil {
				ch <- histResult{candles: candles}
			} else {
				for i := range candles {
					c.events <- Event{Sub: "history", Type: "candle", Candle: &candles[i]}
				}
			}
		case "err":
			if ch := c.takePending(f.ID); ch != nil {
				ch <- histResult{err: fmt.Errorf("stream req %d: %s", f.ID, string(f.Error))}
				continue
			}
			c.errs <- fmt.Errorf("stream op %s id %d: %s", f.Op, f.ID, string(f.Error))
		case "sub_err":
			c.errs <- fmt.Errorf("stream op %s id %d: %s", f.Op, f.ID, string(f.Error))
		case "draining", "end":
			c.failAllPending(fmt.Errorf("stream %s", f.Op))
			c.errs <- fmt.Errorf("stream %s: reconnect required", f.Op)
			return
		}
	}
}
