package fp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

func (c *Client) PlaceOrder(ctx context.Context, req CreateOrderRequest, idemKey string) (Order, error) {
	if idemKey == "" {
		idemKey = NewIdempotencyKey()
	}
	var env dataEnvelope[Order]
	err := c.do(ctx, http.MethodPost, "/v1/orders", nil, req, idemKey, &env)
	return env.Data, err
}

func (c *Client) GetOrder(ctx context.Context, orderID string) (Order, error) {
	var env dataEnvelope[Order]
	err := c.do(ctx, http.MethodGet, "/v1/orders/"+url.PathEscape(orderID), nil, nil, "", &env)
	return env.Data, err
}

func (c *Client) GetOrderByClientID(ctx context.Context, clientOrderID string) (*Order, error) {
	q := url.Values{"client_order_id": {clientOrderID}}
	var env pageEnvelope[Order]
	if err := c.do(ctx, http.MethodGet, "/v1/orders", q, nil, "", &env); err != nil {
		return nil, err
	}
	if len(env.Data) == 0 {
		return nil, nil
	}
	return &env.Data[0], nil
}

func (c *Client) ListOrders(ctx context.Context, accountID, status, cursor string, limit int) ([]Order, string, error) {
	q := url.Values{"account_id": {accountID}}
	if status != "" {
		q.Set("status", status)
	}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	if limit > 0 {
		q.Set("limit", fmt.Sprint(limit))
	}
	var env pageEnvelope[Order]
	err := c.do(ctx, http.MethodGet, "/v1/orders", q, nil, "", &env)
	next := ""
	if env.HasMore {
		next = env.NextCursor
	}
	return env.Data, next, err
}

func (c *Client) ListFills(ctx context.Context, accountID, cursor string, limit int) ([]Order, string, error) {
	q := url.Values{"account_id": {accountID}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	if limit > 0 {
		q.Set("limit", fmt.Sprint(limit))
	}
	var env pageEnvelope[Order]
	err := c.do(ctx, http.MethodGet, "/v1/fills", q, nil, "", &env)
	next := ""
	if env.HasMore {
		next = env.NextCursor
	}
	return env.Data, next, err
}

func (c *Client) CancelOrder(ctx context.Context, orderID string) error {
	return c.do(ctx, http.MethodDelete, "/v1/orders/"+url.PathEscape(orderID), nil, nil, "", nil)
}

func (c *Client) ClosePosition(ctx context.Context, positionID string, size, expectedPrice float64, clientOrderID, idemKey string) (Order, error) {
	if idemKey == "" {
		idemKey = NewIdempotencyKey()
	}
	body := map[string]any{}
	if size > 0 {
		body["size"] = size
	}
	if expectedPrice > 0 {
		body["expected_price"] = expectedPrice
	}
	if clientOrderID != "" {
		body["client_order_id"] = clientOrderID
	}
	var env dataEnvelope[Order]
	err := c.do(ctx, http.MethodPost, "/v1/positions/"+url.PathEscape(positionID)+"/close", nil, body, idemKey, &env)
	return env.Data, err
}

func (c *Client) CloseAllPositions(ctx context.Context, accountID, idemKey string) error {
	if idemKey == "" {
		idemKey = NewIdempotencyKey()
	}
	for {
		var env dataEnvelope[struct {
			Status string `json:"status"`
		}]
		err := c.do(ctx, http.MethodPost, "/v1/accounts/"+url.PathEscape(accountID)+"/close-all-positions", nil, map[string]any{}, idemKey, &env)
		if err != nil {
			return err
		}
		if env.Data.Status == "completed" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// ReplaceExitOrders atomically updates a position's protective TP/SL legs; the
// expected snapshot guards against concurrent changes (409 when stale).
func (c *Client) ReplaceExitOrders(ctx context.Context, positionID string, expectedSize float64, expected []ExitSnapshot, ops []ExitOp) (Position, error) {
	if expected == nil {
		expected = []ExitSnapshot{}
	}
	body := map[string]any{
		"expected_position_size": expectedSize,
		"expected_orders":        expected,
		"operations":             ops,
	}
	var env dataEnvelope[Position]
	err := c.do(ctx, http.MethodPut, "/v1/positions/"+url.PathEscape(positionID)+"/exit-orders", nil, body, "", &env)
	return env.Data, err
}

// WorkingExitOrders returns the working protective orders guarding a position.
// target_position_id is not populated on listings, so filter by market and
// reduce-only trigger type instead — manual UI stops must be included or the
// exit-orders snapshot is incomplete and every batch returns stale_snapshot.
func (c *Client) WorkingExitOrders(ctx context.Context, accountID, marketID string) ([]Order, error) {
	orders, _, err := c.ListOrders(ctx, accountID, "working", "", 100)
	if err != nil {
		return nil, err
	}
	var out []Order
	for _, o := range orders {
		switch o.Type {
		case "stop_market", "stop_limit", "take_market", "take_limit", "take_profit":
		default:
			continue
		}
		if o.MarketID == marketID && o.ReduceOnly {
			out = append(out, o)
		}
	}
	return out, nil
}

// WaitTerminal polls until the order leaves pending/resting or the context expires.
func (c *Client) WaitTerminal(ctx context.Context, orderID string, poll time.Duration) (Order, error) {
	for {
		o, err := c.GetOrder(ctx, orderID)
		if err != nil {
			return o, err
		}
		switch o.Status {
		case "filled", "rejected", "expired", "canceled":
			return o, nil
		}
		select {
		case <-ctx.Done():
			return o, ctx.Err()
		case <-time.After(poll):
		}
	}
}
