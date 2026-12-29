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
    <header className="flex flex-wrap items-end gap-x-6 gap-y-3 px-8 pb-5 pt-7">
      <div className="min-w-0 grow basis-80">
        <h1 className="flex items-center gap-3 font-display text-[30px] font-semibold leading-[1.25] tracking-[-0.03em] text-ink">
          <span className="truncate" title={title}>
            {title}
          </span>
          {mode !== undefined && <Badge tone="muted">{mode}</Badge>}
        </h1>
        {subtitle !== undefined && (
          <p className="mt-1.5 truncate font-mono text-[12.5px] text-muted" title={subtitle}>
            {subtitle}
          </p>
        )}
      </div>
      <div className="flex items-center gap-2.5">
        {loading && <Spinner />}
        {actions}
        <button
          type="button"
          onClick={onRefresh}
          className="inline-flex h-9 items-center rounded-full border border-line-2 bg-raised px-4 text-[13.5px] font-semibold text-ink transition-colors hover:border-ink active:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
        >
          Refresh
        </button>
      </div>
    </header>
  );
}
