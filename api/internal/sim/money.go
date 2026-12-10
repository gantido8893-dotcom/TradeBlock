package sim

const (
	StartingCashCents = 1_000_000 // $10,000.00
	FeeBps            = 10        // 0.1% = 10 basis points
	BpsDenom          = 10_000
	MicroDenom        = 1_000_000
	MaxRiskBps        = 200 // 2%
)

// FeeCents returns the 0.1% fee for one side, rounded half up.
func FeeCents(notionalCents int64) int64 {
	return (notionalCents*FeeBps + BpsDenom/2) / BpsDenom
}

// NotionalCents returns qty_micro * price_cents / 1_000_000, rounded half up.
func NotionalCents(qtyMicro int64, priceCents int64) int64 {
	return (qtyMicro*priceCents + MicroDenom/2) / MicroDenom
}

// PnLCents returns profit/loss for a closed long trade in cents, net of both fees.
func PnLCents(qtyMicro, entryCents, exitCents int64) int64 {
	entryNotional := NotionalCents(qtyMicro, entryCents)
	exitNotional := NotionalCents(qtyMicro, exitCents)
	entryFee := FeeCents(entryNotional)
	exitFee := FeeCents(exitNotional)
	return (exitNotional - exitFee) - (entryNotional + entryFee)
}
