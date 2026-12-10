package sim

import "testing"

func ptrI64(v int64) *int64 { return &v }

func TestFeeCentsHalfUp(t *testing.T) {
	// $100.00 notional => $0.10 fee
	if got := FeeCents(10000); got != 10 {
		t.Fatalf("fee=%d want=10", got)
	}
	// rounding half up: 1 cent notional => 0.001 rounds? (1*10+5000)/10000=0
	if got := FeeCents(1); got != 0 {
		t.Fatalf("fee=%d want=0", got)
	}
	// 5000 cents notional => 5 cents
	if got := FeeCents(5000); got != 5 {
		t.Fatalf("fee=%d want=5", got)
	}
}

func TestNotionalCents(t *testing.T) {
	// 1 unit (1_000_000 micro) at $100.00 => 10000 cents
	if got := NotionalCents(1_000_000, 10000); got != 10000 {
		t.Fatalf("notional=%d want=10000", got)
	}
	// 0.5 units at $100.00 => 5000 cents
	if got := NotionalCents(500_000, 10000); got != 5000 {
		t.Fatalf("notional=%d want=5000", got)
	}
}

func TestValidateBuySuccessAndCashDelta(t *testing.T) {
	next := Candle{Idx: 5, OpenCents: 10000, HighCents: 10100, LowCents: 9900, CloseCents: 10050}
	stop := int64(9800)
	fill, err := ValidateBuy(StartingCashCents, false, next, OrderRequest{
		QtyMicro:  1_000_000,
		Reason:    "test",
		StopCents: &stop,
	}, true, true)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if fill.PriceCents != 10000 || fill.Idx != 5 || fill.FeeCents != 10 {
		t.Fatalf("fill=%+v", fill)
	}
	if delta := EntryCashDelta(1_000_000, 10000); delta != -10010 {
		t.Fatalf("delta=%d want=-10010", delta)
	}
}

func TestValidateBuyRejectsInsufficientCash(t *testing.T) {
	next := Candle{Idx: 1, OpenCents: 10000}
	_, err := ValidateBuy(5000, false, next, OrderRequest{QtyMicro: 1_000_000, Reason: "x", StopCents: ptrI64(9000)}, true, true)
	if err != ErrInsufficientCash {
		t.Fatalf("err=%v want=%v", err, ErrInsufficientCash)
	}
}

func TestValidateBuyRejectsBadStopAndTarget(t *testing.T) {
	next := Candle{Idx: 1, OpenCents: 10000}
	_, err := ValidateBuy(StartingCashCents, false, next, OrderRequest{QtyMicro: 1_000_000, Reason: "x", StopCents: ptrI64(10000)}, true, true)
	if err != ErrBadStop {
		t.Fatalf("err=%v want=%v", err, ErrBadStop)
	}
	_, err = ValidateBuy(StartingCashCents, false, next, OrderRequest{QtyMicro: 1_000_000, Reason: "x", StopCents: ptrI64(9000), TargetCents: ptrI64(9900)}, true, true)
	if err != ErrBadTarget {
		t.Fatalf("err=%v want=%v", err, ErrBadTarget)
	}
}

func TestValidateBuyRequiresStopAndReasonInMission(t *testing.T) {
	next := Candle{Idx: 1, OpenCents: 10000}
	_, err := ValidateBuy(StartingCashCents, false, next, OrderRequest{QtyMicro: 1_000_000, Reason: ""}, false, true)
	if err != ErrReasonRequired {
		t.Fatalf("err=%v want=%v", err, ErrReasonRequired)
	}
	_, err = ValidateBuy(StartingCashCents, false, next, OrderRequest{QtyMicro: 1_000_000, Reason: "ok"}, true, true)
	if err != ErrStopRequired {
		t.Fatalf("err=%v want=%v", err, ErrStopRequired)
	}
}

func TestValidateBuyRejectsWhenOpenTradeExists(t *testing.T) {
	next := Candle{Idx: 1, OpenCents: 10000}
	_, err := ValidateBuy(StartingCashCents, true, next, OrderRequest{QtyMicro: 1_000_000, Reason: "x", StopCents: ptrI64(9000)}, true, true)
	if err != ErrAlreadyOpenTrade {
		t.Fatalf("err=%v want=%v", err, ErrAlreadyOpenTrade)
	}
}

func TestEvaluateCandleStopWinsOverTarget(t *testing.T) {
	stop := int64(9900)
	target := int64(10100)
	tr := Trade{Status: "open", StopCents: &stop, TargetCents: &target}
	// Candle hits both (low <= stop, high >= target)
	price, kind := EvaluateCandle(tr, Candle{Idx: 7, OpenCents: 10000, HighCents: 10200, LowCents: 9800, CloseCents: 10000})
	if kind != "stop" || price == nil || *price != 9900 {
		t.Fatalf("kind=%s price=%v want stop@9900", kind, price)
	}
}

func TestEvaluateCandleStopFillUsesLowerOfOpenAndStop(t *testing.T) {
	stop := int64(9900)
	tr := Trade{Status: "open", StopCents: &stop}
	// Gap down: open below stop => fill at open (worse for long, lower).
	price, kind := EvaluateCandle(tr, Candle{Idx: 7, OpenCents: 9800, HighCents: 9850, LowCents: 9700, CloseCents: 9750})
	if kind != "stop" || *price != 9800 {
		t.Fatalf("kind=%s price=%v want stop@9800", kind, price)
	}
}

func TestEvaluateCandleTargetFillUsesHigherOfOpenAndTarget(t *testing.T) {
	target := int64(10100)
	tr := Trade{Status: "open", TargetCents: &target}
	// Gap up: open above target => fill at open.
	price, kind := EvaluateCandle(tr, Candle{Idx: 7, OpenCents: 10200, HighCents: 10300, LowCents: 10150, CloseCents: 10250})
	if kind != "target" || *price != 10200 {
		t.Fatalf("kind=%s price=%v want target@10200", kind, price)
	}
}

func TestEvaluateCandleNoHit(t *testing.T) {
	stop := int64(9900)
	target := int64(10100)
	tr := Trade{Status: "open", StopCents: &stop, TargetCents: &target}
	price, kind := EvaluateCandle(tr, Candle{Idx: 7, OpenCents: 10000, HighCents: 10050, LowCents: 9950, CloseCents: 10020})
	if kind != "" || price != nil {
		t.Fatalf("expected no hit got kind=%s price=%v", kind, price)
	}
}

func TestMoveStopCannotLower(t *testing.T) {
	stop := int64(9900)
	tr := Trade{Status: "open", EntryCents: 10000, StopCents: &stop}
	tr2, err := MoveStop(tr, 9950)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if tr2.StopCents == nil || *tr2.StopCents != 9950 || tr2.StopWasLowered {
		t.Fatalf("trade=%+v", tr2)
	}
	_, err = MoveStop(tr2, 9920)
	if err != ErrStopLowered {
		t.Fatalf("err=%v want=%v", err, ErrStopLowered)
	}
}

func TestMoveStopRejectsAboveEntry(t *testing.T) {
	stop := int64(9900)
	tr := Trade{Status: "open", EntryCents: 10000, StopCents: &stop}
	_, err := MoveStop(tr, 10000)
	if err != ErrBadStop {
		t.Fatalf("err=%v want=%v", err, ErrBadStop)
	}
}

func TestDisciplineScore(t *testing.T) {
	if got := DisciplineScore(ScoreInput{HasStopAtEntry: true, RiskWithin2Pct: true, StopNeverLowered: true, HasReason: true}); got != 100 {
		t.Fatalf("got=%d want=100", got)
	}
	if got := DisciplineScore(ScoreInput{}); got != 0 {
		t.Fatalf("got=%d want=0", got)
	}
	if got := DisciplineScore(ScoreInput{HasStopAtEntry: true, HasReason: true}); got != 45 {
		t.Fatalf("got=%d want=45", got)
	}
}

func TestRiskWithin2Pct(t *testing.T) {
	// $10,000 balance => 2% = $200 = 20000 cents
	// 1 unit, entry 10000, stop 9800 => price risk 200 cents + fees (~10+10)=~220 cents. Within 20000.
	if !RiskWithin2Pct(1_000_000, 10000, 9800, StartingCashCents) {
		t.Fatalf("expected within risk")
	}
	// Huge position should fail.
	if RiskWithin2Pct(100_000_000, 10000, 9800, StartingCashCents) {
		t.Fatalf("expected over risk")
	}
}
