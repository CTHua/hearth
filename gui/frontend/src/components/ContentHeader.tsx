import type { ReactNode } from "react";
import Badge from "./Badge";
import Spinner from "./Spinner";

export interface ContentHeaderProps {
  title: string;
  /** Full path or other context under the title. */
  subtitle?: string;
  mode?: string;
  loading: boolean;
  onRefresh: () => void;
  /** Buttons before Refresh, such as Sync and Upgrade. */
  actions?: ReactNode;
}

export default function ContentHeader({ title, subtitle, mode, loading, onRefresh, actions }: ContentHeaderProps) {
  return (
    <header className="flex items-center gap-3 border-b border-neutral-200 px-5 py-3">
      <div className="min-w-0 flex-1">
        <h1 className="flex items-center gap-2 truncate text-[15px] font-semibold text-neutral-900">
          <span className="truncate">{title}</span>
          {mode !== undefined && <Badge tone="muted">{mode}</Badge>}
        </h1>
        {subtitle !== undefined && (
          <p className="truncate font-mono text-[11px] text-neutral-500" title={subtitle}>
            {subtitle}
          </p>
        )}
      </div>
      {loading && <Spinner />}
      {actions}
      <button
        type="button"
        onClick={onRefresh}
        className="rounded-md border border-neutral-300 bg-white px-2.5 py-1 text-[13px] text-neutral-700 shadow-xs hover:bg-neutral-50 active:bg-neutral-100"
      >
        Refresh
      </button>
    </header>
  );
}
