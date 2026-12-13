import type { ReactNode } from "react";

const TONES = {
  warn: "border-sync/25 bg-sync-bg text-sync",
  accent: "border-edit/25 bg-edit-bg text-edit",
  error: "border-bad/25 bg-bad-bg text-bad",
};

export interface NoticeProps {
  tone: keyof typeof TONES;
  children: ReactNode;
  onDismiss?: () => void;
  /** A button that acts on it, such as Refresh. */
  action?: ReactNode;
}

/** A full-width strip at the top of a folder's view. */
export default function Notice({ tone, children, onDismiss, action }: NoticeProps) {
  return (
    <div role="status" className={`flex items-center gap-2 border-b px-8 py-2 text-[13px] ${TONES[tone]}`}>
      <p className="min-w-0 flex-1 whitespace-pre-wrap break-words font-medium">{children}</p>
      {action}
      {onDismiss !== undefined && (
        <button
          type="button"
          onClick={onDismiss}
          aria-label="Dismiss"
          className="rounded px-1 text-current opacity-70 hover:opacity-100 focus-visible:outline-2 focus-visible:outline-accent"
        >
          ×
        </button>
      )}
    </div>
  );
}
