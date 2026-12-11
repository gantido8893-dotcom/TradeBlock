import { PracticeWorkspace } from "@/components/trade/PracticeWorkspace";

export default function PracticePage() {
  return (
    <main className="min-h-full flex-1 px-4 py-6 md:px-6 md:py-8">
      <div className="mx-auto max-w-6xl space-y-4">
        <div>
          <p className="font-mono text-xs text-[var(--accent)]">TradeBlock</p>
          <h1 className="mt-2 text-2xl font-semibold tracking-tight text-[var(--text)]">Practice</h1>
        </div>
        <PracticeWorkspace />
      </div>
    </main>
  );
}
