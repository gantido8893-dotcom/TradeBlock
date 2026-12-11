"use client";

import { useEffect, useRef } from "react";
import {
  CandlestickSeries,
  createChart,
  type IChartApi,
  type ISeriesApi,
  type UTCTimestamp,
} from "lightweight-charts";
import type { Candle } from "@/lib/types";

type Props = {
  candles: Candle[];
};

function toChartTime(idx: number): UTCTimestamp {
  // deterministic pseudo-time for demo candles
  return (1700000000 + idx * 60) as UTCTimestamp;
}

export function CandleChart({ candles }: Props) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const chartRef = useRef<IChartApi | null>(null);
  const seriesRef = useRef<ISeriesApi<"Candlestick"> | null>(null);

  useEffect(() => {
    if (!containerRef.current) return;
    const chart = createChart(containerRef.current, {
      autoSize: true,
      layout: {
        background: { color: "#151823" },
        textColor: "#E9EBF2",
        fontFamily: "var(--font-geist-mono), ui-monospace, monospace",
        attributionLogo: true,
      },
      grid: {
        vertLines: { color: "#272B3A" },
        horzLines: { color: "#272B3A" },
      },
      rightPriceScale: { borderColor: "#272B3A" },
      timeScale: { borderColor: "#272B3A", timeVisible: false, secondsVisible: false },
      crosshair: { vertLine: { color: "#8B8CFF" }, horzLine: { color: "#8B8CFF" } },
    });
    const series = chart.addSeries(CandlestickSeries, {
      upColor: "#3ECF8E",
      downColor: "#F2707A",
      borderVisible: false,
      wickUpColor: "#3ECF8E",
      wickDownColor: "#F2707A",
    });
    chartRef.current = chart;
    seriesRef.current = series;
    return () => {
      chart.remove();
      chartRef.current = null;
      seriesRef.current = null;
    };
  }, []);

  useEffect(() => {
    if (!seriesRef.current) return;
    seriesRef.current.setData(
      candles.map((c) => ({
        time: toChartTime(c.idx),
        open: c.open_cents / 100,
        high: c.high_cents / 100,
        low: c.low_cents / 100,
        close: c.close_cents / 100,
      })),
    );
    chartRef.current?.timeScale().fitContent();
  }, [candles]);

  return <div ref={containerRef} className="h-[360px] w-full rounded-[12px] border border-[var(--line)]" />;
}
