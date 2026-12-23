package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/fp"
)

// ordertest exercises the full execution path once: quote, market order,
// terminal-status poll, position lookup, close, and fill reconciliation.
func main() {
	cfgPath := flag.String("config", "config.yaml", "config file")
	marketID := flag.String("market", "binance|BTCUSDT", "market")
	notional := flag.Float64("notional", 200, "approximate order notional USD")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	key, err := cfg.APIKey()
	if err != nil {
		log.Fatal(err)
	}
	if !strings.Contains(cfg.BaseURL, "sandbox") {
		log.Fatal("ordertest refuses to run outside the sandbox host")
	}
	api := fp.NewClient(cfg.BaseURL, key)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	accounts, err := api.ListAccounts(ctx)
	if err != nil || len(accounts) == 0 {
		log.Fatalf("accounts: %v", err)
	}
	acct := accounts[0]
	fmt.Printf("account   #%s balance %.2f\n", acct.AccountNumber, acct.Balance)

	quote, err := api.GetQuote(ctx, *marketID, "", 0)
	if err != nil {
		log.Fatal(err)
	}
	size := *notional / quote.Mid
	quote, err = api.GetQuote(ctx, *marketID, "buy", size)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("quote     mid %.2f  est fill %.2f  est fee %.4f  fillable %v\n",
		quote.Mid, quote.EstimatedFillPrice, quote.EstimatedFee, quote.Fillable == nil || *quote.Fillable)

	pre, err := api.ListPositions(ctx, acct.ID, "open")
	if err != nil {
		log.Fatal(err)
	}
	havePosition := false
	for _, p := range pre {
		if p.MarketID == *marketID {
			havePosition = true
		}
	}
	if havePosition {
		fmt.Println("existing position found; skipping entry order (live loop owns it)")
	} else {
		clientID := fmt.Sprintf("pq:ordertest:%d", time.Now().UnixMilli())
		order, err := api.PlaceOrder(ctx, fp.CreateOrderRequest{
			ClientOrderID: clientID,
			AccountID:     acct.ID,
			MarketID:      *marketID,
			Side:          "buy",
			Size:          size,
			ExpectedPrice: quote.Mid,
			Leverage:      2,
			MarginMode:    "cross",
		}, "")
		if err != nil {
			log.Fatalf("place: %v", err)
		}
		final, err := api.WaitTerminal(ctx, order.ID, time.Second)
		if err != nil {
			log.Fatalf("wait: %v", err)
		}
		fmt.Printf("order     %s  status %s  filled %.6f @ %.2f  fee %.4f\n",
			final.ID, final.Status, final.FilledSize, final.FillPrice, final.Fee)
		if final.Status != "filled" {
			log.Fatalf("not filled: %s %s", final.Status, final.RejectReason)
		}

		byClient, err := api.GetOrderByClientID(ctx, clientID)
		if err != nil || byClient == nil {
			log.Fatalf("client_order_id lookup failed: %v", err)
		}
		fmt.Printf("recovery  client_order_id lookup ok (%s)\n", byClient.ID)
	}

	positions, err := api.ListPositions(ctx, acct.ID, "open")
	if err != nil {
		log.Fatal(err)
	}
	for _, p := range positions {
		if p.MarketID != *marketID {
			continue
		}
		fmt.Printf("position  %s %s %.6f @ %.2f\n", p.Side, p.MarketID, p.Size, p.EntryPrice)

		signed := p.Size
		if p.Side == "short" {
			signed = -signed
		}
		mark := quote.Mid
		stopPrice := mark * 0.97
		if signed < 0 {
			stopPrice = mark * 1.03
		}
		if err := replaceWithRetry(ctx, api, acct.ID, p.ID, *marketID, p.Size, []fp.ExitOp{
			{Kind: "place", Group: "sl", ExecutionType: "market", Price: stopPrice, Size: p.Size},
		}); err != nil {
			log.Fatalf("place stop-loss: %v", err)
		}
		exits, err := api.WorkingExitOrders(ctx, acct.ID, *marketID)
		if err != nil || len(exits) == 0 {
			log.Fatalf("stop-loss not visible: %v", err)
		}
		fmt.Printf("stop-loss placed  %s trigger %.2f size %.6f (server-side)\n", exits[0].ID, exits[0].TriggerPrice, exits[0].Size)

		newStop := mark * 0.98
		if signed < 0 {
			newStop = mark * 1.02
		}
		if err := replaceWithRetry(ctx, api, acct.ID, p.ID, *marketID, p.Size, []fp.ExitOp{
			{Kind: "modify", OrderID: exits[0].ID, Price: newStop},
		}); err != nil {
			log.Fatalf("modify stop-loss: %v", err)
		}
		exits, _ = api.WorkingExitOrders(ctx, acct.ID, *marketID)
		if len(exits) > 0 {
			fmt.Printf("stop-loss modified to %.2f\n", exits[0].TriggerPrice)
			if err := replaceWithRetry(ctx, api, acct.ID, p.ID, *marketID, p.Size, []fp.ExitOp{
				{Kind: "cancel", OrderID: exits[0].ID},
			}); err != nil {
				log.Fatalf("cancel stop-loss: %v", err)
			}
			fmt.Println("stop-loss canceled (position left untouched for the live loop)")
		}
		fmt.Println("exit-orders API OK")
		return
	}
	fmt.Println("no position on market; entry/close cycle skipped")
}

func replaceWithRetry(ctx context.Context, api *fp.Client, accountID, positionID, marketID string, size float64, ops []fp.ExitOp) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		exits, err := api.WorkingExitOrders(ctx, accountID, marketID)
		if err != nil {
			return err
		}
		snapshot := make([]fp.ExitSnapshot, 0, len(exits))
		for _, o := range exits {
			price := o.TriggerPrice
			if price == 0 {
				price = o.LimitPrice
			}
			snapshot = append(snapshot, fp.ExitSnapshot{OrderID: o.ID, ExecutionType: "market", Price: price, Size: o.Size})
		}
		if _, err := api.ReplaceExitOrders(ctx, positionID, size, snapshot, ops); err != nil {
			lastErr = err
			time.Sleep(2 * time.Second)
			continue
		}
		return nil
	}
	return lastErr
}
