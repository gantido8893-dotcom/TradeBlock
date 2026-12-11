"use client";

import { useEffect, useMemo, useState } from "react";
import { answerMission, createSession, getProgress, getSession } from "@/lib/api";
import { getSupabaseClient } from "@/lib/supabase";
import type { Candle } from "@/lib/types";

const SESSION_KEY = "tradeblock_session_id";

const MISSION_TEXT: Record<number, { title: string; body: string }> = {
  1: { title: "Mission 1: Read a candle", body: "Pick the open, high, low, and close for the shown candle." },
  2: { title: "Mission 2: First trade", body: "On Practice, write a reason, set a stop loss, and buy." },
  3: { title: "Mission 3: Review", body: "On Practice, step candles until the trade closes, then open Journal." },
};

function fmt(cents: number) {
  return `$${(cents / 100).toFixed(2)}`;
}

export function MissionPanel() {
  const [token, setToken] = useState<string | null>(null);
  const [candles, setCandles] = useState<Candle[]>([]);
  const [completed, setCompleted] = useState<number[]>([]);
  const [active, setActive] = useState(1);
  const [picks, setPicks] = useState<{ open?: number; high?: number; low?: number; close?: number }>({});
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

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
        const t = data.session?.access_token;
        if (!t) return;
        if (cancelled) return;
        setToken(t);
        let sessionId = window.localStorage.getItem(SESSION_KEY);
        if (!sessionId) {
          const created = await createSession(t);
          sessionId = created.session.id;
          window.localStorage.setItem(SESSION_KEY, sessionId);
        }
        const [s, p] = await Promise.all([getSession(t, sessionId), getProgress(t)]);
        if (cancelled) return;
        setCandles(s.candles);
        setCompleted(p.completed_mission_ids);
        const next = [1, 2, 3].find((m) => !p.completed_mission_ids.includes(m)) ?? 3;
        setActive(next);
      } catch (e) {
        if (!cancelled) setMsg(e instanceof Error ? e.message : "Could not load missions.");
      }
    }
    void load();
    return () => { cancelled = true; };
  }, []);

  const candle = candles[candles.length - 1];
  const options = useMemo(() => {
    if (!candle) return [];
    return [candle.open_cents, candle.high_cents, candle.low_cents, candle.close_cents].sort((a, b) => b - a);
  }, [candle]);

  async function submitMission1() {
    if (!token || !candle || busy) return;
    if (picks.open == null || picks.high == null || picks.low == null || picks.close == null) {
      setMsg("Pick a value for open, high, low, and close.");
      return;
    }
    setBusy(true);
    setMsg(null);
    try {
      const res = await answerMission(token, 1, {
        candle_idx: candle.idx,
        open_cents: picks.open,
        high_cents: picks.high,
        low_cents: picks.low,
        close_cents: picks.close,
      });
      if (res.correct) {
        setCompleted((prev) => (prev.includes(1) ? prev : [...prev, 1]));
        setActive(2);
        setMsg("Correct. Mission 1 complete.");
      } else {
        setMsg("Not quite. Try again.");
      }
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "Could not check answer.");
    } finally {
      setBusy(false);
    }
  }

  const fields: Array<{ label: string; k: "open" | "high" | "low" | "close" }> = [
    { label: "Open", k: "open" },
    { label: "High", k: "high" },
    { label: "Low", k: "low" },
    { label: "Close", k: "close" },
  ];

  return (
    <div className="space-y-4">
      <div className="flex gap-2">
        {[1, 2, 3].map((m) => (
          <button key={m} type="button" onClick={() => setActive(m)}
            className={`rounded-[6px] border px-3 py-2 text-sm ${active === m ? "border-[var(--accent)] text-[var(--text)]" : "border-[var(--line)] text-[var(--text)]/65"}`}>
            {completed.includes(m) ? `Mission ${m} ✓` : `Mission ${m}`}
          </button>
        ))}
      </div>

      <div className="rounded-[12px] border border-[var(--line)] bg-[var(--surface)] p-4">
        <p className="text-sm font-medium text-[var(--text)]">{MISSION_TEXT[active].title}</p>
        <p className="mt-2 text-sm leading-6 text-[var(--text)]/72">{MISSION_TEXT[active].body}</p>

        {active === 1 ? (
          <div className="mt-4 space-y-3">
            <p className="font-mono text-xs text-[var(--text)]/60">Candle: {candle ? `#${candle.idx + 1}` : "loading..."}</p>
            <div className="grid gap-3 sm:grid-cols-2">
              {fields.map((f) => (
                <label key={f.k} className="block text-xs text-[var(--text)]/70">{f.label}
                  <select
                    value={picks[f.k] ?? ""}
                    onChange={(e) => setPicks((p) => ({ ...p, [f.k]: e.target.value ? Number(e.target.value) : undefined }))}
                    className="mt-1 w-full rounded-[6px] border border-[var(--line)] bg-[var(--bg)] px-3 py-2 font-mono text-sm text-[var(--text)]"
                  >
                    <option value="">Select</option>
                    {options.map((v, i) => <option key={`${f.k}-${i}-${v}`} value={v}>{fmt(v)}</option>)}
                  </select>
                </label>
              ))}
            </div>
            <button type="button" onClick={submitMission1} disabled={busy || !candle}
              className="inline-flex h-10 items-center rounded-[6px] bg-[var(--accent)] px-4 text-sm font-medium text-[#0c0e14] disabled:opacity-50">
              Check answer
            </button>
          </div>
        ) : (
          <div className="mt-4">
            <a href={active === 3 ? "/journal" : "/practice"} className="inline-flex h-10 items-center rounded-[6px] bg-[var(--accent)] px-4 text-sm font-medium text-[#0c0e14]">
              {active === 3 ? "Open journal" : "Go to practice"}
            </a>
          </div>
        )}

        {msg ? <p className="mt-3 text-sm text-[var(--text)]/80">{msg}</p> : null}
      </div>
    </div>
  );
}
