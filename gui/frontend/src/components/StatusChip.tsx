import type { Health } from "../lib/health";

/** Chip colours per health class: label on a tinted background. */
export const HEALTH_CHIP: Readonly<Record<Health, string>> = {
  problem: "bg-bad-bg text-bad",
  edited: "bg-edit-bg text-edit",
  unsynced: "bg-sync-bg text-sync",
  fine: "bg-ok-bg text-ok",
  off: "bg-off-bg text-off",
};

/** Bar, dot and legend colours per health class. */
export const HEALTH_DOT: Readonly<Record<Health, string>> = {
  problem: "bg-bad-bar",
  edited: "bg-edit-bar",
  unsynced: "bg-sync-bar",
  fine: "bg-ok-bar",
  off: "bg-off-bar",
};

export interface StatusChipProps {
  /** The backend's state string, such as "missing" or "generated-modified". */
  status: string;
  health: Health;
}

/** The big status label at the left of an item card. */
export default function StatusChip({ status, health }: StatusChipProps) {
  // A project skill whose store checkout the last sync found changed keeps
  // the backend's "ok" state; its chip says what the card is filed under.
  const shown = health === "edited" && status === "ok" ? "modified" : status;
  const label = shown === "" ? "unknown" : shown;
  return (
    <span
      title={label}
      className={`flex h-8 min-w-0 items-center gap-2 rounded-[10px] px-3 font-mono text-[12.5px] font-medium ${HEALTH_CHIP[health]}`}
    >
      <span aria-hidden className={`size-2 shrink-0 rounded-full ${HEALTH_DOT[health]}`} />
      <span className="truncate">{label}</span>
    </span>
  );
}
