package sim

type ScoreInput struct {
	HasStopAtEntry   bool
	RiskWithin2Pct   bool
	StopNeverLowered bool
	HasReason        bool
}

// DisciplineScore returns a 0-100 process score. Never based on profit.
func DisciplineScore(in ScoreInput) int {
	score := 0
	if in.HasStopAtEntry {
		score += 30
	}
	if in.RiskWithin2Pct {
		score += 30
	}
	if in.StopNeverLowered {
		score += 25
	}
	if in.HasReason {
		score += 15
	}
	return score
}

// RiskWithin2Pct reports whether max loss at initial stop is <= 2% of starting balance.
// Risk is based on entry-to-stop distance plus fees on both sides.
func RiskWithin2Pct(qtyMicro, entryCents, stopCents, balanceCents int64) bool {
	if stopCents >= entryCents || qtyMicro <= 0 || balanceCents <= 0 {
		return false
	}
	entryNotional := NotionalCents(qtyMicro, entryCents)
	stopNotional := NotionalCents(qtyMicro, stopCents)
	entryFee := FeeCents(entryNotional)
	exitFee := FeeCents(stopNotional)
	loss := (entryNotional + entryFee) - (stopNotional - exitFee)
	maxRisk := (balanceCents*MaxRiskBps + BpsDenom/2) / BpsDenom
	return loss <= maxRisk
}
