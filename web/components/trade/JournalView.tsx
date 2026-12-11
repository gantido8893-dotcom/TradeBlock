"use client";

import { useEffect, useState } from "react";
import { getJournal } from "@/lib/api";
import { getSupabaseClient } from "@/lib/supabase";
import type { Trade } from "@/lib/types";

const SESSION_KEY = "tradeblock_session_id";

function money(cents: number) {
  return `$${(cents / 100).toFixed(2)}`;
}

export function JournalView() {
  const [trades, setTrades] = useState<Trade[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      try {
        const supabase = getSupabaseClient();
        let { data } = await supabase.auth.getSession();
        if (!data.session) {
          const anon = await supabase.auth.signInAnonymously();
          if (anon.error) throw anon.error;
          data = (await supabase.auth.getSession()).data;
        }
        const token = data.session?.access_token;
        const sessionId = window.localStorage.getItem(SESSION_KEY);
        if (!token || !sessionId) {
          setTrades([]);
          return;
        }
        const res = await getJournal(token, sessionId);
        if (!cancelled) setTrades(res.trades);
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : "Could not load journal.");
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, []);

  if (loading) return <p className="text-sm text-[var(--text)]/72">Loading journal...</p>;
  if (error) return <p className="text-sm text-[var(--down)]">{error}</p>;
  if (trades.length === 0) return <p className="text-sm text-[var(--text)]/72">No closed trades yet.</p>;

  return (
    <div className="space-y-3">
      {trades.slice().reverse().map((t) => {
        const pnlCents = t.exit_cents !== null ? Math.round((t.exit_cents - t.entry_cents) * (t.qty_micro / 1_000_000)) - t.fee_cents : 0;
        const sign = pnlCents >= 0 ? "+" : "-";
        return (
          <div key={t.id} className="rounded-[12px] border border-[var(--line)] bg-[var(--surface)] p-4">
            <div className="flex items-center justify-between gap-4">
              <p className={`font-mono text-sm ${pnlCents >= 0 ? "text-[var(--up)]" : "text-[var(--down)]"}`}>
                {sign}{money(Math.abs(pnlCents))}
              </p>
              <p className="font-mono text-xs text-[var(--text)]/70">Score {t.score ?? "—"}/100</p>
            </div>
            <p className="mt-2 text-sm text-[var(--text)]/80">{t.reason || "No reason"}</p>
            <p className="mt-2 font-mono text-xs text-[var(--text)]/60">
              Entry {money(t.entry_cents)} · Exit {t.exit_cents ? money(t.exit_cents) : "—"} · Qty {(t.qty_micro / 1_000_000).toFixed(2)}
            </p>
          </div>
        );
      })}
    </div>
  );
}
