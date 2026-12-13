import type { ReactNode } from "react";
import type { Problem } from "../lib/api";

export interface ProblemBannerProps {
  problem: Problem;
  /** "error" for a failed read, "warn" for a partial one. */
  tone?: "error" | "warn";
  /** A button that can fix it, such as Refresh. */
  action?: ReactNode;
}

export default function ProblemBanner({ problem, tone = "error", action }: ProblemBannerProps) {
  const colors =
    tone === "error" ? "border-bad/25 bg-bad-bg text-bad" : "border-sync/25 bg-sync-bg text-sync";
  return (
    <div role="alert" className={`flex items-start gap-2 rounded-xl border px-3.5 py-2.5 ${colors}`}>
      <code className="shrink-0 rounded-md bg-raised/70 px-1.5 py-px font-mono text-[11.5px] font-medium">
        {problem.category}
      </code>
      <p className="min-w-0 flex-1 whitespace-pre-wrap break-words">{problem.message}</p>
      {action}
    </div>
  );
}
