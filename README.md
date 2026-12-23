# perp-quant

Systematic multi-signal trading system for MyFundedPerps prop accounts.
Go end-to-end: the same signal and execution-model code runs in backtests,
sandbox forward tests, and (eventually) live evaluation accounts.

## Design

MyFundedPerps publishes its entire execution model — market orders fill at
mark (venue-book mid) ± a fixed slippage schedule, flat commissions, hourly
swap — so `internal/execsim` replicates it exactly and the backtester is a
high-fidelity twin of the platform engine. The risk envelope (`internal/risk`)
enforces the prop rules locally (daily loss from NY-midnight equity anchor,
static max drawdown, safety buffers, notional caps) before any order is sent;
the platform's own checks are the backstop, never the first line.

```
cmd/capture    subscribe WS candles + market stats, journal to data/ (run for days)
cmd/backtest   replay journaled candles through engine + execsim, report stats
cmd/forward    same engine against the sandbox REST API (dry-run by default)
cmd/account    inspect accounts, risk snapshots, trading policy

internal/core      shared types
internal/config    yaml config
internal/fp        REST client: idempotency keys, retries, 30-writes/min pacer
internal/fp/stream public market-data WebSocket client
internal/execsim   platform fill model: slippage tiers, fees, hourly swap
internal/risk      rule envelope and gates
internal/signal    signal interface and implementations (no claimed edge)
internal/engine    candle -> ensemble -> target -> gated orders
internal/store     gzipped NDJSON candle/stats journals
tests/             all tests live here
```

## Workflow

1. `cp config.example.yaml config.yaml`, create a **Test (Sandbox)** API key at
   myfundedperpetuals.com/settings?section=api-keys, `export FP_API_KEY=fp_test_...`
2. `go run ./cmd/account` — verify connectivity and sandbox accounts.
3. `go run ./cmd/capture` — leave running to build the candle/stats journal.
4. `go run ./cmd/backtest -coin BTCUSDT -interval 1m` — iterate on signals.
5. `go run ./cmd/forward` — dry-run decisions against live sandbox data;
   add `-live` to place real sandbox orders.
6. Only after multi-day forward results hold up: live key, live base_url,
   real challenge account.

## Platform constraints baked in

- Trading writes 30/min per key (client-side token bucket matches).
- No private account stream: REST reconciliation, equity snapshot cached 15s.
- Idempotency-Key on every create/close; client_order_id for recovery.
- Daily loss resets midnight America/New_York; loss rules use equity,
  profit target uses realized balance.

## Tests

    go test ./tests/...

## Secrets

API keys are read from the environment variable named by `api_key_env`, or from
`api_key_file` (default `~/.config/perpquant/api-key`). Every `config*.yaml`
except the example is gitignored, because real configs hold account ids.

## Disclaimer

Research code, not financial advice. `-live` places real orders on whichever
account the config points to.
