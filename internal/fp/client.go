package fp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	mrand "math/rand"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

type Client struct {
	BaseURL string
	apiKey  string
	http    *http.Client
	writes  *bucket
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL: baseURL,
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 30 * time.Second},
		writes:  newBucket(30.0/60.0, 15),
	}
}

type bucket struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
	rate   float64
	burst  float64
}

func newBucket(rate, burst float64) *bucket {
	return &bucket{tokens: burst, last: time.Now(), rate: rate, burst: burst}
}

func (b *bucket) wait(ctx context.Context) error {
	for {
		b.mu.Lock()
		now := time.Now()
		b.tokens = math.Min(b.burst, b.tokens+now.Sub(b.last).Seconds()*b.rate)
		b.last = now
		if b.tokens >= 1 {
			b.tokens--
			b.mu.Unlock()
			return nil
		}
		wait := time.Duration((1 - b.tokens) / b.rate * float64(time.Second))
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

func NewIdempotencyKey() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "pq-" + hex.EncodeToString(b)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, idemKey string, out any) error {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	isWrite := method != http.MethodGet
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if isWrite {
			if err := c.writes.wait(ctx); err != nil {
				return err
			}
		}
		req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		if c.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.apiKey)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if idemKey != "" {
			req.Header.Set("Idempotency-Key", idemKey)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			backoff(ctx, attempt, 0)
			continue
		}
		respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			backoff(ctx, attempt, 0)
			continue
		}
		switch {
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			if out == nil {
				return nil
			}
			return json.Unmarshal(respBody, out)
		case resp.StatusCode == 429 || resp.StatusCode == 500 || resp.StatusCode == 503:
			lastErr = parseAPIError(resp.StatusCode, respBody)
			backoff(ctx, attempt, retryAfter(resp))
			continue
		default:
			return parseAPIError(resp.StatusCode, respBody)
		}
	}
	return fmt.Errorf("fp: retries exhausted: %w", lastErr)
}

func retryAfter(resp *http.Response) time.Duration {
	if s := resp.Header.Get("Retry-After"); s != "" {
		if secs, err := strconv.Atoi(s); err == nil {
			return time.Duration(secs) * time.Second
		}
	}
	return 0
}

func backoff(ctx context.Context, attempt int, min time.Duration) {
	d := time.Duration(float64(500*time.Millisecond) * math.Pow(2, float64(attempt)))
	d += time.Duration(mrand.Int63n(int64(250 * time.Millisecond)))
	if d < min {
		d = min
	}
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func parseAPIError(status int, body []byte) error {
	var envelope struct {
		Error APIError `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Error.Code == "" {
		return &APIError{Status: status, Code: "http_" + strconv.Itoa(status), Message: string(body)}
	}
	envelope.Error.Status = status
	return &envelope.Error
}

type dataEnvelope[T any] struct {
	Data T `json:"data"`
}

type pageEnvelope[T any] struct {
	Data       []T    `json:"data"`
	HasMore    bool   `json:"has_more"`
	NextCursor string `json:"next_cursor"`
}

func (c *Client) ListAccounts(ctx context.Context) ([]Account, error) {
	var env dataEnvelope[[]Account]
	err := c.do(ctx, http.MethodGet, "/v1/accounts", nil, nil, "", &env)
	return env.Data, err
}

func (c *Client) GetAccount(ctx context.Context, accountID string) (Account, error) {
	var env dataEnvelope[Account]
	err := c.do(ctx, http.MethodGet, "/v1/accounts/"+url.PathEscape(accountID), nil, nil, "", &env)
	return env.Data, err
}

func (c *Client) GetTradingPolicy(ctx context.Context, accountID string) (TradingPolicy, error) {
	var env dataEnvelope[TradingPolicy]
	err := c.do(ctx, http.MethodGet, "/v1/accounts/"+url.PathEscape(accountID)+"/trading-policy", nil, nil, "", &env)
	return env.Data, err
}

func (c *Client) ListMarkets(ctx context.Context) ([]Market, error) {
	var env dataEnvelope[[]Market]
	err := c.do(ctx, http.MethodGet, "/v1/markets", nil, nil, "", &env)
	return env.Data, err
}

func (c *Client) GetQuote(ctx context.Context, marketID string, side string, size float64) (Quote, error) {
	q := url.Values{}
	if side != "" {
		q.Set("side", side)
		q.Set("size", strconv.FormatFloat(size, 'f', -1, 64))
	}
	var env dataEnvelope[Quote]
	err := c.do(ctx, http.MethodGet, "/v1/markets/"+url.PathEscape(marketID)+"/quote", q, nil, "", &env)
	return env.Data, err
}

func (c *Client) ListPositions(ctx context.Context, accountID, status string) ([]Position, error) {
	q := url.Values{"account_id": {accountID}}
	if status != "" {
		q.Set("status", status)
	}
	var env pageEnvelope[Position]
	err := c.do(ctx, http.MethodGet, "/v1/positions", q, nil, "", &env)
	return env.Data, err
}

func (c *Client) AllFills(ctx context.Context, accountID string) ([]Order, error) {
	var all []Order
	cursor := ""
	for page := 0; page < 50; page++ {
		batch, next, err := c.ListFills(ctx, accountID, cursor, 100)
		if err != nil {
			return all, err
		}
		all = append(all, batch...)
		if next == "" {
			break
		}
		cursor = next
	}
	return all, nil
}
