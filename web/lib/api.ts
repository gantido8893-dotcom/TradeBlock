import type { ApiError, Candle, Session, Trade } from "./types";

async function request<T>(path: string, init: RequestInit = {}, token?: string): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("Content-Type", "application/json");
  if (token) headers.set("Authorization", `Bearer ${token}`);
  const res = await fetch(path, { ...init, headers, cache: "no-store" });
  const data = (await res.json().catch(() => null)) as T | ApiError | null;
  if (!res.ok) {
    const msg =
      data && typeof data === "object" && "error" in data
        ? (data as ApiError).error.message
        : "Something went wrong. Please try again.";
    throw new Error(msg);
  }
  return data as T;
}

export function createSession(token: string) {
  return request<{ session: Session }>("/api/sessions", { method: "POST" }, token);
}

export function getSession(token: string, id: string) {
  return request<{ session: Session; candles: Candle[]; open_trade: Trade | null }>(
    `/api/sessions/${id}`,
    {},
    token,
  );
}

export function stepSession(token: string, id: string, expectedCursor: number) {
  return request<{ session: Session; candle: Candle; closed_trade: Trade | null; open_trade: Trade | null }>(
    `/api/sessions/${id}/step`,
    { method: "POST", body: JSON.stringify({ expected_cursor: expectedCursor }) },
    token,
  );
}

export function placeOrder(
  token: string,
  id: string,
  body: { qty_micro: number; reason: string; stop_cents?: number; target_cents?: number; mission_id?: number },
) {
  return request<{ trade: Trade; session: Session }>(
    `/api/sessions/${id}/orders`,
    { method: "POST", body: JSON.stringify(body) },
    token,
  );
}

export function closeTrade(token: string, id: string) {
  return request<{ trade: Trade; session: Session }>(`/api/sessions/${id}/close`, { method: "POST" }, token);
}

export function moveStop(token: string, id: string, stopCents: number) {
  return request<{ trade: Trade }>(
    `/api/sessions/${id}/stop`,
    { method: "PATCH", body: JSON.stringify({ stop_cents: stopCents }) },
    token,
  );
}

export function getJournal(token: string, id: string) {
  return request<{ trades: Trade[] }>(`/api/sessions/${id}/journal`, {}, token);
}

export function getProgress(token: string) {
  return request<{ completed_mission_ids: number[] }>("/api/progress", {}, token);
}

export function answerMission(
  token: string,
  missionId: number,
  body: { candle_idx: number; open_cents: number; high_cents: number; low_cents: number; close_cents: number },
) {
  return request<{ correct: boolean; completed: boolean }>(
    `/api/missions/${missionId}/answer`,
    { method: "POST", body: JSON.stringify(body) },
    token,
  );
}
