import Link from "next/link";

export default function Home() {
  return (
    <main className="flex min-h-full flex-1 flex-col items-center justify-center px-6 py-16">
      <div className="w-full max-w-2xl space-y-8">
        <p className="font-mono text-sm text-[var(--accent)]">TradeBlock</p>
        <h1 className="max-w-xl text-4xl font-semibold leading-tight tracking-tight text-[var(--text)]">
          Learn how trading works. Practice with virtual money.
        </h1>
        <p className="max-w-lg text-base leading-7 text-[var(--text)]/72">
          A calm training cockpit. Read candles, place a practice trade, and
          review what happened. No real money.
        </p>
        <Link
          href="/learn"
          className="inline-flex h-11 items-center rounded-[6px] bg-[var(--accent)] px-5 text-sm font-medium text-[#0c0e14] transition-opacity hover:opacity-90"
        >
          Start practicing
        </Link>
      </div>
    </main>
  );
}
