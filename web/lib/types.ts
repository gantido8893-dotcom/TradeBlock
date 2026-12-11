export type Candle = {
  idx: number;
  open_cents: number;
  high_cents: number;
  low_cents: number;
  close_cents: number;
};

export type Session = {
  id: string;
  scenario_id: string;
  cursor: number;
  cash_cents: number;
};

export type Trade = {
  id: string;
  session_id: string;
  qty_micro: number;
  entry_cents: number;
  exit_cents: number | null;
  stop_cents: number | null;
  initial_stop_cents: number | null;
  target_cents: number | null;
  reason: string;
  fee_cents: number;
  status: "open" | "closed";
  opened_idx: number;
  closed_idx: number | null;
  score: number | null;
};

export type ApiError = { error: { code: string; message: string } };
