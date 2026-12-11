"use client";

import { useEffect, useMemo, useState } from "react";
import { CandleChart } from "@/components/chart/CandleChart";
import { answerMission, closeTrade, createSession, getJournal, getProgress, getSession, placeOrder, stepSession } from "@/lib/api";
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
  const [journal, setJournal] = useState<Trade[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [reason, setReason] = useState("");
  const [stop, setStop] = useState("");
  const [qty, setQty] = useState("1.00");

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
        const j = await getJournal(accessToken, sessionId);
        if (cancelled) return;
        setSession(loaded.session);
        setCandles(loaded.candles);
        setOpenTrade(loaded.open_trade);
        setJournal(j.trades);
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
  const status = useMemo(() => {
    if (loading) return "Loading practice...";
    if (error) return error;
    return null;
  }, [loading, error]);

  async function onNext() {
    if (!token || !session || busy) return;
    setBusy(true);
    setError(null);
    try {
      const res = await stepSession(token, session.id, session.cursor);
      setSession(res.session);
      setCandles((prev) => (prev.some((c) => c.idx === res.candle.idx) ? prev : [...prev, res.candle]));
      setOpenTrade(res.open_trade);
      if (res.closed_trade) {
        const j = await getJournal(token, session.id);
        setJournal(j.trades);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not reveal next candle.");
    } finally {
      setBusy(false);
    }
  }

  async function onBuy() {
    if (!token || !session || busy) return;
    setBusy(true);
    setError(null);
    try {
      const qtyMicro = Math.round(Number(qty) * 1_000_000);
      const stopCents = stop.trim() ? Math.round(Number(stop) * 100) : undefined;
      const res = await placeOrder(token, session.id, {
        qty_micro: qtyMicro,
        reason: reason.trim(),
        stop_cents: stopCents,
      });
      setSession(res.session);
      setOpenTrade(res.trade);
      setReason("");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not place order.");
    } finally {
      setBusy(false);
    }
  }

  async function onClose() {
    if (!token || !session || busy) return;
    setBusy(true);
    setError(null);
    try {
      const res = await closeTrade(token, session.id);
      setSession(res.session);
      setOpenTrade(null);
      setJournal((prev) => [...prev, res.trade]);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not close trade.");
    } finally {
      setBusy(false);
    }
  }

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
            <p className="font-mono text-sm text-[var(--text)]">{session ? formatCents(session.cash_cents) : "—"}</p>
          </div>
        </div>

        <CandleChart candles={candles} />

        <div className="flex flex-wrap items-center gap-3 rounded-[12px] border border-[var(--line)] bg-[var(--surface)] px-4 py-3">
          <button type="button" onClick={onNext} disabled={loading || busy || !session}
            className="inline-flex h-10 items-center rounded-[6px] bg-[var(--accent)] px-4 text-sm font-medium text-[#0c0e14] disabled:opacity-50">
            {busy ? "Working..." : "Next candle"}
          </button>
          <p className="text-sm text-[var(--text)]/72">{lastCandle ? `Showing candle ${lastCandle.idx + 1}` : "No candles yet."}</p>
          {status ? <p className="text-sm text-[var(--down)]">{status}</p> : null}
        </div>
      </section>

      <aside className="space-y-4">
        <div className="rounded-[12px] border border-[var(--line)] bg-[var(--surface)] p-4">
          <p className="text-sm font-medium text-[var(--text)]">Order ticket</p>
          <div className="mt-3 space-y-3">
            <label className="block text-xs text-[var(--text)]/70">Reason
              <input value={reason} onChange={(e) => setReason(e.target.value)} className="mt-1 w-full rounded-[6px] border border-[var(--line)] bg-[var(--bg)] px-3 py-2 text-sm text-[var(--text)]" placeholder="Why this trade?" />
            </label>
            <label className="block text-xs text-[var(--text)]/70">Stop loss (USD)
              <input value={stop} onChange={(e) => setStop(e.target.value)} className="mt-1 w-full rounded-[6px] border border-[var(--line)] bg-[var(--bg)] px-3 py-2 font-mono text-sm text-[var(--text)]" placeholder="e.g. 98.00" />
            </label>
            <label className="block text-xs text-[var(--text)]/70">Quantity (units)
              <input value={qty} onChange={(e) => setQty(e.target.value)} className="mt-1 w-full rounded-[6px] border border-[var(--line)] bg-[var(--bg)] px-3 py-2 font-mono text-sm text-[var(--text)]" />
            </label>
            <button type="button" onClick={onBuy} disabled={loading || busy || !session || !!openTrade}
              className="inline-flex h-10 w-full items-center justify-center rounded-[6px] bg-[var(--accent)] px-4 text-sm font-medium text-[#0c0e14] disabled:opacity-50">
              Buy
            </button>
            <p className="text-xs text-[var(--text)]/55">Fills at next candle open. Virtual money only.</p>
          </div>
        </div>

        <div className="rounded-[12px] border border-[var(--line)] bg-[var(--surface)] p-4">
          <p className="text-sm font-medium text-[var(--text)]">Open trade</p>
          {openTrade ? (
            <div className="mt-2 space-y-2">
              <div className="space-y-1 font-mono text-sm text-[var(--text)]/85">
                <p>Entry: {formatCents(openTrade.entry_cents)}</p>
                <p>Qty: {(openTrade.qty_micro / 1_000_000).toFixed(2)}</p>
                <p>Stop: {openTrade.stop_cents ? formatCents(openTrade.stop_cents) : "—"}</p>
              </div>
              <button type="button" onClick={onClose} disabled={busy}
                className="inline-flex h-9 items-center rounded-[6px] border border-[var(--line)] px-3 text-sm text-[var(--text)] disabled:opacity-50">
                Close trade
              </button>
            </div>
          ) : (
            <p className="mt-2 text-sm text-[var(--text)]/72">No open trade.</p>
          )}
        </div>

        <div className="rounded-[12px] border border-[var(--line)] bg-[var(--surface)] p-4">
          <p className="text-sm font-medium text-[var(--text)]">Journal</p>
          {journal.length === 0 ? (
            <p className="mt-2 text-sm text-[var(--text)]/72">No closed trades yet.</p>
          ) : (
            <div className="mt-2 space-y-2">
              {journal.slice().reverse().slice(0, 5).map((t) => {
                const pnl = t.exit_cents ? (t.exit_cents - t.entry_cents) * (t.qty_micro / 1_000_000) / 100 : 0;
                const sign = pnl >= 0 ? "+" : "-";
                return (
                  <div key={t.id} className="border-t border-[var(--line)] pt-2 text-xs">
                    <div className="flex justify-between font-mono">
                      <span className={pnl >= 0 ? "text-[var(--up)]" : "text-[var(--down)]"}>{sign}${Math.abs(pnl).toFixed(2)}</span>
                      <span className="text-[var(--text)]/70">Score {t.score ?? "—"}</span>
                    </div>
                    <p className="mt-1 text-[var(--text)]/65">{t.reason || "No reason"}</p>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </aside>
    </div>
  );
}
