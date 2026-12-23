package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/fp"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "config file")
	policyFor := flag.String("policy", "", "account id to print trading policy for")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	key, err := cfg.APIKey()
	if err != nil {
		log.Fatal(err)
	}
	api := fp.NewClient(cfg.BaseURL, key)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if *policyFor != "" {
		policy, err := api.GetTradingPolicy(ctx, *policyFor)
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(policy, "", "  ")
		fmt.Println(string(out))
		return
	}

	accounts, err := api.ListAccounts(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d accounts on %s\n\n", len(accounts), cfg.BaseURL)
	for _, a := range accounts {
		full, err := api.GetAccount(ctx, a.ID)
		if err != nil {
			log.Printf("get %s: %v", a.ID, err)
			continue
		}
		fmt.Printf("%s  #%s  %s/%s  start %.0f  balance %.2f\n",
			full.ID, full.AccountNumber, full.Stage, full.Status, full.StartingBalance, full.Balance)
		if r := full.Risk; r != nil {
			eq := "n/a"
			if r.Equity != nil {
				eq = fmt.Sprintf("%.2f", *r.Equity)
			}
			fmt.Printf("  equity %s  available %.2f  daily room %s  mll room %s  remaining target %s\n",
				eq, r.AvailableBalance, fptr(r.DailyLossRoom), fptr(r.MaxDrawdownRoom), fptr(r.RemainingProfit))
		}
	}
}

func fptr(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", *v)
}
