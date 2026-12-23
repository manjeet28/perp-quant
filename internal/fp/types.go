package fp

import "encoding/json"

type Account struct {
	ID              string       `json:"id"`
	AccountNumber   string       `json:"account_number"`
	Name            string       `json:"name"`
	Stage           string       `json:"stage"`
	Status          string       `json:"status"`
	StartingBalance float64      `json:"starting_balance"`
	Balance         float64      `json:"balance"`
	CreatedAt       float64      `json:"created_at"`
	Risk            *AccountRisk `json:"risk,omitempty"`
}

type AccountRisk struct {
	ObservedAt       float64  `json:"observed_at"`
	MarksComplete    bool     `json:"marks_complete"`
	MissingMarkets   []string `json:"missing_markets"`
	Equity           *float64 `json:"equity"`
	UnrealizedPnl    *float64 `json:"unrealized_pnl"`
	MarginUsed       float64  `json:"margin_used"`
	AvailableBalance float64  `json:"available_balance"`
	GrossExposure    *float64 `json:"gross_exposure"`
	DailyLossFloor   *float64 `json:"daily_loss_floor"`
	MaxDrawdownFloor *float64 `json:"max_drawdown_floor"`
	DailyLossRoom    *float64 `json:"daily_loss_room"`
	MaxDrawdownRoom  *float64 `json:"max_drawdown_room"`
	RemainingProfit  *float64 `json:"remaining_profit"`
}

type Market struct {
	MarketID       string  `json:"market_id"`
	Provider       string  `json:"provider"`
	Symbol         string  `json:"symbol"`
	Coin           string  `json:"coin"`
	SizeDecimals   int     `json:"size_decimals"`
	MaxLeverage    float64 `json:"max_leverage"`
	MarketType     string  `json:"market_type"`
	Category       string  `json:"category"`
	TradingEnabled bool    `json:"trading_enabled"`
	ReduceOnly     bool    `json:"reduce_only"`
}

type Quote struct {
	MarketID           string  `json:"market_id"`
	Bid                float64 `json:"bid"`
	Ask                float64 `json:"ask"`
	Mid                float64 `json:"mid"`
	Time               float64 `json:"time"`
	Fillable           *bool   `json:"fillable,omitempty"`
	UnfillableReason   string  `json:"unfillable_reason,omitempty"`
	EstimatedFillPrice float64 `json:"estimated_fill_price,omitempty"`
	EstimatedNotional  float64 `json:"estimated_notional,omitempty"`
	EstimatedFee       float64 `json:"estimated_fee,omitempty"`
	FeeBps             float64 `json:"fee_bps,omitempty"`
}

type Position struct {
	ID          string  `json:"id"`
	AccountID   string  `json:"account_id"`
	MarketID    string  `json:"market_id"`
	Side        string  `json:"side"`
	Size        float64 `json:"size"`
	EntryPrice  float64 `json:"entry_price"`
	Leverage    float64 `json:"leverage"`
	MarginMode  string  `json:"margin_mode"`
	Status      string  `json:"status"`
	OpenedAt    float64 `json:"opened_at"`
	ClosedAt    float64 `json:"closed_at,omitempty"`
	ExitPrice   float64 `json:"exit_price,omitempty"`
	RealizedPnl float64 `json:"realized_pnl,omitempty"`
	Fees        float64 `json:"fees,omitempty"`
	Funding     float64 `json:"funding,omitempty"`
}

type Order struct {
	ID               string  `json:"id"`
	ClientOrderID    string  `json:"client_order_id,omitempty"`
	AccountID        string  `json:"account_id"`
	MarketID         string  `json:"market_id"`
	Type             string  `json:"type"`
	Mode             string  `json:"mode"`
	Side             string  `json:"side"`
	Size             float64 `json:"size"`
	FilledSize       float64 `json:"filled_size,omitempty"`
	ExpectedPrice    float64 `json:"expected_price"`
	FillPrice        float64 `json:"fill_price,omitempty"`
	Notional         float64 `json:"notional,omitempty"`
	Fee              float64 `json:"fee,omitempty"`
	RealizedPnl      float64 `json:"realized_pnl,omitempty"`
	Leverage         float64 `json:"leverage"`
	MarginMode       string  `json:"margin_mode"`
	ReduceOnly       bool    `json:"reduce_only"`
	Status           string  `json:"status"`
	RejectReason     string  `json:"reject_reason,omitempty"`
	RejectRuleID     string  `json:"reject_rule_id,omitempty"`
	LiquidityRole    string  `json:"liquidity_role,omitempty"`
	TriggerPrice     float64 `json:"trigger_price,omitempty"`
	LimitPrice       float64 `json:"limit_price,omitempty"`
	TargetPositionID string  `json:"target_position_id,omitempty"`
	RequestedAt      float64 `json:"requested_at"`
	SettledAt        float64 `json:"settled_at,omitempty"`
}

type ExitSnapshot struct {
	OrderID       string  `json:"order_id"`
	ExecutionType string  `json:"execution_type,omitempty"`
	Price         float64 `json:"price"`
	Size          float64 `json:"size"`
}

type ExitOp struct {
	Kind          string  `json:"kind"`
	OrderID       string  `json:"order_id,omitempty"`
	Group         string  `json:"group,omitempty"`
	ExecutionType string  `json:"execution_type,omitempty"`
	Price         float64 `json:"price,omitempty"`
	Size          float64 `json:"size,omitempty"`
}

type CreateOrderRequest struct {
	ClientOrderID        string  `json:"client_order_id,omitempty"`
	Type                 string  `json:"type,omitempty"`
	AccountID            string  `json:"account_id"`
	MarketID             string  `json:"market_id"`
	Side                 string  `json:"side"`
	Size                 float64 `json:"size"`
	ExpectedPrice        float64 `json:"expected_price,omitempty"`
	Leverage             float64 `json:"leverage"`
	MarginMode           string  `json:"margin_mode"`
	SlippageToleranceBps float64 `json:"slippage_tolerance_bps,omitempty"`
	ReduceOnly           bool    `json:"reduce_only,omitempty"`
	TakeProfitPrice      float64 `json:"take_profit_price,omitempty"`
	StopLossPrice        float64 `json:"stop_loss_price,omitempty"`
	TriggerPrice         float64 `json:"trigger_price,omitempty"`
	LimitPrice           float64 `json:"limit_price,omitempty"`
	TimeInForce          string  `json:"time_in_force,omitempty"`
}

type TradingPolicy struct {
	AccountID                 string          `json:"account_id"`
	ObservedAt                float64         `json:"observed_at"`
	Status                    string          `json:"status"`
	Stage                     string          `json:"stage"`
	ManualTradingBlocked      bool            `json:"manual_trading_blocked"`
	OpeningExposureRestricted bool            `json:"opening_exposure_restricted"`
	PayoutPending             bool            `json:"payout_pending"`
	Limits                    PolicyLimits    `json:"limits"`
	AccountRules              []AccountRule   `json:"account_rules"`
	MaximumTotalNotionalUsd   *float64        `json:"maximum_total_notional_usd"`
	TradingHalt               json.RawMessage `json:"trading_halt"`
	Restriction               json.RawMessage `json:"restriction"`
}

type PolicyLimits struct {
	TradesPerMinute     float64 `json:"trades_per_minute"`
	TradesPerHour       float64 `json:"trades_per_hour"`
	TradesPerDay        float64 `json:"trades_per_day"`
	OrderCooldownMs     float64 `json:"order_cooldown_ms"`
	MaxOpenPositions    float64 `json:"max_open_positions"`
	MaxPositionValueUsd float64 `json:"max_position_value_usd"`
	MinOrderNotionalUsd float64 `json:"min_order_notional_usd"`
	MaxBookStalenessMs  float64 `json:"max_book_staleness_ms"`
	MaxRestingOrders    float64 `json:"max_resting_orders"`
}

type AccountRule struct {
	ID         string         `json:"id"`
	Parameters map[string]any `json:"parameters"`
}

type APIError struct {
	Status    int
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	OrderID   string `json:"order_id,omitempty"`
	RuleID    string `json:"rule_id,omitempty"`
	Details   []struct {
		Field string `json:"field"`
		Issue string `json:"issue"`
	} `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	msg := "fp: " + e.Code + ": " + e.Message
	if e.RuleID != "" {
		msg += " [rule: " + e.RuleID + "]"
	}
	for _, d := range e.Details {
		msg += " [" + d.Field + ": " + d.Issue + "]"
	}
	return msg
}
