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
    tone === "error" ? "border-red-200 bg-red-50 text-red-800" : "border-amber-200 bg-amber-50 text-amber-900";
  return (
    <div role="alert" className={`flex items-start gap-2 rounded-md border px-3 py-2 ${colors}`}>
      <code className="shrink-0 rounded bg-white/70 px-1.5 py-px font-mono text-[11px] font-semibold">
        {problem.category}
      </code>
      <p className="min-w-0 flex-1 whitespace-pre-wrap break-words">{problem.message}</p>
      {action}
    </div>
  );
}
