"use client";

import { useEffect, useMemo, useState } from "react";
import { CandleChart } from "@/components/chart/CandleChart";
import { createSession, getSession, stepSession } from "@/lib/api";
import { getSupabaseClient } from "@/lib/supabase";
import type { Candle, Session, Trade } from "@/lib/types";

const SESSION_KEY = "tradeblock_session_id";

function formatCents(cents: number) {
  return `$${(cents / 100).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

export function PracticeWorkspace() {
  const [token, setToken] = useState<string | null>(null);
  const [session, setSession] = useState<Session | null>(null);
  const [candles, setCandles] = useState<Candle[]>([]);
  const [openTrade, setOpenTrade] = useState<Trade | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function init() {
      try {
        const supabase = getSupabaseClient();
        let { data } = await supabase.auth.getSession();
        if (!data.session) {
          const anon = await supabase.auth.signInAnonymously();
          if (anon.error) throw anon.error;
          data = (await supabase.auth.getSession()).data;
        }
        const accessToken = data.session?.access_token;
        if (!accessToken) throw new Error("Could not sign in for practice.");
        if (cancelled) return;
        setToken(accessToken);

        const existingId = window.localStorage.getItem(SESSION_KEY);
        let sessionId = existingId;
        if (!sessionId) {
          const created = await createSession(accessToken);
          sessionId = created.session.id;
          window.localStorage.setItem(SESSION_KEY, sessionId);
        }
        const loaded = await getSession(accessToken, sessionId);
        if (cancelled) return;
        setSession(loaded.session);
        setCandles(loaded.candles);
        setOpenTrade(loaded.open_trade);
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : "Could not load practice.");
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    void init();
    return () => {
      cancelled = true;
    };
  }, []);

  const lastCandle = candles[candles.length - 1];

  async function onNext() {
    if (!token || !session || busy) return;
    setBusy(true);
    setError(null);
    try {
      const res = await stepSession(token, session.id, session.cursor);
      setSession(res.session);
      setCandles((prev) => (prev.some((c) => c.idx === res.candle.idx) ? prev : [...prev, res.candle]));
      setOpenTrade(res.open_trade);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not reveal next candle.");
    } finally {
      setBusy(false);
    }
  }

  const status = useMemo(() => {
    if (loading) return "Loading practice...";
    if (error) return error;
    return null;
  }, [loading, error]);

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_320px]">
      <section className="space-y-4">
        <div className="flex items-center justify-between rounded-[12px] border border-[var(--line)] bg-[var(--surface)] px-4 py-3">
          <div>
            <p className="text-xs text-[var(--text)]/60">Practice</p>
            <p className="font-mono text-sm text-[var(--text)]">DEMO/USD</p>
          </div>
          <div className="text-right">
            <p className="text-xs text-[var(--text)]/60">Balance</p>
            <p className="font-mono text-sm text-[var(--text)]">
              {session ? formatCents(session.cash_cents) : "—"}
            </p>
          </div>
        </div>

        <CandleChart candles={candles} />

        <div className="flex flex-wrap items-center gap-3 rounded-[12px] border border-[var(--line)] bg-[var(--surface)] px-4 py-3">
          <button
            type="button"
            onClick={onNext}
            disabled={loading || busy || !session}
            className="inline-flex h-10 items-center rounded-[6px] bg-[var(--accent)] px-4 text-sm font-medium text-[#0c0e14] disabled:opacity-50"
          >
            {busy ? "Revealing..." : "Next candle"}
          </button>
          <p className="text-sm text-[var(--text)]/72">
            {lastCandle ? `Showing candle ${lastCandle.idx + 1}` : "No candles yet."}
          </p>
          {status ? <p className="text-sm text-[var(--down)]">{status}</p> : null}
        </div>
      </section>

      <aside className="space-y-4">
        <div className="rounded-[12px] border border-[var(--line)] bg-[var(--surface)] p-4">
          <p className="text-sm font-medium text-[var(--text)]">Lesson note</p>
          <p className="mt-2 text-sm leading-6 text-[var(--text)]/72">
            Press “Next candle” to reveal price one candle at a time. Future candles stay hidden.
          </p>
        </div>
        <div className="rounded-[12px] border border-[var(--line)] bg-[var(--surface)] p-4">
          <p className="text-sm font-medium text-[var(--text)]">Open trade</p>
          {openTrade ? (
            <div className="mt-2 space-y-1 font-mono text-sm text-[var(--text)]/85">
              <p>Entry: {formatCents(openTrade.entry_cents)}</p>
              <p>Qty: {(openTrade.qty_micro / 1_000_000).toFixed(2)}</p>
              <p>Stop: {openTrade.stop_cents ? formatCents(openTrade.stop_cents) : "—"}</p>
            </div>
          ) : (
            <p className="mt-2 text-sm text-[var(--text)]/72">No open trade.</p>
          )}
        </div>
      </aside>
    </div>
  );
}
