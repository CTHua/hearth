import type { ReactNode } from "react";

const TONES = {
  warn: "border-amber-200 bg-amber-50 text-amber-900",
  accent: "border-blue-200 bg-blue-50 text-blue-900",
  error: "border-red-200 bg-red-50 text-red-800",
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
    <div role="status" className={`flex items-center gap-2 border-b px-5 py-1.5 text-[13px] ${TONES[tone]}`}>
      <p className="min-w-0 flex-1 whitespace-pre-wrap break-words font-medium">{children}</p>
      {action}
      {onDismiss !== undefined && (
        <button
          type="button"
          onClick={onDismiss}
          aria-label="Dismiss"
          className="rounded px-1 text-current opacity-70 hover:opacity-100 focus-visible:outline-2 focus-visible:outline-blue-500"
        >
          ×
        </button>
      )}
    </div>
  );
}
