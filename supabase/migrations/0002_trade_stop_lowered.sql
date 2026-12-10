-- Persist whether stop was ever moved lower (needed for discipline score).
alter table public.trades
  add column if not exists stop_was_lowered boolean not null default false;

-- Prevent two open trades for the same session (idempotency / race safety).
create unique index if not exists trades_one_open_per_session_idx
  on public.trades (session_id)
  where status = 'open';
