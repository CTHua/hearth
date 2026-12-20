import { CloseIcon } from "./Icons";
import type { Problem } from "../lib/api";

export interface AppBannerProps {
  problem: Problem;
  onDismiss: () => void;
}

/** A strip under the title bar for a folder that could not be opened or picked, or a host that could not be connected. */
export default function AppBanner({ problem, onDismiss }: AppBannerProps) {
  return (
    <div role="alert" className="flex shrink-0 items-start gap-2.5 border-b border-bad/25 bg-bad-bg px-6 py-2 text-[13px] text-bad">
      <code className="mt-px shrink-0 rounded-md bg-raised/70 px-1.5 py-px font-mono text-[11.5px] font-medium">
        {problem.category}
      </code>
      <p className="min-w-0 flex-1 whitespace-pre-wrap break-words select-text">{problem.message}</p>
      <button
        type="button"
        onClick={onDismiss}
        aria-label="Dismiss"
        title="Dismiss"
        className="flex size-6 shrink-0 items-center justify-center rounded-md opacity-75 hover:bg-raised/60 hover:opacity-100 focus-visible:outline-2 focus-visible:outline-accent"
      >
        <CloseIcon size={12} />
      </button>
    </div>
  );
}
