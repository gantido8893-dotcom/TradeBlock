-- TradeBlock initial schema
-- Money: integer cents. Quantity: integer millionths. No floats for money.

create extension if not exists pgcrypto;

create table if not exists public.candles (
  scenario_id text not null,
  idx integer not null check (idx >= 0),
  open_cents integer not null check (open_cents > 0),
  high_cents integer not null check (high_cents > 0),
  low_cents integer not null check (low_cents > 0),
  close_cents integer not null check (close_cents > 0),
  primary key (scenario_id, idx),
  check (high_cents >= greatest(open_cents, close_cents)),
  check (low_cents <= least(open_cents, close_cents)),
  check (low_cents <= high_cents)
);

create table if not exists public.sessions (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null,
  scenario_id text not null,
  cursor integer not null default 0 check (cursor >= 0),
  cash_cents integer not null check (cash_cents >= 0),
  created_at timestamptz not null default now()
);

create table if not exists public.trades (
  id uuid primary key default gen_random_uuid(),
  session_id uuid not null references public.sessions(id) on delete cascade,
  qty_micro integer not null check (qty_micro > 0),
  entry_cents integer not null check (entry_cents > 0),
  exit_cents integer,
  stop_cents integer check (stop_cents is null or stop_cents > 0),
  initial_stop_cents integer check (initial_stop_cents is null or initial_stop_cents > 0),
  target_cents integer check (target_cents is null or target_cents > 0),
  reason text not null default '',
  fee_cents integer not null default 0 check (fee_cents >= 0),
  status text not null check (status in ('open', 'closed')),
  opened_idx integer not null check (opened_idx >= 0),
  closed_idx integer check (closed_idx is null or closed_idx >= 0),
  score integer check (score is null or (score >= 0 and score <= 100)),
  created_at timestamptz not null default now()
);

create table if not exists public.mission_progress (
  user_id uuid not null,
  mission_id integer not null check (mission_id between 1 and 3),
  completed_at timestamptz not null default now(),
  primary key (user_id, mission_id)
);

create index if not exists sessions_user_id_idx on public.sessions(user_id);
create index if not exists trades_session_id_idx on public.trades(session_id);
create index if not exists mission_progress_user_id_idx on public.mission_progress(user_id);

-- RLS: enabled on every table.
alter table public.candles enable row level security;
alter table public.sessions enable row level security;
alter table public.trades enable row level security;
alter table public.mission_progress enable row level security;

-- Candles: NO client read policy (future must never reach browser).
-- No policies intentionally.

-- Sessions: users may read only their own rows. All writes go through Go.
create policy sessions_select_own on public.sessions
  for select using (auth.uid() = user_id);

-- Trades: users may read only their own rows (via session ownership). All writes go through Go.
create policy trades_select_own on public.trades
  for select using (
    exists (
      select 1 from public.sessions s
      where s.id = trades.session_id and s.user_id = auth.uid()
    )
  );

-- Mission progress: users may read only their own rows. All writes go through Go.
create policy mission_progress_select_own on public.mission_progress
  for select using (auth.uid() = user_id);

-- No insert/update/delete policies for anon/authenticated clients.
-- Go uses DATABASE_URL (server-side) and must enforce user_id filtering.