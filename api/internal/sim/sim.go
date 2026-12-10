package sim

import "errors"

// Package sim contains pure trading simulation logic.
// Money is integer cents and quantity is integer millionths. No floats for money.

type Candle struct {
	Idx        int
	OpenCents  int64
	HighCents  int64
	LowCents   int64
	CloseCents int64
}

type OrderRequest struct {
	QtyMicro    int64
	Reason      string
	StopCents   *int64
	TargetCents *int64
}

type Trade struct {
	QtyMicro         int64
	EntryCents       int64
	ExitCents        *int64
	StopCents        *int64
	InitialStopCents *int64
	TargetCents      *int64
	Reason           string
	EntryFeeCents    int64
	ExitFeeCents     int64
	Status           string // "open" or "closed"
	OpenedIdx        int
	ClosedIdx        *int
	StopWasLowered   bool
}

type Fill struct {
	PriceCents int64
	FeeCents   int64
	Idx        int
}

var (
	ErrNoNextCandle     = errors.New("no next candle")
	ErrAlreadyOpenTrade = errors.New("an open trade already exists")
	ErrQty              = errors.New("quantity must be greater than zero")
	ErrInsufficientCash = errors.New("not enough cash for this order")
	ErrBadStop          = errors.New("stop loss must be below entry price")
	ErrBadTarget        = errors.New("target must be above entry price")
	ErrNoOpenTrade      = errors.New("no open trade")
	ErrReasonRequired   = errors.New("reason is required")
	ErrStopRequired     = errors.New("stop loss is required")
	ErrStopLowered      = errors.New("stop loss cannot be moved lower")
)

// ValidateBuy checks an order against current cash and the next candle's open.
// It returns the entry fill on success. It does not mutate state.
func ValidateBuy(cashCents int64, hasOpenTrade bool, next Candle, req OrderRequest, requireStop bool, requireReason bool) (Fill, error) {
	if hasOpenTrade {
		return Fill{}, ErrAlreadyOpenTrade
	}
	if req.QtyMicro <= 0 {
		return Fill{}, ErrQty
	}
	if requireReason && req.Reason == "" {
		return Fill{}, ErrReasonRequired
	}
	entry := next.OpenCents
	if requireStop && req.StopCents == nil {
		return Fill{}, ErrStopRequired
	}
	if req.StopCents != nil && *req.StopCents >= entry {
		return Fill{}, ErrBadStop
	}
	if req.TargetCents != nil && *req.TargetCents <= entry {
		return Fill{}, ErrBadTarget
	}
	notional := NotionalCents(req.QtyMicro, entry)
	fee := FeeCents(notional)
	total := notional + fee
	if total > cashCents {
		return Fill{}, ErrInsufficientCash
	}
	return Fill{PriceCents: entry, FeeCents: fee, Idx: next.Idx}, nil
}

// OpenTrade creates an open trade from a validated fill.
func OpenTrade(req OrderRequest, fill Fill) Trade {
	t := Trade{
		QtyMicro:         req.QtyMicro,
		EntryCents:       fill.PriceCents,
		StopCents:        req.StopCents,
		InitialStopCents: req.StopCents,
		TargetCents:      req.TargetCents,
		Reason:           req.Reason,
		EntryFeeCents:    fill.FeeCents,
		Status:           "open",
		OpenedIdx:        fill.Idx,
	}
	return t
}

// EntryCashDelta returns the cash change when a buy fills (negative).
func EntryCashDelta(qtyMicro, entryCents int64) int64 {
	notional := NotionalCents(qtyMicro, entryCents)
	return -(notional + FeeCents(notional))
}

// ExitCashDelta returns the cash change when a trade closes (positive).
func ExitCashDelta(qtyMicro, exitCents int64) int64 {
	notional := NotionalCents(qtyMicro, exitCents)
	return notional - FeeCents(notional)
}

// EvaluateCandle checks stop/target on a candle for an open trade.
// If both are hit on the same candle, stop wins.
// Stop fill: lower of open and stop. Target fill: higher of open and target.
func EvaluateCandle(t Trade, c Candle) (exitPrice *int64, exitKind string) {
	if t.Status != "open" {
		return nil, ""
	}
	stopHit := t.StopCents != nil && c.LowCents <= *t.StopCents
	targetHit := t.TargetCents != nil && c.HighCents >= *t.TargetCents

	if stopHit {
		price := *t.StopCents
		if c.OpenCents < price {
			price = c.OpenCents
		}
		return &price, "stop"
	}
	if targetHit {
		price := *t.TargetCents
		if c.OpenCents > price {
			price = c.OpenCents
		}
		return &price, "target"
	}
	return nil, ""
}

// CloseTrade closes a trade at the given price/index.
func CloseTrade(t Trade, priceCents int64, idx int) Trade {
	exitFee := FeeCents(NotionalCents(t.QtyMicro, priceCents))
	t.ExitCents = &priceCents
	t.ExitFeeCents = exitFee
	t.Status = "closed"
	t.ClosedIdx = &idx
	return t
}

// MoveStop moves stop loss up/tighten only. Lowering the stop is not allowed.
func MoveStop(t Trade, newStop int64) (Trade, error) {
	if t.Status != "open" {
		return t, ErrNoOpenTrade
	}
	if newStop >= t.EntryCents {
		return t, ErrBadStop
	}
	if t.StopCents != nil && newStop < *t.StopCents {
		return t, ErrStopLowered
	}
	t.StopCents = &newStop
	return t, nil
}
