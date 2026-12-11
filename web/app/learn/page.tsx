import { MissionPanel } from "@/components/tour/MissionPanel";

export default function LearnPage() {
  return (
    <main className="min-h-full flex-1 px-4 py-6 md:px-6 md:py-8">
      <div className="mx-auto max-w-3xl space-y-4">
        <div>
          <p className="font-mono text-xs text-[var(--accent)]">TradeBlock</p>
          <h1 className="mt-2 text-2xl font-semibold tracking-tight text-[var(--text)]">Learn</h1>
          <p className="mt-2 text-sm text-[var(--text)]/72">Three short missions. Virtual money only.</p>
        </div>
        <MissionPanel />
      </div>
    </main>
  );
}
