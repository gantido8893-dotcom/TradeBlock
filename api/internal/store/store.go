package store

import (
	"context"
	"errors"
	"time"

	"github.com/gantido8893-dotcom/TradeBlock/api/internal/sim"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("conflict")

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	// Supabase transaction pooler requires simple protocol (no prepared statements).
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 5
	cfg.MaxConnLifetime = 30 * time.Minute
	return pgxpool.NewWithConfig(ctx, cfg)
}

type Session struct {
	ID         string
	UserID     string
	ScenarioID string
	Cursor     int
	CashCents  int64
}

type Trade struct {
	ID               string
	SessionID        string
	QtyMicro         int64
	EntryCents       int64
	ExitCents        *int64
	StopCents        *int64
	InitialStopCents *int64
	TargetCents      *int64
	Reason           string
	FeeCents         int64
	Status           string
	OpenedIdx        int
	ClosedIdx        *int
	Score            *int
}

type Candle = sim.Candle

func (s *Store) CreateSession(ctx context.Context, userID, scenarioID string) (Session, error) {
	var out Session
	err := s.pool.QueryRow(ctx,
		`insert into public.sessions (user_id, scenario_id, cursor, cash_cents)
		 values ($1,$2,0,$3) returning id, user_id, scenario_id, cursor, cash_cents`,
		userID, scenarioID, sim.StartingCashCents,
	).Scan(&out.ID, &out.UserID, &out.ScenarioID, &out.Cursor, &out.CashCents)
	return out, err
}

func (s *Store) GetSession(ctx context.Context, userID, sessionID string) (Session, error) {
	var out Session
	err := s.pool.QueryRow(ctx,
		`select id, user_id, scenario_id, cursor, cash_cents from public.sessions where id=$1 and user_id=$2`,
		sessionID, userID,
	).Scan(&out.ID, &out.UserID, &out.ScenarioID, &out.Cursor, &out.CashCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	return out, err
}

func (s *Store) CandlesUpToCursor(ctx context.Context, scenarioID string, cursor int) ([]Candle, error) {
	rows, err := s.pool.Query(ctx,
		`select idx, open_cents, high_cents, low_cents, close_cents
		 from public.candles where scenario_id=$1 and idx <= $2 order by idx asc`, scenarioID, cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Candle
	for rows.Next() {
		var c Candle
		if err := rows.Scan(&c.Idx, &c.OpenCents, &c.HighCents, &c.LowCents, &c.CloseCents); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CandleAt(ctx context.Context, scenarioID string, idx int) (Candle, error) {
	var c Candle
	err := s.pool.QueryRow(ctx,
		`select idx, open_cents, high_cents, low_cents, close_cents from public.candles where scenario_id=$1 and idx=$2`,
		scenarioID, idx,
	).Scan(&c.Idx, &c.OpenCents, &c.HighCents, &c.LowCents, &c.CloseCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Candle{}, ErrNotFound
	}
	return c, err
}

func (s *Store) OpenTrade(ctx context.Context, sessionID string) (*Trade, error) {
	var t Trade
	err := s.pool.QueryRow(ctx,
		`select id, session_id, qty_micro, entry_cents, exit_cents, stop_cents, initial_stop_cents, target_cents, reason, fee_cents, status, opened_idx, closed_idx, score
		 from public.trades where session_id=$1 and status='open' limit 1`, sessionID,
	).Scan(&t.ID, &t.SessionID, &t.QtyMicro, &t.EntryCents, &t.ExitCents, &t.StopCents, &t.InitialStopCents, &t.TargetCents, &t.Reason, &t.FeeCents, &t.Status, &t.OpenedIdx, &t.ClosedIdx, &t.Score)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) ClosedTrades(ctx context.Context, sessionID string) ([]Trade, error) {
	rows, err := s.pool.Query(ctx,
		`select id, session_id, qty_micro, entry_cents, exit_cents, stop_cents, initial_stop_cents, target_cents, reason, fee_cents, status, opened_idx, closed_idx, score
		 from public.trades where session_id=$1 and status='closed' order by closed_idx asc`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Trade
	for rows.Next() {
		var t Trade
		if err := rows.Scan(&t.ID, &t.SessionID, &t.QtyMicro, &t.EntryCents, &t.ExitCents, &t.StopCents, &t.InitialStopCents, &t.TargetCents, &t.Reason, &t.FeeCents, &t.Status, &t.OpenedIdx, &t.ClosedIdx, &t.Score); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetProgress(ctx context.Context, userID string) ([]int, error) {
	rows, err := s.pool.Query(ctx, `select mission_id from public.mission_progress where user_id=$1 order by mission_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) CompleteMission(ctx context.Context, userID string, missionID int) error {
	_, err := s.pool.Exec(ctx,
		`insert into public.mission_progress (user_id, mission_id) values ($1,$2) on conflict do nothing`, userID, missionID)
	return err
}
