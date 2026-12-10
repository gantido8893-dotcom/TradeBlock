package store

import (
	"context"
	"errors"

	"github.com/gantido8893-dotcom/TradeBlock/api/internal/sim"
	"github.com/jackc/pgx/v5"
)

type StepResult struct {
	Session Session
	Candle  *sim.Candle
	Closed  *Trade
	Open    *Trade
}

func (s *Store) Step(ctx context.Context, userID, sessionID string, expectedCursor *int) (StepResult, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return StepResult{}, err
	}
	defer tx.Rollback(ctx)

	var sess Session
	err = tx.QueryRow(ctx,
		`select id, user_id, scenario_id, cursor, cash_cents from public.sessions where id=$1 and user_id=$2 for update`,
		sessionID, userID,
	).Scan(&sess.ID, &sess.UserID, &sess.ScenarioID, &sess.Cursor, &sess.CashCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return StepResult{}, ErrNotFound
	}
	if err != nil {
		return StepResult{}, err
	}
	if expectedCursor != nil && sess.Cursor != *expectedCursor {
		return StepResult{}, ErrConflict
	}

	nextIdx := sess.Cursor + 1
	var c sim.Candle
	err = tx.QueryRow(ctx,
		`select idx, open_cents, high_cents, low_cents, close_cents from public.candles where scenario_id=$1 and idx=$2`,
		sess.ScenarioID, nextIdx,
	).Scan(&c.Idx, &c.OpenCents, &c.HighCents, &c.LowCents, &c.CloseCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return StepResult{}, sim.ErrNoNextCandle
	}
	if err != nil {
		return StepResult{}, err
	}

	var open *Trade
	var t Trade
	var stopWasLowered bool
	err = tx.QueryRow(ctx,
		`select id, session_id, qty_micro, entry_cents, exit_cents, stop_cents, initial_stop_cents, target_cents, reason, fee_cents, status, opened_idx, closed_idx, score, stop_was_lowered
		 from public.trades where session_id=$1 and status='open' limit 1 for update`, sessionID,
	).Scan(&t.ID, &t.SessionID, &t.QtyMicro, &t.EntryCents, &t.ExitCents, &t.StopCents, &t.InitialStopCents, &t.TargetCents, &t.Reason, &t.FeeCents, &t.Status, &t.OpenedIdx, &t.ClosedIdx, &t.Score, &stopWasLowered)
	if err == nil {
		open = &t
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return StepResult{}, err
	}

	var closed *Trade
	if open != nil {
		simT := toSimTrade(*open)
		exitPrice, _ := sim.EvaluateCandle(simT, c)
		if exitPrice != nil {
			exitFee := sim.FeeCents(sim.NotionalCents(open.QtyMicro, *exitPrice))
			totalFee := open.FeeCents + exitFee
			score := sim.DisciplineScore(sim.ScoreInput{
				HasStopAtEntry:   open.InitialStopCents != nil,
				RiskWithin2Pct:   open.InitialStopCents != nil && sim.RiskWithin2Pct(open.QtyMicro, open.EntryCents, *open.InitialStopCents, sim.StartingCashCents),
				StopNeverLowered: !stopWasLowered,
				HasReason:        open.Reason != "",
			})
			_, err = tx.Exec(ctx,
				`update public.trades set exit_cents=$1, fee_cents=$2, status='closed', closed_idx=$3, score=$4 where id=$5`,
				*exitPrice, totalFee, c.Idx, score, open.ID)
			if err != nil {
				return StepResult{}, err
			}
			delta := sim.ExitCashDelta(open.QtyMicro, *exitPrice)
			err = tx.QueryRow(ctx, `update public.sessions set cash_cents = cash_cents + $1 where id=$2 returning cash_cents`, delta, sessionID).Scan(&sess.CashCents)
			if err != nil {
				return StepResult{}, err
			}
			open.ExitCents = exitPrice
			open.FeeCents = totalFee
			open.Status = "closed"
			open.ClosedIdx = &c.Idx
			open.Score = &score
			closed = open
			open = nil
		}
	}

	tag, err := tx.Exec(ctx, `update public.sessions set cursor=$1 where id=$2 and cursor=$3`, nextIdx, sessionID, sess.Cursor)
	if err != nil {
		return StepResult{}, err
	}
	if tag.RowsAffected() == 0 {
		return StepResult{}, ErrConflict
	}
	sess.Cursor = nextIdx

	if err := tx.Commit(ctx); err != nil {
		return StepResult{}, err
	}
	return StepResult{Session: sess, Candle: &c, Closed: closed, Open: open}, nil
}

func (s *Store) PlaceOrder(ctx context.Context, userID, sessionID string, req sim.OrderRequest, requireStop bool) (Trade, Session, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Trade{}, Session{}, err
	}
	defer tx.Rollback(ctx)

	var sess Session
	err = tx.QueryRow(ctx,
		`select id, user_id, scenario_id, cursor, cash_cents from public.sessions where id=$1 and user_id=$2 for update`,
		sessionID, userID,
	).Scan(&sess.ID, &sess.UserID, &sess.ScenarioID, &sess.Cursor, &sess.CashCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, Session{}, ErrNotFound
	}
	if err != nil {
		return Trade{}, Session{}, err
	}

	var existingID string
	err = tx.QueryRow(ctx, `select id from public.trades where session_id=$1 and status='open' limit 1`, sessionID).Scan(&existingID)
	if err == nil {
		return Trade{}, Session{}, sim.ErrAlreadyOpenTrade
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, Session{}, err
	}

	nextIdx := sess.Cursor + 1
	var next sim.Candle
	err = tx.QueryRow(ctx,
		`select idx, open_cents, high_cents, low_cents, close_cents from public.candles where scenario_id=$1 and idx=$2`,
		sess.ScenarioID, nextIdx,
	).Scan(&next.Idx, &next.OpenCents, &next.HighCents, &next.LowCents, &next.CloseCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, Session{}, sim.ErrNoNextCandle
	}
	if err != nil {
		return Trade{}, Session{}, err
	}

	fill, err := sim.ValidateBuy(sess.CashCents, false, next, req, requireStop, true)
	if err != nil {
		return Trade{}, Session{}, err
	}
	t := sim.OpenTrade(req, fill)
	var out Trade
	err = tx.QueryRow(ctx,
		`insert into public.trades (session_id, qty_micro, entry_cents, stop_cents, initial_stop_cents, target_cents, reason, fee_cents, status, opened_idx)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,'open',$9)
		 returning id, session_id, qty_micro, entry_cents, exit_cents, stop_cents, initial_stop_cents, target_cents, reason, fee_cents, status, opened_idx, closed_idx, score`,
		sessionID, t.QtyMicro, t.EntryCents, t.StopCents, t.InitialStopCents, t.TargetCents, t.Reason, t.EntryFeeCents, t.OpenedIdx,
	).Scan(&out.ID, &out.SessionID, &out.QtyMicro, &out.EntryCents, &out.ExitCents, &out.StopCents, &out.InitialStopCents, &out.TargetCents, &out.Reason, &out.FeeCents, &out.Status, &out.OpenedIdx, &out.ClosedIdx, &out.Score)
	if err != nil {
		return Trade{}, Session{}, err
	}
	delta := sim.EntryCashDelta(t.QtyMicro, t.EntryCents)
	err = tx.QueryRow(ctx, `update public.sessions set cash_cents = cash_cents + $1 where id=$2 returning cash_cents`, delta, sessionID).Scan(&sess.CashCents)
	if err != nil {
		return Trade{}, Session{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Trade{}, Session{}, err
	}
	return out, sess, nil
}

func (s *Store) MoveStop(ctx context.Context, userID, sessionID string, newStop int64) (Trade, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Trade{}, err
	}
	defer tx.Rollback(ctx)

	var sessID string
	err = tx.QueryRow(ctx, `select id from public.sessions where id=$1 and user_id=$2 for update`, sessionID, userID).Scan(&sessID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, ErrNotFound
	}
	if err != nil {
		return Trade{}, err
	}

	var t Trade
	err = tx.QueryRow(ctx,
		`select id, session_id, qty_micro, entry_cents, exit_cents, stop_cents, initial_stop_cents, target_cents, reason, fee_cents, status, opened_idx, closed_idx, score
		 from public.trades where session_id=$1 and status='open' limit 1 for update`, sessionID,
	).Scan(&t.ID, &t.SessionID, &t.QtyMicro, &t.EntryCents, &t.ExitCents, &t.StopCents, &t.InitialStopCents, &t.TargetCents, &t.Reason, &t.FeeCents, &t.Status, &t.OpenedIdx, &t.ClosedIdx, &t.Score)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, sim.ErrNoOpenTrade
	}
	if err != nil {
		return Trade{}, err
	}
	updated, err := sim.MoveStop(toSimTrade(t), newStop)
	if err != nil {
		return Trade{}, err
	}
	_, err = tx.Exec(ctx, `update public.trades set stop_cents=$1 where id=$2`, updated.StopCents, t.ID)
	if err != nil {
		return Trade{}, err
	}
	t.StopCents = updated.StopCents
	if err := tx.Commit(ctx); err != nil {
		return Trade{}, err
	}
	return t, nil
}

func (s *Store) CloseTrade(ctx context.Context, userID, sessionID string) (Trade, Session, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Trade{}, Session{}, err
	}
	defer tx.Rollback(ctx)

	var sess Session
	err = tx.QueryRow(ctx,
		`select id, user_id, scenario_id, cursor, cash_cents from public.sessions where id=$1 and user_id=$2 for update`,
		sessionID, userID,
	).Scan(&sess.ID, &sess.UserID, &sess.ScenarioID, &sess.Cursor, &sess.CashCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, Session{}, ErrNotFound
	}
	if err != nil {
		return Trade{}, Session{}, err
	}

	var t Trade
	var stopWasLowered bool
	err = tx.QueryRow(ctx,
		`select id, session_id, qty_micro, entry_cents, exit_cents, stop_cents, initial_stop_cents, target_cents, reason, fee_cents, status, opened_idx, closed_idx, score, stop_was_lowered
		 from public.trades where session_id=$1 and status='open' limit 1 for update`, sessionID,
	).Scan(&t.ID, &t.SessionID, &t.QtyMicro, &t.EntryCents, &t.ExitCents, &t.StopCents, &t.InitialStopCents, &t.TargetCents, &t.Reason, &t.FeeCents, &t.Status, &t.OpenedIdx, &t.ClosedIdx, &t.Score, &stopWasLowered)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, Session{}, sim.ErrNoOpenTrade
	}
	if err != nil {
		return Trade{}, Session{}, err
	}

	nextIdx := sess.Cursor + 1
	var next sim.Candle
	err = tx.QueryRow(ctx,
		`select idx, open_cents, high_cents, low_cents, close_cents from public.candles where scenario_id=$1 and idx=$2`,
		sess.ScenarioID, nextIdx,
	).Scan(&next.Idx, &next.OpenCents, &next.HighCents, &next.LowCents, &next.CloseCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trade{}, Session{}, sim.ErrNoNextCandle
	}
	if err != nil {
		return Trade{}, Session{}, err
	}

	exitPrice := next.OpenCents
	exitFee := sim.FeeCents(sim.NotionalCents(t.QtyMicro, exitPrice))
	totalFee := t.FeeCents + exitFee
	score := sim.DisciplineScore(sim.ScoreInput{
		HasStopAtEntry:   t.InitialStopCents != nil,
		RiskWithin2Pct:   t.InitialStopCents != nil && sim.RiskWithin2Pct(t.QtyMicro, t.EntryCents, *t.InitialStopCents, sim.StartingCashCents),
		StopNeverLowered: !stopWasLowered,
		HasReason:        t.Reason != "",
	})
	_, err = tx.Exec(ctx,
		`update public.trades set exit_cents=$1, fee_cents=$2, status='closed', closed_idx=$3, score=$4 where id=$5`,
		exitPrice, totalFee, next.Idx, score, t.ID)
	if err != nil {
		return Trade{}, Session{}, err
	}
	delta := sim.ExitCashDelta(t.QtyMicro, exitPrice)
	err = tx.QueryRow(ctx, `update public.sessions set cash_cents = cash_cents + $1 where id=$2 returning cash_cents`, delta, sessionID).Scan(&sess.CashCents)
	if err != nil {
		return Trade{}, Session{}, err
	}
	t.ExitCents = &exitPrice
	t.FeeCents = totalFee
	t.Status = "closed"
	t.ClosedIdx = &next.Idx
	t.Score = &score

	if err := tx.Commit(ctx); err != nil {
		return Trade{}, Session{}, err
	}
	return t, sess, nil
}

func toSimTrade(t Trade) sim.Trade {
	return sim.Trade{
		QtyMicro:         t.QtyMicro,
		EntryCents:       t.EntryCents,
		ExitCents:        t.ExitCents,
		StopCents:        t.StopCents,
		InitialStopCents: t.InitialStopCents,
		TargetCents:      t.TargetCents,
		Reason:           t.Reason,
		EntryFeeCents:    t.FeeCents,
		Status:           t.Status,
		OpenedIdx:        t.OpenedIdx,
		ClosedIdx:        t.ClosedIdx,
		// StopWasLowered is not persisted; we only block lowering and score based on "never moved lower" as no-lower-move action in this version.
	}
}
